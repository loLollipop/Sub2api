package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/stretchr/testify/require"
)

type candyTestHTTP struct {
	HTTPUpstream
	call func(*http.Request) (*http.Response, error)
}

func (u candyTestHTTP) DoWithTLS(r *http.Request, _ string, _ int64, _ int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.call(r)
}

func candyResponse(text string) *http.Response {
	raw, _ := json.Marshal(map[string]any{"status": "completed", "output": []any{map[string]any{"type": "message", "content": []any{map[string]any{"type": "output_text", "text": text}}}}, "usage": map[string]int{"input_tokens": 100, "output_tokens": 4}})
	return chanshuiTestResponse(200, string(raw))
}

func newCandyTestRunner(t *testing.T, call func(*http.Request) (*http.Response, error)) (*ScheduledTestRunnerService, *chanshuiPlanRepoFake, *scheduledQualityResultRepo, *ScheduledTestPlan, *scheduledQualityAccountRepo) {
	t.Helper()
	runner, repo, results, plan, accounts := newChanshuiTestRunner(func(*http.Request) (*http.Response, error) {
		t.Fatal("Codex tests must not call the audit service")
		return nil, nil
	})
	plan.QualityProvider = codexcandy.Provider
	plan.CodexConfig = codexcandy.Config{Mode: "candy", Effort: "low"}
	runner.accountTestSvc.cfg = &config.Config{}
	runner.accountTestSvc.httpUpstream = candyTestHTTP{call: call}
	runner.codexWait = func(_ context.Context, d time.Duration) error { require.Equal(t, 240*time.Second, d); return nil }
	return runner, repo, results, plan, accounts
}

func TestScheduledCodexCandyConfirmsBeforePausing(t *testing.T) {
	calls := 0
	runner, repo, results, plan, accounts := newCandyTestRunner(t, func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "upstream.example", req.URL.Host)
		require.Equal(t, "/v1/responses", req.URL.Path)
		require.Equal(t, "Bearer fixture-upstream-key", req.Header.Get("Authorization"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		require.Equal(t, "gpt-test", body["model"])
		require.NotContains(t, body, "client_metadata")
		require.NotContains(t, fmt.Sprint(body), "fixture-upstream-key")
		return candyResponse("20"), nil
	})
	runner.runOnePlan(context.Background(), plan)
	require.Equal(t, 3, calls)
	require.Len(t, results.results, 1)
	require.Equal(t, "audit_fail", results.results[0].Status)
	require.False(t, accounts.account.Schedulable)
	require.True(t, HasChanshuiQualityPause(accounts.account))
	require.Nil(t, repo.state)
	require.Equal(t, 1, repo.updateCalls)
}

func TestScheduledCodexCandyRecoveryOnlyReleasesOwnPause(t *testing.T) {
	for _, manual := range []bool{false, true} {
		t.Run(fmt.Sprint(manual), func(t *testing.T) {
			calls, waits := 0, 0
			runner, _, results, plan, accounts := newCandyTestRunner(t, func(*http.Request) (*http.Response, error) { calls++; return candyResponse("21"), nil })
			accounts.account.Schedulable = false
			accounts.account.Extra = map[string]any{ChanshuiQualityPausesExtraKey: map[string]any{"1": true, "2": true}}
			runner.codexWait = func(_ context.Context, d time.Duration) error {
				waits++
				require.Equal(t, 240*time.Second, d)
				if manual {
					delete(accounts.account.Extra, ChanshuiQualityPausesExtraKey)
				}
				return nil
			}
			runner.runOnePlan(context.Background(), plan)
			require.Equal(t, 3, calls)
			require.Equal(t, 1, waits)
			require.Equal(t, "audit_pass", results.results[0].Status)
			require.False(t, accounts.account.Schedulable, "manual or another plan pause must stay active")
		})
	}
}

