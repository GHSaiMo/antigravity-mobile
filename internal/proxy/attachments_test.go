package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
)

func setupInbox(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "inbox")
	t.Setenv("MGY_INBOX_DIR", dir)
	return dir
}

func upload(t *testing.T, name string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(body))
	req.Header.Set("X-File-Name", url.PathEscape(name))
	rec := httptest.NewRecorder()
	(&Proxy{}).HandleAttachmentUpload(rec, req)
	return rec
}

func decodeAttachment(t *testing.T, rec *httptest.ResponseRecorder) Attachment {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var a Attachment
	if err := json.Unmarshal(rec.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestAttachmentUploadStoresFile(t *testing.T) {
	inbox := setupInbox(t)
	a := decodeAttachment(t, upload(t, "季度 报告🙂.docx", []byte("PK\x03\x04hello")))

	if a.Kind != "document" || a.Size != 9 || len(a.ID) != attachmentIDLen {
		t.Fatalf("unexpected attachment: %+v", a)
	}
	if !strings.HasPrefix(a.Path, inbox) || !strings.HasSuffix(a.Path, "-季度 报告🙂.docx") {
		t.Fatalf("unexpected path: %s", a.Path)
	}
	st, err := os.Stat(a.Path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && st.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", st.Mode().Perm())
	}
	if tmps, _ := os.ReadDir(filepath.Join(inbox, ".tmp")); len(tmps) != 0 {
		t.Errorf("temp files left behind: %d", len(tmps))
	}
}

func TestAttachmentUploadDeduplicates(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "a.txt", []byte("same bytes")))
	b := decodeAttachment(t, upload(t, "a.txt", []byte("same bytes")))
	if a.ID != b.ID || a.Path != b.Path {
		t.Fatalf("expected dedup, got %+v vs %+v", a, b)
	}
}

func TestAttachmentUploadRejects(t *testing.T) {
	setupInbox(t)
	// Empty files are rejected
	if rec := upload(t, "empty.txt", nil); rec.Code != http.StatusBadRequest {
		t.Errorf("empty file status = %d, want 400", rec.Code)
	}

	// Arbitrary files, extensions, and binaries are now allowed
	allowedCases := []struct {
		name string
		file string
		body []byte
	}{
		{"tool exe", "tool.exe", []byte("MZ\x90\x00")},
		{"no ext", "README", []byte("hello readme")},
		{"elf binary", "run.bin", []byte("\x7fELF\x02\x01")},
		{"macho binary", "app.dylib", []byte{0xcf, 0xfa, 0xed, 0xfe, 0, 0}},
	}
	for _, c := range allowedCases {
		if rec := upload(t, c.file, c.body); rec.Code != http.StatusOK {
			t.Errorf("%s: status = %d, want 200 (%s)", c.name, rec.Code, rec.Body.String())
		}
	}
}

