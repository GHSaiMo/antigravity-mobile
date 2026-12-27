package proxy

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Canonical single-source-of-truth conversation status & triage constants.
// All clients (iOS, Android, Web PWA, Desktop Web, Widgets, Live Activities, and Top-N Prewarm)
// consume these gateway-resolved values so cross-platform status and counts never diverge.
const (
	ResolvedStatusAction    = "ACTION"
	ResolvedStatusRunning   = "RUNNING"
	ResolvedStatusError     = "ERROR"
	ResolvedStatusCancelled = "CANCELLED"
	ResolvedStatusIdle      = "IDLE"

	ActionKindApproval = "approval"
	ActionKindQuestion = "question"
	ActionKindProceed  = "proceed"

	// Strictly mutually exclusive primary triage buckets (sum === total active non-archived).
	TriageBucketRunning   = "running"
	TriageBucketPending   = "pending" // Unified Action (approval/question/proceed) + Unread
	TriageBucketError     = "error"
	TriageBucketCompleted = "completed"

	// UnreadColdStartWindow prevents legacy conversations that have never recorded lastUserViewTime
	// from exploding unread counts for returning Desktop users while keeping recent unviewed runs unread.
	UnreadColdStartWindow = 14 * 24 * time.Hour
)

// CanonicalConversationState is the gateway's single-source-of-truth classification for one conversation.
type CanonicalConversationState struct {
	ResolvedStatus string
	ActionKind     string
	IsWorking      bool
	IsUnread       bool
	IsArchived     bool
	IsSubagent     bool
	IsSideQuestion bool
	TriageBucket   string
	ActiveTier     int // 0=ACTION, 1=RUNNING, 2=ERROR, 3=UNREAD, 4=QUEUED, -1=inactive/skip
	QueuedCount    int
}

var (
	cascadeRevertMu    sync.RWMutex
	cascadeRevertEpoch = make(map[string]uint64)
)

// BumpCascadeHistoryEpoch increments the monotonic revert epoch for cascadeID after RevertToCascadeStep
// so clients using incremental tail catch-up immediately detect truncation and resync cleanly.
func BumpCascadeHistoryEpoch(cascadeID string) uint64 {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	cascadeRevertMu.Lock()
	defer cascadeRevertMu.Unlock()
	cascadeRevertEpoch[cid]++
	return cascadeRevertEpoch[cid]
}

// ClearCascadeRevertEpoch removes the in-memory revert epoch when a cascade is deleted.
func ClearCascadeRevertEpoch(cascadeID string) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return
	}
	cascadeRevertMu.Lock()
	delete(cascadeRevertEpoch, cid)
	cascadeRevertMu.Unlock()
}

// ComputeCascadeHistoryEpoch returns a compact deterministic token encoding both the gateway's
// revert epoch and the user-turn anchor fingerprint of the conversation. Any revert or rewritten
// turn changes this token, while pure tail appends to existing turns keep earlier prefixes safe.
func ComputeCascadeHistoryEpoch(cascadeID string, messages []CascadeMessageItem) string {
	cid := strings.TrimSpace(cascadeID)
	cascadeRevertMu.RLock()
	rev := cascadeRevertEpoch[cid]
	cascadeRevertMu.RUnlock()

	h := fnv.New64a()
	// Anchor on the first message ID + type + prefix so a full history reset or revert changes epoch.
	if len(messages) > 0 {
		m0 := messages[0]
		_, _ = h.Write([]byte(m0.ID))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(m0.Type))
		_, _ = h.Write([]byte{0})
		p := m0.Text
		if len(p) > 64 {
			p = p[:64]
		}
		_, _ = h.Write([]byte(p))
	}
	return fmt.Sprintf("e%d-%016x", rev, h.Sum64())
}

