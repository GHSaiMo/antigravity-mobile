package proxy

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/procutil"
)

var validWorktreeNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// upstreamClient returns an HTTP client suitable for unary RPC calls even in minimal test fixtures.
func (p *Proxy) upstreamClient() *http.Client {
	if p.mediumClient != nil {
		return p.mediumClient
	}
	if p.shortClient != nil {
		return p.shortClient
	}
	return p.streamingHTTPClient()
}

func isTransientPooledConnErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		strings.Contains(msg, "eof") ||
		strings.Contains(msg, "connection reset by peer") ||
		strings.Contains(msg, "broken pipe") ||
		strings.Contains(msg, "client connection lost")
}

// callUpstreamRPC performs a unary LanguageServerService POST request using the standard mediumClient timeout.
func (p *Proxy) callUpstreamRPC(ctx context.Context, method string, payload interface{}) ([]byte, int, error) {
	return p.callUpstreamRPCWithClient(ctx, p.upstreamClient(), method, payload)
}

// callUpstreamRPCLong performs a unary LanguageServerService POST request without the 10s mediumClient cap,
// letting ctx control the deadline (e.g. for long-running CloneGitHubRepo calls).
func (p *Proxy) callUpstreamRPCLong(ctx context.Context, method string, payload interface{}) ([]byte, int, error) {
	client := p.streamingHTTPClient()
	if client == nil {
		client = p.upstreamClient()
	}
	return p.callUpstreamRPCWithClient(ctx, client, method, payload)
}

func (p *Proxy) callUpstreamRPCWithClient(ctx context.Context, client *http.Client, method string, payload interface{}) ([]byte, int, error) {
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return nil, http.StatusServiceUnavailable, fmt.Errorf("no active Antigravity upstream")
	}

	var bodyBytes []byte
	switch v := payload.(type) {
	case nil:
		bodyBytes = []byte("{}")
	case []byte:
		bodyBytes = v
	case json.RawMessage:
		bodyBytes = v
	default:
		var err error
		bodyBytes, err = json.Marshal(v)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
	}

	endpoint := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/"+method)
	doOnce := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}
		return client.Do(req)
	}

	resp, err := doOnce()
	if err != nil && isTransientPooledConnErr(err) && ctx.Err() == nil {
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
		resp, err = doOnce()
	}
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	return respBody, resp.StatusCode, nil
}

func writeJSONStatus(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRPCError(w http.ResponseWriter, status int, msg string) {
	writeCodedRPCError(w, status, "", msg)
}

func writeCodedRPCError(w http.ResponseWriter, status int, code, msg string) {
	if status < 400 {
		status = http.StatusBadGateway
	}
	if lang := responseWriterUILang(w); lang != "" {
		msg = LocalizeAPITextForLang(lang, msg)
	}
	payload := map[string]interface{}{
		"ok":    false,
		"error": msg,
	}
	if code != "" {
		payload["code"] = code
		if strings.TrimSpace(w.Header().Get(HeaderMgyError)) == "" {
			w.Header().Set(HeaderMgyError, code)
		}
	}
	writeJSONStatus(w, status, payload)
}

func filePathToURI(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if strings.HasPrefix(p, "file://") {
		return p
	}
	slashed := filepath.ToSlash(p)
	if runtime.GOOS == "windows" || strings.HasPrefix(p, `\\`) || (len(p) >= 3 && isWindowsDriveLetter(p[0]) && p[1] == ':' && p[2] == '\\') {
		slashed = strings.ReplaceAll(p, `\`, "/")
	}
	// Handle UNC paths such as \\wsl.localhost\Ubuntu\home\user\proj -> file://wsl.localhost/Ubuntu/home/user/proj
	if strings.HasPrefix(slashed, "//") {
		rest := strings.TrimPrefix(slashed, "//")
		if idx := strings.IndexByte(rest, '/'); idx > 0 {
			u := url.URL{Scheme: "file", Host: rest[:idx], Path: rest[idx:]}
			return u.String()
		}
	}
	// Handle Windows drive paths such as D:\Projects\app -> file:///D:/Projects/app
	if len(slashed) >= 2 && isWindowsDriveLetter(slashed[0]) && slashed[1] == ':' {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	return u.String()
}

func uriToFilePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if len(raw) < len("file://") || !strings.EqualFold(raw[:len("file://")], "file://") {
		return raw
	}
	return uriToPath(raw)
}

// ContextMentionItem is returned by POST /gateway/context/mentions for `@` search across all clients.
type ContextMentionItem struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"` // "file", "directory", "conversation", "rule"
	Label       string                 `json:"label"`
	Detail      string                 `json:"detail,omitempty"`
	Path        string                 `json:"path,omitempty"`
	URI         string                 `json:"uri,omitempty"`
	CascadeID   string                 `json:"cascadeId,omitempty"`
	ScopeItem   map[string]interface{} `json:"scopeItem,omitempty"`
}

// validateContextLocalURI ensures a local file or directory URI/path attached as `@mention`
// context is an absolute, non-root path that passes IsSafeReadableFilePath (blocking `.env`,
// `~/.ssh`, `mcp_config.json`, private-key `.key` headers, and symlinks escaping allowed roots).
func validateContextLocalURI(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", fmt.Errorf("invalid_argument: empty context file path")
	}
	if strings.Contains(trimmed, "://") && !(len(trimmed) >= len("file://") && strings.EqualFold(trimmed[:len("file://")], "file://")) {
		return "", fmt.Errorf("invalid_argument: unsupported context URI scheme")
	}
	localPath := stripWindowsLeadingSlashForOS(runtime.GOOS, uriToFilePath(trimmed))
	if localPath == "" || strings.ContainsRune(localPath, 0) || !filepath.IsAbs(localPath) {
		return "", fmt.Errorf("invalid_argument: invalid context file path")
	}
	cleanPath := filepath.Clean(localPath)
	if isDriveRoot(cleanPath) || !IsSafeReadableFilePath(cleanPath) {
		return "", fmt.Errorf("invalid_argument: context path not allowed")
	}
	resolved, ok := evalSymlinksExistingPrefixChecked(cleanPath)
	if !ok || isDriveRoot(resolved) || !IsSafeReadableFilePath(resolved) {
		return "", fmt.Errorf("invalid_argument: context path not allowed")
	}
	if isKeyExtensionPath(cleanPath) || isKeyExtensionPath(resolved) {
		f, err := openRegularNoFollow(resolved)
		if err == nil {
			isPrivKey := isPrivateKeyFileHeader(f)
			_ = f.Close()
			if isPrivKey {
				return "", fmt.Errorf("invalid_argument: context path not allowed")
			}
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("invalid_argument: context path not allowed")
		}
	}
	if fi, lerr := os.Lstat(cleanPath); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
		return filePathToURI(resolved), nil
	}
	return filePathToURI(cleanPath), nil
}

func validateContextLinkURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 8192 || strings.ContainsAny(trimmed, "\r\n\x00") {
		return "", fmt.Errorf("invalid_argument: unsupported link url")
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" || u.User != nil {
		return "", fmt.Errorf("invalid_argument: unsupported link url")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", fmt.Errorf("invalid_argument: unsupported link url")
	}
	if portStr := u.Port(); portStr != "" {
		pn, pErr := strconv.Atoi(portStr)
		if pErr != nil || pn <= 0 || pn > 65535 {
			return "", fmt.Errorf("invalid_argument: unsupported link url")
		}
	}
	host := normalizeAIAssistHost(u.Hostname())
	if host == "" || isBlockedMetadataHost(host) || isReservedInvalidHost(host) ||
		isLoopbackAIAssistHost(host) || isNonCanonicalNumericIPv4Host(host) {
		return "", fmt.Errorf("invalid_argument: unsupported link url")
	}
	if ip, ok := parseAIAssistIP(host); ok && (ip.IsLoopback() || isBlockedAIAssistIP(ip)) {
		return "", fmt.Errorf("invalid_argument: unsupported link url")
	}
	return trimmed, nil
}

