package tfephttp_test

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tfep/tfep-gateway/pkg/tfep"
	"github.com/tfep/tfep-gateway/pkg/tfephttp"
)

func newTestSigner(t *testing.T) (*tfephttp.Signer, []byte) {
	t.Helper()
	pub, priv, err := tfep.GenerateKeyPair()
	if err != nil {
		t.Fatalf("GenerateKeyPair: %v", err)
	}
	return &tfephttp.Signer{
		PrivateKey: priv,
		SenderDID:  "did:web:sender.example",
	}, pub
}

func TestSignAndVerifyRoundTrip(t *testing.T) {
	signer, pub := newTestSigner(t)
	verifier := &tfephttp.Verifier{
		PublicKey: pub,
		MaxAge:    time.Minute,
	}

	body := []byte(`{"event":"order.created","order_id":"123"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))

	if err := signer.SignRequest(req, tfep.TypeWebhook, "did:web:receiver.example"); err != nil {
		t.Fatalf("SignRequest: %v", err)
	}

	var gotEnv *tfep.Envelope
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		env, ok := tfephttp.ContextEnvelope(r.Context())
		if !ok {
			t.Error("expected envelope in context, got none")
			return
		}
		gotEnv = env
		w.WriteHeader(http.StatusOK)
	})

	rr := httptest.NewRecorder()
	verifier.Middleware(handler).ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		body, _ := io.ReadAll(rr.Body)
		t.Fatalf("expected 200, got %d: %s", rr.Code, body)
	}
	if gotEnv == nil {
		t.Fatal("envelope not injected into context")
	}
	if gotEnv.SenderDID != "did:web:sender.example" {
		t.Errorf("SenderDID = %q, want did:web:sender.example", gotEnv.SenderDID)
	}
	if gotEnv.MessageType != tfep.TypeWebhook {
		t.Errorf("MessageType = %q, want webhook", gotEnv.MessageType)
	}
}

func TestVerifyRejectsWrongKey(t *testing.T) {
	signer, _ := newTestSigner(t)
	wrongPub, _, err := tfep.GenerateKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	verifier := &tfephttp.Verifier{PublicKey: wrongPub, MaxAge: time.Minute}

	body := []byte(`{"event":"test"}`)
	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader(body))
	if err := signer.SignRequest(req, tfep.TypeWebhook, "did:web:receiver.example"); err != nil {
		t.Fatal(err)
	}

	rr := httptest.NewRecorder()
	verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called when signature is wrong")
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rr.Code)
	}
}

func TestVerifyRejectsBodyTampering(t *testing.T) {
	signer, pub := newTestSigner(t)
	verifier := &tfephttp.Verifier{PublicKey: pub, MaxAge: time.Minute}

	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader([]byte(`{"event":"original"}`)))
	if err := signer.SignRequest(req, tfep.TypeWebhook, "did:web:receiver.example"); err != nil {
		t.Fatal(err)
	}
	// Tamper with body after signing.
	req.Body = io.NopCloser(bytes.NewReader([]byte(`{"event":"tampered"}`)))

	rr := httptest.NewRecorder()
	verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called when body is tampered")
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusForbidden {
		t.Errorf("expected 403, got %d", rr.Code)
	}
}

func TestVerifyRejectsMissingHeaders(t *testing.T) {
	_, pub := newTestSigner(t)
	verifier := &tfephttp.Verifier{PublicKey: pub, MaxAge: time.Minute}

	req := httptest.NewRequest(http.MethodPost, "/webhook", bytes.NewReader([]byte(`{}`)))
	// No TFEP headers set.

	rr := httptest.NewRecorder()
	verifier.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("handler should not be called with missing headers")
	})).ServeHTTP(rr, req)

	if rr.Code != http.StatusUnauthorized {
		t.Errorf("expected 401, got %d", rr.Code)
	}
}

func TestMarshalParseHeadersRoundTrip(t *testing.T) {
	signer, _ := newTestSigner(t)
	body := []byte(`hello`)
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
	if err := signer.SignRequest(req, tfep.TypeInvoice, "did:web:buyer.example"); err != nil {
		t.Fatal(err)
	}

	sm, err := tfephttp.ParseHeaders(req.Header)
	if err != nil {
		t.Fatalf("ParseHeaders: %v", err)
	}
	if sm.Envelope.SenderDID != "did:web:sender.example" {
		t.Errorf("got SenderDID %q", sm.Envelope.SenderDID)
	}
	if sm.Envelope.MessageType != tfep.TypeInvoice {
		t.Errorf("got MessageType %q", sm.Envelope.MessageType)
	}
	if sm.Signature == "" {
		t.Error("signature is empty")
	}
}
