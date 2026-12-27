package proxy

import (
	"encoding/json"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// extractAnsweredQuestionFromStep extracts a completed Q&A card from a CORTEX_STEP_TYPE_ASK_QUESTION step
// (or any step containing answered askQuestion / completedInteractions payloads), matching Desktop Antigravity.
func extractAnsweredQuestionFromStep(s TrajectoryStep, stepIdx int) *AnsweredQuestionItem {
	if s.Status == "CORTEX_STEP_STATUS_WAITING" || s.Status == "CORTEX_STEP_STATUS_PENDING" {
		return nil
	}
	var entries []AnsweredQuestionEntry
	hasAnyAnswer := false

	if s.AskQuestion != nil && len(s.AskQuestion.Questions) > 0 {
		for _, q := range s.AskQuestion.Questions {
			optByID := make(map[string]string, len(q.Options))
			for _, opt := range q.Options {
				id := strings.TrimSpace(opt.ID)
				if id != "" {
					optByID[id] = strings.TrimSpace(opt.Text)
				}
			}
			var answers []string
			seenAns := make(map[string]bool)
			for _, rawID := range q.SelectedOptionIDs {
				id := strings.TrimSpace(rawID)
				if id == "" {
					continue
				}
				label := optByID[id]
				if label == "" {
					label = id
				}
				if !seenAns[label] {
					seenAns[label] = true
					answers = append(answers, label)
				}
			}
			writeIn := strings.TrimSpace(q.WriteInResponse)
			if len(answers) > 0 || writeIn != "" {
				hasAnyAnswer = true
			}
			qText := strings.TrimSpace(q.Question)
			if qText != "" || len(answers) > 0 || writeIn != "" {
				entries = append(entries, AnsweredQuestionEntry{
					Question: qText,
					Answers:  answers,
					WriteIn:  writeIn,
				})
			}
		}
	}

	if !hasAnyAnswer && len(s.CompletedInteractions) > 0 {
		entries = nil
		for _, ci := range s.CompletedInteractions {
			if ci.Request == nil || ci.Request.AskQuestion == nil || ci.Response == nil || ci.Response.AskQuestion == nil {
				continue
			}
			qs := ci.Request.AskQuestion.Questions
			resps := ci.Response.AskQuestion.Responses
			for i, q := range qs {
				optByID := make(map[string]string, len(q.Options))
				for _, opt := range q.Options {
					id := strings.TrimSpace(opt.ID)
					if id != "" {
						optByID[id] = strings.TrimSpace(opt.Text)
					}
				}
				var answers []string
				var writeIn string
				if i < len(resps) {
					seenAns := make(map[string]bool)
					for _, rawID := range resps[i].SelectedOptionIDs {
						id := strings.TrimSpace(rawID)
						if id == "" {
							continue
						}
						label := optByID[id]
						if label == "" {
							label = id
						}
						if !seenAns[label] {
							seenAns[label] = true
							answers = append(answers, label)
						}
					}
					writeIn = strings.TrimSpace(resps[i].WriteInResponse)
				}
				if len(answers) > 0 || writeIn != "" {
					hasAnyAnswer = true
				}
				qText := strings.TrimSpace(q.Question)
				if qText != "" || len(answers) > 0 || writeIn != "" {
					entries = append(entries, AnsweredQuestionEntry{
						Question: qText,
						Answers:  answers,
						WriteIn:  writeIn,
					})
				}
			}
		}
	}

	if !hasAnyAnswer || len(entries) == 0 {
		return nil
	}
	return &AnsweredQuestionItem{
		StepIndex: stepIdx,
		Items:     entries,
	}
}

func answeredQuestionFallbackText(aq *AnsweredQuestionItem) string {
	if aq == nil || len(aq.Items) == 0 {
		return ""
	}
	var sb strings.Builder
	for i, item := range aq.Items {
		if i > 0 {
			sb.WriteString("\n\n")
		}
		if item.Question != "" {
			sb.WriteString("**")
			sb.WriteString(item.Question)
			sb.WriteString("**")
		}
		for _, ans := range item.Answers {
			if ans != "" {
				if sb.Len() > 0 {
					sb.WriteString("\n")
				}
				sb.WriteString(ans)
			}
		}
		if item.WriteIn != "" {
			if sb.Len() > 0 {
				sb.WriteString("\n")
			}
			sb.WriteString(item.WriteIn)
		}
	}
	return sb.String()
}

// formatArtifactTitle formats a markdown or HTML artifact file URI into a human-friendly Title Case title.
func formatArtifactTitle(uri string) string {
	clean := strings.TrimSpace(uri)
	if len(clean) >= len("file://") && strings.EqualFold(clean[:len("file://")], "file://") {
		rest := clean[len("file://"):]
		if len(rest) >= len("localhost/") && strings.EqualFold(rest[:len("localhost/")], "localhost/") {
			rest = rest[len("localhost"):]
		}
		clean = rest
	}
	if strings.Contains(clean, "%") {
		if unescaped, err := url.PathUnescape(clean); err == nil {
			clean = unescaped
		}
	}
	clean = strings.ReplaceAll(clean, "\\", "/")
	if clean == "" || strings.HasSuffix(clean, "/") {
		return ""
	}
	base := path.Base(clean)
	if base == "" || base == "." || base == "/" {
		return ""
	}
	ext := path.Ext(base)
	name := strings.TrimSuffix(base, ext)

	// Normalize underscores and hyphens to spaces
	name = strings.ReplaceAll(name, "_", " ")
	name = strings.ReplaceAll(name, "-", " ")

	lower := strings.ToLower(name)
	if lower == "implementation plan" {
		return "Implementation Plan"
	} else if lower == "walkthrough" {
		return "Walkthrough"
	}

	// Title-case words by full Unicode rune so multi-byte UTF-8 (e.g. CJK/emoji) is never byte-split.
	words := strings.Fields(name)
	for i, w := range words {
		r, size := utf8.DecodeRuneInString(w)
		if size > 0 && !(r == utf8.RuneError && size == 1) {
			words[i] = string(unicode.ToUpper(r)) + w[size:]
		}
	}
	res := strings.Join(words, " ")
	cleanedName := strings.Trim(res, " *_-#@!~`+=")
	if cleanedName == "" {
		return ""
	}
	return res
}

// isBrainArtifactURI reports whether a file URI points to an artifact within the brain directory.
func isBrainArtifactURI(uri string) bool {
	lower := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(uri)), "\\", "/")
	if lower == "" || strings.Contains(lower, "/scratch/") {
		return false
	}
	return strings.Contains(lower, "/brain/") ||
		strings.Contains(lower, ".gemini/antigravity/brain") ||
		strings.Contains(lower, ".gemini/antigravity-cli/brain") ||
		strings.Contains(lower, "/static/artifacts/")
}

