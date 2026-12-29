package proxy

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	trajDirtyClean     = -2
	trajDirtyFullFetch = -1
)

type trajectoryCacheEntry struct {
	fetchedAt          time.Time
	lastFullFetchedAt  time.Time
	watcherSpeculative bool
	lastAccessUnixNano atomic.Int64
	port               int
	data               *upstreamTrajectoryResp
	rawJSON            []byte
	parsedSig          string
	parsed             *TrajectoryDetails
	dirtyFromIdx       int
	dirtySeq           uint64
	expectedTotalSteps int
	liveStatus         string
	stepHashes         []uint64
	stepLightHashes    []uint64
	parseCache         *stepParseCache
	estimatedBytes     int64
}

func (e *trajectoryCacheEntry) touch(now time.Time) {
	if e == nil {
		return
	}
	if now.IsZero() {
		now = time.Now()
	}
	e.lastAccessUnixNano.Store(now.UnixNano())
}

func (e *trajectoryCacheEntry) lastAccess() time.Time {
	if e == nil {
		return time.Time{}
	}
	if ns := e.lastAccessUnixNano.Load(); ns > 0 {
		return time.Unix(0, ns)
	}
	return e.fetchedAt
}

const maxTrajCacheSize = 50 // Maximum number of cached trajectory entries to prevent unbounded memory growth

var (
	// maxTrajCacheBytes caps total estimated heap retained across all trajectoryCacheEntry values.
	// Cold entries are evicted by LRU (non-running first) while always preserving the newest entry.
	maxTrajCacheBytes int64 = 48 * 1024 * 1024

	// maxTrajRawJSONTotalBytes caps verbatim desktop RPC replay buffers across the entire trajCache.
	maxTrajRawJSONTotalBytes int64 = 8 * 1024 * 1024

	// trajRawJSONIdleTTL bounds how long verbatim rawJSON stays pinned after fetch.
	// Desktop GetCascadeTrajectory RPC maxAge is at most 15s for idle sessions, so older rawJSON
	// can never be served again.
	trajRawJSONIdleTTL = 20 * time.Second

	// trajCacheSoftTrimTTL drops incremental parseCache checkpoints from untouched non-running entries.
	trajCacheSoftTrimTTL = 90 * time.Second

	// trajCacheIdleEvictTTL evicts untouched non-running entries completely (lightweight list signals
	// remain persisted in SummaryEnrichmentStore and cascadeTitles).
	trajCacheIdleEvictTTL = 5 * time.Minute
)

// metadataCacheEntry caches the result of reading a .metadata.json file.
type metadataCacheEntry struct {
	hasMeta         bool
	meta            ArtifactMetadata
	requestFeedback bool
	fetchedAt       time.Time
}

// annotationFieldsCacheEntry caches all parsed fields from a single .pbtxt annotation file read
// so title, archived, pinned, starred, permission_preset, and read-state share one parse and one cache lookup.
type annotationFieldsCacheEntry struct {
	title               string
	hasArchived         bool
	archived            bool
	hasPinned           bool
	pinned              bool
	hasStarred          bool
	starred             bool
	permissionPreset    string
	hasLastUserViewTime bool
	lastUserViewTime    time.Time
	hasMarkedAsUnread   bool
	markedAsUnread      bool
	projectID           string
	fetchedAt           time.Time
}

// annotationDirIndexEntry caches the set of existing .pbtxt filenames in an annotations/ directory
// so non-existent annotation files cost 0 per-conversation disk syscalls.
type annotationDirIndexEntry struct {
	files     map[string]struct{}
	fetchedAt time.Time
}

const (
	maxMetadataMapSize     = 256
	maxAnnotationCacheSize = 4096
	// Annotation sidecars (.pbtxt) only change on explicit rename/archive/star/permission writes,
	// all of which call invalidateAnnotationCache; 60s TTL avoids re-reading thousands of .pbtxt files every 5s.
	annotationCacheTTL    = 60 * time.Second
	annotationDirIndexTTL = 15 * time.Second
)

// TrajectoryCache encapsulates all mutable trajectory-related state with proper synchronization.
// It replaces scattered package-level vars, enabling clean lifecycle management and testability.
type TrajectoryCache struct {
	trajCache   map[string]*trajectoryCacheEntry
	trajCacheMu sync.RWMutex
	// genByID tracks per-cascade invalidation generations (under trajCacheMu) so ClearTrajectoryCache(A)
	// prevents pre-invalidation fetches of A from repopulating trajCache without dropping concurrent fetches of B.
	genByID map[string]uint64
	// mutatedUntil tracks per-cascade short fast-poll windows (under trajCacheMu) after mutations
	// like SendUserCascadeMessage / RevertToCascadeStep / CancelCascadeInvocation so idle 15s/60s caches
	// and 2s idle stream tickers do not pin pre-commit snapshots.
	mutatedUntil map[string]time.Time

	cascadeTitles        map[string]string
	cascadeTitleFallback map[string]bool
	cascadeScheduled     map[string]bool
	cascadeTitlesMu      sync.RWMutex
	lastTitlesFetchTime  time.Time

	lastKnownConfig   json.RawMessage
	lastKnownConfigMu sync.RWMutex

	cascadeConfigs   map[string]json.RawMessage
	cascadeConfigsMu sync.RWMutex

	cascadeModels            map[string]cascadeModelSelection
	cascadePlanExecute       map[string]bool
	cascadePlanExecuteSynced map[string]bool
	cascadeModelsMu          sync.RWMutex

	loadedCascades   map[string]bool
	loadedCascadesMu sync.RWMutex
	lastSyncedPort   int
	lastSyncedToken  string
	syncGen          uint64
	syncingPort      int
	syncingToken     string
	syncingDone      chan struct{}

	deletedCascades   map[string]time.Time
	externallyEvicted map[string]time.Time
	deletedCascadesMu sync.RWMutex

	// metadataCache caches .metadata.json requestFeedback results (TTL: 10s) to avoid
	// repeated os.ReadFile calls during the 250ms WebSocket stream polling loop.
	metadataCache   map[string]*metadataCacheEntry
	metadataCacheMu sync.RWMutex

	// annotationFieldsCache caches all parsed .pbtxt annotation fields (TTL: 5s, cap: 4096)
	// and annotationDirIndex caches existing .pbtxt filenames per annotations/ dir (TTL: 15s)
	// to eliminate repeated hot-path disk I/O across 500+ conversations.
	annotationFieldsCache   map[string]*annotationFieldsCacheEntry
	annotationDirIndex      map[string]*annotationDirIndexEntry
	annotationDirFlights    flightGroup[map[string]struct{}]
	annotationFieldsCacheMu sync.RWMutex
}

// NewTrajectoryCache creates a new TrajectoryCache with initialized maps.
func NewTrajectoryCache() *TrajectoryCache {
	return &TrajectoryCache{
		trajCache:             make(map[string]*trajectoryCacheEntry),
		genByID:               make(map[string]uint64),
		mutatedUntil:          make(map[string]time.Time),
		cascadeTitles:         make(map[string]string),
		cascadeTitleFallback:  make(map[string]bool),
		cascadeScheduled:      make(map[string]bool),
		cascadeConfigs:        make(map[string]json.RawMessage),
		cascadeModels:         make(map[string]cascadeModelSelection),
		loadedCascades:        make(map[string]bool),
		deletedCascades:       make(map[string]time.Time),
		externallyEvicted:     make(map[string]time.Time),
		metadataCache:         make(map[string]*metadataCacheEntry),
		annotationFieldsCache: make(map[string]*annotationFieldsCacheEntry),
		annotationDirIndex:    make(map[string]*annotationDirIndexEntry),
	}
}

const maxCascadeTitlesSize = 1024

