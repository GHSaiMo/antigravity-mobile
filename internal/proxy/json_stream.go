package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

const (
	jsonStreamBufSize  = 32 * 1024
	maxJSONStreamDepth = 10000
	maxTrackedKeyBytes = 64
)

var (
	// bufioReader32KPool 复用 32 KiB 读缓冲，避免每次流式解析 trajectory 都重新分配缓冲。
	bufioReader32KPool = sync.Pool{
		New: func() any {
			return bufio.NewReaderSize(nil, jsonStreamBufSize)
		},
	}

	errJSONStreamMaxDepth = errors.New("JSON nesting depth exceeds limit")
)

func getJSONStreamReader(r io.Reader) *bufio.Reader {
	br := bufioReader32KPool.Get().(*bufio.Reader)
	br.Reset(r)
	return br
}

func putJSONStreamReader(br *bufio.Reader) {
	if br == nil {
		return
	}
	br.Reset(nil)
	bufioReader32KPool.Put(br)
}

// jsonStreamScanner 是一个面向流式大 JSON 的低分配扫描器。
// 跳过未使用的上游大字段时走迭代状态机（64 层以内嵌套使用栈上分隔符数组，无堆分配）；
// 需要反序列化已知字段或单个 TrajectoryStep 时，将原始 JSON 片段写入可复用的 bytes.Buffer 后交由 json.Unmarshal 解码。
type jsonStreamScanner struct {
	br *bufio.Reader
}

func newJSONStreamScanner(br *bufio.Reader) jsonStreamScanner {
	return jsonStreamScanner{br: br}
}

func isJSONSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

func isJSONHex(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func (s *jsonStreamScanner) nextNonSpace() (byte, error) {
	return s.nextNonSpaceTo(nil)
}

func (s *jsonStreamScanner) nextNonSpaceTo(dst *bytes.Buffer) (byte, error) {
	for {
		b, err := s.br.ReadByte()
		if err != nil {
			return 0, err
		}
		if !isJSONSpace(b) {
			return b, nil
		}
		if dst != nil {
			dst.WriteByte(b)
		}
	}
}

// expectEOF 消费剩余空白并确认流已正常到达 io.EOF，防止静默接受尾部脏数据、
// 第二个 JSON 值或吞掉底层 reader（如 limitedCountingReader / gzip 校验）的末尾错误。
func (s *jsonStreamScanner) expectEOF() error {
	b, err := s.nextNonSpace()
	if err == nil {
		return fmt.Errorf("unexpected trailing byte %q after JSON value", b)
	}
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// scanStringRest 在调用方已消费起始双引号 '"' 之后，扫描字符串剩余内容直至闭合 '"'。
// 若 dst != nil，会将扫描到的字节（含闭合 '"'）追加到 dst；若 maxStore > 0 且超出上限，
// 则停止向 dst 写入并标记 truncated=true，同时继续严格校验并丢弃剩余字符串内容。
func (s *jsonStreamScanner) scanStringRest(dst *bytes.Buffer, maxStore int) (hasEscape bool, truncated bool, err error) {
	writeBytes := func(p []byte) {
		if dst == nil || truncated {
			return
		}
		if maxStore > 0 && dst.Len()+len(p) > maxStore {
			truncated = true
			return
		}
		dst.Write(p)
	}
	writeByte := func(c byte) {
		if dst == nil || truncated {
			return
		}
		if maxStore > 0 && dst.Len()+1 > maxStore {
			truncated = true
			return
		}
		dst.WriteByte(c)
	}

outer:
	for {
		if avail := s.br.Buffered(); avail > 0 {
			chunk, _ := s.br.Peek(avail)
			for i := 0; i < len(chunk); i++ {
				c := chunk[i]
				if c == '"' {
					writeBytes(chunk[:i+1])
					_, _ = s.br.Discard(i + 1)
					return hasEscape, truncated, nil
				}
				if c == '\\' {
					hasEscape = true
					writeBytes(chunk[:i+1])
					_, _ = s.br.Discard(i + 1)
					if err := s.scanStringEscape(dst, maxStore, &truncated); err != nil {
						return hasEscape, truncated, err
					}
					continue outer
				}
				if c < 0x20 {
					return hasEscape, truncated, fmt.Errorf("invalid control character 0x%02x in JSON string", c)
				}
			}
			writeBytes(chunk)
			_, _ = s.br.Discard(len(chunk))
		}

		b, err := s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return hasEscape, truncated, io.ErrUnexpectedEOF
			}
			return hasEscape, truncated, err
		}
		if b == '"' {
			writeByte('"')
			return hasEscape, truncated, nil
		}
		if b == '\\' {
			hasEscape = true
			writeByte('\\')
			if err := s.scanStringEscape(dst, maxStore, &truncated); err != nil {
				return hasEscape, truncated, err
			}
			continue
		}
		if b < 0x20 {
			return hasEscape, truncated, fmt.Errorf("invalid control character 0x%02x in JSON string", b)
		}
		writeByte(b)
	}
}

