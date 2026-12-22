package codexcandy

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/codexcandy/fingerprint"
)

func TestCandyInspectionConfirmation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		paused  bool
		answers []string
		status  string
		waits   int
	}{
		{"healthy", false, []string{"21"}, "audit_pass", 0},
		{"confirmed_wrong", false, []string{"20", "20", "20"}, "audit_fail", 0},
		{"inconsistent", false, []string{"20", "21", "20"}, "unknown", 0},
		{"failed_confirmation", false, []string{"20", "", "20"}, "unknown", 0},
		{"still_paused", true, []string{"20"}, "audit_fail", 0},
		{"confirmed_recovery", true, []string{"21", "21", "21"}, "audit_pass", 1},
		{"inconsistent_recovery", true, []string{"21", "20", "21"}, "unknown", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls, waits := 0, 0
			ask := func(_ context.Context, effort, instructions, prompt string, limit time.Duration, _ func(string) error) (Answer, int, error) {
				if effort != "low" || instructions != "" || prompt != CandyPrompt || limit != 10*time.Minute {
					t.Fatal("plugin request contract changed")
				}
				if calls >= len(tc.answers) {
					t.Fatal("unexpected extra model call")
				}
				answer := tc.answers[calls]
				calls++
				if answer == "" {
					return Answer{}, 1, errors.New("offline")
				}
				return Answer{Text: answer}, 1, nil
			}
			wait := func(_ context.Context, duration time.Duration) error {
				waits++
				if duration != 240*time.Second {
					t.Fatal(duration)
				}
				return nil
			}
			r := Evaluate(context.Background(), "gpt-test", Config{}, tc.paused, ask, wait)
			if r.Status != tc.status || waits != tc.waits || calls != len(tc.answers) {
				t.Fatalf("status=%s calls=%d waits=%d", r.Status, calls, waits)
			}
		})
	}
}

func TestCandyDigitBoundaryAndUnsupportedIdentity(t *testing.T) {
	for answer, want := range map[string]bool{"21": true, "最少 **21** 个": true, "121": false, "210": false, "2 1": false} {
		if HasStandalone21(answer) != want {
			t.Fatal(answer)
		}
	}
	ask := func(context.Context, string, string, string, time.Duration, func(string) error) (Answer, int, error) {
		t.Fatal("unreferenced model must not consume quota")
		return Answer{}, 0, nil
	}
	if r := Evaluate(context.Background(), "unreferenced", Config{Mode: "fingerprint"}, false, ask, Sleep); r.Status != "unknown" {
		t.Fatal(r)
	}
}

func TestRecoveryWaitCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	ask := func(context.Context, string, string, string, time.Duration, func(string) error) (Answer, int, error) {
		calls++
		return Answer{Text: "21"}, 1, nil
	}
	wait := func(ctx context.Context, _ time.Duration) error { cancel(); return Sleep(ctx, time.Hour) }
	if r := Evaluate(ctx, "gpt-test", Config{}, true, ask, wait); r.Status != "unknown" || calls != 1 {
		t.Fatal(r, calls)
	}
}

func TestFingerprintDecisionNeedsCompleteConfidentEvidence(t *testing.T) {
	high, low := .95, .6
	nonFinite, outOfRange := math.NaN(), 1.1
	for _, tc := range []struct {
		name             string
		result           *fingerprint.Attribution
		expected, status string
	}{
		{"missing", nil, "gpt-6-astra", "unknown"},
		{"partial", &fingerprint.Attribution{Used: 2, Prediction: "other", Probability: &high}, "gpt-6-astra", "unknown"},
		{"low_confidence", &fingerprint.Attribution{Used: 3, Prediction: "other", Probability: &low}, "gpt-6-astra", "unknown"},
		{"non_finite_confidence", &fingerprint.Attribution{Used: 3, Prediction: "other", Probability: &nonFinite}, "gpt-6-astra", "unknown"},
		{"out_of_range_confidence", &fingerprint.Attribution{Used: 3, Prediction: "other", Probability: &outOfRange}, "gpt-6-astra", "unknown"},
		{"non_model", &fingerprint.Attribution{Used: 3, Decision: "not_model", Probability: &high}, "gpt-6-astra", "unknown"},
		{"confident_mismatch", &fingerprint.Attribution{Used: 3, Prediction: "claude-opus-5", Probability: &high}, "gpt-6-astra", "audit_fail"},
		{"alias_match", &fingerprint.Attribution{Used: 3, Prediction: "gpt-6.1-sol", Probability: &high}, "gpt-6-astra", "audit_pass"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := fingerprintDecision(tc.expected, tc.result); got != tc.status {
				t.Fatal(got, tc.status)
			}
		})
	}
}