// setCachedCascadeTitle records an authoritative title (from annotations, .pbtxt, or upstream summary)
// using an RLock fast-path when unchanged.
func setCachedCascadeTitle(cascadeID, title string) {
	if cascadeID == "" || title == "" || title == "未命名会话" {
		return
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	cur, ok := defaultTrajCache.cascadeTitles[cascadeID]
	isFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	if ok && !isFallback && cur == title {
		return
	}
	defaultTrajCache.cascadeTitlesMu.Lock()
	if defaultTrajCache.cascadeTitleFallback == nil {
		defaultTrajCache.cascadeTitleFallback = make(map[string]bool)
	}
	if len(defaultTrajCache.cascadeTitles) >= maxCascadeTitlesSize {
		// Batch prune ~25% when bounded cap is reached
		removed := 0
		for k := range defaultTrajCache.cascadeTitles {
			delete(defaultTrajCache.cascadeTitles, k)
			delete(defaultTrajCache.cascadeTitleFallback, k)
			removed++
			if removed >= maxCascadeTitlesSize/4 {
				break
			}
		}
	}
	defaultTrajCache.cascadeTitles[cascadeID] = title
	delete(defaultTrajCache.cascadeTitleFallback, cascadeID)
	defaultTrajCache.cascadeTitlesMu.Unlock()
}

// setCachedCascadeTitleFallback records a temporary prompt-derived fallback title.
// It never overwrites an existing authoritative title for the same cascade.
func setCachedCascadeTitleFallback(cascadeID, title string) {
	if cascadeID == "" || title == "" || title == "未命名会话" {
		return
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	cur, ok := defaultTrajCache.cascadeTitles[cascadeID]
	isFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	if ok && (!isFallback || cur == title) {
		return
	}
	defaultTrajCache.cascadeTitlesMu.Lock()
	if defaultTrajCache.cascadeTitleFallback == nil {
		defaultTrajCache.cascadeTitleFallback = make(map[string]bool)
	}
	if cur, exists := defaultTrajCache.cascadeTitles[cascadeID]; exists && cur != "" && !defaultTrajCache.cascadeTitleFallback[cascadeID] {
		defaultTrajCache.cascadeTitlesMu.Unlock()
		return
	}
	if len(defaultTrajCache.cascadeTitles) >= maxCascadeTitlesSize {
		removed := 0
		for k := range defaultTrajCache.cascadeTitles {
			delete(defaultTrajCache.cascadeTitles, k)
			delete(defaultTrajCache.cascadeTitleFallback, k)
			removed++
			if removed >= maxCascadeTitlesSize/4 {
				break
			}
		}
	}
	defaultTrajCache.cascadeTitles[cascadeID] = title
	defaultTrajCache.cascadeTitleFallback[cascadeID] = true
	defaultTrajCache.cascadeTitlesMu.Unlock()
}

// getAuthoritativeCachedCascadeTitle returns a cached title only if it came from an
// authoritative source (not a first-user-prompt fallback).
func getAuthoritativeCachedCascadeTitle(cascadeID string) string {
	if cascadeID == "" {
		return ""
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	title := defaultTrajCache.cascadeTitles[cascadeID]
	isFallback := defaultTrajCache.cascadeTitleFallback[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	if isFallback || title == "" || title == "未命名会话" {
		return ""
	}
	return title
}

func setCachedCascadeScheduled(cascadeID string, scheduled bool) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	cur, ok := defaultTrajCache.cascadeScheduled[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	if ok && cur == scheduled {
		return
	}
	defaultTrajCache.cascadeTitlesMu.Lock()
	if defaultTrajCache.cascadeScheduled == nil {
		defaultTrajCache.cascadeScheduled = make(map[string]bool)
	}
	if len(defaultTrajCache.cascadeScheduled) >= maxCascadeTitlesSize {
		removed := 0
		for k := range defaultTrajCache.cascadeScheduled {
			delete(defaultTrajCache.cascadeScheduled, k)
			removed++
			if removed >= maxCascadeTitlesSize/4 {
				break
			}
		}
	}
	defaultTrajCache.cascadeScheduled[cascadeID] = scheduled
	defaultTrajCache.cascadeTitlesMu.Unlock()
}

func getCachedCascadeScheduled(cascadeID string) (bool, bool) {
	if cascadeID == "" {
		return false, false
	}
	defaultTrajCache.cascadeTitlesMu.RLock()
	val, ok := defaultTrajCache.cascadeScheduled[cascadeID]
	defaultTrajCache.cascadeTitlesMu.RUnlock()
	return val, ok
}

// maxDeletedCascades is the upper bound on in-memory deletion tombstones.
const maxDeletedCascades = 1024

// externallyEvictedCascadeTTL bounds how long a cascade evicted due to an external deletion
// (e.g. deleted by desktop Antigravity or a third-party orchestrator like raft.build) is
// suppressed from stale GetAllCascadeTrajectories RAM zombies. Unlike user-initiated mgy deletes
// (10m hard tombstone), external evictions are cleared immediately if upstream emits a fresh live
// JetboxSubscribeToSummaries entry or serves a 200 OK trajectory for that ID.
var externallyEvictedCascadeTTL = 2 * time.Minute

func purgeCascadeAuxiliaryCaches(cascadeID string) {
	if cascadeID == "" {
		return
	}
	InvalidateCascadeValidCache(cascadeID)
	defaultSummaryEnrichment.Invalidate(cascadeID)
	PurgeDeletedCascadeQueueState(cascadeID)

	defaultTrajCache.cascadeModelsMu.Lock()
	if defaultTrajCache.cascadeModels != nil {
		delete(defaultTrajCache.cascadeModels, cascadeID)
	}
	if defaultTrajCache.cascadePlanExecute != nil {
		delete(defaultTrajCache.cascadePlanExecute, cascadeID)
	}
	if defaultTrajCache.cascadePlanExecuteSynced != nil {
		delete(defaultTrajCache.cascadePlanExecuteSynced, cascadeID)
	}
	defaultTrajCache.cascadeModelsMu.Unlock()

	defaultTrajCache.cascadeTitlesMu.Lock()
	if defaultTrajCache.cascadeScheduled != nil {
		delete(defaultTrajCache.cascadeScheduled, cascadeID)
	}
	defaultTrajCache.cascadeTitlesMu.Unlock()

	defaultTrajCache.cascadeConfigsMu.Lock()
	if defaultTrajCache.cascadeConfigs != nil {
		delete(defaultTrajCache.cascadeConfigs, cascadeID)
	}
	defaultTrajCache.cascadeConfigsMu.Unlock()
}

// RecordDeletedCascade marks a cascade as recently deleted with a TTL.
func RecordDeletedCascade(cascadeID string) {
	if cascadeID == "" {
		return
	}
	purgeCascadeAuxiliaryCaches(cascadeID)
	RemoveScheduledPromptsForCascade(cascadeID)

	defaultTrajCache.deletedCascadesMu.Lock()
	defer defaultTrajCache.deletedCascadesMu.Unlock()
	// PERF-2: evict expired tombstones when map grows too large.
	if len(defaultTrajCache.deletedCascades) >= maxDeletedCascades {
		cutoff := time.Now().Add(-10 * time.Minute)
		for k, t := range defaultTrajCache.deletedCascades {
			if t.Before(cutoff) {
				delete(defaultTrajCache.deletedCascades, k)
			}
		}
	}
	defaultTrajCache.deletedCascades[cascadeID] = time.Now()
}

// RecordExternallyEvictedCascade temporarily suppresses a cascade that disappeared or returned
// confirmed upstream NotFound after an external deletion so stale GetAllCascadeTrajectories RAM
// zombies cannot re-promote it into summariesHub or client sidebars.
func RecordExternallyEvictedCascade(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.deletedCascadesMu.Lock()
	defer defaultTrajCache.deletedCascadesMu.Unlock()
	if defaultTrajCache.externallyEvicted == nil {
		defaultTrajCache.externallyEvicted = make(map[string]time.Time)
	}
	now := time.Now()
	ttl := externallyEvictedCascadeTTL
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	if len(defaultTrajCache.externallyEvicted) >= maxDeletedCascades {
		cutoff := now.Add(-ttl)
		for k, t := range defaultTrajCache.externallyEvicted {
			if t.Before(cutoff) {
				delete(defaultTrajCache.externallyEvicted, k)
			}
		}
	}
	defaultTrajCache.externallyEvicted[cascadeID] = now
}

// ClearExternallyEvictedCascade clears a short external-eviction guard when upstream confirms
// the cascade is live again (e.g. a non-null JetboxSubscribeToSummaries update or 200 trajectory).
// It reports true if an eviction entry was actively present and removed.
func ClearExternallyEvictedCascade(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	defaultTrajCache.deletedCascadesMu.RLock()
	_, exists := defaultTrajCache.externallyEvicted[cascadeID]
	defaultTrajCache.deletedCascadesMu.RUnlock()
	if !exists {
		return false
	}
	defaultTrajCache.deletedCascadesMu.Lock()
	_, existed := defaultTrajCache.externallyEvicted[cascadeID]
	delete(defaultTrajCache.externallyEvicted, cascadeID)
	defaultTrajCache.deletedCascadesMu.Unlock()
	return existed
}

// IsExternallyEvictedCascade reports whether cascadeID is currently under a short external-eviction guard.
func IsExternallyEvictedCascade(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	defaultTrajCache.deletedCascadesMu.RLock()
	evictedAt, exists := defaultTrajCache.externallyEvicted[cascadeID]
	defaultTrajCache.deletedCascadesMu.RUnlock()
	if !exists {
		return false
	}
	ttl := externallyEvictedCascadeTTL
	if ttl <= 0 {
		ttl = 2 * time.Minute
	}
	if time.Since(evictedAt) < ttl {
		return true
	}
	defaultTrajCache.deletedCascadesMu.Lock()
	delete(defaultTrajCache.externallyEvicted, cascadeID)
	defaultTrajCache.deletedCascadesMu.Unlock()
	return false
}

// IsCascadeDeletedOrEvicted reports whether cascadeID should be hidden from conversation lists,
// summary badges, and watcher alerts due to either an explicit mgy delete or a confirmed external deletion.
func IsCascadeDeletedOrEvicted(cascadeID string) bool {
	return IsDeletedCascade(cascadeID) || IsExternallyEvictedCascade(cascadeID)
}

// RemoveDeletedCascadeTombstone removes a tombstone if deletion failed upstream.
func RemoveDeletedCascadeTombstone(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.deletedCascadesMu.Lock()
	defer defaultTrajCache.deletedCascadesMu.Unlock()
	delete(defaultTrajCache.deletedCascades, cascadeID)
}

// IsDeletedCascade returns true if the cascade was recently deleted within tombstone TTL (10m).
func IsDeletedCascade(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	defaultTrajCache.deletedCascadesMu.RLock()
	deletedAt, exists := defaultTrajCache.deletedCascades[cascadeID]
	defaultTrajCache.deletedCascadesMu.RUnlock()
	if !exists {
		return false
	}
	if time.Since(deletedAt) < 10*time.Minute {
		return true
	}
	// Expired tombstone, clean it up
	defaultTrajCache.deletedCascadesMu.Lock()
	delete(defaultTrajCache.deletedCascades, cascadeID)
	defaultTrajCache.deletedCascadesMu.Unlock()
	return false
}

// ResetHistoricalSyncState clears the loaded cascades map and resets the last synced port,
// allowing a fresh sync of all historical sessions from disk.
func ResetHistoricalSyncState() {
	defaultTrajCache.loadedCascadesMu.Lock()
	defer defaultTrajCache.loadedCascadesMu.Unlock()
	defaultTrajCache.loadedCascades = make(map[string]bool)
	defaultTrajCache.lastSyncedPort = 0
	defaultTrajCache.lastSyncedToken = ""
	defaultTrajCache.syncGen++
}

// HasSyncedHistoricalTrajectories returns whether historical trajectories have already been synced for this port.
func HasSyncedHistoricalTrajectories(port int) bool {
	defaultTrajCache.loadedCascadesMu.RLock()
	defer defaultTrajCache.loadedCascadesMu.RUnlock()
	return port > 0 && port == defaultTrajCache.lastSyncedPort
}

// hasSyncedHistoricalTrajectories reports whether historical trajectories have already been synced
// for the exact (port, token) pair so same-port restarts with rotated CSRF tokens trigger a fresh sync.
func hasSyncedHistoricalTrajectories(port int, token string) bool {
	defaultTrajCache.loadedCascadesMu.RLock()
	defer defaultTrajCache.loadedCascadesMu.RUnlock()
	return port > 0 && port == defaultTrajCache.lastSyncedPort && defaultTrajCache.lastSyncedToken == token
}

func estimateUpstreamTrajectoryBytes(data *upstreamTrajectoryResp) int64 {
	if data == nil {
		return 0
	}
	total := int64(256 + len(data.Status) + len(data.Trajectory.Summary) + len(data.Trajectory.CascadeID) + len(data.Trajectory.TrajectoryID))
	for _, pm := range data.PendingAgentMessages {
		total += 128 + int64(len(pm.Content)+len(pm.SourceMetadata)+len(pm.StepPayload))
	}
	for _, em := range data.Trajectory.ExecutorMetadatas {
		total += 32 + int64(len(em.CascadeConfig))
	}
	steps := data.Trajectory.Steps
	total += int64(len(steps)) * 512
	for i := range steps {
		s := &steps[i]
		total += int64(len(s.Content) + len(s.Metadata.ToolSummary) + len(s.Metadata.ToolAction))
		if s.Metadata.ToolCall != nil {
			total += 64 + int64(len(s.Metadata.ToolCall.ArgumentsJson))
		}
		if s.ToolCall != nil {
			total += 64 + int64(len(s.ToolCall.ArgumentsJson)+len(s.ToolCall.ToolSummary)+len(s.ToolCall.ToolAction))
		}
		if s.PlannerResponse != nil {
			total += 128 + int64(len(s.PlannerResponse.Response)+len(s.PlannerResponse.Thinking)+len(s.PlannerResponse.RawThinking))
		}
		if s.UserInput != nil {
			total += 128 + int64(len(s.UserInput.UserResponse))
			for j := range s.UserInput.Items {
				total += 48 + int64(len(s.UserInput.Items[j].Text))
			}
			for j := range s.UserInput.Media {
				m := &s.UserInput.Media[j]
				total += 96 + int64(len(m.InlineData)+len(m.Thumbnail)+len(m.Description)+len(m.URI))
			}
			for j := range s.UserInput.Images {
				total += 48 + int64(len(s.UserInput.Images[j].Base64Data))
			}
		}
		if s.RunCommand != nil {
			rc := s.RunCommand
			total += 192 + int64(len(rc.CommandLine)+len(rc.ProposedCommandLine)+len(rc.StdoutBuffer)+len(rc.StderrBuffer))
			if rc.CombinedOutput != nil {
				total += 48 + int64(len(rc.CombinedOutput.Full)+len(rc.CombinedOutput.Truncated))
			}
			if rc.StdoutOutput != nil {
				total += 48 + int64(len(rc.StdoutOutput.Full)+len(rc.StdoutOutput.Truncated))
			}
			if rc.StderrOutput != nil {
				total += 48 + int64(len(rc.StderrOutput.Full)+len(rc.StderrOutput.Truncated))
			}
		}
		if s.CaptureBrowserScreenshot != nil {
			total += 96 + int64(len(s.CaptureBrowserScreenshot.ImageBase64)+len(s.CaptureBrowserScreenshot.ScreenshotURI)+len(s.CaptureBrowserScreenshot.URL)+len(s.CaptureBrowserScreenshot.PageTitle))
		}
		if s.McpTool != nil {
			mt := s.McpTool
			total += 128 + int64(len(mt.ArgumentsJson)+len(mt.ResultString))
			if mt.ToolCall != nil {
				total += 64 + int64(len(mt.ToolCall.ArgumentsJson))
			}
			if mt.AppView != nil {
				total += 64 + int64(len(mt.AppView.ResourceURI)+len(mt.AppView.CallToolResultJSON))
			}
		}
		if s.ErrorMessage != nil {
			total += 128 + int64(len(s.ErrorMessage.Error.FullError)+len(s.ErrorMessage.Error.UserErrorMessage)+len(s.ErrorMessage.Error.ModelErrorMessage))
		}
		if s.Error != nil {
			total += 64 + int64(len(s.Error.FullError)+len(s.Error.UserErrorMessage))
		}
		if s.SystemMessage != nil {
			total += 48 + int64(len(s.SystemMessage.Content)+len(s.SystemMessage.Message))
		}
		if s.Checkpoint != nil {
			total += 96 + int64(len(s.Checkpoint.SessionSummary)+len(s.Checkpoint.CodeChangeSummary)+len(s.Checkpoint.UserIntent)+len(s.Checkpoint.MemorySummary))
		}
		if s.Generic != nil {
			total += 64
			for k, v := range s.Generic.Args {
				total += 32 + int64(len(k)+len(v))
			}
			if s.Generic.Result != nil && s.Generic.Result.StepRenderInfo != nil {
				ri := s.Generic.Result.StepRenderInfo
				total += 128 + int64(len(ri.Title)+len(ri.Markdown))
				for j := range ri.ContentBlocks {
					cb := &ri.ContentBlocks[j]
					total += 48 + int64(len(cb.Markdown))
					if cb.Terminal != nil {
						total += 64 + int64(len(cb.Terminal.Command)+len(cb.Terminal.Output))
					}
				}
			}
		}
	}
	return total
}

func estimateTrajectoryDetailsBytes(d *TrajectoryDetails) int64 {
	if d == nil {
		return 0
	}
	// Note: d.Steps aliases data.Trajectory.Steps, so only count parsed messages and metadata.
	total := int64(512 + len(d.CascadeConfig) + len(d.CascadeConfigRaw) + len(d.ErrorMessage))
	total += int64(len(d.AllMessages)) * 256
	for i := range d.AllMessages {
		m := &d.AllMessages[i]
		total += int64(len(m.Text) + len(m.Thinking))
		if m.Content != m.Text {
			total += int64(len(m.Content))
		}
		for _, md := range m.Media {
			total += 16 + int64(len(md))
		}
		for j := range m.ToolDetails {
			td := &m.ToolDetails[j]
			total += 192 + int64(len(td.Summary)+len(td.Title)+len(td.Command)+len(td.Output)+len(td.Markdown)+len(td.ErrorText))
		}
		for j := range m.ThinkingBlocks {
			total += 64 + int64(len(m.ThinkingBlocks[j].Text))
		}
		if m.Workflow != nil {
			total += 192 + int64(len(m.Workflow.Script)+len(m.Workflow.Output)+len(m.Workflow.ResultJSON))
		}
	}
	return total
}

func estimateStepParseCacheBytes(pc *stepParseCache) int64 {
	if pc == nil {
		return 0
	}
	total := int64(64 + len(pc.stepHashes)*8)
	for i := range pc.checkpoints {
		cp := &pc.checkpoints[i]
		// Checkpoint message slices duplicate CascadeMessageItem headers (256B each) plus pending buffers.
		total += 192 + int64(len(cp.allMessages)*256) + int64(len(cp.toolDetails)*192) + int64(len(cp.pendingThinkingBlocks)*64) + int64(len(cp.pendingThinking))
	}
	return total
}

func estimateTrajectoryEntryBytes(e *trajectoryCacheEntry) int64 {
	if e == nil {
		return 0
	}
	total := int64(256 + len(e.rawJSON) + (len(e.stepHashes)+len(e.stepLightHashes))*8)
	total += estimateUpstreamTrajectoryBytes(e.data)
	total += estimateTrajectoryDetailsBytes(e.parsed)
	total += estimateStepParseCacheBytes(e.parseCache)
	return total
}

// evictTrajCacheLocked enforces rawJSON budget, total byte budget, and entry count cap.
// MUST be called while holding tc.trajCacheMu.
func (tc *TrajectoryCache) evictTrajCacheLocked() {
	tc.evictTrajCacheLockedKeep("")
}

// evictTrajCacheLockedKeep trims stale/oversized rawJSON buffers and evicts least-recently-used
// entries (preferring non-running sessions) while always preserving keepID if present.
// MUST be called while holding tc.trajCacheMu.
func (tc *TrajectoryCache) evictTrajCacheLockedKeep(keepID string) {
	if len(tc.trajCache) == 0 {
		return
	}
	now := time.Now()

	// 1. Reclaim expired rawJSON buffers and enforce total rawJSON RAM ceiling first
	// so desktop replay payloads never evict useful parsed trajectories.
	type rawItem struct {
		key string
		t   time.Time
		sz  int64
	}
	var rawTotal int64
	var rawItems []rawItem
	for k, v := range tc.trajCache {
		if v == nil {
			delete(tc.trajCache, k)
			continue
		}
		if len(v.rawJSON) > 0 {
			if k != keepID && trajRawJSONIdleTTL > 0 && !v.fetchedAt.IsZero() && now.Sub(v.fetchedAt) >= trajRawJSONIdleTTL {
				v.estimatedBytes -= int64(len(v.rawJSON))
				if v.estimatedBytes < 0 {
					v.estimatedBytes = 0
				}
				v.rawJSON = nil
			} else {
				sz := int64(len(v.rawJSON))
				rawTotal += sz
				if k != keepID {
					rawItems = append(rawItems, rawItem{key: k, t: v.lastAccess(), sz: sz})
				}
			}
		}
	}
	if maxTrajRawJSONTotalBytes > 0 && rawTotal > maxTrajRawJSONTotalBytes && len(rawItems) > 0 {
		sort.Slice(rawItems, func(i, j int) bool {
			return rawItems[i].t.Before(rawItems[j].t)
		})
		for _, ri := range rawItems {
			if rawTotal <= maxTrajRawJSONTotalBytes {
				break
			}
			if e := tc.trajCache[ri.key]; e != nil && len(e.rawJSON) > 0 {
				rawTotal -= int64(len(e.rawJSON))
				e.estimatedBytes -= int64(len(e.rawJSON))
				if e.estimatedBytes < 0 {
					e.estimatedBytes = 0
				}
				e.rawJSON = nil
			}
		}
	}

	// 2. Compute total estimated bytes across cache entries.
	var totalBytes int64
	for _, v := range tc.trajCache {
		if v.estimatedBytes <= 0 {
			v.estimatedBytes = estimateTrajectoryEntryBytes(v)
		}
		totalBytes += v.estimatedBytes
	}
	overCount := len(tc.trajCache) > maxTrajCacheSize
	overBytes := maxTrajCacheBytes > 0 && totalBytes > maxTrajCacheBytes
	if !overCount && !overBytes {
		return
	}

	// 3. Evict LRU entries (non-running first) while keeping keepID intact.
	type evictCand struct {
		key      string
		running  bool
		t        time.Time
		estBytes int64
	}
	cands := make([]evictCand, 0, len(tc.trajCache))
	for k, v := range tc.trajCache {
		if k == keepID {
			continue
		}
		running := v.data != nil && v.data.Status == "CASCADE_RUN_STATUS_RUNNING"
		cands = append(cands, evictCand{
			key:      k,
			running:  running,
			t:        v.lastAccess(),
			estBytes: v.estimatedBytes,
		})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].running != cands[j].running {
			return !cands[i].running
		}
		return cands[i].t.Before(cands[j].t)
	})
	for _, c := range cands {
		if len(tc.trajCache) <= maxTrajCacheSize && (maxTrajCacheBytes <= 0 || totalBytes <= maxTrajCacheBytes) {
			break
		}
		delete(tc.trajCache, c.key)
		totalBytes -= c.estBytes
	}
}

// SweepIdle trims expired rawJSON/parseCache metadata and evicts cold non-running entries.
// Returns counts of (evicted entries, soft-trimmed parseCaches, cleared rawJSON buffers).
func (tc *TrajectoryCache) SweepIdle(now time.Time) (evicted int, trimmed int, rawCleared int) {
	if tc == nil {
		return 0, 0, 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	tc.trajCacheMu.Lock()
	defer tc.trajCacheMu.Unlock()

	for k, e := range tc.trajCache {
		if e == nil {
			delete(tc.trajCache, k)
			evicted++
			continue
		}
		dirty := false
		if len(e.rawJSON) > 0 && trajRawJSONIdleTTL > 0 && (e.fetchedAt.IsZero() || now.Sub(e.fetchedAt) >= trajRawJSONIdleTTL) {
			e.rawJSON = nil
			rawCleared++
			dirty = true
		}
		isRunning := e.data != nil && e.data.Status == "CASCADE_RUN_STATUS_RUNNING"
		lastUse := e.lastAccess()
		if !isRunning && !lastUse.IsZero() {
			idleFor := now.Sub(lastUse)
			if trajCacheIdleEvictTTL > 0 && idleFor >= trajCacheIdleEvictTTL {
				delete(tc.trajCache, k)
				evicted++
				continue
			}
			if trajCacheSoftTrimTTL > 0 && idleFor >= trajCacheSoftTrimTTL && e.parseCache != nil {
				e.parseCache = nil
				trimmed++
				dirty = true
			}
		}
		if dirty {
			e.estimatedBytes = estimateTrajectoryEntryBytes(e)
		}
	}
	beforeBudget := len(tc.trajCache)
	tc.evictTrajCacheLockedKeep("")
	if after := len(tc.trajCache); after < beforeBudget {
		evicted += beforeBudget - after
	}
	return evicted, trimmed, rawCleared
}

// defaultTrajCache is the package-level TrajectoryCache instance used by Proxy.
// It is initialized here and assigned as a field of Proxy in NewProxy.
var defaultTrajCache = NewTrajectoryCache()

// readMetadataRequestFeedback reads the requestFeedback field from a .metadata.json file,
// caching results for metadataCacheTTL to avoid repeated os.ReadFile calls during stream polling.
const (
	metadataCacheTTL             = 20 * time.Second
	maxArtifactMetadataCacheSize = 4096
)

func setMetadataCacheEntry(key string, entry *metadataCacheEntry) {
	now := time.Now()
	if entry.fetchedAt.IsZero() {
		entry.fetchedAt = now
	}
	defaultTrajCache.metadataCacheMu.Lock()
	if defaultTrajCache.metadataCache == nil {
		defaultTrajCache.metadataCache = make(map[string]*metadataCacheEntry)
	}
	if len(defaultTrajCache.metadataCache) >= maxArtifactMetadataCacheSize {
		for k, v := range defaultTrajCache.metadataCache {
			if now.Sub(v.fetchedAt) > metadataCacheTTL {
				delete(defaultTrajCache.metadataCache, k)
			}
		}
		// Hard-cap eviction prevents O(N^2) write-lock scans when >2048 artifacts are active within TTL.
		if len(defaultTrajCache.metadataCache) >= maxArtifactMetadataCacheSize {
			evictTarget := len(defaultTrajCache.metadataCache) / 2
			evicted := 0
			for k := range defaultTrajCache.metadataCache {
				delete(defaultTrajCache.metadataCache, k)
				evicted++
				if evicted >= evictTarget {
					break
				}
			}
		}
	}
	defaultTrajCache.metadataCache[key] = entry
	defaultTrajCache.metadataCacheMu.Unlock()
}

func readCachedArtifactMetadata(filePath string) (ArtifactMetadata, bool) {
	defaultTrajCache.metadataCacheMu.RLock()
	if entry, ok := defaultTrajCache.metadataCache[filePath]; ok {
		if time.Since(entry.fetchedAt) < metadataCacheTTL {
			meta, hasMeta := entry.meta, entry.hasMeta
			defaultTrajCache.metadataCacheMu.RUnlock()
			return meta, hasMeta
		}
	}
	defaultTrajCache.metadataCacheMu.RUnlock()

	var parsed ArtifactMetadata
	hasMeta := false
	if metaData, err := os.ReadFile(filePath); err == nil {
		if err := json.Unmarshal(metaData, &parsed); err == nil {
			hasMeta = true
		}
	}

	setMetadataCacheEntry(filePath, &metadataCacheEntry{
		hasMeta:         hasMeta,
		meta:            parsed,
		requestFeedback: parsed.RequestFeedback,
		fetchedAt:       time.Now(),
	})
	return parsed, hasMeta
}

func readMetadataRequestFeedback(filePath string) bool {
	meta, ok := readCachedArtifactMetadata(filePath)
	return ok && meta.RequestFeedback
}

func readMetadataRequestFeedbackRaw(filePath string) bool {
	metaData, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	var parsed struct {
		RequestFeedback bool `json:"requestFeedback"`
	}
	if err := json.Unmarshal(metaData, &parsed); err != nil {
		return false
	}
	return parsed.RequestFeedback
}

func checkPlanMetaNeedsFeedback(primaryHome string, candidates []string, cid string) bool {
	planCheckKey := "plancheck:" + primaryHome + "\x00" + cid
	hasWalkthrough := func() bool {
		for _, base := range candidates {
			if _, err := os.Stat(filepath.Join(base, "brain", cid, "walkthrough.md")); err == nil {
				return true
			}
		}
		return false
	}

	defaultTrajCache.metadataCacheMu.RLock()
	entry, cached := defaultTrajCache.metadataCache[planCheckKey]
	defaultTrajCache.metadataCacheMu.RUnlock()
	if cached && time.Since(entry.fetchedAt) < metadataCacheTTL {
		if !entry.requestFeedback {
			return false
		}
		if hasWalkthrough() {
			setMetadataCacheEntry(planCheckKey, &metadataCacheEntry{
				requestFeedback: false,
				fetchedAt:       time.Now(),
			})
			return false
		}
		return true
	}

	hasReqFeedback := false
	if !hasWalkthrough() {
		for _, base := range candidates {
			metaFile := filepath.Join(base, "brain", cid, "implementation_plan.md.metadata.json")
			if _, err := os.Stat(metaFile); err == nil {
				hasReqFeedback = readMetadataRequestFeedbackRaw(metaFile)
				break
			}
		}
	}
	setMetadataCacheEntry(planCheckKey, &metadataCacheEntry{
		requestFeedback: hasReqFeedback,
		fetchedAt:       time.Now(),
	})
	return hasReqFeedback
}

func (tc *TrajectoryCache) cascadeGenLocked(cascadeID string) uint64 {
	if tc.genByID == nil {
		return 0
	}
	return tc.genByID[cascadeID]
}

func (tc *TrajectoryCache) bumpCascadeGenLocked(cascadeID string) {
	if cascadeID == "" {
		return
	}
	if tc.genByID == nil {
		tc.genByID = make(map[string]uint64)
	}
	if len(tc.genByID) > 1024 {
		for k := range tc.genByID {
			if _, active := tc.trajCache[k]; !active && k != cascadeID {
				delete(tc.genByID, k)
			}
		}
	}
	tc.genByID[cascadeID] = tc.genByID[cascadeID] + 1
}

// ClearTrajectoryCache invalidates cached trajectory for an updated cascade.
func ClearTrajectoryCache(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.trajCacheMu.Lock()
	delete(defaultTrajCache.trajCache, cascadeID)
	defaultTrajCache.bumpCascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.Unlock()
	// Callers arriving after the invalidation must not join a fetch that may predate it.
	trajFlights.forget(cascadeID)
	resetSubagentLazyLoadCooldownsForCascade(cascadeID)

	defaultTrajCache.cascadeTitlesMu.Lock()
	delete(defaultTrajCache.cascadeTitles, cascadeID)
	delete(defaultTrajCache.cascadeTitleFallback, cascadeID)
	defaultTrajCache.lastTitlesFetchTime = time.Time{}
	defaultTrajCache.cascadeTitlesMu.Unlock()

	defaultTrajCache.loadedCascadesMu.Lock()
	delete(defaultTrajCache.loadedCascades, cascadeID)
	defaultTrajCache.loadedCascadesMu.Unlock()

	invalidateAnnotationCache(cascadeID)
	defaultSummaryEnrichment.Invalidate(cascadeID)
	InvalidateCascadeValidCache(cascadeID)
}

// MarkCascadeMutated marks a cascade as having just received a state-changing mutation
// (send, revert, cancel, or user interaction) so trajectory fetches and stream polling
// bypass idle 15s/60s TTLs and 2s idle tickers until upstream commits the new state.
func MarkCascadeMutated(cascadeID string, window time.Duration) {
	if cascadeID == "" || window <= 0 {
		return
	}
	until := time.Now().Add(window)
	defaultTrajCache.trajCacheMu.Lock()
	if defaultTrajCache.mutatedUntil == nil {
		defaultTrajCache.mutatedUntil = make(map[string]time.Time)
	}
	if len(defaultTrajCache.mutatedUntil) > maxTrajCacheSize*4 {
		now := time.Now()
		for k, exp := range defaultTrajCache.mutatedUntil {
			if !now.Before(exp) {
				delete(defaultTrajCache.mutatedUntil, k)
			}
		}
	}
	if cur, ok := defaultTrajCache.mutatedUntil[cascadeID]; !ok || until.After(cur) {
		defaultTrajCache.mutatedUntil[cascadeID] = until
	}
	if cached, ok := defaultTrajCache.trajCache[cascadeID]; ok && cached != nil {
		cached.dirtyFromIdx = trajDirtyFullFetch
	}
	defaultTrajCache.trajCacheMu.Unlock()
}

func isCascadeRecentlyMutated(cascadeID string) bool {
	if cascadeID == "" {
		return false
	}
	defaultTrajCache.trajCacheMu.RLock()
	exp, ok := defaultTrajCache.mutatedUntil[cascadeID]
	defaultTrajCache.trajCacheMu.RUnlock()
	return ok && time.Now().Before(exp)
}

func hasAnyRecentlyMutatedCascade() bool {
	now := time.Now()
	defaultTrajCache.trajCacheMu.RLock()
	defer defaultTrajCache.trajCacheMu.RUnlock()
	for _, exp := range defaultTrajCache.mutatedUntil {
		if now.Before(exp) {
			return true
		}
	}
	return false
}

func clearCascadeMutated(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.trajCacheMu.Lock()
	delete(defaultTrajCache.mutatedUntil, cascadeID)
	defaultTrajCache.trajCacheMu.Unlock()
}

func invalidateAnnotationCache(cascadeID string) {
	defaultTrajCache.annotationFieldsCacheMu.Lock()
	if defaultTrajCache.annotationFieldsCache != nil {
		suffix := "\x00" + cascadeID
		for k := range defaultTrajCache.annotationFieldsCache {
			if k == cascadeID || strings.HasSuffix(k, suffix) {
				delete(defaultTrajCache.annotationFieldsCache, k)
			}
		}
	}
	if defaultTrajCache.annotationDirIndex != nil {
		clear(defaultTrajCache.annotationDirIndex)
	}
	defaultTrajCache.annotationFieldsCacheMu.Unlock()
}

// invalidateAnnotationFieldsEntry evicts only cascadeID from annotationFieldsCache without
// clearing annotationDirIndex, so live upstream summary deltas for an existing local session
// immediately re-read its updated .pbtxt (e.g. Desktop direct unpin) without extra ReadDir scans.
func invalidateAnnotationFieldsEntry(cascadeID string) {
	if cascadeID == "" {
		return
	}
	defaultTrajCache.annotationFieldsCacheMu.Lock()
	if defaultTrajCache.annotationFieldsCache != nil {
		suffix := "\x00" + cascadeID
		for k := range defaultTrajCache.annotationFieldsCache {
			if k == cascadeID || strings.HasSuffix(k, suffix) {
				delete(defaultTrajCache.annotationFieldsCache, k)
			}
		}
	}
	defaultTrajCache.annotationFieldsCacheMu.Unlock()
}

func annotationFileExistsInDir(annDir, filename string) bool {
	now := time.Now()
	defaultTrajCache.annotationFieldsCacheMu.RLock()
	if idx, ok := defaultTrajCache.annotationDirIndex[annDir]; ok && now.Sub(idx.fetchedAt) < annotationDirIndexTTL {
		_, exists := idx.files[filename]
		defaultTrajCache.annotationFieldsCacheMu.RUnlock()
		return exists
	}
	defaultTrajCache.annotationFieldsCacheMu.RUnlock()

	files, _ := defaultTrajCache.annotationDirFlights.do(annDir, func() (map[string]struct{}, error) {
		fetchedAt := time.Now()
		defaultTrajCache.annotationFieldsCacheMu.RLock()
		if idx, ok := defaultTrajCache.annotationDirIndex[annDir]; ok && fetchedAt.Sub(idx.fetchedAt) < annotationDirIndexTTL {
			cachedFiles := idx.files
			defaultTrajCache.annotationFieldsCacheMu.RUnlock()
			return cachedFiles, nil
		}
		defaultTrajCache.annotationFieldsCacheMu.RUnlock()

		loaded := make(map[string]struct{})
		if entries, err := os.ReadDir(annDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					name := e.Name()
					if strings.HasSuffix(name, ".pbtxt") {
						loaded[name] = struct{}{}
					}
				}
			}
		}
		defaultTrajCache.annotationFieldsCacheMu.Lock()
		if defaultTrajCache.annotationDirIndex == nil {
			defaultTrajCache.annotationDirIndex = make(map[string]*annotationDirIndexEntry)
		}
		if len(defaultTrajCache.annotationDirIndex) > 32 {
			clear(defaultTrajCache.annotationDirIndex)
		}
		defaultTrajCache.annotationDirIndex[annDir] = &annotationDirIndexEntry{
			files:     loaded,
			fetchedAt: fetchedAt,
		}
		defaultTrajCache.annotationFieldsCacheMu.Unlock()
		return loaded, nil
	})
	_, exists := files[filename]
	return exists
}

func readAnnotationFields(cascadeID string) annotationFieldsCacheEntry {
	return readAnnotationFieldsInDirs(antigravityHomeCandidates(), cascadeID)
}

func readAnnotationFieldsInDirs(candidates []string, cascadeID string) annotationFieldsCacheEntry {
	if candidates == nil {
		candidates = antigravityHomeCandidates()
	}
	return readAnnotationFieldsInDirsWithPrefix(candidates, candidatesCachePrefix(candidates), cascadeID)
}

func readAnnotationFieldsInDirsWithPrefix(candidates []string, prefix, cascadeID string) annotationFieldsCacheEntry {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return annotationFieldsCacheEntry{}
	}
	if candidates == nil {
		candidates = antigravityHomeCandidates()
		prefix = candidatesCachePrefix(candidates)
	}
	cacheKey := prefix + "\x00" + cascadeID

	defaultTrajCache.annotationFieldsCacheMu.RLock()
	if entry, ok := defaultTrajCache.annotationFieldsCache[cacheKey]; ok {
		if time.Since(entry.fetchedAt) < annotationCacheTTL {
			cp := *entry
			defaultTrajCache.annotationFieldsCacheMu.RUnlock()
			return cp
		}
	}
	defaultTrajCache.annotationFieldsCacheMu.RUnlock()

	filename := cascadeID + ".pbtxt"
	var matchedBases []string
	for _, base := range candidates {
		annDir := filepath.Join(base, "annotations")
		if annotationFileExistsInDir(annDir, filename) {
			matchedBases = append(matchedBases, base)
		}
	}
	targetPath := ""
	if len(matchedBases) == 1 {
		targetPath = filepath.Join(matchedBases[0], "annotations", filename)
	} else if len(matchedBases) > 1 {
		// When duplicate annotations/<id>.pbtxt files exist across candidate data dirs
		// (for example a stale file in ~/.gemini/antigravity/annotations while the real
		// .db lives under ~/.gemini/antigravity-cli/conversations), prefer the directory
		// that holds conversations/<id>.{db,pb}.
		for _, base := range matchedBases {
			convDir := filepath.Join(base, "conversations")
			if ids, ok := loadCachedDiskConvIDs(convDir); ok {
				if _, exists := ids[cascadeID]; exists {
					targetPath = filepath.Join(base, "annotations", filename)
					break
				}
			}
			if hasBackingConversationFileOnDisk(convDir, cascadeID) {
				targetPath = filepath.Join(base, "annotations", filename)
				break
			}
		}
		if targetPath == "" {
			targetPath = filepath.Join(matchedBases[0], "annotations", filename)
		}
	}

	parsed := annotationFieldsCacheEntry{fetchedAt: time.Now()}
	if targetPath != "" {
		if b, err := os.ReadFile(targetPath); err == nil && len(b) > 0 {
			s := string(b)
			if m := titleRegex.FindSubmatch(b); len(m) > 1 {
				parsed.title = unquotePbtxtString(string(m[1]))
			}
			if spans := findPbtxtTopLevelFields(s, "archived", isPbtxtBoolVal); len(spans) > 0 {
				parsed.hasArchived = true
				parsed.archived = spans[len(spans)-1].val == "true"
			}
			if spans := findPbtxtTopLevelFields(s, "pinned", isPbtxtBoolVal); len(spans) > 0 {
				parsed.hasPinned = true
				parsed.pinned = spans[len(spans)-1].val == "true"
			}
			if spans := findPbtxtTopLevelFields(s, "starred", isPbtxtBoolVal); len(spans) > 0 {
				parsed.hasStarred = true
				parsed.starred = spans[len(spans)-1].val == "true"
			}
			if spans := findPbtxtTopLevelFields(s, "permission_preset", isPbtxtPermissionPresetVal); len(spans) > 0 {
				raw := strings.TrimSpace(spans[len(spans)-1].val)
				if !strings.EqualFold(raw, "AGENT_PERMISSION_PRESET_UNSPECIFIED") {
					parsed.permissionPreset = raw
				}
			}
			if mTime := lastViewTimeRegex.FindSubmatch(b); len(mTime) > 1 {
				if sec, serr := strconv.ParseInt(string(mTime[1]), 10, 64); serr == nil && sec > 0 {
					var nanos int64
					if len(mTime) > 2 && len(mTime[2]) > 0 {
						nanos, _ = strconv.ParseInt(string(mTime[2]), 10, 64)
					}
					parsed.hasLastUserViewTime = true
					parsed.lastUserViewTime = time.Unix(sec, nanos).UTC()
				}
			}
			if spans := findPbtxtTopLevelFields(s, "marked_as_unread", isPbtxtBoolVal); len(spans) > 0 {
				parsed.hasMarkedAsUnread = true
				parsed.markedAsUnread = spans[len(spans)-1].val == "true"
			}
			if pid, ok := findPbtxtTopLevelStringField(s, "project_id"); ok {
				parsed.projectID = strings.TrimSpace(pid)
			}
		}
	}

	defaultTrajCache.annotationFieldsCacheMu.Lock()
	if defaultTrajCache.annotationFieldsCache == nil {
		defaultTrajCache.annotationFieldsCache = make(map[string]*annotationFieldsCacheEntry)
	}
	if len(defaultTrajCache.annotationFieldsCache) >= maxAnnotationCacheSize {
		cutoff := time.Now().Add(-annotationCacheTTL)
		for k, v := range defaultTrajCache.annotationFieldsCache {
			if v.fetchedAt.Before(cutoff) {
				delete(defaultTrajCache.annotationFieldsCache, k)
			}
		}
		if len(defaultTrajCache.annotationFieldsCache) >= maxAnnotationCacheSize {
			evicted := 0
			for k := range defaultTrajCache.annotationFieldsCache {
				delete(defaultTrajCache.annotationFieldsCache, k)
				evicted++
				if evicted >= maxAnnotationCacheSize/2 {
					break
				}
			}
		}
	}
	entryCopy := parsed
	defaultTrajCache.annotationFieldsCache[cacheKey] = &entryCopy
	defaultTrajCache.annotationFieldsCacheMu.Unlock()
	return parsed
}

