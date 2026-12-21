package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/chanshui"
	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/Wei-Shaw/sub2api/internal/pkg/openai_compat"
)

var codexQualitySlots = make(chan struct{}, 6)

func (s *ScheduledTestRunnerService) currentCodexPlan(ctx context.Context, plan *ScheduledTestPlan) error {
	current, err := s.planRepo.GetByID(ctx, plan.ID)
	if err != nil || current == nil || !current.Enabled || !current.QualityCheckEnabled ||
		current.QualityProvider != codexcandy.Provider || current.AccountID != plan.AccountID ||
		current.ModelID != plan.ModelID || !current.UpdatedAt.Equal(plan.UpdatedAt) || current.CodexConfig != plan.CodexConfig {
		return fmt.Errorf("scheduled Codex evaluation configuration changed")
	}
	return ctx.Err()
}

func (s *ScheduledTestRunnerService) runCodexCandyPlan(ctx context.Context, plan *ScheduledTestPlan) (*ScheduledTestResult, error) {
	if plan == nil || plan.QualityProvider != codexcandy.Provider || !plan.Enabled || !plan.QualityCheckEnabled {
		return nil, fmt.Errorf("codex quality checking is disabled")
	}
	if s.accountTestSvc == nil || s.accountTestSvc.accountRepo == nil {
		return nil, fmt.Errorf("account reader unavailable")
	}
	if err := s.currentCodexPlan(ctx, plan); err != nil {
		return nil, err
	}
	started := time.Now()
	account, err := s.accountTestSvc.accountRepo.GetByID(ctx, plan.AccountID)
	if err != nil || account == nil {
		return nil, fmt.Errorf("cannot load quality test account")
	}
	repo, ok := s.planRepo.(ScheduledCodexRunRepository)
	if !ok {
		return nil, fmt.Errorf("conditional Codex progress unavailable")
	}
	if changed, err := repo.SetCodexAudit(ctx, plan.ID, plan.UpdatedAt, &ChanshuiAuditState{ID: fmt.Sprintf("local-%d-%d", plan.ID, started.UnixNano()), Status: "running", StartedAt: started, ExpiresAt: started.Add(15 * time.Minute).Unix()}); err != nil || !changed {
		return nil, fmt.Errorf("cannot persist local evaluation progress")
	}
	pauses, _ := account.Extra[ChanshuiQualityPausesExtraKey].(map[string]any)
	_, paused := pauses[strconv.FormatInt(plan.ID, 10)]
	ask := func(ctx context.Context, effort, instructions, prompt string, timeout time.Duration, accept func(string) error) (codexcandy.Answer, int, error) {
		var total codexcandy.Usage
		var out codexcandy.Answer
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			if err := s.currentCodexPlan(ctx, plan); err != nil {
				return out, attempt - 1, err
			}
			select {
			case codexQualitySlots <- struct{}{}:
			case <-ctx.Done():
				return out, attempt - 1, ctx.Err()
			}
			if err := s.currentCodexPlan(ctx, plan); err != nil {
				<-codexQualitySlots
				return out, attempt - 1, err
			}
			requestCtx, cancel := context.WithTimeout(ctx, timeout)
			var retry bool
			out, retry, err = s.accountTestSvc.askCodexQuality(requestCtx, plan.AccountID, plan.ModelID, effort, instructions, prompt)
			cancel()
			<-codexQualitySlots
			total.InputTokens += out.Usage.InputTokens
			total.OutputTokens += out.Usage.OutputTokens
			total.ReasoningTokens += out.Usage.ReasoningTokens
			out.Usage = total
			if err == nil && accept != nil {
				err = accept(out.Text)
				retry = err != nil
			}
			if err == nil || !retry || attempt == 3 {
				return out, attempt, err
			}
			if err = codexcandy.Sleep(ctx, time.Duration(1<<attempt)*time.Second); err != nil {
				return out, attempt, err
			}
		}
		return out, 3, err
	}
	evalCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	wait := s.codexWait
	if wait == nil {
		wait = codexcandy.Sleep
	}
	report := codexcandy.Evaluate(evalCtx, plan.ModelID, plan.CodexConfig, paused, ask, wait)
	if err := s.currentCodexPlan(ctx, plan); err != nil {
		return nil, err
	}
	// Model output is untrusted. Reuse credential redaction before persistence;
	// public group views derive their own allowlisted summary from this report.
	secret := account.GetCredential("api_key")
	raw, err := json.Marshal(report)
	if err != nil {
		return nil, fmt.Errorf("cannot encode Codex evaluation")
	}
	var tree map[string]any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	raw, err = json.Marshal(chanshui.Redact(tree, secret, ""))
	if err != nil {
		return nil, fmt.Errorf("cannot encode Codex evaluation")
	}
	finished := time.Now()
	return &ScheduledTestResult{Status: report.Status, ResponseText: string(raw), ErrorMessage: report.Reason,
		StartedAt: started, FinishedAt: finished, LatencyMs: finished.Sub(started).Milliseconds()}, nil
}

