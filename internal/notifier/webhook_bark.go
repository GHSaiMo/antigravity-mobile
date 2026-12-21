package notifier

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"antigravity-mobile/internal/i18n"
)

const (
	defaultBarkAPIBase         = "https://api.day.app"
	defaultStatusIconBaseURL   = "https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/web/icons"
	defaultStatusIconVersion   = "2" // Must stay aligned with web/index.html & web/sw.js (?v=) to bust Bark's permanent Kingfisher disk cache.
	barkMaxPlainJSONBytes      = 3200
	barkMaxEncryptedOuterBytes = 3400
)

type barkEndpoint struct {
	EndpointURL string
	DeviceKey   string
	IsPushPath  bool
}

type barkPushRequest struct {
	DeviceKey string `json:"device_key,omitempty"`
	Title     string `json:"title,omitempty"`
	Subtitle  string `json:"subtitle,omitempty"`
	Body      string `json:"body,omitempty"`
	Markdown  string `json:"markdown,omitempty"`
	Level     string `json:"level,omitempty"`
	Sound     string `json:"sound,omitempty"`
	Group     string `json:"group,omitempty"`
	Icon      string `json:"icon,omitempty"`
	URL       string `json:"url,omitempty"`
	IsArchive string `json:"isArchive,omitempty"`
	ID        string `json:"id,omitempty"`
	Delete    string `json:"delete,omitempty"`
}

type barkEncryptedRequest struct {
	DeviceKey  string `json:"device_key,omitempty"`
	Ciphertext string `json:"ciphertext"`
	IV         string `json:"iv"`
	ID         string `json:"id,omitempty"`
}

// parseBarkEndpoints resolves Bark URL / bare device key / comma-separated multi-device specs
// into concrete POST target endpoints.
func parseBarkEndpoints(rawURL, fallbackKey string) ([]barkEndpoint, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return nil, fmt.Errorf("bark url or device key is required")
	}

	// Bare device key(s) without scheme, e.g. "KEY" or "KEY1,KEY2".
	if !strings.Contains(rawURL, "://") {
		keys := splitCommaNonEmpty(rawURL)
		if len(keys) == 0 {
			return nil, fmt.Errorf("bark device key is empty")
		}
		out := make([]barkEndpoint, 0, len(keys))
		for _, k := range keys {
			if strings.ContainsAny(k, " \t\r\n/?#") {
				return nil, fmt.Errorf("invalid bark device key %q", maskSecretSegment(k))
			}
			out = append(out, barkEndpoint{
				EndpointURL: defaultBarkAPIBase + "/" + url.PathEscape(k),
				DeviceKey:   k,
			})
		}
		return out, nil
	}

	// Comma-separated full URLs, e.g. "https://bark1/K1,https://bark2/K2".
	if strings.Contains(rawURL, ",") {
		parts := splitCommaNonEmpty(rawURL)
		if len(parts) > 1 && strings.Contains(parts[1], "://") {
			var out []barkEndpoint
			for _, part := range parts {
				eps, err := parseSingleBarkURL(part, fallbackKey)
				if err != nil {
					return nil, err
				}
				out = append(out, eps...)
			}
			return out, nil
		}
	}

	return parseSingleBarkURL(rawURL, fallbackKey)
}

