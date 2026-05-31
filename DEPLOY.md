# Deploying TFEP Gateway

This guide covers everything needed to get a TFEP gateway running in production — from key generation to a live, verified installation.

---

## Prerequisites

Before you start you need:

- A Linux server (VPS or dedicated) with a public IP address
- A domain name you control (e.g. `example.com` or `alice.tpt`)
- Ports **25** (SMTP) and **443** (HTTPS for DID document) open in your firewall
- DNS access to add TXT and MX records for your domain
- Go 1.22+ **or** Docker installed on the server

---

## Step 1 — Generate your keys

Run this once on the server (or on your local machine and copy the files over):

```bash
tfep-gateway keygen --domain example.com --passphrase "your-strong-passphrase"
```

This creates two files in the current directory:

| File | Contents |
|------|----------|
| `ed25519.pem` | Your signing key (keep safe, never share) |
| `x25519.pem` | Your encryption key (keep safe, never share) |

It also prints:
- A ready-to-publish **DID document** — save this as `/.well-known/did.json` on your web server
- A **DNS TXT record** — add this to your domain's DNS

**Back up both key files before continuing.** If you lose them you cannot rotate or transfer your identity.

---

## Option A: Docker (recommended)

### 1. Edit `config.yaml`

Copy the provided [`config.yaml`](config.yaml) and fill in your values:

```yaml
domain: "example.com"          # your domain

smtp:
  listen_addr: ":25"           # change from :2525 to :25 for production

tls:
  cert_file: "/data/cert.pem"  # path inside the container
  key_file:  "/data/key.pem"

identity:
  did: "did:web:example.com"
  priv_key_file: "/data/ed25519.pem"
  x25519_file:   "/data/x25519.pem"   # update from default x25519.bin

store:
  path: "/data/tfep.db"
```

### 2. Edit `docker-compose.yml`

Open [`docker-compose.yml`](docker-compose.yml) and:
- Change `"2525:2525"` to `"25:25"`
- Add your TLS cert/key to the volumes list
- Update the `x25519.bin` volume mount to `x25519.pem`

```yaml
ports:
  - "25:25"
volumes:
  - ./config.yaml:/data/config.yaml:ro
  - ./ed25519.pem:/data/ed25519.pem:ro
  - ./x25519.pem:/data/x25519.pem:ro
  - ./cert.pem:/data/cert.pem:ro
  - ./key.pem:/data/key.pem:ro
  - tfep-data:/data
```

### 3. Start the gateway

```bash
docker compose up -d
```

Check it's running:

```bash
docker compose logs -f
docker compose ps
```

---

## Option B: Binary + systemd

### 1. Build the binary

```bash
git clone https://github.com/tfep/tfep-gateway
cd tfep-gateway
go build -o tfep-gateway ./cmd/tfep-gateway
```

### 2. Install

```bash
# Create a dedicated user
sudo useradd --system --no-create-home --shell /usr/sbin/nologin tfep

# Install the binary
sudo install -m 755 tfep-gateway /opt/tfep-gateway/tfep-gateway

# Create directories
sudo mkdir -p /etc/tfep-gateway /var/lib/tfep-gateway
sudo chown tfep:tfep /var/lib/tfep-gateway

# Copy keys and config
sudo cp ed25519.pem x25519.pem /etc/tfep-gateway/
sudo cp config.yaml /etc/tfep-gateway/config.yaml
sudo chown -R root:tfep /etc/tfep-gateway
sudo chmod 640 /etc/tfep-gateway/ed25519.pem /etc/tfep-gateway/x25519.pem
```

### 3. Edit `/etc/tfep-gateway/config.yaml`

Same as the Docker section — set your domain, DID, key paths, and TLS files. Update `x25519_file` to `x25519.pem` and `listen_addr` to `:25`.

### 4. Enable the systemd service

```bash
sudo cp tfep-gateway.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now tfep-gateway
```

Check status:

```bash
sudo systemctl status tfep-gateway
sudo journalctl -u tfep-gateway -f
```

---

## DNS setup

Add these records to your domain (exact steps vary by registrar):

### Required

