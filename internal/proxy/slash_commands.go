package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
)

// 斜杠命令。
//
// language_server 的 GetSlashCommands 返回桌面端 "/" 菜单的全部内容：系统命令（plan、goal……）
// 加所有可调用的技能（含用户自己安装的）。发送时把命令作为 items 里的一个 ContextScopeItem 条目：
//
//	{"item": {"slashCommand": {"info": {name, modelFacingText, type, definitionPath, ...}}}}
//
// 实测 language_server 会把它记进会话（显示文本自动生成为 "/name 用户输入"），模型也确实收到了
// modelFacingText。为了让客户端轻量且不能伪造注入文本，客户端只传 {"info":{"name":"plan"}}，
// 网关发送前用这里缓存的权威 info 替换（expandSlashCommands）。

const (
	slashCommandsTTL       = 2 * time.Minute
	slashCommandsTimeout   = 6 * time.Second
	maxScopedSlashBuckets  = 64
	maxCascadeScopeEntries = 128
	cascadeScopeTTL        = 10 * time.Minute
	maxSlashRequestBody    = 64 * 1024
)

// hiddenSlashCommands are desktop-oriented commands that make no sense on a phone.
var hiddenSlashCommands = map[string]bool{
	"schedule":           true, // 会话内临时定时器，非长期定时任务
	"ui-extension":       true,
	"plugin":             true,
	"migrate-workflows":  true,
	"agy-customizations": true,
	"antigravity-guide":  true,
	"conversations":      true, // Antigravity 2.35 内置程序化对话管理 API 技能，非手机交互斜杠命令
	"feedback":           true, // Antigravity 2.39 桌面端反馈弹窗命令，不发送消息给 Agent
}

