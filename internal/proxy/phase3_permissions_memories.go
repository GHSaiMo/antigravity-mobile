package proxy

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

var permissionConfigMu sync.Mutex

// PermissionState represents the resolved permission preset and raw Antigravity userSettings flags.
type PermissionState struct {
	OK                     bool   `json:"ok"`
	Preset                 string `json:"preset"`         // legacy 3-tier compat for shipped clients: "strict" | "sandbox" | "auto"
	Mode                   string `json:"mode,omitempty"` // exact 4-tier upstream mode: "strict" | "default" | "auto" | "turbo"
	Label                  string `json:"label"`
	IsUnlocked             bool   `json:"isUnlocked"`
	PermissionPreset       string `json:"permissionPreset"`
	AutoExecutionPolicy    string `json:"autoExecutionPolicy"`
	NonWorkspaceFilePolicy string `json:"nonWorkspaceFileAccessPolicy"`
	EnableTerminalSandbox  bool   `json:"enableTerminalSandbox"`
	Source                 string `json:"source"`
	GlobalMode             string `json:"globalMode,omitempty"`
	GlobalLabel            string `json:"globalLabel,omitempty"`
	CascadeID              string `json:"cascadeId,omitempty"`
	CascadeMode            string `json:"cascadeMode,omitempty"`
	IsCascadeOverride      bool   `json:"isCascadeOverride,omitempty"`
}

var (
	cascadePermMu              sync.RWMutex
	cascadePermCachePath       string
	cascadePermOverrides       map[string]string
	upstreamCascadePermPresets = make(map[string]string)
)

func resolveCascadePermissionsPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".multigravity", "cascade_permissions.json")
}

func normalizeCascadePermissionMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "inherit", "global", "unspecified", "agent_permission_preset_unspecified":
		return ""
	case "strict", "request_review", "agent_permission_preset_request_review":
		return "strict"
	case "default", "sandbox", "agent_permission_preset_default":
		return "default"
	case "auto", "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		return "auto"
	case "turbo", "agent_permission_preset_turbo":
		return "turbo"
	default:
		return ""
	}
}

func upstreamPresetForCanonicalMode(mode string) string {
	switch normalizeCascadePermissionMode(mode) {
	case "turbo":
		return "AGENT_PERMISSION_PRESET_TURBO"
	case "auto":
		return "AGENT_PERMISSION_PRESET_AUTO"
	case "default":
		return "AGENT_PERMISSION_PRESET_DEFAULT"
	case "strict":
		return "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
	default:
		return "AGENT_PERMISSION_PRESET_UNSPECIFIED"
	}
}

func loadCascadePermissionOverridesLocked() map[string]string {
	path := resolveCascadePermissionsPath()
	if cascadePermOverrides != nil && cascadePermCachePath == path {
		return cascadePermOverrides
	}
	loaded := make(map[string]string)
	if raw, err := os.ReadFile(path); err == nil && len(raw) > 0 {
		var doc map[string]string
		if json.Unmarshal(raw, &doc) == nil {
			for k, v := range doc {
				if norm := normalizeCascadePermissionMode(v); norm != "" && k != "" {
					loaded[k] = norm
				}
			}
		}
	}
	cascadePermCachePath = path
	cascadePermOverrides = loaded
	return cascadePermOverrides
}

