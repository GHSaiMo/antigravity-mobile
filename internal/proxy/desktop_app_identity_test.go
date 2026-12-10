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
		3001: {ExecutablePath: "/usr/local/bin/agy", CommandLine: "/usr/local/bin/agy remote-control serve"},
	}
	lookupProcessDetails = func(pid int) inspector.ProcessDetails { return details[pid] }
	lookupProcessAncestors = func(pid, depth int) []int {
		if pid == 2426 {
			return []int{2416}
		}
		return nil
	}

	desktop := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{PID: 2426, Port: 1}})
	want := DesktopAppIdentity{
		BundlePath:   filepath.FromSlash("/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app"),
		AncestorPIDs: []int{2416},
	}
	if got := desktop.UpstreamDesktopAppIdentity(); !reflect.DeepEqual(got, want) {
		t.Fatalf("UpstreamDesktopAppIdentity() = %+v, want %+v", got, want)
	}

	for name, info := range map[string]*inspector.InstanceInfo{
		"no upstream": nil,
		"cli flag":    {PID: 2426, IsCLI: true},
		"cli process": {PID: 3001},
		"unknown pid": {PID: 0},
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
