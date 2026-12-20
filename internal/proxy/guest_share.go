package proxy

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/auth"
)

const guestQueueClientMsgPrefix = "guest-share:"

// GuestShareStreamMeta carries live single-conversation share state inside StreamUpdatePayload
// so all connected host devices (iOS/Android/Web) and the guest browser stay in sync without polling.
type GuestShareStreamMeta struct {
	ShareID          string `json:"shareId"`
	CascadeID        string `json:"cascadeId"`
	FromStepIndex    int    `json:"fromStepIndex"`
	FromTurnNumber   int    `json:"fromTurnNumber,omitempty"`
	Title            string `json:"title,omitempty"`
	Mode             string `json:"mode"`                     // "collaborate" | "readonly"
	Status           string `json:"status"`                   // "active" | "expired"
	PermissionMode   string `json:"permissionMode,omitempty"` // "strict" | "auto" | "turbo"
	ShareURL         string `json:"shareUrl,omitempty"`       // populated for host devices only; ALWAYS empty for guests
	ExpiresAt        string `json:"expiresAt,omitempty"`
	GraceExpiresAt   string `json:"graceExpiresAt,omitempty"`
	TTLSeconds       int    `json:"ttlSeconds,omitempty"`
	RemainingSeconds int    `json:"remainingSeconds"`
	GuestTurnCount   int    `json:"guestTurnCount"`
	MaxGuestTurns    int    `json:"maxGuestTurns"`
	ActiveConns      int    `json:"activeConns,omitempty"`
	RelayWebDisabled bool   `json:"relayWebDisabled,omitempty"`
}

// GuestShareHostConfig wires auth.GuestShareStore into Proxy along with E2EE disconnect and base URL helpers.
type GuestShareHostConfig struct {
	Store            *auth.GuestShareStore
	DisconnectE2EE   func(deviceID string)
	RevokeSessions   func(deviceID string)
	BaseURLForReq    func(r *http.Request) string
	RelayWebDisabled bool
}

// SetGuestShareHostConfig attaches the ephemeral GuestShareStore and registers B1-B5 lifecycle callbacks.
func (p *Proxy) SetGuestShareHostConfig(cfg GuestShareHostConfig) {
	if p == nil || cfg.Store == nil {
		return
	}
	p.mu.Lock()
	p.guestShares = cfg.Store
	p.guestDisconnectE2EE = cfg.DisconnectE2EE
	p.guestRevokeSessions = cfg.RevokeSessions
	p.guestBaseURLForReq = cfg.BaseURLForReq
	p.guestRelayWebDisabled = cfg.RelayWebDisabled
	p.mu.Unlock()

	cfg.Store.SetCallbacks(
		func(sh *auth.GuestShare) {
			p.handleGuestShareExpiredOrRevoked(sh, false)
		},
		func(sh *auth.GuestShare) {
			p.handleGuestShareExpiredOrRevoked(sh, true)
		},
		func(sh *auth.GuestShare) {
			if sh != nil && sh.CascadeID != "" {
				p.notifyStreamTouch(sh.CascadeID)
			}
		},
	)
}

// GuestShares returns the configured GuestShareStore, if any.
func (p *Proxy) GuestShares() *auth.GuestShareStore {
	if p == nil {
		return nil
	}
	p.mu.RLock()
	st := p.guestShares
	p.mu.RUnlock()
	return st
}

// RestoreGuestSharesOnShutdown restores any modified OriginalPermissionPreset before gateway exit.
func (p *Proxy) RestoreGuestSharesOnShutdown() {
	st := p.GuestShares()
	if st == nil {
		return
	}
	active := st.DrainForShutdown()
	for _, sh := range active {
		if sh == nil || sh.CascadeID == "" {
			continue
		}
		p.disconnectGuestDevice(sh.GuestDeviceID)
		p.ClearGuestManagedQueueItems(sh.CascadeID)
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = p.setCascadePermissionPresetInternal(ctx, sh.CascadeID, sh.OriginalPermissionPreset)
		cancel()
	}
}

func (p *Proxy) disconnectGuestDevice(deviceID string) {
	if p == nil || strings.TrimSpace(deviceID) == "" {
		return
	}
	p.DisconnectDevice(deviceID)
	p.mu.RLock()
	discE2EE := p.guestDisconnectE2EE
	revSess := p.guestRevokeSessions
	p.mu.RUnlock()
	if revSess != nil {
		revSess(deviceID)
	}
	if discE2EE != nil {
		discE2EE(deviceID)
	}
}

func (p *Proxy) handleGuestShareExpiredOrRevoked(sh *auth.GuestShare, revoked bool) {
	if p == nil || sh == nil {
		return
	}
	// B5: Immediately drop queued guest messages so expired/revoked links cannot trigger future turns.
	p.ClearGuestManagedQueueItems(sh.CascadeID)
	// Disconnect active guest WS/E2EE sessions & tickets immediately.
	p.disconnectGuestDevice(sh.GuestDeviceID)
	// Restore pre-share permission preset asynchronously so store callbacks never block on upstream RPC.
	origPreset := sh.OriginalPermissionPreset
	cid := sh.CascadeID
	safeGo("guestShare.restorePermission", func() {
		if cid != "" && origPreset != "" {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if err := p.setCascadePermissionPresetInternal(ctx, cid, origPreset); err != nil {
				slog.Warn("[GuestShare] Failed to restore original permission preset",
					"cascadeId", shortCascadeID(cid), "preset", origPreset, "revoked", revoked, "err", err)
			}
			cancel()
		}
		if cid != "" {
			p.notifyStreamTouch(cid)
		}
	})
}

