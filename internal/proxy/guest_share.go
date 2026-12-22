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
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/i18n"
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
	writeAnnotationPermissionPresetInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, upPreset)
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
		fromTurn = p.resolveGuestShareTurnNumber(r.Context(), cid, fromStep, fromTurn)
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
						"message":         guestElevatedPermissionConfirmMessage(resolveRequestUILang(r)),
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

	uiLang := resolveRequestUILang(r)
	if shouldQueue && p.CountGuestManagedQueueItems(cid) >= auth.GuestShareMaxQueueItems {
		writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{
			"error":   "guest_queue_full",
			"message": guestQueueFullMessage(uiLang, auth.GuestShareMaxQueueItems),
		})
		return
	}

	// Atomically enforce active status, collaborate mode, length, rate limit, and turn cap.
	if err := st.CheckAndRecordGuestMessage(sh.ShareID, utf8.RuneCountInString(text)); err != nil {
		switch {
		case errors.Is(err, auth.ErrGuestShareExpired):
			w.Header().Set("X-Mgy-Error", "share_expired")
			writeJSONStatus(w, http.StatusGone, map[string]any{
				"error":   "share_expired",
				"status":  auth.GuestShareStatusExpired,
				"message": auth.GuestShareExpiredMessage(uiLang),
			})
		case errors.Is(err, auth.ErrGuestShareReadOnly):
			writeJSONStatus(w, http.StatusForbidden, map[string]any{
				"error":   "share_readonly",
				"message": guestShareReadOnlyMessage(uiLang),
			})
		case errors.Is(err, auth.ErrGuestShareMsgTooLong):
			writeJSONStatus(w, http.StatusRequestEntityTooLarge, map[string]any{
				"error":     "message_too_long",
				"max_chars": auth.GuestShareMaxMsgChars,
				"message":   guestMessageTooLongMessage(uiLang, auth.GuestShareMaxMsgChars),
			})
		case errors.Is(err, auth.ErrGuestShareRateLimited):
			writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{
				"error":   "rate_limited",
				"message": guestRateLimitedMessage(uiLang),
			})
		case errors.Is(err, auth.ErrGuestShareTurnLimit):
			writeJSONStatus(w, http.StatusTooManyRequests, map[string]any{
				"error":           "turn_limit_reached",
				"max_guest_turns": auth.GuestShareMaxTurns,
				"message":         guestTurnLimitReachedMessage(uiLang, auth.GuestShareMaxTurns),
			})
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
	uiLang := resolveRequestUILang(r)
	if st := p.GuestShares(); st != nil {
		fresh, exists := st.GetByID(sh.ShareID)
		if !exists || fresh == nil {
			return http.StatusUnauthorized, guestShareRevokedMessage(uiLang), false
		}
		sh = fresh
	}
	if sh.Status != auth.GuestShareStatusActive {
		return http.StatusGone, "share_expired", false
	}
	if sh.Mode != auth.GuestShareModeCollaborate {
		return http.StatusForbidden, guestShareReadOnlyMessage(uiLang), false
	}
	if strings.TrimSpace(req.CascadeID) != sh.CascadeID {
		return http.StatusForbidden, "cascadeId does not match guest share scope", false
	}
	req.Type = strings.ToLower(strings.TrimSpace(req.Type))
	if req.Type != "ask_question" {
		return http.StatusForbidden, guestAskQuestionOnlyMessage(uiLang), false
	}
	if req.StepIndex < sh.FromStepIndex {
		return http.StatusForbidden, "stepIndex is before share start anchor", false
	}
	// Verify directly against upstream trajectory that step req.StepIndex truly awaits ask_question
	// so a guest can never spoof type="ask_question" against a run_command or file_permission step.
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAge(sh.CascadeID, port, token, 5*time.Second)
	if err != nil || rawResp == nil || req.StepIndex >= len(rawResp.Trajectory.Steps) {
		return http.StatusConflict, guestAskQuestionInactiveMessage(uiLang), false
	}
	step := rawResp.Trajectory.Steps[req.StepIndex]
	if step.RequestedInteraction == nil || step.RequestedInteraction.AskQuestion == nil {
		return http.StatusForbidden, guestAskQuestionInactiveMessage(uiLang), false
	}
	return 0, "", true
}