// extractArtifactsFromStep parses any artifact files created/edited in a trajectory step.
func extractArtifactsFromStep(s TrajectoryStep) []ArtifactItem {
	var results []ArtifactItem
	seen := make(map[string]bool)

	addArtifact := func(uri, summary string, reqFeedback, userFacing bool, isExplicitArtifact bool) {
		uri = normalizeArtifactURI(uri)
		if uri == "" {
			return
		}
		dedupKey := normalizeURI(uri)
		if dedupKey == "" {
			dedupKey = uri
		}
		if seen[dedupKey] {
			return
		}
		lower := strings.ToLower(uri)
		if strings.Contains(lower, "/scratch/") {
			return
		}

		isMd := strings.HasSuffix(lower, ".md") || strings.HasSuffix(lower, ".markdown")
		isHTML := strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm")
		if !isMd && !isHTML {
			return
		}

		isBrain := isBrainArtifactURI(uri)
		// 严禁将非 brain 目录且非 upstream 明确标记的常规工作区工程代码/文档文件当作 Artifact！
		if !isBrain && !isExplicitArtifact {
			return
		}

		filePath := uriToFilePath(uri)
		hasDiskMeta := false
		if filePath != "" {
			metaPath := filePath + ".metadata.json"
			if meta, ok := readCachedArtifactMetadata(metaPath); ok {
				hasDiskMeta = true
				if summary == "" {
					summary = strings.TrimSpace(meta.Summary)
				}
				userFacing = meta.IsUserFacing()
				if meta.RequestFeedback {
					reqFeedback = true
				}
			}
		}

		// 标准内置产物（如 implementation_plan.md 或 walkthrough.md）若位于 brain 目录亦视作产物
		isStandardPlan := strings.HasSuffix(lower, "implementation_plan.md") || strings.HasSuffix(lower, "walkthrough.md")
		if !isExplicitArtifact && !hasDiskMeta && !isStandardPlan {
			return
		}

		// 桌面端核心规范：仅用户可见（UserFacing == true）的产物在界面中渲染气泡
		if !userFacing {
			return
		}

		title := formatArtifactTitle(uri)
		if title == "" {
			return
		}
		seen[dedupKey] = true
		results = append(results, ArtifactItem{
			URI:             uri,
			Title:           title,
			Summary:         summary,
			RequestFeedback: reqFeedback,
			UserFacing:      userFacing,
		})
	}

	if s.CodeAction != nil {
		ca := s.CodeAction
		uri := ""
		if ca.ActionResult != nil {
			if ca.ActionResult.Edit != nil && ca.ActionResult.Edit.AbsoluteURI != "" {
				uri = ca.ActionResult.Edit.AbsoluteURI
			} else if ca.ActionResult.AbsoluteURI != "" {
				uri = ca.ActionResult.AbsoluteURI
			}
		}
		if uri == "" && ca.ActionSpec != nil && ca.ActionSpec.CreateFile != nil && ca.ActionSpec.CreateFile.Path != nil {
			uri = ca.ActionSpec.CreateFile.Path.AbsoluteURI
		}
		summary := ""
		userFacing := true
		reqFeedback := false
		hasExplicitMeta := false
		if ca.ArtifactMetadata != nil {
			hasExplicitMeta = true
			summary = strings.TrimSpace(ca.ArtifactMetadata.Summary)
			if ca.ArtifactMetadata.UserFacing != nil {
				userFacing = *ca.ArtifactMetadata.UserFacing
			}
			reqFeedback = ca.ArtifactMetadata.RequestFeedback
		}
		isExplicit := ca.IsArtifactFile || hasExplicitMeta
		if isExplicit || isBrainArtifactURI(uri) {
			addArtifact(uri, summary, reqFeedback, userFacing, isExplicit)
		}
	}

	tcName := ""
	tcArgs := ""
	if s.ToolCall != nil {
		tcName = s.ToolCall.Name
		tcArgs = s.ToolCall.ArgumentsJson
	} else if s.Metadata.ToolCall != nil {
		tcName = s.Metadata.ToolCall.Name
		tcArgs = s.Metadata.ToolCall.ArgumentsJson
	}

	if (tcName == "write_to_file" || tcName == "replace_file_content" || tcName == "write_file" || tcName == "edit_file") && tcArgs != "" {
		var args struct {
			TargetFile       string `json:"TargetFile"`
			Path             string `json:"Path"`
			ArtifactMetadata *struct {
				Summary         string `json:"Summary"`
				RequestFeedback bool   `json:"RequestFeedback"`
				UserFacing      *bool  `json:"UserFacing"`
			} `json:"ArtifactMetadata"`
		}
		if err := json.Unmarshal([]byte(tcArgs), &args); err == nil {
			target := strings.TrimSpace(args.TargetFile)
			if target == "" {
				target = strings.TrimSpace(args.Path)
			}
			if target != "" {
				summary := ""
				userFacing := true
				reqFeedback := false
				hasExplicitMeta := false
				if args.ArtifactMetadata != nil {
					hasExplicitMeta = true
					summary = strings.TrimSpace(args.ArtifactMetadata.Summary)
					if args.ArtifactMetadata.UserFacing != nil {
						userFacing = *args.ArtifactMetadata.UserFacing
					}
					reqFeedback = args.ArtifactMetadata.RequestFeedback
				}
				if hasExplicitMeta || isBrainArtifactURI(target) {
					addArtifact(target, summary, reqFeedback, userFacing, hasExplicitMeta)
				}
			}
		}
	}

	return results
}

