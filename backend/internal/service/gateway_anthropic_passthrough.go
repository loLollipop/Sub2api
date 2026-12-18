package service

// Anthropic APIKey 直通（passthrough）转发路径及其流式/非流式响应与 usage 解析。

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/util/clientprivacy"
	"github.com/Wei-Shaw/sub2api/internal/util/responseheaders"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"

	"github.com/gin-gonic/gin"
)

type anthropicPassthroughForwardInput struct {
	Body          []byte
	Parsed        *ParsedRequest
	RequestModel  string
	OriginalModel string
	RequestStream bool
	StartTime     time.Time
}

// Error diagnostics must not grow to the normal model-content response limit.
// Only terminal error events use this cap; ordinary output keeps its own limit.
const anthropicPassthroughMaxErrorEventBytes = 1 << 20

func (s *GatewayService) forwardAnthropicAPIKeyPassthrough(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
	reqModel string,
	originalModel string,
	reqStream bool,
	startTime time.Time,
) (*ForwardResult, error) {
	return s.forwardAnthropicAPIKeyPassthroughWithInput(ctx, c, account, anthropicPassthroughForwardInput{
		Body:          body,
		RequestModel:  reqModel,
		OriginalModel: originalModel,
		RequestStream: reqStream,
		StartTime:     startTime,
	})
}

const anthropicSSEInterruptedErrorPayload = `{"type":"error","error":{"type":"upstream_error","message":"Upstream stream interrupted"}}`

// isCompleteAnthropicSSEDataPayload reports whether a data: line carries a
// syntactically complete payload (either "[DONE]" or valid JSON). Truncated
// lines such as `{"type":"content_block_delta","index":1,"de` return false so
// they remain buffered until the blank-line boundary and are dropped if the
// upstream disconnects mid-frame.
func isCompleteAnthropicSSEDataPayload(data string) bool {
	trimmed := strings.TrimSpace(data)
	if trimmed == "[DONE]" {
		return true
	}
	if len(trimmed) < 2 {
		return false
	}
	last := trimmed[len(trimmed)-1]
	if last != '}' && last != ']' {
		return false
	}
	return gjson.Valid(trimmed)
}

// detectGluedAnthropicSSEErrorHeader detects an upstream-corrupted SSE data
// line where a truncated JSON payload had an "event: error" header appended
// directly onto the same line without a newline separator, e.g.:
//
//	data: {"type":"content_block_delta","index":1,"deevent: error
//
// Valid JSON payloads always pass gjson.Valid, so legitimate model output
// containing "event: error" inside a JSON string is never matched.
func detectGluedAnthropicSSEErrorHeader(data string) (string, bool) {
	trimmed := strings.TrimSpace(data)
	if trimmed == "" || trimmed == "[DONE]" {
		return "", false
	}
	if !strings.HasSuffix(trimmed, "error") {
		return "", false
	}
	idx := strings.LastIndex(trimmed, "event:")
	if idx < 0 {
		return "", false
	}
	if strings.TrimSpace(trimmed[idx+len("event:"):]) != "error" {
		return "", false
	}
	if gjson.Valid(trimmed) {
		return "", false
	}
	return "event: error", true
}

// Hold headers and incomplete JSON until a complete data payload is observed.
// Complete data lines are released immediately so downstream disconnects are
// noticed without waiting for another upstream read. Pending bytes use the same
// bound as the caller's scanner; large, valid single-line model output passes.
type passthroughSSEEventBuffer struct {
	wire       []byte
	data       []byte
	dataLines  int
	inProgress bool
	limit      int
}

var errIncompletePassthroughSSEEvent = errors.New("incomplete SSE data payload")

func (b *passthroughSSEEventBuffer) addLine(line string) (wire, payload string, err error) {
	if line == "" {
		if b.dataLines > 0 {
			return "", "", errIncompletePassthroughSSEEvent
		}
		wire = string(b.wire) + "\n"
		b.wire = b.wire[:0]
		b.inProgress = false
		return wire, "", nil
	}
	if data, ok := extractAnthropicSSEDataLine(line); ok {
		if b.dataLines > 0 {
			if len(b.wire)+len(line)+1 > b.limit {
				return "", "", bufio.ErrTooLong
			}
			b.data = append(b.data, '\n')
			b.data = append(b.data, data...)
			data = string(b.data)
		}
		if isCompleteAnthropicSSEDataPayload(data) {
			wire = string(b.wire) + line + "\n"
			b.wire = b.wire[:0]
			b.data = b.data[:0]
			b.dataLines = 0
			b.inProgress = true
			return wire, data, nil
		}
		if b.dataLines == 0 {
			b.data = append(b.data[:0], data...)
		}
		b.dataLines++
	}
	if len(b.wire)+len(line)+1 > b.limit {
		return "", "", bufio.ErrTooLong
	}
	b.wire = append(b.wire, line...)
	b.wire = append(b.wire, '\n')
	return "", "", nil
}

// Drop bytes that have never reached the client, closing only an already
// released event. A subsequent gateway error then starts at a clean boundary.
func (b *passthroughSSEEventBuffer) finish() string {
	b.wire = b.wire[:0]
	b.data = b.data[:0]
	b.dataLines = 0
	if b.inProgress {
		b.inProgress = false
		return "\n"
	}
	return ""
}

func (b *passthroughSSEEventBuffer) pending() bool {
	return b.inProgress || len(b.wire) > 0
}

func (b *passthroughSSEEventBuffer) errorMetadata() string {
	if b.dataLines > 0 {
		return ""
	}
	var metadata strings.Builder
	for _, line := range strings.Split(string(b.wire), "\n") {
		if strings.HasPrefix(line, "id:") || strings.HasPrefix(line, "retry:") || strings.HasPrefix(line, ":") {
			_, _ = metadata.WriteString(line + "\n")
		}
	}
	return metadata.String()
}