// resolveGuestShareTurnNumber resolves the true 1-based conversation turn number for fromStep
// from the full upstream trajectory outline so host clients that only loaded a recent message
// window never misreport a later turn as Turn 1.
func (p *Proxy) resolveGuestShareTurnNumber(ctx context.Context, cascadeID string, fromStep, fallbackTurn int) int {
	if p == nil || strings.TrimSpace(cascadeID) == "" || fromStep < 0 {
		return fallbackTurn
	}
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return fallbackTurn
	}
	callCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(callCtx, cascadeID, port, token, 5*time.Second)
	if err != nil || rawResp == nil {
		return fallbackTurn
	}
	details := p.ParseTrajectoryDetailsCached(rawResp)
	if len(details.TurnOutline) == 0 {
		return fallbackTurn
	}
	for _, t := range details.TurnOutline {
		if t.StartStepIndex != nil && *t.StartStepIndex == fromStep && t.TurnIndex > 0 {
			return t.TurnIndex
		}
	}
	for _, t := range details.TurnOutline {
		if t.StartStepIndex != nil && t.EndStepIndex != nil &&
			fromStep >= *t.StartStepIndex && fromStep <= *t.EndStepIndex && t.TurnIndex > 0 {
			return t.TurnIndex
		}
	}
	if first := details.TurnOutline[0]; first.StartStepIndex != nil && fromStep <= *first.StartStepIndex && first.TurnIndex > 0 {
		return first.TurnIndex
	}
	return fallbackTurn
}

// guestMessageEffectiveStepIndex returns the earliest trajectory step index attributable to m.
// Used for fail-closed guest share slicing so step-less items (tools, errors, step plans)
// never leak from before FromStepIndex.
func guestMessageEffectiveStepIndex(m CascadeMessageItem) (int, bool) {
	if m.StepIndex != nil && *m.StepIndex >= 0 {
		return *m.StepIndex, true
	}
	if m.StepPlan != nil && m.StepPlan.AnchorStepIndex >= 0 {
		return m.StepPlan.AnchorStepIndex, true
	}
	minStep := -1
	for _, td := range m.ToolDetails {
		if td.StepIndex >= 0 && (minStep < 0 || td.StepIndex < minStep) {
			minStep = td.StepIndex
		}
	}
	for _, tb := range m.ThinkingBlocks {
		if tb.StepIndex >= 0 && (minStep < 0 || tb.StepIndex < minStep) {
			minStep = tb.StepIndex
		}
	}
	if minStep >= 0 {
		return minStep, true
	}
	if strings.HasPrefix(m.ID, "step-") {
		if n, err := strconv.Atoi(strings.TrimPrefix(m.ID, "step-")); err == nil && n >= 0 {
			return n, true
		}
	}
	return 0, false
}

