package proxy

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/procutil"
)

// AntigravityLocalStore provides direct, zero-RPC read access to Antigravity's local SQLite database
// (conversation_summaries.db) introduced in Antigravity 2.26+. It supports:
// 1. Lightning-fast global FTS5 full-text search across conversations, steps, and workspace files.
// 2. Zero-RPC conversation summaries fallback and metadata hydration (including parent-child hierarchy).

type SearchMatchRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type ConversationSearchResult struct {
	CascadeID            string             `json:"cascadeId"`
	Title                string             `json:"title"`
	WorkspaceName        string             `json:"workspaceName,omitempty"`
	LastModifiedTime     string             `json:"lastModifiedTime,omitempty"`
	Snippet              string             `json:"snippet"`
	SnippetMatchRanges   []SearchMatchRange `json:"snippetMatchRanges"`
	MatchSource          string             `json:"matchSource,omitempty"`
	MatchedStepIndex     int                `json:"matchedStepIndex,omitempty"`
	IsSideQuestion       bool               `json:"isSideQuestion,omitempty"`
	ParentConversationID string             `json:"parentConversationId,omitempty"`
}

type ConversationSearchResponse struct {
	Results []ConversationSearchResult `json:"results"`
}

type LocalConversationSummary struct {
	ConversationID       string `json:"conversationId"`
	Title                string `json:"title"`
	Preview              string `json:"preview"`
	StepCount            int    `json:"stepCount"`
	LastModifiedTime     string `json:"lastModifiedTime"`
	WorkspaceURIs        string `json:"workspaceUris"`
	Status               string `json:"status"`
	ParentConversationID string `json:"parentConversationId,omitempty"`
	NestingDepth         int    `json:"nestingDepth,omitempty"`
}

type searchCacheEntry struct {
	results []ConversationSearchResult
	at      time.Time
}

type summariesCacheEntry struct {
	data  map[string]map[string]interface{}
	at    time.Time
	stamp string
}

type hierarchyDBRefreshState struct {
	stamp          sqliteDBStampKey
	lastScannedAt  time.Time
	lastRecheckAt  time.Time
	lastFailedAt   time.Time
	hasScannedOnce bool
}

var (
	localStoreMu   sync.RWMutex
	searchCache    = make(map[string]searchCacheEntry)
	searchCacheTTL = 3 * time.Second
	ftsSearchSem   = make(chan struct{}, 2)

	cachedSummariesMap    map[string]map[string]interface{}
	cachedSummariesAt     time.Time
	cachedSummariesStamp  string
	cachedSummariesDBPath string
	cachedSummariesByPath = make(map[string]*summariesCacheEntry)
	summariesCacheTTL     = 3 * time.Second
	summariesFlights      flightGroup[map[string]map[string]interface{}]

	hierarchyMu                     sync.RWMutex
	hierarchyCache                  = make(map[string]hierarchyMeta)
	hierarchyReadOnlySnap           map[string]hierarchyMeta
	hierarchyDBStamp                string
	hierarchyDBStampVal             sqliteDBStampKey
	hierarchyDBStampByPath          = make(map[string]sqliteDBStampKey)
	hierarchyDBRefreshByPath        = make(map[string]hierarchyDBRefreshState)
	hierarchyFlights                flightGroup[map[string]hierarchyMeta]
	readConversationSummariesPureGo = cockpit.ReadConversationSummariesPureGo

	// Minimum refresh intervals under continuous conversation_summaries.db-wal churn.
	// Cold scans and brand-new unknown cascade IDs bypass these cooldowns immediately.
	hierarchyRunningRecheckCooldown = 3 * time.Second
	visibilityMetaRefreshCooldown   = 3 * time.Second
	hierarchyFailureCooldown        = 15 * time.Second
	hierarchyNowFn                  = time.Now
)

const maxHierarchyCacheEntries = 8192

func pruneHierarchyCacheLocked() {
	if len(hierarchyCache) < maxHierarchyCacheEntries {
		return
	}
	hierarchyReadOnlySnap = nil
	for cid, meta := range hierarchyCache {
		if IsDeletedCascade(cid) || (meta.parentID == "" && !meta.hiddenAlways && !meta.defaultCLIProject && !meta.hasSubagentOrScript && !meta.isStandaloneFork && !meta.interactivelyResumed) {
			delete(hierarchyCache, cid)
			if len(hierarchyCache) <= maxHierarchyCacheEntries*3/4 {
				return
			}
		}
	}
	for cid := range hierarchyCache {
		delete(hierarchyCache, cid)
		if len(hierarchyCache) <= maxHierarchyCacheEntries/2 {
			return
		}
	}
}

type hierarchyMeta struct {
	parentID             string
	depth                int
	hiddenAlways         bool
	defaultCLIProject    bool
	hasSubagentOrScript  bool
	isStandaloneFork     bool
	interactivelyResumed bool
}

func snapshotHierarchyCacheReadOnly() map[string]hierarchyMeta {
	hierarchyMu.RLock()
	if hierarchyDBStamp != "" && hierarchyReadOnlySnap != nil && len(hierarchyReadOnlySnap) == len(hierarchyCache) {
		snap := hierarchyReadOnlySnap
		hierarchyMu.RUnlock()
		return snap
	}
	hierarchyMu.RUnlock()

	hierarchyMu.Lock()
	if hierarchyDBStamp != "" && hierarchyReadOnlySnap != nil && len(hierarchyReadOnlySnap) == len(hierarchyCache) {
		snap := hierarchyReadOnlySnap
		hierarchyMu.Unlock()
		return snap
	}
	cp := make(map[string]hierarchyMeta, len(hierarchyCache))
	for k, v := range hierarchyCache {
		cp[k] = v
	}
	if hierarchyDBStamp != "" {
		hierarchyReadOnlySnap = cp
	}
	hierarchyMu.Unlock()
	return cp
}

func isHierarchyDBStampStale(dbPath string) bool {
	if strings.TrimSpace(dbPath) == "" {
		return false
	}
	curStampVal, hasStampVal := readSQLiteDBStampKey(dbPath)
	if !hasStampVal {
		return false
	}
	hierarchyMu.RLock()
	defer hierarchyMu.RUnlock()
	if hierarchyDBStamp == "" {
		return true
	}
	if prevVal, ok := hierarchyDBStampByPath[dbPath]; ok {
		return curStampVal != prevVal
	}
	return curStampVal != hierarchyDBStampVal
}

// isHierarchyVisibilityRefreshDue reports whether dbPath is both outside the minimum
// visibility refresh cooldown and has a changed DB+WAL stamp.
func isHierarchyVisibilityRefreshDue(dbPath string) bool {
	if strings.TrimSpace(dbPath) == "" {
		return false
	}
	if cooldown := visibilityMetaRefreshCooldown; cooldown > 0 {
		now := hierarchyNowFn()
		hierarchyMu.RLock()
		if hierarchyDBStamp != "" {
			if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && st.hasScannedOnce && !st.lastScannedAt.IsZero() && now.Sub(st.lastScannedAt) < cooldown {
				hierarchyMu.RUnlock()
				return false
			}
		}
		hierarchyMu.RUnlock()
	}
	return isHierarchyDBStampStale(dbPath)
}

func recordHierarchyDBRefreshLocked(dbPath string, stampVal sqliteDBStampKey, hasStamp bool, now time.Time, markRecheck bool) {
	if hierarchyDBStamp == "" {
		clear(hierarchyDBStampByPath)
		clear(hierarchyDBRefreshByPath)
	}
	if hasStamp {
		stampStr := stampVal.format()
		if hierarchyDBStampByPath == nil || len(hierarchyDBStampByPath) >= 8 {
			hierarchyDBStampByPath = make(map[string]sqliteDBStampKey)
		}
		hierarchyDBStampByPath[dbPath] = stampVal
		hierarchyDBStamp = stampStr
		hierarchyDBStampVal = stampVal
	}
	if hierarchyDBRefreshByPath == nil || len(hierarchyDBRefreshByPath) >= 8 {
		hierarchyDBRefreshByPath = make(map[string]hierarchyDBRefreshState)
	}
	st := hierarchyDBRefreshByPath[dbPath]
	if hasStamp {
		st.stamp = stampVal
	}
	st.lastScannedAt = now
	st.lastFailedAt = time.Time{}
	st.hasScannedOnce = true
	if markRecheck {
		st.lastRecheckAt = now
	}
	hierarchyDBRefreshByPath[dbPath] = st
}

type sqliteDBStampKey struct {
	dbPath  string
	dbNano  int64
	dbSize  int64
	walNano int64
	walSize int64
}

