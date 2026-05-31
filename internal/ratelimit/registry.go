package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// RegistryLimiter provides per-IP rate limiting for registry HTTP endpoints.
// It uses separate limiters for registration (strict) and search (lenient).
type RegistryLimiter struct {
	mu       sync.Mutex
	regs     map[string]*rate.Limiter // registration attempts per IP
	searches map[string]*rate.Limiter // search requests per IP
	seen     map[string]time.Time
}

// NewRegistryLimiter creates a RegistryLimiter with sensible defaults:
//   - 5 registration attempts per hour per IP
//   - 60 search requests per minute per IP
func NewRegistryLimiter() *RegistryLimiter {
	r := &RegistryLimiter{
		regs:     make(map[string]*rate.Limiter),
		searches: make(map[string]*rate.Limiter),
		seen:     make(map[string]time.Time),
	}
	go r.cleanup()
	return r
}

// AllowRegister returns true if the IP is within the registration rate limit.
func (r *RegistryLimiter) AllowRegister(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.getLimiter(r.regs, ip, rate.Every(time.Hour/5), 5)
	return l.Allow()
}

// AllowSearch returns true if the IP is within the search rate limit.
func (r *RegistryLimiter) AllowSearch(ip string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.getLimiter(r.searches, ip, rate.Every(time.Minute/60), 60)
	return l.Allow()
}

func (r *RegistryLimiter) getLimiter(m map[string]*rate.Limiter, ip string, lim rate.Limit, burst int) *rate.Limiter {
	l, ok := m[ip]
	if !ok {
		l = rate.NewLimiter(lim, burst)
		m[ip] = l
	}
	r.seen[ip] = time.Now()
	return l
}

func (r *RegistryLimiter) cleanup() {
	ticker := time.NewTicker(15 * time.Minute)
	for range ticker.C {
		r.mu.Lock()
		cutoff := time.Now().Add(-2 * time.Hour)
		for ip, t := range r.seen {
			if t.Before(cutoff) {
				delete(r.regs, ip)
				delete(r.searches, ip)
				delete(r.seen, ip)
			}
		}
		r.mu.Unlock()
	}
}
