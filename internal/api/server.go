// Package api provides the TFEP REST API and well-known protocol endpoints.
package api

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/tfep/tfep-gateway/internal/ratelimit"
	"github.com/tfep/tfep-gateway/internal/registry"
	gsmtp "github.com/tfep/tfep-gateway/internal/smtp"
	"github.com/tfep/tfep-gateway/internal/store"
	"github.com/tfep/tfep-gateway/internal/trust"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

// Config holds API server configuration.
type Config struct {
	ListenAddr         string
	APIKey             string
	GatewayDID         string
	GatewayPubKeyHex   string // Ed25519 public key, hex-encoded (for DID document)
	AutoApprovePermits bool
	PermitTTL          time.Duration
	OutboundDomain     string
	DKIMSelector       string
	DKIMKeyFile        string
	PowDifficulty      int
	// FeeValidator gates registry registrations by payment proof (F2.9).
	// Defaults to NoOpFeeValidator (open registration) when nil.
	FeeValidator FeeValidator
}

// Dependencies provides access to shared gateway state.
type Dependencies struct {
	Store           *store.Store
	SigningKey       ed25519.PrivateKey
	Registry        *registry.Registry
	RegistryLimiter *ratelimit.RegistryLimiter
	PaymentClient   PaymentClient
	Transparency    TransparencyLogger
}

// TransparencyLogger is the interface for the IPFS transparency log (G5).
type TransparencyLogger interface {
	Append(eventType, name, did string) error
	LatestCID() string
}

// Server is the HTTP API server.
type Server struct {
	cfg           Config
	deps          Dependencies
	mux           *http.ServeMux
	srv           *http.Server
	mu            sync.Mutex
	pendingTokens map[string]pendingToken
}

// New creates a configured API server but does not start it.
func New(cfg Config, deps Dependencies) *Server {
	s := &Server{cfg: cfg, deps: deps, mux: http.NewServeMux()}
	s.routes()
	s.srv = &http.Server{
		Addr:         cfg.ListenAddr,
		Handler:      s.mux,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
	}
	return s
}

// ListenAndServe starts the API HTTP server.
func (s *Server) ListenAndServe() error {
	slog.Info("API server listening", "addr", s.cfg.ListenAddr)
	return s.srv.ListenAndServe()
}

// Shutdown gracefully stops the API server.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.srv.Shutdown(ctx)
}

func (s *Server) routes() {
	// Public endpoints.
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.Handle("GET /metrics", promhttp.Handler())

	// Well-known TFEP protocol endpoints (no auth — called by remote senders).
	s.mux.HandleFunc("POST /.well-known/tfep/permit-request", s.handlePermitRequest)
	s.mux.HandleFunc("POST /.well-known/tfep/unsubscribe", s.handleUnsubscribe)

	// Authenticated admin API.
	s.mux.HandleFunc("GET /api/v1/messages", s.auth(s.handleListMessages))
	s.mux.HandleFunc("GET /api/v1/messages/{id}", s.auth(s.handleGetMessage))
	s.mux.HandleFunc("GET /api/v1/messages/{id}/raw", s.auth(s.handleGetMessageRaw))
	s.mux.HandleFunc("POST /api/v1/messages/{id}/release", s.auth(s.handleReleaseMessage))
	s.mux.HandleFunc("DELETE /api/v1/messages/{id}", s.auth(s.handleDeleteMessage))

	s.mux.HandleFunc("GET /api/v1/permits", s.auth(s.handleListPermits))
	s.mux.HandleFunc("POST /api/v1/permits", s.auth(s.handleIssuePermit))
	s.mux.HandleFunc("DELETE /api/v1/permits/{id}", s.auth(s.handleRevokePermit))

	s.mux.HandleFunc("GET /api/v1/contacts", s.auth(s.handleListContacts))
	s.mux.HandleFunc("POST /api/v1/contacts", s.auth(s.handleAddContact))
	s.mux.HandleFunc("DELETE /api/v1/contacts/{id}", s.auth(s.handleDeleteContact))

	s.mux.HandleFunc("GET /api/v1/stats", s.auth(s.handleStats))
	s.mux.HandleFunc("POST /api/v1/send", s.auth(s.handleSend))

	// Registry endpoints (public resolve/search + authed register/transfer).
	s.registerRegistryRoutes()

	// Three-vertical expansion: webhooks, B2B documents, legal notices.
	s.registerWebhookRoutes()
	s.registerDocumentRoutes()
	s.registerNoticeRoutes()

	// G3: Payment endpoints.
	s.mux.HandleFunc("POST /api/v1/registry/invoice", s.handleCreateInvoice)
	s.mux.HandleFunc("GET /api/v1/registry/invoice/{id}", s.handleInvoiceStatus)
	s.mux.HandleFunc("GET /api/v1/registry/invoice/{id}/token", s.handleGetFeeTx)
	s.mux.HandleFunc("POST /btcpay/webhook", s.handleBTCPayWebhook)

	// G5: Transparency log.
	s.mux.HandleFunc("GET /api/v1/registry/transparency/latest", s.handleTransparencyLatest)

	// DID document — dynamic so it can include registry info (F2.8).
	s.mux.HandleFunc("GET /.well-known/did.json", s.handleDIDDocument)

	// Embedded web UI served at root.
	s.mux.Handle("/", http.FileServer(http.FS(webFS())))
}

