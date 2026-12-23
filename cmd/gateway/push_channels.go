package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"antigravity-mobile/internal/auth"
	"antigravity-mobile/internal/notifier"
	"antigravity-mobile/internal/proxy"
)

const maxPushChannelBodyBytes = 256 * 1024

func registerPushChannelRoutes(
	rootMux *http.ServeMux,
	authStore *auth.AuthStore,
	p *proxy.Proxy,
	setJSONDeadline func(http.ResponseWriter),
) {
	getDispatcher := func() *notifier.WebhookDispatcher {
		if sink, ok := p.NotificationSink().(*notifier.Notifier); ok && sink != nil {
			return sink.WebhookDispatcher()
		}
		return nil
	}

	rejectLANMutate := func(w http.ResponseWriter, r *http.Request) bool {
		authedDev, _ := auth.DeviceFromContext(r.Context())
		if authedDev != nil && strings.HasPrefix(authedDev.DeviceID, "lan-") {
			// Under TrustLAN, still allow genuinely paired clients carrying a valid Bearer/Cookie device token.
			if tok := auth.ExtractToken(r); tok != "" && authStore != nil {
				if dev, ok := authStore.ValidateToken(tok); ok && dev != nil {
					return false
				}
			}
			writeGatewayAPIError(w, r, http.StatusForbidden, "pairing_required_push_channels", "api.err.pairing_required_push_channels")
			return true
		}
		return false
	}

	writeStoreError := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, notifier.ErrReadOnlyEnvChannel):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": err.Error()})
		case errors.Is(err, notifier.ErrChannelNotFound):
			writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		case errors.Is(err, notifier.ErrInvalidChannel):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		default:
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		}
	}

	// GET /api/v1/push/channels -> {"channels": [MaskedPushChannel, ...]}
	rootMux.HandleFunc("GET /api/v1/push/channels", func(w http.ResponseWriter, r *http.Request) {
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeJSON(w, http.StatusOK, map[string]any{"channels": []notifier.MaskedPushChannel{}})
			return
		}
		channels := wd.Store().ListMasked()
		if channels == nil {
			channels = []notifier.MaskedPushChannel{}
		}
		writeJSON(w, http.StatusOK, map[string]any{"channels": channels})
	})

	// POST /api/v1/push/channels -> {"channel": MaskedPushChannel}
	rootMux.HandleFunc("POST /api/v1/push/channels", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectLANMutate(w, r) {
			return
		}
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "push_channels_unavailable", "api.err.push_channels_unavailable")
			return
		}
		var input notifier.PushChannelInput
		if err := json.NewDecoder(io.LimitReader(r.Body, maxPushChannelBodyBytes)).Decode(&input); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_json", "api.err.invalid_json")
			return
		}
		created, err := wd.Store().Create(input)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		slog.Info("[PushChannels] Created external push channel",
			"id", created.ID, "type", created.Type, "name", created.Name, "enabled", created.Enabled)
		writeJSON(w, http.StatusOK, map[string]any{"channel": created})
	})

	// PUT /api/v1/push/channels/{id} -> {"channel": MaskedPushChannel}
	rootMux.HandleFunc("PUT /api/v1/push/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectLANMutate(w, r) {
			return
		}
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "push_channels_unavailable", "api.err.push_channels_unavailable")
			return
		}
		id := strings.TrimSpace(r.PathValue("id"))
		var input notifier.PushChannelInput
		if err := json.NewDecoder(io.LimitReader(r.Body, maxPushChannelBodyBytes)).Decode(&input); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_json", "api.err.invalid_json")
			return
		}
		updated, err := wd.Store().Update(id, input)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		slog.Info("[PushChannels] Updated external push channel",
			"id", updated.ID, "type", updated.Type, "name", updated.Name, "enabled", updated.Enabled)
		writeJSON(w, http.StatusOK, map[string]any{"channel": updated})
	})

	// DELETE /api/v1/push/channels/{id} -> {"status": "ok", "id": ...}
	rootMux.HandleFunc("DELETE /api/v1/push/channels/{id}", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectLANMutate(w, r) {
			return
		}
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "push_channels_unavailable", "api.err.push_channels_unavailable")
			return
		}
		id := strings.TrimSpace(r.PathValue("id"))
		if err := wd.Store().Delete(id); err != nil {
			writeStoreError(w, err)
			return
		}
		slog.Info("[PushChannels] Deleted external push channel", "id", id)
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "id": id})
	})

	// POST /api/v1/push/channels/{id}/test -> {"status": "ok", "message": ...}
	rootMux.HandleFunc("POST /api/v1/push/channels/{id}/test", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectLANMutate(w, r) {
			return
		}
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "push_channels_unavailable", "api.err.push_channels_unavailable")
			return
		}
		id := strings.TrimSpace(r.PathValue("id"))
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err := wd.SendTestByID(ctx, id); err != nil {
			if errors.Is(err, notifier.ErrChannelNotFound) {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
				return
			}
			if errors.Is(err, notifier.ErrInvalidChannel) {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "test notification delivered",
		})
	})

	// POST /api/v1/push/channels/test -> test draft channel config (merges stored secrets when id is supplied)
	rootMux.HandleFunc("POST /api/v1/push/channels/test", func(w http.ResponseWriter, r *http.Request) {
		setJSONDeadline(w)
		if rejectLANMutate(w, r) {
			return
		}
		wd := getDispatcher()
		if wd == nil || wd.Store() == nil {
			writeGatewayAPIError(w, r, http.StatusServiceUnavailable, "push_channels_unavailable", "api.err.push_channels_unavailable")
			return
		}
		var input notifier.PushChannelInput
		if err := json.NewDecoder(io.LimitReader(r.Body, maxPushChannelBodyBytes)).Decode(&input); err != nil {
			writeGatewayAPIError(w, r, http.StatusBadRequest, "invalid_json", "api.err.invalid_json")
			return
		}
		draft, err := wd.Store().ResolveDraft(input)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		if err := wd.SendTest(ctx, draft); err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{
			"status":  "ok",
			"message": "test notification delivered",
		})
	})
}
