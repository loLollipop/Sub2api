//go:build unit

package service

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestTransportCancellationOrigin(t *testing.T) {
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelDeadline := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelDeadline()
	for _, tc := range []struct {
		name            string
		caller, request context.Context
		cause           error
		client          bool
	}{
		{"upstream cancel", context.Background(), context.Background(), context.Canceled, false},
		{"upstream timeout", context.Background(), context.Background(), context.DeadlineExceeded, false},
		{"caller canceled", canceled, context.Background(), context.Canceled, true},
		{"request canceled while caller detached", context.Background(), canceled, context.Canceled, true},
		{"caller deadline", expired, context.Background(), context.DeadlineExceeded, true},
		{"request deadline while caller detached", context.Background(), expired, context.DeadlineExceeded, true},
		{"deadline does not prove cancellation", context.Background(), expired, context.Canceled, false},
		{"cancellation does not prove deadline", context.Background(), canceled, context.DeadlineExceeded, false},
	} {
		for _, path := range []string{"openai", "anthropic", "gateway"} {
			t.Run(tc.name+"/"+path, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil).WithContext(tc.request)
				repo := &anthropicTransportErrorRepoStub{}
				account := &Account{ID: 7, Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
				cause := fmt.Errorf("transport: %w", tc.cause)
				var err error
				switch path {
				case "openai":
					err = (&OpenAIGatewayService{accountRepo: repo}).handleOpenAIUpstreamTransportError(tc.caller, c, account, cause, false)
				case "anthropic":
					err = (&GatewayService{accountRepo: repo}).handleAnthropicUpstreamTransportError(tc.caller, c, account, "https://api.example.test", false, cause)
				default:
					err = (&GatewayService{accountRepo: repo}).handleUpstreamTransportError(tc.caller, c, account, cause, OpsUpstreamErrorEvent{})
				}
				require.Error(t, err)
				var failover *UpstreamFailoverError
				require.Equal(t, !tc.client, errors.As(err, &failover))
				if failover != nil {
					require.Equal(t, http.StatusBadGateway, failover.StatusCode)
				}
				require.Zero(t, repo.calls, "transient cancellation must not evict an account")
				require.False(t, c.Writer.Written(), "handler owns the final response")
			})
		}
	}
}

func TestUpstreamCancellationNeverReplaysAcceptedPluginWork(t *testing.T) {
	c, _ := newOpenAITransportErrTestContext()
	plugin := &PluginTransportError{Code: "CANCELED", Message: "canceled", RequestSent: true}
	cause := errors.Join(plugin, context.Canceled)
	err := (&OpenAIGatewayService{}).handleOpenAIUpstreamTransportError(context.Background(), c, &Account{ID: 7, Platform: PlatformOpenAI}, cause, false)
	require.ErrorIs(t, err, ErrUpstreamContextCanceled)
	require.NotErrorIs(t, err, context.Canceled)
	var failover *UpstreamFailoverError
	require.NotErrorAs(t, err, &failover)
}