func saveCascadePermissionOverridesLocked(m map[string]string) error {
	path := resolveCascadePermissionsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(encoded, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ObserveUpstreamCascadePermissionPreset records the per-conversation permissionPreset seen in
// upstream trajectory annotations (set from Antigravity Desktop or mobile).
func ObserveUpstreamCascadePermissionPreset(cascadeID, rawPreset string) {
	if cascadeID == "" {
		return
	}
	norm := normalizeCascadePermissionMode(rawPreset)
	cascadePermMu.Lock()
	defer cascadePermMu.Unlock()
	if norm == "" {
		delete(upstreamCascadePermPresets, cascadeID)
		return
	}
	if len(upstreamCascadePermPresets) > maxMetadataMapSize {
		count := 0
		for k := range upstreamCascadePermPresets {
			delete(upstreamCascadePermPresets, k)
			count++
			if count >= maxMetadataMapSize/2 {
				break
			}
		}
	}
	upstreamCascadePermPresets[cascadeID] = norm
}

// GetCascadePermissionMode returns any explicit per-conversation permission mode ("strict"|"default"|"auto"|"turbo"),
// or "" if the conversation inherits the global default.
func GetCascadePermissionMode(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	cascadePermMu.Lock()
	defer cascadePermMu.Unlock()
	overrides := loadCascadePermissionOverridesLocked()
	if m, ok := overrides[cascadeID]; ok && m != "" {
		return m
	}
	return upstreamCascadePermPresets[cascadeID]
}

// SetCascadePermissionMode persists or clears (when mode is "" / "inherit") a per-conversation permission override.
func SetCascadePermissionMode(cascadeID, mode string) error {
	if cascadeID == "" {
		return nil
	}
	norm := normalizeCascadePermissionMode(mode)
	cascadePermMu.Lock()
	defer cascadePermMu.Unlock()
	overrides := loadCascadePermissionOverridesLocked()
	if norm == "" {
		delete(overrides, cascadeID)
		delete(upstreamCascadePermPresets, cascadeID)
	} else {
		overrides[cascadeID] = norm
		upstreamCascadePermPresets[cascadeID] = norm
	}
	return saveCascadePermissionOverridesLocked(overrides)
}

func buildPermissionStateFromMode(mode, source string) PermissionState {
	target := upstreamPresetForCanonicalMode(mode)
	label, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(target)
	canonical, resolvedMode, _, unlocked := classifyPermissionPreset(upPreset, execPolicy, filePolicy)
	return PermissionState{
		OK:                     true,
		Preset:                 canonical,
		Mode:                   resolvedMode,
		Label:                  label,
		IsUnlocked:             unlocked,
		PermissionPreset:       upPreset,
		AutoExecutionPolicy:    execPolicy,
		NonWorkspaceFilePolicy: filePolicy,
		EnableTerminalSandbox:  sandbox,
		Source:                 source,
	}
}

// applyPermissionModeToCascadeConfig updates plannerConfig.toolConfig permission & sandbox fields
// to match the target mode ("strict" | "default" | "auto" | "turbo").
// When forceCreateToolConfig is false, it only patches toolConfig if already present in cfgObj.
func applyPermissionModeToCascadeConfig(cfgObj interface{}, mode string, forceCreateToolConfig bool) interface{} {
	norm := normalizeCascadePermissionMode(mode)
	if norm == "" {
		return cfgObj
	}
	cfgMap, ok := cfgObj.(map[string]interface{})
	if !ok || cfgMap == nil {
		if !forceCreateToolConfig {
			return cfgObj
		}
		cfgMap = make(map[string]interface{})
	}
	pCfg, _ := cfgMap["plannerConfig"].(map[string]interface{})
	if pCfg == nil {
		if !forceCreateToolConfig {
			return cfgObj
		}
		pCfg = make(map[string]interface{})
	}
	toolCfg, hasToolCfg := pCfg["toolConfig"].(map[string]interface{})
	if !hasToolCfg || toolCfg == nil {
		if !forceCreateToolConfig {
			return cfgObj
		}
		toolCfg = make(map[string]interface{})
	}

	upPreset := upstreamPresetForCanonicalMode(norm)
	sandbox := norm != "turbo"
	autoExec := "CASCADE_COMMANDS_AUTO_EXECUTION_OFF"
	switch norm {
	case "turbo":
		autoExec = "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER"
	case "auto", "default":
		autoExec = "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO"
	}

	permCfg, _ := toolCfg["permissionConfig"].(map[string]interface{})
	if permCfg == nil {
		permCfg = make(map[string]interface{})
	}
	permCfg["effectivePermissionPreset"] = upPreset
	permCfg["permissionsV2"] = true
	effGrants, _ := permCfg["effectiveGrants"].(map[string]interface{})
	if effGrants == nil {
		effGrants = make(map[string]interface{})
	}
	if norm == "turbo" {
		effGrants["allow"] = []string{
			"read_file(*)",
			"write_file(*)",
			"mcp(*)",
			"read_url(*)",
			"execute_url(*)",
			"download_url(*)",
		}
	} else {
		delete(effGrants, "allow")
	}
	permCfg["effectiveGrants"] = effGrants
	toolCfg["permissionConfig"] = permCfg

	runCmd, _ := toolCfg["runCommand"].(map[string]interface{})
	if runCmd == nil {
		runCmd = make(map[string]interface{})
	}
	runCmd["enableTerminalSandbox"] = sandbox
	autoCmd, _ := runCmd["autoCommandConfig"].(map[string]interface{})
	if autoCmd == nil {
		autoCmd = make(map[string]interface{})
	}
	autoCmd["autoExecutionPolicy"] = autoExec
	runCmd["autoCommandConfig"] = autoCmd
	toolCfg["runCommand"] = runCmd

	pCfg["toolConfig"] = toolCfg
	cfgMap["plannerConfig"] = pCfg
	return cfgMap
}

func resolveLocalGeminiConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "config", "config.json")
}

