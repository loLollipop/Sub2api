package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

type adminSchedulingContextRepo struct {
	AccountRepository
	account  *Account
	writeCtx context.Context
}

func (r *adminSchedulingContextRepo) GetByID(context.Context, int64) (*Account, error) {
	return r.account, nil
}

func (r *adminSchedulingContextRepo) SetSchedulable(ctx context.Context, _ int64, _ bool) error {
	r.writeCtx = ctx
	return nil
}

func (r *adminSchedulingContextRepo) BulkUpdate(ctx context.Context, ids []int64, _ AccountBulkUpdate) (int64, error) {
	r.writeCtx = ctx
	return int64(len(ids)), nil
}

func (r *adminSchedulingContextRepo) UpdateWithAccountBillingSettings(ctx context.Context, _ *Account, _, _ *bool, _ *float64) error {
	r.writeCtx = ctx
	return nil
}

func TestAdminAccountSchedulingIntentWithoutOwnerConfiguration(t *testing.T) {
	for _, action := range []string{"disable", "enable", "bulk disable", "bulk enable", "bulk status", "status", "rename", "rename with unchanged status"} {
		t.Run(action, func(t *testing.T) {
			repo := &adminSchedulingContextRepo{account: &Account{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive}}
			svc := &adminServiceImpl{accountRepo: repo}
			ctx := context.Background() // account_pool_owner_user_id=0 installs no visibility scope.
			enabled := action == "enable" || action == "bulk enable"
			var err error
			switch action {
			case "disable", "enable":
				_, err = svc.SetAccountSchedulable(ctx, 2, enabled)
			case "bulk disable", "bulk enable":
				_, err = svc.BulkUpdateAccounts(ctx, &BulkUpdateAccountsInput{AccountIDs: []int64{2}, Schedulable: &enabled})
			case "bulk status":
				_, err = svc.BulkUpdateAccounts(ctx, &BulkUpdateAccountsInput{AccountIDs: []int64{2}, Status: StatusDisabled})
			case "status":
				_, err = svc.UpdateAccount(ctx, 2, &UpdateAccountInput{Status: StatusDisabled})
			case "rename":
				_, err = svc.UpdateAccount(ctx, 2, &UpdateAccountInput{Name: "edited"})
			case "rename with unchanged status":
				_, err = svc.UpdateAccount(ctx, 2, &UpdateAccountInput{Name: "edited", Status: StatusActive})
			}
			require.NoError(t, err)
			require.NotNil(t, repo.writeCtx)
			ordinaryEdit := action == "rename" || action == "rename with unchanged status"
			require.Equal(t, !ordinaryEdit, AccountSchedulingOverrideFromContext(repo.writeCtx))
			require.Equal(t, ordinaryEdit, AccountSchedulingPreservedFromContext(repo.writeCtx))
			_, scoped := AccountOwnerScopeFromContext(repo.writeCtx)
			require.False(t, scoped, "scheduling intent must not install a visibility scope")
		})
	}
}
