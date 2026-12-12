package proxy

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"strings"
	"sync"
	"time"
)

type imagePreviewMode string

const (
	imagePreviewNone  imagePreviewMode = ""
	imagePreviewThumb imagePreviewMode = "thumb"
	imagePreviewFull  imagePreviewMode = "hd"
)

type imagePreviewSpec struct {
	maxLongSide         int
	tallRatioThreshold  float64
	tallMaxShortSide    int
	maxTotalPixels      int64
	passThroughMaxBytes int64
	primaryQuality      int
	fallbackQuality     int
	softMaxBytes        int
}

var imagePreviewSpecs = map[imagePreviewMode]imagePreviewSpec{
	imagePreviewThumb: {
		maxLongSide:         720,
		tallRatioThreshold:  2.5,
		tallMaxShortSide:    480,
		maxTotalPixels:      1_200_000,
		passThroughMaxBytes: 80 * 1024,
		primaryQuality:      78,
		fallbackQuality:     68,
		softMaxBytes:        140 * 1024,
	},
	imagePreviewFull: {
		maxLongSide:         1600,
		tallRatioThreshold:  2.5,
		tallMaxShortSide:    1080,
		maxTotalPixels:      4_000_000,
		passThroughMaxBytes: 350 * 1024,
		primaryQuality:      82,
		fallbackQuality:     72,
		softMaxBytes:        500 * 1024,
	},
}

const (
	maxPreviewSourceBytes   = 30 * 1024 * 1024 // 30 MiB ceiling before falling back to passthrough
	maxPreviewDecodePixels  = 36 * 1000 * 1000 // 36 MP ceiling against decompression bombs
	maxPreviewCacheEntries  = 96
	maxPreviewCacheBytes    = 24 * 1024 * 1024 // 24 MiB total RAM budget for preview cache
	maxPreviewCacheItemSize = 1 * 1024 * 1024  // do not cache unusually huge single items
)

var mediaPreviewIdleTTL = 10 * time.Minute

type mediaPreviewEntry struct {
	data        []byte
	passthrough bool
	lastAccess  time.Time
}

type mediaPreviewFlight struct {
	done  chan struct{}
	entry mediaPreviewEntry
}

var mediaPreviewCache = struct {
	sync.Mutex
	m          map[string]mediaPreviewEntry
	order      []string
	totalBytes int
	flights    map[string]*mediaPreviewFlight
}{
	m:       make(map[string]mediaPreviewEntry, maxPreviewCacheEntries),
	flights: make(map[string]*mediaPreviewFlight),
}

// parseImagePreviewMode maps client query values to a fixed allowlisted preview tier.
// Unknown values return imagePreviewNone so arbitrary query strings cannot bust cache or DoS CPU.
func parseImagePreviewMode(raw string) imagePreviewMode {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "thumb", "bubble":
		return imagePreviewThumb
	case "1", "true", "hd", "full", "preview":
		return imagePreviewFull
	default:
		return imagePreviewNone
	}
}

func isTranscodablePreviewExt(ext string) bool {
	switch strings.ToLower(ext) {
	case ".jpg", ".jpeg", ".png", ".gif":
		return true
	default:
		return false
	}
}

// computePreviewDimensions returns target (dw, dh) never upscaling src.
// Normal aspect ratios fit within maxLongSide; very tall/wide screenshots (ratio > 2.5)
// preserve readability by capping the short side plus a total pixel budget.
func computePreviewDimensions(sw, sh int, spec imagePreviewSpec) (int, int) {
	if sw <= 0 || sh <= 0 {
		return sw, sh
	}
	shortSide := sw
	longSide := sh
	if sw > sh {
		shortSide = sh
		longSide = sw
	}

	var scale float64 = 1.0
	if float64(longSide)/float64(shortSide) <= spec.tallRatioThreshold {
		if longSide > spec.maxLongSide {
			scale = float64(spec.maxLongSide) / float64(longSide)
		}
	} else {
		if shortSide > spec.tallMaxShortSide {
			scale = float64(spec.tallMaxShortSide) / float64(shortSide)
		}
		scaledPixels := float64(sw) * scale * float64(sh) * scale
		if spec.maxTotalPixels > 0 && scaledPixels > float64(spec.maxTotalPixels) {
			scale = math.Sqrt(float64(spec.maxTotalPixels) / (float64(sw) * float64(sh)))
		}
	}
	if scale >= 1.0 {
		return sw, sh
	}
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	if dw > sw {
		dw = sw
	}
	if dh > sh {
		dh = sh
	}
	return dw, dh
}

