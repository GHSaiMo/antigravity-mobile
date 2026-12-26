package cockpit

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/config"
)

const (
	userInputStepType  = 14
	slashUsageScanTTL  = 2 * time.Minute
	maxSlashUsageFiles = 400
)

var (
	skillDefPathRe = regexp.MustCompile(`[/\\]skills[/\\]([a-zA-Z0-9_-]+)[/\\]SKILL\.md`)

	// Known Antigravity system slash commands eligible for history frequency tracking.
	knownSystemSlashCommands = []string{
		"plan",
		"grill-me",
		"boost",
		"goal",
		"teamwork",
		"swarm",
		"workflow",
		"learn",
		"automation",
		"compact",
		"btw",
	}

	// Map internal built-in skill directory names back to their user-facing slash command name.
	skillAliasToSlashName = map[string]string{
		"native_swarm": "swarm",
	}

	slashUsageMu        sync.Mutex
	slashUsageScanMu    sync.Mutex
	slashUsageHome      string
	slashUsageLastScan  time.Time
	slashUsageFileCache = map[string]slashUsageFileEntry{}
	slashUsageLiveHits  = map[string]int{}
)

type slashUsageFileEntry struct {
	size    int64
	modNano int64
	walSize int64
	walMod  int64
	counts  map[string]int
}

// ResetSlashUsageCache clears the in-memory scan and live usage caches (used by tests).
func ResetSlashUsageCache() {
	slashUsageMu.Lock()
	defer slashUsageMu.Unlock()
	slashUsageHome = ""
	slashUsageLastScan = time.Time{}
	slashUsageFileCache = map[string]slashUsageFileEntry{}
	slashUsageLiveHits = map[string]int{}
}

// RecordSlashCommandUsage increments the live in-memory usage count for a slash command
// sent through the gateway so mobile/web clients see updated top-used rankings immediately.
func RecordSlashCommandUsage(name string) {
	clean := normalizeSlashUsageName(name)
	if clean == "" {
		return
	}
	slashUsageMu.Lock()
	defer slashUsageMu.Unlock()
	_, scopeKey := slashUsageConversationDirs()
	if scopeKey != "" {
		if slashUsageHome == "" {
			slashUsageHome = scopeKey
		} else if slashUsageHome != scopeKey {
			slashUsageHome = scopeKey
			slashUsageLastScan = time.Time{}
			slashUsageFileCache = map[string]slashUsageFileEntry{}
			slashUsageLiveHits = map[string]int{}
		}
	}
	slashUsageLiveHits[clean]++
}

func normalizeSlashUsageName(raw string) string {
	name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(raw), "/"))
	if name == "" {
		return ""
	}
	if mapped, ok := skillAliasToSlashName[name]; ok {
		return mapped
	}
	return name
}

func slashUsageConversationDirs() ([]string, string) {
	roots := antigravityDataRootsForHistory()
	dirs := make([]string, 0, len(roots))
	for _, r := range roots {
		dirs = append(dirs, filepath.Join(r.dir, "conversations"))
	}
	scopeKey := "normal:" + strings.Join(dirs, "\x00")
	if config.StrictAntigravityDataDirEnabled() {
		scopeKey = "strict:" + config.GetDataDir() + ":" + strings.Join(dirs, "\x00")
	}
	return dirs, scopeKey
}

