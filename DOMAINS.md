# TPT Domain Names — Your Identity, Forever

## What is a .tpt name?

A `.tpt` name is a permanent internet identity. You pay once and own it for life. There are no annual fees, no renewals, and no registrar that can take it from you.

Unlike a traditional domain (`yourname.com`), a `.tpt` name is:

- **Cryptographically owned** — tied to your Ed25519 private key. Only your signature can transfer or update it.
- **Permanently yours** — no subscription, no expiry, no renewal emails.
- **An email identity** — `you@yourname.tpt` works immediately with TFEP-capable gateways.
- **Resistant to censorship** — no central authority can seize it without your key.

---

## How it works

```
Traditional DNS:    yourname.com  →  IP address  →  server
.tpt registry:      yourname.tpt  →  DID          →  cryptographic identity
```

When you register `alice.tpt`, the registry stores:

| Field | Example | Purpose |
|-------|---------|---------|
| Name | `alice` | Short human-readable label |
| DID | `did:web:alice.tpt` | Your decentralized identifier |
| Owner public key | `aabb…ccdd` (hex) | Proves ownership; required to transfer |
| Registration time | `2026-05-31` | Immutable timestamp |

The DNS bridge then serves `alice.tpt` as a standard DNS name, so any software that understands DNS works out of the box.

---

## Getting a name

### Step 1 — Generate your keys

Use the TFEP gateway CLI to generate an Ed25519 keypair:

```bash
tfep-gateway keygen --domain yourname.tpt
```

This outputs:
- `ed25519.pem` — your private key (**keep this safe, never share it**)
- The hex-encoded public key (copy this for registration)
- A ready-to-publish DID document

### Step 2 — Register your name

Go to the **TPT Registry** web app and click **Register**.

Fill in:
- **Name** — lowercase letters, digits, hyphens only (e.g. `alice`, `my-company`, `bob42`)
- **DID** — `did:web:yourname.tpt`
- **Owner public key** — the 64-character hex string from Step 1
- **Fee** — one-time payment (see pricing)

Or via the API directly:

```bash
curl -X POST https://registry.tpt/api/v1/registry/register \
  -H "Content-Type: application/json" \
  -d '{
    "name": "alice",
    "did": "did:web:alice.tpt",
    "owner_pubkey": "aabbccddeeff…",
    "fee_tx": "your-payment-reference"
  }'
```

### Step 3 — Publish your DID document

Host a JSON file at `https://yourname.tpt/.well-known/did.json` (or use the TFEP gateway — it publishes this automatically):

```json
{
  "@context": ["https://www.w3.org/ns/did/v1"],
  "id": "did:web:alice.tpt",
  "verificationMethod": [{
    "id": "did:web:alice.tpt#key-1",
    "type": "Ed25519VerificationKey2020",
    "controller": "did:web:alice.tpt",
    "publicKeyMultibase": "z…"
  }]
}
```

### Step 4 — Point DNS at the bridge

Add the bridge resolver to your system DNS settings (or router):

```
DNS server: <bridge-ip>:53
```

Now `.tpt` names resolve natively. No browser extension needed — any app that uses DNS works immediately.

To verify it's working:

```bash
dig @<bridge-ip> alice.tpt TXT
# Returns: v=TFEP1; did=did:web:alice.tpt; policy=bridge; caps=v1,enc
```

### Step 5 — Send and receive email

Your TFEP gateway is now addressable as `you@yourname.tpt`. Any sender can look up your DID, verify your identity cryptographically, and deliver signed email to your inbox.

```bash
# Start your gateway
tfep-gateway serve --config config.yaml

# Someone else sends you mail
tfep-gateway send \
  --to you@yourname.tpt \
  --type personal \
  --subject "Hello" \
  --body "This is signed and verified."
```

---

## Name rules

| Rule | Details |
|------|---------|
| Characters | Lowercase letters (`a-z`), digits (`0-9`), hyphens (`-`) |
| Length | 1–63 characters |
| Hyphens | Cannot start or end with a hyphen |
| Uniqueness | First registration wins — permanently |
| Case | Always lowercase (no case-sensitive variants) |

