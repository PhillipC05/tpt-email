// Package keystore handles AES-256-GCM encrypted storage of TFEP private keys.
package keystore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/pbkdf2"
	"crypto/sha256"
)

const (
	saltSize   = 16
	keySize    = 32
	pbkdf2Iter = 100_000
	pemTypeEd25519  = "TFEP ED25519 PRIVATE KEY"
	pemTypeX25519   = "TFEP X25519 PRIVATE KEY"
)

// SaveEd25519Key encrypts and saves an Ed25519 private key to path.
// If passphrase is empty the key is saved as plain PEM.
func SaveEd25519Key(path string, priv ed25519.PrivateKey, passphrase string) error {
	return savePEM(path, pemTypeEd25519, []byte(priv), passphrase)
}

// LoadEd25519Key loads and decrypts an Ed25519 private key from path.
func LoadEd25519Key(path, passphrase string) (ed25519.PrivateKey, error) {
	b, err := loadPEM(path, pemTypeEd25519, passphrase)
	if err != nil {
		return nil, err
	}
	if len(b) != ed25519.PrivateKeySize {
		return nil, fmt.Errorf("invalid Ed25519 key size %d", len(b))
	}
	return ed25519.PrivateKey(b), nil
}

// SaveX25519Key saves a raw 32-byte X25519 private key.
func SaveX25519Key(path string, priv []byte, passphrase string) error {
	return savePEM(path, pemTypeX25519, priv, passphrase)
}

// LoadX25519Key loads a raw 32-byte X25519 private key.
func LoadX25519Key(path, passphrase string) ([32]byte, error) {
	b, err := loadPEM(path, pemTypeX25519, passphrase)
	if err != nil {
		return [32]byte{}, err
	}
	if len(b) != 32 {
		return [32]byte{}, fmt.Errorf("invalid X25519 key size %d", len(b))
	}
	var key [32]byte
	copy(key[:], b)
	return key, nil
}

func savePEM(path, pemType string, data []byte, passphrase string) error {
	var blockBytes []byte
	var headers map[string]string

	if passphrase != "" {
		salt := make([]byte, saltSize)
		if _, err := io.ReadFull(rand.Reader, salt); err != nil {
			return fmt.Errorf("generate salt: %w", err)
		}
		aesKey := pbkdf2.Key([]byte(passphrase), salt, pbkdf2Iter, keySize, sha256.New)
		nonce := make([]byte, 12)
		if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
			return fmt.Errorf("generate nonce: %w", err)
		}
		block, err := aes.NewCipher(aesKey)
		if err != nil {
			return fmt.Errorf("new aes cipher: %w", err)
		}
		gcm, err := cipher.NewGCM(block)
		if err != nil {
			return fmt.Errorf("new gcm: %w", err)
		}
		ciphertext := gcm.Seal(nonce, nonce, data, nil)
		blockBytes = append(salt, ciphertext...)
		headers = map[string]string{"Encrypted": "AES-256-GCM-PBKDF2"}
	} else {
		blockBytes = data
		headers = nil
	}

	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600)
	if err != nil {
		return fmt.Errorf("create key file: %w", err)
	}
	defer f.Close()
	return pem.Encode(f, &pem.Block{Type: pemType, Headers: headers, Bytes: blockBytes})
}

func loadPEM(path, pemType, passphrase string) ([]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read key file %s: %w", path, err)
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return nil, fmt.Errorf("no PEM block in %s", path)
	}
	if block.Type != pemType {
		return nil, fmt.Errorf("unexpected PEM type %q in %s (want %q)", block.Type, path, pemType)
	}
	if block.Headers["Encrypted"] == "" {
		return block.Bytes, nil
	}
	if passphrase == "" {
		return nil, fmt.Errorf("key %s is encrypted but no passphrase provided", path)
	}
	if len(block.Bytes) < saltSize+12+16 {
		return nil, fmt.Errorf("encrypted key %s is too short", path)
	}
	salt := block.Bytes[:saltSize]
	rest := block.Bytes[saltSize:]
	aesKey := pbkdf2.Key([]byte(passphrase), salt, pbkdf2Iter, keySize, sha256.New)
	nonce := rest[:12]
	ciphertext := rest[12:]
	aesCipher, err := aes.NewCipher(aesKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(aesCipher)
	if err != nil {
		return nil, err
	}
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt key (wrong passphrase?): %w", err)
	}
	return plaintext, nil
}
