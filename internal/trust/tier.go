package trust

import (
	"strings"

	"github.com/tfep/tfep-gateway/internal/identity"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

// Tier represents the trust level assigned to an inbound message.
type Tier int

const (
	TierVerified   Tier = iota // Valid TFEP identity + valid signature
	TierIdentified             // DKIM/SPF/DMARC but no TFEP
	TierUnknown                // No authentication
	TierBlocked                // Local blocklist
)

func (t Tier) String() string {
	switch t {
	case TierVerified:
		return "verified"
	case TierIdentified:
		return "identified"
	case TierUnknown:
		return "unknown"
	case TierBlocked:
		return "blocked"
	default:
		return "unknown"
	}
}

// SenderInfo carries everything the trust engine needs to assign a tier.
type SenderInfo struct {
	Domain      string
	Capability  *identity.Capability // nil if domain has no TFEP record
	SigValid    bool
	HasDKIM     bool
	HasSPF      bool
	HasDMARC    bool
	Blocklisted bool
}

// AssignTier returns the trust tier for the given sender and message type.
// It does NOT enforce message-type-specific rules (permit/relationship checks);
// those are handled in the inbound pipeline. This function handles identity
// authentication only.
func AssignTier(sender SenderInfo) Tier {
	if sender.Blocklisted {
		return TierBlocked
	}
	if sender.Capability != nil && sender.SigValid {
		return TierVerified
	}
	if sender.HasDKIM || sender.HasSPF || sender.HasDMARC {
		return TierIdentified
	}
	return TierUnknown
}

// knownBrands is a minimal set of brand names used for display-name spoofing
// detection. A real deployment would pull this from a maintained list.
var knownBrands = []string{
	"paypal", "apple", "google", "microsoft", "amazon", "facebook", "meta",
	"netflix", "bank", "chase", "citibank", "wellsfargo", "visa", "mastercard",
}

// IsSpoofedDisplayName returns true when the RFC 5322 From display name
// contains a known brand string but the verified sender DID domain does not
// match that brand. Used to detect display-name phishing.
func IsSpoofedDisplayName(displayName, senderDID string) bool {
	lower := strings.ToLower(displayName)
	domain := strings.ToLower(senderDID)
	for _, brand := range knownBrands {
		if strings.Contains(lower, brand) && !strings.Contains(domain, brand) {
			return true
		}
	}
	return false
}

// MessageTypeRule checks whether a message is allowed given its declared type
// and what proofs it carries. Returns a non-nil error describing the violation.
func MessageTypeRule(msgType tfep.MessageType, permitToken, relationshipToken string) error {
	switch msgType {
	case tfep.TypeMarketing:
		if permitToken == "" {
			return ErrNoPermit
		}
	case tfep.TypeTransactional:
		if relationshipToken == "" {
			return ErrNoRelationshipToken
		}
	}
	return nil
}

// Sentinel errors returned by MessageTypeRule.
var (
	ErrNoPermit            = timerError("marketing message requires an opt-in permit")
	ErrNoRelationshipToken = timerError("transactional message requires a relationship token")
)

type timerError string

func (e timerError) Error() string { return string(e) }
