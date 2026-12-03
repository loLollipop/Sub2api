package handler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	coderws "github.com/coder/websocket"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpenAIWSLaterTurnRevocationNeverReachesUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, scenario := range []string{"key-disabled", "key-deleted", "user-disabled", "lookup-error"} {
		t.Run(scenario, func(t *testing.T) {
			var frames atomic.Int32
			upstreamDone := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(upstreamDone)
				conn, err := coderws.Accept(w, r, nil)
				require.NoError(t, err)
				defer func() { _ = conn.CloseNow() }()
				ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
				defer cancel()
				_, _, err = conn.Read(ctx)
				require.NoError(t, err)
				frames.Add(1)
				err = conn.Write(ctx, coderws.MessageText, []byte(`{"type":"response.completed","response":{"id":"first","model":"gpt-5.1","usage":{"input_tokens":2,"output_tokens":1}}}`))
				require.NoError(t, err)
				if _, _, err := conn.Read(ctx); err == nil {
					frames.Add(1)
				}
			}))
			defer upstream.Close()
			harness := newOpenAIWSPassthroughHandlerHarness(t, upstream.URL)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			payload := []byte(`{"type":"response.create","model":"gpt-5.1","input":"hello"}`)
			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, payload))
			_, _, err := harness.clientConn.Read(ctx)
			require.NoError(t, err)
			latest := *harness.apiKey
			user := *latest.User
			latest.User = &user
			var lookupErr error
			switch scenario {
			case "key-disabled":
				latest.Status = service.StatusAPIKeyDisabled
			case "key-deleted":
				lookupErr = service.ErrAPIKeyNotFound
			case "user-disabled":
				user.Status = "disabled"
			case "lookup-error":
				lookupErr = errors.New("database unavailable")
			}
			harness.authRepo.replace(&latest, lookupErr)
			require.NoError(t, harness.clientConn.Write(ctx, coderws.MessageText, payload))
			_, _, err = harness.clientConn.Read(ctx)
			var closeErr coderws.CloseError
			require.ErrorAs(t, err, &closeErr)
			require.Equal(t, coderws.StatusPolicyViolation, closeErr.Code)
			select {
			case <-harness.handlerDone:
			case <-ctx.Done():
				t.Fatal("handler did not release connection")
			}
			select {
			case <-upstreamDone:
			case <-ctx.Done():
				t.Fatal("upstream connection was not closed")
			}
			require.EqualValues(t, 1, frames.Load(), "revoked turn must never be sent upstream")
			require.EqualValues(t, 1, atomic.LoadInt32(&harness.concurrency.releaseUserCalled))
			require.EqualValues(t, 1, atomic.LoadInt32(&harness.concurrency.releaseAccountCalled))
		})
	}
}