func (s *jsonStreamScanner) scanStringEscape(dst *bytes.Buffer, maxStore int, truncated *bool) error {
	esc, err := s.br.ReadByte()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	switch esc {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		if dst != nil && !*truncated {
			if maxStore > 0 && dst.Len()+1 > maxStore {
				*truncated = true
			} else {
				dst.WriteByte(esc)
			}
		}
		return nil
	case 'u':
		var hexBuf [4]byte
		for i := 0; i < 4; i++ {
			hb, err := s.br.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
			if !isJSONHex(hb) {
				return fmt.Errorf("invalid hex character %q in \\u escape", hb)
			}
			hexBuf[i] = hb
		}
		if dst != nil && !*truncated {
			if maxStore > 0 && dst.Len()+5 > maxStore {
				*truncated = true
			} else {
				dst.WriteByte('u')
				dst.Write(hexBuf[:])
			}
		}
		return nil
	default:
		return fmt.Errorf("invalid escape character %q in JSON string", esc)
	}
}

func (s *jsonStreamScanner) scanLiteralRest(rest string, dst *bytes.Buffer) error {
	for i := 0; i < len(rest); i++ {
		b, err := s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if b != rest[i] {
			return fmt.Errorf("invalid JSON literal byte %q (expected %q)", b, rest[i])
		}
		if dst != nil {
			dst.WriteByte(b)
		}
	}
	return nil
}

func (s *jsonStreamScanner) scanNumber(first byte, dst *bytes.Buffer) error {
	b := first
	if b == '-' {
		if dst != nil {
			dst.WriteByte('-')
		}
		var err error
		b, err = s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
	}

	if b == '0' {
		if dst != nil {
			dst.WriteByte('0')
		}
		next, err := s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if next >= '0' && next <= '9' {
			return fmt.Errorf("invalid leading zero in JSON number")
		}
		b = next
	} else if b >= '1' && b <= '9' {
		if dst != nil {
			dst.WriteByte(b)
		}
		for {
			next, err := s.br.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			if next >= '0' && next <= '9' {
				if dst != nil {
					dst.WriteByte(next)
				}
				continue
			}
			b = next
			break
		}
	} else {
		return fmt.Errorf("invalid byte %q in JSON number", b)
	}

	// 可选小数部分
	if b == '.' {
		if dst != nil {
			dst.WriteByte('.')
		}
		digit, err := s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if digit < '0' || digit > '9' {
			return fmt.Errorf("invalid byte %q after decimal point in JSON number", digit)
		}
		if dst != nil {
			dst.WriteByte(digit)
		}
		for {
			next, err := s.br.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			if next >= '0' && next <= '9' {
				if dst != nil {
					dst.WriteByte(next)
				}
				continue
			}
			b = next
			break
		}
	}

	// 可选指数部分
	if b == 'e' || b == 'E' {
		if dst != nil {
			dst.WriteByte(b)
		}
		next, err := s.br.ReadByte()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return io.ErrUnexpectedEOF
			}
			return err
		}
		if next == '+' || next == '-' {
			if dst != nil {
				dst.WriteByte(next)
			}
			next, err = s.br.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
		}
		if next < '0' || next > '9' {
			return fmt.Errorf("invalid byte %q in JSON number exponent", next)
		}
		if dst != nil {
			dst.WriteByte(next)
		}
		for {
			d, err := s.br.ReadByte()
			if err != nil {
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			if d >= '0' && d <= '9' {
				if dst != nil {
					dst.WriteByte(d)
				}
				continue
			}
			b = d
			break
		}
	}

	return s.br.UnreadByte()
}

