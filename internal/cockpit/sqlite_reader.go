package cockpit

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

const (
	sqliteMagicHeader       = "SQLite format 3\x00"
	walMagicLE              = 0x377f0682
	walMagicBE              = 0x377f0683
	maxSQLitePayload        = 16 << 20 // 16 MiB safety cap per row
	maxSQLitePages          = 1 << 20  // 1M pages guard
	maxOverflowHops         = 65536
	maxSQLiteBTreeDepth     = 64   // guards against stack overflow on corrupt deep interior chains
	maxCachedSQLitePages    = 4096 // ~16 MiB cap per short-lived reader handle
	walStreamReadBufSize    = 256 << 10
	walIndexStreamBufSize   = 64 << 10
	maxWALIndexCacheEntries = 16
	maxSummaryRowsCacheDBs  = 8
)

// maxContiguousWALRead caps single-buffer WAL loading so multi-tens-of-MiB active conversation
// WAL files stream through a 256 KiB buffer and deduplicate overwritten pages instead of
// allocating 30-60 MiB contiguous heap slices on every poll.
var maxContiguousWALRead int64 = 4 << 20

var (
	errSQLiteStopWalk = errors.New("sqlite stop btree walk")
	errSQLiteWALStale = errors.New("sqlite wal frame changed concurrently")

	// pureSQLiteReadBytes tracks cumulative bytes read from SQLite .db and -wal files
	// by pure-Go readers (used by perf tests and benchmarks to verify read amplification fixes).
	pureSQLiteReadBytes atomic.Int64

	walIndexCacheMu sync.RWMutex
	walIndexCache   = make(map[string]*sqliteWALIndexSnapshot)

	summaryRowsCacheMu sync.RWMutex
	summaryRowsCache   = make(map[string]*cachedSummaryRowsSnapshot)

	walStreamReaderPool = sync.Pool{
		New: func() any {
			return bufio.NewReaderSize(nil, walIndexStreamBufSize)
		},
	}
)

type countingReader struct {
	r io.Reader
}

func (c countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		pureSQLiteReadBytes.Add(int64(n))
	}
	return n, err
}

type sqliteWALIndexSnapshot struct {
	pageSize              int
	hdr                   [32]byte
	bigEndian             bool
	salt1                 uint32
	salt2                 uint32
	fileSize              int64
	modNano               int64
	scannedOffset         int64
	committedOffset       int64
	committedS0           uint32
	committedS1           uint32
	lastCommittedFrameHdr [24]byte
	offsets               map[uint32]int64 // pageNum -> frame start offset (24-byte hdr + pageSize data)
}

type sqliteDBHeaderStamp struct {
	changeCounter   uint32
	pageCount       uint32
	versionValidFor uint32
}

type cachedSummaryRowsSnapshot struct {
	dbSize            int64
	dbModNano         int64
	dbHeaderStamp     sqliteDBHeaderStamp
	hasWAL            bool
	walHdr            [32]byte
	walCommitOffset   int64
	visitedWALOffsets map[uint32]int64
	rows              []PureConversationSummaryRow
}

// ResetPureSQLiteCachesForTest clears pure-Go SQLite WAL index and summary row caches.
func ResetPureSQLiteCachesForTest() {
	walIndexCacheMu.Lock()
	clear(walIndexCache)
	walIndexCacheMu.Unlock()

	summaryRowsCacheMu.Lock()
	clear(summaryRowsCache)
	summaryRowsCacheMu.Unlock()
}

// PureSQLiteReadBytesTotal returns cumulative bytes read by pure-Go SQLite readers.
func PureSQLiteReadBytesTotal() int64 {
	return pureSQLiteReadBytes.Load()
}

type sqliteRow struct {
	RowID  int64
	Values []any // nil, int64, float64, []byte, string
}

type pureSQLiteDB struct {
	file          *os.File
	fileSize      int64
	fileModNano   int64
	dbHeaderStamp sqliteDBHeaderStamp
	pageSize      int
	usableSize    int
	walPath       string
	walFile       *os.File
	walSnap       *sqliteWALIndexSnapshot
	walPages      map[uint32][]byte
	pageCache     map[uint32][]byte
	visitedPages  map[uint32]struct{}
}

func openPureSQLiteDB(dbPath string) (*pureSQLiteDB, error) {
	f, err := os.Open(dbPath)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if st.IsDir() || st.Size() < 100 {
		_ = f.Close()
		return nil, errors.New("file too small to be sqlite3")
	}

	var hdr [100]byte
	nHdr, err := f.ReadAt(hdr[:], 0)
	pureSQLiteReadBytes.Add(int64(nHdr))
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if string(hdr[:16]) != sqliteMagicHeader {
		_ = f.Close()
		return nil, errors.New("invalid sqlite3 magic header")
	}

	rawPageSize := int(binary.BigEndian.Uint16(hdr[16:18]))
	pageSize := rawPageSize
	if pageSize == 1 {
		pageSize = 65536
	}
	if pageSize < 512 || pageSize > 65536 || (pageSize&(pageSize-1)) != 0 {
		_ = f.Close()
		return nil, fmt.Errorf("invalid sqlite3 page size: %d", rawPageSize)
	}

	reserved := int(hdr[20])
	usableSize := pageSize - reserved
	if usableSize < 480 {
		_ = f.Close()
		return nil, fmt.Errorf("invalid sqlite3 usable size: %d", usableSize)
	}

	headerStamp := sqliteDBHeaderStamp{
		changeCounter:   binary.BigEndian.Uint32(hdr[24:28]),
		pageCount:       binary.BigEndian.Uint32(hdr[28:32]),
		versionValidFor: binary.BigEndian.Uint32(hdr[92:96]),
	}

	// Build/advance incremental WAL page-offset index first (reading only newly appended
	// frames and storing 8-byte file offsets rather than copying multi-MiB FTS5 pages into RAM),
	// then refresh main DB size so a concurrent WAL checkpoint that grew dbPath while truncating
	// -wal does not leave db.fileSize stale.
	walPath := filepath.Clean(dbPath + "-wal")
	walFile, walSnap := loadSQLiteWALIndex(walPath, pageSize)
	fileSize := st.Size()
	fileModNano := st.ModTime().UnixNano()
	if postSt, postErr := f.Stat(); postErr == nil && !postSt.IsDir() {
		if postSt.Size() > fileSize {
			fileSize = postSt.Size()
		}
		if postSt.ModTime().UnixNano() != fileModNano {
			fileModNano = postSt.ModTime().UnixNano()
			// Re-read header stamp if main DB mutated concurrently during WAL load.
			var postHdr [100]byte
			if pn, perr := f.ReadAt(postHdr[:], 0); perr == nil {
				pureSQLiteReadBytes.Add(int64(pn))
				headerStamp = sqliteDBHeaderStamp{
					changeCounter:   binary.BigEndian.Uint32(postHdr[24:28]),
					pageCount:       binary.BigEndian.Uint32(postHdr[28:32]),
					versionValidFor: binary.BigEndian.Uint32(postHdr[92:96]),
				}
			}
		}
	}

	db := &pureSQLiteDB{
		file:          f,
		fileSize:      fileSize,
		fileModNano:   fileModNano,
		dbHeaderStamp: headerStamp,
		pageSize:      pageSize,
		usableSize:    usableSize,
		walPath:       walPath,
		walFile:       walFile,
		walSnap:       walSnap,
		pageCache:     make(map[uint32][]byte, 32),
	}
	return db, nil
}

func (db *pureSQLiteDB) Close() {
	if db == nil {
		return
	}
	if db.walFile != nil {
		_ = db.walFile.Close()
		db.walFile = nil
	}
	if db.file != nil {
		_ = db.file.Close()
		db.file = nil
	}
}

func (db *pureSQLiteDB) verifyWALHeaderUnchanged() bool {
	if db == nil || db.walFile == nil || db.walSnap == nil {
		return true
	}
	var hdr [32]byte
	n, err := db.walFile.ReadAt(hdr[:], 0)
	pureSQLiteReadBytes.Add(int64(n))
	if err != nil || hdr != db.walSnap.hdr {
		invalidateWALIndexCache(db.walPath)
		return false
	}
	return true
}

func invalidateWALIndexCache(walPath string) {
	if walPath == "" {
		return
	}
	clean := filepath.Clean(walPath)
	walIndexCacheMu.Lock()
	delete(walIndexCache, clean)
	walIndexCacheMu.Unlock()
}

func (db *pureSQLiteDB) readPage(pageNum uint32) ([]byte, error) {
	if pageNum == 0 || pageNum > maxSQLitePages {
		return nil, fmt.Errorf("invalid page number %d", pageNum)
	}
	if db.visitedPages != nil {
		db.visitedPages[pageNum] = struct{}{}
	}
	if db.walPages != nil {
		if p, ok := db.walPages[pageNum]; ok {
			return p, nil
		}
	}
	if db.pageCache != nil {
		if p, ok := db.pageCache[pageNum]; ok {
			return p, nil
		}
	}
	if db.walFile != nil && db.walSnap != nil && len(db.walSnap.offsets) > 0 {
		if frameOff, ok := db.walSnap.offsets[pageNum]; ok {
			raw := make([]byte, 24+db.pageSize)
			n, err := db.walFile.ReadAt(raw, frameOff)
			pureSQLiteReadBytes.Add(int64(n))
			if err != nil {
				invalidateWALIndexCache(db.walPath)
				return nil, errSQLiteWALStale
			}
			fPage := binary.BigEndian.Uint32(raw[0:4])
			fSalt1 := binary.BigEndian.Uint32(raw[8:12])
			fSalt2 := binary.BigEndian.Uint32(raw[12:16])
			if fPage != pageNum || fSalt1 != db.walSnap.salt1 || fSalt2 != db.walSnap.salt2 {
				invalidateWALIndexCache(db.walPath)
				return nil, errSQLiteWALStale
			}
			buf := raw[24:]
			if db.pageCache != nil && len(db.pageCache) < maxCachedSQLitePages {
				db.pageCache[pageNum] = buf
			}
			return buf, nil
		}
	}
	offset := int64(pageNum-1) * int64(db.pageSize)
	if offset < 0 {
		return nil, fmt.Errorf("page %d out of bounds (fileSize=%d)", pageNum, db.fileSize)
	}
	if offset+int64(db.pageSize) > db.fileSize {
		// Re-stat once in case a concurrent SQLite WAL checkpoint extended dbPath after open.
		if st, statErr := db.file.Stat(); statErr == nil && !st.IsDir() && st.Size() > db.fileSize {
			db.fileSize = st.Size()
		}
		if offset+int64(db.pageSize) > db.fileSize {
			return nil, fmt.Errorf("page %d out of bounds (fileSize=%d)", pageNum, db.fileSize)
		}
	}
	buf := make([]byte, db.pageSize)
	n, err := db.file.ReadAt(buf, offset)
	pureSQLiteReadBytes.Add(int64(n))
	if err != nil {
		return nil, err
	}
	if db.pageCache != nil && len(db.pageCache) < maxCachedSQLitePages {
		db.pageCache[pageNum] = buf
	}
	return buf, nil
}

