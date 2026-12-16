# Power Tools (`agy-powertools`) Account Switching Backend Guide

In addition to **Cockpit Tools**, the Multigravity gateway now supports **[Antigravity Power Tools (`WhiteBr1ck/agy-powertools`)](https://github.com/WhiteBr1ck/agy-powertools)** as an optional local multi-account listing and switching backend.

Integration happens entirely inside the Go gateway with **zero UI changes** across Web, Desktop Web, iOS, and Android—existing `/api/v1/cockpit/*` quota panels, one-tap account switching, and threshold auto-switch work immediately on already-shipped clients.

---

## 1. Backend Selection & Priority Rules

Multigravity uses a **single active backend** at a time (accounts from Cockpit Tools and Power Tools are never merged into one pool), controlled by `MGY_ACCOUNT_BACKEND`:

| `MGY_ACCOUNT_BACKEND` | Behavior |
| :--- | :--- |
| Unset / `auto` (default) | **Deterministic priority: `Cockpit Tools > Power Tools`**.<br/>• Only Cockpit Tools installed → uses Cockpit Tools.<br/>• Only Power Tools installed → automatically uses Power Tools.<br/>• **Both installed** → stays on Cockpit Tools until you explicitly set `MGY_ACCOUNT_BACKEND=powertools`. |
| `powertools` | **Strictly uses Power Tools.** Never falls back to Cockpit Tools and never modifies Cockpit Tools' `config.json`. |
| `cockpit` | **Strictly uses Cockpit Tools.** Never falls back to Power Tools. |

> Note: `MULTIGRAVITY_ACCOUNT_BACKEND` is also accepted as an alias (`MGY_ACCOUNT_BACKEND` takes precedence).

---

## 2. How to Enable Power Tools Backend

### Step 1: Save Accounts in Power Tools on Desktop
Sign in and save your accounts via Power Tools inside Antigravity Desktop so the local account manifest exists:
- Default path: `~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json`
- Custom path override (optional): `AGY_POWERTOOLS_DATA_DIR=/path/to/agy-powertools`

### Step 2: Set `MGY_ACCOUNT_BACKEND=powertools` in `.env`

Edit your persistent gateway `.env` file (`~/.multigravity/.env` on macOS/Linux, `%USERPROFILE%\.multigravity\.env` on Windows, or your custom `MULTIGRAVITY_ENV`):

```bash
# Use Power Tools as the local multi-account & switching backend
MGY_ACCOUNT_BACKEND=powertools

# (Optional) Only required if your agy-powertools data directory is non-default
# AGY_POWERTOOLS_DATA_DIR=/Users/yourname/.gemini/antigravity/plugin_data/agy-powertools
```

Or pass it directly for a quick test:

```bash
MGY_ACCOUNT_BACKEND=powertools mgy
```

### Step 3: Restart Gateway & Verify

Restart `mgy` (or `mgy service restart` if installed as a background service), then run:

```bash
mgy cockpit status
```

Confirm it reports:
- `MGY_ACCOUNT_BACKEND=powertools -> Power Tools`
- The count of loaded Power Tools accounts, switchable backups, and OS credential vault readiness.

---

## 3. Architecture & Security Guarantees

Power Tools does not expose a local HTTP/WS switching endpoint; Multigravity interoperates directly with its open-source manifest and OS-native credential vault format:

1. **Zero Plaintext Tokens / Zero Leakage**:
   - `accounts.json` contains only non-secret metadata (email, alias, tier, cached quota buckets, and 12-char SHA-256 fingerprints)—never OAuth tokens.
   - Tokens stay inside the OS credential vault and only live transiently in gateway memory during a switch. Secrets are never returned in HTTP/WS/E2EE payloads, never passed in process `argv`, and redacted from error logs.
2. **Native OS Credential Vault Support**:
   - **macOS**: Reads/writes Login Keychain (`agy-powertools-account/<id>` ↔ `gemini/antigravity`). Payloads `< 3800` bytes use `/usr/bin/security -i` over stdin; payloads `>= 3800` bytes (or fallback) use non-interactive JXA `Security.framework` over stdin—avoiding `security -i`'s 4096-byte interactive buffer limit and preserving Google's Antigravity Team ID partition ACL (`teamid:EQHXZ8M8AV`). This upgraded macOS Keychain writer is also shared with Cockpit Tools.
   - **Windows**: Uses native `advapi32.dll` (`CredReadW` / `CredWriteW` / `CredFree`) for `agy-powertools:account:<id>` and `gemini:antigravity` (zero PowerShell dependency, immune to `ConstrainedLanguage` restrictions), and clears `<userData>/credential-user-scope`.
   - **Linux**: Uses `secret-tool` over stdin (`service=agy-powertools-account username=<id>` and `service=gemini username=antigravity`; requires `libsecret-tools` and an active desktop keyring session).
3. **Anti-Chimera Protections & Clean State Sync**:
   - Refuses to race when Power Tools has an active `pendingSwitch`, or when the target account is `disabled`, `quarantined`, or missing a saved credential;
   - Pre-validates target credential email and `credHash` before quitting Antigravity;
   - Quits Antigravity & `language_server` cleanly first, best-effort backs up the outgoing account's active credential if rotated and non-conflicting, restores the target blob verbatim, and verifies readback hash;
   - Syncs `app_storage.json` onboarding keys, `~/.gemini/jetski-standalone-oauth-token` (keeping `agy` CLI aligned), and Power Tools' `accounts.json` (`activeId`, `lastUsedAtMs`, clearing `pendingSwitch`) atomically (`0600`) while preserving all unknown fields;
   - Relaunches Antigravity and verifies the live email via `LanguageServerService/GetUserStatus`.
4. **Zero Background Polling**:
   - Backup quotas come from Power Tools' local snapshot with local expired-window replenishment (`resetTimeMs <= now` → 100%). The gateway never polls Google APIs directly for backups.
5. **Strict Profile Isolation**:
   - Account switching remains fail-closed (`COCKPIT_PROFILE_ISOLATED`) under `--profile`, `--antigravity-data-dir`, or `MGY_STRICT_DATA_DIR=1`.

---

## 4. Troubleshooting

- **Both tools installed, still seeing Cockpit Tools**: Default `auto` mode prefers `Cockpit Tools > Power Tools`. Add `MGY_ACCOUNT_BACKEND=powertools` to `~/.multigravity/.env`, restart `mgy`, and check `mgy cockpit status`.
- **`KEYCHAIN_WRITE_FAILED`**: On macOS, ensure your Login Keychain is unlocked (locked headless SSH sessions block Keychain access). On Linux, verify `secret-tool` is installed and your desktop Secret Service is unlocked.
- **Account missing from mobile backup list**: Accounts marked `disabled`, `quarantined`, or `hasCredential: false` in Power Tools are filtered from backup candidates so neither manual taps nor Auto-Switch hit broken slots. Re-enable or re-sign in to that account in Power Tools on desktop.
- **Switching back to Cockpit Tools**: Remove `MGY_ACCOUNT_BACKEND` from `.env` (returns to `auto`) or set `MGY_ACCOUNT_BACKEND=cockpit`, then restart `mgy`.
