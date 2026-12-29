package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

// BtwSideQuestionEntry stores metadata about a /btw side-question cascade linked to a parent chat.
type BtwSideQuestionEntry struct {
	CascadeID       string `json:"cascadeId"`
	ParentCascadeID string `json:"parentCascadeId"`
	Title           string `json:"title"`
	Question        string `json:"question"`
	Quote           string `json:"quote,omitempty"`
	Status          string `json:"status,omitempty"`
	CreatedAt       string `json:"createdAt,omitempty"`
	ForkStepIndex   *int   `json:"forkStepIndex,omitempty"`
	AnswerPreview   string `json:"answerPreview,omitempty"`
	TurnCount       int    `json:"turnCount,omitempty"`
	cachedStepCount int
	cachedStatus    string
}

type btwTracker struct {
	mu       sync.RWMutex
	byParent map[string][]BtwSideQuestionEntry
	bySide   map[string]BtwSideQuestionEntry
}

var defaultBtwTracker = &btwTracker{
	byParent: make(map[string][]BtwSideQuestionEntry),
	bySide:   make(map[string]BtwSideQuestionEntry),
}

const maxBtwTrackedSideQuestions = 512

func (t *btwTracker) record(entry BtwSideQuestionEntry) {
	if entry.CascadeID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if prev, exists := t.bySide[entry.CascadeID]; exists {
		if entry.ParentCascadeID == "" {
			entry.ParentCascadeID = prev.ParentCascadeID
		}
		if entry.Title == "" {
			entry.Title = prev.Title
		}
		if entry.Question == "" {
			entry.Question = prev.Question
		}
		if entry.Quote == "" {
			entry.Quote = prev.Quote
		}
		if entry.CreatedAt == "" {
			entry.CreatedAt = prev.CreatedAt
		}
		if entry.ForkStepIndex == nil {
			entry.ForkStepIndex = prev.ForkStepIndex
		}
		if entry.AnswerPreview == "" && entry.cachedStepCount == 0 {
			entry.AnswerPreview = prev.AnswerPreview
			entry.TurnCount = prev.TurnCount
			entry.cachedStepCount = prev.cachedStepCount
			entry.cachedStatus = prev.cachedStatus
		}
	} else if len(t.bySide) >= maxBtwTrackedSideQuestions {
		// Evict ~25% of entries when bounded cap is reached.
		evicted := 0
		for sid, old := range t.bySide {
			delete(t.bySide, sid)
			if old.ParentCascadeID != "" {
				list := t.byParent[old.ParentCascadeID]
				filtered := list[:0]
				for _, it := range list {
					if it.CascadeID != sid {
						filtered = append(filtered, it)
					}
				}
				if len(filtered) == 0 {
					delete(t.byParent, old.ParentCascadeID)
				} else {
					t.byParent[old.ParentCascadeID] = filtered
				}
			}
			evicted++
			if evicted >= maxBtwTrackedSideQuestions/4 {
				break
			}
		}
	}
	t.bySide[entry.CascadeID] = entry
	if entry.ParentCascadeID != "" {
		list := t.byParent[entry.ParentCascadeID]
		replaced := false
		for i := range list {
			if list[i].CascadeID == entry.CascadeID {
				list[i] = entry
				replaced = true
				break
			}
		}
		if !replaced {
			list = append(list, entry)
		}
		t.byParent[entry.ParentCascadeID] = list
	}
}

func (t *btwTracker) remove(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	old, ok := t.bySide[cascadeID]
	if !ok {
		return ""
	}
	delete(t.bySide, cascadeID)
	if old.ParentCascadeID != "" {
		list := t.byParent[old.ParentCascadeID]
		filtered := list[:0]
		for _, it := range list {
			if it.CascadeID != cascadeID {
				filtered = append(filtered, it)
			}
		}
		if len(filtered) == 0 {
			delete(t.byParent, old.ParentCascadeID)
		} else {
			t.byParent[old.ParentCascadeID] = filtered
		}
	}
	return old.ParentCascadeID
}

func (t *btwTracker) isSideQuestion(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	t.mu.RLock()
	_, ok := t.bySide[cascadeID]
	t.mu.RUnlock()
	return ok
}

func (t *btwTracker) listForParent(parentID string) []BtwSideQuestionEntry {
	if parentID == "" {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	src := t.byParent[parentID]
	out := make([]BtwSideQuestionEntry, len(src))
	copy(out, src)
	return out
}

func (t *btwTracker) getSide(cascadeID string) (BtwSideQuestionEntry, bool) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	e, ok := t.bySide[cascadeID]
	return e, ok
}

func (t *btwTracker) snapshotAll() map[string]BtwSideQuestionEntry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make(map[string]BtwSideQuestionEntry, len(t.bySide))
	for k, v := range t.bySide {
		out[k] = v
	}
	return out
}

// isKnownStandaloneCascade reports whether a cascade is known to be a standalone forked or
// promoted conversation—either via persisted fork_lineage.json or via a previously parsed
// non-side-question BranchOrigin in summary_enrichment.json (e.g. Desktop-promoted or legacy
// fork_notice cascades whose upstream trajectoryType remained SIDE_QUESTION).
func isKnownStandaloneCascade(id string) bool {
	return isTrackedStandaloneFork(id) || defaultSummaryEnrichment.HasKnownStandaloneOrigin(id)
}

// isSideQuestionTrajectoryMap returns true when a GetAllCascadeTrajectories entry is a /btw side question.
func isSideQuestionTrajectoryMap(s map[string]interface{}, id string) bool {
	if isKnownStandaloneCascade(id) {
		return false
	}
	if tt, _ := s["trajectoryType"].(string); tt != "" {
		return tt == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if tt, _ := meta["trajectoryType"].(string); tt != "" {
			return tt == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION"
		}
	}
	return defaultBtwTracker.isSideQuestion(id)
}

// isExplicitNonSideSummary reports whether an upstream GetAllCascadeTrajectories entry explicitly
// declares a non-side-question trajectoryType (such as CORTEX_TRAJECTORY_TYPE_CASCADE).
func isExplicitNonSideSummary(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if tt, _ := s["trajectoryType"].(string); tt != "" && tt != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
		return true
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if tt, _ := meta["trajectoryType"].(string); tt != "" && tt != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
			return true
		}
	}
	return false
}

func systemMessageCombinedText(s TrajectoryStep) string {
	if s.SystemMessage == nil {
		return ""
	}
	parts := make([]string, 0, 3)
	if m := strings.TrimSpace(s.SystemMessage.Message); m != "" {
		parts = append(parts, m)
	}
	if c := strings.TrimSpace(s.SystemMessage.Content); c != "" && (len(parts) == 0 || c != parts[0]) {
		parts = append(parts, c)
	}
	if s.SystemMessage.RenderInfo != nil {
		if md := strings.TrimSpace(s.SystemMessage.RenderInfo.Markdown); md != "" {
			parts = append(parts, md)
		}
	}
	return strings.Join(parts, "\n")
}

// isSideQuestionBoundaryStep reports whether a raw step is the upstream system message inserted
// by Antigravity LS immediately after the inherited parent history of a /btw side question.
func isSideQuestionBoundaryStep(s TrajectoryStep) bool {
	if s.Type != "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" || s.SystemMessage == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(s.SystemMessage.EventType), "side_question_boundary") {
		return true
	}
	msg := strings.ToLower(strings.TrimSpace(firstNonEmpty(s.SystemMessage.Message, s.SystemMessage.Content)))
	return strings.HasPrefix(msg, "above is the conversation history from the parent conversation") ||
		strings.HasPrefix(msg, "this conversation is a side question (/btw) branched from a parent conversation")
}

var (
	promotedFromSideSourceIDRe = regexp.MustCompile(`(?i)branched from a previous conversation\s*\(\s*id\s*:\s*([^\s)]+)\s*\)`)
	forkNoticeMarkdownSourceRe = regexp.MustCompile("(?i)branched from conversation\\s*`([^`\\s]+)`")
)

// isPromotedFromSideQuestionStep reports whether a system message step explicitly states that
// a /btw side question was promoted ("Continue as a New Conversation") into a standalone cascade.
func isPromotedFromSideQuestionStep(s TrajectoryStep) bool {
	if s.Type != "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" || s.SystemMessage == nil {
		return false
	}
	msg := strings.ToLower(systemMessageCombinedText(s))
	return strings.Contains(msg, "promoted from a side question") ||
		strings.Contains(msg, "side-question guardrail above no longer applies")
}

// isForkNoticeStep reports whether a system message step is an upstream <fork_notice> emitted
// by Antigravity LS when creating a standalone forked/promoted conversation via ForkConversation.
func isForkNoticeStep(s TrajectoryStep) bool {
	if s.Type != "CORTEX_STEP_TYPE_SYSTEM_MESSAGE" || s.SystemMessage == nil {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(s.SystemMessage.EventType), "fork_notice") {
		return true
	}
	if isPromotedFromSideQuestionStep(s) {
		return true
	}
	msg := strings.ToLower(systemMessageCombinedText(s))
	return strings.Contains(msg, "<fork_notice>") ||
		strings.Contains(msg, "this conversation was branched from a previous conversation") ||
		strings.Contains(msg, "you are now a standalone top-level conversation") ||
		forkNoticeMarkdownSourceRe.MatchString(msg)
}