```
# Mail exchanger — points SMTP senders to your gateway
MX    example.com         10  mail.example.com

# A record for the MX hostname
A     mail.example.com        <your-server-ip>

# TFEP capability record
TXT   _tfep.example.com   "v=TFEP1; did=did:web:example.com; policy=bridge; pow=0; caps=v1,enc,pow"

# SPF — authorize your server to send mail for this domain
TXT   example.com         "v=spf1 a mx ~all"
```

### DID document

Host the JSON output from `keygen` at:

```
https://example.com/.well-known/did.json
```

This must be reachable over HTTPS with a valid TLS certificate. The gateway can serve this automatically once TLS is configured (it's part of the REST API on port 443).

---

## TLS

Use [Certbot](https://certbot.eff.org/) to get a free Let's Encrypt certificate:

```bash
sudo apt install certbot
sudo certbot certonly --standalone -d example.com
```

Certificates are written to:
- `/etc/letsencrypt/live/example.com/fullchain.pem` → use as `cert_file`
- `/etc/letsencrypt/live/example.com/privkey.pem` → use as `key_file`

Certbot auto-renews certificates. After renewal, restart the gateway:

```bash
# Add to /etc/letsencrypt/renewal-hooks/deploy/tfep.sh
systemctl restart tfep-gateway
# or for Docker:
# docker compose restart
```

---

## Firewall

Open the minimum required ports:

```bash
sudo ufw allow 25/tcp    # SMTP inbound
sudo ufw allow 443/tcp   # HTTPS (DID document + REST API)
sudo ufw allow 22/tcp    # SSH (if not already open)
sudo ufw enable
```

If you're running the DNS bridge for `.tpt` resolution, also open:

```bash
sudo ufw allow 53/udp    # DNS bridge
sudo ufw allow 53/tcp
```

---

## Verify it's working

Run these checks after deployment:

```bash
# 1. Check your TFEP capability record is live
dig _tfep.example.com TXT
# Expected: "v=TFEP1; did=did:web:example.com; ..."

# 2. Check your DID document is reachable
curl https://example.com/.well-known/did.json
# Expected: JSON with verificationMethod entries

# 3. Check your MX record
dig example.com MX
# Expected: 10 mail.example.com (or your gateway hostname)

# 4. Send a test message to yourself
tfep-gateway send \
  --config /etc/tfep-gateway/config.yaml \
  --to you@example.com \
  --type personal \
  --subject "Test" \
  --body "Gateway is working."

# 5. Check it arrived
tfep-gateway queue list --config /etc/tfep-gateway/config.yaml
```

---

## Key rotation

When you need to rotate keys (scheduled or after a suspected compromise):

```bash
# 1. Generate new keys alongside the old ones
tfep-gateway keygen --domain example.com --passphrase "new-passphrase"
# Outputs: ed25519.new.pem, x25519.new.pem

# 2. Update /.well-known/did.json with the new DID document printed above
#    (old keys should appear as revoked: true in the document)

# 3. Replace the key files
sudo cp ed25519.new.pem /etc/tfep-gateway/ed25519.pem
sudo cp x25519.new.pem  /etc/tfep-gateway/x25519.pem

# 4. Restart the gateway
sudo systemctl restart tfep-gateway
```

Allow 24 hours for the DID document update to propagate before removing old keys from the document.

---

## Backup

Back up these items regularly:

| What | Where | Notes |
|------|-------|-------|
| SQLite database | `store.path` in config (default `tfep.db`) | Contains messages, permits, contacts |
| Ed25519 key | `identity.priv_key_file` | Loss means you can't rotate or transfer |
| X25519 key | `identity.x25519_file` | Loss breaks inbound encryption |
| `config.yaml` | `/etc/tfep-gateway/config.yaml` | |

Minimal backup script:

```bash
#!/bin/bash
DATE=$(date +%Y%m%d)
tar czf tfep-backup-$DATE.tar.gz \
  /etc/tfep-gateway/config.yaml \
  /etc/tfep-gateway/ed25519.pem \
  /etc/tfep-gateway/x25519.pem \
  /var/lib/tfep-gateway/tfep.db
```

Run this daily via cron and store backups off-server.