// getOrBuildImagePreview returns transcoded JPEG preview bytes for a local image file,
// or (nil, false) when the caller should transparently serve the original file instead.
func getOrBuildImagePreview(filePath, ext string, fi os.FileInfo, f *os.File, mode imagePreviewMode) ([]byte, bool) {
	spec, ok := imagePreviewSpecs[mode]
	if !ok || !isTranscodablePreviewExt(ext) {
		return nil, false
	}
	if fi.Size() <= 0 || fi.Size() > maxPreviewSourceBytes {
		return nil, false
	}

	cacheKey := fmt.Sprintf("%s|%d|%d|%s", filePath, fi.ModTime().UnixNano(), fi.Size(), mode)

	mediaPreviewCache.Lock()
	if entry, hit := mediaPreviewCache.m[cacheKey]; hit {
		entry.lastAccess = time.Now()
		mediaPreviewCache.m[cacheKey] = entry
		mediaPreviewCache.Unlock()
		if entry.passthrough || len(entry.data) == 0 {
			return nil, false
		}
		return entry.data, true
	}
	if fl, inFlight := mediaPreviewCache.flights[cacheKey]; inFlight {
		mediaPreviewCache.Unlock()
		<-fl.done
		if fl.entry.passthrough || len(fl.entry.data) == 0 {
			return nil, false
		}
		return fl.entry.data, true
	}
	fl := &mediaPreviewFlight{done: make(chan struct{})}
	mediaPreviewCache.flights[cacheKey] = fl
	mediaPreviewCache.Unlock()

	var entry mediaPreviewEntry
	built := false
	defer func() {
		mediaPreviewCache.Lock()
		if built {
			fl.entry = entry
			if entry.passthrough || (len(entry.data) > 0 && len(entry.data) <= maxPreviewCacheItemSize) {
				putPreviewCacheLocked(cacheKey, entry)
			}
		} else {
			fl.entry = mediaPreviewEntry{passthrough: true}
		}
		delete(mediaPreviewCache.flights, cacheKey)
		mediaPreviewCache.Unlock()
		close(fl.done)
	}()

	mediaThumbSem <- struct{}{}
	func() {
		defer func() { <-mediaThumbSem }()
		entry = buildImagePreviewFromFile(ext, fi.Size(), f, spec)
		built = true
	}()

	if entry.passthrough || len(entry.data) == 0 {
		return nil, false
	}
	return entry.data, true
}

func putPreviewCacheLocked(key string, entry mediaPreviewEntry) {
	if _, exists := mediaPreviewCache.m[key]; exists {
		return
	}
	itemSize := len(entry.data)
	for len(mediaPreviewCache.order) >= maxPreviewCacheEntries ||
		(mediaPreviewCache.totalBytes+itemSize > maxPreviewCacheBytes && len(mediaPreviewCache.order) > 0) {
		evictKey := mediaPreviewCache.order[0]
		mediaPreviewCache.order = mediaPreviewCache.order[1:]
		if old, ok := mediaPreviewCache.m[evictKey]; ok {
			mediaPreviewCache.totalBytes -= len(old.data)
			delete(mediaPreviewCache.m, evictKey)
		}
	}
	entry.lastAccess = time.Now()
	mediaPreviewCache.m[key] = entry
	mediaPreviewCache.order = append(mediaPreviewCache.order, key)
	mediaPreviewCache.totalBytes += itemSize
}

// SweepMediaPreviewCache evicts transcoded image previews untouched for >= mediaPreviewIdleTTL.
func SweepMediaPreviewCache(now time.Time) int {
	if mediaPreviewIdleTTL <= 0 {
		return 0
	}
	if now.IsZero() {
		now = time.Now()
	}
	mediaPreviewCache.Lock()
	defer mediaPreviewCache.Unlock()
	if len(mediaPreviewCache.m) == 0 {
		return 0
	}
	removed := 0
	kept := mediaPreviewCache.order[:0]
	for _, key := range mediaPreviewCache.order {
		ent, ok := mediaPreviewCache.m[key]
		if !ok {
			continue
		}
		if !ent.lastAccess.IsZero() && now.Sub(ent.lastAccess) >= mediaPreviewIdleTTL {
			mediaPreviewCache.totalBytes -= len(ent.data)
			delete(mediaPreviewCache.m, key)
			removed++
			continue
		}
		kept = append(kept, key)
	}
	if removed > 0 {
		if len(kept) == 0 {
			mediaPreviewCache.order = nil
			mediaPreviewCache.totalBytes = 0
		} else {
			newOrder := make([]string, len(kept))
			copy(newOrder, kept)
			mediaPreviewCache.order = newOrder
			if mediaPreviewCache.totalBytes < 0 {
				mediaPreviewCache.totalBytes = 0
			}
		}
	}
	return removed
}

