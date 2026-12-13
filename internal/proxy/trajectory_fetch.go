package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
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

	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/CancelCascadeSteps", port)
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
	} else if err != nil && p.IsCloudCascade(cascadeID) && errors.Is(err, ErrUpstreamCascadeNotFound) {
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
	if p.IsCloudCascade(cascadeID) {
		return fmt.Errorf("cloud cascade %s is not stored on local disk", cascadeID)
	}

	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/LoadTrajectory", port)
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
		client = http.DefaultClient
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

// SyncHistoricalTrajectories scans ~/.gemini/antigravity/conversations for historical session DBs
// and eagerly preloads the most recent sessions (capped by MGY_MAX_HISTORICAL_SYNC, default 200)
// into upstream language_server memory. Older sessions remain lazily loaded on demand via LoadTrajectory.
func (p *Proxy) SyncHistoricalTrajectories(port int, token string) error {
	if port == 0 {
		return fmt.Errorf("upstream port not set")
	}

	// Single-flight coalescing per upstream port: if another goroutine is already syncing this port
	// (e.g., updateUpstream + handleGetAllCascadeTrajectories racing on reconnect), wait for it.
	defaultTrajCache.loadedCascadesMu.Lock()
	if defaultTrajCache.syncingPort == port && defaultTrajCache.syncingDone != nil {
		waitCh := defaultTrajCache.syncingDone
		defaultTrajCache.loadedCascadesMu.Unlock()
		<-waitCh
		return nil
	}
	if port != defaultTrajCache.lastSyncedPort {
		defaultTrajCache.loadedCascades = make(map[string]bool)
		defaultTrajCache.lastSyncedPort = port
	}
	done := make(chan struct{})
	defaultTrajCache.syncingPort = port
	defaultTrajCache.syncingDone = done
	defaultTrajCache.loadedCascadesMu.Unlock()

	defer func() {
		defaultTrajCache.loadedCascadesMu.Lock()
		if defaultTrajCache.syncingDone == done {
			defaultTrajCache.syncingPort = 0
			defaultTrajCache.syncingDone = nil
		}
		defaultTrajCache.loadedCascadesMu.Unlock()
		close(done)
	}()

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
	if defaultTrajCache.lastSyncedPort != port {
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
		if defaultTrajCache.lastSyncedPort == port {
			if defaultTrajCache.loadedCascades == nil {
				defaultTrajCache.loadedCascades = make(map[string]bool)
			}
			for _, cid := range preSkipped {
				defaultTrajCache.loadedCascades[cid] = true
			}
		}
		defaultTrajCache.loadedCascadesMu.Unlock()
	}

	if len(candidates) == 0 {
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
		if defaultTrajCache.lastSyncedPort == port {
			if defaultTrajCache.loadedCascades == nil {
				defaultTrajCache.loadedCascades = make(map[string]bool)
			}
			for _, s := range skipped {
				defaultTrajCache.loadedCascades[s.cascadeID] = true
			}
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
	// Abort remaining eager preloads immediately if upstream encounters >= 4 consecutive errors/timeouts
	// so an overloaded language_server is never hammered for minutes; deferred sessions load on-demand.
	successCh := make(chan string, len(candidates))
	var consecutiveErrs atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < concurrency; i++ {
		wg.Add(1)
		safeGo("trajectory.syncHistoricalWorker", func() {
			defer wg.Done()
			for cid := range workCh {
				if consecutiveErrs.Load() >= 4 {
					continue
				}
				err := p.LoadTrajectory(cid, port, token)
				if err == nil {
					consecutiveErrs.Store(0)
					successCh <- cid
				} else {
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
	if defaultTrajCache.lastSyncedPort == port {
		if defaultTrajCache.loadedCascades == nil {
			defaultTrajCache.loadedCascades = make(map[string]bool)
		}
		for cid := range successCh {
			defaultTrajCache.loadedCascades[cid] = true
		}
	}
	defaultTrajCache.loadedCascadesMu.Unlock()

	if verboseRPC {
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
	if IsDeletedCascade(cascadeID) {
		return nil, fmt.Errorf("cascade trajectory %s has been deleted", cascadeID)
	}

	defaultTrajCache.trajCacheMu.RLock()
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached.port == port {
		if time.Since(cached.fetchedAt) < maxAge {
			cached.touch(time.Now())
			defaultTrajCache.trajCacheMu.RUnlock()
			return cached.data, nil
		}
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	// Coalesce concurrent cache misses for the same cascade into one upstream request,
	// using a detached 10s upstream context so a short-deadline caller (e.g. 500ms probe)
	// cannot cancel a shared in-flight fetch for stream subscribers.
	return trajFlights.doCtx(ctx, cascadeID, func(upCtx context.Context) (*upstreamTrajectoryResp, error) {
		return p.fetchUpstreamTrajectoryUncached(upCtx, cascadeID, port, token)
	})
}

// trajFlightGroup is a minimal singleflight keyed by cascade ID.
type trajFlightGroup struct {
	mu    sync.Mutex
	calls map[string]*trajFlightCall
}

type trajFlightCall struct {
	done chan struct{}
	data *upstreamTrajectoryResp
	err  error
}

var trajFlights = &trajFlightGroup{calls: make(map[string]*trajFlightCall)}

// forget detaches any in-flight call for key so later callers start a fresh upstream request.
// Callers already waiting on the old call still receive its result.
func (g *trajFlightGroup) forget(key string) {
	g.mu.Lock()
	delete(g.calls, key)
	g.mu.Unlock()
}

func (g *trajFlightGroup) do(key string, fn func() (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	return g.doCtx(context.Background(), key, func(context.Context) (*upstreamTrajectoryResp, error) {
		return fn()
	})
}

var (
	// maxRawTrajectoryCacheBytes bounds how large a raw GetCascadeTrajectory JSON payload
	// may be preserved verbatim in trajCache for zero-overhead desktop RPC replay.
	// Payloads larger than this threshold are decoded via streaming step-by-step JSON parsing
	// so multi-MB sessions never allocate a single contiguous raw JSON buffer.
	maxRawTrajectoryCacheBytes int64 = 2 * 1024 * 1024

	// maxUpstreamTrajectoryBytes is the safety ceiling for streaming a single local
	// language_server GetCascadeTrajectory response (overrideable via MGY_MAX_UPSTREAM_TRAJECTORY_BYTES).
	maxUpstreamTrajectoryBytes int64 = 512 * 1024 * 1024

	// trajFlightTimeout caps a shared singleflight upstream GetCascadeTrajectory fetch.
	// Detached from short caller deadlines (e.g. 500ms list probes) and generous enough
	// for 65-250 MiB / 4,000+ step trajectories on slower disks or CPUs.
	trajFlightTimeout = 45 * time.Second

	// errUpstreamTrajectoryTooLarge signals that GetCascadeTrajectory exceeded maxUpstreamTrajectoryBytes.
	errUpstreamTrajectoryTooLarge = errors.New("upstream trajectory response exceeds safety limit")
)

func effectiveMaxUpstreamTrajectoryBytes() int64 {
	if raw := strings.TrimSpace(os.Getenv("MGY_MAX_UPSTREAM_TRAJECTORY_BYTES")); raw != "" {
		if n, err := strconv.ParseInt(raw, 10, 64); err == nil && n > 0 {
			return n
		}
	}
	if maxUpstreamTrajectoryBytes > 0 {
		return maxUpstreamTrajectoryBytes
	}
	return 512 * 1024 * 1024
}

func formatByteLimit(limit int64) string {
	const mib = 1024 * 1024
	if limit >= mib && limit%mib == 0 {
		return fmt.Sprintf("%d MiB", limit/mib)
	}
	return fmt.Sprintf("%d bytes", limit)
}

type limitedCountingReader struct {
	r        io.Reader
	read     int64
	limit    int64
	exceeded bool
}

func (l *limitedCountingReader) Read(p []byte) (int, error) {
	if l.exceeded {
		return 0, errUpstreamTrajectoryTooLarge
	}
	if l.limit > 0 {
		rem := (l.limit + 1) - l.read
		if rem <= 0 {
			l.exceeded = true
			return 0, errUpstreamTrajectoryTooLarge
		}
		if int64(len(p)) > rem {
			p = p[:rem]
		}
	}
	n, err := l.r.Read(p)
	l.read += int64(n)
	if l.limit > 0 && l.read > l.limit {
		l.exceeded = true
		return n, errUpstreamTrajectoryTooLarge
	}
	return n, err
}

func skipJSONValue(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}
	if delim != '{' && delim != '[' {
		return fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
	depth := 1
	for depth > 0 {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		if d, ok := t.(json.Delim); ok {
			switch d {
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
		}
	}
	return nil
}

// decodeUpstreamTrajectoryStreaming decodes a GetCascadeTrajectory JSON payload incrementally,
// streaming each element of trajectory.steps one TrajectoryStep at a time and compacting
// large inline images immediately. This avoids buffering 60-500 MiB of raw JSON in RAM
// while ignoring huge unknown upstream fields in O(nesting depth) memory.
func decodeUpstreamTrajectoryStreaming(r io.Reader, out *upstreamTrajectoryResp) error {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("expected top-level JSON object, got %v", tok)
	}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected JSON object key, got %v", keyTok)
		}
		switch key {
		case "status":
			if err := dec.Decode(&out.Status); err != nil {
				return err
			}
		case "numTotalSteps":
			if err := dec.Decode(&out.NumTotalSteps); err != nil {
				return err
			}
		case "pendingAgentMessages":
			if err := dec.Decode(&out.PendingAgentMessages); err != nil {
				return err
			}
		case "trajectory":
			if err := decodeUpstreamTrajectoryBody(dec, out); err != nil {
				return err
			}
		default:
			switch strings.ToLower(key) {
			case "status":
				if err := dec.Decode(&out.Status); err != nil {
					return err
				}
			case "numtotalsteps":
				if err := dec.Decode(&out.NumTotalSteps); err != nil {
					return err
				}
			case "pendingagentmessages":
				if err := dec.Decode(&out.PendingAgentMessages); err != nil {
					return err
				}
			case "trajectory":
				if err := decodeUpstreamTrajectoryBody(dec, out); err != nil {
					return err
				}
			default:
				if err := skipJSONValue(dec); err != nil {
					return err
				}
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return fmt.Errorf("expected closing '}', got %v", endTok)
	}
	return nil
}

func decodeUpstreamTrajectoryBody(dec *json.Decoder, out *upstreamTrajectoryResp) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("expected trajectory JSON object, got %v", tok)
	}

	decodeField := func(k string) error {
		switch k {
		case "trajectoryId", "trajectoryid":
			return dec.Decode(&out.Trajectory.TrajectoryID)
		case "cascadeId", "cascadeid":
			return dec.Decode(&out.Trajectory.CascadeID)
		case "trajectoryType", "trajectorytype":
			return dec.Decode(&out.Trajectory.TrajectoryType)
		case "workspaceUris", "workspaceuris":
			return dec.Decode(&out.Trajectory.WorkspaceUris)
		case "parentReferences", "parentreferences":
			return dec.Decode(&out.Trajectory.ParentReferences)
		case "annotations":
			return dec.Decode(&out.Trajectory.Annotations)
		case "summary":
			return dec.Decode(&out.Trajectory.Summary)
		case "metadata":
			return dec.Decode(&out.Trajectory.Metadata)
		case "executorMetadatas", "executormetadatas":
			return dec.Decode(&out.Trajectory.ExecutorMetadatas)
		case "steps":
			arrTok, err := dec.Token()
			if err != nil {
				return err
			}
			if arrTok == nil {
				return nil
			}
			if d, ok := arrTok.(json.Delim); !ok || d != '[' {
				return fmt.Errorf("expected steps JSON array, got %v", arrTok)
			}
			for dec.More() {
				var step TrajectoryStep
				if err := dec.Decode(&step); err != nil {
					return err
				}
				compactTrajectoryStepMedia(&step)
				out.Trajectory.Steps = append(out.Trajectory.Steps, step)
			}
			endArr, err := dec.Token()
			if err != nil {
				return err
			}
			if d, ok := endArr.(json.Delim); !ok || d != ']' {
				return fmt.Errorf("expected closing ']' for steps, got %v", endArr)
			}
			return nil
		default:
			return skipJSONValue(dec)
		}
	}

	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		key, ok := keyTok.(string)
		if !ok {
			return fmt.Errorf("expected trajectory object key, got %v", keyTok)
		}
		switch key {
		case "trajectoryId", "cascadeId", "trajectoryType", "workspaceUris",
			"parentReferences", "annotations", "summary", "metadata",
			"executorMetadatas", "steps":
			if err := decodeField(key); err != nil {
				return err
			}
		default:
			if err := decodeField(strings.ToLower(key)); err != nil {
				return err
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return fmt.Errorf("expected closing '}' for trajectory, got %v", endTok)
	}
	return nil
}

func (g *trajFlightGroup) doCtx(ctx context.Context, key string, fn func(context.Context) (*upstreamTrajectoryResp, error)) (*upstreamTrajectoryResp, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	g.mu.Lock()
	c, ok := g.calls[key]
	if !ok {
		c = &trajFlightCall{done: make(chan struct{})}
		g.calls[key] = c
		safeGo("trajFlights.do", func() {
			upCtx, cancel := context.WithTimeout(context.Background(), trajFlightTimeout)
			completed := false
			defer func() {
				cancel()
				if !completed {
					c.err = errFlightPanicked
				}
				g.mu.Lock()
				if g.calls[key] == c {
					delete(g.calls, key)
				}
				g.mu.Unlock()
				close(c.done)
			}()
			c.data, c.err = fn(upCtx)
			completed = true
		})
	}
	g.mu.Unlock()

	if ctx == nil {
		<-c.done
		return c.data, c.err
	}
	select {
	case <-c.done:
		return c.data, c.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func isCloudTrajectoryUnimplementedErr(statusCode int, body []byte) bool {
	if statusCode == http.StatusNotImplemented {
		return true
	}
	return bytes.Contains(body, []byte(`"unimplemented"`)) &&
		(bytes.Contains(body, []byte("cloudproxy")) || bytes.Contains(body, []byte("GetConversation")))
}

type upstreamConversationMetadataResp struct {
	Metadata *struct {
		CreatedAt     string   `json:"createdAt"`
		WorkspaceUris []string `json:"workspaceUris"`
		ProjectID     string   `json:"projectId"`
	} `json:"metadata"`
	NumSteps     int    `json:"numSteps"`
	TrajectoryID string `json:"trajectoryId"`
}

func (p *Proxy) fetchUpstreamConversationMetadata(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
) (*upstreamConversationMetadataResp, error) {
	if port <= 0 || cascadeID == "" {
		return nil, fmt.Errorf("missing port or cascadeId")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	payload, _ := json.Marshal(map[string]string{"conversationId": cascadeID})
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetConversationMetadata", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		msg := fmt.Sprintf("GetConversationMetadata returned %d: %s", resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}
	var out upstreamConversationMetadataResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1024*1024)).Decode(&out); err != nil {
		return nil, err
	}
	return &out, nil
}

// fetchCloudTrajectoryFallback synthesizes an upstreamTrajectoryResp for cloud conversations
// where upstream cloudproxy returns 501 Unimplemented on GetCascadeTrajectory, using
// GetConversationMetadata + GetCascadeTrajectorySteps + summary/stream state instead.
func (p *Proxy) fetchCloudTrajectoryFallback(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	maxBytes int64,
	rawCacheLimit int64,
	gen uint64,
) (*upstreamTrajectoryResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:   "loading_trajectory",
		Percent: 28,
	})

	meta, _ := p.fetchUpstreamConversationMetadata(ctx, cascadeID, port, token)
	steps, err := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, 0, port, token, maxBytes, "")
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, 0, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
		if fbErr != nil {
			return nil, err
		}
		steps = fbSteps
	}

	var data upstreamTrajectoryResp
	data.Trajectory.CascadeID = cascadeID
	data.Trajectory.TrajectoryID = cascadeID
	data.Trajectory.Steps = steps
	data.NumTotalSteps = len(steps)

	if meta != nil {
		if meta.TrajectoryID != "" {
			data.Trajectory.TrajectoryID = meta.TrajectoryID
		}
		if meta.NumSteps > data.NumTotalSteps {
			data.NumTotalSteps = meta.NumSteps
		}
		if meta.Metadata != nil {
			if len(meta.Metadata.WorkspaceUris) > 0 {
				data.Trajectory.WorkspaceUris = meta.Metadata.WorkspaceUris
			}
			if meta.Metadata.ProjectID != "" {
				data.Trajectory.Metadata = &struct {
					ParentConversationID string                 `json:"parentConversationId"`
					ProjectID            string                 `json:"projectId,omitempty"`
					SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
					SubagentSpec         *struct {
						TypeName string `json:"typeName"`
						Role     string `json:"role"`
					} `json:"subagentSpec"`
				}{
					ProjectID: meta.Metadata.ProjectID,
				}
			}
		}
	}

	// Hydrate status, title, annotations, and workspace URIs from cached summary when available.
	if rawSummary := p.LookupSummaryRaw(cascadeID); len(rawSummary) > 0 {
		var s struct {
			Summary     string `json:"summary"`
			Status      string `json:"status"`
			Annotations *struct {
				Title            string `json:"title"`
				LastUserViewTime string `json:"lastUserViewTime"`
				PlanExecute      bool   `json:"planExecute"`
			} `json:"annotations"`
			Workspaces []struct {
				WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
			} `json:"workspaces"`
			TrajectoryMetadata *struct {
				WorkspaceUris []string `json:"workspaceUris"`
				ProjectID     string   `json:"projectId"`
			} `json:"trajectoryMetadata"`
		}
		if json.Unmarshal(rawSummary, &s) == nil {
			if s.Status != "" {
				data.Status = s.Status
			}
			if s.Summary != "" {
				data.Trajectory.Summary = s.Summary
			}
			if s.Annotations != nil && (s.Annotations.Title != "" || s.Annotations.LastUserViewTime != "" || s.Annotations.PlanExecute) {
				data.Trajectory.Annotations = &struct {
					Title                  string            `json:"title"`
					LastUserViewTime       string            `json:"lastUserViewTime"`
					PlanExecute            bool              `json:"planExecute,omitempty"`
					SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds,omitempty"`
					SideQuestionTitles     map[string]string `json:"sideQuestionTitles,omitempty"`
				}{
					Title:            s.Annotations.Title,
					LastUserViewTime: s.Annotations.LastUserViewTime,
					PlanExecute:      s.Annotations.PlanExecute,
				}
				if data.Trajectory.Summary == "" && s.Annotations.Title != "" {
					data.Trajectory.Summary = s.Annotations.Title
				}
			}
			if len(data.Trajectory.WorkspaceUris) == 0 {
				if s.TrajectoryMetadata != nil && len(s.TrajectoryMetadata.WorkspaceUris) > 0 {
					data.Trajectory.WorkspaceUris = s.TrajectoryMetadata.WorkspaceUris
				} else if len(s.Workspaces) > 0 {
					for _, w := range s.Workspaces {
						if w.WorkspaceFolderAbsoluteUri != "" {
							data.Trajectory.WorkspaceUris = append(data.Trajectory.WorkspaceUris, w.WorkspaceFolderAbsoluteUri)
						}
					}
				}
			}
			if data.Trajectory.Metadata == nil && s.TrajectoryMetadata != nil && s.TrajectoryMetadata.ProjectID != "" {
				data.Trajectory.Metadata = &struct {
					ParentConversationID string                 `json:"parentConversationId"`
					ProjectID            string                 `json:"projectId,omitempty"`
					SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
					SubagentSpec         *struct {
						TypeName string `json:"typeName"`
						Role     string `json:"role"`
					} `json:"subagentSpec"`
				}{
					ProjectID: s.TrajectoryMetadata.ProjectID,
				}
			}
		}
	}

	if liveSt := p.agentStateHub.LiveStatus(cascadeID); liveSt != "" {
		data.Status = liveSt
	}
	if data.Status == "" {
		data.Status = "CASCADE_RUN_STATUS_IDLE"
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:         "loading_trajectory",
		Percent:       56,
		LoadedSteps:   len(data.Trajectory.Steps),
		ExpectedSteps: data.NumTotalSteps,
	})

	cacheComplete := true
	if data.NumTotalSteps > len(data.Trajectory.Steps) {
		_, tailErr := p.fetchRemainingTrajectorySteps(ctx, cascadeID, port, token, &data, maxBytes)
		if tailErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.Warn("[Proxy] Failed to page remaining cloud trajectory steps; returning partial snapshot without caching",
				"cascadeId", shortCascadeID(cascadeID),
				"gotSteps", len(data.Trajectory.Steps),
				"numTotalSteps", data.NumTotalSteps,
				"err", tailErr)
			cacheComplete = false
		} else if data.NumTotalSteps > len(data.Trajectory.Steps) {
			cacheComplete = false
		}
	}

	var preservedRaw []byte
	if cacheComplete {
		if enc, encErr := json.Marshal(&data); encErr == nil && int64(len(enc)) <= rawCacheLimit {
			preservedRaw = enc
		}
		stepHashes := computeStepHashesIncremental(data.Trajectory.Steps, nil, 0)
		stepLightHashes := computeStepLightHashesIncremental(data.Trajectory.Steps, nil, 0)
		defaultTrajCache.trajCacheMu.Lock()
		if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
			var prevParseCache *stepParseCache
			if prev, ok := defaultTrajCache.trajCache[cascadeID]; ok && prev != nil {
				prevParseCache = prev.parseCache
			}
			now := time.Now()
			entry := &trajectoryCacheEntry{
				fetchedAt:          now,
				port:               port,
				data:               &data,
				rawJSON:            preservedRaw,
				dirtyFromIdx:       trajDirtyClean,
				expectedTotalSteps: len(data.Trajectory.Steps),
				stepHashes:         stepHashes,
				stepLightHashes:    stepLightHashes,
				parseCache:         prevParseCache,
			}
			entry.touch(now)
			entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
			defaultTrajCache.trajCache[cascadeID] = entry
			defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
		}
		defaultTrajCache.trajCacheMu.Unlock()
	}

	ClearExternallyEvictedCascade(cascadeID)
	return &data, nil
}

// tryIncrementalTrajectoryPatch attempts to refresh a cached trajectory by fetching ONLY the
// dirty tail steps [dirtyFromIdx:] via GetCascadeTrajectorySteps when StreamAgentStateUpdates
// announced a non-shrinking stepsUpdate (totalLength >= cachedLen, dirtyFromIdx > 0).
// Returns (nil, false) whenever a full GetCascadeTrajectory fetch is safer (shrink/revert/gap/error).
func (p *Proxy) tryIncrementalTrajectoryPatch(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	maxBytes int64,
	gen uint64,
) (*upstreamTrajectoryResp, bool) {
	if port <= 0 || cascadeID == "" || isCascadeRecentlyMutated(cascadeID) {
		return nil, false
	}

	defaultTrajCache.trajCacheMu.RLock()
	cached, ok := defaultTrajCache.trajCache[cascadeID]
	if !ok || cached == nil || cached.port != port || cached.data == nil {
		defaultTrajCache.trajCacheMu.RUnlock()
		return nil, false
	}
	prevData := cached.data
	prevLen := len(prevData.Trajectory.Steps)
	dirtyFrom := cached.dirtyFromIdx
	expectedTotal := cached.expectedTotalSteps
	startDirtySeq := cached.dirtySeq
	liveStatus := cached.liveStatus
	prevStepHashes := cached.stepHashes
	prevLightHashes := cached.stepLightHashes
	prevParseCache := cached.parseCache
	defaultTrajCache.trajCacheMu.RUnlock()

	if prevLen == 0 || dirtyFrom <= 0 || dirtyFrom > prevLen {
		return nil, false
	}
	if expectedTotal > 0 && expectedTotal < prevLen {
		return nil, false
	}

	tailSteps, err := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, dirtyFrom, port, token, maxBytes, "")
	if err != nil {
		if ctx.Err() != nil {
			return nil, false
		}
		fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, dirtyFrom, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
		if fbErr != nil {
			return nil, false
		}
		tailSteps = fbSteps
	}

	// Page any remaining tail steps if expectedTotal exceeds one GetCascadeTrajectorySteps page.
	targetTotal := expectedTotal
	if targetTotal < prevLen {
		targetTotal = prevLen
	}
	for page := 0; page < maxTrajectoryStepPages && dirtyFrom+len(tailSteps) < targetTotal; page++ {
		nextOff := dirtyFrom + len(tailSteps)
		more, moreErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, nextOff, port, token, maxBytes, "")
		if moreErr != nil || len(more) == 0 {
			if ctx.Err() != nil {
				return nil, false
			}
			fbMore, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, nextOff, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
			if fbErr != nil || len(fbMore) == 0 {
				break
			}
			more = fbMore
		}
		tailSteps = append(tailSteps, more...)
	}

	newTotal := dirtyFrom + len(tailSteps)
	if newTotal < prevLen || (expectedTotal > 0 && newTotal < expectedTotal) {
		// Upstream shrank, reverted, or returned fewer steps than expected -> fall back to full fetch.
		return nil, false
	}

	mergedSteps := make([]TrajectoryStep, newTotal)
	copy(mergedSteps[:dirtyFrom], prevData.Trajectory.Steps[:dirtyFrom])
	copy(mergedSteps[dirtyFrom:], tailSteps)

	nextData := *prevData
	nextData.Trajectory.Steps = mergedSteps
	nextData.NumTotalSteps = newTotal
	if st := p.agentStateHub.LiveStatus(cascadeID); st != "" {
		nextData.Status = st
	} else if liveStatus != "" {
		nextData.Status = liveStatus
	}

	reusePrefix := dirtyFrom
	if len(prevStepHashes) < reusePrefix {
		reusePrefix = 0
	}
	nextStepHashes := computeStepHashesIncremental(mergedSteps, prevStepHashes, reusePrefix)
	lightReuse := dirtyFrom
	if len(prevLightHashes) < lightReuse {
		lightReuse = 0
	}
	nextLightHashes := computeStepLightHashesIncremental(mergedSteps, prevLightHashes, lightReuse)

	defaultTrajCache.trajCacheMu.Lock()
	if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
		cur := defaultTrajCache.trajCache[cascadeID]
		nextFetchedAt := time.Now()
		nextDirty := trajDirtyClean
		nextDirtySeq := startDirtySeq
		nextExpected := newTotal
		nextLiveStatus := liveStatus
		if cur != nil && cur.dirtySeq != startDirtySeq {
			// Another StreamAgentStateUpdates frame arrived while our tail patch was in flight:
			// keep the entry marked stale so the next wakeup picks up the concurrent update.
			nextFetchedAt = time.Time{}
			nextDirty = cur.dirtyFromIdx
			nextDirtySeq = cur.dirtySeq
			if cur.expectedTotalSteps > nextExpected {
				nextExpected = cur.expectedTotalSteps
			}
			if cur.liveStatus != "" {
				nextLiveStatus = cur.liveStatus
			}
		}
		entry := &trajectoryCacheEntry{
			fetchedAt:          nextFetchedAt,
			port:               port,
			data:               &nextData,
			rawJSON:            nil,
			dirtyFromIdx:       nextDirty,
			dirtySeq:           nextDirtySeq,
			expectedTotalSteps: nextExpected,
			liveStatus:         nextLiveStatus,
			stepHashes:         nextStepHashes,
			stepLightHashes:    nextLightHashes,
			parseCache:         prevParseCache,
		}
		entry.touch(time.Now())
		entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
		defaultTrajCache.trajCache[cascadeID] = entry
		defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
	}
	defaultTrajCache.trajCacheMu.Unlock()

	return &nextData, true
}

func (p *Proxy) fetchUpstreamTrajectoryUncached(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	defaultTrajCache.trajCacheMu.RLock()
	gen := defaultTrajCache.cascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.RUnlock()

	if ctx == nil {
		ctx = context.Background()
	}

	maxBytes := effectiveMaxUpstreamTrajectoryBytes()
	rawCacheLimit := maxRawTrajectoryCacheBytes
	if rawCacheLimit > maxBytes {
		rawCacheLimit = maxBytes
	}

	// Phase 2 (#9.1): When StreamAgentStateUpdates gave us a valid dirty step bound on a warm cache
	// entry, tail-patch [dirtyFromIdx:] via GetCascadeTrajectorySteps instead of transferring the
	// entire multi-MB trajectory. Falls back transparently to full fetch on shrink/revert/gap/error.
	if patched, ok := p.tryIncrementalTrajectoryPatch(ctx, cascadeID, port, token, maxBytes, gen); ok {
		return patched, nil
	}

	// Cloud conversations do not implement GetCascadeTrajectory on cloudproxy (501);
	// go straight to GetConversationMetadata + GetCascadeTrajectorySteps when already known cloud.
	if p.IsCloudCascade(cascadeID) {
		return p.fetchCloudTrajectoryFallback(ctx, cascadeID, port, token, maxBytes, rawCacheLimit, gen)
	}

	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)
	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", port)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:   "loading_trajectory",
		Percent: 22,
	})

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if isCloudTrajectoryUnimplementedErr(resp.StatusCode, b) {
			p.NoteCloudCascade(cascadeID, "")
			return p.fetchCloudTrajectoryFallback(ctx, cascadeID, port, token, maxBytes, rawCacheLimit, gen)
		}
		msg := fmt.Sprintf("upstream returned %d: %s", resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	rawBuf := GetHugeBuffer()
	defer PutHugeBuffer(rawBuf)
	if _, err := rawBuf.ReadFrom(io.LimitReader(reader, rawCacheLimit+1)); err != nil {
		return nil, fmt.Errorf("failed to read upstream response: %w", err)
	}

	var data upstreamTrajectoryResp
	var preservedRaw []byte

	if int64(rawBuf.Len()) > maxBytes {
		return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:       "loading_trajectory",
		Percent:     42,
		BytesLoaded: int64(rawBuf.Len()),
	})

	if int64(rawBuf.Len()) <= rawCacheLimit {
		if err := json.Unmarshal(rawBuf.Bytes(), &data); err != nil {
			return nil, fmt.Errorf("failed to decode upstream response: %w", err)
		}
		if rawBuf.Len() > 0 {
			preservedRaw = make([]byte, rawBuf.Len())
			copy(preservedRaw, rawBuf.Bytes())
		}
		compactTrajectoryMedia(&data)
	} else {
		// Response exceeds raw cache ceiling (8 MiB): stream-decode step by step directly
		// from the remaining HTTP response body without buffering the full payload in memory.
		combined := io.MultiReader(bytes.NewReader(rawBuf.Bytes()), reader)
		cr := &limitedCountingReader{r: combined, limit: maxBytes}
		if err := decodeUpstreamTrajectoryStreaming(cr, &data); err != nil {
			if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
				return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
			}
			return nil, fmt.Errorf("failed to decode upstream response: %w", err)
		}
		// Drain trailing whitespace/newline so the keep-alive connection stays reusable.
		_, _ = io.Copy(io.Discard, io.LimitReader(reader, 4096))
	}

	if strings.TrimSpace(data.Trajectory.CascadeID) == "" && strings.TrimSpace(cascadeID) != "" {
		data.Trajectory.CascadeID = cascadeID
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:         "loading_trajectory",
		Percent:       56,
		LoadedSteps:   len(data.Trajectory.Steps),
		ExpectedSteps: data.NumTotalSteps,
		BytesLoaded:   int64(rawBuf.Len()),
	})

	cacheComplete := true
	if data.NumTotalSteps > len(data.Trajectory.Steps) {
		fetchedTail, tailErr := p.fetchRemainingTrajectorySteps(ctx, cascadeID, port, token, &data, maxBytes)
		if fetchedTail {
			// Tail steps were stitched in-memory, so preservedRaw no longer matches data.Trajectory.Steps.
			preservedRaw = nil
		}
		if tailErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.Warn("[Proxy] Failed to page remaining trajectory steps; returning partial snapshot without caching",
				"cascadeId", shortCascadeID(cascadeID),
				"gotSteps", len(data.Trajectory.Steps),
				"numTotalSteps", data.NumTotalSteps,
				"err", tailErr)
			cacheComplete = false
		} else if data.NumTotalSteps > len(data.Trajectory.Steps) {
			// Upstream returned fewer steps than announced even after paging (e.g. concurrent revert or page cap);
			// avoid pinning a truncated snapshot in trajCache for 60s.
			preservedRaw = nil
			cacheComplete = false
		}
	}

	if cacheComplete {
		stepHashes := computeStepHashesIncremental(data.Trajectory.Steps, nil, 0)
		stepLightHashes := computeStepLightHashesIncremental(data.Trajectory.Steps, nil, 0)
		defaultTrajCache.trajCacheMu.Lock()
		if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
			var prevParseCache *stepParseCache
			if prev, ok := defaultTrajCache.trajCache[cascadeID]; ok && prev != nil {
				prevParseCache = prev.parseCache
			}
			now := time.Now()
			entry := &trajectoryCacheEntry{
				fetchedAt:          now,
				port:               port,
				data:               &data,
				rawJSON:            preservedRaw,
				dirtyFromIdx:       trajDirtyClean,
				expectedTotalSteps: len(data.Trajectory.Steps),
				stepHashes:         stepHashes,
				stepLightHashes:    stepLightHashes,
				parseCache:         prevParseCache,
			}
			entry.touch(now)
			entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
			defaultTrajCache.trajCache[cascadeID] = entry
			defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
		}
		defaultTrajCache.trajCacheMu.Unlock()
	}

	ClearExternallyEvictedCascade(cascadeID)
	return &data, nil
}

