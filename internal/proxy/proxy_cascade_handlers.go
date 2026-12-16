package proxy

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	"sync/atomic"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/logx"
)

func (p *Proxy) checkAndRecordMessageDedup(key string, ttl time.Duration) bool {
	dup, _ := p.checkAndRecordMessageDedupAt(key, ttl)
	return dup
}

func (p *Proxy) checkAndRecordMessageDedupAt(key string, ttl time.Duration) (bool, time.Time) {
	p.msgDedupMu.Lock()
	defer p.msgDedupMu.Unlock()
	if p.msgDedup == nil {
		p.msgDedup = make(map[string]time.Time)
	}
	now := time.Now()
	if lastTime, exists := p.msgDedup[key]; exists {
		if now.Sub(lastTime) < ttl {
			return true, lastTime // is duplicate within TTL
		}
		// Lazy expiry: remove stale key immediately
		delete(p.msgDedup, key)
	}
	// Periodic cleanup of stale entries if map expands (with hard cap to prevent O(N^2) scans)
	if len(p.msgDedup) > 128 {
		staleAge := clientMsgDedupTTL
		if ttl > staleAge {
			staleAge = ttl
		}
		for k, t := range p.msgDedup {
			if now.Sub(t) > staleAge {
				delete(p.msgDedup, k)
			}
		}
		if len(p.msgDedup) > 256 {
			evicted := 0
			for k := range p.msgDedup {
				delete(p.msgDedup, k)
				evicted++
				if evicted >= 128 {
					break
				}
			}
		}
	}
	p.msgDedup[key] = now
	return false, now
}

func (p *Proxy) releaseMessageDedup(key string, recordedAt time.Time) {
	if key == "" || recordedAt.IsZero() {
		return
	}
	p.msgDedupMu.Lock()
	defer p.msgDedupMu.Unlock()
	if cur, exists := p.msgDedup[key]; exists && cur.Equal(recordedAt) {
		delete(p.msgDedup, key)
	}
}

func (p *Proxy) getCascadeDedup(key string, ttl time.Duration) string {
	p.cascadeDedupMu.Lock()
	defer p.cascadeDedupMu.Unlock()
	if p.cascadeDedup == nil {
		p.cascadeDedup = make(map[string]cascadeDedupEntry)
		return ""
	}
	now := time.Now()
	if entry, exists := p.cascadeDedup[key]; exists {
		if now.Sub(entry.createdAt) < ttl {
			return entry.cascadeID
		}
		// Lazy expiry
		delete(p.cascadeDedup, key)
	}
	if len(p.cascadeDedup) > 64 {
		for k, v := range p.cascadeDedup {
			if now.Sub(v.createdAt) > 120*time.Second {
				delete(p.cascadeDedup, k)
			}
		}
		if len(p.cascadeDedup) > 128 {
			evicted := 0
			for k := range p.cascadeDedup {
				delete(p.cascadeDedup, k)
				evicted++
				if evicted >= 64 {
					break
				}
			}
		}
	}
	return ""
}

func (p *Proxy) setCascadeDedup(key string, cascadeID string) {
	p.cascadeDedupMu.Lock()
	defer p.cascadeDedupMu.Unlock()
	if p.cascadeDedup == nil {
		p.cascadeDedup = make(map[string]cascadeDedupEntry)
	}
	p.cascadeDedup[key] = cascadeDedupEntry{
		cascadeID: cascadeID,
		createdAt: time.Now(),
	}
}

const (
	headerSupersedesClientMsgID = "X-Supersedes-Client-Message-Id"
	headerSupersedesMsgID       = "X-Supersedes-Message-Id"
	supersededClientMsgTTL      = 2 * time.Minute
	clientMsgDedupTTL           = 180 * time.Second
)

// sendUserCascadeUpstreamTimeout bounds upstream SendUserCascadeMessage forwarding after
// detaching from transient client disconnects (e.g. large video/audio ingestion in language_server).
// Overridable in tests.
var sendUserCascadeUpstreamTimeout = 180 * time.Second

// sendUserCascadeRelaySyncCap bounds how long an edge-constrained request (E2EE Relay / Cloudflare
// Tunnel, which hard-timeout at 95s/100s) waits synchronously for a slow video/audio upstream
// SendUserCascadeMessage before handing off to a background goroutine (bounded by
// sendUserCascadeUpstreamTimeout) and returning 200 {} with X-Mgy-Async-Accepted: 1.
// Overridable in tests.
var sendUserCascadeRelaySyncCap = 85 * time.Second

func hasSlowNativeMedia(rawMap map[string]interface{}) bool {
	if rawMap == nil {
		return false
	}
	mediaList, ok := rawMap["media"].([]interface{})
	if !ok || len(mediaList) == 0 {
		return false
	}
	for _, item := range mediaList {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		mt, _ := m["mimeType"].(string)
		mt = strings.ToLower(strings.TrimSpace(mt))
		if semi := strings.IndexByte(mt, ';'); semi >= 0 {
			mt = strings.TrimSpace(mt[:semi])
		}
		if strings.HasPrefix(mt, "video/") || strings.HasPrefix(mt, "audio/") {
			return true
		}
	}
	return false
}

// supersedeProbeDelays controls the bounded background re-probe intervals when a promoted/deleted
// queued message was still mid-flight to upstream during the immediate probe. Overridable in tests.
var supersedeProbeDelays = []time.Duration{
	250 * time.Millisecond,
	900 * time.Millisecond,
	2200 * time.Millisecond,
}

