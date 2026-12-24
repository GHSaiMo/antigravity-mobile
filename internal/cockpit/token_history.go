package cockpit

import (
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

// ModelTokenBreakdown represents per-model token usage, reference cost, and 7-day speed medians.
type ModelTokenBreakdown struct {
	Model        string  `json:"model"`
	Total        int64   `json:"total"`
	Input        int64   `json:"input"`
	Output       int64   `json:"output"`
	CacheRead    int64   `json:"cache_read"`
	Thinking     int64   `json:"thinking"`
	Steps        int     `json:"steps"`
	CostUSD      float64 `json:"cost_usd"`
	MedianTPS    float64 `json:"median_tps,omitempty"`
	MedianTTFT   float64 `json:"median_ttft_sec,omitempty"`
	SpeedSamples int     `json:"speed_samples,omitempty"`
}

// DailyTokenRecord represents the aggregated token usage and cost for a single calendar day.
type DailyTokenRecord struct {
	Date         string                          `json:"date"`
	Total        int64                           `json:"total"`
	Input        int64                           `json:"input"`
	Output       int64                           `json:"output"`
	CacheRead    int64                           `json:"cache_read"`
	Thinking     int64                           `json:"thinking"`
	Steps        int                             `json:"steps"`
	CostUSD      float64                         `json:"cost_usd"`
	Models       map[string]int64                `json:"models,omitempty"`
	ModelDetails map[string]*ModelTokenBreakdown `json:"model_details,omitempty"`
}

// TokenHistorySummary represents overall high-level statistics across all sessions.
type TokenHistorySummary struct {
	TotalTokens        int64   `json:"total_tokens"`
	TodayTokens        int64   `json:"today_tokens"`
	Last7dTokens       int64   `json:"last_7d_tokens"`
	ThisMonthTokens    int64   `json:"this_month_tokens,omitempty"`
	ThisMonthCostUSD   float64 `json:"this_month_cost_usd,omitempty"`
	DesktopTokens      int64   `json:"desktop_tokens"`
	CLITokens          int64   `json:"cli_tokens"`
	EstimatedCostUSD   float64 `json:"estimated_cost_usd"`
	EstimatedCostCNY   float64 `json:"estimated_cost_cny"`
	PlanTier           string  `json:"plan_tier,omitempty"`
	PlanMonthlyUSD     float64 `json:"plan_monthly_usd,omitempty"`
	MonthlyROIMultiple float64 `json:"monthly_roi_multiple,omitempty"`
	ActiveDays         int     `json:"active_days"`
	TotalSteps         int     `json:"total_steps"`
}

// TokenHistoryResponse is the full payload returned to the frontend.
type TokenHistoryResponse struct {
	UpdatedAt    int64                 `json:"updated_at"`
	Summary      TokenHistorySummary   `json:"summary"`
	DailyMatrix  []DailyTokenRecord    `json:"daily_matrix"`
	ModelSummary []ModelTokenBreakdown `json:"model_summary,omitempty"`
	FXRates      map[string]float64    `json:"fx_rates,omitempty"`
	FXUpdatedAt  int64                 `json:"fx_updated_at,omitempty"`
}

type ledgerSession struct {
	Source      string                      `json:"source"`
	Size        int64                       `json:"size"`
	ModTimeNano int64                       `json:"mod_time_nano"`
	Days        map[string]DailyTokenRecord `json:"days"`
}

type tokenHistoryLedger struct {
	Version  int                      `json:"version"`
	Sessions map[string]ledgerSession `json:"sessions"`
}

type transcriptJob struct {
	convID      string
	path        string
	source      string
	dbOnly      bool
	hasStat     bool
	size        int64
	modTimeNano int64
}

const currentTokenHistoryLedgerVersion = 5

type parsedTranscriptRecord struct {
	stepIndex int
	dateKey   string
	ts        time.Time
	input     int64
	output    int64
	cacheRead int64
	thinking  int64
	total     int64
	model     string
	source    string // "desktop" or "cli"
	callID    string
}

type tokenHistoryFlight struct {
	done       chan struct{}
	ledgerPath string
	resp       *TokenHistoryResponse
	err        error
}

var (
	historyMu             sync.RWMutex
	cachedHistoryResp     *TokenHistoryResponse
	cachedHistoryAt       time.Time
	cachedHistoryDayKey   string
	cachedHistoryPlanTier string
	cachedLedger          *tokenHistoryLedger
	cachedLedgerPath      string
	ledgerSeq             uint64

	ledgerSaveMu    sync.Mutex
	ledgerSavedSeq  uint64
	ledgerSavedPath string

	historyFlightMu sync.Mutex
	historyFlight   *tokenHistoryFlight
)

// CalculateCostUSD is defined in pricing.go using dynamic models.dev rates + built-in 2026 rate card.

// isSafeConvID validates conversation/cascade identifiers before joining paths or querying SQLite.
func isSafeConvID(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 128 || strings.HasPrefix(s, "-") || !IsSafeAccountIdentifier(s) {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' && c != '.' {
			return false
		}
	}
	return true
}

