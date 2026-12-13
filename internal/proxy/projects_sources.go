package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/procutil"
)

type vscdbHistoryEntry struct {
	FolderURI string `json:"folderUri"`
	Workspace *struct {
		ConfigPath string `json:"configPath"`
	} `json:"workspace"`
	FileURI string `json:"fileUri"`
}

type vscdbHistory struct {
	Entries []vscdbHistoryEntry `json:"entries"`
}

func getAntigravityAppStoragePaths() []string {
	var paths []string
	if appData := os.Getenv("APPDATA"); appData != "" {
		paths = append(paths,
			filepath.Join(appData, "Antigravity", "app_storage.json"),
			filepath.Join(appData, "Antigravity IDE", "app_storage.json"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, "Library", "Application Support", "Antigravity", "app_storage.json"),
			filepath.Join(home, "Library", "Application Support", "Antigravity IDE", "app_storage.json"),
			filepath.Join(home, "AppData", "Roaming", "Antigravity", "app_storage.json"),
			filepath.Join(home, "AppData", "Roaming", "Antigravity IDE", "app_storage.json"),
			filepath.Join(home, ".config", "Antigravity", "app_storage.json"),
			filepath.Join(home, ".config", "Antigravity IDE", "app_storage.json"),
		)
	}
	return paths
}

// getGeminiConfigProjectsDirs returns directories where Antigravity 2.0 / Gemini project configs reside.
func getGeminiConfigProjectsDirs() []string {
	var dirs []string
	if envAppDir := os.Getenv("ANTIGRAVITY_APP_DATA_DIR"); envAppDir != "" {
		parent := filepath.Dir(envAppDir)
		dirs = append(dirs, filepath.Join(parent, "config", "projects"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs,
			filepath.Join(home, ".gemini", "config", "projects"),
		)
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		dirs = append(dirs,
			filepath.Join(appData, "Gemini", "config", "projects"),
			filepath.Join(appData, ".gemini", "config", "projects"),
			filepath.Join(appData, "Antigravity", "config", "projects"),
		)
	}
	return dirs
}

type geminiProjectConfigFile struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	IsWorkspaceOnly  bool   `json:"isWorkspaceOnly"`
	Archived         bool   `json:"archived"`
	ProjectResources *struct {
		Resources []struct {
			FolderURI string `json:"folderUri"`
			GitFolder *struct {
				FolderURI string `json:"folderUri"`
			} `json:"gitFolder"`
		} `json:"resources"`
	} `json:"projectResources"`
	Sidecar *struct {
		SidecarID string `json:"sidecarId"`
	} `json:"sidecar,omitempty"`
}

// sidecarProjectInfo captures metadata for a shadow project auto-created for an Antigravity sidecar
// (such as a scheduled task / automation or a UI plugin).
type sidecarProjectInfo struct {
	ProjectID    string
	SidecarID    string
	Name         string
	IsAutomation bool
}

var (
	geminiCfgCacheMu            sync.RWMutex
	cachedSidecarProjStamp      string
	cachedSidecarProjAt         time.Time
	cachedSidecarProjByID       map[string]sidecarProjectInfo
	cachedSidecarProjBySID      map[string]sidecarProjectInfo
	cachedGeminiCfgProjStamp    string
	cachedGeminiCfgProjAt       time.Time
	cachedGeminiCfgProjects     []ProjectItem
	cachedGeminiVirtualProjByID map[string]string
	cachedGeminiAutoRootStamp   string
	cachedGeminiAutoRootAt      time.Time
	cachedGeminiAutoRoots       []string
	cachedWSStorageRootStamp    string
	cachedWSStorageRootAt       time.Time
	cachedWSStorageAutoRoots    []string
)

func invalidateGeminiConfigCaches() {
	geminiCfgCacheMu.Lock()
	cachedSidecarProjStamp = ""
	cachedSidecarProjByID = nil
	cachedSidecarProjBySID = nil
	cachedGeminiCfgProjStamp = ""
	cachedGeminiCfgProjects = nil
	cachedGeminiVirtualProjByID = nil
	cachedGeminiAutoRootStamp = ""
	cachedGeminiAutoRoots = nil
	cachedWSStorageRootStamp = ""
	cachedWSStorageAutoRoots = nil
	geminiCfgCacheMu.Unlock()
}

// isSidecarAutomationByID determines whether a sidecar is a scheduled task / automation
// (mirroring Antigravity desktop's eS(): !hasWebUi && !strings.Contains(sidecarId, "/")).
func isSidecarAutomationByID(configDir, sidecarID string) bool {
	sid := strings.TrimSpace(sidecarID)
	if sid == "" || strings.Contains(sid, "/") {
		return false
	}
	if configDir != "" && isSafeSidecarID(sid) {
		scPath := filepath.Join(configDir, "sidecars", sid, "sidecar.json")
		if data, err := os.ReadFile(scPath); err == nil && len(data) > 0 {
			var sc struct {
				HasWebUI    bool            `json:"has_web_ui"`
				HasWebUIAlt bool            `json:"hasWebUi"`
				UIConfig    json.RawMessage `json:"ui_config"`
				UIConfigAlt json.RawMessage `json:"uiConfig"`
			}
			if json.Unmarshal(data, &sc) == nil {
				hasUI := sc.HasWebUI || sc.HasWebUIAlt ||
					(len(sc.UIConfig) > 0 && string(sc.UIConfig) != "null") ||
					(len(sc.UIConfigAlt) > 0 && string(sc.UIConfigAlt) != "null")
				if hasUI {
					return false
				}
			}
		}
	}
	return true
}

