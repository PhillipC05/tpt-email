// Package payment provides Bitcoin/Lightning payment integration via BTCPay Server.
//
// Flow:
//  1. POST /api/v1/registry/invoice  → CreateInvoice → BTCPay creates invoice
//  2. User pays Lightning bolt11 or on-chain address
//  3. BTCPay fires webhook → POST /btcpay/webhook
//  4. Webhook handler mints a signed fee_tx token (Ed25519 sig over invoiceID)
//  5. User submits fee_tx token with POST /api/v1/registry/register
//  6. Register handler calls VerifyFeeTx → checks sig + single-use
package payment

import (
	"bytes"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Config holds BTCPay Server connection settings.
type Config struct {
	BTCPayURL   string // e.g. https://pay.yourdomain.com
	APIKey      string // BTCPay store API key
	StoreID     string // BTCPay store ID
	PriceSats   int64  // registration fee in satoshis
	WebhookSecret string // shared secret for webhook HMAC verification
}

// Invoice is the response from CreateInvoice.
type Invoice struct {
	ID          string    `json:"id"`
	CheckoutURL string    `json:"checkout_url"`   // full BTCPay checkout URL
	Bolt11      string    `json:"bolt11"`         // Lightning payment request
	OnChain     string    `json:"on_chain"`       // Bitcoin address
	ExpiresAt   time.Time `json:"expires_at"`
	Status      string    `json:"status"`         // New | Processing | Settled | Expired
}

// Client interacts with a BTCPay Server instance.
type Client struct {
	cfg        Config
	signingKey ed25519.PrivateKey
	http       *http.Client

	// used tracks redeemed invoice IDs (in-memory; persisted via token sig).
	mu   sync.Mutex
	used map[string]bool
}

// NewClient creates a BTCPay payment client.
// signingKey is the gateway's Ed25519 private key — used to mint fee_tx tokens.
func NewClient(cfg Config, signingKey ed25519.PrivateKey) *Client {
	return &Client{
		cfg:        cfg,
		signingKey: signingKey,
		http:       &http.Client{Timeout: 15 * time.Second},
		used:       make(map[string]bool),
	}
}

// CreateInvoice creates a new BTCPay invoice for a name registration.
func (c *Client) CreateInvoice(name, did string) (*Invoice, error) {
	payload := map[string]any{
		"amount":   fmt.Sprintf("%d", c.cfg.PriceSats),
		"currency": "SATS",
		"metadata": map[string]string{
			"name": name,
			"did":  did,
		},
		"checkout": map[string]any{
			"speedPolicy": "LowSpeed",
			"paymentMethods": []string{"BTC", "BTC-LightningNetwork"},
			"expirationMinutes": 60,
		},
	}
	body, _ := json.Marshal(payload)

	req, err := http.NewRequest("POST",
		fmt.Sprintf("%s/api/v1/stores/%s/invoices", c.cfg.BTCPayURL, c.cfg.StoreID),
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "token "+c.cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("btcpay request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		b, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("btcpay %d: %s", resp.StatusCode, string(b))
	}

	var raw struct {
		ID          string `json:"id"`
		CheckoutLink string `json:"checkoutLink"`
		ExpirationTime int64 `json:"expirationTime"`
		Status      string `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, fmt.Errorf("decode invoice: %w", err)
	}

	// Fetch Lightning bolt11 from payment methods endpoint.
	bolt11, onChain := c.fetchPaymentMethods(raw.ID)

	return &Invoice{
		ID:          raw.ID,
		CheckoutURL: raw.CheckoutLink,
		Bolt11:      bolt11,
		OnChain:     onChain,
		ExpiresAt:   time.Unix(raw.ExpirationTime, 0).UTC(),
		Status:      raw.Status,
	}, nil
}

// GetInvoiceStatus returns the current status of an invoice.
func (c *Client) GetInvoiceStatus(invoiceID string) (string, error) {
	req, err := http.NewRequest("GET",
		fmt.Sprintf("%s/api/v1/stores/%s/invoices/%s", c.cfg.BTCPayURL, c.cfg.StoreID, invoiceID),
		nil,
	)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "token "+c.cfg.APIKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	var raw struct{ Status string `json:"status"` }
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return "", err
	}
	return raw.Status, nil
}

// VerifyWebhook returns the invoiceID from a BTCPay webhook payload,
// or an error if the HMAC signature is invalid or the event is not "InvoiceSettled".
func (c *Client) VerifyWebhook(payload []byte, sigHeader string) (invoiceID string, err error) {
	if c.cfg.WebhookSecret != "" {
		mac := hmac.New(sha256.New, []byte(c.cfg.WebhookSecret))
		mac.Write(payload)
		expected := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(expected), []byte(strings.TrimPrefix(sigHeader, "sha256="))) {
			return "", errors.New("webhook HMAC signature mismatch")
		}
	}

	var event struct {
		Type      string `json:"type"`
		InvoiceID string `json:"invoiceId"`
	}
	if err := json.Unmarshal(payload, &event); err != nil {
		return "", fmt.Errorf("decode webhook: %w", err)
	}
	if event.Type != "InvoiceSettled" {
		return "", fmt.Errorf("unhandled event type: %s", event.Type)
	}
	return event.InvoiceID, nil
}

// MintFeeTx returns a signed fee_tx token for a settled invoice.
// Format: "<invoiceID>.<hex-ed25519-sig-over-invoiceID>"
// This token can be validated offline using the gateway's public key.
func (c *Client) MintFeeTx(invoiceID string) (string, error) {
	if c.signingKey == nil {
		return invoiceID, nil // dev mode — no signing key
	}
	sig := ed25519.Sign(c.signingKey, []byte(invoiceID))
	return invoiceID + "." + hex.EncodeToString(sig), nil
}

// VerifyFeeTx validates a fee_tx token and marks it as used (single-use).
// pubKey is the gateway's Ed25519 public key.
// Returns the invoiceID on success.
func (c *Client) VerifyFeeTx(feeTx string, pubKey ed25519.PublicKey) (string, error) {
	if c.signingKey == nil && pubKey == nil {
		// Dev mode — any non-empty string is valid.
		if feeTx == "" {
			return "", nil
		}
		return feeTx, nil
	}

	parts := strings.SplitN(feeTx, ".", 2)
	if len(parts) != 2 {
		return "", errors.New("malformed fee_tx token")
	}
	invoiceID, sigHex := parts[0], parts[1]

	sigBytes, err := hex.DecodeString(sigHex)
	if err != nil {
		return "", errors.New("malformed fee_tx signature")
	}
	if !ed25519.Verify(pubKey, []byte(invoiceID), sigBytes) {
		return "", errors.New("fee_tx signature invalid")
	}

	// Enforce single-use.
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.used[invoiceID] {
		return "", errors.New("fee_tx already used")
	}
	c.used[invoiceID] = true
	return invoiceID, nil
}

func (c *Client) fetchPaymentMethods(invoiceID string) (bolt11, onChain string) {
	req, err := http.NewRequest("GET",
		fmt.Sprintf("%s/api/v1/stores/%s/invoices/%s/payment-methods", c.cfg.BTCPayURL, c.cfg.StoreID, invoiceID),
		nil,
	)
	if err != nil {
		return
	}
	req.Header.Set("Authorization", "token "+c.cfg.APIKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()

	var methods []struct {
		PaymentMethod string `json:"paymentMethod"`
		Destination   string `json:"destination"` // address or bolt11
	}
	if err := json.NewDecoder(resp.Body).Decode(&methods); err != nil {
		return
	}
	for _, m := range methods {
		switch m.PaymentMethod {
		case "BTC-LightningNetwork":
			bolt11 = m.Destination
		case "BTC":
			onChain = m.Destination
		}
	}
	return
}
