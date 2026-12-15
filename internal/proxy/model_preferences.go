package proxy

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
)

const maxModelPreferenceIDLen = 128

// ModelPreferenceEntry holds one persisted pair of primary/secondary favorite models.
type ModelPreferenceEntry struct {
	FavoriteModel1 string `json:"favoriteModel1,omitempty"`
	FavoriteModel2 string `json:"favoriteModel2,omitempty"`
	UpdatedAt      string `json:"updatedAt,omitempty"`
	Reset          bool   `json:"reset,omitempty"`
}

// ModelPreferencesStore is the persisted JSON structure in model_preferences.json.
// Preferences are scoped per logged-in Antigravity account email so switching accounts
// restores each account's saved primary/secondary models, while Default carries the
// most recently written preference for newly-seen accounts or offline fallbacks.
type ModelPreferencesStore struct {
	Version  int                             `json:"version"`
	Default  *ModelPreferenceEntry           `json:"default,omitempty"`
	Accounts map[string]ModelPreferenceEntry `json:"accounts,omitempty"`
}

// ModelPreferencesResponse is returned by /gateway/model-preferences and embedded in /gateway/models.
type ModelPreferencesResponse struct {
	Account                   string `json:"account,omitempty"`
	FavoriteModel1            string `json:"favoriteModel1,omitempty"`
	FavoriteModel2            string `json:"favoriteModel2,omitempty"`
	OrchestratorExecutorModel string `json:"orchestratorExecutorModel,omitempty"`
	UpdatedAt                 string `json:"updatedAt,omitempty"`
	Customized                bool   `json:"customized"`
	Source                    string `json:"source,omitempty"` // "account" | "default" | ""
}

var modelPreferencesMu sync.RWMutex

func getModelPreferencesFilePath() string {
	return filepath.Join(config.GetDataDir(), "model_preferences.json")
}

func normalizeAccountKey(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func sanitizeModelPreferenceID(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if len(trimmed) > maxModelPreferenceIDLen {
		return "", fmt.Errorf("model id exceeds max length (%d)", maxModelPreferenceIDLen)
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("model id contains invalid control characters")
		}
	}
	return trimmed, nil
}

func (e ModelPreferenceEntry) hasAny() bool {
	return strings.TrimSpace(e.FavoriteModel1) != "" || strings.TrimSpace(e.FavoriteModel2) != ""
}

func readModelPreferencesStoreLocked() (ModelPreferencesStore, error) {
	filePath := getModelPreferencesFilePath()
	data, err := os.ReadFile(filePath)
	if err != nil {
		if os.IsNotExist(err) {
			return ModelPreferencesStore{
				Version:  1,
				Accounts: map[string]ModelPreferenceEntry{},
			}, nil
		}
		return ModelPreferencesStore{}, fmt.Errorf("failed to read model preferences: %w", err)
	}
	var store ModelPreferencesStore
	if err := json.Unmarshal(data, &store); err != nil {
		return ModelPreferencesStore{}, fmt.Errorf("failed to parse model preferences: %w", err)
	}
	if store.Version == 0 {
		store.Version = 1
	}
	if store.Accounts == nil {
		store.Accounts = map[string]ModelPreferenceEntry{}
	}
	return store, nil
}

func writeModelPreferencesStoreLocked(store ModelPreferencesStore) error {
	filePath := getModelPreferencesFilePath()
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create data directory: %w", err)
	}
	if store.Version == 0 {
		store.Version = 1
	}
	buf, err := json.MarshalIndent(store, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to encode model preferences: %w", err)
	}
	tmpFile := fmt.Sprintf("%s.tmp.%d", filePath, time.Now().UnixNano())
	if err := os.WriteFile(tmpFile, buf, 0644); err != nil {
		return fmt.Errorf("failed to write temp model preferences file: %w", err)
	}
	if err := os.Rename(tmpFile, filePath); err != nil {
		_ = os.Remove(tmpFile)
		return fmt.Errorf("failed to replace model preferences file: %w", err)
	}
	return nil
}

func resolveModelPreferencesFromStore(store ModelPreferencesStore, accountKey string) ModelPreferencesResponse {
	if accountKey != "" {
		if entry, ok := store.Accounts[accountKey]; ok {
			if entry.Reset {
				return ModelPreferencesResponse{
					Account:    accountKey,
					Customized: false,
				}
			}
			if entry.hasAny() {
				return ModelPreferencesResponse{
					Account:        accountKey,
					FavoriteModel1: strings.TrimSpace(entry.FavoriteModel1),
					FavoriteModel2: strings.TrimSpace(entry.FavoriteModel2),
					UpdatedAt:      entry.UpdatedAt,
					Customized:     true,
					Source:         "account",
				}
			}
		}
	}
	if store.Default != nil && store.Default.hasAny() {
		return ModelPreferencesResponse{
			Account:        accountKey,
			FavoriteModel1: strings.TrimSpace(store.Default.FavoriteModel1),
			FavoriteModel2: strings.TrimSpace(store.Default.FavoriteModel2),
			UpdatedAt:      store.Default.UpdatedAt,
			Customized:     true,
			Source:         "default",
		}
	}
	return ModelPreferencesResponse{
		Account:    accountKey,
		Customized: false,
	}
}

