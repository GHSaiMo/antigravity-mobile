package proxy

import (
	"log/slog"
	"strings"
)

// resolvedSendModel describes the send-time validated model enum and canonical ID.
// When liveModels has a real GetAvailableModels snapshot (Live == true) and the requested
// model is absent or marked unavailable on the current language_server/account, Downgraded
// is true and Enum/CanonicalName carry the nearest valid live replacement.
type resolvedSendModel struct {
	Enum          string
	CanonicalName string
	Downgraded    bool
	Reason        string
	Requested     string
}

// defaultSendableModelID returns a valid live default model ID when liveModels is populated,
// falling back to fallback (e.g. "gemini-3.8-flash-high") during cold start.
func (r *modelRegistry) defaultSendableModelID(fallback string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.options) == 0 {
		return fallback
	}
	if id, _ := r.globalLiveRegularDefaultLocked(); id != "" {
		return id
	}
	return fallback
}

// resolveSendableModel validates a requested model ID/enum against the live GetAvailableModels
// registry before dispatching an RPC that constructs an upstream executor (SendUserCascadeMessage,
// StartCascade, /btw, RevertToCascadeStep).
//
// Invariants:
//   - When liveModels is NOT live (cold start / GetAvailableModels failed), returns the exact
//     existing resolveModelEnum + canonicalModelName result without downgrading.
//   - Preserves unknown-custom-model passthrough: if requested resolves to no enum at all
//     (not in liveModels, not in static maps, not MODEL_*, not an Orchestrator ID), Enum stays "".
//   - Keeps liveModels.byID/byEnum intact so historical conversations still render old model names.
func (r *modelRegistry) resolveSendableModel(requested string) resolvedSendModel {
	return r.resolveSendableModelForUpstream(requested, false)
}

func (r *modelRegistry) resolveSendableModelForUpstream(requested string, isCLI bool) resolvedSendModel {
	req := strings.TrimSpace(requested)
	if req == "" {
		return resolvedSendModel{}
	}

	baseEnum := resolveModelEnum(req)
	baseCanon := canonicalModelName(req)
	if baseCanon == "" {
		baseCanon = req
	}

	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.options) == 0 && len(r.rawOptions) == 0 {
		if isCLI {
			// On Antigravity CLI cold start, map synthetic Orchestrator+effort IDs back to
			// their server-managed bare anchor so we never inject planExecuteConfig on CLI.
			if fam, _, isSynth := parseSyntheticOrchestratorSlug(strings.ToLower(req)); isSynth {
				if anchorID, anchorEnum, ok := bareOrchestratorAnchorOption(fam); ok {
					return resolvedSendModel{
						Enum:          normalizeLegacyEnum(anchorEnum),
						CanonicalName: anchorID,
						Downgraded:    true,
						Reason:        "cli_server_managed_orchestrator",
						Requested:     req,
					}
				}
			}
		}
		return resolvedSendModel{
			Enum:          baseEnum,
			CanonicalName: baseCanon,
			Requested:     req,
		}
	}

	// 1. Orchestrator requests (synthetic IDs, bare anchors, or live orchestrator rows).
	if r.isOrchestratorRequestLocked(req) {
		return r.resolveSendableOrchestratorLocked(req, baseEnum, isCLI)
	}

	// 2. Preserve unknown custom model ID passthrough when nothing recognized it.
	if baseEnum == "" {
		return resolvedSendModel{
			Enum:          "",
			CanonicalName: baseCanon,
			Requested:     req,
		}
	}

	// 3. Regular model validation against live GetAvailableModels.
	normEnum := normalizeLegacyEnum(baseEnum)
	if sendable, reason := r.checkSendableEnumLocked(normEnum, req); sendable {
		return resolvedSendModel{
			Enum:          normEnum,
			CanonicalName: baseCanon,
			Requested:     req,
		}
	} else {
		if fbID, fbEnum := r.fallbackRegularModelLocked(baseCanon, normEnum, ""); fbEnum != "" {
			return resolvedSendModel{
				Enum:          normalizeLegacyEnum(fbEnum),
				CanonicalName: fbID,
				Downgraded:    true,
				Reason:        reason,
				Requested:     req,
			}
		}
		return resolvedSendModel{
			Enum:          normEnum,
			CanonicalName: baseCanon,
			Requested:     req,
		}
	}
}