func permissionPresetProfile(preset string) (label, upPreset, execPolicy, filePolicy string, sandbox bool) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "sandbox", "default", "agent_permission_preset_default":
		return "离席沙箱放行", "AGENT_PERMISSION_PRESET_DEFAULT", "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO", "FILE_ACCESS_POLICY_ASK", true
	case "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		// Antigravity Auto preset: terminal sandbox stays ON, outside-project reads auto-approved (2.35+), sensitive dirs protected.
		return "智能自动 (沙箱)", "AGENT_PERMISSION_PRESET_AUTO", "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO", "FILE_ACCESS_POLICY_ASK", true
	case "auto", "turbo", "agent_permission_preset_turbo":
		return "全自动 (Turbo)", "AGENT_PERMISSION_PRESET_TURBO", "CASCADE_COMMANDS_AUTO_EXECUTION_TURBO", "FILE_ACCESS_POLICY_ALLOW", false
	default:
		return "严格审批", "AGENT_PERMISSION_PRESET_REQUEST_REVIEW", "CASCADE_COMMANDS_AUTO_EXECUTION_OFF", "FILE_ACCESS_POLICY_ASK", true
	}
}

func classifyPermissionPreset(upPreset, execPolicy, filePolicy string) (preset, mode, label string, unlocked bool) {
	p := strings.ToUpper(strings.TrimSpace(upPreset))
	e := strings.ToUpper(strings.TrimSpace(execPolicy))
	f := strings.ToUpper(strings.TrimSpace(filePolicy))
	switch p {
	case "AGENT_PERMISSION_PRESET_TURBO":
		return "auto", "turbo", "全自动 (Turbo)", true
	case "AGENT_PERMISSION_PRESET_AUTO":
		return "auto", "auto", "智能自动 (沙箱)", true
	case "AGENT_PERMISSION_PRESET_DEFAULT":
		return "sandbox", "default", "离席沙箱放行", true
	case "AGENT_PERMISSION_PRESET_REQUEST_REVIEW":
		return "strict", "strict", "严格审批", false
	}
	if e == "CASCADE_COMMANDS_AUTO_EXECUTION_TURBO" || f == "FILE_ACCESS_POLICY_ALLOW" {
		return "auto", "turbo", "全自动 (Turbo)", true
	}
	if e == "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO" {
		return "sandbox", "default", "离席沙箱放行", true
	}
	return "strict", "strict", "严格审批", false
}

func defaultSandboxForUpstreamPreset(upPreset string) (bool, bool) {
	switch strings.ToUpper(strings.TrimSpace(upPreset)) {
	case "AGENT_PERMISSION_PRESET_TURBO":
		return false, true
	case "AGENT_PERMISSION_PRESET_AUTO", "AGENT_PERMISSION_PRESET_DEFAULT", "AGENT_PERMISSION_PRESET_REQUEST_REVIEW":
		return true, true
	default:
		return false, false
	}
}

