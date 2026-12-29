package proxy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"
)

const (
	LocalSendModeQueue     = "queue"
	LocalSendModeInterrupt = "interrupt"
	LocalSendModeAuto      = "auto"

	deliveryStrategyUnspecified    = 0
	deliveryStrategyNextInvocation = 1
	deliveryStrategyWhenIdle       = 2
)

// LocalSendRequest describes a local admin cross-session message dispatch request.
type LocalSendRequest struct {
	ConversationID string
	Message        string
	Mode           string
}

// LocalSendResult summarizes an accepted local admin SendUserCascadeMessage call.
type LocalSendResult struct {
	ConversationID       string `json:"conversation_id"`
	Mode                 string `json:"mode"`
	DeliveryStrategy     int    `json:"delivery_strategy"`
	DeliveryStrategyName string `json:"delivery_strategy_name"`
	Delivery             string `json:"delivery"`
	TargetStatus         string `json:"target_status"`
	ClientMessageID      string `json:"client_message_id,omitempty"`
	MessageBytes         int    `json:"message_bytes"`
}

// NormalizeLocalSendMode validates and canonicalizes a send mode ("queue", "interrupt", or "auto").
func NormalizeLocalSendMode(raw string) (string, error) {
	mode := strings.ToLower(strings.TrimSpace(raw))
	if mode == "" {
		return LocalSendModeQueue, nil
	}
	switch mode {
	case LocalSendModeQueue, LocalSendModeInterrupt, LocalSendModeAuto:
		return mode, nil
	default:
		return "", fmt.Errorf("invalid mode %q (expected queue, interrupt, or auto)", raw)
	}
}

// ResolveLocalSendDeliveryStrategy computes the upstream deliveryStrategy enum value, name,
// and human-readable delivery action for the given mode and observed target conversation status.
// When targetStatus is active (RUNNING, WAITING_FOR_USER, BUSY, TASK_RUNNING) or unknown ("", e.g.
// trajectory probe timed out), auto mode fails safe to WHEN_IDLE and delivery reports non-direct.
func ResolveLocalSendDeliveryStrategy(mode string, targetStatus string) (strategy int, strategyName string, delivery string) {
	trimmedStatus := strings.TrimSpace(targetStatus)
	isBusyOrUnknown := trimmedStatus == "" || isActiveInteractionRunStatus(trimmedStatus)
	switch mode {
	case LocalSendModeInterrupt:
		if isBusyOrUnknown {
			return deliveryStrategyNextInvocation, "NEXT_INVOCATION", "interrupted"
		}
		return deliveryStrategyNextInvocation, "NEXT_INVOCATION", "direct"
	case LocalSendModeAuto:
		if isBusyOrUnknown {
			return deliveryStrategyWhenIdle, "WHEN_IDLE", "queued"
		}
		return deliveryStrategyUnspecified, "UNSPECIFIED", "direct"
	default: // LocalSendModeQueue
		if isBusyOrUnknown {
			return deliveryStrategyWhenIdle, "WHEN_IDLE", "queued"
		}
		return deliveryStrategyWhenIdle, "WHEN_IDLE", "direct"
	}
}

// ProbeLocalConversationExists checks whether conversationID exists on this proxy's active upstream
// (reusing the short-lived trajectory cache so an immediate SendLocalCascadeMessage avoids a duplicate RPC).
func (p *Proxy) ProbeLocalConversationExists(ctx context.Context, conversationID string) bool {
	if p == nil {
		return false
	}
	cid := strings.TrimSpace(conversationID)
	if cid == "" || IsDeletedCascade(cid) {
		return false
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return false
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	resp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(probeCtx, cid, port, token, 2*time.Second)
	return err == nil && resp != nil
}

func newLocalSendClientMessageID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("mgy-send-%d", time.Now().UnixNano())
	}
	return "mgy-send-" + hex.EncodeToString(b[:])
}

