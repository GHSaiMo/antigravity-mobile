package proxy

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/testutil"
)

func TestJSONStreamScanner_SkipValueZeroAllocAndSyntaxValidation(t *testing.T) {
	// 1. 合法复杂 JSON（嵌套对象/数组/转义/Unicode/负数/指数/null/bool）零分配跳过验证
	complexJSON := `{
		"str": "hello \"world\" \n \t \\ \/ \u4e2d\u6587 \uD83D\uDE00",
		"nums": [0, -0, 42, -123.456, 1e10, -2.5E-3, 9.0e+2],
		"bools": [true, false, null],
		"nested": {"a": [{"b": {}}, []], "emptyObj": {}, "emptyArr": []}
	}`
	br := bufio.NewReaderSize(nil, 4096)
	rawBytes := []byte(complexJSON)
	reader := bytes.NewReader(rawBytes)

	reader.Reset(rawBytes)
	br.Reset(reader)
	s := newJSONStreamScanner(br)
	if err := s.skipValue(0); err != nil {
		t.Fatalf("skipValue failed on valid JSON: %v", err)
	}
	if err := s.expectEOF(); err != nil {
		t.Fatalf("expectEOF failed on valid JSON: %v", err)
	}

	allocs := testing.AllocsPerRun(50, func() {
		reader.Reset(rawBytes)
		br.Reset(reader)
		sc := newJSONStreamScanner(br)
		if err := sc.skipValue(0); err != nil {
			t.Fatalf("skipValue failed: %v", err)
		}
	})
	if allocs != 0 {
		t.Fatalf("expected 0 heap allocs for skipValue, got %.2f", allocs)
	}

	// 2. 常见畸形 JSON 必须拒绝
	invalidCases := []struct {
		name  string
		input string
	}{
		{"trailing_comma_object", `{"a":1,}`},
		{"trailing_comma_array", `[1,2,]`},
		{"missing_colon", `{"a" 1}`},
		{"missing_comma", `{"a":1 "b":2}`},
		{"mismatched_brace", `{"a":[1}`},
		{"leading_zero_number", `01`},
		{"dangling_decimal", `1.`},
		{"dangling_exponent", `1e+`},
		{"invalid_escape", `"\x41"`},
		{"short_unicode_escape", `"\u123"`},
		{"bad_hex_unicode", `"\u123g"`},
		{"unescaped_control", "\"a\nb\""},
		{"bad_literal", `truX`},
		{"unterminated_string", `"abc`},
		{"unterminated_object", `{"a":1`},
		{"leading_comma_array", `[,1]`},
		{"non_string_key", `{1:2}`},
	}
	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			sc := newJSONStreamScanner(bufio.NewReader(strings.NewReader(tc.input)))
			err := sc.skipValue(0)
			if err == nil {
				t.Fatalf("expected syntax error for %q, got nil", tc.input)
			}
		})
	}
}

