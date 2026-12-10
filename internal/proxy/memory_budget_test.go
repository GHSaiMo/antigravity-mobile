package proxy

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func makeSyntheticTrajectoryResp(cid, status string, payloadBytes int) *upstreamTrajectoryResp {
	resp := &upstreamTrajectoryResp{Status: status}
	resp.Trajectory.CascadeID = cid
	resp.Trajectory.Steps = []TrajectoryStep{
		{
			Type:   "CORTEX_STEP_TYPE_PLANNER_RESPONSE",
			Status: "CORTEX_STEP_STATUS_DONE",
			PlannerResponse: &TrajectoryPlannerResponse{
				Response: strings.Repeat("x", payloadBytes),
			},
		},
	}
	return resp
}

func TestTrajCache_ByteBudgetAndRawJSONTrim(t *testing.T) {
	origMaxBytes := maxTrajCacheBytes
	origMaxRaw := maxTrajRawJSONTotalBytes
	origRawTTL := trajRawJSONIdleTTL
	t.Cleanup(func() {
		maxTrajCacheBytes = origMaxBytes
		maxTrajRawJSONTotalBytes = origMaxRaw
		trajRawJSONIdleTTL = origRawTTL
	})

	maxTrajCacheBytes = 40 * 1024
	maxTrajRawJSONTotalBytes = 12 * 1024
	trajRawJSONIdleTTL = 60 * time.Second

	tc := NewTrajectoryCache()
	now := time.Now()

	put := func(cid, status string, bodyBytes, rawBytes int, age time.Duration) {
		tc.trajCacheMu.Lock()
		defer tc.trajCacheMu.Unlock()
		e := &trajectoryCacheEntry{
			fetchedAt: now.Add(-age),
			port:      1234,
			data:      makeSyntheticTrajectoryResp(cid, status, bodyBytes),
		}
		if rawBytes > 0 {
			e.rawJSON = bytes.Repeat([]byte("r"), rawBytes)
		}
		e.touch(now.Add(-age))
		e.estimatedBytes = estimateTrajectoryEntryBytes(e)
		tc.trajCache[cid] = e
		tc.evictTrajCacheLockedKeep(cid)
	}

	// 1. Insert 3 small entries each with 6 KiB rawJSON (total rawJSON 18 KiB > 12 KiB budget).
	// Oldest rawJSON must be trimmed while keeping all 3 entries alive.
	put("idle-old", "CASCADE_RUN_STATUS_IDLE", 2048, 6*1024, 30*time.Second)
	put("idle-mid", "CASCADE_RUN_STATUS_IDLE", 2048, 6*1024, 20*time.Second)
	put("idle-new", "CASCADE_RUN_STATUS_IDLE", 2048, 6*1024, 10*time.Second)

	tc.trajCacheMu.RLock()
	if len(tc.trajCache) != 3 {
		t.Fatalf("expected all 3 entries kept after rawJSON trim, got %d", len(tc.trajCache))
	}
	if len(tc.trajCache["idle-old"].rawJSON) != 0 {
		t.Fatalf("expected oldest entry rawJSON trimmed to enforce rawJSON budget, got %d bytes", len(tc.trajCache["idle-old"].rawJSON))
	}
	if len(tc.trajCache["idle-new"].rawJSON) != 6*1024 {
		t.Fatalf("expected newest keepID rawJSON preserved, got %d bytes", len(tc.trajCache["idle-new"].rawJSON))
	}
	tc.trajCacheMu.RUnlock()

	// 2. Insert a running entry and a large idle entry that pushes total over 40 KiB.
	// Idle entries must be evicted before running entries, and keepID must always survive.
	put("running-hot", "CASCADE_RUN_STATUS_RUNNING", 15*1024, 0, 25*time.Second)
	put("huge-latest", "CASCADE_RUN_STATUS_IDLE", 50*1024, 0, 1*time.Second)

	tc.trajCacheMu.RLock()
	defer tc.trajCacheMu.RUnlock()
	if tc.trajCache["huge-latest"] == nil {
		t.Fatalf("expected keepID huge-latest to survive even when single entry exceeds byte budget")
	}
	if tc.trajCache["idle-old"] != nil || tc.trajCache["idle-mid"] != nil {
		t.Fatalf("expected older idle entries evicted under byte budget pressure")
	}
}

