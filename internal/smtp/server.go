// Package smtp implements the TFEP SMTP inbound server and outbound relay.
package smtp

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/emersion/go-message/mail"
	gosmtp "github.com/emersion/go-smtp"
	"github.com/google/uuid"
	"github.com/tfep/tfep-gateway/internal/identity"
	"github.com/tfep/tfep-gateway/internal/metrics"
	"github.com/tfep/tfep-gateway/internal/ratelimit"
	"github.com/tfep/tfep-gateway/internal/store"
	"github.com/tfep/tfep-gateway/internal/trust"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

// ServerConfig configures the inbound SMTP server.
type ServerConfig struct {
	ListenAddr     string
	SubmissionAddr string
	Domain         string
	MaxMsgBytes    int64
	TLSConfig      *tls.Config    // nil = no TLS
	MaxMessageAge  time.Duration  // replay prevention window
	ClockSkew      time.Duration  // future-timestamp tolerance
	PowDifficulty  int
}

// Dependencies wires the server to the rest of the gateway.
type Dependencies struct {
	Resolver *identity.Resolver
	Store    *store.Store
	Limiter  *ratelimit.Limiter
}

// NewServer creates the MTA inbound server (port 25, opportunistic TLS).
func NewServer(cfg ServerConfig, deps Dependencies) *gosmtp.Server {
	return newGoSMTP(cfg, deps, false)
}

// NewSubmissionServer creates the submission server (port 587, STARTTLS).
func NewSubmissionServer(cfg ServerConfig, deps Dependencies) *gosmtp.Server {
	s := newGoSMTP(cfg, deps, true)
	s.Addr = cfg.SubmissionAddr
	return s
}

func newGoSMTP(cfg ServerConfig, deps Dependencies, requireTLS bool) *gosmtp.Server {
	be := &backend{cfg: cfg, deps: deps}
	s := gosmtp.NewServer(be)
	s.Addr = cfg.ListenAddr
	s.Domain = cfg.Domain
	s.ReadTimeout = 30 * time.Second
	s.WriteTimeout = 30 * time.Second
	s.MaxMessageBytes = cfg.MaxMsgBytes
	if cfg.TLSConfig != nil {
		s.TLSConfig = cfg.TLSConfig
	}
	if requireTLS && cfg.TLSConfig != nil {
		s.AllowInsecureAuth = false
	} else {
		s.AllowInsecureAuth = true // MTA port: allow plain for legacy compatibility
	}
	return s
}

// --- go-smtp backend ---

type backend struct {
	cfg  ServerConfig
	deps Dependencies
}

func (b *backend) NewSession(c *gosmtp.Conn) (gosmtp.Session, error) {
	ip := ratelimit.IPFromAddr(c.Conn().RemoteAddr())
	if b.deps.Limiter != nil && !b.deps.Limiter.AllowConnection(ip) {
		metrics.RateLimitRejections.WithLabelValues("connection").Inc()
		slog.Warn("connection rate limit exceeded", "ip", ip)
		return nil, &gosmtp.SMTPError{Code: 421, EnhancedCode: gosmtp.EnhancedCode{4, 4, 5},
			Message: "too many connections from your IP"}
	}
	return &session{be: b, remoteIP: ip}, nil
}

type session struct {
	be       *backend
	remoteIP string
	from     string
	to       []string
}

func (s *session) AuthPlain(username, password string) error { return nil }

func (s *session) Mail(from string, _ *gosmtp.MailOptions) error {
	s.from = from
	return nil
}

func (s *session) Rcpt(to string, _ *gosmtp.RcptOptions) error {
	s.to = append(s.to, to)
	return nil
}

func (s *session) Data(r io.Reader) error {
	raw, err := io.ReadAll(r)
	if err != nil {
		return fmt.Errorf("read message: %w", err)
	}
	return s.process(raw)
}

func (s *session) Reset() { s.from = ""; s.to = nil }
func (s *session) Logout() error { return nil }