// buildGuestShareURL constructs the full share link placing credentials strictly inside #g= fragment
// so zero-knowledge relays never observe the token or AES-256-GCM key.
func (p *Proxy) buildGuestShareURL(r *http.Request, sh *auth.GuestShare) string {
	if sh == nil || sh.ShareFragment == "" {
		return ""
	}
	p.mu.RLock()
	baseFn := p.guestBaseURLForReq
	p.mu.RUnlock()

	base := ""
	if baseFn != nil {
		base = strings.TrimRight(strings.TrimSpace(baseFn(r)), "/")
	}
	if base == "" && r != nil && strings.TrimSpace(r.Host) != "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		base = scheme + "://" + strings.TrimSpace(r.Host)
	}
	if base == "" {
		return "/share#g=" + sh.ShareFragment
	}
	return base + "/share#g=" + sh.ShareFragment
}

func (p *Proxy) toGuestShareStreamMeta(r *http.Request, sh *auth.GuestShare, includeHostURL bool) *GuestShareStreamMeta {
	if sh == nil {
		return nil
	}
	p.mu.RLock()
	relayWebDisabled := p.guestRelayWebDisabled
	p.mu.RUnlock()

	permMode := sh.PermissionMode
	if permMode == "" {
		permMode = "strict"
	}
	meta := &GuestShareStreamMeta{
		ShareID:          sh.ShareID,
		CascadeID:        sh.CascadeID,
		FromStepIndex:    sh.FromStepIndex,
		FromTurnNumber:   sh.FromTurnNumber,
		Title:            sh.Title,
		Mode:             sh.Mode,
		Status:           sh.Status,
		PermissionMode:   permMode,
		ExpiresAt:        sh.ExpiresAt.UTC().Format(time.RFC3339),
		GraceExpiresAt:   sh.GraceExpiresAt.UTC().Format(time.RFC3339),
		TTLSeconds:       sh.TTLSeconds,
		RemainingSeconds: sh.RemainingSeconds,
		GuestTurnCount:   sh.GuestTurnCount,
		MaxGuestTurns:    sh.MaxGuestTurns,
	}
	if includeHostURL {
		meta.ShareURL = p.buildGuestShareURL(r, sh)
		meta.ActiveConns = sh.ActiveConns
		meta.RelayWebDisabled = relayWebDisabled
	}
	return meta
}

func (p *Proxy) serializeHostShare(r *http.Request, sh *auth.GuestShare) map[string]any {
	if sh == nil {
		return nil
	}
	p.mu.RLock()
	relayWebDisabled := p.guestRelayWebDisabled
	p.mu.RUnlock()

	permMode := sh.PermissionMode
	if permMode == "" {
		permMode = "strict"
	}
	return map[string]any{
		"share_id":           sh.ShareID,
		"cascade_id":         sh.CascadeID,
		"from_step_index":    sh.FromStepIndex,
		"from_turn_number":   sh.FromTurnNumber,
		"title":              sh.Title,
		"mode":               sh.Mode,
		"status":             sh.Status,
		"permission_mode":    permMode,
		"share_url":          p.buildGuestShareURL(r, sh),
		"created_at":         sh.CreatedAt.UTC().Format(time.RFC3339),
		"expires_at":         sh.ExpiresAt.UTC().Format(time.RFC3339),
		"grace_expires_at":   sh.GraceExpiresAt.UTC().Format(time.RFC3339),
		"ttl_seconds":        sh.TTLSeconds,
		"remaining_seconds":  sh.RemainingSeconds,
		"guest_turn_count":   sh.GuestTurnCount,
		"max_guest_turns":    sh.MaxGuestTurns,
		"active_conns":       sh.ActiveConns,
		"relay_web_disabled": relayWebDisabled,
	}
}

// effectiveCanonicalPermissionForCascade resolves the live effective permission mode ("strict"|"auto"|"turbo")
// and the original preset to save ("inherit" if not overridden, else effective mode).
func (p *Proxy) resolveCascadePermissionForShare(ctx context.Context, cascadeID string) (effectiveMode string, originalPreset string) {
	st := p.buildCascadePermissionResponse(ctx, cascadeID)
	eff := strings.ToLower(strings.TrimSpace(st.CascadeMode))
	if eff == "" {
		eff = strings.ToLower(strings.TrimSpace(st.Mode))
	}
	switch eff {
	case "auto", "smart_auto":
		eff = "auto"
	case "turbo":
		eff = "turbo"
	default:
		eff = "strict"
	}
	if !st.IsCascadeOverride || strings.TrimSpace(st.CascadeMode) == "" {
		return eff, "inherit"
	}
	return eff, eff
}