// GetSlashCommandUsageStats scans local Antigravity Desktop and CLI conversation SQLite DBs
// (pure-Go read-only, incrementally cached by file mtime/size) and merges live gateway hits.
func GetSlashCommandUsageStats() map[string]int {
	dirs, scopeKey := slashUsageConversationDirs()
	if len(dirs) == 0 && !config.StrictAntigravityDataDirEnabled() {
		return nil
	}

	slashUsageMu.Lock()
	if slashUsageHome != scopeKey {
		slashUsageHome = scopeKey
		slashUsageLastScan = time.Time{}
		slashUsageFileCache = map[string]slashUsageFileEntry{}
		slashUsageLiveHits = map[string]int{}
	}
	needsScan := slashUsageLastScan.IsZero() || time.Since(slashUsageLastScan) >= slashUsageScanTTL
	slashUsageMu.Unlock()

	if needsScan {
		// Serialize filesystem/SQLite scans on slashUsageScanMu without holding slashUsageMu,
		// so RecordSlashCommandUsage on chat sends never blocks behind up to 400 SQLite reads.
		slashUsageScanMu.Lock()
		slashUsageMu.Lock()
		if slashUsageHome != scopeKey {
			slashUsageHome = scopeKey
			slashUsageLastScan = time.Time{}
			slashUsageFileCache = map[string]slashUsageFileEntry{}
			slashUsageLiveHits = map[string]int{}
		}
		stillNeeds := slashUsageLastScan.IsZero() || time.Since(slashUsageLastScan) >= slashUsageScanTTL
		var prevMeta map[string]slashUsageFileEntry
		if stillNeeds {
			prevMeta = make(map[string]slashUsageFileEntry, len(slashUsageFileCache))
			for k, v := range slashUsageFileCache {
				prevMeta[k] = slashUsageFileEntry{
					size:    v.size,
					modNano: v.modNano,
					walSize: v.walSize,
					walMod:  v.walMod,
				}
			}
		}
		slashUsageMu.Unlock()

		if stillNeeds {
			updated, seenPaths := scanSlashUsageUnlocked(dirs, prevMeta)
			now := time.Now()
			slashUsageMu.Lock()
			if slashUsageHome == scopeKey {
				for k, v := range updated {
					slashUsageFileCache[k] = v
				}
				for p := range slashUsageFileCache {
					if !seenPaths[p] {
						delete(slashUsageFileCache, p)
					}
				}
				slashUsageLastScan = now
			}
			slashUsageMu.Unlock()
		}
		slashUsageScanMu.Unlock()
	}

	slashUsageMu.Lock()
	defer slashUsageMu.Unlock()
	if slashUsageHome != scopeKey {
		return nil
	}
	merged := make(map[string]int, len(slashUsageLiveHits)+16)
	for _, entry := range slashUsageFileCache {
		for k, v := range entry.counts {
			merged[k] += v
		}
	}
	for k, v := range slashUsageLiveHits {
		merged[k] += v
	}
	if len(merged) == 0 {
		return nil
	}
	return merged
}

func scanSlashUsageUnlocked(dirs []string, prevMeta map[string]slashUsageFileEntry) (map[string]slashUsageFileEntry, map[string]bool) {

	updated := make(map[string]slashUsageFileEntry)
	seenPaths := make(map[string]bool)

	type dbCandidate struct {
		path    string
		size    int64
		modNano int64
	}
	var candidates []dbCandidate
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".db") {
				continue
			}
			info, err := ent.Info()
			if err != nil || info.Size() < 100 {
				continue
			}
			candidates = append(candidates, dbCandidate{
				path:    filepath.Join(dir, ent.Name()),
				size:    info.Size(),
				modNano: info.ModTime().UnixNano(),
			})
		}
	}

	// Sort newest-first so the 400-file cap always keeps the most recently active conversations
	// rather than dropping newer UUIDs that sort later alphabetically.
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modNano != candidates[j].modNano {
			return candidates[i].modNano > candidates[j].modNano
		}
		return candidates[i].path < candidates[j].path
	})
	if len(candidates) > maxSlashUsageFiles {
		candidates = candidates[:maxSlashUsageFiles]
	}

	for _, cand := range candidates {
		dbPath := cand.path
		seenPaths[dbPath] = true

		var walSize, walMod int64
		if walInfo, wErr := os.Stat(dbPath + "-wal"); wErr == nil {
			walSize = walInfo.Size()
			walMod = walInfo.ModTime().UnixNano()
		}

		if prev, ok := prevMeta[dbPath]; ok &&
			prev.size == cand.size &&
			prev.modNano == cand.modNano &&
			prev.walSize == walSize &&
			prev.walMod == walMod {
			continue
		}

		counts, err := readUserStepSlashUsagePureGo(dbPath)
		if err != nil {
			continue
		}
		updated[dbPath] = slashUsageFileEntry{
			size:    cand.size,
			modNano: cand.modNano,
			walSize: walSize,
			walMod:  walMod,
			counts:  counts,
		}
	}

	return updated, seenPaths
}

