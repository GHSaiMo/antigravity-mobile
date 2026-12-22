package cockpit

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/procutil"
)

type parentTranscriptSummary struct {
	childOverrides map[string]string
	childSeen      map[string]bool
	fallbackModel  string
}

type tokenHistoryScanCache struct {
	mu                     sync.Mutex
	batchParentDB          bool
	genMetaBySession       map[string][]genMetadataModelEntry
	parentsLoaded          map[string]bool
	parentByChild          map[string]map[string]string
	parentSummaries        map[string]*parentTranscriptSummary
	parentTranscriptModels map[string]string
	candidateConvIDs       map[string][]string
	candidateConvIDSeen    map[string]bool
}

func newTokenHistoryScanCache(batchParentDB bool) *tokenHistoryScanCache {
	return &tokenHistoryScanCache{
		batchParentDB:          batchParentDB,
		genMetaBySession:       make(map[string][]genMetadataModelEntry),
		parentsLoaded:          make(map[string]bool),
		parentByChild:          make(map[string]map[string]string),
		parentSummaries:        make(map[string]*parentTranscriptSummary),
		parentTranscriptModels: make(map[string]string),
		candidateConvIDs:       make(map[string][]string),
		candidateConvIDSeen:    make(map[string]bool),
	}
}

func (c *tokenHistoryScanCache) registerCandidateConvID(source, convID string) {
	if c == nil || !isSafeConvID(convID) {
		return
	}
	if source != "cli" {
		source = "desktop"
	}
	key := source + ":" + convID
	c.mu.Lock()
	if c.candidateConvIDSeen[key] {
		c.mu.Unlock()
		return
	}
	c.candidateConvIDSeen[key] = true
	c.candidateConvIDs[source] = append(c.candidateConvIDs[source], convID)
	c.mu.Unlock()
}

func resolveMissingRecordModels(records []parsedTranscriptRecord, convID, parentConvID, source string, cache *tokenHistoryScanCache) {
	backfillRecordsFromSiblings(records)
	if !hasUnresolvedModel(records) {
		return
	}

	if entries := loadGenMetadataModelsCached(convID, source, cache); len(entries) > 0 {
		for i := range records {
			if records[i].model == "" {
				if m := matchGenMetadataModel(entries, records[i].stepIndex); m != "" && !strings.EqualFold(m, "default") {
					records[i].model = m
				}
			}
		}
	}
	if !hasUnresolvedModel(records) {
		return
	}

	if parentConvID == "" {
		parentConvID = lookupParentConvIDCached(convID, source, cache)
	}
	if parentConvID == "" {
		return
	}

	// Fallback if child .db is absent: check parent's gen_metadata / transcript when subagent inherited parent's model.
	if parentModel := resolveSubagentModelFromParentCached(convID, parentConvID, source, cache); parentModel != "" && !strings.EqualFold(parentModel, "default") {
		for i := range records {
			if records[i].model == "" {
				records[i].model = parentModel
			}
		}
	}
}

func summariesDBPathForSource(source string) string {
	for _, r := range orderedAntigravityDataRootsForSource(source) {
		dbPath := filepath.Join(r.dir, "conversation_summaries.db")
		if st, err := os.Stat(dbPath); err == nil && !st.IsDir() {
			return dbPath
		}
	}
	return ""
}

func lookupParentConvIDCached(convID, source string, cache *tokenHistoryScanCache) string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return ""
	}
	srcKey := "desktop"
	if source == "cli" {
		srcKey = "cli"
	}
	if cache == nil {
		return lookupParentConvIDFromSummariesDB(convID, srcKey)
	}
	if cache.batchParentDB {
		cache.mu.Lock()
		loaded := cache.parentsLoaded[srcKey]
		var parent string
		if loaded {
			parent = cache.parentByChild[srcKey][convID]
			cache.mu.Unlock()
			return parent
		}
		cache.mu.Unlock()

		loadedMap := loadAllParentConvIDsFromSummariesDB(srcKey)
		cache.mu.Lock()
		if !cache.parentsLoaded[srcKey] {
			cache.parentByChild[srcKey] = loadedMap
			cache.parentsLoaded[srcKey] = true
		}
		parent = cache.parentByChild[srcKey][convID]
		cache.mu.Unlock()
		return parent
	}
	cache.mu.Lock()
	if m, ok := cache.parentByChild[srcKey]; ok {
		if parent, exists := m[convID]; exists {
			cache.mu.Unlock()
			return parent
		}
	}
	cache.mu.Unlock()

	parent := lookupParentConvIDFromSummariesDB(convID, srcKey)
	cache.mu.Lock()
	if cache.parentByChild[srcKey] == nil {
		cache.parentByChild[srcKey] = make(map[string]string)
	}
	cache.parentByChild[srcKey][convID] = parent
	cache.mu.Unlock()
	return parent
}