var (
	markdownFileLinkRegex    = regexp.MustCompile(`(?i)\[([^\]]+)\]\(((?:file://)?(/[^\s\)><\*` + "`" + `]+\.(?:md|markdown)))\)`)
	systemMessageIntroRegex  = regexp.MustCompile(`(?is)The following is a <SYSTEM_MESSAGE> not actually sent by the user.*?(?:<SYSTEM_MESSAGE>|\z)`)
	systemMessageTagRegex    = regexp.MustCompile(`(?is)<SYSTEM_MESSAGE>.*?</SYSTEM_MESSAGE>`)
	backgroundTaskIDRegex    = regexp.MustCompile(`(?i)with task id:\s*"?([^\s"',.;\)\]]+)"?`)
	taskCompletedNoticeRegex = regexp.MustCompile(`(?i)Task id\s+"([^"]+)"\s+(?:finished|was cancel(?:ed|led)|completed|failed)\s+with result:`)
)

// CleanInternalSystemMessage removes internal system/task protocol messages (<SYSTEM_MESSAGE>...</SYSTEM_MESSAGE>)
// and returns user-visible content. If the text consists solely of internal notifications, it returns an empty string.
func CleanInternalSystemMessage(text string) string {
	t := strings.TrimSpace(text)
	if t == "" {
		return ""
	}

	cleaned := t
	if strings.Contains(t, "SYSTEM_MESSAGE") || strings.Contains(t, "system_message") {
		// 1. Remove standard system notification preamble first (before stripping <SYSTEM_MESSAGE> tags)
		cleaned = systemMessageIntroRegex.ReplaceAllString(t, "")
		// 2. Remove closed <SYSTEM_MESSAGE>...</SYSTEM_MESSAGE> blocks
		cleaned = systemMessageTagRegex.ReplaceAllString(cleaned, "")
		cleaned = strings.TrimSpace(cleaned)
	}

	// 3. If nothing left or only leftover closing/opening tags
	if cleaned == "" || cleaned == "</SYSTEM_MESSAGE>" || cleaned == "<SYSTEM_MESSAGE>" {
		return ""
	}

	// 4. If text starts with unclosed <SYSTEM_MESSAGE> or preamble remnant
	if strings.HasPrefix(cleaned, "<SYSTEM_MESSAGE>") || strings.HasPrefix(cleaned, "The following is a <SYSTEM_MESSAGE>") {
		return ""
	}

	// 5. Unwrapped protocol headers: "[Message] timestamp=... sender=... priority=MESSAGE_PRIORITY_..."
	if strings.HasPrefix(cleaned, "[Message]") && strings.Contains(cleaned, "priority=MESSAGE_PRIORITY_") {
		return ""
	}

	// 6. Task completion notice: Task id "..." finished with result:
	if strings.HasPrefix(cleaned, "Task id \"") && strings.Contains(cleaned, "finished with result:") {
		return ""
	}

	return cleaned
}