func extractScopeAbsoluteURI(obj map[string]interface{}) string {
	if v, ok := obj["absoluteUri"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	if v, ok := obj["absolute_uri"].(string); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return ""
}

const (
	maxQuoteContentBytes = 32 * 1024
	maxQuoteLabelBytes   = 160
)

func normalizeQuoteContent(raw string) (string, error) {
	cleaned := strings.ReplaceAll(raw, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	cleaned = strings.TrimSpace(cleaned)
	if cleaned == "" {
		return "", fmt.Errorf("invalid_argument: quote content is empty")
	}
	if len(cleaned) > maxQuoteContentBytes {
		return "", fmt.Errorf("invalid_argument: quote content exceeds %d bytes", maxQuoteContentBytes)
	}
	return cleaned, nil
}

// truncateQuoteLabelUTF8 truncates s to at most maxBytes UTF-8 bytes along valid
// rune boundaries without splitting multi-byte characters or panicking when UTF-8
// byte length exceeds rune count (e.g. CJK or emoji text).
func truncateQuoteLabelUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := 0
	for i := range s {
		if i > maxBytes {
			break
		}
		cut = i
	}
	return strings.TrimSpace(s[:cut])
}

func sanitizeQuoteLabel(raw string) string {
	lbl := strings.TrimSpace(raw)
	if lbl == "" {
		return "Quote"
	}
	lbl = strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, lbl)
	lbl = strings.TrimSpace(lbl)
	if len(lbl) > maxQuoteLabelBytes {
		lbl = truncateQuoteLabelUTF8(lbl, maxQuoteLabelBytes)
	}
	switch {
	case lbl == "Quote", lbl == "code_block", strings.HasPrefix(lbl, "Side question ("):
		return lbl
	default:
		return "Quote"
	}
}

func sanitizeTextBlockScopeItem(sub map[string]interface{}) (map[string]interface{}, error) {
	rawContent, _ := sub["content"].(string)
	content, err := normalizeQuoteContent(rawContent)
	if err != nil {
		return nil, err
	}
	out := map[string]interface{}{
		"content": content,
	}
	flr, hasFLR := sub["fileLineRange"].(map[string]interface{})
	if (!hasFLR || flr == nil) {
		flr, hasFLR = sub["file_line_range"].(map[string]interface{})
	}
	if hasFLR && flr != nil {
		rawURI := extractScopeAbsoluteURI(flr)
		normURI, err := validateContextLocalURI(rawURI)
		if err != nil {
			return nil, err
		}
		flrOut := map[string]interface{}{"absoluteUri": normURI}
		if v, ok := flr["startLine"]; ok {
			flrOut["startLine"] = v
		} else if v, ok := flr["start_line"]; ok {
			flrOut["startLine"] = v
		}
		if v, ok := flr["endLine"]; ok {
			flrOut["endLine"] = v
		} else if v, ok := flr["end_line"]; ok {
			flrOut["endLine"] = v
		}
		out["fileLineRange"] = flrOut
	} else {
		rawLabel, _ := sub["label"].(string)
		out["label"] = sanitizeQuoteLabel(rawLabel)
	}
	dl, hasDL := sub["displayLabel"].(string)
	if !hasDL {
		dl, hasDL = sub["display_label"].(string)
	}
	if hasDL {
		dl = strings.TrimSpace(strings.Map(func(r rune) rune {
			if r < 32 || r == 127 {
				return -1
			}
			return r
		}, dl))
		if len(dl) > maxQuoteLabelBytes {
			dl = truncateQuoteLabelUTF8(dl, maxQuoteLabelBytes)
		}
		if dl != "" {
			out["displayLabel"] = dl
		}
	}
	return map[string]interface{}{"textBlock": out}, nil
}

// sanitizeContextScopeItem strictly allowlists scopeItem kinds (`file`, `directory`,
// `conversation`, `link`, `textBlock`) and validates any local paths or URLs, preventing clients from
// smuggling forged `slashCommand`/`slash_command` or sensitive local paths through `contextItems`.
func sanitizeContextScopeItem(scopeItem map[string]interface{}) (map[string]interface{}, error) {
	if len(scopeItem) != 1 {
		return nil, fmt.Errorf("invalid_argument: scopeItem must contain exactly one entry")
	}
	for k, v := range scopeItem {
		sub, ok := v.(map[string]interface{})
		if !ok || sub == nil {
			return nil, fmt.Errorf("invalid_argument: malformed scopeItem %q", k)
		}
		switch k {
		case "file":
			rawURI := extractScopeAbsoluteURI(sub)
			normURI, err := validateContextLocalURI(rawURI)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{"file": map[string]interface{}{"absoluteUri": normURI}}, nil
		case "directory":
			rawURI := extractScopeAbsoluteURI(sub)
			normURI, err := validateContextLocalURI(rawURI)
			if err != nil {
				return nil, err
			}
			return map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": normURI}}, nil
		case "conversation":
			cid, _ := sub["id"].(string)
			cid = strings.TrimSpace(cid)
			if cid == "" {
				return nil, fmt.Errorf("invalid_argument: conversation scopeItem missing id")
			}
			conv := map[string]interface{}{"id": cid}
			if title, _ := sub["title"].(string); strings.TrimSpace(title) != "" {
				conv["title"] = strings.TrimSpace(title)
			}
			return map[string]interface{}{"conversation": conv}, nil
		case "link":
			rawURL, _ := sub["url"].(string)
			normURL, err := validateContextLinkURL(rawURL)
			if err != nil {
				return nil, err
			}
			linkObj := map[string]interface{}{"url": normURL}
			if title, _ := sub["title"].(string); strings.TrimSpace(title) != "" {
				linkObj["title"] = strings.TrimSpace(title)
			}
			return map[string]interface{}{"link": linkObj}, nil
		case "textBlock", "text_block":
			return sanitizeTextBlockScopeItem(sub)
		default:
			return nil, fmt.Errorf("invalid_argument: unsupported context scopeItem %q", k)
		}
	}
	return nil, fmt.Errorf("invalid_argument: empty scopeItem")
}

