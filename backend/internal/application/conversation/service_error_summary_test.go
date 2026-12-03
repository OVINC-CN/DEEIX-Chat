package conversation

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestMessageErrorSummaryUsesPublicApplicationMessage(t *testing.T) {
	err := fmt.Errorf("resolve model route: %w", ErrModelAccessDenied)

	if got := messageErrorSummary(err); got != ErrModelAccessDenied.Message() {
		t.Fatalf("messageErrorSummary() = %q, want %q", got, ErrModelAccessDenied.Message())
	}
	if strings.Contains(messageErrorSummary(err), ErrModelAccessDenied.Error()) {
		t.Fatalf("messageErrorSummary() leaked internal error text: %q", messageErrorSummary(err))
	}
}

func TestMessageErrorSummaryRedactsUnknownPlainError(t *testing.T) {
	err := errors.New("dial postgres with password=secret")

	if got := messageErrorSummary(err); got != "internal server error" {
		t.Fatalf("messageErrorSummary() = %q, want generic internal summary", got)
	}
}

func TestMessageErrorSummaryMapsKnownPlainSentinels(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "upstream", err: ErrUpstreamRequestFailed, want: "upstream service unavailable"},
		{name: "quota", err: ErrStorageQuotaExceeded, want: "quota exceeded"},
		{name: "tool answer", err: ErrToolRunFinalAnswerMissing, want: "tool run ended without a final answer"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := messageErrorSummary(fmt.Errorf("operation failed: %w", test.err)); got != test.want {
				t.Fatalf("messageErrorSummary() = %q, want %q", got, test.want)
			}
		})
	}
}
