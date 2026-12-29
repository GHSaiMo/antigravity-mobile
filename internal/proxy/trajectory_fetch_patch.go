package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/config"
)

const (
	// watcherTailPatchMinSteps 避免对短会话走尾部增量拉取（短会话全量拉取本身极轻量）。
	watcherTailPatchMinSteps = 16
	// watcherTailPatchOverlap 尾部至少重叠拉取最后 4 步，确保正在就地更新的尾部步骤变化立即生效。
	watcherTailPatchOverlap = 4
	// watcherTailPatchMinSkippedPrefix 至少能跳过 8 步已完成前缀时才启用尾部增量拉取，否则直接全量拉取。
	watcherTailPatchMinSkippedPrefix = 8
	// watcherTailPatchMaxFullAge 距上次全量拉取超过 30 秒时强制重新全量拉取，确保标题、注解与历史元数据定期对齐。
	watcherTailPatchMaxFullAge = 30 * time.Second
)

type watcherTailPatchHint struct {
	enabled       bool
	summaryStatus string
	summarySteps  int
}

// isTerminalStepStatus 判断步骤是否已处于终态。
// 任何非终态（RUNNING/PENDING/GENERATING/WAITING/空值或未知状态）都会拉回增量起始偏移，避免漏掉中途状态变化。
func isTerminalStepStatus(status string) bool {
	switch status {
	case "CORTEX_STEP_STATUS_DONE",
		"CORTEX_STEP_STATUS_ERROR",
		"CORTEX_STEP_STATUS_CANCELED",
		"CORTEX_STEP_STATUS_INTERRUPTED",
		"CORTEX_STEP_STATUS_CLEARED":
		return true
	default:
		return false
	}
}

// watcherTailPatchStartIndex 计算稳态 RUNNING 会话安全的尾部增量起始索引：
// 取「最早的非终态步骤索引」与「len(steps)-watcherTailPatchOverlap」的较小值；
// 若起点自身尚未终态且前面存在已终态步骤，额外往前带 1 步作为不可变锚点，用于检测等长回滚/重写。
func watcherTailPatchStartIndex(steps []TrajectoryStep) int {
	n := len(steps)
	if n <= watcherTailPatchOverlap {
		return 0
	}
	start := n - watcherTailPatchOverlap
	for i := 0; i < start; i++ {
		if !isTerminalStepStatus(steps[i].Status) {
			start = i
			break
		}
	}
	if start > 0 && !isTerminalStepStatus(steps[start].Status) {
		start--
	}
	return start
}

// stepsShareImmutableIdentity 校验重叠区中原本已处于终态的步骤是否与新拉回的同索引步骤一致，
// 用于识别外部「回滚后重新生成至相同或更长步数」导致的跨历史拼接风险。
func stepsShareImmutableIdentity(prev, cur TrajectoryStep) bool {
	if prev.Type != cur.Type {
		return false
	}
	if !isTerminalStepStatus(cur.Status) || prev.Status != cur.Status {
		return false
	}
	if prev.Metadata.CreatedAt != "" && cur.Metadata.CreatedAt != "" && prev.Metadata.CreatedAt != cur.Metadata.CreatedAt {
		return false
	}
	if prev.Metadata.ToolCall != nil && cur.Metadata.ToolCall != nil {
		if prev.Metadata.ToolCall.ID != "" && cur.Metadata.ToolCall.ID != "" && prev.Metadata.ToolCall.ID != cur.Metadata.ToolCall.ID {
			return false
		}
	}
	if prev.ToolCall != nil && cur.ToolCall != nil {
		if prev.ToolCall.ID != "" && cur.ToolCall.ID != "" && prev.ToolCall.ID != cur.ToolCall.ID {
			return false
		}
	}
	if prev.UserInput != nil && cur.UserInput != nil && prev.UserInput.UserResponse != cur.UserInput.UserResponse {
		return false
	}
	return true
}

// tryIncrementalTrajectoryPatch attempts to refresh a cached trajectory by fetching ONLY the
// dirty tail steps [dirtyFrom:] via GetCascadeTrajectorySteps either when StreamAgentStateUpdates
// announced a non-shrinking stepsUpdate (totalLength >= cachedLen, dirtyFromIdx > 0), or when
// the background Watcher polls a steady-state RUNNING session with a recent full-fetch baseline.
// Returns (nil, false) whenever a full GetCascadeTrajectory fetch is safer (shrink/revert/gap/error).
func (p *Proxy) tryIncrementalTrajectoryPatch(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	maxBytes int64,
	gen uint64,
	hint watcherTailPatchHint,
) (*upstreamTrajectoryResp, bool) {
	if port <= 0 || cascadeID == "" || isCascadeRecentlyMutated(cascadeID) {
		return nil, false
	}

	defaultTrajCache.trajCacheMu.RLock()
	cached, ok := defaultTrajCache.trajCache[cascadeID]
	if !ok || cached == nil || cached.port != port || cached.data == nil {
		defaultTrajCache.trajCacheMu.RUnlock()
		return nil, false
	}
	prevEntry := cached
	prevData := cached.data
	prevLen := len(prevData.Trajectory.Steps)
	dirtyFrom := cached.dirtyFromIdx
	expectedTotal := cached.expectedTotalSteps
	startDirtySeq := cached.dirtySeq
	liveStatus := cached.liveStatus
	prevSpeculative := cached.watcherSpeculative
	prevLastFullFetchedAt := cached.lastFullFetchedAt
	if prevLastFullFetchedAt.IsZero() {
		prevLastFullFetchedAt = cached.fetchedAt
	}
	prevStepHashes := cached.stepHashes
	prevLightHashes := cached.stepLightHashes
	prevParseCache := cached.parseCache
	defaultTrajCache.trajCacheMu.RUnlock()

	if prevLen == 0 {
		return nil, false
	}
	// 普通权威调用方绝不基于 Watcher 推测缓存做增量拼装，直接回退全量拉取。
	if prevSpeculative && !hint.enabled {
		return nil, false
	}

	// Watcher 路径无论是否命中流式 dirtyFromIdx，都先执行 30s 全量对齐上限与摘要步数缩水检查，
	// 防止持续到来的辅助帧无限推迟元数据与完整状态对齐。
	if hint.enabled {
		if hint.summaryStatus != "CASCADE_RUN_STATUS_RUNNING" || p.IsCloudCascade(cascadeID) {
			return nil, false
		}
		if prevLastFullFetchedAt.IsZero() || time.Since(prevLastFullFetchedAt) >= watcherTailPatchMaxFullAge {
			return nil, false
		}
		if hint.summarySteps > 0 && hint.summarySteps < prevLen {
			return nil, false
		}
		if hint.summarySteps > expectedTotal {
			expectedTotal = hint.summarySteps
		}
	}

	isWatcherSpeculative := prevSpeculative || hint.enabled
	fallbackStatus := liveStatus
	if dirtyFrom > 0 && dirtyFrom <= prevLen {
		if expectedTotal > 0 && expectedTotal < prevLen {
			return nil, false
		}
		if hint.enabled {
			// Watcher 路径即便是从流式 dirtyFromIdx 出发，也要确保至少包含 1 个已终态锚点步骤
			// （解决 dirtyFrom==prevLen 或重叠区全是未终态步骤导致身份校验跳空的问题）。
			for dirtyFrom > 0 && (dirtyFrom >= prevLen || !isTerminalStepStatus(prevData.Trajectory.Steps[dirtyFrom].Status)) {
				dirtyFrom--
			}
			if dirtyFrom < watcherTailPatchMinSkippedPrefix || dirtyFrom >= prevLen || !isTerminalStepStatus(prevData.Trajectory.Steps[dirtyFrom].Status) {
				return nil, false
			}
			if fallbackStatus == "" {
				fallbackStatus = hint.summaryStatus
			}
		}
	} else if dirtyFrom == trajDirtyClean && hint.enabled {
		if prevLen < watcherTailPatchMinSteps {
			return nil, false
		}
		tailFrom := watcherTailPatchStartIndex(prevData.Trajectory.Steps)
		if tailFrom < watcherTailPatchMinSkippedPrefix || tailFrom >= prevLen || !isTerminalStepStatus(prevData.Trajectory.Steps[tailFrom].Status) {
			return nil, false
		}
		dirtyFrom = tailFrom
		if fallbackStatus == "" {
			fallbackStatus = hint.summaryStatus
		}
	} else {
		return nil, false
	}

	tailSteps, err := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, dirtyFrom, port, token, maxBytes, "")
	if err != nil {
		if ctx.Err() != nil {
			return nil, false
		}
		fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, dirtyFrom, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
		if fbErr != nil {
			return nil, false
		}
		tailSteps = fbSteps
	}

	// Page any remaining tail steps if expectedTotal exceeds one GetCascadeTrajectorySteps page.
	targetTotal := expectedTotal
	if targetTotal < prevLen {
		targetTotal = prevLen
	}
	for page := 0; page < maxTrajectoryStepPages && dirtyFrom+len(tailSteps) < targetTotal; page++ {
		nextOff := dirtyFrom + len(tailSteps)
		more, moreErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, nextOff, port, token, maxBytes, "")
		if moreErr != nil || len(more) == 0 {
			if ctx.Err() != nil {
				return nil, false
			}
			fbMore, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, nextOff, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
			if fbErr != nil || len(fbMore) == 0 {
				break
			}
			more = fbMore
		}
		tailSteps = append(tailSteps, more...)
	}

	newTotal := dirtyFrom + len(tailSteps)
	if newTotal < prevLen || (expectedTotal > 0 && newTotal < expectedTotal) {
		// Upstream shrank, reverted, or returned fewer steps than expected -> fall back to full fetch.
		return nil, false
	}

	// 推测性尾部增量拼装前，校验重叠区内原有终态步骤的不可变身份，防止外部等长回滚重写造成跨历史拼接。
	if isWatcherSpeculative {
		for idx := dirtyFrom; idx < prevLen; idx++ {
			prevStep := prevData.Trajectory.Steps[idx]
			if !isTerminalStepStatus(prevStep.Status) {
				continue
			}
			if !stepsShareImmutableIdentity(prevStep, tailSteps[idx-dirtyFrom]) {
				return nil, false
			}
		}
	}

	mergedSteps := make([]TrajectoryStep, newTotal)
	copy(mergedSteps[:dirtyFrom], prevData.Trajectory.Steps[:dirtyFrom])
	copy(mergedSteps[dirtyFrom:], tailSteps)

	nextData := *prevData
	nextData.Trajectory.Steps = mergedSteps
	nextData.NumTotalSteps = newTotal
	if st := p.agentStateHub.LiveStatus(cascadeID); st != "" {
		nextData.Status = st
	} else if fallbackStatus != "" {
		nextData.Status = fallbackStatus
	}

	reusePrefix := dirtyFrom
	if len(prevStepHashes) < reusePrefix {
		reusePrefix = 0
	}
	nextStepHashes := computeStepHashesIncremental(mergedSteps, prevStepHashes, reusePrefix)
	lightReuse := dirtyFrom
	if len(prevLightHashes) < lightReuse {
		lightReuse = 0
	}
	nextLightHashes := computeStepLightHashesIncremental(mergedSteps, prevLightHashes, lightReuse)

	defaultTrajCache.trajCacheMu.Lock()
	if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
		cur := defaultTrajCache.trajCache[cascadeID]
		// 推测性 Watcher 尾部补丁绝不覆盖飞行期间已经被权威全量或并发流更新替换掉的缓存条目；
		// 若已有更新的权威快照落入缓存则直接返回该权威快照，避免把过期 nextData 写入 SummaryEnrichmentStore。
		if isWatcherSpeculative && (cur != prevEntry || cur.dirtySeq != startDirtySeq) {
			if cur != nil && cur != prevEntry && cur.data != nil && cur.port == port && !cur.watcherSpeculative && cur.dirtyFromIdx == trajDirtyClean {
				newerData := cur.data
				defaultTrajCache.trajCacheMu.Unlock()
				return newerData, true
			}
			defaultTrajCache.trajCacheMu.Unlock()
			return nil, false
		}
		now := time.Now()
		nextFetchedAt := now
		nextDirty := trajDirtyClean
		nextDirtySeq := startDirtySeq
		nextExpected := newTotal
		nextLiveStatus := liveStatus
		if cur != nil && cur.dirtySeq != startDirtySeq {
			// Another StreamAgentStateUpdates frame arrived while our tail patch was in flight:
			// keep the entry marked stale so the next wakeup picks up the concurrent update.
			nextFetchedAt = time.Time{}
			nextDirty = cur.dirtyFromIdx
			nextDirtySeq = cur.dirtySeq
			if cur.expectedTotalSteps > nextExpected {
				nextExpected = cur.expectedTotalSteps
			}
			if cur.liveStatus != "" {
				nextLiveStatus = cur.liveStatus
			}
		}
		entry := &trajectoryCacheEntry{
			fetchedAt:          nextFetchedAt,
			lastFullFetchedAt:  prevLastFullFetchedAt,
			watcherSpeculative: isWatcherSpeculative,
			port:               port,
			data:               &nextData,
			rawJSON:            nil,
			dirtyFromIdx:       nextDirty,
			dirtySeq:           nextDirtySeq,
			expectedTotalSteps: nextExpected,
			liveStatus:         nextLiveStatus,
			stepHashes:         nextStepHashes,
			stepLightHashes:    nextLightHashes,
			parseCache:         prevParseCache,
		}
		entry.touch(now)
		entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
		defaultTrajCache.trajCache[cascadeID] = entry
		defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
	} else if isWatcherSpeculative {
		// 飞行期间发生过 ClearTrajectoryCache（gen 已变），放弃陈旧推测结果，回退权威通道重拉。
		defaultTrajCache.trajCacheMu.Unlock()
		return nil, false
	}
	defaultTrajCache.trajCacheMu.Unlock()

	return &nextData, true
}

