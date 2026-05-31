// Package tfephttp provides HTTP transport bindings for the TFEP protocol.
// It lets any Go HTTP server or client add TFEP identity, signing, and
// verification with minimal integration code.
package tfephttp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/tfep/tfep-gateway/pkg/tfep"
)

const (
	HeaderEnvelope    = "X-TFEP-Envelope"    // base64url-encoded JSON envelope
	HeaderSignature   = "X-TFEP-Signature"   // base64url Ed25519 signature
	HeaderMessageID   = "X-TFEP-Message-ID"  // UUID (mirrors envelope.message_id)
	HeaderMessageType = "X-TFEP-Message-Type" // message type string
)

// MarshalHeaders serialises a SignedMessage into HTTP header values.
// Returns a map of header name → value; apply with h.Set() or req.Header.Set().
func MarshalHeaders(sm tfep.SignedMessage) (map[string]string, error) {
	envJSON, err := json.Marshal(sm.Envelope)
	if err != nil {
		return nil, fmt.Errorf("marshal envelope: %w", err)
	}
	return map[string]string{
		HeaderEnvelope:    base64.RawURLEncoding.EncodeToString(envJSON),
		HeaderSignature:   sm.Signature,
		HeaderMessageID:   sm.Envelope.MessageID,
		HeaderMessageType: string(sm.Envelope.MessageType),
	}, nil
}

// ParseHeaders extracts and deserialises a SignedMessage from HTTP headers.
// Returns an error if either the envelope or signature header is missing.
func ParseHeaders(h http.Header) (*tfep.SignedMessage, error) {
	envB64 := h.Get(HeaderEnvelope)
	sig := h.Get(HeaderSignature)
	if envB64 == "" || sig == "" {
		return nil, fmt.Errorf("missing TFEP headers (%s and %s required)", HeaderEnvelope, HeaderSignature)
	}
	envJSON, err := base64.RawURLEncoding.DecodeString(envB64)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", HeaderEnvelope, err)
	}
	var env tfep.Envelope
	if err := json.Unmarshal(envJSON, &env); err != nil {
		return nil, fmt.Errorf("unmarshal envelope: %w", err)
	}
	return &tfep.SignedMessage{Envelope: env, Signature: sig}, nil
}

// ApplyHeaders writes the TFEP headers from sm onto the provided Header map.
func ApplyHeaders(h http.Header, sm tfep.SignedMessage) error {
	vals, err := MarshalHeaders(sm)
	if err != nil {
		return err
	}
	for k, v := range vals {
		h.Set(k, v)
	}
	return nil
}
