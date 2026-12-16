package cockpit

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestBuildMacKeychainSecurityWriteCommand(t *testing.T) {
	t.Run("small_secret_uses_hex_mode", func(t *testing.T) {
		cmd, mode, ok := buildMacKeychainSecurityWriteCommand("gemini", "antigravity", "go-keyring-base64:eyJ0ZXN0IjoxfQ==")
		if !ok || mode != "security-hex" {
			t.Fatalf("got (ok=%v, mode=%q), want (true, security-hex)", ok, mode)
		}
		if !strings.Contains(cmd, `add-generic-password -U -s "gemini" -a "antigravity" -X `) {
			t.Fatalf("unexpected command: %q", cmd)
		}
		if len(cmd) >= macKeychainSecurityInteractiveLimitBytes {
			t.Fatalf("expected cmd len < %d, got %d", macKeychainSecurityInteractiveLimitBytes, len(cmd))
		}
	})

	t.Run("medium_ascii_secret_uses_raw_mode_below_limit", func(t *testing.T) {
		// 2200 bytes -> hex > 4400 bytes (>= 3800), raw ~2260 bytes (< 3800)
		medium := strings.Repeat("a", 2200)
		cmd, mode, ok := buildMacKeychainSecurityWriteCommand("gemini", "antigravity", medium)
		if !ok || mode != "security-raw" {
			t.Fatalf("got (ok=%v, mode=%q), want (true, security-raw)", ok, mode)
		}
		if !strings.Contains(cmd, " -w '") {
			t.Fatalf("expected raw single-quoted -w command, got prefix %q", cmd[:60])
		}
	})

	t.Run("large_secret_exceeding_buffer_uses_jxa", func(t *testing.T) {
		large := strings.Repeat("A", 4200)
		cmd, mode, ok := buildMacKeychainSecurityWriteCommand("gemini", "antigravity", large)
		if ok || mode != "jxa" || cmd != "" {
			t.Fatalf("got (ok=%v, mode=%q, len=%d), want (false, jxa, 0)", ok, mode, len(cmd))
		}
	})

	t.Run("rejects_control_chars_in_attrs", func(t *testing.T) {
		if _, _, ok := buildMacKeychainSecurityWriteCommand("gemini\n", "antigravity", "secret"); ok {
			t.Fatal("expected control character in service to be rejected")
		}
	})
}

func TestBuildMacKeychainWriteScriptIncludesPartitionACL(t *testing.T) {
	secret := "go-keyring-base64:" + base64.StdEncoding.EncodeToString([]byte(`{"id_token_email":"u@example.com"}`))
	script := buildMacKeychainWriteScript("gemini", "antigravity", []byte(secret))
	for _, want := range []string{
		"SecItemUpdate",
		"status === -25300",
		"/usr/bin/osascript",
		"/usr/bin/security",
		"teamid:EQHXZ8M8AV",
		base64.StdEncoding.EncodeToString([]byte(secret)),
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("write script missing %q", want)
		}
	}
}

