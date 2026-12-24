package proxy

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"antigravity-mobile/internal/config"
	"antigravity-mobile/internal/e2ee"
	"antigravity-mobile/internal/procutil"
)

const (
	maxWeChatArchiveTextBytes  = 16 * 1024 * 1024 // 16 MB limit for 聊天记录.txt
	maxWeChatZipEntryMemBytes  = 16 * 1024 * 1024 // 16 MB threshold to stream via temp cache file
	maxWeChatZipEntryReadBytes = 256 * 1024 * 1024
)

// WeChatChatArchive is the structured representation of a WeChat exported chat ZIP.
type WeChatChatArchive struct {
	IsWeChatArchive bool                `json:"is_wechat_archive"`
	Title           string              `json:"title"`
	DateRange       string              `json:"date_range"`
	IsMultiDay      bool                `json:"is_multi_day"`
	FileName        string              `json:"file_name"`
	MessageCount    int                 `json:"message_count"`
	RawText         string              `json:"raw_text,omitempty"`
	Messages        []WeChatChatMessage `json:"messages"`
	Entries         []WeChatZipFileInfo `json:"entries,omitempty"`
}

// WeChatZipFileInfo describes a file inside a ZIP archive (also used for fallback listing).
type WeChatZipFileInfo struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Size uint64 `json:"size"`
}

// WeChatChatMessage represents a single parsed chat message in a WeChat archive.
type WeChatChatMessage struct {
	ID            int    `json:"id"`
	Sender        string `json:"sender"`
	SenderInitial string `json:"sender_initial"`
	ColorIndex    int    `json:"color_index"`
	Timestamp     string `json:"timestamp"`
	DisplayTime   string `json:"display_time"`
	Kind          string `json:"kind"` // text, image, video, file, sticker, voice, missing_image, missing_video, missing_file, link
	Text          string `json:"text"`
	MediaEntry    string `json:"media_entry,omitempty"`
	MediaName     string `json:"media_name,omitempty"`
	MediaSize     uint64 `json:"media_size,omitempty"`
	DurationLabel string `json:"duration_label,omitempty"`
}

var (
	weChatTimestampRe = regexp.MustCompile(`^(\d{4})年(\d{1,2})月(\d{1,2})日\s+(\d{1,2}):(\d{2})(?::(\d{2}))?$`)
	weChatTagRe       = regexp.MustCompile(`^\[(图片|视频|文件|动画表情|语音|链接|聊天记录)\](?:\s*(.*))?$`)
)

// IsWeChatArchiveName reports whether a file name matches WeChat's chat-history ZIP naming pattern.
func IsWeChatArchiveName(name string) bool {
	base := strings.TrimSpace(filepath.Base(name))
	if base == "" {
		return false
	}
	lower := strings.ToLower(base)
	return strings.HasPrefix(base, "聊天记录") && strings.HasSuffix(lower, ".zip")
}

func normalizeZipEntryPath(name string) string {
	clean := strings.ReplaceAll(name, "\\", "/")
	clean = strings.TrimPrefix(clean, "./")
	clean = path.Clean(clean)
	clean = strings.TrimLeft(clean, "/")
	if clean == "" || clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return ""
	}
	return clean
}

func senderInitial(sender string) string {
	s := strings.TrimSpace(sender)
	if s == "" {
		return "?"
	}
	for _, r := range s {
		if r == '.' || r == '-' || r == '_' {
			continue
		}
		return strings.ToUpper(string(r))
	}
	r, _ := utf8.DecodeRuneInString(s)
	if r == utf8.RuneError {
		return "?"
	}
	return strings.ToUpper(string(r))
}

func senderColorIndex(sender string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(strings.TrimSpace(sender)))
	return int(h.Sum32() % 8)
}

func parseWeChatTime(line string) (time.Time, bool) {
	m := weChatTimestampRe.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return time.Time{}, false
	}
	year, _ := strconv.Atoi(m[1])
	month, _ := strconv.Atoi(m[2])
	day, _ := strconv.Atoi(m[3])
	hour, _ := strconv.Atoi(m[4])
	minute, _ := strconv.Atoi(m[5])
	sec := 0
	if m[6] != "" {
		sec, _ = strconv.Atoi(m[6])
	}
	if month < 1 || month > 12 || day < 1 || day > 31 || hour > 23 || minute > 59 || sec > 59 {
		return time.Time{}, false
	}
	return time.Date(year, time.Month(month), day, hour, minute, sec, 0, time.Local), true
}

func isWeChatSenderLine(line string) (string, bool) {
	trimmed := strings.TrimLeft(line, " \t\u00a0")
	if !strings.HasPrefix(trimmed, "·") {
		return "", false
	}
	sender := strings.TrimSpace(strings.TrimPrefix(trimmed, "·"))
	if sender == "" || sender == "[聊天记录]" {
		return "", false
	}
	return sender, true
}

func stripWeChatIndent(line string) string {
	if strings.HasPrefix(line, "    ") {
		return line[4:]
	}
	if strings.HasPrefix(line, "\t") {
		return line[1:]
	}
	return strings.TrimLeft(line, " ")
}

type zipEntryLookup struct {
	byPath map[string]*zip.File
	byBase map[string]*zip.File
	list   []WeChatZipFileInfo
}

