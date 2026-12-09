package llm

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	portllm "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

// openRouterImageMaxInputReferences 是 OpenRouter Image API 文档给出的 input_references 上限。
const openRouterImageMaxInputReferences = 16

// openRouterImagesAdapter 实现 OpenRouter 统一图片端点（POST /v1/images）。
// 文生图与参考图编辑共用同一端点：编辑输入以 input_references 传入，因此该协议同时
// 服务 image_gen 与 image_edit 两种模型能力。
type openRouterImagesAdapter struct {
	client *Client
}

func (a *openRouterImagesAdapter) Name() string { return portllm.AdapterOpenRouterImages }

// Generate 调用 OpenRouter 图片端点（非流式），返回结构化图片结果。
func (a *openRouterImagesAdapter) Generate(ctx context.Context, route portllm.RouteConfig, input portllm.GenerateInput) (*portllm.GenerateOutput, error) {
	route = normalizeOpenRouterImagesRoute(route)
	return a.client.generateOpenRouterImage(ctx, route, input, false, nil)
}

// GenerateStream 调用 OpenRouter 图片端点并以 SSE 接收部分图片；对不支持原生流式的
// 提供方，上游会忽略 stream 返回缓冲 JSON，由共享传输层退化为非流式解析。
func (a *openRouterImagesAdapter) GenerateStream(
	ctx context.Context,
	route portllm.RouteConfig,
	input portllm.GenerateInput,
	onEvent func(portllm.GenerateStreamEvent) error,
) (*portllm.GenerateOutput, error) {
	route = normalizeOpenRouterImagesRoute(route)
	return a.client.generateOpenRouterImage(ctx, route, input, true, onEvent)
}

// ListModels 读取 OpenRouter 专用的图片模型目录（GET /v1/images/models），
// 该目录只包含输出图片的模型，比通用 /models 更贴合渠道校验用途。
func (a *openRouterImagesAdapter) ListModels(ctx context.Context, route portllm.RouteConfig) ([]portllm.ModelItem, error) {
	route = normalizeOpenRouterImagesRoute(route)
	return a.client.listModelsFromURL(ctx, route, buildOpenRouterImageModelsURL(route.BaseURL))
}

// normalizeOpenRouterImagesRoute 固定 OpenRouter 图片协议与端点，忽略调用方传入的其它端点值。
func normalizeOpenRouterImagesRoute(route portllm.RouteConfig) portllm.RouteConfig {
	route.Protocol = portllm.AdapterOpenRouterImages
	route.Endpoint = portllm.EndpointImages
	return route
}

func buildOpenRouterImageModelsURL(baseURL string) string {
	return buildVersionedEndpointURL(baseURL, "v1", "/images/models")
}

// generateOpenRouterImage 构造 OpenRouter 图片请求并交给共享的 OpenAI Images 形状传输层执行。
func (c *Client) generateOpenRouterImage(
	ctx context.Context,
	route portllm.RouteConfig,
	input portllm.GenerateInput,
	stream bool,
	onEvent func(portllm.GenerateStreamEvent) error,
) (*portllm.GenerateOutput, error) {
	requestURL := buildOpenAIRequestURL(route.BaseURL, portllm.EndpointImages)
	if requestURL == "" {
		return nil, fmt.Errorf("invalid base url")
	}
	requestBody, debugBody, err := buildOpenRouterImageRequestBody(route.UpstreamModel, input, stream)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return nil, err
	}
	outputFormat := modelParamString(input.Options, "output_format")
	if stream {
		return c.postOpenAIImageJSONStream(ctx, route, requestURL, payload, debugBody, outputFormat, onEvent)
	}
	return c.postOpenAIImageJSON(ctx, route, requestURL, payload, debugBody, outputFormat)
}

// buildOpenRouterImageRequestBody 组装已通过站点策略的 OpenRouter 图片选项。
// 消息中的图片输入转换为 input_references；返回的 debugBody 用引用数量替代图片字节，避免快照泄漏原图。
// Image API 没有掩码输入，与 xAI / Gemini 图片协议一致，input.ImageEditMask 不会被发送。
func buildOpenRouterImageRequestBody(model string, input portllm.GenerateInput, stream bool) (map[string]any, []byte, error) {
	prompt := buildOpenAIImageGenerationPrompt(input.Messages)
	if strings.TrimSpace(prompt) == "" {
		return nil, nil, fmt.Errorf("image generation prompt required")
	}
	references := collectImageInputParts(input.Messages)
	if len(references) > openRouterImageMaxInputReferences {
		return nil, nil, fmt.Errorf("too many image reference inputs")
	}

	payload := map[string]any{
		"model":  strings.TrimSpace(model),
		"prompt": prompt,
	}
	if len(references) > 0 {
		inputReferences := make([]map[string]any, 0, len(references))
		for _, image := range references {
			inputReferences = append(inputReferences, openRouterImageReferencePayload(image))
		}
		payload["input_references"] = inputReferences
	}
	copyProviderOptions(payload, input.Options, "model", "prompt", "input_references", "stream")
	if stream {
		payload["stream"] = true
	}

	debugPayload := make(map[string]any, len(payload))
	for key, value := range payload {
		if key == "input_references" {
			debugPayload["input_reference_count"] = len(references)
			continue
		}
		debugPayload[key] = value
	}
	debugBody, err := json.Marshal(debugPayload)
	if err != nil {
		return nil, nil, err
	}
	return payload, debugBody, nil
}

// openRouterImageReferencePayload 将内部图片输入转换为 OpenRouter 要求的 image_url 内容块。
func openRouterImageReferencePayload(image portllm.ContentPart) map[string]any {
	mimeType := strings.TrimSpace(image.MimeType)
	if mimeType == "" {
		mimeType = "image/png"
	}
	return map[string]any{
		"type": "image_url",
		"image_url": map[string]any{
			"url": "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(image.Data),
		},
	}
}

// applyOpenRouterImageParams 从 options 中提取 OpenRouter Image API 的官方参数，
// 枚举值按文档规范化，越界或未知取值直接丢弃而不是透传给上游。
