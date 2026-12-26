package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	defaultTaskLogTailBytes = 16 * 1024
	maxTaskLogTailBytes     = 64 * 1024
	bgTasksCacheTTL         = 2 * time.Second
	bgTasksCommandMaxRunes  = 240
)

type bgTasksCacheEntry struct {
	port      int
	token     string
	tasks     []GlobalBackgroundTaskItem
	sig       string
	fetchedAt time.Time
}

var (
	bgTasksCacheMu                     sync.Mutex
	bgTasksCache                       = make(map[*Proxy]*bgTasksCacheEntry)
	errListBackgroundTasksUnimplemented = errors.New("ListBackgroundTasks unimplemented")
)

func clearBackgroundTasksCache(p *Proxy) {
	if p == nil {
		return
	}
	bgTasksCacheMu.Lock()
	delete(bgTasksCache, p)
	bgTasksCacheMu.Unlock()
}

func computeBackgroundTasksSignature(tasks []GlobalBackgroundTaskItem) string {
	if len(tasks) == 0 {
		return ""
	}
	h := sha256.New()
	for _, t := range tasks {
		_, _ = fmt.Fprintf(h, "%s|%s|%d|%s|%s|%s|%t|%s\n",
			t.ConversationID, t.TaskID, t.StepIndex, t.ToolName, t.ToolSummary, t.StartTime, t.IsDaemon, t.CommandLine)
	}
	return hex.EncodeToString(h.Sum(nil)[:6])
}

func truncateBackgroundTaskCommand(s string, maxRunes int) string {
	if maxRunes <= 0 || len(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes-1]) + "…"
}

func cloneBackgroundTasks(src []GlobalBackgroundTaskItem, truncateCmd bool) []GlobalBackgroundTaskItem {
	if len(src) == 0 {
		return []GlobalBackgroundTaskItem{}
	}
	out := make([]GlobalBackgroundTaskItem, len(src))
	copy(out, src)
	if truncateCmd {
		for i := range out {
			out[i].CommandLine = truncateBackgroundTaskCommand(out[i].CommandLine, bgTasksCommandMaxRunes)
		}
	}
	return out
}

// GlobalBackgroundTaskItem represents a running background task across any conversation,
// returned by LanguageServerService/ListBackgroundTasks and enriched with conversation metadata.
type GlobalBackgroundTaskItem struct {
	ConversationID    string `json:"conversationId"`
	ConversationTitle string `json:"conversationTitle,omitempty"`
	WorkspaceName     string `json:"workspaceName,omitempty"`
	TaskID            string `json:"taskId"`
	StepIndex         int    `json:"stepIndex"`
	ToolName          string `json:"toolName,omitempty"`
	ToolSummary       string `json:"toolSummary,omitempty"`
	CommandLine       string `json:"commandLine,omitempty"`
	StartTime         string `json:"startTime,omitempty"`
	LogURI            string `json:"logUri,omitempty"`
	IsDaemon          bool   `json:"isDaemon,omitempty"`
}

type upstreamListBackgroundTasksResp struct {
	Tasks []struct {
		ConversationID string `json:"conversationId"`
		Conversation2  string `json:"conversation_id"`
		Task           struct {
			TaskID      string `json:"taskId"`
			TaskID2     string `json:"task_id"`
			ToolName    string `json:"toolName"`
			ToolName2   string `json:"tool_name"`
			ToolSummary string `json:"toolSummary"`
			ToolSum2    string `json:"tool_summary"`
			Description string `json:"description"`
			StartTime   string `json:"startTime"`
			StartTime2  string `json:"start_time"`
			StepIndex   int    `json:"stepIndex"`
			StepIndex2  int    `json:"step_index"`
			LogURI      string `json:"logUri"`
			LogURI2     string `json:"log_uri"`
			IsDaemon    bool   `json:"isDaemon"`
			IsDaemon2   bool   `json:"is_daemon"`
		} `json:"task"`
	} `json:"tasks"`
}

// fetchGlobalBackgroundTasksCached returns background tasks using a 2-second per-proxy snapshot cache.
func (p *Proxy) fetchGlobalBackgroundTasksCached(ctx context.Context, port int, token string) ([]GlobalBackgroundTaskItem, string, error) {
	return p.fetchGlobalBackgroundTasksMaxAge(ctx, port, token, bgTasksCacheTTL)
}

