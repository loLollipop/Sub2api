package service

import (
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAICompactFallbackPlatformIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	svc := &OpenAIGatewayService{cfg: &config.Config{Gateway: config.GatewayConfig{OpenAICompactModel: "global-compact"}}}
	for _, tt := range []struct {
		name    string
		account *Account
		want    string
	}{
		{"nil account", nil, "global-compact"},
		{"OpenAI", &Account{Platform: PlatformOpenAI}, "global-compact"},
		{"DeepSeek without mapping", &Account{Platform: PlatformDeepseek}, ""},
		{"Kimi without mapping", &Account{Platform: PlatformKimi}, ""},
		{"Zhipu unrelated mapping", &Account{Platform: PlatformZhipu, Credentials: map[string]any{
			"model_mapping": map[string]any{"glm-*": "glm-5.4"},
		}}, ""},
		{"Zhipu explicit global alias", &Account{Platform: PlatformZhipu, Credentials: map[string]any{
			"model_mapping": map[string]any{"global-compact": "glm-5.4"},
		}}, "glm-5.4"},
		{"Kimi wildcard alias", &Account{Platform: PlatformKimi, Credentials: map[string]any{
			"model_mapping": map[string]any{"global-*": "kimi-latest"},
		}}, "kimi-latest"},
		{"account compact rule wins", &Account{Platform: PlatformDeepseek, Credentials: map[string]any{
			"compact_model_mapping": map[string]any{"client-model": "account-compact"},
		}}, "account-compact"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, svc.resolveOpenAICompactFallbackModel(tt.account, "client-model"))
			body := []byte(`{"model":"client-model","input":[]}`)
			c := newOpenAICompactFallbackTestContext(t, "/v1/responses/compact")
			retryBody, model, retry := svc.prepareOpenAICompactFallbackRetry(c, tt.account, "client-model", body,
				http.StatusNotFound, "model not found", []byte(`{"error":{"code":"model_not_found"}}`), false)
			require.Equal(t, tt.want != "", retry)
			require.Equal(t, tt.want, model)
			if retry {
				require.Equal(t, tt.want, gjson.GetBytes(retryBody, "model").String())
			} else {
				require.Equal(t, body, retryBody)
			}
		})
	}
}