func validateScopeLocalPathFields(sub map[string]interface{}, keys []string, requireAtLeastOne bool) (bool, error) {
	found := false
	for _, k := range keys {
		rawVal, exists := sub[k]
		if !exists || rawVal == nil {
			continue
		}
		s, ok := rawVal.(string)
		if !ok {
			return false, fmt.Errorf("invalid_argument: malformed context path field %q", k)
		}
		if strings.TrimSpace(s) == "" {
			continue
		}
		normURI, err := validateContextLocalURI(s)
		if err != nil {
			return false, err
		}
		sub[k] = normURI
		found = true
	}
	if requireAtLeastOne && !found {
		return false, fmt.Errorf("invalid_argument: missing context file path")
	}
	return found, nil
}

func validateScopeFlexibleURIOrPathFields(sub map[string]interface{}, keys []string) error {
	for _, k := range keys {
		rawVal, exists := sub[k]
		if !exists || rawVal == nil {
			continue
		}
		s, ok := rawVal.(string)
		if !ok {
			return fmt.Errorf("invalid_argument: malformed context field %q", k)
		}
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
			normURL, err := validateContextLinkURL(trimmed)
			if err != nil {
				return err
			}
			sub[k] = normURL
			continue
		}
		if isRemoteURI(trimmed) {
			if !isSafeRemoteSearchPath(trimmed) {
				return fmt.Errorf("invalid_argument: context path not allowed")
			}
			continue
		}
		normURI, err := validateContextLocalURI(trimmed)
		if err != nil {
			return err
		}
		sub[k] = normURI
	}
	return nil
}

