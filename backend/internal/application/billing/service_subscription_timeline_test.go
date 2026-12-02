package billing

import (
	"context"
	"testing"

	domainbilling "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/billing"
)

func TestReserveUsageBalanceUsesRepositoryFallbackWhenPrepaidIsDisabled(t *testing.T) {
	repo := &billingRepositoryStub{
		mode:           "usage",
		prepaidNanousd: 0,
		pricing: &domainbilling.ModelPricing{
			PlatformModelName:       "gpt-test",
			Currency:                "USD",
			InputNanousdPerMTokens:  1,
			OutputNanousdPerMTokens: 1,
		},
	}
	service := NewService(repo)

	authorization, err := service.AuthorizeUsage(context.Background(), 1, "gpt-test", "run_default_budget")
	if err != nil {
		t.Fatalf("AuthorizeUsage() error = %v", err)
	}
	if authorization == nil || authorization.Reservation == nil || repo.reservationRequest == nil {
		t.Fatalf("authorization = %+v, request = %+v", authorization, repo.reservationRequest)
	}
	if repo.reservationRequest.Mode != "usage" || repo.reservationRequest.RequestedNanousd != 0 {
		t.Fatalf("reservation request = %+v, want usage fallback budget", repo.reservationRequest)
	}
}
