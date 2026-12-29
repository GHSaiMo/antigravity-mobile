package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/proxy"
)

// =========================================================================
// Phase 1 Core Cascade-Scoped HTTP / ConnectRPC / WebSocket Routing
// =========================================================================

type cascadeRoutingFields struct {
	CascadeID            string   `json:"cascadeId"`
	CascadeIDSnake       string   `json:"cascade_id"`
	CascadeIDs           []string `json:"cascadeIds"`
	CascadeIDsSnake      []string `json:"cascade_ids"`
	ConversationID       string   `json:"conversationId"`
	ConversationIDSnake  string   `json:"conversation_id"`
	ParentCascadeID      string   `json:"parentCascadeId"`
	ParentConversationID string   `json:"parentConversationId"`
	RootCascadeID        string   `json:"rootCascadeId"`
	RootConversationID   string   `json:"rootConversationId"`
	SideQuestionID       string   `json:"sideQuestionId"`
	SourceCascadeID      string   `json:"sourceCascadeId"`
}

func (f cascadeRoutingFields) firstCascadeID() string {
	for _, s := range []string{
		f.CascadeID, f.CascadeIDSnake, f.ConversationID, f.ConversationIDSnake,
		f.ParentCascadeID, f.ParentConversationID, f.RootCascadeID, f.RootConversationID,
		f.SideQuestionID, f.SourceCascadeID,
	} {
		if v := strings.TrimSpace(s); v != "" {
			return v
		}
	}
	for _, list := range [][]string{f.CascadeIDs, f.CascadeIDsSnake} {
		for _, s := range list {
			if v := strings.TrimSpace(s); v != "" {
				return v
			}
		}
	}
	return ""
}

type cascadeRoutingPeek struct {
	cascadeRoutingFields
	TaskID string `json:"taskId"`
	Calls  []struct {
		Body cascadeRoutingFields `json:"body"`
	} `json:"calls"`
}

func (p *cascadeRoutingPeek) extractCascadeID() string {
	if cid := p.cascadeRoutingFields.firstCascadeID(); cid != "" {
		return cid
	}
	for _, c := range p.Calls {
		if cid := c.Body.firstCascadeID(); cid != "" {
			return cid
		}
	}
	return ""
}

func isRemoteDraftOrAttachmentPath(path string) bool {
	return isRPCMethod(path, "SendUserCascadeMessage") ||
		path == "/gateway/btw/start" ||
		path == "/gateway/btw/reply"
}