type transcriptChatModelUsageLite struct {
	InputTokens              float64 `json:"inputTokens"`
	OutputTokens             float64 `json:"outputTokens"`
	CacheCreationTokens      float64 `json:"cacheCreationTokens"`
	CacheCreationInputTokens float64 `json:"cacheCreationInputTokens"`
	CacheReadTokens          float64 `json:"cacheReadTokens"`
	ThinkingOutputTokens     float64 `json:"thinkingOutputTokens"`
	ResponseID               string  `json:"responseId"`
}

type transcriptChatModelLite struct {
	Model string                        `json:"model"`
	Usage *transcriptChatModelUsageLite `json:"usage"`
}

// transcriptStepLite decodes only token/model metadata fields and intentionally omits
// multi-MB "content", "thinking", and "tool_calls" payloads to avoid heap amplification (P1-3).
type transcriptStepLite struct {
	Type                     string                   `json:"type"`
	StepIndex                *float64                 `json:"step_index"`
	CreatedAt                string                   `json:"created_at"`
	Model                    string                   `json:"model"`
	InputTokens              float64                  `json:"input_tokens"`
	OutputTokens             float64                  `json:"output_tokens"`
	CacheCreationTokens      float64                  `json:"cache_creation_tokens"`
	CacheCreationInputTokens float64                  `json:"cache_creation_input_tokens"`
	CacheReadTokens          float64                  `json:"cache_read_tokens"`
	ThinkingOutputTokens     float64                  `json:"thinking_output_tokens"`
	CallID                   string                   `json:"callId"`
	ResponseID               string                   `json:"responseId"`
	ChatModel                *transcriptChatModelLite `json:"chatModel"`
}

type transcriptContentEnvelope struct {
	Type    string `json:"type"`
	Content string `json:"content"`
}