func (r *modelRegistry) isOrchestratorRequestLocked(req string) bool {
	lower := strings.ToLower(req)
	if _, ok := r.orchSpecs[lower]; ok {
		return true
	}
	if isBareOrchestratorAnchor(req) {
		return true
	}
	if _, _, ok := parseSyntheticOrchestratorSlug(lower); ok {
		return true
	}
	if opt, ok := r.byID[lower]; ok && opt.Provider == "orchestrator" {
		return true
	}
	if opt, ok := r.byEnum[req]; ok && opt.Provider == "orchestrator" {
		return true
	}
	return false
}

// parseSyntheticOrchestratorSlug parses "gemini-pro-orchestrator-<family>-<effort>"
// into (family, normalizedEffort). Returns ok=false for non-matching strings.
func parseSyntheticOrchestratorSlug(lowerID string) (family, effort string, ok bool) {
	const prefix = "gemini-pro-orchestrator-"
	if !strings.HasPrefix(lowerID, prefix) {
		return "", "", false
	}
	rest := strings.TrimPrefix(lowerID, prefix)
	basePart, eff := splitModelBaseAndEffort(rest)
	if basePart == "" || eff == "" {
		return "", "", false
	}
	if eff == "extra-high" {
		eff = "xhigh"
	}
	return basePart, eff, true
}

func (r *modelRegistry) activeOptionsLocked(isCLI bool) []ModelOption {
	if isCLI && len(r.rawOptions) > 0 {
		return r.rawOptions
	}
	return r.options
}

func (r *modelRegistry) bestLiveNativeOrchOptionLocked(family string, isCLI bool) (ModelOption, bool) {
	opts := r.activeOptionsLocked(isCLI)
	var native []ModelOption
	for _, opt := range opts {
		if opt.Provider != "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
			continue
		}
		if !r.isSendableEnumLocked(opt.Enum) {
			continue
		}
		native = append(native, opt)
	}
	if len(native) == 0 {
		return ModelOption{}, false
	}
	if fam := strings.ToLower(strings.TrimSpace(family)); fam != "" {
		for _, opt := range native {
			if bareOrchestratorAnchorFamily(opt.ID) == fam || bareOrchestratorAnchorFamily(opt.Enum) == fam {
				return opt, true
			}
		}
		return ModelOption{}, false
	}
	for _, want := range preferredDefaults["orchestrator"] {
		for _, opt := range native {
			if strings.EqualFold(opt.ID, want) {
				return opt, true
			}
		}
	}
	return native[0], true
}

