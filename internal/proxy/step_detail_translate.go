package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
)

const (
	stepDetailMaxBatchItems      = 24
	stepDetailMaxItemRunes       = 2400
	stepDetailMaxTotalBatchRunes = 10000
	stepDetailTranslateTimeout   = 20 * time.Second
	stepDetailFallbackTimeout    = 18 * time.Second
	stepDetailCacheMaxEntries    = 2000
	stepDetailCacheMaxBytes      = 6 * 1024 * 1024 // 6 MiB budget for step_detail_translations.json
	stepDetailDiskFlushDebounce  = 3 * time.Second
	stepDetailFailBackoffTTL     = 10 * time.Minute
	stepDetailEchoBackoffTTL     = 30 * time.Minute
)

type AIAssistTranslateItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind,omitempty"` // "thought", "tool_title", "tool_body", "swarm", "swarm_board", "voice_summary"
	Text string `json:"text"`
}

type AIAssistTranslateRequest struct {
	Items        []AIAssistTranslateItem `json:"items"`
	TargetLang   string                  `json:"targetLang,omitempty"`
	Force        bool                    `json:"force,omitempty"`
	Client       string                  `json:"client,omitempty"`       // "desktop" | "web" | "ios" | "android"
	SourceModule string                  `json:"sourceModule,omitempty"` // e.g. "desktop.thought_expand", "ios.tool_title_expand"
	CascadeID    string                  `json:"cascadeId,omitempty"`
}

type AIAssistTranslateResponse struct {
	Translations map[string]string `json:"translations"`
	TargetLang   string            `json:"targetLang,omitempty"`
}

// stepDetailTranslatorState holds a dedicated on-demand translation cache isolated from
// live_text_translations.json so long thinking paragraphs cannot bloat or evict Live Activity phrases.
type stepDetailTranslatorState struct {
	mu          sync.RWMutex
	flushMu     sync.Mutex
	loaded      bool
	cachePath   string
	cache       map[string]liveTextCacheEntry
	totalBytes  int
	inFlight    map[string]chan struct{}
	failBackoff map[string]time.Time
	dirty       bool
	flushSeq    uint64
	flushedSeq  uint64
	flushTimer  *time.Timer
	closed      bool
	ctx         context.Context
	cancel      context.CancelFunc
	wg          sync.WaitGroup
}

func (sd *stepDetailTranslatorState) baseContextLocked() context.Context {
	if sd.ctx == nil {
		sd.ctx, sd.cancel = context.WithCancel(context.Background())
	}
	return sd.ctx
}

func (sd *stepDetailTranslatorState) isClosed() bool {
	sd.mu.RLock()
	closed := sd.closed
	sd.mu.RUnlock()
	return closed
}

func stepDetailCacheFilePath() string {
	return filepath.Join(config.GetDataDir(), "step_detail_translations.json")
}

// ensureLoaded performs cold disk read + JSON unmarshal outside sd.mu so concurrent
// callers never block behind up to 6 MiB of disk I/O on startup.
func (sd *stepDetailTranslatorState) ensureLoaded(want string) {
	sd.mu.RLock()
	loaded := sd.loaded && sd.cachePath == want
	sd.mu.RUnlock()
	if loaded {
		return
	}

	var parsed map[string]liveTextCacheEntry
	if data, err := os.ReadFile(want); err == nil {
		if err := json.Unmarshal(data, &parsed); err != nil {
			slog.Warn("[StepDetailTranslate] Failed to parse step_detail_translations.json, starting fresh", "err", err)
			parsed = nil
		}
	}

	sd.mu.Lock()
	defer sd.mu.Unlock()
	if sd.loaded && sd.cachePath == want {
		return
	}
	sd.cachePath = want
	sd.totalBytes = 0
	if sd.inFlight == nil {
		sd.inFlight = make(map[string]chan struct{})
	}
	if sd.failBackoff == nil {
		sd.failBackoff = make(map[string]time.Time)
	}
	if parsed != nil {
		sd.cache = parsed
		for k, v := range parsed {
			sd.totalBytes += len(k) + len(v.Translated) + 48
		}
		sd.evictIfNeededLocked()
	} else {
		sd.cache = make(map[string]liveTextCacheEntry)
	}
	sd.loaded = true
}

func (sd *stepDetailTranslatorState) ensureLoadedLocked() {
	want := stepDetailCacheFilePath()
	if sd.loaded && sd.cachePath == want {
		return
	}
	sd.cachePath = want
	sd.cache = make(map[string]liveTextCacheEntry)
	sd.totalBytes = 0
	if sd.inFlight == nil {
		sd.inFlight = make(map[string]chan struct{})
	}
	if sd.failBackoff == nil {
		sd.failBackoff = make(map[string]time.Time)
	}
	sd.loaded = true

	data, err := os.ReadFile(want)
	if err != nil {
		return
	}
	var parsed map[string]liveTextCacheEntry
	if err := json.Unmarshal(data, &parsed); err != nil {
		slog.Warn("[StepDetailTranslate] Failed to parse step_detail_translations.json, starting fresh", "err", err)
		return
	}
	if parsed != nil {
		sd.cache = parsed
		for k, v := range parsed {
			sd.totalBytes += len(k) + len(v.Translated) + 48
		}
		sd.evictIfNeededLocked()
	}
}

func (sd *stepDetailTranslatorState) scheduleDiskFlushLocked() {
	if sd.closed {
		return
	}
	sd.dirty = true
	if sd.flushTimer != nil {
		return
	}
	expectedPath := sd.cachePath
	if expectedPath == "" {
		expectedPath = stepDetailCacheFilePath()
	}
	sd.flushTimer = time.AfterFunc(stepDetailDiskFlushDebounce, func() {
		sd.flushToDiskIfPathMatches(expectedPath)
	})
}

func (sd *stepDetailTranslatorState) stopTimers() {
	sd.mu.Lock()
	sd.closed = true
	sd.dirty = false
	if sd.flushTimer != nil {
		sd.flushTimer.Stop()
		sd.flushTimer = nil
	}
	cancel := sd.cancel
	sd.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	sd.wg.Wait()

	// Wait for any in-flight disk write to complete before shutdown returns.
	sd.flushMu.Lock()
	sd.flushMu.Unlock()
}

func (sd *stepDetailTranslatorState) flushToDisk() {
	sd.flushToDiskIfPathMatches("")
}

func (sd *stepDetailTranslatorState) flushToDiskIfPathMatches(expectedPath string) {
	sd.mu.Lock()
	if sd.flushTimer != nil {
		sd.flushTimer.Stop()
		sd.flushTimer = nil
	}
	if sd.closed || !sd.dirty || sd.cachePath == "" {
		sd.dirty = false
		sd.mu.Unlock()
		return
	}
	currentPath := stepDetailCacheFilePath()
	if (expectedPath != "" && currentPath != expectedPath) || currentPath != sd.cachePath {
		sd.dirty = false
		sd.mu.Unlock()
		return
	}
	sd.dirty = false
	sd.flushSeq++
	seq := sd.flushSeq
	path := sd.cachePath
	snap := make(map[string]liveTextCacheEntry, len(sd.cache))
	for k, v := range sd.cache {
		snap[k] = v
	}
	sd.wg.Add(1)
	sd.mu.Unlock()
	defer sd.wg.Done()

	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	payload := append(data, '\n')

	sd.flushMu.Lock()
	if sd.isClosed() || seq <= sd.flushedSeq || stepDetailCacheFilePath() != path {
		sd.flushMu.Unlock()
		return
	}
	writeErr := writeFileAtomic(path, payload, 0o600)
	if writeErr == nil {
		sd.flushedSeq = seq
	}
	sd.flushMu.Unlock()

	if writeErr != nil {
		sd.mu.Lock()
		if !sd.closed && sd.cachePath == path && stepDetailCacheFilePath() == path {
			sd.scheduleDiskFlushLocked()
		}
		sd.mu.Unlock()
	}
}

func (sd *stepDetailTranslatorState) evictIfNeededLocked() {
	if len(sd.cache) <= stepDetailCacheMaxEntries && sd.totalBytes <= stepDetailCacheMaxBytes {
		return
	}
	type kv struct {
		k    string
		ts   string
		size int
	}
	all := make([]kv, 0, len(sd.cache))
	for k, v := range sd.cache {
		all = append(all, kv{k: k, ts: v.UpdatedAt, size: len(k) + len(v.Translated) + 48})
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].ts < all[j].ts
	})
	targetEntries := (stepDetailCacheMaxEntries * 9) / 10
	targetBytes := (stepDetailCacheMaxBytes * 9) / 10
	for _, entry := range all {
		if len(sd.cache) <= targetEntries && sd.totalBytes <= targetBytes {
			break
		}
		delete(sd.cache, entry.k)
		sd.totalBytes -= entry.size
		if sd.totalBytes < 0 {
			sd.totalBytes = 0
		}
	}
}

