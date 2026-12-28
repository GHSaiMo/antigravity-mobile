package proxy

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/inspector"
)

// 升级自检。
//
// 整个项目建立在逆向之上，Antigravity 升级后 language_server 的 RPC 可能新增、改名或消失。
// 网关在每次连上（新的）language_server 实例时，读取其二进制里的 LanguageServerServiceHandler.<方法> 清单
// （只读文件，不发任何请求，没有副作用），对照下面的「功能 → 依赖的 RPC」表，得出哪些功能不可用，
// 通过 /gateway/status 的 compat 字段告诉客户端：
//   - 不可用的功能：客户端隐藏对应入口（搜索、导出、Changes、撤回、斜杠命令等）；
//   - 核心功能缺失：客户端在首页显示「网关与当前 Antigravity 版本不兼容」提示条。
//
// 读不到二进制（Linux 无头/daemon 模式、权限不足等）时一律视为「未知」：不隐藏任何入口。

// FeatureVoiceCall identifies real-time full-duplex voice (/voice/ws).
// Unlike RPC-based entries in Features, its availability depends on the runtime backend mode
// (e.g. agy CLI `remote-control serve` sets SubclientType="cli" and returns HTTP 404 for /voice/*).
const (
	FeatureVoiceCall    = "voice_call"
	FeatureEnvironments = "environments"
	FeatureRemotes      = "remotes"
)

type voiceRelayProbeResult int

const (
	voiceRelayUnknown voiceRelayProbeResult = iota
	voiceRelayEnabled
	voiceRelayDisabled
)

type remotesServiceProbeResult int

const (
	remotesServiceUnknown remotesServiceProbeResult = iota
	remotesServiceAvailable
	remotesServiceUnavailable
)

// Feature groups the language_server RPCs one user-visible capability depends on.
type Feature struct {
	// ID is the stable identifier clients use to hide entries ("search", "slash", ...).
	ID string
	// Core features are the basics (list / read / send / stream / approve); losing one makes the app unusable.
	Core bool
	RPCs []string
}