func loadAllParentConvIDsFromSummariesDB(source string) map[string]string {
	result := make(map[string]string)
	dbPath := summariesDBPathForSource(source)
	if dbPath == "" {
		return result
	}
	cleanDB, err := safeSQLitePathArg(dbPath)
	if err != nil {
		return result
	}

	// 1. Pure Go zero-dependency SQLite3 reader first (no sqlite3/python needed on Windows).
	if pureMap, pureErr := readSummaryParentsPureGo(cleanDB); pureErr == nil {
		return pureMap
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var out []byte
	var runErr error
	if sqliteBin, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(sqliteBin) {
		sqlStdin := ".timeout 1500\n.mode list\n.separator \"\\t\"\n" +
			"SELECT conversation_id, parent_id FROM conversation_parents WHERE parent_id IS NOT NULL AND parent_id != '';\n" +
			"SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != '';\n"
		cmd := procutil.HideWindow(exec.CommandContext(ctx, sqliteBin, "-readonly", "-batch", "-noheader", cleanDB))
		cmd.Stdin = strings.NewReader(sqlStdin)
		out, runErr = cmd.Output()
	} else {
		runErr = os.ErrNotExist
	}
	if runErr != nil {
		pyScript := `import pathlib, sqlite3, sys
p = pathlib.Path(sys.argv[1]).resolve()
try:
    conn = sqlite3.connect(p.as_uri() + '?mode=ro', uri=True, timeout=1.5)
except sqlite3.Error:
    conn = sqlite3.connect(str(p), timeout=1.5)
try:
    for q in (
        "SELECT conversation_id, parent_id FROM conversation_parents WHERE parent_id IS NOT NULL AND parent_id != ''",
        "SELECT conversation_id, parent_conversation_id FROM conversation_summaries WHERE parent_conversation_id IS NOT NULL AND parent_conversation_id != ''",
    ):
        try:
            for cid, pid in conn.execute(q):
                if cid and pid:
                    print(f"{cid}\t{pid}")
        except sqlite3.Error:
            pass
finally:
    conn.close()
`
		for _, candidate := range cockpitPythonCandidates() {
			pyBin, pErr := exec.LookPath(candidate)
			if pErr != nil || !isExecutableValid(pyBin) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyBin, "-c", pyScript, cleanDB))
			if pyOut, pyErr := cmd.Output(); pyErr == nil {
				out = pyOut
				break
			}
		}
	}

	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		cid, pid, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		cid = strings.TrimSpace(cid)
		pid = strings.TrimSpace(pid)
		if !isSafeConvID(cid) || !isSafeConvID(pid) || cid == pid {
			continue
		}
		// Preserve COALESCE(conversation_parents, conversation_summaries) precedence.
		if _, exists := result[cid]; !exists {
			result[cid] = pid
		}
	}
	return result
}