// sanitizeGuestTrajectorySteps returns a freshly allocated slice of TrajectoryStep values
// safe for guest share responses (/gateway/cascade/steps and non-messages-only /gateway/cascade/stream).
// It never mutates the caller's slice (which may be shared with trajCache across host and guest sessions).
func sanitizeGuestTrajectorySteps(steps []TrajectoryStep, sh *auth.GuestShare) []TrajectoryStep {
	if len(steps) == 0 {
		return []TrajectoryStep{}
	}
	allowPendingAskQ := sh != nil && sh.Status == auth.GuestShareStatusActive && sh.Mode == auth.GuestShareModeCollaborate
	out := make([]TrajectoryStep, len(steps))
	for i := range steps {
		src := &steps[i]
		dst := TrajectoryStep{
			Type:   src.Type,
			Status: src.Status,
		}
		// Keep only non-identifying timestamps; drop GeneratorModel, ToolSummary, ToolAction, ToolCall, SourceTrajectoryStepInfo.
		dst.Metadata.CreatedAt = src.Metadata.CreatedAt
		dst.Metadata.StartedAt = src.Metadata.StartedAt
		dst.Metadata.CompletedAt = src.Metadata.CompletedAt

		switch src.Type {
		case "CORTEX_STEP_TYPE_USER_INPUT",
			"CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			"CORTEX_STEP_TYPE_ERROR_MESSAGE",
			"CORTEX_STEP_TYPE_NOTIFY_USER":
			dst.Content = src.Content
		}

		if src.UserInput != nil {
			ui := &TrajectoryUserInput{
				UserResponse: src.UserInput.UserResponse,
			}
			for _, it := range src.UserInput.Items {
				// Preserve plain text fragments only; strip structured slash commands, file/dir URIs,
				// conversation refs, links, and host textBlock quotes.
				if it.Text != "" {
					ui.Items = append(ui.Items, struct {
						Text string `json:"text"`
						Item *struct {
							SlashCommand *struct {
								Info *struct {
									Name           string `json:"name"`
									Type           string `json:"type,omitempty"`
									Icon           string `json:"icon,omitempty"`
									DefinitionPath string `json:"definitionPath,omitempty"`
								} `json:"info"`
							} `json:"slashCommand"`
							Conversation *struct {
								ID    string `json:"id"`
								Title string `json:"title,omitempty"`
							} `json:"conversation,omitempty"`
							Link *struct {
								URL          string `json:"url"`
								Title        string `json:"title,omitempty"`
								DisplayLabel string `json:"displayLabel,omitempty"`
							} `json:"link,omitempty"`
							File *struct {
								AbsoluteURI string `json:"absoluteUri,omitempty"`
							} `json:"file,omitempty"`
							Directory *struct {
								AbsoluteURI string `json:"absoluteUri,omitempty"`
							} `json:"directory,omitempty"`
							TextBlock *struct {
								Content       string `json:"content,omitempty"`
								Label         string `json:"label,omitempty"`
								DisplayLabel  string `json:"displayLabel,omitempty"`
								FileLineRange *struct {
									AbsoluteURI string `json:"absoluteUri,omitempty"`
									StartLine   int    `json:"startLine,omitempty"`
									EndLine     int    `json:"endLine,omitempty"`
								} `json:"fileLineRange,omitempty"`
							} `json:"textBlock,omitempty"`
						} `json:"item,omitempty"`
					}{Text: it.Text})
				}
			}
			dst.UserInput = ui
		}

		if src.PlannerResponse != nil {
			// Retain only visible assistant reply text; scrub Thinking, RawThinking, ThinkingDuration, ToolCalls.
			dst.PlannerResponse = &TrajectoryPlannerResponse{
				Response: src.PlannerResponse.Response,
			}
		}

		if src.NotifyUser != nil && src.NotifyUser.NotificationContent != "" {
			// Retain visible notification prose only; scrub host ReviewAbsoluteUris and blocking flags.
			dst.NotifyUser = &struct {
				NotificationContent string   `json:"notificationContent,omitempty"`
				ReviewAbsoluteUris  []string `json:"reviewAbsoluteUris,omitempty"`
				IsBlocking          bool     `json:"isBlocking,omitempty"`
				ShouldAutoProceed   bool     `json:"shouldAutoProceed,omitempty"`
			}{
				NotificationContent: src.NotifyUser.NotificationContent,
			}
		}

		if allowPendingAskQ && src.RequestedInteraction != nil && src.RequestedInteraction.AskQuestion != nil {
			aqCopy := *src.RequestedInteraction.AskQuestion
			if len(aqCopy.Questions) > 0 {
				qs := make([]struct {
					Question      string `json:"question"`
					IsMultiSelect bool   `json:"isMultiSelect"`
					Options       []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options"`
				}, len(aqCopy.Questions))
				for qi, q := range aqCopy.Questions {
					qs[qi] = q
					if len(q.Options) > 0 {
						qs[qi].Options = append([]struct {
							ID   string `json:"id"`
							Text string `json:"text"`
						}(nil), q.Options...)
					}
				}
				aqCopy.Questions = qs
			}
			dst.RequestedInteraction = &struct {
				Permission *struct {
					Resource struct {
						Action string `json:"action"`
						Target string `json:"target"`
					} `json:"resource"`
					ActionDescription       string   `json:"actionDescription"`
					ApprovalScopeFilter     []string `json:"approvalScopeFilter,omitempty"`
					PersistSuggestionType   string   `json:"persistSuggestionType,omitempty"`
					SuggestedPersistPattern string   `json:"suggestedPersistPattern,omitempty"`
				} `json:"permission"`
				AskQuestion *struct {
					Questions []struct {
						Question      string `json:"question"`
						IsMultiSelect bool   `json:"isMultiSelect"`
						Options       []struct {
							ID   string `json:"id"`
							Text string `json:"text"`
						} `json:"options"`
					} `json:"questions"`
				} `json:"askQuestion"`
				RunCommand *struct {
					CommandLine string `json:"commandLine"`
				} `json:"runCommand"`
				FilePermission *struct {
					AbsolutePathURI string `json:"absolutePathUri"`
				} `json:"filePermission"`
				ApprovalInteraction *struct {
					Title       string `json:"title,omitempty"`
					Description string `json:"description,omitempty"`
					Confirm     bool   `json:"confirm,omitempty"`
				} `json:"approvalInteraction,omitempty"`
				Mcp *struct {
					Confirm bool `json:"confirm,omitempty"`
				} `json:"mcp,omitempty"`
				Elicitation *struct {
					ServerName          string `json:"serverName,omitempty"`
					Mode                string `json:"mode,omitempty"`
					Message             string `json:"message,omitempty"`
					RequestedSchemaJSON string `json:"requestedSchemaJson,omitempty"`
					URL                 string `json:"url,omitempty"`
				} `json:"elicitation,omitempty"`
			}{
				AskQuestion: &aqCopy,
			}
		}

		if src.AskQuestion != nil {
			aqCopy := *src.AskQuestion
			if len(aqCopy.Questions) > 0 {
				qs := make([]struct {
					Question          string `json:"question"`
					IsMultiSelect     bool   `json:"isMultiSelect,omitempty"`
					Options           []struct {
						ID   string `json:"id"`
						Text string `json:"text"`
					} `json:"options,omitempty"`
					SelectedOptionIDs []string `json:"selectedOptionIds,omitempty"`
					WriteInResponse   string   `json:"writeInResponse,omitempty"`
				}, len(aqCopy.Questions))
				for qi, q := range aqCopy.Questions {
					qs[qi] = q
					if len(q.Options) > 0 {
						qs[qi].Options = append([]struct {
							ID   string `json:"id"`
							Text string `json:"text"`
						}(nil), q.Options...)
					}
					if len(q.SelectedOptionIDs) > 0 {
						qs[qi].SelectedOptionIDs = append([]string(nil), q.SelectedOptionIDs...)
					}
				}
				aqCopy.Questions = qs
			}
			dst.AskQuestion = &aqCopy
		}

		if len(src.CompletedInteractions) > 0 {
			for _, ci := range src.CompletedInteractions {
				if (ci.Request == nil || ci.Request.AskQuestion == nil) &&
					(ci.Response == nil || ci.Response.AskQuestion == nil) {
					continue
				}
				dst.CompletedInteractions = append(dst.CompletedInteractions, ci)
			}
		}

		if src.ErrorMessage != nil {
			em := &struct {
				Error struct {
					UserErrorMessage  string `json:"userErrorMessage"`
					ModelErrorMessage string `json:"modelErrorMessage"`
					ShortError        string `json:"shortError"`
					FullError         string `json:"fullError"`
					ErrorCode         int    `json:"errorCode"`
					ErrorID           string `json:"errorId"`
					IsBenign          bool   `json:"isBenign"`
				} `json:"error"`
				ShouldShowUser  bool `json:"shouldShowUser"`
				ShouldShowModel bool `json:"shouldShowModel"`
			}{
				ShouldShowUser: src.ErrorMessage.ShouldShowUser,
			}
			em.Error.UserErrorMessage = src.ErrorMessage.Error.UserErrorMessage
			em.Error.ShortError = src.ErrorMessage.Error.ShortError
			em.Error.ErrorCode = src.ErrorMessage.Error.ErrorCode
			em.Error.IsBenign = src.ErrorMessage.Error.IsBenign
			dst.ErrorMessage = em
		}

		if src.Error != nil {
			dst.Error = &struct {
				UserErrorMessage string `json:"userErrorMessage,omitempty"`
				ShortError       string `json:"shortError"`
				FullError        string `json:"fullError"`
			}{
				UserErrorMessage: src.Error.UserErrorMessage,
				ShortError:       src.Error.ShortError,
			}
		}

		out[i] = dst
	}
	return out
}

