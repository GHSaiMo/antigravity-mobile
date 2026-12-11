package auth

import (
	"bytes"
	"image/color"
	"image/png"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/i18n"

	"github.com/skip2/go-qrcode"
)

func TestEncodePairingQRCodePNG(t *testing.T) {
	const sampleURI = "agy://pair?code=deadbeef1234&host=r-e97c2daa.la1.jiuge.space&lan=192.168.50.9&platform=darwin&pk=abc123"

	if _, err := EncodePairingQRCodePNG("   ", 0); err == nil {
		t.Fatalf("expected error for empty URI")
	}

	raw, err := EncodePairingQRCodePNG(sampleURI, 0)
	if err != nil {
		t.Fatalf("EncodePairingQRCodePNG failed: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	bounds := img.Bounds()
	if bounds.Dx() != DefaultPairingQRPNGSize || bounds.Dy() != DefaultPairingQRPNGSize {
		t.Fatalf("PNG dimensions = %dx%d, want %dx%d", bounds.Dx(), bounds.Dy(), DefaultPairingQRPNGSize, DefaultPairingQRPNGSize)
	}

	// Top-left corner must be pure white (4-module quiet zone preserved).
	r, g, b, a := img.At(bounds.Min.X, bounds.Min.Y).RGBA()
	if r != 0xffff || g != 0xffff || b != 0xffff || a != 0xffff {
		t.Fatalf("top-left quiet zone pixel = (%x,%x,%x,%x), want pure opaque white", r, g, b, a)
	}

	// Ensure QR actually contains black modules as well as white quiet zone.
	hasBlack := false
	for y := bounds.Min.Y; y < bounds.Max.Y && !hasBlack; y += 4 {
		for x := bounds.Min.X; x < bounds.Max.X; x += 4 {
			c := color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
			if c.R == 0 && c.G == 0 && c.B == 0 {
				hasBlack = true
				break
			}
		}
	}
	if !hasBlack {
		t.Fatalf("expected black QR modules inside generated PNG")
	}
}

func TestRenderPairingQRCodeSVG_ExactBitmapMatch(t *testing.T) {
	const sampleURI = "agy://pair?code=3a3949e219588f0c64650cfd1e20ae31&host=r-e97c2daa.la1.jiuge.space&lan=192.168.50.9&platform=darwin"

	if _, err := RenderPairingQRCodeSVG(""); err == nil {
		t.Fatalf("expected error for empty URI")
	}

	svg, err := RenderPairingQRCodeSVG(sampleURI)
	if err != nil {
		t.Fatalf("RenderPairingQRCodeSVG failed: %v", err)
	}
	if !strings.Contains(svg, `shape-rendering="crispEdges"`) {
		t.Fatalf("expected crispEdges attribute in SVG")
	}
	if !strings.Contains(svg, `fill="#ffffff"`) || !strings.Contains(svg, `fill="#000000"`) {
		t.Fatalf("expected pure white background and black foreground in SVG")
	}

	qr, err := qrcode.New(sampleURI, qrcode.Medium)
	if err != nil {
		t.Fatalf("qrcode.New: %v", err)
	}
	qr.DisableBorder = false
	want := qr.Bitmap()
	n := len(want)

	got := make([][]bool, n)
	for y := range got {
		got[y] = make([]bool, n)
	}
	reRun := regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-\d+z`)
	matches := reRun.FindAllStringSubmatch(svg, -1)
	if len(matches) == 0 {
		t.Fatalf("expected path runs in SVG, got %q", svg)
	}
	for _, m := range matches {
		x, _ := strconv.Atoi(m[1])
		y, _ := strconv.Atoi(m[2])
		w, _ := strconv.Atoi(m[3])
		for dx := 0; dx < w; dx++ {
			got[y][x+dx] = true
		}
	}

	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			if got[y][x] != want[y][x] {
				t.Fatalf("SVG pixel mismatch at (%d,%d): got %v want %v", x, y, got[y][x], want[y][x])
			}
		}
	}
}

func TestRenderPairingCardHTML(t *testing.T) {
	prevLang := i18n.GetLang()
	defer i18n.SetLang(prevLang)

	expiresAt := time.Date(2026, 12, 2, 17, 0, 0, 0, time.UTC)
	const sampleURI = "agy://pair?code=deadbeef1234&host=r-e97c2daa.la1.jiuge.space&lan=192.168.50.9&platform=darwin&pk=abc123"

	langs := []struct {
		lang        string
		wantHTML    string
		wantHeading string
	}{
		{i18n.LangZh, `lang="zh-CN"`, "扫码连接 Multigravity"},
		{i18n.LangZhHant, `lang="zh-Hant"`, "掃碼連線 Multigravity"},
		{i18n.LangJa, `lang="ja"`, "Multigravity とペアリング"},
		{i18n.LangTr, `lang="tr"`, "Multigravity ile Eşleştir"},
		{i18n.LangVi, `lang="vi"`, "Quét để ghép nối Multigravity"},
		{i18n.LangKo, `lang="ko"`, "스캔하여 Multigravity 페어링"},
		{i18n.LangPtBR, `lang="pt-BR"`, "Escaneie para parear o Multigravity"},
		{i18n.LangRu, `lang="ru"`, "Сканируйте для сопряжения с Multigravity"},
		{i18n.LangEs, `lang="es"`, "Escanea para vincular Multigravity"},
		{i18n.LangDe, `lang="de"`, "Zum Koppeln mit Multigravity scannen"},
		{i18n.LangFr, `lang="fr"`, "Scanner pour appairer Multigravity"},
		{i18n.LangId, `lang="id"`, "Pindai untuk Memasang Multigravity"},
		{i18n.LangTh, `lang="th"`, "สแกนเพื่อจับคู่ Multigravity"},
		{i18n.LangIt, `lang="it"`, "Scansiona per associare Multigravity"},
		{i18n.LangPl, `lang="pl"`, "Zeskanuj, aby sparować Multigravity"},
		{i18n.LangAr, `lang="ar" dir="rtl"`, "امسح لإقران Multigravity"},
		{i18n.LangUk, `lang="uk"`, "Відскануйте для сполучення з Multigravity"},
		{i18n.LangHe, `lang="he" dir="rtl"`, "סרוק לצימוד Multigravity"},
		{"iw-IL", `lang="he" dir="rtl"`, "סרוק לצימוד Multigravity"},
		{i18n.LangMs, `lang="ms"`, "Imbas untuk Padankan Multigravity"},
		{i18n.LangEn, `lang="en"`, "Scan to Pair Multigravity"},
	}

	for _, tc := range langs {
		i18n.SetLang(tc.lang)
		doc, err := RenderPairingCardHTML("deadbeef1234", sampleURI, expiresAt)
		if err != nil {
			t.Fatalf("lang=%s RenderPairingCardHTML failed: %v", tc.lang, err)
		}
		if !strings.Contains(doc, tc.wantHTML) || !strings.Contains(doc, tc.wantHeading) {
			t.Fatalf("lang=%s missing expected localized markup", tc.lang)
		}
		if !i18n.IsRTL(tc.lang) && strings.Contains(doc, `dir="rtl"`) {
			t.Fatalf("lang=%s LTR pairing card must not contain dir=\"rtl\"", tc.lang)
		}
		if !strings.Contains(doc, `<svg xmlns="http://www.w3.org/2000/svg"`) {
			t.Fatalf("lang=%s missing embedded vector SVG", tc.lang)
		}
		if !strings.Contains(doc, "https://e97c2daa.multigravity.app") {
			t.Fatalf("lang=%s missing dedicated official relay portal URL", tc.lang)
		}
		if !strings.Contains(doc, strconv.FormatInt(expiresAt.UnixMilli(), 10)) {
			t.Fatalf("lang=%s missing expiresAt timestamp in JS", tc.lang)
		}
		// Must never load any external stylesheet/script/image CDN.
		if strings.Contains(doc, "<script src=") || strings.Contains(doc, "<link rel=\"stylesheet\"") {
			t.Fatalf("lang=%s pairing card must be 100%% offline self-contained", tc.lang)
		}
	}

	// Verify XSS escaping of untrusted characters in code/URI.
	i18n.SetLang(i18n.LangEn)
	xssDoc, err := RenderPairingCardHTML(`</script><img src=x>`, `agy://pair?code=a&x=<script>alert(1)</script>`, expiresAt)
	if err != nil {
		t.Fatalf("RenderPairingCardHTML XSS test failed: %v", err)
	}
	if strings.Contains(xssDoc, "<script>alert(1)</script>") || strings.Contains(xssDoc, "<img src=x>") {
		t.Fatalf("unescaped HTML/script injection found in rendered pairing card")
	}
}
