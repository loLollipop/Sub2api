package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestUsageAccountIdentityIsAdminOnly(t *testing.T) {
	now := time.Now()
	log := &service.UsageLog{AccountID: 42, ActualCost: 0.15}
	row := service.UsageInflightSnapshot{AccountID: 42, AccountName: "Private", StartedAt: now}
	for _, value := range []any{UsageLogFromService(log), UsageLogFromInflight(row, now)} {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		require.NotContains(t, string(data), "account_id")
		require.NotContains(t, string(data), "Private")
	}
	for _, value := range []any{UsageLogFromServiceAdmin(log), AdminUsageLogFromInflight(row, now)} {
		data, err := json.Marshal(value)
		require.NoError(t, err)
		require.Contains(t, string(data), `"account_id":42`)
	}
}
