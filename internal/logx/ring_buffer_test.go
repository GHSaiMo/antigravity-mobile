package logx

import (
	"bytes"
	"fmt"
	"log"
	"strings"
	"testing"
)

func TestRingBufferWrapAndOrder(t *testing.T) {
	rb := NewRingBuffer(3)
	for i := 1; i <= 5; i++ {
		_, _ = fmt.Fprintf(rb, "line-%d\n", i)
	}
	lines, total := rb.RecentLines(10)
	if total != 3 {
		t.Fatalf("expected total=3, got %d", total)
	}
	want := []string{"line-3", "line-4", "line-5"}
	if strings.Join(lines, ",") != strings.Join(want, ",") {
		t.Fatalf("expected %v, got %v", want, lines)
	}

	tail, _ := rb.RecentLines(2)
	if len(tail) != 2 || tail[0] != "line-4" || tail[1] != "line-5" {
		t.Fatalf("unexpected tail: %v", tail)
	}
}

func TestRingBufferPartialWriteAndTruncation(t *testing.T) {
	rb := NewRingBuffer(4)
	_, _ = rb.Write([]byte("part1-"))
	_, _ = rb.Write([]byte("part2\n"))
	longLine := strings.Repeat("a", MaxRingLineBytes+128) + "\n"
	_, _ = rb.Write([]byte(longLine))

	lines, _ := rb.RecentLines(10)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d: %v", len(lines), lines)
	}
	if lines[0] != "part1-part2" {
		t.Fatalf("expected joined partial line, got %q", lines[0])
	}
	if len(lines[1]) > MaxRingLineBytes+4 {
		t.Fatalf("expected truncated line <= %d bytes, got %d", MaxRingLineBytes+4, len(lines[1]))
	}
}

func TestSanitizeDiagnosticLine(t *testing.T) {
	cases := []struct {
		in      string
		mustNot []string
	}{
		{
			in:      "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.secret",
			mustNot: []string{"eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9"},
		},
		{
			in:      "pair uri agy://pair?host=192.168.1.2&port=58900&code=ABC123&pk=deadbeef",
			mustNot: []string{"ABC123", "deadbeef"},
		},
		{
			in:      "request failed csrf_token=tok_supersecret123 admin_token=adm_999999 /api/v1/x?token=qry_secret&ok=1",
			mustNot: []string{"tok_supersecret123", "adm_999999", "qry_secret"},
		},
	}
	for _, tc := range cases {
		got := SanitizeDiagnosticLine(tc.in)
		for _, bad := range tc.mustNot {
			if strings.Contains(got, bad) {
				t.Errorf("SanitizeDiagnosticLine(%q) leaked %q -> %q", tc.in, bad, got)
			}
		}
	}
}

func TestInitFeedsDefaultRingBuffer(t *testing.T) {
	DefaultRingBuffer().Reset()
	var buf bytes.Buffer
	Init(&buf)
	log.Printf("gateway diag smoke test token=secret_xyz_123")

	lines, total := DefaultRingBuffer().RecentSanitizedLines(10)
	if total == 0 || len(lines) == 0 {
		t.Fatalf("expected default ring buffer to capture std log output")
	}
	last := lines[len(lines)-1]
	if !strings.Contains(last, "gateway diag smoke test") {
		t.Fatalf("unexpected captured line: %q", last)
	}
	if strings.Contains(last, "secret_xyz_123") {
		t.Fatalf("expected token to be redacted in sanitized line: %q", last)
	}
}
