# TFEP Gateway — Build Checklist

## Phase 1: Core Protocol Library (`pkg/tfep/`)
- [x] TFEP envelope schema + JSON serialization (`pkg/tfep/envelope.go`)
- [x] Ed25519 signing over canonical SHA-256 of the envelope (`pkg/tfep/sign.go`)
- [x] Signature verification (message + public key → bool)
- [x] X25519 ECDH key exchange + NaCl secretbox encrypt/decrypt (`pkg/tfep/crypto.go`)
- [x] Hashcash proof-of-work generator and validator (`pkg/tfep/pow.go`)
- [x] Unit tests: sign/verify, encrypt/decrypt, PoW round-trips — **8/8 passing**

## Phase 2: Identity Layer (`internal/identity/`)
- [x] `LookupCapability(domain)` — parse `_tfep` DNS TXT record
- [x] `ResolveDID(did)` — fetch `did:web` document, extract Ed25519 + X25519 keys
- [x] TTL-aware cache for DNS + DID results
- [x] Unit tests with stubbed DNS/HTTP — **3/3 passing**

## Phase 3: Permission Token System (`internal/trust/permits.go`)
- [x] `IssuePermit(issuer, grantee, expiry)` → signed JWT
- [x] `ValidatePermit(token, issuerPublicKey)` → bool
- [x] `IssueRelationshipToken` for transactional senders
- [x] Auto-issue permit wired in `queue release` CLI command

## Phase 4: SMTP Inbound Server (`internal/smtp/server.go`)
- [x] `go-smtp` backend, configurable port (default 2525)
- [x] Per-message pipeline: identity lookup → tier → type check → permit check → queue
- [x] 554 reject for `marketing` with no opt-in permit
- [x] `X-TFEP-Spoof-Warning` + tier downgrade for display-name mismatch
- [x] Transactional relationship token check → Unknown tier if missing

## Phase 5: SMTP Outbound Relay (`internal/smtp/client.go`)
- [x] Compute PoW if required
- [x] Sign envelope, encrypt body (if recipient has X25519 key)
- [x] Construct MIME with `application/tfep+json` + `application/tfep-proof` parts
- [x] Relay to recipient MX; embed `X-TFEP-Proof` header

## Phase 6: Trust & Reputation Engine (`internal/trust/`)
- [x] `AssignTier(senderInfo) Tier` (`internal/trust/tier.go`)
- [x] `IssueReputationToken` — legacy SMTP→TFEP bootstrap JWT (`internal/trust/reputation.go`)
- [x] `DecayScore` — exponential decay with configurable half-life
- [x] `IsSpoofedDisplayName` — brand-name phishing detection
- [x] `MessageTypeRule` — enforces permit/relationship-token requirements

## Phase 7: SQLite Store (`internal/store/store.go`)
- [x] Schema: `messages`, `permits`, `reputation_tokens` tables
- [x] Migration runner (no ORM)
- [x] CRUD helpers: Insert/Get/List/Update messages; Upsert/Get/List/Delete permits
- [x] Thread query via `ListMessages(threadID=...)`

## Phase 8: Gateway Orchestrator (`internal/gateway/`)
- [x] `Config` struct + `LoadConfig` from `config.yaml` + env overrides
- [x] `Server.Start()` wires SMTP server, identity resolver, store
- [x] Graceful shutdown on SIGINT/SIGTERM with drain

## Phase 9: CLI (`cmd/tfep-gateway/main.go`)
- [x] `tfep-gateway serve`
- [x] `tfep-gateway keygen --domain` — generates Ed25519/X25519 keys, DID doc, DNS TXT record
- [x] `tfep-gateway send --to --type --subject --body`
- [x] `tfep-gateway queue list [--tier] [--type] [--thread]`
- [x] `tfep-gateway queue release <id>` — promotes + auto-issues permit
- [x] `tfep-gateway permits list|revoke`

## Phase 10: Deployment Artifacts
- [x] `Dockerfile` — multi-stage, distroless final image
- [x] `docker-compose.yml` — single service with volumes
- [x] `tfep-gateway.service` — systemd unit with hardening flags
- [x] `config.yaml` — annotated defaults