func loadModelPreferencesForAccount(accountEmail string) (ModelPreferencesResponse, error) {
	accountKey := normalizeAccountKey(accountEmail)
	modelPreferencesMu.RLock()
	defer modelPreferencesMu.RUnlock()

	store, err := readModelPreferencesStoreLocked()
	if err != nil {
		return ModelPreferencesResponse{}, err
	}
	return resolveModelPreferencesFromStore(store, accountKey), nil
}

func saveModelPreferencesForAccount(accountEmail, rawFav1, rawFav2 string, ifUnset bool) (ModelPreferencesResponse, error) {
	fav1, err := sanitizeModelPreferenceID(rawFav1)
	if err != nil {
		return ModelPreferencesResponse{}, fmt.Errorf("invalid favoriteModel1: %w", err)
	}
	fav2, err := sanitizeModelPreferenceID(rawFav2)
	if err != nil {
		return ModelPreferencesResponse{}, fmt.Errorf("invalid favoriteModel2: %w", err)
	}
	if fav1 == "" && fav2 == "" {
		return ModelPreferencesResponse{}, fmt.Errorf("favoriteModel1 or favoriteModel2 is required")
	}
	accountKey := normalizeAccountKey(accountEmail)

	modelPreferencesMu.Lock()
	defer modelPreferencesMu.Unlock()

	store, err := readModelPreferencesStoreLocked()
	if err != nil {
		return ModelPreferencesResponse{}, err
	}

	if ifUnset {
		existing := resolveModelPreferencesFromStore(store, accountKey)
		if existing.Customized {
			return existing, nil
		}
	}

	var merged ModelPreferenceEntry
	if accountKey != "" {
		if prev, ok := store.Accounts[accountKey]; ok {
			if !prev.Reset {
				merged = prev
			}
		} else if store.Default != nil {
			merged = *store.Default
		}
	} else if store.Default != nil {
		merged = *store.Default
	}
	merged.Reset = false

	if fav1 != "" {
		merged.FavoriteModel1 = fav1
	}
	if fav2 != "" {
		merged.FavoriteModel2 = fav2
	}
	merged.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)

	if accountKey != "" {
		store.Accounts[accountKey] = merged
	}
	defaultCopy := merged
	store.Default = &defaultCopy

	if err := writeModelPreferencesStoreLocked(store); err != nil {
		return ModelPreferencesResponse{}, err
	}

	source := "default"
	if accountKey != "" {
		source = "account"
	}
	return ModelPreferencesResponse{
		Account:        accountKey,
		FavoriteModel1: merged.FavoriteModel1,
		FavoriteModel2: merged.FavoriteModel2,
		UpdatedAt:      merged.UpdatedAt,
		Customized:     true,
		Source:         source,
	}, nil
}

func resetModelPreferencesForAccount(accountEmail string) (ModelPreferencesResponse, error) {
	accountKey := normalizeAccountKey(accountEmail)

	modelPreferencesMu.Lock()
	defer modelPreferencesMu.Unlock()

	if accountKey == "" {
		filePath := getModelPreferencesFilePath()
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			return ModelPreferencesResponse{}, fmt.Errorf("failed to remove model preferences file: %w", err)
		}
		return ModelPreferencesResponse{Customized: false}, nil
	}

	store, err := readModelPreferencesStoreLocked()
	if err != nil {
		return ModelPreferencesResponse{}, err
	}
	// Mark this account explicitly reset so it does not immediately inherit another account's
	// stale store.Default fallback, while removing the file if no active accounts remain.
	store.Accounts[accountKey] = ModelPreferenceEntry{
		Reset:     true,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339Nano),
	}
	hasActiveAccounts := false
	for _, entry := range store.Accounts {
		if !entry.Reset && entry.hasAny() {
			hasActiveAccounts = true
			break
		}
	}
	if !hasActiveAccounts {
		store.Default = nil
		filePath := getModelPreferencesFilePath()
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			return ModelPreferencesResponse{}, fmt.Errorf("failed to remove model preferences file: %w", err)
		}
		return ModelPreferencesResponse{Account: accountKey, Customized: false}, nil
	}
	if err := writeModelPreferencesStoreLocked(store); err != nil {
		return ModelPreferencesResponse{}, err
	}
	return resolveModelPreferencesFromStore(store, accountKey), nil
}

