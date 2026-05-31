package tfephttp

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

// Signer signs outgoing HTTP requests with TFEP identity headers.
// Create one per sender DID; it is safe for concurrent use.
type Signer struct {
	// PrivateKey is the Ed25519 signing key corresponding to the sender's DID document.
	PrivateKey ed25519.PrivateKey
	// SenderDID is the did:web identifier of the sender, e.g. "did:web:acme.com".
	SenderDID string
	// PowBits, when > 0, computes a hashcash proof-of-work and embeds it in the envelope.
	PowBits int
}

// SignRequest attaches TFEP identity headers to an outgoing *http.Request in place.
// The request body is hashed (BodyHash) but NOT consumed — it remains readable.
//
// Headers set: X-TFEP-Envelope, X-TFEP-Signature, X-TFEP-Message-ID, X-TFEP-Message-Type.
func (s *Signer) SignRequest(req *http.Request, msgType tfep.MessageType, recipientDID string) error {
	body, err := readBody(req)
	if err != nil {
		return fmt.Errorf("read request body: %w", err)
	}

	env := tfep.Envelope{
		Version:      "1",
		MessageID:    uuid.New().String(),
		ThreadID:     uuid.New().String(),
		MessageType:  msgType,
		SenderDID:    s.SenderDID,
		RecipientDID: recipientDID,
		Timestamp:    time.Now().UTC(),
		Subject:      string(msgType),
		BodyHash:     tfep.ComputeBodyHash(body),
	}

	if s.PowBits > 0 {
		p := tfep.NewPowProof(s.SenderDID, recipientDID, s.PowBits)
		env.PowProof = p.Compute()
	}

	sm, err := tfep.Sign(env, s.PrivateKey)
	if err != nil {
		return fmt.Errorf("sign envelope: %w", err)
	}

	return ApplyHeaders(req.Header, sm)
}

// Client returns an *http.Client whose RoundTripper automatically signs every
// request with the given message type and recipient DID before sending.
//
// Use this when you own the http.Client and want transparent signing:
//
//	client := signer.Client(tfep.TypeWebhook, "did:web:receiver.example")
//	client.Post(url, "application/json", body)
func (s *Signer) Client(msgType tfep.MessageType, recipientDID string) *http.Client {
	return &http.Client{
		Transport: &signingTransport{
			base:         http.DefaultTransport,
			signer:       s,
			msgType:      msgType,
			recipientDID: recipientDID,
		},
		Timeout: 30 * time.Second,
	}
}

// signingTransport is an http.RoundTripper that signs each request before forwarding.
type signingTransport struct {
	base         http.RoundTripper
	signer       *Signer
	msgType      tfep.MessageType
	recipientDID string
}

func (t *signingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	// Clone the request so we don't mutate the caller's copy.
	r := req.Clone(req.Context())
	if r.Header == nil {
		r.Header = make(http.Header)
	}
	if err := t.signer.SignRequest(r, t.msgType, t.recipientDID); err != nil {
		return nil, fmt.Errorf("tfephttp sign: %w", err)
	}
	return t.base.RoundTrip(r)
}

// readBody reads the request body and resets it so subsequent readers see the same bytes.
func readBody(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		return nil, nil
	}
	buf := new(bytes.Buffer)
	if _, err := buf.ReadFrom(req.Body); err != nil {
		return nil, err
	}
	b := buf.Bytes()
	req.Body = io.NopCloser(bytes.NewReader(b))
	return b, nil
}
