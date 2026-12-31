//go:build unit

package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func captureRequestLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	previous, writer, flags := slog.Default(), log.Writer(), log.Flags()
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	var buf bytes.Buffer
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	return &buf
}

func TestContentModerationDisabledLogLevel(t *testing.T) {
	settings := &contentModerationTestSettingRepo{values: map[string]string{SettingKeyRiskControlEnabled: "false"}}
	svc := &ContentModerationService{settingRepo: settings, repo: &contentModerationTestRepo{}}
	logs := captureRequestLogs(t)
	decision, err := svc.Check(t.Context(), ContentModerationCheckInput{})
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Contains(t, logs.String(), "level=DEBUG msg=content_moderation.skip_feature_disabled")
}

func TestKeywordAuditLogLevels(t *testing.T) {
	cfg := defaultContentModerationConfig()
	cfg.Enabled = true
	cfg.Mode = ContentModerationModePreBlock
	cfg.KeywordBlockingMode = ContentModerationKeywordModeKeywordOnly
	cfg.BlockedKeywords = []string{"test-marker"}
	data, err := json.Marshal(cfg)
	require.NoError(t, err)
	svc := moderationBudgetService(4)
	svc.settingRepo = &contentModerationTestSettingRepo{values: map[string]string{
		SettingKeyRiskControlEnabled: "true", SettingKeyContentModerationConfig: string(data),
	}}
	svc.repo = &contentModerationTestRepo{}
	defer drainModerationBudgetQueue(t, svc)
	logs := captureRequestLogs(t)
	in := ContentModerationCheckInput{UserID: 42, Protocol: ContentModerationProtocolOpenAIResponses}
	in.Body = []byte(`{"input":[{"type":"function_call_output","output":"test-marker"}]}`)
	decision, err := svc.Check(t.Context(), in)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	in.Body = []byte(`{"input":"ordinary input"}`)
	decision, err = svc.Check(t.Context(), in)
	require.NoError(t, err)
	require.True(t, decision.Allowed)
	require.Empty(t, svc.asyncQueue)
	for _, event := range []string{"config_loaded", "skip_empty_input", "input_extracted", "skip_api_keyword_only"} {
		require.Contains(t, logs.String(), "level=DEBUG msg=content_moderation."+event)
	}
	in.Body = []byte(`{"input":[{"role":"user","content":"test-marker"},{"type":"configuration_update"}]}`)
	decision, err = svc.Check(t.Context(), in)
	require.NoError(t, err)
	require.True(t, decision.Blocked)
	require.Len(t, svc.asyncQueue, 1)
	require.Contains(t, logs.String(), "level=INFO msg=content_moderation.keyword_block")
}

type tokenLogAccountRepo struct{ AccountRepository }

func (*tokenLogAccountRepo) SetError(context.Context, int64, string) error { return nil }

func TestOpenAITokenCacheLogLevels(t *testing.T) {
	for _, tc := range []struct {
		err   error
		level string
	}{
		{context.Canceled, "DEBUG"},
		{fmt.Errorf("wrapped: %w", context.Canceled), "DEBUG"},
		{context.DeadlineExceeded, "WARN"},
		{errors.New("redis unavailable"), "WARN"},
	} {
		t.Run(tc.err.Error(), func(t *testing.T) {
			logs := captureRequestLogs(t)
			cache := newOpenAITokenCacheStub()
			cache.getErr, cache.setErr, cache.lockErr, cache.deleteErr = tc.err, tc.err, tc.err, tc.err
			provider := NewOpenAITokenProvider(nil, cache, nil)
			account := &Account{
				ID: 42, Platform: PlatformOpenAI, Type: AccountTypeOAuth,
				Credentials: map[string]any{"access_token": "test", "refresh_token": "test"},
			}
			token, err := provider.GetAccessToken(t.Context(), account)
			require.NoError(t, err)
			require.Equal(t, "test", token)
			provider.accountRepo = &tokenLogAccountRepo{}
			provider.disableAccountMissingRefreshToken(account, "missing refresh token")
			require.Contains(t, logs.String(), "level=WARN msg=openai_token_provider.account_disabled_missing_refresh_token")
			for _, event := range []string{
				"openai_token_cache_get_failed", "openai_token_lock_failed",
				"openai_token_cache_set_failed", "openai_token_provider.cache_delete_failed",
			} {
				assert.Contains(t, logs.String(), fmt.Sprintf("level=%s msg=%s account_id=42 error=%q", tc.level, event, tc.err.Error()))
			}
		})
	}
}

type lastUsedLogRepo struct {
	AccountRepository
	err   error
	calls int
}

func (r *lastUsedLogRepo) BatchUpdateLastUsed(_ context.Context, _ map[int64]time.Time) error {
	r.calls++
	return r.err
}

func TestDeferredLastUsedLogs(t *testing.T) {
	previous := log.Writer()
	t.Cleanup(func() { log.SetOutput(previous) })
	var logs bytes.Buffer
	log.SetOutput(&logs)
	repo := &lastUsedLogRepo{err: errors.New("write failed")}
	svc := NewDeferredService(repo, nil, time.Minute)
	keys := &deferredAPIKeyRepoStub{nextErr: errors.New("key write failed")}
	svc.SetAPIKeyRepository(keys)
	svc.ScheduleAPIKeyLastUsedUpdate(7)
	svc.ScheduleLastUsedUpdate(42)
	svc.flushLastUsed()
	require.Contains(t, logs.String(), "BatchUpdateLastUsed failed (1 accounts): write failed")
	require.Contains(t, logs.String(), "BatchUpdateLastUsed API keys failed (1 keys): key write failed")
	logs.Reset()
	repo.err = nil
	svc.flushLastUsed()
	require.Equal(t, 2, repo.calls)
	require.Equal(t, 1, keys.updateCount())
	require.Empty(t, logs.String())
}