func parseSingleBarkURL(rawURL, fallbackKey string) ([]barkEndpoint, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("invalid bark URL")
	}
	cleanPath := strings.TrimRight(u.Path, "/")
	if cleanPath == "/push" || strings.HasSuffix(cleanPath, "/push") {
		q := u.Query()
		keyRaw := strings.TrimSpace(q.Get("device_key"))
		if keyRaw == "" {
			keyRaw = strings.TrimSpace(q.Get("key"))
		}
		if keyRaw == "" {
			keyRaw = strings.TrimSpace(fallbackKey)
		}
		// Strip query key from POST URL; pass device_key in JSON body.
		uClean := *u
		uClean.RawQuery = ""
		uClean.Path = cleanPath
		endpointURL := uClean.String()
		keys := splitCommaNonEmpty(keyRaw)
		if len(keys) == 0 {
			return []barkEndpoint{{
				EndpointURL: endpointURL,
				IsPushPath:  true,
			}}, nil
		}
		out := make([]barkEndpoint, 0, len(keys))
		for _, k := range keys {
			out = append(out, barkEndpoint{
				EndpointURL: endpointURL,
				DeviceKey:   k,
				IsPushPath:  true,
			})
		}
		return out, nil
	}

	// Handle multi-device keys in the final path segment: https://host/KEY1,KEY2/
	if cleanPath != "" {
		segs := strings.Split(cleanPath, "/")
		last := segs[len(segs)-1]
		if strings.Contains(last, ",") {
			keys := splitCommaNonEmpty(last)
			if len(keys) == 0 {
				return nil, fmt.Errorf("invalid bark device keys")
			}
			prefix := strings.Join(segs[:len(segs)-1], "/")
			out := make([]barkEndpoint, 0, len(keys))
			for _, k := range keys {
				uCopy := *u
				uCopy.Path = prefix + "/" + k
				out = append(out, barkEndpoint{
					EndpointURL: uCopy.String(),
					DeviceKey:   k,
				})
			}
			return out, nil
		}
		uCopy := *u
		uCopy.Path = cleanPath
		return []barkEndpoint{{
			EndpointURL: uCopy.String(),
			DeviceKey:   last,
		}}, nil
	}

	return []barkEndpoint{{
		EndpointURL: u.String(),
	}}, nil
}

func pushStatusIconKind(category string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "antigravity_complete", "push_test":
		return "success"
	case "antigravity_action", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed":
		return "action"
	case "quota_alert":
		return "quota"
	default:
		// antigravity_action_high, antigravity_error, task_stall_alert, antigravity_stall, cache_miss_alert, cockpit_alert
		return "alert"
	}
}

// resolveBarkIconURL chooses the Bark notification icon in order:
// 1) Explicit ch.IconURL (returned verbatim)
// 2) <ch.WebBaseURL>/icons/push-<kind>.png?v=<defaultStatusIconVersion>
// 3) Official GitHub raw URL for the 4 built-in status icons (?v=<defaultStatusIconVersion>).
// Bark's iOS NotificationServiceExtension caches icons on disk with StorageExpiration.never
// keyed by full URL string, so the version query parameter is required to bust stale caches
// whenever built-in status PNGs are updated.
func resolveBarkIconURL(ch PushChannel, category string) string {
	if custom := strings.TrimSpace(ch.IconURL); custom != "" {
		return custom
	}
	kind := pushStatusIconKind(category)
	if base := strings.TrimRight(strings.TrimSpace(ch.WebBaseURL), "/"); base != "" && validateDisplayHTTPURL(base, "web_base_url") == nil {
		return fmt.Sprintf("%s/icons/push-%s.png?v=%s", base, kind, defaultStatusIconVersion)
	}
	return fmt.Sprintf("%s/push-%s.png?v=%s", defaultStatusIconBaseURL, kind, defaultStatusIconVersion)
}

// barkRecallID derives a deterministic, privacy-safe APNs/Bark notification ID (<= 64 chars)
// for approval notifications so they can be recalled cleanly once resolved on desktop.
func barkRecallID(cascadeID string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(cascadeID)))
	return "mgy-act-" + hex.EncodeToString(sum[:10])
}

func resolveBarkLevelAndSound(payload PushPayload) (level, sound string) {
	if strings.EqualFold(strings.TrimSpace(payload.Level), "passive") {
		return "passive", "silence"
	}
	switch strings.ToLower(strings.TrimSpace(payload.Category)) {
	case "antigravity_action_high", "antigravity_error", "cockpit_alert":
		return "timeSensitive", "suspense"
	case "antigravity_action", "antigravity_action_review", "antigravity_action_question", "antigravity_proceed", "task_stall_alert", "antigravity_stall", "cache_miss_alert":
		return "timeSensitive", "alarm"
	case "quota_alert":
		if strings.EqualFold(payload.Level, "timeSensitive") || (payload.Meta != nil && payload.Meta.QuotaLevel == "critical") {
			return "timeSensitive", "alarm"
		}
		return "active", "glass"
	default:
		return "active", "glass"
	}
}

func buildBarkSubtitle(payload PushPayload, redacted bool) string {
	if redacted {
		return ""
	}
	var parts []string
	if gw := strings.TrimSpace(payload.GatewayName); gw != "" {
		parts = append(parts, truncateString(gw, 24))
	}
	if payload.Meta != nil {
		if sess := strings.TrimSpace(payload.Meta.SessionTitle); sess != "" && sess != MsgUntitledSession {
			parts = append(parts, truncateString(sess, 42))
		}
	}
	return strings.Join(parts, " · ")
}

