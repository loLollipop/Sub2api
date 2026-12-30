//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type editGroupRateRepo struct {
	GroupRepository
	APIKeyAuthCacheInvalidator
	batches     []AccountGroupRateUpdate
	invalidated []int64
	err         error
}

func (r *editGroupRateRepo) UpdateAccountGroupDefaultRates(_ context.Context, in AccountGroupRateUpdate) error {
	r.batches = append(r.batches, in)
	return r.err
}
func (r *editGroupRateRepo) InvalidateAuthCacheByGroupID(_ context.Context, id int64) {
	r.invalidated = append(r.invalidated, id)
}

func TestAccountGroupDefaultRatesValidationAndCommit(t *testing.T) {
	ctx := context.Background()
	repo := &editGroupRateRepo{}
	svc := &adminServiceImpl{groupRepo: repo, authCacheInvalidator: repo}
	cost, old := 0.0, 0.25
	changes := []GroupDefaultRateChange{{GroupID: 9, Expected: &old, Rate: 0.3}, {GroupID: 7, Expected: &old, Rate: 0.0001}}
	in := AccountGroupRateUpdate{AccountID: 1, ExpectedCost: &cost, Changes: changes}
	require.NoError(t, svc.UpdateAccountGroupDefaultRates(ctx, in))
	require.Equal(t, []int64{7, 9}, repo.invalidated)
	require.Equal(t, int64(7), repo.batches[0].Changes[0].GroupID)
	require.Equal(t, int64(9), changes[0].GroupID)
	repo.err = ErrGroupDefaultRateConflict
	require.ErrorIs(t, svc.UpdateAccountGroupDefaultRates(ctx, in), ErrGroupDefaultRateConflict)
	require.Equal(t, []int64{7, 9}, repo.invalidated)
	for _, invalid := range []GroupDefaultRateChange{
		{GroupID: 7, Expected: &old, Rate: 0.33}, {GroupID: 0, Expected: &old, Rate: 0.4},
		{GroupID: 9, Rate: 0.3}, {GroupID: 9, Expected: &old, Rate: 0}, {GroupID: 9, Expected: &old, Rate: old},
		{GroupID: 9, Expected: &old, Rate: 1000000}, {GroupID: 9, Expected: &old, Rate: 0.12345},
	} {
		bad := in
		bad.Changes = []GroupDefaultRateChange{invalid, changes[1]}
		require.Error(t, svc.UpdateAccountGroupDefaultRates(ctx, bad))
	}
	bad := in
	bad.ExpectedCost = nil
	require.Error(t, svc.UpdateAccountGroupDefaultRates(ctx, bad))
	svc.cfg = &config.Config{RunMode: config.RunModeSimple}
	require.Error(t, svc.UpdateAccountGroupDefaultRates(ctx, in))
	require.Len(t, repo.batches, 2)
}
