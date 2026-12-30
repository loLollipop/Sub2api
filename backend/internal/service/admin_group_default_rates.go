package service

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sort"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

var ErrGroupDefaultRateConflict = infraerrors.New(http.StatusConflict, "GROUP_DEFAULT_RATE_CONFLICT", "Account cost, group membership or group rate changed. Reload before editing prices.")

// GroupDefaultRateChange is a compare-and-set on the shared default only.
// The expected value must be explicit, including when it is zero.
type GroupDefaultRateChange struct {
	GroupID  int64    `json:"group_id"`
	Expected *float64 `json:"expected_rate"`
	Rate     float64  `json:"rate_multiplier"`
}

type AccountGroupRateUpdate struct {
	AccountID    int64                    `json:"account_id"`
	ExpectedCost *float64                 `json:"expected_account_rate"`
	Changes      []GroupDefaultRateChange `json:"changes"`
}

type AccountGroupRateUpdater interface {
	UpdateAccountGroupDefaultRates(context.Context, AccountGroupRateUpdate) error
}

func validDefaultRateDecimal(rate float64) bool {
	return rate >= 0 && rate < 1e6 && math.Round(rate*1e4)/1e4 == rate
}

func (s *adminServiceImpl) UpdateAccountGroupDefaultRates(ctx context.Context, in AccountGroupRateUpdate) error {
	if err := s.ValidateSimpleModeGroupOperation(AdminGroupOperationMultiplier); err != nil {
		return err
	}
	if in.AccountID <= 0 || in.ExpectedCost == nil || !validDefaultRateDecimal(*in.ExpectedCost) || len(in.Changes) == 0 || len(in.Changes) > 100 {
		return infraerrors.BadRequest("INVALID_ACCOUNT_GROUP_RATES", "Invalid account cost or number of group changes")
	}
	// Lock groups in a consistent order whenever two admins edit overlapping sets.
	in.Changes = append([]GroupDefaultRateChange(nil), in.Changes...)
	sort.Slice(in.Changes, func(i, j int) bool { return in.Changes[i].GroupID < in.Changes[j].GroupID })
	for i, change := range in.Changes {
		if change.GroupID <= 0 || (i > 0 && change.GroupID == in.Changes[i-1].GroupID) ||
			change.Expected == nil || !validDefaultRateDecimal(*change.Expected) ||
			!validDefaultRateDecimal(change.Rate) || change.Rate <= 0 || change.Rate == *change.Expected {
			return infraerrors.BadRequest("INVALID_GROUP_DEFAULT_RATE", "Expected distinct groups with explicit old rates and positive new rates")
		}
	}
	repo, ok := s.groupRepo.(AccountGroupRateUpdater)
	if !ok {
		return errors.New("group default rate updates unavailable")
	}
	if err := repo.UpdateAccountGroupDefaultRates(ctx, in); err != nil {
		return err
	}
	if s.authCacheInvalidator != nil {
		for _, change := range in.Changes {
			s.authCacheInvalidator.InvalidateAuthCacheByGroupID(ctx, change.GroupID)
		}
	}
	return nil
}
