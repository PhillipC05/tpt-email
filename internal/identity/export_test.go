package identity

import (
	"fmt"
	"strings"
	"time"
)

// NewCapabilityForTest creates a Capability with controlled resolvedAt/ttl for
// expiry tests.
func NewCapabilityForTest(version, did, policy string, pow int, ttl time.Duration) *Capability {
	c := &Capability{
		Version:       version,
		DID:           did,
		Policy:        policy,
		PowDifficulty: pow,
		resolvedAt:    time.Now(),
		ttl:           ttl,
	}
	return c
}

// DIDWebURL converts a did:web DID to its well-known document URL.
func DIDWebURL(did string) (string, error) {
	if !strings.HasPrefix(did, "did:web:") {
		return "", fmt.Errorf("unsupported DID method: %q", did)
	}
	domain := strings.TrimPrefix(did, "did:web:")
	return "https://" + domain + "/.well-known/did.json", nil
}
