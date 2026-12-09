package tunnel

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRegisterOrFetchTunnelRejectsCrossOriginRedirect(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	otherSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("SECURITY VIOLATION: cross-origin redirect target was contacted!")
		w.WriteHeader(http.StatusOK)
	}))
	defer otherSrv.Close()

	workerSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, otherSrv.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer workerSrv.Close()

	_, err := RegisterOrFetchTunnelWithOptions(context.Background(), workerSrv.URL, "secret-invite-code", RegisterOptions{
		SkipCache: true,
	})
	if err == nil {
		t.Fatalf("expected cross-origin redirect to be rejected")
	}
	if !strings.Contains(err.Error(), "cross-origin redirect") {
		t.Fatalf("expected cross-origin redirect error, got: %v", err)
	}
}