func (p *Proxy) fetchUpstreamTrajectoryUncached(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	defaultTrajCache.trajCacheMu.RLock()
	gen := defaultTrajCache.cascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.RUnlock()
	return p.fetchUpstreamTrajectoryUncachedWithGen(ctx, cascadeID, port, token, gen)
}

func (p *Proxy) fetchUpstreamTrajectoryUncachedWithGen(ctx context.Context, cascadeID string, port int, token string, gen uint64) (*upstreamTrajectoryResp, error) {
	if ctx == nil {
		ctx = context.Background()
	}

	maxBytes := effectiveMaxUpstreamTrajectoryBytes()

	// Phase 2 (#9.1): When StreamAgentStateUpdates gave us a valid dirty step bound on a warm cache
	// entry, tail-patch [dirtyFromIdx:] via GetCascadeTrajectorySteps instead of transferring the
	// entire multi-MB trajectory. Falls back transparently to full fetch on shrink/revert/gap/error.
	if patched, ok := p.tryIncrementalTrajectoryPatch(ctx, cascadeID, port, token, maxBytes, gen, watcherTailPatchHint{}); ok {
		return patched, nil
	}

	return p.fetchUpstreamTrajectoryFullUncachedWithGen(ctx, cascadeID, port, token, gen)
}

func (p *Proxy) fetchUpstreamTrajectoryFullUncached(ctx context.Context, cascadeID string, port int, token string) (*upstreamTrajectoryResp, error) {
	defaultTrajCache.trajCacheMu.RLock()
	gen := defaultTrajCache.cascadeGenLocked(cascadeID)
	defaultTrajCache.trajCacheMu.RUnlock()
	return p.fetchUpstreamTrajectoryFullUncachedWithGen(ctx, cascadeID, port, token, gen)
}

func (p *Proxy) fetchUpstreamTrajectoryFullUncachedWithGen(ctx context.Context, cascadeID string, port int, token string, gen uint64) (*upstreamTrajectoryResp, error) {

	if ctx == nil {
		ctx = context.Background()
	}

	maxBytes := effectiveMaxUpstreamTrajectoryBytes()
	rawCacheLimit := maxRawTrajectoryCacheBytes
	if rawCacheLimit > maxBytes {
		rawCacheLimit = maxBytes
	}

	// Cloud conversations do not implement GetCascadeTrajectory on cloudproxy (501);
	// go straight to GetConversationMetadata + GetCascadeTrajectorySteps when already known cloud.
	if p.IsCloudCascade(cascadeID) {
		return p.fetchCloudTrajectoryFallback(ctx, cascadeID, port, token, maxBytes, rawCacheLimit, gen)
	}

	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)
	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectory")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:   "loading_trajectory",
		Percent: 22,
	})

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		if isCloudTrajectoryUnimplementedErr(resp.StatusCode, b) {
			p.NoteCloudCascade(cascadeID, "")
			return p.fetchCloudTrajectoryFallback(ctx, cascadeID, port, token, maxBytes, rawCacheLimit, gen)
		}
		msg := fmt.Sprintf("upstream returned %d: %s", resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}

	var reader io.Reader = resp.Body
	isGzip := strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip")
	if isGzip {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	var data upstreamTrajectoryResp
	var preservedRaw []byte
	var bytesLoaded int64

	// 未压缩响应且已知 ContentLength 超过原始缓存上限时直接流式解码，跳过 rawBuf 预读与缓冲分配。
	if !isGzip && resp.ContentLength > rawCacheLimit {
		if resp.ContentLength > maxBytes {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}
		defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
			Stage:       "loading_trajectory",
			Percent:     42,
			BytesLoaded: resp.ContentLength,
		})
		cr := &limitedCountingReader{r: reader, limit: maxBytes}
		decodeErr := decodeUpstreamTrajectoryStreaming(cr, &data)
		if cr.exceeded || errors.Is(decodeErr, errUpstreamTrajectoryTooLarge) {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}
		if decodeErr != nil {
			return nil, fmt.Errorf("failed to decode upstream response: %w", decodeErr)
		}
		bytesLoaded = cr.read
	} else {
		rawBuf := GetHugeBuffer()
		defer PutHugeBuffer(rawBuf)
		if _, err := readUpToLimit(rawBuf, reader, rawCacheLimit); err != nil {
			return nil, fmt.Errorf("failed to read upstream response: %w", err)
		}

		// 在栈上探测是否还有超过 rawCacheLimit 的第 1 字节，避免 rawBuf 在 2 MiB 边界翻倍扩至 >4 MiB 被对象池丢弃。
		var extra [1]byte
		hasOverflow := false
		if int64(rawBuf.Len()) == rawCacheLimit {
			b, ok, extraErr := readOneByte(reader)
			if extraErr != nil {
				return nil, fmt.Errorf("failed to read upstream response: %w", extraErr)
			}
			if ok {
				extra[0] = b
				hasOverflow = true
			}
		}

		peekedBytes := int64(rawBuf.Len())
		if hasOverflow {
			peekedBytes++
		}
		if peekedBytes > maxBytes {
			return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
		}

		defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
			Stage:       "loading_trajectory",
			Percent:     42,
			BytesLoaded: peekedBytes,
		})

		if !hasOverflow {
			if err := json.Unmarshal(rawBuf.Bytes(), &data); err != nil {
				return nil, fmt.Errorf("failed to decode upstream response: %w", err)
			}
			if rawBuf.Len() > 0 {
				preservedRaw = make([]byte, rawBuf.Len())
				copy(preservedRaw, rawBuf.Bytes())
			}
			compactTrajectoryMedia(&data)
			bytesLoaded = peekedBytes
		} else {
			// Response exceeds raw cache ceiling: stream-decode step by step directly
			// from the remaining HTTP response body without buffering the full payload in memory.
			combined := io.MultiReader(bytes.NewReader(rawBuf.Bytes()), bytes.NewReader(extra[:]), reader)
			cr := &limitedCountingReader{r: combined, limit: maxBytes}
			decodeErr := decodeUpstreamTrajectoryStreaming(cr, &data)
			if cr.exceeded || errors.Is(decodeErr, errUpstreamTrajectoryTooLarge) {
				return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
			}
			if decodeErr != nil {
				return nil, fmt.Errorf("failed to decode upstream response: %w", decodeErr)
			}
			bytesLoaded = cr.read
		}
	}

	if strings.TrimSpace(data.Trajectory.CascadeID) == "" && strings.TrimSpace(cascadeID) != "" {
		data.Trajectory.CascadeID = cascadeID
	}

	defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
		Stage:         "loading_trajectory",
		Percent:       56,
		LoadedSteps:   len(data.Trajectory.Steps),
		ExpectedSteps: data.NumTotalSteps,
		BytesLoaded:   bytesLoaded,
	})

	cacheComplete := true
	if data.NumTotalSteps > len(data.Trajectory.Steps) {
		fetchedTail, tailErr := p.fetchRemainingTrajectorySteps(ctx, cascadeID, port, token, &data, maxBytes)
		if fetchedTail {
			// Tail steps were stitched in-memory, so preservedRaw no longer matches data.Trajectory.Steps.
			preservedRaw = nil
		}
		if tailErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			slog.Warn("[Proxy] Failed to page remaining trajectory steps; returning partial snapshot without caching",
				"cascadeId", shortCascadeID(cascadeID),
				"gotSteps", len(data.Trajectory.Steps),
				"numTotalSteps", data.NumTotalSteps,
				"err", tailErr)
			cacheComplete = false
		} else if data.NumTotalSteps > len(data.Trajectory.Steps) {
			// Upstream returned fewer steps than announced even after paging (e.g. concurrent revert or page cap);
			// avoid pinning a truncated snapshot in trajCache for 60s.
			preservedRaw = nil
			cacheComplete = false
		}
	}

	if cacheComplete {
		stepHashes := computeStepHashesIncremental(data.Trajectory.Steps, nil, 0)
		stepLightHashes := computeStepLightHashesIncremental(data.Trajectory.Steps, nil, 0)
		defaultTrajCache.trajCacheMu.Lock()
		if defaultTrajCache.cascadeGenLocked(cascadeID) == gen {
			var prevParseCache *stepParseCache
			if prev, ok := defaultTrajCache.trajCache[cascadeID]; ok && prev != nil {
				prevParseCache = prev.parseCache
			}
			now := time.Now()
			entry := &trajectoryCacheEntry{
				fetchedAt:          now,
				lastFullFetchedAt:  now,
				port:               port,
				data:               &data,
				rawJSON:            preservedRaw,
				dirtyFromIdx:       trajDirtyClean,
				expectedTotalSteps: len(data.Trajectory.Steps),
				stepHashes:         stepHashes,
				stepLightHashes:    stepLightHashes,
				parseCache:         prevParseCache,
			}
			entry.touch(now)
			entry.estimatedBytes = estimateTrajectoryEntryBytes(entry)
			defaultTrajCache.trajCache[cascadeID] = entry
			defaultTrajCache.evictTrajCacheLockedKeep(cascadeID)
		}
		defaultTrajCache.trajCacheMu.Unlock()
	}

	wasEvicted := ClearExternallyEvictedCascade(cascadeID)
	p.noteLiveCascadeObserved(cascadeID, port, wasEvicted, &data)
	return &data, nil
}

