package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/color"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

// TestPhase1EnrichSummariesHierarchyStampAndSingleflight verifies #9.5 and #9.12:
// unchanged SQLite DB+WAL skips full rescans for cached running conversations,
// concurrent callers coalesce via singleflight, WAL mutation triggers rescan,
// and hierarchyCache stays bounded.
func TestPhase1EnrichSummariesHierarchyStampAndSingleflight(t *testing.T) {
	home := testutil.TempHome(t)

	// Isolate activeAntigravityDataDir so getAntigravityDBPath uses our temp HOME.
	activeAntigravityDataDirMu.RLock()
	prevDataDir := activeAntigravityDataDir
	activeAntigravityDataDirMu.RUnlock()
	setActiveAntigravityDataDir("")
	t.Cleanup(func() {
		setActiveAntigravityDataDir(prevDataDir)
	})

	dbDir := filepath.Join(home, ".gemini", "antigravity")
	if err := os.MkdirAll(dbDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbPath := filepath.Join(dbDir, "conversation_summaries.db")
	if err := os.WriteFile(dbPath, []byte("sqlite-placeholder-v1"), 0o600); err != nil {
		t.Fatalf("write db: %v", err)
	}

	var scanCalls atomic.Int32
	origReader := readConversationSummariesPureGo
	readConversationSummariesPureGo = func(path string) ([]cockpit.PureConversationSummaryRow, error) {
		scanCalls.Add(1)
		time.Sleep(25 * time.Millisecond)
		return []cockpit.PureConversationSummaryRow{
			{ConversationID: "p1-root", ParentConversationID: "", NestingDepth: 0},
			{ConversationID: "p1-child", ParentConversationID: "p1-root", NestingDepth: 1},
		}, nil
	}
	t.Cleanup(func() {
		readConversationSummariesPureGo = origReader
	})

	hierarchyMu.Lock()
	origCache := hierarchyCache
	origStamp := hierarchyDBStamp
	origStampVal := hierarchyDBStampVal
	origStampByPath := hierarchyDBStampByPath
	hierarchyCache = make(map[string]hierarchyMeta)
	hierarchyDBStamp = ""
	hierarchyDBStampVal = sqliteDBStampKey{}
	hierarchyDBStampByPath = make(map[string]sqliteDBStampKey)
	hierarchyMu.Unlock()
	t.Cleanup(func() {
		hierarchyMu.Lock()
		hierarchyCache = origCache
		hierarchyDBStamp = origStamp
		hierarchyDBStampVal = origStampVal
		hierarchyDBStampByPath = origStampByPath
		hierarchyMu.Unlock()
	})

	// 1. Cold concurrent burst: 12 callers must coalesce into 1 singleflight scan.
	const workers = 12
	var ready sync.WaitGroup
	ready.Add(workers)
	start := make(chan struct{})
	var wg sync.WaitGroup
	errs := make(chan string, workers*2)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sums := map[string]map[string]interface{}{
				"p1-root":  {"status": "CASCADE_RUN_STATUS_RUNNING"},
				"p1-child": {"status": "CASCADE_RUN_STATUS_COMPLETED"},
			}
			ready.Done()
			<-start
			EnrichSummariesHierarchy(context.Background(), sums)
			if got := sums["p1-child"]["parentConversationId"]; got != "p1-root" {
				errs <- fmt.Sprintf("expected parentConversationId=p1-root, got %v", got)
			}
			if got := sums["p1-child"]["nestingDepth"]; got != 1 {
				errs <- fmt.Sprintf("expected nestingDepth=1, got %v", got)
			}
		}()
	}
	ready.Wait()
	close(start)
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatal(e)
	}
	if got := scanCalls.Load(); got != 1 {
		t.Fatalf("expected 1 coalesced cold scan, got %d", got)
	}

	// 2. Repeated polls while root is RUNNING and DB+WAL unchanged: 0 extra scans.
	for i := 0; i < 10; i++ {
		sums := map[string]map[string]interface{}{
			"p1-root":  {"status": "CASCADE_RUN_STATUS_RUNNING"},
			"p1-child": {"status": "CASCADE_RUN_STATUS_COMPLETED"},
		}
		EnrichSummariesHierarchy(context.Background(), sums)
		if sums["p1-child"]["parentConversationId"] != "p1-root" {
			t.Fatalf("poll %d lost parentConversationId", i)
		}
	}
	if got := scanCalls.Load(); got != 1 {
		t.Fatalf("expected 0 extra scans on unchanged DB+WAL, total scans=%d", got)
	}

	// 3. Mutate WAL file: next RUNNING poll must detect stamp change and rescan exactly once.
	walPath := dbPath + "-wal"
	if err := os.WriteFile(walPath, []byte("wal-frame-1"), 0o600); err != nil {
		t.Fatalf("write wal: %v", err)
	}
	sums := map[string]map[string]interface{}{
		"p1-root":  {"status": "CASCADE_RUN_STATUS_RUNNING"},
		"p1-child": {"status": "CASCADE_RUN_STATUS_COMPLETED"},
	}
	EnrichSummariesHierarchy(context.Background(), sums)
	if got := scanCalls.Load(); got != 2 {
		t.Fatalf("expected rescan after WAL write (total=2), got %d", got)
	}

	// 4. Bounded eviction cap (#9.12): verify hierarchyCache never exceeds maxHierarchyCacheEntries.
	hierarchyMu.Lock()
	for i := 0; i < maxHierarchyCacheEntries+256; i++ {
		cid := fmt.Sprintf("evict-cid-%d", i)
		if len(hierarchyCache) >= maxHierarchyCacheEntries {
			pruneHierarchyCacheLocked()
		}
		hierarchyCache[cid] = hierarchyMeta{}
	}
	cacheLen := len(hierarchyCache)
	hierarchyMu.Unlock()
	if cacheLen > maxHierarchyCacheEntries {
		t.Fatalf("hierarchyCache exceeded cap: len=%d > max=%d", cacheLen, maxHierarchyCacheEntries)
	}
}

