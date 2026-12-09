package nativetool

import "testing"

func TestPayloadFromOptionPreservesToolParametersAndFixesIdentity(t *testing.T) {
	_, payload, ok := PayloadFromOption("openai_responses", map[string]any{
		"type": "shell",
		"environment": map[string]any{
			"type":        "host",
			"max_runtime": "10m",
		},
	})
	if !ok {
		t.Fatal("expected shell native tool payload")
	}
	environment := payload["environment"].(map[string]any)
	if environment["type"] != "container_auto" {
		t.Fatalf("expected canonical shell environment, got %#v", payload)
	}
	if environment["max_runtime"] != "10m" {
		t.Fatalf("expected shell parameters to pass, got %#v", payload)
	}

	_, payload, ok = PayloadFromOption("google_image_generation", map[string]any{
		"googleSearch":  map[string]any{"dynamic_retrieval_config": map[string]any{"mode": "MODE_DYNAMIC"}},
		"google_search": map[string]any{"time_range_filter": "week"},
	})
	if !ok {
		t.Fatal("expected google_search native tool payload")
	}
	googleSearch := payload["google_search"].(map[string]any)
	if googleSearch["time_range_filter"] != "week" {
		t.Fatalf("expected canonical google_search payload, got %#v", payload)
	}
	if config, ok := googleSearch["dynamic_retrieval_config"].(map[string]any); !ok || config["mode"] != "MODE_DYNAMIC" {
		t.Fatalf("expected nested parameters from googleSearch alias, got %#v", payload)
	}
	if _, ok := payload["type"]; ok {
		t.Fatalf("expected Gemini field-style tool payload without type, got %#v", payload)
	}
	if _, ok := payload["googleSearch"]; ok {
		t.Fatalf("expected googleSearch alias to be normalized away, got %#v", payload)
	}

	_, payload, ok = PayloadFromOption("gemini_generate_content", map[string]any{
		"type":          "google_search",
		"google_search": nil,
	})
	if !ok {
		t.Fatal("expected google_search native tool payload from type")
	}
	if _, ok := payload["google_search"].(map[string]any); !ok {
		t.Fatalf("expected nil google_search to normalize to object, got %#v", payload)
	}
	if _, ok := payload["type"]; ok {
		t.Fatalf("expected Gemini field-style tool payload without type, got %#v", payload)
	}

	for _, item := range []string{"google_search", "code_execution", "url_context"} {
		definition, ok := Find("gemini_generate_content", item)
		if !ok {
			t.Fatalf("expected %s definition", item)
		}
		if _, ok := definition.Payload[item].(map[string]any); !ok {
			t.Fatalf("expected %s definition payload to preserve empty object, got %#v", item, definition.Payload)
		}
	}
	for _, item := range []string{"google_search", "code_execution", "url_context"} {
		definition, ok := Find("gemini_interactions", item)
		if !ok {
			t.Fatalf("expected Gemini Interactions %s definition", item)
		}
		if definition.Payload["type"] != item {
			t.Fatalf("expected Gemini Interactions %s type payload, got %#v", item, definition.Payload)
		}
	}

	for _, item := range []string{"code_execution", "url_context"} {
		_, payload, ok = PayloadFromOption("gemini_generate_content", map[string]any{
			item: map[string]any{},
		})
		if !ok {
			t.Fatalf("expected %s native tool payload", item)
		}
		if _, ok := payload[item].(map[string]any); !ok {
			t.Fatalf("expected canonical %s payload, got %#v", item, payload)
		}
		if _, ok := payload["type"]; ok {
			t.Fatalf("expected Gemini field-style tool payload without type, got %#v", payload)
		}
	}
}

func TestPayloadFromOptionRemovesSystemControlledToolFields(t *testing.T) {
	_, payload, ok := PayloadFromOption("anthropic_messages", map[string]any{
		"type":     "advisor_20260301",
		"name":     "override",
		"model":    "attacker-model",
		"headers":  map[string]any{"Authorization": "Bearer token"},
		"max_uses": 2,
	})
	if !ok {
		t.Fatal("expected advisor native tool payload")
	}
	if payload["name"] != "advisor" {
		t.Fatalf("expected advisor identity to be fixed, got %#v", payload)
	}
	if payload["max_uses"] != 2 {
		t.Fatalf("expected safe advisor parameters to pass, got %#v", payload)
	}
	if _, exists := payload["model"]; exists {
		t.Fatalf("expected advisor model override to be removed, got %#v", payload)
	}
	if _, exists := payload["headers"]; exists {
		t.Fatalf("expected advisor headers override to be removed, got %#v", payload)
	}
}

func TestModelCapabilityNativeToolsExtendPricingAndUsageCatalog(t *testing.T) {
	dynamic := DefinitionsFromCapabilitiesJSON(`{
		"nativeTools": [
			{
				"key": "custom.search_20260601",
				"provider": "Custom",
				"protocols": ["openai_responses", "xai_responses"],
				"type": "search_20260601",
				"label": "Custom Search",
				"description": "Custom hosted search.",
				"payload": {"type": "search_20260601", "enable_image_understanding": true},
				"defaultEnabled": true,
				"priceNanousd": 7000000,
				"usageAliases": ["custom_search"]
			}
		]
	}`)
	definitions := MergeDefinitions(dynamic)
	var protocols int
	for _, definition := range definitions {
		if definition.Key == "custom.search_20260601" {
			protocols++
		}
	}
	if protocols != 2 {
		t.Fatalf("expected custom native tool to expand to two protocol definitions, got %d", protocols)
	}

}