// --- middleware ---

func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.APIKey == "" {
			next(w, r)
			return
		}
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if token != s.cfg.APIKey {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func jsonOK(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func jsonErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// --- handlers ---

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	jsonOK(w, map[string]string{"status": "ok", "time": time.Now().UTC().Format(time.RFC3339)})
}

func (s *Server) handleListMessages(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	msgs, err := s.deps.Store.ListMessages(r.Context(),
		q.Get("tier"), q.Get("type"), q.Get("thread"))
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, msgs)
}

func (s *Server) handleGetMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg, err := s.deps.Store.GetMessage(r.Context(), id)
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	if msg == nil {
		jsonErr(w, 404, "message not found")
		return
	}
	jsonOK(w, msg)
}

func (s *Server) handleGetMessageRaw(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg, err := s.deps.Store.GetMessage(r.Context(), id)
	if err != nil || msg == nil {
		jsonErr(w, 404, "message not found")
		return
	}
	w.Header().Set("Content-Type", "message/rfc822")
	w.Write(msg.RawMIME)
}

func (s *Server) handleReleaseMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	msg, err := s.deps.Store.GetMessage(r.Context(), id)
	if err != nil || msg == nil {
		jsonErr(w, 404, "message not found")
		return
	}
	if err := s.deps.Store.UpdateMessageTier(r.Context(), id, "verified"); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	// Auto-issue a permit to the sender.
	if msg.SenderDID != "" && s.cfg.GatewayDID != "" && s.deps.SigningKey != nil {
		ttl := s.cfg.PermitTTL
		if ttl == 0 {
			ttl = 365 * 24 * time.Hour
		}
		token, err := trust.IssuePermit(s.cfg.GatewayDID, msg.SenderDID, ttl, s.deps.SigningKey)
		if err == nil {
			p := store.Permit{
				ID:         uuid.New().String(),
				IssuerDID:  s.cfg.GatewayDID,
				GranteeDID: msg.SenderDID,
				Token:      token,
				IssuedAt:   time.Now(),
				ExpiresAt:  time.Now().Add(ttl),
			}
			s.deps.Store.UpsertPermit(r.Context(), p)
		}
	}
	jsonOK(w, map[string]string{"status": "released", "id": id})
}