// TestPhase1SummaryEnrichmentConcurrentReadWriteRace verifies #9.6:
// GetFresh uses an RLock fast path with disk load outside lock under concurrent R/W traffic.
func TestPhase1SummaryEnrichmentConcurrentReadWriteRace(t *testing.T) {
	dir := t.TempDir()
	storePath := filepath.Join(dir, "summary_enrichment.json")

	// Seed a persisted file on disk to exercise cold load outside lock + singleflight.
	seed := `{"version":1,"entries":{"cid-seed":{"cascadeId":"cid-seed","stepCount":5,"lastModifiedTime":"2026-12-08T00:00:00Z","hasError":true,"errorMessage":"boom","updatedAtUnix":1796688000}}}`
	if err := os.WriteFile(storePath, []byte(seed), 0o600); err != nil {
		t.Fatalf("write seed: %v", err)
	}

	store := newSummaryEnrichmentStore()
	store.customPath = storePath
	t.Cleanup(func() {
		_ = store.Flush()
	})

	const readers = 12
	const writers = 4
	var wg sync.WaitGroup
	readErrs := make(chan string, readers)

	for i := 0; i < readers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 40; j++ {
				e, ok := store.GetFresh("cid-seed", 5, "2026-12-08T00:00:00Z", "CASCADE_RUN_STATUS_COMPLETED")
				if !ok || !e.HasError || e.ErrorMessage != "boom" {
					readErrs <- fmt.Sprintf("unexpected cid-seed entry: ok=%v entry=%+v", ok, e)
					return
				}
			}
		}()
	}

	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			cid := fmt.Sprintf("cid-writer-%d", id)
			for j := 1; j <= 10; j++ {
				store.RecordFromDetails(
					cid,
					j,
					"2026-12-08T00:01:00Z",
					"CASCADE_RUN_STATUS_COMPLETED",
					TrajectoryDetails{
						CascadeID:  cid,
						Status:     "CASCADE_RUN_STATUS_COMPLETED",
						TotalSteps: j,
					},
					false,
				)
				if j%5 == 0 {
					_ = store.Flush()
				}
			}
		}(w)
	}

	wg.Wait()
	close(readErrs)
	for msg := range readErrs {
		t.Fatal(msg)
	}

	if e, ok := store.GetFresh("cid-writer-0", 10, "2026-12-08T00:01:00Z", "CASCADE_RUN_STATUS_COMPLETED"); !ok || e.StepCount != 10 {
		t.Fatalf("expected persisted writer entry, ok=%v entry=%+v", ok, e)
	}
}