**Good names:** `alice`, `my-company`, `bob42`, `open-source-tools`  
**Invalid names:** `Alice` (uppercase), `-bad` (starts with hyphen), `has space`, `dot.name`

---

## Pricing model

The one-time registration fee funds the registry infrastructure permanently. A portion goes into a commons treasury governed by the community.

| What you pay | What you get |
|--------------|-------------|
| One-time fee | The name, forever |
| Nothing more | No renewals, ever |

The fee is set to deter name squatting while remaining accessible. Contact the registry operator for current pricing.

---

## Transferring a name

You can transfer your name to a new owner at any time. This requires a signature from your current private key.

**Generate the transfer payload:**

```
payload = "<name>|<new_did>|<new_pubkey_hex>|<unix_timestamp>"
```

**Sign it:**

```bash
# Using openssl
echo -n "alice|did:web:alice2.tpt|aabbcc…|1748650000" | \
  openssl pkeyutl -sign -inkey ed25519.pem | xxd -p -c 0
```

**Submit the transfer:**

```bash
curl -X POST https://registry.tpt/api/v1/registry/transfer \
  -H "Content-Type: application/json" \
  -d '{
    "name": "alice",
    "new_did": "did:web:alice2.tpt",
    "new_owner_pubkey": "aabbcc…",
    "signature": "eeff…",
    "timestamp": 1748650000
  }'
```

Every transfer is recorded in an immutable audit log. You can inspect the full ownership history of any name:

```bash
curl https://registry.tpt/api/v1/registry/transfer/alice/history
```

---

## Resolving names

**Via the registry API** (works from anywhere, no DNS config needed):

```bash
# Resolve a name → DID
curl https://registry.tpt/api/v1/registry/resolve/alice

# Reverse lookup: DID → all owned names
curl "https://registry.tpt/api/v1/registry/lookup?did=did:web:alice.tpt"

# Search
curl "https://registry.tpt/api/v1/registry/search?q=alice"
```

**Via DNS** (after configuring the bridge resolver):

```bash
# TFEP capability record
dig alice.tpt TXT

# A record (resolves to gateway IP)
dig alice.tpt A

# TFEP capability for email senders
dig _tfep.alice.tpt TXT
```

---

## Dormant names

If you register a name but don't publish a DID document within **90 days**, the name is marked **dormant** in search results. Dormant names are still yours — you still own them — but they're flagged as inactive to help others know the name isn't in active use.

To remove the dormant flag, simply publish your DID document at `https://yourname.tpt/.well-known/did.json`.

---

## Bridge compatibility

The DNS bridge is a drop-in overlay. It:

1. Intercepts DNS queries for `.tpt` names
2. Returns synthetic records from the registry
3. Proxies all other queries to your normal DNS (default: `1.1.1.1`)

This means **nothing breaks** — your existing internet access is unchanged. Only `.tpt` queries are handled differently.

For system-wide `.tpt` resolution without touching each device, configure the bridge on your router's DNS settings.

---

## Security

- **Your private key is your ownership**. Losing it doesn't lose the name, but transferring the name requires it. Back it up securely (encrypted storage, hardware key if possible).
- **Transfers are irreversible**. Once signed and submitted, a transfer cannot be undone.
- **The registry stores only your public key** — never your private key.
- **DID documents are self-hosted** — you control where they're published.

---

## Frequently asked questions

**Can I have multiple names?**  
Yes. You can register as many names as you want (each requires a fee). All names can point to the same DID.

**What if I lose my private key?**  
You still own the name — it's tied to your public key on-chain. But you won't be able to transfer it or update metadata. This is by design: your key is your ownership proof.

**Does this replace traditional DNS?**  
No — it runs alongside it. The bridge proxies all standard DNS queries unchanged. `.tpt` is a new parallel namespace.

**Can I use a `.tpt` name for a website?**  
Yes. The A record returned by the DNS bridge points to the gateway IP. Host your site there and it resolves like any other domain.

**What is TFEP?**  
The Trust-First Email Protocol — a cryptographic email identity system. See [PROTOCOL.md](PROTOCOL.md) for the full spec.
