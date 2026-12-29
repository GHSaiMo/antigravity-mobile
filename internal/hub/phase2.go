package hub

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/proxy"
)

const (
	nodeProjectIDPrefix = "mgy-node:"
	nodeURIQueryParam   = "mgy_node"
)

var brainCascadeRe = regexp.MustCompile(`(?i)(?:[/\\]brain[/\\]|/static/artifacts/)([a-zA-Z0-9][a-zA-Z0-9_-]{0,127})(?:[/\\]|$)`)

// EncodeNodeProjectID wraps a remote node's project ID so colliding IDs across nodes stay unique
// and carry lossless routing metadata.
func EncodeNodeProjectID(nodeID, origID string) string {
	nodeID = strings.TrimSpace(nodeID)
	origID = strings.TrimSpace(origID)
	if nodeID == "" || nodeID == LocalNodeID {
		return origID
	}
	return nodeProjectIDPrefix + nodeID + ":" + origID
}

// DecodeNodeProjectID extracts (nodeID, origID, ok) from an encoded Hub project ID.
func DecodeNodeProjectID(raw string) (string, string, bool) {
	if !strings.HasPrefix(raw, nodeProjectIDPrefix) {
		return "", raw, false
	}
	rest := strings.TrimPrefix(raw, nodeProjectIDPrefix)
	idx := strings.Index(rest, ":")
	if idx <= 0 {
		return "", raw, false
	}
	return rest[:idx], rest[idx+1:], true
}

// AppendNodeHintToURI attaches ?mgy_node=<nodeID> onto a workspace/file URI without mutating its path.
func AppendNodeHintToURI(rawURI, nodeID string) string {
	rawURI = strings.TrimSpace(rawURI)
	nodeID = strings.TrimSpace(nodeID)
	if rawURI == "" || nodeID == "" || nodeID == LocalNodeID {
		return rawURI
	}
	u, err := url.Parse(rawURI)
	if err != nil {
		return rawURI
	}
	q := u.Query()
	q.Set(nodeURIQueryParam, nodeID)
	u.RawQuery = q.Encode()
	return u.String()
}

// StripNodeHintFromURI extracts and strips ?mgy_node=<nodeID> from a URI.
func StripNodeHintFromURI(rawURI string) (cleanURI string, nodeID string, found bool) {
	rawURI = strings.TrimSpace(rawURI)
	if rawURI == "" || !strings.Contains(rawURI, nodeURIQueryParam) {
		return rawURI, "", false
	}
	u, err := url.Parse(rawURI)
	if err != nil {
		return rawURI, "", false
	}
	q := u.Query()
	nid := strings.TrimSpace(q.Get(nodeURIQueryParam))
	if nid == "" {
		return rawURI, "", false
	}
	q.Del(nodeURIQueryParam)
	u.RawQuery = q.Encode()
	return u.String(), nid, true
}

func normalizeWorkspaceKey(raw string) string {
	s, _, _ := StripNodeHintFromURI(raw)
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(strings.ToLower(s), "file://") {
		if u, err := url.Parse(s); err == nil && u.Path != "" {
			s = u.Path
		}
	}
	s = strings.ReplaceAll(s, "\\", "/")
	s = strings.TrimRight(s, "/")
	return s
}

// =========================================================================
// Phase 2A: Cross-Node Projects & New Conversation Creation
// =========================================================================

func (h *Hub) handleAggregatedProjects(w http.ResponseWriter, r *http.Request, local http.Handler) {
	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()

	type projResult struct {
		nodeID   string
		nodeName string
		items    []proxy.ProjectItem
	}
	var results []projResult
	var mu sync.Mutex
	var wg sync.WaitGroup

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code != http.StatusOK {
				return
			}
			var items []proxy.ProjectItem
			if json.Unmarshal(rec.Body.Bytes(), &items) == nil {
				mu.Lock()
				results = append(results, projResult{
					nodeID:   LocalNodeID,
					nodeName: h.localNodeDisplayName(),
					items:    items,
				})
				mu.Unlock()
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, body, err := h.doNodeRequest(ctx, h.listClient, node, http.MethodGet, "/gateway/projects", "", nil, "")
			if err != nil || code != http.StatusOK {
				return
			}
			var items []proxy.ProjectItem
			if json.Unmarshal(body, &items) == nil {
				mu.Lock()
				results = append(results, projResult{
					nodeID:   node.ID,
					nodeName: node.Name,
					items:    items,
				})
				mu.Unlock()
			}
		}(n)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	merged := make([]proxy.ProjectItem, 0, 32)
	for _, res := range results {
		for _, item := range res.items {
			if item.URI != "" {
				h.indexWorkspace(item.URI, res.nodeID)
			} else if item.Path != "" {
				h.indexWorkspace(item.Path, res.nodeID)
			}
			if item.ID != "" {
				h.indexProjectID(item.ID, res.nodeID)
			}

			if h.shouldPrefixNode(res.nodeID) {
				prefix := "[" + res.nodeName + "] "
				if !strings.HasPrefix(item.Name, prefix) {
					item.Name = prefix + item.Name
				}
				if item.Alias != "" && !strings.HasPrefix(item.Alias, prefix) {
					item.Alias = prefix + item.Alias
				}
			}
			if res.nodeID != LocalNodeID {
				item.URI = AppendNodeHintToURI(item.URI, res.nodeID)
				item.ID = EncodeNodeProjectID(res.nodeID, item.ID)
			}
			merged = append(merged, item)
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		ti, tj := merged[i].LastActive, merged[j].LastActive
		if ti != nil && tj != nil && !ti.Equal(*tj) {
			return ti.After(*tj)
		}
		if ti != nil && tj == nil {
			return true
		}
		if ti == nil && tj != nil {
			return false
		}
		if merged[i].SessionCount != merged[j].SessionCount {
			return merged[i].SessionCount > merged[j].SessionCount
		}
		return merged[i].Name < merged[j].Name
	})

	writeJSON(w, http.StatusOK, merged)
}