func buildZipEntryLookup(files []*zip.File) zipEntryLookup {
	lookup := zipEntryLookup{
		byPath: make(map[string]*zip.File, len(files)),
		byBase: make(map[string]*zip.File, len(files)),
	}
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := normalizeZipEntryPath(f.Name)
		if norm == "" {
			continue
		}
		lookup.byPath[norm] = f
		base := path.Base(norm)
		if _, exists := lookup.byBase[base]; !exists {
			lookup.byBase[base] = f
		}
		lookup.byBase[strings.ToLower(base)] = f
		lookup.list = append(lookup.list, WeChatZipFileInfo{
			Path: norm,
			Name: base,
			Size: f.UncompressedSize64,
		})
	}
	return lookup
}

func (l zipEntryLookup) findMedia(ref string) (*zip.File, string) {
	clean := normalizeZipEntryPath(strings.TrimSpace(ref))
	if clean == "" {
		return nil, ""
	}
	if f, ok := l.byPath[clean]; ok {
		return f, normalizeZipEntryPath(f.Name)
	}
	base := path.Base(clean)
	if f, ok := l.byBase[base]; ok {
		return f, normalizeZipEntryPath(f.Name)
	}
	if f, ok := l.byBase[strings.ToLower(base)]; ok {
		return f, normalizeZipEntryPath(f.Name)
	}
	return nil, ""
}

func parseWeChatChatLog(rawText string, lookup zipEntryLookup, zipFileName string) (*WeChatChatArchive, error) {
	cleaned := strings.TrimPrefix(rawText, "\ufeff")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	cleaned = strings.ReplaceAll(cleaned, "\r", "\n")
	lines := strings.Split(cleaned, "\n")

	hasBanner := false
	startIdx := 0
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		if t == "·[聊天记录]" || t == "[聊天记录]" {
			hasBanner = true
			startIdx = i + 1
		} else {
			startIdx = i
		}
		break
	}

	type rawMsg struct {
		sender string
		ts     time.Time
		tsRaw  string
		lines  []string
	}
	var parsed []rawMsg
	var current *rawMsg

	for i := startIdx; i < len(lines); i++ {
		if i+1 < len(lines) {
			if sender, ok := isWeChatSenderLine(lines[i]); ok {
				if ts, okTS := parseWeChatTime(lines[i+1]); okTS {
					if current != nil {
						parsed = append(parsed, *current)
					}
					current = &rawMsg{
						sender: sender,
						ts:     ts,
						tsRaw:  strings.TrimSpace(lines[i+1]),
					}
					i++ // skip timestamp line
					continue
				}
			}
		}
		if current != nil {
			current.lines = append(current.lines, stripWeChatIndent(lines[i]))
		}
	}
	if current != nil {
		parsed = append(parsed, *current)
	}

	if !hasBanner && len(parsed) == 0 {
		return &WeChatChatArchive{
			IsWeChatArchive: false,
			Title:           zipFileName,
			FileName:        zipFileName,
			Entries:         lookup.list,
		}, nil
	}

	var minTime, maxTime time.Time
	for idx, m := range parsed {
		if idx == 0 || m.ts.Before(minTime) {
			minTime = m.ts
		}
		if idx == 0 || m.ts.After(maxTime) {
			maxTime = m.ts
		}
	}

	isMultiDay := false
	isCrossYear := false
	dateRange := ""
	if len(parsed) > 0 {
		minY, minM, minD := minTime.Date()
		maxY, maxM, maxD := maxTime.Date()
		isMultiDay = minY != maxY || minM != maxM || minD != maxD
		isCrossYear = minY != maxY
		if isMultiDay {
			dateRange = fmt.Sprintf("%d年%d月%d日 至 %d年%d月%d日", minY, int(minM), minD, maxY, int(maxM), maxD)
		} else {
			dateRange = fmt.Sprintf("%d年%d月%d日", minY, int(minM), minD)
		}
	}

	messages := make([]WeChatChatMessage, 0, len(parsed))
	for idx, m := range parsed {
		// Trim leading/trailing empty lines within a message block
		bodyLines := m.lines
		for len(bodyLines) > 0 && strings.TrimSpace(bodyLines[0]) == "" {
			bodyLines = bodyLines[1:]
		}
		for len(bodyLines) > 0 && strings.TrimSpace(bodyLines[len(bodyLines)-1]) == "" {
			bodyLines = bodyLines[:len(bodyLines)-1]
		}
		body := strings.Join(bodyLines, "\n")
		body = strings.ReplaceAll(body, "\u2005", " ")
		trimmedBody := strings.TrimSpace(body)

		displayTime := m.ts.Format("15:04")
		if isCrossYear {
			displayTime = fmt.Sprintf("%d年%d月%d日 %s", m.ts.Year(), int(m.ts.Month()), m.ts.Day(), m.ts.Format("15:04"))
		} else if isMultiDay {
			displayTime = fmt.Sprintf("%d月%d日 %s", int(m.ts.Month()), m.ts.Day(), m.ts.Format("15:04"))
		}

		msg := WeChatChatMessage{
			ID:            idx + 1,
			Sender:        m.sender,
			SenderInitial: senderInitial(m.sender),
			ColorIndex:    senderColorIndex(m.sender),
			Timestamp:     m.ts.Format("2006-01-02 15:04"),
			DisplayTime:   displayTime,
			Kind:          "text",
			Text:          trimmedBody,
		}

		if tagMatch := weChatTagRe.FindStringSubmatch(trimmedBody); tagMatch != nil {
			tagType := tagMatch[1]
			arg := strings.TrimSpace(tagMatch[2])
			switch tagType {
			case "图片":
				if arg != "" {
					if f, norm := lookup.findMedia(arg); f != nil {
						msg.Kind = "image"
						msg.MediaEntry = norm
						msg.MediaName = path.Base(norm)
						msg.MediaSize = f.UncompressedSize64
						msg.Text = ""
					} else {
						msg.Kind = "missing_image"
						msg.MediaName = arg
						msg.Text = "[图片]"
					}
				} else {
					msg.Kind = "missing_image"
					msg.Text = "[图片]"
				}
			case "视频":
				if arg != "" {
					if f, norm := lookup.findMedia(arg); f != nil {
						msg.Kind = "video"
						msg.MediaEntry = norm
						msg.MediaName = path.Base(norm)
						msg.MediaSize = f.UncompressedSize64
						msg.Text = ""
					} else {
						msg.Kind = "missing_video"
						msg.MediaName = arg
						msg.Text = "[视频]"
					}
				} else {
					msg.Kind = "missing_video"
					msg.Text = "[视频]"
				}
			case "文件":
				if arg != "" {
					if f, norm := lookup.findMedia(arg); f != nil {
						msg.Kind = "file"
						msg.MediaEntry = norm
						msg.MediaName = path.Base(norm)
						msg.MediaSize = f.UncompressedSize64
						msg.Text = msg.MediaName
					} else {
						msg.Kind = "missing_file"
						msg.MediaName = arg
						msg.Text = "[文件] " + arg
					}
				} else {
					msg.Kind = "missing_file"
					msg.Text = "[文件]"
				}
			case "动画表情":
				msg.Kind = "sticker"
				msg.Text = arg
			case "语音":
				msg.Kind = "voice"
				msg.Text = arg
			case "链接":
				msg.Kind = "link"
				msg.Text = arg
			case "聊天记录":
				msg.Kind = "text"
				if arg != "" {
					msg.Text = "[聊天记录] " + arg
				} else {
					msg.Text = "[聊天记录]"
				}
			}
		}

		messages = append(messages, msg)
	}

	return &WeChatChatArchive{
		IsWeChatArchive: true,
		Title:           "群聊的聊天记录",
		DateRange:       dateRange,
		IsMultiDay:      isMultiDay,
		FileName:        zipFileName,
		MessageCount:    len(messages),
		RawText:         strings.TrimSpace(cleaned),
		Messages:        messages,
		Entries:         lookup.list,
	}, nil
}

