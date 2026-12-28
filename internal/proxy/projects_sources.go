package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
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

type geminiCfgRoot struct {
	projDir   string
	configDir string
	cfgFile   string
	cfgExists bool
}

type geminiFileStamp struct {
	path        string
	exists      bool
	size        int64
	modTimeNano int64
}

type codeWorkspaceStamp struct {
	requestedPath string
	resolvedPath  string
	allowed       bool
	target        geminiFileStamp
}

type geminiProjFileEntry struct {
	configDir   string
	filePath    string
	name        string
	size        int64
	modTime     time.Time
	modTimeNano int64
}

type parsedGeminiProjCacheEntry struct {
	size        int64
	modTimeNano int64
	cachedAt    time.Time
	prj         geminiProjectConfigFile
}

type geminiProjectCandidate struct {
	item            ProjectItem
	isLocal         bool
	isWorkspaceOnly bool
}

// geminiConfigSnapshot holds the unified parsed state of Antigravity 2.0 config.json,
// projects/*.json, and referenced sidecars/*/sidecar.json files. All Gemini config readers
// share this single snapshot keyed by file-level (name, size, mtime) fingerprints with a
// long safety-net TTL so steady state incurs zero file reads or JSON unmarshaling.
type geminiConfigSnapshot struct {
	baseFingerprint      string
	sidecarFiles         []geminiFileStamp
	sidecarByID          map[string]sidecarProjectInfo
	sidecarBySID         map[string]sidecarProjectInfo
	virtualNamesByID     map[string]string
	hasVirtualIDConflict bool
	projectCandidates    []geminiProjectCandidate
	autoWorkspaceRoots   []string
	builtAt              time.Time
	writtenSeq           uint64
}

type wsStorageSnapshot struct {
	baseFingerprint string
	codeWSFiles     []codeWorkspaceStamp
	roots           []string
	builtAt         time.Time
	writtenSeq      uint64
}

const (
	geminiCfgParsedFileCacheCap  = 256
	geminiCfgWorkspaceStatMaxAge = 2 * time.Second
	geminiCfgSnapshotMaxAge      = 5 * time.Minute
)

var (
	geminiCfgCacheMu            sync.RWMutex
	geminiCfgCacheGen           uint64
	cachedGeminiCfgSnap         *geminiConfigSnapshot
	cachedGeminiCfgProjSnap     *geminiConfigSnapshot
	cachedGeminiCfgProjAt       time.Time
	cachedGeminiCfgProjects     []ProjectItem
	cachedGeminiParsedProjFiles = make(map[string]parsedGeminiProjCacheEntry)
	cachedWSStorageSnap         *wsStorageSnapshot

	geminiCfgBuildSeq atomic.Uint64
	wsStorageBuildSeq atomic.Uint64

	// Optional race-safe test hooks for counting/injecting file read errors in projects_sources.go.
	geminiCfgReadFileHook atomic.Pointer[func(string) ([]byte, error)]
	codeWSReadFileHook    atomic.Pointer[func(string, int64, func(string) bool) ([]byte, error)]
)

func readGeminiConfigFile(path string) ([]byte, error) {
	if fn := geminiCfgReadFileHook.Load(); fn != nil && *fn != nil {
		return (*fn)(path)
	}
	return os.ReadFile(path)
}

func readCodeWorkspaceFile(path string, maxBytes int64, validateFinalPath func(string) bool) ([]byte, error) {
	if fn := codeWSReadFileHook.Load(); fn != nil && *fn != nil {
		return (*fn)(path, maxBytes, validateFinalPath)
	}
	return readRegularFileLimitedNoFollowWithValidator(path, maxBytes, validateFinalPath)
}

func invalidateGeminiConfigCaches() {
	geminiCfgCacheMu.Lock()
	geminiCfgCacheGen++
	cachedGeminiCfgSnap = nil
	cachedGeminiCfgProjSnap = nil
	cachedGeminiCfgProjAt = time.Time{}
	cachedGeminiCfgProjects = nil
	clear(cachedGeminiParsedProjFiles)
	cachedWSStorageSnap = nil
	geminiCfgCacheMu.Unlock()
}

func currentGeminiCfgCacheGen() uint64 {
	geminiCfgCacheMu.RLock()
	gen := geminiCfgCacheGen
	geminiCfgCacheMu.RUnlock()
	return gen
}

