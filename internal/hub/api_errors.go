package hub

import (
	"bufio"
	"fmt"
	"net"
	"net/http"
	"strings"

	"antigravity-mobile/internal/i18n"
)

type hubLangResponseWriter struct {
	http.ResponseWriter
	uiLang string
}

func (w *hubLangResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *hubLangResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *hubLangResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, fmt.Errorf("hijacker not supported")
}

func resolveHubLang(r *http.Request) string {
	if r == nil {
		return i18n.GetLang()
	}
	cookieVal := ""
	if c, err := r.Cookie("mgy_lang"); err == nil && c != nil {
		cookieVal = c.Value
	}
	queryLang := ""
	if r.URL != nil {
		queryLang = r.URL.Query().Get("lang")
	}
	return i18n.ResolveHTTPLang(
		r.Header.Get("X-Mgy-Lang"),
		queryLang,
		cookieVal,
		r.Header.Get("Accept-Language"),
	)
}

func withHubLang(w http.ResponseWriter, r *http.Request) http.ResponseWriter {
	if w == nil {
		return w
	}
	if _, already := w.(*hubLangResponseWriter); already {
		return w
	}
	return &hubLangResponseWriter{ResponseWriter: w, uiLang: resolveHubLang(r)}
}

func hubResponseWriterLang(w http.ResponseWriter) string {
	for w != nil {
		if lw, ok := w.(*hubLangResponseWriter); ok {
			return lw.uiLang
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			break
		}
		w = u.Unwrap()
	}
	return i18n.GetLang()
}

type hubAPIErrEntry struct {
	code string
	key  string
}