func lookupParentConvIDFromSummariesDB(convID, source string) string {
	convID = strings.TrimSpace(convID)
	if !isSafeConvID(convID) {
		return ""
	}
	dbPath := summariesDBPathForSource(source)
	if dbPath == "" {
		return ""
	}
	cleanDB, err := safeSQLitePathArg(dbPath)
	if err != nil {
		return ""
	}
	if pureMap, pureErr := readSummaryParentsPureGo(cleanDB); pureErr == nil {
		return pureMap[convID]
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var out []byte
	var runErr error
	if sqliteBin, lookErr := exec.LookPath("sqlite3"); lookErr == nil && isExecutableValid(sqliteBin) {
		escaped := strings.ReplaceAll(convID, "'", "''")
		sqlStdin := ".timeout 1000\n" +
			"SELECT parent_id FROM conversation_parents WHERE conversation_id = '" + escaped + "' LIMIT 1;\n" +
			"SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = '" + escaped + "' LIMIT 1;\n"
		cmd := procutil.HideWindow(exec.CommandContext(ctx, sqliteBin, "-readonly", "-batch", "-noheader", cleanDB))
		cmd.Stdin = strings.NewReader(sqlStdin)
		out, runErr = cmd.Output()
	} else {
		runErr = os.ErrNotExist
	}
	if runErr != nil {
		pyScript := `import pathlib, sqlite3, sys
p = pathlib.Path(sys.argv[1]).resolve()
try:
    conn = sqlite3.connect(p.as_uri() + '?mode=ro', uri=True, timeout=1.0)
except sqlite3.Error:
    conn = sqlite3.connect(str(p), timeout=1.0)
try:
    for q in (
        "SELECT parent_id FROM conversation_parents WHERE conversation_id = ?1 LIMIT 1",
        "SELECT parent_conversation_id FROM conversation_summaries WHERE conversation_id = ?1 LIMIT 1",
    ):
        try:
            row = conn.execute(q, (sys.argv[2],)).fetchone()
            if row and row[0]:
                print(row[0])
                break
        except sqlite3.Error:
            pass
finally:
    conn.close()
`
		for _, candidate := range cockpitPythonCandidates() {
			pyBin, pErr := exec.LookPath(candidate)
			if pErr != nil || !isExecutableValid(pyBin) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyBin, "-c", pyScript, cleanDB, convID))
			if pyOut, pyErr := cmd.Output(); pyErr == nil {
				out = pyOut
				break
			}
		}
	}
	for _, line := range strings.Split(string(out), "\n") {
		parent := strings.TrimSpace(line)
		if parent == "" {
			continue
		}
		if !isSafeConvID(parent) || parent == convID {
			return ""
		}
		return parent
	}
	return ""
}

func mapInvokeSubagentOverrideModel(m string) string {
	m = strings.TrimSpace(m)
	if m == "" || m == "inherit" {
		return ""
	}
	switch m {
	case "flash":
		return "Gemini 3.8 Flash"
	case "flash_lite":
		return "Gemini 3.5 Flash Lite"
	default:
		return resolveGenMetadataModelName("", m, m)
	}
}

func parseInvokeSubagentLine(line []byte) (hasInvoke bool, overrideModel string) {
	if !bytes.Contains(line, []byte("invoke_subagent")) || !bytes.Contains(line, []byte(`"tool_calls"`)) {
		return false, ""
	}
	var step struct {
		ToolCalls []struct {
			Name string          `json:"name"`
			Args json.RawMessage `json:"args"`
		} `json:"tool_calls"`
	}
	if json.Unmarshal(line, &step) != nil {
		return false, ""
	}
	for _, tc := range step.ToolCalls {
		if tc.Name != "invoke_subagent" {
			continue
		}
		hasInvoke = true
		if len(tc.Args) == 0 {
			continue
		}
		var args struct {
			Model      string `json:"Model"`
			ModelLower string `json:"model"`
		}
		if json.Unmarshal(tc.Args, &args) == nil {
			m := args.Model
			if m == "" {
				m = args.ModelLower
			}
			if mapped := mapInvokeSubagentOverrideModel(m); mapped != "" {
				return true, mapped
			}
		}
	}
	return hasInvoke, ""
}

// scanConversationIDTokens extracts conversationId / conversation_id string values from raw or
// JSON-escaped JSONL lines without unmarshaling full step payloads.
func scanConversationIDTokens(line []byte) []string {
	var ids []string
	for _, key := range [][]byte{[]byte("conversationId"), []byte("conversation_id")} {
		search := line
		for {
			idx := bytes.Index(search, key)
			if idx < 0 {
				break
			}
			rest := search[idx+len(key):]
			search = rest

			pos := 0
			sawColon := false
			for pos < len(rest) && pos < 16 {
				c := rest[pos]
				if c == ':' {
					sawColon = true
					pos++
					break
				}
				if c == '\\' || c == '"' || c == '\'' || c == ' ' || c == '\t' {
					pos++
					continue
				}
				break
			}
			if !sawColon {
				continue
			}
			for pos < len(rest) && pos < 24 {
				c := rest[pos]
				if c == ' ' || c == '\t' || c == '\\' || c == '"' || c == '\'' {
					pos++
					continue
				}
				break
			}
			start := pos
			for pos < len(rest) && pos-start <= 128 {
				c := rest[pos]
				isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
				if !isAlphaNum && c != '-' && c != '_' && c != '.' {
					break
				}
				pos++
			}
			if pos-start >= 8 {
				candidate := string(rest[start:pos])
				if isSafeConvID(candidate) {
					ids = append(ids, candidate)
				}
			}
		}
	}
	return ids
}

