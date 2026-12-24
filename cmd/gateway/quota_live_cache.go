package main

import (
	"errors"
	"log/slog"
	"strings"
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

type liveQuotaLastGoodEntry struct {
	proxy     *proxy.Proxy
	port      int
	token     string
	epoch     uint64
	acc       *cockpit.AccountQuota
	email     string
	expiresAt time.Time
}

type liveQuotaFlight struct {
	key              liveQuotaCacheKey
	done             chan struct{}
	acc              *cockpit.AccountQuota
	email            string
	upstreamProbed   bool
	signedOut        bool
	usedStaleBuckets bool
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
	liveQuotaLastGood       *liveQuotaLastGoodEntry
	liveQuotaInflight       *liveQuotaFlight
	quotaPanelCacheMu       sync.Mutex
	quotaPanelCached        *quotaPanelCacheEntry
	quotaPanelInflight      *quotaPanelFlight
	liveQuotaFetcher        = cockpit.FetchLiveQuota
	claimBankedQuotaResetFn = cockpit.ClaimBankedQuotaReset
	liveQuotaLastGoodTTL    = 2 * time.Minute
)

func cloneQuotaMetric(m *cockpit.QuotaMetric) *cockpit.QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	return &cp
}

func markQuotaMetricStale(m *cockpit.QuotaMetric) *cockpit.QuotaMetric {
	if m == nil {
		return nil
	}
	cp := *m
	cp.IsCachedFallback = true
	cp.IsStale = true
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

func markAccountQuotaStale(acc *cockpit.AccountQuota) *cockpit.AccountQuota {
	if acc == nil {
		return nil
	}
	cp := cloneAccountQuota(acc)
	cp.Claude5h = markQuotaMetricStale(cp.Claude5h)
	cp.ClaudeWeekly = markQuotaMetricStale(cp.ClaudeWeekly)
	cp.Gemini5h = markQuotaMetricStale(cp.Gemini5h)
	cp.GeminiWeekly = markQuotaMetricStale(cp.GeminiWeekly)
	cp.Gemini4Argon = markQuotaMetricStale(cp.Gemini4Argon)
	return cp
}

func hasDisplayableQuotaBuckets(acc *cockpit.AccountQuota) bool {
	if acc == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(acc.SubscriptionTier), "FREE") {
		return acc.GeminiWeekly != nil || acc.ClaudeWeekly != nil
	}
	return acc.Gemini5h != nil || acc.GeminiWeekly != nil || acc.Claude5h != nil || acc.ClaudeWeekly != nil
}

func lookupLastGoodLiveQuota(p *proxy.Proxy, port int, token string, epoch uint64, now time.Time) (*cockpit.AccountQuota, string, bool) {
	if p == nil {
		return nil, "", false
	}
	liveQuotaCacheMu.Lock()
	defer liveQuotaCacheMu.Unlock()
	lkg := liveQuotaLastGood
	if lkg == nil || lkg.proxy != p || lkg.epoch != epoch {
		return nil, "", false
	}
	if port > 0 && (lkg.port != port || lkg.token != token) {
		return nil, "", false
	}
	if !now.Before(lkg.expiresAt) || !hasDisplayableQuotaBuckets(lkg.acc) {
		return nil, "", false
	}
	return cloneAccountQuota(lkg.acc), lkg.email, true
}

func backfillStaleQuotaBucketsFromLastGood(p *proxy.Proxy, port int, token string, epoch uint64, acc *cockpit.AccountQuota, now time.Time) *cockpit.AccountQuota {
	if acc == nil || hasDisplayableQuotaBuckets(acc) {
		return nil
	}
	lkg, lkgEmail, ok := lookupLastGoodLiveQuota(p, port, token, epoch, now)
	if !ok || !strings.EqualFold(strings.TrimSpace(lkgEmail), strings.TrimSpace(acc.Email)) {
		return nil
	}
	cp := cloneAccountQuota(acc)
	if strings.EqualFold(strings.TrimSpace(cp.SubscriptionTier), "FREE") {
		cp.Claude5h = nil
		cp.Gemini5h = nil
		cp.ClaudeWeekly = markQuotaMetricStale(lkg.ClaudeWeekly)
		cp.GeminiWeekly = markQuotaMetricStale(lkg.GeminiWeekly)
	} else {
		cp.Claude5h = markQuotaMetricStale(lkg.Claude5h)
		cp.ClaudeWeekly = markQuotaMetricStale(lkg.ClaudeWeekly)
		cp.Gemini5h = markQuotaMetricStale(lkg.Gemini5h)
		cp.GeminiWeekly = markQuotaMetricStale(lkg.GeminiWeekly)
		cp.Gemini4Argon = markQuotaMetricStale(lkg.Gemini4Argon)
	}
	if !hasDisplayableQuotaBuckets(cp) {
		return nil
	}
	if lkg.UpdatedAt > 0 {
		cp.UpdatedAt = lkg.UpdatedAt
	}
	return cp
}

