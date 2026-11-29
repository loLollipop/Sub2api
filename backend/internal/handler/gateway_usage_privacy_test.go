package handler

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestUsageKeyValidityReflectsExpiryAndExhaustion(t *testing.T) {
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	for _, tc := range []struct {
		name  string
		key   service.APIKey
		valid bool
	}{
		{"active", service.APIKey{Status: "active", ExpiresAt: &future}, true},
		{"expiry timestamp", service.APIKey{Status: "active", ExpiresAt: &past}, false},
		{"quota value", service.APIKey{Status: "active", Quota: 2, QuotaUsed: 2}, false},
		{"expired status", service.APIKey{Status: "expired"}, false},
		{"exhausted status", service.APIKey{Status: "quota_exhausted"}, false},
		{"disabled", service.APIKey{Status: "disabled"}, false},
	} {
		for _, mode := range []string{"quota", "wallet", "subscription"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				key := tc.key
				h := &GatewayHandler{}
				if mode == "quota" {
					h.usageQuotaLimited(c, context.Background(), &key, nil, nil, nil)
				} else {
					if mode == "subscription" {
						key.Group = &service.Group{SubscriptionType: service.SubscriptionTypeSubscription}
					}
					h.usageUnrestricted(c, &key, &service.User{Balance: 10}, nil, nil, nil)
				}
				var response struct {
					IsValid bool `json:"isValid"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &response))
				require.Equal(t, tc.valid, response.IsValid)
			})
		}
	}
}

func TestUsageModelStatsKeepBillingAndOmitUpstreamCost(t *testing.T) {
	stats := projectUserModelStats([]usagestats.ModelStat{{Model: "public-model", Requests: 3, InputTokens: 10, OutputTokens: 5, CacheCreationTokens: 2, CacheReadTokens: 1, TotalTokens: 18, Cost: 1, ActualCost: 0.15, AccountCost: 0.09}})
	data, err := json.Marshal(stats)
	require.NoError(t, err)
	require.JSONEq(t, `[{"model":"public-model","requests":3,"input_tokens":10,"output_tokens":5,"cache_creation_tokens":2,"cache_read_tokens":1,"total_tokens":18,"cost":1,"actual_cost":0.15}]`, string(data))
}
