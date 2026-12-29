package proxy

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SwarmBrief is a lightweight snapshot of active swarm state embedded in StreamUpdatePayload.
type SwarmBrief struct {
	Active         bool   `json:"active"`
	CoordinatorID  string `json:"coordinatorId"`
	Title          string `json:"title"`
	Phase          string `json:"phase,omitempty"`
	Headline       string `json:"headline,omitempty"`
	WorkingCount   int    `json:"workingCount"`
	TotalMembers   int    `json:"totalMembers"`
	LatestSeq      int    `json:"latestSeq"`
	AttentionCount int    `json:"attentionCount"`
}

// SwarmMemberInfo represents a member in members.json enriched with runtime activity.
type SwarmMemberInfo struct {
	Name           string `json:"name"`
	ConversationID string `json:"conversationId"`
	Model          string `json:"model"`
	Role           string `json:"role"`
	WakeMode       string `json:"wakeMode"`
	WaitSince      string `json:"waitSince,omitempty"`
	LastReadSeq    int    `json:"lastReadSeq"`
	LastNudgedSeq  int    `json:"lastNudgedSeq"`
	Killed         bool   `json:"killed"`
	Status         string `json:"status"` // "working", "waiting", "killed", "error", "stuck"
	LastActivity   string `json:"lastActivity,omitempty"`
	ActivityKind   string `json:"activityKind,omitempty"` // "tool", "thinking", ""
	Steps          int    `json:"steps,omitempty"`
	Posts          int    `json:"posts,omitempty"`
	LastPostSeq    int    `json:"lastPostSeq,omitempty"`
	Workspace      string `json:"workspace,omitempty"`
	WorkspaceMode  string `json:"workspaceMode,omitempty"`
	RoleWorker     bool   `json:"roleWorker,omitempty"`
	UnreadCount    int    `json:"unreadCount"`
	IsCurrent      bool   `json:"isCurrent"`
}

// SwarmBoardMessage is one line from board.jsonl.
type SwarmBoardMessage struct {
	Seq      int      `json:"seq"`
	Agent    string   `json:"agent"`
	Text     string   `json:"text"`
	Time     string   `json:"time"`
	Channel  string   `json:"channel,omitempty"`
	Mentions []string `json:"mentions,omitempty"`
}

// SwarmViewAttention represents an actionable item in view.json.
type SwarmViewAttention struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`     // decision, failure, review, stuck, quota, error, fyi
	Severity string `json:"severity"` // high, med, low
	Title    string `json:"title"`
	Why      string `json:"why,omitempty"`
}

// SwarmViewWorkstream represents a stream of work in view.json.
type SwarmViewWorkstream struct {
	ID     string   `json:"id"`
	Title  string   `json:"title"`
	Owners []string `json:"owners,omitempty"`
	State  string   `json:"state"` // queued, active, blocked, review, done, failed
	Note   string   `json:"note,omitempty"`
}

// SwarmPlanGoal represents goal in plan.json or view.json.
type SwarmPlanGoal struct {
	Title string `json:"title"`
	Line  string `json:"line,omitempty"`
}

// SwarmPlanThread represents a thread entry in plan.json.
type SwarmPlanThread struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	Goal  string   `json:"goal,omitempty"`
	Tasks []string `json:"tasks"`
}

// SwarmPlan mirrors plan.json written by the coordinator (swarm_pane skill).
type SwarmPlan struct {
	Goal    *SwarmPlanGoal    `json:"goal,omitempty"`
	Tasks   map[string]string `json:"tasks,omitempty"`
	Threads []SwarmPlanThread `json:"threads,omitempty"`
}

// SwarmViewThread represents a thread in view.json.
type SwarmViewThread struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Goal        string   `json:"goal,omitempty"`
	Now         string   `json:"now,omitempty"`
	State       string   `json:"state,omitempty"`
	Workstreams []string `json:"workstreams,omitempty"`
	Attention   []string `json:"attention,omitempty"`
}

// SwarmView mirrors the structured summary in view.json written by the swarm narrator.
type SwarmView struct {
	Version        flexString     `json:"version,omitempty"`
	AsOfSeq        int            `json:"as_of_seq,omitempty"`
	UpdatedAt      string         `json:"updated_at,omitempty"`
	Headline       string         `json:"headline,omitempty"`
	Goal           *SwarmPlanGoal `json:"goal,omitempty"`
	RunningSummary string         `json:"running_summary,omitempty"`
	Phase          *struct {
		Label string `json:"label"`
		Index int    `json:"index"`
		Total int    `json:"total"`
	} `json:"phase,omitempty"`
	Attention   []SwarmViewAttention  `json:"attention,omitempty"`
	Workstreams []SwarmViewWorkstream `json:"workstreams,omitempty"`
	Threads     []SwarmViewThread     `json:"threads,omitempty"`
	Now         map[string]string     `json:"now,omitempty"`
	Milestones  []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"milestones,omitempty"`
	Risks []struct {
		ID   string `json:"id"`
		Text string `json:"text"`
	} `json:"risks,omitempty"`
}

// SwarmSnapshot is returned by GET /gateway/swarm.
type SwarmSnapshot struct {
	CascadeID     string              `json:"cascadeId"`
	CoordinatorID string              `json:"coordinatorId"`
	Title         string              `json:"title"`
	ETag          string              `json:"etag"`
	Brief         SwarmBrief          `json:"brief"`
	Members       []SwarmMemberInfo   `json:"members"`
	Messages      []SwarmBoardMessage `json:"messages"`
	TotalMessages int                 `json:"totalMessages,omitempty"`
	HasMoreBefore bool                `json:"hasMoreBefore,omitempty"`
	OldestSeq     int                 `json:"oldestSeq,omitempty"`
	View          *SwarmView          `json:"view,omitempty"`
	Plan          *SwarmPlan          `json:"plan,omitempty"`
}

type swarmBrainTopology struct {
	brainModTime  int64
	scannedAt     time.Time
	knownCoords   map[string]int64    // coordID -> members.json mtime
	coordMembers  map[string][]string // coordID -> valid member conversation IDs
	noSwarmDirs   map[string]int64    // non-swarm dirName -> dir mtime
	memberToCoord map[string]string   // memberConvID -> coordID
}

const swarmTopologyScanTTL = 3 * time.Second

var (
	mentionRegex         = regexp.MustCompile(`@([a-zA-Z0-9_\-]+)`)
	narratorNameRegex    = regexp.MustCompile(`^narrator(-\d+)?$`)
	roleWorkerNameRegex  = regexp.MustCompile(`^(narrator|monitor)(-\d+)?$`)
	thinkingHeadingRe    = regexp.MustCompile(`(?:^|\n)\s*\*\*([^*\n]{3,96})\*\*\s*(?:\n|$)`)
	swarmCoordMu         sync.RWMutex
	memberToCoordCache   = make(map[string]string)
	swarmTopologyByBase  = make(map[string]*swarmBrainTopology)
	swarmTopologyFlights flightGroup[*swarmBrainTopology]
)

// flexString unmarshals either a JSON string, number, or null into a string.
// Antigravity 2.31+ writes wait_since as an integer sequence number in members.json,
// while older/mock fixtures may use a string.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*f = ""
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	*f = flexString(string(trimmed))
	return nil
}

