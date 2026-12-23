package cockpit

import (
	"errors"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLooksLikeAntigravityNotRequiredWhenNotRunning(t *testing.T) {
	// Safety: this test must not kill a live IDE. It only checks the wait helper
	// against whatever the current machine state is, via a zero-duration wait
	// when already stopped — antigravityStillRunning is a pgrep, not a kill.
	_ = antigravityStillRunning()
	if waitUntilAntigravityExited(0) {
		t.Log("Antigravity is not running")
	}
}

func TestQuitAppDarwinAllowlist(t *testing.T) {
	// Whitelisted apps should pass check (even if osascript fails or succeeds depending on runtime)
	if !allowedQuitAppNames[antigravityAppName] {
		t.Errorf("expected %q to be in allowedQuitAppNames", antigravityAppName)
	}
	if !allowedQuitAppNames[antigravityIDEAppName] {
		t.Errorf("expected %q to be in allowedQuitAppNames", antigravityIDEAppName)
	}

	// Malicious / injected / non-whitelisted app names must be rejected with error
	dangerousNames := []string{
		`Antigravity" with administrator privileges --`,
		`Finder" and delay 5 --`,
		`Terminal`,
		`System Events`,
		`Calculator`,
		``,
	}
	for _, dangerous := range dangerousNames {
		err := quitAppDarwin(dangerous)
		if err == nil {
			t.Errorf("expected error for non-whitelisted app name %q, got nil", dangerous)
		}
	}
}

func TestParseLinuxAntigravityPIDs(t *testing.T) {
	psOut := strings.Join([]string{
		"1001 /usr/local/bin/agy remote-control serve",
		"1002 /usr/local/bin/agy --csrf_token=5aacbcc0-cf40-4b94-8f17-986485a8d0d5",
		"1003 /usr/bin/proxychains4 -q /usr/local/bin/antigravity-cli remote-control serve",
		"1004 /opt/antigravity/language_server_linux_x64 --standalone --http_server_port=50005",
		"1005 /opt/Antigravity/antigravity --no-sandbox",
		"1006 /usr/local/bin/agy --version",
		"1007 /usr/local/bin/agy status",
		"1008 /usr/bin/python3 helper.py agy remote-control serve",
		"1009 grep agy remote-control serve",
		"1010 /usr/bin/antigravity-app --no-sandbox",
		"1011 /usr/local/bin/antigravity-ide --ozone-platform=wayland",
		"1012 /usr/bin/python3 helper.py /usr/bin/antigravity-app",
		"9999 /usr/local/bin/agy remote-control serve",
	}, "\n")

	got := parseLinuxAntigravityPIDs(psOut, 9999)
	want := []int{1001, 1002, 1003, 1004, 1005, 1010, 1011}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseLinuxAntigravityPIDs() = %v, want %v", got, want)
	}
}

