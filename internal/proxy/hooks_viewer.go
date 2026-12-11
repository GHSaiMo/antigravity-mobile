package proxy

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const hooksViewerMaxFileBytes = 512 * 1024

var (
	workspaceHooksSubdirs = []string{".agents", ".agent", "_agents", "_agent"}
	flatHookEvents        = []string{"SessionStart", "PreInvocation", "PostInvocation", "Stop"}
	groupedHookEvents     = []string{"PreToolUse", "PostToolUse"}

	errHookSymlink  = errors.New("refusing symlink in hooks.json path")
	errHookTooLarge = errors.New("hooks.json exceeds 512 KiB size limit")
	errHookNotReg   = errors.New("hooks.json is not a regular file")

	// Credential redaction patterns aligned with internal/notifier/sanitize.go
	// (defined locally because internal/notifier imports internal/proxy).
	hookPemFullRE      = regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----.*?-----END [A-Z0-9 ]*PRIVATE KEY-----`)
	hookPemHeaderRE    = regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----(?:[\r\n]+[A-Za-z0-9+/=]{16,}|[ \t]+[A-Za-z0-9+/=]{16,})*`)
	hookURLUserInfoRE  = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@]+:)[^@\s/]+(@)`)
	hookAuthSchemeRE   = regexp.MustCompile(`(?i)\b(Bearer|Basic)\s+[A-Za-z0-9._~+/=-]{6,}`)
	hookYa29TokenRE    = regexp.MustCompile(`\bya29\.[A-Za-z0-9._-]+`)
	hookGoogleRefRE    = regexp.MustCompile(`1//[A-Za-z0-9_-]{6,}`)
	hookJWTTokenRE     = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]{6,}\.[A-Za-z0-9_-]+`)
	hookSkTokenRE      = regexp.MustCompile(`\b(?:sk|rk|pk)-[A-Za-z0-9_-]{8,}`)
	hookStripeKeyRE    = regexp.MustCompile(`\b(sk_live_|sk_test_|pk_live_|pk_test_|rk_live_|rk_test_)[A-Za-z0-9_-]{8,}`)
	hookGoogleAPIKeyRE = regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{16,}`)
	hookGhPatRE        = regexp.MustCompile(`\bgithub_pat_[A-Za-z0-9_]{12,}`)
	hookGhTokenRE      = regexp.MustCompile(`\bgh[pousr]_[A-Za-z0-9_]{12,}`)
	hookAWSAccessRE    = regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)
	hookSlackTokenRE   = regexp.MustCompile(`\bxox[baprs]-[A-Za-z0-9-]{10,}`)
	hookKVAssignRE     = regexp.MustCompile(`(?i)((?:['"]?)\b(?:[a-z0-9_.-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key|private[-_]?key|access[-_]?key|auth[-_]?key)|key)(?:['"]?)\s*=\s*)(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"&,;)}\]]+)`)
	hookKVColonRE      = regexp.MustCompile(`(?i)((?:['"]?)\b[a-z0-9_.-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key|private[-_]?key|access[-_]?key|auth[-_]?key)(?:['"]?)\s*:\s*)(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"&,;)}\]]+)`)
	hookCLISecretRE    = regexp.MustCompile(`(?i)((?:^|\s)--?(?:[a-z0-9_-]*?(?:token|secret[-_]?key|secret|password|passwd|api[-_]?key)|pass|key)\b(?:\s*=\s*|\s+))(?:"[^"\r\n]+"|'[^'\r\n]+'|[^\s'"]+)`)
)

// HookHandlerSummary is a sanitized, read-only summary of a single command handler inside hooks.json.
type HookHandlerSummary struct {
	Event          string `json:"event"`
	Matcher        string `json:"matcher,omitempty"`
	Type           string `json:"type"`
	CommandPreview string `json:"commandPreview"`
	TimeoutSec     int    `json:"timeoutSec,omitempty"`
}

// HookEntrySummary summarizes one named lifecycle hook in global, workspace-root, or
// installed Agent Plugins 1.1.0 hooks.json (plugin hooks are strictly read-only).
type HookEntrySummary struct {
	Name       string               `json:"name"`
	Scope      string               `json:"scope"`                // "global", "workspace", or "plugin"
	SourceDir  string               `json:"sourceDir,omitempty"`  // e.g. ".agents" for workspace hooks
	PluginName string               `json:"pluginName,omitempty"` // populated for Agent Plugins 1.1.0 hooks
	FilePath   string               `json:"filePath"`
	Enabled    bool                 `json:"enabled"`
	Managed    bool                 `json:"managed,omitempty"`
	ReadOnly   bool                 `json:"readOnly,omitempty"` // true for plugin-bundled hooks
	FailMode   string               `json:"failMode,omitempty"` // "fail_open" (2.39.0+ user/workspace PreToolUse) | "fail_closed"
	Events     []string             `json:"events"`
	Handlers   []HookHandlerSummary `json:"handlers"`
}

// HookWarning reports a non-fatal issue encountered while inspecting a hooks.json file
// (for example, invalid JSON, oversized file, or a rejected symlink).
type HookWarning struct {
	Scope     string `json:"scope"`
	SourceDir string `json:"sourceDir,omitempty"`
	FilePath  string `json:"filePath"`
	Code      string `json:"code"` // "symlink_rejected", "too_large", "invalid_json", "not_regular", "read_error"
	Message   string `json:"message"`
}

