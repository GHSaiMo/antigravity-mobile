# Multigravity 统一无状态推送中继 Worker（APNs + FCM HTTP v1）/ Unified Stateless Push Relay Worker

> 🌐 **简体中文** &nbsp;|&nbsp; [English Quick Guide](#english-quick-guide)

本服务托管在 Cloudflare Workers（**免费版即可**，每日 100,000 次免费请求），在官方架构中作为 **`push-cf.multigravity.app` 自动兜底节点**（主推送由双地域 GCP `mgy-relay` 节点承接 `push.multigravity.app`，零 Workers 额度消耗），同时支持社区用户一键自建。用于在**不暴露 Apple `.p8` 私钥与 Firebase Service Account 私钥**的前提下，将本地 `mgy` 网关的推送事件转发至 **Apple APNs（iOS 通知与灵动岛）** 与 **Google FCM HTTP v1（Android Data-only 推送）**。

- **零数据库 / 无状态**：仅在内存中缓存 45 分钟 ES256 JWT，不落盘、不记录日志、不保存任何用户数据。
- **独立隔离**：与隧道调度 Worker（`dispatcher.multigravity.app`）完全隔离，互不影响密钥安全与配额。

---

## 极速部署步骤

### 1. 创建 Worker
1. 登录 [Cloudflare 控制台](https://dash.cloudflare.com)；
2. 左侧进入 **Compute (Workers) → Workers & Pages** → **Create Worker**；
3. 名称填写 `mgy-apns-relay` → 点击 **Deploy**；
4. 点击 **Edit code**，粘贴本目录下 [`worker.js`](worker.js) 完整代码 → 点击 **Deploy**。

### 2. 绑定自定义域名（强烈推荐）
1. 进入 `mgy-apns-relay` → **Settings → Domains & Routes → Add → Custom Domain**；
2. 填入你的自有域名（例如 `push.example.com`；官方默认托管端为 `push.multigravity.app`），Cloudflare 会自动签发 SSL 证书与 DNS 路由，避免 `*.workers.dev` 在部分网络环境下波动。

### 3. 配置环境变量与 Secrets
在 **Settings → Variables and Secrets** 中添加以下配置：

| 变量名 | 类型 | 必填 | 示例 / 说明 |
| :--- | :--- | :---: | :--- |
| `APNS_PRIVATE_KEY` | **Secret**（加密） | 是 | 从 Apple Developer 下载的 `AuthKey_XXXXXXXXXX.p8` 完整内容（含 `-----BEGIN/END PRIVATE KEY-----`） |
| `APNS_KEY_ID` | Text | 是 | 苹果后台生成的 10 位 Key ID |
| `APNS_TEAM_ID` | Text | 是 | Apple Developer Team ID（如 `7ZW5X4CFNP`） |
| `APNS_BUNDLE_ID` | Text | 是（若启 iOS） | 你重签后的主 App Bundle ID（例如 `com.yourname.multigravity`） |
| `FIREBASE_SERVICE_ACCOUNT_JSON` | **Secret**（加密） | 否（若启 Android） | Firebase 控制台生成的 Service Account JSON 完整文本（驱动 `POST /v1/push/fcm` HTTP v1 推送） |
| `APNS_RELAY_AUTH_TOKEN` | **Secret**（加密） | 否 | 可选共享鉴权令牌；配置后仅放行携带 `Authorization: Bearer <token>` 的请求（推荐自建私有推送时开启） |

### 4. 配置防刷限流（推荐，免费）
在 Cloudflare 域名管理 → **Security → WAF → Rate limiting rules** 添加 1 条免费规则：
- 条件：`Hostname equals push.example.com`
- 阈值：单 IP 每 10 秒超过 60 次请求 → Action: `Block`（返回 `429`）。

### 5. 验证部署
```bash
curl -s https://push-cf.multigravity.app/healthz
# 预期返回：{"status":"ok","service":"Multigravity Unified Stateless Push Relay","version":"1.4.0","configured":true,"apns_configured":true,"fcm_configured":true,"metrics":false}
```

> 可选可观测性：如需按端点与拦截原因统计推送构成（零 PII，不记录 token 或正文），可在 Worker 的 **Settings → Bindings** 添加 **Workers Analytics Engine** 绑定：变量名 `APNS_METRICS`、Dataset `mgy_apns_metrics`（Workers Paid 套餐含 1,000 万免费数据点/月）。

---

<a id="english-quick-guide"></a>
## English Quick Guide

This stateless Cloudflare Worker forwards Apple Push Notification service (APNs) alerts and remote Live Activity updates from your local `mgy` gateway without exposing your `.p8` key to clients. It keeps zero databases and zero message logs (caching only a short-lived ES256 JWT in memory).

1. **Create Worker**: In the Cloudflare Dashboard (**Workers & Pages → Create Worker**), deploy [`worker.js`](worker.js).
2. **Bind Custom Domain**: Add a custom domain (e.g., `push.example.com`; the official public endpoint is `push.multigravity.app`).
3. **Configure Secrets / Variables** under **Settings → Variables and Secrets**:
   - `APNS_PRIVATE_KEY` *(Secret)*: Full `.p8` key text from Apple Developer.
   - `APNS_KEY_ID` *(Text)*: 10-character Apple Key ID.
   - `APNS_TEAM_ID` *(Text)*: Apple Developer Team ID.
   - `APNS_BUNDLE_ID` *(Text)*: Your signed iOS app Bundle ID (`APP_BUNDLE_ID_BASE`).
   - `FIREBASE_SERVICE_ACCOUNT_JSON` *(Secret, optional)*: Full Firebase Service Account JSON for Android `POST /v1/push/fcm` (FCM HTTP v1 Data-only dispatch).
   - `APNS_RELAY_AUTH_TOKEN` *(Secret, optional)*: Bearer token required on `POST` requests when running a private push relay.
4. **Verify**:
   ```bash
   curl -s https://push-cf.multigravity.app/healthz
   # {"status":"ok","service":"Multigravity Unified Stateless Push Relay","version":"1.4.0","configured":true,"apns_configured":true,"fcm_configured":true,"metrics":false}
   ```
   *(Optional)* Bind a **Workers Analytics Engine** dataset named `mgy_apns_metrics` to `APNS_METRICS` for zero-PII endpoint/coalescing observability.