func (h *Hub) handleCascadeRoutedRequest(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// 1. Check explicit node override (?node= or ?mgy_node=); fail closed if target node is unavailable/disabled.
	if explicit := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("mgy_node")); explicit != "" {
		if strings.EqualFold(explicit, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable on headless hub")
				return
			}
			local.ServeHTTP(w, r)
			return
		}
		node, ok := h.lookupNode(explicit)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", explicit))
			return
		}
		if isWebSocketUpgrade(r) {
			h.bridgeWSToNode(w, r, node, "")
		} else {
			h.forwardHTTPToNode(w, r, node, "", nil, nil, nil)
		}
		return
	}

	// 1b. Single-node Hub fast path: direct zero-copy passthrough to local when no remote nodes are enabled.
	enabledRemotes := h.enabledRemoteNodes()
	if !h.opts.Headless && len(enabledRemotes) == 0 && local != nil {
		local.ServeHTTP(w, r)
		return
	}

	// 2. Extract cascadeId from query parameters or explicit scope header first (works for GET + WebSocket upgrades + query/header-scoped POSTs without touching body)
	cascadeID := extractCascadeIDFromQuery(r.URL.Query())
	if cascadeID == "" {
		cascadeID = strings.TrimSpace(r.Header.Get("X-Mgy-Cascade-Id"))
	}

	// 3. Only read/peek request body when cascadeId was NOT provided in query params.
	// Uses a minimal targeted struct instead of map[string]any to avoid allocating full ASTs on large payloads.
	var bodyBytes []byte
	var taskIDFromBody string
	isMutatingHTTP := !isWebSocketUpgrade(r) && r.Body != nil &&
		(r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch || r.Method == http.MethodDelete)
	if cascadeID == "" && isMutatingHTTP {
		var ok bool
		bodyBytes, ok = readHubBodyWithLimit(w, r, int64(e2ee.MaxRelayPayloadBytes), "failed to read request body")
		if !ok {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			var peek cascadeRoutingPeek
			if json.Unmarshal(bodyBytes, &peek) == nil {
				cascadeID = peek.extractCascadeID()
				taskIDFromBody = strings.TrimSpace(peek.TaskID)
			}
		}
	}

	// 4. Resolve target node from cascadeIndex (or taskIndex for task stop)
	var targetNodeID string
	var found bool
	if cascadeID != "" {
		targetNodeID, found = h.lookupCascadeNode(cascadeID)
	}
	if !found && taskIDFromBody != "" {
		targetNodeID, found = h.lookupTaskNode(taskIDFromBody)
	}

	// If cascadeId is still unknown and we have remote nodes, check the 5s negative probe cache
	// first; otherwise refresh trajectory indices (singleflight) and fall back to bounded
	// concurrent read-only owner probe (singleflight).
	var hadProbeFailure bool
	if !found && cascadeID != "" && len(enabledRemotes) > 0 {
		if !h.isCascadeNegativelyCached(cascadeID) {
			h.refreshCascadeIndexQuick(r.Context(), local)
			targetNodeID, found = h.lookupCascadeNode(cascadeID)
			if !found {
				targetNodeID, found, hadProbeFailure = h.probeCascadeOwner(r.Context(), cascadeID, local)
			}
		}
	}

	var remoteNode NodeConfig
	useRemote := false
	if found {
		if targetNodeID != LocalNodeID {
			n, ok := h.lookupNode(targetNodeID)
			if !ok || !n.Enabled {
				writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("target node %s is disabled or unavailable", targetNodeID))
				return
			}
			remoteNode = n
			useRemote = true
		} else if h.opts.Headless {
			writeJSONError(w, http.StatusServiceUnavailable, "local node is disabled in headless hub mode")
			return
		}
	} else if cascadeID != "" && (len(enabledRemotes) > 0 || h.opts.Headless) {
		// Explicit cascade-scoped request could not be matched to any node: never silently misroute
		// it to the default node (which would execute against the wrong machine).
		if hadProbeFailure {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("cascade %s could not be located (one or more Hub nodes are unreachable)", cascadeID))
		} else {
			writeJSONError(w, http.StatusNotFound, fmt.Sprintf("cascade %s not found on any Hub node", cascadeID))
		}
		return
	} else {
		// Unscoped gateway endpoint (e.g. /gateway/models, /connect-websocket without cascadeId),
		// or single-node non-headless Hub with no remote nodes: route locally or to default remote node.
		remoteNode, useRemote = h.pickDefaultTarget()
	}

	ownerNodeID := LocalNodeID
	if useRemote {
		ownerNodeID = remoteNode.ID
	}

	// Only read/unmarshal rawMap when forwarding to a remote node on draft/attachment-rewriting endpoints,
	// preserving remote draftScopeKey stripping, cloud-draft hydration, and attachment replication even when
	// cascadeId was supplied in query params.
	var rawMap map[string]any
	var remoteDraftScopeKey string
	var hubDraftSentPayload []byte
	if useRemote && isMutatingHTTP && isRemoteDraftOrAttachmentPath(r.URL.Path) {
		if bodyBytes == nil && r.Body != nil {
			var ok bool
			bodyBytes, ok = readHubBodyWithLimit(w, r, int64(e2ee.MaxRelayPayloadBytes), "failed to read request body")
			if !ok {
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
		if len(bodyBytes) > 0 && json.Unmarshal(bodyBytes, &rawMap) == nil && rawMap != nil {
			if dsk, ok := rawMap["draftScopeKey"].(string); ok {
				remoteDraftScopeKey = strings.TrimSpace(dsk)
				delete(rawMap, "draftScopeKey")
				if stripped, err := json.Marshal(rawMap); err == nil {
					bodyBytes = stripped
				}
			}
			hubDraftSentPayload = bodyBytes
		}
	}

	// Build response hooks for creation/fork/btw/subagent/swarm/delete so cascadeIndex & events
	// stay immediately up to date for BOTH local and remote nodes.
	// Status-only hooks (onStatus) never buffer response bodies so streaming ConnectRPC POSTs
	// (e.g. StreamTerminalOutput, StreamAgentStateUpdates) stream immediately with per-chunk Flush().
	var hooks *forwardHooks
	if !isWebSocketUpgrade(r) {
		switch {
		case useRemote && isRPCMethod(r.URL.Path, "SendUserCascadeMessage"):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						if cascadeID != "" || remoteDraftScopeKey != "" {
							sentPayload := hubDraftSentPayload
							if len(sentPayload) == 0 {
								sentPayload = bodyBytes
							}
							proxy.MarkDraftSentFromPayload(cascadeID, sentPayload, remoteDraftScopeKey)
						}
						h.BumpEvents()
					}
				},
			}
		case isRPCMethod(r.URL.Path, "DeleteCascadeTrajectory"):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 && cascadeID != "" {
						h.removeCascade(cascadeID)
						proxy.MarkDraftDeletedForCascade(cascadeID)
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/cascade/fork" || r.URL.Path == "/gateway/btw/start" || r.URL.Path == "/gateway/btw/promote":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
						if r.URL.Path == "/gateway/btw/promote" && cascadeID != "" {
							h.removeCascade(cascadeID)
							proxy.MarkDraftDeletedForCascade(cascadeID)
						}
						h.BumpEvents()
					}
				},
			}
		case r.URL.Path == "/gateway/btw/list" ||
			r.URL.Path == "/gateway/btw/status" ||
			r.URL.Path == "/gateway/cascade/messages" ||
			r.URL.Path == "/gateway/swarm":
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						h.indexRelatedCascadesFromResponse(r.URL.Path, respBody, ownerNodeID)
					}
				},
			}
		case useRemote && r.Method == http.MethodPost && !isReadOnlyHubRPC(r.URL.Path):
			hooks = &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						h.BumpEvents()
					}
				},
			}
		}
	}

	if !useRemote {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
			return
		}
		if hooks != nil && hooks.inspectBody != nil {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			respBytes := rec.Body.Bytes()
			hooks.inspectBody(rec.Code, respBytes)
			if hooks.onStatus != nil {
				hooks.onStatus(rec.Code)
			}
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(respBytes)
			return
		}
		if hooks != nil && hooks.onStatus != nil {
			cw := &statusCaptureResponseWriter{ResponseWriter: w, statusCode: http.StatusOK}
			local.ServeHTTP(cw, r)
			hooks.onStatus(cw.statusCode)
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	// WebSocket bridge
	if isWebSocketUpgrade(r) {
		h.bridgeWSToNode(w, r, remoteNode, "")
		return
	}

	// Phase 2: Before forwarding SendUserCascadeMessage or /gateway/btw/{start,reply} to a remote node,
	// first hydrate any Hub-stored cloud draft (since /gateway/drafts lives on Hub local), then
	// lazily replicate any Hub-staged file or media attachments onto that remote node!
	if rawMap != nil && isRPCMethod(r.URL.Path, "SendUserCascadeMessage") {
		hydrated, stripped, releaseCloudDraft, draftErr := proxy.HydrateCloudDraftForSend(rawMap, cascadeID, remoteDraftScopeKey)
		if releaseCloudDraft != nil {
			defer releaseCloudDraft()
		}
		if draftErr != nil {
			errCode := proxy.ErrCodeDraftStale
			if errors.Is(draftErr, proxy.ErrCloudDraftInFlight) {
				errCode = proxy.ErrCodeDraftInFlight
			}
			w.Header().Set(proxy.HeaderMgyError, errCode)
			writeJSON(w, http.StatusConflict, map[string]string{
				"code":  errCode,
				"error": draftErr.Error(),
			})
			return
		}
		if hydrated || stripped {
			if updated, merr := json.Marshal(rawMap); merr == nil {
				bodyBytes = updated
				hubDraftSentPayload = updated
			}
		}
	}
	if rawMap != nil && (isRPCMethod(r.URL.Path, "SendUserCascadeMessage") ||
		r.URL.Path == "/gateway/btw/start" ||
		r.URL.Path == "/gateway/btw/reply") {
		if rewritten, changed, repErr := h.replicateAttachmentsForRemoteNode(r.Context(), remoteNode, rawMap); repErr != nil {
			slog.Warn("[Hub] Failed to replicate attachments to remote node", "node", remoteNode.ID, "err", repErr)
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed to transfer attachment to node %s: %v", remoteNode.Name, repErr))
			return
		} else if changed {
			bodyBytes = rewritten
		}
	}

	h.forwardHTTPToNode(w, r, remoteNode, "", nil, bodyBytes, hooks)
}