func parseTranscriptTimestamp(createdAt string) (time.Time, bool) {
	if len(createdAt) < 10 {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, createdAt); err == nil {
		return t, true
	} else if t, err := time.Parse(time.RFC3339, createdAt); err == nil {
		return t, true
	} else if t, err := time.Parse("2006-01-02T15:04:05Z07:00", createdAt); err == nil {
		return t, true
	} else if t, err := time.ParseInLocation("2006-01-02T15:04:05", createdAt, time.Local); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func parseTranscriptDateKey(createdAt string) string {
	if len(createdAt) < 10 {
		return ""
	}
	if t, ok := parseTranscriptTimestamp(createdAt); ok {
		return t.Local().Format("2006-01-02")
	}
	return createdAt[:10]
}

// parseModelFromUserSettings extracts the model display name from <USER_SETTINGS_CHANGE> in USER_INPUT steps.
func parseModelFromUserSettings(raw map[string]interface{}) string {
	rawType, _ := raw["type"].(string)
	content, _ := raw["content"].(string)
	return parseModelFromUserSettingsText(rawType, content)
}

func parseModelFromUserSettingsText(rawType, content string) string {
	if rawType != "USER_INPUT" {
		return ""
	}
	if !strings.Contains(content, "`Model Selection`") {
		return ""
	}

	startTag := "<USER_SETTINGS_CHANGE>"
	endTag := "</USER_SETTINGS_CHANGE>"
	sIdx := strings.Index(content, startTag)
	if sIdx == -1 {
		return ""
	}
	block := content[sIdx+len(startTag):]
	if eIdx := strings.Index(block, endTag); eIdx != -1 {
		block = block[:eIdx]
	}

	needle := "`Model Selection`"
	mIdx := strings.Index(block, needle)
	if mIdx == -1 {
		return ""
	}
	block = block[mIdx+len(needle):]

	toIdx := strings.Index(block, " to ")
	if toIdx == -1 {
		return ""
	}
	rem := strings.TrimSpace(block[toIdx+len(" to "):])

	for _, delim := range []string{". No need", ".\n", ".\r", "\n", "</"} {
		if idx := strings.Index(rem, delim); idx != -1 {
			rem = rem[:idx]
		}
	}
	rem = strings.TrimSuffix(rem, ".")
	model := strings.TrimSpace(rem)

	// Guard against code injection, excessive length, or malformed strings
	if len(model) == 0 || len(model) > 60 || strings.ContainsAny(model, "{};\"\n\r") {
		return ""
	}
	return normalizeModelDisplayName(model)
}

// sanitizeLedgerDefaultEntries reclassifies any legacy "default" entries when a concrete model
// can be recovered from local DB/parent metadata, or drops them if unrecoverable.
func sanitizeLedgerDefaultEntries(ledger *tokenHistoryLedger, cache *tokenHistoryScanCache) bool {
	return sanitizeLedgerDefaultEntriesWithResolved(ledger, cache, nil)
}

func sanitizeLedgerDefaultEntriesWithResolved(ledger *tokenHistoryLedger, cache *tokenHistoryScanCache, preResolved map[string]string) bool {
	if ledger == nil || len(ledger.Sessions) == 0 {
		return false
	}
	changed := false
	for key, sess := range ledger.Sessions {
		if !sessionHasDefaultModel(sess) {
			continue
		}
		source, convID, hasSep := strings.Cut(key, ":")
		if !hasSep {
			source = sess.Source
			convID = key
		}
		var resolvedModel string
		if preResolved != nil {
			val, ok := preResolved[key]
			if !ok {
				// Session was concurrently inserted after the pre-resolve snapshot; leave its
				// "default" entries intact so a subsequent pass resolves them without data loss.
				continue
			}
			resolvedModel = val
		} else {
			resolvedModel = resolveLedgerSessionFallbackModel(convID, source, cache)
		}

		for dateKey, day := range sess.Days {
			var defaultCnt int64
			var defaultDetail *ModelTokenBreakdown
			mergeDefaultDetail := func(md *ModelTokenBreakdown) {
				if md == nil {
					return
				}
				if defaultDetail == nil {
					cp := *md
					defaultDetail = &cp
					return
				}
				defaultDetail.Total += md.Total
				defaultDetail.Input += md.Input
				defaultDetail.Output += md.Output
				defaultDetail.CacheRead += md.CacheRead
				defaultDetail.Thinking += md.Thinking
				defaultDetail.Steps += md.Steps
				defaultDetail.CostUSD += md.CostUSD
			}
			for mKey, cnt := range day.Models {
				if strings.EqualFold(mKey, "default") {
					defaultCnt += cnt
					delete(day.Models, mKey)
					if day.ModelDetails != nil {
						mergeDefaultDetail(day.ModelDetails[mKey])
						delete(day.ModelDetails, mKey)
					}
					changed = true
				}
			}
			for mKey, md := range day.ModelDetails {
				if strings.EqualFold(mKey, "default") {
					mergeDefaultDetail(md)
					delete(day.ModelDetails, mKey)
					changed = true
				}
			}
			if defaultCnt <= 0 && defaultDetail == nil {
				sess.Days[dateKey] = day
				continue
			}
			if resolvedModel != "" {
				if defaultCnt > 0 {
					if day.Models == nil {
						day.Models = make(map[string]int64)
					}
					day.Models[resolvedModel] += defaultCnt
				}
				if defaultDetail != nil {
					if day.ModelDetails == nil {
						day.ModelDetails = make(map[string]*ModelTokenBreakdown)
					}
					dst := day.ModelDetails[resolvedModel]
					if dst == nil {
						dst = &ModelTokenBreakdown{Model: resolvedModel}
						day.ModelDetails[resolvedModel] = dst
					}
					dst.Total += defaultDetail.Total
					dst.Input += defaultDetail.Input
					dst.Output += defaultDetail.Output
					dst.CacheRead += defaultDetail.CacheRead
					dst.Thinking += defaultDetail.Thinking
					dst.Steps += defaultDetail.Steps
					dst.CostUSD = CalculateCostUSD(resolvedModel, dst.Input, dst.CacheRead, dst.Output)
					var dayCost float64
					for _, md := range day.ModelDetails {
						if md != nil {
							dayCost += md.CostUSD
						}
					}
					day.CostUSD = dayCost
				}
				sess.Days[dateKey] = day
				continue
			}
			if defaultCnt <= 0 {
				sess.Days[dateKey] = day
				continue
			}
			// Unrecoverable default tokens: remove them cleanly so totals match remaining models.
			if len(day.Models) == 0 || day.Total <= defaultCnt {
				delete(sess.Days, dateKey)
				changed = true
				continue
			}
			ratio := float64(day.Total-defaultCnt) / float64(day.Total)
			day.Total -= defaultCnt
			day.Input = int64(float64(day.Input) * ratio)
			day.Output = int64(float64(day.Output) * ratio)
			day.CacheRead = int64(float64(day.CacheRead) * ratio)
			day.Thinking = int64(float64(day.Thinking) * ratio)
			day.CostUSD *= ratio
			sess.Days[dateKey] = day
			changed = true
		}
		if len(sess.Days) == 0 {
			delete(ledger.Sessions, key)
		} else {
			ledger.Sessions[key] = sess
		}
	}
	return changed
}

func resolveTranscriptJobStat(job transcriptJob) (size int64, modNano int64, ok bool) {
	if job.hasStat {
		return job.size, job.modTimeNano, true
	}
	if job.dbOnly {
		return statSQLiteWithWAL(job.path)
	}
	st, err := os.Stat(job.path)
	if err != nil || st.IsDir() {
		return 0, 0, false
	}
	return st.Size(), st.ModTime().UnixNano(), true
}

func sessionNeedsReparse(ledgerVersion int, existing ledgerSession, job transcriptJob, size, modNano int64) bool {
	if existing.Size != size || existing.ModTimeNano != modNano {
		return true
	}
	return (sessionHasDefaultModel(existing) && (ledgerVersion < currentTokenHistoryLedgerVersion || conversationDBExists(job.convID, job.source))) ||
		(ledgerVersion < currentTokenHistoryLedgerVersion && sessionNeedsV4Reparse(existing))
}

func parseTranscriptJobToSession(job transcriptJob, size, modNano int64, cache *tokenHistoryScanCache) (ledgerSession, bool) {
	var records []parsedTranscriptRecord
	if job.dbOnly {
		fallbackDate := time.Unix(0, modNano).Local().Format("2006-01-02")
		records = synthesizeRecordsFromGenMetadata(job.convID, job.source, "", nil, fallbackDate, cache)
		if len(records) == 0 {
			// Do not overwrite an archived session when a DB-only probe has no embedded usage rows.
			return ledgerSession{}, false
		}
	} else {
		records = parseTranscriptFileCached(job.path, job.convID, job.source, cache)
	}
	days := aggregateRecordsToDays(records)
	return ledgerSession{
		Source:      job.source,
		Size:        size,
		ModTimeNano: modNano,
		Days:        days,
	}, true
}

func upsertSessionFromFile(ledger *tokenHistoryLedger, job transcriptJob, forceReparse bool, cache *tokenHistoryScanCache) bool {
	if !isSafeConvID(job.convID) {
		return false
	}
	size, modNano, ok := resolveTranscriptJobStat(job)
	if !ok {
		return false
	}

	key := job.source + ":" + job.convID
	if !forceReparse {
		if existing, exists := ledger.Sessions[key]; exists && !sessionNeedsReparse(ledger.Version, existing, job, size, modNano) {
			return false
		}
	}

	sess, updated := parseTranscriptJobToSession(job, size, modNano, cache)
	if !updated {
		return false
	}
	ledger.Sessions[key] = sess
	return true
}

// ArchiveConversationTokens persists a conversation's token usage into the local ledger
// before its brain directory is deleted, so historical stats remain intact.
func ArchiveConversationTokens(cascadeID string) {
	cascadeID = strings.TrimSpace(cascadeID)
	if !isSafeConvID(cascadeID) {
		return
	}
	roots := antigravityDataRootsForHistory()
	if len(roots) == 0 {
		return
	}

	var targetPath, targetSource string
	var targetSize, targetModNano int64
	dbOnly := false
	for _, src := range roots {
		convDir := filepath.Join(src.dir, "brain", cascadeID)
		for _, p := range []string{
			filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl"),
			filepath.Join(convDir, "transcript.jsonl"),
		} {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				targetPath = p
				targetSource = src.source
				targetSize = st.Size()
				targetModNano = st.ModTime().UnixNano()
				break
			}
		}
		if targetPath != "" {
			break
		}
		dbPath := filepath.Join(src.dir, "conversations", cascadeID+".db")
		if s, m, ok := statSQLiteWithWAL(dbPath); ok {
			targetPath = dbPath
			targetSource = src.source
			targetSize = s
			targetModNano = m
			dbOnly = true
			break
		}
	}
	if targetPath == "" {
		return
	}

	var (
		ledgerPath   string
		archiveBytes []byte
		archiveSeq   uint64
	)

	job := transcriptJob{
		convID:      cascadeID,
		path:        targetPath,
		source:      targetSource,
		dbOnly:      dbOnly,
		hasStat:     true,
		size:        targetSize,
		modTimeNano: targetModNano,
	}
	sessionKey := targetSource + ":" + cascadeID

	// Fast check under lock whether reparse is needed, then run transcript/SQLite parsing lock-free.
	historyMu.Lock()
	var err error
	ledgerPath, err = tokenLedgerFilePath()
	if err != nil {
		historyMu.Unlock()
		return
	}
	ledger := getOrLoadTokenLedgerLocked(ledgerPath)
	ledgerVersion := ledger.Version
	existing, exists := ledger.Sessions[sessionKey]
	var (
		existingSize    int64
		existingModNano int64
		hasDefault      bool
		needsV4         bool
	)
	if exists {
		existingSize = existing.Size
		existingModNano = existing.ModTimeNano
		hasDefault = sessionHasDefaultModel(existing)
		needsV4 = ledgerVersion < currentTokenHistoryLedgerVersion && sessionNeedsV4Reparse(existing)
	}
	historyMu.Unlock()

	if exists && existingSize == targetSize && existingModNano == targetModNano {
		needsBackfill := (hasDefault && (ledgerVersion < currentTokenHistoryLedgerVersion || conversationDBExists(job.convID, job.source))) ||
			needsV4
		if !needsBackfill {
			return
		}
	}

	scanCache := newTokenHistoryScanCache(false)
	scanCache.registerCandidateConvID(targetSource, cascadeID)
	parsedSess, ok := parseTranscriptJobToSession(job, targetSize, targetModNano, scanCache)
	if !ok {
		return
	}

	historyMu.Lock()
	ledger = getOrLoadTokenLedgerLocked(ledgerPath)
	if cur, hasCur := ledger.Sessions[sessionKey]; !hasCur ||
		ledger.Version < currentTokenHistoryLedgerVersion ||
		cur.ModTimeNano < parsedSess.ModTimeNano ||
		(cur.ModTimeNano == parsedSess.ModTimeNano && cur.Size <= parsedSess.Size) ||
		sessionNeedsReparse(ledger.Version, cur, job, targetSize, targetModNano) {
		ledger.Sessions[sessionKey] = parsedSess
		if b, mErr := json.Marshal(ledger); mErr == nil {
			ledgerSeq++
			archiveBytes = b
			archiveSeq = ledgerSeq
		} else {
			slog.Warn("[TokenLedger] failed to marshal archived session", "cascadeID", cascadeID, "err", mErr)
		}
		cachedHistoryResp = nil
	}
	historyMu.Unlock()

	if len(archiveBytes) > 0 && ledgerPath != "" {
		if err := persistTokenLedgerBytes(ledgerPath, archiveBytes, archiveSeq); err != nil {
			slog.Warn("[TokenLedger] failed to save archived session", "cascadeID", cascadeID, "err", err)
		}
	}
}