func TestDecodeUpstreamTrajectoryStreaming_EdgeParityAndStrictEOF(t *testing.T) {
	// 1. 转义键 + 巨型未知键（128 KiB 键名）+ 重复 steps 覆盖语义 + Unicode 折叠一致
	hugeKey := strings.Repeat("k", 128*1024)
	payload := `{
		"` + hugeKey + `": {"nested": [1,2,3]},
		"\u0073tatus": "CASCADE_RUN_STATUS_RUNNING",
		"numTotalSteps": 1,
		"trajectory": {
			"cascadeId": "cid-esc-1",
			"steps": [{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"old"}}],
			"\u0073teps": [{"type":"CORTEX_STEP_TYPE_PLANNER_RESPONSE","status":"CORTEX_STEP_STATUS_GENERATING","plannerResponse":{"response":"latest"}}]
		}
	}   `
	var out upstreamTrajectoryResp
	if err := decodeUpstreamTrajectoryStreaming(strings.NewReader(payload), &out); err != nil {
		t.Fatalf("decodeUpstreamTrajectoryStreaming failed: %v", err)
	}
	if out.Status != "CASCADE_RUN_STATUS_RUNNING" || out.Trajectory.CascadeID != "cid-esc-1" {
		t.Fatalf("unexpected decoded header: %+v", out)
	}
	if len(out.Trajectory.Steps) != 1 || out.Trajectory.Steps[0].PlannerResponse == nil || out.Trajectory.Steps[0].PlannerResponse.Response != "latest" {
		t.Fatalf("expected duplicate steps key to overwrite previous steps, got %+v", out.Trajectory.Steps)
	}

	// 2. 后续 steps: null 必须清空先前的 steps
	var cleared upstreamTrajectoryResp
	if err := decodeUpstreamTrajectoryStreaming(strings.NewReader(`{"trajectory":{"steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT"}],"steps":null}}`), &cleared); err != nil {
		t.Fatalf("steps null overwrite failed: %v", err)
	}
	if cleared.Trajectory.Steps != nil {
		t.Fatalf("expected nil steps after steps:null, got %+v", cleared.Trajectory.Steps)
	}

	// 3. 尾部垃圾与第二个 JSON 值必须被拒绝
	for _, bad := range []string{
		`{"status":"CASCADE_RUN_STATUS_IDLE"} trailing`,
		`{"status":"CASCADE_RUN_STATUS_IDLE"}{"status":"SECOND"}`,
		`null extra`,
		`{} []`,
	} {
		var tmp upstreamTrajectoryResp
		if err := decodeUpstreamTrajectoryStreaming(strings.NewReader(bad), &tmp); err == nil {
			t.Fatalf("expected trailing content error for %q, got nil", bad)
		}
		if _, err := decodeUpstreamTrajectoryStepsStreaming(strings.NewReader(bad)); err == nil {
			t.Fatalf("expected steps decoder trailing content error for %q, got nil", bad)
		}
	}

	// 4. 截断字段值 {"status": 必须返回 io.ErrUnexpectedEOF（而非裸 io.EOF）
	var trunc upstreamTrajectoryResp
	err := decodeUpstreamTrajectoryStreaming(strings.NewReader(`{"status":`), &trunc)
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("expected io.ErrUnexpectedEOF for truncated field value, got: %v", err)
	}

	// 5. 嵌套深度必须计入外层容器深度
	deepArr := strings.Repeat("[", maxJSONStreamDepth) + strings.Repeat("]", maxJSONStreamDepth)
	var deepOut upstreamTrajectoryResp
	err = decodeUpstreamTrajectoryStreaming(strings.NewReader(`{"x":`+deepArr+`}`), &deepOut)
	if !errors.Is(err, errJSONStreamMaxDepth) {
		t.Fatalf("expected errJSONStreamMaxDepth accounting for enclosing depth, got: %v", err)
	}

	// 6. 尾部空白超出 limitedCountingReader 上限时必须触发 errUpstreamTrajectoryTooLarge
	validPrefix := `{"status":"CASCADE_RUN_STATUS_IDLE"}`
	cr := &limitedCountingReader{
		r:     strings.NewReader(validPrefix + strings.Repeat(" ", 64)),
		limit: int64(len(validPrefix) + 8),
	}
	var overOut upstreamTrajectoryResp
	err = decodeUpstreamTrajectoryStreaming(cr, &overOut)
	if !cr.exceeded && !errors.Is(err, errUpstreamTrajectoryTooLarge) {
		t.Fatalf("expected trailing whitespace overflow to trigger errUpstreamTrajectoryTooLarge, got err=%v exceeded=%v", err, cr.exceeded)
	}
}

func TestReadOneByte_RetainsNonEOFErrorWithByte(t *testing.T) {
	sentinel := errors.New("simulated network reset on boundary byte")
	r := &oneByteErrReader{b: 'x', err: sentinel}
	_, _, err := readOneByte(r)
	if !errors.Is(err, sentinel) {
		t.Fatalf("expected readOneByte to preserve error accompanying byte, got: %v", err)
	}
}

type oneByteErrReader struct {
	b   byte
	err error
}

func (r *oneByteErrReader) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.b
	return 1, r.err
}

type emptyProgressReader struct{}

func (emptyProgressReader) Read(p []byte) (int, error) {
	return 0, nil
}

func TestReadHelpers_ErrNoProgress(t *testing.T) {
	buf := bytes.NewBuffer(make([]byte, 0, 64))
	if _, err := readUpToLimit(buf, emptyProgressReader{}, 16); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("expected readUpToLimit to return io.ErrNoProgress, got: %v", err)
	}
	if _, _, err := readOneByte(emptyProgressReader{}); !errors.Is(err, io.ErrNoProgress) {
		t.Fatalf("expected readOneByte to return io.ErrNoProgress, got: %v", err)
	}
}

func TestReadUpToLimit_NeverOvershootsHugeBufferPoolCap(t *testing.T) {
	// 模拟 2 MiB + 100 KiB 响应，确保 readUpToLimit(buf, r, 2MiB) 不会让 buf.Cap() 超过 PutHugeBuffer 的 4 MiB 上限
	limit := int64(2 * 1024 * 1024)
	payload := bytes.Repeat([]byte("a"), int(limit)+100*1024)

	buf := bytes.NewBuffer(make([]byte, 0, 256*1024))
	n, err := readUpToLimit(buf, bytes.NewReader(payload), limit)
	if err != nil {
		t.Fatalf("readUpToLimit failed: %v", err)
	}
	if n != limit || int64(buf.Len()) != limit {
		t.Fatalf("expected %d bytes read, got n=%d len=%d", limit, n, buf.Len())
	}
	if buf.Cap() > 4*1024*1024 {
		t.Fatalf("expected buf.Cap() <= 4 MiB so PutHugeBuffer reuses it, got %d", buf.Cap())
	}
}

