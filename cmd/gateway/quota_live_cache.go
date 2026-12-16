package main

import (
	"log/slog"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/proxy"
)

type liveQuotaCacheKey struct {
	port  int
	token string
	epoch uint64
	gen   uint64
}

type liveQuotaCacheEntry struct {
	key            liveQuotaCacheKey
	acc            *cockpit.AccountQuota
	email          string
	upstreamProbed bool
	expiresAt      time.Time
}

type liveQuotaFlight struct {
	key            liveQuotaCacheKey
	done           chan struct{}
	acc            *cockpit.AccountQuota
	email          string
	upstreamProbed bool
}

type quotaPanelCacheEntry struct {
	key       liveQuotaCacheKey
	resp      *cockpit.CockpitQuotaResponse
	liveEmail string
	hasLive   bool
	expiresAt time.Time
}

type quotaPanelFlight struct {
	key       liveQuotaCacheKey
	done      chan struct{}
	resp      *cockpit.CockpitQuotaResponse
	liveEmail string
	hasLive   bool
	err       error
}

var (
	liveQuotaCacheMu        sync.Mutex
	liveQuotaCached         *liveQuotaCacheEntry
	liveQuotaInflight       *liveQuotaFlight
	quotaPanelCacheMu       sync.Mutex
	quotaPanelCached        *quotaPanelCacheEntry
	quotaPanelInflight      *quotaPanelFlight
	liveQuotaFetcher        = cockpit.FetchLiveQuota
	claimBankedQuotaResetFn = cockpit.ClaimBankedQuotaReset
)

func cloneQuotaMetric(m *cockpit.QuotaMetric) *cockpit.QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

func cloneAccountQuota(acc *cockpit.AccountQuota) *cockpit.AccountQuota {
	if acc == nil {
		return nil
	}
	cp := *acc
	cp.Claude5h = cloneQuotaMetric(acc.Claude5h)
	cp.ClaudeWeekly = cloneQuotaMetric(acc.ClaudeWeekly)
	cp.Gemini5h = cloneQuotaMetric(acc.Gemini5h)
	cp.GeminiWeekly = cloneQuotaMetric(acc.GeminiWeekly)
	cp.Gemini4Argon = cloneQuotaMetric(acc.Gemini4Argon)
	if len(acc.BankedResets) > 0 {
		cp.BankedResets = make([]cockpit.BankedQuotaReset, len(acc.BankedResets))
		for i, br := range acc.BankedResets {
			if len(br.BucketIDs) > 0 {
				br.BucketIDs = append([]string(nil), br.BucketIDs...)
			}
			cp.BankedResets[i] = br
		}
	}
	return &cp
}

func localizeQuotaResponseForLang(resp *cockpit.CockpitQuotaResponse, lang string) *cockpit.CockpitQuotaResponse {
	if resp == nil || resp.CockpitHint == "" {
		return resp
	}
	localized := proxy.LocalizeAPITextForLang(lang, resp.CockpitHint)
	if localized == resp.CockpitHint {
		return resp
	}
	cp := cloneQuotaResponse(resp)
	cp.CockpitHint = localized
	return cp
}

func cloneQuotaResponse(resp *cockpit.CockpitQuotaResponse) *cockpit.CockpitQuotaResponse {
	if resp == nil {
		return nil
	}
	cp := *resp
	cp.CurrentAccount = cloneAccountQuota(resp.CurrentAccount)
	if len(resp.Accounts) > 0 {
		cp.Accounts = make([]cockpit.AccountQuota, len(resp.Accounts))
		for i := range resp.Accounts {
			cp.Accounts[i] = *cloneAccountQuota(&resp.Accounts[i])
		}
	}
	return &cp
}

