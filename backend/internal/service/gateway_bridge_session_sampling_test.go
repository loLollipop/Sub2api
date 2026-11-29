//go:build unit

package service

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAnthropicBridgesSampleSuccessfulSubscriptionWindows(t *testing.T) {
	for _, endpoint := range []string{"chat/completions", "responses"} {
		for _, stream := range []bool{false, true} {
			for _, tt := range []struct {
				name        string
				accountType string
				status      int
				noService   bool
				wantSample  bool
			}{
				{"oauth", AccountTypeOAuth, http.StatusOK, false, true},
				{"setup token", AccountTypeSetupToken, http.StatusCreated, false, true},
				{"api key", AccountTypeAPIKey, http.StatusOK, false, false},
				{"redirect", AccountTypeSetupToken, http.StatusFound, false, false},
				{"error", AccountTypeSetupToken, http.StatusBadRequest, false, false},
				{"no rate limit service", AccountTypeSetupToken, http.StatusOK, true, false},
			} {
				t.Run(fmt.Sprintf("%s/stream=%t/%s", endpoint, stream, tt.name), func(t *testing.T) {
					fiveReset := time.Now().Add(time.Hour).Truncate(time.Second)
					weekReset := fiveReset.Add(24 * time.Hour).Unix()
					headers := make(http.Header)
					headers.Set("anthropic-ratelimit-unified-5h-status", "allowed")
					headers.Set("anthropic-ratelimit-unified-5h-reset", strconv.FormatInt(fiveReset.Unix(), 10))
					headers.Set("anthropic-ratelimit-unified-5h-utilization", "0.23")
					headers.Set("anthropic-ratelimit-unified-7d-reset", strconv.FormatInt(weekReset, 10))
					headers.Set("anthropic-ratelimit-unified-7d-utilization", "0.41")
					responseBody := namespaceToolAnthropicStream()
					if tt.status >= 400 {
						responseBody = `{"type":"error","error":{"type":"invalid_request_error","message":"invalid input"}}`
					}
					upstream := &anthropicHTTPUpstreamRecorder{resp: &http.Response{StatusCode: tt.status, Header: headers, Body: io.NopCloser(strings.NewReader(responseBody))}}
					repo := &sessionWindowMockRepo{}
					svc := &GatewayService{cfg: &config.Config{}, httpUpstream: upstream, tlsFPProfileService: &TLSFingerprintProfileService{}}
					if !tt.noService {
						svc.rateLimitService = newRateLimitServiceForTest(repo)
					}
					account := &Account{ID: 42, Platform: PlatformAnthropic, Type: tt.accountType, Credentials: map[string]any{"access_token": "test-token", "api_key": "test-key"}}
					body := fmt.Sprintf(`{"model":"claude-sonnet-4-5","messages":[{"role":"user","content":"hello"}],"stream":%t}`, stream)
					if endpoint == "responses" {
						body = fmt.Sprintf(`{"model":"claude-sonnet-4-5","input":"hello","stream":%t}`, stream)
					}
					c, _ := gin.CreateTestContext(httptest.NewRecorder())
					c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, strings.NewReader(body))
					c.Set("api_key", &APIKey{Group: &Group{CrossProtocolConversionEnabled: true}})
					var result *ForwardResult
					var err error
					if endpoint == "responses" {
						result, err = svc.ForwardAsResponses(c.Request.Context(), c, account, []byte(body), nil)
					} else {
						result, err = svc.ForwardAsChatCompletions(c.Request.Context(), c, account, []byte(body), nil)
					}
					if tt.status >= 400 {
						require.Error(t, err)
						require.Nil(t, result)
					} else {
						require.NoError(t, err)
						require.NotNil(t, result)
						require.Equal(t, 10, result.Usage.InputTokens)
						require.Equal(t, 5, result.Usage.OutputTokens)
					}
					if !tt.wantSample {
						require.Empty(t, repo.sessionWindowCalls)
						require.Empty(t, repo.updateExtraCalls)
						return
					}
					require.Len(t, repo.sessionWindowCalls, 1)
					require.Equal(t, fiveReset.Unix(), repo.sessionWindowCalls[0].End.Unix())
					require.NotEmpty(t, repo.updateExtraCalls)
					sample := repo.updateExtraCalls[len(repo.updateExtraCalls)-1]
					require.Equal(t, account.ID, sample.ID)
					require.Equal(t, 0.23, sample.Updates["session_window_utilization"])
					require.Equal(t, 0.41, sample.Updates["passive_usage_7d_utilization"])
					require.Equal(t, weekReset, sample.Updates["passive_usage_7d_reset"])
					require.NotEmpty(t, sample.Updates["passive_usage_sampled_at"])
				})
			}
		}
	}
}
