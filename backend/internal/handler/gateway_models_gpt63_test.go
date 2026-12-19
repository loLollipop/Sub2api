package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGatewayModels_GPT63DiscoveryRespectsAccountAndGroupRestrictions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name        string
		passthrough bool
		restricted  bool
		selected    []string
		wantNew     bool
	}{
		{name: "unmapped account defaults", wantNew: true},
		{name: "passthrough defaults", passthrough: true, wantNew: true},
		{name: "passthrough ignores stale mapping", passthrough: true, restricted: true, wantNew: true},
		{name: "group explicitly selects GPT63", selected: []string{"gpt-6.3-astra"}, wantNew: true},
		{name: "group excludes GPT63", selected: []string{"gpt-6.2-astra"}},
		{name: "passthrough respects group restriction", passthrough: true, selected: []string{"gpt-6.2-astra"}},
		{name: "account mapping restricts defaults", restricted: true},
		{name: "group selection cannot expand account mapping", restricted: true, selected: []string{"gpt-6.3-astra", "gpt-6.2-astra"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groupID := int64(63)
			account := service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey}
			if tc.passthrough {
				account.Extra = map[string]any{"openai_passthrough": true}
			}
			if tc.restricted {
				account.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-6.2-astra": "gpt-6.2-astra"}}
			}
			h := newGatewayModelsHandlerForTest(&gatewayModelsAccountRepoStub{byGroup: map[int64][]service.Account{groupID: {account}}})
			group := &service.Group{ID: groupID, Platform: service.PlatformOpenAI}
			if tc.selected != nil {
				group.ModelAllowlist = service.GroupModelAllowlist{Enabled: true, Models: tc.selected}
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)
			c.Set(string(middleware2.ContextKeyAPIKey), &service.APIKey{Group: group})
			h.Models(c)
			require.Equal(t, http.StatusOK, rec.Code)
			var got gatewayModelsResponseForTest
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
			ids := modelIDsForTest(got.Data)
			if tc.wantNew {
				require.Contains(t, ids, "gpt-6.3-astra")
			} else {
				require.NotContains(t, ids, "gpt-6.3-astra")
			}
			if tc.restricted && !tc.passthrough {
				require.Equal(t, []string{"gpt-6.2-astra"}, ids)
			} else if tc.selected != nil {
				require.Equal(t, tc.selected, ids)
			}
		})
	}
}