// Allow paging up to 256 RPC pages (~50k+ steps at ~200 steps/page) so 14k+ step
// sessions are not silently truncated at ~12.8k steps, while still guarding against loops.
const maxTrajectoryStepPages = 256

// decodeUpstreamTrajectoryStepsStreaming decodes a GetCascadeTrajectorySteps JSON payload
// incrementally, compacting inline media per step without buffering huge responses in memory.
func decodeUpstreamTrajectoryStepsStreaming(r io.Reader) ([]TrajectoryStep, error) {
	br := getJSONStreamReader(r)
	defer putJSONStreamReader(br)

	keyBuf := GetSmallBuffer()
	defer PutSmallBuffer(keyBuf)
	valBuf := GetLargeBuffer()
	defer PutLargeBuffer(valBuf)

	s := newJSONStreamScanner(br)
	b, err := s.nextNonSpace()
	if err != nil {
		return nil, err
	}
	if b == 'n' {
		if err := s.scanLiteralRest("ull", nil); err != nil {
			return nil, err
		}
		return nil, s.expectEOF()
	}
	if b != '{' {
		return nil, fmt.Errorf("expected top-level JSON object, got %q", b)
	}

	nb, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, io.ErrUnexpectedEOF
		}
		return nil, err
	}
	if nb == '}' {
		return nil, s.expectEOF()
	}

	const topDepth = 1
	var steps []TrajectoryStep
	for {
		if nb != '"' {
			return nil, fmt.Errorf("expected JSON object key, got %q", nb)
		}
		rawKey, escKey, isEscaped, truncated, err := s.readObjectKey(keyBuf)
		if err != nil {
			return nil, err
		}

		isStepsKey := false
		if !truncated {
			if !isEscaped {
				isStepsKey = string(rawKey) == "steps" || strings.EqualFold(string(rawKey), "steps")
			} else {
				isStepsKey = escKey == "steps" || strings.EqualFold(escKey, "steps")
			}
		}

		if isStepsKey {
			if err := decodeTrajectoryStepsArray(&s, valBuf, &steps, 0, topDepth); err != nil {
				return nil, err
			}
		} else {
			if err := s.skipValue(topDepth); err != nil {
				return nil, err
			}
		}

		sep, err := s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
		if sep == '}' {
			return steps, s.expectEOF()
		}
		if sep != ',' {
			return nil, fmt.Errorf("expected ',' or '}', got %q", sep)
		}
		nb, err = s.nextNonSpace()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil, io.ErrUnexpectedEOF
			}
			return nil, err
		}
	}
}

func (p *Proxy) fetchUpstreamTrajectoryStepsPage(
	ctx context.Context,
	cascadeID string,
	stepOffset int,
	port int,
	token string,
	maxBytes int64,
	trajectoryVerbosity string,
) ([]TrajectoryStep, error) {
	buf := GetSmallBuffer()
	buf.WriteString(`{"cascadeId":`)
	buf.WriteString(strconv.Quote(cascadeID))
	buf.WriteString(`,"stepOffset":`)
	buf.WriteString(strconv.Itoa(stepOffset))
	if trajectoryVerbosity != "" {
		buf.WriteString(`,"trajectoryVerbosity":`)
		buf.WriteString(strconv.Quote(trajectoryVerbosity))
	}
	buf.WriteString(`}`)
	payload := append([]byte(nil), buf.Bytes()...)
	PutSmallBuffer(buf)

	url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectorySteps")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}

	resp, err := p.trajectoryHTTPClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		msg := fmt.Sprintf("GetCascadeTrajectorySteps(offset=%d) returned %d: %s", stepOffset, resp.StatusCode, string(b))
		if isUpstreamNotFoundResponse(resp.StatusCode, b) {
			return nil, &upstreamNotFoundError{msg: msg}
		}
		return nil, errors.New(msg)
	}

	var reader io.Reader = resp.Body
	if strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip") {
		gzReader, err := GetGzipReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip reader failed: %w", err)
		}
		defer PutGzipReader(gzReader)
		reader = gzReader
	}

	cr := &limitedCountingReader{r: reader, limit: maxBytes}
	steps, err := decodeUpstreamTrajectoryStepsStreaming(cr)
	if cr.exceeded || errors.Is(err, errUpstreamTrajectoryTooLarge) {
		return nil, fmt.Errorf("%w (%s)", errUpstreamTrajectoryTooLarge, formatByteLimit(maxBytes))
	}
	if err != nil {
		return nil, fmt.Errorf("failed to decode GetCascadeTrajectorySteps(offset=%d): %w", stepOffset, err)
	}
	return steps, nil
}

// fetchRemainingTrajectorySteps pages in trailing steps omitted when upstream GetCascadeTrajectory
// truncates trajectory.steps due to its per-RPC payload budget (e.g. sessions containing large
// viewFile.mediaData videos or screenshots where len(steps) < numTotalSteps).
func (p *Proxy) fetchRemainingTrajectorySteps(
	ctx context.Context,
	cascadeID string,
	port int,
	token string,
	data *upstreamTrajectoryResp,
	maxBytes int64,
) (fetched bool, err error) {
	for page := 0; page < maxTrajectoryStepPages && len(data.Trajectory.Steps) < data.NumTotalSteps; page++ {
		offset := len(data.Trajectory.Steps)
		pageSteps, pageErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "")
		if pageErr != nil || len(pageSteps) == 0 {
			if ctx.Err() != nil {
				return fetched, ctx.Err()
			}
			// If a single step embeds an oversized media blob causing default verbosity to fail or
			// yield 0 steps, retry this page once with PROD_UI verbosity (strips viewFile.mediaData)
			// so subsequent turns remain visible on mobile clients.
			fbSteps, fbErr := p.fetchUpstreamTrajectoryStepsPage(ctx, cascadeID, offset, port, token, maxBytes, "CLIENT_TRAJECTORY_VERBOSITY_PROD_UI")
			if fbErr == nil && len(fbSteps) > 0 {
				slog.Warn("[Proxy] GetCascadeTrajectorySteps fell back to PROD_UI verbosity for oversized page",
					"cascadeId", shortCascadeID(cascadeID),
					"offset", offset,
					"steps", len(fbSteps),
					"origErr", pageErr)
				pageSteps = fbSteps
				pageErr = nil
			} else if pageErr != nil {
				return fetched, pageErr
			} else {
				break
			}
		}
		data.Trajectory.Steps = append(data.Trajectory.Steps, pageSteps...)
		fetched = true
		pct := 56
		if data.NumTotalSteps > 0 {
			frac := float64(len(data.Trajectory.Steps)) / float64(data.NumTotalSteps)
			if frac > 1 {
				frac = 1
			}
			pct = 56 + int(frac*18)
		}
		defaultTrajectoryProgressHub.publish(cascadeID, TrajectoryFetchProgress{
			Stage:         "paging_steps",
			Percent:       pct,
			LoadedSteps:   len(data.Trajectory.Steps),
			ExpectedSteps: data.NumTotalSteps,
		})
	}
	if len(data.Trajectory.Steps) > data.NumTotalSteps {
		data.NumTotalSteps = len(data.Trajectory.Steps)
	}
	return fetched, nil
}

// ParseTrajectoryDetailsCached returns a shallow copy of cached TrajectoryDetails if rawResp
// matches the cached trajectory entry, avoiding redundant regex/JSON scans across concurrent
// WebSocket stream subscribers, HTTP message polls, and the background Watcher.
func (p *Proxy) ParseTrajectoryDetailsCached(rawResp *upstreamTrajectoryResp) TrajectoryDetails {
	return p.parseTrajectoryDetailsCachedOpts(rawResp, true)
}

