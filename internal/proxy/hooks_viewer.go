package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const hooksViewerMaxFileBytes = 512 * 1024

var (
	workspaceHooksSubdirs = []string{".agents", ".agent", "_agents", "_agent"}
	flatHookEvents        = []string{"SessionStart", "PreInvocation", "PostInvocation", "Stop"}
	groupedHookEvents     = []string{"PreToolUse", "PostToolUse"}

	errHookSymlink  = errors.New("refusing symlink in hooks.json path")
	errHookTooLarge = errors.New("hooks.json exceeds 512 KiB size limit")
	errHookNotReg   = errors.New("hooks.json is not a regular file")

	// Credential redaction patterns aligned with internal/notifier/sanitize.go
	// (defined locally because internal/notifier imports internal/proxy).
	hookPemFullRE      = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	hookPemHeaderRE    = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----(?:[\r\n]+[A-Za-z0-9+/=]{16,}|[ \t]+[A-Za-z0-9+/=]{16,})*`)
	hookURLUserInfoRE  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]+:)[^@\s/]+(@)`)
	hookAuthSchemeRE   = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{6,}`)
	hookYa29TokenRE    = regexp.MustCompile(`\bya29\.[A-Za-z0-9._-]+`)
	hookGoogleRefRE    = regexp.MustCompile(`1//[A-Za-z0-9_-]{6,}`)
	hookJWTTokenRE     = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]+`)
	hookSkTokenRE      = regexp.MustCompile(`\b(?:sk|rk|pk)-[A-Za-z0-9_-]{8,}`)
	hookStripeKeyRE    = regexp.MustCompile(`\b(sk_live_|sk_test_|pk_live_|pk_test_|rk_live_|rk_test_)[A-Za-z0-9_-]{8,}`)
	hookGoogleAPIKeyRE = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{16,}`)
	hookGhPatRE        = regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{12,}`)
	hookGhTokenRE      = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9_]{12,}`)
	hookAWSAccessRE    = regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)
	hookSlackTokenRE   = regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`)
	hookKVAssignRE     = regexp.MustCompile(`(?i)((?:['"]?)\b(?:[a-z0-9_.-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key|private[-_]?key|access[-_]?key|auth[-_]?key)|key)(?:['"]?)\s*=\s*)(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"&,;)}\]]+)`)
	hookKVColonRE      = regexp.MustCompile(`(?i)((?:['"]?)\b[a-z0-9_.-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key|private[-_]?key|access[-_]?key|auth[-_]?key)(?:['"]?)\s*:\s*)(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"&,;)}\]]+)`)
	hookCLISecretRE    = regexp.MustCompile(`(?i)((?:^|\s)--?(?:[a-z0-9_-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key)|pass|key)\b(?:\s*=\s*|\s+))(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"]+)`)
)

// HookHandlerSummary is a sanitized, read-only summary of a single command handler inside hooks.json.
type HookHandlerSummary struct {
	Event          string `json:"event"`
	Matcher        string `json:"matcher,omitempty"`
	Type           string `json:"type"`
	CommandPreview string `json:"commandPreview"`
	TimeoutSec     int    `json:"timeoutSec,omitempty"`
}

// HookEntrySummary summarizes one named lifecycle hook in global, workspace-root, or
// installed Agent Plugins 1.1.0 hooks.json (plugin hooks are strictly read-only).
type HookEntrySummary struct {
	Name       string               `json:"name"`
	Scope      string               `json:"scope"`                // "global", "workspace", or "plugin"
	SourceDir  string               `json:"sourceDir,omitempty"`  // e.g. ".agents" for workspace hooks
	PluginName string               `json:"pluginName,omitempty"` // populated for Agent Plugins 1.1.0 hooks
	FilePath   string               `json:"filePath"`
	Enabled    bool                 `json:"enabled"`
	Managed    bool                 `json:"managed,omitempty"`
	ReadOnly   bool                 `json:"readOnly,omitempty"` // true for plugin-bundled hooks
	FailMode   string               `json:"failMode,omitempty"` // "fail_open" (2.39.0+ user/workspace PreToolUse) | "fail_closed"
	Events     []string             `json:"events"`
	Handlers   []HookHandlerSummary `json:"handlers"`
}

