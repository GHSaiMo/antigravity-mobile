package proxy

import (
	"path/filepath"
	"reflect"
	"testing"

	"antigravity-mobile/internal/inspector"
)

func TestUpstreamDesktopAppIdentity(t *testing.T) {
	origDetails, origAncestors := lookupProcessDetails, lookupProcessAncestors
	t.Cleanup(func() { lookupProcessDetails, lookupProcessAncestors = origDetails, origAncestors })

	details := map[int]inspector.ProcessDetails{
		2426: {ExecutablePath: "/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app/Contents/Resources/bin/language_server"},
		2427: {
			ExecutablePath: "/Applications/Antigravity IDE.app/Contents/Resources/bin/agy",
			CommandLine:    "/Applications/Antigravity IDE.app/Contents/Resources/bin/agy --hub --hub-port=58123 --app_data_dir=antigravity",
		},
		2428: {
			ExecutablePath: "/Users/a/.gemini/bin/agy",
			CommandLine:    "/Users/a/.gemini/bin/agy --hub --hub-port=58124 --app_data_dir=antigravity",
		},
		3001: {ExecutablePath: "/usr/local/bin/agy", CommandLine: "/usr/local/bin/agy remote-control serve"},
		3002: {ExecutablePath: "/usr/local/bin/agy", CommandLine: "/usr/local/bin/agy --csrf_token=abc"},
	}
	lookupProcessDetails = func(pid int) inspector.ProcessDetails { return details[pid] }
	lookupProcessAncestors = func(pid, depth int) []int {
		switch pid {
		case 2426:
			return []int{2416}
		case 2427:
			return []int{2417}
		case 2428:
			return []int{2418}
		default:
			return nil
		}
	}

	desktop := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{PID: 2426, Port: 1}})
	want := DesktopAppIdentity{
		BundlePath:   filepath.FromSlash("/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app"),
		AncestorPIDs: []int{2416},
	}
	if got := desktop.UpstreamDesktopAppIdentity(); !reflect.DeepEqual(got, want) {
		t.Fatalf("UpstreamDesktopAppIdentity() = %+v, want %+v", got, want)
	}

	ideBundled := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{PID: 2427, Port: 1, AppDataDir: "/Users/a/.gemini/antigravity"}})
	wantIDEBundled := DesktopAppIdentity{
		BundlePath:   filepath.FromSlash("/Applications/Antigravity IDE.app"),
		AncestorPIDs: []int{2417},
	}
	if got := ideBundled.UpstreamDesktopAppIdentity(); !reflect.DeepEqual(got, wantIDEBundled) {
		t.Fatalf("UpstreamDesktopAppIdentity(IDE bundled agy --hub) = %+v, want %+v", got, wantIDEBundled)
	}

	ideExternal := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{PID: 2428, Port: 1, AppDataDir: "/Users/a/.gemini/antigravity"}})
	wantIDEExternal := DesktopAppIdentity{
		BundlePath:   "",
		AncestorPIDs: []int{2418},
	}
	if got := ideExternal.UpstreamDesktopAppIdentity(); !reflect.DeepEqual(got, wantIDEExternal) {
		t.Fatalf("UpstreamDesktopAppIdentity(IDE external agy --hub) = %+v, want %+v", got, wantIDEExternal)
	}

	for name, info := range map[string]*inspector.InstanceInfo{
		"no upstream":          nil,
		"cli flag":             {PID: 2426, IsCLI: true},
		"cli process":          {PID: 3001},
		"cli csrf_token":       {PID: 3002},
		"agy hub in cli dir":   {PID: 2428, AppDataDir: "/Users/a/.gemini/antigravity-cli"},
		"unknown pid":          {PID: 0},
	} {
		p := NewProxy(&stubDiscoverer{info: info})
		if got := p.UpstreamDesktopAppIdentity(); got.BundlePath != "" || len(got.AncestorPIDs) != 0 {
			t.Fatalf("%s: expected empty identity, got %+v", name, got)
		}
	}
	var nilProxy *Proxy
	if got := nilProxy.UpstreamDesktopAppIdentity(); got.BundlePath != "" {
		t.Fatalf("nil proxy: %+v", got)
	}
}