// handleHubQueueMode routes per-cascade /gateway/queue-mode requests to the owning remote node
// and fans out global `enabled` toggle changes across Hub local + all remote nodes.
func (h *Hub) handleHubQueueMode(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if cid != "" {
			if nodeID, ok := h.lookupCascadeNode(cid); ok && nodeID != LocalNodeID {
				if remoteNode, found := h.lookupNode(nodeID); found && remoteNode.Enabled {
					h.forwardHTTPToNode(w, r, remoteNode, "", nil, nil, nil)
					return
				}
			}
		}
		if h.opts.Headless || local == nil {
			if remote, useRemote := h.pickDefaultTarget(); useRemote {
				h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
				return
			}
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPut && r.Method != http.MethodPost {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	bodyBytes, ok := readHubBodyWithLimit(w, r, 16*1024, "failed reading body")
	if !ok {
		return
	}
	var req struct {
		Enabled   *bool  `json:"enabled,omitempty"`
		CascadeID string `json:"cascadeId"`
		Mode      string `json:"mode"`
	}
	_ = json.Unmarshal(bodyBytes, &req)
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" {
		cid = strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	}

	// Fan-out global enabled flag to all remote nodes when toggled.
	remoteNodes := h.filteredRemoteNodes()
	if req.Enabled != nil {
		if togglePayload, merr := json.Marshal(map[string]any{"enabled": *req.Enabled}); merr == nil {
			parentCtx := h.rootCtx
			if parentCtx == nil {
				parentCtx = context.Background()
			}
			for _, node := range remoteNodes {
				go func(n NodeConfig) {
					ctx, cancel := context.WithTimeout(parentCtx, 5*time.Second)
					defer cancel()
					_, _, _, _ = h.doNodeRequest(ctx, h.listClient, n, http.MethodPut, "/gateway/queue-mode", "", togglePayload, "application/json")
				}(node)
			}
		}
	}

	if cid != "" {
		if nodeID, ok := h.lookupCascadeNode(cid); ok && nodeID != LocalNodeID {
			if remoteNode, found := h.lookupNode(nodeID); found && remoteNode.Enabled {
				if req.Enabled != nil && !h.opts.Headless && local != nil {
					rec := httptest.NewRecorder()
					local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
				}
				h.forwardHTTPToNode(w, r, remoteNode, "", nil, bodyBytes, nil)
				return
			}
		}
	}
	if h.opts.Headless || local == nil {
		if req.Enabled != nil && len(remoteNodes) > 0 {
			writeJSON(w, http.StatusOK, map[string]any{"enabled": *req.Enabled})
			return
		}
		writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
		return
	}
	local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
}

// handleHubScheduledPrompts routes /gateway/scheduled-prompts[/{id}[/send-now]] to the
// node owning cascadeId (or target workspace/project/node for new-chat scheduled creation),
// hydrating Hub cloud drafts, replicating Hub-staged attachments, and indexing materialized cascades.
func (h *Hub) handleHubScheduledPrompts(w http.ResponseWriter, r *http.Request, local http.Handler) {
	cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	if cid == "" {
		cid = strings.TrimSpace(r.URL.Query().Get("cascade_id"))
	}

	var bodyBytes []byte
	var rawMap map[string]interface{}
	if r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch {
		var ok bool
		bodyBytes, ok = readHubBodyWithLimit(w, r, 25<<20, "failed reading body")
		if !ok {
			return
		}
		if len(bodyBytes) > 0 && json.Unmarshal(bodyBytes, &rawMap) == nil && rawMap != nil && cid == "" {
			if s, ok := rawMap["cascadeId"].(string); ok {
				cid = strings.TrimSpace(s)
			}
		}
	}

	isCreatePost := r.Method == http.MethodPost && (r.URL.Path == "/gateway/scheduled-prompts" || r.URL.Path == "/gateway/scheduled-prompts/")
	isNewChatCreate := false
	if isCreatePost && cid == "" && rawMap != nil {
		createNewFlag, _ := rawMap["createNew"].(bool)
		_, hasWS := rawMap["workspaceUri"]
		_, hasPID := rawMap["projectId"]
		_, hasEnv := rawMap["environmentId"]
		_, hasCloud := rawMap["cloud"]
		_, hasBackend := rawMap["backend"]
		isNewChatCreate = createNewFlag || hasWS || hasPID || hasEnv || hasCloud || hasBackend
	}

	targetNodeID := ""
	modifiedBody := false

	if cid != "" {
		if nodeID, ok := h.lookupCascadeNode(cid); ok {
			targetNodeID = nodeID
		}
	} else if isNewChatCreate && rawMap != nil {
		if explicit := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam)); explicit != "" {
			targetNodeID = explicit
		}
		if explicit, _ := rawMap["nodeId"].(string); strings.TrimSpace(explicit) != "" && targetNodeID == "" {
			targetNodeID = strings.TrimSpace(explicit)
			delete(rawMap, "nodeId")
			modifiedBody = true
		}
		if pid, _ := rawMap["projectId"].(string); strings.TrimSpace(pid) != "" {
			pid = strings.TrimSpace(pid)
			if nid, orig, ok := DecodeNodeProjectID(pid); ok {
				if targetNodeID == "" {
					targetNodeID = nid
				}
				rawMap["projectId"] = orig
				modifiedBody = true
			} else if targetNodeID == "" {
				if nid, ok := h.lookupProjectIDNode(pid); ok {
					targetNodeID = nid
				}
			}
		}
		if rawWS, ok := rawMap["workspaceUri"].(string); ok && strings.TrimSpace(rawWS) != "" {
			trimmedWS := strings.TrimSpace(rawWS)
			if strings.HasPrefix(trimmedWS, "project://") {
				innerPID := strings.TrimSpace(strings.TrimPrefix(trimmedWS, "project://"))
				if nid, orig, ok := DecodeNodeProjectID(innerPID); ok {
					if targetNodeID == "" {
						targetNodeID = nid
					}
					rawMap["workspaceUri"] = "project://" + orig
					modifiedBody = true
				} else if targetNodeID == "" && innerPID != "" {
					if nid, ok := h.lookupProjectIDNode(innerPID); ok {
						targetNodeID = nid
					}
				}
			} else if strings.HasPrefix(trimmedWS, "project:") {
				innerPID := strings.TrimSpace(strings.TrimPrefix(trimmedWS, "project:"))
				if nid, orig, ok := DecodeNodeProjectID(innerPID); ok {
					if targetNodeID == "" {
						targetNodeID = nid
					}
					rawMap["workspaceUri"] = "project:" + orig
					modifiedBody = true
				} else if targetNodeID == "" && innerPID != "" {
					if nid, ok := h.lookupProjectIDNode(innerPID); ok {
						targetNodeID = nid
					}
				}
			} else if clean, nid, ok := StripNodeHintFromURI(trimmedWS); ok {
				if targetNodeID == "" {
					targetNodeID = nid
				}
				rawMap["workspaceUri"] = clean
				modifiedBody = true
			} else if targetNodeID == "" {
				if nid, ok := h.lookupUniqueWorkspaceNode(trimmedWS); ok {
					targetNodeID = nid
				}
			}
		}
	}

	var remoteNode NodeConfig
	useRemote := false
	if targetNodeID != "" {
		if strings.EqualFold(targetNodeID, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable on headless hub")
				return
			}
		} else {
			n, found := h.lookupNode(targetNodeID)
			if !found || !n.Enabled {
				if isNewChatCreate {
					writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
					return
				}
			} else {
				remoteNode = n
				useRemote = true
			}
		}
	} else if isNewChatCreate {
		remoteNode, useRemote = h.pickDefaultTarget()
	}

	if modifiedBody && rawMap != nil {
		if updated, mErr := json.Marshal(rawMap); mErr == nil {
			bodyBytes = updated
		}
	}

	if useRemote {
		draftScopeKey := ""
		if isCreatePost && rawMap != nil {
			draftScopeKey, _ = rawMap["draftScopeKey"].(string)
			draftScopeKey = strings.TrimSpace(draftScopeKey)
			if hydrated, stripped, releaseDraft, draftErr := proxy.HydrateCloudDraftForSend(rawMap, cid, draftScopeKey); draftErr != nil {
				if releaseDraft != nil {
					releaseDraft()
				}
				writeJSONError(w, http.StatusConflict, draftErr.Error())
				return
			} else {
				if releaseDraft != nil {
					defer releaseDraft()
				}
				if hydrated || stripped {
					if updated, mErr := json.Marshal(rawMap); mErr == nil {
						bodyBytes = updated
					}
				}
			}
			if rewritten, changed, repErr := h.replicateAttachmentsForRemoteNode(r.Context(), remoteNode, rawMap); repErr != nil {
				slog.Warn("[Hub] Failed to replicate scheduled-prompt attachments to remote node", "node", remoteNode.ID, "err", repErr)
				writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("failed to transfer attachment to node %s: %v", remoteNode.Name, repErr))
				return
			} else if changed {
				bodyBytes = rewritten
			}
		}
		var hooks *forwardHooks
		if r.Method != http.MethodGet {
			sentBody := bodyBytes
			capturedScopeKey := draftScopeKey
			capturedCID := cid
			hooks = &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						newCID := extractNewCascadeIDFromResponse(respBody)
						if newCID != "" {
							h.indexCascade(newCID, remoteNode.ID)
						}
						tombCID := newCID
						if tombCID == "" {
							tombCID = capturedCID
						}
						if isCreatePost && capturedScopeKey != "" && tombCID != "" {
							proxy.MarkDraftSentFromPayload(tombCID, sentBody, capturedScopeKey)
						}
						h.BumpEvents()
					}
				},
			}
		}
		h.forwardHTTPToNode(w, r, remoteNode, "", nil, bodyBytes, hooks)
		return
	}

	if h.opts.Headless || local == nil {
		if remote, ok := h.pickDefaultTarget(); ok {
			h.forwardHTTPToNode(w, r, remote, "", nil, bodyBytes, nil)
			return
		}
		writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
		return
	}
	if isNewChatCreate {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
		if rec.Code >= 200 && rec.Code < 300 {
			if newCID := extractNewCascadeIDFromResponse(rec.Body.Bytes()); newCID != "" {
				h.indexCascade(newCID, LocalNodeID)
			}
			h.BumpEvents()
		}
		copyResponseHeaders(w.Header(), rec.Header(), true)
		w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}
	if len(bodyBytes) > 0 {
		local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
		return
	}
	local.ServeHTTP(w, r)
}

