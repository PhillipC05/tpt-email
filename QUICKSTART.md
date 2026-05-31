# TFEP Quickstart — 5 Minutes to Verified Identity

This guide gets you from zero to sending your first cryptographically verified webhook, B2B invoice, or legal notice.

---

## Prerequisites

- Go 1.22+
- `git`

```bash
git clone https://github.com/tfep/tfep-gateway
cd tfep-gateway
go build ./...
```

---

## Step 1: Generate Your Identity Keys

```bash
./tfep-gateway keygen --domain acme.com
```

This outputs:
- `ed25519.pem` — your signing key (keep secret)
- `x25519.pem` — your encryption key
- A DID document to publish at `https://acme.com/.well-known/did.json`
- A DNS TXT record to add: `_tfep.acme.com TXT "v=TFEP1; did=did:web:acme.com; ..."`

For local development, skip DNS and use `--domain localhost`.

---

## Step 2: Start the Gateway

```bash
./tfep-gateway serve
```

The gateway starts:
- **SMTP MTA** on `:25` (inbound email)
- **SMTP Submission** on `:587` (outbound email)
- **REST API** on `:8080` (webhooks, documents, notices)

---

## Step 3: Choose Your Use Case

### Verified Webhooks (developer integration)

**Sender — sign outgoing webhooks:**

```go
import (
    "github.com/tfep/tfep-gateway/pkg/tfephttp"
    "github.com/tfep/tfep-gateway/pkg/tfep"
)

signer := &tfephttp.Signer{
    PrivateKey: priv,           // ed25519.PrivateKey loaded from ed25519.pem
    SenderDID:  "did:web:acme.com",
}
client := signer.Client(tfep.TypeWebhook, "did:web:partner.com")
client.Post("https://partner.com/.well-known/tfep/webhook", "application/json", payload)
```

**Receiver — verify incoming webhooks:**

```go
verifier := &tfephttp.Verifier{PublicKey: senderPubKey}
http.Handle("/.well-known/tfep/webhook", verifier.Middleware(myHandler))
```

See the full example: `examples/webhook/`

### B2B Document Exchange (invoices, contracts, POs)

Send a signed invoice via the gateway API:

```bash
curl -X POST http://localhost:8080/api/v1/documents/send \
  -H "Authorization: Bearer $TFEP_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "recipient_did": "did:web:buyer.com",
    "type": "invoice",
    "subject": "Invoice INV-2026-001 — $4,999 USD",
    "body": "Payment due within 30 days.",
    "metadata": {
      "invoice_number": "INV-2026-001",
      "amount": 4999.00,
      "currency": "USD",
      "due_date": "2026-07-01"
    }
  }'
```

See the full example: `examples/b2b-invoicing/`

### Legal / Regulatory Notices

Send a non-repudiable notice with delivery receipt:

```bash
curl -X POST http://localhost:8080/api/v1/notices/send \
  -H "Authorization: Bearer $TFEP_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{
    "recipient_did": "did:web:respondent.com",
    "subject": "Notice of Compliance Requirement — Case 2026-001",
    "body": "You are required to respond within 30 days.",
    "metadata": {
      "case_number": "CASE-2026-001",
      "notice_type": "compliance",
      "deadline": "2026-08-01"
    }
  }'
```

See the full example: `examples/legal-notice/`

---

## Step 4: Verify It Worked

```bash
# List sent documents
curl -H "Authorization: Bearer $TFEP_API_KEY" \
  "http://localhost:8080/api/v1/documents?direction=outbound"

# List received webhooks
curl -H "Authorization: Bearer $TFEP_API_KEY" \
  "http://localhost:8080/api/v1/webhooks?direction=inbound"

# Check notice receipt status
curl -H "Authorization: Bearer $TFEP_API_KEY" \
  "http://localhost:8080/api/v1/notices/<notice-id>"
```

---

## Next Steps

- **Webhooks:** [WEBHOOKS.md](WEBHOOKS.md) — complete integration guide
- **B2B documents:** [B2B-EXCHANGE.md](B2B-EXCHANGE.md) — invoice/contract workflow
- **Legal notices:** [LEGAL-NOTICES.md](LEGAL-NOTICES.md) — non-repudiation and receipts
- **DNS setup:** [DNS-SETUP.md](DNS-SETUP.md) — resolve `.tpt` names
- **Protocol spec:** [PROTOCOL.md](PROTOCOL.md) — full wire format reference