func (s *GatewayService) forwardAnthropicAPIKeyPassthroughWithInput(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	input anthropicPassthroughForwardInput,
) (*ForwardResult, error) {
	token, tokenType, err := s.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	if tokenType != "apikey" {
		return nil, fmt.Errorf("anthropic api key passthrough requires apikey token, got: %s", tokenType)
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	logger.LegacyPrintf("service.gateway", "[Anthropic 自动透传] 命中 API Key 透传分支: account=%d name=%s model=%s stream=%v",
		account.ID, account.Name, input.RequestModel, input.RequestStream)

	if c != nil {
		c.Set("anthropic_passthrough", true)
	}
	// Pre-filter: strip empty text blocks (including nested in tool_result) to prevent upstream 400.
	input.Body = StripEmptyTextBlocks(input.Body)
	// Pre-filter: strip web-search history blocks the upstream cannot accept
	// (emulation-synthesized ones always; genuine ones additionally for
	// passback-required third-party upstreams such as GLM/Kimi/DeepSeek,
	// which reject server_tool_use with 400). input.RequestModel 已是映射后的模型 ID。
	input.Body = FilterWebSearchHistoryBlocks(input.Body, input.RequestModel)
	if input.Parsed != nil {
		// 透传分支也会改写实际 wire body，成功 usage hash 依赖这里同步当前 body。
		if err := input.Parsed.ReplaceBody(input.Body); err != nil {
			return nil, err
		}
	}

	var resp *http.Response
	retryStart := time.Now()
	for attempt := 1; attempt <= maxRetryAttempts; attempt++ {
		upstreamCtx, releaseUpstreamCtx := detachStreamUpstreamContext(ctx, input.RequestStream)
		upstreamReq, wireBody, err := s.buildUpstreamRequestAnthropicAPIKeyPassthrough(upstreamCtx, c, account, input.Body, token)
		releaseUpstreamCtx()
		if err != nil {
			return nil, err
		}
		if input.Parsed != nil && !bytes.Equal(wireBody, input.Body) {
			// build 阶段会按 beta 能力清理 body，发送前同步到 ParsedRequest 当前视图。
			if err := input.Parsed.ReplaceBody(wireBody); err != nil {
				return nil, err
			}
			input.Body = input.Parsed.Body.Bytes()
		}

		resp, err = s.httpUpstream.DoWithTLS(upstreamReq, proxyURL, account.ID, account.Concurrency, s.tlsFPProfileService.ResolveTLSProfile(account))
		if err != nil {
			if resp != nil && resp.Body != nil {
				_ = resp.Body.Close()
			}
			// A transport failure has no upstream HTTP status. Return a typed
			// failover error so the request handler can try the next account in
			// the same group instead of committing an immediate 502 here.
			return nil, s.handleAnthropicUpstreamTransportError(
				ctx,
				c,
				account,
				safeUpstreamURL(upstreamReq.URL.String()),
				true,
				err,
			)
		}

		// 透传分支禁止 400 请求体降级重试（该重试会改写请求体）
		if resp.StatusCode >= 400 && resp.StatusCode != 400 && s.shouldRetryUpstreamErrorForResponse(account, resp) {
			if resp.StatusCode == http.StatusNotFound {
				respBody, _ := s.readUpstreamErrorBody(resp)
				_ = resp.Body.Close()
				resp.Body = io.NopCloser(bytes.NewReader(respBody))
				if isUpstreamRouteNotFound(resp.StatusCode, respBody) {
					break
				}
			}
			if attempt < maxRetryAttempts {
				elapsed := time.Since(retryStart)
				if elapsed >= maxRetryElapsed {
					break
				}

				delay := retryBackoffDelay(attempt)
				remaining := maxRetryElapsed - elapsed
				if delay > remaining {
					delay = remaining
				}
				if delay <= 0 {
					break
				}

				respBody, _ := s.readUpstreamErrorBody(resp)
				_ = resp.Body.Close()
				appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
					ProxyID:            opsUpstreamProxyID(account),
					ProxyName:          opsUpstreamProxyName(account),
					Platform:           account.Platform,
					AccountID:          account.ID,
					AccountName:        account.Name,
					UpstreamStatusCode: resp.StatusCode,
					UpstreamRequestID:  resp.Header.Get("x-request-id"),
					UpstreamURL:        safeUpstreamURL(upstreamReq.URL.String()),
					Passthrough:        true,
					Kind:               "retry",
					Message:            extractUpstreamErrorMessage(respBody),
					Detail: func() string {
						if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
							return truncateString(string(respBody), s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
						}
						return ""
					}(),
				})
				logger.LegacyPrintf("service.gateway", "Anthropic passthrough account %d: upstream error %d, retry %d/%d after %v (elapsed=%v/%v)",
					account.ID, resp.StatusCode, attempt, maxRetryAttempts, delay, elapsed, maxRetryElapsed)
				if err := sleepWithContext(ctx, delay); err != nil {
					return nil, err
				}
				continue
			}
			break
		}

		break
	}
	if resp == nil || resp.Body == nil {
		return nil, errors.New("upstream request failed: empty response")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := s.readUpstreamErrorBody(resp)
		_ = resp.Body.Close()
		resp.Body = io.NopCloser(bytes.NewReader(respBody))

		if s.shouldRetryUpstreamErrorForResponse(account, resp) {
			if s.shouldFailoverUpstreamResponse(resp.StatusCode, resp.Header, respBody) {
				logger.LegacyPrintf("service.gateway", "[Anthropic Passthrough] Upstream error (retry exhausted, failover): Account=%d(%s) Status=%d RequestID=%s Body=%s",
					account.ID, account.Name, resp.StatusCode, resp.Header.Get("x-request-id"), truncateString(string(respBody), 1000))

				s.handleRetryExhaustedSideEffects(ctx, resp, account, input.RequestModel)
				appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
					ProxyID:            opsUpstreamProxyID(account),
					ProxyName:          opsUpstreamProxyName(account),
					Platform:           account.Platform,
					AccountID:          account.ID,
					AccountName:        account.Name,
					UpstreamStatusCode: resp.StatusCode,
					UpstreamRequestID:  resp.Header.Get("x-request-id"),
					Passthrough:        true,
					Kind:               "retry_exhausted_failover",
					Message:            extractUpstreamErrorMessage(respBody),
					Detail: func() string {
						if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
							return truncateString(string(respBody), s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
						}
						return ""
					}(),
				})
				return nil, &UpstreamFailoverError{
					StatusCode:             resp.StatusCode,
					ResponseBody:           respBody,
					ResponseHeaders:        resp.Header.Clone(),
					RetryableOnSameAccount: PoolModeSameAccountRetry(account, resp.StatusCode, resp.Header, respBody),
					AnthropicPassthrough:   true,
				}
			}
			return s.handleRetryExhaustedError(ctx, resp, c, account, input.RequestModel)
		}

		if s.shouldFailoverUpstreamResponse(resp.StatusCode, resp.Header, respBody) {
			logger.LegacyPrintf("service.gateway", "[Anthropic Passthrough] Upstream error (failover): Account=%d(%s) Status=%d RequestID=%s Body=%s",
				account.ID, account.Name, resp.StatusCode, resp.Header.Get("x-request-id"), truncateString(string(respBody), 1000))

			s.handleFailoverSideEffects(ctx, resp, account, input.RequestModel)
			appendOpsUpstreamError(c, OpsUpstreamErrorEvent{
				ProxyID:            opsUpstreamProxyID(account),
				ProxyName:          opsUpstreamProxyName(account),
				Platform:           account.Platform,
				AccountID:          account.ID,
				AccountName:        account.Name,
				UpstreamStatusCode: resp.StatusCode,
				UpstreamRequestID:  resp.Header.Get("x-request-id"),
				Passthrough:        true,
				Kind:               "failover",
				Message:            extractUpstreamErrorMessage(respBody),
				Detail: func() string {
					if s.cfg != nil && s.cfg.Gateway.LogUpstreamErrorBody {
						return truncateString(string(respBody), s.cfg.Gateway.LogUpstreamErrorBodyMaxBytes)
					}
					return ""
				}(),
			})
			return nil, &UpstreamFailoverError{
				StatusCode:             resp.StatusCode,
				ResponseBody:           respBody,
				ResponseHeaders:        resp.Header.Clone(),
				RetryableOnSameAccount: PoolModeSameAccountRetry(account, resp.StatusCode, resp.Header, respBody),
				AnthropicPassthrough:   true,
			}
		}
		return s.handleErrorResponse(ctx, resp, c, account, input.RequestModel)
	}

	var usage *ClaudeUsage
	var firstTokenMs *int
	var clientDisconnect bool
	if input.RequestStream {
		if resp.StatusCode >= 200 && resp.StatusCode < 300 && strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
			ArmOpenAIStreamSSEKeepalive(c)
		}
		streamResult, err := s.handleStreamingResponseAnthropicAPIKeyPassthrough(ctx, resp, c, account, input.StartTime, input.RequestModel)
		if err != nil {
			// 流中断时保留已观测到的 usage 与错误一起返回，避免上游已计量的请求
			// 完全漏记漏计费（issue #5148）。
			if partial := partialStreamUsageResult(c, resp, streamResult, input.OriginalModel, input.RequestModel, input.StartTime, err); partial != nil {
				return partial, err
			}
			return nil, err
		}
		usage = streamResult.usage
		firstTokenMs = streamResult.firstTokenMs
		clientDisconnect = streamResult.clientDisconnect
	} else {
		usage, err = s.handleNonStreamingResponseAnthropicAPIKeyPassthrough(ctx, resp, c, account)
		if err != nil {
			return nil, err
		}
	}
	if usage == nil {
		usage = &ClaudeUsage{}
	}

	return &ForwardResult{
		RequestID:                     resp.Header.Get("x-request-id"),
		UpstreamHeaders:               resp.Header,
		Usage:                         *usage,
		Model:                         input.OriginalModel,
		UpstreamModel:                 input.RequestModel,
		UpstreamResponseModel:         observedUpstreamResponseModel(c),
		UpstreamResponseModelConflict: observedUpstreamResponseModelConflict(c),
		UpstreamResponseServiceTier:   observedUpstreamResponseServiceTier(c),
		Stream:                        input.RequestStream,
		Duration:                      time.Since(input.StartTime),
		FirstTokenMs:                  firstTokenMs,
		ClientDisconnect:              clientDisconnect,
	}, nil
}