func readLocalPermissionState() PermissionState {
	state := PermissionState{
		OK:                     true,
		Preset:                 "strict",
		Mode:                   "strict",
		Label:                  "严格审批",
		IsUnlocked:             false,
		PermissionPreset:       "AGENT_PERMISSION_PRESET_REQUEST_REVIEW",
		AutoExecutionPolicy:    "CASCADE_COMMANDS_AUTO_EXECUTION_OFF",
		NonWorkspaceFilePolicy: "FILE_ACCESS_POLICY_ASK",
		EnableTerminalSandbox:  true,
		Source:                 "local",
	}

	cfgPath := resolveLocalGeminiConfigPath()
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return state
	}
	var doc map[string]interface{}
	if json.Unmarshal(raw, &doc) != nil {
		return state
	}
	us, ok := doc["userSettings"].(map[string]interface{})
	if !ok {
		return state
	}
	if v, ok := us["permissionPreset"].(string); ok && v != "" {
		state.PermissionPreset = v
	}
	if v, ok := us["autoExecutionPolicy"].(string); ok && v != "" {
		state.AutoExecutionPolicy = v
	}
	if v, ok := us["nonWorkspaceFileAccessPolicy"].(string); ok && v != "" {
		state.NonWorkspaceFilePolicy = v
	}
	if v, ok := us["enableTerminalSandbox"].(bool); ok {
		state.EnableTerminalSandbox = v
	} else if defSandbox, ok := defaultSandboxForUpstreamPreset(state.PermissionPreset); ok {
		state.EnableTerminalSandbox = defSandbox
	}
	state.Preset, state.Mode, state.Label, state.IsUnlocked = classifyPermissionPreset(
		state.PermissionPreset,
		state.AutoExecutionPolicy,
		state.NonWorkspaceFilePolicy,
	)
	return state
}

func writeLocalPermissionPreset(preset string) (PermissionState, error) {
	permissionConfigMu.Lock()
	defer permissionConfigMu.Unlock()

	label, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(preset)
	cfgPath := resolveLocalGeminiConfigPath()
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o755); err != nil {
		return PermissionState{}, err
	}

	doc := make(map[string]interface{})
	if raw, err := os.ReadFile(cfgPath); err == nil && len(raw) > 0 {
		_ = json.Unmarshal(raw, &doc)
	}
	us, _ := doc["userSettings"].(map[string]interface{})
	if us == nil {
		us = make(map[string]interface{})
	}
	us["permissionPreset"] = upPreset
	us["autoExecutionPolicy"] = execPolicy
	us["nonWorkspaceFileAccessPolicy"] = filePolicy
	us["enableTerminalSandbox"] = sandbox
	doc["userSettings"] = us

	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return PermissionState{}, err
	}
	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, append(encoded, '\n'), 0o600); err != nil {
		return PermissionState{}, err
	}
	if err := os.Rename(tmp, cfgPath); err != nil {
		return PermissionState{}, err
	}

	canonical, mode, _, unlocked := classifyPermissionPreset(upPreset, execPolicy, filePolicy)
	return PermissionState{
		OK:                     true,
		Preset:                 canonical,
		Mode:                   mode,
		Label:                  label,
		IsUnlocked:             unlocked,
		PermissionPreset:       upPreset,
		AutoExecutionPolicy:    execPolicy,
		NonWorkspaceFilePolicy: filePolicy,
		EnableTerminalSandbox:  sandbox,
		Source:                 "local",
	}, nil
}

