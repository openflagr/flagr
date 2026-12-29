package handler

import (
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/openflagr/flagr/pkg/config"
)

// Built-in context key constants.
// @ prefix is used because the conditions library explicitly supports it as a
// variable prefix character, providing namespace isolation from client context.
const (
	BuiltInKeyTs        = "@ts"
	BuiltInKeyTsHour    = "@ts_hour"
	BuiltInKeyTsWeekday = "@ts_weekday"
	BuiltInKeyTsMonth   = "@ts_month"
)

// httpHeaderPrefix is the prefix used for HTTP header context keys.
const httpHeaderPrefix = "@http_"

// InjectBuiltInContext enriches entityContext with server-side and HTTP request
// metadata. Core keys (@ts, @ts_hour, @ts_weekday, @ts_month) are always injected
// when enabled. HTTP headers matching the configured lists are injected as
// @http_* keys.
// Server-injected keys (@ts_* and @http_*) overwrite any client-provided values.
func InjectBuiltInContext(entityContext any, r *http.Request) any {
	if !config.Config.InjectedContextEnabled {
		return entityContext
	}

	ctx, ok := entityContext.(map[string]any)
	if !ok {
		ctx = make(map[string]any)
	}

	now := time.Now().UTC()
	// All values are float64 to survive JSON round-tripping (int64 → float64).
	ctx[BuiltInKeyTs] = float64(now.Unix())
	ctx[BuiltInKeyTsHour] = float64(now.Hour())
	ctx[BuiltInKeyTsWeekday] = float64(now.Weekday())
	ctx[BuiltInKeyTsMonth] = float64(now.Month())

	if r != nil {
		injectHTTPHeaders(ctx, r)
	}

	return ctx
}

// injectHTTPHeaders injects matching HTTP headers as @http_* context keys.
func injectHTTPHeaders(ctx map[string]any, r *http.Request) {
	m := getHeaderMatcher()
	if len(m.contextKeyByHeader) == 0 && len(m.prefixes) == 0 {
		return
	}

	// Check Host separately (it's in r.Host, not r.Header)
	if key, ok := m.contextKeyByHeader["host"]; ok && r.Host != "" {
		ctx[key] = r.Host
	}

	for name, values := range r.Header {
		if len(values) == 0 || (len(values) == 1 && values[0] == "") {
			continue
		}

		lower := strings.ToLower(name)
		key, matched := m.contextKeyByHeader[lower]
		if !matched {
			for _, prefix := range m.prefixes {
				if strings.HasPrefix(lower, prefix) {
					key = httpHeaderPrefix + strings.ReplaceAll(lower, "-", "_")
					matched = true
					break
				}
			}
		}
		if !matched {
			continue
		}

		if len(values) == 1 {
			ctx[key] = values[0]
		} else {
			ctx[key] = strings.Join(values, ", ")
		}
	}
}

type headerMatcher struct {
	contextKeyByHeader map[string]string // lowercased header name -> "@http_<underscored>"
	prefixes           []string          // lowercased prefixes
}

var (
	headerMatchOnce   sync.Once
	cachedHeaderMatch *headerMatcher
)

// getHeaderMatcher returns the cached, normalized header matcher.
func getHeaderMatcher() *headerMatcher {
	headerMatchOnce.Do(func() {
		exactHeaders := config.Config.InjectedContextHTTPHeaders
		prefixes := config.Config.InjectedContextHTTPHeaderPrefixes

		m := &headerMatcher{
			contextKeyByHeader: make(map[string]string, len(exactHeaders)),
			prefixes:           make([]string, 0, len(prefixes)),
		}
		for _, h := range exactHeaders {
			if trimmed := strings.TrimSpace(h); trimmed != "" {
				lower := strings.ToLower(trimmed)
				m.contextKeyByHeader[lower] = httpHeaderPrefix + strings.ReplaceAll(lower, "-", "_")
			}
		}
		for _, p := range prefixes {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				m.prefixes = append(m.prefixes, strings.ToLower(trimmed))
			}
		}
		cachedHeaderMatch = m
	})
	return cachedHeaderMatch
}

// ResetHeaderMatchCache resets the cached header match sets.
// Use only in tests that change config values between calls.
func ResetHeaderMatchCache() {
	headerMatchOnce = sync.Once{}
	cachedHeaderMatch = nil
}
