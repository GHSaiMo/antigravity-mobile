package proxy

import (
	"bytes"
	"compress/gzip"
	"io"
	"sync"
)

// smallBufferPool pools reusable memory buffers for frequent, small RPC request payloads (< 4KB).
var smallBufferPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 512))
	},
}

// GetSmallBuffer acquires a clean buffer from the small buffer pool.
func GetSmallBuffer() *bytes.Buffer {
	buf := smallBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}

// PutSmallBuffer resets and returns a buffer to the small buffer pool.
// Buffers that have expanded beyond 4KB are dropped to prevent memory bloat.
func PutSmallBuffer(buf *bytes.Buffer) {
	if buf == nil {
		return
	}
	if buf.Cap() > 4096 {
		return
	}
	buf.Reset()
	smallBufferPool.Put(buf)
}

// largeBufferPool pools reusable memory buffers for larger JSON payloads and stream buffers (< 256KB).
var largeBufferPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 32*1024))
	},
}

// GetLargeBuffer acquires a clean buffer from the large buffer pool.
func GetLargeBuffer() *bytes.Buffer {
	buf := largeBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}

// PutLargeBuffer resets and returns a buffer to the large buffer pool.
// Buffers that have expanded beyond 2MB are dropped to prevent memory bloat while keeping
// typical 800KB-1.5MB trajectory and summary payloads pooled.
func PutLargeBuffer(buf *bytes.Buffer) {
	if buf == nil {
		return
	}
	if buf.Cap() > 2*1024*1024 {
		return
	}
	buf.Reset()
	largeBufferPool.Put(buf)
}

// hugeBufferPool pools reusable memory buffers for multi-MB trajectory & summary payloads (up to 4MB).
var hugeBufferPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 256*1024))
	},
}

// GetHugeBuffer acquires a clean buffer from the huge buffer pool.
func GetHugeBuffer() *bytes.Buffer {
	buf := hugeBufferPool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}

// PutHugeBuffer resets and returns a buffer to the huge buffer pool, dropping outliers > 4MB.
func PutHugeBuffer(buf *bytes.Buffer) {
	if buf == nil {
		return
	}
	if buf.Cap() > 4*1024*1024 {
		return
	}
	buf.Reset()
	hugeBufferPool.Put(buf)
}

// copyScratchPool 复用 32 KiB 临时读片，避免按上限读取响应体时触发 bytes.Buffer.ReadFrom 的超额倍增扩容。
var copyScratchPool = sync.Pool{
	New: func() any {
		b := make([]byte, 32*1024)
		return &b
	},
}

const maxConsecutiveEmptyReads = 100

// readUpToLimit 从 r 最多读取 limit 字节并写入 buf。
// 相比 buf.ReadFrom(io.LimitReader(r, limit+1))，本函数不会在刚好读满 limit 字节时为探测多出的 1 字节
// 触发 bytes.Buffer 翻倍扩容（避免 2 MiB 缓冲扩至 4 MiB+512 B 后被 hugeBufferPool 丢弃）。
func readUpToLimit(buf *bytes.Buffer, r io.Reader, limit int64) (int64, error) {
	if limit <= 0 {
		return 0, nil
	}
	sp := copyScratchPool.Get().(*[]byte)
	scratch := *sp
	defer copyScratchPool.Put(sp)

	var total int64
	emptyReads := 0
	for total < limit {
		want := len(scratch)
		if rem := limit - total; rem < int64(want) {
			want = int(rem)
		}
		n, err := r.Read(scratch[:want])
		if n > 0 {
			_, _ = buf.Write(scratch[:n])
			total += int64(n)
			emptyReads = 0
		}
		if err != nil {
			if err == io.EOF {
				return total, nil
			}
			return total, err
		}
		if n == 0 {
			emptyReads++
			if emptyReads >= maxConsecutiveEmptyReads {
				return total, io.ErrNoProgress
			}
		}
	}
	return total, nil
}

// readOneByte 从 r 读取单字节用于溢出边界探测。
// 相比 io.ReadFull(r, buf[:1])，本函数在底层 reader 同时返回 (1, nonEOFError) 时会保留错误，
// 避免在临界字节处静默吞掉网络或解压校验失败。
func readOneByte(r io.Reader) (byte, bool, error) {
	var buf [1]byte
	for emptyReads := 0; emptyReads < maxConsecutiveEmptyReads; emptyReads++ {
		n, err := r.Read(buf[:])
		if n > 0 {
			if err != nil && err != io.EOF {
				return buf[0], true, err
			}
			return buf[0], true, nil
		}
		if err != nil {
			if err == io.EOF {
				return 0, false, nil
			}
			return 0, false, err
		}
	}
	return 0, false, io.ErrNoProgress
}

// gzipReaderPool pools gzip.Reader instances to eliminate repeated ~32KB decompression buffer allocations.
var gzipReaderPool sync.Pool

// GetGzipReader acquires or creates a gzip.Reader bound to the provided reader.
func GetGzipReader(r io.Reader) (*gzip.Reader, error) {
	if v := gzipReaderPool.Get(); v != nil {
		gz := v.(*gzip.Reader)
		if err := gz.Reset(r); err != nil {
			// Failed reset: drop and create new
			return gzip.NewReader(r)
		}
		return gz, nil
	}
	return gzip.NewReader(r)
}

// PutGzipReader closes and returns a gzip.Reader to the pool.
func PutGzipReader(gz *gzip.Reader) {
	if gz == nil {
		return
	}
	_ = gz.Close()
	gzipReaderPool.Put(gz)
}

// readBodyToPool reads up to limit bytes from r using a pooled buffer.
// The caller must call the returned cleanup function once it has finished using the returned bytes.
func readBodyToPool(r io.Reader, limit int64) ([]byte, func(), error) {
	buf := GetLargeBuffer()
	cleanup := func() {
		PutLargeBuffer(buf)
	}
	if r == nil {
		return nil, cleanup, nil
	}
	var reader io.Reader = r
	if limit > 0 {
		reader = io.LimitReader(r, limit)
	}
	if _, err := buf.ReadFrom(reader); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return buf.Bytes(), cleanup, nil
}

// pooledGzipReadCloser wraps a pooled gzip.Reader and the original body,
// returning the gzip reader to the pool on Close().
type pooledGzipReadCloser struct {
	gz   *gzip.Reader
	body io.ReadCloser
}

func (p *pooledGzipReadCloser) Read(b []byte) (int, error) {
	return p.gz.Read(b)
}

func (p *pooledGzipReadCloser) Close() error {
	if p.gz != nil {
		PutGzipReader(p.gz)
		p.gz = nil
	}
	if p.body != nil {
		return p.body.Close()
	}
	return nil
}