// HookWarning reports a non-fatal issue encountered while inspecting a hooks.json file
// (for example, invalid JSON, oversized file, or a rejected symlink).
type HookWarning struct {
	Scope     string `json:"scope"`
	SourceDir string `json:"sourceDir,omitempty"`
	FilePath  string `json:"filePath"`
	Code      string `json:"code"` // "symlink_rejected", "too_large", "invalid_json", "not_regular", "read_error"
	Message   string `json:"message"`
}

// HooksListResponse is returned by GET /gateway/hooks and POST /gateway/hooks/toggle.
// It inspects global (~/.gemini/config/hooks.json) and workspace-root ({.agents,.agent,_agents,_agent}/hooks.json)
// files only; plugin-bundled hooks are not included.
type HooksListResponse struct {
	GlobalPath    string             `json:"globalPath"`
	WorkspacePath string             `json:"workspacePath,omitempty"`
	Hooks         []HookEntrySummary `json:"hooks"`
	Warnings      []HookWarning      `json:"warnings,omitempty"`
}

type hookToggleRequest struct {
	Scope         string `json:"scope"`
	WorkspacePath string `json:"workspacePath,omitempty"`
	WorkspaceURI  string `json:"workspaceUri,omitempty"`
	SourceDir     string `json:"sourceDir,omitempty"`
	Name          string `json:"name"`
	Enabled       *bool  `json:"enabled"`
}

func isAllowedWorkspaceHookSubdir(dir string) bool {
	for _, candidate := range workspaceHooksSubdirs {
		if dir == candidate {
			return true
		}
	}
	return false
}

func sameHookFilePath(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if ca == "" || cb == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// pathHasRelativeSubpath reports whether target sits inside anchor without escaping via "..".
func pathHasRelativeSubpath(anchor, target string) (string, bool) {
	ca := filepath.Clean(strings.TrimSpace(anchor))
	ct := filepath.Clean(strings.TrimSpace(target))
	if ca == "" || ct == "" {
		return "", false
	}
	rel, err := filepath.Rel(ca, ct)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// ensureNoSymlinkBelowAnchor checks every existing path component strictly below anchor
// (both intermediate directories and the leaf file) and rejects symlinks. Checking strictly
// below anchor avoids false positives on OS-level root aliases such as macOS /var -> /private/var.
func ensureNoSymlinkBelowAnchor(anchor, target string) error {
	rel, ok := pathHasRelativeSubpath(anchor, target)
	if !ok {
		if isSymlinkPath(target) || isSymlinkPath(filepath.Dir(target)) {
			return errHookSymlink
		}
		return nil
	}
	cur := filepath.Clean(anchor)
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				// Remaining components do not exist yet (e.g. before MkdirAll).
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return errHookSymlink
		}
	}
	return nil
}

func resolveGlobalHooksAnchor(target string) string {
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" {
		if _, ok := pathHasRelativeSubpath(home, target); ok {
			return home
		}
		if realHome, rErr := filepath.EvalSymlinks(home); rErr == nil && realHome != "" {
			if _, ok := pathHasRelativeSubpath(realHome, target); ok {
				return realHome
			}
		}
	}
	tmp := os.TempDir()
	if strings.TrimSpace(tmp) != "" {
		if _, ok := pathHasRelativeSubpath(tmp, target); ok {
			return tmp
		}
		if realTmp, rErr := filepath.EvalSymlinks(tmp); rErr == nil && realTmp != "" {
			if _, ok := pathHasRelativeSubpath(realTmp, target); ok {
				return realTmp
			}
		}
	}
	return ""
}