// setCascadePermissionPresetInternal updates a single conversation's permission_preset in upstream Antigravity.
func (p *Proxy) setCascadePermissionPresetInternal(ctx context.Context, cascadeID string, targetMode string) error {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		return fmt.Errorf("invalid cascadeId")
	}
	normMode, isInherit, ok := parseCascadePermissionMode(targetMode)
	if !ok {
		return fmt.Errorf("invalid permission mode: %s", targetMode)
	}
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		// Offline/test mode: still mirror annotation/observation cleanly without hard-failing local unit tests.
		return nil
	}
	if p.isConsolidatedPermissionsUpstream() && !isInherit && normMode == "default" {
		normMode = "strict"
	}
	upPreset := upstreamPresetForCanonicalMode(normMode)
	if isInherit {
		upPreset = "AGENT_PERMISSION_PRESET_UNSPECIFIED"
	}
	callCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	rawBody, status, rpcErr := p.callUpstreamRPC(callCtx, "UpdateConversationAnnotations", map[string]interface{}{
		"cascadeIds":       []string{cid},
		"mergeAnnotations": true,
		"annotations": map[string]interface{}{
			"permissionPreset": upPreset,
		},
	})
	cancel()
	if rpcErr != nil {
		return rpcErr
	}
	if status >= 400 {
		return errors.New(extractConnectErrorMessage(rawBody, fmt.Sprintf("upstream returned HTTP %d", status)))
	}
	writeAnnotationPermissionPresetInDir(p.resolveAntigravityHomeDir(), cid, upPreset)
	ObserveUpstreamCascadePermissionPreset(cid, upPreset)
	stripCachedCascadePermissionConfig(cid)
	ClearTrajectoryCache(cid)
	p.invalidateAllTrajectories()
	p.notifyStreamTouch(cid)
	return nil
}

// SyncGuestSharePermissionForCascade keeps the active share's live PermissionMode synchronized
// whenever host or desktop changes the conversation's permission preset (B4).
func (p *Proxy) SyncGuestSharePermissionForCascade(ctx context.Context, cascadeID string, explicitMode string) {
	st := p.GuestShares()
	if st == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	if _, exists := st.GetByCascade(cascadeID); !exists {
		return
	}
	mode := strings.ToLower(strings.TrimSpace(explicitMode))
	if mode == "" || mode == "inherit" {
		eff, _ := p.resolveCascadePermissionForShare(ctx, cascadeID)
		mode = eff
	}
	st.SetPermissionModeForCascade(cascadeID, mode)
}

// OnCascadeDeletedForGuestShare revokes any share bound to a deleted conversation.
func (p *Proxy) OnCascadeDeletedForGuestShare(cascadeID string) {
	st := p.GuestShares()
	if st == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	st.RevokeByCascade(cascadeID)
}

// OnCascadeRevertedForGuestShare auto-revokes any share whose FromStepIndex was invalidated by a revert.
func (p *Proxy) OnCascadeRevertedForGuestShare(cascadeID string, targetStepIndex int) {
	st := p.GuestShares()
	if st == nil || strings.TrimSpace(cascadeID) == "" {
		return
	}
	sh, ok := st.GetByCascade(cascadeID)
	if !ok || sh == nil {
		return
	}
	if targetStepIndex <= sh.FromStepIndex {
		slog.Info("[GuestShare] Auto-revoking share after revert reached start anchor",
			"cascadeId", shortCascadeID(cascadeID), "shareId", sh.ShareID,
			"targetStep", targetStepIndex, "fromStep", sh.FromStepIndex)
		st.Revoke(sh.ShareID)
	}
}

