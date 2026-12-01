# Security Policy

## Supported Versions

Security fixes are shipped on the latest minor release line across the Go gateway (`mgy`), iOS, Android, and Web clients:

| Version | Supported |
| :--- | :---: |
| `1.3.x` (latest) | :white_check_mark: |
| `< 1.3.0` | :x: (please upgrade to the latest release) |

## Reporting a Vulnerability

Please **do not** open a public GitHub issue for security vulnerabilities.

Instead, report vulnerabilities privately through either channel:

1. **GitHub Private Vulnerability Reporting (preferred)**:  
   https://github.com/GHSaiMo/antigravity-mobile/security/advisories/new
2. **Direct email**:  
   `taojiuzhen@gmail.com` with subject prefix `[Security] Multigravity`

Please include:
- Affected component (`gateway/mgy`, `relay`, `ios`, `android`, `web`, or `cloudflare-apns-worker`) and version/commit
- Steps to reproduce or proof of concept
- Potential security impact

We aim to acknowledge reports within **48 hours** and coordinate a fix and disclosure timeline once validated.

## Security Architecture Highlights

- **Local-first & zero cloud storage**: All conversations, files, and pairing secrets stay on your own computer and paired devices.
- **Zero-knowledge E2EE relay (`mgy-e2ee-v1`)**: When connecting outside LAN, all HTTP and WebSocket traffic is end-to-end encrypted between the client and your local `mgy` gateway; relay nodes forward opaque ciphertext only.
- **Stateless APNs relay**: The optional push relay keeps no database and stores no user message payloads.
- **Verified releases**: GitHub Release artifacts publish `checksums.txt` (SHA-256) and Android direct APKs are signed with a pinned private release key (SHA-256 fingerprint verified in CI and in-app self-updater).
