# Running TFEP Gateway from Your Desktop

You can run a TFEP gateway from a home PC or Mac without a dedicated server. This page covers every method for making it reachable — pick the one that fits your situation.

---

## Which option is right for you?

| Option | Best for | Router changes needed | Users install anything? | Cost |
|--------|----------|-----------------------|------------------------|------|
| [Port forwarding](#option-1-port-forwarding) | Full control, technical users | Yes | No | Free |
| [Tailscale](#option-2-tailscale) | Private groups (family, team) | No | Yes — Tailscale app | Free up to 100 devices |
| [ZeroTier](#option-3-zerotier) | Private groups, self-hosted control | No | Yes — ZeroTier app | Free up to 25 devices |
| [Cloudflare Tunnel + DoH](#option-4-cloudflare-tunnel--dns-over-https) | Public access, no router changes | No | No | Free |
| [Cheap VPS relay](#option-5-cheap-vps-as-a-relay) | Maximum reliability | No | No | ~$4/month |

---

## Before you start

Install and configure the gateway first — follow [DEPLOY.md](DEPLOY.md) up to the point where you have a working `config.yaml`. Then come back here to choose your connectivity method.

Enable the DNS bridge in your `config.yaml`:

```yaml
dns_bridge:
  enabled: true
  listen_addr: ":53"
  upstream: "1.1.1.1:53"   # change to your preferred DNS if you like
  gateway_ip: ""            # fill in your IP — each option below tells you what to put here
```

---

## Option 1: Port forwarding

**Best for:** Technical users who are comfortable with their router.

Your computer gets a public IP address by opening ports on your router and forwarding them to your machine.

### Step 1 — Find your local IP

- **Windows** — open Command Prompt, run `ipconfig`, look for "IPv4 Address" (e.g. `192.168.1.100`)
- **Mac** — open Terminal, run `ipconfig getifaddr en0`

Set this as `gateway_ip` in `config.yaml`.

### Step 2 — Give your computer a fixed local IP

By default your router hands out IPs that can change. Reserve a fixed one:

1. Log into your router admin panel (`192.168.1.1` or `192.168.0.1`)
2. Find DHCP reservations (sometimes called "static leases" or "address reservation")
3. Bind your computer's MAC address to a fixed IP (e.g. `192.168.1.100`)

### Step 3 — Open ports

In your router's **Port Forwarding** section, add these rules pointing to your computer's local IP:

| Port | Protocol | Purpose |
|------|----------|---------|
| 53 | UDP + TCP | DNS bridge |
| 25 | TCP | SMTP inbound email |
| 443 | TCP | HTTPS (API, DID document) |

### Step 4 — Handle your changing public IP (DDNS)

Home broadband IPs change occasionally. Use a free DDNS service so your hostname stays stable:

1. Go to [duckdns.org](https://www.duckdns.org) and sign in
2. Create a subdomain, e.g. `mygateway.duckdns.org`
3. Install the DuckDNS update client — it keeps the hostname pointed at your current public IP
4. Tell users your bridge hostname: `mygateway.duckdns.org`

Set your public IP (or DuckDNS hostname) as `gateway_ip` in `config.yaml`.

---

## Option 2: Tailscale

**Best for:** Private groups — family, a team, a community of friends. Every user installs Tailscale once.

Tailscale creates a private encrypted network between all your devices. Your gateway gets a stable private IP that works across the internet without any port forwarding or router changes.

### Setup (admin)

1. Sign up at [tailscale.com](https://tailscale.com) (free)
2. Install Tailscale on your computer and sign in
3. Note your machine's Tailscale IP (shown in the Tailscale app — looks like `100.x.x.x`)
4. Set that IP as `gateway_ip` in `config.yaml`
5. Start the gateway

### For each user

1. Install Tailscale on their device
2. Sign into your Tailscale network (you invite them via the Tailscale admin panel)
3. Set your machine's Tailscale IP as their DNS server

That's it. The `.tpt` bridge is now reachable over Tailscale. No port forwarding, no dynamic IP problem, works on every platform.

**Limit:** Users must join your Tailscale network. Not suitable for fully public access.

---

## Option 3: ZeroTier

**Best for:** Same as Tailscale, with an option to self-host the controller.

ZeroTier works similarly to Tailscale — a private mesh network, stable IPs, no port forwarding. The difference is ZeroTier lets you run your own controller (the server that manages the network) if you don't want to depend on a third party.

### Setup

1. Sign up at [zerotier.com](https://zerotier.com) or set up a self-hosted controller
2. Create a network and note the Network ID
3. Install ZeroTier on your computer, join the network
4. Note your machine's ZeroTier IP (shown in the ZeroTier app)
5. Set that IP as `gateway_ip` in `config.yaml`
6. Start the gateway

### For each user

1. Install ZeroTier and join your network ID
2. You approve them in the ZeroTier admin panel
3. They set your ZeroTier IP as their DNS

**Limit:** Same as Tailscale — users must join your ZeroTier network.

---

## Option 4: Cloudflare Tunnel + DNS over HTTPS

**Best for:** Public access with no port forwarding and no software for users to install.

The TFEP DNS bridge uses UDP, which Cloudflare Tunnel doesn't support directly. The solution is a small DNS-over-HTTPS (DoH) proxy that sits in front of the bridge. Cloudflare tunnels the HTTPS traffic; the proxy converts it back to DNS queries for the bridge.

Modern operating systems (Windows 11, iOS 14+, Android 9+, macOS 13+) all support DoH natively — users just enter a URL as their DNS, no software required.

### Step 1 — Install cloudflared

```bash
# Linux
wget https://github.com/cloudflare/cloudflared/releases/latest/download/cloudflared-linux-amd64
sudo install cloudflared-linux-amd64 /usr/local/bin/cloudflared

# Mac
brew install cloudflared
```

Log in and create a tunnel:

```bash
cloudflared tunnel login
cloudflared tunnel create tfep-gateway
```

### Step 2 — Install a DoH proxy

[dnsproxy](https://github.com/AdguardTeam/dnsproxy) by AdGuard is a simple, free proxy that accepts DoH requests and forwards them to a plain DNS server:

```bash
# Download the latest release for your platform from:
# https://github.com/AdguardTeam/dnsproxy/releases

# Run it: accept DoH on :8053, forward to the TFEP bridge on localhost:53
./dnsproxy -l 127.0.0.1 -p 8053 --https-port 8053 -u 127.0.0.1:53
```

### Step 3 — Configure the Cloudflare Tunnel

Create `~/.cloudflared/config.yml`:

```yaml
tunnel: <your-tunnel-id>
credentials-file: /home/you/.cloudflared/<tunnel-id>.json

ingress:
  - hostname: dns.yourdomain.com
    service: https://localhost:8053
  - hostname: api.yourdomain.com
    service: https://localhost:443
  - service: http_status:404
```

Point `dns.yourdomain.com` and `api.yourdomain.com` DNS to Cloudflare (follow the cloudflared DNS setup output).

### Step 4 — Start everything

```bash
tfep-gateway serve --config config.yaml &
./dnsproxy -l 127.0.0.1 --https-port 8053 -u 127.0.0.1:53 &
cloudflared tunnel run tfep-gateway
```

### For users

They configure DoH in their OS settings using the URL: `https://dns.yourdomain.com/dns-query`

- **Windows 11** — Settings → Network → DNS over HTTPS → Custom → enter the URL
- **iOS / macOS** — install a configuration profile, or use a DoH-capable app
- **Android** — Settings → Network → Private DNS → enter `dns.yourdomain.com`

No software to install. Works from anywhere.

---

## Option 5: Cheap VPS as a relay

**Best for:** Maximum reliability with no compromise — essentially turns desktop hosting into proper server hosting.

Rent a small VPS (as little as $3–5/month from providers like Hetzner, Vultr, or DigitalOcean). Use it as a public-facing relay that forwards traffic to your home machine.

This means:
- The VPS has a stable public IP — no DDNS, no dynamic IP issues
- Your home machine does the actual work
- If your home machine is offline, only the service is down — not the IP

### Setup

On the VPS, use `iptables` to forward traffic to your home IP:

```bash
# Replace 1.2.3.4 with your home public IP
sudo iptables -t nat -A PREROUTING -p udp --dport 53 -j DNAT --to-destination 1.2.3.4:53
sudo iptables -t nat -A PREROUTING -p tcp --dport 25 -j DNAT --to-destination 1.2.3.4:25
sudo iptables -t nat -A PREROUTING -p tcp --dport 443 -j DNAT --to-destination 1.2.3.4:443
sudo iptables -t nat -A POSTROUTING -j MASQUERADE
```

Set `gateway_ip` in `config.yaml` to the VPS's public IP. Users connect to the VPS; it transparently forwards everything to your desktop.

Alternatively, run the full gateway on the VPS instead and skip the home machine entirely — often simpler and just as cheap.

---

## Telling users how to join

Once your gateway is running, share:

1. Your bridge IP or hostname (or DoH URL for Option 4)
2. A link to [USER_GUIDE.md](USER_GUIDE.md)

They change their DNS once and they're on the network.

---

## Common issues

**ISP blocks port 25**
Most home ISPs block inbound SMTP. Options: use port 2525 instead (update `smtp.listen_addr` in config.yaml), use Option 5 (VPS relay), or contact your ISP to unblock it.

**Gateway is reachable but `.tpt` names don't resolve**
Check that `dns_bridge.enabled` is `true` and `registry.enabled` is `true` in config.yaml. Verify the bridge is listening: `netstat -an | grep :53`.

**Computer goes to sleep**
Disable sleep/hibernate for the computer running the gateway, or the DNS bridge goes offline when it sleeps.