## Phase A: Security Hardening
- [x] **A1** TLS/STARTTLS — `internal/smtp/server.go` (`NewServer` + `NewSubmissionServer`), separate MTA port (`:25`) and submission port (`:587`), `tls.Config` from cert+key files
- [x] **A2** Rate limiting — `internal/ratelimit/ratelimit.go`, token bucket per IP (connections/min) and per sender DID (messages/hour), 1-hour temporary block at 3× burst
- [x] **A3** Replay attack prevention — `internal/smtp/server.go` `process()`, rejects messages with `timestamp` older than `trust.max_message_age` (default 5m) or too far in the future (`trust.clock_skew`)
- [x] **A4** Encrypted key storage — `internal/keystore/keystore.go`, AES-256-GCM + PBKDF2-SHA256, passphrase from CLI flag or `TFEP_KEY_PASSPHRASE` env var
- [x] **A5** DNSSEC validation — `internal/identity/capability.go`, checks DNS `AD` bit, warns if not set, hard-rejects if `identity.require_dnssec: true`

## Phase B: REST API + Web UI
- [x] **B1** REST API — `internal/api/server.go`, 18 endpoints (messages, permits, contacts, stats, well-known permit/unsubscribe), Bearer token auth
- [x] **B2** Prometheus metrics — `internal/metrics/metrics.go`, counters for received/rejected messages, queue depth gauges, relay results, cache hits
- [x] **B3** Structured logging — `internal/logger/logger.go`, `log/slog` with JSON or text handler, log level from config
- [x] **B4** Minimal web UI — `internal/api/static/index.html`, vanilla JS SPA, inbox + held queue + permits + contacts, `go:embed`

## Phase C: Protocol Completeness
- [x] **C1** Key rotation — `tfep-gateway rotate-key`, new keys written to `*.new.pem`, `notBefore` timestamp in DID document; identity resolver skips `revoked: true` and future-dated keys
- [x] **C2** DKIM signing — `internal/smtp/client.go` `dkimSign()`, `github.com/emersion/go-msgauth/dkim`, config fields `identity.dkim_selector` + `identity.dkim_key_file`
- [x] **C3** Delivery receipts/NDR — `pkg/tfep/envelope.go` `TypeReceipt`/`TypeBounce` + `BouncedMessageID`/`BounceReason`/`BounceCode` fields; `SendBounce()` in `internal/smtp/client.go`
- [x] **C4** Protocol version negotiation — `caps=` field in `_tfep` DNS record, parsed into `Capability.Caps`, set in outbound envelope `RecipientCaps`; `version` field in envelope
- [x] **C5** Multi-recipient support — `Envelope.Recipients []RecipientEntry` with per-recipient `EphemeralKey` + `WrappedContentKey` fields

## Phase D: Operational
- [x] **D1** Message retention/cleanup — `store.DeleteMessagesBefore()`, background hourly goroutine in `gateway.Server`, `tfep-gateway store vacuum` CLI command, configurable per-tier TTLs
- [x] **D2** Multi-domain config structure — Config expanded to support `identities[]` list (foundation); `keygen` and `rotate-key` output documents ready for multiple domains

## Phase E: Ecosystem
- [x] **E1** Federated reputation — `internal/trust/federated.go`, DNS TXT query `_tfep-rep.<domain>.<resolver>`, returns score + report count; disabled by default (`trust.federated_reputation.enabled: false`)
- [x] **E2** Contact book — `store.Contact` + `InsertContact/ListContacts/DeleteContact`, `contacts` SQLite table, REST API endpoints `GET/POST/DELETE /api/v1/contacts`

## Protocol Specification
- [x] **PROTOCOL.md** — 15-section formal spec covering identity model, DNS records, envelope schema, message types, trust tiers, permits, encryption, PoW, anti-phishing, reputation, version negotiation, migration path, security considerations

---

## Phase F: Domain Registry System

### F1: Registry Core (`internal/registry/`)
- [x] **F1.1** SQLite schema — `registry_domains` (name→DID, owner pubkey, fee_tx, metadata) + `registry_transfers` (audit log)
- [x] **F1.2** `Register(name, did, ownerPubkeyHex, feeTx)` — atomic insert, no renewals, name validation
- [x] **F1.3** `Resolve(name)` — returns DID record, sets `Dormant=true` if no DID doc deployed after N days
- [x] **F1.4** `Transfer(name, newDID, newPubkey, sig, ts)` — Ed25519-signed ownership transfer with full audit trail
- [x] **F1.5** `Lookup(did)` — reverse: DID → all owned names
- [x] **F1.6** `Search(query)` — fuzzy name search, max 50 results
- [x] **F1.7** `UpdateMetadata(name, metadata, sig)` — owner-signed JSON metadata update
- [x] **F1.8** `TransferHistory(name)` — full ownership change log
- [x] **F1.9** Registry unit tests — 8/8 passing (register, duplicate, not-found, invalid names, transfer, bad-sig, lookup, search, history)
- [x] **F1.10** `store.DB()` accessor — registry shares same SQLite connection as TFEP store

