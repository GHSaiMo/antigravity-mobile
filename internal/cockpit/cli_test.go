package cockpit

import (
	"bytes"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func setTestLang(t *testing.T, lang string) {
	t.Helper()
	prev := i18n.GetLang()
	i18n.SetLang(lang)
	t.Cleanup(func() {
		i18n.SetLang(prev)
	})
}

func assertNoHan(t *testing.T, label, s string) {
	t.Helper()
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			t.Fatalf("%s unexpectedly contained Chinese character %q in:\n%s", label, r, s)
		}
	}
}

func unusedLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate ephemeral port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestGenerateSecureToken(t *testing.T) {
	tok1 := GenerateSecureToken()
	tok2 := GenerateSecureToken()
	if len(tok1) != 32 {
		t.Fatalf("expected token length 32, got %d", len(tok1))
	}
	if len(tok2) != 32 {
		t.Fatalf("expected token length 32, got %d", len(tok2))
	}
	if tok1 == tok2 {
		t.Fatalf("tokens should be random and distinct")
	}
}

func TestRedactTokenDisplay(t *testing.T) {
	t.Run("zh", func(t *testing.T) {
		setTestLang(t, i18n.LangZh)
		cases := []struct {
			input    string
			expected string
		}{
			{"", "(空)"},
			{"change-this-token", "change-this-token"},
			{"12345", "********"},
			{"abcdef1234567890", "abc...890"},
		}
		for _, c := range cases {
			if got := redactTokenDisplay(c.input); got != c.expected {
				t.Errorf("redactTokenDisplay(%q) = %q; want %q", c.input, got, c.expected)
			}
		}
	})

	t.Run("en", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		if got := redactTokenDisplay(""); got != "(empty)" {
			t.Errorf("redactTokenDisplay(\"\") = %q; want \"(empty)\"", got)
		}
		if got := redactTokenDisplay("abcdef1234567890"); got != "abc...890" {
			t.Errorf("redactTokenDisplay(token) = %q; want \"abc...890\"", got)
		}
	})
}

func TestSaveCockpitReportSettingsAndStatus(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)

	// Initially no config file
	status := CheckCockpitConfigStatus()
	if status.Configured {
		t.Fatalf("expected not configured when config.json is absent")
	}

	// Write empty config
	configFile := filepath.Join(tmpDir, "config.json")
	if err := os.WriteFile(configFile, []byte(`{"ws_port": 19528}`), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	// Status with report_enabled = false
	status = CheckCockpitConfigStatus()
	if status.Configured {
		t.Fatalf("expected not configured when report_enabled is false")
	}

	// Save settings with custom token
	token := "my-secret-test-token-1234"
	if err := SaveCockpitReportSettings(true, 18081, token); err != nil {
		t.Fatalf("SaveCockpitReportSettings failed: %v", err)
	}

	cfg, err := getCockpitConfig()
	if err != nil {
		t.Fatalf("getCockpitConfig failed: %v", err)
	}
	if !cfg.ReportEnabled {
		t.Fatalf("expected ReportEnabled to be true")
	}
	if cfg.ReportPort != 18081 {
		t.Fatalf("expected ReportPort 18081, got %d", cfg.ReportPort)
	}
	if cfg.ReportToken != token {
		t.Fatalf("expected ReportToken %q, got %q", token, cfg.ReportToken)
	}

	// Status should now be configured
	status = CheckCockpitConfigStatus()
	if !status.Configured {
		t.Fatalf("expected configured to be true, got reason: %s", status.Reason)
	}
	if status.IsDefault {
		t.Fatalf("token should not be default")
	}

	// If token is change-this-token
	if err := SaveCockpitReportSettings(true, 18081, "change-this-token"); err != nil {
		t.Fatalf("save default token: %v", err)
	}
	status = CheckCockpitConfigStatus()
	if status.Configured {
		t.Fatalf("expected not configured when token is change-this-token")
	}
	if !status.IsDefault {
		t.Fatalf("expected IsDefault to be true")
	}
}