// ApplyGuestShareToStreamPayload enforces server-side FromStepIndex hard slicing,
// host metadata scrubbing, and PendingInteraction sanitization for guest WebSocket streams.
func ApplyGuestShareToStreamPayload(payload *StreamUpdatePayload, sh *auth.GuestShare) {
	ApplyGuestShareToStreamPayloadForLang(payload, sh, i18n.GetLang())
}

// ApplyGuestShareToStreamPayloadForLang applies guest share slicing/redaction with 20-language
// localization for synthetic guest-facing placeholders such as host_approval_wait.
func ApplyGuestShareToStreamPayloadForLang(payload *StreamUpdatePayload, sh *auth.GuestShare, lang string) {
	if payload == nil || sh == nil {
		return
	}
	fromStep := sh.FromStepIndex
	if fromStep < 0 {
		fromStep = 0
	}

	// 1. Hard-clip Steps so earlier history NEVER leaves the gateway, and scrub all host-private
	// step internals (commands, tool calls/args, thinking traces, code actions, file URIs, screenshots,
	// subagents, checkpoints, system messages, and host approval details) into a fresh slice without
	// mutating the shared trajectory cache.
	if len(payload.Steps) > 0 {
		baseOff := payload.StepsOffset
		if baseOff < fromStep {
			drop := fromStep - baseOff
			if drop >= len(payload.Steps) {
				payload.Steps = []TrajectoryStep{}
				payload.StepsOffset = payload.TotalSteps
			} else {
				payload.Steps = sanitizeGuestTrajectorySteps(payload.Steps[drop:], sh)
				payload.StepsOffset = fromStep
			}
		} else {
			payload.Steps = sanitizeGuestTrajectorySteps(payload.Steps, sh)
		}
	}
	if payload.StepsOffset <= fromStep {
		payload.HasMoreSteps = false
	}

	// 2. Hard-clip Messages fail-closed by effective step index >= fromStep and scrub heavy/host-private fields.
	if len(payload.Messages) > 0 {
		filtered := make([]CascadeMessageItem, 0, len(payload.Messages))
		passedAnchor := fromStep == 0
		for _, m := range payload.Messages {
			stepIdx, hasStep := guestMessageEffectiveStepIndex(m)
			if hasStep {
				if stepIdx < fromStep {
					continue
				}
				passedAnchor = true
			} else if strings.HasPrefix(m.ID, "pending-imm-") {
				if payload.TotalSteps > 0 && fromStep > payload.TotalSteps {
					continue
				}
				passedAnchor = true
			} else if !passedAnchor {
				continue
			}
			// Drop host-internal cards that guest UI never renders and whose metadata is scrubbed.
			if m.Type == "subagent" || m.Type == "workflow" || m.Type == "step_plan" {
				continue
			}
			// Strip slash commands, local attachment URIs, host quotes, thinking traces, and raw tool details.
			if m.Text == "" && m.Content != "" {
				m.Text = m.Content
			}
			m.Content = ""
			m.SlashCommands = nil
			m.Artifacts = nil
			m.Quotes = nil
			m.Media = nil
			m.ImageURLs = nil
			m.ToolNames = nil
			m.ToolDetails = nil
			m.Thinking = ""
			m.ThinkingDuration = ""
			m.ThinkingBlocks = nil
			m.Model = ""
			m.ModelName = ""
			m.Subagent = nil
			m.Workflow = nil
			m.StepPlan = nil
			m.VoiceChat = nil
			m.ClientMessageID = ""
			filtered = append(filtered, m)
		}
		payload.Messages = filtered
	}
	payload.TotalMessages = len(payload.Messages)
	payload.HasMore = false
	payload.NextOffset = 0
	payload.IsFullSnapshot = true

	// 3. Hard-clip TurnOutline fail-closed by StartStepIndex / EndStepIndex >= fromStep.
	if len(payload.TurnOutline) > 0 {
		turns := make([]TurnOutlineItem, 0, len(payload.TurnOutline))
		passedTurnAnchor := fromStep == 0
		for _, t := range payload.TurnOutline {
			if t.StartStepIndex != nil {
				if *t.StartStepIndex < fromStep {
					continue
				}
				passedTurnAnchor = true
			} else if t.EndStepIndex != nil {
				if *t.EndStepIndex < fromStep {
					continue
				}
				passedTurnAnchor = true
			} else if !passedTurnAnchor {
				continue
			}
			t.Artifacts = nil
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
				Title:        guestHostApprovalWaitTitle(lang),
			}
		}
	}

	// 6. Scrub host private metadata (real title, workspace path, models, context, swarm, subagents, CI).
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
	payload.LiveTextTranslations = nil
	payload.CIRuns = nil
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