func (h *Hub) handleAggregatedReadProjects(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, ok := readHubBodyWithLimit(w, r, 256*1024, "failed to read request body")
	if !ok {
		return
	}
	if len(bytes.TrimSpace(bodyBytes)) == 0 {
		bodyBytes = []byte("{}")
	}

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()

	type rawReadProjectsResult struct {
		nodeID   string
		nodeName string
		projects []map[string]any
	}
	var results []rawReadProjectsResult
	var mu sync.Mutex
	var wg sync.WaitGroup

	collectRaw := func(nodeID, nodeName string, raw []byte) {
		var env struct {
			Projects []map[string]any `json:"projects"`
		}
		if json.Unmarshal(raw, &env) != nil || len(env.Projects) == 0 {
			return
		}
		mu.Lock()
		results = append(results, rawReadProjectsResult{
			nodeID:   nodeID,
			nodeName: nodeName,
			projects: env.Projects,
		})
		mu.Unlock()
	}

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code == http.StatusOK {
				collectRaw(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/ReadProjects",
				"", bodyBytes, "application/json",
			)
			if reqErr == nil && code == http.StatusOK {
				collectRaw(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	sort.Slice(results, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(results[i].nodeID), h.aggregationNodeRank(results[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return results[i].nodeID < results[j].nodeID
	})

	allProjects := make([]map[string]any, 0)
	for _, res := range results {
		prefixThisNode := h.shouldPrefixNode(res.nodeID)
		for _, prj := range res.projects {
			if prj == nil {
				continue
			}
			if pid, _ := prj["projectId"].(string); pid != "" {
				h.indexProjectID(pid, res.nodeID)
				if res.nodeID != LocalNodeID {
					prj["projectId"] = EncodeNodeProjectID(res.nodeID, pid)
				}
			}
			if uris, ok := prj["workspaceUris"].([]any); ok {
				for idx, u := range uris {
					if us, _ := u.(string); us != "" {
						h.indexWorkspace(us, res.nodeID)
						if res.nodeID != LocalNodeID {
							uris[idx] = AppendNodeHintToURI(us, res.nodeID)
						}
					}
				}
			}
			if prefixThisNode {
				if name, _ := prj["name"].(string); name != "" {
					prefix := "[" + res.nodeName + "] "
					if !strings.HasPrefix(name, prefix) {
						prj["name"] = prefix + name
					}
				}
			}
			allProjects = append(allProjects, prj)
		}
	}
	respBytes, _ := json.Marshal(map[string]any{"projects": allProjects})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

// handleWorkspaceOrCreationRoute handles StartCascade, /gateway/cascade/new, /gateway/worktree/*,
// /gateway/git/*, /gateway/projects/alias|trust, and /gateway/search/code|files.
// It resolves the target node from encoded projectId / ?mgy_node= URI hints / cascadeId / workspaceIndex,
// strips Hub-internal markers before forwarding, and indexes newly created cascadeIds immediately.
func (h *Hub) handleWorkspaceOrCreationRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
	var bodyBytes []byte
	var rawMap map[string]any
	if r.Body != nil && (r.Method == http.MethodPost || r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		var ok bool
		bodyBytes, ok = readHubBodyWithLimit(w, r, 5<<20, "failed to read request body")
		if !ok {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			_ = json.Unmarshal(bodyBytes, &rawMap)
		}
	}

	targetNodeID := ""
	modifiedBody := false

	// 1. Explicit query parameter (?node= / ?mgy_node=)
	if explicit := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam)); explicit != "" {
		targetNodeID = explicit
	}

	// 2. Query parameters cascadeId / projectId / workspace / uri
	q := r.URL.Query()
	queryModified := false
	if pid := strings.TrimSpace(q.Get("projectId")); pid != "" {
		if nid, orig, ok := DecodeNodeProjectID(pid); ok {
			if targetNodeID == "" {
				targetNodeID = nid
			}
			q.Set("projectId", orig)
			queryModified = true
		} else if targetNodeID == "" {
			if nid, ok := h.lookupProjectIDNode(pid); ok {
				targetNodeID = nid
			}
		}
	}
	for _, key := range []string{"workspaceUri", "workspacePath", "workspace", "uri", "repoUri", "path"} {
		if rawVal := strings.TrimSpace(q.Get(key)); rawVal != "" {
			if strings.HasPrefix(rawVal, "project:") {
				innerPID := strings.TrimSpace(strings.TrimPrefix(rawVal, "project:"))
				if nid, orig, ok := DecodeNodeProjectID(innerPID); ok {
					if targetNodeID == "" {
						targetNodeID = nid
					}
					q.Set(key, "project:"+orig)
					queryModified = true
					continue
				} else if targetNodeID == "" && innerPID != "" {
					if nid, ok := h.lookupProjectIDNode(innerPID); ok {
						targetNodeID = nid
					}
				}
			}
			if clean, nid, ok := StripNodeHintFromURI(rawVal); ok {
				if targetNodeID == "" {
					targetNodeID = nid
				}
				q.Set(key, clean)
				queryModified = true
			} else if targetNodeID == "" {
				if nid, ok := h.lookupUniqueWorkspaceNode(rawVal); ok {
					targetNodeID = nid
				}
			}
		}
	}
	if targetNodeID == "" {
		if cid := extractCascadeIDFromQuery(q); cid != "" {
			if nid, ok := h.lookupCascadeNode(cid); ok {
				targetNodeID = nid
			}
		}
	}

	// 3. JSON body fields (explicit nodeId, encoded projectId, URI hints, cascadeId, workspaceIndex)
	if rawMap != nil {
		if explicit, _ := rawMap["nodeId"].(string); explicit != "" && targetNodeID == "" {
			targetNodeID = strings.TrimSpace(explicit)
			delete(rawMap, "nodeId")
			modifiedBody = true
		}
		if pid, _ := rawMap["projectId"].(string); pid != "" {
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
		for _, field := range []string{"workspaceUri", "repoUri", "worktreeDirUri", "targetWorkspaceUri", "workspacePath", "path"} {
			if rawVal, ok := rawMap[field].(string); ok && strings.TrimSpace(rawVal) != "" {
				trimmedVal := strings.TrimSpace(rawVal)
				if strings.HasPrefix(trimmedVal, "project:") {
					innerPID := strings.TrimSpace(strings.TrimPrefix(trimmedVal, "project:"))
					if nid, orig, ok := DecodeNodeProjectID(innerPID); ok {
						if targetNodeID == "" {
							targetNodeID = nid
						}
						rawMap[field] = "project:" + orig
						modifiedBody = true
						continue
					} else if targetNodeID == "" && innerPID != "" {
						if nid, ok := h.lookupProjectIDNode(innerPID); ok {
							targetNodeID = nid
						}
					}
				}
				if clean, nid, ok := StripNodeHintFromURI(rawVal); ok {
					if targetNodeID == "" {
						targetNodeID = nid
					}
					rawMap[field] = clean
					modifiedBody = true
				} else if targetNodeID == "" {
					if nid, ok := h.lookupUniqueWorkspaceNode(rawVal); ok {
						targetNodeID = nid
					}
				}
			}
		}
		if uris, ok := rawMap["workspaceUris"].([]any); ok {
			for i, u := range uris {
				if us, ok := u.(string); ok && strings.TrimSpace(us) != "" {
					if clean, nid, ok := StripNodeHintFromURI(us); ok {
						if targetNodeID == "" {
							targetNodeID = nid
						}
						uris[i] = clean
						modifiedBody = true
					} else if targetNodeID == "" {
						if nid, ok := h.lookupUniqueWorkspaceNode(us); ok {
							targetNodeID = nid
						}
					}
				}
			}
		}
		if targetNodeID == "" {
			if cid := extractCascadeIDFromMap(rawMap); cid != "" {
				if nid, ok := h.lookupCascadeNode(cid); ok {
					targetNodeID = nid
				}
			}
		}
	}

	if modifiedBody && rawMap != nil {
		if patched, err := json.Marshal(rawMap); err == nil {
			bodyBytes = patched
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			r.ContentLength = int64(len(bodyBytes))
		}
	}

	var overrideQuery *string
	if queryModified {
		q.Del("node")
		q.Del(nodeURIQueryParam)
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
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
			n, ok := h.lookupNode(targetNodeID)
			if !ok || !n.Enabled {
				writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
				return
			}
			remoteNode = n
			useRemote = true
		}
	} else {
		// Pure chat or unscoped workspace call -> active filtered node or local/default remote node.
		remoteNode, useRemote = h.pickDefaultTarget()
	}

	isCreation := r.URL.Path == "/gateway/cascade/new" ||
		isRPCMethod(r.URL.Path, "StartCascade") ||
		r.URL.Path == "/gateway/worktree/create"

	if !useRemote {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
			return
		}
		if isCreation {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code >= 200 && rec.Code < 300 {
				if cid := extractNewCascadeIDFromResponse(rec.Body.Bytes()); cid != "" {
					h.indexCascade(cid, LocalNodeID)
				}
				h.BumpEvents()
			}
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	var hooks *forwardHooks
	if isCreation {
		hooks = &forwardHooks{
			inspectBody: func(statusCode int, respBody []byte) {
				if statusCode >= 200 && statusCode < 300 {
					if cid := extractNewCascadeIDFromResponse(respBody); cid != "" {
						h.indexCascade(cid, remoteNode.ID)
					}
					h.BumpEvents()
				}
			},
		}
	}
	h.forwardHTTPToNode(w, r, remoteNode, "", overrideQuery, bodyBytes, hooks)
}

// =========================================================================
// Phase 2B: Cross-Node Attachment Upload & Lazy Replication
// =========================================================================

func (h *Hub) handleHubAttachmentUpload(w http.ResponseWriter, r *http.Request, local http.Handler) {
	// If the caller explicitly hints a remote node or known remote cascadeId, stream directly to that node!
	targetNodeID := firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam))
	if targetNodeID == "" {
		if cid := extractCascadeIDFromQuery(r.URL.Query()); cid != "" {
			if nid, ok := h.lookupCascadeNode(cid); ok {
				targetNodeID = nid
			}
		}
	}
	if targetNodeID != "" && !strings.EqualFold(targetNodeID, LocalNodeID) {
		if node, ok := h.lookupNode(targetNodeID); ok && node.Enabled {
			h.forwardHTTPToNode(w, r, node, "", nil, nil, &forwardHooks{
				inspectBody: func(statusCode int, respBody []byte) {
					if statusCode >= 200 && statusCode < 300 {
						var att proxy.Attachment
						if json.Unmarshal(respBody, &att) == nil && att.ID != "" {
							h.indexMu.Lock()
							h.recordAttachmentLocked(att.ID, proxy.Attachment{}, node.ID, att)
							h.indexMu.Unlock()
						}
					}
				},
			})
			return
		}
	}

	// Default path: stage attachment in Hub's local inbox (works even in headless mode without local LS!)
	// and index its local path so SendUserCascadeMessage can lazily replicate it to whichever remote node
	// ultimately owns the target conversation.
	if local == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local attachment handler unavailable")
		return
	}
	rec := httptest.NewRecorder()
	local.ServeHTTP(rec, cloneLocalRequest(r, nil))
	respBytes := rec.Body.Bytes()
	if rec.Code >= 200 && rec.Code < 300 {
		var att proxy.Attachment
		if json.Unmarshal(respBytes, &att) == nil && att.ID != "" {
			h.indexMu.Lock()
			h.recordAttachmentLocked(att.ID, att, "", proxy.Attachment{})
			h.indexMu.Unlock()
		}
	}
	copyResponseHeaders(w.Header(), rec.Header(), true)
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(rec.Code)
	_, _ = w.Write(respBytes)
}

