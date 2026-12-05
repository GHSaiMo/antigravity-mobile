// Package edgebind 让 Cloudflare 边缘连接固定从物理网卡发出。
//
// 背景：macOS 上开启 Clash Verge / 小火箭等 TUN 型代理后，代理会把
// 0.0.0.0/1 与 128.0.0.0/1 指向自己的 utun 网卡，从而覆盖默认路由。
// Cloudflare 边缘（198.41.128.0/17，端口 7844）的流量于是被塞进代理通道，
// 在握手阶段就被掐断，cloudflared 侧表现为：
//
//	TLS handshake with edge error: read tcp ...:7844: connection reset by peer
//
// 实测对照（同一时刻、同一边缘 IP）：把 socket 源地址绑定到物理网卡时
// TLS 1.3 握手成功，走默认路径则立即被 reset。可见问题既不在 cloudflared
// 参数，也不在 DNS（CF_DNS_RESOLVERS 已能解析出真实边缘 IP），
// 而是内核按路由表把连接送进了代理的虚拟网卡。
//
// cloudflared 本身提供全局参数 --edge-bind-address 用于绑定边缘连接的源地址。
// 绑定源地址后内核会按源地址选路，流量自然回到物理网卡。这样做的好处是
// 不需要 root 权限、不需要写系统路由、也不依赖任何外部守护进程，
// 并且在每次隧道重连时都能重新解析当前物理网卡地址，换 Wi-Fi 也不会失效。
package edgebind

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"
)

// EnvSwitch 用于关闭该行为，取值为 0/false/no/off/disable/disabled 时禁用。
const EnvSwitch = "MGY_EDGE_BIND"

var tunnelInterfacePrefixes = []string{"utun", "tun", "tap", "ppp", "ipsec"}

// Enabled 报告当前平台是否启用边缘源地址绑定。默认仅在 macOS 启用，
// 可用 MGY_EDGE_BIND=0 关闭。
func Enabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(EnvSwitch))) {
	case "0", "false", "no", "off", "disable", "disabled":
		return false
	}
	return runtime.GOOS == "darwin"
}

// IsTunnelInterface 判断网卡名是否为代理/隧道虚拟网卡。
func IsTunnelInterface(name string) bool {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return false
	}
	for _, prefix := range tunnelInterfacePrefixes {
		if strings.HasPrefix(n, prefix) {
			return true
		}
	}
	return false
}

// AllowsIPv4 报告在给定边缘 IP 版本下是否适合绑定 IPv4 源地址。
// 强制 IPv6 边缘时不加该参数，避免把只走 IPv6 的连接绑死在 IPv4 上。
func AllowsIPv4(edgeIPVersion string) bool {
	return strings.TrimSpace(strings.ToLower(edgeIPVersion)) != "6"
}

// ParseDefaultInterfaces 从 `netstat -rn -f inet` 输出中按出现顺序提取默认路由
// 使用的网卡名，并剔除隧道网卡。上游代理接管默认路由时，utun 会排在前面，
// 这里跳过后仍能拿到物理网卡。
func ParseDefaultInterfaces(netstatOut string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(netstatOut, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 4 || fields[0] != "default" {
			continue
		}
		iface := fields[len(fields)-1]
		if IsTunnelInterface(iface) || seen[iface] {
			continue
		}
		seen[iface] = true
		out = append(out, iface)
	}
	return out
}

// ParseHardwareDevices 从 `networksetup -listallhardwareports` 输出中提取网卡设备名，
// 并剔除隧道网卡，作为默认路由不可用时的兜底候选。
func ParseHardwareDevices(output string) []string {
	var out []string
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "Device:") {
			continue
		}
		dev := strings.TrimSpace(strings.TrimPrefix(line, "Device:"))
		if dev == "" || IsTunnelInterface(dev) || seen[dev] {
			continue
		}
		seen[dev] = true
		out = append(out, dev)
	}
	return out
}

// PhysicalIPv4 返回当前物理网卡的 IPv4 地址（如 10.6.6.140）。
//
// 解析顺序：默认路由指向的物理网卡 → 硬件端口列表中的物理网卡。
// 全部失败时返回空串，调用方应视为「不加参数」，保持 cloudflared 原有行为。
func PhysicalIPv4(ctx context.Context) string {
	if !Enabled() {
		return ""
	}
	for _, iface := range candidateInterfaces(ctx) {
		if ip := interfaceIPv4(ctx, iface); ip != "" {
			return ip
		}
	}
	return ""
}

func candidateInterfaces(ctx context.Context) []string {
	var candidates []string
	if out, err := run(ctx, "/usr/sbin/netstat", "-rn", "-f", "inet"); err == nil {
		candidates = append(candidates, ParseDefaultInterfaces(out)...)
	}
	if out, err := run(ctx, "/usr/sbin/networksetup", "-listallhardwareports"); err == nil {
		candidates = append(candidates, ParseHardwareDevices(out)...)
	}
	seen := map[string]bool{}
	uniq := candidates[:0]
	for _, c := range candidates {
		if !seen[c] {
			seen[c] = true
			uniq = append(uniq, c)
		}
	}
	return uniq
}

func interfaceIPv4(ctx context.Context, iface string) string {
	out, err := run(ctx, "/usr/sbin/ipconfig", "getifaddr", iface)
	if err != nil {
		return ""
	}
	ip := strings.TrimSpace(out)
	if !strings.Contains(ip, ".") || strings.Contains(ip, ":") {
		return ""
	}
	return ip
}

func run(ctx context.Context, name string, args ...string) (string, error) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, name, args...).Output()
	if err != nil {
		return "", err
	}
	return string(out), nil
}

var (
	lastMu   sync.Mutex
	lastBind string
)

// Resolve 返回本次启动 cloudflared 应当使用的 --edge-bind-address 取值。
// 与上次相同则不重复打印日志，避免隧道频繁重连时刷屏。
func Resolve(ctx context.Context) (ip string, changed bool) {
	ip = PhysicalIPv4(ctx)
	lastMu.Lock()
	defer lastMu.Unlock()
	changed = ip != lastBind
	lastBind = ip
	return ip, changed
}

// Describe 用于日志输出，说明为什么没有绑定。
func Describe(edgeIPVersion string) string {
	switch {
	case !Enabled():
		return fmt.Sprintf("未启用（%s 可开启）", EnvSwitch)
	case !AllowsIPv4(edgeIPVersion):
		return "边缘强制 IPv6，跳过源地址绑定"
	default:
		return "未找到物理网卡 IPv4 地址，沿用系统默认路由"
	}
}