func findWeChatLogEntry(files []*zip.File) *zip.File {
	var best *zip.File
	for _, f := range files {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := normalizeZipEntryPath(f.Name)
		if norm == "" {
			continue
		}
		base := path.Base(norm)
		if base == "聊天记录.txt" {
			return f
		}
		if strings.HasSuffix(strings.ToLower(base), ".txt") && best == nil {
			best = f
		}
	}
	return best
}

const (
	maxWeChatZipEntries                = 10000
	maxWeChatZipTotalUncompressedBytes = uint64(2 * 1024 * 1024 * 1024) // 2 GiB aggregate declared cap
	safeVideoFormatWhitelist           = "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,avi,flv,asf,mpeg,mpegts,ogg"
)

func openZipNoFollow(zipPath string) (*os.File, *zip.Reader, error) {
	return openZipNoFollowWithValidator(zipPath, nil)
}

func openZipNoFollowWithValidator(zipPath string, validateFinalPath func(string) bool) (*os.File, *zip.Reader, error) {
	f, err := openRegularNoFollowWithValidator(zipPath, validateFinalPath)
	if err != nil {
		return nil, nil, err
	}
	fi, err := f.Stat()
	if err != nil || fi.IsDir() || !fi.Mode().IsRegular() {
		_ = f.Close()
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("zip path is not a regular file")
	}
	zr, err := zip.NewReader(f, fi.Size())
	if err != nil {
		_ = f.Close()
		return nil, nil, err
	}
	if len(zr.File) > maxWeChatZipEntries {
		_ = f.Close()
		return nil, nil, fmt.Errorf("zip archive contains too many entries (%d > %d)", len(zr.File), maxWeChatZipEntries)
	}
	var totalUncompressed uint64
	for _, entry := range zr.File {
		if entry.UncompressedSize64 > maxWeChatZipTotalUncompressedBytes ||
			totalUncompressed > maxWeChatZipTotalUncompressedBytes-entry.UncompressedSize64 {
			_ = f.Close()
			return nil, nil, fmt.Errorf("zip archive exceeds total uncompressed size limit")
		}
		totalUncompressed += entry.UncompressedSize64
	}
	return f, zr, nil
}

func ParseWeChatZipFile(zipPath string) (*WeChatChatArchive, error) {
	return parseWeChatZipFileWithValidator(zipPath, nil)
}

