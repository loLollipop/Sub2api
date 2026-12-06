package apicompat

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
)

// ResponsesToAnthropicOptions requires a resolved provider; model aliases alone
// must never enable unsigned thinking replay for ordinary Anthropic targets.
type ResponsesToAnthropicOptions struct {
	PreserveReasoningText bool
	// TargetModel is the resolved upstream model; opaque IDs use the request model.
	TargetModel string
}

// ErrThinkingBudgetExceedsOutputLimit identifies a client-specified cap that
// cannot contain the enabled thinking budget. Its message contains no raw input.
var ErrThinkingBudgetExceedsOutputLimit = errors.New("max_output_tokens must exceed the thinking budget")

// ResponsesToAnthropicRequest converts a Responses request to Anthropic Messages.
func ResponsesToAnthropicRequest(req *ResponsesRequest) (*AnthropicRequest, error) {
	return ResponsesToAnthropicRequestWithOptions(req, nil)
}

func ResponsesToAnthropicRequestWithOptions(req *ResponsesRequest, opts *ResponsesToAnthropicOptions) (*AnthropicRequest, error) {
	preserveReasoningText := opts != nil && opts.PreserveReasoningText
	model := req.Model
	if opts != nil && strings.TrimSpace(opts.TargetModel) != "" {
		model = opts.TargetModel
	}
	isOpus55 := claude.IsOpus55(model)
	isSonnet55 := claude.IsSonnet55(model)
	isHaiku55 := claude.IsHaiku55(model)
	isClaude52 := claude.IsFable52(model) || claude.IsMythos52(model)
	isAdaptiveModel := isOpus55 || isSonnet55 || isHaiku55 || isClaude52
	system, messages, err := convertResponsesInputToAnthropicWithReasoning(req.Instructions, req.Input, isAdaptiveModel, preserveReasoningText)
	if err != nil {
		return nil, err
	}

	out := &AnthropicRequest{
		CacheControl: req.CacheControl,
		Model:        req.Model,
		Messages:     messages,
		Temperature:  req.Temperature,
		TopP:         req.TopP,
		Stream:       req.Stream,
	}

	if len(system) > 0 {
		out.System = system
	}

	// max_output_tokens → max_tokens
	defaultMaxTokensApplied := false
	if req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
		out.MaxTokens = *req.MaxOutputTokens
	}
	if out.MaxTokens == 0 {
		// Resolve the mapped model before choosing a family-specific default.
		targetModel := ""
		if opts != nil {
			targetModel = opts.TargetModel
		}
		out.MaxTokens = resolveDefaultAnthropicMaxTokens(targetModel, req.Model)
		defaultMaxTokensApplied = out.MaxTokens != defaultAnthropicMaxTokensFallback
	}

	// Convert tools
	if len(req.Tools) > 0 {
		out.Tools = convertResponsesToAnthropicTools(req.Tools)
	}

	// Convert tool_choice (reverse of convertAnthropicToolChoiceToResponses)
	if len(req.ToolChoice) > 0 {
		tc, err := convertResponsesToAnthropicToolChoice(req.ToolChoice)
		if err != nil {
			return nil, fmt.Errorf("convert tool_choice: %w", err)
		}
		out.ToolChoice = tc
	}

	// The 5.5 models reject manual thinking. Opus/Sonnet 5.5 additionally reject
	// forced tool use; Haiku 5.5 accepts it (starts with the tool call, no thinking
	// block). Sonnet 5.5 supports between_tools to disable up-front thinking;
	// Haiku 5.5 uses disabled (at high effort or below) instead.
	// Resolve the upstream model before conversion: client aliases need not
	// identify a Claude model.
	if isAdaptiveModel {
		var choice struct {
			Type string `json:"type"`
		}
		if len(out.ToolChoice) > 0 {
			if err := json.Unmarshal(out.ToolChoice, &choice); err != nil {
				return nil, fmt.Errorf("invalid tool_choice: %w", err)
			}
		}
		if (choice.Type == "any" || choice.Type == "tool") && !isHaiku55 {
			return nil, fmt.Errorf("%s does not support forced tool_choice; use auto or none", req.Model)
		}
		effort := "medium"
		if isSonnet55 || isClaude52 {
			effort = "high"
		}
		if isSonnet55 {
			if req.Temperature != nil && *req.Temperature != 1 {
				return nil, fmt.Errorf("claude-sonnet-5-5 does not support non-default temperature")
			}
			if req.TopP != nil && (*req.TopP < 0.99 || *req.TopP > 1) {
				return nil, fmt.Errorf("claude-sonnet-5-5 does not support non-default top_p")
			}
		}
		if isHaiku55 || isClaude52 {
			if req.Temperature != nil && *req.Temperature != 1 {
				return nil, fmt.Errorf("%s does not support non-default temperature", req.Model)
			}
			if req.TopP != nil && *req.TopP != 0.99 {
				return nil, fmt.Errorf("%s does not support non-default top_p", req.Model)
			}
			if req.Temperature != nil && req.TopP != nil {
				return nil, fmt.Errorf("%s does not allow temperature and top_p together; omit both", req.Model)
			}
		}
		if req.Reasoning != nil && req.Reasoning.Effort != "" {
			effort = req.Reasoning.Effort
		}
		if isSonnet55 && effort == "none" {
			// OpenAI's no-reasoning request maps to Sonnet 5.5's lowest
			// thinking mode. between_tools still preserves signed progress
			// blocks produced during tool use.
			out.Thinking = &AnthropicThinking{Type: "between_tools"}
			if out.OutputConfig == nil {
				out.OutputConfig = &AnthropicOutputConfig{}
			}
			out.OutputConfig.Effort = "low"
			return out, nil
		}
		if isHaiku55 && effort == "none" {
			// Haiku 5.5's lowest thinking mode is disabled (valid at high
			// effort or below); low keeps token spend minimal like Sonnet above.
			out.Thinking = &AnthropicThinking{Type: "disabled"}
			if out.OutputConfig == nil {
				out.OutputConfig = &AnthropicOutputConfig{}
			}
			out.OutputConfig.Effort = "low"
			return out, nil
		}
		switch effort {
		case "low", "medium", "high", "xhigh", "max":
		default:
			return nil, fmt.Errorf("%s does not support reasoning effort %q; use low, medium, high, xhigh or max", req.Model, effort)
		}
		out.Thinking = &AnthropicThinking{Type: "adaptive"}
		out.OutputConfig = &AnthropicOutputConfig{Effort: effort}
		return out, nil
	}

	// reasoning.effort → output_config.effort + thinking
	if req.Reasoning != nil && req.Reasoning.Effort != "" {
		if preserveReasoningText && req.Reasoning.Effort == "none" {
			out.Thinking = &AnthropicThinking{Type: "disabled"}
			return out, nil
		}
		effort := mapResponsesEffortToAnthropic(req.Reasoning.Effort)
		out.OutputConfig = &AnthropicOutputConfig{Effort: effort}
		// Enable thinking for non-low efforts
		if effort != "low" {
			budget := defaultThinkingBudget(effort)
			// Reserve visible output within model-specific synthesized limits. Existing
			// Claude/DeepSeek budget and explicit-cap validation remain unchanged.
			if defaultMaxTokensApplied && !preserveReasoningText && budget >= out.MaxTokens {
				budget = out.MaxTokens - defaultThinkingOutputHeadroom
			}
			out.Thinking = &AnthropicThinking{
				Type:         "enabled",
				BudgetTokens: budget,
			}
		}
	}
	// DeepSeek's native replay uses a different thinking contract; retain its
	// existing cap and reasoning behavior instead of applying Anthropic budgets.
	if !preserveReasoningText {
		if out.Thinking != nil && out.Thinking.Type == "enabled" && out.MaxTokens <= out.Thinking.BudgetTokens &&
			req.MaxOutputTokens != nil && *req.MaxOutputTokens > 0 {
			return nil, fmt.Errorf("%w (%d tokens); increase the limit or lower reasoning.effort", ErrThinkingBudgetExceedsOutputLimit, out.Thinking.BudgetTokens)
		}
		ensureMaxTokensAboveThinkingBudget(out)
	}

	return out, nil
}

