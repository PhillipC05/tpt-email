# Security Policy

## Supported Versions

| Version | Supported |
|---------|-----------|
| 0.1.x   | Yes       |

## Reporting a Vulnerability

**Please do not report security vulnerabilities through GitHub Issues.**

Email your report to **security@tfep.net** (or open a GitHub private security advisory at `Security > Advisories > New`).

Include:
- A description of the vulnerability
- Steps to reproduce
- The potential impact
- Any suggested mitigations

You will receive an acknowledgment within 48 hours and a resolution timeline within 7 days.

## Security Design Notes

### Private Keys
- Ed25519 and X25519 private keys are stored with AES-256-GCM encryption using PBKDF2-SHA256 (100,000 iterations)
- Pass the passphrase via `--passphrase` flag or `TFEP_KEY_PASSPHRASE` environment variable
- **Never commit key files to version control** — `*.pem` and `*.bin` are listed in `.gitignore`

### Key Compromise Response
1. Run `tfep-gateway rotate-key --domain your.domain` to generate a new keypair
2. Update `/.well-known/did.json` with the new DID document (mark the old key `"revoked": true`)
3. Replace `ed25519.pem` / `x25519.pem` with the new files
4. Restart the gateway
5. The old key's signatures remain verifiable during a configurable transition window

### DNSSEC
Set `identity.require_dnssec: true` in production to hard-reject DNS lookups without a validated DNSSEC chain. Without this, a DNS spoofing attack could serve a forged `_tfep` TXT record.

### API Key
Set a strong random `api.key` in `config.yaml` or via `TFEP_API_KEY`. The API is not rate-limited separately from the SMTP server — expose it only on a private network or behind a reverse proxy in production.

### Rate Limiting
The inbound SMTP server enforces token-bucket rate limits per source IP (connections/minute) and per sender DID (messages/hour). Adjust `trust.rate_limit` in config for your expected traffic volume.

### TLS
Provide a valid TLS certificate via `tls.cert_file` and `tls.key_file`. The submission server (port 587) enforces STARTTLS when a certificate is configured. The MTA port (25) offers opportunistic TLS.