func buildImagePreviewFromFile(ext string, fileSize int64, f *os.File, spec imagePreviewSpec) mediaPreviewEntry {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return mediaPreviewEntry{passthrough: true}
	}

	// 1. Decode image header only to verify dimensions and guard against decompression bombs.
	cfg, format, err := image.DecodeConfig(f)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxPreviewDecodePixels {
		return mediaPreviewEntry{passthrough: true}
	}

	// 2. Preserve animated GIFs untouched.
	if format == "gif" || strings.EqualFold(ext, ".gif") {
		if _, err := f.Seek(0, io.SeekStart); err != nil || isAnimatedGIF(f) {
			return mediaPreviewEntry{passthrough: true}
		}
	}

	// 3. Read EXIF orientation for JPEG files so rotated photos stay upright after re-encoding.
	orient := 1
	if format == "jpeg" || strings.EqualFold(ext, ".jpg") || strings.EqualFold(ext, ".jpeg") {
		if _, err := f.Seek(0, io.SeekStart); err == nil {
			orient = readJPEGEXIFOrientation(f)
		}
	}

	effW, effH := cfg.Width, cfg.Height
	if orient >= 5 && orient <= 8 {
		effW, effH = effH, effW
	}
	dw, dh := computePreviewDimensions(effW, effH, spec)

	// 4. Small already-within-bounds images pass through with zero re-encoding loss or CPU cost.
	if fileSize <= spec.passThroughMaxBytes && dw == effW && dh == effH {
		return mediaPreviewEntry{passthrough: true}
	}

	// 5. Decode full image.
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return mediaPreviewEntry{passthrough: true}
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return mediaPreviewEntry{passthrough: true}
	}
	// Downscale directly on decoded *image.YCbCr before EXIF rotation so rotated phone photos
	// avoid allocating and rotating a full-resolution RGBA buffer (50x-100x less RAM & CPU).
	preW, preH := dw, dh
	if orient >= 5 && orient <= 8 {
		preW, preH = dh, dw
	}
	outImg := downscaleImageArea(src, preW, preH)
	if orient > 1 && orient <= 8 {
		outImg = applyEXIFOrientation(outImg, orient)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, outImg, &jpeg.Options{Quality: spec.primaryQuality}); err != nil {
		return mediaPreviewEntry{passthrough: true}
	}
	if spec.softMaxBytes > 0 && buf.Len() > spec.softMaxBytes && spec.fallbackQuality > 0 && spec.fallbackQuality < spec.primaryQuality {
		var smaller bytes.Buffer
		if err := jpeg.Encode(&smaller, outImg, &jpeg.Options{Quality: spec.fallbackQuality}); err == nil && smaller.Len() < buf.Len() {
			buf = smaller
		}
	}

	// If re-encoding did not resize and didn't meaningfully shrink the file, serve original instead.
	if dw == effW && dh == effH && int64(buf.Len()) >= fileSize {
		return mediaPreviewEntry{passthrough: true}
	}

	out := make([]byte, buf.Len())
	copy(out, buf.Bytes())
	return mediaPreviewEntry{data: out}
}

type areaSpan struct {
	start, end int
	wFirst     float32
	wLast      float32
	invTotal   float32
}