// IsInternalSystemMessage reports whether the non-empty text is solely internal system protocol communication.
func IsInternalSystemMessage(text string) bool {
	t := strings.TrimSpace(text)
	if t == "" {
		return false
	}
	return CleanInternalSystemMessage(t) == ""
}

// extractArtifactsFromText scans response text for markdown links pointing to markdown artifact files.
// Desktop client parity: only true brain artifacts with valid on-disk user-facing metadata are extracted.
// Regular workspace code/doc links (e.g. docs/foo.md) are strictly excluded from artifact cards.
func extractArtifactsFromText(text string) []ArtifactItem {
	if !strings.Contains(text, "](") || (!strings.Contains(text, ".md") && !strings.Contains(text, ".MD") && !strings.Contains(text, ".markdown") && !strings.Contains(text, ".MARKDOWN")) {
		return nil
	}
	var results []ArtifactItem
	matches := markdownFileLinkRegex.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		rawPath := m[2]
		uri := rawPath
		if !strings.HasPrefix(uri, "file://") && filepath.IsAbs(rawPath) {
			uri = "file://" + uri
		}
		lower := strings.ToLower(uri)
		if strings.Contains(lower, "/scratch/") {
			continue
		}

		// 必须是 brain 目录下的产物路径，严禁将项目工作区普通文档当做 Artifact
		if !isBrainArtifactURI(uri) {
			continue
		}

		filePath := uriToFilePath(uri)
		metaPath := filePath + ".metadata.json"
		meta, hasMeta := readCachedArtifactMetadata(metaPath)
		if !hasMeta {
			// 只有标准内置 plan/walkthrough 允许在无独立 metadata 文件时被识别
			isStandardPlan := strings.HasSuffix(lower, "implementation_plan.md") || strings.HasSuffix(lower, "walkthrough.md")
			if !isStandardPlan {
				continue
			}
			title := formatArtifactTitle(uri)
			if title == "" {
				continue
			}
			results = append(results, ArtifactItem{
				URI:        uri,
				Title:      title,
				UserFacing: true,
			})
			continue
		}

		if !meta.IsUserFacing() {
			continue
		}

		title := formatArtifactTitle(uri)
		if title == "" {
			continue
		}
		results = append(results, ArtifactItem{
			URI:             uri,
			Title:           title,
			Summary:         strings.TrimSpace(meta.Summary),
			RequestFeedback: meta.RequestFeedback,
			UserFacing:      meta.IsUserFacing(),
		})
	}
	return results
}

