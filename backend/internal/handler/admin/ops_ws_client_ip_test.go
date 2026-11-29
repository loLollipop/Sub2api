package admin

import (
	"context"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestOpsWSClientIPUsesTrustedChain(t *testing.T) {
	previous := opsWSProxyConfig
	t.Cleanup(func() { opsWSProxyConfig = previous })
	for _, tc := range []struct {
		name, remote, xff, want string
		trust                   bool
	}{
		{"spoofed left hop", "127.0.0.1:1234", "1.1.1.1, 8.8.8.8", "8.8.8.8", true},
		{"trusted intermediate", "127.0.0.1:1234", "1.1.1.1, 8.8.8.8, 10.1.2.3", "8.8.8.8", true},
		{"untrusted peer", "8.8.4.4:1234", "1.1.1.1", "8.8.4.4", true},
		{"proxy disabled", "127.0.0.1:1234", "1.1.1.1", "127.0.0.1", false},
		{"malformed intermediary", "127.0.0.1:1234", "1.1.1.1, invalid", "127.0.0.1", true},
		{"mapped IPv4", "127.0.0.1:1234", "::ffff:8.8.8.8", "8.8.8.8", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opsWSProxyConfig = OpsWSProxyConfig{TrustProxy: tc.trust, TrustedProxiesExplicit: true, TrustedProxies: []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8"), netip.MustParsePrefix("10.0.0.0/8")}}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest("GET", "/ops/ws", nil)
			c.Request.RemoteAddr = tc.remote
			c.Request.Header.Set("X-Forwarded-For", tc.xff)
			require.Equal(t, tc.want, opsWSClientIP(c))
		})
	}
	opsWSProxyConfig = OpsWSProxyConfig{TrustProxy: true}
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("GET", "/ops/ws", nil).WithContext(service.WithSessionBinding(context.Background(), &service.SessionBinding{IP: "8.8.8.8"}))
	c.Request.RemoteAddr = "127.0.0.1:1234"
	c.Request.Header.Set("X-Forwarded-For", "1.1.1.1")
	require.Equal(t, "8.8.8.8", opsWSClientIP(c))
	c.Request = httptest.NewRequest("GET", "/ops/ws", nil)
	c.Request.RemoteAddr = "127.0.0.1:1234"
	c.Request.Header.Add("X-Forwarded-For", "1.1.1.1")
	c.Request.Header.Add("X-Forwarded-For", "8.8.4.4")
	ip.SetForwardedIPSettings(c, true, nil, []string{"127.0.0.1"})
	binding := &service.SessionBinding{IP: ip.GetSecurityClientIP(c, true)}
	c.Request = c.Request.WithContext(service.WithSessionBinding(c.Request.Context(), binding))
	require.Equal(t, "8.8.4.4", opsWSClientIP(c))
}