func readSQLiteDBStampKey(dbPath string) (sqliteDBStampKey, bool) {
	fi, err := os.Stat(dbPath)
	if err != nil {
		return sqliteDBStampKey{}, false
	}
	var walNano, walSize int64
	if wfi, werr := os.Stat(dbPath + "-wal"); werr == nil {
		walNano = wfi.ModTime().UnixNano()
		walSize = wfi.Size()
	}
	return sqliteDBStampKey{
		dbPath:  dbPath,
		dbNano:  fi.ModTime().UnixNano(),
		dbSize:  fi.Size(),
		walNano: walNano,
		walSize: walSize,
	}, true
}

func (k sqliteDBStampKey) format() string {
	return fmt.Sprintf("%s|%d|%d|%d|%d", k.dbPath, k.dbNano, k.dbSize, k.walNano, k.walSize)
}

func sqliteDBStamp(dbPath string) string {
	k, ok := readSQLiteDBStampKey(dbPath)
	if !ok {
		return ""
	}
	return k.format()
}

// getAntigravityDBPath returns the absolute path to conversation_summaries.db if it exists,
// checking ~/.gemini/antigravity first and falling back to ~/.gemini/antigravity-cli.
func getAntigravityDBPath() string {
	p := resolveAntigravitySubPath("conversation_summaries.db")
	if p == "" {
		return ""
	}
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		return p
	}
	return ""
}

const (
	ftsMarkerStart = "\x01MGYB\x02"
	ftsMarkerEnd   = "\x01MGYE\x02"
)

func parseFTSSnippetRanges(marked string) (string, []SearchMatchRange) {
	ranges := make([]SearchMatchRange, 0)
	var clean strings.Builder
	clean.Grow(len(marked))
	runeOffset := 0
	rem := marked
	for {
		bStart := strings.Index(rem, ftsMarkerStart)
		if bStart < 0 {
			clean.WriteString(rem)
			break
		}
		prefix := rem[:bStart]
		clean.WriteString(prefix)
		runeOffset += utf8.RuneCountInString(prefix)

		afterStart := rem[bStart+len(ftsMarkerStart):]
		bEnd := strings.Index(afterStart, ftsMarkerEnd)
		if bEnd < 0 {
			clean.WriteString(afterStart)
			break
		}
		matched := afterStart[:bEnd]
		matchLen := utf8.RuneCountInString(matched)
		clean.WriteString(matched)
		ranges = append(ranges, SearchMatchRange{
			Start: runeOffset,
			End:   runeOffset + matchLen,
		})
		runeOffset += matchLen
		rem = afterStart[bEnd+len(ftsMarkerEnd):]
	}
	return clean.String(), ranges
}

func safeSQLiteDBArg(dbPath string) (string, error) {
	clean := filepath.Clean(strings.TrimSpace(dbPath))
	if clean == "" || clean == "." || strings.ContainsAny(clean, "\x00\r\n") {
		return "", fmt.Errorf("invalid sqlite database path")
	}
	if strings.HasPrefix(clean, "-") {
		clean = "." + string(filepath.Separator) + clean
	}
	return clean, nil
}

func searchConversationsViaSQLiteCLI(ctx context.Context, dbPath, query string, limit int) ([]ConversationSearchResult, error) {
	safeDB, err := safeSQLiteDBArg(dbPath)
	if err != nil {
		return nil, err
	}
	bin, roFlag, err := findSQLiteExecutable()
	if err != nil {
		return nil, err
	}

	runMatch := func(matchExpr string) ([]byte, error) {
		hexMatch := hex.EncodeToString([]byte(matchExpr))
		hexStart := hex.EncodeToString([]byte(ftsMarkerStart))
		hexEnd := hex.EncodeToString([]byte(ftsMarkerEnd))
		sqlQuery := fmt.Sprintf(`SELECT f.conversation_id AS cid, COALESCE(NULLIF(c.title, ''), COALESCE(f.title, '')) AS title, COALESCE(NULLIF(f.project, ''), COALESCE(f.workspace, '')) AS ws, COALESCE(snippet(conversations_fts, 13, CAST(X'%s' AS TEXT), CAST(X'%s' AS TEXT), '...', 12), '') AS snip, COALESCE(f.chunk_first_step, 0) AS step_idx, COALESCE(CAST(c.last_modified_time AS TEXT), '') AS mod_time FROM conversations_fts f LEFT JOIN conversation_summaries c ON f.conversation_id = c.conversation_id WHERE conversations_fts MATCH CAST(X'%s' AS TEXT) ORDER BY rank LIMIT %d`,
			hexStart, hexEnd, hexMatch, limit)

		execCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()

		args := make([]string, 0, 6)
		if roFlag {
			args = append(args, "-readonly")
		}
		args = append(args, "-cmd", ".timeout 2500", "-json", safeDB, sqlQuery)
		cmd := procutil.HideWindow(exec.CommandContext(execCtx, bin, args...))
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if runErr := cmd.Run(); runErr != nil {
			return nil, fmt.Errorf("%w: %s", runErr, strings.TrimSpace(errBuf.String()))
		}
		return bytes.TrimSpace(outBuf.Bytes()), nil
	}

	rawJSON, err := runMatch(query)
	if err != nil {
		// Retry safely as a quoted FTS5 phrase when user input contains bare FTS operators/quotes.
		safePhrase := `"` + strings.ReplaceAll(query, `"`, `""`) + `"`
		rawJSON, err = runMatch(safePhrase)
		if err != nil {
			return nil, err
		}
	}
	if len(rawJSON) == 0 {
		return []ConversationSearchResult{}, nil
	}

	var rows []struct {
		CID     string `json:"cid"`
		Title   string `json:"title"`
		WS      string `json:"ws"`
		Snip    string `json:"snip"`
		StepIdx int    `json:"step_idx"`
		ModTime string `json:"mod_time"`
	}
	if err := json.Unmarshal(rawJSON, &rows); err != nil {
		return nil, err
	}
	out := make([]ConversationSearchResult, 0, len(rows))
	for _, r := range rows {
		title := r.Title
		if title == "" {
			title = "未命名会话"
		}
		cleanSnip, ranges := parseFTSSnippetRanges(r.Snip)
		out = append(out, ConversationSearchResult{
			CascadeID:          r.CID,
			Title:              title,
			WorkspaceName:      r.WS,
			LastModifiedTime:   r.ModTime,
			Snippet:            cleanSnip,
			SnippetMatchRanges: ranges,
			MatchSource:        "conversation_fts",
			MatchedStepIndex:   r.StepIdx,
		})
	}
	return out, nil
}

// SearchConversationsFTS5 performs a full-text search directly against Antigravity's conversations_fts virtual table.
func SearchConversationsFTS5(ctx context.Context, query string, limit int) ([]ConversationSearchResult, error) {
	return SearchConversationsFTS5ForDB(ctx, getAntigravityDBPath(), query, limit)
}