func TestTrajCache_SweepIdle_ThreeTiers(t *testing.T) {
	origRawTTL := trajRawJSONIdleTTL
	origSoftTTL := trajCacheSoftTrimTTL
	origEvictTTL := trajCacheIdleEvictTTL
	t.Cleanup(func() {
		trajRawJSONIdleTTL = origRawTTL
		trajCacheSoftTrimTTL = origSoftTTL
		trajCacheIdleEvictTTL = origEvictTTL
	})

	trajRawJSONIdleTTL = 20 * time.Second
	trajCacheSoftTrimTTL = 90 * time.Second
	trajCacheIdleEvictTTL = 5 * time.Minute

	tc := NewTrajectoryCache()
	now := time.Now()

	add := func(cid, status string, fetchAge, accessAge time.Duration, withRaw, withParseCache bool) {
		e := &trajectoryCacheEntry{
			fetchedAt: now.Add(-fetchAge),
			port:      1234,
			data:      makeSyntheticTrajectoryResp(cid, status, 1024),
		}
		if withRaw {
			e.rawJSON = bytes.Repeat([]byte("a"), 2048)
		}
		if withParseCache {
			e.parseCache = &stepParseCache{
				stepHashes:  []uint64{1, 2, 3},
				checkpoints: []stepParseCheckpoint{{stepCount: 1, allMessages: []CascadeMessageItem{{ID: "m1", Text: "hello"}}}},
			}
		}
		e.touch(now.Add(-accessAge))
		e.estimatedBytes = estimateTrajectoryEntryBytes(e)
		tc.trajCache[cid] = e
	}

	add("fresh-idle", "CASCADE_RUN_STATUS_IDLE", 5*time.Second, 5*time.Second, true, true)
	add("raw-expired", "CASCADE_RUN_STATUS_IDLE", 30*time.Second, 30*time.Second, true, true)
	add("soft-trim", "CASCADE_RUN_STATUS_IDLE", 2*time.Minute, 2*time.Minute, true, true)
	add("cold-evict", "CASCADE_RUN_STATUS_IDLE", 6*time.Minute, 6*time.Minute, true, true)
	add("long-running", "CASCADE_RUN_STATUS_RUNNING", 6*time.Minute, 6*time.Minute, true, true)

	evicted, trimmed, rawCleared := tc.SweepIdle(now)
	if evicted != 1 {
		t.Fatalf("expected 1 cold idle entry evicted, got %d", evicted)
	}
	if trimmed != 1 {
		t.Fatalf("expected 1 soft-trimmed parseCache, got %d", trimmed)
	}
	if rawCleared != 4 {
		t.Fatalf("expected 4 expired rawJSON buffers cleared, got %d", rawCleared)
	}

	if tc.trajCache["cold-evict"] != nil {
		t.Fatalf("cold-evict should have been evicted")
	}
	if tc.trajCache["fresh-idle"] == nil || len(tc.trajCache["fresh-idle"].rawJSON) == 0 || tc.trajCache["fresh-idle"].parseCache == nil {
		t.Fatalf("fresh-idle should remain completely intact")
	}
	if tc.trajCache["raw-expired"] == nil || len(tc.trajCache["raw-expired"].rawJSON) != 0 || tc.trajCache["raw-expired"].parseCache == nil {
		t.Fatalf("raw-expired should clear rawJSON but keep parseCache")
	}
	if tc.trajCache["soft-trim"] == nil || len(tc.trajCache["soft-trim"].rawJSON) != 0 || tc.trajCache["soft-trim"].parseCache != nil {
		t.Fatalf("soft-trim should clear both rawJSON and parseCache while keeping data")
	}
	if tc.trajCache["long-running"] == nil || tc.trajCache["long-running"].parseCache == nil || len(tc.trajCache["long-running"].rawJSON) != 0 {
		t.Fatalf("long-running should keep data+parseCache while still clearing stale rawJSON")
	}
}

