package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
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
	ConsolidatedPresets    bool   `json:"consolidatedPresets,omitempty"`
	RestartRequired        bool   `json:"restartRequired,omitempty"`
}

func parseAntigravitySemverTuple(ver string) (int, int, int, bool) {
	ver = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(ver), "v"))
	if ver == "" {
		return 0, 0, 0, false
	}
	if idx := strings.IndexAny(ver, "-+"); idx >= 0 {
		ver = ver[:idx]
	}
	parts := strings.Split(ver, ".")
	if len(parts) < 2 {
		return 0, 0, 0, false
	}
	parsePart := func(s string) (int, bool) {
		n := 0
		if s == "" {
			return 0, false
		}
		for i := 0; i < len(s); i++ {
			if s[i] < '0' || s[i] > '9' {
				return 0, false
			}
			n = n*10 + int(s[i]-'0')
		}
		return n, true
	}
	maj, ok1 := parsePart(parts[0])
	min, ok2 := parsePart(parts[1])
	pat := 0
	if len(parts) >= 3 {
		if p, ok := parsePart(parts[2]); ok {
			pat = p
		}
	}
	if !ok1 || !ok2 {
		return 0, 0, 0, false
	}
	return maj, min, pat, true
}

// isAntigravityVersionAtLeast reports whether a version string like "2.39.0" is >= (wantMajor, wantMinor, wantPatch).
func isAntigravityVersionAtLeast(ver string, wantMajor, wantMinor, wantPatch int) bool {
	maj, min, pat, ok := parseAntigravitySemverTuple(ver)
	if !ok {
		return false
	}
	if maj != wantMajor {
		return maj > wantMajor
	}
	if min != wantMinor {
		return min > wantMinor
	}
	return pat >= wantPatch
}

// isCLIVersionAtLeast reports whether raw is an Antigravity CLI 1.x version >= wantMajor.wantMinor.wantPatch
// (e.g. 1.6.0 >= 1.6.0). It intentionally requires major == wantMajor (1) so Desktop/Server LS
// version strings like 2.41.1 (used in legacy hub_*.json or tests) are not misclassified as CLI 1.6+.
func isCLIVersionAtLeast(raw string, wantMajor, wantMinor, wantPatch int) bool {
	maj, min, pat, ok := parseAntigravitySemverTuple(raw)
	if !ok || maj != wantMajor {
		return false
	}
	if min != wantMinor {
		return min > wantMinor
	}
	return pat >= wantPatch
}

// cliUpstreamSupportsSettingsHotReload reports whether the connected Antigravity CLI upstream
// automatically hot-reloads ~/.gemini/antigravity-cli/settings.json in process via
// daemonsettings.(*Provider) (introduced in Antigravity CLI v1.6.0 alongside daemon/cli-server.json).
// Skipping managed process restarts on v1.6.0+ avoids kicking out terminal `agy agentview` /
// `agy --server` sessions attached to the same shared local CLI server.
func (p *Proxy) cliUpstreamSupportsSettingsHotReload() bool {
	if p == nil || p.insp == nil {
		return false
	}
	cur := p.insp.Current()
	if cur == nil || !cur.IsHealthy {
		return false
	}
	if cur.FromCLIServer {
		return true
	}
	return cur.IsCLI && isCLIVersionAtLeast(cur.Version, 1, 6, 0)
}

// isConsolidatedPermissionsUpstream reports whether the connected Antigravity upstream uses
// 2.39.0+ consolidated 3-tier permissions (Request Review / Auto / Turbo, where Default is merged
// into Request Review). Returns false for <= 2.38.0 or offline hosts to preserve full backward compat.
func (p *Proxy) isConsolidatedPermissionsUpstream() bool {
	if p == nil {
		return false
	}
	if known, present := p.hasUpstreamLSRPC("SetDefaultRemotePlugin"); known && present {
		return true
	}
	st, ok := p.compat.get()
	if ok && isAntigravityVersionAtLeast(st.Version, 2, 39, 0) {
		return true
	}
	if p.IsCLIUpstream() {
		if p.cliUpstreamSupportsSettingsHotReload() {
			return true
		}
		if ok && isCLIVersionAtLeast(st.Version, 1, 6, 0) {
			return true
		}
	}
	return false
}

func foldConsolidatedPermissionState(state PermissionState, consolidated bool) PermissionState {
	if !consolidated {
		return state
	}
	state.ConsolidatedPresets = true
	strictLabel := "请求审批 (沙箱)"
	if state.Source == "cli-settings" && !state.EnableTerminalSandbox {
		strictLabel = "严格审批"
	}
	if state.Mode == "default" {
		state.Preset = "strict"
		state.Mode = "strict"
		state.Label = strictLabel
		state.IsUnlocked = false
		state.PermissionPreset = "AGENT_PERMISSION_PRESET_REQUEST_REVIEW"
		if state.Source != "cli-settings" {
			state.EnableTerminalSandbox = true
		}
	} else if state.Mode == "strict" {
		state.Label = strictLabel
	}
	if state.GlobalMode == "default" {
		state.GlobalMode = "strict"
		state.GlobalLabel = strictLabel
	} else if state.GlobalMode == "strict" {
		state.GlobalLabel = strictLabel
	}
	if state.CascadeMode == "default" {
		state.CascadeMode = "strict"
	}
	return state
}

// upstreamCascadePermPresets is a read-only observation cache mirroring Antigravity Desktop's
// ConversationAnnotations.permissionPreset (never an independent source of truth).
var (
	cascadePermMu              sync.RWMutex
	upstreamCascadePermPresets = make(map[string]string)
)

// parseCascadePermissionMode validates per-conversation permission mode values strictly.
// Returns (canonicalMode, isInherit, ok). Unrecognized inputs return ok=false (fail-closed).
func parseCascadePermissionMode(raw string) (string, bool, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "inherit", "global", "unspecified", "agent_permission_preset_unspecified":
		return "", true, true
	case "strict", "request_review", "agent_permission_preset_request_review":
		return "strict", false, true
	case "default", "sandbox", "agent_permission_preset_default":
		return "default", false, true
	case "auto", "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		return "auto", false, true
	case "turbo", "agent_permission_preset_turbo":
		return "turbo", false, true
	default:
		return "", false, false
	}
}