func (s *GatewayService) buildUpstreamRequestAnthropicAPIKeyPassthrough(
	ctx context.Context,
	c *gin.Context,
	account *Account,
	body []byte,
	token string,
) (*http.Request, []byte, error) {
	body = stripDeferredToolCacheControl(body)
	// 密钥级 cache TTL 覆盖（见 anthropic_cache_ttl_override.go）：正常 Forward 路径在
	// 透传分支之前就 return 了，这里必须自己补上，否则密钥上设的「强制 1h/5m」对
	// passthrough 账号完全无效。inherit 时 resolve 返回 apply=false，一字不改。
	if ttlMode, applyTTL := s.resolveAnthropicCacheTTLMode(ctx, c, account, body); applyTTL {
		body = forceEphemeralCacheControlTTL(body, ttlMode)
	}
	// 透传路径只替换认证，但这两条是上游硬约束，不规整就是必然 400：
	//   - cache_control 的 ttl 顺序（1h 不得跟在 5m 后面）
	//   - Claude 5.x 不接受 thinking.type="enabled"
	body = normalizeCacheControlTTLOrder(body)
	body = sanitizeAnthropicThinkingForModel(body, gjson.GetBytes(body, "model").String())
	if rewritten, changed := ensureDeepSeekThinkingReplayPlaceholders(body, gjson.GetBytes(body, "model").String()); changed {
		body = rewritten
	}
	targetURL := claudeAPIURL
	baseURL := getAnthropicGatewayBaseURL(account)
	if baseURL != "" {
		validatedURL, err := s.validateUpstreamBaseURL(baseURL)
		if err != nil {
			return nil, nil, err
		}
		targetURL = buildAnthropicMessagesURL(validatedURL)
	}

	// 能力维度 body sanitize：透传路径上 anthropic-beta header 原样透传客户端值，
	// 依此决定是否保留 body 中的 context_management。避免“客户端 body 带字段但
	// header 忘记带 beta token”的客户端 bug 在透传场景下让上游 400。
	clientBeta := ""
	if c != nil && c.Request != nil {
		clientBeta = getHeaderRaw(c.Request.Header, "anthropic-beta")
	}
	// 账号覆写了 anthropic-beta 时，覆写值即最终上游值：净化以覆写值为准
	if beta, ok := account.HeaderOverrideValue("anthropic-beta"); ok {
		clientBeta = beta
	}
	if sanitized, changed := sanitizeAnthropicBodyForBetaTokens(body, clientBeta); changed {
		body = sanitized
	}
	if sanitized, changed := sanitizeAnthropicFallbackFields(body, clientBeta); changed {
		body = sanitized
	}

	// Ollama Cloud DeepSeek 出站 max_tokens clamp：判定与上方 targetURL 的
	// base 取值同源，详见 helper 注释。
	body = clampOllamaCloudAnthropicMessagesMaxTokens(account, baseURL, body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(body))
	if err != nil {
		return nil, nil, err
	}

	if c != nil && c.Request != nil {
		for key, values := range c.Request.Header {
			lowerKey := strings.ToLower(strings.TrimSpace(key))
			if !allowedHeaders[lowerKey] {
				continue
			}
			wireKey := resolveWireCasing(key)
			for _, v := range values {
				addHeaderRaw(req.Header, wireKey, v)
			}
		}
	}

	// 覆盖入站鉴权残留，并注入上游认证
	req.Header.Del("authorization")
	req.Header.Del("x-api-key")
	req.Header.Del("x-goog-api-key")
	req.Header.Del("cookie")
	// Ollama Cloud Anthropic 兼容端点按实际 base_url 强制 Bearer（同上方
	// targetURL 的 base 取值），其余保持 extra/default 行为。
	setAnthropicAPIKeyAuthHeader(req.Header, account, token, baseURL)

	if getHeaderRaw(req.Header, "content-type") == "" {
		setHeaderRaw(req.Header, "content-type", "application/json")
	}
	if getHeaderRaw(req.Header, "anthropic-version") == "" {
		setHeaderRaw(req.Header, "anthropic-version", "2023-06-01")
	}

	// body 声明了 thinking.display="updates" 时补上它的必需 beta（透传路径原样转发
	// 客户端 beta，不会自动补；账号级覆写仍在下一行最终生效）。
	applyThinkingDisplayUpdatesBetaHeader(req.Header, body)

	// body 里有 ttl="1h" 断点（客户端自带，或上面密钥级覆盖刚写入）时必须带
	// extended-cache-ttl beta，否则上游静默按 5m 建缓存。
	applyExtendedCacheTTLBetaHeader(req.Header, body)

	// 账号级请求头覆写（最终生效，覆盖上面所有来源的同名头）
	account.ApplyHeaderOverrides(req.Header)
	filterSonnet55ToolsetBetaHeader(req.Header, body, gjson.GetBytes(body, "model").String())

	return req, body, nil
}

