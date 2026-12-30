//go:build unit

package service

import (
	"context"
	"errors"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestStreamUsageLimitClassification(t *testing.T) {
	for _, tc := range []struct {
		body string
		want int
	}{
		{`{"response":{"error":{"code":"usage_limit_reached"}}}`, 429},
		{`{"error":{"type":"usage_limit_reached"}}`, 429},
		{`{"error":{"code":"usage_limit_reached","status_code":503}}`, 503},
		{`{"error":{"type":"rate_limit_error"}}`, 429},
		{`{"error":{"type":"upstream_error","message":"usage_limit_reached"}}`, 502},
	} {
		require.Equal(t, tc.want, openAIStreamFailureStatus([]byte(tc.body), "try again later"), tc.body)
	}
}

type monotonic429Repo struct {
	rateLimit429AccountRepoStub
	extensions int
	scopes     []string
}

func (r *monotonic429Repo) SetRateLimitedIfLater(_ context.Context, id int64, until time.Time) error {
	r.extensions++
	if until.After(r.lastRateLimitReset) {
		r.lastRateLimitReset = until
	}
	return nil
}
func (r *monotonic429Repo) SetModelRateLimitIfLater(_ context.Context, id int64, scope string, until time.Time, reason ...string) error {
	r.scopes = append(r.scopes, scope)
	return nil
}

func TestFallback429PreservesConcurrentLongerWindow(t *testing.T) {
	repo := &monotonic429Repo{}
	svc := &RateLimitService{accountRepo: repo}
	a := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	later := time.Now().Add(30 * time.Minute)
	repo.lastRateLimitReset = later
	svc.apply429FallbackRateLimit(context.Background(), a, "no_reset_time")
	require.Equal(t, 1, repo.extensions)
	require.Zero(t, repo.rateLimitCalls)
	require.Equal(t, later, repo.lastRateLimitReset)
	a.RateLimitResetAt = &later
	svc.apply429FallbackRateLimit(context.Background(), a, "reset_parse_failed")
	require.Equal(t, 1, repo.extensions)
	require.Zero(t, repo.rateLimitCalls)
}

func TestFallback429UsesAtomicModelScope(t *testing.T) {
	ctx := context.Background()
	repo := &monotonic429Repo{}
	svc := &RateLimitService{accountRepo: repo}
	a := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	body := []byte(`{"error":{"type":"rate_limit_exceeded","message":"Rate limit reached for gpt-image-2-codex (for limit gpt-image) on input-images per min."}}`)
	require.True(t, svc.HandleOpenAIImageRateLimit(ctx, a, http.StatusTooManyRequests, http.Header{}, body))
	require.True(t, svc.HandleOpenAICodexSparkRateLimit(ctx, a, "gpt-5.3-codex-spark", http.StatusTooManyRequests, http.Header{}, nil))
	require.Equal(t, []string{openAIImageGenerationRateLimitKey, "gpt-5.3-codex-spark"}, repo.scopes)
	require.Zero(t, repo.rateLimitCalls)
	require.Zero(t, repo.extensions)
}

func TestUsageLimitPreludeWaitsForTerminalBeforeReplay(t *testing.T) {
	for _, pass := range []bool{false, true} {
		for _, tc := range []struct {
			name, terminal string
			wantRetry      bool
		}{
			{"standalone", "", true},
			{"failed-without-usage", `{"type":"response.failed","response":{"id":"resp_quota","error":{"code":"usage_limit_reached"}}}`, true},
			{"failed-with-usage", `{"type":"response.failed","response":{"id":"resp_quota","error":{"code":"usage_limit_reached"},"usage":{"input_tokens":8,"output_tokens":3}}}`, false},
		} {
			t.Run(map[bool]string{false: "native/", true: "passthrough/"}[pass]+tc.name, func(t *testing.T) {
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize}}}
				c, _ := financialContext("/v1/responses")
				data := "event: error\ndata: " + `{"type":"error","error":{"type":"usage_limit_reached"}}` + "\n\n"
				if tc.terminal != "" {
					data += "event: response.failed\ndata: " + tc.terminal + "\n\n"
				}
				resp := &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(data))}
				account := &Account{ID: 42, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
				var err error
				var usage *OpenAIUsage
				if pass {
					res, e := svc.handleStreamingResponsePassthrough(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
					err = e
					if res != nil {
						usage = res.usage
					}
				} else {
					res, e := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, time.Now(), "model", "model")
					err = e
					if res != nil {
						usage = res.usage
					}
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.Equal(t, tc.wantRetry, errors.As(err, &failover))
				if tc.wantRetry {
					require.Equal(t, 429, failover.StatusCode)
					require.False(t, c.Writer.Written())
				} else {
					require.NotNil(t, usage)
					require.Equal(t, 8, usage.InputTokens)
					require.Equal(t, 3, usage.OutputTokens)
					require.True(t, c.Writer.Written())
				}
			})
		}
	}
}