func (p *Proxy) resolveGlobalPermissionState(ctx context.Context) PermissionState {
	state := readLocalPermissionState()
	if port, _ := p.ActiveUpstream(); port > 0 {
		rpcCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		body, status, err := p.callUpstreamRPC(rpcCtx, "GetPermissionSettings", map[string]interface{}{})
		cancel()
		if err == nil && status == http.StatusOK && len(body) > 2 {
			var up struct {
				GlobalPreset string `json:"globalPreset"`
				Settings     *struct {
					PermissionPreset       string `json:"permissionPreset"`
					AutoExecutionPolicy    string `json:"autoExecutionPolicy"`
					NonWorkspaceFilePolicy string `json:"nonWorkspaceFileAccessPolicy"`
					EnableTerminalSandbox  *bool  `json:"enableTerminalSandbox"`
				} `json:"settings"`
			}
			if json.Unmarshal(body, &up) == nil {
				if up.Settings != nil && up.Settings.PermissionPreset != "" {
					state.PermissionPreset = up.Settings.PermissionPreset
					state.AutoExecutionPolicy = firstNonEmpty(up.Settings.AutoExecutionPolicy, state.AutoExecutionPolicy)
					state.NonWorkspaceFilePolicy = firstNonEmpty(up.Settings.NonWorkspaceFilePolicy, state.NonWorkspaceFilePolicy)
					if up.Settings.EnableTerminalSandbox != nil {
						state.EnableTerminalSandbox = *up.Settings.EnableTerminalSandbox
					} else if defSandbox, ok := defaultSandboxForUpstreamPreset(state.PermissionPreset); ok {
						state.EnableTerminalSandbox = defSandbox
					}
					state.Preset, state.Mode, state.Label, state.IsUnlocked = classifyPermissionPreset(
						state.PermissionPreset, state.AutoExecutionPolicy, state.NonWorkspaceFilePolicy,
					)
					state.Source = "upstream+local"
				} else if gp := strings.TrimSpace(up.GlobalPreset); gp != "" && !strings.EqualFold(gp, "AGENT_PERMISSION_PRESET_UNSPECIFIED") {
					label, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(gp)
					canonical, mode, _, unlocked := classifyPermissionPreset(upPreset, execPolicy, filePolicy)
					state.Preset = canonical
					state.Mode = mode
					state.Label = label
					state.IsUnlocked = unlocked
					state.PermissionPreset = upPreset
					state.AutoExecutionPolicy = execPolicy
					state.NonWorkspaceFilePolicy = filePolicy
					state.EnableTerminalSandbox = sandbox
					state.Source = "upstream+local"
				}
			}
		}
	}
	state.GlobalMode = state.Mode
	state.GlobalLabel = state.Label
	return state
}