func statGeminiFileStamp(filePath string) geminiFileStamp {
	fi, err := os.Stat(filePath)
	if err != nil || !fi.Mode().IsRegular() {
		return geminiFileStamp{path: filePath, exists: false}
	}
	return geminiFileStamp{
		path:        filePath,
		exists:      true,
		size:        fi.Size(),
		modTimeNano: fi.ModTime().UnixNano(),
	}
}

func geminiFileStampsMatch(stamps []geminiFileStamp) bool {
	for _, want := range stamps {
		got := statGeminiFileStamp(want.path)
		if got.exists != want.exists {
			return false
		}
		if want.exists && (got.size != want.size || got.modTimeNano != want.modTimeNano) {
			return false
		}
	}
	return true
}

func codeWorkspaceStampsMatch(stamps []codeWorkspaceStamp) bool {
	batch := newLocalStatBatch()
	for _, want := range stamps {
		if isWindowsNetworkOrRemotePath(want.requestedPath) {
			continue
		}
		if _, statErr := batch.Stat(want.requestedPath); errors.Is(statErr, errLocalPathStatTimeout) {
			continue
		}
		curResolved := evalSymlinksExistingPrefix(want.requestedPath)
		curAllowed := isSafeCodeWorkspaceTargetPath(curResolved)
		if curResolved != want.resolvedPath || curAllowed != want.allowed {
			return false
		}
		if curAllowed {
			got := statGeminiFileStamp(curResolved)
			if got.exists != want.target.exists {
				return false
			}
			if want.target.exists && (got.size != want.target.size || got.modTimeNano != want.target.modTimeNano) {
				return false
			}
		}
	}
	return true
}

// isSidecarAutomationByID determines whether a sidecar is a scheduled task / automation
// (mirroring Antigravity desktop's eS(): !hasWebUi && !strings.Contains(sidecarId, "/")).
func isSidecarAutomationByID(configDir, sidecarID string) bool {
	isAuto, _, _ := inspectSidecarAutomationByID(configDir, sidecarID)
	return isAuto
}

func inspectSidecarAutomationByID(configDir, sidecarID string) (bool, *geminiFileStamp, bool) {
	sid := strings.TrimSpace(sidecarID)
	if sid == "" || strings.Contains(sid, "/") {
		return false, nil, false
	}
	if configDir != "" && isSafeSidecarID(sid) {
		scPath := filepath.Join(configDir, "sidecars", sid, "sidecar.json")
		stamp := statGeminiFileStamp(scPath)
		if stamp.exists {
			data, err := readGeminiConfigFile(scPath)
			if err != nil {
				return true, &stamp, true
			}
			if len(data) > 0 {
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
						return false, &stamp, false
					}
				}
			}
		}
		return true, &stamp, false
	}
	return true, nil, false
}

func scanGeminiConfigInventory() ([]geminiCfgRoot, []geminiProjFileEntry, string) {
	dirs := getGeminiConfigProjectsDirs()
	roots := make([]geminiCfgRoot, 0, len(dirs))
	projFiles := make([]geminiProjFileEntry, 0, 16)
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
		cfgStamp := statGeminiFileStamp(cfgFile)
		roots = append(roots, geminiCfgRoot{
			projDir:   projDir,
			configDir: configDir,
			cfgFile:   cfgFile,
			cfgExists: cfgStamp.exists,
		})

		stampBuf.WriteString("cfg:")
		stampBuf.WriteString(cfgFile)
		if cfgStamp.exists {
			fmt.Fprintf(&stampBuf, ":%d:%d|", cfgStamp.modTimeNano, cfgStamp.size)
		} else {
			stampBuf.WriteString(":missing|")
		}

		stampBuf.WriteString("dir:")
		stampBuf.WriteString(projDir)
		entries, err := os.ReadDir(projDir)
		if err != nil {
			stampBuf.WriteString(":missing|")
			continue
		}
		stampBuf.WriteString(":ok[")
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			name := entry.Name()
			if !strings.HasSuffix(strings.ToLower(name), ".json") || strings.EqualFold(name, "outside-of-project.json") {
				continue
			}
			filePath := filepath.Join(projDir, name)
			var fi os.FileInfo
			var infoErr error
			if entry.Type()&os.ModeSymlink != 0 {
				fi, infoErr = os.Stat(filePath)
			} else {
				fi, infoErr = entry.Info()
			}
			if infoErr != nil || !fi.Mode().IsRegular() {
				continue
			}
			modTime := fi.ModTime()
			modNano := modTime.UnixNano()
			size := fi.Size()
			fmt.Fprintf(&stampBuf, "%s:%d:%d;", name, modNano, size)
			projFiles = append(projFiles, geminiProjFileEntry{
				configDir:   configDir,
				filePath:    filePath,
				name:        name,
				size:        size,
				modTime:     modTime,
				modTimeNano: modNano,
			})
		}
		stampBuf.WriteString("]|")
	}

	return roots, projFiles, stampBuf.String()
}