type invokeWindowEntry struct {
	lineIdx       int
	hasInvoke     bool
	overrideModel string
}

// scanParentTranscriptFull streams parent transcript_full.jsonl once via bufio.Scanner (never os.ReadFile)
// and memoizes explicit invoke_subagent Model overrides for all spawned sibling subagents (P1-3).
func scanParentTranscriptFull(fullPath string, candidates []string) *parentTranscriptSummary {
	summary := &parentTranscriptSummary{
		childOverrides: make(map[string]string),
		childSeen:      make(map[string]bool),
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return summary
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)

	var ring [5]invokeWindowEntry
	for i := range ring {
		ring[i].lineIdx = -1
	}
	lastInvokeLine := -100
	lineIdx := -1

	for scanner.Scan() {
		line := scanner.Bytes()
		lineIdx++
		if len(line) == 0 {
			continue
		}

		// Track parent fallback model in the same streaming pass.
		if bytes.Contains(line, []byte(`"USER_INPUT"`)) && bytes.Contains(line, []byte("`Model Selection`")) {
			var env transcriptContentEnvelope
			if json.Unmarshal(line, &env) == nil {
				if m := parseModelFromUserSettingsText(env.Type, env.Content); m != "" && !strings.EqualFold(m, "default") {
					summary.fallbackModel = m
				}
			}
		} else if bytes.Contains(line, []byte(`"chatModel"`)) {
			var cmWrap struct {
				ChatModel *transcriptChatModelLite `json:"chatModel"`
			}
			if json.Unmarshal(line, &cmWrap) == nil && cmWrap.ChatModel != nil && cmWrap.ChatModel.Model != "" {
				if resolved := resolveGenMetadataModelName("", cmWrap.ChatModel.Model, cmWrap.ChatModel.Model); resolved != "" && !strings.EqualFold(resolved, "default") {
					summary.fallbackModel = resolved
				}
			}
		} else if bytes.Contains(line, []byte(`"PLANNER_RESPONSE"`)) && bytes.Contains(line, []byte(`"model"`)) {
			var mWrap struct {
				Type  string `json:"type"`
				Model string `json:"model"`
			}
			if json.Unmarshal(line, &mWrap) == nil && mWrap.Type == "PLANNER_RESPONSE" && strings.TrimSpace(mWrap.Model) != "" {
				if resolved := resolveGenMetadataModelName("", mWrap.Model, mWrap.Model); resolved != "" && !strings.EqualFold(resolved, "default") {
					summary.fallbackModel = resolved
				}
			}
		}

		// Match spawned subagent IDs against any invoke_subagent step in [lineIdx-5, lineIdx-1].
		if lineIdx > 0 && lineIdx-lastInvokeLine <= 5 {
			foundInvoke := false
			nearestOverride := ""
			for prevIdx := lineIdx - 1; prevIdx >= 0 && prevIdx >= lineIdx-5; prevIdx-- {
				slot := ring[prevIdx%len(ring)]
				if slot.lineIdx == prevIdx && slot.hasInvoke {
					foundInvoke = true
					nearestOverride = slot.overrideModel
					break
				}
			}
			if foundInvoke {
				matched := scanConversationIDTokens(line)
				if len(matched) == 0 {
					for _, cid := range candidates {
						if !summary.childSeen[cid] && bytes.Contains(line, []byte(cid)) {
							matched = append(matched, cid)
						}
					}
				}
				for _, cid := range matched {
					if summary.childSeen[cid] {
						continue
					}
					summary.childSeen[cid] = true
					if nearestOverride != "" {
						summary.childOverrides[cid] = nearestOverride
					}
				}
			}
		}

		hasInvoke, overrideModel := parseInvokeSubagentLine(line)
		ring[lineIdx%len(ring)] = invokeWindowEntry{
			lineIdx:       lineIdx,
			hasInvoke:     hasInvoke,
			overrideModel: overrideModel,
		}
		if hasInvoke {
			lastInvokeLine = lineIdx
		}
	}
	return summary
}

