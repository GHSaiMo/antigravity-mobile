package tunnel

import (
	"context"
	"testing"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/edgebind"
)

// 开启绑定时，全局参数必须排在 `tunnel` 子命令之前，
// 否则 cloudflared 会把它当成子命令参数而报错。
func TestWithEdgeBindAddrPrependsGlobalFlag(t *testing.T) {
	if !edgebind.Enabled() {
		t.Skip("仅在 macOS 且未禁用时校验")
	}
	base := []string{"tunnel", "--edge-ip-version", "auto", "run", "--protocol", "http2"}
	got := withEdgeBindAddr(context.Background(), &config.CloudflareConfig{EdgeIPVersion: "auto"}, base)
	if len(got) == len(base) {
		t.Skip("本机未解析出物理网卡地址，跳过")
	}
	if len(got) < 3 || got[0] != "--edge-bind-address" || got[1] == "" {
		t.Fatalf("全局参数位置错误: %v", got)
	}
	if got[2] != "tunnel" {
		t.Fatalf("--edge-bind-address 必须位于子命令之前: %v", got)
	}
}

// 关闭开关或边缘强制 IPv6 时，参数必须原样返回，不能影响既有行为。
func TestWithEdgeBindAddrNoop(t *testing.T) {
	base := []string{"tunnel", "run"}

	t.Setenv(edgebind.EnvSwitch, "0")
	if got := withEdgeBindAddr(context.Background(), &config.CloudflareConfig{}, base); len(got) != len(base) {
		t.Fatalf("禁用后不应改动参数: %v", got)
	}

	t.Setenv(edgebind.EnvSwitch, "1")
	if got := withEdgeBindAddr(context.Background(), &config.CloudflareConfig{EdgeIPVersion: "6"}, base); len(got) != len(base) {
		t.Fatalf("IPv6 边缘不应绑定 IPv4 源地址: %v", got)
	}
}