func TestStreamResumeStore_ProactiveExpiryAndSweep(t *testing.T) {
	var store streamResumeStore
	state := &streamDeltaState{
		deltaVersion: 2,
		msgSigs:      map[string]uint64{"m1": 42},
		prevMsgs: map[string]deltaMsgBaseline{
			"m1": {text: strings.Repeat("t", 256)},
		},
	}

	revOld := store.save(0, "c-old", true, false, "fp-old", state)
	store.mu.Lock()
	store.entries[revOld].savedAt = time.Now().Add(-streamResumeTTL - 5*time.Second)
	store.mu.Unlock()

	// Saving a new entry when len < maxStreamResumeEntries must still prune expired entries.
	revFresh := store.save(0, "c-fresh", true, false, "fp-fresh", state)
	store.mu.Lock()
	_, hasOld := store.entries[revOld]
	_, hasFresh := store.entries[revFresh]
	store.mu.Unlock()
	if hasOld {
		t.Fatalf("expected expired streamResume entry to be pruned proactively on save")
	}
	if !hasFresh {
		t.Fatalf("expected fresh streamResume entry to be retained")
	}

	// Explicit sweepExpired reclaims once TTL elapses.
	removed := store.sweepExpired(time.Now().Add(streamResumeTTL + time.Second))
	if removed != 1 {
		t.Fatalf("expected sweepExpired to remove 1 entry, got %d", removed)
	}
	store.mu.Lock()
	remCount := len(store.entries)
	store.mu.Unlock()
	if remCount != 0 {
		t.Fatalf("expected 0 entries remaining after sweepExpired, got %d", remCount)
	}
}

func TestSweepIdleCaches_MediaPreviewAndEnrichedListAndSibling(t *testing.T) {
	origPreviewTTL := mediaPreviewIdleTTL
	t.Cleanup(func() {
		mediaPreviewIdleTTL = origPreviewTTL
		resetMediaPreviewCacheForTest()
	})
	mediaPreviewIdleTTL = 5 * time.Minute
	resetMediaPreviewCacheForTest()

	now := time.Now()
	mediaPreviewCache.Lock()
	putPreviewCacheLocked("old-img", mediaPreviewEntry{data: bytes.Repeat([]byte{1}, 1024)})
	ent := mediaPreviewCache.m["old-img"]
	ent.lastAccess = now.Add(-10 * time.Minute)
	mediaPreviewCache.m["old-img"] = ent
	putPreviewCacheLocked("fresh-img", mediaPreviewEntry{data: bytes.Repeat([]byte{2}, 512)})
	mediaPreviewCache.Unlock()

	p1 := &Proxy{}
	p2 := &Proxy{}
	p1.AddSiblingProxy(p2)

	// Seed expired enrichedList entries on p1 and expired streamResume on sibling p2.
	p1.enrichedList.putPerIDBatch([]*perIDEnrichedSummaryEntry{
		{
			key:       perIDEnrichedSummaryKey{id: "c1", variant: "api"},
			marshaled: json.RawMessage(`{"summary":"old"}`),
			cachedAt:  now.Add(-5 * time.Minute),
		},
	})
	p1.enrichedList.put(enrichedListCacheKey{variant: "api"}, []byte(`{}`), "etag", 0)
	p1.enrichedList.mu.Lock()
	p1.enrichedList.variants["api"].cachedAt = now.Add(-5 * time.Minute)
	p1.enrichedList.mu.Unlock()

	revSib := p2.streamResume.save(0, "c-sib", true, false, "fp", &streamDeltaState{})
	p2.streamResume.mu.Lock()
	p2.streamResume.entries[revSib].savedAt = now.Add(-5 * time.Minute)
	p2.streamResume.mu.Unlock()

	stats := p1.SweepIdleCaches(now)
	if stats.PreviewEvicted != 1 {
		t.Fatalf("expected 1 expired media preview evicted, got %d", stats.PreviewEvicted)
	}
	if stats.ListEvicted != 2 {
		t.Fatalf("expected 2 expired enrichedList items evicted (1 perID + 1 variant), got %d", stats.ListEvicted)
	}
	if stats.ResumeEvicted != 1 {
		t.Fatalf("expected 1 expired sibling streamResume entry evicted, got %d", stats.ResumeEvicted)
	}

	mediaPreviewCache.Lock()
	if mediaPreviewCache.totalBytes != 512 || len(mediaPreviewCache.m) != 1 || len(mediaPreviewCache.order) != 1 {
		t.Fatalf("unexpected mediaPreviewCache state after sweep: totalBytes=%d mapLen=%d orderLen=%d",
			mediaPreviewCache.totalBytes, len(mediaPreviewCache.m), len(mediaPreviewCache.order))
	}
	mediaPreviewCache.Unlock()
}