// SlashCommandOption is one entry of the phone's "/" menu. modelFacingText is deliberately omitted
// (it can be 15 KB); the gateway re-attaches the authoritative info when the message is sent.
type SlashCommandOption struct {
	Name           string `json:"name"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Icon           string `json:"icon,omitempty"`
	Kind           string `json:"kind"` // "system" | "skill"
	DefinitionPath string `json:"definitionPath,omitempty"`
	UsageCount     int    `json:"usageCount,omitempty"`
}

// SlashCommandsResponse is the response of /gateway/slash-commands.
type SlashCommandsResponse struct {
	Commands []SlashCommandOption `json:"commands"`
}

type slashCommandsSnapshotValue struct {
	options          []SlashCommandOption
	infoByName       map[string]json.RawMessage
	systemInfoByName map[string]json.RawMessage
	syntheticNames   map[string]bool
}

// slashCommandScope identifies the workspace/conversation context for GetSlashCommands.
type slashCommandScope struct {
	CascadeID     string
	ProjectID     string
	WorkspaceURIs []string
}

func (s slashCommandScope) isEmpty() bool {
	return strings.TrimSpace(s.CascadeID) == "" &&
		strings.TrimSpace(s.ProjectID) == "" &&
		len(s.WorkspaceURIs) == 0
}

func (s slashCommandScope) cacheKey(port int) string {
	if s.isEmpty() {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "p=%d", port)
	if len(s.WorkspaceURIs) > 0 {
		b.WriteString("|ws=")
		b.WriteString(strings.Join(s.WorkspaceURIs, ","))
	}
	if s.CascadeID != "" {
		b.WriteString("|cid=")
		b.WriteString(s.CascadeID)
	} else if s.ProjectID != "" && s.ProjectID != "outside-of-project" {
		b.WriteString("|pid=")
		b.WriteString(s.ProjectID)
	}
	return b.String()
}

type slashScopedCacheEntry struct {
	fetchedAt time.Time
	value     slashCommandsSnapshotValue
}

func (e *slashScopedCacheEntry) fresh() bool {
	return e != nil && e.value.infoByName != nil && time.Since(e.fetchedAt) < slashCommandsTTL
}

type cascadeSlashScopeRecord struct {
	projectID     string
	workspaceURIs []string
	recordedAt    time.Time
}

type slashCommandCache struct {
	mu               sync.Mutex
	fetchedAt        time.Time
	options          []SlashCommandOption
	infoByName       map[string]json.RawMessage // authoritative SlashCommandInfo per command name (hidden ones included)
	systemInfoByName map[string]json.RawMessage // visible upstream system commands (lowercased key) eligible for plain-text leading /cmd upgrade
	syntheticNames   map[string]bool            // gateway-synthesized menu entries absent from upstream GetSlashCommands
	scoped           map[string]*slashScopedCacheEntry
	cascadeScopes    map[string]cascadeSlashScopeRecord
	flights          flightGroup[slashCommandsSnapshotValue]
}

func (c *slashCommandCache) fresh() bool {
	return c.infoByName != nil && time.Since(c.fetchedAt) < slashCommandsTTL
}

func nonEmptyStrings(vals ...string) []string {
	var out []string
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// RecordCascadeWorkspaceScope caches the workspace URIs / project ID of a newly created
// conversation so an immediate SendUserCascadeMessage or /gateway/slash-commands call
// can resolve local workspace skills before GetAllCascadeTrajectories refreshes.
func (p *Proxy) RecordCascadeWorkspaceScope(cascadeID, projectID string, workspaceURIs []string) {
	if p == nil {
		return
	}
	cid := strings.TrimSpace(cascadeID)
	pid := strings.TrimSpace(projectID)
	if pid == "outside-of-project" {
		pid = ""
	}
	normURIs := normalizeUpstreamSlashWorkspaceURIs(workspaceURIs)
	if cid == "" || (pid == "" && len(normURIs) == 0) {
		return
	}
	now := time.Now()
	p.slashCache.mu.Lock()
	defer p.slashCache.mu.Unlock()
	if p.slashCache.cascadeScopes == nil {
		p.slashCache.cascadeScopes = make(map[string]cascadeSlashScopeRecord, 8)
	}
	if len(p.slashCache.cascadeScopes) >= maxCascadeScopeEntries {
		var oldestKey string
		var oldestAt time.Time
		for k, rec := range p.slashCache.cascadeScopes {
			if oldestKey == "" || rec.recordedAt.Before(oldestAt) {
				oldestKey = k
				oldestAt = rec.recordedAt
			}
		}
		if oldestKey != "" {
			delete(p.slashCache.cascadeScopes, oldestKey)
		}
	}
	p.slashCache.cascadeScopes[cid] = cascadeSlashScopeRecord{
		projectID:     pid,
		workspaceURIs: normURIs,
		recordedAt:    now,
	}
}

func (p *Proxy) lookupRecordedCascadeWorkspaceScope(cascadeID string) (string, []string) {
	if p == nil {
		return "", nil
	}
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return "", nil
	}
	p.slashCache.mu.Lock()
	defer p.slashCache.mu.Unlock()
	rec, ok := p.slashCache.cascadeScopes[cid]
	if !ok {
		return "", nil
	}
	if time.Since(rec.recordedAt) > cascadeScopeTTL {
		delete(p.slashCache.cascadeScopes, cid)
		return "", nil
	}
	return rec.projectID, append([]string(nil), rec.workspaceURIs...)
}

// normalizeUpstreamSlashWorkspaceURI ensures workspace URIs passed to Antigravity's
// GetSlashCommands always carry a valid URI scheme (file:// or safe remote URI).
// Bare local paths without file:// cause language_server to drop all skills.
func normalizeUpstreamSlashWorkspaceURI(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "file://" || strings.ContainsRune(s, 0) {
		return ""
	}
	if isRemoteURI(s) {
		if !isSafeRemoteSearchPath(s) {
			return ""
		}
		return s
	}
	if len(s) >= len("file://") && strings.EqualFold(s[:len("file://")], "file://") {
		if strings.TrimSpace(s[len("file://"):]) == "" || s == "file:///" {
			return ""
		}
		return s
	}
	return filePathToURI(s)
}

func normalizeUpstreamSlashWorkspaceURIs(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		norm := normalizeUpstreamSlashWorkspaceURI(item)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	sort.Strings(out)
	return out
}

func (p *Proxy) lookupKnownProjectsForSlash(ctx context.Context) []ProjectItem {
	cfgProjects := geminiConfigProjectItemsFromSnapshot(loadGeminiConfigSnapshot())
	if p == nil {
		return cfgProjects
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	projects, err := p.getAllProjectsCtx(lookupCtx)
	cancel()
	if err != nil || len(projects) == 0 {
		return cfgProjects
	}
	if len(cfgProjects) == 0 {
		return projects
	}
	merged := make([]ProjectItem, 0, len(projects)+len(cfgProjects))
	merged = append(merged, projects...)
	merged = append(merged, cfgProjects...)
	return merged
}

func (p *Proxy) matchKnownProjectWorkspaceURI(ctx context.Context, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "file://" {
		return ""
	}
	normRaw := normalizeURI(normalizeUpstreamSlashWorkspaceURI(s))
	if normRaw == "" {
		return ""
	}
	for _, prj := range p.lookupKnownProjectsForSlash(ctx) {
		cand := strings.TrimSpace(prj.URI)
		if cand == "" && strings.TrimSpace(prj.Path) != "" {
			cand = filePathToURI(prj.Path)
		}
		if cand == "" {
			continue
		}
		normCand := normalizeURI(normalizeUpstreamSlashWorkspaceURI(cand))
		if normCand != "" && (normCand == normRaw || sameRemoteURI(cand, s)) {
			return normalizeUpstreamSlashWorkspaceURI(cand)
		}
	}
	return ""
}

func (p *Proxy) resolveWorkspaceURIsForProjectID(ctx context.Context, projectID string) []string {
	pid := strings.TrimSpace(projectID)
	if pid == "" || pid == "outside-of-project" {
		return nil
	}
	for _, prj := range p.lookupKnownProjectsForSlash(ctx) {
		if strings.TrimSpace(prj.ID) != pid {
			continue
		}
		cand := strings.TrimSpace(prj.URI)
		if cand == "" && strings.TrimSpace(prj.Path) != "" {
			cand = filePathToURI(prj.Path)
		}
		if norm := normalizeUpstreamSlashWorkspaceURI(cand); norm != "" {
			return []string{norm}
		}
	}
	return nil
}

func (p *Proxy) validateCallerSlashWorkspaceURI(ctx context.Context, raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || s == "file://" || strings.ContainsRune(s, 0) {
		return ""
	}
	if isRemoteURI(s) {
		if !isSafeRemoteSearchPath(s) {
			return ""
		}
		return s
	}
	if validDir, err := validateWorkspaceDir(s, true); err == nil {
		return filePathToURI(validDir)
	}
	// Cloud or registered remote-backed project URIs (e.g. file:///home/antigravity) may not
	// exist on local disk; permit them only when they match a known upstream/config project.
	return p.matchKnownProjectWorkspaceURI(ctx, s)
}

func workspaceScopeFromSummaryRaw(raw json.RawMessage) ([]string, string) {
	if len(raw) == 0 {
		return nil, ""
	}
	var entry struct {
		ProjectID     string   `json:"projectId"`
		WorkspaceURIs []string `json:"workspaceUris"`
		Workspaces    []struct {
			URI string `json:"workspaceFolderAbsoluteUri"`
		} `json:"workspaces"`
		TrajectoryMetadata *struct {
			ProjectID     string   `json:"projectId"`
			WorkspaceUris []string `json:"workspaceUris"`
		} `json:"trajectoryMetadata"`
		Annotations *struct {
			ProjectID string `json:"projectId"`
		} `json:"annotations"`
	}
	if err := json.Unmarshal(raw, &entry); err != nil {
		return nil, ""
	}
	var uris []string
	for _, w := range entry.Workspaces {
		if u := strings.TrimSpace(w.URI); u != "" {
			uris = append(uris, u)
		}
	}
	if entry.TrajectoryMetadata != nil {
		uris = append(uris, entry.TrajectoryMetadata.WorkspaceUris...)
	}
	uris = append(uris, entry.WorkspaceURIs...)
	pid := ""
	if entry.Annotations != nil && strings.TrimSpace(entry.Annotations.ProjectID) != "" {
		pid = strings.TrimSpace(entry.Annotations.ProjectID)
	} else if entry.TrajectoryMetadata != nil && strings.TrimSpace(entry.TrajectoryMetadata.ProjectID) != "" {
		pid = strings.TrimSpace(entry.TrajectoryMetadata.ProjectID)
	} else if strings.TrimSpace(entry.ProjectID) != "" {
		pid = strings.TrimSpace(entry.ProjectID)
	}
	if pid == "outside-of-project" {
		pid = ""
	}
	return normalizeUpstreamSlashWorkspaceURIs(uris), pid
}

func workspaceScopeFromSummariesBody(body []byte, cascadeID string) ([]string, string) {
	if len(body) == 0 || cascadeID == "" {
		return nil, ""
	}
	var parsed struct {
		Summaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Summaries) == 0 {
		return nil, ""
	}
	raw, ok := parsed.Summaries[cascadeID]
	if !ok {
		return nil, ""
	}
	return workspaceScopeFromSummaryRaw(raw)
}

func (p *Proxy) resolveWorkspaceScopeForCascade(ctx context.Context, cascadeID string, port int, token string, depth int) ([]string, string) {
	cid := strings.TrimSpace(cascadeID)
	if p == nil || cid == "" || depth > 1 {
		return nil, ""
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var uris []string
	var projectID string
	merge := func(foundURIs []string, foundPID string) {
		if len(uris) == 0 && len(foundURIs) > 0 {
			uris = foundURIs
		}
		if projectID == "" && foundPID != "" && foundPID != "outside-of-project" {
			projectID = foundPID
		}
	}

	// 1. Short-lived in-memory mapping recorded on StartCascade / CreateCascade (0ms, race-free).
	recPID, recURIs := p.lookupRecordedCascadeWorkspaceScope(cid)
	merge(recURIs, recPID)

	// 2. Cached trajectory in memory (0ms).
	if len(uris) == 0 && port > 0 {
		defaultTrajCache.trajCacheMu.RLock()
		if entry, ok := defaultTrajCache.trajCache[cid]; ok && entry != nil && entry.port == port && entry.data != nil {
			merge(normalizeUpstreamSlashWorkspaceURIs(entry.data.Trajectory.WorkspaceUris), "")
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}

	// 3. Cached summary entry in memory (summariesHub / allTrajectories, 0ms).
	if len(uris) == 0 {
		if raw, ok := p.lookupCachedSummaryRaw(cid); ok {
			sURIs, sPID := workspaceScopeFromSummaryRaw(raw)
			merge(sURIs, sPID)
		}
	}

	// 4. Local SQLite conversation summaries (fast local read, valid UUIDs only).
	if len(uris) == 0 && cascadeIDRe.MatchString(cid) {
		merge(normalizeUpstreamSlashWorkspaceURIs(lookupLocalCascadeWorkspaceURIs(ctx, cid)), "")
	}

	// 5. Shared GetAllCascadeTrajectories snapshot from upstream.
	if len(uris) == 0 && port > 0 {
		lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		if body, err := p.fetchAllTrajectoriesRaw(lookupCtx, port, token); err == nil {
			sURIs, sPID := workspaceScopeFromSummariesBody(body, cid)
			merge(sURIs, sPID)
		}
		cancel()
	}

	// 6. Side-question (/btw) fallback: inherit parent conversation's workspace scope.
	if len(uris) == 0 {
		if sideEntry, ok := defaultBtwTracker.getSide(cid); ok {
			parentID := strings.TrimSpace(sideEntry.ParentCascadeID)
			if parentID != "" && parentID != cid {
				pURIs, pPID := p.resolveWorkspaceScopeForCascade(ctx, parentID, port, token, depth+1)
				merge(pURIs, pPID)
			}
		}
	}

	// 7. Fallback to single-cascade GetCascadeTrajectory when summary didn't list workspaceUris yet.
	if len(uris) == 0 && port > 0 && cascadeIDRe.MatchString(cid) {
		lookupCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		if raw, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(lookupCtx, cid, port, token, 5*time.Second); err == nil && raw != nil {
			merge(normalizeUpstreamSlashWorkspaceURIs(raw.Trajectory.WorkspaceUris), "")
		}
		cancel()
	}

	return uris, projectID
}

func (p *Proxy) resolveSlashCommandScope(ctx context.Context, raw slashCommandScope, port int, token string, callerSupplied bool) slashCommandScope {
	if ctx == nil {
		ctx = context.Background()
	}
	resolved := slashCommandScope{
		CascadeID: strings.TrimSpace(raw.CascadeID),
		ProjectID: strings.TrimSpace(raw.ProjectID),
	}
	if resolved.ProjectID == "outside-of-project" {
		resolved.ProjectID = ""
	}

	if len(raw.WorkspaceURIs) > 0 {
		seen := make(map[string]struct{}, len(raw.WorkspaceURIs))
		for _, cand := range raw.WorkspaceURIs {
			var norm string
			if callerSupplied {
				norm = p.validateCallerSlashWorkspaceURI(ctx, cand)
			} else {
				norm = normalizeUpstreamSlashWorkspaceURI(cand)
			}
			if norm == "" {
				continue
			}
			if _, dup := seen[norm]; dup {
				continue
			}
			seen[norm] = struct{}{}
			resolved.WorkspaceURIs = append(resolved.WorkspaceURIs, norm)
		}
		sort.Strings(resolved.WorkspaceURIs)
	}

	if len(resolved.WorkspaceURIs) == 0 && resolved.CascadeID != "" {
		wsURIs, foundPID := p.resolveWorkspaceScopeForCascade(ctx, resolved.CascadeID, port, token, 0)
		if len(wsURIs) > 0 {
			resolved.WorkspaceURIs = wsURIs
		}
		if resolved.ProjectID == "" && foundPID != "" {
			resolved.ProjectID = foundPID
		}
	}

	if len(resolved.WorkspaceURIs) == 0 && resolved.ProjectID != "" {
		if projURIs := p.resolveWorkspaceURIsForProjectID(ctx, resolved.ProjectID); len(projURIs) > 0 {
			resolved.WorkspaceURIs = projURIs
		}
	}

	return resolved
}

func parseSlashScopeFromRequest(r *http.Request) (slashCommandScope, bool) {
	q := r.URL.Query()
	refresh := q.Get("refresh") == "1" || strings.EqualFold(q.Get("refresh"), "true")
	var scope slashCommandScope
	scope.CascadeID = firstNonEmptySlashStr(q.Get("cascadeId"), q.Get("cascade_id"))
	scope.ProjectID = firstNonEmptySlashStr(q.Get("projectId"), q.Get("project_id"))

	var wsList []string
	for _, key := range []string{"workspaceUris", "workspace_uris", "workspaceUri", "workspace_uri", "workspace", "uri"} {
		for _, v := range q[key] {
			if s := strings.TrimSpace(v); s != "" {
				wsList = append(wsList, s)
			}
		}
	}

	if r.Method == http.MethodPost && r.Body != nil {
		bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxSlashRequestBody+1))
		if err == nil && len(bodyBytes) > 0 && len(bodyBytes) <= maxSlashRequestBody {
			var bodyMap map[string]interface{}
			if json.Unmarshal(bodyBytes, &bodyMap) == nil && bodyMap != nil {
				if !refresh {
					if b, ok := bodyMap["refresh"].(bool); ok && b {
						refresh = true
					} else if s, ok := bodyMap["refresh"].(string); ok && (s == "1" || strings.EqualFold(s, "true")) {
						refresh = true
					}
				}
				if scope.CascadeID == "" {
					scope.CascadeID = firstNonEmptySlashStr(
						strFromMap(bodyMap, "cascadeId"),
						strFromMap(bodyMap, "cascade_id"),
					)
				}
				if scope.ProjectID == "" {
					scope.ProjectID = firstNonEmptySlashStr(
						strFromMap(bodyMap, "projectId"),
						strFromMap(bodyMap, "project_id"),
					)
				}
				for _, key := range []string{"workspaceUri", "workspace_uri", "workspace", "uri", "workspacePath"} {
					if s := strFromMap(bodyMap, key); s != "" {
						wsList = append(wsList, s)
					}
				}
				for _, key := range []string{"workspaceUris", "workspace_uris"} {
					if arr, ok := bodyMap[key].([]interface{}); ok {
						for _, item := range arr {
							if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
								wsList = append(wsList, strings.TrimSpace(s))
							}
						}
					}
				}
			}
		}
	}

	scope.WorkspaceURIs = wsList
	return scope, refresh
}

func firstNonEmptySlashStr(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func strFromMap(m map[string]interface{}, key string) string {
	if m == nil {
		return ""
	}
	if s, ok := m[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

// upstreamSlashCommand mirrors one GetSlashCommands entry.
type upstreamSlashCommand struct {
	Info        json.RawMessage `json:"info"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
}

