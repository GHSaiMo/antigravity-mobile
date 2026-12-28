package proxy

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Image integrity validation aligned with Antigravity 2.36.0:
// reject truncated or corrupt images at upload / send boundaries so a broken image
// never enters the upstream trajectory and causes subsequent turns to fail repeatedly.

const (
	minInlineStrictCheckBytes = 16
	imageTailWindowBytes      = 64
)

var (
	pngMagic  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}
	jpegMagic = []byte{0xff, 0xd8, 0xff}
	gif87a    = []byte("GIF87a")
	gif89a    = []byte("GIF89a")
)

type detectedImageFormat string

const (
	imgFmtUnknown detectedImageFormat = ""
	imgFmtPNG     detectedImageFormat = "png"
	imgFmtJPEG    detectedImageFormat = "jpeg"
	imgFmtGIF     detectedImageFormat = "gif"
	imgFmtWebP    detectedImageFormat = "webp"
	imgFmtBMP     detectedImageFormat = "bmp"
	imgFmtISOBMFF detectedImageFormat = "heif"
	imgFmtSVG     detectedImageFormat = "svg"
)

func canonicalImageMime(f detectedImageFormat) string {
	switch f {
	case imgFmtPNG:
		return "image/png"
	case imgFmtJPEG:
		return "image/jpeg"
	case imgFmtGIF:
		return "image/gif"
	case imgFmtWebP:
		return "image/webp"
	case imgFmtBMP:
		return "image/bmp"
	default:
		return ""
	}
}

