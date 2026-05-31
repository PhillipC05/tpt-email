package tfephttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/tfep/tfep-gateway/internal/identity"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

type contextKey struct{}

// Verifier is HTTP middleware that verifies incoming TFEP-signed requests.
// Configure and reuse; it is safe for concurrent use.
type Verifier struct {
	// Resolver performs DID document lookup to obtain the sender's public key.
	// Set to nil to skip DID resolution and instead trust a pre-loaded PublicKey.
	Resolver *identity.Resolver
	// PublicKey is used for signature verification when Resolver is nil.
	// Ignored when Resolver is set.
	PublicKey ed25519.PublicKey
	// RequirePoW, when > 0, rejects requests whose PoW proof doesn't satisfy the
	// given difficulty.
	RequirePoW int
	// MaxAge is the maximum allowed age of the envelope timestamp. Defaults to 5 minutes.
	MaxAge time.Duration
}

// Middleware wraps an http.Handler. On each request:
//  1. Parses X-TFEP-Envelope + X-TFEP-Signature headers.
//  2. Resolves the sender's Ed25519 public key (via DID or PublicKey field).
//  3. Verifies the Ed25519 signature.
//  4. Checks timestamp freshness.
//  5. Optionally verifies PoW.
//  6. Injects the verified *tfep.Envelope into the request context.
//  7. Calls next on success; returns 4xx JSON on any failure.
func (v *Verifier) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sm, err := ParseHeaders(r.Header)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "missing or malformed TFEP headers: "+err.Error())
			return
		}

		pub, err := v.resolvePublicKey(r.Context(), sm.Envelope.SenderDID)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "cannot resolve sender public key: "+err.Error())
			return
		}

		ok, err := tfep.Verify(*sm, pub)
		if err != nil || !ok {
			writeErr(w, http.StatusForbidden, "signature verification failed")
			return
		}

		maxAge := v.MaxAge
		if maxAge == 0 {
			maxAge = 5 * time.Minute
		}
		age := time.Since(sm.Envelope.Timestamp)
		if age < 0 {
			age = -age
		}
		if age > maxAge {
			writeErr(w, http.StatusForbidden, fmt.Sprintf("envelope timestamp too old or too far in future (age=%s)", age.Round(time.Second)))
			return
		}

		// Verify body hash.
		body, err := io.ReadAll(r.Body)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "cannot read request body")
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		if expected := tfep.ComputeBodyHash(body); expected != sm.Envelope.BodyHash {
			writeErr(w, http.StatusForbidden, "body hash mismatch")
			return
		}

		if v.RequirePoW > 0 {
			if err := tfep.VerifyPow(sm.Envelope.PowProof, v.RequirePoW, maxAge); err != nil {
				writeErr(w, http.StatusForbidden, "proof-of-work required: "+err.Error())
				return
			}
		}

		ctx := context.WithValue(r.Context(), contextKey{}, &sm.Envelope)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// ContextEnvelope retrieves the verified TFEP envelope injected by Middleware.
// Returns (nil, false) if the request was not processed by the middleware.
func ContextEnvelope(ctx context.Context) (*tfep.Envelope, bool) {
	env, ok := ctx.Value(contextKey{}).(*tfep.Envelope)
	return env, ok
}

func (v *Verifier) resolvePublicKey(ctx context.Context, senderDID string) (ed25519.PublicKey, error) {
	if v.Resolver != nil {
		// Strip "did:web:" prefix to get domain for capability lookup.
		domain := senderDID
		if len(domain) > 8 && domain[:8] == "did:web:" {
			domain = domain[8:]
		}
		cap, err := v.Resolver.LookupCapabilityCached(domain)
		if err != nil {
			return nil, fmt.Errorf("DID resolution failed for %s: %w", senderDID, err)
		}
		pub, err := identity.Ed25519PublicKeyFromCapability(cap)
		if err != nil {
			return nil, fmt.Errorf("extract public key: %w", err)
		}
		return pub, nil
	}
	if v.PublicKey != nil {
		return v.PublicKey, nil
	}
	return nil, fmt.Errorf("Verifier has no Resolver and no PublicKey — cannot verify signature")
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": msg})
}

// VerifyRequestHeaders is a standalone function for use outside an HTTP handler.
// It parses headers, resolves the sender key using pubKeyHex (hex-encoded Ed25519),
// and verifies the signature. Returns the verified envelope or an error.
func VerifyRequestHeaders(h http.Header, pubKeyHex string, body []byte, maxAge time.Duration) (*tfep.Envelope, error) {
	sm, err := ParseHeaders(h)
	if err != nil {
		return nil, err
	}
	pubBytes, err := hex.DecodeString(pubKeyHex)
	if err != nil {
		return nil, fmt.Errorf("decode public key: %w", err)
	}
	ok, err := tfep.Verify(*sm, ed25519.PublicKey(pubBytes))
	if err != nil || !ok {
		return nil, fmt.Errorf("signature verification failed")
	}
	if maxAge > 0 {
		age := time.Since(sm.Envelope.Timestamp)
		if age < 0 {
			age = -age
		}
		if age > maxAge {
			return nil, fmt.Errorf("envelope timestamp expired")
		}
	}
	if body != nil {
		if expected := tfep.ComputeBodyHash(body); expected != sm.Envelope.BodyHash {
			return nil, fmt.Errorf("body hash mismatch")
		}
	}
	return &sm.Envelope, nil
}

