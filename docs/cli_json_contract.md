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
| `pair.v1` | Planned (PR #3) | `mgy pair --json` (quiet gateway QR) & `mgy pair --wait-session <id> --json` |
| `devices.v1` | Planned (PR #3) | `mgy list --json`, `mgy clear <id\|--all --yes> --json` |
| `update.v1` | Planned (PR #3) | `mgy update --check --json`, `mgy update --json` |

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
    "capabilities": ["envelope.v1", "version.v1", "status.v1", "stop.v1"]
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