// skipValue 跳过当前位置的一个完整 JSON 值（对象、数组、字符串、数字或字面量）。
func (s *jsonStreamScanner) skipValue(baseDepth int) error {
	return s.scanValue(nil, baseDepth)
}

// readRawValue 将当前位置的一个完整 JSON 值原文读入 dst（调用前重置 dst）。
func (s *jsonStreamScanner) readRawValue(dst *bytes.Buffer, baseDepth int) error {
	dst.Reset()
	return s.scanValue(dst, baseDepth)
}

// decodeValue 将当前位置的单个 JSON 值读入可复用缓冲并交由 json.Unmarshal 解码。
func (s *jsonStreamScanner) decodeValue(dst *bytes.Buffer, baseDepth int, target any) error {
	if err := s.readRawValue(dst, baseDepth); err != nil {
		return err
	}
	return json.Unmarshal(dst.Bytes(), target)
}

func (s *jsonStreamScanner) scanValue(dst *bytes.Buffer, baseDepth int) error {
	var stackBuf [64]byte
	stack := stackBuf[:0]

	var firstByte byte
	haveFirst := false

	for {
		var b byte
		var err error
		if haveFirst {
			b = firstByte
			haveFirst = false
		} else {
			if len(stack) > 0 {
				b, err = s.nextNonSpaceTo(dst)
			} else {
				b, err = s.nextNonSpace()
			}
			if err != nil {
				if (len(stack) > 0 || baseDepth > 0) && errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
		}

		switch b {
		case '{':
			if baseDepth+len(stack) >= maxJSONStreamDepth {
				return errJSONStreamMaxDepth
			}
			stack = append(stack, '}')
			if dst != nil {
				dst.WriteByte('{')
			}
			nb, err := s.nextNonSpaceTo(dst)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
			if nb == '}' {
				if dst != nil {
					dst.WriteByte('}')
				}
				stack = stack[:len(stack)-1]
			} else if nb == '"' {
				if dst != nil {
					dst.WriteByte('"')
				}
				if _, _, err := s.scanStringRest(dst, 0); err != nil {
					return err
				}
				colon, err := s.nextNonSpaceTo(dst)
				if err != nil {
					if errors.Is(err, io.EOF) {
						return io.ErrUnexpectedEOF
					}
					return err
				}
				if colon != ':' {
					return fmt.Errorf("expected ':' after object key, got %q", colon)
				}
				if dst != nil {
					dst.WriteByte(':')
				}
				continue
			} else {
				return fmt.Errorf("expected object key string or '}', got %q", nb)
			}

		case '[':
			if baseDepth+len(stack) >= maxJSONStreamDepth {
				return errJSONStreamMaxDepth
			}
			stack = append(stack, ']')
			if dst != nil {
				dst.WriteByte('[')
			}
			nb, err := s.nextNonSpaceTo(dst)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
			if nb == ']' {
				if dst != nil {
					dst.WriteByte(']')
				}
				stack = stack[:len(stack)-1]
			} else {
				firstByte = nb
				haveFirst = true
				continue
			}

		case '"':
			if dst != nil {
				dst.WriteByte('"')
			}
			if _, _, err := s.scanStringRest(dst, 0); err != nil {
				return err
			}

		case 't':
			if dst != nil {
				dst.WriteByte('t')
			}
			if err := s.scanLiteralRest("rue", dst); err != nil {
				return err
			}

		case 'f':
			if dst != nil {
				dst.WriteByte('f')
			}
			if err := s.scanLiteralRest("alse", dst); err != nil {
				return err
			}

		case 'n':
			if dst != nil {
				dst.WriteByte('n')
			}
			if err := s.scanLiteralRest("ull", dst); err != nil {
				return err
			}

		case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
			if err := s.scanNumber(b, dst); err != nil {
				return err
			}

		default:
			return fmt.Errorf("unexpected JSON value byte %q", b)
		}

		// 完成一个值后，沿着外层容器栈推进分隔符或闭合符。
		for len(stack) > 0 {
			wantClose := stack[len(stack)-1]
			nb, err := s.nextNonSpaceTo(dst)
			if err != nil {
				if errors.Is(err, io.EOF) {
					return io.ErrUnexpectedEOF
				}
				return err
			}
			if nb == wantClose {
				if dst != nil {
					dst.WriteByte(nb)
				}
				stack = stack[:len(stack)-1]
				continue
			}
			if nb == ',' {
				if dst != nil {
					dst.WriteByte(',')
				}
				if wantClose == '}' {
					kb, err := s.nextNonSpaceTo(dst)
					if err != nil {
						if errors.Is(err, io.EOF) {
							return io.ErrUnexpectedEOF
						}
						return err
					}
					if kb != '"' {
						return fmt.Errorf("expected object key string after ',', got %q", kb)
					}
					if dst != nil {
						dst.WriteByte('"')
					}
					if _, _, err := s.scanStringRest(dst, 0); err != nil {
						return err
					}
					colon, err := s.nextNonSpaceTo(dst)
					if err != nil {
						if errors.Is(err, io.EOF) {
							return io.ErrUnexpectedEOF
						}
						return err
					}
					if colon != ':' {
						return fmt.Errorf("expected ':' after object key, got %q", colon)
					}
					if dst != nil {
						dst.WriteByte(':')
					}
				}
				break
			}
			return fmt.Errorf("expected ',' or %q, got %q", wantClose, nb)
		}

		if len(stack) == 0 {
			return nil
		}
	}
}

// readObjectKey 读取已消费起始 '"' 的对象键名并消费紧随其后的 ':'。
// 为防止超大未知键占满临时缓冲，超过 maxTrackedKeyBytes（远大于所有已知协议键名）的键在严格校验后直接截断丢弃（返回 truncated=true）。
func (s *jsonStreamScanner) readObjectKey(keyBuf *bytes.Buffer) (rawKey []byte, escaped string, isEscaped bool, truncated bool, err error) {
	keyBuf.Reset()
	keyBuf.WriteByte('"')
	// 允许含 \uXXXX 转义的短键最多占用 6*maxTrackedKeyBytes 字节原文（如 20 字符全转义为 120 字节）。
	hasEscape, truncated, err := s.scanStringRest(keyBuf, maxTrackedKeyBytes*6+2)
	if err != nil {
		return nil, "", false, false, err
	}
	colon, err := s.nextNonSpace()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, "", false, false, io.ErrUnexpectedEOF
		}
		return nil, "", false, false, err
	}
	if colon != ':' {
		return nil, "", false, false, fmt.Errorf("expected ':' after object key, got %q", colon)
	}
	if truncated {
		return nil, "", false, true, nil
	}
	if !hasEscape {
		b := keyBuf.Bytes()
		return b[1 : len(b)-1], "", false, false, nil
	}
	var unescaped string
	if err := json.Unmarshal(keyBuf.Bytes(), &unescaped); err != nil {
		return nil, "", false, false, err
	}
	return nil, unescaped, true, false, nil
}