func TestScheduledCodexCandyErrorsDoNotChangeScheduling(t *testing.T) {
	for _, code := range []int{401, 429} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			calls := 0
			runner, _, results, plan, accounts := newCandyTestRunner(t, func(*http.Request) (*http.Response, error) {
				calls++
				return chanshuiTestResponse(code, `{"error":"21"}`), nil
			})
			runner.runOnePlan(context.Background(), plan)
			require.Equal(t, 1, calls)
			require.Equal(t, "unknown", results.results[0].Status)
			require.True(t, accounts.account.Schedulable)
		})
	}
}

func TestScheduledCodexCandyStopsStalePlanBeforeConfirmation(t *testing.T) {
	for _, change := range []string{"disabled", "quality_off", "provider", "account", "policy", "deleted", "read_error"} {
		t.Run(change, func(t *testing.T) {
			calls := 0
			var repo *chanshuiPlanRepoFake
			runner, r, results, plan, accounts := newCandyTestRunner(t, func(*http.Request) (*http.Response, error) {
				calls++
				current := *repo.current
				repo.current = &current
				switch change {
				case "disabled":
					current.Enabled = false
				case "quality_off":
					current.QualityCheckEnabled = false
				case "provider":
					current.QualityProvider = QualityProviderChanshui
				case "account":
					current.AccountID++
				case "policy":
					current.CodexConfig.Effort = "high"
				case "deleted":
					repo.current = nil
				case "read_error":
					repo.getErr = fmt.Errorf("unavailable")
				}
				return candyResponse("20"), nil
			})
			repo = r
			runner.runOnePlan(context.Background(), plan)
			require.Equal(t, 1, calls)
			require.Empty(t, results.results)
			require.True(t, accounts.account.Schedulable)
		})
	}
}

func TestScheduledCodexCandyUsesChatCompatibilityAndRedacts(t *testing.T) {
	calls := 0
	runner, _, results, plan, accounts := newCandyTestRunner(t, func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "/v1/chat/completions", req.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		require.NotEmpty(t, body["messages"])
		require.Equal(t, "low", body["reasoning_effort"])
		return chanshuiTestResponse(200, `{"choices":[{"index":0,"message":{"content":"21 fixture-upstream-key"},"finish_reason":"stop"}]}`), nil
	})
	accounts.account.Extra = map[string]any{"openai_responses_mode": "force_chat_completions"}
	runner.runOnePlan(context.Background(), plan)
	require.Equal(t, 1, calls)
	require.Equal(t, "audit_pass", results.results[0].Status)
	require.NotContains(t, results.results[0].ResponseText, "fixture-upstream-key")
	require.Contains(t, results.results[0].ResponseText, "REDACTED")
}

func TestScheduledCodexCandyOAuthKeepsCompleteCodexTurn(t *testing.T) {
	calls := 0
	runner, _, results, plan, accounts := newCandyTestRunner(t, func(req *http.Request) (*http.Response, error) {
		calls++
		require.Equal(t, "chatgpt.com", req.URL.Host)
		require.Equal(t, "true", req.Header.Get("X-Openai-Internal-Codex-Responses-Lite"))
		require.Equal(t, "Bearer fixture-oauth-token", req.Header.Get("Authorization"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(req.Body).Decode(&body))
		require.NotEmpty(t, body["client_metadata"])
		input, ok := body["input"].([]any)
		require.True(t, ok)
		first, ok := input[0].(map[string]any)
		require.True(t, ok)
		require.Equal(t, "additional_tools", first["type"])
		return candyResponse("21 fixture-oauth-token"), nil
	})
	accounts.account.Type = AccountTypeOAuth
	accounts.account.Credentials = map[string]any{"access_token": "fixture-oauth-token"}
	runner.runOnePlan(context.Background(), plan)
	require.Equal(t, 1, calls)
	require.Equal(t, "audit_pass", results.results[0].Status)
	require.NotContains(t, results.results[0].ResponseText, "fixture-oauth-token")
}

func TestGroupQualityCodexSummaryDoesNotPublishAnswers(t *testing.T) {
	e := &GroupQualityEvent{Status: "audit_fail", ErrorMessage: "private reasoning", AccountID: 87234}
	PopulateGroupQualityAudit(e, `{"provider":"codex_candy","status":"audit_fail","candy":[{"status":"wrong","answer":"private key and response"}],"fingerprint":{"prediction":"gpt-6-astra"},"config":{"expected_model":"secret"}}`)
	require.Equal(t, "degraded", e.Status)
	require.Equal(t, codexcandy.Provider, e.QualityProvider)
	require.Equal(t, "gpt-6-astra", e.AuditSummary.CandidateModel)
	require.Equal(t, float64(0), *e.AuditSummary.Score)
	raw, err := json.Marshal(e)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "private")
	require.NotContains(t, string(raw), "secret")
	require.NotContains(t, string(raw), "answer")
	require.NotContains(t, string(raw), "account_id")
	require.NotContains(t, string(raw), "87234")
}