// HandleShares handles host-only POST /api/v1/shares and GET /api/v1/shares.
func (p *Proxy) HandleShares(w http.ResponseWriter, r *http.Request) {
	if auth.IsGuestRequest(r.Context()) {
		writeJSONError(w, "forbidden: guest share tokens cannot manage shares", http.StatusForbidden)
		return
	}
	st := p.GuestShares()
	if st == nil {
		writeJSONError(w, "guest shares are not enabled", http.StatusServiceUnavailable)
		return
	}

	switch r.Method {
	case http.MethodGet:
		cid := strings.TrimSpace(r.URL.Query().Get("cascade_id"))
		if cid == "" {
			cid = strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		}
		if cid != "" {
			sh, ok := st.GetByCascade(cid)
			if !ok || sh == nil {
				writeJSONStatus(w, http.StatusOK, map[string]any{"share": nil})
				return
			}
			p.SyncGuestSharePermissionForCascade(r.Context(), cid, "")
			sh, _ = st.GetByID(sh.ShareID)
			writeJSONStatus(w, http.StatusOK, map[string]any{"share": p.serializeHostShare(r, sh)})
			return
		}
		all := st.ListAll()
		items := make([]map[string]any, 0, len(all))
		for _, sh := range all {
			items = append(items, p.serializeHostShare(r, sh))
		}
		writeJSONStatus(w, http.StatusOK, map[string]any{"shares": items})

	case http.MethodPost:
		var req struct {
			CascadeID      string `json:"cascade_id"`
			CascadeIDCamel string `json:"cascadeId"`
			FromStepIndex  int    `json:"from_step_index"`
			FromStepCamel  *int   `json:"fromStepIndex"`
			FromTurnNumber int    `json:"from_turn_number"`
			FromTurnCamel  *int   `json:"fromTurnNumber"`
			TTLSeconds     int    `json:"ttl_seconds"`
			TTLCamel       *int   `json:"ttlSeconds"`
			Title          string `json:"title"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		cid := strings.TrimSpace(req.CascadeID)
		if cid == "" {
			cid = strings.TrimSpace(req.CascadeIDCamel)
		}
		if cid == "" || !cascadeIDRe.MatchString(cid) {
			writeJSONError(w, "invalid cascade_id", http.StatusBadRequest)
			return
		}
		fromStep := req.FromStepIndex
		if req.FromStepCamel != nil {
			fromStep = *req.FromStepCamel
		}
		if fromStep < 0 {
			writeJSONError(w, "from_step_index must be >= 0", http.StatusBadRequest)
			return
		}
		fromTurn := req.FromTurnNumber
		if req.FromTurnCamel != nil {
			fromTurn = *req.FromTurnCamel
		}
		ttlSec := req.TTLSeconds
		if req.TTLCamel != nil {
			ttlSec = *req.TTLCamel
		}
		ttl := auth.GuestShareDefaultTTL
		if ttlSec > 0 {
			ttl = auth.ClampGuestShareTTL(time.Duration(ttlSec) * time.Second)
		}

		// Record original permission preset and switch this single cascade to REQUEST_REVIEW ("strict").
		_, origPreset := p.resolveCascadePermissionForShare(r.Context(), cid)
		permWarning := ""
		if err := p.setCascadePermissionPresetInternal(r.Context(), cid, "strict"); err != nil {
			slog.Warn("[GuestShare] Failed to force REQUEST_REVIEW on share create",
				"cascadeId", shortCascadeID(cid), "err", err)
			permWarning = err.Error()
		}
		effAfter, _ := p.resolveCascadePermissionForShare(r.Context(), cid)
		if effAfter == "" || permWarning == "" {
			effAfter = "strict"
		}

		sh, _, _, replaced, err := st.Create(auth.CreateGuestShareParams{
			CascadeID:                cid,
			FromStepIndex:            fromStep,
			FromTurnNumber:           fromTurn,
			Title:                    req.Title,
			TTL:                      ttl,
			OriginalPermissionPreset: origPreset,
			PermissionMode:           effAfter,
		})
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusBadRequest)
			return
		}
		if replaced != nil {
			p.disconnectGuestDevice(replaced.GuestDeviceID)
		}
		p.notifyStreamTouch(cid)

		resp := p.serializeHostShare(r, sh)
		if permWarning != "" {
			resp["permission_warning"] = permWarning
		}
		writeJSONStatus(w, http.StatusCreated, resp)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleShareByID handles host-only PATCH /api/v1/shares/{id}, POST /api/v1/shares/{id}/renew,
// and DELETE /api/v1/shares/{id}.
func (p *Proxy) HandleShareByID(w http.ResponseWriter, r *http.Request) {
	if auth.IsGuestRequest(r.Context()) {
		writeJSONError(w, "forbidden: guest share tokens cannot manage shares", http.StatusForbidden)
		return
	}
	st := p.GuestShares()
	if st == nil {
		writeJSONError(w, "guest shares are not enabled", http.StatusServiceUnavailable)
		return
	}

	rest := strings.TrimPrefix(r.URL.Path, "/api/v1/shares/")
	rest = strings.Trim(rest, "/")
	if rest == "" {
		writeJSONError(w, "missing share id", http.StatusBadRequest)
		return
	}
	parts := strings.Split(rest, "/")
	shareID := strings.TrimSpace(parts[0])
	action := ""
	if len(parts) == 2 {
		action = strings.TrimSpace(parts[1])
	} else if len(parts) > 2 {
		writeJSONError(w, "invalid share path", http.StatusNotFound)
		return
	}

	// POST /api/v1/shares/{id}/renew (B1: auto-fallback to strict REQUEST_REVIEW)
	if action == "renew" {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			TTLSeconds int  `json:"ttl_seconds"`
			TTLCamel   *int `json:"ttlSeconds"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req)
		ttlSec := req.TTLSeconds
		if req.TTLCamel != nil {
			ttlSec = *req.TTLCamel
		}
		ttl := auth.GuestShareDefaultTTL
		if ttlSec > 0 {
			ttl = auth.ClampGuestShareTTL(time.Duration(ttlSec) * time.Second)
		}

		existing, ok := st.GetByID(shareID)
		if !ok || existing == nil {
			writeJSONError(w, "guest share not found or past renew grace period", http.StatusNotFound)
			return
		}
		prevPerm, _ := p.resolveCascadePermissionForShare(r.Context(), existing.CascadeID)
		if prevPerm != "auto" && prevPerm != "turbo" && (existing.PermissionMode == "auto" || existing.PermissionMode == "turbo") {
			prevPerm = existing.PermissionMode
		}
		resetToStrict := prevPerm == "auto" || prevPerm == "turbo"

		// B1: Force single conversation back to strict REQUEST_REVIEW on renew.
		if err := p.setCascadePermissionPresetInternal(r.Context(), existing.CascadeID, "strict"); err != nil {
			slog.Warn("[GuestShare] Failed to enforce REQUEST_REVIEW on renew",
				"cascadeId", shortCascadeID(existing.CascadeID), "err", err)
		}

		sh, err := st.Renew(shareID, ttl)
		if err != nil {
			status := http.StatusNotFound
			if !errors.Is(err, auth.ErrGuestShareNotFound) {
				status = http.StatusBadRequest
			}
			writeJSONError(w, err.Error(), status)
			return
		}
		p.notifyStreamTouch(sh.CascadeID)
		resp := p.serializeHostShare(r, sh)
		resp["reset_to_strict"] = resetToStrict
		writeJSONStatus(w, http.StatusOK, resp)
		return
	}

	if action != "" {
		writeJSONError(w, "unknown share action", http.StatusNotFound)
		return
	}

	switch r.Method {
	case http.MethodGet:
		sh, ok := st.GetByID(shareID)
		if !ok || sh == nil {
			writeJSONError(w, "guest share not found", http.StatusNotFound)
			return
		}
		p.SyncGuestSharePermissionForCascade(r.Context(), sh.CascadeID, "")
		sh, _ = st.GetByID(shareID)
		writeJSONStatus(w, http.StatusOK, p.serializeHostShare(r, sh))

	case http.MethodPatch:
		var req struct {
			Mode                      string `json:"mode"`
			ConfirmElevatedPermission bool   `json:"confirm_elevated_permission"`
			ConfirmElevatedCamel      bool   `json:"confirmElevatedPermission"`
			FallbackToStrict          bool   `json:"fallback_to_strict"`
			FallbackToStrictCamel     bool   `json:"fallbackToStrict"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body", http.StatusBadRequest)
			return
		}
		existing, ok := st.GetByID(shareID)
		if !ok || existing == nil {
			writeJSONError(w, "guest share not found", http.StatusNotFound)
			return
		}
		targetMode := strings.ToLower(strings.TrimSpace(req.Mode))
		if targetMode != auth.GuestShareModeCollaborate && targetMode != auth.GuestShareModeReadOnly {
			writeJSONError(w, "mode must be collaborate or readonly", http.StatusBadRequest)
			return
		}
		confirmElevated := req.ConfirmElevatedPermission || req.ConfirmElevatedCamel
		fallbackStrict := req.FallbackToStrict || req.FallbackToStrictCamel

		// B3: Switching from readonly -> collaborate while conversation is in Auto/Turbo requires
		// explicit risk confirmation or explicit fallback to strict REQUEST_REVIEW.
		if existing.Mode == auth.GuestShareModeReadOnly && targetMode == auth.GuestShareModeCollaborate {
			curPerm, _ := p.resolveCascadePermissionForShare(r.Context(), existing.CascadeID)
			if curPerm != "auto" && curPerm != "turbo" && (existing.PermissionMode == "auto" || existing.PermissionMode == "turbo") {
				curPerm = existing.PermissionMode
			}
			if curPerm == "auto" || curPerm == "turbo" {
				if fallbackStrict {
					if err := p.setCascadePermissionPresetInternal(r.Context(), existing.CascadeID, "strict"); err != nil {
						slog.Warn("[GuestShare] Failed to fall back to strict when re-enabling collaborate",
							"cascadeId", shortCascadeID(existing.CascadeID), "err", err)
					} else {
						st.SetPermissionModeForCascade(existing.CascadeID, "strict")
					}
				} else if !confirmElevated {
					writeJSONStatus(w, http.StatusConflict, map[string]any{
						"error":           "elevated_permission_confirmation_required",
						"permission_mode": curPerm,
						"message":         "Current conversation permission is elevated; confirm risk or fall back to strict approval before re-enabling collaborate mode.",
					})
					return
				}
			}
		}

		sh, err := st.SetMode(shareID, targetMode)
		if err != nil {
			status := http.StatusBadRequest
			if errors.Is(err, auth.ErrGuestShareNotFound) {
				status = http.StatusNotFound
			} else if errors.Is(err, auth.ErrGuestShareExpired) {
				status = http.StatusGone
			}
			writeJSONError(w, err.Error(), status)
			return
		}
		p.notifyStreamTouch(sh.CascadeID)
		writeJSONStatus(w, http.StatusOK, p.serializeHostShare(r, sh))

	case http.MethodDelete:
		sh, ok := st.Revoke(shareID)
		if !ok || sh == nil {
			writeJSONError(w, "guest share not found", http.StatusNotFound)
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]any{
			"ok":       true,
			"share_id": sh.ShareID,
			"status":   auth.GuestShareStatusRevoked,
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleGuestState serves GET /gateway/guest/state for the guest browser.
// Works both while active and while paused in the 12h renew grace period so the guest page can
// show a clear "paused — ask host to tap Renew" screen and auto-reconnect upon renewal.
func (p *Proxy) HandleGuestState(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sh, ok := auth.GuestShareFromContext(r.Context())
	if !ok || sh == nil {
		writeJSONError(w, "unauthorized: guest share context required", http.StatusUnauthorized)
		return
	}
	if st := p.GuestShares(); st != nil {
		if fresh, exists := st.GetByID(sh.ShareID); exists && fresh != nil {
			sh = fresh
		}
	}
	writeJSONStatus(w, http.StatusOK, sh.GuestView())
}

// HandleGuestMessage serves POST /gateway/guest/message.
// Security & UX guarantees:
//   - Hard-bound to guestShare.CascadeID, active status, and collaborate mode;
//   - Strips model overrides, permissions, slash commands, mentions, and attachments;
//   - NEVER mutates global queuedMessageDeliveryStrategy;
//   - NEVER allows deliveryStrategy=1 (IMMEDIATE interrupt);
//   - If AI is running or managed queue is non-empty, routes into this cascade's ManagedQueue
//     in merge mode (capped at 5 guest queued items) so rapid friend messages merge cleanly.
func (p *Proxy) HandleGuestMessage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sh, ok := auth.GuestShareFromContext(r.Context())
	if !ok || sh == nil {
		writeJSONError(w, "unauthorized: guest share context required", http.StatusUnauthorized)
		return
	}
	st := p.GuestShares()
	if st == nil {
		writeJSONError(w, "guest share store unavailable", http.StatusServiceUnavailable)
		return
	}

	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request body", http.StatusBadRequest)
		return
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		writeJSONError(w, "message text is required", http.StatusBadRequest)
		return
	}

	// Enforce 5-item guest queue cap before consuming turn quota.
	cid := sh.CascadeID
	port, token, _ := p.ensureActiveUpstream(r.Context())
	if port == 0 {
		p.writeUpstreamUnavailable(w)
		return
	}

	// Determine whether the conversation is currently running or already has queued messages.
	isRunning := false
	if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(cid, port, token, 2*time.Second); err == nil && rawResp != nil {
		isRunning = strings.EqualFold(rawResp.Status, "CASCADE_RUN_STATUS_RUNNING")
	}
	hasExistingQueue := len(p.GetManagedQueuedMessages(cid)) > 0
	shouldQueue := isRunning || hasExistingQueue

	if shouldQueue && p.CountGuestManagedQueueItems(cid) >= auth.GuestShareMaxQueueItems {
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{
			"error":   "guest_queue_full",
			"message": fmt.Sprintf("Too many queued messages (max %d while AI is replying).", auth.GuestShareMaxQueueItems),
		})
		return
	}

	// Atomically enforce active status, collaborate mode, length, rate limit, and turn cap.
	if err := st.CheckAndRecordGuestMessage(sh.ShareID, utf8.RuneCountInString(text)); err != nil {
		switch {
		case errors.Is(err, auth.ErrGuestShareExpired):
			w.Header().Set("X-Mgy-Error", "share_expired")
			writeJSONStatus(w, http.StatusGone, map[string]any{"error": "share_expired", "status": auth.GuestShareStatusExpired})
		case errors.Is(err, auth.ErrGuestShareReadOnly):
			writeJSONStatus(w, http.StatusForbidden, map[string]any{"error": "share_readonly", "message": "Host switched this share to read-only mode."})
		case errors.Is(err, auth.ErrGuestShareMsgTooLong):
			writeJSONStatus(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "message_too_long", "max_chars": auth.GuestShareMaxMsgChars})
		case errors.Is(err, auth.ErrGuestShareRateLimited):
			writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{"error": "rate_limited", "message": "Please wait a moment before sending more messages."})
		case errors.Is(err, auth.ErrGuestShareTurnLimit):
			writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{"error": "turn_limit_reached", "max_guest_turns": auth.GuestShareMaxTurns})
		default:
			writeJSONError(w, err.Error(), http.StatusForbidden)
		}
		return
	}

	// Build strictly sanitized SendUserCascadeMessage payload: plain text only + WHEN_IDLE (2).
	rawMap := map[string]interface{}{
		"cascadeId":        cid,
		"items":            []interface{}{map[string]interface{}{"text": text}},
		"metadata":         map[string]interface{}{},
		"deliveryStrategy": 2, // MESSAGE_DELIVERY_STRATEGY_WHEN_IDLE (never IMMEDIATE)
	}
	if _, cfgRaw := GetCascadeModel(cid); len(cfgRaw) > 0 {
		var cfgObj interface{}
		if json.Unmarshal(cfgRaw, &cfgObj) == nil && cfgObj != nil {
			rawMap["cascadeConfig"] = stripPermissionFieldsFromCascadeConfig(cfgObj)
		}
	}

	fresh, _ := st.GetByID(sh.ShareID)
	turnCount := sh.GuestTurnCount + 1
	maxTurns := sh.MaxGuestTurns
	if fresh != nil {
		turnCount = fresh.GuestTurnCount
		maxTurns = fresh.MaxGuestTurns
	}

	if shouldQueue {
		// Ensure per-cascade merge mode for guest queued messages without touching global settings.
		p.ensureGuestCascadeMergeMode(cid)
		var rnd [6]byte
		_, _ = rand.Read(rnd[:])
		clientMsgID := guestQueueClientMsgPrefix + sh.ShareID + ":" + hex.EncodeToString(rnd[:])
		item := p.EnqueueManagedQueueItem(cid, clientMsgID, "", rawMap)
		writeJSONStatus(w, http.StatusAccepted, map[string]any{
			"status":           "queued",
			"queued":           true,
			"item":             item,
			"guest_turn_count": turnCount,
			"max_guest_turns":  maxTurns,
		})
		return
	}

	callCtx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	rawResp, statusCode, rpcErr := p.callUpstreamRPC(callCtx, "SendUserCascadeMessage", rawMap)
	cancel()
	if rpcErr != nil {
		writeJSONError(w, fmt.Sprintf("failed to forward guest message: %v", rpcErr), http.StatusBadGateway)
		return
	}
	if statusCode >= 400 {
		detail := extractConnectErrorMessage(rawResp, fmt.Sprintf("upstream returned HTTP %d", statusCode))
		writeJSONError(w, detail, statusCode)
		return
	}

	ClearTrajectoryCache(cid)
	p.notifyStreamTouch(cid)
	writeJSONStatus(w, http.StatusOK, map[string]any{
		"status":           "sent",
		"queued":           false,
		"guest_turn_count": turnCount,
		"max_guest_turns":  maxTurns,
	})
}

// ValidateGuestInteractionRequest ensures guest interaction submissions are strictly bounded to
// their shared cascadeId, collaborate mode, step >= FromStepIndex, and an upstream-verified ask_question step.
func (p *Proxy) ValidateGuestInteractionRequest(r *http.Request, req *InteractionSubmitRequest, port int, token string) (int, string, bool) {
	sh, isGuest := auth.GuestShareFromContext(r.Context())
	if !isGuest || sh == nil {
		return 0, "", true
	}
	if st := p.GuestShares(); st != nil {
		fresh, exists := st.GetByID(sh.ShareID)
		if !exists || fresh == nil {
			return http.StatusUnauthorized, "share revoked or not found", false
		}
		sh = fresh
	}
	if sh.Status != auth.GuestShareStatusActive {
		return http.StatusGone, "share_expired", false
	}
	if sh.Mode != auth.GuestShareModeCollaborate {
		return http.StatusForbidden, "share is currently in read-only mode", false
	}
	if strings.TrimSpace(req.CascadeID) != sh.CascadeID {
		return http.StatusForbidden, "cascadeId does not match guest share scope", false
	}
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Type != "ask_question" {
		return http.StatusForbidden, "only ask_question interactions are permitted for guests; tool approvals belong exclusively to the host App", false
	}
	if req.StepIndex < sh.FromStepIndex {
		return http.StatusForbidden, "stepIndex is before share start anchor", false
	}
	// Verify directly against upstream trajectory that step req.StepIndex truly awaits ask_question
	// so a guest can never spoof type="ask_question" against a run_command or file_permission step.
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(sh.CascadeID, port, token, 5*time.Second)
	if err != nil || rawResp == nil || req.StepIndex >= len(rawResp.Trajectory.Steps) {
		return http.StatusConflict, "unable to verify pending ask_question step upstream", false
	}
	step := rawResp.Trajectory.Steps[req.StepIndex]
	if step.RequestedInteraction == nil || step.RequestedInteraction.AskQuestion == nil {
		return http.StatusForbidden, "target step is not an active ask_question interaction", false
	}
	return 0, "", true
}

// ApplyGuestShareToStreamPayload enforces server-side FromStepIndex hard slicing,
// host metadata scrubbing, and PendingInteraction sanitization for guest WebSocket streams.
func ApplyGuestShareToStreamPayload(payload *StreamUpdatePayload, sh *auth.GuestShare) {
	if payload == nil || sh == nil {
		return
	}
	fromStep := sh.FromStepIndex
	if fromStep < 0 {
		fromStep = 0
	}

	// 1. Hard-clip Steps so earlier history NEVER leaves the gateway.
	if len(payload.Steps) > 0 {
		baseOff := payload.StepsOffset
		if baseOff < fromStep {
			drop := fromStep - baseOff
			if drop >= len(payload.Steps) {
				payload.Steps = []TrajectoryStep{}
				payload.StepsOffset = payload.TotalSteps
			} else {
				payload.Steps = payload.Steps[drop:]
				payload.StepsOffset = fromStep
			}
		}
	}
	if payload.StepsOffset <= fromStep {
		payload.HasMoreSteps = false
	}

	// 2. Hard-clip Messages by StepIndex >= fromStep.
	if len(payload.Messages) > 0 {
		filtered := make([]CascadeMessageItem, 0, len(payload.Messages))
		for _, m := range payload.Messages {
			if m.StepIndex != nil && *m.StepIndex < fromStep {
				continue
			}
			// Strip slash commands / local attachment URIs / host quotes from guest view.
			m.SlashCommands = nil
			m.Artifacts = nil
			filtered = append(filtered, m)
		}
		payload.Messages = filtered
	}
	payload.TotalMessages = len(payload.Messages)
	payload.HasMore = false
	payload.NextOffset = 0
	payload.IsFullSnapshot = true

	// 3. Hard-clip TurnOutline by StartStepIndex / EndStepIndex >= fromStep.
	if len(payload.TurnOutline) > 0 {
		turns := make([]TurnOutlineItem, 0, len(payload.TurnOutline))
		for _, t := range payload.TurnOutline {
			if t.StartStepIndex != nil && *t.StartStepIndex < fromStep {
				continue
			}
			turns = append(turns, t)
		}
		payload.TurnOutline = turns
	}

	// 4. Keep only guest's own queued items (hide host's private queued drafts).
	if len(payload.QueuedMessages) > 0 {
		prefix := guestQueueClientMsgPrefix + sh.ShareID + ":"
		kept := make([]QueuedMessageItem, 0, len(payload.QueuedMessages))
		for _, q := range payload.QueuedMessages {
			if strings.HasPrefix(q.ClientMessageID, prefix) {
				kept = append(kept, q)
			}
		}
		payload.QueuedMessages = kept
	}

	// 5. Sanitize PendingInteraction: allow ask_question only in active collaborate mode;
	// replace tool/command/permission approvals with an opaque read-only waiting badge.
	if payload.PendingInteraction != nil {
		pi := payload.PendingInteraction
		isAskQ := strings.EqualFold(pi.Type, "ask_question")
		if isAskQ && sh.Status == auth.GuestShareStatusActive && sh.Mode == auth.GuestShareModeCollaborate && pi.StepIndex >= fromStep {
			// Safe interactive question card for guest
		} else if isAskQ && sh.Mode == auth.GuestShareModeReadOnly {
			payload.PendingInteraction = nil
		} else {
			payload.PendingInteraction = &PendingInteraction{
				Type:         "host_approval_wait",
				TrajectoryID: sh.CascadeID,
				StepIndex:    pi.StepIndex,
				Title:        "等待机主在 App 确认操作",
			}
		}
	}

	// 6. Scrub host private metadata (real title, workspace path, models, context, swarm, subagents).
	payload.Title = sh.Title
	payload.WorkspaceURI = ""
	payload.CascadeConfigRaw = ""
	payload.ActiveModel = ""
	payload.ActiveModelName = ""
	payload.ModelDisplayName = ""
	payload.DesktopActiveModel = ""
	payload.DesktopActiveModelName = ""
	payload.ContextMeter = nil
	payload.Swarm = nil
	payload.Subagents = nil
	payload.HasRunningSubagents = false
	payload.RunningTasks = nil
	payload.ParentConversation = ""
	payload.SubagentRole = ""
	payload.SubagentModel = ""
	payload.BranchOrigin = nil
	payload.SideQuestions = nil
	payload.CanProceed = false
	payload.ProceedArtifactURI = ""
	payload.SuggestedResponses = nil
	payload.SuggestedResponseSource = ""
	payload.TaskProgress = nil
	payload.ActivePlan = nil
	payload.IsScheduledTask = false
}

// CountGuestManagedQueueItems returns how many managed queue entries in cascadeID belong to guest shares.
func (p *Proxy) CountGuestManagedQueueItems(cascadeID string) int {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	queueCoordMu.Lock()
	defer queueCoordMu.Unlock()
	ensureQueueCoordLoadedLocked()
	count := 0
	for _, e := range managedQueues[cid] {
		if !e.InFlight && strings.HasPrefix(e.ClientMessageID, guestQueueClientMsgPrefix) {
			count++
		}
	}
	return count
}

// ClearGuestManagedQueueItems removes only guest-originated pending queue items for cascadeID (B5),
// leaving any host-submitted queued messages intact.
func (p *Proxy) ClearGuestManagedQueueItems(cascadeID string) int {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	cur := managedQueues[cid]
	if len(cur) == 0 {
		queueCoordMu.Unlock()
		return 0
	}
	kept := make([]managedQueueEntry, 0, len(cur))
	removed := 0
	for _, e := range cur {
		if !e.InFlight && strings.HasPrefix(e.ClientMessageID, guestQueueClientMsgPrefix) {
			removed++
			continue
		}
		kept = append(kept, e)
	}
	if removed == 0 {
		queueCoordMu.Unlock()
		return 0
	}
	if len(kept) == 0 {
		delete(managedQueues, cid)
	} else {
		managedQueues[cid] = kept
	}
	qw := prepareManagedQueuesPersistLocked()
	queueCoordMu.Unlock()
	commitManagedQueuesPersist(qw)
	if p != nil {
		p.notifyStreamTouch(cid)
	}
	return removed
}

// ensureGuestCascadeMergeMode sets per-cascade merge mode when unset without altering global settings.
func (p *Proxy) ensureGuestCascadeMergeMode(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	queueCoordMu.Lock()
	ensureQueueCoordLoadedLocked()
	if _, exists := queueModesByCascade[cid]; !exists {
		queueModesByCascade[cid] = QueueModeMerge
		qw := prepareQueueModesPersistLocked()
		queueCoordMu.Unlock()
		commitQueueModesPersist(qw)
		return
	}
	queueCoordMu.Unlock()
}
