package logx

import (
	"strings"
	"testing"
)

func TestSanitizeDiagnosticLine_RedactsE2EEAndSidecarSecrets(t *testing.T) {
	line := `debug agy_sidecar_st=sc_secret_12345 e2ee_key_b64=AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA= e2ee_salt=deadbeef private_b64=BBBBBBBBBBBBBBBBBBBB`
	got := SanitizeDiagnosticLine(line)
	for _, secret := range []string{"sc_secret_12345", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=", "deadbeef", "BBBBBBBBBBBBBBBBBBBB"} {
		if strings.Contains(got, secret) {
			t.Fatalf("SanitizeDiagnosticLine leaked %q in %q", secret, got)
		}
	}
}
