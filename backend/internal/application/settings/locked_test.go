package settings

import (
	"context"
	"errors"
	"testing"

	domainsettings "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/settings"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
)

func lockedTestService(cfg config.Config) (*Service, *testSettingsRepo) {
	repo := &testSettingsRepo{byNamespace: map[string][]domainsettings.SystemSetting{
		"billing": {
			{Namespace: "billing", Key: "mode", Value: "self"},
			{Namespace: "billing", Key: "payment_providers", Value: "disabled"},
			{Namespace: "billing", Key: "display_currency", Value: "USD"},
		},
	}}
	service := NewService(repo, testKeyring())
	service.SetRuntime(config.NewRuntime(cfg))
	return service, repo
}

func TestBatchUpdateLeavesLockedKeysAloneInServerMode(t *testing.T) {
	service, _ := lockedTestService(config.Config{})
	_, err := service.BatchUpdate(context.Background(), []PatchItem{
		{Namespace: "billing", Key: "mode", Value: "usage"},
	})
	if errors.Is(err, ErrFeatureDisabled) {
		t.Fatal("server mode must not lock billing.mode")
	}
}