func (p *Proxy) parseTrajectoryDetailsCachedOpts(rawResp *upstreamTrajectoryResp, recordEnrichment bool) TrajectoryDetails {
	if rawResp == nil {
		return TrajectoryDetails{}
	}
	cid := rawResp.Trajectory.CascadeID
	sig := rawTrajectorySignature(rawResp)
	var stepHashes []uint64
	var prevParseCache *stepParseCache
	if cid != "" && sig != "" {
		defaultTrajCache.trajCacheMu.RLock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == rawResp {
			if cached.parsed != nil && cached.parsedSig == sig {
				cached.touch(time.Now())
				cp := *cached.parsed
				defaultTrajCache.trajCacheMu.RUnlock()
				procDim, errDim, interDim, attRev := SnapshotAttentionDismiss(cp.CascadeID, cp.TotalSteps)
				cp.ProceedDismissed = cp.CanProceed && procDim
				cp.ErrorDismissed = cp.HasError && errDim
				cp.InteractionDismissed = cp.PendingInteraction != nil && interDim
				cp.AttentionDismissed = cp.ProceedDismissed || cp.ErrorDismissed || cp.InteractionDismissed
				cp.AttentionRev = attRev
				return cp
			}
			stepHashes = cached.stepHashes
			prevParseCache = cached.parseCache
		}
		defaultTrajCache.trajCacheMu.RUnlock()
	}
	if len(stepHashes) != len(rawResp.Trajectory.Steps) && len(rawResp.Trajectory.Steps) > 0 {
		stepHashes = computeStepHashesIncremental(rawResp.Trajectory.Steps, nil, 0)
	}

	details, nextParseCache := p.ParseTrajectoryDetailsWithCache(rawResp, stepHashes, prevParseCache)
	if cid != "" && sig != "" {
		stored := details
		defaultTrajCache.trajCacheMu.Lock()
		if cached, ok := defaultTrajCache.trajCache[cid]; ok && cached != nil && cached.data == rawResp {
			cached.parsedSig = sig
			cached.parsed = &stored
			if len(cached.stepHashes) != len(stepHashes) {
				cached.stepHashes = stepHashes
			}
			if nextParseCache != nil {
				cached.parseCache = nextParseCache
			}
			cached.touch(time.Now())
			cached.estimatedBytes = estimateTrajectoryEntryBytes(cached)
			defaultTrajCache.evictTrajCacheLockedKeep(cid)
		}
		defaultTrajCache.trajCacheMu.Unlock()
		if recordEnrichment && (rawResp.NumTotalSteps > 0 || len(rawResp.Trajectory.Steps) > 0 || details.HasError || details.PendingInteraction != nil) {
			stepCount := rawResp.NumTotalSteps
			if stepCount <= 0 {
				stepCount = len(rawResp.Trajectory.Steps)
			}
			defaultSummaryEnrichment.RecordFromDetails(cid, stepCount, "", rawResp.Status, details, false)
		}
	}
	return details
}

// FetchTrajectoryDetails fetches and parses full trajectory details for a cascade.
func (p *Proxy) FetchTrajectoryDetails(cascadeID string, maxAge time.Duration) (*TrajectoryDetails, error) {
	return p.fetchTrajectoryDetailsWithHintContext(context.Background(), cascadeID, maxAge, watcherTailPatchHint{})
}

// FetchTrajectoryDetailsContext fetches and parses full trajectory details for a cascade,
// honoring caller cancellation/deadlines on upstream RPCs.
func (p *Proxy) FetchTrajectoryDetailsContext(ctx context.Context, cascadeID string, maxAge time.Duration) (*TrajectoryDetails, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	return p.fetchTrajectoryDetailsWithHintContext(ctx, cascadeID, maxAge, watcherTailPatchHint{})
}

// HasActiveSubagentOrSwarm reports whether cascadeID currently has running/waiting subagents
// or actively working Swarm workers according to the cached watcher summary snapshot.
func (p *Proxy) HasActiveSubagentOrSwarm(cascadeID string, maxAge time.Duration) bool {
	if p == nil || strings.TrimSpace(cascadeID) == "" {
		return false
	}
	snap, err := p.FetchWatcherCascadeSnapshot(maxAge, time.Now())
	if err != nil || snap == nil {
		return false
	}
	if snap.RunningSubagents[cascadeID] || snap.WaitingSubagents[cascadeID] {
		return true
	}
	if sw := snap.SwarmStates[cascadeID]; sw != nil && sw.IsActivelyWorking() {
		return true
	}
	return false
}

// FetchTrajectoryDetailsForRunningWatcher 在后台 Watcher 轮询稳态 RUNNING 会话时，
// 优先复用近期全量缓存并通过 GetCascadeTrajectorySteps 增量拉取尾部步骤，
// 避免每 2 秒重复下载整条数 MB 轨迹；若不满足增量前提或上游步数回退，则自动回退全量拉取。
func (p *Proxy) FetchTrajectoryDetailsForRunningWatcher(
	cascadeID string,
	maxAge time.Duration,
	summaryStatus string,
	summarySteps int,
) (*TrajectoryDetails, error) {
	return p.fetchTrajectoryDetailsWithHintContext(context.Background(), cascadeID, maxAge, watcherTailPatchHint{
		enabled:       true,
		summaryStatus: summaryStatus,
		summarySteps:  summarySteps,
	})
}

func (p *Proxy) fetchTrajectoryDetailsWithHintContext(
	ctx context.Context,
	cascadeID string,
	maxAge time.Duration,
	hint watcherTailPatchHint,
) (*TrajectoryDetails, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeHintContext(ctx, cascadeID, port, token, maxAge, hint)
	if err != nil {
		return nil, err
	}
	details := p.ParseTrajectoryDetailsCached(rawResp)
	if details.PendingInteraction == nil {
		var subFrame *subagentFrameView
		if len(details.Subagents) > 0 {
			subFrame = p.newSubagentFrameView()
		} else {
			subFrame = p.newWarmSubagentFrameView(port, token)
		}
		p.attachWaitingSubagentPendingInteraction(ctx, cascadeID, &details, subFrame, port, token)
	}
	if isUntitledPlaceholderTitle(details.Title) {
		if t := p.lookupCascadeTitle(cascadeID, port, token); t != "" {
			details.Title = t
		}
	}
	return &details, nil
}

// WatcherCascadeSnapshot holds root cascade summaries together with active subagent
// and live Swarm activity state used by the background Watcher.
type WatcherCascadeSnapshot struct {
	Summaries        map[string]map[string]interface{}
	RunningSubagents map[string]bool
	WaitingSubagents map[string]bool
	SwarmStates      map[string]*SwarmActivityState
	ArchivedIDs      map[string]bool
	SideQuestionIDs  map[string]bool
}

func summaryFieldBool(s map[string]interface{}, key string) bool {
	if s == nil {
		return false
	}
	v, ok := s[key]
	if !ok || v == nil {
		return false
	}
	if b, ok := v.(bool); ok {
		return b
	}
	return false
}

func summaryFieldInt(s map[string]interface{}, key string) int {
	if s == nil {
		return 0
	}
	switch n := s[key].(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return 0
	}
}

const (
	staleSubagentBusyMaxAge    = 6 * time.Hour
	staleSubagentRunningMaxAge = 12 * time.Hour
)

func isSubagentBusyFresh(status string, modTime, now time.Time) bool {
	if modTime.IsZero() || now.IsZero() {
		return true
	}
	if status == "CASCADE_RUN_STATUS_RUNNING" {
		return now.Sub(modTime) <= staleSubagentRunningMaxAge
	}
	return now.Sub(modTime) <= staleSubagentBusyMaxAge
}

func summaryHasPendingAsyncWork(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	return summaryFieldBool(s, "notFullyIdle") ||
		summaryFieldInt(s, "backgroundTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningTasks") ||
		summaryFieldInt(s, "runningTaskCount") > 0 ||
		summaryFieldBool(s, "hasRunningSubagents")
}

func parseSummaryModTime(s map[string]interface{}) time.Time {
	if s == nil {
		return time.Time{}
	}
	raw, _ := s["lastModifiedTime"].(string)
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t
	}
	return time.Time{}
}

// FetchRawCascadeSummaries queries upstream GetAllCascadeTrajectories and returns non-subagent summaries
// along with a map of parent conversation IDs that currently have active running/busy subagents or Swarm workers.
func (p *Proxy) FetchRawCascadeSummaries() (map[string]map[string]interface{}, map[string]bool, error) {
	return p.FetchRawCascadeSummariesWithMaxAge(0)
}

// FetchRawCascadeSummariesWithMaxAge queries GetAllCascadeTrajectories allowing reuse of recent list snapshots.
func (p *Proxy) FetchRawCascadeSummariesWithMaxAge(maxAge time.Duration) (map[string]map[string]interface{}, map[string]bool, error) {
	snap, err := p.FetchWatcherCascadeSnapshot(maxAge, time.Now())
	if err != nil {
		return nil, nil, err
	}
	return snap.Summaries, snap.RunningSubagents, nil
}

// isRemoteControlMirrorSummary reports whether a trajectory summary represents a cached
// peer-device mirror from Antigravity Remote Control rather than a conversation owned by
// this host (or a cloud sandbox). Watcher must ignore such mirrors so peer machines running
// their own Multigravity gateway do not trigger duplicate notifications.
func isRemoteControlMirrorSummary(s map[string]interface{}) bool {
	if s == nil {
		return false
	}
	if v, ok := s["offlineRemoteControlCache"].(bool); ok && v {
		return true
	}
	if v, ok := s["offline_remote_control_cache"].(bool); ok && v {
		return true
	}
	return false
}

