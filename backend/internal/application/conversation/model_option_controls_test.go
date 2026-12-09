package conversation

import (
	"fmt"
	"testing"

	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
)

const controlsTestCapabilities = `{
	"defaultOptions": {"max_tokens": 64000, "text": {"format": "plain"}},
	"reasoning": {"format": "anthropic_effort", "levels": ["low", "high"], "default": "high"},
	"controls": [
		{"id": "verbosity", "type": "select", "default": "normal", "options": [
			{"value": "short", "patch": {"max_tokens": 1024, "text": {"verbosity": "low"}}},
			{"value": "normal"},
			{"value": "long", "patches": {"anthropic_messages": {"max_tokens": 128000}, "openai_responses": {"max_output_tokens": 128000}}}
		]},
		{"id": "fast", "type": "toggle", "on": {"patch": {"service_tier": "priority"}}, "off": {"patch": {"service_tier": null}}},
		{"id": "temperature", "type": "number", "path": "temperature", "min": 0, "max": 1, "step": 0.1},
		{"id": "pinned", "type": "select", "locked": true, "default": "a", "options": [
			{"value": "a", "patch": {"metadata": {"tier": "a"}}}, {"value": "b", "patch": {"metadata": {"tier": "b"}}}
		]}
	]
}`

func controlsPolicy(controls map[string]any) modelOptionPolicyConfig {
	policy := reasoningPolicy(controlsTestCapabilities)
	policy.Controls = controls
	return policy
}

func TestResolveChatModelOptionsAppliesControls(t *testing.T) {
	got, level := resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, controlsPolicy(nil))
	if got["max_tokens"] != float64(64000) || level != "high" {
		t.Fatalf("expected configured defaults without selections, got %#v (%q)", got, level)
	}

	got, level = resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, controlsPolicy(map[string]any{
		"verbosity":   "short",
		"fast":        true,
		"temperature": 0.3,
		"pinned":      "b",
		"reasoning":   "low",
	}))
	if level != "low" || got["max_tokens"] != int64(1024) || got["service_tier"] != "priority" || got["temperature"] != 0.3 {
		t.Fatalf("expected user controls applied, got %#v (%q)", got, level)
	}
	if text := got["text"].(map[string]any); text["format"] != "plain" || text["verbosity"] != "low" {
		t.Fatalf("expected the selected text patch with defaults, got %#v", got["text"])
	}
	if metadata := got["metadata"].(map[string]any); metadata["tier"] != "a" {
		t.Fatalf("expected the locked control default, got %#v", metadata)
	}

	got, _ = resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, controlsPolicy(map[string]any{"verbosity": "long"}))
	if got["max_tokens"] != int64(128000) || got["max_output_tokens"] != nil {
		t.Fatalf("expected protocol specific patch, got %#v", got)
	}

	// 无效的控件取值回退到已配置的默认值。
	got, level = resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, controlsPolicy(map[string]any{
		"verbosity":   "huge",
		"temperature": 5.0,
		"reasoning":   "turbo",
		"unknown":     "x",
	}))
	if got["max_tokens"] != float64(64000) || got["temperature"] != nil || level != "high" {
		t.Fatalf("expected defaults after invalid selections, got %#v (%q)", got, level)
	}
}

func TestResolveChatModelOptionsCatalogAutoSendsNothing(t *testing.T) {
	policy := reasoningPolicy(`{"controls":[{"kind":"reasoning"}]}`)
	policy.CatalogReasoning = testCatalogCapability()
	policy.Controls = map[string]any{"reasoning": "auto"}
	if got, level := resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, policy); got != nil || level != "" {
		t.Fatalf("expected auto to send nothing, got %#v (%q)", got, level)
	}
	policy.Controls = map[string]any{"reasoning": "high"}
	if got, level := resolveChatModelOptions(nil, llm.AdapterAnthropicMessages, policy); level != "high" || got["thinking"] == nil {
		t.Fatalf("expected selected catalog level to be translated, got %#v (%q)", got, level)
	}
}

func TestConfiguredReasoningEffortControls(t *testing.T) {
	for _, tc := range []struct{ protocol, path, defaults string }{
		{llm.AdapterOpenAIChatCompletions, "reasoning_effort", `{"reasoning_effort":"low"}`},
		{llm.AdapterOpenAIResponses, "reasoning.effort", `{"reasoning":{"effort":"low"}}`},
	} {
		t.Run(tc.protocol, func(t *testing.T) {
			key := modelOptionPolicyProtocolKey(tc.protocol)
			for _, locked := range []bool{false, true} {
				raw := fmt.Sprintf(`{"defaultOptions":%s,"optionControls":[{"path":%q,"type":"select","label":"Effort","options":["low","high"],"locked":%t}]}`, tc.defaults, tc.path, locked)
				capability, source := domainchannel.ResolveReasoningCapability(key, raw, nil)
				controls := domainchannel.ResolveModelControls(raw, []string{key}, capability, source)
				if len(controls) != 1 || controls[0].ID != tc.path || controls[0].Label != "Effort" || controls[0].Locked != locked {
					t.Fatalf("expected the configured control, got %#v", controls)
				}
				policy := reasoningPolicy(raw)
				policy.Controls = map[string]any{tc.path: "high"}
				got, level := resolveChatModelOptions(nil, tc.protocol, policy)
				want := "high"
				if locked {
					want = "low"
				}
				if value, _ := readModelOptionPath(got, splitModelOptionPath(tc.path)); value != want || level != want {
					t.Fatalf("expected %s=%s, got %#v (%s)", tc.path, want, got, level)
				}
			}
		})
	}
}

func testCatalogCapability() *domainchannel.ReasoningCapability {
	return &domainchannel.ReasoningCapability{Format: "anthropic_effort", Levels: []string{"low", "high"}, Default: "high"}
}