// flattenSameSize copies src into an opaque RGBA image of identical dimensions,
// compositing alpha onto white with concrete pixel-buffer fast paths to avoid
// per-pixel image.Image interface dispatch.
func flattenSameSize(src image.Image, b image.Rectangle, sw, sh int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, sw, sh))
	dstPix := dst.Pix
	dstStride := dst.Stride

	switch img := src.(type) {
	case *image.YCbCr:
		ratio := img.SubsampleRatio
		evenMinX := b.Min.X%2 == 0
		for y := 0; y < sh; y++ {
			sy := b.Min.Y + y
			rowOff := y * dstStride
			yRow := img.Y[img.YOffset(b.Min.X, sy):]
			switch {
			case ratio == image.YCbCrSubsampleRatio444 || ratio == image.YCbCrSubsampleRatio440:
				cBase := img.COffset(b.Min.X, sy)
				cbRow := img.Cb[cBase:]
				crRow := img.Cr[cBase:]
				for x := 0; x < sw; x++ {
					r, g, bl := color.YCbCrToRGB(yRow[x], cbRow[x], crRow[x])
					i := rowOff + x*4
					dstPix[i+0] = r
					dstPix[i+1] = g
					dstPix[i+2] = bl
					dstPix[i+3] = 255
				}
			case evenMinX && (ratio == image.YCbCrSubsampleRatio420 || ratio == image.YCbCrSubsampleRatio422):
				cBase := img.COffset(b.Min.X, sy)
				cbRow := img.Cb[cBase:]
				crRow := img.Cr[cBase:]
				for x := 0; x < sw; x++ {
					cx := x >> 1
					r, g, bl := color.YCbCrToRGB(yRow[x], cbRow[cx], crRow[cx])
					i := rowOff + x*4
					dstPix[i+0] = r
					dstPix[i+1] = g
					dstPix[i+2] = bl
					dstPix[i+3] = 255
				}
			default:
				for x := 0; x < sw; x++ {
					ci := img.COffset(b.Min.X+x, sy)
					r, g, bl := color.YCbCrToRGB(yRow[x], img.Cb[ci], img.Cr[ci])
					i := rowOff + x*4
					dstPix[i+0] = r
					dstPix[i+1] = g
					dstPix[i+2] = bl
					dstPix[i+3] = 255
				}
			}
		}
		return dst

	case *image.RGBA:
		for y := 0; y < sh; y++ {
			srcRow := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):]
			dstRow := dstPix[y*dstStride:]
			for x := 0; x < sw; x++ {
				i := x * 4
				r, g, bl, a := srcRow[i+0], srcRow[i+1], srcRow[i+2], srcRow[i+3]
				if a == 255 {
					dstRow[i+0] = r
					dstRow[i+1] = g
					dstRow[i+2] = bl
					dstRow[i+3] = 255
				} else {
					invA := uint32(255 - a)
					dstRow[i+0] = uint8(min(uint32(r)+invA, 255))
					dstRow[i+1] = uint8(min(uint32(g)+invA, 255))
					dstRow[i+2] = uint8(min(uint32(bl)+invA, 255))
					dstRow[i+3] = 255
				}
			}
		}
		return dst

	case *image.NRGBA:
		for y := 0; y < sh; y++ {
			srcRow := img.Pix[img.PixOffset(b.Min.X, b.Min.Y+y):]
			dstRow := dstPix[y*dstStride:]
			for x := 0; x < sw; x++ {
				i := x * 4
				a := srcRow[i+3]
				if a == 255 {
					dstRow[i+0] = srcRow[i+0]
					dstRow[i+1] = srcRow[i+1]
					dstRow[i+2] = srcRow[i+2]
					dstRow[i+3] = 255
				} else if a == 0 {
					dstRow[i+0] = 255
					dstRow[i+1] = 255
					dstRow[i+2] = 255
					dstRow[i+3] = 255
				} else {
					au := uint32(a)
					inv := (255 - au) * 255
					dstRow[i+0] = uint8((uint32(srcRow[i+0])*au + inv + 127) / 255)
					dstRow[i+1] = uint8((uint32(srcRow[i+1])*au + inv + 127) / 255)
					dstRow[i+2] = uint8((uint32(srcRow[i+2])*au + inv + 127) / 255)
					dstRow[i+3] = 255
				}
			}
		}
		return dst

	default:
		for y := 0; y < sh; y++ {
			rowOff := y * dstStride
			sy := b.Min.Y + y
			for x := 0; x < sw; x++ {
				r, g, bl, a := src.At(b.Min.X+x, sy).RGBA()
				invA := uint32(0xffff) - a
				i := rowOff + x*4
				dstPix[i+0] = uint8(min(r+invA, uint32(0xffff)) >> 8)
				dstPix[i+1] = uint8(min(g+invA, uint32(0xffff)) >> 8)
				dstPix[i+2] = uint8(min(bl+invA, uint32(0xffff)) >> 8)
				dstPix[i+3] = 255
			}
		}
		return dst
	}
}

