# Multigravity CLI `--json` Contract (v1)

This document defines the stable machine-readable CLI contract (`schema_version: 1`) for external callers such as scripts, automation, and community companion desktop clients wrapping the official `mgy` binary.

---

## 1. Public Contract vs. Internal Implementation

- **Public stable contract (`schema_version: 1`)**: CLI subcommands, flags, JSON envelope layout, exit-code semantics, `error.code` values, and `capabilities[]` entries documented here.
- **Internal implementation details (not part of the contract)**: Gateway loopback HTTP endpoints (e.g., `/api/v1/admin/*`, `/api/v1/auth/session`) and private runtime/lock files under `~/.multigravity/` remain internal to `mgy` and may evolve freely. External callers must interact strictly through `mgy ... --json`.
- **Evolution rules**:
  - Within `schema_version: 1`, changes are additive only: existing field names, types, and semantics are never broken.
  - Callers must ignore unknown JSON fields, branch on `error.code` (never on localized `error.message`), and probe feature support via `mgy version --json` (`data.capabilities`).

---

## 2. Global Flags, Output Stream & Envelope

### Global Pre-Parsed Flags
The following flags are extracted **before** `.env` loading (`config.LoadDotEnv()`) and work before or after the subcommand (including after positional arguments, up to `--`):

- `--json` / `-json`: Enable machine-readable JSON mode.
- `--data-dir <path>` / `-data-dir <path>`: Override `MULTIGRAVITY_DATA_DIR` for this invocation before reading `.env`, `admin_token`, `auth_store.json`, and log paths.
- `--profile <name>` / `-profile <name>`: Run or target an isolated multi-instance profile (`~/.multigravity/profiles/<name>`, unless `--data-dir` is also specified), enabling strict fail-closed Antigravity discovery, persisted per-profile port selection, and `<Hostname> · <name>` host naming (env: `MGY_PROFILE`).
- `--antigravity-data-dir <path>` / `-antigravity-data-dir <path>`: Pin upstream Antigravity discovery and data paths strictly (fail-closed) to a specific Antigravity data directory or ParaGravity profile root (env: `MGY_ANTIGRAVITY_DATA_DIR`).
- `--host-name <name>` / `-host-name <name>`: Override the gateway display name (`MGY_GATEWAY_NAME`) shown in mobile Multi-Host switcher and push notifications.

### Output Stream & Silence Rules (`--json`)
- **Single-line UTF-8 JSON on `stdout`**: Both success (`ok: true`) and structured failure (`ok: false`) emit exactly one compact UTF-8 JSON line to `stdout` (no BOM, no ANSI colors, no banners or hints).
- **`stderr` reserved for unrecoverable crashes/panics**: In `--json` mode, `log`, `slog`, `flag.FlagSet`, and progress writers are silenced to `io.Discard`.
- **Exit codes**: `0` indicates `ok: true`; non-zero (`1`) indicates `ok: false`. Note that `mgy status --json` observing an offline gateway is a valid query result and returns `ok: true` with exit code `0`.

### Envelope Format

Success:
```json
{"schema_version":1,"command":"status","ok":true,"data":{}}
```

Failure:
```json
{"schema_version":1,"command":"status","ok":false,"error":{"code":"invalid_args","message":"...","retry_after_seconds":null}}
```

### Stable `error.code` Enum
- `invalid_args`
- `gateway_offline`
- `unauthorized`
- `not_found`
- `conflict`
- `timeout`
- `rate_limited` (populates integer `retry_after_seconds` when known)
- `package_managed`
- `binary_locked`
- `elevation_required`
- `network_error`
- `internal_error`

---

## 3. Capabilities & Rollout Status

External callers discover supported contract features from `mgy version --json` → `data.capabilities`:

| Capability | Status | Commands Covered |
| :--- | :--- | :--- |
| `envelope.v1` | Implemented | Global `--json`, `--data-dir`, single-line stdout envelope & error codes |
| `version.v1` | Implemented | `mgy version --json` |
| `status.v1` | Implemented | `mgy status --json` (including `--no-service`, `--port`) |
| `stop.v1` | Implemented | Single-instance lock, runtime metadata auto-discovery, `mgy stop --json`, `mgy service uninstall --json` |
| `pair.v1` | Implemented | `mgy pair --json` (quiet gateway QR), `mgy pair --hub --json`, & `mgy pair --wait-session <id> --json` |
| `devices.v1` | Implemented | `mgy list --json`, `mgy clear <id\|--all --yes> --json` |
| `update.v1` | Implemented | `mgy update --check --json`, `mgy update --json` |
| `instances.v1` | Implemented | `mgy instances --json` (local read-only inventory of default, `--profile`, and ParaGravity instances) |
| `send.v1` | Implemented | `mgy send <conversation-id> (<message> \| --stdin) [--mode queue\|interrupt\|auto] --json` |

---

## 4. Implemented Commands (v1)

### `mgy version --json`

Returns build version, platform, resolved binary path, offline install source, and active contract capabilities.

```json
{
  "schema_version": 1,
  "command": "version",
  "ok": true,
  "data": {
    "version": "1.3.4-beta.1",
    "os": "windows",
    "arch": "amd64",
    "binary_path": "C:\\Users\\alice\\.local\\bin\\mgy.exe",
    "install_source": "standalone",
    "capabilities": ["envelope.v1", "version.v1", "status.v1", "stop.v1", "pair.v1", "devices.v1", "update.v1", "instances.v1", "send.v1"]
  }
}
```

- `install_source`: `"standalone"` | `"winget"` | `"homebrew"` (determined offline from the executable path).
- `capabilities`: Always a JSON array (`[]`), never `null`.

### `mgy status [--port <port>] [--no-service] [--data-dir <dir>] [--json]`

Aggregates local gateway health, upstream Antigravity connection state, configured endpoints, paired device count, LAN trust policy, resolved paths, and (unless `--no-service` is passed) OS background service status in a single call.

```json
{
  "schema_version": 1,
  "command": "status",
  "ok": true,
  "data": {
    "observed_at": "2026-12-08T04:00:00Z",
    "state": "online",
    "running_version": "1.3.4-beta.1",
    "gateway_id": "gw-1234",
    "gateway_name": "My-PC",
    "e2ee_enabled": true,
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    },
    "paths": {
      "data_dir": "C:\\Users\\alice\\.multigravity",
      "env_path": "C:\\Users\\alice\\.multigravity\\.env",
      "log_path": "C:\\Users\\alice\\.multigravity\\logs\\service.log",
      "binary_path": "C:\\Users\\alice\\.local\\bin\\mgy.exe"
    },
    "service": {
      "backend": "windows-task-scheduler",
      "name": "MultigravityGateway",
      "installed": false,
      "running": false,
      "pid": 0,
      "state": "not_installed",
      "binary_path": "",
      "config_path": "\\MultigravityGateway",
      "log_path": "C:\\Users\\alice\\.multigravity\\logs\\service.log"
    },
    "upstream": {
      "state": "connected",
      "reason_code": "",
      "port": 13140,
      "pid": 24112,
      "version": "2.38.0"
    },
    "endpoints": [
      {"type": "lan", "url": "http://192.168.1.50:58900"},
      {"type": "relay", "url": "https://r-example.multigravity.app"}
    ],
    "paired_device_count": 2,
    "lan": {
      "trust_lan": false,
      "mode": "pair",
      "source": "config"
    },
    "warnings": []
  }
}
```

#### Field & Security Guarantees
- **`--no-service` & polling interval**: Sets `data.service` to `null` and skips OS service queries (recommended for high-frequency desktop polling on Windows where `schtasks` / PowerShell checks take ~0.5–2s). Because `/api/v1/auth/endpoints` is rate-limited at `60 req/min` per loopback IP (emitting `"endpoints_rate_limited"` in `warnings` on HTTP 429), desktop pollers should keep intervals `>= 2s`.
- **Offline semantics**: When the local gateway is unreachable (or the probed port belongs to a non-Multigravity process, in which case `warnings` includes `"port_not_multigravity"` and no credentials are sent), `ok` is `true` (exit code `0`), `state` is `"offline"`, `upstream.state` is `"unknown"`, `endpoints` is `[]`, and `paired_device_count` is `null`.
- **Loopback discovery & identity check**: When `--port` is omitted, `status` and `stop` first read validated loopback runtime metadata from `<data_dir>/runtime.json` (auto-discovering custom `-port` or `-host ::1` launches), falling back to the configured default loopback host/port (`127.0.0.1` + `[::1]`) if stale. Before sending `admin_token`, both verify `/api/v1/version` (`app_name == "Multigravity"`) and `/healthz` (`status == "ok"`).
- **`service.backend` enum**: Normalized to `"windows-task-scheduler"` | `"windows-hkcu-run"` | `"macos-launchd"` | `"linux-systemd"` | `"unsupported"` | `"unknown"`.
- **`service.state` enum**: Normalized to `"not_installed"` | `"running"` | `"stopped"` | `"unknown"` | `"unsupported"`.
- **`lan` policy**: `lan.source` is `"config"`, indicating the value resolved from `.env` / environment for `--data-dir` (one-off `-trust-lan` CLI overrides on an already-running process are not inferred without live policy reporting).
- **Nullable vs. zero**: `paired_device_count` is `0` only when verified online with zero devices; it is `null` whenever the gateway is offline or authentication fails (`401`).
- **Strict redaction**: `status --json` never outputs `admin_token`, paired device tokens, E2EE private keys, tunnel tokens, or upstream CSRF tokens.