func TestFetchUpstreamTrajectory_ExactRawCacheLimitBoundariesAndGzipTrailerError(t *testing.T) {
	testutil.TempHome(t)
	origRaw := maxRawTrajectoryCacheBytes
	t.Cleanup(func() { maxRawTrajectoryCacheBytes = origRaw })

	// 1. 精确 limit-1 / limit / limit+1 边界测试：把边界直接落在真实解码字段内部，
	// 任意丢字节或重复字节都会导致 JSON 解码失败或字段值损坏。
	body := `{"status":"CASCADE_RUN_STATUS_IDLE","numTotalSteps":1,"trajectory":{"cascadeId":"cid-boundary","steps":[{"type":"CORTEX_STEP_TYPE_USER_INPUT","status":"CORTEX_STEP_STATUS_DONE","userInput":{"userResponse":"EXACT_BOUNDARY_PAYLOAD_TOKEN"}}]}}`
	bodyLen := int64(len(body))

	for _, delta := range []int64{-1, 0, 1} {
		limit := bodyLen + delta
		for _, chunked := range []bool{false, true} {
			name := fmt.Sprintf("limit_delta_%d_chunked_%v", delta, chunked)
			t.Run(name, func(t *testing.T) {
				maxRawTrajectoryCacheBytes = limit
				cid := "cid-boundary-" + name
				ClearTrajectoryCache(cid)
				t.Cleanup(func() { ClearTrajectoryCache(cid) })

				p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
					if !strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
						http.NotFound(w, r)
						return
					}
					w.Header().Set("Content-Type", "application/json")
					if !chunked {
						w.Header().Set("Content-Length", fmt.Sprintf("%d", len(body)))
						_, _ = io.WriteString(w, body)
						return
					}
					flusher, _ := w.(http.Flusher)
					for off := 0; off < len(body); off += 37 {
						end := off + 37
						if end > len(body) {
							end = len(body)
						}
						_, _ = io.WriteString(w, body[off:end])
						if flusher != nil {
							flusher.Flush()
						}
					}
				})
				port, token := p.ActiveUpstream()
				resp, err := p.fetchUpstreamTrajectory(cid, port, token)
				if err != nil {
					t.Fatalf("fetchUpstreamTrajectory failed at limit=%d (bodyLen=%d): %v", limit, bodyLen, err)
				}
				if len(resp.Trajectory.Steps) != 1 || resp.Trajectory.Steps[0].UserInput == nil || resp.Trajectory.Steps[0].UserInput.UserResponse != "EXACT_BOUNDARY_PAYLOAD_TOKEN" {
					t.Fatalf("boundary byte corruption: %+v", resp)
				}
			})
		}
	}

	// 2. 流式 gzip 路径下损坏 CRC 尾部必须报错（不能在闭合 '}' 处提前返回成功而吞掉校验失败）
	t.Run("gzip_corrupt_trailer_rejected", func(t *testing.T) {
		maxRawTrajectoryCacheBytes = 64
		cid := "cid-gzip-corrupt"
		ClearTrajectoryCache(cid)
		t.Cleanup(func() { ClearTrajectoryCache(cid) })

		var gzBuf bytes.Buffer
		gw := gzip.NewWriter(&gzBuf)
		_, _ = io.WriteString(gw, body)
		_ = gw.Close()
		corrupt := append([]byte(nil), gzBuf.Bytes()...)
		// 篡改最后 8 字节 gzip CRC32/ISIZE trailer
		corrupt[len(corrupt)-5] ^= 0xff

		p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(corrupt)
		})
		port, token := p.ActiveUpstream()
		if _, err := p.fetchUpstreamTrajectory(cid, port, token); err == nil {
			t.Fatal("expected corrupt gzip trailer to fail streaming decode, got nil")
		}
	})
}