type statusCaptureResponseWriter struct {
	http.ResponseWriter
	statusCode  int
	wroteHeader bool
}

func (w *statusCaptureResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.statusCode = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusCaptureResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.statusCode = http.StatusOK
		w.wroteHeader = true
	}
	return w.ResponseWriter.Write(p)
}

func (w *statusCaptureResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusCaptureResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (h *Hub) indexTrajectorySummariesJSON(body []byte, nodeID string) {
	var env struct {
		TrajectorySummaries map[string]map[string]any `json:"trajectorySummaries"`
	}
	if json.Unmarshal(body, &env) != nil || len(env.TrajectorySummaries) == 0 {
		return
	}
	activeNodes := h.activeNodeSetSnapshot()
	h.indexMu.Lock()
	for cid, summary := range env.TrajectorySummaries {
		h.indexSummaryMetadataLocked(cid, summary, nodeID, activeNodes)
	}
	h.indexMu.Unlock()
	h.clearNegativeProbes(env.TrajectorySummaries)
}

func (h *Hub) indexRelatedCascadesFromResponse(path string, respBody []byte, ownerNodeID string) {
	if len(respBody) == 0 || ownerNodeID == "" {
		return
	}
	var ids []string
	switch path {
	case "/gateway/cascade/fork", "/gateway/btw/start", "/gateway/btw/promote":
		if newCID := extractNewCascadeIDFromResponse(respBody); newCID != "" {
			ids = append(ids, newCID)
		}
	case "/gateway/btw/list":
		var env struct {
			ParentCascadeID string `json:"parentCascadeId"`
			Items           []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"items"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.ParentCascadeID != "" {
				ids = append(ids, env.ParentCascadeID)
			}
			for _, it := range env.Items {
				if it.CascadeID != "" {
					ids = append(ids, it.CascadeID)
				}
			}
		}
	case "/gateway/btw/status":
		var env struct {
			CascadeID       string `json:"cascadeId"`
			ParentCascadeID string `json:"parentCascadeId"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.ParentCascadeID != "" {
				ids = append(ids, env.ParentCascadeID)
			}
		}
	case "/gateway/cascade/messages":
		var env struct {
			CascadeID          string `json:"cascadeId"`
			ParentConversation string `json:"parentConversationId"`
			BranchOrigin       *struct {
				ParentCascadeID string `json:"parentCascadeId"`
			} `json:"branchOrigin"`
			Swarm *struct {
				CoordinatorID string `json:"coordinatorId"`
			} `json:"swarm"`
			Subagents []struct {
				ConversationID string `json:"conversationId"`
			} `json:"subagents"`
			SideQuestions []struct {
				CascadeID string `json:"cascadeId"`
			} `json:"sideQuestions"`
			Messages []struct {
				Subagent *struct {
					ConversationID string `json:"conversationId"`
				} `json:"subagent"`
				Workflow *struct {
					Phases []struct {
						Subagents []struct {
							ConversationID string `json:"conversationId"`
						} `json:"subagents"`
					} `json:"phases"`
				} `json:"workflow"`
			} `json:"messages"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.ParentConversation != "" {
				ids = append(ids, env.ParentConversation)
			}
			if env.BranchOrigin != nil && env.BranchOrigin.ParentCascadeID != "" {
				ids = append(ids, env.BranchOrigin.ParentCascadeID)
			}
			if env.Swarm != nil && env.Swarm.CoordinatorID != "" {
				ids = append(ids, env.Swarm.CoordinatorID)
			}
			for _, sa := range env.Subagents {
				if sa.ConversationID != "" {
					ids = append(ids, sa.ConversationID)
				}
			}
			for _, sq := range env.SideQuestions {
				if sq.CascadeID != "" {
					ids = append(ids, sq.CascadeID)
				}
			}
			for _, m := range env.Messages {
				if m.Subagent != nil && m.Subagent.ConversationID != "" {
					ids = append(ids, m.Subagent.ConversationID)
				}
				if m.Workflow != nil {
					for _, ph := range m.Workflow.Phases {
						for _, sa := range ph.Subagents {
							if sa.ConversationID != "" {
								ids = append(ids, sa.ConversationID)
							}
						}
					}
				}
			}
		}
	case "/gateway/swarm":
		var env struct {
			CascadeID     string `json:"cascadeId"`
			CoordinatorID string `json:"coordinatorId"`
			Members       []struct {
				ConversationID string `json:"conversationId"`
			} `json:"members"`
		}
		if json.Unmarshal(respBody, &env) == nil {
			if env.CascadeID != "" {
				ids = append(ids, env.CascadeID)
			}
			if env.CoordinatorID != "" {
				ids = append(ids, env.CoordinatorID)
			}
			for _, m := range env.Members {
				if m.ConversationID != "" {
					ids = append(ids, m.ConversationID)
				}
			}
		}
	}
	if len(ids) == 0 {
		return
	}
	activeNodes := h.activeNodeSetSnapshot()
	h.indexMu.Lock()
	for _, cid := range ids {
		h.indexCascadeLocked(cid, ownerNodeID, activeNodes)
	}
	h.indexMu.Unlock()
	h.probeMu.Lock()
	if len(h.probeNeg) > 0 {
		for _, cid := range ids {
			delete(h.probeNeg, strings.TrimSpace(cid))
		}
	}
	h.probeMu.Unlock()
}

func (h *Hub) refreshCascadeIndexQuick(ctx context.Context, local http.Handler) {
	// Singleflight coalescing: concurrent unknown-cascade lookups share one cluster index refresh.
	h.refreshMu.Lock()
	if fl := h.refreshFlight; fl != nil {
		h.refreshMu.Unlock()
		select {
		case <-fl.done:
		case <-ctx.Done():
		}
		return
	}
	fl := &refreshIndexFlight{done: make(chan struct{})}
	h.refreshFlight = fl
	h.refreshMu.Unlock()

	defer func() {
		h.refreshMu.Lock()
		if h.refreshFlight == fl {
			h.refreshFlight = nil
		}
		h.refreshMu.Unlock()
		close(fl.done)
	}()

	refreshCtx, cancelAll := context.WithTimeout(h.rootCtx, h.listTimeout)
	defer cancelAll()

	nodes := h.enabledRemoteNodes()
	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, err := http.NewRequestWithContext(refreshCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories", bytes.NewReader([]byte("{}")))
			if err != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK {
				h.indexTrajectorySummariesJSON(rec.Body.Bytes(), LocalNodeID)
			}
		}()
	}
	for _, n := range nodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			code, _, body, err := h.doNodeRequest(
				refreshCtx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories",
				"", []byte("{}"), "application/json",
			)
			if err != nil || code != http.StatusOK {
				return
			}
			h.indexTrajectorySummariesJSON(body, node.ID)
		}(n)
	}
	wg.Wait()
}

