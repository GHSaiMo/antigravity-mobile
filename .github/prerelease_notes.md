> 🧪 **预发布热修复版 / Pre-release Hotfix (`v1.3.2-hotfix.2`)**
>
> - 本版本基于 `v1.3.1` 构建，为**纯网关（`mgy`）热修复预发布版**，包含 `v1.3.2-hotfix.1` 及本次新增修复，**不会推送给正式版用户**（`v1.3.1` 保持为 `Latest` 正式版；`mgy update`、Android 应用内自动更新、Homebrew Tap、WinGet 与一键安装脚本均自动跳过本版本）。
> - **升级网关至本热修复版**：执行 `mgy update v1.3.2-hotfix.2`（若由 Homebrew/WinGet 安装并确需提前试用，可执行 `mgy update -force -version v1.3.2-hotfix.2`）。因遵循 SemVer（`1.3.1 < 1.3.2-hotfix.1 < 1.3.2-hotfix.2 < 1.3.2`），安装后不会被提示降级回 `v1.3.1`，后续正式版 `v1.3.2` 发布后直接运行 `mgy update` 即可无缝转正。
> - **移动端说明**：本次修复完全在网关侧完成，**iOS / Android / Web 客户端无需更新**（直接继续使用 `v1.3.1` 即可）。
>
> ---
>
> - This is a **Gateway-only Pre-release Hotfix** based on `v1.3.1` (cumulative with `v1.3.2-hotfix.1`) and **will not be pushed to stable users** (`v1.3.1` remains the `Latest` stable release; `mgy update`, Android in-app updater, Homebrew Tap, WinGet, and install scripts ignore pre-releases).
> - **Upgrade Gateway (`mgy`)**: run `mgy update v1.3.2-hotfix.2` (or `mgy update -force -version v1.3.2-hotfix.2` if managed by Homebrew/WinGet). Under SemVer (`1.3.1 < 1.3.2-hotfix.1 < 1.3.2-hotfix.2 < 1.3.2`), `mgy` will not prompt to downgrade back to `v1.3.1`, and running `mgy update` will seamlessly upgrade once stable `v1.3.2` ships.
> - **Mobile Clients**: No mobile update is required — keep using `v1.3.1` on iOS, Android, and Web.

---

## 🇨🇳 简体中文更新说明（基于 `v1.3.1`）

### 🆕 `v1.3.2-hotfix.2` 新增修复

- **修复 Orchestrator 会话切回普通模型后残留 `declarativeMixinConfig` 导致报错（Refs #46）**
  - **剥离服务端已展开的 `declarativeMixinConfig`**：在缓存与复用 `ExecutorMetadatas.CascadeConfig`（`stripPermissionFieldsFromCascadeConfig`、`applyModelToCascadeConfig`、`CreateCascade`、`btw` 及 `SendUserCascadeMessage`）时统一清理 `plannerConfig.declarativeMixinConfig`，彻底消除切回普通模型后仍要求构造 `enter_plan_mode` / `exit_plan_mode` / `plan_mode_review` / `plan_mode_gate` 而报 `plan & execute needs planner_config.plan_execute_config.execution_model` 的问题；
  - **修正 `resolveActiveModel` 优先级**：当 `Annotations.PlanExecute` 为 `false`（或未设置）且最新一轮 `ExecutorMetadatas` 已是普通模型时，直接采用最新普通模型及其清洗后配置并同步清理内存 `PlanExecute` 标记，不再被更早的历史 Orchestrator 快照覆盖；
  - **非 Orchestrator 轮次始终显式下发 `planExecute: false`**：对齐官方 Web / Desktop 行为，在普通模型 `SendUserCascadeMessage` 轮次（含第二轮及网关重启后）均显式携带 `customAgentSpec.builtinAgent.defaultAgent.planExecute = false`（同时完整保留非内置自定义 `customAgentSpec`），避免回退继承 `StartCascade` 初始的 `planExecute: true`；对先前已残留 `plan_mode_*` mixin 的旧请求自动触发自愈清理。

### 🐛 累计包含 `v1.3.2-hotfix.1` 修复

- **修复接入 Antigravity CLI（`agy`）时误报上游桌面端更新（Refs #45）**
  - 网关显式识别当前上游是否为 **Antigravity CLI（`agy` / `antigravity-cli`）**（综合 `InstanceInfo.IsCLI`、`~/.gemini/antigravity-cli` 数据目录、进程可执行文件名及 `remote-control serve` 命令行），为 CLI 时自动跳过桌面端 `electron-updater` 远程清单检查（`2.37.x`），不再与 CLI 版本线（`1.5.x`）混比误报；上游切换或断开时同步清理远程更新缓存。

---

## 🇺🇸 English Changelog (based on `v1.3.1`)

### 🆕 New in `v1.3.2-hotfix.2`

- **Fix `"plan & execute needs planner_config.plan_execute_config.execution_model"` when switching an Orchestrator cascade back to a regular model (Refs #46)**
  - **Strip server-expanded `declarativeMixinConfig`**: `stripPermissionFieldsFromCascadeConfig` and `applyModelToCascadeConfig` (along with `CreateCascade`, `btw`, and `SendUserCascadeMessage`) now remove `plannerConfig.declarativeMixinConfig` when caching or reusing `ExecutorMetadatas.CascadeConfig`, preventing stale `enter_plan_mode` / `exit_plan_mode` / `plan_mode_review` / `plan_mode_gate` / `plan_execute_protocol` snapshots from being echoed back to upstream on regular-model turns.
  - **Prevent `resolveActiveModel` from reverting to historical Orchestrator snapshots**: When `Annotations.PlanExecute` is not set and the newest `ExecutorMetadatas` entry is a regular model, `resolveActiveModel` immediately resolves that newest regular model and sanitized config (and clears cached `PlanExecute` state) instead of walking back into older Orchestrator turns.
  - **Always send explicit `planExecute: false` on non-Orchestrator turns**: Aligns `SendUserCascadeMessage` with official Web/Desktop clients by explicitly setting `customAgentSpec.builtinAgent.defaultAgent.planExecute = false` on every non-Orchestrator turn (including subsequent turns and after gateway restarts, while leaving non-builtin `customAgentSpec` payloads untouched) and self-healing residual `plan_mode_*` mixins.

### 🐛 Also Included from `v1.3.2-hotfix.1`

- **Fix false upstream update alerts when connected to Antigravity CLI (`agy`) (Refs #45)**
  - Identifies Antigravity CLI (`agy` / `antigravity-cli`) upstreams via `InstanceInfo.IsCLI`, `~/.gemini/antigravity-cli`, and process executable/command line checks, skipping Antigravity Desktop's remote `electron-updater` manifest (`2.37.x`) so CLI versions (`1.5.x`) are never compared against Desktop releases.
