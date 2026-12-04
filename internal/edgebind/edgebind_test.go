package edgebind

import (
	"strings"
	"runtime"
	"testing"
)

func TestIsTunnelInterface(t *testing.T) {
	cases := map[string]bool{
		"utun4":    true,
		"utun10":   true,
		"tun0":     true,
		"tap1":     true,
		"ppp0":     true,
		"ipsec0":   true,
		"en0":      false,
		"en7":      false,
		"lo0":      false,
		"bridge0":  false,
		"":         false,
		"UTUN4":    true,
		" utun11 ": true,
	}
	for name, want := range cases {
		if got := IsTunnelInterface(name); got != want {
			t.Errorf("IsTunnelInterface(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestAllowsIPv4(t *testing.T) {
	cases := map[string]bool{
		"":     true,
		"auto": true,
		"4":    true,
		"6":    false,
		"6 ":   false,
		" 6":   false,
	}
	for v, want := range cases {
		if got := AllowsIPv4(v); got != want {
			t.Errorf("AllowsIPv4(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestEnabledRespectsEnvSwitch(t *testing.T) {
	t.Setenv(EnvSwitch, "1")
	if got, want := Enabled(), runtime.GOOS == "darwin"; got != want {
		t.Fatalf("Enabled() = %v, want %v（平台 %s）", got, want, runtime.GOOS)
	}
	for _, v := range []string{"0", "false", "OFF", "no", "disabled"} {
		t.Setenv(EnvSwitch, v)
		if Enabled() {
			t.Errorf("%s=%q 应关闭", EnvSwitch, v)
		}
	}
}

// 代理接管默认路由时，utun 会排在默认路由最前面。
// 这里必须跳到物理网卡，否则绑定的源地址根本不存在于该网卡上。
func TestParseDefaultInterfacesSkipsTunnel(t *testing.T) {
	out := `Routing tables

Internet:
Destination        Gateway            Flags               Netif Expire
default            198.18.0.1         UGScg                 utun4
default            10.6.6.1           UGScI                  en0
127                127.0.0.1          UCS                   lo0
`
	got := ParseDefaultInterfaces(out)
	want := []string{"en0"}
	if len(got) != len(want) || got[0] != want[0] {
		t.Fatalf("ParseDefaultInterfaces = %v, want %v", got, want)
	}
}

func TestParseDefaultInterfacesKeepsOrderAndDedup(t *testing.T) {
	out := `default            10.6.6.1           UGScI                  en0
default            10.6.6.1           UGScI                  en0
default            10.6.6.1           UGScI                  en1
`
	got := ParseDefaultInterfaces(out)
	if len(got) != 2 || got[0] != "en0" || got[1] != "en1" {
		t.Fatalf("ParseDefaultInterfaces = %v, want [en0 en1]", got)
	}
}

func TestParseDefaultInterfacesIgnoresNonDefault(t *testing.T) {
	out := `192.168.1      192.168.1.1        UGSc                  en0
198.41.128/17  10.6.6.1           UGSc                  en0
`
	if got := ParseDefaultInterfaces(out); len(got) != 0 {
		t.Fatalf("不应把非默认路由当默认路由，得到 %v", got)
	}
}

func TestParseHardwareDevices(t *testing.T) {
	out := `Hardware Port: Wi-Fi
Device: en0

Hardware Port: Thunderbolt Bridge
Device: bridge0

Hardware Port: Clash TUN
Device: utun4
`
	got := ParseHardwareDevices(out)
	want := []string{"en0", "bridge0"}
	if len(got) != len(want) {
		t.Fatalf("ParseHardwareDevices = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("ParseHardwareDevices = %v, want %v", got, want)
		}
	}
}

func TestResolveDisabledReturnsEmpty(t *testing.T) {
	t.Setenv(EnvSwitch, "0")
	if ip, _ := Resolve(t.Context()); ip != "" {
		t.Fatalf("禁用后不应解析出地址，得到 %q", ip)
	}
}

// 真实环境校验：确认解析出的源地址确实属于物理网卡，
// 而不是代理的 utun 地址（后者会让绑定完全失效）。
func TestPhysicalIPv4OnThisMachine(t *testing.T) {
	if !Enabled() {
		t.Skip("非 macOS 或已通过环境变量禁用")
	}
	ip := PhysicalIPv4(t.Context())
	if ip == "" {
		t.Skip("本机未找到物理网卡 IPv4，跳过")
	}
	t.Logf("解析到的物理网卡地址: %s", ip)
	if strings.Count(ip, ".") != 3 {
		t.Fatalf("不是合法 IPv4: %q", ip)
	}
	for _, iface := range candidateInterfaces(t.Context()) {
		if got := interfaceIPv4(t.Context(), iface); got == ip {
			t.Logf("命中的网卡: %s", iface)
			if IsTunnelInterface(iface) {
				t.Fatalf("不应命中隧道网卡 %s", iface)
			}
			return
		}
	}
	t.Fatalf("地址 %s 不属于任何候选物理网卡", ip)
}
