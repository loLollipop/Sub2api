// Package codexcandy adapts haowang02/cpa-plugin-codex-candy-eval (MIT)
// to scheduled probes. The upstream revision is recorded in the package README.
package codexcandy

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy/fingerprint"
)

const Provider = "codex_candy"

type Config struct {
	Mode          string `json:"mode"`
	Effort        string `json:"effort"`
	ExpectedModel string `json:"expected_model"`
}

func (c *Config) Normalize(model string) error {
	if strings.TrimSpace(model) == "" || len(model) > 200 || strings.ContainsFunc(model, unicode.IsControl) {
		return fmt.Errorf("quality test requires a valid model")
	}
	if c.Mode == "" {
		c.Mode = "candy"
	}
	if c.Effort == "" {
		c.Effort = "low"
	}
	if c.Mode != "candy" && c.Mode != "fingerprint" && c.Mode != "both" {
		return fmt.Errorf("unsupported Codex evaluation mode")
	}
	switch c.Effort {
	case "none", "minimal", "low", "medium", "high", "xhigh":
	default:
		return fmt.Errorf("unsupported reasoning effort")
	}
	c.ExpectedModel = strings.TrimSpace(c.ExpectedModel)
	if len(c.ExpectedModel) > 200 || strings.ContainsFunc(c.ExpectedModel, unicode.IsControl) {
		return fmt.Errorf("invalid expected model")
	}
	return nil
}

func ModelID(model string) string {
	model = strings.ToLower(strings.TrimSpace(model))
	model = model[strings.LastIndex(model, "/")+1:]
	switch model {
	case "gpt-6.1-sol":
		return "gpt-6-astra"
	case "deepseek-flash":
		return "deepseek-v4.1-flash-1017"
	}
	return model
}

type Usage struct {
	InputTokens     int64 `json:"input_tokens"`
	OutputTokens    int64 `json:"output_tokens"`
	ReasoningTokens int64 `json:"reasoning_tokens"`
}

type Answer struct {
	Text  string
	Usage Usage
}
type Ask func(context.Context, string, string, string, time.Duration, func(string) error) (Answer, int, error)
type Wait func(context.Context, time.Duration) error

type Sample struct {
	Status   string `json:"status"`
	Answer   string `json:"answer,omitempty"`
	Attempts int    `json:"attempts"`
	Usage    Usage  `json:"usage"`
	Error    string `json:"error,omitempty"`
}

type Report struct {
	Provider           string                   `json:"provider"`
	Model              string                   `json:"model"`
	Config             Config                   `json:"config"`
	Status             string                   `json:"status"`
	Reason             string                   `json:"reason"`
	Candy              []Sample                 `json:"candy,omitempty"`
	Fingerprint        *fingerprint.Attribution `json:"fingerprint,omitempty"`
	DetectorRevision   string                   `json:"detector_revision,omitempty"`
	FingerprintSamples []Sample                 `json:"fingerprint_samples,omitempty"`
}