func readCoordinatorMemberIDs(brainBase, coordID string) ([]string, bool) {
	if !cascadeIDRe.MatchString(coordID) {
		return nil, false
	}
	membersPath := filepath.Join(brainBase, coordID, ".system_generated", "swarm", "members.json")
	data, err := os.ReadFile(membersPath)
	if err != nil {
		return nil, false
	}
	var raw struct {
		Members map[string]struct {
			ConversationID string `json:"conversation_id"`
		} `json:"members"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, false
	}
	ids := make([]string, 0, len(raw.Members))
	for _, m := range raw.Members {
		if m.ConversationID != "" && cascadeIDRe.MatchString(m.ConversationID) {
			ids = append(ids, m.ConversationID)
		}
	}
	return ids, true
}

// resolveSwarmDir locates the .system_generated/swarm directory for a conversation ID.
// If the conversation is itself the coordinator, returns its own swarm dir.
// If it is a worker member, finds the coordinator owning this member using a bounded topology cache
// so non-swarm conversations incur at most two stat syscalls instead of scanning brain/.
func resolveSwarmDir(cascadeID string) (string, string) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return "", ""
	}
	for _, agDir := range antigravityHomeCandidates() {
		if dir, coordID := resolveSwarmDirInBase(filepath.Join(agDir, "brain"), cascadeID); dir != "" {
			return dir, coordID
		}
	}
	return "", ""
}

func resolveSwarmDirInBase(brainBase, cascadeID string) (string, string) {
	// 1. Direct check: is cascadeID the coordinator?
	directDir := filepath.Join(brainBase, cascadeID, ".system_generated", "swarm")
	if fi, err := os.Stat(filepath.Join(directDir, "members.json")); err == nil && !fi.IsDir() {
		return directDir, cascadeID
	}

	// 2. Positive cache check (immutable topology snapshot + member map)
	swarmCoordMu.RLock()
	topo := swarmTopologyByBase[brainBase]
	cachedCoord := ""
	if topo != nil {
		cachedCoord = topo.memberToCoord[cascadeID]
	}
	if cachedCoord == "" {
		cachedCoord = memberToCoordCache[cascadeID]
	}
	swarmCoordMu.RUnlock()
	if cachedCoord != "" {
		cachedDir := filepath.Join(brainBase, cachedCoord, ".system_generated", "swarm")
		if fi, err := os.Stat(filepath.Join(cachedDir, "members.json")); err == nil && !fi.IsDir() {
			return cachedDir, cachedCoord
		}
	}

	// 3. Topology & negative cache check (all disk I/O runs outside swarmCoordMu)
	brainFi, err := os.Stat(brainBase)
	if err != nil || !brainFi.IsDir() {
		return "", ""
	}
	brainMtime := brainFi.ModTime().UnixNano()

	// Fast negative hit when brain/ mtime and known coordinator members.json mtimes haven't changed within TTL.
	// Safe without holding swarmCoordMu because published *swarmBrainTopology snapshots are immutable.
	if topo != nil && !topo.scannedAt.IsZero() && time.Since(topo.scannedAt) < swarmTopologyScanTTL && topo.brainModTime == brainMtime {
		coordsUnchanged := true
		for coordID, prevMod := range topo.knownCoords {
			mPath := filepath.Join(brainBase, coordID, ".system_generated", "swarm", "members.json")
			fi, sErr := os.Stat(mPath)
			if sErr != nil || fi.IsDir() || fi.ModTime().UnixNano() != prevMod {
				coordsUnchanged = false
				break
			}
		}
		if coordsUnchanged {
			if coordID := topo.memberToCoord[cascadeID]; coordID != "" {
				return filepath.Join(brainBase, coordID, ".system_generated", "swarm"), coordID
			}
			return "", ""
		}
	}

	// 4. Coalesced per-brainBase directory scan outside swarmCoordMu + atomic snapshot swap.
	nextTopo, scanErr := swarmTopologyFlights.do(brainBase, func() (*swarmBrainTopology, error) {
		swarmCoordMu.RLock()
		prev := swarmTopologyByBase[brainBase]
		swarmCoordMu.RUnlock()

		// Re-check brain mtime inside singleflight in case an earlier flight already refreshed it.
		curBrainMtime := brainMtime
		if bfi, bErr := os.Stat(brainBase); bErr == nil && bfi.IsDir() {
			curBrainMtime = bfi.ModTime().UnixNano()
		}

		entries, readErr := os.ReadDir(brainBase)
		if readErr != nil {
			return nil, readErr
		}

		next := &swarmBrainTopology{
			brainModTime:  curBrainMtime,
			scannedAt:     time.Now(),
			knownCoords:   make(map[string]int64),
			coordMembers:  make(map[string][]string),
			noSwarmDirs:   make(map[string]int64),
			memberToCoord: make(map[string]string),
		}

		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dirName := e.Name()
			var dirMod int64
			if info, iErr := e.Info(); iErr == nil {
				dirMod = info.ModTime().UnixNano()
			}
			if prev != nil {
				if prevNoMod, isNoSwarm := prev.noSwarmDirs[dirName]; isNoSwarm && prevNoMod == dirMod && dirMod != 0 {
					if len(next.noSwarmDirs) < 4096 {
						next.noSwarmDirs[dirName] = dirMod
					}
					continue
				}
			}
			mPath := filepath.Join(brainBase, dirName, ".system_generated", "swarm", "members.json")
			fi, sErr := os.Stat(mPath)
			if sErr != nil || fi.IsDir() {
				if len(next.noSwarmDirs) < 4096 {
					next.noSwarmDirs[dirName] = dirMod
				}
				continue
			}
			mMod := fi.ModTime().UnixNano()
			var memberIDs []string
			if prev != nil && prev.knownCoords[dirName] == mMod {
				if cachedMembers, ok := prev.coordMembers[dirName]; ok {
					memberIDs = cachedMembers
				}
			}
			if memberIDs == nil {
				parsedIDs, ok := readCoordinatorMemberIDs(brainBase, dirName)
				if !ok {
					continue
				}
				memberIDs = parsedIDs
			}
			next.knownCoords[dirName] = mMod
			next.coordMembers[dirName] = memberIDs
			for _, mid := range memberIDs {
				if len(next.memberToCoord) < 2048 {
					next.memberToCoord[mid] = dirName
				}
			}
		}

		swarmCoordMu.Lock()
		if len(swarmTopologyByBase) > 8 {
			swarmTopologyByBase = make(map[string]*swarmBrainTopology)
		}
		swarmTopologyByBase[brainBase] = next
		for mid, cid := range next.memberToCoord {
			if len(memberToCoordCache) > 2048 {
				memberToCoordCache = make(map[string]string)
			}
			memberToCoordCache[mid] = cid
		}
		swarmCoordMu.Unlock()

		return next, nil
	})
	if scanErr != nil || nextTopo == nil {
		return "", ""
	}
	if coordID := nextTopo.memberToCoord[cascadeID]; coordID != "" {
		return filepath.Join(brainBase, coordID, ".system_generated", "swarm"), coordID
	}
	return "", ""
}

type rawSwarmMemberEntry struct {
	ConversationID string     `json:"conversation_id"`
	Model          string     `json:"model"`
	Role           string     `json:"role"`
	WakeMode       string     `json:"wake_mode"`
	WaitSince      flexString `json:"wait_since"`
	LastReadSeq    int        `json:"last_read_seq"`
	LastNudgedSeq  int        `json:"last_nudged_seq"`
	Killed         bool       `json:"killed"`
	Workspace      string     `json:"workspace"`
	WorkspaceMode  string     `json:"workspace_mode"`
}

func isSwarmRoleWorker(name, role string) bool {
	if role != "" && role != "worker" && role != "coordinator" {
		return true
	}
	return roleWorkerNameRegex.MatchString(name)
}

func readSwarmPlan(swarmDir string) (*SwarmPlan, int64, int64) {
	pPath := filepath.Join(swarmDir, "plan.json")
	fi, err := os.Stat(pPath)
	if err != nil || fi.IsDir() {
		return nil, 0, 0
	}
	const maxPlanBytes = 64 * 1024
	if fi.Size() <= 0 || fi.Size() > maxPlanBytes {
		return nil, fi.ModTime().UnixNano(), fi.Size()
	}
	data, err := os.ReadFile(pPath)
	if err != nil || len(data) == 0 {
		return nil, fi.ModTime().UnixNano(), fi.Size()
	}
	var plan SwarmPlan
	if err := json.Unmarshal(data, &plan); err != nil {
		return nil, fi.ModTime().UnixNano(), fi.Size()
	}
	return &plan, fi.ModTime().UnixNano(), fi.Size()
}

// resolveSwarmViewPath resolves <swarmDir>/view.json first, falling back to
// <brainBase>/<narratorConvId>/swarm_view/view.json per Antigravity 2.32.1 swarm_board/main.mjs.
func resolveSwarmViewPath(brainBase, swarmDir string, members map[string]rawSwarmMemberEntry) (string, int64) {
	primary := filepath.Join(swarmDir, "view.json")
	if fi, err := os.Stat(primary); err == nil && !fi.IsDir() {
		return primary, fi.ModTime().UnixNano()
	}
	if brainBase == "" || len(members) == 0 {
		return primary, 0
	}
	names := make([]string, 0, len(members))
	for name := range members {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		m := members[name]
		if m.ConversationID == "" || !cascadeIDRe.MatchString(m.ConversationID) {
			continue
		}
		if m.Role == "narrator" || narratorNameRegex.MatchString(name) {
			fallback := filepath.Join(brainBase, m.ConversationID, "swarm_view", "view.json")
			if fi, err := os.Stat(fallback); err == nil && !fi.IsDir() {
				return fallback, fi.ModTime().UnixNano()
			}
		}
	}
	return primary, 0
}

// computeMembersTranscriptDigest computes a fast FNV-1a digest of active members' transcript.jsonl
// mtime and byte size so ETag and stream signatures reflect live worker progress immediately.
func computeMembersTranscriptDigest(brainBase string, members map[string]rawSwarmMemberEntry) uint64 {
	if brainBase == "" || len(members) == 0 {
		return 0
	}
	names := make([]string, 0, len(members))
	for name, m := range members {
		if !m.Killed && m.ConversationID != "" && cascadeIDRe.MatchString(m.ConversationID) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return 0
	}
	sort.Strings(names)
	h := fnv.New64a()
	var scratch [16]byte
	for _, name := range names {
		m := members[name]
		tPath := filepath.Join(brainBase, m.ConversationID, ".system_generated", "logs", "transcript.jsonl")
		if fi, err := os.Stat(tPath); err == nil && !fi.IsDir() {
			_, _ = h.Write([]byte(name))
			_, _ = h.Write(strconv.AppendInt(scratch[:0], fi.ModTime().UnixNano(), 16))
			_, _ = h.Write([]byte{':'})
			_, _ = h.Write(strconv.AppendInt(scratch[:0], fi.Size(), 16))
		}
	}
	return h.Sum64()
}

// GetSwarmSignature returns a lightweight mtime+size signature for the conversation's swarm files
// so stream fast-path polling can detect swarm state changes immediately.
func GetSwarmSignature(cascadeID string) string {
	swarmDir, coordID := resolveSwarmDir(cascadeID)
	if swarmDir == "" {
		return ""
	}
	return getSwarmSignatureResolved(swarmDir, coordID)
}

func getSwarmSignatureResolved(swarmDir, coordID string) string {
	var mMod, mSize, bMod, bSize, vMod, pMod, pSize int64
	membersPath := filepath.Join(swarmDir, "members.json")
	fiMembers, mStatErr := os.Stat(membersPath)
	if mStatErr == nil && fiMembers != nil {
		mMod = fiMembers.ModTime().UnixNano()
		mSize = fiMembers.Size()
	}
	if fi, err := os.Stat(filepath.Join(swarmDir, "board.jsonl")); err == nil {
		bMod = fi.ModTime().UnixNano()
		bSize = fi.Size()
	}
	if fi, err := os.Stat(filepath.Join(swarmDir, "plan.json")); err == nil && !fi.IsDir() {
		pMod = fi.ModTime().UnixNano()
		pSize = fi.Size()
	}

	brainBase := swarmBrainBaseFromSwarmDir(swarmDir)

	var tDigest uint64
	if mStatErr == nil && fiMembers != nil && !fiMembers.IsDir() {
		cacheKey := brainBase + "\x00" + coordID
		if members, mErr := loadCachedSwarmMembers(cacheKey, membersPath, fiMembers); mErr == nil {
			_, vMod = resolveSwarmViewPath(brainBase, swarmDir, members)
			tDigest = computeThrottledMembersTranscriptDigest(cacheKey, brainBase, members)
		}
	} else if fi, err := os.Stat(filepath.Join(swarmDir, "view.json")); err == nil {
		vMod = fi.ModTime().UnixNano()
	}
	return fmt.Sprintf("%s:%d-%d:%d-%d:%d:%d-%d:%x", coordID, mMod, mSize, bMod, bSize, vMod, pMod, pSize, tDigest)
}

type cachedSwarmBriefEntry struct {
	sig   string
	brief SwarmBrief
}

type cachedSwarmDigestEntry struct {
	computedAt time.Time
	digest     uint64
}

type cachedMemberTranscriptEntry struct {
	modTime int64
	size    int64
	summary memberTranscriptSummary
}

type cachedSwarmBoardEntry struct {
	modTime       int64
	size          int64
	offset        int64
	totalMessages int
	latestSeq     int
	postCounts    map[string]int
	lastPostSeqs  map[string]int
	messages      []SwarmBoardMessage
	truncatedHead bool // true when older messages beyond maxCachedBoardMessages were trimmed
}

const (
	swarmLargeMemberThreshold    = 32
	swarmLargeDigestThrottle     = 1500 * time.Millisecond
	maxSwarmTranscriptCacheSize  = 1024
	maxSwarmBoardCacheEntries    = 32
	maxCachedBoardMessages       = 4000
	defaultSwarmSnapshotMsgLimit = 200
)

var (
	swarmBriefCacheMu      sync.RWMutex
	swarmBriefCache        = make(map[string]cachedSwarmBriefEntry)
	swarmMembersCacheMu    sync.RWMutex
	swarmMembersCache      = make(map[string]cachedSwarmMembersEntry)
	swarmMembersCacheLimit = 512
	swarmDigestCacheMu     sync.Mutex
	swarmDigestCache       = make(map[string]cachedSwarmDigestEntry)
	swarmTranscriptCacheMu sync.RWMutex
	swarmTranscriptCache   = make(map[string]cachedMemberTranscriptEntry)
	swarmTranscriptFlights flightGroup[memberTranscriptSummary]
	swarmBoardCacheMu      sync.RWMutex
	swarmBoardCache        = make(map[string]*cachedSwarmBoardEntry)
	swarmBoardFlights      flightGroup[*cachedSwarmBoardEntry]
	swarmWorkerNameRe      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,31}$`)
)

func computeThrottledMembersTranscriptDigest(cacheKey, brainBase string, members map[string]rawSwarmMemberEntry) uint64 {
	if len(members) <= swarmLargeMemberThreshold {
		return computeMembersTranscriptDigest(brainBase, members)
	}
	now := time.Now()
	swarmDigestCacheMu.Lock()
	if entry, ok := swarmDigestCache[cacheKey]; ok && now.Sub(entry.computedAt) < swarmLargeDigestThrottle {
		d := entry.digest
		swarmDigestCacheMu.Unlock()
		return d
	}
	swarmDigestCacheMu.Unlock()

	d := computeMembersTranscriptDigest(brainBase, members)
	swarmDigestCacheMu.Lock()
	if len(swarmDigestCache) > 128 {
		swarmDigestCache = make(map[string]cachedSwarmDigestEntry)
	}
	swarmDigestCache[cacheKey] = cachedSwarmDigestEntry{computedAt: now, digest: d}
	swarmDigestCacheMu.Unlock()
	return d
}

