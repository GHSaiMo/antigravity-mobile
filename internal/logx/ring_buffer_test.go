package logx

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRingBufferWrapAndOrder(t *testing.T) {
	rb := NewRingBuffer(3)
	for i := 1; i <= 5; i++ {
		_, _ = fmt.Fprintf(rb, "line-%d\n", i)
	}
	lines, total := rb.RecentLines(10)
	if total != 3 {
		t.Fatalf("expected total=3, got %d", total)
	}
	want := []string{"line-3", "line-4", "line-5"}
	if strings.Join(lines, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, lines)
	}

	tail, _ := rb.RecentLines(2)
	if len(tail) != 2 || tail[0] != "line-4" || tail[1] != "line-5" {
		t.Fatalf("unexpected tail: %v", tail)
	}
}

func TestRingBufferPartialWriteAndTruncation(t *testing.T) {
	rb := NewRingBuffer(4)
	_, _ = rb.Write([]byte("part1-"))
	_, _ = rb.Write([]byte("part2\n"))
	longLine := strings.Repeat("a", MaxRingLineBytes+128) + "\n"
	_, _ = rb.Write([]byte(longLine))

	lines, _ := rb.RecentLines(10)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %v", len(lines), lines)
	}
	if lines[0] != "part1-part2" {
		t.Fatalf("expected joined partial line, got %q", lines[0])
	}
	if len(lines[1]) > MaxRingLineBytes+4 {
		t.Fatalf("expected truncated line <= %d bytes, got %d", MaxRingLineBytes+4, len(lines[1]))
	}
}

func TestRingBufferUTF8SafeTruncation(t *testing.T) {
	rb := NewRingBuffer(10)

	// 1. Single Write with 3-byte CJK runes crossing MaxRingLineBytes (1024 % 3 == 1).
	cjkLine := strings.Repeat("汉", 400) + "\n"
	_, _ = rb.Write([]byte(cjkLine))

	// 2. Single WriteString with 4-byte emoji preceded by 1 ASCII byte so an emoji straddles byte 1024.
	emojiLine := "a" + strings.Repeat("🔋", 300) + "\n"
	_, _ = rb.WriteString(emojiLine)

	// 3. Split partial Write right across the 1024-byte CJK boundary.
	prefix := strings.Repeat("a", MaxRingLineBytes-1) // 1023 ASCII bytes
	_, _ = rb.Write([]byte(prefix))
	_, _ = rb.Write([]byte("汉字结尾很长\n"))

	// 4. Split partial WriteString exceeding MaxRingLineBytes in chunk 1 and finishing in chunk 2.
	_, _ = rb.WriteString("x" + strings.Repeat("中", 400))
	_, _ = rb.WriteString("extra\n")

	lines, total := rb.RecentLines(10)
	if total != 4 || len(lines) != 4 {
		t.Fatalf("expected 4 lines, got total=%d len=%d", total, len(lines))
	}
	for i, line := range lines {
		if !utf8.ValidString(line) {
			t.Errorf("line %d contains invalid UTF-8 after truncation: %x", i, []byte(line))
		}
		if !strings.HasSuffix(line, "…") {
			t.Errorf("line %d expected ellipsis suffix, got tail %q", i, line[max(0, len(line)-12):])
		}
		if len(line) > MaxRingLineBytes+len("…") {
			t.Errorf("line %d exceeded max byte cap: len=%d > %d", i, len(line), MaxRingLineBytes+len("…"))
		}
	}
}

