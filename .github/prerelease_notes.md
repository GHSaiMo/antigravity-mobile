> 🧪 **预发布热修复版 / Pre-release Hotfix (`v1.3.2-hotfix.1`)**
>
> - 本版本基于 `v1.3.1` 构建，为**纯网关（`mgy`）热修复预发布版**，**不会推送给正式版用户**（`v1.3.1` 保持为 `Latest` 正式版；`mgy update`、Android 应用内自动更新、Homebrew Tap、WinGet 与一键安装脚本均自动跳过本版本）。
> - **升级网关至本热修复版**：执行 `mgy update v1.3.2-hotfix.1`（若由 Homebrew/WinGet 安装并确需提前试用，可执行 `mgy update -force -version v1.3.2-hotfix.1`）。因遵循 SemVer（`1.3.1 < 1.3.2-hotfix.1 < 1.3.2`），安装后不会被提示降级回 `v1.3.1`，后续正式版 `v1.3.2` 发布后直接运行 `mgy update` 即可无缝转正。
> - **移动端说明**：本次修复完全在网关侧完成，**iOS / Android / Web 客户端无需更新**（直接继续使用 `v1.3.1` 即可）。
>
> ---
>
> - This is a **Gateway-only Pre-release Hotfix** based on `v1.3.1` and **will not be pushed to stable users** (`v1.3.1` remains the `Latest` stable release; `mgy update`, Android in-app updater, Homebrew Tap, WinGet, and install scripts ignore pre-releases).
> - **Upgrade Gateway (`mgy`)**: run `mgy update v1.3.2-hotfix.1` (or `mgy update -force -version v1.3.2-hotfix.1` if managed by Homebrew/WinGet). Under SemVer (`1.3.1 < 1.3.2-hotfix.1 < 1.3.2`), `mgy` will not prompt to downgrade back to `v1.3.1`, and running `mgy update` will seamlessly upgrade once stable `v1.3.2` ships.
> - **Mobile Clients**: No mobile update is required — keep using `v1.3.1` on iOS, Android, and Web.

---

## 🇨🇳 简体中文更新说明（基于 `v1.3.1`）

### 🐛 修复

- **修复接入 Antigravity CLI（`agy`）时误报上游桌面端更新（Fixes #45）**
  - 网关在发现并连接上游实例时，显式识别当前实例是否为 **Antigravity CLI（`agy` / `antigravity-cli`）**（综合 `InstanceInfo.IsCLI`、`~/.gemini/antigravity-cli` 数据目录、进程可执行文件名 `agy` / `antigravity-cli` 及 `remote-control serve` 命令行判定）；
  - 当上游为 `agy` CLI 时，`/gateway/desktop/update` 自动跳过 Antigravity Desktop 的 `electron-updater` 远程清单检查（`2.37.x`），不再把 CLI 版本线（如 `1.5.22`）与桌面端版本线（`2.37.x`）混比导致持续误报「发现新版本」；
  - 上游切换或断开时同步清空桌面端远程更新缓存，避免桌面端与 CLI 切换时残留旧版本号；连接 Antigravity Desktop 桌面端时仍照常执行远程清单校验。

---

## 🇺🇸 English Changelog (based on `v1.3.1`)

### 🐛 Fixes

- **Fix false upstream update alerts when connected to Antigravity CLI (`agy`) (Fixes #45)**
  - Gateway now identifies whether the active upstream instance is **Antigravity CLI (`agy` / `antigravity-cli`)** via `InstanceInfo.IsCLI`, the `~/.gemini/antigravity-cli` data directory, and process executable/command line checks (`agy`, `antigravity-cli`, `remote-control serve`).
  - When connected to `agy` CLI, `/gateway/desktop/update` skips Antigravity Desktop's remote `electron-updater` manifest lookup (`2.37.x`), preventing cross-line SemVer comparisons (e.g. CLI `1.5.22` vs Desktop `2.37.x`) from showing false update banners on headless servers.
  - Clears the remote desktop update cache on upstream disconnects/switches to prevent stale desktop versions from leaking across targets; Antigravity Desktop instances continue checking the remote manifest as before.