func validateNoSmuggledScopePaths(v interface{}, depth int) error {
	if depth > 8 {
		return fmt.Errorf("invalid_argument: context scope item nested too deeply")
	}
	switch val := v.(type) {
	case map[string]interface{}:
		for k, child := range val {
			lk := strings.ToLower(strings.TrimSpace(k))
			if s, ok := child.(string); ok {
				trimmed := strings.TrimSpace(s)
				if trimmed == "" {
					continue
				}
				switch lk {
				case "absoluteuri", "absolute_uri", "filepath", "file_path", "rulepath", "rule_path", "localpath", "local_path":
					if isRemoteURI(trimmed) {
						if !isSafeRemoteSearchPath(trimmed) {
							return fmt.Errorf("invalid_argument: context path not allowed")
						}
					} else if _, err := validateContextLocalURI(trimmed); err != nil {
						return err
					}
					continue
				case "url":
					if _, err := validateContextLinkURL(trimmed); err != nil {
						return err
					}
					continue
				}
				lower := strings.ToLower(trimmed)
				if strings.HasPrefix(lower, "file://") {
					if _, err := validateContextLocalURI(trimmed); err != nil {
						return err
					}
				} else if isRemoteURI(trimmed) && !isSafeRemoteSearchPath(trimmed) {
					return fmt.Errorf("invalid_argument: context path not allowed")
				}
				continue
			}
			if err := validateNoSmuggledScopePaths(child, depth+1); err != nil {
				return err
			}
		}
	case []interface{}:
		for _, elem := range val {
			if err := validateNoSmuggledScopePaths(elem, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// validateRawScopeItems strictly allowlists and validates every `items[].item.<variant>` entry
// so sensitive or out-of-root local paths cannot be smuggled past `contextItems` normalization
// via alternate ContextScopeItem oneof variants (e.g. fileLineRange, codeContext, cciWithSubrange, rule).
func validateRawScopeItems(rawMap map[string]interface{}) error {
	_, err := validateRawScopeItemsWithChanged(rawMap)
	return err
}

// validateRawScopeItemsWithChanged validates and normalizes raw `items[].item.<variant>` entries
// and reports whether any scope item was present/normalized so callers know to re-marshal rawMap.
func validateRawScopeItemsWithChanged(rawMap map[string]interface{}) (bool, error) {
	items, _ := rawMap["items"].([]interface{})
	pathKeys := []string{"absoluteUri", "absolute_uri", "uri", "path", "filePath", "file_path"}
	normalized := false
	for _, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		inner, ok := m["item"].(map[string]interface{})
		if !ok || inner == nil {
			continue
		}
		keys := make([]string, 0, len(inner))
		for k := range inner {
			keys = append(keys, k)
		}
		for _, k := range keys {
			rawSub := inner[k]
			sub, ok := rawSub.(map[string]interface{})
			if !ok || sub == nil {
				return false, fmt.Errorf("invalid_argument: malformed %s scope item", k)
			}
			normalized = true
			switch k {
			case "file", "directory":
				rawURI := extractScopeAbsoluteURI(sub)
				normURI, err := validateContextLocalURI(rawURI)
				if err != nil {
					return false, err
				}
				if _, err := validateScopeLocalPathFields(sub, []string{"uri", "path", "filePath", "file_path"}, false); err != nil {
					return false, err
				}
				inner[k] = map[string]interface{}{"absoluteUri": normURI}
			case "textBlock", "text_block":
				safeTB, err := sanitizeTextBlockScopeItem(sub)
				if err != nil {
					return false, err
				}
				delete(inner, "text_block")
				inner["textBlock"] = safeTB["textBlock"]
			case "link":
				rawURL, _ := sub["url"].(string)
				normURL, err := validateContextLinkURL(rawURL)
				if err != nil {
					return false, err
				}
				linkObj := map[string]interface{}{"url": normURL}
				if title, _ := sub["title"].(string); strings.TrimSpace(title) != "" {
					linkObj["title"] = strings.TrimSpace(title)
				}
				inner["link"] = linkObj
			case "fileLineRange", "file_line_range", "codeContext", "code_context":
				found, err := validateScopeLocalPathFields(sub, pathKeys, false)
				if err != nil {
					return false, err
				}
				for _, nestedKey := range []string{"file", "cci"} {
					if nested, exists := sub[nestedKey]; exists && nested != nil {
						nm, ok := nested.(map[string]interface{})
						if !ok {
							return false, fmt.Errorf("invalid_argument: malformed %s.%s scope item", k, nestedKey)
						}
						nf, err := validateScopeLocalPathFields(nm, pathKeys, false)
						if err != nil {
							return false, err
						}
						if nf {
							found = true
						}
					}
				}
				if !found {
					return false, fmt.Errorf("invalid_argument: %s scope item missing valid file path", k)
				}
			case "cciWithSubrange", "cci_with_subrange":
				found, err := validateScopeLocalPathFields(sub, pathKeys, false)
				if err != nil {
					return false, err
				}
				if nested, exists := sub["cci"]; exists && nested != nil {
					nm, ok := nested.(map[string]interface{})
					if !ok {
						return false, fmt.Errorf("invalid_argument: malformed %s.cci scope item", k)
					}
					nf, err := validateScopeLocalPathFields(nm, pathKeys, false)
					if err != nil {
						return false, err
					}
					if nf {
						found = true
					}
				}
				if !found {
					return false, fmt.Errorf("invalid_argument: %s scope item missing valid file path", k)
				}
			case "rule":
				if _, err := validateScopeLocalPathFields(sub, append([]string{"rulePath", "rule_path"}, pathKeys...), true); err != nil {
					return false, err
				}
			case "recipe", "dynamicContext", "dynamic_context":
				if err := validateScopeFlexibleURIOrPathFields(sub, append([]string{"url"}, pathKeys...)); err != nil {
					return false, err
				}
				if err := validateNoSmuggledScopePaths(sub, 0); err != nil {
					return false, err
				}
			case "slashCommand", "slash_command":
				// Validated and replaced server-side by expandSlashCommandsForLang.
			case "conversation", "plugin", "knowledge", "slack", "github", "jira",
				"googleDrive", "google_drive", "terminal", "browserPage", "browser_page":
				if err := validateNoSmuggledScopePaths(sub, 0); err != nil {
					return false, err
				}
			default:
				return false, fmt.Errorf("invalid_argument: unsupported context scopeItem %q", k)
			}
		}
	}
	return normalized, nil
}

// isTextBlockScopeItem reports whether an items[] entry is a ContextScopeItem.textBlock.
func isTextBlockScopeItem(it interface{}) bool {
	m, ok := it.(map[string]interface{})
	if !ok {
		return false
	}
	inner, ok := m["item"].(map[string]interface{})
	if !ok || inner == nil {
		return false
	}
	if _, exists := inner["textBlock"]; exists {
		return true
	}
	_, exists := inner["text_block"]
	return exists
}

// appendNormalizedContextItems injects client-provided `contextItems` into `rawMap["items"]` using
// LanguageServer's TextOrScopeItem contract so `@file` / `@dir` / `@conversation` / `Quote` attach natively.
// Quote (`textBlock`) items are placed before user text (after any leading slash commands) to mirror
// Antigravity Desktop's native `[quote-pill] <text>` ordering.
// All scopeItem keys are strictly allowlisted and local file/directory URIs are validated.
func appendNormalizedContextItems(rawMap map[string]interface{}) (bool, error) {
	rawContext, ok := rawMap["contextItems"].([]interface{})
	if !ok || len(rawContext) == 0 {
		return false, nil
	}
	items, _ := rawMap["items"].([]interface{})
	var quoteItems []interface{}
	for _, rc := range rawContext {
		cm, ok := rc.(map[string]interface{})
		if !ok {
			continue
		}
		if scopeItem, ok := cm["scopeItem"].(map[string]interface{}); ok && len(scopeItem) > 0 {
			safeScope, err := sanitizeContextScopeItem(scopeItem)
			if err != nil {
				return false, err
			}
			entry := map[string]interface{}{"item": safeScope}
			if _, isTB := safeScope["textBlock"]; isTB {
				quoteItems = append(quoteItems, entry)
			} else {
				items = append(items, entry)
			}
			continue
		}
		typ, _ := cm["type"].(string)
		uri, _ := cm["uri"].(string)
		path, _ := cm["path"].(string)
		if uri == "" && path != "" {
			uri = filePathToURI(path)
		}
		switch strings.ToLower(typ) {
		case "quote", "textblock", "text_block":
			rawContent, _ := cm["content"].(string)
			if strings.TrimSpace(rawContent) == "" {
				rawContent, _ = cm["text"].(string)
			}
			if strings.TrimSpace(rawContent) == "" {
				rawContent, _ = cm["label"].(string)
			}
			rawLabel, _ := cm["quoteLabel"].(string)
			if strings.TrimSpace(rawLabel) == "" {
				rawLabel, _ = cm["label"].(string)
			}
			tbSub := map[string]interface{}{
				"content": rawContent,
				"label":   sanitizeQuoteLabel(rawLabel),
			}
			if dl, _ := cm["displayLabel"].(string); strings.TrimSpace(dl) != "" {
				tbSub["displayLabel"] = dl
			}
			safeScope, err := sanitizeTextBlockScopeItem(tbSub)
			if err != nil {
				return false, err
			}
			quoteItems = append(quoteItems, map[string]interface{}{"item": safeScope})
		case "directory", "dir", "folder":
			if uri != "" {
				normURI, err := validateContextLocalURI(uri)
				if err != nil {
					return false, err
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"directory": map[string]interface{}{"absoluteUri": normURI},
					},
				})
			}
		case "conversation", "cascade", "chat":
			cid, _ := cm["cascadeId"].(string)
			title, _ := cm["label"].(string)
			if strings.TrimSpace(cid) != "" {
				conv := map[string]interface{}{"id": strings.TrimSpace(cid)}
				if strings.TrimSpace(title) != "" {
					conv["title"] = strings.TrimSpace(title)
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{"conversation": conv},
				})
			}
		case "link", "url":
			linkURL, _ := cm["url"].(string)
			if linkURL == "" {
				linkURL = uri
			}
			title, _ := cm["title"].(string)
			if title == "" {
				title, _ = cm["label"].(string)
			}
			if strings.TrimSpace(linkURL) != "" {
				normURL, err := validateContextLinkURL(linkURL)
				if err != nil {
					return false, err
				}
				linkObj := map[string]interface{}{"url": normURL}
				if strings.TrimSpace(title) != "" {
					linkObj["title"] = strings.TrimSpace(title)
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{"link": linkObj},
				})
			}
		default:
			if uri != "" {
				normURI, err := validateContextLocalURI(uri)
				if err != nil {
					return false, err
				}
				items = append(items, map[string]interface{}{
					"item": map[string]interface{}{
						"file": map[string]interface{}{"absoluteUri": normURI},
					},
				})
			}
		}
	}
	if len(quoteItems) > 0 {
		insertAt := 0
		for insertAt < len(items) {
			if m, ok := items[insertAt].(map[string]interface{}); ok {
				if _, _, isSlash := slashCommandName(m); isSlash {
					insertAt++
					continue
				}
			}
			break
		}
		merged := make([]interface{}, 0, len(items)+len(quoteItems)*2)
		merged = append(merged, items[:insertAt]...)
		for i, qi := range quoteItems {
			if i > 0 {
				merged = append(merged, map[string]interface{}{"text": " "})
			}
			merged = append(merged, qi)
		}
		if insertAt < len(items) {
			if nextMap, ok := items[insertAt].(map[string]interface{}); ok {
				if txt, ok := nextMap["text"].(string); ok && txt != "" && !strings.HasPrefix(txt, " ") && !strings.HasPrefix(txt, "\n") {
					nextCopy := make(map[string]interface{}, len(nextMap))
					for k, v := range nextMap {
						nextCopy[k] = v
					}
					nextCopy["text"] = " " + txt
					items[insertAt] = nextCopy
				}
			}
			merged = append(merged, items[insertAt:]...)
		}
		items = merged
	}
	rawMap["items"] = items
	delete(rawMap, "contextItems")
	return true, nil
}

