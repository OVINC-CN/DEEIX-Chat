package nativetool

import (
	"encoding/json"
	"strings"
)

// Definition 描述后端已适配、可由管理员开启的厂商官方原生工具。
type Definition struct {
	Protocol         string
	Provider         string
	Type             string
	Key              string
	Label            string
	Description      string
	Payload          map[string]any
	DefaultEnabled   bool
	RiskLevel        string
	UsageAliases     []string
	rawTypeFieldKeys []string
}

// PricingDefinition 描述当前内置的原生工具默认计费项目。

// PricingOverride 描述管理员可覆盖的原生工具计费项。

// UsagePrice 描述可直接折算为按次计费的原生工具价格。

var definitions = []Definition{
	{
		Protocol:       "openai_chat_completions",
		Provider:       "OpenAI",
		Type:           "web_search",
		Key:            "openai.web_search",
		Label:          "Web Search",
		Description:    "OpenAI hosted web search.",
		Payload:        map[string]any{"type": "web_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search"},
	},
	{
		Protocol:       "openai_chat_completions",
		Provider:       "OpenAI",
		Type:           "web_search_preview",
		Key:            "openai.web_search_preview",
		Label:          "Web Search Preview",
		Description:    "OpenAI hosted web search preview tool.",
		Payload:        map[string]any{"type": "web_search_preview"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search_preview"},
	},
	{
		Protocol:       "openai_responses",
		Provider:       "OpenAI",
		Type:           "web_search",
		Key:            "openai.web_search",
		Label:          "Web Search",
		Description:    "OpenAI hosted web search.",
		Payload:        map[string]any{"type": "web_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search"},
	},
	{
		Protocol:       "openai_responses",
		Provider:       "OpenAI",
		Type:           "web_search_preview",
		Key:            "openai.web_search_preview",
		Label:          "Web Search Preview",
		Description:    "OpenAI hosted web search preview tool.",
		Payload:        map[string]any{"type": "web_search_preview"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search_preview"},
	},
	{
		Protocol:       "openai_responses",
		Provider:       "OpenAI",
		Type:           "shell",
		Key:            "openai.shell",
		Label:          "Shell",
		Description:    "OpenAI hosted shell tool with an automatic container.",
		Payload:        map[string]any{"type": "shell", "environment": map[string]any{"type": "container_auto"}},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"shell"},
	},
	{
		Protocol:       "openai_responses",
		Provider:       "OpenAI",
		Type:           "image_generation",
		Key:            "openai.image_generation",
		Label:          "Image Generation",
		Description:    "OpenAI hosted image generation tool.",
		Payload:        map[string]any{"type": "image_generation"},
		DefaultEnabled: true,
		UsageAliases:   []string{"image_generation"},
	},
	{
		Protocol:       "openai_responses",
		Provider:       "OpenAI",
		Type:           "code_interpreter",
		Key:            "openai.code_interpreter",
		Label:          "Code Interpreter",
		Description:    "OpenAI hosted code interpreter with an automatic container.",
		Payload:        map[string]any{"type": "code_interpreter", "container": map[string]any{"type": "auto"}},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"code_interpreter"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "web_search_20250305",
		Key:            "anthropic.web_search_20250305",
		Label:          "Web Search",
		Description:    "Anthropic hosted web search tool.",
		Payload:        map[string]any{"type": "web_search_20250305", "name": "web_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "web_search_20260209",
		Key:            "anthropic.web_search_20260209",
		Label:          "Web Search",
		Description:    "Anthropic hosted web search tool.",
		Payload:        map[string]any{"type": "web_search_20260209", "name": "web_search", "allowed_callers": []string{"direct"}},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "web_fetch_20250910",
		Key:            "anthropic.web_fetch_20250910",
		Label:          "Web Fetch",
		Description:    "Anthropic hosted web fetch tool.",
		Payload:        map[string]any{"type": "web_fetch_20250910", "name": "web_fetch"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_fetch"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "web_fetch_20260209",
		Key:            "anthropic.web_fetch_20260209",
		Label:          "Web Fetch",
		Description:    "Anthropic hosted web fetch tool.",
		Payload:        map[string]any{"type": "web_fetch_20260209", "name": "web_fetch", "allowed_callers": []string{"direct"}},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_fetch"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "code_execution_20250825",
		Key:            "anthropic.code_execution_20250825",
		Label:          "Code Execution",
		Description:    "Anthropic hosted code execution tool.",
		Payload:        map[string]any{"type": "code_execution_20250825", "name": "code_execution"},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"code_execution"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "code_execution_20260120",
		Key:            "anthropic.code_execution_20260120",
		Label:          "Code Execution",
		Description:    "Anthropic hosted code execution tool.",
		Payload:        map[string]any{"type": "code_execution_20260120", "name": "code_execution"},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"code_execution"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "advisor_20260301",
		Key:            "anthropic.advisor_20260301",
		Label:          "Advisor",
		Description:    "Anthropic hosted advisor tool.",
		Payload:        map[string]any{"type": "advisor_20260301", "name": "advisor"},
		DefaultEnabled: true,
		UsageAliases:   []string{"advisor"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "tool_search_tool_regex_20251119",
		Key:            "anthropic.tool_search_tool_regex_20251119",
		Label:          "Tool Search Regex",
		Description:    "Anthropic hosted regex tool search.",
		Payload:        map[string]any{"type": "tool_search_tool_regex_20251119", "name": "tool_search_tool_regex"},
		DefaultEnabled: true,
		UsageAliases:   []string{"tool_search_tool_regex"},
	},
	{
		Protocol:       "anthropic_messages",
		Provider:       "Anthropic",
		Type:           "tool_search_tool_bm25_20251119",
		Key:            "anthropic.tool_search_tool_bm25_20251119",
		Label:          "Tool Search BM25",
		Description:    "Anthropic hosted BM25 tool search.",
		Payload:        map[string]any{"type": "tool_search_tool_bm25_20251119", "name": "tool_search_tool_bm25"},
		DefaultEnabled: true,
		UsageAliases:   []string{"tool_search_tool_bm25"},
	},
	{
		Protocol:       "xai_responses",
		Provider:       "xAI",
		Type:           "web_search",
		Key:            "xai.web_search",
		Label:          "Web Search",
		Description:    "xAI hosted web search.",
		Payload:        map[string]any{"type": "web_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"web_search"},
	},
	{
		Protocol:       "xai_responses",
		Provider:       "xAI",
		Type:           "x_search",
		Key:            "xai.x_search",
		Label:          "X Search",
		Description:    "xAI hosted X search.",
		Payload:        map[string]any{"type": "x_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"x_search"},
	},
	{
		Protocol:       "xai_responses",
		Provider:       "xAI",
		Type:           "code_interpreter",
		Key:            "xai.code_interpreter",
		Label:          "Code Interpreter",
		Description:    "xAI hosted code interpreter.",
		Payload:        map[string]any{"type": "code_interpreter"},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"code_interpreter", "code_execution"},
	},
	{
		Protocol:         "gemini_generate_content",
		Provider:         "Google",
		Type:             "google_search",
		Key:              "google.google_search",
		Label:            "Google Search",
		Description:      "Google hosted search grounding tool.",
		Payload:          map[string]any{"google_search": map[string]any{}},
		DefaultEnabled:   true,
		UsageAliases:     []string{"google_search"},
		rawTypeFieldKeys: []string{"google_search", "googleSearch"},
	},
	{
		Protocol:         "google_image_generation",
		Provider:         "Google",
		Type:             "google_search",
		Key:              "google.google_search",
		Label:            "Google Search",
		Description:      "Google hosted search grounding tool.",
		Payload:          map[string]any{"google_search": map[string]any{}},
		DefaultEnabled:   true,
		UsageAliases:     []string{"google_search"},
		rawTypeFieldKeys: []string{"google_search", "googleSearch"},
	},
	{
		Protocol:         "gemini_generate_content",
		Provider:         "Google",
		Type:             "code_execution",
		Key:              "google.code_execution",
		Label:            "Code Execution",
		Description:      "Google hosted code execution tool.",
		Payload:          map[string]any{"code_execution": map[string]any{}},
		DefaultEnabled:   true,
		RiskLevel:        "high",
		UsageAliases:     []string{"code_execution"},
		rawTypeFieldKeys: []string{"code_execution", "codeExecution"},
	},
	{
		Protocol:         "gemini_generate_content",
		Provider:         "Google",
		Type:             "url_context",
		Key:              "google.url_context",
		Label:            "URL Context",
		Description:      "Google hosted URL context tool.",
		Payload:          map[string]any{"url_context": map[string]any{}},
		DefaultEnabled:   true,
		UsageAliases:     []string{"url_context"},
		rawTypeFieldKeys: []string{"url_context", "urlContext"},
	},
	{
		Protocol:       "gemini_interactions",
		Provider:       "Google",
		Type:           "google_search",
		Key:            "google.google_search",
		Label:          "Google Search",
		Description:    "Google hosted search grounding tool.",
		Payload:        map[string]any{"type": "google_search"},
		DefaultEnabled: true,
		UsageAliases:   []string{"google_search"},
	},
	{
		Protocol:       "gemini_interactions",
		Provider:       "Google",
		Type:           "code_execution",
		Key:            "google.code_execution",
		Label:          "Code Execution",
		Description:    "Google hosted code execution tool.",
		Payload:        map[string]any{"type": "code_execution"},
		DefaultEnabled: true,
		RiskLevel:      "high",
		UsageAliases:   []string{"code_execution"},
	},
	{
		Protocol:       "gemini_interactions",
		Provider:       "Google",
		Type:           "url_context",
		Key:            "google.url_context",
		Label:          "URL Context",
		Description:    "Google hosted URL context tool.",
		Payload:        map[string]any{"type": "url_context"},
		DefaultEnabled: true,
		UsageAliases:   []string{"url_context"},
	},
}

// Definitions 返回全部官方原生工具定义。
func Definitions() []Definition {
	result := make([]Definition, 0, len(definitions))
	for _, definition := range definitions {
		result = append(result, cloneDefinition(definition))
	}
	return result
}

// Find 返回指定协议和类型的官方原生工具定义。
func Find(protocol string, toolType string) (Definition, bool) {
	protocol = strings.TrimSpace(protocol)
	toolType = strings.TrimSpace(toolType)
	for _, definition := range definitions {
		if definition.Protocol == protocol && definition.Type == toolType {
			return cloneDefinition(definition), true
		}
	}
	return Definition{}, false
}

var nativeToolDeniedPayloadKeys = map[string]struct{}{
	"model":                {},
	"messages":             {},
	"input":                {},
	"instructions":         {},
	"prompt":               {},
	"system":               {},
	"systemInstruction":    {},
	"headers":              {},
	"api_key":              {},
	"apiKey":               {},
	"base_url":             {},
	"baseURL":              {},
	"stream":               {},
	"previous_response_id": {},
}

// PayloadFromOption 识别用户 options.tools 项中的官方原生工具，并返回可发送给上游的规范化 payload。
func PayloadFromOption(protocol string, raw map[string]any) (Definition, map[string]any, bool) {
	toolType := strings.TrimSpace(stringValue(raw["type"]))
	if toolType == "" {
		toolType = inferToolTypeFromRawKeys(protocol, raw)
	}
	if toolType == "" {
		return Definition{}, nil, false
	}
	definition, ok := Find(protocol, toolType)
	if !ok {
		return Definition{}, nil, false
	}
	return definition, buildPayload(definition, raw), true
}

// CanonicalPayload 按官方原生工具定义生成可发送给上游的规范 payload。
func CanonicalPayload(definition Definition, raw map[string]any) map[string]any {
	return buildPayload(definition, raw)
}

func buildPayload(definition Definition, raw map[string]any) map[string]any {
	payload := cloneMap(raw)
	if payload == nil {
		payload = make(map[string]any)
	}
	for key := range nativeToolDeniedPayloadKeys {
		delete(payload, key)
	}
	if _, typedPayload := definition.Payload["type"]; !typedPayload {
		delete(payload, "type")
	}
	for _, key := range definition.rawTypeFieldKeys {
		if _, canonical := definition.Payload[key]; canonical {
			continue
		}
		if alias, ok := payload[key].(map[string]any); ok {
			canonical := cloneMap(alias)
			if configured, ok := payload[definition.Type].(map[string]any); ok {
				mergePayload(canonical, configured)
			}
			payload[definition.Type] = canonical
		}
		delete(payload, key)
	}
	mergePayload(payload, definition.Payload)
	return payload
}

func mergePayload(dst map[string]any, src map[string]any) {
	for key, value := range src {
		srcMap, srcIsMap := value.(map[string]any)
		dstMap, dstIsMap := dst[key].(map[string]any)
		if srcIsMap && dstIsMap {
			mergePayload(dstMap, srcMap)
			continue
		}
		dst[key] = cloneValue(value)
	}
}

// PricingDefinitions 返回内置默认原生工具计费展示目录。
func MergeDefinitions(extra []Definition) []Definition {
	result := Definitions()
	seen := make(map[string]struct{}, len(result)+len(extra))
	for _, definition := range result {
		seen[definitionIdentity(definition)] = struct{}{}
	}
	for _, definition := range extra {
		normalized, ok := normalizeDefinition(definition)
		if !ok {
			continue
		}
		identity := definitionIdentity(normalized)
		if _, exists := seen[identity]; exists {
			continue
		}
		seen[identity] = struct{}{}
		result = append(result, normalized)
	}
	return result
}

func definitionIdentity(definition Definition) string {
	return strings.Join([]string{
		strings.TrimSpace(definition.Protocol),
		strings.TrimSpace(definition.Key),
		strings.TrimSpace(definition.Type),
	}, "\x00")
}

func normalizeDefinition(definition Definition) (Definition, bool) {
	definition.Protocol = strings.TrimSpace(definition.Protocol)
	definition.Provider = strings.TrimSpace(definition.Provider)
	definition.Type = strings.TrimSpace(definition.Type)
	definition.Key = strings.TrimSpace(definition.Key)
	definition.Label = strings.TrimSpace(definition.Label)
	definition.Description = strings.TrimSpace(definition.Description)
	definition.RiskLevel = strings.TrimSpace(definition.RiskLevel)
	if definition.Type == "" {
		definition.Type = strings.TrimSpace(stringValue(definition.Payload["type"]))
	}
	if definition.Key == "" || definition.Protocol == "" || definition.Type == "" {
		return Definition{}, false
	}
	if definition.Provider == "" {
		definition.Provider = "Custom"
	}
	if definition.Label == "" {
		definition.Label = definition.Type
	}
	if definition.Description == "" {
		definition.Description = definition.Type
	}
	if definition.Payload == nil {
		definition.Payload = map[string]any{"type": definition.Type}
	}
	definition.UsageAliases = normalizeStringList(definition.UsageAliases)
	return definition, true
}

// DefinitionsFromCapabilitiesJSON 读取模型能力 JSON 中由管理员声明的官方原生工具。
func DefinitionsFromCapabilitiesJSON(raw string) []Definition {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil
	}
	var payload struct {
		NativeTools []struct {
			Key            string         `json:"key"`
			ToolKey        string         `json:"toolKey"`
			Protocol       string         `json:"protocol"`
			Protocols      []string       `json:"protocols"`
			Provider       string         `json:"provider"`
			Type           string         `json:"type"`
			Label          string         `json:"label"`
			Description    string         `json:"description"`
			Payload        map[string]any `json:"payload"`
			DefaultEnabled bool           `json:"defaultEnabled"`
			RiskLevel      string         `json:"riskLevel"`
			UsageAliases   []string       `json:"usageAliases"`
			Enabled        *bool          `json:"enabled"`
		} `json:"nativeTools"`
	}
	if err := json.Unmarshal([]byte(value), &payload); err != nil {
		return nil
	}
	definitions := make([]Definition, 0, len(payload.NativeTools))
	for _, item := range payload.NativeTools {
		if item.Enabled != nil && !*item.Enabled {
			continue
		}
		key := strings.TrimSpace(item.Key)
		if key == "" {
			key = strings.TrimSpace(item.ToolKey)
		}
		protocols := nativeToolProtocols(item.Protocols, item.Protocol)
		for _, protocol := range protocols {
			definition, ok := normalizeDefinition(Definition{
				Protocol:       protocol,
				Provider:       item.Provider,
				Type:           item.Type,
				Key:            key,
				Label:          item.Label,
				Description:    item.Description,
				Payload:        cloneMap(item.Payload),
				DefaultEnabled: item.DefaultEnabled,
				RiskLevel:      item.RiskLevel,
				UsageAliases:   item.UsageAliases,
			})
			if ok {
				definitions = append(definitions, definition)
			}
		}
	}
	return definitions
}

func nativeToolProtocols(values []string, single string) []string {
	protocols := make([]string, 0, len(values)+1)
	seen := make(map[string]struct{}, len(values)+1)
	add := func(value string) {
		value = strings.TrimSpace(value)
		if value == "" {
			return
		}
		if _, exists := seen[value]; exists {
			return
		}
		seen[value] = struct{}{}
		protocols = append(protocols, value)
	}
	for _, value := range values {
		add(value)
	}
	add(single)
	return protocols
}

func normalizeStringList(values []string) []string {
	result := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}

// DefaultPricingJSON 返回原生工具默认计费配置 JSON。
func inferToolTypeFromRawKeys(protocol string, raw map[string]any) string {
	for _, definition := range definitions {
		if definition.Protocol != protocol {
			continue
		}
		for _, key := range definition.rawTypeFieldKeys {
			if _, ok := raw[key]; ok {
				return definition.Type
			}
		}
	}
	return ""
}

func cloneDefinition(definition Definition) Definition {
	definition.Payload = cloneMap(definition.Payload)
	definition.UsageAliases = append([]string(nil), definition.UsageAliases...)
	definition.rawTypeFieldKeys = append([]string(nil), definition.rawTypeFieldKeys...)
	return definition
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for key, value := range src {
		dst[key] = cloneValue(value)
	}
	return dst
}

func cloneValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return cloneMap(typed)
	case []string:
		return append([]string(nil), typed...)
	case []any:
		items := make([]any, len(typed))
		for index, item := range typed {
			items[index] = cloneValue(item)
		}
		return items
	default:
		return typed
	}
}

func stringValue(value any) string {
	if typed, ok := value.(string); ok {
		return typed
	}
	return ""
}