func TestCockpitCLIHelpLocalization(t *testing.T) {
	t.Run("en", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		var buf bytes.Buffer
		writeCockpitHelp(&buf)
		out := buf.String()
		assertNoHan(t, "writeCockpitHelp(en)", out)
		for _, want := range []string{
			"Cockpit Tools Integration CLI",
			"Usage:",
			"mgy cockpit status",
			"--lang <zh|zh-Hant|en|",
			"MGY_LANG=en",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("help(en) missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("de_native", func(t *testing.T) {
		setTestLang(t, i18n.LangDe)
		var deBuf, enBuf bytes.Buffer
		writeCockpitHelp(&deBuf)
		setTestLang(t, i18n.LangEn)
		writeCockpitHelp(&enBuf)
		out := deBuf.String()
		assertNoHan(t, "writeCockpitHelp(de)", out)
		for _, want := range []string{
			"mgy cockpit status",
			"--lang <zh|zh-Hant|en|",
			"MGY_LANG=en",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("help(de) missing %q in:\n%s", want, out)
			}
		}
		if out == enBuf.String() {
			t.Errorf("help(de) unexpectedly fell back to English")
		}
	})

	t.Run("zh", func(t *testing.T) {
		setTestLang(t, i18n.LangZh)
		var buf bytes.Buffer
		writeCockpitHelp(&buf)
		out := buf.String()
		for _, want := range []string{"联动配置工具", "用法:", "进入交互式向导"} {
			if !strings.Contains(out, want) {
				t.Errorf("help(zh) missing %q in:\n%s", want, out)
			}
		}
	})
}

func TestCockpitCLIStatusLocalization(t *testing.T) {
	tmpHome := t.TempDir()
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("COCKPIT_DATA_DIR", tmpDir)
	t.Setenv("MGY_ACCOUNT_BACKEND", "cockpit")

	closedWS := unusedLoopbackPort(t)
	closedReport := unusedLoopbackPort(t)

	if err := os.WriteFile(
		filepath.Join(tmpDir, "config.json"),
		[]byte(fmt.Sprintf(`{"report_enabled":false,"report_port":%d,"report_token":"change-this-token","auto_refresh_minutes":10}`, closedReport)),
		0644,
	); err != nil {
		t.Fatalf("write config.json: %v", err)
	}
	if err := os.WriteFile(
		filepath.Join(tmpDir, "server.json"),
		[]byte(fmt.Sprintf(`{"ws_port":%d,"pid":0}`, closedWS)),
		0644,
	); err != nil {
		t.Fatalf("write server.json: %v", err)
	}

	origChecker := cockpitProcessChecker
	cockpitProcessChecker = func() bool { return false }
	t.Cleanup(func() { cockpitProcessChecker = origChecker })

	t.Run("en", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		var out, errOut bytes.Buffer
		runCockpitStatusIO(&out, &errOut)
		if errOut.Len() != 0 {
			t.Fatalf("unexpected stderr: %s", errOut.String())
		}
		got := out.String()
		assertNoHan(t, "status(en)", got)
		for _, want := range []string{
			"Multi-Account Backend & Cockpit Tools Status",
			"Account switching backend:",
			"Component",
			"Cockpit Process",
			"WebSocket Service",
			"Antigravity Auto-Refresh",
			"HTTP Report Service",
			"Access Token",
			"Diagnostics & Next Steps:",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("status(en) missing %q in:\n%s", want, got)
			}
		}
	})

	t.Run("zh", func(t *testing.T) {
		setTestLang(t, i18n.LangZh)
		var out, errOut bytes.Buffer
		runCockpitStatusIO(&out, &errOut)
		if errOut.Len() != 0 {
			t.Fatalf("unexpected stderr: %s", errOut.String())
		}
		got := out.String()
		for _, want := range []string{
			"多账号切号后端与 Cockpit Tools 状态检查",
			"服务组件",
			"诊断建议:",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("status(zh) missing %q in:\n%s", want, got)
			}
		}
	})
}