func (s *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.deps.Store.DeleteMessage(r.Context(), id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListPermits(w http.ResponseWriter, r *http.Request) {
	permits, err := s.deps.Store.ListPermits(r.Context())
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, permits)
}

func (s *Server) handleIssuePermit(w http.ResponseWriter, r *http.Request) {
	var req struct {
		GranteeDID  string `json:"grantee_did"`
		ExpiryHours int    `json:"expiry_hours"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.GranteeDID == "" {
		jsonErr(w, 400, "grantee_did required")
		return
	}
	ttl := time.Duration(req.ExpiryHours) * time.Hour
	if ttl <= 0 {
		ttl = s.cfg.PermitTTL
	}
	if ttl <= 0 {
		ttl = 365 * 24 * time.Hour
	}
	token, err := trust.IssuePermit(s.cfg.GatewayDID, req.GranteeDID, ttl, s.deps.SigningKey)
	if err != nil {
		jsonErr(w, 500, fmt.Sprintf("issue permit: %v", err))
		return
	}
	p := store.Permit{
		ID:         uuid.New().String(),
		IssuerDID:  s.cfg.GatewayDID,
		GranteeDID: req.GranteeDID,
		Token:      token,
		IssuedAt:   time.Now(),
		ExpiresAt:  time.Now().Add(ttl),
	}
	if err := s.deps.Store.UpsertPermit(r.Context(), p); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, map[string]string{"permit_token": token, "id": p.ID})
}

func (s *Server) handleRevokePermit(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.deps.Store.DeletePermit(r.Context(), id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListContacts(w http.ResponseWriter, r *http.Request) {
	contacts, err := s.deps.Store.ListContacts(r.Context())
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, contacts)
}

func (s *Server) handleAddContact(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DID         string `json:"did"`
		DisplayName string `json:"display_name"`
		Notes       string `json:"notes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.DID == "" {
		jsonErr(w, 400, "did required")
		return
	}
	c := store.Contact{
		ID:          uuid.New().String(),
		DID:         req.DID,
		DisplayName: req.DisplayName,
		Notes:       req.Notes,
		AddedAt:     time.Now(),
	}
	if err := s.deps.Store.InsertContact(r.Context(), c); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, c)
}

func (s *Server) handleDeleteContact(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.deps.Store.DeleteContact(r.Context(), id); err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	stats, err := s.deps.Store.GetStats(r.Context())
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	jsonOK(w, stats)
}

// --- well-known TFEP protocol endpoints ---