func TestLaunchLinuxAntigravitySystemdServices(t *testing.T) {
	origRunner := linuxSystemctlRunner
	origLookPath := linuxLookPath
	origStartLS := linuxStartStandaloneLS
	t.Cleanup(func() {
		linuxSystemctlRunner = origRunner
		linuxLookPath = origLookPath
		linuxStartStandaloneLS = origStartLS
		clearStoppedLinuxServices()
	})

	t.Run("restarts_cli_daemon_when_only_cli_unit_exists", func(t *testing.T) {
		clearStoppedLinuxServices()
		var restarted []string
		linuxSystemctlRunner = func(_ time.Duration, args ...string) error {
			if len(args) >= 2 && args[0] == "cat" && args[1] == "antigravity-cli-daemon.service" {
				return nil
			}
			if len(args) >= 2 && args[0] == "restart" {
				restarted = append(restarted, args[1])
				return nil
			}
			return errors.New("not found")
		}
		linuxLookPath = func(string) (string, error) { return "", errors.New("not found") }

		if err := launchLinuxAntigravity(); err != nil {
			t.Fatalf("launchLinuxAntigravity() error = %v", err)
		}
		want := []string{"antigravity-cli-daemon.service"}
		if !reflect.DeepEqual(restarted, want) {
			t.Fatalf("restarted = %v, want %v", restarted, want)
		}
	})

	t.Run("prefers_previously_stopped_service_when_both_units_exist", func(t *testing.T) {
		clearStoppedLinuxServices()
		recordStoppedLinuxServices([]string{"antigravity-cli-daemon.service"})
		var restarted []string
		linuxSystemctlRunner = func(_ time.Duration, args ...string) error {
			if len(args) >= 2 && args[0] == "cat" {
				return nil
			}
			if len(args) >= 2 && args[0] == "restart" {
				restarted = append(restarted, args[1])
				return nil
			}
			return nil
		}

		if err := launchLinuxAntigravity(); err != nil {
			t.Fatalf("launchLinuxAntigravity() error = %v", err)
		}
		want := []string{"antigravity-cli-daemon.service"}
		if !reflect.DeepEqual(restarted, want) {
			t.Fatalf("restarted = %v, want %v", restarted, want)
		}
	})

	t.Run("prefers_enabled_unit_when_both_units_exist_cold", func(t *testing.T) {
		clearStoppedLinuxServices()
		var restarted []string
		linuxSystemctlRunner = func(_ time.Duration, args ...string) error {
			if len(args) >= 2 && args[0] == "cat" {
				return nil
			}
			if len(args) >= 3 && args[0] == "is-enabled" && args[2] == "antigravity-ls.service" {
				return nil
			}
			if len(args) >= 2 && args[0] == "restart" {
				restarted = append(restarted, args[1])
				return nil
			}
			return errors.New("inactive")
		}

		if err := launchLinuxAntigravity(); err != nil {
			t.Fatalf("launchLinuxAntigravity() error = %v", err)
		}
		want := []string{"antigravity-ls.service"}
		if !reflect.DeepEqual(restarted, want) {
			t.Fatalf("restarted = %v, want %v", restarted, want)
		}
	})

	t.Run("falls_back_to_standalone_language_server", func(t *testing.T) {
		clearStoppedLinuxServices()
		linuxSystemctlRunner = func(_ time.Duration, _ ...string) error {
			return errors.New("no systemd")
		}
		linuxLookPath = func(file string) (string, error) {
			if file == "language_server" {
				return "/usr/local/bin/language_server", nil
			}
			return "", errors.New("not found")
		}
		var launched string
		linuxStartStandaloneLS = func(lsPath string) error {
			launched = lsPath
			return nil
		}

		if err := launchLinuxAntigravity(); err != nil {
			t.Fatalf("launchLinuxAntigravity() error = %v", err)
		}
		if launched != "/usr/local/bin/language_server" {
			t.Fatalf("launched = %q, want /usr/local/bin/language_server", launched)
		}
	})
}

