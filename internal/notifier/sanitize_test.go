package notifier

import (
	"strings"
	"testing"
)

func TestSanitizePushText_Wave2SecretPatterns(t *testing.T) {
	tests := []struct {
		name           string
		input          string
		mustNotContain []string
		mustContain    []string
	}{
		{
			name:           "quoted and spaced key-value assignments",
			input:          `api_key = "my super secret key" password: 'another secret pass'`,
			mustNotContain: []string{"my super secret key", "another secret pass"},
			mustContain:    []string{"api_key = ***", "password: ***"},
		},
		{
			name:           "JSON quoted token and secret fields",
			input:          `{"token": "tok_json_secret_999", "client_secret": "cs_abc def", "ok": true}`,
			mustNotContain: []string{"tok_json_secret_999", "cs_abc def"},
			mustContain:    []string{`"token": ***`, `"client_secret": ***`, `"ok": true`},
		},
		{
			name:           "YAML colon secret_key and auth_token",
			input:          "secret_key: yaml_secret_value_123\nauth_token: yaml_tok_456",
			mustNotContain: []string{"yaml_secret_value_123", "yaml_tok_456"},
			mustContain:    []string{"secret_key: ***", "auth_token: ***"},
		},
		{
			name:           "CLI quoted flag with spaces",
			input:          `deploy --api-key "live secret value" --password 'my pass 123'`,
			mustNotContain: []string{"live secret value", "my pass 123"},
			mustContain:    []string{"--api-key ***", "--password ***"},
		},
		{
			name:           "Stripe live and test keys",
			input:          `stripe sk_live_51AbCdEfGhIjKlMnOp sk_test_99ZzYyXxWwVvUuTt pk_live_1234567890abcdef`,
			mustNotContain: []string{"51AbCdEfGhIjKlMnOp", "99ZzYyXxWwVvUuTt", "1234567890abcdef"},
			mustContain:    []string{"sk_live_***", "sk_test_***", "pk_live_***"},
		},
		{
			name:           "GitHub fine-grained PAT and classic tokens",
			input:          `tokens github_pat_11ABCDEF1234567890_xyz ghp_1234567890abcdef gho_1234567890abcdef ghu_1234567890abcdef ghs_1234567890abcdef`,
			mustNotContain: []string{"11ABCDEF1234567890_xyz", "1234567890abcdef"},
			mustContain:    []string{"github_pat_***", "gh_***"},
		},
		{
			name:           "AWS AKIA and ASIA access keys",
			input:          `aws AKIAIOSFODNN7EXAMPLE and temp ASIAIOSFODNN7EXAMPLE`,
			mustNotContain: []string{"AKIAIOSFODNN7EXAMPLE", "ASIAIOSFODNN7EXAMPLE"},
			mustContain:    []string{"AKIA***", "ASIA***"},
		},
		{
			name:           "Slack xox tokens",
			input:          `slack xoxb-1234567890-abcdef1234 xoxp-9876543210-fedcba xoxa-2-1234567890-xyz xoxr-1234567890-abc xoxs-1234567890-def`,
			mustNotContain: []string{"1234567890", "abcdef1234", "9876543210", "fedcba"},
			mustContain:    []string{"xox-***"},
		},
		{
			name: "full PEM private key block",
			input: "Loading key:\n-----BEGIN RSA PRIVATE KEY-----\n" +
				"MIIEowIBAAKCAQEA1234567890abcdef\n" +
				"-----END RSA PRIVATE KEY-----\ndone",
			mustNotContain: []string{"BEGIN RSA PRIVATE KEY", "MIIEowIBAAKCAQEA1234567890abcdef", "END RSA PRIVATE KEY"},
			mustContain:    []string{"Loading key:", "[PRIVATE KEY REDACTED]", "done"},
		},
		{
			name:           "truncated PEM private key header",
			input:          "-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAA=",
			mustNotContain: []string{"BEGIN OPENSSH PRIVATE KEY", "b3BlbnNzaC1rZXktdjEAAAAABG5vbmUAAAA="},
			mustContain:    []string{"[PRIVATE KEY REDACTED]"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := SanitizePushText(tc.input)
			for _, secret := range tc.mustNotContain {
				if strings.Contains(got, secret) {
					t.Errorf("SanitizePushText leaked %q in %q", secret, got)
				}
			}
			for _, want := range tc.mustContain {
				if !strings.Contains(got, want) {
					t.Errorf("SanitizePushText missing expected marker %q in %q", want, got)
				}
			}
		})
	}
}

func TestSanitizePushText_DoesNotOverRedactNormalText(t *testing.T) {
	benignCases := []string{
		"正在运行单元测试 go test -v ./internal/notifier/...",
		"Finished refactoring auth_token.go and secret_key_helper.ts",
		"Context usage: max_tokens: 4096, input_tokens = 128000",
		"git commit -m \"feat: tighten push sanitization\" --no-verify",
		"Edit /Users/alice/projects/app/config.yaml (line 42)",
		`{"status": "ok", "count": 12, "file": "internal/auth/store.go"}`,
		`{"password": ""}`,
	}
	for _, s := range benignCases {
		if got := SanitizePushText(s); got != s {
			t.Errorf("benign input was altered:\n got: %q\nwant: %q", got, s)
		}
	}
}
