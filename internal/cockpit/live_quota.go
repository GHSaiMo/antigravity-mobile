package cockpit

import (
	"context"
	"encoding/json"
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

const lsServicePath = "/exa.language_server_pb.LanguageServerService/"

// lsCall POSTs an empty Connect-protocol request to the Antigravity language
// server and returns the raw body. baseURL is like "https://127.0.0.1:1234".
func lsCall(client *http.Client, baseURL, token, method string) ([]byte, error) {
	return lsCallWithContext(context.Background(), client, baseURL, token, method)
}

func lsCallWithContext(ctx context.Context, client *http.Client, baseURL, token, method string) ([]byte, error) {
	if client == nil {
		client = liveQuotaHTTPClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+lsServicePath+method, strings.NewReader("{}"))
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
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s status %d", method, resp.StatusCode)
	}
	return body, nil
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
		return nil, fmt.Errorf("language server has no signed-in user")
	}

	// userTier is authoritative (planName may lag, e.g. Ultra reported as Pro).
	tier := us.UserStatus.UserTier.Name
	if tier == "" {
		tier = us.UserStatus.UserTier.ID
	}
	if tier == "" {
		tier = us.UserStatus.PlanStatus.PlanInfo.PlanName
	}

	acc := &AccountQuota{
		ID:               "live:" + strings.ToLower(email),
		Email:            email,
		Name:             strings.TrimSpace(us.UserStatus.Name),
		SubscriptionTier: normalizeSubscriptionTier(tier),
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
			Response struct {
				Groups []struct {
					DisplayName string `json:"displayName"`
					Description string `json:"description"`
					Buckets     []struct {
						BucketID          string   `json:"bucketId"`
						RemainingFraction *float64 `json:"remainingFraction"`
						ResetTime         string   `json:"resetTime"`
					} `json:"buckets"`
				} `json:"groups"`
				BankedResets []quotaSummaryBankedReset `json:"bankedResets"`
			} `json:"response"`
		}
		if json.Unmarshal(sumBody, &qs) == nil {
			acc.BankedResets = normalizeBankedResets(qs.Response.BankedResets)
			acc.hasLiveBankedResets = true
			for _, g := range qs.Response.Groups {
				groupHasGemini := false
				for _, b := range g.Buckets {
					switch classifyQuotaBucket(b.BucketID, "", "") {
					case bucketGemini5h:
						groupHasGemini = true
						acc.Gemini5h = makeMetric(b.RemainingFraction, b.ResetTime)
					case bucketGeminiWeekly:
						groupHasGemini = true
						acc.GeminiWeekly = makeMetric(b.RemainingFraction, b.ResetTime)
					case bucketClaude5h:
						acc.Claude5h = makeMetric(b.RemainingFraction, b.ResetTime)
					case bucketClaudeWeekly:
						acc.ClaudeWeekly = makeMetric(b.RemainingFraction, b.ResetTime)
					default:
						if isArgonModelOrBucket(b.BucketID) && b.RemainingFraction != nil {
							acc.Gemini4Argon = makeMetric(b.RemainingFraction, b.ResetTime)
							hasDedicatedArgonBucket = true
						}
					}
				}
				if groupHasGemini && groupMentionsArgon(g.DisplayName, g.Description) {
					argonMergedInGeminiGroup = true
				}
			}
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

// LiveQuotaClient returns the shared local-TLS HTTP client for language server quota calls.
// Uses a 5s timeout (wider than the 2s account-switch probe) so RetrieveUserQuotaSummary
// upstream cache-miss refreshes do not spuriously time out on proxy jitter.
func LiveQuotaClient() *http.Client { return liveQuotaHTTPClient }

func markCachedFallback(m *QuotaMetric) *QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	cp.IsCachedFallback = true
	cp.IsStale = true
	return &cp
}

// IsCockpitInstalled reports whether Cockpit Tools data exists.
//
// Two storage generations are accepted:
//   - Cockpit Tools <= v1.3: <dataDir>/accounts.json (the file existing is enough,
//     keeping the historical behaviour even when the list is empty)
//   - Cockpit Tools >= v1.4: <dataDir>/antigravity_accounts.sqlite, which only
//     counts as "installed" once it actually carries an Antigravity account row
//     (the database also exists for other clients such as codex/cursor, so a
//     bare file is not evidence enough).
func IsCockpitInstalled() bool {
	dir, err := GetCockpitDataDir()
	if err != nil {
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

// BuildQuotaResponse assembles the /cockpit/quotas payload. When Cockpit is
// installed, its data is used and the current account is overlaid with live
// language-server values (fresher). Otherwise the live account alone is returned.
// live may be nil if the language server is unreachable.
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
	installed := IsCockpitInstalled()
	if installed {
		resp, err := GetQuotas(liveEmail)
		if err != nil {
			return nil, err
		}
		out := *resp
		if out.CurrentAccount != nil {
			curCopy := *out.CurrentAccount
			out.CurrentAccount = &curCopy
		}
		out.Accounts = append([]AccountQuota(nil), resp.Accounts...) // don't mutate the shared cache
		out.Source = "cockpit"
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
		CockpitHint:      CockpitInstallHint,
		AccountEpoch:     entryEpoch,
	}
	if currentCopy != nil {
		ApplyQuotaTokenEstimates(res, time.Now())
	}
	return res, nil
}
