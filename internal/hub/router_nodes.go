package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/notifier"
)

// =========================================================================
// Hub Cluster Status & Management Endpoints
// =========================================================================

// BuildStatusResponse builds the full HubStatusResponse snapshot.
func (h *Hub) BuildStatusResponse(includeSecrets bool) HubStatusResponse {
	localHealthy := h.localLSHealthy()
	nodes := h.allNodes()

	h.stateMu.RLock()
	states := make([]NodeStatus, 0, len(nodes)+1)
	onlineCount := 0
	if !h.opts.Headless {
		localStatus := NodeStatus{
			ID:        LocalNodeID,
			Name:      h.localNodeDisplayName(),
			OS:        runtime.GOOS,
			Local:     true,
			Enabled:   true,
			Online:    true,
			LSHealthy: localHealthy,
			LastSeen:  time.Now(),
		}
		states = append(states, localStatus)
		onlineCount++
	}
	for _, n := range nodes {
		st, ok := h.nodeStates[n.ID]
		if !ok {
			st = NodeStatus{
				ID:      n.ID,
				Name:    n.Name,
				BaseURL: n.BaseURL,
				OS:      n.OS,
				Version: n.Version,
				Static:  n.Static,
				Virtual: n.Virtual,
				Enabled: n.Enabled,
			}
			if n.Virtual {
				st.Online = true
				st.LastSeen = time.Now()
			}
		} else {
			st.Name = n.Name
			st.BaseURL = n.BaseURL
			st.Static = n.Static
			st.Virtual = n.Virtual
			st.Enabled = n.Enabled
		}
		if n.Virtual {
			if healthy, hasInsp := h.virtualNodeHealthy(n.ID); hasInsp {
				st.Online = true
				st.LSHealthy = healthy
			}
		}
		if st.Online {
			onlineCount++
		}
		states = append(states, st)
	}
	h.stateMu.RUnlock()

	disc := h.DiscoverableNodes()

	filter := h.store.ActiveFilter()
	if filter == "" {
		filter = "all"
	}

	resp := HubStatusResponse{
		Mode:            "hub",
		Headless:        h.opts.Headless,
		HubID:           h.hubID,
		HubName:         h.hubName,
		ActiveFilter:    filter,
		SecretSet:       h.store.Secret() != "",
		LocalOnline:     !h.opts.Headless,
		LocalLSHealthy:  localHealthy,
		OnlineNodeCount: onlineCount,
		TotalNodeCount:  len(states),
		Nodes:           states,
		Discovered:      disc,
		Timestamp:       time.Now(),
	}
	if includeSecrets {
		resp.JoinCode = h.store.JoinCode()
	}
	return resp
}

func (h *Hub) handleHubStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if r.URL.Query().Get("scan") == "1" {
		h.ScanLAN(r.Context(), 1200*time.Millisecond)
	}
	if r.URL.Query().Get("probe") == "1" {
		h.ProbeAllNodes(r.Context())
	}
	writeJSON(w, http.StatusOK, h.BuildStatusResponse(isLocalAdminCaller(r)))
}