// SearchConversationsFTS5ForDB performs a full-text search against a specific conversation_summaries.db path.
func SearchConversationsFTS5ForDB(ctx context.Context, dbPath, query string, limit int) ([]ConversationSearchResult, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}

	if dbPath == "" {
		return nil, fmt.Errorf("antigravity conversation database not found")
	}

	cacheKey := fmt.Sprintf("%s|%d|%s", dbPath, limit, query)
	now := time.Now()
	localStoreMu.RLock()
	if entry, ok := searchCache[cacheKey]; ok && now.Sub(entry.at) < searchCacheTTL {
		cp := append([]ConversationSearchResult(nil), entry.results...)
		localStoreMu.RUnlock()
		return cp, nil
	}
	localStoreMu.RUnlock()

	select {
	case ftsSearchSem <- struct{}{}:
		defer func() { <-ftsSearchSem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	storeCached := func(results []ConversationSearchResult) {
		localStoreMu.Lock()
		if len(searchCache) >= 16 {
			for k, v := range searchCache {
				if time.Since(v.at) >= searchCacheTTL {
					delete(searchCache, k)
				}
			}
			if len(searchCache) >= 16 {
				for k := range searchCache {
					delete(searchCache, k)
					break
				}
			}
		}
		searchCache[cacheKey] = searchCacheEntry{
			results: append([]ConversationSearchResult(nil), results...),
			at:      time.Now(),
		}
		localStoreMu.Unlock()
	}

	// Fast path: lightweight `sqlite3 -readonly -json` subprocess before falling back to python3.
	if cliResults, cliErr := searchConversationsViaSQLiteCLI(ctx, dbPath, query, limit); cliErr == nil {
		storeCached(cliResults)
		return cliResults, nil
	}

	pyResults, err := searchConversationsFTS5ViaPython(ctx, dbPath, query, limit)
	if err != nil {
		return nil, err
	}
	storeCached(pyResults)
	return pyResults, nil
}

func searchConversationsFTS5ViaPython(ctx context.Context, dbPath, query string, limit int) ([]ConversationSearchResult, error) {
	pyBin, err := findPythonExecutable()
	if err != nil {
		return nil, fmt.Errorf("python runtime required for SQLite FTS5 query: %w", err)
	}

	pyScript := `
import os, sqlite3, json, sys, time

db_path = sys.argv[1]
query = sys.argv[2]
limit = int(sys.argv[3])

def open_db(path):
    last_err = None
    for attempt in range(3):
        for uri_flag, conn_str in [(True, f'file:{path}?mode=ro'), (False, path)]:
            conn = None
            try:
                conn = sqlite3.connect(conn_str, uri=uri_flag, timeout=3.0)
                try:
                    conn.execute('PRAGMA busy_timeout = 2500')
                    if not uri_flag:
                        conn.execute('PRAGMA query_only = ON')
                except Exception:
                    pass
                test_cur = conn.cursor()
                test_cur.execute('SELECT 1 FROM sqlite_master LIMIT 1')
                test_cur.close()
                return conn
            except Exception as e:
                last_err = e
                if conn:
                    try:
                        conn.close()
                    except Exception:
                        pass
        time.sleep(0.1)
    raise last_err or sqlite3.OperationalError(f'unable to open database file: {path}')

conn = open_db(db_path)
cur = conn.cursor()
sql = '''
SELECT f.conversation_id, COALESCE(NULLIF(c.title, ''), f.title), COALESCE(NULLIF(f.project, ''), f.workspace), 
       COALESCE(snippet(conversations_fts, 13, '<b>', '</b>', '...', 12), ''),
       f.chunk_first_step, c.last_modified_time
FROM conversations_fts f
LEFT JOIN conversation_summaries c ON f.conversation_id = c.conversation_id
WHERE conversations_fts MATCH ?
ORDER BY rank
LIMIT ?
'''
try:
    cur.execute(sql, (query, limit))
except sqlite3.OperationalError:
    safe_query = '"' + query.replace('"', '""') + '"'
    cur.execute(sql, (safe_query, limit))
rows = cur.fetchall()
results = []
for r in rows:
    cid, title, ws, snip, step_idx, mod_time = r
    snip = snip or ''
    clean_snip = snip.replace('<b>', '').replace('</b>', '')
    ranges = []
    curr = snip
    offset = 0
    while '<b>' in curr:
        b_start = curr.find('<b>')
        b_end = curr.find('</b>', b_start)
        if b_end == -1: break
        start_idx = len(curr[:b_start].replace('<b>', '').replace('</b>', '')) + offset
        match_len = len(curr[b_start+3:b_end])
        ranges.append({'start': start_idx, 'end': start_idx + match_len})
        offset += len(curr[:b_end+4].replace('<b>', '').replace('</b>', ''))
        curr = curr[b_end+4:]
        
    results.append({
        'cascadeId': cid,
        'title': title or '未命名会话',
        'workspaceName': ws or '',
        'lastModifiedTime': str(mod_time) if mod_time else '',
        'snippet': clean_snip,
        'snippetMatchRanges': ranges,
        'matchSource': 'conversation_fts',
        'matchedStepIndex': step_idx or 0
    })
sys.stdout.buffer.write(json.dumps({'results': results}, ensure_ascii=False).encode('utf-8'))
`

	execCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	cmd := procutil.HideWindow(exec.CommandContext(execCtx, pyBin, "-c", pyScript, dbPath, query, fmt.Sprintf("%d", limit)))
	cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
	var outBuf, errBuf bytes.Buffer
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf

	if err := cmd.Run(); err != nil {
		slog.Warn("[LocalStore] FTS5 query failed", "err", err, "stderr", errBuf.String())
		return nil, fmt.Errorf("fts5 execution error: %v (%s)", err, errBuf.String())
	}

	var searchResp ConversationSearchResponse
	if err := json.Unmarshal(outBuf.Bytes(), &searchResp); err != nil {
		return nil, fmt.Errorf("failed to decode search json: %w", err)
	}

	return searchResp.Results, nil
}

// FetchLocalConversationSummaries retrieves conversation summaries directly from conversation_summaries.db.
// It returns a map compatible with LanguageServer's GetAllCascadeTrajectories response.
func FetchLocalConversationSummaries(ctx context.Context) (map[string]map[string]interface{}, error) {
	return FetchLocalConversationSummariesForDB(ctx, getAntigravityDBPath())
}

func getSummariesCacheEntryLocked(dbPath string) *summariesCacheEntry {
	if cachedSummariesMap == nil {
		// Honor test/manual resets that clear cachedSummariesMap = nil.
		return nil
	}
	if entry, ok := cachedSummariesByPath[dbPath]; ok && entry != nil && entry.data != nil {
		return entry
	}
	if cachedSummariesDBPath == dbPath && cachedSummariesMap != nil {
		return &summariesCacheEntry{
			data:  cachedSummariesMap,
			at:    cachedSummariesAt,
			stamp: cachedSummariesStamp,
		}
	}
	return nil
}

func storeSummariesCacheEntryLocked(dbPath string, res map[string]map[string]interface{}, stamp string, now time.Time) {
	if cachedSummariesMap == nil {
		clear(cachedSummariesByPath)
	}
	if cachedSummariesByPath == nil || len(cachedSummariesByPath) >= 8 {
		cachedSummariesByPath = make(map[string]*summariesCacheEntry)
	}
	cachedSummariesByPath[dbPath] = &summariesCacheEntry{
		data:  res,
		at:    now,
		stamp: stamp,
	}
	cachedSummariesMap = res
	cachedSummariesAt = now
	cachedSummariesStamp = stamp
	cachedSummariesDBPath = dbPath
}

// FetchLocalConversationSummariesForDB retrieves conversation summaries from a specific conversation_summaries.db path.
func FetchLocalConversationSummariesForDB(ctx context.Context, dbPath string) (map[string]map[string]interface{}, error) {
	return fetchLocalConversationSummariesForDB(ctx, dbPath, false)
}

func fetchLocalConversationSummariesForDB(ctx context.Context, dbPath string, skipPureAndCLI bool) (map[string]map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	localStoreMu.RLock()
	var fallbackCache map[string]map[string]interface{}
	var prevStamp string
	if dbPath != "" {
		if entry := getSummariesCacheEntryLocked(dbPath); entry != nil {
			if time.Since(entry.at) < summariesCacheTTL {
				res := entry.data
				localStoreMu.RUnlock()
				return res, nil
			}
			fallbackCache = entry.data
			prevStamp = entry.stamp
		}
	}
	localStoreMu.RUnlock()

	if dbPath == "" {
		return nil, fmt.Errorf("antigravity conversation database not found")
	}

	curStamp := sqliteDBStamp(dbPath)
	if fallbackCache != nil && curStamp != "" && curStamp == prevStamp {
		localStoreMu.Lock()
		if entry := getSummariesCacheEntryLocked(dbPath); entry != nil && entry.stamp == curStamp {
			now := time.Now()
			entry.at = now
			if cachedSummariesDBPath == dbPath {
				cachedSummariesAt = now
			}
		}
		localStoreMu.Unlock()
		return fallbackCache, nil
	}

	if err := ctx.Err(); err != nil {
		if fallbackCache != nil {
			return fallbackCache, nil
		}
		return nil, err
	}

	res, err := summariesFlights.doCtx(ctx, dbPath, func() (map[string]map[string]interface{}, error) {
		// Detached bounded leader context so a single short-deadline waiter cannot abort
		// the shared scan for sibling callers, while doCtx still lets tight callers stop waiting.
		leaderCtx, leaderCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer leaderCancel()

		stamp := sqliteDBStamp(dbPath)
		localStoreMu.RLock()
		var fb map[string]map[string]interface{}
		if entry := getSummariesCacheEntryLocked(dbPath); entry != nil {
			if time.Since(entry.at) < summariesCacheTTL || (stamp != "" && stamp == entry.stamp) {
				res := entry.data
				localStoreMu.RUnlock()
				return res, nil
			}
			fb = entry.data
		}
		localStoreMu.RUnlock()

		if !skipPureAndCLI {
			preStampVal, preHasStamp := readSQLiteDBStampKey(dbPath)
			if pureRes, pureErr := fetchSummariesViaPureGo(dbPath); pureErr == nil && pureRes != nil {
				finalStamp := sqliteDBStamp(dbPath)
				now := time.Now()
				localStoreMu.Lock()
				storeSummariesCacheEntryLocked(dbPath, pureRes, finalStamp, now)
				localStoreMu.Unlock()
				seedHierarchyCacheFromSummariesForDB(dbPath, pureRes, preStampVal, preHasStamp, now)
				return pureRes, nil
			}

			if sqliteRes, sqliteErr := fetchSummariesViaSQLiteCLI(leaderCtx, dbPath); sqliteErr == nil && sqliteRes != nil {
				finalStamp := sqliteDBStamp(dbPath)
				localStoreMu.Lock()
				storeSummariesCacheEntryLocked(dbPath, sqliteRes, finalStamp, time.Now())
				localStoreMu.Unlock()
				seedHierarchyCacheFromSummaries(sqliteRes)
				return sqliteRes, nil
			}
		}

		pyBin, err := findPythonExecutable()
		if err != nil {
			if fb != nil {
				return fb, nil
			}
			return nil, fmt.Errorf("python runtime required: %w", err)
		}

		pyScript := `
import os, sqlite3, json, sys, time

db_path = sys.argv[1]

def open_db(path):
    last_err = None
    for attempt in range(3):
        for uri_flag, conn_str in [(True, f'file:{path}?mode=ro'), (False, path)]:
            conn = None
            try:
                conn = sqlite3.connect(conn_str, uri=uri_flag, timeout=3.0)
                try:
                    conn.execute('PRAGMA busy_timeout = 2500')
                    if not uri_flag:
                        conn.execute('PRAGMA query_only = ON')
                except Exception:
                    pass
                test_cur = conn.cursor()
                test_cur.execute('SELECT 1 FROM sqlite_master LIMIT 1')
                test_cur.close()
                return conn
            except Exception as e:
                last_err = e
                if conn:
                    try:
                        conn.close()
                    except Exception:
                        pass
        time.sleep(0.1)
    raise last_err or sqlite3.OperationalError(f'unable to open database file: {path}')

conn = open_db(db_path)
cur = conn.cursor()
cur.execute("PRAGMA table_info(conversation_summaries)")
cols = {row[1] for row in cur.fetchall()}
src_expr = "COALESCE(source, '')" if "source" in cols else "''"
pid_expr = "COALESCE(project_id, '')" if "project_id" in cols else "''"
lui_expr = "COALESCE(CAST(last_user_input_time AS TEXT), '')" if "last_user_input_time" in cols else "''"
sql = f'''
SELECT conversation_id, title, preview, step_count, last_modified_time, 
       workspace_uris, status, parent_conversation_id, nesting_depth,
       {src_expr}, {pid_expr}, {lui_expr}
FROM conversation_summaries
ORDER BY last_modified_time DESC
'''
cur.execute(sql)
rows = cur.fetchall()
summaries = {}
for r in rows:
    cid, title, preview, step_count, mod_time, ws_uris, status, parent_id, depth, source, project_id, last_user_input_time = r
    status_str = "CASCADE_RUN_STATUS_COMPLETED"
    if status == "running" or status == "CASCADE_RUN_STATUS_RUNNING":
        status_str = "CASCADE_RUN_STATUS_RUNNING"
    elif status == "error" or status == "CASCADE_RUN_STATUS_ERROR":
        status_str = "CASCADE_RUN_STATUS_ERROR"
        
    parsed_ws = []
    if ws_uris:
        try:
            raw_ws = json.loads(ws_uris)
            if isinstance(raw_ws, list):
                parsed_ws = [str(x).strip() for x in raw_ws if str(x).strip()]
            elif isinstance(raw_ws, str) and raw_ws.strip():
                parsed_ws = [raw_ws.strip()]
        except Exception:
            if isinstance(ws_uris, str) and ws_uris.strip():
                parsed_ws = [ws_uris.strip()]

    entry = {
        "cascadeId": cid,
        "status": status_str,
        "lastModifiedTime": str(mod_time) if mod_time else "",
        "stepCount": step_count or 0,
        "summary": preview or "",
        "workspaceUris": parsed_ws,
        "parentConversationId": parent_id or "",
        "nestingDepth": depth or 0,
        "trajectory": {
            "cascadeId": cid,
            "summary": preview or "",
            "annotations": {
                "title": title or "未命名会话"
            }
        }
    }
    if source:
        entry["source"] = str(source).strip()
    if last_user_input_time:
        entry["lastUserInputTime"] = str(last_user_input_time).strip()
    if project_id:
        entry["trajectoryMetadata"] = {"projectId": str(project_id).strip()}
    summaries[cid] = entry
sys.stdout.buffer.write(json.dumps(summaries, ensure_ascii=False).encode('utf-8'))
`

		execCtx, cancel := context.WithTimeout(leaderCtx, 4*time.Second)
		defer cancel()

		cmd := procutil.HideWindow(exec.CommandContext(execCtx, pyBin, "-c", pyScript, dbPath))
		cmd.Env = append(os.Environ(), "PYTHONIOENCODING=utf-8")
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf

		if err := cmd.Run(); err != nil {
			if fb != nil {
				slog.Debug("[LocalStore] Fetch summaries failed, serving stale cache", "err", err)
				return fb, nil
			}
			slog.Warn("[LocalStore] Fetch summaries failed", "err", err, "stderr", errBuf.String())
			return nil, fmt.Errorf("fetch summaries error: %v (%s)", err, errBuf.String())
		}

		var res map[string]map[string]interface{}
		if err := json.Unmarshal(outBuf.Bytes(), &res); err != nil {
			if fb != nil {
				return fb, nil
			}
			return nil, fmt.Errorf("failed to decode summaries json: %w", err)
		}

		finalStamp := sqliteDBStamp(dbPath)
		localStoreMu.Lock()
		storeSummariesCacheEntryLocked(dbPath, res, finalStamp, time.Now())
		localStoreMu.Unlock()
		seedHierarchyCacheFromSummaries(res)

		return res, nil
	})
	if err != nil {
		if fallbackCache != nil {
			return fallbackCache, nil
		}
		return nil, err
	}
	return res, nil
}

func parseLocalWorkspaceURIs(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var list []string
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &list); err == nil {
			out := make([]string, 0, len(list))
			for _, u := range list {
				if u = strings.TrimSpace(u); u != "" {
					out = append(out, u)
				}
			}
			return out
		}
	}
	var single string
	if strings.HasPrefix(trimmed, `"`) {
		if err := json.Unmarshal([]byte(trimmed), &single); err == nil {
			if single = strings.TrimSpace(single); single != "" {
				return []string{single}
			}
			return nil
		}
	}
	return []string{trimmed}
}