// FetchWatcherCascadeSnapshot queries GetAllCascadeTrajectories (reusing recent snapshots up to maxAge),
// filters internal subagent/side-question entries, and computes active subagent and Swarm states for Watcher.
func (p *Proxy) FetchWatcherCascadeSnapshot(maxAge time.Duration, now time.Time) (*WatcherCascadeSnapshot, error) {
	port, token := p.ActiveUpstream()
	if port == 0 {
		return nil, fmt.Errorf("antigravity upstream not connected")
	}
	if now.IsZero() {
		now = time.Now()
	}

	rawEntries, idx, err := p.fetchAllTrajectoriesEntriesMaxAge(context.Background(), port, token, maxAge)
	if err != nil {
		return nil, err
	}

	var sigByID map[string]uint64
	if idx != nil {
		sigByID = idx.sigByID
	}
	parsedEntries := decodeRawSummariesCached(rawEntries, sigByID)

	summaries := make(map[string]map[string]interface{}, len(parsedEntries))
	hierarchyByID := make(map[string]hierarchyMeta, len(parsedEntries))
	needHierarchy := make(map[string]map[string]interface{})
	var hierarchyOverridden map[string]bool

	hierarchyMu.RLock()
	for id, cs := range parsedEntries {
		if isRemoteControlMirrorSummary(cs.data) {
			continue
		}
		h, inCache := hierarchyCache[id]
		if inCache && (h.parentID != "" || h.depth > 0 || h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript || h.isStandaloneFork || h.interactivelyResumed) {
			hierarchyByID[id] = h
		}
		if cs.parentID == "" {
			if inCache {
				isNonSub := cs.isSideQuestion || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(cs.data) || h.isStandaloneFork
				if !isNonSub && h.parentID != "" {
					enriched := shallowCopySummaryMap(cs.data)
					enriched["parentConversationId"] = h.parentID
					if h.depth > 0 {
						enriched["nestingDepth"] = h.depth
					}
					if hierarchyOverridden == nil {
						hierarchyOverridden = make(map[string]bool)
					}
					hierarchyOverridden[id] = true
					summaries[id] = enriched
					continue
				}
				if cs.status == "CASCADE_RUN_STATUS_RUNNING" {
					needHierarchy[id] = shallowCopySummaryMap(cs.data)
				}
			} else {
				needHierarchy[id] = shallowCopySummaryMap(cs.data)
			}
		}
		summaries[id] = cs.data
	}
	hierarchyMu.RUnlock()

	candidates := p.antigravityHomeCandidates()
	candidatesPrefix := candidatesCachePrefix(candidates)

	if len(needHierarchy) > 0 {
		hCtx, hCancel := context.WithTimeout(context.Background(), 2*time.Second)
		EnrichSummariesHierarchyForDB(hCtx, p.getAntigravityDBPathInDirs(candidates), needHierarchy)
		hCancel()
		hierarchyMu.RLock()
		for id, enriched := range needHierarchy {
			if h, ok := hierarchyCache[id]; ok && (h.parentID != "" || h.depth > 0 || h.hiddenAlways || h.defaultCLIProject || h.hasSubagentOrScript || h.isStandaloneFork || h.interactivelyResumed) {
				hierarchyByID[id] = h
			}
			isNonSub := isSideQuestionTrajectoryMap(enriched, id) || isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(enriched) || hierarchyByID[id].isStandaloneFork
			if !isNonSub && extractSummaryParentID(enriched) != "" {
				if hierarchyOverridden == nil {
					hierarchyOverridden = make(map[string]bool)
				}
				hierarchyOverridden[id] = true
				summaries[id] = enriched
			}
		}
		hierarchyMu.RUnlock()
	}

	if zombies := p.filterDeletedZombieSummaries(summaries); len(zombies) > 0 {
		p.evictExternallyDeletedCascades(zombies, true)
	}

	rawStatuses := make(map[string]string, len(summaries))
	rawBusy := make(map[string]bool, len(summaries))
	rawModTimes := make(map[string]time.Time, len(summaries))
	subagentIDs := make(map[string]bool)
	subagentParents := make(map[string]string)
	subagentRoots := make(map[string]string)
	for id, s := range summaries {
		if s == nil || IsCascadeDeletedOrEvicted(id) {
			continue
		}
		cs := parsedEntries[id]
		if cs != nil && !hierarchyOverridden[id] {
			if cs.status != "" {
				rawStatuses[id] = cs.status
			}
			if cs.busy {
				rawBusy[id] = true
			}
			if !cs.modTime.IsZero() {
				rawModTimes[id] = cs.modTime
			}
			if cs.isSubagent && !cs.isSideQuestion && !isKnownStandaloneCascade(id) && !isStandaloneForkSummaryMap(cs.data) {
				subagentIDs[id] = true
				if cs.parentID != "" {
					subagentParents[id] = cs.parentID
					registerSubagentLink(cs.parentID, id)
				}
				if cs.status != "" {
					noteSubagentRunStatus(id, cs.status)
				}
				if cs.rootID != "" {
					subagentRoots[id] = cs.rootID
				}
			}
			continue
		}
		if st, _ := s["status"].(string); st != "" {
			rawStatuses[id] = st
		}
		mt := parseSummaryModTime(s)
		if !mt.IsZero() {
			rawModTimes[id] = mt
		}
		if waitingSteps, _ := s["waitingSteps"].([]interface{}); len(waitingSteps) > 0 || summaryHasPendingAsyncWork(s) {
			rawBusy[id] = true
		}
		if isSubagentTrajectoryMap(s, id) {
			subagentIDs[id] = true
			if pid := extractSummaryParentID(s); pid != "" {
				subagentParents[id] = pid
				registerSubagentLink(pid, id)
			}
			if st := rawStatuses[id]; st != "" {
				noteSubagentRunStatus(id, st)
			}
			if rid := extractSummaryRootID(s); rid != "" {
				subagentRoots[id] = rid
			}
		}
	}
	for pid, children := range snapshotSubagentLinks() {
		for _, cid := range children {
			if cs := parsedEntries[cid]; cs != nil && (cs.isSideQuestion || isStandaloneForkSummaryMap(cs.data)) {
				continue
			}
			if isKnownStandaloneCascade(cid) || defaultBtwTracker.isSideQuestion(cid) || isStandaloneForkSummaryMap(summaries[cid]) {
				continue
			}
			if subagentParents[cid] == "" {
				subagentParents[cid] = pid
			}
			if _, exists := summaries[cid]; exists {
				subagentIDs[cid] = true
			}
		}
	}
	resolveVisibleAncestor := func(id string) string {
		cur := id
		visited := map[string]bool{id: true}
		for depth := 0; depth < 16; depth++ {
			next := subagentParents[cur]
			if next == "" || visited[next] {
				break
			}
			visited[next] = true
			if !subagentIDs[next] {
				if _, exists := summaries[next]; exists && !IsCascadeDeletedOrEvicted(next) {
					return next
				}
				break
			}
			cur = next
		}
		if root := subagentRoots[id]; root != "" && !subagentIDs[root] {
			if _, exists := summaries[root]; exists && !IsCascadeDeletedOrEvicted(root) {
				return root
			}
		}
		return ""
	}

	isCLIUpstream := p.isCLIUpstreamForVisibility()
	runningSubagents := make(map[string]bool)
	waitingSubagents := make(map[string]bool)
	subagentAncestors := make(map[string]string, len(subagentIDs))
	activeSubagentsByAncestor := make(map[string][]string)
	waitingSubagentsByAncestor := make(map[string][]string)
	idleSubagentsByAncestor := make(map[string][]string)
	sideQuestionIDs := make(map[string]bool)
	// Filter out internal subagent sessions and hidden/one-shot CLI tasks while tracking parents of
	// actively running OR waiting-with-background-work subagents (e.g. Swarm workers holding E2E/build
	// commands or timers). Keep /btw side-question cascades in summaries so Watcher alerts on
	// questions, approvals, and completions identically to regular conversations.
	for id, s := range summaries {
		if IsCascadeDeletedOrEvicted(id) {
			delete(summaries, id)
			continue
		}
		if isSubagentTrajectoryMap(s, id) || subagentIDs[id] {
			ancestor := resolveVisibleAncestor(id)
			if ancestor != "" {
				subagentAncestors[id] = ancestor
				if waitingSteps, _ := s["waitingSteps"].([]interface{}); len(waitingSteps) > 0 && isSubagentBusyFresh(rawStatuses[id], rawModTimes[id], now) {
					waitingSubagentsByAncestor[ancestor] = append(waitingSubagentsByAncestor[ancestor], id)
				}
				if (rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawStatuses[id] == "CASCADE_RUN_STATUS_BUSY" || rawBusy[id]) && isSubagentBusyFresh(rawStatuses[id], rawModTimes[id], now) {
					activeSubagentsByAncestor[ancestor] = append(activeSubagentsByAncestor[ancestor], id)
				} else {
					idleSubagentsByAncestor[ancestor] = append(idleSubagentsByAncestor[ancestor], id)
				}
			}
			delete(summaries, id)
			continue
		}
		if isSideQuestionTrajectoryMap(s, id) {
			sideQuestionIDs[id] = true
			if rawStatuses[id] == "CASCADE_RUN_STATUS_RUNNING" || rawBusy[id] {
				p.NoteActiveSideQuestion(id)
			}
			continue
		}
		cs := parsedEntries[id]
		hMeta := hierarchyByID[id]
		isStandalone := isKnownStandaloneCascade(id) || isStandaloneForkSummaryMap(s) || hMeta.isStandaloneFork
		resumed := (cs != nil && !hierarchyOverridden[id] && cs.isInteractivelyResumed) || isSummaryInteractivelyResumed(s) || hMeta.interactivelyResumed
		if !isStandalone && ((cs != nil && !hierarchyOverridden[id] && cs.isHiddenAlways) ||
			isHiddenConversationMap(s, id) ||
			(!resumed && hMeta.hiddenAlways) ||
			hMeta.hasSubagentOrScript) {
			delete(summaries, id)
			continue
		}
		if !isCLIUpstream && !isStandalone && !resumed {
			summaryDefCLI := isDefaultCLISessionMap(s, id)
			summaryAnnPID := summaryAnnotationProjectID(s)
			summaryMetaPID := summaryMetaProjectID(s)
			if cs != nil && !hierarchyOverridden[id] {
				summaryDefCLI = cs.isDefaultCLISession
				summaryAnnPID = cs.annProjectID
				summaryMetaPID = cs.metaProjectID
			}
			if summaryDefCLI || hMeta.defaultCLIProject {
				diskPID := ""
				if summaryAnnPID == "" && !isCloudSummaryMap(s) && !p.IsCloudCascade(id) && !p.IsRemoteControlCascade(id) {
					diskPID = readAnnotationFieldsInDirsWithPrefix(candidates, candidatesPrefix, id).projectID
				}
				if isDefaultCLISessionWithOverrides(summaryDefCLI, hMeta.defaultCLIProject, summaryAnnPID, diskPID, summaryMetaPID) {
					delete(summaries, id)
					continue
				}
			}
		}
	}

	// Surface recently observed Remote Control /btw side questions (learned from parent
	// annotations.sideQuestionCascadeIds) because upstream JetboxSubscribeToSummaries omits
	// SIDE_QUESTION streams and local GetAllCascadeTrajectories does not contain remote peers.
	for _, rcSideID := range p.SnapshotActiveRemoteSideQuestions(now) {
		if rcSideID == "" || IsCascadeDeletedOrEvicted(rcSideID) {
			continue
		}
		if _, exists := summaries[rcSideID]; exists {
			sideQuestionIDs[rcSideID] = true
			continue
		}
		summaries[rcSideID] = map[string]interface{}{
			"status":         "CASCADE_RUN_STATUS_RUNNING",
			"trajectoryType": "CORTEX_TRAJECTORY_TYPE_SIDE_QUESTION",
		}
		sideQuestionIDs[rcSideID] = true
	}

	archivedIDs := make(map[string]bool)
	swarmStates := make(map[string]*SwarmActivityState)
	hasIdleLiveSwarm := false
	for id, s := range summaries {
		if isSummaryArchived(s) || (id != "" && func() bool {
			af := readAnnotationFieldsInDirsWithPrefix(candidates, candidatesPrefix, id)
			return af.hasArchived && af.archived
		}()) {
			archivedIDs[id] = true
			continue
		}
		if s == nil {
			continue
		}
		if sw := inspectSwarmActivityForWatcherInDirsWithPrefix(candidates, candidatesPrefix, id, rawStatuses, rawBusy, rawModTimes, now); sw != nil && sw.HasSwarm {
			swarmStates[id] = sw
			if sw.IsActivelyWorking() {
				runningSubagents[id] = true
			} else if sw.LiveWorkerCount > 0 {
				hasIdleLiveSwarm = true
			}
		}
	}

	// Propagate active and waiting subagents to their root ancestor, ignoring Swarm workers explicitly marked killed.
	for ancestor, sids := range activeSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			runningSubagents[ancestor] = true
			break
		}
	}
	for ancestor, sids := range waitingSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			waitingSubagents[ancestor] = true
			runningSubagents[ancestor] = true
			break
		}
	}

	hasIdleNonKilledSubagent := false
	for ancestor, sids := range idleSubagentsByAncestor {
		sw := swarmStates[ancestor]
		for _, sid := range sids {
			if sw != nil && sw.KilledWorkerIDs[sid] {
				continue
			}
			hasIdleNonKilledSubagent = true
			break
		}
		if hasIdleNonKilledSubagent {
			break
		}
	}

	// Best-effort ListBackgroundTasks backfill for Swarm workers or idle non-killed subagents:
	// catches workers waiting on long-running commands/timers even when upstream summaries
	// omit notFullyIdle/backgroundTaskCount (while honoring IsDaemon=true exemptions).
	if (hasIdleLiveSwarm || hasIdleNonKilledSubagent) && p.shortClient != nil {
		bgCtx, bgCancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		bgTasks, _, bgErr := p.fetchGlobalBackgroundTasksMaxAge(bgCtx, port, token, maxAge)
		bgCancel()
		if bgErr == nil && len(bgTasks) > 0 {
			bgBusyByConv := make(map[string]bool)
			for _, task := range bgTasks {
				if task.IsDaemon || strings.TrimSpace(task.ConversationID) == "" {
					continue
				}
				cid := strings.TrimSpace(task.ConversationID)
				bgBusyByConv[cid] = true
				if ancestor := subagentAncestors[cid]; ancestor != "" {
					if sw := swarmStates[ancestor]; sw != nil && sw.KilledWorkerIDs[cid] {
						continue
					}
					runningSubagents[ancestor] = true
				}
			}
			if len(bgBusyByConv) > 0 {
				for id, sw := range swarmStates {
					if sw == nil || sw.LiveWorkerCount == 0 {
						continue
					}
					addedBusy := 0
					for _, wid := range sw.LiveWorkerIDs {
						if bgBusyByConv[wid] && !rawBusy[wid] && rawStatuses[wid] != "CASCADE_RUN_STATUS_RUNNING" {
							addedBusy++
						}
					}
					if addedBusy > 0 {
						sw.BusyWorkerCount += addedBusy
						runningSubagents[id] = true
					}
				}
			}
		}
	}

	p.maybeAutoTranslateWatcherSummaries(summaries, archivedIDs, sideQuestionIDs)

	return &WatcherCascadeSnapshot{
		Summaries:        summaries,
		RunningSubagents: runningSubagents,
		WaitingSubagents: waitingSubagents,
		SwarmStates:      swarmStates,
		ArchivedIDs:      archivedIDs,
		SideQuestionIDs:  sideQuestionIDs,
	}, nil
}