// thinkingBudgetMaxTokensPadding is the room left above budget_tokens when
// max_tokens has to be raised; same value as antigravity.MaxTokensBudgetPadding.
const thinkingBudgetMaxTokensPadding = 1000

// ensureMaxTokensAboveThinkingBudget keeps an enabled thinking budget valid.
// Anthropic requires max_tokens > thinking.budget_tokens, but the effort-derived
// budget (high 10240, max 32768) is larger than the 8192 default used when the
// Responses request carries no max_output_tokens, and Codex never sends one,
// so every effort above medium was rejected with a 400. Raise only the default;
// the caller rejects an incompatible explicit cap instead of increasing spend.
func ensureMaxTokensAboveThinkingBudget(out *AnthropicRequest) {
	if out == nil || out.Thinking == nil || out.Thinking.Type != "enabled" {
		return
	}
	if budget := out.Thinking.BudgetTokens; budget > 0 && out.MaxTokens <= budget {
		out.MaxTokens = budget + thinkingBudgetMaxTokensPadding
	}
}

const (
	defaultAnthropicMaxTokensFallback = 8192
	defaultAnthropicMaxTokens32K      = 32768
	defaultAnthropicMaxTokens64K      = 65536
	defaultAnthropicMaxTokens128K     = 131072
	defaultThinkingOutputHeadroom     = 4096
)

// DefaultAnthropicMaxTokens returns the fallback Anthropic Messages max_tokens
// when a Responses/Chat Completions request omits an explicit output token limit.
func DefaultAnthropicMaxTokens(model string) int {
	return defaultAnthropicMaxTokens(model)
}

func defaultAnthropicMaxTokens(model string) int {
	return resolveDefaultAnthropicMaxTokens(model, "")
}

func resolveDefaultAnthropicMaxTokens(targetModel, reqModel string) int {
	normalizedTarget := normalizeAnthropicDefaultMaxTokensModel(targetModel)
	if normalizedTarget != "" {
		if v, ok := modelSpecificAnthropicMaxTokensNormalized(normalizedTarget); ok {
			return v
		}
		if !isOpaqueAnthropicTargetModel(normalizedTarget) {
			return defaultAnthropicMaxTokensFallback
		}
	}
	if v, ok := modelSpecificAnthropicMaxTokensNormalized(normalizeAnthropicDefaultMaxTokensModel(reqModel)); ok {
		return v
	}
	return defaultAnthropicMaxTokensFallback
}

// isOpaqueAnthropicTargetModel reports whether a normalized upstream target
// identifier is an opaque endpoint/deployment ID rather than a named model
// (for example Volcano Ark "ep-..." / "bot-..." endpoints, pure numeric IDs,
// or standard hyphenated UUIDs).
func isOpaqueAnthropicTargetModel(normalized string) bool {
	if normalized == "" {
		return true
	}
	if strings.HasPrefix(normalized, "ep-") || strings.HasPrefix(normalized, "bot-") {
		return true
	}
	allDigits := true
	for i := 0; i < len(normalized); i++ {
		if normalized[i] < '0' || normalized[i] > '9' {
			allDigits = false
			break
		}
	}
	if allDigits {
		return true
	}
	return isLowerHexUUID(normalized)
}

func isLowerHexUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func parseMiniMaxMajorVersion(suffix string) (int, bool) {
	if suffix == "" || suffix[0] < '0' || suffix[0] > '9' {
		return 0, false
	}
	i := 0
	major := 0
	for i < len(suffix) && suffix[i] >= '0' && suffix[i] <= '9' {
		if major > 1000 {
			return 0, false
		}
		major = major*10 + int(suffix[i]-'0')
		i++
	}
	if i < len(suffix) && suffix[i] != '.' && suffix[i] != '-' && suffix[i] != '_' {
		return 0, false
	}
	return major, major > 0
}

func normalizeAnthropicDefaultMaxTokensModel(model string) string {
	m := strings.ToLower(strings.TrimSpace(model))
	// Strip leading bracketed routing/display prefixes such as "[量]kimi-k3.1-pro".
	for strings.HasPrefix(m, "[") {
		end := strings.IndexByte(m, ']')
		if end <= 0 {
			break
		}
		m = strings.TrimSpace(m[end+1:])
	}
	// Strip optional vendor namespace prefix such as "MiniMaxAI/" or "moonshotai/".
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 {
		m = strings.TrimSpace(m[idx+1:])
	}
	return m
}

func hasModelVersionToken(m, prefix string) bool {
	if !strings.HasPrefix(m, prefix) {
		return false
	}
	if len(m) == len(prefix) {
		return true
	}
	next := m[len(prefix)]
	return next == '-' || next == '_' || next == '.'
}

func modelSpecificAnthropicMaxTokensNormalized(m string) (int, bool) {
	if m == "" {
		return 0, false
	}
	switch {
	// MiniMax video models are not Anthropic text chat models.
	case strings.HasPrefix(m, "minimax-h3"), strings.HasPrefix(m, "minimax-hailuo"):
		return 0, false
	// MiniMax M-series text models:
	// - M2 series (197K–204.8K context; M2.5 cap 131000): 64K stays safely within context and cap.
	// - M3 / M3.1-Flash / M4+ (1M context, >=128K–262K output): unlock 128K default.
	// - Legacy M1 (40K/80K) and non-versioned prefixes (e.g. minimax-music-*): retain 8192 fallback.
	case strings.HasPrefix(m, "minimax-m"):
		major, ok := parseMiniMaxMajorVersion(m[len("minimax-m"):])
		if !ok {
			return 0, false
		}
		if major == 2 {
			return defaultAnthropicMaxTokens64K, true
		}
		if major >= 3 {
			return defaultAnthropicMaxTokens128K, true
		}
		return 0, false
	// Kimi 256K-context K3 variant must stay within 32K default before general K3 matching.
	case m == "k3-256k", hasModelVersionToken(m, "k3-256k"),
		m == "kimi-k3-256k", hasModelVersionToken(m, "kimi-k3-256k"):
		return defaultAnthropicMaxTokens32K, true
	// Short K3 aliases (e.g. "k3", "k3.1", "k3.1-pro-highspeed"): unlock 128K default.
	case m == "k3", m == "k3.1", strings.HasPrefix(m, "k3.1-"):
		return defaultAnthropicMaxTokens128K, true
	// Kimi K-series explicit version parsing:
	// - kimi-k<major> with major >= 3 (K3 / K3.1 / K4 / K5+): unlock 128K default.
	// - kimi-k2.8 / kimi-k2.9 (1M-context flagships): unlock 128K default.
	// - Other kimi-k2* (256K-context series): 32K default.
	// - Legacy kimi-k1* or non-numeric kimi-k*: retain 8192 fallback.
	case strings.HasPrefix(m, "kimi-k"):
		major, ok := parseMiniMaxMajorVersion(m[len("kimi-k"):])
		if !ok {
			return 0, false
		}
		if major >= 3 {
			return defaultAnthropicMaxTokens128K, true
		}
		if major == 2 {
			if hasModelVersionToken(m, "kimi-k2.8") || hasModelVersionToken(m, "kimi-k2.9") {
				return defaultAnthropicMaxTokens128K, true
			}
			return defaultAnthropicMaxTokens32K, true
		}
		return 0, false
	// Kimi coding/thinking/latest aliases (256K context): 32K default.
	case strings.HasPrefix(m, "kimi-for-coding"),
		strings.HasPrefix(m, "kimi-thinking"),
		m == "kimi-latest":
		return defaultAnthropicMaxTokens32K, true
	// Legacy moonshot-v1-* and unknown/older kimi-* models (e.g. kimi-vl-*, kimi-audio-*)
	// intentionally fall back to 8192.
	default:
		return 0, false
	}
}

// defaultThinkingBudget returns a sensible thinking budget based on effort level.
func defaultThinkingBudget(effort string) int {
	switch effort {
	case "low":
		return 1024
	case "medium":
		return 4096
	case "high":
		return 10240
	case "max":
		return 32768
	default:
		return 10240
	}
}

// mapResponsesEffortToAnthropic converts OpenAI Responses reasoning effort to
// Anthropic effort levels. Reverse of mapAnthropicEffortToResponses.
//
//	low    → low
//	medium → medium
//	high   → high
//	xhigh  → max
func mapResponsesEffortToAnthropic(effort string) string {
	if effort == "xhigh" {
		return "max"
	}
	return effort // low→low, medium→medium, high→high, unknown→passthrough
}

