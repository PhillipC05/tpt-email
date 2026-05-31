package tfep

import (
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
)

// Sign signs the envelope with the given Ed25519 private key and returns a
// SignedMessage ready for serialisation.
func Sign(e Envelope, priv ed25519.PrivateKey) (SignedMessage, error) {
	hash, err := CanonicalHash(e)
	if err != nil {
		return SignedMessage{}, fmt.Errorf("canonical hash: %w", err)
	}
	sig := ed25519.Sign(priv, hash)
	return SignedMessage{
		Envelope:  e,
		Signature: base64.URLEncoding.EncodeToString(sig),
	}, nil
}

// Verify returns true if the signature in msg is valid for the given Ed25519
// public key.
func Verify(msg SignedMessage, pub ed25519.PublicKey) (bool, error) {
	hash, err := CanonicalHash(msg.Envelope)
	if err != nil {
		return false, fmt.Errorf("canonical hash: %w", err)
	}
	sig, err := base64.URLEncoding.DecodeString(msg.Signature)
	if err != nil {
		return false, fmt.Errorf("decode signature: %w", err)
	}
	return ed25519.Verify(pub, hash, sig), nil
}

// GenerateKeyPair generates a fresh Ed25519 keypair.
func GenerateKeyPair() (ed25519.PublicKey, ed25519.PrivateKey, error) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		return nil, nil, fmt.Errorf("generate ed25519 key: %w", err)
	}
	return pub, priv, nil
}
