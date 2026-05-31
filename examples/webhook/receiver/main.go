// Webhook receiver example — demonstrates verifying incoming TFEP-signed HTTP requests.
//
// Starts an HTTP server that verifies TFEP identity on every request to
// /.well-known/tfep/webhook, then echoes the verified sender information.
//
// Usage:
//
//	go run ./examples/webhook/receiver --port 9000
//
// Then send a signed webhook with the sender example or curl:
//
//	curl -X POST http://localhost:9000/.well-known/tfep/webhook \
//	  -H "Content-Type: application/json" \
//	  -d '{"event":"test"}'
//
// Without TFEP headers the request will be rejected with 401.
package main

import (
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"

	"github.com/tfep/tfep-gateway/pkg/tfep"
	"github.com/tfep/tfep-gateway/pkg/tfephttp"
)

func main() {
	port := flag.String("port", "9000", "HTTP port to listen on")
	pubKeyHex := flag.String("pubkey", "", "hex-encoded Ed25519 public key of the trusted sender (leave empty to accept any verified sender)")
	flag.Parse()

	verifier := buildVerifier(*pubKeyHex)

	mux := http.NewServeMux()

	// Verified endpoint — only accepts TFEP-signed requests.
	mux.Handle("POST /.well-known/tfep/webhook", verifier.Middleware(http.HandlerFunc(webhookHandler)))

	// Health check — no auth.
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	addr := ":" + *port
	fmt.Printf("TFEP webhook receiver listening on %s\n", addr)
	fmt.Printf("  POST /.well-known/tfep/webhook  (requires TFEP signature)\n")
	if *pubKeyHex == "" {
		fmt.Println("\nNote: no --pubkey supplied — signature is verified structurally but any")
		fmt.Println("      sender key is accepted. Supply --pubkey to restrict to one sender.")
	}

	if err := http.ListenAndServe(addr, mux); err != nil {
		log.Fatal(err)
	}
}

func webhookHandler(w http.ResponseWriter, r *http.Request) {
	env, _ := tfephttp.ContextEnvelope(r.Context())
	body, _ := io.ReadAll(r.Body)

	fmt.Printf("\n[webhook received]\n")
	fmt.Printf("  Message-ID:   %s\n", env.MessageID)
	fmt.Printf("  Message-Type: %s\n", env.MessageType)
	fmt.Printf("  Sender DID:   %s\n", env.SenderDID)
	fmt.Printf("  Recipient:    %s\n", env.RecipientDID)
	fmt.Printf("  Timestamp:    %s\n", env.Timestamp)
	fmt.Printf("  Body:         %s\n", body)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{
		"status":      "received",
		"message_id":  env.MessageID,
		"sender_did":  env.SenderDID,
		"message_type": string(env.MessageType),
	})
}

func buildVerifier(pubKeyHex string) *tfephttp.Verifier {
	if pubKeyHex != "" {
		pub, err := hexDecode(pubKeyHex)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid --pubkey: %v\n", err)
			os.Exit(1)
		}
		return &tfephttp.Verifier{PublicKey: pub}
	}
	// No public key — use DID resolution (connects to DNS/HTTPS).
	// In production wire a real identity.Resolver here.
	// For local dev, use --pubkey to skip DNS.
	return &tfephttp.Verifier{
		// Resolver: identity.NewResolver(),  // uncomment for production
	}
}

func hexDecode(s string) ([]byte, error) {
	return hex.DecodeString(s)
}

// verify that tfep types are reachable (compile-time check).
var _ = tfep.TypeWebhook
