package main

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/updater"
)

func mapGetenv(m map[string]string) func(string) string {
	return func(k string) string {
		if m == nil {
			return ""
		}
		return m[k]
	}
}

func TestMaybePrintUpdateStarHint_GatesAndCooldown(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })
	i18n.SetLang(i18n.LangEn)

	baseNow := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	upgradeRes := &updater.Result{
		CurrentVersion: "1.2.8",
		LatestVersion:  "1.2.9",
		Updated:        true,
	}

	t.Run("skips non-upgrade, same-version force, and rollback", func(t *testing.T) {
		cases := []struct {
			name string
			res  *updater.Result
		}{
			{name: "nil result", res: nil},
			{name: "not updated", res: &updater.Result{CurrentVersion: "1.2.8", LatestVersion: "1.2.9", Updated: false}},
			{name: "same version force reinstall", res: &updater.Result{CurrentVersion: "1.2.9", LatestVersion: "1.2.9", Updated: true}},
			{name: "rollback to older version", res: &updater.Result{CurrentVersion: "1.2.9", LatestVersion: "1.2.8", Updated: true}},
		}
		for _, tc := range cases {
			var buf bytes.Buffer
			statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)
			if printed := maybePrintUpdateStarHint(&buf, tc.res, updater.DefaultRepo, true, baseNow, statePath, mapGetenv(nil)); printed {
				t.Fatalf("%s: expected printed=false, got true (%q)", tc.name, buf.String())
			}
			if buf.Len() != 0 {
				t.Fatalf("%s: expected empty output, got %q", tc.name, buf.String())
			}
			if _, err := os.Stat(statePath); !os.IsNotExist(err) {
				t.Fatalf("%s: expected no state file written", tc.name)
			}
		}
	})

	t.Run("skips custom repo, non-TTY, CI, and opt-out env vars", func(t *testing.T) {
		cases := []struct {
			name  string
			repo  string
			isTTY bool
			env   map[string]string
		}{
			{name: "custom repo", repo: "someone/fork", isTTY: true},
			{name: "non-TTY stdout", repo: updater.DefaultRepo, isTTY: false},
			{name: "CI=true", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"CI": "true"}},
			{name: "CI=1", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"CI": "1"}},
			{name: "MGY_NO_TIPS=1", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"MGY_NO_TIPS": "1"}},
			{name: "MULTIGRAVITY_NO_TIPS=yes", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"MULTIGRAVITY_NO_TIPS": "yes"}},
		}
		for _, tc := range cases {
			var buf bytes.Buffer
			statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)
			if printed := maybePrintUpdateStarHint(&buf, upgradeRes, tc.repo, tc.isTTY, baseNow, statePath, mapGetenv(tc.env)); printed {
				t.Fatalf("%s: expected printed=false, got true", tc.name)
			}
			if buf.Len() != 0 {
				t.Fatalf("%s: expected empty output, got %q", tc.name, buf.String())
			}
		}
	})

	t.Run("enforces 30-day cooldown and persists state", func(t *testing.T) {
		statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)

		// First real upgrade prints and records timestamp.
		var first bytes.Buffer
		if printed := maybePrintUpdateStarHint(&first, upgradeRes, updater.DefaultRepo, true, baseNow, statePath, mapGetenv(map[string]string{"CI": "false", "MGY_NO_TIPS": "0"})); !printed {
			t.Fatalf("expected first upgrade to print star hint")
		}
		if !strings.Contains(first.String(), updateStarRepoURL) {
			t.Fatalf("expected repo URL in output, got %q", first.String())
		}

		st := loadCLIHintsState(statePath)
		if !st.UpdateStarHintAt.Equal(baseNow) {
			t.Fatalf("expected UpdateStarHintAt=%v, got %v", baseNow, st.UpdateStarHintAt)
		}
		if st.UpdateStarHintVersion != "1.2.9" {
			t.Fatalf("expected UpdateStarHintVersion=1.2.9, got %q", st.UpdateStarHintVersion)
		}

		// 29d23h59m later: still inside 30-day cooldown.
		var within bytes.Buffer
		nextRes := &updater.Result{CurrentVersion: "1.2.9", LatestVersion: "1.2.10", Updated: true}
		if printed := maybePrintUpdateStarHint(&within, nextRes, updater.DefaultRepo, true, baseNow.Add(updateStarHintCooldown-time.Minute), statePath, mapGetenv(nil)); printed {
			t.Fatalf("expected cooldown suppression before 30 days, got %q", within.String())
		}
		if within.Len() != 0 {
			t.Fatalf("expected empty output during cooldown, got %q", within.String())
		}

		// Exactly 30 days later: eligible again and updates stored version/timestamp.
		var after bytes.Buffer
		laterNow := baseNow.Add(updateStarHintCooldown)
		if printed := maybePrintUpdateStarHint(&after, nextRes, updater.DefaultRepo, true, laterNow, statePath, mapGetenv(nil)); !printed {
			t.Fatalf("expected star hint after 30-day cooldown elapsed")
		}
		st2 := loadCLIHintsState(statePath)
		if !st2.UpdateStarHintAt.Equal(laterNow) || st2.UpdateStarHintVersion != "1.2.10" {
			t.Fatalf("unexpected refreshed state: %+v", st2)
		}
	})

	t.Run("recovers gracefully from corrupt state file", func(t *testing.T) {
		statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)
		if err := os.WriteFile(statePath, []byte("{corrupt json"), 0600); err != nil {
			t.Fatalf("seed corrupt state: %v", err)
		}
		var buf bytes.Buffer
		if printed := maybePrintUpdateStarHint(&buf, upgradeRes, updater.DefaultRepo, true, baseNow, statePath, mapGetenv(nil)); !printed {
			t.Fatalf("expected corrupt state file to degrade gracefully and print")
		}
		st := loadCLIHintsState(statePath)
		if !st.UpdateStarHintAt.Equal(baseNow) {
			t.Fatalf("expected state file to be healed, got %+v", st)
		}
	})
}