func formatBarkInlineCode(raw string) string {
	s := strings.ReplaceAll(raw, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// If content contains a backtick, use double backticks with padding per CommonMark.
	if strings.Contains(s, "`") {
		s = strings.ReplaceAll(s, "``", "` `")
		return "`` " + s + " ``"
	}
	return "`" + s + "`"
}

func stripSessionPrefix(body, sessionTitle string) string {
	body = strings.TrimSpace(body)
	sessionTitle = strings.TrimSpace(sessionTitle)
	if body == "" || sessionTitle == "" {
		return body
	}
	for _, prefix := range []string{
		"【" + sessionTitle + "】",
		"[" + sessionTitle + "] ",
		"[" + sessionTitle + "]",
	} {
		if strings.HasPrefix(body, prefix) {
			trimmed := strings.TrimSpace(strings.TrimPrefix(body, prefix))
			if trimmed != "" {
				return trimmed
			}
		}
	}
	return body
}

func isCodePillTarget(meta *PushMeta) bool {
	if meta == nil || strings.TrimSpace(meta.CommandOrTarget) == "" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(meta.ActionLabel)) {
	case "run_command", "command", "file_permission", "write_file", "read_file":
		return true
	}
	switch strings.ToLower(strings.TrimSpace(meta.EventType)) {
	case "run_command", "file_permission":
		return true
	}
	return false
}

// buildBarkMarkdown formats the notification body for Finb/Bark's MarkdownParser.swift:
// - Uses "- " bullet items so CommonMark soft-break smushing never merges distinct lines.
// - Uses **bold** for risk levels, step counts, durations, and status badges.
// - Uses inline `code` ONLY for commands and file paths.
// - Never emits "> " blockquotes.
func buildBarkMarkdown(payload PushPayload, lang string, redacted bool) string {
	meta := payload.Meta
	cleanBody := strings.TrimSpace(payload.Body)
	if !redacted && meta != nil && meta.SessionTitle != "" {
		cleanBody = stripSessionPrefix(cleanBody, meta.SessionTitle)
	}
	cleanBody = strings.ReplaceAll(cleanBody, "\r\n", "\n")
	cleanBody = strings.ReplaceAll(cleanBody, "\n", " ")

	var lines []string
	cat := strings.ToLower(strings.TrimSpace(payload.Category))

	switch cat {
	case "antigravity_action", "antigravity_action_high", "antigravity_action_review", "antigravity_action_question":
		if cat == "antigravity_action_high" || (meta != nil && meta.RiskLevel == "high") {
			badge := "**" + msgRiskHighLabelFor(lang) + "**"
			if !redacted && meta != nil && len(meta.RiskReasons) > 0 {
				badge += " · " + strings.Join(meta.RiskReasons, " / ")
			}
			lines = append(lines, "- "+badge)
		}
		if !redacted && meta != nil && strings.TrimSpace(meta.CommandOrTarget) != "" {
			if isCodePillTarget(meta) {
				lines = append(lines, "- "+formatBarkInlineCode(truncateString(meta.CommandOrTarget, 220)))
			} else {
				lines = append(lines, "- "+truncateString(meta.CommandOrTarget, 220))
			}
		} else if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}

	case "antigravity_proceed":
		if meta != nil && meta.TotalSteps > 0 {
			lines = append(lines, "- "+msgStepsSummaryMarkdownFor(lang, meta.TotalSteps))
		}
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}

	case "antigravity_complete":
		if meta != nil && meta.TotalSteps > 0 {
			lines = append(lines, "- "+msgCompletedStepsMarkdownFor(lang, meta.TotalSteps))
		}
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}

	case "task_stall_alert", "antigravity_stall":
		if meta != nil && meta.StalledMinutes > 0 {
			lines = append(lines, "- "+msgStalledMinutesMarkdownFor(lang, meta.StalledMinutes))
		}
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}

	case "quota_alert":
		if meta != nil && meta.QuotaLevel != "" {
			lines = append(lines, "- **"+msgQuotaLevelLabelFor(lang, meta.QuotaLevel)+"**")
		}
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}

	case "push_test":
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}
		if !redacted && meta != nil && meta.CommandOrTarget != "" {
			lines = append(lines, "- "+formatBarkInlineCode(meta.CommandOrTarget))
		}

	default:
		if cleanBody != "" {
			lines = append(lines, "- "+cleanBody)
		}
	}

	if len(lines) == 0 && payload.Body != "" {
		lines = append(lines, "- "+strings.TrimSpace(payload.Body))
	}
	return strings.Join(lines, "\n")
}

const barkNonceAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// generateBarkGCMNonce produces a 12-character printable ASCII nonce (12 bytes = 96-bit GCM IV)
// with ~71.5 bits of uniform randomness from crypto/rand, matching Bark iOS AES-256-GCM decryption.
func generateBarkGCMNonce() (string, error) {
	const (
		nonceLen  = 12
		maxAccept = 248 // largest multiple of 62 <= 256 (62 * 4) for unbiased rejection sampling
	)
	out := make([]byte, nonceLen)
	var buf [32]byte
	pos := 0
	for pos < nonceLen {
		if _, err := rand.Read(buf[:]); err != nil {
			return "", fmt.Errorf("generate bark iv: %w", err)
		}
		for _, b := range buf {
			if int(b) >= maxAccept {
				continue
			}
			out[pos] = barkNonceAlphabet[int(b)%len(barkNonceAlphabet)]
			pos++
			if pos == nonceLen {
				break
			}
		}
	}
	return string(out), nil
}

// encryptBarkAES256GCM encrypts innerJSON using AES-256-GCM with a 32-byte ASCII key
// and a fresh 12-character alphanumeric ASCII IV (12 ASCII bytes = 96-bit GCM nonce), matching Bark iOS decryption.
func encryptBarkAES256GCM(innerJSON []byte, key string) (ciphertextB64 string, iv string, err error) {
	if len(key) != 32 {
		return "", "", fmt.Errorf("bark encryption_key must be exactly 32 ASCII bytes")
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", "", err
	}
	iv, err = generateBarkGCMNonce()
	if err != nil {
		return "", "", err
	}
	sealed := aead.Seal(nil, []byte(iv), innerJSON, nil)
	return base64.StdEncoding.EncodeToString(sealed), iv, nil
}

// decryptBarkAES256GCM decrypts a Bark AES-256-GCM ciphertext/iv pair (used for verification & tests).
func decryptBarkAES256GCM(ciphertextB64, iv, key string) ([]byte, error) {
	if len(key) != 32 {
		return nil, fmt.Errorf("bark encryption_key must be 32 bytes")
	}
	if len(iv) != 12 {
		return nil, fmt.Errorf("bark iv must be 12 bytes")
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, []byte(iv), raw, nil)
}

