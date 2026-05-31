package tfep

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

// MessageType declares sender intent; enforced by the trust engine.
type MessageType string

const (
	TypePersonal      MessageType = "personal"
	TypeTransactional MessageType = "transactional"
	TypeMarketing     MessageType = "marketing"
	TypeAutomated     MessageType = "automated"
	TypeReceipt       MessageType = "receipt" // delivery acknowledgment (C3)
	TypeBounce        MessageType = "bounce"  // NDR / permanent delivery failure (C3)

	// HTTP / multi-vertical types.
	TypeWebhook       MessageType = "webhook"         // verified webhook payload
	TypeInvoice       MessageType = "invoice"         // B2B invoice
	TypePurchaseOrder MessageType = "purchase_order"  // B2B purchase order
	TypeContract      MessageType = "contract"        // B2B contract / agreement
	TypeLegalNotice   MessageType = "legal_notice"    // regulatory / legal notice
)

// Envelope is the canonical TFEP message structure included in the
// application/tfep+json MIME part and signed over.
type Envelope struct {
	// Core fields.
	Version     string      `json:"version"`
	MessageID   string      `json:"message_id"`
	ThreadID    string      `json:"thread_id"`
	MessageType MessageType `json:"message_type"`
	SenderDID   string      `json:"sender_did"`
	Timestamp   time.Time   `json:"timestamp"`
	Subject     string      `json:"subject"`
	BodyHash    string      `json:"body_hash"`

	// Single-recipient (common case).
	RecipientDID string `json:"recipient_did,omitempty"`

	// C5: Multi-recipient support.
	Recipients []RecipientEntry `json:"recipients,omitempty"`

	// Trust / authorization fields.
	PermitToken string `json:"permit_token,omitempty"`
	PowProof    string `json:"pow_proof,omitempty"`

	// Encryption.
	Encrypted              bool   `json:"encrypted"`
	EncryptionEphemeralKey string `json:"encryption_ephemeral_key,omitempty"`

	// C3: Bounce/receipt fields (populated only for bounce/receipt message types).
	BouncedMessageID string `json:"bounced_message_id,omitempty"`
	BounceReason     string `json:"bounce_reason,omitempty"`
	BounceCode       int    `json:"bounce_code,omitempty"`

	// C4: Capability advertisement (mirrors what the sender read from recipient DNS).
	RecipientCaps []string `json:"recipient_caps,omitempty"`

	// Structured metadata for document/notice verticals (invoice fields, line items, etc.).
	// Not included in BodyHash; signed as part of the canonical envelope hash.
	Metadata json.RawMessage `json:"metadata,omitempty"`

	// RequestReceipt asks the recipient gateway to send a TypeReceipt back.
	RequestReceipt bool `json:"request_receipt,omitempty"`
}

// RecipientEntry carries per-recipient encryption material for multi-recipient messages.
type RecipientEntry struct {
	DID              string `json:"did"`
	EphemeralKey     string `json:"ephemeral_key"`     // base64 X25519 ephemeral pubkey for this recipient
	WrappedContentKey string `json:"wrapped_content_key"` // base64 ECDH-wrapped AES content key
}

// SignedMessage is what goes on the wire: an envelope plus its detached signature.
type SignedMessage struct {
	Envelope  Envelope `json:"envelope"`
	Signature string   `json:"signature"` // base64url Ed25519 signature over CanonicalHash(envelope)
}

// CanonicalHash returns the SHA-256 of the deterministically serialised envelope.
// The body is excluded (referenced only by BodyHash) so the hash is stable
// regardless of transport encoding.
func CanonicalHash(e Envelope) ([]byte, error) {
	// Zero out mutable/non-content fields before hashing.
	canonical := e
	canonical.PowProof = ""

	b, err := json.Marshal(canonical)
	if err != nil {
		return nil, fmt.Errorf("marshal envelope: %w", err)
	}
	h := sha256.Sum256(b)
	return h[:], nil
}

// BodyHash computes the hex-encoded SHA-256 of body bytes.
func ComputeBodyHash(body []byte) string {
	h := sha256.Sum256(body)
	return fmt.Sprintf("%x", h)
}