### `mgy instances [--json]`

Lists every local Multigravity instance side by side: the default instance (`~/.multigravity`), isolated gateway profiles (`~/.multigravity/profiles/<name>`), and ParaGravity profiles (`${PARAGRAVITY_PROFILES_DIR:-~/.antigravity-profiles}/<name>`), merged by profile name. It is the discovery entry point for companion launchers and scripts that manage several accounts on one machine.

```json
{
  "schema_version": 1,
  "command": "instances",
  "ok": true,
  "data": {
    "observed_at": "2026-12-09T10:00:00Z",
    "active_profile": "",
    "gateway_profiles_root": "/Users/alice/.multigravity/profiles",
    "paragravity_root": "/Users/alice/.antigravity-profiles",
    "instances": [
      {
        "profile": "",
        "is_default": true,
        "active": true,
        "sources": ["default"],
        "gateway": {"data_dir": "/Users/alice/.multigravity", "exists": true, "state": "running", "pid": 812, "version": "1.3.4", "listen_host": "0.0.0.0", "listen_port": 58900, "persisted_port": 0, "default_port": 58900},
        "antigravity": {"data_dir": "/Users/alice/.gemini/antigravity", "source": "default", "exists": true, "state": "running", "pid": 901, "ls_version": "2.39.0"},
        "launcher_path": "",
        "warnings": []
      },
      {
        "profile": "work",
        "is_default": false,
        "active": false,
        "sources": ["gateway", "paragravity"],
        "gateway": {"data_dir": "/Users/alice/.multigravity/profiles/work", "exists": true, "state": "stopped", "pid": 0, "version": "", "listen_host": "", "listen_port": 0, "persisted_port": 58911, "default_port": 58927},
        "antigravity": {"data_dir": "/Users/alice/.antigravity-profiles/work/home/.gemini/antigravity", "source": "paragravity", "exists": true, "state": "stopped", "pid": 0, "ls_version": ""},
        "launcher_path": "/Applications/Antigravity work.app",
        "warnings": []
      }
    ]
  }
}
```

