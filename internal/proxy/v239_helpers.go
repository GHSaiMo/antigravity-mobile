package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/i18n"
)

// ForkLineageRecord persists the parent conversation metadata for forked sessions
// so Web PWA, iOS, and Android can render the Antigravity 2.39.0 "Forked from" banner
// even when upstream does not emit a side-question origin step.
type ForkLineageRecord struct {
	ParentCascadeID       string `json:"parentCascadeId"`
	ParentTitle           string `json:"parentTitle,omitempty"`
	ForkStepIndex         int    `json:"forkStepIndex"`
	CreateWorktree        bool   `json:"createWorktree,omitempty"`
	PromotedFromCascadeID string `json:"promotedFromCascadeId,omitempty"`
	CreatedAt             string `json:"createdAt,omitempty"`
}

var (
	forkLineageMu    sync.RWMutex
	forkLineageCache map[string]ForkLineageRecord
	forkLineagePath  string
)

const maxForkLineageRecords = 500

func resolveForkLineageFilePath() string {
	dataDir := strings.TrimSpace(config.GetDataDir())
	if dataDir == "" {
		return ""
	}
	return filepath.Join(dataDir, "fork_lineage.json")
}

func loadForkLineageLocked() map[string]ForkLineageRecord {
	path := resolveForkLineageFilePath()
	if forkLineageCache != nil && forkLineagePath == path {
		return forkLineageCache
	}
	forkLineagePath = path
	forkLineageCache = make(map[string]ForkLineageRecord)
	if path == "" {
		return forkLineageCache
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return forkLineageCache
	}
	var parsed map[string]ForkLineageRecord
	if json.Unmarshal(raw, &parsed) == nil && parsed != nil {
		forkLineageCache = parsed
	}
	return forkLineageCache
}

func persistForkLineageRecord(newCascadeID string, rec ForkLineageRecord) {
	newCascadeID = strings.TrimSpace(newCascadeID)
	rec.ParentCascadeID = strings.TrimSpace(rec.ParentCascadeID)
	rec.ParentTitle = strings.TrimSpace(rec.ParentTitle)
	rec.PromotedFromCascadeID = strings.TrimSpace(rec.PromotedFromCascadeID)
	if rec.ParentCascadeID == newCascadeID {
		rec.ParentCascadeID = ""
	}
	if rec.PromotedFromCascadeID == newCascadeID {
		rec.PromotedFromCascadeID = ""
	}
	if newCascadeID == "" || (rec.ParentCascadeID == "" && rec.PromotedFromCascadeID == "") {
		return
	}
	if rec.CreatedAt == "" {
		rec.CreatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	forkLineageMu.Lock()
	store := loadForkLineageLocked()
	store[newCascadeID] = rec
	if len(store) > maxForkLineageRecords {
		type kv struct {
			id string
			ts string
		}
		items := make([]kv, 0, len(store))
		for k, v := range store {
			items = append(items, kv{id: k, ts: v.CreatedAt})
		}
		sort.Slice(items, func(i, j int) bool { return items[i].ts < items[j].ts })
		for i := 0; i < len(items)-maxForkLineageRecords; i++ {
			delete(store, items[i].id)
		}
	}

	if forkLineagePath != "" {
		if encoded, err := json.MarshalIndent(store, "", "  "); err == nil {
			_ = writeFileAtomicSync(forkLineagePath, append(encoded, '\n'), 0o600)
		}
	}
	forkLineageMu.Unlock()

	invalidateRawSummaryParsedCache(newCascadeID)
}

func recordForkLineage(newCascadeID, parentCascadeID, parentTitle string, forkStepIndex int, createWorktree bool) {
	newCascadeID = strings.TrimSpace(newCascadeID)
	parentCascadeID = strings.TrimSpace(parentCascadeID)
	if newCascadeID == "" || parentCascadeID == "" || newCascadeID == parentCascadeID {
		return
	}
	persistForkLineageRecord(newCascadeID, ForkLineageRecord{
		ParentCascadeID: parentCascadeID,
		ParentTitle:     strings.TrimSpace(parentTitle),
		ForkStepIndex:   forkStepIndex,
		CreateWorktree:  createWorktree,
	})
}

func recordPromotedForkLineage(newCascadeID, promotedFromCascadeID, parentCascadeID, parentTitle string, createWorktree bool) {
	persistForkLineageRecord(newCascadeID, ForkLineageRecord{
		ParentCascadeID:       parentCascadeID,
		ParentTitle:           parentTitle,
		ForkStepIndex:         -1,
		CreateWorktree:        createWorktree,
		PromotedFromCascadeID: promotedFromCascadeID,
	})
}

func lookupForkLineage(cascadeID string) (ForkLineageRecord, bool) {
	cascadeID = strings.TrimSpace(cascadeID)
	if cascadeID == "" {
		return ForkLineageRecord{}, false
	}
	forkLineageMu.Lock()
	defer forkLineageMu.Unlock()
	store := loadForkLineageLocked()
	rec, ok := store[cascadeID]
	return rec, ok
}

func isTrackedStandaloneFork(cascadeID string) bool {
	_, ok := lookupForkLineage(cascadeID)
	return ok
}

func invalidateRawSummaryParsedCache(ids ...string) {
	if len(ids) == 0 {
		return
	}
	rawSummaryParsedMu.Lock()
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id != "" {
			delete(rawSummaryParsedCache, id)
		}
	}
	rawSummaryParsedMu.Unlock()
}