// fetchGlobalBackgroundTasksMaxAge returns background tasks, reusing cached snapshots up to maxAge.
// Passing maxAge <= 0 always queries upstream fresh.
func (p *Proxy) fetchGlobalBackgroundTasksMaxAge(ctx context.Context, port int, token string, maxAge time.Duration) ([]GlobalBackgroundTaskItem, string, error) {
	now := time.Now()
	if maxAge > 0 {
		if maxAge > bgTasksCacheTTL {
			maxAge = bgTasksCacheTTL
		}
		bgTasksCacheMu.Lock()
		if entry := bgTasksCache[p]; entry != nil && entry.port == port && entry.token == token && now.Sub(entry.fetchedAt) < maxAge {
			tasksCopy := cloneBackgroundTasks(entry.tasks, false)
			sig := entry.sig
			bgTasksCacheMu.Unlock()
			return tasksCopy, sig, nil
		}
		bgTasksCacheMu.Unlock()
	}

	tasks, err := p.FetchGlobalBackgroundTasks(ctx, port, token)
	if err != nil {
		return nil, "", err
	}
	sig := computeBackgroundTasksSignature(tasks)
	stored := cloneBackgroundTasks(tasks, false)

	bgTasksCacheMu.Lock()
	if len(bgTasksCache) > 64 {
		// Prevent unbounded growth across ephemeral test proxies.
		for k, v := range bgTasksCache {
			if now.Sub(v.fetchedAt) > 30*time.Second {
				delete(bgTasksCache, k)
			}
		}
	}
	bgTasksCache[p] = &bgTasksCacheEntry{
		port:      port,
		token:     token,
		tasks:     stored,
		sig:       sig,
		fetchedAt: time.Now(),
	}
	bgTasksCacheMu.Unlock()

	return cloneBackgroundTasks(stored, false), sig, nil
}

// BackgroundTasksSignature returns a short content hash of currently running background tasks
// (backed by the 2-second snapshot cache) so /gateway/events frames can signal changes without polling.
func (p *Proxy) BackgroundTasksSignature() string {
	if p == nil || p.shortClient == nil {
		return ""
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return ""
	}
	now := time.Now()
	bgTasksCacheMu.Lock()
	if entry := bgTasksCache[p]; entry != nil && entry.port == port && entry.token == token && now.Sub(entry.fetchedAt) < bgTasksCacheTTL {
		sig := entry.sig
		bgTasksCacheMu.Unlock()
		return sig
	}
	bgTasksCacheMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_, sig, err := p.fetchGlobalBackgroundTasksCached(ctx, port, token)
	if err != nil {
		if errors.Is(err, errListBackgroundTasksUnimplemented) {
			// Cache empty result briefly only on older upstreams that explicitly report
			// ListBackgroundTasks as unimplemented/404, so transient timeouts never overwrite
			// live tasks with an empty list.
			bgTasksCacheMu.Lock()
			bgTasksCache[p] = &bgTasksCacheEntry{
				port:      port,
				token:     token,
				tasks:     []GlobalBackgroundTaskItem{},
				sig:       "",
				fetchedAt: time.Now(),
			}
			bgTasksCacheMu.Unlock()
			return ""
		}
		bgTasksCacheMu.Lock()
		var prevSig string
		if entry := bgTasksCache[p]; entry != nil && entry.port == port && entry.token == token {
			prevSig = entry.sig
		}
		bgTasksCacheMu.Unlock()
		return prevSig
	}
	return sig
}