func (r *modelRegistry) resolveSendableOrchestratorLocked(req, baseEnum string, isCLI bool) resolvedSendModel {
	lower := strings.ToLower(req)
	useSynthetic := !isCLI && len(r.orchSpecs) > 0

	if useSynthetic {
		// Exact hit in live orchSpecs with both planner and executor verified sendable.
		if spec, ok := r.orchSpecs[lower]; ok {
			if r.isSendableEnumLocked(spec.PlannerEnum) && r.isSendableExecutorEnumLocked(spec.ExecutionEnum) {
				return resolvedSendModel{
					Enum:          normalizeLegacyEnum(spec.PlannerEnum),
					CanonicalName: spec.ID,
					Requested:     req,
				}
			}
		}

		// Bare anchor expanded onto live orchSpecs (normal Desktop behavior, not a downgrade).
		if fam := bareOrchestratorAnchorFamily(req); fam != "" {
			if spec, ok := r.bestLiveOrchSpecLocked(fam, ""); ok {
				return resolvedSendModel{
					Enum:          normalizeLegacyEnum(spec.PlannerEnum),
					CanonicalName: spec.ID,
					Requested:     req,
				}
			}
		}
	} else {
		// Server-managed native Orchestrator mode (Antigravity CLI or Desktop without Mendel
		// custom Orchestrator selection): allow live bare/native Orchestrator rows verbatim so
		// upstream language_server routes via its built-in server profile (e.g. M537 -> M669).
		reqFam := bareOrchestratorAnchorFamily(req)
		for _, opt := range r.activeOptionsLocked(isCLI) {
			if opt.Provider != "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
				continue
			}
			if !r.isSendableEnumLocked(opt.Enum) {
				continue
			}
			if strings.EqualFold(opt.ID, req) ||
				(baseEnum != "" && opt.Enum == baseEnum) ||
				(reqFam != "" && (bareOrchestratorAnchorFamily(opt.ID) == reqFam || bareOrchestratorAnchorFamily(opt.Enum) == reqFam)) {
				return resolvedSendModel{
					Enum:          normalizeLegacyEnum(opt.Enum),
					CanonicalName: opt.ID,
					Requested:     req,
				}
			}
		}
	}

	// Downgrade path: try nearest live Orchestrator first.
	family, effort, isSynth := parseSyntheticOrchestratorSlug(lower)
	if !isSynth {
		family = bareOrchestratorAnchorFamily(req)
	}
	if useSynthetic {
		if spec, ok := r.bestLiveOrchSpecLocked(family, effort); ok {
			return resolvedSendModel{
				Enum:          normalizeLegacyEnum(spec.PlannerEnum),
				CanonicalName: spec.ID,
				Downgraded:    true,
				Reason:        "orchestrator_unavailable",
				Requested:     req,
			}
		}
		if spec, ok := r.bestLiveOrchSpecLocked("", ""); ok {
			return resolvedSendModel{
				Enum:          normalizeLegacyEnum(spec.PlannerEnum),
				CanonicalName: spec.ID,
				Downgraded:    true,
				Reason:        "orchestrator_unavailable",
				Requested:     req,
			}
		}
	} else {
		// Smoothly map cached synthetic Orchestrator+effort IDs (e.g. gemini-pro-orchestrator-neon-high)
		// to the live native server-managed Orchestrator row (e.g. gemini-pro-orchestrator-neon / M537).
		reason := "orchestrator_unavailable"
		if isCLI && isSynth {
			reason = "cli_server_managed_orchestrator"
		}
		if opt, ok := r.bestLiveNativeOrchOptionLocked(family, isCLI); ok {
			return resolvedSendModel{
				Enum:          normalizeLegacyEnum(opt.Enum),
				CanonicalName: opt.ID,
				Downgraded:    true,
				Reason:        reason,
				Requested:     req,
			}
		}
		if opt, ok := r.bestLiveNativeOrchOptionLocked("", isCLI); ok {
			return resolvedSendModel{
				Enum:          normalizeLegacyEnum(opt.Enum),
				CanonicalName: opt.ID,
				Downgraded:    true,
				Reason:        reason,
				Requested:     req,
			}
		}
	}

	// Account has no live Orchestrator access: fall back to the same underlying model family.
	hintID, hintProvider := orchestratorFamilyToRegularHint(family, effort)
	if fbID, fbEnum := r.fallbackRegularModelLocked(hintID, "", hintProvider); fbEnum != "" {
		return resolvedSendModel{
			Enum:          normalizeLegacyEnum(fbEnum),
			CanonicalName: fbID,
			Downgraded:    true,
			Reason:        "orchestrator_unavailable",
			Requested:     req,
		}
	}

	return resolvedSendModel{
		Enum:          normalizeLegacyEnum(baseEnum),
		CanonicalName: req,
		Requested:     req,
	}
}

func orchestratorFamilyToRegularHint(family, effort string) (hintID, provider string) {
	eff := effort
	if eff == "" {
		eff = "high"
	}
	switch strings.ToLower(strings.TrimSpace(family)) {
	case "neon", "carbon", "argon", "hydrogen":
		return "gemini-4-" + strings.ToLower(family) + "-" + eff, "gemini"
	case "helium":
		return "gemini-helium-" + eff, "gemini"
	case "opus-5-5", "sonnet-5-5":
		return "claude-" + strings.ToLower(family) + "-" + eff, "claude"
	default:
		return "", "gemini"
	}
}

