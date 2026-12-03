package redis

import (
	"testing"

	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

func TestNormalizeRateLimitBackoffParams(t *testing.T) {
	baseSec, maxSec, multiplier, retryAfterSec := normalizeRateLimitBackoffParams(repository.RateLimitBackoffParams{
		BackoffBaseSec:    90,
		BackoffMaxSec:     60,
		BackoffMultiplier: 1,
		RetryAfterSec:     120,
	})
	if baseSec != 60 || maxSec != 60 || multiplier != 2 || retryAfterSec != 60 {
		t.Fatalf(
			"normalizeRateLimitBackoffParams() = (%d, %d, %d, %d), want (60, 60, 2, 60)",
			baseSec,
			maxSec,
			multiplier,
			retryAfterSec,
		)
	}
}
