package conversation

import (
	"encoding/json"
	"strings"

	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
)

// reasoningEffortOptionKey 是请求 options 中的规范推理档位键，由后端按模型推理能力翻译成原生参数。
const reasoningEffortOptionKey = "reasoning_effort"

// anthropicDefaultMaxTokens 与 Anthropic 适配器未显式设置 max_tokens 时的默认值保持一致，
// 用于把 budget_tokens 钳制在 max_tokens 之内。
const anthropicDefaultMaxTokens = 64000

// resolveChatModelOptions 仅在请求省略 options 时使用整份模型默认值，然后应用控件及站点透传策略。
func resolveChatModelOptions(options map[string]any, protocol string, cfg modelOptionPolicyConfig) (map[string]any, string) {
	if strings.TrimSpace(cfg.Mode) == modelOptionPolicyDisabled {
		return nil, ""
	}
	protocolKey := modelOptionPolicyProtocolKey(protocol)
	capabilitiesJSON := cfg.ModelCapabilitiesJSON
	capability, source := domainchannel.ResolveReasoningCapability(protocolKey, capabilitiesJSON, cfg.CatalogReasoning)
	useDefaults := options == nil
	result := make(map[string]any)
	if useDefaults {
		result = modelCapabilityDefaultOptions(capabilitiesJSON, protocolKey)
	}
	reasoningSelection, reasoningLevelFromPatch, reasoningPatched := "", "", false
	reasoningDefault := ""
	for _, control := range domainchannel.ResolveModelControls(capabilitiesJSON, []string{protocolKey}, capability, source) {
		value, selected := control.NormalizeValue(cfg.Controls[control.ID])
		selected = selected && !control.Locked && !control.Hidden
		if !selected {
			if !useDefaults {
				continue
			}
			value = control.Default
		}
		if control.Kind == domainchannel.ModelControlKindReasoning {
			if !modelControlUsesPatches(control) {
				if selected {
					reasoningSelection = value
				} else if source != domainchannel.ReasoningSourceCatalog {
					reasoningDefault = value
				}
				continue
			}
			if value == "" {
				continue
			}
			reasoningPatched = true
			if level, canonical := domainchannel.NormalizeReasoningLevel(value); canonical {
				reasoningLevelFromPatch = level
			}
		}
		applyModelControlValue(result, protocolKey, control, value)
	}

	rawOptions := cloneModelOptionMap(options)
	if !isReasoningEffortNativeChatProtocol(protocolKey) || (capability != nil && capability.Format != domainchannel.ReasoningFormatOpenAI) {
		if reasoningSelection == "" {
			// 兼容旧客户端与「以指定档位重新生成」使用的协议无关档位。
			if text, ok := rawOptions[reasoningEffortOptionKey].(string); ok {
				reasoningSelection, _ = domainchannel.NormalizeReasoningLevel(text)
			}
		}
		delete(rawOptions, reasoningEffortOptionKey)
		if defaultLevel, valid := domainchannel.NormalizeReasoningLevel(modelOptionStringValue(result[reasoningEffortOptionKey])); valid {
			reasoningDefault = defaultLevel
		}
		delete(result, reasoningEffortOptionKey)
	}
	mergeModelOptionMap(result, rawOptions)

	level := reasoningLevelFromPatch
	if capability != nil && !reasoningPatched {
		if selectedLevel, valid := domainchannel.NormalizeReasoningLevel(reasoningSelection); valid {
			level = capability.ResolveLevel(selectedLevel)
			result = applyReasoningEffortTranslation(result, protocolKey, *capability, level)
		} else if signal, ok := domainchannel.DetectReasoningNativeSignal(protocolKey, result); ok {
			if nativeLevel := signal.LevelFor(capability); capability.HasLevel(nativeLevel) {
				level = nativeLevel
			}
		} else if reasoningSelection == "" {
			if defaultLevel, valid := domainchannel.NormalizeReasoningLevel(reasoningDefault); valid {
				level = capability.ResolveLevel(defaultLevel)
				result = applyReasoningEffortTranslation(result, protocolKey, *capability, level)
			}
		}
	}
	return applyModelOptionPolicy(result, protocolKey, cfg, useDefaults), level
}

func isReasoningEffortNativeChatProtocol(protocolKey string) bool {
	return protocolKey == domainchannel.ReasoningProtocolOpenAIChat || protocolKey == domainchannel.ReasoningProtocolOpenRouterChat
}

// modelControlUsesPatches 判断控件是否由管理员参数片段驱动；自动生成的思考强度控件没有片段。
func modelControlUsesPatches(control domainchannel.ModelControl) bool {
	for _, option := range control.Options {
		if option.Patch != nil || len(option.Patches) > 0 {
			return true
		}
	}
	return false
}