func effortFallbackOrder(requested string) []string {
	switch strings.ToLower(strings.TrimSpace(requested)) {
	case "ultra":
		return []string{"max", "xhigh", "high", "medium", "low", "minimal", "none"}
	case "max":
		return []string{"xhigh", "high", "ultra", "medium", "low", "minimal", "none"}
	case "xhigh", "extra-high", "extra":
		return []string{"high", "max", "medium", "ultra", "low", "minimal", "none"}
	case "high":
		return []string{"medium", "xhigh", "max", "low", "ultra", "minimal", "none"}
	case "medium", "med":
		return []string{"high", "low", "xhigh", "minimal", "max", "ultra", "none"}
	case "low":
		return []string{"medium", "minimal", "high", "none", "xhigh", "max", "ultra"}
	case "minimal", "min":
		return []string{"low", "none", "medium", "high", "xhigh", "max", "ultra"}
	case "none":
		return []string{"minimal", "low", "medium", "high", "xhigh", "max", "ultra"}
	default:
		return []string{"high", "medium", "xhigh", "max", "ultra", "low", "minimal", "none"}
	}
}

func normalizeEffortToken(eff string) string {
	switch strings.ToLower(strings.TrimSpace(eff)) {
	case "extra-high", "extra":
		return "xhigh"
	case "med":
		return "medium"
	case "min":
		return "minimal"
	default:
		return strings.ToLower(strings.TrimSpace(eff))
	}
}

func (r *modelRegistry) bestLiveOrchSpecLocked(family, requestedEffort string) (orchestratorSpec, bool) {
	if len(r.orchSpecs) == 0 {
		return orchestratorSpec{}, false
	}
	if fam := strings.ToLower(strings.TrimSpace(family)); fam != "" {
		for _, eff := range effortFallbackOrder(requestedEffort) {
			if spec, ok := r.orchSpecs["gemini-pro-orchestrator-"+fam+"-"+eff]; ok {
				if r.isSendableEnumLocked(spec.PlannerEnum) && r.isSendableExecutorEnumLocked(spec.ExecutionEnum) {
					return spec, true
				}
			}
		}
		return orchestratorSpec{}, false
	}
	for _, want := range preferredDefaults["orchestrator"] {
		if spec, ok := r.orchSpecs[strings.ToLower(want)]; ok {
			if r.isSendableEnumLocked(spec.PlannerEnum) && r.isSendableExecutorEnumLocked(spec.ExecutionEnum) {
				return spec, true
			}
		}
	}
	for _, opt := range r.options {
		if opt.Provider != "orchestrator" {
			continue
		}
		if spec, ok := r.orchSpecs[strings.ToLower(opt.ID)]; ok {
			if r.isSendableEnumLocked(spec.PlannerEnum) && r.isSendableExecutorEnumLocked(spec.ExecutionEnum) {
				return spec, true
			}
		}
	}
	return orchestratorSpec{}, false
}

func (r *modelRegistry) isSendableEnumLocked(enum string) bool {
	ok, _ := r.checkSendableEnumLocked(enum, "")
	return ok
}

func (r *modelRegistry) isSendableExecutorEnumLocked(enum string) bool {
	ok, _ := r.checkSendableExecutorEnumLocked(enum)
	return ok
}

func (r *modelRegistry) checkSendableExecutorEnumLocked(enum string) (bool, string) {
	if ok, _ := r.checkSendableEnumLocked(enum, ""); ok {
		return true, ""
	}
	norm := normalizeLegacyEnum(strings.TrimSpace(enum))
	if norm == "" {
		return false, "empty_enum"
	}
	for _, opt := range r.orchExecutorOptions {
		if normalizeLegacyEnum(strings.TrimSpace(opt.Enum)) == norm &&
			!r.unavailableIDs[strings.ToLower(strings.TrimSpace(opt.ID))] &&
			!isUnavailableModelTag(opt.Tag) {
			return true, ""
		}
	}
	return r.checkSendableEnumLocked(enum, "")
}