func (s *GatewayService) handleStreamingResponseAnthropicAPIKeyPassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
	startTime time.Time,
	model string,
) (*streamingResult, error) {
	observer := upstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = beginUpstreamResponseModelObservation(c)
	}
	if s.rateLimitService != nil {
		s.rateLimitService.UpdateSessionWindow(ctx, account, resp.Header)
	}

	writeAnthropicPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)

	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "text/event-stream"
	}
	c.Header("Content-Type", responseheaders.ContentType(contentType, "text/event-stream"))
	if c.Writer.Header().Get("Cache-Control") == "" {
		c.Header("Cache-Control", "no-cache")
	}
	if c.Writer.Header().Get("Connection") == "" {
		c.Header("Connection", "keep-alive")
	}
	c.Header("X-Accel-Buffering", "no")

	w := c.Writer
	flusher, ok := w.(http.Flusher)
	if !ok {
		return nil, errors.New("streaming not supported")
	}

	usage := &ClaudeUsage{}
	var firstTokenMs *int
	clientDisconnected := false
	sawTerminalEvent := false
	pendingTerminalHeader, pendingTerminalHasData := false, false
	pendingErrorHeader := ""
	var pendingErrorLines strings.Builder
	var pendingErrorData strings.Builder
	pendingErrorDataLines := 0
	pendingErrorBytes := 0
	errorEventTooLarge := func() (*streamingResult, error) {
		const message = "upstream error event exceeds size limit"
		setOpsUpstreamError(c, http.StatusBadGateway, message, "")
		MarkOpsStreamFailure(c, "upstream_error", "", message, http.StatusBadGateway)
		return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, &AnthropicPassthroughStreamError{
			StatusCode: http.StatusBadGateway,
			ErrorType:  "upstream_error",
			Message:    message,
		}
	}
	finishStreamError := func(payload, wire string) (*streamingResult, error) {
		// Error envelopes never establish usage, even if they also contain a
		// message_delta type or usage fields. Keep the last accepted usage event.
		if IsUpstreamFinancialError(0, []byte(payload)) {
			setOpsUpstreamError(c, http.StatusBadGateway, extractUpstreamErrorMessage([]byte(payload)), "")
			if !clientDisconnected {
				WriteUpstreamFinancialError(c, 0, []byte(payload))
			}
			return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, nil
		}
		if len(wire) > anthropicPassthroughMaxErrorEventBytes {
			return errorEventTooLarge()
		}
		status, errorType, message := anthropicStreamErrorSemantics(payload)
		setOpsUpstreamError(c, status, message, "")
		MarkOpsStreamFailure(c, errorType, "", message, status)
		streamErr := &AnthropicPassthroughStreamError{
			StatusCode: status,
			ErrorType:  errorType,
			Message:    message,
			RawData:    payload,
		}
		if !clientDisconnected {
			// Classify the original payload above, then redact only the client
			// copy. Keep the SSE envelope and never append a second error.
			wire = clientprivacy.ErrorSSE(wire)
			if !gjson.Valid(payload) {
				wire = "event: error\ndata: {\"type\":\"error\",\"error\":{\"type\":\"upstream_error\",\"message\":\"Upstream returned an invalid error event\"}}\n\n"
			}
			n, err := io.WriteString(w, wire)
			if err != nil || n != len(wire) {
				clientDisconnected = true
			} else {
				if err := flushAnthropicPassthroughError(w); err != nil {
					clientDisconnected = true
				} else {
					streamErr.ResponseWritten = true
				}
			}
		}
		return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, streamErr
	}
	finishPendingError := func() (*streamingResult, error) {
		wire := pendingErrorHeader + "\n"
		if pendingErrorLines.Len() > 0 {
			wire += pendingErrorLines.String()
		}
		payload := pendingErrorData.String()
		if pendingErrorDataLines == 0 {
			payload = anthropicSSEInterruptedErrorPayload
			wire += "data: " + payload + "\n"
		}
		return finishStreamError(payload, wire+"\n")
	}

	scanner := bufio.NewScanner(newUpstreamErrorFrameReaderWithErrorLimit(resp.Body, resolveUpstreamResponseReadLimit(s.cfg), anthropicPassthroughMaxErrorEventBytes))
	maxLineSize := defaultMaxLineSize
	if s.cfg != nil && s.cfg.Gateway.MaxLineSize > 0 {
		maxLineSize = s.cfg.Gateway.MaxLineSize
	}
	scanBuf := getSSEScannerBuf64K()
	attachSSEScannerBuffer(scanner, scanBuf[:], maxLineSize)

	type scanEvent struct {
		line string
		err  error
	}
	events := make(chan scanEvent, 16)
	done := make(chan struct{})
	sendEvent := func(ev scanEvent) bool {
		select {
		case events <- ev:
			return true
		case <-done:
			return false
		}
	}
	var lastReadAt int64
	atomic.StoreInt64(&lastReadAt, time.Now().UnixNano())
	go func(scanBuf *sseScannerBuf64K) {
		defer putSSEScannerBuf64K(scanBuf)
		defer close(events)
		for scanner.Scan() {
			atomic.StoreInt64(&lastReadAt, time.Now().UnixNano())
			if !sendEvent(scanEvent{line: scanner.Text()}) {
				return
			}
		}
		if err := scanner.Err(); err != nil {
			_ = sendEvent(scanEvent{err: err})
		}
	}(scanBuf)
	defer close(done)

	streamInterval := time.Duration(0)
	if s.cfg != nil && s.cfg.Gateway.StreamDataIntervalTimeout > 0 {
		streamInterval = time.Duration(s.cfg.Gateway.StreamDataIntervalTimeout) * time.Second
	}
	var intervalTicker *time.Ticker
	if streamInterval > 0 {
		intervalTicker = time.NewTicker(streamInterval)
		defer intervalTicker.Stop()
	}
	var intervalCh <-chan time.Time
	if intervalTicker != nil {
		intervalCh = intervalTicker.C
	}

	keepaliveInterval := time.Duration(0)
	if s.cfg != nil && s.cfg.Gateway.StreamKeepaliveInterval > 0 {
		keepaliveInterval = time.Duration(s.cfg.Gateway.StreamKeepaliveInterval) * time.Second
	}
	var keepaliveTimer *time.Timer
	if keepaliveInterval > 0 {
		keepaliveTimer = time.NewTimer(keepaliveInterval)
		defer keepaliveTimer.Stop()
	}
	var keepaliveCh <-chan time.Time
	if keepaliveTimer != nil {
		keepaliveCh = keepaliveTimer.C
	}
	lastDataAt := time.Now()
	resetKeepaliveTimer := func() {
		if keepaliveTimer == nil {
			return
		}
		if !keepaliveTimer.Stop() {
			select {
			case <-keepaliveTimer.C:
			default:
			}
		}
		keepaliveTimer.Reset(keepaliveInterval)
	}
	frame := passthroughSSEEventBuffer{limit: maxLineSize}
	discardOrClosePartialEvent := func() {
		closing := frame.finish()
		pendingTerminalHeader, pendingTerminalHasData = false, false
		if closing != "" && !clientDisconnected {
			if _, err := io.WriteString(w, closing); err != nil {
				clientDisconnected = true
			}
		}
	}

	for {
		select {
		case ev, ok := <-events:
			if !ok {
				discardOrClosePartialEvent()
				if pendingErrorHeader != "" {
					return finishPendingError()
				}
				if !clientDisconnected {
					// 兜底补刷，确保最后一个未以空行结尾的事件也能及时送达客户端。
					flusher.Flush()
				}
				if !sawTerminalEvent {
					if clientDisconnected && streamInterval > 0 {
						lastRead := time.Unix(0, atomic.LoadInt64(&lastReadAt))
						if time.Since(lastRead) >= streamInterval {
							return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: true}, fmt.Errorf("stream usage incomplete after timeout")
						}
					}
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, fmt.Errorf("stream usage incomplete: missing terminal event")
				}
				return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, nil
			}
			if ev.err != nil {
				discardOrClosePartialEvent()
				if !clientDisconnected {
					flusher.Flush()
				}
				if errors.Is(ev.err, errUpstreamErrorFrameTooLarge) {
					return errorEventTooLarge()
				}
				if pendingErrorHeader != "" {
					// An upstream error event remains a failure even if the socket
					// then ends with unexpected EOF instead of a final blank line.
					return finishPendingError()
				}
				if sawTerminalEvent {
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, nil
				}
				if clientDisconnected {
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: true}, fmt.Errorf("stream usage incomplete after disconnect: %w", ev.err)
				}
				if errors.Is(ev.err, context.Canceled) || errors.Is(ev.err, context.DeadlineExceeded) {
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: true}, fmt.Errorf("stream usage incomplete: %w", ev.err)
				}
				if errors.Is(ev.err, bufio.ErrTooLong) {
					logger.LegacyPrintf("service.gateway", "[Anthropic passthrough] SSE line too long: account=%d max_size=%d error=%v", account.ID, maxLineSize, ev.err)
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs}, ev.err
				}
				return &streamingResult{usage: usage, firstTokenMs: firstTokenMs}, fmt.Errorf("stream read error: %w", ev.err)
			}

			line := ev.line
			if eventName, ok := strings.CutPrefix(strings.TrimSpace(line), "event:"); ok && strings.TrimSpace(eventName) == "error" {
				if pendingErrorHeader == "" {
					metadata := frame.errorMetadata()
					discardOrClosePartialEvent()
					pendingErrorHeader = metadata + line
					pendingErrorBytes = len(pendingErrorHeader) + 2 // header newline plus final event boundary
					continue
				}
			}
			if data, ok := extractAnthropicSSEDataLine(line); ok {
				if pendingErrorHeader == "" {
					if header, glued := detectGluedAnthropicSSEErrorHeader(data); glued {
						discardOrClosePartialEvent()
						pendingErrorHeader = header
						pendingErrorBytes = len(header) + 2
						continue
					}
				}
				if upstreamFinancialFailureEnvelope([]byte(data)) || pendingErrorHeader != "" && IsUpstreamFinancialError(0, []byte(data)) {
					discardOrClosePartialEvent()
					setOpsUpstreamError(c, http.StatusBadGateway, extractUpstreamErrorMessage([]byte(data)), "")
					if !clientDisconnected {
						WriteUpstreamFinancialError(c, 0, []byte(data))
					}
					return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, nil
				}
			}
			if pendingErrorHeader != "" {
				if line == "" {
					return finishPendingError()
				}
				if len(line)+1 > anthropicPassthroughMaxErrorEventBytes-pendingErrorBytes {
					return errorEventTooLarge()
				}
				pendingErrorBytes += len(line) + 1
				_, _ = pendingErrorLines.WriteString(line)
				_ = pendingErrorLines.WriteByte('\n')
				if data, ok := extractAnthropicSSEDataLine(line); ok {
					if pendingErrorDataLines > 0 {
						_ = pendingErrorData.WriteByte('\n')
					}
					_, _ = pendingErrorData.WriteString(data)
					pendingErrorDataLines++
				}
				continue
			}
			if payload, ok := anthropicStreamErrorPayload(line); ok {
				discardOrClosePartialEvent()
				return finishStreamError(payload, line+"\n\n")
			}
			previousEventOpen := frame.inProgress
			wire, payload, frameErr := frame.addLine(line)
			if frameErr != nil {
				discardOrClosePartialEvent()
				if !clientDisconnected {
					flusher.Flush()
				}
				return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, frameErr
			}
			if _, ok := extractAnthropicSSEDataLine(line); ok && pendingTerminalHeader {
				pendingTerminalHasData = true
			}
			if payload != "" {
				if clientUpstreamBodyIsError([]byte(payload)) || upstreamFinancialFailureEnvelope([]byte(payload)) {
					frame.inProgress = previousEventOpen
					discardOrClosePartialEvent()
					return finishStreamError(payload, wire+"\n")
				}
				trimmed := strings.TrimSpace(payload)
				observer.ObserveAnthropic([]byte(trimmed))
				if pendingTerminalHeader || anthropicStreamEventIsTerminal("", trimmed) {
					sawTerminalEvent = true
					pendingTerminalHeader, pendingTerminalHasData = false, false
				}
				if firstTokenMs == nil && trimmed != "[DONE]" {
					ms := int(time.Since(startTime).Milliseconds())
					firstTokenMs = &ms
				}
				parseSSEUsagePassthrough(payload, usage)
			} else if line == "" {
				if pendingTerminalHeader && !pendingTerminalHasData {
					sawTerminalEvent = true
				}
				pendingTerminalHeader, pendingTerminalHasData = false, false
			} else if event, ok := extractOpenAISSEEventLine(line); ok {
				pendingTerminalHeader = anthropicStreamEventIsTerminal(event, "")
				pendingTerminalHasData = false
			}

			if wire != "" && !clientDisconnected {
				restored := reverseToolNamesIfPresent(c, []byte(wire))
				if _, err := w.Write(restored); err != nil {
					clientDisconnected = true
					logger.LegacyPrintf("service.gateway", "[Anthropic passthrough] Client disconnected during streaming, continue draining upstream for usage: account=%d", account.ID)
				} else if line == "" {
					flusher.Flush()
					lastDataAt = time.Now()
					resetKeepaliveTimer()
				}
			}

			// The blank line completes the terminal frame, including its usage.
			// Stop draining when the upstream keeps the connection open afterward.
			if line == "" && sawTerminalEvent {
				_ = resp.Body.Close()
				return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: clientDisconnected}, nil
			}

		case <-intervalCh:
			lastRead := time.Unix(0, atomic.LoadInt64(&lastReadAt))
			if time.Since(lastRead) < streamInterval {
				continue
			}
			discardOrClosePartialEvent()
			if !clientDisconnected {
				flusher.Flush()
			}
			if clientDisconnected {
				return &streamingResult{usage: usage, firstTokenMs: firstTokenMs, clientDisconnect: true}, fmt.Errorf("stream usage incomplete after timeout")
			}
			logger.LegacyPrintf("service.gateway", "[Anthropic passthrough] Stream data interval timeout: account=%d model=%s interval=%s", account.ID, model, streamInterval)
			if s.rateLimitService != nil {
				s.rateLimitService.HandleStreamTimeout(ctx, account, model)
			}
			return &streamingResult{usage: usage, firstTokenMs: firstTokenMs}, fmt.Errorf("stream data interval timeout")

		case <-keepaliveCh:
			if clientDisconnected {
				continue
			}
			if frame.pending() {
				resetKeepaliveTimer()
				continue
			}
			if time.Since(lastDataAt) < keepaliveInterval {
				resetKeepaliveTimer()
				continue
			}
			if _, err := fmt.Fprint(w, "event: ping\ndata: {\"type\": \"ping\"}\n\n"); err != nil {
				clientDisconnected = true
				logger.LegacyPrintf("service.gateway", "[Anthropic passthrough] Client disconnected during keepalive ping, continue draining upstream for usage: account=%d", account.ID)
				continue
			}
			flusher.Flush()
			lastDataAt = time.Now()
			resetKeepaliveTimer()
		}
	}
}