func lookupLocalCascadeWorkspaceURIs(ctx context.Context, cascadeID string) []string {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || getAntigravityDBPath() == "" {
		return nil
	}
	summaries, err := FetchLocalConversationSummaries(ctx)
	if err != nil || len(summaries) == 0 {
		return nil
	}
	entry, ok := summaries[cid]
	if !ok || entry == nil {
		return nil
	}
	switch v := entry["workspaceUris"].(type) {
	case []string:
		return v
	case []interface{}:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					out = append(out, s)
				}
			}
		}
		return out
	case string:
		return parseLocalWorkspaceURIs(v)
	default:
		return nil
	}
}

func normalizeLocalSummaryStatus(status string) string {
	switch status {
	case "running", "CASCADE_RUN_STATUS_RUNNING":
		return "CASCADE_RUN_STATUS_RUNNING"
	case "error", "CASCADE_RUN_STATUS_ERROR":
		return "CASCADE_RUN_STATUS_ERROR"
	default:
		return "CASCADE_RUN_STATUS_COMPLETED"
	}
}

func seedHierarchyCacheFromSummaries(summaries map[string]map[string]interface{}) {
	seedHierarchyCacheFromSummariesForDB("", summaries, sqliteDBStampKey{}, false, time.Time{})
}

func seedHierarchyCacheFromSummariesForDB(dbPath string, summaries map[string]map[string]interface{}, stampVal sqliteDBStampKey, hasStamp bool, now time.Time) {
	if len(summaries) == 0 {
		return
	}
	hierarchyMu.Lock()
	defer hierarchyMu.Unlock()
	hierarchyReadOnlySnap = nil
	if len(hierarchyCache)+len(summaries) >= maxHierarchyCacheEntries {
		pruneHierarchyCacheLocked()
	}
	for cid, s := range summaries {
		isSideQ := isSideQuestionTrajectoryMap(s, cid)
		isStandalone := (cid != "" && isKnownStandaloneCascade(cid)) || isStandaloneForkSummaryMap(s)
		pid, _ := s["parentConversationId"].(string)
		depth := 0
		switch d := s["nestingDepth"].(type) {
		case int:
			depth = d
		case float64:
			depth = int(d)
		}
		if isSideQ || isStandalone {
			pid = ""
			depth = 0
		}
		if len(hierarchyCache) >= maxHierarchyCacheEntries {
			if _, exists := hierarchyCache[cid]; !exists {
				pruneHierarchyCacheLocked()
			}
		}
		hierarchyCache[cid] = hierarchyMeta{
			parentID:             pid,
			depth:                depth,
			hiddenAlways:         isHiddenConversationMap(s, cid),
			defaultCLIProject:    isDefaultCLISessionMap(s, cid),
			hasSubagentOrScript:  !isSideQ && !isStandalone && isSubagentTrajectoryMap(s, cid),
			isStandaloneFork:     isStandalone,
			interactivelyResumed: isSummaryInteractivelyResumed(s),
		}
		if pid != "" {
			registerSubagentLink(pid, cid)
		}
	}
	if dbPath != "" && hasStamp {
		if now.IsZero() {
			now = hierarchyNowFn()
		}
		recordHierarchyDBRefreshLocked(dbPath, stampVal, true, now, false)
	}
}

