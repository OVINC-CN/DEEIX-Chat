package channel

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	domainchannel "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/domain/channel"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/cache/memory"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/config"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/llm"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/repository"
)

type routeResolutionRepositoryStub struct {
	repository.ChannelRepository
	model  domainchannel.PlatformModel
	routes []repository.ChannelUpstreamRouteRow
}

func TestLocalAPIKeyCounterIsScopedToService(t *testing.T) {
	first := &Service{}
	second := &Service{}

	if index := first.nextLocalAPIKeyIndex(7); index != 0 {
		t.Fatalf("first index = %d, want 0", index)
	}
	if index := first.nextLocalAPIKeyIndex(7); index != 1 {
		t.Fatalf("second index = %d, want 1", index)
	}
	if index := second.nextLocalAPIKeyIndex(7); index != 0 {
		t.Fatalf("independent service index = %d, want 0", index)
	}
}

func (r *routeResolutionRepositoryStub) GetActiveModelByName(context.Context, string) (*domainchannel.PlatformModel, error) {
	model := r.model
	return &model, nil
}

func (r *routeResolutionRepositoryStub) ListActiveRoutesByModel(context.Context, string) ([]repository.ChannelUpstreamRouteRow, error) {
	return append([]repository.ChannelUpstreamRouteRow(nil), r.routes...), nil
}

func (r *routeResolutionRepositoryStub) GetRateLimitDefaults(context.Context) (domainchannel.RateLimitDefaults, error) {
	return domainchannel.RateLimitDefaults{BackoffBaseSec: 5, BackoffMaxSec: 60, BackoffMultiplier: 2}, nil
}

func TestResolveRouteExcludesPreviouslyAttemptedRoutes(t *testing.T) {
	const encryptionKey = "test-data-encryption-key-32-bytes"
	apiKeysEnc, err := encryptAPIKeys(testKeyring(t, encryptionKey), `{"strategy":"failover","keys":[{"key":"sk-test","status":"active"}]}`)
	if err != nil {
		t.Fatalf("encryptAPIKeys() error = %v", err)
	}

	repo := &routeResolutionRepositoryStub{
		model: domainchannel.PlatformModel{
			ID:                10,
			PlatformModelName: "test-model",
			AccessScope:       ModelAccessScopePublic,
		},
		routes: []repository.ChannelUpstreamRouteRow{
			{
				RouteID:           1,
				UpstreamModelID:   101,
				UpstreamID:        201,
				PlatformModelID:   10,
				PlatformModelName: "test-model",
				ModelKindsJSON:    `["chat"]`,
				Protocol:          llm.AdapterOpenAIChatCompletions,
				BaseURL:           "https://first.example.com/v1",
				APIKeysEnc:        apiKeysEnc,
				BindingCode:       "first-binding",
				UpstreamModelName: "first-model",
				Weight:            1,
				RoutePriority:     1,
			},
			{
				RouteID:           2,
				UpstreamModelID:   102,
				UpstreamID:        202,
				PlatformModelID:   10,
				PlatformModelName: "test-model",
				ModelKindsJSON:    `["chat"]`,
				Protocol:          llm.AdapterOpenAIChatCompletions,
				BaseURL:           "https://second.example.com/v1",
				APIKeysEnc:        apiKeysEnc,
				BindingCode:       "second-binding",
				UpstreamModelName: "second-model",
				Weight:            1,
				RoutePriority:     1,
			},
		},
	}
	service := newTestService(
		config.Config{DataEncryptionKey: encryptionKey},
		repo,
		nil,
		memory.NewChannelCache(memory.New()),
		nil,
	)

	route, err := service.ResolveRoute(t.Context(), ResolveRouteInput{
		PlatformModelName: "test-model",
		TaskType:          TaskTypeChat,
		Scope:             RouteScopeUser,
		ExcludedRouteIDs:  []uint{0, 1, 1},
	})
	if err != nil {
		t.Fatalf("ResolveRoute() error = %v", err)
	}
	if route.RouteID != 2 {
		t.Fatalf("ResolveRoute() route ID = %d, want 2", route.RouteID)
	}
}