// trajectoryStartedAt returns the creation time of the first step that carries one, i.e. when the
// conversation was started. Empty when no step has a timestamp.
func trajectoryStartedAt(steps []TrajectoryStep) string {
	for _, s := range steps {
		if s.Metadata.CreatedAt != "" {
			if _, err := parseTime(s.Metadata.CreatedAt); err == nil {
				return s.Metadata.CreatedAt
			}
		}
	}
	return ""
}

// generatorModelOf returns the id and display name of the model that produced a step.
func generatorModelOf(s TrajectoryStep) (id, name string) {
	enum := strings.TrimSpace(s.Metadata.GeneratorModel)
	if enum == "" {
		return "", ""
	}
	id = canonicalModelName(enum)
	if id == enum && strings.HasPrefix(enum, "MODEL_") && liveModels.idForEnum(enum) == "" {
		// 解析不出可读 id（注册表尚未就绪或未知枚举）：不暴露裸枚举，客户端回退到会话模型
		return "", ""
	}
	return id, liveModels.displayName(id)
}

// trajectoryDuration formats the span between the first and last parseable step timestamps.
func trajectoryDuration(steps []TrajectoryStep) string {
	duration := "0秒"
	if len(steps) > 0 {
		var firstTime, lastTime time.Time
		for _, s := range steps {
			if s.Metadata.CreatedAt != "" {
				if t, err := parseTime(s.Metadata.CreatedAt); err == nil {
					firstTime = t
					break
				}
			}
		}
		for i := len(steps) - 1; i >= 0; i-- {
			if steps[i].Metadata.CreatedAt != "" {
				if t, err := parseTime(steps[i].Metadata.CreatedAt); err == nil {
					lastTime = t
					break
				}
			}
		}
		if !firstTime.IsZero() && !lastTime.IsZero() {
			diff := int(lastTime.Sub(firstTime).Seconds())
			duration = formatDuration(diff)
		}
	}
	return duration
}

// resolveActiveModel determines the active model name and cascade config. An explicitly
// recorded model (SetCascadeModel) wins unless a later completed regular turn supersedes it;
// otherwise the newest valid executor config is used.
// Side effect: remembers the newest valid config via SetLastKnownCascadeConfig.
func resolveActiveModel(rawResp *upstreamTrajectoryResp) (string, json.RawMessage) {
	return resolveActiveModelForMode(rawResp, liveModels.allowsSyntheticOrchestrator())
}