func TestAttachmentUploadSizeLimit(t *testing.T) {
	setupInbox(t)
	t.Setenv("MGY_MAX_UPLOAD_MB", "1")

	// Declared Content-Length over the limit is rejected up front.
	if rec := upload(t, "big.txt", bytes.Repeat([]byte("a"), 1<<20+1)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("over-limit status = %d, want 413", rec.Code)
	}
	// Exactly at the limit is accepted.
	if rec := upload(t, "ok.txt", bytes.Repeat([]byte("a"), 1<<20)); rec.Code != http.StatusOK {
		t.Errorf("at-limit status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
}

func TestAttachmentUploadStreamingLimitWithoutContentLength(t *testing.T) {
	inbox := setupInbox(t)
	t.Setenv("MGY_MAX_UPLOAD_MB", "1")
	req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments",
		struct{ *bytes.Reader }{bytes.NewReader(bytes.Repeat([]byte("a"), 2<<20))})
	req.ContentLength = -1
	req.Header.Set("X-File-Name", "chunked.txt")
	rec := httptest.NewRecorder()
	(&Proxy{}).HandleAttachmentUpload(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", rec.Code)
	}
	if tmps, _ := os.ReadDir(filepath.Join(inbox, ".tmp")); len(tmps) != 0 {
		t.Errorf("temp files left behind after rejection")
	}
}

func TestAttachmentUploadQuota(t *testing.T) {
	setupInbox(t)
	t.Setenv("MGY_INBOX_QUOTA_MB", "1")
	t.Setenv("MGY_MAX_UPLOAD_MB", "5")
	decodeAttachment(t, upload(t, "fill.txt", bytes.Repeat([]byte("x"), 1<<20)))
	if rec := upload(t, "more.txt", []byte("more")); rec.Code != http.StatusInsufficientStorage {
		t.Errorf("status = %d, want 507", rec.Code)
	}
}

func TestSanitizeAttachmentName(t *testing.T) {
	cases := map[string]string{
		"../../etc/passwd":                "passwd",
		`C:\Users\x\report.docx`:          "report.docx",
		"a/b/c.md":                        "c.md",
		"..":                              "file",
		"":                                "file",
		"  .hidden.txt  ":                 "hidden.txt",
		"bad\x00name\n.txt":               "badname.txt",
		"rtl\u202egpj.exe":                "rtlgpj.exe",
		"周报.xlsx":                         "周报.xlsx",
		strings.Repeat("长", 100) + ".pdf": "",
	}
	for in, want := range cases {
		got := sanitizeAttachmentName(in)
		if want == "" { // length-clamped case
			if len(got) > maxAttachmentNameLen || !strings.HasSuffix(got, ".pdf") {
				t.Errorf("long name not clamped sanely: %q (%d bytes)", got, len(got))
			}
			continue
		}
		if got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestApplySmallAttachmentUsesNativeMedia(t *testing.T) {
	inbox := setupInbox(t)
	a := decodeAttachment(t, upload(t, "plan.pdf", []byte("%PDF-1.7\nhello")))

	msg := map[string]interface{}{
		"cascadeId":   "c1",
		"text":        "看看这个",
		"items":       []interface{}{map[string]interface{}{"text": "看看这个"}},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	changed, err := applyAttachmentsToMessage(msg)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if _, still := msg["attachments"]; still {
		t.Error("attachments key must be removed before forwarding")
	}
	// Supported native multimodal files (e.g. PDF <= 20MB) are passed as native media items AND retain attachment block in prompt text
	if gotText := msg["text"].(string); !strings.HasPrefix(gotText, "看看这个\n\n"+attachmentHeader) || !strings.Contains(gotText, a.Path) {
		t.Errorf("prompt text should include attachment block, got: %q", gotText)
	}
	media, ok := msg["media"].([]interface{})
	if !ok || len(media) != 1 {
		t.Fatalf("expected 1 media entry, got: %v", msg["media"])
	}
	mItem := media[0].(map[string]interface{})
	uri, _ := mItem["uri"].(string)
	if !strings.HasPrefix(uri, "file:///") {
		t.Fatalf("expected RFC 8089 file:/// uri, got %v", uri)
	}
	if gotMime, _ := mItem["mimeType"].(string); gotMime != "application/pdf" {
		t.Fatalf("expected application/pdf mimeType, got %q", gotMime)
	}
	stagedPath := uriToFilePath(uri)
	sameCanonical := stagedPath == a.Path
	if runtime.GOOS == "windows" {
		sameCanonical = strings.EqualFold(stagedPath, a.Path)
	}
	if sameCanonical {
		t.Fatalf("media uri must be staged separately so upstream move cannot delete canonical Inbox file: %s", stagedPath)
	}
	expectedPrefix := filepath.Join(inbox, ".tmp", "media-")
	hasPrefix := strings.HasPrefix(stagedPath, expectedPrefix)
	if runtime.GOOS == "windows" {
		hasPrefix = len(stagedPath) >= len(expectedPrefix) && strings.EqualFold(stagedPath[:len(expectedPrefix)], expectedPrefix)
	}
	if !hasPrefix || filepath.Base(stagedPath) != filepath.Base(a.Path) {
		t.Fatalf("unexpected staged media path: %s (canonical=%s)", stagedPath, a.Path)
	}
	// Simulate Antigravity Language Server moving the staged media file into brain/<cid>/.user_uploaded/.
	movedDest := filepath.Join(t.TempDir(), filepath.Base(stagedPath))
	if err := os.Rename(stagedPath, movedDest); err != nil {
		t.Fatalf("simulated upstream rename failed: %v", err)
	}
	// Canonical Inbox file referenced by the prompt text MUST remain intact and readable.
	gotBytes, err := os.ReadFile(a.Path)
	if err != nil || string(gotBytes) != "%PDF-1.7\nhello" {
		t.Fatalf("canonical Inbox file must stay intact after upstream move: err=%v data=%q", err, string(gotBytes))
	}
	// Re-sending a queued message via "Send Now" (text block only, no attachments[]) re-attaches staged native media.
	resend := map[string]interface{}{
		"cascadeId": "c1",
		"text":      msg["text"],
		"items":     []interface{}{map[string]interface{}{"text": msg["text"]}},
	}
	changedResend, err := applyAttachmentsToMessage(resend)
	if err != nil || !changedResend {
		t.Fatalf("resend changed=%v err=%v", changedResend, err)
	}
	resendMedia, ok := resend["media"].([]interface{})
	if !ok || len(resendMedia) != 1 {
		t.Fatalf("expected 1 re-hydrated media entry on resend, got %v", resend["media"])
	}
	if resend["text"] != msg["text"] {
		t.Errorf("resend must not duplicate attachment text block: got %q", resend["text"])
	}
	// CleanupInbox must prune empty .tmp/media-* staging dirs left after upstream moves the file.
	CleanupInbox(inbox, 30*24*time.Hour)
	if _, err := os.Stat(filepath.Dir(stagedPath)); !os.IsNotExist(err) {
		t.Errorf("empty staged media dir should be pruned by CleanupInbox: %s", filepath.Dir(stagedPath))
	}
}

func TestApplyLargeAttachmentUsesTextBlock(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "large.zip", []byte("PK\x03\x04dummy")))
	// Expand file size to 25MB (> 20MB threshold)
	if err := os.Truncate(a.Path, 25*1024*1024); err != nil {
		t.Fatal(err)
	}

	msg := map[string]interface{}{
		"cascadeId":   "c1",
		"text":        "看看这个大文件",
		"items":       []interface{}{map[string]interface{}{"text": "看看这个大文件"}},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	changed, err := applyAttachmentsToMessage(msg)
	if err != nil || !changed {
		t.Fatalf("changed=%v err=%v", changed, err)
	}
	if _, hasMedia := msg["media"]; hasMedia {
		t.Errorf("large file (> 20MB) should not be placed in native media, got %v", msg["media"])
	}
	itemText := msg["items"].([]interface{})[0].(map[string]interface{})["text"].(string)
	for _, got := range []string{msg["text"].(string), itemText} {
		if !strings.HasPrefix(got, "看看这个大文件\n\n"+attachmentHeader) || !strings.Contains(got, a.Path) {
			t.Errorf("unexpected text: %q", got)
		}
	}
}

func slashItem(name string) map[string]interface{} {
	return map[string]interface{}{"item": map[string]interface{}{"slashCommand": map[string]interface{}{"info": map[string]interface{}{"name": name}}}}
}

// 斜杠命令条目排在最前时，大文件附件块必须并入后面的文本条目，而不是塞进命令条目（text 与 item 是互斥分支）。
func TestApplyAttachmentsWithSlashCommandFirst(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "plan.bin", []byte("bin-data")))
	if err := os.Truncate(a.Path, 25*1024*1024); err != nil {
		t.Fatal(err)
	}
	msg := map[string]interface{}{
		"cascadeId":   "c1",
		"items":       []interface{}{slashItem("plan"), map[string]interface{}{"text": " 看这个"}},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatal(err)
	}
	items := msg["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("items = %v", items)
	}
	first := items[0].(map[string]interface{})
	if _, hasText := first["text"]; hasText {
		t.Errorf("slash item must not gain a text field: %v", first)
	}
	if got := items[1].(map[string]interface{})["text"].(string); !strings.HasPrefix(got, " 看这个\n\n"+attachmentHeader) || !strings.Contains(got, a.Path) {
		t.Errorf("attachment block not merged into the text item: %q", got)
	}
}

func TestApplyAttachmentsWithSlashCommandOnly(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "x.csv", []byte("a,b")))
	if err := os.Truncate(a.Path, 25*1024*1024); err != nil {
		t.Fatal(err)
	}
	msg := map[string]interface{}{
		"cascadeId":   "c1",
		"items":       []interface{}{slashItem("plan")},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatal(err)
	}
	items := msg["items"].([]interface{})
	if len(items) != 2 {
		t.Fatalf("a text item must be appended after the command: %v", items)
	}
	if _, hasText := items[0].(map[string]interface{})["text"]; hasText {
		t.Errorf("slash item polluted: %v", items[0])
	}
	if !strings.Contains(items[1].(map[string]interface{})["text"].(string), a.Path) {
		t.Errorf("appended text item missing the block: %v", items[1])
	}
}

