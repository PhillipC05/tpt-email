# TFEP Verified Webhooks

Replace HMAC-SHA256 shared secrets with unforgeable DID-based sender identity. Any Go HTTP server or client can add TFEP signing in 3 lines.

---

## Why Not HMAC?

HMAC-SHA256 webhook signatures have a fundamental problem: they prove the request came from someone who knows the secret, not who the sender *is*. If your HMAC secret leaks, any attacker can forge webhooks. Rotating secrets requires coordinating both sides simultaneously.

TFEP uses **Ed25519 asymmetric signing**: the sender keeps a private key, publishes a public key in their DID document, and receivers verify against the public key. No shared secrets. Key rotation is just publishing a new DID document.

---

## Signing Outgoing Webhooks

### Import the package

```go
import (
    "github.com/tfep/tfep-gateway/pkg/tfephttp"
    "github.com/tfep/tfep-gateway/pkg/tfep"
)
```

### Option A: Wrap your http.Client (recommended)

```go
signer := &tfephttp.Signer{
    PrivateKey: priv,            // ed25519.PrivateKey
    SenderDID:  "did:web:acme.com",
}

// Drop-in replacement for http.DefaultClient
client := signer.Client(tfep.TypeWebhook, "did:web:partner.com")
resp, err := client.Post(targetURL, "application/json", payload)
```

Every request made through this client is automatically signed. The recipient DID is embedded in the envelope.

### Option B: Sign a specific request

```go
signer := &tfephttp.Signer{PrivateKey: priv, SenderDID: "did:web:acme.com"}

req, _ := http.NewRequest(http.MethodPost, url, body)
req.Header.Set("Content-Type", "application/json")

if err := signer.SignRequest(req, tfep.TypeWebhook, "did:web:partner.com"); err != nil {
    return err
}

http.DefaultClient.Do(req)
```

### Headers added

| Header | Value |
|---|---|
| `X-TFEP-Envelope` | Base64url-encoded JSON envelope (DID, timestamp, body hash, message ID) |
| `X-TFEP-Signature` | Ed25519 signature over the canonical envelope hash |
| `X-TFEP-Message-ID` | UUID (convenience duplicate of envelope field) |
| `X-TFEP-Message-Type` | `webhook` (or other message type) |

---

## Verifying Incoming Webhooks

### Middleware (recommended)

```go
verifier := &tfephttp.Verifier{
    PublicKey: senderPubKey,  // ed25519.PublicKey — obtained out-of-band
    MaxAge:    5 * time.Minute,
}

// Wrap any handler — zero config for basic use
http.Handle("/.well-known/tfep/webhook", verifier.Middleware(myHandler))
```

The middleware:
1. Parses `X-TFEP-Envelope` + `X-TFEP-Signature` headers
2. Resolves the sender's public key (via `PublicKey` field or DID resolution)
3. Verifies the Ed25519 signature
4. Checks the envelope timestamp (rejects stale/replayed requests)
5. Verifies the body hash (rejects tampered payloads)
6. Injects the verified `*tfep.Envelope` into the request context

Returns `401` (missing headers), `403` (bad signature/tampered body/expired), or calls `next`.

### Access the verified envelope in your handler

```go
func myHandler(w http.ResponseWriter, r *http.Request) {
    env, ok := tfephttp.ContextEnvelope(r.Context())
    if !ok {
        // Should never happen if middleware is wired correctly
        http.Error(w, "no envelope", 500)
        return
    }
    
    fmt.Printf("Verified webhook from: %s\n", env.SenderDID)
    fmt.Printf("Message type: %s\n", env.MessageType)
    fmt.Printf("Sent at: %s\n", env.Timestamp)
    
    body, _ := io.ReadAll(r.Body)
    fmt.Printf("Payload: %s\n", body)
}
```

### With DID resolution (no pre-shared key needed)

```go
import "github.com/tfep/tfep-gateway/internal/identity"

verifier := &tfephttp.Verifier{
    Resolver: identity.NewResolver(),  // resolves did:web via DNS + HTTPS
    MaxAge:   5 * time.Minute,
}
```

With a resolver, the verifier fetches the sender's DID document and extracts their Ed25519 public key automatically. No pre-configuration required — any TFEP-registered sender is automatically trusted based on their DID.

---

## Proof-of-Work Anti-Spam

For public endpoints that accept webhooks from unknown senders, require a small proof-of-work to deter floods:

```go
verifier := &tfephttp.Verifier{
    Resolver:   identity.NewResolver(),
    RequirePoW: 20,  // bits of difficulty — ~1M hashes on average
}
```

Senders add PoW to their requests:

```go
signer := &tfephttp.Signer{
    PrivateKey: priv,
    SenderDID:  "did:web:sender.com",
    PowBits:    20,
}
```

---

## Replay Prevention

Every envelope includes:
- `message_id` — UUID; track seen IDs to reject exact replays
- `timestamp` — RFC 3339; the verifier rejects envelopes older than `MaxAge` (default 5 minutes)
- `body_hash` — SHA-256 of the request body; prevents body tampering after signing

---

## Via the Gateway API

If you don't want to embed the signing library, deliver webhooks through the gateway REST API:

```bash
curl -X POST http://localhost:8080/api/v1/webhooks/deliver \
  -H "Authorization: Bearer $TFEP_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "recipient_did": "did:web:partner.com",
    "target_url": "https://partner.com/.well-known/tfep/webhook",
    "payload": {"event": "order.shipped", "order_id": "ord_123"},
    "message_type": "webhook"
  }'
```

The gateway signs the webhook with its Ed25519 key and POSTs to the target URL.

**List delivered webhooks:**
```bash
curl -H "Authorization: Bearer $TFEP_API_KEY" \
  "http://localhost:8080/api/v1/webhooks?direction=outbound"
```

**Public inbound endpoint:**
The gateway also exposes `POST /.well-known/tfep/webhook` for receiving signed webhooks from other TFEP senders. Received webhooks appear in:
```bash
curl -H "Authorization: Bearer $TFEP_API_KEY" \
  "http://localhost:8080/api/v1/webhooks?direction=inbound"
```

---

## Full Working Example

```bash
# Terminal 1: start receiver
go run ./examples/webhook/receiver --port 9000

# Terminal 2: send a signed webhook
go run ./examples/webhook/sender \
  --key ed25519.pem \
  --did did:web:localhost \
  --to did:web:localhost \
  --url http://localhost:9000/.well-known/tfep/webhook \
  --payload '{"event":"order.created","id":"ord_42"}'
```

---

## Migration from HMAC-SHA256

| Concern | HMAC-SHA256 | TFEP |
|---|---|---|
| Key type | Shared secret | Ed25519 keypair (asymmetric) |
| Key distribution | Out-of-band per integration | Public key in DID document (self-service) |
| Sender verification | "Someone with the secret" | "did:web:specific-company.com" |
| Key rotation | Coordinate both sides | Publish new DID document |
| Replay prevention | Usually absent | Built-in (timestamp + message ID) |
| Body integrity | Signature over full body | Body hash in signed envelope |
