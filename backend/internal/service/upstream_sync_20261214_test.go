//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIModelCooldownUsesForwardedModel(t *testing.T) {
	for _, tt := range []struct {
		name, accountType, requested, mapped, cooled string
		passthrough                                  bool
	}{
		{"oauth_alias", AccountTypeOAuth, "gpt-5.6", "gpt-5.6", "gpt-5.6-sol", false},
		{"mapped_oauth_alias", AccountTypeOAuth, "public-model", "gpt-5.6", "gpt-5.6-sol", false},
		{"passthrough_actual_model", AccountTypeAPIKey, "public-model", "private-model", "public-model", true},
		{"legacy_mapped_key", AccountTypeOAuth, "public-model", "gpt-5.6", "gpt-5.6", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			account := &Account{
				Platform: PlatformOpenAI, Type: tt.accountType,
				Credentials: map[string]any{"model_mapping": map[string]any{tt.requested: tt.mapped}},
				Extra: map[string]any{
					"openai_passthrough": tt.passthrough,
					modelRateLimitsKey: map[string]any{tt.cooled: map[string]any{
						"rate_limit_reset_at": time.Now().Add(time.Hour).Format(time.RFC3339),
						"reason":              "fixture_cooldown",
					}},
				},
			}
			require.True(t, account.isModelRateLimitedWithContext(context.Background(), tt.requested))
			require.Positive(t, account.GetModelRateLimitRemainingTime(tt.requested))
			reason, active := account.activeModelRateLimitReasonWithContext(context.Background(), tt.requested)
			require.True(t, active)
			require.Equal(t, "fixture_cooldown", reason)
			require.False(t, account.isModelRateLimitedWithContext(context.Background(), "unrelated-model"))
		})
	}
}

func TestAPIKeyRelativeExpiryRejectsOverflowBeforeWrite(t *testing.T) {
	for _, days := range []int{-1, 0, MaxAPIKeyExpiresInDays + 1, 200000000, int(^uint(0) >> 1)} {
		repo, cache := newCreateLimitStubs()
		svc := newCreateLimitService(repo, cache, 0, 0)
		_, err := svc.Create(context.Background(), 7, CreateAPIKeyRequest{Name: "expiry", ExpiresInDays: &days})
		require.Error(t, err)
		require.Empty(t, repo.created)
	}
}

func TestCustomRelayReasoningNoneUsesMappedModel(t *testing.T) {
	for _, tt := range []struct {
		model, mapped string
		preserve      bool
	}{
		{"gpt-5.4", "", true},
		{"gpt-6.2-sol", "", true},
		{"openai/o3", "", true},
		{"o4-mini", "", true},
		{"codex-auto-review", "", true},
		{"relay-alias", "gpt-6.2-sol", true},
		{"relay-alias", "openai/o3", true},
		{"gpt-5.4", "qwen3.8-27b", false},
		{"gpt-4o", "", false},
		{"gpt-5-chat-latest", "", false},
		{"gpt-image-1", "", false},
		{"qwen3.8-27b", "", false},
	} {
		t.Run(tt.model+"/"+tt.mapped, func(t *testing.T) {
			credentials := map[string]any{"base_url": "https://relay.example/v1"}
			if tt.mapped != "" {
				credentials["model_mapping"] = map[string]any{tt.model: tt.mapped}
			}
			account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: credentials}
			_, upstreamModel := resolveOpenAIForwardMappedModels(account, tt.model, false)
			body, err := json.Marshal(map[string]any{
				"model": upstreamModel, "reasoning_effort": "none",
				"reasoning": map[string]any{"effort": "none", "summary": "auto"},
			})
			require.NoError(t, err)
			filtered, err := filterOpenAIResponsesNoneReasoningEffortForAccount(account, body, upstreamModel)
			require.NoError(t, err)
			require.Equal(t, tt.preserve, gjson.GetBytes(filtered, "reasoning.effort").Exists())
			require.Equal(t, tt.preserve, gjson.GetBytes(filtered, "reasoning_effort").Exists())
			require.Equal(t, "auto", gjson.GetBytes(filtered, "reasoning.summary").String())
			var object map[string]any
			require.NoError(t, json.Unmarshal(body, &object))
			deleteOpenAIResponsesNoneReasoningEffortFromObject(account, object)
			encoded, err := json.Marshal(object)
			require.NoError(t, err)
			require.JSONEq(t, string(filtered), string(encoded))
		})
	}
}

func TestCustomRelayReasoningNoneDoesNotRemapForwardedModel(t *testing.T) {
	for _, model := range []string{"gpt-5.4", "qwen3.8-27b"} {
		t.Run(model, func(t *testing.T) {
			other := "qwen3.8-27b"
			if model == other {
				other = "gpt-5.4"
			}
			account := passthroughArgsFallbackAccount()
			account.Credentials["model_mapping"] = map[string]any{"public": model, model: other}
			body := []byte(`{"model":"public","input":"hi","reasoning":{"effort":"none"}}`)
			captured := &httpUpstreamRecorder{err: errors.New("capture outbound request")}
			svc := &OpenAIGatewayService{cfg: passthroughArgsTestConfig(), httpUpstream: captured}
			_, err := svc.Forward(context.Background(), adaptiveProtocolTestContext("/v1/responses", body), account, body)
			require.Error(t, err)
			require.Equal(t, model, gjson.GetBytes(captured.lastBody, "model").String())
			require.Equal(t, model == "gpt-5.4", gjson.GetBytes(captured.lastBody, "reasoning.effort").Exists())
			bridge, err := prepareOpenAIWSHTTPBridgeBody(account, captured.lastBody)
			require.NoError(t, err)
			require.Equal(t, model, gjson.GetBytes(bridge, "model").String())
			require.Equal(t, model == "gpt-5.4", gjson.GetBytes(bridge, "reasoning.effort").Exists())
		})
	}
}