### F2: Registry API (extend `internal/api/`)
- [x] **F2.1** `POST /api/v1/registry/register` — register name (name + DID + Ed25519 pubkey + fee_tx)
- [x] **F2.2** `GET /api/v1/registry/resolve/{name}` — public name resolution (no auth)
- [x] **F2.3** `GET /api/v1/registry/lookup?did=` — reverse DID lookup (no auth)
- [x] **F2.4** `GET /api/v1/registry/search?q=` — name search (no auth)
- [x] **F2.5** `POST /api/v1/registry/transfer` — cryptographically verified ownership transfer
- [x] **F2.6** `GET /api/v1/registry/transfer/{name}/history` — transfer audit log
- [x] **F2.7** `PUT /api/v1/registry/metadata/{name}` — owner-signed metadata update
- [x] **F2.8** `GET /.well-known/did.json` — dynamic endpoint, includes `alsoKnownAs` with owned .tpt names
- [x] **F2.9** Fee validation middleware — `api.FeeValidator` interface + `NoOpFeeValidator` default; set `Config.FeeValidator` to enforce payment

### F3: DNS Bridge (`internal/dnsbridge/`)
- [x] **F3.1** UDP DNS server using `miekg/dns` (already in go.mod)
- [x] **F3.2** Synthetic TXT records for `.tpt` names — `v=TFEP1; did=...; policy=bridge` + `v=DID1; did=...`
- [x] **F3.3** Synthetic A records — returns configured `gateway_ip` for registered names
- [x] **F3.4** `_tfep.<name>.tpt` subdomain support — capability lookups work without config changes
- [x] **F3.5** Upstream proxy fallback — non-registry queries forwarded to configurable upstream (default `1.1.1.1:53`)
- [x] **F3.6** NXDOMAIN for unregistered names
- [x] **F3.7** `dns-bridge` wired into gateway `Start()` / `Shutdown()`
- [x] **F3.8** AAAA record support — IPv6 `gateway_ipv6` config field, returns AAAA records
- [x] **F3.9** DNS-over-TLS (DoT) support — `dot_addr` config field, `tcp-tls` server using gateway TLS cert, disabled by default
- [x] **F3.10** SOA + NS records — bridge is now a proper authoritative server with SOA, NS, NXDOMAIN+SOA, per-name NOERROR+SOA

### F4: Gateway Config & Wiring
- [x] **F4.1** `registry.enabled` / `registry.tld` / `registry.dormant_days` config fields
- [x] **F4.2** `dns_bridge.enabled` / `listen_addr` / `upstream` / `gateway_ip` config fields
- [x] **F4.3** Registry and DNS bridge started/stopped with gateway lifecycle
- [x] **F4.4** `config.yaml` annotated with new sections (disabled by default)
- [x] **F4.5** `tfep-gateway registry register` — registers name, derives pubkey from key file automatically
- [x] **F4.6** `tfep-gateway registry list [--did]` — tabular view of all registered names
- [x] **F4.7** `tfep-gateway registry transfer` — signs transfer payload with current owner key and submits

### F5: Registry Web App (`web/registry/`)
- [x] **F5.1** React 18 + Vite + Tailwind CSS scaffold
- [x] **F5.2** Search tab — debounced name search, results with dormant badges
- [x] **F5.3** Register tab — name + DID + Ed25519 pubkey + fee_tx form with `.tpt` suffix display
- [x] **F5.4** Inspect tab — resolve by name or reverse-lookup by DID, transfer history
- [x] **F5.5** `DomainCard` component — name, DID, pubkey, age, dormant indicator, metadata
- [x] **F5.6** Build output to `internal/api/static/registry/` for Go embed
- [x] **F5.7** Transfer UI — 3-step flow: details → in-browser sign (SubtleCrypto) → confirm submit
- [x] **F5.8** Keypair generator — `KeypairGenerator` component using SubtleCrypto Ed25519, auto-fills pubkey, downloadable keypair file
- [ ] **F5.9** Payment integration — Stripe or crypto payment flow gating registration
- [x] **F5.10** Profile pages — `GET /p/{name}` server-rendered HTML profile with DID, pubkey, metadata, transfer history

