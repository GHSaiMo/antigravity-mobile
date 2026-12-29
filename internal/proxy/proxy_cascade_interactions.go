package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
)

func (p *Proxy) setCascadePlanExecuteAnnotation(cascadeID string, port int, token string, enabled bool) bool {
	if cascadeID == "" || port == 0 || p.shortClient == nil {
		return false
	}
	payload, err := json.Marshal(map[string]interface{}{
		"cascadeId":        cascadeID,
		"mergeAnnotations": true,
		"annotations": map[string]interface{}{
			"planExecute": enabled,
		},
	})
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	annURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/UpdateConversationAnnotations")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, annURL, bytes.NewReader(payload))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.shortClient.Do(req)
	if err != nil {
		slog.Warn("[Proxy] UpdateConversationAnnotations(planExecute) failed (will retry on next turn)",
			"cascadeId", shortCascadeID(cascadeID), "enabled", enabled, "err", err)
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		slog.Warn("[Proxy] UpdateConversationAnnotations(planExecute) returned non-2xx (will retry on next turn)",
			"cascadeId", shortCascadeID(cascadeID), "enabled", enabled, "status", resp.StatusCode)
		return false
	}
	return true
}

func (p *Proxy) handleJetboxWriteState(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	// Protect against OOM for excessively large state requests by limiting to 5MB
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		writeAPIError(w, r, http.StatusBadRequest, "read_body_failed", "api.err.read_body_failed")
		return
	}
	defer cleanup()
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	if config.GetDisableTurbo() && jetboxWriteStateRequestsTurbo(bodyBytes) {
		writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
		return
	}
	if jetboxWriteStateTouchesPermissions(bodyBytes) {
		p.noteUserPermissionMutation()
	}

	forwardBody := bodyBytes
	touchedDeliveryStrategy := false
	var stateReq struct {
		AppState struct {
			LastSelectedAgentModel string `json:"lastSelectedAgentModel"`
		} `json:"appState"`
		UserConfig struct {
			UserSettings map[string]interface{} `json:"userSettings"`
		} `json:"userConfig"`
	}
	if err := json.Unmarshal(bodyBytes, &stateReq); err == nil {
		if _, hasDS := stateReq.UserConfig.UserSettings["queuedMessageDeliveryStrategy"]; hasDS {
			touchedDeliveryStrategy = true
		}
		model := strings.TrimSpace(stateReq.AppState.LastSelectedAgentModel)
		if model != "" {
			p.ensureLiveModels(r.Context())
			isCLI := p.IsCLIUpstream()
			allowSynth := p.allowSyntheticOrchestrator()
			cascadeID := r.Header.Get("X-Cascade-Id")
			if cascadeID == "" {
				cascadeID = r.URL.Query().Get("cascade_id")
			}
			// Guard against async client switchModel(activeModelEnum) races on Desktop: synthetic
			// Orchestrator+effort options omit Enum so older clients fall back to the bare
			// anchor enum (e.g. MODEL_PLACEHOLDER_M537) in JetboxWriteState. Do not let
			// that overwrite an already-recorded specific Orchestrator+effort model.
			preserveOrchEffort := false
			if allowSynth && cascadeID != "" && isBareOrchestratorAnchor(model) {
				if existingModel, _ := GetCascadeModel(cascadeID); isSyntheticOrchestratorID(existingModel) {
					preserveOrchEffort = true
				}
			}
			resolvedStateModel := liveModels.resolveSendableModelForUpstream(model, isCLI)
			logModelDowngrade("JetboxWriteState", cascadeID, resolvedStateModel)
			resolvedEnum := resolvedStateModel.Enum
			if !preserveOrchEffort {
				canonicalName := resolvedStateModel.CanonicalName
				if canonicalName == "" {
					canonicalName = model
				}
				var lastCfgObj interface{}
				if lastCfg := p.GetCascadeConfig(cascadeID, 0, ""); len(lastCfg) > 0 {
					_ = json.Unmarshal(lastCfg, &lastCfgObj)
				}
				patched := applyModelToCascadeConfigForMode(lastCfgObj, resolvedEnum, canonicalName, allowSynth)
				recordedName := effectiveCascadeModelName(patched, canonicalName)
				if patchedBytes, err := json.Marshal(patched); err == nil {
					SetLastKnownCascadeConfig(patchedBytes)
					if cascadeID != "" {
						SetCascadeModel(cascadeID, recordedName, patchedBytes)
						ClearTrajectoryCache(cascadeID)
					}
				}
				if verboseRPC {
					slog.Info(fmt.Sprintf("[Proxy] JetboxWriteState: cached active model %s (%s)", recordedName, resolvedEnum), "cascadeId", shortCascadeID(cascadeID))
				}
			}
			// Normalize non-enum model IDs (e.g. synthetic Orchestrator IDs sent by iOS/Android/Web)
			// or downgraded unavailable enums to a valid upstream MODEL_* protobuf enum before forwarding.
			if (!strings.HasPrefix(model, "MODEL_") || resolvedStateModel.Downgraded) && resolvedEnum != "" {
				var rawState map[string]interface{}
				if err := json.Unmarshal(bodyBytes, &rawState); err == nil {
					if appState, ok := rawState["appState"].(map[string]interface{}); ok && appState != nil {
						appState["lastSelectedAgentModel"] = resolvedEnum
						if rewritten, err := json.Marshal(rawState); err == nil {
							forwardBody = rewritten
						}
					}
				}
			}
		}
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.Body = io.NopCloser(bytes.NewReader(forwardBody))
	fwdReq.ContentLength = int64(len(forwardBody))
	fwdReq.Header.Set("Content-Length", strconv.Itoa(len(forwardBody)))
	rp.ServeHTTP(w, fwdReq)
	if touchedDeliveryStrategy {
		invalidateDesktopDeliveryStrategyCache()
		p.notifyAllStreamTouch()
		p.notifyEnrichedListChanged()
	}
}

func (p *Proxy) handleArtifactProxy(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	cleanPath, ok := validateUpstreamProxySubpath(r.URL, "/static/artifacts/")
	if !ok {
		http.Error(w, "Invalid artifact path", http.StatusBadRequest)
		return
	}

	p.mu.RLock()
	rp := p.activeProxy
	p.mu.RUnlock()

	fileName := path.Base(cleanPath)
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "artifact"
	}
	forceDownload := r.URL.Query().Get("download") == "1"

	if rp == nil {
		if fileRes, err := GetFileContent(cleanPath, ""); err == nil {
			if strings.TrimSpace(fileRes.Filename) != "" {
				fileName = fileRes.Filename
			}
			applySafeFileServeHeaders(w, fileName, "", forceDownload)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(fileRes.Content))
			return
		}
		http.Error(w, "Antigravity instance unavailable", http.StatusServiceUnavailable)
		return
	}

	sw := &safeArtifactResponseWriter{
		ResponseWriter: w,
		fileName:       fileName,
		forceDownload:  forceDownload,
	}
	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = cleanPath
	fwdReq.URL.RawPath = ""
	rp.ServeHTTP(sw, fwdReq)
}

type statusPassThroughWriter struct {
	http.ResponseWriter
	statusCode  int
	captureBody bool
	captured    bytes.Buffer
}