// EnrichSummariesHierarchy populates parentConversationId and nestingDepth on upstream trajectory summaries
// without spawning Python subprocesses on every list poll:
//  1. Promotes embedded trajectoryMetadata.parentConversationId directly in memory.
//  2. Serves immutable parent/depth relationships from hierarchyCache in O(N) memory lookups.
//  3. Gates full SQLite B-tree/WAL scans with sqliteDBStamp(dbPath) + singleflight so unchanged
//     DB+WAL state incurs zero disk scans even while root conversations are actively running.
func EnrichSummariesHierarchy(ctx context.Context, summaries map[string]map[string]interface{}) {
	EnrichSummariesHierarchyForDB(ctx, getAntigravityDBPath(), summaries)
}

// EnrichSummariesHierarchyForDB enriches parentConversationId and nestingDepth using a specific SQLite DB path.
func EnrichSummariesHierarchyForDB(ctx context.Context, dbPath string, summaries map[string]map[string]interface{}) {
	if len(summaries) == 0 {
		return
	}

	var missingIDs []string
	hasRunningRecheck := false
	hierarchyMu.RLock()
	for id, s := range summaries {
		if pid, ok := s["parentConversationId"].(string); ok && pid != "" {
			continue
		}
		if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok {
			if pid, ok := meta["parentConversationId"].(string); ok && strings.TrimSpace(pid) != "" {
				s["parentConversationId"] = strings.TrimSpace(pid)
				continue
			}
		}
		if h, ok := hierarchyCache[id]; ok {
			if h.parentID != "" {
				s["parentConversationId"] = h.parentID
				if h.depth > 0 {
					s["nestingDepth"] = h.depth
				}
				continue
			}
			// Never permanently pin a negative lookup for a RUNNING conversation whose SQLite
			// parentConversationId row may not have flushed yet when first observed; track it
			// separately so we only re-scan SQLite when the DB+WAL stamp actually changes.
			if st, _ := s["status"].(string); st != "CASCADE_RUN_STATUS_RUNNING" {
				if h.depth > 0 {
					s["nestingDepth"] = h.depth
				}
				continue
			}
			hasRunningRecheck = true
			continue
		}
		missingIDs = append(missingIDs, id)
	}
	hierarchyMu.RUnlock()

	if len(missingIDs) == 0 && !hasRunningRecheck {
		return
	}

	if dbPath == "" {
		if len(missingIDs) > 0 {
			// Cache negative lookup in-memory when no local DB exists (e.g., tests or older Antigravity)
			hierarchyMu.Lock()
			hierarchyReadOnlySnap = nil
			for _, id := range missingIDs {
				if _, exists := hierarchyCache[id]; !exists {
					if len(hierarchyCache) >= maxHierarchyCacheEntries {
						pruneHierarchyCacheLocked()
					}
					hierarchyCache[id] = hierarchyMeta{}
				}
			}
			hierarchyMu.Unlock()
		}
		return
	}

	onlyRunningRecheck := len(missingIDs) == 0
	if onlyRunningRecheck {
		if cooldown := hierarchyRunningRecheckCooldown; cooldown > 0 {
			now := hierarchyNowFn()
			hierarchyMu.RLock()
			if hierarchyDBStamp != "" {
				if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && st.hasScannedOnce && !st.lastRecheckAt.IsZero() && now.Sub(st.lastRecheckAt) < cooldown {
					hierarchyMu.RUnlock()
					return
				}
			}
			hierarchyMu.RUnlock()
		}
		curStampVal, hasStampVal := readSQLiteDBStampKey(dbPath)
		hierarchyMu.RLock()
		unchanged := false
		if hasStampVal && hierarchyDBStamp != "" {
			if prevVal, ok := hierarchyDBStampByPath[dbPath]; ok {
				unchanged = curStampVal == prevVal
			} else if curStampVal == hierarchyDBStampVal {
				unchanged = true
			}
		}
		hierarchyMu.RUnlock()
		if unchanged {
			return
		}
	}

	// If all SQLite readers failed recently for this dbPath (e.g. persistent file lock or
	// missing sqlite3/python), avoid re-running the multi-second CLI/Python fallbacks on every request.
	if cooldown := hierarchyFailureCooldown; cooldown > 0 {
		now := hierarchyNowFn()
		hierarchyMu.RLock()
		if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && !st.lastFailedAt.IsZero() && now.Sub(st.lastFailedAt) < cooldown {
			hierarchyMu.RUnlock()
			return
		}
		hierarchyMu.RUnlock()
	}

	if ctx == nil {
		ctx = context.Background()
	}

	// Key singleflight by dbPath rather than the mutable DB+WAL stamp so continuous WAL
	// writes during active sessions never launch overlapping parallel pure-Go SQLite scans.
	// doCtx lets callers with tight request budgets stop waiting without aborting the shared scan.
	flightKey := dbPath
	_, err := hierarchyFlights.doCtx(ctx, flightKey, func() (map[string]hierarchyMeta, error) {
		now := hierarchyNowFn()
		if onlyRunningRecheck {
			if cooldown := hierarchyRunningRecheckCooldown; cooldown > 0 {
				hierarchyMu.RLock()
				if hierarchyDBStamp != "" {
					if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && st.hasScannedOnce && !st.lastRecheckAt.IsZero() && now.Sub(st.lastRecheckAt) < cooldown {
						hierarchyMu.RUnlock()
						return nil, nil
					}
				}
				hierarchyMu.RUnlock()
			}
		}
		liveStampVal, liveHasStamp := readSQLiteDBStampKey(dbPath)
		liveStamp := ""
		if liveHasStamp {
			liveStamp = liveStampVal.format()
		}
		if liveStamp != "" {
			hierarchyMu.RLock()
			alreadySatisfied := false
			if hierarchyDBStamp != "" {
				if prevVal, ok := hierarchyDBStampByPath[dbPath]; ok {
					alreadySatisfied = liveStampVal == prevVal
				} else if liveStamp == hierarchyDBStamp {
					alreadySatisfied = true
				}
			}
			if alreadySatisfied && !onlyRunningRecheck {
				for _, id := range missingIDs {
					if _, ok := hierarchyCache[id]; !ok {
						alreadySatisfied = false
						break
					}
				}
			}
			hierarchyMu.RUnlock()
			if alreadySatisfied {
				return nil, nil
			}
		}

		var res map[string]hierarchyMeta
		if pureRows, pureErr := readConversationSummariesPureGo(dbPath); pureErr == nil {
			res = make(map[string]hierarchyMeta, len(pureRows))
			for _, r := range pureRows {
				isStandalone := (!r.IsSideQuestion && strings.TrimSpace(r.ForkParentConversationID) != "") || isKnownStandaloneCascade(r.ConversationID)
				hiddenAlways, defaultCLI, hasSub := classifyPureSummaryRowVisibility(r)
				pid := r.ParentConversationID
				depth := r.NestingDepth
				if r.IsSideQuestion || isStandalone {
					pid = ""
					depth = 0
					hasSub = false
					if isStandalone {
						hiddenAlways = false
					}
				}
				res[r.ConversationID] = hierarchyMeta{
					parentID:             pid,
					depth:                depth,
					hiddenAlways:         hiddenAlways,
					defaultCLIProject:    defaultCLI,
					hasSubagentOrScript:  hasSub,
					isStandaloneFork:     isStandalone,
					interactivelyResumed: r.InteractivelyResumed,
				}
				if pid != "" {
					registerSubagentLink(pid, r.ConversationID)
				}
			}
		} else if rows, cliErr := fetchHierarchyViaSQLiteCLI(context.Background(), dbPath); cliErr == nil {
			// Detached context so one cancelled waiter never aborts a shared singleflight DB scan.
			res = make(map[string]hierarchyMeta, len(rows))
			for _, r := range rows {
				isSideQ := defaultBtwTracker.isSideQuestion(r.ConversationID)
				isStandalone := isKnownStandaloneCascade(r.ConversationID)
				pid := r.ParentConversationID
				depth := r.NestingDepth
				hiddenAlways := isSubagentSourceValue(r.Source)
				if isSideQ || isStandalone {
					pid = ""
					depth = 0
					hiddenAlways = false
				}
				res[r.ConversationID] = hierarchyMeta{
					parentID:          pid,
					depth:             depth,
					hiddenAlways:      hiddenAlways,
					defaultCLIProject: !isSideQ && isCLISourceValue(r.Source) && strings.TrimSpace(r.ProjectID) == defaultCLIProjectID,
					isStandaloneFork:  isStandalone,
				}
				if pid != "" {
					registerSubagentLink(pid, r.ConversationID)
				}
			}
		} else {
			// Final fallback if sqlite3 CLI is unavailable (skip duplicating the pure-Go and sqlite3 CLI attempts we just ran).
			localSummaries, localErr := fetchLocalConversationSummariesForDB(context.Background(), dbPath, true)
			if localErr != nil {
				failAt := hierarchyNowFn()
				hierarchyMu.Lock()
				if hierarchyDBRefreshByPath == nil || len(hierarchyDBRefreshByPath) >= 8 {
					hierarchyDBRefreshByPath = make(map[string]hierarchyDBRefreshState)
				}
				st := hierarchyDBRefreshByPath[dbPath]
				st.lastFailedAt = failAt
				hierarchyDBRefreshByPath[dbPath] = st
				hierarchyMu.Unlock()
				return nil, localErr
			}
			res = make(map[string]hierarchyMeta, len(localSummaries))
			for cid, loc := range localSummaries {
				isSideQ := isSideQuestionTrajectoryMap(loc, cid)
				isStandalone := (cid != "" && isKnownStandaloneCascade(cid)) || isStandaloneForkSummaryMap(loc)
				pid, _ := loc["parentConversationId"].(string)
				depth := 0
				switch d := loc["nestingDepth"].(type) {
				case int:
					depth = d
				case float64:
					depth = int(d)
				}
				if isSideQ || isStandalone {
					pid = ""
					depth = 0
				}
				res[cid] = hierarchyMeta{
					parentID:             pid,
					depth:                depth,
					hiddenAlways:         isHiddenConversationMap(loc, cid),
					defaultCLIProject:    isDefaultCLISessionMap(loc, cid),
					hasSubagentOrScript:  !isSideQ && !isStandalone && isSubagentTrajectoryMap(loc, cid),
					isStandaloneFork:     isStandalone,
					interactivelyResumed: isSummaryInteractivelyResumed(loc),
				}
				if pid != "" {
					registerSubagentLink(pid, cid)
				}
			}
		}

		// Commit scanned rows and DB+WAL stamp inside the singleflight leader BEFORE
		// releasing the flight key, so waiters and late-arriving callers immediately see
		// the updated cache/stamp instead of triggering a duplicate scan in the gap.
		doneAt := hierarchyNowFn()
		hierarchyMu.Lock()
		hierarchyReadOnlySnap = nil
		if len(hierarchyCache)+len(res) >= maxHierarchyCacheEntries {
			pruneHierarchyCacheLocked()
		}
		for cid, meta := range res {
			if len(hierarchyCache) >= maxHierarchyCacheEntries {
				if _, exists := hierarchyCache[cid]; !exists {
					pruneHierarchyCacheLocked()
				}
			}
			hierarchyCache[cid] = meta
		}
		recordHierarchyDBRefreshLocked(dbPath, liveStampVal, liveHasStamp, doneAt, onlyRunningRecheck)
		hierarchyMu.Unlock()
		return res, nil
	})
	if err != nil {
		return
	}

	hierarchyMu.Lock()
	applyFromCache := func(ids []string) {
		for _, id := range ids {
			if _, exists := hierarchyCache[id]; !exists {
				hierarchyReadOnlySnap = nil
				if len(hierarchyCache) >= maxHierarchyCacheEntries {
					pruneHierarchyCacheLocked()
				}
				hierarchyCache[id] = hierarchyMeta{}
			}
			if h := hierarchyCache[id]; h.parentID != "" || h.depth > 0 {
				if s := summaries[id]; s != nil {
					if h.parentID != "" {
						s["parentConversationId"] = h.parentID
					}
					if h.depth > 0 {
						s["nestingDepth"] = h.depth
					}
				}
			}
		}
	}
	applyFromCache(missingIDs)
	if hasRunningRecheck {
		for id, s := range summaries {
			if s == nil {
				continue
			}
			if pid, ok := s["parentConversationId"].(string); ok && pid != "" {
				continue
			}
			if h, ok := hierarchyCache[id]; ok && (h.parentID != "" || h.depth > 0) {
				if h.parentID != "" {
					s["parentConversationId"] = h.parentID
				}
				if h.depth > 0 {
					s["nestingDepth"] = h.depth
				}
			}
		}
	}
	hierarchyMu.Unlock()
}

