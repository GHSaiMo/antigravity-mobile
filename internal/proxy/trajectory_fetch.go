package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// CancelCascadeStep invokes Antigravity LanguageServer's CancelCascadeSteps RPC to terminate a specific background step.
func (p *Proxy) CancelCascadeStep(cascadeID string, stepIndex int, port int, token string) error {
	return p.CancelCascadeStepContext(context.Background(), cascadeID, stepIndex, port, token)
}

// CancelCascadeStepContext is the context-aware variant of CancelCascadeStep.
func (p *Proxy) CancelCascadeStepContext(ctx context.Context, cascadeID string, stepIndex int, port int, token string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if port == 0 {
		return fmt.Errorf("no active Antigravity upstream")
	}

	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`,"stepIndices":[`)
	buf.WriteString(strconv.Itoa(stepIndex))
	buf.WriteString(`]}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/CancelCascadeSteps")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("CancelCascadeSteps returned status %d: %s", resp.StatusCode, string(respBody))
	}
	drainResponseBody(resp.Body)

	return nil
}

// ErrUpstreamCascadeNotFound indicates upstream confirmed that a cascade/trajectory no longer exists.
var ErrUpstreamCascadeNotFound = errors.New("upstream cascade not found")

type upstreamNotFoundError struct {
	msg string
}

func (e *upstreamNotFoundError) Error() string { return e.msg }
func (e *upstreamNotFoundError) Unwrap() error { return ErrUpstreamCascadeNotFound }

// isUpstreamNotFoundResponse reports whether an upstream HTTP error response definitively signals
// that the requested cascade trajectory does not exist (as opposed to transient 5xx/timeouts or
// a missing HTTP route returning generic "404 page not found").
func isUpstreamNotFoundResponse(statusCode int, body []byte) bool {
	if statusCode < 400 {
		return false
	}
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return false
	}
	if len(trimmed) > 4096 {
		trimmed = trimmed[:4096]
	}
	if trimmed[0] == '{' {
		var obj struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Error   string `json:"error"`
		}
		if json.Unmarshal(trimmed, &obj) == nil {
			if strings.EqualFold(strings.TrimSpace(obj.Code), "not_found") {
				return true
			}
			lower := strings.ToLower(obj.Message + " " + obj.Error)
			if strings.Contains(lower, "cascade not found") ||
				strings.Contains(lower, "trajectory not found") ||
				strings.Contains(lower, "conversation not found") ||
				strings.Contains(lower, "cascade does not exist") ||
				strings.Contains(lower, "trajectory does not exist") ||
				strings.Contains(lower, "conversation does not exist") ||
				strings.Contains(lower, "trajectory has been deleted") ||
				strings.Contains(lower, "no such file or directory") {
				return true
			}
		}
	}
	lower := strings.ToLower(string(trimmed))
	return strings.Contains(lower, `"not_found"`) ||
		strings.Contains(lower, "cascade not found") ||
		strings.Contains(lower, "trajectory not found") ||
		strings.Contains(lower, "conversation not found") ||
		strings.Contains(lower, "cascade does not exist") ||
		strings.Contains(lower, "trajectory does not exist") ||
		strings.Contains(lower, "conversation does not exist") ||
		strings.Contains(lower, "trajectory has been deleted") ||
		strings.Contains(lower, "no such file or directory")
}

func (p *Proxy) hasLocalConversationDiskFile(cascadeID string) bool {
	if p == nil || !cascadeIDRe.MatchString(cascadeID) {
		return false
	}
	for _, agDir := range p.antigravityHomeCandidates() {
		convDir := filepath.Join(agDir, "conversations")
		for _, ext := range []string{".db", ".pb"} {
			if fi, err := os.Stat(filepath.Join(convDir, cascadeID+ext)); err == nil && !fi.IsDir() && fi.Size() > 0 {
				return true
			}
		}
	}
	return false
}

// maybeEvictNotFoundCascade self-heals stale summaries/badges when upstream confirms a cascade
// no longer exists (e.g. a transient session created and deleted externally by raft.build).
func (p *Proxy) maybeEvictNotFoundCascade(cascadeID string) {
	if p == nil || cascadeID == "" || isCascadeRecentlyMutated(cascadeID) {
		return
	}
	if !p.IsCloudCascade(cascadeID) && p.hasLocalConversationDiskFile(cascadeID) {
		return
	}
	p.evictExternallyDeletedCascades([]string{cascadeID}, true)
}

func (p *Proxy) fetchUpstreamTrajectory(cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	return p.fetchUpstreamTrajectoryWithContext(context.Background(), cascadeID, port, token)
}

// isCachedTrajectoryFreshAgainstRawSummary reports whether a cached non-running trajectory entry
// still matches the latest summary observed in summariesHub / allTrajectories. When an external
// trigger (desktop --reuse-conversation automation, /schedule cron, or desktop follow-up) advances
// status, stepCount, or lastModifiedTime, returning false bypasses the 60s idle cache immediately.
func isCachedTrajectoryFreshAgainstRawSummary(rawSummary json.RawMessage, fetchedAt time.Time, data *upstreamTrajectoryResp) bool {
	if len(rawSummary) == 0 || data == nil {
		return true
	}
	var sum summaryFreshnessProbe
	if json.Unmarshal(rawSummary, &sum) != nil {
		return true
	}
	if sum.Status == "CASCADE_RUN_STATUS_RUNNING" {
		return false
	}
	if sum.Status != "" && data.Status != "" && sum.Status != data.Status {
		return false
	}
	if strings.TrimSpace(sum.LastModifiedTime) != "" {
		if modT, err := parseTime(sum.LastModifiedTime); err == nil && modT.After(fetchedAt) {
			return false
		}
	}
	cachedSteps := len(data.Trajectory.Steps)
	if data.NumTotalSteps > cachedSteps {
		cachedSteps = data.NumTotalSteps
	}
	if sum.StepCount > 0 && sum.StepCount != cachedSteps {
		return false
	}
	return true
}

func (p *Proxy) fetchUpstreamTrajectoryWithContext(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	if IsDeletedCascade(cascadeID) {
		return nil, fmt.Errorf("cascade trajectory %s has been deleted", cascadeID)
	}

	tc := defaultTrajCache
	// Status-aware TTL: completed sessions rarely change, so cache them longer.
	// But if the cascade was just mutated (send/revert/cancel/interaction), bypass idle TTLs
	// so upstream commit lag never gets pinned in cache for 60s.
	maxAge := 800 * time.Millisecond
	if isCascadeRecentlyMutated(cascadeID) {
		maxAge = 250 * time.Millisecond
	} else {
		var cachedData *upstreamTrajectoryResp
		var cachedAt time.Time
		tc.trajCacheMu.RLock()
		if cached, ok := tc.trajCache[cascadeID]; ok && cached.port == port {
			cachedData = cached.data
			cachedAt = cached.fetchedAt
			if cached.data.Status != "" && cached.data.Status != "CASCADE_RUN_STATUS_RUNNING" {
				hasTitle := (cached.data.Trajectory.Annotations != nil && cached.data.Trajectory.Annotations.Title != "") ||
					cached.data.Trajectory.Summary != ""
				if hasTitle && len(cached.data.Trajectory.Steps) > 0 {
					maxAge = 60 * time.Second
				} else {
					maxAge = 5 * time.Second
				}
			}
		}
		tc.trajCacheMu.RUnlock()

		if p != nil && cachedData != nil && maxAge > 800*time.Millisecond {
			if rawSummary := p.LookupSummaryRaw(cascadeID); len(rawSummary) > 0 {
				if !isCachedTrajectoryFreshAgainstRawSummary(rawSummary, cachedAt, cachedData) {
					maxAge = 0
				}
			}
		}
	}

	resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, maxAge)
	// Fallback: If not found or empty steps, try loading from disk via LoadTrajectory and retry once.
	// Skip pointless LoadTrajectory retries for cloud conversations (which have no local disk store)
	// or when the trajectory was already loaded but exceeded our size cap.
	if (err != nil || (resp != nil && len(resp.Trajectory.Steps) == 0)) &&
		!errors.Is(err, errUpstreamTrajectoryTooLarge) &&
		!p.IsCloudCascade(cascadeID) &&
		!p.IsRemoteControlCascade(cascadeID) &&
		port > 0 {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		loadErr := p.LoadTrajectoryContext(ctx, cascadeID, port, token)
		if loadErr == nil {
			tc.trajCacheMu.Lock()
			delete(tc.trajCache, cascadeID)
			tc.trajCacheMu.Unlock()
			trajFlights.forget(cascadeID)
			if retryResp, retryErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, 0); retryErr == nil && retryResp != nil {
				return retryResp, nil
			}
		} else if errors.Is(err, ErrUpstreamCascadeNotFound) && errors.Is(loadErr, ErrUpstreamCascadeNotFound) {
			p.maybeEvictNotFoundCascade(cascadeID)
		}
	} else if err != nil && (p.IsCloudCascade(cascadeID) || p.IsRemoteControlCascade(cascadeID)) && errors.Is(err, ErrUpstreamCascadeNotFound) {
		p.maybeEvictNotFoundCascade(cascadeID)
	}
	return resp, err
}

func (p *Proxy) lookupCascadeTitle(cascadeID string, port int, token string) string {
	if cascadeID == "" {
		return ""
	}

	defaultTrajCache.cascadeTitlesMu.RLock()
	cachedTitle, ok := defaultTrajCache.cascadeTitles[cascadeID]
	isFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()

	if ok && !isFallback && cachedTitle != "" && cachedTitle != "未命名会话" {
		return cachedTitle
	}

	if t := readAnnotationTitle(cascadeID); t != "" && t != "未命名会话" {
		setCachedCascadeTitle(cascadeID, t)
		return t
	}

	if port > 0 {
		defaultTrajCache.cascadeTitlesMu.RLock()
		lastFetch := defaultTrajCache.lastTitlesFetchTime
		defaultTrajCache.cascadeTitlesMu.RUnlock()

		// Rate limit: do not re-scan all trajectories if checked within the last 5 seconds
		if time.Since(lastFetch) >= 5*time.Second {
			summaries, err := p.fetchTrajectoriesSummaryWithTitles(port, token)
			defaultTrajCache.cascadeTitlesMu.Lock()
			defaultTrajCache.lastTitlesFetchTime = time.Now()
			if err == nil && len(summaries) > 0 {
				if defaultTrajCache.cascadeTitleFallback == nil {
					defaultTrajCache.cascadeTitleFallback = make(map[string]bool)
				}
				if len(defaultTrajCache.cascadeTitles) > maxCascadeTitlesSize {
					count := 0
					for k := range defaultTrajCache.cascadeTitles {
						delete(defaultTrajCache.cascadeTitles, k)
						delete(defaultTrajCache.cascadeTitleFallback, k)
						count++
						if count >= maxCascadeTitlesSize/4 {
							break
						}
					}
				}
				for cid, t := range summaries {
					if t != "" && t != "未命名会话" {
						defaultTrajCache.cascadeTitles[cid] = t
						delete(defaultTrajCache.cascadeTitleFallback, cid)
					}
				}
				newTitle := defaultTrajCache.cascadeTitles[cascadeID]
				newIsFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
				defaultTrajCache.cascadeTitlesMu.Unlock()
				if !newIsFallback && newTitle != "" && newTitle != "未命名会话" {
					return newTitle
				}
			} else {
				defaultTrajCache.cascadeTitlesMu.Unlock()
			}
		}
	}

	// Fallback to cached trajectory first user prompt (never overwrites an authoritative title).
	defaultTrajCache.trajCacheMu.RLock()
	entry, hasEntry := defaultTrajCache.trajCache[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	if hasEntry && entry != nil && entry.data != nil {
		for _, s := range entry.data.Trajectory.Steps {
			if s.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
				if t := extractTitleFromUserInput(s); t != "" && t != "未命名会话" {
					setCachedCascadeTitleFallback(cascadeID, t)
					return t
				}
			}
		}
	}

	if ok && cachedTitle != "" && cachedTitle != "未命名会话" {
		return cachedTitle
	}
	return ""
}

// LoadTrajectory asks upstream language_server to load a historical cascade into memory.
func (p *Proxy) LoadTrajectory(cascadeID string, port int, token string) error {
	return p.LoadTrajectoryContext(context.Background(), cascadeID, port, token)
}

// LoadTrajectoryContext is the context-aware variant of LoadTrajectory.
func (p *Proxy) LoadTrajectoryContext(ctx context.Context, cascadeID string, port int, token string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if cascadeID == "" || port == 0 {
		return fmt.Errorf("invalid cascadeId or port")
	}
	if p.IsCloudCascade(cascadeID) || p.IsRemoteControlCascade(cascadeID) {
		return fmt.Errorf("remote cascade %s is not stored on local disk", cascadeID)
	}

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/LoadTrajectory")
	payload, _ := json.Marshal(map[string]string{"cascadeId": cascadeID})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	client := p.shortClient
	if client == nil {
		client = fallbackUpstreamHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := fmt.Sprintf("upstream LoadTrajectory returned %d: %s", resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return &upstreamNotFoundError{msg: msg}
		}
		return errors.New(msg)
	}
	drainResponseBody(resp.Body)

	return nil
}

// defaultMaxHistoricalSync bounds how many historical conversation DBs are eagerly
// loaded into language_server memory on startup/reconnect. Antigravity 2.35.0 keeps
// unlimited local history by default, so preloading only the newest sessions avoids
// unbounded memory bloat and startup stalls; older sessions still load lazily on demand
// via FetchTrajectory -> LoadTrajectory.
const defaultMaxHistoricalSync = 200

func maxHistoricalSyncLimit() int {
	raw := strings.TrimSpace(os.Getenv("MGY_MAX_HISTORICAL_SYNC"))
	if raw == "" {
		return defaultMaxHistoricalSync
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return defaultMaxHistoricalSync
	}
	return n
}

// resetHistoricalSyncStateIfActive resets global historical sync state only if (port, token)
// still matches the active upstream, preventing a slow or stale reconnect/rescan caller from
// wiping a newer instance's historical sync progress.
func (p *Proxy) resetHistoricalSyncStateIfActive(port int, token string) bool {
	if !p.IsActiveUpstream(port, token) {
		return false
	}
	defaultTrajCache.loadedCascadesMu.Lock()
	defer defaultTrajCache.loadedCascadesMu.Unlock()
	if !p.IsActiveUpstream(port, token) {
		return false
	}
	defaultTrajCache.loadedCascades = make(map[string]bool)
	defaultTrajCache.lastSyncedPort = 0
	defaultTrajCache.lastSyncedToken = ""
	defaultTrajCache.syncGen++
	return true
}

// SyncHistoricalTrajectories scans ~/.gemini/antigravity/conversations for historical session DBs
// and eagerly preloads the most recent sessions (capped by MGY_MAX_HISTORICAL_SYNC, default 200)
// into upstream language_server memory. Older sessions remain lazily loaded on demand via LoadTrajectory.
func (p *Proxy) SyncHistoricalTrajectories(port int, token string) error {
	return p.syncHistoricalTrajectories(port, token, false)
}

func (p *Proxy) syncHistoricalTrajectories(port int, token string, requireActive bool) error {
	if port <= 0 {
		return fmt.Errorf("upstream port not set")
	}
	if requireActive && !p.IsActiveUpstream(port, token) {
		return nil
	}

	// Single-flight coalescing per upstream (port, token): if another goroutine is already syncing
	// this exact instance (e.g., updateUpstream + handleGetAllCascadeTrajectories racing on reconnect),
	// wait for it. Re-check active upstream under loadedCascadesMu to close the pre-entry TOCTOU window.
	defaultTrajCache.loadedCascadesMu.Lock()
	if requireActive && !p.IsActiveUpstream(port, token) {
		defaultTrajCache.loadedCascadesMu.Unlock()
		return nil
	}
	if defaultTrajCache.syncingPort == port && defaultTrajCache.syncingToken == token && defaultTrajCache.syncingDone != nil {
		waitCh := defaultTrajCache.syncingDone
		defaultTrajCache.loadedCascadesMu.Unlock()
		<-waitCh
		return nil
	}
	if port != defaultTrajCache.lastSyncedPort || defaultTrajCache.lastSyncedToken != token {
		defaultTrajCache.syncGen++
		defaultTrajCache.loadedCascades = make(map[string]bool)
		defaultTrajCache.lastSyncedPort = port
		defaultTrajCache.lastSyncedToken = token
	}
	gen := defaultTrajCache.syncGen
	done := make(chan struct{})
	defaultTrajCache.syncingPort = port
	defaultTrajCache.syncingToken = token
	defaultTrajCache.syncingDone = done
	defaultTrajCache.loadedCascadesMu.Unlock()

	defer func() {
		defaultTrajCache.loadedCascadesMu.Lock()
		if defaultTrajCache.syncingDone == done {
			defaultTrajCache.syncingPort = 0
			defaultTrajCache.syncingToken = ""
			defaultTrajCache.syncingDone = nil
		}
		defaultTrajCache.loadedCascadesMu.Unlock()
		close(done)
	}()

	isStillCurrentLocked := func() bool {
		if defaultTrajCache.lastSyncedPort != port || defaultTrajCache.syncGen != gen {
			return false
		}
		return !requireActive || p.IsActiveUpstream(port, token)
	}
	isStillCurrent := func() bool {
		if requireActive && !p.IsActiveUpstream(port, token) {
			return false
		}
		defaultTrajCache.loadedCascadesMu.RLock()
		ok := defaultTrajCache.lastSyncedPort == port && defaultTrajCache.syncGen == gen
		defaultTrajCache.loadedCascadesMu.RUnlock()
		return ok
	}

	limit := maxHistoricalSyncLimit()
	if limit == 0 {
		return nil
	}

	convDir := p.resolveAntigravitySubPath("conversations")
	if convDir == "" {
		return fmt.Errorf("cannot resolve antigravity conversations directory")
	}
	entries, err := os.ReadDir(convDir)
	if err != nil {
		return err
	}

	type historicalCandidate struct {
		cascadeID string
		modTime   time.Time
	}
	defaultTrajCache.loadedCascadesMu.Lock()
	if !isStillCurrentLocked() {
		defaultTrajCache.loadedCascadesMu.Unlock()
		return nil
	}
	alreadyLoaded := make(map[string]bool, len(defaultTrajCache.loadedCascades))
	for k, v := range defaultTrajCache.loadedCascades {
		if v {
			alreadyLoaded[k] = true
		}
	}
	defaultTrajCache.loadedCascadesMu.Unlock()

	hiddenLocalIDs := p.loadLocalHiddenCascadeIDsForMode(context.Background(), p.getAntigravityDBPath(), p.isActiveUpstreamCLISnapshot())

	var candidates []historicalCandidate
	var preSkipped []string
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".db") {
			continue
		}
		cascadeID := strings.TrimSuffix(name, ".db")
		if alreadyLoaded[cascadeID] || IsDeletedCascade(cascadeID) {
			continue
		}

		// Skip known subagents and hidden/one-shot CLI tasks so batch `agy -p` runs never
		// consume the eager preload budget or resurrect hidden entries into upstream RAM.
		if hiddenLocalIDs[cascadeID] {
			preSkipped = append(preSkipped, cascadeID)
			continue
		}

		// Skip archived sessions so high-volume archived workspaces never consume the eager preload
		// budget and starve active conversations in other workspaces. Archived sessions still appear
		// via JetboxSubscribeToSummaries and load on demand via LoadTrajectory when opened.
		if archived, found := readAnnotationArchived(cascadeID); found && archived {
			preSkipped = append(preSkipped, cascadeID)
			continue
		}

		info, err := entry.Info()
		if err != nil {
			continue
		}

		if info.Size() == 0 {
			continue
		}

		// Empty session schemas are exactly 48KB (49152 bytes) with 0 steps.
		// If older than 15 minutes and <= 49152 bytes, skip loading old empty drafts.
		if info.Size() <= 49152 && time.Since(info.ModTime()) > 15*time.Minute {
			preSkipped = append(preSkipped, cascadeID)
			continue
		}

		candidates = append(candidates, historicalCandidate{
			cascadeID: cascadeID,
			modTime:   info.ModTime(),
		})
	}
	if len(preSkipped) > 0 {
		defaultTrajCache.loadedCascadesMu.Lock()
		if !isStillCurrentLocked() {
			defaultTrajCache.loadedCascadesMu.Unlock()
			return nil
		}
		if defaultTrajCache.loadedCascades == nil {
			defaultTrajCache.loadedCascades = make(map[string]bool)
		}
		for _, cid := range preSkipped {
			defaultTrajCache.loadedCascades[cid] = true
		}
		defaultTrajCache.loadedCascadesMu.Unlock()
	}

	if len(candidates) == 0 || !isStillCurrent() {
		return nil
	}

	sort.Slice(candidates, func(i, j int) bool {
		if !candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].modTime.After(candidates[j].modTime)
		}
		return candidates[i].cascadeID < candidates[j].cascadeID
	})

	totalCandidates := len(candidates)
	if totalCandidates > limit {
		skipped := candidates[limit:]
		candidates = candidates[:limit]
		// Mark deferred older sessions as processed for this port so repeated calls do not keep
		// loading older batches; opening any of them still triggers on-demand LoadTrajectory.
		defaultTrajCache.loadedCascadesMu.Lock()
		if !isStillCurrentLocked() {
			defaultTrajCache.loadedCascadesMu.Unlock()
			return nil
		}
		if defaultTrajCache.loadedCascades == nil {
			defaultTrajCache.loadedCascades = make(map[string]bool)
		}
		for _, s := range skipped {
			defaultTrajCache.loadedCascades[s.cascadeID] = true
		}
		defaultTrajCache.loadedCascadesMu.Unlock()
		slog.Info("[Proxy] Capping eager historical trajectory sync to newest sessions; older sessions load on demand",
			"syncing", limit, "total", totalCandidates)
	} else if verboseRPC {
		slog.Info(fmt.Sprintf("[Proxy] Syncing %d historical trajectories into upstream language_server...", totalCandidates))
	}

	concurrency := 2
	if concurrency > len(candidates) {
		concurrency = len(candidates)
	}

	workCh := make(chan string, len(candidates))
	for _, cand := range candidates {
		workCh <- cand.cascadeID
	}
	close(workCh)

	// Collect successful loads via a buffered channel to batch-write under a single lock.
	// Abort remaining eager preloads immediately if upstream switches/disconnects or encounters
	// >= 4 consecutive errors/timeouts so a stale or overloaded language_server is never hammered.
	successCh := make(chan string, len(candidates))
	var consecutiveErrs atomic.Int32
	var aborted atomic.Bool
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		safeGo("trajectory.syncHistoricalWorker", func() {
			defer wg.Done()
			for cid := range workCh {
				if aborted.Load() || consecutiveErrs.Load() >= 4 {
					return
				}
				if !isStillCurrent() {
					aborted.Store(true)
					return
				}
				err := p.LoadTrajectory(cid, port, token)
				if err == nil {
					consecutiveErrs.Store(0)
					successCh <- cid
				} else {
					if !isStillCurrent() {
						aborted.Store(true)
						return
					}
					nErr := consecutiveErrs.Add(1)
					if nErr == 4 {
						slog.Warn("[Proxy] Aborting remaining eager historical trajectory preload due to upstream pressure; sessions will load on demand", "port", port, "err", err)
					} else if verboseRPC {
						slog.Warn(fmt.Sprintf("[Proxy] Failed to load historical trajectory %s", cid), "err", err)
					}
				}
			}
		})
	}
	wg.Wait()
	close(successCh)

	// Batch-write all successes under a single lock acquisition instead of per-item locking.
	defaultTrajCache.loadedCascadesMu.Lock()
	if isStillCurrentLocked() {
		if defaultTrajCache.loadedCascades == nil {
			defaultTrajCache.loadedCascades = make(map[string]bool)
		}
		for cid := range successCh {
			defaultTrajCache.loadedCascades[cid] = true
		}
	}
	defaultTrajCache.loadedCascadesMu.Unlock()

	if verboseRPC && !aborted.Load() {
		slog.Info("[Proxy] Finished syncing historical trajectories")
	}
	return nil
}

type recentConversationSummary struct {
	ID           string
	Title        string
	LastModified time.Time
}

func (p *Proxy) fetchRecentConversationSummaries(port int, token string) ([]recentConversationSummary, error) {
	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		return nil, err
	}

	var data struct {
		TrajectorySummaries map[string]struct {
			Summary          string `json:"summary"`
			LastModifiedTime string `json:"lastModifiedTime"`
			CreatedTime      string `json:"createdTime"`
			Annotations      *struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}

	items := make([]recentConversationSummary, 0, len(data.TrajectorySummaries))
	for id, sum := range data.TrajectorySummaries {
		t := ""
		if sum.Annotations != nil && sum.Annotations.Title != "" {
			t = sum.Annotations.Title
		} else if sum.Summary != "" {
			t = sum.Summary
		}
		if t == "" {
			continue
		}
		var lm time.Time
		if sum.LastModifiedTime != "" {
			lm, _ = parseTime(sum.LastModifiedTime)
		}
		if lm.IsZero() && sum.CreatedTime != "" {
			lm, _ = parseTime(sum.CreatedTime)
		}
		items = append(items, recentConversationSummary{
			ID:           id,
			Title:        t,
			LastModified: lm,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].LastModified.Equal(items[j].LastModified) {
			return items[i].LastModified.After(items[j].LastModified)
		}
		return items[i].ID < items[j].ID
	})
	return items, nil
}

func (p *Proxy) fetchTrajectoriesSummaryWithTitles(port int, token string) (map[string]string, error) {
	raw, err := p.fetchAllTrajectoriesRaw(context.Background(), port, token)
	if err != nil {
		return nil, err
	}

	var data struct {
		TrajectorySummaries map[string]struct {
			Summary     string `json:"summary"`
			Annotations *struct {
				Title string `json:"title"`
			} `json:"annotations"`
		} `json:"trajectorySummaries"`
	}

	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}

	result := make(map[string]string)
	for id, sum := range data.TrajectorySummaries {
		t := ""
		if sum.Annotations != nil && sum.Annotations.Title != "" {
			t = sum.Annotations.Title
		} else if sum.Summary != "" {
			t = sum.Summary
		}
		if t != "" {
			result[id] = t
		}
	}
	return result, nil
}

// TrajectoryFetchProgress reports incremental progress while a cold or multi-page trajectory
// is being fetched from the upstream language_server.
type TrajectoryFetchProgress struct {
	Stage         string
	Percent       int
	LoadedSteps   int
	ExpectedSteps int
	BytesLoaded   int64
}

type trajectoryProgressHub struct {
	mu   sync.RWMutex
	subs map[string]map[chan TrajectoryFetchProgress]struct{}
}

var defaultTrajectoryProgressHub = &trajectoryProgressHub{
	subs: make(map[string]map[chan TrajectoryFetchProgress]struct{}),
}

func (h *trajectoryProgressHub) subscribe(cascadeID string) (<-chan TrajectoryFetchProgress, func()) {
	ch := make(chan TrajectoryFetchProgress, 16)
	h.mu.Lock()
	if h.subs[cascadeID] == nil {
		h.subs[cascadeID] = make(map[chan TrajectoryFetchProgress]struct{})
	}
	h.subs[cascadeID][ch] = struct{}{}
	h.mu.Unlock()
	return ch, func() {
		h.mu.Lock()
		if m := h.subs[cascadeID]; m != nil {
			delete(m, ch)
			if len(m) == 0 {
				delete(h.subs, cascadeID)
			}
		}
		h.mu.Unlock()
	}
}

func (h *trajectoryProgressHub) publish(cascadeID string, p TrajectoryFetchProgress) {
	if cascadeID == "" {
		return
	}
	h.mu.RLock()
	m := h.subs[cascadeID]
	if len(m) == 0 {
		h.mu.RUnlock()
		return
	}
	for ch := range m {
		select {
		case ch <- p:
		default:
			// Drop oldest if subscriber is slow so we never block upstream I/O.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- p:
			default:
			}
		}
	}
	h.mu.RUnlock()
}

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAge(cascadeID string, port int, token string, maxAge time.Duration) (*upstreamTrajectoryResp, error) {
	return p.fetchUpstreamTrajectoryWithMaxAgeContext(context.Background(), cascadeID, port, token, maxAge)
}

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAgeContext(ctx context.Context, cascadeID string, port int, token string, maxAge time.Duration) (*upstreamTrajectoryResp, error) {
	return p.fetchUpstreamTrajectoryWithMaxAgeHintContext(ctx, cascadeID, port, token, maxAge, watcherTailPatchHint{})
}

const watcherTailFlightPrefix = "watcher-tail:"

func (p *Proxy) fetchUpstreamTrajectoryWithMaxAgeHintContext(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	maxAge time.Duration,
	hint watcherTailPatchHint,
) (*upstreamTrajectoryResp, error) {
	if IsDeletedCascade(cascadeID) {
		return nil, fmt.Errorf("cascade trajectory %s has been deleted", cascadeID)
	}
	// 当已有活跃前端订阅 StreamAgentStateUpdates 时，直接走权威单飞与 Phase 2 增量通道，
	// 避免 Watcher 写回 watcherSpeculative=true 污染缓存并迫使实时流退回全量拉取。
	if hint.enabled && p != nil && p.agentStateHub.IsLive(cascadeID) {
		hint.enabled = false
	}

	defaultTrajCache.trajCacheMu.RLock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached.port == port {
		if time.Since(cached.fetchedAt) < maxAge && (!cached.watcherSpeculative || hint.enabled) {
			cached.touch(time.Now())
			defaultTrajCache.trajCacheMu.RUnlock()
			return cached.data, nil
		}
	}
	// Capture cascade generation BEFORE registering the singleflight entry so any ClearTrajectoryCache
	// arriving after this fetch starts (even before the background goroutine runs) invalidates its write-back.
	startGen := defaultTrajCache.cascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.RUnlock()

	// 稳态 Watcher 尾部增量拉取运行在独立单飞键下，确保普通权威调用方（含 RUNNING->IDLE 切换、
	// HTTP/WS 刷新）绝不搭便车拿到推测快照；若尾部增量不满足条件或回退，则委托给权威 cascadeID
	// 单飞通道执行全量拉取，避免两路并发全量拉取互相覆盖缓存。
	if hint.enabled {
		return trajFlights.doCtx(ctx, watcherTailFlightPrefix+cascadeID, func(upCtx context.Context) (*upstreamTrajectoryResp, error) {
			maxBytes := effectiveMaxUpstreamTrajectoryBytes()
			if patched, ok := p.tryIncrementalTrajectoryPatch(upCtx, cascadeID, port, token, maxBytes, startGen, hint); ok {
				return patched, nil
			}
			// 尾部增量不满足或回退（如 30s 全量对齐、步数缩水、锚点不匹配）时，直接委托权威单飞通道
			// 执行完整 GetCascadeTrajectory 拉取，避免再次落入无 hint 的增量分支。
			return trajFlights.doCtx(upCtx, cascadeID, func(authCtx context.Context) (*upstreamTrajectoryResp, error) {
				return p.fetchUpstreamTrajectoryFullUncachedWithGen(authCtx, cascadeID, port, token, startGen)
			})
		})
	}

	// Coalesce concurrent cache misses for the same cascade into one upstream request,
	// using a detached upstream context so a short-deadline caller (e.g. 500ms probe)
	// cannot cancel a shared in-flight fetch for stream subscribers.
	return trajFlights.doCtx(ctx, cascadeID, func(upCtx context.Context) (*upstreamTrajectoryResp, error) {
		return p.fetchUpstreamTrajectoryUncachedWithGen(upCtx, cascadeID, port, token, startGen)
	})
}