func TestApplyAttachmentsWithMultipleSlashCommandsAndText(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "spec.bin", []byte("bin-data")))
	if err := os.Truncate(a.Path, 25*1024*1024); err != nil {
		t.Fatal(err)
	}
	msg := map[string]interface{}{
		"cascadeId": "c1",
		"items": []interface{}{
			slashItem("teamwork"),
			map[string]interface{}{"text": " "},
			slashItem("goal"),
			map[string]interface{}{"text": " 开始执行"},
		},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatal(err)
	}
	items := msg["items"].([]interface{})
	if len(items) != 4 {
		t.Fatalf("items = %v", items)
	}
	if gotSpacer := items[1].(map[string]interface{})["text"].(string); gotSpacer != " " {
		t.Errorf("spacer item between slash commands must remain untouched, got %q", gotSpacer)
	}
	if got := items[3].(map[string]interface{})["text"].(string); !strings.HasPrefix(got, " 开始执行\n\n"+attachmentHeader) || !strings.Contains(got, a.Path) {
		t.Errorf("attachment block must merge into trailing text item, got %q", got)
	}
}

func TestApplyAttachmentsWithMultipleSlashCommandsOnly(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "spec2.bin", []byte("bin-data")))
	if err := os.Truncate(a.Path, 25*1024*1024); err != nil {
		t.Fatal(err)
	}
	msg := map[string]interface{}{
		"cascadeId": "c1",
		"items": []interface{}{
			slashItem("teamwork"),
			map[string]interface{}{"text": " "},
			slashItem("goal"),
		},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatal(err)
	}
	items := msg["items"].([]interface{})
	if len(items) != 4 {
		t.Fatalf("expected attachment block appended after last slash item, got %v", items)
	}
	if gotSpacer := items[1].(map[string]interface{})["text"].(string); gotSpacer != " " {
		t.Errorf("spacer item between slash commands must remain untouched, got %q", gotSpacer)
	}
	if got := items[3].(map[string]interface{})["text"].(string); !strings.HasPrefix(got, " "+attachmentHeader) || !strings.Contains(got, a.Path) {
		t.Errorf("appended attachment block must be space-separated from last slash item, got %q", got)
	}
}

func TestApplyAttachmentsOnlyNoText(t *testing.T) {
	setupInbox(t)
	a := decodeAttachment(t, upload(t, "doc.pdf", []byte("%PDF-1.4\nbody")))
	msg := map[string]interface{}{"cascadeId": "c1", "attachments": []interface{}{map[string]interface{}{"id": a.ID}}}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatal(err)
	}
	// Native multimodal attachment without text produces media entry and synthesized items block
	media, ok := msg["media"].([]interface{})
	if !ok || len(media) != 1 {
		t.Fatalf("expected 1 media entry for PDF, got: %v", msg["media"])
	}
	items, ok := msg["items"].([]interface{})
	if !ok || len(items) != 1 {
		t.Fatalf("items not synthesized: %v", msg)
	}
}

