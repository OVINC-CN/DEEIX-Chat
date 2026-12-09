package settings

import (
	"context"
	"testing"

	domainsettings "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/settings"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

type settingsSeedRepo struct {
	items map[string]domainsettings.SystemSetting
}

func newSettingsSeedRepo(items ...domainsettings.SystemSetting) *settingsSeedRepo {
	repo := &settingsSeedRepo{items: map[string]domainsettings.SystemSetting{}}
	for _, item := range items {
		repo.items[item.Namespace+":"+item.Key] = item
	}
	return repo
}

func (r *settingsSeedRepo) ListAll(context.Context) ([]domainsettings.SystemSetting, error) {
	items := make([]domainsettings.SystemSetting, 0, len(r.items))
	for _, item := range r.items {
		items = append(items, item)
	}
	return items, nil
}

func (r *settingsSeedRepo) ListByNamespace(_ context.Context, namespace string) ([]domainsettings.SystemSetting, error) {
	items := make([]domainsettings.SystemSetting, 0)
	for _, item := range r.items {
		if item.Namespace == namespace {
			items = append(items, item)
		}
	}
	return items, nil
}

func (r *settingsSeedRepo) Upsert(_ context.Context, items []domainsettings.SystemSetting) error {
	for _, item := range items {
		r.items[item.Namespace+":"+item.Key] = item
	}
	return nil
}

func (r *settingsSeedRepo) UpsertWithDescription(_ context.Context, items []domainsettings.SystemSetting) error {
	for _, item := range items {
		key := item.Namespace + ":" + item.Key
		if _, ok := r.items[key]; !ok {
			r.items[key] = item
		}
	}
	return nil
}

func (r *settingsSeedRepo) Delete(_ context.Context, namespace string, key string) error {
	delete(r.items, namespace+":"+key)
	return nil
}

func TestSeedMigratesLegacyDefaultAllowedMIMETypes(t *testing.T) {
	for _, legacy := range legacyDefaultAllowedMIMETypes {
		repo := newSettingsSeedRepo(domainsettings.SystemSetting{
			Namespace: "file",
			Key:       "allowed_mime_types",
			Value:     legacy,
			ValueType: "string",
		})
		service := NewService(repo, nil)

		if err := service.Seed(context.Background()); err != nil {
			t.Fatalf("seed settings: %v", err)
		}
		got := repo.items["file:allowed_mime_types"].Value
		if got != defaultAllowedMIMETypes {
			t.Fatalf("expected legacy MIME defaults to migrate, got %q", got)
		}
	}
}

func TestSeedKeepsCustomAllowedMIMETypes(t *testing.T) {
	custom := "image/png,text/plain"
	repo := newSettingsSeedRepo(domainsettings.SystemSetting{
		Namespace: "file",
		Key:       "allowed_mime_types",
		Value:     custom,
		ValueType: "string",
	})
	service := NewService(repo, nil)

	if err := service.Seed(context.Background()); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	got := repo.items["file:allowed_mime_types"].Value
	if got != custom {
		t.Fatalf("expected custom MIME defaults to stay unchanged, got %q", got)
	}
}

func TestSeedAddsMistralOCRDefaults(t *testing.T) {
	repo := newSettingsSeedRepo()
	service := NewService(repo, testKeyring())

	if err := service.Seed(context.Background()); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	want := map[string]string{
		"extract:mistral_ocr_base_url":        "https://api.mistral.ai/v1/ocr",
		"extract:mistral_ocr_model":           "mistral-ocr-latest",
		"extract:mistral_ocr_timeout_seconds": "60",
	}
	for key, value := range want {
		if got := repo.items[key].Value; got != value {
			t.Fatalf("%s = %q, want %q", key, got, value)
		}
	}
	if got := repo.items["extract:mistral_ocr_auth_token"]; got.Value != "" {
		t.Fatalf("Mistral OCR auth token = %q, want empty", got.Value)
	}
}

func TestSeedDefaultsToDenylistWithoutEditableRules(t *testing.T) {
	repo := newSettingsSeedRepo()
	service := NewService(repo, nil)
	if err := service.Seed(t.Context()); err != nil {
		t.Fatal(err)
	}
	items, err := service.RuntimeValuesByNamespace(t.Context(), "chat")
	if err != nil {
		t.Fatal(err)
	}
	if items["model_option_policy_mode"] != config.DefaultModelOptionPolicyMode ||
		items["model_option_allowed_paths"] != "{}" || items["model_option_denied_paths"] != "{}" {
		t.Fatalf("unexpected defaults: %#v", items)
	}
}

func TestSeedKeepsCustomModelOptionAllowedPaths(t *testing.T) {
	custom := `{"default":["temperature"],"xai_responses":["reasoning.effort"]}`
	repo := newSettingsSeedRepo(domainsettings.SystemSetting{
		Namespace: "chat",
		Key:       "model_option_allowed_paths",
		Value:     custom,
		ValueType: "json",
	})
	service := NewService(repo, nil)

	if err := service.Seed(context.Background()); err != nil {
		t.Fatalf("seed settings: %v", err)
	}
	got := repo.items["chat:model_option_allowed_paths"].Value
	if got != custom {
		t.Fatalf("expected custom model option defaults to stay unchanged, got %q", got)
	}
}

func TestSeedRemovesRetiredChatAndFileSettings(t *testing.T) {
	repo := &settingsSeedRepo{items: map[string]domainsettings.SystemSetting{}}
	for _, item := range []domainsettings.SystemSetting{
		{Namespace: "chat", Key: "ui_components_enabled", Value: "true"},
		{Namespace: "chat", Key: "context_compact_enabled", Value: "true"},
		{Namespace: "file", Key: "full_context_limit_enabled", Value: "false"},
	} {
		repo.items[item.Namespace+":"+item.Key] = item
	}
	if err := NewService(repo, nil).Seed(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"chat:ui_components_enabled", "chat:context_compact_enabled", "file:full_context_limit_enabled"} {
		if _, ok := repo.items[key]; ok {
			t.Fatalf("retired setting %s was seeded", key)
		}
	}
}