func TestSanitizeDiagnosticLine(t *testing.T) {
	cases := []struct {
		name     string
		in       string
		mustNot  []string
		mustKeep []string
	}{
		{
			name:    "bearer_header",
			in:      "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.secret",
			mustNot: []string{"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9", "secret"},
		},
		{
			name:     "basic_auth_header_and_json",
			in:       `Authorization: Basic dXNlcjpwYXNz {"Authorization":"Basic YTpi"} basic configuration check`,
			mustNot:  []string{"dXNlcjpwYXNz", "YTpi"},
			mustKeep: []string{"basic configuration check"},
		},
		{
			name:    "pair_uri",
			in:      "pair uri agy://pair?host=192.168.1.2&port=58900&code=ABC123&pk=deadbeef",
			mustNot: []string{"ABC123", "deadbeef"},
		},
		{
			name:     "kv_and_query_secrets",
			in:       "request failed csrf_token=tok_supersecret123 admin_token=adm_999999 /api/v1/x?token=qry_secret&ws_ticket=tkt_888&X-Amz-Signature=amz_sig_777&jwt=jwt_666&sig=sig_555&signature=sign_444&ok=1",
			mustNot:  []string{"tok_supersecret123", "adm_999999", "qry_secret", "tkt_888", "amz_sig_777", "jwt_666", "sig_555", "sign_444"},
			mustKeep: []string{"ok=1"},
		},
		{
			name:     "json_quoted_keys_and_token_variants",
			in:       `{"access_token":"ya29.secret_acc","device_token":"dev_tok_1","relay_token":"rel_tok_2","session_token":"ses_tok_3","cf_tunnel_token":"cf_tok_4","hub_secret":"hub_sec_5","csrf_token": "csrf_tok_6","api_key":"ak_7","jwt":"eyJ.a.b","sig":"s_8","signature":"sign_9","X-Amz-Signature":"amz_10","x-mgy-hub-token":"hm_11","status":"ok"}`,
			mustNot:  []string{"ya29.secret_acc", "dev_tok_1", "rel_tok_2", "ses_tok_3", "cf_tok_4", "hub_sec_5", "csrf_tok_6", "ak_7", "eyJ.a.b", "s_8", "sign_9", "amz_10", "hm_11"},
			mustKeep: []string{`"status":"ok"`},
		},
		{
			name:     "escaped_json_in_slog_json",
			in:       `{"level":"ERROR","msg":"upstream {\"access_token\":\"ya29.nested\",\"hub_secret\":\"nested_sec\",\"ok\":true}"}`,
			mustNot:  []string{"ya29.nested", "nested_sec"},
			mustKeep: []string{`\"ok\":true`},
		},
		{
			name:     "cookie_and_set_cookie",
			in:       "Cookie: agy_dt=cookie_secret_1; other=val_2",
			mustNot:  []string{"cookie_secret_1", "val_2"},
			mustKeep: []string{"Cookie:"},
		},
		{
			name:     "set_cookie_header",
			in:       "Set-Cookie: agy_dt=set_cookie_sec; Path=/; HttpOnly",
			mustNot:  []string{"set_cookie_sec"},
			mustKeep: []string{"Set-Cookie:"},
		},
		{
			name:     "json_quoted_cookie",
			in:       `{"Cookie":"agy_dt=json_cookie_sec; foo=bar","status":200}`,
			mustNot:  []string{"json_cookie_sec", "foo=bar"},
			mustKeep: []string{`"status":200`},
		},
		{
			name:     "url_userinfo_credentials",
			in:       "proxy=http://alice:s3cr3t@127.0.0.1:7890 socks5://bob:p@ss@10.0.0.2:1080 https://example.com/@handle user@example.com",
			mustNot:  []string{"alice:s3cr3t", "s3cr3t", "bob:p@ss", "user@example.com"},
			mustKeep: []string{"http://<redacted>@127.0.0.1:7890", "socks5://<redacted>@10.0.0.2:1080", "https://example.com/@handle", "u***@example.com"},
		},
		{
			name: "standalone_tokens_and_oauth_secrets",
			in: strings.Join([]string{
				"relay=" + "mgyr1." + "eyJ2IjoxfQ.sig_unit_test_value",
				"dev=" + "tok_" + "0123456789abcdef",
				"oauth=" + "ya29." + "a0ARrdaM_unit_test_secret",
				"refresh=" + "1//" + "0gUnitTestRefreshToken99",
				"bearerless=" + "eyJ" + "hbGciOiJIUzI1NiJ9." + "eyJzdWIiOiIxMjM0NTY3OCJ9." + "SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
				"openai=" + "sk-" + "unittestsecretkey1234567890",
				"gapi=" + "AIza" + "SyUnitTestApiKey1234567890abcd",
				"gh=" + "ghp_" + "UnitTestGitHubToken1234567890",
				"safe=ok",
			}, " "),
			mustNot: []string{
				"sig_unit_test_value",
				"0123456789abcdef",
				"a0ARrdaM_unit_test_secret",
				"0gUnitTestRefreshToken99",
				"SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c",
				"unittestsecretkey1234567890",
				"SyUnitTestApiKey1234567890abcd",
				"UnitTestGitHubToken1234567890",
			},
			mustKeep: []string{"safe=ok"},
		},
		{
			name:     "cli_secret_flags_space_and_equals",
			in:       `language_server --port 58900 --csrf_token my-super-secret-csrf --api-key "my-api-secret-99" --relay-token rel-sec-val --secret topsecret123`,
			mustNot:  []string{"my-super-secret-csrf", "my-api-secret-99", "rel-sec-val", "topsecret123"},
			mustKeep: []string{"--port 58900", "--csrf_token <redacted>", `--api-key "<redacted>"`, "--relay-token <redacted>", "--secret <redacted>"},
		},
		{
			name:     "standalone_email_masking",
			in:       "switched from alice@gmail.com to bob.smith+work@corp.example.org (already c***@domain.io)",
			mustNot:  []string{"alice@gmail.com", "bob.smith+work@corp.example.org"},
			mustKeep: []string{"a***@gmail.com", "b***@corp.example.org", "c***@domain.io"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizeDiagnosticLine(tc.in)
			for _, bad := range tc.mustNot {
				if strings.Contains(got, bad) {
					t.Errorf("SanitizeDiagnosticLine(%q) leaked %q -> %q", tc.in, bad, got)
				}
			}
			for _, want := range tc.mustKeep {
				if !strings.Contains(got, want) {
					t.Errorf("SanitizeDiagnosticLine(%q) unexpectedly stripped %q -> %q", tc.in, want, got)
				}
			}
		})
	}
}