// Features is the single source of truth for what the gateway and the apps need from language_server.
// ls_rpc_contract_test.go verifies that every RPC referenced anywhere in the source tree appears here.
var Features = []Feature{
	{ID: "core", Core: true, RPCs: []string{"GetAllCascadeTrajectories", "GetCascadeTrajectory", "SendUserCascadeMessage", "StartCascade", "StreamAgentStateUpdates", "GetStatus"}},
	{ID: "interaction", Core: true, RPCs: []string{"HandleCascadeUserInteraction", "CancelCascadeInvocation"}},
	{ID: "search", RPCs: []string{"SearchConversations"}},
	{ID: "export", RPCs: []string{"ConvertTrajectoryToMarkdown"}},
	{ID: "changes", RPCs: []string{"GetRevertPreview"}},
	{ID: "revert", RPCs: []string{"GetRevertPreview", "RevertToCascadeStep"}},
	{ID: "slash", RPCs: []string{"GetSlashCommands"}},
	{ID: "models", RPCs: []string{"GetAvailableModels", "JetboxWriteState", "GetMendelFlags"}}, // 网关有内置列表兜底，客户端不据此隐藏
	{ID: "queue", RPCs: []string{"DeleteAgentMessage"}},
	{ID: "subagents", RPCs: []string{"ForceStopCascadeTree"}}, // 只影响「关停子代理」按钮；查看子代理只依赖核心接口
	{ID: "tasks", RPCs: []string{"CancelCascadeSteps", "ForceStopCascadeTree"}},
	{ID: "manage", RPCs: []string{"DeleteCascadeTrajectory", "UpdateConversationAnnotations", "LoadTrajectory"}},
	{ID: "projects", RPCs: []string{"ReadDir", "ReadProjects", "StatUri"}},
	{ID: "account", RPCs: []string{"GetUserStatus", "GetAuthStatus", "GetCascadeNuxes", "RetrieveUserQuotaSummary"}},
	{ID: "mcp", RPCs: []string{"GetMcpServerStates", "GetAllSkills"}},
	{ID: "chapters", RPCs: []string{"GetChapterTitles"}},
	{ID: "github", RPCs: []string{"GetGitHubPullRequests"}},
	{ID: "background_tasks", RPCs: []string{"ListBackgroundTasks"}},
	{ID: "plugins", RPCs: []string{"GetAllPlugins", "InstallCustomization", "DeletePlugin", "ListPluginAuthProviders"}},
	{ID: "plugin_updates", RPCs: []string{"GetMarketplacePluginUpdates", "DismissMarketplacePluginUpdates"}},
	{ID: "plugin_grants", RPCs: []string{"ListPluginPermissionGrants", "RevokePluginPermissionGrant"}},
	{ID: "marketplace", RPCs: []string{"SearchMarketplace", "GetMarketplaceFeatured", "GetMarketplaceBundles"}},
	{ID: "plugin_auth", RPCs: []string{"StartPluginAuthSignIn", "SignOutPluginAuthProvider", "SetDefaultPluginAuthAccount", "SetPluginAuthAccountLabel"}},
	{ID: "mcp_oauth", RPCs: []string{"StartMcpOAuthSignIn", "CompleteMcpOAuth", "DisconnectMcpOAuth"}},
	{ID: "automations", RPCs: []string{"GetSidecars", "GetSidecarEvents", "ManageSidecar", "ResolveSidecarConfig"}},
	{ID: "context_meter", RPCs: []string{"GetCascadeTrajectoryGeneratorMetadata"}},
	{ID: "trajectory_steps", RPCs: []string{"GetCascadeTrajectorySteps"}}, // 长会话单包被上游截断时按 stepOffset 分页补齐，缺失不影响常规会话
	{ID: "live_summaries", RPCs: []string{"JetboxSubscribeToSummaries"}}, // 网关自带轮询兜底，缺失不影响列表功能
	{ID: "remote_control_locations", RPCs: []string{"SubscribeToRemoteControlLocations"}}, // MGY_INCLUDE_REMOTE_CONTROL=1 时用于映射对端设备显示名
	{ID: "context_mentions", RPCs: []string{"GetMatchingContextScopeItems"}},
	{ID: "worktree_fork", RPCs: []string{"ForkConversation", "CreateWorktree", "CheckoutWorktree", "GetWorktreeDiff", "DeleteWorktree", "CloneGitHubRepo"}},
	{ID: "worktree_pr", RPCs: []string{"UpdatePRForWorktree"}},
	{ID: "permissions", RPCs: []string{"JetboxWriteState", "UpdatePermissionSettings"}},
	{ID: "terminals", RPCs: []string{"ListTerminals", "CreateTerminal", "StreamTerminalOutput", "SendTerminalInput", "CloseTerminal"}},
	{ID: "security_policy_guards", RPCs: []string{"StreamTerminalShellCommand", "ValidateTerminalSetupScript", "SetUserSettings"}}, // 仅用于宿主机安全策略拦截，不影响客户端入口展示
	{ID: "subagent_collab", RPCs: []string{"SendAgentMessage", "GetAgentTeamMetadata", "SkipBrowserSubagent"}},
	{ID: "audio_narration", RPCs: []string{"StreamAudioTranscription", "SendAudioChunk", "EndAudioSession", "StartNarration", "SendNarrationTurn", "EndNarration"}},
	{ID: "mcp_apps", RPCs: []string{"ToggleMcpServer", "RefreshMcpServers", "LaunchMcpApp", "GetMcpAppResource", "CallMcpAppTool"}},
	{ID: "memories_rules", RPCs: []string{"GetAllRules"}},
	{ID: "git_discard", RPCs: []string{"DiscardFileChanges"}},
	{ID: "workspace_trust", RPCs: []string{"GetProjectTrustStatus", "SetWorkspaceTrust"}},
	{ID: "desktop_update", RPCs: []string{"GetUpdateStatus", "ApplyUpdate", "GetChangelog"}},
	{ID: "code_search", RPCs: []string{"SearchCode", "SearchFiles"}},
	{ID: "artifact_snapshots", RPCs: []string{"GetArtifactSnapshots"}},
	{ID: "environments", RPCs: []string{"ListEnvironments"}},
	{ID: "cloud_conversations", RPCs: []string{"GetConversationMetadata", "ListProjects"}},
	{ID: "cloud_files", RPCs: []string{"ReadFile"}}, // 云端会话远端文件读取（缺失时自动回退 StatUri / GetArtifactSnapshots）
	{ID: "ai_assist", RPCs: []string{"GetModelResponse"}},
	{ID: "ai_assist_stream", RPCs: []string{"StreamModelResponse"}},
	{ID: "gemini_api_key", RPCs: []string{"GetGeminiApiKeyStatus", "SetGeminiApiKey"}},
	{ID: "admin_controls", RPCs: []string{"FetchAdminControls"}},
	{ID: "banked_resets", RPCs: []string{"ClaimBankedQuotaReset"}},
	{ID: "native_memory", RPCs: []string{"ListNativeMemories", "GetNativeMemory", "PutNativeMemory", "DeleteNativeMemory", "ClearNativeMemories"}},
	{ID: "project_archive", RPCs: []string{"SetProjectArchived"}},
	{ID: "remote_tools", RPCs: []string{"CreateProject", "UpdateAgentRemoteSession", "UploadRemoteSkill", "DeleteRemoteSkill", "ListRemotePlugins", "DisconnectRemotePlugin", "SetDefaultRemotePlugin"}},
	{ID: "suggested_user_input", RPCs: []string{"GetSuggestedUserInput"}},
}