const maxTrajectoryStepPages = 64

// decodeUpstreamTrajectoryStepsStreaming decodes a GetCascadeTrajectorySteps JSON payload
// incrementally, compacting inline media per step without buffering huge responses in memory.
func decodeUpstreamTrajectoryStepsStreaming(r io.Reader) ([]TrajectoryStep, error) {
	dec := json.NewDecoder(r)
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if tok == nil {
		return nil, nil
	}
	if delim, ok := tok.(json.Delim); !ok || delim != '{' {
		return nil, fmt.Errorf("expected top-level JSON object, got %v", tok)
	}

	var steps []TrajectoryStep
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, fmt.Errorf("expected JSON object key, got %v", keyTok)
		}
		if key == "steps" || strings.EqualFold(key, "steps") {
			arrTok, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if arrTok == nil {
				continue
			}
			if d, ok := arrTok.(json.Delim); !ok || d != '[' {
				return nil, fmt.Errorf("expected steps JSON array, got %v", arrTok)
			}
			for dec.More() {
				var step TrajectoryStep
				if err := dec.Decode(&step); err != nil {
					return nil, err
				}
				compactTrajectoryStepMedia(&step)
				steps = append(steps, step)
			}
			endArr, err := dec.Token()
			if err != nil {
				return nil, err
			}
			if d, ok := endArr.(json.Delim); !ok || d != ']' {
				return nil, fmt.Errorf("expected closing ']' for steps, got %v", endArr)
			}
		} else {
			if err := skipJSONValue(dec); err != nil {
				return nil, err
			}
		}
	}

	endTok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := endTok.(json.Delim); !ok || delim != '}' {
		return nil, fmt.Errorf("expected closing '}', got %v", endTok)
	}
	return steps, nil
}