func extractForkNoticeSourceID(s TrajectoryStep) string {
	raw := systemMessageCombinedText(s)
	if raw == "" {
		return ""
	}
	if m := promotedFromSideSourceIDRe.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	if m := forkNoticeMarkdownSourceRe.FindStringSubmatch(raw); len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

type sideAndForkStepAnalysis struct {
	lastSideBoundaryIdx     int
	lastForkNoticeIdx       int
	lastForkNoticeSourceID  string
	lastForkNoticePromoted  bool
	lastForkNoticeAfterSide bool
	ephemeralSideSourceIDs  map[string]bool
}

func analyzeSideQuestionAndForkSteps(steps []TrajectoryStep) sideAndForkStepAnalysis {
	out := sideAndForkStepAnalysis{
		lastSideBoundaryIdx: -1,
		lastForkNoticeIdx:   -1,
	}
	inSideMode := false
	for idx, s := range steps {
		if isSideQuestionBoundaryStep(s) {
			inSideMode = true
			out.lastSideBoundaryIdx = idx
			continue
		}
		if isForkNoticeStep(s) {
			explicitPromoted := isPromotedFromSideQuestionStep(s)
			wasSide := inSideMode || explicitPromoted
			out.lastForkNoticeIdx = idx
			out.lastForkNoticePromoted = explicitPromoted
			out.lastForkNoticeAfterSide = inSideMode
			inSideMode = false
			srcID := extractForkNoticeSourceID(s)
			out.lastForkNoticeSourceID = srcID
			if wasSide && srcID != "" {
				if out.ephemeralSideSourceIDs == nil {
					out.ephemeralSideSourceIDs = make(map[string]bool, 2)
				}
				out.ephemeralSideSourceIDs[srcID] = true
			}
		}
	}
	return out
}

// extractPromotedSideQuestionSource inspects steps for a side-question promotion <fork_notice>.
// It returns (promoted, ephemeralSideCascadeID).
func extractPromotedSideQuestionSource(steps []TrajectoryStep) (bool, string) {
	analysis := analyzeSideQuestionAndForkSteps(steps)
	if analysis.lastForkNoticeIdx >= 0 && analysis.lastForkNoticeIdx > analysis.lastSideBoundaryIdx {
		if analysis.ephemeralSideSourceIDs[analysis.lastForkNoticeSourceID] {
			return true, analysis.lastForkNoticeSourceID
		}
		if isPromotedFromSideQuestionStep(steps[analysis.lastForkNoticeIdx]) {
			return true, analysis.lastForkNoticeSourceID
		}
	}
	return false, ""
}

// resolveSideQuestionForkStepIndex snaps a user-selected message stepIndex in the parent cascade
// to a valid turn boundary required by Antigravity LS (fork.requireForkAtTurnBoundary rejects user
// steps and mid-turn steps). Returns (snappedStep, useForkFrom):
//   - If the selected message belongs to an earlier completed turn, useForkFrom is true and
//     snappedStep is that turn's final non-user step (immediately preceding the next USER_INPUT).
//   - If the selected message belongs to the latest turn (or no valid earlier boundary exists),
//     useForkFrom is false so StartCascade uses baseTrajectoryIdentifier.cascadeId (matching desktop).
func resolveSideQuestionForkStepIndex(steps []TrajectoryStep, requested int) (int, bool) {
	n := len(steps)
	if n == 0 {
		return requested, requested >= 0
	}
	if requested < 0 {
		return n - 1, false
	}
	if requested >= n-1 {
		return n - 1, false
	}
	end := requested
	for end+1 < n && steps[end+1].Type != "CORTEX_STEP_TYPE_USER_INPUT" {
		end++
	}
	// If the chosen turn has no assistant/tool response at all (a bare USER_INPUT followed directly
	// by another USER_INPUT), walk back to the preceding completed turn boundary.
	for end >= 0 && steps[end].Type == "CORTEX_STEP_TYPE_USER_INPUT" {
		end--
	}
	if end < 0 || end >= n-1 {
		return n - 1, false
	}
	return end, true
}

// extractBranchOrigin inspects upstream parentReferences, side-question boundary / fork_notice
// system messages, persisted fork lineage, and in-memory tracker metadata to determine whether a
// trajectory is an active /btw side question or a standalone forked/promoted branch.
func extractBranchOrigin(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep) *SideQuestionOrigin {
	origin, _ := extractBranchOriginDetailed(rawResp, steps)
	return origin
}

// extractBranchOriginDetailed returns both the resolved BranchOrigin (if any non-ephemeral parent
// reference or side-question origin exists) and standalonePromoted=true whenever persisted fork
// lineage or a trajectory-owned <fork_notice> proves this cascade is a standalone promoted/forked
// conversation (even for orphan promotions whose only parent reference was the deleted side chat).
func extractBranchOriginDetailed(rawResp *upstreamTrajectoryResp, steps []TrajectoryStep) (*SideQuestionOrigin, bool) {
	if rawResp == nil {
		return nil, false
	}
	cid := strings.TrimSpace(rawResp.Trajectory.CascadeID)
	trajType := strings.TrimSpace(rawResp.Trajectory.TrajectoryType)
	analysis := analyzeSideQuestionAndForkSteps(steps)
	forkRec, hasForkLineage := lookupForkLineage(cid)

	maxParentRefStepIndex := -1
	maxParentRefConvID := ""
	maxParentRefType := ""
	parentRefTypes := make(map[string]string, len(rawResp.Trajectory.ParentReferences))
	for _, ref := range rawResp.Trajectory.ParentReferences {
		refConvID := strings.TrimSpace(ref.ConversationID)
		if refConvID == "" || refConvID == cid {
			continue
		}
		refType := strings.TrimSpace(ref.TrajectoryType)
		if refType != "" {
			parentRefTypes[refConvID] = refType
		}
		if ref.StepIndex >= maxParentRefStepIndex {
			maxParentRefStepIndex = ref.StepIndex
			maxParentRefConvID = refConvID
			maxParentRefType = refType
		}
	}

	// A fork_notice proves this trajectory is a standalone forked/promoted conversation when it
	// appears AFTER any side_question_boundary (preserving active /btw sessions branched from a
	// previously promoted chat), and—when upstream still reports SIDE_QUESTION—both:
	//   1) belongs to THIS trajectory rather than an inherited ancestor notice; and
	//   2) carries promotion evidence (explicit promoted notice text, directly closing a preceding
	//      side_question_boundary segment, or referencing a SIDE_QUESTION parent trajectory).
	// Plain fork_notice steps emitted by Antigravity LS when starting a /btw side question via
	// baseTrajectoryIdentifier.forkFrom on an earlier turn of a CASCADE parent must stay side questions.
	isOwnForkNotice := false
	if analysis.lastForkNoticeIdx >= 0 && analysis.lastForkNoticeIdx > analysis.lastSideBoundaryIdx {
		if trajType != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
			isOwnForkNotice = true
		} else {
			forkNoticeOwned := maxParentRefStepIndex < 0 ||
				analysis.lastForkNoticeIdx > maxParentRefStepIndex ||
				(analysis.lastForkNoticeSourceID != "" && analysis.lastForkNoticeSourceID == maxParentRefConvID)
			forkNoticeProvesPromotion := analysis.lastForkNoticePromoted ||
				analysis.lastForkNoticeAfterSide ||
				maxParentRefType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" ||
				(analysis.lastForkNoticeSourceID != "" && parentRefTypes[analysis.lastForkNoticeSourceID] == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION")
			isOwnForkNotice = forkNoticeOwned && forkNoticeProvesPromotion
		}
	}

	isStandalonePromoted := hasForkLineage || isOwnForkNotice
	isSide := !isStandalonePromoted && (trajType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" ||
		(trajType == "" && defaultBtwTracker.isSideQuestion(cid)))

	if hasForkLineage && forkRec.PromotedFromCascadeID != "" {
		if analysis.ephemeralSideSourceIDs == nil {
			analysis.ephemeralSideSourceIDs = make(map[string]bool, 1)
		}
		analysis.ephemeralSideSourceIDs[forkRec.PromotedFromCascadeID] = true
	}

	var parentID string
	forkStepIndex := -1
	hasForkRef := false
	for i := len(rawResp.Trajectory.ParentReferences) - 1; i >= 0; i-- {
		ref := rawResp.Trajectory.ParentReferences[i]
		refConvID := strings.TrimSpace(ref.ConversationID)
		if refConvID == "" || refConvID == cid {
			continue
		}
		// Antigravity 2.39+ desktop parity: for standalone cascades (including /btw side questions
		// promoted via "Continue as a New Conversation"), skip ephemeral SIDE_QUESTION parent refs
		// because desktop immediately deletes the temporary side-question cascade on promotion and
		// resolves the fork banner back to the original non-side-question parent conversation.
		if !isSide && (ref.TrajectoryType == "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" || analysis.ephemeralSideSourceIDs[refConvID]) {
			continue
		}
		isExplicitFork := ref.ReferenceType == "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK" ||
			ref.ReferenceType == "CORTEX_TRAJECTORY_REFERENCE_TYPE_THOUGHT_REWRITE"
		isSideFallbackRef := isSide && (ref.ReferenceType == "" || ref.ReferenceType == "CORTEX_TRAJECTORY_REFERENCE_TYPE_UNSPECIFIED")
		if isExplicitFork || isSideFallbackRef {
			parentID = refConvID
			forkStepIndex = ref.StepIndex
			hasForkRef = true
			break
		}
	}

	if !isStandalonePromoted && (isSide || trajType == "") {
		if entry, ok := defaultBtwTracker.getSide(cid); ok {
			isSide = true
			if parentID == "" && entry.ParentCascadeID != "" {
				parentID = entry.ParentCascadeID
			}
			if !hasForkRef && entry.ForkStepIndex != nil && *entry.ForkStepIndex >= 0 {
				forkStepIndex = *entry.ForkStepIndex
				hasForkRef = true
			}
		}
	}

	// Fallback: Antigravity LS automatically inserts a CORTEX_STEP_TYPE_SYSTEM_MESSAGE
	// right after forkStepIndex (eventType="side_question_boundary", or eventType="fork_notice"
	// when a /btw side question was created via baseTrajectoryIdentifier.forkFrom on an earlier turn).
	// Only match this boundary for active side questions (never an explicit CASCADE or promoted chat).
	if !hasForkRef && !isStandalonePromoted && (isSide || trajType == "") {
		if analysis.lastSideBoundaryIdx >= 0 {
			isSide = true
			forkStepIndex = analysis.lastSideBoundaryIdx - 1
			hasForkRef = true
		} else if isSide && analysis.lastForkNoticeIdx >= 0 {
			forkStepIndex = analysis.lastForkNoticeIdx - 1
			if parentID == "" && analysis.lastForkNoticeSourceID != "" && analysis.lastForkNoticeSourceID != cid {
				parentID = analysis.lastForkNoticeSourceID
			}
			hasForkRef = true
		}
	}

	// Fallback to persisted standalone fork/promotion lineage when upstream omitted non-side
	// parentReferences (for example, only the ephemeral SIDE_QUESTION ref was returned).
	if !hasForkRef && !isSide && hasForkLineage && forkRec.ParentCascadeID != "" && forkRec.ParentCascadeID != cid {
		parentID = forkRec.ParentCascadeID
		forkStepIndex = -1
		hasForkRef = true
	}

	if !hasForkRef && !isSide {
		return nil, isStandalonePromoted
	}

	forkTurnNumber := 0
	if forkStepIndex >= 0 {
		limit := forkStepIndex
		if limit >= len(steps) {
			limit = len(steps) - 1
		}
		for i := 0; i <= limit; i++ {
			if steps[i].Type == "CORTEX_STEP_TYPE_USER_INPUT" {
				forkTurnNumber++
			}
		}
	}

	parentTitle := ""
	if parentID != "" {
		parentTitle = getCachedCascadeTitleAny(parentID)
		if parentTitle == "" && hasForkLineage && forkRec.ParentCascadeID == parentID {
			parentTitle = strings.TrimSpace(forkRec.ParentTitle)
		}
	}

	// Standalone forked / promoted conversations render their full history directly (matching
	// Antigravity desktop, where only active side-question tabs collapse parent history via
	// firstVisibleStep). Emit ForkStepIndex = -1 for non-side-question origins so both updated
	// and legacy mobile/web clients never collapse or hide messages of a standalone conversation.
	effectiveForkStepIndex := forkStepIndex
	if !isSide {
		effectiveForkStepIndex = -1
	}

	return &SideQuestionOrigin{
		ParentCascadeID: parentID,
		ParentTitle:     parentTitle,
		ForkStepIndex:   effectiveForkStepIndex,
		ForkTurnNumber:  forkTurnNumber,
		IsSideQuestion:  isSide,
	}, isStandalonePromoted
}

func getCachedCascadeTitleAny(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	if t := getAuthoritativeCachedCascadeTitle(cascadeID); t != "" {
		return t
	}
	if t := readAnnotationTitle(cascadeID); t != "" && t != "未命名会话" {
		return SanitizeTitle(t)
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	t := defaultTrajCache.cascadeTitles[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	if t != "" && t != "未命名会话" {
		return t
	}
	return ""
}

func messageBranchStepIndex(msg CascadeMessageItem) (int, bool) {
	if msg.StepIndex != nil {
		return *msg.StepIndex, true
	}
	if strings.HasPrefix(msg.ID, "step-") {
		if n, err := strconv.Atoi(strings.TrimPrefix(msg.ID, "step-")); err == nil {
			return n, true
		}
	}
	if len(msg.ToolDetails) > 0 || len(msg.ThinkingBlocks) > 0 {
		maxStep := -1
		for _, td := range msg.ToolDetails {
			if td.StepIndex > maxStep {
				maxStep = td.StepIndex
			}
		}
		for _, tb := range msg.ThinkingBlocks {
			if tb.StepIndex > maxStep {
				maxStep = tb.StepIndex
			}
		}
		if maxStep >= 0 {
			return maxStep, true
		}
	}
	if msg.StepPlan != nil && msg.StepPlan.AnchorStepIndex >= 0 {
		return msg.StepPlan.AnchorStepIndex, true
	}
	return 0, false
}

// extractSideQuestionBranchMessages slices a side-question trajectory's parsed messages
// so ONLY steps after forkStepIndex are returned (never leaking shared parent history).
func extractSideQuestionBranchMessages(rawResp *upstreamTrajectoryResp, details TrajectoryDetails, entry BtwSideQuestionEntry) (forkStepIndex int, branchMsgs []CascadeMessageItem, question, thinking, answer, answerPreview string, turnCount int) {
	forkStepIndex = -1
	if origin := details.BranchOrigin; origin != nil && origin.ForkStepIndex >= 0 {
		forkStepIndex = origin.ForkStepIndex
	} else if origin := extractBranchOrigin(rawResp, details.Steps); origin != nil && origin.ForkStepIndex >= 0 {
		forkStepIndex = origin.ForkStepIndex
	} else if entry.ForkStepIndex != nil && *entry.ForkStepIndex >= 0 {
		forkStepIndex = *entry.ForkStepIndex
	}

	startIdx := 0
	if forkStepIndex >= 0 {
		firstBranchIdx := -1
		lastSharedIdx := -1
		for idx, msg := range details.AllMessages {
			if si, ok := messageBranchStepIndex(msg); ok {
				if si > forkStepIndex {
					if firstBranchIdx < 0 {
						firstBranchIdx = idx
					}
				} else {
					lastSharedIdx = idx
				}
			}
		}
		if firstBranchIdx >= 0 {
			startIdx = firstBranchIdx
		} else if lastSharedIdx >= 0 {
			startIdx = lastSharedIdx + 1
		}
	}

	for _, msg := range details.AllMessages[startIdx:] {
		if forkStepIndex >= 0 {
			if si, ok := messageBranchStepIndex(msg); ok && si <= forkStepIndex {
				continue
			}
		}
		branchMsgs = append(branchMsgs, msg)
		switch msg.Type {
		case "user":
			turnCount++
			if question == "" {
				question = strings.TrimSpace(msg.Content)
			}
		case "agent":
			if msg.Thinking != "" {
				if thinking != "" {
					thinking += "\n\n"
				}
				thinking += strings.TrimSpace(msg.Thinking)
			}
			if content := strings.TrimSpace(msg.Content); content != "" {
				if answer != "" {
					answer += "\n\n"
				}
				answer += content
				answerPreview = content
			}
		case "tools":
			if t := strings.TrimSpace(msg.Thinking); t != "" {
				if thinking != "" {
					thinking += "\n\n"
				}
				thinking += t
			} else if len(msg.ThinkingBlocks) > 0 {
				for _, tb := range msg.ThinkingBlocks {
					if t := strings.TrimSpace(tb.Text); t != "" {
						if thinking != "" {
							thinking += "\n\n"
						}
						thinking += t
					}
				}
			}
		case "thinking":
			t := firstNonEmpty(msg.Thinking, msg.Content)
			if t != "" {
				if thinking != "" {
					thinking += "\n\n"
				}
				thinking += strings.TrimSpace(t)
			}
		}
	}

	if question == "" && entry.Question != "" {
		question = entry.Question
	}
	if answerPreview != "" {
		answerPreview = compactSidePreview(answerPreview, 140)
	}
	return
}

var (
	sidePreviewHRRe         = regexp.MustCompile(`^([-*_]\s*){3,}$`)
	sidePreviewTableSepRe   = regexp.MustCompile(`^\|?[\s:]*-{3,}[\s:]*(?:\|[\s:]*-{3,}[\s:]*)+\|?$`)
	sidePreviewQuoteRe      = regexp.MustCompile(`^(?:>\s*)+`)
	sidePreviewHeadingRe    = regexp.MustCompile(`^#{1,6}\s+`)
	sidePreviewBulletRe     = regexp.MustCompile(`^[-*+]\s+`)
	sidePreviewImageRe      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	sidePreviewHtmlBrRe     = regexp.MustCompile(`(?i)<br\s*/?>`)
	sidePreviewBrokenImgRe  = regexp.MustCompile(`!\[[^\]]*(?:\]\([^)]*)?$`)
	sidePreviewBrokenLinkRe = regexp.MustCompile(`\[([^\[\]]+)\]\([^\)]*$`)
)

func compactSidePreview(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	normalized := strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	rawLines := strings.Split(normalized, "\n")
	cleanedLines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			continue
		}
		if sidePreviewHRRe.MatchString(t) || sidePreviewTableSepRe.MatchString(t) {
			continue
		}
		t = sidePreviewQuoteRe.ReplaceAllString(t, "")
		t = strings.TrimSpace(t)
		t = sidePreviewHeadingRe.ReplaceAllString(t, "")
		t = sidePreviewBulletRe.ReplaceAllString(t, "• ")
		if strings.HasPrefix(t, "|") && strings.HasSuffix(t, "|") && strings.Count(t, "|") >= 2 {
			cells := strings.Split(strings.Trim(t, "|"), "|")
			nonEmpty := make([]string, 0, len(cells))
			for _, cell := range cells {
				if c := strings.TrimSpace(cell); c != "" {
					nonEmpty = append(nonEmpty, c)
				}
			}
			t = strings.Join(nonEmpty, " · ")
		}
		t = sidePreviewImageRe.ReplaceAllStringFunc(t, func(m string) string {
			sub := sidePreviewImageRe.FindStringSubmatch(m)
			if len(sub) > 1 {
				return strings.TrimSpace(sub[1])
			}
			return ""
		})
		t = sidePreviewHtmlBrRe.ReplaceAllString(t, " ")
		if t = strings.TrimSpace(t); t != "" {
			cleanedLines = append(cleanedLines, t)
		}
	}
	if len(cleanedLines) == 0 {
		return ""
	}
	// Flatten newlines and redundant spaces for compact 1-2 line card preview.
	flat := strings.Join(strings.Fields(strings.Join(cleanedLines, " ")), " ")
	return repairTruncatedInlineMarkdown(truncateRunes(flat, maxRunes))
}

func repairTruncatedInlineMarkdown(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	suffix := ""
	body := s
	if strings.HasSuffix(body, "…") {
		suffix = "…"
		body = strings.TrimSuffix(body, "…")
	} else if strings.HasSuffix(body, "...") {
		suffix = "..."
		body = strings.TrimSuffix(body, "...")
	}

	body = sidePreviewBrokenImgRe.ReplaceAllString(body, "")
	body = sidePreviewBrokenLinkRe.ReplaceAllString(body, "$1")

	// Close or trim an unbalanced trailing inline code backtick.
	inCode := false
	lastBacktick := -1
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' && i+1 < len(body) {
			i++
			continue
		}
		if body[i] == '`' {
			inCode = !inCode
			if inCode {
				lastBacktick = i
			}
		}
	}
	if inCode && lastBacktick >= 0 {
		after := strings.TrimSpace(body[lastBacktick+1:])
		if after == "" {
			body = strings.TrimRight(body[:lastBacktick], " \t")
		} else {
			body = strings.TrimRight(body, " \t") + "`"
		}
	}

	type delimEntry struct {
		delim string
		pos   int
	}
	var stack []delimEntry
	inCode = false
	for i := 0; i < len(body); i++ {
		if body[i] == '\\' && i+1 < len(body) {
			i++
			continue
		}
		if body[i] == '`' {
			inCode = !inCode
			continue
		}
		if inCode {
			continue
		}
		if strings.HasPrefix(body[i:], "***") {
			if n := len(stack); n > 0 && stack[n-1].delim == "***" {
				stack = stack[:n-1]
			} else {
				stack = append(stack, delimEntry{delim: "***", pos: i})
			}
			i += 2
			continue
		}
		if strings.HasPrefix(body[i:], "**") {
			if n := len(stack); n > 0 && stack[n-1].delim == "**" {
				stack = stack[:n-1]
			} else if n > 0 && stack[n-1].delim == "***" {
				stack[n-1].delim = "*"
			} else {
				stack = append(stack, delimEntry{delim: "**", pos: i})
			}
			i++
			continue
		}
		if strings.HasPrefix(body[i:], "~~") {
			if n := len(stack); n > 0 && stack[n-1].delim == "~~" {
				stack = stack[:n-1]
			} else {
				stack = append(stack, delimEntry{delim: "~~", pos: i})
			}
			i++
			continue
		}
		if body[i] == '*' {
			prevSpace := i == 0 || body[i-1] == ' ' || body[i-1] == '\t'
			nextSpace := i+1 >= len(body) || body[i+1] == ' ' || body[i+1] == '\t'
			if prevSpace && nextSpace {
				continue
			}
			if n := len(stack); n > 0 && stack[n-1].delim == "*" {
				stack = stack[:n-1]
			} else if n > 0 && stack[n-1].delim == "***" {
				stack[n-1].delim = "**"
			} else {
				stack = append(stack, delimEntry{delim: "*", pos: i})
			}
		}
	}

	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if top.pos+len(top.delim) <= len(body) && strings.TrimSpace(body[top.pos+len(top.delim):]) == "" {
			body = strings.TrimRight(body[:top.pos], " \t")
		} else {
			body = strings.TrimRight(body, " \t") + top.delim
		}
	}

	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	return body + suffix
}