func marshalBarkWireBody(req barkPushRequest, ep barkEndpoint, encKey string) ([]byte, error) {
	encrypt := strings.TrimSpace(encKey) != ""
	budget := barkMaxPlainJSONBytes
	if encrypt {
		budget = barkMaxEncryptedOuterBytes
	}

	buildOnce := func(r barkPushRequest) ([]byte, error) {
		if encrypt {
			// Bark silent recall (delete="1") must stay unencrypted on the outer JSON:
			// bark-server only sets apns-push-type=background + content-available=1 when outer
			// "delete"=="1", and Bark iOS handles it in AppDelegate.didReceiveRemoteNotification
			// (outside NotificationServiceExtension / CiphertextProcessor). Encrypting delete="1"
			// causes bark-server to hit IsEmptyAlert() and deliver a visible "Empty Message" alert.
			// Fail-closed E2EE: only allow pure recall payloads carrying the privacy-safe hash ID.
			if strings.TrimSpace(r.Delete) == "1" {
				recallID := strings.TrimSpace(r.ID)
				if recallID == "" {
					return nil, fmt.Errorf("bark encrypted recall requires non-empty id")
				}
				if strings.TrimSpace(r.Title) != "" || strings.TrimSpace(r.Subtitle) != "" ||
					strings.TrimSpace(r.Body) != "" || strings.TrimSpace(r.Markdown) != "" ||
					strings.TrimSpace(r.URL) != "" || strings.TrimSpace(r.Group) != "" ||
					strings.TrimSpace(r.Icon) != "" {
					return nil, fmt.Errorf("bark encrypted recall must not carry plaintext content fields")
				}
				recall := barkPushRequest{
					ID:     recallID,
					Delete: "1",
				}
				if ep.IsPushPath && ep.DeviceKey != "" {
					recall.DeviceKey = ep.DeviceKey
				}
				return json.Marshal(recall)
			}
			// Do not embed device_key inside encrypted ciphertext; attach it on the outer JSON when posting to /push.
			// Keep ID in both inner (for Bark ArchiveProcessor after CiphertextProcessor replaces userInfo)
			// and outer (for bark-server apns-collapse-id so iOS removeDeliveredNotifications matches).
			trimmedID := strings.TrimSpace(r.ID)
			inner := r
			inner.DeviceKey = ""
			inner.ID = trimmedID
			innerBytes, err := json.Marshal(inner)
			if err != nil {
				return nil, err
			}
			ct, iv, err := encryptBarkAES256GCM(innerBytes, encKey)
			if err != nil {
				return nil, err
			}
			outer := barkEncryptedRequest{
				Ciphertext: ct,
				IV:         iv,
				ID:         trimmedID,
			}
			if ep.IsPushPath && ep.DeviceKey != "" {
				outer.DeviceKey = ep.DeviceKey
			}
			return json.Marshal(outer)
		}
		if ep.IsPushPath && ep.DeviceKey != "" {
			r.DeviceKey = ep.DeviceKey
		}
		return json.Marshal(r)
	}

	cur := req
	for round := 0; round < 10; round++ {
		wire, err := buildOnce(cur)
		if err != nil {
			return nil, err
		}
		if len(wire) <= budget {
			return wire, nil
		}
		// Progressively shrink markdown first, then body, preserving APNs 4KB limit safely.
		mdRunes := []rune(cur.Markdown)
		bodyRunes := []rune(cur.Body)
		if len(mdRunes) > 80 {
			nextLen := len(mdRunes) * 2 / 3
			if nextLen < 60 {
				nextLen = 60
			}
			cur.Markdown = string(mdRunes[:nextLen]) + "..."
			continue
		}
		if len(bodyRunes) > 60 {
			nextLen := len(bodyRunes) * 2 / 3
			if nextLen < 48 {
				nextLen = 48
			}
			cur.Body = string(bodyRunes[:nextLen]) + "..."
			continue
		}
		// Final fallback: drop markdown if still over budget.
		if cur.Markdown != "" {
			cur.Markdown = ""
			continue
		}
		return wire, nil
	}
	return buildOnce(cur)
}

func (d *WebhookDispatcher) sendBark(ctx context.Context, ch PushChannel, payload PushPayload, lang string) error {
	endpoints, err := parseBarkEndpoints(ch.URL, ch.Secret)
	if err != nil {
		return err
	}

	var req barkPushRequest
	if payload.Silent && payload.Action == "dismiss_approval" {
		if !ch.EffectiveAutoRecall() || strings.TrimSpace(payload.CascadeID) == "" {
			return nil
		}
		req = barkPushRequest{
			ID:     barkRecallID(payload.CascadeID),
			Delete: "1",
		}
	} else {
		redacted := d.Redact()
		level, sound := resolveBarkLevelAndSound(payload)
		group := strings.TrimSpace(ch.Group)
		if group == "" {
			group = strings.TrimSpace(payload.Group)
		}
		if group == "" {
			group = "Antigravity"
		}
		req = barkPushRequest{
			Title:     truncateString(payload.Title, 96),
			Subtitle:  buildBarkSubtitle(payload, redacted),
			Body:      truncateString(payload.Body, 400),
			Markdown:  buildBarkMarkdown(payload, lang, redacted),
			Level:     level,
			Sound:     sound,
			Group:     group,
			Icon:      resolveBarkIconURL(ch, payload.Category),
			URL:       resolveClickURL(ch, payload),
			IsArchive: "1",
		}
		// Only approval/proceed notifications use deterministic recall IDs so completion/error/quota always archive cleanly.
		if ch.EffectiveAutoRecall() && strings.TrimSpace(payload.CascadeID) != "" && isApprovalPushCategory(payload.Category) {
			req.ID = barkRecallID(payload.CascadeID)
		}
	}

	var firstErr error
	delivered := 0
	for _, ep := range endpoints {
		wire, err := marshalBarkWireBody(req, ep, ch.EncryptionKey)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		status, respBody, err := d.doPostJSON(ctx, ep.EndpointURL, wire, nil)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if status < 200 || status >= 300 {
			if firstErr == nil {
				firstErr = fmt.Errorf("bark HTTP %d: %s", status, truncateString(string(respBody), 180))
			}
			continue
		}
		// Bark servers return {"code": 200, "message": "success"}; flag explicit non-200 JSON code if present.
		var barkResp struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		}
		if len(respBody) > 0 && json.Unmarshal(respBody, &barkResp) == nil && barkResp.Code != 0 && barkResp.Code != 200 {
			if firstErr == nil {
				firstErr = fmt.Errorf("bark code %d: %s", barkResp.Code, strings.TrimSpace(barkResp.Message))
			}
			continue
		}
		delivered++
	}
	if delivered == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}

func msgTestPushTitleFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"✅ Multigravity 外部推送测试",
		"✅ Multigravity 外部推播測試",
		"✅ Multigravity Push Channel Test",
		"✅ Multigravity 外部プッシュテスト",
		"✅ Multigravity Bildirim Kanalı Testi",
		"✅ Kiểm tra kênh đẩy Multigravity",
		"✅ Multigravity 외부 푸시 테스트",
		"✅ Teste do canal de push Multigravity",
		"✅ Тест канала уведомлений Multigravity",
		"✅ Prueba del canal de notificaciones Multigravity",
		"✅ Multigravity Push-Kanal-Test",
		"✅ Test du canal de notification Multigravity",
		"✅ Uji Kanal Push Multigravity",
		"✅ ทดสอบช่องทางการแจ้งเตือน Multigravity",
		"✅ Test canale push Multigravity",
		"✅ Test kanału powiadomień Multigravity",
		"✅ اختبار قناة إشعارات Multigravity",
		"✅ Тест каналу сповіщень Multigravity",
		"✅ בדיקת ערוץ התראות Multigravity",
		"✅ Ujian Saluran Tolak Multigravity",
	)
}

func msgTestPushBodyFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"外部推送渠道连通性验证成功，后续审批、完成与异常提醒将按配置实时送达。",
		"外部推播渠道連通性驗證成功，後續審批、完成與異常提醒將依設定即時送達。",
		"External push channel verified. Approval, completion, and alert notifications will be delivered here.",
		"外部プッシュチャネルの接続確認が完了しました。今後の承認・完了・異常通知がここに届きます。",
		"Harici bildirim kanalı doğrulandı. Onay, tamamlanma ve uyarı bildirimleri buraya iletilecektir.",
		"Đã xác minh kênh đẩy bên ngoài. Thông báo phê duyệt, hoàn tất và cảnh báo sẽ được gửi tại đây.",
		"외부 푸시 채널 연결이 확인되었습니다. 승인, 완료 및 경고 알림이 이곳으로 전달됩니다.",
		"Canal de push externo verificado. Aprovações, conclusões e alertas serão entregues aqui.",
		"Внешний канал уведомлений проверен. Уведомления об одобрениях, завершении и сбоях будут приходить сюда.",
		"Canal externo verificado. Las aprobaciones, finalizaciones y alertas se enviarán aquí.",
		"Externer Push-Kanal verifiziert. Freigaben, Abschlüsse und Warnungen werden hierhin gesendet.",
		"Canal de notification externe vérifié. Les approbations, fins de tâches et alertes seront envoyées ici.",
		"Kanal push eksternal terverifikasi. Notifikasi persetujuan, selesai, dan peringatan akan dikirim ke sini.",
		"ยืนยันช่องทางการแจ้งเตือนภายนอกสำเร็จแล้ว การแจ้งเตือนการอนุมัติ เสร็จสิ้น และข้อผิดพลาดจะถูกส่งมาที่นี่",
		"Canale push esterno verificato. Le notifiche di approvazione, completamento e avviso verranno inviate qui.",
		"Zewnętrzny kanał powiadomień zweryfikowany. Powiadomienia o zatwierdzeniach, zakończeniu i alertach będą trafiać tutaj.",
		"تم التحقق من قناة الإشعارات الخارجية. ستصل إشعارات الموافقات والاكتمال والتنبيهات هنا.",
		"Зовнішній канал сповіщень перевірено. Сповіщення про підтвердження, завершення та помилки надходитимуть сюди.",
		"ערוץ ההתראות החיצוני אומת. התראות אישור, השלמה ואזהרות יישלחו לכאן.",
		"Saluran tolak luaran telah disahkan. Pemberitahuan kelulusan, selesai dan amaran akan dihantar ke sini.",
	)
}

func msgTestPushRedactedBodyFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"推送连通性测试成功（隐私脱敏模式已启用）。",
		"推播連通性測試成功（已啟用隱私去識別化模式）。",
		"Push connectivity test succeeded (redacted mode active).",
		"プッシュ接続テストに成功しました（プライバシー保護モード有効）。",
		"Bildirim bağlantı testi başarılı (gizlilik modu etkin).",
		"Kiểm tra kết nối đẩy thành công (đang bật chế độ ẩn dữ liệu).",
		"푸시 연결 테스트 성공(개인정보 가림 모드 활성화).",
		"Teste de conectividade bem-sucedido (modo de privacidade ativo).",
		"Тест уведомлений успешен (активен режим скрытия данных).",
		"Prueba de conexión exitosa (modo de privacidad activo).",
		"Push-Verbindungstest erfolgreich (Datenschutzmodus aktiv).",
		"Test de connexion réussi (mode confidentialité actif).",
		"Uji koneksi push berhasil (mode privasi aktif).",
		"ทดสอบการเชื่อมต่อสำเร็จแล้ว (เปิดโหมดปกปิดข้อมูลส่วนตัว)",
		"Test di connettività push riuscito (modalità privacy attiva).",
		"Test łączności powiadomień powiódł się (tryb prywatności aktywny).",
		"نجح اختبار اتصال الإشعارات (وضع الإخفاء نشط).",
		"Тест підключення сповіщень успішний (активний режим приватності).",
		"בדיקת חיבור ההתראות הצליחה (מצב הסתרת פרטים פעיל).",
		"Ujian sambungan tolak berjaya (mod privasi aktif).",
	)
}

func msgRiskHighLabelFor(lang string) string {
	return i18n.T20For(i18n.ResolveLang(lang),
		"高危操作", "高風險操作", "High Risk", "高リスク", "Yüksek Risk",
		"Rủi ro cao", "고위험", "Alto risco", "Высокий риск", "Alto riesgo",
		"Hohes Risiko", "Haut risque", "Risiko Tinggi", "ความเสี่ยงสูง",
		"Alto rischio", "Wysokie ryzyko", "مخاطر عالية",
		"Високий ризик", "סיכון גבוה", "Risiko Tinggi",
	)
}

func msgStepsSummaryMarkdownFor(lang string, steps int) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang),
		"累计步骤：**%d**", "累計步驟：**%d**", "Steps: **%d**", "ステップ数: **%d**",
		"Adımlar: **%d**", "Số bước: **%d**", "총 단계: **%d**", "Etapas: **%d**",
		"Шагов: **%d**", "Pasos: **%d**", "Schritte: **%d**", "Étapes : **%d**",
		"Langkah: **%d**", "ขั้นตอน: **%d**", "Passaggi: **%d**", "Kroki: **%d**", "الخطوات: **%d**",
		"Кроки: **%d**", "שלבים: **%d**", "Langkah: **%d**", steps,
	)
}

func msgCompletedStepsMarkdownFor(lang string, steps int) string {
	resolved := i18n.ResolveLang(lang)
	if resolved == i18n.LangPl {
		return fmt.Sprintf("Ukończono (**%d** %s)", steps, i18n.PluralPl(steps, "krok", "kroki", "kroków"))
	}
	if resolved == i18n.LangAr {
		stepText := i18n.PluralAr(steps, "**0** خطوة", "خطوة واحدة", "خطوتين", fmt.Sprintf("**%d** خطوات", steps), fmt.Sprintf("**%d** خطوة", steps), fmt.Sprintf("**%d** خطوة", steps))
		return fmt.Sprintf("اكتملت خلال %s", stepText)
	}
	if resolved == i18n.LangUk {
		return fmt.Sprintf("Виконано за **%d** %s", steps, i18n.PluralUk(steps, "крок", "кроки", "кроків"))
	}
	if resolved == i18n.LangHe {
		stepText := i18n.PluralHe(steps, "שלב אחד", "שני שלבים", fmt.Sprintf("**%d** שלבים", steps))
		return fmt.Sprintf("הושלם ב-%s", stepText)
	}
	return i18n.Sprintf20For(resolved,
		"已完成，共执行 **%d** 步", "已完成，共執行 **%d** 步", "Completed in **%d** steps", "完了（全 **%d** ステップ）",
		"**%d** adımda tamamlandı", "Hoàn tất sau **%d** bước", "총 **%d**단계 완료", "Concluída em **%d** etapas",
		"Завершено за **%d** шагов", "Completado en **%d** pasos", "In **%d** Schritten abgeschlossen", "Terminé en **%d** étapes",
		"Selesai dalam **%d** langkah", "เสร็จสิ้นใน **%d** ขั้นตอน", "Completata in **%d** passaggi", "Ukończono (**%d** kroków)", "اكتملت خلال **%d** خطوات",
		"Виконано за **%d** кроків", "הושלם ב-**%d** שלבים", "Selesai dalam **%d** langkah", steps,
	)
}

