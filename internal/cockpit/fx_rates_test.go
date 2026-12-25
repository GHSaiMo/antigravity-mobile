package cockpit

import (
	"bytes"
	"context"
	"io"
	"math"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
)

func TestParseFXRatesPayload_OpenERAndFrankfurter(t *testing.T) {
	openER := []byte(`{"result":"success","rates":{"USD":1,"CNY":7.12345,"JPY":151.789,"EUR":0.91234,"BAD":-3,"IGN":999}}`)
	parsed := ParseFXRatesPayload(openER)
	if parsed == nil {
		t.Fatal("expected parsed rates from open.er-api payload")
	}
	if parsed["USD"] != 1.0 {
		t.Fatalf("USD = %v, want 1.0", parsed["USD"])
	}
	if math.Abs(parsed["CNY"]-7.1235) > 1e-6 {
		t.Fatalf("CNY = %v, want 7.1235", parsed["CNY"])
	}
	if math.Abs(parsed["JPY"]-151.79) > 1e-6 {
		t.Fatalf("JPY = %v, want 151.79", parsed["JPY"])
	}
	if _, exists := parsed["IGN"]; exists {
		t.Fatalf("unexpected unsupported currency IGN in parsed map")
	}
	if _, exists := parsed["BAD"]; exists {
		t.Fatalf("unexpected negative rate BAD in parsed map")
	}

	conversionSchema := []byte(`{"conversion_rates":{"CNY":7.18,"KRW":1365.4}}`)
	parsed2 := ParseFXRatesPayload(conversionSchema)
	if parsed2 == nil || math.Abs(parsed2["CNY"]-7.18) > 1e-6 || math.Abs(parsed2["KRW"]-1365.4) > 1e-6 {
		t.Fatalf("unexpected conversion_rates parse: %+v", parsed2)
	}
}

func TestSyncDynamicFXRates_PersistsAndReloads(t *testing.T) {
	t.Setenv("MULTIGRAVITY_DATA_DIR", t.TempDir())
	t.Setenv("MGY_DISABLE_FX_SYNC", "1")
	ResetDynamicFXCache()
	t.Cleanup(ResetDynamicFXCache)

	// Before sync: built-in fallback rates are returned with all 16 supported currencies.
	fbRates, fbAt, fbSrc := SnapshotFXRates()
	if fbAt != 0 || fbSrc != "fallback" {
		t.Fatalf("expected fallback before sync, got at=%d src=%q", fbAt, fbSrc)
	}
	if len(fbRates) != len(SupportedFXCurrencies()) {
		t.Fatalf("expected %d fallback currencies, got %d", len(SupportedFXCurrencies()), len(fbRates))
	}

	origFetcher := dynamicFXFetcher
	dynamicFXFetcher = func(ctx context.Context) ([]byte, string, error) {
		return []byte(`{"rates":{"CNY":7.05,"JPY":149.5,"EUR":0.90}}`), "test-mock", nil
	}
	t.Cleanup(func() { dynamicFXFetcher = origFetcher })

	if err := SyncDynamicFXRates(context.Background()); err != nil {
		t.Fatalf("SyncDynamicFXRates failed: %v", err)
	}

	rates, updatedAt, src := SnapshotFXRates()
	if updatedAt <= 0 || src != "test-mock" {
		t.Fatalf("expected synced catalog, got updatedAt=%d src=%q", updatedAt, src)
	}
	if math.Abs(rates["CNY"]-7.05) > 1e-6 || math.Abs(rates["JPY"]-149.5) > 1e-6 {
		t.Fatalf("unexpected synced rates: %+v", rates)
	}
	// Missing currencies from partial upstream payload must still fall back cleanly.
	if rates["VND"] != builtInFallbackFXRates["VND"] {
		t.Fatalf("expected fallback VND=%v, got %v", builtInFallbackFXRates["VND"], rates["VND"])
	}

	// Reload from disk after resetting in-memory cache.
	ResetDynamicFXCache()
	reloaded, reloadedAt, reloadedSrc := SnapshotFXRates()
	if reloadedAt != updatedAt || reloadedSrc != "test-mock" || math.Abs(reloaded["CNY"]-7.05) > 1e-6 {
		t.Fatalf("disk reload mismatch: at=%d src=%q cny=%v", reloadedAt, reloadedSrc, reloaded["CNY"])
	}
	if math.Abs(ResolveCNYRate()-7.05) > 1e-6 {
		t.Fatalf("ResolveCNYRate() = %v, want 7.05", ResolveCNYRate())
	}
}