func TestWatcherTailPatchStartIndex(t *testing.T) {
	makeSteps := func(n int) []TrajectoryStep {
		s := make([]TrajectoryStep, n)
		for i := range s {
			s[i] = TrajectoryStep{Type: "CORTEX_STEP_TYPE_VIEW_FILE", Status: "CORTEX_STEP_STATUS_DONE"}
		}
		return s
	}

	// 全部终态：应返回 len - 4
	allDone := makeSteps(20)
	if got := watcherTailPatchStartIndex(allDone); got != 16 {
		t.Fatalf("expected start index 16 for 20 terminal steps, got %d", got)
	}

	// 早期第 10 步处于 RUNNING：包含前面第 9 步作为不可变终态锚点，返回 9
	earlyRunning := makeSteps(20)
	earlyRunning[10].Status = "CORTEX_STEP_STATUS_RUNNING"
	if got := watcherTailPatchStartIndex(earlyRunning); got != 9 {
		t.Fatalf("expected start index 9 (anchor before RUNNING step 10), got %d", got)
	}

	// 第 3 步处于 WAITING（待审批）：拉回到 2（随后因 < watcherTailPatchMinSkippedPrefix 回退全量）
	earlyWaiting := makeSteps(20)
	earlyWaiting[3].Status = "CORTEX_STEP_STATUS_WAITING"
	if got := watcherTailPatchStartIndex(earlyWaiting); got != 2 {
		t.Fatalf("expected start index 2 (anchor before WAITING step 3), got %d", got)
	}

	// 空状态（未知/未初始化）视为非终态
	emptyStatus := makeSteps(20)
	emptyStatus[9].Status = ""
	if got := watcherTailPatchStartIndex(emptyStatus); got != 8 {
		t.Fatalf("expected start index 8 (anchor before empty-status step 9), got %d", got)
	}
}