func (h *Hub) handleHubNodes(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if r.URL.Query().Get("scan") == "1" {
			h.ScanLAN(r.Context(), 1200*time.Millisecond)
		}
		if r.URL.Query().Get("probe") == "1" {
			h.ProbeAllNodes(r.Context())
		}
		writeJSON(w, http.StatusOK, h.BuildStatusResponse(isLocalAdminCaller(r)))
		return

	case http.MethodPost:
		if h.opts.LocalDualMode {
			writeJSONError(w, http.StatusBadRequest, "hub mode is not enabled (local dual-upstream only)")
			return
		}
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		var req struct {
			ID      string `json:"id"`
			Name    string `json:"name"`
			BaseURL string `json:"base_url"`
			URL     string `json:"url"`
			Token   string `json:"token"`
			Enabled *bool  `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = strings.TrimSpace(req.URL)
		}
		// Allow approving a LAN-discovered node by ID without retyping URL.
		if baseURL == "" && req.ID != "" {
			h.discMu.RLock()
			if d, ok := h.discovered[req.ID]; ok {
				baseURL = d.BaseURL
				if req.Name == "" {
					req.Name = d.Name
				}
			}
			h.discMu.RUnlock()
		}
		if err := validateLANTargetURL(NormalizeBaseURL(baseURL)); err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if req.ID != "" && h.isVirtualNode(req.ID) {
			writeJSONError(w, http.StatusBadRequest, "node id conflicts with built-in virtual node")
			return
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		reqID := SanitizeNodeID(req.ID)
		if isReservedBuiltInNodeID(reqID) || h.isVirtualNode(reqID) {
			reqID = SanitizeNodeID(req.Name)
			if isReservedBuiltInNodeID(reqID) || h.isVirtualNode(reqID) {
				reqID = "node-" + randomHex(4)
			}
		}
		cfg, err := h.store.UpsertNode(NodeConfig{
			ID:      reqID,
			Name:    req.Name,
			BaseURL: baseURL,
			Token:   strings.TrimSpace(req.Token),
			Static:  true,
			Enabled: enabled,
		})
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if !cfg.Enabled {
			h.stopRemoteEventWatcher(cfg.ID)
			h.purgeNodeIndices(cfg.ID)
		}
		h.probeNodeAndRefresh(cfg)
		respNode := cfg
		respNode.Token = ""
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "ok",
			"node":   respNode,
		})
		return

	case http.MethodDelete:
		if !isLocalAdminCaller(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: local admin required")
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/gateway/hub/nodes/")
		id = strings.TrimSpace(id)
		if id == "" {
			id = strings.TrimSpace(r.URL.Query().Get("id"))
		}
		if id == "" {
			writeJSONError(w, http.StatusBadRequest, "node id is required")
			return
		}
		node, ok := h.store.GetNode(id)
		if !ok || (h.isVirtualNode(id) && !strings.EqualFold(node.ID, id)) {
			if h.isVirtualNode(id) {
				writeJSONError(w, http.StatusBadRequest, "cannot remove built-in virtual node")
				return
			}
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		canonicalID := node.ID
		if !h.store.RemoveNode(canonicalID) {
			writeJSONError(w, http.StatusNotFound, "node not found")
			return
		}
		h.stopRemoteEventWatcher(canonicalID)
		h.stateMu.Lock()
		delete(h.nodeStates, canonicalID)
		h.stateMu.Unlock()
		h.clearNodeLastGood(canonicalID)
		h.purgeNodeIndices(canonicalID)
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "removed": canonicalID})
		return

	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

func (h *Hub) handleHubFilter(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		f := h.store.ActiveFilter()
		if f == "" {
			f = "all"
		}
		writeJSON(w, http.StatusOK, map[string]string{"active_filter": f})
	case http.MethodPost:
		var req struct {
			NodeID string `json:"node_id"`
			Filter string `json:"filter"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json")
			return
		}
		target := strings.TrimSpace(req.NodeID)
		if target == "" {
			target = strings.TrimSpace(req.Filter)
		}
		// Resolve by node name or ID (if not all/local)
		if target != "" && !strings.EqualFold(target, "all") && !strings.EqualFold(target, LocalNodeID) && !strings.EqualFold(target, h.localNodeDisplayName()) {
			if n, ok := h.lookupNode(target); ok {
				target = n.ID
			} else {
				writeJSONError(w, http.StatusNotFound, fmt.Sprintf("unknown node: %s", target))
				return
			}
		} else if strings.EqualFold(target, h.localNodeDisplayName()) {
			target = LocalNodeID
		}
		saved := h.store.SetActiveFilter(target)
		if saved == "" {
			saved = "all"
		}
		h.BumpEvents()
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "active_filter": saved})
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}