func parseWeChatZipFileWithValidator(zipPath string, validateFinalPath func(string) bool) (*WeChatChatArchive, error) {
	zf, zr, err := openZipNoFollowWithValidator(zipPath, validateFinalPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip archive: %w", err)
	}
	defer zf.Close()

	lookup := buildZipEntryLookup(zr.File)
	baseZipName := filepath.Base(zipPath)
	// Strip "<id16>-" prefix when displaying file name
	if len(baseZipName) > attachmentIDLen+1 && baseZipName[attachmentIDLen] == '-' && attachmentIDPattern.MatchString(baseZipName[:attachmentIDLen]) {
		baseZipName = baseZipName[attachmentIDLen+1:]
	}

	logEntry := findWeChatLogEntry(zr.File)
	if logEntry == nil {
		return &WeChatChatArchive{
			IsWeChatArchive: false,
			Title:           baseZipName,
			FileName:        baseZipName,
			Entries:         lookup.list,
		}, nil
	}

	r, err := logEntry.Open()
	if err != nil {
		return nil, fmt.Errorf("failed to read chat log entry: %w", err)
	}
	defer r.Close()

	data, err := io.ReadAll(io.LimitReader(r, maxWeChatArchiveTextBytes+1))
	if err != nil {
		return nil, fmt.Errorf("failed to read chat log: %w", err)
	}
	if len(data) > maxWeChatArchiveTextBytes {
		return nil, fmt.Errorf("chat log exceeds size limit")
	}

	archive, err := parseWeChatChatLog(string(data), lookup, baseZipName)
	if err != nil {
		return nil, err
	}

	// Best-effort probe of video durations when ffprobe is present (bounded count & size so large archives open fast).
	const maxSyncProbedVideos = 8
	const maxSyncProbeEntryBytes = 64 * 1024 * 1024
	probedVideos := 0
	probeDeadline := time.Now().Add(4 * time.Second)
	for i := range archive.Messages {
		if probedVideos >= maxSyncProbedVideos || time.Now().After(probeDeadline) {
			break
		}
		if archive.Messages[i].Kind == "video" && archive.Messages[i].MediaEntry != "" {
			if f, _ := lookup.findMedia(archive.Messages[i].MediaEntry); f != nil && f.UncompressedSize64 <= maxSyncProbeEntryBytes {
				probedVideos++
				if dur := probeZipVideoDuration(zipPath, f); dur != "" {
					archive.Messages[i].DurationLabel = dur
				}
			}
		}
	}

	return archive, nil
}

const (
	defaultZipCacheTTL      = 6 * time.Hour
	defaultZipCacheMaxBytes = 256 * 1024 * 1024
	mediaSubprocessTimeout  = 5 * time.Second
)

var (
	zipMaterializeFlights     flightGroup[string]
	zipMediaSem               = make(chan struct{}, 2)
	zipPruneMu                sync.Mutex
	zipPruneRunMu             sync.Mutex
	lastZipPruneAt            time.Time
	zipCacheWrittenSincePrune int64
)

func zipEntryCacheDir() string {
	return filepath.Join(config.GetDataDir(), "cache", "zip-entries")
}

func ensurePrivateCacheDir(dir string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(parent, 0o700)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_ = os.Chmod(dir, 0o700)
	return nil
}

// CleanupZipEntryCache evicts expired entries (older than ttl), stale temp files, and oldest LRU files
// when total cache usage exceeds maxTotalBytes, protecting host disk space.
func CleanupZipEntryCache(dir string, ttl time.Duration, maxTotalBytes int64) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	now := time.Now()
	cutoff := now.Add(-ttl)
	tmpCutoff := now.Add(-10 * time.Minute)

	type cacheItem struct {
		path    string
		size    int64
		modTime time.Time
	}
	var kept []cacheItem
	var totalBytes int64
	removed := 0

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		fullPath := filepath.Join(dir, e.Name())
		info, iErr := e.Info()
		if iErr != nil {
			continue
		}
		isTmp := strings.Contains(e.Name(), ".tmp")
		if (isTmp && info.ModTime().Before(tmpCutoff)) || (ttl > 0 && info.ModTime().Before(cutoff)) {
			if os.Remove(fullPath) == nil {
				removed++
			}
			continue
		}
		if !isTmp {
			kept = append(kept, cacheItem{
				path:    fullPath,
				size:    info.Size(),
				modTime: info.ModTime(),
			})
			totalBytes += info.Size()
		}
	}

	if maxTotalBytes > 0 && totalBytes > maxTotalBytes {
		sort.Slice(kept, func(i, j int) bool {
			return kept[i].modTime.Before(kept[j].modTime)
		})
		for _, it := range kept {
			if totalBytes <= maxTotalBytes {
				break
			}
			if os.Remove(it.path) == nil {
				totalBytes -= it.size
				removed++
			}
		}
	}
	return removed
}

func maybePruneZipEntryCache(writtenBytes int64) {
	now := time.Now()
	syncPrune := false
	asyncPrune := false

	zipPruneMu.Lock()
	if writtenBytes > 0 {
		zipCacheWrittenSincePrune += writtenBytes
	}
	switch {
	case zipCacheWrittenSincePrune >= defaultZipCacheMaxBytes/2:
		zipCacheWrittenSincePrune = 0
		lastZipPruneAt = now
		syncPrune = true
	case zipCacheWrittenSincePrune >= defaultZipCacheMaxBytes/4 || time.Since(lastZipPruneAt) >= 5*time.Minute:
		zipCacheWrittenSincePrune = 0
		lastZipPruneAt = now
		asyncPrune = true
	}
	zipPruneMu.Unlock()

	if syncPrune {
		zipPruneRunMu.Lock()
		_ = CleanupZipEntryCache(zipEntryCacheDir(), defaultZipCacheTTL, defaultZipCacheMaxBytes)
		zipPruneRunMu.Unlock()
		return
	}
	if asyncPrune {
		safeGo("wechatArchive.cleanupZipCache", func() {
			zipPruneRunMu.Lock()
			_ = CleanupZipEntryCache(zipEntryCacheDir(), defaultZipCacheTTL, defaultZipCacheMaxBytes)
			zipPruneRunMu.Unlock()
		})
	}
}