func looksLikeOwnedTrajectoryResponse(body []byte) bool {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 {
		return false
	}
	var m map[string]any
	if json.Unmarshal(trimmed, &m) != nil || len(m) == 0 {
		return false
	}
	if _, hasErr := m["error"]; hasErr {
		return false
	}
	if codeStr, ok := m["code"].(string); ok && strings.TrimSpace(codeStr) != "" {
		return false
	}
	return true
}

// probeCascadeOwner performs a bounded, read-only concurrent GetCascadeTrajectory probe across
// local and enabled remote nodes to locate cascades absent from GetAllCascadeTrajectories
// (e.g. hidden subagents, Swarm workers, or cascades on nodes whose list refresh timed out).
// Coalesces concurrent probes for the same cascadeID via singleflight and caches confirmed
// negative results (all nodes reachable, none own cascadeID) for 5s.
func (h *Hub) probeCascadeOwner(ctx context.Context, cascadeID string, local http.Handler) (nodeID string, found bool, hadNodeFailure bool) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return "", false, false
	}
	if h.isCascadeNegativelyCached(cascadeID) {
		return "", false, false
	}

	h.probeMu.Lock()
	if fl, ok := h.probeFlights[cascadeID]; ok && fl != nil {
		h.probeMu.Unlock()
		select {
		case <-fl.done:
			return fl.nodeID, fl.found, fl.hadNodeFailure
		case <-ctx.Done():
			return "", false, true
		}
	}
	fl := &probeOwnerFlight{done: make(chan struct{})}
	if h.probeFlights == nil {
		h.probeFlights = make(map[string]*probeOwnerFlight)
	}
	h.probeFlights[cascadeID] = fl
	h.probeMu.Unlock()

	startRev := h.events.currentRev()
	defer func() {
		fl.nodeID = nodeID
		fl.found = found
		fl.hadNodeFailure = hadNodeFailure
		h.probeMu.Lock()
		if h.probeFlights[cascadeID] == fl {
			delete(h.probeFlights, cascadeID)
		}
		h.probeMu.Unlock()
		if !found && !hadNodeFailure {
			h.recordNegativeProbe(cascadeID, startRev)
		}
		close(fl.done)
	}()

	probeBody, err := json.Marshal(map[string]string{"cascadeId": cascadeID})
	if err != nil {
		return "", false, false
	}

	probeCtx, cancel := context.WithTimeout(h.rootCtx, h.listTimeout)
	defer cancel()

	// Enforce deterministic owner priority matching aggregationNodeRank (0=local, 1=virtual, 2=remote):
	// a faster remote node can never beat local or an in-process virtual node on a cold cache.
	remoteNodes := h.enabledRemoteNodes()
	var (
		resMu         sync.Mutex
		pendingByRank [3]int
		hasHit        bool
		bestRank      = 3
		bestNodeID    string
		winnerDecided bool
		anyNodeFailed atomic.Bool
	)
	if !h.opts.Headless && local != nil {
		pendingByRank[0] = 1
	}
	for _, n := range remoteNodes {
		r := h.aggregationNodeRank(n.ID)
		if r < 0 || r >= len(pendingByRank) {
			r = 2
		}
		pendingByRank[r]++
	}

	readyCh := make(chan struct{}, 1)
	finishProbe := func(nid string, rank int, hit bool) {
		if rank < 0 || rank >= len(pendingByRank) {
			rank = 2
		}
		resMu.Lock()
		pendingByRank[rank]--
		if hit {
			if !hasHit || rank < bestRank || (rank == bestRank && nid < bestNodeID) {
				hasHit = true
				bestRank = rank
				bestNodeID = nid
			}
		}
		shouldSignal := false
		shouldCancel := false
		if !winnerDecided {
			if hasHit {
				higherPending := 0
				for r := 0; r < bestRank; r++ {
					higherPending += pendingByRank[r]
				}
				if higherPending == 0 {
					winnerDecided = true
					shouldSignal = true
					shouldCancel = true
				}
			} else if pendingByRank[0]+pendingByRank[1]+pendingByRank[2] == 0 {
				winnerDecided = true
				shouldSignal = true
			}
		}
		resMu.Unlock()
		if shouldSignal {
			if shouldCancel {
				cancel()
			}
			select {
			case readyCh <- struct{}{}:
			default:
			}
		}
	}

	var wg sync.WaitGroup
	if !h.opts.Headless && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			hit := false
			defer func() { finishProbe(LocalNodeID, 0, hit) }()
			req, rErr := http.NewRequestWithContext(probeCtx, http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory", bytes.NewReader(probeBody))
			if rErr != nil {
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			req.Header.Set(HeaderHubForwarded, "1")
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code == http.StatusOK && looksLikeOwnedTrajectoryResponse(rec.Body.Bytes()) {
				hit = true
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			rank := h.aggregationNodeRank(node.ID)
			hit := false
			defer func() { finishProbe(node.ID, rank, hit) }()
			code, _, body, reqErr := h.doNodeRequest(
				probeCtx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory",
				"", probeBody, "application/json",
			)
			if reqErr != nil {
				resMu.Lock()
				decided := winnerDecided && hasHit
				resMu.Unlock()
				if !decided && h.rootCtx.Err() == nil {
					anyNodeFailed.Store(true)
				}
				return
			}
			if code == http.StatusOK && looksLikeOwnedTrajectoryResponse(body) {
				hit = true
				return
			}
			if code >= 500 && code != http.StatusNotFound {
				// 502/503/504 from node proxy usually indicates upstream LS offline/error
				// (note: ConnectRPC NotFound can occasionally surface as 404 or 500 with not_found text).
				lower := strings.ToLower(string(body))
				if !strings.Contains(lower, "not found") && !strings.Contains(lower, "not_found") && !strings.Contains(lower, "does not exist") {
					anyNodeFailed.Store(true)
				}
			}
		}(n)
	}

	doneCh := make(chan struct{})
	go func() {
		wg.Wait()
		close(doneCh)
	}()

	select {
	case <-readyCh:
	case <-doneCh:
	}

	resMu.Lock()
	foundHit := hasHit
	winnerID := bestNodeID
	resMu.Unlock()
	if foundHit {
		h.indexCascade(cascadeID, winnerID)
		return winnerID, true, false
	}
	return "", false, anyNodeFailed.Load()
}

