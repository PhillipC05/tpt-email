// Package trust handles trust tier assignment, permission tokens, and
// reputation management.
package trust

import (
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const permitAudience = "tfep:permit:v1"

// PermitClaims are the JWT claims embedded in a send permit.
type PermitClaims struct {
	IssuerDID  string `json:"iss_did"`
	GranteeDID string `json:"grantee_did"`
	jwt.RegisteredClaims
}

// IssuePermit creates a signed JWT permit granting grantee inbox access on the
// issuer's domain. The JWT is signed with the issuer's Ed25519 private key.
func IssuePermit(issuerDID, granteeDID string, expiry time.Duration, priv ed25519.PrivateKey) (string, error) {
	now := time.Now()
	claims := PermitClaims{
		IssuerDID:  issuerDID,
		GranteeDID: granteeDID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    issuerDID,
			Subject:   granteeDID,
			Audience:  jwt.ClaimStrings{permitAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	return token.SignedString(priv)
}

// ValidatePermit verifies a permit JWT using the issuer's Ed25519 public key.
// Returns the parsed claims on success.
func ValidatePermit(tokenStr string, issuerPub ed25519.PublicKey) (*PermitClaims, error) {
	var claims PermitClaims
	token, err := jwt.ParseWithClaims(tokenStr, &claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodEd25519); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return issuerPub, nil
	}, jwt.WithAudience(permitAudience))
	if err != nil {
		return nil, fmt.Errorf("invalid permit: %w", err)
	}
	if !token.Valid {
		return nil, fmt.Errorf("permit token is not valid")
	}
	return &claims, nil
}

// IssueRelationshipToken creates a permit-style token that a business issues to
// a customer at signup / opt-in time. The customer presents this token in
// future transactional messages to prove an existing relationship.
func IssueRelationshipToken(businessDID, customerDID string, expiry time.Duration, priv ed25519.PrivateKey) (string, error) {
	return IssuePermit(businessDID, customerDID, expiry, priv)
}
