package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/inspector"
	"antigravity-mobile/internal/testutil"
)

func TestParseFFprobeFrameRate(t *testing.T) {
	cases := []struct {
		in   string
		want float64
	}{
		{"24400/407", 24400.0 / 407.0},
		{"60/1", 60},
		{"30000/1001", 30000.0 / 1001.0},
		{"24", 24},
		{"0/0", 0},
		{"N/A", 0},
		{"", 0},
	}
	for _, tc := range cases {
		got := parseFFprobeFrameRate(tc.in)
		if math.Abs(got-tc.want) > 0.01 {
			t.Errorf("parseFFprobeFrameRate(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestShouldOptimizeStagedVideo(t *testing.T) {
	cases := []struct {
		name     string
		meta     videoProbeMeta
		fileSize int64
		want     bool
	}{
		{
			name:     "iPhone 1290x2796 60fps screen recording",
			meta:     videoProbeMeta{Width: 1290, Height: 2796, FPS: 60, BitRate: 14_000_000, Duration: 4.0},
			fileSize: 7 * 1024 * 1024,
			want:     true,
		},
		{
			name:     "1080p 30fps video",
			meta:     videoProbeMeta{Width: 1920, Height: 1080, FPS: 30, BitRate: 4_000_000, Duration: 10.0},
			fileSize: 5 * 1024 * 1024,
			want:     true,
		},
		{
			name:     "720p 60fps high frame rate",
			meta:     videoProbeMeta{Width: 720, Height: 1280, FPS: 60, BitRate: 2_000_000, Duration: 5.0},
			fileSize: 2 * 1024 * 1024,
			want:     true,
		},
		{
			name:     "already compact 720p 24fps",
			meta:     videoProbeMeta{Width: 720, Height: 1560, FPS: 24, BitRate: 1_500_000, Duration: 4.0},
			fileSize: 1 * 1024 * 1024,
			want:     false,
		},
		{
			name:     "compact 480p 30fps",
			meta:     videoProbeMeta{Width: 480, Height: 854, FPS: 30, BitRate: 900_000, Duration: 8.0},
			fileSize: 1 * 1024 * 1024,
			want:     false,
		},
		{
			name:     "bloated 720p high bitrate over 4MB",
			meta:     videoProbeMeta{Width: 720, Height: 1280, FPS: 24, BitRate: 6_000_000, Duration: 10.0},
			fileSize: 7 * 1024 * 1024,
			want:     true,
		},
		{
			name:     "very long video skipped",
			meta:     videoProbeMeta{Width: 1920, Height: 1080, FPS: 60, BitRate: 8_000_000, Duration: 900},
			fileSize: 80 * 1024 * 1024,
			want:     false,
		},
		{
			name:     "invalid dimensions skipped",
			meta:     videoProbeMeta{Width: 0, Height: 0, FPS: 0},
			fileSize: 4096,
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldOptimizeStagedVideo(tc.meta, tc.fileSize); got != tc.want {
				t.Fatalf("shouldOptimizeStagedVideo(%+v, %d) = %v, want %v", tc.meta, tc.fileSize, got, tc.want)
			}
		})
	}
}

func TestBuildVideoOptimizeFilter(t *testing.T) {
	f60 := buildVideoOptimizeFilter(videoProbeMeta{Width: 1290, Height: 2796, FPS: 60})
	if !strings.Contains(f60, "fps=fps=24") || !strings.Contains(f60, "720") {
		t.Fatalf("expected 720p scale + 24fps filter, got %q", f60)
	}
	f24 := buildVideoOptimizeFilter(videoProbeMeta{Width: 1080, Height: 1920, FPS: 24})
	if strings.Contains(f24, "fps=") {
		t.Fatalf("expected no fps filter when source is already 24fps, got %q", f24)
	}
}

func TestStageNativeMediaForUpstream_VideoOptimizeHookRewritesToMP4AndPreservesInbox(t *testing.T) {
	testutil.TempHome(t)
	inbox := setupInbox(t)
	origBytes := bytes.Repeat([]byte("V"), 8192)
	att := decodeAttachment(t, upload(t, "ScreenRecording.mov", origBytes))

	origHook := videoOptimizeTestHook
	defer func() { videoOptimizeTestHook = origHook }()

	var hookCalled atomic.Int32
	videoOptimizeTestHook = func(_ context.Context, srcPath, dstPath string, origSize int64) (string, string, bool) {
		hookCalled.Add(1)
		if srcPath != att.Path {
			t.Errorf("unexpected srcPath %q != %q", srcPath, att.Path)
		}
		if origSize != int64(len(origBytes)) {
			t.Errorf("unexpected origSize %d != %d", origSize, len(origBytes))
		}
		if err := os.WriteFile(dstPath, []byte("optimized-mp4"), 0o600); err != nil {
			t.Errorf("write dstPath failed: %v", err)
			return "", "", false
		}
		return dstPath, "video/mp4", true
	}

	rawMap := map[string]interface{}{}
	if !appendStagedNativeMedia(rawMap, inbox, []Attachment{att}) {
		t.Fatal("expected appendStagedNativeMedia to attach video")
	}
	if hookCalled.Load() != 1 {
		t.Fatalf("expected videoOptimizeTestHook called once, got %d", hookCalled.Load())
	}

	mediaList, _ := rawMap["media"].([]interface{})
	if len(mediaList) != 1 {
		t.Fatalf("expected 1 media entry, got %d", len(mediaList))
	}
	entry := mediaList[0].(map[string]interface{})
	if gotMime, _ := entry["mimeType"].(string); gotMime != "video/mp4" {
		t.Fatalf("expected rewritten mimeType video/mp4, got %q", gotMime)
	}
	uri, _ := entry["uri"].(string)
	stagedPath := uriToFilePath(uri)
	if !strings.HasSuffix(stagedPath, ".mp4") {
		t.Fatalf("expected staged .mp4 path, got %q", stagedPath)
	}
	stagedBytes, err := os.ReadFile(stagedPath)
	if err != nil || string(stagedBytes) != "optimized-mp4" {
		t.Fatalf("expected optimized bytes at %q, got %q err=%v", stagedPath, string(stagedBytes), err)
	}

	// Canonical Inbox file must stay completely untouched.
	inboxBytes, err := os.ReadFile(att.Path)
	if err != nil || !bytes.Equal(inboxBytes, origBytes) {
		t.Fatalf("canonical Inbox file was mutated: len=%d err=%v", len(inboxBytes), err)
	}

	// Cleanup must remove staged directory without touching Inbox.
	cleanupStagedMediaPaths(rawMap)
	if _, err := os.Stat(stagedPath); !os.IsNotExist(err) {
		t.Fatalf("expected staged optimized file cleaned up, err=%v", err)
	}
	if _, err := os.Stat(att.Path); err != nil {
		t.Fatalf("expected canonical Inbox file preserved after cleanup, err=%v", err)
	}

	// MGY_DISABLE_VIDEO_OPTIMIZE=1 bypasses optimization cleanly.
	t.Setenv("MGY_DISABLE_VIDEO_OPTIMIZE", "1")
	rawMapDisabled := map[string]interface{}{}
	appendStagedNativeMedia(rawMapDisabled, inbox, []Attachment{att})
	if hookCalled.Load() != 1 {
		t.Fatalf("expected hook skipped when MGY_DISABLE_VIDEO_OPTIMIZE=1, got calls=%d", hookCalled.Load())
	}
	defer cleanupStagedMediaPaths(rawMapDisabled)
	disabledEntry := rawMapDisabled["media"].([]interface{})[0].(map[string]interface{})
	if gotMime, _ := disabledEntry["mimeType"].(string); gotMime != "video/quicktime" {
		t.Fatalf("expected original video/quicktime when disabled, got %q", gotMime)
	}
}

func TestOptimizeStagedVideoForUpstream_RealFFmpegWhenAvailable(t *testing.T) {
	ffmpegPath, ffprobePath := lookupFFmpegTools()
	if ffmpegPath == "" || ffprobePath == "" {
		t.Skip("ffmpeg/ffprobe not installed on this host")
	}
	testutil.TempHome(t)
	tmpDir := t.TempDir()
	srcPath := filepath.Join(tmpDir, "0123456789abcdef-highres.mp4")

	// Generate a 1-second 1080x1920 @ 60fps synthetic MP4 using lavfi testsrc2.
	genCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	genCmd := exec.CommandContext(
		genCtx,
		ffmpegPath,
		"-nostdin", "-y", "-v", "error",
		"-f", "lavfi", "-i", "testsrc2=size=1080x1920:rate=60:duration=1",
		"-c:v", "libx264", "-preset", "ultrafast", "-crf", "10", "-pix_fmt", "yuv420p",
		srcPath,
	)
	if err := genCmd.Run(); err != nil {
		t.Skipf("ffmpeg lavfi synthetic video generation unavailable: %v", err)
	}
	srcInfo, err := os.Stat(srcPath)
	if err != nil || srcInfo.Size() == 0 {
		t.Fatalf("synthetic video missing: %v", err)
	}

	stageDir := filepath.Join(tmpDir, "stage")
	if err := os.MkdirAll(stageDir, 0o700); err != nil {
		t.Fatal(err)
	}
	att := Attachment{
		ID:   "0123456789abcdef",
		Name: "highres.mp4",
		Path: srcPath,
		Size: srcInfo.Size(),
		Mime: "video/mp4",
	}
	outPath, outMime, ok := optimizeStagedVideoForUpstream(stageDir, att)
	if !ok {
		t.Fatal("expected optimizeStagedVideoForUpstream to optimize 1080x1920@60fps video")
	}
	if outMime != "video/mp4" {
		t.Fatalf("expected video/mp4, got %q", outMime)
	}
	outInfo, err := os.Stat(outPath)
	if err != nil {
		t.Fatalf("stat output failed: %v", err)
	}
	if outInfo.Size() >= srcInfo.Size() {
		t.Fatalf("expected optimized video smaller than original (%d >= %d)", outInfo.Size(), srcInfo.Size())
	}
	outMeta, probed := probeVideoMetadata(context.Background(), ffprobePath, outPath)
	if !probed {
		t.Fatal("failed probing optimized video")
	}
	if outMeta.Width > 720 || outMeta.FPS > 25.0 {
		t.Fatalf("expected <=720px width and <=24fps, got %+v", outMeta)
	}
}

func TestSendUserCascadeMessage_RelayAsyncHandoffPreventsEdgeTimeout(t *testing.T) {
	testutil.TempHome(t)
	setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "ScreenRecording_slow.mp4", bytes.Repeat([]byte("M"), 4096)))

	origCap := sendUserCascadeRelaySyncCap
	sendUserCascadeRelaySyncCap = 60 * time.Millisecond
	defer func() { sendUserCascadeRelaySyncCap = origCap }()

	upstreamDone := make(chan struct{}, 1)
	var upstreamCalls atomic.Int32
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			upstreamCalls.Add(1)
			time.Sleep(180 * time.Millisecond)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			select {
			case upstreamDone <- struct{}{}:
			default:
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	const cid = "cascade-relay-async-video"
	touch, cleanup := p.registerStreamTouchListener(cid)
	defer cleanup()

	reqBody, _ := json.Marshal(map[string]any{
		"cascadeId":   cid,
		"items":       []any{map[string]any{"text": "看这段录屏"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody))
	req = req.WithContext(e2ee.WithE2EEDecrypted(req.Context(), "dev-relay-1"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Client-Message-Id", "relay-async-cid-1")

	start := time.Now()
	rec := httptest.NewRecorder()
	p.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if rec.Code != http.StatusOK || rec.Body.String() != "{}" {
		t.Fatalf("expected 200 {}, got %d %q", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("X-Mgy-Async-Accepted") != "1" {
		t.Fatalf("expected X-Mgy-Async-Accepted: 1 header, got %q", rec.Header().Get("X-Mgy-Async-Accepted"))
	}
	if elapsed >= 160*time.Millisecond {
		t.Fatalf("expected early async handoff around 60ms, took %v", elapsed)
	}

	// Retry with the same X-Client-Message-Id while background send is still running must deduplicate.
	retryReq := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody))
	retryReq = retryReq.WithContext(e2ee.WithE2EEDecrypted(retryReq.Context(), "dev-relay-1"))
	retryReq.Header.Set("Content-Type", "application/json")
	retryReq.Header.Set("X-Client-Message-Id", "relay-async-cid-1")
	retryRec := httptest.NewRecorder()
	p.ServeHTTP(retryRec, retryReq)
	if retryRec.Code != http.StatusOK || retryRec.Body.String() != "{}" {
		t.Fatalf("expected dedup 200 {}, got %d %q", retryRec.Code, retryRec.Body.String())
	}

	select {
	case <-upstreamDone:
	case <-time.After(2 * time.Second):
		t.Fatal("background upstream SendUserCascadeMessage did not finish")
	}
	select {
	case <-touch:
	case <-time.After(1 * time.Second):
		t.Fatal("expected stream touch after background upstream completion")
	}
	if calls := upstreamCalls.Load(); calls != 1 {
		t.Fatalf("expected exactly 1 upstream call, got %d", calls)
	}
}

func TestSendUserCascadeMessage_RelayAsyncHandoffReleasesDedupOnLateUpstreamFailure(t *testing.T) {
	testutil.TempHome(t)
	setupInbox(t)
	videoAtt := decodeAttachment(t, upload(t, "ScreenRecording_fail.mp4", bytes.Repeat([]byte("M"), 4096)))

	origCap := sendUserCascadeRelaySyncCap
	sendUserCascadeRelaySyncCap = 40 * time.Millisecond
	defer func() { sendUserCascadeRelaySyncCap = origCap }()

	var calls atomic.Int32
	firstFailed := make(chan struct{}, 1)
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/SendUserCascadeMessage") {
			n := calls.Add(1)
			if n == 1 {
				time.Sleep(120 * time.Millisecond)
				http.Error(w, "upstream transient failure", http.StatusServiceUnavailable)
				select {
				case firstFailed <- struct{}{}:
				default:
				}
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("{}"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{}"))
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	defer p.Shutdown()
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "test-token",
		IsHealthy: true,
	})

	reqBody, _ := json.Marshal(map[string]any{
		"cascadeId":   "cascade-relay-async-fail",
		"items":       []any{map[string]any{"text": "重试测试"}},
		"attachments": []any{map[string]any{"id": videoAtt.ID}},
	})
	const cmid = "relay-async-fail-cid"

	req1 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody))
	req1 = req1.WithContext(e2ee.WithE2EEDecrypted(req1.Context(), "dev-relay-2"))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-Client-Message-Id", cmid)
	rec1 := httptest.NewRecorder()
	p.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || rec1.Header().Get("X-Mgy-Async-Accepted") != "1" {
		t.Fatalf("expected async handoff 200, got %d header=%q", rec1.Code, rec1.Header().Get("X-Mgy-Async-Accepted"))
	}

	select {
	case <-firstFailed:
	case <-time.After(2 * time.Second):
		t.Fatal("first background upstream call did not complete")
	}
	// Give the goroutine a brief moment to execute dedup release after writing response.
	deadline := time.Now().Add(1 * time.Second)
	for {
		req2 := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(reqBody))
		req2 = req2.WithContext(e2ee.WithE2EEDecrypted(req2.Context(), "dev-relay-2"))
		req2.Header.Set("Content-Type", "application/json")
		req2.Header.Set("X-Client-Message-Id", cmid)
		rec2 := httptest.NewRecorder()
		p.ServeHTTP(rec2, req2)
		if calls.Load() >= 2 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("expected dedup released after background failure so retry hits upstream, calls=%d", calls.Load())
		}
		time.Sleep(20 * time.Millisecond)
	}
}