// fetchSidecarProjectsInfo reads Antigravity 2.0 config.json and projects/*.json files to index
// shadow projects created for sidecars (scheduled tasks / automations & UI plugins), returning
// lookup maps keyed by projectId and sidecarId.
func fetchSidecarProjectsInfo() (map[string]sidecarProjectInfo, map[string]sidecarProjectInfo) {
	dirs := getGeminiConfigProjectsDirs()
	type cfgRootEntry struct {
		projDir   string
		configDir string
		cfgFile   string
	}
	var roots []cfgRootEntry
	seenDirs := make(map[string]bool, len(dirs))
	var stampBuf strings.Builder
	for _, rawDir := range dirs {
		projDir := filepath.Clean(rawDir)
		if seenDirs[projDir] {
			continue
		}
		seenDirs[projDir] = true
		configDir := filepath.Dir(projDir)
		cfgFile := filepath.Clean(filepath.Join(configDir, "config.json"))
		roots = append(roots, cfgRootEntry{projDir: projDir, configDir: configDir, cfgFile: cfgFile})

		stampBuf.WriteString(cfgFile)
		if fi, err := os.Stat(cfgFile); err == nil {
			fmt.Fprintf(&stampBuf, ":%d:%d|", fi.ModTime().UnixNano(), fi.Size())
		} else {
			stampBuf.WriteString(":missing|")
		}
		stampBuf.WriteString(projDir)
		if fi, err := os.Stat(projDir); err == nil {
			fmt.Fprintf(&stampBuf, ":%d|", fi.ModTime().UnixNano())
		} else {
			stampBuf.WriteString(":missing|")
		}
		sidecarsDir := filepath.Join(configDir, "sidecars")
		if fi, err := os.Stat(sidecarsDir); err == nil {
			fmt.Fprintf(&stampBuf, "sc:%d|", fi.ModTime().UnixNano())
		} else {
			stampBuf.WriteString("sc:missing|")
		}
	}
	stamp := stampBuf.String()
	now := time.Now()

	geminiCfgCacheMu.RLock()
	if cachedSidecarProjByID != nil && cachedSidecarProjStamp == stamp && now.Sub(cachedSidecarProjAt) < 5*time.Second {
		cpByID := make(map[string]sidecarProjectInfo, len(cachedSidecarProjByID))
		for k, v := range cachedSidecarProjByID {
			cpByID[k] = v
		}
		cpBySID := make(map[string]sidecarProjectInfo, len(cachedSidecarProjBySID))
		for k, v := range cachedSidecarProjBySID {
			cpBySID[k] = v
		}
		geminiCfgCacheMu.RUnlock()
		return cpByID, cpBySID
	}
	geminiCfgCacheMu.RUnlock()

	byID := make(map[string]sidecarProjectInfo)
	bySID := make(map[string]sidecarProjectInfo)
	configDirByPID := make(map[string]string)

	// 1. Seed from config.json sidecars registry (sidecarId -> projectId).
	for _, root := range roots {
		data, err := os.ReadFile(root.cfgFile)
		if err != nil || len(data) == 0 {
			continue
		}
		var cfg struct {
			Sidecars map[string]struct {
				ProjectID string `json:"projectId"`
			} `json:"sidecars"`
		}
		if err := json.Unmarshal(data, &cfg); err != nil {
			continue
		}
		for rawSID, sc := range cfg.Sidecars {
			sid := strings.TrimSpace(rawSID)
			pid := strings.TrimSpace(sc.ProjectID)
			if pid == "" {
				continue
			}
			isAuto := isSidecarAutomationByID(root.configDir, sid)
			info := sidecarProjectInfo{
				ProjectID:    pid,
				SidecarID:    sid,
				Name:         sid,
				IsAutomation: isAuto,
			}
			if _, exists := byID[pid]; !exists {
				byID[pid] = info
				configDirByPID[pid] = root.configDir
			}
			if sid != "" {
				if _, exists := bySID[sid]; !exists {
					bySID[sid] = info
				}
			}
		}
	}

	// 2. Enrich names & catch any sidecar projects declared via `sidecar.sidecarId` in projects/*.json.
	for _, root := range roots {
		entries, err := os.ReadDir(root.projDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				continue
			}
			if strings.EqualFold(entry.Name(), "outside-of-project.json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root.projDir, entry.Name()))
			if err != nil || len(data) == 0 {
				continue
			}
			var prj geminiProjectConfigFile
			if err := json.Unmarshal(data, &prj); err != nil || prj.ID == "" || prj.ID == "outside-of-project" {
				continue
			}
			existing, known := byID[prj.ID]
			fileSID := ""
			if prj.Sidecar != nil {
				fileSID = strings.TrimSpace(prj.Sidecar.SidecarID)
			}
			if !known && fileSID == "" {
				continue
			}
			sid := existing.SidecarID
			if sid == "" {
				sid = fileSID
			}
			cfgDir := configDirByPID[prj.ID]
			if cfgDir == "" {
				cfgDir = root.configDir
			}
			name := strings.TrimSpace(prj.Name)
			if name == "" {
				name = sid
			}
			isAuto := isSidecarAutomationByID(cfgDir, sid)
			info := sidecarProjectInfo{
				ProjectID:    prj.ID,
				SidecarID:    sid,
				Name:         name,
				IsAutomation: isAuto,
			}
			byID[prj.ID] = info
			if sid != "" {
				bySID[sid] = info
			}
		}
	}

	geminiCfgCacheMu.Lock()
	cachedSidecarProjStamp = stamp
	cachedSidecarProjAt = now
	cachedSidecarProjByID = make(map[string]sidecarProjectInfo, len(byID))
	for k, v := range byID {
		cachedSidecarProjByID[k] = v
	}
	cachedSidecarProjBySID = make(map[string]sidecarProjectInfo, len(bySID))
	for k, v := range bySID {
		cachedSidecarProjBySID[k] = v
	}
	geminiCfgCacheMu.Unlock()

	return byID, bySID
}

// fetchSidecarProjectIDs returns shadow project IDs automatically created for scheduled tasks /
// sidecars so they can be excluded from the New Conversation workspace picker.
func fetchSidecarProjectIDs() map[string]bool {
	byID, _ := fetchSidecarProjectsInfo()
	ids := make(map[string]bool, len(byID))
	for pid := range byID {
		ids[pid] = true
	}
	return ids
}

// fetchProjectsFromGeminiConfig reads Antigravity 2.0 project JSON configs from ~/.gemini/config/projects/.
func fetchProjectsFromGeminiConfig() []ProjectItem {
	dirs := getGeminiConfigProjectsDirs()
	sidecarIDs := fetchSidecarProjectIDs()

	var stampBuf strings.Builder
	for _, dir := range dirs {
		cleanDir := filepath.Clean(dir)
		stampBuf.WriteString(cleanDir)
		if fi, err := os.Stat(cleanDir); err == nil {
			fmt.Fprintf(&stampBuf, ":%d|", fi.ModTime().UnixNano())
		} else {
			stampBuf.WriteString(":missing|")
		}
	}
	fmt.Fprintf(&stampBuf, "#sc=%d", len(sidecarIDs))
	stamp := stampBuf.String()
	now := time.Now()

	geminiCfgCacheMu.RLock()
	if cachedGeminiCfgProjects != nil && cachedGeminiCfgProjStamp == stamp && now.Sub(cachedGeminiCfgProjAt) < 2*time.Second {
		cp := cloneProjectItems(cachedGeminiCfgProjects)
		geminiCfgCacheMu.RUnlock()
		return cp
	}
	geminiCfgCacheMu.RUnlock()

	items := make([]ProjectItem, 0, 16)
	virtualNamesByID := make(map[string]string)
	seenIDs := make(map[string]bool)

	for _, dir := range dirs {
		cleanDir := filepath.Clean(dir)
		entries, err := os.ReadDir(cleanDir)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				continue
			}
			if strings.EqualFold(entry.Name(), "outside-of-project.json") {
				continue
			}

			filePath := filepath.Join(cleanDir, entry.Name())
			fi, err := os.Stat(filePath)
			if err != nil {
				continue
			}

			data, err := os.ReadFile(filePath)
			if err != nil || len(data) == 0 {
				continue
			}

			var prj geminiProjectConfigFile
			if err := json.Unmarshal(data, &prj); err != nil || prj.ID == "" || prj.ID == "outside-of-project" {
				continue
			}

			if sidecarIDs[prj.ID] || seenIDs[prj.ID] {
				continue
			}

			uri := ""
			if prj.ProjectResources != nil {
				for _, r := range prj.ProjectResources.Resources {
					if r.FolderURI != "" {
						uri = r.FolderURI
						break
					}
					if r.GitFolder != nil && r.GitFolder.FolderURI != "" {
						uri = r.GitFolder.FolderURI
						break
					}
				}
			}

			if uri == "" {
				// Antigravity 2.0 virtual projects (e.g. custom pure-chat projects with empty
				// projectResources) have no folderUri; include them both in the ID->name map
				// and in the returned project list so users can start new chats inside them.
				if vName := strings.TrimSpace(prj.Name); vName != "" && vName != "/" && vName != "\\" && vName != "." {
					virtualNamesByID[prj.ID] = vName
					modTime := fi.ModTime()
					seenIDs[prj.ID] = true
					items = append(items, ProjectItem{
						ID:          prj.ID,
						Name:        vName,
						URI:         "",
						Path:        "",
						IsWorkspace: false,
						IsVirtual:   true,
						Archived:    prj.Archived,
						LastActive:  &modTime,
					})
				}
				continue
			}

			norm := normalizeURI(uri)
			if norm == "" {
				continue
			}

			parsedPath := uriToPath(norm)
			if parsedPath == "" || isDriveRoot(parsedPath) {
				continue
			}

			if !isRemoteURI(norm) {
				if fiPath, err := os.Stat(parsedPath); err != nil {
					continue
				} else if !prj.IsWorkspaceOnly && !fiPath.IsDir() {
					continue
				}
			}

			name := prj.Name
			if name == "" {
				name = filepath.Base(parsedPath)
			}
			if name == "" || name == "/" || name == "\\" || name == "." {
				continue
			}
			if isRemoteURI(norm) && !strings.Contains(name, "(Remote)") {
				name += " (Remote)"
			}

			modTime := fi.ModTime()
			seenIDs[prj.ID] = true

			items = append(items, ProjectItem{
				ID:          prj.ID,
				Name:        name,
				URI:         norm,
				Path:        parsedPath,
				IsWorkspace: prj.IsWorkspaceOnly,
				Archived:    prj.Archived,
				LastActive:  &modTime,
			})
		}
	}

	geminiCfgCacheMu.Lock()
	cachedGeminiCfgProjStamp = stamp
	cachedGeminiCfgProjAt = now
	cachedGeminiCfgProjects = cloneProjectItems(items)
	cachedGeminiVirtualProjByID = virtualNamesByID
	geminiCfgCacheMu.Unlock()

	return items
}

