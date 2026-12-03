package service

import (
	"encoding/json"
	"math"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/chanshui"
	"github.com/Wei-Shaw/sub2api/internal/codexcandy"
)

// The public channel page receives only these fields, never raw probes,
// request/response text, audit URLs, remote audit IDs or arbitrary reasons.
type ChanshuiPublicSection struct {
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Score  *float64 `json:"score"`
}

type ChanshuiPublicSummary struct {
	Score          *float64                `json:"score"`
	CandidateModel string                  `json:"candidate_model"`
	Sections       []ChanshuiPublicSection `json:"sections"`
}

func publicAuditToken(value any) string {
	s, ok := value.(string)
	if !ok || len(s) > 128 || chanshui.LooksLikeKey(s) {
		return ""
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', strings.ContainsRune("-_.:/", c):
			continue
		default:
			return ""
		}
	}
	return s
}

func publicAuditScore(value any) *float64 {
	n, ok := value.(float64)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) || n < 0 || n > 100 {
		return nil
	}
	return &n
}

// PopulateGroupQualityAudit derives the historical method from the RESULT,
// not the current plan, which may have switched providers since this run.
func PopulateGroupQualityAudit(event *GroupQualityEvent, raw string) {
	event.QualityProvider = QualityProviderPelican
	if event.Status != "audit_pass" && event.Status != "audit_fail" {
		return
	}
	event.QualityProvider = QualityProviderChanshui
	event.ErrorMessage = ""
	if event.Status == "audit_pass" {
		event.Status = "success"
	} else {
		event.Status = "degraded"
	}
	var data map[string]any
	if len(raw) > chanshui.MaxBody || json.Unmarshal([]byte(raw), &data) != nil {
		return
	}
	if data["provider"] == codexcandy.Provider {
		event.QualityProvider = codexcandy.Provider
		event.ModelID = publicAuditToken(data["model"])
		summary := &ChanshuiPublicSummary{CandidateModel: publicAuditToken(chanshui.Object(data["fingerprint"])["prediction"]), Sections: []ChanshuiPublicSection{}}
		if samples, ok := data["candy"].([]any); ok && len(samples) > 0 {
			correct, complete := 0, true
			for _, sample := range samples {
				status := chanshui.Object(sample)["status"]
				if status == "correct" {
					correct++
				} else if status != "wrong" {
					complete = false
				}
			}
			if complete {
				score := float64(correct) * 100 / float64(len(samples))
				summary.Score = &score
				status := "unknown"
				if correct == len(samples) {
					status = "audit_pass"
				} else if correct == 0 {
					status = "audit_fail"
				}
				summary.Sections = append(summary.Sections, ChanshuiPublicSection{Name: "candy", Status: status, Score: &score})
			}
		}
		event.AuditSummary = summary
		return
	}
	if data["provider"] != QualityProviderChanshui {
		return
	}
	verdict := chanshui.Object(data["verdict"])
	summary := &ChanshuiPublicSummary{
		Score:          publicAuditScore(chanshui.Object(verdict["total"])["score"]),
		CandidateModel: publicAuditToken(chanshui.Object(verdict["fingerprint"])["top_model"]),
		Sections:       []ChanshuiPublicSection{},
	}
	for _, name := range []string{"fingerprint", "injection", "hidden", "cache", "tools", "web", "knowledge", "thinking", "iq"} {
		section := chanshui.Object(verdict[name])
		if len(section) == 0 {
			continue
		}
		summary.Sections = append(summary.Sections, ChanshuiPublicSection{Name: name, Status: publicAuditToken(section["status"]), Score: publicAuditScore(section["score"])})
	}
	event.AuditSummary = summary
}