// horizBoxFilterRow horizontally box-filters a single source row sy into dstRow (len == dw*3, 0..255 scale)
// using concrete *image.YCbCr / *image.RGBA / *image.NRGBA fast paths.
func horizBoxFilterRow(src image.Image, b image.Rectangle, sy int, xSpans []areaSpan, dstRow []float32) {
	switch img := src.(type) {
	case *image.YCbCr:
		ratio := img.SubsampleRatio
		yRow := img.Y[img.YOffset(b.Min.X, sy):]
		evenMinX := b.Min.X%2 == 0
		switch {
		case ratio == image.YCbCrSubsampleRatio444 || ratio == image.YCbCrSubsampleRatio440:
			cBase := img.COffset(b.Min.X, sy)
			cbRow := img.Cb[cBase:]
			crRow := img.Cr[cBase:]
			for dx, sp := range xSpans {
				r, g, bl := color.YCbCrToRGB(yRow[sp.start], cbRow[sp.start], crRow[sp.start])
				sr := float32(r) * sp.wFirst
				sg := float32(g) * sp.wFirst
				sb := float32(bl) * sp.wFirst
				if sp.end > sp.start {
					for sx := sp.start + 1; sx < sp.end; sx++ {
						r, g, bl = color.YCbCrToRGB(yRow[sx], cbRow[sx], crRow[sx])
						sr += float32(r)
						sg += float32(g)
						sb += float32(bl)
					}
					r, g, bl = color.YCbCrToRGB(yRow[sp.end], cbRow[sp.end], crRow[sp.end])
					sr += float32(r) * sp.wLast
					sg += float32(g) * sp.wLast
					sb += float32(bl) * sp.wLast
				}
				off := dx * 3
				dstRow[off+0] = sr * sp.invTotal
				dstRow[off+1] = sg * sp.invTotal
				dstRow[off+2] = sb * sp.invTotal
			}
		case evenMinX && (ratio == image.YCbCrSubsampleRatio420 || ratio == image.YCbCrSubsampleRatio422):
			cBase := img.COffset(b.Min.X, sy)
			cbRow := img.Cb[cBase:]
			crRow := img.Cr[cBase:]
			for dx, sp := range xSpans {
				c0 := sp.start >> 1
				r, g, bl := color.YCbCrToRGB(yRow[sp.start], cbRow[c0], crRow[c0])
				sr := float32(r) * sp.wFirst
				sg := float32(g) * sp.wFirst
				sb := float32(bl) * sp.wFirst
				if sp.end > sp.start {
					for sx := sp.start + 1; sx < sp.end; sx++ {
						cx := sx >> 1
						r, g, bl = color.YCbCrToRGB(yRow[sx], cbRow[cx], crRow[cx])
						sr += float32(r)
						sg += float32(g)
						sb += float32(bl)
					}
					ce := sp.end >> 1
					r, g, bl = color.YCbCrToRGB(yRow[sp.end], cbRow[ce], crRow[ce])
					sr += float32(r) * sp.wLast
					sg += float32(g) * sp.wLast
					sb += float32(bl) * sp.wLast
				}
				off := dx * 3
				dstRow[off+0] = sr * sp.invTotal
				dstRow[off+1] = sg * sp.invTotal
				dstRow[off+2] = sb * sp.invTotal
			}
		default:
			for dx, sp := range xSpans {
				ci := img.COffset(b.Min.X+sp.start, sy)
				r, g, bl := color.YCbCrToRGB(yRow[sp.start], img.Cb[ci], img.Cr[ci])
				sr := float32(r) * sp.wFirst
				sg := float32(g) * sp.wFirst
				sb := float32(bl) * sp.wFirst
				if sp.end > sp.start {
					for sx := sp.start + 1; sx < sp.end; sx++ {
						ci = img.COffset(b.Min.X+sx, sy)
						r, g, bl = color.YCbCrToRGB(yRow[sx], img.Cb[ci], img.Cr[ci])
						sr += float32(r)
						sg += float32(g)
						sb += float32(bl)
					}
					ci = img.COffset(b.Min.X+sp.end, sy)
					r, g, bl = color.YCbCrToRGB(yRow[sp.end], img.Cb[ci], img.Cr[ci])
					sr += float32(r) * sp.wLast
					sg += float32(g) * sp.wLast
					sb += float32(bl) * sp.wLast
				}
				off := dx * 3
				dstRow[off+0] = sr * sp.invTotal
				dstRow[off+1] = sg * sp.invTotal
				dstRow[off+2] = sb * sp.invTotal
			}
		}

	case *image.RGBA:
		srcRow := img.Pix[img.PixOffset(b.Min.X, sy):]
		sampleRGBA := func(sx int) (float32, float32, float32) {
			i := sx * 4
			a := srcRow[i+3]
			if a == 255 {
				return float32(srcRow[i+0]), float32(srcRow[i+1]), float32(srcRow[i+2])
			}
			invA := uint32(255 - a)
			return float32(min(uint32(srcRow[i+0])+invA, 255)),
				float32(min(uint32(srcRow[i+1])+invA, 255)),
				float32(min(uint32(srcRow[i+2])+invA, 255))
		}
		for dx, sp := range xSpans {
			r, g, bl := sampleRGBA(sp.start)
			sr, sg, sb := r*sp.wFirst, g*sp.wFirst, bl*sp.wFirst
			if sp.end > sp.start {
				for sx := sp.start + 1; sx < sp.end; sx++ {
					r, g, bl = sampleRGBA(sx)
					sr += r
					sg += g
					sb += bl
				}
				r, g, bl = sampleRGBA(sp.end)
				sr += r * sp.wLast
				sg += g * sp.wLast
				sb += bl * sp.wLast
			}
			off := dx * 3
			dstRow[off+0] = sr * sp.invTotal
			dstRow[off+1] = sg * sp.invTotal
			dstRow[off+2] = sb * sp.invTotal
		}

	case *image.NRGBA:
		srcRow := img.Pix[img.PixOffset(b.Min.X, sy):]
		const inv255 = float32(1.0 / 255.0)
		sampleNRGBA := func(sx int) (float32, float32, float32) {
			i := sx * 4
			a := srcRow[i+3]
			if a == 255 {
				return float32(srcRow[i+0]), float32(srcRow[i+1]), float32(srcRow[i+2])
			}
			if a == 0 {
				return 255, 255, 255
			}
			af := float32(a) * inv255
			inv := 255.0 - float32(a)
			return float32(srcRow[i+0])*af + inv,
				float32(srcRow[i+1])*af + inv,
				float32(srcRow[i+2])*af + inv
		}
		for dx, sp := range xSpans {
			r, g, bl := sampleNRGBA(sp.start)
			sr, sg, sb := r*sp.wFirst, g*sp.wFirst, bl*sp.wFirst
			if sp.end > sp.start {
				for sx := sp.start + 1; sx < sp.end; sx++ {
					r, g, bl = sampleNRGBA(sx)
					sr += r
					sg += g
					sb += bl
				}
				r, g, bl = sampleNRGBA(sp.end)
				sr += r * sp.wLast
				sg += g * sp.wLast
				sb += bl * sp.wLast
			}
			off := dx * 3
			dstRow[off+0] = sr * sp.invTotal
			dstRow[off+1] = sg * sp.invTotal
			dstRow[off+2] = sb * sp.invTotal
		}

	default:
		const inv257 = float32(1.0 / 257.0)
		sampleAny := func(sx int) (float32, float32, float32) {
			r, g, bl, a := src.At(b.Min.X+sx, sy).RGBA()
			invA := uint32(0xffff) - a
			return float32(min(r+invA, uint32(0xffff))) * inv257,
				float32(min(g+invA, uint32(0xffff))) * inv257,
				float32(min(bl+invA, uint32(0xffff))) * inv257
		}
		for dx, sp := range xSpans {
			r, g, bl := sampleAny(sp.start)
			sr, sg, sb := r*sp.wFirst, g*sp.wFirst, bl*sp.wFirst
			if sp.end > sp.start {
				for sx := sp.start + 1; sx < sp.end; sx++ {
					r, g, bl = sampleAny(sx)
					sr += r
					sg += g
					sb += bl
				}
				r, g, bl = sampleAny(sp.end)
				sr += r * sp.wLast
				sg += g * sp.wLast
				sb += bl * sp.wLast
			}
			off := dx * 3
			dstRow[off+0] = sr * sp.invTotal
			dstRow[off+1] = sg * sp.invTotal
			dstRow[off+2] = sb * sp.invTotal
		}
	}
}

