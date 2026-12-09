package llm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	portllm "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

// geminiImageGenerationAdapter 实现 Google Gemini 图片生成/编辑协议。
type geminiImageGenerationAdapter struct {
	client *Client
}

func (a *geminiImageGenerationAdapter) Name() string { return portllm.AdapterGoogleImageGeneration }

// Generate 调用 Gemini generateContent 图片能力，返回结构化图片结果。
func (a *geminiImageGenerationAdapter) Generate(ctx context.Context, route portllm.RouteConfig, input portllm.GenerateInput) (*portllm.GenerateOutput, error) {
	return a.client.generateGeminiImageGeneration(ctx, route, input)
}

// GenerateStream 调用 Gemini streamGenerateContent；最终图片仍由媒体任务落库。
func (a *geminiImageGenerationAdapter) GenerateStream(
	ctx context.Context,
	route portllm.RouteConfig,
	input portllm.GenerateInput,
	onEvent func(portllm.GenerateStreamEvent) error,
) (*portllm.GenerateOutput, error) {
	return a.client.generateGeminiImageGenerationStream(ctx, route, input, onEvent)
}

// ListModels 复用 Gemini models 目录，供渠道校验和展示使用。
func (a *geminiImageGenerationAdapter) ListModels(ctx context.Context, route portllm.RouteConfig) ([]portllm.ModelItem, error) {
	return a.client.listModelsGemini(ctx, route)
}

// generateGeminiImageGeneration 调用 generateContent，并强制请求图片模态输出。
func (c *Client) generateGeminiImageGeneration(ctx context.Context, route portllm.RouteConfig, input portllm.GenerateInput) (*portllm.GenerateOutput, error) {
	base := geminiBaseURL(route)
	model := strings.TrimSpace(route.UpstreamModel)
	requestURL := buildGeminiGenerateURL(base, model)

	requestBody, err := buildGeminiImageGenerationRequestBody(input)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return nil, err
	}

	requestCtx, cancel := context.WithTimeout(ctx, resolveReadTimeout(route.ReadTimeoutMS))
	defer cancel()

	req, err := c.newGeminiRequest(requestCtx, http.MethodPost, requestURL, bytes.NewReader(payload), route, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.doRouteRequest(route, req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck

	body, err := readUpstreamBody(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, parseGeminiError(resp.StatusCode, body, upstreamDebugSnapshot(req, payload, resp, body))
	}

	return parseGeminiImageGenerationOutput(body)
}

// generateGeminiImageGenerationStream 调用 Gemini 图片 SSE 输出并复用 GenerateContentResponse 解析。
func (c *Client) generateGeminiImageGenerationStream(
	ctx context.Context,
	route portllm.RouteConfig,
	input portllm.GenerateInput,
	onEvent func(portllm.GenerateStreamEvent) error,
) (*portllm.GenerateOutput, error) {
	base := geminiBaseURL(route)
	model := strings.TrimSpace(route.UpstreamModel)
	requestURL := buildGeminiStreamURL(base, model)

	requestBody, err := buildGeminiImageGenerationRequestBody(input)
	if err != nil {
		return nil, err
	}
	payload, err := json.Marshal(requestBody)
	if err != nil {
		return nil, err
	}

	firstByteCtx, firstByteCancel := context.WithCancel(ctx)
	defer firstByteCancel()

	firstByteTimer := time.AfterFunc(resolveReadTimeout(route.ReadTimeoutMS), firstByteCancel)
	defer firstByteTimer.Stop()

	req, err := c.newGeminiRequest(firstByteCtx, http.MethodPost, requestURL, bytes.NewReader(payload), route, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/event-stream")

	resp, err := c.doRouteRequest(route, req)
	firstByteTimer.Stop()
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close() //nolint:errcheck

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := readUpstreamBody(resp.Body)
		return nil, parseGeminiError(resp.StatusCode, body, upstreamDebugSnapshot(req, payload, resp, body))
	}

	result := &portllm.GenerateOutput{
		ToolCalls: make([]portllm.ToolCall, 0),
	}
	idleReader := newIdleTimeoutReader(resp.Body, resolveStreamIdleTimeout(route.StreamIdleTimeoutMS))
	streamBody := newUpstreamBodyRecorder(idleReader)
	if err = consumeGeminiStream(streamBody, result, onEvent); err != nil {
		return nil, attachUpstreamDebug(err, upstreamDebugSnapshot(req, payload, resp, streamErrorBody(streamBody, err)))
	}
	for i := range result.GeneratedImages {
		result.GeneratedImages[i].RevisedPrompt = strings.TrimSpace(result.Text)
	}
	return result, nil
}

// buildGeminiImageGenerationRequestBody 构造 Gemini 图片生成/编辑请求字段。
func buildGeminiImageGenerationRequestBody(input portllm.GenerateInput) (map[string]any, error) {
	prompt := buildOpenAIImageGenerationPrompt(input.Messages)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("image generation prompt required")
	}
	providerTools, _, toolsEnabled, err := toolDeclarationsForInput(input)
	if err != nil {
		return nil, err
	}

	generationConfig := map[string]any{"responseModalities": []string{"TEXT", "IMAGE"}}
	applyGeminiGenerationOptions(generationConfig, input.Options)
	if modality, ok := generationConfig["responseModalities"].(string); ok {
		generationConfig["responseModalities"] = []string{strings.ToUpper(strings.TrimSpace(modality))}
	}
	payload := map[string]any{
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": buildGeminiImageGenerationParts(prompt, collectImageInputParts(input.Messages)),
			},
		},
		"generationConfig": generationConfig,
	}
	if toolsEnabled {
		tools := buildGeminiProviderTools(providerTools)
		if len(tools) > 0 {
			payload["tools"] = tools
		}
	}
	applyGeminiRootOptions(payload, input.Options)
	applyProviderOptions(payload, input.Options, geminiProtectedProviderOptionKeys()...)
	return payload, nil
}