func TestFetchTrajectoryDetailsForRunningWatcher_TailPatchSafetyAndIsolation(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-watcher-tail-patch"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	var mu sync.Mutex
	currentStatus := "CASCADE_RUN_STATUS_RUNNING"
	currentStepCount := 20
	latestReply := "initial reply"
	epochTag := "2026-12-14T00:00:00Z"

	var fullCalls atomic.Int32
	var stepCalls atomic.Int32
	var lastStepOffset atomic.Int32

	// 用于阻塞 Watcher 尾部请求以确定性验证单飞隔离与防覆盖
	var blockSteps atomic.Bool
	stepEntered := make(chan struct{}, 4)
	releaseSteps := make(chan struct{})
	var releaseOnce sync.Once
	unlockSteps := func() {
		blockSteps.Store(false)
		releaseOnce.Do(func() { close(releaseSteps) })
	}
	t.Cleanup(unlockSteps)

	makeSteps := func(count int, reply, createdEpoch string) []TrajectoryStep {
		steps := make([]TrajectoryStep, count)
		for i := 0; i < count; i++ {
			steps[i] = TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
				Status: "CORTEX_STEP_STATUS_DONE",
			}
			steps[i].Metadata.CreatedAt = fmt.Sprintf("%s#%d", createdEpoch, i)
		}
		steps[0] = TrajectoryStep{
			Type:      "CORTEX_STEP_TYPE_USER_INPUT",
			Status:    "CORTEX_STEP_STATUS_DONE",
			UserInput: &TrajectoryUserInput{UserResponse: "Run tests"},
		}
		steps[0].Metadata.CreatedAt = createdEpoch + "#0"
		steps[count-1] = TrajectoryStep{
			Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status:          "CORTEX_STEP_STATUS_GENERATING",
			PlannerResponse: &TrajectoryPlannerResponse{Response: reply},
		}
		steps[count-1].Metadata.CreatedAt = fmt.Sprintf("%s#%d", createdEpoch, count-1)
		return steps
	}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			fullCalls.Add(1)
			mu.Lock()
			st, cnt, rep, ep := currentStatus, currentStepCount, latestReply, epochTag
			mu.Unlock()
			resp := map[string]any{
				"status":        st,
				"numTotalSteps": cnt,
				"trajectory": map[string]any{
					"cascadeId": cid,
					"steps":     makeSteps(cnt, rep, ep),
				},
			}
			_ = json.NewEncoder(w).Encode(resp)
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			stepCalls.Add(1)
			if blockSteps.Load() {
				stepEntered <- struct{}{}
				<-releaseSteps
			}
			var req struct {
				StepOffset int `json:"stepOffset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			lastStepOffset.Store(int32(req.StepOffset))
			mu.Lock()
			cnt, rep, ep := currentStepCount, latestReply, epochTag
			mu.Unlock()
			all := makeSteps(cnt, rep, ep)
			if req.StepOffset < 0 || req.StepOffset > len(all) {
				_, _ = w.Write([]byte(`{"steps":[]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"steps": all[req.StepOffset:]})
		default:
			http.NotFound(w, r)
		}
	})

	// 1. 首次冷缓存：必须走全量 GetCascadeTrajectory
	d1, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 20)
	if err != nil {
		t.Fatalf("first fetch failed: %v", err)
	}
	if fullCalls.Load() != 1 || stepCalls.Load() != 0 || d1.TotalSteps != 20 {
		t.Fatalf("expected 1 full call and 0 step calls on cold cache, got full=%d steps=%d total=%d", fullCalls.Load(), stepCalls.Load(), d1.TotalSteps)
	}

	// 2. 稳态 RUNNING 新增 2 步：命中尾部增量拉取，缓存标记为 watcherSpeculative=true
	mu.Lock()
	currentStepCount = 22
	latestReply = "updated streaming reply"
	mu.Unlock()
	d2, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 22)
	if err != nil {
		t.Fatalf("incremental tail fetch failed: %v", err)
	}
	if fullCalls.Load() != 1 || stepCalls.Load() != 1 || lastStepOffset.Load() != 16 {
		t.Fatalf("expected tail patch (full=1, steps=1, offset=16), got full=%d steps=%d offset=%d", fullCalls.Load(), stepCalls.Load(), lastStepOffset.Load())
	}
	if d2.TotalSteps != 22 || d2.Steps[21].PlannerResponse == nil || !strings.Contains(d2.Steps[21].PlannerResponse.Response, "updated streaming reply") {
		t.Fatalf("expected merged 22 steps with updated reply, got %+v", d2.Steps[len(d2.Steps)-1])
	}

	// 3. 250ms 内立刻发生 RUNNING -> IDLE 切换：普通 FetchTrajectoryDetails(cid, 250ms)
	// 绝不能命中上面的 watcherSpeculative 缓存，必须走权威全量拉取拿到最新 IDLE 状态！
	mu.Lock()
	currentStatus = "CASCADE_RUN_STATUS_IDLE"
	latestReply = "final completed reply"
	mu.Unlock()
	dIdle, err := p.FetchTrajectoryDetails(cid, 250*time.Millisecond)
	if err != nil {
		t.Fatalf("authoritative FetchTrajectoryDetails within 250ms failed: %v", err)
	}
	if fullCalls.Load() != 2 || dIdle.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected authoritative full fetch bypassing speculative cache (full=2, status=IDLE), got full=%d status=%q", fullCalls.Load(), dIdle.Status)
	}

	// 切回 RUNNING 准备测试等长回滚重写（same-length revert & regenerate）
	mu.Lock()
	currentStatus = "CASCADE_RUN_STATUS_RUNNING"
	currentStepCount = 22
	latestReply = "branch-A"
	epochTag = "2026-12-14T00:01:00Z"
	mu.Unlock()
	if _, err := p.FetchTrajectoryDetails(cid, 0); err != nil {
		t.Fatalf("re-baseline full fetch failed: %v", err)
	}
	fullBeforeRevert := fullCalls.Load()

	// 4. 外部回滚并重新生成至完全相同的 22 步（epochTag 变化导致重叠锚点 CreatedAt 不匹配）：
	// 必须拒绝跨历史拼接并自动回退全量拉取！
	mu.Lock()
	epochTag = "2026-12-14T00:09:00Z"
	latestReply = "branch-B-same-length"
	mu.Unlock()
	dRevert, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 22)
	if err != nil {
		t.Fatalf("same-length revert fallback failed: %v", err)
	}
	if fullCalls.Load() != fullBeforeRevert+1 {
		t.Fatalf("expected full fetch fallback on same-length revert overlap mismatch, fullCalls=%d want=%d", fullCalls.Load(), fullBeforeRevert+1)
	}
	if dRevert.Steps[0].Metadata.CreatedAt != "2026-12-14T00:09:00Z#0" {
		t.Fatalf("expected full prefix from regenerated branch, got step0 CreatedAt=%q", dRevert.Steps[0].Metadata.CreatedAt)
	}

	// 5. 确定性单飞隔离与并发防覆盖测试：
	// Watcher 尾部补丁阻塞在半路时，普通 FetchTrajectoryDetails(cid, 0) 必须独立走权威全量（不搭便车）；
	// 随后更慢的 Watcher 补丁结束时，绝不能用旧的推测快照覆盖缓存中更新的权威条目！
	fullBeforeConcurrent := fullCalls.Load()
	blockSteps.Store(true)
	watcherDone := make(chan error, 1)
	go func() {
		_, wErr := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 22)
		watcherDone <- wErr
	}()

	select {
	case <-stepEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for watcher tail patch to enter GetCascadeTrajectorySteps")
	}

	mu.Lock()
	currentStatus = "CASCADE_RUN_STATUS_IDLE"
	latestReply = "authoritative-while-watcher-blocked"
	mu.Unlock()

	authDetails, err := p.FetchTrajectoryDetails(cid, 0)
	if err != nil {
		t.Fatalf("concurrent authoritative FetchTrajectoryDetails failed: %v", err)
	}
	if fullCalls.Load() != fullBeforeConcurrent+1 || authDetails.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected concurrent authoritative fetch not to join watcher flight, full=%d status=%q", fullCalls.Load(), authDetails.Status)
	}

	unlockSteps()
	if wErr := <-watcherDone; wErr != nil {
		t.Fatalf("blocked watcher fetch failed: %v", wErr)
	}

	// 验证缓存仍保留权威 IDLE 条目，未被晚到的 Watcher 推测补丁覆写
	defaultTrajCache.trajCacheMu.RLock()
	cached := defaultTrajCache.trajCache[cid]
	defaultTrajCache.trajCacheMu.RUnlock()
	if cached == nil || cached.watcherSpeculative || cached.data == nil || cached.data.Status != "CASCADE_RUN_STATUS_IDLE" {
		t.Fatalf("expected authoritative IDLE cache entry to remain intact, got %+v", cached)
	}

	// 5b. dirtyFromIdx == prevLen 且带非空 liveStatus 时：Watcher 路径仍必须标记 watcherSpeculative=true
	// 并往回找 1 个终态锚点，确保等长回滚能被识别、且 250ms 内普通调用不会命中推测缓存。
	mu.Lock()
	currentStatus = "CASCADE_RUN_STATUS_RUNNING"
	currentStepCount = 22
	latestReply = "dirty-at-end"
	epochTag = "2026-12-14T00:10:00Z"
	mu.Unlock()
	if _, err := p.FetchTrajectoryDetails(cid, 0); err != nil {
		t.Fatalf("baseline fetch for dirtyFrom==prevLen failed: %v", err)
	}
	defaultTrajCache.trajCacheMu.Lock()
	if e := defaultTrajCache.trajCache[cid]; e != nil {
		e.dirtyFromIdx = 22 // dirtyFrom == prevLen
		e.liveStatus = "CASCADE_RUN_STATUS_RUNNING"
		e.expectedTotalSteps = 22
	}
	defaultTrajCache.trajCacheMu.Unlock()

	fullBeforeDirtyEnd := fullCalls.Load()
	if _, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 22); err != nil {
		t.Fatalf("watcher fetch with dirtyFrom==prevLen failed: %v", err)
	}
	if fullCalls.Load() != fullBeforeDirtyEnd {
		t.Fatalf("expected tail patch with terminal anchor rollback (no full call), got full=%d want=%d", fullCalls.Load(), fullBeforeDirtyEnd)
	}
	if lastStepOffset.Load() >= 21 {
		t.Fatalf("expected stepOffset to roll back to terminal anchor (<21), got %d", lastStepOffset.Load())
	}
	defaultTrajCache.trajCacheMu.RLock()
	cachedAfterDirty := defaultTrajCache.trajCache[cid]
	defaultTrajCache.trajCacheMu.RUnlock()
	if cachedAfterDirty == nil || !cachedAfterDirty.watcherSpeculative {
		t.Fatalf("expected watcher dirty-tail patch with liveStatus to still be marked watcherSpeculative=true")
	}

	// 5c. ClearTrajectoryCache 必须同时忘记 watcher-tail 单飞键
	trajFlights.mu.Lock()
	trajFlights.calls[watcherTailFlightPrefix+cid] = &trajFlightCall{done: make(chan struct{})}
	trajFlights.mu.Unlock()
	ClearTrajectoryCache(cid)
	trajFlights.mu.Lock()
	_, stillPresent := trajFlights.calls[watcherTailFlightPrefix+cid]
	trajFlights.mu.Unlock()
	if stillPresent {
		t.Fatal("expected ClearTrajectoryCache to forget watcher-tail singleflight key")
	}

	// 重建基线供步骤 6 验证 30s 全量对齐
	if _, err := p.FetchTrajectoryDetails(cid, 0); err != nil {
		t.Fatalf("re-baseline before 30s check failed: %v", err)
	}

	// 6. 距上次全量拉取超过 watcherTailPatchMaxFullAge（30s）：即使存在 dirtyFromIdx>0 也必须触发全量对齐
	mu.Lock()
	currentStatus = "CASCADE_RUN_STATUS_RUNNING"
	mu.Unlock()
	defaultTrajCache.trajCacheMu.Lock()
	if e := defaultTrajCache.trajCache[cid]; e != nil {
		e.lastFullFetchedAt = time.Now().Add(-watcherTailPatchMaxFullAge - time.Second)
		e.dirtyFromIdx = 18
		e.expectedTotalSteps = 22
	}
	defaultTrajCache.trajCacheMu.Unlock()

	fullBeforeAge := fullCalls.Load()
	if _, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 0, "CASCADE_RUN_STATUS_RUNNING", 22); err != nil {
		t.Fatalf("30s max full age reconciliation failed: %v", err)
	}
	if fullCalls.Load() != fullBeforeAge+1 {
		t.Fatalf("expected full fetch after 30s even with dirtyFromIdx>0, got fullCalls=%d want=%d", fullCalls.Load(), fullBeforeAge+1)
	}
}

