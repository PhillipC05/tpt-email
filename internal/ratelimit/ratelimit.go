// Package ratelimit provides per-IP and per-sender-DID rate limiting for the
// TFEP inbound SMTP server.
package ratelimit

import (
	"net"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// Limiter tracks token-bucket limiters for individual clients.
type Limiter struct {
	mu      sync.Mutex
	clients map[string]*client

	// Configuration.
	connRate  rate.Limit // connections per second
	connBurst int
	msgRate   rate.Limit // messages per second
	msgBurst  int

	// Temporary blocks: IP → unblock time.
	blocked map[string]time.Time
}

type client struct {
	conn *rate.Limiter
	msg  *rate.Limiter
	seen time.Time
}

// New creates a Limiter.
// connectionsPerMinute: max new connections per IP per minute.
// messagesPerHour: max messages per sender DID per hour.
func New(connectionsPerMinute, messagesPerHour int) *Limiter {
	l := &Limiter{
		clients:   make(map[string]*client),
		blocked:   make(map[string]time.Time),
		connRate:  rate.Limit(float64(connectionsPerMinute) / 60.0),
		connBurst: connectionsPerMinute,
		msgRate:   rate.Limit(float64(messagesPerHour) / 3600.0),
		msgBurst:  messagesPerHour / 10,
	}
	go l.cleanup()
	return l
}

// AllowConnection returns true if the IP is allowed to open a new connection.
func (l *Limiter) AllowConnection(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if t, blocked := l.blocked[ip]; blocked {
		if time.Now().Before(t) {
			return false
		}
		delete(l.blocked, ip)
	}

	c := l.getOrCreate(ip)
	if !c.conn.Allow() {
		// Exceeded 3× burst → temporary block for 1 hour.
		if c.conn.Tokens() < -float64(l.connBurst)*2 {
			l.blocked[ip] = time.Now().Add(time.Hour)
		}
		return false
	}
	return true
}

// AllowMessage returns true if the sender DID is within its message quota.
func (l *Limiter) AllowMessage(senderKey string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	if t, blocked := l.blocked[senderKey]; blocked {
		if time.Now().Before(t) {
			return false
		}
		delete(l.blocked, senderKey)
	}

	c := l.getOrCreate(senderKey)
	if !c.msg.Allow() {
		if c.msg.Tokens() < -float64(l.msgBurst)*2 {
			l.blocked[senderKey] = time.Now().Add(time.Hour)
		}
		return false
	}
	return true
}

func (l *Limiter) getOrCreate(key string) *client {
	c, ok := l.clients[key]
	if !ok {
		c = &client{
			conn: rate.NewLimiter(l.connRate, l.connBurst),
			msg:  rate.NewLimiter(l.msgRate, l.msgBurst),
		}
		l.clients[key] = c
	}
	c.seen = time.Now()
	return c
}

// cleanup removes stale entries every 10 minutes.
func (l *Limiter) cleanup() {
	ticker := time.NewTicker(10 * time.Minute)
	for range ticker.C {
		l.mu.Lock()
		cutoff := time.Now().Add(-1 * time.Hour)
		for k, c := range l.clients {
			if c.seen.Before(cutoff) {
				delete(l.clients, k)
			}
		}
		now := time.Now()
		for k, t := range l.blocked {
			if now.After(t) {
				delete(l.blocked, k)
			}
		}
		l.mu.Unlock()
	}
}

// IPFromAddr extracts the IP string from a net.Addr (strips port).
func IPFromAddr(addr net.Addr) string {
	if addr == nil {
		return "unknown"
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}