func TestApplyAttachmentsErrors(t *testing.T) {
	setupInbox(t)
	mk := func(ids ...string) map[string]interface{} {
		var l []interface{}
		for _, id := range ids {
			l = append(l, map[string]interface{}{"id": id})
		}
		return map[string]interface{}{"text": "t", "attachments": l}
	}
	if _, err := applyAttachmentsToMessage(mk("0123456789abcdef")); err == nil {
		t.Error("unknown id should fail")
	}
	if _, err := applyAttachmentsToMessage(mk("../../etc/passwd")); err == nil {
		t.Error("path-like id should fail")
	}
	tooMany := make([]string, maxAttachmentsPerMsg+1)
	for i := range tooMany {
		tooMany[i] = "0123456789abcdef"
	}
	if _, err := applyAttachmentsToMessage(mk(tooMany...)); err == nil || !strings.Contains(err.Error(), "24") {
		t.Errorf("more than %d attachments should fail with 24-file limit, got err=%v", maxAttachmentsPerMsg, err)
	}
	if changed, err := applyAttachmentsToMessage(map[string]interface{}{"text": "t"}); changed || err != nil {
		t.Error("no attachments key must be a no-op")
	}
}

func TestApplyAttachmentsAllows24Files(t *testing.T) {
	setupInbox(t)
	if maxAttachmentsPerMsg != 24 {
		t.Fatalf("maxAttachmentsPerMsg = %d, want 24", maxAttachmentsPerMsg)
	}
	attList := make([]interface{}, 0, 24)
	for i := 0; i < 24; i++ {
		a := decodeAttachment(t, upload(t, "f"+string(rune('a'+i))+".pdf", []byte("%PDF-1.4\nbody-"+string(rune('A'+i)))))
		attList = append(attList, map[string]interface{}{"id": a.ID})
	}
	msg := map[string]interface{}{
		"cascadeId":   "c-24",
		"text":        "batch",
		"items":       []interface{}{map[string]interface{}{"text": "batch"}},
		"attachments": attList,
	}
	changed, err := applyAttachmentsToMessage(msg)
	if err != nil || !changed {
		t.Fatalf("24 attachments should succeed cleanly, got changed=%v err=%v", changed, err)
	}
	if media, ok := msg["media"].([]interface{}); !ok || len(media) != 24 {
		t.Fatalf("expected 24 staged media entries, got %d", len(media))
	}
}