// buildGeminiImageGenerationParts 按 Google GenerateContent 格式组合文本提示词和编辑输入图。
func buildGeminiImageGenerationParts(prompt string, images []portllm.ContentPart) []map[string]any {
	parts := []map[string]any{
		{"text": strings.TrimSpace(prompt)},
	}
	for _, image := range images {
		if len(image.Data) == 0 {
			continue
		}
		mimeType := strings.TrimSpace(image.MimeType)
		if mimeType == "" {
			mimeType = "image/jpeg"
		}
		parts = append(parts, map[string]any{
			"inline_data": map[string]any{
				"mime_type": mimeType,
				"data":      base64.StdEncoding.EncodeToString(image.Data),
			},
		})
	}
	return parts
}

// parseGeminiImageGenerationOutput 抽取 Gemini inlineData 图片，文本片段只作为 revised prompt。
func parseGeminiImageGenerationOutput(body []byte) (*portllm.GenerateOutput, error) {
	parsed := make(map[string]any)
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	revisedPrompt := extractGeminiText(parsed)
	result := &portllm.GenerateOutput{
		ResponseID:      strings.TrimSpace(getString(parsed["responseId"])),
		Text:            revisedPrompt,
		Usage:           parseGeminiUsage(parsed),
		ToolCalls:       make([]portllm.ToolCall, 0),
		ServerToolCalls: make([]portllm.ToolCall, 0),
		GeneratedImages: extractGeminiGeneratedImages(parsed, revisedPrompt),
		RawJSON:         string(body),
	}
	return result, nil
}

// extractGeminiGeneratedImages 扫描所有候选内容，避免只读取第一个候选导致丢图。
func extractGeminiGeneratedImages(parsed map[string]any, revisedPrompt string) []portllm.GeneratedImage {
	images := make([]portllm.GeneratedImage, 0)
	for _, rawCandidate := range asSlice(parsed["candidates"]) {
		candidate := asMap(rawCandidate)
		content := asMap(candidate["content"])
		for _, rawPart := range asSlice(content["parts"]) {
			part := asMap(rawPart)
			if isGeminiThoughtPart(part) {
				continue
			}
			inlineData := asMap(part["inlineData"])
			if len(inlineData) == 0 {
				// Google 文档的 REST 与 SDK 示例同时出现 camelCase / snake_case，适配器边界统一收敛。
				inlineData = asMap(part["inline_data"])
			}
			if len(inlineData) == 0 {
				continue
			}
			b64 := strings.TrimSpace(getString(inlineData["data"]))
			if b64 == "" {
				continue
			}
			mimeType := strings.TrimSpace(getString(inlineData["mimeType"]))
			if mimeType == "" {
				mimeType = strings.TrimSpace(getString(inlineData["mime_type"]))
			}
			if mimeType == "" {
				mimeType = "image/png"
			}
			images = append(images, portllm.GeneratedImage{
				B64JSON:       b64,
				MIMEType:      mimeType,
				RevisedPrompt: revisedPrompt,
			})
		}
	}
	return images
}

func isGeminiThoughtPart(part map[string]any) bool {
	thought, ok := part["thought"].(bool)
	return ok && thought
}