func roundCost4(v float64) float64 {
	return float64(int(v*10000+0.5)) / 10000
}

func repriceLedgerSessions(ledger *tokenHistoryLedger) bool {
	if ledger == nil {
		return false
	}
	changed := false
	for key, sess := range ledger.Sessions {
		for dateKey, day := range sess.Days {
			if len(day.ModelDetails) == 0 {
				continue
			}
			var dayCost float64
			for modelKey, md := range day.ModelDetails {
				if md == nil {
					continue
				}
				newCost := CalculateCostUSD(modelKey, md.Input, md.CacheRead, md.Output)
				if math.Abs(md.CostUSD-newCost) > 1e-6 {
					md.CostUSD = newCost
					changed = true
				}
				dayCost += newCost
			}
			if math.Abs(day.CostUSD-dayCost) > 1e-6 {
				day.CostUSD = dayCost
				sess.Days[dateKey] = day
				changed = true
			}
		}
		ledger.Sessions[key] = sess
	}
	return changed
}

func patchHistoryFXAndSpeed(base *TokenHistoryResponse, fxRates map[string]float64, fxUpdatedAt int64, speedByModel map[string]ModelSpeedSummary) (*TokenHistoryResponse, bool) {
	if base == nil {
		return nil, false
	}
	needFX := fxUpdatedAt != base.FXUpdatedAt || len(base.FXRates) == 0
	needSpeed := false
	if len(speedByModel) > 0 && len(base.ModelSummary) > 0 {
		for _, m := range base.ModelSummary {
			if sp, ok := speedByModel[m.Model]; ok && sp.Samples > 0 {
				if m.SpeedSamples != sp.Samples || m.MedianTPS != sp.MedianTPS || m.MedianTTFT != sp.MedianTTFT {
					needSpeed = true
					break
				}
			}
		}
	}
	if !needFX && !needSpeed {
		return base, false
	}
	cp := *base
	if needFX {
		cnyRate := fxRates["CNY"]
		if cnyRate <= 0 {
			cnyRate = builtInFallbackFXRates["CNY"]
		}
		cp.FXRates = fxRates
		cp.FXUpdatedAt = fxUpdatedAt
		cp.Summary.EstimatedCostCNY = float64(int(cp.Summary.EstimatedCostUSD*cnyRate*100+0.5)) / 100
	}
	if needSpeed {
		ms := make([]ModelTokenBreakdown, len(base.ModelSummary))
		copy(ms, base.ModelSummary)
		for i := range ms {
			if sp, ok := speedByModel[ms[i].Model]; ok && sp.Samples > 0 {
				ms[i].MedianTPS = sp.MedianTPS
				ms[i].MedianTTFT = sp.MedianTTFT
				ms[i].SpeedSamples = sp.Samples
			}
		}
		cp.ModelSummary = ms
	}
	return &cp, true
}