func (p *Proxy) fetchUpstreamTrajectoryStepsPage(
	ctx context.Context,
	cascadeID string,
	stepOffset int,
	port int,
	token string,
	maxBytes int64,
	trajectoryVerbosity string,
) ([]TrajectoryStep, error) {
	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`,"stepOffset":`)
	buf.WriteString(strconv.Itoa(stepOffset))
	if trajectoryVerbosity != "" {
		buf.WriteString(`,"trajectoryVerbosity":`)
		buf.WriteString(strconv.Quote(trajectoryVerbosity))
	}
	buf.WriteString(`}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectorySteps", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		msg := fmt.Sprintf("GetCascadeTrajectorySteps(offset=%d) returned %d: %s", stepOffset, resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	cr := &limitedCountingReader{r: reader, limit: maxBytes}
	steps, err := decodeUpstreamTrajectoryStepsStreaming(cr)
	if err != nil {
		if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}
		return nil, fmt.Errorf("failed to decode GetCascadeTrajectorySteps(offset=%d): %w", stepOffset, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(reader, 4096))
	return steps, nil
}

// fetchRemainingTrajectorySteps pages in trailing steps omitted when upstream GetCascadeTrajectory
// truncates trajectory.steps due to its per-RPC payload budget (e.g. sessions containing large
// viewFile.mediaData videos or screenshots where len(steps) < numTotalSteps).
func (p *Proxy) fetchRemainingTrajectorySteps(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	data *upstreamTrajectoryResp,
	maxBytes int64,
) (fetched bool, err error) {
	for page := 0; page < maxTrajectoryStepPages && len(data.Trajectory.Steps) < data.NumTotalSteps; page++ {
		offset := len(data.Trajectory.Steps)
		pageSteps, pageErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "")
		if pageErr != nil || len(pageSteps) == 0 {
			if ctx.Err() != nil {
				return fetched, ctx.Err()
			}
			// If a single step embeds an oversized media blob causing default verbosity to fail or
			// yield 0 steps, retry this page once with PROD_UI verbosity (strips viewFile.mediaData)
			// so subsequent turns remain visible on mobile clients.
			fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
			if fbErr == nil && len(fbSteps) > 0 {
				slog.Warn("[Proxy] GetCascadeTrajectorySteps fell back to PROD_UI verbosity for oversized page",
					"cascadeId", shortCascadeID(cascadeID),
					"offset", offset,
					"steps", len(fbSteps),
					"origErr", pageErr)
				pageSteps = fbSteps
				pageErr = nil
			} else if pageErr != nil {
				return fetched, pageErr
			} else {
				break
			}
		}
		data.Trajectory.Steps = append(data.Trajectory.Steps, pageSteps...)
		fetched = true
		pct := 56
		if data.NumTotalSteps > 0 {
			frac := float64(len(data.Trajectory.Steps)) / float64(data.NumTotalSteps)
			if frac > 1 {
				frac = 1
			}
			pct = 56 + int(frac*18)
		}
		defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
			Stage:         "paging_steps",
			Percent:       pct,
			LoadedSteps:   len(data.Trajectory.Steps),
			ExpectedSteps: data.NumTotalSteps,
		})
	}
	if len(data.Trajectory.Steps) > data.NumTotalSteps {
		data.NumTotalSteps = len(data.Trajectory.Steps)
	}
	return fetched, nil
}

// ParseTrajectoryDetailsCached returns a shallow copy of cached TrajectoryDetails if rawResp
// matches the cached trajectory entry, avoiding redundant regex/JSON scans across concurrent
// WebSocket stream subscribers, HTTP message polls, and the background Watcher.
func (p *Proxy) ParseTrajectoryDetailsCached(rawResp *upstreamTrajectoryResp) TrajectoryDetails {
	if rawResp == nil {
		return TrajectoryDetails{}
	}
	cid := rawResp.Trajectory.CascadeID
	sig := rawTrajectorySignature(rawResp)
	var stepHashes []uint64
	var prevParseCache *stepParseCache
	if cid != "" && sig != "" {
		defaultTrajCache.trajCacheMu.RLock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == rawResp {
			if cached.parsed != nil && cached.parsedSig == sig {
				cached.touch(time.Now())
				cp := *cached.parsed
				defaultTrajCache.trajCacheMu.RUnlock()
				cp.ProceedDismissed = cp.CanProceed && IsProceedDismissed(cp.CascadeID, cp.TotalSteps)
				cp.ErrorDismissed = cp.HasError && IsErrorDismissed(cp.CascadeID, cp.TotalSteps)
				cp.InteractionDismissed = cp.PendingInteraction != nil && IsInteractionDismissed(cp.CascadeID, cp.TotalSteps)
				cp.AttentionDismissed = cp.ProceedDismissed || cp.ErrorDismissed || cp.InteractionDismissed
				return cp
			}
			stepHashes = cached.stepHashes
			prevParseCache = cached.parseCache
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}
	if len(stepHashes) != len(rawResp.Trajectory.Steps) && len(rawResp.Trajectory.Steps) > 0 {
		stepHashes = computeStepHashesIncremental(rawResp.Trajectory.Steps, nil, 0)
	}

	details, nextParseCache := p.ParseTrajectoryDetailsWithCache(rawResp, stepHashes, prevParseCache)
	if cid != "" && sig != "" {
		stored := details
		defaultTrajCache.trajCacheMu.Lock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == rawResp {
			cached.parsedSig = sig
			cached.parsed = &stored
			if len(cached.stepHashes) != len(stepHashes) {
				cached.stepHashes = stepHashes
			}
			if nextParseCache != nil {
				cached.parseCache = nextParseCache
			}
			cached.touch(time.Now())
			cached.estimatedBytes = estimateTrajectoryEntryBytes(cached)
			defaultTrajCache.evictTrajCacheLockedKeep(cid)
		}
		defaultTrajCache.trajCacheMu.Unlock()
		if rawResp.NumTotalSteps > 0 || len(rawResp.Trajectory.Steps) > 0 || details.HasError || details.PendingInteraction != nil {
			stepCount := rawResp.NumTotalSteps
			if stepCount <= 0 {
				stepCount = len(rawResp.Trajectory.Steps)
			}
			defaultSummaryEnrichment.RecordFromDetails(cid, stepCount, "", rawResp.Status, details, false)
		}
	}
	return details
}

// FetchTrajectoryDetails fetches and parses full trajectory details for a cascade.
func (p *Proxy) FetchTrajectoryDetails(cascadeID string, maxAge time.Duration) (*TrajectoryDetails, error) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(cascadeID, port, token, maxAge)
	if err != nil {
		return nil, err
	}
	details := p.ParseTrajectoryDetailsCached(rawResp)
	if isUntitledPlaceholderTitle(details.Title) {
		if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
			details.Title = t
		}
	}
	return &details, nil
}

// WatcherCascadeSnapshot holds root cascade summaries together with active subagent
// and live Swarm activity state used by the background Watcher.
type WatcherCascadeSnapshot struct {
	Summaries        map[string]map[string]interface{}
	RunningSubagents map[string]bool
	SwarmStates      map[string]*SwarmActivityState
	ArchivedIDs      map[string]bool
}

func summaryFieldBool(s map[string]interface{}, key string) bool {
	if s == nil {
		return false
	}
	v, ok := s[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func summaryFieldInt(s map[string]interface{}, key string) int {
	if s == nil {
		return 0
	}
	switch n := s[key].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

func summaryHasPendingAsyncWork(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	return summaryFieldBool(s, "notFullyIdle") ||
		summaryFieldInt(s, "backgroundTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningTasks") ||
		summaryFieldInt(s, "runningTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningSubagents")
}

func parseSummaryModTime(s map[string]interface{}) time.Time {
	if s == nil {
		return time.Time{}
	}
	raw, _ := s["lastModifiedTime"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

// FetchRawCascadeSummaries queries upstream GetAllCascadeTrajectories and returns non-subagent summaries
// along with a map of parent conversation IDs that currently have active running/busy subagents or Swarm workers.
func (p *Proxy) FetchRawCascadeSummaries() (map[string]map[string]interface{}, map[string]bool, error) {
	return p.FetchRawCascadeSummariesWithMaxAge(0)
}

// FetchRawCascadeSummariesWithMaxAge queries GetAllCascadeTrajectories allowing reuse of recent list snapshots.
func (p *Proxy) FetchRawCascadeSummariesWithMaxAge(maxAge time.Duration) (map[string]map[string]interface{}, map[string]bool, error) {
	snap, err := p.FetchWatcherCascadeSnapshot(maxAge, time.Now())
	if err != nil {
		return nil, nil, err
	}
	return snap.Summaries, snap.RunningSubagents, nil
}

// FetchWatcherCascadeSnapshot queries GetAllCascadeTrajectories (reusing recent snapshots up to maxAge),
// filters internal subagent/side-question entries, and computes active subagent and Swarm states for Watcher.
func (p *Proxy) FetchWatcherCascadeSnapshot(maxAge time.Duration, now time.Time) (*WatcherCascadeSnapshot, error) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	if now.IsZero() {
		now = time.Now()
	}

	rawEntries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, token, maxAge)
	if err != nil {
		return nil, err
	}

	var sigByID map[string]uint64
	if idx != nil {
		sigByID = idx.sigByID
	}
	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)

	summaries := make(map[string]map[string]interface{}, len(parsedEntries))
	needHierarchy := make(map[string]map[string]interface{})
	for id, cs := range parsedEntries {
		summaries[id] = cs.data
		if cs.parentID == "" {
			needHierarchy[id] = shallowCopySummaryMap(cs.data)
		}
	}

	candidates := p.antigravityHomeCandidates()

	var hierarchyOverridden map[string]bool
	if len(needHierarchy) > 0 {
		hCtx, hCancel := context.WithTimeout(context.Background(), 2*time.Second)
		EnrichSummariesHierarchyForDB(hCtx, p.getAntigravityDBPathInDirs(candidates), needHierarchy)
		hCancel()
		for id, enriched := range needHierarchy {
			if extractSummaryParentID(enriched) != "" {
				if hierarchyOverridden == nil {
					hierarchyOverridden = make(map[string]bool)
				}
				hierarchyOverridden[id] = true
				summaries[id] = enriched
			}
		}
	}

	if zombies := filterDeletedZombieSummariesForDir(summaries, findExistingAntigravitySubPathInDirs(candidates, "conversations")); len(zombies) > 0 {
		p.evictExternallyDeletedCascades(zombies, true)
	}

	rawStatuses := make(map[string]string, len(summaries))
	rawBusy := make(map[string]bool, len(summaries))
	rawModTimes := make(map[string]time.Time, len(summaries))
	subagentIDs := make(map[string]bool)
	subagentParents := make(map[string]string)
	subagentRoots := make(map[string]string)
	for id, s := range summaries {
		if s == nil || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cs := parsedEntries[id]
		if cs != nil && !hierarchyOverridden[id] {
			if cs.status != "" {
				rawStatuses[id] = cs.status
			}
			if cs.busy {
				rawBusy[id] = true
			}
			if !cs.modTime.IsZero() {
				rawModTimes[id] = cs.modTime
			}
			if cs.isSubagent {
				subagentIDs[id] = true
				if cs.parentID != "" {
					subagentParents[id] = cs.parentID
					registerSubagentLink(cs.parentID, id)
				}
				if cs.status != "" {
					noteSubagentRunStatus(id, cs.status)
				}
				if cs.rootID != "" {
					subagentRoots[id] = cs.rootID
				}
			}
			continue
		}
		if st, _ := s["status"].(string); st != "" {
			rawStatuses[id] = st
		}
		if waitingSteps, _ := s["waitingSteps"].([]interface{}); len(waitingSteps) > 0 || summaryHasPendingAsyncWork(s) {
			rawBusy[id] = true
		}
		if mt := parseSummaryModTime(s); !mt.IsZero() {
			rawModTimes[id] = mt
		}
		if isSubagentTrajectoryMap(s, id) {
			subagentIDs[id] = true
			if pid := extractSummaryParentID(s); pid != "" {
				subagentParents[id] = pid
				registerSubagentLink(pid, id)
			}
			if st := rawStatuses[id]; st != "" {
				noteSubagentRunStatus(id, st)
			}
			if rid := extractSummaryRootID(s); rid != "" {
				subagentRoots[id] = rid
			}
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if subagentParents[cid] == "" {
				subagentParents[cid] = pid
			}
			if _, exists := summaries[cid]; exists {
				subagentIDs[cid] = true
			}
		}
	}
	resolveVisibleAncestor := func(id string) string {
		cur := id
		visited := map[string]bool{id: true}
		for depth := 0; depth < 16; depth++ {
			next := subagentParents[cur]
			if next == "" || visited[next] {
				break
			}
			visited[next] = true
			if !subagentIDs[next] {
				if _, exists := summaries[next]; exists && !IsCascadeDeletedOrEvicted(next) {
					return next
				}
				break
			}
			cur = next
		}
		if root := subagentRoots[id]; root != "" && !subagentIDs[root] {
			if _, exists := summaries[root]; exists && !IsCascadeDeletedOrEvicted(root) {
				return root
			}
		}
		return ""
	}

	runningSubagents := make(map[string]bool)
	subagentAncestors := make(map[string]string, len(subagentIDs))
	activeSubagentsByAncestor := make(map[string][]string)
	idleSubagentsByAncestor := make(map[string][]string)
	// Filter out internal subagent sessions while tracking parents of actively running
	// OR waiting-with-background-work subagents (e.g. Swarm workers holding E2E/build commands or timers).
	for id, s := range summaries {
		if IsCascadeDeletedOrEvicted(id) {
			delete(summaries, id)
			continue
		}
		if isSubagentTrajectoryMap(s, id) || subagentIDs[id] {
			ancestor := resolveVisibleAncestor(id)
			if ancestor != "" {
				subagentAncestors[id] = ancestor
				if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawBusy[id] {
					activeSubagentsByAncestor[ancestor] = append(activeSubagentsByAncestor[ancestor], id)
				} else {
					idleSubagentsByAncestor[ancestor] = append(idleSubagentsByAncestor[ancestor], id)
				}
			}
			delete(summaries, id)
		} else if isSideQuestionTrajectoryMap(s, id) {
			delete(summaries, id)
		}
	}

	archivedIDs := make(map[string]bool)
	swarmStates := make(map[string]*SwarmActivityState)
	hasIdleLiveSwarm := false
	for id, s := range summaries {
		if isCascadeArchivedInDirs(candidates, id, s) {
			archivedIDs[id] = true
			continue
		}
		if s == nil {
			continue
		}
		if sw := inspectSwarmActivityForWatcherInDirs(candidates, id, rawStatuses, rawBusy, rawModTimes, now); sw != nil && sw.HasSwarm {
			swarmStates[id] = sw
			if sw.IsActivelyWorking() {
				runningSubagents[id] = true
			} else if sw.LiveWorkerCount > 0 {
				hasIdleLiveSwarm = true
			}
		}
	}

	// Propagate active subagents to their root ancestor, ignoring Swarm workers explicitly marked killed.
	for ancestor, sids := range activeSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			runningSubagents[ancestor] = true
			break
		}
	}

	hasIdleNonKilledSubagent := false
	for ancestor, sids := range idleSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			hasIdleNonKilledSubagent = true
			break
		}
		if hasIdleNonKilledSubagent {
			break
		}
	}

	// Best-effort ListBackgroundTasks backfill for Swarm workers or idle non-killed subagents:
	// catches workers waiting on long-running commands/timers even when upstream summaries
	// omit notFullyIdle/backgroundTaskCount (while honoring IsDaemon=true exemptions).
	if (hasIdleLiveSwarm || hasIdleNonKilledSubagent) && p.shortClient != nil {
		bgCtx, bgCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		bgTasks, _, bgErr := p.fetchGlobalBackgroundTasksMaxAge(bgCtx, port, token, maxAge)
		bgCancel()
		if bgErr == nil && len(bgTasks) > 0 {
			bgBusyByConv := make(map[string]bool)
			for _, task := range bgTasks {
				if task.IsDaemon || strings.TrimSpace(task.ConversationID) == "" {
					continue
				}
				cid := strings.TrimSpace(task.ConversationID)
				bgBusyByConv[cid] = true
				if ancestor := subagentAncestors[cid]; ancestor != "" {
					if sw := swarmStates[ancestor]; sw != nil && sw.KilledWorkerIDs[cid] {
						continue
					}
					runningSubagents[ancestor] = true
				}
			}
			if len(bgBusyByConv) > 0 {
				for id, sw := range swarmStates {
					if sw == nil || sw.LiveWorkerCount == 0 {
						continue
					}
					addedBusy := 0
					for _, wid := range sw.LiveWorkerIDs {
						if bgBusyByConv[wid] && !rawBusy[wid] && rawStatuses[wid] != "CASCADE_RUN_STATUS_RUNNING" {
							addedBusy++
						}
					}
					if addedBusy > 0 {
						sw.BusyWorkerCount += addedBusy
						runningSubagents[id] = true
					}
				}
			}
		}
	}

	return &WatcherCascadeSnapshot{
		Summaries:        summaries,
		RunningSubagents: runningSubagents,
		SwarmStates:      swarmStates,
		ArchivedIDs:      archivedIDs,
	}, nil
}

type sessionStepUsage struct {
	input      int64
	output     int64
	cacheRead  int64
	thinking   int64
	model      string
	responseID string
	hasUsage   bool
}

type contextMeterCacheEntry struct {
	item       *ContextMeterItem
	at         time.Time
	nextOffset int
	steps      []sessionStepUsage
}

var resolveSessionTokenUsage = cockpit.ResolveConversationSessionUsage

func applySessionUsageTotals(item *ContextMeterItem, steps []sessionStepUsage) {
	if item == nil || len(steps) == 0 {
		return
	}
	var count int
	var sumInp, sumOut, sumCache, sumThink int64
	var sumCost float64
	var lastModel string
	seenResp := make(map[string]bool, len(steps))
	for _, s := range steps {
		if m := strings.TrimSpace(s.model); m != "" {
			lastModel = m
		}
		if !s.hasUsage {
			continue
		}
		if s.responseID != "" {
			if seenResp[s.responseID] {
				continue
			}
			seenResp[s.responseID] = true
		}
		count++
		sumInp += s.input
		sumOut += s.output
		sumCache += s.cacheRead
		sumThink += s.thinking
		modelForCost := strings.TrimSpace(s.model)
		if modelForCost == "" {
			modelForCost = lastModel
		}
		if modelForCost == "" {
			modelForCost = strings.TrimSpace(item.ModelName)
		}
		sumCost += cockpit.CalculateCostUSD(modelForCost, s.input, s.cacheRead, s.output)
	}
	if count == 0 {
		return
	}
	item.SessionSteps = count
	item.SessionInputTokens = sumInp
	item.SessionOutputTokens = sumOut
	item.SessionCacheReadTokens = sumCache
	item.SessionThinkingTokens = sumThink
	item.SessionTotalTokens = sumInp + sumOut + sumCache
	item.SessionCostUSD = math.Round(sumCost*10000) / 10000
	if promptTotal := sumInp + sumCache; promptTotal > 0 {
		rate := float64(sumCache) / float64(promptTotal) * 100.0
		rounded := float64(int(rate*10+0.5)) / 10
		item.SessionCacheHitRate = &rounded
	} else {
		item.SessionCacheHitRate = nil
	}
}

func mergeSessionStepUsages(prev []sessionStepUsage, offset int, slice []sessionStepUsage) []sessionStepUsage {
	if offset <= 0 {
		out := make([]sessionStepUsage, len(slice))
		copy(out, slice)
		return out
	}
	totalLen := offset + len(slice)
	out := make([]sessionStepUsage, totalLen)
	if len(prev) > 0 {
		n := len(prev)
		if n > offset {
			n = offset
		}
		copy(out[:n], prev[:n])
	}
	copy(out[offset:], slice)
	return out
}

var (
	contextMeterCacheMu sync.Mutex
	contextMeterCache   = make(map[string]contextMeterCacheEntry)
)

const (
	// Prompt Cache miss streak guard thresholds (suppresses cold-start and tiny-context false positives).
	cacheMissMinPromptTokens int64   = 24000
	cacheMissHitRateCeiling  float64 = 20.0
	cacheMissStreakThreshold int     = 2
)

// FetchContextMeter returns the latest ContextMeterItem for cascadeID using active upstream credentials.
// Reuses the short in-memory cache so background watchers incur minimal RPC overhead.
func (p *Proxy) FetchContextMeter(cascadeID string) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	if port <= 0 || strings.TrimSpace(cascadeID) == "" {
		return nil
	}
	return p.fetchUpstreamGeneratorMetadata(cascadeID, port, token)
}

// extractLastActivityAt finds the most recent valid RFC3339 timestamp across trajectory steps.
func extractLastActivityAt(steps []TrajectoryStep) string {
	for i := len(steps) - 1; i >= 0; i-- {
		m := steps[i].Metadata
		for _, raw := range []string{m.CompletedAt, m.StartedAt, m.CreatedAt} {
			s := strings.TrimSpace(raw)
			if s == "" {
				continue
			}
			if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
				return ts.UTC().Format(time.RFC3339)
			}
			if ts, err := time.Parse(time.RFC3339, s); err == nil {
				return ts.UTC().Format(time.RFC3339)
			}
		}
	}
	return ""
}

// withLastActivityAt returns a shallow copy of cm annotated with lastActivityAt so cached entries stay race-free.
func withLastActivityAt(cm *ContextMeterItem, lastActivityAt string) *ContextMeterItem {
	if cm == nil || lastActivityAt == "" {
		return cm
	}
	cp := *cm
	cp.LastActivityAt = lastActivityAt
	return &cp
}

// sanitizeContextMeterForClient strips miss_streak warning signals from client-facing payloads
// while the cache-miss guard is in shadow observation or disabled mode, preserving passive
// read-only metrics (token counts, cacheHitRate, stale lastActivityAt) without mutating cached entries.
func sanitizeContextMeterForClient(cm *ContextMeterItem) *ContextMeterItem {
	if cm == nil || config.IsCacheMissAlertLive() {
		return cm
	}
	if cm.CacheMissStreak == 0 && cm.CacheMissTokens == 0 && cm.CacheStatus != "miss_streak" {
		return cm
	}
	cp := *cm
	cp.CacheMissStreak = 0
	cp.CacheMissTokens = 0
	if cp.CacheStatus == "miss_streak" {
		cp.CacheStatus = "healthy"
	}
	return &cp
}

// contextMeterCacheSignature returns a lightweight cache-version token so HandleCascadeStream
// pushes an update immediately after an async cold-open generator metadata fetch finishes.
func (p *Proxy) contextMeterCacheSignature(cascadeID string) string {
	if cascadeID == "" {
		return "cm:0"
	}
	contextMeterCacheMu.Lock()
	entry, ok := contextMeterCache[cascadeID]
	var ts int64
	if ok {
		ts = entry.at.UnixNano()
	}
	contextMeterCacheMu.Unlock()
	if ts == 0 {
		return "cm:0"
	}
	return fmt.Sprintf("cm:%d", ts)
}

// peekCachedUpstreamGeneratorMetadata returns an already-cached ContextMeterItem without
// triggering blocking upstream generator metadata or subagent BFS RPCs.
func (p *Proxy) peekCachedUpstreamGeneratorMetadata(cascadeID string) (*ContextMeterItem, bool) {
	if cascadeID == "" {
		return nil, false
	}
	contextMeterCacheMu.Lock()
	entry, ok := contextMeterCache[cascadeID]
	var item *ContextMeterItem
	if ok && entry.item != nil {
		cp := *entry.item
		item = &cp
	}
	contextMeterCacheMu.Unlock()
	if !ok || item == nil {
		return nil, false
	}
	return item, true
}

// fetchUpstreamGeneratorMetadata queries GetCascadeTrajectoryGeneratorMetadata from LanguageServer
func (p *Proxy) fetchUpstreamGeneratorMetadata(cascadeID string, port int, token string) *ContextMeterItem {
	return p.fetchUpstreamGeneratorMetadataContext(context.Background(), cascadeID, port, token)
}

func (p *Proxy) fetchUpstreamGeneratorMetadataContext(ctx context.Context, cascadeID string, port int, token string) *ContextMeterItem {
	if ctx == nil {
		ctx = context.Background()
	}
	if port <= 0 || cascadeID == "" {
		return nil
	}

	reqOffset := 0
	var prevItem *ContextMeterItem
	var prevSteps []sessionStepUsage
	contextMeterCacheMu.Lock()
	if entry, ok := contextMeterCache[cascadeID]; ok {
		if time.Since(entry.at) < 1200*time.Millisecond {
			cached := entry.item
			contextMeterCacheMu.Unlock()
			return p.enrichContextMeterWithUpstream(cascadeID, port, token, cached)
		}
		reqOffset = entry.nextOffset
		prevItem = entry.item
		prevSteps = entry.steps
	}
	contextMeterCacheMu.Unlock()

	doQuery := func(offset int) (*ContextMeterItem, generatorMetaSummary, bool) {
		buf := GetSmallBuffer()
		buf.WriteString(`{"cascadeId":`)
		buf.WriteString(strconv.Quote(cascadeID))
		buf.WriteString(`,"generatorMetadataOffset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"includeMessages":false}`)
		payload := append([]byte(nil), buf.Bytes()...)
		PutSmallBuffer(buf)

		url := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata", port)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}

		client := p.shortClient
		if offset == 0 && p.mediumClient != nil {
			client = p.mediumClient
		}
		if client == nil {
			client = p.mediumClient
		}
		if client == nil {
			return nil, generatorMetaSummary{}, false
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			drainResponseBody(resp.Body)
			return nil, generatorMetaSummary{}, false
		}
		item, sum := parseGeneratorMetadataDetailedWithOffset(resp.Body, offset)
		return item, sum, true
	}

	item, sum, ok := doQuery(reqOffset)
	if !ok {
		return p.enrichContextMeterWithUpstream(cascadeID, port, token, prevItem)
	}
	// If trajectory reverted or tail slice had no chat model metrics, fall back to full offset=0 once.
	if reqOffset > 0 && (item == nil || (!sum.hasMetrics && prevItem != nil)) {
		reqOffset = 0
		item, sum, ok = doQuery(0)
		if !ok {
			return p.enrichContextMeterWithUpstream(cascadeID, port, token, prevItem)
		}
	}
	if item == nil {
		return p.enrichContextMeterWithUpstream(cascadeID, port, token, nil)
	}

	if !sum.explicitMax && sum.model != "" {
		if liveMax := liveModels.maxTokensFor(sum.model); liveMax > 0 {
			item.MaxTokens = liveMax
			pct := 0.0
			if item.UsedTokens > 0 {
				pct = float64(item.UsedTokens) / float64(liveMax) * 100.0
				if pct > 100.0 {
					pct = 100.0
				}
			}
			item.Percentage = float64(int(pct*10+0.5)) / 10
		}
	}

	mergedSteps := mergeSessionStepUsages(prevSteps, reqOffset, sum.stepUsages)
	applySessionUsageTotals(item, mergedSteps)

	// Feed live per-step speed and pool token samples into cockpit stats (deduplicated by responseID).
	if item.ModelName != "" {
		lastRespID := ""
		for i := len(mergedSteps) - 1; i >= 0; i-- {
			if mergedSteps[i].hasUsage && mergedSteps[i].responseID != "" {
				lastRespID = mergedSteps[i].responseID
				break
			}
		}
		if item.TokensPerSecond > 0 {
			cockpit.RecordModelSpeedSample(item.ModelName, item.TokensPerSecond, item.TimeToFirstToken, lastRespID, time.Now())
		}
		if item.InputTokens+item.CacheReadTokens+item.OutputTokens > 0 && lastRespID != "" {
			cockpit.RecordPoolUsageEvent(time.Now(), item.ModelName, item.InputTokens, item.CacheReadTokens, item.OutputTokens, lastRespID)
		}
	}

	totalCount := reqOffset + sum.count
	nextOffset := 0
	if totalCount > 5 {
		nextOffset = totalCount - 5
	}

	contextMeterCacheMu.Lock()
	if len(contextMeterCache) > 200 {
		contextMeterCache = make(map[string]contextMeterCacheEntry)
	}
	contextMeterCache[cascadeID] = contextMeterCacheEntry{
		item:       item,
		at:         time.Now(),
		nextOffset: nextOffset,
		steps:      mergedSteps,
	}
	contextMeterCacheMu.Unlock()

	return p.enrichContextMeterWithUpstream(cascadeID, port, token, item)
}

