// Webhook sender example — demonstrates signing outgoing HTTP requests with TFEP identity.
//
// Usage:
//
//	go run ./examples/webhook/sender \
//	  --key ed25519.pem \
//	  --did did:web:sender.example \
//	  --to did:web:receiver.example \
//	  --url http://localhost:9000/.well-known/tfep/webhook \
//	  --payload '{"event":"order.created","order_id":"123"}'
package main

import (
	"bytes"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/tfep/tfep-gateway/internal/keystore"
	"github.com/tfep/tfep-gateway/pkg/tfep"
	"github.com/tfep/tfep-gateway/pkg/tfephttp"
)

func main() {
	keyFile := flag.String("key", "ed25519.pem", "Ed25519 private key file (PEM)")
	passphrase := flag.String("passphrase", "", "key file passphrase (or set TFEP_KEY_PASSPHRASE)")
	senderDID := flag.String("did", "", "sender DID, e.g. did:web:acme.com")
	recipientDID := flag.String("to", "", "recipient DID, e.g. did:web:partner.com")
	targetURL := flag.String("url", "", "webhook target URL")
	payload := flag.String("payload", `{"event":"ping"}`, "JSON payload to send")
	msgType := flag.String("type", "webhook", "TFEP message type")
	flag.Parse()

	if *senderDID == "" || *recipientDID == "" || *targetURL == "" {
		fmt.Fprintln(os.Stderr, "error: --did, --to, and --url are required")
		flag.Usage()
		os.Exit(1)
	}

	pp := *passphrase
	if pp == "" {
		pp = os.Getenv("TFEP_KEY_PASSPHRASE")
	}
	priv, err := keystore.LoadEd25519Key(*keyFile, pp)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load key: %v\n", err)
		os.Exit(1)
	}

	signer := &tfephttp.Signer{
		PrivateKey: priv,
		SenderDID:  *senderDID,
	}

	req, err := http.NewRequest(http.MethodPost, *targetURL, bytes.NewBufferString(*payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "create request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")

	if err := signer.SignRequest(req, tfep.MessageType(*msgType), *recipientDID); err != nil {
		fmt.Fprintf(os.Stderr, "sign request: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("Sending TFEP-signed webhook to %s\n", *targetURL)
	fmt.Printf("  X-TFEP-Message-ID:   %s\n", req.Header.Get(tfephttp.HeaderMessageID))
	fmt.Printf("  X-TFEP-Message-Type: %s\n", req.Header.Get(tfephttp.HeaderMessageType))
	fmt.Printf("  X-TFEP-Signature:    %s…\n", req.Header.Get(tfephttp.HeaderSignature)[:20])

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "send: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)

	fmt.Printf("\nResponse: %d\n%s\n", resp.StatusCode, body)
	if resp.StatusCode >= 400 {
		os.Exit(1)
	}
}