func loadGeminiConfigSnapshot() *geminiConfigSnapshot {
	buildSeq := geminiCfgBuildSeq.Add(1)
	now := time.Now()
	geminiCfgCacheMu.RLock()
	gen := geminiCfgCacheGen
	geminiCfgCacheMu.RUnlock()

	roots, projFiles, baseFP := scanGeminiConfigInventory()

	geminiCfgCacheMu.RLock()
	cached := cachedGeminiCfgSnap
	geminiCfgCacheMu.RUnlock()
	if cached != nil &&
		now.Sub(cached.builtAt) < geminiCfgSnapshotMaxAge &&
		cached.baseFingerprint == baseFP &&
		geminiFileStampsMatch(cached.sidecarFiles) {
		return cached
	}

	hadReadErr := false
	byID := make(map[string]sidecarProjectInfo)
	bySID := make(map[string]sidecarProjectInfo)
	configDirByPID := make(map[string]string)
	sidecarStampByPath := make(map[string]geminiFileStamp)
	sidecarStampOrder := make([]string, 0, 8)
	recordSidecarStamp := func(st *geminiFileStamp) {
		if st == nil || st.path == "" {
			return
		}
		if _, exists := sidecarStampByPath[st.path]; !exists {
			sidecarStampOrder = append(sidecarStampOrder, st.path)
		}
		sidecarStampByPath[st.path] = *st
	}

	// 1. Seed sidecar shadow projects from config.json (sidecarId -> projectId).
	for _, root := range roots {
		if !root.cfgExists {
			continue
		}
		data, err := readGeminiConfigFile(root.cfgFile)
		if err != nil {
			hadReadErr = true
			continue
		}
		if len(data) == 0 {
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
			isAuto, scStamp, scReadErr := inspectSidecarAutomationByID(root.configDir, sid)
			if scReadErr {
				hadReadErr = true
			}
			recordSidecarStamp(scStamp)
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

	// 2. Parse projects/*.json once (reusing per-file parsed entries whose size+mtime are unchanged).
	type loadedProjFile struct {
		meta geminiProjFileEntry
		prj  geminiProjectConfigFile
	}
	loadedFiles := make([]loadedProjFile, 0, len(projFiles))
	newParsedEntries := make(map[string]parsedGeminiProjCacheEntry)
	var invalidParsedPaths []string

	geminiCfgCacheMu.RLock()
	canReuseParsed := geminiCfgCacheGen == gen
	for _, pf := range projFiles {
		if canReuseParsed {
			if cachedEntry, ok := cachedGeminiParsedProjFiles[pf.filePath]; ok &&
				cachedEntry.size == pf.size &&
				cachedEntry.modTimeNano == pf.modTimeNano &&
				now.Sub(cachedEntry.cachedAt) < geminiCfgSnapshotMaxAge {
				loadedFiles = append(loadedFiles, loadedProjFile{meta: pf, prj: cachedEntry.prj})
				continue
			}
		}
		loadedFiles = append(loadedFiles, loadedProjFile{meta: pf})
	}
	geminiCfgCacheMu.RUnlock()

	filteredLoaded := loadedFiles[:0]
	for i := range loadedFiles {
		item := loadedFiles[i]
		if item.prj.ID == "" {
			data, err := readGeminiConfigFile(item.meta.filePath)
			if err != nil {
				hadReadErr = true
				continue
			}
			if len(data) == 0 {
				invalidParsedPaths = append(invalidParsedPaths, item.meta.filePath)
				continue
			}
			var prj geminiProjectConfigFile
			if err := json.Unmarshal(data, &prj); err != nil || prj.ID == "" || prj.ID == "outside-of-project" {
				invalidParsedPaths = append(invalidParsedPaths, item.meta.filePath)
				continue
			}
			item.prj = prj
			newParsedEntries[item.meta.filePath] = parsedGeminiProjCacheEntry{
				size:        item.meta.size,
				modTimeNano: item.meta.modTimeNano,
				cachedAt:    now,
				prj:         prj,
			}
		}
		filteredLoaded = append(filteredLoaded, item)
	}
	loadedFiles = filteredLoaded

	// 3. Enrich sidecar shadow project metadata from projects/*.json.
	for _, lf := range loadedFiles {
		prj := lf.prj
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
			cfgDir = lf.meta.configDir
		}
		name := strings.TrimSpace(prj.Name)
		if name == "" {
			name = sid
		}
		isAuto, scStamp, scReadErr := inspectSidecarAutomationByID(cfgDir, sid)
		if scReadErr {
			hadReadErr = true
		}
		recordSidecarStamp(scStamp)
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

	// 4. Build non-sidecar project candidates, virtual project names, and auto workspace roots.
	candidates := make([]geminiProjectCandidate, 0, len(loadedFiles))
	virtualNamesByID := make(map[string]string)
	seenNonVirtualByID := make(map[string]bool)
	seenLocalByID := make(map[string]bool)
	hasVirtualIDConflict := false
	autoRoots := make([]string, 0, 8)
	seenAutoRoots := make(map[string]bool)
	addAutoURI := func(rawURI string) {
		rawURI = strings.TrimSpace(rawURI)
		if rawURI == "" || isRemoteURI(rawURI) {
			return
		}
		norm := normalizeURI(rawURI)
		if norm == "" || isRemoteURI(norm) {
			return
		}
		p := uriToPath(norm)
		if p == "" || seenAutoRoots[p] || isWindowsNetworkOrRemotePath(p) {
			return
		}
		seenAutoRoots[p] = true
		autoRoots = append(autoRoots, p)
	}

	for _, lf := range loadedFiles {
		prj := lf.prj
		if _, isSidecar := byID[prj.ID]; isSidecar {
			continue
		}

		// Collect every local folder URI for auto-workspace roots (including multi-folder projects).
		if prj.ProjectResources != nil {
			for _, r := range prj.ProjectResources.Resources {
				if r.FolderURI != "" {
					addAutoURI(r.FolderURI)
				}
				if r.GitFolder != nil && r.GitFolder.FolderURI != "" {
					addAutoURI(r.GitFolder.FolderURI)
				}
			}
		}

		// Primary URI for project picker.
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
			if vName := strings.TrimSpace(prj.Name); vName != "" && vName != "/" && vName != "\\" && vName != "." {
				if seenLocalByID[prj.ID] {
					// A preceding local candidate shares this ID; whether the virtual entry wins
					// depends on whether that local path exists on disk.
					hasVirtualIDConflict = true
				} else if !seenNonVirtualByID[prj.ID] {
					if _, exists := virtualNamesByID[prj.ID]; !exists {
						virtualNamesByID[prj.ID] = vName
					}
				}
				modTime := lf.meta.modTime
				candidates = append(candidates, geminiProjectCandidate{
					item: ProjectItem{
						ID:          prj.ID,
						Name:        vName,
						URI:         "",
						Path:        "",
						IsWorkspace: false,
						IsVirtual:   true,
						Archived:    prj.Archived,
						LastActive:  &modTime,
					},
					isLocal: false,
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
		name := prj.Name
		if name == "" {
			name = filepath.Base(parsedPath)
		}
		if name == "" || name == "/" || name == "\\" || name == "." {
			continue
		}
		remote := isRemoteURI(norm)
		if remote && !strings.Contains(name, "(Remote)") {
			name += " (Remote)"
		}
		seenNonVirtualByID[prj.ID] = true
		if !remote {
			seenLocalByID[prj.ID] = true
		}
		modTime := lf.meta.modTime
		candidates = append(candidates, geminiProjectCandidate{
			item: ProjectItem{
				ID:          prj.ID,
				Name:        name,
				URI:         norm,
				Path:        parsedPath,
				IsWorkspace: prj.IsWorkspaceOnly,
				Archived:    prj.Archived,
				LastActive:  &modTime,
			},
			isLocal:         !remote,
			isWorkspaceOnly: prj.IsWorkspaceOnly,
		})
	}

	sort.Strings(sidecarStampOrder)
	sidecarFiles := make([]geminiFileStamp, 0, len(sidecarStampOrder))
	for _, p := range sidecarStampOrder {
		sidecarFiles = append(sidecarFiles, sidecarStampByPath[p])
	}

	snap := &geminiConfigSnapshot{
		baseFingerprint:      baseFP,
		sidecarFiles:         sidecarFiles,
		sidecarByID:          byID,
		sidecarBySID:         bySID,
		virtualNamesByID:     virtualNamesByID,
		hasVirtualIDConflict: hasVirtualIDConflict,
		projectCandidates:    candidates,
		autoWorkspaceRoots:   autoRoots,
		builtAt:              now,
		writtenSeq:           buildSeq,
	}

	// Never publish an incomplete snapshot after a transient file read error.
	// Guard both snapshot and parsed-file cache updates under one winning sequence check.
	if !hadReadErr {
		geminiCfgCacheMu.Lock()
		if geminiCfgCacheGen == gen && (cachedGeminiCfgSnap == nil || buildSeq >= cachedGeminiCfgSnap.writtenSeq) {
			cachedGeminiCfgSnap = snap
			activePaths := make(map[string]struct{}, len(projFiles))
			for _, pf := range projFiles {
				activePaths[pf.filePath] = struct{}{}
			}
			for k := range cachedGeminiParsedProjFiles {
				if _, ok := activePaths[k]; !ok {
					delete(cachedGeminiParsedProjFiles, k)
				}
			}
			for _, badPath := range invalidParsedPaths {
				delete(cachedGeminiParsedProjFiles, badPath)
			}
			for k, v := range newParsedEntries {
				if _, exists := cachedGeminiParsedProjFiles[k]; exists {
					cachedGeminiParsedProjFiles[k] = v
				} else if len(cachedGeminiParsedProjFiles) < geminiCfgParsedFileCacheCap {
					cachedGeminiParsedProjFiles[k] = v
				}
			}
		}
		geminiCfgCacheMu.Unlock()
	}

	return snap
}

// fetchSidecarProjectsInfo reads Antigravity 2.0 config.json and projects/*.json files to index
// shadow projects created for sidecars (scheduled tasks / automations & UI plugins), returning
// lookup maps keyed by projectId and sidecarId.
func fetchSidecarProjectsInfo() (map[string]sidecarProjectInfo, map[string]sidecarProjectInfo) {
	snap := loadGeminiConfigSnapshot()
	cpByID := make(map[string]sidecarProjectInfo, len(snap.sidecarByID))
	for k, v := range snap.sidecarByID {
		cpByID[k] = v
	}
	cpBySID := make(map[string]sidecarProjectInfo, len(snap.sidecarBySID))
	for k, v := range snap.sidecarBySID {
		cpBySID[k] = v
	}
	return cpByID, cpBySID
}

// fetchSidecarProjectIDs returns shadow project IDs automatically created for scheduled tasks /
// sidecars so they can be excluded from the New Conversation workspace picker.
func fetchSidecarProjectIDs() map[string]bool {
	snap := loadGeminiConfigSnapshot()
	ids := make(map[string]bool, len(snap.sidecarByID))
	for pid := range snap.sidecarByID {
		ids[pid] = true
	}
	return ids
}

// geminiConfigProjectItemsFromSnapshot returns deduplicated ProjectItem metadata
// directly from an already-loaded Gemini config snapshot without invoking os.Stat on
// user project directories. Hot lookup paths (such as BuildWorkspaceResolver and
// trajectory projectId resolution) should use this helper so an unattended macOS TCC
// permission prompt on ~/Documents, ~/Desktop, or ~/Downloads can never stall list RPCs.
func geminiConfigProjectItemsFromSnapshot(snap *geminiConfigSnapshot) []ProjectItem {
	if snap == nil || len(snap.projectCandidates) == 0 {
		return nil
	}
	items := make([]ProjectItem, 0, len(snap.projectCandidates))
	seenIDs := make(map[string]bool, len(snap.projectCandidates))
	for _, cand := range snap.projectCandidates {
		if seenIDs[cand.item.ID] {
			continue
		}
		seenIDs[cand.item.ID] = true
		items = append(items, cand.item)
	}
	return items
}

// fetchProjectsFromGeminiConfig reads Antigravity 2.0 project JSON configs from ~/.gemini/config/projects/.
func fetchProjectsFromGeminiConfig() []ProjectItem {
	snap := loadGeminiConfigSnapshot()
	now := time.Now()

	geminiCfgCacheMu.RLock()
	gen := geminiCfgCacheGen
	if cachedGeminiCfgProjects != nil &&
		cachedGeminiCfgProjSnap == snap &&
		now.Sub(cachedGeminiCfgProjAt) < geminiCfgWorkspaceStatMaxAge {
		cp := cloneProjectItems(cachedGeminiCfgProjects)
		geminiCfgCacheMu.RUnlock()
		return cp
	}
	geminiCfgCacheMu.RUnlock()

	items := make([]ProjectItem, 0, len(snap.projectCandidates))
	seenIDs := make(map[string]bool, len(snap.projectCandidates))
	statBatch := newLocalStatBatch()
	for _, cand := range snap.projectCandidates {
		if seenIDs[cand.item.ID] {
			continue
		}
		if cand.isLocal {
			fiPath, err := statBatch.Stat(cand.item.Path)
			if err != nil {
				continue
			}
			if !cand.isWorkspaceOnly && !fiPath.IsDir() {
				continue
			}
		}
		seenIDs[cand.item.ID] = true
		items = append(items, cand.item)
	}

	geminiCfgCacheMu.Lock()
	if geminiCfgCacheGen == gen && cachedGeminiCfgSnap == snap {
		cachedGeminiCfgProjSnap = snap
		cachedGeminiCfgProjAt = now
		cachedGeminiCfgProjects = cloneProjectItems(items)
	}
	geminiCfgCacheMu.Unlock()

	return items
}

// fetchGeminiConfigVirtualProjectNames returns projectId -> displayName for Antigravity 2.0
// virtual projects whose config JSON has empty projectResources (no bound local directory).
func fetchGeminiConfigVirtualProjectNames() map[string]string {
	snap := loadGeminiConfigSnapshot()
	if snap.hasVirtualIDConflict {
		items := fetchProjectsFromGeminiConfig()
		var out map[string]string
		for _, it := range items {
			if !it.IsVirtual || it.ID == "" || it.Name == "" {
				continue
			}
			if out == nil {
				out = make(map[string]string)
			}
			out[it.ID] = it.Name
		}
		return out
	}
	if len(snap.virtualNamesByID) == 0 {
		return nil
	}
	out := make(map[string]string, len(snap.virtualNamesByID))
	for k, v := range snap.virtualNamesByID {
		out[k] = v
	}
	return out
}

// fetchAutoWorkspaceRootsFromGeminiConfig collects every local folder path referenced by
// non-sidecar Antigravity project config JSONs (including multi-folder projects).
func fetchAutoWorkspaceRootsFromGeminiConfig() []string {
	snap := loadGeminiConfigSnapshot()
	cp := make([]string, len(snap.autoWorkspaceRoots))
	copy(cp, snap.autoWorkspaceRoots)
	return cp
}

// fetchAutoWorkspaceRootsFromWorkspaceStorage collects local folder paths from
// User/workspaceStorage/*/workspace.json using file-level fingerprints so unchanged
// workspace descriptors are not re-read on a fixed timer.
func fetchAutoWorkspaceRootsFromWorkspaceStorage() []string {
	buildSeq := wsStorageBuildSeq.Add(1)
	now := time.Now()
	geminiCfgCacheMu.RLock()
	gen := geminiCfgCacheGen
	geminiCfgCacheMu.RUnlock()

	wsRoots := getAntigravityWorkspaceStoragePaths()

	var stampBuf strings.Builder
	seenDirs := make(map[string]bool, len(wsRoots))
	wsJSONPaths := make([]string, 0, 16)
	for _, wsRoot := range wsRoots {
		cleanRoot := filepath.Clean(wsRoot)
		if seenDirs[cleanRoot] {
			continue
		}
		seenDirs[cleanRoot] = true
		stampBuf.WriteString(cleanRoot)
		entries, err := os.ReadDir(cleanRoot)
		if err != nil {
			stampBuf.WriteString(":missing|")
			continue
		}
		stampBuf.WriteString(":ok[")
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			wsJSON := filepath.Join(cleanRoot, entry.Name(), "workspace.json")
			st := statGeminiFileStamp(wsJSON)
			if !st.exists {
				continue
			}
			fmt.Fprintf(&stampBuf, "%s:%d:%d;", entry.Name(), st.modTimeNano, st.size)
			wsJSONPaths = append(wsJSONPaths, wsJSON)
		}
		stampBuf.WriteString("]|")
	}
	baseFP := stampBuf.String()

	geminiCfgCacheMu.RLock()
	cached := cachedWSStorageSnap
	geminiCfgCacheMu.RUnlock()

	if cached != nil &&
		now.Sub(cached.builtAt) < geminiCfgSnapshotMaxAge &&
		cached.baseFingerprint == baseFP &&
		codeWorkspaceStampsMatch(cached.codeWSFiles) {
		cp := make([]string, len(cached.roots))
		copy(cp, cached.roots)
		return cp
	}

	hadReadErr := false
	roots := make([]string, 0, 8)
	seen := make(map[string]bool)
	codeWSByPath := make(map[string]codeWorkspaceStamp)
	codeWSOrder := make([]string, 0, 4)
	addRoot := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		roots = append(roots, p)
	}

	wsStatBatch := newLocalStatBatch()
	for _, wsJSON := range wsJSONPaths {
		data, err := readGeminiConfigFile(wsJSON)
		if err != nil {
			hadReadErr = true
			continue
		}
		if len(data) == 0 {
			continue
		}
		var wsObj struct {
			Folder    string `json:"folder"`
			Workspace string `json:"workspace"`
		}
		if err := json.Unmarshal(data, &wsObj); err != nil {
			continue
		}
		if rawFolder := strings.TrimSpace(wsObj.Folder); rawFolder != "" && !isRemoteURI(rawFolder) {
			if norm := normalizeURI(rawFolder); norm != "" && !isRemoteURI(norm) {
				if folderPath := uriToPath(norm); !isWindowsNetworkOrRemotePath(folderPath) {
					addRoot(folderPath)
				}
			}
		}
		if rawWS := strings.TrimSpace(wsObj.Workspace); rawWS != "" && !isRemoteURI(rawWS) {
			if norm := normalizeURI(rawWS); norm != "" && !isRemoteURI(norm) {
				wsPath := strings.TrimSpace(uriToPath(norm))
				if wsPath != "" && !strings.ContainsRune(wsPath, 0) && filepath.IsAbs(wsPath) && !isWindowsNetworkOrRemotePath(wsPath) && strings.HasSuffix(strings.ToLower(wsPath), ".code-workspace") {
					cleanWS := filepath.Clean(wsPath)
					if _, statErr := wsStatBatch.Stat(cleanWS); errors.Is(statErr, errLocalPathStatTimeout) {
						hadReadErr = true
						continue
					}
					resolvedWS := evalSymlinksExistingPrefix(cleanWS)
					allowed := isSafeCodeWorkspaceTargetPath(resolvedWS)
					var target geminiFileStamp
					if allowed {
						target = statGeminiFileStamp(resolvedWS)
					}
					if _, tracked := codeWSByPath[cleanWS]; !tracked {
						codeWSOrder = append(codeWSOrder, cleanWS)
						codeWSByPath[cleanWS] = codeWorkspaceStamp{
							requestedPath: cleanWS,
							resolvedPath:  resolvedWS,
							allowed:       allowed,
							target:        target,
						}
					}
					if allowed && target.exists && target.size <= maxCodeWorkspaceFileBytes {
						folders, readErr := extractCodeWorkspaceFolderPathsResolved(cleanWS, resolvedWS)
						if readErr {
							hadReadErr = true
						}
						for _, folderPath := range folders {
							addRoot(folderPath)
						}
					}
				}
			}
		}
	}

	sort.Strings(codeWSOrder)
	codeWSFiles := make([]codeWorkspaceStamp, 0, len(codeWSOrder))
	for _, p := range codeWSOrder {
		codeWSFiles = append(codeWSFiles, codeWSByPath[p])
	}

	if !hadReadErr {
		snap := &wsStorageSnapshot{
			baseFingerprint: baseFP,
			codeWSFiles:     codeWSFiles,
			roots:           make([]string, len(roots)),
			builtAt:         now,
			writtenSeq:      buildSeq,
		}
		copy(snap.roots, roots)

		geminiCfgCacheMu.Lock()
		if geminiCfgCacheGen == gen && (cachedWSStorageSnap == nil || buildSeq >= cachedWSStorageSnap.writtenSeq) {
			cachedWSStorageSnap = snap
		}
		geminiCfgCacheMu.Unlock()
	}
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
	if p == "" || isWindowsNetworkOrRemotePath(p) {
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
	if isWindowsNetworkOrRemotePath(cleanWS) {
		return nil
	}
	if _, statErr := statLocalPathBounded(cleanWS); errors.Is(statErr, errLocalPathStatTimeout) {
		return nil
	}
	resolvedWS := evalSymlinksExistingPrefix(cleanWS)
	if !isSafeCodeWorkspaceTargetPath(resolvedWS) {
		return nil
	}
	folders, _ := extractCodeWorkspaceFolderPathsResolved(cleanWS, resolvedWS)
	return folders
}

func extractCodeWorkspaceFolderPathsResolved(cleanWS, resolvedWS string) ([]string, bool) {
	// Use readRegularFileLimitedNoFollowWithValidator with a target-path validator
	// instead of readRegularFileLimitedNoFollow: on Windows, openRegularNoFollow defaults to
	// IsSafeReadableFilePath -> AllowedReadableFileRoots -> allowedWorkspaceRootsWithSeq ->
	// fetchAutoWorkspaceRootsFromWorkspaceStorage -> extractCodeWorkspaceFolderPaths, causing
	// infinite recursion (and rejecting legitimate .code-workspace files outside HOME).
	// Suffix is checked on the requested path above so symlinked .code-workspace aliases
	// targeting a differently named file remain supported.
	data, err := readCodeWorkspaceFile(resolvedWS, maxCodeWorkspaceFileBytes, isSafeCodeWorkspaceTargetPath)
	if err != nil {
		return nil, true
	}
	if len(data) == 0 {
		return nil, false
	}
	cleaned := stripJSONCCommentsAndTrailingCommas(data)
	var ws struct {
		Folders []struct {
			Path string `json:"path"`
			URI  string `json:"uri"`
		} `json:"folders"`
	}
	if err := json.Unmarshal(cleaned, &ws); err != nil || len(ws.Folders) == 0 {
		return nil, false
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
	return out, false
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
		lReq, lErr := http.NewRequestWithContext(lCtx, http.MethodPost, p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ListProjects"), strings.NewReader("{}"))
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
		readURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ReadProjects")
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
	statBatch := newLocalStatBatch()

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
				if fiPath, err := statBatch.Stat(parsedPath); err != nil {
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
	statBatch := newLocalStatBatch()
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
			if fi, err := statBatch.Stat(path); err != nil {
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
	LastModifiedTime         string      `json:"lastModifiedTime"`
	Source                   interface{} `json:"source,omitempty"`
	ProjectID                string      `json:"projectId,omitempty"`
	ForkParentConversationID string      `json:"forkParentConversationId,omitempty"`
	Annotations              *struct {
		ProjectID            string `json:"projectId,omitempty"`
		InteractivelyResumed bool   `json:"interactivelyResumed,omitempty"`
	} `json:"annotations"`
	TrajectoryMetadata *struct {
		Source               interface{}            `json:"source,omitempty"`
		ProjectID            string                 `json:"projectId,omitempty"`
		WorkspaceUris        []string               `json:"workspaceUris"`
		ParentConversationID string                 `json:"parentConversationId,omitempty"`
		SubagentSpec         interface{}            `json:"subagentSpec,omitempty"`
		AgentScript          interface{}            `json:"agentScript,omitempty"`
		IsBattleModeFork     bool                   `json:"isBattleModeFork,omitempty"`
		NestingDepth         int                    `json:"nestingDepth,omitempty"`
		RootConversationID   string                 `json:"rootConversationId,omitempty"`
		InteractionMode      interface{}            `json:"interactionMode,omitempty"`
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
	listURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ListProjects")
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
	readURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/ReadProjects")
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