type cachedSwarmMembersEntry struct {
	modTime    int64
	size       int64
	title      string
	members    map[string]rawSwarmMemberEntry
	lastUsedAt time.Time
}

func evictOldestSwarmMembersLocked(evictCount int) {
	if evictCount <= 0 || len(swarmMembersCache) == 0 {
		return
	}
	type keyAge struct {
		key string
		at  time.Time
	}
	items := make([]keyAge, 0, len(swarmMembersCache))
	for k, v := range swarmMembersCache {
		items = append(items, keyAge{key: k, at: v.lastUsedAt})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].at.Before(items[j].at)
	})
	if evictCount > len(items) {
		evictCount = len(items)
	}
	for i := 0; i < evictCount; i++ {
		delete(swarmMembersCache, items[i].key)
	}
}

type cachedSwarmMissEntry struct {
	modTimeNano int64
	checkedAt   time.Time
}

var (
	swarmListMissMu    sync.RWMutex
	swarmListMissCache = make(map[string]cachedSwarmMissEntry)
)

const (
	maxSwarmListMissEntries = 4096
	swarmMissIdleTTL        = 60 * time.Second
	swarmMissRunningTTL     = 2 * time.Second
)

// SwarmListSummary is lightweight swarm metadata attached to conversation list entries.
type SwarmListSummary struct {
	HasSwarm           bool
	WorkingCount       int
	TotalMembers       int
	LatestActivityTime time.Time
}

func loadCachedSwarmMembers(cacheKey, membersPath string, fi os.FileInfo) (map[string]rawSwarmMemberEntry, error) {
	_, members, err := loadCachedSwarmMembersWithTitle(cacheKey, membersPath, fi)
	return members, err
}