func (w *statusPassThroughWriter) WriteHeader(code int) {
	if w.statusCode == 0 {
		w.statusCode = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusPassThroughWriter) Write(p []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	if w.captureBody && w.captured.Len() < 8192 {
		rem := 8192 - w.captured.Len()
		if len(p) <= rem {
			w.captured.Write(p)
		} else {
			w.captured.Write(p[:rem])
		}
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusPassThroughWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusPassThroughWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (p *Proxy) lookupCachedSummaryRaw(cascadeID string) (json.RawMessage, bool) {
	if cascadeID == "" {
		return nil, false
	}
	if raw, ok := p.summariesHub.LookupEntry(cascadeID); ok {
		return raw, true
	}
	p.allTrajectories.mu.Lock()
	defer p.allTrajectories.mu.Unlock()
	if p.allTrajectories.entries != nil {
		if raw, ok := p.allTrajectories.entries[cascadeID]; ok && len(raw) > 0 {
			cp := make(json.RawMessage, len(raw))
			copy(cp, raw)
			return cp, true
		}
	}
	return nil, false
}

func (p *Proxy) handleStartCascadeProxy(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var startedProjectID string
	var startedWSURIs []string
	var rawMap map[string]interface{}
	if err := json.Unmarshal(bodyBytes, &rawMap); err == nil {
		if src, ok := rawMap["source"].(string); !ok || src == "" || src == "CORTEX_TRAJECTORY_SOURCE_UNSPECIFIED" {
			rawMap["source"] = "CORTEX_TRAJECTORY_SOURCE_INTERACTIVE_CASCADE"
		}
		if envCfg, ok := rawMap["projectEnvConfig"].(map[string]interface{}); ok && envCfg != nil {
			if pid, ok := envCfg["projectId"].(string); ok {
				startedProjectID = strings.TrimSpace(pid)
			}
		}
		if wsList, ok := rawMap["workspaceUris"].([]interface{}); ok {
			for _, item := range wsList {
				if u, ok := item.(string); ok && strings.TrimSpace(u) != "" {
					startedWSURIs = append(startedWSURIs, strings.TrimSpace(u))
				}
			}
		}
		if modifiedBytes, err := json.Marshal(rawMap); err == nil {
			bodyBytes = modifiedBytes
		}
	}

	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(bodyBytes)), nil
	}
	r.ContentLength = int64(len(bodyBytes))
	r.Header.Set("Content-Length", strconv.Itoa(len(bodyBytes)))
	r.URL.Path = reqPath
	r.URL.RawPath = ""

	sw := &statusPassThroughWriter{
		ResponseWriter: w,
		captureBody:    startedProjectID != "" || len(startedWSURIs) > 0,
	}
	rp.ServeHTTP(sw, r)

	if sw.statusCode >= 200 && sw.statusCode < 300 {
		if sw.captureBody && sw.captured.Len() > 0 {
			var startResp struct {
				CascadeID string `json:"cascadeId"`
			}
			if json.Unmarshal(sw.captured.Bytes(), &startResp) == nil && strings.TrimSpace(startResp.CascadeID) != "" {
				p.RecordCascadeWorkspaceScope(startResp.CascadeID, startedProjectID, startedWSURIs)
			}
		}
		if startedProjectID != "" && startedProjectID != "outside-of-project" {
			defaultProjectActivity.RecordProject(startedProjectID, nil, time.Now().UTC())
			p.invalidateProjectsListCache()
		} else if len(startedWSURIs) > 0 {
			defaultProjectActivity.RecordProject("", startedWSURIs, time.Now().UTC())
			p.invalidateProjectsListCache()
		}
	}
}

func isBrainDirNotEmptyDeleteError(respBody []byte, cascadeID string) bool {
	if cascadeID == "" || len(respBody) == 0 {
		return false
	}
	lower := strings.ToLower(string(respBody))
	return strings.Contains(lower, "directory not empty") &&
		strings.Contains(lower, "brain") &&
		strings.Contains(lower, strings.ToLower(cascadeID))
}

func (p *Proxy) handleDeleteCascadeTrajectory(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var reqData struct {
		CascadeID string `json:"cascadeId"`
	}
	_ = json.Unmarshal(bodyBytes, &reqData)

	// SEC-7: Strict allowlist — cascade IDs are UUID-like alphanumeric strings.
	// Rejects any ID containing path separators, null bytes, or shell metacharacters.
	isSafeCascadeID := cascadeIDRe.MatchString(reqData.CascadeID)

	// S3 fix: only set the in-memory tombstone pre-emptively (so stream/list filters
	// hide the cascade immediately). File deletion is deferred to the success branch
	// below — doing it here would permanently destroy local files if upstream rejects.
	var cascadeSideIDs []string
	if isSafeCascadeID {
		cascadeSideIDs = p.collectDescendantSideQuestionIDs(reqData.CascadeID)
		RecordDeletedCascade(reqData.CascadeID)
	}

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	rec := newBufferedResponseWriter()
	defer func() {
		if rec != nil {
			rec.release()
		}
	}()
	rp.ServeHTTP(rec, fwdReq)

	// Upstream language_server can fail midway through DeleteCascadeTrajectory with
	// "unlinkat ~/.gemini/antigravity/brain/<id>: directory not empty" (e.g. lingering
	// .user_uploaded subdir), leaving a half-deleted zombie in memory after already
	// deleting the .db / summary / annotations. Clean the brain dir and retry once.
	if isSafeCascadeID && rec.wroteHeader && rec.statusCode >= 500 && isBrainDirNotEmptyDeleteError(rec.body.Bytes(), reqData.CascadeID) {
		if brainDir := p.resolveAntigravitySubPath("brain", reqData.CascadeID); brainDir != "" {
			if rmErr := os.RemoveAll(brainDir); rmErr == nil {
				slog.Warn("[Proxy] DeleteCascadeTrajectory hit brain directory-not-empty; cleaned brain dir and retrying",
					"cascadeId", shortCascadeID(reqData.CascadeID))
				rec.release()
				rec = newBufferedResponseWriter()
				retryReq := r.Clone(r.Context())
				retryReq.URL.Path = reqPath
				retryReq.URL.RawPath = ""
				retryReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
				retryReq.ContentLength = int64(len(bodyBytes))
				rp.ServeHTTP(rec, retryReq)
			}
		}
	}

	if rec.wroteHeader && rec.statusCode >= 200 && rec.statusCode < 300 {
		if isSafeCascadeID {
			if rawSummary, ok := p.lookupCachedSummaryRaw(reqData.CascadeID); ok {
				defaultProjectActivity.RecordRawSummary(reqData.CascadeID, rawSummary)
			}
			agDirs := p.antigravityHomeCandidatesFresh()
			cleanupLocalCascade := func(cid string) {
				RecordDeletedCascade(cid)
				p.ClearActiveSideQuestion(cid)
				defaultSummaryEnrichment.Invalidate(cid)
				p.liveTextTranslator.PurgeCascade(cid)
				ClearTrajectoryCache(cid)
				ClearCascadeMuted(cid)
				ClearCascadeRevertEpoch(cid)
				ClearAttentionDismissed(cid, "all")
				ClearManagedQueueStateForCascade(cid)
				p.OnCascadeDeletedForGuestShare(cid)
				p.summariesHub.DeleteEntry(cid)
				p.MarkDraftDeletedForCascade(cid)
				cockpit.ArchiveConversationTokens(cid)
				for _, agDir := range agDirs {
					annPath := filepath.Join(agDir, "annotations", cid+".pbtxt")
					_ = os.Remove(annPath)

					convDir := filepath.Join(agDir, "conversations")
					_ = os.Remove(filepath.Join(convDir, cid+".db"))
					_ = os.Remove(filepath.Join(convDir, cid+".db-wal"))
					_ = os.Remove(filepath.Join(convDir, cid+".db-shm"))

					brainDir := filepath.Join(agDir, "brain", cid)
					_ = os.RemoveAll(brainDir)
				}
			}
			cleanupLocalCascade(reqData.CascadeID)
			p.invalidateProjectsListCache()
			p.notifySideQuestionDeleted(reqData.CascadeID)
			for _, sid := range cascadeSideIDs {
				if isKnownStandaloneCascade(sid) {
					continue
				}
				defaultBtwTracker.remove(sid)
				cleanupLocalCascade(sid)
			}
			if len(cascadeSideIDs) > 0 {
				slog.Info(fmt.Sprintf("[Proxy] 🗑️ 删除会话: %s (连带清理 %d 个旁路)", shortCascadeID(reqData.CascadeID), len(cascadeSideIDs)))
			} else {
				slog.Info(fmt.Sprintf("[Proxy] 🗑️ 删除会话: %s", shortCascadeID(reqData.CascadeID)))
			}
		}
	} else if !rec.wroteHeader || rec.statusCode >= 400 {
		// Upstream rejected deletion or aborted before writing headers; release tombstone so cascade reappears.
		if isSafeCascadeID {
			RemoveDeletedCascadeTombstone(reqData.CascadeID)
		}
	}

	if !rec.wroteHeader {
		writeJSONError(w, "upstream response aborted", http.StatusBadGateway)
		return
	}
	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.statusCode)
	w.Write(rec.body.Bytes())
}