func resolveActiveModelForMode(rawResp *upstreamTrajectoryResp, allowSyntheticOrch bool) (string, json.RawMessage) {
	var activeConfig json.RawMessage
	var activeModel string
	recordedModel := false
	recordedConfig := false
	recordedPlanExec := false
	collapseOrchToBareAnchor := func(candidate string) string {
		if isBareOrchestratorAnchor(candidate) {
			if anchorID, _, ok := bareOrchestratorAnchorOption(bareOrchestratorAnchorFamily(candidate)); ok {
				return anchorID
			}
			return canonicalModelName(candidate)
		}
		if fam, _, isSynth := parseSyntheticOrchestratorSlug(strings.ToLower(strings.TrimSpace(candidate))); isSynth {
			if anchorID, _, ok := bareOrchestratorAnchorOption(fam); ok {
				return anchorID
			}
		}
		return ""
	}
	if cid := rawResp.Trajectory.CascadeID; cid != "" {
		reconcileRegularModel(rawResp)
		if recModel, recCfg := GetCascadeModel(cid); recModel != "" {
			recordedModel = true
			if isBareOrchestratorAnchor(recModel) {
				if allowSyntheticOrch {
					if spec, ok := resolveBareOrchestratorAnchorSpec(recModel); ok {
						activeModel = spec.ID
					} else {
						activeModel = canonicalModelName(recModel)
					}
				} else {
					activeModel = collapseOrchToBareAnchor(recModel)
				}
			} else if !allowSyntheticOrch && isSyntheticOrchestratorID(recModel) {
				if bare := collapseOrchToBareAnchor(recModel); bare != "" {
					activeModel = bare
				} else {
					activeModel = canonicalModelName(recModel)
				}
			} else {
				activeModel = canonicalModelName(recModel)
			}
			if len(recCfg) > 0 {
				activeConfig = stripPermissionFieldsFromCascadeConfigBytes(recCfg)
				recordedConfig = true
			}
			if allowSyntheticOrch {
				recordedPlanExec = isSyntheticOrchestratorID(activeModel) || isBareOrchestratorAnchor(activeModel)
				if !recordedPlanExec && len(activeConfig) > 0 {
					var recCfgObj interface{}
					if json.Unmarshal(activeConfig, &recCfgObj) == nil && cascadeConfigHasPlanExecute(recCfgObj) {
						recordedPlanExec = true
					}
				}
			}
		}
	}

	annPlanExec := rawResp.Trajectory.Annotations != nil && rawResp.Trajectory.Annotations.PlanExecute
	sawPlanExec := annPlanExec
	if recordedModel {
		sawPlanExec = recordedPlanExec
	}
	var fallbackRegularModel string
	var fallbackPlanExecConfig json.RawMessage
	var latestAnyConfig json.RawMessage
	latestChecked := false
	latestIsRegular := false

	for i := len(rawResp.Trajectory.ExecutorMetadatas) - 1; i >= 0; i-- {
		cfg := rawResp.Trajectory.ExecutorMetadatas[i].CascadeConfig
		if len(cfg) == 0 || string(cfg) == "null" || string(cfg) == "{}" {
			continue
		}
		cleanedCfg := stripPermissionFieldsFromCascadeConfigBytes(cfg)
		if len(latestAnyConfig) == 0 {
			latestAnyConfig = cleanedCfg
		}
		if activeModel != "" && len(activeConfig) > 0 {
			break
		}
		if recordedModel && !recordedPlanExec {
			// Explicitly recorded non-Orchestrator model (or server-managed bare anchor on CLI)
			// without cached config: take the newest sanitized config and stop before older turns.
			activeConfig = latestAnyConfig
			break
		}
		var cfgMap map[string]interface{}
		if err := json.Unmarshal(cfg, &cfgMap); err != nil {
			continue
		}
		hasPlanExec := cascadeConfigHasPlanExecute(cfgMap)
		if !latestChecked {
			latestChecked = true
			if !annPlanExec && !hasPlanExec && !recordedPlanExec {
				latestIsRegular = true
			}
		}
		if hasPlanExec && !latestIsRegular {
			sawPlanExec = true
			if len(fallbackPlanExecConfig) == 0 {
				fallbackPlanExecConfig = cleanedCfg
			}
		}
		if activeModel != "" {
			if sawPlanExec && len(fallbackPlanExecConfig) > 0 {
				activeConfig = fallbackPlanExecConfig
				break
			}
			continue
		}
		p, ok := cfgMap["plannerConfig"].(map[string]interface{})
		if !ok {
			continue
		}
		mn, _ := p["modelName"].(string)
		pm, _ := p["planModel"].(string)
		if pm == "" {
			if rm, ok := p["requestedModel"].(map[string]interface{}); ok {
				pm, _ = rm["model"].(string)
			}
		}
		// Never let an internal server-managed Orchestrator worker sub-step (M669 /
		// gemini-flash-worker-agy) shadow an earlier bare Orchestrator planner turn (M537).
		if isOrchestratorWorkerModel(pm) || isOrchestratorWorkerModel(mn) {
			if fallbackRegularModel == "" {
				if mn != "" {
					fallbackRegularModel = canonicalModelName(mn)
				} else if pm != "" {
					fallbackRegularModel = canonicalModelName(pm)
				}
			}
			continue
		}
		if (hasPlanExec || sawPlanExec) && !latestIsRegular {
			if !allowSyntheticOrch {
				if bare := collapseOrchToBareAnchor(mn); bare != "" {
					activeModel = bare
				} else if bare := collapseOrchToBareAnchor(pm); bare != "" {
					activeModel = bare
				} else if pm != "" {
					if orchID := staticOrchestratorIDForPlannerEnum(pm); orchID != "" {
						if bare := collapseOrchToBareAnchor(orchID); bare != "" {
							activeModel = bare
						}
					}
				}
				if activeModel != "" {
					activeConfig = latestAnyConfig
					break
				}
				continue
			}
			if mn != "" && isSyntheticOrchestratorID(mn) {
				activeModel = canonicalModelName(mn)
			} else if pm != "" {
				if orchID := staticOrchestratorIDForPlannerEnum(pm); orchID != "" {
					activeModel = orchID
				} else if mn != "" {
					if spec, ok := resolveOrchestratorSpec(mn); ok {
						activeModel = spec.ID
					}
				}
			} else if mn != "" {
				if spec, ok := resolveOrchestratorSpec(mn); ok {
					activeModel = spec.ID
				}
			}
			// If this entry belongs to a Plan & Execute cascade (e.g. an executor sub-step
			// carrying the hydrogen worker enum) and did not yield a synthetic Orchestrator
			// ID, keep scanning earlier ExecutorMetadatas rather than collapsing to a
			// non-Orchestrator model.
			if activeModel != "" && len(activeConfig) == 0 && len(fallbackPlanExecConfig) > 0 {
				activeConfig = fallbackPlanExecConfig
			}
		} else {
			if !allowSyntheticOrch {
				if bare := collapseOrchToBareAnchor(mn); bare != "" {
					activeModel = bare
					activeConfig = latestAnyConfig
					break
				}
				if bare := collapseOrchToBareAnchor(pm); bare != "" {
					activeModel = bare
					activeConfig = latestAnyConfig
					break
				}
			}
			if fallbackRegularModel == "" {
				if mn != "" {
					fallbackRegularModel = canonicalModelName(mn)
				} else if pm != "" {
					fallbackRegularModel = canonicalModelName(pm)
				}
			}
			activeModel = fallbackRegularModel
			if activeModel != "" {
				activeConfig = latestAnyConfig
				break
			}
		}
	}

	if rawResp.Trajectory.CascadeID != "" {
		if rawResp.Trajectory.Annotations != nil {
			SetCascadePlanExecuteSynced(rawResp.Trajectory.CascadeID, rawResp.Trajectory.Annotations.PlanExecute)
		}
		if sawPlanExec && allowSyntheticOrch {
			SetCascadePlanExecute(rawResp.Trajectory.CascadeID, true)
		} else if latestIsRegular || !allowSyntheticOrch {
			SetCascadePlanExecute(rawResp.Trajectory.CascadeID, false)
		}
	}
	if activeModel == "" {
		if sawPlanExec {
			if allowSyntheticOrch {
				activeModel = defaultOrchestratorModelID()
			} else {
				activeModel = "gemini-pro-orchestrator-neon"
			}
		} else {
			activeModel = fallbackRegularModel
		}
	}
	if len(activeConfig) == 0 {
		if sawPlanExec && allowSyntheticOrch && len(fallbackPlanExecConfig) > 0 {
			activeConfig = fallbackPlanExecConfig
		} else if len(latestAnyConfig) > 0 {
			activeConfig = latestAnyConfig
		}
	}
	if !recordedConfig && len(activeConfig) > 0 {
		SetLastKnownCascadeConfig(activeConfig)
	}
	return activeModel, activeConfig
}