// convertResponsesInputToAnthropic extracts system prompt and messages from
// a Responses API instructions + input array. Returns the system as raw JSON
// (for Anthropic's polymorphic system field) and a list of Anthropic messages.
func convertResponsesInputToAnthropic(instructions string, inputRaw json.RawMessage, signedThinking ...bool) (json.RawMessage, []AnthropicMessage, error) {
	preserveThinking := len(signedThinking) > 0 && signedThinking[0]
	return convertResponsesInputToAnthropicWithReasoning(instructions, inputRaw, preserveThinking, false)
}

func convertResponsesInputToAnthropicWithReasoning(instructions string, inputRaw json.RawMessage, preserveThinking, preserveReasoningText bool) (json.RawMessage, []AnthropicMessage, error) {
	var systemParts []AnthropicContentBlock
	preserveSystemBlocks := false
	if strings.TrimSpace(instructions) != "" {
		systemParts = append(systemParts, AnthropicContentBlock{Type: "text", Text: instructions})
	}

	// Try as plain string input.
	var inputStr string
	if err := json.Unmarshal(inputRaw, &inputStr); err == nil {
		content, _ := json.Marshal(inputStr)
		system := marshalAnthropicSystem(systemParts, preserveSystemBlocks)
		return system, []AnthropicMessage{{Role: "user", Content: content}}, nil
	}

	var items []ResponsesInputItem
	if err := json.Unmarshal(inputRaw, &items); err != nil {
		return nil, nil, fmt.Errorf("parse responses input: %w", err)
	}

	var messages []AnthropicMessage

	for _, item := range items {
		switch {
		case item.Role == "system" || item.Role == "developer":
			blocks := responsesSystemBlocks(item)
			if len(blocks) > 1 || item.CacheControl != nil {
				preserveSystemBlocks = true
			}
			for _, block := range blocks {
				if block.CacheControl != nil {
					preserveSystemBlocks = true
				}
			}

			systemParts = append(systemParts, blocks...)

		case item.Type == "function_call":
			// function_call → assistant message with tool_use block
			input := json.RawMessage("{}")
			if item.Arguments != "" {
				input = json.RawMessage(item.Arguments)
			}
			block := AnthropicContentBlock{
				CacheControl: item.CacheControl,
				Type:         "tool_use",
				ID:           fromResponsesCallIDToAnthropic(item.CallID),
				Name:         item.Name,
				Input:        input,
			}
			blockJSON, _ := json.Marshal([]AnthropicContentBlock{block})
			messages = append(messages, AnthropicMessage{
				Role:    "assistant",
				Content: blockJSON,
			})

		case item.Type == "web_search_call":
			// web_search_call 历史项 → assistant message 里的 server_tool_use 块。
			// Anthropic 转发过的搜索历史（本轮由 AnthropicToResponsesResponse 映射回
			// web_search_call）必须以 server_tool_use 形态回放，否则在请求转换的
			// default 分支被静默丢弃，搜索上下文跨轮丢失。与响应方向的合成
			// （responses_to_anthropic.go resToAnthHandleWebSearchDone）同一形状。
			inputJSON, _ := json.Marshal(webSearchCallAction(item.actionRaw))
			block := AnthropicContentBlock{
				CacheControl: item.CacheControl,
				Type:         "server_tool_use",
				ID:           "srvtoolu_" + item.ID,
				Name:         "web_search",
				Input:        inputJSON,
			}
			blockJSON, _ := json.Marshal([]AnthropicContentBlock{block})
			messages = append(messages, AnthropicMessage{
				Role:    "assistant",
				Content: blockJSON,
			})

		case item.Type == "function_call_output":
			// function_call_output → user message with tool_result block
			contentJSON, err := responsesFunctionOutputToAnthropicContent(item)
			if err != nil {
				return nil, nil, err
			}
			block := AnthropicContentBlock{
				CacheControl: item.CacheControl,
				Type:         "tool_result",
				ToolUseID:    fromResponsesCallIDToAnthropic(item.CallID),
				Content:      contentJSON,
			}
			normalizeAnthropicToolResultCacheControl(&block)
			blockJSON, _ := json.Marshal([]AnthropicContentBlock{block})
			messages = append(messages, AnthropicMessage{
				Role:    "user",
				Content: blockJSON,
			})

		case item.Type == "reasoning":
			if preserveReasoningText {
				if thinking := responsesInputReasoningContentText(item.Content); thinking != "" {
					content, _ := json.Marshal([]AnthropicContentBlock{{Type: "thinking", Thinking: thinking}})
					messages = append(messages, AnthropicMessage{Role: "assistant", Content: content})
				}
				continue
			}
			// Only decode marked Anthropic bridge envelopes, not arbitrary
			// OpenAI ciphertext. The upstream remains responsible for signature validation.
			if preserveThinking && strings.HasPrefix(item.EncryptedContent, anthropicThinkingEnvelopePrefix) {
				raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(item.EncryptedContent, anthropicThinkingEnvelopePrefix))
				if err != nil {
					return nil, nil, fmt.Errorf("invalid Anthropic thinking envelope: %w", err)
				}
				var block AnthropicContentBlock
				if err := json.Unmarshal(raw, &block); err != nil {
					return nil, nil, fmt.Errorf("invalid Anthropic thinking block: %w", err)
				}
				if (block.Type != "thinking" || block.Signature == "") && (block.Type != "redacted_thinking" || block.Data == "") {
					return nil, nil, fmt.Errorf("invalid Anthropic signed thinking block")
				}
				content, err := json.Marshal([]AnthropicContentBlock{block})
				if err != nil {
					return nil, nil, err
				}
				messages = append(messages, AnthropicMessage{Role: "assistant", Content: content})
			}

		case item.Role == "user":
			content, err := convertResponsesUserToAnthropicContent(item.Content)
			if err != nil {
				return nil, nil, err
			}
			// 内容里只有网关不认识的分片时，sanitize 会得到空串。Anthropic 拒收
			// 空内容消息（"all messages must have non-empty content"），整条丢掉
			// 比发一条必然 400 的消息更可用。
			if anthropicContentIsEmpty(content) {
				continue
			}
			messages = append(messages, AnthropicMessage{
				Role:    "user",
				Content: applyAnthropicMessageCacheControl(content, item.CacheControl),
			})

		case item.Role == "assistant":
			content, err := convertResponsesAssistantToAnthropicContent(item.Content)
			if err != nil {
				return nil, nil, err
			}
			// 同上：分片全不认识时会退化成单个空 text 块，而 Anthropic 拒收
			// 空文本块（"text content blocks must contain non-whitespace text"）。
			if anthropicContentIsEmpty(content) || anthropicContentIsOnlyBlankText(content) {
				continue
			}
			messages = append(messages, AnthropicMessage{
				Role:    "assistant",
				Content: applyAnthropicMessageCacheControl(content, item.CacheControl),
			})

		default:
			// 未知 role/type —— 尽量当作 user 消息保留其中的文本/图片。
			// 必须走与真实 user 消息同一套白名单转换：直接透传 item.Content 会把
			// Responses 专有的分片类型（reasoning_text、web_search_call 的载荷等）
			// 原样发给 Anthropic，上游只会回 400 把整轮打挂。
			if item.Content == nil {
				continue
			}
			content, err := convertResponsesUserToAnthropicContent(item.Content)
			if err != nil {
				return nil, nil, err
			}
			if anthropicContentIsEmpty(content) {
				continue
			}
			messages = append(messages, AnthropicMessage{
				Role:    "user",
				Content: applyAnthropicMessageCacheControl(content, item.CacheControl),
			})
		}
	}

	// Repair tool_use/tool_result pairing, then merge consecutive same-role
	// messages (Anthropic requires alternating roles). The first merge groups
	// parallel calls (and their results) so the pairing pass sees them together;
	// the pairing pass may re-split a user turn (e.g. when an injected message
	// sat between a call and its output), so a second merge restores alternation.
	messages = mergeConsecutiveMessages(messages)
	messages = normalizeAnthropicToolPairing(messages)
	messages = mergeConsecutiveMessages(messages)

	system := marshalAnthropicSystem(systemParts, preserveSystemBlocks)

	return system, messages, nil
}