func TestStepsShareImmutableIdentity_TerminalStatusAndTopLevelToolCall(t *testing.T) {
	prev := TrajectoryStep{
		Type:   "CORTEX_STEP_TYPE_RUN_COMMAND",
		Status: "CORTEX_STEP_STATUS_DONE",
		ToolCall: &struct {
			ID            string `json:"id"`
			Name          string `json:"name"`
			ToolSummary   string `json:"toolSummary,omitempty"`
			ToolAction    string `json:"toolAction,omitempty"`
			ArgumentsJson string `json:"argumentsJson,omitempty"`
		}{ID: "call-old"},
	}

	// 同终态且顶层 ToolCall.ID 一致 -> 视为相同步骤
	same := prev
	if !stepsShareImmutableIdentity(prev, same) {
		t.Fatal("expected identical terminal steps to share identity")
	}

	// 终态回退为非终态（如外部回滚后重新生成同类型步骤且 CreatedAt 尚未填充）-> 拒绝拼接
	regressed := prev
	regressed.Status = "CORTEX_STEP_STATUS_RUNNING"
	if stepsShareImmutableIdentity(prev, regressed) {
		t.Fatal("expected terminal->non-terminal status change to fail identity check")
	}

	// 终态发生变化（如 DONE -> ERROR）-> 拒绝拼接
	diffTerm := prev
	diffTerm.Status = "CORTEX_STEP_STATUS_ERROR"
	if stepsShareImmutableIdentity(prev, diffTerm) {
		t.Fatal("expected terminal status mismatch to fail identity check")
	}

	// 顶层 ToolCall.ID 变化 -> 拒绝拼接
	diffCall := prev
	diffCall.ToolCall = &struct {
		ID            string `json:"id"`
		Name          string `json:"name"`
		ToolSummary   string `json:"toolSummary,omitempty"`
		ToolAction    string `json:"toolAction,omitempty"`
		ArgumentsJson string `json:"argumentsJson,omitempty"`
	}{ID: "call-new"}
	if stepsShareImmutableIdentity(prev, diffCall) {
		t.Fatal("expected top-level ToolCall.ID mismatch to fail identity check")
	}
}