// replicateAttachmentsForRemoteNode ensures any attachment IDs referenced by a SendUserCascadeMessage
// (or /gateway/btw/start) payload exist on the target remote node, uploading missing files from Hub's
// local inbox and rewriting any embedded Hub disk paths to the remote node's disk paths.
func (h *Hub) replicateAttachmentsForRemoteNode(ctx context.Context, node NodeConfig, rawMap map[string]any) ([]byte, bool, error) {
	ids := collectAttachmentIDsFromMessageMap(rawMap)
	if len(ids) == 0 {
		return nil, false, nil
	}

	pathReplacements := make(map[string]string)
	for _, id := range ids {
		localAtt, remoteAtt, alreadyOnNode := h.lookupAttachmentState(id, node.ID)
		if alreadyOnNode {
			if localAtt.Path != "" && remoteAtt.Path != "" && localAtt.Path != remoteAtt.Path {
				pathReplacements[localAtt.Path] = remoteAtt.Path
			}
			continue
		}

		// Locate attachment file on Hub disk (from memory index or inbox scan).
		if localAtt.Path == "" {
			if found, ok := proxy.FindAttachmentByID(id); ok {
				localAtt = found
			} else {
				// Attachment may have been uploaded directly to the remote node previously; let remote resolve it.
				continue
			}
		}

		uploaded, err := h.uploadFileToRemoteNode(ctx, node, localAtt)
		if err != nil {
			return nil, false, err
		}
		h.recordReplicatedAttachment(id, localAtt, node.ID, uploaded)
		if localAtt.Path != "" && uploaded.Path != "" && localAtt.Path != uploaded.Path {
			pathReplacements[localAtt.Path] = uploaded.Path
		}
	}

	if len(pathReplacements) == 0 {
		return nil, false, nil
	}

	rewriteStrings := func(s string) (string, bool) {
		orig := s
		for oldPath, newPath := range pathReplacements {
			if strings.Contains(s, oldPath) {
				s = strings.ReplaceAll(s, oldPath, newPath)
			}
		}
		return s, s != orig
	}

	changed := false
	for _, field := range []string{"text", "question", "message", "quote"} {
		if t, ok := rawMap[field].(string); ok {
			if nt, mod := rewriteStrings(t); mod {
				rawMap[field] = nt
				changed = true
			}
		}
	}
	if items, ok := rawMap["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					if nt, mod := rewriteStrings(t); mod {
						m["text"] = nt
						changed = true
					}
				}
			}
		}
	}
	if !changed {
		return nil, false, nil
	}
	out, err := json.Marshal(rawMap)
	if err != nil {
		return nil, false, err
	}
	return out, true, nil
}

func collectAttachmentIDsFromMessageMap(rawMap map[string]any) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			return
		}
		seen[id] = true
		out = append(out, id)
	}

	if raw, ok := rawMap["attachments"].([]any); ok {
		for _, item := range raw {
			switch v := item.(type) {
			case string:
				add(v)
			case map[string]any:
				if id, ok := v["id"].(string); ok {
					add(id)
				}
			}
		}
	}
	if rawMediaIDs, ok := rawMap["mediaAttachmentIds"].([]any); ok {
		for _, item := range rawMediaIDs {
			switch v := item.(type) {
			case string:
				add(v)
			case map[string]any:
				if id, ok := v["id"].(string); ok {
					add(id)
				} else if id, ok := v["attachmentId"].(string); ok {
					add(id)
				}
			}
		}
	}
	if rawMedia, ok := rawMap["media"].([]any); ok {
		for _, item := range rawMedia {
			if m, ok := item.(map[string]any); ok {
				if id, ok := m["attachmentId"].(string); ok {
					add(id)
				}
			}
		}
	}
	for _, field := range []string{"text", "question", "message", "quote"} {
		if t, ok := rawMap[field].(string); ok {
			for _, id := range proxy.ExtractAttachmentIDsFromText(t) {
				add(id)
			}
		}
	}
	if items, ok := rawMap["items"].([]any); ok {
		for _, it := range items {
			if m, ok := it.(map[string]any); ok {
				if t, ok := m["text"].(string); ok {
					for _, id := range proxy.ExtractAttachmentIDsFromText(t) {
						add(id)
					}
				}
			}
		}
	}
	return out
}

func (h *Hub) lookupAttachmentState(id, nodeID string) (localAtt proxy.Attachment, remoteAtt proxy.Attachment, alreadyOnNode bool) {
	h.indexMu.RLock()
	defer h.indexMu.RUnlock()
	entry := h.attachments[id]
	if entry == nil {
		return proxy.Attachment{}, proxy.Attachment{}, false
	}
	localAtt = entry.local
	if r, ok := entry.replicated[nodeID]; ok {
		return localAtt, r, true
	}
	return localAtt, proxy.Attachment{}, false
}

func (h *Hub) recordReplicatedAttachment(id string, localAtt proxy.Attachment, nodeID string, remoteAtt proxy.Attachment) {
	h.indexMu.Lock()
	defer h.indexMu.Unlock()
	h.recordAttachmentLocked(id, localAtt, nodeID, remoteAtt)
}