func detectImageFormatFromHead(head []byte) detectedImageFormat {
	switch {
	case bytes.HasPrefix(head, pngMagic):
		return imgFmtPNG
	case bytes.HasPrefix(head, jpegMagic):
		return imgFmtJPEG
	case bytes.HasPrefix(head, gif87a), bytes.HasPrefix(head, gif89a):
		return imgFmtGIF
	case len(head) >= 12 && bytes.Equal(head[0:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("WEBP")):
		return imgFmtWebP
	case len(head) >= 2 && head[0] == 'B' && head[1] == 'M':
		return imgFmtBMP
	case len(head) >= 12 && bytes.Equal(head[4:8], []byte("ftyp")):
		return imgFmtISOBMFF
	default:
		trimmed := bytes.TrimSpace(head)
		if bytes.HasPrefix(trimmed, []byte("<svg")) || bytes.Contains(bytes.ToLower(trimmed), []byte("<svg")) {
			return imgFmtSVG
		}
		return imgFmtUnknown
	}
}

func isStrictRasterImageMimeOrExt(name, mimeType string) bool {
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
	switch lowerMime {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/bmp":
		return true
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

func isAnyImageMimeOrExt(name, mimeType string) bool {
	lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
	if strings.HasPrefix(lowerMime, "image/") {
		return true
	}
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp", ".heic", ".heif", ".avif", ".svg", ".ico", ".tif", ".tiff":
		return true
	}
	return false
}

func validateImageStream(rs io.ReadSeeker, size int64, name, mimeType string, requireKnownRaster bool) error {
	if size <= 0 {
		return errors.New("图片文件为空")
	}

	headLen := int64(512)
	if size < headLen {
		headLen = size
	}
	head := make([]byte, headLen)
	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("无法读取图片文件: %w", err)
	}
	if _, err := io.ReadFull(rs, head); err != nil {
		return fmt.Errorf("图片文件读取不完整: %w", err)
	}

	tailLen := int64(imageTailWindowBytes)
	if size < tailLen {
		tailLen = size
	}
	tail := make([]byte, tailLen)
	if _, err := rs.Seek(size-tailLen, io.SeekStart); err != nil {
		return fmt.Errorf("无法校验图片尾部数据: %w", err)
	}
	if _, err := io.ReadFull(rs, tail); err != nil {
		return fmt.Errorf("图片文件尾部读取失败: %w", err)
	}

	if _, err := rs.Seek(0, io.SeekStart); err != nil {
		return fmt.Errorf("无法重置图片读取偏移: %w", err)
	}

	fmtDetected := detectImageFormatFromHead(head)
	switch fmtDetected {
	case imgFmtPNG:
		cfg, err := png.DecodeConfig(rs)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return errors.New("PNG 图片文件头已损坏，请重新选择")
		}
		if !hasValidPNGTrailer(tail) {
			return errors.New("PNG 图片已截断或不完整（缺少 IEND 结束标记），请重新上传")
		}
		return nil

	case imgFmtJPEG:
		cfg, err := jpeg.DecodeConfig(rs)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return errors.New("JPEG 图片已损坏，请重新选择")
		}
		if !hasValidJPEGTrailer(tail) {
			return errors.New("JPEG 图片已截断或不完整（缺少 EOI 结束标记），请重新上传")
		}
		return nil

	case imgFmtGIF:
		cfg, err := gif.DecodeConfig(rs)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
			return errors.New("GIF 图片已损坏，请重新选择")
		}
		if !hasValidGIFTrailer(tail) {
			return errors.New("GIF 图片已截断或不完整，请重新上传")
		}
		return nil

	case imgFmtWebP:
		if size < 20 || len(head) < 16 {
			return errors.New("WebP 图片已截断或不完整，请重新上传")
		}
		riffSize := binary.LittleEndian.Uint32(head[4:8])
		if riffSize < 12 || size < int64(riffSize)+8 {
			return errors.New("WebP 图片已截断或不完整，请重新上传")
		}
		chunk := string(head[12:16])
		if chunk != "VP8 " && chunk != "VP8L" && chunk != "VP8X" {
			return errors.New("WebP 图片格式头已损坏，请重新选择")
		}
		return nil

	case imgFmtBMP:
		if size < 26 || len(head) < 26 {
			return errors.New("BMP 图片已截断或不完整，请重新上传")
		}
		declaredSize := binary.LittleEndian.Uint32(head[2:6])
		if declaredSize > 0 && size < int64(declaredSize) {
			return errors.New("BMP 图片已截断或不完整，请重新上传")
		}
		width := int32(binary.LittleEndian.Uint32(head[18:22]))
		height := int32(binary.LittleEndian.Uint32(head[22:26]))
		if width <= 0 || height == 0 {
			return errors.New("BMP 图片尺寸无效，请重新选择")
		}
		return nil

	case imgFmtISOBMFF:
		if size < 16 {
			return errors.New("HEIC/AVIF 图片已截断或不完整，请重新上传")
		}
		return nil

	case imgFmtSVG:
		return nil

	default:
		if requireKnownRaster || isStrictRasterImageMimeOrExt(name, mimeType) {
			return errors.New("图片文件已损坏或格式不受支持，请重新选择")
		}
		return nil
	}
}

func hasValidPNGTrailer(tail []byte) bool {
	trimmed := trimTrailingZeros(tail, 16)
	idx := bytes.LastIndex(trimmed, []byte("IEND"))
	if idx < 0 {
		return false
	}
	// Standard PNG IEND chunk is 4-byte length (0) + "IEND" + 4-byte CRC.
	return idx+8 <= len(trimmed)
}

func hasValidJPEGTrailer(tail []byte) bool {
	trimmed := trimTrailingZeros(tail, 16)
	return bytes.LastIndex(trimmed, []byte{0xff, 0xd9}) >= 0
}

func hasValidGIFTrailer(tail []byte) bool {
	trimmed := trimTrailingZeros(tail, 16)
	trimmed = bytes.TrimRight(trimmed, " \t\r\n")
	return len(trimmed) > 0 && trimmed[len(trimmed)-1] == 0x3b
}

func trimTrailingZeros(b []byte, maxTrim int) []byte {
	end := len(b)
	trimmed := 0
	for end > 0 && trimmed < maxTrim && b[end-1] == 0 {
		end--
		trimmed++
	}
	return b[:end]
}

