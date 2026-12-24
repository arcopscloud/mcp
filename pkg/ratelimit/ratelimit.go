package ratelimit

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/arcopscloud/arcops-mcp/pkg/authctx"
)

type bucket struct {
	tokens   float64
	lastSeen time.Time
}

// Limiter is a lightweight in-memory token-bucket ingress guard keyed by
// sha256(X-API-Key) or client IP. Real per-plan limits are enforced by gateway.
type Limiter struct {
	mu          sync.Mutex
	buckets     map[string]*bucket
	rps         float64
	burst       float64
	maxEntries  int
	lastCleanup time.Time
}

// New creates an ingress Limiter with sustained rps and burst capacity.
func New(rps, burst float64) *Limiter {
	if rps <= 0 {
		rps = 60
	}
	if burst <= 0 {
		burst = 120
	}
	return &Limiter{
		buckets:     make(map[string]*bucket),
		rps:         rps,
		burst:       burst,
		maxEntries:  20000,
		lastCleanup: time.Now(),
	}
}

func clientKey(r *http.Request) string {
	if apiKey := authctx.ExtractAPIKey(r.Header); apiKey != "" {
		sum := sha256.Sum256([]byte(apiKey))
		return "k:" + hex.EncodeToString(sum[:8])
	}
	if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
		return "ip:" + cfIP
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		if i := strings.IndexByte(xff, ','); i > 0 {
			return "ip:" + strings.TrimSpace(xff[:i])
		}
		return "ip:" + xff
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return "ip:" + r.RemoteAddr
	}
	return "ip:" + host
}

// Allow consumes one token for the given key.
func (l *Limiter) Allow(key string) bool {
	now := time.Now()
	l.mu.Lock()
	defer l.mu.Unlock()

	if now.Sub(l.lastCleanup) > 2*time.Minute || len(l.buckets) > l.maxEntries {
		for k, b := range l.buckets {
			if now.Sub(b.lastSeen) > 5*time.Minute {
				delete(l.buckets, k)
			}
		}
		l.lastCleanup = now
	}

	b, ok := l.buckets[key]
	if !ok {
		l.buckets[key] = &bucket{tokens: l.burst - 1, lastSeen: now}
		return true
	}

	elapsed := now.Sub(b.lastSeen).Seconds()
	b.tokens += elapsed * l.rps
	if b.tokens > l.burst {
		b.tokens = l.burst
	}
	b.lastSeen = now

	if b.tokens < 1 {
		return false
	}
	b.tokens--
	return true
}

// Middleware enforces the ingress rate limit and caps request body size.
func (l *Limiter) Middleware(maxBodyBytes int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !l.Allow(clientKey(r)) {
			w.Header().Set("Retry-After", "1")
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"MCP ingress rate limit exceeded; retry shortly"}`))
			return
		}
		if maxBodyBytes > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}
		next.ServeHTTP(w, r)
	})
}