### F6: Webmail UI (`web/email/`)
- [x] **F6.1** React 18 + Vite + Tailwind CSS scaffold
- [x] **F6.2** Inbox — message list with tier color badges, type icons, spoof warning indicator
- [x] **F6.3** Message detail — subject, sender DID, tier/type badges, TFEP envelope inspector
- [x] **F6.4** Release / Delete actions on held messages
- [x] **F6.5** Filter by tier and message type
- [x] **F6.6** Permits tab — issue/revoke send permits, expiry selector
- [x] **F6.7** Contacts tab — DID address book, add/remove contacts
- [x] **F6.8** Stats bar — live tier counts in topbar, refreshed every 30s
- [x] **F6.9** Build output to `internal/api/static/email/` for Go embed
- [x] **F6.10** Compose — `POST /api/v1/send` endpoint + `Compose.jsx` page with to/type/subject/body form
- [x] **F6.11** API key login screen — full login page, key validated against `/api/v1/stats`, sign-out button in topbar
- [x] **F6.12** Thread view — messages grouped by `thread_id`, thread picker strip, flat/thread toggle
- [x] **F6.13** Message body rendering — safe plain-text extraction (HTML tags stripped), body panel in detail view

### F7: Browser Extension (`web/extension/`)
- [x] **F7.1** Manifest V3 scaffold — works in Chrome and Firefox, `web/extension/`
- [x] **F7.2** Service worker (`background.js`) — intercepts `*.tpt` navigation, resolves via registry API, redirects tab
- [x] **F7.3** Content script (`content.js`) — MutationObserver on Gmail (`.gD`) and Outlook (`[data-testid="senderName"]`)
- [x] **F7.4** Sender verification badge — colored pill injected next to sender (verified/identified/unknown/blocked)
- [x] **F7.5** "Verify sender" panel — click badge to open floating panel with DID doc, keys, registry record, transfer history
- [x] **F7.6** Toolbar popup (`popup.html/js`) — resolve any name or DID, configurable registry URL, auto-fills from current tab
- [x] **F7.7** Settings page — `options.html` + `options.js` with gateway URL, API key, badge/nav toggles; wired into `manifest.json` `options_ui`

### F8: Documentation
- [x] **F8.1** `DOMAINS.md` — user-facing guide: what .tpt names are, how to get one, how to use it
- [x] **F8.2** `REGISTRY-API.md` — full REST API reference for registry endpoints (schemas, auth, error format, fee validation)
- [x] **F8.3** `PROTOCOL.md` §16 — Domain Registry: name rules, DNS bridge, registration flow, transfer, dormancy, metadata, security
- [x] **F8.4** `DNS-SETUP.md` — how to configure OS resolver (Windows/macOS/Linux), DoT, CoreDNS/BIND/Unbound forwarding, production deployment

---

## Phase G: Three-Vertical Expansion (Webhooks, B2B Documents, Legal Notices)

### G1: New Message Types (`pkg/tfep/envelope.go`)
- [x] `TypeWebhook`, `TypeInvoice`, `TypePurchaseOrder`, `TypeContract`, `TypeLegalNotice` constants
- [x] `Metadata json.RawMessage` field on `Envelope` for structured document payloads
- [x] `RequestReceipt bool` field for notice delivery acknowledgment

### G2: HTTP Transport Package (`pkg/tfephttp/`)
- [x] `header.go` — `MarshalHeaders`/`ParseHeaders` (X-TFEP-Envelope, X-TFEP-Signature headers)
- [x] `signer.go` — `Signer` struct + `SignRequest()` + `Client()` RoundTripper
- [x] `verifier.go` — `Verifier` middleware + `ContextEnvelope()` + standalone `VerifyRequestHeaders()`
- [x] `tfephttp_test.go` — 5 tests: sign/verify round-trip, wrong key, body tampering, missing headers, marshal/parse round-trip

### G3: Payment Integration (`internal/payment/`, `internal/api/payment.go`)
- [x] BTCPay Server Lightning/on-chain invoice flow
- [x] `POST /api/v1/registry/invoice` — create payment invoice
- [x] `GET /api/v1/registry/invoice/{id}` — poll invoice status
- [x] `GET /api/v1/registry/invoice/{id}/token` — retrieve fee_tx after settlement
- [x] `POST /btcpay/webhook` — receive payment confirmation, mint single-use fee_tx token

