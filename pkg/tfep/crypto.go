package tfep

import (
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"io"

	"golang.org/x/crypto/curve25519"
	"golang.org/x/crypto/nacl/secretbox"
)

const x25519KeySize = 32

// X25519KeyPair holds a Curve25519 keypair used for ECDH encryption.
type X25519KeyPair struct {
	Public  [x25519KeySize]byte
	Private [x25519KeySize]byte
}

// GenerateX25519KeyPair generates a fresh X25519 keypair.
func GenerateX25519KeyPair() (X25519KeyPair, error) {
	var priv [x25519KeySize]byte
	if _, err := io.ReadFull(rand.Reader, priv[:]); err != nil {
		return X25519KeyPair{}, fmt.Errorf("generate x25519 private key: %w", err)
	}
	pub, err := curve25519.X25519(priv[:], curve25519.Basepoint)
	if err != nil {
		return X25519KeyPair{}, fmt.Errorf("derive x25519 public key: %w", err)
	}
	var kp X25519KeyPair
	copy(kp.Private[:], priv[:])
	copy(kp.Public[:], pub)
	return kp, nil
}

// Encrypt encrypts plaintext for a recipient identified by their X25519 public
// key. It generates an ephemeral sender keypair, performs ECDH, and uses the
// shared secret as a NaCl secretbox key. Returns ciphertext and the base64url-
// encoded ephemeral public key (to be stored in Envelope.EncryptionEphemeralKey).
func Encrypt(plaintext []byte, recipientPub [x25519KeySize]byte) (ciphertext []byte, ephemeralPubB64 string, err error) {
	ephemeral, err := GenerateX25519KeyPair()
	if err != nil {
		return nil, "", err
	}

	shared, err := curve25519.X25519(ephemeral.Private[:], recipientPub[:])
	if err != nil {
		return nil, "", fmt.Errorf("ecdh: %w", err)
	}

	var key [32]byte
	copy(key[:], shared)

	var nonce [24]byte
	if _, err = io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return nil, "", fmt.Errorf("generate nonce: %w", err)
	}

	// Prepend nonce to ciphertext so the receiver can extract it.
	encrypted := secretbox.Seal(nonce[:], plaintext, &nonce, &key)
	return encrypted, base64.URLEncoding.EncodeToString(ephemeral.Public[:]), nil
}

// Decrypt decrypts ciphertext using the recipient's X25519 private key and the
// sender's ephemeral public key (base64url-encoded).
func Decrypt(ciphertext []byte, recipientPriv [x25519KeySize]byte, ephemeralPubB64 string) ([]byte, error) {
	ephPubBytes, err := base64.URLEncoding.DecodeString(ephemeralPubB64)
	if err != nil {
		return nil, fmt.Errorf("decode ephemeral public key: %w", err)
	}
	if len(ephPubBytes) != x25519KeySize {
		return nil, fmt.Errorf("invalid ephemeral public key length %d", len(ephPubBytes))
	}

	shared, err := curve25519.X25519(recipientPriv[:], ephPubBytes)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}

	var key [32]byte
	copy(key[:], shared)

	if len(ciphertext) < 24 {
		return nil, fmt.Errorf("ciphertext too short")
	}
	var nonce [24]byte
	copy(nonce[:], ciphertext[:24])

	plaintext, ok := secretbox.Open(nil, ciphertext[24:], &nonce, &key)
	if !ok {
		return nil, fmt.Errorf("decryption failed: authentication tag mismatch")
	}
	return plaintext, nil
}