func (p *Proxy) handleDeleteAgentMessage(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string, port int, token string) {
	supersedesClientID := strings.TrimSpace(r.Header.Get(headerSupersedesClientMsgID))
	r.Header.Del(headerSupersedesClientMsgID)
	if supersedesClientID != "" {
		p.markClientMessageSuperseded(supersedesClientID)
	}

	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	var reqData struct {
		MessageID string `json:"messageId"`
		Recipient string `json:"recipient"`
	}
	_ = json.Unmarshal(bodyBytes, &reqData)

	cascadeID := strings.TrimSpace(reqData.Recipient)
	messageID := strings.TrimSpace(reqData.MessageID)

	// Intercept deletions targeting Gateway Managed Queue entries ("mgyq-..." or matching clientMessageId).
	if cascadeID != "" && p.RemoveManagedQueueItem(cascadeID, messageID, supersedesClientID) {
		ClearPendingMessagesCache(cascadeID)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	// When a client cancels/edits an optimistic queued item ("queue-...") before the server ID is
	// known, resolve and delete it directly via its clientMessageId without sending a bogus id upstream.
	if (messageID == "" || strings.HasPrefix(messageID, "queue-")) && supersedesClientID != "" && cascadeID != "" {
		ClearPendingMessagesCache(cascadeID)
		p.cleanupSupersededQueuedMessage(cascadeID, "", supersedesClientID, port, token)
		p.notifyStreamTouch(cascadeID)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	if messageID != "" {
		RecordDeletedMessage(cascadeID, messageID)
		RemovePendingMessageFromCache(cascadeID, messageID)
	}
	ClearPendingMessagesCache(cascadeID)

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))

	rec := newBufferedResponseWriter()
	defer rec.release()
	rp.ServeHTTP(rec, fwdReq)

	if rec.wroteHeader && rec.statusCode >= 200 && rec.statusCode < 300 {
		if messageID != "" {
			RemovePendingMessageFromCache(cascadeID, messageID)
		}
		ClearPendingMessagesCache(cascadeID)
		if cascadeID != "" {
			p.notifyStreamTouch(cascadeID)
		}
	} else if !rec.wroteHeader || rec.statusCode >= 400 {
		if messageID != "" {
			RemoveDeletedMessageTombstone(cascadeID, messageID)
		}
	}

	if !rec.wroteHeader {
		writeJSONError(w, "upstream response aborted", http.StatusBadGateway)
		return
	}
	for k, v := range rec.header {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.statusCode)
	w.Write(rec.body.Bytes())
}