// HandleContextMentions resolves `@` mentions across LanguageServer, workspace files, conversations, and rules.
func (p *Proxy) HandleContextMentions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Query        string `json:"query"`
		CascadeID    string `json:"cascadeId"`
		WorkspaceURI string `json:"workspaceUri"`
		Limit        int    `json:"limit"`
	}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req)
	} else {
		q := r.URL.Query()
		req.Query = q.Get("query")
		req.CascadeID = q.Get("cascadeId")
		req.WorkspaceURI = q.Get("workspaceUri")
	}
	if req.Limit <= 0 || req.Limit > 60 {
		req.Limit = 30
	}

	query := strings.TrimSpace(req.Query)
	queryLower := strings.ToLower(query)

	results := make([]ContextMentionItem, 0, req.Limit)
	seen := make(map[string]bool)
	addResult := func(it ContextMentionItem) {
		if len(results) >= req.Limit {
			return
		}
		key := it.Type + ":" + it.ID + ":" + it.URI + ":" + it.CascadeID
		if seen[key] {
			return
		}
		seen[key] = true
		results = append(results, it)
	}

	// 1. Upstream GetMatchingContextScopeItems (works when IDE has open buffers/repo context).
	if port, _ := p.ActiveUpstream(); port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		body, status, err := p.callUpstreamRPC(ctx, "GetMatchingContextScopeItems", map[string]interface{}{
			"currentTrajectoryId": req.CascadeID,
			"query":               query,
		})
		cancel()
		if err == nil && status == http.StatusOK {
			var up struct {
				Items []struct {
					File *struct {
						AbsoluteURI string `json:"absoluteUri"`
					} `json:"file"`
					Directory *struct {
						AbsoluteURI string `json:"absoluteUri"`
					} `json:"directory"`
					Conversation *struct {
						ID    string `json:"id"`
						Title string `json:"title"`
					} `json:"conversation"`
				} `json:"items"`
			}
			if json.Unmarshal(body, &up) == nil {
				for _, item := range up.Items {
					if item.File != nil && item.File.AbsoluteURI != "" {
						fp := uriToFilePath(item.File.AbsoluteURI)
						if !isSafeSearchResultPath(item.File.AbsoluteURI, fp, false) || (!isRemoteURI(item.File.AbsoluteURI) && strings.TrimSpace(fp) == "") {
							continue
						}
						addResult(ContextMentionItem{
							ID:        item.File.AbsoluteURI,
							Type:      "file",
							Label:     filepath.Base(fp),
							Detail:    fp,
							Path:      fp,
							URI:       item.File.AbsoluteURI,
							ScopeItem: map[string]interface{}{"file": map[string]interface{}{"absoluteUri": item.File.AbsoluteURI}},
						})
					} else if item.Directory != nil && item.Directory.AbsoluteURI != "" {
						fp := uriToFilePath(item.Directory.AbsoluteURI)
						if !isSafeSearchResultPath(item.Directory.AbsoluteURI, fp, true) || (!isRemoteURI(item.Directory.AbsoluteURI) && strings.TrimSpace(fp) == "") {
							continue
						}
						addResult(ContextMentionItem{
							ID:        item.Directory.AbsoluteURI,
							Type:      "directory",
							Label:     filepath.Base(fp) + "/",
							Detail:    fp,
							Path:      fp,
							URI:       item.Directory.AbsoluteURI,
							ScopeItem: map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": item.Directory.AbsoluteURI}},
						})
					} else if item.Conversation != nil && item.Conversation.ID != "" {
						addResult(ContextMentionItem{
							ID:        item.Conversation.ID,
							Type:      "conversation",
							Label:     firstNonEmpty(item.Conversation.Title, item.Conversation.ID),
							Detail:    LocalizeAPITextForLang(resolveRequestUILang(r), "会话引用"),
							CascadeID: item.Conversation.ID,
							ScopeItem: map[string]interface{}{"conversation": map[string]interface{}{"id": item.Conversation.ID, "title": item.Conversation.Title}},
						})
					}
				}
			}
		}
	}

	// Reject explicit workspaceUri values outside AllowedWorkspaceRoots() up front.
	if strings.TrimSpace(req.WorkspaceURI) != "" {
		if _, wsErr := validateWorkspaceDir(req.WorkspaceURI, true); wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
	}

	// 2. Local workspace files & directories scan.
	// Reserve slots for recent conversations when query is empty so non-empty repos do not crowd them out.
	wsPath := p.resolveMentionWorkspacePath(r.Context(), req.CascadeID, req.WorkspaceURI)
	if wsPath != "" {
		wsLimit := req.Limit - len(results)
		if queryLower == "" && req.Limit >= 8 {
			reserve := 5
			if req.Limit/4 < reserve {
				reserve = req.Limit / 4
			}
			if wsLimit > reserve {
				wsLimit -= reserve
			}
		}
		if wsLimit > 0 {
			for _, item := range scanWorkspaceMentions(r.Context(), wsPath, queryLower, wsLimit) {
				addResult(item)
			}
		}
	}

	// 3. Matching recent conversations (ordered newest-first) so user can reference another session via `@`.
	if len(results) < req.Limit {
		if port, token := p.ActiveUpstream(); port > 0 {
			if recents, err := p.fetchRecentConversationSummaries(port, token); err == nil {
				for _, conv := range recents {
					if conv.ID == "" || conv.ID == req.CascadeID {
						continue
					}
					if queryLower != "" && !strings.Contains(strings.ToLower(conv.Title), queryLower) && !strings.Contains(strings.ToLower(conv.ID), queryLower) {
						continue
					}
					addResult(ContextMentionItem{
						ID:        conv.ID,
						Type:      "conversation",
						Label:     firstNonEmpty(conv.Title, conv.ID),
						Detail:    LocalizeAPITextForLang(resolveRequestUILang(r), "历史会话"),
						CascadeID: conv.ID,
						ScopeItem: map[string]interface{}{"conversation": map[string]interface{}{"id": conv.ID, "title": conv.Title}},
					})
					if len(results) >= req.Limit {
						break
					}
				}
			}
		}
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"items": results,
	})
}

