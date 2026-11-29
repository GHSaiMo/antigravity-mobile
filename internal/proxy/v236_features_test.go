package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"antigravity-mobile/internal/inspector"
	"github.com/gorilla/websocket"
)

func makeValidPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 12, G: 120, B: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png encode: %v", err)
	}
	return buf.Bytes()
}

func makeValidJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{R: 200, G: 80, B: 40, A: 255})
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("jpeg encode: %v", err)
	}
	return buf.Bytes()
}

func makeValidGIF(t *testing.T) []byte {
	t.Helper()
	img := image.NewPaletted(image.Rect(0, 0, 2, 2), color.Palette{color.Black, color.White})
	var buf bytes.Buffer
	if err := gif.Encode(&buf, img, nil); err != nil {
		t.Fatalf("gif encode: %v", err)
	}
	return buf.Bytes()
}

func makeValidMinimalWebP() []byte {
	// RIFF + size(16) + WEBP + VP8L + chunkSize(4) + 4 payload bytes => total 24 bytes
	buf := make([]byte, 24)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], 16)
	copy(buf[8:12], "WEBP")
	copy(buf[12:16], "VP8L")
	binary.LittleEndian.PutUint32(buf[16:20], 4)
	copy(buf[20:24], []byte{0x2f, 0x00, 0x00, 0x00})
	return buf
}

func TestV236RehydrateSupportsAgentsSkillsWithGeminiPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	agentsOnlyPath := filepath.Join(home, ".agents", "skills", "only-agents", "SKILL.md")
	agentsSharedPath := filepath.Join(home, ".agents", "skills", "shared-skill", "SKILL.md")
	geminiSharedPath := filepath.Join(home, ".gemini", "config", "skills", "shared-skill", "SKILL.md")

	for p, content := range map[string]string{
		agentsOnlyPath:   "AGENTS_ONLY_SKILL_BODY",
		agentsSharedPath: "AGENTS_SHARED_SHADOWED_BODY",
		geminiSharedPath: "GEMINI_SHARED_AUTHORITATIVE_BODY",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	transcriptPath := filepath.Join(t.TempDir(), "transcript.jsonl")
	lines := []map[string]any{
		{"step_index": 1, "type": "CORTEX_STEP_TYPE_USER_INPUT", "content": "Load both skills"},
		{"step_index": 2, "type": "CORTEX_STEP_TYPE_TOOL", "tool_name": "read_file", "path": agentsOnlyPath},
		{"step_index": 3, "type": "CORTEX_STEP_TYPE_TOOL", "tool_name": "read_file", "path": geminiSharedPath},
		{"step_index": 4, "type": "CORTEX_STEP_TYPE_TOOL", "tool_name": "read_file", "path": agentsSharedPath},
	}
	var sb strings.Builder
	for _, row := range lines {
		b, err := json.Marshal(row)
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(b)
		sb.WriteByte('\n')
	}
	if err := os.WriteFile(transcriptPath, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	msg := buildRehydrationMessage(transcriptPath, 10, rehydrateHookInput{}, time.Now().Add(3*time.Second))
	if !strings.Contains(msg, "AGENTS_ONLY_SKILL_BODY") {
		t.Errorf("expected ~/.agents/skills skill to be restored, got:\n%s", msg)
	}
	if !strings.Contains(msg, "GEMINI_SHARED_AUTHORITATIVE_BODY") {
		t.Errorf("expected ~/.gemini skill to be restored, got:\n%s", msg)
	}
	if strings.Contains(msg, "AGENTS_SHARED_SHADOWED_BODY") {
		t.Errorf("expected ~/.gemini skill to take precedence over same-named ~/.agents/skills skill, got:\n%s", msg)
	}
}

func TestV236AttachmentUploadValidatesImageIntegrity(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("MGY_INBOX_DIR", filepath.Join(home, "inbox"))

	validPNG := makeValidPNG(t)
	validJPEG := makeValidJPEG(t)
	validGIF := makeValidGIF(t)
	validWebP := makeValidMinimalWebP()

	truncatedPNG := validPNG[:len(validPNG)-12]
	truncatedJPEG := validJPEG[:len(validJPEG)-4]
	truncatedWebP := validWebP[:len(validWebP)-4]
	garbagePNG := []byte("this is definitely not a valid png image payload at all")

	p := NewProxy(inspector.NewInspector(5 * time.Second))

	upload := func(name string, payload []byte) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/attachments", bytes.NewReader(payload))
		req.Header.Set("X-File-Name", url.PathEscape(name))
		rr := httptest.NewRecorder()
		p.HandleAttachmentUpload(rr, req)
		return rr
	}

	for name, data := range map[string][]byte{
		"ok.png":   validPNG,
		"ok.jpg":   validJPEG,
		"ok.gif":   validGIF,
		"ok.webp":  validWebP,
		"note.txt": []byte("plain text attachment"),
	} {
		if rr := upload(name, data); rr.Code != http.StatusOK {
			t.Errorf("expected %s upload to succeed, got %d: %s", name, rr.Code, rr.Body.String())
		}
	}

	for name, data := range map[string][]byte{
		"cut.png":   truncatedPNG,
		"cut.jpg":   truncatedJPEG,
		"cut.webp":  truncatedWebP,
		"fake.png":  garbagePNG,
		"fake.jpeg": garbagePNG,
	} {
		rr := upload(name, data)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("expected corrupt/truncated %s upload to return 400, got %d: %s", name, rr.Code, rr.Body.String())
		}
		if !strings.Contains(rr.Body.String(), `"invalid_image"`) {
			t.Errorf("expected invalid_image error code for %s, got %s", name, rr.Body.String())
		}
	}
}