// HooksListResponse is returned by GET /gateway/hooks and POST /gateway/hooks/toggle.
// It inspects global (~/.gemini/config/hooks.json) and workspace-root ({.agents,.agent,_agents,_agent}/hooks.json)
// files only; plugin-bundled hooks are not included.
type HooksListResponse struct {
	GlobalPath    string             `json:"globalPath"`
	WorkspacePath string             `json:"workspacePath,omitempty"`
	Hooks         []HookEntrySummary `json:"hooks"`
	Warnings      []HookWarning      `json:"warnings,omitempty"`
}

type hookToggleRequest struct {
	Scope         string `json:"scope"`
	WorkspacePath string `json:"workspacePath,omitempty"`
	WorkspaceURI  string `json:"workspaceUri,omitempty"`
	SourceDir     string `json:"sourceDir,omitempty"`
	Name          string `json:"name"`
	Enabled       *bool  `json:"enabled"`
}

func isAllowedWorkspaceHookSubdir(dir string) bool {
	for _, candidate := range workspaceHooksSubdirs {
		if dir == candidate {
			return true
		}
	}
	return false
}

func sameHookFilePath(a, b string) bool {
	ca := filepath.Clean(strings.TrimSpace(a))
	cb := filepath.Clean(strings.TrimSpace(b))
	if ca == "" || cb == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		return strings.EqualFold(ca, cb)
	}
	return ca == cb
}

// pathHasRelativeSubpath reports whether target sits inside anchor without escaping via "..".
func pathHasRelativeSubpath(anchor, target string) (string, bool) {
	ca := filepath.Clean(strings.TrimSpace(anchor))
	ct := filepath.Clean(strings.TrimSpace(target))
	if ca == "" || ct == "" {
		return "", false
	}
	rel, err := filepath.Rel(ca, ct)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	return rel, true
}

// ensureNoSymlinkBelowAnchor checks every existing path component strictly below anchor
// (both intermediate directories and the leaf file) and rejects symlinks. Checking strictly
// below anchor avoids false positives on OS-level root aliases such as macOS /var -> /private/var.
func ensureNoSymlinkBelowAnchor(anchor, target string) error {
	rel, ok := pathHasRelativeSubpath(anchor, target)
	if !ok {
		if isSymlinkPath(target) || isSymlinkPath(filepath.Dir(target)) {
			return errHookSymlink
		}
		return nil
	}
	cur := filepath.Clean(anchor)
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		if part == "" || part == "." {
			continue
		}
		cur = filepath.Join(cur, part)
		fi, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				// Remaining components do not exist yet (e.g. before MkdirAll).
				return nil
			}
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return errHookSymlink
		}
	}
	return nil
}

func resolveGlobalHooksAnchor(target string) string {
	home, err := os.UserHomeDir()
	if err == nil && strings.TrimSpace(home) != "" {
		if _, ok := pathHasRelativeSubpath(home, target); ok {
			return home
		}
		if realHome, rErr := filepath.EvalSymlinks(home); rErr == nil && realHome != "" {
			if _, ok := pathHasRelativeSubpath(realHome, target); ok {
				return realHome
			}
		}
	}
	tmp := os.TempDir()
	if strings.TrimSpace(tmp) != "" {
		if _, ok := pathHasRelativeSubpath(tmp, target); ok {
			return tmp
		}
		if realTmp, rErr := filepath.EvalSymlinks(tmp); rErr == nil && realTmp != "" {
			if _, ok := pathHasRelativeSubpath(realTmp, target); ok {
				return realTmp
			}
		}
	}
	return ""
}