func (h *Hub) uploadFileToRemoteNode(ctx context.Context, node NodeConfig, localAtt proxy.Attachment) (proxy.Attachment, error) {
	f, err := os.Open(localAtt.Path)
	if err != nil {
		return proxy.Attachment{}, fmt.Errorf("open hub attachment %s: %w", localAtt.ID, err)
	}
	defer f.Close()

	name := localAtt.Name
	if name == "" {
		name = filepath.Base(localAtt.Path)
	}
	targetURL, err := buildNodeURL(node.BaseURL, "/api/v1/attachments", "")
	if err != nil {
		return proxy.Attachment{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, f)
	if err != nil {
		return proxy.Attachment{}, err
	}
	h.applyNodeHeaders(req.Header, nil, node)
	req.Header.Set("X-File-Name", url.PathEscape(name))
	if localAtt.Mime != "" {
		req.Header.Set("Content-Type", localAtt.Mime)
	} else {
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	if st, err := f.Stat(); err == nil {
		req.ContentLength = st.Size()
	}

	resp, err := h.streamClient.Do(req)
	if err != nil {
		return proxy.Attachment{}, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return proxy.Attachment{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return proxy.Attachment{}, fmt.Errorf("remote attachment upload HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var uploaded proxy.Attachment
	if err := json.Unmarshal(respBody, &uploaded); err != nil {
		return proxy.Attachment{}, fmt.Errorf("decode remote attachment response: %w", err)
	}
	return uploaded, nil
}

// =========================================================================
// Phase 2C: Cross-Node File & Artifact Reading
// =========================================================================

func stripCascadeIDFromQuery(q url.Values) string {
	cloned := make(url.Values, len(q))
	for k, vals := range q {
		if strings.EqualFold(k, "cascade_id") || strings.EqualFold(k, "cascadeId") {
			continue
		}
		cp := make([]string, len(vals))
		copy(cp, vals)
		cloned[k] = cp
	}
	return cloned.Encode()
}

func (h *Hub) handleCrossNodeFile(w http.ResponseWriter, r *http.Request, local http.Handler) {
	startedAt := time.Now()
	q := r.URL.Query()
	queryModified := false

	targetNodeID := firstNonEmpty(q.Get("node"), q.Get(nodeURIQueryParam))
	if targetNodeID != "" {
		q.Del("node")
		q.Del(nodeURIQueryParam)
		queryModified = true
	}

	rawURI := strings.TrimSpace(q.Get("uri"))
	if rawURI != "" {
		if clean, nid, ok := StripNodeHintFromURI(rawURI); ok {
			if targetNodeID == "" {
				targetNodeID = nid
			}
			rawURI = clean
			q.Set("uri", clean)
			queryModified = true
		}
	}

	// Priority 2: File URI's own /brain/<cascadeId>/ or /static/artifacts/<cascadeId>/ owner
	// MUST take precedence over the caller's active conversation cascade_id query param so
	// cross-session links (e.g. clicking Node B's brain image from a chat on Node A) route to
	// the file's actual owning node.
	if targetNodeID == "" {
		candidates := make([]string, 0, 3)
		if rawURI != "" {
			candidates = append(candidates, rawURI)
			if unescaped, err := url.PathUnescape(rawURI); err == nil && unescaped != rawURI {
				candidates = append(candidates, unescaped)
			}
		}
		candidates = append(candidates, r.URL.Path)
		for _, candidate := range candidates {
			matches := brainCascadeRe.FindAllStringSubmatch(candidate, -1)
			for _, m := range matches {
				if len(m) >= 2 {
					if nid, ok := h.lookupCascadeNode(m[1]); ok {
						targetNodeID = nid
						if curCID := extractCascadeIDFromQuery(q); curCID != "" && !strings.EqualFold(curCID, m[1]) {
							q.Del("cascadeId")
							q.Set("cascade_id", m[1])
							queryModified = true
						}
						break
					}
				}
			}
			if targetNodeID != "" {
				break
			}
		}
	}

	// Priority 3: File URI's unique workspace owner (e.g. file:///D:/RepoOnNode2/img.png)
	// also takes precedence over the caller's active session cascade_id.
	if targetNodeID == "" && rawURI != "" {
		if nid, ok := h.lookupUniqueWorkspaceNode(rawURI); ok {
			targetNodeID = nid
			if curCID := extractCascadeIDFromQuery(q); curCID != "" {
				if cidNode, ok := h.lookupCascadeNode(curCID); ok && !strings.EqualFold(cidNode, nid) {
					q.Del("cascade_id")
					q.Del("cascadeId")
					queryModified = true
				}
			}
		}
	}

	// Priority 4 (weak hint): caller's active session cascade_id. Used as primary preference,
	// with safe 404 fallback to other online nodes if the requested file belongs to another node.
	weakCascadeNodeID := ""
	if targetNodeID == "" {
		if cid := extractCascadeIDFromQuery(q); cid != "" {
			if nid, ok := h.lookupCascadeNode(cid); ok {
				weakCascadeNodeID = nid
			}
		}
	}

	var overrideQuery *string
	if queryModified {
		enc := q.Encode()
		overrideQuery = &enc
		r.URL.RawQuery = enc
	}

	// Strong target (explicit ?node= / ?mgy_node= or URI-owned brain/workspace): fail closed if unavailable.
	if targetNodeID != "" && !strings.EqualFold(targetNodeID, LocalNodeID) {
		node, ok := h.lookupNode(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "", overrideQuery, nil, nil)
		if elapsed := time.Since(startedAt); elapsed >= 2*time.Second {
			slog.Warn("[Hub][Files] slow remote file forward", "path", r.URL.Path, "node", node.ID, "ms", elapsed.Milliseconds())
		}
		return
	}

	if strings.EqualFold(targetNodeID, LocalNodeID) {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable on headless hub")
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	remoteNodes := h.filteredRemoteNodes()

	// Helper to probe a list of remote nodes in parallel and serve the first 200/206 match.
	probeRemoteNodes := func(nodes []NodeConfig, probeRawQuery string) bool {
		if len(nodes) == 0 {
			return false
		}
		probeCtx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
		defer cancel()

		type fileProbeHit struct {
			node        NodeConfig
			probeMethod string
			code        int
			header      http.Header
			body        []byte
		}
		hitCh := make(chan fileProbeHit, len(nodes))
		var wg sync.WaitGroup
		for _, n := range nodes {
			wg.Add(1)
			go func(node NodeConfig) {
				defer wg.Done()
				probeMethod := http.MethodGet
				if r.URL.Path == "/api/v1/files/raw" || r.Method == http.MethodHead {
					probeMethod = http.MethodHead
				}
				cleanQuery, qErr := sanitizeNodeQuery(probeRawQuery)
				if qErr != nil {
					return
				}
				code, hdr, body, err := h.doNodeRequest(probeCtx, h.listClient, node, probeMethod, r.URL.Path, cleanQuery, nil, "")
				if err == nil && (code == http.StatusOK || code == http.StatusPartialContent) {
					select {
					case hitCh <- fileProbeHit{
						node:        node,
						probeMethod: probeMethod,
						code:        code,
						header:      hdr,
						body:        body,
					}:
						cancel()
					default:
					}
				}
			}(n)
		}
		go func() {
			wg.Wait()
			close(hitCh)
		}()

		hit, ok := <-hitCh
		if !ok {
			return false
		}

		// Reuse the winning GET probe response directly when it fits cleanly within the 32 MiB
		// read limit and the client did not send Range or conditional validation headers, avoiding
		// downloading the exact same remote file twice.
		canReuseProbeBody := hit.probeMethod == http.MethodGet &&
			r.Method == http.MethodGet &&
			r.Header.Get("Range") == "" &&
			r.Header.Get("If-None-Match") == "" &&
			r.Header.Get("If-Modified-Since") == "" &&
			len(hit.body) < 32<<20
		if canReuseProbeBody {
			copyRemoteResponseHeaders(w.Header(), hit.header, r.URL.Path, true)
			w.Header().Set("Content-Length", strconv.Itoa(len(hit.body)))
			w.WriteHeader(hit.code)
			_, _ = w.Write(hit.body)
		} else {
			fwdQuery := overrideQuery
			if probeRawQuery != r.URL.RawQuery {
				pq := probeRawQuery
				fwdQuery = &pq
			}
			h.forwardHTTPToNode(w, r, hit.node, "", fwdQuery, nil, nil)
		}
		if elapsed := time.Since(startedAt); elapsed >= 2*time.Second {
			slog.Warn("[Hub][Files] slow probed remote file forward", "path", r.URL.Path, "node", hit.node.ID, "ms", elapsed.Milliseconds())
		}
		return true
	}

	// Helper to try serving from local handler without failing the request on 404.
	tryLocal := func(reqToUse *http.Request) (handled bool, recorded404 *httptest.ResponseRecorder) {
		if h.opts.Headless || local == nil {
			return false, nil
		}
		if reqToUse.URL.Path == "/api/v1/files/raw" {
			// Fast path: avoid buffering large raw files when present locally.
			if localPath, err := proxy.ResolveLocalFilePath(rawURI, reqToUse.URL.Query().Get("cascade_id")); err == nil {
				if st, sErr := os.Stat(localPath); sErr == nil && st.Mode().IsRegular() {
					local.ServeHTTP(w, reqToUse)
					return true, nil
				}
			}
			headReq := cloneLocalRequest(reqToUse, nil)
			headReq.Method = http.MethodHead
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, headReq)
			if rec.Code != http.StatusNotFound {
				local.ServeHTTP(w, reqToUse)
				return true, nil
			}
			return false, rec
		}
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(reqToUse, nil))
		if rec.Code == http.StatusNotModified {
			copyResponseHeaders(w.Header(), rec.Header(), false)
			w.WriteHeader(rec.Code)
			return true, nil
		}
		if rec.Code != http.StatusNotFound {
			copyResponseHeaders(w.Header(), rec.Header(), true)
			w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return true, nil
		}
		return false, rec
	}

	// Weak target from query cascade_id: prefer the conversation's node first, but if that node
	// reports 404 (file not found — NEVER 403/5xx), fall back to other online nodes without the
	// caller's mismatched cascade_id so cross-session/cross-node absolute paths still resolve.
	if weakCascadeNodeID != "" {
		fallbackQuery := stripCascadeIDFromQuery(q)
		if strings.EqualFold(weakCascadeNodeID, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable on headless hub")
				return
			}
			if len(remoteNodes) == 0 {
				local.ServeHTTP(w, r)
				return
			}
			if handled, rec404 := tryLocal(r); handled {
				return
			} else if probeRemoteNodes(remoteNodes, fallbackQuery) {
				return
			} else if rec404 != nil && r.URL.Path != "/api/v1/files/raw" {
				copyResponseHeaders(w.Header(), rec404.Header(), true)
				w.Header().Set("Content-Length", strconv.Itoa(rec404.Body.Len()))
				w.WriteHeader(rec404.Code)
				_, _ = w.Write(rec404.Body.Bytes())
				return
			}
			local.ServeHTTP(w, r)
			return
		}

		primaryNode, ok := h.lookupNode(weakCascadeNodeID)
		if !ok || !primaryNode.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", weakCascadeNodeID))
			return
		}
		otherRemotes := make([]NodeConfig, 0, len(remoteNodes))
		for _, n := range remoteNodes {
			if !strings.EqualFold(n.ID, primaryNode.ID) {
				otherRemotes = append(otherRemotes, n)
			}
		}
		canTryLocal := !h.opts.Headless && local != nil
		if !canTryLocal && len(otherRemotes) == 0 {
			h.forwardHTTPToNode(w, r, primaryNode, "", overrideQuery, nil, nil)
			if elapsed := time.Since(startedAt); elapsed >= 2*time.Second {
				slog.Warn("[Hub][Files] slow remote file forward", "path", r.URL.Path, "node", primaryNode.ID, "ms", elapsed.Milliseconds())
			}
			return
		}

		probeCtx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
		probeMethod := http.MethodGet
		if r.URL.Path == "/api/v1/files/raw" || r.Method == http.MethodHead {
			probeMethod = http.MethodHead
		}
		cleanQuery, qErr := sanitizeNodeQuery(r.URL.RawQuery)
		var (
			pCode int
			pHdr  http.Header
			pBody []byte
			pErr  error
		)
		if qErr == nil {
			pCode, pHdr, pBody, pErr = h.doNodeRequest(probeCtx, h.listClient, primaryNode, probeMethod, r.URL.Path, cleanQuery, nil, "")
		} else {
			pErr = qErr
		}
		cancel()

		if pErr == nil && pCode == http.StatusNotFound {
			if canTryLocal {
				localFallbackReq := cloneLocalRequest(r, nil)
				localFallbackReq.URL.RawQuery = fallbackQuery
				if handled, _ := tryLocal(localFallbackReq); handled {
					return
				}
			}
			if probeRemoteNodes(otherRemotes, fallbackQuery) {
				return
			}
		}

		canReusePrimaryBody := pErr == nil &&
			probeMethod == http.MethodGet &&
			r.Method == http.MethodGet &&
			r.Header.Get("Range") == "" &&
			r.Header.Get("If-None-Match") == "" &&
			r.Header.Get("If-Modified-Since") == "" &&
			(pCode == http.StatusOK || pCode == http.StatusPartialContent) &&
			len(pBody) < 32<<20
		if canReusePrimaryBody {
			copyRemoteResponseHeaders(w.Header(), pHdr, r.URL.Path, true)
			w.Header().Set("Content-Length", strconv.Itoa(len(pBody)))
			w.WriteHeader(pCode)
			_, _ = w.Write(pBody)
			return
		}
		h.forwardHTTPToNode(w, r, primaryNode, "", overrideQuery, nil, nil)
		if elapsed := time.Since(startedAt); elapsed >= 2*time.Second {
			slog.Warn("[Hub][Files] slow remote file forward", "path", r.URL.Path, "node", primaryNode.ID, "ms", elapsed.Milliseconds())
		}
		return
	}

	// Ambiguous file path: if non-headless, check local first; if missing locally (or headless),
	// probe online remote nodes concurrently and serve the first 200/206 response!
	if !h.opts.Headless && local != nil {
		if r.URL.Path == "/api/v1/files/raw" {
			// Avoid buffering large raw files when present locally: check path existence directly.
			if localPath, err := proxy.ResolveLocalFilePath(rawURI, q.Get("cascade_id")); err == nil {
				if st, sErr := os.Stat(localPath); sErr == nil && st.Mode().IsRegular() {
					local.ServeHTTP(w, r)
					return
				}
			}
		} else {
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code == http.StatusNotModified {
				copyResponseHeaders(w.Header(), rec.Header(), false)
				w.WriteHeader(rec.Code)
				return
			}
			if rec.Code == http.StatusOK ||
				rec.Code == http.StatusPartialContent ||
				rec.Code == http.StatusUnsupportedMediaType ||
				rec.Code == http.StatusRequestEntityTooLarge {
				copyResponseHeaders(w.Header(), rec.Header(), true)
				w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
				w.WriteHeader(rec.Code)
				_, _ = w.Write(rec.Body.Bytes())
				return
			}
		}
	}

	// Fallback parallel probe across online remote nodes
	if len(remoteNodes) == 0 {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusNotFound, "file not found on any online node")
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	if probeRemoteNodes(remoteNodes, r.URL.RawQuery) {
		return
	}

	slog.Warn("[Hub][Files] cross-node file probe missed", "path", r.URL.Path, "nodes", len(remoteNodes), "ms", time.Since(startedAt).Milliseconds())
	if !h.opts.Headless && local != nil {
		local.ServeHTTP(w, r)
		return
	}
	writeJSONError(w, http.StatusNotFound, "file not found on any online node")
}

// =========================================================================
// Phase 2D: Cross-Node Search, Background Tasks, & Permission Broadcast
// =========================================================================

func (h *Hub) handleAggregatedSearch(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, ok := readHubBodyWithLimit(w, r, 64*1024, "failed to read search body")
	if !ok {
		return
	}
	var req struct {
		Query string `json:"query"`
		Limit int    `json:"limit"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()

	type searchNodeResult struct {
		nodeID   string
		nodeName string
		items    []proxy.ConversationSearchResult
	}
	var nodeResults []searchNodeResult
	var mu sync.Mutex
	var wg sync.WaitGroup

	collectResults := func(nodeID, nodeName string, raw []byte) {
		var parsed proxy.ConversationSearchResponse
		if json.Unmarshal(raw, &parsed) != nil {
			return
		}
		mu.Lock()
		nodeResults = append(nodeResults, searchNodeResult{
			nodeID:   nodeID,
			nodeName: nodeName,
			items:    parsed.Results,
		})
		mu.Unlock()
	}

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
			if rec.Code == http.StatusOK {
				collectResults(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(
				ctx, h.listClient, node, http.MethodPost,
				"/api/exa.language_server_pb.LanguageServerService/SearchConversations",
				"", bodyBytes, "application/json",
			)
			if reqErr == nil && code == http.StatusOK {
				collectResults(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	// Sort deterministically (Local -> virtual -> remote by ID) before indexing so a faster
	// compromised remote node can never beat local/virtual nodes on a cold cascadeIndex.
	sort.Slice(nodeResults, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(nodeResults[i].nodeID), h.aggregationNodeRank(nodeResults[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return nodeResults[i].nodeID < nodeResults[j].nodeID
	})

	var merged []proxy.ConversationSearchResult
	seen := make(map[string]bool)
	for _, res := range nodeResults {
		prefixThisNode := h.shouldPrefixNode(res.nodeID)
		for _, item := range res.items {
			if item.CascadeID == "" || seen[item.CascadeID] {
				continue
			}
			if !h.indexCascade(item.CascadeID, res.nodeID) {
				// Another active node already owns this cascadeId; do not let a conflicting
				// node hijack routing or shadow the real owner's search result.
				continue
			}
			seen[item.CascadeID] = true
			if item.ParentConversationID != "" {
				h.indexCascade(item.ParentConversationID, res.nodeID)
			}
			if prefixThisNode {
				item.WorkspaceName = prefixWorkspaceWithNode(res.nodeName, item.WorkspaceName)
			}
			merged = append(merged, item)
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		return merged[i].LastModifiedTime > merged[j].LastModifiedTime
	})
	if req.Limit > 0 && len(merged) > req.Limit {
		merged = merged[:req.Limit]
	}
	if merged == nil {
		merged = []proxy.ConversationSearchResult{}
	}

	respBytes, _ := json.Marshal(proxy.ConversationSearchResponse{Results: merged})
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.Header().Set("Content-Length", strconv.Itoa(len(respBytes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(respBytes)
}

func (h *Hub) handleAggregatedBackgroundTasks(w http.ResponseWriter, r *http.Request, local http.Handler) {
	remoteNodes := h.filteredRemoteNodes()
	includeLocal := h.includeLocalInAggregation()

	type bgTasksNodeResult struct {
		nodeID   string
		nodeName string
		tasks    []proxy.GlobalBackgroundTaskItem
	}
	var nodeResults []bgTasksNodeResult
	var mu sync.Mutex
	var wg sync.WaitGroup

	collectTasks := func(nodeID, nodeName string, raw []byte) {
		var env struct {
			Tasks []proxy.GlobalBackgroundTaskItem `json:"tasks"`
		}
		if json.Unmarshal(raw, &env) != nil {
			return
		}
		mu.Lock()
		nodeResults = append(nodeResults, bgTasksNodeResult{
			nodeID:   nodeID,
			nodeName: nodeName,
			tasks:    env.Tasks,
		})
		mu.Unlock()
	}

	if includeLocal && local != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, cloneLocalRequest(r, nil))
			if rec.Code == http.StatusOK {
				collectTasks(LocalNodeID, h.localNodeDisplayName(), rec.Body.Bytes())
			}
		}()
	}

	for _, n := range remoteNodes {
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, node, http.MethodGet, "/gateway/tasks/background", "", nil, "")
			if reqErr == nil && code == http.StatusOK {
				collectTasks(node.ID, node.Name, respBody)
			}
		}(n)
	}
	wg.Wait()

	sort.Slice(nodeResults, func(i, j int) bool {
		ri, rj := h.aggregationNodeRank(nodeResults[i].nodeID), h.aggregationNodeRank(nodeResults[j].nodeID)
		if ri != rj {
			return ri < rj
		}
		return nodeResults[i].nodeID < nodeResults[j].nodeID
	})

	var merged []proxy.GlobalBackgroundTaskItem
	for _, res := range nodeResults {
		prefixThisNode := h.shouldPrefixNode(res.nodeID)
		for _, t := range res.tasks {
			if t.ConversationID != "" && !h.indexCascade(t.ConversationID, res.nodeID) {
				continue
			}
			if t.TaskID != "" && !h.indexTask(t.TaskID, res.nodeID) {
				continue
			}
			if t.LogURI != "" && !h.indexTask(t.LogURI, res.nodeID) {
				continue
			}
			if prefixThisNode {
				t.WorkspaceName = prefixWorkspaceWithNode(res.nodeName, t.WorkspaceName)
			}
			merged = append(merged, t)
		}
	}

	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].StartTime != merged[j].StartTime {
			return merged[i].StartTime > merged[j].StartTime
		}
		return merged[i].ConversationID < merged[j].ConversationID
	})
	if merged == nil {
		merged = []proxy.GlobalBackgroundTaskItem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tasks": merged})
}

func (h *Hub) handleBackgroundTaskLogRoute(w http.ResponseWriter, r *http.Request, local http.Handler) {
	bodyBytes, ok := readHubBodyWithLimit(w, r, 16*1024, "failed to read request body")
	if !ok {
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	var req struct {
		ConversationID string `json:"conversationId"`
		TaskID         string `json:"taskId"`
		LogURI         string `json:"logUri"`
	}
	_ = json.Unmarshal(bodyBytes, &req)

	var targetNodeID string
	if req.ConversationID != "" {
		if nid, ok := h.lookupCascadeNode(req.ConversationID); ok {
			targetNodeID = nid
		}
	}
	if targetNodeID == "" && req.TaskID != "" {
		if nid, ok := h.lookupTaskNode(req.TaskID); ok {
			targetNodeID = nid
		}
	}
	if targetNodeID == "" && req.LogURI != "" {
		if nid, ok := h.lookupTaskNode(req.LogURI); ok {
			targetNodeID = nid
		}
	}

	if targetNodeID != "" && !strings.EqualFold(targetNodeID, LocalNodeID) {
		node, ok := h.lookupNode(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "", nil, bodyBytes, nil)
		return
	}
	if h.opts.Headless || local == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
		return
	}
	local.ServeHTTP(w, r)
}

func (h *Hub) handleHubPermissions(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		if remote, useRemote := h.pickDefaultTarget(); useRemote {
			h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
			return
		}
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPost {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, ok := readHubBodyWithLimit(w, r, 64*1024, "failed to read permissions body")
	if !ok {
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	// Broadcast permission update to all enabled remote & virtual nodes concurrently.
	remoteNodes := h.allNodes()
	var firstRemoteBody []byte
	var firstRemoteStatus int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, n := range remoteNodes {
		if !n.Enabled {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			code, _, respBody, reqErr := h.doNodeRequest(ctx, h.listClient, node, http.MethodPost, "/gateway/permissions", "", bodyBytes, "application/json")
			if reqErr != nil {
				slog.Warn("[Hub] Failed to sync permissions to node", "node", node.ID, "err", reqErr)
				return
			}
			mu.Lock()
			if firstRemoteStatus == 0 && code >= 200 && code < 300 {
				firstRemoteStatus = code
				firstRemoteBody = respBody
			}
			mu.Unlock()
		}(n)
	}

	if !h.opts.Headless && local != nil {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
		wg.Wait()
		copyResponseHeaders(w.Header(), rec.Header(), true)
		w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}

	wg.Wait()
	if firstRemoteStatus > 0 {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(firstRemoteBody)))
		w.WriteHeader(firstRemoteStatus)
		_, _ = w.Write(firstRemoteBody)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "no online nodes accepted permission update")
}

func (h *Hub) handleHubAIAssistModels(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if remote, useRemote := h.pickDefaultTarget(); useRemote {
		h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
		return
	}
	if h.opts.Headless || local == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
		return
	}
	local.ServeHTTP(w, r)
}

const maxAIAssistPrefsBodyBytes = 64 * 1024

// routeExplicitAIAssistPrefsNode handles ?node= / ?mgy_node= targeting for /gateway/ai-assist/prefs.
// Returns true if an explicit node query parameter was present (including 503 responses when the
// requested node is missing, disabled, or local on a headless Hub).
func (h *Hub) routeExplicitAIAssistPrefsNode(w http.ResponseWriter, r *http.Request, local http.Handler, bodyBytes []byte) bool {
	explicit := strings.TrimSpace(firstNonEmpty(r.URL.Query().Get("node"), r.URL.Query().Get(nodeURIQueryParam)))
	if explicit == "" {
		return false
	}
	if strings.EqualFold(explicit, LocalNodeID) {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
			return true
		}
		if bodyBytes != nil {
			local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
		} else {
			local.ServeHTTP(w, r)
		}
		return true
	}
	n, ok := h.lookupNode(explicit)
	if !ok || !n.Enabled {
		writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", explicit))
		return true
	}
	if bodyBytes != nil {
		h.forwardHTTPToNode(w, cloneLocalRequest(r, bodyBytes), n, "", nil, nil, nil)
	} else {
		h.forwardHTTPToNode(w, r, n, "", nil, nil, nil)
	}
	return true
}

func isSingleNodeAIAssistPrefsPatch(rawKeys map[string]json.RawMessage) bool {
	for k, v := range rawKeys {
		switch {
		case strings.EqualFold(k, "postCompactRehydrateScope"),
			strings.EqualFold(k, "postCompactRehydratePaths"):
			// Presence alone (including explicit JSON null) pins host-local scope updates to a single node.
			return true
		case strings.EqualFold(k, "engineMode"),
			strings.EqualFold(k, "customBaseUrl"),
			strings.EqualFold(k, "customModel"),
			strings.EqualFold(k, "customApiKey"),
			strings.EqualFold(k, "translateEngineMode"),
			strings.EqualFold(k, "translateCustomBaseUrl"),
			strings.EqualFold(k, "translateCustomModel"),
			strings.EqualFold(k, "translateCustomApiKey"),
			strings.EqualFold(k, "nextPromptEngineMode"),
			strings.EqualFold(k, "nextPromptCustomBaseUrl"),
			strings.EqualFold(k, "nextPromptCustomModel"),
			strings.EqualFold(k, "nextPromptCustomApiKey"),
			strings.EqualFold(k, "dictationEngineMode"),
			strings.EqualFold(k, "dictationBaseUrl"),
			strings.EqualFold(k, "dictationModel"),
			strings.EqualFold(k, "dictationLanguage"),
			strings.EqualFold(k, "dictationApiKey"),
			strings.EqualFold(k, "dictationPrompt"),
			strings.EqualFold(k, "dictationRefineEnabled"),
			strings.EqualFold(k, "dictationRefineEngineMode"),
			strings.EqualFold(k, "dictationRefineBaseUrl"),
			strings.EqualFold(k, "dictationRefineModel"),
			strings.EqualFold(k, "dictationRefineApiKey"):
			trimmed := bytes.TrimSpace(v)
			if len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
				return true
			}
		case strings.EqualFold(k, "testConnection"):
			var tc bool
			if json.Unmarshal(v, &tc) == nil && tc {
				return true
			}
		}
	}
	return false
}

func (h *Hub) handleHubAIAssistPrefs(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method == http.MethodGet {
		if h.routeExplicitAIAssistPrefsNode(w, r, local, nil) {
			return
		}
		if remote, useRemote := h.pickDefaultTarget(); useRemote {
			h.forwardHTTPToNode(w, r, remote, "", nil, nil, nil)
			return
		}
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "no online nodes available for AI Assist preferences")
			return
		}
		local.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodPost && r.Method != http.MethodPatch && r.Method != http.MethodPut {
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		local.ServeHTTP(w, r)
		return
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, maxAIAssistPrefsBodyBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "failed to read ai-assist prefs body")
		return
	}
	if len(bodyBytes) > maxAIAssistPrefsBodyBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, "ai-assist prefs body too large")
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
	r.ContentLength = int64(len(bodyBytes))

	// Fail closed on malformed/non-object JSON so truncated or invalid payloads can never
	// bypass the single-node guard and broadcast secrets or host-local paths to LAN peers.
	var rawKeys map[string]json.RawMessage
	if err := json.Unmarshal(bodyBytes, &rawKeys); err != nil || rawKeys == nil {
		writeJSONError(w, http.StatusBadRequest, "invalid ai-assist prefs JSON body")
		return
	}

	// Honor explicit ?node= / ?mgy_node= targeting directly (returning 503 if missing/disabled/headless-local).
	if h.routeExplicitAIAssistPrefsNode(w, r, local, bodyBytes) {
		return
	}

	// Never broadcast custom API keys, live connection tests, or host-local rehydration scope paths
	// across LAN nodes (avoids replicating plaintext secrets, hitting listTimeout on LLM pings, or
	// pushing OS/host-specific absolute workspace paths to unrelated peer machines).
	if isSingleNodeAIAssistPrefsPatch(rawKeys) {
		if remote, useRemote := h.pickDefaultTarget(); useRemote {
			h.forwardHTTPToNode(w, cloneLocalRequest(r, bodyBytes), remote, "", nil, nil, nil)
			return
		}
		if h.opts.Headless || local == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "no online nodes available for AI Assist preferences")
			return
		}
		local.ServeHTTP(w, cloneLocalRequest(r, bodyBytes))
		return
	}

	// Broadcast AI Assist preference changes to all enabled remote & virtual nodes concurrently,
	// preserving Accept-Language so each node resolves auto-locale cleanly.
	remoteNodes := h.allNodes()
	var firstRemoteHeader http.Header
	var firstRemoteBody []byte
	var firstRemoteStatus int
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, n := range remoteNodes {
		if !n.Enabled {
			continue
		}
		wg.Add(1)
		go func(node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), h.listTimeout)
			defer cancel()
			targetURL, uErr := buildNodeURL(node.BaseURL, "/gateway/ai-assist/prefs", r.URL.RawQuery)
			if uErr != nil {
				return
			}
			req, reqErr := http.NewRequestWithContext(ctx, r.Method, targetURL, bytes.NewReader(bodyBytes))
			if reqErr != nil {
				return
			}
			h.applyNodeHeaders(req.Header, r.Header, node)
			req.Header.Set("Content-Type", "application/json")
			resp, doErr := h.listClient.Do(req)
			if doErr != nil {
				slog.Warn("[Hub] Failed to sync AI Assist prefs to node", "node", node.ID, "err", doErr)
				return
			}
			defer resp.Body.Close()
			respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
			mu.Lock()
			if firstRemoteStatus == 0 && resp.StatusCode >= 200 && resp.StatusCode < 300 {
				firstRemoteStatus = resp.StatusCode
				firstRemoteBody = respBody
				firstRemoteHeader = resp.Header
			}
			mu.Unlock()
		}(n)
	}

	if !h.opts.Headless && local != nil {
		rec := httptest.NewRecorder()
		local.ServeHTTP(rec, cloneLocalRequest(r, bodyBytes))
		wg.Wait()
		copyResponseHeaders(w.Header(), rec.Header(), true)
		w.Header().Set("Content-Length", strconv.Itoa(rec.Body.Len()))
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
		return
	}

	wg.Wait()
	if firstRemoteStatus > 0 {
		for _, name := range []string{"X-MGY-AI-Assist-Capabilities", "Vary", "Cache-Control"} {
			for _, value := range firstRemoteHeader.Values(name) {
				w.Header().Add(name, value)
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Content-Length", strconv.Itoa(len(firstRemoteBody)))
		w.WriteHeader(firstRemoteStatus)
		_, _ = w.Write(firstRemoteBody)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "no online nodes accepted AI Assist preference update")
}

// =========================================================================
// Slash Commands: Scoped Single-Node Routing + Multi-Node Aggregation
// =========================================================================

// handleHubSlashCommands serves GET/POST /gateway/slash-commands in Hub mode.
// When the caller supplies a node, cascadeId, projectId, or workspaceUri hint (via query or JSON body),
// the request is routed strictly to that conversation/workspace's owning node so the returned menu
// contains only skills that node can actually execute (preventing cross-node 400 unknown slash command).
// When unscoped (legacy clients or global launchpad), commands from all active nodes are merged.
func (h *Hub) handleHubSlashCommands(w http.ResponseWriter, r *http.Request, local http.Handler) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var bodyBytes []byte
	var rawMap map[string]any
	if r.Method == http.MethodPost && r.Body != nil {
		var ok bool
		bodyBytes, ok = readHubBodyWithLimit(w, r, 64*1024, "failed to read request body")
		if !ok {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
		r.ContentLength = int64(len(bodyBytes))
		if len(bodyBytes) > 0 {
			_ = json.Unmarshal(bodyBytes, &rawMap)
		}
	}

	q := r.URL.Query()
	targetNodeID := firstNonEmpty(q.Get("node"), q.Get(nodeURIQueryParam))
	if targetNodeID == "" && rawMap != nil {
		if explicit, _ := rawMap["nodeId"].(string); strings.TrimSpace(explicit) != "" {
			targetNodeID = strings.TrimSpace(explicit)
		}
	}

	// Resolve cascadeId hint from query or body
	cascadeID := extractCascadeIDFromQuery(q)
	if cascadeID == "" && rawMap != nil {
		cascadeID = extractCascadeIDFromMap(rawMap)
	}
	if targetNodeID == "" && cascadeID != "" {
		if nid, ok := h.lookupCascadeNode(cascadeID); ok {
			targetNodeID = nid
		} else if len(h.enabledRemoteNodes()) > 0 {
			h.refreshCascadeIndexQuick(r.Context(), local)
			if nid, ok := h.lookupCascadeNode(cascadeID); ok {
				targetNodeID = nid
			} else if nid, ok, _ := h.probeCascadeOwner(r.Context(), cascadeID, local); ok {
				targetNodeID = nid
			}
		}
	}

	// Resolve projectId hint (query or body) and extract node-native projectId.
	rawProjectID := firstNonEmpty(strings.TrimSpace(q.Get("projectId")), strings.TrimSpace(q.Get("project_id")))
	if rawProjectID == "" && rawMap != nil {
		for _, k := range []string{"projectId", "project_id"} {
			if v, _ := rawMap[k].(string); strings.TrimSpace(v) != "" {
				rawProjectID = strings.TrimSpace(v)
				break
			}
		}
	}
	cleanProjectID := rawProjectID
	if rawProjectID != "" {
		if nid, decodedPID, ok := DecodeNodeProjectID(rawProjectID); ok {
			cleanProjectID = decodedPID
			if targetNodeID == "" {
				targetNodeID = nid
			}
		} else if targetNodeID == "" {
			if nid, ok := h.lookupProjectIDNode(rawProjectID); ok {
				targetNodeID = nid
			}
		}
	}

	// Resolve workspaceUri / workspaceUris hints (query or body) and strip Hub node query hints.
	var wsCandidates []string
	for _, k := range []string{"workspaceUris", "workspace_uris", "workspaceUri", "workspace_uri", "workspace", "uri"} {
		for _, v := range q[k] {
			if s := strings.TrimSpace(v); s != "" {
				wsCandidates = append(wsCandidates, s)
			}
		}
	}
	if rawMap != nil {
		for _, k := range []string{"workspaceUri", "workspace_uri", "workspace", "uri", "workspacePath"} {
			if v, _ := rawMap[k].(string); strings.TrimSpace(v) != "" {
				wsCandidates = append(wsCandidates, strings.TrimSpace(v))
			}
		}
		for _, k := range []string{"workspaceUris", "workspace_uris"} {
			if arr, ok := rawMap[k].([]any); ok {
				for _, item := range arr {
					if s, _ := item.(string); strings.TrimSpace(s) != "" {
						wsCandidates = append(wsCandidates, strings.TrimSpace(s))
					}
				}
			}
		}
	}
	cleanWorkspaceURIs := make([]string, 0, len(wsCandidates))
	seenCleanWS := make(map[string]struct{}, len(wsCandidates))
	for _, rawWS := range wsCandidates {
		cleanWS := rawWS
		if stripped, nid, ok := StripNodeHintFromURI(rawWS); ok {
			cleanWS = stripped
			if targetNodeID == "" {
				targetNodeID = nid
			}
		} else if targetNodeID == "" {
			if nid, ok := h.lookupUniqueWorkspaceNode(rawWS); ok {
				targetNodeID = nid
			}
		}
		cleanWS = strings.TrimSpace(cleanWS)
		if cleanWS == "" {
			continue
		}
		if _, dup := seenCleanWS[cleanWS]; dup {
			continue
		}
		seenCleanWS[cleanWS] = struct{}{}
		cleanWorkspaceURIs = append(cleanWorkspaceURIs, cleanWS)
	}

	// Build cleaned downstream query/body:
	// - scoped forwarding preserves node-native cascadeId / projectId / workspaceUri(s) + refresh=1
	//   while stripping Hub-only routing parameters (node, mgy_node, nodeId, encoded nodeId| prefixes).
	// - multi-node unscoped aggregation preserves only refresh=1.
	forwardQ := ""
	if q.Get("refresh") == "1" {
		forwardQ = "refresh=1"
	}
	var fwdBody []byte
	if r.Method == http.MethodPost {
		fwdBody = []byte("{}")
	}

	scopedQ := url.Values{}
	if q.Get("refresh") == "1" {
		scopedQ.Set("refresh", "1")
	}
	var scopedFwdBody []byte
	if r.Method == http.MethodPost {
		bodyObj := make(map[string]any, 4)
		if cascadeID != "" {
			bodyObj["cascadeId"] = cascadeID
		}
		if cleanProjectID != "" {
			bodyObj["projectId"] = cleanProjectID
		}
		if len(cleanWorkspaceURIs) == 1 {
			bodyObj["workspaceUri"] = cleanWorkspaceURIs[0]
		} else if len(cleanWorkspaceURIs) > 1 {
			bodyObj["workspaceUris"] = cleanWorkspaceURIs
		}
		scopedFwdBody, _ = json.Marshal(bodyObj)
	} else {
		if cascadeID != "" {
			scopedQ.Set("cascadeId", cascadeID)
		}
		if cleanProjectID != "" {
			scopedQ.Set("projectId", cleanProjectID)
		}
		for _, ws := range cleanWorkspaceURIs {
			scopedQ.Add("workspaceUris", ws)
		}
	}
	scopedForwardQ := scopedQ.Encode()

	// 1. Scoped single-node routing (fail closed when explicit/resolved target node is unavailable)
	if targetNodeID != "" {
		if strings.EqualFold(targetNodeID, LocalNodeID) {
			if h.opts.Headless || local == nil {
				writeJSONError(w, http.StatusServiceUnavailable, "local node unavailable in headless hub mode")
				return
			}
			req := cloneLocalRequest(r, scopedFwdBody)
			req.URL.RawQuery = scopedForwardQ
			local.ServeHTTP(w, req)
			return
		}
		node, ok := h.lookupNode(targetNodeID)
		if !ok || !node.Enabled {
			writeJSONError(w, http.StatusServiceUnavailable, fmt.Sprintf("node %s unavailable", targetNodeID))
			return
		}
		h.forwardHTTPToNode(w, r, node, "/gateway/slash-commands", &scopedForwardQ, scopedFwdBody, nil)
		return
	}

	// 2. Unscoped path: aggregate across all active nodes (respecting activeFilter)
	includeLocal := h.includeLocalInAggregation()
	remoteNodes := h.filteredRemoteNodes()

	if includeLocal && len(remoteNodes) == 0 {
		req := cloneLocalRequest(r, scopedFwdBody)
		req.URL.RawQuery = scopedForwardQ
		local.ServeHTTP(w, req)
		return
	}
	if !includeLocal && len(remoteNodes) == 1 {
		h.forwardHTTPToNode(w, r, remoteNodes[0], "/gateway/slash-commands", &scopedForwardQ, scopedFwdBody, nil)
		return
	}

	fetchTimeout := h.listTimeout
	if fetchTimeout < 2500*time.Millisecond {
		fetchTimeout = 2500 * time.Millisecond
	}

	type slashResult struct {
		commands []proxy.SlashCommandOption
		ok       bool
		status   int
		errBody  []byte
	}
	totalSources := len(remoteNodes)
	if includeLocal {
		totalSources++
	}
	results := make([]slashResult, totalSources)
	var wg sync.WaitGroup
	idx := 0

	if includeLocal {
		localIdx := idx
		idx++
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := cloneLocalRequest(r, fwdBody)
			req.URL.RawQuery = forwardQ
			rec := httptest.NewRecorder()
			local.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				results[localIdx] = slashResult{status: rec.Code, errBody: rec.Body.Bytes()}
				return
			}
			var parsed proxy.SlashCommandsResponse
			if json.Unmarshal(rec.Body.Bytes(), &parsed) == nil {
				results[localIdx] = slashResult{commands: parsed.Commands, ok: true, status: http.StatusOK}
			}
		}()
	}

	for _, n := range remoteNodes {
		nodeIdx := idx
		idx++
		wg.Add(1)
		go func(slot int, node NodeConfig) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(r.Context(), fetchTimeout)
			defer cancel()
			targetURL, uErr := buildNodeURL(node.BaseURL, "/gateway/slash-commands", forwardQ)
			if uErr != nil {
				return
			}
			req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
			if reqErr != nil {
				return
			}
			h.applyNodeHeaders(req.Header, r.Header, node)
			resp, doErr := h.rpcClient.Do(req)
			if doErr != nil {
				return
			}
			defer resp.Body.Close()
			respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
			if readErr != nil {
				return
			}
			if resp.StatusCode != http.StatusOK {
				results[slot] = slashResult{status: resp.StatusCode, errBody: respBody}
				return
			}
			var parsed proxy.SlashCommandsResponse
			if json.Unmarshal(respBody, &parsed) == nil {
				results[slot] = slashResult{commands: parsed.Commands, ok: true, status: http.StatusOK}
			}
		}(nodeIdx, n)
	}
	wg.Wait()

	mergedByName := make(map[string]proxy.SlashCommandOption)
	anyOK := false
	for _, res := range results {
		if !res.ok {
			continue
		}
		anyOK = true
		for _, opt := range res.commands {
			if strings.TrimSpace(opt.Name) == "" {
				continue
			}
			existing, exists := mergedByName[opt.Name]
			if !exists {
				mergedByName[opt.Name] = opt
				continue
			}
			if existing.Kind != "system" && opt.Kind == "system" {
				existing.Kind = "system"
			}
			if existing.Title == "" && opt.Title != "" {
				existing.Title = opt.Title
			}
			if existing.Description == "" && opt.Description != "" {
				existing.Description = opt.Description
			}
			if existing.Icon == "" && opt.Icon != "" {
				existing.Icon = opt.Icon
			}
			if existing.DefinitionPath == "" && opt.DefinitionPath != "" {
				existing.DefinitionPath = opt.DefinitionPath
			}
			existing.UsageCount += opt.UsageCount
			mergedByName[opt.Name] = existing
		}
	}

	if !anyOK {
		for _, res := range results {
			if res.status == http.StatusServiceUnavailable {
				writeJSONError(w, http.StatusServiceUnavailable, "no active Antigravity upstream on Hub nodes")
				return
			}
		}
		writeJSONError(w, http.StatusBadGateway, "slash commands unavailable from Hub nodes")
		return
	}

	merged := make([]proxy.SlashCommandOption, 0, len(mergedByName))
	for _, opt := range mergedByName {
		merged = append(merged, opt)
	}
	sort.SliceStable(merged, func(i, j int) bool {
		if merged[i].Kind != merged[j].Kind {
			return merged[i].Kind == "system"
		}
		return merged[i].Name < merged[j].Name
	})

	writeJSON(w, http.StatusOK, proxy.SlashCommandsResponse{Commands: merged})
}
