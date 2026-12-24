package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/procutil"
)

const (
	videoOptMaxShortSide    = 720
	videoOptTargetFPS       = 24
	videoOptFPSThreshold    = 30.5
	videoOptSizeThreshold   = 4 * 1024 * 1024 // 4 MiB
	videoOptBitrateThresh   = 2_500_000       // 2.5 Mbps
	videoOptBytesPerSecCap  = 350_000         // ~2.8 Mbps fallback when stream bitrate is missing
	videoOptMaxDurationSec  = 600             // skip >10 min videos to avoid spending transcode budget
	videoOptProbeTimeout    = 3 * time.Second
	videoOptTranscodeCap    = 25 * time.Second
	videoOptMaxConcurrency  = 2
)

type videoProbeMeta struct {
	Width    int
	Height   int
	FPS      float64
	BitRate  int64
	Duration float64
	Codec    string
}

var (
	ffmpegLookupOnce sync.Once
	cachedFFmpegPath string
	cachedFFprobePath string

	videoOptSem = make(chan struct{}, videoOptMaxConcurrency)

	// Test hooks (nil in production).
	videoOptimizeTestHook func(ctx context.Context, srcPath, dstPath string, origSize int64) (outPath string, outMime string, optimized bool)
)

func lookupFFmpegTools() (ffmpegPath, ffprobePath string) {
	ffmpegLookupOnce.Do(func() {
		if p, err := exec.LookPath("ffmpeg"); err == nil {
			cachedFFmpegPath = p
		}
		if p, err := exec.LookPath("ffprobe"); err == nil {
			cachedFFprobePath = p
		}
	})
	return cachedFFmpegPath, cachedFFprobePath
}

func isVideoOptimizeDisabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("MGY_DISABLE_VIDEO_OPTIMIZE")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func isVideoMimeType(mimeType string) bool {
	base := strings.ToLower(strings.TrimSpace(mimeType))
	if semi := strings.IndexByte(base, ';'); semi >= 0 {
		base = strings.TrimSpace(base[:semi])
	}
	return strings.HasPrefix(base, "video/")
}

// shouldOptimizeStagedVideo decides whether a staged video copy should be downsampled
// before handing it to Antigravity language_server so cloud video understanding completes
// in seconds instead of blocking SendUserCascadeMessage for 1-2+ minutes.
func shouldOptimizeStagedVideo(meta videoProbeMeta, fileSize int64) bool {
	if meta.Width <= 0 || meta.Height <= 0 {
		return false
	}
	if meta.Duration > videoOptMaxDurationSec {
		return false
	}
	shortSide := meta.Width
	if meta.Height < shortSide {
		shortSide = meta.Height
	}
	if shortSide > videoOptMaxShortSide {
		return true
	}
	if meta.FPS > videoOptFPSThreshold {
		return true
	}
	if fileSize >= videoOptSizeThreshold {
		if meta.BitRate > videoOptBitrateThresh {
			return true
		}
		if meta.BitRate <= 0 && meta.Duration > 0 && float64(fileSize)/meta.Duration > videoOptBytesPerSecCap {
			return true
		}
	}
	return false
}

func parseFFprobeFrameRate(raw string) float64 {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0/0" || raw == "N/A" {
		return 0
	}
	if slash := strings.IndexByte(raw, '/'); slash >= 0 {
		num, err1 := strconv.ParseFloat(strings.TrimSpace(raw[:slash]), 64)
		den, err2 := strconv.ParseFloat(strings.TrimSpace(raw[slash+1:]), 64)
		if err1 == nil && err2 == nil && den > 0 && num > 0 {
			return num / den
		}
		return 0
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return v
}

func hasSafeLocalVideoMagic(srcPath string) bool {
	f, err := openRegularNoFollowWithValidator(srcPath, nil)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() < 12 {
		return false
	}
	var buf [256]byte
	n, err := io.ReadFull(f, buf[:])
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return false
	}
	return isSafeVideoMagicHeader(buf[:n])
}

