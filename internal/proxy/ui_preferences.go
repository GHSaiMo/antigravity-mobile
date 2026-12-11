package proxy

import (
	"antigravity-mobile/internal/config"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// UIPreferences stores cross-device roaming UI & display preferences persisted on the Gateway.
// Intentionally excludes device-specific preferences (font size scale, light/dark appearance,
// lock-screen privacy, browser audio/notification permissions, voice mode, pairing credentials).
type UIPreferences struct {
	ShowToolDetails            bool   `json:"showToolDetails"`
	ShowRunningTasksExpanded   bool   `json:"showRunningTasksExpanded"`
	ShowAlwaysContextMeter     bool   `json:"showAlwaysContextMeter"`
	NewChatLaunchpadEnabled    bool   `json:"newChatLaunchpadEnabled"`
	WeeklyPaceCursor           bool   `json:"weeklyPaceCursor"`
	ModelPickerQuotaEnabled    bool   `json:"modelPickerQuotaEnabled"`
	ModelPickerQuotaWindow     string `json:"modelPickerQuotaWindow"` // "5h" | "weekly"
	ShowInputBarPermissionChip bool   `json:"showInputBarPermissionChip"`
	ConfirmBeforeStop          bool   `json:"confirmBeforeStop"`
	GroupByWorkspace           bool   `json:"groupByWorkspace"`

	SelectedQuotaBucket      string `json:"selectedQuotaBucket"` // "auto" | "gemini_5h" | "gemini_weekly" | "claude_5h" | "claude_weekly"
	CockpitEmailMasked       bool   `json:"cockpitEmailMasked"`
	ShowDesktopSidebarFilter bool   `json:"showDesktopSidebarFilter"`

	ShareCardSkinID string `json:"shareCardSkinId"` // "auto" | "default-dark" | "default-light" | "solarized-light" | "nord" | "tokyo-night" | "catppuccin-dark" | "everforest-dark"
	DisplayCurrency string `json:"displayCurrency"` // "auto" | "USD" | "CNY" | "JPY" | "EUR" | "HKD" | "TWD" | "KRW" | "GBP" | "SGD" | "THB" | "VND" | "TRY" | "BRL" | "IDR" | "RUB" | "CAD"
	AppLanguage     string `json:"appLanguage"`     // "system" | "zh-CN" | "zh-Hant" | "en" | "ja" | "tr" | "vi" | "ko" | "pt-BR" | "ru" | "es" | "de" | "fr" | "id" | "th" | "it" | "pl" | "ar" | "uk" | "he" | "ms"

	UpdatedAtMs int64 `json:"updatedAtMs"`
}

// UIPreferencesPatch supports safe partial updates across heterogeneous clients.
type UIPreferencesPatch struct {
	ShowToolDetails            *bool   `json:"showToolDetails,omitempty"`
	ShowRunningTasksExpanded   *bool   `json:"showRunningTasksExpanded,omitempty"`
	ShowAlwaysContextMeter     *bool   `json:"showAlwaysContextMeter,omitempty"`
	NewChatLaunchpadEnabled    *bool   `json:"newChatLaunchpadEnabled,omitempty"`
	WeeklyPaceCursor           *bool   `json:"weeklyPaceCursor,omitempty"`
	ModelPickerQuotaEnabled    *bool   `json:"modelPickerQuotaEnabled,omitempty"`
	ModelPickerQuotaWindow     *string `json:"modelPickerQuotaWindow,omitempty"`
	ShowInputBarPermissionChip *bool   `json:"showInputBarPermissionChip,omitempty"`
	ConfirmBeforeStop          *bool   `json:"confirmBeforeStop,omitempty"`
	GroupByWorkspace           *bool   `json:"groupByWorkspace,omitempty"`

	SelectedQuotaBucket      *string `json:"selectedQuotaBucket,omitempty"`
	CockpitEmailMasked       *bool   `json:"cockpitEmailMasked,omitempty"`
	ShowDesktopSidebarFilter *bool   `json:"showDesktopSidebarFilter,omitempty"`

	ShareCardSkinID *string `json:"shareCardSkinId,omitempty"`
	DisplayCurrency *string `json:"displayCurrency,omitempty"`
	AppLanguage     *string `json:"appLanguage,omitempty"`

	IfUnsetOnly bool `json:"ifUnsetOnly,omitempty"`
}

func defaultUIPreferences() UIPreferences {
	return UIPreferences{
		ShowToolDetails:            true,
		ShowRunningTasksExpanded:   true,
		ShowAlwaysContextMeter:     true,
		NewChatLaunchpadEnabled:    false,
		WeeklyPaceCursor:           true,
		ModelPickerQuotaEnabled:    true,
		ModelPickerQuotaWindow:     "5h",
		ShowInputBarPermissionChip: false,
		ConfirmBeforeStop:          false,
		GroupByWorkspace:           true,
		SelectedQuotaBucket:        "gemini_5h",
		CockpitEmailMasked:         false,
		ShowDesktopSidebarFilter:   true,
		ShareCardSkinID:            "auto",
		DisplayCurrency:            "auto",
		AppLanguage:                "system",
		UpdatedAtMs:                0,
	}
}

var (
	uiPrefsMu      sync.Mutex
	uiPrefsLoaded  bool
	uiPrefsPath    string
	uiPrefsState   = defaultUIPreferences()
	uiPrefsSinkMu  sync.RWMutex
	hubUIPrefsSink func(updatedAtMs int64)
)

// SetHubUIPreferencesChangeSink registers the Hub-level broadcaster notified on every UI-preferences mutation.
func SetHubUIPreferencesChangeSink(fn func(updatedAtMs int64)) {
	uiPrefsSinkMu.Lock()
	hubUIPrefsSink = fn
	uiPrefsSinkMu.Unlock()
}

func emitUIPreferencesHubChange(updatedAtMs int64) {
	uiPrefsSinkMu.RLock()
	sink := hubUIPrefsSink
	uiPrefsSinkMu.RUnlock()
	if sink != nil {
		sink(updatedAtMs)
	}
}

func uiPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "ui_preferences.json")
}