// fetchGeminiConfigVirtualProjectNames returns projectId -> displayName for Antigravity 2.0
// virtual projects whose config JSON has empty projectResources (no bound local directory).
func fetchGeminiConfigVirtualProjectNames() map[string]string {
	// Ensure cache is populated/fresh.
	_ = fetchProjectsFromGeminiConfig()
	geminiCfgCacheMu.RLock()
	defer geminiCfgCacheMu.RUnlock()
	if len(cachedGeminiVirtualProjByID) == 0 {
		return nil
	}
	out := make(map[string]string, len(cachedGeminiVirtualProjByID))
	for k, v := range cachedGeminiVirtualProjByID {
		out[k] = v
	}
	return out
}

// fetchAutoWorkspaceRootsFromGeminiConfig collects every local folder path referenced by
// non-sidecar Antigravity project config JSONs (including multi-folder projects).
func fetchAutoWorkspaceRootsFromGeminiConfig() []string {
	dirs := getGeminiConfigProjectsDirs()
	sidecarIDs := fetchSidecarProjectIDs()

	var stampBuf strings.Builder
	for _, dir := range dirs {
		cleanDir := filepath.Clean(dir)
		stampBuf.WriteString(cleanDir)
		if fi, err := os.Stat(cleanDir); err == nil {
			fmt.Fprintf(&stampBuf, ":%d|", fi.ModTime().UnixNano())
		} else {
			stampBuf.WriteString(":missing|")
		}
	}
	fmt.Fprintf(&stampBuf, "#sc=%d", len(sidecarIDs))
	stamp := stampBuf.String()
	now := time.Now()

	geminiCfgCacheMu.RLock()
	if cachedGeminiAutoRoots != nil && cachedGeminiAutoRootStamp == stamp && now.Sub(cachedGeminiAutoRootAt) < 2*time.Second {
		cp := make([]string, len(cachedGeminiAutoRoots))
		copy(cp, cachedGeminiAutoRoots)
		geminiCfgCacheMu.RUnlock()
		return cp
	}
	geminiCfgCacheMu.RUnlock()

	roots := make([]string, 0, 8)
	seen := make(map[string]bool)
	addURI := func(rawURI string) {
		rawURI = strings.TrimSpace(rawURI)
		if rawURI == "" || isRemoteURI(rawURI) {
			return
		}
		norm := normalizeURI(rawURI)
		if norm == "" || isRemoteURI(norm) {
			return
		}
		p := uriToPath(norm)
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		roots = append(roots, p)
	}

	for _, dir := range dirs {
		cleanDir := filepath.Clean(dir)
		entries, err := os.ReadDir(cleanDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				continue
			}
			if strings.EqualFold(entry.Name(), "outside-of-project.json") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(cleanDir, entry.Name()))
			if err != nil || len(data) == 0 {
				continue
			}
			var prj geminiProjectConfigFile
			if err := json.Unmarshal(data, &prj); err != nil || prj.ID == "" || prj.ID == "outside-of-project" || sidecarIDs[prj.ID] {
				continue
			}
			if prj.ProjectResources == nil {
				continue
			}
			for _, r := range prj.ProjectResources.Resources {
				if r.FolderURI != "" {
					addURI(r.FolderURI)
				}
				if r.GitFolder != nil && r.GitFolder.FolderURI != "" {
					addURI(r.GitFolder.FolderURI)
				}
			}
		}
	}

	geminiCfgCacheMu.Lock()
	cachedGeminiAutoRootStamp = stamp
	cachedGeminiAutoRootAt = now
	cachedGeminiAutoRoots = make([]string, len(roots))
	copy(cachedGeminiAutoRoots, roots)
	geminiCfgCacheMu.Unlock()
	return roots
}

// fetchAutoWorkspaceRootsFromWorkspaceStorage collects local folder paths from
// User/workspaceStorage/*/workspace.json with a lightweight directory mtime cache.
func fetchAutoWorkspaceRootsFromWorkspaceStorage() []string {
	wsRoots := getAntigravityWorkspaceStoragePaths()

	var stampBuf strings.Builder
	seenDirs := make(map[string]bool, len(wsRoots))
	cleanRoots := make([]string, 0, len(wsRoots))
	for _, wsRoot := range wsRoots {
		cleanRoot := filepath.Clean(wsRoot)
		if seenDirs[cleanRoot] {
			continue
		}
		seenDirs[cleanRoot] = true
		cleanRoots = append(cleanRoots, cleanRoot)
		stampBuf.WriteString(cleanRoot)
		if fi, err := os.Stat(cleanRoot); err == nil {
			fmt.Fprintf(&stampBuf, ":%d|", fi.ModTime().UnixNano())
		} else {
			stampBuf.WriteString(":missing|")
		}
	}
	stamp := stampBuf.String()
	now := time.Now()

	geminiCfgCacheMu.RLock()
	if cachedWSStorageAutoRoots != nil && cachedWSStorageRootStamp == stamp && now.Sub(cachedWSStorageRootAt) < 5*time.Second {
		cp := make([]string, len(cachedWSStorageAutoRoots))
		copy(cp, cachedWSStorageAutoRoots)
		geminiCfgCacheMu.RUnlock()
		return cp
	}
	geminiCfgCacheMu.RUnlock()

	roots := make([]string, 0, 8)
	seen := make(map[string]bool)
	for _, cleanRoot := range cleanRoots {
		entries, err := os.ReadDir(cleanRoot)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			data, err := os.ReadFile(filepath.Join(cleanRoot, entry.Name(), "workspace.json"))
			if err != nil || len(data) == 0 {
				continue
			}
			var wsObj struct {
				Folder    string `json:"folder"`
				Workspace string `json:"workspace"`
			}
			if err := json.Unmarshal(data, &wsObj); err != nil {
				continue
			}
			addRoot := func(p string) {
				if p == "" || seen[p] {
					return
				}
				seen[p] = true
				roots = append(roots, p)
			}
			if rawFolder := strings.TrimSpace(wsObj.Folder); rawFolder != "" && !isRemoteURI(rawFolder) {
				if norm := normalizeURI(rawFolder); norm != "" && !isRemoteURI(norm) {
					addRoot(uriToPath(norm))
				}
			}
			if rawWS := strings.TrimSpace(wsObj.Workspace); rawWS != "" && !isRemoteURI(rawWS) {
				if norm := normalizeURI(rawWS); norm != "" && !isRemoteURI(norm) {
					wsPath := uriToPath(norm)
					for _, folderPath := range extractCodeWorkspaceFolderPaths(wsPath) {
						addRoot(folderPath)
					}
				}
			}
		}
	}

	geminiCfgCacheMu.Lock()
	cachedWSStorageRootStamp = stamp
	cachedWSStorageRootAt = now
	cachedWSStorageAutoRoots = make([]string, len(roots))
	copy(cachedWSStorageAutoRoots, roots)
	geminiCfgCacheMu.Unlock()
	return roots
}