func loadCachedSwarmMembersWithTitle(cacheKey, membersPath string, fi os.FileInfo) (string, map[string]rawSwarmMemberEntry, error) {
	modTime := fi.ModTime().UnixNano()
	size := fi.Size()
	now := time.Now()

	swarmMembersCacheMu.Lock()
	if entry, ok := swarmMembersCache[cacheKey]; ok && entry.modTime == modTime && entry.size == size {
		entry.lastUsedAt = now
		swarmMembersCache[cacheKey] = entry
		title := entry.title
		members := entry.members
		swarmMembersCacheMu.Unlock()
		return title, members, nil
	}
	swarmMembersCacheMu.Unlock()

	data, err := os.ReadFile(membersPath)
	if err != nil {
		return "", nil, err
	}
	var raw struct {
		Title   string                         `json:"title"`
		Members map[string]rawSwarmMemberEntry `json:"members"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return "", nil, err
	}
	if raw.Members == nil {
		raw.Members = make(map[string]rawSwarmMemberEntry)
	}

	swarmMembersCacheMu.Lock()
	if _, exists := swarmMembersCache[cacheKey]; !exists && swarmMembersCacheLimit > 0 && len(swarmMembersCache) >= swarmMembersCacheLimit {
		evictCount := len(swarmMembersCache) - swarmMembersCacheLimit + 1
		if evictCount < swarmMembersCacheLimit/8 {
			evictCount = swarmMembersCacheLimit / 8
		}
		evictOldestSwarmMembersLocked(evictCount)
	}
	swarmMembersCache[cacheKey] = cachedSwarmMembersEntry{
		modTime:    modTime,
		size:       size,
		title:      raw.Title,
		members:    raw.Members,
		lastUsedAt: now,
	}
	swarmMembersCacheMu.Unlock()
	return raw.Title, raw.Members, nil
}

func swarmBrainBaseFromSwarmDir(swarmDir string) string {
	if swarmDir != "" {
		// swarmDir is <brainBase>/<coordID>/.system_generated/swarm
		if base := filepath.Dir(filepath.Dir(filepath.Dir(swarmDir))); base != "" && base != "." {
			return base
		}
	}
	if agDir := resolveAntigravityHomeDir(); agDir != "" {
		return filepath.Join(agDir, "brain")
	}
	return ""
}

// InspectSwarmCoordinatorForList inspects whether coordID owns a swarm session and summarizes
// its active worker count and latest activity time for the conversation list.
// Non-swarm conversations incur at most two stat syscalls and return nil.
func InspectSwarmCoordinatorForList(
	coordID string,
	rawMemberStatuses map[string]string,
	rawMemberModTimes map[string]time.Time,
) *SwarmListSummary {
	candidates := antigravityHomeCandidates()
	return InspectSwarmCoordinatorForListInDirs(candidates, candidatesCachePrefix(candidates), coordID, rawMemberStatuses, rawMemberModTimes)
}

func InspectSwarmCoordinatorForListInDirs(
	candidates []string,
	candidatesPrefix string,
	coordID string,
	rawMemberStatuses map[string]string,
	rawMemberModTimes map[string]time.Time,
) *SwarmListSummary {
	if coordID == "" || !cascadeIDRe.MatchString(coordID) {
		return nil
	}
	if candidates == nil {
		candidates = antigravityHomeCandidates()
		candidatesPrefix = candidatesCachePrefix(candidates)
	}
	isRunning := rawMemberStatuses[coordID] == "CASCADE_RUN_STATUS_RUNNING"
	var modNano int64
	if mt, ok := rawMemberModTimes[coordID]; ok && !mt.IsZero() {
		modNano = mt.UnixNano()
	}
	missKey := candidatesPrefix + "\x00" + coordID
	now := time.Now()
	missTTL := swarmMissIdleTTL
	if isRunning {
		missTTL = swarmMissRunningTTL
	}
	swarmListMissMu.RLock()
	if miss, ok := swarmListMissCache[missKey]; ok && miss.modTimeNano == modNano && now.Sub(miss.checkedAt) < missTTL {
		swarmListMissMu.RUnlock()
		return nil
	}
	swarmListMissMu.RUnlock()

	var brainBase, swarmDir, membersPath string
	var fiMembers os.FileInfo
	hasInitOnlySwarm := false
	for _, agDir := range candidates {
		candBase := filepath.Join(agDir, "brain")
		candSwarm := filepath.Join(candBase, coordID, ".system_generated", "swarm")
		candMembers := filepath.Join(candSwarm, "members.json")
		if fi, err := os.Stat(candMembers); err == nil && !fi.IsDir() {
			brainBase = candBase
			swarmDir = candSwarm
			membersPath = candMembers
			fiMembers = fi
			break
		}
		if fiSwarm, sErr := os.Stat(filepath.Join(candSwarm, "swarm.json")); sErr == nil && !fiSwarm.IsDir() {
			hasInitOnlySwarm = true
		}
	}
	if fiMembers == nil {
		if hasInitOnlySwarm {
			return &SwarmListSummary{HasSwarm: true}
		}
		swarmListMissMu.Lock()
		if len(swarmListMissCache) >= maxSwarmListMissEntries {
			swarmListMissCache = make(map[string]cachedSwarmMissEntry)
		}
		swarmListMissCache[missKey] = cachedSwarmMissEntry{
			modTimeNano: modNano,
			checkedAt:   now,
		}
		swarmListMissMu.Unlock()
		return nil
	}

	cacheKey := brainBase + "\x00" + coordID
	members, err := loadCachedSwarmMembers(cacheKey, membersPath, fiMembers)
	if err != nil {
		return &SwarmListSummary{HasSwarm: true}
	}

	totalMembers := len(members)
	workingCount := 0
	var latestMod time.Time
	recordMod := func(t time.Time) {
		if !t.IsZero() && t.After(latestMod) {
			latestMod = t
		}
	}

	for _, m := range members {
		cid := strings.TrimSpace(m.ConversationID)
		if cid != "" {
			if mt, ok := rawMemberModTimes[cid]; ok {
				recordMod(mt)
			}
		}
		if m.Killed {
			continue
		}
		tPath := ""
		if brainBase != "" && cid != "" && cascadeIDRe.MatchString(cid) {
			tPath = filepath.Join(brainBase, cid, ".system_generated", "logs", "transcript.jsonl")
		}
		if rawSt, hasUpstream := rawMemberStatuses[cid]; hasUpstream && rawSt != "" {
			if rawSt == "CASCADE_RUN_STATUS_RUNNING" {
				if tPath != "" {
					if st, _ := readMemberTranscriptActivity(tPath); st == "error" || st == "waiting" {
						continue
					}
				}
				workingCount++
			}
			continue
		}
		wakeMode := strings.TrimSpace(m.WakeMode)
		if strings.EqualFold(wakeMode, "working") {
			if tPath != "" {
				if st, _ := readMemberTranscriptActivity(tPath); st == "error" || st == "waiting" {
					continue
				}
			}
			workingCount++
		} else if wakeMode == "" && tPath != "" {
			if st, _ := readMemberTranscriptActivity(tPath); st == "working" {
				workingCount++
			}
		}
	}

	// While the swarm is actively executing, fold in live filesystem mtimes so the coordinator
	// reflects real-time progress even before upstream flushes worker summaries.
	if workingCount > 0 {
		recordMod(fiMembers.ModTime())
		if fiBoard, bErr := os.Stat(filepath.Join(swarmDir, "board.jsonl")); bErr == nil && !fiBoard.IsDir() {
			recordMod(fiBoard.ModTime())
		}
		if _, vMod := resolveSwarmViewPath(brainBase, swarmDir, members); vMod > 0 {
			recordMod(time.Unix(0, vMod))
		}
		for _, m := range members {
			if m.Killed {
				continue
			}
			cid := strings.TrimSpace(m.ConversationID)
			if cid == "" || !cascadeIDRe.MatchString(cid) {
				continue
			}
			tPath := filepath.Join(brainBase, cid, ".system_generated", "logs", "transcript.jsonl")
			if fi, tErr := os.Stat(tPath); tErr == nil && !fi.IsDir() {
				recordMod(fi.ModTime())
			}
		}
	}

	return &SwarmListSummary{
		HasSwarm:           true,
		WorkingCount:       workingCount,
		TotalMembers:       totalMembers,
		LatestActivityTime: latestMod,
	}
}

const swarmPendingBoardWakeWindow = 2 * time.Minute

// SwarmActivityState summarizes live Swarm activity for Watcher notification decisions.
// Unlike SwarmBrief.Active (which is true whenever members.json exists on disk),
// SwarmActivityState distinguishes actively collaborating Swarms from finished ones.
type SwarmActivityState struct {
	HasSwarm            bool
	LiveWorkerCount     int
	LiveWorkerIDs       []string
	KilledWorkerIDs     map[string]bool
	WorkingWorkerCount  int
	BusyWorkerCount     int
	HasPendingBoardWake bool
	LatestActivityTime  time.Time
}

// IsActivelyWorking reports whether any non-killed, non-narrator Swarm worker is currently
// running, holding a non-daemon background task / notFullyIdle state, or has an unread
// recent board wakeup assignment in flight.
func (s *SwarmActivityState) IsActivelyWorking() bool {
	return s != nil && (s.WorkingWorkerCount > 0 || s.BusyWorkerCount > 0 || s.HasPendingBoardWake)
}

// IsRecentlyActive reports whether Swarm metadata, board posts, or live workers had activity
// within window relative to now.
func (s *SwarmActivityState) IsRecentlyActive(now time.Time, window time.Duration) bool {
	if s == nil || s.LatestActivityTime.IsZero() || window <= 0 {
		return false
	}
	diff := now.Sub(s.LatestActivityTime)
	if diff < -5*time.Second {
		return false
	}
	return diff <= window
}

func isSwarmCoordinatorMember(name, cid, role, coordID string) bool {
	return (cid != "" && cid == coordID) ||
		strings.EqualFold(strings.TrimSpace(name), "coordinator") ||
		strings.EqualFold(strings.TrimSpace(role), "coordinator")
}

func isSwarmNarratorMember(name, role string) bool {
	return strings.EqualFold(strings.TrimSpace(role), "narrator") || narratorNameRegex.MatchString(strings.TrimSpace(name))
}

func boardMessageMentionsWorker(msg SwarmBoardMessage, workerName string) bool {
	if strings.EqualFold(strings.TrimSpace(msg.Agent), strings.TrimSpace(workerName)) {
		return false
	}
	found := mentionRegex.FindAllStringSubmatch(msg.Text, -1)
	for _, m := range found {
		if len(m) <= 1 {
			continue
		}
		target := strings.TrimSpace(m[1])
		if strings.EqualFold(target, workerName) || strings.EqualFold(target, "all") {
			return true
		}
	}
	return false
}

// InspectSwarmActivityForWatcher evaluates whether coordID owns a Swarm with active workers,
// waiting workers holding background tasks/timers (rawMemberBusy), or recent unread board handoffs.
// Non-swarm conversations reuse swarmListMissCache and incur at most two stat syscalls.
func InspectSwarmActivityForWatcher(
	coordID string,
	rawMemberStatuses map[string]string,
	rawMemberBusy map[string]bool,
	rawMemberModTimes map[string]time.Time,
	now time.Time,
) *SwarmActivityState {
	return inspectSwarmActivityForWatcherInDirs(nil, coordID, rawMemberStatuses, rawMemberBusy, rawMemberModTimes, now)
}

func inspectSwarmActivityForWatcherInDirs(
	candidates []string,
	coordID string,
	rawMemberStatuses map[string]string,
	rawMemberBusy map[string]bool,
	rawMemberModTimes map[string]time.Time,
	now time.Time,
) *SwarmActivityState {
	if candidates == nil {
		candidates = antigravityHomeCandidates()
	}
	return inspectSwarmActivityForWatcherInDirsWithPrefix(candidates, candidatesCachePrefix(candidates), coordID, rawMemberStatuses, rawMemberBusy, rawMemberModTimes, now)
}

func inspectSwarmActivityForWatcherInDirsWithPrefix(
	candidates []string,
	candidatesPrefix string,
	coordID string,
	rawMemberStatuses map[string]string,
	rawMemberBusy map[string]bool,
	rawMemberModTimes map[string]time.Time,
	now time.Time,
) *SwarmActivityState {
	if coordID == "" || !cascadeIDRe.MatchString(coordID) {
		return nil
	}
	if now.IsZero() {
		now = time.Now()
	}

	if candidates == nil {
		candidates = antigravityHomeCandidates()
		candidatesPrefix = candidatesCachePrefix(candidates)
	}
	isRunning := rawMemberStatuses[coordID] == "CASCADE_RUN_STATUS_RUNNING"
	var modNano int64
	if mt, ok := rawMemberModTimes[coordID]; ok && !mt.IsZero() {
		modNano = mt.UnixNano()
	}
	missKey := candidatesPrefix + "\x00" + coordID
	wallNow := time.Now()
	missTTL := swarmMissIdleTTL
	if isRunning {
		missTTL = swarmMissRunningTTL
	}
	swarmListMissMu.RLock()
	if miss, ok := swarmListMissCache[missKey]; ok && miss.modTimeNano == modNano && wallNow.Sub(miss.checkedAt) < missTTL {
		swarmListMissMu.RUnlock()
		return nil
	}
	swarmListMissMu.RUnlock()

	var brainBase, swarmDir, membersPath string
	var fiMembers os.FileInfo
	var fiSwarmOnly os.FileInfo
	for _, agDir := range candidates {
		candBase := filepath.Join(agDir, "brain")
		candSwarm := filepath.Join(candBase, coordID, ".system_generated", "swarm")
		candMembers := filepath.Join(candSwarm, "members.json")
		if fi, err := os.Stat(candMembers); err == nil && !fi.IsDir() {
			brainBase = candBase
			swarmDir = candSwarm
			membersPath = candMembers
			fiMembers = fi
			break
		}
		if fiSwarm, sErr := os.Stat(filepath.Join(candSwarm, "swarm.json")); sErr == nil && !fiSwarm.IsDir() {
			fiSwarmOnly = fiSwarm
		}
	}
	if fiMembers == nil {
		if fiSwarmOnly != nil {
			return &SwarmActivityState{
				HasSwarm:           true,
				LatestActivityTime: fiSwarmOnly.ModTime(),
			}
		}
		swarmListMissMu.Lock()
		if len(swarmListMissCache) >= maxSwarmListMissEntries {
			swarmListMissCache = make(map[string]cachedSwarmMissEntry)
		}
		swarmListMissCache[missKey] = cachedSwarmMissEntry{
			modTimeNano: modNano,
			checkedAt:   wallNow,
		}
		swarmListMissMu.Unlock()
		return nil
	}

	cacheKey := brainBase + "\x00" + coordID
	members, err := loadCachedSwarmMembers(cacheKey, membersPath, fiMembers)
	if err != nil {
		return &SwarmActivityState{HasSwarm: true, LatestActivityTime: fiMembers.ModTime()}
	}

	state := &SwarmActivityState{
		HasSwarm: true,
	}
	var latestActivity time.Time
	recordActivity := func(t time.Time) {
		if !t.IsZero() && t.After(latestActivity) {
			latestActivity = t
		}
	}

	type liveWorkerRef struct {
		name  string
		entry rawSwarmMemberEntry
	}
	liveWorkers := make([]liveWorkerRef, 0, len(members))

	for name, m := range members {
		cid := strings.TrimSpace(m.ConversationID)
		if isSwarmCoordinatorMember(name, cid, m.Role, coordID) || isSwarmNarratorMember(name, m.Role) {
			continue
		}
		if m.Killed {
			if cid != "" {
				if state.KilledWorkerIDs == nil {
					state.KilledWorkerIDs = make(map[string]bool)
				}
				state.KilledWorkerIDs[cid] = true
			}
			continue
		}
		state.LiveWorkerCount++
		if cid != "" {
			state.LiveWorkerIDs = append(state.LiveWorkerIDs, cid)
			if mt, ok := rawMemberModTimes[cid]; ok {
				recordActivity(mt)
			}
		}
		liveWorkers = append(liveWorkers, liveWorkerRef{name: name, entry: m})

		tPath := ""
		var transcriptMod time.Time
		if brainBase != "" && cid != "" && cascadeIDRe.MatchString(cid) {
			tPath = filepath.Join(brainBase, cid, ".system_generated", "logs", "transcript.jsonl")
			if fiT, tErr := os.Stat(tPath); tErr == nil && !fiT.IsDir() {
				transcriptMod = fiT.ModTime()
				recordActivity(transcriptMod)
			}
		}

		workerMod := rawMemberModTimes[cid]
		workerFreshRef := workerMod
		if transcriptMod.After(workerFreshRef) {
			workerFreshRef = transcriptMod
		}
		if fiMembers != nil && fiMembers.ModTime().After(workerFreshRef) {
			workerFreshRef = fiMembers.ModTime()
		}
		if rawSt, hasUpstream := rawMemberStatuses[cid]; hasUpstream && rawSt != "" {
			if rawSt == "CASCADE_RUN_STATUS_RUNNING" {
				if !isSubagentBusyFresh(rawSt, workerFreshRef, now) {
					continue
				}
				if tPath != "" {
					if st, _ := readMemberTranscriptActivity(tPath); st == "error" || st == "waiting" {
						continue
					}
				}
				state.WorkingWorkerCount++
				continue
			}
			if rawMemberBusy[cid] && isSubagentBusyFresh(rawSt, workerFreshRef, now) {
				state.BusyWorkerCount++
			}
			continue
		}

		if cid != "" && rawMemberBusy[cid] {
			if isSubagentBusyFresh("", workerFreshRef, now) {
				state.BusyWorkerCount++
			}
			continue
		}
		// Disk-only fallback (when upstream no longer lists this worker): guard against
		// weeks-old crashed Swarms whose members.json/transcript stayed in "working".
		if !workerFreshRef.IsZero() && now.Sub(workerFreshRef) > staleSubagentBusyMaxAge {
			continue
		}
		wakeMode := strings.TrimSpace(m.WakeMode)
		if strings.EqualFold(wakeMode, "working") {
			if tPath != "" {
				if st, _ := readMemberTranscriptActivity(tPath); st == "error" || st == "waiting" {
					continue
				}
			}
			state.WorkingWorkerCount++
		} else if wakeMode == "" && tPath != "" {
			if st, _ := readMemberTranscriptActivity(tPath); st == "working" {
				state.WorkingWorkerCount++
			}
		}
	}

	// Only fold filesystem mtimes when live workers exist or board has recent posts,
	// so historical finished swarms with upstream timestamps from yesterday don't look "recent"
	// just because a file was copied or created during a test.
	boardPath := filepath.Join(swarmDir, "board.jsonl")
	fiBoard, boardErr := os.Stat(boardPath)
	hasBoard := boardErr == nil && !fiBoard.IsDir() && fiBoard.Size() > 0

	if state.LiveWorkerCount > 0 && hasBoard {
		msgs, latestSeq, _, _, _, _ := readSwarmBoardWindow(boardPath, fiBoard.ModTime().UnixNano(), fiBoard.Size(), 0, 0, 30)
		var latestBoardMsgTime time.Time
		for i := len(msgs) - 1; i >= 0; i-- {
			if ts := strings.TrimSpace(msgs[i].Time); ts != "" {
				if parsed, pErr := time.Parse(time.RFC3339Nano, ts); pErr == nil {
					latestBoardMsgTime = parsed
					break
				}
			}
		}
		if !latestBoardMsgTime.IsZero() {
			recordActivity(latestBoardMsgTime)
		} else {
			recordActivity(fiBoard.ModTime())
		}

		if !state.IsActivelyWorking() && latestSeq > 0 {
			boardRefTime := latestBoardMsgTime
			if boardRefTime.IsZero() {
				boardRefTime = fiBoard.ModTime()
			}
			age := now.Sub(boardRefTime)
			if age >= -5*time.Second && age <= swarmPendingBoardWakeWindow {
				for _, lw := range liveWorkers {
					if lw.entry.LastNudgedSeq > lw.entry.LastReadSeq {
						state.HasPendingBoardWake = true
						break
					}
					if latestSeq <= lw.entry.LastReadSeq {
						continue
					}
					for i := len(msgs) - 1; i >= 0; i-- {
						msg := msgs[i]
						if msg.Seq <= lw.entry.LastReadSeq {
							break
						}
						if boardMessageMentionsWorker(msg, lw.name) {
							state.HasPendingBoardWake = true
							break
						}
					}
					if state.HasPendingBoardWake {
						break
					}
				}
			}
		}
	}

	if state.WorkingWorkerCount > 0 || state.BusyWorkerCount > 0 || state.HasPendingBoardWake {
		recordActivity(fiMembers.ModTime())
		if hasBoard {
			recordActivity(fiBoard.ModTime())
		}
	}
	if latestActivity.IsZero() && state.LiveWorkerCount > 0 {
		recordActivity(fiMembers.ModTime())
	}

	state.LatestActivityTime = latestActivity
	return state
}

// readBoardLatestSeqTail reads the highest sequence number near the end of board.jsonl
// using a bounded reverse-tail seek instead of scanning the entire file from byte 0.
func readBoardLatestSeqTail(boardPath string) int {
	f, err := os.Open(boardPath)
	if err != nil {
		return 0
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil || fi.Size() <= 0 {
		return 0
	}

	for _, tailWindow := range []int64{64 * 1024, 512 * 1024} {
		offset := fi.Size() - tailWindow
		if offset < 0 {
			offset = 0
		}
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return 0
		}
		buf, err := io.ReadAll(io.LimitReader(f, tailWindow))
		if err != nil || len(buf) == 0 {
			return 0
		}
		if offset > 0 {
			if nl := bytes.IndexByte(buf, '\n'); nl >= 0 {
				buf = buf[nl+1:]
			}
		}
		latestSeq := 0
		lines := bytes.Split(buf, []byte{'\n'})
		for i := len(lines) - 1; i >= 0; i-- {
			line := bytes.TrimSpace(lines[i])
			if len(line) == 0 {
				continue
			}
			var m struct {
				Seq int `json:"seq"`
			}
			if err := json.Unmarshal(line, &m); err == nil && m.Seq > latestSeq {
				latestSeq = m.Seq
				break
			}
		}
		if latestSeq > 0 || offset == 0 {
			return latestSeq
		}
	}
	return 0
}

// GetSwarmBrief extracts a lightweight brief of the swarm for streaming.
func GetSwarmBrief(cascadeID string) *SwarmBrief {
	swarmDir, coordID := resolveSwarmDir(cascadeID)
	if swarmDir == "" {
		return nil
	}

	sig := getSwarmSignatureResolved(swarmDir, coordID)
	if sig != "" {
		swarmBriefCacheMu.RLock()
		if entry, ok := swarmBriefCache[coordID]; ok && entry.sig == sig {
			cp := entry.brief
			swarmBriefCacheMu.RUnlock()
			return &cp
		}
		swarmBriefCacheMu.RUnlock()
	}

	membersPath := filepath.Join(swarmDir, "members.json")
	fiMembers, err := os.Stat(membersPath)
	if err != nil || fiMembers.IsDir() {
		return nil
	}
	brainBase := swarmBrainBaseFromSwarmDir(swarmDir)
	cacheKey := brainBase + "\x00" + coordID
	swarmTitle, rawMembersMap, err := loadCachedSwarmMembersWithTitle(cacheKey, membersPath, fiMembers)
	if err != nil {
		return nil
	}

	total := len(rawMembersMap)
	working := 0
	for _, m := range rawMembersMap {
		if m.Killed {
			continue
		}
		status := "working"
		if brainBase != "" && m.ConversationID != "" && cascadeIDRe.MatchString(m.ConversationID) {
			tPath := filepath.Join(brainBase, m.ConversationID, ".system_generated", "logs", "transcript.jsonl")
			if st, _ := readMemberTranscriptActivity(tPath); st != "" {
				status = st
			}
		}
		if status == "working" {
			working++
		}
	}

	brief := &SwarmBrief{
		Active:        true,
		CoordinatorID: coordID,
		Title:         swarmTitle,
		TotalMembers:  total,
		WorkingCount:  working,
	}
	if brief.Title == "" {
		brief.Title = "蜂群协作"
	}

	// Read view.json (primary or narrator fallback) for headline/phase/attention count
	viewPath, _ := resolveSwarmViewPath(brainBase, swarmDir, rawMembersMap)
	if viewData, err := os.ReadFile(viewPath); err == nil && len(viewData) > 0 {
		var v SwarmView
		if err := json.Unmarshal(viewData, &v); err == nil {
			brief.Headline = v.Headline
			if brief.Headline == "" && v.Goal != nil {
				brief.Headline = v.Goal.Title
			}
			if v.Phase != nil {
				brief.Phase = v.Phase.Label
			}
			brief.AttentionCount = len(v.Attention)
		}
	}
	if brief.Headline == "" {
		if plan, _, _ := readSwarmPlan(swarmDir); plan != nil && plan.Goal != nil {
			if plan.Goal.Title != "" {
				brief.Headline = plan.Goal.Title
			} else {
				brief.Headline = plan.Goal.Line
			}
		}
	}

	// Read tail seq of board.jsonl via reverse seek without scanning the entire file.
	brief.LatestSeq = readBoardLatestSeqTail(filepath.Join(swarmDir, "board.jsonl"))

	if sig != "" {
		swarmBriefCacheMu.Lock()
		if len(swarmBriefCache) > 64 {
			swarmBriefCache = make(map[string]cachedSwarmBriefEntry)
		}
		swarmBriefCache[coordID] = cachedSwarmBriefEntry{sig: sig, brief: *brief}
		swarmBriefCacheMu.Unlock()
	}

	return brief
}

type memberTranscriptSummary struct {
	status       string
	activity     string
	activityKind string
	steps        int
}

func unquoteSwarmArg(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		s = strings.TrimSpace(s)
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			var inner string
			if json.Unmarshal([]byte(s), &inner) == nil {
				return inner
			}
			return s[1 : len(s)-1]
		}
		return s
	}
	return string(trimmed)
}

func oneLineSwarmLabel(s string, maxLen int) string {
	s = strings.ReplaceAll(s, "`", "")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.Join(strings.Fields(s), " ")
	if maxLen > 1 {
		return truncateGraphemeSafe(s, maxLen-1, "…")
	}
	return s
}

func describeSwarmToolCall(name string, args map[string]json.RawMessage) string {
	if name == "" {
		return ""
	}
	switch name {
	case "swarm_wait":
		return "Waiting for posts"
	case "read_board":
		return "Reading the board"
	case "post_message":
		return "Posting to the board"
	}
	if summary := unquoteSwarmArg(args["toolSummary"]); summary != "" {
		return oneLineSwarmLabel(summary, 96)
	}
	if action := unquoteSwarmArg(args["toolAction"]); action != "" {
		return oneLineSwarmLabel(action, 96)
	}
	p := unquoteSwarmArg(args["Path"])
	if p == "" {
		p = unquoteSwarmArg(args["AbsolutePath"])
	}
	if p == "" {
		p = unquoteSwarmArg(args["TargetFile"])
	}
	if p != "" {
		base := filepath.Base(strings.ReplaceAll(p, "\\", "/"))
		switch name {
		case "read_file":
			return "Read " + base
		case "write_file":
			return "Write " + base
		case "edit_file":
			return "Edit " + base
		}
	}
	if (name == "code_search" || name == "grep_search") && len(args["Query"]) > 0 {
		if q := unquoteSwarmArg(args["Query"]); q != "" {
			return oneLineSwarmLabel("Search "+q, 96)
		}
	}
	if name == "swarm" && len(args["action"]) > 0 {
		act := unquoteSwarmArg(args["action"])
		target := unquoteSwarmArg(args["name"])
		return oneLineSwarmLabel(strings.TrimSpace("swarm "+act+" "+target), 96)
	}
	return name
}

func extractThinkingHeading(thinking string) string {
	if thinking == "" {
		return ""
	}
	matches := thinkingHeadingRe.FindAllStringSubmatch(thinking, -1)
	if len(matches) == 0 {
		return ""
	}
	last := matches[len(matches)-1]
	if len(last) > 1 {
		return oneLineSwarmLabel(last[1], 96)
	}
	return ""
}

// readMemberTranscriptSummary inspects the tail of a member's transcript.jsonl
// to extract live runtime status ("working", "waiting", "error"), crisp tool/thinking
// activity (matching upstream swarm_board/main.mjs), and step count.
// Cached per (transcriptPath, mtime, size) so large 100+ member swarms only re-read active writers.
func readMemberTranscriptSummary(transcriptPath string) memberTranscriptSummary {
	fi, statErr := os.Stat(transcriptPath)
	if statErr != nil || fi.IsDir() {
		return memberTranscriptSummary{}
	}
	modTime := fi.ModTime().UnixNano()
	fileSize := fi.Size()

	swarmTranscriptCacheMu.RLock()
	if cached, ok := swarmTranscriptCache[transcriptPath]; ok && cached.modTime == modTime && cached.size == fileSize {
		sum := cached.summary
		swarmTranscriptCacheMu.RUnlock()
		return sum
	}
	swarmTranscriptCacheMu.RUnlock()

	sum, _ := swarmTranscriptFlights.do(transcriptPath, func() (memberTranscriptSummary, error) {
		curMod, curSize := modTime, fileSize
		if liveFi, sErr := os.Stat(transcriptPath); sErr == nil && !liveFi.IsDir() {
			curMod = liveFi.ModTime().UnixNano()
			curSize = liveFi.Size()
		}
		swarmTranscriptCacheMu.RLock()
		if cached, ok := swarmTranscriptCache[transcriptPath]; ok && cached.modTime == curMod && cached.size == curSize {
			s := cached.summary
			swarmTranscriptCacheMu.RUnlock()
			return s, nil
		}
		swarmTranscriptCacheMu.RUnlock()
		return readMemberTranscriptSummaryUncached(transcriptPath, curMod, curSize), nil
	})
	return sum
}

func readMemberTranscriptSummaryUncached(transcriptPath string, modTime, fileSize int64) memberTranscriptSummary {

	tFile, err := os.Open(transcriptPath)
	if err != nil {
		return memberTranscriptSummary{}
	}
	defer tFile.Close()

	const tailWindow = 256 * 1024
	discardFirstPartialLine := false
	if fileSize > tailWindow {
		if _, seekErr := tFile.Seek(fileSize-tailWindow, io.SeekStart); seekErr == nil {
			discardFirstPartialLine = true
		}
	}

	storeSummary := func(sum memberTranscriptSummary) memberTranscriptSummary {
		swarmTranscriptCacheMu.Lock()
		if len(swarmTranscriptCache) >= maxSwarmTranscriptCacheSize {
			evicted := 0
			for k := range swarmTranscriptCache {
				delete(swarmTranscriptCache, k)
				evicted++
				if evicted >= maxSwarmTranscriptCacheSize/2 {
					break
				}
			}
		}
		swarmTranscriptCache[transcriptPath] = cachedMemberTranscriptEntry{
			modTime: modTime,
			size:    fileSize,
			summary: sum,
		}
		swarmTranscriptCacheMu.Unlock()
		return sum
	}

	scanner := bufio.NewScanner(tFile)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	if discardFirstPartialLine {
		_ = scanner.Scan()
	}
	var lines [][]byte
	for scanner.Scan() {
		b := bytes.TrimSpace(scanner.Bytes())
		if len(b) > 0 {
			cp := make([]byte, len(b))
			copy(cp, b)
			lines = append(lines, cp)
		}
	}
	if len(lines) == 0 {
		return storeSummary(memberTranscriptSummary{})
	}

	type transcriptToolCall struct {
		Name string                     `json:"name"`
		Args map[string]json.RawMessage `json:"args"`
	}
	type transcriptStep struct {
		StepIndex int                  `json:"step_index"`
		Type      string               `json:"type"`
		Status    string               `json:"status"`
		Content   string               `json:"content"`
		Thinking  string               `json:"thinking"`
		Error     string               `json:"error"`
		ToolCalls []transcriptToolCall `json:"tool_calls"`
		// Legacy camelCase fallbacks
		ToolCall *struct {
			Name        string `json:"name"`
			ToolSummary string `json:"toolSummary"`
		} `json:"toolCall"`
		PlannerResponse *struct {
			Response string `json:"response"`
		} `json:"plannerResponse"`
		ErrorMessage *struct {
			Error struct {
				ShortError string `json:"shortError"`
			} `json:"error"`
		} `json:"errorMessage"`
	}

	// Lazily decode each tail JSONL line at most once across newest, turn-end, and activity passes.
	decoded := make([]*transcriptStep, len(lines))
	decodeFailed := make([]bool, len(lines))
	decodeLine := func(idx int) (*transcriptStep, bool) {
		if decoded[idx] != nil {
			return decoded[idx], true
		}
		if decodeFailed[idx] {
			return nil, false
		}
		var st transcriptStep
		if err := json.Unmarshal(lines[idx], &st); err != nil {
			decodeFailed[idx] = true
			return nil, false
		}
		decoded[idx] = &st
		return &st, true
	}

	newest, ok := decodeLine(len(lines) - 1)
	if !ok {
		return memberTranscriptSummary{}
	}
	steps := len(lines)
	if newest.StepIndex+1 > steps {
		steps = newest.StepIndex + 1
	}

	if newest.Status == "ERROR" || newest.Type == "ERROR_MESSAGE" || (newest.ErrorMessage != nil && newest.ErrorMessage.Error.ShortError != "") || isSwarmQuotaOrFatalErrorStep(newest.Status, newest.Type, newest.Error, newest.Content) {
		msg := strings.TrimSpace(newest.Content)
		if msg == "" && newest.Error != "" {
			msg = strings.TrimSpace(newest.Error)
		}
		if msg == "" && newest.ErrorMessage != nil {
			msg = newest.ErrorMessage.Error.ShortError
		}
		msg = truncateGraphemeSafe(msg, 120, "...")
		return storeSummary(memberTranscriptSummary{status: "error", activity: msg, steps: steps})
	}

	// 1. Determine whether the member's turn has ended (turnEnded in main.mjs).
	// Collect trailing GENERIC steps in reverse order with O(1) append (chronological index waitIdx maps to len-1-waitIdx).
	idle := false
	var trailingGenericRev []*transcriptStep
	for i := len(lines) - 1; i >= 0; i-- {
		st, ok := decodeLine(i)
		if !ok {
			break
		}
		if st.Type == "GENERIC" {
			trailingGenericRev = append(trailingGenericRev, st)
			continue
		}
		if st.Type == "PLANNER_RESPONSE" {
			if len(st.ToolCalls) == 0 && st.ToolCall == nil {
				idle = len(trailingGenericRev) == 0 && (st.Status == "DONE" || st.Status == "")
			} else {
				waitIdx := -1
				for idx, tc := range st.ToolCalls {
					if tc.Name == "swarm_wait" {
						waitIdx = idx
						break
					}
				}
				if waitIdx >= 0 {
					if len(trailingGenericRev) >= len(st.ToolCalls) && trailingGenericRev[len(trailingGenericRev)-1-waitIdx].Status == "DONE" {
						idle = true
					} else if len(trailingGenericRev) == 0 && len(st.ToolCalls) == 1 && st.Status == "DONE" {
						idle = true
					}
				}
			}
		}
		break
	}
	if !idle && newest.Type == "GENERIC" && newest.Status == "DONE" && strings.Contains(newest.Content, "Waiting for a message") {
		idle = true
	}

	// 2. Walk back to the newest planner step of the current turn for live activity.
	var activity, activityKind string
	for i := len(lines) - 1; i >= 0; i-- {
		st, ok := decodeLine(i)
		if !ok {
			continue
		}
		if st.Type == "USER_INPUT" {
			break
		}
		if st.ToolCall != nil {
			if st.ToolCall.ToolSummary != "" {
				activity = oneLineSwarmLabel(st.ToolCall.ToolSummary, 96)
			} else {
				activity = describeSwarmToolCall(st.ToolCall.Name, nil)
			}
			activityKind = "tool"
			break
		}
		if st.Type != "PLANNER_RESPONSE" {
			if st.PlannerResponse != nil && st.PlannerResponse.Response != "" && activity == "" {
				activity = "Replying…"
				activityKind = "thinking"
				break
			}
			continue
		}
		hasWait := false
		for _, tc := range st.ToolCalls {
			if tc.Name == "swarm_wait" {
				hasWait = true
				break
			}
		}
		if hasWait {
			break
		}
		for j := len(st.ToolCalls) - 1; j >= 0; j-- {
			if lbl := describeSwarmToolCall(st.ToolCalls[j].Name, st.ToolCalls[j].Args); lbl != "" {
				activity = lbl
				activityKind = "tool"
				break
			}
		}
		if activity != "" {
			break
		}
		if h := extractThinkingHeading(st.Thinking); h != "" {
			activity = h
			activityKind = "thinking"
			break
		}
	}

	status := "working"
	if idle {
		status = "waiting"
	}
	return storeSummary(memberTranscriptSummary{
		status:       status,
		activity:     activity,
		activityKind: activityKind,
		steps:        steps,
	})
}

func readMemberTranscriptActivity(transcriptPath string) (statusOverride string, lastActivity string) {
	sum := readMemberTranscriptSummary(transcriptPath)
	return sum.status, sum.activity
}

func readSwarmBoardWindow(boardPath string, boardMod, boardSize int64, afterSeq, beforeSeq, limit int) (
	messages []SwarmBoardMessage,
	latestSeq int,
	totalMessages int,
	hasMoreBefore bool,
	postCounts map[string]int,
	lastPostSeqs map[string]int,
) {
	postCounts = make(map[string]int)
	lastPostSeqs = make(map[string]int)
	messages = make([]SwarmBoardMessage, 0)
	if boardSize <= 0 {
		return messages, 0, 0, false, postCounts, lastPostSeqs
	}

	swarmBoardCacheMu.RLock()
	entry := swarmBoardCache[boardPath]
	swarmBoardCacheMu.RUnlock()

	needsRefresh := func(e *cachedSwarmBoardEntry) bool {
		if e == nil {
			return true
		}
		// Cache is already strictly fresher than the caller's stat and fully parsed.
		if e.modTime > boardMod && e.offset == e.size {
			return false
		}
		return e.offset != boardSize || e.modTime != boardMod
	}

	if needsRefresh(entry) {
		for attempt := 0; attempt < 2 && needsRefresh(entry); attempt++ {
			refreshed, _ := swarmBoardFlights.do(boardPath, func() (*cachedSwarmBoardEntry, error) {
				swarmBoardCacheMu.RLock()
				prev := swarmBoardCache[boardPath]
				swarmBoardCacheMu.RUnlock()

				// Stat live file so coalesced callers pick up the latest appended bytes in one read.
				curMod, curSize := boardMod, boardSize
				if fi, sErr := os.Stat(boardPath); sErr == nil && !fi.IsDir() {
					curMod = fi.ModTime().UnixNano()
					curSize = fi.Size()
				}
				if prev != nil && prev.offset == curSize && prev.modTime == curMod {
					return prev, nil
				}

				next := &cachedSwarmBoardEntry{
					postCounts:   make(map[string]int),
					lastPostSeqs: make(map[string]int),
				}
				if prev != nil && curSize >= prev.offset && !(curSize == prev.size && curMod != prev.modTime) {
					next.modTime = prev.modTime
					next.size = prev.size
					next.offset = prev.offset
					next.totalMessages = prev.totalMessages
					next.latestSeq = prev.latestSeq
					next.truncatedHead = prev.truncatedHead
					for k, v := range prev.postCounts {
						next.postCounts[k] = v
					}
					for k, v := range prev.lastPostSeqs {
						next.lastPostSeqs[k] = v
					}
					next.messages = make([]SwarmBoardMessage, len(prev.messages))
					copy(next.messages, prev.messages)
				}

				if next.offset < curSize || next.modTime != curMod {
					if boardFile, err := os.Open(boardPath); err == nil {
						startOffset := next.offset
						if startOffset > 0 {
							if _, sErr := boardFile.Seek(startOffset, io.SeekStart); sErr != nil {
								startOffset = 0
								next.offset = 0
								next.totalMessages = 0
								next.latestSeq = 0
								next.postCounts = make(map[string]int)
								next.lastPostSeqs = make(map[string]int)
								next.messages = nil
								next.truncatedHead = false
								_, _ = boardFile.Seek(0, io.SeekStart)
							}
						}
						reader := bufio.NewReaderSize(boardFile, 64*1024)
						consumed := startOffset
						for {
							lineBytes, rErr := reader.ReadBytes('\n')
							if len(lineBytes) > 0 {
								// Only advance offset past complete lines (or clean EOF JSON) so partial writes are retried cleanly.
								trimmed := bytes.TrimSpace(lineBytes)
								if len(trimmed) > 0 {
									var msg SwarmBoardMessage
									if uErr := json.Unmarshal(trimmed, &msg); uErr == nil {
										consumed += int64(len(lineBytes))
										next.totalMessages++
										if msg.Seq > next.latestSeq {
											next.latestSeq = msg.Seq
										}
										if msg.Agent != "" && !strings.HasPrefix(msg.Text, "[channel]") {
											next.postCounts[msg.Agent]++
											if msg.Seq > next.lastPostSeqs[msg.Agent] {
												next.lastPostSeqs[msg.Agent] = msg.Seq
											}
										}
										next.messages = append(next.messages, msg)
									} else if rErr == nil {
										consumed += int64(len(lineBytes))
									}
								} else if rErr == nil {
									consumed += int64(len(lineBytes))
								}
							}
							if rErr != nil {
								break
							}
						}
						_ = boardFile.Close()
						if len(next.messages) > maxCachedBoardMessages {
							drop := len(next.messages) - maxCachedBoardMessages
							next.messages = append([]SwarmBoardMessage(nil), next.messages[drop:]...)
							next.truncatedHead = true
						}
						next.offset = consumed
						next.size = curSize
						next.modTime = curMod
					}
				}

				swarmBoardCacheMu.Lock()
				if len(swarmBoardCache) >= maxSwarmBoardCacheEntries {
					swarmBoardCache = make(map[string]*cachedSwarmBoardEntry)
				}
				swarmBoardCache[boardPath] = next
				swarmBoardCacheMu.Unlock()
				return next, nil
			})
			if refreshed != nil {
				entry = refreshed
			}
		}
	}

	if entry == nil {
		return messages, 0, 0, false, postCounts, lastPostSeqs
	}

	// Published *cachedSwarmBoardEntry snapshots are immutable; safe to read without holding swarmBoardCacheMu.
	latestSeq = entry.latestSeq
	totalMessages = entry.totalMessages
	for k, v := range entry.postCounts {
		postCounts[k] = v
	}
	for k, v := range entry.lastPostSeqs {
		lastPostSeqs[k] = v
	}
	needDiskFallback := entry.truncatedHead && (beforeSeq > 0 || (afterSeq > 0 && len(entry.messages) > 0 && afterSeq < entry.messages[0].Seq))
	cachedCopy := entry.messages
	truncatedHead := entry.truncatedHead

	if needDiskFallback {
		if boardFile, err := os.Open(boardPath); err == nil {
			defer boardFile.Close()
			scanner := bufio.NewScanner(boardFile)
			scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
			if beforeSeq > 0 && limit > 0 {
				// Keep only the last `limit` matching messages in a fixed-size ring buffer
				// instead of buffering the entire multi-thousand-line board.jsonl in memory.
				ring := make([]SwarmBoardMessage, limit)
				matched := 0
				for scanner.Scan() {
					line := bytes.TrimSpace(scanner.Bytes())
					if len(line) == 0 {
						continue
					}
					var msg SwarmBoardMessage
					if json.Unmarshal(line, &msg) == nil && msg.Seq < beforeSeq {
						ring[matched%limit] = msg
						matched++
					}
				}
				if matched > limit {
					hasMoreBefore = true
					start := matched % limit
					messages = make([]SwarmBoardMessage, 0, limit)
					messages = append(messages, ring[start:]...)
					messages = append(messages, ring[:start]...)
				} else if matched > 0 {
					messages = ring[:matched]
				}
			} else {
				for scanner.Scan() {
					line := bytes.TrimSpace(scanner.Bytes())
					if len(line) == 0 {
						continue
					}
					var msg SwarmBoardMessage
					if json.Unmarshal(line, &msg) == nil {
						if beforeSeq > 0 {
							if msg.Seq < beforeSeq {
								messages = append(messages, msg)
							}
						} else if msg.Seq > afterSeq {
							messages = append(messages, msg)
							if limit > 0 && len(messages) >= limit {
								break
							}
						}
					}
				}
			}
		}
	} else {
		for _, msg := range cachedCopy {
			if beforeSeq > 0 {
				if msg.Seq < beforeSeq {
					messages = append(messages, msg)
				}
			} else if msg.Seq > afterSeq {
				messages = append(messages, msg)
			}
		}
		if truncatedHead && beforeSeq == 0 && afterSeq == 0 {
			hasMoreBefore = true
		}
	}

	if limit > 0 && len(messages) > limit {
		if beforeSeq > 0 || afterSeq == 0 {
			messages = messages[len(messages)-limit:]
			hasMoreBefore = true
		} else {
			messages = messages[:limit]
		}
	}
	return messages, latestSeq, totalMessages, hasMoreBefore, postCounts, lastPostSeqs
}

// GetSwarmSnapshot returns full details of the swarm, checking ETag.
func GetSwarmSnapshot(cascadeID string, afterSeq int, clientETag string) (*SwarmSnapshot, bool, error) {
	return GetSwarmSnapshotPaged(cascadeID, afterSeq, 0, 0, clientETag)
}

// GetSwarmSnapshotPaged returns swarm state with optional tail-window pagination (limit),
// backward paging (beforeSeq), or forward incremental polling (afterSeq), plus ETag short-circuit.
func GetSwarmSnapshotPaged(cascadeID string, afterSeq, beforeSeq, limit int, clientETag string) (*SwarmSnapshot, bool, error) {
	return GetSwarmSnapshotPagedWithETagSuffix(cascadeID, afterSeq, beforeSeq, limit, clientETag, "")
}

// isSwarmQuotaOrFatalErrorStep detects quota-exhausted, rate-limit, or fatal error payloads
// recorded in a swarm member's trailing transcript step even when its status is not "ERROR".
func isSwarmQuotaOrFatalErrorStep(stepStatus, stepType, errField, content string) bool {
	if strings.TrimSpace(errField) != "" {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(stepStatus), "FAILED") || strings.EqualFold(strings.TrimSpace(stepStatus), "CANCELED") || strings.EqualFold(strings.TrimSpace(stepStatus), "CANCELLED") {
		return true
	}
	if stepType != "GENERIC" && stepType != "SYSTEM_MESSAGE" && stepType != "" {
		return false
	}
	lower := strings.ToLower(strings.TrimSpace(content))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, "quota exhausted") ||
		strings.Contains(lower, "out of quota") ||
		strings.Contains(lower, "resource_exhausted") ||
		strings.Contains(lower, "model quota limit") ||
		strings.Contains(lower, "usage limit reached") ||
		strings.Contains(lower, "rate limit exceeded")
}

