package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func selfOwnedTestPool(gid int64) []Account {
	zero, paid := 0.0, .15
	return []Account{
		{ID: 71, GroupIDs: []int64{gid}, Type: AccountTypeOAuth, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 1, RateMultiplier: &zero},
		{ID: 72, GroupIDs: []int64{gid}, Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Status: StatusActive, Schedulable: true, Concurrency: 10, Priority: 2, RateMultiplier: &paid},
	}
}

func TestOpenAISelfOwnedFirstScope(t *testing.T) {
	group := profitControlTestGroup(811, .3, .02)
	group.RateMultiplier = .25
	svc := &OpenAIGatewayService{}
	ctx, _ := svc.WithOpenAIRequestPricingContext(profitControlTestCtx(group), &group.ID)
	pool := selfOwnedTestPool(group.ID)
	accts := []*Account{&pool[1], &pool[0]}
	require.True(t, openAISelfOwnedFirst(ctx, &group.ID, accts))
	require.False(t, openAISelfOwnedFirst(context.Background(), &group.ID, accts))
	other := group.ID + 1
	require.False(t, openAISelfOwnedFirst(ctx, &other, accts))
	require.False(t, openAISelfOwnedFirst(ctx, &group.ID, accts[:1]))
	require.False(t, openAISelfOwnedFirst(ctx, &group.ID, accts[1:]))
	for _, change := range []func(*Account, *Account){
		func(a, b *Account) { a.Priority = b.Priority },
		func(a, b *Account) { a.Priority = b.Priority + 1 },
		func(a, b *Account) { a.RateMultiplier = nil },
		func(a, b *Account) { a.RateMultiplier = b.RateMultiplier },
		func(a, b *Account) { a.Type = AccountTypeAPIKey },
		func(a, b *Account) { a.Type = AccountTypeSetupToken },
		func(a, b *Account) { b.RateMultiplier = a.RateMultiplier },
		func(a, b *Account) { b.Platform = PlatformGrok },
	} {
		p := selfOwnedTestPool(group.ID)
		change(&p[0], &p[1])
		require.False(t, openAISelfOwnedFirst(ctx, &group.ID, []*Account{&p[0], &p[1]}))
	}
}

func TestOpenAISelfOwnedFirstScheduler(t *testing.T) {
	defer resetOpenAIAdvancedSchedulerSettingCacheForTest()
	for _, tc := range []struct {
		name                                  string
		busy, sticky, exclude, personal, over bool
		want                                  int64
	}{
		{name: "free even when load score favors paid", want: 71},
		{name: "busy spills to admitted key", busy: true, want: 72},
		{name: "unhealthy or excluded", exclude: true, want: 72},
		{name: "healthy paid sticky wins", sticky: true, want: 72},
		{name: "costly key cannot take overflow", over: true, busy: true, want: 71},
		{name: "personal rate still has free capacity", personal: true, want: 71},
		{name: "personal rate cannot leak to paid", personal: true, busy: true, want: 71},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := profitControlTestGroup(512, .30, .02)
			g.RateMultiplier = .25
			pool := selfOwnedTestPool(g.ID)
			if tc.over {
				*pool[1].RateMultiplier = .18
			}
			cfg := newSchedulerTestSubscriptionPriorityConfig()
			cfg.Gateway.OpenAIWS.SchedulerScoreWeights.Load = 100
			cache := &schedulerTestGatewayCache{}
			svc := &OpenAIGatewayService{
				accountRepo: schedulerTestOpenAIAccountRepo{accounts: pool}, cache: cache, cfg: cfg,
				rateLimitService: newOpenAIAdvancedSchedulerRateLimitService("true", "false", "false"),
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{
					acquireResults: map[int64]bool{71: !tc.busy, 72: true},
					loadMap:        map[int64]*AccountLoadInfo{71: {AccountID: 71, LoadRate: 90, CurrentConcurrency: 9}, 72: {AccountID: 72}},
				}),
			}
			ctx := profitControlTestCtx(g)
			if tc.personal {
				personal := .01
				g.RateMultiplier = .15
				svc.userGroupRateResolver = newUserGroupRateResolver(&userGroupRateResolverRepoStub{rate: &personal}, nil, time.Minute, nil, "test")
				ctx = context.WithValue(ctx, ctxkey.UserID, int64(77))
				require.Equal(t, .01, svc.ResolveUserGroupRateMultiplier(ctx, 77, g.ID, g.RateMultiplier))
			}
			if tc.sticky {
				require.NoError(t, svc.BindStickySession(ctx, &g.ID, "existing", 72))
			}
			var excluded map[int64]struct{}
			if tc.exclude {
				excluded = map[int64]struct{}{71: {}}
			}
			selection, _, err := svc.SelectAccountWithScheduler(ctx, &g.ID, "", "existing", "gpt-5.1", excluded, OpenAIUpstreamTransportAny, false)
			require.NoError(t, err)
			require.NotNil(t, selection)
			if selection.ReleaseFunc != nil {
				defer selection.ReleaseFunc()
			}
			require.Equal(t, tc.want, selection.Account.ID)
			require.True(t, selection.ProfitGateActive())
			if tc.busy && tc.want == 71 {
				require.NotNil(t, selection.WaitPlan)
			} else {
				require.True(t, selection.Acquired)
			}
			if tc.personal {
				require.InDelta(t, .0068, selection.profitGate.threshold, 1e-12)
				require.Equal(t, .01, svc.ResolveUserGroupRateMultiplier(ctx, 77, g.ID, g.RateMultiplier))
				require.Equal(t, .15, g.RateMultiplier)
			} else {
				require.InDelta(t, .17, selection.profitGate.threshold, 1e-12)
				require.Equal(t, .25, g.RateMultiplier)
			}
			require.Zero(t, pool[0].BillingRateMultiplier())
		})
	}
}