func (s *Server) handlePermitRequest(w http.ResponseWriter, r *http.Request) {
	var req struct {
		SenderDID   string `json:"sender_did"`
		MessageType string `json:"message_type"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request")
		return
	}
	if req.SenderDID == "" {
		jsonErr(w, 400, "sender_did required")
		return
	}

	if !s.cfg.AutoApprovePermits {
		// Store as pending for human review.
		c := store.Contact{
			ID:          uuid.New().String(),
			DID:         req.SenderDID,
			DisplayName: fmt.Sprintf("Permit request from %s", req.SenderDID),
			Notes:       fmt.Sprintf("Auto-permit request for type=%s", req.MessageType),
			AddedAt:     time.Now(),
		}
		s.deps.Store.InsertContact(r.Context(), c)
		w.WriteHeader(http.StatusAccepted)
		jsonOK(w, map[string]string{"status": "pending", "request_id": c.ID})
		return
	}

	ttl := s.cfg.PermitTTL
	if ttl <= 0 {
		ttl = 365 * 24 * time.Hour
	}
	token, err := trust.IssuePermit(s.cfg.GatewayDID, req.SenderDID, ttl, s.deps.SigningKey)
	if err != nil {
		jsonErr(w, 500, "permit issuance failed")
		return
	}
	p := store.Permit{
		ID:         uuid.New().String(),
		IssuerDID:  s.cfg.GatewayDID,
		GranteeDID: req.SenderDID,
		Token:      token,
		IssuedAt:   time.Now(),
		ExpiresAt:  time.Now().Add(ttl),
	}
	s.deps.Store.UpsertPermit(r.Context(), p)
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, map[string]string{"permit_token": token})
}

func (s *Server) handleTransparencyLatest(w http.ResponseWriter, r *http.Request) {
	if s.deps.Transparency == nil {
		jsonErr(w, 503, "transparency log not enabled")
		return
	}
	cid := s.deps.Transparency.LatestCID()
	if cid == "" {
		jsonOK(w, map[string]any{"cid": nil, "message": "no publish yet"})
		return
	}
	jsonOK(w, map[string]any{
		"cid":      cid,
		"ipfs_url": "https://ipfs.io/ipfs/" + cid,
	})
}

func (s *Server) handleDIDDocument(w http.ResponseWriter, r *http.Request) {
	did := s.cfg.GatewayDID
	if did == "" {
		jsonErr(w, 404, "DID not configured")
		return
	}

	vm := []map[string]any{}
	if s.cfg.GatewayPubKeyHex != "" {
		vm = append(vm, map[string]any{
			"id":                 did + "#sign",
			"type":               "Ed25519VerificationKey2020",
			"controller":         did,
			"publicKeyMultibase": "u" + s.cfg.GatewayPubKeyHex,
		})
	}

	doc := map[string]any{
		"@context": []string{
			"https://www.w3.org/ns/did/v1",
			"https://w3id.org/security/suites/ed25519-2020/v1",
		},
		"id":                 did,
		"verificationMethod": vm,
		"authentication":     []string{did + "#sign"},
	}

	// F2.8: attach owned names if registry is running.
	if s.deps.Registry != nil {
		names, err := s.deps.Registry.Lookup(r.Context(), did)
		if err == nil && len(names) > 0 {
			nameList := make([]string, len(names))
			for i, n := range names {
				nameList[i] = n.Name + "." + "tpt"
			}
			doc["alsoKnownAs"] = nameList
		}
	}

	w.Header().Set("Content-Type", "application/did+json")
	json.NewEncoder(w).Encode(doc)
}

// handleSend relays an outbound TFEP message (F6.10 compose UI endpoint).
func (s *Server) handleSend(w http.ResponseWriter, r *http.Request) {
	if s.deps.SigningKey == nil {
		jsonErr(w, 503, "signing key not loaded")
		return
	}
	var req struct {
		To      string `json:"to"`       // recipient email address or DID
		Type    string `json:"type"`     // personal, transactional, marketing, etc.
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.To == "" || req.Subject == "" {
		jsonErr(w, 400, "to and subject are required")
		return
	}
	if req.Type == "" {
		req.Type = "personal"
	}
	recipientDID := req.To
	if !strings.HasPrefix(recipientDID, "did:") {
		// Derive did:web from email address domain.
		parts := strings.SplitN(req.To, "@", 2)
		if len(parts) == 2 {
			recipientDID = "did:web:" + parts[1]
		}
	}
	env := tfep.Envelope{
		Version:      "1",
		MessageID:    uuid.New().String(),
		ThreadID:     uuid.New().String(),
		MessageType:  tfep.MessageType(req.Type),
		SenderDID:    s.cfg.GatewayDID,
		RecipientDID: recipientDID,
		Timestamp:    time.Now().UTC(),
		Subject:      req.Subject,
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
		slog.Warn("outbound send failed", "err", err)
		jsonErr(w, 502, fmt.Sprintf("relay error: %v", err))
		return
	}
	jsonOK(w, map[string]string{"status": "sent", "message_id": env.MessageID})
}

func (s *Server) handleUnsubscribe(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PermitToken string `json:"permit_token"`
		SenderDID   string `json:"sender_did"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request")
		return
	}
	// Find permit by token value and delete it.
	permits, err := s.deps.Store.ListPermits(r.Context())
	if err != nil {
		jsonErr(w, 500, err.Error())
		return
	}
	for _, p := range permits {
		if p.Token == req.PermitToken {
			s.deps.Store.DeletePermit(r.Context(), p.ID)
			jsonOK(w, map[string]string{"status": "unsubscribed"})
			return
		}
	}
	jsonErr(w, 404, "permit not found")
}