// applyLastGoodLiveQuotaFallback preserves the short-lived last-known-good live account
// on transient language-server hiccups within the same account epoch (marked stale so alerts,
// auto-switch, and token-estimate calibration never treat it as a fresh live reading).
// Explicit sign-out (ErrNoSignedInUser), account switches (epoch bump), and new upstream
// processes (port/token change) never reuse prior last-known-good data.
func applyLastGoodLiveQuotaFallback(p *proxy.Proxy, port int, token string, epoch uint64, resp *cockpit.CockpitQuotaResponse, signedOut bool) bool {
	if signedOut || resp == nil || resp.CurrentAccount != nil || p == nil {
		return false
	}
	if cockpit.CurrentAccountEpoch() != epoch {
		return false
	}
	now := time.Now()
	fallbackAcc, _, ok := lookupLastGoodLiveQuota(p, port, token, epoch, now)
	if !ok {
		return false
	}
	resp.CurrentAccount = markAccountQuotaStale(fallbackAcc)
	if fallbackAcc.UpdatedAt > 0 {
		resp.UpdatedAt = fallbackAcc.UpdatedAt
	}
	cockpit.ApplyQuotaTokenEstimatesReadOnly(resp, now)
	return true
}

func hasAnyStaleQuotaMetric(acc *cockpit.AccountQuota) bool {
	if acc == nil {
		return false
	}
	for _, m := range []*cockpit.QuotaMetric{acc.Claude5h, acc.ClaudeWeekly, acc.Gemini5h, acc.GeminiWeekly, acc.Gemini4Argon} {
		if m != nil && (m.IsStale || m.IsCachedFallback) {
			return true
		}
	}
	return false
}

func updateLiveQuotaCacheAfterClaim(p *proxy.Proxy, live *cockpit.AccountQuota) {
	if live == nil {
		return
	}
	var port int
	var token string
	if p != nil {
		port, token = p.ActiveUpstream()
	}
	liveQuotaCacheMu.Lock()
	// Bump the shared quota cache generation under liveQuotaCacheMu so no concurrent
	// fetchLiveQuotaDetailed can observe newGen before liveQuotaCached is seeded and
	// launch a newGen upstream probe that overwrites the post-claim snapshot.
	cockpit.InvalidateQuotaCache()
	epoch := cockpit.CurrentAccountEpoch()
	newGen := cockpit.QuotaCacheGeneration()
	now := time.Now()
	if !hasAnyStaleQuotaMetric(live) && hasDisplayableQuotaBuckets(live) {
		if liveQuotaCached != nil &&
			liveQuotaCached.key.epoch == epoch &&
			(port == 0 || (liveQuotaCached.key.port == port && liveQuotaCached.key.token == token)) {
			liveQuotaCached.key.gen = newGen
			liveQuotaCached.acc = cloneAccountQuota(live)
			liveQuotaCached.email = live.Email
			liveQuotaCached.expiresAt = now.Add(liveQuotaCacheTTL)
		} else if port > 0 {
			liveQuotaCached = &liveQuotaCacheEntry{
				key: liveQuotaCacheKey{
					port:  port,
					token: token,
					epoch: epoch,
					gen:   newGen,
				},
				acc:            cloneAccountQuota(live),
				email:          live.Email,
				upstreamProbed: true,
				expiresAt:      now.Add(liveQuotaCacheTTL),
			}
		}
	} else if liveQuotaCached != nil &&
		liveQuotaCached.key.epoch == epoch &&
		(port == 0 || (liveQuotaCached.key.port == port && liveQuotaCached.key.token == token)) {
		liveQuotaCached = nil
	}
	if p != nil && hasDisplayableQuotaBuckets(live) {
		liveQuotaLastGood = &liveQuotaLastGoodEntry{
			proxy:     p,
			port:      port,
			token:     token,
			epoch:     epoch,
			acc:       cloneAccountQuota(live),
			email:     live.Email,
			expiresAt: now.Add(liveQuotaLastGoodTTL),
		}
	}
	liveQuotaCacheMu.Unlock()

	quotaPanelCacheMu.Lock()
	if quotaPanelCached != nil && quotaPanelCached.key.gen < newGen {
		quotaPanelCached = nil
	}
	quotaPanelCacheMu.Unlock()
}

func resetLiveQuotaCachesForTest() {
	liveQuotaCacheMu.Lock()
	liveQuotaCached = nil
	liveQuotaLastGood = nil
	liveQuotaCacheMu.Unlock()

	quotaPanelCacheMu.Lock()
	quotaPanelCached = nil
	quotaPanelCacheMu.Unlock()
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
	acc, email, probed, _, _ := fetchLiveQuotaDetailed(p, logWarn)
	return acc, email, probed
}