type sessionStepUsage struct {
	input      int64
	output     int64
	cacheRead  int64
	thinking   int64
	model      string
	responseID string
	hasUsage   bool
}

type contextMeterCacheEntry struct {
	item       *ContextMeterItem
	at         time.Time
	nextOffset int
	steps      []sessionStepUsage
}

var resolveSessionTokenUsage = cockpit.ResolveConversationSessionUsage

func applySessionUsageTotals(item *ContextMeterItem, steps []sessionStepUsage) {
	if item == nil || len(steps) == 0 {
		return
	}
	var count int
	var sumInp, sumOut, sumCache, sumThink int64
	var sumCost float64
	var lastModel string
	seenResp := make(map[string]bool, len(steps))
	for _, s := range steps {
		if m := strings.TrimSpace(s.model); m != "" {
			lastModel = m
		}
		if !s.hasUsage {
			continue
		}
		if s.responseID != "" {
			if seenResp[s.responseID] {
				continue
			}
			seenResp[s.responseID] = true
		}
		count++
		sumInp += s.input
		sumOut += s.output
		sumCache += s.cacheRead
		sumThink += s.thinking
		modelForCost := strings.TrimSpace(s.model)
		if modelForCost == "" {
			modelForCost = lastModel
		}
		if modelForCost == "" {
			modelForCost = strings.TrimSpace(item.ModelName)
		}
		sumCost += cockpit.CalculateCostUSD(modelForCost, s.input, s.cacheRead, s.output)
	}
	if count == 0 {
		return
	}
	item.SessionSteps = count
	item.SessionInputTokens = sumInp
	item.SessionOutputTokens = sumOut
	item.SessionCacheReadTokens = sumCache
	item.SessionThinkingTokens = sumThink
	item.SessionTotalTokens = sumInp + sumOut + sumCache
	item.SessionCostUSD = math.Round(sumCost*10000) / 10000
	if promptTotal := sumInp + sumCache; promptTotal > 0 {
		rate := float64(sumCache) / float64(promptTotal) * 100.0
		rounded := float64(int(rate*10+0.5)) / 10
		item.SessionCacheHitRate = &rounded
	} else {
		item.SessionCacheHitRate = nil
	}
}

func mergeSessionStepUsages(prev []sessionStepUsage, offset int, slice []sessionStepUsage) []sessionStepUsage {
	if offset <= 0 {
		out := make([]sessionStepUsage, len(slice))
		copy(out, slice)
		return out
	}
	totalLen := offset + len(slice)
	out := make([]sessionStepUsage, totalLen)
	if len(prev) > 0 {
		n := len(prev)
		if n > offset {
			n = offset
		}
		copy(out[:n], prev[:n])
	}
	copy(out[offset:], slice)
	return out
}

var (
	contextMeterCacheMu sync.Mutex
	contextMeterCache   = make(map[string]contextMeterCacheEntry)
)

const (
	// Prompt Cache miss streak guard thresholds (suppresses cold-start and tiny-context false positives).
	cacheMissMinPromptTokens int64   = 24000
	cacheMissHitRateCeiling  float64 = 20.0
	cacheMissStreakThreshold int     = 2
)

// FetchContextMeter returns the latest ContextMeterItem for cascadeID using active upstream credentials.
// Reuses the short in-memory cache so background watchers incur minimal RPC overhead.
func (p *Proxy) FetchContextMeter(cascadeID string) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	if port <= 0 || strings.TrimSpace(cascadeID) == "" {
		return nil
	}
	return p.fetchUpstreamGeneratorMetadata(cascadeID, port, token)
}

// extractLastActivityAt finds the most recent valid RFC3339 timestamp across trajectory steps.
func extractLastActivityAt(steps []TrajectoryStep) string {
	for i := len(steps) - 1; i >= 0; i-- {
		if ts := extractStepTimestamp(steps[i]); ts != "" {
			return ts
		}
	}
	return ""
}

// extractLastModelCallAt finds the most recent valid RFC3339 timestamp from a step that
// actually invoked a model (PlannerResponse), falling back to extractLastActivityAt when
// step metadata is absent. Used by clients to compute the 5-minute prompt cache warm TTL.
func extractLastModelCallAt(steps []TrajectoryStep) string {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].PlannerResponse == nil {
			continue
		}
		if ts := extractStepTimestamp(steps[i]); ts != "" {
			return ts
		}
	}
	return extractLastActivityAt(steps)
}

