package notifier

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
)

const defaultTelegramAPIBase = "https://api.telegram.org"

// =========================================================================
// Feishu / Lark Interactive Card v2 + Official Webhook Signature
// =========================================================================

// computeFeishuSign implements the official Feishu custom bot HMAC-SHA256 signature:
// Base64(HMAC-SHA256(key = "<timestamp>\n<secret>", message = "")).
func computeFeishuSign(secret string, timestampSec int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestampSec, secret)
	mac := hmac.New(sha256.New, []byte(stringToSign))
	_, _ = mac.Write(nil)
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func feishuCardTemplate(payload PushPayload) string {
	cat := strings.ToLower(strings.TrimSpace(payload.Category))
	switch cat {
	case "antigravity_action_high", "antigravity_error", "task_stall_alert", "antigravity_stall", "cache_miss_alert", "cockpit_alert":
		return "red"
	case "antigravity_action":
		return "orange"
	case "antigravity_complete":
		return "green"
	case "antigravity_proceed", "push_test":
		return "blue"
	case "quota_alert":
		if strings.EqualFold(payload.Level, "timeSensitive") || (payload.Meta != nil && payload.Meta.QuotaLevel == "critical") {
			return "red"
		}
		if payload.Meta != nil && payload.Meta.QuotaLevel == "bonus_reset" {
			return "blue"
		}
		return "orange"
	default:
		return "blue"
	}
}

func buildCardMarkdownFields(payload PushPayload, lang string, redacted bool) string {
	meta := payload.Meta
	var lines []string

	if !redacted {
		if gw := strings.TrimSpace(payload.GatewayName); gw != "" {
			lines = append(lines, fmt.Sprintf("**%s**: %s", msgFieldHostFor(lang), gw))
		}
		if meta != nil && strings.TrimSpace(meta.SessionTitle) != "" && meta.SessionTitle != MsgUntitledSession {
			lines = append(lines, fmt.Sprintf("**%s**: %s", msgFieldSessionFor(lang), meta.SessionTitle))
		}
	}
	if payload.Category == "antigravity_action_high" || (meta != nil && meta.RiskLevel == "high") {
		riskLine := fmt.Sprintf("**%s**: %s", msgFieldRiskFor(lang), msgRiskHighLabelFor(lang))
		if !redacted && meta != nil && len(meta.RiskReasons) > 0 {
			riskLine += " (" + strings.Join(meta.RiskReasons, ", ") + ")"
		}
		lines = append(lines, riskLine)
	}
	if meta != nil && meta.TotalSteps > 0 && (payload.Category == "antigravity_complete" || payload.Category == "antigravity_proceed") {
		lines = append(lines, msgStepsSummaryMarkdownFor(lang, meta.TotalSteps))
	}
	if meta != nil && meta.StalledMinutes > 0 {
		lines = append(lines, msgStalledMinutesMarkdownFor(lang, meta.StalledMinutes))
	}
	if meta != nil && meta.QuotaLevel != "" && payload.Category == "quota_alert" {
		lines = append(lines, fmt.Sprintf("**%s**: %s", msgFieldLevelFor(lang), msgQuotaLevelLabelFor(lang, meta.QuotaLevel)))
	}

	cleanBody := strings.TrimSpace(payload.Body)
	if !redacted && meta != nil && meta.SessionTitle != "" {
		cleanBody = stripSessionPrefix(cleanBody, meta.SessionTitle)
	}
	if cleanBody != "" {
		lines = append(lines, cleanBody)
	}
	if !redacted && meta != nil && strings.TrimSpace(meta.CommandOrTarget) != "" {
		if isCodePillTarget(meta) {
			lines = append(lines, formatBarkInlineCode(truncateString(meta.CommandOrTarget, 240)))
		} else if !strings.Contains(cleanBody, meta.CommandOrTarget) {
			lines = append(lines, truncateString(meta.CommandOrTarget, 240))
		}
	}
	return strings.Join(lines, "\n")
}