type sqliteHierarchyRow struct {
	ConversationID       string `json:"conversation_id"`
	ParentConversationID string `json:"parent_conversation_id"`
	NestingDepth         int    `json:"nesting_depth"`
	Source               string `json:"source"`
	ProjectID            string `json:"project_id"`
}

// snapshotLocalVisibilityMeta returns a read-only snapshot of cached hierarchy/visibility
// metadata for dbPath, refreshing via dbPath-keyed singleflight + pure-Go SQLite scan only
// when the DB+WAL stamp changes AND the minimum visibility refresh cooldown has elapsed.
// Callers MUST NOT mutate the returned map.
func snapshotLocalVisibilityMeta(dbPath string) map[string]hierarchyMeta {
	return snapshotLocalVisibilityMetaCtx(context.Background(), dbPath)
}

func snapshotLocalVisibilityMetaCtx(ctx context.Context, dbPath string) map[string]hierarchyMeta {
	if strings.TrimSpace(dbPath) == "" {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	now := hierarchyNowFn()
	if cooldown := visibilityMetaRefreshCooldown; cooldown > 0 {
		hierarchyMu.RLock()
		if hierarchyDBStamp != "" {
			if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && st.hasScannedOnce && !st.lastScannedAt.IsZero() && now.Sub(st.lastScannedAt) < cooldown {
				snap := hierarchyReadOnlySnap
				sameLen := snap != nil && len(snap) == len(hierarchyCache)
				hierarchyMu.RUnlock()
				if sameLen {
					return snap
				}
				return snapshotHierarchyCacheReadOnly()
			}
		}
		hierarchyMu.RUnlock()
	}
	if cooldown := hierarchyFailureCooldown; cooldown > 0 {
		hierarchyMu.RLock()
		if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && !st.lastFailedAt.IsZero() && now.Sub(st.lastFailedAt) < cooldown {
			hierarchyMu.RUnlock()
			return snapshotHierarchyCacheReadOnly()
		}
		hierarchyMu.RUnlock()
	}

	curStampVal, hasStampVal := readSQLiteDBStampKey(dbPath)
	if hasStampVal {
		hierarchyMu.RLock()
		if hierarchyDBStamp != "" {
			if prevVal, ok := hierarchyDBStampByPath[dbPath]; ok && curStampVal == prevVal {
				snap := hierarchyReadOnlySnap
				sameLen := snap != nil && len(snap) == len(hierarchyCache)
				hierarchyMu.RUnlock()
				if sameLen {
					return snap
				}
				return snapshotHierarchyCacheReadOnly()
			}
		}
		hierarchyMu.RUnlock()
	}

	if ctx.Err() != nil {
		return snapshotHierarchyCacheReadOnly()
	}

	// Key singleflight by dbPath rather than the mutable DB+WAL stamp so concurrent callers
	// during active WAL churn coalesce into at most one pure-Go SQLite scan.
	// doCtx lets callers with tight request budgets stop waiting without aborting the shared scan.
	_, _ = hierarchyFlights.doCtx(ctx, dbPath, func() (map[string]hierarchyMeta, error) {
		flightNow := hierarchyNowFn()
		liveStampVal, liveHasStamp := readSQLiteDBStampKey(dbPath)
		hierarchyMu.RLock()
		if cooldown := hierarchyFailureCooldown; cooldown > 0 {
			if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && !st.lastFailedAt.IsZero() && flightNow.Sub(st.lastFailedAt) < cooldown {
				hierarchyMu.RUnlock()
				return nil, nil
			}
		}
		if hierarchyDBStamp != "" {
			if cooldown := visibilityMetaRefreshCooldown; cooldown > 0 {
				if st, ok := hierarchyDBRefreshByPath[dbPath]; ok && st.hasScannedOnce && !st.lastScannedAt.IsZero() && flightNow.Sub(st.lastScannedAt) < cooldown {
					hierarchyMu.RUnlock()
					return nil, nil
				}
			}
			if liveHasStamp {
				if prevVal, ok := hierarchyDBStampByPath[dbPath]; ok && liveStampVal == prevVal {
					hierarchyMu.RUnlock()
					return nil, nil
				}
			}
		}
		hierarchyMu.RUnlock()
		pureRows, err := readConversationSummariesPureGo(dbPath)
		if err != nil {
			failAt := hierarchyNowFn()
			hierarchyMu.Lock()
			if hierarchyDBRefreshByPath == nil || len(hierarchyDBRefreshByPath) >= 8 {
				hierarchyDBRefreshByPath = make(map[string]hierarchyDBRefreshState)
			}
			st := hierarchyDBRefreshByPath[dbPath]
			st.lastFailedAt = failAt
			hierarchyDBRefreshByPath[dbPath] = st
			hierarchyMu.Unlock()
			return nil, err
		}
		res := make(map[string]hierarchyMeta, len(pureRows))
		for _, r := range pureRows {
			isStandalone := (!r.IsSideQuestion && strings.TrimSpace(r.ForkParentConversationID) != "") || isKnownStandaloneCascade(r.ConversationID)
			hiddenAlways, defaultCLI, hasSub := classifyPureSummaryRowVisibility(r)
			pid := r.ParentConversationID
			depth := r.NestingDepth
			if r.IsSideQuestion || isStandalone {
				pid = ""
				depth = 0
				hasSub = false
				if isStandalone {
					hiddenAlways = false
				}
			}
			res[r.ConversationID] = hierarchyMeta{
				parentID:             pid,
				depth:                depth,
				hiddenAlways:         hiddenAlways,
				defaultCLIProject:    defaultCLI,
				hasSubagentOrScript:  hasSub,
				isStandaloneFork:     isStandalone,
				interactivelyResumed: r.InteractivelyResumed,
			}
			if pid != "" {
				registerSubagentLink(pid, r.ConversationID)
			}
		}
		doneAt := hierarchyNowFn()
		hierarchyMu.Lock()
		hierarchyReadOnlySnap = nil
		if len(hierarchyCache)+len(res) >= maxHierarchyCacheEntries {
			pruneHierarchyCacheLocked()
		}
		for cid, meta := range res {
			if len(hierarchyCache) >= maxHierarchyCacheEntries {
				if _, exists := hierarchyCache[cid]; !exists {
					pruneHierarchyCacheLocked()
				}
			}
			hierarchyCache[cid] = meta
		}
		recordHierarchyDBRefreshLocked(dbPath, liveStampVal, liveHasStamp, doneAt, false)
		cp := make(map[string]hierarchyMeta, len(hierarchyCache))
		for k, v := range hierarchyCache {
			cp[k] = v
		}
		if hierarchyDBStamp != "" {
			hierarchyReadOnlySnap = cp
		}
		hierarchyMu.Unlock()
		return res, nil
	})

	return snapshotHierarchyCacheReadOnly()
}

func fetchHierarchyViaSQLiteCLI(ctx context.Context, dbPath string) ([]sqliteHierarchyRow, error) {
	safeDB, err := safeSQLiteDBArg(dbPath)
	if err != nil {
		return nil, err
	}
	bin, roFlag, err := findSQLiteExecutable()
	if err != nil {
		return nil, err
	}
	execCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	runQuery := func(sqlQuery string) ([]byte, error) {
		args := make([]string, 0, 6)
		if roFlag {
			args = append(args, "-readonly")
		}
		args = append(args, "-cmd", ".timeout 2500", "-json", safeDB, sqlQuery)
		cmd := procutil.HideWindow(exec.CommandContext(execCtx, bin, args...))
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("sqlite3 hierarchy query error: %w (%s)", err, errBuf.String())
		}
		return bytes.TrimSpace(outBuf.Bytes()), nil
	}

	const extendedSQL = `SELECT conversation_id, COALESCE(parent_conversation_id, '') AS parent_conversation_id, COALESCE(nesting_depth, 0) AS nesting_depth, COALESCE(source, '') AS source, COALESCE(project_id, '') AS project_id FROM conversation_summaries`
	const legacySQL = `SELECT conversation_id, COALESCE(parent_conversation_id, '') AS parent_conversation_id, COALESCE(nesting_depth, 0) AS nesting_depth FROM conversation_summaries`
	trimmed, err := runQuery(extendedSQL)
	if err != nil {
		trimmed, err = runQuery(legacySQL)
		if err != nil {
			return nil, err
		}
	}
	if len(trimmed) == 0 {
		return nil, nil
	}
	var rows []sqliteHierarchyRow
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func fetchSummariesViaPureGo(dbPath string) (map[string]map[string]interface{}, error) {
	safeDB, err := safeSQLiteDBArg(dbPath)
	if err != nil {
		return nil, err
	}
	rows, err := readConversationSummariesPureGo(safeDB)
	if err != nil {
		return nil, err
	}
	res := make(map[string]map[string]interface{}, len(rows))
	for _, r := range rows {
		if r.ConversationID == "" {
			continue
		}
		title := r.Title
		if title == "" {
			title = "未命名会话"
		}
		isStandaloneFork := !r.IsSideQuestion && strings.TrimSpace(r.ForkParentConversationID) != ""
		parentID := r.ParentConversationID
		depth := r.NestingDepth
		if r.IsSideQuestion || isStandaloneFork {
			parentID = ""
			depth = 0
		}
		ann := map[string]interface{}{
			"title": title,
		}
		if strings.TrimSpace(r.AnnotationsProjectID) != "" {
			ann["projectId"] = strings.TrimSpace(r.AnnotationsProjectID)
		}
		if r.HasAnnotationsArchived && r.AnnotationsArchived {
			ann["archived"] = true
		}
		if r.HasAnnotationsPinned && r.AnnotationsPinned {
			ann["pinned"] = true
		}
		if r.InteractivelyResumed {
			ann["interactivelyResumed"] = true
		}
		trajAnn := make(map[string]interface{}, len(ann))
		for k, v := range ann {
			trajAnn[k] = v
		}
		entry := map[string]interface{}{
			"cascadeId":            r.ConversationID,
			"status":               normalizeLocalSummaryStatus(r.Status),
			"lastModifiedTime":     r.LastModifiedTime,
			"stepCount":            r.StepCount,
			"summary":              r.Preview,
			"workspaceUris":        parseLocalWorkspaceURIs(r.WorkspaceURIs),
			"parentConversationId": parentID,
			"nestingDepth":         depth,
			"annotations":          ann,
			"trajectory": map[string]interface{}{
				"cascadeId":   r.ConversationID,
				"summary":     r.Preview,
				"annotations": trajAnn,
			},
		}
		if isStandaloneFork {
			entry["forkParentConversationId"] = strings.TrimSpace(r.ForkParentConversationID)
		}
		if r.Source != "" {
			entry["source"] = r.Source
		}
		if lui := strings.TrimSpace(r.LastUserInputTime); lui != "" {
			entry["lastUserInputTime"] = lui
		}
		if r.IsSideQuestion {
			entry["trajectoryType"] = "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
		}
		meta := make(map[string]interface{})
		if r.ProjectID != "" {
			meta["projectId"] = r.ProjectID
		}
		if r.InteractionMode == 2 {
			meta["interactionMode"] = interactionModeNonInteractive
		}
		if r.HasSubagentOrScript {
			meta["agentScript"] = map[string]interface{}{
				"name":     firstNonEmpty(r.AgentName, "subagent"),
				"subagent": true,
			}
		}
		if r.HideFromConversationList || r.CLIInvocationMode == 1 || r.CLIInvocationMode == 2 {
			sm := make(map[string]interface{})
			if r.HideFromConversationList {
				sm["hideFromConversationList"] = true
			}
			switch r.CLIInvocationMode {
			case 1:
				sm["cliInvocationMode"] = cliInvocationModePrint
			case 2:
				sm["cliInvocationMode"] = cliInvocationModeStreamJSON
			}
			meta["sourceMetadata"] = sm
		}
		if len(meta) > 0 {
			entry["trajectoryMetadata"] = meta
		}
		res[r.ConversationID] = entry
	}
	return res, nil
}

func fetchSummariesViaSQLiteCLI(ctx context.Context, dbPath string) (map[string]map[string]interface{}, error) {
	safeDB, err := safeSQLiteDBArg(dbPath)
	if err != nil {
		return nil, err
	}
	bin, roFlag, err := findSQLiteExecutable()
	if err != nil {
		return nil, err
	}
	execCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	runQuery := func(sqlQuery string) ([]byte, error) {
		args := make([]string, 0, 6)
		if roFlag {
			args = append(args, "-readonly")
		}
		args = append(args, "-cmd", ".timeout 2500", "-json", safeDB, sqlQuery)
		cmd := procutil.HideWindow(exec.CommandContext(execCtx, bin, args...))
		var outBuf, errBuf bytes.Buffer
		cmd.Stdout = &outBuf
		cmd.Stderr = &errBuf
		if err := cmd.Run(); err != nil {
			return nil, fmt.Errorf("sqlite3 summaries query error: %w (%s)", err, errBuf.String())
		}
		return bytes.TrimSpace(outBuf.Bytes()), nil
	}

	const extendedWithPromptSQL = `SELECT conversation_id, COALESCE(title, '') AS title, COALESCE(preview, '') AS preview, COALESCE(step_count, 0) AS step_count, COALESCE(CAST(last_modified_time AS TEXT), '') AS last_modified_time, COALESCE(CAST(last_user_input_time AS TEXT), '') AS last_user_input_time, COALESCE(workspace_uris, '') AS workspace_uris, COALESCE(status, '') AS status, COALESCE(parent_conversation_id, '') AS parent_conversation_id, COALESCE(nesting_depth, 0) AS nesting_depth, COALESCE(source, '') AS source, COALESCE(project_id, '') AS project_id FROM conversation_summaries ORDER BY last_modified_time DESC`
	const extendedSQL = `SELECT conversation_id, COALESCE(title, '') AS title, COALESCE(preview, '') AS preview, COALESCE(step_count, 0) AS step_count, COALESCE(CAST(last_modified_time AS TEXT), '') AS last_modified_time, COALESCE(workspace_uris, '') AS workspace_uris, COALESCE(status, '') AS status, COALESCE(parent_conversation_id, '') AS parent_conversation_id, COALESCE(nesting_depth, 0) AS nesting_depth, COALESCE(source, '') AS source, COALESCE(project_id, '') AS project_id FROM conversation_summaries ORDER BY last_modified_time DESC`
	const legacySQL = `SELECT conversation_id, COALESCE(title, '') AS title, COALESCE(preview, '') AS preview, COALESCE(step_count, 0) AS step_count, COALESCE(CAST(last_modified_time AS TEXT), '') AS last_modified_time, COALESCE(workspace_uris, '') AS workspace_uris, COALESCE(status, '') AS status, COALESCE(parent_conversation_id, '') AS parent_conversation_id, COALESCE(nesting_depth, 0) AS nesting_depth FROM conversation_summaries ORDER BY last_modified_time DESC`

	trimmed, err := runQuery(extendedWithPromptSQL)
	if err != nil {
		trimmed, err = runQuery(extendedSQL)
		if err != nil {
			trimmed, err = runQuery(legacySQL)
			if err != nil {
				return nil, err
			}
		}
	}

	res := make(map[string]map[string]interface{})
	if len(trimmed) == 0 {
		return res, nil
	}

	var rows []struct {
		ConversationID       string `json:"conversation_id"`
		Title                string `json:"title"`
		Preview              string `json:"preview"`
		StepCount            int    `json:"step_count"`
		LastModifiedTime     string `json:"last_modified_time"`
		LastUserInputTime    string `json:"last_user_input_time"`
		WorkspaceURIs        string `json:"workspace_uris"`
		Status               string `json:"status"`
		ParentConversationID string `json:"parent_conversation_id"`
		NestingDepth         int    `json:"nesting_depth"`
		Source               string `json:"source"`
		ProjectID            string `json:"project_id"`
	}
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.ConversationID == "" {
			continue
		}
		title := r.Title
		if title == "" {
			title = "未命名会话"
		}
		isStandaloneFork := isKnownStandaloneCascade(r.ConversationID)
		parentID := r.ParentConversationID
		depth := r.NestingDepth
		if isStandaloneFork || defaultBtwTracker.isSideQuestion(r.ConversationID) {
			parentID = ""
			depth = 0
		}
		entry := map[string]interface{}{
			"cascadeId":            r.ConversationID,
			"status":               normalizeLocalSummaryStatus(r.Status),
			"lastModifiedTime":     r.LastModifiedTime,
			"stepCount":            r.StepCount,
			"summary":              r.Preview,
			"workspaceUris":        parseLocalWorkspaceURIs(r.WorkspaceURIs),
			"parentConversationId": parentID,
			"nestingDepth":         depth,
			"trajectory": map[string]interface{}{
				"cascadeId": r.ConversationID,
				"summary":   r.Preview,
				"annotations": map[string]interface{}{
					"title": title,
				},
			},
		}
		if src := strings.TrimSpace(r.Source); src != "" {
			entry["source"] = src
		}
		if lui := strings.TrimSpace(r.LastUserInputTime); lui != "" {
			entry["lastUserInputTime"] = lui
		}
		if pid := strings.TrimSpace(r.ProjectID); pid != "" {
			entry["trajectoryMetadata"] = map[string]interface{}{
				"projectId": pid,
			}
		}
		res[r.ConversationID] = entry
	}
	return res, nil
}