func materializeZipEntryFile(zipPath string, f *zip.File) (string, error) {
	return materializeZipEntryFileLimited(zipPath, f, maxWeChatZipEntryReadBytes)
}

func materializeZipEntryFileLimited(zipPath string, f *zip.File, maxBytes int64) (string, error) {
	if maxBytes <= 0 || maxBytes > maxWeChatZipEntryReadBytes {
		maxBytes = maxWeChatZipEntryReadBytes
	}
	if f.UncompressedSize64 > uint64(maxBytes) {
		return "", fmt.Errorf("zip entry exceeds size limit")
	}
	st, err := os.Stat(zipPath)
	if err != nil {
		return "", err
	}
	keySrc := fmt.Sprintf("%s|%d|%d|%s|%d", zipPath, st.Size(), st.ModTime().UnixNano(), f.Name, f.CRC32)
	sum := sha256.Sum256([]byte(keySrc))
	key := hex.EncodeToString(sum[:16])

	ext := strings.ToLower(filepath.Ext(f.Name))
	if !safeZipExtRe.MatchString(ext) {
		ext = ""
	}
	dir := zipEntryCacheDir()
	cachePath := filepath.Join(dir, key+ext)

	if info, err := os.Stat(cachePath); err == nil && info.Mode().IsRegular() && uint64(info.Size()) == f.UncompressedSize64 {
		now := time.Now()
		_ = os.Chtimes(cachePath, now, now)
		return cachePath, nil
	}

	return zipMaterializeFlights.do(cachePath, func() (string, error) {
		if info, err := os.Stat(cachePath); err == nil && info.Mode().IsRegular() && uint64(info.Size()) == f.UncompressedSize64 {
			return cachePath, nil
		}
		if err := ensurePrivateCacheDir(dir); err != nil {
			return "", err
		}
		src, err := f.Open()
		if err != nil {
			return "", err
		}
		defer src.Close()

		dst, err := os.CreateTemp(dir, ".zip-entry-*.tmp")
		if err != nil {
			return "", err
		}
		tmpPath := dst.Name()
		if err := dst.Chmod(0o600); err != nil {
			_ = dst.Close()
			_ = os.Remove(tmpPath)
			return "", err
		}
		n, copyErr := io.Copy(dst, io.LimitReader(src, maxBytes+1))
		syncErr := dst.Sync()
		closeErr := dst.Close()
		if copyErr != nil || syncErr != nil || closeErr != nil {
			_ = os.Remove(tmpPath)
			if copyErr != nil {
				return "", copyErr
			}
			if syncErr != nil {
				return "", syncErr
			}
			return "", closeErr
		}
		if n > maxBytes {
			_ = os.Remove(tmpPath)
			return "", fmt.Errorf("zip entry exceeds size limit")
		}
		if err := os.Rename(tmpPath, cachePath); err != nil {
			_ = os.Remove(tmpPath)
			return "", err
		}
		maybePruneZipEntryCache(n)
		return cachePath, nil
	})
}

func findMediaBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, candidate := range []string{"/opt/homebrew/bin/" + name, "/usr/local/bin/" + name, "/usr/bin/" + name} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

var (
	ffmpegDurationRe = regexp.MustCompile(`Duration:\s*(\d{2}):(\d{2}):(\d{2}(?:\.\d+)?)`)
	safeZipExtRe     = regexp.MustCompile(`^\.[a-z0-9]{1,10}$`)
)

func isRecognizedZipVideoExt(name string) bool {
	switch strings.ToLower(filepath.Ext(strings.TrimSpace(name))) {
	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi", ".3gp", ".flv", ".ts", ".mts", ".wmv", ".mpeg", ".mpg", ".ogv":
		return true
	default:
		return false
	}
}

// isSafeVideoMagicHeader inspects the leading bytes of a ZIP video entry and verifies a real
// binary video container signature so disguised HLS playlists (#EXTM3U), ffconcat scripts, or
// text/SVG files are rejected before invoking ffprobe/ffmpeg.
func isSafeVideoMagicHeader(head []byte) bool {
	if len(head) < 4 {
		return false
	}
	// ISO BMFF (MP4/MOV/M4V/3GP): box size at bytes 0..4, box type at bytes 4..8.
	// Validate the big-endian box size and reject XML/DASH/HLS text prefixes so crafted
	// manifests like "<!--skip-->\n<MPD ...>" cannot pass as ISO BMFF and invoke FFmpeg's dash demuxer.
	if len(head) >= 8 {
		box := string(head[4:8])
		if box == "ftyp" || box == "moov" || box == "mdat" || box == "wide" || box == "free" || box == "skip" {
			lowerHead := bytes.ToLower(head)
			if head[0] == '<' ||
				bytes.Contains(lowerHead, []byte("<mpd")) ||
				bytes.Contains(lowerHead, []byte("<?xml")) ||
				bytes.Contains(lowerHead, []byte("#extm3u")) {
				return false
			}
			sz := binary.BigEndian.Uint32(head[0:4])
			switch box {
			case "ftyp":
				if sz >= 16 && sz <= 4096 {
					return true
				}
			case "wide", "free", "skip":
				if sz >= 8 && sz <= 65536 {
					return true
				}
			case "moov", "mdat":
				allWS := true
				for _, b := range head[0:4] {
					if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
						allWS = false
						break
					}
				}
				if sz == 0 ||
					(sz == 1 && len(head) >= 16 && binary.BigEndian.Uint64(head[8:16]) >= 16) ||
					(!allWS && sz >= 8 && sz < 0x20000000) {
					return true
				}
			}
		}
	}
	// EBML (WebM / Matroska)
	if head[0] == 0x1a && head[1] == 0x45 && head[2] == 0xdf && head[3] == 0xa3 {
		return true
	}
	// AVI (RIFF....AVI )
	if len(head) >= 12 && bytes.Equal(head[0:4], []byte("RIFF")) && bytes.Equal(head[8:12], []byte("AVI ")) {
		return true
	}
	// FLV
	if bytes.Equal(head[0:3], []byte("FLV")) {
		return true
	}
	// ASF / WMV
	if head[0] == 0x30 && head[1] == 0x26 && head[2] == 0xb2 && head[3] == 0x75 {
		return true
	}
	// MPEG-PS
	if head[0] == 0x00 && head[1] == 0x00 && head[2] == 0x01 && (head[3] == 0xba || head[3] == 0xb3) {
		return true
	}
	// MPEG-TS (sync byte 0x47 at 0 and 188)
	if len(head) >= 189 && head[0] == 0x47 && head[188] == 0x47 {
		return true
	}
	// Ogg / OGV
	if bytes.Equal(head[0:4], []byte("OggS")) {
		return true
	}
	return false
}