func extractAnthropicSSEDataLine(line string) (string, bool) {
	if !strings.HasPrefix(line, "data:") {
		return "", false
	}
	start := len("data:")
	for start < len(line) {
		if line[start] != ' ' && line[start] != '\t' {
			break
		}
		start++
	}
	return line[start:], true
}

func anthropicStreamErrorPayload(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if data, ok := extractAnthropicSSEDataLine(trimmed); ok {
		trimmed = strings.TrimSpace(data)
	}
	if !clientprivacy.IsErrorJSON([]byte(trimmed)) {
		return "", false
	}
	return trimmed, true
}

func anthropicStreamErrorSemantics(payload string) (status int, errType, message string) {
	errType = strings.TrimSpace(gjson.Get(payload, "error.type").String())
	if errType == "" {
		errType = "upstream_error"
	}
	message = strings.TrimSpace(gjson.Get(payload, "error.message").String())
	if message == "" {
		message = strings.TrimSpace(gjson.Get(payload, "message").String())
	}
	for _, path := range []string{"error.status_code", "status_code", "error.status", "status"} {
		value := gjson.Get(payload, path)
		if value.Type != gjson.Number && value.Type != gjson.String {
			continue
		}
		if explicit, err := strconv.Atoi(strings.TrimSpace(value.String())); err == nil && explicit >= 400 && explicit <= 599 {
			return explicit, errType, message
		}
	}
	switch errType {
	case "overloaded_error":
		status = 529
	case "rate_limit_error":
		status = http.StatusTooManyRequests
	case "invalid_request_error":
		status = http.StatusBadRequest
	case "not_found_error":
		status = http.StatusNotFound
	case "authentication_error":
		status = http.StatusUnauthorized
	case "permission_error":
		status = http.StatusForbidden
	case "api_error", "server_error":
		status = http.StatusInternalServerError
	default:
		status = http.StatusBadGateway
	}
	return status, errType, message
}