func (r *modelRegistry) checkSendableEnumLocked(enum, reqID string) (bool, string) {
	norm := normalizeLegacyEnum(strings.TrimSpace(enum))
	if norm == "" {
		return false, "empty_enum"
	}
	if reqID != "" && !strings.HasPrefix(reqID, "MODEL_") {
		if r.unavailableIDs[strings.ToLower(strings.TrimSpace(reqID))] {
			return false, "marked_unavailable"
		}
	}
	// Only models present in the live selectable catalog (r.options / r.rawOptions) are
	// sendable on the active account. Non-curated, non-recommended, or plan-gated models
	// remain in r.byEnum strictly for historical display-name lookups and must downgrade.
	for _, list := range [][]ModelOption{r.options, r.rawOptions} {
		for _, opt := range list {
			if normalizeLegacyEnum(strings.TrimSpace(opt.Enum)) != norm {
				continue
			}
			if r.unavailableIDs[strings.ToLower(strings.TrimSpace(opt.ID))] || isUnavailableModelTag(opt.Tag) {
				return false, "marked_unavailable"
			}
			return true, ""
		}
	}
	if opt, ok := r.byEnum[norm]; ok && strings.TrimSpace(opt.Enum) != "" {
		if r.unavailableIDs[strings.ToLower(strings.TrimSpace(opt.ID))] || isUnavailableModelTag(opt.Tag) {
			return false, "marked_unavailable"
		}
	}
	return false, "not_in_live_models"
}

// selectableOptionSignature returns a deterministic fingerprint of the active selectable model IDs
// so reactive rechecks can detect tier/model-gate changes even if GetUserStatus.userTier lags.
func (r *modelRegistry) selectableOptionSignature(isCLI bool) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	opts := r.activeOptionsLocked(isCLI)
	if len(opts) == 0 {
		return ""
	}
	ids := make([]string, 0, len(opts))
	for _, opt := range opts {
		if id := strings.ToLower(strings.TrimSpace(opt.ID)); id != "" {
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, ",")
}

// isModelUnavailableErrorText detects upstream errors indicating the requested model is not
// available or not entitled for the active account tier (e.g. after Pro -> Free downgrade).
// Generic rate-limit / quota exhaustion messages are intentionally excluded.
func isModelUnavailableErrorText(msg string) bool {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return false
	}
	for _, needle := range []string{
		"model unavailable",
		"model is unavailable",
		"model is not available",
		"model not available",
		"model not found",
		"unsupported model",
		"invalid model",
		"not eligible for this model",
		"not available on your",
		"not available for your",
		"requires a pro",
		"requires pro",
		"requires ultra",
		"requires a paid",
		"upgrade to pro",
		"upgrade your plan",
		"plan does not include",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}

func (r *modelRegistry) fallbackRegularModelLocked(hintID, hintEnum, hintProvider string) (id, enum string) {
	canon := strings.TrimSpace(hintID)
	if canon == "" && hintEnum != "" {
		if c, ok := enumToCanonicalMap[hintEnum]; ok {
			canon = c
		}
	}

	// 0. Exact hintID match among live selectable regular options (used when downgrading
	// from Orchestrator-X-high to regular X-high so we keep the exact requested effort).
	if canon != "" {
		for _, opt := range r.options {
			if opt.Provider == "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
				continue
			}
			if strings.EqualFold(opt.ID, canon) {
				return opt.ID, opt.Enum
			}
		}
	}

	// 1. Same model family (exact normalized effort first, then nearest effort tier among live selectable options).
	if base, eff := splitModelBaseAndEffort(canon); base != "" {
		if normEff := normalizeEffortToken(eff); normEff != "" {
			for _, opt := range r.options {
				if opt.Provider == "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
					continue
				}
				oBase, oEff := splitModelBaseAndEffort(opt.ID)
				if oBase == base && normalizeEffortToken(oEff) == normEff {
					return opt.ID, opt.Enum
				}
			}
		}
		for _, wantEff := range effortFallbackOrder(eff) {
			for _, opt := range r.options {
				if opt.Provider == "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
					continue
				}
				oBase, oEff := splitModelBaseAndEffort(opt.ID)
				if oBase == base && normalizeEffortToken(oEff) == wantEff {
					return opt.ID, opt.Enum
				}
			}
		}
		// Any remaining selectable option in the same family.
		for _, opt := range r.options {
			if opt.Provider == "orchestrator" || opt.Enum == "" || r.unavailableIDs[strings.ToLower(opt.ID)] {
				continue
			}
			if oBase, _ := splitModelBaseAndEffort(opt.ID); oBase == base {
				return opt.ID, opt.Enum
			}
		}
	}

	// 2. Same provider live default (Gemini stays Gemini, Claude stays Claude).
	prov := strings.ToLower(strings.TrimSpace(hintProvider))
	if prov == "" {
		prov = inferProviderHint(canon, hintEnum)
	}
	if prov != "" && prov != "orchestrator" && prov != "other" {
		if opt, ok := r.defaultRegularOptionForProviderLocked(prov); ok {
			return opt.ID, opt.Enum
		}
	}

	// 3. Global live default.
	return r.globalLiveRegularDefaultLocked()
}

