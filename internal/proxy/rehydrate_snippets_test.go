package proxy

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func runTempGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_TERMINAL_PROMPT=0",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, string(out))
	}
}

func TestReadSafeTextSnippet_HeadTailAndUTF8(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()

	// 1. Small file fits verbatim without omission marker.
	smallPath := filepath.Join(dir, "small.go")
	smallContent := "package demo\nfunc Small() {}\n"
	if err := os.WriteFile(smallPath, []byte(smallContent), 0600); err != nil {
		t.Fatal(err)
	}
	if got := readSafeTextSnippet(smallPath, rehydrateMaxSnippetBytes); got != smallContent {
		t.Fatalf("small file mismatch: got %q want %q", got, smallContent)
	}

	// 2. Large file preserves both head and tail (including edits at the end) and redacts secrets in tail.
	var sb strings.Builder
	sb.WriteString("package demo\n// HEAD_MARKER_ALPHA\n")
	for i := 0; i < 400; i++ {
		sb.WriteString(fmt.Sprintf("func middlePlaceholder%03d() { _ = \"padding-content-line-%03d\" }\n", i, i))
	}
	sb.WriteString("// TAIL_MARKER_OMEGA api_key=supersecretvalue9999\n")
	largePath := filepath.Join(dir, "large.go")
	if err := os.WriteFile(largePath, []byte(sb.String()), 0600); err != nil {
		t.Fatal(err)
	}

	got := readSafeTextSnippet(largePath, rehydrateMaxSnippetBytes)
	if !strings.Contains(got, "HEAD_MARKER_ALPHA") {
		t.Fatalf("expected head marker in snippet")
	}
	if !strings.Contains(got, "TAIL_MARKER_OMEGA") {
		t.Fatalf("expected tail marker in snippet, got tail:\n%s", got[max(0, len(got)-200):])
	}
	if !strings.Contains(got, "bytes omitted") {
		t.Fatalf("expected omission marker in large snippet")
	}
	if strings.Contains(got, "supersecretvalue9999") {
		t.Fatalf("tail secret was not redacted")
	}
	if len(got) > rehydrateMaxSnippetBytes+64 {
		t.Fatalf("snippet unexpectedly exceeded budget: %d", len(got))
	}

	// 3. Multi-byte CJK file must never produce U+FFFD replacement runes on slice boundaries.
	var cjk strings.Builder
	for i := 0; i < 600; i++ {
		cjk.WriteString("这是一段用于验证多字节中文字符安全截断的测试文本🎉")
		if i%5 == 4 {
			cjk.WriteByte('\n')
		}
	}
	cjkPath := filepath.Join(dir, "cjk.md")
	if err := os.WriteFile(cjkPath, []byte(cjk.String()), 0600); err != nil {
		t.Fatal(err)
	}
	cjkGot := readSafeTextSnippet(cjkPath, rehydrateMaxSnippetBytes)
	if !utf8.ValidString(cjkGot) || strings.ContainsRune(cjkGot, '\ufffd') {
		t.Fatalf("CJK head+tail snippet contains invalid UTF-8 or replacement rune")
	}
	cjkTight := readSafeTextSnippet(cjkPath, 100)
	if !utf8.ValidString(cjkTight) || strings.ContainsRune(cjkTight, '\ufffd') {
		t.Fatalf("CJK tight snippet contains invalid UTF-8 or replacement rune")
	}
	// Continuous no-newline CJK+emoji stream sliced across every byte phase of 3- and 4-byte runes.
	noNLPath := filepath.Join(dir, "cjk_nonl.txt")
	if err := os.WriteFile(noNLPath, []byte(strings.Repeat("中文🎉", 1000)), 0600); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int{97, 98, 99, 100, 101, 102, 103, 5500, 5501, 5502, 5503} {
		s := readSafeTextSnippet(noNLPath, limit)
		if !utf8.ValidString(s) || strings.ContainsRune(s, '\ufffd') {
			t.Fatalf("no-newline CJK snippet at limit %d produced invalid UTF-8 or U+FFFD", limit)
		}
	}

	// 4. Binary file with NUL byte hidden in the tail must be rejected.
	binBuf := append([]byte(strings.Repeat("a", 8000)), 0x00, 'b', 'c')
	binPath := filepath.Join(dir, "tail_binary.dat")
	if err := os.WriteFile(binPath, binBuf, 0600); err != nil {
		t.Fatal(err)
	}
	if gotBin := readSafeTextSnippet(binPath, rehydrateMaxSnippetBytes); gotBin != "" {
		t.Fatalf("expected binary file with NUL in tail to be rejected, got %d bytes", len(gotBin))
	}
}