func TestCockpitCLIWizardLocalization(t *testing.T) {
	runWizard := func(t *testing.T, lang string) (string, string, string) {
		t.Helper()
		setTestLang(t, lang)
		tmpHome := t.TempDir()
		tmpDir := t.TempDir()
		t.Setenv("HOME", tmpHome)
		t.Setenv("USERPROFILE", tmpHome)
		t.Setenv("COCKPIT_DATA_DIR", tmpDir)

		closedWS := unusedLoopbackPort(t)
		closedReport := unusedLoopbackPort(t)
		if err := os.WriteFile(
			filepath.Join(tmpDir, "config.json"),
			[]byte(fmt.Sprintf(`{"report_enabled":false,"report_port":%d,"report_token":"change-this-token","auto_refresh_minutes":15}`, closedReport)),
			0644,
		); err != nil {
			t.Fatalf("write config.json: %v", err)
		}
		if err := os.WriteFile(
			filepath.Join(tmpDir, "server.json"),
			[]byte(fmt.Sprintf(`{"ws_port":%d,"pid":0}`, closedWS)),
			0644,
		); err != nil {
			t.Fatalf("write server.json: %v", err)
		}

		origChecker := cockpitProcessChecker
		cockpitProcessChecker = func() bool { return false }
		t.Cleanup(func() { cockpitProcessChecker = origChecker })

		// Step 1: Enter (disable auto-refresh = -1)
		// Step 2: Enter (enable report service = true)
		// Step 3: Enter (keep port)
		// Step 4: custom token
		// Restart: n (skip restart)
		input := strings.NewReader("\n\n\ncustom-wizard-token-98765\nn\n")
		var out, errOut bytes.Buffer
		runCockpitInteractiveWizardIO(input, &out, &errOut)

		cfg, err := getCockpitConfig()
		if err != nil {
			t.Fatalf("getCockpitConfig after wizard(%s): %v", lang, err)
		}
		if !cfg.ReportEnabled || cfg.ReportPort != closedReport || cfg.ReportToken != "custom-wizard-token-98765" {
			t.Fatalf("unexpected saved config after wizard(%s): %+v", lang, cfg)
		}
		ar, hasAR := GetCockpitAutoRefreshMinutes()
		if !hasAR || ar != -1 {
			t.Fatalf("expected auto_refresh_minutes=-1 after wizard(%s), got (%d, %v)", lang, ar, hasAR)
		}
		return out.String(), errOut.String(), tmpDir
	}

	t.Run("en", func(t *testing.T) {
		out, errOut, _ := runWizard(t, i18n.LangEn)
		if errOut != "" {
			t.Fatalf("unexpected stderr: %s", errOut)
		}
		assertNoHan(t, "wizard(en)", out)
		for _, want := range []string{
			"Cockpit Tools Interactive Setup Wizard",
			"Current Detected Status:",
			"[1/4] Configure Cockpit Tools background auto-refresh",
			"[2/4] Enable HTTP report service",
			"[3/4] Confirm HTTP report port",
			"[4/4] Configure access token:",
			"Choose or enter [Y]:",
			"Setup complete! Next steps:",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("wizard(en) missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("zh", func(t *testing.T) {
		out, errOut, _ := runWizard(t, i18n.LangZh)
		if errOut != "" {
			t.Fatalf("unexpected stderr: %s", errOut)
		}
		for _, want := range []string{
			"Cockpit Tools 交互式配置向导",
			"当前检测状态:",
			"[1/4] 配置 Cockpit Tools",
			"[4/4] 配置访问 Token:",
			"配置完成！后续使用建议:",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("wizard(zh) missing %q in:\n%s", want, out)
			}
		}
	})
}

func TestCockpitErrorsAndStatusReasonLocalization(t *testing.T) {
	t.Run("parseAutoRefreshWizardInput", func(t *testing.T) {
		setTestLang(t, i18n.LangEn)
		_, _, err := parseAutoRefreshWizardInput("invalid", 10, true)
		if err == nil {
			t.Fatal("expected error for invalid input")
		}
		assertNoHan(t, "parseAutoRefreshWizardInput(en)", err.Error())
		if !strings.Contains(err.Error(), "invalid input") {
			t.Errorf("expected English error, got %q", err.Error())
		}

		setTestLang(t, i18n.LangZh)
		_, _, err = parseAutoRefreshWizardInput("invalid", 10, true)
		if err == nil || !strings.Contains(err.Error(), "无效输入") {
			t.Errorf("expected Chinese error, got %v", err)
		}
	})

	t.Run("QueryReport_401", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusUnauthorized)
		}))
		defer srv.Close()
		port := srv.Listener.Addr().(*net.TCPAddr).Port

		setTestLang(t, i18n.LangEn)
		err := QueryReport(port, "bad-token")
		if err == nil {
			t.Fatal("expected 401 error")
		}
		assertNoHan(t, "QueryReport_401(en)", err.Error())
		if !strings.Contains(err.Error(), "401") {
			t.Errorf("expected 401 in error, got %q", err.Error())
		}

		setTestLang(t, i18n.LangZh)
		err = QueryReport(port, "bad-token")
		if err == nil || !strings.Contains(err.Error(), "token 错误或无效") {
			t.Errorf("expected Chinese 401 error, got %v", err)
		}
	})

	t.Run("CheckCockpitConfigStatus_Reason", func(t *testing.T) {
		tmpDir := t.TempDir()
		t.Setenv("COCKPIT_DATA_DIR", tmpDir)

		setTestLang(t, i18n.LangEn)
		st := CheckCockpitConfigStatus()
		if st.Configured {
			t.Fatal("expected unconfigured")
		}
		assertNoHan(t, "CheckCockpitConfigStatus(en)", st.Reason)
		if !strings.Contains(st.Reason, "not found") {
			t.Errorf("expected English reason, got %q", st.Reason)
		}

		setTestLang(t, i18n.LangZh)
		st = CheckCockpitConfigStatus()
		if !strings.Contains(st.Reason, "未找到 Cockpit 配置文件") {
			t.Errorf("expected Chinese reason, got %q", st.Reason)
		}
	})
}
