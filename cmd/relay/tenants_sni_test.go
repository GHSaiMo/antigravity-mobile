package main

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"antigravity-mobile/internal/relay"
)

func writeTestSelfSignedCert(t *testing.T, dir, name string, serial int64, dnsNames ...string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     dnsNames,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatalf("marshal key: %v", err)
	}
	certPath := filepath.Join(dir, name+".crt")
	keyPath := filepath.Join(dir, name+".key")
	if err := os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatalf("write cert: %v", err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return certPath, keyPath
}

func certSerial(t *testing.T, c *tls.Certificate) int64 {
	t.Helper()
	if c == nil || len(c.Certificate) == 0 {
		t.Fatal("nil or empty certificate")
	}
	leaf, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatalf("parse leaf cert: %v", err)
	}
	return leaf.SerialNumber.Int64()
}

func TestLoadRelayTenantSpecs(t *testing.T) {
	dir := t.TempDir()
	raw := `[
		{
			"id": "modex",
			"service_name": "modex-relay",
			"token_prefix": "mdxr1",
			"upgrade_path": "/_modex_tunnel",
			"pool_max_header": "X-Modex-Relay-Pool-Max",
			"proxy_header": "X-Modex-Relay",
			"signing_secret": "sec-modex-1234567890",
			"control_hosts": ["ctl.hk1.modex.page"],
			"allowed_suffixes": [".hk1.modex.page"],
			"max_tunnels": 300,
			"tls_cert": "/tmp/modex.crt",
			"tls_key": "/tmp/modex.key"
		}
	]`
	fp := filepath.Join(dir, "tenants.json")
	if err := os.WriteFile(fp, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	tenants, tlsSpecs, err := loadRelayTenantSpecs(fp, "")
	if err != nil {
		t.Fatalf("loadRelayTenantSpecs file: %v", err)
	}
	if len(tenants) != 1 || tenants[0].ID != "modex" || tenants[0].TokenPrefix != "mdxr1" || !tenants[0].DisableOfflineHTML {
		t.Fatalf("unexpected tenants: %+v", tenants)
	}
	if len(tlsSpecs) != 1 || tlsSpecs[0].CertPath != "/tmp/modex.crt" {
		t.Fatalf("unexpected tlsSpecs: %+v", tlsSpecs)
	}

	// Reject setting both file and inline JSON
	if _, _, err := loadRelayTenantSpecs(fp, raw); err == nil {
		t.Fatal("expected error when both file and inline JSON are set")
	}

	// Wrapper object {"tenants": [...]} also works
	wrapped := `{"tenants":` + raw + `}`
	tenants2, _, err := loadRelayTenantSpecs("", wrapped)
	if err != nil || len(tenants2) != 1 {
		t.Fatalf("expected wrapper object parse to succeed, got len=%d err=%v", len(tenants2), err)
	}

	// Reject half-configured tenant TLS cert/key
	badTLS := `[{"id":"modex","signing_secret":"abc","control_hosts":["ctl.hk1.modex.page"],"allowed_suffixes":[".hk1.modex.page"],"tls_cert":"/tmp/only.crt"}]`
	if _, _, err := loadRelayTenantSpecs("", badTLS); err == nil {
		t.Fatal("expected error for half-configured tenant TLS")
	}

	// Reject push host colliding with tenant control host
	if err := validatePushTenantNoOverlap([]string{"ctl.hk1.modex.page"}, tenants); err == nil {
		t.Fatal("expected push/tenant control host collision error")
	}
}

func TestSNICertManagerRoutingAndHotReload(t *testing.T) {
	dir := t.TempDir()
	defCert, defKey := writeTestSelfSignedCert(t, dir, "mgy", 100, "*.hk4.multigravity.app", "hk4.multigravity.app")
	pushCert, pushKey := writeTestSelfSignedCert(t, dir, "push", 200, "push.multigravity.app")
	modexRootCert, modexRootKey := writeTestSelfSignedCert(t, dir, "modex-root", 300, "*.modex.page", "modex.page")
	modexSubCert, modexSubKey := writeTestSelfSignedCert(t, dir, "modex-sg1", 400, "*.sg1.modex.page", "sg1.modex.page")

	mgr, useTLS, err := newSNICertManager(defCert, defKey, []sniCertSpec{
		{
			Label:      "push",
			CertPath:   pushCert,
			KeyPath:    pushKey,
			ExactHosts: []string{"push.multigravity.app"},
		},
		{
			Label:      "tenant:modex-root",
			CertPath:   modexRootCert,
			KeyPath:    modexRootKey,
			ExactHosts: []string{"relay.modex.page", "modex.page"},
			Suffixes:   []string{".modex.page"},
		},
		{
			Label:      "tenant:modex-sg1",
			CertPath:   modexSubCert,
			KeyPath:    modexSubKey,
			ExactHosts: []string{"ctl.sg1.modex.page", "sg1.modex.page"},
			Suffixes:   []string{".sg1.modex.page"},
		},
	})
	if err != nil || !useTLS || mgr == nil {
		t.Fatalf("newSNICertManager failed: useTLS=%v err=%v", useTLS, err)
	}

	tlsCfg := mgr.TLSConfig()
	checkSerial := func(sni string, want int64) {
		t.Helper()
		c, err := tlsCfg.GetCertificate(&tls.ClientHelloInfo{ServerName: sni})
		if err != nil {
			t.Fatalf("GetCertificate(%q): %v", sni, err)
		}
		if got := certSerial(t, c); got != want {
			t.Fatalf("SNI %q selected serial %d, want %d", sni, got, want)
		}
	}

	checkSerial("ctl.hk4.multigravity.app", 100)
	checkSerial("", 100)
	checkSerial("push.multigravity.app", 200)
	checkSerial("relay.modex.page", 300)
	checkSerial("r-12345678.modex.page", 300)
	// Longest suffix (.sg1.modex.page) beats parent suffix (.modex.page)
	checkSerial("ctl.sg1.modex.page", 400)
	checkSerial("r-12345678.sg1.modex.page", 400)

	// Hot-reload after replacing modex-sg1 certificate on disk (simulates acme.sh + SIGHUP)
	writeTestSelfSignedCert(t, dir, "modex-sg1", 401, "*.sg1.modex.page", "sg1.modex.page")
	if err := mgr.Reload(); err != nil {
		t.Fatalf("Reload after cert renewal failed: %v", err)
	}
	checkSerial("r-12345678.sg1.modex.page", 401)

	// Corrupt cert on disk: Reload must fail while preserving the previous live cert store
	if err := os.WriteFile(modexSubCert, []byte("not-a-valid-pem"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Reload(); err == nil {
		t.Fatal("expected Reload to fail on corrupted cert file")
	}
	checkSerial("r-12345678.sg1.modex.page", 401)
}

func TestRunTokenCmd_CustomPrefixForModex(t *testing.T) {
	secret := "modex-byo-test-secret-0123456789"
	var stdout, stderr bytes.Buffer
	err := runTokenCmd([]string{
		"--domain", "r-abcd1234.hk1.modex.page",
		"--secret", secret,
		"--prefix", "mdxr1",
		"--endpoint", "wss://ctl.hk1.modex.page/_modex_tunnel",
		"--region", "ap",
		"--json",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("runTokenCmd --prefix mdxr1 failed: %v", err)
	}
	var parsed struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !strings.HasPrefix(parsed.Token, "mdxr1.") {
		t.Fatalf("expected mdxr1 token, got %q", parsed.Token)
	}
	if _, err := relay.VerifyTokenWithPrefixAny("mdxr1", secret, nil, parsed.Token, time.Now(), 0); err != nil {
		t.Fatalf("VerifyTokenWithPrefixAny(mdxr1) failed: %v", err)
	}
	if _, err := relay.VerifyToken(secret, parsed.Token, time.Now(), 0); err == nil {
		t.Fatal("default mgyr1 verifier must reject mdxr1 token")
	}
}