func normalizeCascadePermissionMode(raw string) string {
	mode, _, ok := parseCascadePermissionMode(raw)
	if !ok {
		return ""
	}
	return mode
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

// ObserveUpstreamCascadePermissionPreset mirrors the per-conversation permissionPreset observed from
// Antigravity Desktop's trajectory annotations. Passing "" or UNSPECIFIED clears any stale cache entry.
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

// stripPermissionFieldsFromCascadeConfig removes stale per-turn toolConfig permission/runCommand
// overrides and server-expanded declarativeMixinConfig snapshots from cached or historical
// cascadeConfigs so Antigravity language_server always resolves authoritative permissions from
// ConversationAnnotations.permission_preset -> global settings and re-derives Plan & Execute
// components from the current turn's model + customAgentSpec.
func stripPermissionFieldsFromCascadeConfig(cfgObj interface{}) interface{} {
	cleaned, _ := stripCascadeConfigServerSnapshots(cfgObj)
	return cleaned
}

func stripCascadeConfigServerSnapshots(cfgObj interface{}) (interface{}, bool) {
	cfgMap, ok := cfgObj.(map[string]interface{})
	if !ok || cfgMap == nil {
		return cfgObj, false
	}
	pCfg, ok := cfgMap["plannerConfig"].(map[string]interface{})
	if !ok || pCfg == nil {
		return cfgObj, false
	}
	changed := false
	if _, hasMixin := pCfg["declarativeMixinConfig"]; hasMixin {
		delete(pCfg, "declarativeMixinConfig")
		changed = true
	}
	if toolCfg, ok := pCfg["toolConfig"].(map[string]interface{}); ok && toolCfg != nil {
		if _, exists := toolCfg["permissionConfig"]; exists {
			delete(toolCfg, "permissionConfig")
			changed = true
		}
		if _, exists := toolCfg["runCommand"]; exists {
			delete(toolCfg, "runCommand")
			changed = true
		}
		if len(toolCfg) == 0 && changed {
			delete(pCfg, "toolConfig")
		}
	}
	return cfgObj, changed
}

// cascadeConfigHasPlanExecuteMixin reports whether a historical cascadeConfig carries
// server-expanded Plan & Execute tools/hooks/prompt sections in plannerConfig.declarativeMixinConfig.
func cascadeConfigHasPlanExecuteMixin(cfgObj interface{}) bool {
	cfgMap, ok := cfgObj.(map[string]interface{})
	if !ok || cfgMap == nil {
		return false
	}
	pCfg, ok := cfgMap["plannerConfig"].(map[string]interface{})
	if !ok || pCfg == nil {
		return false
	}
	mixin, ok := pCfg["declarativeMixinConfig"].(map[string]interface{})
	if !ok || mixin == nil {
		return false
	}
	matchList := func(key string, needles ...string) bool {
		rawList, ok := mixin[key].([]interface{})
		if !ok {
			return false
		}
		for _, item := range rawList {
			s, ok := item.(string)
			if !ok {
				continue
			}
			lower := strings.ToLower(strings.TrimSpace(s))
			for _, needle := range needles {
				if lower == needle {
					return true
				}
			}
		}
		return false
	}
	return matchList("tools", "enter_plan_mode", "exit_plan_mode") ||
		matchList("preInvocationHooks", "plan_mode_review") ||
		matchList("preToolHooks", "plan_mode_gate") ||
		matchList("promptSections", "plan_execute_protocol")
}

func stripPermissionFieldsFromCascadeConfigBytes(raw json.RawMessage) json.RawMessage {
	if len(raw) <= 2 {
		return raw
	}
	var cfgObj interface{}
	if err := json.Unmarshal(raw, &cfgObj); err != nil {
		return raw
	}
	cleaned, changed := stripCascadeConfigServerSnapshots(cfgObj)
	if !changed {
		return raw
	}
	encoded, err := json.Marshal(cleaned)
	if err != nil {
		return raw
	}
	return encoded
}

func stripCachedCascadePermissionConfig(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.cascadeConfigsMu.Lock()
	if defaultTrajCache.cascadeConfigs != nil {
		if existingCfg := defaultTrajCache.cascadeConfigs[cascadeID]; len(existingCfg) > 2 {
			defaultTrajCache.cascadeConfigs[cascadeID] = stripPermissionFieldsFromCascadeConfigBytes(existingCfg)
		}
	}
	defaultTrajCache.cascadeConfigsMu.Unlock()
}

func resolveLocalGeminiConfigPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "config", "config.json")
}

func (p *Proxy) resolveCLISettingsPath() string {
	if p != nil {
		if dir := strings.TrimSpace(p.resolveAntigravityHomeDir()); dir != "" {
			return filepath.Join(dir, "settings.json")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".gemini", "antigravity-cli", "settings.json")
}

func cliToolPermissionForMode(mode string) string {
	switch normalizeCascadePermissionMode(mode) {
	case "turbo":
		return "always-proceed"
	case "auto", "default":
		return "proceed-in-sandbox"
	default:
		return "request-review"
	}
}

func classifyCLIToolPermission(raw string, consolidated bool) (preset, mode, label, upPreset, execPolicy, filePolicy string, unlocked, explicit bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "always-proceed", "always_proceed", "turbo":
		return "auto", "turbo", "全自动 (Turbo)", "AGENT_PERMISSION_PRESET_TURBO", "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER", "AGENT_SETTING_POLICY_ALLOW", true, true
	case "proceed-in-sandbox", "proceed_in_sandbox", "auto":
		if consolidated {
			return "auto", "auto", "智能自动 (沙箱)", "AGENT_PERMISSION_PRESET_AUTO", "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO", "AGENT_SETTING_POLICY_ASK", true, true
		}
		return "sandbox", "default", "离席沙箱放行", "AGENT_PERMISSION_PRESET_DEFAULT", "CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX", "AGENT_SETTING_POLICY_ASK", true, true
	case "request-review", "request_review", "strict":
		return "strict", "strict", "严格审批", "AGENT_PERMISSION_PRESET_REQUEST_REVIEW", "CASCADE_COMMANDS_AUTO_EXECUTION_OFF", "AGENT_SETTING_POLICY_ASK", false, true
	default:
		return "", "", "", "", "", "", false, false
	}
}

func readCLISettingsPermissionStateDetailed(settingsPath string, consolidated bool) (PermissionState, bool) {
	state := PermissionState{
		OK:                     true,
		Preset:                 "strict",
		Mode:                   "strict",
		Label:                  "严格审批",
		IsUnlocked:             false,
		PermissionPreset:       "AGENT_PERMISSION_PRESET_REQUEST_REVIEW",
		AutoExecutionPolicy:    "CASCADE_COMMANDS_AUTO_EXECUTION_OFF",
		NonWorkspaceFilePolicy: "AGENT_SETTING_POLICY_ASK",
		EnableTerminalSandbox:  false,
		Source:                 "cli-settings",
	}
	if strings.TrimSpace(settingsPath) == "" {
		return state, false
	}
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			slog.Warn("[Permissions] Failed to read CLI settings.json", "path", settingsPath, "err", err)
		}
		return state, false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return state, false
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(raw, &doc); err != nil {
		slog.Warn("[Permissions] Failed to parse CLI settings.json", "path", settingsPath, "err", err)
		return state, false
	}
	if v, ok := doc["enableTerminalSandbox"].(bool); ok {
		state.EnableTerminalSandbox = v
	}
	rawTP, _ := doc["toolPermission"].(string)
	if preset, mode, label, upPreset, execPol, filePol, unlocked, explicit := classifyCLIToolPermission(rawTP, consolidated); explicit {
		state.Preset = preset
		state.Mode = mode
		state.Label = label
		state.PermissionPreset = upPreset
		state.AutoExecutionPolicy = execPol
		state.NonWorkspaceFilePolicy = filePol
		state.IsUnlocked = unlocked
		return state, true
	}
	return state, false
}

func writeCLIPermissionSettings(settingsPath, mode string, consolidated bool) (PermissionState, bool, error) {
	permissionConfigMu.Lock()
	defer permissionConfigMu.Unlock()

	doc := make(map[string]interface{})
	fileMissing := false
	raw, err := os.ReadFile(settingsPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return PermissionState{}, false, err
		}
		fileMissing = true
	} else if len(strings.TrimSpace(string(raw))) > 0 {
		if uErr := json.Unmarshal(raw, &doc); uErr != nil {
			return PermissionState{}, false, uErr
		}
	}

	wantToolPerm := cliToolPermissionForMode(mode)
	prevToolPerm, _ := doc["toolPermission"].(string)
	changed := fileMissing || !strings.EqualFold(strings.TrimSpace(prevToolPerm), wantToolPerm)
	doc["toolPermission"] = wantToolPerm

	if changed {
		encoded, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return PermissionState{}, false, err
		}
		if err := writeFileAtomicSync(settingsPath, append(encoded, '\n'), 0o600); err != nil {
			return PermissionState{}, false, err
		}
	}

	sandbox := false
	if v, ok := doc["enableTerminalSandbox"].(bool); ok {
		sandbox = v
	}
	preset, resolvedMode, label, upPreset, execPol, filePol, unlocked, _ := classifyCLIToolPermission(wantToolPerm, consolidated)
	return PermissionState{
		OK:                     true,
		Preset:                 preset,
		Mode:                   resolvedMode,
		Label:                  label,
		IsUnlocked:             unlocked,
		PermissionPreset:       upPreset,
		AutoExecutionPolicy:    execPol,
		NonWorkspaceFilePolicy: filePol,
		EnableTerminalSandbox:  sandbox,
		Source:                 "cli-settings",
	}, changed, nil
}