func walChecksum(data []byte, bigEndian bool, s0, s1 uint32) (uint32, uint32) {
	for i := 0; i+8 <= len(data); i += 8 {
		var x0, x1 uint32
		if bigEndian {
			x0 = binary.BigEndian.Uint32(data[i : i+4])
			x1 = binary.BigEndian.Uint32(data[i+4 : i+8])
		} else {
			x0 = binary.LittleEndian.Uint32(data[i : i+4])
			x1 = binary.LittleEndian.Uint32(data[i+4 : i+8])
		}
		s0 += x0 + s1
		s1 += x1 + s0
	}
	return s0, s1
}

// loadSQLiteWALIndex incrementally maintains a lock-free page-number -> WAL frame-offset
// index for walPath. Already-committed frames are never re-read or re-checksummed on
// subsequent appends as long as the 32-byte WAL header and last committed frame header match.
// Crucially, page payloads (such as multi-MiB conversations_fts_* B-tree pages) are never
// copied into RAM; only the ~65 pages actually walked by the caller are read on demand via
// verified ReadAt. The returned *os.File is short-lived and always closed by db.Close().
func loadSQLiteWALIndex(walPath string, expectedPageSize int) (*os.File, *sqliteWALIndexSnapshot) {
	cleanPath := filepath.Clean(walPath)
	f, err := os.Open(cleanPath)
	if err != nil {
		invalidateWALIndexCache(cleanPath)
		return nil, nil
	}

	st, err := f.Stat()
	if err != nil || st.IsDir() || st.Size() < 32 {
		_ = f.Close()
		invalidateWALIndexCache(cleanPath)
		return nil, nil
	}

	var hdr [32]byte
	nHdr, err := f.ReadAt(hdr[:], 0)
	pureSQLiteReadBytes.Add(int64(nHdr))
	if err != nil {
		_ = f.Close()
		invalidateWALIndexCache(cleanPath)
		return nil, nil
	}
	bigEndian, salt1, salt2, hdrS0, hdrS1, ok := parseSQLiteWALHeader(hdr[:], expectedPageSize)
	if !ok {
		_ = f.Close()
		invalidateWALIndexCache(cleanPath)
		return nil, nil
	}

	fileSize := st.Size()
	modNano := st.ModTime().UnixNano()
	frameSize := int64(24 + expectedPageSize)

	walIndexCacheMu.RLock()
	prev := walIndexCache[cleanPath]
	walIndexCacheMu.RUnlock()

	canReuse := prev != nil &&
		prev.pageSize == expectedPageSize &&
		prev.hdr == hdr &&
		fileSize >= prev.committedOffset
	if canReuse && prev.committedOffset > 32 {
		var checkHdr [24]byte
		rn, rerr := f.ReadAt(checkHdr[:], prev.committedOffset-frameSize)
		pureSQLiteReadBytes.Add(int64(rn))
		if rerr != nil || checkHdr != prev.lastCommittedFrameHdr {
			canReuse = false
		}
	}
	// If the WAL file was modified in place without growing past committedOffset, rescan cleanly.
	if canReuse && fileSize <= prev.committedOffset && modNano != prev.modNano {
		canReuse = false
	}

	if canReuse && fileSize == prev.fileSize && modNano == prev.modNano && prev.committedOffset == prev.scannedOffset {
		if len(prev.offsets) == 0 {
			_ = f.Close()
			return nil, prev
		}
		return f, prev
	}

	startOffset := int64(32)
	s0, s1 := hdrS0, hdrS1
	committedOffset := int64(32)
	committedS0, committedS1 := hdrS0, hdrS1
	var lastFrameHdr [24]byte
	if canReuse {
		startOffset = prev.committedOffset
		s0, s1 = prev.committedS0, prev.committedS1
		committedOffset = prev.committedOffset
		committedS0, committedS1 = prev.committedS0, prev.committedS1
		lastFrameHdr = prev.lastCommittedFrameHdr
	}

	var offsets map[uint32]int64
	scannedOffset := startOffset

	if startOffset+frameSize <= fileSize {
		br := walStreamReaderPool.Get().(*bufio.Reader)
		br.Reset(countingReader{r: io.NewSectionReader(f, startOffset, fileSize-startOffset)})
		defer func() {
			br.Reset(nil)
			walStreamReaderPool.Put(br)
		}()

		var pending map[uint32]int64
		frameBuf := make([]byte, frameSize)

		for offset := startOffset; offset+frameSize <= fileSize; offset += frameSize {
			if _, rerr := io.ReadFull(br, frameBuf); rerr != nil {
				break
			}
			fSalt1 := binary.BigEndian.Uint32(frameBuf[8:12])
			fSalt2 := binary.BigEndian.Uint32(frameBuf[12:16])
			if fSalt1 != salt1 || fSalt2 != salt2 {
				break
			}
			fCksum0 := binary.BigEndian.Uint32(frameBuf[16:20])
			fCksum1 := binary.BigEndian.Uint32(frameBuf[20:24])
			s0, s1 = walChecksum(frameBuf[0:8], bigEndian, s0, s1)
			s0, s1 = walChecksum(frameBuf[24:], bigEndian, s0, s1)
			if s0 != fCksum0 || s1 != fCksum1 {
				break
			}
			pageNum := binary.BigEndian.Uint32(frameBuf[0:4])
			dbSizeAfterCommit := binary.BigEndian.Uint32(frameBuf[4:8])
			if pending == nil {
				pending = make(map[uint32]int64, 8)
			}
			pending[pageNum] = offset
			if dbSizeAfterCommit > 0 {
				if offsets == nil {
					if canReuse && len(prev.offsets) > 0 {
						offsets = make(map[uint32]int64, len(prev.offsets)+len(pending))
						for k, v := range prev.offsets {
							offsets[k] = v
						}
					} else {
						offsets = make(map[uint32]int64, len(pending))
					}
				}
				for pNum, off := range pending {
					offsets[pNum] = off
				}
				clear(pending)
				committedOffset = offset + frameSize
				committedS0, committedS1 = s0, s1
				copy(lastFrameHdr[:], frameBuf[0:24])
			}
			scannedOffset = offset + frameSize
		}
	}

	if offsets == nil && canReuse {
		offsets = prev.offsets
	}

	next := &sqliteWALIndexSnapshot{
		pageSize:              expectedPageSize,
		hdr:                   hdr,
		bigEndian:             bigEndian,
		salt1:                 salt1,
		salt2:                 salt2,
		fileSize:              fileSize,
		modNano:               modNano,
		scannedOffset:         scannedOffset,
		committedOffset:       committedOffset,
		committedS0:           committedS0,
		committedS1:           committedS1,
		lastCommittedFrameHdr: lastFrameHdr,
		offsets:               offsets,
	}

	walIndexCacheMu.Lock()
	if cur, exists := walIndexCache[cleanPath]; !exists || cur == nil || cur.hdr != next.hdr ||
		next.committedOffset > cur.committedOffset ||
		(next.committedOffset == cur.committedOffset && next.fileSize >= cur.fileSize) {
		if !exists && len(walIndexCache) >= maxWALIndexCacheEntries {
			clear(walIndexCache)
		}
		walIndexCache[cleanPath] = next
	}
	walIndexCacheMu.Unlock()

	if len(next.offsets) == 0 {
		_ = f.Close()
		return nil, next
	}
	return f, next
}

