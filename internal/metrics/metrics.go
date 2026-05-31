// Package metrics defines all Prometheus counters and gauges for the TFEP gateway.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	MessagesReceived = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tfep_messages_received_total",
		Help: "Total inbound messages accepted, by trust tier and message type.",
	}, []string{"tier", "type"})

	MessagesRejected = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tfep_messages_rejected_total",
		Help: "Total inbound messages rejected, by reason.",
	}, []string{"reason"})

	QueueDepth = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "tfep_queue_depth",
		Help: "Current number of stored messages by trust tier.",
	}, []string{"tier"})

	IdentityCacheHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "tfep_identity_cache_hits_total",
		Help: "Identity resolver cache hits.",
	})

	IdentityCacheMisses = promauto.NewCounter(prometheus.CounterOpts{
		Name: "tfep_identity_cache_misses_total",
		Help: "Identity resolver cache misses (DNS + DID fetches).",
	})

	OutboundRelay = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tfep_outbound_relay_total",
		Help: "Outbound SMTP relay attempts, by result.",
	}, []string{"result"})

	RateLimitRejections = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "tfep_rate_limit_rejections_total",
		Help: "Connections or messages rejected by the rate limiter, by type.",
	}, []string{"type"})

	PermitsIssued = promauto.NewCounter(prometheus.CounterOpts{
		Name: "tfep_permits_issued_total",
		Help: "Send permits issued.",
	})

	PermitsRevoked = promauto.NewCounter(prometheus.CounterOpts{
		Name: "tfep_permits_revoked_total",
		Help: "Send permits revoked.",
	})
)

// Rejection reason constants.
const (
	ReasonNoPermit        = "no_permit"
	ReasonForgedSignature = "forged_sig"
	ReasonExpiredPoW      = "expired_pow"
	ReasonReplay          = "replay"
	ReasonRateLimit       = "rate_limit"
	ReasonInvalidEnvelope = "invalid_envelope"
)