// modelDisplayNameFor maps a model name to its short vendor label (Claude/Gemini/GPT) or the name itself.
func modelDisplayNameFor(activeModel string) string {
	modelDisplayName := ""
	if activeModel != "" {
		lower := strings.ToLower(activeModel)
		if isClaudeModelOrEnum(activeModel) {
			modelDisplayName = "Claude"
		} else if strings.Contains(lower, "orch") {
			modelDisplayName = "Orchestrator"
		} else if strings.Contains(lower, "gemini") {
			modelDisplayName = "Gemini"
		} else if strings.Contains(lower, "gpt") {
			modelDisplayName = "GPT"
		} else {
			modelDisplayName = activeModel
		}
	}
	return modelDisplayName
}

// resolveTrajectoryTitle picks the title from annotations, summary, the on-disk annotation file,
// an authoritative cached title, or the first user prompt, and remembers it in the cascade title cache.
func resolveTrajectoryTitle(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep) string {
	return resolveTrajectoryTitleWithOrigin(rawResp, steps, nil)
}

func resolveTrajectoryTitleWithOrigin(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep, branchOrigin *SideQuestionOrigin) string {
	title := ""
	isFallback := false
	isSide := branchOrigin != nil && branchOrigin.IsSideQuestion
	if isSide {
		if entry, ok := defaultBtwTracker.getSide(rawResp.Trajectory.CascadeID); ok {
			if t := strings.TrimSpace(firstNonEmpty(entry.Title, entry.Question)); t != "" && t != "未命名会话" {
				title = t
			}
		}
	}
	if title == "" {
		if rawResp.Trajectory.Annotations != nil && rawResp.Trajectory.Annotations.Title != "" {
			title = rawResp.Trajectory.Annotations.Title
		} else if rawResp.Trajectory.Summary != "" {
			title = rawResp.Trajectory.Summary
		}
	}

	if title == "" || title == "未命名会话" {
		if t := readAnnotationTitle(rawResp.Trajectory.CascadeID); t != "" && t != "未命名会话" {
			title = t
		}
	}

	if title == "" || title == "未命名会话" {
		if t := getAuthoritativeCachedCascadeTitle(rawResp.Trajectory.CascadeID); t != "" {
			title = t
		}
	}

	if title == "" || title == "未命名会话" {
		startIdx := 0
		if isSide && branchOrigin.ForkStepIndex >= 0 {
			startIdx = branchOrigin.ForkStepIndex + 1
		}
		for i := startIdx; i < len(steps); i++ {
			s := steps[i]
			if s.Type == "CORTEX_STEP_TYPE_USER_INPUT" {
				if t := extractTitleFromUserInput(s); t != "" && t != "未命名会话" {
					title = t
					isFallback = true
					break
				}
			}
		}
	}

	if title != "" && title != "未命名会话" && rawResp.Trajectory.CascadeID != "" {
		if isFallback {
			setCachedCascadeTitleFallback(rawResp.Trajectory.CascadeID, title)
		} else {
			setCachedCascadeTitle(rawResp.Trajectory.CascadeID, title)
		}
	}
	return title
}

