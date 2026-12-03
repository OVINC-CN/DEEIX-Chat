package memory

import (
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

func TestRouteRateLimitBackoffIsScopedAndClearedAfterSuccess(t *testing.T) {
	cache := NewChannelCache(New())
	ctx := t.Context()
	params := repository.RateLimitBackoffParams{
		UpstreamID: 1, RouteID: 10, BackoffBaseSec: 5, BackoffMaxSec: 60, BackoffMultiplier: 2,
	}
	if err := cache.RecordRateLimitBackoff(ctx, params); err != nil {
		t.Fatalf("RecordRateLimitBackoff() error = %v", err)
	}
	if remaining, err := cache.GetRateLimitBackoff(ctx, 1, 10); err != nil || remaining <= 0 {
		t.Fatalf("limited route remaining = %s, error = %v", remaining, err)
	}
	if remaining, err := cache.GetRateLimitBackoff(ctx, 1, 11); err != nil || remaining != 0 {
		t.Fatalf("sibling route remaining = %s, error = %v", remaining, err)
	}
	if err := cache.ClearRateLimitBackoff(ctx, 1, 10); err != nil {
		t.Fatalf("ClearRateLimitBackoff() error = %v", err)
	}
	if remaining, err := cache.GetRateLimitBackoff(ctx, 1, 10); err != nil || remaining != 0 {
		t.Fatalf("cleared route remaining = %s, error = %v", remaining, err)
	}
}

func TestRateLimitBackoffHonorsBoundedRetryAfter(t *testing.T) {
	params := repository.RateLimitBackoffParams{
		BackoffBaseSec: 5, BackoffMaxSec: 60, BackoffMultiplier: 2, RetryAfterSec: 45,
	}
	if got := calculateBackoffSeconds(1, params); got != 45 {
		t.Fatalf("calculateBackoffSeconds() = %d, want 45", got)
	}
	params.RetryAfterSec = 120
	if got := calculateBackoffSeconds(1, params); got != 60 {
		t.Fatalf("bounded calculateBackoffSeconds() = %d, want 60", got)
	}
}