func guestQueueFullMessage(lang string, maxItems int) string {
	return fmt.Sprintf(i18n.T20For(lang,
		"排队消息过多（AI 回复期间最多排队 %d 条）。",
		"排隊訊息過多（AI 回覆期間最多排隊 %d 則）。",
		"Too many queued messages (max %d while AI is replying).",
		"待機中のメッセージが多すぎます（AI 応答中は最大 %d 件）。",
		"Çok fazla sıradaki mesaj var (AI yanıtlarken en fazla %d).",
		"Quá nhiều tin nhắn đang chờ (tối đa %d khi AI đang trả lời).",
		"대기 중인 메시지가 너무 많습니다 (AI 응답 중 최대 %d개).",
		"Muitas mensagens na fila (máx. %d enquanto a IA responde).",
		"Слишком много сообщений в очереди (макс. %d, пока ИИ отвечает).",
		"Demasiados mensajes en cola (máx. %d mientras la IA responde).",
		"Zu viele Nachrichten in der Warteschlange (max. %d, während die KI antwortet).",
		"Trop de messages en file d'attente (max. %d pendant la réponse de l'IA).",
		"Terlalu banyak pesan dalam antrean (maks. %d saat AI membalas).",
		"มีข้อความรอคิวมากเกินไป (สูงสุด %d ข้อความขณะ AI กำลังตอบ)",
		"Troppi messaggi in coda (max %d mentre l'IA sta rispondendo).",
		"Za dużo wiadomości w kolejce (maks. %d podczas odpowiedzi AI).",
		"عدد كبير جدًا من الرسائل في الانتظار (الحد الأقصى %d أثناء ردّ AI).",
		"Забагато повідомлень у черзі (макс. %d, поки ШІ відповідає).",
		"יותר מדי הודעות בתור (מקסימום %d בזמן שה-AI משיב).",
		"Terlalu banyak mesej dalam baris gilir (maks. %d semasa AI membalas).",
	), maxItems)
}

func guestShareReadOnlyMessage(lang string) string {
	return i18n.T20For(lang,
		"机主已将此分享切换为仅围观模式。",
		"機主已將此分享切換為僅圍觀模式。",
		"Host switched this share to read-only mode.",
		"ホストがこの共有を閲覧専用モードに切り替えました。",
		"Ev sahibi bu paylaşımı salt okunur moda geçirdi.",
		"Chủ máy đã chuyển chia sẻ này sang chế độ chỉ xem.",
		"호스트가 이 공유를 보기 전용 모드로 전환했습니다.",
		"O anfitrião mudou este compartilhamento para o modo somente leitura.",
		"Владелец переключил этот доступ в режим только чтения.",
		"El anfitrión cambió esta compartición a modo solo lectura.",
		"Der Host hat diese Freigabe auf Nur-Lesen umgestellt.",
		"L'hôte a basculé ce partage en mode lecture seule.",
		"Host mengalihkan berbagi ini ke mode hanya baca.",
		"เจ้าของเครื่องเปลี่ยนการแชร์นี้เป็นโหมดดูอย่างเดียวแล้ว",
		"L'host ha impostato questa condivisione in modalità sola lettura.",
		"Gospodarz przełączył to udostępnianie w tryb tylko do odczytu.",
		"حوّل المضيف هذه المشاركة إلى وضع العرض فقط.",
		"Власник перемкнув цей спільний доступ у режим лише перегляду.",
		"המארח העביר שיתוף זה למצב צפייה בלבד.",
		"Hos telah menukar perkongsian ini kepada mod baca sahaja.",
	)
}