func ensureNoSymlinkInGlobalHooksPath(target string) error {
	if strings.TrimSpace(target) == "" || !isSafeAbsoluteHookPath(target) {
		return errors.New("invalid global hooks.json path")
	}
	anchor := resolveGlobalHooksAnchor(target)
	if anchor != "" {
		return ensureNoSymlinkBelowAnchor(anchor, target)
	}
	// Fallback for explicit MGY_HOOKS_CONFIG_PATH outside HOME and TempDir:
	// verify every existing ancestor up to filesystem root is non-symlinked.
	cur := filepath.Clean(target)
	for {
		if isSymlinkPath(cur) {
			return errHookSymlink
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return nil
}

func makeHooksFinalPathValidator(expectedAnchor, target string) func(string) bool {
	if expectedAnchor != "" {
		if rel, ok := pathHasRelativeSubpath(expectedAnchor, target); ok {
			if realAnchor, err := filepath.EvalSymlinks(expectedAnchor); err == nil && realAnchor != "" {
				expected := filepath.Join(realAnchor, rel)
				return func(finalPath string) bool {
					return sameHookFilePath(finalPath, expected) && isResolvedPathWithinRoots(finalPath, []string{realAnchor})
				}
			}
		}
	}
	parent := filepath.Dir(target)
	base := filepath.Base(target)
	if realParent, err := filepath.EvalSymlinks(parent); err == nil && realParent != "" {
		expected := filepath.Join(realParent, base)
		return func(finalPath string) bool {
			return sameHookFilePath(finalPath, expected)
		}
	}
	return func(finalPath string) bool {
		return sameHookFilePath(finalPath, target)
	}
}

func readHooksRawBytes(anchor, target string) ([]byte, error) {
	if strings.TrimSpace(target) == "" {
		return nil, os.ErrNotExist
	}
	if anchor == "" {
		if err := ensureNoSymlinkInGlobalHooksPath(target); err != nil {
			return nil, err
		}
	} else {
		if err := ensureNoSymlinkBelowAnchor(anchor, target); err != nil {
			return nil, err
		}
	}

	validator := makeHooksFinalPathValidator(anchor, target)
	f, err := openRegularNoFollowWithValidator(target, validator)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, os.ErrNotExist
		}
		if isSymlinkPath(target) {
			return nil, errHookSymlink
		}
		return nil, err
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, errHookNotReg
	}
	if fi.Size() > hooksViewerMaxFileBytes {
		return nil, errHookTooLarge
	}
	if fi.Size() == 0 {
		return nil, nil
	}
	raw, err := io.ReadAll(io.LimitReader(f, hooksViewerMaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > hooksViewerMaxFileBytes {
		return nil, errHookTooLarge
	}
	return raw, nil
}

func readGlobalHooksRawBytes(globalPath string) ([]byte, error) {
	return readHooksRawBytes(resolveGlobalHooksAnchor(globalPath), globalPath)
}

func readHooksJSONFile(anchor, path string) (map[string]json.RawMessage, error) {
	raw, err := readHooksRawBytes(anchor, path)
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return map[string]json.RawMessage{}, nil
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	if root == nil {
		return nil, errors.New("hooks.json root must be a JSON object")
	}
	return root, nil
}

type rawHookHandler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

type rawHookMatcherGroup struct {
	Matcher string           `json:"matcher"`
	Hooks   []rawHookHandler `json:"hooks"`
}

func truncateHookCommandHead(s string, maxRunes int) string {
	clean := redactSensitiveForAI(s)
	runes := []rune(clean)
	if len(runes) <= maxRunes {
		return clean
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}

// marshalHooksJSON encodes v to JSON without HTML-escaping shell operators (<, >, &),
// keeping git-tracked workspace hooks.json files readable and diff-friendly.
func marshalHooksJSON(v any, indent string) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if indent != "" {
		enc.SetIndent("", indent)
	}
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sanitizeHookCommandPreview redacts credentials in hook shell commands (aligned with
// internal/notifier/sanitize.go, covering Bearer/Basic, URL userinfo, space-separated CLI flags,
// PEM blocks, JWTs, OAuth/provider tokens, and key=val / key:val assignments).
func sanitizeHookCommandPreview(cmd string) string {
	s := strings.TrimSpace(cmd)
	if s == "" {
		return ""
	}
	if strings.Contains(s, "PRIVATE KEY") {
		s = hookPemFullRE.ReplaceAllString(s, "[PRIVATE KEY REDACTED]")
		s = hookPemHeaderRE.ReplaceAllString(s, "[PRIVATE KEY REDACTED]")
	}
	s = hookURLUserInfoRE.ReplaceAllString(s, "${1}[REDACTED]${2}")
	s = hookAuthSchemeRE.ReplaceAllString(s, "$1 [REDACTED]")
	s = hookYa29TokenRE.ReplaceAllString(s, "ya29.[REDACTED]")
	s = hookGoogleRefRE.ReplaceAllString(s, "1//[REDACTED]")
	s = hookJWTTokenRE.ReplaceAllString(s, "eyJ[REDACTED]")
	s = hookSkTokenRE.ReplaceAllString(s, "sk-[REDACTED]")
	s = hookStripeKeyRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookGoogleAPIKeyRE.ReplaceAllString(s, "AIza[REDACTED]")
	s = hookGhPatRE.ReplaceAllString(s, "github_pat_[REDACTED]")
	s = hookGhTokenRE.ReplaceAllString(s, "gh_[REDACTED]")
	s = hookAWSAccessRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookSlackTokenRE.ReplaceAllString(s, "xox-[REDACTED]")
	s = hookKVAssignRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookKVColonRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = hookCLISecretRE.ReplaceAllString(s, "${1}[REDACTED]")
	s = redactRehydrateText(s)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return truncateHookCommandHead(strings.TrimSpace(s), 240)
}

func classifyHookWarningForLang(lang, scope, sourceDir, filePath string, err error) HookWarning {
	w := HookWarning{
		Scope:     scope,
		SourceDir: sourceDir,
		FilePath:  filePath,
	}
	switch {
	case errors.Is(err, errHookSymlink) || errors.Is(err, os.ErrPermission):
		w.Code = "symlink_rejected"
		w.Message = i18n.T20For(
			lang,
			"已拒绝符号链接或受限的 hooks.json 路径",
			"已拒絕符號連結或受限的 hooks.json 路徑",
			"Rejected symlinked or restricted hooks.json path",
			"シンボリックリンクまたは制限された hooks.json パスを拒否しました",
			"Sembolik bağlantılı veya kısıtlı hooks.json yolu reddedildi",
			"Đã từ chối đường dẫn hooks.json dạng liên kết tượng trưng hoặc bị hạn chế",
			"심볼릭 링크이거나 제한된 hooks.json 경로가 거부되었습니다",
			"Caminho hooks.json com link simbólico ou restrito rejeitado",
			"Отклонён символьный или ограниченный путь hooks.json",
			"Se rechazó una ruta de hooks.json con enlace simbólico o restringida",
			"Symlink- oder eingeschränkter hooks.json-Pfad wurde abgelehnt",
			"Chemin hooks.json lien symbolique ou restreint rejeté",
			"Jalur hooks.json symlink atau terbatas ditolak",
			"ปฏิเสธเส้นทาง hooks.json ที่เป็น symlink หรือถูกจำกัดสิทธิ์",
			"Percorso hooks.json con collegamento simbolico o con restrizioni rifiutato",
			"Odrzucono ścieżkę hooks.json będącą dowiązaniem symbolicznym lub z ograniczonym dostępem",
			"تم رفض مسار hooks.json ذي الرابط الرمزي أو المقيّد",
			"Відхилено символічне посилання або обмежений шлях hooks.json",
			"נדחה נתיב hooks.json עם קישור סמלי או גישה מוגבלת",
			"Laluan hooks.json pautan simbolik atau terhad ditolak",
		)
	case errors.Is(err, errHookTooLarge):
		w.Code = "too_large"
		w.Message = i18n.Sprintf20For(
			lang,
			"已跳过超过 %d KiB 大小限制的 hooks.json",
			"已略過超過 %d KiB 大小限制的 hooks.json",
			"Skipped hooks.json exceeding %d KiB limit",
			"%d KiB の上限を超える hooks.json をスキップしました",
			"%d KiB sınırını aşan hooks.json atlandı",
			"Đã bỏ qua hooks.json vượt quá giới hạn %d KiB",
			"%d KiB 제한을 초과한 hooks.json을 건너뛰었습니다",
			"hooks.json ignorado por exceder o limite de %d KiB",
			"Файл hooks.json пропущен: превышен лимит %d КиБ",
			"Se omitió hooks.json por superar el límite de %d KiB",
			"hooks.json übersprungen: Limit von %d KiB überschritten",
			"hooks.json ignoré : dépasse la limite de %d Kio",
			"Melewati hooks.json yang melebihi batas %d KiB",
			"ข้าม hooks.json เนื่องจากมีขนาดเกินขีดจำกัด %d KiB",
			"File hooks.json saltato: supera il limite di %d KiB",
			"Pominięto plik hooks.json przekraczający limit %d KiB",
			"تم تخطي hooks.json لتجاوزه الحد البالغ %d KiB",
			"Пропущено hooks.json, що перевищує ліміт %d КіБ",
			"דילוג על hooks.json החורג ממגבלת %d KiB",
			"Melangkau hooks.json yang melebihi had %d KiB",
			hooksViewerMaxFileBytes/1024,
		)
	case errors.Is(err, errHookNotReg):
		w.Code = "not_regular"
		w.Message = i18n.T20For(
			lang,
			"已跳过非常规文件的 hooks.json 条目",
			"已略過非常規檔案的 hooks.json 項目",
			"Skipped non-regular hooks.json entry",
			"通常ファイルではない hooks.json エントリをスキップしました",
			"Normal dosya olmayan hooks.json girişi atlandı",
			"Đã bỏ qua mục hooks.json không phải tệp thông thường",
			"일반 파일이 아닌 hooks.json 항목을 건너뛰었습니다",
			"Entrada hooks.json que não é arquivo regular ignorada",
			"Пропущена запись hooks.json, не являющаяся обычным файлом",
			"Se omitió la entrada hooks.json porque no es un archivo regular",
			"Kein regulärer Datei-Eintrag für hooks.json, übersprungen",
			"Entrée hooks.json non régulière ignorée",
			"Melewati entri hooks.json yang bukan file biasa",
			"ข้ามรายการ hooks.json ที่ไม่ใช่ไฟล์ปกติ",
			"Voce hooks.json saltata perché non è un file regolare",
			"Pominięto wpis hooks.json, który nie jest zwykłym plikiem",
			"تم تخطي عنصر hooks.json غير العادي",
			"Пропущено запис hooks.json, який не є звичайним файлом",
			"דילוג על רשומת hooks.json שאינה קובץ רגיל",
			"Melangkau entri hooks.json yang bukan fail biasa",
		)
	default:
		var synErr *json.SyntaxError
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &synErr) || errors.As(err, &typeErr) || strings.Contains(err.Error(), "JSON object") {
			w.Code = "invalid_json"
			w.Message = i18n.Sprintf20For(
				lang,
				"解析 hooks.json 失败: %s",
				"解析 hooks.json 失敗: %s",
				"Failed to parse hooks.json: %s",
				"hooks.json の解析に失敗しました: %s",
				"hooks.json ayrıştırılamadı: %s",
				"Không thể phân tích hooks.json: %s",
				"hooks.json 구문 분석에 실패했습니다: %s",
				"Falha ao analisar hooks.json: %s",
				"Не удалось разобрать hooks.json: %s",
				"No se pudo analizar hooks.json: %s",
				"hooks.json konnte nicht geparst werden: %s",
				"Impossible d'analyser hooks.json : %s",
				"Gagal mengurai hooks.json: %s",
				"แยกวิเคราะห์ hooks.json ไม่สำเร็จ: %s",
				"Impossibile analizzare hooks.json: %s",
				"Nie udało się przeanalizować hooks.json: %s",
				"فشل تحليل hooks.json: %s",
				"Не вдалося розібрати hooks.json: %s",
				"ניתוח hooks.json נכשל: %s",
				"Gagal menghuraikan hooks.json: %s",
				err.Error(),
			)
		} else {
			w.Code = "read_error"
			w.Message = i18n.T20For(
				lang,
				"读取 hooks.json 失败",
				"讀取 hooks.json 失敗",
				"Failed to read hooks.json",
				"hooks.json の読み込みに失敗しました",
				"hooks.json okunamadı",
				"Không thể đọc hooks.json",
				"hooks.json을 읽지 못했습니다",
				"Falha ao ler hooks.json",
				"Не удалось прочитать hooks.json",
				"No se pudo leer hooks.json",
				"hooks.json konnte nicht gelesen werden",
				"Impossible de lire hooks.json",
				"Gagal membaca hooks.json",
				"อ่าน hooks.json ไม่สำเร็จ",
				"Impossibile leggere hooks.json",
				"Nie udało się odczytać hooks.json",
				"فشل قراءة hooks.json",
				"Не вдалося прочитати hooks.json",
				"קריאת hooks.json נכשלה",
				"Gagal membaca hooks.json",
			)
		}
	}
	return w
}

func parseHooksFromFileForLang(anchor, filePath, scope, sourceDir, lang string) ([]HookEntrySummary, *HookWarning) {
	root, err := readHooksJSONFile(anchor, filePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		warn := classifyHookWarningForLang(lang, scope, sourceDir, filePath, err)
		return nil, &warn
	}
	if len(root) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(root))
	for k := range root {
		names = append(names, k)
	}
	sort.Strings(names)

	out := make([]HookEntrySummary, 0, len(names))
	for _, name := range names {
		var obj map[string]json.RawMessage
		if json.Unmarshal(root[name], &obj) != nil || obj == nil {
			continue
		}
		enabled := true
		if rawEnabled, ok := obj["enabled"]; ok {
			var b bool
			if json.Unmarshal(rawEnabled, &b) == nil {
				enabled = b
			}
		}

		events := make([]string, 0, 4)
		handlers := make([]HookHandlerSummary, 0, 4)
		for _, ev := range flatHookEvents {
			rawEv, ok := obj[ev]
			if !ok {
				continue
			}
			var list []rawHookHandler
			if json.Unmarshal(rawEv, &list) != nil || len(list) == 0 {
				continue
			}
			events = append(events, ev)
			for _, h := range list {
				ht := strings.TrimSpace(h.Type)
				if ht == "" {
					ht = "command"
				}
				handlers = append(handlers, HookHandlerSummary{
					Event:          ev,
					Type:           ht,
					CommandPreview: sanitizeHookCommandPreview(h.Command),
					TimeoutSec:     h.Timeout,
				})
			}
		}
		for _, ev := range groupedHookEvents {
			rawEv, ok := obj[ev]
			if !ok {
				continue
			}
			var groups []rawHookMatcherGroup
			if json.Unmarshal(rawEv, &groups) != nil || len(groups) == 0 {
				continue
			}
			addedEvent := false
			for _, g := range groups {
				for _, h := range g.Hooks {
					if !addedEvent {
						events = append(events, ev)
						addedEvent = true
					}
					ht := strings.TrimSpace(h.Type)
					if ht == "" {
						ht = "command"
					}
					handlers = append(handlers, HookHandlerSummary{
						Event:          ev,
						Matcher:        strings.TrimSpace(g.Matcher),
						Type:           ht,
						CommandPreview: sanitizeHookCommandPreview(h.Command),
						TimeoutSec:     h.Timeout,
					})
				}
			}
		}

		hasPreTool := false
		for _, ev := range events {
			if ev == "PreToolUse" {
				hasPreTool = true
				break
			}
		}
		failMode := ""
		if hasPreTool && (scope == "global" || scope == "workspace") {
			// Antigravity 2.39.0: user and workspace PreToolUse hooks fail open on execution errors;
			// safety gates must exit 0 with {"decision": "deny"}.
			failMode = "fail_open"
		}

		out = append(out, HookEntrySummary{
			Name:      name,
			Scope:     scope,
			SourceDir: sourceDir,
			PluginName: func() string {
				if scope == "plugin" {
					return sourceDir
				}
				return ""
			}(),
			FilePath: filePath,
			Enabled:  enabled,
			Managed:  strings.HasPrefix(name, "mgy-"),
			ReadOnly: scope == "plugin",
			FailMode: failMode,
			Events:   events,
			Handlers: handlers,
		})
	}
	return out, nil
}

func collectLifecycleHooks(workspacePath string) HooksListResponse {
	return collectLifecycleHooksForLang(workspacePath, i18n.LangEn)
}

func collectLifecycleHooksForLang(workspacePath, lang string) HooksListResponse {
	globalPath, _ := hooksConfigPath()
	resp := HooksListResponse{
		GlobalPath:    globalPath,
		WorkspacePath: workspacePath,
		Hooks:         []HookEntrySummary{},
	}
	if globalPath != "" {
		entries, warn := parseHooksFromFileForLang(resolveGlobalHooksAnchor(globalPath), globalPath, "global", "", lang)
		resp.Hooks = append(resp.Hooks, entries...)
		if warn != nil {
			resp.Warnings = append(resp.Warnings, *warn)
		}
	}
	if workspacePath != "" {
		for _, sub := range workspaceHooksSubdirs {
			candidate := filepath.Join(workspacePath, sub, "hooks.json")
			entries, warn := parseHooksFromFileForLang(workspacePath, candidate, "workspace", sub, lang)
			resp.Hooks = append(resp.Hooks, entries...)
			if warn != nil {
				resp.Warnings = append(resp.Warnings, *warn)
			}
		}
	}
	// Antigravity 2.39.0 Agent Plugins 1.1.0: safely surface read-only plugin-bundled hooks.json.
	if globalPath != "" {
		pluginsDir := filepath.Join(filepath.Dir(globalPath), "plugins")
		if dirEntries, err := os.ReadDir(pluginsDir); err == nil {
			anchor := resolveGlobalHooksAnchor(pluginsDir)
			for _, de := range dirEntries {
				if !de.IsDir() || strings.HasPrefix(de.Name(), ".") {
					continue
				}
				candidate := filepath.Join(pluginsDir, de.Name(), "hooks.json")
				entries, warn := parseHooksFromFileForLang(anchor, candidate, "plugin", de.Name(), lang)
				resp.Hooks = append(resp.Hooks, entries...)
				if warn != nil {
					resp.Warnings = append(resp.Warnings, *warn)
				}
			}
		}
	}
	return resp
}

// toggleExistingHookEnabled flips ONLY the boolean "enabled" field on an existing hook entry.
// Mutations are serialized behind hooksJSONMu (shared with SyncPostCompactRehydrateHook) and
// written via writeFileAtomicSync (CreateTemp + 0600 + fsync + rename). Creating hooks or mutating
// any command/matcher fields is strictly disallowed.
func toggleExistingHookEnabled(anchor, filePath, hookName string, enabled bool) error {
	hookName = strings.TrimSpace(hookName)
	if hookName == "" {
		return errors.New("hook name is required")
	}

	hooksJSONMu.Lock()
	defer hooksJSONMu.Unlock()

	root, err := readHooksJSONFile(anchor, filePath)
	if err != nil {
		return err
	}
	entryRaw, exists := root[hookName]
	if !exists {
		return os.ErrNotExist
	}
	var entry map[string]json.RawMessage
	if err := json.Unmarshal(entryRaw, &entry); err != nil || entry == nil {
		return errors.New("target hook entry is not a JSON object")
	}
	enabledRaw, _ := json.Marshal(enabled)
	entry["enabled"] = enabledRaw
	updatedEntry, err := marshalHooksJSON(entry, "")
	if err != nil {
		return err
	}
	root[hookName] = json.RawMessage(bytes.TrimSpace(updatedEntry))

	encoded, err := marshalHooksJSON(root, "  ")
	if err != nil {
		return err
	}

	// Re-verify no symlink was introduced between read and atomic rename.
	if anchor == "" {
		if err := ensureNoSymlinkInGlobalHooksPath(filePath); err != nil {
			return err
		}
	} else if err := ensureNoSymlinkBelowAnchor(anchor, filePath); err != nil {
		return err
	}
	return writeFileAtomicSync(filePath, encoded, 0o600)
}

// HandleLifecycleHooks serves read-only inspection (`GET /gateway/hooks`) and boolean enable/disable
// toggling (`POST /gateway/hooks/toggle`) for global and workspace-root Antigravity lifecycle hooks.
func (p *Proxy) HandleLifecycleHooks(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/hooks":
		if r.Method != http.MethodGet {
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		workspacePath := strings.TrimSpace(r.URL.Query().Get("workspacePath"))
		if workspacePath == "" {
			if wsURI := strings.TrimSpace(r.URL.Query().Get("workspaceUri")); wsURI != "" {
				workspacePath = uriToFilePath(wsURI)
			}
		}
		if workspacePath != "" {
			validWS, err := validateWorkspaceDir(workspacePath, false)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusForbidden)
				return
			}
			workspacePath = validWS
		}
		writeJSONOK(w, collectLifecycleHooksForLang(workspacePath, uiLang))

	case "/gateway/hooks/toggle":
		if r.Method != http.MethodPost {
			writeJSONError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req hookToggleRequest
		dec := json.NewDecoder(io.LimitReader(r.Body, 16*1024))
		if err := dec.Decode(&req); err != nil {
			writeJSONError(w, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"), http.StatusBadRequest)
			return
		}
		if req.Enabled == nil || strings.TrimSpace(req.Name) == "" {
			writeJSONError(w, i18n.T20For(uiLang, "缺少必填参数 name 和 enabled", "缺少必填參數 name 和 enabled", "name and enabled are required", "name と enabled は必須です", "name ve enabled alanları zorunludur", "Cần cung cấp name và enabled", "name과 enabled는 필수입니다", "name e enabled são obrigatórios", "Обязательны параметры name и enabled", "Se requieren name y enabled", "name und enabled sind erforderlich", "Les champs name et enabled sont requis", "Parameter name dan enabled wajib diisi", "ต้องระบุพารามิเตอร์ name และ enabled", "I parametri name ed enabled sono obbligatori", "Parametry name oraz enabled są wymagane", "الحقلان name وenabled مطلوبان", "Обов'язкові параметри name та enabled", "השדות name ו-enabled נדרשים", "Parameter name dan enabled diperlukan"), http.StatusBadRequest)
			return
		}

		scope := strings.ToLower(strings.TrimSpace(req.Scope))
		workspacePath := strings.TrimSpace(req.WorkspacePath)
		if workspacePath == "" && strings.TrimSpace(req.WorkspaceURI) != "" {
			workspacePath = uriToFilePath(strings.TrimSpace(req.WorkspaceURI))
		}
		if workspacePath != "" {
			validWS, err := validateWorkspaceDir(workspacePath, false)
			if err != nil {
				writeJSONError(w, err.Error(), http.StatusForbidden)
				return
			}
			workspacePath = validWS
		}

		var anchor, targetFile string
		switch scope {
		case "global":
			gp, err := hooksConfigPath()
			if err != nil || gp == "" {
				writeJSONError(w, i18n.T20For(uiLang, "无法解析全局 hooks.json 路径", "無法解析全域 hooks.json 路徑", "Cannot resolve global hooks.json", "グローバル hooks.json のパスを解決できません", "Genel hooks.json yolu çözümlenemedi", "Không thể xác định đường dẫn hooks.json toàn cục", "전역 hooks.json 경로를 확인할 수 없습니다", "Não foi possível resolver o hooks.json global", "Не удалось определить путь к глобальному hooks.json", "No se puede resolver el archivo hooks.json global", "Globale hooks.json konnte nicht ermittelt werden", "Impossible de résoudre le chemin du hooks.json global", "Tidak dapat menentukan jalur hooks.json global", "ไม่สามารถระบุเส้นทาง hooks.json ระดับโกลบอลได้", "Impossibile risolvere il percorso globale di hooks.json", "Nie można ustalić globalnej ścieżki hooks.json", "تعذّر تحديد مسار hooks.json العام", "Не вдалося визначити глобальний шлях hooks.json", "לא ניתן לאתר את הנתיב הגלובלי של hooks.json", "Tidak dapat menentukan laluan hooks.json global"), http.StatusInternalServerError)
				return
			}
			anchor = resolveGlobalHooksAnchor(gp)
			targetFile = gp
		case "workspace":
			if workspacePath == "" {
				writeJSONError(w, i18n.T20For(uiLang, "工作区作用域需要提供 workspacePath", "工作區作用域需要提供 workspacePath", "workspacePath is required for workspace scope", "ワークスペーススコープには workspacePath が必要です", "Çalışma alanı kapsamı için workspacePath gereklidir", "Phạm vi không gian làm việc yêu cầu workspacePath", "워크스페이스 범위에는 workspacePath가 필요합니다", "workspacePath é obrigatório para o escopo de workspace", "Для области рабочей области требуется workspacePath", "Se requiere workspacePath para el ámbito de espacio de trabajo", "Für den Workspace-Bereich ist workspacePath erforderlich", "workspacePath est requis pour la portée espace de travail", "workspacePath diperlukan untuk cakupan ruang kerja", "ต้องระบุ workspacePath สำหรับขอบเขตเวิร์กสเปซ", "workspacePath è obbligatorio per l'ambito spazio di lavoro", "workspacePath jest wymagany dla zakresu przestrzeni roboczej", "الحقل workspacePath مطلوب لنطاق مساحة العمل", "Для області робочого простору потрібен workspacePath", "נדרש workspacePath עבור תחום סביבת העבודה", "workspacePath diperlukan untuk skop ruang kerja"), http.StatusBadRequest)
				return
			}
			sub := strings.TrimSpace(req.SourceDir)
			if !isAllowedWorkspaceHookSubdir(sub) {
				writeJSONError(w, i18n.T20For(uiLang, "无效的 sourceDir", "無效的 sourceDir", "Invalid sourceDir", "無効な sourceDir です", "Geçersiz sourceDir", "sourceDir không hợp lệ", "유효하지 않은 sourceDir입니다", "sourceDir inválido", "Некорректный sourceDir", "sourceDir no válido", "Ungültiges sourceDir", "sourceDir invalide", "sourceDir tidak valid", "sourceDir ไม่ถูกต้อง", "sourceDir non valido", "Nieprawidłowy sourceDir", "قيمة sourceDir غير صالحة", "Неприпустимий sourceDir", "ערך sourceDir לא תקין", "sourceDir tidak sah"), http.StatusBadRequest)
				return
			}
			anchor = workspacePath
			targetFile = filepath.Join(workspacePath, sub, "hooks.json")
		default:
			writeJSONError(w, i18n.T20For(uiLang, "scope 必须为 global 或 workspace", "scope 必須為 global 或 workspace", "scope must be global or workspace", "scope は global または workspace である必要があります", "scope değeri global veya workspace olmalıdır", "scope phải là global hoặc workspace", "scope는 global 또는 workspace여야 합니다", "scope deve ser global ou workspace", "scope должен быть global или workspace", "scope debe ser global o workspace", "scope muss global oder workspace sein", "scope doit être global ou workspace", "scope harus bernilai global atau workspace", "scope ต้องเป็น global หรือ workspace", "scope deve essere global o workspace", "scope musi mieć wartość global lub workspace", "يجب أن يكون scope إما global أو workspace", "scope має бути global або workspace", "הערך scope חייב להיות global או workspace", "scope mestilah global atau workspace"), http.StatusBadRequest)
			return
		}

		if err := toggleExistingHookEnabled(anchor, targetFile, req.Name, *req.Enabled); err != nil {
			switch {
			case errors.Is(err, os.ErrNotExist):
				writeJSONError(w, i18n.T20For(uiLang, "未找到对应的 Hook", "找不到對應的 Hook", "Hook not found", "該当する Hook が見つかりません", "Hook bulunamadı", "Không tìm thấy Hook", "해당 Hook을 찾을 수 없습니다", "Hook não encontrado", "Hook не найден", "Hook no encontrado", "Hook nicht gefunden", "Hook introuvable", "Hook tidak ditemukan", "ไม่พบ Hook ที่ระบุ", "Hook non trovato", "Nie znaleziono Hooka", "لم يتم العثور على Hook", "Hook не знайдено", "ה-Hook לא נמצא", "Hook tidak ditemui"), http.StatusNotFound)
			case errors.Is(err, errHookTooLarge):
				writeJSONError(w, i18n.Sprintf20For(uiLang, "hooks.json 超过 %d KiB 大小限制", "hooks.json 超過 %d KiB 大小限制", "hooks.json exceeds %d KiB size limit", "hooks.json が %d KiB のサイズ上限を超えています", "hooks.json %d KiB boyut sınırını aşıyor", "hooks.json vượt quá giới hạn kích thước %d KiB", "hooks.json이 %d KiB 크기 제한을 초과했습니다", "hooks.json excede o limite de %d KiB", "hooks.json превышает лимит размера %d КиБ", "hooks.json supera el límite de tamaño de %d KiB", "hooks.json überschreitet das Limit von %d KiB", "hooks.json dépasse la limite de taille de %d Kio", "hooks.json melebihi batas ukuran %d KiB", "hooks.json มีขนาดเกินขีดจำกัด %d KiB", "hooks.json supera il limite di dimensione di %d KiB", "hooks.json przekracza limit rozmiaru %d KiB", "يتجاوز hooks.json حد الحجم البالغ %d KiB", "hooks.json перевищує ліміт розміру %d КіБ", "הקובץ hooks.json חורג ממגבלת הגודל של %d KiB", "hooks.json melebihi had saiz %d KiB", hooksViewerMaxFileBytes/1024), http.StatusRequestEntityTooLarge)
			case errors.Is(err, errHookSymlink), errors.Is(err, os.ErrPermission):
				writeJSONError(w, i18n.T20For(uiLang, "已拒绝符号链接或受限的 hooks.json 路径", "已拒絕符號連結或受限的 hooks.json 路徑", "Rejected symlinked or restricted hooks.json path", "シンボリックリンクまたは制限された hooks.json パスを拒否しました", "Sembolik bağlantılı veya kısıtlı hooks.json yolu reddedildi", "Đã từ chối đường dẫn hooks.json dạng liên kết tượng trưng hoặc bị hạn chế", "심볼릭 링크이거나 제한된 hooks.json 경로가 거부되었습니다", "Caminho hooks.json com link simbólico ou restrito rejeitado", "Отклонён символьный или ограниченный путь hooks.json", "Se rechazó una ruta de hooks.json con enlace simbólico o restringida", "Symlink- oder eingeschränkter hooks.json-Pfad wurde abgelehnt", "Chemin hooks.json lien symbolique ou restreint rejeté", "Jalur hooks.json symlink atau terbatas ditolak", "ปฏิเสธเส้นทาง hooks.json ที่เป็น symlink หรือถูกจำกัดสิทธิ์", "Percorso hooks.json con collegamento simbolico o con restrizioni rifiutato", "Odrzucono ścieżkę hooks.json będącą dowiązaniem symbolicznym lub z ograniczonym dostępem", "تم رفض مسار hooks.json ذي الرابط الرمزي أو المقيّد", "Відхилено символічне посилання або обмежений шлях hooks.json", "נדחה נתיב hooks.json עם קישור סמלי או גישה מוגבלת", "Laluan hooks.json pautan simbolik atau terhad ditolak"), http.StatusForbidden)
			default:
				writeJSONError(w, err.Error(), http.StatusBadRequest)
			}
			return
		}

		// Keep AI Assist preference mirrored when toggling the gateway-managed rehydration hook.
		if scope == "global" && strings.TrimSpace(req.Name) == rehydrateHookKey && p != nil {
			val := *req.Enabled
			_, _ = p.aiAssistPrefs.Update(AIAssistPrefsPatch{PostCompactRehydrateEnabled: &val})
		}

		writeJSONOK(w, collectLifecycleHooksForLang(workspacePath, uiLang))

	default:
		writeJSONError(w, "not found", http.StatusNotFound)
	}
}