// loadSQLiteWALPages reads committed frames from a SQLite WAL file without acquiring locks.
// Reads the WAL in a single contiguous buffer and slices committed pages directly from it
// to eliminate per-frame pread syscalls and per-frame page heap allocations.
func loadSQLiteWALPages(walPath string, expectedPageSize int) map[uint32][]byte {
	f, err := os.Open(walPath)
	if err != nil {
		return nil
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil || st.IsDir() || st.Size() < 32 {
		return nil
	}

	frameSize := int64(24 + expectedPageSize)
	if st.Size() <= maxContiguousWALRead {
		walBuf := make([]byte, st.Size())
		n, readErr := io.ReadFull(f, walBuf)
		if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
			return nil
		}
		walBuf = walBuf[:n]
		if len(walBuf) < 32 {
			return nil
		}
		return parseSQLiteWALBuffer(walBuf, expectedPageSize)
	}

	// Streaming path for larger WAL files (>4 MiB): sequential buffered read + page buffer reuse
	// keeps peak heap proportional to unique committed pages rather than raw WAL file size.
	br := bufio.NewReaderSize(f, walStreamReadBufSize)
	var hdr [32]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		return nil
	}
	bigEndian, salt1, salt2, s0, s1, ok := parseSQLiteWALHeader(hdr[:], expectedPageSize)
	if !ok {
		return nil
	}
	committed := make(map[uint32][]byte)
	pending := make(map[uint32][]byte)
	var freePages [][]byte
	frameBuf := make([]byte, frameSize)

	for offset := int64(32); offset+frameSize <= st.Size(); offset += frameSize {
		if _, err := io.ReadFull(br, frameBuf); err != nil {
			break
		}
		fSalt1 := binary.BigEndian.Uint32(frameBuf[8:12])
		fSalt2 := binary.BigEndian.Uint32(frameBuf[12:16])
		if fSalt1 != salt1 || fSalt2 != salt2 {
			break
		}
		fCksum0 := binary.BigEndian.Uint32(frameBuf[16:20])
		fCksum1 := binary.BigEndian.Uint32(frameBuf[20:24])
		s0, s1 = walChecksum(frameBuf[0:8], bigEndian, s0, s1)
		s0, s1 = walChecksum(frameBuf[24:], bigEndian, s0, s1)
		if s0 != fCksum0 || s1 != fCksum1 {
			break
		}
		pageNum := binary.BigEndian.Uint32(frameBuf[0:4])
		dbSizeAfterCommit := binary.BigEndian.Uint32(frameBuf[4:8])
		pageCopy, exists := pending[pageNum]
		if !exists {
			if n := len(freePages); n > 0 {
				pageCopy = freePages[n-1]
				freePages[n-1] = nil
				freePages = freePages[:n-1]
			} else {
				pageCopy = make([]byte, expectedPageSize)
			}
			pending[pageNum] = pageCopy
		}
		copy(pageCopy, frameBuf[24:])
		if dbSizeAfterCommit > 0 {
			for pNum, pBytes := range pending {
				if prev, hadPrev := committed[pNum]; hadPrev {
					freePages = append(freePages, prev)
				}
				committed[pNum] = pBytes
			}
			clear(pending)
		}
	}
	if len(committed) == 0 {
		return nil
	}
	return committed
}

func parseSQLiteWALHeader(hdr []byte, expectedPageSize int) (bigEndian bool, salt1, salt2, s0, s1 uint32, ok bool) {
	if len(hdr) < 32 {
		return false, 0, 0, 0, 0, false
	}
	magic := binary.BigEndian.Uint32(hdr[0:4])
	switch magic {
	case walMagicLE:
		bigEndian = false
	case walMagicBE:
		bigEndian = true
	default:
		return false, 0, 0, 0, 0, false
	}
	walPageSize := int(binary.BigEndian.Uint32(hdr[8:12]))
	if walPageSize != expectedPageSize {
		return false, 0, 0, 0, 0, false
	}
	salt1 = binary.BigEndian.Uint32(hdr[16:20])
	salt2 = binary.BigEndian.Uint32(hdr[20:24])
	wantS0 := binary.BigEndian.Uint32(hdr[24:28])
	wantS1 := binary.BigEndian.Uint32(hdr[28:32])
	s0, s1 = walChecksum(hdr[:24], bigEndian, 0, 0)
	if s0 != wantS0 || s1 != wantS1 {
		return false, 0, 0, 0, 0, false
	}
	return bigEndian, salt1, salt2, s0, s1, true
}

func parseSQLiteWALBuffer(walBuf []byte, expectedPageSize int) map[uint32][]byte {
	bigEndian, salt1, salt2, s0, s1, ok := parseSQLiteWALHeader(walBuf[:32], expectedPageSize)
	if !ok {
		return nil
	}
	frameSize := 24 + expectedPageSize
	estFrames := (len(walBuf) - 32) / frameSize
	if estFrames <= 0 {
		return nil
	}
	committed := make(map[uint32][]byte, min(estFrames, 256))
	pending := make(map[uint32][]byte)

	for offset := 32; offset+frameSize <= len(walBuf); offset += frameSize {
		frame := walBuf[offset : offset+frameSize]
		fSalt1 := binary.BigEndian.Uint32(frame[8:12])
		fSalt2 := binary.BigEndian.Uint32(frame[12:16])
		if fSalt1 != salt1 || fSalt2 != salt2 {
			break
		}
		fCksum0 := binary.BigEndian.Uint32(frame[16:20])
		fCksum1 := binary.BigEndian.Uint32(frame[20:24])
		s0, s1 = walChecksum(frame[0:8], bigEndian, s0, s1)
		s0, s1 = walChecksum(frame[24:], bigEndian, s0, s1)
		if s0 != fCksum0 || s1 != fCksum1 {
			break
		}

		pageNum := binary.BigEndian.Uint32(frame[0:4])
		dbSizeAfterCommit := binary.BigEndian.Uint32(frame[4:8])
		// Slice directly into the contiguous WAL buffer (zero per-frame allocations).
		pending[pageNum] = frame[24:frameSize:frameSize]

		if dbSizeAfterCommit > 0 {
			for pNum, pBytes := range pending {
				committed[pNum] = pBytes
			}
			clear(pending)
		}
	}
	if len(committed) == 0 {
		return nil
	}
	return committed
}

// readSQLiteVarint decodes a big-endian SQLite 1..9 byte varint.
func readSQLiteVarint(b []byte, pos int) (uint64, int, bool) {
	if pos < 0 || pos >= len(b) {
		return 0, pos, false
	}
	var v uint64
	for i := 0; i < 8; i++ {
		if pos >= len(b) {
			return 0, pos, false
		}
		byt := b[pos]
		pos++
		v = (v << 7) | uint64(byt&0x7f)
		if byt&0x80 == 0 {
			return v, pos, true
		}
	}
	if pos >= len(b) {
		return 0, pos, false
	}
	v = (v << 8) | uint64(b[pos])
	pos++
	return v, pos, true
}

func (db *pureSQLiteDB) readCellPayload(page []byte, pos int, payloadLen uint64) ([]byte, error) {
	if payloadLen > maxSQLitePayload {
		return nil, fmt.Errorf("sqlite payload too large: %d", payloadLen)
	}
	pLen := int(payloadLen)
	u := db.usableSize
	x := u - 35
	m := ((u - 12) * 32 / 255) - 23

	var inlineLen int
	var hasOverflow bool
	if pLen <= x {
		inlineLen = pLen
	} else {
		k := m + ((pLen - m) % (u - 4))
		if k <= x {
			inlineLen = k
		} else {
			inlineLen = m
		}
		hasOverflow = true
	}

	if pos < 0 || pos+inlineLen > len(page) {
		return nil, errors.New("inline payload out of page bounds")
	}

	if !hasOverflow {
		return page[pos : pos+inlineLen : pos+inlineLen], nil
	}

	if pos+inlineLen+4 > len(page) {
		return nil, errors.New("overflow pointer out of page bounds")
	}
	out := make([]byte, 0, pLen)
	out = append(out, page[pos:pos+inlineLen]...)
	nextPage := binary.BigEndian.Uint32(page[pos+inlineLen : pos+inlineLen+4])

	remaining := pLen - inlineLen
	chunkCap := u - 4
	visited := make(map[uint32]bool)
	for hops := 0; remaining > 0 && nextPage != 0; hops++ {
		if hops >= maxOverflowHops || visited[nextPage] {
			return nil, errors.New("overflow page cycle or hop limit exceeded")
		}
		visited[nextPage] = true
		ovPage, err := db.readPage(nextPage)
		if err != nil {
			return nil, err
		}
		if len(ovPage) < 4+chunkCap {
			return nil, errors.New("overflow page truncated")
		}
		nextPage = binary.BigEndian.Uint32(ovPage[0:4])
		take := chunkCap
		if take > remaining {
			take = remaining
		}
		out = append(out, ovPage[4:4+take]...)
		remaining -= take
	}
	if remaining != 0 {
		return nil, errors.New("incomplete overflow payload chain")
	}
	return out, nil
}

func sqliteSerialTypeSize(st uint64) (int, bool) {
	switch st {
	case 0, 8, 9:
		return 0, true
	case 1:
		return 1, true
	case 2:
		return 2, true
	case 3:
		return 3, true
	case 4:
		return 4, true
	case 5:
		return 6, true
	case 6, 7:
		return 8, true
	case 10, 11:
		return 0, false
	default:
		nU64 := (st - 12) / 2
		if nU64 > math.MaxInt {
			return 0, false
		}
		return int(nU64), true
	}
}

func decodeSQLiteRecord(payload []byte) ([]any, error) {
	return decodeSQLiteRecordProjected(payload, nil)
}

func decodeSQLiteRecordProjected(payload []byte, needed []bool) ([]any, error) {
	return decodeSQLiteRecordProjectedOpts(payload, needed, true)
}