func responsesFunctionOutputToAnthropicContent(item ResponsesInputItem) (json.RawMessage, error) {
	if len(item.outputRaw) == 0 {
		output := item.Output
		if output == "" {
			output = "(empty)"
		}
		content, _ := json.Marshal(output)
		return content, nil
	}

	var parts []ResponsesContentPart
	if err := json.Unmarshal(item.outputRaw, &parts); err == nil {
		blocks := make([]AnthropicContentBlock, 0, len(parts))
		for _, part := range parts {
			switch part.Type {
			case "input_text", "output_text", "text":
				if part.Text != "" {
					blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: part.Text, CacheControl: part.CacheControl})
				}
			case "input_image":
				if source := dataURIToAnthropicImageSource(part.ImageURL); source != nil {
					blocks = append(blocks, AnthropicContentBlock{Type: "image", Source: source, CacheControl: part.CacheControl})
				}
			case "input_file":
				block, err := responsesToolResultDocument(part)
				if err != nil {
					return nil, err
				}
				blocks = append(blocks, block)
			}
		}
		if len(blocks) > 0 {
			content, _ := json.Marshal(blocks)
			return content, nil
		}
		if len(parts) == 0 {
			content, _ := json.Marshal("(empty)")
			return content, nil
		}
	}

	content, _ := json.Marshal(item.Output)
	return content, nil
}

// Provider file IDs are not transferable. Convert supported inline files
// without fetching external data, and reject other files before forwarding
// rather than silently replacing a tool's evidence with an empty result.
func responsesToolResultDocument(part ResponsesContentPart) (AnthropicContentBlock, error) {
	source := dataURIToAnthropicImageSource(part.FileData)
	if source == nil || source.Data == "" {
		return AnthropicContentBlock{}, fmt.Errorf("tool result files require inline base64 PDF or UTF-8 text data; provider file IDs cannot be shared")
	}
	data, err := base64.StdEncoding.DecodeString(source.Data)
	if err != nil || len(data) == 0 {
		return AnthropicContentBlock{}, fmt.Errorf("tool result file contains invalid base64 data")
	}
	switch source.MediaType {
	case "application/pdf":
	case "text/plain":
		if !utf8.Valid(data) {
			return AnthropicContentBlock{}, fmt.Errorf("tool result text file must contain valid UTF-8")
		}
		source.Type = "text"
		source.Data = string(data)
	default:
		return AnthropicContentBlock{}, fmt.Errorf("tool result file must be a PDF or UTF-8 text document")
	}
	return AnthropicContentBlock{Type: "document", Title: part.Filename, Source: source, CacheControl: part.CacheControl}, nil
}

