package repository

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAccountGroupDefaultRatesAtomicWrite(t *testing.T) {
	for _, tc := range []string{"success", "stale account", "stale second group", "outbox failure"} {
		t.Run(tc, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			t.Cleanup(func() { _ = db.Close() })
			repo := newGroupRepositoryWithSQL(nil, db)
			old, cost := 0.25, 0.15
			in := service.AccountGroupRateUpdate{AccountID: 11, ExpectedCost: &cost, Changes: []service.GroupDefaultRateChange{
				{GroupID: 7, Expected: &old, Rate: .3}, {GroupID: 9, Expected: &old, Rate: .35},
			}}
			mock.ExpectBegin()
			rows := sqlmock.NewRows([]string{"id"})
			if tc != "stale account" {
				rows.AddRow(11)
			}
			mock.ExpectQuery("SELECT id FROM accounts .*rate_multiplier = .*FOR SHARE").WithArgs(int64(11), cost).WillReturnRows(rows)
			if tc != "stale account" {
				for _, change := range in.Changes {
					write := mock.ExpectExec("UPDATE groups SET rate_multiplier = [^,]+, updated_at = NOW.*WHERE id = .*status = 'active'.*deleted_at IS NULL AND rate_multiplier = .*EXISTS .*FROM account_groups WHERE account_id = .*group_id = .*FOR SHARE").WithArgs(change.Rate, change.GroupID, old, int64(11))
					if tc == "stale second group" && change.GroupID == 9 {
						write.WillReturnResult(sqlmock.NewResult(0, 0))
						break
					}
					write.WillReturnResult(sqlmock.NewResult(0, 1))
					publish := mock.ExpectExec("INSERT INTO scheduler_outbox")
					if tc == "outbox failure" {
						publish.WillReturnError(errors.New("outbox unavailable"))
						break
					}
					publish.WillReturnResult(sqlmock.NewResult(0, 1))
				}
			}
			if tc == "success" {
				mock.ExpectCommit()
			} else {
				mock.ExpectRollback()
			}
			err = repo.UpdateAccountGroupDefaultRates(context.Background(), in)
			switch tc {
			case "success":
				require.NoError(t, err)
			case "outbox failure":
				require.ErrorContains(t, err, "outbox unavailable")
			default:
				require.ErrorIs(t, err, service.ErrGroupDefaultRateConflict)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