func isSafeZipVideoEntry(normPath string, f *zip.File) bool {
	if f == nil || !isRecognizedZipVideoExt(normPath) {
		return false
	}
	rc, err := f.Open()
	if err != nil {
		return false
	}
	defer rc.Close()
	buf := make([]byte, 256)
	n, _ := io.ReadFull(rc, buf)
	return isSafeVideoMagicHeader(buf[:n])
}

func probeZipVideoDuration(zipPath string, f *zip.File) string {
	if !isSafeZipVideoEntry(f.Name, f) {
		return ""
	}
	localPath, err := materializeZipEntryFileLimited(zipPath, f, 64*1024*1024)
	if err != nil {
		return ""
	}
	semCtx, semCancel := context.WithTimeout(context.Background(), mediaSubprocessTimeout)
	defer semCancel()
	select {
	case zipMediaSem <- struct{}{}:
		defer func() { <-zipMediaSem }()
	case <-semCtx.Done():
		return ""
	}

	if ffprobeBin := findMediaBinary("ffprobe"); ffprobeBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), mediaSubprocessTimeout)
		cmd := procutil.HideWindow(exec.CommandContext(ctx, ffprobeBin, "-protocol_whitelist", "file", "-format_whitelist", safeVideoFormatWhitelist, "-v", "error", "-show_entries", "format=duration", "-of", "default=noprint_wrappers=1:nokey=1", localPath))
		out, err := cmd.Output()
		cancel()
		if err == nil {
			if secs, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && secs > 0 {
				total := int(secs + 0.5)
				if total < 1 {
					total = 1
				}
				return fmt.Sprintf("%d:%02d", total/60, total%60)
			}
		}
	}
	if ffmpegBin := findMediaBinary("ffmpeg"); ffmpegBin != "" {
		ctx, cancel := context.WithTimeout(context.Background(), mediaSubprocessTimeout)
		cmd := procutil.HideWindow(exec.CommandContext(ctx, ffmpegBin, "-nostdin", "-protocol_whitelist", "file", "-format_whitelist", safeVideoFormatWhitelist, "-i", localPath))
		out, _ := cmd.CombinedOutput()
		cancel()
		if m := ffmpegDurationRe.FindStringSubmatch(string(out)); m != nil {
			h, _ := strconv.Atoi(m[1])
			min, _ := strconv.Atoi(m[2])
			secF, _ := strconv.ParseFloat(m[3], 64)
			total := h*3600 + min*60 + int(secF+0.5)
			if total < 1 {
				total = 1
			}
			return fmt.Sprintf("%d:%02d", total/60, total%60)
		}
	}
	return ""
}

