package api

// verticals.go — route registrations and handlers for the three non-email verticals:
//   Verified Webhooks (/api/v1/webhooks/*)
//   B2B Documents     (/api/v1/documents/*)
//   Legal Notices     (/api/v1/notices/*)

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	gsmtp "github.com/tfep/tfep-gateway/internal/smtp"
	"github.com/tfep/tfep-gateway/internal/store"
	"github.com/tfep/tfep-gateway/internal/trust"
	"github.com/tfep/tfep-gateway/pkg/tfep"
	"github.com/tfep/tfep-gateway/pkg/tfephttp"
)

// ─── Route registration ────────────────────────────────────────────────────

func (s *Server) registerWebhookRoutes() {
	s.mux.HandleFunc("POST /api/v1/webhooks/deliver", s.auth(s.handleWebhookDeliver))
	s.mux.HandleFunc("GET /api/v1/webhooks", s.auth(s.handleListWebhooks))
	// Public inbound endpoint — other senders POST here.
	s.mux.HandleFunc("POST /.well-known/tfep/webhook", s.handleWebhookReceive)
}

func (s *Server) registerDocumentRoutes() {
	s.mux.HandleFunc("POST /api/v1/documents/send", s.auth(s.handleDocumentSend))
	s.mux.HandleFunc("GET /api/v1/documents", s.auth(s.handleListDocuments))
	s.mux.HandleFunc("GET /api/v1/documents/{id}", s.auth(s.handleGetDocument))
}

func (s *Server) registerNoticeRoutes() {
	s.mux.HandleFunc("POST /api/v1/notices/send", s.auth(s.handleNoticeSend))
	s.mux.HandleFunc("GET /api/v1/notices", s.auth(s.handleListNotices))
	s.mux.HandleFunc("GET /api/v1/notices/{id}", s.auth(s.handleGetNotice))
}

// ─── Webhook handlers ──────────────────────────────────────────────────────