func msgStalledMinutesMarkdownFor(lang string, minutes int) string {
	return i18n.Sprintf20For(i18n.ResolveLang(lang),
		"停滞时长：**%d 分钟**", "停滯時長：**%d 分鐘**", "Stalled: **%d min**", "停止時間: **%d 分**",
		"Takılma süresi: **%d dk**", "Đứng hình: **%d phút**", "정지 시간: **%d분**", "Parada há: **%d min**",
		"Без прогресса: **%d мин**", "Sin avances: **%d min**", "Stillstand: **%d Min.**", "Bloqué depuis : **%d min**",
		"Terhenti: **%d menit**", "ค้างมาแล้ว: **%d นาที**", "In stallo: **%d min**", "Brak postępu: **%d min**", "متوقفة: **%d دقيقة**",
		"Без прогресу: **%d хв**", "תקוע: **%d דקות**", "Tersekat: **%d min**", minutes,
	)
}

func msgQuotaLevelLabelFor(lang, level string) string {
	switch strings.ToLower(strings.TrimSpace(level)) {
	case "critical":
		return i18n.T20For(i18n.ResolveLang(lang), "紧急低额度", "緊急低額度", "Critical Quota", "クォータ緊急", "Kritik Kota", "Hạn mức nguy cấp", "할당량 긴급", "Cota crítica", "Критическая квота", "Cuota crítica", "Kritisches Kontingent", "Quota critique", "Kuota Kritis", "โควตาวิกฤต", "Quota critica", "Krytyczny limit", "حصة حرجة", "Критична квота", "מכסה קריטית", "Kuota Kritikal")
	case "bonus_reset":
		return i18n.T20For(i18n.ResolveLang(lang), "额度提前重置", "額度提前重設", "Bonus Quota Reset", "クォータ早期リセット", "Kota Erken Sıfırlandı", "Đặt lại hạn mức sớm", "할당량 조기 초기화", "Renovação antecipada", "Досрочный сброс квоты", "Reinicio anticipado", "Vorzeitiger Reset", "Réinitialisation anticipée", "Reset Kuota Lebih Awal", "รีเซ็ตโควตาล่วงหน้า", "Rinnovo anticipato", "Wcześniejszy reset limitu", "إعادة تعيين حصة إضافية", "Дострокове оновлення квоти", "איפוס מכסה מוקדם", "Tetapan Semula Kuota Bonus")
	case "anomaly":
		return i18n.T20For(i18n.ResolveLang(lang), "额度异常消耗", "額度異常消耗", "Quota Drop Anomaly", "クォータ急減異常", "Anormal Kota Düşüşü", "Hao hụt hạn mức bất thường", "할당량 급감 이상", "Consumo anômalo", "Аномальный расход квоты", "Consumo anómalo", "Ungewöhnlicher Verbrauch", "Consommation anormale", "Anomali Penurunan Kuota", "การใช้โควตาผิดปกติ", "Consumo anomalo", "Nietypowy spadek limitu", "انخفاض مفاجئ في الحصة", "Аномальне падіння квоти", "ירידה חריגה במכסה", "Anomali Penurunan Kuota")
	default:
		return i18n.T20For(i18n.ResolveLang(lang), "低额度提醒", "低額度提醒", "Low Quota Warning", "低クォータ警告", "Düşük Kota Uyarısı", "Cảnh báo hạn mức thấp", "할당량 부족 경고", "Alerta de cota baixa", "Предупреждение о квоте", "Aviso de cuota baja", "Niedriges Kontingent", "Alerte quota bas", "Peringatan Kuota Rendah", "เตือนโควตาต่ำ", "Avviso quota bassa", "Ostrzeżenie o niskim limicie", "تحذير انخفاض الحصة", "Попередження про низьку квоту", "אזהרת מכסה נמוכה", "Amaran Kuota Rendah")
	}
}