// normalizeAnthropicToolPairing rebuilds the message sequence so it satisfies
// Anthropic's tool_use/tool_result invariants, which the naive item-by-item
// conversion violates whenever the Responses history interleaves anything
// between a function_call and its function_call_output:
//
//   - every tool_result block must have a matching tool_use in the immediately
//     preceding assistant message ("tool_result ... must have a corresponding
//     tool_use block in the previous message");
//   - every tool_use block must be answered by a tool_result in the immediately
//     following user message (Anthropic rejects unanswered tool_use ids);
//   - user/assistant turns must alternate.
//
// codex (Responses, store:false) re-sends the whole history each turn and
// frequently injects items between a call and its output — a developer/approval
// notice, or a sibling parallel call whose output never arrived. The unrepaired
// converter emits each function_call as its own assistant message and each
// output as its own user message, so any such interleaving breaks
// tool_use↔tool_result adjacency and yields an upstream 400.
//
// The repair indexes every tool_result by its tool_use id, then for each
// assistant message carrying tool_use blocks keeps only the answered ones
// (dropping unanswered/dangling calls — and the assistant message entirely if it
// has no other content) and emits the matching tool_result blocks, in call
// order, as the very next user message. Standalone tool_result blocks are
// dropped from their original position (re-emitted adjacent to their call);
// orphan tool_results with no announcing tool_use are dropped. Non-tool content
// passes through in place. This mirrors normalizeChatMessages on the
// Responses→Chat path.
func normalizeAnthropicToolPairing(messages []AnthropicMessage) []AnthropicMessage {
	// Index every tool_result block by its tool_use id (last wins on dup).
	results := make(map[string]AnthropicContentBlock)
	for _, m := range messages {
		if m.Role != "user" {
			continue
		}
		for _, b := range parseContentBlocks(m.Content) {
			if b.Type == "tool_result" && b.ToolUseID != "" {
				results[b.ToolUseID] = b
			}
		}
	}

	out := make([]AnthropicMessage, 0, len(messages))
	for _, m := range messages {
		blocks := parseContentBlocks(m.Content)
		switch m.Role {
		case "assistant":
			var toolUses, others []AnthropicContentBlock
			for _, b := range blocks {
				if b.Type == "tool_use" {
					toolUses = append(toolUses, b)
				} else {
					others = append(others, b)
				}
			}
			if len(toolUses) == 0 {
				out = append(out, m)
				continue
			}
			kept := make([]AnthropicContentBlock, 0, len(toolUses))
			for _, tu := range toolUses {
				if _, ok := results[tu.ID]; ok {
					kept = append(kept, tu)
				}
			}
			if len(kept) == 0 {
				// No answered calls: keep any non-tool content, else drop.
				if len(others) > 0 {
					out = append(out, anthropicMessageFromBlocks("assistant", others))
				}
				continue
			}
			asstBlocks := make([]AnthropicContentBlock, 0, len(others)+len(kept))
			asstBlocks = append(asstBlocks, others...)
			asstBlocks = append(asstBlocks, kept...)
			out = append(out, anthropicMessageFromBlocks("assistant", asstBlocks))

			resBlocks := make([]AnthropicContentBlock, 0, len(kept))
			for _, tu := range kept {
				resBlocks = append(resBlocks, results[tu.ID])
			}
			out = append(out, anthropicMessageFromBlocks("user", resBlocks))

		case "user":
			var nonResult []AnthropicContentBlock
			hasResult := false
			for _, b := range blocks {
				if b.Type == "tool_result" {
					hasResult = true
					continue
				}
				nonResult = append(nonResult, b)
			}
			if !hasResult {
				out = append(out, m)
				continue
			}
			// The tool_result blocks are re-emitted next to their call; keep any
			// other content of this user turn in place, drop it if there is none.
			if len(nonResult) > 0 {
				out = append(out, anthropicMessageFromBlocks("user", nonResult))
			}

		default:
			out = append(out, m)
		}
	}
	return out
}

// anthropicMessageFromBlocks builds an AnthropicMessage whose content is the
// marshaled block array.
func anthropicMessageFromBlocks(role string, blocks []AnthropicContentBlock) AnthropicMessage {
	content, _ := json.Marshal(blocks)
	return AnthropicMessage{Role: role, Content: content}
}

// convertResponsesUserToAnthropicContent converts a Responses user message
// content field into Anthropic content blocks JSON.
// anthropicContentIsEmpty 判断转换结果是否为"空内容"。
// convertResponsesUserToAnthropicContent 在没有任何可识别分片时返回 JSON 空串，
// 而 Anthropic 拒收空内容消息。
func anthropicContentIsEmpty(content json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(content))
	switch trimmed {
	case "", "null", `""`, "[]":
		return true
	}
	return false
}

// anthropicContentIsOnlyBlankText 判断内容是否只由空白 text 块组成。
func anthropicContentIsOnlyBlankText(content json.RawMessage) bool {
	blocks := parseContentBlocks(content)
	if len(blocks) == 0 {
		return false
	}
	for _, b := range blocks {
		if b.Type != "text" || strings.TrimSpace(b.Text) != "" {
			return false
		}
	}
	return true
}

func convertResponsesUserToAnthropicContent(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.Marshal("") // empty string content
	}

	// Try plain string.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return json.Marshal(s)
	}

	// Array of content parts → Anthropic content blocks.
	var parts []ResponsesContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		// Pass through as-is if we can't parse
		return raw, nil
	}

	var blocks []AnthropicContentBlock
	for _, p := range parts {
		switch p.Type {
		case "input_text", "text":
			if p.Text != "" {
				blocks = append(blocks, AnthropicContentBlock{
					CacheControl: p.CacheControl,
					Type:         "text",
					Text:         p.Text,
				})
			}
		case "input_image":
			src := dataURIToAnthropicImageSource(p.ImageURL)
			if src != nil {
				blocks = append(blocks, AnthropicContentBlock{
					CacheControl: p.CacheControl,
					Type:         "image",
					Source:       src,
				})
			}
		}
	}

	if len(blocks) == 0 {
		return json.Marshal("")
	}
	return json.Marshal(blocks)
}