func TestQuitAndRelaunchLinuxCliDaemonService(t *testing.T) {
	origRunner := linuxSystemctlRunner
	origFindPIDs := linuxFindPIDsFn
	origWait := linuxWaitExitedFn
	origSignal := linuxSignalFn
	t.Cleanup(func() {
		linuxSystemctlRunner = origRunner
		linuxFindPIDsFn = origFindPIDs
		linuxWaitExitedFn = origWait
		linuxSignalFn = origSignal
		clearStoppedLinuxServices()
	})

	clearStoppedLinuxServices()
	cliActive := true
	var calls []string
	var signals []syscall.Signal

	linuxSystemctlRunner = func(_ time.Duration, args ...string) error {
		calls = append(calls, strings.Join(args, " "))
		switch {
		case len(args) >= 3 && args[0] == "is-active" && args[2] == "antigravity-cli-daemon.service":
			if cliActive {
				return nil
			}
			return errors.New("inactive")
		case len(args) >= 2 && args[0] == "stop" && args[1] == "antigravity-cli-daemon.service":
			cliActive = false
			return nil
		case len(args) >= 2 && args[0] == "restart" && args[1] == "antigravity-cli-daemon.service":
			cliActive = true
			return nil
		default:
			return errors.New("not active")
		}
	}
	linuxFindPIDsFn = func() []int { return nil }
	linuxWaitExitedFn = func(time.Duration) bool { return !cliActive }
	linuxSignalFn = func(sig syscall.Signal) { signals = append(signals, sig) }

	if err := quitLinuxAntigravity(); err != nil {
		t.Fatalf("quitLinuxAntigravity() error = %v", err)
	}
	if cliActive {
		t.Fatalf("expected antigravity-cli-daemon.service to be stopped")
	}
	if len(signals) != 0 {
		t.Fatalf("expected no direct signals when systemd stop succeeded, got %v", signals)
	}

	if err := launchLinuxAntigravity(); err != nil {
		t.Fatalf("launchLinuxAntigravity() error = %v", err)
	}
	if !cliActive {
		t.Fatalf("expected antigravity-cli-daemon.service to be restarted")
	}

	joined := strings.Join(calls, "\n")
	if !strings.Contains(joined, "stop antigravity-cli-daemon.service") {
		t.Fatalf("expected stop call in %q", joined)
	}
	if !strings.Contains(joined, "restart antigravity-cli-daemon.service") {
		t.Fatalf("expected restart call in %q", joined)
	}
}

func TestParseDarwinAntigravityPIDs(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "groupchat-runtime")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")

	psOut := strings.Join([]string{
		"  31001 /Applications/Antigravity.app/Contents/MacOS/Antigravity",
		"  31002 /Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper (Renderer).app/Contents/MacOS/Antigravity Helper (Renderer) --type=renderer",
		"  31003 /Applications/Antigravity.app/Contents/Resources/bin/language_server --standalone --override_ide_name antigravity",
		"  31004 /Users/alice/Applications/Antigravity.app/Contents/MacOS/Antigravity",
		"  31005 /Users/alice/My Apps/Antigravity IDE.app/Contents/MacOS/Antigravity",
		"  31006 /Users/alice/Custom/MyAGY.app/Contents/MacOS/Antigravity",
		"  31007 /Users/alice/.gemini/antigravity/bin/language_server --standalone --csrf_token=abc",
		"  31008 /opt/homebrew/bin/agy remote-control serve --csrf_token=abc",
		"  31009 /Users/alice/Projects/groupchat-runtime/data/antigravity-ls/bin/language_server --standalone --headless",
		"  31010 /Applications/Cockpit Tools.app/Contents/MacOS/cockpit-tools",
		"  31011 /usr/bin/tail -f /Applications/Antigravity.app/Contents/Info.plist",
		"  31012 /bin/cat /Applications/Antigravity.app/Contents/Info.plist",
		"  31013 /opt/homebrew/bin/agy --version",
		"  31014 grep Antigravity.app",
		"  99999 /Applications/Antigravity.app/Contents/MacOS/Antigravity",
	}, "\n")

	desktop, all := parseDarwinAntigravityPIDs(psOut, 99999, "/Users/alice/Custom/MyAGY.app")
	wantDesktop := []int{31001, 31002, 31004, 31005, 31006}
	wantAll := []int{31001, 31002, 31003, 31004, 31005, 31006, 31007, 31008}
	if !reflect.DeepEqual(desktop, wantDesktop) {
		t.Fatalf("desktop PIDs = %v, want %v", desktop, wantDesktop)
	}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("all PIDs = %v, want %v", all, wantAll)
	}
}

