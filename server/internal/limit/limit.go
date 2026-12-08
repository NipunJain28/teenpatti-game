// Package limit caps how often one key (an IP or an email) may hit an endpoint.
package limit

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Limiter allows n hits per key in each window; it lives in memory, which is fine for one server.
type Limiter struct {
	n   int
	per time.Duration

	mu    sync.Mutex
	hits  map[string]*window
	swept time.Time
}

type window struct {
	start time.Time
	count int
}

func New(n int, per time.Duration) *Limiter {
	return &Limiter{n: n, per: per, hits: map[string]*window{}}
}

// Allow counts one hit for key and reports whether it is within the limit.
func (l *Limiter) Allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.swept) > l.per {
		for k, w := range l.hits {
			if now.Sub(w.start) >= l.per {
				delete(l.hits, k)
			}
		}

		l.swept = now
	}

	w := l.hits[key]
	if w == nil || now.Sub(w.start) >= l.per {
		w = &window{start: now}
		l.hits[key] = w
	}

	w.count++

	return w.count <= l.n
}

// ClientIP is the caller's address. header names a client-IP header our host's edge sets and
// overwrites (e.g. CF-Connecting-IP on Render); behind our own proxy (Caddy) it is the last X-Forwarded-For hop.
func ClientIP(r *http.Request, header string, behindProxy bool) string {
	if header != "" {
		if ip := strings.TrimSpace(r.Header.Get(header)); ip != "" {
			return ip
		}
	}

	if behindProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return host
}

// Middleware rejects requests under prefix once an IP goes over the limit.
func Middleware(prefix string, l *Limiter, header string, behindProxy bool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, prefix) && !l.Allow(ClientIP(r, header, behindProxy), time.Now()) {
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Retry-After", "60")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(`{"error":{"message":"too many attempts, try again in a minute"}}`))

				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