func TestApplyNonNativeAttachmentsStayTextOnlyAndSkipMedia(t *testing.T) {
	inbox := setupInbox(t)
	nonNative := []struct {
		name string
		body []byte
	}{
		{"财务明细.xlsx", []byte("PK\x03\x04xlsx-bytes")},
		{"legacy.xls", []byte{0xd0, 0xcf, 0x11, 0xe0, 0xa1, 0xb1, 0x1a, 0xe1}},
		{"方案.docx", []byte("PK\x03\x04docx-bytes")},
		{"slides.pptx", []byte("PK\x03\x04pptx-bytes")},
		{"table.csv", []byte("a,b,c\n1,2,3\n")},
		{"bundle.zip", []byte("PK\x03\x04zip-bytes")},
		{"notes.md", []byte("# notes")},
		{"plain.txt", []byte("hello world")},
		{"vector.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`)},
		{"video.mkv", []byte{0x1a, 0x45, 0xdf, 0xa3, 0x01, 0x02}},
		{"audio.wma", []byte("wma-bytes")},
		{"voice.caf", []byte("caff-bytes")},
		{"tool.bin", []byte("bin-bytes")},
	}

	for _, tc := range nonNative {
		t.Run(tc.name, func(t *testing.T) {
			a := decodeAttachment(t, upload(t, tc.name, tc.body))
			msg := map[string]interface{}{
				"cascadeId":   "c-xlsx",
				"text":        "请分析这个文件",
				"items":       []interface{}{map[string]interface{}{"text": "请分析这个文件"}},
				"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
			}
			changed, err := applyAttachmentsToMessage(msg)
			if err != nil || !changed {
				t.Fatalf("applyAttachmentsToMessage(%s): changed=%v err=%v", tc.name, changed, err)
			}
			if media, exists := msg["media"]; exists {
				t.Fatalf("non-native attachment %s must NOT be added to media[], got: %v", tc.name, media)
			}
			gotText, _ := msg["text"].(string)
			if !strings.Contains(gotText, attachmentHeader) || !strings.Contains(gotText, a.Path) {
				t.Fatalf("non-native attachment %s must remain referenced in prompt text, got: %q", tc.name, gotText)
			}
			// Queued-message resend ("Send Now") without attachments[] must also keep media[] absent.
			resend := map[string]interface{}{
				"cascadeId": "c-xlsx",
				"text":      gotText,
				"items":     []interface{}{map[string]interface{}{"text": gotText}},
			}
			changedResend, err := applyAttachmentsToMessage(resend)
			if err != nil {
				t.Fatalf("resend(%s) err=%v", tc.name, err)
			}
			if changedResend {
				t.Fatalf("resend(%s) must not mutate message by adding native media", tc.name)
			}
			if media, exists := resend["media"]; exists {
				t.Fatalf("resend(%s) must NOT add non-native attachment to media[], got: %v", tc.name, media)
			}
		})
	}

	// No .tmp/media-* staging directories should have been created for non-native attachments.
	if entries, err := os.ReadDir(filepath.Join(inbox, ".tmp")); err == nil {
		for _, e := range entries {
			if strings.HasPrefix(e.Name(), "media-") {
				t.Errorf("unexpected staging dir created for non-native attachments: %s", e.Name())
			}
		}
	}
}

func TestSupportsNativeAttachmentAllowlistAndSizeCaps(t *testing.T) {
	cases := []struct {
		name string
		att  Attachment
		want bool
	}{
		{"png within 20MB", Attachment{Name: "a.png", Mime: "image/png", Size: 5 << 20}, true},
		{"jpeg within 20MB", Attachment{Name: "a.jpg", Mime: "image/jpeg", Size: 1 << 20}, true},
		{"webp within 20MB", Attachment{Name: "a.webp", Mime: "image/webp", Size: 1 << 20}, true},
		{"heic within 20MB", Attachment{Name: "a.heic", Mime: "image/heic", Size: 1 << 20}, true},
		{"png over 20MB", Attachment{Name: "big.png", Mime: "image/png", Size: 21 << 20}, false},
		{"svg rejected", Attachment{Name: "icon.svg", Mime: "image/svg+xml", Size: 1024}, false},
		{"pdf within 20MB", Attachment{Name: "report.pdf", Mime: "application/pdf", Size: 15 << 20}, true},
		{"pdf over 20MB", Attachment{Name: "huge.pdf", Mime: "application/pdf", Size: 25 << 20}, false},
		{"mp3 within 200MB", Attachment{Name: "song.mp3", Mime: "audio/mpeg", Size: 100 << 20}, true},
		{"amr within 200MB", Attachment{Name: "voice.amr", Mime: "audio/amr", Size: 2 << 20}, true},
		{"mp4 within 200MB", Attachment{Name: "clip.mp4", Mime: "video/mp4", Size: 180 << 20}, true},
		{"mov within 200MB", Attachment{Name: "clip.mov", Mime: "video/quicktime", Size: 50 << 20}, true},
		{"mp4 over 200MB", Attachment{Name: "huge.mp4", Mime: "video/mp4", Size: 201 << 20}, false},
		{"xlsx rejected", Attachment{Name: "sheet.xlsx", Mime: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Size: 1024}, false},
		{"docx rejected", Attachment{Name: "doc.docx", Mime: "application/vnd.openxmlformats-officedocument.wordprocessingml.document", Size: 1024}, false},
		{"pptx rejected", Attachment{Name: "deck.pptx", Mime: "application/vnd.openxmlformats-officedocument.presentationml.presentation", Size: 1024}, false},
		{"csv rejected", Attachment{Name: "data.csv", Mime: "text/csv; charset=utf-8", Size: 1024}, false},
		{"zip rejected", Attachment{Name: "arch.zip", Mime: "application/zip", Size: 1024}, false},
		{"markdown rejected", Attachment{Name: "readme.md", Mime: "text/markdown; charset=utf-8", Size: 1024}, false},
		{"txt rejected", Attachment{Name: "notes.txt", Mime: "text/plain; charset=utf-8", Size: 1024}, false},
		{"mkv rejected", Attachment{Name: "clip.mkv", Mime: "video/x-matroska", Size: 1024}, false},
		{"wma rejected", Attachment{Name: "old.wma", Mime: "audio/x-ms-wma", Size: 1024}, false},
		{"octet-stream unknown ext rejected", Attachment{Name: "file.custom", Mime: "application/octet-stream", Size: 1024}, false},
		{"empty mime inferred from pdf name", Attachment{Name: "REPORT.PDF", Size: 1024}, true},
		{"empty mime inferred from xlsx name", Attachment{Name: "SHEET.XLSX", Size: 1024}, false},
	}
	for _, tc := range cases {
		if got := supportsNativeAttachment(tc.att); got != tc.want {
			t.Errorf("%s: supportsNativeAttachment(%+v) = %v, want %v", tc.name, tc.att, got, tc.want)
		}
	}
}

func TestStagedMediaURI_RFC8089DedupAndCleanup(t *testing.T) {
	inbox := setupInbox(t)
	a := decodeAttachment(t, upload(t, "季度 报告.pdf", []byte("%PDF-1.7\ncontent")))
	msg := map[string]interface{}{
		"cascadeId":   "c-uri",
		"text":        "看下PDF",
		"items":       []interface{}{map[string]interface{}{"text": "看下PDF"}},
		"attachments": []interface{}{map[string]interface{}{"id": a.ID}},
	}
	if _, err := applyAttachmentsToMessage(msg); err != nil {
		t.Fatalf("applyAttachmentsToMessage: %v", err)
	}
	media, _ := msg["media"].([]interface{})
	if len(media) != 1 {
		t.Fatalf("expected 1 media entry, got %v", msg["media"])
	}
	uri, _ := media[0].(map[string]interface{})["uri"].(string)
	if !strings.HasPrefix(uri, "file:///") {
		t.Fatalf("expected RFC 8089 file:/// URI, got %q", uri)
	}
	if got := canonicalMediaURIForDedup(uri); got != "staged:"+filepath.Base(a.Path) {
		t.Fatalf("canonicalMediaURIForDedup(%q) = %q, want %q", uri, got, "staged:"+filepath.Base(a.Path))
	}
	// Windows RFC 8089 URI normalization check (cross-platform).
	winURI := "file:///C:/Users/alice/Multigravity/Inbox/.tmp/media-deadbeef/0123456789abcdef-report.pdf"
	if got := canonicalMediaURIForDedup(winURI); got != "staged:0123456789abcdef-report.pdf" {
		t.Fatalf("canonicalMediaURIForDedup(windows) = %q, want staged:0123456789abcdef-report.pdf", got)
	}
	// cleanupStagedMediaPaths must decode percent-encoded URIs and remove the .tmp/media-* staging dir.
	stagedPath := uriToFilePath(uri)
	stageDir := filepath.Dir(stagedPath)
	if _, err := os.Stat(stagedPath); err != nil {
		t.Fatalf("expected staged file to exist at %s: %v", stagedPath, err)
	}
	cleanupStagedMediaPaths(msg)
	if _, err := os.Stat(stageDir); !os.IsNotExist(err) {
		t.Fatalf("expected cleanupStagedMediaPaths to remove %s, err=%v", stageDir, err)
	}
	if _, err := os.Stat(a.Path); err != nil {
		t.Fatalf("canonical Inbox file %s must remain intact: %v", a.Path, err)
	}
	_ = inbox
}

func TestAttachmentLifecycle_24hOrphanVs30dSentRetention(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmp)
	inbox := filepath.Join(tmp, "inbox")
	t.Setenv("MGY_INBOX_DIR", inbox)

	draftsMu.Lock()
	draftsLoaded = false
	draftsPath = ""
	draftsGlobalRev = 0
	draftsStore = make(map[string]*RoamingDraft)
	draftsMu.Unlock()

	sentAtt := decodeAttachment(t, upload(t, "sent.txt", []byte("sent payload")))
	orphanRecent := decodeAttachment(t, upload(t, "orphan_recent.txt", []byte("orphan recent payload")))
	orphanExpired := decodeAttachment(t, upload(t, "orphan_expired.txt", []byte("orphan expired payload")))
	abandonedOld := decodeAttachment(t, upload(t, "abandoned.txt", []byte("abandoned upload payload")))

	// Mark sentAtt as sent via applyAttachmentsToMessage
	_, err := applyAttachmentsToMessage(map[string]interface{}{
		"cascadeId":   "c-life",
		"text":        "hi",
		"attachments": []interface{}{map[string]interface{}{"id": sentAtt.ID}},
	})
	if err != nil {
		t.Fatalf("apply sent attachment: %v", err)
	}

	// Age sentAtt to 48 hours (past 24h orphan window, well within 30d sent TTL)
	t48h := time.Now().Add(-48 * time.Hour)
	_ = os.Chtimes(sentAtt.Path, t48h, t48h)
	// Age abandonedOld (never attached or sent) to 25 hours
	t25h := time.Now().Add(-25 * time.Hour)
	_ = os.Chtimes(abandonedOld.Path, t25h, t25h)

	// Mark orphanRecent as orphaned 12 hours ago, orphanExpired as orphaned 25 hours ago
	MarkAttachmentsOrphanedInInbox(inbox, []string{orphanRecent.ID}, time.Now().Add(-12*time.Hour))
	MarkAttachmentsOrphanedInInbox(inbox, []string{orphanExpired.ID}, time.Now().Add(-25*time.Hour))

	removed := CleanupInbox(inbox, 30*24*time.Hour)
	if removed != 2 {
		t.Fatalf("expected 2 expired orphans removed, got %d", removed)
	}
	if _, err := os.Stat(sentAtt.Path); err != nil {
		t.Errorf("sent attachment must survive 48h under 30d TTL: %v", err)
	}
	if _, err := os.Stat(orphanRecent.Path); err != nil {
		t.Errorf("orphan within 24h grace period must survive: %v", err)
	}
	if _, err := os.Stat(orphanExpired.Path); !os.IsNotExist(err) {
		t.Errorf("orphan older than 24h must be removed")
	}
	if _, err := os.Stat(abandonedOld.Path); !os.IsNotExist(err) {
		t.Errorf("abandoned unreferenced upload older than 24h must be removed")
	}

	// Aging sentAtt past 30 days removes it cleanly
	t31d := time.Now().Add(-31 * 24 * time.Hour)
	_ = os.Chtimes(sentAtt.Path, t31d, t31d)
	if removed2 := CleanupInbox(inbox, 30*24*time.Hour); removed2 != 1 {
		t.Fatalf("expected sent attachment past 30d removed, got %d", removed2)
	}
}