func inferProviderHint(canonID, enum string) string {
	if isClaudeModelOrEnum(canonID) || isClaudeModelOrEnum(enum) {
		return "claude"
	}
	lower := strings.ToLower(canonID)
	if strings.Contains(lower, "gemini") {
		return "gemini"
	}
	for _, opt := range fallbackModels {
		if (canonID != "" && strings.EqualFold(opt.ID, canonID)) || (enum != "" && opt.Enum == enum) {
			if opt.Provider != "orchestrator" {
				return opt.Provider
			}
		}
	}
	return "gemini"
}

func (r *modelRegistry) defaultRegularOptionForProviderLocked(provider string) (ModelOption, bool) {
	if r.officialDef != "" {
		for _, opt := range r.options {
			if opt.ID == r.officialDef && opt.Provider == provider && opt.Provider != "orchestrator" && opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
				return opt, true
			}
		}
	}
	for _, want := range preferredDefaults[provider] {
		for _, opt := range r.options {
			if opt.Provider == provider && opt.ID == want && opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
				return opt, true
			}
		}
	}
	for _, opt := range r.options {
		if opt.Provider == provider && opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
			return opt, true
		}
	}
	return ModelOption{}, false
}

func (r *modelRegistry) globalLiveRegularDefaultLocked() (id, enum string) {
	if r.officialDef != "" {
		for _, opt := range r.options {
			if opt.ID == r.officialDef && opt.Provider != "orchestrator" && opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
				return opt.ID, opt.Enum
			}
		}
	}
	for _, prov := range []string{"gemini", "claude"} {
		if opt, ok := r.defaultRegularOptionForProviderLocked(prov); ok {
			return opt.ID, opt.Enum
		}
	}
	for _, opt := range r.options {
		if opt.Provider != "orchestrator" && opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
			return opt.ID, opt.Enum
		}
	}
	for _, opt := range r.options {
		if opt.Enum != "" && !r.unavailableIDs[strings.ToLower(opt.ID)] {
			return opt.ID, opt.Enum
		}
		if spec, ok := r.orchSpecs[strings.ToLower(opt.ID)]; ok && spec.PlannerEnum != "" {
			return spec.ID, spec.PlannerEnum
		}
	}
	return "", ""
}

// sanitizeCascadeConfigModelForSend inspects an existing cascadeConfig (for example loaded
// from a previous turn or queued before an account switch) and downgrades any unavailable
// planner/executor model enum against liveModels. No-op when liveModels is not live or all
// enums in cfgObj are already valid.
func sanitizeCascadeConfigModelForSend(cfgObj interface{}, cascadeID, source string) (patchedCfg interface{}, recordedModel string, changed bool) {
	return sanitizeCascadeConfigModelForSendMode(cfgObj, cascadeID, source, false)
}