var hubExactAPIErrors = map[string]hubAPIErrEntry{
	"method not allowed":                                                                  {code: "method_not_allowed", key: "api.err.method_not_allowed"},
	"invalid json":                                                                        {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid json body":                                                                   {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid ai-assist prefs json body":                                                   {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid request path":                                                                {code: "invalid_request_path", key: "api.err.hub_invalid_request_path"},
	"missing request body":                                                                {code: "missing_body", key: "api.err.missing_body"},
	"failed to read request body":                                                         {code: "read_body_failed", key: "api.err.read_body_failed"},
	"failed to read permissions body":                                                     {code: "read_body_failed", key: "api.err.read_body_failed"},
	"failed to read ai-assist prefs body":                                                 {code: "read_body_failed", key: "api.err.read_body_failed"},
	"request body too large":                                                              {code: "body_too_large", key: "api.err.body_too_large"},
	"ai-assist prefs body too large":                                                      {code: "body_too_large", key: "api.err.body_too_large"},
	"unauthorized: authentication required":                                               {code: "unauthorized", key: "api.err.unauthorized"},
	"unauthorized node token":                                                             {code: "hub_node_token_unauthorized", key: "api.err.hub_node_token_unauthorized"},
	"forbidden: hub node token is restricted to /api/v1/hub/internal/event":               {code: "hub_node_token_restricted", key: "api.err.hub_node_token_restricted"},
	"hub mode is not enabled (local dual-upstream only)":                                  {code: "hub_not_enabled", key: "api.err.hub_not_enabled"},
	"local proxy unavailable":                                                             {code: "hub_local_proxy_unavailable", key: "api.err.hub_local_proxy_unavailable"},
	"local node unavailable in headless hub mode":                                         {code: "hub_headless_no_local", key: "api.err.hub_headless_no_local"},
	"forbidden: guest share context required":                                             {code: "guest_context_required", key: "api.err.guest_context_required"},
	"forbidden: guest share cannot select hub nodes":                                      {code: "guest_cannot_select_hub", key: "api.err.guest_cannot_select_hub"},
	"forbidden: guest share requires local node":                                          {code: "guest_requires_local", key: "api.err.guest_requires_local"},
	"forbidden: endpoint not permitted for guest share":                                   {code: "guest_not_permitted", key: "api.err.guest_not_permitted"},
	"forbidden: guest share cannot post message":                                          {code: "guest_cannot_post", key: "api.err.guest_cannot_post"},
	"forbidden: guest share is not active":                                                {code: "guest_inactive", key: "api.err.guest_inactive"},
	"forbidden: guest cascade mismatch":                                                   {code: "guest_cascade_mismatch", key: "api.err.guest_cascade_mismatch"},
	"forbidden: guest interaction cascade mismatch":                                       {code: "guest_cascade_mismatch", key: "api.err.guest_cascade_mismatch"},
	"forbidden: guest share cannot send interaction":                                      {code: "guest_cannot_interact", key: "api.err.guest_cannot_interact"},
	"forbidden: local admin required":                                                     {code: "hub_local_admin_required", key: "api.err.hub_local_admin_required"},
	"forbidden: local admin access required":                                              {code: "hub_local_admin_required", key: "api.err.hub_local_admin_required"},
	"node id is required":                                                                 {code: "hub_node_id_required", key: "api.err.hub_node_id_required"},
	"cannot remove built-in virtual node":                                                 {code: "hub_cannot_remove_virtual", key: "api.err.hub_cannot_remove_virtual"},
	"node not found":                                                                      {code: "hub_node_not_found", key: "api.err.hub_node_not_found"},
	"forbidden: hub node registration is restricted to direct lan callers":                {code: "hub_register_lan_only", key: "api.err.hub_register_lan_only"},
	"too many registration attempts":                                                      {code: "too_many_register", key: "api.err.too_many_register"},
	"base_url or valid port is required":                                                  {code: "hub_base_url_or_port_required", key: "api.err.hub_base_url_or_port_required"},
	"invalid node url":                                                                    {code: "hub_invalid_node_url", key: "api.err.hub_invalid_node_url"},
	"forbidden: non-loopback caller cannot register loopback base_url":                    {code: "hub_loopback_forbidden", key: "api.err.hub_loopback_forbidden"},
	"forbidden: event node_id does not match authenticated node token":                    {code: "hub_event_node_mismatch", key: "api.err.hub_event_node_mismatch"},
	"conflict: cascade is owned by another node":                                          {code: "hub_cascade_other_node", key: "api.err.hub_cascade_other_node"},
	"file not found on any online node":                                                   {code: "hub_file_not_found_nodes", key: "api.err.hub_file_not_found_nodes"},
	"no online nodes accepted permission update":                                          {code: "hub_no_node_accepted_perms", key: "api.err.hub_no_node_accepted_perms"},
	"no online nodes available for ai assist preferences":                                 {code: "hub_no_online_ai_prefs", key: "api.err.hub_no_online_ai_prefs"},
	"no online nodes accepted ai assist preference update":                                {code: "hub_no_node_accepted_ai_prefs", key: "api.err.hub_no_node_accepted_ai_prefs"},
	"no active antigravity upstream on hub nodes":                                         {code: "hub_no_upstream_nodes", key: "api.err.hub_no_upstream_nodes"},
	"slash commands unavailable from hub nodes":                                           {code: "hub_no_slash_nodes", key: "api.err.hub_no_slash_nodes"},
	"failed to communicate with hub node":                                                 {code: "hub_node_request_failed", key: "api.err.hub_node_request_failed"},
	"forbidden: hub pairing is only allowed over direct private lan":                      {code: "hub_pair_lan_only", key: "api.err.hub_pair_lan_only"},
	"too many hub pairing requests; please wait a minute":                                 {code: "too_many_hub_pair", key: "api.err.too_many_hub_pair"},
	"hub_id is required":                                                                  {code: "hub_id_required", key: "api.err.hub_id_required"},
	"hub id or name is required":                                                          {code: "hub_id_or_name_required", key: "api.err.hub_id_or_name_required"},
	"hub_id and nonce (16..128 chars) are required":                                       {code: "hub_id_and_nonce_required", key: "api.err.hub_id_and_nonce_required"},
	"hub_challenge_nonce must be 16..128 characters":                                      {code: "hub_nonce_invalid", key: "api.err.hub_nonce_invalid"},
	"invalid hub_url: must be a direct lan/loopback url":                                  {code: "hub_invalid_url", key: "api.err.hub_invalid_url"},
	"too many confirmation attempts; please wait":                                         {code: "too_many_confirm", key: "api.err.too_many_confirm"},
	"confirmation code is required":                                                       {code: "hub_confirm_code_required", key: "api.err.hub_confirm_code_required"},
	"challenge does not belong to this hub":                                               {code: "hub_challenge_mismatch", key: "api.err.hub_challenge_mismatch"},
	"pairing session expired or not found; please request a new code":                     {code: "hub_session_expired", key: "api.err.hub_session_expired"},
	"invalid confirmation code; session invalidated after 3 failed attempts":              {code: "hub_confirm_invalid", key: "api.err.hub_confirm_invalid"},
	"failed to persist hub authorization":                                                 {code: "hub_persist_auth_failed", key: "api.err.hub_persist_auth_failed"},
	"forbidden: hub verification is only allowed over direct private lan":                 {code: "hub_verify_lan_only", key: "api.err.hub_verify_lan_only"},
	"too many verify requests":                                                            {code: "too_many_verify", key: "api.err.too_many_verify"},
	"hub not paired with this node":                                                       {code: "hub_not_paired", key: "api.err.hub_not_paired"},
	"local socket address unavailable for verification":                                   {code: "hub_verify_socket_unavailable", key: "api.err.hub_verify_socket_unavailable"},
	"hub link not found":                                                                  {code: "hub_link_not_found", key: "api.err.hub_link_not_found"},
}

func lookupHubAPIError(lang, msg string) (code, localized string, ok bool) {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return "", "", false
	}
	if entry, found := hubExactAPIErrors[strings.ToLower(trimmed)]; found {
		return entry.code, i18n.CatFor(lang, entry.key), true
	}
	return "", "", false
}
