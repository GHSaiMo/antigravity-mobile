package proxy

import (
	"antigravity-mobile/internal/config"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	DefaultMaxPreviewMB  = 20
	DefaultMaxDownloadMB = 0 // 0 means unlimited on LAN direct HTTP streaming (Relay stays hard-capped at 64 MiB)
)

// FileTransferPrefs stores user-configurable inline preview and file download size limits (in MiB).
// MaxPreviewMB caps in-browser / inline file preview so oversized files are blocked from preview
// and offered as direct disk-streamed downloads instead.
// MaxDownloadMB caps single-file downloads on LAN (0 = unlimited); over E2EE relay transport,
// single-file preview and download are always hard-capped at 64 MiB regardless of this setting.
type FileTransferPrefs struct {
	MaxPreviewMB  int   `json:"maxPreviewMB"`
	MaxDownloadMB int   `json:"maxDownloadMB"`
	UpdatedAtMs   int64 `json:"updatedAtMs"`
}

type FileTransferPrefsPatch struct {
	MaxPreviewMB  *int `json:"maxPreviewMB,omitempty"`
	MaxDownloadMB *int `json:"maxDownloadMB,omitempty"`
}

var (
	fileTransferPrefsMu     sync.Mutex
	fileTransferPrefsLoaded bool
	fileTransferPrefsPath   string
	fileTransferPrefsState  = FileTransferPrefs{
		MaxPreviewMB:  DefaultMaxPreviewMB,
		MaxDownloadMB: DefaultMaxDownloadMB,
	}
)

func fileTransferPrefsFilePath() string {
	return filepath.Join(config.GetDataDir(), "file_transfer_prefs.json")
}

func normalizeMaxPreviewMB(v int) int {
	if v <= 0 {
		return DefaultMaxPreviewMB
	}
	if v < 5 {
		return 5
	}
	if v > 2048 {
		return 2048
	}
	return v
}

func normalizeMaxDownloadMB(v int) int {
	if v <= 0 {
		return 0 // 0 = unlimited
	}
	if v < 10 {
		return 10
	}
	if v > 102400 { // 100 GiB sanity ceiling
		return 102400
	}
	return v
}

func ensureFileTransferPrefsLoadedLocked() {
	wantPath := fileTransferPrefsFilePath()
	if fileTransferPrefsLoaded && fileTransferPrefsPath == wantPath {
		return
	}
	fileTransferPrefsPath = wantPath
	fileTransferPrefsState = FileTransferPrefs{
		MaxPreviewMB:  DefaultMaxPreviewMB,
		MaxDownloadMB: DefaultMaxDownloadMB,
	}
	fileTransferPrefsLoaded = true

	data, err := os.ReadFile(wantPath)
	if err != nil {
		return
	}
	var disk FileTransferPrefs
	if json.Unmarshal(data, &disk) != nil {
		return
	}
	fileTransferPrefsState.MaxPreviewMB = normalizeMaxPreviewMB(disk.MaxPreviewMB)
	fileTransferPrefsState.MaxDownloadMB = normalizeMaxDownloadMB(disk.MaxDownloadMB)
	if fileTransferPrefsState.MaxDownloadMB > 0 && fileTransferPrefsState.MaxPreviewMB > fileTransferPrefsState.MaxDownloadMB {
		fileTransferPrefsState.MaxPreviewMB = fileTransferPrefsState.MaxDownloadMB
	}
	fileTransferPrefsState.UpdatedAtMs = disk.UpdatedAtMs
}

func saveFileTransferPrefsLocked() error {
	if fileTransferPrefsPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(fileTransferPrefsPath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(fileTransferPrefsState, "", "  ")
	if err != nil {
		return err
	}
	tmp := fileTransferPrefsPath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, fileTransferPrefsPath); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// GetActiveFileTransferPrefs returns the current inline preview and download size limits.
func GetActiveFileTransferPrefs() FileTransferPrefs {
	fileTransferPrefsMu.Lock()
	defer fileTransferPrefsMu.Unlock()
	ensureFileTransferPrefsLoadedLocked()
	return fileTransferPrefsState
}

// ResetFileTransferPrefsCache reloads file_transfer_prefs.json on next access (used in tests).
func ResetFileTransferPrefsCache() {
	fileTransferPrefsMu.Lock()
	fileTransferPrefsLoaded = false
	fileTransferPrefsPath = ""
	fileTransferPrefsMu.Unlock()
}

// ApplyFileTransferPrefsPatch updates and persists file preview/download limits.
func (p *Proxy) ApplyFileTransferPrefsPatch(patch FileTransferPrefsPatch) (FileTransferPrefs, error) {
	fileTransferPrefsMu.Lock()
	ensureFileTransferPrefsLoadedLocked()

	prev := fileTransferPrefsState
	if patch.MaxPreviewMB != nil {
		fileTransferPrefsState.MaxPreviewMB = normalizeMaxPreviewMB(*patch.MaxPreviewMB)
	}
	if patch.MaxDownloadMB != nil {
		fileTransferPrefsState.MaxDownloadMB = normalizeMaxDownloadMB(*patch.MaxDownloadMB)
	}
	if fileTransferPrefsState.MaxDownloadMB > 0 && fileTransferPrefsState.MaxPreviewMB > fileTransferPrefsState.MaxDownloadMB {
		fileTransferPrefsState.MaxPreviewMB = fileTransferPrefsState.MaxDownloadMB
	}

	changed := fileTransferPrefsState.MaxPreviewMB != prev.MaxPreviewMB ||
		fileTransferPrefsState.MaxDownloadMB != prev.MaxDownloadMB ||
		fileTransferPrefsState.UpdatedAtMs == 0

	if changed {
		nowMs := time.Now().UnixMilli()
		if nowMs <= fileTransferPrefsState.UpdatedAtMs {
			nowMs = fileTransferPrefsState.UpdatedAtMs + 1
		}
		fileTransferPrefsState.UpdatedAtMs = nowMs
		if err := saveFileTransferPrefsLocked(); err != nil {
			fileTransferPrefsState = prev
			fileTransferPrefsMu.Unlock()
			return prev, err
		}
	}

	res := fileTransferPrefsState
	fileTransferPrefsMu.Unlock()
	return res, nil
}

// HandleFileLimits serves GET and POST /gateway/file-limits.
func (p *Proxy) HandleFileLimits(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		writeJSONOK(w, GetActiveFileTransferPrefs())
	case http.MethodPost:
		var patch FileTransferPrefsPatch
		if err := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&patch); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := p.ApplyFileTransferPrefsPatch(patch)
		if err != nil {
			writeJSONError(w, "failed to save file limits: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSONOK(w, resp)
	default:
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
	}
}