func normalizeQuotaWindow(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "weekly":
		return "weekly"
	default:
		return "5h"
	}
}

func normalizeQuotaBucket(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "gemini_5h", "gemini_weekly", "claude_5h", "claude_weekly":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "gemini_5h"
	}
}

func normalizeShareCardSkin(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "auto", "default-dark", "default-light", "solarized-light", "nord", "tokyo-night", "catppuccin-dark", "everforest-dark":
		return strings.ToLower(strings.TrimSpace(v))
	default:
		return "auto"
	}
}

func normalizeDisplayCurrency(v string) string {
	raw := strings.TrimSpace(v)
	if raw == "" || strings.EqualFold(raw, "auto") || strings.EqualFold(raw, "system") {
		return "auto"
	}
	upper := strings.ToUpper(raw)
	switch upper {
	case "USD", "CNY", "JPY", "EUR", "HKD", "TWD", "KRW", "GBP",
		"SGD", "THB", "VND", "TRY", "BRL", "IDR", "RUB", "CAD":
		return upper
	default:
		return "auto"
	}
}

func normalizeAppLanguage(v string) string {
	raw := strings.TrimSpace(v)
	low := strings.ToLower(strings.ReplaceAll(raw, "_", "-"))
	switch {
	case low == "" || low == "system":
		return "system"
	case low == "zh-hant" || strings.HasPrefix(low, "zh-hant-") || low == "zh-tw" || low == "zh-hk" || low == "zh-mo":
		return "zh-Hant"
	case low == "zh" || low == "zh-cn" || strings.HasPrefix(low, "zh-hans"):
		return "zh-CN"
	case low == "en" || strings.HasPrefix(low, "en-"):
		return "en"
	case low == "ja" || strings.HasPrefix(low, "ja-"):
		return "ja"
	case low == "tr" || strings.HasPrefix(low, "tr-"):
		return "tr"
	case low == "vi" || strings.HasPrefix(low, "vi-"):
		return "vi"
	case low == "ko" || strings.HasPrefix(low, "ko-"):
		return "ko"
	case low == "pt" || strings.HasPrefix(low, "pt-"):
		return "pt-BR"
	case low == "ru" || strings.HasPrefix(low, "ru-"):
		return "ru"
	case low == "es" || strings.HasPrefix(low, "es-"):
		return "es"
	case low == "de" || strings.HasPrefix(low, "de-"):
		return "de"
	case low == "fr" || strings.HasPrefix(low, "fr-"):
		return "fr"
	case low == "id" || strings.HasPrefix(low, "id-") || low == "in" || strings.HasPrefix(low, "in-"):
		return "id"
	case low == "th" || strings.HasPrefix(low, "th-"):
		return "th"
	case low == "it" || strings.HasPrefix(low, "it-"):
		return "it"
	case low == "pl" || strings.HasPrefix(low, "pl-"):
		return "pl"
	case low == "ar" || strings.HasPrefix(low, "ar-"):
		return "ar"
	case low == "uk" || strings.HasPrefix(low, "uk-"):
		return "uk"
	case low == "he" || strings.HasPrefix(low, "he-") || low == "iw" || strings.HasPrefix(low, "iw-"):
		return "he"
	case low == "ms" || strings.HasPrefix(low, "ms-"):
		return "ms"
	default:
		return "system"
	}
}

func ensureUIPrefsLoadedLocked() {
	wantPath := uiPrefsFilePath()
	if uiPrefsLoaded && uiPrefsPath == wantPath {
		return
	}
	uiPrefsPath = wantPath
	uiPrefsState = defaultUIPreferences()
	uiPrefsLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	// Decode into a patch-like struct so missing fields on older disk snapshots inherit defaults safely.
	var disk UIPreferencesPatch
	if json.Unmarshal(data, &disk) != nil {
		return
	}
	applyPatchToUIPrefs(&uiPrefsState, disk)
	var meta struct {
		UpdatedAtMs int64 `json:"updatedAtMs"`
	}
	if json.Unmarshal(data, &meta) == nil && meta.UpdatedAtMs > 0 {
		uiPrefsState.UpdatedAtMs = meta.UpdatedAtMs
	}
}

