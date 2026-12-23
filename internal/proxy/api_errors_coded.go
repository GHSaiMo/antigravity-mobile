package proxy

import (
	"strings"

	"antigravity-mobile/internal/i18n"
)

type apiErrEntry struct {
	code string
	key  string
}

var proxyExactAPIErrors = map[string]apiErrEntry{
	"method not allowed":                                                 {code: "method_not_allowed", key: "api.err.method_not_allowed"},
	"invalid json":                                                       {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid json body":                                                  {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid json payload":                                               {code: "invalid_json", key: "api.err.invalid_json"},
	"invalid request body":                                               {code: "invalid_request", key: "api.err.invalid_request"},
	"missing request body":                                               {code: "missing_body", key: "api.err.missing_body"},
	"failed to read request body":                                        {code: "read_body_failed", key: "api.err.read_body_failed"},
	"request body too large":                                             {code: "body_too_large", key: "api.err.body_too_large"},
	"failed to encode response":                                          {code: "encode_failed", key: "api.err.encode_failed"},
	"sidecarid cannot be empty":                                          {code: "sidecar_id_required", key: "api.err.sidecar_id_required"},
	"invalid sidecarid":                                                  {code: "invalid_sidecar_id", key: "api.err.invalid_sidecar_id"},
	"upstream language_server unavailable":                               {code: "upstream_unavailable", key: "api.err.upstream_unavailable"},
	"antigravity language_server unavailable":                            {code: "upstream_unavailable", key: "api.err.upstream_unavailable"},
	"cron expression cannot be empty":                                    {code: "cron_empty", key: "api.err.cron_empty"},
	"prompt cannot be empty":                                             {code: "prompt_empty", key: "api.err.prompt_empty"},
	"pluginid cannot be empty":                                           {code: "plugin_id_required", key: "api.err.plugin_id_required"},
	"plugin installation is disabled by organization administrator":      {code: "plugin_install_org_disabled", key: "api.err.plugin_install_org_disabled"},
	"invalid install response from upstream":                             {code: "invalid_install_resp", key: "api.err.invalid_install_resp"},
	"grant cannot be empty":                                              {code: "grant_empty", key: "api.err.grant_empty"},
	"ids cannot be empty":                                                {code: "ids_empty", key: "api.err.ids_empty"},
	"cascadeid is required":                                              {code: "cascade_id_required", key: "api.err.cascade_id_required"},
	"missing cascadeid":                                                  {code: "cascade_id_required", key: "api.err.cascade_id_required"},
	"invalid cascadeid":                                                  {code: "invalid_cascade_id", key: "api.err.invalid_cascade_id"},
	"invalid scopekey":                                                   {code: "invalid_scope_key", key: "api.err.invalid_scope_key"},
	"invalid coordinatorid":                                              {code: "invalid_coordinator_id", key: "api.err.invalid_coordinator_id"},
	"workername cannot be empty":                                         {code: "worker_name_required", key: "api.err.worker_name_required"},
	"invalid workername":                                                 {code: "invalid_worker_name", key: "api.err.invalid_worker_name"},
	"invalid target conversation":                                        {code: "invalid_target_conv", key: "api.err.invalid_target_conv"},
	"no active swarm found for this conversation":                        {code: "no_active_swarm", key: "api.err.no_active_swarm"},
	"turbo mode disabled by host policy":                                 {code: "turbo_disabled", key: "api.err.turbo_disabled"},
	"terminal access disabled by host policy":                            {code: "terminal_disabled", key: "api.err.terminal_disabled"},
	"remote update disabled by host policy":                              {code: "remote_update_disabled", key: "api.err.remote_update_disabled"},
	"draft text exceeds 512kb limit":                                     {code: "draft_too_large", key: "api.err.draft_too_large"},
	"feedback text cannot be empty":                                      {code: "feedback_empty", key: "api.err.feedback_empty"},
	"file not found":                                                     {code: "file_not_found", key: "api.err.file_not_found"},
	"access to file is restricted":                                       {code: "file_restricted", key: "api.err.file_restricted"},
	"path is a directory":                                                {code: "path_is_dir", key: "api.err.path_is_dir"},
	"not a regular file":                                                 {code: "not_regular_file", key: "api.err.not_regular_file"},
	"uri or cascade_id is required":                                      {code: "uri_or_cascade_required", key: "api.err.uri_or_cascade_required"},
	"attachment not found":                                               {code: "attachment_not_found", key: "api.err.attachment_not_found"},
	"invalid attachment id":                                              {code: "invalid_attachment_id", key: "api.err.invalid_attachment_id"},
	"invalid artifact path":                                              {code: "invalid_artifact_path", key: "api.err.invalid_artifact_path"},
	"invalid log filename":                                               {code: "invalid_log_filename", key: "api.err.invalid_log_filename"},
	"invalid voice path":                                                 {code: "invalid_voice_path", key: "api.err.invalid_voice_path"},
	"managed queue dispatch already in progress":                         {code: "queue_dispatch_in_progress", key: "api.err.queue_dispatch_in_progress"},
	"no matching managed queue items":                                    {code: "queue_no_matching", key: "api.err.queue_no_matching"},
	"no matching running task found":                                     {code: "no_running_task", key: "api.err.no_running_task"},
	"cannot determine user home":                                         {code: "user_home_unavailable", key: "api.err.user_home_unavailable"},
	"inbox unavailable":                                                  {code: "inbox_unavailable", key: "api.err.inbox_unavailable"},
	"request canceled":                                                   {code: "request_canceled", key: "api.err.request_canceled"},
	"upstream response aborted":                                          {code: "upstream_aborted", key: "api.err.upstream_aborted"},
	"upstream rpc error":                                                 {code: "upstream_rpc_error", key: "api.err.upstream_rpc_error"},
	"upstream search failed":                                             {code: "upstream_search_failed", key: "api.err.upstream_search_failed"},
	"upstream readprojects failed":                                       {code: "upstream_read_projects_failed", key: "api.err.upstream_read_projects_failed"},
	"websocket origin not allowed":                                       {code: "ws_origin_denied", key: "api.err.ws_origin_denied"},
	"websocket upgrade must use /api/v1/e2ee/ws":                         {code: "ws_e2ee_required", key: "api.err.ws_e2ee_required"},
	"upgrade required":                                                   {code: "upgrade_required", key: "api.err.upgrade_required"},
	"templates array is required":                                        {code: "templates_required", key: "api.err.templates_required"},
	"pending step index changed; please review before approving":         {code: "pending_step_changed", key: "api.err.pending_step_changed"},
	"forbidden: guest share cannot trigger compact":                      {code: "guest_cannot_compact", key: "api.err.guest_cannot_compact"},
}

type apiErrPrefix struct {
	prefix string
	code   string
	key    string
}

var proxyPrefixAPIErrors = []apiErrPrefix{
	{prefix: "invalid request: ", code: "invalid_request", key: "api.err.invalid_request_detail"},
	{prefix: "invalid request body: ", code: "invalid_request", key: "api.err.invalid_request_detail"},
	{prefix: "unsupported action: ", code: "unsupported_action", key: "api.err.unsupported_action"},
	{prefix: "automation not found: ", code: "automation_not_found", key: "api.err.automation_not_found"},
	{prefix: "upstream call failed: ", code: "upstream_call_failed", key: "api.err.upstream_call_failed"},
	{prefix: "existing schedule has malformed cron expression; please fix cron before saving: ", code: "cron_malformed", key: "api.err.cron_malformed"},
	{prefix: "failed to save preferences: ", code: "save_prefs_failed", key: "api.err.save_prefs_failed"},
}

func lookupProxyAPIError(lang, msg string) (code, localized string, ok bool) {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return "", "", false
	}
	lower := strings.ToLower(trimmed)
	if entry, found := proxyExactAPIErrors[lower]; found {
		return entry.code, i18n.CatFor(lang, entry.key), true
	}
	for _, p := range proxyPrefixAPIErrors {
		if strings.HasPrefix(lower, p.prefix) {
			detail := strings.TrimSpace(trimmed[len(p.prefix):])
			return p.code, i18n.CatKVFor(lang, p.key, "detail", detail), true
		}
	}
	return "", "", false
}
