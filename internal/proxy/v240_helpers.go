package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
)

// ---------------------------------------------------------------------------
// Antigravity 2.40.0 Native Memory RPC bridge (List/Get/Put/DeleteNativeMemory)
// ---------------------------------------------------------------------------

var (
	nativeMemoryTopicSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,95}$`)
	nativeMemoryScopeRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

func isValidNativeMemoryScope(scope string) bool {
	scope = strings.TrimSpace(scope)
	if scope == "" || scope == "." || scope == ".." {
		return false
	}
	return nativeMemoryScopeRe.MatchString(scope)
}

type nativeMemoryFilePayload struct {
	Scope       string `json:"scope"`
	Path        string `json:"path"`
	Content     string `json:"content"`
	Etag        string `json:"etag"`
	Description string `json:"description"`
	Type        string `json:"type"`
	UpdatedAt   string `json:"updatedAt"`
}

func isValidNativeMemoryRelPath(rel string) bool {
	rel = strings.TrimSpace(rel)
	if rel == "preferences.md" {
		return true
	}
	if strings.HasPrefix(rel, "topics/") && strings.HasSuffix(rel, ".md") {
		slug := strings.TrimSuffix(strings.TrimPrefix(rel, "topics/"), ".md")
		return nativeMemoryTopicSlugRe.MatchString(slug)
	}
	return false
}

func normalizeNativeMemoryRelPath(raw, title string) string {
	rel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(raw)), "/")
	if isValidNativeMemoryRelPath(rel) {
		return rel
	}
	slug := strings.ToLower(strings.TrimSpace(sanitizeFileSlug(title)))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	cleanSlug := strings.Trim(b.String(), "-_")
	if cleanSlug == "" {
		cleanSlug = "memory-note"
	}
	if len(cleanSlug) > 80 {
		cleanSlug = cleanSlug[:80]
	}
	return "topics/" + cleanSlug + ".md"
}

func nativeMemoryDisplayTitle(scope, relPath string) string {
	if relPath == "preferences.md" {
		if scope == "" || scope == "global" {
			return "Preferences"
		}
		return "Preferences (" + scope + ")"
	}
	base := strings.TrimSuffix(filepath.Base(relPath), ".md")
	if base == "" {
		base = relPath
	}
	if scope != "" && scope != "global" {
		return base + " (" + scope + ")"
	}
	return base
}

// ensureNativeMemoryFrontmatter guarantees PutNativeMemory's description constraint (10..200 chars)
// is satisfied without altering content that already provides a valid YAML frontmatter description.
func ensureNativeMemoryFrontmatter(content, title, fallbackDesc string) string {
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "---\n") || strings.HasPrefix(trimmed, "---\r\n") {
		rest := trimmed[4:]
		if endIdx := strings.Index(rest, "\n---"); endIdx >= 0 {
			fm := rest[:endIdx]
			for _, line := range strings.Split(fm, "\n") {
				l := strings.TrimSpace(line)
				if strings.HasPrefix(strings.ToLower(l), "description:") {
					desc := strings.TrimSpace(strings.Trim(l[len("description:"):], `"'`))
					if len([]rune(desc)) >= 10 && len([]rune(desc)) <= 200 {
						return content
					}
				}
			}
		}
	}

	desc := strings.TrimSpace(fallbackDesc)
	if len([]rune(desc)) < 10 {
		for _, line := range strings.Split(trimmed, "\n") {
			l := strings.TrimSpace(strings.TrimLeft(line, "#-* "))
			if l != "" && !strings.HasPrefix(l, "---") {
				desc = l
				break
			}
		}
	}
	if len([]rune(desc)) < 10 {
		t := strings.TrimSpace(title)
		if t == "" {
			t = "User memory note"
		}
		desc = "Saved memory: " + t
	}
	for len([]rune(desc)) < 10 {
		desc += " memory"
	}
	descRunes := []rune(desc)
	if len(descRunes) > 180 {
		desc = string(descRunes[:180])
	}
	desc = strings.ReplaceAll(desc, "\n", " ")
	desc = strings.ReplaceAll(desc, `"`, `'`)
	return "---\ndescription: \"" + desc + "\"\ntype: reference\n---\n\n" + content
}