func sanitizeCascadeConfigModelForSendMode(cfgObj interface{}, cascadeID, source string, isCLI bool) (patchedCfg interface{}, recordedModel string, changed bool) {
	cfgMap, ok := cfgObj.(map[string]interface{})
	if !ok || cfgMap == nil {
		return cfgObj, "", false
	}
	pCfg, ok := cfgMap["plannerConfig"].(map[string]interface{})
	if !ok || pCfg == nil {
		return cfgObj, "", false
	}

	planModel, _ := pCfg["planModel"].(string)
	planModel = strings.TrimSpace(planModel)
	reqModel := ""
	if rm, ok := pCfg["requestedModel"].(map[string]interface{}); ok && rm != nil {
		reqModel, _ = rm["model"].(string)
		reqModel = strings.TrimSpace(reqModel)
	}
	modelName, _ := pCfg["modelName"].(string)
	modelName = strings.TrimSpace(modelName)

	execModel := ""
	if pec, ok := pCfg["planExecuteConfig"].(map[string]interface{}); ok && pec != nil {
		execModel, _ = pec["executionModel"].(string)
		execModel = strings.TrimSpace(execModel)
		if strings.EqualFold(execModel, "MODEL_UNSPECIFIED") {
			execModel = ""
		}
	}

	primaryEnum := planModel
	if primaryEnum == "" {
		primaryEnum = reqModel
	}
	if primaryEnum == "" && execModel == "" {
		return cfgObj, "", false
	}

	liveModels.mu.RLock()
	if len(liveModels.options) == 0 && len(liveModels.rawOptions) == 0 {
		liveModels.mu.RUnlock()
		return cfgObj, "", false
	}
	allowSynth := !isCLI && len(liveModels.orchSpecs) > 0
	planOK := primaryEnum == ""
	reason := ""
	if primaryEnum != "" {
		planOK, reason = liveModels.checkSendableEnumLocked(primaryEnum, modelName)
	}
	execOK := execModel == ""
	if execModel != "" {
		if !allowSynth {
			// CLI / non-expanded upstream uses server-managed Orchestrator routing (e.g. M537 -> M669)
			// rather than client-injected planExecuteConfig.executionModel (e.g. M525).
			execOK = false
			if isCLI {
				reason = "cli_server_managed_orchestrator"
			} else {
				reason = "orchestrator_server_managed"
			}
		} else {
			var execReason string
			execOK, execReason = liveModels.checkSendableExecutorEnumLocked(execModel)
			if !execOK && reason == "" {
				reason = "config_executor_" + execReason
			}
		}
	}
	liveModels.mu.RUnlock()

	if planOK && execOK {
		return cfgObj, "", false
	}
	if reason == "" {
		reason = "config_model_unavailable"
	}

	hint := ""
	if execModel != "" {
		hint = extractOrchestratorIDFromConfig(cfgObj)
	}
	if hint == "" {
		hint = modelName
	}
	if hint == "" {
		hint = primaryEnum
	}

	res := liveModels.resolveSendableModelForUpstream(hint, isCLI)
	if res.Enum == "" {
		fallbackID := liveModels.defaultSendableModelID("")
		if fallbackID != "" {
			res = liveModels.resolveSendableModelForUpstream(fallbackID, isCLI)
		}
	}
	if res.Enum == "" {
		return cfgObj, "", false
	}

	patchedCfg = applyModelToCascadeConfigForMode(cfgObj, res.Enum, res.CanonicalName, allowSynth)
	recordedModel = effectiveCascadeModelName(patchedCfg, res.CanonicalName)
	slog.Warn("[Models] sanitized unavailable model in cascadeConfig before send",
		"source", source,
		"cascadeId", shortCascadeID(cascadeID),
		"originalPlanEnum", primaryEnum,
		"originalExecEnum", execModel,
		"resolvedModel", recordedModel,
		"resolvedEnum", res.Enum,
		"reason", reason,
	)
	return patchedCfg, recordedModel, true
}

func logModelDowngrade(source, cascadeID string, res resolvedSendModel) {
	if !res.Downgraded {
		return
	}
	slog.Warn("[Models] unavailable model downgraded before send",
		"source", source,
		"cascadeId", shortCascadeID(cascadeID),
		"requested", res.Requested,
		"resolvedModel", res.CanonicalName,
		"resolvedEnum", res.Enum,
		"reason", res.Reason,
	)
}
