# 多地域零知识 E2EE 反向中继节点池架构方案（通用抽象参考指南）

> 本文是对 **Multigravity** 生产级全球多 VPS 中继节点池（`RELAY_POOL`）与零知识端到端加密（E2EE）传输架构的**通用抽象总结**。  
> 全部示例已做去敏与通用化抽象，适用于任何需要**低成本、跨公网、高可用、零信任地从移动端/浏览器访问 NAT 后本地服务**（如本地 IDE / AI Agent 网关 / 家庭 NAS / 私有开发机 / IoT 边缘节点）的项目借鉴与复刻。

---

## 目录

1. [背景与核心设计哲学](#1-背景与核心设计哲学)
2. [四层系统架构全景](#2-四层系统架构全景)
3. [控制面：无状态边缘调度与密钥隔离](#3-控制面无状态边缘调度与密钥隔离)
4. [网关侧：智能选路、抗抖动迟滞与多级故障转移](#4-网关侧智能选路抗抖动迟滞与多级故障转移)
5. [数据面：多连接 `yamux` 隧道池与小内存极致优化](#5-数据面多连接-yamux-隧道池与小内存极致优化)
6. [安全模型：零知识 E2EE 与不可伪造防降级边界](#6-安全模型零知识-e2ee-与不可伪造防降级边界)
7. [客户端自治：移动断线寻路与浏览器跨节点免重配 SSO](#7-客户端自治移动断线寻路与浏览器跨节点免重配-sso)
8. [运维加固、成本熔断与生产级踩坑避雷清单](#8-运维加固成本熔断与生产级踩坑避雷清单)
9. [借鉴落地路线图（MVP → 生产级）](#9-借鉴落地路线图mvp--生产级)
10. [附录：本仓库参考实现索引](#10-附录本仓库参考实现索引)

---

## 1. 背景与核心设计哲学

### 1.1 典型痛点

当产品需要让用户的手机 App / Web 浏览器跨公网安全访问其**位于家庭宽带或公司内网 NAT 之后的本地服务**时，传统方案通常会撞上四堵墙：

| 传统方案 | 核心痛点 |
| :--- | :--- |
| **第三方免费隧道（如 Cloudflare Tunnel）** | 存在每用户 1 条 DNS 记录配额墙（免费区 200 条上限）、账号总隧道数上限；依赖 ~65 MB 外部守护进程；跨境链路常绕路远端 CDN 边缘导致高延迟。 |
| **单机自建反向代理（frp / 单台 VPS）** | 单点故障风险高；全球用户（亚太/北美/欧洲）共享单一机房延迟极差；跨国晚高峰丢包导致单 TCP 队头阻塞（HoL Blocking）。 |
| **中心化会话注册表（Redis / DB 记路由）** | 控制面有状态，需要维护高可用数据库集群、心跳续约、脑裂清理；架构重、运维贵、且中心节点掌握用户在线状态。 |
| **明文 TLS 终结中继** | 廉价多地域 VPS 终结了外层 HTTPS，节点运营方或被入侵的 VPS 可以直接窥探甚至篡改用户业务流量，难以获得隐私敏感用户信任。 |

### 1.2 核心设计原则

本方案用一套极简组合同时击穿上述四堵墙，概括为三句话：

1. **控制面零数据库（$O(1)$ DNS + 无状态边缘 Worker + 无状态 HMAC 令牌）**  
   不维护「用户 A 当前连在哪台 VPS」的中心状态表；每个中继节点只占 2 条固定泛解析 DNS 记录，无论服务 100 还是 100,000 台设备，DNS 占用恒定 $O(1)$；节点列表以 JSON 存在边缘 Worker 环境变量中，热增删节点 **0 客户端发版、0 数据库迁移**。
2. **数据面零知识（纯密文盲转 + 进程内不可伪造 E2EE 隔离边界）**  
   中继 VPS 仅按 HTTP `Host` 头盲转流量，绝不持有业务解密密钥，也不记录路径/请求头/载荷日志；本地网关通过独立的内存级 `net.Listener` 物理隔离来自中继的流，明文请求直接硬拒绝（`HTTP 426`），确保中继节点即使完全失陷也无法窃听或降级攻击。
3. **双端自治闭环（网关本地测速择优 + 客户端确定性 `sid` 并发寻路）**  
   每台本地设备拥有确定性的短标识 `sid`（8 位十六进制哈希）。本地网关永远只长连**当前延迟与稳定性最优的 1 台 VPS**；一旦网关因宕机、拥堵或扩容发生漂移，手机/浏览器无需中心通知即可用 `sid` 展开公开节点模板并发探活，秒级自动锁定新节点。

---

## 2. 四层系统架构全景

```mermaid
flowchart TB
    subgraph Control["1. 控制面：无状态边缘调度器 (Serverless Worker，零 DB / 零 KV)"]
        W1["POST /api/tunnel/register\n按大洲排序 RELAY_POOL\n逐节点独立签发无状态 HMAC 令牌"]
        W2["GET /api/relay/pool\n公开只读 host_template 清单\n(零用户数据，边缘缓存 5 分钟)"]
        W3["https://sid.example.com\n永久专属门户 + 浏览器中央凭据库"]
    end

    subgraph Pool["2. 数据面：全球异构多 VPS 中继池 (单二进制，~10MB 内存，纯密文盲转)"]
        N1["模式 A：灰云直连节点 (推荐主力)\n*.ap1.example.com (DNS Only)\nLet's Encrypt DNS-01 通配符证书"]
        N2["模式 A：多区域直连节点\n*.ap2 / *.us1 / *.eu1.example.com\n随时热插拔，客户端零发版"]
        N3["模式 B：橙云 CDN 穿透兜底节点\n*.fallback.example.com (Proxied)\n15年 Origin CA 证书，抗封锁/隐藏源 IP"]
    end

    subgraph GW["3. 用户本地网关 (NAT 之后，主动反连)"]
        G1["RelayPoolProvider\n物理直连 3 样本测速 + 15ms 决胜带\n滞回防抖 + 2m Ping 拥堵逃逸\n3 条并发 WSS+yamux 隧道池"]
        G2["StreamListener + RelayGuardMiddleware\n进程内物理隔离 + 不可伪造 ConnContext\n强制拦截明文 (HTTP 426)\nECDH P-256 + HKDF + AES-256-GCM + Deflate"]
        G3["兜底传输引擎 (可选)\n全池不可达时触发 OnAllFailed 自动降级"]
    end

    subgraph Client["4. 客户端 (iOS / Android / 小组件 / Web PWA)"]
        C1["透明应用层 E2EE 封装\nHTTP -> POST /api/v1/e2ee/rpc\nWS   -> GET  /api/v1/e2ee/ws\n配对 -> POST /api/v1/e2ee/pair"]
        C2["自治寻路引擎 (RelayPoolResolver)\n在线：加密响应头 X-Cloud-URL 热更新\n失联：拉 /api/relay/pool 用 sid 并发探活"]
    end

    GW -- "启动 / 每6h刷新节点池与续签令牌" --> W1
    GW -- "仅反连当前最优的 1 台 VPS\n(3 条并发 WSS + yamux)" --> N1
    GW -. "故障转移 / 晚高峰拥堵逃逸 / 扩容迁入" .-> N2
    Client -- "全程 AES-256-GCM 密文\nVPS 仅见随机字节流" --> N1
    Client -. "旧节点 502/503 失联时拉取清单" .-> W2
    Client -. "并发探测 /healthz 秒级锁定新节点" .-> N2
    Client -. "Web 固定书签入口与跨节点 SSO" .-> W3
    GW -. "全池不可用时兜底" .-> G3
```

### 核心数据流拆解

1. **反向隧道建立（NAT 穿透）**：本地网关启动后，携带持久化 `machine_id` 向边缘调度器注册，拿到按大洲就近排序的节点列表及**每个节点独立的 HMAC 令牌**。随后网关并发测速选出最优 VPS，主动向外发起 `wss://ctl.<node>.example.com/_mgy_tunnel`（标准 TCP 443），升级为 WebSocket 后在之上运行 `yamux` 多路复用（默认 3 条并行连接）。
2. **公网流量路由**：手机/浏览器访问 `https://r-{sid}.<node>.example.com`。中继服务器根据 HTTP `Host` 头在内存哈希表 `tunnels[host]` 中找到对应的 `tunnelGroup`，从其 3 条 `yamux` 连接中选取负载最低的一条执行 `OpenStream()`（0-RTT），将 HTTP/WebSocket 请求透传回用户本地网关。
3. **端到端解密与业务执行**：中继流进入本地网关独立的内存 `StreamListener`，经过不可伪造的 `RelayGuardMiddleware` 校验后，仅放行 E2EE 端点；网关用该配对设备的对称密钥验证重放并解密内层请求，在本地环回转发给真实业务路由，再将响应压缩加密后沿原路返回。

---

## 3. 控制面：无状态边缘调度与密钥隔离

控制面可部署在任意 Serverless Edge 平台（如 Cloudflare Workers），**完全不依赖 KV、D1 或外部数据库**，单次冷启动毫秒级，千万级月请求仅数美元。

### 3.1 确定性设备标识与所有权防抢注

为了实现无数据库寻路，每台本地网关由持久化随机 `machine_id` 派生两个哈希：

- **短路由标识 `sid`**（公开，用于拼域名）：`SHA256(machine_id)[:8]`（8 位十六进制，如 `a1b2c3d4`）。
- **所有权哈希 `owner_hash`**（防碰撞抢注）：`SHA256("owner:" + machine_id)`（取 32~64 位十六进制）。

> **为什么要同时存在 `sid` 和 `owner_hash`？**  
> 8 位 hex 只有 32-bit 熵，若仅按 `sid` 抢占域名，碰撞或暴力猜测会造成会话劫持。将 `owner_hash` 写入签名令牌后，中继服务器在已有活跃域名的情况下，使用**恒定时间比较（Constant-Time Compare）**校验新连入网关的 `owner_hash`，不一致则直接返回 `403 domain_owner_mismatch`，彻底阻断跨设备抢占。

### 3.2 `RELAY_POOL` 声明式配置模型

所有中继节点通过一条 JSON 环境变量声明，支持热更新、零停机扩缩容：

```json
[
  {
    "id": "ap1-direct",
    "region": "ap",
    "priority": 10,
    "endpoint": "wss://ctl.ap1.example.com/_mgy_tunnel",
    "health_url": "https://ctl.ap1.example.com/healthz",
    "host_template": "r-{sid}.ap1.example.com",
    "secret_env": "RELAY_SECRET_AP1",
    "enabled": true
  },
  {
    "id": "us1-direct",
    "region": "us",
    "priority": 20,
    "endpoint": "wss://ctl.us1.example.com/_mgy_tunnel",
    "health_url": "https://ctl.us1.example.com/healthz",
    "host_template": "r-{sid}.us1.example.com",
    "secret_env": "RELAY_SECRET_US1",
    "enabled": true
  },
  {
    "id": "global-cdn-fallback",
    "region": "global",
    "priority": 999,
    "endpoint": "wss://relay.fallback.example.com/_mgy_tunnel",
    "health_url": "https://relay.fallback.example.com/healthz",
    "host_template": "r-{sid}.fallback.example.com",
    "secret_env": "RELAY_SECRET_FALLBACK",
    "enabled": true
  }
]
```

关键字段设计巧思：
- **`region` + 边缘地理感知**：调度器读取请求头中的边缘大洲信息（如 `request.cf.continent` → `ap / us / eu / auto`），将同大洲节点排在前面，再按 `priority` 升序排列。
- **`secret_env`（单节点独立密钥隔离）**：每台 VPS 配置独立的 256-bit HMAC 密钥（存为 Worker 加密 Secret）。**单台廉价 VPS 若不幸泄露，攻击者无法伪造池中任何其他节点的令牌**；运维只需在 JSON 中将其置为 `"enabled": false` 并轮换单机密钥即可完成止损。
- **`host_template`（客户端解耦核心）**：通过 `r-{sid}.<node>.example.com` 模板对外暴露在只读接口 `GET /api/relay/pool` 中（不暴露任何密钥与控制面 `endpoint`），客户端只需用本地记住的 `sid` 替换占位符即可自动发现新加入的任意域名节点。

### 3.3 无状态 HMAC 令牌规范

调度器为池中每个启用节点独立签发令牌：

```text
<prefix>.<base64url(JSON Claims)>.<base64url(HMAC-SHA256(secret, payload_b64))>
```

Payload Claims 极简结构：
```json
{
  "v": 1,
  "sid": "a1b2c3d4",
  "oh": "9f86d081884c7d659a2feaa0c55ad015",
  "dom": "r-a1b2c3d4.ap1.example.com",
  "reg": "ap",
  "iat": 1764000000
}
```

中继服务端收到 WebSocket 建连请求时，**无需回调调度器、无需查数据库**，仅需在内存完成 5 步校验：
1. IP 滑动窗口限流（防暴力建连）；
2. 恒定时间验证 HMAC-SHA256 签名与有效期（`iat` 校验未来偏移 `≤5min` 与最大存活期）；
3. 校验 `claims.dom` 符合本机允许的域名后缀白名单（`ALLOWED_SUFFIXES`）且不在保留域名黑名单（控制域名、主站、调度器域名等）；
4. 校验活跃容量未超过 `MAX_TUNNELS`；
5. 若该域名已存在活跃会话，恒定时间比对 `owner_hash`。

### 3.4 节点热扩容与优雅排空（零停机运维）

- **扩容新节点（全程客户端零改动）**：配好 2 条泛解析 DNS（`ctl.<id>` 与 `*.<id>`） → 启动单二进制中继并签发通配符证书 → 在调度器写入 `RELAY_SECRET_<ID>` 与 1 段 JSON → 立即生效。新启动网关秒级测速接入，存量网关在下一次周期刷新时若发现新节点显著更快则空闲无感迁入。
- **优雅下线旧节点（零中断）**：
  1. 在 `RELAY_POOL` 中将该节点改为 `"enabled": false`（**切勿直接杀进程**）；
  2. 新网关不再分配该节点；已有网关在刷新周期内感知当前节点已从池中移除，立即自动迁移到次优节点；
  3. 轮询该节点 `/healthz` 确认 `active_tunnels == 0` 后安全停机退订。

### 3.5 灰度开关与自托管逃生舱（BYO-Relay）

- **策略总闸（`RELAY_POLICY`）**：支持 `off`（一键 5 秒回滚旧通道）/ `spillover`（旧通道配额满时溢流）/ `prefer`（全量优先中继池），并可配合「旧通道只收不发（`ALLOW_NEW_LEGACY=false`）」平滑推动存量迁移。
- **BYO-Relay（脱离官方控制面）**：中继二进制内置离线签发子命令（`relay token --domain ... --secret ...`），隐私极致敏感或内网私有化用户无需部署边缘 Worker，直接单机运行中继 + 静态环境变量即可接入；移动端识别到非官方域名后自动禁止回拨官方 `/api/relay/pool`，实现彻底隔离。

---

## 4. 网关侧：智能选路、抗抖动迟滞与多级故障转移

公网选路最容易踩的坑是**「只看单次最小 Ping」**和**「频繁切线导致连接抖动」**。本架构在本地网关侧（`PoolProvider`）设计了一套经过真实跨国晚高峰考验的选路状态机。

### 4.1 物理直连优先测速（避开本地代理失真）

开发者电脑常驻本地代理（Clash / VPN / 系统 HTTP Proxy），其出口往往在美西或欧洲。若测速直接复用默认系统代理，会导致位于亚洲的网关误以为美西节点延迟最低，且一旦代理重启隧道就会断连。

- **策略**：测速客户端与 WebSocket 建连 Dialer **强制优先 `Proxy: nil` 走物理直连**；仅当直连失败（例如企业内网彻底封禁直出 TCP 443）且检测到环境变量代理时，才自动回退到 `ProxyFromEnvironment`。

### 4.2 丢包与抖动感知的三样本评分模型

对池中每个节点并行执行 **3 次轻量 HTTP `/healthz` 探针**（单次超时 `2.0s`，全池总预算 `5.5s`，开启连接复用 Keep-Alive）：
- **样本 0（冷连）**：暴露 TCP SYN 丢包与 TLS 握手慢；
- **样本 1、2（热连）**：复用同一连接，精准暴露晚高峰重传与抖动尖刺。

评分公式（分数越低越优）：

$$\text{Score} = \begin{cases} \dfrac{\text{warmMin} + 3 \times \text{warmMax}}{4} + \text{coldPenalty}, & \text{3/3 成功} \\[8pt] \text{warmScore} + \text{coldPenalty} + 100\text{ ms}, & \text{2/3 成功（偶发丢包）} \\[8pt] \text{rawRTT} + 1000\text{ ms（且硬排在健康节点之后）}, & \text{1/3 成功（严重丢包）} \end{cases}$$

其中冷连尖刺惩罚为：当 `coldRTT > 900ms` 时，$\text{coldPenalty} = \min\left(\dfrac{\text{coldRTT} - 900\text{ms}}{4},\ 200\text{ms}\right)$。

> **工程直觉**：用 `25% min + 75% max` 替代 `min()`，能立刻惩罚「平时 49ms、偶尔抖到 302ms」的不稳定线路；同时对连续 2 次失败且耗时 `≥1.5s` 的节点提前短路中止，防止死节点拖慢启动速度。

### 4.3 15ms 决胜带（Tiebreak Band）

当两个健康节点的综合得分相差 **`≤ 15ms`** 时，认为延迟体验无感，**交回调度器下发的 `region + priority` 顺序决胜**。  
这一设计赋予了运维极强的**成本与负载调控能力**：例如将高流量廉价节点设为更高优先级，白天延迟相近时优先替按流量计费的高价精品线路卸压；一旦廉价节点在晚高峰出现抖动丢包、得分落后超过 15ms，客户端自动滑向精品线路。

### 4.4 四层闭环调度与零中断滞回迁移（Hysteresis）

```mermaid
stateDiagram-v2
    [*] --> StartupRace: 启动并发 3 样本测速
    StartupRace --> Serving: 锁定最优节点 (3条并行 yamux)
    Serving --> SlotSelfHeal: 单条连接断开 (其余 2 条继续服务)
    SlotSelfHeal --> Serving: 退避重连恢复满槽位
    Serving --> RuntimeDegraded: 2m yamux Ping 连续 3 次 >=450ms
    Serving --> PeriodicReprobe: 每 45m 本地重测 (零 Worker 请求)
    Serving --> PoolRefresh: 每 6h 拉取 Worker 更新池与令牌
    RuntimeDegraded --> IdleEval: 触发拥堵逃逸评估 (10m 冷却)
    PeriodicReprobe --> IdleEval: 常规更优节点评估
    PoolRefresh --> ForceMigrate: 当前节点已从池中下线
    PoolRefresh --> IdleEval: 当前节点仍在池中
    IdleEval --> Serving: 有活跃流或未达滞回阈值 (保持不动)
    IdleEval --> SmoothSwitch: 活跃流==0 且达到滞回条件
    ForceMigrate --> Serving: 重连新节点并更新广播地址
    SmoothSwitch --> Serving: 优雅关闭旧会话并切入新节点
    Serving --> Failover: 全部槽位连续 3 次建连失败
    Failover --> Serving: 切换池中次优健康节点
    Failover --> FallbackTransport: 全池宕机触发 OnAllFailed
```

**空闲零中断与滞回条件**（严禁在流式会话、文件传输中途断线）：
1. **双重空闲检查**：评估前检查 `totalNumStreams() == 0`，测速完成后、关闭旧会话前**再次检查 `totalNumStreams() == 0`**，避免探针期间新进来的请求被截断。
2. **三档迁移阈值（防路由震荡）**：
   - **丢包逃逸**：当前节点出现探针丢包，且存在零丢包、综合分更低的节点 → **立即迁移**。
   - **拥堵逃逸**（2 分钟后台 `yamux.Ping()` 连续 3 次 `≥450ms` 触发）：新节点快 **`≥ 30ms` 且降幅 `> 25%`** → 迁移。
   - **常规择优**（45 分钟本地重测 / 6 小时池刷新）：新节点快 **`≥ 50ms` 且降幅 `> 40%`** → 迁移。

### 4.5 操作系统休眠/唤醒毫秒级自愈（Clock-Jump Detector）

笔记本合盖休眠再唤醒后，底层 TCP 往往进入「半开假死（Half-Open）」状态，标准心跳要等 60~75 秒读超时才能发现断连。

- **机制**：客户端 WebSocket 封装层每 `5s` 采样一次当前时间，同时计算**墙钟差 `wallGap`** 与 **单调时钟差 `monoGap`**，取 `gap = max(wallGap, monoGap)`：
  - macOS / Linux 休眠时单调时钟暂停、墙钟向前跳变 → 被 `wallGap` 捕获；
  - 部分 Windows 睡眠状态下两者均推进 → 被 `monoGap` 捕获；
  - NTP 向后校时为负差值 → 自动忽略不误报。
- 当 `gap ≥ tickInterval + 25s` 时判定发生过休眠唤醒：立即将读超时收紧为 **`4s`** 并发送一次即时 WebSocket Ping——若隧道已死则在 **4 秒内** 触发极速重连，若隧道仍活则收到 Pong 后无损恢复长超时。

---

## 5. 数据面：多连接 `yamux` 隧道池与小内存极致优化

### 5.1 为什么用「3 条并行 TCP/WSS + `yamux`」而不是单连接或 UDP/QUIC？

1. **为什么不做 UDP/QUIC**：跨境家宽与企业防火墙普遍对 UDP 443 实施激进 QoS 限速或直接丢弃；纯 TCP 443 标准 HTTPS/WSS 具备最高穿透率与兼容性。
2. **为什么单条 TCP + `yamux` 不够**：在跨境高丢包链路上，单一 TCP 拥塞窗口一旦触发重传，该连接上复用的所有 `yamux` 逻辑流会同时卡死（TCP 队头阻塞）。实测在 1MB 文件传输期间并发小包探活，单连接下小包首字节耗时可飙升至 **~6.9 秒**；升级为 **3 条并行 TCP 隧道池** 后，同场景小包中位延迟稳定在 **~405 ms**，且单条 TCP 意外重置时另外 2 条连接无缝承接流量，用户完全无感。

### 5.2 多连接槽位（Slot）与进程代际（Generation）协议

网关向控制面反连时附加查询参数：`wss://ctl.<node>.example.com/_mgy_tunnel?conn=<0..N>&gen=<8hex>`。
- **能力协商**：服务端在 WebSocket `101 Switching Protocols` 响应头返回 `X-Relay-Pool-Max: 4`，网关据此将并发数钳位在 `min(localDesired, serverMax)`，同时向后兼容只支持单连接的老服务端。
- **槽位独立愈合与防僵尸堆积**：
  - `slot 0` 先建连完成能力探测，其余槽位错峰 `80ms` 建连；
  - 同一 `gen` 内单槽位断线重连仅替换该 `conn` 槽位；
  - 网关重启产生新 `gen` 时，服务端原子淘汰旧 `gen` 的全部残留连接；
  - 不带 `?conn=` 的老客户端退化为 1:1 整体替换。

### 5.3 服务端分发与 0-RTT 反代技巧

- **最小负载 + 轮询分发**：收到公网请求时，在 `tunnelGroup` 的所有存活 `yamux` 连接中计算 `load = activeStreams + session.NumStreams()`，按最小负载排序（相同负载通过原子自增 `rr` 轮转打散），若首选连接恰好在 `OpenStream()` 瞬间断开，自动回退到同组下一条存活连接。
- **关键避坑：`ReverseProxy` 关闭 `KeepAlives` (`DisableKeepAlives: true`)**  
  这是生产环境极具价值的优化：传统 HTTP 反代需要复用后端连接池来省 TCP 握手，但在这里 `DialContext` 只是在**已经常驻的 `yamux` 会话上开一条内存逻辑流（0-RTT）**！开启 HTTP/1.1 闲置连接池反而会因流回收时序导致非幂等 `POST` 请求偶发撞上 EOF `502 Bad Gateway`。显式设 `DisableKeepAlives: true` + `DisableCompression: true`（透明保留上游压缩与 ETag）+ `FlushInterval: -1`（保障 SSE 实时吐流）可彻底消除偶发 502。
- **调大流控窗口**：将 `yamux.MaxStreamWindowSize` 从默认 256 KiB 提至 **`1 MiB`**，避免高 BDP（带宽时延积）跨洋链路触发窗口停顿。

### 5.4 1C1G 廉价 VPS 单机承载 500~1,500 网关的内存工程

通过以下 4 项 Go 运行时与缓冲池优化，单台 1 核 1GB RAM 的廉价 VPS 空闲 RSS 仅 **~10.5 MB**，每多连入一台 3 隧道网关仅增耗 **~50–100 KB**：

1. **对齐 TLS 记录大小的读缓冲**：`ReadBufferSize = 16 KiB`（TLS 单帧上限为 16 KiB，避免默认的 64 KiB 造成大量闲置连接内存膨胀）；
2. **池化写缓冲（闲置 0 字节占用）**：配置 Gorilla WebSocket `WriteBufferPool = &sync.Pool{}`（`32 KiB`），连接空闲时不持有写缓冲区；
3. **全局共享反代拷贝缓冲**：所有 `tunnelGroup` 的 `httputil.ReverseProxy` 共用同一个 `32 KiB` `sync.Pool`（`BufferPool`）；
4. **反压与软内存上限**：单隧道并发流信号量（如 `MaxStreamsPerTunnel = 64`，超限即返回 `429 tunnel_busy` 防单用户打爆全局） + systemd 配置 `GOMEMLIMIT=450MiB` 与 `LimitNOFILE=65536`。

---

## 6. 安全模型：零知识 E2EE 与不可伪造防降级边界

多地域中继池的核心前提是**「可以把任意廉价/第三方 VPS 放进池子，而无需信任它们」**。因此中继层和加密层必须强耦合设计。

### 6.1 不可伪造的物理级隔离边界（不信任 HTTP Header）

很多系统试图靠中继注入 `X-From-Relay: 1` 头来区分内外网流量，但一旦配置疏漏就可能被绕过。本方案在网关进程内采用**传输层物理隔离**：

1. 网关的 `PoolProvider` 收到 `yamux.AcceptStream()` 后，**不走本机回环 TCP 端口**，而是直接送入进程内自定义 `net.Listener`（`StreamListener`，基于有缓冲 Go channel）。
2. 为该 `StreamListener` 挂载独立的 `http.Server`，在其 `ConnContext` 钩子中无条件注入**包内未导出的私有 Context Key**（如 `relayTransportKey`）。
3. `RelayGuardMiddleware` 检查该 Context Key：
   - **仅放行极小核心白名单**：`GET /healthz`、`POST /api/v1/e2ee/pair`、`POST /api/v1/e2ee/rpc`、`GET /api/v1/e2ee/ws`（以及可选的只读静态 PWA 引导壳；纯原生 App 用户还可通过 `DISABLE_WEB=1` 彻底禁用静态页，防范恶意中继篡改浏览器 JS）。
   - **其余一切明文业务路由无条件返回 `HTTP 426 Upgrade Required` (`e2ee_required`)**。
   - 局域网直连（LAN）与私有组网监听在另一个普通 Listener 上，完全不受影响。

### 6.2 跨四端逐字节对齐的加密协议栈

选用全平台原生内置、免引入重型 C/WASM 依赖的标准密码原语（Go `crypto/*`、iOS `CryptoKit`、Android JCA API 26+、浏览器 `Web Crypto API`）：

| 环节 | 规范细节 |
| :--- | :--- |
| **密钥协商** | `ECDH P-256`（`secp256r1`），公钥统一采用 65 字节未压缩 SEC1（`0x04 \|\| X(32B) \|\| Y(32B)`），Base64URL 无填充 |
| **密钥派生** | 单块 RFC 5869 `HKDF-SHA256`：`HMAC-SHA256(HMAC-SHA256(salt, ikm), info \|\| 0x01)` → 32 字节对称密钥 |
| **认证加密** | `AES-256-GCM`，密文帧：`nonce(12B) \|\| ciphertext \|\| tag(16B)` |
| **加密配对** | 网关启动生成持久化身份公私钥；配对二维码/链接携带网关公钥 `pk`；客户端生成临时密钥派生 `pairKey` 加密提交配对码，网关回传 16 字节随机 `salt` 派生永久设备密钥 `deviceKey` |
| **HTTP 封装** | 所有业务 HTTP 请求封装进 `POST /api/v1/e2ee/rpc`（外层仅露 `X-E2EE-Device: <device_id>`），内含真实 Method/Path/Headers/Body，AAD 绑定方向与设备 ID（`<proto>:<device_id>:c2s` / `s2c`） |
| **WebSocket 封装** | 统一连至 `GET /api/v1/e2ee/ws?d=<device_id>`，第 0 帧为加密控制帧（含真实 WS Path、鉴权票据与能力协商），后续双向消息全密文二进制帧转发 |

### 6.3 抗主动重放与抗帧重排

零知识中继意味着必须假设**恶意中继可能截留并重放密文**：
- **HTTP RPC & WS Frame 0 重放防护**：内层明文携带毫秒时间戳 `ts` 与唯一随机 `req_id`；网关 `ReplayGuard` 校验 `|now - ts| ≤ 5min`，并用定长 FIFO/LRU 滑动窗口（如 16,384 条、TTL 10 分钟）对 `(deviceID, reqID)` 去重。遇到设备时钟漂移返回服务端时间戳，客户端自动校准 `clockOffsetMs` 后重试。
- **WebSocket 逐帧序号绑定（`ws-seq1`）**：双向各自维护单调递增帧号 `seq`，并将 `seq` 编入每一帧 AES-GCM 的 AAD 中，彻底阻止恶意中继重放、乱序、截断或跨方向反射 WS 数据帧。

### 6.4 二进制帧 + RFC 1951 压缩（解决密文吞吐瓶颈）

如果简单地把 HTTP Body 做 Base64 塞进 JSON 再加密，会产生 **+33% 膨胀** 且外层无法被 Nginx/CDN 压缩（因为密文高熵不可压缩）。  
因此**压缩必须在加密之前于应用层内层完成**：
- **Binary v2 帧格式**（首字节魔数天然与旧版 JSON `'{' (0x7b)` 互斥，100% 向后兼容）：
  - `0x01`: `[0x01][u32 BE metaLen][metaJSON][rawBody]`（零 Base64 膨胀）
  - `0x02`: `[0x02][raw-deflate([u32 BE metaLen][metaJSON][rawBody])]`（RFC 1951 raw deflate，四端原生 API 均内置支持）
- **智能跳过**：`< 512 B` 小包及已压缩媒体类型（`image/*`、`video/*`、`audio/*`、`pdf`、`zip`、`gzip`）自动跳过压缩；文本/JSON 类业务实测体积缩小 **4× ~ 7.5×**，不仅大幅加速弱网体验，还直接将 VPS 月流量承载上限扩大数倍。

---

## 7. 客户端自治：移动断线寻路与浏览器跨节点免重配 SSO

当本地网关自动从节点 A 迁移到节点 B 时，客户端如何做到**零人工干预、零 App 发版、零重新配对**？

### 7.1 原生移动端双通道追踪（iOS / Android / 桌面小组件）

```mermaid
sequenceDiagram
    participant App as 手机 App / 小组件
    participant OldVPS as 旧节点 (ap1)
    participant Edge as 边缘调度器 (/api/relay/pool)
    participant NewVPS as 新节点 (ap2)
    participant GW as 本地网关 (已迁移至 ap2)

    Note over App,GW: 场景 A：在线平滑切换（零探测开销）
    App->>NewVPS: (任意业务请求或旧连接切换前最后一帧)
    GW-->>App: E2EE 加密响应头 X-Cloud-URL: https://r-sid.ap2.example.com
    App->>App: AES-GCM 解密验真后直接信任并持久化新地址

    Note over App,GW: 场景 B：息屏离线后唤醒，旧节点已失联
    App->>OldVPS: POST /api/v1/e2ee/rpc
    OldVPS-->>App: HTTP 503 {"error":"gateway_offline"}
    App->>Edge: GET /api/relay/pool (15m 本地缓存，强刷带 5m 冷却)
    Edge-->>App: 返回所有节点 host_template 列表
    par 并发探测全部候选节点 (单飞合并防风暴)
        App->>NewVPS: GET https://r-sid.ap2.example.com/healthz
        App->>OldVPS: (已排除当前失败节点)
    end
    NewVPS->>GW: 透传 /healthz
    GW-->>App: 200 OK (含 gateway_id / 公钥指纹)
    App->>App: 核验 expectedGatewayId 一致 -> 锁定 ap2 并刷新小组件
```

**关键工程防呆**：
1. **单飞合并（Single-Flight）**：首屏可能同时发起 5~10 个并发请求全部撞上 `503`，`RelayPoolResolver` 按 `(failedOrigin, epoch)` 合并为单次并发探活任务，避免探活风暴。
2. **公钥指纹防串台**：并发探测 `/healthz` 时必须核验返回的 `gateway_id`（由配对时记住的网关 E2EE 公钥派生），拒绝任何非本机网关的响应。
3. **冷却防打爆**：普通缓存 TTL 15 分钟；若缓存内所有节点均不可达（可能是新上线了未缓存的新 VPS），允许触发一次带 **5 分钟冷却** 的强制刷新，防止电脑关机期间手机反复轮询打爆边缘调度器。
4. **区分中继层 503 与业务层 503**：严格解析响应体，只有中继层 `gateway_offline` / `502` / `530` 才触发切节点；本地上游业务异常返回的 503 不应盲目迁移。

### 7.2 浏览器 / Web PWA 的致命难题与破局：永久门户 SSO + 503 自愈页

移动端 App 有统一的本地存储（Keychain / SharedPreferences），换个域名依然共享密钥；但**浏览器严格遵循同源策略（Same-Origin Policy）**——一旦域名从 `r-sid.ap1.example.com` 变成 `r-sid.ap2.example.com`，`localStorage` 全部清空，用户就会被踢回重新配对！

本架构用两个精巧设计彻底根治该问题：

1. **永久专属门户（`https://<sid>.example.com`）作为中央凭据保险箱**：
   - 用户只需收藏这一个**永不改变**的专属域名（由边缘 Worker 直接吐出轻量静态 HTML，无需回源）。
   - 该固定域名下的 `localStorage` 保存用户的 E2EE 设备凭据（`device_id`、`device_key`、`bearer`）。
   - 打开门户时，浏览器用 `Promise.any` 并发探测同 `sid` 的全部候选节点 `/healthz`；锁定活跃节点后，将凭据编码放入 **URL Fragment（`#handoff=<base64url>`）** 跳转到目标节点页面。
   - **安全关键**：HTTP 规范保证 `#fragment` **永远不会随网络请求发给中继服务器或记入任何访问日志**；目标页脚本一加载即提取凭据写入本地并调用 `history.replaceState` 抹除地址栏哈希。
   - 反之，若用户直接打开了某台新节点的 URL 且该域无本地凭据，页面会以 `?next=<new_node>` 短暂回跳固定门户做 ~80ms 无感 SSO 取回凭据再跳回。
2. **中继内置 503 自动自愈 HTML 页**：
   - 当浏览器直接打开旧书签 `https://r-sid.old-node.example.com/` 且该节点返回离线（`Accept: text/html`）时，中继不返回冷冰冰的 JSON 报错，而是返回一个轻量的自愈 HTML 页：
   - 页面 JS 自动拉取 `/api/relay/pool`，并发探测其余节点 `/healthz`，将当前旧域 `localStorage` 中的凭据打包进 `#handoff=...`，直接 `location.replace()` 无感跳转到当前活跃节点！
3. **严格同 `sid` CORS 白名单**：
   - 上述跨节点前端探活与配对依赖浏览器 CORS；中继服务器**绝不开 `Access-Control-Allow-Origin: *`**，仅对 `/healthz` 与 `/api/v1/e2ee/pair` 校验 `Origin` 必须属于**同一个 8 位 `sid`**（`<sid>.example.com` 或 `r-<sid>.*`），杜绝跨租户探测与滥用。

---

## 8. 运维加固、成本熔断与生产级踩坑避雷清单

以下是该节点池在多地域异构 VPS（混合廉价年付小鸡 + 公有云免费/赠金实例）真实生产运行中沉淀的高价值避雷经验：

### 8.1 域名与 TLS 接入的两种互补模式

| 维度 | 模式 A：二级泛域名灰云直连（DNS Only）⭐ 主力推荐 | 模式 B：一级泛域名橙云代理（CDN Proxied）🛡️ 应急兜底 |
| :--- | :--- | :--- |
| **域名形态** | `*.ap1.example.com` + `ctl.ap1.example.com` | `*.fallback.example.com` + `relay.fallback.example.com` |
| **DNS 记录数** | 仅 2 条 A 记录（灰云直指 VPS IP） | 仅 2 条 A 记录（橙云经 CDN 边缘回源） |
| **TLS 证书** | `acme.sh` + 最小权限 DNS-01 Token 自动签发与续期 Let's Encrypt ECDSA P-256 通配符证书 | CDN 15 年 Origin CA 证书（免维护 15 年），加密模式选 `Full (Strict)` |
| **适用场景** | 直连线路优秀的区域 VPS（延迟最低、无中转跳数） | 绕路廉价机房、防源站 IP 暴露、或穿透封禁直连 IP 的苛刻网络 |

> **🚨 经典深坑 1：CDN 免费 SSL 只覆盖一级泛域名**  
> Cloudflare Free Universal SSL 仅覆盖 `*.example.com`，**不覆盖二级泛域名 `*.ap1.example.com`**！如果误给二级泛域名打开橙云代理，客户端会直接报 `ERR_SSL_VERSION_OR_CIPHER_MISMATCH`。二级泛域名必须保持**灰云直连**并由 VPS 自行托管 Let's Encrypt 证书。
>
> **🚨 经典深坑 2：客户端 CDN Anycast 优选 DNS 必须按域名层级绕行**  
> 若 App 内置了 CDN 优选 IP 逻辑，必须限定**仅对 3 段一级域名（`*.example.com`）生效**；对 4 段及以上区域直连域名（`*.ap1.example.com`）必须走原生 DNS 直连 VPS，否则会把直连域名错误指向 CDN IP 导致 5 秒假死或 TLS 失败。
>
> **🚨 经典深坑 3：通配 Worker 路由勿拦截橙云中继流量**  
> 若为了实现永久门户而将 `*.example.com/*` 绑定到边缘 Worker，那么落在该主域名下的橙云中继节点流量也会穿透 Worker 触发空转发计费。最佳实践是将**橙云兜底节点放到独立二级域名或备用域名**，同时在主域通过边缘 WAF 规则在 Worker 执行前拦掉非 443/80 端口扫描和 CT 日志扫出的裸节点名（`ap1.example.com`），彻底消除扫描器产生的无效 Serverless 费用。

### 8.2 1C1G 小机内核与防火墙加固（弃用重型单机 WAF）

- **为什么不在 1GB VPS 上跑容器化 L7 WAF**：一来内存直接 OOM，二来数据面全程是 AES-256-GCM 密文，L7 WAF 根本看不见业务语义。
- **推荐零内存开销加固组合**：
  1. **原生 `nftables` 防火墙**：默认 `policy drop`，仅开放 TCP `22`（单 IP 限速 `10/min` 防爆破）与 TCP `443`（动态 per-IP 集合限制单 IP 最大并发连接 `200` 防 CC 耗尽），**直接丢弃 UDP 443**；
  2. **TCP 长连接内核调优（`/etc/sysctl.d/99-relay.conf`）**：
     ```ini
     net.core.default_qdisc = fq
     net.ipv4.tcp_congestion_control = bbr
     net.ipv4.tcp_slow_start_after_idle = 0   # 防止长连接短暂空闲后 cwnd 跌回初始值
     net.ipv4.tcp_mtu_probing = 1             # 自动探测路径 MTU，缓解跨境分片黑洞
     net.ipv4.tcp_sack = 1
     net.ipv4.tcp_recovery = 1                # RACK-TLP 加速丢包恢复
     net.ipv4.tcp_syncookies = 1
     net.ipv4.conf.all.rp_filter = 1
     net.core.somaxconn = 16384
     fs.file-max = 262144
     ```
  3. **小盘与进程防线**：`journald` 上限 `100M` 防撑爆 5~10GB 系统盘；systemd 启用 `NoNewPrivileges=true`、`ProtectSystem=strict`、`ProtectHome=true`、`PrivateTmp=true`、`ReadOnlyPaths=/etc/relay`。

### 8.3 按量计费云主机「自动流量熔断器」（零超额账单）

当节点池混入了按出站流量计费或有免费额度上限的公有云节点（如每月 200 GiB 免费出站）时，可部署极简的 **5 分钟级出站熔断器**：
- 通过 `systemd timer` 每 5 分钟读取 `vnstat --json m` 当月 TX 字节数；
- 触及 `额度 - 安全垫`（如 185 / 200 GiB）时，写入月度标记文件 `/var/lib/relay/tripped-YYYY-MM` 并执行 `systemctl stop relay`；
- 已连接网关在 3 次重试失败后**自动无感故障转移到池中其他 VPS**，全程不断服；
- 次月 1 日 UTC 00:00 定时器检测到月份切换，自动清除旧标记并 `systemctl start relay` 恢复服役。

### 8.4 异构节点池成本与容量参考基线

基于生产实测口径（Go 单二进制 + `bin2,flate` 4×–7.5× 压缩 + 3 条并行 `yamux`）：
- **单机瓶颈不在 CPU/内存，而在月流量与跨网晚高峰带宽**：单台 1C1G VPS 内存可稳扛 500~1,000 台同时在线网关（2GB 内存可扛 1,500+）。
- **线路互补策略**：用高流量低价年付机（1~3 TB/月，十余美元/年）承接欧美与大流量区域，用低延迟区域精品线路/BGP 节点承接亚太高敏区域，并用 `priority` 与 15ms 决胜带精细平衡流量配比——一套覆盖亚太/北美/欧洲的全球多活节点池，**年均基础设施成本可压缩至百美元级别**。

---

## 9. 借鉴落地路线图（MVP → 生产级）

如果你想在自己的项目中复用这套架构，建议按三个阶段渐进落地：

### 阶段一：极简可用闭环（1–2 天）
- [ ] 实现极简中继服务（`Host` 路由 + 单连接 `WSS/yamux` + 静态 HMAC-SHA256 令牌验签 + `/healthz`）。
- [ ] 在本地网关实现 `StreamListener` + `ConnContext` + `RelayGuardMiddleware`（明文返回 `HTTP 426`）。
- [ ] 跑通跨端 `ECDH P-256 + HKDF-SHA256 + AES-256-GCM` 基础 HTTP/WS 隧道。
- [ ] 1 台 VPS + 离线 Token 模式（BYO-Relay）完成端到端联调。

### 阶段二：无状态多节点池与高吞吐升级（3–5 天）
- [ ] 上线无状态边缘调度 Worker（`RELAY_POOL` JSON + 单节点独立密钥 + `/api/relay/pool` 只读清单）。
- [ ] 网关升级为 `PoolProvider`：物理直连优先 3 样本丢包评分 + 15ms 决胜带 + 空闲滞回切换 + 3 次失败 Failover。
- [ ] 升级至 **3 条并行 `yamux` 隧道池**（`conn` + `gen` 协议 + `DisableKeepAlives: true` + `1 MiB` 流窗口 + 内存缓冲池）。
- [ ] 启用应用层内层二进制封装 + RFC 1951 `raw deflate` 压缩。
- [ ] 客户端接入单飞 `RelayPoolResolver` 与加密响应头热更新。

### 阶段三：生产级高可用与全端体验抛光（按需迭代）
- [ ] 补齐 `ReplayGuard`（`±5m` + LRU 去重 + 时钟自校准）与 WS 逐帧序号 AAD（`ws-seq1`）。
- [ ] 为网关长连接加上 OS 休眠/唤醒双时钟跳变检测（4 秒快速自愈）。
- [ ] 为 Web 用户补齐永久专属门户 SSO（`#handoff` Fragment 传递凭据）与中继 503 自动自愈 HTML 页 + 严格同 `sid` CORS。
- [ ] 落地主机 `nftables` + BBR/FQ 内核加固、边缘 WAF 抗扫描规则、以及云主机 `vnstat` 月出站自动熔断。

---

## 10. 附录：本仓库参考实现索引

如需对照具体源码学习实现细节，可按职责查阅以下公开模块：

| 架构模块 | 仓库源码路径 | 核心职责 |
| :--- | :--- | :--- |
| **边缘调度 Worker** | [scripts/cloudflare-worker/worker.js](../scripts/cloudflare-worker/worker.js) | `RELAY_POOL` 解析、按大洲排序、单节点独立 HMAC 签发、`/api/relay/pool`、永久门户与 SSO |
| **中继服务端** | [cmd/relay/main.go](../cmd/relay/main.go) / [internal/relay/server.go](../internal/relay/server.go) / [internal/relay/token.go](../internal/relay/token.go) | WSS+`yamux` 多连接服务端、离线 Token CLI、最小负载分发、同 SID CORS 与 503 自愈页 |
| **网关节点池客户端** | [internal/relay/pool.go](../internal/relay/pool.go) / [internal/relay/wsconn.go](../internal/relay/wsconn.go) / [internal/relay/listener.go](../internal/relay/listener.go) | 3 样本丢包评分、滞回迁移、2m 拥堵巡检、45m 本地重测、休眠唤醒检测、内存 `StreamListener` |
| **传输抽象与切换** | [internal/tunnel/provider.go](../internal/tunnel/provider.go) | 多传输后端抽象、按需延迟加载兜底引擎、官方门户推导 |
| **零知识 E2EE 与防重放** | [internal/e2ee/crypto.go](../internal/e2ee/crypto.go) / [internal/e2ee/http.go](../internal/e2ee/http.go) / [internal/e2ee/ws.go](../internal/e2ee/ws.go) / [internal/e2ee/replay.go](../internal/e2ee/replay.go) | P-256 ECDH/HKDF/AES-256-GCM、`RelayGuardMiddleware`、`bin2,flate`、`ReplayGuard`、`ws-seq1` |
| **客户端自治寻路** | [RelayPoolResolver.swift](../ios/Multigravity/Services/RelayPoolResolver.swift) / [RelayPoolResolver.kt](../android/app/src/main/java/com/antigravity/mobile/data/service/RelayPoolResolver.kt) / [web/js/e2ee.js](../web/js/e2ee.js) | iOS / Android 单飞并发探活与公钥防串台、Web Crypto 透明劫持与跨节点凭据交接 |
| **自托管单机指南** | [docs/self_hosted_relay_guide.md](self_hosted_relay_guide.md) | BYO-Relay 单节点独立部署实操文档 |