// listNativeMemoryEntries queries Antigravity 2.40.0+ ListNativeMemories and converts returned
// native memory files into MemoryEntry items merged into GET /gateway/memories.
// Fails open (nil, false) on older Antigravity builds without ListNativeMemories.
func (p *Proxy) listNativeMemoryEntries(ctx context.Context, home string) ([]MemoryEntry, bool) {
	if p == nil {
		return nil, false
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		return nil, false
	}
	qctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	body, status, err := p.callUpstreamRPC(qctx, "ListNativeMemories", map[string]interface{}{})
	if err != nil || status != http.StatusOK || len(body) == 0 {
		return nil, false
	}
	var root struct {
		Scopes     []string                  `json:"scopes"`
		Files      []nativeMemoryFilePayload `json:"files"`
		MemoryRoot string                    `json:"memoryRoot"`
		Enabled    bool                      `json:"enabled"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil, false
	}

	var out []MemoryEntry
	seen := make(map[string]bool)
	appendFile := func(f nativeMemoryFilePayload) {
		sc := strings.TrimSpace(f.Scope)
		rp := strings.TrimSpace(f.Path)
		if !isValidNativeMemoryScope(sc) || !isValidNativeMemoryRelPath(rp) {
			return
		}
		key := sc + "|" + rp
		if seen[key] {
			return
		}
		seen[key] = true
		fullPath := "native://" + sc + "/" + rp
		if root.MemoryRoot != "" {
			fullPath = filepath.Join(root.MemoryRoot, sc, filepath.FromSlash(rp))
		}
		out = append(out, MemoryEntry{
			ID:          "native:" + sc + ":" + rp,
			Title:       nativeMemoryDisplayTitle(sc, rp),
			Scope:       "memory",
			Path:        fullPath,
			Content:     f.Content,
			Editable:    true,
			Source:      "native",
			NativeScope: sc,
			NativePath:  rp,
			Etag:        f.Etag,
			Description: f.Description,
			MemoryType:  f.Type,
		})
	}

	maxScopes := len(root.Scopes)
	if maxScopes > 16 {
		maxScopes = 16
	}
	for _, sc := range root.Scopes[:maxScopes] {
		sc = strings.TrimSpace(sc)
		if !isValidNativeMemoryScope(sc) {
			continue
		}
		sctx, scancel := context.WithTimeout(ctx, 2*time.Second)
		sbody, sstatus, serr := p.callUpstreamRPC(sctx, "ListNativeMemories", map[string]interface{}{
			"scope":          sc,
			"includeContent": true,
		})
		scancel()
		if serr != nil || sstatus != http.StatusOK {
			continue
		}
		var sres struct {
			Files []nativeMemoryFilePayload `json:"files"`
		}
		if json.Unmarshal(sbody, &sres) == nil {
			for _, f := range sres.Files {
				if f.Scope == "" {
					f.Scope = sc
				}
				appendFile(f)
			}
		}
	}
	// Fallback in case a mock or future server returns files directly on the root ListNativeMemories call.
	for _, f := range root.Files {
		appendFile(f)
	}
	return out, root.Enabled
}

// parseNativeMemoryTarget detects whether a POST /gateway/memories request targets an Antigravity
// 2.40.0 Native Memory entry, returning (scope, relPath, true) when matched.
func (p *Proxy) parseNativeMemoryTarget(source, id, nativeScope, nativePath, targetPath, title, home string) (string, string, bool) {
	if strings.EqualFold(strings.TrimSpace(source), "native") || strings.TrimSpace(nativeScope) != "" || strings.TrimSpace(nativePath) != "" {
		sc := strings.TrimSpace(nativeScope)
		if sc == "" {
			sc = "global"
		}
		rp := normalizeNativeMemoryRelPath(nativePath, title)
		return sc, rp, true
	}
	if strings.HasPrefix(id, "native:") {
		parts := strings.SplitN(strings.TrimPrefix(id, "native:"), ":", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
		}
	}
	if strings.HasPrefix(targetPath, "native://") {
		rest := strings.TrimPrefix(targetPath, "native://")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
		}
	}
	if targetPath != "" && home != "" {
		cleanTarget := filepath.Clean(targetPath)
		for _, agDir := range p.antigravityHomeCandidatesForHome(home) {
			memRoot := filepath.Clean(filepath.Join(agDir, "memory"))
			rel, err := filepath.Rel(memRoot, cleanTarget)
			if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				slashRel := filepath.ToSlash(rel)
				parts := strings.SplitN(slashRel, "/", 2)
				if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
					return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
				}
			}
		}
	}
	return "", "", false
}

// ---------------------------------------------------------------------------
// Antigravity 2.40.0 Project Archive / Unarchive (POST /gateway/projects/archive)
// ---------------------------------------------------------------------------

// HandleProjectArchive handles POST /gateway/projects/archive by bridging upstream
// LanguageServerService/SetProjectArchived and invalidating project/trajectory caches.
func (p *Proxy) HandleProjectArchive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID       string `json:"id"`
		Archived *bool  `json:"archived"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	pid := strings.TrimSpace(req.ID)
	if pid == "" || pid == "outside-of-project" || strings.ContainsAny(pid, "\r\n\x00/\\") {
		writeRPCError(w, http.StatusBadRequest, "valid project id is required")
		return
	}
	archived := true
	if req.Archived != nil {
		archived = *req.Archived
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	body, status, err := p.callUpstreamRPC(ctx, "SetProjectArchived", map[string]interface{}{
		"id":       pid,
		"archived": archived,
	})
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, "failed to update project archive state"))
		return
	}

	p.recordProjectArchiveOverride(pid, archived)
	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"id":       pid,
		"archived": archived,
	})
}