func permissionPresetProfile(preset string) (label, upPreset, execPolicy, filePolicy string, sandbox bool) {
	switch strings.ToLower(strings.TrimSpace(preset)) {
	case "sandbox", "default", "agent_permission_preset_default":
		return "离席沙箱放行", "AGENT_PERMISSION_PRESET_DEFAULT", "CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX", "AGENT_SETTING_POLICY_ASK", true
	case "smart_auto", "auto_sandbox", "agent_permission_preset_auto":
		// Antigravity Auto preset: terminal sandbox stays ON, outside-project reads auto-approved (2.35+), sensitive dirs protected.
		return "智能自动 (沙箱)", "AGENT_PERMISSION_PRESET_AUTO", "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO", "AGENT_SETTING_POLICY_ASK", true
	case "auto", "turbo", "agent_permission_preset_turbo":
		return "全自动 (Turbo)", "AGENT_PERMISSION_PRESET_TURBO", "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER", "AGENT_SETTING_POLICY_ALLOW", false
	default:
		return "严格审批", "AGENT_PERMISSION_PRESET_REQUEST_REVIEW", "CASCADE_COMMANDS_AUTO_EXECUTION_OFF", "AGENT_SETTING_POLICY_ASK", true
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
	if e == "CASCADE_COMMANDS_AUTO_EXECUTION_EAGER" ||
		e == "CASCADE_COMMANDS_AUTO_EXECUTION_TURBO" ||
		f == "AGENT_SETTING_POLICY_ALLOW" ||
		f == "FILE_ACCESS_POLICY_ALLOW" {
		return "auto", "turbo", "全自动 (Turbo)", true
	}
	if e == "CASCADE_COMMANDS_AUTO_EXECUTION_PROCEED_IN_SANDBOX" ||
		e == "CASCADE_COMMANDS_AUTO_EXECUTION_AUTO" {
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

func readLocalPermissionStateDetailed() (PermissionState, bool) {
	state := PermissionState{
		OK:                     true,
		Preset:                 "strict",
		Mode:                   "strict",
		Label:                  "严格审批",
		IsUnlocked:             false,
		PermissionPreset:       "AGENT_PERMISSION_PRESET_REQUEST_REVIEW",
		AutoExecutionPolicy:    "CASCADE_COMMANDS_AUTO_EXECUTION_OFF",
		NonWorkspaceFilePolicy: "AGENT_SETTING_POLICY_ASK",
		EnableTerminalSandbox:  true,
		Source:                 "local",
	}

	cfgPath := resolveLocalGeminiConfigPath()
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return state, false
	}
	var doc map[string]interface{}
	if json.Unmarshal(raw, &doc) != nil {
		return state, false
	}
	us, ok := doc["userSettings"].(map[string]interface{})
	if !ok {
		return state, false
	}
	var rawPreset, rawExec, rawFile string
	explicit := false
	if v, ok := us["permissionPreset"].(string); ok {
		v = strings.TrimSpace(v)
		if v != "" && !strings.EqualFold(v, "AGENT_PERMISSION_PRESET_UNSPECIFIED") {
			rawPreset = v
			state.PermissionPreset = v
			explicit = true
		}
	}
	if v, ok := us["autoExecutionPolicy"].(string); ok {
		v = strings.TrimSpace(v)
		if v != "" {
			rawExec = v
			state.AutoExecutionPolicy = v
			explicit = true
		}
	}
	if v, ok := us["nonWorkspaceFileAccessPolicy"].(string); ok {
		v = strings.TrimSpace(v)
		if v != "" {
			rawFile = v
			state.NonWorkspaceFilePolicy = v
			explicit = true
		}
	}
	if !explicit {
		if v, ok := us["enableTerminalSandbox"].(bool); ok {
			state.EnableTerminalSandbox = v
		}
		return state, false
	}
	state.Preset, state.Mode, state.Label, state.IsUnlocked = classifyPermissionPreset(
		rawPreset,
		rawExec,
		rawFile,
	)
	if rawPreset == "" {
		state.PermissionPreset = upstreamPresetForCanonicalMode(state.Mode)
	}
	if v, ok := us["enableTerminalSandbox"].(bool); ok {
		state.EnableTerminalSandbox = v
	} else if defSandbox, ok := defaultSandboxForUpstreamPreset(state.PermissionPreset); ok {
		state.EnableTerminalSandbox = defSandbox
	}
	return state, true
}

func readLocalPermissionState() PermissionState {
	state, _ := readLocalPermissionStateDetailed()
	return state
}

// mutateLocalGeminiConfig serializes read-modify-write updates to ~/.gemini/config/config.json
// behind permissionConfigMu and persists changes atomically with 0600 permissions.
func mutateLocalGeminiConfig(createIfMissing bool, mutate func(doc map[string]interface{}) (changed bool, err error)) error {
	permissionConfigMu.Lock()
	defer permissionConfigMu.Unlock()

	cfgPath := resolveLocalGeminiConfigPath()
	doc := make(map[string]interface{})
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		if !os.IsNotExist(err) || !createIfMissing {
			return err
		}
	} else if len(strings.TrimSpace(string(raw))) > 0 {
		if uErr := json.Unmarshal(raw, &doc); uErr != nil {
			return uErr
		}
	}

	changed, err := mutate(doc)
	if err != nil || !changed {
		return err
	}

	encoded, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomicSync(cfgPath, append(encoded, '\n'), 0o600)
}

func isTurboOrAutoRunMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "turbo", "auto", "smart_auto", "auto_sandbox",
		"agent_permission_preset_turbo", "agent_permission_preset_auto":
		return true
	default:
		return false
	}
}