func isReadOnlyHubRPC(path string) bool {
	for _, suffix := range []string{
		"/GetAllCascadeTrajectories", "/GetCascadeTrajectory", "/GetCascadeTrajectorySteps", "/GetCascadeNuxes",
		"/GetAuthStatus", "/ReadProjects", "/SearchConversations",
		"/ListBackgroundTasks",
		"/StreamTerminalOutput", "/StreamAgentStateUpdates",
		"/gateway/status", "/gateway/projects", "/gateway/models",
		"/gateway/cascade/messages", "/gateway/cascade/changes", "/gateway/cascade/chapters",
		"/gateway/swarm", "/gateway/btw/list", "/gateway/btw/status",
	} {
		if strings.HasSuffix(path, suffix) {
			return true
		}
	}
	// Treat read-only streaming ConnectRPC subscriptions (e.g. *ReactiveUpdates / StreamSearch*)
	// as read-only without hardcoding non-capability method names.
	if idx := strings.LastIndex(path, "/"); idx >= 0 {
		method := path[idx+1:]
		if strings.HasPrefix(method, "Stream") && (strings.HasSuffix(method, "Updates") || strings.HasSuffix(method, "Output") || strings.HasPrefix(method, "StreamSearch")) {
			return true
		}
	}
	return false
}

func extractCascadeIDFromQuery(q url.Values) string {
	for _, key := range []string{"cascadeId", "cascade_id", "conversationId", "conversation_id", "parentCascadeId", "parentConversationId", "id"} {
		if v := strings.TrimSpace(q.Get(key)); v != "" {
			return v
		}
	}
	return ""
}