func makeLargeNoisyPNGData(t *testing.T) string {
	t.Helper()
	const w, h = 640, 480
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var seed uint32 = 0x12345678
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			seed = seed*1664525 + 1013904223
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(seed >> 24),
				G: uint8(seed >> 16),
				B: uint8(seed >> 8),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode failed: %v", err)
	}
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())
	if len(b64) <= inlineMediaCompactThreshold {
		t.Fatalf("test PNG unexpectedly small: %d bytes", len(b64))
	}
	return b64
}

func TestCompactTrajectoryStepMedia_BrowserScreenshot(t *testing.T) {
	largeB64 := makeLargeNoisyPNGData(t)

	// 1. Raw base64 form
	stepRaw := &TrajectoryStep{
		CaptureBrowserScreenshot: &struct {
			ScreenshotURI string `json:"screenshotUri,omitempty"`
			ImageBase64   string `json:"imageBase64,omitempty"`
			URL           string `json:"url,omitempty"`
			PageTitle     string `json:"pageTitle,omitempty"`
		}{
			ScreenshotURI: "file:///tmp/shot1.png",
			ImageBase64:   largeB64,
			URL:           "https://example.com",
		},
	}
	compactTrajectoryStepMedia(stepRaw)
	if len(stepRaw.CaptureBrowserScreenshot.ImageBase64) >= len(largeB64)/4 {
		t.Fatalf("expected raw browser screenshot compacted significantly: before=%d after=%d",
			len(largeB64), len(stepRaw.CaptureBrowserScreenshot.ImageBase64))
	}
	if _, _, err := image.Decode(newBase64Reader(stepRaw.CaptureBrowserScreenshot.ImageBase64)); err != nil {
		t.Fatalf("compacted raw browser screenshot is not a valid image: %v", err)
	}

	// 2. Data URI form
	stepData := &TrajectoryStep{
		CaptureBrowserScreenshot: &struct {
			ScreenshotURI string `json:"screenshotUri,omitempty"`
			ImageBase64   string `json:"imageBase64,omitempty"`
			URL           string `json:"url,omitempty"`
			PageTitle     string `json:"pageTitle,omitempty"`
		}{
			ScreenshotURI: "file:///tmp/shot2.png",
			ImageBase64:   "data:image/png;base64," + largeB64,
		},
	}
	compactTrajectoryStepMedia(stepData)
	if !strings.HasPrefix(stepData.CaptureBrowserScreenshot.ImageBase64, "data:image/jpeg;base64,") {
		t.Fatalf("expected compacted data-URI screenshot to keep data:image/jpeg;base64, prefix")
	}
	payload := strings.TrimPrefix(stepData.CaptureBrowserScreenshot.ImageBase64, "data:image/jpeg;base64,")
	if len(payload) >= len(largeB64)/4 {
		t.Fatalf("expected data-URI browser screenshot compacted significantly: before=%d after=%d", len(largeB64), len(payload))
	}
	if _, _, err := image.Decode(newBase64Reader(payload)); err != nil {
		t.Fatalf("compacted data-URI browser screenshot is not a valid image: %v", err)
	}
}

