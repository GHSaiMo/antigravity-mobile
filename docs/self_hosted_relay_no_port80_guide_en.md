# Multigravity (`mgy`) Self-Hosted Relay Without Port 80 (DNS-01 / 443 ALPN / Custom Port / Free Domains)

> 🌐 [简体中文](self_hosted_relay_no_port80_guide.md) | **English**  
> 📘 Main Guide: [Self-Hosted Relay (BYO-Relay) Configuration Guide](self_hosted_relay_guide_en.md)

Even if your VPS, NAT instance, or home ISP **blocks inbound TCP port 80** (or blocks **both port 80 and port 443**), you can still run your own zero-knowledge E2EE Multigravity relay (`mgy-relay`).

Port 80 is only required for ACME **HTTP-01** certificate validation. By switching certificate issuance to **DNS-01** (or **TLS-ALPN-01** over port 443) and configuring `mgy-relay` for native TLS termination—on port 443 or any open high port such as `8443`—you never need port 80.

---

## Table of Contents

1. [Choosing Your Path](#1-choosing-your-path)
2. [Step 1: Configure Dual-Hostname DNS (Including Free Domains)](#2-step-1-configure-dual-hostname-dns-including-free-domains)
3. [Step 2: Issue & Install TLS Certificates Without Port 80](#3-step-2-issue--install-tls-certificates-without-port-80)
4. [Step 3: Deploy `mgy-relay` (Docker Native TLS / Custom Port / Bare-Metal)](#4-step-3-deploy-mgy-relay-docker-native-tls--custom-port--bare-metal)
5. [Step 4: Issue an Offline Token & Configure Desktop `mgy`](#5-step-4-issue-an-offline-token--configure-desktop-mgy)
6. [Step 5: End-to-End Verification & Mobile Pairing](#6-step-5-end-to-end-verification--mobile-pairing)
7. [Troubleshooting (FAQ)](#7-troubleshooting-faq)

---

## 1. Choosing Your Path

Pick the option that matches your server's open inbound ports:

| Option | Port Availability | Certificate Challenge | Deployment Model | Notes |
| :--- | :--- | :--- | :--- | :--- |
| **Option 1 (Recommended)** | Port 80 blocked, or **both 80 & 443 blocked** (NAT VPS / home broadband) | **`acme.sh` + DNS-01** | Docker `mgy-relay` native TLS (mapped to `443` or high port e.g. `8443`) | Zero inbound port needed for issuance; supports wildcards; zero-downtime `SIGHUP` cert reload |
| **Option 2 (Zero-Config)** | **Only 80 blocked; public 443 open**, no DNS API wanted | **Caddy automatic TLS-ALPN-01** | Caddy on 443 reverse-proxying to `127.0.0.1:8443` | Caddy falls back to 443 TLS-ALPN-01 automatically when port 80 is unreachable (explicit hostnames only) |
| **Option 3 (Minimal)** | **Only 80 blocked; public 443 open**, no DNS API | **`acme.sh --alpn`** | `mgy-relay` native TLS on `443` | Port 443 must be briefly free during issuance/renewal; prefer Option 1 or Option 2 for unattended renewal |

> **Minimum versions**: Desktop gateway `mgy >= v1.2.8` and iOS / Android app `>= v1.2.8` (latest stable release recommended).

---

## 2. Step 1: Configure Dual-Hostname DNS (Including Free Domains)

`mgy-relay` routes traffic by the HTTP `Host` header and reserves every control host so it cannot be reused as a tunnel domain. Configure **two distinct hostnames** pointing to your VPS public IP (`example.com` below is a placeholder):

| Role | Example Hostname | DNS Record | Purpose |
| :--- | :--- | :--- | :--- |
| **Control host** | `ctl.example.com` | `A` / `AAAA` → VPS IP | Desktop `mgy` reverse tunnel (`/_mgy_tunnel`) and `/healthz` |
| **Tunnel host** | `dev.example.com` | `A` / `AAAA` → VPS IP | Mobile / Web public URL embedded in pairing QR codes |

### Free Domain & Cloudflare Notes

1. **Why raw IP addresses do not work**: Multigravity enforces HTTPS/WSS. A bare IP fails TLS hostname verification unless backed by a trusted IP certificate, and cannot satisfy the two-distinct-`Host` separation between control and tunnel traffic.
2. **Free domains that only grant a single hostname**:
   - If your DNS provider lets you create child subdomains (`ctl.` and `dev.`), configure both records above.
   - If your free DDNS provider only gives a single non-subdividable hostname, register **two separate free hostnames** (one for control, one for tunnel) and set `MGY_RELAY_ALLOWED_SUFFIXES: ""` on the relay server.
3. **Disable Cloudflare proxy (orange cloud)**: If your domain uses Cloudflare DNS, set both records to **DNS Only (grey cloud)** so mobile traffic connects directly to your VPS without extra proxy latency or WebSocket limits.

---

## 3. Step 2: Issue & Install TLS Certificates Without Port 80

Create the certificate directory on your VPS first. The official `ghcr.io/ghsaimo/mgy-relay` container runs as non-root UID **`65532`**, so set ownership up front to prevent `permission denied` errors:

```bash
sudo mkdir -p /opt/mgy-relay/certs
sudo chown -R 65532:65532 /opt/mgy-relay/certs
```

### Path A: DNS-01 (Recommended — Works Even If Both 80 & 443 Are Blocked)

1. **Install `acme.sh` and select Let's Encrypt as the default CA**:
   ```bash
   curl https://get.acme.sh | sh -s email=you@example.com
   source ~/.bashrc
   ~/.acme.sh/acme.sh --set-default-ca --server letsencrypt
   ```

2. **Issue a single certificate covering both hostnames via DNS API**:

   - **Cloudflare DNS** (create a scoped API Token with `Zone:DNS:Edit`):
     ```bash
     export CF_Token="replace_with_your_cloudflare_api_token"
     ~/.acme.sh/acme.sh --issue --dns dns_cf \
       -d ctl.example.com \
       -d dev.example.com
     ```
     > For multi-computer setups, you can also issue a wildcard certificate: `-d ctl.example.com -d "*.mgy.example.com"`.

   - **Other popular free/managed DNS providers** (swap the env var and `--dns` flag):
     | Provider | Environment Variable(s) | `--dns` Flag |
     | :--- | :--- | :--- |
     | **DuckDNS** | `export DuckDNS_Token="your_token"` | `--dns dns_duckdns` |
     | **deSEC** | `export DEDYN_TOKEN="your_token"` | `--dns dns_desec` |
     | **ClouDNS** | `export CLOUDNS_AUTH_ID="..."`<br/>`export CLOUDNS_AUTH_PASSWORD="..."` | `--dns dns_cloudns` |
     | **Alibaba Cloud DNS** | `export Ali_Key="..."`<br/>`export Ali_Secret="..."` | `--dns dns_ali` |
     | **DNSPod** | `export DP_Id="..."`<br/>`export DP_Key="..."` | `--dns dns_dp` |

3. **Install certificates with zero-downtime `SIGHUP` reload**:
   `mgy-relay` reloads TLS certificates in-place upon receiving `SIGHUP` without dropping active tunnels:
   ```bash
   ~/.acme.sh/acme.sh --install-cert -d ctl.example.com \
     --fullchain-file /opt/mgy-relay/certs/fullchain.pem \
     --key-file       /opt/mgy-relay/certs/privkey.pem \
     --reloadcmd      "chown 65532:65532 /opt/mgy-relay/certs/*.pem && chmod 640 /opt/mgy-relay/certs/privkey.pem && docker kill -s HUP mgy-relay 2>/dev/null || true"
   ```
   > On bare-metal `systemd` deployments, replace the final command with `systemctl kill -s HUP mgy-relay`.

---

### Path B: TLS-ALPN-01 (Port 80 Blocked, Public Port 443 Open, No DNS API)

- **B1 (Easiest): Caddy reverse proxy**  
  Add both hostnames to `/etc/caddy/Caddyfile`:
  ```caddyfile
  ctl.example.com, dev.example.com {
      reverse_proxy 127.0.0.1:8443
  }
  ```
  Reload Caddy (`sudo systemctl reload caddy`). When port 80 is unreachable, Caddy automatically validates via **TLS-ALPN-01 on port 443**. Keep `mgy-relay` bound to `127.0.0.1:8443:8443` with empty `MGY_RELAY_TLS_CERT` / `MGY_RELAY_TLS_KEY` (see [Main Guide §2.0](self_hosted_relay_guide_en.md#20-quick-start-with-pre-built-docker-image-recommended)).

- **B2 (No reverse proxy): `acme.sh --alpn` + native TLS**  
  With port 443 temporarily free:
  ```bash
  ~/.acme.sh/acme.sh --issue --alpn \
    -d ctl.example.com \
    -d dev.example.com
  ```
  Then run the same `--install-cert` command from Path A Step 3.
  > Note: `--alpn` renewal requires briefly binding port 443 every 60 days (`--pre-hook "docker stop mgy-relay"` / `--post-hook "docker start mgy-relay"`). For hands-off renewals, prefer **Path A (DNS-01)** or **Path B1 (Caddy)**.

---

## 4. Step 3: Deploy `mgy-relay` (Docker Native TLS / Custom Port / Bare-Metal)

### 4.1 Official Docker Compose with Native TLS (Recommended)

1. Generate a 256-bit HMAC signing secret:
   ```bash
   openssl rand -hex 32
   ```

2. Create `/opt/mgy-relay/docker-compose.yml`:
   ```yaml
   services:
     mgy-relay:
       image: ghcr.io/ghsaimo/mgy-relay:latest
       container_name: mgy-relay
       restart: unless-stopped
       ports:
         # Case 1: Public port 443 available
         - "443:8443"
         # Case 2: Both 80 and 443 blocked (NAT VPS / home ISP) — map any open high port instead:
         # - "8443:8443"
       volumes:
         - /opt/mgy-relay/certs:/certs:ro
       environment:
         MGY_RELAY_SIGNING_SECRET: "replace_with_your_64_hex_secret"
         MGY_RELAY_CONTROL_HOSTS: "ctl.example.com"
         # Must override default .jiuge.space; set "" if your two free domains have different suffixes
         MGY_RELAY_ALLOWED_SUFFIXES: ".example.com"
         MGY_RELAY_LISTEN: ":8443"
         MGY_RELAY_TLS_CERT: "/certs/fullchain.pem"
         MGY_RELAY_TLS_KEY: "/certs/privkey.pem"
   ```

3. Start the container and verify `/healthz`:
   ```bash
   cd /opt/mgy-relay
   docker compose up -d
   docker compose ps

   # Standard port 443:
   curl -s https://ctl.example.com/healthz

   # Custom port (example: 8443):
   curl -s https://ctl.example.com:8443/healthz
   ```
   A JSON payload with `"service":"mgy-relay","status":"ok"` confirms both the relay and TLS certificate are active.

### 4.2 Bare-Metal `systemd` Option

If running the `mgy-relay` binary directly (see [Main Guide §2.1–2.4](self_hosted_relay_guide_en.md#21-build-the-mgy-relay-binary-non-docker--bare-metal)), set `/etc/mgy-relay/relay.env`:

```env
MGY_RELAY_SIGNING_SECRET=replace_with_your_64_hex_secret
MGY_RELAY_CONTROL_HOSTS=ctl.example.com
MGY_RELAY_ALLOWED_SUFFIXES=.example.com
# Use :443 when open, or any open high port such as :8443
MGY_RELAY_LISTEN=:443
MGY_RELAY_TLS_CERT=/opt/mgy-relay/certs/fullchain.pem
MGY_RELAY_TLS_KEY=/opt/mgy-relay/certs/privkey.pem
```

---

## 5. Step 4: Issue an Offline Token & Configure Desktop `mgy`

### 5.1 Issue the Offline Token on Your VPS

- **Standard port 443**:
  ```bash
  docker compose run --rm mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com/_mgy_tunnel
  ```

- **Custom port (example: `8443`)**:
  ```bash
  docker compose run --rm mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com:8443/_mgy_tunnel
  ```
  > ⚠️ Always pass the **bare hostname** (`dev.example.com`, without `:8443`) to `--domain`. Specify the port in `MGY_CUSTOM_RELAY_PUBLIC_URL` in the next step.

### 5.2 Add to Desktop `.env` and Restart `mgy`

Edit `~/.multigravity/.env` (macOS/Linux) or `%USERPROFILE%\.multigravity\.env` (Windows):

- **Standard port 443**:
  ```env
  MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
  MGY_CUSTOM_RELAY_TOKEN=mgyr1.paste_your_token_here
  MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
  ```

- **Custom port (example: `8443`)**:
  ```env
  MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com:8443/_mgy_tunnel
  MGY_CUSTOM_RELAY_TOKEN=mgyr1.paste_your_token_here
  # Required for non-443 ports so pairing QR codes include the port
  MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com:8443
  ```

Restart `mgy` (or run `mgy service restart`) and confirm the startup log reports `[BYO-Relay]` connected.

---

## 6. Step 5: End-to-End Verification & Mobile Pairing

1. Run two end-to-end checks (append `:8443` if using a custom port):
   ```bash
   # 1. active_tunnels should be 1
   curl -s https://ctl.example.com/healthz

   # 2. Plaintext probe MUST return HTTP 426 e2ee_required (proves tunnel & E2EE guard are working)
   curl -i https://dev.example.com/api/v1/version
   ```
2. Run `mgy pair` on your computer, open the Multigravity mobile app → host picker → **+ Add Host**, and scan the QR code.
3. Disable Wi-Fi on your phone (use 5G/4G), send a test message, and verify `total_streams` increases in `/healthz`.

---

## 7. Troubleshooting (FAQ)

1. **`open /certs/privkey.pem: permission denied` on container start**:
   - The container runs as UID `65532`. Fix ownership on the host:
     ```bash
     sudo chown -R 65532:65532 /opt/mgy-relay/certs
     sudo chmod 640 /opt/mgy-relay/certs/privkey.pem
     sudo chmod 644 /opt/mgy-relay/certs/fullchain.pem
     docker compose restart mgy-relay
     ```
2. **TLS handshake fails when connecting via raw IP**:
   - Expected. `mgy-relay` requires HTTPS/WSS and routes by `Host` header across two distinct hostnames; raw IP connections are not supported.
3. **`403 domain_not_allowed`**:
   - Ensure `MGY_RELAY_ALLOWED_SUFFIXES` overrides `.jiuge.space` (or is explicitly set to `""` when using two differently suffixed free domains) and that your control host and tunnel host are not identical.
4. **Desktop connects on custom port (e.g. `8443`), but mobile pairing URL drops the port**:
   - Explicitly set `MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com:8443` in `~/.multigravity/.env`, restart `mgy`, and re-scan `mgy pair`.
5. **Does a foreign free domain's DNS increase chat latency?**
   - Usually **no**. DNS lookup only happens when establishing a connection and is cached locally per TTL; once connected, traffic flows directly to your VPS IP. Actual latency is governed by the network route to your VPS and the stability of the DNS provider.
6. **Testing `SIGHUP` certificate hot reload**:
   ```bash
   docker kill -s HUP mgy-relay
   docker logs --tail 20 mgy-relay
   ```
   Look for `TLS certificates reloaded via SIGHUP`.
