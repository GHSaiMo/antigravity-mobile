package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

const defaultAntigravityVoiceName = "Fola"

// defaultAntigravityVoices mirrors the built-in Gemini Live voice catalog shipped
// by Antigravity Desktop's language_server. Unknown future voices already present
// in ~/.gemini/config/config.json are preserved alongside this list.
var defaultAntigravityVoices = []string{
	"Arlo",
	"Cleo",
	"Finn",
	"Fola",
	"Gero",
	"Lora",
	"Neno",
	"Olin",
	"Tari",
}

// validAntigravityVoiceNameRe matches upstream Antigravity's voice_name validation rule:
// max 64 chars, ASCII letters, digits, and hyphens only.
var validAntigravityVoiceNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// VoiceSettingsResponse is returned by GET and POST/PUT /gateway/voice/settings.
type VoiceSettingsResponse struct {
	VoiceName       string   `json:"voiceName"`
	Explicit        bool     `json:"explicit"`
	AvailableVoices []string `json:"availableVoices"`
	Supported       bool     `json:"supported"`
}

var (
	desktopVoiceMu        sync.RWMutex
	desktopVoicePath      string
	desktopVoiceModTime   time.Time
	desktopVoiceSize      int64
	desktopVoiceCheckedAt time.Time
	desktopVoiceName      string
	desktopVoiceExplicit  bool
	desktopVoiceExists    bool
)

func invalidateDesktopVoiceNameCache() {
	desktopVoiceMu.Lock()
	desktopVoicePath = ""
	desktopVoiceModTime = time.Time{}
	desktopVoiceSize = 0
	desktopVoiceCheckedAt = time.Time{}
	desktopVoiceName = ""
	desktopVoiceExplicit = false
	desktopVoiceExists = false
	desktopVoiceMu.Unlock()
}

func normalizeAntigravityVoiceName(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !validAntigravityVoiceNameRe.MatchString(trimmed) {
		return "", false
	}
	for _, known := range defaultAntigravityVoices {
		if strings.EqualFold(known, trimmed) {
			return known, true
		}
	}
	return trimmed, true
}

func buildAvailableVoiceCatalog(current string) []string {
	out := make([]string, 0, len(defaultAntigravityVoices)+1)
	out = append(out, defaultAntigravityVoices...)
	if current != "" {
		found := false
		for _, v := range out {
			if strings.EqualFold(v, current) {
				found = true
				break
			}
		}
		if !found {
			out = append(out, current)
		}
	}
	return out
}

