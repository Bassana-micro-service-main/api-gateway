package proxy

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"api-gateway/internal/config"

	"github.com/sony/gobreaker/v2"
)

type Provider func() (*config.App, int64)

type backend struct {
	target  string
	breaker *gobreaker.CircuitBreaker[any]
	handler http.Handler
}

type routeProxy struct {
	prefix   string
	next     uint64
	backends []backend
}

type Proxy struct {
	provider Provider
	mu       sync.RWMutex
	version  int64
	routes   []routeProxy
}

func New(provider Provider) *Proxy {
	return &Proxy{provider: provider}
}

func (p *Proxy) syncFromProvider() {
	app, version := p.provider()
	p.mu.RLock()
	if p.version == version {
		p.mu.RUnlock()
		return
	}
	p.mu.RUnlock()

	newRoutes := buildRoutes(app.Routes, app.DefaultTimeout)
	p.mu.Lock()
	p.routes = newRoutes
	p.version = version
	p.mu.Unlock()
}

func buildRoutes(routes []config.Route, defaultTimeout time.Duration) []routeProxy {
	sorted := append([]config.Route(nil), routes...)
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i].Prefix) > len(sorted[j].Prefix)
	})

	out := make([]routeProxy, 0, len(sorted))
	for i := range sorted {
		rt := sorted[i]
		rp := routeProxy{
			prefix:   rt.Prefix,
			backends: make([]backend, 0, len(rt.Upstreams)),
		}
		for _, upstream := range rt.Upstreams {
			timeout := rt.Timeout
			if timeout == 0 {
				timeout = defaultTimeout
			}
			b := backend{
				target: upstream.String(),
				breaker: gobreaker.NewCircuitBreaker[any](gobreaker.Settings{
					Name:        rt.Prefix + ":" + upstream.String(),
					MaxRequests: 3,
					Interval:    30 * time.Second,
					Timeout:     20 * time.Second,
					ReadyToTrip: func(counts gobreaker.Counts) bool {
						return counts.ConsecutiveFailures >= 5
					},
				}),
			}
			b.handler = newReverseProxy(upstream, timeout)
			rp.backends = append(rp.backends, b)
		}
		out = append(out, rp)
	}
	return out
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.syncFromProvider()

	p.mu.RLock()
	routes := p.routes
	p.mu.RUnlock()

	path := r.URL.Path
	for i := range routes {
		rt := &routes[i]
		if !matchesPrefix(path, rt.prefix) {
			continue
		}
		if rt.serveRoundRobin(w, r) {
			return
		}
		http.Error(w, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}

	http.NotFound(w, r)
}

func (rp *routeProxy) serveRoundRobin(w http.ResponseWriter, r *http.Request) bool {
	total := len(rp.backends)
	if total == 0 {
		return false
	}
	start := int(atomic.AddUint64(&rp.next, 1) % uint64(total))
	for i := 0; i < total; i++ {
		idx := (start + i) % total
		b := rp.backends[idx]
		executed, err := b.breaker.Execute(func() (any, error) {
			b.handler.ServeHTTP(w, r)
			return nil, nil
		})
		_ = executed
		if err == nil {
			return true
		}
		if !errors.Is(err, gobreaker.ErrOpenState) && !errors.Is(err, gobreaker.ErrTooManyRequests) {
			return true
		}
	}
	return false
}

func newReverseProxy(target *url.URL, timeout time.Duration) http.Handler {
	prx := httputil.NewSingleHostReverseProxy(target)
	if timeout > 0 {
		prx.Transport = &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: timeout,
		}
	}

	prx.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		if errors.Is(err, context.DeadlineExceeded) {
			http.Error(w, http.StatusText(http.StatusGatewayTimeout), http.StatusGatewayTimeout)
		} else {
			http.Error(w, http.StatusText(http.StatusBadGateway), http.StatusBadGateway)
		}
		slog.Error("proxy", "err", err, "upstream", target.String(), "path", r.URL.Path)
	}
	return prx
}

func matchesPrefix(path, prefix string) bool {
	if !strings.HasPrefix(path, prefix) {
		return false
	}
	return len(path) == len(prefix) || path[len(prefix)] == '/'
}