func TestRateLimitBackoffOnlySkipsFailedRouteAndReportsCooldown(t *testing.T) {
	const encryptionKey = "test-data-encryption-key-32-bytes"
	apiKeysEnc, err := encryptAPIKeys(testKeyring(t, encryptionKey), `{"strategy":"failover","keys":[{"key":"sk-test","status":"active"}]}`)
	if err != nil {
		t.Fatalf("encryptAPIKeys() error = %v", err)
	}
	repo := &routeResolutionRepositoryStub{
		model: domainchannel.PlatformModel{ID: 10, PlatformModelName: "test-model", AccessScope: ModelAccessScopePublic},
		routes: []repository.ChannelUpstreamRouteRow{
			{
				RouteID: 1, UpstreamModelID: 101, UpstreamID: 201, PlatformModelID: 10,
				PlatformModelName: "test-model", ModelKindsJSON: `["chat"]`, Protocol: llm.AdapterOpenAIChatCompletions,
				BaseURL: "https://example.com/v1", APIKeysEnc: apiKeysEnc, BindingCode: "first", UpstreamModelName: "first-model", Weight: 1, RoutePriority: 1,
			},
			{
				RouteID: 2, UpstreamModelID: 102, UpstreamID: 201, PlatformModelID: 10,
				PlatformModelName: "test-model", ModelKindsJSON: `["chat"]`, Protocol: llm.AdapterOpenAIChatCompletions,
				BaseURL: "https://example.com/v1", APIKeysEnc: apiKeysEnc, BindingCode: "second", UpstreamModelName: "second-model", Weight: 1, RoutePriority: 2,
			},
		},
	}
	cache := memory.NewChannelCache(memory.New())
	service := newTestService(config.Config{DataEncryptionKey: encryptionKey}, repo, nil, cache, nil)

	first, err := service.ResolveRoute(t.Context(), ResolveRouteInput{PlatformModelName: "test-model", TaskType: TaskTypeChat})
	if err != nil || first.RouteID != 1 {
		t.Fatalf("first ResolveRoute() route = %#v, error = %v", first, err)
	}
	for range 10 {
		service.MarkRouteFailure(t.Context(), first, &llm.UpstreamError{StatusCode: http.StatusBadGateway})
	}
	available, err := service.ResolveRoute(t.Context(), ResolveRouteInput{PlatformModelName: "test-model", TaskType: TaskTypeChat})
	if err != nil || available.RouteID != first.RouteID {
		t.Fatalf("repeated upstream failures changed route availability: route = %#v, error = %v", available, err)
	}
	service.MarkRouteFailure(t.Context(), first, &llm.UpstreamError{StatusCode: http.StatusTooManyRequests})

	second, err := service.ResolveRoute(t.Context(), ResolveRouteInput{PlatformModelName: "test-model", TaskType: TaskTypeChat})
	if err != nil || second.RouteID != 2 {
		t.Fatalf("second ResolveRoute() route = %#v, error = %v", second, err)
	}
	service.MarkRouteFailure(t.Context(), second, &llm.UpstreamError{StatusCode: http.StatusTooManyRequests})

	_, err = service.ResolveRoute(t.Context(), ResolveRouteInput{PlatformModelName: "test-model", TaskType: TaskTypeChat})
	var limitedErr *RoutesRateLimitedError
	if !errors.As(err, &limitedErr) || limitedErr.RetryAfter <= 0 {
		t.Fatalf("ResolveRoute() error = %#v, want route rate-limit error", err)
	}

	service.MarkRouteSuccess(t.Context(), first)
	recovered, err := service.ResolveRoute(t.Context(), ResolveRouteInput{PlatformModelName: "test-model", TaskType: TaskTypeChat})
	if err != nil || recovered.RouteID != 1 {
		t.Fatalf("recovered ResolveRoute() route = %#v, error = %v", recovered, err)
	}
}

func TestUpstreamRetryAfterSecondsSupportsSecondsAndHTTPDate(t *testing.T) {
	now := time.Date(2026, time.August, 26, 12, 0, 0, 0, time.UTC)
	withHeader := func(value string) error {
		return &llm.UpstreamError{StatusCode: http.StatusTooManyRequests, Debug: &llm.UpstreamDebugSnapshot{
			Response: llm.UpstreamDebugResponse{Headers: map[string]string{"retry-after": value}},
		}}
	}
	if got := upstreamRetryAfterSeconds(withHeader("12"), now); got != 12 {
		t.Fatalf("seconds Retry-After = %d, want 12", got)
	}
	if got := upstreamRetryAfterSeconds(withHeader(now.Add(25*time.Second).Format(http.TimeFormat)), now); got != 25 {
		t.Fatalf("date Retry-After = %d, want 25", got)
	}
}