// HandlePermissions gets or updates Antigravity autonomous permission settings (global or per-conversation).
func (p *Proxy) HandlePermissions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		globalState := p.resolveGlobalPermissionState(r.Context())
		qCascadeID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if qCascadeID != "" && cascadeIDRe.MatchString(qCascadeID) {
			if cMode := GetCascadePermissionMode(qCascadeID); cMode != "" {
				eff := buildPermissionStateFromMode(cMode, "cascade")
				eff.GlobalMode = globalState.Mode
				eff.GlobalLabel = globalState.Label
				eff.CascadeID = qCascadeID
				eff.CascadeMode = cMode
				eff.IsCascadeOverride = true
				writeJSONStatus(w, http.StatusOK, eff)
				return
			}
			globalState.CascadeID = qCascadeID
		}
		writeJSONStatus(w, http.StatusOK, globalState)
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Preset    string `json:"preset"`
		Mode      string `json:"mode"`
		CascadeID string `json:"cascadeId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}

	// Per-conversation permission override (does not mutate global config.json or other sessions)
	if cid := strings.TrimSpace(req.CascadeID); cid != "" {
		if !cascadeIDRe.MatchString(cid) {
			writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
			return
		}
		rawTarget := strings.TrimSpace(req.Mode)
		if rawTarget == "" {
			rawTarget = strings.TrimSpace(req.Preset)
		}
		normCascadeMode := normalizeCascadePermissionMode(rawTarget)
		if err := SetCascadePermissionMode(cid, normCascadeMode); err != nil {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}

		globalState := p.resolveGlobalPermissionState(r.Context())
		effectiveMode := normCascadeMode
		if effectiveMode == "" {
			effectiveMode = globalState.Mode
		}

		// Patch cached cascadeConfig so next SendUserCascadeMessage immediately reflects the mode
		defaultTrajCache.cascadeConfigsMu.Lock()
		if defaultTrajCache.cascadeConfigs != nil {
			if existingCfg := defaultTrajCache.cascadeConfigs[cid]; len(existingCfg) > 2 {
				var cfgObj interface{}
				if json.Unmarshal(existingCfg, &cfgObj) == nil {
					patched := applyPermissionModeToCascadeConfig(cfgObj, effectiveMode, false)
					if encoded, err := json.Marshal(patched); err == nil {
						defaultTrajCache.cascadeConfigs[cid] = encoded
					}
				}
			}
		}
		defaultTrajCache.cascadeConfigsMu.Unlock()
		ClearTrajectoryCache(cid)

		if port, _ := p.ActiveUpstream(); port > 0 {
			upPreset := upstreamPresetForCanonicalMode(normCascadeMode)
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			_, _, _ = p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
				"cascadeIds":       []string{cid},
				"mergeAnnotations": true,
				"annotations": map[string]interface{}{
					"permissionPreset": upPreset,
				},
			})
			cancel()
			p.SuppressDesktopFocus(AntiReflectionDuration)
		}

		if normCascadeMode == "" {
			globalState.CascadeID = cid
			globalState.CascadeMode = ""
			globalState.IsCascadeOverride = false
			writeJSONStatus(w, http.StatusOK, globalState)
			return
		}

		eff := buildPermissionStateFromMode(normCascadeMode, "cascade")
		eff.GlobalMode = globalState.Mode
		eff.GlobalLabel = globalState.Label
		eff.CascadeID = cid
		eff.CascadeMode = normCascadeMode
		eff.IsCascadeOverride = true
		writeJSONStatus(w, http.StatusOK, eff)
		return
	}

	target := strings.TrimSpace(req.Preset)
	if m := strings.ToLower(strings.TrimSpace(req.Mode)); m != "" {
		switch m {
		case "auto":
			target = "agent_permission_preset_auto"
		case "turbo":
			target = "agent_permission_preset_turbo"
		case "default", "sandbox":
			target = "agent_permission_preset_default"
		case "strict", "request_review":
			target = "agent_permission_preset_request_review"
		default:
			target = m
		}
	}
	state, err := writeLocalPermissionPreset(target)
	if err != nil {
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}
	state.GlobalMode = state.Mode
	state.GlobalLabel = state.Label

	if port, _ := p.ActiveUpstream(); port > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 1500*time.Millisecond)
		_, status, rpcErr := p.callUpstreamRPC(ctx, "UpdatePermissionSettings", map[string]interface{}{
			"settings": map[string]interface{}{
				"permissionPreset":             state.PermissionPreset,
				"autoExecutionPolicy":          state.AutoExecutionPolicy,
				"nonWorkspaceFileAccessPolicy": state.NonWorkspaceFilePolicy,
				"enableTerminalSandbox":        state.EnableTerminalSandbox,
			},
		})
		cancel()
		if rpcErr == nil && status == http.StatusOK {
			state.Source = "upstream+local"
		} else {
			ctx2, cancel2 := context.WithTimeout(r.Context(), 1500*time.Millisecond)
			_, status2, rpcErr2 := p.callUpstreamRPC(ctx2, "UpdatePermissionSettings", map[string]interface{}{
				"globalPreset": state.PermissionPreset,
			})
			cancel2()
			if rpcErr2 == nil && status2 == http.StatusOK {
				state.Source = "upstream+local"
			}
		}
	}

	writeJSONStatus(w, http.StatusOK, state)
}

// MemoryEntry represents a unified rule, GEMINI.md instruction, or cascade memory item.
type MemoryEntry struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Scope    string `json:"scope"` // "global", "workspace", "memory"
	Path     string `json:"path"`
	Content  string `json:"content"`
	Editable bool   `json:"editable"`
}

func allowedMemoryRoots(workspacePath string) []string {
	home, _ := os.UserHomeDir()
	roots := []string{
		filepath.Join(home, ".gemini", "GEMINI.md"),
		filepath.Join(home, ".gemini", "config", "GEMINI.md"),
		filepath.Join(home, ".agents", "rules"),
	}
	for _, agDir := range antigravityHomeCandidatesForHome(home) {
		roots = append(roots, filepath.Join(agDir, "memories"))
	}
	if workspacePath != "" {
		roots = append(roots,
			filepath.Join(workspacePath, "GEMINI.md"),
			filepath.Join(workspacePath, ".agents", "rules"),
		)
	}
	return roots
}

func isWithinMemoryRoots(target string, roots []string) bool {
	if strings.TrimSpace(target) == "" || strings.ContainsRune(target, 0) {
		return false
	}
	cleanLex, err := filepath.Abs(filepath.Clean(target))
	if err != nil {
		return false
	}
	if fi, lerr := os.Lstat(cleanLex); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
		return false
	}
	cleanTarget := evalSymlinksExistingPrefix(cleanLex)
	for _, root := range roots {
		cleanRootLex, err := filepath.Abs(filepath.Clean(root))
		if err != nil {
			continue
		}
		cleanRoot := evalSymlinksExistingPrefix(cleanRootLex)
		if cleanTarget == cleanRoot {
			return true
		}
		if strings.HasSuffix(cleanRoot, ".md") {
			continue
		}
		rel, err := filepath.Rel(cleanRoot, cleanTarget)
		if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			ext := strings.ToLower(filepath.Ext(cleanTarget))
			if ext == ".md" || ext == ".txt" {
				return true
			}
		}
	}
	return false
}

// HandleMemories manages Antigravity rules/instructions/memories via GetAllRules + sandboxed local files.
func (p *Proxy) HandleMemories(w http.ResponseWriter, r *http.Request) {
	home, _ := os.UserHomeDir()
	workspacePath := ""
	if ws := r.URL.Query().Get("workspacePath"); ws != "" {
		workspacePath = ws
	} else if wsURI := r.URL.Query().Get("workspaceUri"); wsURI != "" {
		workspacePath = uriToFilePath(wsURI)
	}
	if workspacePath != "" {
		validWS, wsErr := validateWorkspaceDir(workspacePath, false)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		workspacePath = validWS
	}

	if r.Method == http.MethodGet {
		memRoots := allowedMemoryRoots(workspacePath)
		items := collectLocalMemories(home, workspacePath)
		// Merge any upstream GetAllRules entries not yet in local list.
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			body, status, err := p.callUpstreamRPC(ctx, "GetAllRules", map[string]interface{}{})
			cancel()
			if err == nil && status == http.StatusOK {
				var up struct {
					Rules []struct {
						Name        string `json:"name"`
						Path        string `json:"path"`
						Content     string `json:"content"`
						Description string `json:"description"`
					} `json:"rules"`
				}
				if json.Unmarshal(body, &up) == nil {
					seen := make(map[string]bool)
					for _, it := range items {
						seen[it.Path] = true
					}
					for _, rl := range up.Rules {
						if rl.Path != "" && seen[rl.Path] {
							continue
						}
						editable := isWithinMemoryRoots(rl.Path, memRoots)
						content := rl.Content
						if content == "" && rl.Path != "" && editable {
							if raw, err := readRegularFileLimitedNoFollow(rl.Path, 1<<20); err == nil {
								content = string(raw)
							}
						}
						items = append(items, MemoryEntry{
							ID:       firstNonEmpty(rl.Path, rl.Name),
							Title:    firstNonEmpty(rl.Name, filepath.Base(rl.Path), "Rule"),
							Scope:    "global",
							Path:     rl.Path,
							Content:  content,
							Editable: editable,
						})
					}
				}
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"items": items,
		})
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Action        string `json:"action"` // "upsert" | "delete"
		Scope         string `json:"scope"`  // "global" | "workspace" | "memory"
		WorkspacePath string `json:"workspacePath"`
		Path          string `json:"path"`
		Title         string `json:"title"`
		Content       string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	if req.WorkspacePath != "" {
		validWS, wsErr := validateWorkspaceDir(req.WorkspacePath, false)
		if wsErr != nil {
			writeRPCError(w, http.StatusForbidden, wsErr.Error())
			return
		}
		workspacePath = validWS
	}
	roots := allowedMemoryRoots(workspacePath)

	targetPath := strings.TrimSpace(req.Path)
	if targetPath == "" {
		slug := sanitizeFileSlug(req.Title)
		if slug == "" {
			slug = "custom-memory"
		}
		switch req.Scope {
		case "workspace":
			if workspacePath == "" {
				writeRPCError(w, http.StatusBadRequest, "未指定工作区路径")
				return
			}
			targetPath = filepath.Join(workspacePath, ".agents", "rules", slug+".md")
		case "memory":
			targetPath = filepath.Join(resolveAntigravityHomeDirForHome(home), "memories", slug+".md")
		default:
			targetPath = filepath.Join(home, ".agents", "rules", slug+".md")
		}
	}

	if !isWithinMemoryRoots(targetPath, roots) {
		writeRPCError(w, http.StatusForbidden, "路径不在允许的记忆与规则目录内")
		return
	}
	if err := ensureNotSymlinkTarget(targetPath); err != nil {
		writeRPCError(w, http.StatusForbidden, err.Error())
		return
	}
	resolvedTarget := evalSymlinksExistingPrefix(targetPath)
	if !isWithinMemoryRoots(resolvedTarget, roots) {
		writeRPCError(w, http.StatusForbidden, "路径不在允许的记忆与规则目录内")
		return
	}

	if strings.EqualFold(req.Action, "delete") {
		if raw, readErr := readRegularFileLimitedNoFollow(resolvedTarget, 1<<20); readErr == nil && len(raw) > 0 && home != "" {
			backupDir := filepath.Join(home, ".gemini", "backups", "deleted_memories")
			if mkErr := os.MkdirAll(backupDir, 0o700); mkErr == nil {
				stamp := time.Now().Format("20060102-150405.000")
				backupPath := filepath.Join(backupDir, stamp+"_"+filepath.Base(resolvedTarget))
				_ = os.WriteFile(backupPath, raw, 0o600)
			}
		}
		if err := os.Remove(resolvedTarget); err != nil && !os.IsNotExist(err) {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":    true,
			"items": collectLocalMemories(home, workspacePath),
		})
		return
	}

	if err := os.MkdirAll(filepath.Dir(resolvedTarget), 0o755); err != nil {
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}
	// Re-verify after MkdirAll so newly created parent chain contains no escaping symlinks.
	if err := ensureNotSymlinkTarget(resolvedTarget); err != nil || !isWithinMemoryRoots(resolvedTarget, roots) {
		writeRPCError(w, http.StatusForbidden, "拒绝写入非法或符号链接路径")
		return
	}
	tmp := resolvedTarget + ".tmp"
	if err := os.WriteFile(tmp, []byte(req.Content), 0o600); err != nil {
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.Rename(tmp, resolvedTarget); err != nil {
		_ = os.Remove(tmp)
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"path":  resolvedTarget,
		"items": collectLocalMemories(home, workspacePath),
	})
}

func collectLocalMemories(home, workspacePath string) []MemoryEntry {
	roots := allowedMemoryRoots(workspacePath)
	var out []MemoryEntry
	addFile := func(title, scope, path string) {
		if !isWithinMemoryRoots(path, roots) {
			return
		}
		raw, err := readRegularFileLimitedNoFollow(path, 1<<20)
		if err != nil {
			return
		}
		out = append(out, MemoryEntry{
			ID:       path,
			Title:    title,
			Scope:    scope,
			Path:     path,
			Content:  string(raw),
			Editable: true,
		})
	}

	globalCandidates := []string{
		filepath.Join(home, ".gemini", "GEMINI.md"),
		filepath.Join(home, ".gemini", "config", "GEMINI.md"),
	}
	for _, p := range globalCandidates {
		addFile("全局指令 ("+filepath.Base(filepath.Dir(p))+"/GEMINI.md)", "global", p)
	}

	scanRuleDir := func(dir, scope string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.IsDir() || (!strings.HasSuffix(e.Name(), ".md") && !strings.HasSuffix(e.Name(), ".txt")) {
				continue
			}
			addFile(strings.TrimSuffix(e.Name(), filepath.Ext(e.Name())), scope, filepath.Join(dir, e.Name()))
		}
	}

	scanRuleDir(filepath.Join(home, ".agents", "rules"), "global")
	for _, agDir := range antigravityHomeCandidatesForHome(home) {
		scanRuleDir(filepath.Join(agDir, "memories"), "memory")
	}
	if workspacePath != "" {
		addFile("项目指令 (GEMINI.md)", "workspace", filepath.Join(workspacePath, "GEMINI.md"))
		scanRuleDir(filepath.Join(workspacePath, ".agents", "rules"), "workspace")
	}

	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func sanitizeFileSlug(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '-' || r == '_' || r == ' ':
			b.WriteByte('-')
		case r > 127:
			b.WriteRune(r)
		}
	}
	return strings.Trim(b.String(), "-")
}