func TestBackupS3CredentialsStayBoundToEndpointOrigin(t *testing.T) {
	ctx := context.Background()
	repo := newMockSettingRepo()
	svc := newTestBackupService(repo, &mockDumper{}, newMockObjectStore())
	_, err := svc.UpdateS3Config(ctx, BackupS3Config{
		Endpoint: "https://objects.example.test", Bucket: "backup", AccessKeyID: "fixture-id", SecretAccessKey: "fixture-secret",
	})
	require.NoError(t, err)
	_, err = svc.UpdateS3Config(ctx, BackupS3Config{
		Endpoint: "HTTPS://OBJECTS.EXAMPLE.TEST:443/path", Bucket: "backup", AccessKeyID: "fixture-id",
	})
	require.NoError(t, err)
	before, err := repo.GetValue(ctx, settingKeyBackupS3Config)
	require.NoError(t, err)
	factoryCalls := 0
	svc.storeFactory = func(_ context.Context, cfg *BackupS3Config) (BackupObjectStore, error) {
		factoryCalls++
		require.Equal(t, "fixture-secret", cfg.SecretAccessKey)
		return newMockObjectStore(), nil
	}
	require.NoError(t, svc.TestS3Connection(ctx, BackupS3Config{
		Endpoint: "https://objects.example.test", Bucket: "backup", AccessKeyID: "fixture-id",
	}))
	for _, endpoint := range []string{"https://other.example.test", "https://objects.example.test:8443", "http://objects.example.test", ""} {
		t.Run(endpoint, func(t *testing.T) {
			cfg := BackupS3Config{Endpoint: endpoint, Bucket: "backup", AccessKeyID: "fixture-id"}
			_, err := svc.UpdateS3Config(ctx, cfg)
			require.ErrorIs(t, err, ErrS3SecretRequiredOnEndpointChange)
			require.ErrorIs(t, svc.TestS3Connection(ctx, cfg), ErrS3SecretRequiredOnEndpointChange)
		})
	}
	require.Equal(t, 1, factoryCalls)
	after, err := repo.GetValue(ctx, settingKeyBackupS3Config)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = svc.UpdateS3Config(ctx, BackupS3Config{
		Endpoint: "https://new.example.test", Bucket: "backup", AccessKeyID: "new-id", SecretAccessKey: "new-fixture-secret",
	})
	require.NoError(t, err)
	loaded, err := svc.loadS3Config(ctx)
	require.NoError(t, err)
	require.Equal(t, "new-fixture-secret", loaded.SecretAccessKey)
}

func TestImageStorageCredentialsStayBoundToEndpointOrigin(t *testing.T) {
	ctx := context.Background()
	svc, repo, built := newImageStorageFixture(t, config.ImageStorageConfig{})
	_, err := svc.Update(ctx, ImageStorageSettings{
		Enabled: true, Endpoint: "https://images.example.test", Bucket: "images", AccessKeyID: "fixture-id", SecretAccessKey: "fixture-secret",
	})
	require.NoError(t, err)
	_, err = svc.Update(ctx, ImageStorageSettings{
		Enabled: true, Endpoint: "HTTPS://IMAGES.EXAMPLE.TEST:443/other-path", Bucket: "images", AccessKeyID: "fixture-id",
	})
	require.NoError(t, err)
	require.NoError(t, svc.TestConnection(ctx, ImageStorageSettings{
		Enabled: true, Endpoint: "https://images.example.test", Bucket: "images", AccessKeyID: "fixture-id",
	}))
	require.Len(t, *built, 1)
	require.Equal(t, "fixture-secret", (*built)[0].SecretAccessKey)
	before, err := repo.GetValue(ctx, settingKeyImageStorageConfig)
	require.NoError(t, err)
	for _, endpoint := range []string{"https://other.example.test", "https://images.example.test:9000", "http://images.example.test", ""} {
		t.Run(endpoint, func(t *testing.T) {
			in := ImageStorageSettings{Enabled: true, Endpoint: endpoint, Bucket: "images", AccessKeyID: "fixture-id"}
			_, err := svc.Update(ctx, in)
			require.ErrorIs(t, err, ErrS3SecretRequiredOnEndpointChange)
			require.ErrorIs(t, svc.TestConnection(ctx, in), ErrS3SecretRequiredOnEndpointChange)
		})
	}
	require.Len(t, *built, 1)
	after, err := repo.GetValue(ctx, settingKeyImageStorageConfig)
	require.NoError(t, err)
	require.Equal(t, before, after)
	_, err = svc.Update(ctx, ImageStorageSettings{
		Enabled: true, Endpoint: "https://new.example.test", Bucket: "images", AccessKeyID: "new-id", SecretAccessKey: "new-fixture-secret",
	})
	require.NoError(t, err)
	_, err = svc.Update(ctx, ImageStorageSettings{})
	require.NoError(t, err)
	loaded, err := svc.load(ctx)
	require.NoError(t, err)
	require.False(t, loaded.Enabled)
	require.Empty(t, loaded.SecretAccessKey)
}