// Compatibility is the result of comparing the running language_server with what the gateway needs.
type Compatibility struct {
	// Version is the Antigravity version of the running instance ("" when unknown).
	Version string `json:"version,omitempty"`
	// Checked is false when the binary could not be inspected; clients then assume everything works.
	Checked bool `json:"checked"`
	// CoreOK is false when a core feature is missing — the apps should say the gateway is incompatible.
	CoreOK bool `json:"coreOk"`
	// Unavailable lists the IDs of features that miss at least one RPC; clients hide their entry points.
	Unavailable []string `json:"unavailable,omitempty"`
	// MissingRPCs lists the absent method names (for logs and bug reports).
	MissingRPCs []string `json:"missingRpcs,omitempty"`
}

// unknownCompatibility is what clients see before (or without) a successful inspection.
func unknownCompatibility(version string) Compatibility {
	return Compatibility{Version: version, Checked: false, CoreOK: true}
}

// evaluateCompatibility maps the set of methods present in language_server to feature availability.
func evaluateCompatibility(methods map[string]bool, version string) Compatibility {
	c := Compatibility{Version: version, Checked: true, CoreOK: true}
	missing := map[string]bool{}
	for _, f := range Features {
		var featureMissing bool
		for _, rpc := range f.RPCs {
			if !methods[rpc] {
				featureMissing = true
				missing[rpc] = true
			}
		}
		if featureMissing {
			c.Unavailable = append(c.Unavailable, f.ID)
			if f.Core {
				c.CoreOK = false
			}
		}
	}
	for rpc := range missing {
		c.MissingRPCs = append(c.MissingRPCs, rpc)
	}
	sort.Strings(c.MissingRPCs)
	return c
}

// ---------------------------------------------------------------------------
// reading the binary
// ---------------------------------------------------------------------------

var (
	handlerMarker         = []byte("LanguageServerServiceHandler.")
	remotingServiceMarker = []byte("exa.remoting.RemotingService")
	remotingHandlerMarker = []byte("RemotingServiceHandler.")
)

const (
	scanChunkSize = 8 << 20 // 8 MiB
	scanOverlap   = 256     // longer than marker + any method name, so a name cut by a chunk edge is still seen whole
)

func isMethodNameByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '_'
}

// scanMethodNames reads r in chunks and collects every `LanguageServerServiceHandler.<Method>` it finds.
// The Go binary embeds these names as plain strings (connect-go handler symbols).
func scanMethodNames(r io.Reader, chunkSize int) (map[string]bool, error) {
	methods, _, err := scanMethodNamesWithRemoting(r, chunkSize)
	return methods, err
}

