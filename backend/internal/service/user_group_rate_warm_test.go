package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/stretchr/testify/require"
)

func waitForRateWarm(t *testing.T, r *userGroupRateResolver) {
	t.Helper()
	require.Eventually(t, func() bool {
		r.warmMu.Lock()
		defer r.warmMu.Unlock()
		return len(r.warmInFlight) == 0
	}, 3*time.Second, time.Millisecond)
}

func TestUserGroupRateWarmProfitAdmission(t *testing.T) {
	for _, family := range []string{"openai", "gateway"} {
		t.Run(family, func(t *testing.T) {
			repo := &revisionUserGroupRateRepo{rate: revisionRatePtr(.01), readStarted: make(chan struct{}), readRelease: make(chan struct{})}
			resolver := newUserGroupRateResolver(repo, nil, time.Minute, nil, "test")
			group := profitControlTestGroup(7, 0, 0)
			group.RateMultiplier = .15
			openai := &OpenAIGatewayService{userGroupRateResolver: resolver}
			gateway := &GatewayService{userGroupRateResolver: resolver}
			ctx := withSchedulerSnapshotOnly(context.WithValue(profitControlTestCtx(group), ctxkey.UserID, int64(42)))
			ctx, _ = WithGatewayTokenRequestPricing(ctx)
			admission := func() *openAIProfitControlGate {
				if family == "openai" {
					return openai.resolveOpenAIProfitControlGate(ctx, &group.ID)
				}
				gate, _ := gateway.withGatewayProfitControlGate(ctx, &group.ID).Value(openAIProfitControlGateCtxKey{}).(*openAIProfitControlGate)
				return gate
			}
			cold := admission()
			require.NotNil(t, cold)
			require.Equal(t, .15, cold.threshold)
			select {
			case <-repo.readStarted:
			case <-time.After(time.Second):
				t.Fatal("cold admission did not start prefetch")
			}
			for i := 0; i < 40; i++ {
				require.Equal(t, .15, admission().threshold)
			}
			close(repo.readRelease)
			waitForRateWarm(t, resolver)
			require.Equal(t, int64(1), repo.calls.Load())
			warm := admission()
			require.Equal(t, .01, warm.threshold)
			require.Equal(t, .15, cold.threshold)
			self := profitControlTestAccountWithRate(&Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}, 0)
			veto, _ := profitControlVetoAt(context.WithValue(ctx, openAIProfitControlGateCtxKey{}, warm), self, time.Now())
			require.False(t, veto)
			require.Equal(t, .01, gateway.ResolveUserGroupRateMultiplier(ctx, 42, 7, .15))
			require.Equal(t, .01, openai.ResolveUserGroupRateMultiplier(ctx, 42, 7, .15))
			require.Equal(t, .15, group.RateMultiplier)
			require.Equal(t, int64(1), repo.calls.Load())
			repo.setRate(nil)
			require.Equal(t, .15, admission().threshold)
			waitForRateWarm(t, resolver)
			require.Equal(t, .25, resolver.ResolveSnapshotAndWarm(42, 7, .25), "no override must use the current model's default")
			require.Equal(t, int64(2), repo.calls.Load())
			repo.setRate(revisionRatePtr(0))
			require.Equal(t, .15, admission().threshold)
			waitForRateWarm(t, resolver)
			require.Zero(t, resolver.ResolveSnapshotOnly(42, 7, .15))
		})
	}
}

func TestUserGroupRateWarmCannotOverwriteAdminChange(t *testing.T) {
	repo := &revisionUserGroupRateRepo{rate: revisionRatePtr(.25), readStarted: make(chan struct{}), readRelease: make(chan struct{})}
	r := newUserGroupRateResolver(repo, nil, time.Minute, nil, "test")
	require.Equal(t, .15, r.ResolveSnapshotAndWarm(42, 7, .15))
	select {
	case <-repo.readStarted:
	case <-time.After(time.Second):
		t.Fatal("missing warm read")
	}
	repo.setRate(revisionRatePtr(.01))
	require.Equal(t, .01, r.Resolve(context.Background(), 42, 7, .15))
	close(repo.readRelease)
	waitForRateWarm(t, r)
	require.Equal(t, .01, r.ResolveSnapshotOnly(42, 7, .15))
	require.Equal(t, int64(2), repo.calls.Load())
}

type warmTestRateRepo struct {
	UserGroupRateRepository
	calls      atomic.Int32
	release    chan struct{}
	foreground chan struct{}
}

func (r *warmTestRateRepo) GetByUserAndGroup(ctx context.Context, _, _ int64) (*float64, error) {
	r.calls.Add(1)
	if _, ok := ctx.Deadline(); !ok {
		close(r.foreground)
		return revisionRatePtr(.01), nil
	}
	select {
	case <-r.release:
		return nil, errors.New("background lookup failed")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestUserGroupRateWarmBoundedIndependentOfBilling(t *testing.T) {
	repo := &warmTestRateRepo{release: make(chan struct{}), foreground: make(chan struct{})}
	r := newUserGroupRateResolver(repo, nil, time.Minute, nil, "test")
	for id := 1; id <= 50; id++ {
		require.Equal(t, .15, r.ResolveSnapshotAndWarm(int64(id), 7, .15))
	}
	require.Eventually(t, func() bool { return repo.calls.Load() == userGroupRateWarmConcurrency }, time.Second, time.Millisecond)
	result := make(chan float64, 1)
	go func() { result <- r.Resolve(context.Background(), 1, 7, .15) }()
	select {
	case <-repo.foreground:
	case <-time.After(time.Second):
		t.Fatal("billing joined the speculative read")
	}
	require.Equal(t, .01, receiveRevisionRate(t, result))
	close(repo.release)
	waitForRateWarm(t, r)
	require.EqualValues(t, userGroupRateWarmConcurrency+1, repo.calls.Load())
	require.Equal(t, .01, r.ResolveSnapshotOnly(1, 7, .15))
	_, cached := r.cachedRate("2:7", 0)
	require.False(t, cached, "failed lookups must not cache absence")
	require.Equal(t, .15, r.ResolveSnapshotAndWarm(2, 7, .15))
	waitForRateWarm(t, r)
	require.EqualValues(t, userGroupRateWarmConcurrency+2, repo.calls.Load())
}
