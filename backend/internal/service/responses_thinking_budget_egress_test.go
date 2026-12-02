package service

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestResponsesThinkingBudgetRejectsExplicitCapBeforeUpstream(t *testing.T) {
	c, rec := func() (*gin.Context, *httptest.ResponseRecorder) {
		r := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(r)
		ctx.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		return ctx, r
	}()
	upstream := &httpUpstreamRecorder{}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	account := &Account{ID: 1, Platform: PlatformKimi, Type: AccountTypeAPIKey}
	result, err := svc.forwardResponsesViaNativeAnthropic(t.Context(), c, account,
		[]byte(`{"model":"claude-opus-4-6","input":"hi","max_output_tokens":8192,"reasoning":{"effort":"high"}}`), "claude-opus-4-6")
	require.ErrorIs(t, err, apicompat.ErrThinkingBudgetExceedsOutputLimit)
	require.Nil(t, result)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "invalid_request_error", gjson.Get(rec.Body.String(), "error.code").String())
	require.Contains(t, rec.Body.String(), "max_output_tokens must exceed")
	require.Contains(t, rec.Body.String(), "10240")
	require.Nil(t, upstream.lastBody, "an invalid cap must not trigger a paid request")
}