func resolveSubagentModelFromParent(convID, parentConvID, source string) string {
	cache := newTokenHistoryScanCache(false)
	cache.registerCandidateConvID(source, convID)
	return resolveSubagentModelFromParentCached(convID, parentConvID, source, cache)
}

func resolveSubagentModelFromParentCached(convID, parentConvID, source string, cache *tokenHistoryScanCache) string {
	convID = strings.TrimSpace(convID)
	parentConvID = strings.TrimSpace(parentConvID)
	if !isSafeConvID(convID) || !isSafeConvID(parentConvID) {
		return ""
	}
	srcKey := "desktop"
	if source == "cli" {
		srcKey = "cli"
	}
	roots := orderedAntigravityDataRootsForSource(source)
	if len(roots) == 0 {
		return ""
	}
	baseDir := filepath.Join(roots[0].dir, "brain")
	for _, r := range roots {
		candDir := filepath.Join(r.dir, "brain")
		if st, sErr := os.Stat(filepath.Join(candDir, parentConvID)); sErr == nil && st.IsDir() {
			baseDir = candDir
			break
		}
	}

	parentKey := srcKey + ":" + parentConvID
	var summary *parentTranscriptSummary
	var candidates []string
	if cache != nil {
		cache.registerCandidateConvID(srcKey, convID)
		cache.mu.Lock()
		summary = cache.parentSummaries[parentKey]
		if summary == nil {
			candidates = append([]string(nil), cache.candidateConvIDs[srcKey]...)
		}
		cache.mu.Unlock()
	} else {
		candidates = []string{convID}
	}
	if summary == nil {
		fullPath := filepath.Join(baseDir, parentConvID, ".system_generated", "logs", "transcript_full.jsonl")
		scanned := scanParentTranscriptFull(fullPath, candidates)
		if cache != nil {
			cache.mu.Lock()
			if existing := cache.parentSummaries[parentKey]; existing != nil {
				summary = existing
			} else {
				cache.parentSummaries[parentKey] = scanned
				summary = scanned
			}
			cache.mu.Unlock()
		} else {
			summary = scanned
		}
	}

	// 1. Explicit Model override in parent's invoke_subagent call.
	if override := summary.childOverrides[convID]; override != "" {
		return override
	}

	// 2. Inherited model from parent's conversation DB gen_metadata.
	if entries := loadGenMetadataModelsCached(parentConvID, srcKey, cache); len(entries) > 0 {
		return entries[len(entries)-1].modelName
	}

	// 3. Parent's own transcript.jsonl (memoized per parent within scanCache).
	if cache != nil {
		cache.mu.Lock()
		m, seen := cache.parentTranscriptModels[parentKey]
		cache.mu.Unlock()
		if seen {
			if m != "" {
				return m
			}
			return summary.fallbackModel
		}
	}
	resolvedParentTranscriptModel := ""
	for _, p := range []string{
		filepath.Join(baseDir, parentConvID, ".system_generated", "logs", "transcript.jsonl"),
		filepath.Join(baseDir, parentConvID, "transcript.jsonl"),
	} {
		parentRecs := parseTranscriptFileCached(p, "", srcKey, cache)
		for i := len(parentRecs) - 1; i >= 0; i-- {
			if m := strings.TrimSpace(parentRecs[i].model); m != "" && !strings.EqualFold(m, "default") {
				resolvedParentTranscriptModel = m
				break
			}
		}
		if resolvedParentTranscriptModel != "" {
			break
		}
	}
	if cache != nil {
		cache.mu.Lock()
		cache.parentTranscriptModels[parentKey] = resolvedParentTranscriptModel
		cache.mu.Unlock()
	}
	if resolvedParentTranscriptModel != "" {
		return resolvedParentTranscriptModel
	}
	return summary.fallbackModel
}