func TestInitFeedsDefaultRingBuffer(t *testing.T) {
	DefaultRingBuffer().Reset()
	var buf bytes.Buffer
	Init(&buf)
	log.Printf("gateway diag smoke test token=secret_xyz_123")

	lines, total := DefaultRingBuffer().RecentSanitizedLines(10)
	if total == 0 || len(lines) == 0 {
		t.Fatalf("expected default ring buffer to capture std log output")
	}
	last := lines[len(lines)-1]
	if !strings.Contains(last, "gateway diag smoke test") {
		t.Fatalf("unexpected captured line: %q", last)
	}
	if strings.Contains(last, "secret_xyz_123") {
		t.Fatalf("expected token to be redacted in sanitized line: %q", last)
	}
}

func TestMaskEmail(t *testing.T) {
	cases := map[string]string{
		"alice@gmail.com":   "a***@gmail.com",
		"x@y.io":            "x***@y.io",
		"a***@gmail.com":    "a***@gmail.com",
		"  bob@test.org  ":  "b***@test.org",
		"not-an-email":      "not-an-email",
		"@missing-local.io": "@missing-local.io",
		"missing-domain@":   "missing-domain@",
		"":                  "",
	}
	for in, want := range cases {
		if got := MaskEmail(in); got != want {
			t.Errorf("MaskEmail(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSanitizeDiagnosticLine_PreservesRetinaAndGitSSHWhileRedactingSingleDashToken(t *testing.T) {
	in := "loaded icon@2x.png avatar@3x.webp remote git@github.com:org/repo.git user alice@example.com cmd -token my_secret_val_99"
	got := SanitizeDiagnosticLine(in)
	if !strings.Contains(got, "icon@2x.png") || !strings.Contains(got, "avatar@3x.webp") {
		t.Fatalf("expected retina filenames preserved, got %q", got)
	}
	if !strings.Contains(got, "git@github.com") {
		t.Fatalf("expected git@github.com preserved, got %q", got)
	}
	if !strings.Contains(got, "a***@example.com") {
		t.Fatalf("expected real email masked, got %q", got)
	}
	if strings.Contains(got, "my_secret_val_99") {
		t.Fatalf("expected single-dash -token redacted, got %q", got)
	}
}

func TestSanitizeDiagnosticLine_DevPreviewCookieShareFragmentAndAntigravityPairURI(t *testing.T) {
	in := `agy_devpreview_st=devprev_sec_99 share_fragment=eyJ2IjoxLCJ0IjoibWd5Z19zZWNyZXQifQ uri=antigravity://pair?code=PAIR999&host=127.0.0.1`
	got := SanitizeDiagnosticLine(in)
	for _, secret := range []string{"devprev_sec_99", "eyJ2IjoxLCJ0IjoibWd5Z19zZWNyZXQifQ", "PAIR999"} {
		if strings.Contains(got, secret) {
			t.Fatalf("SanitizeDiagnosticLine leaked %q -> %q", secret, got)
		}
	}
}