func TestSyncDynamicFXAndPricing_SkipsWriteWhenDataDirChangesMidFetch(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()
	t.Setenv("MULTIGRAVITY_DATA_DIR", dirA)
	ResetDynamicFXCache()
	ResetDynamicPricingCache()
	t.Cleanup(func() {
		ResetDynamicFXCache()
		ResetDynamicPricingCache()
	})

	origFXFetcher := dynamicFXFetcher
	dynamicFXFetcher = func(ctx context.Context) ([]byte, string, error) {
		// Simulate another test or runtime reconfiguration switching data dir while HTTP fetch is in flight.
		t.Setenv("MULTIGRAVITY_DATA_DIR", dirB)
		return []byte(`{"rates":{"CNY":7.11,"EUR":0.92}}`), "mid-switch", nil
	}
	t.Cleanup(func() { dynamicFXFetcher = origFXFetcher })

	if err := SyncDynamicFXRates(context.Background()); err != nil {
		t.Fatalf("SyncDynamicFXRates failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirB, dynamicFXFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected stale FX sync not to write into switched dirB, stat err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(dirA, dynamicFXFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected aborted FX sync not to write into dirA either, stat err=%v", err)
	}

	t.Setenv("MULTIGRAVITY_DATA_DIR", dirA)
	origPricingFetcher := dynamicPricingFetcher
	dynamicPricingFetcher = func(ctx context.Context) ([]byte, error) {
		t.Setenv("MULTIGRAVITY_DATA_DIR", dirB)
		return []byte(`{"google":{"models":{"gemini-4-neon":{"cost":{"input":1.2,"output":4.8,"cache_read":0.12}}}}}`), nil
	}
	t.Cleanup(func() { dynamicPricingFetcher = origPricingFetcher })

	if err := SyncDynamicPricingCatalog(context.Background()); err != nil {
		t.Fatalf("SyncDynamicPricingCatalog failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dirB, dynamicPricingFilename)); !os.IsNotExist(err) {
		t.Fatalf("expected stale pricing sync not to write into switched dirB, stat err=%v", err)
	}
}

type trackingReadCloser struct {
	r      *bytes.Reader
	read   int
	closed bool
}

func (t *trackingReadCloser) Read(p []byte) (int, error) {
	n, err := t.r.Read(p)
	t.read += n
	return n, err
}

func (t *trackingReadCloser) Close() error {
	t.closed = true
	return nil
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchFXURL_DrainsNon200Body(t *testing.T) {
	origClient := publicFXHTTPClient
	body := &trackingReadCloser{r: bytes.NewReader([]byte(`{"error":"rate limited"}`))}
	publicFXHTTPClient = &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Body:       body,
				Header:     make(http.Header),
			}, nil
		}),
	}
	t.Cleanup(func() { publicFXHTTPClient = origClient })

	_, err := fetchFXURL(context.Background(), "https://example.com/rates")
	if err != io.ErrUnexpectedEOF {
		t.Fatalf("fetchFXURL error = %v, want io.ErrUnexpectedEOF", err)
	}
	if !body.closed || body.read == 0 {
		t.Fatalf("expected non-200 response body to be drained and closed, read=%d closed=%v", body.read, body.closed)
	}
}

func TestIsNonPublicRedirectAddr_BlocksSIITAndNAT64(t *testing.T) {
	for _, ipStr := range []string{
		"64:ff9b::169.254.169.254",
		"64:ff9b:1::127.0.0.1",
		"::ffff:0:169.254.169.254",
		"::ffff:0:127.0.0.1",
	} {
		addr := netip.MustParseAddr(ipStr)
		if !isNonPublicRedirectAddr(addr) {
			t.Errorf("expected %s to be blocked as non-public", ipStr)
		}
	}
	if isNonPublicRedirectAddr(netip.MustParseAddr("1.1.1.1")) {
		t.Fatal("expected public IPv4 1.1.1.1 to be allowed")
	}
}