// decodeSQLiteRecordProjectedOpts decodes a SQLite record, skipping allocations/copies for any column
// where needed != nil && (i >= len(needed) || !needed[i]), and stopping early once all needed
// columns have been extracted. When cloneBlobs is false, BLOB columns slice directly into payload
// for zero-copy transient parsing (callers must not retain the slice beyond the row callback).
func decodeSQLiteRecordProjectedOpts(payload []byte, needed []bool, cloneBlobs bool) ([]any, error) {
	hdrSizeU64, pos, ok := readSQLiteVarint(payload, 0)
	if !ok || hdrSizeU64 > uint64(len(payload)) || hdrSizeU64 < uint64(pos) {
		return nil, errors.New("invalid sqlite record header size")
	}
	hdrEnd := int(hdrSizeU64)
	var serialBuf [16]uint64
	serialTypes := serialBuf[:0]
	for pos < hdrEnd {
		st, next, ok := readSQLiteVarint(payload, pos)
		if !ok || next > hdrEnd {
			return nil, errors.New("invalid sqlite serial type")
		}
		serialTypes = append(serialTypes, st)
		pos = next
	}

	limit := len(serialTypes)
	if needed != nil && len(needed) < limit {
		limit = len(needed)
	}
	vals := make([]any, limit)
	valPos := hdrEnd
	for i := 0; i < limit; i++ {
		st := serialTypes[i]
		if needed != nil && !needed[i] {
			n, valid := sqliteSerialTypeSize(st)
			if !valid || n < 0 || n > len(payload)-valPos {
				return nil, fmt.Errorf("invalid/truncated skipped serial type %d", st)
			}
			valPos += n
			continue
		}
		switch st {
		case 0:
			vals[i] = nil
		case 1:
			if valPos+1 > len(payload) {
				return nil, errors.New("truncated int8")
			}
			vals[i] = int64(int8(payload[valPos]))
			valPos++
		case 2:
			if valPos+2 > len(payload) {
				return nil, errors.New("truncated int16")
			}
			vals[i] = int64(int16(binary.BigEndian.Uint16(payload[valPos : valPos+2])))
			valPos += 2
		case 3:
			if valPos+3 > len(payload) {
				return nil, errors.New("truncated int24")
			}
			v := int32(payload[valPos])<<16 | int32(payload[valPos+1])<<8 | int32(payload[valPos+2])
			if payload[valPos]&0x80 != 0 {
				v |= ^0xffffff
			}
			vals[i] = int64(v)
			valPos += 3
		case 4:
			if valPos+4 > len(payload) {
				return nil, errors.New("truncated int32")
			}
			vals[i] = int64(int32(binary.BigEndian.Uint32(payload[valPos : valPos+4])))
			valPos += 4
		case 5:
			if valPos+6 > len(payload) {
				return nil, errors.New("truncated int48")
			}
			var u uint64
			for j := 0; j < 6; j++ {
				u = (u << 8) | uint64(payload[valPos+j])
			}
			if payload[valPos]&0x80 != 0 {
				u |= ^uint64(0xffffffffffff)
			}
			vals[i] = int64(u)
			valPos += 6
		case 6:
			if valPos+8 > len(payload) {
				return nil, errors.New("truncated int64")
			}
			vals[i] = int64(binary.BigEndian.Uint64(payload[valPos : valPos+8]))
			valPos += 8
		case 7:
			if valPos+8 > len(payload) {
				return nil, errors.New("truncated float64")
			}
			vals[i] = math.Float64frombits(binary.BigEndian.Uint64(payload[valPos : valPos+8]))
			valPos += 8
		case 8:
			vals[i] = int64(0)
		case 9:
			vals[i] = int64(1)
		case 10, 11:
			return nil, fmt.Errorf("reserved serial type %d", st)
		default:
			if st >= 12 {
				nU64 := (st - 12) / 2
				if nU64 > uint64(len(payload)-valPos) {
					return nil, errors.New("truncated blob/text column")
				}
				n := int(nU64)
				if st%2 == 0 {
					if cloneBlobs {
						b := make([]byte, n)
						copy(b, payload[valPos:valPos+n])
						vals[i] = b
					} else {
						vals[i] = payload[valPos : valPos+n : valPos+n]
					}
				} else {
					vals[i] = string(payload[valPos : valPos+n])
				}
				valPos += n
			}
		}
	}
	return vals, nil
}

type sqliteInlineIntFilter struct {
	colIdx int
	want   int64
	active bool
}

// matchSQLiteInlineIntCol checks whether an integer column in an inline leaf-cell payload
// equals want without reading overflow pages or allocating a payload copy.
// Returns (matched, decided); any non-integer/NULL/truncated case returns (false, false)
// so callers fall back to full decoding.
func matchSQLiteInlineIntCol(inline []byte, colIdx int, want int64) (matched bool, decided bool) {
	if colIdx < 0 {
		return false, false
	}
	hdrSizeU64, pos, ok := readSQLiteVarint(inline, 0)
	if !ok || hdrSizeU64 < uint64(pos) || hdrSizeU64 > uint64(len(inline)) {
		return false, false
	}
	hdrEnd := int(hdrSizeU64)
	valPos := hdrEnd
	for i := 0; i < colIdx; i++ {
		if pos >= hdrEnd {
			return false, false
		}
		st, next, ok := readSQLiteVarint(inline, pos)
		if !ok || next > hdrEnd {
			return false, false
		}
		n, valid := sqliteSerialTypeSize(st)
		if !valid || n < 0 || n > len(inline)-valPos {
			return false, false
		}
		valPos += n
		pos = next
	}
	if pos >= hdrEnd {
		return false, false
	}
	st, next, ok := readSQLiteVarint(inline, pos)
	if !ok || next > hdrEnd {
		return false, false
	}
	switch st {
	case 8:
		return want == 0, true
	case 9:
		return want == 1, true
	case 1:
		if valPos+1 > len(inline) {
			return false, false
		}
		return int64(int8(inline[valPos])) == want, true
	case 2:
		if valPos+2 > len(inline) {
			return false, false
		}
		return int64(int16(binary.BigEndian.Uint16(inline[valPos:valPos+2]))) == want, true
	case 3:
		if valPos+3 > len(inline) {
			return false, false
		}
		v := int32(inline[valPos])<<16 | int32(inline[valPos+1])<<8 | int32(inline[valPos+2])
		if inline[valPos]&0x80 != 0 {
			v |= ^0xffffff
		}
		return int64(v) == want, true
	case 4:
		if valPos+4 > len(inline) {
			return false, false
		}
		return int64(int32(binary.BigEndian.Uint32(inline[valPos:valPos+4]))) == want, true
	case 5:
		if valPos+6 > len(inline) {
			return false, false
		}
		var u uint64
		for j := 0; j < 6; j++ {
			u = (u << 8) | uint64(inline[valPos+j])
		}
		if inline[valPos]&0x80 != 0 {
			u |= ^uint64(0xffffffffffff)
		}
		return int64(u) == want, true
	case 6:
		if valPos+8 > len(inline) {
			return false, false
		}
		return int64(binary.BigEndian.Uint64(inline[valPos:valPos+8])) == want, true
	default:
		return false, false
	}
}

func (db *pureSQLiteDB) walkTableBTree(pageNum uint32, visited map[uint32]bool, onRow func(sqliteRow) error) error {
	return db.walkTableBTreeProjected(pageNum, visited, nil, onRow)
}

func (db *pureSQLiteDB) walkTableBTreeProjected(pageNum uint32, visited map[uint32]bool, neededCols []bool, onRow func(sqliteRow) error) error {
	return db.walkTableBTreeProjectedDepth(pageNum, visited, neededCols, sqliteInlineIntFilter{}, true, 0, onRow)
}

func (db *pureSQLiteDB) walkTableBTreeProjectedNoCopyBlobs(pageNum uint32, visited map[uint32]bool, neededCols []bool, onRow func(sqliteRow) error) error {
	return db.walkTableBTreeProjectedDepth(pageNum, visited, neededCols, sqliteInlineIntFilter{}, false, 0, onRow)
}

func (db *pureSQLiteDB) walkTableBTreeProjectedFiltered(pageNum uint32, visited map[uint32]bool, neededCols []bool, filter sqliteInlineIntFilter, onRow func(sqliteRow) error) error {
	return db.walkTableBTreeProjectedDepth(pageNum, visited, neededCols, filter, true, 0, onRow)
}

func (db *pureSQLiteDB) walkTableBTreeProjectedDepth(pageNum uint32, visited map[uint32]bool, neededCols []bool, filter sqliteInlineIntFilter, cloneBlobs bool, depth int, onRow func(sqliteRow) error) error {
	if depth > maxSQLiteBTreeDepth {
		return errors.New("sqlite btree depth limit exceeded")
	}
	if visited[pageNum] {
		return errors.New("sqlite btree cycle detected")
	}
	visited[pageNum] = true

	page, err := db.readPage(pageNum)
	if err != nil {
		return err
	}

	hdrOff := 0
	if pageNum == 1 {
		hdrOff = 100
	}
	if hdrOff+8 > len(page) {
		return errors.New("page header out of bounds")
	}

	pageType := page[hdrOff]
	cellCount := int(binary.BigEndian.Uint16(page[hdrOff+3 : hdrOff+5]))

	switch pageType {
	case 0x05: // Table B-Tree Interior Page
		if hdrOff+12+cellCount*2 > len(page) {
			return errors.New("interior page cell array out of bounds")
		}
		rightMost := binary.BigEndian.Uint32(page[hdrOff+8 : hdrOff+12])
		ptrBase := hdrOff + 12
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			if cellOff+4 > len(page) {
				return errors.New("interior cell out of bounds")
			}
			leftChild := binary.BigEndian.Uint32(page[cellOff : cellOff+4])
			if err := db.walkTableBTreeProjectedDepth(leftChild, visited, neededCols, filter, cloneBlobs, depth+1, onRow); err != nil {
				return err
			}
		}
		return db.walkTableBTreeProjectedDepth(rightMost, visited, neededCols, filter, cloneBlobs, depth+1, onRow)

	case 0x0d: // Table B-Tree Leaf Page
		if hdrOff+8+cellCount*2 > len(page) {
			return errors.New("leaf page cell array out of bounds")
		}
		ptrBase := hdrOff + 8
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			payloadLen, p1, ok := readSQLiteVarint(page, cellOff)
			if !ok {
				return errors.New("invalid leaf cell payload length")
			}
			rowIDU64, p2, ok := readSQLiteVarint(page, p1)
			if !ok {
				return errors.New("invalid leaf cell rowid")
			}
			if filter.active && payloadLen <= maxSQLitePayload {
				inl := db.inlinePayloadLen(payloadLen)
				if p2 >= 0 && p2+inl <= len(page) {
					if matched, decided := matchSQLiteInlineIntCol(page[p2:p2+inl], filter.colIdx, filter.want); decided && !matched {
						continue
					}
				}
			}
			payload, err := db.readCellPayload(page, p2, payloadLen)
			if err != nil {
				return err
			}
			vals, err := decodeSQLiteRecordProjectedOpts(payload, neededCols, cloneBlobs)
			if err != nil {
				return err
			}
			if err := onRow(sqliteRow{RowID: int64(rowIDU64), Values: vals}); err != nil {
				return err
			}
		}
		return nil

	default:
		return fmt.Errorf("unexpected table btree page type 0x%02x on page %d", pageType, pageNum)
	}
}

func makeNeededColsMask(indices ...int) []bool {
	maxIdx := -1
	for _, idx := range indices {
		if idx > maxIdx {
			maxIdx = idx
		}
	}
	if maxIdx < 0 {
		return nil
	}
	mask := make([]bool, maxIdx+1)
	for _, idx := range indices {
		if idx >= 0 {
			mask[idx] = true
		}
	}
	return mask
}

