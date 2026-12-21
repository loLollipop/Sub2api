//go:build unit

package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestScheduledTestNextRunInterval(t *testing.T) {
	now := time.Date(2026, 12, 21, 10, 47, 24, 300, time.UTC)
	for _, tc := range []struct {
		schedule string
		next     time.Time
	}{
		{"@every 2h", now.Add(2 * time.Hour)},
		{"@every 90m", now.Add(90 * time.Minute)},
		{"35 12 * * *", time.Date(2026, 12, 21, 12, 35, 0, 0, time.UTC)},
	} {
		t.Run(tc.schedule, func(t *testing.T) {
			next, err := computeNextRun(tc.schedule, now)
			require.NoError(t, err)
			require.Equal(t, tc.next, next)
		})
	}

	for _, schedule := range []string{"@every 0m", "@every -2h", "@every 1.5h", "@every 30s", "@every 2562048h", "@every 153722868m"} {
		t.Run(schedule, func(t *testing.T) {
			_, err := computeNextRun(schedule, now)
			require.Error(t, err)
		})
	}
}