func TestCleanupInbox(t *testing.T) {
	inbox := setupInbox(t)
	a := decodeAttachment(t, upload(t, "old.txt", []byte("old")))
	b := decodeAttachment(t, upload(t, "new.txt", []byte("new")))
	old := time.Now().Add(-40 * 24 * time.Hour)
	if err := os.Chtimes(a.Path, old, old); err != nil {
		t.Fatal(err)
	}
	if n := CleanupInbox(inbox, 30*24*time.Hour); n != 1 {
		t.Fatalf("removed %d, want 1", n)
	}
	if _, err := os.Stat(a.Path); !os.IsNotExist(err) {
		t.Error("expired file should be gone")
	}
	if _, err := os.Stat(b.Path); err != nil {
		t.Error("fresh file must remain")
	}
}

func TestBuildTrajectoryMessages_NonImageMediaDoesNotBecomeImageURL(t *testing.T) {
	step := TrajectoryStep{
		Type: "CORTEX_STEP_TYPE_USER_INPUT",
		UserInput: &TrajectoryUserInput{
			UserResponse: "请分析这段录音",
			Media: []TrajectoryMediaItem{
				{
					URI:      "file:///path/to/record.m4a",
					MimeType: "audio/x-m4a",
				},
				{
					URI:      "https://example.com/photo.png",
					MimeType: "image/png",
				},
			},
		},
	}
	msgs, _ := buildTrajectoryMessages([]TrajectoryStep{step})
	if len(msgs) != 1 {
		t.Fatalf("expected 1 message, got %d", len(msgs))
	}
	msg := msgs[0]
	// ImageURLs must ONLY contain the image, NOT the m4a audio!
	if len(msg.ImageURLs) != 1 || msg.ImageURLs[0] != "https://example.com/photo.png" {
		t.Errorf("expected ImageURLs to only contain photo.png, got %+v", msg.ImageURLs)
	}
	// The text must contain the attachment block for record.m4a
	if !strings.Contains(msg.Text, attachmentHeader) || !strings.Contains(msg.Text, "record.m4a") {
		t.Errorf("expected Text to contain synthesized attachment block for record.m4a, got %q", msg.Text)
	}
}