func (d *WebhookDispatcher) sendFeishu(ctx context.Context, ch PushChannel, payload PushPayload, lang string) error {
	redacted := d.Redact()
	webURL := resolveClickURL(ch, payload)

	header := map[string]any{
		"template": feishuCardTemplate(payload),
		"title": map[string]string{
			"tag":     "plain_text",
			"content": truncateString(payload.Title, 100),
		},
	}
	if sub := buildBarkSubtitle(payload, redacted); sub != "" {
		header["subtitle"] = map[string]string{
			"tag":     "plain_text",
			"content": sub,
		}
	}

	elements := []any{
		map[string]any{
			"tag":     "markdown",
			"content": buildCardMarkdownFields(payload, lang, redacted),
		},
	}
	if webURL != "" {
		elements = append(elements, map[string]any{
			"tag":  "button",
			"type": "primary",
			"text": map[string]string{
				"tag":     "plain_text",
				"content": msgOpenSessionButtonFor(lang, payload.Category),
			},
			"behaviors": []map[string]any{
				{
					"type":        "open_url",
					"default_url": webURL,
				},
			},
		})
	}

	bodyMap := map[string]any{
		"msg_type": "interactive",
		"card": map[string]any{
			"schema": "2.0",
			"config": map[string]any{
				"wide_screen_mode": true,
				"update_multi":     true,
			},
			"header": header,
			"body": map[string]any{
				"elements": elements,
			},
		},
	}

	if secret := strings.TrimSpace(ch.Secret); secret != "" {
		ts := d.now().Unix()
		bodyMap["timestamp"] = strconv.FormatInt(ts, 10)
		bodyMap["sign"] = computeFeishuSign(secret, ts)
	}

	raw, err := json.Marshal(bodyMap)
	if err != nil {
		return err
	}
	status, respBody, err := d.doPostJSON(ctx, ch.URL, raw, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("feishu HTTP %d: %s", status, truncateString(string(respBody), 180))
	}
	var parsed struct {
		Code       int    `json:"code"`
		Msg        string `json:"msg"`
		StatusCode int    `json:"StatusCode"`
		StatusMsg  string `json:"StatusMessage"`
	}
	if len(respBody) > 0 && json.Unmarshal(respBody, &parsed) == nil {
		if parsed.Code != 0 {
			return fmt.Errorf("feishu error %d: %s", parsed.Code, parsed.Msg)
		}
		if parsed.StatusCode != 0 {
			return fmt.Errorf("feishu status %d: %s", parsed.StatusCode, parsed.StatusMsg)
		}
	}
	return nil
}

// =========================================================================
// DingTalk ActionCard / Markdown + Official HMAC-SHA256 Signing
// =========================================================================

// computeDingTalkSign implements the official DingTalk webhook signing spec:
// Base64(HMAC-SHA256(key = secret, message = "<timestamp_ms>\n<secret>")).
func computeDingTalkSign(secret string, timestampMs int64) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestampMs, secret)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(stringToSign))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func appendDingTalkSignature(rawURL, secret string, timestampMs int64) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return "", err
	}
	sign := computeDingTalkSign(secret, timestampMs)
	tsStr := strconv.FormatInt(timestampMs, 10)
	// Preserve existing query string (e.g. access_token) and append timestamp + URL-escaped sign.
	pair := "timestamp=" + tsStr + "&sign=" + url.QueryEscape(sign)
	if u.RawQuery == "" {
		u.RawQuery = pair
	} else {
		u.RawQuery += "&" + pair
	}
	return u.String(), nil
}

func (d *WebhookDispatcher) sendDingTalk(ctx context.Context, ch PushChannel, payload PushPayload, lang string) error {
	redacted := d.Redact()
	webURL := resolveClickURL(ch, payload)

	targetURL := ch.URL
	if secret := strings.TrimSpace(ch.Secret); secret != "" {
		signedURL, err := appendDingTalkSignature(ch.URL, secret, d.now().UnixMilli())
		if err != nil {
			return err
		}
		targetURL = signedURL
	}

	mdText := fmt.Sprintf("### %s\n\n%s", truncateString(payload.Title, 100), buildCardMarkdownFields(payload, lang, redacted))
	var bodyMap map[string]any
	if webURL != "" {
		bodyMap = map[string]any{
			"msgtype": "actionCard",
			"actionCard": map[string]any{
				"title":       truncateString(payload.Title, 100),
				"text":        mdText,
				"singleTitle": msgOpenSessionButtonFor(lang, payload.Category),
				"singleURL":   webURL,
			},
		}
	} else {
		bodyMap = map[string]any{
			"msgtype": "markdown",
			"markdown": map[string]any{
				"title": truncateString(payload.Title, 100),
				"text":  mdText,
			},
		}
	}

	raw, err := json.Marshal(bodyMap)
	if err != nil {
		return err
	}
	status, respBody, err := d.doPostJSON(ctx, targetURL, raw, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("dingtalk HTTP %d: %s", status, truncateString(string(respBody), 180))
	}
	var parsed struct {
		ErrCode int    `json:"errcode"`
		ErrMsg  string `json:"errmsg"`
	}
	if len(respBody) > 0 && json.Unmarshal(respBody, &parsed) == nil && parsed.ErrCode != 0 {
		return fmt.Errorf("dingtalk error %d: %s", parsed.ErrCode, parsed.ErrMsg)
	}
	return nil
}