func (p *Proxy) enrichContextMeter(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	return p.enrichContextMeterWithUpstream(cascadeID, port, token, base)
}

func (p *Proxy) enrichContextMeterWithUpstream(cascadeID string, port int, token string, base *ContextMeterItem) *ContextMeterItem {
	mainItem := overlaySessionTokenUsage(cascadeID, p.overlayLiveContextUsage(cascadeID, base))
	return p.overlaySubagentSessionUsage(cascadeID, port, token, mainItem)
}

func overlaySessionTokenUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	if base == nil || base.SessionSteps > 0 || cascadeID == "" || resolveSessionTokenUsage == nil {
		return base
	}
	usage := resolveSessionTokenUsage(cascadeID)
	if usage == nil || usage.Steps <= 0 {
		return base
	}
	cp := *base
	cp.SessionSteps = usage.Steps
	cp.SessionInputTokens = usage.InputTokens
	cp.SessionOutputTokens = usage.OutputTokens
	cp.SessionCacheReadTokens = usage.CacheReadTokens
	cp.SessionThinkingTokens = usage.ThinkingTokens
	cp.SessionTotalTokens = usage.InputTokens + usage.OutputTokens + usage.CacheReadTokens
	cp.SessionCostUSD = usage.EstimatedCostUSD
	if usage.CacheHitRate != nil {
		rate := *usage.CacheHitRate
		cp.SessionCacheHitRate = &rate
	}
	return &cp
}