var (
	sqliteBinOnce   sync.Once
	cachedSQLiteBin string
	cachedSQLiteRO  bool
	cachedSQLiteErr error
)

const localToolProbeTimeout = 5 * time.Second

func findSQLiteExecutable() (string, bool, error) {
	sqliteBinOnce.Do(func() {
		path, err := exec.LookPath("sqlite3")
		if err != nil || !isExecutableValid(path) {
			cachedSQLiteErr = fmt.Errorf("sqlite3 not found in PATH")
			return
		}
		roCtx, roCancel := context.WithTimeout(context.Background(), localToolProbeTimeout)
		roOut, roErr := procutil.HideWindow(exec.CommandContext(roCtx, path, "-readonly", "-json", ":memory:", "SELECT 1 AS ok")).Output()
		roCancel()
		if roErr == nil && bytes.Contains(roOut, []byte(`"ok"`)) {
			cachedSQLiteBin = path
			cachedSQLiteRO = true
			return
		}
		rwCtx, rwCancel := context.WithTimeout(context.Background(), localToolProbeTimeout)
		rwOut, rwErr := procutil.HideWindow(exec.CommandContext(rwCtx, path, "-json", ":memory:", "SELECT 1 AS ok")).Output()
		rwCancel()
		if rwErr == nil && bytes.Contains(rwOut, []byte(`"ok"`)) {
			cachedSQLiteBin = path
			cachedSQLiteRO = false
			return
		}
		cachedSQLiteErr = fmt.Errorf("sqlite3 does not support -json output")
	})
	return cachedSQLiteBin, cachedSQLiteRO, cachedSQLiteErr
}