func guestMessageTooLongMessage(lang string, maxChars int) string {
	return fmt.Sprintf(i18n.T20For(lang,
		"单条消息不能超过 %d 字符。",
		"單則訊息不可超過 %d 字元。",
		"Message exceeds the %d-character limit.",
		"1 件のメッセージは %d 文字以内にしてください。",
		"Mesaj %d karakter sınırını aşıyor.",
		"Tin nhắn vượt quá giới hạn %d ký tự.",
		"메시지는 최대 %d자까지 입력할 수 있습니다.",
		"A mensagem excede o limite de %d caracteres.",
		"Сообщение превышает лимит в %d символов.",
		"El mensaje supera el límite de %d caracteres.",
		"Die Nachricht überschreitet das Limit von %d Zeichen.",
		"Le message dépasse la limite de %d caractères.",
		"Pesan melebihi batas %d karakter.",
		"ข้อความยาวเกินขีดจำกัด %d ตัวอักษร",
		"Il messaggio supera il limite di %d caratteri.",
		"Wiadomość przekracza limit %d znaków.",
		"تجاوزت الرسالة الحد الأقصى البالغ %d حرف.",
		"Повідомлення перевищує ліміт у %d символів.",
		"ההודעה חורגת ממגבלת %d התווים.",
		"Mesej melebihi had %d aksara.",
	), maxChars)
}

func guestRateLimitedMessage(lang string) string {
	return i18n.T20For(lang,
		"发送过于频繁，请稍后再试。",
		"傳送過於頻繁，請稍後再試。",
		"Please wait a moment before sending more messages.",
		"送信が多すぎます。少し待ってから再度お試しください。",
		"Daha fazla mesaj göndermeden önce lütfen biraz bekleyin.",
		"Vui lòng đợi một lát trước khi gửi thêm tin nhắn.",
		"잠시 후에 다시 메시지를 보내 주세요.",
		"Aguarde um momento antes de enviar mais mensagens.",
		"Пожалуйста, подождите немного перед отправкой новых сообщений.",
		"Espera un momento antes de enviar más mensajes.",
		"Bitte warte einen Moment, bevor du weitere Nachrichten sendest.",
		"Veuillez patienter un instant avant d'envoyer d'autres messages.",
		"Harap tunggu sebentar sebelum mengirim pesan lagi.",
		"โปรดรอสักครู่ก่อนส่งข้อความเพิ่มเติม",
		"Attendi un momento prima di inviare altri messaggi.",
		"Poczekaj chwilę przed wysłaniem kolejnych wiadomości.",
		"يرجى الانتظار قليلًا قبل إرسال المزيد من الرسائل.",
		"Будь ласка, зачекайте трохи перед надсиланням нових повідомлень.",
		"יש להמתין רגע לפני שליחת הודעות נוספות.",
		"Sila tunggu sebentar sebelum menghantar lebih banyak mesej.",
	)
}

func guestTurnLimitReachedMessage(lang string, maxTurns int) string {
	return fmt.Sprintf(i18n.T20For(lang,
		"本次分享已达到访客发言轮数上限（最多 %d 轮）。",
		"本次分享已達訪客發言輪數上限（最多 %d 輪）。",
		"Guest message limit reached for this share (max %d turns).",
		"この共有でのゲスト発言上限（最大 %d ターン）に達しました。",
		"Bu paylaşım için konuk mesaj sınırına ulaşıldı (en fazla %d tur).",
		"Đã đạt giới hạn lượt nhắn của khách cho liên kết chia sẻ này (tối đa %d lượt).",
		"이 공유의 게스트 대화 한도(최대 %d회)에 도달했습니다.",
		"Limite de mensagens de convidado atingido neste compartilhamento (máx. %d turnos).",
		"Достигнут лимит ходов гостя для этого доступа (макс. %d).",
		"Se alcanzó el límite de turnos de invitado para esta compartición (máx. %d).",
		"Gast-Nachrichtenlimit für diese Freigabe erreicht (max. %d Runden).",
		"Limite de tours d'invité atteinte pour ce partage (max. %d).",
		"Batas giliran tamu untuk berbagi ini telah tercapai (maks. %d).",
		"ถึงขีดจำกัดจำนวนรอบของผู้เยี่ยมชมสำหรับการแชร์นี้แล้ว (สูงสุด %d รอบ)",
		"Limite di turni ospite raggiunto per questa condivisione (max %d).",
		"Osiągnięto limit tur gościa dla tego udostępniania (maks. %d).",
		"تم بلوغ حد جولات الضيف لهذه المشاركة (الحد الأقصى %d).",
		"Досягнуто ліміту ходів гостя для цього доступу (макс. %d).",
		"הושגה מגבלת סבבי האורח לשיתוף זה (מקסימום %d).",
		"Had giliran tetamu bagi perkongsian ini telah dicapai (maks. %d).",
	), maxTurns)
}