// HandleListBackgroundTasks handles GET/POST /gateway/tasks/background.
func (p *Proxy) HandleListBackgroundTasks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	q := r.URL.Query()
	wantFull := q.Get("full") == "1" || strings.EqualFold(q.Get("full"), "true")
	filterTaskID := strings.TrimSpace(q.Get("taskId"))
	if filterTaskID != "" {
		wantFull = true
	}

	port, token := p.ActiveUpstream()
	var tasks []GlobalBackgroundTaskItem
	if port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		fetched, _, err := p.fetchGlobalBackgroundTasksCached(ctx, port, token)
		cancel()
		if err == nil {
			tasks = fetched
		}
	}

	if filterTaskID != "" && len(tasks) > 0 {
		filtered := make([]GlobalBackgroundTaskItem, 0, 1)
		for _, t := range tasks {
			if t.TaskID == filterTaskID {
				filtered = append(filtered, t)
			}
		}
		tasks = filtered
	}

	uiLang := resolveRequestUILang(r)
	outTasks := cloneBackgroundTasks(tasks, !wantFull)
	for i := range outTasks {
		if outTasks[i].ConversationTitle == "未命名会话" {
			outTasks[i].ConversationTitle = localizeUntitledSessionForLang(uiLang)
		}
	}
	respBytes, err := json.Marshal(map[string]interface{}{
		"tasks": outTasks,
	})
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	sum := sha256.Sum256(respBytes)
	etag := fmt.Sprintf(`W/"bgt-%x"`, sum[:12])
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	if ifNoneMatchMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

// FetchGlobalBackgroundTasks calls LanguageServerService/ListBackgroundTasks and enriches
// each task with its conversation title and workspace display name.
func (p *Proxy) FetchGlobalBackgroundTasks(ctx context.Context, port int, token string) ([]GlobalBackgroundTaskItem, error) {
	rawTasks, err := p.callListBackgroundTasksUpstream(ctx, port, token)
	if err != nil {
		return nil, err
	}
	if len(rawTasks) == 0 {
		return []GlobalBackgroundTaskItem{}, nil
	}

	metaMap := p.lookupConversationMetaForTasks(ctx, port, token)
	for i := range rawTasks {
		if m, ok := metaMap[rawTasks[i].ConversationID]; ok {
			rawTasks[i].ConversationTitle = m.title
			rawTasks[i].WorkspaceName = m.workspace
		}
		if rawTasks[i].ConversationTitle == "" {
			rawTasks[i].ConversationTitle = "未命名会话"
		}
	}

	sort.SliceStable(rawTasks, func(i, j int) bool {
		if rawTasks[i].StartTime != rawTasks[j].StartTime {
			return rawTasks[i].StartTime > rawTasks[j].StartTime
		}
		if rawTasks[i].ConversationID != rawTasks[j].ConversationID {
			return rawTasks[i].ConversationID < rawTasks[j].ConversationID
		}
		return rawTasks[i].StepIndex < rawTasks[j].StepIndex
	})

	return rawTasks, nil
}

func (p *Proxy) callListBackgroundTasksUpstream(ctx context.Context, port int, token string) ([]GlobalBackgroundTaskItem, error) {
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ListBackgroundTasks")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader("{}"))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.shortClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		if gz, gzErr := GetGzipReader(resp.Body); gzErr == nil {
			defer PutGzipReader(gz)
			reader = gz
		}
	}

	body, err := io.ReadAll(io.LimitReader(reader, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusNotImplemented ||
			strings.Contains(strings.ToLower(string(body)), "unimplemented") {
			return nil, fmt.Errorf("%w: status %d: %s", errListBackgroundTasksUnimplemented, resp.StatusCode, string(body))
		}
		return nil, fmt.Errorf("ListBackgroundTasks status %d: %s", resp.StatusCode, string(body))
	}

	var parsed upstreamListBackgroundTasksResp
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}

	seen := make(map[string]bool, len(parsed.Tasks))
	out := make([]GlobalBackgroundTaskItem, 0, len(parsed.Tasks))
	for _, entry := range parsed.Tasks {
		cid := strings.TrimSpace(firstNonEmptyStr(entry.ConversationID, entry.Conversation2))
		if cid == "" || IsDeletedCascade(cid) {
			continue
		}
		t := entry.Task
		taskID := strings.TrimSpace(firstNonEmptyStr(t.TaskID, t.TaskID2))
		stepIdx := t.StepIndex
		if stepIdx <= 0 {
			stepIdx = t.StepIndex2
		}
		if stepIdx <= 0 && taskID != "" {
			if idx := strings.LastIndex(taskID, "task-"); idx != -1 {
				if num, nErr := strconv.Atoi(taskID[idx+5:]); nErr == nil && num > 0 {
					stepIdx = num
				}
			}
		}
		if taskID == "" && stepIdx > 0 {
			taskID = fmt.Sprintf("%s/task-%d", cid, stepIdx)
		}
		dedupKey := fmt.Sprintf("%s:%s:%d", cid, taskID, stepIdx)
		if seen[dedupKey] {
			continue
		}
		seen[dedupKey] = true

		toolName := strings.TrimSpace(firstNonEmptyStr(t.ToolName, t.ToolName2))
		toolSummary := strings.TrimSpace(firstNonEmptyStr(t.ToolSummary, t.ToolSum2))
		cmdLine := strings.TrimSpace(t.Description)
		startTime := strings.TrimSpace(firstNonEmptyStr(t.StartTime, t.StartTime2))
		logURI := strings.TrimSpace(firstNonEmptyStr(t.LogURI, t.LogURI2))
		isDaemon := t.IsDaemon || t.IsDaemon2

		out = append(out, GlobalBackgroundTaskItem{
			ConversationID: cid,
			TaskID:         taskID,
			StepIndex:      stepIdx,
			ToolName:       toolName,
			ToolSummary:    toolSummary,
			CommandLine:    cmdLine,
			StartTime:      startTime,
			LogURI:         logURI,
			IsDaemon:       isDaemon,
		})
	}
	return out, nil
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