- `instances[0]` is always the default instance (`profile: ""`, `is_default: true`); named profiles follow sorted by name. The profile targeted by this invocation (`--profile` / `MGY_PROFILE`) is listed even if neither directory exists yet, with `active: true`.
- `sources`: where the profile was found: `"default"`, `"gateway"` (`~/.multigravity/profiles`), and/or `"paragravity"`.
- `gateway.state`: `"running"` when the instance lock is held (then `pid`, `version`, `listen_host`, `listen_port` come from its runtime metadata), else `"stopped"`. `persisted_port` is `<data_dir>/profile_port` (`0` when absent); `default_port` is the deterministic port used when nothing is persisted.
- `antigravity.source`: `"env_file"` (`MGY_ANTIGRAVITY_DATA_DIR` in that instance's own `.env`), `"paragravity"`, `"default"` (`~/.gemini/antigravity`, default instance only), or `"none"`. The binding is evaluated from each instance's own files, never from the current process environment, so the result does not depend on which profile runs the command.
- `antigravity.state`: `"running"` when a live process owns a discovery file under `<data_dir>/daemon`, `"stopped"`, or `"unresolved"` (no binding: a non-headless gateway for this profile fails closed at startup).
- `launcher_path` (additive in `instances.v1`): the per-profile desktop launcher a strict-mode gateway for this profile would open for remote wake (see [macOS profile launchers](#macos-profile-launchers-mgyprofile)). It is `MGY_DESKTOP_APP_PATH` from that profile's own `.env` when the path passes the strict checks, otherwise the single discovered bundle declaring `MGYProfile` for the profile. Always `""` for the default instance, on non-macOS hosts, and when there is no usable launcher. Clients must treat a missing field as `""`.
- `warnings`: stable codes `antigravity_data_dir_unresolved`, `antigravity_data_dir_missing` (bound directory does not exist yet), `profile_launcher_rejected` (the profile's `.env` sets `MGY_DESKTOP_APP_PATH`, but strict mode would refuse it, e.g. it is `com.google.antigravity`), and `profile_launcher_ambiguous` (two or more launchers declare this profile; remote wake stays disabled until `MGY_DESKTOP_APP_PATH` picks one). The two launcher codes only appear on macOS.
- **Read-only and redacted**: no network requests, no `admin_token`, CSRF tokens, or device secrets are read or returned, and nothing on disk is created or modified. Exit code is `0` whenever the inventory could be produced, even when every instance is stopped.

#### macOS profile launchers (`MGYProfile`)

In strict profile mode (`--profile` / `MGY_PROFILE`, or `MGY_STRICT_DATA_DIR=1`), remote desktop wake on macOS only opens a **per-profile launcher**: an `.app` that starts the profile in its isolated environment (for example by running `pgrav launch <profile>`). The primary `Antigravity.app` and a profile's runtime copy both carry `CFBundleIdentifier = com.google.antigravity` and would start without the profile's isolated HOME, so they are never opened.

A launcher declares the profile it serves with a string key in `Contents/Info.plist`:

```xml
<key>MGYProfile</key>
<string>work</string>
```

The key is defined by mgy; any launcher tool may write it. Rules:

- **Explicit path**: if `MGY_DESKTOP_APP_PATH` is set, it is the only candidate. It must resolve to an `.app` bundle whose `Info.plist` is a regular file that parses unambiguously (no duplicate keys) with a non-empty string `CFBundleIdentifier` that is not `com.google.antigravity` (compared case-insensitively). `MGYProfile` is optional here, but if present it must be a string equal to the active profile. A path that fails any check disables remote wake; it never falls back to discovery.
- **Auto-discovery** (no explicit path, active profile set): mgy scans the top-level `*.app` entries of `~/Applications` and `/Applications` only (no recursion, hidden entries skipped). A symlinked entry is followed only when its target stays inside the same directory. A bundle matches when `MGYProfile` is a string exactly equal to the validated active profile name (no trimming, no case folding) and its `CFBundleIdentifier` is a non-empty string other than `com.google.antigravity`. Bundles whose `Info.plist` is missing, a symlink, larger than 1 MiB, or unparsable are ignored.
- **Exactly one match** is launched with `open -a`. **Zero or several matches** disable remote wake: mgy does not guess between a current launcher and a stale copy. Remove the extra copy or set `MGY_DESKTOP_APP_PATH` in the profile's `.env`.
- Every refusal is reported to clients as `profile_remote_launch_disabled`; the gateway log and `mgy instances` (`launcher_path`, `profile_launcher_*` warnings) show the local reason.
- On Windows and Linux strict mode keeps the previous rule: remote wake requires an explicit `MGY_DESKTOP_APP_PATH`.

### `mgy stop [--port <port>] [--timeout <seconds>] [--no-service] [--data-dir <dir>] [--json]`

Gracefully stops the running local Multigravity gateway via the 4-layer authenticated loopback control endpoint (`POST /api/v1/admin/shutdown`: loopback source + non-proxied + non-relay/non-E2EE + constant-time `admin_token`). When an installed OS background service manages the targeted data directory and `--no-service` is not passed, `mgy stop` stops that matching OS service first to prevent keep-alive managers (`launchd` / `systemd` / Windows Task Scheduler) from immediately respawning the gateway.

```json
{
  "schema_version": 1,
  "command": "stop",
  "ok": true,
  "data": {
    "stopped": true,
    "was_running": true,
    "already_stopped": false,
    "pid": 12345,
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    },
    "service_stopped": false,
    "service_backend": "windows-task-scheduler",
    "warnings": []
  }
}
```

- **Idempotent offline semantics**: When no gateway or running OS service is active, returns `ok: true` (exit code `0`) with `stopped: false`, `was_running: false`, and `already_stopped: true`.
- **Error codes**: Returns `conflict` when a non-Multigravity process occupies the target port (never sending `admin_token`) or when an older gateway does not expose the local shutdown endpoint; `unauthorized` when `admin_token` is missing/rejected; `elevation_required` when stopping an elevated Windows scheduled task requires Administrator privileges; `timeout` if the gateway remains reachable past `--timeout` (default `10`, range `1..120`).
- **Single-instance file lock**: Each gateway instance acquires a non-inheritable exclusive OS file lock on `<data_dir>/gateway.lock` (Unix `O_CLOEXEC` + `flock`, Windows `HANDLE_FLAG_INHERIT=0` + `LockFileEx`) before binding listeners or touching credentials, and releases it before remote self-restart (`performSelfRestart`).

### `mgy service uninstall [--data-dir <dir>] [--json]`

Stops and removes the registered native OS background service (aliases: `remove`, `disable`).

```json
{
  "schema_version": 1,
  "command": "service uninstall",
  "ok": true,
  "data": {
    "backend": "windows-task-scheduler",
    "name": "MultigravityGateway",
    "removed": true,
    "was_installed": true
  }
}
```

- **Idempotent removal**: If the service is not installed, returns `ok: true` with `removed: false` and `was_installed: false`.
- **Privilege error**: When removing an elevated Windows scheduled task without Administrator privileges, returns `ok: false` (exit code `1`) with `error.code: "elevation_required"`.

### `mgy pair [--port <port>] [--hub] [--data-dir <dir>] [--json]`

Requests a fresh one-time pairing session from the running local gateway. In `--json` mode, `mgy pair` passes `?quiet=1` to the gateway so the gateway process does not print ASCII QR banners or pairing secrets to its own stdout/log file.

```json
{
  "schema_version": 1,
  "command": "pair",
  "ok": true,
  "data": {
    "mode": "device",
    "session_id": "ps_0123456789abcdef01234567",
    "code": "<64-hex-one-time-code>",
    "uri": "multigravity://pair?host=...",
    "expires_at": "2026-12-08T10:05:00Z",
    "expires_in_seconds": 300,
    "endpoints": [
      {"type": "lan", "url": "http://192.168.1.50:58900"}
    ],
    "gateway_id": "gw-1234",
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    }
  }
}
```

- **Two-step non-deadlocking wait**: Because `--json` emits a single JSON line on exit, `--wait` cannot be combined with `--json` (returns `invalid_args`). External callers first run `mgy pair --json` to render the QR code immediately, then run `mgy pair --wait-session <session_id> [--timeout <1..300>] --json` to await completion.
- **Quiet-mode compatibility check**: Before sending `admin_token` or issuing a session in `--json` mode, `mgy pair --json` verifies that the running gateway advertises quiet-pairing support; older gateways return `conflict` so pairing secrets are never printed to gateway logs.
- **Rate limits**: HTTP 429 from the gateway returns `ok: false` with `error.code: "rate_limited"` and integer `error.retry_after_seconds` (parsed from `Retry-After`, defaulting to `60`).
- **Hub mode**: `mgy pair --hub --json` returns `mode: "hub"` with `code`, `formatted_code`, `node_name`, `lan_url`, and `expires_in_seconds`.
- **Incompatible flags**: Interactive side-effect flags (`--open`, `--copy`/`-c`, `--uri`, `--png`) are rejected with `invalid_args` in `--json` mode.

### `mgy pair --wait-session <session_id> [--timeout <seconds>] [--port <port>] [--data-dir <dir>] [--json]`

Blocks until the specified pairing session completes (plaintext LAN or E2EE relay pairing), expires, or `--timeout` (default `60`, range `1..300`) elapses, via the 4-layer authenticated loopback wait endpoint (`GET /api/v1/admin/pair-sessions/{id}/wait`).

```json
{
  "schema_version": 1,
  "command": "pair",
  "ok": true,
  "data": {
    "mode": "wait",
    "session_id": "ps_0123456789abcdef01234567",
    "status": "paired",
    "paired": true,
    "expired": false,
    "expires_at": "2026-12-08T10:05:00Z",
    "device": {
      "device_id": "dev_a1b2c3d4e5f6",
      "device_name": "iPhone",
      "platform": "ios",
      "paired_at": "2026-12-08T10:01:12Z",
      "e2ee_ready": true
    }
  }
}
```

- **Outcome & error semantics**:
  - Paired successfully -> `ok: true` (exit `0`) with non-secret `data.device` metadata (never includes `device_token` or E2EE keys).
  - Wait timeout or session expiry -> `ok: false` (exit `1`) with `error.code: "timeout"` and `error.details.expired` (`true` when the pairing session itself expired; `false` when only the wait slice timed out while the session remains valid).
  - Gateway failed to persist credentials after consuming the pairing code -> `ok: false` (exit `1`) with `error.code: "internal_error"`, `error.details.status == "failed"`, and `error.details.expired == false` (terminal; issue a fresh pairing session to retry).
  - Unknown/evicted `session_id` -> `error.code: "not_found"`.
  - Gateway shuts down while waiting -> wait aborts immediately and returns `error.code: "gateway_offline"`.
  - Older gateway without `local_pair_wait` capability -> `error.code: "conflict"` without sending `admin_token`.

### `mgy list [--port <port>] [--data-dir <dir>] [--json]`

Lists paired devices from the running local gateway (`source: "online"`) or read-only from local `<data_dir>/auth_store.json` when the gateway is offline (`source: "offline"`).

```json
{
  "schema_version": 1,
  "command": "list",
  "ok": true,
  "data": {
    "source": "online",
    "count": 1,
    "devices": [
      {
        "device_id": "dev_a1b2c3d4e5f6",
        "device_name": "iPhone",
        "platform": "ios",
        "created_at": "2026-12-08T09:00:00Z",
        "last_seen_at": "2026-12-08T09:30:00Z",
        "last_seen_ip": "192.168.1.42",
        "e2ee_ready": true
      }
    ],
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    },
    "warnings": []
  }
}
```

- **Fail-closed online errors**: If the local gateway is reachable on loopback and returns `401`/`403` (`unauthorized`), `5xx` (`internal_error`), or transport failure (`network_error`), `mgy list --json` returns `ok: false` and **never** silently falls back to reading local disk files.
- **Read-only offline & strict redaction**: Offline listing never creates `auth_salt` or directories when `auth_store.json` is absent. `devices` is always a JSON array (`[]`, never `null`) and strictly omits `token_hash`, `device_key`, `e2ee_key_b64`, and raw tokens.

### `mgy clear (<device_id> | --all --yes | all --yes) [--port <port>] [--data-dir <dir>] [--json]`

Revokes a single paired device or all paired devices via the running local gateway (`source: "online"`), or updates `<data_dir>/auth_store.json` when the gateway is verified offline (`source: "offline"`).

```json
{
  "schema_version": 1,
  "command": "clear",
  "ok": true,
  "data": {
    "source": "online",
    "all": false,
    "device_id": "dev_a1b2c3d4e5f6",
    "cleared_count": 1,
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    }
  }
}
```

- **Explicit safety guard in `--json` mode**: Bare `mgy clear --json` is rejected with `invalid_args`. Revoking all devices requires `--yes` (`mgy clear --all --yes --json` or `mgy clear all --yes --json`).
- **Fail-closed online & live-lock guard**: If the gateway is reachable and `DELETE /api/v1/devices/...` returns an error (`401` -> `unauthorized`, `404` -> `not_found`, `5xx` -> `internal_error`), `mgy clear --json` fails immediately without mutating local `auth_store.json`. If `gateway.lock` is held for the targeted `--data-dir` without a reachable loopback endpoint, offline mutation is refused with `conflict`.

### `mgy update [--check] [--force] [--beta] [--version <tag>] [--port <port>] [--data-dir <dir>] [--json]`

Checks for or applies self-updates (alias: `upgrade`). In `--json` mode, updater progress output, star hints, and proxy tips are silenced (`Out: io.Discard`).

```json
{
  "schema_version": 1,
  "command": "update",
  "ok": true,
  "data": {
    "check_only": true,
    "current_version": "1.3.4",
    "latest_version": "1.3.5",
    "tag": "v1.3.5",
    "release_tag": "v1.3.5",
    "channel": "stable",
    "up_to_date": false,
    "updated": false,
    "install_source": "standalone",
    "upgrade_command": "mgy update",
    "target_path": "C:\\Users\\alice\\.local\\bin\\mgy.exe",
    "checksum_verified": false,
    "gateway_running": false,
    "service_installed": false,
    "restart_required": false
  }
}
```

- **Package-managed installs**: For `winget` or `homebrew` installations, `--check --json` succeeds with `install_source` and `upgrade_command`, whereas applying an update without `--force` fails with `error.code: "package_managed"` (exit `1`) and `error.details.upgrade_command`.
- **Error mapping**: Invalid version tags -> `invalid_args`; locked/busy target executable or Windows `.old` backup -> `binary_locked`; directory write permission denied -> `elevation_required`; GitHub/mirror connectivity failure -> `network_error`.
- **Restart hint**: When `updated` is `true`, probes the local gateway and OS service status to populate `gateway_running`, `running_version`, `service_installed`, and `restart_required`.

### `mgy send <conversation-id> (<message> | --stdin) [--mode queue|interrupt|auto] [--port <port>] [--profile <name>] [--timeout <seconds>] [--data-dir <dir>] [--json]`

Dispatches a cross-session follow-up, queued, or interrupting message to another local Antigravity conversation via the 4-layer authenticated loopback control endpoint (`POST /api/v1/admin/send`: loopback source + non-proxied + non-relay/non-E2EE + constant-time `admin_token`).

```json
{
  "schema_version": 1,
  "command": "send",
  "ok": true,
  "data": {
    "conversation_id": "01234567-89ab-cdef-0123-456789abcdef",
    "mode": "queue",
    "delivery_strategy": 2,
    "delivery_strategy_name": "WHEN_IDLE",
    "delivery": "queued",
    "target_status": "CASCADE_RUN_STATUS_RUNNING",
    "client_message_id": "mgy-send-0123456789abcdef",
    "message_bytes": 42,
    "hop": 1,
    "listen": {
      "host": "127.0.0.1",
      "port": 58900,
      "probe_url": "http://127.0.0.1:58900"
    }
  }
}
```

- **Delivery modes**:
  - `queue` (default): `WHEN_IDLE` (`2`); queues safely when the target is active (`RUNNING`, `WAITING_FOR_USER`, `BUSY`, `TASK_RUNNING`) or its status cannot be probed, and wakes immediately when idle.
  - `interrupt`: `NEXT_INVOCATION` (`1`); injects before the target's next model invocation when active, wakes immediately when idle.
  - `auto`: direct delivery (`0`, omitted) only when the target is confirmed idle; fails safe to `WHEN_IDLE` (`2`) when active or status probe fails.
- **Dual-upstream & Managed Queue behavior**:
  - In `-dual` (Desktop + CLI) mode, the gateway probes active upstreams to route `<conversation-id>` to the owning Desktop or CLI upstream instead of hard-coding Desktop.
  - Preserves the target session's own model/`cascadeConfig` without falling back to unrelated sessions' global `lastKnownConfig`, and respects Gateway Managed Queue FIFO order when managed queuing is active for the target conversation (unless `--mode interrupt`).
- **Anti-recursion & rate-limit guardrails**:
  - Refuses self-send (`conflict`, `reason: "self_send_forbidden"`) when `ANTIGRAVITY_CONVERSATION_ID` matches `<conversation-id>` (checked on both CLI and gateway).
  - Enforces `MGY_SEND_HOP` / `X-Mgy-Send-Hop` (`hop <= 1`) for same-process-tree / explicit hop callers, AND enforces an in-memory gateway cross-session recursion window (default 3 minutes): a conversation that recently received a `local_send` cannot initiate another outbound `local_send` (including A <-> B ping-pong or A -> B -> C fan-out), failing closed with `conflict` (`reason: "hop_limit_exceeded"`).
  - Enforces a per-target burst limit (12 sends / 60s) failing with `rate_limited` (`HTTP 429` + `Retry-After`) and a 2 MiB plain-text message limit (`HTTP 413`).
- **Capability check**: Before sending `admin_token`, `mgy send` verifies `local_send: true` from loopback `/api/v1/version`; older gateways fail closed with `conflict`.
