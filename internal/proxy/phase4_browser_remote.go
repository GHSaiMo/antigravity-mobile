package proxy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

// Phase 4: Sibling ConnectRPC services exposed by Antigravity 2.33-2.35 language_server:
//   - exa.browser_viewer_pb.BrowserViewerService (live browser tab viewing & touch takeover)
//   - exa.remoting.RemotingService (SSH remote host management & interactive prompts)
//   - LanguageServerService/ListEnvironments (project execution environments)

const (
	svcBrowserViewer = "exa.browser_viewer_pb.BrowserViewerService"
	svcRemoting      = "exa.remoting.RemotingService"
	svcConversation  = "product.v1.ConversationService"
)

// callServiceRPC performs a unary ConnectRPC JSON call against any service hosted on language_server.
// Method names are passed without a leading slash so contract tests only track LanguageServerService RPCs.
func (p *Proxy) callServiceRPC(ctx context.Context, client *http.Client, service, method string, payload interface{}) ([]byte, int, error) {
	port, token := p.ActiveUpstream()
	if port <= 0 {
		return nil, http.StatusServiceUnavailable, fmt.Errorf("no active Antigravity upstream")
	}
	if client == nil {
		client = p.upstreamClient()
	}

	var bodyBytes []byte
	switch v := payload.(type) {
	case nil:
		bodyBytes = []byte("{}")
	case []byte:
		bodyBytes = v
	case json.RawMessage:
		bodyBytes = v
	default:
		var err error
		bodyBytes, err = json.Marshal(v)
		if err != nil {
			return nil, http.StatusBadRequest, err
		}
	}

	endpoint := p.upstreamURL(port, "/"+strings.Trim(service, "/")+"/"+strings.TrimLeft(method, "/"))
	doOnce := func() (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
			req.Header.Set("x-antigravity-csrf-token", token)
		}
		return client.Do(req)
	}

	resp, err := doOnce()
	if err != nil && isTransientPooledConnErr(err) && ctx.Err() == nil {
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
		resp, err = doOnce()
	}
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, http.StatusBadGateway, err
	}
	return respBody, resp.StatusCode, nil
}

func extractConnectErrorMessage(body []byte, fallback string) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return fallback
	}
	var ce struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &ce) == nil {
		if msg := strings.TrimSpace(ce.Message); msg != "" {
			return msg
		}
		if msg := strings.TrimSpace(ce.Error); msg != "" {
			return msg
		}
		if ce.Code != "" {
			return ce.Code
		}
	}
	return truncateGraphemeSafe(trimmed, 300, "")
}

// ===========================================================================
// 1. BrowserViewerService — Remote Live Browser Frame & Touch Takeover
// ===========================================================================

func normalizeBrowserControlAction(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "BROWSER_VIEWER_CONTROL_ACTION_") {
		return s
	}
	switch s {
	case "NAVIGATE", "GOTO", "OPEN":
		return "BROWSER_VIEWER_CONTROL_ACTION_NAVIGATE"
	case "BACK":
		return "BROWSER_VIEWER_CONTROL_ACTION_BACK"
	case "FORWARD":
		return "BROWSER_VIEWER_CONTROL_ACTION_FORWARD"
	case "RELOAD", "REFRESH":
		return "BROWSER_VIEWER_CONTROL_ACTION_RELOAD"
	case "STOP":
		return "BROWSER_VIEWER_CONTROL_ACTION_STOP"
	case "INPUT_EVENT", "INPUT", "TAP", "CLICK", "KEY", "SCROLL", "PASTE":
		return "BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT"
	default:
		return "BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT"
	}
}

func normalizeBrowserInputKind(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "KIND_") {
		return s
	}
	switch s {
	case "POINTER_DOWN", "DOWN", "MOUSEDOWN":
		return "KIND_POINTER_DOWN"
	case "POINTER_UP", "UP", "MOUSEUP":
		return "KIND_POINTER_UP"
	case "POINTER_MOVE", "MOVE", "MOUSEMOVE":
		return "KIND_POINTER_MOVE"
	case "WHEEL", "SCROLL":
		return "KIND_WHEEL"
	case "KEY_DOWN", "KEYDOWN":
		return "KIND_KEY_DOWN"
	case "KEY_UP", "KEYUP":
		return "KIND_KEY_UP"
	case "PASTE", "TEXT":
		return "KIND_PASTE"
	default:
		return s
	}
}

func normalizeBrowserMouseButton(raw string) string {
	s := strings.ToUpper(strings.TrimSpace(raw))
	if strings.HasPrefix(s, "MOUSE_BUTTON_") {
		return s
	}
	switch s {
	case "LEFT":
		return "MOUSE_BUTTON_LEFT"
	case "MIDDLE":
		return "MOUSE_BUTTON_MIDDLE"
	case "RIGHT":
		return "MOUSE_BUTTON_RIGHT"
	case "BACK":
		return "MOUSE_BUTTON_BACK"
	case "FORWARD":
		return "MOUSE_BUTTON_FORWARD"
	case "NONE":
		return "MOUSE_BUTTON_NONE"
	default:
		return s
	}
}

func sanitizeBrowserRootConversationID(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 256 {
		return ""
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "local_draft_") || strings.HasPrefix(lower, "draft_") {
		return ""
	}
	switch lower {
	case "global", "home", "newconversation", "customview":
		return ""
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ':' || c <= 0x20 || c == 0x7f {
			return ""
		}
	}
	return s
}

func normalizeBrowserInputEvent(raw map[string]interface{}) map[string]interface{} {
	if raw == nil {
		return nil
	}
	out := make(map[string]interface{}, len(raw)+1)
	for k, v := range raw {
		out[k] = v
	}
	if _, hasX := out["x"]; !hasX {
		if xPx, ok := out["xPx"]; ok {
			out["x"] = xPx
		}
	}
	delete(out, "xPx")
	if _, hasY := out["y"]; !hasY {
		if yPx, ok := out["yPx"]; ok {
			out["y"] = yPx
		}
	}
	delete(out, "yPx")
	var normKind string
	if kind, ok := out["kind"].(string); ok && strings.TrimSpace(kind) != "" {
		normKind = normalizeBrowserInputKind(kind)
		out["kind"] = normKind
	}
	if btn, ok := out["button"].(string); ok && strings.TrimSpace(btn) != "" {
		out["button"] = normalizeBrowserMouseButton(btn)
	} else if (normKind == "KIND_POINTER_DOWN" || normKind == "KIND_POINTER_UP") && out["button"] == nil {
		out["button"] = "MOUSE_BUTTON_LEFT"
	}
	return out
}