func readAnnotationTitle(cascadeID string) string {
	return readAnnotationFields(cascadeID).title
}

var annotationWriteMu sync.Mutex

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	return writeFileAtomicWithSync(path, data, perm, false)
}

func writeFileAtomicSync(path string, data []byte, perm os.FileMode) error {
	return writeFileAtomicWithSync(path, data, perm, true)
}

func writeFileAtomicWithSync(path string, data []byte, perm os.FileMode, syncFile bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if syncFile {
		if err := f.Sync(); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := renameFileAtomic(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func annotationFilePathInDir(baseDir, cascadeID string) string {
	if baseDir != "" {
		return filepath.Join(baseDir, "annotations", cascadeID+".pbtxt")
	}
	return resolveAntigravitySubPath("annotations", cascadeID+".pbtxt")
}

func writeAnnotationTitle(cascadeID, title string) {
	writeAnnotationTitleInDir("", cascadeID, title)
}

func writeAnnotationTitleInDir(baseDir, cascadeID, title string) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) || strings.TrimSpace(title) == "" || title == "未命名会话" {
		return
	}
	p := annotationFilePathInDir(baseDir, cascadeID)
	if p == "" {
		return
	}
	annotationWriteMu.Lock()
	defer annotationWriteMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	b, err := os.ReadFile(p)
	if err != nil {
		content := fmt.Sprintf("title: %q\n", title)
		// SEC-8: 0600 — annotation files contain conversation titles, owner-only.
		_ = writeFileAtomic(p, []byte(content), 0600)
	} else {
		s := string(b)
		if titleRegex.MatchString(s) {
			newContent := titleRegex.ReplaceAllLiteralString(s, fmt.Sprintf("title: %q", title))
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		} else {
			newContent := fmt.Sprintf("title: %q\n%s", title, s)
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		}
	}
	invalidateAnnotationCache(cascadeID)
}

type pbtxtFieldSpan struct {
	start int
	end   int
	val   string
}

func isPbtxtIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func isPbtxtSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isPbtxtBoolVal(v string) bool {
	return v == "true" || v == "false"
}

func isPbtxtPermissionPresetVal(v string) bool {
	const prefix = "AGENT_PERMISSION_PRESET_"
	if !strings.HasPrefix(v, prefix) || len(v) <= len(prefix) {
		return false
	}
	for i := len(prefix); i < len(v); i++ {
		c := v[i]
		if !((c >= 'A' && c <= 'Z') || c == '_') {
			return false
		}
	}
	return true
}

// findPbtxtTopLevelFields locates all top-level scalar fields matching `fieldName: <val>`
// while ignoring quoted string literals, '#' comments, and nested message/list blocks.
func findPbtxtTopLevelFields(s, fieldName string, valPredicate func(string) bool) []pbtxtFieldSpan {
	var spans []pbtxtFieldSpan
	n := len(s)
	depth := 0
	for i := 0; i < n; {
		c := s[i]
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '#' {
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		}
		switch c {
		case '{', '[', '<':
			depth++
			i++
			continue
		case '}', ']', '>':
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if depth == 0 && isPbtxtIdentByte(c) {
			identStart := i
			for i < n && isPbtxtIdentByte(s[i]) {
				i++
			}
			if s[identStart:i] != fieldName {
				continue
			}
			j := i
			for j < n && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
			if j >= n || s[j] != ':' {
				continue
			}
			j++
			for j < n && isPbtxtSpace(s[j]) {
				j++
			}
			valStart := j
			for j < n && isPbtxtIdentByte(s[j]) {
				j++
			}
			val := s[valStart:j]
			if val != "" && (valPredicate == nil || valPredicate(val)) {
				spans = append(spans, pbtxtFieldSpan{start: identStart, end: j, val: val})
				i = j
			}
			continue
		}
		i++
	}
	return spans
}

// findPbtxtTopLevelStringField returns the last top-level quoted string value for `fieldName: "..."`
// while ignoring nested blocks, quoted literals, and '#' comments.
func findPbtxtTopLevelStringField(s, fieldName string) (string, bool) {
	n := len(s)
	depth := 0
	var lastVal string
	found := false
	for i := 0; i < n; {
		c := s[i]
		if c == '"' || c == '\'' {
			quote := c
			i++
			for i < n {
				if s[i] == '\\' {
					i += 2
					continue
				}
				if s[i] == quote {
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '#' {
			for i < n && s[i] != '\n' {
				i++
			}
			continue
		}
		switch c {
		case '{', '[', '<':
			depth++
			i++
			continue
		case '}', ']', '>':
			if depth > 0 {
				depth--
			}
			i++
			continue
		}
		if depth == 0 && isPbtxtIdentByte(c) {
			identStart := i
			for i < n && isPbtxtIdentByte(s[i]) {
				i++
			}
			if s[identStart:i] != fieldName {
				continue
			}
			j := i
			for j < n && (s[j] == ' ' || s[j] == '\t') {
				j++
			}
			if j >= n || s[j] != ':' {
				continue
			}
			j++
			for j < n && isPbtxtSpace(s[j]) {
				j++
			}
			if j >= n || (s[j] != '"' && s[j] != '\'') {
				i = j
				continue
			}
			quote := s[j]
			j++
			valStart := j
			closed := false
			for j < n {
				if s[j] == '\\' {
					j += 2
					continue
				}
				if s[j] == quote {
					closed = true
					break
				}
				j++
			}
			if closed {
				lastVal = unquotePbtxtString(s[valStart:j])
				found = true
				i = j + 1
			} else {
				i = j
			}
			continue
		}
		i++
	}
	return lastVal, found
}

func replacePbtxtTopLevelField(s, fieldName string, valPredicate func(string) bool, replacement string) (string, bool) {
	spans := findPbtxtTopLevelFields(s, fieldName, valPredicate)
	if len(spans) == 0 {
		return s, false
	}
	var sb strings.Builder
	sb.Grow(len(s) + len(replacement))
	prev := 0
	for _, sp := range spans {
		sb.WriteString(s[prev:sp.start])
		sb.WriteString(replacement)
		prev = sp.end
	}
	sb.WriteString(s[prev:])
	return sb.String(), true
}

func removePbtxtTopLevelField(s, fieldName string, valPredicate func(string) bool) (string, bool) {
	spans := findPbtxtTopLevelFields(s, fieldName, valPredicate)
	if len(spans) == 0 {
		return s, false
	}
	var sb strings.Builder
	sb.Grow(len(s))
	prev := 0
	for _, sp := range spans {
		trimmedSeg := strings.TrimRight(s[prev:sp.start], " \t")
		sb.WriteString(trimmedSeg)
		prev = sp.end
		if len(trimmedSeg) == 0 || trimmedSeg[len(trimmedSeg)-1] == '\n' {
			for prev < len(s) && (s[prev] == ' ' || s[prev] == '\t') {
				prev++
			}
			if prev < len(s) && s[prev] == '\r' {
				prev++
			}
			if prev < len(s) && s[prev] == '\n' {
				prev++
			}
		}
	}
	sb.WriteString(s[prev:])
	return sb.String(), true
}

func appendPbtxtTopLevelField(s, fieldEntry string) string {
	base := strings.TrimRight(s, "\r\n")
	if base == "" {
		return fieldEntry + "\n"
	}
	return base + " " + fieldEntry + "\n"
}

func writeAnnotationArchived(cascadeID string, archived bool) {
	writeAnnotationArchivedInDir("", cascadeID, archived)
}

func writeAnnotationArchivedInDir(baseDir, cascadeID string, archived bool) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return
	}
	p := annotationFilePathInDir(baseDir, cascadeID)
	if p == "" {
		return
	}
	annotationWriteMu.Lock()
	defer annotationWriteMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	b, err := os.ReadFile(p)
	archivedStr := fmt.Sprintf("archived:%t", archived)
	if err != nil {
		_ = writeFileAtomic(p, []byte(archivedStr+"\n"), 0600)
	} else {
		s := string(b)
		if newContent, ok := replacePbtxtTopLevelField(s, "archived", isPbtxtBoolVal, archivedStr); ok {
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		} else {
			newContent := appendPbtxtTopLevelField(s, archivedStr)
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		}
	}
	invalidateAnnotationCache(cascadeID)
}

func readAnnotationArchived(cascadeID string) (bool, bool) {
	return readAnnotationArchivedInDirs(nil, cascadeID)
}

func readAnnotationArchivedInDirs(candidates []string, cascadeID string) (bool, bool) {
	f := readAnnotationFieldsInDirs(candidates, cascadeID)
	return f.archived, f.hasArchived
}

func writeAnnotationPinned(cascadeID string, pinned bool) {
	writeAnnotationPinnedInDir("", cascadeID, pinned)
}

func writeAnnotationPinnedInDir(baseDir, cascadeID string, pinned bool) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return
	}
	p := annotationFilePathInDir(baseDir, cascadeID)
	if p == "" {
		return
	}
	annotationWriteMu.Lock()
	defer annotationWriteMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	b, err := os.ReadFile(p)
	pinnedStr := fmt.Sprintf("pinned:%t", pinned)
	if err != nil {
		// SEC-8: 0600 — annotation files contain conversation metadata, owner-only.
		_ = writeFileAtomic(p, []byte(pinnedStr+"\n"), 0600)
	} else {
		s := string(b)
		if newContent, ok := replacePbtxtTopLevelField(s, "pinned", isPbtxtBoolVal, pinnedStr); ok {
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		} else {
			newContent := appendPbtxtTopLevelField(s, pinnedStr)
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		}
	}
	invalidateAnnotationCache(cascadeID)
}

func readAnnotationPinned(cascadeID string) (bool, bool) {
	return readAnnotationPinnedInDirs(nil, cascadeID)
}

func readAnnotationPinnedInDirs(candidates []string, cascadeID string) (bool, bool) {
	f := readAnnotationFieldsInDirs(candidates, cascadeID)
	return f.pinned, f.hasPinned
}

func writeAnnotationStarred(cascadeID string, starred bool) {
	writeAnnotationStarredInDir("", cascadeID, starred)
}

func writeAnnotationStarredInDir(baseDir, cascadeID string, starred bool) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return
	}
	p := annotationFilePathInDir(baseDir, cascadeID)
	if p == "" {
		return
	}
	annotationWriteMu.Lock()
	defer annotationWriteMu.Unlock()
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	b, err := os.ReadFile(p)
	starredStr := fmt.Sprintf("starred:%t", starred)
	if err != nil {
		_ = writeFileAtomic(p, []byte(starredStr+"\n"), 0600)
	} else {
		s := string(b)
		if newContent, ok := replacePbtxtTopLevelField(s, "starred", isPbtxtBoolVal, starredStr); ok {
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		} else {
			newContent := appendPbtxtTopLevelField(s, starredStr)
			_ = writeFileAtomic(p, []byte(newContent), 0600)
		}
	}
	invalidateAnnotationCache(cascadeID)
}