// scanMethodNamesWithRemoting performs a single-pass scan collecting all LanguageServerServiceHandler
// methods and checking whether the sibling exa.remoting.RemotingService is linked into the binary.
func scanMethodNamesWithRemoting(r io.Reader, chunkSize int) (map[string]bool, bool, error) {
	methods := map[string]bool{}
	hasRemoting := false
	buf := make([]byte, 0, chunkSize+scanOverlap)
	tmp := make([]byte, chunkSize)
	eof := false
	for !eof {
		n, err := io.ReadFull(r, tmp)
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			eof = true
		} else if err != nil {
			return nil, false, err
		}
		buf = append(buf, tmp[:n]...)

		if !hasRemoting && (bytes.Contains(buf, remotingServiceMarker) || bytes.Contains(buf, remotingHandlerMarker)) {
			hasRemoting = true
		}

		// 只接受「起点落在本块安全区内」的匹配，尾部 scanOverlap 字节留到下一块（拼上后再完整匹配）
		safeEnd := len(buf)
		if !eof {
			safeEnd = len(buf) - scanOverlap
			if safeEnd < 0 {
				safeEnd = 0
			}
		}
		for off := 0; off < safeEnd; {
			i := bytes.Index(buf[off:], handlerMarker)
			if i < 0 {
				break
			}
			start := off + i + len(handlerMarker)
			if off+i >= safeEnd {
				break
			}
			end := start
			for end < len(buf) && end-start < 80 && isMethodNameByte(buf[end]) {
				end++
			}
			if end > start {
				methods[string(buf[start:end])] = true
			}
			off = end
		}

		if !eof && len(buf) <= scanOverlap {
			continue // 还不够一个安全区，继续累积
		}
		if !eof {
			// 保留尾部重叠区，丢弃已处理部分
			keep := make([]byte, scanOverlap)
			copy(keep, buf[len(buf)-scanOverlap:])
			buf = append(buf[:0], keep...)
		}
	}
	return methods, hasRemoting, nil
}

// scanBinaryCapabilities reads the language_server binary at path in a single pass, returning both
// LanguageServerService methods and whether exa.remoting.RemotingService is present.
func scanBinaryCapabilities(path string) (map[string]bool, remotesServiceProbeResult, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, remotesServiceUnknown, err
	}
	defer f.Close()
	methods, hasRemoting, err := scanMethodNamesWithRemoting(f, scanChunkSize)
	if err != nil {
		return nil, remotesServiceUnknown, err
	}
	if len(methods) == 0 {
		return nil, remotesServiceUnknown, fmt.Errorf("no LanguageServerService methods found in %s", path)
	}
	if hasRemoting {
		return methods, remotesServiceAvailable, nil
	}
	return methods, remotesServiceUnavailable, nil
}

// scanBinaryMethods reads the language_server binary at path.
func scanBinaryMethods(path string) (map[string]bool, error) {
	methods, _, err := scanBinaryCapabilities(path)
	return methods, err
}

// ---------------------------------------------------------------------------
// proxy integration
// ---------------------------------------------------------------------------

// lookupProcessDetails is a seam for tests.
var lookupProcessDetails = inspector.LookupProcessDetails

// scanMethods is a legacy seam for tests returning only LanguageServerService methods.
// When non-nil, refreshCompatibility uses it (with remotes availability left permissive/unknown).
var scanMethods func(path string) (map[string]bool, error)

// scanBinary is the default single-pass binary scanner seam (methods + RemotingService probe).
var scanBinary = scanBinaryCapabilities

// probeVoiceRelay is a seam for tests.
var probeVoiceRelay = defaultProbeVoiceRelay