func resolveActionKindFromDetails(details TrajectoryDetails) string {
	if details.PendingInteraction != nil && !details.InteractionDismissed {
		t := strings.ToLower(strings.TrimSpace(details.PendingInteraction.Type))
		switch {
		case strings.Contains(t, "question") || strings.Contains(t, "ask") || strings.Contains(t, "elicitation"):
			return ActionKindQuestion
		default:
			return ActionKindApproval
		}
	}
	if details.CanProceed && !details.ProceedDismissed {
		return ActionKindProceed
	}
	return ""
}

func summaryBool(s map[string]interface{}, key string) bool {
	if s == nil {
		return false
	}
	b, _ := s[key].(bool)
	return b
}

func summaryInt(s map[string]interface{}, key string) int {
	if s == nil {
		return 0
	}
	switch v := s[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}

// isStandaloneForkSummaryMap reports whether a summary map represents a standalone forked or
// promoted conversation (Desktop forkParentConversationId or negative forkStepIndex branch).
func isStandaloneForkSummaryMap(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if fp, _ := s["forkParentConversationId"].(string); strings.TrimSpace(fp) != "" {
		return true
	}
	if bp, _ := s["branchParentId"].(string); strings.TrimSpace(bp) != "" && summaryInt(s, "forkStepIndex") < 0 {
		return true
	}
	return false
}

func isSummarySubagentMap(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if summaryBool(s, "isSideQuestion") || isStandaloneForkSummaryMap(s) {
		return false
	}
	if summaryBool(s, "isSubagent") {
		return true
	}
	if p, _ := s["parentConversationId"].(string); strings.TrimSpace(p) != "" {
		return true
	}
	if summaryInt(s, "nestingDepth") > 0 {
		return true
	}
	if meta, ok := s["trajectoryMetadata"].(map[string]interface{}); ok && meta != nil {
		if p, _ := meta["parentConversationId"].(string); strings.TrimSpace(p) != "" {
			return true
		}
		if summaryBool(meta, "isBattleModeFork") {
			return true
		}
		if summaryInt(meta, "nestingDepth") > 0 {
			return true
		}
		if spec, ok := meta["subagentSpec"]; ok && spec != nil {
			return true
		}
		if isSubagentAgentScriptValue(meta["agentScript"]) {
			return true
		}
	}
	return false
}

func isSummaryArchivedMap(s map[string]interface{}) bool {
	if s == nil || summaryBool(s, "isSideQuestion") {
		return false
	}
	if summaryBool(s, "archived") {
		return true
	}
	if ann, ok := s["annotations"].(map[string]interface{}); ok && ann != nil {
		if b, _ := ann["archived"].(bool); b {
			return true
		}
	}
	return false
}

// ComputeCanonicalSummaryState evaluates one conversation summary map using the single
// canonical state priority, unread rule (with 14-day cold-start window), mutually exclusive
// triage bucket, and active prewarm tier.
func ComputeCanonicalSummaryState(s map[string]interface{}, queuedCount int, now time.Time) CanonicalConversationState {
	if now.IsZero() {
		now = time.Now()
	}
	if queuedCount < 0 {
		queuedCount = 0
	}
	if s == nil {
		return CanonicalConversationState{
			ResolvedStatus: ResolvedStatusIdle,
			TriageBucket:   TriageBucketCompleted,
			ActiveTier:     -1,
			QueuedCount:    queuedCount,
		}
	}

	isArchived := isSummaryArchivedMap(s)
	isSubagent := isSummarySubagentMap(s) || isHiddenConversationMap(s, "")
	isSideQuestion := summaryBool(s, "isSideQuestion")

	rawStatus, _ := s["status"].(string)
	st := strings.ToUpper(strings.TrimSpace(rawStatus))
	termReason, _ := s["latestExecutorTerminationReason"].(string)
	termUp := strings.ToUpper(strings.TrimSpace(termReason))

	errDismissed := summaryBool(s, "errorDismissed")
	interDismissed := summaryBool(s, "interactionDismissed")
	procDismissed := summaryBool(s, "proceedDismissed")

	hasRunningTasks := false
	if explicitHasRunningTasks, ok := s["hasRunningTasks"].(bool); ok {
		hasRunningTasks = explicitHasRunningTasks
	} else {
		hasRunningTasks = summaryInt(s, "backgroundTaskCount") > 0 ||
			summaryBool(s, "notFullyIdle")
	}
	hasRunningSubagents := summaryBool(s, "hasRunningSubagents")
	swarmWorkingCount := summaryInt(s, "swarmWorkingCount")

	isWorking := st == "CASCADE_RUN_STATUS_RUNNING" ||
		st == "RUNNING" ||
		st == "CASCADE_RUN_STATUS_BUSY" ||
		st == "CASCADE_RUN_STATUS_TASK_RUNNING" ||
		hasRunningTasks ||
		hasRunningSubagents ||
		swarmWorkingCount > 0

	explicitNeedsInput := summaryBool(s, "needsInput")
	hasWaitingSubagents := summaryBool(s, "hasWaitingSubagents")
	needsInput := explicitNeedsInput || strings.Contains(st, "WAITING") || (hasWaitingSubagents && !interDismissed)
	if isArchived {
		needsInput = false
	} else if !explicitNeedsInput && !hasWaitingSubagents && (interDismissed || procDismissed) {
		// summary_enrichment already evaluated active PendingInteraction / CanProceed against
		// dismissal watermarks and left needsInput=false when dismissed; do not let stale
		// upstream WAITING status resurrect ACTION.
		needsInput = false
	}

	hasScheduleError := summaryInt(s, "scheduledErrorCount") > 0
	hasError := (!errDismissed && (summaryBool(s, "hasError") ||
		st == "CASCADE_RUN_STATUS_ERROR" ||
		st == "ERROR" ||
		st == "CASCADE_RUN_STATUS_FAILED" ||
		st == "FAILED" ||
		termUp == "EXECUTOR_TERMINATION_REASON_ERROR")) || hasScheduleError

	isCancelled := st == "CASCADE_RUN_STATUS_CANCELLED" ||
		st == "CASCADE_RUN_STATUS_CANCELED" ||
		st == "CANCELLED" ||
		st == "CANCELED" ||
		termUp == "EXECUTOR_TERMINATION_REASON_CANCELLED" ||
		termUp == "EXECUTOR_TERMINATION_REASON_CANCELED"

	// Canonical single-source priority:
	// 1. ACTION > 2. RUNNING (incl. bg tasks/subagents/swarm) > 3. ERROR > 4. CANCELLED > 5. IDLE
	resolvedStatus := ResolvedStatusIdle
	switch {
	case needsInput:
		resolvedStatus = ResolvedStatusAction
	case isWorking:
		resolvedStatus = ResolvedStatusRunning
	case hasError:
		resolvedStatus = ResolvedStatusError
	case isCancelled:
		resolvedStatus = ResolvedStatusCancelled
	default:
		resolvedStatus = ResolvedStatusIdle
	}

	actionKind, _ := s["actionKind"].(string)
	if resolvedStatus != ResolvedStatusAction {
		actionKind = ""
	} else if actionKind == "" && hasWaitingSubagents {
		actionKind = ActionKindApproval
	}

	// Canonical unread rule:
	// - Never unread when archived, subagent, side question (Antigravity Desktop does not track
	//   side-question read timestamps), ACTION, RUNNING, or ERROR.
	// - Explicit markedAsUnread == true -> unread.
	// - If lastUserViewTime exists -> unread iff lastModifiedTime > lastUserViewTime.
	// - If lastUserViewTime is absent (never opened) -> unread ONLY if stepCount > 0 AND
	//   lastModifiedTime is within UnreadColdStartWindow (14 days) so legacy history stays calm.
	isUnread := false
	if !isArchived && !isSubagent && !isSideQuestion &&
		resolvedStatus != ResolvedStatusAction &&
		resolvedStatus != ResolvedStatusRunning &&
		resolvedStatus != ResolvedStatusError {
		ann, _ := s["annotations"].(map[string]interface{})
		if ann != nil {
			if marked, _ := ann["markedAsUnread"].(bool); marked {
				isUnread = true
			}
		}
		if !isUnread {
			modStr, _ := s["lastModifiedTime"].(string)
			if modT, err := parseTime(modStr); err == nil && !modT.IsZero() {
				var viewT time.Time
				hasView := false
				if ann != nil {
					if uvStr, _ := ann["lastUserViewTime"].(string); strings.TrimSpace(uvStr) != "" {
						if parsed, err := parseTime(uvStr); err == nil && !parsed.IsZero() {
							viewT = parsed
							hasView = true
						}
					}
				}
				if hasView {
					// Align with Antigravity Desktop Eo(a), which compares whole-second
					// lastModifiedTime.seconds against lastUserViewTime so a view in the
					// same second as lastModifiedTime does not stay unread on mobile.
					isUnread = modT.Truncate(time.Second).After(viewT)
				} else if summaryStepCount(s["stepCount"]) > 0 {
					age := now.Sub(modT)
					if age <= UnreadColdStartWindow {
						isUnread = true
					}
				}
			}
		}
	}

	// Strictly mutually exclusive primary triage bucket (Running + Pending + Error + Completed === TotalActive).
	triageBucket := TriageBucketCompleted
	switch {
	case resolvedStatus == ResolvedStatusAction:
		triageBucket = TriageBucketPending
	case resolvedStatus == ResolvedStatusRunning:
		triageBucket = TriageBucketRunning
	case resolvedStatus == ResolvedStatusError:
		triageBucket = TriageBucketError
	case isUnread:
		triageBucket = TriageBucketPending
	default:
		triageBucket = TriageBucketCompleted
	}

	// Canonical active tier for bounded Top-N prewarm & prefetch (strictly excludes archived/subagent/read-idle).
	activeTier := -1
	if !isArchived && !isSubagent {
		switch {
		case resolvedStatus == ResolvedStatusAction:
			activeTier = 0
		case resolvedStatus == ResolvedStatusRunning:
			activeTier = 1
		case resolvedStatus == ResolvedStatusError:
			activeTier = 2
		case isUnread:
			activeTier = 3
		case queuedCount > 0:
			activeTier = 4
		}
	}

	return CanonicalConversationState{
		ResolvedStatus: resolvedStatus,
		ActionKind:     actionKind,
		IsWorking:      isWorking,
		IsUnread:       isUnread,
		IsArchived:     isArchived,
		IsSubagent:     isSubagent,
		IsSideQuestion: isSideQuestion,
		TriageBucket:   triageBucket,
		ActiveTier:     activeTier,
		QueuedCount:    queuedCount,
	}
}

// ApplyCanonicalStateToSummaryMap attaches the gateway's single-source-of-truth fields onto a summary entry.
func ApplyCanonicalStateToSummaryMap(s map[string]interface{}, queuedCount int, now time.Time) CanonicalConversationState {
	cs := ComputeCanonicalSummaryState(s, queuedCount, now)
	if s == nil {
		return cs
	}
	s["resolvedStatus"] = cs.ResolvedStatus
	if cs.ActionKind != "" {
		s["actionKind"] = cs.ActionKind
	} else {
		delete(s, "actionKind")
	}
	s["isWorking"] = cs.IsWorking
	s["isUnread"] = cs.IsUnread
	s["triageBucket"] = cs.TriageBucket
	s["activeTier"] = cs.ActiveTier
	if cs.QueuedCount > 0 {
		s["queuedCount"] = cs.QueuedCount
	} else {
		delete(s, "queuedCount")
	}
	return cs
}

// GetSummaryQueuedCount returns the best-effort count of queued user messages for cascadeID
// combining gateway-managed queue entries and any cached upstream pending messages (zero I/O).
func (p *Proxy) GetSummaryQueuedCount(cascadeID string) int {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return 0
	}
	seenID := make(map[string]struct{})
	seenClient := make(map[string]struct{})
	count := 0

	if p != nil {
		if cached, ok := p.peekCachedPendingMessages(cid); ok {
			for _, m := range cached {
				if m.ID != "" {
					seenID[m.ID] = struct{}{}
				}
				if m.ClientMessageID != "" {
					seenClient[m.ClientMessageID] = struct{}{}
				}
				count++
			}
		}
		for _, m := range p.GetManagedQueuedMessages(cid) {
			if m.ID != "" {
				if _, dup := seenID[m.ID]; dup {
					continue
				}
				seenID[m.ID] = struct{}{}
			}
			if m.ClientMessageID != "" {
				if _, dup := seenClient[m.ClientMessageID]; dup {
					continue
				}
				seenClient[m.ClientMessageID] = struct{}{}
			}
			count++
		}
	}
	return count
}