// collectTranscriptJobs scans configured Antigravity brain directories for transcript.jsonl files,
// and appends conversation DB-only jobs when a conversations/*.db exists without a transcript.jsonl.
func collectTranscriptJobs() []transcriptJob {
	roots := antigravityDataRootsForHistory()
	if len(roots) == 0 {
		return nil
	}

	type dirJob struct {
		brainDir string
		convDir  string
		source   string
	}

	dirs := make([]dirJob, 0, len(roots))
	for _, r := range roots {
		dirs = append(dirs, dirJob{
			brainDir: filepath.Join(r.dir, "brain"),
			convDir:  filepath.Join(r.dir, "conversations"),
			source:   r.source,
		})
	}

	var jobs []transcriptJob
	seen := make(map[string]bool)

	for _, dj := range dirs {
		if entries, err := os.ReadDir(dj.brainDir); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				convID := entry.Name()
				if !isSafeConvID(convID) {
					continue
				}
				convDir := filepath.Join(dj.brainDir, convID)
				// 1. Direct standard log path: .system_generated/logs/transcript.jsonl
				stdPath := filepath.Join(convDir, ".system_generated", "logs", "transcript.jsonl")
				if st, err := os.Stat(stdPath); err == nil && !st.IsDir() {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        stdPath,
						source:      dj.source,
						hasStat:     true,
						size:        st.Size(),
						modTimeNano: st.ModTime().UnixNano(),
					})
					seen[dj.source+":"+convID] = true
					continue
				}
				// 2. Fallback root transcript.jsonl
				rootPath := filepath.Join(convDir, "transcript.jsonl")
				if st, err := os.Stat(rootPath); err == nil && !st.IsDir() {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        rootPath,
						source:      dj.source,
						hasStat:     true,
						size:        st.Size(),
						modTimeNano: st.ModTime().UnixNano(),
					})
					seen[dj.source+":"+convID] = true
				}
			}
		}

		// 3. Fallback: conversations/*.db without a transcript.jsonl (recover gen_metadata usage directly)
		if dbEntries, err := os.ReadDir(dj.convDir); err == nil {
			for _, entry := range dbEntries {
				if entry.IsDir() {
					continue
				}
				name := entry.Name()
				if !strings.HasSuffix(name, ".db") {
					continue
				}
				convID := strings.TrimSuffix(name, ".db")
				if !isSafeConvID(convID) {
					continue
				}
				key := dj.source + ":" + convID
				if seen[key] {
					continue
				}
				dbPath := filepath.Join(dj.convDir, name)
				if size, modNano, ok := statSQLiteWithWAL(dbPath); ok {
					jobs = append(jobs, transcriptJob{
						convID:      convID,
						path:        dbPath,
						source:      dj.source,
						dbOnly:      true,
						hasStat:     true,
						size:        size,
						modTimeNano: modNano,
					})
					seen[key] = true
				}
			}
		}
	}

	return jobs
}

func tokenLedgerFilePath() (string, error) {
	if config.StrictAntigravityDataDirEnabled() || IsAccountBackendDisabled() {
		return filepath.Join(config.GetDataDir(), "token_history_ledger.json"), nil
	}
	dataDir, err := GetCockpitDataDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dataDir, "token_history_ledger.json"), nil
}

func getOrLoadTokenLedgerLocked(ledgerPath string) *tokenHistoryLedger {
	if cachedLedger != nil && cachedLedgerPath == ledgerPath {
		return cachedLedger
	}

	ledger := &tokenHistoryLedger{
		Version:  currentTokenHistoryLedgerVersion,
		Sessions: make(map[string]ledgerSession),
	}
	if ledgerPath != "" {
		if data, err := os.ReadFile(ledgerPath); err == nil && len(data) > 0 {
			var parsed tokenHistoryLedger
			if err := json.Unmarshal(data, &parsed); err == nil && parsed.Sessions != nil {
				ledger = &parsed
				if ledger.Version == 0 {
					ledger.Version = 1
				}
			}
		}
	}
	cachedLedger = ledger
	cachedLedgerPath = ledgerPath
	return ledger
}

