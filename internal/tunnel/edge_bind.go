package tunnel

import (
	"context"
	"fmt"
	"log/slog"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/edgebind"
)

// withEdgeBindAddr 在 macOS 上把 cloudflared 的边缘连接源地址绑定到物理网卡。
//
// TUN 型代理（Clash Verge、小火箭等）开启增强模式后会把 0.0.0.0/1 与
// 128.0.0.0/1 指向自己的 utun 网卡，从而接管默认路由。Cloudflare 边缘
// （198.41.128.0/17，端口 7844）因此被塞进代理通道，握手阶段就被 reset，
// 表现为隧道反复重连却永远起不来，切换代理时尤其明显。
//
// 绑定源地址后内核按源地址选路，边缘流量重新回到物理网卡。该做法不需要
// root 权限，也不写系统路由；每次拉起 cloudflared 都会重新解析当前物理网卡
// 地址，所以切换 Wi-Fi、换热点、隧道重连之后依然有效。
func withEdgeBindAddr(ctx context.Context, cfg *config.CloudflareConfig, args []string) []string {
	if !edgebind.Enabled() {
		return args
	}

	edgeIPVersion := ""
	if cfg != nil {
		edgeIPVersion = cfg.EdgeIPVersion
	}
	// 边缘强制走 IPv6 时绑定 IPv4 源地址没有意义，直接跳过。
	if !edgebind.AllowsIPv4(edgeIPVersion) {
		return args
	}

	ip, changed := edgebind.Resolve(ctx)
	if ip == "" {
		if changed {
			slog.Info(fmt.Sprintf("🔌 [Cloudflare] 边缘源地址绑定%s", edgebind.Describe(edgeIPVersion)))
		}
		return args
	}
	if changed {
		slog.Info(fmt.Sprintf("🔌 [Cloudflare] 边缘连接绑定物理网卡源地址 %s，避免被本机 TUN 代理接管", ip))
	}
	// --edge-bind-address 是 cloudflared 的全局参数，必须排在子命令之前。
	return append([]string{"--edge-bind-address", ip}, args...)
}