func Sleep(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Evaluate uses the inspection script's first probe + two confirmations. Only
// same-run evidence participates, and recovery confirmations wait 240 seconds.
func Evaluate(ctx context.Context, model string, config Config, paused bool, ask Ask, wait Wait) Report {
	r := Report{Provider: Provider, Model: model, Config: config, Status: "unknown"}
	if err := config.Normalize(model); err != nil {
		r.Reason = err.Error()
		return r
	}
	r.Config = config
	candy, identity := "audit_pass", "audit_pass"
	if config.Mode != "fingerprint" {
		candy = r.candy(ctx, paused, ask, wait)
		if candy == "audit_fail" {
			r.Status, r.Reason = candy, "糖果题确认未通过"
			return r
		}
	}
	if config.Mode != "candy" {
		identity = r.identity(ctx, ask)
	}
	switch {
	case identity == "audit_fail":
		r.Status, r.Reason = "audit_fail", "模型指纹与预期不一致（归因概率至少 80%）"
	case candy == "audit_pass" && identity == "audit_pass":
		r.Status, r.Reason = "audit_pass", "所选检测通过"
	default:
		if r.Reason == "" {
			r.Reason = "检测失败、复测不一致或指纹证据不足，保持账号当前状态"
		}
	}
	return r
}

func (r *Report) candy(ctx context.Context, paused bool, ask Ask, wait Wait) string {
	probe := func() string {
		out, attempts, err := ask(ctx, r.Config.Effort, "", CandyPrompt, 10*time.Minute, nil)
		s := Sample{Status: "failed", Attempts: attempts, Usage: out.Usage}
		if err != nil {
			s.Error = truncate(err.Error(), 500)
		}
		if err == nil && strings.TrimSpace(out.Text) != "" {
			s.Status = "wrong"
			if HasStandalone21(out.Text) {
				s.Status = "correct"
			}
			s.Answer = truncate(out.Text, 4000)
		}
		r.Candy = append(r.Candy, s)
		return s.Status
	}
	first := probe()
	if first == "failed" {
		return "unknown"
	}
	if paused && first == "wrong" {
		return "audit_fail"
	}
	if !paused && first == "correct" {
		return "audit_pass"
	}
	if paused && wait(ctx, 240*time.Second) != nil {
		return "unknown"
	}
	second, third := probe(), probe()
	if second != first || third != first {
		return "unknown"
	}
	if first == "correct" {
		return "audit_pass"
	}
	return "audit_fail"
}

func (r *Report) identity(ctx context.Context, ask Ask) string {
	expected := r.Config.ExpectedModel
	if expected == "" {
		expected = r.Model
	}
	expected = ModelID(expected)
	if !fingerprint.KnownModel(expected) {
		return "unknown"
	}
	r.DetectorRevision = fingerprint.Revision
	var replies []fingerprint.Reply
	for _, challenge := range fingerprint.Challenges() {
		out, attempts, err := ask(ctx, "none", challenge.Instructions, challenge.Prompt, 3*time.Minute, func(text string) error {
			if len(text) > 64000 || !fingerprint.Prepare(text, challenge.ExpectedCount).Valid() {
				return fmt.Errorf("有效指纹数字不足或回答过长")
			}
			return nil
		})
		reply := fingerprint.Prepare(out.Text, challenge.ExpectedCount)
		s := Sample{Status: "failed", Attempts: attempts, Usage: out.Usage}
		if err != nil {
			s.Error = truncate(err.Error(), 500)
		}
		if err == nil && len(out.Text) <= 64000 && reply.Valid() {
			s.Status, s.Answer = "accepted", reply.Text
			replies = append(replies, reply)
		}
		r.FingerprintSamples = append(r.FingerprintSamples, s)
	}
	attribution, err := fingerprint.Analyze(replies)
	if err != nil {
		r.Reason = "模型指纹评分失败，保持账号当前状态"
		return "unknown"
	}
	r.Fingerprint = attribution
	return fingerprintDecision(expected, r.Fingerprint)
}

func fingerprintDecision(expected string, a *fingerprint.Attribution) string {
	if a == nil || a.Used != fingerprint.ChallengeCount || a.Decision != "" || a.Probability == nil {
		return "unknown"
	}
	if probability := *a.Probability; !(probability >= .8 && probability <= 1) {
		return "unknown"
	}
	if ModelID(a.Prediction) == expected {
		return "audit_pass"
	}
	return "audit_fail"
}

func truncate(text string, count int) string {
	runes := []rune(text)
	if len(runes) > count {
		return string(runes[:count])
	}
	return text
}

func mustDecode[T any](raw []byte) T {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		panic(err)
	}
	return value
}

// NewTurn retains the pinned plugin's complete Codex context. API-compatible
// callers lower its tools and messages to their selected wire protocol.
func NewTurn(accountID, model, effort, instructions, prompt string) ([]byte, http.Header) {
	if effort == "none" {
		effort = ""
	}
	body, headers := codexTurn(accountID, model, effort, instructions, prompt)
	raw, _ := json.Marshal(body)
	return raw, headers
}