// fetchLiveQuota reads the active account and its quota buckets directly from the local
// Antigravity language server with singleflight coalescing and a short TTL cache cleared
// automatically whenever cockpit.InvalidateQuotaCache() or BumpAccountEpoch() is called.
func fetchLiveQuota(p *proxy.Proxy, logWarn bool) (*cockpit.AccountQuota, string, bool) {
	if p == nil {
		return nil, "", false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, "", false
	}

	key := liveQuotaCacheKey{
		port:  port,
		token: token,
		epoch: cockpit.CurrentAccountEpoch(),
		gen:   cockpit.QuotaCacheGeneration(),
	}
	now := time.Now()

	liveQuotaCacheMu.Lock()
	if liveQuotaCached != nil && liveQuotaCached.key == key && now.Before(liveQuotaCached.expiresAt) {
		acc := cloneAccountQuota(liveQuotaCached.acc)
		email := liveQuotaCached.email
		probed := liveQuotaCached.upstreamProbed
		liveQuotaCacheMu.Unlock()
		return acc, email, probed
	}
	if fl := liveQuotaInflight; fl != nil && fl.key == key {
		liveQuotaCacheMu.Unlock()
		<-fl.done
		return cloneAccountQuota(fl.acc), fl.email, fl.upstreamProbed
	}
	fl := &liveQuotaFlight{
		key:  key,
		done: make(chan struct{}),
	}
	liveQuotaInflight = fl
	fetcher := liveQuotaFetcher
	liveQuotaCacheMu.Unlock()

	var (
		acc            *cockpit.AccountQuota
		email          string
		upstreamProbed = true
	)
	defer func() {
		fl.acc = acc
		fl.email = email
		fl.upstreamProbed = upstreamProbed

		liveQuotaCacheMu.Lock()
		if liveQuotaInflight == fl {
			liveQuotaInflight = nil
		}
		if acc != nil &&
			cockpit.CurrentAccountEpoch() == key.epoch &&
			cockpit.QuotaCacheGeneration() == key.gen {
			liveQuotaCached = &liveQuotaCacheEntry{
				key:            key,
				acc:            cloneAccountQuota(acc),
				email:          email,
				upstreamProbed: upstreamProbed,
				expiresAt:      time.Now().Add(liveQuotaCacheTTL),
			}
		}
		liveQuotaCacheMu.Unlock()
		close(fl.done)
	}()

	fetched, err := fetcher(cockpit.LiveQuotaClient(), p.UpstreamBaseURL(port), token)
	if err != nil {
		if logWarn {
			slog.Warn("[Cockpit] live quota unavailable", "err", err)
		}
		return nil, "", true
	}
	acc = fetched
	email = fetched.Email
	return cloneAccountQuota(acc), email, true
}

// fetchQuotaPanelSnapshot builds the single-source-of-truth quota response used by
// /api/v1/cockpit/quotas, the quota guardian, and the threshold auto-switch engine,
// protected by singleflight + a short TTL cache invalidated by cockpit.InvalidateQuotaCache().
func fetchQuotaPanelSnapshot(p *proxy.Proxy, logWarn bool) (*cockpit.CockpitQuotaResponse, string, bool, error) {
	var port int
	var token string
	if p != nil {
		port, token = p.ActiveUpstream()
	}
	key := liveQuotaCacheKey{
		port:  port,
		token: token,
		epoch: cockpit.CurrentAccountEpoch(),
		gen:   cockpit.QuotaCacheGeneration(),
	}
	now := time.Now()

	quotaPanelCacheMu.Lock()
	if quotaPanelCached != nil && quotaPanelCached.key == key && now.Before(quotaPanelCached.expiresAt) {
		resp := cloneQuotaResponse(quotaPanelCached.resp)
		liveEmail := quotaPanelCached.liveEmail
		hasLive := quotaPanelCached.hasLive
		quotaPanelCacheMu.Unlock()
		return resp, liveEmail, hasLive, nil
	}
	if fl := quotaPanelInflight; fl != nil && fl.key == key {
		quotaPanelCacheMu.Unlock()
		<-fl.done
		return cloneQuotaResponse(fl.resp), fl.liveEmail, fl.hasLive, fl.err
	}
	fl := &quotaPanelFlight{
		key:  key,
		done: make(chan struct{}),
	}
	quotaPanelInflight = fl
	quotaPanelCacheMu.Unlock()

	var (
		resp      *cockpit.CockpitQuotaResponse
		liveEmail string
		hasLive   bool
		err       error
	)
	defer func() {
		fl.resp = resp
		fl.liveEmail = liveEmail
		fl.hasLive = hasLive
		fl.err = err

		quotaPanelCacheMu.Lock()
		if quotaPanelInflight == fl {
			quotaPanelInflight = nil
		}
		if err == nil && resp != nil &&
			cockpit.CurrentAccountEpoch() == key.epoch &&
			cockpit.QuotaCacheGeneration() == key.gen {
			quotaPanelCached = &quotaPanelCacheEntry{
				key:       key,
				resp:      cloneQuotaResponse(resp),
				liveEmail: liveEmail,
				hasLive:   hasLive,
				expiresAt: time.Now().Add(liveQuotaCacheTTL),
			}
		}
		quotaPanelCacheMu.Unlock()
		close(fl.done)
	}()

	live, email, upstreamProbed := fetchLiveQuota(p, logWarn)
	if email == "" && !upstreamProbed && p != nil {
		email, _, _ = p.GetActiveUserStatus()
	}
	built, buildErr := cockpit.BuildQuotaResponse(live, email)
	resp = built
	liveEmail = email
	hasLive = live != nil
	err = buildErr
	return cloneQuotaResponse(resp), liveEmail, hasLive, err
}