// matchSQLiteInlineFirstCol checks whether column 0 of an inline leaf-cell payload matches targetKey
// without following overflow pages or allocating a payload copy. Returns (matched, decided).
func matchSQLiteInlineFirstCol(inline []byte, targetKey string) (matched bool, decided bool) {
	hdrSizeU64, pos, ok := readSQLiteVarint(inline, 0)
	if !ok || hdrSizeU64 < uint64(pos) || hdrSizeU64 > uint64(len(inline)) {
		return false, false
	}
	st0, next, ok := readSQLiteVarint(inline, pos)
	if !ok || uint64(next) > hdrSizeU64 {
		return false, false
	}
	if st0 < 12 {
		// Column 0 is NULL/int/float -> cannot equal non-empty string key.
		return false, true
	}
	hdrEnd := int(hdrSizeU64)
	keyLenU64 := (st0 - 12) / 2
	if keyLenU64 > uint64(len(inline)-hdrEnd) {
		return false, false
	}
	keyLen := int(keyLenU64)
	if keyLen != len(targetKey) {
		return false, true
	}
	return string(inline[hdrEnd:hdrEnd+keyLen]) == targetKey, true
}

func (db *pureSQLiteDB) inlinePayloadLen(payloadLen uint64) int {
	pLen := int(payloadLen)
	u := db.usableSize
	x := u - 35
	if pLen <= x {
		return pLen
	}
	m := ((u - 12) * 32 / 255) - 23
	k := m + ((pLen - m) % (u - 4))
	if k <= x {
		return k
	}
	return m
}

func (db *pureSQLiteDB) lookupItemTableKeyBTree(pageNum uint32, visited map[uint32]bool, keyCol, valCol int, needed []bool, targetKey string) ([]byte, bool, error) {
	return db.lookupItemTableKeyBTreeDepth(pageNum, visited, keyCol, valCol, needed, targetKey, 0)
}

func (db *pureSQLiteDB) lookupItemTableKeyBTreeDepth(pageNum uint32, visited map[uint32]bool, keyCol, valCol int, needed []bool, targetKey string, depth int) ([]byte, bool, error) {
	if depth > maxSQLiteBTreeDepth {
		return nil, false, errors.New("sqlite btree depth limit exceeded")
	}
	if visited[pageNum] {
		return nil, false, errors.New("sqlite btree cycle detected")
	}
	visited[pageNum] = true

	page, err := db.readPage(pageNum)
	if err != nil {
		return nil, false, err
	}

	hdrOff := 0
	if pageNum == 1 {
		hdrOff = 100
	}
	if hdrOff+8 > len(page) {
		return nil, false, errors.New("page header out of bounds")
	}

	pageType := page[hdrOff]
	cellCount := int(binary.BigEndian.Uint16(page[hdrOff+3 : hdrOff+5]))

	switch pageType {
	case 0x05:
		if hdrOff+12+cellCount*2 > len(page) {
			return nil, false, errors.New("interior page cell array out of bounds")
		}
		rightMost := binary.BigEndian.Uint32(page[hdrOff+8 : hdrOff+12])
		ptrBase := hdrOff + 12
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			if cellOff+4 > len(page) {
				return nil, false, errors.New("interior cell out of bounds")
			}
			leftChild := binary.BigEndian.Uint32(page[cellOff : cellOff+4])
			val, found, err := db.lookupItemTableKeyBTreeDepth(leftChild, visited, keyCol, valCol, needed, targetKey, depth+1)
			if err != nil || found {
				return val, found, err
			}
		}
		return db.lookupItemTableKeyBTreeDepth(rightMost, visited, keyCol, valCol, needed, targetKey, depth+1)

	case 0x0d:
		if hdrOff+8+cellCount*2 > len(page) {
			return nil, false, errors.New("leaf page cell array out of bounds")
		}
		ptrBase := hdrOff + 8
		for i := 0; i < cellCount; i++ {
			cellOff := int(binary.BigEndian.Uint16(page[ptrBase+i*2 : ptrBase+i*2+2]))
			payloadLen, p1, ok := readSQLiteVarint(page, cellOff)
			if !ok {
				return nil, false, errors.New("invalid leaf cell payload length")
			}
			_, p2, ok := readSQLiteVarint(page, p1)
			if !ok {
				return nil, false, errors.New("invalid leaf cell rowid")
			}
			// Fast path: when key is column 0, reject non-matching rows straight from inline page
			// bytes with zero overflow page reads and zero payload allocations.
			if keyCol == 0 && payloadLen <= maxSQLitePayload {
				inl := db.inlinePayloadLen(payloadLen)
				if p2 >= 0 && p2+inl <= len(page) {
					if matched, decided := matchSQLiteInlineFirstCol(page[p2:p2+inl], targetKey); decided && !matched {
						continue
					}
				}
			}
			payload, err := db.readCellPayload(page, p2, payloadLen)
			if err != nil {
				return nil, false, err
			}
			vals, err := decodeSQLiteRecordProjected(payload, needed)
			if err != nil {
				return nil, false, err
			}
			if keyCol >= len(vals) || valCol >= len(vals) {
				continue
			}
			if sqliteValToString(vals[keyCol]) != targetKey {
				continue
			}
			switch v := vals[valCol].(type) {
			case []byte:
				return bytes.Clone(v), true, nil
			case string:
				return []byte(v), true, nil
			default:
				return nil, true, nil
			}
		}
		return nil, false, nil

	default:
		return nil, false, fmt.Errorf("unexpected table btree page type 0x%02x on page %d", pageType, pageNum)
	}
}

func isWithoutRowIDSQL(createSQL string) bool {
	// Inspect only the table-options tail after the final ')' of the column list so
	// column names/defaults inside '(...)' cannot false-positive, while valid no-space
	// SQLite DDL like `CREATE TABLE t(k TEXT PRIMARY KEY)WITHOUT ROWID` or `STRICT,WITHOUT ROWID` matches.
	closeIdx := strings.LastIndexByte(createSQL, ')')
	if closeIdx < 0 || closeIdx+1 >= len(createSQL) {
		return false
	}
	tail := strings.ToUpper(createSQL[closeIdx+1:])
	tokens := strings.FieldsFunc(tail, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ',' || r == ';'
	})
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i] == "WITHOUT" && tokens[i+1] == "ROWID" {
			return true
		}
	}
	return false
}

// withPureSQLiteDB opens dbPath, executes fn, verifies the companion WAL header did not
// reset mid-walk, and retries once cleanly if a concurrent WAL checkpoint/reset invalidated
// an in-flight WAL frame read.
func withPureSQLiteDB(dbPath string, fn func(*pureSQLiteDB) error) error {
	for attempt := 0; attempt < 2; attempt++ {
		db, err := openPureSQLiteDB(dbPath)
		if err != nil {
			return err
		}
		runErr := fn(db)
		walOK := runErr == nil && db.verifyWALHeaderUnchanged()
		db.Close()
		if runErr == nil && walOK {
			return nil
		}
		if errors.Is(runErr, errSQLiteWALStale) || (runErr == nil && !walOK) {
			invalidateWALIndexCache(dbPath + "-wal")
			continue
		}
		return runErr
	}
	return errSQLiteWALStale
}

// readItemTableValuePureGo reads SELECT value FROM ItemTable WHERE key = targetKey in pure Go
// using inline key filtering and column projection (avoiding sqlite3/python subprocess spawns).
func readItemTableValuePureGo(dbPath, targetKey string) ([]byte, bool, error) {
	var (
		val   []byte
		found bool
	)
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		rootPage, createSQL, tblFound, err := db.findTableSchema("ItemTable")
		if err != nil {
			return err
		}
		if !tblFound {
			return errors.New("ItemTable not found")
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID ItemTable requires CLI fallback")
		}
		keyCol := parseSQLiteTableColumnIndex(createSQL, "key")
		valCol := parseSQLiteTableColumnIndex(createSQL, "value")
		if keyCol < 0 || valCol < 0 {
			return errors.New("ItemTable missing key/value columns")
		}
		needed := makeNeededColsMask(keyCol, valCol)
		visited := make(map[uint32]bool)
		v, ok, lerr := db.lookupItemTableKeyBTree(rootPage, visited, keyCol, valCol, needed, targetKey)
		if lerr != nil {
			return lerr
		}
		val, found = v, ok
		return nil
	})
	if err != nil {
		return nil, false, err
	}
	return val, found, nil
}

// readAccountSummariesPureGo reads Antigravity rows from Cockpit Tools' antigravity_accounts.sqlite
// (`SELECT account_id, email, COALESCE(name,”) FROM summaries WHERE source=0 ORDER BY position`)
// directly via pure Go B-tree + WAL decoding with column projection.
func readAccountSummariesPureGo(dbPath string) ([]indexedAccount, error) {
	var accounts []indexedAccount
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		rootPage, createSQL, found, err := db.findTableSchema("summaries")
		if err != nil {
			return err
		}
		if !found {
			return errors.New("summaries table not found")
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID summaries table requires CLI fallback")
		}

		colSource := parseSQLiteTableColumnIndex(createSQL, "source")
		colPos := parseSQLiteTableColumnIndex(createSQL, "position")
		colID := parseSQLiteTableColumnIndex(createSQL, "account_id")
		colEmail := parseSQLiteTableColumnIndex(createSQL, "email")
		colName := parseSQLiteTableColumnIndex(createSQL, "name")
		if colSource < 0 || colPos < 0 || colID < 0 || colEmail < 0 {
			return errors.New("summaries table missing required columns")
		}

		needed := makeNeededColsMask(colSource, colPos, colID, colEmail, colName)
		type orderedAccount struct {
			pos   int64
			rowID int64
			acc   indexedAccount
		}
		var rows []orderedAccount
		visited := make(map[uint32]bool)
		err = db.walkTableBTreeProjectedFiltered(rootPage, visited, needed, sqliteInlineIntFilter{
			colIdx: colSource,
			want:   antigravitySummarySource,
			active: true,
		}, func(row sqliteRow) error {
			if colSource >= len(row.Values) || colPos >= len(row.Values) || colID >= len(row.Values) || colEmail >= len(row.Values) {
				return nil
			}
			src, ok := row.Values[colSource].(int64)
			if !ok || src != antigravitySummarySource {
				return nil
			}
			id := strings.TrimSpace(sqliteValToString(row.Values[colID]))
			if id == "" {
				return nil
			}
			var pos int64
			if p, ok := row.Values[colPos].(int64); ok {
				pos = p
			}
			name := ""
			if colName >= 0 && colName < len(row.Values) {
				name = strings.TrimSpace(sqliteValToString(row.Values[colName]))
			}
			rows = append(rows, orderedAccount{
				pos:   pos,
				rowID: row.RowID,
				acc: indexedAccount{
					ID:    id,
					Email: strings.TrimSpace(sqliteValToString(row.Values[colEmail])),
					Name:  name,
				},
			})
			return nil
		})
		if err != nil {
			return err
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].pos != rows[j].pos {
				return rows[i].pos < rows[j].pos
			}
			return rows[i].rowID < rows[j].rowID
		})
		out := make([]indexedAccount, len(rows))
		for i, r := range rows {
			out[i] = r.acc
		}
		accounts = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return accounts, nil
}