type taskConvMeta struct {
	title     string
	workspace string
}

func (p *Proxy) lookupConversationMetaForTasks(ctx context.Context, port int, token string) map[string]taskConvMeta {
	out := make(map[string]taskConvMeta)
	raw, err := p.fetchAllTrajectoriesRaw(ctx, port, token)
	if err != nil {
		return out
	}
	var env struct {
		TrajectorySummaries map[string]struct {
			Summary            string `json:"summary"`
			TrajectoryMetadata *struct {
				ProjectID      string                 `json:"projectId"`
				WorkspaceUris  []string               `json:"workspaceUris"`
				SourceMetadata map[string]interface{} `json:"sourceMetadata"`
			} `json:"trajectoryMetadata"`
			Workspaces []struct {
				WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
			} `json:"workspaces"`
		} `json:"trajectorySummaries"`
	}
	if json.Unmarshal(raw, &env) != nil {
		return out
	}

	resolveWorkspace := p.BuildWorkspaceResolver()
	for cid, s := range env.TrajectorySummaries {
		// Keep the historical priority: live workspaces[] first, then trajectoryMetadata.workspaceUris.
		var wsURIs []string
		var pid string
		var sourceMeta map[string]interface{}
		for _, w := range s.Workspaces {
			if trimmed := strings.TrimSpace(w.WorkspaceFolderAbsoluteUri); trimmed != "" {
				wsURIs = append(wsURIs, trimmed)
			}
		}
		if s.TrajectoryMetadata != nil {
			pid = strings.TrimSpace(s.TrajectoryMetadata.ProjectID)
			sourceMeta = s.TrajectoryMetadata.SourceMetadata
			if len(wsURIs) == 0 {
				for _, u := range s.TrajectoryMetadata.WorkspaceUris {
					if trimmed := strings.TrimSpace(u); trimmed != "" {
						wsURIs = append(wsURIs, trimmed)
					}
				}
			}
		}
		wsName := resolveWorkspace(pid, wsURIs, sourceMeta).WorkspaceName
		if wsName == "" && len(wsURIs) > 0 {
			localPath := uriToPath(wsURIs[0])
			if localPath != "" && !isDriveRoot(localPath) {
				wsName = filepath.Base(localPath)
			}
		}
		out[cid] = taskConvMeta{
			title:     strings.TrimSpace(s.Summary),
			workspace: wsName,
		}
	}
	return out
}