// annotationPayloadRequestsTurbo inspects raw UpdateConversationAnnotations bytes fail-closed
// when DisableTurbo is active: non-JSON/binary payloads, snake_case `permission_preset`, and
// non-string (e.g. numeric enum) permissionPreset values are blocked.
func annotationPayloadRequestsTurbo(bodyBytes []byte) bool {
	trimmed := bytes.TrimSpace(bodyBytes)
	if len(trimmed) == 0 {
		return false
	}
	if jsonHasDuplicateOrInvalidKeys(trimmed) {
		return true
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil || top == nil {
		return true
	}
	checkAnnObj := func(rawObj json.RawMessage) bool {
		rawObj = bytes.TrimSpace(rawObj)
		if len(rawObj) == 0 || bytes.Equal(rawObj, []byte("null")) {
			return false
		}
		var ann map[string]json.RawMessage
		if err := json.Unmarshal(rawObj, &ann); err != nil {
			return true
		}
		for _, key := range []string{"permissionPreset", "permission_preset"} {
			rawPreset, exists := ann[key]
			if !exists {
				continue
			}
			rawPreset = bytes.TrimSpace(rawPreset)
			if len(rawPreset) == 0 || bytes.Equal(rawPreset, []byte("null")) {
				continue
			}
			var presetStr string
			if err := json.Unmarshal(rawPreset, &presetStr); err != nil {
				// Non-string (e.g. numeric proto enum) fails closed when turbo is disabled.
				return true
			}
			if _, err := strconv.Atoi(strings.TrimSpace(presetStr)); err == nil {
				// Numeric-string enum fails closed for parity with permissionObjectRequestsTurbo.
				return true
			}
			if isTurboOrAutoRunMode(presetStr) {
				return true
			}
		}
		return false
	}
	if rawAnn, ok := top["annotations"]; ok && checkAnnObj(rawAnn) {
		return true
	}
	if rawMeta, ok := top["metadata"]; ok {
		trimmedMeta := bytes.TrimSpace(rawMeta)
		if len(trimmedMeta) > 0 && trimmedMeta[0] == '{' && checkAnnObj(trimmedMeta) {
			return true
		}
	}
	return false
}

func (p *Proxy) handleUpdateConversationAnnotations(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string) {
	bodyBytes, cleanup, err := readBodyToPool(r.Body, 5*1024*1024)
	if err != nil {
		http.Error(w, "Failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()

	if config.GetDisableTurbo() && annotationPayloadRequestsTurbo(bodyBytes) {
		writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
		return
	}

	var payload struct {
		CascadeIDs  []string `json:"cascadeIds"`
		CascadeID   string   `json:"cascadeId"`
		Annotations struct {
			Title                 string            `json:"title"`
			SideQuestionTitles    map[string]string `json:"sideQuestionTitles,omitempty"`
			MarkedAsUnread        *bool             `json:"markedAsUnread,omitempty"`
			LastUserViewTime string  `json:"lastUserViewTime,omitempty"`
			Pinned           *bool   `json:"pinned,omitempty"`
			Archived         *bool   `json:"archived,omitempty"`
			Starred          *bool   `json:"starred,omitempty"`
			ProjectID             *string `json:"projectId,omitempty"`
			ProjectIDSnake        *string `json:"project_id,omitempty"`
			PermissionPreset      *string `json:"permissionPreset,omitempty"`
			PermissionPresetSnake *string `json:"permission_preset,omitempty"`
		} `json:"annotations"`
		MergeAnnotations *bool `json:"mergeAnnotations,omitempty"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err == nil {
		rawPermPreset := payload.Annotations.PermissionPreset
		if rawPermPreset == nil {
			rawPermPreset = payload.Annotations.PermissionPresetSnake
		}
		if config.GetDisableTurbo() && rawPermPreset != nil && isTurboOrAutoRunMode(*rawPermPreset) {
			writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
			return
		}
		allIDs := payload.CascadeIDs
		if len(allIDs) == 0 && payload.CascadeID != "" {
			allIDs = []string{payload.CascadeID}
		}
		for _, cid := range allIDs {
			if cid != "" && !cascadeIDRe.MatchString(cid) {
				writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
				return
			}
		}

		var activeIDs []string
		for _, cid := range allIDs {
			if !IsDeletedCascade(cid) {
				activeIDs = append(activeIDs, cid)
			}
		}
		if len(activeIDs) == 0 && len(allIDs) > 0 {
			// All requested cascades are deleted tombstones; absorb without reviving upstream
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("{}"))
			return
		}

		title := strings.TrimSpace(payload.Annotations.Title)
		var pendingPermPreset *string
		if rawPermPreset != nil {
			v := strings.TrimSpace(*rawPermPreset)
			pendingPermPreset = &v
		}

		var effectiveReadViewTime time.Time
		isTitleMutation := title != "" && title != "未命名会话"
		isSideQuestionTitleMutation := len(payload.Annotations.SideQuestionTitles) > 0
		isPinnedMutation := payload.Annotations.Pinned != nil
		isArchivedMutation := payload.Annotations.Archived != nil
		isStarredMutation := payload.Annotations.Starred != nil
		isReadStateMutation := payload.Annotations.MarkedAsUnread != nil || strings.TrimSpace(payload.Annotations.LastUserViewTime) != ""
		isProjectIDMutation := false
		var canonicalProjectID string
		rawProjectIDPtr := payload.Annotations.ProjectID
		if rawProjectIDPtr == nil {
			rawProjectIDPtr = payload.Annotations.ProjectIDSnake
		}
		if rawProjectIDPtr != nil {
			rawPID := strings.TrimSpace(*rawProjectIDPtr)
			if rawPID != "" {
				isProjectIDMutation = true
				canonicalProjectID, _ = normalizeMoveTargetProjectID(rawPID, false)
			} else {
				// Treat empty projectId:"" as a standalone move only when annotations carries no other keys.
				var rawObj map[string]interface{}
				if json.Unmarshal(bodyBytes, &rawObj) == nil && rawObj != nil {
					if annObj, ok := rawObj["annotations"].(map[string]interface{}); ok && len(annObj) == 1 {
						isProjectIDMutation = true
						canonicalProjectID = outsideOfProjectID
						if _, hasSnake := annObj["project_id"]; hasSnake && payload.Annotations.ProjectID == nil {
							annObj["project_id"] = canonicalProjectID
						} else {
							annObj["projectId"] = canonicalProjectID
						}
						if rewritten, merr := json.Marshal(rawObj); merr == nil {
							bodyBytes = rewritten
						}
						normalized := canonicalProjectID
						payload.Annotations.ProjectID = &normalized
					}
				}
			}
		}
		if strings.TrimSpace(payload.Annotations.LastUserViewTime) != "" &&
			(payload.Annotations.MarkedAsUnread == nil || !*payload.Annotations.MarkedAsUnread) {
			reqViewT, parseErr := parseTime(payload.Annotations.LastUserViewTime)
			floorT := time.Now().UTC()
			for _, cid := range activeIDs {
				if cid == "" {
					continue
				}
				if raw := p.LookupSummaryRaw(cid); len(raw) > 0 {
					var probe struct {
						LastModifiedTime string `json:"lastModifiedTime"`
					}
					if json.Unmarshal(raw, &probe) == nil && strings.TrimSpace(probe.LastModifiedTime) != "" {
						if modT, merr := parseTime(probe.LastModifiedTime); merr == nil && !modT.IsZero() {
							if minView := modT.UTC().Add(time.Second); minView.After(floorT) {
								floorT = minView
							}
						}
					}
				}
			}
			if parseErr != nil || reqViewT.IsZero() || reqViewT.Before(floorT) {
				effectiveReadViewTime = floorT
				clampedISO := floorT.UTC().Format("2006-01-02T15:04:05.999Z")
				payload.Annotations.LastUserViewTime = clampedISO
				// Rewrite annotations.lastUserViewTime in-place on generic map to preserve all unknown fields.
				var rawObj map[string]interface{}
				if json.Unmarshal(bodyBytes, &rawObj) == nil && rawObj != nil {
					if annObj, ok := rawObj["annotations"].(map[string]interface{}); ok && annObj != nil {
						annObj["lastUserViewTime"] = clampedISO
						if rewritten, merr := json.Marshal(rawObj); merr == nil {
							bodyBytes = rewritten
						}
					}
				}
			} else {
				effectiveReadViewTime = reqViewT.UTC()
			}
		}

		// Backward compatibility: normalize legacy SetCascadeTrajectoryMetadata for upstream
		if strings.HasSuffix(reqPath, "/SetCascadeTrajectoryMetadata") {
			reqPath = strings.Replace(reqPath, "SetCascadeTrajectoryMetadata", "UpdateConversationAnnotations", 1)
			normalizedBody, _ := json.Marshal(map[string]interface{}{
				"cascadeIds":       allIDs,
				"annotations":      payload.Annotations,
				"mergeAnnotations": true,
			})
			bodyBytes = normalizedBody
		}

		p.SuppressDesktopFocus(AntiReflectionDuration)

		fwdReq := r.Clone(r.Context())
		fwdReq.URL.Path = reqPath
		fwdReq.URL.RawPath = ""
		fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		fwdReq.ContentLength = int64(len(bodyBytes))
		if pendingPermPreset != nil || isReadStateMutation || isTitleMutation || isSideQuestionTitleMutation || isPinnedMutation || isArchivedMutation || isStarredMutation || isProjectIDMutation {
			rw := newBufferedResponseWriter()
			defer rw.release()
			rp.ServeHTTP(rw, fwdReq)
			if !rw.wroteHeader {
				writeJSONError(w, "upstream response aborted", http.StatusBadGateway)
				return
			}
			if rw.statusCode >= 200 && rw.statusCode < 400 {
				port, _ := p.ActiveUpstream()
				if pendingPermPreset != nil {
					normMode := normalizeCascadePermissionMode(*pendingPermPreset)
					upPreset := upstreamPresetForCanonicalMode(*pendingPermPreset)
					for _, cid := range activeIDs {
						if cid != "" {
							writeAnnotationPermissionPresetInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, upPreset)
							ObserveUpstreamCascadePermissionPreset(cid, upPreset)
							stripCachedCascadePermissionConfig(cid)
							ClearTrajectoryCache(cid)
							p.SyncGuestSharePermissionForCascade(r.Context(), cid, normMode)
							p.notifyStreamTouch(cid)
						}
					}
				}
				if isTitleMutation {
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						setCachedCascadeTitle(cid, title)
						writeAnnotationTitleInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, title)
						p.MarkConversationTitleUserEdited(cid, title)
						p.summariesHub.PatchEntryTitle(port, cid, title)
						MarkCascadeMutated(cid, 4*time.Second)
						invalidateAnnotationCache(cid)
					}
				}
				if isSideQuestionTitleMutation {
					for rawSID, rawSTitle := range payload.Annotations.SideQuestionTitles {
						sid := strings.TrimSpace(rawSID)
						sTitle := strings.TrimSpace(rawSTitle)
						if sid == "" || !cascadeIDRe.MatchString(sid) || sTitle == "" || sTitle == "未命名会话" {
							continue
						}
						setCachedCascadeTitle(sid, sTitle)
						p.MarkConversationTitleUserEdited(sid, sTitle)
						if entry, ok := defaultBtwTracker.getSide(sid); ok {
							entry.Title = sTitle
							defaultBtwTracker.record(entry)
						}
						for _, pid := range activeIDs {
							if pid != "" {
								p.summariesHub.PatchEntrySideQuestionTitle(port, pid, sid, sTitle)
							}
						}
						MarkCascadeMutated(sid, 4*time.Second)
					}
				}
				if isPinnedMutation {
					pinnedVal := *payload.Annotations.Pinned
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						if !p.IsCloudCascade(cid) && !p.IsRemoteControlCascade(cid) {
							writeAnnotationPinnedInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, pinnedVal)
						}
						p.summariesHub.PatchEntryPinned(port, cid, pinnedVal)
						MarkCascadeMutated(cid, 4*time.Second)
					}
					p.SyncPinnedConversationFromAnnotation(activeIDs, pinnedVal)
				}
				if isArchivedMutation {
					for _, cid := range activeIDs {
						if cid != "" {
							writeAnnotationArchivedInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, *payload.Annotations.Archived)
							if *payload.Annotations.Archived {
								p.notifyCascadeAlertCleared(cid, "archived", "COMPLETED")
							}
						}
					}
				}
				if isStarredMutation {
					for _, cid := range activeIDs {
						if cid != "" {
							writeAnnotationStarredInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, *payload.Annotations.Starred)
						}
					}
				}
				if isReadStateMutation {
					isExplicitMarkUnread := payload.Annotations.MarkedAsUnread != nil && *payload.Annotations.MarkedAsUnread
					isMarkRead := !isExplicitMarkUnread && ((payload.Annotations.MarkedAsUnread != nil && !*payload.Annotations.MarkedAsUnread) || !effectiveReadViewTime.IsZero())
					readAt := effectiveReadViewTime
					if readAt.IsZero() {
						readAt = time.Now()
					}
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						p.summariesHub.PatchEntryReadState(port, cid, effectiveReadViewTime, payload.Annotations.MarkedAsUnread)
						MarkCascadeMutated(cid, 4*time.Second)
						invalidateAnnotationCache(cid)
						if isMarkRead {
							p.notifyCascadeRead(cid, readAt)
						}
					}
				}
				if isProjectIDMutation {
					p.invalidateProjectsCache()
					p.invalidateAllTrajectories()
					verifyState, localNotApplied := p.verifyProjectMoveBatchApplied(r.Context(), activeIDs, canonicalProjectID)
					if verifyState == projectMoveNotApplied {
						uiLang := resolveRequestUILang(r)
						msg := localizedMoveProjectNotAppliedMsg(uiLang)
						if localNotApplied {
							msg = localizedLocalMoveProjectUnsupportedMsg(uiLang)
						}
						writeJSONStatus(w, http.StatusNotImplemented, map[string]interface{}{
							"code":        "unimplemented",
							"ok":          false,
							"unsupported": true,
							"message":     msg,
							"error":       msg,
						})
						return
					}
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						MarkCascadeMutated(cid, 4*time.Second)
						invalidateAnnotationCache(cid)
						p.notifyStreamTouch(cid)
					}
				}
				p.invalidateAllTrajectories()
				if isReadStateMutation || isTitleMutation || isPinnedMutation || isArchivedMutation || isStarredMutation || isProjectIDMutation {
					p.notifyEnrichedListChanged()
				}
			}
			for k, vals := range rw.header {
				for _, v := range vals {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(rw.statusCode)
			_, _ = w.Write(rw.body.Bytes())
			return
		}
		rp.ServeHTTP(w, fwdReq)
		return
	}

	p.SuppressDesktopFocus(AntiReflectionDuration)

	fwdReq := r.Clone(r.Context())
	fwdReq.URL.Path = reqPath
	fwdReq.URL.RawPath = ""
	fwdReq.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	fwdReq.ContentLength = int64(len(bodyBytes))
	rp.ServeHTTP(w, fwdReq)
}

// HandleArchiveCascade serves POST /gateway/cascade/archive (Antigravity 2.35+ archive / unarchive,
// including directly archiving running conversations).
func (p *Proxy) HandleArchiveCascade(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID string `json:"cascadeId"`
		Archived  *bool  `json:"archived"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}
	archived := true
	if req.Archived != nil {
		archived = *req.Archived
	}

	if port, _ := p.ActiveUpstream(); port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		_, status, err := p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
			"cascadeIds":       []string{cascadeID},
			"annotations":      map[string]interface{}{"archived": archived},
			"mergeAnnotations": true,
		})
		if err != nil {
			writeJSONError(w, "upstream archive failed: "+err.Error(), http.StatusBadGateway)
			return
		}
		if status >= 400 {
			writeJSONError(w, fmt.Sprintf("upstream archive failed (%d)", status), status)
			return
		}
	}

	writeAnnotationArchivedInDir(p.resolveAnnotationWriteDirForCascade(cascadeID), cascadeID, archived)

	p.SuppressDesktopFocus(AntiReflectionDuration)
	p.invalidateAllTrajectories()
	if archived {
		p.notifyCascadeAlertCleared(cascadeID, "archived", "COMPLETED")
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"ok":        true,
		"cascadeId": cascadeID,
		"archived":  archived,
	})
}

