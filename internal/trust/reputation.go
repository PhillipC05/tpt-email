package trust

import (
	"crypto/ed25519"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const reputationAudience = "tfep:reputation:v1"

// ReputationClaims are JWT claims for a legacy reputation token.
// These are issued when a TFEP user emails an SMTP-only recipient so that the
// recipient can bootstrap trust when they later adopt TFEP.
type ReputationClaims struct {
	SenderDID    string  `json:"sender_did"`
	RecipientAddr string `json:"recipient_addr"`
	Score        float64 `json:"score"` // 0.0–1.0
	jwt.RegisteredClaims
}

// IssueReputationToken creates a reputation receipt for a TFEP→SMTP message.
func IssueReputationToken(senderDID, recipientAddr string, score float64, expiry time.Duration, priv ed25519.PrivateKey) (string, error) {
	if score < 0 || score > 1 {
		return "", fmt.Errorf("score must be in [0, 1], got %f", score)
	}
	now := time.Now()
	claims := ReputationClaims{
		SenderDID:     senderDID,
		RecipientAddr: recipientAddr,
		Score:         score,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    senderDID,
			Subject:   recipientAddr,
			Audience:  jwt.ClaimStrings{reputationAudience},
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(expiry)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	return token.SignedString(priv)
}

// DecayScore applies time-based decay to a reputation score.
// score decays toward 0 with a half-life of halfLife.
func DecayScore(score float64, age, halfLife time.Duration) float64 {
	if halfLife <= 0 || age <= 0 {
		return score
	}
	// Exponential decay: score * 0.5^(age/halfLife)
	ratio := float64(age) / float64(halfLife)
	decay := 1.0
	for ratio >= 1 {
		decay *= 0.5
		ratio -= 1
	}
	decay *= (1 - 0.5*ratio) // linear interpolation for sub-halflife portion
	return score * decay
}
