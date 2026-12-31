package cockpit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/localtls"
)

// CockpitInstallHint is shown to clients when Cockpit Tools is not configured.
const CockpitInstallHint = "请安装 Cockpit Tools,并在网关里用 mgy cockpit 进行配置,即可享受备用账号切换等功能"

// ErrNoSignedInUser is returned by FetchLiveQuota when GetUserStatus succeeds
// but reports no signed-in user email (explicit sign-out state).
var ErrNoSignedInUser = errors.New("language server has no signed-in user")

const (
	lsServicePath       = "/exa.language_server_pb.LanguageServerService/"
	maxRecentLiveQuotas = 64
)

var (
	recentLiveQuotasMu sync.RWMutex
	recentLiveQuotas   = make(map[string]AccountQuota)
)

// ResetRecentLiveQuotasForTest clears in-memory per-account live quota snapshots for isolated unit tests.
func ResetRecentLiveQuotasForTest() {
	recentLiveQuotasMu.Lock()
	clear(recentLiveQuotas)
	recentLiveQuotasMu.Unlock()
}

func cloneQuotaMetric(m *QuotaMetric) *QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

func cloneRealLiveMetric(m *QuotaMetric) *QuotaMetric {
	if m == nil || m.IsPlaceholder || m.IsCachedFallback || m.IsStale {
		return nil
	}
	return cloneQuotaMetric(m)
}

func hasRealLiveBucket(live *AccountQuota) bool {
	if live == nil {
		return false
	}
	for _, m := range []*QuotaMetric{live.Claude5h, live.ClaudeWeekly, live.Gemini5h, live.GeminiWeekly, live.Gemini4Argon} {
		if m != nil && !m.IsPlaceholder && !m.IsCachedFallback && !m.IsStale {
			return true
		}
	}
	return false
}

func cloneBankedResets(src []BankedQuotaReset) []BankedQuotaReset {
	if len(src) == 0 {
		return nil
	}
	out := make([]BankedQuotaReset, len(src))
	for i, br := range src {
		if len(br.BucketIDs) > 0 {
			br.BucketIDs = append([]string(nil), br.BucketIDs...)
		}
		out[i] = br
	}
	return out
}

func recentLiveQuotaScope(backend AccountBackend) string {
	if backend == nil {
		return ""
	}
	kind := backend.Kind()
	switch kind {
	case BackendCockpit:
		if dir, err := GetCockpitDataDir(); err == nil && strings.TrimSpace(dir) != "" {
			return string(kind) + ":" + filepath.Clean(dir)
		}
	case BackendPowerTools:
		if dir, err := GetPowerToolsDataDir(); err == nil && strings.TrimSpace(dir) != "" {
			return string(kind) + ":" + filepath.Clean(dir)
		}
	}
	return string(kind)
}

func recentLiveQuotaKey(scope, email string) string {
	emailNorm := strings.ToLower(strings.TrimSpace(email))
	if scope == "" || emailNorm == "" {
		return ""
	}
	return scope + "\x00" + emailNorm
}

// recordRecentLiveQuota retains the latest authoritative live language-server quota for an
// active account in memory so that immediately after switching away to another account, the
// newly inactive account does not briefly revert to a stale on-disk snapshot (for example an
// hours-old "100% Ready" backup file) before background backup refresh completes.
func recordRecentLiveQuota(scope string, live *AccountQuota) {
	if live == nil || live.UpdatedAt <= 0 || config.StrictAntigravityDataDirEnabled() || IsAccountBackendDisabled() {
		return
	}
	if !hasRealLiveBucket(live) {
		return
	}
	key := recentLiveQuotaKey(scope, live.Email)
	if key == "" {
		return
	}
	snap := AccountQuota{
		Email:               strings.TrimSpace(live.Email),
		Name:                live.Name,
		SubscriptionTier:    live.SubscriptionTier,
		OrganizationName:    live.OrganizationName,
		LicenseType:         live.LicenseType,
		Claude5h:            cloneRealLiveMetric(live.Claude5h),
		ClaudeWeekly:        cloneRealLiveMetric(live.ClaudeWeekly),
		Gemini5h:            cloneRealLiveMetric(live.Gemini5h),
		GeminiWeekly:        cloneRealLiveMetric(live.GeminiWeekly),
		Gemini4Argon:        cloneRealLiveMetric(live.Gemini4Argon),
		BankedResets:        cloneBankedResets(live.BankedResets),
		hasLiveBankedResets: live.hasLiveBankedResets,
		UpdatedAt:           live.UpdatedAt,
	}

	recentLiveQuotasMu.Lock()
	defer recentLiveQuotasMu.Unlock()
	if existing, ok := recentLiveQuotas[key]; ok && existing.UpdatedAt > snap.UpdatedAt {
		return
	}
	if _, exists := recentLiveQuotas[key]; !exists && len(recentLiveQuotas) >= maxRecentLiveQuotas {
		var oldestKey string
		var oldestTS int64
		for k, v := range recentLiveQuotas {
			if oldestKey == "" || v.UpdatedAt < oldestTS {
				oldestKey = k
				oldestTS = v.UpdatedAt
			}
		}
		if oldestKey != "" {
			delete(recentLiveQuotas, oldestKey)
		}
	}
	recentLiveQuotas[key] = snap
}