// reconcileSwarmMemberStatus aligns a swarm member's display status with both its transcript tail
// and live upstream trajectory run status (Antigravity 2.41 parity: failed, stuck, or quota-exhausted
// workers must never continue appearing as "working" or inflate workingCount).
func reconcileSwarmMemberStatus(rm rawSwarmMemberEntry, trSum memberTranscriptSummary, hasUpstream bool, rawStatus string) (string, string) {
	if rm.Killed {
		return "killed", trSum.activity
	}
	if trSum.status == "error" {
		return "error", trSum.activity
	}
	if hasUpstream {
		up := strings.ToUpper(strings.TrimSpace(rawStatus))
		switch up {
		case "CASCADE_RUN_STATUS_ERROR", "CASCADE_RUN_STATUS_FAILED":
			act := trSum.activity
			if act == "" {
				act = "Execution failed"
			}
			return "error", act
		case "CASCADE_RUN_STATUS_RUNNING":
			if trSum.status == "waiting" {
				return "waiting", trSum.activity
			}
			return "working", trSum.activity
		case "CASCADE_RUN_STATUS_IDLE", "CASCADE_RUN_STATUS_CANCELED", "CASCADE_RUN_STATUS_CANCELLED", "CASCADE_RUN_STATUS_STOPPED":
			if trSum.status == "waiting" {
				return "waiting", trSum.activity
			}
			if trSum.status == "working" {
				act := trSum.activity
				if act == "" {
					act = "Stopped mid-turn"
				}
				return "stuck", act
			}
			if strings.EqualFold(strings.TrimSpace(rm.WakeMode), "waiting") || strings.TrimSpace(string(rm.WaitSince)) != "" {
				return "waiting", trSum.activity
			}
			if up == "CASCADE_RUN_STATUS_CANCELED" || up == "CASCADE_RUN_STATUS_CANCELLED" || up == "CASCADE_RUN_STATUS_STOPPED" {
				return "stuck", trSum.activity
			}
			return "waiting", trSum.activity
		}
	}
	if trSum.status != "" {
		return trSum.status, trSum.activity
	}
	if strings.EqualFold(strings.TrimSpace(rm.WakeMode), "waiting") {
		return "waiting", trSum.activity
	}
	return "working", trSum.activity
}