// convertResponsesAssistantToAnthropicContent converts a Responses assistant
// message content field into Anthropic content blocks JSON.
func convertResponsesAssistantToAnthropicContent(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return json.Marshal([]AnthropicContentBlock{{Type: "text", Text: ""}})
	}

	// Try plain string.
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return json.Marshal([]AnthropicContentBlock{{Type: "text", Text: s}})
	}

	// Array of content parts → Anthropic content blocks.
	var parts []ResponsesContentPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		return raw, nil
	}

	var blocks []AnthropicContentBlock
	for _, p := range parts {
		switch p.Type {
		case "output_text", "text":
			if p.Text != "" {
				blocks = append(blocks, AnthropicContentBlock{
					CacheControl: p.CacheControl,
					Type:         "text",
					Text:         p.Text,
				})
			}
		}
	}

	if len(blocks) == 0 {
		blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: ""})
	}
	return json.Marshal(blocks)
}

// fromResponsesCallIDToAnthropic converts an OpenAI function call ID back to
// Anthropic format. Reverses toResponsesCallID.
func fromResponsesCallIDToAnthropic(id string) string {
	// If it has our "fc_" prefix wrapping a known Anthropic prefix, strip it
	if after, ok := strings.CutPrefix(id, "fc_"); ok {
		if strings.HasPrefix(after, "toolu_") || strings.HasPrefix(after, "call_") {
			return after
		}
	}
	// Generate a synthetic Anthropic tool ID
	if !strings.HasPrefix(id, "toolu_") && !strings.HasPrefix(id, "call_") {
		return "toolu_" + id
	}
	return id
}

// dataURIToAnthropicImageSource parses a data URI into an AnthropicImageSource.
func dataURIToAnthropicImageSource(dataURI string) *AnthropicImageSource {
	if !strings.HasPrefix(dataURI, "data:") {
		return nil
	}
	// Format: data:<media_type>;base64,<data>
	rest := strings.TrimPrefix(dataURI, "data:")
	semicolonIdx := strings.Index(rest, ";")
	if semicolonIdx < 0 {
		return nil
	}
	mediaType := rest[:semicolonIdx]
	rest = rest[semicolonIdx+1:]
	if !strings.HasPrefix(rest, "base64,") {
		return nil
	}
	data := strings.TrimPrefix(rest, "base64,")
	return &AnthropicImageSource{
		Type:      "base64",
		MediaType: mediaType,
		Data:      data,
	}
}

// mergeConsecutiveMessages merges consecutive messages with the same role
// because Anthropic requires alternating user/assistant turns.
func mergeConsecutiveMessages(messages []AnthropicMessage) []AnthropicMessage {
	if len(messages) <= 1 {
		return messages
	}

	var merged []AnthropicMessage
	for _, msg := range messages {
		if len(merged) == 0 || merged[len(merged)-1].Role != msg.Role {
			merged = append(merged, msg)
			continue
		}

		// Same role — merge content arrays
		last := &merged[len(merged)-1]
		lastBlocks := parseContentBlocks(last.Content)
		newBlocks := parseContentBlocks(msg.Content)
		combined := append(lastBlocks, newBlocks...)
		last.Content, _ = json.Marshal(combined)
	}
	return merged
}

// parseContentBlocks attempts to parse content as []AnthropicContentBlock.
// If it's a string, wraps it in a text block.
func parseContentBlocks(raw json.RawMessage) []AnthropicContentBlock {
	var blocks []AnthropicContentBlock
	if err := json.Unmarshal(raw, &blocks); err == nil {
		return blocks
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return []AnthropicContentBlock{{Type: "text", Text: s}}
	}
	return nil
}

// convertResponsesToAnthropicTools maps Responses API tools to Anthropic format.
// Reverse of convertAnthropicToolsToResponses.
func convertResponsesToAnthropicTools(tools []ResponsesTool) []AnthropicTool {
	var out []AnthropicTool
	for _, t := range tools {
		switch t.Type {
		case "web_search", "google_search", "web_search_20250305":
			out = append(out, AnthropicTool{
				CacheControl: t.CacheControl,
				Type:         "web_search_20250305",
				Name:         "web_search",
			})
		case "function":
			out = append(out, AnthropicTool{
				CacheControl: t.CacheControl,
				Name:         t.Name,
				Description:  t.Description,
				InputSchema:  normalizeAnthropicInputSchema(t.Parameters),
			})
		case "custom":
			out = append(out, AnthropicTool{
				CacheControl: t.CacheControl,
				Name:         t.Name,
				Description:  t.Description,
				InputSchema:  normalizeAnthropicInputSchema(t.Parameters),
			})
		default:
			// Pass through unknown tool types
			out = append(out, AnthropicTool{
				CacheControl: t.CacheControl,
				Type:         t.Type,
				Name:         t.Name,
				Description:  t.Description,
				InputSchema:  normalizeAnthropicInputSchema(t.Parameters),
			})
		}
	}
	return out
}

