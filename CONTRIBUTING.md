# Contributing to TFEP Gateway

Thank you for your interest in improving TFEP. This document covers how to set up a development environment, how the codebase is organized, and the standards for contributions.

---

## Code of Conduct

Be respectful. Contributions of all experience levels are welcome.

---

## Getting Started

### Prerequisites

- Go 1.21 or later (`go version`)
- Git

### Local build

```bash
git clone https://github.com/tfep/tfep-gateway.git
cd tfep-gateway
go build ./...
go test ./...
```

The binary is a single statically-linked executable — no external runtime dependencies.

### Running locally

```bash
# Generate a keypair for localhost testing (no passphrase for dev)
./tfep-gateway keygen --domain localhost

# Start the gateway
./tfep-gateway serve --config config.yaml
```

The gateway listens on:
- `:25` — SMTP MTA (inbound)
- `:587` — SMTP submission
- `:8080` — REST API + web UI (`http://localhost:8080`)

To test the full round-trip, start two instances on different ports (edit two config files with different `smtp.listen_addr` and `store.path` values).

---

## Codebase Map

```
tfep-gateway/
├── cmd/tfep-gateway/     CLI entry point (serve, keygen, rotate-key, send, queue, permits, store)
├── pkg/tfep/             Public protocol library — importable by other projects
│   ├── envelope.go       Message schema and canonical hash
│   ├── sign.go           Ed25519 signing / verification
│   ├── crypto.go         X25519 + NaCl secretbox encryption
│   └── pow.go            Hashcash proof-of-work
├── internal/
│   ├── identity/         DNS TXT + DID:web resolution + DNSSEC
│   ├── trust/            Tier assignment, permits, reputation, federated scoring
│   ├── smtp/             SMTP inbound server + outbound relay + DKIM
│   ├── store/            SQLite persistence (messages, permits, contacts)
│   ├── api/              REST API server + embedded web UI
│   ├── registry/         Lifetime domain name registry
│   ├── dnsbridge/        DNS server serving registry names as synthetic records
│   ├── gateway/          Config loader + orchestrator
│   ├── keystore/         AES-256-GCM encrypted key storage
│   ├── ratelimit/        Token bucket rate limiter
│   ├── metrics/          Prometheus metric definitions
│   └── logger/           Structured slog wrapper
├── PROTOCOL.md           Formal protocol specification
└── config.yaml           Annotated default configuration
```

### Key design decisions

- `pkg/tfep/` is intentionally a public, dependency-free library. Keep it free of internal package imports.
- `internal/` packages are implementation details; no stability guarantees for external importers.
- The SQLite store uses WAL mode and pure-Go driver (`modernc.org/sqlite`) — no CGo.
- The inbound SMTP pipeline is linear and deterministic. The order is: identity → tier → spoof check → type rule → permit check → PoW check → replay check → store. Do not reorder without understanding the trust model.

---

## Making Changes

### Bug fixes

1. Open an issue describing the bug and how to reproduce it.
2. Fork the repo and create a branch (`fix/brief-description`).
3. Write a test that fails before the fix.
4. Fix the bug.
5. Verify `go test ./...` passes.
6. Open a pull request referencing the issue.

### New features

1. Open an issue to discuss the feature before writing code. Large features without prior discussion may not be merged.
2. For protocol changes (new message types, new envelope fields, new DNS record fields), update `PROTOCOL.md` first. The spec change should be in the same PR as the implementation.
3. Add tests covering the happy path and at least one error path.
4. Update `CHANGELOG.md` under `## [Unreleased]`.

### Protocol changes

TFEP is a *wire protocol*. Breaking changes to the envelope schema, DNS record format, or JWT claims require a version bump and a migration path. Add `"version": "2"` support while maintaining `"version": "1"` compatibility before removing the old path.

---

## Code Standards

- **No comments** unless the *why* is non-obvious (a hidden constraint, workaround, or surprising invariant).
- **No premature abstractions.** Three similar lines is better than a helper that's used twice.
- **Errors wrap context:** `fmt.Errorf("describe what failed: %w", err)`.
- **Structured logging:** use `slog.Info/Warn/Error` with key-value pairs, not `fmt.Printf`.
- Run `go vet ./...` before opening a PR.

---

## Testing

```bash
go test ./...                    # all tests
go test ./pkg/tfep/... -v        # protocol library with verbose output
go test ./internal/identity/...  # identity layer
```

Integration tests (two live gateways) are documented in [todo.md](todo.md) under the Verification Checklist. These require a working DNS setup and are run manually before releases.

---

## Submitting a Pull Request

- Keep PRs focused — one logical change per PR.
- Title format: `fix: brief description` / `feat: brief description` / `docs: brief description`
- Describe *what* changed and *why* in the PR body. Link to the relevant issue.
- All tests must pass.
- A maintainer will review within a few days.

---

## Areas That Need Help

- Integration test harness (automated two-gateway round-trip tests)
- IMAP4 server layer (so standard email clients can read TFEP inboxes)
- Native mobile/desktop client
- ACME/Let's Encrypt auto-provisioning for TLS certificates
- Community reputation DNS zone (the `rep.tfep.net` infrastructure)
- Formal security audit of the cryptographic layer

---

## License

By contributing, you agree your contributions are licensed under the [MIT License](LICENSE).