// readAccountIndexStatePureGo reads `SELECT state FROM account_index_state WHERE singleton = 1 LIMIT 1`
// in pure Go without spawning sqlite3/python3.
func readAccountIndexStatePureGo(dbPath string) (string, error) {
	var stateStr string
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		rootPage, createSQL, found, err := db.findTableSchema("account_index_state")
		if err != nil {
			return err
		}
		if !found {
			return errors.New("account_index_state table not found")
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID account_index_state requires CLI fallback")
		}

		colSingleton := parseSQLiteTableColumnIndex(createSQL, "singleton")
		colState := parseSQLiteTableColumnIndex(createSQL, "state")
		if colSingleton < 0 || colState < 0 {
			return errors.New("account_index_state missing required columns")
		}
		needed := makeNeededColsMask(colSingleton, colState)
		var out string
		visited := make(map[uint32]bool)
		err = db.walkTableBTreeProjected(rootPage, visited, needed, func(row sqliteRow) error {
			if colSingleton >= len(row.Values) || colState >= len(row.Values) {
				return nil
			}
			var singleton int64
			if v, ok := row.Values[colSingleton].(int64); ok {
				singleton = v
			} else if row.Values[colSingleton] == nil {
				// INTEGER PRIMARY KEY is aliased to RowID and encoded as NULL in the record body.
				singleton = row.RowID
			} else {
				return nil
			}
			if singleton != 1 {
				return nil
			}
			out = sqliteValToString(row.Values[colState])
			return errSQLiteStopWalk
		})
		if err != nil && !errors.Is(err, errSQLiteStopWalk) {
			return err
		}
		stateStr = out
		return nil
	})
	if err != nil {
		return "", err
	}
	return stateStr, nil
}

func (db *pureSQLiteDB) findTableSchema(tableName string) (rootPage uint32, createSQL string, found bool, err error) {
	visited := make(map[uint32]bool)
	err = db.walkTableBTree(1, visited, func(row sqliteRow) error {
		if len(row.Values) < 5 {
			return nil
		}
		objType, _ := row.Values[0].(string)
		name, _ := row.Values[1].(string)
		if objType != "table" || !strings.EqualFold(name, tableName) {
			return nil
		}
		if rp, ok := row.Values[3].(int64); ok && rp > 0 {
			rootPage = uint32(rp)
			createSQL, _ = row.Values[4].(string)
			found = true
		}
		return nil
	})
	return rootPage, createSQL, found, err
}