func writeLocalPermissionPreset(preset string) (PermissionState, error) {
	label, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(preset)
	err := mutateLocalGeminiConfig(true, func(doc map[string]interface{}) (bool, error) {
		us, _ := doc["userSettings"].(map[string]interface{})
		if us == nil {
			us = make(map[string]interface{})
		}
		us["permissionPreset"] = upPreset
		us["autoExecutionPolicy"] = execPolicy
		us["nonWorkspaceFileAccessPolicy"] = filePolicy
		us["enableTerminalSandbox"] = sandbox
		doc["userSettings"] = us
		return true, nil
	})
	if err != nil {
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

// resolveGlobalPermissionState resolves the local machine's authoritative global permission mode.
// Multigravity manages local permissions ("This computer" on Desktop, settings.json on agy CLI)
// and intentionally does NOT read or mutate cloud/remote permission settings via GetPermissionSettings.
func (p *Proxy) resolveGlobalPermissionState(_ context.Context) PermissionState {
	consolidated := p.isConsolidatedPermissionsUpstream()
	if p != nil && p.IsCLIUpstream() {
		state, _ := readCLISettingsPermissionStateDetailed(p.resolveCLISettingsPath(), consolidated)
		state.GlobalMode = state.Mode
		state.GlobalLabel = state.Label
		return foldConsolidatedPermissionState(state, consolidated)
	}
	state := readLocalPermissionState()
	state.GlobalMode = state.Mode
	state.GlobalLabel = state.Label
	return foldConsolidatedPermissionState(state, consolidated)
}

// resolveDesktopCascadePermissionMode reads the authoritative per-conversation permission_preset
// directly from Antigravity Desktop (upstream trajectory summary annotations first, disk .pbtxt fallback).
// Returns "" when the conversation inherits the global default.
func (p *Proxy) resolveDesktopCascadePermissionMode(ctx context.Context, cascadeID string) string {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return ""
	}
	if port, token := p.ActiveUpstream(); port > 0 {
		listCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
		snap, err := p.fetchAllTrajectoriesRaw(listCtx, port, token)
		cancel()
		if err == nil && len(snap) > 2 {
			var parsed struct {
				TrajectorySummaries map[string]struct {
					Annotations *struct {
						PermissionPreset string `json:"permissionPreset"`
					} `json:"annotations"`
				} `json:"trajectorySummaries"`
			}
			if json.Unmarshal(snap, &parsed) == nil && parsed.TrajectorySummaries != nil {
				if summary, found := parsed.TrajectorySummaries[cascadeID]; found {
					raw := ""
					if summary.Annotations != nil {
						raw = strings.TrimSpace(summary.Annotations.PermissionPreset)
					}
					ObserveUpstreamCascadePermissionPreset(cascadeID, raw)
					return normalizeCascadePermissionMode(raw)
				}
			}
		}
	}
	diskPreset := readAnnotationPermissionPresetInDir(p.resolveAntigravityHomeDir(), cascadeID)
	ObserveUpstreamCascadePermissionPreset(cascadeID, diskPreset)
	return normalizeCascadePermissionMode(diskPreset)
}

func (p *Proxy) buildCascadePermissionResponse(ctx context.Context, cascadeID string) PermissionState {
	globalState := p.resolveGlobalPermissionState(ctx)
	overrideMode := p.resolveDesktopCascadePermissionMode(ctx, cascadeID)
	if overrideMode != "" {
		eff := buildPermissionStateFromMode(overrideMode, "desktop")
		eff.GlobalMode = globalState.Mode
		eff.GlobalLabel = globalState.Label
		eff.CascadeID = cascadeID
		eff.CascadeMode = overrideMode
		eff.IsCascadeOverride = true
		return foldConsolidatedPermissionState(eff, globalState.ConsolidatedPresets)
	}
	globalState.CascadeID = cascadeID
	globalState.CascadeMode = ""
	globalState.IsCascadeOverride = false
	return globalState
}

func isConversationScopedPermissionsDisabledError(rawBody []byte, detail string) bool {
	combined := strings.ToLower(string(rawBody) + " " + detail)
	return strings.Contains(combined, "conversation-scoped permissions are not enabled") ||
		strings.Contains(combined, "does not own a conversation preset")
}

// HandleCascadePermissions gets or updates a single conversation's permission_preset directly in
// Antigravity Desktop (ConversationAnnotations.permissionPreset). This is intentionally a dedicated
// route separate from /gateway/permissions so older gateways return 404 instead of mutating global settings,
// and multi-node Hubs route strictly to the owning node by cascadeId.
func (p *Proxy) HandleCascadePermissions(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	if r.Method == http.MethodGet {
		cid := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if cid == "" || !cascadeIDRe.MatchString(cid) {
			writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
			return
		}
		writeJSONStatus(w, http.StatusOK, p.buildCascadePermissionResponse(r.Context(), cid))
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		CascadeID string `json:"cascadeId"`
		Mode      string `json:"mode"`
		Preset    string `json:"preset"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}

	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}

	rawTarget := strings.TrimSpace(req.Mode)
	if rawTarget == "" {
		rawTarget = strings.TrimSpace(req.Preset)
	}
	normMode, isInherit, ok := parseCascadePermissionMode(rawTarget)
	if !ok {
		writeRPCError(w, http.StatusBadRequest, i18n.Sprintf20For(
			uiLang,
			"无效的权限模式: %s",
			"無效的權限模式: %s",
			"Invalid permission mode: %s",
			"無効な権限モード: %s",
			"Geçersiz izin modu: %s",
			"Chế độ quyền không hợp lệ: %s",
			"유효하지 않은 권한 모드: %s",
			"Modo de permissão inválido: %s",
			"Недопустимый режим разрешений: %s",
			"Modo de permisos no válido: %s",
			"Ungültiger Berechtigungsmodus: %s",
			"Mode d'autorisation invalide : %s",
			"Mode izin tidak valid: %s",
			"โหมดสิทธิ์ไม่ถูกต้อง: %s",
			"Modalità permessi non valida: %s",
			"Nieprawidłowy tryb uprawnień: %s",
			"وضع أذونات غير صالح: %s",
			"Неприпустимий режим дозволів: %s",
			"מצב הרשאות לא תקין: %s",
			"Mod kebenaran tidak sah: %s",
			rawTarget,
		))
		return
	}

	if !isInherit && config.GetDisableTurbo() && isTurboOrAutoRunMode(normMode) {
		writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
		return
	}

	port, _ := p.ActiveUpstream()
	if port <= 0 {
		writeRPCError(w, http.StatusServiceUnavailable, i18n.T20For(
			uiLang,
			"电脑端 Antigravity 未连接，无法同步单会话权限",
			"電腦端 Antigravity 未連線，無法同步單對話權限",
			"Desktop Antigravity is offline; cannot sync per-conversation permissions",
			"デスクトップの Antigravity が未接続のため、会話ごとの権限を同期できません",
			"Masaüstü Antigravity çevrimdışı; sohbet başına izinler senkronize edilemiyor",
			"Antigravity trên máy tính đang ngoại tuyến; không thể đồng bộ quyền theo cuộc trò chuyện",
			"데스크톱 Antigravity가 오프라인이어서 대화별 권한을 동기화할 수 없습니다",
			"Antigravity desktop offline; não é possível sincronizar permissões por conversa",
			"Настольный Antigravity не в сети; невозможно синхронизировать разрешения для отдельного чата",
			"Antigravity de escritorio está sin conexión; no se pueden sincronizar los permisos por conversación",
			"Desktop-Antigravity ist offline; Berechtigungen pro Unterhaltung können nicht synchronisiert werden",
			"Antigravity Desktop est hors ligne ; impossible de synchroniser les autorisations par conversation",
			"Antigravity Desktop sedang offline; tidak dapat menyinkronkan izin per percakapan",
			"Antigravity บนเดสก์ท็อปออฟไลน์อยู่ ไม่สามารถซิงค์สิทธิ์รายบทสนทนาได้",
			"Antigravity Desktop è offline; impossibile sincronizzare i permessi per singola conversazione",
			"Antigravity Desktop jest offline; nie można zsynchronizować uprawnień dla rozmowy",
			"تطبيق سطح المكتب Antigravity غير متصل؛ تعذّرت مزامنة أذونات المحادثة", "Настільний Antigravity не в мережі; неможливо синхронізувати дозволи розмови", "Antigravity במחשב אינו מקוון; לא ניתן לסנכרן הרשאות לפי שיחה", "Antigravity Desktop berada di luar talian; tidak dapat menyegerakkan kebenaran setiap perbualan",
		))
		return
	}

	consolidated := p.isConsolidatedPermissionsUpstream()
	if consolidated && !isInherit && normMode == "default" {
		normMode = "strict"
	}

	// Enforce enterprise AdminControls (lock / ceiling) on per-conversation overrides too,
	// matching HandlePermissions while leaving personal/non-enterprise accounts unaffected.
	if admin := p.fetchAdminControls(r.Context()); admin.Applicable {
		if admin.PermissionPresetLocked {
			writeRPCError(w, http.StatusForbidden, "permission preset is locked by organization administrator")
			return
		}
		if !isInherit {
			if maxRank := permissionPresetRank(admin.MaxPermissionPreset); maxRank >= 0 {
				if reqRank := permissionPresetRank(normMode); reqRank > maxRank {
					writeRPCError(w, http.StatusForbidden, fmt.Sprintf("permission preset %q exceeds organization maximum (%s)", normMode, admin.MaxPermissionPreset))
					return
				}
			}
		}
	}

	upPreset := upstreamPresetForCanonicalMode(normMode)
	if isInherit {
		upPreset = "AGENT_PERMISSION_PRESET_UNSPECIFIED"
	}

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	rawBody, status, rpcErr := p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
		"cascadeIds":       []string{cid},
		"mergeAnnotations": true,
		"annotations": map[string]interface{}{
			"permissionPreset": upPreset,
		},
	})
	cancel()

	if rpcErr != nil {
		slog.Warn("[Permissions] Upstream UpdateConversationAnnotations RPC failed",
			"cascadeId", shortCascadeID(cid), "mode", normMode, "isCLI", p.IsCLIUpstream(), "err", rpcErr)
		writeRPCError(w, http.StatusBadGateway, fmt.Sprintf("upstream UpdateConversationAnnotations failed: %v", rpcErr))
		return
	}
	if status >= 400 {
		detail := extractConnectErrorMessage(rawBody, fmt.Sprintf("upstream returned HTTP %d", status))
		if rDetail := []rune(detail); len(rDetail) > 240 {
			detail = string(rDetail[:240])
		}
		slog.Warn("[Permissions] Upstream UpdateConversationAnnotations rejected",
			"cascadeId", shortCascadeID(cid), "mode", normMode, "isCLI", p.IsCLIUpstream(), "status", status, "detail", detail)
		if isConversationScopedPermissionsDisabledError(rawBody, detail) {
			writeRPCError(w, http.StatusNotImplemented, i18n.T20For(
				uiLang,
				"当前 Antigravity 后端未启用单会话权限，请在全局设置中切换权限模式",
				"目前 Antigravity 後端未啟用單對話權限，請在全域設定中切換權限模式",
				"Per-conversation permissions are not enabled on this Antigravity backend; change the global permission mode in Settings instead",
				"この Antigravity バックエンドでは会話ごとの権限が有効になっていません。設定からグローバル権限モードを切り替えてください",
				"Bu Antigravity arka ucunda sohbet başına izinler etkin değil; bunun yerine Ayarlar'dan genel izin modunu değiştirin",
				"Backend Antigravity này chưa bật quyền theo từng cuộc trò chuyện; hãy đổi chế độ quyền chung trong Cài đặt",
				"이 Antigravity 백엔드에서는 대화별 권한이 활성화되어 있지 않습니다. 설정에서 전역 권한 모드를 변경하세요",
				"As permissões por conversa não estão habilitadas neste backend do Antigravity; altere o modo de permissão global em Configurações",
				"Разрешения для отдельных чатов не включены в этом бэкенде Antigravity; измените глобальный режим разрешений в настройках",
				"Los permisos por conversación no están habilitados en este backend de Antigravity; cambia el modo de permisos global en Ajustes",
				"Berechtigungen pro Unterhaltung sind auf diesem Antigravity-Backend nicht aktiviert; ändere stattdessen den globalen Berechtigungsmodus in den Einstellungen",
				"Les autorisations par conversation ne sont pas activées sur ce backend Antigravity ; modifiez le mode d'autorisation global dans les paramètres",
				"Izin per percakapan tidak diaktifkan pada backend Antigravity ini; ubah mode izin global di Pengaturan",
				"แบ็กเอนด์ Antigravity นี้ไม่ได้เปิดใช้งานสิทธิ์รายบทสนทนา โปรดเปลี่ยนโหมดสิทธิ์ส่วนกลางในการตั้งค่าแทน",
				"I permessi per singola conversazione non sono abilitati su questo backend Antigravity; modifica la modalità permessi globale nelle Impostazioni",
				"Uprawnienia dla pojedynczej rozmowy nie są włączone w tym backendzie Antigravity; zmień globalny tryb uprawnień w Ustawieniach",
				"الأذونات الخاصة بكل محادثة غير مفعّلة في خادم Antigravity هذا؛ غيّر وضع الأذونات العام من الإعدادات",
				"Дозволи для окремих розмов не ввімкнено на цьому бекенді Antigravity; змініть глобальний режим дозволів у налаштуваннях",
				"הרשאות לפי שיחה אינן מופעלות בשרת Antigravity זה; שנה את מצב ההרשאות הכללי בהגדרות",
				"Kebenaran setiap perbualan tidak didayakan pada bahagian belakang Antigravity ini; tukar mod kebenaran global dalam Tetapan",
			))
			return
		}
		writeRPCError(w, status, detail)
		return
	}

	// Mirror into Desktop's .pbtxt annotation file & clear stale cached toolConfigs.
	writeAnnotationPermissionPresetInDir(p.resolveAnnotationWriteDirForCascade(cid), cid, upPreset)
	ObserveUpstreamCascadePermissionPreset(cid, upPreset)
	stripCachedCascadePermissionConfig(cid)
	ClearTrajectoryCache(cid)
	p.invalidateAllTrajectories()
	p.SuppressDesktopFocus(AntiReflectionDuration)
	if isInherit {
		p.SyncGuestSharePermissionForCascade(r.Context(), cid, "")
	} else {
		p.SyncGuestSharePermissionForCascade(r.Context(), cid, normMode)
	}
	p.notifyStreamTouch(cid)

	globalState := p.resolveGlobalPermissionState(r.Context())
	if isInherit || normMode == "" {
		globalState.CascadeID = cid
		globalState.CascadeMode = ""
		globalState.IsCascadeOverride = false
		writeJSONStatus(w, http.StatusOK, globalState)
		return
	}

	eff := buildPermissionStateFromMode(normMode, "desktop")
	eff.GlobalMode = globalState.Mode
	eff.GlobalLabel = globalState.Label
	eff.CascadeID = cid
	eff.CascadeMode = normMode
	eff.IsCascadeOverride = true
	writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(eff, consolidated))
}

// HandlePermissions gets or updates Antigravity's global default permission settings.
// Per-conversation overrides are served exclusively via /gateway/cascade/permissions.
func (p *Proxy) HandlePermissions(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		globalState := p.resolveGlobalPermissionState(r.Context())
		if qCascadeID := strings.TrimSpace(r.URL.Query().Get("cascadeId")); qCascadeID != "" && cascadeIDRe.MatchString(qCascadeID) {
			writeJSONStatus(w, http.StatusOK, p.buildCascadePermissionResponse(r.Context(), qCascadeID))
			return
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

	if strings.TrimSpace(req.CascadeID) != "" {
		writeRPCError(w, http.StatusBadRequest, "per-conversation permissions must use /gateway/cascade/permissions")
		return
	}

	consolidated := p.isConsolidatedPermissionsUpstream()
	target := strings.TrimSpace(req.Preset)
	if m := strings.ToLower(strings.TrimSpace(req.Mode)); m != "" {
		switch m {
		case "auto":
			target = "agent_permission_preset_auto"
		case "turbo":
			target = "agent_permission_preset_turbo"
		case "default", "sandbox":
			if consolidated {
				target = "agent_permission_preset_request_review"
			} else {
				target = "agent_permission_preset_default"
			}
		case "strict", "request_review":
			target = "agent_permission_preset_request_review"
		default:
			target = m
		}
	} else if consolidated {
		switch strings.ToLower(target) {
		case "default", "sandbox", "agent_permission_preset_default":
			target = "agent_permission_preset_request_review"
		}
	}
	_, upPreset, execPolicy, filePolicy, _ := permissionPresetProfile(target)
	_, resolvedMode, _, _ := classifyPermissionPreset(upPreset, execPolicy, filePolicy)

	if config.GetDisableTurbo() && isTurboOrAutoRunMode(resolvedMode) {
		writeJSONError(w, "turbo mode disabled by host policy", http.StatusForbidden)
		return
	}

	// Antigravity 2.37.0 parity: check enterprise admin controls BEFORE mutating upstream or local
	// config so org-blocked permission escalations never persist.
	if port, _ := p.ActiveUpstream(); port > 0 {
		admin := p.fetchAdminControls(r.Context())
		if admin.Applicable {
			if admin.PermissionPresetLocked {
				writeRPCError(w, http.StatusForbidden, "permission preset is locked by organization administrator")
				return
			}
			if maxRank := permissionPresetRank(admin.MaxPermissionPreset); maxRank >= 0 {
				if reqRank := permissionPresetRank(resolvedMode); reqRank > maxRank {
					writeRPCError(w, http.StatusForbidden, fmt.Sprintf("permission preset %q exceeds organization maximum (%s)", resolvedMode, admin.MaxPermissionPreset))
					return
				}
			}
		}

		// Antigravity CLI (`agy remote-control serve`) reads its baseline toolPermission from
		// <cliDataDir>/settings.json rather than Desktop's config.json or cloud UpdatePermissionSettings.
		if p.IsCLIUpstream() {
			p.noteUserPermissionMutation()
			settingsPath := p.resolveCLISettingsPath()
			state, changed, err := writeCLIPermissionSettings(settingsPath, resolvedMode, consolidated)
			if err != nil {
				slog.Warn("[Permissions] Failed to write CLI settings.json", "path", settingsPath, "mode", resolvedMode, "err", err)
				writeRPCError(w, http.StatusInternalServerError, err.Error())
				return
			}
			if changed {
				if p.cliUpstreamSupportsSettingsHotReload() {
					slog.Info("[Permissions] Updated CLI settings.json (hot-reloaded by agy 1.6.0+ daemonsettings; skipping restart to keep attached sessions intact)",
						"path", settingsPath, "mode", resolvedMode, "toolPermission", cliToolPermissionForMode(resolvedMode))
				} else {
					reloaded, deferredActive := p.tryReloadManagedCLI(r.Context())
					if reloaded {
						slog.Info("[Permissions] Updated CLI settings.json and scheduled managed agy reload",
							"path", settingsPath, "mode", resolvedMode, "toolPermission", cliToolPermissionForMode(resolvedMode))
					} else if deferredActive {
						state.RestartRequired = true
						slog.Warn("[Permissions] Updated CLI settings.json; deferred managed agy reload while tasks are running",
							"path", settingsPath, "mode", resolvedMode, "toolPermission", cliToolPermissionForMode(resolvedMode))
					} else {
						state.RestartRequired = true
						slog.Info("[Permissions] Updated CLI settings.json; restart external agy daemon to apply new toolPermission",
							"path", settingsPath, "mode", resolvedMode, "toolPermission", cliToolPermissionForMode(resolvedMode))
					}
				}
			}
			state.GlobalMode = state.Mode
			state.GlobalLabel = state.Label
			writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(state, consolidated))
			return
		}

		// Antigravity Desktop ("This computer"): push directly via JetboxWriteState
		// (userConfig.userSettings) so language_server atomically updates ~/.gemini/config/config.json
		// and broadcasts live to Desktop Settings via JetboxSubscribeToState without touching cloud permissions.
		upstreamOK, rejectStatus, rejectMsg := p.pushGlobalPermissionPresetUpstream(r.Context(), target)
		if rejectStatus > 0 {
			writeRPCError(w, rejectStatus, rejectMsg)
			return
		}

		p.noteUserPermissionMutation()

		// When upstream JetboxWriteState succeeds, language_server itself atomically
		// persists the canonical UserSettings schema (including V2 migration metadata) to
		// ~/.gemini/config/config.json. Do NOT double-write config.json on top of it, which
		// can race with language_server or drift from upstream's proto schema across restarts.
		if upstreamOK {
			state := buildPermissionStateFromMode(resolvedMode, "upstream")
			state.GlobalMode = state.Mode
			state.GlobalLabel = state.Label
			writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(state, consolidated))
			return
		}

		state, err := writeLocalPermissionPreset(target)
		if err != nil {
			slog.Warn("[Permissions] Local config.json fallback write failed", "mode", resolvedMode, "err", err)
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		state.GlobalMode = state.Mode
		state.GlobalLabel = state.Label
		writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(state, consolidated))
		return
	}

	p.noteUserPermissionMutation()
	if p != nil && p.IsCLIUpstream() {
		settingsPath := p.resolveCLISettingsPath()
		state, _, err := writeCLIPermissionSettings(settingsPath, resolvedMode, consolidated)
		if err != nil {
			slog.Warn("[Permissions] Offline CLI settings.json write failed", "path", settingsPath, "mode", resolvedMode, "err", err)
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		state.GlobalMode = state.Mode
		state.GlobalLabel = state.Label
		writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(state, consolidated))
		return
	}
	state, err := writeLocalPermissionPreset(target)
	if err != nil {
		slog.Warn("[Permissions] Offline config.json write failed", "mode", resolvedMode, "err", err)
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}
	state.GlobalMode = state.Mode
	state.GlobalLabel = state.Label
	writeJSONStatus(w, http.StatusOK, foldConsolidatedPermissionState(state, consolidated))
}

// permissionRestoreVerifyDelays controls the sequential post-switch re-verification sleeps
// (firing at +3s and +8s after FinalizeAccountSwitch) to catch asynchronous permission resets
// from Antigravity postAuthInit or Cockpit Tools launch preference injection. Overridden in tests.
var permissionRestoreVerifyDelays = []time.Duration{
	3 * time.Second,
	5 * time.Second,
}

func (p *Proxy) currentPermissionMutationGen() uint64 {
	if p == nil {
		return 0
	}
	p.permSwitchMu.Lock()
	gen := p.permMutationGen
	p.permSwitchMu.Unlock()
	return gen
}

func (p *Proxy) noteUserPermissionMutation() {
	if p == nil {
		return
	}
	p.permSwitchMu.Lock()
	p.permMutationGen++
	cancel := p.permSwitchVerifyCancel
	p.permSwitchVerifyCancel = nil
	p.permSwitchMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (p *Proxy) cancelPendingPermissionRestore() {
	if p == nil {
		return
	}
	p.permSwitchMu.Lock()
	p.permSwitchVerifySeq++
	cancel := p.permSwitchVerifyCancel
	p.permSwitchVerifyCancel = nil
	p.permSwitchMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// pushGlobalPermissionPresetUpstream pushes the local ("This computer") global permission preset
// to the active Antigravity Desktop language_server via JetboxWriteState (userConfig.userSettings),
// so Desktop Settings updates live via JetboxSubscribeToState and persists ~/.gemini/config/config.json
// without touching cloud/remote permission settings (UpdatePermissionSettings).
// Returns (upstreamOK, rejectHTTPStatus, rejectMessage). When rejectHTTPStatus > 0, upstream
// explicitly refused the change by policy and callers must not persist or retry.
func (p *Proxy) pushGlobalPermissionPresetUpstream(ctx context.Context, target string) (bool, int, string) {
	if p == nil {
		return false, 0, ""
	}
	_, upPreset, execPolicy, filePolicy, sandbox := permissionPresetProfile(target)

	rpcCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	upBody, status, rpcErr := p.callUpstreamRPC(rpcCtx, "JetboxWriteState", map[string]interface{}{
		"userConfig": map[string]interface{}{
			"userSettings": map[string]interface{}{
				"permissionPreset":             upPreset,
				"autoExecutionPolicy":          execPolicy,
				"nonWorkspaceFileAccessPolicy": filePolicy,
				"enableTerminalSandbox":        sandbox,
			},
		},
	})
	cancel()
	if rpcErr == nil && status >= 200 && status < 300 {
		return true, 0, ""
	}
	detail := extractConnectErrorMessage(upBody, "")
	if rpcErr == nil && (status == http.StatusForbidden || status == http.StatusUnauthorized) {
		slog.Warn("[Permissions] Upstream JetboxWriteState rejected by policy",
			"preset", upPreset, "status", status, "detail", detail)
		return false, status, firstNonEmpty(detail, "permission change blocked by policy")
	}
	slog.Warn("[Permissions] Upstream JetboxWriteState failed; falling back to local config.json",
		"preset", upPreset, "status", status, "err", rpcErr, "detail", detail)
	return false, 0, ""
}

// CaptureGlobalPermissionForSwitch snapshots the currently active local global permission mode
// ("strict" | "default" | "auto" | "turbo") immediately before a gateway-initiated account switch.
// Returns "" if the active local config holds no explicit permission setting.
func (p *Proxy) CaptureGlobalPermissionForSwitch(_ context.Context) string {
	if p == nil {
		return ""
	}
	if p.IsCLIUpstream() {
		cliState, explicit := readCLISettingsPermissionStateDetailed(p.resolveCLISettingsPath(), p.isConsolidatedPermissionsUpstream())
		if explicit {
			return normalizeCascadePermissionMode(cliState.Mode)
		}
		return ""
	}
	localState, explicit := readLocalPermissionStateDetailed()
	if explicit {
		return normalizeCascadePermissionMode(localState.Mode)
	}
	return ""
}

// resolveEffectiveRestorePermissionMode enforces host MGY_DISABLE_TURBO policy and the newly
// signed-in account's enterprise AdminControls (lock / ceiling) before restoring a permission preset.
func (p *Proxy) resolveEffectiveRestorePermissionMode(ctx context.Context, wantedMode string) (effectiveMode string, clamped bool, skipReason string) {
	wanted := normalizeCascadePermissionMode(wantedMode)
	if wanted == "" {
		return "", false, "empty"
	}
	if config.GetDisableTurbo() && isTurboOrAutoRunMode(wanted) {
		return "", false, "disabled_by_host_policy"
	}

	effective := wanted
	admin := p.fetchAdminControls(ctx)
	if admin.Applicable {
		if admin.PermissionPresetLocked {
			return "", false, "locked_by_admin"
		}
		if maxRank := permissionPresetRank(admin.MaxPermissionPreset); maxRank >= 0 {
			if reqRank := permissionPresetRank(effective); reqRank > maxRank {
				maxMode := normalizeCascadePermissionMode(admin.MaxPermissionPreset)
				if maxMode == "" {
					return "", false, "exceeds_admin_max"
				}
				effective = maxMode
				clamped = true
			}
		}
	}

	if config.GetDisableTurbo() && isTurboOrAutoRunMode(effective) {
		return "", false, "disabled_by_host_policy"
	}
	return effective, clamped, ""
}

// restoreGlobalPermissionAfterSwitch ensures the newly restarted language_server retains wantedMode
// (subject to host DisableTurbo and new-account AdminControls). Returns true if delayed post-switch
// verification should also be scheduled.
func (p *Proxy) restoreGlobalPermissionAfterSwitch(ctx context.Context, wantedMode string, epoch, startGen uint64, reason string) bool {
	if p == nil {
		return false
	}
	wanted := normalizeCascadePermissionMode(wantedMode)
	if wanted == "" {
		return false
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if config.GetDisableTurbo() && isTurboOrAutoRunMode(wanted) {
		slog.Info("[Proxy] Skipping global permission restore after switch (blocked by MGY_DISABLE_TURBO)",
			"reason", reason, "wanted", wanted)
		return false
	}
	if cockpit.CurrentAccountEpoch() != epoch || p.currentPermissionMutationGen() != startGen {
		return false
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		// Upstream language_server may still be booting; defer verification to delayed pass.
		return true
	}

	effectiveMode, clamped, skipReason := p.resolveEffectiveRestorePermissionMode(ctx, wanted)
	if skipReason != "" {
		slog.Info("[Proxy] Skipping global permission restore after switch",
			"reason", reason, "wanted", wanted, "skip", skipReason)
		return false
	}

	cur := p.resolveGlobalPermissionState(ctx)
	if cockpit.CurrentAccountEpoch() != epoch || p.currentPermissionMutationGen() != startGen {
		return false
	}

	if p.IsCLIUpstream() {
		if _, changed, err := writeCLIPermissionSettings(p.resolveCLISettingsPath(), effectiveMode, p.isConsolidatedPermissionsUpstream()); err != nil {
			slog.Warn("[Proxy] Failed to restore CLI permission preset after account switch",
				"reason", reason, "wanted", effectiveMode, "err", err)
		} else if changed {
			slog.Info("[Proxy] Restored CLI global permission preset after account switch",
				"reason", reason, "from", cur.Mode, "to", effectiveMode, "clamped", clamped)
		}
		return true
	}

	// Always push on the immediate pass so a newly booted language_server's in-memory UserConfigStore
	// is synchronized even if stale pre-switch config.json on disk still reflects the old value.
	upstreamOK, rejectStatus, rejectMsg := p.pushGlobalPermissionPresetUpstream(ctx, upstreamPresetForCanonicalMode(effectiveMode))
	if rejectStatus > 0 {
		slog.Info("[Proxy] Upstream policy rejected global permission restore after switch",
			"reason", reason, "wanted", wanted, "effective", effectiveMode, "status", rejectStatus, "detail", rejectMsg)
		return false
	}
	if upstreamOK {
		slog.Info("[Proxy] Restored global permission preset after account switch",
			"reason", reason, "from", cur.Mode, "to", effectiveMode, "clamped", clamped)
	} else {
		slog.Warn("[Proxy] Initial global permission restore after switch did not confirm; will retry in delayed check",
			"reason", reason, "wanted", effectiveMode)
	}
	return true
}

func (p *Proxy) schedulePermissionRestoreVerification(wantedMode string, epoch, startGen uint64, reason string) {
	if p == nil || len(permissionRestoreVerifyDelays) == 0 {
		return
	}
	delays := append([]time.Duration(nil), permissionRestoreVerifyDelays...)

	p.permSwitchMu.Lock()
	if p.permSwitchVerifyCancel != nil {
		p.permSwitchVerifyCancel()
	}
	p.permSwitchVerifySeq++
	mySeq := p.permSwitchVerifySeq
	vctx, cancel := context.WithCancel(context.Background())
	p.permSwitchVerifyCancel = cancel
	p.permSwitchMu.Unlock()

	safeGo("permissions.delayedRestoreVerify", func() {
		defer func() {
			cancel()
			p.permSwitchMu.Lock()
			if p.permSwitchVerifySeq == mySeq {
				p.permSwitchVerifyCancel = nil
			}
			p.permSwitchMu.Unlock()
		}()

		var elapsed time.Duration
		for _, wait := range delays {
			if wait > 0 {
				timer := time.NewTimer(wait)
				select {
				case <-vctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
				elapsed += wait
			}

			if vctx.Err() != nil || cockpit.CurrentAccountEpoch() != epoch || p.currentPermissionMutationGen() != startGen {
				return
			}
			if port, _ := p.ActiveUpstream(); port <= 0 {
				continue
			}

			// Re-fetch AdminControls on delayed checks in case org policy arrived asynchronously
			// after language_server startup.
			invalidateAdminControlsCache(p)
			effectiveMode, clamped, skipReason := p.resolveEffectiveRestorePermissionMode(vctx, wantedMode)
			if skipReason != "" {
				slog.Info("[Proxy] Stopped delayed permission verification after switch",
					"reason", reason, "elapsed", elapsed, "wanted", wantedMode, "skip", skipReason)
				return
			}

			if p.IsCLIUpstream() {
				cliCur, explicit := readCLISettingsPermissionStateDetailed(p.resolveCLISettingsPath(), p.isConsolidatedPermissionsUpstream())
				if explicit && normalizeCascadePermissionMode(cliCur.Mode) == effectiveMode {
					continue
				}
				if vctx.Err() != nil || cockpit.CurrentAccountEpoch() != epoch || p.currentPermissionMutationGen() != startGen {
					return
				}
				if _, changed, err := writeCLIPermissionSettings(p.resolveCLISettingsPath(), effectiveMode, p.isConsolidatedPermissionsUpstream()); err == nil && changed {
					slog.Info("[Proxy] Re-applied CLI global permission preset after account switch",
						"reason", reason, "elapsed", elapsed, "from", cliCur.Mode, "to", effectiveMode, "clamped", clamped)
				}
				continue
			}

			cur, explicit := readLocalPermissionStateDetailed()
			if explicit && normalizeCascadePermissionMode(cur.Mode) == effectiveMode {
				continue
			}
			if vctx.Err() != nil || cockpit.CurrentAccountEpoch() != epoch || p.currentPermissionMutationGen() != startGen {
				return
			}

			upstreamOK, rejectStatus, rejectMsg := p.pushGlobalPermissionPresetUpstream(vctx, upstreamPresetForCanonicalMode(effectiveMode))
			if rejectStatus > 0 {
				slog.Info("[Proxy] Delayed permission restore rejected by upstream policy",
					"reason", reason, "elapsed", elapsed, "effective", effectiveMode, "status", rejectStatus, "detail", rejectMsg)
				return
			}
			if upstreamOK {
				slog.Info("[Proxy] Re-applied global permission preset after account switch",
					"reason", reason, "elapsed", elapsed, "from", cur.Mode, "to", effectiveMode, "clamped", clamped)
			}
		}
	})
}

// MemoryEntry represents a unified rule, GEMINI.md instruction, or cascade memory item.
type MemoryEntry struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Scope       string `json:"scope"` // "global", "workspace", "memory"
	Path        string `json:"path"`
	Content     string `json:"content"`
	Editable    bool   `json:"editable"`
	Source      string `json:"source,omitempty"`      // "" (local/rule) or "native" (Antigravity 2.40+ NativeMemory)
	NativeScope string `json:"nativeScope,omitempty"` // e.g. "global"
	NativePath  string `json:"nativePath,omitempty"`  // "preferences.md" or "topics/<slug>.md"
	Etag        string `json:"etag,omitempty"`
	Description string `json:"description,omitempty"`
	MemoryType  string `json:"memoryType,omitempty"`
}

func allowedMemoryRoots(workspacePath string) []string {
	home, _ := os.UserHomeDir()
	return allowedMemoryRootsWithCandidates(home, workspacePath, antigravityHomeCandidatesForHome(home))
}

func (p *Proxy) allowedMemoryRootsForHome(home, workspacePath string) []string {
	return allowedMemoryRootsWithCandidates(home, workspacePath, p.antigravityHomeCandidatesForHome(home))
}

func allowedMemoryRootsWithCandidates(home, workspacePath string, agDirs []string) []string {
	roots := []string{
		filepath.Join(home, ".gemini", "GEMINI.md"),
		filepath.Join(home, ".gemini", "config", "GEMINI.md"),
		filepath.Join(home, ".agents", "rules"),
	}
	for _, agDir := range agDirs {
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
	cleanTarget, ok := evalSymlinksExistingPrefixChecked(cleanLex)
	if !ok {
		return false
	}
	for _, root := range roots {
		cleanRootLex, err := filepath.Abs(filepath.Clean(root))
		if err != nil {
			continue
		}
		cleanRoot, rootOK := evalSymlinksExistingPrefixChecked(cleanRootLex)
		if !rootOK {
			continue
		}
		isMarkdownRoot := strings.HasSuffix(strings.ToLower(cleanRoot), ".md")
		if cleanTarget == cleanRoot {
			return isMarkdownRoot
		}
		if isMarkdownRoot {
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
		memRoots := p.allowedMemoryRootsForHome(home, workspacePath)
		items := p.collectLocalMemories(home, workspacePath)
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
		nativeEntries, nativeEnabled := p.listNativeMemoryEntries(r.Context(), home)
		if len(nativeEntries) > 0 {
			seenPath := make(map[string]bool, len(items))
			for _, it := range items {
				seenPath[it.Path] = true
			}
			for _, ne := range nativeEntries {
				if seenPath[ne.Path] {
					continue
				}
				seenPath[ne.Path] = true
				items = append(items, ne)
			}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                  true,
			"items":               items,
			"nativeMemoryEnabled": nativeEnabled,
		})
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID            string `json:"id"`
		Action        string `json:"action"` // "upsert" | "delete"
		Scope         string `json:"scope"`  // "global" | "workspace" | "memory"
		Source        string `json:"source"` // optional "native"
		NativeScope   string `json:"nativeScope"`
		NativePath    string `json:"nativePath"`
		Etag          string `json:"etag"`
		Description   string `json:"description"`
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

	// Route Antigravity 2.40.0+ Native Memory edits/deletes directly through upstream RPCs.
	if nScope, nPath, isNative := p.parseNativeMemoryTarget(req.Source, req.ID, req.NativeScope, req.NativePath, req.Path, req.Title, home); isNative {
		if !isValidNativeMemoryScope(nScope) || !isValidNativeMemoryRelPath(nPath) {
			writeRPCError(w, http.StatusBadRequest, "无效的 Native Memory scope 或路径")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if strings.EqualFold(req.Action, "delete") {
			delPayload := map[string]interface{}{
				"scope": nScope,
				"path":  nPath,
			}
			if strings.TrimSpace(req.Etag) != "" {
				delPayload["expectedEtag"] = strings.TrimSpace(req.Etag)
			}
			body, status, err := p.callUpstreamRPC(ctx, "DeleteNativeMemory", delPayload)
			if err != nil {
				writeRPCError(w, status, err.Error())
				return
			}
			if status != http.StatusOK {
				writeRPCError(w, status, extractConnectErrorMessage(body, "删除 Native Memory 失败"))
				return
			}
			items := p.collectLocalMemories(home, workspacePath)
			nativeEntries, nativeEnabled := p.listNativeMemoryEntries(r.Context(), home)
			items = append(items, nativeEntries...)
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":                  true,
				"items":               items,
				"nativeMemoryEnabled": nativeEnabled,
			})
			return
		}

		normalizedContent := ensureNativeMemoryFrontmatter(req.Content, req.Title, req.Description)
		putPayload := map[string]interface{}{
			"scope":   nScope,
			"path":    nPath,
			"content": normalizedContent,
		}
		if strings.TrimSpace(req.Etag) != "" {
			putPayload["expectedEtag"] = strings.TrimSpace(req.Etag)
		}
		body, status, err := p.callUpstreamRPC(ctx, "PutNativeMemory", putPayload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, "保存 Native Memory 失败"))
			return
		}
		var putResp struct {
			File nativeMemoryFilePayload `json:"file"`
		}
		_ = json.Unmarshal(body, &putResp)
		items := p.collectLocalMemories(home, workspacePath)
		nativeEntries, nativeEnabled := p.listNativeMemoryEntries(r.Context(), home)
		items = append(items, nativeEntries...)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                  true,
			"path":                "native://" + nScope + "/" + nPath,
			"etag":                putResp.File.Etag,
			"items":               items,
			"nativeMemoryEnabled": nativeEnabled,
		})
		return
	}
	roots := p.allowedMemoryRootsForHome(home, workspacePath)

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
			targetPath = filepath.Join(p.resolveAntigravityHomeDirForHome(home), "memories", slug+".md")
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
	resolvedTarget, ok := evalSymlinksExistingPrefixChecked(targetPath)
	if !ok || !isWithinMemoryRoots(resolvedTarget, roots) {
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
			"items": p.collectLocalMemories(home, workspacePath),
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
	if err := writeFileAtomicSync(resolvedTarget, []byte(req.Content), 0o600); err != nil {
		writeRPCError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":    true,
		"path":  resolvedTarget,
		"items": p.collectLocalMemories(home, workspacePath),
	})
}

func collectLocalMemories(home, workspacePath string) []MemoryEntry {
	return collectLocalMemoriesWithCandidates(home, workspacePath, antigravityHomeCandidatesForHome(home))
}

func (p *Proxy) collectLocalMemories(home, workspacePath string) []MemoryEntry {
	return collectLocalMemoriesWithCandidates(home, workspacePath, p.antigravityHomeCandidatesForHome(home))
}

func collectLocalMemoriesWithCandidates(home, workspacePath string, agDirs []string) []MemoryEntry {
	roots := allowedMemoryRootsWithCandidates(home, workspacePath, agDirs)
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
	for _, agDir := range agDirs {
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
	const maxSlugRunes = 96
	var b strings.Builder
	written := 0
	for _, r := range s {
		if written >= maxSlugRunes {
			break
		}
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			written++
		case r == '-' || r == '_' || r == ' ':
			b.WriteByte('-')
			written++
		case r > 127 && !unicode.IsControl(r) && !unicode.Is(unicode.Cf, r) && !unicode.IsSpace(r) && r != '\uFFFD':
			b.WriteRune(r)
			written++
		}
	}
	return strings.Trim(b.String(), "-")
}