func extractStepTimestamp(step TrajectoryStep) string {
	m := step.Metadata
	for _, raw := range []string{m.CompletedAt, m.StartedAt, m.CreatedAt} {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		if ts, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return ts.UTC().Format(time.RFC3339)
		}
		if ts, err := time.Parse(time.RFC3339, s); err == nil {
			return ts.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

// withLastActivityAt returns a shallow copy of cm annotated with lastActivityAt so cached entries stay race-free.
func withLastActivityAt(cm *ContextMeterItem, lastActivityAt string) *ContextMeterItem {
	return withActivityTimestamps(cm, lastActivityAt, "")
}

// withActivityTimestamps returns a shallow copy of cm annotated with lastActivityAt and lastModelCallAt.
func withActivityTimestamps(cm *ContextMeterItem, lastActivityAt, lastModelCallAt string) *ContextMeterItem {
	if cm == nil || (lastActivityAt == "" && lastModelCallAt == "") {
		return cm
	}
	cp := *cm
	if lastActivityAt != "" {
		cp.LastActivityAt = lastActivityAt
	}
	if lastModelCallAt != "" {
		cp.LastModelCallAt = lastModelCallAt
	}
	return &cp
}

// sanitizeContextMeterForClient strips miss_streak warning signals from client-facing payloads
// while the cache-miss guard is in shadow observation or disabled mode, preserving passive
// read-only metrics (token counts, cacheHitRate, stale lastActivityAt) without mutating cached entries.
func sanitizeContextMeterForClient(cm *ContextMeterItem) *ContextMeterItem {
	if cm == nil || config.IsCacheMissAlertLive() {
		return cm
	}
	if cm.CacheMissStreak == 0 && cm.CacheMissTokens == 0 && cm.CacheStatus != "miss_streak" {
		return cm
	}
	cp := *cm
	cp.CacheMissStreak = 0
	cp.CacheMissTokens = 0
	if cp.CacheStatus == "miss_streak" {
		cp.CacheStatus = "healthy"
	}
	return &cp
}

// contextMeterCacheSignature returns a lightweight cache-version token so HandleCascadeStream
// pushes an update immediately after an async cold-open generator metadata fetch finishes.
func (p *Proxy) contextMeterCacheSignature(cascadeID string) string {
	if cascadeID == "" {
		return "cm:0"
	}
	contextMeterCacheMu.Lock()
	entry, ok := contextMeterCache[cascadeID]
	var ts int64
	if ok {
		ts = entry.at.UnixNano()
	}
	contextMeterCacheMu.Unlock()
	if ts == 0 {
		return "cm:0"
	}
	return fmt.Sprintf("cm:%d", ts)
}

// peekCachedUpstreamGeneratorMetadata returns an already-cached ContextMeterItem without
// triggering blocking upstream generator metadata or subagent BFS RPCs.
func (p *Proxy) peekCachedUpstreamGeneratorMetadata(cascadeID string) (*ContextMeterItem, bool) {
	if cascadeID == "" {
		return nil, false
	}
	contextMeterCacheMu.Lock()
	entry, ok := contextMeterCache[cascadeID]
	var item *ContextMeterItem
	if ok && entry.item != nil {
		cp := *entry.item
		item = &cp
	}
	contextMeterCacheMu.Unlock()
	if !ok || item == nil {
		return nil, false
	}
	return item, true
}

// fetchUpstreamGeneratorMetadata queries GetCascadeTrajectoryGeneratorMetadata from LanguageServer
func (p *Proxy) fetchUpstreamGeneratorMetadata(cascadeID string, port int, token string) *ContextMeterItem {
	return p.fetchUpstreamGeneratorMetadataContext(context.Background(), cascadeID, port, token)
}

func (p *Proxy) fetchUpstreamGeneratorMetadataContext(ctx context.Context, cascadeID string, port int, token string) *ContextMeterItem {
	if ctx == nil {
		ctx = context.Background()
	}
	if port <= 0 || cascadeID == "" {
		return nil
	}

	reqOffset := 0
	var prevItem *ContextMeterItem
	var prevSteps []sessionStepUsage
	contextMeterCacheMu.Lock()
	if entry, ok := contextMeterCache[cascadeID]; ok {
		if time.Since(entry.at) < 1200*time.Millisecond {
			cached := entry.item
			contextMeterCacheMu.Unlock()
			return p.enrichContextMeterWithUpstream(cascadeID, port, token, cached)
		}
		reqOffset = entry.nextOffset
		prevItem = entry.item
		prevSteps = entry.steps
	}
	contextMeterCacheMu.Unlock()

	doQuery := func(offset int) (*ContextMeterItem, generatorMetaSummary, bool) {
		buf := GetSmallBuffer()
		buf.WriteString(`{"cascadeId":`)
		buf.WriteString(strconv.Quote(cascadeID))
		buf.WriteString(`,"generatorMetadataOffset":`)
		buf.WriteString(strconv.Itoa(offset))
		buf.WriteString(`,"includeMessages":false}`)
		payload := append([]byte(nil), buf.Bytes()...)
		PutSmallBuffer(buf)

		url := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetCascadeTrajectoryGeneratorMetadata")
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
		}

		client := p.shortClient
		if offset == 0 && p.mediumClient != nil {
			client = p.mediumClient
		}
		if client == nil {
			client = p.mediumClient
		}
		if client == nil {
			return nil, generatorMetaSummary{}, false
		}
		resp, err := client.Do(req)
		if err != nil {
			return nil, generatorMetaSummary{}, false
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			drainResponseBody(resp.Body)
			return nil, generatorMetaSummary{}, false
		}
		item, sum := parseGeneratorMetadataDetailedWithOffset(resp.Body, offset)
		return item, sum, true
	}

	item, sum, ok := doQuery(reqOffset)
	if !ok {
		return p.enrichContextMeterWithUpstream(cascadeID, port, token, prevItem)
	}
	// If trajectory reverted or tail slice had no chat model metrics, fall back to full offset=0 once.
	if reqOffset > 0 && (item == nil || (!sum.hasMetrics && prevItem != nil)) {
		reqOffset = 0
		item, sum, ok = doQuery(0)
		if !ok {
			return p.enrichContextMeterWithUpstream(cascadeID, port, token, prevItem)
		}
	}
	if item == nil {
		return p.enrichContextMeterWithUpstream(cascadeID, port, token, nil)
	}

	if !sum.explicitMax && sum.model != "" {
		if liveMax := liveModels.maxTokensFor(sum.model); liveMax > 0 {
			item.MaxTokens = liveMax
			pct := 0.0
			if item.UsedTokens > 0 {
				pct = float64(item.UsedTokens) / float64(liveMax) * 100.0
				if pct > 100.0 {
					pct = 100.0
				}
			}
			item.Percentage = float64(int(pct*10+0.5)) / 10
		}
	}

	mergedSteps := mergeSessionStepUsages(prevSteps, reqOffset, sum.stepUsages)
	applySessionUsageTotals(item, mergedSteps)

	// Feed live per-step speed and pool token samples into cockpit stats (deduplicated by responseID).
	if item.ModelName != "" {
		lastRespID := ""
		for i := len(mergedSteps) - 1; i >= 0; i-- {
			if mergedSteps[i].hasUsage && mergedSteps[i].responseID != "" {
				lastRespID = mergedSteps[i].responseID
				break
			}
		}
		if item.TokensPerSecond > 0 {
			cockpit.RecordModelSpeedSample(item.ModelName, item.TokensPerSecond, item.TimeToFirstToken, lastRespID, time.Now())
		}
		if item.InputTokens+item.CacheReadTokens+item.OutputTokens > 0 && lastRespID != "" {
			cockpit.RecordPoolUsageEvent(time.Now(), item.ModelName, item.InputTokens, item.CacheReadTokens, item.OutputTokens, lastRespID)
		}
	}

	totalCount := reqOffset + sum.count
	nextOffset := 0
	if totalCount > 5 {
		nextOffset = totalCount - 5
	}

	contextMeterCacheMu.Lock()
	if len(contextMeterCache) > 200 {
		contextMeterCache = make(map[string]contextMeterCacheEntry)
	}
	contextMeterCache[cascadeID] = contextMeterCacheEntry{
		item:       item,
		at:         time.Now(),
		nextOffset: nextOffset,
		steps:      mergedSteps,
	}
	contextMeterCacheMu.Unlock()

	return p.enrichContextMeterWithUpstream(cascadeID, port, token, item)
}

func (p *Proxy) enrichContextMeter(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	port, token := p.ActiveUpstream()
	return p.enrichContextMeterWithUpstream(cascadeID, port, token, base)
}

func (p *Proxy) enrichContextMeterWithUpstream(cascadeID string, port int, token string, base *ContextMeterItem) *ContextMeterItem {
	mainItem := overlaySessionTokenUsage(cascadeID, p.overlayLiveContextUsage(cascadeID, base))
	return p.overlaySubagentSessionUsage(cascadeID, port, token, mainItem)
}

func overlaySessionTokenUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	if base == nil || base.SessionSteps > 0 || cascadeID == "" || resolveSessionTokenUsage == nil {
		return base
	}
	usage := resolveSessionTokenUsage(cascadeID)
	if usage == nil || usage.Steps <= 0 {
		return base
	}
	cp := *base
	cp.SessionSteps = usage.Steps
	cp.SessionInputTokens = usage.InputTokens
	cp.SessionOutputTokens = usage.OutputTokens
	cp.SessionCacheReadTokens = usage.CacheReadTokens
	cp.SessionThinkingTokens = usage.ThinkingTokens
	cp.SessionTotalTokens = usage.InputTokens + usage.OutputTokens + usage.CacheReadTokens
	cp.SessionCostUSD = usage.EstimatedCostUSD
	if usage.CacheHitRate != nil {
		rate := *usage.CacheHitRate
		cp.SessionCacheHitRate = &rate
	}
	return &cp
}

func (p *Proxy) overlayLiveContextUsage(cascadeID string, base *ContextMeterItem) *ContextMeterItem {
	used, maxTok, ok := p.agentStateHub.LiveContextUsage(cascadeID, 30*time.Second)
	if !ok {
		return base
	}
	var out ContextMeterItem
	if base != nil {
		out = *base
	}
	if used > 0 {
		out.UsedTokens = used
	}
	if maxTok > 0 {
		out.MaxTokens = maxTok
	}
	if out.MaxTokens > 0 && out.UsedTokens > 0 {
		pct := float64(out.UsedTokens) / float64(out.MaxTokens) * 100.0
		if pct > 100.0 {
			pct = 100.0
		}
		out.Percentage = float64(int(pct*10+0.5)) / 10
		out.IsOverflow = out.UsedTokens >= out.MaxTokens
	}
	return &out
}

// flexInt64 decodes ProtoJSON int64 fields encoded as either JSON numbers or quoted strings.
type flexInt64 int64

