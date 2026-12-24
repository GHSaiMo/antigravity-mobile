//go:build !windows

package proxy

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestOpenRegularNoFollowWithValidator_UnixRejectsSymlinkAndMismatch(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(secretPath, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	safePath := filepath.Join(dir, "readme.txt")
	if err := os.WriteFile(safePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(dir, "link.txt")
	if err := os.Symlink(safePath, linkPath); err != nil {
		t.Fatal(err)
	}

	// Direct symlink leaf must fail.
	if f, err := openRegularNoFollowWithValidator(linkPath, func(string) bool { return true }); err == nil {
		_ = f.Close()
		t.Fatalf("expected symlink leaf to fail openRegularNoFollowWithValidator")
	}

	// Parent symlink pointing to restricted target must be resolved and rejected by validator.
	parentLink := filepath.Join(dir, "alias_dir")
	if err := os.Symlink(dir, parentLink); err != nil {
		t.Fatal(err)
	}
	if f, err := openRegularNoFollowWithValidator(filepath.Join(parentLink, "id_ed25519"), func(resolved string) bool {
		return filepath.Base(resolved) != "id_ed25519"
	}); err == nil {
		_ = f.Close()
		t.Fatalf("expected parent-symlinked restricted file to be rejected")
	}

	// Safe regular file passes and validator receives the real resolved path.
	var validatedPath string
	f, err := openRegularNoFollowWithValidator(safePath, func(resolved string) bool {
		validatedPath = resolved
		return true
	})
	if err != nil {
		t.Fatalf("expected safe file to open, got %v", err)
	}
	_ = f.Close()
	expectedReal, _ := filepath.EvalSymlinks(safePath)
	if validatedPath != expectedReal {
		t.Fatalf("validator got %q, want resolved %q", validatedPath, expectedReal)
	}
}

func TestFindGitRepoRootFast_DoesNotFollowSymlinkOrReadOversizedDotGit(t *testing.T) {
	invalidateGitRepoRootFastCache()

	outside := t.TempDir()
	fakeGitDir := filepath.Join(outside, "realgit")
	if err := os.MkdirAll(fakeGitDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fakeGitDir, "HEAD"), []byte("ref: refs/heads/leaked\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. Symlinked .git must not be followed.
	repo1 := t.TempDir()
	if err := os.Symlink(fakeGitDir, filepath.Join(repo1, ".git")); err != nil {
		t.Fatal(err)
	}
	if root, branch := findGitRepoRootFast(repo1); root != "" || branch != "" {
		t.Fatalf("symlinked .git returned root=%q branch=%q, want empty", root, branch)
	}

	// 2. Symlinked .git/HEAD must not be followed.
	repo2 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo2, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(fakeGitDir, "HEAD"), filepath.Join(repo2, ".git", "HEAD")); err != nil {
		t.Fatal(err)
	}
	if _, branch := findGitRepoRootFast(repo2); branch != "" {
		t.Fatalf("symlinked .git/HEAD leaked branch=%q, want empty", branch)
	}

	// 3. Oversized .git/HEAD (>4KB) must not be read.
	repo3 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo3, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	big := append([]byte("ref: refs/heads/big\n"), bytes.Repeat([]byte("A"), 8192)...)
	if err := os.WriteFile(filepath.Join(repo3, ".git", "HEAD"), big, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, branch := findGitRepoRootFast(repo3); branch != "" {
		t.Fatalf("oversized .git/HEAD returned branch=%q, want empty", branch)
	}
}

func TestHandleAutomationCreate_RejectsSymlinkSidecarTargetAndUsesPrivatePerms(t *testing.T) {
	home := testutil.TempHome(t)
	outside := t.TempDir()
	sidecarsDir := filepath.Join(home, ".gemini", "config", "sidecars")
	if err := os.MkdirAll(sidecarsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	// Plant a symlink at sidecars/schedule-escape -> outside
	if err := os.Symlink(outside, filepath.Join(sidecarsDir, "schedule-escape")); err != nil {
		t.Fatal(err)
	}

	p := NewProxy(&stubDiscoverer{})
	body := `{"id":"schedule-escape","name":"Escape","cron":"0 9 * * *","prompt":"secret prompt"}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/gateway/automations/create", strings.NewReader(body))
	p.HandleAutomationCreateDelete(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("create into symlinked sidecar dir status = %d, want 403 (body=%s)", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(outside, "sidecar.json")); !os.IsNotExist(err) {
		t.Fatalf("sidecar.json must NOT be written outside sidecarsDir via symlink")
	}

	// Legitimate create succeeds with 0600 file permissions.
	legitBody := `{"id":"schedule-ok","name":"OK","cron":"0 9 * * *","prompt":"daily check"}`
	recOK := httptest.NewRecorder()
	reqOK := httptest.NewRequest(http.MethodPost, "/gateway/automations/create", strings.NewReader(legitBody))
	p.HandleAutomationCreateDelete(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("legit create status = %d, want 200 (body=%s)", recOK.Code, recOK.Body.String())
	}
	fi, err := os.Stat(filepath.Join(sidecarsDir, "schedule-ok", "sidecar.json"))
	if err != nil {
		t.Fatalf("stat created sidecar.json: %v", err)
	}
	if perm := fi.Mode().Perm(); perm&0o077 != 0 {
		t.Fatalf("created sidecar.json perm = %04o, want private (no group/other bits)", perm)
	}
}

func TestSendUserCascadeMessage_RemarshalsNormalizedRawScopeItems(t *testing.T) {
	home := testutil.TempHome(t)
	wsDir := filepath.Join(home, "proj")
	if err := os.MkdirAll(wsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	realFile := filepath.Join(wsDir, "notes.md")
	if err := os.WriteFile(realFile, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	linkFile := filepath.Join(wsDir, "alias.md")
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Fatal(err)
	}

	var capturedBody atomic.Value
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(r.Body)
			capturedBody.Store(buf.String())
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{}`))
	}))
	defer upstream.Close()
	u, _ := url.Parse(upstream.URL)
	port, _ := strconv.Atoi(u.Port())

	p := NewProxy(&stubDiscoverer{info: &inspector.InstanceInfo{
		PID:          4109,
		Port:         port,
		CSRFToken:    "tok",
		DiscoveredAt: time.Now(),
		IsHealthy:    true,
	}})
	p.SetTestUpstream(port, "tok")

	payload := `{"cascadeId":"13946c39-a613-47d0-8a8c-201a3c7b001f","items":[{"item":{"file":{"absoluteUri":"file://` + linkFile + `"}}}]}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", strings.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	p.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	forwarded, _ := capturedBody.Load().(string)
	resolvedReal, _ := filepath.EvalSymlinks(realFile)
	if !strings.Contains(forwarded, resolvedReal) || strings.Contains(forwarded, "alias.md") {
		t.Fatalf("expected forwarded SendUserCascadeMessage to carry canonicalized path %q without alias.md, got %s", resolvedReal, forwarded)
	}
}