// handleNodeRegister handles POST /api/v1/hub/register from LAN mgy nodes.
// Protected by constant-time cluster secret or interactive join code verification.
func (h *Hub) handleNodeRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isDirectLANOrLoopback(r) {
		writeJSONError(w, http.StatusForbidden, "forbidden: hub node registration is restricted to direct LAN callers")
		return
	}
	rateKey := auth.RateLimitKeyIP(auth.ExtractClientIP(r))
	if h.registerRL != nil && (!h.registerRL.Allow("hub_reg:"+rateKey, 20, time.Minute) || !h.registerRL.Allow("hub_reg:global", 60, time.Minute)) {
		writeJSONError(w, http.StatusTooManyRequests, "too many registration attempts")
		return
	}
	var req RegisterNodeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json")
		return
	}

	// Pre-registration Hub identity challenge: proves this Hub knows the cluster secret or active join code
	// without requiring the discovered node to disclose credentials first.
	if challengeNonce := strings.TrimSpace(req.HubChallengeNonce); challengeNonce != "" &&
		strings.TrimSpace(req.Secret) == "" && strings.TrimSpace(req.JoinCode) == "" {
		if len(challengeNonce) < 16 || len(challengeNonce) > 128 {
			writeJSONError(w, http.StatusBadRequest, "hub_challenge_nonce must be 16..128 characters")
			return
		}
		secProof, _ := h.store.ChallengeProofs(challengeNonce)
		writeJSON(w, http.StatusOK, RegisterNodeResponse{
			Status:         "challenge",
			HubID:          h.hubID,
			HubName:        h.hubName,
			HubProofSecret: secProof,
		})
		return
	}

	baseURL := NormalizeBaseURL(req.BaseURL)
	if baseURL == "" {
		if req.Port <= 0 || req.Port > 65535 {
			writeJSONError(w, http.StatusBadRequest, "base_url or valid port is required")
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil || host == "" {
			host = r.RemoteAddr
		}
		host = strings.Trim(strings.TrimSpace(host), "[]")
		if host == "::1" {
			host = "127.0.0.1"
		}
		baseURL = "http://" + net.JoinHostPort(host, strconv.Itoa(req.Port))
	}
	if err := validateLANTargetURL(baseURL); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	// Block non-loopback LAN callers from registering Hub-local loopback addresses (including
	// "localhost") or unverified mDNS *.local hostnames that could rebind to loopback/metadata/public IPs.
	if parsedBase, pErr := url.Parse(baseURL); pErr == nil && !auth.IsLoopbackAddr(r.RemoteAddr) {
		host := parsedBase.Hostname()
		if isLoopbackHost(host) {
			writeJSONError(w, http.StatusForbidden, "forbidden: non-loopback caller cannot register loopback base_url")
			return
		}
		if !auth.IsPrivateLANAddr(host) {
			writeJSONError(w, http.StatusForbidden, "forbidden: non-loopback caller must register a literal private LAN IP")
			return
		}
	}

	nodeID := SanitizeNodeID(req.NodeID)
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = nodeID
	}
	if isReservedBuiltInNodeID(nodeID) || h.isVirtualNode(nodeID) {
		nodeID = SanitizeNodeID(name)
	}
	if isReservedBuiltInNodeID(nodeID) || h.isVirtualNode(nodeID) {
		nodeID = "node-" + randomHex(4)
	}

	cfg, statusCode, err := h.store.RegisterNode(req.Secret, req.JoinCode, req.NodeToken, NodeConfig{
		ID:      nodeID,
		Name:    name,
		BaseURL: baseURL,
		OS:      strings.TrimSpace(req.OS),
		Version: strings.TrimSpace(req.Version),
		Static:  false,
		Enabled: true,
	})
	if err != nil {
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			slog.Warn("[Hub] Rejected node registration attempt", "remote", r.RemoteAddr, "node_id", nodeID, "name", req.Name, "status", statusCode, "err", err)
		}
		writeJSONError(w, statusCode, err.Error())
		return
	}

	slog.Info("[Hub] Registered LAN node", "node_id", cfg.ID, "name", cfg.Name, "url", cfg.BaseURL)
	go h.probeNodeAndRefresh(cfg)

	writeJSON(w, http.StatusOK, RegisterNodeResponse{
		Status:    "ok",
		HubID:     h.hubID,
		HubName:   h.hubName,
		NodeID:    cfg.ID,
		NodeName:  cfg.Name,
		NodeToken: cfg.Token,
	})
}