// GetSwarmSnapshotPagedWithETagSuffix behaves like GetSwarmSnapshotPaged while incorporating an
// optional caller-supplied ETag suffix (e.g. translation preference & cache version) before 304 matching.
func GetSwarmSnapshotPagedWithETagSuffix(cascadeID string, afterSeq, beforeSeq, limit int, clientETag, etagSuffix string) (*SwarmSnapshot, bool, error) {
	return GetSwarmSnapshotPagedWithUpstream(cascadeID, afterSeq, beforeSeq, limit, clientETag, etagSuffix, nil)
}

// GetSwarmSnapshotPagedWithUpstream behaves like GetSwarmSnapshotPagedWithETagSuffix and additionally
// reconciles each member's live status against upstream GetAllCascadeTrajectories run states.
func GetSwarmSnapshotPagedWithUpstream(cascadeID string, afterSeq, beforeSeq, limit int, clientETag, etagSuffix string, rawMemberStatuses map[string]string) (*SwarmSnapshot, bool, error) {
	swarmDir, coordID := resolveSwarmDir(cascadeID)
	if swarmDir == "" {
		return nil, false, os.ErrNotExist
	}

	membersPath := filepath.Join(swarmDir, "members.json")
	boardPath := filepath.Join(swarmDir, "board.jsonl")

	fiMembers, err := os.Stat(membersPath)
	if err != nil {
		return nil, false, err
	}
	var boardMod int64
	var boardSize int64
	if fi, err := os.Stat(boardPath); err == nil {
		boardMod = fi.ModTime().UnixNano()
		boardSize = fi.Size()
	}

	brainBase := swarmBrainBaseFromSwarmDir(swarmDir)
	cacheKey := brainBase + "\x00" + coordID
	swarmTitle, rawMembersMap, err := loadCachedSwarmMembersWithTitle(cacheKey, membersPath, fiMembers)
	if err != nil {
		return nil, false, err
	}

	viewPath, viewMod := resolveSwarmViewPath(brainBase, swarmDir, rawMembersMap)
	var planMod, planSize int64
	if fiPlan, pErr := os.Stat(filepath.Join(swarmDir, "plan.json")); pErr == nil && !fiPlan.IsDir() {
		planMod = fiPlan.ModTime().UnixNano()
		planSize = fiPlan.Size()
	}
	tDigest := computeMembersTranscriptDigest(brainBase, rawMembersMap)

	var upDigest uint64
	if len(rawMemberStatuses) > 0 {
		h := newFNV64()
		names := make([]string, 0, len(rawMembersMap))
		for name := range rawMembersMap {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			cid := rawMembersMap[name].ConversationID
			if st, ok := rawMemberStatuses[cid]; ok && st != "" {
				h.str(name)
				h.str(st)
			}
		}
		upDigest = uint64(h)
	}

	currentETag := fmt.Sprintf(`"%d-%d-%d-%d-%d-%d-%d-%x-%x-%d-%d-%d%s"`,
		fiMembers.ModTime().UnixNano(), fiMembers.Size(), boardMod, boardSize,
		viewMod, planMod, planSize, tDigest, upDigest, afterSeq, beforeSeq, limit, etagSuffix)
	if clientETag != "" && ifNoneMatchMatches(clientETag, currentETag) {
		return nil, true, nil
	}

	plan, _, _ := readSwarmPlan(swarmDir)

	// Read board.jsonl incrementally via cached byte offset so long-running swarms
	// do not re-parse tens of megabytes of JSONL on every poll tick.
	messages, latestSeq, totalMessages, hasMoreBefore, postCounts, lastPostSeqs := readSwarmBoardWindow(boardPath, boardMod, boardSize, afterSeq, beforeSeq, limit)
	for i := range messages {
		found := mentionRegex.FindAllStringSubmatch(messages[i].Text, -1)
		mentions := make([]string, 0, len(found))
		for _, m := range found {
			if len(m) > 1 {
				mentions = append(mentions, m[1])
			}
		}
		messages[i].Mentions = mentions
	}
	oldestSeq := 0
	if len(messages) > 0 {
		oldestSeq = messages[0].Seq
	}

	members := make([]SwarmMemberInfo, 0, len(rawMembersMap))
	workingCount := 0
	for name, rm := range rawMembersMap {
		var trSum memberTranscriptSummary
		if !rm.Killed && rm.ConversationID != "" && cascadeIDRe.MatchString(rm.ConversationID) {
			tPath := filepath.Join(brainBase, rm.ConversationID, ".system_generated", "logs", "transcript.jsonl")
			trSum = readMemberTranscriptSummary(tPath)
		}
		rawSt, hasUpstream := rawMemberStatuses[rm.ConversationID]
		status, activity := reconcileSwarmMemberStatus(rm, trSum, hasUpstream && rawSt != "", rawSt)
		if status == "working" {
			workingCount++
		}

		unread := latestSeq - rm.LastReadSeq
		if unread < 0 {
			unread = 0
		}

		memberModel := strings.TrimSpace(rm.Model)
		if rm.ConversationID != "" && cascadeIDRe.MatchString(rm.ConversationID) {
			actual := strings.TrimSpace(resolveSubagentRuntimeModel(rm.ConversationID))
			if actual == "" {
				actual = peekSubagentLiveModel(rm.ConversationID)
			}
			if actual != "" {
				memberModel = actual
			}
		}

		members = append(members, SwarmMemberInfo{
			Name:           name,
			ConversationID: rm.ConversationID,
			Model:          memberModel,
			Role:           rm.Role,
			WakeMode:       rm.WakeMode,
			WaitSince:      string(rm.WaitSince),
			LastReadSeq:    rm.LastReadSeq,
			LastNudgedSeq:  rm.LastNudgedSeq,
			Killed:         rm.Killed,
			Status:         status,
			LastActivity:   activity,
			ActivityKind:   trSum.activityKind,
			Steps:          trSum.steps,
			Posts:          postCounts[name],
			LastPostSeq:    lastPostSeqs[name],
			Workspace:      strings.TrimSpace(rm.Workspace),
			WorkspaceMode:  strings.TrimSpace(rm.WorkspaceMode),
			RoleWorker:     isSwarmRoleWorker(name, rm.Role),
			UnreadCount:    unread,
			IsCurrent:      rm.ConversationID == cascadeID,
		})
	}
	sort.Slice(members, func(i, j int) bool {
		if members[i].Role != members[j].Role {
			if members[i].Role == "coordinator" {
				return true
			}
			if members[j].Role == "coordinator" {
				return false
			}
		}
		return members[i].Name < members[j].Name
	})

	var view *SwarmView
	if viewData, err := os.ReadFile(viewPath); err == nil && len(viewData) > 0 {
		var v SwarmView
		if err := json.Unmarshal(viewData, &v); err == nil {
			view = &v
		}
	}

	title := swarmTitle
	if title == "" {
		title = "蜂群协作"
	}

	brief := SwarmBrief{
		Active:        true,
		CoordinatorID: coordID,
		Title:         title,
		WorkingCount:  workingCount,
		TotalMembers:  len(members),
		LatestSeq:     latestSeq,
	}
	if view != nil {
		brief.Headline = view.Headline
		if brief.Headline == "" && view.Goal != nil {
			brief.Headline = view.Goal.Title
		}
		if view.Phase != nil {
			brief.Phase = view.Phase.Label
		}
		brief.AttentionCount = len(view.Attention)
	}
	if brief.Headline == "" && plan != nil && plan.Goal != nil {
		if plan.Goal.Title != "" {
			brief.Headline = plan.Goal.Title
		} else {
			brief.Headline = plan.Goal.Line
		}
	}

	snap := &SwarmSnapshot{
		CascadeID:     cascadeID,
		CoordinatorID: coordID,
		Title:         title,
		ETag:          currentETag,
		Brief:         brief,
		Members:       members,
		Messages:      messages,
		TotalMessages: totalMessages,
		HasMoreBefore: hasMoreBefore,
		OldestSeq:     oldestSeq,
		View:          view,
		Plan:          plan,
	}

	return snap, false, nil
}