// normalizeAnthropicInputSchema ensures input_schema is a valid object schema.
func normalizeAnthropicInputSchema(schema json.RawMessage) json.RawMessage {
	const emptyObjectSchema = `{"type":"object","properties":{}}`

	trimmed := strings.TrimSpace(string(schema))
	if trimmed == "" || trimmed == "null" {
		return json.RawMessage(emptyObjectSchema)
	}

	var m map[string]json.RawMessage
	if err := json.Unmarshal(schema, &m); err != nil {
		return json.RawMessage(`{"type":"object","properties":{}}`)
	}

	flattenAnthropicRootUnions(m)

	typeRaw, ok := m["type"]
	if !ok || strings.TrimSpace(string(typeRaw)) == "" || string(typeRaw) == "null" {
		m["type"] = json.RawMessage(`"object"`)
	} else {
		var typ string
		if err := json.Unmarshal(typeRaw, &typ); err != nil || typ != "object" {
			return json.RawMessage(emptyObjectSchema)
		}
	}

	if _, ok := m["properties"]; !ok {
		m["properties"] = json.RawMessage(`{}`)
	}

	out, err := json.Marshal(m)
	if err != nil {
		return json.RawMessage(emptyObjectSchema)
	}
	return out
}

// convertResponsesToAnthropicToolChoice maps Responses tool_choice to Anthropic format.
// Reverse of convertAnthropicToolChoiceToResponses.
//
//	"auto"                                     → {"type":"auto"}
//	"required"                                 → {"type":"any"}
//	"none"                                     → {"type":"none"}
//	{"type":"function","name":"X"}                 → {"type":"tool","name":"X"}
//	{"type":"function","function":{"name":"X"}}     → {"type":"tool","name":"X"} // legacy
func convertResponsesToAnthropicToolChoice(raw json.RawMessage) (json.RawMessage, error) {
	// Try as string first
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		switch s {
		case "auto":
			return json.Marshal(map[string]string{"type": "auto"})
		case "required":
			return json.Marshal(map[string]string{"type": "any"})
		case "none":
			return json.Marshal(map[string]string{"type": "none"})
		default:
			return raw, nil
		}
	}

	// Try as object with type=function
	var tc struct {
		Type     string `json:"type"`
		Name     string `json:"name"`
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if err := json.Unmarshal(raw, &tc); err == nil && tc.Type == "function" {
		name := strings.TrimSpace(tc.Name)
		if name == "" {
			name = strings.TrimSpace(tc.Function.Name)
		}
		if name == "" {
			return raw, nil
		}
		return json.Marshal(map[string]string{
			"type": "tool",
			"name": name,
		})
	}

	// Pass through unknown
	return raw, nil
}

// webSearchCallAction 把 web_search_call 历史项的 action 原文归一为
// server_tool_use 的 Input 载荷：合法对象原样保留，缺省/形状不符回退空 query
// （与响应方向的 resToAnthHandleWebSearchDone 兜底一致）。
func webSearchCallAction(raw json.RawMessage) map[string]string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return map[string]string{"query": ""}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return map[string]string{"query": ""}
	}
	query := ""
	if q, ok := obj["query"]; ok {
		_ = json.Unmarshal(q, &query)
	}
	return map[string]string{"query": query}
}

func responsesSystemBlocks(item ResponsesInputItem) []AnthropicContentBlock {
	var text string
	var blocks []AnthropicContentBlock
	if json.Unmarshal(item.Content, &text) == nil {
		if text != "" {
			blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: text})
		}
	} else {
		var parts []ResponsesContentPart
		if json.Unmarshal(item.Content, &parts) == nil {
			for _, part := range parts {
				if (part.Type == "input_text" || part.Type == "output_text" || part.Type == "text") && part.Text != "" {
					blocks = append(blocks, AnthropicContentBlock{Type: "text", Text: part.Text, CacheControl: part.CacheControl})
				}
			}
		}
	}
	if len(blocks) > 0 && blocks[len(blocks)-1].CacheControl == nil {
		blocks[len(blocks)-1].CacheControl = item.CacheControl
	}
	return blocks
}

func marshalAnthropicSystem(blocks []AnthropicContentBlock, preserveBlocks bool) json.RawMessage {
	if len(blocks) == 0 {
		return nil
	}
	if preserveBlocks {
		body, _ := json.Marshal(blocks) // Text and cache-control fields cannot fail JSON encoding.
		return body
	}
	texts := make([]string, 0, len(blocks))
	for _, block := range blocks {
		texts = append(texts, block.Text)
	}
	body, _ := json.Marshal(strings.Join(texts, "\n\n"))
	return body
}

func applyAnthropicMessageCacheControl(content json.RawMessage, cc *AnthropicCacheControl) json.RawMessage {
	if cc == nil {
		return content
	}
	blocks := parseContentBlocks(content)
	if len(blocks) == 0 {
		return content
	}
	last := &blocks[len(blocks)-1]
	if last.CacheControl == nil && last.Type != "thinking" && last.Type != "redacted_thinking" {
		last.CacheControl = cc
	}
	body, err := json.Marshal(blocks)
	if err != nil {
		return content
	}
	return body
}

func normalizeAnthropicToolResultCacheControl(result *AnthropicContentBlock) {
	var parts []AnthropicContentBlock
	if json.Unmarshal(result.Content, &parts) != nil {
		return
	}
	var last *AnthropicCacheControl
	for i := range parts {
		if parts[i].CacheControl != nil {
			last = parts[i].CacheControl
			parts[i].CacheControl = nil
		}
	}
	if last == nil {
		return
	}
	content, err := json.Marshal(parts)
	if err != nil {
		return
	}
	result.Content = content
	if result.CacheControl == nil {
		result.CacheControl = last
	}
}
