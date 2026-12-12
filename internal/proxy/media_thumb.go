package proxy

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/gif" // register decoders for image.Decode
	"image/jpeg"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"sync"
)

// Images sent from the mobile/web apps reach language_server as media[].inlineData, and it keeps the
// full original base64 in the trajectory step (desktop uploads only keep a small thumbnail plus the
// file uri). Every trajectory fetch, stream frame and cached session then carries megabytes of image
// data. Since the original is also saved at media[].uri (served by /api/v1/files/raw, which clients
// already prefer), we reshape such items like desktop ones: a gateway-made thumbnail plus the uri.

const (
	// inlineMediaCompactThreshold is the base64 length above which inline image data is replaced.
	inlineMediaCompactThreshold = 64 * 1024
	mediaThumbMaxDim            = 320
	mediaThumbJPEGQuality       = 70
	maxMediaThumbCacheEntries   = 128
	maxMediaDecodePixels        = 20 * 1000 * 1000 // 20 MP ceiling against decompression bombs
)

type mediaThumbFlight struct {
	done  chan struct{}
	thumb string
}

var (
	mediaThumbSem   = make(chan struct{}, 2) // Cap concurrent image decodes across goroutines
	mediaThumbCache = struct {
		sync.Mutex
		m       map[string]string // key -> base64 JPEG ("" when the image could not be decoded)
		ring    [maxMediaThumbCacheEntries]string
		head    int
		size    int
		flights map[string]*mediaThumbFlight
	}{
		m:       make(map[string]string, maxMediaThumbCacheEntries),
		flights: make(map[string]*mediaThumbFlight),
	}
)

// compactTrajectoryMedia replaces large inline image payloads in user input steps. It mutates data,
// so it must run on a freshly decoded response before it is shared.
func compactTrajectoryMedia(data *upstreamTrajectoryResp) {
	if data == nil {
		return
	}
	for i := range data.Trajectory.Steps {
		compactTrajectoryStepMedia(&data.Trajectory.Steps[i])
	}
}

// compactTrajectoryStepMedia compacts large inline image payloads inside a single step.
// Calling this per-step during streaming JSON decode keeps peak memory bounded even for
// huge trajectories containing many full-resolution mobile image uploads or browser screenshots.
func compactTrajectoryStepMedia(step *TrajectoryStep) {
	if step == nil {
		return
	}
	if ui := step.UserInput; ui != nil {
		for j := range ui.Media {
			m := &ui.Media[j]
			// Without a uri the inline data is the only copy, so it has to stay.
			if m.URI == "" || len(m.InlineData) <= inlineMediaCompactThreshold {
				continue
			}
			if m.Thumbnail == "" {
				m.Thumbnail = cachedMediaThumbnail(m.URI+"#"+strconv.Itoa(len(m.InlineData)), m.InlineData)
			}
			m.InlineData = ""
		}
		for j := range ui.Images {
			img := &ui.Images[j]
			if len(img.Base64Data) <= inlineMediaCompactThreshold {
				continue
			}
			// Legacy images carry no uri; only swap in a thumbnail when one can be made.
			b64 := img.Base64Data
			key := "img#" + strconv.Itoa(len(b64)) + "#" + b64[:64] + b64[len(b64)-64:]
			if thumb := cachedMediaThumbnail(key, b64); thumb != "" {
				img.Base64Data = thumb
				img.MimeType = "image/jpeg"
			}
		}
	}
	if shot := step.CaptureBrowserScreenshot; shot != nil && len(shot.ImageBase64) > inlineMediaCompactThreshold {
		rawB64 := shot.ImageBase64
		hadDataPrefix := false
		if strings.HasPrefix(rawB64, "data:") {
			if comma := strings.IndexByte(rawB64, ','); comma >= 0 && comma+1 < len(rawB64) {
				rawB64 = rawB64[comma+1:]
				hadDataPrefix = true
			}
		}
		if len(rawB64) > inlineMediaCompactThreshold {
			key := "shot#" + shot.ScreenshotURI + "#" + strconv.Itoa(len(rawB64)) + "#" + rawB64[:64] + rawB64[len(rawB64)-64:]
			if thumb := cachedMediaThumbnail(key, rawB64); thumb != "" {
				if hadDataPrefix {
					shot.ImageBase64 = "data:image/jpeg;base64," + thumb
				} else {
					shot.ImageBase64 = thumb
				}
			}
		}
	}
}