// HandleGetSwarm serves GET /gateway/swarm.
func (p *Proxy) HandleGetSwarm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	cascadeID := r.URL.Query().Get("cascadeId")
	if cascadeID == "" {
		cascadeID = r.URL.Query().Get("cascade_id")
	}
	if cascadeID == "" {
		writeJSONError(w, "missing cascadeId", http.StatusBadRequest)
		return
	}
	if !cascadeIDRe.MatchString(cascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}

	afterSeq := 0
	if s := r.URL.Query().Get("afterSeq"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			afterSeq = n
		}
	} else if s := r.URL.Query().Get("after_seq"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			afterSeq = n
		}
	}
	beforeSeq := 0
	if s := r.URL.Query().Get("beforeSeq"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			beforeSeq = n
		}
	} else if s := r.URL.Query().Get("before_seq"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			beforeSeq = n
		}
	}
	limit := 0
	if s := r.URL.Query().Get("limit"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			if n > 500 {
				n = 500
			}
			limit = n
		}
	} else if afterSeq == 0 && beforeSeq == 0 {
		limit = defaultSwarmSnapshotMsgLimit
	}
	clientETag := r.Header.Get("If-None-Match")
	reqLangHint := extractRequestLangHint(r)
	swarmDir, preCoordID := resolveSwarmDir(cascadeID)
	preSuffix := p.swarmTranslateETagSuffix(preCoordID, reqLangHint)

	var rawMemberStatuses map[string]string
	if swarmDir != "" {
		if memberIDs := readSwarmMemberConversationIDs(swarmDir); len(memberIDs) > 0 {
			if live := p.liveSummaries(memberIDs); len(live) > 0 {
				rawMemberStatuses = make(map[string]string, len(live))
				for id, info := range live {
					if info.Status != "" {
						rawMemberStatuses[id] = info.Status
					}
				}
			}
		}
	}

	snap, notModified, err := GetSwarmSnapshotPagedWithUpstream(cascadeID, afterSeq, beforeSeq, limit, clientETag, preSuffix, rawMemberStatuses)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSONError(w, "no active swarm found for this conversation", http.StatusNotFound)
			return
		}
		writeJSONError(w, err.Error(), http.StatusInternalServerError)
		return
	}

	if notModified {
		w.WriteHeader(http.StatusNotModified)
		return
	}

	if snap != nil {
		rpcBudget := maxSubagentLiveModelRPCProbes
		for i := range snap.Members {
			m := &snap.Members[i]
			if m.Killed || m.ConversationID == "" || !cascadeIDRe.MatchString(m.ConversationID) {
				continue
			}
			curLower := strings.ToLower(strings.TrimSpace(m.Model))
			if curLower == "" || curLower == "inherit" || curLower == "default" {
				if actual := p.resolveSubagentRuntimeModelLive(m.ConversationID, m.Status == "working", true, &rpcBudget); actual != "" {
					m.Model = actual
				}
			}
		}
	}

	waitCap := swarmTranslateInitialWait
	if afterSeq > 0 || beforeSeq > 0 {
		waitCap = swarmTranslatePollWait
	}
	if snap != nil {
		uiLang := resolveRequestUILang(r)
		if snap.Title == "蜂群协作" {
			snap.Title = LocalizeAPITextForLang(uiLang, snap.Title)
		}
		if snap.Brief.Title == "蜂群协作" {
			snap.Brief.Title = LocalizeAPITextForLang(uiLang, snap.Brief.Title)
		}
	}
	p.ApplySwarmSnapshotTranslation(r.Context(), snap, reqLangHint, waitCap)
	if postSuffix := p.swarmTranslateETagSuffix(snap.CoordinatorID, reqLangHint); postSuffix != preSuffix && strings.HasSuffix(snap.ETag, preSuffix+`"`) {
		snap.ETag = strings.TrimSuffix(snap.ETag, preSuffix+`"`) + postSuffix + `"`
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("ETag", snap.ETag)
	_ = json.NewEncoder(w).Encode(snap)
}

