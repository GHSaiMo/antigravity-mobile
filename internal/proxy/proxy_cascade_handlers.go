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
	"strconv"
	"strings"
	"sync/atomic"
	"time"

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
	isCompactSend := false
	compactPreSteps := 0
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
		// Defer MarkAttachmentsSentInInbox until after validateAndNormalizeInlineMediaImages succeeds.
		attachmentsApplied, hMediaIDs, attErr := applyAttachmentsToMessageDetailedForLang(rawMap, false, resolveRequestUILang(r))
		hydratedMediaIDs = hMediaIDs
		if attErr != nil {
			slog.Warn("[Proxy] SendUserCascadeMessage attachment resolution failed", "err", attErr)
			if cloudDraftHydrated && errors.Is(attErr, ErrAttachmentNotFoundInInbox) {
				// Cloud draft referenced an attachment already pruned from host Inbox: return 409 draft_stale
				// so clients transparently fall back to the full payload instead of failing hard with HTTP 400.
				w.Header().Set(HeaderMgyError, ErrCodeDraftStale)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusConflict)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"code":  ErrCodeDraftStale,
					"error": attErr.Error(),
				})
				return
			}
			writeAttachmentError(w, http.StatusBadRequest, ErrCodeInvalidAttachments, attErr.Error())
			return
		}

		// Antigravity 2.36.0 parity: reject corrupt or truncated inline images before forwarding
		// upstream so a bad image cannot poison subsequent turns in the conversation, and
		// normalize mislabeled raster MIME types to match actual magic bytes.
		inlineMediaNormalized, imgErr := validateAndNormalizeInlineMediaImages(rawMap)
		if imgErr != nil {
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

		// Pure-media prompt normalization (Antigravity CLI 1.6.1 parity):
		// Older mobile clients (e.g. Android <= 1.3.8) send items=[{"text":""}] alongside media[]/images[]
		// when sending images without text. Strip blank-only text items so upstream receives clean items=[].
		blankMediaItemsStripped := stripBlankTextItemsForMediaOnly(rawMap)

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
		rawScopeNormalized, rawScopeErr := validateRawScopeItemsWithChanged(rawMap)
		if rawScopeErr != nil {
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
		// Inject native clientMessageId (Antigravity 2.30+) for all valid client message IDs.
		// Never inject proprietary tags (e.g. mgy-client:) into upstream user_input.tags.
		clientIDApplied := applyClientMessageID(rawMap, clientMsgID)
		isCompactSend = isPureCompactRawPayload(rawMap)
		if isCompactSend {
			compactPreSteps = p.cachedCascadeStepCount(cascadeID)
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
		needsModification := targetModel != "" || hasModel || hasCfgRaw || hasCascadeCfg || hasText || attachmentsApplied || inlineMediaNormalized || slashApplied || clientIDApplied || imagesDropped || contextItemsApplied || rawScopeNormalized || cloudDraftHydrated || cloudDraftStripped || draftScopeKeyStripped || blankMediaItemsStripped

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

	var manualCompactToken uint64
	if isCompactSend && cascadeID != "" {
		manualCompactToken = p.MarkManualCompactInFlight(cascadeID, compactPreSteps, time.Now())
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
						if manualCompactToken != 0 {
							p.AbortManualCompactInFlight(cascadeID, manualCompactToken)
						}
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
	} else if manualCompactToken != 0 {
		p.AbortManualCompactInFlight(cascadeID, manualCompactToken)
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
		if rw.statusCode >= http.StatusBadRequest && isModelUnavailableErrorText(string(respBody)) {
			p.TriggerModelAndTierRecheck("send_model_error")
		}
		w.WriteHeader(rw.statusCode)
		w.Write(respBody)
		safePreview := truncateUTF8(string(respBody), 256)
		safePreview = logx.SanitizeDiagnosticLine(strings.ReplaceAll(strings.ReplaceAll(safePreview, "\n", " "), "\r", " "))
		slog.Warn("⚠️  [Proxy] SendUserCascadeMessage upstream error", "status", rw.statusCode, "bodyLen", len(respBody), "bodyPreview", safePreview)
	}
}

// stripBlankTextItemsForMediaOnly normalizes pure-media prompts from older mobile clients
// (e.g. Android <= 1.3.8) that emit items=[{"text":""}] (and/or empty "text":"") alongside
// non-empty media[]/images[]. Upstream Antigravity / AGY CLI 1.6.1 expects clean items=[]
// for media-only turns.
func stripBlankTextItemsForMediaOnly(rawMap map[string]interface{}) bool {
	hasMedia := false
	if media, ok := rawMap["media"].([]interface{}); ok && len(media) > 0 {
		hasMedia = true
	} else if images, ok := rawMap["images"].([]interface{}); ok && len(images) > 0 {
		hasMedia = true
	}
	if !hasMedia {
		return false
	}
	modified := false
	if items, ok := rawMap["items"].([]interface{}); ok && len(items) > 0 {
		allBlankText := true
		for _, it := range items {
			m, ok := it.(map[string]interface{})
			if !ok || len(m) != 1 {
				allBlankText = false
				break
			}
			txt, ok := m["text"].(string)
			if !ok || strings.TrimSpace(txt) != "" {
				allBlankText = false
				break
			}
		}
		if allBlankText {
			rawMap["items"] = []interface{}{}
			modified = true
		}
	}
	if txt, ok := rawMap["text"].(string); ok && strings.TrimSpace(txt) == "" {
		delete(rawMap, "text")
		modified = true
	}
	return modified
}