// process runs the full inbound trust pipeline for one message.
func (s *session) process(raw []byte) error {
	ctx := context.Background()
	cfg := s.be.cfg

	// Parse RFC 5322 headers.
	mr, err := mail.CreateReader(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("parse message: %w", err)
	}
	header := mr.Header

	fromAddrs, _ := header.AddressList("From")
	displayName := ""
	senderAddr := s.from
	if len(fromAddrs) > 0 {
		displayName = fromAddrs[0].Name
		if fromAddrs[0].Address != "" {
			senderAddr = fromAddrs[0].Address
		}
	}
	senderDomain := domainOf(senderAddr)

	// Rate limit per sender domain/IP.
	senderKey := senderDomain
	if senderKey == "" {
		senderKey = s.remoteIP
	}
	if s.be.deps.Limiter != nil && !s.be.deps.Limiter.AllowMessage(senderKey) {
		metrics.RateLimitRejections.WithLabelValues("message").Inc()
		metrics.MessagesRejected.WithLabelValues(metrics.ReasonRateLimit).Inc()
		return &gosmtp.SMTPError{Code: 451, EnhancedCode: gosmtp.EnhancedCode{4, 4, 5},
			Message: "message rate limit exceeded, try again later"}
	}

	// Resolve TFEP capability.
	var cap *identity.Capability
	if hit, _ := s.be.deps.Resolver.LookupCapabilityCached(senderDomain); hit != nil {
		cap = hit
		metrics.IdentityCacheHits.Inc()
	} else {
		cap, _ = s.be.deps.Resolver.LookupCapability(ctx, senderDomain)
		metrics.IdentityCacheMisses.Inc()
	}

	// Extract and verify TFEP envelope + signature.
	var envelope *tfep.Envelope
	var sigValid bool
	var permitToken string

	if tfepJSON := extractTFEPEnvelope(raw); tfepJSON != "" {
		var env tfep.Envelope
		if jsonErr := json.Unmarshal([]byte(tfepJSON), &env); jsonErr == nil {
			envelope = &env
			permitToken = env.PermitToken
		}

		// A3: Replay attack prevention — check timestamp freshness.
		if envelope != nil {
			age := time.Since(envelope.Timestamp)
			futureSkew := envelope.Timestamp.Sub(time.Now())
			if cfg.MaxMessageAge > 0 && age > cfg.MaxMessageAge {
				metrics.MessagesRejected.WithLabelValues(metrics.ReasonReplay).Inc()
				return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 9},
					Message: fmt.Sprintf("message timestamp too old (%s)", age.Round(time.Second))}
			}
			if cfg.ClockSkew > 0 && futureSkew > cfg.ClockSkew {
				metrics.MessagesRejected.WithLabelValues(metrics.ReasonReplay).Inc()
				return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 9},
					Message: "message timestamp is too far in the future"}
			}
		}

		if cap != nil && envelope != nil {
			pub, keyErr := identity.Ed25519PublicKeyFromCapability(cap)
			if keyErr == nil {
				sigB64 := extractTFEPProof(raw)
				if sigB64 != "" {
					msg := tfep.SignedMessage{Envelope: *envelope, Signature: sigB64}
					sigValid, _ = tfep.Verify(msg, pub)
					if !sigValid {
						metrics.MessagesRejected.WithLabelValues(metrics.ReasonForgedSignature).Inc()
						return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 7},
							Message: "TFEP signature verification failed"}
					}
				}
			}
		}
	}

	// SMTP-only auth signals from Authentication-Results header.
	authResults := header.Get("Authentication-Results")
	hasDKIM := strings.Contains(authResults, "dkim=pass")
	hasSPF := strings.Contains(authResults, "spf=pass")
	hasDMARC := strings.Contains(authResults, "dmarc=pass")

	// Assign trust tier.
	sender := trust.SenderInfo{
		Domain:     senderDomain,
		Capability: cap,
		SigValid:   sigValid,
		HasDKIM:    hasDKIM,
		HasSPF:     hasSPF,
		HasDMARC:   hasDMARC,
	}
	tier := trust.AssignTier(sender)

	// Display-name spoof detection.
	spoofWarning := false
	senderDID := ""
	if envelope != nil {
		senderDID = envelope.SenderDID
	} else if cap != nil {
		senderDID = cap.DID
	}
	if senderDID != "" && displayName != "" && trust.IsSpoofedDisplayName(displayName, senderDID) {
		spoofWarning = true
		tier = trust.TierUnknown
		slog.Warn("display-name spoof detected",
			"display_name", displayName, "sender_did", senderDID, "remote_ip", s.remoteIP)
	}

	// Message-type enforcement.
	msgType := tfep.TypePersonal
	relToken := ""
	if envelope != nil {
		msgType = envelope.MessageType
		relToken = envelope.PermitToken
	}
	if ruleErr := trust.MessageTypeRule(msgType, permitToken, relToken); ruleErr != nil {
		switch ruleErr {
		case trust.ErrNoPermit:
			metrics.MessagesRejected.WithLabelValues(metrics.ReasonNoPermit).Inc()
			return &gosmtp.SMTPError{Code: 554, EnhancedCode: gosmtp.EnhancedCode{5, 7, 1},
				Message: "marketing message requires an opt-in permit"}
		case trust.ErrNoRelationshipToken:
			tier = trust.TierUnknown
		}
	}

	// PoW check.
	if cfg.PowDifficulty > 0 && envelope != nil && envelope.PowProof != "" {
		if err := tfep.VerifyPow(envelope.PowProof, cfg.PowDifficulty, 10*time.Minute); err != nil {
			metrics.MessagesRejected.WithLabelValues(metrics.ReasonExpiredPoW).Inc()
			return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 9},
				Message: fmt.Sprintf("invalid proof-of-work: %v", err)}
		}
	} else if cfg.PowDifficulty > 0 && envelope != nil && envelope.PowProof == "" {
		metrics.MessagesRejected.WithLabelValues(metrics.ReasonExpiredPoW).Inc()
		return &gosmtp.SMTPError{Code: 550, EnhancedCode: gosmtp.EnhancedCode{5, 7, 9},
			Message: fmt.Sprintf("proof-of-work required (difficulty %d)", cfg.PowDifficulty)}
	}

	// Store the message.
	subject := header.Get("Subject")
	recipientDID := ""
	if envelope != nil {
		recipientDID = envelope.RecipientDID
	}
	threadID := ""
	msgID := uuid.New().String()
	if envelope != nil {
		if envelope.ThreadID != "" {
			threadID = envelope.ThreadID
		}
		if envelope.MessageID != "" {
			msgID = envelope.MessageID
		}
	}
	if threadID == "" {
		threadID = msgID
	}
	envelopeJSON := ""
	if envelope != nil {
		if b, err := json.Marshal(envelope); err == nil {
			envelopeJSON = string(b)
		}
	}

	msg := store.Message{
		ID:           msgID,
		ThreadID:     threadID,
		MessageType:  string(msgType),
		Tier:         tier.String(),
		SenderDID:    senderDID,
		SenderDomain: senderDomain,
		RecipientDID: recipientDID,
		Subject:      subject,
		RawMIME:      raw,
		TFEPEnvelope: envelopeJSON,
		SpoofWarning: spoofWarning,
		ReceivedAt:   time.Now().UTC(),
	}
	if err := s.be.deps.Store.InsertMessage(ctx, msg); err != nil {
		slog.Error("store message", "message_id", msgID, "err", err)
	}

	metrics.MessagesReceived.WithLabelValues(tier.String(), string(msgType)).Inc()
	slog.Info("message accepted",
		"message_id", msgID,
		"tier", tier.String(),
		"type", string(msgType),
		"sender_did", senderDID,
		"spoof_warning", spoofWarning,
	)
	return nil
}

