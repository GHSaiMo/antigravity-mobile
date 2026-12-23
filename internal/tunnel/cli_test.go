package tunnel

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

func setTunnelTestLang(t *testing.T, lang string) {
	t.Helper()
	prev := i18n.GetLang()
	i18n.SetLang(lang)
	t.Cleanup(func() {
		i18n.SetLang(prev)
	})
}

func assertTunnelNoHan(t *testing.T, label, s string) {
	t.Helper()
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			t.Fatalf("%s unexpectedly contained Chinese character %q in:\n%s", label, r, s)
		}
	}
}

func TestCloudflareCLIStatusAndReset(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)

	// Test runCloudflareStatusCmd without crash
	runCloudflareStatusCmd()

	// Write mock tunnel cache
	cachePath := filepath.Join(tmpDir, "cf_tunnel.json")
	if err := os.WriteFile(cachePath, []byte(`{"url":"https://test.mgy","token":"mock"}`), 0600); err != nil {
		t.Fatalf("failed to write mock cache: %v", err)
	}

	// Status should show cache
	runCloudflareStatusCmd()

	// Reset cache
	runCloudflareResetCmd()

	if _, err := os.Stat(cachePath); !os.IsNotExist(err) {
		t.Fatalf("expected cache file to be removed after reset")
	}

	// Test enable/disable
	runCloudflareDisableCmd()
	cfg := config.GetCloudflareConfig()
	if cfg.Enabled {
		t.Fatalf("expected cloudflare tunnel to be disabled")
	}

	runCloudflareEnableCmd()
	cfg = config.GetCloudflareConfig()
	if !cfg.Enabled {
		t.Fatalf("expected cloudflare tunnel to be enabled")
	}
}

func TestCloudflareCLIHelpLocalization(t *testing.T) {
	t.Run("en", func(t *testing.T) {
		setTunnelTestLang(t, i18n.LangEn)
		var buf bytes.Buffer
		writeCloudflareHelp(&buf)
		out := buf.String()
		assertTunnelNoHan(t, "writeCloudflareHelp(en)", out)
		for _, want := range []string{
			"Cloudflare Dedicated Public Tunnel CLI",
			"Usage:",
			"mgy cloudflare status",
			"--lang <zh|zh-Hant|en|",
			"MGY_LANG=en",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("help(en) missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("fr_native", func(t *testing.T) {
		setTunnelTestLang(t, i18n.LangFr)
		var frBuf, enBuf bytes.Buffer
		writeCloudflareHelp(&frBuf)
		setTunnelTestLang(t, i18n.LangEn)
		writeCloudflareHelp(&enBuf)
		out := frBuf.String()
		assertTunnelNoHan(t, "writeCloudflareHelp(fr)", out)
		for _, want := range []string{
			"mgy cloudflare status",
			"--lang <zh|zh-Hant|en|",
			"MGY_LANG=en",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("help(fr) missing %q in:\n%s", want, out)
			}
		}
		if out == enBuf.String() {
			t.Errorf("help(fr) unexpectedly fell back to English")
		}
	})

	t.Run("zh", func(t *testing.T) {
		setTunnelTestLang(t, i18n.LangZh)
		var buf bytes.Buffer
		writeCloudflareHelp(&buf)
		out := buf.String()
		for _, want := range []string{"专属公网穿透配置工具", "用法:", "进入交互式向导"} {
			if !strings.Contains(out, want) {
				t.Errorf("help(zh) missing %q in:\n%s", want, out)
			}
		}
	})
}

func TestCloudflareCLIStatusAndToggleLocalization(t *testing.T) {
	tmpHome := t.TempDir()
	tmpDir := t.TempDir()
	t.Setenv("HOME", tmpHome)
	t.Setenv("USERPROFILE", tmpHome)
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
	t.Setenv("CF_TUNNEL_ENABLED", "1")
	t.Setenv("CF_WORKER_URL", config.DefaultCloudflareWorkerURL)
	t.Setenv("CF_INVITE_CODE", "")
	t.Setenv("CF_TUNNEL_TOKEN", "")

	cachePath := filepath.Join(tmpDir, "cf_tunnel.json")
	if err := os.WriteFile(
		cachePath,
		[]byte(`{"mode":"relay_v1","url":"https://abc.relay.multigravity.app","subdomain":"abc","tunnel_name":"mgy-abc"}`),
		0600,
	); err != nil {
		t.Fatalf("write cf_tunnel.json: %v", err)
	}

	t.Run("en", func(t *testing.T) {
		setTunnelTestLang(t, i18n.LangEn)
		var statusBuf bytes.Buffer
		runCloudflareStatusIO(&statusBuf)
		out := statusBuf.String()
		assertTunnelNoHan(t, "cf status(en)", out)
		for _, want := range []string{
			"Cloudflare Dedicated Public Tunnel Status",
			"Component",
			"Tunnel Toggle",
			"Dedicated HTTPS Domain",
			"Transport Mode",
			"E2EE Relay Pool (relay_v1)",
			"Built-in E2EE Relay Engine",
			"Dedicated domain is ready!",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("cf status(en) missing %q in:\n%s", want, out)
			}
		}

		var disOut, disErr bytes.Buffer
		runCloudflareDisableIO(&disOut, &disErr)
		assertTunnelNoHan(t, "cf disable(en)", disOut.String()+disErr.String())
		if !strings.Contains(disOut.String(), "Disabled Cloudflare public tunnel") {
			t.Errorf("unexpected disable output: %s", disOut.String())
		}

		var enOut, enErr bytes.Buffer
		runCloudflareEnableIO(&enOut, &enErr)
		assertTunnelNoHan(t, "cf enable(en)", enOut.String()+enErr.String())
		if !strings.Contains(enOut.String(), "Enabled Cloudflare dedicated public tunnel") {
			t.Errorf("unexpected enable output: %s", enOut.String())
		}

		var resetOut bytes.Buffer
		runCloudflareResetIO(&resetOut)
		assertTunnelNoHan(t, "cf reset(en)", resetOut.String())
		if !strings.Contains(resetOut.String(), "Cleared local tunnel credential cache") {
			t.Errorf("unexpected reset output: %s", resetOut.String())
		}

		var resetEmpty bytes.Buffer
		runCloudflareResetIO(&resetEmpty)
		assertTunnelNoHan(t, "cf reset empty(en)", resetEmpty.String())
		if !strings.Contains(resetEmpty.String(), "No local tunnel credential cache found") {
			t.Errorf("unexpected second reset output: %s", resetEmpty.String())
		}
	})

	t.Run("zh", func(t *testing.T) {
		setTunnelTestLang(t, i18n.LangZh)
		var statusBuf bytes.Buffer
		runCloudflareStatusIO(&statusBuf)
		out := statusBuf.String()
		for _, want := range []string{"专属公网穿透配置与状态检查", "配置组件", "穿透开关"} {
			if !strings.Contains(out, want) {
				t.Errorf("cf status(zh) missing %q in:\n%s", want, out)
			}
		}
	})
}