// parseSSEUsagePassthrough 从 Anthropic SSE data 行提取 usage（包级函数：
// Anthropic 平台 passthrough 与国产供应商原生 Anthropic 直通共用）。
func parseSSEUsagePassthrough(data string, usage *ClaudeUsage) {
	if usage == nil || data == "" || data == "[DONE]" {
		return
	}

	parsed := gjson.Parse(data)
	usageNode := parsed.Get("usage")
	if parsed.Get("type").String() == "message_start" {
		usageNode = parsed.Get("message.usage")
	}
	switch parsed.Get("type").String() {
	case "message_start", "message_delta":
		if v := usageNode.Get("input_tokens"); v.Exists() && v.Type != gjson.Null {
			if parsed.Get("type").String() != "message_delta" || v.Int() != 0 || hasAnthropicCacheTokenFields(usageNode) {
				usage.InputTokens = int(v.Int())
				if usageNode.Get("prompt_tokens").Int() <= 0 {
					usage.promptTotalPresent = false
				}
			}
		}
		if v := usageNode.Get("output_tokens"); v.Exists() && v.Type != gjson.Null {
			usage.OutputTokens = int(v.Int())
		}
		if v := usageNode.Get("cache_read_input_tokens"); v.Exists() && v.Type != gjson.Null {
			usage.CacheReadInputTokens = int(v.Int())
		}
	}
	mergeRawAnthropicCacheCreationUsage(usageNode, usage)

	if usageNode.Get("cache_read_input_tokens").Int() == 0 {
		if cached, ok := anthropicCacheReadAlias(usageNode); ok {
			usage.CacheReadInputTokens = cached
		}
	}

	// Kimi's Anthropic-compatible stream uses input_tokens with two meanings:
	// message_start reports total prompt input, while message_delta reports only
	// uncached input. prompt_tokens remains the total in both events. Normalize
	// to ClaudeUsage's mutually-exclusive buckets so downstream billing does not
	// subtract cache tokens from an already-uncached value.
	normalizeAnthropicCompatiblePromptUsage(usageNode, usage)
}