func fetchLiveQuotaDetailed(p *proxy.Proxy, logWarn bool) (*cockpit.AccountQuota, string, bool, bool, bool) {
	if p == nil {
		return nil, "", false, false, false
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, "", false, false, false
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
		return acc, email, probed, false, false
	}
	if fl := liveQuotaInflight; fl != nil && fl.key == key {
		liveQuotaCacheMu.Unlock()
		<-fl.done
		return cloneAccountQuota(fl.acc), fl.email, fl.upstreamProbed, fl.signedOut, fl.usedStaleBuckets
	}
	fl := &liveQuotaFlight{
		key:  key,
		done: make(chan struct{}),
	}
	liveQuotaInflight = fl
	fetcher := liveQuotaFetcher
	liveQuotaCacheMu.Unlock()

	var (
		acc              *cockpit.AccountQuota
		email            string
		upstreamProbed   = true
		signedOut        bool
		usedStaleBuckets bool
	)
	defer func() {
		fl.acc = acc
		fl.email = email
		fl.upstreamProbed = upstreamProbed
		fl.signedOut = signedOut
		fl.usedStaleBuckets = usedStaleBuckets

		hadSignedIn := false
		liveQuotaCacheMu.Lock()
		if liveQuotaInflight == fl {
			liveQuotaInflight = nil
		}
		nowAfter := time.Now()
		currentEpoch := cockpit.CurrentAccountEpoch()
		currentGen := cockpit.QuotaCacheGeneration()
		if signedOut {
			if liveQuotaCached != nil && liveQuotaCached.key.port == port && liveQuotaCached.key.token == token {
				liveQuotaCached = nil
			}
			if liveQuotaLastGood != nil && liveQuotaLastGood.proxy == p {
				hadSignedIn = true
				liveQuotaLastGood = nil
			}
		} else if acc != nil && currentEpoch == key.epoch {
			if !usedStaleBuckets && hasDisplayableQuotaBuckets(acc) {
				if currentGen == key.gen {
					liveQuotaLastGood = &liveQuotaLastGoodEntry{
						proxy:     p,
						port:      port,
						token:     token,
						epoch:     key.epoch,
						acc:       cloneAccountQuota(acc),
						email:     email,
						expiresAt: nowAfter.Add(liveQuotaLastGoodTTL),
					}
					liveQuotaCached = &liveQuotaCacheEntry{
						key:            key,
						acc:            cloneAccountQuota(acc),
						email:          email,
						upstreamProbed: upstreamProbed,
						expiresAt:      nowAfter.Add(liveQuotaCacheTTL),
					}
				}
			} else if liveQuotaLastGood != nil && liveQuotaLastGood.proxy == p &&
				!strings.EqualFold(liveQuotaLastGood.email, email) {
				// Active email changed even though buckets were absent; never keep the old email's LKG.
				liveQuotaLastGood = nil
			}
		}
		liveQuotaCacheMu.Unlock()
		if hadSignedIn {
			cockpit.BumpAccountEpoch()
		}
		close(fl.done)
	}()

	fetched, err := fetcher(cockpit.LiveQuotaClient(), p.UpstreamBaseURL(port), token)
	if err != nil {
		if errors.Is(err, cockpit.ErrNoSignedInUser) {
			signedOut = true
		}
		if logWarn {
			slog.Warn("[Cockpit] live quota unavailable", "err", err)
		}
		return nil, "", true, signedOut, false
	}
	acc = fetched
	email = fetched.Email
	if !hasDisplayableQuotaBuckets(acc) {
		if backfilled := backfillStaleQuotaBucketsFromLastGood(p, port, token, key.epoch, acc, time.Now()); backfilled != nil {
			acc = backfilled
			usedStaleBuckets = true
		}
	}
	return cloneAccountQuota(acc), email, true, false, usedStaleBuckets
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
		resp              *cockpit.CockpitQuotaResponse
		liveEmail         string
		hasLive           bool
		err               error
		upstreamProbed    bool
		usedStaleFallback bool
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
		// Never negative-cache empty current_account snapshots or stale LKG/degraded fallbacks
		// so the next request probes upstream immediately once the language server recovers.
		shouldCache := err == nil &&
			resp != nil &&
			resp.CurrentAccount != nil &&
			hasDisplayableQuotaBuckets(resp.CurrentAccount) &&
			!usedStaleFallback &&
			(hasLive || !upstreamProbed) &&
			cockpit.CurrentAccountEpoch() == key.epoch &&
			cockpit.QuotaCacheGeneration() == key.gen
		if shouldCache {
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

	live, email, probed, signedOut, usedStaleBuckets := fetchLiveQuotaDetailed(p, logWarn)
	upstreamProbed = probed
	if email == "" && !probed && !signedOut && p != nil {
		email, _, _ = p.GetActiveUserStatus()
	}
	built, buildErr := cockpit.BuildQuotaResponse(live, email)
	usedStaleFallback = usedStaleBuckets
	if buildErr == nil && built != nil && built.CurrentAccount == nil && !signedOut {
		if applyLastGoodLiveQuotaFallback(p, port, token, key.epoch, built, signedOut) {
			usedStaleFallback = true
		}
	}
	resp = built
	liveEmail = email
	hasLive = live != nil && !usedStaleFallback
	err = buildErr
	return cloneQuotaResponse(resp), liveEmail, hasLive, err
}