func btwExplainQuotePromptForLang(lang string) string {
	l := i18n.ResolveLang(lang)
	return i18n.CatFor(l, "proxy.btw.please_explain_the_quoted_content")
}

func formatBtwPrompt(question, quote string) string {
	return formatBtwPromptForLang(question, quote, i18n.GetLang())
}

func formatBtwPromptForLang(question, quote, lang string) string {
	l := i18n.ResolveLang(lang)
	q := strings.TrimSpace(question)
	qt := strings.TrimSpace(quote)
	if qt == "" {
		return q
	}
	lines := strings.Split(qt, "\n")
	for i := range lines {
		lines[i] = "> " + lines[i]
	}
	quoted := strings.Join(lines, "\n")
	if q == "" {
		return i18n.CatFor(l, "proxy.btw.please_explain_the_following") + quoted
	}
	return i18n.CatFor(l, "proxy.btw.regarding_the_following") + quoted + "\n\n" + q
}

func formatBtwInsertText(cascadeID, title, question, answer string) string {
	headerTitle := strings.TrimSpace(title)
	if headerTitle == "" {
		headerTitle = strings.TrimSpace(question)
	}
	body := strings.TrimSpace(answer)
	if body == "" {
		return ""
	}
	header := fmt.Sprintf("Side question (%s): %s", shortCascadeID(cascadeID), headerTitle)
	if headerTitle == "" {
		header = fmt.Sprintf("Side question (%s)", shortCascadeID(cascadeID))
	}
	lines := strings.Split(body, "\n")
	for i := range lines {
		lines[i] = "> " + lines[i]
	}
	return "**" + header + "**\n" + strings.Join(lines, "\n")
}