func (p *Proxy) resolveForkOriginForCascade(cascadeID string, port int, token string) *SideQuestionOrigin {
	rec, ok := lookupForkLineage(cascadeID)
	if !ok || rec.ParentCascadeID == "" {
		return nil
	}
	parentTitle := strings.TrimSpace(rec.ParentTitle)
	if parentTitle == "" && p != nil && port > 0 {
		parentTitle = p.lookupCascadeTitle(rec.ParentCascadeID, port, token)
	}
	return &SideQuestionOrigin{
		ParentCascadeID: rec.ParentCascadeID,
		ParentTitle:     parentTitle,
		ForkStepIndex:   -1,
		IsSideQuestion:  false,
	}
}

// reconcileBranchOriginWithForkLineage ensures persisted standalone fork/promotion lineage
// always takes precedence over any stale/erroneous side-question flag on BranchOrigin.
func (p *Proxy) reconcileBranchOriginWithForkLineage(cascadeID string, origin *SideQuestionOrigin, port int, token string) *SideQuestionOrigin {
	rec, hasLineage := lookupForkLineage(cascadeID)
	if !hasLineage {
		return origin
	}
	forkOrigin := p.resolveForkOriginForCascade(cascadeID, port, token)
	if origin == nil {
		return forkOrigin
	}
	if !origin.IsSideQuestion && origin.ForkStepIndex == -1 &&
		(origin.ParentCascadeID != "" || forkOrigin == nil) &&
		(rec.PromotedFromCascadeID == "" || origin.ParentCascadeID != rec.PromotedFromCascadeID) {
		return origin
	}
	if forkOrigin != nil {
		cp := *forkOrigin
		if cp.ForkTurnNumber == 0 && origin.ForkTurnNumber > 0 && origin.ParentCascadeID == cp.ParentCascadeID {
			cp.ForkTurnNumber = origin.ForkTurnNumber
		}
		return &cp
	}
	// Standalone promoted cascade without a non-side parent (e.g. orphan side question):
	// never expose a stale side-question origin or point back at the deleted ephemeral side cascade.
	if rec.PromotedFromCascadeID != "" && origin.ParentCascadeID == rec.PromotedFromCascadeID {
		return nil
	}
	if origin.ParentCascadeID == "" {
		return nil
	}
	cp := *origin
	cp.IsSideQuestion = false
	cp.ForkStepIndex = -1
	return &cp
}

// ---------------------------------------------------------------------------
// Automations immediate "Starting" state tracking (Antigravity 2.39.0 parity)
// ---------------------------------------------------------------------------

const automationStartingTTL = 45 * time.Second

var (
	automationStartingMu sync.Mutex
	automationStartingAt = make(map[string]time.Time)
)

func noteAutomationStarting(sidecarID string) {
	sidecarID = strings.TrimSpace(sidecarID)
	if sidecarID == "" {
		return
	}
	automationStartingMu.Lock()
	defer automationStartingMu.Unlock()
	now := time.Now()
	automationStartingAt[sidecarID] = now
	for k, ts := range automationStartingAt {
		if now.Sub(ts) > automationStartingTTL*2 {
			delete(automationStartingAt, k)
		}
	}
}

// isAutomationStarting returns (true, startedAt) if run_now was triggered recently and no newer
// recorded event has appeared yet in GetSidecarEvents.
func isAutomationStarting(sidecarID string, latestEventTS string, now time.Time) (bool, time.Time) {
	sidecarID = strings.TrimSpace(sidecarID)
	if sidecarID == "" {
		return false, time.Time{}
	}
	automationStartingMu.Lock()
	defer automationStartingMu.Unlock()
	startedAt, ok := automationStartingAt[sidecarID]
	if !ok {
		return false, time.Time{}
	}
	if now.Sub(startedAt) > automationStartingTTL {
		delete(automationStartingAt, sidecarID)
		return false, time.Time{}
	}
	if strings.TrimSpace(latestEventTS) != "" {
		if evTime, err := parseTime(latestEventTS); err == nil {
			if !evTime.Before(startedAt.Add(-2 * time.Second)) {
				delete(automationStartingAt, sidecarID)
				return false, time.Time{}
			}
		}
	}
	return true, startedAt
}

// ---------------------------------------------------------------------------
// Terminal live dynamic title extraction (OSC 0 / OSC 2 sequences)
// ---------------------------------------------------------------------------