// collectApprovedArtifacts gathers artifact URIs the user already approved anywhere in the
// conversation (via structured artifact comments or the system approval text).
func collectApprovedArtifacts(steps []TrajectoryStep) map[string]bool {
	approvedArtifacts := make(map[string]bool)
	for _, s := range steps {
		if s.Type == "CORTEX_STEP_TYPE_USER_INPUT" && s.UserInput != nil {
			for _, ac := range s.UserInput.ArtifactComments {
				if ac.ArtifactURI != "" && isArtifactApproval(ac.ApprovalStatus) {
					approvedArtifacts[ac.ArtifactURI] = true
					approvedArtifacts[normalizeURI(ac.ArtifactURI)] = true
				}
			}
			text := s.UserInput.UserResponse
			if text == "" && len(s.UserInput.Items) > 0 {
				text = s.UserInput.Items[0].Text
			}
			trimmed := strings.TrimSpace(text)
			if strings.Contains(trimmed, "The user has approved this document") && strings.HasPrefix(trimmed, "Comments on artifact URI:") {
				firstLine := strings.Split(trimmed, "\n")[0]
				uri := strings.TrimSpace(strings.TrimPrefix(firstLine, "Comments on artifact URI:"))
				if uri != "" {
					approvedArtifacts[uri] = true
					approvedArtifacts[normalizeURI(uri)] = true
				}
			}
		}
	}
	return approvedArtifacts
}

// LastUserInputIndex returns the index of the latest USER_INPUT step, or -1 if there is none.
func LastUserInputIndex(steps []TrajectoryStep) int {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Type == "CORTEX_STEP_TYPE_USER_INPUT" {
			return i
		}
	}
	return -1
}

// lastUserInputIndex returns the index of the latest USER_INPUT step, or -1 if there is none.
func lastUserInputIndex(steps []TrajectoryStep) int {
	return LastUserInputIndex(steps)
}