func extractCascadeIDFromMap(m map[string]any) string {
	for _, key := range []string{
		"cascadeId", "cascade_id", "conversationId", "conversation_id",
		"parentCascadeId", "parentConversationId", "rootCascadeId", "rootConversationId",
		"sideQuestionId", "sourceCascadeId",
	} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	for _, key := range []string{"cascadeIds", "cascade_ids"} {
		if arr, ok := m[key].([]any); ok {
			for _, elem := range arr {
				if v, ok := elem.(string); ok && strings.TrimSpace(v) != "" {
					return strings.TrimSpace(v)
				}
			}
		}
	}
	// Peek into /gateway/rpc-mux batched calls if present
	if calls, ok := m["calls"].([]any); ok {
		for _, c := range calls {
			if cm, ok := c.(map[string]any); ok {
				if body, ok := cm["body"].(map[string]any); ok {
					if cid := extractCascadeIDFromMap(body); cid != "" {
						return cid
					}
				}
			}
		}
	}
	return ""
}

func extractNewCascadeIDFromResponse(body []byte) string {
	var m map[string]any
	if json.Unmarshal(body, &m) != nil {
		return ""
	}
	for _, key := range []string{"cascadeId", "cascade_id", "sideQuestionId", "conversationId", "newCascadeId"} {
		if v, ok := m[key].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func cloneLocalRequest(r *http.Request, body []byte) *http.Request {
	return cloneLocalRequestWithContext(r.Context(), r, body)
}

func cloneLocalRequestWithContext(ctx context.Context, r *http.Request, body []byte) *http.Request {
	req := r.Clone(ctx)
	req.Header = r.Header.Clone()
	req.Header.Del("Accept-Encoding")
	req.Header.Set(HeaderHubForwarded, "1")
	if body != nil {
		req.Body = io.NopCloser(bytes.NewReader(body))
		req.ContentLength = int64(len(body))
	}
	return req
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(status)
	_, _ = w.Write(data)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	lang := hubResponseWriterLang(w)
	if code, localized, ok := lookupHubAPIError(lang, msg); ok {
		writeJSON(w, status, map[string]string{"code": code, "error": localized})
		return
	}
	writeJSON(w, status, map[string]string{"error": msg})
}

func extractAnnotationCascadeIDs(rawMap map[string]any) (ids []string, arrayKey string) {
	arrayKey = "cascadeIds"
	seen := make(map[string]struct{})
	appendID := func(raw string) {
		cid := strings.TrimSpace(raw)
		if cid == "" {
			return
		}
		if _, dup := seen[cid]; dup {
			return
		}
		seen[cid] = struct{}{}
		ids = append(ids, cid)
	}

	if arr, ok := rawMap["cascadeIds"].([]any); ok && len(arr) > 0 {
		arrayKey = "cascadeIds"
		for _, elem := range arr {
			if s, ok := elem.(string); ok {
				appendID(s)
			}
		}
	} else if arr, ok := rawMap["cascade_ids"].([]any); ok && len(arr) > 0 {
		arrayKey = "cascade_ids"
		for _, elem := range arr {
			if s, ok := elem.(string); ok {
				appendID(s)
			}
		}
	}
	if len(ids) == 0 {
		for _, key := range []string{"cascadeId", "cascade_id"} {
			if s, ok := rawMap[key].(string); ok {
				appendID(s)
			}
		}
	}
	return ids, arrayKey
}

// handleHubUpdateConversationAnnotations routes multi-node UpdateConversationAnnotations (and legacy
// SetCascadeTrajectoryMetadata) requests accurately by owner node, fanning out cross-node batches
// per owner bucket instead of sending all cascadeIds to a single default node.
func (h *Hub) handleHubUpdateConversationAnnotations(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get("mgy_node")) != "" || !h.isMultiNode() {
		h.handleCascadeRoutedRequest(w, r, local)
		return
	}

	bodyBytes, ok := readHubBodyWithLimit(w, r, int64(e2ee.MaxRelayPayloadBytes), "failed to read request body")
	if !ok {
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	var rawMap map[string]any
	if len(bodyBytes) == 0 || json.Unmarshal(bodyBytes, &rawMap) != nil || rawMap == nil {
		h.handleCascadeRoutedRequest(w, r, local)
		return
	}

	uniqueIDs, arrayKey := extractAnnotationCascadeIDs(rawMap)
	if len(uniqueIDs) <= 1 {
		h.handleCascadeRoutedRequest(w, r, local)
		return
	}

	// 1. Resolve owner node for each cascadeId (index -> single refresh -> bounded owner probe).
	ownerByID := make(map[string]string, len(uniqueIDs))
	var unresolved []string
	for _, cid := range uniqueIDs {
		if nid, found := h.lookupCascadeNode(cid); found {
			ownerByID[cid] = nid
		} else {
			unresolved = append(unresolved, cid)
		}
	}
	if len(unresolved) > 0 {
		h.refreshCascadeIndexQuick(r.Context(), local)
		var stillUnresolved []string
		for _, cid := range unresolved {
			if nid, found := h.lookupCascadeNode(cid); found {
				ownerByID[cid] = nid
			} else {
				stillUnresolved = append(stillUnresolved, cid)
			}
		}
		unresolved = stillUnresolved
	}

	var hadProbeFailure atomic.Bool
	if len(unresolved) > 0 {
		var mu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 8)
		for _, cid := range unresolved {
			if h.isCascadeNegativelyCached(cid) {
				continue
			}
			wg.Add(1)
			sem <- struct{}{}
			go func(id string) {
				defer wg.Done()
				defer func() { <-sem }()
				nid, found, failed := h.probeCascadeOwner(r.Context(), id, local)
				if failed {
					hadProbeFailure.Store(true)
				}
				if found {
					mu.Lock()
					ownerByID[id] = nid
					mu.Unlock()
				}
			}(cid)
		}
		wg.Wait()
	}

	// 2. Partition cascadeIds into deterministic per-node buckets.
	buckets := make(map[string][]string)
	var bucketOrder []string
	var missingIDs []string
	unavailableSet := make(map[string]struct{})
	var unavailableOrder []string
	recordUnavailable := func(label string) {
		if _, exists := unavailableSet[label]; !exists {
			unavailableSet[label] = struct{}{}
			unavailableOrder = append(unavailableOrder, label)
		}
	}

	for _, cid := range uniqueIDs {
		nid, found := ownerByID[cid]
		if !found || nid == "" {
			missingIDs = append(missingIDs, cid)
			continue
		}
		if nid == LocalNodeID {
			if h.opts.Headless || local == nil {
				recordUnavailable(LocalNodeID)
				continue
			}
		} else {
			node, exists := h.lookupNode(nid)
			if !exists || !node.Enabled {
				recordUnavailable(nid)
				continue
			}
		}
		if _, exists := buckets[nid]; !exists {
			bucketOrder = append(bucketOrder, nid)
		}
		buckets[nid] = append(buckets[nid], cid)
	}

	// 3. Single-owner fast path: all IDs resolved to one available node -> forward original body verbatim.
	if len(missingIDs) == 0 && len(unavailableOrder) == 0 && len(bucketOrder) == 1 {
		targetID := bucketOrder[0]
		if targetID == LocalNodeID {
			local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
			return
		}
		if node, exists := h.lookupNode(targetID); exists && node.Enabled {
			hooks := &forwardHooks{
				onStatus: func(statusCode int) {
					if statusCode >= 200 && statusCode < 300 {
						h.BumpEvents()
					}
				},
			}
			h.forwardHTTPToNode(w, r, node, "", nil, bodyBytes, hooks)
			return
		}
	}

	if len(bucketOrder) == 0 {
		if len(unavailableOrder) > 0 {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("target node %s is disabled or unavailable", unavailableOrder[0]))
			return
		}
		if hadProbeFailure.Load() {
			writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("cascade %s could not be located (one or more Hub nodes are unreachable)", missingIDs[0]))
		} else {
			writeJSONError(w, http.StatusNotFound, fmt.Sprintf("cascade %s not found on any Hub node", missingIDs[0]))
		}
		return
	}

	// 4. Multi-node concurrent bucket fan-out.
	type bucketResult struct {
		nodeID      string
		status      int
		contentType string
		body        []byte
		err         error
	}

	contentType := r.Header.Get("Content-Type")
	if strings.TrimSpace(contentType) == "" {
		contentType = "application/json"
	}

	results := make([]bucketResult, len(bucketOrder))
	var wg sync.WaitGroup
	for idx, nid := range bucketOrder {
		subIDs := buckets[nid]
		subMap := make(map[string]any, len(rawMap)+1)
		for k, v := range rawMap {
			subMap[k] = v
		}
		delete(subMap, "cascadeId")
		delete(subMap, "cascade_id")
		subMap[arrayKey] = subIDs
		subBody, merr := json.Marshal(subMap)
		if merr != nil {
			results[idx] = bucketResult{nodeID: nid, status: http.StatusInternalServerError, err: merr}
			continue
		}

		wg.Add(1)
		go func(i int, targetID string, payload []byte) {
			defer wg.Done()
			if targetID == LocalNodeID {
				rec := httptest.NewRecorder()
				local.ServeHTTP(rec, cloneLocalRequest(r, payload))
				results[i] = bucketResult{
					nodeID:      targetID,
					status:      rec.Code,
					contentType: rec.Header().Get("Content-Type"),
					body:        append([]byte(nil), rec.Body.Bytes()...),
				}
				return
			}
			node, exists := h.lookupNode(targetID)
			if !exists || !node.Enabled {
				results[i] = bucketResult{nodeID: targetID, status: http.StatusServiceUnavailable}
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, hdr, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, node, http.MethodPost, r.URL.Path, r.URL.RawQuery, payload, contentType)
			ct := ""
			if hdr != nil {
				ct = hdr.Get("Content-Type")
			}
			results[i] = bucketResult{
				nodeID:      targetID,
				status:      code,
				contentType: ct,
				body:        respBody,
				err:         reqErr,
			}
		}(idx, nid, subBody)
	}
	wg.Wait()

	// Fail closed on explicit client/policy rejections (e.g. 400 invalid cascadeId, 401 unauthorized, 403 MGY_DISABLE_TURBO).
	for _, res := range results {
		if res.err == nil && (res.status == http.StatusBadRequest || res.status == http.StatusUnauthorized || res.status == http.StatusForbidden) {
			ct := res.contentType
			if strings.TrimSpace(ct) == "" {
				ct = "application/json; charset=utf-8"
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Content-Length", strconv.Itoa(len(res.body)))
			w.WriteHeader(res.status)
			_, _ = w.Write(res.body)
			return
		}
	}

	var successCount int
	var firstFailure *bucketResult
	partialNodes := append([]string(nil), unavailableOrder...)
	for i := range results {
		res := &results[i]
		if res.err == nil && res.status >= 200 && res.status < 300 {
			successCount++
			continue
		}
		if firstFailure == nil {
			firstFailure = res
		}
		partialNodes = append(partialNodes, res.nodeID)
		slog.Warn("[Hub] UpdateConversationAnnotations bucket failed",
			"node", res.nodeID, "status", res.status, "err", res.err)
	}
	if len(missingIDs) > 0 {
		partialNodes = append(partialNodes, "unknown")
		slog.Warn("[Hub] UpdateConversationAnnotations skipped unlocated cascades",
			"count", len(missingIDs))
	}

	if successCount == 0 {
		if firstFailure != nil {
			if firstFailure.err != nil {
				writeJSONError(w, http.StatusBadGateway, fmt.Sprintf("node %s unreachable: %v", firstFailure.nodeID, firstFailure.err))
				return
			}
			if len(firstFailure.body) > 0 {
				ct := firstFailure.contentType
				if strings.TrimSpace(ct) == "" {
					ct = "application/json; charset=utf-8"
				}
				w.Header().Set("Content-Type", ct)
				w.Header().Set("Content-Length", strconv.Itoa(len(firstFailure.body)))
				w.WriteHeader(firstFailure.status)
				_, _ = w.Write(firstFailure.body)
				return
			}
			writeJSONError(w, firstFailure.status, fmt.Sprintf("node %s returned HTTP %d", firstFailure.nodeID, firstFailure.status))
			return
		}
		writeJSONError(w, http.StatusBadGateway, "batch UpdateConversationAnnotations failed across all nodes")
		return
	}

	h.BumpEvents()
	if len(partialNodes) > 0 {
		w.Header().Set("X-Hub-Partial-Nodes", strings.Join(partialNodes, ","))
	}
	writeJSON(w, http.StatusOK, map[string]any{})
}