// HandleBackgroundTaskLog handles POST /gateway/tasks/background/log to read the tail of a running task's log file.
func (p *Proxy) HandleBackgroundTaskLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ConversationID string `json:"conversationId"`
		TaskID         string `json:"taskId"`
		LogURI         string `json:"logUri"`
		MaxBytes       int    `json:"maxBytes"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	logURI := strings.TrimSpace(req.LogURI)
	taskID := strings.TrimSpace(req.TaskID)
	cid := strings.TrimSpace(req.ConversationID)

	// Verify against active background tasks or strict task-log path pattern
	verifiedByUpstream := false
	port, token := p.ActiveUpstream()
	if port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		tasks, err := p.callListBackgroundTasksUpstream(ctx, port, token)
		cancel()
		if err == nil {
			for _, t := range tasks {
				if (taskID != "" && t.TaskID == taskID) || (logURI != "" && t.LogURI == logURI) || (cid != "" && t.ConversationID == cid && logURI == "") {
					if logURI == "" && t.LogURI != "" {
						logURI = t.LogURI
					}
					if t.LogURI != "" && t.LogURI == logURI {
						verifiedByUpstream = true
					}
					if taskID == "" {
						taskID = t.TaskID
					}
					break
				}
			}
		}
	}

	if logURI == "" {
		writeJSONError(w, "logUri is not available for this task", http.StatusNotFound)
		return
	}

	localPath := uriToPath(logURI)
	if localPath == "" || !IsSafeFilePath(localPath) || (!verifiedByUpstream && !isAllowedBackgroundTaskLogPath(localPath)) {
		w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		writeJSONError(w, "forbidden log path", http.StatusForbidden)
		return
	}

	maxBytes := req.MaxBytes
	if maxBytes <= 0 {
		maxBytes = defaultTaskLogTailBytes
	} else if maxBytes > maxTaskLogTailBytes {
		maxBytes = maxTaskLogTailBytes
	}

	content, sizeBytes, truncated, err := readLogFileTailWithValidator(localPath, maxBytes, func(finalPath string) bool {
		if !IsSafeFilePath(finalPath) {
			return false
		}
		return verifiedByUpstream || isAllowedBackgroundTaskLogPath(finalPath)
	})
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			writeJSONError(w, "forbidden log path", http.StatusForbidden)
			return
		}
		if os.IsNotExist(err) {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"taskId":    taskID,
				"logUri":    logURI,
				"content":   "",
				"truncated": false,
				"sizeBytes": 0,
			})
			return
		}
		writeJSONError(w, "failed to read log: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"taskId":    taskID,
		"logUri":    logURI,
		"content":   content,
		"truncated": truncated,
		"sizeBytes": sizeBytes,
	})
}

func isAllowedBackgroundTaskLogPath(localPath string) bool {
	if localPath == "" || strings.ContainsRune(localPath, 0) {
		return false
	}
	if fi, err := os.Lstat(localPath); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	resolved := evalSymlinksExistingPrefix(localPath)
	clean := filepath.ToSlash(filepath.Clean(resolved))
	if !strings.HasSuffix(clean, ".log") && !strings.HasSuffix(clean, ".txt") {
		return false
	}
	if !strings.Contains(clean, "/.system_generated/tasks/") {
		return false
	}
	return IsSafeFilePath(resolved)
}

func readLogFileTail(localPath string, maxBytes int) (content string, totalSize int64, truncated bool, err error) {
	return readLogFileTailWithValidator(localPath, maxBytes, nil)
}

func readLogFileTailWithValidator(localPath string, maxBytes int, validateFinalPath func(string) bool) (content string, totalSize int64, truncated bool, err error) {
	var f *os.File
	if validateFinalPath != nil {
		f, err = openRegularNoFollowWithValidator(localPath, validateFinalPath)
	} else {
		f, err = openRegularNoFollow(localPath)
	}
	if err != nil {
		return "", 0, false, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return "", 0, false, err
	}
	if !st.Mode().IsRegular() {
		return "", 0, false, fmt.Errorf("not a regular file")
	}
	totalSize = st.Size()
	if totalSize == 0 {
		return "", 0, false, nil
	}

	var offset int64
	if totalSize > int64(maxBytes) {
		offset = totalSize - int64(maxBytes)
		truncated = true
	}

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return "", totalSize, false, err
		}
	}

	buf, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)))
	if err != nil {
		return "", totalSize, false, err
	}

	// Trim incomplete leading UTF-8 rune if we seeked into the middle of a multi-byte character
	if truncated {
		for len(buf) > 0 && !utf8.Valid(buf) {
			r, size := utf8.DecodeRune(buf)
			if r == utf8.RuneError && size == 1 {
				buf = buf[1:]
			} else {
				break
			}
		}
		if idx := bytes.IndexByte(buf, '\n'); idx >= 0 && idx < 120 {
			buf = buf[idx+1:]
		}
	}

	return string(buf), totalSize, truncated, nil
}