func (p *Proxy) resolveMentionWorkspacePath(ctx context.Context, cascadeID, workspaceURI string) string {
	if workspaceURI != "" {
		if valid, err := validateWorkspaceDir(workspaceURI, true); err == nil {
			return valid
		}
		return ""
	}
	port, token := p.ActiveUpstream()
	if cascadeID != "" && port > 0 {
		if root, err := p.resolveCascadeRepo(ctx, cascadeID, port, token); err == nil && root != "" {
			if valid, vErr := validateWorkspaceDir(root, true); vErr == nil {
				return valid
			}
		}
		if raw, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, cascadeID, port, token, 5*time.Second); err == nil && raw != nil {
			if len(raw.Trajectory.WorkspaceUris) > 0 {
				if valid, vErr := validateWorkspaceDir(raw.Trajectory.WorkspaceUris[0], true); vErr == nil {
					return valid
				}
			}
		}
	}
	return ""
}

func scanWorkspaceMentions(ctx context.Context, root, queryLower string, limit int) []ContextMentionItem {
	if root == "" || limit <= 0 {
		return nil
	}
	out := make([]ContextMentionItem, 0, limit)
	seen := make(map[string]bool)

	addPath := func(rel string, isDir bool) {
		if len(out) >= limit {
			return
		}
		rel = filepath.ToSlash(rel)
		if rel == "." || rel == "" {
			return
		}
		if queryLower != "" && !strings.Contains(strings.ToLower(rel), queryLower) {
			return
		}
		abs := filepath.Join(root, filepath.FromSlash(rel))
		uri := filePathToURI(abs)
		if seen[uri] {
			return
		}
		seen[uri] = true
		if isDir {
			out = append(out, ContextMentionItem{
				ID:        uri,
				Type:      "directory",
				Label:     filepath.Base(abs) + "/",
				Detail:    rel,
				Path:      abs,
				URI:       uri,
				ScopeItem: map[string]interface{}{"directory": map[string]interface{}{"absoluteUri": uri}},
			})
			return
		}
		out = append(out, ContextMentionItem{
			ID:        uri,
			Type:      "file",
			Label:     filepath.Base(abs),
			Detail:    rel,
			Path:      abs,
			URI:       uri,
			ScopeItem: map[string]interface{}{"file": map[string]interface{}{"absoluteUri": uri}},
		})
	}

	// Fast path via `git ls-files` inside git repositories.
	if _, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		cmdCtx, cancel := context.WithTimeout(ctx, 1200*time.Millisecond)
		cmd := procutil.HideWindow(exec.CommandContext(cmdCtx, "git", "-C", root, "ls-files", "-z"))
		outBytes, err := cmd.Output()
		cancel()
		if err == nil && len(outBytes) > 0 {
			dirSeen := make(map[string]bool)
			parts := bytes.Split(outBytes, []byte{0})
			var files []string
			for _, raw := range parts {
				if len(raw) == 0 {
					continue
				}
				rel := string(raw)
				files = append(files, rel)
				dir := filepath.ToSlash(filepath.Dir(rel))
				if dir != "." && !dirSeen[dir] {
					dirSeen[dir] = true
				}
			}
			// Prefer prefix/filename matches first.
			sort.SliceStable(files, func(i, j int) bool {
				bi := strings.ToLower(filepath.Base(files[i]))
				bj := strings.ToLower(filepath.Base(files[j]))
				pi := queryLower != "" && strings.HasPrefix(bi, queryLower)
				pj := queryLower != "" && strings.HasPrefix(bj, queryLower)
				if pi != pj {
					return pi
				}
				return len(files[i]) < len(files[j])
			})
			for d := range dirSeen {
				if len(out) >= limit/3 && queryLower == "" {
					break
				}
				absDir := filepath.Join(root, filepath.FromSlash(d))
				if lfi, lerr := os.Lstat(absDir); lerr != nil || lfi.Mode()&os.ModeSymlink != 0 || !IsSafeFilePath(absDir) {
					continue
				}
				addPath(d, true)
			}
			for _, f := range files {
				if len(out) >= limit {
					break
				}
				absFile := filepath.Join(root, filepath.FromSlash(f))
				if lfi, lerr := os.Lstat(absFile); lerr != nil || lfi.Mode()&os.ModeSymlink != 0 || !IsSafeFilePath(absFile) {
					continue
				}
				addPath(f, false)
			}
			return out
		}
	}

	skipDirs := map[string]bool{
		".git": true, "node_modules": true, "build": true, ".gradle": true,
		"DerivedData": true, "dist": true, ".next": true, "__pycache__": true,
	}
	visited := 0
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if len(out) >= limit || visited > 1500 {
			return filepath.SkipAll
		}
		rel, err := filepath.Rel(root, path)
		if err != nil || rel == "." {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if skipDirs[d.Name()] || !IsSafeFilePath(path) {
				return filepath.SkipDir
			}
			if strings.Count(filepath.ToSlash(rel), "/") > 4 {
				return filepath.SkipDir
			}
		} else if !IsSafeFilePath(path) {
			return nil
		}
		visited++
		addPath(rel, d.IsDir())
		return nil
	})
	return out
}