// HandleBtw handles:
//   - POST /gateway/btw/start
//   - POST /gateway/btw/reply
//   - POST /gateway/btw/cancel
//   - POST /gateway/btw/promote
//   - GET  /gateway/btw/list?cascadeId=...
//   - GET  /gateway/btw/status?cascadeId=...
func (p *Proxy) HandleBtw(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/gateway/btw/start":
		p.handleBtwStart(w, r)
	case "/gateway/btw/reply":
		p.handleBtwReply(w, r)
	case "/gateway/btw/cancel":
		p.handleBtwCancel(w, r)
	case "/gateway/btw/promote":
		p.handleBtwPromote(w, r)
	case "/gateway/btw/list":
		p.handleBtwList(w, r)
	case "/gateway/btw/status":
		p.handleBtwStatus(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (p *Proxy) handleBtwStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ParentCascadeID    string        `json:"parentCascadeId"`
		Question           string        `json:"question"`
		Quote              string        `json:"quote"`
		Model              string        `json:"model"`
		StepIndex          *int          `json:"stepIndex,omitempty"`
		ClientMessageID    string        `json:"clientMessageId"`
		Attachments        []interface{} `json:"attachments"`
		Media              []interface{} `json:"media"`
		MediaAttachmentIDs []string      `json:"mediaAttachmentIds"`
		ContextItems       []interface{} `json:"contextItems"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	uiLang := resolveRequestUILang(r)
	trimmedQuestion := strings.TrimSpace(req.Question)
	trimmedQuote := strings.TrimSpace(req.Quote)
	var normalizedQuote string
	if trimmedQuote != "" {
		nq, qErr := normalizeQuoteContent(trimmedQuote)
		if qErr != nil {
			writeRPCError(w, http.StatusBadRequest, qErr.Error())
			return
		}
		normalizedQuote = nq
	}
	if trimmedQuestion == "" && normalizedQuote == "" && len(req.Attachments) == 0 && len(req.Media) == 0 && len(req.MediaAttachmentIDs) == 0 && len(req.ContextItems) == 0 {
		writeRPCError(w, http.StatusBadRequest, "question or quote is required")
		return
	}
	clientMsgID := strings.TrimSpace(r.Header.Get("X-Client-Message-Id"))
	if clientMsgID == "" {
		clientMsgID = strings.TrimSpace(req.ClientMessageID)
	}
	sendCommitted := false
	dedupKey := ""
	if clientMsgID != "" {
		dedupKey = "btw:start:" + clientMsgID
		dup, recordedAt := p.checkAndRecordMessageDedupAt(dedupKey, 90*time.Second)
		if dup {
			dupResp := map[string]interface{}{
				"ok":      true,
				"deduped": true,
			}
			if cachedSideID := lookupBtwStartDedupCascadeID(dedupKey); cachedSideID != "" {
				dupResp["cascadeId"] = cachedSideID
			}
			writeJSONStatus(w, http.StatusOK, dupResp)
			return
		}
		defer func() {
			if !sendCommitted {
				p.releaseMessageDedup(dedupKey, recordedAt)
			}
		}()
	}

	// Build and validate the outgoing SendUserCascadeMessage payload (including attachment refs)
	// BEFORE calling StartCascade so invalid/expired attachments never create orphaned side cascades.
	// Send quote via native Antigravity Desktop ContextScopeItem.textBlock(label="Quote") so Desktop
	// renders it as a native quote-scope-pill and mobile renders it cleanly in the quote header.
	items := []interface{}{}
	if normalizedQuote != "" {
		items = append(items, map[string]interface{}{
			"item": map[string]interface{}{
				"textBlock": map[string]interface{}{
					"content": normalizedQuote,
					"label":   "Quote",
				},
			},
		})
		if trimmedQuestion != "" {
			items = append(items, map[string]interface{}{"text": " " + trimmedQuestion})
		} else {
			items = append(items, map[string]interface{}{"text": " " + btwExplainQuotePromptForLang(uiLang)})
		}
	} else if trimmedQuestion != "" || (len(req.Attachments) == 0 && len(req.ContextItems) == 0) {
		items = append(items, map[string]interface{}{"text": trimmedQuestion})
	}
	msgMap := map[string]interface{}{
		"items": items,
	}
	defer func() {
		if !sendCommitted {
			cleanupStagedMediaPaths(msgMap)
		}
	}()
	if len(req.Media) > 0 {
		mediaCopy := make([]interface{}, len(req.Media))
		copy(mediaCopy, req.Media)
		msgMap["media"] = mediaCopy
	}
	if len(req.MediaAttachmentIDs) > 0 {
		rawIDs := make([]interface{}, 0, len(req.MediaAttachmentIDs))
		for _, id := range req.MediaAttachmentIDs {
			rawIDs = append(rawIDs, id)
		}
		msgMap["mediaAttachmentIds"] = rawIDs
	}
	var hydratedMediaIDs []string
	if len(req.MediaAttachmentIDs) > 0 || len(req.Media) > 0 {
		inbox, _ := AttachmentInboxDir()
		_, hIDs, err := hydrateMediaAttachmentIDs(msgMap, inbox, false)
		if err != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidAttachments)
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		hydratedMediaIDs = hIDs
	}
	if len(req.Attachments) > 0 {
		msgMap["attachments"] = req.Attachments
		_, attMediaIDs, err := applyAttachmentsToMessageDetailedForLang(msgMap, false, resolveRequestUILang(r))
		if err != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidAttachments)
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		hydratedMediaIDs = append(hydratedMediaIDs, attMediaIDs...)
	}
	if _, hasMedia := msgMap["media"]; hasMedia {
		if imgErr := validateInlineMediaImages(msgMap); imgErr != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidImage)
			writeRPCError(w, http.StatusBadRequest, imgErr.Error())
			return
		}
	}
	if len(req.ContextItems) > 0 {
		msgMap["contextItems"] = req.ContextItems
		if _, err := appendNormalizedContextItems(msgMap); err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := validateRawScopeItems(msgMap); err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	parentID := strings.TrimSpace(req.ParentCascadeID)
	if _, slashErr := p.expandSlashCommandsForScopeAndLang(r.Context(), msgMap, slashCommandScope{CascadeID: parentID}, resolveRequestUILang(r)); slashErr != nil {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidSlashCommand)
		writeRPCError(w, http.StatusBadRequest, slashErr.Error())
		return
	}
	applyClientMessageID(msgMap, clientMsgID)

	port, token := p.ActiveUpstream()
	startPayload := map[string]interface{}{
		"source":         "CORTEX_TRAJECTORY_SOURCE_CASCADE_CLIENT",
		"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
	}
	var requestedForkStep *int
	if parentID != "" {
		if req.StepIndex != nil && *req.StepIndex >= 0 {
			si := *req.StepIndex
			useForkFrom := true
			if port > 0 {
				if parentRaw, pErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(r.Context(), parentID, port, token, 2*time.Second); pErr == nil && parentRaw != nil && len(parentRaw.Trajectory.Steps) > 0 {
					si, useForkFrom = resolveSideQuestionForkStepIndex(parentRaw.Trajectory.Steps, si)
				}
			}
			requestedForkStep = &si
			if useForkFrom {
				startPayload["baseTrajectoryIdentifier"] = map[string]interface{}{
					"forkFrom": map[string]interface{}{
						"cascadeId":     parentID,
						"stepIndex":     si,
						"referenceType": "CORTEX_TRAJECTORY_REFERENCE_TYPE_FORK",
					},
				}
			} else {
				startPayload["baseTrajectoryIdentifier"] = map[string]interface{}{"cascadeId": parentID}
			}
		} else {
			startPayload["baseTrajectoryIdentifier"] = map[string]interface{}{"cascadeId": parentID}
		}
	}

	startRaw, code, err := p.callUpstreamRPC(r.Context(), "StartCascade", startPayload)
	if err != nil {
		cleanupStagedMediaPaths(msgMap)
		annotateUpstreamErrorHeader(w.Header(), code, []byte(err.Error()))
		writeRPCError(w, code, err.Error())
		return
	}
	if code != http.StatusOK {
		cleanupStagedMediaPaths(msgMap)
		annotateUpstreamErrorHeader(w.Header(), code, startRaw)
		writeRPCError(w, code, strings.TrimSpace(string(startRaw)))
		return
	}
	var startRes struct {
		CascadeID string `json:"cascadeId"`
	}
	if err := json.Unmarshal(startRaw, &startRes); err != nil || strings.TrimSpace(startRes.CascadeID) == "" {
		cleanupStagedMediaPaths(msgMap)
		annotateUpstreamErrorHeader(w.Header(), http.StatusBadGateway, nil)
		writeRPCError(w, http.StatusBadGateway, "upstream StartCascade returned empty cascadeId")
		return
	}
	sideID := strings.TrimSpace(startRes.CascadeID)

	// Best-effort resolve forkStepIndex before sending when stepIndex was not explicitly specified.
	if requestedForkStep == nil && parentID != "" && port > 0 {
		if preRaw, preErr := p.fetchUpstreamTrajectoryWithMaxAgeContext(r.Context(), sideID, port, token, 0); preErr == nil && preRaw != nil {
			if origin := extractBranchOrigin(preRaw, preRaw.Trajectory.Steps); origin != nil && origin.ForkStepIndex >= 0 {
				si := origin.ForkStepIndex
				requestedForkStep = &si
			}
		}
	}

	msgMap["cascadeId"] = sideID

	// Inherit model & cascadeConfig from parent cascade or requested model
	p.ensureLiveModels(r.Context())
	targetModel := strings.TrimSpace(req.Model)
	var cfgObj interface{}
	if parentID != "" && port > 0 {
		if cfg := p.GetCascadeConfig(parentID, port, token); len(cfg) > 0 {
			_ = json.Unmarshal(cfg, &cfgObj)
		}
		if targetModel == "" {
			targetModel, _ = GetCascadeModel(parentID)
		}
	}
	if targetModel == "" {
		targetModel = liveModels.defaultSendableModelID("gemini-3.8-flash-high")
	}
	isCLI := p.IsCLIUpstream()
	allowSynth := p.allowSyntheticOrchestrator()
	resolvedStart := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
	logModelDowngrade("BtwStart", sideID, resolvedStart)
	var recordedStartModel string
	if modelEnum := resolvedStart.Enum; modelEnum != "" {
		canonicalName := resolvedStart.CanonicalName
		if canonicalName == "" {
			canonicalName = targetModel
		}
		cfgObj = applyModelToCascadeConfigForMode(cfgObj, modelEnum, canonicalName, allowSynth)
		recordedName := effectiveCascadeModelName(cfgObj, canonicalName)
		recordedStartModel = recordedName
		if cfgBytes, err := json.Marshal(cfgObj); err == nil {
			SetCascadeModel(sideID, recordedName, cfgBytes)
		}
		SetCascadePlanExecute(sideID, cascadeConfigHasPlanExecute(cfgObj))
	} else if patchedCfg, recModel, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, sideID, "BtwStart", isCLI); changed {
		cfgObj = patchedCfg
		if recModel != "" {
			recordedStartModel = recModel
			if cfgBytes, err := json.Marshal(cfgObj); err == nil {
				SetCascadeModel(sideID, recModel, cfgBytes)
			}
		}
		SetCascadePlanExecute(sideID, cascadeConfigHasPlanExecute(cfgObj))
	}
	if cfgObj != nil {
		cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
		msgMap["cascadeConfig"] = cfgObj
		applyOrchestratorAgentSpec(msgMap, cfgObj)
	}

	if r.Context().Err() != nil {
		cleanupStagedMediaPaths(msgMap)
		return
	}
	sendCtx, sendCancel := context.WithTimeout(context.WithoutCancel(r.Context()), sendUserCascadeUpstreamTimeout)
	defer sendCancel()
	sendRaw, sendCode, sendErr := p.callUpstreamRPCLong(sendCtx, "SendUserCascadeMessage", msgMap)
	if sendErr != nil {
		annotateUpstreamErrorHeader(w.Header(), sendCode, []byte(sendErr.Error()))
		writeRPCError(w, sendCode, sendErr.Error())
		return
	}
	if sendCode != http.StatusOK {
		annotateUpstreamErrorHeader(w.Header(), sendCode, sendRaw)
		writeRPCError(w, sendCode, strings.TrimSpace(string(sendRaw)))
		return
	}
	sendCommitted = true
	if len(hydratedMediaIDs) > 0 {
		if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
			MarkAttachmentsSentInInbox(inbox, hydratedMediaIDs)
		}
	}
	if dedupKey != "" {
		recordBtwStartDedupCascadeID(dedupKey, sideID)
	}

	title := strings.TrimSpace(req.Question)
	if title == "" {
		title = strings.TrimSpace(req.Quote)
	}
	if title == "" && len(req.ContextItems) > 0 {
		if cm, ok := req.ContextItems[0].(map[string]interface{}); ok {
			if lbl, _ := cm["label"].(string); strings.TrimSpace(lbl) != "" {
				title = "@" + strings.TrimSpace(lbl)
			}
		}
	}
	if rTitle := []rune(title); len(rTitle) > 60 {
		title = string(rTitle[:60]) + "..."
	}
	entry := BtwSideQuestionEntry{
		CascadeID:       sideID,
		ParentCascadeID: parentID,
		Title:           title,
		Question:        strings.TrimSpace(req.Question),
		Quote:           strings.TrimSpace(req.Quote),
		Status:          "CASCADE_RUN_STATUS_RUNNING",
		CreatedAt:       time.Now().UTC().Format(time.RFC3339),
		ForkStepIndex:   requestedForkStep,
		TurnCount:       1,
	}
	defaultBtwTracker.record(entry)
	if title != "" {
		setCachedCascadeTitle(sideID, title)
	}
	ClearTrajectoryCache(sideID)
	MarkCascadeMutated(sideID, 4*time.Second)
	p.NoteActiveSideQuestion(sideID)
	p.invalidateAllTrajectories()
	if parentID != "" {
		p.notifyStreamTouch(parentID)
	}

	// Best-effort annotation sync onto parent cascade so Antigravity desktop shows this side question too.
	if parentID != "" {
		pid := parentID
		entryCopy := entry
		safeGo("btw.syncParentAnnotations", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			ids, tmap := p.collectMergedParentSideQuestions(ctx, pid, "", &entryCopy)
			_, _, _ = p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
				"cascadeIds":       []string{pid},
				"mergeAnnotations": true,
				"annotations": map[string]interface{}{
					"sideQuestionCascadeIds": ids,
					"sideQuestionTitles":     tmap,
				},
			})
		})
	}

	resp := map[string]interface{}{
		"ok":              true,
		"cascadeId":       sideID,
		"parentCascadeId": parentID,
		"title":           title,
		"question":        entry.Question,
		"quote":           entry.Quote,
		"createdAt":       entry.CreatedAt,
	}
	if requestedForkStep != nil {
		resp["forkStepIndex"] = *requestedForkStep
	}
	if recordedStartModel != "" {
		resp["model"] = recordedStartModel
	}
	writeJSONStatus(w, http.StatusOK, resp)
}

func (p *Proxy) handleBtwReply(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID          string        `json:"cascadeId"`
		Message            string        `json:"message"`
		Question           string        `json:"question"`
		Model              string        `json:"model"`
		ClientMessageID    string        `json:"clientMessageId"`
		Attachments        []interface{} `json:"attachments"`
		Media              []interface{} `json:"media"`
		MediaAttachmentIDs []string      `json:"mediaAttachmentIds"`
		ContextItems       []interface{} `json:"contextItems"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<20)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sideID := strings.TrimSpace(req.CascadeID)
	if sideID == "" {
		writeRPCError(w, http.StatusBadRequest, "cascadeId is required")
		return
	}
	text := strings.TrimSpace(firstNonEmpty(req.Message, req.Question))
	if text == "" && len(req.Attachments) == 0 && len(req.Media) == 0 && len(req.MediaAttachmentIDs) == 0 && len(req.ContextItems) == 0 {
		writeRPCError(w, http.StatusBadRequest, "message is required")
		return
	}
	clientMsgID := strings.TrimSpace(r.Header.Get("X-Client-Message-Id"))
	if clientMsgID == "" {
		clientMsgID = strings.TrimSpace(req.ClientMessageID)
	}
	sendCommitted := false
	if clientMsgID != "" {
		dedupKey := "btw:reply:" + clientMsgID
		dup, recordedAt := p.checkAndRecordMessageDedupAt(dedupKey, 90*time.Second)
		if dup {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":        true,
				"deduped":   true,
				"cascadeId": sideID,
			})
			return
		}
		defer func() {
			if !sendCommitted {
				p.releaseMessageDedup(dedupKey, recordedAt)
			}
		}()
	}

	port, token := p.ActiveUpstream()
	replyItems := []interface{}{}
	if text != "" || (len(req.Attachments) == 0 && len(req.ContextItems) == 0) {
		replyItems = append(replyItems, map[string]interface{}{"text": text})
	}
	msgMap := map[string]interface{}{
		"cascadeId": sideID,
		"items":     replyItems,
	}
	defer func() {
		if !sendCommitted {
			cleanupStagedMediaPaths(msgMap)
		}
	}()
	if len(req.Media) > 0 {
		mediaCopy := make([]interface{}, len(req.Media))
		copy(mediaCopy, req.Media)
		msgMap["media"] = mediaCopy
	}
	if len(req.MediaAttachmentIDs) > 0 {
		rawIDs := make([]interface{}, 0, len(req.MediaAttachmentIDs))
		for _, id := range req.MediaAttachmentIDs {
			rawIDs = append(rawIDs, id)
		}
		msgMap["mediaAttachmentIds"] = rawIDs
	}
	var hydratedMediaIDs []string
	if len(req.MediaAttachmentIDs) > 0 || len(req.Media) > 0 {
		inbox, _ := AttachmentInboxDir()
		_, hIDs, err := hydrateMediaAttachmentIDs(msgMap, inbox, false)
		if err != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidAttachments)
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		hydratedMediaIDs = hIDs
	}
	if len(req.Attachments) > 0 {
		msgMap["attachments"] = req.Attachments
		_, attMediaIDs, err := applyAttachmentsToMessageDetailedForLang(msgMap, false, resolveRequestUILang(r))
		if err != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidAttachments)
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		hydratedMediaIDs = append(hydratedMediaIDs, attMediaIDs...)
	}
	if _, hasMedia := msgMap["media"]; hasMedia {
		if imgErr := validateInlineMediaImages(msgMap); imgErr != nil {
			w.Header().Set(HeaderMgyError, ErrCodeInvalidImage)
			writeRPCError(w, http.StatusBadRequest, imgErr.Error())
			return
		}
	}
	if len(req.ContextItems) > 0 {
		msgMap["contextItems"] = req.ContextItems
		if _, err := appendNormalizedContextItems(msgMap); err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if err := validateRawScopeItems(msgMap); err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, slashErr := p.expandSlashCommandsForLang(r.Context(), msgMap, resolveRequestUILang(r)); slashErr != nil {
		w.Header().Set(HeaderMgyError, ErrCodeInvalidSlashCommand)
		writeRPCError(w, http.StatusBadRequest, slashErr.Error())
		return
	}
	applyClientMessageID(msgMap, clientMsgID)

	p.ensureLiveModels(r.Context())
	targetModel := strings.TrimSpace(req.Model)
	var cfgObj interface{}
	if port > 0 {
		if cfg := p.GetCascadeConfig(sideID, port, token); len(cfg) > 0 {
			_ = json.Unmarshal(cfg, &cfgObj)
		}
		if targetModel == "" {
			targetModel, _ = GetCascadeModel(sideID)
		}
		if entry, ok := defaultBtwTracker.getSide(sideID); ok && entry.ParentCascadeID != "" {
			if cfgObj == nil {
				if cfg := p.GetCascadeConfig(entry.ParentCascadeID, port, token); len(cfg) > 0 {
					_ = json.Unmarshal(cfg, &cfgObj)
				}
			}
			if targetModel == "" {
				targetModel, _ = GetCascadeModel(entry.ParentCascadeID)
			}
		}
	}
	if targetModel == "" {
		targetModel = liveModels.defaultSendableModelID("gemini-3.8-flash-high")
	}
	isCLI := p.IsCLIUpstream()
	allowSynth := p.allowSyntheticOrchestrator()
	resolvedReply := liveModels.resolveSendableModelForUpstream(targetModel, isCLI)
	logModelDowngrade("BtwReply", sideID, resolvedReply)
	if modelEnum := resolvedReply.Enum; modelEnum != "" {
		canonicalName := resolvedReply.CanonicalName
		if canonicalName == "" {
			canonicalName = targetModel
		}
		cfgObj = applyModelToCascadeConfigForMode(cfgObj, modelEnum, canonicalName, allowSynth)
		recordedName := effectiveCascadeModelName(cfgObj, canonicalName)
		if cfgBytes, err := json.Marshal(cfgObj); err == nil {
			SetCascadeModel(sideID, recordedName, cfgBytes)
		}
		SetCascadePlanExecute(sideID, cascadeConfigHasPlanExecute(cfgObj))
	} else if patchedCfg, recModel, changed := sanitizeCascadeConfigModelForSendMode(cfgObj, sideID, "BtwReply", isCLI); changed {
		cfgObj = patchedCfg
		if recModel != "" {
			if cfgBytes, err := json.Marshal(cfgObj); err == nil {
				SetCascadeModel(sideID, recModel, cfgBytes)
			}
		}
		SetCascadePlanExecute(sideID, cascadeConfigHasPlanExecute(cfgObj))
	}
	if cfgObj != nil {
		cfgObj = stripPermissionFieldsFromCascadeConfig(cfgObj)
		msgMap["cascadeConfig"] = cfgObj
		applyOrchestratorAgentSpec(msgMap, cfgObj)
	}

	if r.Context().Err() != nil {
		cleanupStagedMediaPaths(msgMap)
		return
	}
	replySendCtx, replySendCancel := context.WithTimeout(context.WithoutCancel(r.Context()), sendUserCascadeUpstreamTimeout)
	defer replySendCancel()
	sendRaw, sendCode, sendErr := p.callUpstreamRPCLong(replySendCtx, "SendUserCascadeMessage", msgMap)
	if sendErr != nil {
		annotateUpstreamErrorHeader(w.Header(), sendCode, []byte(sendErr.Error()))
		writeRPCError(w, sendCode, sendErr.Error())
		return
	}
	if sendCode != http.StatusOK {
		annotateUpstreamErrorHeader(w.Header(), sendCode, sendRaw)
		writeRPCError(w, sendCode, strings.TrimSpace(string(sendRaw)))
		return
	}
	sendCommitted = true
	if len(hydratedMediaIDs) > 0 {
		if inbox, err := AttachmentInboxDir(); err == nil && inbox != "" {
			MarkAttachmentsSentInInbox(inbox, hydratedMediaIDs)
		}
	}

	ClearTrajectoryCache(sideID)
	MarkCascadeMutated(sideID, 4*time.Second)
	p.NoteActiveSideQuestion(sideID)
	p.invalidateAllTrajectories()
	p.notifyStreamTouch(sideID)
	if entry, ok := defaultBtwTracker.getSide(sideID); ok {
		entry.Status = "CASCADE_RUN_STATUS_RUNNING"
		entry.cachedStepCount = 0
		defaultBtwTracker.record(entry)
		if entry.ParentCascadeID != "" {
			p.notifyStreamTouch(entry.ParentCascadeID)
		}
	}

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": sideID,
	})
}

