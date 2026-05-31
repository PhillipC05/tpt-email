package tfep_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/tfep/tfep-gateway/pkg/tfep"
)

func testEnvelope() tfep.Envelope {
	return tfep.Envelope{
		Version:      "1",
		MessageID:    uuid.New().String(),
		ThreadID:     uuid.New().String(),
		MessageType:  tfep.TypePersonal,
		SenderDID:    "did:web:alice.example",
		RecipientDID: "did:web:bob.example",
		Timestamp:    time.Now().UTC().Truncate(time.Second),
		Subject:      "Hello",
		BodyHash:     tfep.ComputeBodyHash([]byte("Hello, Bob!")),
	}
}

// --- Signing ---

func TestSignVerify(t *testing.T) {
	pub, priv, err := tfep.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	msg, err := tfep.Sign(testEnvelope(), priv)
	if err != nil {
		t.Fatal(err)
	}
	ok, err := tfep.Verify(msg, pub)
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected valid signature")
	}
}

func TestVerifyTamperedEnvelope(t *testing.T) {
	pub, priv, _ := tfep.GenerateKeyPair()
	msg, _ := tfep.Sign(testEnvelope(), priv)

	// Tamper with the subject after signing.
	msg.Envelope.Subject = "TAMPERED"
	ok, err := tfep.Verify(msg, pub)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected invalid signature after tampering")
	}
}

func TestVerifyWrongKey(t *testing.T) {
	_, priv, _ := tfep.GenerateKeyPair()
	wrongPub, _, _ := tfep.GenerateKeyPair()

	msg, _ := tfep.Sign(testEnvelope(), priv)
	ok, _ := tfep.Verify(msg, wrongPub)
	if ok {
		t.Fatal("expected invalid signature with wrong key")
	}
}

// --- Encryption ---

func TestEncryptDecrypt(t *testing.T) {
	kp, err := tfep.GenerateX25519KeyPair()
	if err != nil {
		t.Fatal(err)
	}
	plaintext := []byte("Secret message for Bob")

	ciphertext, ephKey, err := tfep.Encrypt(plaintext, kp.Public)
	if err != nil {
		t.Fatal(err)
	}

	got, err := tfep.Decrypt(ciphertext, kp.Private, ephKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(plaintext) {
		t.Fatalf("plaintext mismatch: got %q", got)
	}
}

func TestDecryptTamperedCiphertext(t *testing.T) {
	kp, _ := tfep.GenerateX25519KeyPair()
	ct, ephKey, _ := tfep.Encrypt([]byte("hello"), kp.Public)

	// Flip a byte in the ciphertext (after the 24-byte nonce).
	ct[30] ^= 0xFF
	_, err := tfep.Decrypt(ct, kp.Private, ephKey)
	if err == nil {
		t.Fatal("expected decryption failure after tampering")
	}
}

// --- Proof-of-Work ---

func TestPowLowDifficulty(t *testing.T) {
	p := tfep.NewPowProof("did:web:alice.example", "did:web:bob.example", 4)
	token := p.Compute()
	if err := tfep.VerifyPow(token, 4, time.Minute); err != nil {
		t.Fatalf("expected valid PoW: %v", err)
	}
}

func TestPowInsufficientDifficulty(t *testing.T) {
	p := tfep.NewPowProof("did:web:alice.example", "did:web:bob.example", 4)
	token := p.Compute()
	// Verify demands higher difficulty than computed.
	if err := tfep.VerifyPow(token, 20, time.Minute); err == nil {
		t.Fatal("expected failure for insufficient difficulty")
	}
}

func TestPowExpired(t *testing.T) {
	p := tfep.NewPowProof("did:web:alice.example", "did:web:bob.example", 4)
	token := p.Compute()
	// maxAge of 0 means any token is expired.
	if err := tfep.VerifyPow(token, 4, 0); err == nil {
		t.Fatal("expected failure for expired proof")
	}
}