func lookupRecentLiveQuota(scope, email string) (AccountQuota, bool) {
	key := recentLiveQuotaKey(scope, email)
	if key == "" {
		return AccountQuota{}, false
	}
	recentLiveQuotasMu.RLock()
	snap, ok := recentLiveQuotas[key]
	recentLiveQuotasMu.RUnlock()
	if !ok {
		return AccountQuota{}, false
	}
	snap.Claude5h = cloneQuotaMetric(snap.Claude5h)
	snap.ClaudeWeekly = cloneQuotaMetric(snap.ClaudeWeekly)
	snap.Gemini5h = cloneQuotaMetric(snap.Gemini5h)
	snap.GeminiWeekly = cloneQuotaMetric(snap.GeminiWeekly)
	snap.Gemini4Argon = cloneQuotaMetric(snap.Gemini4Argon)
	snap.BankedResets = cloneBankedResets(snap.BankedResets)
	return snap, true
}

func overlayRecentLiveMetric(dst **QuotaMetric, src *QuotaMetric, snapTime, now time.Time) {
	if src == nil || src.IsPlaceholder || src.IsCachedFallback || src.IsStale {
		return
	}
	cp := cloneQuotaMetric(src)
	cp = reconcileExpiredBackupMetric(cp, snapTime, now)
	if cp != nil {
		if cp.ResetTime != "" {
			cp.ResetFriendly = formatResetFriendlyAt(cp.ResetTime, now)
		} else if cp.RemainingFraction >= 1.0 {
			cp.ResetFriendly = "已就绪"
		}
	}
	*dst = cp
}

// overlayRecentLiveQuotaOnBackup upgrades an inactive backup account's stale on-disk snapshot
// when we observed a strictly newer live language-server snapshot for the same account before
// switching away. Once Cockpit/Power Tools writes a newer on-disk refresh, disk takes over.
func overlayRecentLiveQuotaOnBackup(acc *AccountQuota, liveSnap AccountQuota, now time.Time) bool {
	if acc == nil || acc.IsCurrent || liveSnap.UpdatedAt <= 0 || liveSnap.UpdatedAt <= acc.UpdatedAt {
		return false
	}
	if liveSnap.SubscriptionTier != "" {
		acc.SubscriptionTier = liveSnap.SubscriptionTier
	}
	if liveSnap.OrganizationName != "" {
		acc.OrganizationName = liveSnap.OrganizationName
	}
	if liveSnap.LicenseType != "" {
		acc.LicenseType = liveSnap.LicenseType
	}
	snapTime := parseCacheUpdatedAt(liveSnap.UpdatedAt)
	if acc.SubscriptionTier == "FREE" {
		acc.Claude5h = nil
		acc.Gemini5h = nil
		if liveSnap.ClaudeWeekly != nil {
			overlayRecentLiveMetric(&acc.ClaudeWeekly, liveSnap.ClaudeWeekly, snapTime, now)
		} else if liveSnap.GeminiWeekly != nil || liveSnap.hasLiveBankedResets {
			acc.ClaudeWeekly = nil
		}
		overlayRecentLiveMetric(&acc.GeminiWeekly, liveSnap.GeminiWeekly, snapTime, now)
	} else {
		overlayRecentLiveMetric(&acc.Claude5h, liveSnap.Claude5h, snapTime, now)
		overlayRecentLiveMetric(&acc.ClaudeWeekly, liveSnap.ClaudeWeekly, snapTime, now)
		overlayRecentLiveMetric(&acc.Gemini5h, liveSnap.Gemini5h, snapTime, now)
		overlayRecentLiveMetric(&acc.GeminiWeekly, liveSnap.GeminiWeekly, snapTime, now)
	}
	if liveSnap.Gemini4Argon != nil {
		overlayRecentLiveMetric(&acc.Gemini4Argon, liveSnap.Gemini4Argon, snapTime, now)
	} else if liveSnap.Gemini5h != nil || liveSnap.GeminiWeekly != nil {
		acc.Gemini4Argon = nil
	}
	if isArgonMergedIntoGemini(acc, false, false) {
		acc.Gemini4Argon = nil
	}
	if liveSnap.hasLiveBankedResets || len(liveSnap.BankedResets) > 0 {
		acc.BankedResets = cloneBankedResets(liveSnap.BankedResets)
	}
	acc.UpdatedAt = liveSnap.UpdatedAt
	return true
}