// HandleBrowserViewer handles /gateway/browser/{tabs,open,frame,takeover,control,release,renew,close}.
func (p *Proxy) HandleBrowserViewer(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/browser/tabs":
		rootID := strings.TrimSpace(r.URL.Query().Get("cascadeId"))
		if rootID == "" {
			rootID = strings.TrimSpace(r.URL.Query().Get("rootConversationId"))
		}
		if r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				CascadeID          string `json:"cascadeId"`
				RootConversationID string `json:"rootConversationId"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
			rootID = firstNonEmpty(rootID, strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID))
		}
		rootID = sanitizeBrowserRootConversationID(rootID)
		payload := map[string]interface{}{}
		if rootID != "" {
			payload["rootConversationId"] = rootID
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "ListBrowserTabs", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			errMsg := extractConnectErrorMessage(body, "")
			errLower := strings.ToLower(errMsg)
			if rootID == "" && (strings.Contains(errLower, "root_conversation_id") || strings.Contains(errLower, "rootconversationid")) {
				writeJSONStatus(w, http.StatusOK, map[string]interface{}{
					"ok":                true,
					"hasBrowserHost":    false,
					"needsConversation": true,
					"tabs":              []interface{}{},
				})
				return
			}
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "获取浏览器标签失败", "取得瀏覽器分頁失敗", "Failed to list browser tabs", "ブラウザタブの取得に失敗しました", "Tarayıcı sekmeleri listelenemedi", "Tải danh sách tab trình duyệt thất bại", "브라우저 탭 목록을 가져오지 못했습니다", "Falha ao listar abas do navegador", "Не удалось получить список вкладок браузера", "No se pudieron listar las pestañas del navegador", "Browser-Tabs konnten nicht aufgelistet werden", "Impossible de lister les onglets du navigateur", "Gagal mengambil daftar tab browser", "ไม่สามารถดึงรายการแท็บเบราว์เซอร์ได้", "Impossibile elencare le schede del browser", "Nie udało się pobrać listy kart przeglądarki", "فشل سرد علامات تبويب المتصفح", "Не вдалося отримати список вкладок браузера", "טעינת לשוניות הדפדפן נכשלה", "Gagal menyenaraikan tab pelayar")))
			return
		}
		var up map[string]interface{}
		if json.Unmarshal(body, &up) != nil {
			up = map[string]interface{}{}
		}
		up["ok"] = true
		if _, has := up["hasBrowserHost"]; !has {
			up["hasBrowserHost"] = false
		}
		if _, has := up["tabs"]; !has {
			up["tabs"] = []interface{}{}
		}
		writeJSONStatus(w, http.StatusOK, up)

	case "/gateway/browser/open":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID          string `json:"cascadeId"`
			RootConversationID string `json:"rootConversationId"`
			TabID              string `json:"tabId"`
			OfferSDP           string `json:"offerSdp"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		payload := map[string]interface{}{}
		if rootID := sanitizeBrowserRootConversationID(firstNonEmpty(strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID))); rootID != "" {
			payload["rootConversationId"] = rootID
		}
		if tid := strings.TrimSpace(req.TabID); tid != "" {
			payload["tabId"] = tid
		}
		if sdp := strings.TrimSpace(req.OfferSDP); sdp != "" {
			payload["offerSdp"] = sdp
		}
		ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "OpenBrowserView", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "打开浏览器视图失败", "開啟瀏覽器檢視失敗", "Failed to open browser view", "ブラウザビューを開けませんでした", "Tarayıcı görünümü açılamadı", "Mở chế độ xem trình duyệt thất bại", "브라우저 뷰를 열지 못했습니다", "Falha ao abrir a visualização do navegador", "Не удалось открыть окно браузера", "No se pudo abrir la vista del navegador", "Browser-Ansicht konnte nicht geöffnet werden", "Impossible d'ouvrir la vue du navigateur", "Gagal membuka tampilan browser", "ไม่สามารถเปิดมุมมองเบราว์เซอร์ได้", "Impossibile aprire la vista del browser", "Nie udało się otworzyć widoku przeglądarki", "فشل فتح عرض المتصفح", "Не вдалося відкрити перегляд браузера", "פתיחת תצוגת הדפדפן נכשלה", "Gagal membuka paparan pelayar")))
			return
		}
		writeJSONObjectWithOKTrue(w, body)

	case "/gateway/browser/frame":
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID          string `json:"cascadeId"`
			RootConversationID string `json:"rootConversationId"`
			SessionID          string `json:"sessionId"`
			TabID              string `json:"tabId"`
			MaxWidthPx         int    `json:"maxWidthPx"`
			MaxHeightPx        int    `json:"maxHeightPx"`
		}
		if r.Method == http.MethodPost {
			_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		} else {
			q := r.URL.Query()
			req.CascadeID = q.Get("cascadeId")
			req.RootConversationID = q.Get("rootConversationId")
			req.SessionID = q.Get("sessionId")
			req.TabID = q.Get("tabId")
		}
		maxW := req.MaxWidthPx
		if maxW <= 0 {
			maxW = 960
		} else if maxW > 1920 {
			maxW = 1920
		}
		maxH := req.MaxHeightPx
		if maxH <= 0 {
			maxH = 1440
		} else if maxH > 1920 {
			maxH = 1920
		}
		payload := map[string]interface{}{
			"maxWidthPx":  maxW,
			"maxHeightPx": maxH,
		}
		if rootID := sanitizeBrowserRootConversationID(firstNonEmpty(strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID))); rootID != "" {
			payload["rootConversationId"] = rootID
		}
		if sid := strings.TrimSpace(req.SessionID); sid != "" {
			payload["sessionId"] = sid
		}
		if tid := strings.TrimSpace(req.TabID); tid != "" {
			payload["tabId"] = tid
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "ReadBrowserFrame", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "读取浏览器画面失败", "讀取瀏覽器畫面失敗", "Failed to read browser frame", "ブラウザフレームの取得に失敗しました", "Tarayıcı karesi okunamadı", "Đọc khung hình trình duyệt thất bại", "브라우저 화면을 읽지 못했습니다", "Falha ao ler quadro do navegador", "Не удалось получить кадр браузера", "No se pudo leer el fotograma del navegador", "Browser-Bild konnte nicht gelesen werden", "Impossible de lire l'image du navigateur", "Gagal membaca frame browser", "ไม่สามารถอ่านภาพหน้าจอเบราว์เซอร์ได้", "Impossibile leggere il fotogramma del browser", "Nie udało się odczytać klatki przeglądarki", "فشل قراءة إطار المتصفح", "Не вдалося прочитати кадр браузера", "קריאת מסגרת הדפדפן נכשלה", "Gagal membaca bingkai pelayar")))
			return
		}
		writeJSONObjectWithOKTrue(w, body)

	case "/gateway/browser/takeover":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID          string `json:"cascadeId"`
			RootConversationID string `json:"rootConversationId"`
			SessionID          string `json:"sessionId"`
			TabID              string `json:"tabId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		payload := map[string]interface{}{}
		if rootID := sanitizeBrowserRootConversationID(firstNonEmpty(strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID))); rootID != "" {
			payload["rootConversationId"] = rootID
		}
		if sid := strings.TrimSpace(req.SessionID); sid != "" {
			payload["sessionId"] = sid
		}
		if tid := strings.TrimSpace(req.TabID); tid != "" {
			payload["tabId"] = tid
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "TakeBrowserControl", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "接管浏览器控制权失败", "接管瀏覽器控制權失敗", "Failed to take browser control", "ブラウザ操作権の取得に失敗しました", "Tarayıcı kontrolü devralınamadı", "Chiếm quyền điều khiển trình duyệt thất bại", "브라우저 제어권을 가져오지 못했습니다", "Falha ao assumir o controle do navegador", "Не удалось перехватить управление браузером", "No se pudo tomar el control del navegador", "Browser-Steuerung konnte nicht übernommen werden", "Impossible de prendre le contrôle du navigateur", "Gagal mengambil alih kontrol browser", "ไม่สามารถเข้าควบคุมเบราว์เซอร์ได้", "Impossibile prendere il controllo del browser", "Nie udało się przejąć kontroli nad przeglądarką", "فشل تولّي التحكم بالمتصفح", "Не вдалося перехопити керування браузером", "קבלת שליטה בדפדפן נכשלה", "Gagal mengambil kawalan pelayar")))
			return
		}
		writeJSONObjectWithOKTrue(w, body)

	case "/gateway/browser/control":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID          string                   `json:"cascadeId"`
			RootConversationID string                   `json:"rootConversationId"`
			SessionID          string                   `json:"sessionId"`
			TabID              string                   `json:"tabId"`
			ControlToken       string                   `json:"controlToken"`
			Action             string                   `json:"action"`
			URL                string                   `json:"url"`
			InputEvent         map[string]interface{}   `json:"inputEvent"`
			InputEvents        []map[string]interface{} `json:"inputEvents"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		rootID := sanitizeBrowserRootConversationID(firstNonEmpty(strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID)))

		// Support batched input events (e.g. pointer_down + pointer_up for a tap) in one mobile round-trip.
		if len(req.InputEvents) > 0 {
			if len(req.InputEvents) > 32 {
				writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "单次最多发送 32 个输入事件", "單次最多傳送 32 個輸入事件", "At most 32 input events per request", "1回のリクエストで送信できる入力イベントは最大32件です", "İstek başına en fazla 32 giriş olayı gönderilebilir", "Tối đa 32 sự kiện nhập mỗi yêu cầu", "요청당 최대 32개의 입력 이벤트만 전송할 수 있습니다", "No máximo 32 eventos de entrada por solicitação", "Не более 32 событий ввода за один запрос", "Como máximo 32 eventos de entrada por solicitud", "Höchstens 32 Eingabeereignisse pro Anfrage", "32 événements d'entrée maximum par requête", "Maksimal 32 kejadian input per permintaan", "ส่งเหตุการณ์อินพุตได้สูงสุด 32 รายการต่อคำขอ", "Al massimo 32 eventi di input per richiesta", "Maksymalnie 32 zdarzenia wejściowe na żądanie", "بحد أقصى 32 حدث إدخال لكل طلب", "Не більше 32 подій введення на один запит", "לכל היותר 32 אירועי קלט לכל בקשה", "Maksimum 32 peristiwa input bagi setiap permintaan"))
				return
			}
			var lastUp map[string]interface{}
			for _, ev := range req.InputEvents {
				payload := map[string]interface{}{
					"action":     "BROWSER_VIEWER_CONTROL_ACTION_INPUT_EVENT",
					"inputEvent": normalizeBrowserInputEvent(ev),
				}
				if rootID != "" {
					payload["rootConversationId"] = rootID
				}
				if sid := strings.TrimSpace(req.SessionID); sid != "" {
					payload["sessionId"] = sid
				}
				if tid := strings.TrimSpace(req.TabID); tid != "" {
					payload["tabId"] = tid
				}
				if tok := strings.TrimSpace(req.ControlToken); tok != "" {
					payload["controlToken"] = tok
				}
				ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
				body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "ControlBrowserTab", payload)
				cancel()
				if err != nil {
					writeRPCError(w, status, err.Error())
					return
				}
				if status != http.StatusOK {
					writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "浏览器控制操作失败", "瀏覽器控制操作失敗", "Browser control action failed", "ブラウザ操作に失敗しました", "Tarayıcı kontrol işlemi başarısız", "Thao tác điều khiển trình duyệt thất bại", "브라우저 제어 작업에 실패했습니다", "Falha na ação de controle do navegador", "Ошибка управления браузером", "Error en la acción de control del navegador", "Browser-Steuerungsaktion fehlgeschlagen", "Échec de l'action de contrôle du navigateur", "Aksi kontrol browser gagal", "การควบคุมเบราว์เซอร์ไม่สำเร็จ", "Operazione di controllo del browser non riuscita", "Operacja sterowania przeglądarką nie powiodła się", "فشل إجراء التحكم بالمتصفح", "Дія керування браузером завершилася помилкою", "פעולת השליטה בדפדפן נכשלה", "Tindakan kawalan pelayar gagal")))
					return
				}
				_ = json.Unmarshal(body, &lastUp)
			}
			if lastUp == nil {
				lastUp = map[string]interface{}{}
			}
			lastUp["ok"] = true
			writeJSONStatus(w, http.StatusOK, lastUp)
			return
		}

		payload := map[string]interface{}{
			"action": normalizeBrowserControlAction(req.Action),
		}
		if rootID != "" {
			payload["rootConversationId"] = rootID
		}
		if sid := strings.TrimSpace(req.SessionID); sid != "" {
			payload["sessionId"] = sid
		}
		if tid := strings.TrimSpace(req.TabID); tid != "" {
			payload["tabId"] = tid
		}
		if tok := strings.TrimSpace(req.ControlToken); tok != "" {
			payload["controlToken"] = tok
		}
		if u := strings.TrimSpace(req.URL); u != "" {
			payload["url"] = u
		}
		if req.InputEvent != nil {
			payload["inputEvent"] = normalizeBrowserInputEvent(req.InputEvent)
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "ControlBrowserTab", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "浏览器控制操作失败", "瀏覽器控制操作失敗", "Browser control action failed", "ブラウザ操作に失敗しました", "Tarayıcı kontrol işlemi başarısız", "Thao tác điều khiển trình duyệt thất bại", "브라우저 제어 작업에 실패했습니다", "Falha na ação de controle do navegador", "Ошибка управления браузером", "Error en la acción de control del navegador", "Browser-Steuerungsaktion fehlgeschlagen", "Échec de l'action de contrôle du navigateur", "Aksi kontrol browser gagal", "การควบคุมเบราว์เซอร์ไม่สำเร็จ", "Operazione di controllo del browser non riuscita", "Operacja sterowania przeglądarką nie powiodła się", "فشل إجراء التحكم بالمتصفح", "Дія керування браузером завершилася помилкою", "פעולת השליטה בדפדפן נכשלה", "Tindakan kawalan pelayar gagal")))
			return
		}
		writeJSONObjectWithOKTrue(w, body)

	case "/gateway/browser/release":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			CascadeID          string `json:"cascadeId"`
			RootConversationID string `json:"rootConversationId"`
			SessionID          string `json:"sessionId"`
			TabID              string `json:"tabId"`
			ControlToken       string `json:"controlToken"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req)
		payload := map[string]interface{}{}
		if rootID := sanitizeBrowserRootConversationID(firstNonEmpty(strings.TrimSpace(req.RootConversationID), strings.TrimSpace(req.CascadeID))); rootID != "" {
			payload["rootConversationId"] = rootID
		}
		if sid := strings.TrimSpace(req.SessionID); sid != "" {
			payload["sessionId"] = sid
		}
		if tid := strings.TrimSpace(req.TabID); tid != "" {
			payload["tabId"] = tid
		}
		if tok := strings.TrimSpace(req.ControlToken); tok != "" {
			payload["controlToken"] = tok
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "ReleaseBrowserControl", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "释放控制权失败", "釋放控制權失敗", "Failed to release browser control", "ブラウザ操作権の解放に失敗しました", "Tarayıcı kontrolü bırakılamadı", "Nhả quyền điều khiển trình duyệt thất bại", "브라우저 제어권 해제에 실패했습니다", "Falha ao liberar o controle do navegador", "Не удалось освободить управление браузером", "No se pudo liberar el control del navegador", "Browser-Steuerung konnte nicht freigegeben werden", "Impossible de libérer le contrôle du navigateur", "Gagal melepaskan kontrol browser", "ไม่สามารถคืนสิทธิ์การควบคุมเบราว์เซอร์ได้", "Impossibile rilasciare il controllo del browser", "Nie udało się zwolnić kontroli nad przeglądarką", "فشل تحرير التحكم بالمتصفح", "Не вдалося звільнити керування браузером", "שחרור השליטה בדפדפן נכשל", "Gagal melepaskan kawalan pelayar")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/browser/renew":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
		if strings.TrimSpace(req.SessionID) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 sessionId", "缺少 sessionId", "Missing sessionId", "sessionId が指定されていません", "sessionId eksik", "Thiếu sessionId", "sessionId가 누락되었습니다", "sessionId ausente", "Отсутствует sessionId", "Falta sessionId", "sessionId fehlt", "sessionId manquant", "sessionId tidak ada", "ขาด sessionId", "sessionId mancante", "Brak parametru sessionId", "معرّف sessionId مفقود", "Відсутній параметр sessionId", "חסר פרמטר sessionId", "sessionId tiada"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "RenewBrowserView", map[string]interface{}{
			"sessionId": strings.TrimSpace(req.SessionID),
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "续期浏览器会话失败", "續期瀏覽器連線階段失敗", "Failed to renew browser view", "ブラウザセッションの更新に失敗しました", "Tarayıcı görünümü yenilenemedi", "Gia hạn phiên trình duyệt thất bại", "브라우저 뷰 갱신에 실패했습니다", "Falha ao renovar a visualização do navegador", "Не удалось продлить сессию браузера", "No se pudo renovar la vista del navegador", "Browser-Ansicht konnte nicht verlängert werden", "Impossible de renouveler la session du navigateur", "Gagal memperbarui sesi tampilan browser", "ไม่สามารถต่ออายุเซสชันเบราว์เซอร์ได้", "Impossibile rinnovare la vista del browser", "Nie udało się odnowić widoku przeglądarki", "فشل تجديد عرض المتصفح", "Не вдалося подовжити перегляд браузера", "חידוש תצוגת הדפדפן נכשל", "Gagal memperbaharui paparan pelayar")))
			return
		}
		writeJSONObjectWithOKTrue(w, body)

	case "/gateway/browser/close":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
		if strings.TrimSpace(req.SessionID) == "" {
			writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		_, _, _ = p.callServiceRPC(ctx, p.upstreamClient(), svcBrowserViewer, "CloseBrowserView", map[string]interface{}{
			"sessionId": strings.TrimSpace(req.SessionID),
		})
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

var (
	jsonOKTruePrefix = []byte(`{"ok":true,`)
	jsonOKTrueSuffix = []byte(`}`)
	jsonOKTrueOnly   = []byte(`{"ok":true}`)
)

// writeJSONObjectWithOKTrue streams a validated upstream JSON object with `"ok":true`
// spliced in O(1) without allocating or re-marshaling multi-MB payloads (such as 16 MiB
// base64 browser frames). Falls back safely to json.Unmarshal/Marshal if `"ok"` is already
// a top-level key (or an escaped key), and to `{"ok":true}` if body is malformed or not an object.
func writeJSONObjectWithOKTrue(w http.ResponseWriter, body []byte) {
	prefix, inner, suffix, fallback := spliceJSONObjectOKTrue(body)
	w.Header().Set("Content-Type", "application/json")
	if fallback != nil {
		w.Header().Set("Content-Length", strconv.Itoa(len(fallback)))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(fallback)
		return
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(prefix)+len(inner)+len(suffix)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(prefix)
	_, _ = w.Write(inner)
	_, _ = w.Write(suffix)
}

func spliceJSONObjectOKTrue(body []byte) (prefix, inner, suffix, fallback []byte) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) < 2 || trimmed[0] != '{' || trimmed[len(trimmed)-1] != '}' || !json.Valid(trimmed) {
		return nil, nil, nil, jsonOKTrueOnly
	}
	inner = bytes.TrimSpace(trimmed[1 : len(trimmed)-1])
	if len(inner) == 0 {
		return nil, nil, nil, jsonOKTrueOnly
	}
	if jsonObjectHasTopLevelKey(trimmed, "ok") {
		var up map[string]interface{}
		if json.Unmarshal(trimmed, &up) != nil || up == nil {
			return nil, nil, nil, jsonOKTrueOnly
		}
		up["ok"] = true
		enc, err := json.Marshal(up)
		if err != nil {
			return nil, nil, nil, jsonOKTrueOnly
		}
		return nil, nil, nil, enc
	}
	return jsonOKTruePrefix, inner, jsonOKTrueSuffix, nil
}

func skipBrowserJSONWhitespace(b []byte, i int) int {
	for i < len(b) {
		switch b[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

// skipBrowserJSONString advances past a valid JSON string starting at b[i] == '"',
// using SIMD-backed bytes.IndexByte to skip multi-MB base64 values in O(1) calls.
func skipBrowserJSONString(b []byte, i int) int {
	i++ // skip opening '"'
	for i < len(b) {
		idx := bytes.IndexByte(b[i:], '"')
		if idx < 0 {
			return len(b)
		}
		pos := i + idx
		// Count consecutive backslashes immediately before pos to distinguish \" from \\"
		bs := 0
		for j := pos - 1; j >= i && b[j] == '\\'; j-- {
			bs++
		}
		if bs%2 == 0 {
			return pos + 1
		}
		i = pos + 1
	}
	return len(b)
}

func skipBrowserJSONValue(b []byte, i int) int {
	i = skipBrowserJSONWhitespace(b, i)
	if i >= len(b) {
		return i
	}
	switch b[i] {
	case '"':
		return skipBrowserJSONString(b, i)
	case '{', '[':
		depth := 1
		i++
		for i < len(b) && depth > 0 {
			switch b[i] {
			case '"':
				i = skipBrowserJSONString(b, i)
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
			}
			i++
		}
		return i
	default:
		for i < len(b) {
			switch b[i] {
			case ',', '}', ']', ' ', '\t', '\n', '\r':
				return i
			}
			i++
		}
		return i
	}
}

// jsonObjectHasTopLevelKey reports whether a validated JSON object has key at top level.
// Returns true conservatively if any top-level key contains an escape sequence (e.g. "\u006fk").
func jsonObjectHasTopLevelKey(validObj []byte, key string) bool {
	if len(validObj) < 2 || validObj[0] != '{' {
		return true
	}
	i := skipBrowserJSONWhitespace(validObj, 1)
	if i < len(validObj) && validObj[i] == '}' {
		return false
	}
	for i < len(validObj) {
		i = skipBrowserJSONWhitespace(validObj, i)
		if i >= len(validObj) || validObj[i] != '"' {
			return true
		}
		keyStart := i + 1
		keyEndPlus1 := skipBrowserJSONString(validObj, i)
		if keyEndPlus1 <= keyStart {
			return true
		}
		keyBytes := validObj[keyStart : keyEndPlus1-1]
		if string(keyBytes) == key || bytes.IndexByte(keyBytes, '\\') >= 0 {
			return true
		}
		i = skipBrowserJSONWhitespace(validObj, keyEndPlus1)
		if i >= len(validObj) || validObj[i] != ':' {
			return true
		}
		i = skipBrowserJSONValue(validObj, i+1)
		i = skipBrowserJSONWhitespace(validObj, i)
		if i < len(validObj) && validObj[i] == ',' {
			i++
			continue
		}
		return false
	}
	return false
}

// ===========================================================================
// 2. RemotingService & Environments — SSH Remote Hosts & Interactive Prompts
// ===========================================================================

type RemoteConnectPromptState struct {
	Message  string `json:"message"`
	IsSecret bool   `json:"isSecret,omitempty"`
}

type RemoteConnectJobSnapshot struct {
	JobID     string                    `json:"jobId"`
	Name      string                    `json:"name,omitempty"`
	RemoteID  string                    `json:"remoteId,omitempty"`
	Status    string                    `json:"status"` // "connecting" | "prompt" | "connected" | "error"
	Message   string                    `json:"message,omitempty"`
	Error     string                    `json:"error,omitempty"`
	Prompt    *RemoteConnectPromptState `json:"prompt,omitempty"`
	Done      bool                      `json:"done"`
	UpdatedAt string                    `json:"updatedAt,omitempty"`
}

type remoteConnectJob struct {
	mu       sync.Mutex
	snapshot RemoteConnectJobSnapshot
	msgKind  string // "connecting" | "auth_submitted" | ""
	errKind  string // "ssh_failed" | ""
	cancel   context.CancelFunc
	created  time.Time
}

func (j *remoteConnectJob) getSnapshot() RemoteConnectJobSnapshot {
	return j.getSnapshotForLang(i18n.GetLang())
}

func (j *remoteConnectJob) getSnapshotForLang(lang string) RemoteConnectJobSnapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	cp := j.snapshot
	switch j.msgKind {
	case "connecting":
		cp.Message = i18n.T20For(lang, "正在建立 SSH 连接...", "正在建立 SSH 連線...", "Establishing SSH connection...", "SSH 接続を確立中...", "SSH bağlantısı kuruluyor...", "Đang thiết lập kết nối SSH...", "SSH 연결을 설정하는 중...", "Estabelecendo conexão SSH...", "Установка SSH-соединения...", "Estableciendo conexión SSH...", "SSH-Verbindung wird hergestellt...", "Établissement de la connexion SSH...", "Membangun koneksi SSH...", "กำลังสร้างการเชื่อมต่อ SSH...", "Connessione SSH in corso...", "Nawiązywanie połączenia SSH...", "جارٍ إنشاء اتصال SSH...", "Встановлення SSH-з'єднання...", "יוצר חיבור SSH...", "Mewujudkan sambungan SSH...")
	case "auth_submitted":
		cp.Message = i18n.T20For(lang, "已提交认证，正在继续连接...", "已送出驗證，正在繼續連線...", "Authentication submitted, continuing connection...", "認証を送信しました。接続を続行中...", "Kimlik doğrulama gönderildi, bağlantı sürdürülüyor...", "Đã gửi xác thực, đang tiếp tục kết nối...", "인증을 제출했습니다. 연결을 계속하는 중...", "Autenticação enviada, continuando conexão...", "Данные аутентификации отправлены, продолжение подключения...", "Autenticación enviada, continuando conexión...", "Authentifizierung übermittelt, Verbindung wird fortgesetzt...", "Authentification envoyée, poursuite de la connexion...", "Autentikasi dikirim, melanjutkan koneksi...", "ส่งการยืนยันตัวตนแล้ว กำลังเชื่อมต่อต่อ...", "Autenticazione inviata, connessione in corso...", "Przesłano uwierzytelnianie, kontynuowanie połączenia...", "تم إرسال المصادقة، جارٍ متابعة الاتصال...", "Автентифікацію надіслано, продовження підключення...", "האימות נשלח, ממשיך בחיבור...", "Pengesahan dihantar, meneruskan sambungan...")
	}
	if j.errKind == "ssh_failed" {
		cp.Error = i18n.T20For(lang, "SSH 连接失败", "SSH 連線失敗", "SSH connection failed", "SSH 接続に失敗しました", "SSH bağlantısı başarısız", "Kết nối SSH thất bại", "SSH 연결에 실패했습니다", "Falha na conexão SSH", "Ошибка SSH-соединения", "Error de conexión SSH", "SSH-Verbindung fehlgeschlagen", "Échec de la connexion SSH", "Koneksi SSH gagal", "การเชื่อมต่อ SSH ล้มเหลว", "Connessione SSH non riuscita", "Połączenie SSH nie powiodło się", "فشل اتصال SSH", "Помилка SSH-з'єднання", "חיבור ה-SSH נכשל", "Sambungan SSH gagal")
	}
	if j.snapshot.Prompt != nil {
		p := *j.snapshot.Prompt
		cp.Prompt = &p
	}
	return cp
}

func newRandomJobID(prefix string) string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return prefix + "-" + hex.EncodeToString(b[:])
}

func (p *Proxy) cancelAllRemoteJobs() {
	p.remoteJobsMu.Lock()
	jobs := make([]*remoteConnectJob, 0, len(p.remoteJobs))
	for _, j := range p.remoteJobs {
		jobs = append(jobs, j)
	}
	p.remoteJobs = nil
	p.remoteJobsMu.Unlock()
	for _, j := range jobs {
		j.mu.Lock()
		if j.cancel != nil {
			j.cancel()
		}
		j.mu.Unlock()
	}
}

const maxRemoteConnectJobs = 64

func (p *Proxy) cleanupStaleRemoteJobsLocked() {
	now := time.Now()
	var toCancel []context.CancelFunc
	for id, j := range p.remoteJobs {
		j.mu.Lock()
		done := j.snapshot.Done
		age := now.Sub(j.created)
		fn := j.cancel
		j.mu.Unlock()
		if (done && age > 10*time.Minute) || age > 30*time.Minute {
			delete(p.remoteJobs, id)
			if fn != nil {
				toCancel = append(toCancel, fn)
			}
		}
	}
	// Enforce hard cap on map size by evicting oldest completed jobs first, then oldest overall.
	for len(p.remoteJobs) >= maxRemoteConnectJobs {
		var victimID string
		var victimCreated time.Time
		victimDone := false
		for id, j := range p.remoteJobs {
			j.mu.Lock()
			d := j.snapshot.Done
			c := j.created
			j.mu.Unlock()
			if victimID == "" || (d && !victimDone) || (d == victimDone && c.Before(victimCreated)) {
				victimID = id
				victimCreated = c
				victimDone = d
			}
		}
		if victimID == "" {
			break
		}
		if victim := p.remoteJobs[victimID]; victim != nil {
			victim.mu.Lock()
			if victim.cancel != nil {
				toCancel = append(toCancel, victim.cancel)
			}
			victim.mu.Unlock()
		}
		delete(p.remoteJobs, victimID)
	}
	for _, fn := range toCancel {
		fn()
	}
}

// hashRemoteMultiHop mirrors Antigravity 2.38+ remoting.HashRemoteMultiHop:
// first 10 chars of Base64 RawURL-encoded SHA-256 of the multi-hop string.
func hashRemoteMultiHop(multiHop string) string {
	sum := sha256.Sum256([]byte(multiHop))
	return base64.RawURLEncoding.EncodeToString(sum[:])[:10]
}

type localSSHConfigHost struct {
	Alias    string
	HostName string
	User     string
	Port     int
}

func discoverLocalSSHConfigHosts() []localSSHConfigHost {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return nil
	}
	sshDir := filepath.Join(home, ".ssh")
	rootConfig := filepath.Join(sshDir, "config")
	visited := make(map[string]bool)
	byAlias := make(map[string]*localSSHConfigHost)
	var order []string
	parseSSHConfigFile(rootConfig, sshDir, 0, visited, byAlias, &order)
	out := make([]localSSHConfigHost, 0, len(order))
	for _, alias := range order {
		if h := byAlias[alias]; h != nil {
			out = append(out, *h)
		}
	}
	return out
}

func parseSSHConfigFile(path, sshDir string, depth int, visited map[string]bool, byAlias map[string]*localSSHConfigHost, order *[]string) {
	if depth > 3 || len(*order) >= 100 {
		return
	}
	cleanPath := filepath.Clean(path)
	if abs, err := filepath.Abs(cleanPath); err == nil {
		cleanPath = abs
	}
	if visited[cleanPath] {
		return
	}
	visited[cleanPath] = true

	f, err := os.Open(cleanPath)
	if err != nil {
		return
	}
	defer f.Close()

	var active []*localSSHConfigHost
	scanner := bufio.NewScanner(io.LimitReader(f, 256*1024))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val := splitSSHConfigKeyValue(line)
		if key == "" || val == "" {
			continue
		}
		switch strings.ToLower(key) {
		case "include":
			for _, pat := range splitSSHConfigTokens(val) {
				if pat == "" {
					continue
				}
				if strings.HasPrefix(pat, "~/") {
					if home, herr := os.UserHomeDir(); herr == nil && home != "" {
						pat = filepath.Join(home, pat[2:])
					}
				} else if !filepath.IsAbs(pat) {
					pat = filepath.Join(sshDir, pat)
				}
				matches, gerr := filepath.Glob(pat)
				if gerr != nil || len(matches) == 0 {
					continue
				}
				sort.Strings(matches)
				for _, m := range matches {
					parseSSHConfigFile(m, sshDir, depth+1, visited, byAlias, order)
				}
			}
		case "match":
			active = nil
		case "host":
			active = nil
			for _, tok := range splitSSHConfigTokens(val) {
				if tok == "" || strings.ContainsAny(tok, "*?!") || strings.HasPrefix(tok, "-") {
					continue
				}
				entry, exists := byAlias[tok]
				if !exists {
					if len(*order) >= 100 {
						continue
					}
					entry = &localSSHConfigHost{Alias: tok}
					byAlias[tok] = entry
					*order = append(*order, tok)
				}
				active = append(active, entry)
			}
		case "hostname":
			v := firstSSHConfigToken(val)
			if v == "" {
				continue
			}
			for _, h := range active {
				if h.HostName == "" {
					h.HostName = v
				}
			}
		case "user":
			v := firstSSHConfigToken(val)
			if v == "" {
				continue
			}
			for _, h := range active {
				if h.User == "" {
					h.User = v
				}
			}
		case "port":
			v := firstSSHConfigToken(val)
			if p, perr := strconv.Atoi(v); perr == nil && p > 0 && p <= 65535 {
				for _, h := range active {
					if h.Port == 0 {
						h.Port = p
					}
				}
			}
		}
	}
}

func splitSSHConfigKeyValue(line string) (string, string) {
	// OpenSSH allows "Key Value", "Key=Value", or "Key = Value".
	i := 0
	for i < len(line) && line[i] != ' ' && line[i] != '\t' && line[i] != '=' {
		i++
	}
	if i == 0 || i >= len(line) {
		return "", ""
	}
	key := line[:i]
	rest := strings.TrimSpace(line[i:])
	rest = strings.TrimPrefix(rest, "=")
	return key, strings.TrimSpace(rest)
}

func splitSSHConfigTokens(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if !inQuote && c == '#' {
			break
		}
		if !inQuote && (c == ' ' || c == '\t') {
			if cur.Len() > 0 {
				out = append(out, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		out = append(out, cur.String())
	}
	return out
}

func firstSSHConfigToken(s string) string {
	toks := splitSSHConfigTokens(s)
	if len(toks) == 0 {
		return ""
	}
	return toks[0]
}

func lookupLocalSSHConfigAlias(alias string, sshHosts []localSSHConfigHost) (localSSHConfigHost, bool) {
	alias = strings.TrimSpace(alias)
	if alias == "" {
		return localSSHConfigHost{}, false
	}
	for _, h := range sshHosts {
		if h.Alias == alias {
			return h, true
		}
	}
	return localSSHConfigHost{}, false
}

func formatSingleSSHHopURL(scheme, host, user string, port int) string {
	host = strings.TrimSpace(host)
	user = strings.TrimSpace(user)
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	if host == "" {
		return ""
	}
	if strings.Contains(host, "://") {
		return host
	}
	if scheme == "" {
		scheme = "ssh"
	}
	if scheme == "sshconfig" {
		return "sshconfig://" + host
	}
	// Support user@host entered inside the host field.
	if idx := strings.LastIndex(host, "@"); idx > 0 {
		if user == "" {
			user = strings.TrimSpace(host[:idx])
		}
		host = strings.TrimSpace(host[idx+1:])
	}
	// Support host:port or [ipv6]:port entered inside the host field.
	if h, pStr, err := net.SplitHostPort(host); err == nil && h != "" {
		if parsedPort, perr := strconv.Atoi(pStr); perr == nil && parsedPort > 0 && parsedPort <= 65535 {
			host = h
			if port <= 0 || port == 22 {
				port = parsedPort
			}
		}
	}
	bareHost := strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	if bareHost == "" {
		return ""
	}
	u := &url.URL{Scheme: scheme}
	if user != "" {
		u.User = url.User(user)
	}
	if port > 0 && port != 22 && port <= 65535 {
		u.Host = net.JoinHostPort(bareHost, strconv.Itoa(port))
	} else if strings.Contains(bareHost, ":") {
		u.Host = "[" + bareHost + "]"
	} else {
		u.Host = bareHost
	}
	return u.String()
}

func normalizeSingleHopToken(raw string, sshHosts []localSSHConfigHost) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") {
		return raw
	}
	if _, ok := lookupLocalSSHConfigAlias(raw, sshHosts); ok {
		return "sshconfig://" + raw
	}
	return formatSingleSSHHopURL("ssh", raw, "", 0)
}

func parseAnyInt(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return int(i)
		}
	case string:
		if i, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return i
		}
	}
	return 0
}

func formatHopFromFields(scheme, host, user string, port int, sshHosts []localSSHConfigHost) string {
	host = strings.TrimSpace(host)
	user = strings.TrimSpace(user)
	scheme = strings.ToLower(strings.TrimSpace(scheme))
	if host == "" {
		return ""
	}
	if strings.Contains(host, "|") {
		parts := strings.Split(host, "|")
		var norm []string
		for _, p := range parts {
			if s := normalizeSingleHopToken(p, sshHosts); s != "" {
				norm = append(norm, s)
			}
		}
		return strings.Join(norm, "|")
	}
	if strings.Contains(host, "://") {
		return host
	}
	if scheme == "sshconfig" {
		return "sshconfig://" + host
	}
	if scheme == "" {
		if cfg, isAlias := lookupLocalSSHConfigAlias(host, sshHosts); isAlias {
			sameUser := user == "" || (cfg.User != "" && user == cfg.User)
			samePort := port <= 0 || port == 22 || (cfg.Port > 0 && port == cfg.Port)
			if sameUser && samePort {
				return "sshconfig://" + host
			}
		}
	}
	return formatSingleSSHHopURL(scheme, host, user, port)
}

// buildRemoteMultiHopString normalizes either raw remoteMultiHop (string or legacy {"hops":[...]})
// or simple {host, user, port} fields into Antigravity 2.38+ "|"-delimited URL string format
// (e.g. "sshconfig://my-alias" or "ssh://root@10.0.0.5:2222").
func buildRemoteMultiHopString(rawMultiHop interface{}, name, host, user string, port int, sshHosts []localSSHConfigHost) string {
	switch v := rawMultiHop.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed != "" {
			parts := strings.Split(trimmed, "|")
			var norm []string
			for _, p := range parts {
				if s := normalizeSingleHopToken(p, sshHosts); s != "" {
					norm = append(norm, s)
				}
			}
			if len(norm) > 0 {
				return strings.Join(norm, "|")
			}
		}
	case map[string]interface{}:
		if rawStr, ok := v["raw"].(string); ok && strings.TrimSpace(rawStr) != "" {
			return buildRemoteMultiHopString(rawStr, name, host, user, port, sshHosts)
		}
		if hopsRaw, ok := v["hops"].([]interface{}); ok && len(hopsRaw) > 0 {
			var parts []string
			for _, item := range hopsRaw {
				hm, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				hScheme, _ := hm["scheme"].(string)
				hHost, _ := hm["host"].(string)
				hUser, _ := hm["user"].(string)
				hPort := parseAnyInt(hm["port"])
				if s := formatHopFromFields(hScheme, hHost, hUser, hPort, sshHosts); s != "" {
					parts = append(parts, s)
				}
			}
			if len(parts) > 0 {
				return strings.Join(parts, "|")
			}
		}
	}
	targetHost := firstNonEmpty(strings.TrimSpace(host), strings.TrimSpace(name))
	if targetHost == "" {
		return ""
	}
	return formatHopFromFields("", targetHost, user, port, sshHosts)
}

// buildLegacyRemoteMultiHopObj constructs the legacy {"hops":[...]} object representation,
// used only when retrying against older upstreams that reject a string remoteMultiHop.
func buildLegacyRemoteMultiHopObj(multiHopStr string, rawMultiHop interface{}, name, host, user string, port int) map[string]interface{} {
	if m, ok := rawMultiHop.(map[string]interface{}); ok {
		if hops, has := m["hops"].([]interface{}); has && len(hops) > 0 {
			return map[string]interface{}{"hops": hops}
		}
	}
	if strings.TrimSpace(multiHopStr) != "" {
		_, parsed := parseRemoteMultiHopToClientObj(multiHopStr, nil)
		if parsed != nil {
			if hops, ok := parsed["hops"].([]map[string]interface{}); ok && len(hops) > 0 {
				clean := make([]interface{}, 0, len(hops))
				for _, h := range hops {
					item := map[string]interface{}{}
					if v, ok := h["host"].(string); ok && v != "" {
						item["host"] = v
					}
					if v, ok := h["user"].(string); ok && v != "" {
						item["user"] = v
					}
					if p := parseAnyInt(h["port"]); p > 0 && p <= 65535 {
						item["port"] = p
					}
					if len(item) > 0 {
						clean = append(clean, item)
					}
				}
				if len(clean) > 0 {
					return map[string]interface{}{"hops": clean}
				}
			}
		}
	}
	targetHost := firstNonEmpty(strings.TrimSpace(host), strings.TrimSpace(name))
	if targetHost == "" {
		return nil
	}
	hop := map[string]interface{}{"host": targetHost}
	if u := strings.TrimSpace(user); u != "" {
		hop["user"] = u
	}
	if port > 0 && port <= 65535 {
		hop["port"] = port
	}
	return map[string]interface{}{"hops": []interface{}{hop}}
}

func parseSingleHopStringToMap(raw string, sshHosts []localSSHConfigHost) map[string]interface{} {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	hop := map[string]interface{}{}
	if strings.Contains(trimmed, "://") {
		if u, err := url.Parse(trimmed); err == nil {
			scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
			if scheme != "" {
				hop["scheme"] = scheme
			}
			host := strings.TrimSpace(u.Hostname())
			if host == "" {
				host = strings.TrimSpace(u.Opaque)
			}
			if host != "" {
				hop["host"] = host
			}
			if u.User != nil {
				if uname := strings.TrimSpace(u.User.Username()); uname != "" {
					hop["user"] = uname
				}
			}
			if pStr := strings.TrimSpace(u.Port()); pStr != "" {
				if p, perr := strconv.Atoi(pStr); perr == nil && p > 0 && p <= 65535 {
					hop["port"] = p
				}
			}
			if scheme == "sshconfig" && host != "" {
				if cfg, ok := lookupLocalSSHConfigAlias(host, sshHosts); ok {
					if _, hasUser := hop["user"]; !hasUser && cfg.User != "" {
						hop["user"] = cfg.User
					}
					if _, hasPort := hop["port"]; !hasPort && cfg.Port > 0 {
						hop["port"] = cfg.Port
					}
				}
			}
			if _, hasHost := hop["host"]; hasHost {
				return hop
			}
		}
	}
	// Bare fallback: [user@]host[:port]
	work := trimmed
	if idx := strings.LastIndex(work, "@"); idx > 0 {
		if u := strings.TrimSpace(work[:idx]); u != "" {
			hop["user"] = u
		}
		work = strings.TrimSpace(work[idx+1:])
	}
	if h, pStr, err := net.SplitHostPort(work); err == nil && h != "" {
		hop["host"] = h
		if p, perr := strconv.Atoi(pStr); perr == nil && p > 0 && p <= 65535 {
			hop["port"] = p
		}
	} else {
		hop["host"] = strings.TrimPrefix(strings.TrimSuffix(work, "]"), "[")
	}
	return hop
}

// parseRemoteMultiHopToClientObj normalizes upstream remoteMultiHop (2.38 string or legacy object)
// into a backward-compatible object {"raw": "<uri>", "hops": [...]} so both existing mobile apps
// (which decode remoteMultiHop.hops) and new clients (which can also use raw) work seamlessly.
func parseRemoteMultiHopToClientObj(raw interface{}, sshHosts []localSSHConfigHost) (string, map[string]interface{}) {
	switch v := raw.(type) {
	case string:
		rawStr := strings.TrimSpace(v)
		if rawStr == "" {
			return "", nil
		}
		parts := strings.Split(rawStr, "|")
		hops := make([]map[string]interface{}, 0, len(parts))
		for _, part := range parts {
			if hm := parseSingleHopStringToMap(part, sshHosts); hm != nil {
				hops = append(hops, hm)
			}
		}
		return rawStr, map[string]interface{}{
			"raw":  rawStr,
			"hops": hops,
		}
	case map[string]interface{}:
		if rawStr, ok := v["raw"].(string); ok && strings.TrimSpace(rawStr) != "" {
			if hops, ok := v["hops"]; ok && hops != nil {
				return strings.TrimSpace(rawStr), v
			}
			return parseRemoteMultiHopToClientObj(rawStr, sshHosts)
		}
		rawStr := buildRemoteMultiHopString(v, "", "", "", 0, sshHosts)
		out := make(map[string]interface{}, len(v)+1)
		for k, val := range v {
			out[k] = val
		}
		if rawStr != "" {
			out["raw"] = rawStr
		}
		return rawStr, out
	default:
		return "", nil
	}
}

func firstHopHostFromMultiHop(multiHopStr string) string {
	first := strings.TrimSpace(strings.Split(multiHopStr, "|")[0])
	if hm := parseSingleHopStringToMap(first, nil); hm != nil {
		if h, ok := hm["host"].(string); ok {
			return h
		}
	}
	return first
}

func normalizeRemoteDescriptorMap(raw map[string]interface{}, forcedRemoteID string, sshHosts []localSSHConfigHost) map[string]interface{} {
	out := make(map[string]interface{}, len(raw)+3)
	for k, v := range raw {
		out[k] = v
	}
	rawStr, obj := parseRemoteMultiHopToClientObj(out["remoteMultiHop"], sshHosts)
	if obj != nil {
		out["remoteMultiHop"] = obj
	}
	if rawStr != "" {
		out["remoteMultiHopRaw"] = rawStr
	}
	existingID, _ := out["remoteId"].(string)
	rid := firstNonEmpty(strings.TrimSpace(forcedRemoteID), strings.TrimSpace(existingID))
	if rid == "" && rawStr != "" {
		rid = hashRemoteMultiHop(rawStr)
	}
	if rid != "" {
		out["remoteId"] = rid
	}
	return out
}

func isRemoteMultiHopExpectsObjectError(status int, body []byte) bool {
	if status != http.StatusBadRequest {
		return false
	}
	lower := strings.ToLower(string(body))
	if !strings.Contains(lower, "remotemultihop") && !strings.Contains(lower, "remote_multi_hop") {
		return false
	}
	if strings.Contains(lower, "string field") {
		return false
	}
	return strings.Contains(lower, "invalid value for message") ||
		strings.Contains(lower, "message field") ||
		strings.Contains(lower, "cannot unmarshal string") ||
		strings.Contains(lower, "expecting {")
}

func isUnimplementedRPCResponse(status int, body []byte) bool {
	if status == http.StatusNotImplemented {
		return true
	}
	var ce struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Error   string `json:"error"`
	}
	if json.Unmarshal(body, &ce) == nil {
		if strings.EqualFold(strings.TrimSpace(ce.Code), "unimplemented") {
			return true
		}
		if strings.Contains(strings.ToLower(ce.Message), "unimplemented") ||
			strings.Contains(strings.ToLower(ce.Error), "unimplemented") {
			return true
		}
	}
	return strings.Contains(strings.ToLower(string(body)), "unimplemented")
}

func (p *Proxy) runRemoteConnectStream(ctx context.Context, job *remoteConnectJob, multiHopStr string, legacyMultiHop map[string]interface{}) {
	connectedNow := false
	streamEndedCleanly := false
	defer func() {
		job.mu.Lock()
		cancelFn := job.cancel
		if !job.snapshot.Done {
			job.snapshot.Done = true
			if job.snapshot.Status == "connecting" || job.snapshot.Status == "prompt" {
				if ctx.Err() != nil {
					job.snapshot.Status = "error"
					if job.snapshot.Error == "" {
						job.snapshot.Error = ctx.Err().Error()
					}
					job.snapshot.Prompt = nil
				} else if job.snapshot.Error != "" || job.snapshot.Status == "prompt" || !streamEndedCleanly {
					job.snapshot.Status = "error"
					if job.snapshot.Error == "" {
						job.errKind = "ssh_failed"
						job.snapshot.Error = "SSH connection stream closed before completing"
					}
					job.snapshot.Prompt = nil
				} else {
					job.snapshot.Status = "connected"
					connectedNow = true
				}
			}
			job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		} else if job.snapshot.Status == "connected" {
			connectedNow = true
		}
		job.mu.Unlock()
		if cancelFn != nil {
			cancelFn()
		}
		if connectedNow {
			p.invalidateProjectsCache()
		}
	}()

	port, token := p.ActiveUpstream()
	if port <= 0 {
		job.mu.Lock()
		job.snapshot.Status = "error"
		job.snapshot.Error = "no active Antigravity upstream"
		job.snapshot.Done = true
		job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		job.mu.Unlock()
		return
	}

	openStream := func(multiHopPayload interface{}) (*http.Response, error) {
		reqPayload := map[string]interface{}{
			"remoteMultiHop": multiHopPayload,
		}
		var envBuf bytes.Buffer
		var header [5]byte
		envBuf.Write(header[:])
		if err := json.NewEncoder(&envBuf).Encode(reqPayload); err != nil {
			return nil, err
		}
		binary.BigEndian.PutUint32(envBuf.Bytes()[1:5], uint32(envBuf.Len()-5))

		endpoint := fmt.Sprintf("%s/%s/ConnectRemote", p.UpstreamBaseURL(port), svcRemoting)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(envBuf.Bytes()))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/connect+json")
		req.Header.Set("Connect-Protocol-Version", "1")
		if token != "" {
			req.Header.Set("x-codeium-csrf-token", token)
			req.Header.Set("x-antigravity-csrf-token", token)
		}

		client := p.streamingHTTPClient()
		if client == nil {
			client = p.upstreamClient()
		}
		return client.Do(req)
	}

	resp, err := openStream(multiHopStr)
	if err != nil {
		job.mu.Lock()
		job.snapshot.Status = "error"
		job.snapshot.Error = err.Error()
		job.snapshot.Done = true
		job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		job.mu.Unlock()
		return
	}
	if resp.StatusCode == http.StatusBadRequest && legacyMultiHop != nil {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		resp.Body.Close()
		if isRemoteMultiHopExpectsObjectError(resp.StatusCode, raw) {
			resp, err = openStream(legacyMultiHop)
			if err != nil {
				job.mu.Lock()
				job.snapshot.Status = "error"
				job.snapshot.Error = err.Error()
				job.snapshot.Done = true
				job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				job.mu.Unlock()
				return
			}
		} else {
			job.mu.Lock()
			job.snapshot.Status = "error"
			job.snapshot.Error = extractConnectErrorMessage(raw, fmt.Sprintf("HTTP %d", resp.StatusCode))
			job.snapshot.Done = true
			job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			job.mu.Unlock()
			return
		}
	}
	defer resp.Body.Close()

	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		job.mu.Lock()
		job.snapshot.Status = "error"
		job.snapshot.Error = extractConnectErrorMessage(raw, fmt.Sprintf("HTTP %d", resp.StatusCode))
		job.snapshot.Done = true
		job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		job.mu.Unlock()
		return
	}

	applyFrame := func(body []byte) {
		var frame map[string]interface{}
		if json.Unmarshal(body, &frame) != nil {
			return
		}
		job.mu.Lock()
		defer job.mu.Unlock()
		if rid, ok := frame["remoteId"].(string); ok && strings.TrimSpace(rid) != "" {
			job.snapshot.RemoteID = strings.TrimSpace(rid)
		}
		if upd, ok := frame["update"].(string); ok && strings.TrimSpace(upd) != "" {
			job.msgKind = ""
			job.snapshot.Message = strings.TrimSpace(upd)
		} else if updMap, ok := frame["update"].(map[string]interface{}); ok {
			if msg, ok := updMap["message"].(string); ok && msg != "" {
				job.msgKind = ""
				job.snapshot.Message = msg
			}
		}
		if pr, ok := frame["prompt"].(map[string]interface{}); ok && len(pr) > 0 {
			msg, _ := pr["message"].(string)
			sec, _ := pr["isSecret"].(bool)
			if strings.TrimSpace(msg) != "" {
				job.snapshot.Status = "prompt"
				job.snapshot.Prompt = &RemoteConnectPromptState{
					Message:  strings.TrimSpace(msg),
					IsSecret: sec,
				}
			}
		}
		// Antigravity 2.38+ sends status as google.rpc.Status object ({code, message}) where code==0 (or omitted {}) means OK.
		if stMap, ok := frame["status"].(map[string]interface{}); ok {
			code := parseAnyInt(stMap["code"])
			msg, _ := stMap["message"].(string)
			msg = strings.TrimSpace(msg)
			if code != 0 {
				job.snapshot.Status = "error"
				job.errKind = ""
				job.snapshot.Error = firstNonEmpty(msg, fmt.Sprintf("RPC error code %d", code))
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
			} else {
				job.snapshot.Status = "connected"
				if msg != "" {
					job.msgKind = ""
					job.snapshot.Message = msg
				}
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
			}
		} else if st, ok := frame["status"].(string); ok && st != "" {
			upper := strings.ToUpper(st)
			switch {
			case strings.Contains(upper, "ERROR") || strings.Contains(upper, "FAIL"):
				job.snapshot.Status = "error"
				if job.snapshot.Error == "" {
					job.snapshot.Error = firstNonEmpty(job.snapshot.Message, st)
				}
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
			case strings.Contains(upper, "CONNECTED") || strings.Contains(upper, "READY") || strings.Contains(upper, "SUCCESS"):
				job.snapshot.Status = "connected"
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
			}
		}
		job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	}

	if !strings.Contains(ct, "application/connect") {
		// Graceful fallback for unit tests or unary JSON responses
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
		if readErr == nil && len(bytes.TrimSpace(raw)) > 0 {
			applyFrame(raw)
		}
		return
	}

	for {
		flag, body, err := readConnectEnvelope(resp.Body)
		if err != nil {
			job.mu.Lock()
			if !job.snapshot.Done && job.snapshot.Status != "connected" {
				job.snapshot.Status = "error"
				if ctx.Err() != nil {
					job.snapshot.Error = ctx.Err().Error()
				} else if err == io.EOF {
					job.errKind = "ssh_failed"
					job.snapshot.Error = "SSH connection stream closed unexpectedly"
				} else {
					job.snapshot.Error = err.Error()
				}
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
				job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			}
			job.mu.Unlock()
			return
		}
		if flag != 0 {
			// End-of-stream trailer frame
			var trailer struct {
				Error *struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(body, &trailer) == nil && trailer.Error != nil {
				job.mu.Lock()
				job.snapshot.Status = "error"
				if msg := firstNonEmpty(trailer.Error.Message, trailer.Error.Code); msg != "" {
					job.errKind = ""
					job.snapshot.Error = msg
				} else {
					job.errKind = "ssh_failed"
					job.snapshot.Error = "SSH connection failed"
				}
				job.snapshot.Prompt = nil
				job.snapshot.Done = true
				job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				job.mu.Unlock()
			} else if ctx.Err() == nil {
				streamEndedCleanly = true
			}
			return
		}
		applyFrame(body)
	}
}

func parseNormalizedRemoteList(body []byte, sshHosts []localSSHConfigHost) []map[string]interface{} {
	var parsed struct {
		Remotes []map[string]interface{} `json:"remotes"`
	}
	if json.Unmarshal(body, &parsed) != nil || len(parsed.Remotes) == 0 {
		return make([]map[string]interface{}, 0)
	}
	out := make([]map[string]interface{}, 0, len(parsed.Remotes))
	for _, item := range parsed.Remotes {
		if item == nil {
			continue
		}
		out = append(out, normalizeRemoteDescriptorMap(item, "", sshHosts))
	}
	return out
}

// parseNormalizedConnectedRemotes handles both Antigravity 2.38+ map<string, RemoteDescriptor>
// and legacy []RemoteDescriptor JSON responses from ListConnectedRemotes.
func parseNormalizedConnectedRemotes(body []byte, sshHosts []localSSHConfigHost) []map[string]interface{} {
	var parsed struct {
		Remotes json.RawMessage `json:"remotes"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return make([]map[string]interface{}, 0)
	}
	trimmed := bytes.TrimSpace(parsed.Remotes)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return make([]map[string]interface{}, 0)
	}
	out := make([]map[string]interface{}, 0)
	if trimmed[0] == '{' {
		var byID map[string]map[string]interface{}
		if json.Unmarshal(trimmed, &byID) == nil {
			keys := make([]string, 0, len(byID))
			for k := range byID {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				item := byID[k]
				if item == nil {
					item = map[string]interface{}{}
				}
				out = append(out, normalizeRemoteDescriptorMap(item, k, sshHosts))
			}
		}
		return out
	}
	if trimmed[0] == '[' {
		var list []map[string]interface{}
		if json.Unmarshal(trimmed, &list) == nil {
			for _, item := range list {
				if item == nil {
					continue
				}
				out = append(out, normalizeRemoteDescriptorMap(item, "", sshHosts))
			}
		}
	}
	return out
}