func TestOpenAISelfOwnedFirstLegacyKeepsPaidCostOrder(t *testing.T) {
	pool := selfOwnedTestPool(512)
	rateOrder := openAILegacyUpstreamRateOrder{enabled: true, selfFirst: true, rates: map[int64]float64{71: 1, 72: .15, 73: .12}}
	require.Less(t, rateOrder.compare(&pool[0], &pool[1]), 0)
	require.Greater(t, rateOrder.compare(&pool[1], &pool[0]), 0)
	other := pool[1]
	other.ID = 73
	require.Less(t, rateOrder.compare(&other, &pool[1]), 0)
	rateOrder.selfFirst = false
	require.Less(t, rateOrder.compare(&pool[1], &pool[0]), 0)
}

func TestOpenAISelfOwnedFirstLegacyMappedPaidKey(t *testing.T) {
	group := profitControlTestGroup(812, .3, .02)
	group.RateMultiplier = .25
	svc := &OpenAIGatewayService{}
	ctx, _ := svc.WithOpenAIRequestPricingContext(profitControlTestCtx(group), &group.ID)
	pool := selfOwnedTestPool(group.ID)
	pool[1].Credentials = map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o"}}
	got, _, _ := svc.selectBestAccount(ctx, &group.ID, PlatformOpenAI, pool, "gpt-4o", nil, false, "", true)
	require.NotNil(t, got)
	require.Equal(t, int64(71), got.ID)
	// With no profit policy the pre-existing explicit-mapping preference stays.
	got, _, _ = svc.selectBestAccount(context.Background(), &group.ID, PlatformOpenAI, pool, "gpt-4o", nil, false, "", true)
	require.NotNil(t, got)
	require.Equal(t, int64(72), got.ID)
}

// A WS-only paid route must not displace an HTTP self-owned binding when
// the effective user rate or the group profit guard forbids that route.
func TestOpenAIWSProbeRespectsSelfOwnedProfitAndPersonalRate(t *testing.T) {
	for _, advanced := range []string{"false", "true"} {
		for _, tc := range []struct {
			name                          string
			groupRate, personalRate, cost float64
			allowPaid                     bool
		}{
			{"pro_paid_allowed", .25, 0, .15, true},
			{"pro_insufficient_margin", .25, 0, .18, false},
			{"stable_personal_override", .15, .01, .15, false},
		} {
			t.Run("advanced="+advanced+"/"+tc.name, func(t *testing.T) {
				resetOpenAIAdvancedSchedulerSettingCacheForTest()
				defer resetOpenAIAdvancedSchedulerSettingCacheForTest()
				g := profitControlTestGroup(512, .30, .02)
				g.RateMultiplier = tc.groupRate
				pool := selfOwnedTestPool(g.ID)
				*pool[1].RateMultiplier = tc.cost
				pool[1].Extra = map[string]any{"openai_apikey_responses_websockets_v2_enabled": true}
				cfg := newSchedulerTestOpenAIWSV2Config()
				cache := &schedulerTestGatewayCache{}
				svc := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: pool}, cache: cache, cfg: cfg,
					rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService(advanced),
					concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{loadMap: map[int64]*AccountLoadInfo{71: {AccountID: 71}, 72: {AccountID: 72}}}),
				}
				ctx := profitControlTestCtx(g)
				if tc.personalRate > 0 {
					svc.userGroupRateResolver = newUserGroupRateResolver(&userGroupRateResolverRepoStub{rate: &tc.personalRate}, nil, time.Minute, nil, "test")
					ctx = context.WithValue(ctx, ctxkey.UserID, int64(77))
				}
				const session = "probe_with_profit_guard"
				require.NoError(t, svc.BindStickySession(ctx, &g.ID, session, 71))
				selectFor := func(transport OpenAIUpstreamTransport) (*AccountSelectionResult, error) {
					result, _, err := svc.SelectAccountWithScheduler(ctx, &g.ID, "", session, "gpt-5.1", nil, transport, false)
					if result != nil && result.ReleaseFunc != nil {
						result.ReleaseFunc()
					}
					return result, err
				}
				ws, err := selectFor(OpenAIUpstreamTransportResponsesWebsocketV2Ingress)
				if tc.allowPaid {
					require.NoError(t, err)
					require.NotNil(t, ws)
					require.Equal(t, int64(72), ws.Account.ID)
					require.True(t, ws.ProfitGateActive())
				} else {
					require.Error(t, err)
					require.Nil(t, ws)
					require.Equal(t, int64(71), cache.sessionBindings["openai:"+session])
					httpPick, err := selectFor(OpenAIUpstreamTransportHTTPSSE)
					require.NoError(t, err)
					require.NotNil(t, httpPick)
					require.Equal(t, int64(71), httpPick.Account.ID)
					require.True(t, httpPick.ProfitGateActive())
					if tc.personalRate > 0 {
						require.Equal(t, .01, svc.ResolveUserGroupRateMultiplier(ctx, 77, g.ID, g.RateMultiplier))
						require.InDelta(t, .0068, httpPick.profitGate.threshold, 1e-12)
					}
				}
				require.Equal(t, tc.groupRate, g.RateMultiplier)
			})
		}
	}
}