func TestCloudflareCLIWizardLocalization(t *testing.T) {
	runWizard := func(t *testing.T, lang string) string {
		t.Helper()
		setTunnelTestLang(t, lang)
		tmpHome := t.TempDir()
		tmpDir := t.TempDir()
		t.Setenv("HOME", tmpHome)
		t.Setenv("USERPROFILE", tmpHome)
		t.Setenv("MULTIGRAVITY_DATA_DIR", tmpDir)
		t.Setenv("CF_TUNNEL_ENABLED", "0")
		t.Setenv("CF_WORKER_URL", config.DefaultCloudflareWorkerURL)
		t.Setenv("CF_INVITE_CODE", "")

		// Step 1: Y (enable)
		// Step 2: Enter (keep default worker)
		// Step 3: Enter (leave invite code empty)
		input := strings.NewReader("y\n\n\n")
		var out, errOut bytes.Buffer
		runCloudflareInteractiveWizardIO(input, &out, &errOut)
		if errOut.Len() != 0 {
			t.Fatalf("unexpected stderr(%s): %s", lang, errOut.String())
		}
		if !config.GetCloudflareConfig().Enabled {
			t.Fatalf("expected CF_TUNNEL_ENABLED=1 after wizard(%s)", lang)
		}
		return out.String()
	}

	t.Run("en", func(t *testing.T) {
		out := runWizard(t, i18n.LangEn)
		assertTunnelNoHan(t, "cf wizard(en)", out)
		for _, want := range []string{
			"Cloudflare Public Tunnel Setup Wizard",
			"Current Detected Status:",
			"[1/3] Enable Cloudflare dedicated public tunnel?",
			"[2/3] Cloudflare Worker dispatcher URL",
			"[3/3] Worker dispatcher invite code",
			"Setup complete! Next steps:",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("cf wizard(en) missing %q in:\n%s", want, out)
			}
		}
	})

	t.Run("zh", func(t *testing.T) {
		out := runWizard(t, i18n.LangZh)
		for _, want := range []string{
			"Cloudflare 专属公网穿透配置向导",
			"当前检测状态:",
			"[1/3] 是否启用 Cloudflare",
			"配置完成！后续使用建议:",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("cf wizard(zh) missing %q in:\n%s", want, out)
			}
		}
	})
}
