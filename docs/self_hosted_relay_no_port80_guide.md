# Multigravity (`mgy`) 无 80 端口自建中继配置指南（DNS-01 / 443 ALPN / 非标准端口 / 免费域名）

> 🌐 **简体中文** | [English](self_hosted_relay_no_port80_guide_en.md)  
> 📘 主指南：[自建中继节点（BYO-Relay）完整配置指南](self_hosted_relay_guide.md)

如果你的 VPS、NAT 主机或家用宽带**没有开放公网 80 端口**（甚至 **80 和 443 端口都不可用**），依然可以完整部署 Multigravity 自建零知识端到端加密中继（`mgy-relay`）。

80 端口仅在 ACME 使用 **HTTP-01** 自动签发 HTTPS 证书时需要；绕开 80 端口只需切换证书签发方式（**DNS-01** 或 **443 TLS-ALPN-01**），并将证书直接交由 `mgy-relay` 原生终止 TLS 或通过反代提供 HTTPS/WSS 即可。

---

## 目录

1. [适用场景与方案速选](#1-适用场景与方案速选)
2. [第 1 步：配置双域名 DNS 解析（含免费域名注意事项）](#2-第-1-步配置双域名-dns-解析含免费域名注意事项)
3. [第 2 步：无 80 端口签发与安装 HTTPS 证书](#3-第-2-步无-80-端口签发与安装-https-证书)
4. [第 3 步：部署 `mgy-relay`（Docker 原生 TLS / 非标准端口 / 裸机）](#4-第-3-步部署-mgy-relaydocker-原生-tls--非标准端口--裸机)
5. [第 4 步：签发离线 Token 与配置电脑端 `mgy`](#5-第-4-步签发离线-token-与配置电脑端-mgy)
6. [第 5 步：端到端验收与手机端配对](#6-第-5-步端到端验收与手机端配对)
7. [常见问题排查（FAQ）](#7-常见问题排查faq)

---

## 1. 适用场景与方案速选

动手前先确认你的服务器属于下面哪一种端口环境：

| 场景 | 端口条件 | 推荐证书签发方式 | 推荐部署方式 | 说明 |
| :--- | :--- | :--- | :--- | :--- |
| **方案 1（通用推荐）** | 仅封 80，或 **80 和 443 全封**（如 NAT VPS / 家宽） | **`acme.sh` + DNS-01** | Docker `mgy-relay` 原生直连 TLS（映射到 `443` 或高位端口如 `8443`） | 完全不依赖 80/443 入站，支持通配符证书，自动续期零中断（`SIGHUP` 热重载） |
| **方案 2（最省心）** | **仅封 80，公网 443 可用**，不想配 DNS API | **Caddy 自动 TLS-ALPN-01** | Caddy 监听 443 反代到 `127.0.0.1:8443` | 80 不通时 Caddy 自动回退 443 验证签发与续期（不支持通配符） |
| **方案 3（极简免反代）** | **仅封 80，公网 443 可用**，无 DNS API | **`acme.sh --alpn`** | `mgy-relay` 原生直连 TLS 监听 `443` | 首次签发需 443 临时空闲；续期需配合短暂停启容器，长期无人值守优先选方案 1 或方案 2 |

> **版本要求**：电脑端 `mgy >= v1.2.8`、手机端 iOS / Android App `>= v1.2.8`（推荐使用最新正式版）。

---

## 2. 第 1 步：配置双域名 DNS 解析（含免费域名注意事项）

`mgy-relay` 通过 HTTP `Host` 请求头区分控制面与业务隧道，且强制禁止控制域名与隧道域名同名，因此**必须准备两个不同的主机名**指向你的 VPS 公网 IP（下例以 `example.com` 演示，请替换为你的真实域名）：

| 角色 | 示例主机名 | DNS 记录 | 用途 |
| :--- | :--- | :--- | :--- |
| **控制域名** | `ctl.example.com` | `A` / `AAAA` → VPS IP | 电脑端 `mgy` 反向隧道接入（`/_mgy_tunnel`）与 `/healthz` 探活 |
| **隧道域名** | `dev.example.com` | `A` / `AAAA` → VPS IP | 手机端/Web 端远程连接地址与配对二维码内嵌域名 |

### 免费域名与 Cloudflare 避坑要点

1. **为什么不能用纯 IP**：Multigravity 强制走 HTTPS/WSS，纯 IP 既无受信任的域名 TLS 证书（会导致客户端 TLS 握手拒绝），也无法用两个不同 `Host` 区分控制面与业务隧道。
2. **免费域名只给单个主机名怎么办**：
   - 若免费域名服务商支持自定义子域名或托管到 Cloudflare/deSEC/ClouDNS（例如支持在你的域名下再建 `ctl.` 和 `dev.` 两条记录），直接按上表配置即可；
   - 若免费域名**不支持再建子域名**，请申请**两个不同的免费域名**分别作为控制域名和隧道域名（部署时把 `MGY_RELAY_ALLOWED_SUFFIXES` 显式设为空字符串 `""` 或填隧道域名对应后缀）。
3. **托管在 Cloudflare 时务必关闭小黄云**：将两条记录的代理状态设为 **仅限 DNS（DNS Only / 灰云）**，让流量直连你的 VPS，避免绕路增延迟或触发代理连接限制。

---

## 3. 第 2 步：无 80 端口签发与安装 HTTPS 证书

先在 VPS 上创建证书目录。注意：官方容器镜像 `ghcr.io/ghsaimo/mgy-relay` 默认以非 Root 用户 UID **`65532`** 运行，提前统一属主可避免容器启动读取证书时报错 `permission denied`：

```bash
sudo mkdir -p /opt/mgy-relay/certs
sudo chown -R 65532:65532 /opt/mgy-relay/certs
```

### 路线 A：DNS-01 签发（推荐，80 和 443 全封也适用）

1. **安装 `acme.sh` 并切换默认 CA 为 Let's Encrypt**（避免 ZeroSSL 额外注册 EAB 账号）：
   ```bash
   curl https://get.acme.sh | sh -s email=你的邮箱@example.com
   source ~/.bashrc
   ~/.acme.sh/acme.sh --set-default-ca --server letsencrypt
   ```

2. **通过 DNS API 签发同时覆盖双域名的证书**：

   - **Cloudflare DNS（最常见）**：在 Cloudflare 后台创建一个仅含 `Zone:DNS:Edit` 权限的 API Token，执行：
     ```bash
     export CF_Token="替换为你的Cloudflare_API_Token"
     ~/.acme.sh/acme.sh --issue --dns dns_cf \
       -d ctl.example.com \
       -d dev.example.com
     ```
     > 如果准备一台 VPS 带多台电脑，也可以直接签发通配符证书：`-d ctl.example.com -d "*.mgy.example.com"`。

   - **其他常见免费域名 / DNS 解析商**（将上面的环境变量与 `--dns` 参数替换为对应项即可）：
     | 解析商 | 环境变量 | `--dns` 参数 |
     | :--- | :--- | :--- |
     | **DuckDNS** | `export DuckDNS_Token="你的Token"` | `--dns dns_duckdns` |
     | **deSEC** | `export DEDYN_TOKEN="你的Token"` | `--dns dns_desec` |
     | **ClouDNS** | `export CLOUDNS_AUTH_ID="..."`<br/>`export CLOUDNS_AUTH_PASSWORD="..."` | `--dns dns_cloudns` |
     | **阿里云 DNS** | `export Ali_Key="..."`<br/>`export Ali_Secret="..."` | `--dns dns_ali` |
     | **腾讯云 DNSPod** | `export DP_Id="..."`<br/>`export DP_Key="..."` | `--dns dns_dp` |

3. **安装证书并配置无感自动续期热重载**：
   `mgy-relay` 原生监听 `SIGHUP` 信号热重载 TLS 证书，续期时无需重启容器、不会踢掉已连上的电脑隧道：
   ```bash
   ~/.acme.sh/acme.sh --install-cert -d ctl.example.com \
     --fullchain-file /opt/mgy-relay/certs/fullchain.pem \
     --key-file       /opt/mgy-relay/certs/privkey.pem \
     --reloadcmd      "chown 65532:65532 /opt/mgy-relay/certs/*.pem && chmod 640 /opt/mgy-relay/certs/privkey.pem && docker kill -s HUP mgy-relay 2>/dev/null || true"
   ```
   > 若采用裸机 `systemd` 部署而非 Docker，把 `--reloadcmd` 末尾替换为 `systemctl kill -s HUP mgy-relay` 即可。

---

### 路线 B：TLS-ALPN-01 签发（仅封 80、公网 443 可用，免配 DNS API）

- **B1（推荐，最省事）：直接用 Caddy 反代**  
  如果 VPS 的 443 端口空闲且公网可达，直接安装 Caddy 并在 `/etc/caddy/Caddyfile` 写入：
  ```caddyfile
  ctl.example.com, dev.example.com {
      reverse_proxy 127.0.0.1:8443
  }
  ```
  重载生效：`sudo systemctl reload caddy`。Caddy 在 80 端口不可达时会自动通过 **443 TLS-ALPN-01** 完成证书签发与自动续期。采用此方式时，下一步 `docker-compose.yml` 保持 `127.0.0.1:8443:8443` 且不填 `MGY_RELAY_TLS_CERT` / `MGY_RELAY_TLS_KEY`（参考[主指南第 2.0 节](self_hosted_relay_guide.md#20-使用官方预构建-docker-镜像快速部署推荐)）。

- **B2（免装反代）：`acme.sh --alpn` + `mgy-relay` 原生监听 443**  
  先确认 443 端口未被占用，签发证书：
  ```bash
  ~/.acme.sh/acme.sh --issue --alpn \
    -d ctl.example.com \
    -d dev.example.com
  ```
  随后执行与路线 A 第 3 步相同的 `--install-cert` 命令。
  > 注意：`--alpn` 每 60 天自动续期时需要临时绑定 443 端口；若 443 已被 `mgy-relay` 占用会导致续期失败，需在 `acme.sh` 续期钩子中配合 `--pre-hook "docker stop mgy-relay"` 与 `--post-hook "docker start mgy-relay"`。因此长期无人值守仍更推荐 **路线 A（DNS-01）** 或 **路线 B1（Caddy）**。

---

## 4. 第 3 步：部署 `mgy-relay`（Docker 原生 TLS / 非标准端口 / 裸机）

### 4.1 使用官方 Docker Compose 原生直连 TLS（推荐）

1. 生成 256-bit 随机签名密钥（妥善保管，切勿公开）：
   ```bash
   openssl rand -hex 32
   ```

2. 新建 `/opt/mgy-relay/docker-compose.yml`：
   ```yaml
   services:
     mgy-relay:
       image: ghcr.io/ghsaimo/mgy-relay:latest
       container_name: mgy-relay
       restart: unless-stopped
       ports:
         # 场景 1：公网 443 可用，宿主机 443 映射到容器内非特权端口 8443
         - "443:8443"
         # 场景 2：若 80 和 443 都被封（如 NAT VPS / 家宽），请注释上面一行并改为可用高位端口，例如：
         # - "8443:8443"
       volumes:
         - /opt/mgy-relay/certs:/certs:ro
       environment:
         # 替换为上面 openssl rand -hex 32 生成的 64 位十六进制密钥
         MGY_RELAY_SIGNING_SECRET: "替换为你的64位随机密钥"
         # 控制域名（与隧道域名必须不同）
         MGY_RELAY_CONTROL_HOSTS: "ctl.example.com"
         # 允许接入的隧道域名后缀（务必改掉默认的 .jiuge.space；若使用两个不同后缀的免费域名，留空 ""）
         MGY_RELAY_ALLOWED_SUFFIXES: ".example.com"
         # 容器内以非 Root UID 65532 监听 8443，直接启用原生 TLS
         MGY_RELAY_LISTEN: ":8443"
         MGY_RELAY_TLS_CERT: "/certs/fullchain.pem"
         MGY_RELAY_TLS_KEY: "/certs/privkey.pem"
   ```

3. 启动容器并验证服务端健康检查：
   ```bash
   cd /opt/mgy-relay
   docker compose up -d
   docker compose ps
   ```
   在任意机器测试 `/healthz`（若使用非 443 端口如 `8443`，URL 显式补上 `:8443`）：
   ```bash
   # 标准 443 端口：
   curl -s https://ctl.example.com/healthz

   # 非标准端口（以 8443 为例）：
   curl -s https://ctl.example.com:8443/healthz
   ```
   返回 `{"active_conns":0,"active_streams":0,"active_tunnels":0,"service":"mgy-relay","status":"ok",...}` 即表示服务端与 HTTPS 证书均已生效。

### 4.2 非 Docker 裸机 `systemd` 部署（可选）

如果直接在 VPS 宿主机运行 `mgy-relay` 二进制文件（编译与服务模板见[主指南第 2.1 – 2.4 节](self_hosted_relay_guide.md#21-编译-mgy-relay-单文件二进制非-docker-裸机部署)），只需在 `/etc/mgy-relay/relay.env` 中直接填入证书路径和监听端口：

```env
MGY_RELAY_SIGNING_SECRET=替换为你的64位随机密钥
MGY_RELAY_CONTROL_HOSTS=ctl.example.com
MGY_RELAY_ALLOWED_SUFFIXES=.example.com
# 443 可用写 :443；80/443 全封写可用高位端口如 :8443
MGY_RELAY_LISTEN=:443
MGY_RELAY_TLS_CERT=/opt/mgy-relay/certs/fullchain.pem
MGY_RELAY_TLS_KEY=/opt/mgy-relay/certs/privkey.pem
```

---

## 5. 第 4 步：签发离线 Token 与配置电脑端 `mgy`

### 5.1 在 VPS 签发离线 Token

在 `/opt/mgy-relay` 下运行：

- **标准 443 端口**：
  ```bash
  docker compose run --rm mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com/_mgy_tunnel
  ```

- **非 443 高位端口（以 `8443` 为例）**：
  ```bash
  docker compose run --rm mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com:8443/_mgy_tunnel
  ```
  > ⚠️ **注意**：即使使用非 443 端口，`--domain` 参数仍只写**纯域名 `dev.example.com`**（不要加 `:8443`），端口号在下一步的 `MGY_CUSTOM_RELAY_PUBLIC_URL` 中显式指定。

### 5.2 写入电脑端配置文件并重启 `mgy`

编辑运行 Antigravity 的电脑配置文件（macOS / Linux 为 `~/.multigravity/.env`，Windows 为 `%USERPROFILE%\.multigravity\.env`）：

- **标准 443 端口配置**：
  ```env
  MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
  MGY_CUSTOM_RELAY_TOKEN=mgyr1.粘贴上一步生成的完整Token
  MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
  ```

- **非 443 高位端口配置（以 `8443` 为例）**：
  ```env
  MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com:8443/_mgy_tunnel
  MGY_CUSTOM_RELAY_TOKEN=mgyr1.粘贴上一步生成的完整Token
  # 非 443 端口时此行不可省略，必须带上端口号，否则扫码配对地址会默认走 443
  MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com:8443
  ```

保存后重启电脑端网关（前台运行按 `Ctrl + C` 后重跑 `mgy`；后台服务执行 `mgy service restart`），日志出现以下输出即挂接成功：

```text
INFO ✅ [BYO-Relay] 自建 E2EE 中继隧道已连接 endpoint=wss://ctl.example.com/_mgy_tunnel url=https://dev.example.com
```

---

## 6. 第 5 步：端到端验收与手机端配对

1. **在任意机器跑两条自检命令**（非 443 端口请自行在域名后补 `:8443`）：
   ```bash
   # 1. 确认 active_tunnels 变为 1、active_conns >= 1
   curl -s https://ctl.example.com/healthz

   # 2. 用明文直接访问业务接口，预期必须返回 HTTP 426 e2ee_required
   curl -i https://dev.example.com/api/v1/version
   ```
   > 第 2 条返回 **`HTTP 426`** 及 `{"error":"e2ee_required", ...}` **不是故障**，而是证明整条自建隧道已打通且电脑端已强制拒绝一切明文请求。

2. **手机端配对与 5G 实测**：
   - 在电脑端运行 `mgy pair` 生成新二维码（已自动包含你的自建域名、端口与 E2EE 公钥）；
   - 打开手机端 Multigravity App，点击顶部主机名 → **「+ 添加主机」** 扫码更新；
   - **关闭手机 Wi-Fi，切到 5G / 4G 移动网络**，发一条测试消息后再次执行 `curl -s https://ctl.example.com/healthz`，确认 `total_streams` 实时递增即可。

---

## 7. 常见问题排查（FAQ）

1. **容器启动日志报 `open /certs/privkey.pem: permission denied`？**
   - `ghcr.io/ghsaimo/mgy-relay` 默认以非 Root UID `65532` 运行。在宿主机执行：
     ```bash
     sudo chown -R 65532:65532 /opt/mgy-relay/certs
     sudo chmod 640 /opt/mgy-relay/certs/privkey.pem
     sudo chmod 644 /opt/mgy-relay/certs/fullchain.pem
     docker compose restart mgy-relay
     ```

2. **直接填 VPS 纯 IP 访问，提示 TLS 握手拒绝或证书错误？**
   - 正常现象。Multigravity 客户端与网关强制 HTTPS/WSS，且 `mgy-relay` 依赖 HTTP `Host` 请求头区分控制面与业务隧道，不支持纯 IP 直连中继，请使用两个不同域名并配置受信任证书。

3. **电脑端日志报 `403 domain_not_allowed`？**
   - 检查 `MGY_RELAY_ALLOWED_SUFFIXES` 是否仍为默认的 `.jiuge.space`；若使用两个不同后缀的免费域名，请显式设为 `MGY_RELAY_ALLOWED_SUFFIXES: ""`（允许任意非保留域名）；
   - 检查控制域名与隧道域名是否误填成了同一个域名。

4. **用了非 443 端口（如 `8443`），电脑端连上了但手机扫码连不上？**
   - 检查电脑端 `~/.multigravity/.env` 是否漏写了带端口的 `MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com:8443`；省略该项时网关只会从 Token 的纯域名推导 `https://dev.example.com`（默认 443）。补齐后重启 `mgy` 并重新 `mgy pair` 扫码。

5. **用国外免费域名，DNS 解析会不会明显拉高日常对话延迟？**
   - 通常**不会明显拉高后续对话延迟**。DNS 解析仅在首次建连时发生，结果会被系统和本地 DNS 按 TTL 缓存；一旦建连成功，所有流式对话与隧道数据都直接走你到 VPS IP 的 TCP/TLS 连接。实际体验主要取决于 **VPS 本身到你本地网络的链路质量**，以及免费域名服务商的解析稳定性（避免频繁抽风或域名被回收）。

6. **怎么验证证书自动续期与 `SIGHUP` 热重载是否生效？**
   - 运行 `~/.acme.sh/acme.sh --list` 确认计划任务已注册；
   - 手动测试热重载并检查容器日志：
     ```bash
     docker kill -s HUP mgy-relay
     docker logs --tail 20 mgy-relay
     ```
     日志出现 `TLS certificates reloaded via SIGHUP` 即表示热重载链路正常，续期不会断开现有隧道。