// GetTokenHistory collects and aggregates token history across all live and archived sessions.
func GetTokenHistory(forceRefresh bool) (*TokenHistoryResponse, error) {
	MaybeRefreshDynamicPricingAsync()
	MaybeRefreshDynamicFXRatesAsync()

	now := time.Now()
	todayKey := now.Format("2006-01-02")
	ledgerPath, _ := tokenLedgerFilePath()
	wantPlanTier, _ := PlanMonthlyUSDForTier(LastKnownSubscriptionTier())

	// Fast path: 15s response cache hit under RLock (zero contention with concurrent readers).
	if !forceRefresh {
		historyMu.RLock()
		resp := cachedHistoryResp
		fresh := resp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && cachedHistoryPlanTier == wantPlanTier && now.Sub(cachedHistoryAt) < 15*time.Second
		historyMu.RUnlock()
		if fresh {
			fxRates, fxUpdatedAt, _ := SnapshotFXRates()
			if fxUpdatedAt == resp.FXUpdatedAt && len(resp.FXRates) > 0 {
				return resp, nil
			}
			historyMu.Lock()
			if cachedHistoryResp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && cachedHistoryPlanTier == wantPlanTier && now.Sub(cachedHistoryAt) < 15*time.Second {
				if patched, changed := patchHistoryFXAndSpeed(cachedHistoryResp, fxRates, fxUpdatedAt, nil); changed {
					cachedHistoryResp = patched
				}
				res := cachedHistoryResp
				historyMu.Unlock()
				return res, nil
			}
			historyMu.Unlock()
		}
	}

	// Singleflight outside historyMu so concurrent refreshes/cold scans coalesce cleanly
	// without blocking RLock cache readers or duplicating filesystem parsing.
	historyFlightMu.Lock()
	if fl := historyFlight; fl != nil && fl.ledgerPath == ledgerPath {
		historyFlightMu.Unlock()
		<-fl.done
		return fl.resp, fl.err
	}
	fl := &tokenHistoryFlight{done: make(chan struct{}), ledgerPath: ledgerPath}
	historyFlight = fl
	historyFlightMu.Unlock()

	var resp *TokenHistoryResponse
	var retErr error
	defer func() {
		fl.resp = resp
		fl.err = retErr
		historyFlightMu.Lock()
		if historyFlight == fl {
			historyFlight = nil
		}
		historyFlightMu.Unlock()
		close(fl.done)
	}()

	// Re-check 15s cache after entering singleflight (another flight may have just populated it).
	now = time.Now()
	todayKey = now.Format("2006-01-02")
	wantPlanTier, _ = PlanMonthlyUSDForTier(LastKnownSubscriptionTier())
	if !forceRefresh {
		historyMu.RLock()
		if cachedHistoryResp != nil && cachedLedgerPath == ledgerPath && cachedHistoryDayKey == todayKey && cachedHistoryPlanTier == wantPlanTier && now.Sub(cachedHistoryAt) < 15*time.Second {
			resp = cachedHistoryResp
			historyMu.RUnlock()
			fxRates, fxUpdatedAt, _ := SnapshotFXRates()
			if patched, changed := patchHistoryFXAndSpeed(resp, fxRates, fxUpdatedAt, nil); changed {
				historyMu.Lock()
				if cachedHistoryResp == resp {
					cachedHistoryResp = patched
				}
				historyMu.Unlock()
				resp = patched
			}
			return resp, nil
		}
		historyMu.RUnlock()
	}

	// Snapshot existing ledger metadata under lock so scanning & parsing run completely lock-free.
	type existingSessionSnap struct {
		size           int64
		modTimeNano    int64
		hasDefault     bool
		needsV4Reparse bool
		source         string
	}
	historyMu.Lock()
	ledger := getOrLoadTokenLedgerLocked(ledgerPath)
	ledgerVersion := ledger.Version
	existingSnaps := make(map[string]existingSessionSnap, len(ledger.Sessions))
	for key, sess := range ledger.Sessions {
		existingSnaps[key] = existingSessionSnap{
			size:           sess.Size,
			modTimeNano:    sess.ModTimeNano,
			hasDefault:     sessionHasDefaultModel(sess),
			needsV4Reparse: ledgerVersion < currentTokenHistoryLedgerVersion && sessionNeedsV4Reparse(sess),
			source:         sess.Source,
		}
	}
	historyMu.Unlock()

	jobs := collectTranscriptJobs()
	scanCache := newTokenHistoryScanCache(true)
	for _, job := range jobs {
		scanCache.registerCandidateConvID(job.source, job.convID)
	}
	for key, snap := range existingSnaps {
		src, cid, hasSep := strings.Cut(key, ":")
		if !hasSep {
			src = snap.source
			cid = key
		}
		scanCache.registerCandidateConvID(src, cid)
	}

	// Filter to changed/new/backfill-needed jobs (forceRefresh bypasses only the 15s TTL,
	// preserving per-file mtime+size skip for 10x-50x faster steady-state refreshes).
	type parseTask struct {
		key     string
		job     transcriptJob
		size    int64
		modNano int64
	}
	var toParse []parseTask
	for _, job := range jobs {
		if !isSafeConvID(job.convID) {
			continue
		}
		size, modNano, ok := resolveTranscriptJobStat(job)
		if !ok {
			continue
		}
		key := job.source + ":" + job.convID
		if snap, exists := existingSnaps[key]; exists && snap.size == size && snap.modTimeNano == modNano {
			needsBackfill := (snap.hasDefault && (ledgerVersion < currentTokenHistoryLedgerVersion || conversationDBExists(job.convID, job.source))) ||
				snap.needsV4Reparse
			if !needsBackfill {
				continue
			}
		}
		toParse = append(toParse, parseTask{key: key, job: job, size: size, modNano: modNano})
	}

	type parsedSessionResult struct {
		key  string
		sess ledgerSession
		ok   bool
	}
	parsedResults := make([]parsedSessionResult, len(toParse))
	if len(toParse) == 1 {
		sess, ok := parseTranscriptJobToSession(toParse[0].job, toParse[0].size, toParse[0].modNano, scanCache)
		parsedResults[0] = parsedSessionResult{key: toParse[0].key, sess: sess, ok: ok}
	} else if len(toParse) > 1 {
		workers := runtime.GOMAXPROCS(0)
		if workers > 4 {
			workers = 4
		}
		if workers < 2 {
			workers = 2
		}
		if workers > len(toParse) {
			workers = len(toParse)
		}
		taskCh := make(chan int, len(toParse))
		for i := range toParse {
			taskCh <- i
		}
		close(taskCh)
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := 0; w < workers; w++ {
			go func() {
				defer wg.Done()
				for idx := range taskCh {
					t := toParse[idx]
					sess, ok := parseTranscriptJobToSession(t.job, t.size, t.modNano, scanCache)
					parsedResults[idx] = parsedSessionResult{key: t.key, sess: sess, ok: ok}
				}
			}()
		}
		wg.Wait()
	}

	// Pre-resolve fallback models for any sessions still carrying legacy "default" entries
	// outside historyMu so sanitizeLedgerDefaultEntries never performs SQLite/subprocess I/O under lock.
	preResolvedDefaults := make(map[string]string)
	for key, snap := range existingSnaps {
		if !snap.hasDefault {
			continue
		}
		src, cid, hasSep := strings.Cut(key, ":")
		if !hasSep {
			src = snap.source
			cid = key
		}
		preResolvedDefaults[key] = resolveLedgerSessionFallbackModel(cid, src, scanCache)
	}
	for _, res := range parsedResults {
		if !res.ok || !sessionHasDefaultModel(res.sess) {
			continue
		}
		if _, already := preResolvedDefaults[res.key]; already {
			continue
		}
		src, cid, hasSep := strings.Cut(res.key, ":")
		if !hasSep {
			src = res.sess.Source
			cid = res.key
		}
		preResolvedDefaults[res.key] = resolveLedgerSessionFallbackModel(cid, src, scanCache)
	}

	var ledgerDiskBytes []byte
	var ledgerDiskSeq uint64
	planTier, planMonthlyUSD := PlanMonthlyUSDForTier(LastKnownSubscriptionTier())
	fxRates, fxUpdatedAt, _ := SnapshotFXRates()
	speedByModel := SnapshotModelSpeedStats()

	historyMu.Lock()
	ledger = getOrLoadTokenLedgerLocked(ledgerPath)
	dirty := false
	upgradingVersion := ledger.Version < currentTokenHistoryLedgerVersion
	for _, res := range parsedResults {
		if !res.ok {
			continue
		}
		if existing, exists := ledger.Sessions[res.key]; exists && !upgradingVersion {
			// Do not clobber a newer session archived concurrently (e.g. ArchiveConversationTokens before delete).
			if existing.ModTimeNano > res.sess.ModTimeNano ||
				(existing.ModTimeNano == res.sess.ModTimeNano && existing.Size > res.sess.Size) {
				continue
			}
		}
		ledger.Sessions[res.key] = res.sess
		dirty = true
	}
	if sanitizeLedgerDefaultEntriesWithResolved(ledger, scanCache, preResolvedDefaults) {
		dirty = true
	}
	if ledger.Version < currentTokenHistoryLedgerVersion {
		if repriceLedgerSessions(ledger) {
			dirty = true
		}
		ledger.Version = currentTokenHistoryLedgerVersion
		dirty = true
	}

	if dirty && ledgerPath != "" {
		if b, mErr := json.Marshal(ledger); mErr == nil {
			ledgerSeq++
			ledgerDiskBytes = b
			ledgerDiskSeq = ledgerSeq
		} else {
			slog.Warn("[TokenLedger] failed to marshal token history ledger", "err", mErr)
		}
	}

	// Steady-state fast path: when no sessions changed and day/plan/ledgerPath match,
	// return cached aggregation immediately without re-scanning all ledger sessions.
	if !dirty && cachedHistoryResp != nil && cachedLedgerPath == ledgerPath &&
		cachedHistoryDayKey == todayKey && cachedHistoryPlanTier == planTier {
		if patched, changed := patchHistoryFXAndSpeed(cachedHistoryResp, fxRates, fxUpdatedAt, speedByModel); changed {
			cachedHistoryResp = patched
		}
		cachedHistoryAt = now
		resp = cachedHistoryResp
		historyMu.Unlock()
		return resp, nil
	}

	dailyMap := make(map[string]*DailyTokenRecord)
	modelTotals := make(map[string]*ModelTokenBreakdown)
	var totalTokens, desktopTokens, cliTokens int64
	var totalCostUSD, thisMonthCostUSD float64
	var totalSteps int

	sevenDaysStart := now.AddDate(0, 0, -6).Format("2006-01-02")
	monthPrefix := now.Format("2006-01")
	var todayTokens, last7dTokens, thisMonthTokens int64

	for _, sess := range ledger.Sessions {
		for dateKey, dayRec := range sess.Days {
			day, ok := dailyMap[dateKey]
			if !ok {
				day = &DailyTokenRecord{
					Date:         dateKey,
					Models:       make(map[string]int64),
					ModelDetails: make(map[string]*ModelTokenBreakdown),
				}
				dailyMap[dateKey] = day
			}

			day.Total += dayRec.Total
			day.Input += dayRec.Input
			day.Output += dayRec.Output
			day.CacheRead += dayRec.CacheRead
			day.Thinking += dayRec.Thinking
			day.Steps += dayRec.Steps
			day.CostUSD += dayRec.CostUSD

			if len(dayRec.ModelDetails) > 0 {
				for rawKey, md := range dayRec.ModelDetails {
					if md == nil || md.Total <= 0 {
						continue
					}
					modelKey := normalizeModelDisplayName(rawKey)
					if modelKey == "" || strings.EqualFold(modelKey, "default") {
						continue
					}
					day.Models[modelKey] += md.Total
					mergeModelBreakdown(day.ModelDetails, modelKey, md.Total, md.Input, md.Output, md.CacheRead, md.Thinking, md.Steps, md.CostUSD)
					mergeModelBreakdown(modelTotals, modelKey, md.Total, md.Input, md.Output, md.CacheRead, md.Thinking, md.Steps, md.CostUSD)
				}
			} else {
				// Legacy archived session (pre-v4) without per-model breakdown: reconstruct cleanly from day totals.
				var validKeys []string
				var modelSum int64
				for rawKey, cnt := range dayRec.Models {
					modelKey := normalizeModelDisplayName(rawKey)
					if modelKey == "" || strings.EqualFold(modelKey, "default") || cnt <= 0 {
						continue
					}
					validKeys = append(validKeys, rawKey)
					modelSum += cnt
				}
				for _, rawKey := range validKeys {
					cnt := dayRec.Models[rawKey]
					modelKey := normalizeModelDisplayName(rawKey)
					day.Models[modelKey] += cnt
					var mIn, mOut, mCache, mThink int64
					var mSteps int
					var mCost float64
					if len(validKeys) == 1 {
						mIn = dayRec.Input
						mOut = dayRec.Output
						mCache = dayRec.CacheRead
						mThink = dayRec.Thinking
						mSteps = dayRec.Steps
						mCost = dayRec.CostUSD
					} else if modelSum > 0 {
						ratio := float64(cnt) / float64(modelSum)
						mIn = int64(float64(dayRec.Input) * ratio)
						mOut = int64(float64(dayRec.Output) * ratio)
						mCache = int64(float64(dayRec.CacheRead) * ratio)
						mThink = int64(float64(dayRec.Thinking) * ratio)
						mSteps = int(float64(dayRec.Steps)*ratio + 0.5)
						if mSteps < 1 && dayRec.Steps > 0 {
							mSteps = 1
						}
						mCost = dayRec.CostUSD * ratio
					}
					mergeModelBreakdown(day.ModelDetails, modelKey, cnt, mIn, mOut, mCache, mThink, mSteps, mCost)
					mergeModelBreakdown(modelTotals, modelKey, cnt, mIn, mOut, mCache, mThink, mSteps, mCost)
				}
			}

			totalTokens += dayRec.Total
			totalCostUSD += dayRec.CostUSD
			totalSteps += dayRec.Steps
			if sess.Source == "cli" {
				cliTokens += dayRec.Total
			} else {
				desktopTokens += dayRec.Total
			}

			if dateKey == todayKey {
				todayTokens += dayRec.Total
			}
			if dateKey >= sevenDaysStart && dateKey <= todayKey {
				last7dTokens += dayRec.Total
			}
			if strings.HasPrefix(dateKey, monthPrefix) {
				thisMonthTokens += dayRec.Total
				thisMonthCostUSD += dayRec.CostUSD
			}
		}
	}

	// Build sorted active days matrix
	var dates []string
	for d := range dailyMap {
		dates = append(dates, d)
	}
	sort.Strings(dates)

	var dailyMatrix []DailyTokenRecord
	for _, d := range dates {
		rec := *dailyMap[d]
		rec.CostUSD = roundCost4(rec.CostUSD)
		if len(rec.ModelDetails) > 0 {
			rounded := make(map[string]*ModelTokenBreakdown, len(rec.ModelDetails))
			for k, v := range rec.ModelDetails {
				cp := *v
				cp.CostUSD = roundCost4(cp.CostUSD)
				rounded[k] = &cp
			}
			rec.ModelDetails = rounded
		}
		dailyMatrix = append(dailyMatrix, rec)
	}

	modelSummary := make([]ModelTokenBreakdown, 0, len(modelTotals))
	for _, v := range modelTotals {
		cp := *v
		cp.CostUSD = roundCost4(cp.CostUSD)
		if sp, ok := speedByModel[cp.Model]; ok && sp.Samples > 0 {
			cp.MedianTPS = sp.MedianTPS
			cp.MedianTTFT = sp.MedianTTFT
			cp.SpeedSamples = sp.Samples
		}
		modelSummary = append(modelSummary, cp)
	}
	sort.Slice(modelSummary, func(i, j int) bool {
		if modelSummary[i].Total != modelSummary[j].Total {
			return modelSummary[i].Total > modelSummary[j].Total
		}
		return modelSummary[i].Model < modelSummary[j].Model
	})

	var roiMultiple float64
	if planMonthlyUSD > 0 && thisMonthCostUSD > 0 {
		roiMultiple = math.Round((thisMonthCostUSD/planMonthlyUSD)*10) / 10
	}

	cnyRate := fxRates["CNY"]
	if cnyRate <= 0 {
		cnyRate = builtInFallbackFXRates["CNY"]
	}

	summary := TokenHistorySummary{
		TotalTokens:        totalTokens,
		TodayTokens:        todayTokens,
		Last7dTokens:       last7dTokens,
		ThisMonthTokens:    thisMonthTokens,
		ThisMonthCostUSD:   float64(int(thisMonthCostUSD*100+0.5)) / 100,
		DesktopTokens:      desktopTokens,
		CLITokens:          cliTokens,
		EstimatedCostUSD:   float64(int(totalCostUSD*100+0.5)) / 100,
		EstimatedCostCNY:   float64(int(totalCostUSD*cnyRate*100+0.5)) / 100,
		PlanTier:           planTier,
		PlanMonthlyUSD:     planMonthlyUSD,
		MonthlyROIMultiple: roiMultiple,
		ActiveDays:         len(dailyMatrix),
		TotalSteps:         totalSteps,
	}

	cachedHistoryResp = &TokenHistoryResponse{
		UpdatedAt:    now.UnixMilli(),
		Summary:      summary,
		DailyMatrix:  dailyMatrix,
		ModelSummary: modelSummary,
		FXRates:      fxRates,
		FXUpdatedAt:  fxUpdatedAt,
	}
	cachedHistoryAt = now
	cachedHistoryDayKey = todayKey
	cachedHistoryPlanTier = planTier
	resp = cachedHistoryResp
	historyMu.Unlock()

	if len(ledgerDiskBytes) > 0 && ledgerPath != "" {
		if err := persistTokenLedgerBytes(ledgerPath, ledgerDiskBytes, ledgerDiskSeq); err != nil {
			slog.Warn("[TokenLedger] failed to persist token history ledger", "err", err)
		}
	}

	return resp, nil
}