func generateZipVideoThumb(ctx context.Context, zipPath string, f *zip.File) (string, error) {
	if !isSafeZipVideoEntry(f.Name, f) {
		return "", errors.New("unsupported video entry for thumbnail")
	}
	ffmpegBin := findMediaBinary("ffmpeg")
	if ffmpegBin == "" {
		return "", errors.New("ffmpeg unavailable")
	}
	localPath, err := materializeZipEntryFileLimited(zipPath, f, 64*1024*1024)
	if err != nil {
		return "", err
	}
	thumbPath := localPath + ".thumb.jpg"
	if info, err := os.Stat(thumbPath); err == nil && info.Size() > 0 {
		return thumbPath, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	waitCtx, waitCancel := context.WithTimeout(ctx, mediaSubprocessTimeout)
	defer waitCancel()
	select {
	case zipMediaSem <- struct{}{}:
		defer func() { <-zipMediaSem }()
	case <-waitCtx.Done():
		return "", waitCtx.Err()
	}

	if info, err := os.Stat(thumbPath); err == nil && info.Size() > 0 {
		return thumbPath, nil
	}
	if err := ensurePrivateCacheDir(filepath.Dir(thumbPath)); err != nil {
		return "", err
	}
	tmpFile, err := os.CreateTemp(filepath.Dir(thumbPath), ".zip-thumb-*.tmp.jpg")
	if err != nil {
		return "", err
	}
	tmpThumb := tmpFile.Name()
	_ = tmpFile.Chmod(0o600)
	_ = tmpFile.Close()
	ctx, cancel := context.WithTimeout(context.Background(), mediaSubprocessTimeout)
	cmd := procutil.HideWindow(exec.CommandContext(ctx, ffmpegBin, "-nostdin", "-protocol_whitelist", "file", "-format_whitelist", safeVideoFormatWhitelist, "-y", "-ss", "0.1", "-i", localPath, "-vframes", "1", "-vf", "scale='min(480,iw)':-2", "-q:v", "4", tmpThumb))
	runErr := cmd.Run()
	cancel()
	if runErr != nil {
		_ = os.Remove(tmpThumb)
		return "", runErr
	}
	_ = os.Chmod(tmpThumb, 0o600)
	if err := os.Rename(tmpThumb, thumbPath); err != nil {
		_ = os.Remove(tmpThumb)
		return "", err
	}
	return thumbPath, nil
}

func (p *Proxy) resolveSafeZipPath(ctx context.Context, uri, cascadeID string) (string, int, error) {
	if uri == "" && cascadeID == "" {
		return "", http.StatusBadRequest, errors.New("uri or cascade_id is required")
	}
	filePath, err := p.resolveFilePathForRequest(ctx, uri, cascadeID)
	if err != nil {
		if errors.Is(err, errAccessRestricted) {
			return "", http.StatusForbidden, errors.New("access to file is restricted")
		}
		slog.Warn("[WeChatArchive] failed to resolve zip path", "err", err)
		return "", http.StatusBadRequest, errors.New("failed to resolve file path")
	}
	if resolved, err := filepath.EvalSymlinks(filePath); err == nil {
		filePath = resolved
	}
	if !IsSafeReadableFilePath(filePath) {
		return "", http.StatusForbidden, errors.New("access to file is restricted")
	}
	st, err := os.Stat(filePath)
	if err != nil || st.IsDir() || !st.Mode().IsRegular() {
		return "", http.StatusNotFound, errors.New("file not found")
	}
	return filePath, http.StatusOK, nil
}

// HandleWeChatChatArchive handles GET /api/v1/files/wechat-chat?uri=...&cascade_id=...
func (p *Proxy) HandleWeChatChatArchive(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	uri := strings.TrimSpace(q.Get("uri"))
	cascadeID := strings.TrimSpace(q.Get("cascade_id"))

	filePath, status, err := p.resolveSafeZipPath(r.Context(), uri, cascadeID)
	if err != nil {
		errCode := "invalid_file"
		if status == http.StatusForbidden {
			errCode = ErrCodeFileAccessRestricted
		}
		writeAttachmentError(w, status, errCode, err.Error())
		return
	}

	archive, err := parseWeChatZipFileWithValidator(filePath, IsSafeReadableFilePath)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			writeAttachmentError(w, http.StatusForbidden, ErrCodeFileAccessRestricted, "access to file is restricted")
			return
		}
		slog.Warn("[WeChatArchive] failed to parse zip archive", "err", err)
		writeAttachmentError(w, http.StatusUnprocessableEntity, "parse_failed", "failed to parse zip archive")
		return
	}

	data, err := json.Marshal(archive)
	if err != nil {
		slog.Warn("[WeChatArchive] failed to encode archive", "err", err)
		writeAttachmentError(w, http.StatusInternalServerError, "encode_failed", "failed to encode archive")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

// HandleZipEntry handles GET /api/v1/files/zip-entry?uri=...&entry=...&thumb=1
func (p *Proxy) HandleZipEntry(w http.ResponseWriter, r *http.Request) {
	w = wrapLangResponseWriter(w, r)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	uri := strings.TrimSpace(q.Get("uri"))
	cascadeID := strings.TrimSpace(q.Get("cascade_id"))
	entryParam := normalizeZipEntryPath(strings.TrimSpace(q.Get("entry")))
	wantThumb := q.Get("thumb") == "1" || q.Get("thumb") == "true"

	if entryParam == "" {
		http.Error(w, "entry is required", http.StatusBadRequest)
		return
	}

	filePath, status, err := p.resolveSafeZipPath(r.Context(), uri, cascadeID)
	if err != nil {
		if status == http.StatusForbidden {
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
		}
		http.Error(w, err.Error(), status)
		return
	}

	zf, zr, err := openZipNoFollowWithValidator(filePath, IsSafeReadableFilePath)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			w.Header().Set(HeaderMgyError, ErrCodeFileAccessRestricted)
			http.Error(w, "access to file is restricted", http.StatusForbidden)
			return
		}
		http.Error(w, "failed to open zip archive", http.StatusUnprocessableEntity)
		return
	}
	defer zf.Close()

	lookup := buildZipEntryLookup(zr.File)
	entryFile, normPath := lookup.findMedia(entryParam)
	if entryFile == nil {
		http.Error(w, "entry not found", http.StatusNotFound)
		return
	}

	if wantThumb {
		if !isSafeZipVideoEntry(normPath, entryFile) {
			http.Error(w, "thumbnail only supported for video entries", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodHead {
			thumbName := path.Base(normPath) + ".jpg"
			applySafeFileServeHeaders(w, thumbName, "image/jpeg", false)
			w.Header().Set("Cache-Control", "private, max-age=604800")
			w.WriteHeader(http.StatusOK)
			return
		}
		thumbPath, err := generateZipVideoThumb(r.Context(), filePath, entryFile)
		if err != nil {
			http.Error(w, "thumbnail unavailable", http.StatusNotFound)
			return
		}
		tf, err := os.Open(thumbPath)
		if err != nil {
			http.Error(w, "thumbnail unavailable", http.StatusNotFound)
			return
		}
		defer tf.Close()
		tfi, err := tf.Stat()
		if err != nil {
			http.Error(w, "thumbnail unavailable", http.StatusNotFound)
			return
		}
		if enforceRawFileTransferLimits(w, r, tfi.Size(), false, false) {
			return
		}
		thumbName := path.Base(normPath) + ".jpg"
		applySafeFileServeHeaders(w, thumbName, "image/jpeg", false)
		w.Header().Set("Cache-Control", "private, max-age=604800")
		http.ServeContent(w, r, thumbName, tfi.ModTime(), tf)
		return
	}

	baseName := path.Base(normPath)
	ext := strings.ToLower(path.Ext(baseName))
	forceDownload := q.Get("download") == "1"
	explicitCT := safeServeContentTypeForExt(ext)
	if explicitCT == "" {
		explicitCT = "application/octet-stream"
	}

	declaredSize := int64(entryFile.UncompressedSize64)
	if entryFile.UncompressedSize64 > uint64(math.MaxInt64) {
		declaredSize = maxWeChatZipEntryReadBytes + 1
	}
	if enforceRawFileTransferLimits(w, r, declaredSize, forceDownload, true) {
		return
	}
	if entryFile.UncompressedSize64 > maxWeChatZipEntryReadBytes {
		http.Error(w, "zip entry exceeds size limit", http.StatusRequestEntityTooLarge)
		return
	}

	// Serve HEAD from ZIP metadata without decompressing or materializing up to 256 MiB to disk.
	if r.Method == http.MethodHead {
		applySafeFileServeHeaders(w, baseName, explicitCT, forceDownload)
		w.Header().Set("Cache-Control", "private, max-age=604800, must-revalidate")
		w.Header().Set("Content-Length", strconv.FormatInt(declaredSize, 10))
		if !entryFile.Modified.IsZero() {
			w.Header().Set("Last-Modified", entryFile.Modified.UTC().Format(http.TimeFormat))
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	if entryFile.UncompressedSize64 <= maxWeChatZipEntryMemBytes {
		src, err := entryFile.Open()
		if err != nil {
			http.Error(w, "failed to open zip entry", http.StatusInternalServerError)
			return
		}
		defer src.Close()
		payload, err := io.ReadAll(io.LimitReader(src, maxWeChatZipEntryMemBytes+1))
		if err != nil {
			http.Error(w, "failed to read zip entry", http.StatusInternalServerError)
			return
		}
		if int64(len(payload)) > maxWeChatZipEntryMemBytes {
			http.Error(w, "zip entry exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}
		if int64(len(payload)) != declaredSize && enforceRawFileTransferLimits(w, r, int64(len(payload)), forceDownload, true) {
			return
		}
		applySafeFileServeHeaders(w, baseName, explicitCT, forceDownload)
		w.Header().Set("Cache-Control", "private, max-age=604800, must-revalidate")
		http.ServeContent(w, r, baseName, entryFile.Modified, bytes.NewReader(payload))
		return
	}

	effectiveMax := effectiveZipEntryReadLimit(r, forceDownload, true)
	localPath, err := materializeZipEntryFileLimited(filePath, entryFile, effectiveMax)
	if err != nil {
		if strings.Contains(err.Error(), "exceeds size limit") {
			if enforceRawFileTransferLimits(w, r, effectiveMax+1, forceDownload, true) {
				return
			}
			http.Error(w, "zip entry exceeds size limit", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "failed to extract zip entry", http.StatusInternalServerError)
		return
	}
	lf, err := os.Open(localPath)
	if err != nil {
		http.Error(w, "failed to read zip entry", http.StatusInternalServerError)
		return
	}
	defer lf.Close()
	lfi, err := lf.Stat()
	if err != nil {
		http.Error(w, "failed to stat zip entry", http.StatusInternalServerError)
		return
	}
	if enforceRawFileTransferLimits(w, r, lfi.Size(), forceDownload, true) {
		return
	}
	applySafeFileServeHeaders(w, baseName, explicitCT, forceDownload)
	w.Header().Set("Cache-Control", "private, max-age=604800, must-revalidate")
	http.ServeContent(w, r, baseName, lfi.ModTime(), lf)
}

func effectiveZipEntryReadLimit(r *http.Request, forceDownload, checkInlineGuard bool) int64 {
	limit := int64(maxWeChatZipEntryReadBytes)
	isRelay := e2ee.IsRelayTransport(r.Context()) || e2ee.IsE2EEDecrypted(r.Context())
	if isRelay && e2ee.MaxRelayResponseBytes > 0 && e2ee.MaxRelayResponseBytes < limit {
		limit = e2ee.MaxRelayResponseBytes
	}
	prefs := GetActiveFileTransferPrefs()
	if prefs.MaxDownloadMB > 0 {
		if dlCap := int64(prefs.MaxDownloadMB) * 1024 * 1024; dlCap < limit {
			limit = dlCap
		}
	}
	if checkInlineGuard && !forceDownload && r.URL.Query().Get("inline_guard") == "1" && prefs.MaxPreviewMB > 0 {
		if prevCap := int64(prefs.MaxPreviewMB) * 1024 * 1024; prevCap < limit {
			limit = prevCap
		}
	}
	return limit
}