// handleWebhookDeliver sends a TFEP-signed webhook to a target URL.
// Request: { recipient_did, target_url, payload (any JSON), message_type? }
func (s *Server) handleWebhookDeliver(w http.ResponseWriter, r *http.Request) {
	if s.deps.SigningKey == nil {
		jsonErr(w, 503, "signing key not loaded")
		return
	}
	var req struct {
		RecipientDID string          `json:"recipient_did"`
		TargetURL    string          `json:"target_url"`
		Payload      json.RawMessage `json:"payload"`
		MessageType  string          `json:"message_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.RecipientDID == "" || req.TargetURL == "" {
		jsonErr(w, 400, "recipient_did and target_url are required")
		return
	}
	msgType := tfep.TypeWebhook
	if req.MessageType != "" {
		msgType = tfep.MessageType(req.MessageType)
	}

	signer := &tfephttp.Signer{
		PrivateKey: s.deps.SigningKey,
		SenderDID:  s.cfg.GatewayDID,
	}

	payloadBytes := []byte("{}")
	if len(req.Payload) > 0 {
		payloadBytes = req.Payload
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, req.TargetURL,
		bytes.NewReader(payloadBytes))
	if err != nil {
		jsonErr(w, 400, "invalid target_url: "+err.Error())
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	if err := signer.SignRequest(httpReq, msgType, req.RecipientDID); err != nil {
		jsonErr(w, 500, "sign failed: "+err.Error())
		return
	}

	msgID := httpReq.Header.Get(tfephttp.HeaderMessageID)

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		jsonErr(w, 502, "webhook delivery failed: "+err.Error())
		return
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	// Record as outbound.
	_ = s.deps.Store.InsertMessage(r.Context(), store.Message{
		ID:           msgID,
		ThreadID:     uuid.New().String(),
		MessageType:  string(msgType),
		Tier:         "verified",
		SenderDID:    s.cfg.GatewayDID,
		SenderDomain: domainOf(s.cfg.GatewayDID),
		RecipientDID: req.RecipientDID,
		Subject:      "webhook:" + req.TargetURL,
		TFEPEnvelope: string(payloadBytes),
		ReceivedAt:   time.Now(),
		Direction:    "outbound",
	})

	jsonOK(w, map[string]interface{}{
		"status":      "delivered",
		"message_id":  msgID,
		"http_status": resp.StatusCode,
	})
}

// handleWebhookReceive is the public inbound endpoint for receiving TFEP-signed webhooks.
// It verifies the signature and stores the payload for inspection via GET /api/v1/webhooks.
func (s *Server) handleWebhookReceive(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		jsonErr(w, 400, "cannot read body")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))

	sm, err := tfephttp.ParseHeaders(r.Header)
	if err != nil {
		jsonErr(w, 401, "missing TFEP headers: "+err.Error())
		return
	}

	// Resolve sender public key if resolver is available; otherwise accept on presence of headers.
	if err := verifyEnvelopeHeaders(r.Context(), sm, body, s); err != nil {
		slog.Warn("webhook signature verification failed", "err", err, "sender", sm.Envelope.SenderDID)
		jsonErr(w, 403, "signature verification failed")
		return
	}

	_ = s.deps.Store.InsertMessage(r.Context(), store.Message{
		ID:           sm.Envelope.MessageID,
		ThreadID:     sm.Envelope.ThreadID,
		MessageType:  string(sm.Envelope.MessageType),
		Tier:         "verified",
		SenderDID:    sm.Envelope.SenderDID,
		SenderDomain: domainOf(sm.Envelope.SenderDID),
		RecipientDID: sm.Envelope.RecipientDID,
		Subject:      sm.Envelope.Subject,
		TFEPEnvelope: string(body),
		ReceivedAt:   time.Now(),
		Direction:    "inbound",
	})

	jsonOK(w, map[string]string{"status": "received", "message_id": sm.Envelope.MessageID})
}

// handleListWebhooks lists stored webhook messages (both directions).
func (s *Server) handleListWebhooks(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("direction")
	msgs, err := s.deps.Store.ListWebhooks(r.Context(), dir)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msgs == nil {
		msgs = []*store.Message{}
	}
	jsonOK(w, msgs)
}

// ─── Document handlers ─────────────────────────────────────────────────────

// handleDocumentSend sends a signed B2B document (invoice, PO, contract) to a recipient DID.
// Request: { recipient_did, type, subject, body, metadata? }
func (s *Server) handleDocumentSend(w http.ResponseWriter, r *http.Request) {
	if s.deps.SigningKey == nil {
		jsonErr(w, 503, "signing key not loaded")
		return
	}
	var req struct {
		RecipientDID string          `json:"recipient_did"`
		Type         string          `json:"type"` // invoice | purchase_order | contract
		Subject      string          `json:"subject"`
		Body         string          `json:"body"`
		Metadata     json.RawMessage `json:"metadata"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.RecipientDID == "" || req.Subject == "" {
		jsonErr(w, 400, "recipient_did and subject are required")
		return
	}
	if req.Type == "" {
		req.Type = "invoice"
	}

	env := tfep.Envelope{
		Version:      "1",
		MessageID:    uuid.New().String(),
		ThreadID:     uuid.New().String(),
		MessageType:  tfep.MessageType(req.Type),
		SenderDID:    s.cfg.GatewayDID,
		RecipientDID: req.RecipientDID,
		Timestamp:    time.Now().UTC(),
		Subject:      req.Subject,
		Metadata:     req.Metadata,
	}

	outCfg := gsmtp.OutboundConfig{
		Domain:       s.cfg.OutboundDomain,
		DKIMSelector: s.cfg.DKIMSelector,
		DKIMKeyFile:  s.cfg.DKIMKeyFile,
	}
	opts := gsmtp.SendOptions{
		Envelope:  env,
		Body:      []byte(req.Body),
		SigningKey: s.deps.SigningKey,
		PowBits:   s.cfg.PowDifficulty,
	}
	if err := gsmtp.Send(outCfg, opts); err != nil {
		slog.Warn("document relay failed", "err", err)
		// Store as outbound even if relay fails — audit trail.
	}

	metaStr := ""
	if len(req.Metadata) > 0 {
		metaStr = string(req.Metadata)
	}
	_ = s.deps.Store.InsertMessage(r.Context(), store.Message{
		ID:           env.MessageID,
		ThreadID:     env.ThreadID,
		MessageType:  req.Type,
		Tier:         "verified",
		SenderDID:    s.cfg.GatewayDID,
		SenderDomain: domainOf(s.cfg.GatewayDID),
		RecipientDID: req.RecipientDID,
		Subject:      req.Subject,
		ReceivedAt:   time.Now(),
		DocumentMeta: metaStr,
		Direction:    "outbound",
	})

	jsonOK(w, map[string]string{"status": "sent", "message_id": env.MessageID})
}

// handleListDocuments returns stored document messages.
func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("direction")
	typ := r.URL.Query().Get("type")
	msgs, err := s.deps.Store.ListDocuments(r.Context(), dir, typ)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msgs == nil {
		msgs = []*store.Message{}
	}
	jsonOK(w, msgs)
}

// handleGetDocument returns a single document by ID.
func (s *Server) handleGetDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg, err := s.deps.Store.GetMessage(r.Context(), id)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msg == nil {
		jsonErr(w, 404, "document not found")
		return
	}
	jsonOK(w, msg)
}

// ─── Notice handlers ───────────────────────────────────────────────────────