func (p *Proxy) markClientMessageSuperseded(clientMsgID string) {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if !clientMessageIDRe.MatchString(clientMsgID) {
		return
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	if p.supersededClientMsgs == nil {
		p.supersededClientMsgs = make(map[string]time.Time)
	}
	now := time.Now()
	if len(p.supersededClientMsgs) > 128 {
		for k, t := range p.supersededClientMsgs {
			if now.Sub(t) > supersededClientMsgTTL {
				delete(p.supersededClientMsgs, k)
			}
		}
		if len(p.supersededClientMsgs) > 256 {
			evicted := 0
			for k := range p.supersededClientMsgs {
				delete(p.supersededClientMsgs, k)
				evicted++
				if evicted >= 128 {
					break
				}
			}
		}
	}
	p.supersededClientMsgs[clientMsgID] = now
}

func (p *Proxy) unmarkClientMessageSuperseded(clientMsgID string) {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if clientMsgID == "" {
		return
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	delete(p.supersededClientMsgs, clientMsgID)
}

func (p *Proxy) isClientMessageSuperseded(clientMsgID string) bool {
	clientMsgID = strings.TrimSpace(clientMsgID)
	if clientMsgID == "" {
		return false
	}
	p.supersededClientMsgMu.Lock()
	defer p.supersededClientMsgMu.Unlock()
	if p.supersededClientMsgs == nil {
		return false
	}
	ts, exists := p.supersededClientMsgs[clientMsgID]
	if !exists {
		return false
	}
	if time.Since(ts) < supersededClientMsgTTL {
		return true
	}
	delete(p.supersededClientMsgs, clientMsgID)
	return false
}

// deleteUpstreamAgentMessage sends a direct DeleteAgentMessage RPC to upstream language_server.
// Returns (done, err) where done=true means the message is confirmed deleted or already gone.
func (p *Proxy) deleteUpstreamAgentMessage(ctx context.Context, cascadeID, messageID string, port int, token string) (bool, error) {
	if cascadeID == "" || messageID == "" || strings.HasPrefix(messageID, "queue-") || port <= 0 || p.shortClient == nil {
		return true, nil
	}
	payload, err := json.Marshal(map[string]string{
		"messageId": messageID,
		"recipient": cascadeID,
	})
	if err != nil {
		return false, err
	}
	delURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/DeleteAgentMessage")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, delURL, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.shortClient.Do(req)
	if err != nil {
		return false, err
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return true, nil
	}
	lower := strings.ToLower(string(body))
	if resp.StatusCode == http.StatusNotFound ||
		strings.Contains(lower, "already been delivered") ||
		strings.Contains(lower, "not found") ||
		strings.Contains(lower, "cannot be deleted") {
		return true, nil
	}
	return false, fmt.Errorf("DeleteAgentMessage HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
}

// cleanupSupersededQueuedMessage removes the superseded WHEN_IDLE queued message from upstream
// language_server directly (bypassing FilterQueuedMessagesAgainstTrajectory) so promoting/deleting
// an optimistic or slow-uploading image message never leaves an orphaned copy in desktop IDE.
func (p *Proxy) cleanupSupersededQueuedMessage(cascadeID, supersedesMsgID, supersedesClientID string, port int, token string) {
	if cascadeID == "" || port <= 0 || p.shortClient == nil {
		return
	}
	supersedesMsgID = strings.TrimSpace(supersedesMsgID)
	if strings.HasPrefix(supersedesMsgID, "queue-") {
		supersedesMsgID = ""
	}
	supersedesClientID = strings.TrimSpace(supersedesClientID)
	if !clientMessageIDRe.MatchString(supersedesClientID) {
		supersedesClientID = ""
	}
	if supersedesMsgID == "" && supersedesClientID == "" {
		return
	}

	deleteByID := func(msgID string) bool {
		RecordDeletedMessage(cascadeID, msgID)
		RemovePendingMessageFromCache(cascadeID, msgID)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		done, err := p.deleteUpstreamAgentMessage(ctx, cascadeID, msgID, port, token)
		cancel()
		if err != nil {
			slog.Warn("[Proxy] Failed to delete superseded queued message upstream",
				"cascadeId", shortCascadeID(cascadeID), "messageId", msgID, "err", err)
			return false
		}
		if done {
			ClearPendingMessagesCache(cascadeID)
			p.notifyStreamTouch(cascadeID)
			slog.Info("[Proxy] Deleted superseded queued message upstream",
				"cascadeId", shortCascadeID(cascadeID), "messageId", msgID, "clientMsgId", supersedesClientID)
		}
		return done
	}

	// Fast path: client already knew the server message ID.
	if supersedesMsgID != "" {
		if deleteByID(supersedesMsgID) {
			return
		}
		// Retry direct delete in background on transient error.
		msgID := supersedesMsgID
		safeGo("cascade.supersedeDirectDelete", func() {
			for _, wait := range supersedeProbeDelays {
				time.Sleep(wait)
				curPort, curToken := p.ActiveUpstream()
				if curPort <= 0 {
					curPort, curToken = port, token
				}
				RecordDeletedMessage(cascadeID, msgID)
				RemovePendingMessageFromCache(cascadeID, msgID)
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				done, err := p.deleteUpstreamAgentMessage(ctx, cascadeID, msgID, curPort, curToken)
				cancel()
				if err == nil && done {
					ClearPendingMessagesCache(cascadeID)
					p.notifyStreamTouch(cascadeID)
					return
				}
			}
		})
		return
	}

	// Client only had an optimistic local id ("queue-..."): probe raw upstream pending messages
	// (intentionally bypassing FilterQueuedMessagesAgainstTrajectory and pendingCache) to find
	// and delete any entry tagged with supersedesClientID.
	probeAndDelete := func(usePort int, useToken string) bool {
		rawItems, err := p.fetchUpstreamPendingMessages(cascadeID, usePort, useToken)
		if err != nil || len(rawItems) == 0 {
			return false
		}
		deletedAny := false
		for _, item := range rawItems {
			if item.ClientMessageID == supersedesClientID && item.ID != "" && !strings.HasPrefix(item.ID, "queue-") {
				if deleteByID(item.ID) {
					deletedAny = true
				}
			}
		}
		return deletedAny
	}

	if probeAndDelete(port, token) {
		return
	}

	// Not in upstream yet (e.g. concurrent WHEN_IDLE upload was already mid-flight to upstream):
	// run bounded background follow-up probes to catch and remove it as soon as it lands.
	delays := append([]time.Duration(nil), supersedeProbeDelays...)
	safeGo("cascade.supersedeProbeDelete", func() {
		for _, wait := range delays {
			time.Sleep(wait)
			curPort, curToken := p.ActiveUpstream()
			if curPort <= 0 {
				curPort, curToken = port, token
			}
			if probeAndDelete(curPort, curToken) {
				return
			}
		}
	})
}

func (p *Proxy) handleSendUserCascadeMessage(w http.ResponseWriter, r *http.Request, rp http.Handler, reqPath string, port int, token string) {
	clientMsgID := strings.TrimSpace(r.Header.Get("X-Client-Message-Id"))
	if clientMsgID == "" {
		clientMsgID = strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	}
	supersedesClientID := strings.TrimSpace(r.Header.Get(headerSupersedesClientMsgID))
	supersedesMsgID := strings.TrimSpace(r.Header.Get(headerSupersedesMsgID))
	// Strip internal gateway-only headers before forwarding upstream.
	r.Header.Del(headerSupersedesClientMsgID)
	r.Header.Del(headerSupersedesMsgID)

	if clientMsgID != "" && p.isClientMessageSuperseded(clientMsgID) {
		slog.Info(fmt.Sprintf("[Proxy] Dropped superseded SendUserCascadeMessage via clientMsgID: %s", clientMsgID))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	upstreamSucceeded := false
	handoffToBackground := false
	var clientDedupKey string
	var clientDedupRecordedAt time.Time
	var hashDedupKey string
	var hashDedupRecordedAt time.Time
	var releaseCloudDraftFn func()

	if supersedesClientID != "" {
		// Immediately suppress any late-arriving/retried WHEN_IDLE upload carrying this client ID.
		p.markClientMessageSuperseded(supersedesClientID)
		defer func() {
			if !handoffToBackground && !upstreamSucceeded {
				p.unmarkClientMessageSuperseded(supersedesClientID)
			}
		}()
	}

	if clientMsgID != "" {
		dedupKey := "client_msg:" + clientMsgID
		dup, recordedAt := p.checkAndRecordMessageDedupAt(dedupKey, clientMsgDedupTTL)
		if dup {
			upstreamSucceeded = true
			slog.Info(fmt.Sprintf("[Proxy] Deduplicated repeat SendUserCascadeMessage via clientMsgID: %s", clientMsgID))
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "2")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("{}"))
			return
		}
		clientDedupKey = dedupKey
		clientDedupRecordedAt = recordedAt
		defer func() {
			if !handoffToBackground && !upstreamSucceeded {
				p.releaseMessageDedup(dedupKey, recordedAt)
			}
		}()
	}

	// P6: fast-reject oversized requests using Content-Length before reading any bytes.
	const maxBodySize = 50 * 1024 * 1024
	if cl := r.ContentLength; cl > maxBodySize {
		w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}

	// Protect against OOM for extremely large requests by limiting to 50MB
	// PERF: for large known payloads (>256KB), allocate directly instead of using the pool
	// to avoid growing the pooled buffer past its retention threshold.
	var bodyBytes []byte
	var cleanup func()
	var err error
	if r.ContentLength > 256*1024 {
		data, readErr := io.ReadAll(io.LimitReader(r.Body, maxBodySize+1))
		if readErr != nil {
			http.Error(w, "Failed to read request body", http.StatusBadRequest)
			return
		}
		if int64(len(data)) > maxBodySize {
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		bodyBytes = data
		cleanup = func() {} // no pool to return to
	} else {
		bodyBytes, cleanup, err = readBodyToPool(r.Body, maxBodySize+1)
		if err != nil {
			http.Error(w, "Failed to read request body", http.StatusBadRequest)
			return
		}
		if int64(len(bodyBytes)) > maxBodySize {
			cleanup()
			w.Header().Set(HeaderMgyError, ErrCodePayloadTooLarge)
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
	}
	defer cleanup()

	var rawMap map[string]interface{}
	var hydratedMediaIDs []string
	cascadeID := ""
	draftScopeKeyStripped := false
	queueAware := strings.TrimSpace(r.Header.Get("X-Mgy-Queue-Aware")) == "1"
	if queueAware {
		r.Header.Del("X-Mgy-Queue-Aware")
	}
	draftScopeKey := strings.TrimSpace(r.Header.Get("X-Mgy-Draft-Scope"))
	if draftScopeKey != "" {
		r.Header.Del("X-Mgy-Draft-Scope")
	}
	if err := json.Unmarshal(bodyBytes, &rawMap); err == nil {
		cascadeID, _ = rawMap["cascadeId"].(string)
		if dsk, ok := rawMap["draftScopeKey"].(string); ok {
			draftScopeKey = strings.TrimSpace(dsk)
			delete(rawMap, "draftScopeKey")
			draftScopeKeyStripped = true
		} else if _, exists := rawMap["draftScopeKey"]; exists {
			delete(rawMap, "draftScopeKey")
			draftScopeKeyStripped = true
		}
		if strings.TrimSpace(cascadeID) == "" {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidCascadeID)
			http.Error(w, `{"error":"invalid_argument: cascadeId is required"}`, http.StatusBadRequest)
			return
		}

		// Cloud-draft direct send: hydrate text + image/file attachment IDs directly from the gateway's
		// stored RoamingDraft when client sends `useCloudDraft: true` (returns 409 draft_stale on mismatch
		// or 409 draft_in_flight when an identical send is already in flight).
		cloudDraftHydrated, cloudDraftStripped, releaseCloudDraft, cloudDraftErr := HydrateCloudDraftForSend(rawMap, cascadeID, draftScopeKey)
		if releaseCloudDraft != nil {
			releaseCloudDraftFn = releaseCloudDraft
			defer func() {
				if !handoffToBackground {
					releaseCloudDraft()
				}
			}()
		}
		if cloudDraftErr != nil {
			errCode := ErrCodeDraftStale
			if errors.Is(cloudDraftErr, ErrCloudDraftInFlight) {
				errCode = ErrCodeDraftInFlight
			}
			slog.Warn("[Proxy] SendUserCascadeMessage cloud draft hydration failed", "cascadeId", shortCascadeID(cascadeID), "scope", draftScopeKey, "code", errCode, "err", cloudDraftErr)
			w.Header().Set(HeaderMgyError, errCode)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"code":  errCode,
				"error": cloudDraftErr.Error(),
			})
			return
		}

		// Uploaded file attachments: replace the "attachments" id list with a path block in the text.
		// Defer MarkAttachmentsSentInInbox until after validateInlineMediaImages succeeds.
		attachmentsApplied, hMediaIDs, attErr := applyAttachmentsToMessageDetailedForLang(rawMap, false, resolveRequestUILang(r))
		hydratedMediaIDs = hMediaIDs
		if attErr != nil {
			slog.Warn("[Proxy] SendUserCascadeMessage attachment resolution failed", "err", attErr)
			writeAttachmentError(w, http.StatusBadRequest, ErrCodeInvalidAttachments, attErr.Error())
			return
		}

		// Antigravity 2.36.0 parity: reject corrupt or truncated inline images before forwarding
		// upstream so a bad image cannot poison subsequent turns in the conversation.
		if imgErr := validateInlineMediaImages(rawMap); imgErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage rejected invalid inline image", "cascadeId", shortCascadeID(cascadeID), "err", imgErr)
			w.Header().Set(HeaderMgyError, ErrCodeInvalidImage)
			writeJSONError(w, imgErr.Error(), http.StatusBadRequest)
			return
		}
		if len(hydratedMediaIDs) > 0 {
			if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
				MarkAttachmentsSentInInbox(inbox, hydratedMediaIDs)
			}
		}

		// If items is missing or empty, synthesize from "text" before slash-command expansion
		// so legacy text-only payloads like {"text":"/compact"} also get upgraded cleanly.
		if items, ok := rawMap["items"].([]interface{}); !ok || len(items) == 0 {
			if txt, ok := rawMap["text"].(string); ok && strings.TrimSpace(txt) != "" {
				rawMap["items"] = []interface{}{map[string]interface{}{"text": txt}}
			}
		}

		// Normalize and validate `@` contextItems into native TextOrScopeItem items[] BEFORE
		// slash-command expansion so client-supplied contextItems can never smuggle forged
		// slashCommand entries or sensitive local file paths past validation.
		contextItemsApplied, ctxItemErr := appendNormalizedContextItems(rawMap)
		if ctxItemErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage rejected invalid contextItems", "err", ctxItemErr)
			writeJSONError(w, ctxItemErr.Error(), http.StatusBadRequest)
			return
		}
		if rawScopeErr := validateRawScopeItems(rawMap); rawScopeErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage rejected invalid scope item", "err", rawScopeErr)
			writeJSONError(w, rawScopeErr.Error(), http.StatusBadRequest)
			return
		}

		// Slash commands: swap the client's {name} for the authoritative info (modelFacingText etc.),
		// and upgrade leading plain-text system commands (e.g. "/compact", "/plan ...").
		slashApplied, slashErr := p.expandSlashCommandsForLang(r.Context(), rawMap, resolveRequestUILang(r))
		if slashErr != nil {
			cleanupStagedMediaPaths(rawMap)
			slog.Warn("[Proxy] SendUserCascadeMessage slash command rejected", "err", slashErr)
			w.Header().Set(HeaderMgyError, ErrCodeInvalidSlashCommand)
			writeJSONError(w, slashErr.Error(), http.StatusBadRequest)
			return
		}
		// Inject native clientMessageId (Antigravity 2.30+) for all valid client message IDs,
		// and also tag queued messages (carrying a deliveryStrategy) for backward compatibility.
		clientIDApplied := applyClientMessageID(rawMap, clientMsgID)
		tagApplied := false
		if _, queued := rawMap["deliveryStrategy"]; queued {
			tagApplied = applyClientMessageTag(rawMap, clientMsgID)
		}

		// Short-window idempotency check: prevent duplicate triggers within 15 seconds
		// PERF: use streaming hasher to avoid full string copy for sha256
		contentHasher := sha256.New()
		var contentLen int
		if items, ok := rawMap["items"].([]interface{}); ok {
			for _, it := range items {
				if itemMap, ok := it.(map[string]interface{}); ok {
					if t, ok := itemMap["text"].(string); ok {
						contentHasher.Write([]byte(t))
						contentLen += len(t)
					}
					if name, _, isSlash := slashCommandName(itemMap); isSlash && name != "" {
						contentHasher.Write([]byte("/" + name))
						contentLen += len(name) + 1
					} else if scopeObj, ok := itemMap["item"].(map[string]interface{}); ok && len(scopeObj) > 0 {
						if sb, err := json.Marshal(scopeObj); err == nil {
							contentHasher.Write(sb)
							contentLen += len(sb)
						}
					}
				}
			}
		}
		if comments, ok := rawMap["artifactComments"].([]interface{}); ok {
			for _, ac := range comments {
				if acMap, ok := ac.(map[string]interface{}); ok {
					if uri, ok := acMap["artifactUri"].(string); ok {
						contentHasher.Write([]byte(uri))
						contentLen += len(uri)
					}
				}
			}
		}
		// Images arrive as media[].inlineData (current clients) and/or the legacy images[].base64Data.
		hashedImages := 0
		for _, field := range [...]struct{ list, data string }{{"media", "inlineData"}, {"images", "base64Data"}} {
			if field.list == "images" && hashedImages > 0 {
				break // the same images repeated in the legacy field add nothing
			}
			list, _ := rawMap[field.list].([]interface{})
			for _, img := range list {
				if imgMap, ok := img.(map[string]interface{}); ok {
					if b64, ok := imgMap[field.data].(string); ok && len(b64) > 0 {
						prefix := b64
						if len(prefix) > 1024 {
							prefix = prefix[:1024]
						}
						h := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", len(b64), prefix)))
						imgTag := fmt.Sprintf(":img:%x", h[:8])
						contentHasher.Write([]byte(imgTag))
						contentLen += len(imgTag)
						hashedImages++
					} else if uri, ok := imgMap["uri"].(string); ok && len(uri) > 0 {
						dedupURI := canonicalMediaURIForDedup(uri)
						contentHasher.Write([]byte(":uri:" + dedupURI))
						contentLen += len(dedupURI)
						hashedImages++
					}
				}
			}
		}

		// language_server only keeps media[]; the legacy images[] copy (older apps send both) just
		// doubles what is forwarded upstream, so drop it whenever media is present.
		imagesDropped := false
		if media, ok := rawMap["media"].([]interface{}); ok && len(media) > 0 {
			if _, hasImages := rawMap["images"]; hasImages {
				delete(rawMap, "images")
				imagesDropped = true
			}
		}

		if clientMsgID == "" && cascadeID != "" && contentLen > 0 {
			strategyKey := fmt.Sprintf("%v", rawMap["deliveryStrategy"])
			dedupKey := fmt.Sprintf("%s:%s:%x", cascadeID, strategyKey, contentHasher.Sum(nil))
			dup, recordedAt := p.checkAndRecordMessageDedupAt(dedupKey, 15*time.Second)
			if dup {
				cleanupStagedMediaPaths(rawMap)
				upstreamSucceeded = true
				slog.Info(fmt.Sprintf("[Proxy] Deduplicated repeat SendUserCascadeMessage for cascade %s (textLen=%d, hashDedup)", shortCascadeID(cascadeID), contentLen))
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", "2")
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("{}"))
				return
			}
			hashDedupKey = dedupKey
			hashDedupRecordedAt = recordedAt
			defer func() {
				if !handoffToBackground && !upstreamSucceeded {
					p.releaseMessageDedup(dedupKey, recordedAt)
				}
			}()
		}

		targetModel := strings.TrimSpace(r.Header.Get("X-Antigravity-Model"))
		if targetModel == "" {
			targetModel = strings.TrimSpace(r.Header.Get("X-Model"))
		}
		if targetModel == "" {
			if m, ok := rawMap["model"].(string); ok {
				targetModel = strings.TrimSpace(m)
			}
		}

		// PERF-1: detect upfront whether the body actually needs modification.
		// If no model override and no cascadeConfigRaw cleanup needed, skip
		// unmarshal→modify→remarshal which is expensive for large payloads.
		_, hasModel := rawMap["model"]
		_, hasCfgRaw := rawMap["cascadeConfigRaw"]
		_, hasCascadeCfg := rawMap["cascadeConfig"]
		_, hasText := rawMap["text"]
		needsModification := targetModel != "" || hasModel || hasCfgRaw || hasCascadeCfg || hasText || attachmentsApplied || slashApplied || clientIDApplied || tagApplied || imagesDropped || contextItemsApplied || cloudDraftHydrated || cloudDraftStripped || draftScopeKeyStripped

		if !needsModification {
			// No changes required — forward original bytes as-is.
			if cascadeID != "" {
				ClearTrajectoryCache(cascadeID)
				ClearPendingMessagesCache(cascadeID)
			}
		} else {
			delete(rawMap, "model")

			var configToUse json.RawMessage
			// 1. Check if cascadeConfig already exists in payload
			if cfg, exists := rawMap["cascadeConfig"]; exists && cfg != nil {
				if cfgBytes, err := json.Marshal(cfg); err == nil && len(cfgBytes) > 2 && string(cfgBytes) != "{}" && string(cfgBytes) != "null" {
					configToUse = cfgBytes
				}
			}

			// 2. Check if cascadeConfigRaw was provided
			if len(configToUse) == 0 {
				if rawStr, ok := rawMap["cascadeConfigRaw"].(string); ok && len(rawStr) > 0 {
					configToUse = json.RawMessage(rawStr)
				}
			}

			// 3. Fallback to trajectory metadata or last known cascade config
			if len(configToUse) == 0 {
				configToUse = p.GetCascadeConfig(cascadeID, port, token)
			}

			p.ensureLiveModels(r.Context())
			isCLI := p.IsCLIUpstream()
			allowSynth := p.allowSyntheticOrchestrator()
			prevRecordedModel, _ := GetCascadeModel(cascadeID)
			wasPlanExecute := IsCascadePlanExecute(cascadeID) || isSyntheticOrchestratorID(prevRecordedModel) || (allowSynth && isBareOrchestratorAnchor(prevRecordedModel))
			hadExplicitPlanExecCfg := false
			var preExistingCfgObj interface{}
			if len(configToUse) > 0 {
				if err := json.Unmarshal(configToUse, &preExistingCfgObj); err == nil {
					if cascadeConfigHasPlanExecute(preExistingCfgObj) || cascadeConfigHasPlanExecuteMixin(preExistingCfgObj) {
						wasPlanExecute = true
						hadExplicitPlanExecCfg = true
					}
				}
			}

			if targetModel == "" {
				if prevRecordedModel != "" {
					targetModel = prevRecordedModel
				} else if len(configToUse) == 0 {
					targetModel = liveModels.defaultSendableModelID("gemini-3.8-flash-high")
				}
			} else if allowSynth && isBareOrchestratorAnchor(targetModel) {
				// Preserve exact synthetic Orchestrator+effort on Desktop when an older client falls
				// back to sending a bare anchor (e.g. MODEL_PLACEHOLDER_M537) on an Orchestrator cascade.
				if isSyntheticOrchestratorID(prevRecordedModel) {
					targetModel = prevRecordedModel
				} else if inferred := extractOrchestratorIDFromConfig(preExistingCfgObj); inferred != "" {
					targetModel = inferred
				}
			}

			resolvedModel := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
			logModelDowngrade("SendUserCascadeMessage", cascadeID, resolvedModel)
			modelEnum := resolvedModel.Enum
			canonicalName := resolvedModel.CanonicalName
			if canonicalName == "" {
				canonicalName = targetModel
			}
			if resolvedModel.Downgraded && canonicalName != "" {
				targetModel = canonicalName
			}

			if len(configToUse) > 0 {
				var cfgObj interface{}
				if err := json.Unmarshal(configToUse, &cfgObj); err == nil {
					if modelEnum != "" {
						cfgObj = applyModelToCascadeConfigForMode(cfgObj, modelEnum, canonicalName, allowSynth)
						canonicalName = effectiveCascadeModelName(cfgObj, canonicalName)
						if verboseRPC {
							slog.Info(fmt.Sprintf("[Proxy] SendUserCascadeMessage: applied model %s (%s) to cascade %s", targetModel, modelEnum, shortCascadeID(cascadeID)))
						}
					} else if patchedCfg, recModel, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, cascadeID, "SendUserCascadeMessage", isCLI); changed {
						cfgObj = patchedCfg
						if recModel != "" {
							canonicalName = recModel
							targetModel = recModel
						}
					}
					// Strip stale toolConfig permission/runCommand snapshots so Antigravity language_server
					// always resolves authoritative permissions from ConversationAnnotations -> global preset.
					cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
					if updatedBytes, err := json.Marshal(cfgObj); err == nil {
						configToUse = updatedBytes
					}
					rawMap["cascadeConfig"] = cfgObj
					applyOrchestratorAgentSpec(rawMap, cfgObj)
				}
				SetLastKnownCascadeConfig(configToUse)
				if canonicalName != "" {
					SetCascadeModel(cascadeID, canonicalName, configToUse)
				}
			} else if modelEnum != "" {
				cfgObj := applyModelToCascadeConfigForMode(nil, modelEnum, canonicalName, allowSynth)
				canonicalName = effectiveCascadeModelName(cfgObj, canonicalName)
				rawMap["cascadeConfig"] = cfgObj
				applyOrchestratorAgentSpec(rawMap, cfgObj)
				if updatedBytes, err := json.Marshal(cfgObj); err == nil {
					SetLastKnownCascadeConfig(updatedBytes)
					SetCascadeModel(cascadeID, canonicalName, updatedBytes)
				}
				if verboseRPC {
					slog.Info(fmt.Sprintf("[Proxy] SendUserCascadeMessage: synthesized cascadeConfig with model %s (%s) for cascade %s", targetModel, modelEnum, shortCascadeID(cascadeID)))
				}
			}

			nowPlanExecute := cascadeConfigHasPlanExecute(rawMap["cascadeConfig"])
			nowBareOrch := !nowPlanExecute && cascadeConfigHasBareOrchestrator(rawMap["cascadeConfig"])
			syncedVal, hasSynced := GetCascadePlanExecuteSynced(cascadeID)
			if nowPlanExecute {
				SetCascadePlanExecute(cascadeID, true)
				needsEnableSync := !wasPlanExecute || !hasSynced || !syncedVal
				if needsEnableSync && cascadeID != "" && port > 0 {
					if p.setCascadePlanExecuteAnnotation(cascadeID, port, token, true) {
						SetCascadePlanExecuteSynced(cascadeID, true)
					}
				}
			} else if nowBareOrch {
				// Server-managed bare Orchestrator anchor (e.g. MODEL_PLACEHOLDER_M537 on Antigravity CLI):
				// keep customAgentSpec.builtinAgent.defaultAgent.planExecute omitted so language_server
				// routes via its built-in server profile (M537 -> M669). Only clear annotations.planExecute
				// if this cascade previously carried a stale custom planExecute=true from an older gateway.
				applyOrchestratorAgentSpec(rawMap, rawMap["cascadeConfig"])
				needsClearStaleCustom := hadExplicitPlanExecCfg || (hasSynced && syncedVal)
				if needsClearStaleCustom {
					if cascadeID != "" && port > 0 {
						if p.setCascadePlanExecuteAnnotation(cascadeID, port, token, false) {
							SetCascadePlanExecute(cascadeID, false)
							SetCascadePlanExecuteSynced(cascadeID, false)
						}
					} else {
						SetCascadePlanExecute(cascadeID, false)
					}
				}
			} else {
				// Always explicitly disable Plan & Execute on non-Orchestrator turns so cascades
				// created in Plan & Execute mode do not inherit StartCascade's planExecute=true
				// on subsequent turns or after gateway restarts (matching official Web/Desktop).
				clearOrchestratorAgentSpec(rawMap)
				needsClearSync := wasPlanExecute || (hasSynced && syncedVal)
				if needsClearSync {
					if cascadeID != "" && port > 0 {
						if p.setCascadePlanExecuteAnnotation(cascadeID, port, token, false) {
							SetCascadePlanExecute(cascadeID, false)
							SetCascadePlanExecuteSynced(cascadeID, false)
						}
					} else {
						SetCascadePlanExecute(cascadeID, false)
					}
				}
			}

			delete(rawMap, "cascadeConfigRaw")

			if modifiedBytes, err := json.Marshal(rawMap); err == nil {
				bodyBytes = modifiedBytes
			}

			if cascadeID != "" {
				ClearTrajectoryCache(cascadeID)
				ClearPendingMessagesCache(cascadeID)
			}
		}

		// Explicit new user message clears any revert-induced managed queue pause.
		if cascadeID != "" {
			p.ResumeManagedQueueForRevert(cascadeID)
		}

		// Gateway Managed Queue (default "merge" mode, or preserving FIFO order when managed items exist):
		// hold WHEN_IDLE messages in disk-backed managed queue so they can be merged (or sent sequentially)
		// when the agent goes idle, and ACK immediately without blocking the client on slow upstream waits.
		if shouldHoldInManagedQueue(p, cascadeID, rawMap, queueAware) {
			if clientMsgID != "" && p.isClientMessageSuperseded(clientMsgID) {
				cleanupStagedMediaPaths(rawMap)
				upstreamSucceeded = true
				slog.Info(fmt.Sprintf("[Proxy] Dropped superseded managed-queue SendUserCascadeMessage via clientMsgID: %s", clientMsgID))
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("Content-Length", "2")
				w.WriteHeader(http.StatusOK)
				w.Write([]byte("{}"))
				return
			}
			p.EnqueueManagedQueueItemWithMediaIDsAndLang(cascadeID, clientMsgID, targetModel, rawMap, hydratedMediaIDs, resolveRequestUILang(r))
			p.MarkDraftSentFromPayloadWithMediaIDs(cascadeID, bodyBytes, hydratedMediaIDs, draftScopeKey)
			upstreamSucceeded = true
			p.TryDispatchManagedQueueAsync(cascadeID, nil)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Length", "2")
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("{}"))
			return
		}
	}

	if clientMsgID != "" && p.isClientMessageSuperseded(clientMsgID) {
		cleanupStagedMediaPaths(rawMap)
		upstreamSucceeded = true
		slog.Info(fmt.Sprintf("[Proxy] Dropped superseded SendUserCascadeMessage before upstream dispatch: %s", clientMsgID))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "2")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("{}"))
		return
	}

	if cascadeID == "" && len(bodyBytes) > 0 {
		cascadeID = extractCascadeIDFromBinaryBody(bodyBytes)
	}
	if verboseRPC {
		slog.Info("[Proxy] SendUserCascadeMessage", "cascadeId", shortCascadeID(cascadeID), "payloadLen", len(bodyBytes))
	} else {
		slog.Info(fmt.Sprintf("[Proxy] 💬 发送消息 -> 会话 %s", shortCascadeID(cascadeID)))
	}

	if r.Context().Err() != nil {
		cleanupStagedMediaPaths(rawMap)
		slog.Warn("[Proxy] SendUserCascadeMessage canceled before upstream dispatch",
			"cascadeId", shortCascadeID(cascadeID), "err", r.Context().Err())
		return
	}

	// Once validated and ready to dispatch, detach upstream forwarding from transient client
	// disconnects (e.g. older 15s client timeouts, screen lock, Wi-Fi/5G switch) while bounding
	// execution with sendUserCascadeUpstreamTimeout so large video/media ingestion completes cleanly.
	upstreamCtx, upstreamCancel := context.WithTimeout(context.WithoutCancel(r.Context()), sendUserCascadeUpstreamTimeout)
	defer func() {
		if !handoffToBackground {
			upstreamCancel()
		}
	}()

	isEdgeSlowMedia := sendUserCascadeRelaySyncCap > 0 &&
		sendUserCascadeRelaySyncCap < sendUserCascadeUpstreamTimeout &&
		(isRelayAttachmentRequest(r) || strings.TrimSpace(r.Header.Get("CF-Ray")) != "") &&
		hasSlowNativeMedia(rawMap)

	// When handing off to a background goroutine, detach payload bytes from the request buffer pool.
	dispatchBody := bodyBytes
	if isEdgeSlowMedia {
		dispatchBody = append([]byte(nil), bodyBytes...)
	}

	upstreamReq := r.Clone(upstreamCtx)
	upstreamReq.Body = io.NopCloser(bytes.NewReader(dispatchBody))
	upstreamReq.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(dispatchBody)), nil
	}
	upstreamReq.ContentLength = int64(len(dispatchBody))
	upstreamReq.Header.Set("Content-Length", strconv.Itoa(len(dispatchBody)))
	upstreamReq.URL.Path = reqPath
	upstreamReq.URL.RawPath = ""

	rw := newBufferedResponseWriter()
	defer func() {
		if !handoffToBackground {
			rw.release()
		}
	}()

	onUpstreamSuccess := func() {
		if cascadeID == "" {
			return
		}
		// The pre-send invalidation above can race with a stream poll that reads the old state while
		// upstream is still processing the send; drop that again, keep a short fast-poll window, and
		// wake the stream so the user message and run start show up immediately instead of on an idle tick.
		ClearAttentionDismissed(cascadeID, "all")
		ClearTrajectoryCache(cascadeID)
		MarkCascadeMutated(cascadeID, 4*time.Second)
		ClearPendingMessagesCache(cascadeID)
		if supersedesMsgID != "" || supersedesClientID != "" {
			p.RemoveManagedQueueItem(cascadeID, supersedesMsgID, supersedesClientID)
			p.cleanupSupersededQueuedMessage(cascadeID, supersedesMsgID, supersedesClientID, port, token)
		}
		if clientMsgID != "" && p.isClientMessageSuperseded(clientMsgID) {
			// This queued send was edited/deleted/promoted while the upstream call was already in flight:
			// do NOT emit a late "sent" draft tombstone (which would wipe the restored composer draft),
			// and clean up the late-landed upstream queued item.
			p.RemoveManagedQueueItem(cascadeID, "", clientMsgID)
			p.cleanupSupersededQueuedMessage(cascadeID, "", clientMsgID, port, token)
		} else {
			p.MarkDraftSentFromPayloadWithMediaIDs(cascadeID, dispatchBody, hydratedMediaIDs, draftScopeKey)
		}
		p.notifyStreamTouch(cascadeID)
	}

	var upstreamAborted atomic.Bool
	if isEdgeSlowMedia {
		doneCh := make(chan struct{})
		var handedOff atomic.Bool
		go func() {
			defer func() {
				if rec := recover(); rec != nil {
					upstreamAborted.Store(true)
					if rec != http.ErrAbortHandler {
						slog.Error("[Proxy] panic in background SendUserCascadeMessage",
							"cascadeId", shortCascadeID(cascadeID), "panic", rec)
					}
				}
				ownsBg := !handedOff.CompareAndSwap(false, true)
				close(doneCh)
				if ownsBg {
					// Request handler already returned 200 (X-Mgy-Async-Accepted: 1); we own finalization.
					defer upstreamCancel()
					defer rw.release()
					if releaseCloudDraftFn != nil {
						defer releaseCloudDraftFn()
					}
					bgOK := !upstreamAborted.Load() && rw.wroteHeader && rw.statusCode >= 200 && rw.statusCode < 300
					if bgOK {
						onUpstreamSuccess()
						slog.Info("[Proxy] SendUserCascadeMessage completed upstream after relay async-accept",
							"cascadeId", shortCascadeID(cascadeID), "status", rw.statusCode)
					} else {
						if supersedesClientID != "" {
							p.unmarkClientMessageSuperseded(supersedesClientID)
						}
						if clientDedupKey != "" {
							p.releaseMessageDedup(clientDedupKey, clientDedupRecordedAt)
						}
						if hashDedupKey != "" {
							p.releaseMessageDedup(hashDedupKey, hashDedupRecordedAt)
						}
						slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream failed after relay async-accept",
							"cascadeId", shortCascadeID(cascadeID), "wroteHeader", rw.wroteHeader, "status", rw.statusCode, "aborted", upstreamAborted.Load())
					}
				}
			}()
			rp.ServeHTTP(rw, upstreamReq)
		}()

		relayTimer := time.NewTimer(sendUserCascadeRelaySyncCap)
		defer relayTimer.Stop()
		select {
		case <-doneCh:
			// Upstream finished within relay sync cap; continue synchronous response handling below.
		case <-relayTimer.C:
			if handedOff.CompareAndSwap(false, true) {
				handoffToBackground = true
				slog.Info("[Proxy] SendUserCascadeMessage handing off slow media send to background before relay timeout",
					"cascadeId", shortCascadeID(cascadeID), "syncCap", sendUserCascadeRelaySyncCap)
				w.Header().Set("Content-Type", "application/json")
				w.Header().Set("X-Mgy-Async-Accepted", "1")
				w.Header().Set("Content-Length", "2")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("{}"))
				return
			}
			// Upstream finished simultaneously with timer; wait for doneCh and respond synchronously.
			<-doneCh
		}
	} else {
		rp.ServeHTTP(rw, upstreamReq)
	}

	respBody := rw.body.Bytes()
	if upstreamAborted.Load() {
		rw.statusCode = http.StatusBadGateway
		respBody = nil
	} else if rw.wroteHeader && rw.statusCode >= 200 && rw.statusCode < 300 {
		upstreamSucceeded = true
	}
	if upstreamSucceeded {
		onUpstreamSuccess()
	}
	if r.Context().Err() != nil {
		if upstreamSucceeded {
			slog.Info("[Proxy] SendUserCascadeMessage completed upstream after client disconnected",
				"cascadeId", shortCascadeID(cascadeID), "status", rw.statusCode)
		} else {
			slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream failed after client disconnected",
				"cascadeId", shortCascadeID(cascadeID), "wroteHeader", rw.wroteHeader, "status", rw.statusCode)
		}
		return
	}

	// Copy headers from upstream
	for k, vv := range rw.header {
		for _, v := range vv {
			w.Header().Add(k, v)
		}
	}

	if upstreamSucceeded {
		// Ensure ConnectRPC empty responses always return valid JSON "{}"
		// to prevent any client JSONDecoder from crashing on 0-byte data
		if isSpaceOnly(respBody) {
			respBody = []byte("{}")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(len(respBody)))
		w.WriteHeader(rw.statusCode)
		w.Write(respBody)
		if verboseRPC {
			slog.Info("[Proxy] SendUserCascadeMessage upstream success", "status", rw.statusCode, "bodyLen", len(respBody))
		}
	} else if !rw.wroteHeader {
		w.Header().Set(HeaderMgyError, ErrCodeUpstreamProxyError)
		w.WriteHeader(http.StatusBadGateway)
		slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream produced no response", "cascadeId", shortCascadeID(cascadeID))
	} else {
		annotateUpstreamErrorHeader(w.Header(), rw.statusCode, respBody)
		w.WriteHeader(rw.statusCode)
		w.Write(respBody)
		safePreview := truncateUTF8(string(respBody), 256)
		safePreview = logx.SanitizeDiagnosticLine(strings.ReplaceAll(strings.ReplaceAll(safePreview, "\n", " "), "\r", " "))
		slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream error", "status", rw.statusCode, "bodyLen", len(respBody), "bodyPreview", safePreview)
	}
}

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
		http.Error(w, `{"error":"failed to read request body"}`, http.StatusBadRequest)
		return
	}
	defer cleanup()
	r.Body = io.NopCloser(bytes.NewReader(bodyBytes))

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
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
	statusCode int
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

	sw := &statusPassThroughWriter{ResponseWriter: w}
	rp.ServeHTTP(sw, r)

	if sw.statusCode >= 200 && sw.statusCode < 300 {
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
	if isSafeCascadeID {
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
			RecordDeletedCascade(reqData.CascadeID)
			p.liveTextTranslator.PurgeCascade(reqData.CascadeID)
			ClearTrajectoryCache(reqData.CascadeID)
			ClearCascadeMuted(reqData.CascadeID)
			ClearCascadeRevertEpoch(reqData.CascadeID)
			ClearAttentionDismissed(reqData.CascadeID, "all")
			ClearManagedQueueStateForCascade(reqData.CascadeID)
			p.summariesHub.DeleteEntry(reqData.CascadeID)
			p.invalidateProjectsListCache()
			p.notifySideQuestionDeleted(reqData.CascadeID)
			p.MarkDraftDeletedForCascade(reqData.CascadeID)
			// Clean up local files only after upstream confirms deletion.
			cockpit.ArchiveConversationTokens(reqData.CascadeID)
			for _, agDir := range p.antigravityHomeCandidatesFresh() {
				annPath := filepath.Join(agDir, "annotations", reqData.CascadeID+".pbtxt")
				_ = os.Remove(annPath)

				convDir := filepath.Join(agDir, "conversations")
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db"))
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db-wal"))
				_ = os.Remove(filepath.Join(convDir, reqData.CascadeID+".db-shm"))

				brainDir := filepath.Join(agDir, "brain", reqData.CascadeID)
				_ = os.RemoveAll(brainDir)
			}
			slog.Info(fmt.Sprintf("[Proxy] 🗑️ 删除会话: %s", shortCascadeID(reqData.CascadeID)))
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
	var top map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &top); err != nil {
		return true
	}
	rawAnn, ok := top["annotations"]
	if !ok || len(bytes.TrimSpace(rawAnn)) == 0 || bytes.Equal(bytes.TrimSpace(rawAnn), []byte("null")) {
		return false
	}
	var ann map[string]json.RawMessage
	if err := json.Unmarshal(rawAnn, &ann); err != nil {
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
			Title            string  `json:"title"`
			MarkedAsUnread   *bool   `json:"markedAsUnread,omitempty"`
			LastUserViewTime string  `json:"lastUserViewTime,omitempty"`
			Pinned           *bool   `json:"pinned,omitempty"`
			Archived         *bool   `json:"archived,omitempty"`
			Starred          *bool   `json:"starred,omitempty"`
			ProjectID        *string `json:"projectId,omitempty"`
			PermissionPreset *string `json:"permissionPreset,omitempty"`
		} `json:"annotations"`
		MergeAnnotations *bool `json:"mergeAnnotations,omitempty"`
	}
	if err := json.Unmarshal(bodyBytes, &payload); err == nil {
		if config.GetDisableTurbo() && payload.Annotations.PermissionPreset != nil && isTurboOrAutoRunMode(*payload.Annotations.PermissionPreset) {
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
		agHomeDir := p.resolveAntigravityHomeDir()
		if title != "" && title != "未命名会话" {
			for _, cid := range activeIDs {
				if cid != "" {
					setCachedCascadeTitle(cid, title)
					writeAnnotationTitleInDir(agHomeDir, cid, title)
					p.MarkConversationTitleUserEdited(cid, title)
				}
			}
		}

		if payload.Annotations.Pinned != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationPinnedInDir(agHomeDir, cid, *payload.Annotations.Pinned)
				}
			}
			p.SyncPinnedConversationFromAnnotation(activeIDs, *payload.Annotations.Pinned)
			p.invalidateAllTrajectories()
		}

		if payload.Annotations.Archived != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationArchivedInDir(agHomeDir, cid, *payload.Annotations.Archived)
					if *payload.Annotations.Archived {
						p.notifyCascadeAlertCleared(cid, "archived", "COMPLETED")
					}
				}
			}
			p.invalidateAllTrajectories()
		}

		if payload.Annotations.Starred != nil {
			for _, cid := range activeIDs {
				if cid != "" {
					writeAnnotationStarredInDir(agHomeDir, cid, *payload.Annotations.Starred)
				}
			}
			p.invalidateAllTrajectories()
		}

		if payload.Annotations.ProjectID != nil {
			p.invalidateProjectsListCache()
			p.invalidateAllTrajectories()
		}

		var pendingPermPreset *string
		if payload.Annotations.PermissionPreset != nil {
			v := strings.TrimSpace(*payload.Annotations.PermissionPreset)
			pendingPermPreset = &v
		}

		var effectiveReadViewTime time.Time
		isReadStateMutation := payload.Annotations.MarkedAsUnread != nil || strings.TrimSpace(payload.Annotations.LastUserViewTime) != ""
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
		isTitleMutation := title != "" && title != "未命名会话"
		if pendingPermPreset != nil || isReadStateMutation || isTitleMutation {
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
					upPreset := upstreamPresetForCanonicalMode(*pendingPermPreset)
					for _, cid := range activeIDs {
						if cid != "" {
							writeAnnotationPermissionPresetInDir(agHomeDir, cid, upPreset)
							ObserveUpstreamCascadePermissionPreset(cid, upPreset)
							stripCachedCascadePermissionConfig(cid)
							ClearTrajectoryCache(cid)
						}
					}
				}
				if isTitleMutation {
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						p.summariesHub.PatchEntryTitle(port, cid, title)
						MarkCascadeMutated(cid, 4*time.Second)
						invalidateAnnotationCache(cid)
					}
				}
				if isReadStateMutation {
					for _, cid := range activeIDs {
						if cid == "" {
							continue
						}
						p.summariesHub.PatchEntryReadState(port, cid, effectiveReadViewTime, payload.Annotations.MarkedAsUnread)
						MarkCascadeMutated(cid, 4*time.Second)
						invalidateAnnotationCache(cid)
					}
				}
				p.invalidateAllTrajectories()
				if isReadStateMutation || isTitleMutation {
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

	writeAnnotationArchivedInDir(p.resolveAntigravityHomeDir(), cascadeID, archived)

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
	TrajectoryID      string             `json:"trajectoryId"`
	StepIndex         int                `json:"stepIndex"`
	ExpectedStepIndex *int               `json:"expectedStepIndex,omitempty"`
	Type              string             `json:"type"` // "permission", "ask_question", "file_permission", "run_command"
	OptionID          string             `json:"optionId,omitempty"`
	Scope             int                `json:"scope,omitempty"`
	Allow             bool               `json:"allow"`
	WriteInResponse   string             `json:"writeInResponse,omitempty"`
	Skipped           bool               `json:"skipped"`
	Target            string             `json:"target,omitempty"`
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

	type userInteractionPayload struct {
		TrajectoryID        string                 `json:"trajectoryId"`
		StepIndex           int                    `json:"stepIndex"`
		Permission          map[string]interface{} `json:"permission,omitempty"`
		FilePermission      map[string]interface{} `json:"filePermission,omitempty"`
		AskQuestion         map[string]interface{} `json:"askQuestion,omitempty"`
		RunCommand          map[string]interface{} `json:"runCommand,omitempty"`
		ApprovalInteraction map[string]interface{} `json:"approvalInteraction,omitempty"`
		Mcp                 map[string]interface{} `json:"mcp,omitempty"`
		Elicitation         map[string]interface{} `json:"elicitation,omitempty"`
	}

	type rpcRequest struct {
		CascadeID   string                 `json:"cascadeId"`
		Interaction userInteractionPayload `json:"interaction"`
	}

	interaction := userInteractionPayload{
		TrajectoryID: req.TrajectoryID,
		StepIndex:    req.StepIndex,
	}

	switch req.Type {
	case "permission":
		allow := req.Allow
		scope := req.Scope
		denyReason := ""
		if req.Skipped {
			allow = false
		} else if req.OptionID == "5" || !req.Allow {
			allow = false
			denyReason = req.WriteInResponse
		} else {
			allow = true
			if scope <= 0 {
				scope = 1
			}
		}
		interaction.Permission = map[string]interface{}{
			"allow":               allow,
			"scope":               scope,
			"userDenyInstruction": denyReason,
			"editedTarget":        req.Target,
		}

	case "file_permission":
		allow := req.Allow
		scope := req.Scope
		if req.Skipped || req.OptionID == "5" || !req.Allow {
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
		action, contentJSON := p.buildElicitationResponse(req, port, token)
		elicit := map[string]interface{}{
			"action": action,
		}
		if contentJSON != "" {
			elicit["contentJson"] = contentJSON
		}
		interaction.Elicitation = elicit

	default:
		interaction.Permission = map[string]interface{}{
			"allow":               req.Allow && !req.Skipped,
			"scope":               req.Scope,
			"userDenyInstruction": req.WriteInResponse,
		}
	}

	rpcReq := rpcRequest{
		CascadeID:   req.CascadeID,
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

	// Invalidate cache immediately so next poll and stream capture the new active state
	ClearAttentionDismissed(req.CascadeID, "interaction")
	ClearTrajectoryCache(req.CascadeID)
	MarkCascadeMutated(req.CascadeID, 4*time.Second)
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
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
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