func TestParseWindowsAntigravityPIDsAndCSV(t *testing.T) {
	t.Setenv("MGY_EXCLUDE_PROCESS_PATTERNS", "bot-isolated")
	t.Setenv("MGY_EXCLUDE_HEADLESS", "")

	rawJSON := `[
		{"ProcessId": 100, "Name": "Antigravity.exe", "ExecutablePath": "D:\\Apps\\Antigravity\\Antigravity.exe", "CommandLine": "\"D:\\Apps\\Antigravity\\Antigravity.exe\""},
		{"ProcessId": 101, "Name": "language_server_windows_x64.exe", "ExecutablePath": "D:\\Apps\\Antigravity\\resources\\bin\\language_server_windows_x64.exe", "CommandLine": "\"D:\\Apps\\Antigravity\\resources\\bin\\language_server_windows_x64.exe\" --standalone --csrf_token=abc"},
		{"ProcessId": 102, "Name": "language_server_windows_arm64.exe", "ExecutablePath": "", "CommandLine": ""},
		{"ProcessId": 103, "Name": "CustomAGY.exe", "ExecutablePath": "E:\\Portable\\CustomAGY.exe", "CommandLine": "\"E:\\Portable\\CustomAGY.exe\""},
		{"ProcessId": 104, "Name": "agy.exe", "ExecutablePath": "C:\\Users\\a\\bin\\agy.exe", "CommandLine": "agy.exe remote-control serve --csrf_token=xyz"},
		{"ProcessId": 105, "Name": "agy.exe", "ExecutablePath": "C:\\Users\\a\\bin\\agy.exe", "CommandLine": "agy.exe --version"},
		{"ProcessId": 106, "Name": "language_server_windows_x64.exe", "ExecutablePath": "C:\\bot-isolated\\language_server_windows_x64.exe", "CommandLine": "C:\\bot-isolated\\language_server_windows_x64.exe --standalone"},
		{"ProcessId": 107, "Name": "cockpit-tools.exe", "ExecutablePath": "C:\\Cockpit\\cockpit-tools.exe", "CommandLine": "cockpit-tools.exe"},
		{"ProcessId": 108, "Name": "mgy.exe", "ExecutablePath": "C:\\mgy\\mgy.exe", "CommandLine": "mgy.exe"},
		{"ProcessId": 999, "Name": "Antigravity.exe", "ExecutablePath": "C:\\Antigravity.exe", "CommandLine": "Antigravity.exe"}
	]`

	desktop, all := parseWindowsAntigravityPIDs(rawJSON, 999, `E:\Portable\CustomAGY.exe`)
	wantDesktop := []int{100, 103}
	wantAll := []int{100, 101, 102, 103, 104}
	if !reflect.DeepEqual(desktop, wantDesktop) {
		t.Fatalf("windows desktop PIDs = %v, want %v", desktop, wantDesktop)
	}
	if !reflect.DeepEqual(all, wantAll) {
		t.Fatalf("windows all PIDs = %v, want %v", all, wantAll)
	}

	csvOut := strings.Join([]string{
		`"Antigravity.exe","200","Console","1","120,000 K"`,
		`"language_server_windows_x64.exe","201","Console","1","80,500 K"`,
		`"CustomAGY.exe","202","Console","1","50,000 K"`,
		`"cockpit-tools.exe","203","Console","1","30,000 K"`,
		`"mgy.exe","204","Console","1","12,000 K"`,
	}, "\r\n")
	csvDesk, csvAll := parseWindowsTasklistCSV(csvOut, 999, `E:\Portable\CustomAGY.exe`)
	if !reflect.DeepEqual(csvDesk, []int{200, 202}) {
		t.Fatalf("csv desktop PIDs = %v, want [200 202]", csvDesk)
	}
	if !reflect.DeepEqual(csvAll, []int{200, 201, 202}) {
		t.Fatalf("csv all PIDs = %v, want [200 201 202]", csvAll)
	}
}