const maxVulnerableIOSDateGEBuild = 91

// ShouldStripSummaryIsUnreadForClient reports whether the requesting client is a shipped iOS
// Multigravity build (<= Build 91 / <= 1.3.4 without build>=92) compiled against Xcode 27.2 SDK,
// where `ConversationItem.init(id:summary:)` hits `@backDeployed(before: iOS 27.2)` `Date.>=`
// (`_$s10Foundation4DateV2geoiySbAC_ACtFZ`) whenever `summary.isUnread == true` and crashes with
// SIGKILL / CODESIGNING 0x2 (NULL jump) on iOS 27.2.0.
//
// Omitting `isUnread` for these builds is behaviorally lossless: iOS falls back to its identical
// canonical unread calculation (`markedAsUnread`, `lastModified > max(lastUserViewTime, localViewDate)`,
// and 14-day cold-start window) using safe `Date.>` / `Double.<=` operators.
func ShouldStripSummaryIsUnreadForClient(r *http.Request) bool {
	if r == nil {
		return false
	}
	// WidgetKit uses QuotaWidgetShared.swift (no Date.>=) and strips annotations.lastUserViewTime.
	if r.Header.Get("X-Widget-Lite") == "1" {
		return false
	}
	ua := strings.TrimSpace(r.Header.Get("User-Agent"))
	if ua == "" {
		return false
	}
	lua := strings.ToLower(ua)
	if !strings.HasPrefix(lua, "multigravity/") {
		return false
	}
	rest := lua[len("multigravity/"):]
	verToken := rest
	if sp := strings.IndexAny(rest, " \t/"); sp >= 0 {
		verToken = rest[:sp]
	}

	// Default iOS URLSession UA: "Multigravity/<CFBundleVersion> CFNetwork/... Darwin/..."
	if strings.Contains(lua, "cfnetwork/") || strings.Contains(lua, "darwin/") {
		if build, err := strconv.Atoi(verToken); err == nil && build > 0 {
			return build <= maxVulnerableIOSDateGEBuild
		}
		if maj, min, pat, ok := parseSimpleSemVerCore(verToken); ok {
			return !isVersionAfter134(maj, min, pat)
		}
		return false
	}

	// Explicit iOS WebSocket / Tailscale HTTP11Codec UAs:
	// e.g. "Multigravity/1.3.4 (iPhone; iOS)", "Multigravity/1.2.5 (iOS)",
	// or fixed builds "Multigravity/1.3.4 (iPhone; iOS; build 92)".
	if strings.Contains(lua, "ios") || strings.Contains(lua, "iphone") || strings.Contains(lua, "ipad") {
		if build, ok := parseIOSBuildTokenFromUA(lua); ok {
			return build <= maxVulnerableIOSDateGEBuild
		}
		if maj, min, pat, ok := parseSimpleSemVerCore(verToken); ok {
			return !isVersionAfter134(maj, min, pat)
		}
		return true
	}

	return false
}