### G4: Store Extensions (`internal/store/store.go`)
- [x] `document_meta TEXT` column — structured metadata for document/notice verticals
- [x] `receipt_message_id TEXT` column — links delivery receipt to original notice
- [x] `direction TEXT` column — `inbound` | `outbound`
- [x] `ListDocuments(ctx, direction, msgType)` — invoice/PO/contract queries
- [x] `ListNotices(ctx, direction)` — legal_notice queries
- [x] `ListWebhooks(ctx, direction)` — webhook queries
- [x] `SetReceiptID(ctx, noticeID, receiptMsgID)` — link receipt to notice
- [x] ALTER TABLE migration for existing databases (silently skips if columns exist)

### G5: Transparency Log (`internal/transparency/`)
- [x] Append-only Merkle log of registry events
- [x] IPFS publish via Kubo HTTP API
- [x] `GET /api/v1/registry/transparency/latest` — return latest IPFS CID

### G6: Vertical API Routes (`internal/api/verticals.go`)
- [x] `POST /api/v1/webhooks/deliver` — send signed webhook to target URL
- [x] `POST /.well-known/tfep/webhook` — public inbound webhook endpoint
- [x] `GET /api/v1/webhooks` — list webhooks by direction
- [x] `POST /api/v1/documents/send` — send signed B2B document
- [x] `GET /api/v1/documents` — list documents (direction + type filter)
- [x] `GET /api/v1/documents/{id}` — get document + metadata
- [x] `POST /api/v1/notices/send` — send legal notice with auto receipt request
- [x] `GET /api/v1/notices` — list notices by direction
- [x] `GET /api/v1/notices/{id}` — get notice + linked receipt

### G7: Registry Extensions
- [x] `NameType` field (personal/organization/project) with per-type caps
- [x] `RegistryLimiter` — per-IP rate limiting for registration and search endpoints
- [x] `ErrNameCap` — returned when DID has reached name cap for the given type

### G8: Examples (`examples/`)
- [x] `examples/webhook/sender/main.go` — sign outgoing webhook with key file
- [x] `examples/webhook/receiver/main.go` — verify incoming TFEP-signed webhooks (HTTP server)
- [x] `examples/b2b-invoicing/main.go` — send signed invoice via gateway REST API
- [x] `examples/legal-notice/main.go` — send notice and poll for delivery receipt

### G9: Documentation
- [x] `QUICKSTART.md` — 5-minute getting started guide for all three verticals
- [x] `WEBHOOKS.md` — webhook integration guide: signing, verification, PoW, replay prevention, HMAC migration
- [x] `B2B-EXCHANGE.md` — invoice/contract workflow, permit-based authorization, audit trail, EDI comparison
- [x] `LEGAL-NOTICES.md` — non-repudiation, delivery receipts, proof-of-delivery, regulatory sender setup
- [x] `README.md` — updated intro to surface the three verticals prominently

---

## Verification Checklist
- [x] Unit tests pass: `go test ./...` — identity 3/3, registry 8/8, pkg/tfep 8/8, **pkg/tfephttp 5/5 new**
- [x] `go build ./...` — clean compile, zero errors, all packages including examples
- [ ] Integration: two local gateways exchange `personal` message (Verified queue, decryptable)
- [ ] Marketing with no permit → 554 rejection
- [ ] Permit issued → marketing reaches Verified queue
- [ ] Anti-phishing: display-name mismatch → `X-TFEP-Spoof-Warning` + Unknown tier
- [ ] Anti-phishing: `transactional` with no relationship token → Unknown tier
- [ ] Anti-phishing: forged signature → 550 rejection
- [ ] SMTP → TFEP: plain SMTP injection → Unknown queue
- [ ] TFEP → SMTP: sent message has `X-TFEP-Proof` header + `application/tfep-proof` part
- [ ] PoW: gateway rejects messages missing required proof
- [ ] TLS: submission server (`:587`) requires STARTTLS
- [ ] Rate limit: connection flood → 421 rejection; message flood → 451 rejection
- [ ] Key rotation: `rotate-key` produces updated DID document with `notBefore`
- [ ] Encrypted keys: `keygen --passphrase` → gateway loads with `TFEP_KEY_PASSPHRASE`
- [ ] REST API: `GET /api/v1/messages`, `POST /api/v1/messages/{id}/release`, `GET /healthz`
- [ ] Web UI: loads at `http://localhost:8080/`, shows inbox and held queue
- [ ] Retention: `store vacuum` deletes old messages according to tier TTLs
- [ ] Binary: `go build && ./tfep-gateway serve` works without Docker
- [ ] Docker: `docker compose up` runs correctly