// downscaleImageArea resizes src to dw×dh using a separable area-averaging box filter
// with concrete pixel-buffer fast paths (*image.YCbCr/*image.RGBA/*image.NRGBA) and an
// O(dw) streaming row accumulator, compositing alpha onto an opaque white background.
func downscaleImageArea(src image.Image, dw, dh int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}
	if dw <= 0 {
		dw = 1
	}
	if dh <= 0 {
		dh = 1
	}

	// Fast path: same dimensions — only flatten alpha onto white into RGBA.
	if dw == sw && dh == sh {
		return flattenSameSize(src, b, sw, sh)
	}

	xScale := float64(sw) / float64(dw)
	xSpans := make([]areaSpan, dw)
	for dx := 0; dx < dw; dx++ {
		left := float64(dx) * xScale
		right := float64(dx+1) * xScale
		s := int(math.Floor(left))
		e := int(math.Ceil(right)) - 1
		if s < 0 {
			s = 0
		}
		if e >= sw {
			e = sw - 1
		}
		if e < s {
			e = s
		}
		wFirst := float32(float64(s+1) - left)
		wLast := float32(right - float64(e))
		if s == e {
			wFirst = float32(right - left)
			wLast = 0
		}
		total := float32(right - left)
		if total <= 0 {
			total = 1
		}
		xSpans[dx] = areaSpan{start: s, end: e, wFirst: wFirst, wLast: wLast, invTotal: 1.0 / total}
	}

	// O(dw) streaming row accumulator: each source row is horizontally filtered at most once
	// via the 1-row boundary cache (cachedSY), avoiding the sh*dw*3 intermediate matrix.
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	pix := dst.Pix
	stride := dst.Stride
	yScale := float64(sh) / float64(dh)

	rowBuf := make([]float32, dw*3)
	acc := make([]float32, dw*3)
	cachedSY := -1

	for dy := 0; dy < dh; dy++ {
		top := float64(dy) * yScale
		bottom := float64(dy+1) * yScale
		s := int(math.Floor(top))
		e := int(math.Ceil(bottom)) - 1
		if s < 0 {
			s = 0
		}
		if e >= sh {
			e = sh - 1
		}
		if e < s {
			e = s
		}
		wFirst := float32(float64(s+1) - top)
		wLast := float32(bottom - float64(e))
		if s == e {
			wFirst = float32(bottom - top)
			wLast = 0
		}
		total := float32(bottom - top)
		if total <= 0 {
			total = 1
		}
		invTotal := 1.0 / total
		clear(acc)

		for sy := s; sy <= e; sy++ {
			if sy != cachedSY {
				horizBoxFilterRow(src, b, b.Min.Y+sy, xSpans, rowBuf)
				cachedSY = sy
			}
			wy := float32(1.0)
			if sy == s {
				wy = wFirst
			} else if sy == e {
				wy = wLast
			}
			if wy == 1.0 {
				for k := range acc {
					acc[k] += rowBuf[k]
				}
			} else {
				for k := range acc {
					acc[k] += rowBuf[k] * wy
				}
			}
		}

		rowOff := dy * stride
		for dx := 0; dx < dw; dx++ {
			off := dx * 3
			i := rowOff + dx*4
			pix[i+0] = clampUint8(acc[off+0] * invTotal)
			pix[i+1] = clampUint8(acc[off+1] * invTotal)
			pix[i+2] = clampUint8(acc[off+2] * invTotal)
			pix[i+3] = 255
		}
	}
	return dst
}