func parseIOSBuildTokenFromUA(lua string) (int, bool) {
	idx := strings.Index(lua, "build ")
	if idx < 0 {
		return 0, false
	}
	tail := lua[idx+len("build "):]
	end := 0
	for end < len(tail) && tail[end] >= '0' && tail[end] <= '9' {
		end++
	}
	if end == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(tail[:end])
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func parseSimpleSemVerCore(token string) (int, int, int, bool) {
	s := strings.TrimSpace(token)
	s = strings.TrimPrefix(s, "v")
	if idx := strings.IndexAny(s, "-+"); idx >= 0 {
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, 0, 0, false
	}
	maj, err1 := strconv.Atoi(parts[0])
	min, err2 := strconv.Atoi(parts[1])
	pat := 0
	var err3 error
	if len(parts) == 3 {
		pat, err3 = strconv.Atoi(parts[2])
	}
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || min < 0 || pat < 0 {
		return 0, 0, 0, false
	}
	return maj, min, pat, true
}

func isVersionAfter134(maj, min, pat int) bool {
	if maj != 1 {
		return maj > 1
	}
	if min != 3 {
		return min > 3
	}
	return pat > 4
}

var isUnreadKeyBytes = []byte(`"isUnread"`)

func stripIsUnreadFromSummaryRaw(raw json.RawMessage) (json.RawMessage, bool) {
	if len(raw) == 0 || !bytes.Contains(raw, isUnreadKeyBytes) {
		return raw, false
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return raw, false
	}
	if _, exists := m["isUnread"]; !exists {
		return raw, false
	}
	delete(m, "isUnread")
	b, err := json.Marshal(m)
	if err != nil {
		return raw, false
	}
	return json.RawMessage(b), true
}

// StripIsUnreadFromTrajectorySummariesJSON returns a copy of a GetAllCascadeTrajectories JSON
// response with the top-level "isUnread" field removed from each trajectory summary entry.
func StripIsUnreadFromTrajectorySummariesJSON(respBytes []byte) []byte {
	if len(respBytes) == 0 || !bytes.Contains(respBytes, isUnreadKeyBytes) {
		return respBytes
	}
	var outMap map[string]json.RawMessage
	if err := json.Unmarshal(respBytes, &outMap); err != nil || outMap == nil {
		return respBytes
	}
	summariesRaw, ok := outMap["trajectorySummaries"]
	if !ok || !bytes.Contains(summariesRaw, isUnreadKeyBytes) {
		return respBytes
	}
	var entries map[string]json.RawMessage
	if err := json.Unmarshal(summariesRaw, &entries); err != nil || entries == nil {
		return respBytes
	}
	changed := false
	for id, raw := range entries {
		if stripped, didStrip := stripIsUnreadFromSummaryRaw(raw); didStrip {
			entries[id] = stripped
			changed = true
		}
	}
	if !changed {
		return respBytes
	}
	outMap["trajectorySummaries"] = assembleSummariesObjectJSON(entries)
	res, err := json.Marshal(outMap)
	if err != nil {
		return respBytes
	}
	return res
}

// StripIsUnreadFromSummariesDelta returns a shallow copy of delta with "isUnread" removed from
// each upserted summary payload, leaving the shared broadcast payload unmodified.
func StripIsUnreadFromSummariesDelta(delta *SummariesDeltaPayload) *SummariesDeltaPayload {
	if delta == nil || len(delta.Upserted) == 0 {
		return delta
	}
	needsCopy := false
	for _, raw := range delta.Upserted {
		if bytes.Contains(raw, isUnreadKeyBytes) {
			needsCopy = true
			break
		}
	}
	if !needsCopy {
		return delta
	}
	cloned := *delta
	upserted := make(map[string]json.RawMessage, len(delta.Upserted))
	for id, raw := range delta.Upserted {
		stripped, _ := stripIsUnreadFromSummaryRaw(raw)
		upserted[id] = stripped
	}
	cloned.Upserted = upserted
	return &cloned
}