// QuestionResponse represents an answer to a single question in a multi-question ask_question interaction.
type QuestionResponse struct {
	QuestionIndex     int      `json:"questionIndex"`
	SelectedOptionIDs []string `json:"selectedOptionIds"`
	WriteInResponse   string   `json:"writeInResponse,omitempty"`
	Skipped           bool     `json:"skipped,omitempty"`
}

// InteractionSubmitRequest represents user decision submitted from mobile client.
type InteractionSubmitRequest struct {
	CascadeID         string             `json:"cascadeId"`
	SourceCascadeID   string             `json:"sourceCascadeId,omitempty"`
	TrajectoryID      string             `json:"trajectoryId"`
	StepIndex         int                `json:"stepIndex"`
	ExpectedStepIndex *int               `json:"expectedStepIndex,omitempty"`
	Type              string             `json:"type"` // "permission", "ask_question", "file_permission", "run_command", etc.
	OptionID          string             `json:"optionId,omitempty"`
	Scope             int                `json:"scope,omitempty"`
	Allow             bool               `json:"allow"`
	WriteInResponse   string             `json:"writeInResponse,omitempty"`
	Skipped           bool               `json:"skipped"`
	Target            string             `json:"target,omitempty"`
	EditedTarget      *string            `json:"editedTarget,omitempty"`
	QuestionResponses []QuestionResponse `json:"questionResponses,omitempty"`
}

