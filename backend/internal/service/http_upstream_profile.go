package service

import (
	"context"
	"net/http"
)

// HTTPUpstreamProfile marks HTTP upstream requests that need provider-specific
// transport policy.
type HTTPUpstreamProfile string

const (
	HTTPUpstreamProfileDefault       HTTPUpstreamProfile = ""
	HTTPUpstreamProfileOpenAI        HTTPUpstreamProfile = "openai"
	HTTPUpstreamProfileOpenAIImages  HTTPUpstreamProfile = "openai_images"
	HTTPUpstreamProfileOpenAIHarvest HTTPUpstreamProfile = "openai_harvest"
	HTTPUpstreamProfileGrok          HTTPUpstreamProfile = "grok"
	HTTPUpstreamProfileLongStream    HTTPUpstreamProfile = "long_stream"
)

type httpUpstreamProfileContextKey struct{}
type httpUpstreamDisableRedirectsContextKey struct{}
type httpUpstreamAllowRedirectsContextKey struct{}
type httpUpstreamPublicHostsOnlyContextKey struct{}
type httpUpstreamContentDownloadContextKey struct{}

// HTTPUpstreamContentDownloadPolicy selects the isolated content downloader.
// InitialRelay applies the existing operator-configured URL policy to the first
// request only. Redirects and signed CDN URLs always require public addresses.
type HTTPUpstreamContentDownloadPolicy struct {
	InitialRelay bool
	Headers      http.Header
}

// WithHTTPUpstreamContentDownload captures download headers before account
// overrides. Only these explicit headers may survive an origin change.
func WithHTTPUpstreamContentDownload(ctx context.Context, initialRelay bool, headers http.Header) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	safeHeaders := make(http.Header)
	for _, name := range []string{"Accept", "Range"} {
		if values := headers.Values(name); len(values) > 0 {
			safeHeaders[name] = append([]string(nil), values...)
		}
	}
	return context.WithValue(ctx, httpUpstreamContentDownloadContextKey{}, HTTPUpstreamContentDownloadPolicy{
		InitialRelay: initialRelay, Headers: safeHeaders,
	})
}

func HTTPUpstreamContentDownloadFromContext(ctx context.Context) (HTTPUpstreamContentDownloadPolicy, bool) {
	if ctx == nil {
		return HTTPUpstreamContentDownloadPolicy{}, false
	}
	policy, ok := ctx.Value(httpUpstreamContentDownloadContextKey{}).(HTTPUpstreamContentDownloadPolicy)
	policy.Headers = policy.Headers.Clone()
	return policy, ok
}

// WithHTTPUpstreamProfile injects an upstream transport profile into ctx.
func WithHTTPUpstreamProfile(ctx context.Context, profile HTTPUpstreamProfile) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if profile == HTTPUpstreamProfileDefault {
		return ctx
	}
	return context.WithValue(ctx, httpUpstreamProfileContextKey{}, profile)
}

// HTTPUpstreamProfileFromContext resolves the upstream transport profile from ctx.
func HTTPUpstreamProfileFromContext(ctx context.Context) HTTPUpstreamProfile {
	if ctx == nil {
		return HTTPUpstreamProfileDefault
	}
	profile, ok := ctx.Value(httpUpstreamProfileContextKey{}).(HTTPUpstreamProfile)
	if !ok {
		return HTTPUpstreamProfileDefault
	}
	switch profile {
	case HTTPUpstreamProfileOpenAI, HTTPUpstreamProfileOpenAIImages, HTTPUpstreamProfileOpenAIHarvest, HTTPUpstreamProfileGrok, HTTPUpstreamProfileLongStream:
		return profile
	default:
		return HTTPUpstreamProfileDefault
	}
}

// WithHTTPUpstreamRedirectsDisabled prevents credential-bearing probes from
// following redirects through the shared upstream client.
func WithHTTPUpstreamRedirectsDisabled(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamDisableRedirectsContextKey{}, true)
}

func HTTPUpstreamRedirectsDisabled(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamDisableRedirectsContextKey{}) == true
}

// WithHTTPUpstreamRedirectsAllowed opts into guarded redirects. Shared provider
// requests refuse redirects by default; an explicit disable always wins.
func WithHTTPUpstreamRedirectsAllowed(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamAllowRedirectsContextKey{}, true)
}

func HTTPUpstreamRedirectsAllowed(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamAllowRedirectsContextKey{}) == true
}

// WithHTTPUpstreamPublicHostsOnly marks a request whose destination, and every
// redirect hop after it, must resolve to a public address. The shared upstream
// client enforces it regardless of the security.url_allowlist configuration;
// use it for fetches whose URL comes from an untrusted upstream response.
func WithHTTPUpstreamPublicHostsOnly(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, httpUpstreamPublicHostsOnlyContextKey{}, true)
}

func HTTPUpstreamPublicHostsOnly(ctx context.Context) bool {
	return ctx != nil && ctx.Value(httpUpstreamPublicHostsOnlyContextKey{}) == true
}