func persistTokenLedgerBytes(ledgerPath string, data []byte, seq uint64) error {
	if ledgerPath == "" || len(data) == 0 {
		return nil
	}
	ledgerSaveMu.Lock()
	defer ledgerSaveMu.Unlock()
	if seq > 0 && ledgerSavedPath == ledgerPath && seq <= ledgerSavedSeq {
		return nil
	}
	if err := writeFileAtomic0600(ledgerPath, data); err != nil {
		return err
	}
	if seq > 0 && (ledgerSavedPath != ledgerPath || seq > ledgerSavedSeq) {
		ledgerSavedPath = ledgerPath
		ledgerSavedSeq = seq
	}
	return nil
}

func saveTokenHistoryLedger(ledgerPath string, ledger *tokenHistoryLedger) error {
	if ledgerPath == "" || ledger == nil {
		return nil
	}
	data, err := json.Marshal(ledger)
	if err != nil {
		return err
	}
	return persistTokenLedgerBytes(ledgerPath, data, 0)
}

func mergeModelBreakdown(dst map[string]*ModelTokenBreakdown, modelKey string, total, input, output, cacheRead, thinking int64, steps int, costUSD float64) {
	if modelKey == "" || total <= 0 {
		return
	}
	b, ok := dst[modelKey]
	if !ok {
		b = &ModelTokenBreakdown{Model: modelKey}
		dst[modelKey] = b
	}
	b.Total += total
	b.Input += input
	b.Output += output
	b.CacheRead += cacheRead
	b.Thinking += thinking
	b.Steps += steps
	b.CostUSD += costUSD
}

func aggregateRecordsToDays(records []parsedTranscriptRecord) map[string]DailyTokenRecord {
	days := make(map[string]DailyTokenRecord)
	seenCalls := make(map[string]bool)

	for _, rec := range records {
		if rec.callID != "" {
			if seenCalls[rec.callID] {
				continue
			}
			seenCalls[rec.callID] = true
		}

		modelKey := normalizeModelDisplayName(rec.model)
		if modelKey == "" || strings.EqualFold(modelKey, "default") {
			// Never emit a synthetic "default" bucket; unattributable turns are omitted from stats.
			continue
		}

		day, ok := days[rec.dateKey]
		if !ok {
			day = DailyTokenRecord{
				Date:         rec.dateKey,
				Models:       make(map[string]int64),
				ModelDetails: make(map[string]*ModelTokenBreakdown),
			}
		} else if day.ModelDetails == nil {
			day.ModelDetails = make(map[string]*ModelTokenBreakdown)
		}

		stepCost := CalculateCostUSD(modelKey, rec.input, rec.cacheRead, rec.output)
		day.Total += rec.total
		day.Input += rec.input
		day.Output += rec.output
		day.CacheRead += rec.cacheRead
		day.Thinking += rec.thinking
		day.Steps++
		day.CostUSD += stepCost
		day.Models[modelKey] += rec.total
		mergeModelBreakdown(day.ModelDetails, modelKey, rec.total, rec.input, rec.output, rec.cacheRead, rec.thinking, 1, stepCost)
		days[rec.dateKey] = day
	}

	return days
}

func sessionHasDefaultModel(sess ledgerSession) bool {
	for _, day := range sess.Days {
		for k, cnt := range day.Models {
			if strings.EqualFold(k, "default") && cnt > 0 {
				return true
			}
		}
	}
	return false
}

func sessionNeedsV4Reparse(sess ledgerSession) bool {
	if len(sess.Days) == 0 {
		return true
	}
	for _, day := range sess.Days {
		if day.Total > 0 && len(day.ModelDetails) == 0 {
			return true
		}
		for k := range day.Models {
			if normalizeModelDisplayName(k) != k {
				return true
			}
		}
	}
	return false
}

func resolveLedgerSessionFallbackModel(convID, source string, cache *tokenHistoryScanCache) string {
	if !isSafeConvID(convID) {
		return ""
	}
	if entries := loadGenMetadataModelsCached(convID, source, cache); len(entries) > 0 {
		for i := len(entries) - 1; i >= 0; i-- {
			if m := strings.TrimSpace(entries[i].modelName); m != "" && !strings.EqualFold(m, "default") {
				return m
			}
		}
	}
	if parentConvID := lookupParentConvIDCached(convID, source, cache); parentConvID != "" {
		if m := resolveSubagentModelFromParentCached(convID, parentConvID, source, cache); m != "" && !strings.EqualFold(m, "default") {
			return m
		}
	}
	return ""
}
