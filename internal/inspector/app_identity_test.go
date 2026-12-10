package inspector

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

func TestAppBundleFromExecutable(t *testing.T) {
	cases := map[string]string{
		"/Applications/Antigravity.app/Contents/Resources/bin/language_server":                                                               "/Applications/Antigravity.app",
		"/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app/Contents/Resources/bin/language_server": "/Users/a/Library/Application Support/Antigravity work/Runtimes.noindex/Antigravity work.app",
		// The outermost bundle wins over nested helper bundles.
		"/Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper.app/Contents/MacOS/Antigravity Helper": "/Applications/Antigravity.app",
		"/APPLICATIONS/ANTIGRAVITY.APP/Contents/MacOS/Antigravity":                                                   "/APPLICATIONS/ANTIGRAVITY.APP",
		// Non-ASCII characters whose UTF-8 byte length changes under strings.ToLower must not mis-slice.
		"/Users/İ/Antigravity.app/Contents/Resources/bin/language_server": "/Users/İ/Antigravity.app",
		"/İİİİİ/a.app/x":                                 "/İİİİİ/a.app",
		"/.app/Contents/MacOS/bin":                       "",
		"/usr/local/bin/agy":                             "",
		"/opt/Antigravity/resources/bin/language_server": "",
		"":                              "",
		"/Applications/Antigravity.app": "",
	}
	for in, want := range cases {
		if got := AppBundleFromExecutable(in); got != filepath.FromSlash(want) {
			t.Errorf("AppBundleFromExecutable(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLookupProcessAncestors(t *testing.T) {
	orig := parentPIDFn
	t.Cleanup(func() {
		parentPIDFn = orig
		processAncestorsMu.Lock()
		processAncestorsCache = map[int]cachedAncestors{}
		processAncestorsMu.Unlock()
	})
	reset := func() {
		processAncestorsMu.Lock()
		processAncestorsCache = map[int]cachedAncestors{}
		processAncestorsMu.Unlock()
	}

	parents := map[int]int{500: 400, 400: 300, 300: 1, 700: 701, 701: 700}
	calls := 0
	parentPIDFn = func(pid int) int { calls++; return parents[pid] }

	reset()
	if got := LookupProcessAncestors(500, 4); !reflect.DeepEqual(got, []int{400, 300}) {
		t.Fatalf("chain = %v, want [400 300] (stops before launchd)", got)
	}
	before := calls
	if got := LookupProcessAncestors(500, 1); !reflect.DeepEqual(got, []int{400}) {
		t.Fatalf("depth 1 = %v", got)
	}
	if calls != before {
		t.Fatalf("expected cached walk, got %d extra parent lookups", calls-before)
	}
	reset()
	if got := LookupProcessAncestors(700, 6); !reflect.DeepEqual(got, []int{701}) {
		t.Fatalf("cycle must stop the walk, got %v", got)
	}
	for _, pid := range []int{0, 1, -3} {
		if got := LookupProcessAncestors(pid, 4); got != nil {
			t.Fatalf("LookupProcessAncestors(%d) = %v, want nil", pid, got)
		}
	}
	parentPIDFn = func(int) int { return 0 }
	reset()
	if got := LookupProcessAncestors(900, 4); len(got) != 0 {
		t.Fatalf("unknown parent must give an empty chain, got %v", got)
	}
}

func TestLookupProcessAncestorsRealProcess(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("parent lookup is POSIX only")
	}
	processAncestorsMu.Lock()
	processAncestorsCache = map[int]cachedAncestors{}
	processAncestorsMu.Unlock()
	chain := LookupProcessAncestors(os.Getpid(), 2)
	if len(chain) == 0 || chain[0] != os.Getppid() {
		t.Fatalf("LookupProcessAncestors(self) = %v, want parent %d first", chain, os.Getppid())
	}
}