func (p *Proxy) handleBtwCancel(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID string `json:"cascadeId"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sideID := strings.TrimSpace(req.CascadeID)
	if sideID == "" {
		writeRPCError(w, http.StatusBadRequest, "cascadeId is required")
		return
	}
	raw, code, err := p.callUpstreamRPC(r.Context(), "CancelCascadeInvocation", map[string]interface{}{
		"cascadeId": sideID,
	})
	if err != nil {
		annotateUpstreamErrorHeader(w.Header(), code, []byte(err.Error()))
		writeRPCError(w, code, err.Error())
		return
	}
	if code != http.StatusOK {
		annotateUpstreamErrorHeader(w.Header(), code, raw)
		writeRPCError(w, code, strings.TrimSpace(string(raw)))
		return
	}
	ClearTrajectoryCache(sideID)
	p.invalidateAllTrajectories()
	p.notifyStreamTouch(sideID)
	if entry, ok := defaultBtwTracker.getSide(sideID); ok && entry.ParentCascadeID != "" {
		p.notifyStreamTouch(entry.ParentCascadeID)
	}
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":        true,
		"cascadeId": sideID,
	})
}

// handleBtwPromote promotes an active /btw side question into a standalone conversation
// (aligned with Antigravity 2.39+ desktop "Continue as a New Conversation"):
//  1. Rejects while the side question is actively running.
//  2. Calls upstream ForkConversation(sourceCascadeId: sideID, forkAtStepIndex: -1, targetForkWorkspace).
//  3. Inherits model/config and records fork lineage onto the true non-side-question parent.
//  4. Deletes the ephemeral side-question cascade upstream and prunes it from parent annotations & tracker.
func (p *Proxy) handleBtwPromote(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID       string `json:"cascadeId"`
		ParentCascadeID string `json:"parentCascadeId"`
		CreateWorktree  bool   `json:"createWorktree"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sideID := strings.TrimSpace(req.CascadeID)
	if sideID == "" {
		writeRPCError(w, http.StatusBadRequest, "cascadeId is required")
		return
	}

	port, token := p.ActiveUpstream()
	parentID := strings.TrimSpace(req.ParentCascadeID)
	originalParentID := ""
	if entry, ok := defaultBtwTracker.getSide(sideID); ok {
		if parentID == "" {
			parentID = strings.TrimSpace(entry.ParentCascadeID)
		}
	}

	// Best-effort inspect side trajectory to block promotion while running and resolve the true
	// non-side-question ancestor (matching Antigravity desktop's parentReferences resolution).
	if port > 0 {
		if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(r.Context(), sideID, port, token, 1500*time.Millisecond); err == nil && rawResp != nil {
			if rawResp.Status == "CASCADE_RUN_STATUS_RUNNING" {
				writeRPCError(w, http.StatusConflict, i18n.CatFor(i18n.ResolveLang(resolveRequestUILang(r)), "proxy.btw.cannot_continue_as_a_new_conversatio"))
				return
			}
			for i := len(rawResp.Trajectory.ParentReferences) - 1; i >= 0; i-- {
				ref := rawResp.Trajectory.ParentReferences[i]
				refCID := strings.TrimSpace(ref.ConversationID)
				if refCID == "" || refCID == sideID {
					continue
				}
				if parentID == "" {
					parentID = refCID
				}
				if originalParentID == "" && ref.TrajectoryType != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION" {
					originalParentID = refCID
				}
			}
		}
	}
	if originalParentID == "" {
		originalParentID = parentID
	}

	target := "FORK_TARGET_CURRENT_WORKSPACE"
	if req.CreateWorktree {
		target = "FORK_TARGET_NEW_WORKTREE"
	}
	forkPayload := map[string]interface{}{
		"sourceCascadeId":     sideID,
		"forkAtStepIndex":     -1,
		"targetForkWorkspace": target,
	}
	forkCtx, forkCancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer forkCancel()
	body, status, err := p.callUpstreamRPC(forkCtx, "ForkConversation", forkPayload)
	if err != nil {
		annotateUpstreamErrorHeader(w.Header(), status, []byte(err.Error()))
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		annotateUpstreamErrorHeader(w.Header(), status, body)
		writeRPCError(w, status, strings.TrimSpace(string(body)))
		return
	}

	var resp map[string]interface{}
	if err := json.Unmarshal(body, &resp); err != nil {
		writeRPCError(w, http.StatusBadGateway, "upstream ForkConversation response decode failed")
		return
	}
	newCID, _ := resp["newCascadeId"].(string)
	if newCID == "" {
		newCID, _ = resp["cascadeId"].(string)
	}
	if newCID == "" {
		newCID, _ = resp["cascade_id"].(string)
	}
	newCID = strings.TrimSpace(newCID)
	if newCID == "" {
		writeRPCError(w, http.StatusBadGateway, "upstream ForkConversation returned empty cascadeId")
		return
	}

	// Capture display title of the side question before deleting it so clients can
	// display an immediate header title when navigating to the promoted standalone chat.
	promotedTitle := ""
	if entry, ok := defaultBtwTracker.getSide(sideID); ok {
		promotedTitle = strings.TrimSpace(entry.Title)
	}
	if promotedTitle == "" {
		promotedTitle = strings.TrimSpace(getCachedCascadeTitleAny(sideID))
	}
	if promotedTitle == "" && port > 0 {
		promotedTitle = strings.TrimSpace(p.lookupCascadeTitle(sideID, port, token))
	}

	// Inherit model & cascade config from the side question onto the newly promoted conversation.
	sideModel, sideCfg := GetCascadeModel(sideID)
	var cfgBytes json.RawMessage
	if len(sideCfg) > 0 {
		cfgBytes = sideCfg
	} else if port > 0 {
		if cfg := p.GetCascadeConfig(sideID, port, token); len(cfg) > 0 {
			cfgBytes = cfg
		}
	}
	if sideModel != "" || len(cfgBytes) > 0 {
		SetCascadeModel(newCID, sideModel, cfgBytes)
	}
	if promotedTitle != "" {
		setCachedCascadeTitle(newCID, promotedTitle)
	}

	originalParentTitle := ""
	if originalParentID != "" && originalParentID != newCID {
		if port > 0 {
			originalParentTitle = p.lookupCascadeTitle(originalParentID, port, token)
		}
		if originalParentTitle == "" {
			originalParentTitle = getCachedCascadeTitleAny(originalParentID)
		}
	}
	// Always persist promoted standalone lineage (even for orphan side questions without an
	// originalParentID) so newCID can never be misclassified back into side-question mode.
	recordPromotedForkLineage(newCID, sideID, originalParentID, originalParentTitle, req.CreateWorktree)

	// Clean up the ephemeral side question (mirroring Antigravity desktop A9c cleanup):
	// snapshot sibling side questions on parent BEFORE pruning so desktop-created siblings stay intact.
	var keepSideIDs []string
	keepSideTitles := make(map[string]string)
	hasParentAnnotationUpdate := false
	if parentID != "" && port > 0 {
		if rawEntries, _, errAll := p.fetchAllTrajectoriesEntriesMaxAge(forkCtx, port, token, 0); errAll == nil {
			if rawParent, ok := rawEntries[parentID]; ok && len(rawParent) > 0 {
				var parentSum parsedSummaryForBtw
				if json.Unmarshal(rawParent, &parentSum) == nil {
					for _, sid := range parentSum.Annotations.SideQuestionCascadeIDs {
						if sid == "" || sid == sideID || IsDeletedCascade(sid) {
							continue
						}
						keepSideIDs = append(keepSideIDs, sid)
						if t := strings.TrimSpace(parentSum.Annotations.SideQuestionTitles[sid]); t != "" {
							keepSideTitles[sid] = t
						}
					}
					hasParentAnnotationUpdate = true
				}
			}
		}
	}

	RecordDeletedCascade(sideID)
	p.ClearActiveSideQuestion(sideID)
	defaultBtwTracker.remove(sideID)
	defaultBtwTracker.remove(newCID)
	p.liveTextTranslator.PurgeCascade(sideID)
	ClearTrajectoryCache(sideID)
	ClearTrajectoryCache(newCID)
	defaultSummaryEnrichment.Invalidate(sideID)
	defaultSummaryEnrichment.Invalidate(newCID)
	invalidateRawSummaryParsedCache(sideID, newCID)
	ClearCascadeMuted(sideID)
	ClearCascadeRevertEpoch(sideID)
	ClearAttentionDismissed(sideID, "all")
	ClearManagedQueueStateForCascade(sideID)
	p.summariesHub.DeleteEntry(sideID)
	p.MarkDraftDeletedForCascade(sideID)

	// Delete the ephemeral side-question trajectory upstream and prune parent annotations.
	cleanupCtx, cleanupCancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cleanupCancel()
	if delBody, delCode, delErr := p.callUpstreamRPC(cleanupCtx, "DeleteCascadeTrajectory", map[string]interface{}{
		"cascadeId": sideID,
	}); delErr == nil && delCode >= 500 && cascadeIDRe.MatchString(sideID) && isBrainDirNotEmptyDeleteError(delBody, sideID) {
		if brainDir := p.resolveAntigravitySubPath("brain", sideID); brainDir != "" {
			if rmErr := os.RemoveAll(brainDir); rmErr == nil {
				_, _, _ = p.callUpstreamRPC(cleanupCtx, "DeleteCascadeTrajectory", map[string]interface{}{
					"cascadeId": sideID,
				})
			}
		}
	}
	if parentID != "" {
		if !hasParentAnnotationUpdate {
			entries := defaultBtwTracker.listForParent(parentID)
			for _, e := range entries {
				if e.CascadeID == "" || e.CascadeID == sideID || IsDeletedCascade(e.CascadeID) {
					continue
				}
				keepSideIDs = append(keepSideIDs, e.CascadeID)
				if e.Title != "" {
					keepSideTitles[e.CascadeID] = e.Title
				}
			}
		}
		if keepSideIDs == nil {
			keepSideIDs = []string{}
		}
		_, _, _ = p.callUpstreamRPC(cleanupCtx, "UpdateConversationAnnotations", map[string]interface{}{
			"cascadeIds":       []string{parentID},
			"mergeAnnotations": true,
			"annotations": map[string]interface{}{
				"sideQuestionCascadeIds": keepSideIDs,
				"sideQuestionTitles":     keepSideTitles,
			},
		})
		p.notifyStreamTouch(parentID)
	}

	p.invalidateAllTrajectories()
	p.notifyStreamTouch(newCID)

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":                    true,
		"cascadeId":             newCID,
		"title":                 promotedTitle,
		"promotedFromCascadeId": sideID,
		"parentCascadeId":       originalParentID,
		"parentTitle":           originalParentTitle,
		"createWorktree":        req.CreateWorktree,
	})
}