func TestScheduledCodexCandyKeepsConfiguredResponsesDestination(t *testing.T) {
	for _, tc := range []struct {
		name     string
		platform string
		protocol string
		wantHost string
	}{
		{"explicit Kimi relay", PlatformKimi, APIProtocolResponses, "relay.example"},
		{"explicit DeepSeek relay", PlatformDeepseek, APIProtocolResponses, "relay.example"},
		{"explicit MiniMax relay", PlatformMiniMax, APIProtocolResponses, "relay.example"},
		{"adaptive Kimi protocol URL", PlatformKimi, APIProtocolAdaptive, "responses.example"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			runner, _, results, plan, accounts := newCandyTestRunner(t, func(req *http.Request) (*http.Response, error) {
				calls++
				require.Equal(t, tc.wantHost, req.URL.Host)
				require.Contains(t, req.URL.Path, "/responses")
				require.Equal(t, "Bearer fixture-upstream-key", req.Header.Get("Authorization"))
				return candyResponse("21"), nil
			})
			accounts.account.Platform = tc.platform
			accounts.account.Credentials["api_protocol"] = tc.protocol
			accounts.account.Credentials["base_url"] = "https://relay.example/v1"
			accounts.account.Credentials["api_base_urls"] = map[string]any{APIProtocolResponses: "https://responses.example/v1"}
			runner.runOnePlan(context.Background(), plan)
			require.Equal(t, 1, calls)
			require.Len(t, results.results, 1)
			require.Equal(t, "audit_pass", results.results[0].Status)
		})
	}
}

func TestScheduledCodexCandyRedactsFinalAuthorization(t *testing.T) {
	sink, release := captureStructuredLog(t)
	defer release()
	for _, mode := range []string{"blocked authorization override", "agent identity"} {
		t.Run(mode, func(t *testing.T) {
			var authorization, token string
			runner, _, results, plan, accounts := newCandyTestRunner(t, func(req *http.Request) (*http.Response, error) {
				authorization = req.Header.Get("Authorization")
				if mode == "agent identity" {
					require.True(t, strings.HasPrefix(authorization, "AgentAssertion "))
				} else {
					require.Equal(t, "Bearer fixture-upstream-key", authorization)
				}
				_, token, _ = strings.Cut(authorization, " ")
				require.NotEmpty(t, token)
				return candyResponse("21 " + authorization + " token-only=" + token), nil
			})
			if mode == "agent identity" {
				key, privateKey := newTestAgentIdentityKey(t)
				accounts.account.Type = AccountTypeOAuth
				accounts.account.Credentials = map[string]any{openAIAuthModeCredentialKey: OpenAIAuthModeAgentIdentity, "agent_runtime_id": key.runtimeID, "task_id": key.taskID, "agent_private_key": privateKey}
			} else {
				accounts.account.Credentials[credKeyHeaderOverrideEnabled] = true
				accounts.account.Credentials[credKeyHeaderOverrides] = map[string]any{"authorization": "RelayAssertion fixture-custom-header-secret"}
			}
			runner.runOnePlan(context.Background(), plan)
			require.Len(t, results.results, 1)
			require.NotContains(t, results.results[0].ResponseText, authorization)
			require.NotContains(t, results.results[0].ResponseText, token)
			require.NotContains(t, results.results[0].ErrorMessage, token)
			require.Contains(t, results.results[0].ResponseText, "REDACTED")
			sink.mu.Lock()
			logs, err := json.Marshal(sink.events)
			sink.mu.Unlock()
			require.NoError(t, err)
			require.NotContains(t, string(logs), authorization)
			require.NotContains(t, string(logs), token)
		})
	}
}