func TestWriteMacKeychainGenericPassword_ModesFallbackAndRedaction(t *testing.T) {
	origExec := macKeychainExecFn
	t.Cleanup(func() { macKeychainExecFn = origExec })

	t.Run("small_payload_uses_security_directly", func(t *testing.T) {
		var calls []string
		macKeychainExecFn = func(_ time.Duration, stdin, name string, args ...string) macKeychainCmdResult {
			calls = append(calls, name)
			if name != macKeychainSecurityBin || len(args) != 1 || args[0] != "-i" {
				t.Fatalf("unexpected call: %s %v", name, args)
			}
			if !strings.Contains(stdin, "-X ") {
				t.Fatalf("expected hex stdin cmd, got %q", stdin)
			}
			return macKeychainCmdResult{ExitCode: 0}
		}
		if err := writeMacKeychainGenericPassword("gemini", "antigravity", "secret-small"); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(calls) != 1 || calls[0] != macKeychainSecurityBin {
			t.Fatalf("calls = %v, want [%s]", calls, macKeychainSecurityBin)
		}
	})

	t.Run("large_payload_bypasses_security_and_uses_jxa", func(t *testing.T) {
		var calls []string
		large := strings.Repeat("Z", 4500)
		macKeychainExecFn = func(_ time.Duration, stdin, name string, args ...string) macKeychainCmdResult {
			calls = append(calls, name)
			if name != macKeychainOsascriptBin {
				t.Fatalf("expected osascript for large payload, got %s", name)
			}
			if !strings.Contains(stdin, "teamid:EQHXZ8M8AV") {
				t.Fatal("expected partition ACL in JXA write script")
			}
			return macKeychainCmdResult{ExitCode: 0}
		}
		if err := writeMacKeychainGenericPassword("gemini", "antigravity", large); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(calls) != 1 || calls[0] != macKeychainOsascriptBin {
			t.Fatalf("calls = %v, want [%s]", calls, macKeychainOsascriptBin)
		}
	})

	t.Run("security_failure_falls_back_to_jxa", func(t *testing.T) {
		var calls []string
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			calls = append(calls, name)
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 1, Stderr: []byte("security error"), Err: errors.New("exit 1")}
			}
			return macKeychainCmdResult{ExitCode: 0}
		}
		if err := writeMacKeychainGenericPassword("gemini", "antigravity", "secret-val"); err != nil {
			t.Fatalf("expected JXA fallback to succeed, got %v", err)
		}
		if len(calls) != 2 || calls[0] != macKeychainSecurityBin || calls[1] != macKeychainOsascriptBin {
			t.Fatalf("calls = %v, want [security, osascript]", calls)
		}
	})

	t.Run("locked_keychain_and_secret_redaction", func(t *testing.T) {
		secret := "ya29.TOP_SECRET_VALUE"
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 36, Stderr: []byte("SecKeychainItemModifyAttributesAndData: OSStatus -25308"), Err: errors.New("exit 36")}
			}
			t.Fatal("should not retry JXA when keychain is locked")
			return macKeychainCmdResult{}
		}
		if err := writeMacKeychainGenericPassword("gemini", "antigravity", secret); !errors.Is(err, errMacKeychainUnavailable) {
			t.Fatalf("err = %v, want errMacKeychainUnavailable", err)
		}

		// Both fail with secret echoed in stderr -> must redact plain, hex, and base64 forms.
		macKeychainExecFn = func(_ time.Duration, _, _ string, _ ...string) macKeychainCmdResult {
			leaked := "failed with " + secret + " " + hex.EncodeToString([]byte(secret)) + " " + base64.StdEncoding.EncodeToString([]byte(secret))
			return macKeychainCmdResult{ExitCode: 1, Stderr: []byte(leaked), Err: errors.New("exit 1")}
		}
		err := writeMacKeychainGenericPassword("gemini", "antigravity", secret)
		if err == nil {
			t.Fatal("expected error")
		}
		msg := err.Error()
		if strings.Contains(msg, secret) ||
			strings.Contains(msg, hex.EncodeToString([]byte(secret))) ||
			strings.Contains(msg, base64.StdEncoding.EncodeToString([]byte(secret))) {
			t.Fatalf("error leaked secret material: %s", msg)
		}
	})
}

func TestReadMacKeychainGenericPassword_PreferJXAAndNotFound(t *testing.T) {
	origExec := macKeychainExecFn
	t.Cleanup(func() { macKeychainExecFn = origExec })

	t.Run("prefer_jxa_reads_base64_stdout", func(t *testing.T) {
		var calls []string
		want := `go-keyring-base64:eyJ0b2tlbiI6e319`
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			calls = append(calls, name)
			return macKeychainCmdResult{
				Stdout:   []byte(base64.StdEncoding.EncodeToString([]byte(want)) + "\n"),
				ExitCode: 0,
			}
		}
		got, found, err := readMacKeychainGenericPassword("agy-powertools-account", "acct-1", true)
		if err != nil || !found || string(got) != want {
			t.Fatalf("got=(%q, %v, %v), want=(%q, true, nil)", string(got), found, err, want)
		}
		if len(calls) != 1 || calls[0] != macKeychainOsascriptBin {
			t.Fatalf("calls = %v, want [osascript]", calls)
		}
	})

	t.Run("not_found_returns_false_nil", func(t *testing.T) {
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 44, Stderr: []byte("item could not be found"), Err: errors.New("exit 44")}
			}
			return macKeychainCmdResult{ExitCode: 1, Stderr: []byte("copy-matching OSStatus -25300"), Err: errors.New("exit 1")}
		}
		got, found, err := readMacKeychainGenericPassword("gemini", "antigravity", false)
		if err != nil || found || got != nil {
			t.Fatalf("got=(%q, %v, %v), want=(nil, false, nil)", string(got), found, err)
		}
	})

	t.Run("locked_keychain_returns_unavailable", func(t *testing.T) {
		macKeychainExecFn = func(_ time.Duration, _, _ string, _ ...string) macKeychainCmdResult {
			return macKeychainCmdResult{ExitCode: 1, Stderr: []byte("copy-matching OSStatus -25308"), Err: errors.New("exit 1")}
		}
		_, found, err := readMacKeychainGenericPassword("agy-powertools-account", "acct-1", true)
		if found || !errors.Is(err, errMacKeychainUnavailable) {
			t.Fatalf("got=(%v, %v), want=(false, errMacKeychainUnavailable)", found, err)
		}
	})
}

