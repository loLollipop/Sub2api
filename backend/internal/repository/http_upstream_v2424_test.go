package repository

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/require"
)

func TestV2424UpstreamRedirectsRequireOptInAndNeverRestoreCredentials(t *testing.T) {
	var targetHits atomic.Int32
	var originURL string
	observed := make(chan http.Header, 2)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		targetHits.Add(1)
		observed <- r.Header.Clone()
		http.Redirect(w, r, originURL+"/final", http.StatusFound)
	}))
	defer target.Close()
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/final" {
			observed <- r.Header.Clone()
			_, _ = w.Write([]byte("ok"))
			return
		}
		http.Redirect(w, r, target.URL+"/next", http.StatusFound)
	}))
	defer origin.Close()
	originURL = origin.URL
	upstream, ok := NewHTTPUpstream(&config.Config{}).(*httpUpstreamService)
	require.True(t, ok)
	for _, policy := range []string{"default", "allowed", "disabled-wins"} {
		ctx := t.Context()
		if policy != "default" {
			ctx = service.WithHTTPUpstreamRedirectsAllowed(ctx)
		}
		if policy == "disabled-wins" {
			ctx = service.WithHTTPUpstreamRedirectsDisabled(ctx)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL, nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("X-Custom-Relay-Secret", "custom-secret")
		req.Header.Set("Accept", "application/json")
		resp, err := upstream.Do(req, "", 1, 1)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		if policy == "allowed" {
			require.Equal(t, http.StatusOK, resp.StatusCode)
			for range 2 {
				header := <-observed
				require.Empty(t, header.Get("Authorization"))
				require.Empty(t, header.Get("X-Custom-Relay-Secret"))
				require.Equal(t, "application/json", header.Get("Accept"))
			}
		} else {
			require.Equal(t, http.StatusFound, resp.StatusCode)
		}
	}
	require.EqualValues(t, 1, targetHits.Load())
}

func TestV2424UpstreamRejectsRedirectDowngradeSchemeAndOutsideAllowlist(t *testing.T) {
	s := &httpUpstreamService{}
	origin, err := http.NewRequest(http.MethodGet, "https://api.example.test/start", nil)
	require.NoError(t, err)
	for _, target := range []string{"http://api.example.test/end", "ftp://api.example.test/file", "https://user:pass@api.example.test/end"} {
		req, err := http.NewRequest(http.MethodGet, target, nil)
		require.NoError(t, err)
		require.Error(t, s.redirectChecker(req, []*http.Request{origin}))
	}
	cfg := &config.Config{}
	cfg.Security.URLAllowlist.Enabled = true
	cfg.Security.URLAllowlist.AllowPrivateHosts = true
	cfg.Security.URLAllowlist.UpstreamHosts = []string{"api.example.test"}
	s.cfg = cfg
	req, err := http.NewRequest(http.MethodGet, "https://outside.example.test/end", nil)
	require.NoError(t, err)
	require.Error(t, s.redirectChecker(req, []*http.Request{origin}))
	req, err = http.NewRequest(http.MethodGet, "https://api.example.test/end", nil)
	require.NoError(t, err)
	require.NoError(t, s.redirectChecker(req, []*http.Request{origin}))
}

func TestV2424FingerprintPlainHTTPKeepsConfiguredProxy(t *testing.T) {
	var proxyHits atomic.Int32
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		proxyHits.Add(1)
		require.Equal(t, "http://destination.invalid/v1/models", r.RequestURI)
		w.WriteHeader(http.StatusOK)
	}))
	defer proxy.Close()
	proxyURL, err := url.Parse(proxy.URL)
	require.NoError(t, err)
	transport, err := buildUpstreamTransportWithTLSFingerprint(poolSettings{}, proxyURL, &tlsfingerprint.Profile{Name: "test"})
	require.NoError(t, err)
	defer transport.CloseIdleConnections()
	require.NotNil(t, transport.DialContext)
	client := &http.Client{Transport: transport}
	resp, err := client.Get("http://destination.invalid/v1/models")
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	require.EqualValues(t, 1, proxyHits.Load())
	req, err := http.NewRequest(http.MethodGet, "https://destination.invalid", nil)
	require.NoError(t, err)
	httpsProxy, err := transport.Proxy(req)
	require.NoError(t, err)
	require.Nil(t, httpsProxy, "HTTPS retains fingerprint CONNECT routing")
}

func TestV2424ZstdRejectsOversizedStreamingWindow(t *testing.T) {
	for _, size := range []int{1 << 20, 16 << 20} {
		var compressed bytes.Buffer
		encoder, err := zstd.NewWriter(&compressed, zstd.WithWindowSize(size))
		require.NoError(t, err)
		want := bytes.Repeat([]byte("data"), 1024)
		_, err = encoder.Write(want)
		require.NoError(t, err)
		require.NoError(t, encoder.Flush())
		require.NoError(t, encoder.Close())
		resp := &http.Response{Header: http.Header{"Content-Encoding": {"zstd"}}, Body: io.NopCloser(bytes.NewReader(compressed.Bytes()))}
		decompressResponseBody(resp)
		actual, err := io.ReadAll(resp.Body)
		if size > 8<<20 {
			require.ErrorIs(t, err, zstd.ErrWindowSizeExceeded)
		} else {
			require.NoError(t, err)
			require.Equal(t, want, actual)
		}
		require.NoError(t, resp.Body.Close())
	}
}