func readUserStepSlashUsagePureGo(dbPath string) (map[string]int, error) {
	var counts map[string]int
	err := withPureSQLiteDB(dbPath, func(db *pureSQLiteDB) error {
		rootPage, createSQL, found, err := db.findTableSchema("steps")
		if err != nil || !found {
			return err
		}
		if isWithoutRowIDSQL(createSQL) {
			return errors.New("WITHOUT ROWID steps table unsupported by pure-Go reader")
		}

		stepTypeIdx := parseSQLiteTableColumnIndex(createSQL, "step_type")
		if stepTypeIdx < 0 {
			stepTypeIdx = 1
		}
		payloadIdx := parseSQLiteTableColumnIndex(createSQL, "step_payload")
		if payloadIdx < 0 {
			payloadIdx = 9
		}

		out := make(map[string]int)
		visited := make(map[uint32]bool)
		needed := makeNeededColsMask(stepTypeIdx, payloadIdx)
		err = db.walkTableBTreeProjectedFiltered(rootPage, visited, needed, sqliteInlineIntFilter{
			colIdx: stepTypeIdx,
			want:   userInputStepType,
			active: true,
		}, func(row sqliteRow) error {
			if stepTypeIdx >= len(row.Values) || payloadIdx >= len(row.Values) {
				return nil
			}
			st, ok := asInt64(row.Values[stepTypeIdx])
			if !ok || st != userInputStepType {
				return nil
			}
			var payload []byte
			switch v := row.Values[payloadIdx].(type) {
			case []byte:
				payload = v
			case string:
				payload = []byte(v)
			default:
				return nil
			}
			if len(payload) == 0 {
				return nil
			}
			for _, cmd := range extractSlashCommandsFromUserPayload(payload) {
				out[cmd]++
			}
			return nil
		})
		if err != nil {
			return err
		}
		if len(out) > 0 {
			counts = out
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return counts, nil
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case float64:
		return int64(n), true
	default:
		return 0, false
	}
}

func isASCIIWordOrPathByte(b byte) bool {
	return (b >= 'a' && b <= 'z') ||
		(b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') ||
		b == '_' || b == '-' || b == '.' || b == '/' || b == ':'
}

func isSlashTrailingBoundary(b byte) bool {
	return b == ' ' || b == '\n' || b == '\r' || b == '\t' || b < 0x20
}

// extractSlashCommandsFromUserPayload returns the deduplicated slash command / skill names
// invoked in a single USER_INPUT protobuf payload.
func extractSlashCommandsFromUserPayload(payload []byte) []string {
	seen := make(map[string]bool)
	var out []string
	add := func(raw string) {
		name := normalizeSlashUsageName(raw)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		out = append(out, name)
	}

	// 1. Structured skill definitionPath markers (.../skills/<name>/SKILL.md).
	for _, m := range skillDefPathRe.FindAllSubmatch(payload, -1) {
		if len(m) >= 2 {
			add(string(m[1]))
		}
	}

	// 2. Leading or whitespace-delimited /<system-cmd> tokens in userResponse/items.
	for _, cmd := range knownSystemSlashCommands {
		needle := []byte("/" + cmd)
		offset := 0
		for {
			idx := bytes.Index(payload[offset:], needle)
			if idx < 0 {
				break
			}
			absIdx := offset + idx
			endIdx := absIdx + len(needle)
			offset = endIdx

			// Ensure the byte preceding "/" is not a path/URL/identifier character.
			// Note: In protobuf wire format, a length-delimited string starts with a varint length byte,
			// which may be a printable ASCII byte (e.g. 0x62 'b' for len 98) right after tag 0x12/0x0a.
			prevOK := absIdx == 0 || !isASCIIWordOrPathByte(payload[absIdx-1])
			if !prevOK && absIdx >= 2 && (payload[absIdx-2] == 0x12 || payload[absIdx-2] == 0x0a || payload[absIdx-2] == 0x1a) {
				prevOK = true
			}
			if !prevOK {
				continue
			}
			if endIdx < len(payload) && !isSlashTrailingBoundary(payload[endIdx]) {
				continue
			}
			add(cmd)
			break
		}
	}
	return out
}
