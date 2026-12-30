package main

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestParsePreviewInputsIgnoresNullUserOverride(t *testing.T) {
	raw := []byte(`{
		"groups": [{
			"group": {
				"id": 50,
				"name": "preview",
				"platform": "openai",
				"rate_multiplier": 0.5,
				"subscription_type": "standard",
				"profit_control_enabled": false,
				"profit_min_margin": 0.1,
				"profit_safety_buffer": 0
			},
			"accounts": [{
				"id": 1,
				"name": "cheap",
				"platform": "openai",
				"type": "apikey",
				"rate_multiplier": 0.2
			}],
			"user_overrides": {"40": null, "41": 0.4},
			"models": ["gpt-test"]
		}]
	}`)

	inputs, err := parsePreviewInputs(raw, true)
	require.NoError(t, err)
	require.Len(t, inputs, 1)
	require.Equal(t, map[int64]float64{41: 0.4}, inputs[0].UserOverrides)
	require.True(t, inputs[0].AssumeEnabled)

	report := service.PreviewProfitAdmission(inputs, time.Date(2026, 1, 15, 8, 30, 0, 0, time.UTC))[0]
	require.InDelta(t, 0.4, report.MinEffectiveD, 1e-12, "null 覆盖不能被解码成 0 倍率")
	require.InDelta(t, 0.36, report.ThresholdMinD, 1e-12)
}

func TestParsePreviewInputsRejectsEmptyGroups(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"groups":null}`),
		[]byte(`{"groups":[]}`),
	} {
		inputs, err := parsePreviewInputs(raw, false)
		require.ErrorContains(t, err, "input contains no groups")
		require.Nil(t, inputs)
	}
}

// TestModelsWithZeroRemainingWarnings 钉死两档 D 的归零告警分工：
// 默认 D 归零由 modelsWithZeroRemaining 报告；默认 D 仍有账号但最低有效 D
// （分组内存在更低的用户级倍率覆盖）归零的模型必须单独告警——那些用户的该
// 模型会全黑，只看默认 D 完全看不出来。两档都为 0 时不重复告警。
func TestModelsWithZeroRemainingWarnings(t *testing.T) {
	report := service.ProfitPreviewGroupReport{
		RemainingByModel: map[string]int{
			"both-zero":      0,
			"min-d-zero":     2,
			"healthy":        3,
			"min-d-zero-alt": 1,
		},
		RemainingByModelMinD: map[string]int{
			"both-zero":      0,
			"min-d-zero":     0,
			"healthy":        3,
			"min-d-zero-alt": 0,
		},
	}

	if got := modelsWithZeroRemaining(report); len(got) != 1 || got[0] != "both-zero" {
		t.Fatalf("默认D归零告警应只覆盖 both-zero，got %v", got)
	}

	got := modelsWithZeroRemainingUnderMinD(report)
	want := []string{"min-d-zero", "min-d-zero-alt"}
	if len(got) != len(want) {
		t.Fatalf("最低有效D归零告警不符: got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("最低有效D归零告警不符（应按模型名排序）: got %v want %v", got, want)
		}
	}
}

func TestProfitPreviewSyncedPeakKeepsPersonalOwnedCapacity(t *testing.T) {
	raw := []byte(`{"groups":[{
 "group":{"id":5,"name":"protected","platform":"openai","rate_multiplier":0.25,"subscription_type":"standard","profit_control_enabled":true,"profit_min_margin":0.30,"profit_safety_buffer":0.02},
 "accounts":[
 {"id":1,"platform":"openai","type":"oauth","rate_multiplier":0,"model_mapping":{"gpt-4o":"gpt-4o"}},
 {"id":2,"platform":"openai","type":"apikey","rate_multiplier":0.15,"model_mapping":{"gpt-4o":"gpt-4o"},"extra":{
  "upstream_billing_probe_enabled":true,"upstream_billing_rate_sync_enabled":true,
  "upstream_billing_probe":{"status":"ok","received_at":"2026-12-01T08:00:00Z","fresh_until":"2026-12-01T09:00:00Z","data":{"billing_scope":"token","resolved_rate_multiplier":0.15,"peak_rate_enabled":true,"peak_rate_multiplier":1.2,"peak_start":"08:30","peak_end":"10:00","timezone":"UTC"}}}}
 ],"user_overrides":{"65":0.01},"models":["gpt-4o"]}]}`)
	inputs, err := parsePreviewInputs(raw, false)
	require.NoError(t, err)
	at := time.Date(2026, 12, 1, 8, 30, 0, 0, time.UTC)
	off := service.PreviewProfitAdmission(inputs, at.Add(-time.Second))[0]
	peak := service.PreviewProfitAdmission(inputs, at)[0]
	require.Equal(t, 2, off.RemainingByModel["gpt-4o"])
	require.Equal(t, 1, peak.RemainingByModel["gpt-4o"])
	for _, r := range []service.ProfitPreviewGroupReport{off, peak} {
		require.Equal(t, 1, r.RemainingByModelMinD["gpt-4o"])
		require.Equal(t, .01, r.MinEffectiveD)
		require.Equal(t, .25, r.DefaultD)
		require.InDelta(t, .17, r.ThresholdDefault, 1e-9)
	}
	require.True(t, peak.Verdicts[1].ProbeApplied)
	require.InDelta(t, .18, *peak.Verdicts[1].AccountRate, 1e-9)
	require.Equal(t, .15, *peak.Verdicts[1].StoredAccountRate)
}