func TestFormatUpdateStarHint_FourLocalesSingleCleanURL(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	cases := []struct {
		lang        string
		wantSnippet string
	}{
		{lang: i18n.LangZh, wantSnippet: "觉得 Multigravity 好用？欢迎点个 Star 支持开源与免费中继"},
		{lang: i18n.LangZhHant, wantSnippet: "覺得 Multigravity 好用？歡迎點個 Star 支持開源與免費中繼"},
		{lang: i18n.LangEn, wantSnippet: "Finding Multigravity useful? A GitHub star helps keep this MIT project & free relays going"},
		{lang: i18n.LangJa, wantSnippet: "Multigravity が役立っていますか？GitHub のスターが開発と無料リレー維持の励みになります"},
		{lang: i18n.LangTr, wantSnippet: "Multigravity işinize yarıyor mu? GitHub yıldızı bu MIT projesini ve ücretsiz Relay'leri destekler"},
		{lang: i18n.LangFr, wantSnippet: "Multigravity vous est utile ? Une étoile sur GitHub soutient ce projet MIT et les relais gratuits"},
		{lang: i18n.LangId, wantSnippet: "Merasa Multigravity bermanfaat? Bintang di GitHub membantu menjaga proyek MIT ini dan Relay gratis tetap berjalan"},
		{lang: i18n.LangTh, wantSnippet: "ชอบ Multigravity ไหม? กดดาวบน GitHub เพื่อสนับสนุนโปรเจกต์โอเพนซอร์ส MIT และ Relay ฟรี"},
		{lang: i18n.LangIt, wantSnippet: "Trovi utile Multigravity? Una stella su GitHub aiuta a sostenere questo progetto MIT e i Relay gratuiti"},
		{lang: i18n.LangPl, wantSnippet: "Multigravity jest dla Ciebie pomocne? Gwiazdka na GitHubie wspiera ten projekt MIT i darmowe serwery Relay"},
		{lang: i18n.LangAr, wantSnippet: "هل وجدت Multigravity مفيداً؟ نجمة على GitHub تساعد في استمرار هذا المشروع المفتوح وخوادم Relay المجانية"},
		{lang: i18n.LangUk, wantSnippet: "Вважаєте Multigravity корисним? Зірка на GitHub допомагає підтримувати цей MIT-проєкт і безкоштовні релеї"},
		{lang: i18n.LangHe, wantSnippet: "Multigravity שימושי עבורך? כוכב ב-GitHub עוזר לשמר את פרויקט ה-MIT הזה ואת שרתי ה-Relay החינמיים"},
		{lang: i18n.LangMs, wantSnippet: "Mendapati Multigravity berguna? Bintang di GitHub membantu mengekalkan projek MIT ini dan relay percuma terus berjalan"},
	}

	for _, tc := range cases {
		i18n.SetLang(tc.lang)
		got := formatUpdateStarHint()
		if !strings.Contains(got, tc.wantSnippet) {
			t.Fatalf("lang=%s: expected snippet %q in %q", tc.lang, tc.wantSnippet, got)
		}
		if strings.Contains(got, "t.me") {
			t.Fatalf("lang=%s: expected single GitHub link only, got %q", tc.lang, got)
		}
		if strings.Contains(got, "utm_") {
			t.Fatalf("lang=%s: expected zero UTM params, got %q", tc.lang, got)
		}
		// URL must sit cleanly on its own line with no trailing punctuation so terminals make it clickable.
		expectedURLLine := "   " + updateStarRepoURL + "\n"
		if !strings.HasSuffix(got, expectedURLLine) {
			t.Fatalf("lang=%s: expected clean clickable URL line %q, got %q", tc.lang, expectedURLLine, got)
		}
	}
}