// readDesktopVoiceNameCached reads Antigravity Desktop's persisted userSettings.voiceName
// from ~/.gemini/config/config.json using a stat-validated cache.
func readDesktopVoiceNameCached() (voiceName string, explicit bool) {
	cfgPath := resolveLocalGeminiConfigPath()
	if cfgPath == "" {
		return "", false
	}
	now := time.Now()
	fi, statErr := os.Stat(cfgPath)
	exists := statErr == nil && fi != nil
	var modTime time.Time
	var size int64
	if exists {
		modTime = fi.ModTime()
		size = fi.Size()
	}

	desktopVoiceMu.RLock()
	if desktopVoicePath == cfgPath && !desktopVoiceCheckedAt.IsZero() {
		if !exists && !desktopVoiceExists {
			v, ex := desktopVoiceName, desktopVoiceExplicit
			desktopVoiceMu.RUnlock()
			return v, ex
		}
		if exists && desktopVoiceExists &&
			desktopVoiceModTime.Equal(modTime) &&
			desktopVoiceSize == size {
			v, ex := desktopVoiceName, desktopVoiceExplicit
			desktopVoiceMu.RUnlock()
			return v, ex
		}
	}
	desktopVoiceMu.RUnlock()

	if !exists {
		desktopVoiceMu.Lock()
		desktopVoicePath = cfgPath
		desktopVoiceModTime = time.Time{}
		desktopVoiceSize = 0
		desktopVoiceCheckedAt = now
		desktopVoiceName = ""
		desktopVoiceExplicit = false
		desktopVoiceExists = false
		desktopVoiceMu.Unlock()
		return "", false
	}

	raw, err := os.ReadFile(cfgPath)
	if err != nil || len(raw) == 0 {
		return "", false
	}
	var doc struct {
		UserSettings map[string]interface{} `json:"userSettings"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return "", false
	}
	if doc.UserSettings != nil {
		if rawStr, ok := doc.UserSettings["voiceName"].(string); ok {
			if normalized, valid := normalizeAntigravityVoiceName(rawStr); valid {
				voiceName = normalized
				explicit = true
			}
		}
	}

	desktopVoiceMu.Lock()
	desktopVoicePath = cfgPath
	desktopVoiceModTime = modTime
	desktopVoiceSize = size
	desktopVoiceCheckedAt = now
	desktopVoiceName = voiceName
	desktopVoiceExplicit = explicit
	desktopVoiceExists = true
	desktopVoiceMu.Unlock()
	return voiceName, explicit
}

func (p *Proxy) isVoiceSettingsSupported() bool {
	if p == nil {
		return true
	}
	if p.IsCLIUpstream() {
		return false
	}
	if p.compat.isFeatureUnavailable(FeatureVoiceCall) {
		return false
	}
	return true
}

// GetVoiceSettings returns the current Antigravity Live Voice voiceName and catalog.
func (p *Proxy) GetVoiceSettings() VoiceSettingsResponse {
	voiceName, explicit := readDesktopVoiceNameCached()
	if !explicit || voiceName == "" {
		voiceName = defaultAntigravityVoiceName
	}
	return VoiceSettingsResponse{
		VoiceName:       voiceName,
		Explicit:        explicit,
		AvailableVoices: buildAvailableVoiceCatalog(voiceName),
		Supported:       p.isVoiceSettingsSupported(),
	}
}

// SetVoiceName updates Antigravity Desktop's userSettings.voiceName via JetboxWriteState
// (so Desktop UI reflects the change live without restart) and ensures ~/.gemini/config/config.json
// persists the value atomically for the next Live Voice session.
func (p *Proxy) SetVoiceName(ctx context.Context, rawVoice string) (VoiceSettingsResponse, int, error) {
	voiceName, ok := normalizeAntigravityVoiceName(rawVoice)
	if !ok {
		return VoiceSettingsResponse{}, http.StatusBadRequest, fmt.Errorf("invalid voiceName %q (must match ^[A-Za-z0-9-]{1,64}$)", rawVoice)
	}
	if !p.isVoiceSettingsSupported() {
		return p.GetVoiceSettings(), http.StatusNotImplemented, fmt.Errorf("voice settings are unavailable on this Antigravity backend")
	}

	upstreamWrote := false
	if p != nil {
		if port, _ := p.ActiveUpstream(); port > 0 {
			rpcCtx := ctx
			if rpcCtx == nil {
				rpcCtx = context.Background()
			}
			rpcCtx, cancel := context.WithTimeout(rpcCtx, 2500*time.Millisecond)
			upBody, status, err := p.callUpstreamRPC(rpcCtx, "JetboxWriteState", map[string]interface{}{
				"userConfig": map[string]interface{}{
					"userSettings": map[string]interface{}{
						"voiceName": voiceName,
					},
				},
			})
			cancel()
			if err == nil && status >= 200 && status < 300 {
				upstreamWrote = true
			} else if err == nil && (status == http.StatusForbidden || status == http.StatusUnauthorized) {
				detail := extractConnectErrorMessage(upBody, "voice change blocked by policy")
				return VoiceSettingsResponse{}, status, fmt.Errorf("%s", detail)
			} else if err != nil || status >= 400 {
				slog.Warn("[Voice] JetboxWriteState for voiceName failed; falling back to local config.json",
					"voiceName", voiceName, "status", status, "err", err)
			}
		}
	}

	needLocalWrite := !upstreamWrote
	if upstreamWrote {
		invalidateDesktopVoiceNameCache()
		if cur, explicit := readDesktopVoiceNameCached(); !explicit || cur != voiceName {
			needLocalWrite = true
		}
	}
	if needLocalWrite {
		if err := mutateLocalGeminiConfig(true, func(doc map[string]interface{}) (bool, error) {
			us, _ := doc["userSettings"].(map[string]interface{})
			if us == nil {
				us = make(map[string]interface{})
			}
			if prev, isStr := us["voiceName"].(string); isStr && prev == voiceName {
				return false, nil
			}
			us["voiceName"] = voiceName
			doc["userSettings"] = us
			return true, nil
		}); err != nil {
			if !upstreamWrote {
				return VoiceSettingsResponse{}, http.StatusInternalServerError, err
			}
			slog.Warn("[Voice] failed to persist voiceName locally after upstream write", "voiceName", voiceName, "err", err)
		}
	}

	invalidateDesktopVoiceNameCache()
	resp := VoiceSettingsResponse{
		VoiceName:       voiceName,
		Explicit:        true,
		AvailableVoices: buildAvailableVoiceCatalog(voiceName),
		Supported:       true,
	}
	return resp, http.StatusOK, nil
}

// HandleVoiceSettings serves GET and POST/PUT /gateway/voice/settings.
func (p *Proxy) HandleVoiceSettings(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(p.GetVoiceSettings())
	case http.MethodPost, http.MethodPut:
		var req struct {
			VoiceName string `json:"voiceName"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid JSON payload", http.StatusBadRequest)
			return
		}
		resp, status, err := p.SetVoiceName(r.Context(), req.VoiceName)
		if err != nil {
			writeJSONError(w, err.Error(), status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	default:
		w.Header().Set("Allow", "GET, POST, PUT")
		writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}