func TestAttachmentUploadRelayVsDirectLimit(t *testing.T) {
	setupInbox(t)
	tmpData := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", tmpData)
	ResetFileTransferPrefsCache()
	t.Cleanup(ResetFileTransferPrefsCache)
	t.Setenv("MGY_MAX_UPLOAD_MB", "")

	if defaultInboxQuotaMB != 4096 {
		t.Fatalf("defaultInboxQuotaMB = %d, want 4096", defaultInboxQuotaMB)
	}
	if got := DirectAttachmentRouteMaxBytes(); got != 200*1024*1024 {
		t.Fatalf("DirectAttachmentRouteMaxBytes() = %d, want 200MB", got)
	}

	directReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", nil)
	if lim, capped := maxUploadBytesForRequest(directReq, "video"); lim != 200*1024*1024 || capped {
		t.Fatalf("direct video limit = (%d, %v), want (200MB, false)", lim, capped)
	}
	if lim, capped := maxUploadBytesForRequest(directReq, "archive"); lim != 200*1024*1024 || capped {
		t.Fatalf("direct archive (e.g. WeChat zip) limit = (%d, %v), want (200MB, false)", lim, capped)
	}

	relayReq := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", nil)
	relayReq = relayReq.WithContext(e2ee.WithRelayTransport(relayReq.Context()))
	if lim, capped := maxUploadBytesForRequest(relayReq, "video"); lim != 64*1024*1024 || !capped {
		t.Fatalf("relay video limit = (%d, %v), want (64MB, true)", lim, capped)
	}
	if lim, capped := maxUploadBytesForRequest(relayReq, "document"); lim != 64*1024*1024 || !capped {
		t.Fatalf("relay document limit = (%d, %v), want (64MB, true)", lim, capped)
	}

	// Declared Content-Length > 64MB on relay is rejected with relay-specific 413 message.
	overRelay := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", nil)
	overRelay = overRelay.WithContext(e2ee.WithRelayTransport(overRelay.Context()))
	overRelay.Header.Set("X-File-Name", "clip.mp4")
	overRelay.ContentLength = 65 * 1024 * 1024
	rec := httptest.NewRecorder()
	(&Proxy{}).HandleAttachmentUpload(rec, overRelay)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("relay 65MB status = %d, want 413", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "64MB") || !strings.Contains(rec.Body.String(), "200MB") {
		t.Fatalf("relay 413 body missing expected hint: %s", rec.Body.String())
	}

	// Raising FileTransferPrefs.MaxUploadMB to 1024MB dynamically lifts direct cap and route cap
	// while keeping Relay strictly capped at 64MB and reflecting 1024MB in the LAN hint.
	p := &Proxy{}
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(1024)}); err != nil {
		t.Fatalf("ApplyFileTransferPrefsPatch(1024): %v", err)
	}
	if got := DirectAttachmentRouteMaxBytes(); got != 1024*1024*1024 {
		t.Fatalf("DirectAttachmentRouteMaxBytes(1024) = %d, want 1024MB", got)
	}
	if lim, capped := maxUploadBytesForRequest(directReq, "archive"); lim != 1024*1024*1024 || capped {
		t.Fatalf("direct archive limit @1024MB = (%d, %v), want (1024MB, false)", lim, capped)
	}
	if lim, capped := maxUploadBytesForRequest(relayReq, "archive"); lim != 64*1024*1024 || !capped {
		t.Fatalf("relay archive limit @1024MB = (%d, %v), want (64MB, true)", lim, capped)
	}
	overRelay1024 := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", nil)
	overRelay1024 = overRelay1024.WithContext(e2ee.WithRelayTransport(overRelay1024.Context()))
	overRelay1024.Header.Set("X-File-Name", "wechat_chat.zip")
	overRelay1024.ContentLength = 80 * 1024 * 1024
	rec1024 := httptest.NewRecorder()
	p.HandleAttachmentUpload(rec1024, overRelay1024)
	if rec1024.Code != http.StatusRequestEntityTooLarge || !strings.Contains(rec1024.Body.String(), "64MB") || !strings.Contains(rec1024.Body.String(), "1024MB") {
		t.Fatalf("relay 80MB @1024MB got %d body=%s", rec1024.Code, rec1024.Body.String())
	}

	// Stricter user cap (32MB < 64MB) applies on both direct LAN and Relay without claiming relay-capped.
	if _, err := p.ApplyFileTransferPrefsPatch(FileTransferPrefsPatch{MaxUploadMB: intPtr(32)}); err != nil {
		t.Fatalf("ApplyFileTransferPrefsPatch(32): %v", err)
	}
	if lim, capped := maxUploadBytesForRequest(relayReq, "document"); lim != 32*1024*1024 || capped {
		t.Fatalf("relay document limit @32MB = (%d, %v), want (32MB, false)", lim, capped)
	}
}

