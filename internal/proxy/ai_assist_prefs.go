package proxy

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

// AIAssistPrefs holds gateway-persisted, cross-device AI Assist preferences.
// All capabilities default to opt-in (false) so no extra model calls are issued unexpectedly.
type AIAssistPrefs struct {
	TitleTranslateEnabled       bool   `json:"titleTranslateEnabled"`
	TitleTranslateEnabledAt     string `json:"titleTranslateEnabledAt,omitempty"` // RFC3339 timestamp; only conversations created after enabling are auto-translated
	TitleTranslateLang          string `json:"titleTranslateLang,omitempty"`      // BCP-47 tag (e.g. "zh-Hans", "ja", "pt-BR"), empty = auto
	TitleTranslateLangName      string `json:"titleTranslateLangName,omitempty"`  // English display name (e.g. "Simplified Chinese", "Portuguese")
	StepPlanTranslateEnabled    bool   `json:"stepPlanTranslateEnabled"`
	FocusTranslateEnabled       bool   `json:"focusTranslateEnabled"`
	StepDetailTranslateEnabled  bool   `json:"stepDetailTranslateEnabled"`
	NextPromptEnabled           bool   `json:"nextPromptEnabled"`
	PostCompactRehydrateEnabled bool   `json:"postCompactRehydrateEnabled"`
}

// AIAssistPrefsPatch supports partial updates from mobile/web settings clients.
type AIAssistPrefsPatch struct {
	TitleTranslateEnabled       *bool   `json:"titleTranslateEnabled,omitempty"`
	TitleTranslateLang          *string `json:"titleTranslateLang,omitempty"`
	TitleTranslateLangName      *string `json:"titleTranslateLangName,omitempty"`
	StepPlanTranslateEnabled    *bool   `json:"stepPlanTranslateEnabled,omitempty"`
	FocusTranslateEnabled       *bool   `json:"focusTranslateEnabled,omitempty"`
	StepDetailTranslateEnabled  *bool   `json:"stepDetailTranslateEnabled,omitempty"`
	NextPromptEnabled           *bool   `json:"nextPromptEnabled,omitempty"`
	PostCompactRehydrateEnabled *bool   `json:"postCompactRehydrateEnabled,omitempty"`
}

// AIAssistStatusResponse is returned by GET and POST /gateway/ai-assist/prefs.
type AIAssistStatusResponse struct {
	Prefs                  AIAssistPrefs `json:"prefs"`
	ModelID                string        `json:"modelId"`
	ModelName              string        `json:"modelName"`
	ResolvedLang           string        `json:"resolvedLang"`
	ResolvedLangName       string        `json:"resolvedLangName"`
	Available              bool          `json:"available"`
	RehydrateHookInstalled bool          `json:"rehydrateHookInstalled"`
}

type aiAssistPrefsStore struct {
	mu     sync.RWMutex
	loaded bool
	path   string
	prefs  AIAssistPrefs
}

func envBoolDefaultFalse(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "on", "yes":
		return true
	default:
		return false
	}
}

func defaultAIAssistPrefs() AIAssistPrefs {
	titleEnabled := envBoolDefaultFalse("MGY_AI_TITLE_TRANSLATE")
	enabledAt := ""
	if titleEnabled {
		enabledAt = time.Now().UTC().Format(time.RFC3339Nano)
	}
	return AIAssistPrefs{
		TitleTranslateEnabled:       titleEnabled,
		TitleTranslateEnabledAt:     enabledAt,
		StepPlanTranslateEnabled:    envBoolDefaultFalse("MGY_AI_STEP_PLAN_TRANSLATE"),
		FocusTranslateEnabled:       envBoolDefaultFalse("MGY_AI_FOCUS_TRANSLATE"),
		StepDetailTranslateEnabled:  envBoolDefaultFalse("MGY_AI_STEP_DETAIL_TRANSLATE"),
		NextPromptEnabled:           envBoolDefaultFalse("MGY_AI_NEXT_PROMPT"),
		PostCompactRehydrateEnabled: envBoolDefaultFalse("MGY_POST_COMPACT_REHYDRATE"),
	}
}

func aiAssistPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "ai_assist_prefs.json")
}

func (s *aiAssistPrefsStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.prefs, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0600); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *aiAssistPrefsStore) ensureLoadedLocked() {
	wantPath := aiAssistPrefsFilePath()
	if s.loaded && s.path == wantPath {
		return
	}
	s.path = wantPath
	s.prefs = defaultAIAssistPrefs()
	s.loaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk struct {
		AIAssistPrefsPatch
		TitleTranslateEnabledAt string `json:"titleTranslateEnabledAt,omitempty"`
	}
	if err := json.Unmarshal(data, &disk); err != nil {
		slog.Warn("[AIAssist] Failed to parse ai_assist_prefs.json, using defaults", "err", err)
		return
	}
	applyAIAssistPrefsPatch(&s.prefs, disk.AIAssistPrefsPatch)
	if s.prefs.TitleTranslateEnabled {
		if _, ok := parseSummaryTimestamp(disk.TitleTranslateEnabledAt); ok {
			s.prefs.TitleTranslateEnabledAt = strings.TrimSpace(disk.TitleTranslateEnabledAt)
		} else {
			// Backfill a "now" watermark on upgrade so previously existing conversations are never rewritten.
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
			_ = s.saveLocked()
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
}

func applyAIAssistPrefsPatch(dst *AIAssistPrefs, patch AIAssistPrefsPatch) {
	if patch.TitleTranslateEnabled != nil {
		dst.TitleTranslateEnabled = *patch.TitleTranslateEnabled
	}
	if patch.TitleTranslateLang != nil {
		lang := strings.TrimSpace(*patch.TitleTranslateLang)
		if strings.EqualFold(lang, "auto") || strings.EqualFold(lang, "system") {
			lang = ""
		}
		if len(lang) <= 32 {
			if patch.TitleTranslateLangName == nil && (lang != dst.TitleTranslateLang || lang == "") {
				// Prevent stale English language name from leaking across language switches or reset to auto.
				dst.TitleTranslateLangName = ""
			}
			dst.TitleTranslateLang = lang
		}
	}
	if patch.TitleTranslateLangName != nil {
		name := strings.TrimSpace(*patch.TitleTranslateLangName)
		if len(name) <= 64 {
			dst.TitleTranslateLangName = name
		}
	}
	if patch.StepPlanTranslateEnabled != nil {
		dst.StepPlanTranslateEnabled = *patch.StepPlanTranslateEnabled
	}
	if patch.FocusTranslateEnabled != nil {
		dst.FocusTranslateEnabled = *patch.FocusTranslateEnabled
	}
	if patch.StepDetailTranslateEnabled != nil {
		dst.StepDetailTranslateEnabled = *patch.StepDetailTranslateEnabled
	}
	if patch.NextPromptEnabled != nil {
		dst.NextPromptEnabled = *patch.NextPromptEnabled
	}
	if patch.PostCompactRehydrateEnabled != nil {
		dst.PostCompactRehydrateEnabled = *patch.PostCompactRehydrateEnabled
	}
}

func (s *aiAssistPrefsStore) Get() AIAssistPrefs {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	return s.prefs
}

func (s *aiAssistPrefsStore) Update(patch AIAssistPrefsPatch) (AIAssistPrefs, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ensureLoadedLocked()
	wasEnabled := s.prefs.TitleTranslateEnabled
	applyAIAssistPrefsPatch(&s.prefs, patch)
	if s.prefs.TitleTranslateEnabled {
		if !wasEnabled || strings.TrimSpace(s.prefs.TitleTranslateEnabledAt) == "" {
			s.prefs.TitleTranslateEnabledAt = time.Now().UTC().Format(time.RFC3339Nano)
		}
	} else {
		s.prefs.TitleTranslateEnabledAt = ""
	}
	out := s.prefs

	if err := s.saveLocked(); err != nil {
		return out, err
	}
	return out, nil
}

// AIAssistPrefs returns the current gateway AI Assist preferences snapshot.
func (p *Proxy) AIAssistPrefs() AIAssistPrefs {
	if p == nil {
		return defaultAIAssistPrefs()
	}
	return p.aiAssistPrefs.Get()
}

func (p *Proxy) buildAIAssistStatus(r *http.Request) AIAssistStatusResponse {
	prefs := p.AIAssistPrefs()
	model := p.ResolveAIAssistModel(r.Context())
	var resolvedLang, resolvedLangName string
	if strings.TrimSpace(prefs.TitleTranslateLang) != "" {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(prefs.TitleTranslateLang, prefs.TitleTranslateLangName)
	} else {
		resolvedLang, resolvedLangName = normalizeTitleTargetLang(resolveRequestNativeLocale(r), "")
	}
	return AIAssistStatusResponse{
		Prefs:                  prefs,
		ModelID:                model.ID,
		ModelName:              model.Name,
		ResolvedLang:           resolvedLang,
		ResolvedLangName:       resolvedLangName,
		Available:              p.IsAIAssistAvailable(),
		RehydrateHookInstalled: IsPostCompactRehydrateHookInstalled(),
	}
}

// HandleAIAssistPrefs serves GET/POST /gateway/ai-assist/prefs.
func (p *Proxy) HandleAIAssistPrefs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, p.buildAIAssistStatus(r))
	case http.MethodPost, http.MethodPatch, http.MethodPut:
		var patch AIAssistPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		prev := p.AIAssistPrefs()
		updated, err := p.aiAssistPrefs.Update(patch)
		if err != nil {
			writeJSONError(w, "failed to save preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		if !prev.TitleTranslateEnabled && updated.TitleTranslateEnabled {
			p.onTitleTranslateEnabled()
		} else if prev.TitleTranslateEnabled && !updated.TitleTranslateEnabled {
			p.onTitleTranslateDisabled()
		}
		// If next-prompt suggestions were disabled, immediately clear cached suggestions and notify active streams.
		if prev.NextPromptEnabled && !updated.NextPromptEnabled {
			p.clearAllNextPromptCache()
		}
		// Sync ~/.gemini/config/hooks.json whenever PostCompactRehydrateEnabled is explicitly updated.
		if patch.PostCompactRehydrateEnabled != nil {
			if hErr := SyncPostCompactRehydrateHook(updated.PostCompactRehydrateEnabled); hErr != nil {
				slog.Warn("[AIAssist] Failed to sync post-compact rehydration hook", "enabled", updated.PostCompactRehydrateEnabled, "err", hErr)
				// Roll back pref if hook registration failed so UI never claims active when hooks.json wasn't updated.
				if updated.PostCompactRehydrateEnabled {
					f := false
					_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{PostCompactRehydrateEnabled: &f})
					writeJSONError(w, "failed to configure hooks.json: "+hErr.Error(), http.StatusInternalServerError)
					return
				}
			}
		}
		// If live step-plan / focus translation switches or target language changed, immediately wake active streams.
		if prev.TitleTranslateLang != updated.TitleTranslateLang {
			p.clearTitleTranslateBackoff()
		}
		if prev.StepPlanTranslateEnabled != updated.StepPlanTranslateEnabled ||
			prev.FocusTranslateEnabled != updated.FocusTranslateEnabled ||
			prev.TitleTranslateLang != updated.TitleTranslateLang {
			p.liveTextTranslator.BumpPrefsVersion()
			p.notifyAllStreamTouch()
		}
		writeJSONOK(w, p.buildAIAssistStatus(r))
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}

func writeJSONOK(w http.ResponseWriter, payload interface{}) {
	data, err := json.Marshal(payload)
	if err != nil {
		writeJSONError(w, "marshal error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
