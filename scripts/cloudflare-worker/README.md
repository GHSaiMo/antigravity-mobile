# Multigravity 隧道与多地域 E2EE 中继调度 Worker 部署指南 / Relay & Tunnel Dispatcher Worker

> 🌐 **简体中文** &nbsp;|&nbsp; [English Quick Guide](#english-quick-guide)

本服务（当前版本 **`v1.8.1`**）托管在 Cloudflare Workers，用于为 `mgy` 网关提供：
- **多地域零知识 E2EE 中继池调度（`RELAY_POOL`）**：下发按区域优先排序的多节点清单、签发无状态 `mgyr1.*` HMAC 令牌，并支持固定门户子域名（`<8hex>.multigravity.app`）到活跃节点的跨节点 SSO 路由；
- **Cloudflare Tunnel 自动分配与垃圾回收（可选兼容层）**：支持单 Zone 或多 Zone 域名池（`CF_ZONES`）自动溢流、TOFU 归属绑定与僵尸隧道定时回收。

> 💡 **只需单台自建 VPS 中继？** 无需部署本 Worker，直接使用内置离线 Token 的 **[自建中继节点（BYO-Relay）指南](../../docs/self_hosted_relay_guide.md)** 即可。本 Worker 适用于拥有**多台跨地域 VPS**、希望自动测速与故障转移，或自建 Cloudflare Tunnel 池的进阶用户。

---

## ⚡ 部署步骤

### 1. 创建 Worker 并粘贴代码
1. 登录 [Cloudflare 控制台](https://dash.cloudflare.com) → **Compute (Workers) → Workers & Pages → Create Worker**；
2. 命名（如 `mgy-tunnel-dispatcher`）并部署后，点击 **Edit code**，将本目录下 [`worker.js`](worker.js) 完整粘贴进去并点击 **Deploy**。

### 2. 配置多地域 E2EE 中继池（推荐主路径）
在 **Settings → Variables and Secrets** 中添加：

| 变量名称 | 类型 | 说明 |
| :--- | :--- | :--- |
| `RELAY_POLICY` | Variable | `prefer`（推荐：优先多地域 E2EE 中继池）/ `spillover`（CF 配额满时溢流）/ `off`（关闭） |
| `RELAY_POOL` | Variable | 多节点 JSON 数组，例如：`[{"id":"jp1","region":"ap","endpoint":"wss://jp1.relay.example.com/_mgy_tunnel","base_domain":"jp1.example.com","priority":10},{"id":"us1","region":"us","endpoint":"wss://us1.relay.example.com/_mgy_tunnel","base_domain":"us1.example.com","priority":20}]` |
| `RELAY_SIGNING_SECRET` | **Secret** | 用于签发无状态 HMAC-SHA256 中继令牌（`mgyr1.<payload>.<sig>`）的共享密钥，须与所有 `mgy-relay` 节点一致 |
| `RELAY_OWNERS` | **KV Namespace** | **公网调度器必配**：持久化绑定 8 位 `shortId -> ownerHash` 归属关系，防止跨 PoP 碰撞抢注（仅配 `INVITE_CODE` 的私有调度器可选） |
| `RELAY_SUBDOMAIN_PREFIX` | Variable | 可选，中继子域名前缀 |
| `INVITE_CODE` | **Secret** | 可选，私有准入暗号；留空则允许任意持有该 Worker 地址的网关接入 |

*(兼容旧版单区域变量：`RELAY_ENDPOINTS` 与 `RELAY_BASE_DOMAINS`。)*

### 3. 配置 Cloudflare Tunnel 兼容池（可选）
如需同时支持旧版 Cloudflare Tunnel 分配，额外配置：

| 变量名称 | 类型 | 说明 |
| :--- | :--- | :--- |
| `CF_ACCOUNT_ID` | Variable | Cloudflare 账户 ID |
| `CF_ZONE_ID` / `BASE_DOMAIN` | Variable | 主域名 Zone ID 与根域名（如 `example.com`） |
| `CF_API_TOKEN` | **Secret** | 需具备 **Account → Cloudflare Tunnel → Edit** 与 **Zone → DNS → Edit** 权限 |
| `CF_ALLOW_NEW_TUNNELS` | Variable | 是否允许新建 CF Tunnel（设为 `false` 仅保留存量复用，引导新设备走 E2EE 中继池） |
| `CF_ZONES` / `ZONE_STRATEGY` | Variable | 多域名扩容池（`zoneId1:d1.com,zoneId2:d2.com`）及策略（`spillover` / `hash`） |
| `STALE_DAYS` / `NEVER_USED_DAYS` | Variable | 离线隧道回收天数（默认 `14`）与从未连接回收天数（默认 `3`） |

并在 **Settings → Triggers → Cron Triggers** 添加定时任务（如 `0 */6 * * *`）以定期回收僵尸隧道。

### 4. 在网关端启用
绑定自定义域名（例如 `https://dispatcher.example.com`；官方托管入口为 `https://dispatcher.multigravity.app`），写入电脑端 `~/.multigravity/.env`：
```env
CF_WORKER_URL=https://dispatcher.example.com
```

---

<a id="english-quick-guide"></a>
## English Quick Guide

This Cloudflare Worker (`v1.8.1`) dispatches multi-region zero-knowledge `mgy-relay` pools (`RELAY_POOL` + `mgyr1.*` stateless HMAC tokens) and optional Cloudflare Tunnel pools with automatic stale-tunnel garbage collection.

> For a **single self-hosted VPS**, you do not need this Worker—follow the **[Self-Hosted Relay (BYO-Relay) Guide](../../docs/self_hosted_relay_guide_en.md)** instead.

1. Deploy [`worker.js`](worker.js) to Cloudflare Workers and bind a custom domain (e.g., `https://dispatcher.example.com`).
2. Under **Settings → Variables and Secrets**, configure:
   - `RELAY_POLICY=prefer`
   - `RELAY_POOL` (JSON array of `{id, region, endpoint, base_domain, priority}` entries)
   - `RELAY_SIGNING_SECRET` *(Secret, matching your `mgy-relay` nodes)*
   - `RELAY_OWNERS` *(KV Namespace binding, required for public dispatchers without `INVITE_CODE` to enforce persistent `shortId -> ownerHash` ownership)*
   - Optional: `INVITE_CODE` *(Secret)*, plus `CF_ACCOUNT_ID` / `CF_ZONE_ID` / `BASE_DOMAIN` / `CF_API_TOKEN` / `CF_ALLOW_NEW_TUNNELS` if also managing Cloudflare Tunnels.
3. Point your desktop gateway `~/.multigravity/.env` to your worker:
   ```env
   CF_WORKER_URL=https://dispatcher.example.com
   ```