// collectMergedParentSideQuestions merges upstream parent annotations with locally tracked
// side questions so desktop-created or pre-restart siblings are never clobbered on add/delete.
func (p *Proxy) collectMergedParentSideQuestions(ctx context.Context, parentID, excludeSideID string, extraEntry *BtwSideQuestionEntry) ([]string, map[string]string) {
	ids := make([]string, 0, 8)
	titles := make(map[string]string)
	seen := make(map[string]bool)
	addOne := func(sid, title string) {
		sid = strings.TrimSpace(sid)
		if sid == "" || sid == excludeSideID || IsDeletedCascade(sid) {
			return
		}
		if !seen[sid] {
			seen[sid] = true
			ids = append(ids, sid)
		}
		if t := strings.TrimSpace(title); t != "" {
			if _, has := titles[sid]; !has {
				titles[sid] = t
			}
		}
	}

	if p != nil && parentID != "" {
		port, token := p.ActiveUpstream()
		if port > 0 {
			if rawEntries, _, err := p.fetchAllTrajectoriesEntriesMaxAge(ctx, port, token, 0); err == nil {
				if rawParent, ok := rawEntries[parentID]; ok && len(rawParent) > 0 {
					var parentSum parsedSummaryForBtw
					if json.Unmarshal(rawParent, &parentSum) == nil {
						for _, sid := range parentSum.Annotations.SideQuestionCascadeIDs {
							addOne(sid, parentSum.Annotations.SideQuestionTitles[sid])
						}
					}
				}
			}
		}
	}
	for _, e := range defaultBtwTracker.listForParent(parentID) {
		addOne(e.CascadeID, e.Title)
	}
	if extraEntry != nil {
		addOne(extraEntry.CascadeID, extraEntry.Title)
	}
	return ids, titles
}

// collectDescendantSideQuestionIDs returns all active direct and nested /btw side-question cascade IDs
// attached to parentID (from both the in-memory tracker and cached upstream parent annotations),
// excluding any known standalone or non-side-question cascades.
func (p *Proxy) collectDescendantSideQuestionIDs(parentID string) []string {
	root := strings.TrimSpace(parentID)
	if root == "" {
		return nil
	}
	visited := map[string]bool{root: true}
	queue := []string{root}
	var out []string

	tryAdd := func(rawID string) {
		sid := strings.TrimSpace(rawID)
		if sid == "" || visited[sid] || !cascadeIDRe.MatchString(sid) {
			return
		}
		if isKnownStandaloneCascade(sid) {
			return
		}
		if rawChild, ok := p.lookupCachedSummaryRaw(sid); ok && len(rawChild) > 0 && !isSideQuestionRawSummary(sid, rawChild) {
			return
		}
		visited[sid] = true
		out = append(out, sid)
		queue = append(queue, sid)
	}

	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, entry := range defaultBtwTracker.listForParent(cur) {
			tryAdd(entry.CascadeID)
		}
		if rawParent, ok := p.lookupCachedSummaryRaw(cur); ok && len(rawParent) > 0 {
			for _, sid := range extractSideQuestionIDsFromRawSummary(rawParent) {
				tryAdd(sid)
			}
		}
	}
	return out
}