// resolveActiveAccountEmail resolves the currently signed-in Antigravity account email.
// It prefers live language_server GetUserStatus (invalidating its 30s cache when forceRefresh is true)
// and falls back to Cockpit's current_account.json hint when language_server is unreachable.
func (p *Proxy) resolveActiveAccountEmail(forceRefresh bool) string {
	if p != nil {
		if forceRefresh {
			p.invalidateUserStatusCache()
		}
		if email, _, err := p.GetActiveUserStatus(); err == nil {
			if norm := normalizeAccountKey(email); norm != "" {
				return norm
			}
		}
	}
	return normalizeAccountKey(cockpit.CurrentAccountEmailHint())
}

// HandleModelPreferences handles GET, PUT/POST, and DELETE /gateway/model-preferences.
func (p *Proxy) HandleModelPreferences(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		account := strings.TrimSpace(r.URL.Query().Get("account"))
		if account != "" && !cockpit.IsSafeAccountIdentifier(account) {
			writeJSONError(w, "invalid account identifier", http.StatusBadRequest)
			return
		}
		if account == "" {
			account = p.resolveActiveAccountEmail(r.URL.Query().Get("refresh") == "1")
		}
		resp, err := loadModelPreferencesForAccount(account)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !p.IsCLIUpstream() {
			resp.OrchestratorExecutorModel = liveModels.resolveOrchestratorExecutorModelID(readDesktopOrchestratorExecutorModel())
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, resp)

	case http.MethodPut, http.MethodPost:
		var req struct {
			Account                   string  `json:"account,omitempty"`
			FavoriteModel1            string  `json:"favoriteModel1"`
			FavoriteModel2            string  `json:"favoriteModel2"`
			OrchestratorExecutorModel *string `json:"orchestratorExecutorModel,omitempty"`
			IfUnset                   bool    `json:"ifUnset,omitempty"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 16*1024)).Decode(&req); err != nil {
			writeJSONError(w, "invalid request body: "+err.Error(), http.StatusBadRequest)
			return
		}
		account := strings.TrimSpace(req.Account)
		if account != "" && !cockpit.IsSafeAccountIdentifier(account) {
			writeJSONError(w, "invalid account identifier", http.StatusBadRequest)
			return
		}
		if account == "" {
			account = p.resolveActiveAccountEmail(false)
		}

		hasFavUpdate := strings.TrimSpace(req.FavoriteModel1) != "" || strings.TrimSpace(req.FavoriteModel2) != ""
		hasOrchUpdate := req.OrchestratorExecutorModel != nil
		if !hasFavUpdate && !hasOrchUpdate {
			writeJSONError(w, "favoriteModel1, favoriteModel2, or orchestratorExecutorModel is required", http.StatusBadRequest)
			return
		}

		var canonicalExecID string
		var execEnumVal string
		if hasOrchUpdate {
			if _, live := liveModels.snapshot(); !live {
				_ = p.syncLiveModels(r.Context(), false, 0)
			}
			var err error
			canonicalExecID, execEnumVal, err = liveModels.resolveOrchestratorExecutorSelection(*req.OrchestratorExecutorModel)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		}

		var resp ModelPreferencesResponse
		var err error
		if hasFavUpdate {
			resp, err = saveModelPreferencesForAccount(account, req.FavoriteModel1, req.FavoriteModel2, req.IfUnset)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusBadRequest)
				return
			}
		} else {
			resp, err = loadModelPreferencesForAccount(account)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}

		if hasOrchUpdate {
			if err := writeDesktopOrchestratorExecutorModel(execEnumVal); err != nil {
				writeJSONError(w, "failed to persist orchestratorExecutorModel: "+err.Error(), http.StatusInternalServerError)
				return
			}
			liveModels.reapplyOrchestratorExecutor(execEnumVal)
			resp.OrchestratorExecutorModel = canonicalExecID
		} else if !p.IsCLIUpstream() {
			resp.OrchestratorExecutorModel = liveModels.resolveOrchestratorExecutorModelID(readDesktopOrchestratorExecutorModel())
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, resp)

	case http.MethodDelete:
		account := strings.TrimSpace(r.URL.Query().Get("account"))
		if account != "" && !cockpit.IsSafeAccountIdentifier(account) {
			writeJSONError(w, "invalid account identifier", http.StatusBadRequest)
			return
		}
		if account == "" {
			account = p.resolveActiveAccountEmail(false)
		}
		resp, err := resetModelPreferencesForAccount(account)
		if err != nil {
			writeJSONError(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if !p.IsCLIUpstream() {
			resp.OrchestratorExecutorModel = liveModels.resolveOrchestratorExecutorModelID(readDesktopOrchestratorExecutorModel())
		}
		writeWorkflowTemplatesJSON(w, http.StatusOK, resp)

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