// SendLocalCascadeMessage dispatches a plain-text message to an existing conversation on the
// active Antigravity language_server while preserving the target session's active model and
// cascadeConfig (and stripping stale permission snapshots).
func (p *Proxy) SendLocalCascadeMessage(ctx context.Context, req LocalSendRequest) (*LocalSendResult, int, string, error) {
	if p == nil {
		return nil, http.StatusServiceUnavailable, "upstream_offline", fmt.Errorf("proxy is unavailable")
	}
	cid := strings.TrimSpace(req.ConversationID)
	if cid == "" {
		return nil, http.StatusBadRequest, "invalid_args", fmt.Errorf("conversation_id is required")
	}
	if strings.TrimSpace(req.Message) == "" {
		return nil, http.StatusBadRequest, "invalid_args", fmt.Errorf("message is required")
	}
	mode, err := NormalizeLocalSendMode(req.Mode)
	if err != nil {
		return nil, http.StatusBadRequest, "invalid_args", err
	}
	if IsDeletedCascade(cid) {
		return nil, http.StatusNotFound, "not_found", fmt.Errorf("conversation %q has been deleted", cid)
	}

	port, token, _ := p.ensureActiveUpstream(ctx)
	if port <= 0 {
		return nil, http.StatusServiceUnavailable, "upstream_offline", fmt.Errorf("no active Antigravity upstream")
	}

	// Probe target conversation state and executor cascadeConfig so we know whether it is
	// currently running and preserve its active model without overriding user settings.
	targetStatus := ""
	var trajResp *upstreamTrajectoryResp
	probeCtx, probeCancel := context.WithTimeout(ctx, 5*time.Second)
	if resp, probeErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(probeCtx, cid, port, token, 2*time.Second); probeErr == nil && resp != nil {
		trajResp = resp
		targetStatus = strings.TrimSpace(resp.Status)
	}
	probeCancel()

	strategy, strategyName, delivery := ResolveLocalSendDeliveryStrategy(mode, targetStatus)
	clientMsgID := newLocalSendClientMessageID()

	payload := map[string]interface{}{
		"cascadeId": cid,
		"items": []interface{}{
			map[string]interface{}{
				"text": req.Message,
			},
		},
		"metadata": map[string]interface{}{},
	}
	if strategy > 0 {
		payload["deliveryStrategy"] = strategy
	}
	applyClientMessageID(payload, clientMsgID)

	// Preserve the target session's own active model & cascadeConfig without bleeding
	// unrelated conversations' global lastKnownConfig into this target session.
	p.ensureLiveModels(ctx)
	targetModel, cfgBytes := GetCascadeModel(cid)
	targetModel = strings.TrimSpace(targetModel)
	if len(cfgBytes) == 0 && trajResp != nil {
		metas := trajResp.Trajectory.ExecutorMetadatas
		for i := len(metas) - 1; i >= 0; i-- {
			cfg := metas[i].CascadeConfig
			if len(cfg) > 0 && string(cfg) != "null" && string(cfg) != "{}" {
				cfgBytes = stripPermissionFieldsFromCascadeConfigBytes(cfg)
				break
			}
		}
	}

	isCLI := p.IsCLIUpstream()
	allowSynth := p.allowSyntheticOrchestrator()
	var cfgObj interface{}
	if len(cfgBytes) > 0 {
		_ = json.Unmarshal(cfgBytes, &cfgObj)
	}
	if targetModel != "" {
		resolved := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
		if resolved.Enum != "" {
			canon := resolved.CanonicalName
			if canon == "" {
				canon = targetModel
			}
			cfgObj = applyModelToCascadeConfigForMode(cfgObj, resolved.Enum, canon, allowSynth)
		}
	} else if cfgObj != nil {
		if patched, _, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, cid, "LocalAdminSend", isCLI); changed {
			cfgObj = patched
		}
	}
	if cfgObj != nil {
		cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
		payload["cascadeConfig"] = cfgObj
		applyOrchestratorAgentSpec(payload, cfgObj)
	}

	// Explicit new user message clears any revert-induced managed queue pause.
	p.ResumeManagedQueueForRevert(cid)

	// Respect Gateway Managed Queue FIFO order when managed queuing is active for this cascade
	// (e.g. mobile/web already queued WHEN_IDLE messages); never bypass existing managed items
	// unless caller explicitly requested interrupt mode.
	if mode != LocalSendModeInterrupt && shouldHoldInManagedQueue(p, cid, payload, false) {
		p.EnqueueManagedQueueItem(cid, clientMsgID, targetModel, payload)
		ClearAttentionDismissed(cid, "all")
		p.notifyStreamTouch(cid)
		p.TryDispatchManagedQueueAsync(cid, nil)
		slog.Info("[LocalSend] Enqueued local cross-session message into gateway managed queue",
			"cascadeId", shortCascadeID(cid),
			"mode", mode,
			"targetStatus", targetStatus,
			"bytes", len(req.Message),
		)
		return &LocalSendResult{
			ConversationID:       cid,
			Mode:                 mode,
			DeliveryStrategy:     deliveryStrategyWhenIdle,
			DeliveryStrategyName: "WHEN_IDLE",
			Delivery:             "queued",
			TargetStatus:         targetStatus,
			ClientMessageID:      clientMsgID,
			MessageBytes:         len(req.Message),
		}, http.StatusOK, "", nil
	}

	sendCtx, sendCancel := context.WithTimeout(ctx, sendUserCascadeUpstreamTimeout)
	defer sendCancel()
	respRaw, statusCode, sendErr := p.callUpstreamRPCLong(sendCtx, "SendUserCascadeMessage", payload)
	if sendErr != nil {
		slog.Warn("[LocalSend] SendUserCascadeMessage failed", "cascadeId", shortCascadeID(cid), "mode", mode, "err", sendErr)
		return nil, http.StatusBadGateway, "network_error", fmt.Errorf("upstream SendUserCascadeMessage failed: %w", sendErr)
	}
	if statusCode < 200 || statusCode >= 300 {
		classified := classifyUpstreamErrorHeader(statusCode, respRaw)
		detail := strings.TrimSpace(extractConnectErrorMessage(respRaw, fmt.Sprintf("upstream returned HTTP %d", statusCode)))
		slog.Warn("[LocalSend] SendUserCascadeMessage returned non-2xx", "cascadeId", shortCascadeID(cid), "mode", mode, "status", statusCode, "classified", classified, "detail", detail)
		switch {
		case statusCode == http.StatusNotFound || classified == ErrCodeUpstreamNotFound:
			return nil, http.StatusNotFound, "not_found", fmt.Errorf("conversation not found: %s", detail)
		case statusCode == http.StatusTooManyRequests:
			return nil, http.StatusTooManyRequests, "rate_limited", fmt.Errorf("upstream rate limited: %s", detail)
		case statusCode == http.StatusBadRequest:
			return nil, http.StatusBadRequest, "invalid_args", fmt.Errorf("upstream rejected message: %s", detail)
		case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
			return nil, statusCode, "unauthorized", fmt.Errorf("upstream authorization failed: %s", detail)
		default:
			return nil, http.StatusBadGateway, "internal_error", fmt.Errorf("upstream returned HTTP %d: %s", statusCode, detail)
		}
	}

	ClearAttentionDismissed(cid, "all")
	ClearTrajectoryCache(cid)
	ClearPendingMessagesCache(cid)
	MarkCascadeMutated(cid, 4*time.Second)
	p.notifyStreamTouch(cid)

	slog.Info("[LocalSend] Dispatched local cross-session message",
		"cascadeId", shortCascadeID(cid),
		"mode", mode,
		"strategy", strategyName,
		"delivery", delivery,
		"targetStatus", targetStatus,
		"bytes", len(req.Message),
	)

	return &LocalSendResult{
		ConversationID:       cid,
		Mode:                 mode,
		DeliveryStrategy:     strategy,
		DeliveryStrategyName: strategyName,
		Delivery:             delivery,
		TargetStatus:         targetStatus,
		ClientMessageID:      clientMsgID,
		MessageBytes:         len(req.Message),
	}, http.StatusOK, "", nil
}