// HandleCascadeInteraction submits user choice to upstream HandleCascadeUserInteraction.
func (p *Proxy) HandleCascadeInteraction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	// SEC-3: Limit request body to prevent OOM from oversized payloads.
	body, cleanup, err := readBodyToPool(r.Body, 1*1024*1024)
	if err != nil {
		writeJSONError(w, "failed to read request body", http.StatusBadRequest)
		return
	}
	defer cleanup()
	var req InteractionSubmitRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	reqType := strings.ToLower(strings.TrimSpace(req.Type))
	req.Type = reqType
	if req.ExpectedStepIndex != nil && req.StepIndex != *req.ExpectedStepIndex {
		writeJSONStatus(w, http.StatusConflict, map[string]string{
			"error": "pending step index changed; please review before approving",
			"code":  "step_mismatch",
		})
		return
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	if errStatus, errMsg, allowed := p.ValidateGuestInteractionRequest(r, &req, port, token); !allowed {
		if errStatus == http.StatusGone {
			w.Header().Set("X-Mgy-Error", "share_expired")
			writeJSONStatus(w, http.StatusGone, map[string]any{
				"error":   "share_expired",
				"status":  auth.GuestShareStatusExpired,
				"message": auth.GuestShareExpiredMessage(resolveRequestUILang(r)),
			})
			return
		}
		writeJSONError(w, errMsg, errStatus)
		return
	}
	if sh, isGuest := auth.GuestShareFromContext(r.Context()); isGuest && sh != nil && reqType != "ask_question" {
		writeJSONError(w, guestAskQuestionOnlyMessage(resolveRequestUILang(r)), http.StatusForbidden)
		return
	}

	targetCascadeID := req.CascadeID
	if _, isGuest := auth.GuestShareFromContext(r.Context()); !isGuest {
		targetCascadeID = p.resolveInteractionTargetCascade(r.Context(), req, port, token)
	}

	type userInteractionPayload struct {
		TrajectoryID             string                 `json:"trajectoryId"`
		StepIndex                int                    `json:"stepIndex"`
		Permission               map[string]interface{} `json:"permission,omitempty"`
		FilePermission           map[string]interface{} `json:"filePermission,omitempty"`
		AskQuestion              map[string]interface{} `json:"askQuestion,omitempty"`
		RunCommand               map[string]interface{} `json:"runCommand,omitempty"`
		ApprovalInteraction      map[string]interface{} `json:"approvalInteraction,omitempty"`
		Mcp                      map[string]interface{} `json:"mcp,omitempty"`
		Elicitation              map[string]interface{} `json:"elicitation,omitempty"`
		SendCommandInput         map[string]interface{} `json:"sendCommandInput,omitempty"`
		OpenBrowserUrl           map[string]interface{} `json:"openBrowserUrl,omitempty"`
		BrowserAction            map[string]interface{} `json:"browserAction,omitempty"`
		OpenBrowserSetup         map[string]interface{} `json:"openBrowserSetup,omitempty"`
		ConfirmBrowserSetup      map[string]interface{} `json:"confirmBrowserSetup,omitempty"`
		ExecuteBrowserJavascript map[string]interface{} `json:"executeBrowserJavascript,omitempty"`
		CaptureBrowserScreenshot map[string]interface{} `json:"captureBrowserScreenshot,omitempty"`
		ClickBrowserPixel        map[string]interface{} `json:"clickBrowserPixel,omitempty"`
		ReadUrlContent           map[string]interface{} `json:"readUrlContent,omitempty"`
		RunExtensionCode         map[string]interface{} `json:"runExtensionCode,omitempty"`
		Deploy                   map[string]interface{} `json:"deploy,omitempty"`
	}

	type rpcRequest struct {
		CascadeID   string                 `json:"cascadeId"`
		Interaction userInteractionPayload `json:"interaction"`
	}

	interaction := userInteractionPayload{
		TrajectoryID: req.TrajectoryID,
		StepIndex:    req.StepIndex,
	}

	switch reqType {
	case "permission", "workflow_approval":
		allow := req.Allow
		scope := req.Scope
		denyReason := ""
		if req.Skipped {
			allow = false
		} else if req.OptionID == "5" || req.OptionID == "deny" || req.OptionID == "deny_with_feedback" || !req.Allow {
			allow = false
			denyReason = req.WriteInResponse
		} else {
			allow = true
			if scope <= 0 {
				scope = 1
			}
			// Upstream browser_upload custom permissions only accept one-time approval (scope=1),
			// and browser_venue only accepts one-time (1) or conversation (2). Clamp stale/wider
			// scopes defensively so upstream never rejects an otherwise valid approval.
			if isBrowserUploadPermissionTarget(req.Target) && scope > 1 {
				scope = 1
			} else if isBrowserVenuePermissionTarget(req.Target) && scope > 2 {
				scope = 2
			}
		}
		permPayload := map[string]interface{}{
			"allow": allow,
		}
		if allow {
			permPayload["scope"] = scope
			// In upstream exa.cortex_pb.PermissionInteraction, edited_target is proto3 optional.
			// Setting "editedTarget" in JSON—even to the unchanged original target or ""—sets
			// HasEditedTarget()=true and causes upstream uploadPermissionRequester/venuePermissionRequester
			// to reject with "browser file uploads do not support edited targets".
			// Only emit editedTarget when explicitly provided, non-empty, changed, and supported.
			if req.EditedTarget != nil {
				edited := strings.TrimSpace(*req.EditedTarget)
				if edited != "" && edited != req.Target && !isEditedTargetDisallowedPermission(req.Target) {
					permPayload["editedTarget"] = edited
				}
			}
		} else if denyReason != "" {
			permPayload["userDenyInstruction"] = denyReason
		}
		interaction.Permission = permPayload

	case "file_permission":
		allow := req.Allow
		scope := req.Scope
		if req.Skipped || req.OptionID == "5" || req.OptionID == "deny" || req.OptionID == "deny_with_feedback" || !req.Allow {
			allow = false
			scope = 0
		} else {
			allow = true
			if scope <= 0 {
				scope = 1
			}
		}
		interaction.FilePermission = map[string]interface{}{
			"allow":           allow,
			"scope":           scope,
			"absolutePathUri": req.Target,
		}

	case "ask_question":
		if req.Skipped {
			numQuestions := len(req.QuestionResponses)
			if numQuestions == 0 {
				numQuestions = 1
			}
			responses := make([]map[string]interface{}, numQuestions)
			for i := 0; i < numQuestions; i++ {
				responses[i] = map[string]interface{}{
					"selectedOptionIds": []string{},
					"writeInResponse":   "",
					"skipped":           true,
				}
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": responses,
				"cancelled": true,
			}
		} else if len(req.QuestionResponses) > 0 {
			responses := make([]map[string]interface{}, len(req.QuestionResponses))
			for i, qr := range req.QuestionResponses {
				opts := []string{}
				seen := make(map[string]struct{}, len(qr.SelectedOptionIDs))
				for _, oid := range qr.SelectedOptionIDs {
					if oid == "" || oid == "__write_in__" {
						continue
					}
					if _, dup := seen[oid]; dup {
						continue
					}
					seen[oid] = struct{}{}
					opts = append(opts, oid)
				}
				responses[i] = map[string]interface{}{
					"selectedOptionIds": opts,
					"writeInResponse":   strings.TrimSpace(qr.WriteInResponse),
					"skipped":           qr.Skipped,
				}
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": responses,
				"cancelled": false,
			}
		} else {
			opts := []string{}
			if req.OptionID != "" && req.OptionID != "__write_in__" {
				opts = append(opts, req.OptionID)
			}
			interaction.AskQuestion = map[string]interface{}{
				"responses": []map[string]interface{}{
					{
						"selectedOptionIds": opts,
						"writeInResponse":   strings.TrimSpace(req.WriteInResponse),
						"skipped":           false,
					},
				},
				"cancelled": false,
			}
		}

	case "run_command":
		interaction.RunCommand = map[string]interface{}{
			"confirm":              req.Allow && !req.Skipped,
			"submittedCommandLine": req.Target,
		}

	case "approval", "browser_download":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ApprovalInteraction = map[string]interface{}{
			"confirm": confirm,
		}

	case "mcp":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.Mcp = map[string]interface{}{
			"confirm": confirm,
		}

	case "elicitation":
		elicitReq := req
		elicitReq.CascadeID = targetCascadeID
		action, contentJSON := p.buildElicitationResponse(elicitReq, port, token)
		elicit := map[string]interface{}{
			"action": action,
		}
		if contentJSON != "" {
			elicit["contentJson"] = contentJSON
		}
		interaction.Elicitation = elicit

	case "send_command_input":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.SendCommandInput = map[string]interface{}{"confirm": confirm}

	case "open_browser_url":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.OpenBrowserUrl = map[string]interface{}{"confirm": confirm}

	case "browser_action":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.BrowserAction = map[string]interface{}{"confirm": confirm}

	case "open_browser_setup":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.OpenBrowserSetup = map[string]interface{}{"confirm": confirm}

	case "confirm_browser_setup":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ConfirmBrowserSetup = map[string]interface{}{"confirm": confirm}

	case "execute_browser_javascript":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ExecuteBrowserJavascript = map[string]interface{}{"confirm": confirm}

	case "capture_browser_screenshot":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.CaptureBrowserScreenshot = map[string]interface{}{"confirm": confirm}

	case "click_browser_pixel":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ClickBrowserPixel = map[string]interface{}{"confirm": confirm}

	case "read_url_content":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.ReadUrlContent = map[string]interface{}{"confirm": confirm}

	case "run_extension_code":
		confirm := req.Allow && !req.Skipped && req.OptionID != "2" && req.OptionID != "5" && req.OptionID != "deny"
		interaction.RunExtensionCode = map[string]interface{}{"confirm": confirm}

	case "deploy":
		cancelled := req.Skipped || !req.Allow || req.OptionID == "deny" || req.OptionID == "5"
		deployPayload := map[string]interface{}{"cancel": cancelled}
		if !cancelled {
			if target := strings.TrimSpace(req.Target); target != "" {
				deployPayload["subdomain"] = target
			}
		}
		interaction.Deploy = deployPayload

	default:
		allow := req.Allow && !req.Skipped
		permPayload := map[string]interface{}{
			"allow": allow,
		}
		if allow {
			scope := req.Scope
			if scope <= 0 {
				scope = 1
			}
			permPayload["scope"] = scope
		} else if req.WriteInResponse != "" {
			permPayload["userDenyInstruction"] = req.WriteInResponse
		}
		interaction.Permission = permPayload
	}

	rpcReq := rpcRequest{
		CascadeID:   targetCascadeID,
		Interaction: interaction,
	}

	bodyBytes, err := json.Marshal(rpcReq)
	if err != nil {
		writeJSONError(w, "failed to encode: "+err.Error(), http.StatusInternalServerError)
		return
	}

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/HandleCascadeUserInteraction")
	upstreamReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		writeJSONError(w, "failed to create upstream request: "+err.Error(), http.StatusInternalServerError)
		return
	}

	upstreamReq.Header.Set("Content-Type", "application/json")
	upstreamReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		upstreamReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(upstreamReq)
	if err != nil {
		writeJSONError(w, "upstream call failed: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		slog.Warn(fmt.Sprintf("[Proxy] HandleCascadeUserInteraction error (%d): %s", resp.StatusCode, string(respBody)))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(respBody)
		return
	}
	drainResponseBody(resp.Body)

	expectedStep := -1
	if req.ExpectedStepIndex != nil {
		expectedStep = *req.ExpectedStepIndex
	}
	interactionSource := strings.TrimSpace(r.Header.Get("X-Mgy-Interaction-Source"))
	if len(interactionSource) > 48 {
		interactionSource = interactionSource[:48]
	}
	interactionSource = strings.Map(func(ch rune) rune {
		if ch >= 0x20 && ch <= 0x7e {
			return ch
		}
		return -1
	}, interactionSource)
	if interactionSource == "" {
		ua := strings.ToLower(strings.TrimSpace(r.UserAgent()))
		switch {
		case strings.Contains(ua, "android") || strings.Contains(ua, "okhttp"):
			interactionSource = "android"
		case strings.Contains(ua, "cfnetwork") || strings.Contains(ua, "darwin") || strings.Contains(ua, "ios"):
			interactionSource = "ios"
		case strings.Contains(ua, "mozilla"):
			interactionSource = "web"
		default:
			interactionSource = "unknown"
		}
	}
	slog.Info("[Proxy] ✅ HandleCascadeUserInteraction submitted",
		"cascadeId", shortCascadeID(req.CascadeID),
		"targetCascadeId", shortCascadeID(targetCascadeID),
		"step", req.StepIndex,
		"expectedStep", expectedStep,
		"type", req.Type,
		"optionId", req.OptionID,
		"allow", req.Allow,
		"skipped", req.Skipped,
		"responses", len(req.QuestionResponses),
		"hasWriteIn", strings.TrimSpace(req.WriteInResponse) != "",
		"source", interactionSource,
	)

	// Invalidate cache immediately so next poll and stream capture the new active state.
	// When the interaction was bubbled from a waiting subagent, invalidate both the child
	// and parent cascades plus the trajectories summary snapshot so waitingSteps clears immediately.
	ClearAttentionDismissed(req.CascadeID, "interaction")
	ClearTrajectoryCache(req.CascadeID)
	MarkCascadeMutated(req.CascadeID, 4*time.Second)
	if targetCascadeID != "" && targetCascadeID != req.CascadeID {
		ClearAttentionDismissed(targetCascadeID, "interaction")
		ClearTrajectoryCache(targetCascadeID)
		MarkCascadeMutated(targetCascadeID, 4*time.Second)
		p.invalidateAllTrajectories()
		p.notifyStreamTouch(targetCascadeID)
	}
	p.notifyStreamTouch(req.CascadeID)

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"success":true}`))
}

// handleCascadeTaskStop terminates a specific running background step via CancelCascadeSteps.
func (p *Proxy) handleCascadeTaskStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CascadeID  string `json:"cascadeId"`
		CascadeID2 string `json:"cascade_id"`
		StepIndex  *int   `json:"stepIndex"`
		StepIndex2 *int   `json:"step_index"`
		TaskID     string `json:"taskId"`
		TaskID2    string `json:"task_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}

	cascadeID := strings.TrimSpace(req.CascadeID)
	if cascadeID == "" {
		cascadeID = strings.TrimSpace(req.CascadeID2)
	}
	if cascadeID == "" {
		http.Error(w, `{"error":"missing cascadeId"}`, http.StatusBadRequest)
		return
	}

	taskID := strings.TrimSpace(req.TaskID)
	if taskID == "" {
		taskID = strings.TrimSpace(req.TaskID2)
	}

	stepIndex := -1
	hasExplicitStep := false
	if req.StepIndex != nil && *req.StepIndex >= 0 {
		stepIndex = *req.StepIndex
		hasExplicitStep = true
	} else if req.StepIndex2 != nil && *req.StepIndex2 >= 0 {
		stepIndex = *req.StepIndex2
		hasExplicitStep = true
	}

	if !hasExplicitStep && taskID != "" {
		if idx := strings.LastIndex(taskID, "task-"); idx != -1 {
			if num, err := strconv.Atoi(taskID[idx+5:]); err == nil && num >= 0 {
				stepIndex = num
				hasExplicitStep = true
			}
		}
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	if !hasExplicitStep {
		rawResp, err := p.fetchUpstreamTrajectory(cascadeID, port, token)
		if err == nil && rawResp != nil {
			details := p.ParseTrajectoryDetailsCached(rawResp)
			for _, t := range details.RunningTasks {
				if taskID == "" || t.ID == taskID || strings.HasSuffix(t.ID, "/"+taskID) || strings.HasSuffix(taskID, "/"+t.ID) {
					stepIndex = t.StepIndex
					break
				}
			}
			if stepIndex < 0 && taskID == "" && len(details.RunningTasks) == 1 {
				stepIndex = details.RunningTasks[0].StepIndex
			}
		}
	}

	if stepIndex < 0 {
		writeJSONError(w, "no matching running task found", http.StatusNotFound)
		return
	}

	if err := p.CancelCascadeStepContext(r.Context(), cascadeID, stepIndex, port, token); err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] CancelCascadeStep failed (cascade: %s, step: %d)", cascadeID, stepIndex), "err", err)
		writeJSONError(w, "cancel step failed: "+err.Error(), http.StatusInternalServerError)
		return
	}

	// Immediately invalidate trajectory cache so next stream tick picks up the changed status
	ClearTrajectoryCache(cascadeID)
	MarkCascadeMutated(cascadeID, 4*time.Second)
	ClearPendingMessagesCache(cascadeID)
	p.notifyStreamTouch(cascadeID)

	w.Header().Set("Content-Type", "application/json")
	w.Write([]byte(`{"success":true}`))
}