// buildSlashCommandTables turns the raw upstream commands into the visible menu and the info lookup.
func buildSlashCommandTables(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage) {
	options, infoByName, _, _ := buildSlashCommandTablesFull(raw)
	return options, infoByName
}

func buildSlashCommandTablesWithSystem(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage) {
	options, infoByName, systemInfoByName, _ := buildSlashCommandTablesFull(raw)
	return options, infoByName, systemInfoByName
}

func buildSlashCommandTablesFull(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, map[string]bool) {
	infoByName := map[string]json.RawMessage{}
	systemInfoByName := map[string]json.RawMessage{}
	syntheticNames := map[string]bool{}
	var options []SlashCommandOption
	for _, c := range raw {
		var info struct {
			Name           string `json:"name"`
			Type           string `json:"type"`
			Icon           string `json:"icon"`
			DefinitionPath string `json:"definitionPath"`
		}
		if err := json.Unmarshal(c.Info, &info); err != nil || info.Name == "" {
			continue
		}
		if _, dup := infoByName[info.Name]; dup {
			continue
		}
		infoByName[info.Name] = c.Info
		if hiddenSlashCommands[info.Name] {
			continue
		}
		kind := "system"
		if strings.Contains(info.Type, "SKILL") {
			kind = "skill"
		} else {
			systemInfoByName[strings.ToLower(info.Name)] = c.Info
		}
		title := c.Title
		if title == "" {
			title = info.Name
		}
		options = append(options, SlashCommandOption{
			Name:           info.Name,
			Title:          title,
			Description:    c.Description,
			Icon:           info.Icon,
			Kind:           kind,
			DefinitionPath: strings.TrimSpace(info.DefinitionPath),
		})
	}

	// 注入移动端首选动态多智能体工作流 (/workflow) 与旁路提问 (/btw) 快捷入口
	hasWorkflow := false
	hasBtw := false
	for _, opt := range options {
		if opt.Name == "workflow" {
			hasWorkflow = true
		} else if opt.Name == "btw" {
			hasBtw = true
		}
	}
	if !hasWorkflow {
		options = append(options, SlashCommandOption{
			Name:        "workflow",
			Title:       "Workflow",
			Description: "Orchestrate a Python multi-agent workflow for parallel staged tasks",
			Icon:        "point.3.connected.trianglepath.dotted",
			Kind:        "system",
		})
		infoByName["workflow"] = json.RawMessage(`{"name":"workflow","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"point.3.connected.trianglepath.dotted"}`)
		syntheticNames["workflow"] = true
	}
	if !hasBtw {
		options = append(options, SlashCommandOption{
			Name:        "btw",
			Title:       "Side Question",
			Description: "Ask a quick side question from current context without interrupting the main chat",
			Icon:        "chat_add_on",
			Kind:        "system",
		})
		infoByName["btw"] = json.RawMessage(`{"name":"btw","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"chat_add_on"}`)
		syntheticNames["btw"] = true
	}

	// 系统命令在前，技能在后；组内按名称排序，菜单稳定
	sort.SliceStable(options, func(i, j int) bool {
		if options[i].Kind != options[j].Kind {
			return options[i].Kind == "system"
		}
		return options[i].Name < options[j].Name
	})
	return options, infoByName, systemInfoByName, syntheticNames
}

