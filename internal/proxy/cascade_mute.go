package proxy

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

type mutedCascadesStore struct {
	Version int      `json:"version"`
	Muted   []string `json:"muted"`
}

var (
	mutedCascadesMu       sync.RWMutex
	mutedCascadesLoaded   bool
	mutedCascadesFilePath string
	mutedCascadesSet      map[string]bool
)

func getMutedCascadesFilePath() string {
	return filepath.Join(config.GetDataDir(), "muted_cascades.json")
}

func ensureMutedCascadesLoadedLocked() {
	path := getMutedCascadesFilePath()
	if mutedCascadesLoaded && mutedCascadesFilePath == path {
		return
	}
	mutedCascadesFilePath = path
	mutedCascadesSet = make(map[string]bool)
	mutedCascadesLoaded = true

	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var store mutedCascadesStore
	if err := json.Unmarshal(data, &store); err != nil {
		return
	}
	for _, cid := range store.Muted {
		if cid = strings.TrimSpace(cid); cid != "" {
			mutedCascadesSet[cid] = true
		}
	}
}

func saveMutedCascadesLocked() {
	path := mutedCascadesFilePath
	if path == "" {
		path = getMutedCascadesFilePath()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		slog.Warn("[Proxy] Failed to create data dir for muted_cascades.json", "err", err)
		return
	}
	ids := make([]string, 0, len(mutedCascadesSet))
	for cid, muted := range mutedCascadesSet {
		if muted && strings.TrimSpace(cid) != "" {
			ids = append(ids, cid)
		}
	}
	sort.Strings(ids)
	store := mutedCascadesStore{
		Version: 1,
		Muted:   ids,
	}
	data, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		slog.Warn("[Proxy] Failed to write muted_cascades.json temp file", "err", err)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		slog.Warn("[Proxy] Failed to atomically replace muted_cascades.json", "err", err)
	}
}

// SetCascadeMuted updates and persists whether remote push notifications are muted for cascadeID.
// Returns true if the stored state changed.
func SetCascadeMuted(cascadeID string, muted bool) bool {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return false
	}
	mutedCascadesMu.Lock()
	defer mutedCascadesMu.Unlock()
	ensureMutedCascadesLoadedLocked()
	cur := mutedCascadesSet[cascadeID]
	if cur == muted {
		return false
	}
	if muted {
		mutedCascadesSet[cascadeID] = true
	} else {
		delete(mutedCascadesSet, cascadeID)
	}
	saveMutedCascadesLocked()
	return true
}

// ClearCascadeMuted removes any persisted mute state for cascadeID (e.g. after conversation deletion).
func ClearCascadeMuted(cascadeID string) {
	SetCascadeMuted(cascadeID, false)
}

// IsCascadeMuted reports whether remote push notifications are muted for cascadeID.
func IsCascadeMuted(cascadeID string) bool {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return false
	}
	path := getMutedCascadesFilePath()
	mutedCascadesMu.RLock()
	if mutedCascadesLoaded && mutedCascadesFilePath == path {
		muted := mutedCascadesSet[cascadeID]
		mutedCascadesMu.RUnlock()
		return muted
	}
	mutedCascadesMu.RUnlock()

	mutedCascadesMu.Lock()
	ensureMutedCascadesLoadedLocked()
	muted := mutedCascadesSet[cascadeID]
	mutedCascadesMu.Unlock()
	return muted
}

// ListMutedCascades returns a sorted slice of currently muted cascade IDs.
func ListMutedCascades() []string {
	mutedCascadesMu.Lock()
	ensureMutedCascadesLoadedLocked()
	ids := make([]string, 0, len(mutedCascadesSet))
	for cid, muted := range mutedCascadesSet {
		if muted && strings.TrimSpace(cid) != "" {
			ids = append(ids, cid)
		}
	}
	mutedCascadesMu.Unlock()
	sort.Strings(ids)
	return ids
}

// HandleMuteCascade serves GET/POST /gateway/cascade/mute for per-session push notification muting.
func (p *Proxy) HandleMuteCascade(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"mutedIds": ListMutedCascades(),
		})
		return
	}
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	var req struct {
		CascadeID string `json:"cascadeId"`
		Muted     *bool  `json:"muted"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "잘못된 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}
	muted := true
	if req.Muted != nil {
		muted = *req.Muted
	}
	changed := SetCascadeMuted(cid, muted)
	p.invalidateAllTrajectories()
	if changed {
		p.notifyEnrichedListChanged()
	}
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": cid,
		"muted":     muted,
	})
}