var (
	pyBinOnce   sync.Once
	cachedPyBin string
	cachedPyErr error
)

func isExecutableValid(path string) bool {
	resolved := path
	if !filepath.IsAbs(resolved) && !strings.ContainsRune(resolved, filepath.Separator) && !strings.ContainsRune(resolved, '/') {
		if p, err := exec.LookPath(resolved); err == nil {
			resolved = p
		}
	}
	if fi, err := os.Stat(resolved); err != nil || fi.Size() == 0 {
		return false
	}
	return true
}

func pythonCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"python", "py", "python3"}
	}
	return []string{"python3", "python"}
}

func findPythonExecutable() (string, error) {
	pyBinOnce.Do(func() {
		for _, bin := range pythonCandidates() {
			if path, err := exec.LookPath(bin); err == nil && isExecutableValid(path) {
				// Verify candidate actually executes without crashing (filters out broken execution aliases / code 9009)
				probeCtx, probeCancel := context.WithTimeout(context.Background(), localToolProbeTimeout)
				cmd := procutil.HideWindow(exec.CommandContext(probeCtx, bin, "-c", "import sys; sys.exit(0)"))
				cmdErr := cmd.Run()
				probeCancel()
				if cmdErr == nil {
					cachedPyBin = bin
					return
				}
			}
		}
		cachedPyErr = fmt.Errorf("neither python nor python3 found in PATH (or execution alias failed)")
	})
	return cachedPyBin, cachedPyErr
}