func readAnnotationStarred(cascadeID string) (bool, bool) {
	f := readAnnotationFields(cascadeID)
	return f.starred, f.hasStarred
}

func readAnnotationReadState(cascadeID string) (lastView time.Time, hasLastView bool, markedUnread bool, hasMarkedUnread bool) {
	return readAnnotationReadStateInDirs(nil, cascadeID)
}

func readAnnotationReadStateInDirs(candidates []string, cascadeID string) (lastView time.Time, hasLastView bool, markedUnread bool, hasMarkedUnread bool) {
	f := readAnnotationFieldsInDirs(candidates, cascadeID)
	return f.lastUserViewTime, f.hasLastUserViewTime, f.markedAsUnread, f.hasMarkedAsUnread
}

// overlayDiskReadStateInDirs applies strictly newer last_user_view_time (and matching cleared
// marked_as_unread=false) from local annotations/<id>.pbtxt onto summary map s without mutating
// any shared upstream annotations map in place.
func overlayDiskReadStateInDirs(candidates []string, id string, s map[string]interface{}) {
	if s == nil {
		return
	}
	diskView, hasDiskView, diskMarked, hasDiskMarked := readAnnotationReadStateInDirs(candidates, id)
	if !hasDiskView && !hasDiskMarked {
		return
	}
	ann, _ := s["annotations"].(map[string]interface{})
	var summaryView time.Time
	hasSummaryView := false
	if ann != nil {
		if uvStr, _ := ann["lastUserViewTime"].(string); strings.TrimSpace(uvStr) != "" {
			if parsed, err := parseTime(uvStr); err == nil && !parsed.IsZero() {
				summaryView = parsed
				hasSummaryView = true
			}
		}
	}

	needViewUpdate := hasDiskView && (!hasSummaryView || diskView.After(summaryView))
	needClearUnread := (hasDiskMarked || hasDiskView) && !diskMarked && ann != nil && ann["markedAsUnread"] == true &&
		(!hasSummaryView || (hasDiskView && !summaryView.After(diskView)))
	needSetUnread := hasDiskMarked && diskMarked && (ann == nil || ann["markedAsUnread"] != true) &&
		(!hasSummaryView || (hasDiskView && !summaryView.After(diskView)))

	if !needViewUpdate && !needClearUnread && !needSetUnread {
		return
	}
	cpAnn := make(map[string]interface{}, len(ann)+2)
	for k, v := range ann {
		cpAnn[k] = v
	}
	if needViewUpdate {
		cpAnn["lastUserViewTime"] = diskView.UTC().Format("2006-01-02T15:04:05.999Z")
	}
	if needClearUnread {
		cpAnn["markedAsUnread"] = false
	} else if needSetUnread {
		cpAnn["markedAsUnread"] = true
	}
	s["annotations"] = cpAnn
}