func sanitizeTerminalTitle(raw string) string {
	var b strings.Builder
	runes := 0
	for _, r := range raw {
		if r == '\r' || r == '\n' || r == '\t' {
			r = ' '
		}
		if unicode.IsControl(r) {
			continue
		}
		b.WriteRune(r)
		runes++
		if runes >= 120 {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// extractOSCTerminalTitle extracts the last OSC 0 or OSC 2 window/tab title set by a running program
// in a terminal stream chunk (e.g. "\x1b]0;npm run dev\x07" or "\x1b]2;pytest\x1b\\").
func extractOSCTerminalTitle(chunk string) string {
	if !strings.Contains(chunk, "\x1b]") {
		return ""
	}
	lastTitle := ""
	i := 0
	for i < len(chunk) {
		idx := strings.Index(chunk[i:], "\x1b]")
		if idx < 0 {
			break
		}
		start := i + idx + 2
		if start+2 > len(chunk) {
			break
		}
		code := chunk[start]
		if (code != '0' && code != '2') || chunk[start+1] != ';' {
			i = start
			continue
		}
		bodyStart := start + 2
		end := -1
		advance := 0
		for j := bodyStart; j < len(chunk) && j-bodyStart < 512; j++ {
			if chunk[j] == '\x07' {
				end = j
				advance = j + 1
				break
			}
			if chunk[j] == '\x1b' && j+1 < len(chunk) && chunk[j+1] == '\\' {
				end = j
				advance = j + 2
				break
			}
		}
		if end > bodyStart {
			if cleaned := sanitizeTerminalTitle(chunk[bodyStart:end]); cleaned != "" {
				lastTitle = cleaned
			}
			i = advance
		} else {
			i = bodyStart
		}
	}
	return lastTitle
}

// extractTerminalStreamTitle inspects a raw JSON StreamTerminalOutput frame for either an
// explicit title field or an OSC 0/2 escape sequence inside output/data/chunk text.
func extractTerminalStreamTitle(frameBody []byte) string {
	var obj map[string]interface{}
	if json.Unmarshal(frameBody, &obj) != nil || obj == nil {
		return ""
	}
	for _, k := range []string{"title", "displayTitle", "windowTitle", "terminalTitle"} {
		if s, ok := obj[k].(string); ok {
			if cleaned := sanitizeTerminalTitle(s); cleaned != "" {
				return cleaned
			}
		}
	}
	for _, k := range []string{"output", "data", "chunk", "text"} {
		if s, ok := obj[k].(string); ok && strings.Contains(s, "\x1b]") {
			if title := extractOSCTerminalTitle(s); title != "" {
				return title
			}
		}
	}
	return ""
}

// ---------------------------------------------------------------------------
// Antigravity 2.39.0 Remote Conversation Tools:
//   - POST /gateway/remote/move-project (Move to Project / Create Cloud Project / Standalone)
//   - GET|POST|DELETE /gateway/remote/skills (List / UploadRemoteSkill / DeleteRemoteSkill)
//   - GET|POST /gateway/remote/plugins (ListRemotePlugins / SetDefaultRemotePlugin / DisconnectRemotePlugin)
// ---------------------------------------------------------------------------

const outsideOfProjectID = "outside-of-project"

type projectMoveVerifyState int

const (
	projectMoveVerified projectMoveVerifyState = iota
	projectMoveNotApplied
	projectMoveUnverifiable
)

// normalizeMoveTargetProjectID normalizes a target project ID for move-to-project operations,
// aligning standalone requests ("", "outside-of-project", or standalone=true) to the canonical
// Antigravity "outside-of-project" sentinel used by effectiveSummaryProjectID and trajectory enrichment.
func normalizeMoveTargetProjectID(projectID string, standalone bool) (canonical string, isStandalone bool) {
	pid := strings.TrimSpace(projectID)
	if standalone || pid == "" || pid == outsideOfProjectID {
		return outsideOfProjectID, true
	}
	return pid, false
}

func summaryHasNonCloudLocalWorkspace(sum upstreamTrajectorySummaryItem) bool {
	if sum.TrajectoryMetadata != nil {
		for _, u := range sum.TrajectoryMetadata.WorkspaceUris {
			if strings.TrimSpace(u) != "" && !isCloudSandboxHomeURI(u) {
				return true
			}
		}
	}
	for _, w := range sum.Workspaces {
		if strings.TrimSpace(w.WorkspaceFolderAbsoluteUri) != "" && !isCloudSandboxHomeURI(w.WorkspaceFolderAbsoluteUri) {
			return true
		}
	}
	return false
}

// summaryMatchesTargetProjectID checks whether a fresh upstream trajectory summary reflects the
// requested target projectId (or standalone "outside-of-project") using the same precedence as
// effectiveSummaryProjectID and enrichRawTrajectoriesEntries.
func summaryMatchesTargetProjectID(sum upstreamTrajectorySummaryItem, canonicalTargetPID string) bool {
	canonicalTargetPID, wantStandalone := normalizeMoveTargetProjectID(canonicalTargetPID, false)
	effPID, explicitOutside := effectiveSummaryProjectID(sum)
	if wantStandalone {
		if explicitOutside {
			return true
		}
		if effPID != "" {
			return false
		}
		return !summaryHasNonCloudLocalWorkspace(sum)
	}
	return !explicitOutside && effPID == canonicalTargetPID
}

func localizedLocalMoveProjectUnsupportedMsg(uiLang string) string {
	return i18n.T20For(uiLang,
		"当前 Antigravity 版本不支持将本地会话移至其他项目（仅云端会话支持调整归属项目）",
		"目前 Antigravity 版本不支援將本機工作階段移至其他專案（僅雲端工作階段支援調整歸屬專案）",
		"This Antigravity version does not support moving local conversations between projects (only cloud conversations can be moved).",
		"現在の Antigravity バージョンではローカル会話を別プロジェクトへ移動できません（クラウド会話のみ対応）。",
		"Bu Antigravity sürümü yerel sohbetlerin projeler arasında taşınmasını desteklemiyor (yalnızca bulut sohbetleri taşınabilir).",
		"Phiên bản Antigravity hiện tại không hỗ trợ chuyển cuộc trò chuyện cục bộ sang dự án khác (chỉ hỗ trợ phiên đám mây).",
		"현재 Antigravity 버전에서는 로컬 대화를 다른 프로젝트로 이동할 수 없습니다(클라우드 대화만 지원).",
		"Esta versão do Antigravity não suporta mover conversas locais entre projetos (apenas conversas na nuvem).",
		"Текущая версия Antigravity не поддерживает перенос локальных чатов между проектами (поддерживаются только облачные чаты).",
		"Esta versión de Antigravity no admite mover conversaciones locales entre proyectos (solo conversaciones en la nube).",
		"Diese Antigravity-Version unterstützt das Verschieben lokaler Unterhaltungen zwischen Projekten nicht (nur Cloud-Unterhaltungen).",
		"Cette version d'Antigravity ne prend pas en charge le déplacement des conversations locales entre projets (uniquement les conversations cloud).",
		"Versi Antigravity ini tidak mendukung pemindahan percakapan lokal antar proyek (hanya percakapan cloud).",
		"Antigravity เวอร์ชันนี้ไม่รองรับการย้ายการสนทนาในเครื่องไปยังโปรเจกต์อื่น (รองรับเฉพาะการสนทนาบนคลาวด์)",
		"Questa versione di Antigravity non supporta lo spostamento delle conversazioni locali tra progetti (solo conversazioni cloud).",
		"Ta wersja Antigravity nie obsługuje przenoszenia lokalnych rozmów między projektami (obsługiwane są tylko rozmowy w chmurze).",
		"لا يدعم إصدار Antigravity الحالي نقل المحادثات المحلية بين المشاريع (تتوفر هذه الميزة للمحادثات السحابية فقط).",
		"Поточна версія Antigravity не підтримує переміщення локальних розмов між проєктами (підтримуються лише хмарні розмови).",
		"גרסה זו של Antigravity אינה תומכת בהעברת שיחות מקומיות בין פרויקטים (נתמך עבור שיחות ענן בלבד).",
		"Versi Antigravity ini tidak menyokong pemindahan perbualan setempat antara projek (hanya perbualan awan disokong).",
	)
}

func localizedMoveProjectNotAppliedMsg(uiLang string) string {
	return i18n.T20For(uiLang,
		"上游未生效该会话的项目归属变更，当前版本可能不支持移动此类会话",
		"上游未生效該工作階段的專案歸屬變更，目前版本可能不支援移動此類工作階段",
		"Upstream did not apply the project change for this conversation; this host version may not support moving it.",
		"プロジェクト移動がホスト側で反映されませんでした。現在のバージョンではこの会話の移動に対応していない可能性があります。",
		"Proje değişikliği üst sunucu tarafından uygulanmadı; bu sürüm bu sohbetin taşınmasını desteklemiyor olabilir.",
		"Máy chủ không áp dụng thay đổi dự án cho cuộc trò chuyện này; phiên bản hiện tại có thể không hỗ trợ di chuyển.",
		"상위 호스트에서 프로젝트 이동이 반영되지 않았습니다. 현재 버전에서는 이 대화의 이동을 지원하지 않을 수 있습니다.",
		"O host não aplicou a alteração de projeto para esta conversa; esta versão pode não suportar movê-la.",
		"Изменение проекта не применилось на хосте; возможно, текущая версия не поддерживает перенос этого чата.",
		"El host no aplicó el cambio de proyecto para esta conversación; es posible que esta versión no permita moverla.",
		"Die Projektänderung wurde vom Host nicht übernommen; diese Version unterstützt das Verschieben möglicherweise nicht.",
		"L'hôte n'a pas appliqué le changement de projet pour cette conversation ; cette version ne prend peut-être pas en charge ce déplacement.",
		"Perubahan proyek tidak diterapkan oleh host; versi ini mungkin tidak mendukung pemindahan percakapan tersebut.",
		"โฮสต์ไม่ได้บันทึกการเปลี่ยนโปรเจกต์ของการสนทนานี้ เวอร์ชันนี้อาจไม่รองรับการย้าย",
		"L'host non ha applicato la modifica del progetto per questa conversazione; questa versione potrebbe non supportare lo spostamento.",
		"Host nie zastosował zmiany projektu dla tej rozmowy; ta wersja może nie obsługiwać jej przenoszenia.",
		"لم يطبّق المضيف تغيير المشروع لهذه المحادثة؛ قد لا يدعم هذا الإصدار نقلها.",
		"Хост не застосував зміну проєкту для цієї розмови; можливо, ця версія не підтримує її переміщення.",
		"המארח לא החיל את שינוי הפרויקט עבור שיחה זו; ייתכן שגרסה זו אינה תומכת בהעברתה.",
		"Hos tidak menggunakan perubahan projek untuk perbualan ini; versi ini mungkin tidak menyokong pemindahannya.",
	)
}

func (p *Proxy) hasLocalConversationBacking(cid string) bool {
	if p == nil || cid == "" || !cascadeIDRe.MatchString(cid) {
		return false
	}
	for _, base := range p.antigravityHomeCandidates() {
		if hasBackingConversationFileOnDisk(filepath.Join(base, "conversations"), cid) {
			return true
		}
	}
	return false
}

func (p *Proxy) fetchFreshUpstreamTrajectorySummaries(ctx context.Context, port int, token string) (map[string]json.RawMessage, error) {
	if p == nil || port <= 0 {
		return nil, fmt.Errorf("upstream unavailable")
	}
	qctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	body, err := p.fetchAllTrajectoriesUpstream(qctx, port, token)
	if err != nil {
		return nil, err
	}
	var env struct {
		TrajectorySummaries map[string]json.RawMessage `json:"trajectorySummaries"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, err
	}
	return env.TrajectorySummaries, nil
}

func (p *Proxy) isKnownLocalCascade(ctx context.Context, cid string) bool {
	if p == nil || cid == "" {
		return false
	}
	if p.IsCloudCascade(cid) || p.IsRemoteControlCascade(cid) {
		return false
	}
	if p.summariesHub.IsLocalCascade(cid) {
		return true
	}
	if raw := p.LookupSummaryRaw(cid); len(raw) > 0 && !summaryJSONHasCloudFlag(raw) {
		return true
	}
	if p.hasLocalConversationBacking(cid) {
		return true
	}
	if port, token := p.ActiveUpstream(); port > 0 {
		if summaries, err := p.fetchFreshUpstreamTrajectorySummaries(ctx, port, token); err == nil {
			if raw, ok := summaries[cid]; ok && !summaryJSONHasCloudFlag(raw) {
				return true
			}
		}
	}
	return false
}

// verifyProjectMoveBatchApplied checks fresh upstream summaries (and local disk annotations) after a
// 200 OK project-move RPC so Antigravity 2.42.0's silent stripping of annotations.project_id on local
// conversations is caught rather than reported as success.
func (p *Proxy) verifyProjectMoveBatchApplied(ctx context.Context, cascadeIDs []string, canonicalTargetPID string) (state projectMoveVerifyState, localNotApplied bool) {
	if p == nil || len(cascadeIDs) == 0 {
		return projectMoveUnverifiable, false
	}
	seen := make(map[string]bool, len(cascadeIDs))
	uniqueIDs := make([]string, 0, len(cascadeIDs))
	for _, id := range cascadeIDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		uniqueIDs = append(uniqueIDs, id)
		invalidateAnnotationCache(id)
	}
	if len(uniqueIDs) == 0 {
		return projectMoveUnverifiable, false
	}

	var freshSummaries map[string]json.RawMessage
	var gatErr error
	if port, token := p.ActiveUpstream(); port > 0 {
		freshSummaries, gatErr = p.fetchFreshUpstreamTrajectorySummaries(ctx, port, token)
	} else {
		gatErr = fmt.Errorf("upstream unavailable")
	}

	annDirs := p.antigravityHomeCandidates()
	anyVerified := false

	for _, cid := range uniqueIDs {
		isCloud := p.IsCloudCascade(cid)
		isRC := !isCloud && p.IsRemoteControlCascade(cid)

		if gatErr == nil && freshSummaries != nil {
			if rawSum, ok := freshSummaries[cid]; ok {
				if summaryJSONHasCloudFlag(rawSum) {
					isCloud = true
				}
				var sum upstreamTrajectorySummaryItem
				if json.Unmarshal(rawSum, &sum) == nil {
					if summaryMatchesTargetProjectID(sum, canonicalTargetPID) {
						anyVerified = true
						continue
					}
					if !isCloud && !isRC {
						annFields := readAnnotationFieldsInDirs(annDirs, cid)
						if annFields.projectID != "" && annFields.projectID == canonicalTargetPID {
							anyVerified = true
							continue
						}
					}
					return projectMoveNotApplied, !isCloud && !isRC
				}
			}
		}

		// Cloud / Remote Control summaries are delivered asynchronously via JetboxSubscribeToSummaries
		// and do not appear in local GetAllCascadeTrajectories.
		if isCloud || isRC {
			if rawHub := p.summariesHub.LookupRaw(cid); len(rawHub) > 0 {
				var sum upstreamTrajectorySummaryItem
				if json.Unmarshal(rawHub, &sum) == nil && summaryMatchesTargetProjectID(sum, canonicalTargetPID) {
					anyVerified = true
				}
			}
			continue
		}

		annFields := readAnnotationFieldsInDirs(annDirs, cid)
		if annFields.projectID != "" && annFields.projectID == canonicalTargetPID {
			anyVerified = true
			continue
		}

		if p.hasLocalConversationBacking(cid) {
			if rawHub := p.summariesHub.LookupRaw(cid); len(rawHub) > 0 {
				var sum upstreamTrajectorySummaryItem
				if json.Unmarshal(rawHub, &sum) == nil && summaryMatchesTargetProjectID(sum, canonicalTargetPID) {
					anyVerified = true
					continue
				}
			}
			return projectMoveNotApplied, true
		}
	}

	if anyVerified {
		return projectMoveVerified, false
	}
	return projectMoveUnverifiable, false
}

// HandleRemoteMoveProject serves POST /gateway/remote/move-project.
func (p *Proxy) HandleRemoteMoveProject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID         string `json:"cascadeId"`
		ProjectID         string `json:"projectId"`
		CreateProjectName string `json:"createProjectName"`
		Standalone        bool   `json:"standalone"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "无效的请求体")
		return
	}
	cid := strings.TrimSpace(req.CascadeID)
	if cid == "" || !cascadeIDRe.MatchString(cid) {
		writeRPCError(w, http.StatusBadRequest, "invalid cascadeId")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	rawProjectID := strings.TrimSpace(req.ProjectID)
	if !req.Standalone && rawProjectID != "" && rawProjectID != outsideOfProjectID && strings.ContainsAny(rawProjectID, "\r\n\x00/\\") {
		writeRPCError(w, http.StatusBadRequest, "invalid projectId")
		return
	}

	targetProjectID := rawProjectID
	if !req.Standalone {
		if createName := strings.TrimSpace(req.CreateProjectName); createName != "" {
			if known, present := p.hasUpstreamLSRPC("CreateProject"); known && !present {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
				return
			}
			cBody, cStatus, cErr := p.callUpstreamRPC(ctx, "CreateProject", map[string]interface{}{
				"displayName": createName,
				"name":        createName,
			})
			if cErr != nil {
				writeRPCError(w, cStatus, cErr.Error())
				return
			}
			if isUnimplementedRPCResponse(cStatus, cBody) {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{
					"ok":          false,
					"unsupported": true,
					"message":     extractConnectErrorMessage(cBody, "cloud project creation is unavailable on this host"),
				})
				return
			}
			if cStatus != http.StatusOK {
				writeRPCError(w, cStatus, extractConnectErrorMessage(cBody, strings.TrimSpace(string(cBody))))
				return
			}
			targetProjectID = ""
			var created map[string]interface{}
			if json.Unmarshal(cBody, &created) == nil && created != nil {
				if pid, ok := created["projectId"].(string); ok && strings.TrimSpace(pid) != "" {
					targetProjectID = strings.TrimSpace(pid)
				} else if pid, ok := created["id"].(string); ok && strings.TrimSpace(pid) != "" {
					targetProjectID = strings.TrimSpace(pid)
				} else if proj, ok := created["project"].(map[string]interface{}); ok {
					if pid, ok := proj["id"].(string); ok && strings.TrimSpace(pid) != "" {
						targetProjectID = strings.TrimSpace(pid)
					} else if pid, ok := proj["projectId"].(string); ok && strings.TrimSpace(pid) != "" {
						targetProjectID = strings.TrimSpace(pid)
					}
				}
			}
			if targetProjectID == "" {
				writeRPCError(w, http.StatusBadGateway, "upstream CreateProject did not return a projectId")
				return
			}
		}
	}

	canonicalTargetPID, isStandalone := normalizeMoveTargetProjectID(targetProjectID, req.Standalone)

	// Primary path (Antigravity 2.40–2.42+): UpdateConversationAnnotations with annotations.projectId
	// (cloudproxy.configPatch persists projectId for cloud sessions; UpdateAgentRemoteSession in 2.42
	// is for multiplayer remote agent sessions and does not carry a projectId field).
	var body []byte
	var status int
	var err error
	usedMethod := "UpdateConversationAnnotations"
	if known, present := p.hasUpstreamLSRPC("UpdateConversationAnnotations"); !known || present {
		annPayload := map[string]interface{}{
			"cascadeIds":       []string{cid},
			"mergeAnnotations": true,
			"annotations": map[string]interface{}{
				"projectId": canonicalTargetPID,
			},
		}
		body, status, err = p.callUpstreamRPC(ctx, "UpdateConversationAnnotations", annPayload)
	} else {
		status = http.StatusNotImplemented
	}

	// Legacy fallback to UpdateAgentRemoteSession ONLY for non-local sessions when
	// UpdateConversationAnnotations is absent/unimplemented (e.g. legacy 2.39 remote backends).
	if err == nil && (status == http.StatusNotFound || isUnimplementedRPCResponse(status, body)) && !p.isKnownLocalCascade(ctx, cid) {
		if known, present := p.hasUpstreamLSRPC("UpdateAgentRemoteSession"); !known || present {
			usedMethod = "UpdateAgentRemoteSession"
			remoteTargetPID := canonicalTargetPID
			if isStandalone {
				remoteTargetPID = ""
			}
			body, status, err = p.callUpstreamRPC(ctx, "UpdateAgentRemoteSession", map[string]interface{}{
				"sessionId":      cid,
				"conversationId": cid,
				"cascadeId":      cid,
				"projectId":      remoteTargetPID,
				"standalone":     isStandalone,
			})
		}
	}
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if isUnimplementedRPCResponse(status, body) || (status == http.StatusNotFound && usedMethod == "UpdateConversationAnnotations") {
		msg := extractConnectErrorMessage(body, "move to project is unsupported on this Antigravity version")
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": true,
			"message":     msg,
			"error":       msg,
		})
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
		return
	}

	p.invalidateAllTrajectories()
	p.invalidateProjectsCache()

	verifyState, localNotApplied := p.verifyProjectMoveBatchApplied(ctx, []string{cid}, canonicalTargetPID)
	if verifyState == projectMoveNotApplied {
		uiLang := resolveRequestUILang(r)
		reason := "project_move_not_applied"
		msg := localizedMoveProjectNotAppliedMsg(uiLang)
		if localNotApplied {
			reason = "local_move_unsupported"
			msg = localizedLocalMoveProjectUnsupportedMsg(uiLang)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          false,
			"unsupported": true,
			"cascadeId":   cid,
			"projectId":   canonicalTargetPID,
			"standalone":  isStandalone,
			"method":      usedMethod,
			"reason":      reason,
			"message":     msg,
			"error":       msg,
		})
		return
	}

	MarkCascadeMutated(cid, 4*time.Second)
	p.notifyStreamTouch(cid)
	p.notifyEnrichedListChanged()

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":         true,
		"cascadeId":  cid,
		"projectId":  canonicalTargetPID,
		"standalone": isStandalone,
		"method":     usedMethod,
		"verified":   verifyState == projectMoveVerified,
	})
}