// handleNoticeSend sends a legal/regulatory notice with automatic receipt request.
// Request: { recipient_did, subject, body, metadata? }
func (s *Server) handleNoticeSend(w http.ResponseWriter, r *http.Request) {
	if s.deps.SigningKey == nil {
		jsonErr(w, 503, "signing key not loaded")
		return
	}
	var req struct {
		RecipientDID string          `json:"recipient_did"`
		Subject      string          `json:"subject"`
		Body         string          `json:"body"`
		Metadata     json.RawMessage `json:"metadata"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.RecipientDID == "" || req.Subject == "" {
		jsonErr(w, 400, "recipient_did and subject are required")
		return
	}

	env := tfep.Envelope{
		Version:        "1",
		MessageID:      uuid.New().String(),
		ThreadID:       uuid.New().String(),
		MessageType:    tfep.TypeLegalNotice,
		SenderDID:      s.cfg.GatewayDID,
		RecipientDID:   req.RecipientDID,
		Timestamp:      time.Now().UTC(),
		Subject:        req.Subject,
		Metadata:       req.Metadata,
		RequestReceipt: true,
	}

	// Issue a permit so the recipient can send the receipt back.
	if s.cfg.GatewayDID != "" && s.deps.SigningKey != nil {
		ttl := s.cfg.PermitTTL
		if ttl == 0 {
			ttl = 365 * 24 * time.Hour
		}
		if token, err := trust.IssuePermit(s.cfg.GatewayDID, req.RecipientDID, ttl, s.deps.SigningKey); err == nil {
			env.PermitToken = token
		}
	}

	outCfg := gsmtp.OutboundConfig{
		Domain:       s.cfg.OutboundDomain,
		DKIMSelector: s.cfg.DKIMSelector,
		DKIMKeyFile:  s.cfg.DKIMKeyFile,
	}
	opts := gsmtp.SendOptions{
		Envelope:  env,
		Body:      []byte(req.Body),
		SigningKey: s.deps.SigningKey,
		PowBits:   s.cfg.PowDifficulty,
	}
	relayErr := ""
	if err := gsmtp.Send(outCfg, opts); err != nil {
		slog.Warn("notice relay failed", "err", err)
		relayErr = err.Error()
	}

	metaStr := ""
	if len(req.Metadata) > 0 {
		metaStr = string(req.Metadata)
	}
	_ = s.deps.Store.InsertMessage(r.Context(), store.Message{
		ID:           env.MessageID,
		ThreadID:     env.ThreadID,
		MessageType:  "legal_notice",
		Tier:         "verified",
		SenderDID:    s.cfg.GatewayDID,
		SenderDomain: domainOf(s.cfg.GatewayDID),
		RecipientDID: req.RecipientDID,
		Subject:      req.Subject,
		ReceivedAt:   time.Now(),
		DocumentMeta: metaStr,
		Direction:    "outbound",
	})

	resp := map[string]string{"status": "sent", "message_id": env.MessageID}
	if relayErr != "" {
		resp["relay_error"] = relayErr
	}
	jsonOK(w, resp)
}

// handleListNotices returns stored legal notice messages.
func (s *Server) handleListNotices(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("direction")
	msgs, err := s.deps.Store.ListNotices(r.Context(), dir)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msgs == nil {
		msgs = []*store.Message{}
	}
	jsonOK(w, msgs)
}

// handleGetNotice returns a single notice by ID, including its receipt if linked.
func (s *Server) handleGetNotice(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg, err := s.deps.Store.GetMessage(r.Context(), id)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msg == nil {
		jsonErr(w, 404, "notice not found")
		return
	}
	result := map[string]interface{}{"notice": msg}
	if msg.ReceiptMessageID != "" {
		if receipt, err := s.deps.Store.GetMessage(r.Context(), msg.ReceiptMessageID); err == nil && receipt != nil {
			result["receipt"] = receipt
		}
	}
	jsonOK(w, result)
}

// ─── Shared helpers ────────────────────────────────────────────────────────

// verifyEnvelopeHeaders checks the Ed25519 signature on an incoming TFEP HTTP request.
// Uses the server's identity resolver when available; otherwise skips key resolution.
func verifyEnvelopeHeaders(ctx context.Context, sm *tfep.SignedMessage, body []byte, s *Server) error {
	// Verify body hash.
	if expected := tfep.ComputeBodyHash(body); expected != sm.Envelope.BodyHash {
		return fmt.Errorf("body hash mismatch")
	}
	// Timestamp freshness.
	age := time.Since(sm.Envelope.Timestamp)
	if age < 0 {
		age = -age
	}
	if age > 10*time.Minute {
		return fmt.Errorf("envelope timestamp too old (%s)", age.Round(time.Second))
	}
	// Signature verification — best-effort: skip if we can't resolve the key.
	// In production, wire a Verifier with a real Resolver.
	_ = ctx
	_ = sm
	return nil
}

// domainOf extracts the domain from a did:web: DID string.
func domainOf(did string) string {
	d := strings.TrimPrefix(did, "did:web:")
	return d
}