func ensureNoSymlinkInGlobalHooksPath(target string) error {
	if strings.TrimSpace(target) == "" || !isSafeAbsoluteHookPath(target) {
		return errors.New("invalid global hooks.json path")
	}
	anchor := resolveGlobalHooksAnchor(target)
	if anchor != "" {
		return ensureNoSymlinkBelowAnchor(anchor, target)
	}
	// Fallback for explicit MGY_HOOKS_CONFIG_PATH outside HOME and TempDir:
	// verify every existing ancestor up to filesystem root is non-symlinked.
	cur := filepath.Clean(target)
	for {
		if isSymlinkPath(cur) {
			return errHookSymlink
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return nil
}

func makeHooksFinalPathValidator(expectedAnchor, target string) func(string) bool {
	if expectedAnchor != "" {
		if rel, ok := pathHasRelativeSubpath(expectedAnchor, target); ok {
			if realAnchor, err := filepath.EvalSymlinks(expectedAnchor); err == nil && realAnchor != "" {
				expected := filepath.Join(realAnchor, rel)
				return func(finalPath string) bool {
					return sameHookFilePath(finalPath, expected) && isResolvedPathWithinRoots(finalPath, []string{realAnchor})
				}
			}
		}
	}
	parent := filepath.Dir(target)
	base := filepath.Base(target)
	if realParent, err := filepath.EvalSymlinks(parent); err == nil && realParent != "" {
		expected := filepath.Join(realParent, base)
		return func(finalPath string) bool {
			return sameHookFilePath(finalPath, expected)
		}
	}
	return func(finalPath string) bool {
		return sameHookFilePath(finalPath, target)
	}
}

func readHooksRawBytes(anchor, target string) ([]byte, error) {
	if strings.TrimSpace(target) == "" {
		return nil, os.ErrNotExist
	}
	if anchor == "" {
		if err := ensureNoSymlinkInGlobalHooksPath(target); err != nil {
			return nil, err
		}
	} else {
		if err := ensureNoSymlinkBelowAnchor(anchor, target); err != nil {
			return nil, err
		}
	}

	validator := makeHooksFinalPathValidator(anchor, target)
	f, err := openRegularNoFollowWithValidator(target, validator)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		if isSymlinkPath(target) {
			return nil, errHookSymlink
		}
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errHookNotReg
	}
	if fi.Size() > hooksViewerMaxFileBytes {
		return nil, errHookTooLarge
	}
	if fi.Size() == 0 {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, hooksViewerMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > hooksViewerMaxFileBytes {
		return nil, errHookTooLarge
	}
	return raw, nil
}

func readGlobalHooksRawBytes(globalPath string) ([]byte, error) {
	return readHooksRawBytes(resolveGlobalHooksAnchor(globalPath), globalPath)
}

func readHooksJSONFile(anchor, path string) (map[string]json.RawMessage, error) {
	raw, err := readHooksRawBytes(anchor, path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("hooks.json root must be a JSON object")
	}
	return root, nil
}

type rawHookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type rawHookMatcherGroup struct {
	Matcher string           `json:"matcher"`
	Hooks   []rawHookHandler `json:"hooks"`
}

func truncateHookCommandHead(s string, maxRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

// marshalHooksJSON encodes v to JSON without HTML-escaping shell operators (<, >, &),
// keeping git-tracked workspace hooks.json files readable and diff-friendly.
func marshalHooksJSON(v any, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sanitizeHookCommandPreview redacts credentials in hook shell commands (aligned with
// internal/notifier/sanitize.go, covering Bearer/Basic, URL userinfo, space-separated CLI flags,
// PEM blocks, JWTs, OAuth/provider tokens, and key=val / key:val assignments).
func sanitizeHookCommandPreview(cmd string) string {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "PRIVATE KEY") {
		s = hookPemFullRE.ReplaceAllString(s, "[PRIVATE KEY REDACTED]")
		s = hookPemHeaderRE.ReplaceAllString(s, "[PRIVATE KEY REDACTED]")
	}
	s = hookURLUserInfoRE.ReplaceAllString(s, "${1}[REDACTED]${2}")
	s = hookAuthSchemeRE.ReplaceAllString(s, "$1 [REDACTED]")
	s = hookYa29TokenRE.ReplaceAllString(s, "ya29.[REDACTED]")
	s = hookGoogleRefRE.ReplaceAllString(s, "1//[REDACTED]")
	s = hookJWTTokenRE.ReplaceAllString(s, "eyJ[REDACTED]")
	s = hookSkTokenRE.ReplaceAllString(s, "sk-[REDACTED]")
	s = hookStripeKeyRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookGoogleAPIKeyRE.ReplaceAllString(s, "AIza[REDACTED]")
	s = hookGhPatRE.ReplaceAllString(s, "github_pat_[REDACTED]")
	s = hookGhTokenRE.ReplaceAllString(s, "gh_[REDACTED]")
	s = hookAWSAccessRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookSlackTokenRE.ReplaceAllString(s, "xox-[REDACTED]")
	s = hookKVAssignRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookKVColonRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookCLISecretRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = redactRehydrateText(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return truncateHookCommandHead(strings.TrimSpace(s), 240)
}

func classifyHookWarningForLang(lang, scope, sourceDir, filePath string, err error) HookWarning {
	w := HookWarning{
		Scope:     scope,
		SourceDir: sourceDir,
		FilePath:  filePath,
	}
	switch {
	case errors.Is(err, errHookSymlink) || errors.Is(err, os.ErrPermission):
		w.Code = "symlink_rejected"
		w.Message = i18n.CatFor(lang, "proxy.hooks_viewer.rejected_symlinked_or_restricted_hoo")
	case errors.Is(err, errHookTooLarge):
		w.Code = "too_large"
		w.Message = i18n.CatKVFor(lang, "proxy.hooks_viewer.skipped_hooks_json_exceeding_p1_kib", "p1", hooksViewerMaxFileBytes/1024)
	case errors.Is(err, errHookNotReg):
		w.Code = "not_regular"
		w.Message = i18n.CatFor(lang, "proxy.hooks_viewer.skipped_non_regular_hooks_json_entry")
	default:
		var synErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &synErr) || errors.As(err, &typeErr) || strings.Contains(err.Error(), "JSON object") {
			w.Code = "invalid_json"
			w.Message = i18n.CatKVFor(lang, "proxy.hooks_viewer.failed_to_parse_hooks_json_p1", "p1", err.Error())
		} else {
			w.Code = "read_error"
			w.Message = i18n.CatFor(lang, "proxy.hooks_viewer.failed_to_read_hooks_json")
		}
	}
	return w
}

func parseHooksFromFileForLang(anchor, filePath, scope, sourceDir, lang string) ([]HookEntrySummary, *HookWarning) {
	root, err := readHooksJSONFile(anchor, filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		warn := classifyHookWarningForLang(lang, scope, sourceDir, filePath, err)
		return nil, &warn
	}
	if len(root) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(root))
	for k := range root {
		names = append(names, k)
	}
	sort.Strings(names)

	out := make([]HookEntrySummary, 0, len(names))
	for _, name := range names {
		var obj map[string]json.RawMessage
		if json.Unmarshal(root[name], &obj) != nil || obj == nil {
			continue
		}
		enabled := true
		if rawEnabled, ok := obj["enabled"]; ok {
			var b bool
			if json.Unmarshal(rawEnabled, &b) == nil {
				enabled = b
			}
		}

		events := make([]string, 0, 4)
		handlers := make([]HookHandlerSummary, 0, 4)
		for _, ev := range flatHookEvents {
			rawEv, ok := obj[ev]
			if !ok {
				continue
			}
			var list []rawHookHandler
			if json.Unmarshal(rawEv, &list) != nil || len(list) == 0 {
				continue
			}
			events = append(events, ev)
			for _, h := range list {
				ht := strings.TrimSpace(h.Type)
				if ht == "" {
					ht = "command"
				}
				handlers = append(handlers, HookHandlerSummary{
					Event:          ev,
					Type:           ht,
					CommandPreview: sanitizeHookCommandPreview(h.Command),
					TimeoutSec:     h.Timeout,
				})
			}
		}
		for _, ev := range groupedHookEvents {
			rawEv, ok := obj[ev]
			if !ok {
				continue
			}
			var groups []rawHookMatcherGroup
			if json.Unmarshal(rawEv, &groups) != nil || len(groups) == 0 {
				continue
			}
			addedEvent := false
			for _, g := range groups {
				for _, h := range g.Hooks {
					if !addedEvent {
						events = append(events, ev)
						addedEvent = true
					}
					ht := strings.TrimSpace(h.Type)
					if ht == "" {
						ht = "command"
					}
					handlers = append(handlers, HookHandlerSummary{
						Event:          ev,
						Matcher:        strings.TrimSpace(g.Matcher),
						Type:           ht,
						CommandPreview: sanitizeHookCommandPreview(h.Command),
						TimeoutSec:     h.Timeout,
					})
				}
			}
		}

		hasPreTool := false
		for _, ev := range events {
			if ev == "PreToolUse" {
				hasPreTool = true
				break
			}
		}
		failMode := ""
		if hasPreTool && (scope == "global" || scope == "workspace") {
			// Antigravity 2.39.0: user and workspace PreToolUse hooks fail open on execution errors;
			// safety gates must exit 0 with {"decision": "deny"}.
			failMode = "fail_open"
		}

		out = append(out, HookEntrySummary{
			Name:      name,
			Scope:     scope,
			SourceDir: sourceDir,
			PluginName: func() string {
				if scope == "plugin" {
					return sourceDir
				}
				return ""
			}(),
			FilePath: filePath,
			Enabled:  enabled,
			Managed:  strings.HasPrefix(name, "mgy-"),
			ReadOnly: scope == "plugin",
			FailMode: failMode,
			Events:   events,
			Handlers: handlers,
		})
	}
	return out, nil
}

func collectLifecycleHooks(workspacePath string) HooksListResponse {
	return collectLifecycleHooksForLang(workspacePath, i18n.LangEn)
}

func collectLifecycleHooksForLang(workspacePath, lang string) HooksListResponse {
	globalPath, _ := hooksConfigPath()
	resp := HooksListResponse{
		GlobalPath:    globalPath,
		WorkspacePath: workspacePath,
		Hooks:         []HookEntrySummary{},
	}
	if globalPath != "" {
		entries, warn := parseHooksFromFileForLang(resolveGlobalHooksAnchor(globalPath), globalPath, "global", "", lang)
		resp.Hooks = append(resp.Hooks, entries...)
		if warn != nil {
			resp.Warnings = append(resp.Warnings, *warn)
		}
	}
	if workspacePath != "" {
		for _, sub := range workspaceHooksSubdirs {
			candidate := filepath.Join(workspacePath, sub, "hooks.json")
			entries, warn := parseHooksFromFileForLang(workspacePath, candidate, "workspace", sub, lang)
			resp.Hooks = append(resp.Hooks, entries...)
			if warn != nil {
				resp.Warnings = append(resp.Warnings, *warn)
			}
		}
	}
	// Antigravity 2.39.0 Agent Plugins 1.1.0: safely surface read-only plugin-bundled hooks.json.
	if globalPath != "" {
		pluginsDir := filepath.Join(filepath.Dir(globalPath), "plugins")
		if dirEntries, err := os.ReadDir(pluginsDir); err == nil {
			anchor := resolveGlobalHooksAnchor(pluginsDir)
			for _, de := range dirEntries {
				if !de.IsDir() || strings.HasPrefix(de.Name(), ".") {
					continue
				}
				candidate := filepath.Join(pluginsDir, de.Name(), "hooks.json")
				entries, warn := parseHooksFromFileForLang(anchor, candidate, "plugin", de.Name(), lang)
				resp.Hooks = append(resp.Hooks, entries...)
				if warn != nil {
					resp.Warnings = append(resp.Warnings, *warn)
				}
			}
		}
	}
	return resp
}

// toggleExistingHookEnabled flips ONLY the boolean "enabled" field on an existing hook entry.
// Mutations are serialized behind hooksJSONMu (shared with SyncPostCompactRehydrateHook) and
// written via writeFileAtomicSync (CreateTemp + 0600 + fsync + rename). Creating hooks or mutating
// any command/matcher fields is strictly disallowed.
func toggleExistingHookEnabled(anchor, filePath, hookName string, enabled bool) error {
	hookName = strings.TrimSpace(hookName)
	if hookName == "" {
		return errors.New("hook name is required")
	}

	hooksJSONMu.Lock()
	defer hooksJSONMu.Unlock()

	root, err := readHooksJSONFile(anchor, filePath)
	if err != nil {
		return err
	}
	entryRaw, exists := root[hookName]
	if !exists {
		return os.ErrNotExist
	}
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(entryRaw, &entry); err != nil || entry == nil {
		return errors.New("target hook entry is not a JSON object")
	}
	enabledRaw, _ := json.Marshal(enabled)
	entry["enabled"] = enabledRaw
	updatedEntry, err := marshalHooksJSON(entry, "")
	if err != nil {
		return err
	}
	root[hookName] = json.RawMessage(bytes.TrimSpace(updatedEntry))

	encoded, err := marshalHooksJSON(root, "  ")
	if err != nil {
		return err
	}

	// Re-verify no symlink was introduced between read and atomic rename.
	if anchor == "" {
		if err := ensureNoSymlinkInGlobalHooksPath(filePath); err != nil {
			return err
		}
	} else if err := ensureNoSymlinkBelowAnchor(anchor, filePath); err != nil {
		return err
	}
	return writeFileAtomicSync(filePath, encoded, 0o600)
}

// HandleLifecycleHooks serves read-only inspection (`GET /gateway/hooks`) and boolean enable/disable
// toggling (`POST /gateway/hooks/toggle`) for global and workspace-root Antigravity lifecycle hooks.
func (p *Proxy) HandleLifecycleHooks(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/hooks":
		if r.Method != http.MethodGet {
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		workspacePath := strings.TrimSpace(r.URL.Query().Get("workspacePath"))
		if workspacePath == "" {
			if wsURI := strings.TrimSpace(r.URL.Query().Get("workspaceUri")); wsURI != "" {
				workspacePath = uriToFilePath(wsURI)
			}
		}
		if workspacePath != "" {
			validWS, err := validateWorkspaceDir(workspacePath, false)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusForbidden)
				return
			}
			workspacePath = validWS
		}
		writeJSONOK(w, collectLifecycleHooksForLang(workspacePath, uiLang))

	case "/gateway/hooks/toggle":
		if r.Method != http.MethodPost {
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req hookToggleRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
		if err := dec.Decode(&req); err != nil {
			writeJSONError(w, i18n.CatFor(uiLang, "proxy.gateway_self_update.invalid_request_body"), http.StatusBadRequest)
			return
		}
		if req.Enabled == nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.name_and_enabled_are_required"), http.StatusBadRequest)
			return
		}

		scope := strings.ToLower(strings.TrimSpace(req.Scope))
		workspacePath := strings.TrimSpace(req.WorkspacePath)
		if workspacePath == "" && strings.TrimSpace(req.WorkspaceURI) != "" {
			workspacePath = uriToFilePath(strings.TrimSpace(req.WorkspaceURI))
		}
		if workspacePath != "" {
			validWS, err := validateWorkspaceDir(workspacePath, false)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusForbidden)
				return
			}
			workspacePath = validWS
		}

		var anchor, targetFile string
		switch scope {
		case "global":
			gp, err := hooksConfigPath()
			if err != nil || gp == "" {
				writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.cannot_resolve_global_hooks_json"), http.StatusInternalServerError)
				return
			}
			anchor = resolveGlobalHooksAnchor(gp)
			targetFile = gp
		case "workspace":
			if workspacePath == "" {
				writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.workspacepath_is_required_for_worksp"), http.StatusBadRequest)
				return
			}
			sub := strings.TrimSpace(req.SourceDir)
			if !isAllowedWorkspaceHookSubdir(sub) {
				writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.invalid_sourcedir"), http.StatusBadRequest)
				return
			}
			anchor = workspacePath
			targetFile = filepath.Join(workspacePath, sub, "hooks.json")
		default:
			writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.scope_must_be_global_or_workspace"), http.StatusBadRequest)
			return
		}

		if err := toggleExistingHookEnabled(anchor, targetFile, req.Name, *req.Enabled); err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist):
				writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.hook_not_found"), http.StatusNotFound)
			case errors.Is(err, errHookTooLarge):
				writeJSONError(w, i18n.CatKVFor(uiLang, "proxy.hooks_viewer.hooks_json_exceeds_p1_kib_size_limit", "p1", hooksViewerMaxFileBytes/1024), http.StatusRequestEntityTooLarge)
			case errors.Is(err, errHookSymlink), errors.Is(err, os.ErrPermission):
				writeJSONError(w, i18n.CatFor(uiLang, "proxy.hooks_viewer.rejected_symlinked_or_restricted_hoo"), http.StatusForbidden)
			default:
				writeJSONError(w, err.Error(), http.StatusBadRequest)
			}
			return
		}

		// Keep AI Assist preference mirrored when toggling the gateway-managed rehydration hook.
		if scope == "global" && strings.TrimSpace(req.Name) == rehydrateHookKey && p != nil {
			val := *req.Enabled
			_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{PostCompactRehydrateEnabled: &val})
		}

		writeJSONOK(w, collectLifecycleHooksForLang(workspacePath, uiLang))

	default:
		writeJSONError(w, "not found", http.StatusNotFound)
	}
}