// HandleSwarmFeedback serves POST /gateway/swarm/feedback.
func (p *Proxy) HandleSwarmFeedback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID     string `json:"cascadeId"`
		CascadeIDAlt  string `json:"cascade_id"`
		CoordinatorID string `json:"coordinatorId"`
		Feedback      string `json:"feedback"`
		Content       string `json:"content"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.CascadeID == "" {
		req.CascadeID = req.CascadeIDAlt
	}
	if req.CascadeID != "" && !cascadeIDRe.MatchString(req.CascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}
	if req.CoordinatorID != "" && !cascadeIDRe.MatchString(req.CoordinatorID) {
		writeJSONError(w, "invalid coordinatorId", http.StatusBadRequest)
		return
	}
	feedback := strings.TrimSpace(req.Feedback)
	if feedback == "" {
		feedback = strings.TrimSpace(req.Content)
	}
	if feedback == "" {
		writeJSONError(w, "feedback text cannot be empty", http.StatusBadRequest)
		return
	}

	targetConv := req.CoordinatorID
	if targetConv == "" {
		_, coord := resolveSwarmDir(req.CascadeID)
		targetConv = coord
	}
	if targetConv == "" {
		targetConv = req.CascadeID
	}
	if !cascadeIDRe.MatchString(targetConv) {
		writeJSONError(w, "invalid target conversation", http.StatusBadRequest)
		return
	}

	msg := fmt.Sprintf("@narrator user feedback: %s", feedback)
	if err := p.sendCascadeTextMessage(r.Context(), targetConv, msg); err != nil {
		slog.Warn("[Swarm] Failed to send feedback to coordinator", "conv", targetConv, "err", err)
		writeJSONError(w, "failed to dispatch feedback: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "dispatchedTo": targetConv})
}

// HandleSwarmNudge serves POST /gateway/swarm/nudge.
func (p *Proxy) HandleSwarmNudge(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"Method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		CascadeID     string `json:"cascadeId"`
		CascadeIDAlt  string `json:"cascade_id"`
		CoordinatorID string `json:"coordinatorId"`
		WorkerName    string `json:"workerName"`
		Member        string `json:"member"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
		writeJSONError(w, "invalid request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if req.CascadeID == "" {
		req.CascadeID = req.CascadeIDAlt
	}
	if req.CascadeID != "" && !cascadeIDRe.MatchString(req.CascadeID) {
		writeJSONError(w, "invalid cascadeId", http.StatusBadRequest)
		return
	}
	if req.CoordinatorID != "" && !cascadeIDRe.MatchString(req.CoordinatorID) {
		writeJSONError(w, "invalid coordinatorId", http.StatusBadRequest)
		return
	}
	worker := strings.TrimSpace(req.WorkerName)
	if worker == "" {
		worker = strings.TrimSpace(req.Member)
	}
	if worker == "" {
		writeJSONError(w, "workerName cannot be empty", http.StatusBadRequest)
		return
	}
	if !swarmWorkerNameRe.MatchString(worker) {
		writeJSONError(w, "invalid workerName", http.StatusBadRequest)
		return
	}

	targetConv := req.CoordinatorID
	if targetConv == "" {
		_, coord := resolveSwarmDir(req.CascadeID)
		targetConv = coord
	}
	if targetConv == "" {
		targetConv = req.CascadeID
	}
	if !cascadeIDRe.MatchString(targetConv) {
		writeJSONError(w, "invalid target conversation", http.StatusBadRequest)
		return
	}

	msg := LocalizeAPITextForLang(resolveRequestUILang(r), fmt.Sprintf("@%s 请汇报当前进展与卡点", worker))
	if err := p.sendCascadeTextMessage(r.Context(), targetConv, msg); err != nil {
		slog.Warn("[Swarm] Failed to send nudge to worker", "worker", worker, "conv", targetConv, "err", err)
		writeJSONError(w, "failed to dispatch nudge: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"status": "ok", "worker": worker, "dispatchedTo": targetConv})
}

// sendCascadeTextMessage sends a single text prompt to the upstream language_server for a cascade.
func (p *Proxy) sendCascadeTextMessage(ctx context.Context, cascadeID, text string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	port, token := p.ActiveUpstream()
	if p.insp != nil {
		if cur := p.insp.Current(); cur != nil && cur.IsHealthy && cur.Port > 0 {
			port = cur.Port
			token = cur.CSRFToken
		}
	}
	if port <= 0 {
		return fmt.Errorf("upstream language_server unavailable")
	}

	msgPayload := map[string]interface{}{
		"cascadeId": cascadeID,
		"items": []map[string]interface{}{
			{"text": text},
		},
	}
	msgBytes, err := json.Marshal(msgPayload)
	if err != nil {
		return err
	}

	msgURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage")
	msgReq, err := http.NewRequestWithContext(ctx, http.MethodPost, msgURL, strings.NewReader(string(msgBytes)))
	if err != nil {
		return err
	}
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		msgReq.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.mediumClient.Do(msgReq)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	drainResponseBody(resp.Body)
	if resp.StatusCode >= 400 {
		return fmt.Errorf("upstream returned status %d", resp.StatusCode)
	}

	ClearTrajectoryCache(cascadeID)
	p.notifyStreamTouch(cascadeID)
	return nil
}