// notifySideQuestionDeleted cleans up tracker state and refreshes the parent's stream when a side question is deleted.
func (p *Proxy) notifySideQuestionDeleted(sideID string) {
	if sideID == "" {
		return
	}
	parentID := defaultBtwTracker.remove(sideID)
	if parentID != "" {
		p.notifyStreamTouch(parentID)
		pid, sidCopy := parentID, sideID
		safeGo("btw.pruneParentAnnotations", func() {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			keepIDs, titlesMap := p.collectMergedParentSideQuestions(ctx, pid, sidCopy, nil)
			_, _, _ = p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", map[string]interface{}{
				"cascadeIds":       []string{pid},
				"mergeAnnotations": true,
				"annotations": map[string]interface{}{
					"sideQuestionCascadeIds": keepIDs,
					"sideQuestionTitles":     titlesMap,
				},
			})
		})
	}
}

func (p *Proxy) handleBtwList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parentID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	if parentID == "" {
		writeRPCError(w, http.StatusBadRequest, "cascadeId is required")
		return
	}

	port, token := p.ActiveUpstream()
	items := p.collectSideQuestionEntries(r.Context(), parentID, port, token)
	items = p.ApplySideQuestionEntriesTranslations(items, extractRequestLangHint(r), true)

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"parentCascadeId": parentID,
		"items":           items,
	})
}

type parsedSummaryForBtw struct {
	Status         string `json:"status"`
	Summary        string `json:"summary"`
	StepCount      int    `json:"stepCount"`
	CreatedTime    string `json:"createdTime"`
	TrajectoryType string `json:"trajectoryType"`
	Annotations    struct {
		SideQuestionCascadeIDs []string          `json:"sideQuestionCascadeIds"`
		SideQuestionTitles     map[string]string `json:"sideQuestionTitles"`
	} `json:"annotations"`
}

const btwTrackerStalePruneGrace = 15 * time.Second

func (p *Proxy) collectSideQuestionEntries(ctx context.Context, parentID string, port int, token string) []BtwSideQuestionEntry {
	tracked := defaultBtwTracker.listForParent(parentID)
	items := make([]BtwSideQuestionEntry, 0, len(tracked))
	seen := make(map[string]int, len(tracked))
	for _, it := range tracked {
		if IsDeletedCascade(it.CascadeID) || isKnownStandaloneCascade(it.CascadeID) {
			continue
		}
		seen[it.CascadeID] = len(items)
		items = append(items, it)
	}

	var (
		hasSummaries    bool
		totalSummaries  int
		rawParent       json.RawMessage
		parentSum       parsedSummaryForBtw
		hasParent       bool
		sideRaw         map[string]json.RawMessage
		sideSummaries   map[string]parsedSummaryForBtw
	)
	if port > 0 {
		err := p.readAllTrajectoriesEntriesSubsetMaxAge(ctx, port, token, allTrajectoriesTTL, func(entries map[string]json.RawMessage) {
			totalSummaries = len(entries)
			rawParent = entries[parentID]
			if len(items) > 0 {
				sideRaw = make(map[string]json.RawMessage, len(items))
				for _, it := range items {
					if raw, ok := entries[it.CascadeID]; ok && len(raw) > 0 {
						sideRaw[it.CascadeID] = raw
					}
				}
			}
		})
		if err == nil {
			hasSummaries = true
			if len(rawParent) > 0 && json.Unmarshal(rawParent, &parentSum) == nil {
				hasParent = true
				var missingSideIDs []string
				for _, sid := range parentSum.Annotations.SideQuestionCascadeIDs {
					if sid == "" || IsDeletedCascade(sid) || isKnownStandaloneCascade(sid) {
						continue
					}
					if _, loaded := sideRaw[sid]; !loaded {
						missingSideIDs = append(missingSideIDs, sid)
					}
				}
				if len(missingSideIDs) > 0 {
					_ = p.readAllTrajectoriesEntriesSubsetMaxAge(ctx, port, token, allTrajectoriesTTL, func(entries map[string]json.RawMessage) {
						if sideRaw == nil {
							sideRaw = make(map[string]json.RawMessage, len(missingSideIDs))
						}
						for _, sid := range missingSideIDs {
							if raw, ok := entries[sid]; ok && len(raw) > 0 {
								sideRaw[sid] = raw
							}
						}
					})
				}
			}
			if len(sideRaw) > 0 {
				sideSummaries = make(map[string]parsedSummaryForBtw, len(sideRaw))
				for sid, raw := range sideRaw {
					var sum parsedSummaryForBtw
					if json.Unmarshal(raw, &sum) == nil {
						sideSummaries[sid] = sum
					}
				}
			}
		}
	}

	if hasSummaries {
		parentSideSet := make(map[string]bool)
		if hasParent {
			for _, sid := range parentSum.Annotations.SideQuestionCascadeIDs {
				if sid == "" || IsDeletedCascade(sid) || isKnownStandaloneCascade(sid) {
					continue
				}
				parentSideSet[sid] = true
				title := strings.TrimSpace(parentSum.Annotations.SideQuestionTitles[sid])
				sideSum, hasSum := sideSummaries[sid]
				if idx, exists := seen[sid]; exists {
					if hasSum && sideSum.Status != "" {
						items[idx].Status = sideSum.Status
					}
					if title != "" && isDefaultSideQuestionTitle(items[idx].Title) {
						items[idx].Title = title
					}
					if items[idx].CreatedAt == "" && sideSum.CreatedTime != "" {
						items[idx].CreatedAt = sideSum.CreatedTime
					}
				} else {
					e := BtwSideQuestionEntry{
						CascadeID:       sid,
						ParentCascadeID: parentID,
						Title:           firstNonEmpty(title, sideSum.Summary, "Side question"),
						Question:        firstNonEmpty(title, sideSum.Summary),
						Status:          sideSum.Status,
						CreatedAt:       sideSum.CreatedTime,
					}
					defaultBtwTracker.record(e)
					seen[sid] = len(items)
					items = append(items, e)
				}
			}
		}
		// Prune stale in-memory tracker entries deleted or promoted to standalone upstream on Desktop.
		if totalSummaries > 0 && len(items) > 0 {
			now := time.Now()
			filtered := items[:0]
			for _, it := range items {
				sideSum, hasSum := sideSummaries[it.CascadeID]
				if isKnownStandaloneCascade(it.CascadeID) || (hasSum && sideSum.TrajectoryType != "" && sideSum.TrajectoryType != "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION") {
					defaultBtwTracker.remove(it.CascadeID)
					continue
				}
				if !hasSum && !parentSideSet[it.CascadeID] {
					withinGrace := false
					if strings.TrimSpace(it.CreatedAt) != "" {
						if ts, err := parseTime(it.CreatedAt); err == nil && now.Sub(ts) < btwTrackerStalePruneGrace {
							withinGrace = true
						}
					}
					if !withinGrace {
						defaultBtwTracker.remove(it.CascadeID)
						continue
					}
				}
				filtered = append(filtered, it)
			}
			items = filtered
		}
		for i := range items {
			sideSum, hasSum := sideSummaries[items[i].CascadeID]
			if hasSum && sideSum.Status != "" {
				items[i].Status = sideSum.Status
			}
			// Enrich forkStepIndex + branch-only preview when uncached or stepCount/status changed.
			needHydrate := items[i].ForkStepIndex == nil ||
				(hasSum && (items[i].cachedStepCount != sideSum.StepCount || items[i].cachedStatus != sideSum.Status)) ||
				(items[i].AnswerPreview == "" && items[i].Status != "CASCADE_RUN_STATUS_RUNNING")
			if needHydrate && port > 0 {
				if rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(ctx, items[i].CascadeID, port, token, 2*time.Second); err == nil && rawResp != nil {
					det := p.ParseTrajectoryDetailsCached(rawResp)
					forkIdx, _, q, _, _, preview, turns := extractSideQuestionBranchMessages(rawResp, det, items[i])
					if forkIdx >= 0 {
						fi := forkIdx
						items[i].ForkStepIndex = &fi
					}
					if q != "" {
						items[i].Question = q
						if isDefaultSideQuestionTitle(items[i].Title) {
							items[i].Title = truncateRunes(q, 60)
						}
					}
					if preview != "" {
						items[i].AnswerPreview = preview
					}
					if turns > 0 {
						items[i].TurnCount = turns
					}
					if det.Status != "" {
						items[i].Status = det.Status
					}
					if hasSum {
						items[i].cachedStepCount = sideSum.StepCount
						items[i].cachedStatus = sideSum.Status
					} else {
						items[i].cachedStepCount = det.TotalSteps
						items[i].cachedStatus = det.Status
					}
					defaultBtwTracker.record(items[i])
				}
			}
		}
	}
	return items
}

// buildSideQuestionCards builds inline branch cards anchored to parent messages for HTTP & WebSocket payloads.
func (p *Proxy) buildSideQuestionCards(ctx context.Context, parentID string, allMessages []CascadeMessageItem, port int, token string) []SideQuestionCardItem {
	return p.buildSideQuestionCardsForLang(ctx, parentID, allMessages, port, token, i18n.GetLang())
}

func (p *Proxy) buildSideQuestionCardsForLang(ctx context.Context, parentID string, allMessages []CascadeMessageItem, port int, token string, lang string) []SideQuestionCardItem {
	return p.buildSideQuestionCardsForLangWithHydrate(ctx, parentID, allMessages, port, token, lang, true)
}

func (p *Proxy) buildSideQuestionCardsForLangFast(parentID string, allMessages []CascadeMessageItem, lang string) ([]SideQuestionCardItem, bool) {
	if parentID == "" {
		return nil, false
	}
	tracked := defaultBtwTracker.listForParent(parentID)
	if len(tracked) == 0 {
		return nil, true
	}
	return formatSideQuestionCards(parentID, tracked, allMessages, lang), true
}

func (p *Proxy) buildSideQuestionCardsForLangWithHydrate(ctx context.Context, parentID string, allMessages []CascadeMessageItem, port int, token string, lang string, hydrate bool) []SideQuestionCardItem {
	if parentID == "" {
		return nil
	}
	var entries []BtwSideQuestionEntry
	if hydrate {
		entries = p.collectSideQuestionEntries(ctx, parentID, port, token)
	} else {
		entries = defaultBtwTracker.listForParent(parentID)
	}
	return formatSideQuestionCards(parentID, entries, allMessages, lang)
}

func formatSideQuestionCards(parentID string, entries []BtwSideQuestionEntry, allMessages []CascadeMessageItem, lang string) []SideQuestionCardItem {
	if len(entries) == 0 {
		return nil
	}
	defaultTitle := defaultSideQuestionTitleForLang(lang)
	out := make([]SideQuestionCardItem, 0, len(entries))
	for _, e := range entries {
		if IsDeletedCascade(e.CascadeID) {
			continue
		}
		forkIdx := -1
		if e.ForkStepIndex != nil {
			forkIdx = *e.ForkStepIndex
		}
		anchorID := resolveSideQuestionAnchorMessageID(allMessages, forkIdx)
		status := "done"
		switch e.Status {
		case "CASCADE_RUN_STATUS_RUNNING":
			status = "running"
		case "CASCADE_RUN_STATUS_ERROR":
			status = "error"
		}
		title := e.Title
		if isDefaultSideQuestionTitle(title) {
			title = firstNonEmpty(e.Question, defaultTitle)
		}
		out = append(out, SideQuestionCardItem{
			CascadeID:       e.CascadeID,
			ParentCascadeID: parentID,
			Title:           title,
			Question:        firstNonEmpty(e.Question, title),
			AnswerPreview:   e.AnswerPreview,
			Status:          status,
			ForkStepIndex:   forkIdx,
			AnchorMessageID: anchorID,
			TurnCount:       e.TurnCount,
			CreatedAt:       e.CreatedAt,
		})
	}
	return out
}