func (p *Proxy) overlayLiveContextUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	used, maxTok, ok := p.agentStateHub.LiveContextUsage(cascadeID, 30*time.Second)
	if !ok {
		return base
	}
	var out ContextMeterItem
	if base != nil {
		out = *base
	}
	if used > 0 {
		out.UsedTokens = used
	}
	if maxTok > 0 {
		out.MaxTokens = maxTok
	}
	if out.MaxTokens > 0 && out.UsedTokens > 0 {
		pct := float64(out.UsedTokens) / float64(out.MaxTokens) * 100.0
		if pct > 100.0 {
			pct = 100.0
		}
		out.Percentage = float64(int(pct*10+0.5)) / 10
		out.IsOverflow = out.UsedTokens >= out.MaxTokens
	}
	return &out
}

// flexInt64 decodes ProtoJSON int64 fields encoded as either JSON numbers or quoted strings.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*f = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		s = strings.TrimSpace(unquoted)
		if s == "" {
			*f = 0
			return nil
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

type generatorMetaSummary struct {
	count       int
	model       string
	explicitMax bool
	hasMetrics  bool
	stepUsages  []sessionStepUsage
}

func parseGeneratorMetadata(r io.Reader) *ContextMeterItem {
	item, _ := parseGeneratorMetadataDetailedWithOffset(r, 0)
	return item
}

func parseGeneratorMetadataDetailed(r io.Reader) (*ContextMeterItem, generatorMetaSummary) {
	return parseGeneratorMetadataDetailedWithOffset(r, 0)
}

func resolveChatModelNames(displayName, respFull, respModel, reqModel string, customMeta map[string]string) (modelName, requestedModel, responseModel string) {
	responseModel = strings.TrimSpace(respFull)
	if responseModel == "" {
		responseModel = strings.TrimSpace(respModel)
	}
	enumVal := ""
	if customMeta != nil {
		enumVal = strings.TrimSpace(customMeta["model_enum"])
	}
	if enumVal == "" {
		enumVal = strings.TrimSpace(reqModel)
	}

	modelName = strings.TrimSpace(cockpit.ResolveModelDisplayName(displayName, responseModel, enumVal))
	if modelName == "" || strings.HasPrefix(modelName, "MODEL_") {
		if dn := strings.TrimSpace(liveModels.displayName(enumVal)); dn != "" {
			modelName = dn
		}
	}
	if strings.EqualFold(modelName, "default") {
		modelName = ""
	}

	reqTrim := strings.TrimSpace(reqModel)
	if reqTrim != "" && modelName != "" {
		reqName := strings.TrimSpace(liveModels.displayName(reqTrim))
		if reqName == "" {
			reqName = strings.TrimSpace(cockpit.LookupKnownModelDisplayName(reqTrim))
		}
		if reqName != "" && !strings.EqualFold(reqName, modelName) {
			requestedModel = reqName
		}
	}
	return modelName, requestedModel, responseModel
}

func parseGeneratorMetadataDetailedWithOffset(r io.Reader, offset int) (*ContextMeterItem, generatorMetaSummary) {
	var metaResp struct {
		GeneratorMetadata []struct {
			ChatModel struct {
				Model             string            `json:"model"`
				ModelDisplayName  string            `json:"modelDisplayName"`
				ResponseModel     string            `json:"responseModel"`
				ResponseModelFull string            `json:"responseModelFull"`
				CustomMetadata    map[string]string `json:"customMetadata"`
				TimeToFirstToken  string            `json:"timeToFirstToken"`
				StreamingDuration string            `json:"streamingDuration"`
				ChatStartMetadata *struct {
					ContextWindowMetadata *struct {
						MaxContextTokens    flexInt64 `json:"maxContextTokens"`
						EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
					} `json:"contextWindowMetadata"`
				} `json:"chatStartMetadata"`
				Usage *struct {
					InputTokens              flexInt64 `json:"inputTokens"`
					OutputTokens             flexInt64 `json:"outputTokens"`
					CacheCreationTokens      flexInt64 `json:"cacheCreationTokens"`
					CacheCreationInputTokens flexInt64 `json:"cacheCreationInputTokens"`
					CacheReadTokens          flexInt64 `json:"cacheReadTokens"`
					ThinkingOutputTokens     flexInt64 `json:"thinkingOutputTokens"`
					ResponseID               string    `json:"responseId"`
				} `json:"usage"`
				RetryInfos []struct {
					Error string `json:"error"`
				} `json:"retryInfos"`
			} `json:"chatModel"`
		} `json:"generatorMetadata"`
	}

	if err := json.NewDecoder(r).Decode(&metaResp); err != nil || len(metaResp.GeneratorMetadata) == 0 {
		return nil, generatorMetaSummary{}
	}

	type usageStepSample struct {
		uncachedInput int64
		cacheRead     int64
		promptInput   int64
		hitRate       float64
	}
	usageSamples := make([]usageStepSample, 0, len(metaResp.GeneratorMetadata))
	stepUsages := make([]sessionStepUsage, len(metaResp.GeneratorMetadata))
	for i, entry := range metaResp.GeneratorMetadata {
		u := entry.ChatModel.Usage
		if u == nil {
			continue
		}
		stepInp := int64(u.InputTokens)
		stepCacheCreate := int64(u.CacheCreationTokens)
		if stepCacheCreate == 0 {
			stepCacheCreate = int64(u.CacheCreationInputTokens)
		}
		if stepCacheCreate > 0 {
			stepInp += stepCacheCreate
		}
		stepCacheRead := int64(u.CacheReadTokens)
		stepOut := int64(u.OutputTokens)
		stepThink := int64(u.ThinkingOutputTokens)
		stepModel, _, _ := resolveChatModelNames(
			entry.ChatModel.ModelDisplayName,
			entry.ChatModel.ResponseModelFull,
			entry.ChatModel.ResponseModel,
			entry.ChatModel.Model,
			entry.ChatModel.CustomMetadata,
		)
		if stepModel == "" {
			stepModel = strings.TrimSpace(entry.ChatModel.Model)
		}
		if stepInp > 0 || stepOut > 0 || stepCacheRead > 0 || stepThink > 0 {
			stepUsages[i] = sessionStepUsage{
				input:      stepInp,
				output:     stepOut,
				cacheRead:  stepCacheRead,
				thinking:   stepThink,
				model:      stepModel,
				responseID: strings.TrimSpace(u.ResponseID),
				hasUsage:   true,
			}
		}
		promptInp := stepInp + stepCacheRead
		if promptInp <= 0 {
			continue
		}
		hitRate := float64(stepCacheRead) / float64(promptInp) * 100.0
		usageSamples = append(usageSamples, usageStepSample{
			uncachedInput: stepInp,
			cacheRead:     stepCacheRead,
			promptInput:   promptInp,
			hitRate:       hitRate,
		})
	}

	selected := metaResp.GeneratorMetadata[len(metaResp.GeneratorMetadata)-1]
	hasMetrics := false
	for i := len(metaResp.GeneratorMetadata) - 1; i >= 0; i-- {
		cm := metaResp.GeneratorMetadata[i].ChatModel
		if cm.Usage != nil || cm.ChatStartMetadata != nil || cm.Model != "" || cm.ModelDisplayName != "" || cm.ResponseModelFull != "" || cm.ResponseModel != "" {
			selected = metaResp.GeneratorMetadata[i]
			hasMetrics = cm.Usage != nil || cm.ChatStartMetadata != nil
			break
		}
	}
	cm := selected.ChatModel

	var maxTokens, usedTokens int64
	if cm.ChatStartMetadata != nil && cm.ChatStartMetadata.ContextWindowMetadata != nil {
		maxTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.MaxContextTokens)
		usedTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.EstimatedTokensUsed)
	}
	explicitMax := maxTokens > 0

	var inp, outp, capTokens, thinking int64
	if cm.Usage != nil {
		inp = int64(cm.Usage.InputTokens)
		cacheCreate := int64(cm.Usage.CacheCreationTokens)
		if cacheCreate == 0 {
			cacheCreate = int64(cm.Usage.CacheCreationInputTokens)
		}
		if cacheCreate > 0 {
			inp += cacheCreate
		}
		outp = int64(cm.Usage.OutputTokens)
		capTokens = int64(cm.Usage.CacheReadTokens)
		thinking = int64(cm.Usage.ThinkingOutputTokens)
		if usedTokens == 0 {
			usedTokens = inp + capTokens + outp
		}
	}

	var cacheHitRate *float64
	cacheMissStreak := 0
	var cacheMissTokens int64
	cacheStatus := ""

	if len(usageSamples) > 0 {
		latest := usageSamples[len(usageSamples)-1]
		rounded := float64(int(latest.hitRate*10+0.5)) / 10
		cacheHitRate = &rounded

		for i := len(usageSamples) - 1; i >= 0; i-- {
			// Skip the very first prompt in a brand-new session (normal cold cache write).
			if offset == 0 && i == 0 {
				break
			}
			s := usageSamples[i]
			if s.promptInput >= cacheMissMinPromptTokens && s.hitRate < cacheMissHitRateCeiling {
				cacheMissStreak++
				cacheMissTokens += s.uncachedInput
			} else {
				break
			}
		}

		switch {
		case cacheMissStreak >= cacheMissStreakThreshold:
			cacheStatus = "miss_streak"
		case offset == 0 && len(usageSamples) == 1 && latest.cacheRead == 0:
			cacheStatus = "cold"
		default:
			cacheStatus = "healthy"
		}
	}

	if maxTokens <= 0 {
		maxTokens = 200000
	}

	percentage := 0.0
	if maxTokens > 0 && usedTokens > 0 {
		percentage = float64(usedTokens) / float64(maxTokens) * 100.0
		if percentage > 100.0 {
			percentage = 100.0
		}
	}

	ttftSec := parseDurationToSec(cm.TimeToFirstToken)
	streamSec := parseDurationToSec(cm.StreamingDuration)
	var tps float64
	if outp > 0 && streamSec > 0.05 {
		tps = float64(outp) / streamSec
	}

	lastErr := ""
	if len(cm.RetryInfos) > 0 {
		lastErr = cm.RetryInfos[len(cm.RetryInfos)-1].Error
	}
	errKind := ClassifyErrorKind(lastErr)

	modelName, requestedModel, responseModel := resolveChatModelNames(
		cm.ModelDisplayName,
		cm.ResponseModelFull,
		cm.ResponseModel,
		cm.Model,
		cm.CustomMetadata,
	)

	item := &ContextMeterItem{
		UsedTokens:        usedTokens,
		MaxTokens:         maxTokens,
		Percentage:        float64(int(percentage*10+0.5)) / 10,
		InputTokens:       inp,
		OutputTokens:      outp,
		CacheReadTokens:   capTokens,
		ThinkingTokens:    thinking,
		TimeToFirstToken:  ttftSec,
		StreamingDuration: streamSec,
		TokensPerSecond:   float64(int(tps*10+0.5)) / 10,
		IsOverflow:        errKind == "context_overflow",
		ErrorKind:         errKind,
		CacheHitRate:      cacheHitRate,
		CacheMissStreak:   cacheMissStreak,
		CacheMissTokens:   cacheMissTokens,
		CacheStatus:       cacheStatus,
		ModelName:         modelName,
		RequestedModel:    requestedModel,
		ResponseModel:     responseModel,
	}
	if offset == 0 {
		applySessionUsageTotals(item, stepUsages)
	}

	return item, generatorMetaSummary{
		count:       len(metaResp.GeneratorMetadata),
		model:       cm.Model,
		explicitMax: explicitMax,
		hasMetrics:  hasMetrics,
		stepUsages:  stepUsages,
	}
}

func parseDurationToSec(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "s")
	if val, err := strconv.ParseFloat(s, 64); err == nil {
		return val
	}
	return 0
}