func TestQuitWindowsAntigravity_KillsSurvivingLanguageServerAndDetectsStuckProcess(t *testing.T) {
	origFind := winFindPIDsFn
	origWait := winWaitExitedFn
	origGraceful := winGracefulCloseFn
	origForce := winForceKillPIDsFn
	t.Cleanup(func() {
		winFindPIDsFn = origFind
		winWaitExitedFn = origWait
		winGracefulCloseFn = origGraceful
		winForceKillPIDsFn = origForce
	})

	t.Run("force_kills_surviving_language_server_after_desktop_exits", func(t *testing.T) {
		desktopAlive := true
		lsAlive := true
		var forceKilled []int

		winFindPIDsFn = func() ([]int, []int) {
			var d, a []int
			if desktopAlive {
				d = append(d, 100)
				a = append(a, 100)
			}
			if lsAlive {
				a = append(a, 200)
			}
			return d, a
		}
		winGracefulCloseFn = func([]int) {
			// Desktop exits cleanly, but background language_server_windows_x64.exe stays alive.
			desktopAlive = false
		}
		winForceKillPIDsFn = func(_ []int, all []int) {
			forceKilled = append([]int(nil), all...)
			desktopAlive = false
			lsAlive = false
		}
		winWaitExitedFn = func(time.Duration) bool {
			_, all := winFindPIDsFn()
			return len(all) == 0
		}

		if err := quitWindowsAntigravity(); err != nil {
			t.Fatalf("quitWindowsAntigravity() error = %v", err)
		}
		if !reflect.DeepEqual(forceKilled, []int{200}) {
			t.Fatalf("expected surviving language_server PID 200 to be force-killed, got %v", forceKilled)
		}
	})

	t.Run("returns_ErrAntigravityStillRunning_when_elevated_process_refuses_to_exit", func(t *testing.T) {
		winFindPIDsFn = func() ([]int, []int) { return []int{300}, []int{300, 301} }
		winGracefulCloseFn = func([]int) {}
		winForceKillPIDsFn = func([]int, []int) {}
		winWaitExitedFn = func(time.Duration) bool { return false }

		err := quitWindowsAntigravity()
		if !errors.Is(err, ErrAntigravityStillRunning) {
			t.Fatalf("expected ErrAntigravityStillRunning, got %v", err)
		}
	})
}

func TestQuitDarwinAntigravity_SkipsAppleScriptForHeadlessLSAndDetectsStuckProcess(t *testing.T) {
	origFind := darwinFindPIDsFn
	origWait := darwinWaitExitedFn
	origSig := darwinSignalPIDsFn
	origQuit := darwinQuitAppFn
	t.Cleanup(func() {
		darwinFindPIDsFn = origFind
		darwinWaitExitedFn = origWait
		darwinSignalPIDsFn = origSig
		darwinQuitAppFn = origQuit
	})

	t.Run("skips_applescript_when_only_language_server_running", func(t *testing.T) {
		lsAlive := true
		quitCalls := 0
		var sigs []syscall.Signal

		darwinFindPIDsFn = func() ([]int, []int) {
			if lsAlive {
				return nil, []int{401}
			}
			return nil, nil
		}
		darwinQuitAppFn = func(string) error {
			quitCalls++
			return nil
		}
		darwinSignalPIDsFn = func(pids []int, sig syscall.Signal) {
			sigs = append(sigs, sig)
			if len(pids) == 1 && pids[0] == 401 && sig == syscall.SIGTERM {
				lsAlive = false
			}
		}
		darwinWaitExitedFn = func(time.Duration) bool { return !lsAlive }

		if err := quitDarwinAntigravity(); err != nil {
			t.Fatalf("quitDarwinAntigravity() error = %v", err)
		}
		if quitCalls != 0 {
			t.Fatalf("expected 0 AppleScript calls when only language_server runs, got %d", quitCalls)
		}
		if !reflect.DeepEqual(sigs, []syscall.Signal{syscall.SIGTERM}) {
			t.Fatalf("expected SIGTERM, got %v", sigs)
		}
	})

	t.Run("returns_ErrAntigravityStillRunning_after_sigkill_timeout", func(t *testing.T) {
		darwinFindPIDsFn = func() ([]int, []int) { return []int{500}, []int{500, 501} }
		darwinQuitAppFn = func(string) error { return nil }
		darwinSignalPIDsFn = func([]int, syscall.Signal) {}
		darwinWaitExitedFn = func(time.Duration) bool { return false }

		err := quitDarwinAntigravity()
		if !errors.Is(err, ErrAntigravityStillRunning) {
			t.Fatalf("expected ErrAntigravityStillRunning, got %v", err)
		}
	})
}