// TestPhase1SwarmLockFreeConcurrency verifies #9.6:
// resolveSwarmDirInBase and readSwarmBoardWindow run all disk I/O outside global mutexes
// with per-key singleflight and immutable snapshots safely under -race.
func TestPhase1SwarmLockFreeConcurrency(t *testing.T) {
	brainBase := t.TempDir()
	coordID := "11111111-1111-1111-1111-111111111111"
	workerID := "22222222-2222-2222-2222-222222222222"
	nonSwarmID := "33333333-3333-3333-3333-333333333333"

	swarmDir := filepath.Join(brainBase, coordID, ".system_generated", "swarm")
	if err := os.MkdirAll(swarmDir, 0o755); err != nil {
		t.Fatalf("mkdir swarm: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(brainBase, nonSwarmID), 0o755); err != nil {
		t.Fatalf("mkdir non-swarm: %v", err)
	}
	membersPath := filepath.Join(swarmDir, "members.json")
	membersJSON := fmt.Sprintf(`{"members":{"worker":{"conversation_id":%q}}}`, workerID)
	if err := os.WriteFile(membersPath, []byte(membersJSON), 0o600); err != nil {
		t.Fatalf("write members.json: %v", err)
	}

	boardPath := filepath.Join(swarmDir, "board.jsonl")
	if err := os.WriteFile(boardPath, []byte(`{"seq":1,"agent":"coordinator","text":"init"}`+"\n"), 0o600); err != nil {
		t.Fatalf("write board.jsonl: %v", err)
	}

	t.Cleanup(func() {
		swarmCoordMu.Lock()
		delete(swarmTopologyByBase, brainBase)
		delete(memberToCoordCache, workerID)
		swarmCoordMu.Unlock()
		swarmBoardCacheMu.Lock()
		delete(swarmBoardCache, boardPath)
		swarmBoardCacheMu.Unlock()
	})

	// 1. Concurrent resolveSwarmDirInBase readers + mtime bump writer.
	var wg sync.WaitGroup
	errCh := make(chan string, 32)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 25; j++ {
				dir, cid := resolveSwarmDirInBase(brainBase, workerID)
				if dir != swarmDir || cid != coordID {
					errCh <- fmt.Sprintf("resolveSwarmDirInBase(worker) = (%q,%q), want (%q,%q)", dir, cid, swarmDir, coordID)
					return
				}
				ndir, ncid := resolveSwarmDirInBase(brainBase, nonSwarmID)
				if ndir != "" || ncid != "" {
					errCh <- fmt.Sprintf("resolveSwarmDirInBase(nonSwarm) = (%q,%q), want empty", ndir, ncid)
					return
				}
			}
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		base := time.Now().Add(time.Second)
		for j := 0; j < 8; j++ {
			ts := base.Add(time.Duration(j) * 10 * time.Millisecond)
			_ = os.Chtimes(membersPath, ts, ts)
			time.Sleep(2 * time.Millisecond)
		}
	}()
	wg.Wait()

	// 2. Concurrent readSwarmBoardWindow readers while appending lines to board.jsonl.
	var bwg sync.WaitGroup
	doneAppend := make(chan struct{})
	bwg.Add(1)
	go func() {
		defer bwg.Done()
		defer close(doneAppend)
		f, err := os.OpenFile(boardPath, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			errCh <- fmt.Sprintf("open board append: %v", err)
			return
		}
		defer f.Close()
		for seq := 2; seq <= 20; seq++ {
			line := fmt.Sprintf(`{"seq":%d,"agent":"worker","text":"msg-%d"}`+"\n", seq, seq)
			if _, err := f.WriteString(line); err != nil {
				errCh <- fmt.Sprintf("append seq %d: %v", seq, err)
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()

	for i := 0; i < 10; i++ {
		bwg.Add(1)
		go func() {
			defer bwg.Done()
			for {
				fi, err := os.Stat(boardPath)
				if err == nil {
					msgs, latest, total, _, counts, lastSeqs := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 0, 50)
					if latest < 1 || total < 1 || len(msgs) < 1 {
						errCh <- fmt.Sprintf("invalid board window: latest=%d total=%d msgs=%d", latest, total, len(msgs))
						return
					}
					// Mutate returned maps to prove callers receive isolated copies.
					counts["mutated"] = 999
					lastSeqs["mutated"] = 999
				}
				select {
				case <-doneAppend:
					return
				default:
				}
			}
		}()
	}
	bwg.Wait()
	close(errCh)
	for e := range errCh {
		t.Fatal(e)
	}

	fi, err := os.Stat(boardPath)
	if err != nil {
		t.Fatalf("stat final board: %v", err)
	}
	msgs, latest, total, _, counts, lastSeqs := readSwarmBoardWindow(boardPath, fi.ModTime().UnixNano(), fi.Size(), 0, 0, 50)
	if latest != 20 || total != 20 || len(msgs) != 20 {
		t.Fatalf("expected 20 messages (latest=20), got latest=%d total=%d len=%d", latest, total, len(msgs))
	}
	if counts["worker"] != 19 || lastSeqs["worker"] != 20 {
		t.Fatalf("unexpected worker stats: counts=%v lastSeqs=%v", counts, lastSeqs)
	}
}

// TestPhase1DesktopRPCCacheSingleflightAndHeaderCloneRace verifies #9.7:
// handleGetCascadeNuxes and handleGetAuthStatus coalesce concurrent misses via singleflight,
// clone []string header slices so concurrent downstream header mutation never races under -race,
// and honor invalidateDesktopRPCCaches().
func TestPhase1DesktopRPCCacheSingleflightAndHeaderCloneRace(t *testing.T) {
	cases := []struct {
		name string
		path string
		call func(p *Proxy, w http.ResponseWriter, r *http.Request, rp http.Handler, path string)
	}{
		{
			name: "GetCascadeNuxes",
			path: "/exa.language_server_pb.LanguageServerService/GetCascadeNuxes",
			call: func(p *Proxy, w http.ResponseWriter, r *http.Request, rp http.Handler, path string) {
				p.handleGetCascadeNuxes(w, r, rp, path)
			},
		},
		{
			name: "GetAuthStatus",
			path: "/exa.language_server_pb.LanguageServerService/GetAuthStatus",
			call: func(p *Proxy, w http.ResponseWriter, r *http.Request, rp http.Handler, path string) {
				p.handleGetAuthStatus(w, r, rp, path)
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			testutil.TempHome(t)
			p := NewProxy(inspector.NewInspector(time.Hour))
			t.Cleanup(p.Shutdown)
			var upstreamHits atomic.Int32
			mockRP := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				upstreamHits.Add(1)
				time.Sleep(40 * time.Millisecond)
				w.Header().Set("Content-Type", "application/json")
				w.Header()["Vary"] = []string{"Origin"}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{"ok":true}`))
			})

			// 1. Concurrent cold misses must coalesce into exactly 1 upstream fetch.
			const callers = 12
			var wg sync.WaitGroup
			errCh := make(chan string, callers*2)
			for i := 0; i < callers; i++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader("{}"))
					rec := httptest.NewRecorder()
					tc.call(p, rec, req, mockRP, tc.path)
					if rec.Code != http.StatusOK || rec.Body.String() != `{"ok":true}` {
						errCh <- fmt.Sprintf("cold call status=%d body=%q", rec.Code, rec.Body.String())
						return
					}
					// Mutate returned header slices (simulating GzipHandler adding Vary).
					rec.Header().Add("Vary", "Accept-Encoding")
				}()
			}
			wg.Wait()
			if got := upstreamHits.Load(); got != 1 {
				t.Fatalf("expected 1 coalesced upstream call, got %d", got)
			}

			// 2. Concurrent warm cache HITs with aggressive header mutation under -race.
			for i := 0; i < 16; i++ {
				wg.Add(1)
				go func(idx int) {
					defer wg.Done()
					for j := 0; j < 20; j++ {
						req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader("{}"))
						rec := httptest.NewRecorder()
						tc.call(p, rec, req, mockRP, tc.path)
						if rec.Code != http.StatusOK || rec.Header().Get("X-Gateway-Cache") != "HIT" {
							errCh <- fmt.Sprintf("warm hit failed: code=%d cache=%q", rec.Code, rec.Header().Get("X-Gateway-Cache"))
							return
						}
						if got := rec.Header().Values("Vary"); len(got) != 1 || got[0] != "Origin" {
							errCh <- fmt.Sprintf("cached Vary slice corrupted: %v", got)
							return
						}
						rec.Header().Add("Vary", fmt.Sprintf("Mutated-%d-%d", idx, j))
						rec.Header().Set("Content-Type", "text/plain")
					}
				}(i)
			}
			wg.Wait()
			close(errCh)
			for e := range errCh {
				t.Fatal(e)
			}
			if got := upstreamHits.Load(); got != 1 {
				t.Fatalf("warm hits should not call upstream, got %d", got)
			}

			// 3. Invalidation clears cache and triggers fresh upstream fetch.
			p.invalidateDesktopRPCCaches()
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader("{}"))
			rec := httptest.NewRecorder()
			tc.call(p, rec, req, mockRP, tc.path)
			if rec.Code != http.StatusOK || upstreamHits.Load() != 2 {
				t.Fatalf("expected fresh fetch after invalidation (hits=2), code=%d hits=%d", rec.Code, upstreamHits.Load())
			}
		})
	}
}

// TestPhase1ModifyResponseCapAndSinglePassFileTypes verifies #9.8:
// single-pass replaceFileTypeEnums accuracy/zero-copy and ReverseProxy.ModifyResponse
// bounded buffering with seamless streaming fallback above the size limit.
func TestPhase1ModifyResponseCapAndSinglePassFileTypes(t *testing.T) {
	// 1. Single-pass replaceFileTypeEnums unit checks.
	noMatch := []byte(`{"entries":[{"name":"a.go","type":1}]}`)
	outNoMatch := replaceFileTypeEnums(noMatch)
	if !bytes.Equal(outNoMatch, noMatch) || &outNoMatch[0] != &noMatch[0] {
		t.Fatalf("expected zero-copy return when no FILE_TYPE_ token present")
	}

	mixed := []byte(`{"a":"FILE_TYPE_FILE","b":"FILE_TYPE_DIRECTORY","c":"FILE_TYPE_SYMLINK","d":"FILE_TYPE_UNSPECIFIED","e":"FILE_TYPE_CUSTOM","f":"FILE_TYPE_FILE"}`)
	want := `{"a":1,"b":2,"c":3,"d":0,"e":"FILE_TYPE_CUSTOM","f":1}`
	if got := string(replaceFileTypeEnums(mixed)); got != want {
		t.Fatalf("replaceFileTypeEnums mismatch:\n got: %s\nwant: %s", got, want)
	}

	// 2. ReverseProxy.ModifyResponse cap + gzip + streaming fallback over HTTPS.
	testutil.TempHome(t)
	origLimit := fileTypeNormalizeLimitBytes
	fileTypeNormalizeLimitBytes = 4096
	t.Cleanup(func() {
		fileTypeNormalizeLimitBytes = origLimit
	})

	largePayload := `{"entries":[{"fileType":"FILE_TYPE_FILE","pad":"` + strings.Repeat("x", 12*1024) + `"}]}`
	smallPayload := `{"entries":[{"fileType":"FILE_TYPE_DIRECTORY"},{"fileType":"FILE_TYPE_FILE"}]}`

	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasSuffix(r.URL.Path, "/ReadDir") && r.URL.Query().Get("size") == "large":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(largePayload))
		case strings.HasSuffix(r.URL.Path, "/ReadDir"):
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Encoding", "gzip")
			w.WriteHeader(http.StatusOK)
			gz := gzip.NewWriter(w)
			_, _ = gz.Write([]byte(smallPayload))
			_ = gz.Close()
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(upstream.Close)

	u, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatalf("parse upstream url: %v", err)
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse upstream port: %v", err)
	}

	p := NewProxy(inspector.NewInspector(time.Hour))
	p.updateUpstream(inspector.InstanceInfo{Port: port, CSRFToken: "tok", IsHealthy: true})
	t.Cleanup(p.Shutdown)

	p.mu.RLock()
	rp := p.activeProxy
	p.mu.RUnlock()
	if rp == nil {
		t.Fatalf("expected active ReverseProxy")
	}

	// Small gzipped /ReadDir should decompress and normalize enums.
	reqSmall := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/ReadDir", strings.NewReader("{}"))
	recSmall := httptest.NewRecorder()
	rp.ServeHTTP(recSmall, reqSmall)
	if recSmall.Code != http.StatusOK {
		t.Fatalf("small ReadDir status=%d", recSmall.Code)
	}
	wantSmall := `{"entries":[{"fileType":2},{"fileType":1}]}`
	if got := recSmall.Body.String(); got != wantSmall {
		t.Fatalf("small ReadDir body=%q, want %q", got, wantSmall)
	}

	// Large /ReadDir (>4 KiB cap) must stream intact without buffering failure or truncation.
	reqLarge := httptest.NewRequest(http.MethodPost, "/exa.language_server_pb.LanguageServerService/ReadDir?size=large", strings.NewReader("{}"))
	recLarge := httptest.NewRecorder()
	rp.ServeHTTP(recLarge, reqLarge)
	if recLarge.Code != http.StatusOK {
		t.Fatalf("large ReadDir status=%d", recLarge.Code)
	}
	gotLarge, err := io.ReadAll(recLarge.Body)
	if err != nil {
		t.Fatalf("read large body: %v", err)
	}
	if string(gotLarge) != largePayload {
		t.Fatalf("large ReadDir streamed body mismatch: got len=%d want len=%d", len(gotLarge), len(largePayload))
	}
}

// TestPhase1SafeGoPanicRecoveryAndFlightGuard verifies #9.9:
// safeGo catches panics, runs inner cleanup defers first, increments safeGoPanicCount,
// and flightGroup.doCtx returns errFlightPanicked to all waiters without deadlock.
func TestPhase1SafeGoPanicRecoveryAndFlightGuard(t *testing.T) {
	before := safeGoPanicCount.Load()
	cleaned := make(chan struct{})
	safeGo("test.intentionalPanic", func() {
		defer close(cleaned)
		panic("phase1-simulated-panic")
	})

	select {
	case <-cleaned:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for cleanup defer inside safeGo")
	}

	// safeGo's outer recover defer runs right after inner defers; wait briefly for counter increment.
	deadline := time.Now().Add(2 * time.Second)
	for safeGoPanicCount.Load() <= before {
		if time.Now().After(deadline) {
			t.Fatalf("expected safeGoPanicCount to increment past %d", before)
		}
		time.Sleep(time.Millisecond)
	}

	// Verify flightGroup.doCtx does not deadlock waiters when fn panics.
	var fg flightGroup[string]
	const waiters = 4
	var wg sync.WaitGroup
	errCh := make(chan error, waiters)
	for i := 0; i < waiters; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := fg.doCtx(context.Background(), "panic-key", func() (string, error) {
				time.Sleep(15 * time.Millisecond)
				panic("flight-boom")
			})
			errCh <- err
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if !errors.Is(err, errFlightPanicked) {
			t.Fatalf("expected errFlightPanicked, got %v", err)
		}
	}

	// Subsequent call on the same key must succeed cleanly (flight map entry cleaned up).
	val, err := fg.doCtx(context.Background(), "panic-key", func() (string, error) {
		return "recovered-ok", nil
	})
	if err != nil || val != "recovered-ok" {
		t.Fatalf("expected clean recovery after panic, got val=%q err=%v", val, err)
	}
}

// TestPhase1DownscaleImageAreaFastPaths verifies #9.10:
// concrete *image.YCbCr / *image.RGBA / *image.NRGBA fast paths + generic fallback
// and O(dw) streaming row accumulator produce accurate dimensions and colors.
func TestPhase1DownscaleImageAreaFastPaths(t *testing.T) {
	absDiff := func(a, b uint8) int {
		if a > b {
			return int(a - b)
		}
		return int(b - a)
	}

	// 1. *image.YCbCr across 4:2:0, 4:2:2, 4:4:4 (including non-zero odd Rect.Min).
	ratios := []struct {
		name  string
		ratio image.YCbCrSubsampleRatio
		rect  image.Rectangle
	}{
		{"420-origin", image.YCbCrSubsampleRatio420, image.Rect(0, 0, 16, 16)},
		{"422-origin", image.YCbCrSubsampleRatio422, image.Rect(0, 0, 16, 16)},
		{"444-origin", image.YCbCrSubsampleRatio444, image.Rect(0, 0, 16, 16)},
		{"420-odd-min", image.YCbCrSubsampleRatio420, image.Rect(3, 5, 19, 21)},
	}
	wantR, wantG, wantB := uint8(200), uint8(80), uint8(40)
	yy, cb, cr := color.RGBToYCbCr(wantR, wantG, wantB)
	refR, refG, refB := color.YCbCrToRGB(yy, cb, cr)

	rgbaAt := func(img image.Image, x, y int) color.RGBA {
		if r, ok := img.(*image.RGBA); ok {
			return r.RGBAAt(x, y)
		}
		return color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)
	}

	for _, tc := range ratios {
		t.Run("YCbCr-"+tc.name, func(t *testing.T) {
			img := image.NewYCbCr(tc.rect, tc.ratio)
			for i := range img.Y {
				img.Y[i] = yy
			}
			for i := range img.Cb {
				img.Cb[i] = cb
				img.Cr[i] = cr
			}

			same := downscaleImageArea(img, 16, 16)
			if same.Bounds() != image.Rect(0, 0, 16, 16) {
				t.Fatalf("same-size bounds=%v", same.Bounds())
			}
			cSame := rgbaAt(same, 8, 8)
			if cSame.R != refR || cSame.G != refG || cSame.B != refB || cSame.A != 255 {
				t.Fatalf("same-size YCbCr pixel=%+v, want (%d,%d,%d,255)", cSame, refR, refG, refB)
			}

			scaled := downscaleImageArea(img, 5, 7)
			if scaled.Bounds() != image.Rect(0, 0, 5, 7) {
				t.Fatalf("scaled bounds=%v", scaled.Bounds())
			}
			for y := 0; y < 7; y++ {
				for x := 0; x < 5; x++ {
					px := rgbaAt(scaled, x, y)
					if absDiff(px.R, refR) > 1 || absDiff(px.G, refG) > 1 || absDiff(px.B, refB) > 1 || px.A != 255 {
						t.Fatalf("scaled YCbCr (%d,%d)=%+v, want ~(%d,%d,%d,255)", x, y, px, refR, refG, refB)
					}
				}
			}
		})
	}

	// 2. *image.RGBA alpha compositing onto white (transparent + opaque).
	rgba := image.NewRGBA(image.Rect(2, 2, 10, 10))
	for y := 2; y < 10; y++ {
		for x := 2; x < 10; x++ {
			if x < 6 {
				// Fully transparent -> composites to white (255,255,255)
				rgba.SetRGBA(x, y, color.RGBA{0, 0, 0, 0})
			} else {
				// Opaque black -> stays (0,0,0)
				rgba.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			}
		}
	}
	rgbaSame := downscaleImageArea(rgba, 8, 8)
	if px := rgbaAt(rgbaSame, 1, 1); px != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("RGBA transparent same-size=%+v, want white", px)
	}
	if px := rgbaAt(rgbaSame, 6, 1); px != (color.RGBA{0, 0, 0, 255}) {
		t.Fatalf("RGBA opaque same-size=%+v, want black", px)
	}
	// Downscaling 8x8 half-white/half-black to 1x1 averages to ~128 gray.
	rgbaAvg := rgbaAt(downscaleImageArea(rgba, 1, 1), 0, 0)
	if absDiff(rgbaAvg.R, 128) > 1 || absDiff(rgbaAvg.G, 128) > 1 || absDiff(rgbaAvg.B, 128) > 1 || rgbaAvg.A != 255 {
		t.Fatalf("RGBA 1x1 avg=%+v, want ~(128,128,128,255)", rgbaAvg)
	}

	// 3. *image.NRGBA straight-alpha compositing onto white (50% red -> ~(255,128,128)).
	nrgba := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			nrgba.SetNRGBA(x, y, color.NRGBA{255, 0, 0, 128})
		}
	}
	nSame := rgbaAt(downscaleImageArea(nrgba, 8, 8), 3, 3)
	nScaled := rgbaAt(downscaleImageArea(nrgba, 3, 3), 1, 1)
	if nSame.R != 255 || absDiff(nSame.G, 127) > 1 || absDiff(nSame.B, 127) > 1 || nSame.A != 255 {
		t.Fatalf("NRGBA same-size=%+v, want ~(255,127,127,255)", nSame)
	}
	if nScaled.R != 255 || absDiff(nScaled.G, 127) > 1 || absDiff(nScaled.B, 127) > 1 || nScaled.A != 255 {
		t.Fatalf("NRGBA scaled=%+v, want ~(255,127,127,255)", nScaled)
	}

	// 4. Generic fallback (*image.Gray).
	gray := image.NewGray(image.Rect(0, 0, 10, 10))
	for i := range gray.Pix {
		gray.Pix[i] = 100
	}
	gScaled := rgbaAt(downscaleImageArea(gray, 4, 4), 2, 2)
	if absDiff(gScaled.R, 100) > 1 || absDiff(gScaled.G, 100) > 1 || absDiff(gScaled.B, 100) > 1 || gScaled.A != 255 {
		t.Fatalf("Gray scaled=%+v, want ~(100,100,100,255)", gScaled)
	}
}

func BenchmarkDownscaleImageAreaYCbCr(b *testing.B) {
	src := image.NewYCbCr(image.Rect(0, 0, 3024, 4032), image.YCbCrSubsampleRatio420)
	for i := range src.Y {
		src.Y[i] = uint8(i)
	}
	for i := range src.Cb {
		src.Cb[i] = 128
		src.Cr[i] = 128
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = downscaleImageArea(src, 720, 960)
	}
}

// TestPhase1BoundedCacheEvictionCaps verifies #9.12:
// gitStatusCache, gitPRWarmupLastAt, and titleTranslatorState maps enforce hard upper bounds.
func TestPhase1BoundedCacheEvictionCaps(t *testing.T) {
	// 1. gitStatusCache cap
	gitStatusCacheMu.Lock()
	origStatusCache := gitStatusCache
	gitStatusCache = make(map[string]gitStatusCacheEntry)
	gitStatusCacheMu.Unlock()
	t.Cleanup(func() {
		gitStatusCacheMu.Lock()
		gitStatusCache = origStatusCache
		gitStatusCacheMu.Unlock()
	})

	now := time.Now()
	gitStatusCacheMu.Lock()
	for i := 0; i < maxGitStatusCacheEntries+64; i++ {
		putGitStatusCacheLocked(fmt.Sprintf("/repo/%d", i), GitStatusResponse{RepoName: "r"}, now)
	}
	statusLen := len(gitStatusCache)
	gitStatusCacheMu.Unlock()
	if statusLen > maxGitStatusCacheEntries {
		t.Fatalf("gitStatusCache exceeded cap: len=%d > max=%d", statusLen, maxGitStatusCacheEntries)
	}

	// 2. gitPRWarmupLastAt cap
	gitPRWarmupMu.Lock()
	origWarmup := gitPRWarmupLastAt
	gitPRWarmupLastAt = make(map[string]time.Time)
	gitPRWarmupMu.Unlock()
	t.Cleanup(func() {
		gitPRWarmupMu.Lock()
		gitPRWarmupLastAt = origWarmup
		gitPRWarmupMu.Unlock()
	})

	gitPRWarmupMu.Lock()
	for i := 0; i < maxGitPRWarmupEntries+64; i++ {
		_ = recordGitPRWarmupLocked(fmt.Sprintf("1234|/repo/%d|main", i), now)
	}
	warmupLen := len(gitPRWarmupLastAt)
	gitPRWarmupMu.Unlock()
	if warmupLen > maxGitPRWarmupEntries {
		t.Fatalf("gitPRWarmupLastAt exceeded cap: len=%d > max=%d", warmupLen, maxGitPRWarmupEntries)
	}

	// 3. titleTranslatorState handled / failBackoff / baselineIDs caps
	testutil.TempHome(t)
	p := NewProxy(inspector.NewInspector(time.Hour))
	t.Cleanup(p.Shutdown)
	ts := &p.titleTranslator
	ts.mu.Lock()
	ts.ensureInitLocked()
	for i := 0; i < maxTitleTranslatorTrackedIDs+128; i++ {
		ts.markHandledLocked(fmt.Sprintf("handled-%d", i))
	}
	handledLen := len(ts.handled)
	for i := 0; i < maxTitleTranslatorFailBackoffs+128; i++ {
		ts.setFailBackoffLocked(fmt.Sprintf("backoff-%d", i), now.Add(time.Minute))
	}
	backoffLen := len(ts.failBackoff)
	ts.mu.Unlock()

	if handledLen > maxTitleTranslatorTrackedIDs {
		t.Fatalf("titleTranslator.handled exceeded cap: len=%d > max=%d", handledLen, maxTitleTranslatorTrackedIDs)
	}
	if backoffLen > maxTitleTranslatorFailBackoffs {
		t.Fatalf("titleTranslator.failBackoff exceeded cap: len=%d > max=%d", backoffLen, maxTitleTranslatorFailBackoffs)
	}

	// Populate > maxTitleTranslatorTrackedIDs entries in allTrajectories and call onTitleTranslateEnabled.
	p.allTrajectories.mu.Lock()
	p.allTrajectories.entries = make(map[string]json.RawMessage, maxTitleTranslatorTrackedIDs+100)
	for i := 0; i < maxTitleTranslatorTrackedIDs+100; i++ {
		p.allTrajectories.entries[fmt.Sprintf("base-%d", i)] = json.RawMessage(`{}`)
	}
	p.allTrajectories.mu.Unlock()

	p.onTitleTranslateEnabled()
	ts.mu.Lock()
	baselineLen := len(ts.baselineIDs)
	ts.mu.Unlock()
	if baselineLen > maxTitleTranslatorTrackedIDs {
		t.Fatalf("titleTranslator.baselineIDs exceeded cap: len=%d > max=%d", baselineLen, maxTitleTranslatorTrackedIDs)
	}
}