// fetchSlashCommands queries GetSlashCommands, which requires a model in the cascade config
// and accepts workspaceUris / cascadeId / projectId to discover workspace-local skills.
func (p *Proxy) fetchSlashCommands(ctx context.Context, port int, token string, scope slashCommandScope) ([]upstreamSlashCommand, error) {
	enum, name := "MODEL_PLACEHOLDER_M318", "gemini-3.8-flash-high"
	if snap, live := liveModels.snapshot(); live {
		if id := snap.Defaults["gemini"]; id != "" {
			if e := liveModels.enumForID(id); e != "" {
				enum, name = e, id
			}
		}
	}
	cfg := applyModelToCascadeConfig(nil, enum, name)
	payload := map[string]interface{}{"cascadeConfig": cfg}
	if len(scope.WorkspaceURIs) > 0 {
		payload["workspaceUris"] = scope.WorkspaceURIs
	}
	if scope.CascadeID != "" {
		payload["cascadeId"] = scope.CascadeID
	} else if scope.ProjectID != "" && scope.ProjectID != "outside-of-project" {
		payload["projectId"] = scope.ProjectID
	}
	body, _ := json.Marshal(payload)

	apiURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSlashCommands")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GetSlashCommands returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed struct {
		Commands []upstreamSlashCommand `json:"commands"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	return parsed.Commands, nil
}

// slashCommandsSnapshot returns the cached global menu and info table, refreshing when stale (or when force).
func (p *Proxy) slashCommandsSnapshot(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, error) {
	options, infoByName, _, _, err := p.slashCommandsSnapshotForScopeAll(ctx, slashCommandScope{}, force)
	return options, infoByName, err
}

func (p *Proxy) slashCommandsSnapshotFull(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, error) {
	options, infoByName, systemInfoByName, _, err := p.slashCommandsSnapshotForScopeAll(ctx, slashCommandScope{}, force)
	return options, infoByName, systemInfoByName, err
}

func (p *Proxy) slashCommandsSnapshotAll(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, map[string]bool, error) {
	return p.slashCommandsSnapshotForScopeAll(ctx, slashCommandScope{}, force)
}

func (p *Proxy) slashCommandsSnapshotForScopeAll(ctx context.Context, scope slashCommandScope, force bool) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, map[string]bool, error) {
	port, token := p.ActiveUpstream()
	scopeKey := scope.cacheKey(port)

	readCached := func() (slashCommandsSnapshotValue, bool, bool) {
		p.slashCache.mu.Lock()
		defer p.slashCache.mu.Unlock()
		if scopeKey == "" {
			val := slashCommandsSnapshotValue{
				options:          p.slashCache.options,
				infoByName:       p.slashCache.infoByName,
				systemInfoByName: p.slashCache.systemInfoByName,
				syntheticNames:   p.slashCache.syntheticNames,
			}
			return val, p.slashCache.infoByName != nil, p.slashCache.fresh()
		}
		if entry := p.slashCache.scoped[scopeKey]; entry != nil && entry.value.infoByName != nil {
			return entry.value, true, entry.fresh()
		}
		return slashCommandsSnapshotValue{}, false, false
	}

	cached, hasCached, isFresh := readCached()
	if !force && isFresh {
		return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil
	}
	if port == 0 {
		if hasCached {
			return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil // 上游暂时不可用：继续用旧缓存
		}
		return nil, nil, nil, nil, fmt.Errorf("no active Antigravity upstream")
	}

	// Never hold p.slashCache.mu across upstream HTTP I/O: coalesce concurrent refreshes via
	// flightGroup.doCtx so fresh readers never block behind a slow force refresh and cancelled
	// callers return promptly without aborting sibling waiters.
	flightKey := fmt.Sprintf("slash:%d", port)
	if scopeKey != "" {
		flightKey = "slash:" + scopeKey
	}
	val, err := p.slashCache.flights.doCtx(ctx, flightKey, func() (slashCommandsSnapshotValue, error) {
		fetchCtx, cancel := context.WithTimeout(context.Background(), slashCommandsTimeout)
		defer cancel()
		raw, fetchErr := p.fetchSlashCommands(fetchCtx, port, token, scope)
		if fetchErr != nil {
			return slashCommandsSnapshotValue{}, fetchErr
		}
		opts, infoByName, sysInfoByName, synNames := buildSlashCommandTablesFull(raw)
		next := slashCommandsSnapshotValue{
			options:          opts,
			infoByName:       infoByName,
			systemInfoByName: sysInfoByName,
			syntheticNames:   synNames,
		}
		now := time.Now()
		p.slashCache.mu.Lock()
		if scopeKey == "" {
			p.slashCache.options = next.options
			p.slashCache.infoByName = next.infoByName
			p.slashCache.systemInfoByName = next.systemInfoByName
			p.slashCache.syntheticNames = next.syntheticNames
			p.slashCache.fetchedAt = now
		} else {
			if p.slashCache.scoped == nil {
				p.slashCache.scoped = make(map[string]*slashScopedCacheEntry, 8)
			}
			if _, exists := p.slashCache.scoped[scopeKey]; !exists && len(p.slashCache.scoped) >= maxScopedSlashBuckets {
				var oldestKey string
				var oldestAt time.Time
				for k, entry := range p.slashCache.scoped {
					if oldestKey == "" || entry == nil || entry.fetchedAt.Before(oldestAt) {
						oldestKey = k
						if entry != nil {
							oldestAt = entry.fetchedAt
						}
					}
				}
				if oldestKey != "" {
					delete(p.slashCache.scoped, oldestKey)
				}
			}
			p.slashCache.scoped[scopeKey] = &slashScopedCacheEntry{
				fetchedAt: now,
				value:     next,
			}
		}
		p.slashCache.mu.Unlock()
		return next, nil
	})
	if err != nil {
		// If the caller's own context expired/cancelled, propagate that immediately.
		if ctx != nil && ctx.Err() != nil {
			return nil, nil, nil, nil, err
		}
		cached, hasCached, _ = readCached()
		if hasCached {
			slog.Warn("[Slash] refresh failed, serving cached commands", "err", err)
			return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil
		}
		return nil, nil, nil, nil, err
	}
	return val.options, val.infoByName, val.systemInfoByName, val.syntheticNames, nil
}

func localizeSlashCommandsForLang(options []SlashCommandOption, lang string) []SlashCommandOption {
	if len(options) == 0 {
		return []SlashCommandOption{}
	}
	l := i18n.ResolveLang(lang)
	out := make([]SlashCommandOption, len(options))
	copy(out, options)
	for i := range out {
		if out[i].Kind == "system" && out[i].DefinitionPath == "" {
			switch strings.ToLower(strings.TrimSpace(out[i].Name)) {
			case "workflow":
				out[i].Title = i18n.CatFor(l, "proxy.slash_commands.workflow")
				out[i].Description = i18n.CatFor(l, "proxy.slash_commands.orchestrate_a_python_multi_agent_wor")
			case "btw":
				out[i].Title = i18n.CatFor(l, "proxy.slash_commands.side_question")
				out[i].Description = i18n.CatFor(l, "proxy.slash_commands.ask_a_quick_side_question_from_curre")
			case "compact":
				out[i].Title = i18n.T20For(l, "压缩上下文", "壓縮上下文", out[i].Title, "コンテキスト圧縮", "Bağlamı Sıkıştır", "Nén ngữ cảnh", "컨텍스트 압축", "Compactar contexto", "Сжать контекст", "Compactar contexto", "Kontext komprimieren", "Compacter le contexte", "Padatkan konteks", "บีบอัดบริบท", "Compatta contesto", "Kompaktuj kontekst", "ضغط السياق", "Стиснути контекст", "דחיסת הקשר", "Padatkan konteks")
			case "plan":
				out[i].Title = i18n.T20For(l, "规划方案", "規劃方案", out[i].Title, "プラン作成", "Plan Oluştur", "Lập kế hoạch", "계획 수립", "Planejar", "Составить план", "Planificar", "Plan erstellen", "Planifier", "Buat rencana", "วางแผน", "Pianifica", "Zaplanuj", "وضع خطة", "Скласти план", "תכנון", "Rancang pelan")
			case "goal":
				out[i].Title = i18n.T20For(l, "持续目标", "持續目標", out[i].Title, "ゴール実行", "Hedef Yürüt", "Mục tiêu liên tục", "목표 실행", "Executar meta", "Выполнить цель", "Ejecutar objetivo", "Ziel verfolgen", "Exécuter l'objectif", "Jalankan target", "ดำเนินเป้าหมาย", "Obiettivo continuo", "Realizuj cel", "هدف مستمر", "Виконувати ціль", "מטרה מתמשכת", "Matlamat berterusan")
			case "boost":
				out[i].Title = i18n.T20For(l, "深度增强", "深度增強", out[i].Title, "ブースト", "Güçlendir", "Tăng cường sâu", "부스트", "Aprofundar", "Усилить", "Potenciar", "Vertiefen", "Renforcer", "Tingkatkan", "เพิ่มพลัง", "Potenzia", "Wzmocnij", "تعزيز عميق", "Підсилити", "חיזוק", "Tingkatkan")
			case "teamwork":
				out[i].Title = i18n.T20For(l, "团队协作", "團隊協作", out[i].Title, "チームワーク", "Ekip Çalışması", "Làm việc nhóm", "팀워크", "Trabalho em equipe", "Командная работа", "Trabajo en equipo", "Teamarbeit", "Travail d'équipe", "Kerja tim", "ทำงานเป็นทีม", "Lavoro di squadra", "Praca zespołowa", "العمل الجماعي", "Командна робота", "עבודת צוות", "Kerja berpasukan")
			case "grill-me":
				out[i].Title = i18n.T20For(l, "追问对齐", "追問對齊", out[i].Title, "要件ヒアリング", "Gereksinim Hizala", "Phỏng vấn làm rõ", "요구사항 정렬", "Alinhar requisitos", "Уточнить требования", "Alinear requisitos", "Anforderungen klären", "Affiner les besoins", "Selaraskan kebutuhan", "ซักถามให้ชัด", "Chiarisci requisiti", "Doprecyzuj wymagania", "مواءمة المتطلبات", "Уточнити вимоги", "חידוד דרישות", "Selaraskan keperluan")
			case "learn":
				out[i].Title = i18n.T20For(l, "沉淀经验", "沉澱經驗", out[i].Title, "学習ルール化", "Deneyimi Kaydet", "Lưu kinh nghiệm", "경험 학습", "Salvar aprendizado", "Сохранить опыт", "Guardar aprendizaje", "Erfahrung speichern", "Mémoriser", "Simpan pembelajaran", "บันทึกบทเรียน", "Salva esperienza", "Zapisz wnioski", "حفظ الخبرة", "Зберегти досвід", "שמירת לקחים", "Simpan pembelajaran")
			case "swarm":
				out[i].Title = i18n.T20For(l, "蜂群协作", "蜂群協作", out[i].Title, "スウォーム", "Sürü İş Birliği", "Cộng tác Swarm", "Swarm 협업", "Colaboração Swarm", "Работа в рое (Swarm)", "Colaboración Swarm", "Swarm-Zusammenarbeit", "Collaboration Swarm", "Kolaborasi Swarm", "การทำงานร่วมกันแบบ Swarm", "Collaborazione Swarm", "Współpraca Swarm", "تعاون Swarm", "Співпраця Swarm", "שיתוף פעולה Swarm", "Kolaborasi Swarm")
			case "browser":
				out[i].Title = i18n.CatFor(l, "proxy.slash_commands.browser_agent")
				out[i].Description = i18n.CatFor(l, "proxy.slash_commands.let_the_ai_operate_the_desktop_brows")
			}
		}
	}
	return out
}

// HandleSlashCommands handles GET/POST /gateway/slash-commands.
func (p *Proxy) HandleSlashCommands(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	rawScope, refresh := parseSlashScopeFromRequest(r)
	port, token := p.ActiveUpstream()
	resolvedScope := slashCommandScope{}
	if !rawScope.isEmpty() {
		resolvedScope = p.resolveSlashCommandScope(r.Context(), rawScope, port, token, true)
	}
	options, _, _, _, err := p.slashCommandsSnapshotForScopeAll(r.Context(), resolvedScope, refresh)
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "no active") {
			status = http.StatusServiceUnavailable
		}
		writeJSONError(w, err.Error(), status)
		return
	}
	localized := localizeSlashCommandsForLang(options, uiLang)
	if usage := cockpit.GetSlashCommandUsageStats(); len(usage) > 0 {
		for i := range localized {
			if cnt := usage[strings.ToLower(strings.TrimSpace(localized[i].Name))]; cnt > 0 {
				localized[i].UsageCount = cnt
			}
		}
	}
	data, _ := json.Marshal(SlashCommandsResponse{Commands: localized})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// handleGetAllSkillsProxy enriches GetAllSkills with workspaceUris when the caller supplies
// a cascadeId / projectId / workspaceUri hint via query or X-Mgy-* header (used by mobile
// MCP & Skills sheets opened inside a conversation so local workspace skills appear too).
func (p *Proxy) handleGetAllSkillsProxy(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string, port int, token string) {
	q := r.URL.Query()
	rawScope := slashCommandScope{
		CascadeID: firstNonEmptySlashStr(q.Get("cascadeId"), q.Get("cascade_id"), r.Header.Get("X-Mgy-Cascade-Id")),
		ProjectID: firstNonEmptySlashStr(q.Get("projectId"), q.Get("project_id")),
	}
	for _, key := range []string{"workspaceUris", "workspace_uris", "workspaceUri", "workspace_uri", "workspace", "uri"} {
		for _, v := range q[key] {
			if s := strings.TrimSpace(v); s != "" {
				rawScope.WorkspaceURIs = append(rawScope.WorkspaceURIs, s)
			}
		}
	}
	if hdrWS := strings.TrimSpace(r.Header.Get("X-Mgy-Workspace-Uri")); hdrWS != "" {
		rawScope.WorkspaceURIs = append(rawScope.WorkspaceURIs, hdrWS)
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.Header = make(http.Header, len(r.Header))
	copyHeadersCloned(fwdReq.Header, r.Header)
	fwdReq.Header.Del("X-Mgy-Cascade-Id")
	fwdReq.Header.Del("X-Mgy-Workspace-Uri")
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.URL.RawQuery = ""

	if rawScope.isEmpty() {
		rp.ServeHTTP(w, fwdReq)
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxSlashRequestBody+1))
	if err != nil {
		writeJSONError(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	if len(bodyBytes) > maxSlashRequestBody {
		fwdReq.Body = io.NopCloser(io.MultiReader(bytes.NewReader(bodyBytes), r.Body))
		rp.ServeHTTP(w, fwdReq)
		return
	}
	bodyMap := map[string]interface{}{}
	if len(bytes.TrimSpace(bodyBytes)) > 0 {
		if json.Unmarshal(bodyBytes, &bodyMap) != nil || bodyMap == nil {
			fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			fwdReq.ContentLength = int64(len(bodyBytes))
			rp.ServeHTTP(w, fwdReq)
			return
		}
	}
	existingWS, _ := bodyMap["workspaceUris"].([]interface{})
	if len(existingWS) == 0 {
		resolved := p.resolveSlashCommandScope(r.Context(), rawScope, port, token, true)
		if len(resolved.WorkspaceURIs) > 0 {
			bodyMap["workspaceUris"] = resolved.WorkspaceURIs
		}
	}
	if encoded, mErr := json.Marshal(bodyMap); mErr == nil {
		bodyBytes = encoded
	}
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(bodyBytes)), nil
	}
	fwdReq.ContentLength = int64(len(bodyBytes))
	fwdReq.Header.Set("Content-Length", fmt.Sprintf("%d", len(bodyBytes)))
	rp.ServeHTTP(w, fwdReq)
}

// extractSlashCommandItem inspects an items[] element for either camelCase ("slashCommand")
// or proto3 snake_case ("slash_command") slash-command payloads.
func extractSlashCommandItem(itemMap map[string]interface{}) (name string, inner map[string]interface{}, slash map[string]interface{}, isSlash bool, malformed bool) {
	inner, _ = itemMap["item"].(map[string]interface{})
	if inner == nil {
		return "", nil, nil, false, false
	}
	rawCamel, hasCamel := inner["slashCommand"]
	rawSnake, hasSnake := inner["slash_command"]
	if !hasCamel && !hasSnake {
		return "", inner, nil, false, false
	}
	if hasCamel && hasSnake {
		return "", inner, nil, true, true
	}
	raw := rawCamel
	if !hasCamel {
		raw = rawSnake
	}
	slash, ok := raw.(map[string]interface{})
	if !ok || slash == nil {
		return "", inner, nil, true, true
	}
	info, _ := slash["info"].(map[string]interface{})
	name, _ = info["name"].(string)
	return strings.TrimSpace(name), inner, slash, true, false
}

// slashCommandName extracts the command name from an items[] element, if it is a slash-command item.
func slashCommandName(itemMap map[string]interface{}) (name string, slash map[string]interface{}, ok bool) {
	name, _, slash, isSlash, _ := extractSlashCommandItem(itemMap)
	return name, slash, isSlash
}

// extractLeadingSlashCommand parses a leading "/<cmd>" token from plain user text.
// Only strict ASCII command tokens ([a-zA-Z0-9_-]+) followed by whitespace or end-of-string
// match, so Unix file paths (e.g. "/Users/foo") and mid-sentence mentions never match.
func extractLeadingSlashCommand(text string) (name string, rest string, ok bool) {
	trimmedLeft := strings.TrimLeft(text, " \t")
	if !strings.HasPrefix(trimmedLeft, "/") {
		return "", "", false
	}
	afterSlash := trimmedLeft[1:]
	if afterSlash == "" {
		return "", "", false
	}
	end := strings.IndexAny(afterSlash, " \t\n\r")
	var cand string
	if end == -1 {
		cand = afterSlash
		rest = ""
	} else {
		cand = afterSlash[:end]
		rest = afterSlash[end:]
	}
	if cand == "" {
		return "", "", false
	}
	for i := 0; i < len(cand); i++ {
		c := cand[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '-' && c != '_' {
			return "", "", false
		}
	}
	return strings.ToLower(cand), rest, true
}

// expandSlashCommands replaces every slash-command item's info with the authoritative one.
// When no structured slash-command item is present, it also upgrades plain-text messages
// starting with a known upstream system command (e.g. "/compact", "/plan ...") so older
// clients and manually typed system commands trigger native upstream behavior.
func (p *Proxy) expandSlashCommands(ctx context.Context, rawMap map[string]interface{}) (bool, error) {
	return p.expandSlashCommandsForLang(ctx, rawMap, i18n.GetLang())
}

func (p *Proxy) expandSlashCommandsForLang(ctx context.Context, rawMap map[string]interface{}, uiLang string) (bool, error) {
	return p.expandSlashCommandsForScopeAndLang(ctx, rawMap, slashCommandScope{}, uiLang)
}

func (p *Proxy) expandSlashCommandsForScopeAndLang(ctx context.Context, rawMap map[string]interface{}, explicitScope slashCommandScope, uiLang string) (bool, error) {
	uiLang = i18n.ResolveLang(uiLang)
	items, _ := rawMap["items"].([]interface{})
	hasSlash := false
	for _, it := range items {
		if m, ok := it.(map[string]interface{}); ok {
			if _, _, isSlash := slashCommandName(m); isSlash {
				hasSlash = true
				break
			}
		}
	}
	if !hasSlash {
		return p.upgradeLeadingPlainTextSystemSlash(ctx, rawMap, items)
	}

	rawScope := explicitScope
	callerSuppliedWS := false
	if strings.TrimSpace(rawScope.CascadeID) == "" {
		rawScope.CascadeID = firstNonEmptySlashStr(
			strFromMap(rawMap, "cascadeId"),
			strFromMap(rawMap, "cascade_id"),
		)
	}
	if strings.TrimSpace(rawScope.ProjectID) == "" {
		rawScope.ProjectID = firstNonEmptySlashStr(
			strFromMap(rawMap, "projectId"),
			strFromMap(rawMap, "project_id"),
		)
	}
	if len(rawScope.WorkspaceURIs) == 0 {
		for _, key := range []string{"workspaceUri", "workspace_uri", "workspace", "uri"} {
			if s := strFromMap(rawMap, key); s != "" {
				rawScope.WorkspaceURIs = append(rawScope.WorkspaceURIs, s)
				callerSuppliedWS = true
			}
		}
		if arr, ok := rawMap["workspaceUris"].([]interface{}); ok {
			for _, item := range arr {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					rawScope.WorkspaceURIs = append(rawScope.WorkspaceURIs, strings.TrimSpace(s))
					callerSuppliedWS = true
				}
			}
		}
	}
	port, token := p.ActiveUpstream()
	resolvedScope := slashCommandScope{}
	if !rawScope.isEmpty() {
		resolvedScope = p.resolveSlashCommandScope(ctx, rawScope, port, token, callerSuppliedWS)
	}

	_, infoByName, _, syntheticNames, err := p.slashCommandsSnapshotForScopeAll(ctx, resolvedScope, false)
	if err != nil {
		return false, fmt.Errorf("%s: %w", i18n.CatFor(uiLang, "proxy.slash_commands.slash_commands_unavailable"), err)
	}
	refreshed := false
	for idx, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		name, inner, slash, isSlash, malformed := extractSlashCommandItem(m)
		if !isSlash {
			continue
		}
		if malformed {
			return false, fmt.Errorf("invalid_argument: malformed slash command item")
		}
		if name == "" {
			return false, fmt.Errorf("invalid_argument: slash command name is required")
		}
		lowerName := strings.ToLower(name)
		// Gateway-synthesized menu shortcuts (/btw, /workflow) do not exist in upstream GetSlashCommands:
		// - /btw creates a side-question branch and must go through /gateway/btw/start, never SendUserCascadeMessage.
		// - /workflow is a UI template shortcut; downgrade to plain text "/workflow" so LS never rejects it.
		if syntheticNames[name] || syntheticNames[lowerName] {
			switch lowerName {
			case "btw":
				return false, fmt.Errorf("invalid_argument: %s", i18n.CatFor(uiLang, "proxy.slash_commands.btw_is_a_side_question_command_and_m"))
			case "workflow":
				items[idx] = map[string]interface{}{"text": "/workflow"}
				cockpit.RecordSlashCommandUsage("workflow")
				continue
			}
		}
		info, known := infoByName[name]
		if !known && !refreshed {
			// 刚装的技能：强制刷新一次再判断
			refreshed = true
			if _, fresh, _, freshSyn, rerr := p.slashCommandsSnapshotForScopeAll(ctx, resolvedScope, true); rerr == nil {
				infoByName = fresh
				syntheticNames = freshSyn
				if syntheticNames[name] || syntheticNames[lowerName] {
					if lowerName == "btw" {
						return false, fmt.Errorf("invalid_argument: %s", i18n.CatFor(uiLang, "proxy.slash_commands.btw_is_a_side_question_command_and_m"))
					}
					if lowerName == "workflow" {
						items[idx] = map[string]interface{}{"text": "/workflow"}
						cockpit.RecordSlashCommandUsage("workflow")
						continue
					}
				}
				info, known = infoByName[name]
			}
		}
		if !known {
			return false, fmt.Errorf("invalid_argument: unknown slash command: %s", name)
		}
		var decoded interface{}
		if err := json.Unmarshal(info, &decoded); err != nil {
			return false, err
		}
		slash["info"] = decoded
		inner["slashCommand"] = slash
		delete(inner, "slash_command")
		cockpit.RecordSlashCommandUsage(name)
	}
	rawMap["items"] = items
	return true, nil
}

// upgradeLeadingPlainTextSystemSlash upgrades a leading plain-text "/<system-cmd>"
// (such as "/compact" from older clients or manually typed "/plan ...") into a structured
// slashCommand item. Unknown commands, skills, paths, and upstream errors silently fall
// back to leaving the original plain text untouched.
func (p *Proxy) upgradeLeadingPlainTextSystemSlash(ctx context.Context, rawMap map[string]interface{}, items []interface{}) (bool, error) {
	if len(items) == 0 {
		return false, nil
	}
	textIdx := 0
	for textIdx < len(items) {
		if isTextBlockScopeItem(items[textIdx]) {
			textIdx++
			continue
		}
		if m, ok := items[textIdx].(map[string]interface{}); ok {
			if t, ok := m["text"].(string); ok && strings.TrimSpace(t) == "" {
				textIdx++
				continue
			}
		}
		break
	}
	if textIdx >= len(items) {
		return false, nil
	}
	firstMap, ok := items[textIdx].(map[string]interface{})
	if !ok {
		return false, nil
	}
	firstText, ok := firstMap["text"].(string)
	if !ok {
		return false, nil
	}
	cand, rest, matched := extractLeadingSlashCommand(firstText)
	if !matched {
		return false, nil
	}

	_, _, systemInfoByName, err := p.slashCommandsSnapshotFull(ctx, false)
	if err != nil || len(systemInfoByName) == 0 {
		return false, nil
	}
	info, known := systemInfoByName[cand]
	if !known {
		return false, nil
	}
	var decoded interface{}
	if err := json.Unmarshal(info, &decoded); err != nil {
		return false, nil
	}

	upgraded := make([]interface{}, 0, len(items)+1)
	upgraded = append(upgraded, map[string]interface{}{
		"item": map[string]interface{}{
			"slashCommand": map[string]interface{}{
				"info": decoded,
			},
		},
	})
	if textIdx > 0 {
		upgraded = append(upgraded, items[:textIdx]...)
	}
	if strings.TrimSpace(rest) != "" {
		prefix := ""
		if textIdx > 0 && !strings.HasPrefix(rest, " ") && !strings.HasPrefix(rest, "\n") {
			prefix = " "
		}
		upgraded = append(upgraded, map[string]interface{}{
			"text": prefix + rest,
		})
	}
	if textIdx+1 < len(items) {
		upgraded = append(upgraded, items[textIdx+1:]...)
	}
	rawMap["items"] = upgraded
	cockpit.RecordSlashCommandUsage(cand)
	slog.Info("[Slash] Upgraded leading plain-text system command", "command", cand)
	return true, nil
}