func TestV236SendUserCascadeMessageRejectsCorruptOrTruncatedImages(t *testing.T) {
	p, rec := newSendTestProxy(t)

	validPNG := makeValidPNG(t)
	validJPEG := makeValidJPEG(t)
	truncatedPNG := validPNG[:len(validPNG)-12]
	truncatedJPEG := validJPEG[:len(validJPEG)-4]
	garbageBytes := bytes.Repeat([]byte("X"), 64)

	postSend := func(payload map[string]any) *httptest.ResponseRecorder {
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/exa.language_server_pb.LanguageServerService/SendUserCascadeMessage", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		rr := httptest.NewRecorder()
		p.ServeHTTP(rr, req)
		return rr
	}

	badPayloads := []struct {
		name    string
		payload map[string]any
	}{
		{
			name: "invalid base64",
			payload: map[string]any{
				"cascadeId": "cas-bad-b64",
				"items":     []any{map[string]any{"text": "check"}},
				"media":     []any{map[string]any{"inlineData": "%%%not-base64%%%", "mimeType": "image/png"}},
			},
		},
		{
			name: "truncated png",
			payload: map[string]any{
				"cascadeId": "cas-trunc-png",
				"items":     []any{map[string]any{"text": "check"}},
				"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(truncatedPNG), "mimeType": "image/png"}},
			},
		},
		{
			name: "truncated jpeg",
			payload: map[string]any{
				"cascadeId": "cas-trunc-jpg",
				"items":     []any{map[string]any{"text": "check"}},
				"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(truncatedJPEG), "mimeType": "image/jpeg"}},
			},
		},
		{
			name: "garbage bytes with image mime",
			payload: map[string]any{
				"cascadeId": "cas-garbage-img",
				"items":     []any{map[string]any{"text": "check"}},
				"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(garbageBytes), "mimeType": "image/png"}},
			},
		},
	}

	for _, tc := range badPayloads {
		rr := postSend(tc.payload)
		if rr.Code != http.StatusBadRequest {
			t.Errorf("%s: expected 400, got %d (%s)", tc.name, rr.Code, rr.Body.String())
		}
	}

	rec.mu.Lock()
	forwardedAfterBad := len(rec.bodies)
	rec.mu.Unlock()
	if forwardedAfterBad != 0 {
		t.Fatalf("expected 0 upstream forwards for invalid images, got %d", forwardedAfterBad)
	}

	goodPayloads := []map[string]any{
		{
			"cascadeId": "cas-good-png",
			"items":     []any{map[string]any{"text": "ok png"}},
			"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(validPNG), "mimeType": "image/png"}},
		},
		{
			"cascadeId": "cas-good-jpg",
			"items":     []any{map[string]any{"text": "ok jpg"}},
			"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(validJPEG), "mimeType": "image/jpeg"}},
		},
		{
			"cascadeId": "cas-good-audio",
			"items":     []any{map[string]any{"text": "ok audio"}},
			"media":     []any{map[string]any{"inlineData": base64.StdEncoding.EncodeToString(garbageBytes), "mimeType": "audio/mp4"}},
		},
	}
	for i, pl := range goodPayloads {
		if rr := postSend(pl); rr.Code != http.StatusOK {
			t.Errorf("good payload %d failed: %d %s", i, rr.Code, rr.Body.String())
		}
	}
}

func TestV236VoiceWebSocketGracefulCloseAndPostHangupStreamWake(t *testing.T) {
	origGrace := voiceUpstreamCloseGrace
	origDelays := voicePostCloseRefreshDelays
	voiceUpstreamCloseGrace = 80 * time.Millisecond
	voicePostCloseRefreshDelays = []time.Duration{25 * time.Millisecond}
	defer func() {
		voiceUpstreamCloseGrace = origGrace
		voicePostCloseRefreshDelays = origDelays
	}()

	var mu sync.Mutex
	var closeCodes []int

	upgrader := websocket.Upgrader{
		CheckOrigin:  func(*http.Request) bool { return true },
		Subprotocols: []string{"jetski-voice-proto"},
	}
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				if ce, ok := err.(*websocket.CloseError); ok {
					mu.Lock()
					closeCodes = append(closeCodes, ce.Code)
					mu.Unlock()
				}
				return
			}
		}
	}))
	defer upstream.Close()

	p := NewProxy(inspector.NewInspector(5 * time.Second))
	p.updateUpstream(inspector.InstanceInfo{
		Port:      upstream.Listener.Addr().(*net.TCPAddr).Port,
		CSRFToken: "voice-tok",
		IsHealthy: true,
	})

	gw := httptest.NewServer(http.HandlerFunc(p.HandleVoiceWebSocket))
	defer gw.Close()

	const cascadeID = "voice-handoff-cascade"
	touchCh, cleanup := p.registerStreamTouchListener(cascadeID)
	defer cleanup()

	wsURL := "ws" + strings.TrimPrefix(gw.URL, "http") + "/voice/ws?conversation_id=" + cascadeID + "&sample_rate=16000"
	clientConn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial voice ws: %v", err)
	}
	// Simulate abrupt drop (no client close frame) to verify gateway still sends CloseNormalClosure upstream.
	_ = clientConn.Close()

	// Wait for immediate wake after voice session ends.
	select {
	case <-touchCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected immediate stream wake after voice call ended")
	}

	// Wait for the delayed post-close refresh wake (25ms).
	select {
	case <-touchCh:
	case <-time.After(2 * time.Second):
		t.Fatal("expected delayed post-close stream wake for persisted voice context")
	}

	mu.Lock()
	defer mu.Unlock()
	if len(closeCodes) == 0 || closeCodes[0] != websocket.CloseNormalClosure {
		t.Fatalf("expected upstream to receive CloseNormalClosure (1000), got %v", closeCodes)
	}
}
