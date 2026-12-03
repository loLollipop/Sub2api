package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestV2424WSHandshakeNeverFollowsRedirect(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(401) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	for _, proxy := range []string{"", redirect.URL} {
		d := newDefaultOpenAIWSClientDialer()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		_, status, _, err := d.Dial(ctx, "ws"+strings.TrimPrefix(redirect.URL, "http"), http.Header{"Authorization": {"Bearer secret"}}, proxy)
		cancel()
		require.Error(t, err)
		require.Equal(t, http.StatusTemporaryRedirect, status)
	}
	require.Zero(t, hits.Load())
}

func TestV2424WSPublicClientIsolationAndActualSocketPolicy(t *testing.T) {
	var hits atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { hits.Add(1); w.WriteHeader(200) }))
	defer target.Close()
	d, ok := newDefaultOpenAIWSClientDialer().(*coderOpenAIWSClientDialer)
	require.True(t, ok)
	unrestricted, public := d.directHTTPClient(false), d.directHTTPClient(true)
	t.Cleanup(func() { closeOpenAIWSProxyClient(unrestricted); closeOpenAIWSProxyClient(public) })
	require.NotSame(t, unrestricted.Transport, public.Transport)
	resp, err := unrestricted.Get(target.URL)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	_, err = public.Get(target.URL)
	require.Error(t, err)
	require.EqualValues(t, 1, hits.Load())
	transport, ok := public.Transport.(*http.Transport)
	require.True(t, ok)
	require.Nil(t, transport.Proxy, "direct WS never inherits environment proxies")
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = false
	configured, ok := newOpenAIWSClientDialer(cfg).(*coderOpenAIWSClientDialer)
	require.True(t, ok)
	require.False(t, configured.publicHostsOnly(t.Context()), "preserve configured private relay behavior when allowlist is off")
	cfg.Security.URLAllowlist.Enabled = true
	require.True(t, configured.publicHostsOnly(t.Context()))
	_, _, _, err = configured.Dial(t.Context(), "ws"+strings.TrimPrefix(target.URL, "http"), nil, "")
	require.Error(t, err)
	require.EqualValues(t, 1, hits.Load())
}