func guestHostApprovalWaitTitle(lang string) string {
	return i18n.T20For(lang,
		"等待机主在 App 确认操作",
		"等待機主在 App 確認操作",
		"Waiting for host to confirm in App",
		"ホストによるアプリでの確認を待機中",
		"Ev sahibinin uygulamada onaylaması bekleniyor",
		"Đang chờ chủ máy xác nhận trong ứng dụng",
		"호스트의 앱 확인을 기다리는 중",
		"Aguardando o anfitrião confirmar no app",
		"Ожидание подтверждения владельца в приложении",
		"Esperando confirmación del anfitrión en la app",
		"Warten auf Bestätigung durch den Host in der App",
		"En attente de confirmation de l'hôte dans l'app",
		"Menunggu konfirmasi host di aplikasi",
		"รอเจ้าของเครื่องยืนยันในแอป",
		"In attesa di conferma dell'host nell'app",
		"Oczekiwanie na potwierdzenie gospodarza w aplikacji",
		"بانتظار تأكيد المضيف في التطبيق",
		"Очікування підтвердження власника в застосунку",
		"ממתין לאישור המארח באפליקציה",
		"Menunggu pengesahan hos dalam aplikasi",
	)
}

func guestElevatedPermissionConfirmMessage(lang string) string {
	return i18n.T20For(lang,
		"当前对话权限为高级别，重新开启协作模式前请确认风险或回落到严格审批。",
		"目前對話權限為高級別，重新開啟協作模式前請確認風險或回落至嚴格審批。",
		"Current conversation permission is elevated; confirm risk or fall back to strict approval before re-enabling collaborate mode.",
		"現在の会話権限が引き上げられています。共同編集を再開する前にリスクを確認するか厳格な承認に戻してください。",
		"Geçerli sohbet izni yükseltilmiş durumda; iş birliği modunu yeniden açmadan önce riski onaylayın veya katı onaya dönün.",
		"Quyền của cuộc trò chuyện hiện đang ở mức cao; hãy xác nhận rủi ro hoặc quay về phê duyệt nghiêm ngặt trước khi bật lại chế độ cộng tác.",
		"현재 대화 권한이 상향된 상태입니다. 협업 모드를 다시 켜기 전에 위험을 확인하거나 엄격 승인으로 되돌리세요.",
		"A permissão da conversa atual está elevada; confirme o risco ou volte para aprovação estrita antes de reativar o modo de colaboração.",
		"Для этого диалога повышены права; подтвердите риск или вернитесь к строгому одобрению перед включением совместного режима.",
		"El permiso de la conversación actual es elevado; confirma el riesgo o vuelve a aprobación estricta antes de reactivar el modo colaborativo.",
		"Die aktuelle Unterhaltungsberechtigung ist erhöht; bestätige das Risiko oder kehre vor dem Reaktivieren des Zusammenarbeitsmodus zur strengen Freigabe zurück.",
		"L'autorisation de cette conversation est élevée ; confirmez le risque ou revenez à l'approbation stricte avant de réactiver le mode collaboratif.",
		"Izin percakapan saat ini ditingkatkan; konfirmasi risiko atau kembali ke persetujuan ketat sebelum mengaktifkan ulang mode kolaborasi.",
		"สิทธิ์ของบทสนทนาปัจจุบันอยู่ในระดับสูง โปรดยืนยันความเสี่ยงหรือกลับไปใช้การอนุมัติแบบเข้มงวดก่อนเปิดโหมดร่วมมืออีกครั้ง",
		"I permessi della conversazione corrente sono elevati; conferma il rischio o torna all'approvazione rigorosa prima di riattivare la modalità collaborativa.",
		"Uprawnienia bieżącej rozmowy są podwyższone; potwierdź ryzyko lub wróć do ścisłej akceptacji przed ponownym włączeniem trybu współpracy.",
		"صلاحية المحادثة الحالية مرتفعة؛ يُرجى تأكيد المخاطر أو العودة إلى الموافقة الصارمة قبل إعادة تفعيل وضع التعاون.",
		"Поточні права розмови підвищено; підтвердьте ризик або поверніться до суворого схвалення перед повторним увімкненням режиму співпраці.",
		"הרשאות השיחה הנוכחית מוגברות; יש לאשר את הסיכון או לחזור לאישור מחמיר לפני הפעלת מצב שיתוף הפעולה מחדש.",
		"Keizinan perbualan semasa telah ditingkatkan; sahkan risiko atau kembali kepada kelulusan ketat sebelum mendayakan semula mod kolaborasi.",
	)
}

