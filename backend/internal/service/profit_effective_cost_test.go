package service

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func syncedProfitProbe(t *testing.T, a *Account) (map[string]any, map[string]any) {
	t.Helper()
	probe, ok := a.Extra[UpstreamBillingProbeExtraKey].(map[string]any)
	require.True(t, ok)
	data, ok := probe["data"].(map[string]any)
	require.True(t, ok)
	return probe, data
}

func syncedProfitTestAccount(t *testing.T, now time.Time) *Account {
	t.Helper()
	a := profitControlTestAccountWithRate(upstreamCostTestAccount(10, UpstreamBillingProbeStatusOK, .15, now.Add(-time.Minute), 30*time.Minute), .15)
	a.Extra[UpstreamBillingProbeEnabledExtraKey] = true
	a.Extra[UpstreamBillingRateSyncEnabledExtraKey] = true
	_, data := syncedProfitProbe(t, a)
	data["peak_rate_enabled"] = true
	data["peak_start"], data["peak_end"], data["timezone"] = "12:00", "12:30", "UTC"
	data["peak_rate_multiplier"] = 1.2
	return a
}

func TestProfitControlEffectiveCostAndPreview(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	g := profitControlTestGroup(90, .30, .02)
	g.RateMultiplier = .25
	for _, platform := range []string{PlatformOpenAI, PlatformGrok, PlatformAnthropic, PlatformGemini, PlatformAntigravity} {
		t.Run(platform, func(t *testing.T) {
			g.Platform = platform
			a := syncedProfitTestAccount(t, now)
			a.Platform = platform
			gate := &openAIProfitControlGate{groupID: g.ID, platform: platform, pricingAt: now.Add(-time.Minute), threshold: .17}
			ctx := context.WithValue(context.Background(), openAIProfitControlGateCtxKey{}, gate)
			for _, tc := range []struct {
				at   time.Time
				want float64
				veto bool
			}{
				{now.Add(-time.Second), .15, false}, {now, .18, true}, {now.Add(29 * time.Minute), .18, true}, {now.Add(30 * time.Minute), .15, false},
			} {
				veto, reason := profitControlVetoAt(ctx, a, tc.at)
				require.Equal(t, tc.veto, veto)
				r := PreviewProfitAdmission([]ProfitPreviewGroupInput{{Group: g, Accounts: []*Account{a}}}, tc.at)[0]
				require.InDelta(t, .17, r.ThresholdDefault, 1e-12)
				v := r.Verdicts[0]
				require.InDelta(t, tc.want, *v.AccountRate, 1e-12)
				require.Equal(t, .15, *v.StoredAccountRate)
				require.True(t, v.ProbeApplied)
				require.Equal(t, tc.veto, v.Class == ProfitPreviewClassRejectedThreshold)
				if tc.veto {
					require.Equal(t, openAIProfitFilterReasonThreshold, reason)
				}
				require.Equal(t, .15, a.BillingRateMultiplier())
				require.Equal(t, .25, g.RateMultiplier)
			}
		})
	}
}

func TestProfitControlSyncGuards(t *testing.T) {
	now := time.Date(2026, 1, 2, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		change  func(*Account, map[string]any, map[string]any)
		want    float64
		applied bool
	}{
		{"manual", func(a *Account, _, _ map[string]any) { a.Extra[UpstreamBillingRateSyncEnabledExtraKey] = false }, .15, false},
		{"probe disabled", func(a *Account, _, _ map[string]any) { a.Extra[UpstreamBillingProbeEnabledExtraKey] = false }, .15, false},
		{"oauth", func(a *Account, _, _ map[string]any) { a.Type = AccountTypeOAuth; *a.RateMultiplier = 0 }, 0, false},
		{"expired", func(_ *Account, s, _ map[string]any) { s["fresh_until"] = now.Add(-time.Second) }, .15, false},
		{"future", func(_ *Account, s, _ map[string]any) { s["received_at"] = now.Add(time.Minute) }, .15, false},
		{"missing", func(a *Account, _, _ map[string]any) { delete(a.Extra, UpstreamBillingProbeExtraKey) }, .15, false},
		{"unsupported", func(_ *Account, s, _ map[string]any) { s["status"] = UpstreamBillingProbeStatusUnsupported }, .15, false},
		{"failed with fresh previous", func(_ *Account, s, _ map[string]any) { s["status"] = UpstreamBillingProbeStatusFailed }, .18, true},
		{"zero quote", func(_ *Account, _, d map[string]any) { d["resolved_rate_multiplier"] = 0.0 }, .15, false},
		{"rejected quote", func(_ *Account, _, d map[string]any) { d["resolved_rate_multiplier"] = 101.0 }, .15, false},
		{"unrelated scope", func(_ *Account, _, d map[string]any) { d["billing_scope"] = "image" }, .15, false},
		{"invalid zone", func(_ *Account, _, d map[string]any) { d["timezone"] = "not/a/zone" }, .15, false},
		{"different base", func(_ *Account, _, d map[string]any) { d["resolved_rate_multiplier"] = .04 }, .15, false},
		{"nonpositive peak", func(_ *Account, _, d map[string]any) { d["peak_rate_multiplier"] = 0.0 }, .15, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := syncedProfitTestAccount(t, now)
			s, data := syncedProfitProbe(t, a)
			tc.change(a, s, data)
			v := previewAccountProfitAdmission(a, true, .17, .01, now)
			require.InDelta(t, tc.want, *v.AccountRate, 1e-12)
			require.Equal(t, tc.applied, v.ProbeApplied)
			require.Equal(t, tc.want > .17, v.Class == ProfitPreviewClassRejectedThreshold)
			if a.IsOpenAIApiKey() && upstreamBillingRateSyncEnabled(a) {
				rate, ok := openAISchedulingRate(a, now, 1)
				require.True(t, ok)
				require.InDelta(t, tc.want, rate, 1e-12)
			}
		})
	}
	probeFloat := func(v float64) *float64 { return &v }
	for _, bad := range []*float64{nil, probeFloat(-1), probeFloat(math.NaN()), probeFloat(math.Inf(1))} {
		a := syncedProfitTestAccount(t, now)
		a.RateMultiplier = bad
		v := previewAccountProfitAdmission(a, true, .17, .17, now)
		require.Nil(t, v.AccountRate)
		require.Equal(t, ProfitPreviewClassRejectedInvalidRate, v.Class)
	}
}