func readAnnotationPermissionPreset(cascadeID string) string {
	return readAnnotationFields(cascadeID).permissionPreset
}

func readAnnotationPermissionPresetInDir(baseDir, cascadeID string) string {
	baseDir = strings.TrimSpace(baseDir)
	if baseDir == "" {
		return readAnnotationFields(cascadeID).permissionPreset
	}
	return readAnnotationFieldsInDirs([]string{baseDir}, cascadeID).permissionPreset
}

func writeAnnotationPermissionPreset(cascadeID, upPreset string) {
	writeAnnotationPermissionPresetInDir("", cascadeID, upPreset)
}

func writeAnnotationPermissionPresetInDir(baseDir, cascadeID, upPreset string) {
	if cascadeID == "" || !cascadeIDRe.MatchString(cascadeID) {
		return
	}
	p := annotationFilePathInDir(baseDir, cascadeID)
	if p == "" {
		return
	}
	annotationWriteMu.Lock()
	defer annotationWriteMu.Unlock()
	defer invalidateAnnotationCache(cascadeID)
	trimmed := strings.TrimSpace(upPreset)
	clearField := trimmed == "" || strings.EqualFold(trimmed, "AGENT_PERMISSION_PRESET_UNSPECIFIED")
	b, err := os.ReadFile(p)
	if clearField {
		if err != nil {
			return
		}
		s := string(b)
		cleaned, ok := removePbtxtTopLevelField(s, "permission_preset", isPbtxtPermissionPresetVal)
		if !ok {
			return
		}
		cleaned = strings.TrimSpace(cleaned)
		if cleaned != "" {
			cleaned += "\n"
		}
		_ = writeFileAtomic(p, []byte(cleaned), 0600)
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0700)
	entry := "permission_preset:" + trimmed
	if err != nil {
		_ = writeFileAtomic(p, []byte(entry+"\n"), 0600)
		return
	}
	s := string(b)
	if newContent, ok := replacePbtxtTopLevelField(s, "permission_preset", isPbtxtPermissionPresetVal, entry); ok {
		if !strings.HasSuffix(newContent, "\n") {
			newContent += "\n"
		}
		_ = writeFileAtomic(p, []byte(newContent), 0600)
		return
	}
	newContent := appendPbtxtTopLevelField(s, entry)
	_ = writeFileAtomic(p, []byte(newContent), 0600)
}