// BankedResetClaimError represents an upstream error returned by
// LanguageServerService/ClaimBankedQuotaReset.
type BankedResetClaimError struct {
	StatusCode int
	Code       string
	Message    string
}

func (e *BankedResetClaimError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		if e.Code != "" {
			return fmt.Sprintf("ClaimBankedQuotaReset (%s): %s", e.Code, e.Message)
		}
		return fmt.Sprintf("ClaimBankedQuotaReset (status %d): %s", e.StatusCode, e.Message)
	}
	if e.Code != "" {
		return fmt.Sprintf("ClaimBankedQuotaReset (%s, status %d)", e.Code, e.StatusCode)
	}
	return fmt.Sprintf("ClaimBankedQuotaReset status %d", e.StatusCode)
}

// lsCall POSTs an empty Connect-protocol request to the Antigravity language
// server and returns the raw body. baseURL is like "https://127.0.0.1:1234".
func lsCall(client *http.Client, baseURL, token, method string) ([]byte, error) {
	return lsCallWithContext(context.Background(), client, baseURL, token, method)
}

func lsCallWithContext(ctx context.Context, client *http.Client, baseURL, token, method string) ([]byte, error) {
	return lsCallJSONWithContext(ctx, client, baseURL, token, method, []byte("{}"))
}

func lsCallJSONWithContext(ctx context.Context, client *http.Client, baseURL, token, method string, payload []byte) ([]byte, error) {
	if client == nil {
		client = liveQuotaHTTPClient
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+lsServicePath+method, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		if method == "ClaimBankedQuotaReset" {
			var cerr struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			}
			_ = json.Unmarshal(body, &cerr)
			return nil, &BankedResetClaimError{
				StatusCode: resp.StatusCode,
				Code:       strings.TrimSpace(cerr.Code),
				Message:    strings.TrimSpace(cerr.Message),
			}
		}
		return nil, fmt.Errorf("%s status %d", method, resp.StatusCode)
	}
	if readErr != nil {
		return nil, fmt.Errorf("%s read response: %w", method, readErr)
	}
	return body, nil
}

type liveQuotaSummaryBucket struct {
	BucketID               string   `json:"bucketId"`
	BucketIDSnake          string   `json:"bucket_id"`
	RemainingFraction      *float64 `json:"remainingFraction"`
	RemainingFractionSnake *float64 `json:"remaining_fraction"`
	ResetTime              string   `json:"resetTime"`
	ResetTimeSnake         string   `json:"reset_time"`
}

func (b liveQuotaSummaryBucket) effectiveBucketID() string {
	if strings.TrimSpace(b.BucketID) != "" {
		return b.BucketID
	}
	return b.BucketIDSnake
}

func (b liveQuotaSummaryBucket) effectiveRemainingFraction() *float64 {
	if b.RemainingFraction != nil {
		return b.RemainingFraction
	}
	return b.RemainingFractionSnake
}

func (b liveQuotaSummaryBucket) effectiveResetTime() string {
	if strings.TrimSpace(b.ResetTime) != "" {
		return b.ResetTime
	}
	return b.ResetTimeSnake
}

type liveQuotaSummaryGroup struct {
	DisplayName      string                   `json:"displayName"`
	DisplayNameSnake string                   `json:"display_name"`
	Description      string                   `json:"description"`
	Buckets          []liveQuotaSummaryBucket `json:"buckets"`
}

func (g liveQuotaSummaryGroup) effectiveDisplayName() string {
	if strings.TrimSpace(g.DisplayName) != "" {
		return g.DisplayName
	}
	return g.DisplayNameSnake
}

type liveQuotaSummaryPayload struct {
	Groups            []liveQuotaSummaryGroup   `json:"groups"`
	Buckets           []liveQuotaSummaryBucket  `json:"buckets"`
	BankedResets      []quotaSummaryBankedReset `json:"bankedResets"`
	BankedResetsSnake []quotaSummaryBankedReset `json:"banked_resets"`
}