func TestDesktopStaticCache_LargeAssetStoresGzipOnlyAndServesBothModes(t *testing.T) {
	ClearDesktopStaticCache()
	t.Cleanup(ClearDesktopStaticCache)

	bigJS := bytes.Repeat([]byte("console.log('multigravity desktop bundle');\n"), 8000) // ~352 KiB > 256 KiB threshold
	p, _ := newMockTLSProxy(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/main.js" {
			w.Header().Set("Content-Type", "application/javascript")
			_, _ = w.Write(bigJS)
			return
		}
		http.NotFound(w, r)
	})

	// 1. Gzip request caches gzipBody only (rawBody must be nil) and serves Content-Encoding: gzip.
	reqGz := httptest.NewRequest(http.MethodGet, "/main.js?lang=en", nil)
	reqGz.Header.Set("Accept-Encoding", "gzip")
	recGz := httptest.NewRecorder()
	p.HandleDesktopStatic(recGz, reqGz)
	if recGz.Code != http.StatusOK || recGz.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected 200 gzip response, got code=%d enc=%q", recGz.Code, recGz.Header().Get("Content-Encoding"))
	}

	desktopStaticCacheMu.RLock()
	item := desktopStaticCache["/main.js:en"]
	desktopStaticCacheMu.RUnlock()
	if item == nil {
		t.Fatalf("expected /main.js:en cached")
	}
	if item.rawBody != nil {
		t.Fatalf("expected large /main.js item to drop uncompressed rawBody, got %d bytes", len(item.rawBody))
	}
	if len(item.gzipBody) == 0 || item.rawLen < len(bigJS) {
		t.Fatalf("unexpected gzipBody=%d rawLen=%d", len(item.gzipBody), item.rawLen)
	}

	// Verify gzip payload matches non-gzip on-the-fly gunzip response byte-for-byte.
	gr, err := gzip.NewReader(bytes.NewReader(recGz.Body.Bytes()))
	if err != nil {
		t.Fatalf("gunzip response failed: %v", err)
	}
	wantPlain, _ := io.ReadAll(gr)
	_ = gr.Close()

	// 2. Non-gzip client receives exact uncompressed payload decompressed on demand.
	reqPlain := httptest.NewRequest(http.MethodGet, "/main.js?lang=en", nil)
	recPlain := httptest.NewRecorder()
	p.HandleDesktopStatic(recPlain, reqPlain)
	if recPlain.Code != http.StatusOK || recPlain.Header().Get("Content-Encoding") != "" {
		t.Fatalf("expected 200 uncompressed response, got code=%d enc=%q", recPlain.Code, recPlain.Header().Get("Content-Encoding"))
	}
	if !bytes.Equal(recPlain.Body.Bytes(), wantPlain) {
		t.Fatalf("plain response len=%d != gunzipped len=%d", recPlain.Body.Len(), len(wantPlain))
	}

	// 3. Variant cap evicts oldest /main.js:* beyond maxDesktopMainJSVariants.
	putDesktopStaticCache("/main.js:zh", &desktopStaticCacheItem{gzipBody: []byte{1}, cachedAt: time.Now().Add(time.Second)})
	putDesktopStaticCache("/main.js:ja", &desktopStaticCacheItem{gzipBody: []byte{2}, cachedAt: time.Now().Add(2 * time.Second)})
	desktopStaticCacheMu.RLock()
	mainCount := 0
	for k := range desktopStaticCache {
		if strings.HasPrefix(k, "/main.js:") {
			mainCount++
		}
	}
	desktopStaticCacheMu.RUnlock()
	if mainCount > maxDesktopMainJSVariants {
		t.Fatalf("expected at most %d /main.js variants cached, got %d", maxDesktopMainJSVariants, mainCount)
	}
}

