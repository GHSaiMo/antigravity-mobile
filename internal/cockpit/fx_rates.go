package cockpit

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

type dynamicFXCatalog struct {
	UpdatedAt int64              `json:"updated_at"`
	Source    string             `json:"source"`
	Rates     map[string]float64 `json:"rates"`
}

const (
	primaryFXRatesURL    = "https://open.er-api.com/v6/latest/USD"
	fallbackFXRatesURL   = "https://api.frankfurter.app/latest?from=USD"
	dynamicFXCacheTTL    = 24 * time.Hour
	dynamicFXRetryCool   = 10 * time.Minute
	dynamicFXFilename    = "fx_rates_cache.json"
	dynamicFXHTTPTimeout = 10 * time.Second
)

var supportedFXCurrencyOrder = []string{
	"USD", "CNY", "JPY", "EUR", "HKD", "TWD", "KRW", "GBP",
	"SGD", "THB", "VND", "TRY", "BRL", "IDR", "RUB", "CAD",
}

// builtInFallbackFXRates provides offline / first-boot USD reference exchange rates
// covering all 14 Multigravity UI languages plus major global currencies.
var builtInFallbackFXRates = map[string]float64{
	"USD": 1.0,
	"CNY": 7.25,
	"JPY": 154.0,
	"EUR": 0.92,
	"HKD": 7.78,
	"TWD": 32.5,
	"KRW": 1380.0,
	"GBP": 0.79,
	"SGD": 1.34,
	"THB": 34.5,
	"VND": 25400.0,
	"TRY": 35.0,
	"BRL": 5.80,
	"IDR": 16200.0,
	"RUB": 92.0,
	"CAD": 1.39,
}

var (
	fxMu               sync.RWMutex
	dynamicFXLoaded    bool
	dynamicFXCachePath string
	dynamicFXData      *dynamicFXCatalog
	dynamicFXLastTry   time.Time
	dynamicFXSyncing   bool
	dynamicFXFetcher   = defaultFetchFXRatesJSON
)

// SupportedFXCurrencies returns the ordered list of supported display currency codes.
func SupportedFXCurrencies() []string {
	out := make([]string, len(supportedFXCurrencyOrder))
	copy(out, supportedFXCurrencyOrder)
	return out
}

// IsSupportedFXCurrency reports whether code is a supported 3-letter ISO currency code.
func IsSupportedFXCurrency(code string) bool {
	_, ok := builtInFallbackFXRates[strings.ToUpper(strings.TrimSpace(code))]
	return ok
}

func fxCacheFilePath() string {
	dir := strings.TrimSpace(config.GetDataDir())
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, dynamicFXFilename)
}

// ResetDynamicFXCache clears in-memory dynamic FX state (used by tests).
func ResetDynamicFXCache() {
	fxMu.Lock()
	dynamicFXLoaded = false
	dynamicFXCachePath = ""
	dynamicFXData = nil
	dynamicFXLastTry = time.Time{}
	dynamicFXSyncing = false
	fxMu.Unlock()
}

func ensureDynamicFXLoadedLocked() {
	wantPath := fxCacheFilePath()
	if dynamicFXLoaded && dynamicFXCachePath == wantPath {
		return
	}
	dynamicFXLoaded = true
	dynamicFXCachePath = wantPath
	dynamicFXData = nil
	if wantPath == "" {
		return
	}
	raw, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var cat dynamicFXCatalog
	if err := json.Unmarshal(raw, &cat); err != nil || len(cat.Rates) == 0 {
		return
	}
	dynamicFXData = &cat
}

func fetchFXURL(ctx context.Context, targetURL string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Multigravity-Gateway/fx-sync")
	client := &http.Client{Timeout: dynamicFXHTTPTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, io.ErrUnexpectedEOF
	}
	return io.ReadAll(io.LimitReader(resp.Body, 2<<20))
}

func defaultFetchFXRatesJSON(ctx context.Context) ([]byte, string, error) {
	raw, err := fetchFXURL(ctx, primaryFXRatesURL)
	if err == nil && len(ParseFXRatesPayload(raw)) > 1 {
		return raw, "open.er-api.com", nil
	}
	raw2, err2 := fetchFXURL(ctx, fallbackFXRatesURL)
	if err2 == nil && len(ParseFXRatesPayload(raw2)) > 1 {
		return raw2, "frankfurter.app", nil
	}
	if err != nil {
		return nil, "", err
	}
	return nil, "", err2
}