// Cache counters establish a reported usage split, including explicit zeroes.
// Empty/null/invalid counters cannot turn an input placeholder into final usage.
func hasAnthropicCacheTokenFields(usageNode gjson.Result) bool {
	for _, path := range []string{"cache_creation_input_tokens", "cache_read_input_tokens", "cache_creation.ephemeral_5m_input_tokens", "cache_creation.ephemeral_1h_input_tokens"} {
		if _, ok := parseSSEUsageInt(usageNode.Get(path).Value()); ok {
			return true
		}
	}
	cached, _ := anthropicCacheReadAlias(usageNode)
	return cached > 0
}

func anthropicCacheReadAlias(usageNode gjson.Result) (int, bool) {
	for _, path := range []string{"cached_tokens", "prompt_tokens_details.cached_tokens"} {
		if value, ok := parseSSEUsageInt(usageNode.Get(path).Value()); ok && value > 0 {
			return value, true
		}
	}
	if value, ok := parseSSEUsageInt(usageNode.Get("prompt_cache_hit_tokens").Value()); ok {
		return max(value, 0), true
	}
	return 0, false
}

// normalizeAnthropicCompatiblePromptUsage converts provider-native OpenAI-style
// prompt/cache fields into Claude's mutually-exclusive usage buckets. Native
// Anthropic responses do not expose these aliases and are left alone.
func normalizeAnthropicCompatiblePromptUsage(usageNode gjson.Result, usage *ClaudeUsage) bool {
	if usage == nil || !usageNode.Exists() {
		return false
	}
	promptTokens := usageNode.Get("prompt_tokens")
	promptCacheHitTokens := usageNode.Get("prompt_cache_hit_tokens")
	promptCacheMissTokens := usageNode.Get("prompt_cache_miss_tokens")
	if (!promptTokens.Exists() || promptTokens.Int() <= 0) &&
		!promptCacheHitTokens.Exists() && !promptCacheMissTokens.Exists() && !usage.promptTotalPresent {
		return false
	}

	cacheReadTokens := usage.CacheReadInputTokens
	if v := usageNode.Get("cache_read_input_tokens"); v.Exists() && v.Type != gjson.Null {
		cacheReadTokens = int(v.Int())
	}
	if cacheReadTokens == 0 {
		if v := usageNode.Get("cached_tokens"); v.Exists() {
			cacheReadTokens = int(v.Int())
		}
	}
	if cacheReadTokens == 0 {
		if v := usageNode.Get("prompt_tokens_details.cached_tokens"); v.Exists() {
			cacheReadTokens = int(v.Int())
		}
	}
	if cacheReadTokens == 0 && promptCacheHitTokens.Exists() {
		cacheReadTokens = max(int(promptCacheHitTokens.Int()), 0)
	}

	usage.CacheReadInputTokens = cacheReadTokens
	var miss *int
	if value, ok := parseSSEUsageInt(promptCacheMissTokens.Value()); ok {
		miss = &value
	}
	normalizeAnthropicPromptTotal(usage, int(promptTokens.Int()), miss)
	return true
}