func TestDeleteMacKeychainGenericPassword_SuccessNotFoundFallbackAndLocked(t *testing.T) {
	origExec := macKeychainExecFn
	t.Cleanup(func() { macKeychainExecFn = origExec })

	t.Run("delete_via_security_success", func(t *testing.T) {
		var calls []string
		macKeychainExecFn = func(_ time.Duration, _, name string, args ...string) macKeychainCmdResult {
			calls = append(calls, name+" "+strings.Join(args, " "))
			return macKeychainCmdResult{ExitCode: 0}
		}
		if err := deleteMacKeychainGenericPassword("gemini", "antigravity-unified"); err != nil {
			t.Fatalf("unexpected err: %v", err)
		}
		if len(calls) != 1 || calls[0] != "/usr/bin/security delete-generic-password -s gemini -a antigravity-unified" {
			t.Fatalf("unexpected calls: %v", calls)
		}
	})

	t.Run("not_found_exit_44_is_idempotent", func(t *testing.T) {
		calls := 0
		macKeychainExecFn = func(_ time.Duration, _, _ string, _ ...string) macKeychainCmdResult {
			calls++
			return macKeychainCmdResult{ExitCode: 44, Stderr: []byte("item could not be found"), Err: errors.New("exit 44")}
		}
		if err := deleteMacKeychainGenericPassword("gemini", "antigravity-unified"); err != nil {
			t.Fatalf("expected nil for missing item, got %v", err)
		}
		if calls != 1 {
			t.Fatalf("expected 1 call without JXA fallback on exit 44, got %d", calls)
		}
	})

	t.Run("security_failure_falls_back_to_jxa_delete", func(t *testing.T) {
		var calls []string
		var jxaScript string
		macKeychainExecFn = func(_ time.Duration, stdin, name string, _ ...string) macKeychainCmdResult {
			calls = append(calls, name)
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 1, Stderr: []byte("security delete err"), Err: errors.New("exit 1")}
			}
			jxaScript = stdin
			return macKeychainCmdResult{ExitCode: 0}
		}
		if err := deleteMacKeychainGenericPassword("gemini", "antigravity-unified"); err != nil {
			t.Fatalf("expected JXA fallback to succeed, got %v", err)
		}
		if len(calls) != 2 || calls[0] != macKeychainSecurityBin || calls[1] != macKeychainOsascriptBin {
			t.Fatalf("calls = %v, want [security, osascript]", calls)
		}
		for _, want := range []string{"SecItemDelete", "SecKeychainSetUserInteractionAllowed", "status !== 0 && status !== -25300", `"antigravity-unified"`} {
			if !strings.Contains(jxaScript, want) {
				t.Fatalf("JXA delete script missing %q", want)
			}
		}
	})

	t.Run("jxa_not_found_25300_is_idempotent", func(t *testing.T) {
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 1, Stderr: []byte("err"), Err: errors.New("exit 1")}
			}
			return macKeychainCmdResult{ExitCode: 1, Stdout: []byte("delete OSStatus -25300"), Err: errors.New("exit 1")}
		}
		if err := deleteMacKeychainGenericPassword("gemini", "antigravity-unified"); err != nil {
			t.Fatalf("expected nil on -25300, got %v", err)
		}
	})

	t.Run("locked_keychain_returns_unavailable", func(t *testing.T) {
		macKeychainExecFn = func(_ time.Duration, _, name string, _ ...string) macKeychainCmdResult {
			if name == macKeychainSecurityBin {
				return macKeychainCmdResult{ExitCode: 36, Stderr: []byte("OSStatus -25308"), Err: errors.New("exit 36")}
			}
			t.Fatal("should not run JXA when keychain is locked")
			return macKeychainCmdResult{}
		}
		if err := deleteMacKeychainGenericPassword("gemini", "antigravity-unified"); !errors.Is(err, errMacKeychainUnavailable) {
			t.Fatalf("err = %v, want errMacKeychainUnavailable", err)
		}
	})

	t.Run("rejects_invalid_attributes", func(t *testing.T) {
		if err := deleteMacKeychainGenericPassword("gemini\n", "antigravity-unified"); err == nil {
			t.Fatal("expected error for control char in service")
		}
	})
}