// =========================================================================
// Telegram Bot API (HTML + Optional Inline Keyboard)
// =========================================================================

func buildTelegramHTML(payload PushPayload, lang string, redacted bool) string {
	var parts []string
	parts = append(parts, "<b>"+html.EscapeString(truncateString(payload.Title, 120))+"</b>")
	if sub := buildBarkSubtitle(payload, redacted); sub != "" {
		parts = append(parts, "<i>"+html.EscapeString(sub)+"</i>")
	}

	meta := payload.Meta
	var bullets []string
	if payload.Category == "antigravity_action_high" || (meta != nil && meta.RiskLevel == "high") {
		line := "• <b>" + html.EscapeString(msgRiskHighLabelFor(lang)) + "</b>"
		if !redacted && meta != nil && len(meta.RiskReasons) > 0 {
			line += " · " + html.EscapeString(strings.Join(meta.RiskReasons, ", "))
		}
		bullets = append(bullets, line)
	}
	if meta != nil && meta.StalledMinutes > 0 {
		bullets = append(bullets, "• "+html.EscapeString(strings.ReplaceAll(msgStalledMinutesMarkdownFor(lang, meta.StalledMinutes), "**", "")))
	}
	if meta != nil && meta.QuotaLevel != "" && payload.Category == "quota_alert" {
		bullets = append(bullets, "• <b>"+html.EscapeString(msgQuotaLevelLabelFor(lang, meta.QuotaLevel))+"</b>")
	}

	cleanBody := strings.TrimSpace(payload.Body)
	if !redacted && meta != nil && meta.SessionTitle != "" {
		cleanBody = stripSessionPrefix(cleanBody, meta.SessionTitle)
	}
	if cleanBody != "" {
		bullets = append(bullets, "• "+html.EscapeString(cleanBody))
	}
	if !redacted && meta != nil && strings.TrimSpace(meta.CommandOrTarget) != "" {
		if isCodePillTarget(meta) {
			bullets = append(bullets, "• <code>"+html.EscapeString(truncateString(meta.CommandOrTarget, 240))+"</code>")
		} else if !strings.Contains(cleanBody, meta.CommandOrTarget) {
			bullets = append(bullets, "• "+html.EscapeString(truncateString(meta.CommandOrTarget, 240)))
		}
	}
	if len(bullets) > 0 {
		parts = append(parts, "", strings.Join(bullets, "\n"))
	}
	return strings.Join(parts, "\n")
}

func (d *WebhookDispatcher) sendTelegram(ctx context.Context, ch PushChannel, payload PushPayload, lang string) error {
	redacted := d.Redact()
	apiBase := strings.TrimRight(strings.TrimSpace(ch.URL), "/")
	if apiBase == "" {
		apiBase = defaultTelegramAPIBase
	}
	if err := d.ValidateURL(apiBase); err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", apiBase, ch.BotToken)
	webURL := resolveClickURL(ch, payload)

	bodyMap := map[string]any{
		"chat_id":                  ch.ChatID,
		"text":                     buildTelegramHTML(payload, lang, redacted),
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
		"disable_notification":     strings.EqualFold(strings.TrimSpace(payload.Level), "passive"),
	}
	if webURL != "" {
		bodyMap["reply_markup"] = map[string]any{
			"inline_keyboard": [][]map[string]string{
				{
					{
						"text": msgOpenSessionButtonFor(lang, payload.Category),
						"url":  webURL,
					},
				},
			},
		}
	}

	raw, err := json.Marshal(bodyMap)
	if err != nil {
		return err
	}
	status, respBody, err := d.doPostJSON(ctx, endpoint, raw, nil)
	if err != nil {
		return fmt.Errorf("%s", sanitizeChannelError(err, ch))
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("telegram HTTP %d: %s", status, sanitizeChannelError(fmt.Errorf("%s", truncateString(string(respBody), 180)), ch))
	}
	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if len(respBody) > 0 && json.Unmarshal(respBody, &parsed) == nil && !parsed.OK {
		return fmt.Errorf("telegram API error: %s", sanitizeChannelError(fmt.Errorf("%s", parsed.Description), ch))
	}
	return nil
}

// =========================================================================
// Generic JSON Webhook (+ Optional X-MGY-Signature-256)
// =========================================================================