func parseClaudeUsageFromResponseBody(body []byte) *ClaudeUsage {
	usage := &ClaudeUsage{}
	if len(body) == 0 {
		return usage
	}

	parsed := gjson.ParseBytes(body)
	usageNode := parsed.Get("usage")
	if !usageNode.Exists() {
		return usage
	}

	usage.InputTokens = int(usageNode.Get("input_tokens").Int())
	usage.OutputTokens = int(usageNode.Get("output_tokens").Int())
	usage.ImageOutputTokens = int(usageNode.Get("image_output_tokens").Int())
	usage.CacheReadInputTokens = int(usageNode.Get("cache_read_input_tokens").Int())
	mergeRawAnthropicCacheCreationUsage(usageNode, usage)
	if usage.CacheReadInputTokens == 0 {
		if cached := usageNode.Get("cached_tokens").Int(); cached > 0 {
			usage.CacheReadInputTokens = int(cached)
		}
	}
	normalizeAnthropicCompatiblePromptUsage(usageNode, usage)
	return usage
}

// invalidNonStreamingJSONFailoverError 把"上游 2xx 返回非 JSON body"归一为
// failover 错误（包级函数：Anthropic 平台 passthrough 与国产供应商原生
// Anthropic 直通共用）。
func invalidNonStreamingJSONFailoverError(
	ctx context.Context,
	rateLimitService *RateLimitService,
	resp *http.Response,
	account *Account,
	body []byte,
	parseErr error,
	requestedModel ...string,
) error {
	const statusCode = http.StatusBadGateway

	accountID := int64(0)
	accountName := ""
	retryableOnSameAccount := false
	if account != nil {
		accountID = account.ID
		accountName = account.Name
		retryableOnSameAccount = account.IsPoolMode() && account.IsPoolModeRetryableStatus(statusCode)
	}

	logger.LegacyPrintf(
		"service.gateway",
		"Account %d(%s): upstream returned non-JSON 2xx response, attempting failover: status=%d request_id=%s error=%v",
		accountID,
		accountName,
		resp.StatusCode,
		resp.Header.Get("x-request-id"),
		parseErr,
	)

	if rateLimitService != nil && account != nil {
		if len(requestedModel) > 0 {
			rateLimitService.HandleUpstreamError(ctx, account, statusCode, resp.Header, body, requestedModel[0])
		} else {
			rateLimitService.HandleUpstreamError(ctx, account, statusCode, resp.Header, body)
		}
	}

	return &UpstreamFailoverError{
		StatusCode:             statusCode,
		ResponseBody:           body,
		ResponseHeaders:        resp.Header,
		RetryableOnSameAccount: retryableOnSameAccount,
	}
}

func (s *GatewayService) handleNonStreamingResponseAnthropicAPIKeyPassthrough(
	ctx context.Context,
	resp *http.Response,
	c *gin.Context,
	account *Account,
) (*ClaudeUsage, error) {
	if s.rateLimitService != nil {
		s.rateLimitService.UpdateSessionWindow(ctx, account, resp.Header)
	}

	body, err := ReadUpstreamResponseBody(resp.Body, s.cfg, c, anthropicTooLargeError)
	if err != nil {
		return nil, err
	}
	observer := upstreamResponseModelObserverFromContext(c)
	if observer == nil {
		observer = beginUpstreamResponseModelObservation(c)
	}
	observer.ObserveAnthropic(body)

	if resp.StatusCode >= http.StatusOK && resp.StatusCode < http.StatusMultipleChoices {
		var raw json.RawMessage
		if err := json.Unmarshal(body, &raw); err != nil {
			return nil, invalidNonStreamingJSONFailoverError(ctx, s.rateLimitService, resp, account, body, err)
		}
	}

	usage := parseClaudeUsageFromResponseBody(body)
	if IsForceCacheBilling(ctx) && usage.InputTokens > 0 {
		body, err = classifyAnthropicResponseInputAsCacheRead(body, usage)
		if err != nil {
			return nil, err
		}
	}

	writeAnthropicPassthroughResponseHeaders(c.Writer.Header(), resp.Header, s.responseHeaderFilter)
	contentType := strings.TrimSpace(resp.Header.Get("Content-Type"))
	if contentType == "" {
		contentType = "application/json"
	}
	body = reverseToolNamesIfPresent(c, body)
	if upstreamFinancialFailureEnvelope(body) {
		defer GuardUpstreamFinancialError(c, 0, body)()
	}
	c.Data(resp.StatusCode, responseheaders.JSONContentType(contentType), sanitizeClientUpstreamErrorBody(resp.StatusCode, body))
	return usage, nil
}

func classifyAnthropicResponseInputAsCacheRead(body []byte, usage *ClaudeUsage) ([]byte, error) {
	classified, err := sjson.SetBytes(body, "usage.input_tokens", 0)
	if err != nil {
		return nil, fmt.Errorf("classify forced cache billing input tokens: %w", err)
	}
	classified, err = sjson.SetBytes(classified, "usage.cache_read_input_tokens", usage.CacheReadInputTokens+usage.InputTokens)
	if err != nil {
		return nil, fmt.Errorf("classify forced cache billing cache read tokens: %w", err)
	}
	return classified, nil
}

func writeAnthropicPassthroughResponseHeaders(dst http.Header, src http.Header, filter *responseheaders.CompiledHeaderFilter) {
	if dst == nil || src == nil {
		return
	}
	responseheaders.WriteFilteredHeaders(dst, src, filter)
}

// WriteAnthropicPassthroughErrorHeaders keeps correlation and rate-limit
// metadata. The error writer owns representation, caching and Retry-After.
func (s *GatewayService) WriteAnthropicPassthroughErrorHeaders(dst http.Header, src http.Header) {
	var filter *responseheaders.CompiledHeaderFilter
	if s != nil {
		filter = s.responseHeaderFilter
	}
	filtered := responseheaders.FilterHeaders(src, filter)
	for name := range filtered {
		lower := strings.ToLower(name)
		if lower != "request-id" && lower != "x-request-id" && !strings.HasPrefix(lower, "anthropic-ratelimit-") && !strings.HasPrefix(lower, "x-ratelimit-") {
			filtered.Del(name)
		}
	}
	responseheaders.WritePreparedHeaders(dst, filtered)
}