func (p *liveQuotaSummaryPayload) effectiveBankedResets() []quotaSummaryBankedReset {
	if p == nil {
		return nil
	}
	if len(p.BankedResets) > 0 {
		return p.BankedResets
	}
	return p.BankedResetsSnake
}

func applyLiveQuotaSummary(acc *AccountQuota, summary *liveQuotaSummaryPayload) (hasDedicatedArgonBucket bool, argonMergedInGeminiGroup bool) {
	if acc == nil || summary == nil {
		return false, false
	}
	acc.BankedResets = normalizeBankedResets(summary.effectiveBankedResets())
	acc.hasLiveBankedResets = true

	applyBucket := func(b liveQuotaSummaryBucket) (isGemini bool) {
		bid := b.effectiveBucketID()
		rem := b.effectiveRemainingFraction()
		rt := b.effectiveResetTime()
		switch classifyQuotaBucket(bid, "", "") {
		case bucketGemini5h:
			acc.Gemini5h = makeMetric(rem, rt)
			return true
		case bucketGeminiWeekly:
			acc.GeminiWeekly = makeMetric(rem, rt)
			return true
		case bucketClaude5h:
			acc.Claude5h = makeMetric(rem, rt)
		case bucketClaudeWeekly:
			acc.ClaudeWeekly = makeMetric(rem, rt)
		default:
			if isArgonModelOrBucket(bid) && rem != nil {
				acc.Gemini4Argon = makeMetric(rem, rt)
				hasDedicatedArgonBucket = true
			}
		}
		return false
	}

	for _, g := range summary.Groups {
		groupHasGemini := false
		for _, b := range g.Buckets {
			if applyBucket(b) {
				groupHasGemini = true
			}
		}
		if groupHasGemini && groupMentionsArgon(g.effectiveDisplayName(), g.Description) {
			argonMergedInGeminiGroup = true
		}
	}
	if len(summary.Groups) == 0 {
		for _, b := range summary.Buckets {
			applyBucket(b)
		}
	}
	return hasDedicatedArgonBucket, argonMergedInGeminiGroup
}

// ClaimBankedQuotaResetResult holds the parsed response of ClaimBankedQuotaReset.
type ClaimBankedQuotaResetResult struct {
	RequestID string
	summary   *liveQuotaSummaryPayload
}

// HasSummary reports whether upstream returned an authoritative post-claim QuotaSummary.
func (r *ClaimBankedQuotaResetResult) HasSummary() bool {
	return r != nil && r.summary != nil
}

// ApplyTo overlays the authoritative post-claim quota buckets and banked resets onto acc.
func (r *ClaimBankedQuotaResetResult) ApplyTo(acc *AccountQuota) {
	if r == nil || r.summary == nil || acc == nil {
		return
	}
	hasDedicatedArgon, argonMerged := applyLiveQuotaSummary(acc, r.summary)
	if acc.SubscriptionTier == "FREE" {
		acc.Claude5h = nil
		acc.Gemini5h = nil
	}
	if isArgonMergedIntoGemini(acc, hasDedicatedArgon, argonMerged) {
		acc.Gemini4Argon = nil
	}
	acc.UpdatedAt = time.Now().UnixMilli()
}

// IsSafeResetID validates a banked reset identifier before forwarding to language_server.
func IsSafeResetID(resetID string) bool {
	s := strings.TrimSpace(resetID)
	if len(s) == 0 || len(s) > 256 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x21 || c > 0x7e {
			return false
		}
	}
	return true
}