func TestHomebrewUpdateMessages_FourLocales(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	const cellarPath = "/opt/homebrew/Cellar/mgy/1.3.0/bin/mgy"
	cases := []struct {
		lang       string
		wantNotice string
		wantBrew   string
		wantSelf   string
	}{
		{lang: i18n.LangZh, wantNotice: "由 Homebrew 管理", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangZhHant, wantNotice: "由 Homebrew 管理", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangEn, wantNotice: "Homebrew-managed", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangJa, wantNotice: "Homebrew で管理", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangTr, wantNotice: "Homebrew tarafından yönetilen", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangFr, wantNotice: "gérée par Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangId, wantNotice: "dikelola Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangTh, wantNotice: "จัดการโดย Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangIt, wantNotice: "gestita da Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangPl, wantNotice: "zarządzaną przez Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangAr, wantNotice: "عبر Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangUk, wantNotice: "під керуванням Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangHe, wantNotice: "המנוהלת דרך Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
		{lang: i18n.LangMs, wantNotice: "diuruskan oleh Homebrew", wantBrew: "brew upgrade mgy", wantSelf: "mgy update"},
	}

	for _, tc := range cases {
		i18n.SetLang(tc.lang)

		notice := formatHomebrewManagedNotice(cellarPath)
		if !strings.Contains(notice, tc.wantNotice) || !strings.Contains(notice, cellarPath) || !strings.Contains(notice, "brew upgrade mgy") || !strings.Contains(notice, "mgy update -force") {
			t.Fatalf("lang=%s: unexpected homebrew notice: %q", tc.lang, notice)
		}

		hintBrew := formatUpdateCheckUpgradeHint(true)
		if !strings.Contains(hintBrew, tc.wantBrew) {
			t.Fatalf("lang=%s: expected %q in brew check hint, got %q", tc.lang, tc.wantBrew, hintBrew)
		}

		hintSelf := formatUpdateCheckUpgradeHint(false)
		if !strings.Contains(hintSelf, tc.wantSelf) || strings.Contains(hintSelf, "brew upgrade") {
			t.Fatalf("lang=%s: unexpected non-brew check hint: %q", tc.lang, hintSelf)
		}
	}
}

func TestWinGetUpdateMessages_FourLocales(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	const wingetPath = `C:\Users\alice\AppData\Local\Microsoft\WinGet\Packages\GHSaiMo.Multigravity_Microsoft.Winget.Source_8wekyb3d8bbwe\mgy.exe`
	cases := []struct {
		lang       string
		wantNotice string
	}{
		{lang: i18n.LangZh, wantNotice: "由 WinGet 管理"},
		{lang: i18n.LangZhHant, wantNotice: "由 WinGet 管理"},
		{lang: i18n.LangEn, wantNotice: "WinGet-managed"},
		{lang: i18n.LangJa, wantNotice: "WinGet で管理"},
		{lang: i18n.LangTr, wantNotice: "WinGet tarafından yönetilen"},
		{lang: i18n.LangFr, wantNotice: "gérée par WinGet"},
		{lang: i18n.LangId, wantNotice: "dikelola WinGet"},
		{lang: i18n.LangTh, wantNotice: "จัดการโดย WinGet"},
		{lang: i18n.LangIt, wantNotice: "gestita da WinGet"},
		{lang: i18n.LangPl, wantNotice: "zarządzaną przez WinGet"},
		{lang: i18n.LangAr, wantNotice: "عبر WinGet"},
		{lang: i18n.LangUk, wantNotice: "під керуванням WinGet"},
		{lang: i18n.LangHe, wantNotice: "המנוהלת דרך WinGet"},
		{lang: i18n.LangMs, wantNotice: "diuruskan oleh WinGet"},
	}

	for _, tc := range cases {
		i18n.SetLang(tc.lang)

		notice := formatWinGetManagedNotice(wingetPath)
		if !strings.Contains(notice, tc.wantNotice) || !strings.Contains(notice, wingetPath) || !strings.Contains(notice, "winget upgrade GHSaiMo.Multigravity") || !strings.Contains(notice, "mgy update -force") {
			t.Fatalf("lang=%s: unexpected winget notice: %q", tc.lang, notice)
		}

		hintWG := formatUpdateCheckUpgradeHintForManager(false, true)
		if !strings.Contains(hintWG, "winget upgrade GHSaiMo.Multigravity") {
			t.Fatalf("lang=%s: expected winget upgrade hint, got %q", tc.lang, hintWG)
		}
	}
}

func TestMaybePrintFirstPairCommunityHint_OnceAndGates(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })
	i18n.SetLang(i18n.LangEn)

	baseNow := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("skips custom repo, non-TTY, CI, and opt-out env vars", func(t *testing.T) {
		cases := []struct {
			name  string
			repo  string
			isTTY bool
			env   map[string]string
		}{
			{name: "custom repo", repo: "someone/fork", isTTY: true},
			{name: "non-TTY stdout", repo: updater.DefaultRepo, isTTY: false},
			{name: "CI=true", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"CI": "true"}},
			{name: "MGY_NO_TIPS=1", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"MGY_NO_TIPS": "1"}},
			{name: "MULTIGRAVITY_NO_TIPS=1", repo: updater.DefaultRepo, isTTY: true, env: map[string]string{"MULTIGRAVITY_NO_TIPS": "1"}},
		}
		for _, tc := range cases {
			var buf bytes.Buffer
			statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)
			if printed := maybePrintFirstPairCommunityHint(&buf, tc.repo, tc.isTTY, baseNow, statePath, mapGetenv(tc.env)); printed {
				t.Fatalf("%s: expected printed=false, got true (%q)", tc.name, buf.String())
			}
			if buf.Len() != 0 {
				t.Fatalf("%s: expected empty output, got %q", tc.name, buf.String())
			}
		}
	})

	t.Run("prints strictly once and preserves existing update hint state", func(t *testing.T) {
		statePath := filepath.Join(t.TempDir(), cliHintsStateFilename)
		prevUpdateAt := baseNow.Add(-48 * time.Hour)
		if err := saveCLIHintsState(statePath, cliHintsState{
			UpdateStarHintAt:      prevUpdateAt,
			UpdateStarHintVersion: "1.3.0",
		}); err != nil {
			t.Fatalf("seed state: %v", err)
		}

		var first bytes.Buffer
		if printed := maybePrintFirstPairCommunityHint(&first, updater.DefaultRepo, true, baseNow, statePath, mapGetenv(nil)); !printed {
			t.Fatalf("expected first pair to print hint")
		}
		if !strings.Contains(first.String(), updateStarRepoURL) || !strings.Contains(first.String(), firstPairTelegramURL) {
			t.Fatalf("expected GitHub and Telegram URLs in output, got %q", first.String())
		}

		st := loadCLIHintsState(statePath)
		if !st.FirstPairHintAt.Equal(baseNow) {
			t.Fatalf("expected FirstPairHintAt=%v, got %v", baseNow, st.FirstPairHintAt)
		}
		if !st.UpdateStarHintAt.Equal(prevUpdateAt) || st.UpdateStarHintVersion != "1.3.0" {
			t.Fatalf("expected UpdateStarHint fields preserved, got %+v", st)
		}

		var second bytes.Buffer
		if printed := maybePrintFirstPairCommunityHint(&second, updater.DefaultRepo, true, baseNow.Add(365*24*time.Hour), statePath, mapGetenv(nil)); printed {
			t.Fatalf("expected subsequent pair hint to be suppressed forever, got %q", second.String())
		}
		if second.Len() != 0 {
			t.Fatalf("expected empty second output, got %q", second.String())
		}
	})
}