type localSkillCandidate struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	Scope       string `json:"scope"` // "global" | "agents" | "workspace"
	Description string `json:"description,omitempty"`
}

func collectUploadableLocalSkills(workspacePath string) []localSkillCandidate {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return []localSkillCandidate{}
	}
	type rootDef struct {
		dir   string
		scope string
	}
	roots := []rootDef{
		{dir: filepath.Join(home, ".gemini", "config", "skills"), scope: "global"},
		{dir: filepath.Join(home, ".agents", "skills"), scope: "agents"},
	}
	if ws := strings.TrimSpace(workspacePath); ws != "" {
		roots = append(roots, rootDef{dir: filepath.Join(ws, ".agents", "skills"), scope: "workspace"})
	}
	seen := make(map[string]bool)
	out := make([]localSkillCandidate, 0)
	for _, rt := range roots {
		entries, err := os.ReadDir(rt.dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			skillDir := filepath.Join(rt.dir, e.Name())
			skillMD := filepath.Join(skillDir, "SKILL.md")
			fi, sErr := os.Lstat(skillMD)
			if sErr != nil || !fi.Mode().IsRegular() {
				continue
			}
			key := rt.scope + ":" + e.Name()
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, localSkillCandidate{
				Name:  e.Name(),
				Path:  skillDir,
				Scope: rt.scope,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// isAllowedSkillDirectory verifies that rawSkillPath is a real (non-symlink) directory located
// directly inside an allowed local skills root (~/.gemini/config/skills, ~/.agents/skills,
// <antigravity-data-dir>/skills, or <validated-workspace>/.agents/skills).
func (p *Proxy) isAllowedSkillDirectory(rawSkillPath string) (string, bool) {
	trimmed := strings.TrimSpace(rawSkillPath)
	if trimmed == "" || strings.ContainsRune(trimmed, 0) {
		return "", false
	}
	clean := filepath.Clean(trimmed)
	if !filepath.IsAbs(clean) || isDriveRoot(clean) {
		return "", false
	}
	lfi, err := os.Lstat(clean)
	if err != nil || lfi.Mode()&os.ModeSymlink != 0 || !lfi.IsDir() {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(clean)
	if err != nil || !IsSafeFilePath(resolved) || isDriveRoot(resolved) {
		return "", false
	}
	resolved = filepath.Clean(resolved)
	parent := filepath.Dir(resolved)
	base := filepath.Base(resolved)
	if base == "" || base == "." || base == ".." || strings.HasPrefix(base, ".") {
		return "", false
	}

	pathsEqual := func(a, b string) bool {
		a = filepath.Clean(a)
		b = filepath.Clean(b)
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			return strings.EqualFold(a, b)
		}
		return a == b
	}

	home, _ := os.UserHomeDir()
	if home != "" {
		allowedRoots := []string{
			filepath.Join(home, ".gemini", "config", "skills"),
			filepath.Join(home, ".agents", "skills"),
		}
		for _, agDir := range p.antigravityHomeCandidatesForHome(home) {
			allowedRoots = append(allowedRoots, filepath.Join(agDir, "skills"))
		}
		for _, rt := range allowedRoots {
			rtClean := filepath.Clean(rt)
			if pathsEqual(parent, rtClean) {
				return resolved, true
			}
			if rtEval, eErr := filepath.EvalSymlinks(rtClean); eErr == nil && pathsEqual(parent, rtEval) {
				return resolved, true
			}
		}
	}

	// Workspace skill root: <validated-workspace>/.agents/skills/<skillName>
	if strings.EqualFold(filepath.Base(parent), "skills") {
		agentsDir := filepath.Dir(parent)
		if strings.EqualFold(filepath.Base(agentsDir), ".agents") {
			wsDir := filepath.Dir(agentsDir)
			if validWS, wsErr := validateWorkspaceDir(wsDir, true); wsErr == nil && validWS != "" {
				return resolved, true
			}
		}
	}
	return "", false
}

// HandleRemoteSkills serves GET/POST/DELETE /gateway/remote/skills for Antigravity 2.39.0 remote skill upload.
func (p *Proxy) HandleRemoteSkills(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		ws := strings.TrimSpace(r.URL.Query().Get("workspacePath"))
		if ws != "" {
			validWS, wsErr := validateWorkspaceDir(ws, true)
			if wsErr != nil {
				writeRPCError(w, http.StatusForbidden, wsErr.Error())
				return
			}
			ws = validWS
		}
		skills := collectUploadableLocalSkills(ws)
		known, present := p.hasUpstreamLSRPC("UploadRemoteSkill")
		supported := !known || present
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":          true,
			"supported":   supported,
			"localSkills": skills,
		})

	case http.MethodPost:
		if known, present := p.hasUpstreamLSRPC("UploadRemoteSkill"); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		var req struct {
			SkillPath string `json:"skillPath"`
			Name      string `json:"name"`
			ProjectID string `json:"projectId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}
		skillPath, allowed := p.isAllowedSkillDirectory(req.SkillPath)
		if !allowed {
			writeRPCError(w, http.StatusForbidden, "invalid or restricted skillPath")
			return
		}
		skillMD := filepath.Join(skillPath, "SKILL.md")
		fi, err := os.Lstat(skillMD)
		if err != nil || fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
			writeRPCError(w, http.StatusBadRequest, "SKILL.md not found in selected skill folder")
			return
		}
		skillName := strings.TrimSpace(req.Name)
		if skillName == "" {
			skillName = filepath.Base(skillPath)
		}
		payload := map[string]interface{}{
			"skillPath":    skillPath,
			"localPath":    skillPath,
			"directoryUri": filePathToURI(skillPath),
			"name":         skillName,
		}
		if pid := strings.TrimSpace(req.ProjectID); pid != "" {
			payload["projectId"] = pid
		}
		body, status, rpcErr := p.callUpstreamRPC(ctx, "UploadRemoteSkill", payload)
		if rpcErr != nil {
			writeRPCError(w, status, rpcErr.Error())
			return
		}
		if isUnimplementedRPCResponse(status, body) {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          false,
				"unsupported": true,
				"message":     extractConnectErrorMessage(body, "remote skill upload requires a cloud-enabled Antigravity session"),
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}
		var parsed map[string]interface{}
		_ = json.Unmarshal(body, &parsed)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":   true,
			"name": skillName,
			"raw":  parsed,
		})

	case http.MethodDelete:
		if known, present := p.hasUpstreamLSRPC("DeleteRemoteSkill"); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		var req struct {
			SkillID string `json:"skillId"`
			Name    string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}
		id := firstNonEmpty(strings.TrimSpace(req.SkillID), strings.TrimSpace(req.Name))
		if id == "" {
			writeRPCError(w, http.StatusBadRequest, "missing skillId or name")
			return
		}
		body, status, rpcErr := p.callUpstreamRPC(ctx, "DeleteRemoteSkill", map[string]interface{}{
			"skillId": id,
			"name":    id,
		})
		if rpcErr != nil {
			writeRPCError(w, status, rpcErr.Error())
			return
		}
		if isUnimplementedRPCResponse(status, body) {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          false,
				"unsupported": true,
				"message":     extractConnectErrorMessage(body, "remote skill deletion is unsupported on this host"),
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "skillId": id})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

// HandleRemotePlugins serves GET/POST /gateway/remote/plugins, exposing ListRemotePlugins,
// Antigravity 2.39.0's SetDefaultRemotePlugin, and DisconnectRemotePlugin.
func (p *Proxy) HandleRemotePlugins(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	switch r.Method {
	case http.MethodGet:
		if known, present := p.hasUpstreamLSRPC("ListRemotePlugins"); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          true,
				"supported":   false,
				"unsupported": true,
				"plugins":     []interface{}{},
			})
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "ListRemotePlugins", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if isUnimplementedRPCResponse(status, body) {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          true,
				"supported":   false,
				"unsupported": true,
				"plugins":     []interface{}{},
				"message":     extractConnectErrorMessage(body, "remote plugins require cloud agent backend"),
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}
		var parsed map[string]interface{}
		if json.Unmarshal(body, &parsed) != nil || parsed == nil {
			parsed = map[string]interface{}{}
		}
		parsed["ok"] = true
		parsed["supported"] = true
		if _, has := parsed["plugins"]; !has {
			if rp, ok := parsed["remotePlugins"]; ok {
				parsed["plugins"] = rp
			} else {
				parsed["plugins"] = []interface{}{}
			}
		}
		writeJSONStatus(w, http.StatusOK, parsed)

	case http.MethodPost:
		if admin := p.fetchAdminControls(ctx); admin.Applicable && admin.PluginsDisabled {
			writeRPCError(w, http.StatusForbidden, "插件功能已被管理员策略禁用")
			return
		}
		var req struct {
			Action    string `json:"action"` // "set_default" | "disconnect"
			PluginID  string `json:"pluginId"`
			Enabled   *bool  `json:"enabled,omitempty"`
			ProjectID string `json:"projectId,omitempty"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, "无效的请求体")
			return
		}
		pluginID := strings.TrimSpace(req.PluginID)
		if pluginID == "" {
			writeRPCError(w, http.StatusBadRequest, "missing pluginId")
			return
		}
		action := strings.ToLower(strings.TrimSpace(req.Action))
		if action == "" {
			action = "set_default"
		}
		var rpcMethod string
		payload := map[string]interface{}{
			"pluginId": pluginID,
		}
		if req.ProjectID != "" {
			payload["projectId"] = strings.TrimSpace(req.ProjectID)
		}
		switch action {
		case "set_default", "default":
			rpcMethod = "SetDefaultRemotePlugin"
			if req.Enabled != nil {
				payload["enabled"] = *req.Enabled
				payload["isDefault"] = *req.Enabled
			} else {
				payload["enabled"] = true
				payload["isDefault"] = true
			}
		case "disconnect", "remove":
			rpcMethod = "DisconnectRemotePlugin"
		default:
			writeRPCError(w, http.StatusBadRequest, fmt.Sprintf("unsupported action: %s", action))
			return
		}

		if known, present := p.hasUpstreamLSRPC(rpcMethod); known && !present {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": false, "unsupported": true})
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, rpcMethod, payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if isUnimplementedRPCResponse(status, body) {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{
				"ok":          false,
				"unsupported": true,
				"message":     extractConnectErrorMessage(body, rpcMethod+" is unsupported on this host"),
			})
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, strings.TrimSpace(string(body))))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"action":   action,
			"pluginId": pluginID,
		})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}