func TestExceedsRelayRawDownloadLimit(t *testing.T) {
	const limit = 64 << 20
	const fileSize = 150 << 20

	if exceedsRelayRawDownloadLimit(32<<20, "", limit) {
		t.Error("32MB file should not exceed 64MB relay download limit")
	}
	if exceedsRelayRawDownloadLimit(limit, "bytes=0-1048575", limit) {
		t.Error("exact 64MB file with Range should be allowed")
	}
	if !exceedsRelayRawDownloadLimit(fileSize, "", limit) {
		t.Error("150MB full download without Range should exceed 64MB limit")
	}
	if !exceedsRelayRawDownloadLimit(fileSize, "bytes=0-", limit) {
		t.Error("open-ended Range bytes=0- on 150MB file should exceed 64MB limit")
	}
	if !exceedsRelayRawDownloadLimit(fileSize, "bytes=0-1048575", limit) {
		t.Error("150MB file must remain blocked on relay even with bounded Range header")
	}
	if !exceedsRelayRawDownloadLimit(fileSize, "bytes=-1048576", limit) {
		t.Error("150MB file must remain blocked on relay even with suffix Range header")
	}
}

func makeDistinctValidPNG(t *testing.T, seed byte) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: seed, G: 255 - seed, B: seed / 2, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	return buf.Bytes()
}

func TestAttachmentUploadAndHydrationNormalizeMislabeledImageMime(t *testing.T) {
	inbox := setupInbox(t)
	pngBytes := makeDistinctValidPNG(t, 42)

	// Upload real PNG bytes using a mislabeled .jpg filename (as older mobile clients did).
	att := decodeAttachment(t, upload(t, "draft_deadbeef.jpg", pngBytes))
	if att.Mime != "image/png" {
		t.Fatalf("HandleAttachmentUpload Mime = %q, want image/png", att.Mime)
	}

	// Hydrating from Inbox disk (where extension is still .jpg) must sniff magic bytes and emit image/png.
	msg := map[string]interface{}{
		"cascadeId":          "cid-mime-fix",
		"mediaAttachmentIds": []interface{}{att.ID},
	}
	changed, ids, err := hydrateMediaAttachmentIDs(msg, inbox, false)
	if err != nil || !changed || len(ids) != 1 {
		t.Fatalf("hydrateMediaAttachmentIDs: changed=%v ids=%v err=%v", changed, ids, err)
	}
	media, _ := msg["media"].([]interface{})
	if len(media) != 1 {
		t.Fatalf("expected 1 hydrated media item, got %d", len(media))
	}
	m0, _ := media[0].(map[string]interface{})
	if got := m0["mimeType"]; got != "image/png" {
		t.Fatalf("hydrated media[0].mimeType = %v, want image/png", got)
	}
}

func TestValidateAndNormalizeInlineMediaImagesFixesMislabeledMime(t *testing.T) {
	pngBytes := makeDistinctValidPNG(t, 99)
	rawMap := map[string]interface{}{
		"media": []interface{}{
			map[string]interface{}{
				"inlineData": base64.StdEncoding.EncodeToString(pngBytes),
				"mimeType":   "image/jpeg",
			},
		},
	}
	modified, err := validateAndNormalizeInlineMediaImages(rawMap)
	if err != nil {
		t.Fatalf("validateAndNormalizeInlineMediaImages err: %v", err)
	}
	if !modified {
		t.Fatalf("expected modified=true when PNG bytes were mislabeled image/jpeg")
	}
	m0 := rawMap["media"].([]interface{})[0].(map[string]interface{})
	if m0["mimeType"] != "image/png" {
		t.Fatalf("normalized mimeType = %v, want image/png", m0["mimeType"])
	}
}

func TestHydrateMediaAttachmentIDsAllowsUpTo24AndWrapsMissingError(t *testing.T) {
	inbox := setupInbox(t)
	var ids []interface{}
	for i := 0; i < 15; i++ {
		att := decodeAttachment(t, upload(t, fmt.Sprintf("shot_%02d.png", i), makeDistinctValidPNG(t, byte(i+1))))
		ids = append(ids, att.ID)
	}
	msg := map[string]interface{}{
		"cascadeId":          "cid-15-shots",
		"mediaAttachmentIds": ids,
	}
	changed, hydrated, err := hydrateMediaAttachmentIDs(msg, inbox, false)
	if err != nil || !changed || len(hydrated) != 15 {
		t.Fatalf("expected 15 screenshots to hydrate cleanly (aligned with 24 cap), got changed=%v len=%d err=%v", changed, len(hydrated), err)
	}

	missingMsg := map[string]interface{}{
		"cascadeId":          "cid-missing",
		"mediaAttachmentIds": []interface{}{"a3a8aa77a9cf88ae"},
	}
	_, _, missErr := hydrateMediaAttachmentIDs(missingMsg, inbox, false)
	if !errors.Is(missErr, ErrAttachmentNotFoundInInbox) {
		t.Fatalf("expected ErrAttachmentNotFoundInInbox, got %v", missErr)
	}
}