func (f *flexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" || s == `""` {
		*f = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		unquoted, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		s = strings.TrimSpace(unquoted)
		if s == "" {
			*f = 0
			return nil
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

type generatorMetaSummary struct {
	count       int
	model       string
	explicitMax bool
	hasMetrics  bool
	stepUsages  []sessionStepUsage
}

func parseGeneratorMetadata(r io.Reader) *ContextMeterItem {
	item, _ := parseGeneratorMetadataDetailedWithOffset(r, 0)
	return item
}

func parseGeneratorMetadataDetailed(r io.Reader) (*ContextMeterItem, generatorMetaSummary) {
	return parseGeneratorMetadataDetailedWithOffset(r, 0)
}

func resolveChatModelNames(displayName, respFull, respModel, reqModel string, customMeta map[string]string) (modelName, requestedModel, responseModel string) {
	responseModel = strings.TrimSpace(respFull)
	if responseModel == "" {
		responseModel = strings.TrimSpace(respModel)
	}
	enumVal := ""
	if customMeta != nil {
		enumVal = strings.TrimSpace(customMeta["model_enum"])
	}
	if enumVal == "" {
		enumVal = strings.TrimSpace(reqModel)
	}

	modelName = strings.TrimSpace(cockpit.ResolveModelDisplayName(displayName, responseModel, enumVal))
	if modelName == "" || strings.HasPrefix(modelName, "MODEL_") {
		if dn := strings.TrimSpace(liveModels.displayName(enumVal)); dn != "" {
			modelName = dn
		}
	}
	if strings.EqualFold(modelName, "default") {
		modelName = ""
	}

	reqTrim := strings.TrimSpace(reqModel)
	if reqTrim != "" && modelName != "" {
		reqName := strings.TrimSpace(liveModels.displayName(reqTrim))
		if reqName == "" {
			reqName = strings.TrimSpace(cockpit.LookupKnownModelDisplayName(reqTrim))
		}
		if reqName != "" && !strings.EqualFold(reqName, modelName) {
			requestedModel = reqName
		}
	}
	return modelName, requestedModel, responseModel
}

func parseGeneratorMetadataDetailedWithOffset(r io.Reader, offset int) (*ContextMeterItem, generatorMetaSummary) {
	var metaResp struct {
		GeneratorMetadata []struct {
			ChatModel struct {
				Model             string            `json:"model"`
				ModelDisplayName  string            `json:"modelDisplayName"`
				ResponseModel     string            `json:"responseModel"`
				ResponseModelFull string            `json:"responseModelFull"`
				CustomMetadata    map[string]string `json:"customMetadata"`
				TimeToFirstToken  string            `json:"timeToFirstToken"`
				StreamingDuration string            `json:"streamingDuration"`
				ChatStartMetadata *struct {
					ContextWindowMetadata *struct {
						MaxContextTokens    flexInt64 `json:"maxContextTokens"`
						EstimatedTokensUsed flexInt64 `json:"estimatedTokensUsed"`
					} `json:"contextWindowMetadata"`
				} `json:"chatStartMetadata"`
				Usage *struct {
					InputTokens              flexInt64 `json:"inputTokens"`
					OutputTokens             flexInt64 `json:"outputTokens"`
					CacheCreationTokens      flexInt64 `json:"cacheCreationTokens"`
					CacheCreationInputTokens flexInt64 `json:"cacheCreationInputTokens"`
					CacheReadTokens          flexInt64 `json:"cacheReadTokens"`
					ThinkingOutputTokens     flexInt64 `json:"thinkingOutputTokens"`
					ResponseID               string    `json:"responseId"`
				} `json:"usage"`
				RetryInfos []struct {
					Error string `json:"error"`
				} `json:"retryInfos"`
			} `json:"chatModel"`
		} `json:"generatorMetadata"`
	}

	if err := json.NewDecoder(r).Decode(&metaResp); err != nil || len(metaResp.GeneratorMetadata) == 0 {
		return nil, generatorMetaSummary{}
	}

	type usageStepSample struct {
		uncachedInput int64
		cacheRead     int64
		promptInput   int64
		hitRate       float64
	}
	usageSamples := make([]usageStepSample, 0, len(metaResp.GeneratorMetadata))
	stepUsages := make([]sessionStepUsage, len(metaResp.GeneratorMetadata))
	for i, entry := range metaResp.GeneratorMetadata {
		u := entry.ChatModel.Usage
		if u == nil {
			continue
		}
		stepInp := int64(u.InputTokens)
		stepCacheCreate := int64(u.CacheCreationTokens)
		if stepCacheCreate == 0 {
			stepCacheCreate = int64(u.CacheCreationInputTokens)
		}
		if stepCacheCreate > 0 {
			stepInp += stepCacheCreate
		}
		stepCacheRead := int64(u.CacheReadTokens)
		stepOut := int64(u.OutputTokens)
		stepThink := int64(u.ThinkingOutputTokens)
		stepModel, _, _ := resolveChatModelNames(
			entry.ChatModel.ModelDisplayName,
			entry.ChatModel.ResponseModelFull,
			entry.ChatModel.ResponseModel,
			entry.ChatModel.Model,
			entry.ChatModel.CustomMetadata,
		)
		if stepModel == "" {
			stepModel = strings.TrimSpace(entry.ChatModel.Model)
		}
		if stepInp > 0 || stepOut > 0 || stepCacheRead > 0 || stepThink > 0 {
			stepUsages[i] = sessionStepUsage{
				input:      stepInp,
				output:     stepOut,
				cacheRead:  stepCacheRead,
				thinking:   stepThink,
				model:      stepModel,
				responseID: strings.TrimSpace(u.ResponseID),
				hasUsage:   true,
			}
		}
		promptInp := stepInp + stepCacheRead
		if promptInp <= 0 {
			continue
		}
		hitRate := float64(stepCacheRead) / float64(promptInp) * 100.0
		usageSamples = append(usageSamples, usageStepSample{
			uncachedInput: stepInp,
			cacheRead:     stepCacheRead,
			promptInput:   promptInp,
			hitRate:       hitRate,
		})
	}

	selected := metaResp.GeneratorMetadata[len(metaResp.GeneratorMetadata)-1]
	hasMetrics := false
	for i := len(metaResp.GeneratorMetadata) - 1; i >= 0; i-- {
		cm := metaResp.GeneratorMetadata[i].ChatModel
		if cm.Usage != nil || cm.ChatStartMetadata != nil || cm.Model != "" || cm.ModelDisplayName != "" || cm.ResponseModelFull != "" || cm.ResponseModel != "" {
			selected = metaResp.GeneratorMetadata[i]
			hasMetrics = cm.Usage != nil || cm.ChatStartMetadata != nil
			break
		}
	}
	cm := selected.ChatModel

	var maxTokens, usedTokens int64
	if cm.ChatStartMetadata != nil && cm.ChatStartMetadata.ContextWindowMetadata != nil {
		maxTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.MaxContextTokens)
		usedTokens = int64(cm.ChatStartMetadata.ContextWindowMetadata.EstimatedTokensUsed)
	}
	explicitMax := maxTokens > 0

	var inp, outp, capTokens, thinking int64
	if cm.Usage != nil {
		inp = int64(cm.Usage.InputTokens)
		cacheCreate := int64(cm.Usage.CacheCreationTokens)
		if cacheCreate == 0 {
			cacheCreate = int64(cm.Usage.CacheCreationInputTokens)
		}
		if cacheCreate > 0 {
			inp += cacheCreate
		}
		outp = int64(cm.Usage.OutputTokens)
		capTokens = int64(cm.Usage.CacheReadTokens)
		thinking = int64(cm.Usage.ThinkingOutputTokens)
		if usedTokens == 0 {
			usedTokens = inp + capTokens + outp
		}
	}

	var cacheHitRate *float64
	cacheMissStreak := 0
	var cacheMissTokens int64
	cacheStatus := ""

	if len(usageSamples) > 0 {
		latest := usageSamples[len(usageSamples)-1]
		rounded := float64(int(latest.hitRate*10+0.5)) / 10
		cacheHitRate = &rounded

		for i := len(usageSamples) - 1; i >= 0; i-- {
			// Skip the very first prompt in a brand-new session (normal cold cache write).
			if offset == 0 && i == 0 {
				break
			}
			s := usageSamples[i]
			if s.promptInput >= cacheMissMinPromptTokens && s.hitRate < cacheMissHitRateCeiling {
				cacheMissStreak++
				cacheMissTokens += s.uncachedInput
			} else {
				break
			}
		}

		switch {
		case cacheMissStreak >= cacheMissStreakThreshold:
			cacheStatus = "miss_streak"
		case offset == 0 && len(usageSamples) == 1 && latest.cacheRead == 0:
			cacheStatus = "cold"
		default:
			cacheStatus = "healthy"
		}
	}

	if maxTokens <= 0 {
		maxTokens = 200000
	}

	percentage := 0.0
	if maxTokens > 0 && usedTokens > 0 {
		percentage = float64(usedTokens) / float64(maxTokens) * 100.0
		if percentage > 100.0 {
			percentage = 100.0
		}
	}

	ttftSec := parseDurationToSec(cm.TimeToFirstToken)
	streamSec := parseDurationToSec(cm.StreamingDuration)
	var tps float64
	if outp > 0 && streamSec >= cockpit.MinValidStreamDurationSec {
		rawTPS := float64(outp) / streamSec
		if cockpit.IsPlausibleSpeedTPS(rawTPS) {
			rounded := math.Round(rawTPS*10) / 10
			if cockpit.IsPlausibleSpeedTPS(rounded) {
				tps = rounded
			}
		}
	}

	lastErr := ""
	if len(cm.RetryInfos) > 0 {
		lastErr = cm.RetryInfos[len(cm.RetryInfos)-1].Error
	}
	errKind := ClassifyErrorKind(lastErr)

	modelName, requestedModel, responseModel := resolveChatModelNames(
		cm.ModelDisplayName,
		cm.ResponseModelFull,
		cm.ResponseModel,
		cm.Model,
		cm.CustomMetadata,
	)

	item := &ContextMeterItem{
		UsedTokens:        usedTokens,
		MaxTokens:         maxTokens,
		Percentage:        float64(int(percentage*10+0.5)) / 10,
		InputTokens:       inp,
		OutputTokens:      outp,
		CacheReadTokens:   capTokens,
		ThinkingTokens:    thinking,
		TimeToFirstToken:  ttftSec,
		StreamingDuration: streamSec,
		TokensPerSecond:   tps,
		IsOverflow:        errKind == "context_overflow",
		ErrorKind:         errKind,
		CacheHitRate:      cacheHitRate,
		CacheMissStreak:   cacheMissStreak,
		CacheMissTokens:   cacheMissTokens,
		CacheStatus:       cacheStatus,
		ModelName:         modelName,
		RequestedModel:    requestedModel,
		ResponseModel:     responseModel,
	}
	if offset == 0 {
		applySessionUsageTotals(item, stepUsages)
	}

	return item, generatorMetaSummary{
		count:       len(metaResp.GeneratorMetadata),
		model:       cm.Model,
		explicitMax: explicitMax,
		hasMetrics:  hasMetrics,
		stepUsages:  stepUsages,
	}
}

func parseDurationToSec(s string) float64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	s = strings.TrimSuffix(s, "s")
	if val, err := strconv.ParseFloat(s, 64); err == nil {
		return val
	}
	return 0
}