func (sd *stepDetailTranslatorState) putLocked(cacheKey, translated string) {
	sd.ensureLoadedLocked()
	if old, existed := sd.cache[cacheKey]; existed {
		sd.totalBytes -= len(cacheKey) + len(old.Translated) + 48
		if sd.totalBytes < 0 {
			sd.totalBytes = 0
		}
	}
	sd.cache[cacheKey] = liveTextCacheEntry{
		Translated: translated,
		UpdatedAt:  time.Now().UTC().Format(time.RFC3339Nano),
	}
	sd.totalBytes += len(cacheKey) + len(translated) + 48
	delete(sd.failBackoff, cacheKey)
	sd.evictIfNeededLocked()
	sd.scheduleDiskFlushLocked()
}

const maxStepDetailFailBackoffEntries = 2048

func (sd *stepDetailTranslatorState) setFailBackoffLocked(cacheKey string, until time.Time) {
	if sd.failBackoff == nil {
		sd.failBackoff = make(map[string]time.Time)
	}
	if len(sd.failBackoff) >= maxStepDetailFailBackoffEntries {
		now := time.Now()
		for k, exp := range sd.failBackoff {
			if !now.Before(exp) {
				delete(sd.failBackoff, k)
			}
		}
		if len(sd.failBackoff) >= maxStepDetailFailBackoffEntries {
			sd.failBackoff = make(map[string]time.Time)
		}
	}
	sd.failBackoff[cacheKey] = until
}

func normalizeStepDetailCacheKind(kind string) string {
	cleanKind := strings.ToLower(strings.TrimSpace(kind))
	switch cleanKind {
	case "", "detail", "prose", "manual_reply", "tool_title", "thought", "artifact", "focus", "subagent", "task", "title", "side_question_title":
		return "text"
	default:
		return cleanKind
	}
}

func makeStepDetailCacheKey(kind, targetLang, normalizedText string) string {
	sum := sha256.Sum256([]byte(normalizedText))
	shortHash := hex.EncodeToString(sum[:16])
	cleanKind := normalizeStepDetailCacheKind(kind)
	return "detail:" + cleanKind + "|" + strings.ToLower(strings.TrimSpace(targetLang)) + "|" + shortHash
}