func TestExtractDesktopExtraArgs_PrefersMainProcessAndSkipsSubprocesses(t *testing.T) {
	winJSON := `[
		{"ProcessId": 101, "Name": "Antigravity.exe", "ExecutablePath": "C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe", "CommandLine": "\"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --type=renderer --remote-debugging-port=9999"},
		{"ProcessId": 100, "Name": "Antigravity.exe", "ExecutablePath": "C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe", "CommandLine": "\"C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\Antigravity.exe\" --remote-debugging-port=9333 --remote-debugging-address=127.0.0.1 --no-sandbox"},
		{"ProcessId": 102, "Name": "language_server_windows_x64.exe", "ExecutablePath": "C:\\Users\\jostr\\AppData\\Local\\Programs\\antigravity\\resources\\bin\\language_server_windows_x64.exe", "CommandLine": "language_server_windows_x64.exe --standalone"}
	]`

	winArgs := extractWindowsDesktopExtraArgs(winJSON, 999, "")
	wantWin := []string{"--remote-debugging-port=9333", "--remote-debugging-address=127.0.0.1"}
	if !reflect.DeepEqual(winArgs, wantWin) {
		t.Fatalf("extractWindowsDesktopExtraArgs() = %v, want %v", winArgs, wantWin)
	}
	if exe := extractWindowsDesktopExePath(winJSON, 999, ""); exe != `C:\Users\jostr\AppData\Local\Programs\antigravity\Antigravity.exe` {
		t.Fatalf("extractWindowsDesktopExePath() = %q", exe)
	}

	darwinPS := strings.Join([]string{
		"  201 /Applications/Antigravity.app/Contents/Frameworks/Antigravity Helper (Renderer).app/Contents/MacOS/Antigravity Helper (Renderer) --type=renderer --remote-debugging-port=9999",
		"  200 /Applications/Antigravity.app/Contents/MacOS/Antigravity --remote-debugging-port=9222 --remote-debugging-address=127.0.0.1 --enable-logging",
	}, "\n")
	macArgs := extractDarwinDesktopExtraArgs(darwinPS, 999, "")
	wantMac := []string{"--remote-debugging-port=9222", "--remote-debugging-address=127.0.0.1"}
	if !reflect.DeepEqual(macArgs, wantMac) {
		t.Fatalf("extractDarwinDesktopExtraArgs() = %v, want %v", macArgs, wantMac)
	}
	if bundle := extractDarwinDesktopBundlePath(darwinPS, 999, ""); bundle != "/Applications/Antigravity.app" {
		t.Fatalf("extractDarwinDesktopBundlePath() = %q, want /Applications/Antigravity.app", bundle)
	}

	// Verify record/get/clear lifecycle.
	clearSwitchRelaunchAppPath()
	recordSwitchRelaunchExtraArgs([]string{"--remote-debugging-port=9333", "--remote-debugging-address=0.0.0.0"})
	if got := getSwitchRelaunchExtraArgs(); !reflect.DeepEqual(got, []string{"--remote-debugging-port=9333"}) {
		t.Fatalf("getSwitchRelaunchExtraArgs() = %v, want [--remote-debugging-port=9333]", got)
	}
	clearSwitchRelaunchAppPath()
	if got := getSwitchRelaunchExtraArgs(); len(got) != 0 {
		t.Fatalf("expected cleared extra args, got %v", got)
	}
}
