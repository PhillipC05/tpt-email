package tfep

import (
	"crypto/sha256"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// PowProof is a Hashcash-style proof-of-work token.
// Format: "v=1;bits=<n>;resource=<senderDID>+<recipientDID>;ts=<unix>;nonce=<n>"
type PowProof struct {
	Bits      int
	Resource  string // senderDID + "+" + recipientDID
	Timestamp int64  // unix seconds
	Nonce     int64
}

// Compute finds a nonce that satisfies the required bit difficulty.
func (p *PowProof) Compute() string {
	p.Timestamp = time.Now().Unix()
	for nonce := int64(0); ; nonce++ {
		p.Nonce = nonce
		token := p.encode()
		if checkBits(token, p.Bits) {
			return token
		}
	}
}

// Verify checks that a proof token has the required bit difficulty and is not
// older than maxAge.
func VerifyPow(token string, requiredBits int, maxAge time.Duration) error {
	p, err := parsePow(token)
	if err != nil {
		return fmt.Errorf("parse pow: %w", err)
	}
	if p.Bits < requiredBits {
		return fmt.Errorf("insufficient difficulty: got %d, need %d", p.Bits, requiredBits)
	}
	age := time.Since(time.Unix(p.Timestamp, 0))
	if age > maxAge {
		return fmt.Errorf("proof expired: age %s exceeds max %s", age, maxAge)
	}
	if !checkBits(token, requiredBits) {
		return fmt.Errorf("proof does not satisfy %d-bit difficulty", requiredBits)
	}
	return nil
}

func (p PowProof) encode() string {
	return fmt.Sprintf("v=1;bits=%d;resource=%s;ts=%d;nonce=%d",
		p.Bits, p.Resource, p.Timestamp, p.Nonce)
}

func parsePow(token string) (PowProof, error) {
	parts := strings.Split(token, ";")
	m := make(map[string]string, len(parts))
	for _, part := range parts {
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			m[kv[0]] = kv[1]
		}
	}
	bits, err := strconv.Atoi(m["bits"])
	if err != nil {
		return PowProof{}, fmt.Errorf("invalid bits: %w", err)
	}
	ts, err := strconv.ParseInt(m["ts"], 10, 64)
	if err != nil {
		return PowProof{}, fmt.Errorf("invalid ts: %w", err)
	}
	nonce, err := strconv.ParseInt(m["nonce"], 10, 64)
	if err != nil {
		return PowProof{}, fmt.Errorf("invalid nonce: %w", err)
	}
	return PowProof{Bits: bits, Resource: m["resource"], Timestamp: ts, Nonce: nonce}, nil
}

// checkBits returns true if SHA-256(token) has at least n leading zero bits.
func checkBits(token string, n int) bool {
	h := sha256.Sum256([]byte(token))
	zeros := 0
	for _, b := range h {
		if b == 0 {
			zeros += 8
		} else {
			// Count leading zero bits in this byte.
			for mask := byte(0x80); mask != 0; mask >>= 1 {
				if b&mask != 0 {
					return zeros >= n
				}
				zeros++
			}
			return zeros >= n
		}
		if zeros >= n {
			return true
		}
	}
	return zeros >= n
}

// NewPowProof creates a PowProof for the given sender/recipient pair at the
// given difficulty. Call Compute() to find the nonce.
func NewPowProof(senderDID, recipientDID string, bits int) PowProof {
	return PowProof{
		Bits:     bits,
		Resource: senderDID + "+" + recipientDID,
	}
}