func cachedMediaThumbnail(key, b64 string) string {
	mediaThumbCache.Lock()
	if thumb, ok := mediaThumbCache.m[key]; ok {
		mediaThumbCache.Unlock()
		return thumb
	}
	if fl, inFlight := mediaThumbCache.flights[key]; inFlight {
		mediaThumbCache.Unlock()
		<-fl.done
		return fl.thumb
	}
	fl := &mediaThumbFlight{done: make(chan struct{})}
	mediaThumbCache.flights[key] = fl
	mediaThumbCache.Unlock()

	var thumb string
	built := false
	defer func() {
		mediaThumbCache.Lock()
		fl.thumb = thumb
		delete(mediaThumbCache.flights, key)
		if built {
			if _, exists := mediaThumbCache.m[key]; !exists {
				if mediaThumbCache.size == maxMediaThumbCacheEntries {
					evictKey := mediaThumbCache.ring[mediaThumbCache.head]
					delete(mediaThumbCache.m, evictKey)
					mediaThumbCache.ring[mediaThumbCache.head] = key
					mediaThumbCache.head = (mediaThumbCache.head + 1) % maxMediaThumbCacheEntries
				} else {
					idx := (mediaThumbCache.head + mediaThumbCache.size) % maxMediaThumbCacheEntries
					mediaThumbCache.ring[idx] = key
					mediaThumbCache.size++
				}
				mediaThumbCache.m[key] = thumb
			}
		}
		mediaThumbCache.Unlock()
		close(fl.done)
	}()

	mediaThumbSem <- struct{}{}
	func() {
		defer func() { <-mediaThumbSem }()
		thumb = makeMediaThumbnail(b64)
		built = true
	}()
	return thumb
}

func newBase64Reader(b64 string) io.Reader {
	trimmed := strings.TrimRight(b64, "\r\n\t ")
	if len(trimmed)%4 != 0 && !strings.HasSuffix(trimmed, "=") {
		return base64.NewDecoder(base64.RawStdEncoding, strings.NewReader(trimmed))
	}
	return base64.NewDecoder(base64.StdEncoding, strings.NewReader(trimmed))
}

// makeMediaThumbnail decodes a base64 image and returns a base64 JPEG no larger than
// mediaThumbMaxDim on either side, or "" if the image cannot be decoded or exceeds maxMediaDecodePixels.
func makeMediaThumbnail(b64 string) string {
	// 1. Stream header only through DecodeConfig to block decompression bombs without allocating raw []byte
	cfg, format, err := image.DecodeConfig(newBase64Reader(b64))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxMediaDecodePixels {
		return ""
	}
	orient := 1
	if format == "jpeg" {
		orient = readJPEGEXIFOrientation(newBase64Reader(b64))
	}
	// 2. Stream full image decode without intermediate raw []byte copy
	src, _, err := image.Decode(newBase64Reader(b64))
	if err != nil {
		return ""
	}
	outImg := downscaleImage(src, mediaThumbMaxDim)
	if orient > 1 && orient <= 8 {
		outImg = applyEXIFOrientation(outImg, orient)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, outImg, &jpeg.Options{Quality: mediaThumbJPEGQuality}); err != nil {
		return ""
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

// downscaleImage fits src into maxDim×maxDim using area-averaging and alpha-over-white compositing.
func downscaleImage(src image.Image, maxDim int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 {
		return src
	}
	dw, dh := sw, sh
	if sw > maxDim || sh > maxDim {
		if sw >= sh {
			dw, dh = maxDim, sh*maxDim/sw
		} else {
			dw, dh = sw*maxDim/sh, maxDim
		}
	}
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	return downscaleImageArea(src, dw, dh)
}
