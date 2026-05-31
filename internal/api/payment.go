package api

import (
	"encoding/json"
	"io"
	"net/http"
	"time"

	"github.com/tfep/tfep-gateway/internal/payment"
)

// PaymentClient is the interface the API uses for BTCPay operations.
// Satisfied by *payment.Client.
type PaymentClient interface {
	CreateInvoice(name, did string) (*payment.Invoice, error)
	GetInvoiceStatus(invoiceID string) (string, error)
	VerifyWebhook(payload []byte, sig string) (invoiceID string, err error)
	MintFeeTx(invoiceID string) (string, error)
}

// handleCreateInvoice creates a BTCPay Lightning/on-chain invoice for a name registration.
// POST /api/v1/registry/invoice
func (s *Server) handleCreateInvoice(w http.ResponseWriter, r *http.Request) {
	if s.deps.PaymentClient == nil {
		jsonErr(w, 503, "payment not configured")
		return
	}
	var req struct {
		Name string `json:"name"`
		DID  string `json:"did"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		jsonErr(w, 400, "invalid request body")
		return
	}
	if req.Name == "" {
		jsonErr(w, 400, "name required")
		return
	}

	inv, err := s.deps.PaymentClient.CreateInvoice(req.Name, req.DID)
	if err != nil {
		jsonErr(w, 502, "failed to create invoice: "+err.Error())
		return
	}
	w.WriteHeader(http.StatusCreated)
	jsonOK(w, inv)
}

// handleInvoiceStatus polls the current status of an invoice.
// GET /api/v1/registry/invoice/{id}
func (s *Server) handleInvoiceStatus(w http.ResponseWriter, r *http.Request) {
	if s.deps.PaymentClient == nil {
		jsonErr(w, 503, "payment not configured")
		return
	}
	id := r.PathValue("id")
	status, err := s.deps.PaymentClient.GetInvoiceStatus(id)
	if err != nil {
		jsonErr(w, 502, err.Error())
		return
	}
	jsonOK(w, map[string]any{
		"id":     id,
		"status": status,
		"settled": status == "Settled",
	})
}

// handleBTCPayWebhook receives payment confirmation events from BTCPay.
// POST /btcpay/webhook
// On InvoiceSettled: mints a signed fee_tx token stored in-memory.
// The user must use this token within the invoice expiry window (1 hour).
func (s *Server) handleBTCPayWebhook(w http.ResponseWriter, r *http.Request) {
	if s.deps.PaymentClient == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	sig := r.Header.Get("BTCPay-Sig")
	invoiceID, err := s.deps.PaymentClient.VerifyWebhook(body, sig)
	if err != nil {
		// Not an InvoiceSettled event or bad sig — log and 200 OK (BTCPay retries on non-2xx).
		w.WriteHeader(http.StatusOK)
		return
	}

	token, err := s.deps.PaymentClient.MintFeeTx(invoiceID)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	// Store the token in pending map so the client can retrieve it.
	s.storePendingToken(invoiceID, token)
	w.WriteHeader(http.StatusOK)
}

// handleGetFeeTx returns the fee_tx token for a settled invoice.
// GET /api/v1/registry/invoice/{id}/token
// Client polls this after paying to get the token, then submits it to /register.
func (s *Server) handleGetFeeTx(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	token, ok := s.getPendingToken(id)
	if !ok {
		jsonErr(w, 404, "token not found — invoice may not be settled yet")
		return
	}
	jsonOK(w, map[string]any{
		"invoice_id": id,
		"fee_tx":     token,
		"expires_at": time.Now().Add(time.Hour).UTC(),
	})
}

// storePendingToken and getPendingToken use the server's in-memory pending map.
func (s *Server) storePendingToken(invoiceID, token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingTokens == nil {
		s.pendingTokens = make(map[string]pendingToken)
	}
	s.pendingTokens[invoiceID] = pendingToken{token: token, exp: time.Now().Add(time.Hour)}
}

func (s *Server) getPendingToken(invoiceID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingTokens == nil {
		return "", false
	}
	pt, ok := s.pendingTokens[invoiceID]
	if !ok || time.Now().After(pt.exp) {
		return "", false
	}
	tok := pt.token
	delete(s.pendingTokens, invoiceID) // single-use
	return tok, true
}

type pendingToken struct {
	token string
	exp   time.Time
}