func defaultProbeVoiceRelay(client *http.Client, port int, csrfToken string) voiceRelayProbeResult {
	if client == nil || port <= 0 {
		return voiceRelayUnknown
	}
	for _, scheme := range []string{"https", "http"} {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s://127.0.0.1:%d/voice/health", scheme, port), nil)
		if err != nil {
			cancel()
			continue
		}
		if csrfToken != "" {
			req.Header.Set("x-codeium-csrf-token", csrfToken)
		}
		resp, err := client.Do(req)
		if err != nil {
			cancel()
			continue
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		cancel()

		if resp.StatusCode == http.StatusNotFound {
			return voiceRelayDisabled
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return voiceRelayEnabled
		}
		return voiceRelayUnknown
	}
	return voiceRelayUnknown
}

func applyVoiceRelayProbe(c *Compatibility, probe voiceRelayProbeResult) {
	if probe != voiceRelayDisabled {
		return
	}
	// An explicit HTTP 404 on /voice/health proves real-time voice relay is disabled on this
	// backend even when the binary cannot be inspected; all other features remain permissive.
	c.Checked = true
	for _, id := range c.Unavailable {
		if id == FeatureVoiceCall {
			return
		}
	}
	c.Unavailable = append(append([]string(nil), c.Unavailable...), FeatureVoiceCall)
}

func applyRemotesProbe(c *Compatibility, probe remotesServiceProbeResult) {
	if probe != remotesServiceUnavailable {
		return
	}
	// Absence of exa.remoting.RemotingService in the inspected language_server binary proves
	// SSH Remoting RPCs were removed/moved (e.g. Antigravity 2.43+ Electron-only SSH & agy CLI).
	c.Checked = true
	for _, id := range c.Unavailable {
		if id == FeatureRemotes {
			return
		}
	}
	c.Unavailable = append(append([]string(nil), c.Unavailable...), FeatureRemotes)
}

type compatState struct {
	mu               sync.RWMutex
	current          Compatibility
	methods          map[string]bool // scanned methods from language_server binary (nil when unknown)
	key              string          // identity of the instance the result belongs to
	ready            bool
	gen              uint64
	runtimeOverrides map[string]bool // runtime-observed overrides (true=unavailable, false=available) for the active upstream epoch
}

func cloneCompatibility(v Compatibility) Compatibility {
	if len(v.Unavailable) > 0 {
		v.Unavailable = append([]string(nil), v.Unavailable...)
	}
	if len(v.MissingRPCs) > 0 {
		v.MissingRPCs = append([]string(nil), v.MissingRPCs...)
	}
	return v
}

func applyFeatureOverride(c *Compatibility, featureID string, unavailable bool) {
	if c == nil || featureID == "" {
		return
	}
	idx := -1
	for i, id := range c.Unavailable {
		if id == featureID {
			idx = i
			break
		}
	}
	if unavailable {
		c.Checked = true
		if idx < 0 {
			c.Unavailable = append(c.Unavailable, featureID)
		}
		return
	}
	if idx < 0 {
		return
	}
	next := make([]string, 0, len(c.Unavailable)-1)
	next = append(next, c.Unavailable[:idx]...)
	next = append(next, c.Unavailable[idx+1:]...)
	c.Unavailable = next
}

func (c *compatState) currentGen() uint64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.gen
}

// beginRefresh advances the compatibility generation for a new background refresh.
// When clearPrev is true (switching to a different upstream instance), it also resets
// any cached scan result and runtime overrides from the previous upstream.
func (c *compatState) beginRefresh(clearPrev bool) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen++
	if clearPrev {
		c.current = Compatibility{}
		c.methods = nil
		c.key = ""
		c.ready = false
		c.runtimeOverrides = nil
	}
	return c.gen
}

func (c *compatState) get() (Compatibility, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return cloneCompatibility(c.current), c.ready
}

func (c *compatState) set(key string, v Compatibility) {
	c.setWithMethods(key, v, nil)
}

func (c *compatState) setWithMethods(key string, v Compatibility, methods map[string]bool) {
	c.mu.Lock()
	c.setWithMethodsLocked(key, v, methods)
	c.mu.Unlock()
}

func (c *compatState) setWithMethodsForGen(gen uint64, key string, v Compatibility, methods map[string]bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if gen != c.gen {
		return false
	}
	c.setWithMethodsLocked(key, v, methods)
	return true
}

func (c *compatState) setWithMethodsLocked(key string, v Compatibility, methods map[string]bool) {
	var copied map[string]bool
	if len(methods) > 0 {
		copied = make(map[string]bool, len(methods))
		for k, val := range methods {
			copied[k] = val
		}
	}
	merged := cloneCompatibility(v)
	if c.key == "" || c.key == key {
		// Preserve runtime-discovered feature availability (e.g. remotes/environments/voice_call)
		// recorded while the initial async compatibility probe was still in flight.
		for featID, unavail := range c.runtimeOverrides {
			applyFeatureOverride(&merged, featID, unavail)
		}
	} else {
		// Switched to a different upstream process/binary identity: drop stale overrides.
		c.runtimeOverrides = nil
	}
	c.current, c.methods, c.key, c.ready = merged, copied, key, true
}

func (c *compatState) hasMethod(method string) (known bool, present bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.ready || len(c.methods) == 0 {
		return false, false
	}
	return true, c.methods[method]
}

