package inspector

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuditWave4_VerifyPortDoesNotFollowRedirectsOrLeakCSRF(t *testing.T) {
	var leakedCSRF atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-codeium-csrf-token") != "" {
			leakedCSRF.Store(true)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{}`))
	}))
	defer target.Close()

	redirector := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/steal", http.StatusTemporaryRedirect)
	}))
	defer redirector.Close()

	u, err := url.Parse(redirector.URL)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatal(err)
	}

	insp := NewInspector(5 * time.Second)
	if insp.verifyPort(port, "super-secret-csrf-token") {
		t.Fatal("verifyPort followed 307 redirect and accepted spoofed 200 OK")
	}
	if leakedCSRF.Load() {
		t.Fatal("verifyPort leaked x-codeium-csrf-token across HTTP redirect")
	}
}