func TestFormatFirstPairCommunityHint_FourLocales(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	cases := []struct {
		lang       string
		wantText   string
		wantSecond string
	}{
		{lang: i18n.LangZh, wantText: "首次配对成功", wantSecond: firstPairWeChatURL},
		{lang: i18n.LangZhHant, wantText: "首次配對成功", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangEn, wantText: "First device paired", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangJa, wantText: "初回ペアリング完了", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangTr, wantText: "İlk cihaz eşleştirildi", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangFr, wantText: "Premier appareil appairé", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangId, wantText: "Perangkat pertama terpasang", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangTh, wantText: "จับคู่อุปกรณ์เครื่องแรกสำเร็จแล้ว", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangIt, wantText: "Primo dispositivo associato", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangPl, wantText: "Sparowano pierwsze urządzenie", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangAr, wantText: "تم إقران أول جهاز", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangUk, wantText: "Перший пристрій сполучено", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangHe, wantText: "המכשיר הראשון צומד", wantSecond: firstPairTelegramURL},
		{lang: i18n.LangMs, wantText: "Peranti pertama berjaya dipadankan", wantSecond: firstPairTelegramURL},
	}

	for _, tc := range cases {
		i18n.SetLang(tc.lang)
		got := formatFirstPairCommunityHint()
		if !strings.Contains(got, tc.wantText) || !strings.Contains(got, updateStarRepoURL) || !strings.Contains(got, tc.wantSecond) {
			t.Fatalf("lang=%s: unexpected hint %q", tc.lang, got)
		}
		if strings.Contains(got, "utm_") {
			t.Fatalf("lang=%s: unexpected UTM params in %q", tc.lang, got)
		}
	}
}