// HandleCascadeFork forks an existing conversation from a step index, optionally in a new git worktree.
func (p *Proxy) HandleCascadeFork(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID      string `json:"cascadeId"`
		StepIndex      int    `json:"stepIndex"`
		CreateWorktree bool   `json:"createWorktree"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	if strings.TrimSpace(req.CascadeID) == "" {
		writeRPCError(w, http.StatusBadRequest, "缺少 cascadeId")
		return
	}

	target := "FORK_TARGET_CURRENT_WORKSPACE"
	if req.CreateWorktree {
		target = "FORK_TARGET_NEW_WORKTREE"
	}

	payload := map[string]interface{}{
		"sourceCascadeId":     req.CascadeID,
		"forkAtStepIndex":     req.StepIndex,
		"targetForkWorkspace": target,
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(ctx, "ForkConversation", payload)
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, strings.TrimSpace(string(body)))
		return
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		writeRPCError(w, http.StatusBadGateway, "上游分叉响应解析失败")
		return
	}
	cid, _ := resp["newCascadeId"].(string)
	if cid == "" {
		cid, _ = resp["cascadeId"].(string)
	}
	if cid == "" {
		cid, _ = resp["cascade_id"].(string)
	}
	if cid != "" {
		port, token := p.ActiveUpstream()
		parentTitle := p.lookupCascadeTitle(req.CascadeID, port, token)
		recordForkLineage(cid, req.CascadeID, parentTitle, req.StepIndex, req.CreateWorktree)
		defaultBtwTracker.remove(cid)
		ClearTrajectoryCache(cid)
		defaultSummaryEnrichment.Invalidate(cid)
		p.invalidateAllTrajectories()
	}
	p.notifyStreamTouch(cid)
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"cascadeId":      cid,
		"parentCascadeId": req.CascadeID,
		"forkStepIndex":  req.StepIndex,
		"createWorktree": req.CreateWorktree,
		"raw":            resp,
	})
}

// HandleWorktree manages Git worktrees via CreateWorktree / CheckoutWorktree / GetWorktreeDiff / DeleteWorktree.
func (p *Proxy) HandleWorktree(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	action := strings.TrimPrefix(r.URL.Path, "/gateway/worktree/")
	var req struct {
		RepoURI                   string `json:"repoUri"`
		WorkspacePath             string `json:"workspacePath"`
		BaseBranchName            string `json:"baseBranchName"`
		WorktreeName              string `json:"worktreeName"`
		WorktreeDirURI            string `json:"worktreeDirUri"`
		TargetWorkspaceURI        string `json:"targetWorkspaceUri"`
		DeleteWorktreeAfterCheck  bool   `json:"deleteWorktreeAfterCheckout"`
		StartSession              bool   `json:"startSession"`
		Prompt                    string `json:"prompt"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	if req.RepoURI == "" && req.WorkspacePath != "" {
		req.RepoURI = filePathToURI(req.WorkspacePath)
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	switch action {
	case "create":
		if req.RepoURI == "" {
			writeRPCError(w, http.StatusBadRequest, "缺少 repoUri")
			return
		}
		validRepo, wsErr := validateWorkspaceDir(req.RepoURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		req.RepoURI = filePathToURI(validRepo)
		if req.WorktreeName == "" {
			req.WorktreeName = fmt.Sprintf("mgy-%d", time.Now().Unix()%100000)
		} else if !validWorktreeNameRe.MatchString(req.WorktreeName) || req.WorktreeName == "." || req.WorktreeName == ".." {
			writeRPCError(w, http.StatusBadRequest, "无效的 worktree 名称")
			return
		}
		if req.BaseBranchName != "" && (!validBranchNameRe.MatchString(req.BaseBranchName) || strings.HasPrefix(req.BaseBranchName, "-")) {
			writeRPCError(w, http.StatusBadRequest, "无效的基准分支名称")
			return
		}
		payload := map[string]interface{}{
			"repoUri":        req.RepoURI,
			"baseBranchName": req.BaseBranchName,
			"worktreeName":   req.WorktreeName,
		}
		body, status, err := p.callUpstreamRPC(ctx, "CreateWorktree", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		var wt struct {
			WorktreeDirURI string `json:"worktreeDirUri"`
			WorktreeName   string `json:"worktreeName"`
		}
		_ = json.Unmarshal(body, &wt)
		cascadeID := ""
		if req.StartSession && wt.WorktreeDirURI != "" {
			cBody, cStatus, cErr := p.callUpstreamRPC(ctx, "StartCascade", map[string]interface{}{
				"workspaceUris": []string{wt.WorktreeDirURI},
			})
			if cErr == nil && cStatus == http.StatusOK {
				var started struct {
					CascadeID string `json:"cascadeId"`
				}
				if json.Unmarshal(cBody, &started) == nil {
					cascadeID = started.CascadeID
				}
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":             true,
			"worktreeDirUri": wt.WorktreeDirURI,
			"worktreeName":   firstNonEmpty(wt.WorktreeName, req.WorktreeName),
			"cascadeId":      cascadeID,
		})
	case "checkout":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		if req.TargetWorkspaceURI != "" {
			validTarget, tErr := validateWorkspaceDir(req.TargetWorkspaceURI, true)
			if tErr != nil {
				writeRPCError(w, http.StatusForbidden, tErr.Error())
				return
			}
			req.TargetWorkspaceURI = filePathToURI(validTarget)
		}
		body, status, err := p.callUpstreamRPC(ctx, "CheckoutWorktree", map[string]interface{}{
			"worktreeDirUri":              req.WorktreeDirURI,
			"targetWorkspaceUri":          req.TargetWorkspaceURI,
			"deleteWorktreeAfterCheckout": req.DeleteWorktreeAfterCheck,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "raw": json.RawMessage(body)})
	case "diff":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		body, status, err := p.callUpstreamRPC(ctx, "GetWorktreeDiff", map[string]interface{}{
			"worktreeDirUri": req.WorktreeDirURI,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	case "delete":
		validWT, wsErr := validateWorkspaceDir(req.WorktreeDirURI, true)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		req.WorktreeDirURI = filePathToURI(validWT)
		body, status, err := p.callUpstreamRPC(ctx, "DeleteWorktree", map[string]interface{}{
			"worktreeDirUri": req.WorktreeDirURI,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, strings.TrimSpace(string(body)))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// HandleCreateProject registers a local folder path as an Antigravity workspace project
// using ResolveFolder + CreateProject RPC (falling back to local ~/.gemini/config/projects JSON if offline).
func (p *Proxy) HandleCreateProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Path         string `json:"path"`
		Name         string `json:"name"`
		StartSession bool   `json:"startSession"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	validPath, wsErr := validateWorkspaceDir(req.Path, true)
	if wsErr != nil {
		status := http.StatusForbidden
		switch wsErr.Error() {
		case "无效的工作区路径", "工作区路径必须为绝对路径", "不能将系统根目录作为工作区", "工作区路径不是目录", "工作区目录不存在", "无法解析用户主目录":
			status = http.StatusBadRequest
		}
		writeRPCError(w, status, wsErr.Error())
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	created, alreadyExists, statusCode, regErr := p.registerProjectFolder(ctx, validPath, req.Name)
	if regErr != nil {
		writeRPCError(w, statusCode, regErr.Error())
		return
	}

	cascadeID := ""
	port, _ := p.ActiveUpstream()
	if req.StartSession && port > 0 {
		cascadeID = p.startCascadeForProject(ctx, created.ID, created.URI)
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":            true,
		"alreadyExists": alreadyExists,
		"project":       created,
		"cascadeId":     cascadeID,
	})
}

// registerProjectFolder ensures an existing local folder is registered in Antigravity's official project list
// (via CreateProject RPC when upstream is connected, or ~/.gemini/config/projects JSON when offline).
func (p *Proxy) registerProjectFolder(ctx context.Context, cleanPath, preferredName string) (ProjectItem, bool, int, error) {
	cleanPath = filepath.Clean(cleanPath)
	folderURI := normalizeURI(filePathToURI(cleanPath))
	if folderURI == "" {
		return ProjectItem{}, false, http.StatusBadRequest, fmt.Errorf("无法解析该路径的 URI")
	}

	name := strings.TrimSpace(preferredName)
	if name == "" {
		name = filepath.Base(cleanPath)
	}
	if name == "" || name == "/" || name == "\\" || name == "." {
		return ProjectItem{}, false, http.StatusBadRequest, fmt.Errorf("无效的文件夹名称")
	}

	// Avoid creating duplicate entries if this folder is already registered.
	if existing, err := p.GetProjects(); err == nil {
		cleanResolved := evalSymlinksExistingPrefix(cleanPath)
		for _, prj := range existing {
			if normalizeURI(prj.URI) == folderURI || (prj.Path != "" && (sameLocalPath(prj.Path, cleanPath) || sameLocalPath(evalSymlinksExistingPrefix(prj.Path), cleanResolved))) {
				return prj, true, http.StatusOK, nil
			}
		}
	}

	port, _ := p.ActiveUpstream()
	isGit, defaultBranch := p.detectProjectFolderType(ctx, port, cleanPath, folderURI)
	if isGit && defaultBranch == "" {
		defaultBranch = detectLocalGitBranch(ctx, cleanPath)
	}

	projectID := newUUIDv4()
	var resourceObj map[string]interface{}
	if isGit {
		resourceObj = map[string]interface{}{
			"gitFolder": map[string]interface{}{
				"folderUri":     folderURI,
				"defaultBranch": defaultBranch,
			},
		}
	} else {
		resourceObj = map[string]interface{}{
			"folderUri": folderURI,
		}
	}

	if port > 0 {
		payload := map[string]interface{}{
			"project": map[string]interface{}{
				"id":   projectID,
				"name": name,
				"projectResources": map[string]interface{}{
					"resources": []interface{}{resourceObj},
				},
				"isWorkspaceOnly": false,
				"settings":        map[string]interface{}{},
			},
		}
		body, status, err := p.callUpstreamRPC(ctx, "CreateProject", payload)
		if err != nil {
			return ProjectItem{}, false, status, err
		}
		if status != http.StatusOK {
			return ProjectItem{}, false, status, fmt.Errorf("%s", firstNonEmpty(strings.TrimSpace(string(body)), fmt.Sprintf("CreateProject failed (%d)", status)))
		}
	} else {
		if err := writeFallbackGeminiProjectFile(projectID, name, resourceObj); err != nil {
			return ProjectItem{}, false, http.StatusInternalServerError, fmt.Errorf("保存工作区配置失败: %w", err)
		}
	}

	p.invalidateProjectsCache()

	now := time.Now()
	created := ProjectItem{
		ID:          projectID,
		Name:        name,
		URI:         folderURI,
		Path:        cleanPath,
		IsWorkspace: false,
		LastActive:  &now,
	}
	return created, false, http.StatusOK, nil
}

func detectLocalGitBranch(ctx context.Context, repoDir string) string {
	bCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := procutil.HideWindow(exec.CommandContext(bCtx, "git", "-C", repoDir, "rev-parse", "--abbrev-ref", "HEAD"))
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	branch := strings.TrimSpace(string(out))
	if branch == "" || branch == "HEAD" {
		return ""
	}
	return branch
}

func (p *Proxy) detectProjectFolderType(ctx context.Context, port int, cleanPath, folderURI string) (bool, string) {
	isGit := false
	defaultBranch := ""
	if port > 0 {
		rCtx, rCancel := context.WithTimeout(ctx, 3*time.Second)
		body, status, err := p.callUpstreamRPC(rCtx, "ResolveFolder", map[string]interface{}{
			"folderUri": folderURI,
		})
		rCancel()
		if err == nil && status == http.StatusOK {
			var resolved struct {
				ResourceType string `json:"resourceType"`
			}
			if json.Unmarshal(body, &resolved) == nil && resolved.ResourceType == "FOLDER_TYPE_GIT_FOLDER" {
				isGit = true
			}
		} else if _, statErr := os.Stat(filepath.Join(cleanPath, ".git")); statErr == nil {
			isGit = true
		}

		if isGit {
			gCtx, gCancel := context.WithTimeout(ctx, 2*time.Second)
			gBody, gStatus, gErr := p.callUpstreamRPC(gCtx, "GetRepoInfos", map[string]interface{}{
				"repoUris": []string{folderURI},
			})
			gCancel()
			if gErr == nil && gStatus == http.StatusOK {
				var repoResp struct {
					Repos []struct {
						Branches []struct {
							Name            string `json:"name"`
							IsCurrentBranch bool   `json:"isCurrentBranch"`
						} `json:"branches"`
					} `json:"repos"`
				}
				if json.Unmarshal(gBody, &repoResp) == nil && len(repoResp.Repos) > 0 {
					for _, b := range repoResp.Repos[0].Branches {
						if b.IsCurrentBranch && b.Name != "" {
							defaultBranch = b.Name
							break
						}
					}
				}
			}
		}
		return isGit, defaultBranch
	}

	if _, statErr := os.Stat(filepath.Join(cleanPath, ".git")); statErr == nil {
		isGit = true
	}
	return isGit, defaultBranch
}

func (p *Proxy) startCascadeForProject(ctx context.Context, projectID, folderURI string) string {
	payload := map[string]interface{}{}
	if projectID != "" {
		payload["source"] = "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT"
		payload["workspaceUris"] = []string{}
		payload["projectEnvConfig"] = map[string]interface{}{
			"projectId":                 projectID,
			"defaultProjectEnvironment": map[string]interface{}{},
		}
	} else {
		payload["source"] = "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"
		payload["workspaceUris"] = []string{folderURI}
	}
	cBody, cStatus, cErr := p.callUpstreamRPC(ctx, "StartCascade", payload)
	if cErr == nil && cStatus == http.StatusOK {
		var started struct {
			CascadeID string `json:"cascadeId"`
		}
		if json.Unmarshal(cBody, &started) == nil {
			return started.CascadeID
		}
	}
	return ""
}

func writeFallbackGeminiProjectFile(projectID, name string, resourceObj map[string]interface{}) error {
	dirs := getGeminiConfigProjectsDirs()
	if len(dirs) == 0 {
		return fmt.Errorf("cannot resolve projects config directory")
	}
	projDir := filepath.Clean(dirs[0])
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		return err
	}
	doc := map[string]interface{}{
		"id":   projectID,
		"name": name,
		"projectResources": map[string]interface{}{
			"resources": []interface{}{resourceObj},
		},
		"permissionGrants": map[string]interface{}{
			"v2Migrated": true,
		},
		"settings":        map[string]interface{}{},
		"isWorkspaceOnly": false,
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(projDir, projectID+".json"), append(raw, '\n'), 0o644)
}

func newUUIDv4() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