func probeVideoMetadata(ctx context.Context, ffprobePath, srcPath string) (videoProbeMeta, bool) {
	if !hasSafeLocalVideoMagic(srcPath) {
		return videoProbeMeta{}, false
	}
	probeCtx, cancel := context.WithTimeout(ctx, videoOptProbeTimeout)
	defer cancel()

	cmd := procutil.HideWindow(exec.CommandContext(
		probeCtx,
		ffprobePath,
		"-protocol_whitelist", "file",
		"-format_whitelist", safeVideoFormatWhitelist,
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height,avg_frame_rate,r_frame_rate,bit_rate,duration,codec_name:format=duration,bit_rate",
		"-of", "json",
		srcPath,
	))
	out, err := cmd.Output()
	if err != nil || len(out) == 0 {
		return videoProbeMeta{}, false
	}

	var parsed struct {
		Streams []struct {
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			AvgFrameRate string `json:"avg_frame_rate"`
			RFrameRate   string `json:"r_frame_rate"`
			BitRate      string `json:"bit_rate"`
			Duration     string `json:"duration"`
			CodecName    string `json:"codec_name"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
			BitRate  string `json:"bit_rate"`
		} `json:"format"`
	}
	if err := json.Unmarshal(out, &parsed); err != nil || len(parsed.Streams) == 0 {
		return videoProbeMeta{}, false
	}
	s := parsed.Streams[0]
	meta := videoProbeMeta{
		Width:  s.Width,
		Height: s.Height,
		Codec:  strings.ToLower(strings.TrimSpace(s.CodecName)),
	}
	meta.FPS = parseFFprobeFrameRate(s.AvgFrameRate)
	if meta.FPS <= 0 {
		meta.FPS = parseFFprobeFrameRate(s.RFrameRate)
	}
	if br, err := strconv.ParseInt(strings.TrimSpace(s.BitRate), 10, 64); err == nil && br > 0 {
		meta.BitRate = br
	} else if br, err := strconv.ParseInt(strings.TrimSpace(parsed.Format.BitRate), 10, 64); err == nil && br > 0 {
		meta.BitRate = br
	}
	if dur, err := strconv.ParseFloat(strings.TrimSpace(s.Duration), 64); err == nil && dur > 0 {
		meta.Duration = dur
	} else if dur, err := strconv.ParseFloat(strings.TrimSpace(parsed.Format.Duration), 64); err == nil && dur > 0 {
		meta.Duration = dur
	}
	return meta, meta.Width > 0 && meta.Height > 0
}

func buildVideoOptimizeFilter(meta videoProbeMeta) string {
	// Downscale only when shorter edge exceeds videoOptMaxShortSide, preserving aspect ratio
	// and guaranteeing even dimensions required by H.264 yuv420p.
	scale := fmt.Sprintf(
		"scale='if(gt(iw,ih),-2,trunc(min(%d,iw)/2)*2)':'if(gt(iw,ih),trunc(min(%d,ih)/2)*2,-2)'",
		videoOptMaxShortSide,
		videoOptMaxShortSide,
	)
	if meta.FPS > float64(videoOptTargetFPS)+0.5 {
		return fmt.Sprintf("%s,fps=fps=%d", scale, videoOptTargetFPS)
	}
	return scale
}

func runVideoTranscode(ctx context.Context, ffmpegPath, srcPath, dstPath, vf string) error {
	if !hasSafeLocalVideoMagic(srcPath) {
		return fmt.Errorf("rejected non-video source header")
	}
	encodeArgs := func(videoCodecArgs []string) []string {
		args := []string{
			"-nostdin",
			"-protocol_whitelist", "file",
			"-format_whitelist", safeVideoFormatWhitelist,
			"-y",
			"-v", "error",
			"-i", srcPath,
			"-map", "0:v:0",
			"-map", "0:a?",
			"-vf", vf,
		}
		args = append(args, videoCodecArgs...)
		args = append(args,
			"-c:a", "aac",
			"-b:a", "96k",
			"-movflags", "+faststart",
			dstPath,
		)
		return args
	}

	x264Args := encodeArgs([]string{
		"-c:v", "libx264",
		"-preset", "veryfast",
		"-crf", "26",
		"-maxrate", "2500k",
		"-bufsize", "5000k",
		"-pix_fmt", "yuv420p",
	})
	if err := procutil.HideWindow(exec.CommandContext(ctx, ffmpegPath, x264Args...)).Run(); err == nil {
		return nil
	} else if ctx.Err() != nil {
		return err
	}

	// Fallback to Apple VideoToolbox hardware encoder on macOS if ffmpeg was built without libx264.
	if runtime.GOOS == "darwin" {
		_ = os.Remove(dstPath)
		vtArgs := encodeArgs([]string{
			"-c:v", "h264_videotoolbox",
			"-b:v", "1800k",
			"-maxrate", "2500k",
			"-bufsize", "3600k",
			"-pix_fmt", "yuv420p",
		})
		return procutil.HideWindow(exec.CommandContext(ctx, ffmpegPath, vtArgs...)).Run()
	}
	return fmt.Errorf("libx264 transcode failed")
}

// optimizeStagedVideoForUpstream attempts to produce a lightweight MP4 copy inside stageDir
// for Antigravity language_server while leaving the canonical Inbox file untouched.
// Returns (dstPath, "video/mp4", true) on success, or ("", "", false) to fall back to the original.
func optimizeStagedVideoForUpstream(stageDir string, a Attachment) (string, string, bool) {
	if isVideoOptimizeDisabled() || !isVideoMimeType(a.Mime) || a.Path == "" || stageDir == "" {
		return "", "", false
	}

	base := filepath.Base(a.Path)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	if stem == "" {
		stem = base
	}
	dstPath := filepath.Join(stageDir, stem+".mp4")

	origSize := a.Size
	if origSize <= 0 {
		if info, err := os.Stat(a.Path); err == nil {
			origSize = info.Size()
		}
	}

	if hook := videoOptimizeTestHook; hook != nil {
		return hook(context.Background(), a.Path, dstPath, origSize)
	}

	ffmpegPath, ffprobePath := lookupFFmpegTools()
	if ffmpegPath == "" || ffprobePath == "" {
		return "", "", false
	}

	ctx, cancel := context.WithTimeout(context.Background(), videoOptTranscodeCap)
	defer cancel()

	meta, ok := probeVideoMetadata(ctx, ffprobePath, a.Path)
	if !ok || !shouldOptimizeStagedVideo(meta, origSize) {
		return "", "", false
	}

	// Bound concurrent transcodes so bursts cannot starve the host CPU.
	select {
	case videoOptSem <- struct{}{}:
		defer func() { <-videoOptSem }()
	case <-ctx.Done():
		return "", "", false
	}

	startedAt := time.Now()
	vf := buildVideoOptimizeFilter(meta)
	if err := runVideoTranscode(ctx, ffmpegPath, a.Path, dstPath, vf); err != nil {
		_ = os.Remove(dstPath)
		slog.Warn("[Attachments] staged video optimization failed, falling back to original",
			"name", a.Name, "err", err)
		return "", "", false
	}

	outInfo, err := os.Stat(dstPath)
	if err != nil || outInfo.Size() <= 0 || (origSize > 0 && outInfo.Size() > origSize) {
		_ = os.Remove(dstPath)
		return "", "", false
	}

	slog.Info("[Attachments] optimized staged video for upstream",
		"name", a.Name,
		"origBytes", origSize,
		"optBytes", outInfo.Size(),
		"srcDims", fmt.Sprintf("%dx%d@%.0ffps", meta.Width, meta.Height, meta.FPS),
		"ms", time.Since(startedAt).Milliseconds(),
	)
	return dstPath, "video/mp4", true
}