// applyModelControlValue 把用户选择的控件值写入参数。
func applyModelControlValue(options map[string]any, protocolKey string, control domainchannel.ModelControl, value string) {
	if value == "" {
		return
	}
	switch control.Type {
	case domainchannel.ModelControlTypeNumber:
		if number, ok := control.NumberValue(value); ok {
			var typed any = number
			if control.Integer || number == float64(int64(number)) {
				typed = int64(number)
			}
			writeModelOptionPath(options, splitModelOptionPath(control.Path), typed)
		}
	default:
		if option, ok := control.Option(value); ok {
			applyModelControlPatch(options, option.PatchFor(protocolKey))
		}
	}
}

// applyModelControlPatch 把参数片段深度合并进参数：对象逐层合并，其他值整体替换，null 删除该键。
func applyModelControlPatch(options map[string]any, patch map[string]any) {
	for key, value := range patch {
		if value == nil {
			delete(options, key)
			continue
		}
		if patchMap, ok := value.(map[string]any); ok {
			target, isMap := options[key].(map[string]any)
			if !isMap || target == nil {
				target = make(map[string]any, len(patchMap))
				options[key] = target
			}
			applyModelControlPatch(target, patchMap)
			continue
		}
		options[key] = modelControlPatchValue(value)
	}
}

// modelControlPatchValue 复制片段中的值，并把能力 JSON 解析得到的 json.Number 还原为整数或浮点数，
// 与用户参数的数值表示一致。
func modelControlPatchValue(value any) any {
	switch typed := value.(type) {
	case json.Number:
		if integer, err := typed.Int64(); err == nil {
			return integer
		}
		if number, err := typed.Float64(); err == nil {
			return number
		}
		return typed.String()
	case map[string]any:
		result := make(map[string]any, len(typed))
		for key, item := range typed {
			result[key] = modelControlPatchValue(item)
		}
		return result
	case []any:
		result := make([]any, len(typed))
		for index, item := range typed {
			result[index] = modelControlPatchValue(item)
		}
		return result
	}
	return value
}

// applyReasoningEffortTranslation 删除规范键与冲突的原生推理键，再写入该格式在协议上的原生形式。
func applyReasoningEffortTranslation(
	options map[string]any,
	protocolKey string,
	capability domainchannel.ReasoningCapability,
	level string,
) map[string]any {
	if options == nil {
		options = make(map[string]any)
	}
	isChat := protocolKey == domainchannel.ReasoningProtocolOpenAIChat || protocolKey == domainchannel.ReasoningProtocolOpenRouterChat
	if capability.Format != domainchannel.ReasoningFormatOpenAI || !isChat {
		delete(options, reasoningEffortOptionKey)
	}
	switch capability.Format {
	case domainchannel.ReasoningFormatOpenAI:
		if isChat {
			options[reasoningEffortOptionKey] = level
			// OpenRouter Chat 同时接受统一 reasoning 对象，两者并存时以规范档位为准。
			deleteModelOptionPathPruned(options, "reasoning.effort")
			return options
		}
		writeModelOptionPath(options, []string{"reasoning", "effort"}, level)
	case domainchannel.ReasoningFormatAnthropicEffort:
		translateAnthropicEffort(options, level)
	case domainchannel.ReasoningFormatAnthropicBudget:
		translateAnthropicBudget(options, capability, level)
	case domainchannel.ReasoningFormatGeminiLevel:
		if protocolKey == domainchannel.ReasoningProtocolGeminiInteractions {
			writeModelOptionPath(options, []string{"generation_config", "thinking_level"}, level)
			return options
		}
		deleteGeminiThinkingAliases(options)
		writeModelOptionPath(options, []string{"generationConfig", "thinkingConfig", "thinkingLevel"}, level)
	case domainchannel.ReasoningFormatGeminiBudget:
		deleteGeminiThinkingAliases(options)
		budget := 0
		if level != domainchannel.ReasoningLevelNone {
			budget = capability.Budgets[level]
		}
		writeModelOptionPath(options, []string{"generationConfig", "thinkingConfig", "thinkingBudget"}, budget)
	case domainchannel.ReasoningFormatQwen:
		if level == domainchannel.ReasoningLevelNone {
			options["enable_thinking"] = false
			delete(options, "thinking_budget")
			return options
		}
		options["enable_thinking"] = true
		if budget, ok := capability.Budgets[level]; ok {
			options["thinking_budget"] = budget
		} else {
			delete(options, "thinking_budget")
		}
	case domainchannel.ReasoningFormatToggle:
		thinkingType := "enabled"
		if level == domainchannel.ReasoningLevelNone {
			thinkingType = "disabled"
		}
		options["thinking"] = map[string]any{"type": thinkingType}
	}
	return options
}