func TestReadSafeModifiedFileSnippet_GitDiffMiddleEditsAndRedaction(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	t.Setenv("HOME", t.TempDir())
	repo := t.TempDir()
	runTempGit(t, repo, "init")

	makeFile := func(middleLine string) string {
		var sb strings.Builder
		sb.WriteString("package engine\n// FILE_TOP_OVERVIEW\n")
		for i := 0; i < 250; i++ {
			if i == 125 {
				sb.WriteString(middleLine + "\n")
			} else {
				sb.WriteString(fmt.Sprintf("func line%03d() int { return %d }\n", i, i))
			}
		}
		sb.WriteString("// FILE_BOTTOM_SENTINEL\n")
		return sb.String()
	}

	target := filepath.Join(repo, "engine.go")
	if err := os.WriteFile(target, []byte(makeFile("func targetFn() int { return 1 }")), 0600); err != nil {
		t.Fatal(err)
	}
	// Also verify dash-prefixed filenames cannot be parsed as git flags.
	dashTarget := filepath.Join(repo, "-dashfile.go")
	if err := os.WriteFile(dashTarget, []byte(makeFile("func dashFn() int { return 1 }")), 0600); err != nil {
		t.Fatal(err)
	}
	runTempGit(t, repo, "add", ".")
	runTempGit(t, repo, "commit", "-m", "initial")

	// Clean committed file falls back to head + tail (no git diff).
	deadline := time.Now().Add(5 * time.Second)
	cleanGot := readSafeModifiedFileSnippet(target, rehydrateMaxSnippetBytes, deadline)
	if !strings.Contains(cleanGot, "FILE_TOP_OVERVIEW") || !strings.Contains(cleanGot, "FILE_BOTTOM_SENTINEL") {
		t.Fatalf("clean committed file should fall back to head+tail")
	}
	if strings.Contains(cleanGot, "active git diff follows") {
		t.Fatalf("clean committed file should not include diff banner")
	}

	// Unstaged middle-of-file edit + embedded secret.
	edited := makeFile("func targetFn() int { _ = \"sk-live1234567890abcdef12345\"; return 42 } // MIDDLE_FIX_MARKER")
	if err := os.WriteFile(target, []byte(edited), 0600); err != nil {
		t.Fatal(err)
	}
	diffGot := readSafeModifiedFileSnippet(target, rehydrateMaxSnippetBytes, deadline)
	if !strings.Contains(diffGot, "FILE_TOP_OVERVIEW") {
		t.Fatalf("expected file header overview alongside diff")
	}
	if !strings.Contains(diffGot, "active git diff follows") || !strings.Contains(diffGot, "MIDDLE_FIX_MARKER") {
		t.Fatalf("expected middle edit diff hunk, got:\n%s", diffGot)
	}
	if strings.Contains(diffGot, "sk-live1234567890abcdef12345") {
		t.Fatalf("secret inside git diff hunk was not redacted")
	}
	if len(diffGot) > rehydrateMaxSnippetBytes {
		t.Fatalf("modified file snippet exceeded budget: got %d > %d", len(diffGot), rehydrateMaxSnippetBytes)
	}

	// Staged middle-of-file edit is also captured via `git diff HEAD`.
	runTempGit(t, repo, "add", "engine.go")
	stagedGot := readSafeModifiedFileSnippet(target, rehydrateMaxSnippetBytes, deadline)
	if !strings.Contains(stagedGot, "MIDDLE_FIX_MARKER") {
		t.Fatalf("expected staged edit diff hunk in snippet")
	}

	// Dash-prefixed file handled safely via `--`.
	if err := os.WriteFile(dashTarget, []byte(makeFile("func dashFn() int { return 99 } // DASH_EDIT_MARKER")), 0600); err != nil {
		t.Fatal(err)
	}
	dashGot := readSafeModifiedFileSnippet(dashTarget, rehydrateMaxSnippetBytes, deadline)
	if !strings.Contains(dashGot, "DASH_EDIT_MARKER") {
		t.Fatalf("expected dash-prefixed filename diff hunk")
	}

	// Expired deadline skips git subprocess and safely falls back to head+tail.
	expiredGot := readSafeModifiedFileSnippet(target, rehydrateMaxSnippetBytes, time.Now().Add(-time.Second))
	if strings.Contains(expiredGot, "active git diff follows") {
		t.Fatalf("expired deadline should skip git diff")
	}
	if !strings.Contains(expiredGot, "FILE_TOP_OVERVIEW") || !strings.Contains(expiredGot, "FILE_BOTTOM_SENTINEL") {
		t.Fatalf("expired deadline should fall back to head+tail")
	}
}
