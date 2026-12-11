package cockpit

import (
	"strings"
	"testing"
	"unicode"

	"antigravity-mobile/internal/i18n"
)

func containsHanRunes(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

func TestBuildAutoSwitchAlert_FourLocales(t *testing.T) {
	prev := i18n.GetNativeLocale()
	t.Cleanup(func() { i18n.SetNativeLocale(prev) })
	i18n.SetNativeLocale("zh-CN")

	alert := buildAutoSwitchAlert("nl-NL", AutoSwitchBucketGemini5h, "a@example.com", "b@example.com", 85, "n1")
	if containsHanRunes(alert.Title) || containsHanRunes(alert.Body) {
		t.Fatalf("nl-NL auto-switch alert leaked Chinese: title=%q body=%q", alert.Title, alert.Body)
	}
	if !strings.Contains(alert.Title, "Switched Account") {
		t.Fatalf("expected English fallback title for nl-NL, got %q", alert.Title)
	}

	zhTitle, zhBody := alert.Localize("zh-CN")
	if !strings.Contains(zhTitle, "已自动切换账号") || !strings.Contains(zhBody, "b@example.com") {
		t.Fatalf("unexpected zh localize: %q / %q", zhTitle, zhBody)
	}
	zhHantTitle, zhHantBody := alert.Localize("zh-TW")
	if !strings.Contains(zhHantTitle, "已自動切換帳號") || !strings.Contains(zhHantBody, "額度低於閾值") || !strings.Contains(zhHantBody, "b@example.com") {
		t.Fatalf("unexpected zh-Hant localize: %q / %q", zhHantTitle, zhHantBody)
	}
	jaTitle, jaBody := alert.Localize("ja-JP")
	if !strings.Contains(jaTitle, "アカウント自動切替") || !strings.Contains(jaBody, "自動切替") {
		t.Fatalf("unexpected ja localize: %q / %q", jaTitle, jaBody)
	}
	trTitle, trBody := alert.Localize("tr-TR")
	if containsHanRunes(trTitle) || containsHanRunes(trBody) || !strings.Contains(trTitle, "Hesap Otomatik Değiştirildi") || !strings.Contains(trBody, "b@example.com") {
		t.Fatalf("unexpected tr localize: %q / %q", trTitle, trBody)
	}
	viTitle, viBody := alert.Localize("vi-VN")
	if containsHanRunes(viTitle) || containsHanRunes(viBody) || !strings.Contains(viTitle, "tự động chuyển tài khoản") || !strings.Contains(viBody, "b@example.com") {
		t.Fatalf("unexpected vi localize: %q / %q", viTitle, viBody)
	}
	koTitle, koBody := alert.Localize("ko-KR")
	if containsHanRunes(koTitle) || containsHanRunes(koBody) || !strings.Contains(koTitle, "계정 자동 전환") || !strings.Contains(koBody, "b@example.com") {
		t.Fatalf("unexpected ko localize: %q / %q", koTitle, koBody)
	}
	ptTitle, ptBody := alert.Localize("pt-BR")
	if containsHanRunes(ptTitle) || containsHanRunes(ptBody) || !strings.Contains(ptTitle, "Conta alternada automaticamente") || !strings.Contains(ptBody, "b@example.com") {
		t.Fatalf("unexpected pt-BR localize: %q / %q", ptTitle, ptBody)
	}
	ruTitle, ruBody := alert.Localize("ru-RU")
	if containsHanRunes(ruTitle) || containsHanRunes(ruBody) || !strings.Contains(ruTitle, "Аккаунт переключён автоматически") || !strings.Contains(ruBody, "b@example.com") {
		t.Fatalf("unexpected ru localize: %q / %q", ruTitle, ruBody)
	}
	esTitle, esBody := alert.Localize("es-MX")
	if containsHanRunes(esTitle) || containsHanRunes(esBody) || !strings.Contains(esTitle, "Cuenta cambiada automáticamente") || !strings.Contains(esBody, "b@example.com") {
		t.Fatalf("unexpected es localize: %q / %q", esTitle, esBody)
	}
	deTitle, deBody := alert.Localize("de-DE")
	if containsHanRunes(deTitle) || containsHanRunes(deBody) || !strings.Contains(deTitle, "Konto automatisch gewechselt") || !strings.Contains(deBody, "b@example.com") {
		t.Fatalf("unexpected de localize: %q / %q", deTitle, deBody)
	}
	frTitle, frBody := alert.Localize("fr-FR")
	if containsHanRunes(frTitle) || containsHanRunes(frBody) || !strings.Contains(frTitle, "Compte basculé automatiquement") || !strings.Contains(frBody, "b@example.com") {
		t.Fatalf("unexpected fr localize: %q / %q", frTitle, frBody)
	}
	idTitle, idBody := alert.Localize("in-ID")
	if containsHanRunes(idTitle) || containsHanRunes(idBody) || !strings.Contains(idTitle, "Akun dialihkan otomatis") || !strings.Contains(idBody, "b@example.com") {
		t.Fatalf("unexpected id localize: %q / %q", idTitle, idBody)
	}
	thTitle, thBody := alert.Localize("th-TH")
	if containsHanRunes(thTitle) || containsHanRunes(thBody) || !strings.Contains(thTitle, "สลับบัญชีอัตโนมัติ") || !strings.Contains(thBody, "b@example.com") {
		t.Fatalf("unexpected th localize: %q / %q", thTitle, thBody)
	}
	itTitle, itBody := alert.Localize("it-IT")
	if containsHanRunes(itTitle) || containsHanRunes(itBody) || !strings.Contains(itTitle, "Account cambiato automaticamente") || !strings.Contains(itBody, "b@example.com") {
		t.Fatalf("unexpected it localize: %q / %q", itTitle, itBody)
	}
	plTitle, plBody := alert.Localize("pl-PL")
	if containsHanRunes(plTitle) || containsHanRunes(plBody) || !strings.Contains(plTitle, "Automatycznie przełączono konto") || !strings.Contains(plBody, "b@example.com") {
		t.Fatalf("unexpected pl localize: %q / %q", plTitle, plBody)
	}
	arTitle, arBody := alert.Localize("ar-SA")
	if containsHanRunes(arTitle) || containsHanRunes(arBody) || !strings.Contains(arTitle, "تم تبديل الحساب تلقائياً") || !strings.Contains(arBody, "b@example.com") {
		t.Fatalf("unexpected ar localize: %q / %q", arTitle, arBody)
	}
	ukTitle, ukBody := alert.Localize("uk-UA")
	if containsHanRunes(ukTitle) || containsHanRunes(ukBody) || !strings.Contains(ukTitle, "Обліковий запис автоматично перемкнено") || !strings.Contains(ukBody, "b@example.com") {
		t.Fatalf("unexpected uk localize: %q / %q", ukTitle, ukBody)
	}
	heTitle, heBody := alert.Localize("he-IL")
	if containsHanRunes(heTitle) || containsHanRunes(heBody) || !strings.Contains(heTitle, "החשבון הוחלף אוטומטית") || !strings.Contains(heBody, "b@example.com") {
		t.Fatalf("unexpected he localize: %q / %q", heTitle, heBody)
	}
	iwTitle, iwBody := alert.Localize("iw-IL")
	if iwTitle != heTitle || iwBody != heBody {
		t.Fatalf("expected iw-IL to match he-IL: got %q/%q vs %q/%q", iwTitle, iwBody, heTitle, heBody)
	}
	msTitle, msBody := alert.Localize("ms-MY")
	if containsHanRunes(msTitle) || containsHanRunes(msBody) || !strings.Contains(msTitle, "Akaun ditukar secara automatik") || !strings.Contains(msBody, "b@example.com") {
		t.Fatalf("unexpected ms localize: %q / %q", msTitle, msBody)
	}
	for _, other := range []string{"en", "en-US", "nl-NL", "sv-SE"} {
		t2, b2 := alert.Localize(other)
		if containsHanRunes(t2) || containsHanRunes(b2) || !strings.Contains(t2, "Switched Account") {
			t.Errorf("Localize(%q) leaked non-English: %q / %q", other, t2, b2)
		}
	}
}