type candyResultCreateHook struct {
	*scheduledQualityResultRepo
	onCreate func()
}

func (r *candyResultCreateHook) Create(ctx context.Context, result *ScheduledTestResult) (*ScheduledTestResult, error) {
	r.onCreate()
	return r.scheduledQualityResultRepo.Create(ctx, result)
}

type candyVersionedAccountState struct {
	*chanshuiStateAccountFake
	plans *chanshuiPlanRepoFake
}

func (r *candyVersionedAccountState) ApplyChanshuiQualityState(ctx context.Context, accountID, planID int64, updatedAt time.Time, paused bool) (bool, error) {
	if !r.plans.current.UpdatedAt.Equal(updatedAt) {
		return false, nil
	}
	return r.chanshuiStateAccountFake.ApplyChanshuiQualityState(ctx, accountID, planID, updatedAt, paused)
}

func TestScheduledCodexCandyCompletionCannotOverwriteEditedPlan(t *testing.T) {
	runner, repo, results, plan, accounts := newCandyTestRunner(t, func(*http.Request) (*http.Response, error) { return candyResponse("21"), nil })
	plan.UpdatedAt = time.Now().Add(-time.Minute)
	var edited *ScheduledTestPlan
	newAudit := &ChanshuiAuditState{ID: "new-configuration-audit", Status: "running"}
	next := time.Now().Add(24 * time.Hour)
	runner.scheduledSvc.resultRepo = &candyResultCreateHook{scheduledQualityResultRepo: results, onCreate: func() {
		copy := *repo.current
		edited = &copy
		edited.UpdatedAt = time.Now()
		edited.CronExpression = "0 3 * * *"
		edited.NextRunAt = &next
		repo.current = edited
		repo.state = newAudit
	}}
	stateRepo, ok := runner.accountTestSvc.accountRepo.(*chanshuiStateAccountFake)
	require.True(t, ok)
	runner.accountTestSvc.accountRepo = &candyVersionedAccountState{chanshuiStateAccountFake: stateRepo, plans: repo}
	runner.runOnePlan(context.Background(), plan)
	require.Len(t, results.results, 1)
	require.NotNil(t, edited)
	require.Equal(t, &next, repo.current.NextRunAt)
	require.Equal(t, "0 3 * * *", repo.current.CronExpression)
	require.Equal(t, newAudit, repo.state, "stale completion must not clear a new configuration's progress")
	require.Zero(t, repo.updateCalls, "stale completion must not use unguarded UpdateAfterRun")
	require.True(t, accounts.account.Schedulable)
}

func TestGroupQualityCodexSummaryKeepsHistoricalModelAndSectionVerdict(t *testing.T) {
	e := &GroupQualityEvent{Status: "audit_fail", ModelID: "edited-plan-model"}
	PopulateGroupQualityAudit(e, `{"provider":"codex_candy","model":"original-model","status":"audit_fail","candy":[{"status":"correct","answer":"21"}],"fingerprint":{"prediction":"another-model"}}`)
	require.Equal(t, "degraded", e.Status)
	require.Equal(t, "original-model", e.ModelID)
	require.Equal(t, float64(100), *e.AuditSummary.Score)
	require.Equal(t, "audit_pass", e.AuditSummary.Sections[0].Status, "a fingerprint failure must not relabel a correct candy answer")
}
