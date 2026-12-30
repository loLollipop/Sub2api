//go:build unit

package handler

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type detourSessionCache struct {
	testutil.StubGatewayCache
	owner  int64
	writes int
}

func (s *detourSessionCache) GetSessionAccountID(context.Context, int64, string) (int64, error) {
	return s.owner, nil
}
func (s *detourSessionCache) SetSessionAccountID(_ context.Context, _ int64, _ string, id int64, _ time.Duration) error {
	s.writes++
	s.owner = id
	return nil
}
func (s *detourSessionCache) DeleteSessionAccountID(context.Context, int64, string) error {
	s.writes++
	s.owner = 0
	return nil
}

func TestOpenAIStickyDetourHandlerPreservesOwnerAfterWait(t *testing.T) {
	for _, busy := range []bool{false, true} {
		t.Run(map[bool]string{true: "rotate", false: "acquire"}[busy], func(t *testing.T) {
			gid := int64(56)
			a := service.Account{ID: 11, GroupIDs: []int64{gid}, Status: service.StatusActive, Schedulable: true, Concurrency: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Credentials: map[string]any{"model_mapping": map[string]any{"gpt-4o": "gpt-4o"}}}
			b := a
			b.ID = 12
			b.Credentials = map[string]any{"model_mapping": map[string]any{"gpt-5.1": "gpt-5.1"}}
			repo := &openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{a, b}}
			binding := &detourSessionCache{owner: a.ID}
			slots := &busyAccountConcurrencyCache{busy: map[int64]bool{b.ID: true}}
			cfg := &config.Config{}
			cfg.Gateway.Scheduling.FallbackWaitTimeout = time.Second
			cfg.Gateway.Scheduling.FallbackMaxWaiting = 2
			h := newBusySlotHandler(t, slots)
			h.gatewayService = service.NewOpenAIGatewayService(repo, nil, nil, nil, nil, nil, binding, cfg, nil, service.NewConcurrencyService(slots), nil, nil, nil, nil, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			t.Cleanup(h.gatewayService.CloseOpenAIWSPool)
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("POST", "/v1/responses", nil)
			selection, err := h.gatewayService.SelectAccountWithLoadAwareness(c.Request.Context(), &gid, "conv", "gpt-5.1", nil)
			require.NoError(t, err)
			require.NotNil(t, selection.WaitPlan)
			require.True(t, selection.PreserveStickyBinding())
			require.Equal(t, b.ID, selection.Account.ID)
			slots.busy[b.ID] = busy
			started := false
			release, status := h.acquireResponsesAccountSlot(c, &gid, "conv", selection, false, &started, zap.NewNop())
			if release != nil {
				defer release()
			}
			if busy {
				failed := map[int64]struct{}{}
				var vetoCount int
				var busySeen bool
				require.Equal(t, openAISlotLoopRotate, h.openAISlotLoopAction(c, status, b.ID, &gid, "conv", failed, &vetoCount, false, zap.NewNop(), &busySeen))
				require.True(t, busySeen)
				require.Contains(t, failed, b.ID)
			} else {
				require.Equal(t, openAISlotAcquireOK, status)
				require.NotNil(t, release)
			}
			require.Zero(t, binding.writes)
			require.Equal(t, a.ID, binding.owner)
		})
	}
}