// hasUpstreamLSRPC reports whether the inspected language_server binary exposes method.
// Returns known=false when binary inspection was unavailable.
func (p *Proxy) hasUpstreamLSRPC(method string) (known bool, present bool) {
	if p == nil {
		return false, false
	}
	return p.compat.hasMethod(method)
}

func (c *compatState) setFeatureUnavailable(featureID string, unavailable bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.runtimeOverrides == nil {
		c.runtimeOverrides = make(map[string]bool)
	}
	c.runtimeOverrides[featureID] = unavailable

	cur := cloneCompatibility(c.current)
	if !c.ready {
		cur = unknownCompatibility("")
	}
	idx := -1
	for i, id := range cur.Unavailable {
		if id == featureID {
			idx = i
			break
		}
	}
	if unavailable {
		if idx >= 0 && cur.Checked {
			return false
		}
		cur.Checked = true
		if idx < 0 {
			cur.Unavailable = append(cur.Unavailable, featureID)
		}
		c.current = cur
		c.ready = true
		return true
	}
	if idx < 0 {
		return false
	}
	next := make([]string, 0, len(cur.Unavailable)-1)
	next = append(next, cur.Unavailable[:idx]...)
	next = append(next, cur.Unavailable[idx+1:]...)
	cur.Unavailable = next
	c.current = cur
	return true
}

func (c *compatState) hasKey(key string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.ready && c.key == key
}

func (c *compatState) isFeatureUnavailable(featureID string) bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.ready {
		return false
	}
	for _, id := range c.current.Unavailable {
		if id == featureID {
			return true
		}
	}
	return false
}

// markVoiceRelayDisabled records that the active backend returned HTTP 404 for /voice/ws,
// so subsequent /gateway/status checks immediately inform clients without waiting for a restart.
func (p *Proxy) markVoiceRelayDisabled() {
	p.compat.setFeatureUnavailable(FeatureVoiceCall, true)
}

// markVoiceRelayEnabled clears any cached voice_call unavailability after a successful /voice/ws dial.
func (p *Proxy) markVoiceRelayEnabled() {
	p.compat.setFeatureUnavailable(FeatureVoiceCall, false)
}

// markEnvironmentsUnavailable records that the active backend returned unimplemented for
// ListEnvironments (expected on local desktop Antigravity 2.38+ language_server).
func (p *Proxy) markEnvironmentsUnavailable() {
	p.compat.setFeatureUnavailable(FeatureEnvironments, true)
}

// markEnvironmentsAvailable clears any cached environments unavailability after a successful call.
func (p *Proxy) markEnvironmentsAvailable() {
	p.compat.setFeatureUnavailable(FeatureEnvironments, false)
}

func (p *Proxy) isEnvironmentsUnavailable() bool {
	if p == nil {
		return false
	}
	return p.compat.isFeatureUnavailable(FeatureEnvironments)
}

// markRemotesUnavailable records that the active backend does not expose exa.remoting.RemotingService
// (e.g. Antigravity 2.43+ moved SSH management to Electron main process; agy CLI omits RemotingService).
func (p *Proxy) markRemotesUnavailable() {
	p.compat.setFeatureUnavailable(FeatureRemotes, true)
}

// markRemotesAvailable clears any cached remotes unavailability after a successful RemotingService call.
func (p *Proxy) markRemotesAvailable() {
	p.compat.setFeatureUnavailable(FeatureRemotes, false)
}

func (p *Proxy) isRemotesUnavailable() bool {
	if p == nil {
		return false
	}
	return p.compat.isFeatureUnavailable(FeatureRemotes)
}

// refreshCompatibility inspects the instance (once per PID/version/binary) and stores the verdict.
// It is cheap to call repeatedly and never blocks request handling.
func (p *Proxy) refreshCompatibility(info inspector.InstanceInfo) {
	p.refreshCompatibilityForGen(info, p.compat.currentGen())
}

