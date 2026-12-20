package logx

import (
	"strings"
	"testing"
)

func TestSanitizeDiagnosticLine_RedactsGuestAndHubTokens(t *testing.T) {
	secrets := []string{
		"mgyg_a1b2c3d4e5f6g7h8i9j0",
		"mgygt_0123456789abcdef0123456789abcdef",
		"mgy_node_0123456789abcdef01234567",
		"mgy_hub_fedcba9876543210fedcba98",
		"sharefragsecret123456",
	}

	lines := []string{
		"guest auth rejected for mgyg_a1b2c3d4e5f6g7h8i9j0 from 1.2.3.4",
		"ws reconnect used mgygt_0123456789abcdef0123456789abcdef",
		"hub node probe failed mgy_node_0123456789abcdef01234567",
		"join command printed mgy_hub_fedcba9876543210fedcba98",
		"share link https://demo.multigravity.app/share#g=sharefragsecret123456&v=1",
	}

	for i, line := range lines {
		got := SanitizeDiagnosticLine(line)
		if strings.Contains(got, secrets[i]) {
			t.Errorf("line %d leaked secret %q in sanitized output %q", i, secrets[i], got)
		}
		if !strings.Contains(got, "<redacted>") {
			t.Errorf("line %d did not include <redacted> placeholder: %q", i, got)
		}
	}
}