func TestFormatUpdateNetworkHint_FourLocalesAndProxyRedaction(t *testing.T) {
	origLang := i18n.GetLang()
	t.Cleanup(func() { i18n.SetLang(origLang) })

	// Non-network error must not print proxy/TUN hint.
	i18n.SetLang(i18n.LangZh)
	if got := formatUpdateNetworkHint(errors.New("local permission error"), "windows", nil); got != "" {
		t.Fatalf("expected empty hint for non-network error, got %q", got)
	}

	// Detected proxy with embedded credentials must redact user/password and mention TUN/Global mode across all 4 locales.
	proxyWithCreds, _ := url.Parse("http://alice:topsecret@127.0.0.1:7890")
	withProxyCases := []struct {
		lang       string
		wantSubstr string
	}{
		{lang: i18n.LangZh, wantSubstr: "全局模式"},
		{lang: i18n.LangZhHant, wantSubstr: "全域模式"},
		{lang: i18n.LangEn, wantSubstr: "Global mode"},
		{lang: i18n.LangJa, wantSubstr: "グローバルモード"},
		{lang: i18n.LangTr, wantSubstr: "Global modu"},
		{lang: i18n.LangFr, wantSubstr: "Global"},
		{lang: i18n.LangId, wantSubstr: "mode Global"},
		{lang: i18n.LangTh, wantSubstr: "โหมด Global"},
		{lang: i18n.LangIt, wantSubstr: "Global"},
		{lang: i18n.LangPl, wantSubstr: "Global"},
		{lang: i18n.LangAr, wantSubstr: "الوضع الشامل"},
		{lang: i18n.LangUk, wantSubstr: "глобальний режим"},
		{lang: i18n.LangHe, wantSubstr: "מצב גלובלי"},
		{lang: i18n.LangMs, wantSubstr: "mod Global"},
	}
	for _, tc := range withProxyCases {
		i18n.SetLang(tc.lang)
		got := formatUpdateNetworkHint(context.DeadlineExceeded, "windows", proxyWithCreds)
		if !strings.Contains(got, "http://127.0.0.1:7890") || !strings.Contains(got, "TUN") || !strings.Contains(got, tc.wantSubstr) {
			t.Fatalf("lang=%s: unexpected proxy hint %q", tc.lang, got)
		}
		if strings.Contains(got, "topsecret") || strings.Contains(got, "alice") {
			t.Fatalf("lang=%s: proxy credentials leaked in %q", tc.lang, got)
		}
	}

	// Without detected proxy: Windows uses PowerShell syntax; Unix uses POSIX env prefix.
	i18n.SetLang(i18n.LangZh)
	winHint := formatUpdateNetworkHint(context.DeadlineExceeded, "windows", nil)
	if !strings.Contains(winHint, `$env:HTTPS_PROXY="http://127.0.0.1:7890"`) || !strings.Contains(winHint, "TUN") {
		t.Fatalf("unexpected Windows no-proxy hint: %q", winHint)
	}
	unixHint := formatUpdateNetworkHint(context.DeadlineExceeded, "darwin", nil)
	if !strings.Contains(unixHint, `HTTPS_PROXY=http://127.0.0.1:7890 mgy update`) || !strings.Contains(unixHint, "TUN") {
		t.Fatalf("unexpected Unix no-proxy hint: %q", unixHint)
	}
}
