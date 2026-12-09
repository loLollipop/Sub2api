package service

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type panickingReader struct{}

func (panickingReader) Read([]byte) (int, error) {
	panic("test SSE reader panic")
}

func TestOpenAIStreamReaderRecoversPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		firstOutput int
	}{
		{name: "default async path"},
		{name: "guarded first-output path", firstOutput: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{
				MaxLineSize:                     defaultMaxLineSize,
				StreamDataIntervalTimeout:       1,
				OpenAIFirstOutputTimeoutSeconds: tc.firstOutput,
			}}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
			resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(panickingReader{})}
			account := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
			start := time.Now()
			_, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, account, start, "model", "model")
			require.Error(t, err)
			require.ErrorIs(t, err, errOpenAISSEPanic)
			var failover *UpstreamFailoverError
			require.NotErrorAs(t, err, &failover, "a reader panic is not an upstream account failure")
			require.Empty(t, rec.Body.String())
		})
	}
}

// Completed usage remains authoritative even if the reader panics immediately
// afterwards; a pre-terminal panic retains only genuinely observed usage.
func TestOpenAIStreamReaderFailureKeepsObservedUsage(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, failure := range []string{"panic", "upstream cancellation"} {
		for _, terminal := range []bool{false, true} {
			name := fmt.Sprintf("%s/terminal=%t", failure, terminal)
			t.Run(name, func(t *testing.T) {
				event := "response.in_progress"
				if terminal {
					event = "response.completed"
				}
				prefix := `data: {"type":"` + event + `","response":{"id":"resp_usage","status":"completed","usage":{"input_tokens":31,"output_tokens":7}}}` + "\n"
				var tail io.Reader = panickingReader{}
				if failure != "panic" {
					tail = iotest.ErrReader(context.Canceled)
				}
				svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{MaxLineSize: defaultMaxLineSize, StreamDataIntervalTimeout: 1}}}
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
				resp := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Body: io.NopCloser(io.MultiReader(strings.NewReader(prefix), tail))}
				result, err := svc.handleStreamingResponse(c.Request.Context(), resp, c, &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}, time.Now(), "model", "model")
				require.NotNil(t, result)
				require.Equal(t, 31, result.usage.InputTokens)
				require.Equal(t, 7, result.usage.OutputTokens)
				require.False(t, result.clientDisconnect)
				if terminal {
					require.NoError(t, err)
				} else {
					if failure == "panic" {
						require.ErrorIs(t, err, errOpenAISSEPanic)
					} else {
						require.ErrorIs(t, err, ErrUpstreamContextCanceled)
					}
					require.NotErrorIs(t, err, context.Canceled)
					var replay *UpstreamFailoverError
					require.NotErrorAs(t, err, &replay, "observed usage forbids replay")
				}
			})
		}
	}
}
