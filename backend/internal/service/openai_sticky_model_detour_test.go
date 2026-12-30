package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

// Both accounts support the original model. The second also supports a
// one-off side model. Returning to the first must be an actual sticky hit.
func TestOpenAIStickyTemporaryModelDetour(t *testing.T) {
	defer resetOpenAIAdvancedSchedulerSettingCacheForTest()
	for _, tc := range []struct {
		name, advanced, weighted string
		batch, busy, gate        bool
	}{
		{"legacy", "false", "", false, false, false},
		{"legacy load", "false", "", true, false, false},
		{"legacy wait", "false", "", true, true, false},
		{"advanced", "true", "", true, false, false},
		{"advanced wait", "true", "", true, true, false},
		{"weighted", "true", "true", true, false, false},
		{"protected", "true", "", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := profitControlTestGroup(607, .30, .02)
			g.ProfitControlEnabled = tc.gate
			g.RateMultiplier = .25
			ctx := profitControlTestCtx(g)
			pool := selfOwnedTestPool(g.ID)
			pool[0].Type = AccountTypeAPIKey
			pool[0].Credentials = map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o"}}
			pool[1].Credentials = map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o", "gpt-5.1": "gpt-5.1"}}
			cache := &schedulerTestGatewayCache{}
			cfg := newSchedulerTestSubscriptionPriorityConfig()
			cfg.Gateway.Scheduling.LoadBatchEnabled = tc.batch
			svc := &OpenAIGatewayService{
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: pool}, cache: cache, cfg: cfg,
				rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService(tc.advanced, tc.weighted),
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: map[int64]bool{71: true, 72: !tc.busy}}),
			}
			const session = "temporary"
			require.NoError(t, svc.BindStickySession(ctx, &g.ID, session, 71))
			get := func(model string) *AccountSelectionResult {
				t.Helper()
				selection, _, err := svc.SelectAccountWithScheduler(ctx, &g.ID, "", session, model, nil, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.NotNil(t, selection)
				if selection.ReleaseFunc != nil {
					selection.ReleaseFunc()
				}
				return selection
			}
			side := get("gpt-5.1")
			require.Equal(t, int64(72), side.Account.ID)
			require.True(t, side.PreserveStickyBinding())
			if tc.busy {
				require.NotNil(t, side.WaitPlan)
			}
			require.Equal(t, int64(71), cache.sessionBindings["openai:"+session])
			if tc.weighted == "" {
				main := get("gpt-4o")
				require.Equal(t, int64(71), main.Account.ID)
				require.False(t, main.PreserveStickyBinding())
			}
		})
	}
}

func TestOpenAIStickyDetourRejectsInvalidBinding(t *testing.T) {
	g := profitControlTestGroup(610, .3, .02)
	svc := &OpenAIGatewayService{}
	req := OpenAIAccountScheduleRequest{GroupID: &g.ID, Platform: PlatformOpenAI, RequiredTransport: OpenAIUpstreamTransportAny, RequestedModel: "gpt-5.1"}
	pool := selfOwnedTestPool(g.ID)
	account := pool[1]
	account.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o"}}
	ctx := context.Background()
	require.True(t, svc.preserveStickyForModel(ctx, &account, req))
	account.Status = StatusDisabled
	require.False(t, svc.preserveStickyForModel(ctx, &account, req))
	account.Status = StatusActive
	account.GroupIDs = []int64{g.ID + 1}
	require.False(t, svc.preserveStickyForModel(ctx, &account, req))
	account.GroupIDs = []int64{g.ID}
	req.RequestedModel = "gpt-4o"
	require.False(t, svc.preserveStickyForModel(ctx, &account, req))
}
