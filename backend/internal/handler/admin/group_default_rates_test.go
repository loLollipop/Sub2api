//go:build unit

package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type groupDefaultRatesStub struct {
	service.AdminService
	in  service.AccountGroupRateUpdate
	err error
}

func (s *groupDefaultRatesStub) UpdateAccountGroupDefaultRates(_ context.Context, in service.AccountGroupRateUpdate) error {
	s.in = in
	return s.err
}

func TestAccountGroupDefaultRatesHandler(t *testing.T) {
	stub := &groupDefaultRatesStub{}
	h := &GroupHandler{adminService: stub}
	send := func(body string) int {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPut, "/admin/groups/default-rates", strings.NewReader(body))
		h.UpdateAccountGroupDefaultRates(c)
		return recorder.Code
	}
	const body = `{"account_id":1,"expected_account_rate":0.15,"changes":[{"group_id":9,"expected_rate":0.25,"rate_multiplier":0.3}]}`
	require.Equal(t, 400, send("{"))
	require.Equal(t, 200, send(body))
	require.Equal(t, int64(1), stub.in.AccountID)
	require.Equal(t, 0.15, *stub.in.ExpectedCost)
	require.Len(t, stub.in.Changes, 1)
	require.Equal(t, 0.25, *stub.in.Changes[0].Expected)
	stub.err = service.ErrGroupDefaultRateConflict
	require.Equal(t, 409, send(body))
	h.cfg = &config.Config{RunMode: config.RunModeSimple}
	require.Equal(t, 403, send(body))
}