func formatLocalSSHConfigDescription(h localSSHConfigHost) string {
	target := strings.TrimSpace(h.HostName)
	if target == "" {
		return ""
	}
	var sb strings.Builder
	if u := strings.TrimSpace(h.User); u != "" {
		sb.WriteString(u)
		sb.WriteByte('@')
	}
	sb.WriteString(target)
	if h.Port > 0 && h.Port != 22 {
		sb.WriteByte(':')
		sb.WriteString(strconv.Itoa(h.Port))
	}
	return sb.String()
}

// HandleRemotes serves /gateway/remotes* and /gateway/environments.
func (p *Proxy) HandleRemotes(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/remotes":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()

		skipEnv := p.isEnvironmentsUnavailable()
		var (
			remBody, connBody, envBody       []byte
			remStatus, connStatus, envStatus int
			remErr, connErr, envErr          error
			wg                               sync.WaitGroup
		)
		wg.Add(2)
		safeGo("remotes.listRemotes", func() {
			defer wg.Done()
			remBody, remStatus, remErr = p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "ListRemotes", map[string]interface{}{
				"includeAutodetected": true,
				"includeSaved":        true,
			})
		})
		safeGo("remotes.listConnected", func() {
			defer wg.Done()
			connBody, connStatus, connErr = p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "ListConnectedRemotes", map[string]interface{}{})
		})
		if !skipEnv {
			wg.Add(1)
			safeGo("remotes.listEnvironments", func() {
				defer wg.Done()
				envBody, envStatus, envErr = p.callUpstreamRPC(ctx, "ListEnvironments", map[string]interface{}{})
			})
		}
		wg.Wait()

		sshHosts := discoverLocalSSHConfigHosts()

		environments := make([]interface{}, 0)
		if !skipEnv {
			if envErr == nil && envStatus == http.StatusOK {
				p.markEnvironmentsAvailable()
				var parsed struct {
					Environments []interface{} `json:"environments"`
				}
				if json.Unmarshal(envBody, &parsed) == nil && parsed.Environments != nil {
					environments = parsed.Environments
				}
			} else if envErr == nil && isUnimplementedRPCResponse(envStatus, envBody) {
				p.markEnvironmentsUnavailable()
			}
		}

		connected := make([]map[string]interface{}, 0)
		var connErrMsg string
		if connErr != nil {
			connErrMsg = connErr.Error()
		} else if connStatus != http.StatusOK {
			connErrMsg = extractConnectErrorMessage(connBody, fmt.Sprintf("ListConnectedRemotes HTTP %d", connStatus))
		} else {
			connected = parseNormalizedConnectedRemotes(connBody, sshHosts)
		}

		p.remoteJobsMu.Lock()
		p.cleanupStaleRemoteJobsLocked()
		jobs := make([]RemoteConnectJobSnapshot, 0, len(p.remoteJobs))
		for _, j := range p.remoteJobs {
			jobs = append(jobs, j.getSnapshotForLang(uiLang))
		}
		p.remoteJobsMu.Unlock()

		// Propagate ListRemotes failures instead of silently returning an empty list.
		if remErr != nil || remStatus != http.StatusOK {
			errStatus := remStatus
			var remErrMsg string
			if remErr != nil {
				remErrMsg = remErr.Error()
				if errStatus < 400 {
					errStatus = http.StatusBadGateway
				}
			} else {
				remErrMsg = extractConnectErrorMessage(remBody, fmt.Sprintf("ListRemotes HTTP %d", remStatus))
				if errStatus < 400 {
					errStatus = http.StatusBadGateway
				}
			}
			errsMap := map[string]string{"remotes": remErrMsg}
			if connErrMsg != "" {
				errsMap["connected"] = connErrMsg
			}
			writeJSONStatus(w, errStatus, map[string]interface{}{
				"ok":           false,
				"error":        remErrMsg,
				"errors":       errsMap,
				"remotes":      []interface{}{},
				"connected":    connected,
				"environments": environments,
				"jobs":         jobs,
			})
			return
		}

		remotes := parseNormalizedRemoteList(remBody, sshHosts)
		seenID := make(map[string]map[string]interface{}, len(remotes))
		seenRaw := make(map[string]map[string]interface{}, len(remotes))
		seenNameLower := make(map[string]bool, len(remotes))
		for _, rm := range remotes {
			if id, _ := rm["remoteId"].(string); id != "" {
				seenID[id] = rm
			}
			if raw, _ := rm["remoteMultiHopRaw"].(string); raw != "" {
				seenRaw[raw] = rm
			}
			if n, _ := rm["name"].(string); strings.TrimSpace(n) != "" {
				seenNameLower[strings.ToLower(strings.TrimSpace(n))] = true
			}
		}

		// Antigravity 2.38+ keeps RemoteDescriptorStore in-memory without scanning ~/.ssh/config;
		// supplement with local ~/.ssh/config aliases using sshconfig://<alias> (supported by ssh.Connector).
		for _, h := range sshHosts {
			rawURI := "sshconfig://" + h.Alias
			rid := hashRemoteMultiHop(rawURI)
			if seenID[rid] != nil || seenRaw[rawURI] != nil || seenNameLower[strings.ToLower(h.Alias)] {
				continue
			}
			desc := normalizeRemoteDescriptorMap(map[string]interface{}{
				"remoteId":       rid,
				"name":           h.Alias,
				"description":    formatLocalSSHConfigDescription(h),
				"type":           "autodetected",
				"remoteMultiHop": rawURI,
			}, rid, sshHosts)
			remotes = append(remotes, desc)
			seenID[rid] = desc
			seenRaw[rawURI] = desc
			seenNameLower[strings.ToLower(h.Alias)] = true
		}

		// Enrich connected entries with human-readable names from remotes, and surface any
		// connected remote not already listed in remotes so users can inspect or disconnect it.
		for _, c := range connected {
			cid, _ := c["remoteId"].(string)
			craw, _ := c["remoteMultiHopRaw"].(string)
			matched := seenID[cid]
			if matched == nil && craw != "" {
				matched = seenRaw[craw]
			}
			if matched != nil {
				cname, _ := c["name"].(string)
				mname, _ := matched["name"].(string)
				if mname != "" && (strings.TrimSpace(cname) == "" || cname == cid) {
					c["name"] = mname
				}
				continue
			}
			remotes = append(remotes, c)
			if cid != "" {
				seenID[cid] = c
			}
			if craw != "" {
				seenRaw[craw] = c
			}
		}

		resp := map[string]interface{}{
			"ok":           true,
			"remotes":      remotes,
			"connected":    connected,
			"environments": environments,
			"jobs":         jobs,
		}
		if connErrMsg != "" {
			resp["connectedError"] = connErrMsg
			resp["errors"] = map[string]string{"connected": connErrMsg}
		}
		writeJSONStatus(w, http.StatusOK, resp)

	case "/gateway/remotes/connect":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Name           string      `json:"name"`
			Host           string      `json:"host"`
			User           string      `json:"user"`
			Port           int         `json:"port"`
			RemoteID       string      `json:"remoteId"`
			RemoteMultiHop interface{} `json:"remoteMultiHop"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		sshHosts := discoverLocalSSHConfigHosts()
		multiHopStr := buildRemoteMultiHopString(req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port, sshHosts)
		if multiHopStr == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少远端主机配置", "缺少遠端主機設定", "Missing remote host configuration", "リモートホスト設定が不足しています", "Uzak ana bilgisayar yapılandırması eksik", "Thiếu cấu hình máy chủ từ xa", "원격 호스트 구성이 누락되었습니다", "Configuração de host remoto ausente", "Отсутствует конфигурация удалённого хоста", "Falta la configuración del host remoto", "Konfiguration des Remote-Hosts fehlt", "Configuration de l'hôte distant manquante", "Konfigurasi host jarak jauh tidak ada", "ขาดการตั้งค่าโฮสต์ระยะไกล", "Configurazione host remoto mancante", "Brak konfiguracji zdalnego hosta", "إعداد المضيف البعيد مفقود", "Відсутня конфігурація віддаленого хоста", "חסרה תצורת מארח מרוחק", "Konfigurasi hos jauh tiada"))
			return
		}
		legacyMultiHop := buildLegacyRemoteMultiHopObj(multiHopStr, req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port)
		jobID := newRandomJobID("ssh")
		jobCtx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		job := &remoteConnectJob{
			cancel:  cancel,
			created: time.Now(),
			msgKind: "connecting",
			snapshot: RemoteConnectJobSnapshot{
				JobID:     jobID,
				Name:      firstNonEmpty(strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), firstHopHostFromMultiHop(multiHopStr)),
				RemoteID:  firstNonEmpty(strings.TrimSpace(req.RemoteID), hashRemoteMultiHop(multiHopStr)),
				Status:    "connecting",
				Message:   i18n.T20For(uiLang, "正在建立 SSH 连接...", "正在建立 SSH 連線...", "Establishing SSH connection...", "SSH 接続を確立中...", "SSH bağlantısı kuruluyor...", "Đang thiết lập kết nối SSH...", "SSH 연결을 설정하는 중...", "Estabelecendo conexão SSH...", "Установка SSH-соединения...", "Estableciendo conexión SSH...", "SSH-Verbindung wird hergestellt...", "Établissement de la connexion SSH...", "Membangun koneksi SSH...", "กำลังสร้างการเชื่อมต่อ SSH...", "Connessione SSH in corso...", "Nawiązywanie połączenia SSH...", "جارٍ إنشاء اتصال SSH...", "Встановлення SSH-з'єднання...", "יוצר חיבור SSH...", "Mewujudkan sambungan SSH..."),
				UpdatedAt: time.Now().UTC().Format(time.RFC3339),
			},
		}
		p.remoteJobsMu.Lock()
		if p.remoteJobs == nil {
			p.remoteJobs = make(map[string]*remoteConnectJob)
		}
		p.cleanupStaleRemoteJobsLocked()
		p.remoteJobs[jobID] = job
		p.remoteJobsMu.Unlock()

		safeGo("remotes.connectStream", func() {
			p.runRemoteConnectStream(jobCtx, job, multiHopStr, legacyMultiHop)
		})

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":  true,
			"job": job.getSnapshotForLang(uiLang),
		})

	case "/gateway/remotes/connect/status":
		jobID := strings.TrimSpace(r.URL.Query().Get("jobId"))
		if jobID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 jobId", "缺少 jobId", "Missing jobId", "jobId が指定されていません", "jobId eksik", "Thiếu jobId", "jobId가 누락되었습니다", "jobId ausente", "Отсутствует jobId", "Falta jobId", "jobId fehlt", "jobId manquant", "jobId tidak ada", "ขาด jobId", "jobId mancante", "Brak parametru jobId", "معرّف jobId مفقود", "Відсутній параметр jobId", "חסר פרמטר jobId", "jobId tiada"))
			return
		}
		p.remoteJobsMu.Lock()
		job := p.remoteJobs[jobID]
		p.remoteJobsMu.Unlock()
		if job == nil {
			writeRPCError(w, http.StatusNotFound, i18n.T20For(uiLang, "连接任务不存在或已过期", "連線任務不存在或已過期", "Connection job not found or expired", "接続ジョブが存在しないか期限切れです", "Bağlantı işi bulunamadı veya süresi doldu", "Tác vụ kết nối không tồn tại hoặc đã hết hạn", "연결 작업이 없거나 만료되었습니다", "Tarefa de conexão não encontrada ou expirada", "Задача подключения не найдена или истекла", "La tarea de conexión no existe o ha expirado", "Verbindungsauftrag nicht gefunden oder abgelaufen", "Tâche de connexion introuvable ou expirée", "Tugas koneksi tidak ditemukan atau kedaluwarsa", "ไม่พบงานเชื่อมต่อหรือหมดอายุแล้ว", "Attività di connessione non trovata o scaduta", "Zadanie połączenia nie zostało znalezione lub wygasło", "مهمة الاتصال غير موجودة أو انتهت صلاحيتها", "Завдання підключення не знайдено або термін його дії закінчився", "משימת החיבור לא נמצאה או שפג תוקפה", "Tugas sambungan tidak ditemui atau telah tamat tempoh"))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":  true,
			"job": job.getSnapshotForLang(uiLang),
		})

	case "/gateway/remotes/prompt":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			JobID    string `json:"jobId"`
			RemoteID string `json:"remoteId"`
			Response string `json:"response"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		remoteID := strings.TrimSpace(req.RemoteID)
		if remoteID == "" && strings.TrimSpace(req.JobID) != "" {
			p.remoteJobsMu.Lock()
			if job := p.remoteJobs[strings.TrimSpace(req.JobID)]; job != nil {
				remoteID = job.getSnapshotForLang(uiLang).RemoteID
			}
			p.remoteJobsMu.Unlock()
		}
		if remoteID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 remoteId", "缺少 remoteId", "Missing remoteId", "remoteId が指定されていません", "remoteId eksik", "Thiếu remoteId", "remoteId가 누락되었습니다", "remoteId ausente", "Отсутствует remoteId", "Falta remoteId", "remoteId fehlt", "remoteId manquant", "remoteId tidak ada", "ขาด remoteId", "remoteId mancante", "Brak parametru remoteId", "معرّف remoteId مفقود", "Відсутній параметр remoteId", "חסר פרמטר remoteId", "remoteId tiada"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "RespondToPrompt", map[string]interface{}{
			"remoteId": remoteID,
			"response": req.Response,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "提交认证响应失败", "送出驗證回應失敗", "Failed to submit authentication response", "認証応答の送信に失敗しました", "Kimlik doğrulama yanıtı gönderilemedi", "Gửi phản hồi xác thực thất bại", "인증 응답 제출에 실패했습니다", "Falha ao enviar resposta de autenticação", "Не удалось отправить ответ аутентификации", "No se pudo enviar la respuesta de autenticación", "Authentifizierungsantwort konnte nicht gesendet werden", "Échec de l'envoi de la réponse d'authentification", "Gagal mengirim respons autentikasi", "ส่งการตอบกลับการยืนยันตัวตนไม่สำเร็จ", "Impossibile inviare la risposta di autenticazione", "Nie udało się przesłać odpowiedzi uwierzytelniania", "فشل إرسال استجابة المصادقة", "Не вдалося надіслати відповідь автентифікації", "שליחת תגובת האימות נכשלה", "Gagal menghantar respons pengesahan")))
			return
		}
		if strings.TrimSpace(req.JobID) != "" {
			p.remoteJobsMu.Lock()
			if job := p.remoteJobs[strings.TrimSpace(req.JobID)]; job != nil {
				job.mu.Lock()
				job.snapshot.Prompt = nil
				if job.snapshot.Status == "prompt" {
					job.snapshot.Status = "connecting"
					job.msgKind = "auth_submitted"
					job.snapshot.Message = i18n.T20For(uiLang, "已提交认证，正在继续连接...", "已送出驗證，正在繼續連線...", "Authentication submitted, continuing connection...", "認証を送信しました。接続を続行中...", "Kimlik doğrulama gönderildi, bağlantı sürdürülüyor...", "Đã gửi xác thực, đang tiếp tục kết nối...", "인증을 제출했습니다. 연결을 계속하는 중...", "Autenticação enviada, continuando conexão...", "Данные аутентификации отправлены, продолжение подключения...", "Autenticación enviada, continuando conexión...", "Authentifizierung übermittelt, Verbindung wird fortgesetzt...", "Authentification envoyée, poursuite de la connexion...", "Autentikasi dikirim, melanjutkan koneksi...", "ส่งการยืนยันตัวตนแล้ว กำลังเชื่อมต่อต่อ...", "Autenticazione inviata, connessione in corso...", "Przesłano uwierzytelnianie, kontynuowanie połączenia...", "تم إرسال المصادقة، جارٍ متابعة الاتصال...", "Автентифікацію надіслано, продовження підключення...", "האימות נשלח, ממשיך בחיבור...", "Pengesahan dihantar, meneruskan sambungan...")
				}
				job.snapshot.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				job.mu.Unlock()
			}
			p.remoteJobsMu.Unlock()
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/remotes/disconnect":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			RemoteID       string      `json:"remoteId"`
			Name           string      `json:"name"`
			Host           string      `json:"host"`
			User           string      `json:"user"`
			Port           int         `json:"port"`
			RemoteMultiHop interface{} `json:"remoteMultiHop"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		remoteID := strings.TrimSpace(req.RemoteID)
		if remoteID == "" {
			if mh := buildRemoteMultiHopString(req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port, discoverLocalSSHConfigHosts()); mh != "" {
				remoteID = hashRemoteMultiHop(mh)
			}
		}
		if remoteID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 remoteId", "缺少 remoteId", "Missing remoteId", "remoteId が指定されていません", "remoteId eksik", "Thiếu remoteId", "remoteId가 누락되었습니다", "remoteId ausente", "Отсутствует remoteId", "Falta remoteId", "remoteId fehlt", "remoteId manquant", "remoteId tidak ada", "ขาด remoteId", "remoteId mancante", "Brak parametru remoteId", "معرّف remoteId مفقود", "Відсутній параметр remoteId", "חסר פרמטר remoteId", "remoteId tiada"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "DisconnectRemote", map[string]interface{}{
			"remoteId": remoteID,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "断开远端连接失败", "中斷遠端連線失敗", "Failed to disconnect remote host", "リモート接続の切断に失敗しました", "Uzak ana bilgisayar bağlantısı kesilemedi", "Ngắt kết nối máy chủ từ xa thất bại", "원격 호스트 연결 해제에 실패했습니다", "Falha ao desconectar host remoto", "Не удалось отключить удалённый хост", "No se pudo desconectar el host remoto", "Remote-Host konnte nicht getrennt werden", "Impossible de déconnecter l'hôte distant", "Gagal memutuskan koneksi host jarak jauh", "ไม่สามารถตัดการเชื่อมต่อโฮสต์ระยะไกลได้", "Impossibile disconnettere l'host remoto", "Nie udało się rozłączyć zdalnego hosta", "فشل قطع الاتصال بالمضيف البعيد", "Не вдалося від'єднатися від віддаленого хоста", "הניתוק מהמארח המרוחק נכשל", "Gagal memutuskan sambungan hos jauh")))
			return
		}
		p.invalidateProjectsCache()
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/remotes/save":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			Name           string      `json:"name"`
			Description    string      `json:"description"`
			Type           string      `json:"type"`
			Host           string      `json:"host"`
			User           string      `json:"user"`
			Port           int         `json:"port"`
			RemoteMultiHop interface{} `json:"remoteMultiHop"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 128*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		sshHosts := discoverLocalSSHConfigHosts()
		multiHopStr := buildRemoteMultiHopString(req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port, sshHosts)
		if multiHopStr == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少主机名或地址", "缺少主機名稱或位址", "Missing host name or address", "ホスト名またはアドレスが指定されていません", "Ana bilgisayar adı veya adresi eksik", "Thiếu tên máy chủ hoặc địa chỉ", "호스트 이름 또는 주소가 누락되었습니다", "Nome de host ou endereço ausente", "Отсутствует имя хоста или адрес", "Falta el nombre de host o la dirección", "Hostname oder Adresse fehlt", "Nom d'hôte ou adresse manquant", "Nama host atau alamat tidak ada", "ขาดชื่อโฮสต์หรือที่อยู่", "Nome host o indirizzo mancante", "Brak nazwy hosta lub adresu", "اسم المضيف أو العنوان مفقود", "Відсутня назва або адреса хоста", "חסר שם מארח או כתובת", "Nama atau alamat hos tiada"))
			return
		}
		// Antigravity 2.38+ RemoteDescriptorStore.ListRemotes filters strictly on descriptor.type == "saved" or "autodetected".
		remoteType := strings.TrimSpace(req.Type)
		if remoteType == "" {
			remoteType = "saved"
		}
		desc := map[string]interface{}{
			"name":           firstNonEmpty(strings.TrimSpace(req.Name), strings.TrimSpace(req.Host), firstHopHostFromMultiHop(multiHopStr)),
			"description":    strings.TrimSpace(req.Description),
			"type":           remoteType,
			"remoteMultiHop": multiHopStr,
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "SaveRemote", map[string]interface{}{
			"descriptor": desc,
		})
		if err == nil && isRemoteMultiHopExpectsObjectError(status, body) {
			if legacyObj := buildLegacyRemoteMultiHopObj(multiHopStr, req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port); legacyObj != nil {
				desc["remoteMultiHop"] = legacyObj
				body, status, err = p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "SaveRemote", map[string]interface{}{
					"descriptor": desc,
				})
			}
		}
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "保存远端主机失败", "儲存遠端主機失敗", "Failed to save remote host", "リモートホストの保存に失敗しました", "Uzak ana bilgisayar kaydedilemedi", "Lưu máy chủ từ xa thất bại", "원격 호스트 저장에 실패했습니다", "Falha ao salvar host remoto", "Не удалось сохранить удалённый хост", "No se pudo guardar el host remoto", "Remote-Host konnte nicht gespeichert werden", "Impossible d'enregistrer l'hôte distant", "Gagal menyimpan host jarak jauh", "ไม่สามารถบันทึกโฮสต์ระยะไกลได้", "Impossibile salvare l'host remoto", "Nie udało się zapisać zdalnego hosta", "فشل حفظ المضيف البعيد", "Не вдалося зберегти віддалений хост", "שמירת המארח המרוחק נכשלה", "Gagal menyimpan hos jauh")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":             true,
			"remoteId":       hashRemoteMultiHop(multiHopStr),
			"remoteMultiHop": multiHopStr,
		})

	case "/gateway/remotes/delete":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			RemoteID       string      `json:"remoteId"`
			Name           string      `json:"name"`
			Host           string      `json:"host"`
			User           string      `json:"user"`
			Port           int         `json:"port"`
			RemoteMultiHop interface{} `json:"remoteMultiHop"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		remoteID := strings.TrimSpace(req.RemoteID)
		if remoteID == "" {
			if mh := buildRemoteMultiHopString(req.RemoteMultiHop, req.Name, req.Host, req.User, req.Port, discoverLocalSSHConfigHosts()); mh != "" {
				remoteID = hashRemoteMultiHop(mh)
			}
		}
		if remoteID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 remoteId", "缺少 remoteId", "Missing remoteId", "remoteId が指定されていません", "remoteId eksik", "Thiếu remoteId", "remoteId가 누락되었습니다", "remoteId ausente", "Отсутствует remoteId", "Falta remoteId", "remoteId fehlt", "remoteId manquant", "remoteId tidak ada", "ขาด remoteId", "remoteId mancante", "Brak parametru remoteId", "معرّف remoteId مفقود", "Відсутній параметр remoteId", "חסר פרמטר remoteId", "remoteId tiada"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		body, status, err := p.callServiceRPC(ctx, p.upstreamClient(), svcRemoting, "DeleteRemote", map[string]interface{}{
			"remoteId": remoteID,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "删除远端主机失败", "刪除遠端主機失敗", "Failed to delete remote host", "リモートホストの削除に失敗しました", "Uzak ana bilgisayar silinemedi", "Xóa máy chủ từ xa thất bại", "원격 호스트 삭제에 실패했습니다", "Falha ao excluir host remoto", "Не удалось удалить удалённый хост", "No se pudo eliminar el host remoto", "Remote-Host konnte nicht gelöscht werden", "Impossible de supprimer l'hôte distant", "Gagal menghapus host jarak jauh", "ไม่สามารถลบโฮสต์ระยะไกลได้", "Impossibile eliminare l'host remoto", "Nie udało się usunąć zdalnego hosta", "فشل حذف المضيف البعيد", "Не вдалося видалити віддалений хост", "מחיקת המארח המרוחק נכשלה", "Gagal memadamkan hos jauh")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/environments":
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		body, status, err := p.callUpstreamRPC(ctx, "ListEnvironments", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			if isUnimplementedRPCResponse(status, body) {
				p.markEnvironmentsUnavailable()
			}
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "获取环境列表失败", "取得環境清單失敗", "Failed to list environments", "環境一覧の取得に失敗しました", "Ortamlar listelenemedi", "Tải danh sách môi trường thất bại", "환경 목록을 불러오지 못했습니다", "Falha ao listar ambientes", "Не удалось получить список окружений", "No se pudieron listar los entornos", "Umgebungen konnten nicht aufgelistet werden", "Impossible de lister les environnements", "Gagal mengambil daftar lingkungan", "ไม่สามารถดึงรายการสภาพแวดล้อมได้", "Impossibile elencare gli ambienti", "Nie udało się pobrać listy środowisk", "فشل سرد البيئات", "Не вдалося отримати список середовищ", "טעינת רשימת הסביבות נכשלה", "Gagal menyenaraikan persekitaran")))
			return
		}
		p.markEnvironmentsAvailable()
		var up map[string]interface{}
		if json.Unmarshal(body, &up) != nil {
			up = map[string]interface{}{}
		}
		up["ok"] = true
		if _, has := up["environments"]; !has {
			up["environments"] = []interface{}{}
		}
		writeJSONStatus(w, http.StatusOK, up)

	default:
		http.NotFound(w, r)
	}
}