// validateUploadedImageFile validates an uploaded image file on disk before committing it
// to the attachment inbox.
func validateUploadedImageFile(path, name, mimeType string) error {
	if !isAnyImageMimeOrExt(name, mimeType) {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("无法打开上传图片: %w", err)
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return fmt.Errorf("无法读取图片元数据: %w", err)
	}
	return validateImageStream(f, fi.Size(), name, mimeType, isStrictRasterImageMimeOrExt(name, mimeType))
}

func decodeBase64MediaData(raw string) ([]byte, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, errors.New("图片数据为空")
	}
	if strings.HasPrefix(strings.ToLower(s), "data:") {
		if idx := strings.Index(s, ","); idx >= 0 {
			s = s[idx+1:]
		}
	}
	if strings.ContainsAny(s, "\r\n \t") {
		s = strings.Map(func(r rune) rune {
			switch r {
			case '\r', '\n', ' ', '\t':
				return -1
			default:
				return r
			}
		}, s)
	}
	if s == "" {
		return nil, errors.New("图片数据为空")
	}
	if data, err := base64.StdEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	if data, err := base64.RawStdEncoding.DecodeString(s); err == nil {
		return data, nil
	}
	return nil, errors.New("图片 Base64 编码已损坏，请重新选择后发送")
}

// validateInlineMediaImages checks inline images in SendUserCascadeMessage (media[].inlineData
// and legacy images[].base64Data) and rejects corrupt or truncated images before forwarding upstream,
// normalizing mismatched raster mimeType headers (e.g. PNG bytes labeled as image/jpeg) to match magic bytes.
func validateInlineMediaImages(rawMap map[string]interface{}) error {
	_, err := validateAndNormalizeInlineMediaImages(rawMap)
	return err
}

// validateAndNormalizeInlineMediaImages validates inline images and reports whether any
// media[].mimeType / images[].mimeType field was corrected to match detected image magic bytes.
func validateAndNormalizeInlineMediaImages(rawMap map[string]interface{}) (bool, error) {
	if rawMap == nil {
		return false, nil
	}
	modified := false
	fields := [...]struct {
		listKey string
		dataKey string
	}{
		{"media", "inlineData"},
		{"images", "base64Data"},
	}

	for _, f := range fields {
		list, ok := rawMap[f.listKey].([]interface{})
		if !ok || len(list) == 0 {
			continue
		}
		for _, item := range list {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			b64, ok := m[f.dataKey].(string)
			if !ok || strings.TrimSpace(b64) == "" {
				continue
			}
			mimeType, _ := m["mimeType"].(string)
			lowerMime := strings.ToLower(strings.TrimSpace(mimeType))
			// Non-image inline media (e.g., audio, video, PDF) is outside image integrity validation.
			if lowerMime != "" && !strings.HasPrefix(lowerMime, "image/") {
				continue
			}

			decoded, err := decodeBase64MediaData(b64)
			if err != nil {
				return modified, err
			}
			if len(decoded) == 0 {
				return modified, errors.New("图片数据为空，请重新选择")
			}

			detected := detectImageFormatFromHead(decoded)
			// Always strictly validate any payload carrying an image magic header (catches all truncated/corrupt images),
			// and validate raster-typed payloads >= 16 bytes so bogus non-image payloads cannot poison upstream turns.
			if detected != imgFmtUnknown || (len(decoded) >= minInlineStrictCheckBytes && isStrictRasterImageMimeOrExt("", lowerMime)) {
				strict := detected != imgFmtUnknown || isStrictRasterImageMimeOrExt("", lowerMime)
				if err := validateImageStream(bytes.NewReader(decoded), int64(len(decoded)), "", lowerMime, strict); err != nil {
					return modified, err
				}
			}
			if canonical := canonicalImageMime(detected); canonical != "" && lowerMime != canonical {
				m["mimeType"] = canonical
				modified = true
			}
		}
	}
	return modified, nil
}
