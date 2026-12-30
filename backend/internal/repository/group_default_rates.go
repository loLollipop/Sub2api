package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.AccountGroupRateUpdater = (*groupRepository)(nil)

// Update just the selected defaults. Membership and account cost are checked
// against the saved account, never against the browser's group catalog.
func (r *groupRepository) UpdateAccountGroupDefaultRates(ctx context.Context, in service.AccountGroupRateUpdate) error {
	db, ok := r.sql.(interface {
		BeginTx(context.Context, *sql.TxOptions) (*sql.Tx, error)
	})
	if !ok {
		return errors.New("group rate updates require a transaction")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var accountID int64
	err = tx.QueryRowContext(ctx, `SELECT id FROM accounts
 WHERE id = $1 AND deleted_at IS NULL AND rate_multiplier = $2
 FOR SHARE`, in.AccountID, in.ExpectedCost).Scan(&accountID)
	if errors.Is(err, sql.ErrNoRows) {
		return service.ErrGroupDefaultRateConflict
	}
	if err != nil {
		return err
	}
	for _, change := range in.Changes {
		result, err := tx.ExecContext(ctx, `UPDATE groups SET rate_multiplier = $1, updated_at = NOW()
   WHERE id = $2 AND status = 'active' AND deleted_at IS NULL AND rate_multiplier = $3
     AND EXISTS (SELECT 1 FROM account_groups WHERE account_id = $4 AND group_id = $2 FOR SHARE)`,
			change.Rate, change.GroupID, change.Expected, accountID)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return service.ErrGroupDefaultRateConflict
		}
		if err := enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventGroupChanged, nil, &change.GroupID, nil); err != nil {
			return err
		}
	}
	return tx.Commit()
}