// parseSQLiteTableColumnIndex resolves a 0-based column index from a CREATE TABLE statement.
func parseSQLiteTableColumnIndex(createSQL, targetCol string) int {
	openIdx := strings.IndexByte(createSQL, '(')
	closeIdx := strings.LastIndexByte(createSQL, ')')
	if openIdx < 0 || closeIdx <= openIdx {
		return -1
	}
	body := createSQL[openIdx+1 : closeIdx]

	var cols []string
	depth := 0
	inQuote := byte(0)
	start := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		if inQuote != 0 {
			if c == inQuote {
				inQuote = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inQuote = c
		case '[':
			inQuote = ']'
		case '(':
			depth++
		case ')':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				cols = append(cols, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	if tail := strings.TrimSpace(body[start:]); tail != "" {
		cols = append(cols, tail)
	}

	colIdx := 0
	for _, def := range cols {
		if def == "" {
			continue
		}
		fields := strings.Fields(strings.ToUpper(def))
		if len(fields) == 0 {
			continue
		}
		switch fields[0] {
		case "PRIMARY", "FOREIGN", "UNIQUE", "CHECK", "CONSTRAINT":
			continue
		}
		name := extractFirstSQLIdentifier(def)
		if strings.EqualFold(name, targetCol) {
			return colIdx
		}
		colIdx++
	}
	return -1
}

func extractFirstSQLIdentifier(def string) string {
	s := strings.TrimSpace(def)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '`', '"', '\'':
		q := s[0]
		if end := strings.IndexByte(s[1:], q); end >= 0 {
			return s[1 : 1+end]
		}
	case '[':
		if end := strings.IndexByte(s[1:], ']'); end >= 0 {
			return s[1 : 1+end]
		}
	}
	end := strings.IndexAny(s, " \t\r\n(")
	if end >= 0 {
		return s[:end]
	}
	return s
}

// readGenMetadataBlobsPureGo reads SELECT data FROM gen_metadata ORDER BY idx without sqlite3/python.
func readGenMetadataBlobsPureGo(dbPath string) ([][]byte, error) {
	var blobs [][]byte
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		rootPage, createSQL, found, err := db.findTableSchema("gen_metadata")
		if err != nil {
			return err
		}
		if !found {
			blobs = nil
			return nil
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID gen_metadata table unsupported by pure-Go reader")
		}

		dataColIdx := parseSQLiteTableColumnIndex(createSQL, "data")
		if dataColIdx < 0 {
			dataColIdx = 1 // fallback to canonical (idx, data, size) layout
		}

		var out [][]byte
		visited := make(map[uint32]bool)
		err = db.walkTableBTreeProjectedNoCopyBlobs(rootPage, visited, makeNeededColsMask(dataColIdx), func(row sqliteRow) error {
			if dataColIdx >= len(row.Values) {
				return nil
			}
			switch v := row.Values[dataColIdx].(type) {
			case []byte:
				if len(v) > 0 {
					out = append(out, bytes.Clone(v))
				}
			case string:
				if len(v) > 0 {
					out = append(out, []byte(v))
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		blobs = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return blobs, nil
}

// readSummaryParentsPureGo reads child->parent conversation links from conversation_summaries.db without sqlite3/python.
func readSummaryParentsPureGo(dbPath string) (map[string]string, error) {
	var result map[string]string
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		out := make(map[string]string)
		var firstErr error
		readPairs := func(table, cidCol, pidCol string) error {
			rootPage, createSQL, found, sErr := db.findTableSchema(table)
			if sErr != nil {
				if errors.Is(sErr, errSQLiteWALStale) {
					return sErr
				}
				if firstErr == nil {
					firstErr = sErr
				}
				return nil
			}
			if !found {
				return nil
			}
			if isWithoutRowIDSQL(createSQL) {
				if firstErr == nil {
					firstErr = fmt.Errorf("WITHOUT ROWID %s table unsupported by pure-Go reader", table)
				}
				return nil
			}
			cIdx := parseSQLiteTableColumnIndex(createSQL, cidCol)
			pIdx := parseSQLiteTableColumnIndex(createSQL, pidCol)
			if cIdx < 0 || pIdx < 0 {
				return nil
			}
			visited := make(map[uint32]bool)
			if wErr := db.walkTableBTreeProjectedNoCopyBlobs(rootPage, visited, makeNeededColsMask(cIdx, pIdx), func(row sqliteRow) error {
				if cIdx >= len(row.Values) || pIdx >= len(row.Values) {
					return nil
				}
				cid, _ := row.Values[cIdx].(string)
				pid, _ := row.Values[pIdx].(string)
				cid = strings.TrimSpace(cid)
				pid = strings.TrimSpace(pid)
				if !isSafeConvID(cid) || !isSafeConvID(pid) || cid == pid {
					return nil
				}
				if _, exists := out[cid]; !exists {
					out[cid] = pid
				}
				return nil
			}); wErr != nil {
				if errors.Is(wErr, errSQLiteWALStale) {
					return wErr
				}
				if firstErr == nil {
					firstErr = wErr
				}
			}
			return nil
		}

		// Preserve COALESCE(conversation_parents, conversation_summaries) precedence.
		if err := readPairs("conversation_parents", "conversation_id", "parent_id"); err != nil {
			return err
		}
		if err := readPairs("conversation_summaries", "conversation_id", "parent_conversation_id"); err != nil {
			return err
		}
		if len(out) == 0 && firstErr != nil {
			return firstErr
		}
		result = out
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// PureConversationSummaryRow holds a single row from conversation_summaries.db read without SQLite locks or subprocesses.
type PureConversationSummaryRow struct {
	ConversationID           string
	Title                    string
	Preview                  string
	StepCount                int
	LastModifiedTime         string
	LastUserInputTime        string
	WorkspaceURIs            string
	Status                   string
	Source                   string
	ProjectID                string
	AgentName                string
	ParentConversationID     string
	NestingDepth             int
	AnnotationsProjectID     string
	HasAnnotationsPinned     bool
	AnnotationsPinned        bool
	HasAnnotationsArchived   bool
	AnnotationsArchived      bool
	ForkParentConversationID string
	InteractivelyResumed     bool
	HideFromConversationList bool
	CLIInvocationMode        int
	InteractionMode          int
	HasSubagentOrScript      bool
	IsSideQuestion           bool
}

type rawSummaryProtoHints struct {
	source                   int
	trajectoryType           int
	parentConversationID     string
	rootConversationID       string
	projectID                string
	annotationsProjectID     string
	hasAnnotationsPinned     bool
	annotationsPinned        bool
	hasAnnotationsArchived   bool
	annotationsArchived      bool
	forkParentConversationID string
	interactivelyResumed     bool
	nestingDepth             int
	interactionMode          int
	hideFromConversationList bool
	cliInvocationMode        int
	hasSubagentSpec          bool
	hasAgentScript           bool
	isBattleModeFork         bool
	hasToolSource            bool
}

func readProtoVarint(buf []byte, pos int) (uint64, int, bool) {
	var val uint64
	var shift uint
	for pos < len(buf) && shift < 64 {
		b := buf[pos]
		pos++
		val |= uint64(b&0x7f) << shift
		if b&0x80 == 0 {
			return val, pos, true
		}
		shift += 7
	}
	return 0, pos, false
}

func skipProtoField(buf []byte, pos int, wireType uint64) (int, bool) {
	switch wireType {
	case 0:
		_, next, ok := readProtoVarint(buf, pos)
		return next, ok
	case 1:
		if pos+8 > len(buf) {
			return pos, false
		}
		return pos + 8, true
	case 2:
		l, next, ok := readProtoVarint(buf, pos)
		if !ok || l > uint64(len(buf)-next) {
			return pos, false
		}
		return next + int(l), true
	case 5:
		if pos+4 > len(buf) {
			return pos, false
		}
		return pos + 4, true
	default:
		return pos, false
	}
}

func parseSourceMetadataProtoHints(buf []byte, out *rawSummaryProtoHints) {
	pos := 0
	for pos < len(buf) {
		tag, next, ok := readProtoVarint(buf, pos)
		if !ok || tag == 0 {
			return
		}
		fn := tag >> 3
		wt := tag & 7
		pos = next
		switch {
		case fn == 1 && wt == 2: // tool: ToolSourceMetadata
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			if l > 0 {
				out.hasToolSource = true
			}
			pos = n2 + int(l)
		case fn == 3 && wt == 0: // hide_from_conversation_list: bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			if v != 0 {
				out.hideFromConversationList = true
			}
			pos = n2
		case fn == 11 && wt == 0: // cli_invocation_mode: CliInvocationMode (1=PRINT, 2=STREAM_JSON)
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			out.cliInvocationMode = int(v)
			pos = n2
		default:
			n2, ok2 := skipProtoField(buf, pos, wt)
			if !ok2 {
				return
			}
			pos = n2
		}
	}
}

func parseAgentScriptProtoHints(buf []byte) (hidden, subagent, mainAgent bool) {
	pos := 0
	for pos < len(buf) {
		tag, next, ok := readProtoVarint(buf, pos)
		if !ok || tag == 0 {
			return
		}
		fn := tag >> 3
		wt := tag & 7
		pos = next
		switch {
		case fn == 10 && wt == 0: // hidden: bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			hidden = v != 0
			pos = n2
		case fn == 12 && wt == 0: // subagent: bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			subagent = v != 0
			pos = n2
		case fn == 13 && wt == 0: // main_agent: bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			mainAgent = v != 0
			pos = n2
		default:
			n2, ok2 := skipProtoField(buf, pos, wt)
			if !ok2 {
				return
			}
			pos = n2
		}
	}
	return
}

func parseAnnotationsProtoHints(buf []byte, out *rawSummaryProtoHints) {
	pos := 0
	for pos < len(buf) {
		tag, next, ok := readProtoVarint(buf, pos)
		if !ok || tag == 0 {
			return
		}
		fn := tag >> 3
		wt := tag & 7
		pos = next
		switch {
		case fn == 4 && wt == 0: // archived: optional bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			out.hasAnnotationsArchived = true
			out.annotationsArchived = v != 0
			pos = n2
		case fn == 12 && wt == 0: // pinned: optional bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			out.hasAnnotationsPinned = true
			out.annotationsPinned = v != 0
			pos = n2
		case fn == 23 && wt == 2: // project_id: string
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			out.annotationsProjectID = strings.TrimSpace(string(buf[n2 : n2+int(l)]))
			pos = n2 + int(l)
		case fn == 26 && wt == 0: // interactively_resumed: bool
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			if v != 0 {
				out.interactivelyResumed = true
			}
			pos = n2
		default:
			n2, ok2 := skipProtoField(buf, pos, wt)
			if !ok2 {
				return
			}
			pos = n2
		}
	}
}

func parseTrajectoryMetadataProtoHints(buf []byte, out *rawSummaryProtoHints) {
	pos := 0
	for pos < len(buf) {
		tag, next, ok := readProtoVarint(buf, pos)
		if !ok || tag == 0 {
			return
		}
		fn := tag >> 3
		wt := tag & 7
		pos = next
		switch {
		case fn == 4 && wt == 2: // agent_script
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			if l > 0 {
				hidden, subagent, mainAgent := parseAgentScriptProtoHints(buf[n2 : n2+int(l)])
				if !(mainAgent && !subagent && !hidden) {
					out.hasAgentScript = true
				}
			}
			pos = n2 + int(l)
		case fn == 5 && wt == 2: // parent_conversation_id
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			out.parentConversationID = strings.TrimSpace(string(buf[n2 : n2+int(l)]))
			pos = n2 + int(l)
		case fn == 6 && wt == 2: // root_conversation_id
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			out.rootConversationID = strings.TrimSpace(string(buf[n2 : n2+int(l)]))
			pos = n2 + int(l)
		case fn == 8 && wt == 2: // subagent_spec
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			if l > 0 {
				out.hasSubagentSpec = true
			}
			pos = n2 + int(l)
		case fn == 12 && wt == 2: // source_metadata
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			parseSourceMetadataProtoHints(buf[n2:n2+int(l)], out)
			pos = n2 + int(l)
		case fn == 16 && wt == 0: // is_battle_mode_fork
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			if v != 0 {
				out.isBattleModeFork = true
			}
			pos = n2
		case fn == 17 && wt == 0: // nesting_depth
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			out.nestingDepth = int(v)
			pos = n2
		case fn == 18 && wt == 2: // project_id
			l, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 || l > uint64(len(buf)-n2) {
				return
			}
			out.projectID = strings.TrimSpace(string(buf[n2 : n2+int(l)]))
			pos = n2 + int(l)
		case fn == 25 && wt == 0: // interaction_mode (1=INTERACTIVE, 2=NON_INTERACTIVE)
			v, n2, ok2 := readProtoVarint(buf, pos)
			if !ok2 {
				return
			}
			out.interactionMode = int(v)
			pos = n2
		default:
			n2, ok2 := skipProtoField(buf, pos, wt)
			if !ok2 {
				return
			}
			pos = n2
		}
	}
}

// parseRawSummaryProtoHints extracts visibility/hierarchy fields from CascadeTrajectorySummary protobuf bytes.
func parseRawSummaryProtoHints(raw []byte) rawSummaryProtoHints {
	var out rawSummaryProtoHints
	pos := 0
	for pos < len(raw) {
		tag, next, ok := readProtoVarint(raw, pos)
		if !ok || tag == 0 {
			break
		}
		fn := tag >> 3
		wt := tag & 7
		pos = next
		switch {
		case fn == 15 && wt == 2: // annotations
			l, n2, ok2 := readProtoVarint(raw, pos)
			if !ok2 || l > uint64(len(raw)-n2) {
				return out
			}
			parseAnnotationsProtoHints(raw[n2:n2+int(l)], &out)
			pos = n2 + int(l)
		case fn == 17 && wt == 2: // trajectory_metadata
			l, n2, ok2 := readProtoVarint(raw, pos)
			if !ok2 || l > uint64(len(raw)-n2) {
				return out
			}
			parseTrajectoryMetadataProtoHints(raw[n2:n2+int(l)], &out)
			pos = n2 + int(l)
		case fn == 20 && wt == 0: // source (16=SUBAGENT, 17=CLI)
			v, n2, ok2 := readProtoVarint(raw, pos)
			if !ok2 {
				return out
			}
			out.source = int(v)
			pos = n2
		case fn == 22 && wt == 0: // trajectory_type (22=SIDE_QUESTION)
			v, n2, ok2 := readProtoVarint(raw, pos)
			if !ok2 {
				return out
			}
			out.trajectoryType = int(v)
			pos = n2
		case fn == 24 && wt == 2: // fork_parent_conversation_id
			l, n2, ok2 := readProtoVarint(raw, pos)
			if !ok2 || l > uint64(len(raw)-n2) {
				return out
			}
			out.forkParentConversationID = strings.TrimSpace(string(raw[n2 : n2+int(l)]))
			pos = n2 + int(l)
		default:
			n2, ok2 := skipProtoField(raw, pos, wt)
			if !ok2 {
				return out
			}
			pos = n2
		}
	}
	return out
}

func protoTrajectorySourceName(v int) string {
	switch v {
	case 16:
		return "CORTEX_TRAJECTORY_SOURCE_SUBAGENT"
	case 17:
		return "CORTEX_TRAJECTORY_SOURCE_CLI"
	default:
		return ""
	}
}

func sqliteValToString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int64:
		return fmt.Sprintf("%d", x)
	case float64:
		return fmt.Sprintf("%v", x)
	default:
		return ""
	}
}

func sqliteValToBytes(v any) []byte {
	switch x := v.(type) {
	case []byte:
		return x
	case string:
		return []byte(x)
	default:
		return nil
	}
}

func sqliteValToInt(v any) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case float64:
		return int(x)
	default:
		return 0
	}
}

// ReadConversationSummariesPureGo reads conversation_summaries (and overlays conversation_parents)
// directly from SQLite B-tree + WAL pages in pure Go without acquiring file locks or spawning subprocesses.
//
// Performance properties under heavy multi-session WAL churn (e.g. FTS5 indexing):
//  1. openPureSQLiteDB advances the incremental WAL frame-offset index (reading only newly appended
//     WAL bytes without allocating heap slices for unrelated FTS5 pages).
//  2. If main DB metadata/change-counter is unchanged and none of the B-tree/overflow pages
//     visited on the previous scan changed in the WAL offset map, the cached rows are returned
//     immediately with zero B-tree reads and zero protobuf decoding.
//  3. On actual conversation_summaries updates, raw_summary BLOBs are parsed zero-copy directly
//     from the record payload without per-row byte-slice allocations.
func ReadConversationSummariesPureGo(dbPath string) ([]PureConversationSummaryRow, error) {
	cleanDB := filepath.Clean(dbPath)
	var rows []PureConversationSummaryRow

	err := withPureSQLiteDB(cleanDB, func(db *pureSQLiteDB) error {
		curHasWAL := db.walSnap != nil && len(db.walSnap.offsets) > 0

		summaryRowsCacheMu.RLock()
		cached := summaryRowsCache[cleanDB]
		summaryRowsCacheMu.RUnlock()

		if cached != nil &&
			cached.dbSize == db.fileSize &&
			cached.dbModNano == db.fileModNano &&
			cached.dbHeaderStamp == db.dbHeaderStamp &&
			cached.hasWAL == curHasWAL {
			cleanHit := true
			if curHasWAL {
				if db.walSnap.hdr != cached.walHdr || db.walSnap.committedOffset < cached.walCommitOffset {
					cleanHit = false
				} else {
					for pNum, prevOff := range cached.visitedWALOffsets {
						curOff, inWAL := db.walSnap.offsets[pNum]
						if !inWAL {
							curOff = -1
						}
						if curOff != prevOff {
							cleanHit = false
							break
						}
					}
				}
			}
			if cleanHit {
				rows = append([]PureConversationSummaryRow(nil), cached.rows...)
				return nil
			}
		}

		db.visitedPages = make(map[uint32]struct{}, 64)

		rootPage, createSQL, found, err := db.findTableSchema("conversation_summaries")
		if err != nil {
			return err
		}
		if !found {
			return errors.New("conversation_summaries table not found")
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID conversation_summaries table unsupported by pure-Go reader")
		}

		colCid := parseSQLiteTableColumnIndex(createSQL, "conversation_id")
		if colCid < 0 {
			return errors.New("conversation_id column not found")
		}
		colTitle := parseSQLiteTableColumnIndex(createSQL, "title")
		colPreview := parseSQLiteTableColumnIndex(createSQL, "preview")
		colSteps := parseSQLiteTableColumnIndex(createSQL, "step_count")
		colMod := parseSQLiteTableColumnIndex(createSQL, "last_modified_time")
		colWS := parseSQLiteTableColumnIndex(createSQL, "workspace_uris")
		colStatus := parseSQLiteTableColumnIndex(createSQL, "status")
		colSource := parseSQLiteTableColumnIndex(createSQL, "source")
		colProjectID := parseSQLiteTableColumnIndex(createSQL, "project_id")
		colAgentName := parseSQLiteTableColumnIndex(createSQL, "agent_name")
		colParent := parseSQLiteTableColumnIndex(createSQL, "parent_conversation_id")
		colDepth := parseSQLiteTableColumnIndex(createSQL, "nesting_depth")
		colLastUserInput := parseSQLiteTableColumnIndex(createSQL, "last_user_input_time")
		colRawSummary := parseSQLiteTableColumnIndex(createSQL, "raw_summary")

		parentOverrides := make(map[string]string)
		if pRoot, pSQL, pFound, pErr := db.findTableSchema("conversation_parents"); pErr == nil && pFound && !isWithoutRowIDSQL(pSQL) {
			pCid := parseSQLiteTableColumnIndex(pSQL, "conversation_id")
			pPid := parseSQLiteTableColumnIndex(pSQL, "parent_id")
			if pCid >= 0 && pPid >= 0 {
				visitedP := make(map[uint32]bool)
				if wErr := db.walkTableBTreeProjectedNoCopyBlobs(pRoot, visitedP, makeNeededColsMask(pCid, pPid), func(row sqliteRow) error {
					if pCid < len(row.Values) && pPid < len(row.Values) {
						cid := strings.TrimSpace(sqliteValToString(row.Values[pCid]))
						pid := strings.TrimSpace(sqliteValToString(row.Values[pPid]))
						if cid != "" && pid != "" && cid != pid {
							parentOverrides[cid] = pid
						}
					}
					return nil
				}); errors.Is(wErr, errSQLiteWALStale) {
					return wErr
				}
			}
		}

		getStr := func(vals []any, idx int) string {
			if idx < 0 || idx >= len(vals) {
				return ""
			}
			return sqliteValToString(vals[idx])
		}
		getBytes := func(vals []any, idx int) []byte {
			if idx < 0 || idx >= len(vals) {
				return nil
			}
			return sqliteValToBytes(vals[idx])
		}
		getInt := func(vals []any, idx int) int {
			if idx < 0 || idx >= len(vals) {
				return 0
			}
			return sqliteValToInt(vals[idx])
		}

		var scanned []PureConversationSummaryRow
		visited := make(map[uint32]bool)
		neededCols := makeNeededColsMask(colCid, colTitle, colPreview, colSteps, colMod, colWS, colStatus, colSource, colProjectID, colAgentName, colParent, colDepth, colLastUserInput, colRawSummary)
		err = db.walkTableBTreeProjectedNoCopyBlobs(rootPage, visited, neededCols, func(row sqliteRow) error {
			cid := strings.TrimSpace(getStr(row.Values, colCid))
			if cid == "" {
				return nil
			}
			pid := strings.TrimSpace(getStr(row.Values, colParent))
			if ov, ok := parentOverrides[cid]; ok && ov != "" {
				pid = ov
			}
			depth := getInt(row.Values, colDepth)
			src := strings.TrimSpace(getStr(row.Values, colSource))
			projectID := strings.TrimSpace(getStr(row.Values, colProjectID))
			agentName := strings.TrimSpace(getStr(row.Values, colAgentName))

			var hints rawSummaryProtoHints
			if raw := getBytes(row.Values, colRawSummary); len(raw) > 0 {
				hints = parseRawSummaryProtoHints(raw)
			}
			if pid == "" && hints.parentConversationID != "" {
				pid = hints.parentConversationID
			}
			if depth == 0 && hints.nestingDepth > 0 {
				depth = hints.nestingDepth
			}
			if src == "" && hints.source != 0 {
				src = protoTrajectorySourceName(hints.source)
			}
			if projectID == "" && hints.projectID != "" {
				projectID = hints.projectID
			}
			isSideQ := hints.trajectoryType == 22
			isStandaloneFork := !isSideQ && hints.forkParentConversationID != ""
			hasSubOrScript := !isSideQ && !isStandaloneFork && (hints.hasSubagentSpec ||
				hints.hasAgentScript ||
				hints.isBattleModeFork ||
				(hints.hasToolSource && hints.rootConversationID != "" && hints.rootConversationID != cid))
			hideFromList := !isSideQ && !isStandaloneFork && !hints.interactivelyResumed && hints.hideFromConversationList
			cliInvMode := 0
			if !isSideQ && !isStandaloneFork && !hints.interactivelyResumed {
				cliInvMode = hints.cliInvocationMode
			}

			scanned = append(scanned, PureConversationSummaryRow{
				ConversationID:           cid,
				Title:                    getStr(row.Values, colTitle),
				Preview:                  getStr(row.Values, colPreview),
				StepCount:                getInt(row.Values, colSteps),
				LastModifiedTime:         getStr(row.Values, colMod),
				LastUserInputTime:        getStr(row.Values, colLastUserInput),
				WorkspaceURIs:            getStr(row.Values, colWS),
				Status:                   getStr(row.Values, colStatus),
				Source:                   src,
				ProjectID:                projectID,
				AgentName:                agentName,
				ParentConversationID:     pid,
				NestingDepth:             depth,
				AnnotationsProjectID:     hints.annotationsProjectID,
				HasAnnotationsPinned:     hints.hasAnnotationsPinned,
				AnnotationsPinned:        hints.annotationsPinned,
				HasAnnotationsArchived:   hints.hasAnnotationsArchived,
				AnnotationsArchived:      hints.annotationsArchived,
				ForkParentConversationID: hints.forkParentConversationID,
				InteractivelyResumed:     hints.interactivelyResumed,
				HideFromConversationList: hideFromList,
				CLIInvocationMode:        cliInvMode,
				InteractionMode:          hints.interactionMode,
				HasSubagentOrScript:      hasSubOrScript,
				IsSideQuestion:           isSideQ,
			})
			return nil
		})
		if err != nil {
			return err
		}
		if !db.verifyWALHeaderUnchanged() {
			return errSQLiteWALStale
		}

		visitedWALOffsets := make(map[uint32]int64, len(db.visitedPages))
		for pNum := range db.visitedPages {
			if curHasWAL {
				if off, ok := db.walSnap.offsets[pNum]; ok {
					visitedWALOffsets[pNum] = off
					continue
				}
			}
			visitedWALOffsets[pNum] = -1
		}
		snap := &cachedSummaryRowsSnapshot{
			dbSize:            db.fileSize,
			dbModNano:         db.fileModNano,
			dbHeaderStamp:     db.dbHeaderStamp,
			hasWAL:            curHasWAL,
			visitedWALOffsets: visitedWALOffsets,
			rows:              append([]PureConversationSummaryRow(nil), scanned...),
		}
		if curHasWAL {
			snap.walHdr = db.walSnap.hdr
			snap.walCommitOffset = db.walSnap.committedOffset
		}

		summaryRowsCacheMu.Lock()
		if len(summaryRowsCache) >= maxSummaryRowsCacheDBs {
			if _, exists := summaryRowsCache[cleanDB]; !exists {
				clear(summaryRowsCache)
			}
		}
		summaryRowsCache[cleanDB] = snap
		summaryRowsCacheMu.Unlock()

		rows = scanned
		return nil
	})
	if err != nil {
		return nil, err
	}
	return rows, nil
}