func truncateToMaxRunes(raw string, maxRunes int) string {
	if utf8.RuneCountInString(raw) <= maxRunes {
		return raw
	}
	runes := []rune(raw)
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

func looksLikeBareCodeToken(t string) bool {
	if strings.ContainsAny(t, " \t\r\n") {
		return false
	}
	lower := strings.ToLower(t)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "file://") {
		return true
	}
	if strings.HasPrefix(t, "/") || strings.Contains(t, "/Users/") || strings.Contains(t, "/home/") || strings.Contains(t, `C:\`) {
		return true
	}
	// Pure single-token identifier / symbol / flag / filename (e.g. "APIClient+Phase3.swift", "cascade_id", "--no-daemon")
	hasCodePunct := strings.ContainsAny(t, "_./\\:+-=()[]{}<>@#$%^&*~")
	if hasCodePunct {
		return true
	}
	// camelCase / PascalCase single word with internal uppercase (e.g. "handleCascadePermissions")
	hasLower := false
	hasInternalUpper := false
	for i, r := range t {
		if unicode.IsLower(r) {
			hasLower = true
		} else if i > 0 && unicode.IsUpper(r) {
			hasInternalUpper = true
		}
	}
	return hasLower && hasInternalUpper
}

// looksLikeLowercaseIdentifierSlug matches bare single-token lowercase ASCII identifiers
// such as Swarm worker roster slugs ("verifier-core", "http-sec-fixer", "web", "worker",
// "integrator", "coordinator"). Capitalized single status words ("Working", "Thinking",
// "Implementation") return false and continue translating normally.
func looksLikeLowercaseIdentifierSlug(t string) bool {
	if t == "" || strings.ContainsAny(t, " \t\r\n") {
		return false
	}
	if t[0] < 'a' || t[0] > 'z' {
		return false
	}
	for i := 1; i < len(t); i++ {
		c := t[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

var (
	reNonProsePlaceholder     = regexp.MustCompile(`\[\[MGY_\d+\]\]`)
	reNonProseMarkdownLinkURL = regexp.MustCompile(`\]\((?:https?:|file:|/)[^)\s]*\)`)
	reNonProseBareURL         = regexp.MustCompile(`(?i)\b(?:https?|file)://[^\s<>)"']+`)
	reNonProseInlineCode      = regexp.MustCompile("`[^`]*`")
	reNonProseFilePath        = regexp.MustCompile(`(?:^|[\s(])(?:/[\w.+\-]+){2,}`)
	reNonProseWinPath         = regexp.MustCompile(`(?:^|[\s(])[A-Za-z]:\\[^\s<>)"']+`)
	reNonProseFileName        = regexp.MustCompile(`(?i)\b[\w.+\-]+\.(?:tsx?|jsx?|go|swift|py|rs|md|json|ya?ml|css|scss|html|sh|ps1|psm1|bat|cmd|exe|sql|proto|pb|xcstrings|toml|lock|mjs|cjs|vue|svelte|kt|java|c|cpp|h|hpp)\b`)
	reNonProseMention         = regexp.MustCompile(`@[a-zA-Z0-9_\-]+`)
	reNonProseCodeIdent       = regexp.MustCompile(`\b(?:[a-z]+[A-Z]\w*|\w+_\w+)\b`)
	reShellQuoted             = regexp.MustCompile(`"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'`)
	reShellEnvAssign          = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=\S*$`)
	reShellFlag               = regexp.MustCompile(`(?:^|\s)--?[A-Za-z0-9][A-Za-z0-9_-]*(?:=\S*)?`)
	reShellPipeOrChain        = regexp.MustCompile(`(?:\s\|\s|\s&&\s|\s\|\|\s|;\s|\s2>&1|\s>>?\s|\$\(|\$\{)`)
	reShellPathOrURL          = regexp.MustCompile(`(?:^|\s)(?:\.\.?/|~/|/[A-Za-z0-9_.\-/]+|[A-Za-z]:\\[^\s<>)"']+|https?://\S+|:[0-9]{2,5}\b)`)
	rePowerShellPrompt        = regexp.MustCompile(`^(?:PS(?:\s+[A-Za-z]:\\[^>\s]*)?>|\$|%)\s+`)
	rePowerShellCmdlet        = regexp.MustCompile(`^(?:Get|Set|New|Remove|Add|Clear|Copy|Move|Rename|Select|Where|Sort|Group|Measure|Format|Out|ConvertTo|ConvertFrom|Import|Export|Invoke|Start|Stop|Restart|Test|Resolve|Join|Split|Write|Read|ForEach|Compare|Tee|Update|Enable|Disable|Register|Unregister|Wait|Watch|Show|Hide|Push|Pop|Enter|Exit|Expand|Compress|Send|Receive|Resume|Suspend|Find|Install|Uninstall|Save|Publish|Trace|Debug|Use)-[A-Z][A-Za-z0-9]+$`)
	rePowerShellCmdletInline  = regexp.MustCompile(`\b(?:Get|Set|New|Remove|Add|Clear|Copy|Move|Rename|Select|Where|Sort|Group|Measure|Format|Out|ConvertTo|ConvertFrom|Import|Export|Invoke|Start|Stop|Restart|Test|Resolve|Join|Split|Write|Read|ForEach|Compare|Tee|Update|Enable|Disable|Register|Unregister|Wait|Watch|Show|Hide|Push|Pop|Enter|Exit|Expand|Compress|Send|Receive|Resume|Suspend|Find|Install|Uninstall|Save|Publish|Trace|Debug|Use)-[A-Z][A-Za-z0-9]+\b`)
	rePowerShellVar           = regexp.MustCompile(`\$(?:_|[A-Za-z_][A-Za-z0-9_]*(?::[A-Za-z0-9_]+)?)\b`)
)

var windowsShellCmds = map[string]bool{
	"powershell": true, "powershell.exe": true, "pwsh": true, "pwsh.exe": true,
	"cmd": true, "cmd.exe": true, "winget": true, "choco": true, "scoop": true,
	"wmic": true, "netsh": true, "reg": true, "reg.exe": true, "sc.exe": true,
	"tasklist": true, "taskkill": true, "findstr": true, "robocopy": true, "xcopy": true,
	"icacls": true, "takeown": true, "schtasks": true, "certutil": true,
	"wsl": true, "wsl.exe": true, "where.exe": true,
}

var unambiguousShellCmds = map[string]bool{
	"git": true, "gh": true, "curl": true, "wget": true,
	"npm": true, "npx": true, "pnpm": true, "yarn": true, "bun": true, "node": true, "deno": true,
	"gofmt": true, "golangci-lint": true, "cargo": true, "rustc": true, "rustup": true,
	"python": true, "python3": true, "pip": true, "pip3": true, "uv": true, "pytest": true, "poetry": true,
	"docker": true, "docker-compose": true, "podman": true, "kubectl": true, "helm": true, "terraform": true,
	"aws": true, "gcloud": true, "az": true, "brew": true, "apt": true, "apt-get": true, "yum": true, "dnf": true, "pacman": true,
	"systemctl": true, "launchctl": true, "journalctl": true,
	"ssh": true, "scp": true, "rsync": true, "sftp": true, "lsof": true, "netstat": true, "ss": true,
	"ps": true, "pgrep": true, "pkill": true, "killall": true,
	"rg": true, "grep": true, "egrep": true, "fgrep": true, "ag": true, "fd": true,
	"ls": true, "ll": true, "cd": true, "pwd": true, "cp": true, "mv": true, "rm": true,
	"mkdir": true, "rmdir": true, "chmod": true, "chown": true, "ln": true,
	"wc": true, "uniq": true, "tr": true, "sed": true, "awk": true, "xargs": true, "tee": true, "jq": true, "yq": true,
	"tar": true, "gzip": true, "gunzip": true, "unzip": true, "zip": true,
	"sh": true, "bash": true, "zsh": true, "fish": true, "sudo": true, "nohup": true,
	"cmake": true, "ninja": true, "bazel": true, "gradle": true, "mvn": true,
	"xcodebuild": true, "swift": true, "swiftc": true, "xcrun": true, "simctl": true, "adb": true, "fastlane": true,
	"sqlite3": true, "psql": true, "mysql": true, "redis-cli": true, "mongosh": true,
	"openssl": true, "ssh-keygen": true, "base64": true, "shasum": true, "sha256sum": true, "md5": true,
	"printf": true, "uname": true, "whoami": true, "whereis": true, "hostname": true, "ifconfig": true,
	"dig": true, "nslookup": true, "nc": true, "ncat": true, "socat": true, "httpie": true,
	"tsc": true, "eslint": true, "prettier": true, "vite": true, "webpack": true, "esbuild": true,
	"playwright": true, "vitest": true, "jest": true, "mocha": true, "cypress": true, "mgy": true,
}

var ambiguousShellCmds = map[string]bool{
	"go": true, "swarm": true, "make": true, "find": true, "open": true, "cat": true, "head": true, "tail": true,
	"sort": true, "cut": true, "diff": true, "kill": true, "time": true, "watch": true, "test": true,
	"set": true, "echo": true, "export": true, "source": true, "patch": true, "date": true, "touch": true,
	"less": true, "more": true, "read": true, "wait": true, "sleep": true, "which": true, "ping": true, "env": true,
}

var goSubcommands = map[string]bool{
	"build": true, "test": true, "run": true, "mod": true, "get": true, "vet": true,
	"fmt": true, "install": true, "tool": true, "env": true, "version": true, "generate": true, "work": true, "clean": true, "doc": true, "list": true,
}

var swarmSubcommands = map[string]bool{
	"status": true, "models": true, "add": true, "model": true, "kill": true, "title": true,
}

func countUnquotedEnglishGlueWords(unquoted string) int {
	n := 0
	for _, tok := range strings.Fields(strings.ToLower(unquoted)) {
		tok = strings.Trim(tok, ".,;:!?()[]{}")
		switch tok {
		case "the", "and", "is", "are", "was", "were", "that", "this", "should", "would", "could", "will", "into", "from", "with", "for", "before", "after", "when", "while", "your", "our", "their", "about", "because", "please", "ensure", "make", "sure":
			n++
		}
	}
	return n
}

// looksLikeShellCommand detects multi-word CLI commands and shell pipelines (e.g.
// `git commit -m "fix" && npm run build --production`, `curl -s http://... | jq .status`)
// so terminal invocations are never billed to the translation LLM, while preserving
// natural-language prose that mentions commands inside sentences.
func looksLikeShellCommand(t string) bool {
	s := strings.TrimSpace(t)
	if s == "" || !strings.ContainsAny(s, " \t") {
		return false
	}
	// Multi-paragraph prose or sentence-like text with placeholders is not a shell command.
	if strings.Contains(s, "\n\n") || reNonProsePlaceholder.MatchString(s) {
		return false
	}
	// Strip optional leading shell prompt "$ " / "% " / "PS C:\...>"
	s = strings.TrimSpace(rePowerShellPrompt.ReplaceAllString(s, ""))
	if s == "" {
		return false
	}
	// Strip quoted arguments before analyzing prose glue words or flags/pipes.
	unquoted := reShellQuoted.ReplaceAllString(s, " ")
	fields := strings.Fields(unquoted)
	if len(fields) < 2 {
		return false
	}
	hasPSCmdlet := false
	for _, f := range fields {
		cleanTok := strings.Trim(f, ".,;:!?()[]{}|&")
		if rePowerShellCmdlet.MatchString(cleanTok) {
			hasPSCmdlet = true
			break
		}
	}
	if strings.Contains(unquoted, ". ") || strings.HasSuffix(strings.TrimSpace(unquoted), ".") && !reShellPipeOrChain.MatchString(unquoted) && !reShellFlag.MatchString(unquoted) && !hasPSCmdlet {
		// Natural English sentences often end with a period and lack flags/pipes.
		if countUnquotedEnglishGlueWords(unquoted) >= 2 {
			return false
		}
	}

	// Skip leading environment variable assignments (e.g. CGO_ENABLED=0 GOOS=linux go build ...)
	idx := 0
	hadEnvAssign := false
	for idx < len(fields) && reShellEnvAssign.MatchString(fields[idx]) {
		hadEnvAssign = true
		idx++
	}
	if idx >= len(fields) {
		return hadEnvAssign
	}

	cmd := fields[idx]
	cmdClean := strings.TrimRight(strings.TrimLeft(cmd, "(&|"), ";,)")
	cmdLower := strings.ToLower(cmdClean)
	// Executable path invocation (e.g. ./scripts/deploy.sh --env=prod, C:\Tools\run.exe, or .\script.ps1)
	if strings.HasPrefix(cmdClean, "./") || strings.HasPrefix(cmdClean, "../") || strings.HasPrefix(cmdClean, "/") || strings.HasPrefix(cmdClean, "~/") ||
		strings.HasPrefix(cmdClean, `.\`) || (len(cmdClean) >= 3 && cmdClean[1] == ':' && cmdClean[2] == '\\') {
		return countUnquotedEnglishGlueWords(unquoted) <= 1
	}

	hasFlag := reShellFlag.MatchString(unquoted)
	hasPipe := reShellPipeOrChain.MatchString(unquoted)
	hasPath := reShellPathOrURL.MatchString(unquoted)
	hasPSVar := rePowerShellVar.MatchString(unquoted)
	glueCount := countUnquotedEnglishGlueWords(unquoted)

	if rePowerShellCmdlet.MatchString(cmdClean) {
		return glueCount <= 2 || hasFlag || hasPipe || hasPSVar
	}

	if windowsShellCmds[cmdLower] {
		if glueCount >= 3 && !hasFlag && !hasPipe && !hasPath && !hasPSCmdlet {
			return false
		}
		return true
	}

	if unambiguousShellCmds[cmd] {
		// Reject accidental English sentences starting with lowercase tool name (unlikely, extra safety).
		if glueCount >= 3 && !hasFlag && !hasPipe && !hasPath {
			return false
		}
		return true
	}

	if ambiguousShellCmds[cmd] {
		if cmd == "go" && idx+1 < len(fields) && goSubcommands[fields[idx+1]] && glueCount <= 1 {
			return true
		}
		if cmd == "swarm" && idx+1 < len(fields) && swarmSubcommands[fields[idx+1]] && glueCount <= 1 {
			return true
		}
		if (hasFlag || hasPipe || hasPath || hadEnvAssign || hasPSCmdlet || (cmd == "export" && idx+1 < len(fields) && strings.Contains(fields[idx+1], "="))) && glueCount <= 1 {
			return true
		}
		return false
	}

	// Pipeline containing PowerShell cmdlets (e.g. `foo | Select-Object Name, Length`).
	// Require a shell pipe/chain so natural-language prose mentioning `Select-Object -First 10`
	// still translates its prose while protectMachineText shields the cmdlet span.
	if hasPSCmdlet && hasPipe && glueCount <= 1 {
		return true
	}
	// Generic unlisted binary in a shell pipeline/chain with flags or paths (e.g. `mytool --flag | jq .`)
	if hasPipe && (hasFlag || hasPath || hadEnvAssign || hasPSVar) && glueCount <= 1 {
		return true
	}
	return false
}

func stripNonProseTokensForScriptCheck(s string) string {
	cleaned := reNonProsePlaceholder.ReplaceAllString(s, " ")
	cleaned = reNonProseInlineCode.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseMarkdownLinkURL.ReplaceAllString(cleaned, "]")
	cleaned = reNonProseBareURL.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseFilePath.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseWinPath.ReplaceAllString(cleaned, " ")
	cleaned = rePowerShellCmdletInline.ReplaceAllString(cleaned, " ")
	cleaned = rePowerShellVar.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseFileName.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseMention.ReplaceAllString(cleaned, " ")
	cleaned = reNonProseCodeIdent.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func stepDetailNeedsTranslation(raw, targetLang string) bool {
	t := strings.TrimSpace(raw)
	if t == "" {
		return false
	}
	// Skip pure JSON payloads or bare code/path tokens
	if (strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}")) ||
		(strings.HasPrefix(t, "[") && strings.HasSuffix(t, "]")) {
		return false
	}
	if looksLikeBareCodeToken(t) || looksLikeShellCommand(t) || looksLikeLowercaseIdentifierSlug(t) {
		return false
	}

	proseOnly := stripNonProseTokensForScriptCheck(t)
	if proseOnly == "" {
		return false
	}

	c := countScripts(proseOnly)
	lower := strings.ToLower(strings.TrimSpace(targetLang))
	baseLang := lower
	if idx := strings.IndexByte(lower, '-'); idx > 0 {
		baseLang = lower[:idx]
	}

	switch baseLang {
	case "en":
		return false
	case "zh":
		// Check Japanese kana & other foreign scripts BEFORE the Han ratio check so
		// Japanese text containing Kanji (e.g. "設定ファイルを確認します") is translated.
		if c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.han > 0 && c.han*3 >= (c.han+c.latin) {
			return false
		}
		if c.han >= 2 && !hasCommonEnglishGlueWord(proseOnly) && !looksLikeEnglishPhrase(proseOnly) {
			return false
		}
		return c.latin >= 4
	case "ja":
		if c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.kana >= 2 && (c.kana+c.han)*3 >= (c.kana+c.han+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "ko":
		if c.kana >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.hangul >= 2 && c.hangul*3 >= (c.hangul+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "ru", "uk", "bg", "sr":
		if c.kana >= 2 || c.hangul >= 2 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.cyrillic >= 2 && c.cyrillic*3 >= (c.cyrillic+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "th":
		if c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.thai >= 2 && c.thai*3 >= (c.thai+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "ar", "fa":
		if c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.thai >= 3 || c.hebrew >= 3 {
			return true
		}
		if c.arabic >= 2 && c.arabic*3 >= (c.arabic+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	case "he", "iw":
		if c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 {
			return true
		}
		if c.hebrew >= 2 && c.hebrew*3 >= (c.hebrew+c.latin) {
			return false
		}
		return c.latin >= 4 || c.han >= 2
	default:
		return c.latin >= 4 || c.han >= 2 || c.kana >= 2 || c.hangul >= 2 || c.cyrillic >= 3 || c.arabic >= 3 || c.thai >= 3 || c.hebrew >= 3
	}
}

// resolveStepDetailTargetLang honors an explicit client device locale first so multi-device
// sessions (e.g. ja iPhone + zh-Hans Web) receive translations in their own UI language without
// poisoning each other's cache, falling back to gateway prefs / Accept-Language when omitted.
func resolveStepDetailTargetLang(prefs AIAssistPrefs, reqTargetLang, headerHint string) (string, string, bool) {
	if explicit := strings.TrimSpace(reqTargetLang); explicit != "" {
		if isEnglishLangTag(explicit) {
			return "", "", false
		}
		lang, name := normalizeTitleTargetLang(explicit, "")
		if isEnglishLangTag(lang) {
			return "", "", false
		}
		return lang, name, true
	}
	return resolveLiveTranslateTargetLang(prefs, headerHint)
}

func buildStepDetailBatchPrompt(texts []string, targetLang, targetLangName string) string {
	type promptItem struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	arr := make([]promptItem, 0, len(texts))
	for i, txt := range texts {
		arr = append(arr, promptItem{I: i, T: redactSensitiveForAI(txt)})
	}
	encoded, _ := json.Marshal(arr)

	langSpec := targetLangName
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" {
		langSpec = fmt.Sprintf("%s (%s)", targetLangName, targetLang)
	}

	var sb strings.Builder
	sb.WriteString("Translate each technical reasoning paragraph or tool summary in the JSON array into natural, accurate, concise ")
	sb.WriteString(langSpec)
	sb.WriteString(".\n")
	sb.WriteString("Rules:\n")
	sb.WriteString("1. Keep code identifiers, file names, @mentions, status tags (e.g. [done], [stall]), CLI flags, API names, model names (e.g. Carbon, Turbo, Gemini, Claude), and paths in their original form.\n")
	sb.WriteString("2. Preserve any placeholder tokens like [[MGY_0]], [[MGY_1]] verbatim without translating, modifying, or dropping them.\n")
	sb.WriteString("3. Preserve paragraph tone and technical precision without adding commentary.\n")
	sb.WriteString("4. Output ONLY a valid JSON array of objects [{\"i\":0,\"t\":\"...\"}, ...] matching the exact input indices `i`. No markdown fences.\n\n")
	sb.WriteString("Input:\n")
	sb.Write(encoded)
	return sb.String()
}

func buildSingleItemDirectPrompt(text, targetLang, targetLangName string) string {
	langSpec := targetLangName
	if langSpec == "" {
		langSpec = targetLang
	} else if targetLang != "" {
		langSpec = fmt.Sprintf("%s (%s)", targetLangName, targetLang)
	}
	var sb strings.Builder
	sb.WriteString("Translate the following technical text into natural, accurate, concise ")
	sb.WriteString(langSpec)
	sb.WriteString(". Keep code identifiers, file names, @mentions, status tags (e.g. [done], [stall]), URLs, Markdown links, CLI flags, model names, and any placeholder tokens like [[MGY_0]], [[MGY_1]] verbatim. Output ONLY the translated text with no explanation or quotes:\n\n")
	sb.WriteString(redactSensitiveForAI(text))
	return sb.String()
}

func stripOuterMarkdownFence(raw string) string {
	s := strings.TrimSpace(raw)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if nl := strings.IndexByte(s, '\n'); nl >= 0 {
		s = s[nl+1:]
	}
	s = strings.TrimSpace(s)
	if strings.HasSuffix(s, "```") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "```"))
	}
	return s
}

func parseStepDetailBatchResponse(raw string, expectedCount int) map[int]string {
	trimmedRaw := strings.TrimSpace(raw)
	cleaned := stripOuterMarkdownFence(trimmedRaw)
	jsonSlice := cleaned
	if idx := strings.Index(jsonSlice, "["); idx >= 0 {
		if end := strings.LastIndex(jsonSlice, "]"); end > idx {
			jsonSlice = jsonSlice[idx : end+1]
		}
	}
	var arr []struct {
		I int    `json:"i"`
		T string `json:"t"`
	}
	if err := json.Unmarshal([]byte(jsonSlice), &arr); err == nil && len(arr) > 0 {
		out := make(map[int]string, len(arr))
		for _, item := range arr {
			t := strings.TrimSpace(item.T)
			if item.I >= 0 && item.I < expectedCount && t != "" {
				out[item.I] = t
			}
		}
		if len(out) > 0 {
			return out
		}
	}

	// Accept flat JSON string arrays ["...", "..."] emitted by lightweight local translation models (e.g. Hy-MT2-1.8B)
	var strArr []string
	if sErr := json.Unmarshal([]byte(jsonSlice), &strArr); sErr == nil && len(strArr) == expectedCount && expectedCount > 0 {
		out := make(map[int]string, len(strArr))
		for idx, rawItem := range strArr {
			if t := strings.TrimSpace(rawItem); t != "" {
				out[idx] = t
			}
		}
		if len(out) > 0 {
			return out
		}
	}

	// Accept {"0":"...","1":"..."} or comma-separated {"i":0,"t":"..."},{"i":1,"t":"..."} / {"1":"..."},{"2":"..."}
	if braceStart := strings.IndexByte(cleaned, '{'); braceStart >= 0 {
		if braceEnd := strings.LastIndexByte(cleaned, '}'); braceEnd > braceStart {
			objPart := cleaned[braceStart : braceEnd+1]
			wrapped := "[" + strings.ReplaceAll(objPart, "}\n{", "},{") + "]"
			var objList []map[string]interface{}
			if oErr := json.Unmarshal([]byte(wrapped), &objList); oErr == nil && len(objList) > 0 {
				out := make(map[int]string, expectedCount)
				for pos, m := range objList {
					if iVal, hasI := m["i"]; hasI {
						if tVal, hasT := m["t"]; hasT {
							if idxNum, nErr := strconv.Atoi(fmt.Sprintf("%v", iVal)); nErr == nil && idxNum >= 0 && idxNum < expectedCount {
								if tStr := strings.TrimSpace(fmt.Sprintf("%v", tVal)); tStr != "" {
									out[idxNum] = tStr
								}
							}
							continue
						}
					}
					for k, v := range m {
						sVal, ok := v.(string)
						if !ok || strings.TrimSpace(sVal) == "" {
							continue
						}
						if idxNum, nErr := strconv.Atoi(k); nErr == nil {
							if idxNum >= 0 && idxNum < expectedCount && len(objList) > 1 && pos == idxNum {
								out[idxNum] = strings.TrimSpace(sVal)
							} else if idxNum >= 1 && idxNum <= expectedCount {
								out[idxNum-1] = strings.TrimSpace(sVal)
							} else if idxNum == 0 && expectedCount > 0 {
								out[0] = strings.TrimSpace(sVal)
							}
						}
					}
				}
				if len(out) > 0 {
					return out
				}
			}
		}
	}

	// Single-item plain-text fallback ONLY when output is genuine plain text (allow Markdown links like [foo.go](...))
	if expectedCount == 1 &&
		!strings.HasPrefix(trimmedRaw, "```") &&
		!strings.HasPrefix(cleaned, "[{") &&
		!strings.HasPrefix(cleaned, `["`) &&
		!strings.HasPrefix(cleaned, "{") &&
		!strings.Contains(cleaned, `"i":`) {
		if cleaned != "" {
			return map[int]string{0: cleaned}
		}
	}
	return nil
}

func isStepDetailTranslationAcceptable(orig, translated, targetLang string) bool {
	tr := strings.TrimSpace(translated)
	if tr == "" {
		return false
	}
	if looksLikeCorruptedOrLeakedTranslation(orig, tr) {
		return false
	}
	// Reject leaked JSON/fence garbage
	if strings.HasPrefix(tr, "```") || strings.Contains(tr, "```json") {
		return false
	}
	// Guard against hallucinated runaway expansions
	origRunes := utf8.RuneCountInString(orig)
	trRunes := utf8.RuneCountInString(tr)
	maxAllowed := origRunes*3 + 240
	if maxAllowed < 400 {
		maxAllowed = 400
	}
	if trRunes > maxAllowed {
		return false
	}
	// If the source contains inline DOM placeholders ([[MGY_0]], [[MGY_1]], ...), require every
	// placeholder to survive verbatim with matching multiplicity so DOM rehydration never corrupts nodes.
	origPH := reNonProsePlaceholder.FindAllString(orig, -1)
	trPH := reNonProsePlaceholder.FindAllString(tr, -1)
	if len(origPH) != len(trPH) {
		return false
	}
	if len(origPH) > 0 {
		counts := make(map[string]int, len(origPH))
		for _, tok := range origPH {
			counts[tok]++
		}
		for _, tok := range trPH {
			counts[tok]--
			if counts[tok] < 0 {
				return false
			}
		}
		origNoPH := strings.TrimSpace(reNonProsePlaceholder.ReplaceAllString(orig, " "))
		trNoPH := strings.TrimSpace(reNonProsePlaceholder.ReplaceAllString(tr, " "))
		return isTranslationAcceptableCore(origNoPH, trNoPH, targetLang)
	}
	return isTranslationAcceptableCore(strings.TrimSpace(orig), tr, targetLang)
}

// finalizeStepDetailMachineOutput cleans control characters, caps runaway expansions, and validates
// machine-translated step detail text while allowing preserved leading fenced code blocks.
func finalizeStepDetailMachineOutput(orig, raw, targetLang string) (string, bool) {
	tr := strings.TrimSpace(reControlChars.ReplaceAllString(raw, " "))
	if tr == "" {
		return "", false
	}
	if looksLikeCorruptedOrLeakedTranslation(orig, tr) {
		return "", false
	}
	origRunes := utf8.RuneCountInString(orig)
	trRunes := utf8.RuneCountInString(tr)
	maxAllowed := origRunes*3 + 240
	if maxAllowed < 400 {
		maxAllowed = 400
	}
	if trRunes > maxAllowed {
		return "", false
	}
	origPH := reNonProsePlaceholder.FindAllString(orig, -1)
	if len(origPH) > 0 {
		trPH := reNonProsePlaceholder.FindAllString(tr, -1)
		if len(origPH) != len(trPH) {
			return "", false
		}
		counts := make(map[string]int, len(origPH))
		for _, tok := range origPH {
			counts[tok]++
		}
		for _, tok := range trPH {
			counts[tok]--
			if counts[tok] < 0 {
				return "", false
			}
		}
		origNoPH := strings.TrimSpace(reNonProsePlaceholder.ReplaceAllString(orig, " "))
		trNoPH := strings.TrimSpace(reNonProsePlaceholder.ReplaceAllString(tr, " "))
		if !isTranslationAcceptableCore(origNoPH, trNoPH, targetLang) {
			return "", false
		}
		return tr, true
	}
	if !isTranslationAcceptableCore(strings.TrimSpace(orig), tr, targetLang) {
		return "", false
	}
	return tr, true
}

// evaluateStepDetailTranslateGate enforces strict per-toggle authorization for
// POST /gateway/ai-assist/translate so each feature stays within its promised scope:
//   - Agent final reply bubbles (`*.agent_reply` / bare `prose`) are NEVER auto-translated;
//     only explicit user-triggered `manual_reply` requests are allowed on demand.
//   - Artifacts & Markdown viewers (`artifact` + legacy `*.markdown_viewer` `prose`) are
//     strictly gated by `StepDetailTranslateEnabled`.
//   - Live task/overview titles (`title`, `task`) require `FocusTranslateEnabled || StepPlanTranslateEnabled`.
//   - `TitleTranslateEnabled` alone never authorizes any chat/step/document translation.
func evaluateStepDetailTranslateGate(prefs AIAssistPrefs, kinds []string, sourceModule string) (logCategory string, featureEnabled bool, disabledReason string) {
	modLower := strings.ToLower(strings.TrimSpace(sourceModule))
	if strings.HasSuffix(modLower, ".agent_reply") {
		return "agent_reply", false, "agentReplyAutoTranslateDisabled"
	}
	if len(kinds) == 0 {
		return "step_detail", prefs.StepDetailTranslateEnabled, "stepDetailTranslateEnabled=false"
	}
	liveStatusOn := prefs.FocusTranslateEnabled || prefs.StepPlanTranslateEnabled
	primaryCat := ""
	for _, rawKind := range kinds {
		k := strings.ToLower(strings.TrimSpace(rawKind))
		var cat string
		var ok bool
		var reason string
		switch k {
		case "step_plan":
			cat = "step_plan"
			ok = prefs.StepPlanTranslateEnabled
			reason = "stepPlanTranslateEnabled=false"
		case "focus":
			cat = "focus"
			ok = prefs.FocusTranslateEnabled || prefs.StepDetailTranslateEnabled
			reason = "focusTranslateEnabled=false"
		case "tool_title":
			cat = "step_detail"
			ok = prefs.StepDetailTranslateEnabled || prefs.FocusTranslateEnabled
			reason = "stepDetailTranslateEnabled=false"
		case "thought", "tool_body", "artifact":
			cat = "step_detail"
			ok = prefs.StepDetailTranslateEnabled
			reason = "stepDetailTranslateEnabled=false"
		case "title", "task":
			cat = "focus"
			ok = liveStatusOn
			reason = "liveStatusTranslateEnabled=false"
		case "side_question_title":
			cat = "title"
			ok = prefs.TitleTranslateEnabled || liveStatusOn
			reason = "titleOrLiveStatusTranslateEnabled=false"
		case "subagent":
			cat = "step_detail"
			ok = prefs.StepDetailTranslateEnabled || liveStatusOn
			reason = "stepOrLiveTranslateEnabled=false"
		case "manual_reply":
			cat = "manual_reply"
			ok = true
		case "prose":
			if modLower == "ios.markdown_viewer" || modLower == "android.markdown_viewer" {
				cat = "step_detail"
				ok = prefs.StepDetailTranslateEnabled
				reason = "stepDetailTranslateEnabled=false"
			} else if modLower == "desktop.system_message" {
				cat = "step_detail"
				ok = prefs.StepDetailTranslateEnabled || prefs.FocusTranslateEnabled
				reason = "stepDetailTranslateEnabled=false"
			} else {
				cat = "agent_reply"
				ok = false
				reason = "agentReplyAutoTranslateDisabled"
			}
		case "swarm", "swarm_board":
			cat = "swarm"
			ok = prefs.SwarmTranslateEnabled
			reason = "swarmTranslateEnabled=false"
		case "voice_summary":
			cat = "voice_summary"
			ok = prefs.VoiceSummaryTranslateEnabled
			reason = "voiceSummaryTranslateEnabled=false"
		default:
			cat = "step_detail"
			ok = prefs.StepDetailTranslateEnabled
			reason = "stepDetailTranslateEnabled=false"
		}
		if primaryCat == "" {
			primaryCat = cat
		}
		if !ok {
			return cat, false, reason
		}
	}
	if primaryCat == "" {
		primaryCat = "step_detail"
	}
	return primaryCat, true, ""
}

// isLikelyProperNounIdentityEcho detects short technical phrases / product names (e.g.
// "TestFlight Beta", "Docker Compose", "OAuth2 PKCE") that the model intentionally returned
// unchanged per our proper-noun preservation rules, so we apply a long backoff instead of
// triggering 1-by-1 retry amplification every 90 seconds.
func isLikelyProperNounIdentityEcho(orig, returned string) bool {
	o := strings.TrimSpace(orig)
	r := strings.TrimSpace(returned)
	if o == "" || !strings.EqualFold(o, r) {
		return false
	}
	if utf8.RuneCountInString(o) > 48 || strings.Contains(o, "\n") {
		return false
	}
	return !hasCommonEnglishGlueWord(o) && !looksLikeEnglishPhrase(o)
}

// HandleAIAssistTranslate serves POST /gateway/ai-assist/translate for lazy, user-expanded
// step details and thinking paragraphs with dedicated SHA-256 disk caching and strict token caps.
func (p *Proxy) HandleAIAssistTranslate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req AIAssistTranslateRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
		return
	}

	startedAt := time.Now()
	clientTag := inferClientFromRequest(r, req.Client)
	sourceModule := strings.TrimSpace(req.SourceModule)
	if sourceModule == "" {
		sourceModule = clientTag + ".step_detail"
	}

	kindSet := make(map[string]struct{})
	var kinds []string
	for _, it := range req.Items {
		k := strings.ToLower(strings.TrimSpace(it.Kind))
		if k == "" {
			k = "thought"
		}
		if _, exists := kindSet[k]; !exists {
			kindSet[k] = struct{}{}
			kinds = append(kinds, k)
		}
	}
	kindSummary := strings.Join(kinds, ",")

	result := AIAssistTranslateResponse{
		Translations: make(map[string]string),
	}

	if p == nil || len(req.Items) == 0 || !p.IsTranslationAvailable() {
		writeJSONOK(w, result)
		return
	}

	prefs := p.AIAssistPrefs()
	logCategory, featureEnabled, disabledReason := evaluateStepDetailTranslateGate(prefs, kinds, sourceModule)
	// Strict server-side gate: when the feature is disabled, perform zero model calls
	// (req.Force only bypasses failBackoff, except explicit settings connectivity probes).
	isSettingsTest := sourceModule == "desktop.settings_test" || sourceModule == "web.settings_test" || sourceModule == "ios.settings_test" || sourceModule == "android.settings_test"
	if !featureEnabled && !(req.Force && isSettingsTest) {
		p.recordTranslationLog(TranslationLogEntry{
			Client:     clientTag,
			Module:     sourceModule,
			Category:   logCategory,
			Kind:       kindSummary,
			CascadeID:  req.CascadeID,
			TargetLang: strings.TrimSpace(req.TargetLang),
			Status:     "skipped",
			Requested:  len(req.Items),
			DurationMs: time.Since(startedAt).Milliseconds(),
			Error:      disabledReason,
		})
		writeJSONOK(w, result)
		return
	}

	targetLang, targetLangName, ok := resolveStepDetailTargetLang(prefs, req.TargetLang, extractRequestLangHint(r))
	if !ok {
		writeJSONOK(w, result)
		return
	}
	result.TargetLang = targetLang

	type pendingSlot struct {
		cacheKey      string
		liveCacheKeys []string // cross-cache lookup keys in p.liveTextTranslator
		writeLiveKey  string   // optional write-back key for step_plan / focus / swarm only
		text          string
		itemIDs       []string
	}

	sd := &p.stepDetailTranslator
	lt := &p.liveTextTranslator
	var pending []pendingSlot
	pendingByKey := make(map[string]int)
	var waitChans []chan struct{}
	type waitItemInfo struct {
		id            string
		cacheKey      string
		liveCacheKeys []string
		writeLiveKey  string
		source        string
	}
	var waitItems []waitItemInfo
	cacheHits := 0
	var cacheSamples []TranslationLogSample

	totalUncachedRunes := 0
	limit := len(req.Items)
	if limit > stepDetailMaxBatchItems {
		limit = stepDetailMaxBatchItems
	}

	// Cold-load translation caches from disk outside locks to avoid stalling concurrent callers.
	sd.ensureLoaded(stepDetailCacheFilePath())
	lt.ensureLoaded(liveTextCacheFilePath())

	sd.mu.Lock()
	sd.ensureLoadedLocked()
	lt.mu.Lock()
	lt.ensureLoadedLocked()
	now := time.Now()
	for idx := 0; idx < limit; idx++ {
		item := req.Items[idx]
		itemID := strings.TrimSpace(item.ID)
		if itemID == "" {
			continue
		}
		trimmed := truncateToMaxRunes(strings.TrimSpace(item.Text), stepDetailMaxItemRunes)
		if !stepDetailNeedsTranslation(trimmed, targetLang) {
			continue
		}
		cleanKind := strings.ToLower(strings.TrimSpace(item.Kind))
		cacheKey := makeStepDetailCacheKey(item.Kind, targetLang, trimmed)
		var liveCacheKeys []string
		writeLiveKey := ""
		shortSingleLine := !strings.Contains(trimmed, "\n") && utf8.RuneCountInString(trimmed) <= liveTextMaxInputRunes
		switch cleanKind {
		case "step_plan":
			k := makeLiveTextCacheKey(liveTextKindStep, targetLang, trimmed)
			liveCacheKeys = []string{k}
			writeLiveKey = k
		case "focus":
			k := makeLiveTextCacheKey(liveTextKindFocus, targetLang, trimmed)
			liveCacheKeys = []string{k}
			writeLiveKey = k
		case "title", "task", "subagent", "side_question_title":
			// Reuse gateway-warmed step/title/subagent/running-task/side-question translations read-only (0 LLM cost).
			if shortSingleLine {
				liveCacheKeys = []string{
					makeLiveTextCacheKey(liveTextKindStep, targetLang, trimmed),
					makeLiveTextCacheKey(liveTextKindFocus, targetLang, trimmed),
				}
			}
		case "tool_title":
			if shortSingleLine {
				liveCacheKeys = []string{
					makeLiveTextCacheKey(liveTextKindFocus, targetLang, trimmed),
					makeLiveTextCacheKey(liveTextKindStep, targetLang, trimmed),
				}
			}
		case "swarm":
			if !strings.Contains(trimmed, "\n") && utf8.RuneCountInString(trimmed) <= swarmTextMaxInputRunes {
				k := makeLiveTextCacheKey(liveTextKindSwarm, targetLang, trimmed)
				liveCacheKeys = []string{k}
				writeLiveKey = k
			}
		}

		if cached, hit := sd.cache[cacheKey]; hit && strings.TrimSpace(cached.Translated) != "" {
			result.Translations[itemID] = cached.Translated
			cacheHits++
			if len(cacheSamples) < translationLogMaxSamples {
				cacheSamples = append(cacheSamples, TranslationLogSample{Source: trimmed, Translated: cached.Translated})
			}
			continue
		}
		liveHit := false
		for _, lk := range liveCacheKeys {
			if cached, hit := lt.cache[lk]; hit && strings.TrimSpace(cached.Translated) != "" {
				sd.putLocked(cacheKey, cached.Translated)
				result.Translations[itemID] = cached.Translated
				cacheHits++
				if len(cacheSamples) < translationLogMaxSamples {
					cacheSamples = append(cacheSamples, TranslationLogSample{Source: trimmed, Translated: cached.Translated})
				}
				liveHit = true
				break
			}
		}
		if liveHit {
			continue
		}
		if until, backedOff := sd.failBackoff[cacheKey]; backedOff && now.Before(until) && !req.Force {
			continue
		}
		if existingIdx, exists := pendingByKey[cacheKey]; exists {
			pending[existingIdx].itemIDs = append(pending[existingIdx].itemIDs, itemID)
			continue
		}
		if ch, inflight := sd.inFlight[cacheKey]; inflight {
			waitChans = append(waitChans, ch)
			waitItems = append(waitItems, waitItemInfo{id: itemID, cacheKey: cacheKey, liveCacheKeys: liveCacheKeys, writeLiveKey: writeLiveKey, source: trimmed})
			continue
		}
		liveInFlight := false
		for _, lk := range liveCacheKeys {
			if ch, inflight := lt.inFlight[lk]; inflight {
				waitChans = append(waitChans, ch)
				waitItems = append(waitItems, waitItemInfo{id: itemID, cacheKey: cacheKey, liveCacheKeys: liveCacheKeys, writeLiveKey: writeLiveKey, source: trimmed})
				liveInFlight = true
				break
			}
		}
		if liveInFlight {
			continue
		}

		runeLen := utf8.RuneCountInString(trimmed)
		if totalUncachedRunes+runeLen > stepDetailMaxTotalBatchRunes && len(pending) > 0 {
			break
		}
		totalUncachedRunes += runeLen

		ch := make(chan struct{})
		sd.inFlight[cacheKey] = ch
		pendingByKey[cacheKey] = len(pending)
		pending = append(pending, pendingSlot{
			cacheKey:      cacheKey,
			liveCacheKeys: liveCacheKeys,
			writeLiveKey:  writeLiveKey,
			text:          trimmed,
			itemIDs:       []string{itemID},
		})
	}
	lt.mu.Unlock()
	sd.mu.Unlock()

	// Wait for any already-in-flight duplicate items
	for _, ch := range waitChans {
		select {
		case <-ch:
		case <-r.Context().Done():
		}
	}
	if len(waitItems) > 0 {
		sd.mu.Lock()
		lt.mu.Lock()
		retryNow := time.Now()
		for _, wi := range waitItems {
			cached, hit := sd.cache[wi.cacheKey]
			if !hit || strings.TrimSpace(cached.Translated) == "" {
				for _, lk := range wi.liveCacheKeys {
					if c, ok := lt.cache[lk]; ok && strings.TrimSpace(c.Translated) != "" {
						cached = c
						hit = true
						break
					}
				}
			}
			if hit && strings.TrimSpace(cached.Translated) != "" {
				result.Translations[wi.id] = cached.Translated
				cacheHits++
				if len(cacheSamples) < translationLogMaxSamples {
					cacheSamples = append(cacheSamples, TranslationLogSample{Source: wi.source, Translated: cached.Translated})
				}
				continue
			}
			// If the in-flight request ended without populating cache AND did not mark failBackoff
			// (e.g., it was canceled), promote this item to pending so the active caller succeeds.
			if r.Context().Err() != nil {
				continue
			}
			if until, backedOff := sd.failBackoff[wi.cacheKey]; backedOff && retryNow.Before(until) && !req.Force {
				continue
			}
			if existingIdx, dup := pendingByKey[wi.cacheKey]; dup {
				pending[existingIdx].itemIDs = append(pending[existingIdx].itemIDs, wi.id)
				continue
			}
			if _, stillInFlight := sd.inFlight[wi.cacheKey]; stillInFlight {
				continue
			}
			ch := make(chan struct{})
			sd.inFlight[wi.cacheKey] = ch
			pendingByKey[wi.cacheKey] = len(pending)
			pending = append(pending, pendingSlot{
				cacheKey:      wi.cacheKey,
				liveCacheKeys: wi.liveCacheKeys,
				writeLiveKey:  wi.writeLiveKey,
				text:          wi.source,
				itemIDs:       []string{wi.id},
			})
		}
		lt.mu.Unlock()
		sd.mu.Unlock()
	}

	if len(pending) == 0 {
		if cacheHits > 0 {
			p.recordTranslationLog(TranslationLogEntry{
				Client:     clientTag,
				Module:     sourceModule,
				Category:   logCategory,
				Kind:       kindSummary,
				CascadeID:  req.CascadeID,
				TargetLang: targetLang,
				Status:     "cache_hit",
				Requested:  limit,
				CacheHits:  cacheHits,
				Translated: cacheHits,
				DurationMs: time.Since(startedAt).Milliseconds(),
				Force:      req.Force,
				Samples:    cacheSamples,
			})
		}
		writeJSONOK(w, result)
		return
	}

	texts := make([]string, len(pending))
	for i, slot := range pending {
		texts[i] = slot.text
	}

	// Detach upstream LLM execution from the HTTP request context so transient client
	// disconnects (e.g. SwiftUI view refresh) still warm caches cleanly instead of aborting
	// mid-flight or poisoning failBackoff.
	type batchOutcome struct {
		translations map[string]string
	}
	doneCh := make(chan batchOutcome, 1)

	reqCtx := r.Context()
	snap := p.translationSnapshot()

	sd.mu.Lock()
	if sd.closed {
		for _, slot := range pending {
			if ch, ok := sd.inFlight[slot.cacheKey]; ok {
				delete(sd.inFlight, slot.cacheKey)
				close(ch)
			}
		}
		sd.mu.Unlock()
		writeJSONOK(w, result)
		return
	}
	baseCtx := sd.baseContextLocked()
	sd.wg.Add(1)
	sd.mu.Unlock()

	safeGo("stepDetail.translateBatch", func() {
		sentOutcome := false
		defer func() {
			sd.mu.Lock()
			for _, slot := range pending {
				if ch, ok := sd.inFlight[slot.cacheKey]; ok {
					delete(sd.inFlight, slot.cacheKey)
					close(ch)
				}
			}
			sd.mu.Unlock()
			if !sentOutcome {
				doneCh <- batchOutcome{}
			}
			sd.wg.Done()
		}()

		const (
			maxChunkItems          = 12
			maxChunkRunes          = 4500
			maxSingleRecoveryItems = 4
		)
		var usedModel AIAssistModelInfo
		var totalUsage AIAssistTokenUsage
		llmCalls := 0
		var lastErr error
		usedFallback := false
		rateLimited := false
		canceledNoBackoff := false
		accepted := make(map[int]string, len(pending))
		properNounEchoIdx := make(map[int]bool)
		attemptedIdx := make(map[int]bool, len(pending))
		useMachine := snap.UsesMachineRoute(targetLang)

		// Pack up to 12 items (<= 4500 runes) per LLM call instead of 4 items, slashing prompt-header overhead 3x.
		for start := 0; start < len(texts); {
			if baseCtx.Err() != nil || !snap.current(p) {
				return
			}
			if start > 0 && reqCtx.Err() != nil {
				// Client already disconnected before subsequent chunks: stop launching extra calls.
				canceledNoBackoff = true
				lastErr = context.Canceled
				break
			}
			end := start
			chunkRunes := 0
			for end < len(texts) && (end-start) < maxChunkItems {
				rLen := utf8.RuneCountInString(texts[end])
				if end > start && chunkRunes+rLen > maxChunkRunes {
					break
				}
				chunkRunes += rLen
				end++
			}
			for idx := start; idx < end; idx++ {
				attemptedIdx[idx] = true
			}
			chunkTexts := texts[start:end]
			if useMachine {
				machineCtx, cancel := context.WithTimeout(reqCtx, stepDetailTranslateTimeout)
				stopShutdown := context.AfterFunc(baseCtx, cancel)
				rows, err := p.translateMachine(machineCtx, snap.machineRouteSnapshot(targetLang), targetLang, chunkTexts)
				stopShutdown()
				cancel()
				if baseCtx.Err() != nil || !snap.current(p) {
					return
				}
				if reqCtx.Err() != nil {
					if len(accepted) == 0 {
						return
					}
					canceledNoBackoff = true
					lastErr = context.Canceled
					break
				}
				for idx, row := range rows {
					if cleaned, ok := finalizeStepDetailMachineOutput(chunkTexts[idx], row, targetLang); ok {
						accepted[start+idx] = cleaned
					}
				}
				if err != nil {
					lastErr = err
					break
				}
				start = end
				continue
			}
			chunkPrompt := buildStepDetailBatchPrompt(chunkTexts, targetLang, targetLangName)

			primaryCtx, primaryCancel := context.WithTimeout(baseCtx, stepDetailTranslateTimeout)
			rawResp, chunkModel, primaryErr := p.CallTranslationModelResponse(primaryCtx, chunkPrompt, nil)
			primaryCancel()
			if baseCtx.Err() != nil {
				return
			}
			usedModel = chunkModel
			llmCalls++
			totalUsage.Add(chunkModel.Usage)

			if primaryErr == nil {
				parsedMap := parseStepDetailBatchResponse(rawResp, len(chunkTexts))
				chunkAccepted := 0
				for relIdx, tr := range parsedMap {
					absIdx := start + relIdx
					if absIdx >= start && absIdx < end {
						if isStepDetailTranslationAcceptable(pending[absIdx].text, tr, targetLang) {
							accepted[absIdx] = strings.TrimSpace(tr)
							chunkAccepted++
						} else if isLikelyProperNounIdentityEcho(pending[absIdx].text, tr) {
							properNounEchoIdx[absIdx] = true
						}
					}
				}
				// ONLY fall back to single-item direct prompts when the entire batch JSON failed
				// to parse (e.g. compact local MT model emitted broken quotes), capped at 4 items.
				// Never explode into 1-by-1 retries for items the model already returned in valid JSON.
				if len(parsedMap) == 0 && len(chunkTexts) > 1 {
					recovered := 0
					for relIdx, singleText := range chunkTexts {
						if baseCtx.Err() != nil || !snap.current(p) {
							return
						}
						if recovered >= maxSingleRecoveryItems {
							break
						}
						absIdx := start + relIdx
						if _, already := accepted[absIdx]; already {
							continue
						}
						if reqCtx.Err() != nil {
							canceledNoBackoff = true
							break
						}
						recovered++
						singleCtx, singleCancel := context.WithTimeout(baseCtx, stepDetailTranslateTimeout)
						sResp, sModel, sErr := p.CallTranslationModelResponse(singleCtx, buildSingleItemDirectPrompt(singleText, targetLang, targetLangName), nil)
						singleCancel()
						if baseCtx.Err() != nil {
							return
						}
						llmCalls++
						totalUsage.Add(sModel.Usage)
						if sErr != nil {
							if errors.Is(sErr, ErrAIAssistRateLimited) {
								rateLimited = true
								lastErr = sErr
								break
							}
							continue
						}
						usedModel = sModel
						for _, tr := range parseStepDetailBatchResponse(sResp, 1) {
							if isStepDetailTranslationAcceptable(singleText, tr, targetLang) {
								accepted[absIdx] = strings.TrimSpace(tr)
								chunkAccepted++
							} else if isLikelyProperNounIdentityEcho(singleText, tr) {
								properNounEchoIdx[absIdx] = true
							}
						}
					}
					if rateLimited {
						break
					}
				}
				if chunkAccepted == 0 {
					lastErr = fmt.Errorf("empty/unparseable batch translation output")
				}
			} else {
				lastErr = primaryErr
				if errors.Is(primaryErr, context.Canceled) {
					canceledNoBackoff = true
					break
				}
				if errors.Is(primaryErr, ErrAIAssistRateLimited) {
					rateLimited = true
					break
				}
			}
			start = end
		}

		// Partial or full fallback retry ONLY for genuine missing/rejected non-proper-noun items.
		if !useMachine && baseCtx.Err() == nil && snap.current(p) && !rateLimited && !canceledNoBackoff && len(accepted) < len(pending) {
			missingIdx := make([]int, 0, len(pending)-len(accepted))
			missingTexts := make([]string, 0, len(pending)-len(accepted))
			for i, slot := range pending {
				if _, ok := accepted[i]; !ok && attemptedIdx[i] && !properNounEchoIdx[i] {
					missingIdx = append(missingIdx, i)
					missingTexts = append(missingTexts, slot.text)
				}
			}
			if len(missingTexts) > 0 {
				if fb := p.ResolveTranslationFallbackModel(baseCtx, usedModel.Enum); fb != nil {
					fbCtx, fbCancel := context.WithTimeout(baseCtx, stepDetailFallbackTimeout)
					fbPrompt := buildStepDetailBatchPrompt(missingTexts, targetLang, targetLangName)
					fbResp, fbUsed, fbErr := p.CallTranslationModelResponse(fbCtx, fbPrompt, fb)
					fbCancel()
					if baseCtx.Err() != nil {
						return
					}
					llmCalls++
					totalUsage.Add(fbUsed.Usage)
					if fbErr == nil {
						gotFallback := false
						for subIdx, tr := range parseStepDetailBatchResponse(fbResp, len(missingTexts)) {
							if subIdx >= 0 && subIdx < len(missingIdx) {
								origIdx := missingIdx[subIdx]
								if isStepDetailTranslationAcceptable(pending[origIdx].text, tr, targetLang) {
									accepted[origIdx] = strings.TrimSpace(tr)
									gotFallback = true
								} else if isLikelyProperNounIdentityEcho(pending[origIdx].text, tr) {
									properNounEchoIdx[origIdx] = true
								}
							}
						}
						if gotFallback {
							usedFallback = true
							usedModel = fbUsed
							lastErr = nil
						}
					} else if len(accepted) == 0 {
						lastErr = fbErr
					}
				}
			}
		}

		if baseCtx.Err() != nil {
			return
		}
		batchTranslations := make(map[string]string, len(pending))
		translatedNow := 0
		var samples []TranslationLogSample
		sd.mu.Lock()
		lt.mu.Lock()
		if sd.closed || !snap.current(p) {
			lt.mu.Unlock()
			sd.mu.Unlock()
			return
		}
		failDur := stepDetailFailBackoffTTL
		if rateLimited {
			failDur = time.Minute
		}
		failUntil := time.Now().Add(failDur)
		echoUntil := time.Now().Add(stepDetailEchoBackoffTTL)
		for i, slot := range pending {
			if tr, ok := accepted[i]; ok && tr != "" {
				sd.putLocked(slot.cacheKey, tr)
				if slot.writeLiveKey != "" {
					lt.putLocked(slot.writeLiveKey, tr)
				}
				translatedNow++
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: slot.text, Translated: tr})
				}
				for _, id := range slot.itemIDs {
					batchTranslations[id] = tr
				}
			} else if attemptedIdx[i] && !(canceledNoBackoff && errors.Is(lastErr, context.Canceled)) {
				if properNounEchoIdx[i] {
					sd.setFailBackoffLocked(slot.cacheKey, echoUntil)
				} else {
					sd.setFailBackoffLocked(slot.cacheKey, failUntil)
				}
				if len(samples) < translationLogMaxSamples {
					samples = append(samples, TranslationLogSample{Source: slot.text})
				}
			}
		}
		lt.mu.Unlock()
		sd.mu.Unlock()

		engMode, prov, mdl := snap.logMeta(usedModel)
		status := "ok"
		errStr := ""
		if translatedNow == 0 {
			status = "error"
			if lastErr != nil {
				errStr = lastErr.Error()
			} else {
				errStr = "model returned 0 accepted translations"
			}
		} else if usedFallback {
			status = "fallback_ok"
		}
		if len(samples) == 0 && len(cacheSamples) > 0 {
			samples = cacheSamples
		}
		p.recordTranslationLog(TranslationLogEntry{
			Client:           clientTag,
			Module:           sourceModule,
			Category:         logCategory,
			Kind:             kindSummary,
			CascadeID:        req.CascadeID,
			TargetLang:       targetLang,
			EngineMode:       engMode,
			Provider:         prov,
			Model:            mdl,
			Status:           status,
			Requested:        limit,
			CacheHits:        cacheHits,
			Translated:       translatedNow + cacheHits,
			DurationMs:       time.Since(startedAt).Milliseconds(),
			LLMCalls:         llmCalls,
			PromptTokens:     totalUsage.PromptTokens,
			CompletionTokens: totalUsage.CompletionTokens,
			ReasoningTokens:  totalUsage.ReasoningTokens,
			CachedTokens:     totalUsage.CachedTokens,
			Force:            req.Force,
			Error:            errStr,
			Samples:          samples,
		})

		sentOutcome = true
		doneCh <- batchOutcome{translations: batchTranslations}
	})

	select {
	case out := <-doneCh:
		for id, tr := range out.translations {
			result.Translations[id] = tr
		}
		writeJSONOK(w, result)
	case <-r.Context().Done():
		return
	}
}