// resolveSideQuestionAnchorMessageID finds the parent message bubble that a side question branched from.

func isDefaultSideQuestionTitle(title string) bool {
	t := strings.TrimSpace(title)
	return t == "" || t == "旁路提问" || t == "旁路提問" || t == "旁路快问" || t == "旁路快問" || t == "サイド質問" || t == "Yan soru" || t == "Yan Soru" || t == "Hỏi nhanh nhánh phụ" || t == "사이드 질문" || t == "Pergunta paralela" || strings.EqualFold(t, "Side question") || strings.EqualFold(t, "Боковой вопрос") || strings.EqualFold(t, "Pregunta paralela") || strings.EqualFold(t, "Nebenfrage") || strings.EqualFold(t, "Question annexe") || strings.EqualFold(t, "Pertanyaan sampingan") || t == "คำถามแยก" || strings.EqualFold(t, "Domanda a latere") || strings.EqualFold(t, "Pytanie poboczne") || t == "سؤال جانبي" || strings.EqualFold(t, "Побічне запитання") || t == "שאלת צד" || strings.EqualFold(t, "Soalan sampingan")
}

func defaultSideQuestionTitleForLang(lang string) string {
	return i18n.CatFor(i18n.ResolveLang(lang), "proxy.btw.side_question")
}
func resolveSideQuestionAnchorMessageID(allMessages []CascadeMessageItem, forkStepIndex int) string {
	if len(allMessages) == 0 {
		return ""
	}
	if forkStepIndex >= 0 {
		bestID := ""
		bestFallbackID := ""
		for _, m := range allMessages {
			if m.StepIndex == nil {
				continue
			}
			if *m.StepIndex <= forkStepIndex {
				if m.Type == "agent" || m.Type == "user" {
					bestID = m.ID
				}
				if m.Type != "tools" && m.Type != "step_plan" {
					bestFallbackID = m.ID
				}
			}
		}
		if bestID != "" {
			return bestID
		}
		if bestFallbackID != "" {
			return bestFallbackID
		}
	}
	for i := len(allMessages) - 1; i >= 0; i-- {
		m := allMessages[i]
		if m.Type == "agent" || m.Type == "user" {
			return m.ID
		}
	}
	return allMessages[len(allMessages)-1].ID
}

// sideQuestionLiveSignature folds side-question live state into parent stream change detection.
func (p *Proxy) sideQuestionLiveSignature(parentID string) string {
	return p.sideQuestionLiveSignatureContext(context.Background(), parentID)
}

func (p *Proxy) sideQuestionLiveSignatureContext(ctx context.Context, parentID string) string {
	if parentID == "" {
		return ""
	}
	if ctx == nil {
		ctx = context.Background()
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return ""
	}
	tracked := defaultBtwTracker.listForParent(parentID)
	var (
		rawParent json.RawMessage
		sideRaw   map[string]json.RawMessage
	)
	err := p.readAllTrajectoriesEntriesSubsetMaxAge(ctx, port, token, allTrajectoriesTTL, func(entries map[string]json.RawMessage) {
		rawParent = entries[parentID]
		if len(tracked) > 0 {
			sideRaw = make(map[string]json.RawMessage, len(tracked))
			for _, it := range tracked {
				if raw, ok := entries[it.CascadeID]; ok && len(raw) > 0 {
					sideRaw[it.CascadeID] = raw
				}
			}
		}
	})
	if err != nil && len(tracked) == 0 {
		return ""
	}
	var sideIDs []string
	var missingSideIDs []string
	var seen map[string]bool
	if err == nil && len(rawParent) > 0 {
		var parentSum parsedSummaryForBtw
		if json.Unmarshal(rawParent, &parentSum) == nil && len(parentSum.Annotations.SideQuestionCascadeIDs) > 0 {
			seen = make(map[string]bool, len(parentSum.Annotations.SideQuestionCascadeIDs)+len(tracked))
			for _, sid := range parentSum.Annotations.SideQuestionCascadeIDs {
				if sid != "" && !IsDeletedCascade(sid) && !seen[sid] {
					seen[sid] = true
					sideIDs = append(sideIDs, sid)
					if _, loaded := sideRaw[sid]; !loaded {
						missingSideIDs = append(missingSideIDs, sid)
					}
				}
			}
		}
	}
	for _, it := range tracked {
		if it.CascadeID != "" && !IsDeletedCascade(it.CascadeID) {
			if seen == nil {
				seen = make(map[string]bool, len(tracked))
			}
			if !seen[it.CascadeID] {
				seen[it.CascadeID] = true
				sideIDs = append(sideIDs, it.CascadeID)
			}
		}
	}
	if len(sideIDs) == 0 {
		return ""
	}
	if err == nil && len(missingSideIDs) > 0 {
		_ = p.readAllTrajectoriesEntriesSubsetMaxAge(ctx, port, token, allTrajectoriesTTL, func(entries map[string]json.RawMessage) {
			if sideRaw == nil {
				sideRaw = make(map[string]json.RawMessage, len(missingSideIDs))
			}
			for _, sid := range missingSideIDs {
				if raw, ok := entries[sid]; ok && len(raw) > 0 {
					sideRaw[sid] = raw
				}
			}
		})
	}
	var sb strings.Builder
	for _, sid := range sideIDs {
		sb.WriteString(sid)
		sb.WriteByte(':')
		var sum parsedSummaryForBtw
		hasUpstream := false
		if err == nil {
			if rawSide := sideRaw[sid]; len(rawSide) > 0 && json.Unmarshal(rawSide, &sum) == nil {
				hasUpstream = true
			}
		}
		if hasUpstream {
			fmt.Fprintf(&sb, "%s:%d:%s;", sum.Status, sum.StepCount, sum.Summary)
		} else if e, ok := defaultBtwTracker.getSide(sid); ok {
			fmt.Fprintf(&sb, "%s:%d:%s;", e.Status, e.TurnCount, e.Title)
		} else {
			sb.WriteString("?;")
		}
	}
	return sb.String()
}

func (p *Proxy) handleBtwStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	sideID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
	if sideID == "" {
		writeRPCError(w, http.StatusBadRequest, "cascadeId is required")
		return
	}

	port, token := p.ActiveUpstream()
	if port <= 0 {
		writeRPCError(w, http.StatusServiceUnavailable, "no active Antigravity upstream")
		return
	}

	rawResp, err := p.fetchUpstreamTrajectory(sideID, port, token)
	if err != nil {
		writeRPCError(w, http.StatusBadGateway, err.Error())
		return
	}
	details := p.ParseTrajectoryDetailsCached(rawResp)
	entry, _ := defaultBtwTracker.getSide(sideID)

	langHint := extractRequestLangHint(r)
	liveTranslations := p.ApplyLiveTextTranslations(sideID, &details, langHint, true)

	forkStepIndex, branchMsgs, question, thinking, answer, answerPreview, turnCount := extractSideQuestionBranchMessages(rawResp, details, entry)
	if branchMsgs == nil {
		branchMsgs = []CascadeMessageItem{}
	}

	parentID := entry.ParentCascadeID
	parentTitle := ""
	forkTurnNumber := 0
	if origin := details.BranchOrigin; origin != nil {
		if parentID == "" {
			parentID = origin.ParentCascadeID
		}
		parentTitle = origin.ParentTitle
		forkTurnNumber = origin.ForkTurnNumber
	}

	isRunning := details.Status == "CASCADE_RUN_STATUS_RUNNING"
	rawTitle := firstNonEmpty(entry.Title, question, details.Title)
	title := rawTitle
	if translated := p.ApplySideQuestionEntriesTranslations([]BtwSideQuestionEntry{{CascadeID: sideID, Title: rawTitle}}, langHint, true); len(translated) == 1 && strings.TrimSpace(translated[0].Title) != "" {
		title = translated[0].Title
	}
	if title == rawTitle && strings.TrimSpace(details.Title) != "" && details.Title != rawTitle {
		if tr, ok := liveTranslations[strings.TrimSpace(rawTitle)]; ok && tr != "" {
			title = tr
		}
	}
	insertText := formatBtwInsertText(sideID, title, question, answer)

	if forkStepIndex >= 0 || answerPreview != "" || parentID != "" {
		updated := entry
		updated.CascadeID = sideID
		updated.ParentCascadeID = parentID
		updated.Title = firstNonEmpty(updated.Title, rawTitle)
		updated.Question = firstNonEmpty(updated.Question, question)
		updated.Status = details.Status
		if forkStepIndex >= 0 {
			fi := forkStepIndex
			updated.ForkStepIndex = &fi
		}
		if answerPreview != "" {
			updated.AnswerPreview = answerPreview
		}
		if turnCount > 0 {
			updated.TurnCount = turnCount
		}
		updated.cachedStepCount = details.TotalSteps
		updated.cachedStatus = details.Status
		defaultBtwTracker.record(updated)
	}

	resp := map[string]interface{}{
		"cascadeId":       sideID,
		"parentCascadeId": parentID,
		"parentTitle":     parentTitle,
		"forkStepIndex":   forkStepIndex,
		"forkTurnNumber":  forkTurnNumber,
		"status":          details.Status,
		"isRunning":       isRunning,
		"hasError":        details.HasError,
		"errorMessage":    details.ErrorMessage,
		"title":           title,
		"question":        question,
		"quote":           entry.Quote,
		"thinking":        thinking,
		"answer":          answer,
		"answerPreview":   answerPreview,
		"turnCount":       turnCount,
		"messages":        branchMsgs,
		"insertText":      insertText,
		"totalSteps":      details.TotalSteps,
	}
	if details.ActivePlan != nil {
		resp["activePlan"] = details.ActivePlan
	}
	if strings.TrimSpace(details.ActiveFocus) != "" {
		resp["activeFocus"] = details.ActiveFocus
	}
	if len(liveTranslations) > 0 {
		resp["liveTextTranslations"] = liveTranslations
	}
	writeJSONStatus(w, http.StatusOK, resp)
}

type btwStartDedupEntry struct {
	cascadeID string
	expiresAt time.Time
}

var (
	btwStartDedupMu      sync.Mutex
	btwStartDedupEntries = make(map[string]btwStartDedupEntry)
)

const (
	btwStartDedupTTL        = 90 * time.Second
	btwStartDedupMaxEntries = 512
)

func recordBtwStartDedupCascadeID(dedupKey, cascadeID string) {
	if dedupKey == "" || cascadeID == "" {
		return
	}
	now := time.Now()
	btwStartDedupMu.Lock()
	defer btwStartDedupMu.Unlock()
	if len(btwStartDedupEntries) >= btwStartDedupMaxEntries {
		for k, v := range btwStartDedupEntries {
			if now.After(v.expiresAt) {
				delete(btwStartDedupEntries, k)
			}
		}
		if len(btwStartDedupEntries) >= btwStartDedupMaxEntries {
			for k := range btwStartDedupEntries {
				delete(btwStartDedupEntries, k)
				break
			}
		}
	}
	btwStartDedupEntries[dedupKey] = btwStartDedupEntry{
		cascadeID: cascadeID,
		expiresAt: now.Add(btwStartDedupTTL),
	}
}

func lookupBtwStartDedupCascadeID(dedupKey string) string {
	if dedupKey == "" {
		return ""
	}
	now := time.Now()
	btwStartDedupMu.Lock()
	defer btwStartDedupMu.Unlock()
	e, ok := btwStartDedupEntries[dedupKey]
	if !ok {
		return ""
	}
	if now.After(e.expiresAt) {
		delete(btwStartDedupEntries, dedupKey)
		return ""
	}
	return e.cascadeID
}
