package handler

import "github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"

// Keep the public usage contract independent of internal upstream cost fields.
func projectUserModelStats(stats []usagestats.ModelStat) []userModelStat {
	projected := make([]userModelStat, 0, len(stats))
	for _, stat := range stats {
		projected = append(projected, userModelStat{
			Model: stat.Model, Requests: stat.Requests, InputTokens: stat.InputTokens,
			OutputTokens: stat.OutputTokens, CacheCreationTokens: stat.CacheCreationTokens,
			CacheReadTokens: stat.CacheReadTokens, TotalTokens: stat.TotalTokens,
			Cost: stat.Cost, ActualCost: stat.ActualCost,
		})
	}
	return projected
}