func (p *Proxy) refreshCompatibilityForGen(info inspector.InstanceInfo, gen uint64) {
	details := lookupProcessDetails(info.PID)
	version := info.Version
	if version == "" {
		version = details.Version
	}

	var stamp string
	if details.ExecutablePath != "" {
		if st, err := os.Stat(details.ExecutablePath); err == nil {
			stamp = fmt.Sprintf("%d:%d", st.Size(), st.ModTime().UnixNano())
		}
	}
	key := fmt.Sprintf("%d|%s|%s|%s", info.PID, version, details.ExecutablePath, stamp)
	if p.compat.hasKey(key) {
		return
	}

	voiceProbe := voiceRelayUnknown
	if info.Port > 0 {
		voiceProbe = probeVoiceRelay(p.shortClient, info.Port, info.CSRFToken)
	}

	if details.ExecutablePath == "" || stamp == "" {
		result := unknownCompatibility(version)
		applyVoiceRelayProbe(&result, voiceProbe)
		if !p.compat.setWithMethodsForGen(gen, key, result, nil) {
			return
		}
		if voiceProbe == voiceRelayDisabled {
			slog.Info("[Compat] ℹ️  无法定位 language_server 二进制，但探测到上游未启用实时语音中继（/voice/health 返回 404，常见于 agy CLI 模式）", "version", version)
		} else {
			slog.Info("[Compat] 无法定位 language_server 二进制，跳过升级自检（所有功能按可用处理）", "version", version)
		}
		return
	}

	start := time.Now()
	var (
		methods      map[string]bool
		remotesProbe remotesServiceProbeResult
		err          error
	)
	if scanMethods != nil {
		methods, err = scanMethods(details.ExecutablePath)
	} else {
		methods, remotesProbe, err = scanBinary(details.ExecutablePath)
	}
	if err != nil {
		result := unknownCompatibility(version)
		applyVoiceRelayProbe(&result, voiceProbe)
		if !p.compat.setWithMethodsForGen(gen, key, result, nil) {
			return
		}
		slog.Warn("[Compat] 读取 language_server 方法清单失败，跳过升级自检", "err", err)
		return
	}
	result := evaluateCompatibility(methods, version)
	applyVoiceRelayProbe(&result, voiceProbe)
	applyRemotesProbe(&result, remotesProbe)
	if !p.compat.setWithMethodsForGen(gen, key, result, methods) {
		return
	}

	label := version
	if label == "" {
		label = "未知版本"
	}
	switch {
	case !result.CoreOK:
		slog.Error(fmt.Sprintf("[Compat] ❌ Antigravity %s 缺少核心接口，网关与它不兼容: %s（需要升级 mgy）", label, strings.Join(result.MissingRPCs, ", ")))
	case len(result.MissingRPCs) == 0 && len(result.Unavailable) > 0:
		if voiceProbe == voiceRelayDisabled && len(result.Unavailable) == 1 {
			slog.Info(fmt.Sprintf("[Compat] ℹ️  Antigravity %s：依赖的 %d 个 RPC 接口均存在，但上游未启用实时语音中继（/voice/health 返回 404，常见于 agy CLI 模式）；移动端仍可使用长按语音听写（扫描耗时 %s）",
				label, countFeatureRPCs(), time.Since(start).Round(time.Millisecond)))
		} else {
			slog.Info(fmt.Sprintf("[Compat] ℹ️  Antigravity %s：依赖的 %d 个核心/扩展 LS 接口均存在，可选附属能力不可用并已自动降级: %s（扫描耗时 %s）",
				label, countFeatureRPCs(), strings.Join(result.Unavailable, ", "), time.Since(start).Round(time.Millisecond)))
		}
	case len(result.Unavailable) > 0:
		slog.Warn(fmt.Sprintf("[Compat] ⚠️ Antigravity %s 缺少部分接口，相关功能已在客户端隐藏: %s（缺少 %s）",
			label, strings.Join(result.Unavailable, ", "), strings.Join(result.MissingRPCs, ", ")))
	default:
		slog.Info(fmt.Sprintf("[Compat] ✅ Antigravity %s：依赖的 %d 个接口均存在（扫描耗时 %s）", label, countFeatureRPCs(), time.Since(start).Round(time.Millisecond)))
	}
}

func countFeatureRPCs() int {
	seen := map[string]bool{}
	for _, f := range Features {
		for _, r := range f.RPCs {
			seen[r] = true
		}
	}
	return len(seen)
}

// currentCompatibility is what /gateway/status reports.
func (p *Proxy) currentCompatibility(info *inspector.InstanceInfo) *Compatibility {
	if c, ok := p.compat.get(); ok {
		return &c
	}
	version := ""
	if info != nil {
		version = info.Version
	}
	c := unknownCompatibility(version)
	return &c
}