func clampUint8(v float32) uint8 {
	x := int(v + 0.5)
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return uint8(x)
}

// isAnimatedGIF scans GIF block headers without decoding pixels and returns true if >=2 image frames exist.
func isAnimatedGIF(r io.Reader) bool {
	br := bufio.NewReader(io.LimitReader(r, 8*1024*1024))
	var header [13]byte
	if _, err := io.ReadFull(br, header[:]); err != nil {
		return false
	}
	if !bytes.HasPrefix(header[:6], []byte("GIF87a")) && !bytes.HasPrefix(header[:6], []byte("GIF89a")) {
		return false
	}
	packed := header[10]
	if packed&0x80 != 0 {
		gctSize := 3 * (1 << ((packed & 0x07) + 1))
		if _, err := io.CopyN(io.Discard, br, int64(gctSize)); err != nil {
			return false
		}
	}

	frames := 0
	for {
		b, err := br.ReadByte()
		if err != nil || b == 0x3B { // Trailer
			return false
		}
		switch b {
		case 0x2C: // Image Descriptor
			frames++
			if frames > 1 {
				return true
			}
			var desc [9]byte
			if _, err := io.ReadFull(br, desc[:]); err != nil {
				return false
			}
			if desc[8]&0x80 != 0 {
				lctSize := 3 * (1 << ((desc[8] & 0x07) + 1))
				if _, err := io.CopyN(io.Discard, br, int64(lctSize)); err != nil {
					return false
				}
			}
			// LZW minimum code size byte
			if _, err := br.ReadByte(); err != nil {
				return false
			}
			if !skipGIFSubBlocks(br) {
				return false
			}
		case 0x21: // Extension block
			if _, err := br.ReadByte(); err != nil { // label
				return false
			}
			if !skipGIFSubBlocks(br) {
				return false
			}
		default:
			return false
		}
	}
}

func skipGIFSubBlocks(br *bufio.Reader) bool {
	for {
		n, err := br.ReadByte()
		if err != nil {
			return false
		}
		if n == 0 {
			return true
		}
		if _, err := io.CopyN(io.Discard, br, int64(n)); err != nil {
			return false
		}
	}
}