func supportsCodexQualityProtocol(account *Account) bool {
	if account.IsOpenAI() || account.IsGeminiOpenAIProtocol() {
		return true
	}
	if !account.RoutesProtocolByInbound() {
		return false
	}
	switch account.GetAPIProtocol() {
	case APIProtocolResponses, APIProtocolChatCompletions, APIProtocolAdaptive:
		return true
	default:
		return false
	}
}

// askCodexQuality reuses account URL validation, pinning, model mapping, TLS,
// proxy and authentication. The evaluator never receives the account's key.
func (s *AccountTestService) askCodexQuality(ctx context.Context, accountID int64, model, effort, instructions, prompt string) (codexcandy.Answer, bool, error) {
	account, err := s.accountRepo.GetByID(ctx, accountID)
	if err != nil || account == nil || account.Status != StatusActive || account.IsSyntheticUITest() {
		return codexcandy.Answer{}, false, fmt.Errorf("quality test account unavailable")
	}
	if !supportsCodexQualityProtocol(account) {
		return codexcandy.Answer{}, false, fmt.Errorf("codex evaluation requires an OpenAI-compatible account")
	}
	credential := account
	if account.IsCredentialShadow() {
		credential, err = resolveCredentialAccount(ctx, s.accountRepo, account)
		if err != nil {
			return codexcandy.Answer{}, false, fmt.Errorf("quality credential unavailable")
		}
	}
	model = account.GetMappedModel(model)
	isOAuth := credential.IsOAuth()
	if isOAuth {
		model = normalizeOpenAIModelForUpstream(credential, model)
	}
	body, headers := codexcandy.NewTurn(strconv.FormatInt(credential.ID, 10), model, effort, instructions, prompt)
	url := chatgptCodexAPIURL
	chat := false
	if !isOAuth {
		if credential.Type != AccountTypeAPIKey {
			return codexcandy.Answer{}, false, fmt.Errorf("unsupported quality credential type")
		}
		baseURL := credential.GetOpenAIBaseURL()
		if credential.UsesNativeCNResponses() && credential.IsAdaptiveAPIProtocol() {
			baseURL = credential.GetCNProtocolBaseURL(APIProtocolResponses)
		}
		base, err := s.validateUpstreamBaseURL(baseURL)
		if err != nil {
			return codexcandy.Answer{}, false, fmt.Errorf("invalid quality upstream URL")
		}
		chat = credential.IsCloudflareOpenAI() || !openai_compat.ShouldUseResponsesAPI(account.Extra)
		if account.RoutesProtocolByInbound() {
			chat = account.GetAPIProtocol() != APIProtocolResponses && !account.UsesNativeCNResponses()
		}
		body, err = lowerCodexQualityRequest(body, chat)
		if err != nil {
			return codexcandy.Answer{}, false, err
		}
		headers.Del("X-Openai-Internal-Codex-Responses-Lite")
		url = buildOpenAIResponsesURLForPlatform(credential.Platform, base)
		if chat {
			url = buildOpenAIChatCompletionsURL(base)
		}
	}
	req, err := http.NewRequestWithContext(WithHTTPUpstreamProfile(ctx, HTTPUpstreamProfileOpenAI), http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return codexcandy.Answer{}, false, fmt.Errorf("cannot build quality request")
	}
	req.Header = headers
	if isOAuth && credential.IsOpenAIAgentIdentity() {
		auth, err := buildAgentIdentityAuthenticationHeaders(ctx, s.accountRepo, s.agentIdentityWS, &s.agentIdentityTaskMu, credential)
		if err != nil {
			return codexcandy.Answer{}, false, fmt.Errorf("quality authentication unavailable")
		}
		for key, values := range auth {
			req.Header[key] = values
		}
	} else {
		token := credential.GetOpenAIProtocolAPIKey()
		if isOAuth {
			token = credential.GetOpenAIAccessToken()
		}
		if strings.TrimSpace(token) == "" {
			return codexcandy.Answer{}, false, fmt.Errorf("quality authentication unavailable")
		}
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if isOAuth {
		req.Host = "chatgpt.com"
		req.Header.Set("OpenAI-Beta", "responses=experimental")
		setOpenAIChatGPTAccountHeaders(req.Header, credential)
		if customUA := strings.TrimSpace(credential.GetOpenAIUserAgent()); customUA != "" {
			req.Header.Set("User-Agent", customUA)
		}
	}
	credential.ApplyHeaderOverrides(req.Header)
	proxy := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxy = account.Proxy.URL()
	}
	resp, err := s.doOpenAIAccountTestUpstream(req, proxy, account, true)
	if err != nil {
		return codexcandy.Answer{}, true, fmt.Errorf("quality upstream request failed")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return codexcandy.Answer{}, resp.StatusCode == 408 || resp.StatusCode >= 500, fmt.Errorf("quality upstream HTTP %d", resp.StatusCode)
	}
	out, err := codexcandy.ReadAnswer(resp.Body, chat)
	authorization := req.Header.Get("Authorization")
	out.Text, _ = chanshui.Redact(out.Text, authorization, "").(string)
	if _, token, ok := strings.Cut(authorization, " "); ok {
		out.Text, _ = chanshui.Redact(out.Text, strings.TrimSpace(token), "").(string)
	}
	for _, key := range []string{"api_key", "access_token", "refresh_token", "id_token", "client_secret", "token"} {
		out.Text, _ = chanshui.Redact(out.Text, credential.GetCredential(key), "").(string)
	}
	return out, err != nil, err
}

func lowerCodexQualityRequest(raw []byte, chat bool) ([]byte, error) {
	var request map[string]any
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, err
	}
	for _, key := range []string{"client_metadata", "prompt_cache_key"} {
		delete(request, key)
	}
	if reasoning, ok := request["reasoning"].(map[string]any); ok {
		delete(reasoning, "context")
	}
	if input, ok := request["input"].([]any); ok {
		for _, item := range input {
			if message, ok := item.(map[string]any); ok {
				delete(message, "internal_chat_message_metadata_passthrough")
				delete(message, "id")
			}
		}
	}
	raw, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	raw, _, err = adaptResponsesClientToolsForAnthropic(raw)
	if err != nil || !chat {
		return raw, err
	}
	var responses apicompat.ResponsesRequest
	if err = json.Unmarshal(raw, &responses); err != nil {
		return nil, err
	}
	converted, err := apicompat.ResponsesToChatCompletionsRequest(&responses)
	if err != nil {
		return nil, err
	}
	converted.StreamOptions = &apicompat.ChatStreamOptions{IncludeUsage: true}
	return json.Marshal(converted)
}