func applyPatchToUIPrefs(dst *UIPreferences, patch UIPreferencesPatch) {
	if patch.ShowToolDetails != nil {
		dst.ShowToolDetails = *patch.ShowToolDetails
	}
	if patch.ShowRunningTasksExpanded != nil {
		dst.ShowRunningTasksExpanded = *patch.ShowRunningTasksExpanded
	}
	if patch.ShowAlwaysContextMeter != nil {
		dst.ShowAlwaysContextMeter = *patch.ShowAlwaysContextMeter
	}
	if patch.NewChatLaunchpadEnabled != nil {
		dst.NewChatLaunchpadEnabled = *patch.NewChatLaunchpadEnabled
	}
	if patch.WeeklyPaceCursor != nil {
		dst.WeeklyPaceCursor = *patch.WeeklyPaceCursor
	}
	if patch.ModelPickerQuotaEnabled != nil {
		dst.ModelPickerQuotaEnabled = *patch.ModelPickerQuotaEnabled
	}
	if patch.ModelPickerQuotaWindow != nil {
		dst.ModelPickerQuotaWindow = normalizeQuotaWindow(*patch.ModelPickerQuotaWindow)
	}
	if patch.ShowInputBarPermissionChip != nil {
		dst.ShowInputBarPermissionChip = *patch.ShowInputBarPermissionChip
	}
	if patch.ConfirmBeforeStop != nil {
		dst.ConfirmBeforeStop = *patch.ConfirmBeforeStop
	}
	if patch.GroupByWorkspace != nil {
		dst.GroupByWorkspace = *patch.GroupByWorkspace
	}
	if patch.SelectedQuotaBucket != nil {
		dst.SelectedQuotaBucket = normalizeQuotaBucket(*patch.SelectedQuotaBucket)
	}
	if patch.CockpitEmailMasked != nil {
		dst.CockpitEmailMasked = *patch.CockpitEmailMasked
	}
	if patch.ShowDesktopSidebarFilter != nil {
		dst.ShowDesktopSidebarFilter = *patch.ShowDesktopSidebarFilter
	}
	if patch.ShareCardSkinID != nil {
		dst.ShareCardSkinID = normalizeShareCardSkin(*patch.ShareCardSkinID)
	}
	if patch.DisplayCurrency != nil {
		dst.DisplayCurrency = normalizeDisplayCurrency(*patch.DisplayCurrency)
	}
	if patch.AppLanguage != nil {
		dst.AppLanguage = normalizeAppLanguage(*patch.AppLanguage)
	}
}

func saveUIPrefsLocked(next UIPreferences) error {
	if uiPrefsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(uiPrefsPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicSync(uiPrefsPath, append(data, '\n'), 0o600)
}

// GetActiveUIPreferences returns the current roaming UI preferences snapshot.
func GetActiveUIPreferences() UIPreferences {
	uiPrefsMu.Lock()
	defer uiPrefsMu.Unlock()
	ensureUIPrefsLoadedLocked()
	return uiPrefsState
}

// ResetUIPreferencesCache reloads ui_preferences.json on next access (used in tests).
func ResetUIPreferencesCache() {
	uiPrefsMu.Lock()
	uiPrefsLoaded = false
	uiPrefsPath = ""
	uiPrefsMu.Unlock()
}

// ApplyUIPreferencesPatch merges partial updates into ~/.multigravity/ui_preferences.json.
func (p *Proxy) ApplyUIPreferencesPatch(patch UIPreferencesPatch) (UIPreferences, bool, error) {
	uiPrefsMu.Lock()
	ensureUIPrefsLoadedLocked()

	if patch.IfUnsetOnly && uiPrefsState.UpdatedAtMs > 0 {
		out := uiPrefsState
		uiPrefsMu.Unlock()
		return out, false, nil
	}

	before := uiPrefsState
	next := before
	applyPatchToUIPrefs(&next, patch)
	changed := next != before || next.UpdatedAtMs == 0

	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= next.UpdatedAtMs {
			nowMs = next.UpdatedAtMs + 1
		}
		next.UpdatedAtMs = nowMs
		if err := saveUIPrefsLocked(next); err != nil {
			uiPrefsMu.Unlock()
			return UIPreferences{}, false, err
		}
		uiPrefsState = next
	}

	out := uiPrefsState
	uiPrefsMu.Unlock()

	if changed {
		if p != nil {
			p.events.NotifyUIPreferencesChanged()
			p.events.requestCheck()
		}
		emitUIPreferencesHubChange(out.UpdatedAtMs)
	}
	return out, changed, nil
}

// HandleUIPreferences serves GET and POST /gateway/ui-preferences.
func (p *Proxy) HandleUIPreferences(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, GetActiveUIPreferences())
	case http.MethodPost:
		var patch UIPreferencesPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		updated, _, err := p.ApplyUIPreferencesPatch(patch)
		if err != nil {
			writeJSONError(w, "failed to persist ui preferences: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, updated)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