func TestMergeHeaderJSONRouteOverridesHeaderCaseInsensitively(t *testing.T) {
	merged := mergeHeaderJSON(
		`{"X-Conversation-Id":"upstream","X-Static":"fixed"}`,
		`{"x-conversation-id":"route"}`,
	)
	var headers map[string]string
	if err := json.Unmarshal([]byte(merged), &headers); err != nil {
		t.Fatalf("unmarshal merged headers: %v", err)
	}
	if len(headers) != 2 {
		t.Fatalf("expected two merged headers, got %#v", headers)
	}
	if got := headers["x-conversation-id"]; got != "route" {
		t.Fatalf("expected route header to override upstream casing, got %q", got)
	}
	if got := headers["X-Static"]; got != "fixed" {
		t.Fatalf("expected unrelated upstream header to remain, got %q", got)
	}
}

func TestShouldFailoverRoute(t *testing.T) {
	tests := []struct {
		name  string
		cause error
		want  bool
	}{
		{name: "nil", cause: nil, want: false},
		{name: "canceled", cause: context.Canceled, want: false},
		{name: "wrapped canceled", cause: errors.Join(errors.New("request failed"), context.Canceled), want: false},
		{name: "deadline", cause: context.DeadlineExceeded, want: true},
		{name: "EOF", cause: io.EOF, want: true},
		{name: "unexpected EOF", cause: io.ErrUnexpectedEOF, want: true},
		{name: "network", cause: &net.DNSError{IsTimeout: true}, want: true},
		{name: "accepted stream failure", cause: llm.MarkRequestAccepted(io.ErrUnexpectedEOF), want: false},
		{name: "request timeout", cause: &llm.UpstreamError{StatusCode: http.StatusRequestTimeout}, want: true},
		{name: "rate limited", cause: &llm.UpstreamError{StatusCode: http.StatusTooManyRequests}, want: true},
		{name: "server error", cause: &llm.UpstreamError{StatusCode: http.StatusBadGateway}, want: true},
		{name: "bad request", cause: &llm.UpstreamError{StatusCode: http.StatusBadRequest}, want: false},
		{name: "unauthorized", cause: &llm.UpstreamError{StatusCode: http.StatusUnauthorized}, want: false},
		{name: "generic", cause: errors.New("validation failed"), want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := ShouldFailoverRoute(test.cause); got != test.want {
				t.Fatalf("ShouldFailoverRoute() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestBuildResolvedRouteSnapshotsModelIdentity(t *testing.T) {
	route := buildResolvedRoute(repository.ChannelUpstreamRouteRow{
		RouteID:           5,
		PlatformModelID:   9,
		PlatformModelName: "gpt-5.5",
		UpstreamModelID:   7,
		UpstreamID:        3,
		UpstreamName:      "OpenAI Official",
		BindingCode:       "upm_abc",
		ModelVendor:       "openai",
		ModelIcon:         "openai",
		UpstreamModelName: "gpt-5.5-20260501",
		Protocol:          "openai_responses",
	}, "sk-test")

	if route.RouteID != 5 || route.PlatformModelID != 9 || route.UpstreamModelID != 7 {
		t.Fatalf("expected route identity snapshot, got %#v", route)
	}
	if route.UpstreamModel != "gpt-5.5-20260501" {
		t.Fatalf("expected upstream model name, got %q", route.UpstreamModel)
	}
	if route.PlatformModelName != "gpt-5.5" || route.BindingCode != "upm_abc" || route.ModelVendor != "openai" || route.ModelIcon != "openai" {
		t.Fatalf("expected platform model snapshot, got %#v", route)
	}
}

func TestRouteScopeAllowsModelAccessDefaultsToUserScope(t *testing.T) {
	for _, scope := range []string{"", "unknown", RouteScopeUser} {
		if routeScopeAllowsModelAccess(scope, ModelAccessScopeInternal) {
			t.Fatalf("scope %q should not access internal model", scope)
		}
		if !routeScopeAllowsModelAccess(scope, ModelAccessScopePublic) {
			t.Fatalf("scope %q should access public model", scope)
		}
	}
}

func TestRouteScopeAllowsInternalModelForInternalScope(t *testing.T) {
	if !routeScopeAllowsModelAccess(RouteScopeInternal, ModelAccessScopeInternal) {
		t.Fatalf("internal scope should access internal model")
	}
}
