# Changelog

All notable changes to tfep-gateway are documented here.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.0.0/).

---

## [0.1.0] — 2025-06-01 — Initial Public Release

### Added

**Core protocol (`pkg/tfep/`)**
- TFEP envelope schema v1 with message types: `personal`, `transactional`, `marketing`, `automated`, `receipt`, `bounce`
- Ed25519 message signing and verification over canonical SHA-256 envelope hash
- X25519 ECDH + NaCl secretbox end-to-end encryption (automatic when both parties have TFEP capability)
- Multi-recipient encryption with per-recipient ECDH-wrapped content keys
- Hashcash proof-of-work generator and validator (configurable difficulty 0–20 bits)
- Structured `thread_id` as first-class field (no heuristic reconstruction)
- Delivery receipt (`TypeReceipt`) and NDR bounce (`TypeBounce`) message types

**Identity layer (`internal/identity/`)**
- DNS TXT lookup for `_tfep.<domain>` capability records
- DID:web document resolution and Ed25519/X25519 key extraction
- TTL-aware cache for DNS and DID results
- DNSSEC validation (AD bit check; optional hard-reject mode)
- Key rotation support: respects `revoked: true` and `notBefore` timestamps in DID documents
- Protocol capability negotiation via `caps=` field in DNS TXT record

**Trust engine (`internal/trust/`)**
- Four trust tiers: `verified`, `identified`, `unknown`, `blocked`
- Protocol-level message type enforcement (marketing without permit → SMTP 554 reject)
- Ed25519-signed JWT send permits with configurable expiry
- Relationship tokens for transactional sender authorization
- Display-name spoof detection with brand-name list (common phishing attack vector)
- Transactional relationship check (blocks fake "account suspended" phishing)
- Replay attack prevention (configurable timestamp freshness window)
- Reputation token issuance for legacy SMTP→TFEP bootstrap
- Exponential reputation decay with configurable half-life
- Federated reputation via DNS TXT hints (`_tfep-rep.<domain>.<resolver>`)

**SMTP inbound server (`internal/smtp/server.go`)**
- MTA server (port 25) with opportunistic TLS
- Submission server (port 587) with STARTTLS
- Full 8-step inbound trust pipeline: identity → tier → spoof check → type enforcement → permit check → PoW check → replay check → store
- Per-IP connection rate limiting (token bucket)
- Per-sender-DID message rate limiting
- Automatic 1-hour temporary block on 3× burst violation

**SMTP outbound relay (`internal/smtp/client.go`)**
- MX-based relay with Ed25519 signing + optional X25519 encryption
- Proof-of-work computation when required by recipient
- DKIM signing on outbound MIME (via `go-msgauth`)
- `SendBounce()` for synthesizing NDR messages on permanent delivery failure
- Multi-MX failover with structured error logging

**Domain name registry (`internal/registry/`)**
- Lifetime registrations (no renewals) anchored to a DID and Ed25519 public key
- Cryptographically verified ownership transfers (Ed25519 signature over canonical payload)
- Signed metadata updates
- Transfer history log
- Dormant detection (configurable inactivity threshold)

**DNS bridge (`internal/dnsbridge/`)**
- Lightweight DNS server serving registered TFEP names as synthetic DNS records
- Supports custom TLD (default `.tpt`) — e.g., `alice@someone.tpt`
- Forwards all non-registry queries to configurable upstream resolver
- Returns `A` records pointing to the gateway IP for registered names

**REST API + Web UI (`internal/api/`)**
- 18 authenticated REST endpoints (Bearer token) covering messages, permits, contacts, stats
- `GET /healthz` — health check
- `GET /metrics` — Prometheus metrics
- `POST /.well-known/tfep/permit-request` — standardized permit exchange endpoint
- `POST /.well-known/tfep/unsubscribe` — one-click permit withdrawal
- Registry API: resolve, search, register, transfer names
- Embedded vanilla JS web UI (inbox, held queue, permits, contacts, stats)

**Storage (`internal/store/`)**
- SQLite-backed persistence (WAL mode, no CGo via `modernc.org/sqlite`)
- Tables: `messages`, `permits`, `reputation_tokens`, `contacts`
- Thread queries, tier-filtered listing, retention cleanup
- Per-tier configurable message retention (default: verified 90d, unknown 7d, blocked 1d)

**Security**
- AES-256-GCM encrypted private key storage (`internal/keystore/`)
- PBKDF2-SHA256 key derivation (100,000 iterations)
- Passphrase from CLI flag or `TFEP_KEY_PASSPHRASE` environment variable

**Observability**
- Prometheus metrics: messages received/rejected by tier/type, queue depth, cache hits, relay results, rate limit rejections, permits issued/revoked
- Structured logging via `log/slog` (JSON or human-readable, configurable level)

**CLI (`cmd/tfep-gateway/`)**
- `serve` — start all servers
- `keygen` — generate Ed25519/X25519 keypair with DID document and DNS TXT record
- `rotate-key` — key rotation with `notBefore` timestamps
- `send` — send a signed (optionally encrypted) test message
- `queue list / release` — inspect and promote held messages
- `permits list / revoke` — manage send permits
- `store vacuum` — manual retention cleanup

**Deployment**
- Single statically-linked binary (`go build`)
- Multi-stage distroless Docker image
- `docker-compose.yml` for container deployments
- Hardened systemd unit (`NoNewPrivileges`, `PrivateTmp`, capability bounding set)
- Annotated `config.yaml` with all options and defaults

**Documentation**
- `PROTOCOL.md` — 15-section formal specification covering identity, message format, trust tiers, permits, encryption, PoW, anti-phishing, reputation, version negotiation, migration path, and security considerations

---

[0.1.0]: https://github.com/tfep/tfep-gateway/releases/tag/v0.1.0
