package e2ee

import (
	"bytes"
	"strings"
	"testing"
)

// QA-3 (E2EE): A 10 MiB conversation-list JSON payload (> old 8 MiB ceiling, < new 32 MiB ceiling)
// must stay deflate-compressed (FrameTypeBinFlate) over relay instead of expanding uncompressed.
func TestQA3_E2EECompressesLarge10MiBListPayload(t *testing.T) {
	if maxE2EECompressBytes < 32<<20 {
		t.Fatalf("expected maxE2EECompressBytes >= 32 MiB, got %d", maxE2EECompressBytes)
	}
	// Construct a realistic ~10 MiB repetitive JSON conversation list
	entry := `{"summary":"Cleanroom Visual Inspection Pipeline v2","status":"CASCADE_RUN_STATUS_IDLE","stepCount":42,"lastModifiedTime":"2026-12-02T10:00:00Z","workspaceName":"cleanroom-vision"},`
	var buf bytes.Buffer
	buf.Grow(10<<20 + 1024)
	buf.WriteString(`{"trajectorySummaries":{`)
	for i := 0; buf.Len() < 10<<20; i++ {
		if i > 0 {
			buf.WriteByte(',')
		}
		buf.WriteString(`"cid-`)
		buf.WriteString(strings.Repeat("a", 12))
		buf.WriteString(`":`)
		buf.WriteString(strings.TrimSuffix(entry, ","))
	}
	buf.WriteString(`}}`)
	body := buf.Bytes()

	headers := map[string]string{"Content-Type": "application/json"}
	encoded, err := encodeBinaryHTTPResponse(200, headers, body, true)
	if err != nil {
		t.Fatalf("encodeBinaryHTTPResponse failed: %v", err)
	}
	if len(encoded) == 0 || encoded[0] != FrameTypeBinFlate {
		t.Fatalf("expected FrameTypeBinFlate (0x02) for 10 MiB JSON payload, got marker=0x%02x", encoded[0])
	}
	ratio := float64(len(body)) / float64(len(encoded))
	if ratio < 5.0 {
		t.Fatalf("expected >5x compression on 10 MiB JSON list, got %.2fx (in=%d out=%d)", ratio, len(body), len(encoded))
	}
}