// ParseFXRatesPayload extracts supported USD-based currency rates from open.er-api.com or frankfurter.app JSON.
func ParseFXRatesPayload(raw []byte) map[string]float64 {
	var payload struct {
		Rates           map[string]float64 `json:"rates"`
		ConversionRates map[string]float64 `json:"conversion_rates"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil
	}
	src := payload.Rates
	if len(src) == 0 {
		src = payload.ConversionRates
	}
	if len(src) == 0 {
		return nil
	}
	out := make(map[string]float64, len(supportedFXCurrencyOrder))
	out["USD"] = 1.0
	for _, code := range supportedFXCurrencyOrder {
		if code == "USD" {
			continue
		}
		v, ok := src[code]
		if !ok || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > 1e7 {
			continue
		}
		out[code] = roundFXRate(v)
	}
	if len(out) <= 1 {
		return nil
	}
	return out
}

func roundFXRate(v float64) float64 {
	if v >= 100 {
		return math.Round(v*100) / 100
	}
	return math.Round(v*10000) / 10000
}

// SyncDynamicFXRates fetches and persists the latest USD-based FX rates.
func SyncDynamicFXRates(ctx context.Context) error {
	fxMu.RLock()
	fetcher := dynamicFXFetcher
	fxMu.RUnlock()
	if fetcher == nil {
		return nil
	}
	raw, source, err := fetcher(ctx)
	if err != nil {
		return err
	}
	rates := ParseFXRatesPayload(raw)
	if len(rates) <= 1 {
		return nil
	}
	if strings.TrimSpace(source) == "" {
		source = "live"
	}
	cat := &dynamicFXCatalog{
		UpdatedAt: time.Now().UnixMilli(),
		Source:    source,
		Rates:     rates,
	}

	fxMu.Lock()
	dynamicFXData = cat
	dynamicFXLoaded = true
	path := fxCacheFilePath()
	dynamicFXCachePath = path
	fxMu.Unlock()

	if path != "" {
		if b, mErr := json.Marshal(cat); mErr == nil {
			_ = os.MkdirAll(filepath.Dir(path), 0700)
			_ = writeFileAtomic0600(path, b)
		}
	}
	return nil
}

// MaybeRefreshDynamicFXRatesAsync kicks off a non-blocking FX refresh if the cache is missing or > 24h old.
func MaybeRefreshDynamicFXRatesAsync() {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_DISABLE_FX_SYNC")), "1") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("MGY_DISABLE_FX_SYNC")), "true") {
		return
	}
	fxMu.Lock()
	ensureDynamicFXLoadedLocked()
	now := time.Now()
	stale := dynamicFXData == nil ||
		time.Since(time.UnixMilli(dynamicFXData.UpdatedAt)) >= dynamicFXCacheTTL
	if !stale || dynamicFXSyncing || (!dynamicFXLastTry.IsZero() && now.Sub(dynamicFXLastTry) < dynamicFXRetryCool) {
		fxMu.Unlock()
		return
	}
	dynamicFXSyncing = true
	dynamicFXLastTry = now
	fxMu.Unlock()

	go func() {
		defer func() {
			fxMu.Lock()
			dynamicFXSyncing = false
			fxMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), dynamicFXHTTPTimeout)
		defer cancel()
		if err := SyncDynamicFXRates(ctx); err != nil {
			slog.Debug("[FX] dynamic rates sync skipped/failed, keeping fallback rates", "err", err)
		}
	}()
}

// SnapshotFXRates returns a complete map of supported USD exchange rates,
// merging live cached rates over the built-in fallback table.
func SnapshotFXRates() (map[string]float64, int64, string) {
	fxMu.Lock()
	ensureDynamicFXLoadedLocked()
	cat := dynamicFXData
	fxMu.Unlock()

	out := make(map[string]float64, len(builtInFallbackFXRates))
	for k, v := range builtInFallbackFXRates {
		out[k] = v
	}
	var updatedAt int64
	source := "fallback"
	if cat != nil && len(cat.Rates) > 0 {
		updatedAt = cat.UpdatedAt
		if strings.TrimSpace(cat.Source) != "" {
			source = cat.Source
		}
		for _, code := range supportedFXCurrencyOrder {
			if code == "USD" {
				out["USD"] = 1.0
				continue
			}
			if v, ok := cat.Rates[code]; ok && !math.IsNaN(v) && !math.IsInf(v, 0) && v > 0 {
				out[code] = v
			}
		}
	}
	out["USD"] = 1.0
	return out, updatedAt, source
}

// ResolveCNYRate returns the current effective USD -> CNY rate (live cache or built-in fallback).
func ResolveCNYRate() float64 {
	rates, _, _ := SnapshotFXRates()
	if r := rates["CNY"]; r > 0 {
		return r
	}
	return builtInFallbackFXRates["CNY"]
}