const maxCodeWorkspaceFileBytes = 256 * 1024

// expandWorkspaceRootCandidates resolves a local workspace URI/path into one or more
// directory candidates, expanding multi-root ".code-workspace" descriptors into their member folders.
func expandWorkspaceRootCandidates(raw string) []string {
	p := strings.TrimSpace(raw)
	if p == "" || strings.ContainsRune(p, 0) || isRemoteURI(p) {
		return nil
	}
	if len(p) >= len("file://") && strings.EqualFold(p[:len("file://")], "file://") {
		p = uriToPath(p)
	}
	p = strings.TrimSpace(p)
	if p == "" {
		return nil
	}
	if strings.HasSuffix(strings.ToLower(p), ".code-workspace") {
		return extractCodeWorkspaceFolderPaths(p)
	}
	return []string{p}
}

func isSafeCodeWorkspaceTargetPath(p string) bool {
	return isSafeCodeWorkspaceTargetPathForOS(runtime.GOOS, p)
}

func isSafeCodeWorkspaceTargetPathForOS(goos, p string) bool {
	p = strings.TrimSpace(p)
	if p == "" || strings.ContainsRune(p, 0) {
		return false
	}
	var normPath string
	if goos == "windows" {
		if hasUnsafeWindowsPathSyntax(p, goos) {
			return false
		}
		slash := strings.ReplaceAll(p, `\`, "/")
		switch {
		case len(slash) >= 3 && isWindowsDriveLetter(slash[0]) && slash[1] == ':' && slash[2] == '/':
			normPath = slash[:2] + path.Clean(slash[2:])
		case strings.HasPrefix(slash, "//"):
			rest := strings.TrimPrefix(slash, "//")
			if rest == "" || strings.HasPrefix(rest, "/") {
				return false
			}
			cleaned := path.Clean("/" + rest)
			if cleaned == "/" || strings.HasPrefix(cleaned, "/..") {
				return false
			}
			normPath = "/" + cleaned
		default:
			return false
		}
	} else {
		if !strings.HasPrefix(p, "/") {
			return false
		}
		normPath = path.Clean(p)
	}
	if isBlockedSensitiveResolvedPath(normPath) {
		return false
	}
	lowerSlash := strings.ToLower(normPath)
	for _, sysPrefix := range []string{"/etc/", "/private/etc/", "/system/", "/proc/", "/sys/", "/dev/"} {
		if strings.HasPrefix(lowerSlash, sysPrefix) {
			return false
		}
	}
	return true
}

// extractCodeWorkspaceFolderPaths safely reads a VS Code / Antigravity multi-root
// ".code-workspace" JSON/JSONC file and returns the absolute local paths of its folders.
// Returned paths are still expected to be validated by normalizeAutoWorkspaceRoot.
func extractCodeWorkspaceFolderPaths(wsFilePath string) []string {
	p := strings.TrimSpace(wsFilePath)
	if p == "" || strings.ContainsRune(p, 0) || !filepath.IsAbs(p) {
		return nil
	}
	if !strings.HasSuffix(strings.ToLower(p), ".code-workspace") {
		return nil
	}
	cleanWS := filepath.Clean(p)
	resolvedWS := evalSymlinksExistingPrefix(cleanWS)
	if !isSafeCodeWorkspaceTargetPath(resolvedWS) {
		return nil
	}

	// Use readRegularFileLimitedNoFollowWithValidator with a target-path validator
	// instead of readRegularFileLimitedNoFollow: on Windows, openRegularNoFollow defaults to
	// IsSafeReadableFilePath -> AllowedReadableFileRoots -> allowedWorkspaceRootsWithSeq ->
	// fetchAutoWorkspaceRootsFromWorkspaceStorage -> extractCodeWorkspaceFolderPaths, causing
	// infinite recursion (and rejecting legitimate .code-workspace files outside HOME).
	// Suffix is checked on the requested path above so symlinked .code-workspace aliases
	// targeting a differently named file remain supported.
	data, err := readRegularFileLimitedNoFollowWithValidator(resolvedWS, maxCodeWorkspaceFileBytes, isSafeCodeWorkspaceTargetPath)
	if err != nil || len(data) == 0 {
		return nil
	}
	cleaned := stripJSONCCommentsAndTrailingCommas(data)
	var ws struct {
		Folders []struct {
			Path string `json:"path"`
			URI  string `json:"uri"`
		} `json:"folders"`
	}
	if err := json.Unmarshal(cleaned, &ws); err != nil || len(ws.Folders) == 0 {
		return nil
	}

	baseDir := filepath.Dir(cleanWS)
	home, _ := os.UserHomeDir()
	out := make([]string, 0, len(ws.Folders))
	seen := make(map[string]struct{}, len(ws.Folders))
	for _, f := range ws.Folders {
		var candidate string
		if rawURI := strings.TrimSpace(f.URI); rawURI != "" {
			if isRemoteURI(rawURI) {
				continue
			}
			if norm := normalizeURI(rawURI); norm != "" && !isRemoteURI(norm) {
				candidate = uriToPath(norm)
			}
		} else if rawPath := strings.TrimSpace(f.Path); rawPath != "" {
			if isRemoteURI(rawPath) {
				continue
			}
			switch {
			case len(rawPath) >= len("file://") && strings.EqualFold(rawPath[:len("file://")], "file://"):
				candidate = uriToPath(rawPath)
			case rawPath == "~":
				candidate = home
			case strings.HasPrefix(rawPath, "~/") || strings.HasPrefix(rawPath, `~\`):
				if home != "" {
					candidate = filepath.Join(home, rawPath[2:])
				}
			default:
				fp := filepath.FromSlash(rawPath)
				if !filepath.IsAbs(fp) {
					fp = filepath.Join(baseDir, fp)
				}
				candidate = filepath.Clean(fp)
			}
		}
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			continue
		}
		if _, dup := seen[candidate]; dup {
			continue
		}
		seen[candidate] = struct{}{}
		out = append(out, candidate)
	}
	return out
}

// stripJSONCCommentsAndTrailingCommas normalizes JSONC (// line comments, /* block comments */,
// and trailing commas before } or ]) into strict JSON while preserving string literals intact.
func stripJSONCCommentsAndTrailingCommas(src []byte) []byte {
	// Pass 1: strip // and /* */ comments outside string literals.
	noComments := make([]byte, 0, len(src))
	inString := false
	escaped := false
	for i := 0; i < len(src); i++ {
		c := src[i]
		if inString {
			noComments = append(noComments, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			noComments = append(noComments, c)
			continue
		}
		if c == '/' && i+1 < len(src) {
			if src[i+1] == '/' {
				i += 2
				for i < len(src) && src[i] != '\n' {
					i++
				}
				if i < len(src) {
					noComments = append(noComments, '\n')
				}
				continue
			}
			if src[i+1] == '*' {
				i += 2
				for i+1 < len(src) && !(src[i] == '*' && src[i+1] == '/') {
					i++
				}
				i++ // advance past '/'
				continue
			}
		}
		noComments = append(noComments, c)
	}

	// Pass 2: strip trailing commas immediately before } or ] outside string literals.
	out := make([]byte, 0, len(noComments))
	inString = false
	escaped = false
	for i := 0; i < len(noComments); i++ {
		c := noComments[i]
		if inString {
			out = append(out, c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				inString = false
			}
			continue
		}
		if c == '"' {
			inString = true
			out = append(out, c)
			continue
		}
		if c == ',' {
			j := i + 1
			for j < len(noComments) && (noComments[j] == ' ' || noComments[j] == '\t' || noComments[j] == '\r' || noComments[j] == '\n') {
				j++
			}
			if j < len(noComments) && (noComments[j] == '}' || noComments[j] == ']') {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

// syncDiscoveredWorkspaceRootsFromReadProjectsJSON extracts local project folder URIs
// from an upstream ReadProjects JSON response and registers them as discovered workspace roots.
func syncDiscoveredWorkspaceRootsFromReadProjectsJSON(raw []byte) {
	if len(raw) == 0 {
		return
	}
	var readResp struct {
		Projects []geminiProjectConfigFile `json:"projects"`
	}
	if err := json.Unmarshal(raw, &readResp); err != nil || len(readResp.Projects) == 0 {
		return
	}
	sidecarIDs := fetchSidecarProjectIDs()
	paths := make([]string, 0, len(readResp.Projects))
	for _, prj := range readResp.Projects {
		if prj.ID == "" || prj.ID == "outside-of-project" || sidecarIDs[prj.ID] || prj.ProjectResources == nil {
			continue
		}
		for _, r := range prj.ProjectResources.Resources {
			if r.FolderURI != "" && !isRemoteURI(r.FolderURI) {
				paths = append(paths, r.FolderURI)
			}
			if r.GitFolder != nil && r.GitFolder.FolderURI != "" && !isRemoteURI(r.GitFolder.FolderURI) {
				paths = append(paths, r.GitFolder.FolderURI)
			}
		}
	}
	syncDiscoveredWorkspaceRoots(paths)
}

// fetchOfficialProjects loads projectsOrder and calls upstream ReadProjects to get official projects in order.
func (p *Proxy) fetchOfficialProjects(port int, token string, sessionStats map[string]projectSessionStat) ([]ProjectItem, error) {
	var storageBytes []byte
	for _, appStoragePath := range getAntigravityAppStoragePaths() {
		if b, err := os.ReadFile(appStoragePath); err == nil && len(b) > 0 {
			storageBytes = b
			break
		}
	}

	var storageMap map[string]interface{}
	if len(storageBytes) > 0 {
		_ = json.Unmarshal(storageBytes, &storageMap)
	}

	sidecarIDs := fetchSidecarProjectIDs()

	var rawOrderList []string
	if storageMap != nil {
		if rawOrder, ok := storageMap["projectsOrder"].(string); ok && rawOrder != "" {
			_ = json.Unmarshal([]byte(rawOrder), &rawOrderList)
		}
	}

	var order []string
	seenOrder := make(map[string]bool)
	for _, id := range rawOrderList {
		if id == "" || id == "outside-of-project" || sidecarIDs[id] || seenOrder[id] {
			continue
		}
		seenOrder[id] = true
		order = append(order, id)
	}

	// Also discover project IDs from other app_storage.json keys (e.g. lastCreatedProjectId, new-convo-last-selected-project)
	if storageMap != nil {
		for k, v := range storageMap {
			strVal, ok := v.(string)
			if !ok || strVal == "" || strVal == "outside-of-project" || sidecarIDs[strVal] {
				continue
			}
			if strings.Contains(strings.ToLower(k), "project") && len(strVal) == 36 && strings.Count(strVal, "-") == 4 {
				if !seenOrder[strVal] {
					seenOrder[strVal] = true
					order = append(order, strVal)
				}
			}
		}
	}

	// Also collect IDs from Gemini config files
	for _, cfgPrj := range fetchProjectsFromGeminiConfig() {
		if cfgPrj.ID != "" && cfgPrj.ID != "outside-of-project" && !sidecarIDs[cfgPrj.ID] && !seenOrder[cfgPrj.ID] {
			seenOrder[cfgPrj.ID] = true
			order = append(order, cfgPrj.ID)
		}
	}

	// Also include IDs reported by upstream ListProjects so archived or newly created projects
	// absent from app_storage.json are still fetched via ReadProjects.
	if port > 0 && p != nil {
		lCtx, lCancel := context.WithTimeout(context.Background(), 2*time.Second)
		lReq, lErr := http.NewRequestWithContext(lCtx, http.MethodPost, fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/ListProjects", port), strings.NewReader("{}"))
		if lErr == nil {
			lReq.Header.Set("Content-Type", "application/json")
			lReq.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				lReq.Header.Set("x-codeium-csrf-token", token)
			}
			if lResp, err := p.mediumClient.Do(lReq); err == nil && lResp != nil {
				if lResp.StatusCode == http.StatusOK {
					var lp struct {
						ProjectIDs []string `json:"projectIds"`
					}
					if json.NewDecoder(io.LimitReader(lResp.Body, 512*1024)).Decode(&lp) == nil {
						for _, rawID := range lp.ProjectIDs {
							id := strings.TrimSpace(rawID)
							if id != "" && id != "outside-of-project" && !sidecarIDs[id] && !seenOrder[id] {
								seenOrder[id] = true
								order = append(order, id)
							}
						}
					}
				} else {
					_, _ = io.Copy(io.Discard, io.LimitReader(lResp.Body, 4096))
				}
				_ = lResp.Body.Close()
			}
		}
		lCancel()
	}

	if len(order) == 0 {
		return nil, fmt.Errorf("no project IDs found")
	}

	// If upstream connected, call ReadProjects RPC
	if port > 0 {
		readURL := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/ReadProjects", port)
		reqBody, _ := json.Marshal(map[string]interface{}{"ids": order})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, readURL, bytes.NewReader(reqBody))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Connect-Protocol-Version", "1")
			if token != "" {
				req.Header.Set("x-codeium-csrf-token", token)
			}
			resp, err := p.mediumClient.Do(req)
			if err == nil && resp != nil && resp.StatusCode != http.StatusOK {
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
				_ = resp.Body.Close()
			}
			if err == nil && resp != nil && resp.StatusCode == http.StatusOK {
				defer resp.Body.Close()
				var reader io.Reader = resp.Body
				if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
					if gz, err := GetGzipReader(resp.Body); err == nil {
						defer PutGzipReader(gz)
						reader = gz
					}
				}

				var readResp struct {
					Projects []struct {
						ID               string `json:"id"`
						Name             string `json:"name"`
						IsWorkspaceOnly  bool   `json:"isWorkspaceOnly"`
						Archived         bool   `json:"archived"`
						ProjectResources *struct {
							Resources []struct {
								FolderURI string `json:"folderUri"`
								GitFolder *struct {
									FolderURI string `json:"folderUri"`
								} `json:"gitFolder"`
							} `json:"resources"`
						} `json:"projectResources"`
					} `json:"projects"`
				}

				if err := json.NewDecoder(reader).Decode(&readResp); err == nil && len(readResp.Projects) > 0 {
					projMap := make(map[string]struct {
						id       string
						name     string
						uri      string
						isWs     bool
						archived bool
					})

					var allLocalResourceURIs []string
					for _, prj := range readResp.Projects {
						uri := ""
						if prj.ProjectResources != nil {
							for _, r := range prj.ProjectResources.Resources {
								if r.FolderURI != "" {
									if !isRemoteURI(r.FolderURI) {
										allLocalResourceURIs = append(allLocalResourceURIs, r.FolderURI)
									}
									if uri == "" {
										uri = r.FolderURI
									}
								}
								if r.GitFolder != nil && r.GitFolder.FolderURI != "" {
									if !isRemoteURI(r.GitFolder.FolderURI) {
										allLocalResourceURIs = append(allLocalResourceURIs, r.GitFolder.FolderURI)
									}
									if uri == "" {
										uri = r.GitFolder.FolderURI
									}
								}
							}
						}
						projMap[prj.ID] = struct {
							id       string
							name     string
							uri      string
							isWs     bool
							archived bool
						}{
							id:       prj.ID,
							name:     prj.Name,
							uri:      uri,
							isWs:     prj.IsWorkspaceOnly,
							archived: prj.Archived,
						}
					}
					syncDiscoveredWorkspaceRoots(allLocalResourceURIs)

					var orderedItems []ProjectItem
					for _, id := range order {
						if pInfo, exists := projMap[id]; exists {
							norm := normalizeURI(pInfo.uri)
							if norm == "" {
								vName := strings.TrimSpace(pInfo.name)
								if pInfo.id != "" && pInfo.id != "outside-of-project" && vName != "" && vName != "/" && vName != "\\" && vName != "." {
									orderedItems = append(orderedItems, ProjectItem{
										ID:          pInfo.id,
										Name:        vName,
										URI:         "",
										Path:        "",
										IsWorkspace: false,
										IsVirtual:   true,
										Archived:    pInfo.archived,
									})
								}
								continue
							}
							path := uriToPath(norm)
							if path == "" || isDriveRoot(path) {
								continue
							}
							// Leave per-project session counts and lastActive to buildProjectsList so
							// multiple distinct projectIds sharing the same folderUri are aggregated
							// independently by projectId without cross-project bleed.
							orderedItems = append(orderedItems, ProjectItem{
								ID:          pInfo.id,
								Name:        pInfo.name,
								URI:         norm,
								Path:        path,
								IsWorkspace: pInfo.isWs,
								Archived:    pInfo.archived,
							})
						}
					}

					if len(orderedItems) > 0 {
						return orderedItems, nil
					}
				}
			}
		}
	}

	// Fallback to mac-workspace.code-workspace folders
	home, _ := os.UserHomeDir()
	wsFile := filepath.Join(home, "Projects", "mac-workspace.code-workspace")
	if wsBytes, err := os.ReadFile(wsFile); err == nil {
		var wsData struct {
			Folders []struct {
				Name string `json:"name"`
				Path string `json:"path"`
			} `json:"folders"`
		}
		if err := json.Unmarshal(wsBytes, &wsData); err == nil && len(wsData.Folders) > 0 {
			var fallbackItems []ProjectItem
			baseDir := filepath.Dir(wsFile)
			for _, f := range wsData.Folders {
				absPath := f.Path
				if !filepath.IsAbs(absPath) {
					absPath = filepath.Clean(filepath.Join(baseDir, absPath))
				}
				uri := "file://" + absPath
				norm := normalizeURI(uri)
				var lastActive *time.Time
				sessionCount := 0
				if stat, ok := sessionStats[norm]; ok {
					sessionCount = stat.count
					if !stat.lastActive.IsZero() {
						t := stat.lastActive
						lastActive = &t
					}
				}
				fallbackItems = append(fallbackItems, ProjectItem{
					Name:         f.Name,
					URI:          norm,
					Path:         absPath,
					IsWorkspace:  false,
					SessionCount: sessionCount,
					LastActive:   lastActive,
				})
			}
			return fallbackItems, nil
		}
	}

	return nil, fmt.Errorf("could not fetch official projects")
}

func getAntigravityWorkspaceStoragePaths() []string {
	var paths []string
	if appData := os.Getenv("APPDATA"); appData != "" {
		paths = append(paths,
			filepath.Join(appData, "Antigravity", "User", "workspaceStorage"),
			filepath.Join(appData, "Antigravity IDE", "User", "workspaceStorage"),
		)
	}
	if home, err := os.UserHomeDir(); err == nil {
		paths = append(paths,
			filepath.Join(home, "Library", "Application Support", "Antigravity", "User", "workspaceStorage"),
			filepath.Join(home, "Library", "Application Support", "Antigravity IDE", "User", "workspaceStorage"),
			filepath.Join(home, "AppData", "Roaming", "Antigravity", "User", "workspaceStorage"),
			filepath.Join(home, "AppData", "Roaming", "Antigravity IDE", "User", "workspaceStorage"),
			filepath.Join(home, ".config", "Antigravity", "User", "workspaceStorage"),
			filepath.Join(home, ".config", "Antigravity IDE", "User", "workspaceStorage"),
		)
	}
	return paths
}

// fetchProjectsFromWorkspaceStorage reads all workspace.json files from User/workspaceStorage.
// This is pure JSON on disk without requiring SQLite or Python.
func fetchProjectsFromWorkspaceStorage() []ProjectItem {
	items := make([]ProjectItem, 0, 16)
	seenRoots := make(map[string]bool)
	seenURIs := make(map[string]bool)

	for _, wsRoot := range getAntigravityWorkspaceStoragePaths() {
		cleanRoot := filepath.Clean(wsRoot)
		if seenRoots[cleanRoot] {
			continue
		}
		seenRoots[cleanRoot] = true

		entries, err := os.ReadDir(cleanRoot)
		if err != nil {
			continue
		}

		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}

			wsFile := filepath.Join(cleanRoot, entry.Name(), "workspace.json")
			fi, err := os.Stat(wsFile)
			if err != nil {
				continue
			}

			data, err := os.ReadFile(wsFile)
			if err != nil || len(data) == 0 {
				continue
			}

			var wsObj struct {
				Folder    string `json:"folder"`
				Workspace string `json:"workspace"`
			}
			if err := json.Unmarshal(data, &wsObj); err != nil {
				continue
			}

			rawURI := strings.TrimSpace(wsObj.Folder)
			isWorkspace := false
			if rawURI == "" && wsObj.Workspace != "" {
				rawURI = strings.TrimSpace(wsObj.Workspace)
				isWorkspace = true
			}
			if rawURI == "" {
				continue
			}

			norm := normalizeURI(rawURI)
			if norm == "" || seenURIs[norm] {
				continue
			}

			parsedPath := uriToPath(norm)
			if parsedPath == "" || isDriveRoot(parsedPath) {
				continue
			}

			if !isRemoteURI(norm) {
				if fiPath, err := os.Stat(parsedPath); err != nil {
					continue
				} else if !isWorkspace && !fiPath.IsDir() {
					continue
				}
			}

			name := filepath.Base(parsedPath)
			if isWorkspace {
				name = strings.TrimSuffix(name, ".code-workspace")
			}
			if name == "" || name == "/" || name == "\\" || name == "." {
				continue
			}
			if isRemoteURI(norm) {
				name += " (Remote)"
			}

			modTime := fi.ModTime()
			seenURIs[norm] = true
			items = append(items, ProjectItem{
				Name:        name,
				URI:         norm,
				Path:        parsedPath,
				IsWorkspace: isWorkspace,
				LastActive:  &modTime,
			})
		}
	}

	return items
}

func getAntigravityStateDBPaths() []string {
	var paths []string
	seen := make(map[string]bool)
	addPath := func(p string) {
		clean := filepath.Clean(p)
		if !seen[clean] {
			seen[clean] = true
			paths = append(paths, clean)
		}
	}

	if appData := os.Getenv("APPDATA"); appData != "" {
		addPath(filepath.Join(appData, "Antigravity", "User", "globalStorage", "state.vscdb"))
		addPath(filepath.Join(appData, "Antigravity IDE", "User", "globalStorage", "state.vscdb"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		if runtime.GOOS == "darwin" {
			addPath(filepath.Join(home, "Library", "Application Support", "Antigravity", "User", "globalStorage", "state.vscdb"))
			addPath(filepath.Join(home, "Library", "Application Support", "Antigravity IDE", "User", "globalStorage", "state.vscdb"))
		} else if runtime.GOOS == "windows" {
			addPath(filepath.Join(home, "AppData", "Roaming", "Antigravity", "User", "globalStorage", "state.vscdb"))
			addPath(filepath.Join(home, "AppData", "Roaming", "Antigravity IDE", "User", "globalStorage", "state.vscdb"))
		} else {
			configDir := os.Getenv("XDG_CONFIG_HOME")
			if configDir == "" {
				configDir = filepath.Join(home, ".config")
			}
			addPath(filepath.Join(configDir, "Antigravity", "User", "globalStorage", "state.vscdb"))
			addPath(filepath.Join(configDir, "Antigravity IDE", "User", "globalStorage", "state.vscdb"))
		}
	}
	return paths
}

var (
	cachedStateDBMu    sync.RWMutex
	cachedStateDBPath  string
	cachedStateDBMTime time.Time
	cachedStateDBItems []ProjectItem
)

// fetchProjectsFromStateDB queries recentlyOpenedPathsList from Antigravity's state.vscdb.
func fetchProjectsFromStateDB() []ProjectItem {
	var dbPath string
	var dbFi os.FileInfo
	for _, p := range getAntigravityStateDBPaths() {
		if fi, err := os.Stat(p); err == nil {
			dbPath = p
			dbFi = fi
			break
		}
	}
	if dbPath == "" || dbFi == nil {
		return nil
	}

	cachedStateDBMu.RLock()
	if cachedStateDBPath == dbPath && cachedStateDBMTime.Equal(dbFi.ModTime()) && cachedStateDBItems != nil {
		items := make([]ProjectItem, len(cachedStateDBItems))
		copy(items, cachedStateDBItems)
		cachedStateDBMu.RUnlock()
		return items
	}
	cachedStateDBMu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()

	var out []byte
	var err error

	// 1. Try sqlite3 CLI if available
	if safeDB, pathErr := safeSQLiteDBArg(dbPath); pathErr == nil {
		if bin, roFlag, lookErr := findSQLiteExecutable(); lookErr == nil {
			args := make([]string, 0, 4)
			if roFlag {
				args = append(args, "-readonly")
			}
			args = append(args, safeDB, "SELECT value FROM ItemTable WHERE key = 'history.recentlyOpenedPathsList';")
			cmd := procutil.HideWindow(exec.CommandContext(ctx, bin, args...))
			out, err = cmd.Output()
		} else if p, lookErr2 := exec.LookPath("sqlite3"); lookErr2 == nil && isExecutableValid(p) {
			cmd := procutil.HideWindow(exec.CommandContext(ctx, p, safeDB, "SELECT value FROM ItemTable WHERE key = 'history.recentlyOpenedPathsList';"))
			out, err = cmd.Output()
		}
	}

	// 2. Fallback to Python's built-in sqlite3 module if sqlite3 CLI is absent (e.g. Windows)
	if len(out) == 0 {
		pyScript := "import sqlite3, sys\n" +
			"try:\n" +
			"    conn = sqlite3.connect('file:' + sys.argv[1] + '?mode=ro', uri=True)\n" +
			"except Exception:\n" +
			"    conn = sqlite3.connect(sys.argv[1])\n" +
			"cur = conn.cursor()\n" +
			"cur.execute('SELECT value FROM ItemTable WHERE key = ?', (sys.argv[2],))\n" +
			"row = cur.fetchone()\n" +
			"sys.stdout.write(row[0] if row and row[0] else '')\n"
		for _, pyExe := range pythonCandidates() {
			p, lookErr := exec.LookPath(pyExe)
			if lookErr != nil || !isExecutableValid(p) {
				continue
			}
			cmd := procutil.HideWindow(exec.CommandContext(ctx, pyExe, "-c", pyScript, dbPath, "history.recentlyOpenedPathsList"))
			if pyOut, pyErr := cmd.Output(); pyErr == nil && len(pyOut) > 0 {
				out = pyOut
				err = nil
				break
			}
		}
	}

	if err != nil || len(out) == 0 {
		return nil
	}

	var hist vscdbHistory
	if err := json.Unmarshal(out, &hist); err != nil {
		return nil
	}

	items := make([]ProjectItem, 0, len(hist.Entries))
	for _, entry := range hist.Entries {
		rawURI := ""
		isWorkspace := false

		if entry.FolderURI != "" {
			rawURI = entry.FolderURI
		} else if entry.Workspace != nil && entry.Workspace.ConfigPath != "" {
			rawURI = entry.Workspace.ConfigPath
			isWorkspace = true
		}

		if rawURI == "" {
			continue
		}

		path := uriToPath(rawURI)
		if path == "" || isDriveRoot(path) {
			continue
		}

		if !isRemoteURI(rawURI) {
			if fi, err := os.Stat(path); err != nil {
				continue
			} else if !isWorkspace && !fi.IsDir() {
				continue
			}
		}

		name := filepath.Base(path)
		if isWorkspace {
			name = strings.TrimSuffix(name, ".code-workspace")
		}
		if name == "" || name == "/" || name == "\\" || name == "." {
			continue
		}
		if isRemoteURI(rawURI) {
			name += " (Remote)"
		}

		items = append(items, ProjectItem{
			Name:        name,
			URI:         normalizeURI(rawURI),
			Path:        path,
			IsWorkspace: isWorkspace,
		})
	}

	cachedStateDBMu.Lock()
	cachedStateDBPath = dbPath
	cachedStateDBMTime = dbFi.ModTime()
	cachedStateDBItems = make([]ProjectItem, len(items))
	copy(cachedStateDBItems, items)
	cachedStateDBMu.Unlock()

	return items
}

type upstreamTrajectorySummaryItem struct {
	LastModifiedTime string `json:"lastModifiedTime"`
	Annotations      *struct {
		ProjectID string `json:"projectId,omitempty"`
	} `json:"annotations"`
	TrajectoryMetadata *struct {
		ProjectID            string                 `json:"projectId,omitempty"`
		WorkspaceUris        []string               `json:"workspaceUris"`
		ParentConversationID string                 `json:"parentConversationId,omitempty"`
		SubagentSpec         interface{}            `json:"subagentSpec,omitempty"`
		AgentScript          interface{}            `json:"agentScript,omitempty"`
		NestingDepth         int                    `json:"nestingDepth,omitempty"`
		RootConversationID   string                 `json:"rootConversationId,omitempty"`
		SourceMetadata       map[string]interface{} `json:"sourceMetadata,omitempty"`
	} `json:"trajectoryMetadata"`
	Workspaces []struct {
		WorkspaceFolderAbsoluteUri string `json:"workspaceFolderAbsoluteUri"`
	} `json:"workspaces"`
}

// effectiveSummaryProjectID resolves the authoritative projectId for a trajectory summary,
// honoring Antigravity 2.40+ annotations.projectId (including explicit moves to "outside-of-project")
// before falling back to trajectoryMetadata.projectId.
func effectiveSummaryProjectID(sum upstreamTrajectorySummaryItem) (pid string, explicitOutside bool) {
	if sum.Annotations != nil {
		if annPID := strings.TrimSpace(sum.Annotations.ProjectID); annPID != "" {
			if annPID == "outside-of-project" {
				return "", true
			}
			return annPID, false
		}
	}
	if sum.TrajectoryMetadata != nil {
		if metaPID := strings.TrimSpace(sum.TrajectoryMetadata.ProjectID); metaPID != "" && metaPID != "outside-of-project" {
			return metaPID, false
		}
	}
	return "", false
}

type upstreamTrajectoriesResp struct {
	TrajectorySummaries map[string]upstreamTrajectorySummaryItem `json:"trajectorySummaries"`
}

func (p *Proxy) fetchTrajectoriesSummary(port int, token string) (map[string]upstreamTrajectorySummaryItem, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	raw, err := p.fetchAllTrajectoriesRaw(ctx, port, token)
	if err != nil {
		return nil, err
	}

	var data upstreamTrajectoriesResp
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}

	if data.TrajectorySummaries != nil {
		for cid := range data.TrajectorySummaries {
			if IsDeletedCascade(cid) {
				delete(data.TrajectorySummaries, cid)
			}
		}
	}

	return data.TrajectorySummaries, nil
}

// fetchCloudProjects queries ListProjects(backend) + ReadProjects on upstream when a cloud backend
// is active, returning cloud projects tagged with IsCloud=true so mobile clients can both display
// cloud project names and create new cloud conversations inside them.
func (p *Proxy) fetchCloudProjects(port int, token string) []ProjectItem {
	if port <= 0 {
		return nil
	}
	cloudBackend := p.CloudBackend()
	if cloudBackend == "" {
		return nil
	}
	client := p.upstreamClient()
	if client == nil {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	listReqBody, _ := json.Marshal(map[string]string{"backend": cloudBackend})
	listURL := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/ListProjects", port)
	listReq, err := http.NewRequestWithContext(ctx, http.MethodPost, listURL, bytes.NewReader(listReqBody))
	if err != nil {
		return nil
	}
	listReq.Header.Set("Content-Type", "application/json")
	listReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		listReq.Header.Set("x-codeium-csrf-token", token)
	}
	listResp, err := client.Do(listReq)
	if err != nil || listResp == nil {
		return nil
	}
	defer listResp.Body.Close()
	if listResp.StatusCode != http.StatusOK {
		return nil
	}

	var listData struct {
		ProjectIDs []string `json:"projectIds"`
	}
	if err := json.NewDecoder(io.LimitReader(listResp.Body, 1024*1024)).Decode(&listData); err != nil {
		return nil
	}

	var ids []string
	seen := make(map[string]bool)
	for _, rawID := range listData.ProjectIDs {
		id := strings.TrimSpace(rawID)
		if id == "" || id == "outside-of-project" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil
	}

	readReqBody, _ := json.Marshal(map[string]interface{}{"ids": ids})
	readURL := fmt.Sprintf("https://127.0.0.1:%d/exa.language_server_pb.LanguageServerService/ReadProjects", port)
	readReq, err := http.NewRequestWithContext(ctx, http.MethodPost, readURL, bytes.NewReader(readReqBody))
	if err != nil {
		return nil
	}
	readReq.Header.Set("Content-Type", "application/json")
	readReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		readReq.Header.Set("x-codeium-csrf-token", token)
	}
	readResp, err := client.Do(readReq)
	if err != nil || readResp == nil {
		return nil
	}
	defer readResp.Body.Close()
	if readResp.StatusCode != http.StatusOK {
		return nil
	}

	var readData struct {
		Projects []struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			IsWorkspaceOnly  bool   `json:"isWorkspaceOnly"`
			Archived         bool   `json:"archived"`
			ProjectResources *struct {
				Resources []struct {
					FolderURI string `json:"folderUri"`
					GitFolder *struct {
						FolderURI string `json:"folderUri"`
					} `json:"gitFolder"`
				} `json:"resources"`
			} `json:"projectResources"`
		} `json:"projects"`
	}
	if err := json.NewDecoder(io.LimitReader(readResp.Body, 4*1024*1024)).Decode(&readData); err != nil {
		return nil
	}

	items := make([]ProjectItem, 0, len(readData.Projects))
	for _, prj := range readData.Projects {
		pid := strings.TrimSpace(prj.ID)
		name := strings.TrimSpace(prj.Name)
		if pid == "" || name == "" {
			continue
		}
		uri := "cloud://project/" + pid
		if prj.ProjectResources != nil {
			for _, res := range prj.ProjectResources.Resources {
				if u := strings.TrimSpace(res.FolderURI); u != "" && !isCloudSandboxHomeURI(u) {
					uri = u
					break
				}
				if res.GitFolder != nil {
					if u := strings.TrimSpace(res.GitFolder.FolderURI); u != "" && !isCloudSandboxHomeURI(u) {
						uri = u
						break
					}
				}
			}
		}
		items = append(items, ProjectItem{
			ID:          pid,
			Name:        name,
			URI:         uri,
			Path:        name,
			IsWorkspace: prj.IsWorkspaceOnly,
			IsCloud:     true,
			Archived:    prj.Archived,
			Backend:     cloudBackend,
		})
	}
	return items
}