// friendlyDictationError maps Antigravity 2.40.0+ StreamAudioTranscription error payloads
// (daily limit, transient rate limit, busy/concurrent session, auth expired) into localized user-facing messages.
func friendlyDictationError(uiLang, raw string) string {
	msg, _ := classifyDictationError(uiLang, raw)
	return msg
}

// classifyDictationError maps upstream StreamAudioTranscription errors into both a localized user-facing
// message and a stable machine-readable code so clients never misclassify localized messages as generic errors
// or confuse transient RESOURCE_EXHAUSTED bursts with daily quota exhaustion.
func classifyDictationError(uiLang, raw string) (string, string) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "tls_inspection"),
		strings.Contains(lower, "tls inspection"),
		strings.Contains(lower, "x509:"),
		strings.Contains(lower, "unknown authority"),
		strings.Contains(lower, "certificate signed by"),
		strings.Contains(lower, "proxy_refused"),
		strings.Contains(lower, "proxyconnect"),
		strings.Contains(lower, "http2_blocked"),
		strings.Contains(lower, "http/2") && strings.Contains(lower, "block"),
		strings.Contains(lower, "network_blocked"),
		(strings.Contains(lower, "tls:") && strings.Contains(lower, "handshake")):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.your_network_proxy_or_tls_inspection"), "dictation_network_blocked"
	case strings.Contains(lower, "daily voice dictation limit"),
		strings.Contains(lower, "dictation limit"),
		strings.Contains(lower, "daily_quota"),
		(strings.Contains(lower, "resource_exhausted") && (strings.Contains(lower, "daily") || strings.Contains(lower, "today"))):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.daily_voice_dictation_limit_reached"), "dictation_daily_limit"
	case strings.Contains(lower, "enterprise_quota"),
		strings.Contains(lower, "spend_limit"),
		strings.Contains(lower, "spend limit"),
		strings.Contains(lower, "quota exceeded"),
		(strings.Contains(lower, "resource_exhausted") && strings.Contains(lower, "quota")):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.voice_dictation_quota_or_spend_limit"), "dictation_daily_limit"
	case strings.Contains(lower, "resource_exhausted"),
		strings.Contains(lower, "rate limit"),
		strings.Contains(lower, "too many requests"),
		strings.Contains(lower, "high demand"),
		strings.Contains(lower, "overloaded"),
		strings.Contains(lower, "service_unavailable"),
		strings.Contains(lower, "temporarily busy"):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.voice_dictation_is_temporarily_rate"), "dictation_rate_limited"
	case strings.Contains(lower, "unauthenticated"),
		strings.Contains(lower, "session expired"):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.your_sign_in_session_expired_sign_in"), "dictation_unauthenticated"
	case strings.Contains(lower, "already_exists"),
		strings.Contains(lower, "another session is active"):
		return i18n.CatFor(uiLang, "proxy.v240_helpers.voice_dictation_is_busy_or_another_s"), "dictation_busy"
	default:
		return raw, ""
	}
}