// domainOf extracts the domain from an email address.
func domainOf(addr string) string {
	at := strings.LastIndex(addr, "@")
	if at < 0 {
		return addr
	}
	return addr[at+1:]
}

func extractTFEPEnvelope(raw []byte) string {
	marker := []byte("application/tfep+json")
	idx := bytes.Index(raw, marker)
	if idx < 0 {
		return ""
	}
	rest := raw[idx:]
	sep := bytes.Index(rest, []byte("\r\n\r\n"))
	if sep < 0 {
		sep = bytes.Index(rest, []byte("\n\n"))
	}
	if sep < 0 {
		return ""
	}
	body := rest[sep+4:]
	end := bytes.Index(body, []byte("\r\n--"))
	if end < 0 {
		end = bytes.Index(body, []byte("\n--"))
	}
	if end > 0 {
		body = body[:end]
	}
	return strings.TrimSpace(string(body))
}

func extractTFEPProof(raw []byte) string {
	prefix := []byte("X-TFEP-Proof: ")
	idx := bytes.Index(raw, prefix)
	if idx < 0 {
		return ""
	}
	rest := raw[idx+len(prefix):]
	end := bytes.IndexByte(rest, '\n')
	if end < 0 {
		return string(bytes.TrimSpace(rest))
	}
	return string(bytes.TrimSpace(rest[:end]))
}
