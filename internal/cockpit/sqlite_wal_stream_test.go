package cockpit

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

type syntheticWALFrame struct {
	pageNum           uint32
	dbSizeAfterCommit uint32
	fillByte          byte
}

func buildSyntheticWALFile(t *testing.T, pageSize int, frames []syntheticWALFrame) string {
	t.Helper()
	const (
		salt1 uint32 = 0x11223344
		salt2 uint32 = 0x55667788
	)

	var buf bytes.Buffer
	var hdr [32]byte
	binary.BigEndian.PutUint32(hdr[0:4], walMagicLE)
	binary.BigEndian.PutUint32(hdr[4:8], 3007000)
	binary.BigEndian.PutUint32(hdr[8:12], uint32(pageSize))
	binary.BigEndian.PutUint32(hdr[12:16], 1)
	binary.BigEndian.PutUint32(hdr[16:20], salt1)
	binary.BigEndian.PutUint32(hdr[20:24], salt2)
	s0, s1 := walChecksum(hdr[:24], false, 0, 0)
	binary.BigEndian.PutUint32(hdr[24:28], s0)
	binary.BigEndian.PutUint32(hdr[28:32], s1)
	buf.Write(hdr[:])

	for _, f := range frames {
		var fHdr [24]byte
		binary.BigEndian.PutUint32(fHdr[0:4], f.pageNum)
		binary.BigEndian.PutUint32(fHdr[4:8], f.dbSizeAfterCommit)
		binary.BigEndian.PutUint32(fHdr[8:12], salt1)
		binary.BigEndian.PutUint32(fHdr[12:16], salt2)
		pageData := bytes.Repeat([]byte{f.fillByte}, pageSize)
		s0, s1 = walChecksum(fHdr[0:8], false, s0, s1)
		s0, s1 = walChecksum(pageData, false, s0, s1)
		binary.BigEndian.PutUint32(fHdr[16:20], s0)
		binary.BigEndian.PutUint32(fHdr[20:24], s1)
		buf.Write(fHdr[:])
		buf.Write(pageData)
	}

	walPath := filepath.Join(t.TempDir(), "test.db-wal")
	if err := os.WriteFile(walPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write synthetic wal: %v", err)
	}
	return walPath
}

func TestLoadSQLiteWALPages_StreamingMatchesContiguousAndReusesBuffers(t *testing.T) {
	const pageSize = 4096
	frames := []syntheticWALFrame{
		// Commit 1: page 1 = 0x11, page 2 = 0x22
		{pageNum: 1, dbSizeAfterCommit: 0, fillByte: 0x11},
		{pageNum: 2, dbSizeAfterCommit: 2, fillByte: 0x22},
		// Commit 2: page 1 overwritten twice within txn (0x33 -> 0x44), page 3 added (0x55)
		{pageNum: 1, dbSizeAfterCommit: 0, fillByte: 0x33},
		{pageNum: 1, dbSizeAfterCommit: 0, fillByte: 0x44},
		{pageNum: 3, dbSizeAfterCommit: 3, fillByte: 0x55},
		// Commit 3: page 2 overwritten (0x66), page 4 added (0x77)
		{pageNum: 2, dbSizeAfterCommit: 0, fillByte: 0x66},
		{pageNum: 4, dbSizeAfterCommit: 4, fillByte: 0x77},
		// Uncommitted trailing frame: page 1 = 0x99 (must NOT appear in committed result)
		{pageNum: 1, dbSizeAfterCommit: 0, fillByte: 0x99},
		{pageNum: 5, dbSizeAfterCommit: 0, fillByte: 0xAA},
	}
	walPath := buildSyntheticWALFile(t, pageSize, frames)

	origCap := maxContiguousWALRead
	t.Cleanup(func() { maxContiguousWALRead = origCap })

	// 1. Contiguous path
	maxContiguousWALRead = 10 << 20
	want := loadSQLiteWALPages(walPath, pageSize)

	// 2. Forced streaming path
	maxContiguousWALRead = 1
	got := loadSQLiteWALPages(walPath, pageSize)

	if len(want) != 4 || len(got) != 4 {
		t.Fatalf("expected 4 committed pages in both paths, want=%d got=%d", len(want), len(got))
	}
	expectedFill := map[uint32]byte{
		1: 0x44,
		2: 0x66,
		3: 0x55,
		4: 0x77,
	}
	for pNum, fill := range expectedFill {
		wPage := want[pNum]
		gPage := got[pNum]
		if !bytes.Equal(wPage, gPage) {
			t.Fatalf("page %d mismatch between contiguous and streaming WAL paths", pNum)
		}
		if len(gPage) != pageSize || gPage[0] != fill || gPage[pageSize-1] != fill {
			t.Fatalf("page %d unexpected content: len=%d first=0x%x want=0x%x", pNum, len(gPage), gPage[0], fill)
		}
	}
	if _, hasUncommitted := got[5]; hasUncommitted {
		t.Fatalf("uncommitted page 5 leaked into committed WAL pages")
	}
}