// HandleCascadeRevertPreview handles POST /gateway/cascade/revert/preview.
func (p *Proxy) HandleCascadeRevertPreview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	var req RevertPreviewRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.CascadeID = strings.TrimSpace(req.CascadeID)
	if req.CascadeID == "" {
		writeJSONError(w, "cascadeId is required", http.StatusBadRequest)
		return
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	res, err := p.GetRevertPreviewContext(r.Context(), req.CascadeID, req.StepIndex, req.TargetStepIndex, port, token)
	if err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] Revert preview failed for cascade %s (step %d)", shortCascadeID(req.CascadeID), req.StepIndex), "err", err)
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	data, err := json.Marshal(res)
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// HandleCascadeRevertExecute handles POST /gateway/cascade/revert/execute.
func (p *Proxy) HandleCascadeRevertExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeAPIError(w, r, http.StatusMethodNotAllowed, "method_not_allowed", "api.err.method_not_allowed")
		return
	}
	var req RevertExecuteRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.CascadeID = strings.TrimSpace(req.CascadeID)
	if req.CascadeID == "" {
		writeJSONError(w, "cascadeId is required", http.StatusBadRequest)
		return
	}

	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	targetIndex, err := p.ExecuteRevertContext(r.Context(), req.CascadeID, req.StepIndex, req.TargetStepIndex, req.ConversationOnly, port, token)
	if err != nil {
		slog.Warn(fmt.Sprintf("[Proxy] Revert execute failed for cascade %s (step %d)", shortCascadeID(req.CascadeID), req.StepIndex), "err", err)
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	ClearTrajectoryCache(req.CascadeID)
	BumpCascadeHistoryEpoch(req.CascadeID)
	p.ClearSentDraftTombstoneForCascade(req.CascadeID)
	p.OnCascadeRevertedForGuestShare(req.CascadeID, targetIndex)

	data, err := json.Marshal(map[string]interface{}{
		"status":          "ok",
		"cascadeId":       req.CascadeID,
		"targetStepIndex": targetIndex,
	})
	if err != nil {
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

func coerceElicitationValue(rawVal string, propType string) interface{} {
	switch strings.ToLower(strings.TrimSpace(propType)) {
	case "boolean":
		return strings.EqualFold(strings.TrimSpace(rawVal), "true") || rawVal == "1"
	case "integer":
		if n, err := strconv.ParseInt(strings.TrimSpace(rawVal), 10, 64); err == nil {
			return n
		}
	case "number":
		if f, err := strconv.ParseFloat(strings.TrimSpace(rawVal), 64); err == nil {
			return f
		}
	}
	return rawVal
}

func (p *Proxy) buildElicitationResponse(req InteractionSubmitRequest, port int, token string) (string, string) {
	if req.Skipped {
		return "cancel", ""
	}
	trimmedWriteIn := strings.TrimSpace(req.WriteInResponse)
	if req.OptionID == "2" || req.OptionID == "decline" || req.OptionID == "deny" ||
		(!req.Allow && req.OptionID != "__write_in__" && len(req.QuestionResponses) == 0 && trimmedWriteIn == "") {
		return "decline", ""
	}

	// If caller supplied a direct JSON object payload, forward it verbatim.
	if strings.HasPrefix(trimmedWriteIn, "{") && strings.HasSuffix(trimmedWriteIn, "}") {
		var obj map[string]interface{}
		if err := json.Unmarshal([]byte(trimmedWriteIn), &obj); err == nil {
			return "accept", trimmedWriteIn
		}
	}

	type schemaProp struct {
		Type string `json:"type"`
	}
	var orderedKeys []string
	propTypes := make(map[string]string)

	if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(req.CascadeID, port, token, 10*time.Second); err == nil && rawResp != nil {
		if req.StepIndex >= 0 && req.StepIndex < len(rawResp.Trajectory.Steps) {
			ri := rawResp.Trajectory.Steps[req.StepIndex].RequestedInteraction
			if ri != nil && ri.Elicitation != nil && strings.TrimSpace(ri.Elicitation.RequestedSchemaJSON) != "" {
				var schema struct {
					Properties map[string]schemaProp `json:"properties"`
					Required   []string              `json:"required"`
				}
				if json.Unmarshal([]byte(ri.Elicitation.RequestedSchemaJSON), &schema) == nil && len(schema.Properties) > 0 {
					seen := make(map[string]bool, len(schema.Properties))
					for _, rk := range schema.Required {
						if p, ok := schema.Properties[rk]; ok && !seen[rk] {
							orderedKeys = append(orderedKeys, rk)
							propTypes[rk] = p.Type
							seen[rk] = true
						}
					}
					var rest []string
					for k, p := range schema.Properties {
						propTypes[k] = p.Type
						if !seen[k] {
							rest = append(rest, k)
						}
					}
					sort.Strings(rest)
					orderedKeys = append(orderedKeys, rest...)
				}
			}
		}
	}

	content := make(map[string]interface{})
	if len(req.QuestionResponses) > 0 && len(orderedKeys) > 0 {
		for i, qr := range req.QuestionResponses {
			idx := qr.QuestionIndex
			if idx < 0 || idx >= len(orderedKeys) {
				idx = i
			}
			if idx >= len(orderedKeys) || qr.Skipped {
				continue
			}
			key := orderedKeys[idx]
			val := strings.TrimSpace(qr.WriteInResponse)
			if val == "" && len(qr.SelectedOptionIDs) > 0 {
				opt := qr.SelectedOptionIDs[0]
				if opt != "__write_in__" && opt != "5" {
					val = opt
				}
			}
			content[key] = coerceElicitationValue(val, propTypes[key])
		}
	} else if len(orderedKeys) > 0 {
		key := orderedKeys[0]
		val := trimmedWriteIn
		if val == "" && req.OptionID != "" && req.OptionID != "__write_in__" && req.OptionID != "1" && req.OptionID != "5" {
			val = req.OptionID
		}
		content[key] = coerceElicitationValue(val, propTypes[key])
	} else if trimmedWriteIn != "" {
		content["value"] = trimmedWriteIn
	}

	encoded, err := json.Marshal(content)
	if err != nil {
		return "accept", "{}"
	}
	return "accept", string(encoded)
}