func TestFetchTrajectoryDetailsForRunningWatcher_LiveStreamPreservesAuthoritativeCache(t *testing.T) {
	testutil.TempHome(t)
	const cid = "cid-watcher-live-stream-no-taint"
	ClearTrajectoryCache(cid)
	t.Cleanup(func() { ClearTrajectoryCache(cid) })

	var mu sync.Mutex
	curSteps := 20
	curReply := "stream-1"
	var fullCalls atomic.Int32
	var stepCalls atomic.Int32

	makeSteps := func(count int, reply string) []TrajectoryStep {
		steps := make([]TrajectoryStep, count)
		for i := 0; i < count; i++ {
			steps[i] = TrajectoryStep{
				Type:   "CORTEX_STEP_TYPE_VIEW_FILE",
				Status: "CORTEX_STEP_STATUS_DONE",
			}
			steps[i].Metadata.CreatedAt = fmt.Sprintf("2026-12-14T02:00:%02dZ", i%60)
		}
		steps[0] = TrajectoryStep{
			Type:      "CORTEX_STEP_TYPE_USER_INPUT",
			Status:    "CORTEX_STEP_STATUS_DONE",
			UserInput: &TrajectoryUserInput{UserResponse: "Stream test"},
		}
		steps[count-1] = TrajectoryStep{
			Type:            "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status:          "CORTEX_STEP_STATUS_GENERATING",
			PlannerResponse: &TrajectoryPlannerResponse{Response: reply},
		}
		return steps
	}

	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		cnt, rep := curSteps, curReply
		mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectory"):
			fullCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"status":        "CASCADE_RUN_STATUS_RUNNING",
				"numTotalSteps": cnt,
				"trajectory": map[string]any{
					"cascadeId": cid,
					"steps":     makeSteps(cnt, rep),
				},
			})
		case strings.HasSuffix(r.URL.Path, "/GetCascadeTrajectorySteps"):
			stepCalls.Add(1)
			var req struct {
				StepOffset int `json:"stepOffset"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			all := makeSteps(cnt, rep)
			if req.StepOffset < 0 || req.StepOffset > len(all) {
				_, _ = w.Write([]byte(`{"steps":[]}`))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"steps": all[req.StepOffset:]})
		default:
			http.NotFound(w, r)
		}
	})

	// 建立基线缓存
	if _, err := p.FetchTrajectoryDetails(cid, 0); err != nil {
		t.Fatalf("baseline fetch failed: %v", err)
	}
	if fullCalls.Load() != 1 {
		t.Fatalf("expected 1 baseline full call, got %d", fullCalls.Load())
	}

	// 模拟活跃前端已建立 StreamAgentStateUpdates 实时流订阅（IsLive == true）
	p.agentStateHub.mu.Lock()
	if p.agentStateHub.slots == nil {
		p.agentStateHub.slots = make(map[string]*agentStateStreamSlot)
	}
	p.agentStateHub.slots[cid] = &agentStateStreamSlot{
		cascadeID: cid,
		live:      true,
		status:    "CASCADE_RUN_STATUS_RUNNING",
		statusAt:  time.Now(),
	}
	p.agentStateHub.mu.Unlock()
	t.Cleanup(func() {
		p.agentStateHub.mu.Lock()
		delete(p.agentStateHub.slots, cid)
		p.agentStateHub.mu.Unlock()
	})

	// 模拟实时流推送 stepsUpdate（例如处于 65ms 合并窗口内），此时 Watcher 恰好触发轮询
	mu.Lock()
	curSteps = 21
	curReply = "stream-2"
	mu.Unlock()
	noteTrajectoryStepsDirty(cid, true, 19, 21, "CASCADE_RUN_STATUS_RUNNING")

	dWatcher, err := p.FetchTrajectoryDetailsForRunningWatcher(cid, 250*time.Millisecond, "CASCADE_RUN_STATUS_RUNNING", 21)
	if err != nil {
		t.Fatalf("watcher fetch with live stream failed: %v", err)
	}
	if dWatcher.TotalSteps != 21 || fullCalls.Load() != 1 || stepCalls.Load() != 1 {
		t.Fatalf("expected authoritative Phase-2 incremental patch (full=1, steps=1, total=21), got full=%d steps=%d total=%d",
			fullCalls.Load(), stepCalls.Load(), dWatcher.TotalSteps)
	}

	// 验证 trajCache 未被标记为 watcherSpeculative=true
	defaultTrajCache.trajCacheMu.RLock()
	cached := defaultTrajCache.trajCache[cid]
	defaultTrajCache.trajCacheMu.RUnlock()
	if cached == nil || cached.watcherSpeculative {
		t.Fatalf("expected live-stream watcher fetch not to taint trajCache with watcherSpeculative=true, got %+v", cached)
	}

	// 前端实时流紧接着在 250ms 内唤醒时应直接 0-RPC 命中缓存，不回退全量拉取
	if _, err := p.FetchTrajectoryDetails(cid, 250*time.Millisecond); err != nil {
		t.Fatalf("immediate authoritative cache hit failed: %v", err)
	}
	if fullCalls.Load() != 1 || stepCalls.Load() != 1 {
		t.Fatalf("expected 0-RPC cache hit for active stream after watcher poll, got full=%d steps=%d", fullCalls.Load(), stepCalls.Load())
	}

	// 下一帧 stepsUpdate 仍应保持 Phase-2 增量更新而非被迫退回全量
	mu.Lock()
	curSteps = 22
	curReply = "stream-3"
	mu.Unlock()
	noteTrajectoryStepsDirty(cid, true, 20, 22, "CASCADE_RUN_STATUS_RUNNING")
	dStream, err := p.FetchTrajectoryDetails(cid, 250*time.Millisecond)
	if err != nil {
		t.Fatalf("subsequent stream incremental fetch failed: %v", err)
	}
	if dStream.TotalSteps != 22 || fullCalls.Load() != 1 || stepCalls.Load() != 2 {
		t.Fatalf("expected subsequent stream update to stay incremental (full=1, steps=2, total=22), got full=%d steps=%d total=%d",
			fullCalls.Load(), stepCalls.Load(), dStream.TotalSteps)
	}
}

func BenchmarkDecodeUpstreamTrajectoryStreaming(b *testing.B) {
	// 构造 ~2.2 MiB 含大量未消费上游字段的轨迹 JSON（还原真实线上 streaming 热点）
	var sb strings.Builder
	sb.WriteString(`{"status":"CASCADE_RUN_STATUS_RUNNING","numTotalSteps":60,"generatorMetadata":[`)
	for i := 0; i < 400; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(`{"stepIndex":`)
		sb.WriteString(fmt.Sprintf("%d", i))
		sb.WriteString(`,"model":"MODEL_X","usage":{"promptTokens":12345,"outputTokens":678,"cacheReadTokens":90000},"rawTrace":{"tokens":["a","b","c","d","e","f","g","h"],"padding":"`)
		sb.WriteString(strings.Repeat("m", 4096))
		sb.WriteString(`"}}`)
	}
	sb.WriteString(`],"trajectory":{"cascadeId":"cid-bench","steps":[`)
	for i := 0; i < 60; i++ {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(fmt.Sprintf(`{"type":"CORTEX_STEP_TYPE_VIEW_FILE","status":"CORTEX_STEP_STATUS_DONE","viewFile":{"absolutePathUri":"file:///tmp/f%d.go","startLine":1,"endLine":50},"extra":"%s"}`, i, strings.Repeat("x", 8192)))
	}
	sb.WriteString(`]}}`)
	payload := []byte(sb.String())

	b.ReportAllocs()
	b.SetBytes(int64(len(payload)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var out upstreamTrajectoryResp
		if err := decodeUpstreamTrajectoryStreaming(bytes.NewReader(payload), &out); err != nil {
			b.Fatal(err)
		}
	}
}
