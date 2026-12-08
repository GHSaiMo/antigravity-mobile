package e2ee

import (
	"bytes"
	"compress/flate"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gorilla/websocket"
)

func TestPooledInPlaceCrypto_RoundTripWireCompatibility(t *testing.T) {
	key, err := RandomBytes(KeySize)
	if err != nil {
		t.Fatalf("RandomBytes: %v", err)
	}
	gcm, err := NewAEAD(key)
	if err != nil {
		t.Fatalf("NewAEAD: %v", err)
	}
	aad := FrameAAD("dev_phase2", "s2c")

	randomIncompressible := make([]byte, 12*1024)
	if _, err := rand.Read(randomIncompressible); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	cases := []struct {
		name       string
		body       []byte
		headers    map[string]string
		allowFlate bool
		wantFlate  bool
	}{
		{
			name:       "small_raw",
			body:       []byte(`{"ok":true}`),
			headers:    map[string]string{"Content-Type": "application/json"},
			allowFlate: true,
			wantFlate:  false,
		},
		{
			name:       "compressible_json",
			body:       bytes.Repeat([]byte(`{"cascadeId":"c-1","status":"IDLE","summary":"hello world"},`), 220),
			headers:    map[string]string{"Content-Type": "application/json"},
			allowFlate: true,
			wantFlate:  true,
		},
		{
			name:       "incompressible_random_fallback",
			body:       randomIncompressible,
			headers:    map[string]string{"Content-Type": "text/plain"},
			allowFlate: true,
			wantFlate:  false,
		},
		{
			name:       "oversized_above_pool_cap",
			body:       bytes.Repeat([]byte("0123456789abcdef"), 20*1024), // 320 KiB > 256 KiB large pool
			headers:    map[string]string{"Content-Type": "text/plain"},
			allowFlate: false,
			wantFlate:  false,
		},
	}

	// Verify EncryptWithAEADPooled + DecryptWithAEADInPlace + encodeAndEncryptBinaryHTTPResponsePooled
	// remain 100% wire-compatible with standard Decrypt(key, ...) concurrently under -race.
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for iter := 0; iter < 10; iter++ {
				for _, tc := range cases {
					// 1. Pooled encrypt -> standard Decrypt & in-place DecryptWithAEADInPlace.
					enc, release, err := EncryptWithAEADPooled(gcm, tc.body, aad)
					if err != nil {
						t.Errorf("%s EncryptWithAEADPooled: %v", tc.name, err)
						return
					}
					wireCopy := append([]byte(nil), enc...)
					release()

					decStd, err := Decrypt(key, wireCopy, aad)
					if err != nil || !bytes.Equal(decStd, tc.body) {
						t.Errorf("%s standard Decrypt mismatch: err=%v len=%d", tc.name, err, len(decStd))
						return
					}
					decInPlace, err := DecryptWithAEADInPlace(gcm, wireCopy, aad)
					if err != nil || !bytes.Equal(decInPlace, tc.body) {
						t.Errorf("%s DecryptWithAEADInPlace mismatch: err=%v len=%d", tc.name, err, len(decInPlace))
						return
					}

					// 2. Pooled binary HTTP response encode+encrypt -> standard Decrypt + decode.
					sealed, relResp, err := encodeAndEncryptBinaryHTTPResponsePooled(gcm, aad, http.StatusOK, tc.headers, tc.body, tc.allowFlate)
					if err != nil {
						t.Errorf("%s encodeAndEncryptBinaryHTTPResponsePooled: %v", tc.name, err)
						return
					}
					sealedCopy := append([]byte(nil), sealed...)
					relResp()

					plain, err := Decrypt(key, sealedCopy, aad)
					if err != nil || len(plain) < 5 {
						t.Errorf("%s response Decrypt failed: err=%v len=%d", tc.name, err, len(plain))
						return
					}
					frameType := plain[0]
					var unpacked []byte
					if tc.wantFlate {
						if frameType != FrameTypeBinFlate {
							t.Errorf("%s expected FrameTypeBinFlate (0x03), got 0x%02x", tc.name, frameType)
							return
						}
						fr := flate.NewReader(bytes.NewReader(plain[1:]))
						unpacked, err = io.ReadAll(fr)
						_ = fr.Close()
						if err != nil {
							t.Errorf("%s inflate failed: %v", tc.name, err)
							return
						}
					} else {
						if frameType != FrameTypeBinRaw {
							t.Errorf("%s expected FrameTypeBinRaw (0x02), got 0x%02x", tc.name, frameType)
							return
						}
						unpacked = plain[1:]
					}
					metaLen := binary.BigEndian.Uint32(unpacked[:4])
					var meta InnerHTTPMeta
					if err := json.Unmarshal(unpacked[4:4+metaLen], &meta); err != nil {
						t.Errorf("%s meta unmarshal: %v", tc.name, err)
						return
					}
					if meta.Status != http.StatusOK || !bytes.Equal(unpacked[4+metaLen:], tc.body) {
						t.Errorf("%s response body/status mismatch: status=%d len=%d", tc.name, meta.Status, len(unpacked[4+metaLen:]))
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

func TestHandleWS_PooledInPlaceRoundTripFlateAndSeqV1(t *testing.T) {
	gwID, err := GenerateIdentity()
	if err != nil {
		t.Fatalf("GenerateIdentity: %v", err)
	}
	devID := "dev_ws_phase2"
	devToken := "tok_ws_phase2"
	devKey, err := RandomBytes(KeySize)
	if err != nil {
		t.Fatalf("RandomBytes: %v", err)
	}
	devAEAD, err := NewAEAD(devKey)
	if err != nil {
		t.Fatalf("NewAEAD: %v", err)
	}

	wsUpgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	innerMux := http.NewServeMux()
	innerMux.HandleFunc("/gateway/echo", func(w http.ResponseWriter, r *http.Request) {
		conn, err := wsUpgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			mt, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			if err := conn.WriteMessage(mt, msg); err != nil {
				return
			}
		}
	})
	innerSrv := httptest.NewServer(innerMux)
	defer innerSrv.Close()

	h := &Handler{
		Identity: gwID,
		LookupAEAD: func(id string) (cipher.AEAD, bool) {
			if id == devID {
				return devAEAD, true
			}
			return nil, false
		},
		ValidateToken: func(raw string) (string, bool) {
			if raw == devToken {
				return devID, true
			}
			return "", false
		},
		LocalWSAddr: func() string {
			return strings.TrimPrefix(innerSrv.URL, "http://")
		},
	}

	outerMux := http.NewServeMux()
	outerMux.HandleFunc("/api/v1/e2ee/ws", h.HandleWS)
	outerSrv := httptest.NewServer(outerMux)
	defer outerSrv.Close()

	wsURL := "ws" + strings.TrimPrefix(outerSrv.URL, "http") + "/api/v1/e2ee/ws?d=" + devID
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial outer e2ee ws: %v", err)
	}
	defer conn.Close()

	// Send encrypted ws-open frame enabling flate + seq v1.
	openPlain, _ := json.Marshal(WSOpenFrame{
		Path:    "/gateway/echo",
		Headers: map[string]string{"Authorization": "Bearer " + devToken},
		Enc:     "flate",
		Seq:     "v1",
	})
	openEnc, err := Encrypt(devKey, openPlain, FrameAAD(devID, "ws-open"))
	if err != nil {
		t.Fatalf("encrypt ws-open: %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, openEnc); err != nil {
		t.Fatalf("send ws-open: %v", err)
	}

	messages := []struct {
		name      string
		payload   []byte
		wantFlate bool
	}{
		{
			name:      "small_raw",
			payload:   []byte(`{"type":"ping","v":1}`),
			wantFlate: false,
		},
		{
			name:      "large_flate",
			payload:   bytes.Repeat([]byte(`{"type":"summaries_delta","cascadeId":"c-42","title":"hello"},`), 120),
			wantFlate: true,
		},
	}

	for seq, tc := range messages {
		c2sPlain := append([]byte{byte(websocket.TextMessage)}, tc.payload...)
		c2sEnc, err := Encrypt(devKey, c2sPlain, FrameSeqAAD(devID, "ws-c2s", uint64(seq)))
		if err != nil {
			t.Fatalf("%s encrypt c2s: %v", tc.name, err)
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, c2sEnc); err != nil {
			t.Fatalf("%s write c2s: %v", tc.name, err)
		}

		mt, s2cEnc, err := conn.ReadMessage()
		if err != nil {
			t.Fatalf("%s read s2c: %v", tc.name, err)
		}
		if mt != websocket.BinaryMessage {
			t.Fatalf("%s expected binary outer ws frame, got %d", tc.name, mt)
		}
		s2cPlain, err := Decrypt(devKey, s2cEnc, FrameSeqAAD(devID, "ws-s2c", uint64(seq)))
		if err != nil {
			t.Fatalf("%s decrypt s2c seq=%d failed: %v", tc.name, seq, err)
		}
		if len(s2cPlain) < 1 {
			t.Fatalf("%s empty s2c frame", tc.name)
		}
		var got []byte
		if tc.wantFlate {
			wantType := byte(websocket.TextMessage) | wsCompressedFlag
			if s2cPlain[0] != wantType {
				t.Fatalf("%s expected compressed text frame type (0x%02x), got 0x%02x", tc.name, wantType, s2cPlain[0])
			}
			fr := flate.NewReader(bytes.NewReader(s2cPlain[1:]))
			got, err = io.ReadAll(fr)
			_ = fr.Close()
			if err != nil {
				t.Fatalf("%s inflate s2c: %v", tc.name, err)
			}
		} else {
			if s2cPlain[0] != byte(websocket.TextMessage) {
				t.Fatalf("%s expected uncompressed text frame type (0x%02x), got 0x%02x", tc.name, byte(websocket.TextMessage), s2cPlain[0])
			}
			got = s2cPlain[1:]
		}
		if !bytes.Equal(got, tc.payload) {
			t.Fatalf("%s echoed payload mismatch: got len=%d want len=%d", tc.name, len(got), len(tc.payload))
		}
	}
}