// readJPEGEXIFOrientation parses the EXIF Orientation tag (1..8) from JPEG APP1 metadata.
// Returns 1 when absent or unreadable.
func readJPEGEXIFOrientation(r io.Reader) int {
	br := bufio.NewReader(io.LimitReader(r, 128*1024))
	var soi [2]byte
	if _, err := io.ReadFull(br, soi[:]); err != nil || soi[0] != 0xFF || soi[1] != 0xD8 {
		return 1
	}

	for i := 0; i < 64; i++ {
		b, err := br.ReadByte()
		if err != nil {
			return 1
		}
		for b != 0xFF {
			b, err = br.ReadByte()
			if err != nil {
				return 1
			}
		}
		marker, err := br.ReadByte()
		for err == nil && marker == 0xFF {
			marker, err = br.ReadByte()
		}
		if err != nil || marker == 0xDA || marker == 0xD9 { // SOS or EOI
			return 1
		}
		if marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		var lenBuf [2]byte
		if _, err := io.ReadFull(br, lenBuf[:]); err != nil {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(lenBuf[:]))
		if segLen < 2 {
			return 1
		}
		payloadLen := segLen - 2
		if marker == 0xE1 && payloadLen >= 14 {
			payload := make([]byte, payloadLen)
			if _, err := io.ReadFull(br, payload); err != nil {
				return 1
			}
			if bytes.HasPrefix(payload, []byte("Exif\x00\x00")) {
				return parseTIFFOrientation(payload[6:])
			}
			continue
		}
		if _, err := io.CopyN(io.Discard, br, int64(payloadLen)); err != nil {
			return 1
		}
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch {
	case tiff[0] == 'I' && tiff[1] == 'I':
		bo = binary.LittleEndian
	case tiff[0] == 'M' && tiff[1] == 'M':
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 0x002A {
		return 1
	}
	ifdOff := int(bo.Uint32(tiff[4:8]))
	if ifdOff < 8 || ifdOff+2 > len(tiff) {
		return 1
	}
	numEntries := int(bo.Uint16(tiff[ifdOff : ifdOff+2]))
	pos := ifdOff + 2
	for i := 0; i < numEntries; i++ {
		if pos+12 > len(tiff) {
			break
		}
		tag := bo.Uint16(tiff[pos : pos+2])
		if tag == 0x0112 { // Orientation
			val := int(bo.Uint16(tiff[pos+8 : pos+10]))
			if val >= 1 && val <= 8 {
				return val
			}
			return 1
		}
		pos += 12
	}
	return 1
}

// applyEXIFOrientation rotates/flips src according to EXIF Orientation values 2..8.
func applyEXIFOrientation(src image.Image, orient int) image.Image {
	if orient <= 1 || orient > 8 {
		return src
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	dw, dh := w, h
	if orient >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if rgba, ok := src.(*image.RGBA); ok {
		srcPix := rgba.Pix
		dstPix := dst.Pix
		dstStride := dst.Stride
		for y := 0; y < h; y++ {
			srcRow := srcPix[rgba.PixOffset(b.Min.X, b.Min.Y+y):]
			for x := 0; x < w; x++ {
				var dx, dy int
				switch orient {
				case 2:
					dx, dy = w-1-x, y
				case 3:
					dx, dy = w-1-x, h-1-y
				case 4:
					dx, dy = x, h-1-y
				case 5:
					dx, dy = y, x
				case 6:
					dx, dy = h-1-y, x
				case 7:
					dx, dy = h-1-y, w-1-x
				case 8:
					dx, dy = y, w-1-x
				}
				si := x * 4
				di := dy*dstStride + dx*4
				dstPix[di+0] = srcRow[si+0]
				dstPix[di+1] = srcRow[si+1]
				dstPix[di+2] = srcRow[si+2]
				dstPix[di+3] = srcRow[si+3]
			}
		}
		return dst
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := src.At(b.Min.X+x, b.Min.Y+y)
			var dx, dy int
			switch orient {
			case 2: // flip horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // flip vertical
				dx, dy = x, h-1-y
			case 5: // transpose
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // transverse
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, c)
		}
	}
	return dst
}

// resetMediaPreviewCacheForTest clears cached preview entries in tests.
func resetMediaPreviewCacheForTest() {
	mediaPreviewCache.Lock()
	mediaPreviewCache.m = make(map[string]mediaPreviewEntry, maxPreviewCacheEntries)
	mediaPreviewCache.order = nil
	mediaPreviewCache.totalBytes = 0
	mediaPreviewCache.flights = make(map[string]*mediaPreviewFlight)
	mediaPreviewCache.Unlock()
}