func generateClaimRequestID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("mgy-claim-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ClaimBankedQuotaReset redeems one banked quota reset on the active local
// Antigravity language server via LanguageServerService/ClaimBankedQuotaReset.
func ClaimBankedQuotaReset(ctx context.Context, client *http.Client, baseURL, token, resetID, requestID string) (*ClaimBankedQuotaResetResult, error) {
	cleanResetID := strings.TrimSpace(resetID)
	if !IsSafeResetID(cleanResetID) {
		return nil, &BankedResetClaimError{
			StatusCode: http.StatusBadRequest,
			Code:       "invalid_argument",
			Message:    "invalid reset_id",
		}
	}
	cleanReqID := strings.TrimSpace(requestID)
	if cleanReqID == "" || len(cleanReqID) > 128 {
		cleanReqID = generateClaimRequestID()
	}
	if client == nil {
		client = claimBankedResetHTTPClient
	}
	if ctx == nil {
		ctx = context.Background()
	}
	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	payload, err := json.Marshal(struct {
		ResetID   string `json:"resetId"`
		RequestID string `json:"requestId"`
	}{
		ResetID:   cleanResetID,
		RequestID: cleanReqID,
	})
	if err != nil {
		return nil, err
	}

	raw, err := lsCallJSONWithContext(reqCtx, client, baseURL, token, "ClaimBankedQuotaReset", payload)
	if err != nil {
		return nil, err
	}

	var parsed struct {
		Response *struct {
			QuotaSummary      *liveQuotaSummaryPayload `json:"quotaSummary"`
			QuotaSummarySnake *liveQuotaSummaryPayload `json:"quota_summary"`
		} `json:"response"`
		QuotaSummary      *liveQuotaSummaryPayload `json:"quotaSummary"`
		QuotaSummarySnake *liveQuotaSummaryPayload `json:"quota_summary"`
	}
	_ = json.Unmarshal(raw, &parsed)

	var summary *liveQuotaSummaryPayload
	if parsed.Response != nil {
		if parsed.Response.QuotaSummary != nil {
			summary = parsed.Response.QuotaSummary
		} else if parsed.Response.QuotaSummarySnake != nil {
			summary = parsed.Response.QuotaSummarySnake
		}
	}
	if summary == nil {
		if parsed.QuotaSummary != nil {
			summary = parsed.QuotaSummary
		} else if parsed.QuotaSummarySnake != nil {
			summary = parsed.QuotaSummarySnake
		}
	}
	return &ClaimBankedQuotaResetResult{
		RequestID: cleanReqID,
		summary:   summary,
	}, nil
}

// FetchLiveQuota reads the current account and its 4 quota buckets directly
// from the running Antigravity language server (no Cockpit required).
// The 3 independent language-server RPCs execute concurrently under a shared context.
func FetchLiveQuota(client *http.Client, baseURL, token string) (*AccountQuota, error) {
	if client == nil {
		client = liveQuotaHTTPClient
	}
	timeout := 5 * time.Second
	if client.Timeout > 0 {
		timeout = client.Timeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	var (
		wg         sync.WaitGroup
		statusBody []byte
		statusErr  error
		sumBody    []byte
		sumErr     error
		authBody   []byte
		authErr    error
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		statusBody, statusErr = lsCallWithContext(ctx, client, baseURL, token, "GetUserStatus")
		if statusErr != nil {
			cancel()
		}
	}()
	go func() {
		defer wg.Done()
		sumBody, sumErr = lsCallWithContext(ctx, client, baseURL, token, "RetrieveUserQuotaSummary")
	}()
	go func() {
		defer wg.Done()
		authBody, authErr = lsCallWithContext(ctx, client, baseURL, token, "HasAuthToken")
	}()
	wg.Wait()

	if statusErr != nil {
		return nil, statusErr
	}
	var us struct {
		UserStatus struct {
			Name     string `json:"name"`
			Email    string `json:"email"`
			UserTier struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"userTier"`
			PlanStatus struct {
				PlanInfo struct {
					PlanName string `json:"planName"`
				} `json:"planInfo"`
			} `json:"planStatus"`
			CascadeModelConfigData struct {
				ClientModelConfigs []struct {
					Label     string `json:"label"`
					ModelID   string `json:"modelId"`
					QuotaInfo struct {
						RemainingFraction *float64 `json:"remainingFraction"`
						ResetTime         string   `json:"resetTime"`
					} `json:"quotaInfo"`
				} `json:"clientModelConfigs"`
			} `json:"cascadeModelConfigData"`
		} `json:"userStatus"`
	}
	if err := json.Unmarshal(statusBody, &us); err != nil {
		return nil, fmt.Errorf("parse GetUserStatus: %w", err)
	}
	email := strings.TrimSpace(us.UserStatus.Email)
	if email == "" {
		return nil, ErrNoSignedInUser
	}

	// userTier is authoritative (planName may lag, e.g. Ultra reported as Pro).
	// Normalize Name -> ID -> PlanName in priority order so unrecognized display names
	// still fall back to canonical tier IDs (e.g. "free-tier", "g1-pro-tier", "g1-ultra-tier").
	normalizedTier := ""
	for _, candidate := range []string{
		us.UserStatus.UserTier.Name,
		us.UserStatus.UserTier.ID,
		us.UserStatus.PlanStatus.PlanInfo.PlanName,
	} {
		if t := normalizeSubscriptionTier(candidate); t != "" {
			normalizedTier = t
			break
		}
	}

	acc := &AccountQuota{
		ID:               "live:" + strings.ToLower(email),
		Email:            email,
		Name:             strings.TrimSpace(us.UserStatus.Name),
		SubscriptionTier: normalizedTier,
		IsCurrent:        true,
		UpdatedAt:        time.Now().UnixMilli(),
	}

	// Argon comes from model-level quotaInfo.
	for _, m := range us.UserStatus.CascadeModelConfigData.ClientModelConfigs {
		if (isArgonModelOrBucket(m.ModelID) || isArgonModelOrBucket(m.Label)) && m.QuotaInfo.RemainingFraction != nil {
			acc.Gemini4Argon = makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
			break
		}
	}

	// 4 base buckets from RetrieveUserQuotaSummary. Failure here is not fatal:
	// we still return the account, with 5h values derived from model quotas.
	hasDedicatedArgonBucket := false
	argonMergedInGeminiGroup := false
	if sumErr == nil {
		var qs struct {
			Response *liveQuotaSummaryPayload `json:"response"`
		}
		if json.Unmarshal(sumBody, &qs) == nil && qs.Response != nil {
			hasDedicatedArgonBucket, argonMergedInGeminiGroup = applyLiveQuotaSummary(acc, qs.Response)
		}
	}
	if acc.SubscriptionTier == "FREE" {
		acc.Claude5h = nil
		acc.Gemini5h = nil
		if acc.ClaudeWeekly == nil || acc.GeminiWeekly == nil {
			for _, m := range us.UserStatus.CascadeModelConfigData.ClientModelConfigs {
				if m.QuotaInfo.RemainingFraction == nil {
					continue
				}
				l := strings.ToLower(m.Label)
				switch {
				case acc.ClaudeWeekly == nil && (strings.Contains(l, "claude") || strings.Contains(l, "gpt")):
					acc.ClaudeWeekly = makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
				case acc.GeminiWeekly == nil && strings.Contains(l, "gemini") && !isArgonModelOrBucket(l):
					acc.GeminiWeekly = makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
				}
			}
		}
	} else {
		if acc.Gemini5h == nil || acc.Claude5h == nil {
			for _, m := range us.UserStatus.CascadeModelConfigData.ClientModelConfigs {
				if m.QuotaInfo.RemainingFraction == nil {
					continue
				}
				l := strings.ToLower(m.Label)
				switch {
				case acc.Claude5h == nil && (strings.Contains(l, "claude") || strings.Contains(l, "gpt")):
					acc.Claude5h = makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
				case acc.Gemini5h == nil && strings.Contains(l, "gemini") && !isArgonModelOrBucket(l):
					acc.Gemini5h = makeMetric(m.QuotaInfo.RemainingFraction, m.QuotaInfo.ResetTime)
				}
			}
		}
	}
	if isArgonMergedIntoGemini(acc, hasDedicatedArgonBucket, argonMergedInGeminiGroup) {
		acc.Gemini4Argon = nil
	}

	// Best-effort Antigravity 2.38.0+ organization / enterprise license metadata via HasAuthToken.
	// Older language servers or stripped test mocks may omit these fields or return 404; treat as non-fatal.
	if authErr == nil {
		var authResp struct {
			OrganizationName      string `json:"organizationName"`
			OrganizationNameSnake string `json:"organization_name"`
			LicenseType           string `json:"licenseType"`
			LicenseTypeSnake      string `json:"license_type"`
		}
		if json.Unmarshal(authBody, &authResp) == nil {
			org := strings.TrimSpace(authResp.OrganizationName)
			if org == "" {
				org = strings.TrimSpace(authResp.OrganizationNameSnake)
			}
			lic := strings.TrimSpace(authResp.LicenseType)
			if lic == "" {
				lic = strings.TrimSpace(authResp.LicenseTypeSnake)
			}
			acc.OrganizationName = org
			acc.LicenseType = normalizeLicenseType(lic)
		}
	}
	return acc, nil
}

var liveQuotaHTTPClient = &http.Client{
	Timeout: 5 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: &http.Transport{
		TLSClientConfig:     localtls.ClientConfig(),
		DialContext:         localtls.DialContext,
		ForceAttemptHTTP2:   true,
		MaxIdleConns:        10,
		MaxIdleConnsPerHost: 5,
		IdleConnTimeout:     30 * time.Second,
	},
}

var claimBankedResetHTTPClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
	Transport: liveQuotaHTTPClient.Transport,
}

// LiveQuotaClient returns the shared local-TLS HTTP client for language server quota calls.
// Uses a 5s timeout (wider than the 2s account-switch probe) so RetrieveUserQuotaSummary
// upstream cache-miss refreshes do not spuriously time out on proxy jitter.
func LiveQuotaClient() *http.Client { return liveQuotaHTTPClient }

func markCachedFallback(m *QuotaMetric) *QuotaMetric {
	if m == nil || m.IsPlaceholder {
		return nil
	}
	cp := *m
	cp.IsCachedFallback = true
	cp.IsStale = true
	return &cp
}

// isCockpitToolsInstalled reports whether Cockpit Tools local data exists.
//
// Two storage generations are accepted:
//   - Cockpit Tools <= v1.3: <dataDir>/accounts.json (the file existing is enough,
//     keeping the historical behaviour even when the list is empty)
//   - Cockpit Tools >= v1.4: <dataDir>/antigravity_accounts.sqlite, which only
//     counts as "installed" once it actually carries an Antigravity account row
//     (the database also exists for other clients such as codex/cursor, so a
//     bare file is not evidence enough).
func isCockpitToolsInstalled() bool {
	dir, exists, err := peekCockpitDataDir()
	if err != nil || !exists {
		return false
	}
	if _, statErr := os.Stat(filepath.Join(dir, legacyAccountsIndexName)); statErr == nil {
		return true
	}
	idx, err := loadModernAccountIndex(dir)
	if err != nil {
		return false
	}
	return len(idx.Accounts) > 0
}

// IsCockpitInstalled reports whether an active multi-account backend (Cockpit Tools
// or Power Tools, according to MGY_ACCOUNT_BACKEND) is installed and ready.
// Preserves the historical function and JSON wire name for full client compatibility.
func IsCockpitInstalled() bool {
	return ActiveAccountBackend() != nil
}

// BuildQuotaResponse assembles the /cockpit/quotas payload. When an account backend
// (Cockpit Tools or Power Tools) is active, its account list is used and the current
// account is overlaid with live language-server values (fresher). Otherwise the live
// account alone is returned. live may be nil if the language server is unreachable.
func BuildQuotaResponse(live *AccountQuota, liveEmail string) (*CockpitQuotaResponse, error) {
	entryEpoch := CurrentAccountEpoch()
	if config.StrictAntigravityDataDirEnabled() {
		var currentCopy *AccountQuota
		if live != nil {
			cp := *live
			currentCopy = &cp
		}
		res := &CockpitQuotaResponse{
			CurrentAccount:   currentCopy,
			Accounts:         []AccountQuota{},
			UpdatedAt:        time.Now().UnixMilli(),
			Source:           "live",
			CockpitInstalled: false,
			ProfileIsolated:  true,
			AccountEpoch:     entryEpoch,
		}
		if currentCopy != nil {
			ApplyQuotaTokenEstimates(res, time.Now())
		}
		return res, nil
	}
	if IsAccountBackendDisabled() {
		var currentCopy *AccountQuota
		if live != nil {
			cp := *live
			currentCopy = &cp
		}
		res := &CockpitQuotaResponse{
			CurrentAccount:   currentCopy,
			Accounts:         []AccountQuota{},
			UpdatedAt:        time.Now().UnixMilli(),
			Source:           "live",
			CockpitInstalled: false,
			BackendDisabled:  true,
			AccountEpoch:     entryEpoch,
		}
		if currentCopy != nil {
			ApplyQuotaTokenEstimates(res, time.Now())
		}
		return res, nil
	}
	backend := ActiveAccountBackend()
	if backend != nil {
		liveScope := recentLiveQuotaScope(backend)
		if live != nil && strings.TrimSpace(live.Email) != "" {
			recordRecentLiveQuota(liveScope, live)
		}
		resp, err := backend.GetQuotas(liveEmail)
		if err != nil {
			return nil, err
		}
		out := *resp
		if out.CurrentAccount != nil {
			curCopy := *out.CurrentAccount
			out.CurrentAccount = &curCopy
		}
		out.Accounts = append([]AccountQuota(nil), resp.Accounts...) // don't mutate the shared cache
		out.Source = string(backend.Kind())
		out.CockpitInstalled = true
		if out.AccountEpoch == 0 || out.AccountEpoch > entryEpoch {
			out.AccountEpoch = entryEpoch
		}
		liveMerged := false
		if live != nil && out.CurrentAccount != nil &&
			strings.EqualFold(out.CurrentAccount.Email, live.Email) {
			merged := *out.CurrentAccount
			if live.SubscriptionTier != "" {
				merged.SubscriptionTier = live.SubscriptionTier
			}
			if live.OrganizationName != "" {
				merged.OrganizationName = live.OrganizationName
			}
			if live.LicenseType != "" {
				merged.LicenseType = live.LicenseType
			}
			if merged.SubscriptionTier == "FREE" {
				merged.Claude5h = nil
				merged.Gemini5h = nil
				if live.ClaudeWeekly != nil {
					merged.ClaudeWeekly = live.ClaudeWeekly
				} else if live.GeminiWeekly != nil || live.hasLiveBankedResets {
					// Live language server confirmed this FREE account has no Claude quota bucket;
					// clear any stale disk-cached or placeholder Claude metric instead of showing fake 100%.
					merged.ClaudeWeekly = nil
				} else {
					merged.ClaudeWeekly = markCachedFallback(merged.ClaudeWeekly)
				}
				if live.GeminiWeekly != nil {
					merged.GeminiWeekly = live.GeminiWeekly
				} else {
					merged.GeminiWeekly = markCachedFallback(merged.GeminiWeekly)
				}
			} else {
				if live.Claude5h != nil {
					merged.Claude5h = live.Claude5h
				} else {
					merged.Claude5h = markCachedFallback(merged.Claude5h)
				}
				if live.ClaudeWeekly != nil {
					merged.ClaudeWeekly = live.ClaudeWeekly
				} else {
					merged.ClaudeWeekly = markCachedFallback(merged.ClaudeWeekly)
				}
				if live.Gemini5h != nil {
					merged.Gemini5h = live.Gemini5h
				} else {
					merged.Gemini5h = markCachedFallback(merged.Gemini5h)
				}
				if live.GeminiWeekly != nil {
					merged.GeminiWeekly = live.GeminiWeekly
				} else {
					merged.GeminiWeekly = markCachedFallback(merged.GeminiWeekly)
				}
			}
			if live.Gemini4Argon != nil {
				merged.Gemini4Argon = live.Gemini4Argon
			} else if live.Gemini5h != nil || live.GeminiWeekly != nil {
				// Live quota confirmed no separate Argon bucket (e.g. merged into main Gemini pool);
				// clear any stale cached Argon so it does not trigger duplicate alerts.
				merged.Gemini4Argon = nil
			} else {
				merged.Gemini4Argon = markCachedFallback(merged.Gemini4Argon)
			}
			if isArgonMergedIntoGemini(&merged, false, false) {
				merged.Gemini4Argon = nil
			}
			if live.hasLiveBankedResets || len(live.BankedResets) > 0 {
				merged.BankedResets = live.BankedResets
			}
			merged.UpdatedAt = live.UpdatedAt
			out.CurrentAccount = &merged
			for i := range out.Accounts {
				if out.Accounts[i].ID == merged.ID {
					out.Accounts[i] = merged
				}
			}
			liveMerged = true
		} else if live != nil && strings.TrimSpace(live.Email) != "" {
			// Active account in Antigravity Language Server is not yet present in Cockpit's index:
			// keep the live account authoritative for CurrentAccount so panel & alerts follow switches cleanly.
			liveCopy := *live
			liveCopy.IsCurrent = true
			for i := range out.Accounts {
				out.Accounts[i].IsCurrent = false
			}
			out.CurrentAccount = &liveCopy
			liveMerged = true
		}
		now := cockpitNowFunc()
		for i := range out.Accounts {
			if out.Accounts[i].IsCurrent {
				continue
			}
			if snap, ok := lookupRecentLiveQuota(liveScope, out.Accounts[i].Email); ok {
				if overlayRecentLiveQuotaOnBackup(&out.Accounts[i], snap, now) && out.Accounts[i].UpdatedAt > out.UpdatedAt {
					out.UpdatedAt = out.Accounts[i].UpdatedAt
				}
			}
		}
		if liveMerged {
			ApplyQuotaTokenEstimates(&out, time.Now())
		} else {
			ApplyQuotaTokenEstimatesReadOnly(&out, time.Now())
		}
		return &out, nil
	}
	var currentCopy *AccountQuota
	if live != nil {
		cp := *live
		currentCopy = &cp
	}
	res := &CockpitQuotaResponse{
		CurrentAccount:   currentCopy,
		Accounts:         []AccountQuota{},
		UpdatedAt:        time.Now().UnixMilli(),
		Source:           "live",
		CockpitInstalled: false,
		CockpitHint:      AccountInstallHint(),
		AccountEpoch:     entryEpoch,
	}
	if currentCopy != nil {
		ApplyQuotaTokenEstimates(res, time.Now())
	}
	return res, nil
}