// deleteAnthropicThinkingAliases 删除会在 Anthropic 适配器里覆盖 thinking 的兼容别名。
func deleteAnthropicThinkingAliases(options map[string]any) {
	delete(options, "enable_thinking")
	delete(options, "budget_tokens")
}

func translateAnthropicEffort(options map[string]any, level string) {
	deleteAnthropicThinkingAliases(options)
	// 顶层 effort 是 output_config.effort 的兼容别名，由规范档位接管。
	delete(options, "effort")
	if level == domainchannel.ReasoningLevelNone {
		options["thinking"] = map[string]any{"type": "disabled"}
		delete(options, "thinking_display")
		deleteModelOptionPathPruned(options, "output_config.effort")
		return
	}
	writeModelOptionPath(options, []string{"output_config", "effort"}, level)
	thinking, ok := options["thinking"].(map[string]any)
	if !ok {
		options["thinking"] = map[string]any{"type": "adaptive"}
		return
	}
	thinkingType := strings.TrimSpace(modelOptionStringValue(thinking["type"]))
	if thinkingType == "" || thinkingType == "disabled" {
		thinking["type"] = "adaptive"
		delete(thinking, "budget_tokens")
	}
}

func translateAnthropicBudget(options map[string]any, capability domainchannel.ReasoningCapability, level string) {
	deleteAnthropicThinkingAliases(options)
	if level == domainchannel.ReasoningLevelNone {
		options["thinking"] = map[string]any{"type": "disabled"}
		delete(options, "thinking_display")
		return
	}
	thinking := map[string]any{
		"type":          "enabled",
		"budget_tokens": clampAnthropicThinkingBudget(capability.Budgets[level], anthropicRequestMaxTokens(options)),
	}
	if existing, ok := options["thinking"].(map[string]any); ok {
		if display, exists := existing["display"]; exists {
			thinking["display"] = display
		}
	}
	options["thinking"] = thinking
}

// anthropicRequestMaxTokens 复刻 Anthropic 适配器读取 max_tokens 的优先级。
func anthropicRequestMaxTokens(options map[string]any) int {
	for _, key := range []string{"max_output_tokens", "max_tokens"} {
		if value, ok := modelParamIntFromOption(options[key]); ok && value > 0 {
			return value
		}
	}
	return anthropicDefaultMaxTokens
}

// clampAnthropicThinkingBudget 把预算钳制到 [1024, max_tokens-1]；max_tokens 过小时以协议下限为准，
// 让上游返回明确的参数错误而不是静默关闭思考。
func clampAnthropicThinkingBudget(budget int, maxTokens int) int {
	if upper := maxTokens - 1; budget > upper {
		budget = upper
	}
	if budget < domainchannel.AnthropicMinThinkingBudget {
		budget = domainchannel.AnthropicMinThinkingBudget
	}
	return budget
}

// deleteGeminiThinkingAliases 删除 Gemini 适配器会合并进 thinkingConfig 的档位/预算别名，
// thinkingLevel 与 thinkingBudget 在上游互斥，统一由规范档位写入其一。
func deleteGeminiThinkingAliases(options map[string]any) {
	for _, key := range []string{"thinking_level", "thinkingLevel", "thinking_budget", "thinkingBudget", "budget_tokens"} {
		delete(options, key)
	}
	for _, parent := range []string{"thinkingConfig", "generationConfig.thinkingConfig", "generation_config.thinkingConfig"} {
		for _, key := range []string{"thinkingLevel", "thinkingBudget", "thinking_level", "thinking_budget", "budget_tokens"} {
			deleteModelOptionPathPruned(options, parent+"."+key)
		}
	}
}

// deleteModelOptionPathPruned 删除点分路径上的值，并清理因此变空的父级对象，避免下发空对象。
func deleteModelOptionPathPruned(options map[string]any, dotted string) {
	path := splitModelOptionPath(dotted)
	if len(path) == 0 {
		return
	}
	pruneModelOptionPath(options, path)
}

func pruneModelOptionPath(current map[string]any, path []string) {
	if len(path) == 1 {
		delete(current, path[0])
		return
	}
	child, ok := current[path[0]].(map[string]any)
	if !ok {
		return
	}
	pruneModelOptionPath(child, path[1:])
	if len(child) == 0 {
		delete(current, path[0])
	}
}