// GenericWebhookEnvelope is the clean JSON payload posted to Generic JSON Webhook channels.
type GenericWebhookEnvelope struct {
	Event       string    `json:"event"`
	Category    string    `json:"category"`
	Level       string    `json:"level"`
	Title       string    `json:"title"`
	Body        string    `json:"body"`
	URL         string    `json:"url,omitempty"`
	GatewayID   string    `json:"gateway_id,omitempty"`
	GatewayName string    `json:"gateway_name,omitempty"`
	CascadeID   string    `json:"cascade_id,omitempty"`
	Meta        *PushMeta `json:"meta,omitempty"`
	Timestamp   string    `json:"timestamp"`
}

func computeWebhookHMAC256(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (d *WebhookDispatcher) sendGenericWebhook(ctx context.Context, ch PushChannel, payload PushPayload, _ string) error {
	redacted := d.Redact()
	eventName := eventGroupForCategory(payload.Category)
	if payload.Meta != nil && strings.TrimSpace(payload.Meta.EventType) != "" {
		eventName = payload.Meta.EventType
	}
	gwName := payload.GatewayName
	if redacted {
		gwName = ""
	}
	env := GenericWebhookEnvelope{
		Event:       eventName,
		Category:    payload.Category,
		Level:       payload.Level,
		Title:       payload.Title,
		Body:        payload.Body,
		URL:         resolveClickURL(ch, payload),
		GatewayID:   payload.GatewayID,
		GatewayName: gwName,
		CascadeID:   payload.CascadeID,
		Meta:        sanitizePushMeta(payload.Meta, redacted),
		Timestamp:   d.now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	var headers map[string]string
	if secret := strings.TrimSpace(ch.Secret); secret != "" {
		headers = map[string]string{
			"X-MGY-Signature-256": computeWebhookHMAC256(secret, raw),
		}
	}
	status, respBody, err := d.doPostJSON(ctx, ch.URL, raw, headers)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return fmt.Errorf("webhook HTTP %d: %s", status, truncateString(string(respBody), 180))
	}
	return nil
}

// =========================================================================
// Localized UI/Card labels for providers
// =========================================================================

func msgOpenSessionButtonFor(lang, category string) string {
	if strings.EqualFold(strings.TrimSpace(category), "quota_alert") || strings.EqualFold(strings.TrimSpace(category), "push_test") {
		return i18n.T14For(i18n.ResolveLang(lang),
			"打开控制台", "開啟主控台", "Open Console", "コンソールを開く", "Konsolu Aç",
			"Mở bảng điều khiển", "콘솔 열기", "Abrir console", "Открыть консоль", "Abrir consola",
			"Konsole öffnen", "Ouvrir la console", "Buka Konsol", "เปิดคอนโซล",
		)
	}
	return i18n.T14For(i18n.ResolveLang(lang),
		"打开会话", "開啟對話", "Open Session", "セッションを開く", "Oturumu Aç",
		"Mở phiên", "세션 열기", "Abrir sessão", "Открыть сессию", "Abrir sesión",
		"Sitzung öffnen", "Ouvrir la session", "Buka Sesi", "เปิดเซสชัน",
	)
}

func msgFieldHostFor(lang string) string {
	return i18n.T14For(i18n.ResolveLang(lang),
		"主机", "主機", "Host", "ホスト", "Ana Bilgisayar",
		"Máy chủ", "호스트", "Host", "Хост", "Host",
		"Host", "Hôte", "Host", "โฮสต์",
	)
}

func msgFieldSessionFor(lang string) string {
	return i18n.T14For(i18n.ResolveLang(lang),
		"会话", "對話", "Session", "セッション", "Oturum",
		"Phiên", "세션", "Sessão", "Сессия", "Sesión",
		"Sitzung", "Session", "Sesi", "เซสชัน",
	)
}

func msgFieldRiskFor(lang string) string {
	return i18n.T14For(i18n.ResolveLang(lang),
		"风险", "風險", "Risk", "リスク", "Risk",
		"Rủi ro", "위험", "Risco", "Риск", "Riesgo",
		"Risiko", "Risque", "Risiko", "ความเสี่ยง",
	)
}

func msgFieldLevelFor(lang string) string {
	return i18n.T14For(i18n.ResolveLang(lang),
		"级别", "級別", "Level", "レベル", "Seviye",
		"Mức độ", "수준", "Nível", "Уровень", "Nivel",
		"Stufe", "Niveau", "Level", "ระดับ",
	)
}