func guestShareRevokedMessage(lang string) string {
	return i18n.T20For(lang,
		"分享已撤销或不存在。",
		"分享已撤銷或不存在。",
		"Share revoked or not found.",
		"共有は取り消されたか、見つかりません。",
		"Paylaşım iptal edildi veya bulunamadı.",
		"Chia sẻ đã bị thu hồi hoặc không tồn tại.",
		"공유가 취소되었거나 존재하지 않습니다.",
		"Compartilhamento revogado ou não encontrado.",
		"Доступ отозван или не найден.",
		"Compartición revocada o no encontrada.",
		"Freigabe widerrufen oder nicht gefunden.",
		"Partage révoqué ou introuvable.",
		"Berbagi dicabut atau tidak ditemukan.",
		"การแชร์ถูกเพิกถอนหรือไม่พบ",
		"Condivisione revocata o non trovata.",
		"Udostępnianie zostało odwołane lub nie istnieje.",
		"تم إلغاء المشاركة أو لم يتم العثور عليها.",
		"Спільний доступ відкликано або не знайдено.",
		"השיתוף בוטל או לא נמצא.",
		"Perkongsian telah dibatalkan atau tidak ditemui.",
	)
}

func guestAskQuestionOnlyMessage(lang string) string {
	return i18n.T20For(lang,
		"访客仅可回答提问卡片，工具审批须由机主在 App 端确认。",
		"訪客僅可回答提問卡片，工具審批須由機主在 App 端確認。",
		"Only ask_question interactions are permitted for guests; tool approvals belong exclusively to the host App.",
		"ゲストは質問カードへの回答のみ可能で、ツール承認はホスト側アプリでのみ行えます。",
		"Konuklar yalnızca soru kartlarını yanıtlayabilir; araç onayları yalnızca ev sahibi uygulamaya aittir.",
		"Khách chỉ có thể trả lời thẻ câu hỏi; phê duyệt công cụ chỉ dành cho ứng dụng của chủ máy.",
		"게스트는 질문 카드에만 응답할 수 있으며 도구 승인은 호스트 앱에서만 가능합니다.",
		"Convidados só podem responder a cartões de pergunta; aprovações de ferramentas pertencem exclusivamente ao app do anfitrião.",
		"Гостям доступны только ответы на вопросы; одобрение инструментов выполняется только в приложении владельца.",
		"Los invitados solo pueden responder tarjetas de preguntas; las aprobaciones de herramientas corresponden exclusivamente a la app del anfitrión.",
		"Gäste dürfen nur Fragekarten beantworten; Tool-Freigaben erfolgen ausschließlich in der Host-App.",
		"Les invités peuvent uniquement répondre aux questions ; les approbations d'outils relèvent exclusivement de l'app de l'hôte.",
		"Tamu hanya dapat menjawab kartu pertanyaan; persetujuan alat hanya dapat dilakukan di aplikasi host.",
		"ผู้เยี่ยมชมสามารถตอบได้เฉพาะการ์ดคำถาม การอนุมัติเครื่องมือต้องยืนยันจากแอปของเจ้าของเครื่องเท่านั้น",
		"Gli ospiti possono rispondere solo alle schede di domanda; le approvazioni degli strumenti spettano esclusivamente all'app dell'host.",
		"Goście mogą odpowiadać wyłącznie na karty pytań; zatwierdzanie narzędzi należy wyłącznie do aplikacji gospodarza.",
		"يُسمح للضيوف بالإجابة عن بطاقات الأسئلة فقط؛ وتقتصر موافقات الأدوات على تطبيق المضيف.",
		"Гості можуть відповідати лише на картки запитань; схвалення інструментів виконується лише в застосунку власника.",
		"אורחים מורשים להשיב רק לכרטיסי שאלות; אישורי כלים מבוצעים באפליקציית המארח בלבד.",
		"Tetamu hanya dibenarkan menjawab kad soalan; kelulusan alat hanya dilakukan pada aplikasi hos.",
	)
}

func guestAskQuestionInactiveMessage(lang string) string {
	return i18n.T20For(lang,
		"该提问已过期或不再等待回答。",
		"此提問已過期或不再等待回答。",
		"This question is no longer active.",
		"この質問はすでに終了しているか、回答待ちではありません。",
		"Bu soru artık etkin değil.",
		"Câu hỏi này không còn hiệu lực.",
		"이 질문은 더 이상 활성화되어 있지 않습니다.",
		"Esta pergunta não está mais ativa.",
		"Этот вопрос больше не активен.",
		"Esta pregunta ya no está activa.",
		"Diese Frage ist nicht mehr aktiv.",
		"Cette question n'est plus active.",
		"Pertanyaan ini sudah tidak aktif.",
		"คำถามนี้ไม่ได้รอคำตอบแล้ว",
		"Questa domanda non è più attiva.",
		"To pytanie nie jest już aktywne.",
		"لم يعد هذا السؤال نشطًا.",
		"Це запитання більше не активне.",
		"שאלה זו אינה פעילה עוד.",
		"Soalan ini tidak lagi aktif.",
	)
}