// handleInternalNodeEvent handles POST /api/v1/hub/internal/event pushed by registered remote nodes.
func (h *Hub) handleInternalNodeEvent(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	token := strings.TrimSpace(r.Header.Get(HeaderHubToken))
	if token == "" {
		if authHdr := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(authHdr), "bearer ") {
			token = strings.TrimSpace(authHdr[7:])
		}
	}
	node, ok := h.store.ValidateNodeToken(token)
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized node token")
		return
	}

	var ev NodeEventPayload
	if err := json.NewDecoder(io.LimitReader(r.Body, 2<<20)).Decode(&ev); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event json")
		return
	}

	if evNodeID := strings.TrimSpace(ev.NodeID); evNodeID != "" && !strings.EqualFold(evNodeID, node.ID) {
		slog.Warn("[Hub] Rejected internal node event with mismatched node_id",
			"token_node_id", node.ID, "payload_node_id", evNodeID)
		writeJSONError(w, http.StatusForbidden, "forbidden: event node_id does not match authenticated node token")
		return
	}

	// Guard cascade routing ownership before indexing or dispatching notifications.
	// If another active node owns any cascade referenced by this event, verify ownership
	// with the current owner and reject unauthorized takeover with 409 Conflict.
	claimEventCascade := func(rawCID string) bool {
		cid := strings.TrimSpace(rawCID)
		if cid == "" {
			return true
		}
		if existingOwner, hasOwner := h.lookupCascadeNode(cid); hasOwner && existingOwner != node.ID && h.isOwnerNodeActive(existingOwner) {
			if h.verifyCascadeStillOwnedBy(r.Context(), cid, existingOwner, local) {
				slog.Warn("[Hub] Rejected conflicting internal node event for cascade owned by another node",
					"cascade_id", cid, "existing_owner", existingOwner, "claimed_by", node.ID, "event_type", ev.Type)
				return false
			}
			h.reassignCascade(cid, node.ID)
			return true
		}
		return h.indexCascade(cid, node.ID)
	}
	if !claimEventCascade(ev.CascadeID) {
		writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
		return
	}
	if ev.Details != nil && strings.TrimSpace(ev.Details.CascadeID) != "" && strings.TrimSpace(ev.Details.CascadeID) != strings.TrimSpace(ev.CascadeID) {
		if !claimEventCascade(ev.Details.CascadeID) {
			writeJSONError(w, http.StatusConflict, "conflict: cascade is owned by another node")
			return
		}
	}

	h.dispatchNodeEvent(node, ev)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Hub) dispatchNodeEvent(node NodeConfig, ev NodeEventPayload) {
	nodeName := node.Name
	if strings.TrimSpace(ev.NodeName) != "" && nodeName == "" {
		nodeName = strings.TrimSpace(ev.NodeName)
	}

	if cid := strings.TrimSpace(ev.CascadeID); cid != "" {
		h.indexCascade(cid, node.ID)
	}

	switch ev.Type {
	case "list_changed":
		h.BumpEvents()

	case "push":
		h.BumpEvents()
		if h.opts.Notifier != nil {
			prefix := "[" + nodeName + "] "
			title := ev.Title
			body := ev.Body
			if !ev.Silent && nodeName != "" && !strings.HasPrefix(body, prefix) && !strings.HasPrefix(title, prefix) {
				body = prefix + body
			}
			var localizeFn func(lang string) (string, string)
			if len(ev.Localized) > 0 {
				locCopy := make(map[string][2]string, len(ev.Localized))
				for k, v := range ev.Localized {
					lt, lb := v[0], v[1]
					if !ev.Silent && nodeName != "" && !strings.HasPrefix(lb, prefix) && !strings.HasPrefix(lt, prefix) {
						lb = prefix + lb
					}
					locCopy[k] = [2]string{lt, lb}
				}
				localizeFn = func(lang string) (string, string) {
					resolved := i18n.ResolveLang(lang)
					if pair, ok := locCopy[resolved]; ok {
						return pair[0], pair[1]
					}
					if pair, ok := locCopy[i18n.LangEn]; ok {
						return pair[0], pair[1]
					}
					return title, body
				}
			}
			var (
				subtitle           string
				localizeSubtitleFn func(lang string) string
			)
			if !ev.Silent {
				subtitle = ev.Subtitle
				if len(ev.LocalizedSubtitles) > 0 {
					subCopy := make(map[string]string, len(ev.LocalizedSubtitles))
					for k, v := range ev.LocalizedSubtitles {
						if trimmed := strings.TrimSpace(v); trimmed != "" {
							subCopy[k] = trimmed
						}
					}
					if len(subCopy) > 0 {
						fallbackSub := subtitle
						localizeSubtitleFn = func(lang string) string {
							resolved := i18n.ResolveLang(lang)
							if sub, ok := subCopy[resolved]; ok && sub != "" {
								return sub
							}
							if sub, ok := subCopy[i18n.LangEn]; ok && sub != "" {
								return sub
							}
							return fallbackSub
						}
					}
				}
			}
			payload := notifier.PushPayload{
				Title:            title,
				Subtitle:         subtitle,
				Body:             body,
				URL:              ev.URL,
				Level:            ev.Level,
				Sound:            ev.Sound,
				Category:         ev.Category,
				CascadeID:        ev.CascadeID,
				GatewayName:      nodeName,
				Silent:           ev.Silent,
				Action:           ev.Action,
				SkipTargetHashes: notifier.SanitizeTargetHashes(ev.DeliveredTargetHashes),
				Meta:             ev.Meta.Clone(),
				Localize:         localizeFn,
				LocalizeSubtitle: localizeSubtitleFn,
			}
			go func() {
				if err := h.opts.Notifier.DispatchForwardedPush(context.Background(), payload); err != nil {
					slog.Warn("[Hub] Failed to dispatch forwarded push from node", "node", node.ID, "err", err)
				}
			}()
		}

	case "live_activity":
		if ev.Details != nil {
			if ev.Details.CascadeID != "" {
				h.indexCascade(ev.Details.CascadeID, node.ID)
			}
			if h.opts.Notifier != nil && h.opts.Notifier.LiveActivity() != nil {
				d := *ev.Details
				prefix := "[" + nodeName + "] "
				if nodeName != "" && d.Title != "" && !strings.HasPrefix(d.Title, prefix) {
					d.Title = prefix + d.Title
				}
				if ev.ExistingOnly {
					h.opts.Notifier.LiveActivity().EnqueueExistingLatest(&d)
				} else {
					h.opts.Notifier.LiveActivity().EnqueueLatest(&d)
				}
			}
		}

	case "live_activity_end":
		if h.opts.Notifier != nil && ev.CascadeID != "" {
			title := ev.Title
			prefix := "[" + nodeName + "] "
			if nodeName != "" && title != "" && !strings.HasPrefix(title, prefix) {
				title = prefix + title
			}
			if ev.Immediate {
				go h.opts.Notifier.EmitLiveEndImmediate(context.Background(), ev.CascadeID, title, ev.EndState, ev.TotalSteps)
			} else {
				go h.opts.Notifier.EmitLiveEnd(context.Background(), ev.CascadeID, title, ev.EndState, ev.TotalSteps)
			}
		}

	case "cascade_read":
		if h.opts.Notifier != nil && ev.CascadeID != "" {
			var readAt time.Time
			if ev.ReadAtUnixNano > 0 {
				readAt = time.Unix(0, ev.ReadAtUnixNano)
			}
			go h.opts.Notifier.OnCascadeRead(ev.CascadeID, readAt)
		}
	}
}
