package proxy

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
	"antigravity-mobile/internal/localtls"
	"antigravity-mobile/internal/procutil"
)

var validBranchNameRe = regexp.MustCompile(`^[A-Za-z0-9._/\-]+$`)

type cachedSidecarTarget struct {
	id    string
	url   *url.URL
	ports []int
}

var (
	reSidecarHTMLRootAttr    = regexp.MustCompile(`(?i)\b(src|href|action)(\s*=\s*)(["'])(/[^"']*)(["'])`)
	reSidecarHTMLHeadOpen    = regexp.MustCompile(`(?i)<head\b[^>]*>`)
	reSidecarHTMLHeadTagStop = regexp.MustCompile(`(?i)<(?:script|link|style|/head)\b`)
	reSidecarHTMLMetaCharset = regexp.MustCompile(`(?is)<meta\b[^>]*(?:\bcharset\s*=|\bhttp-equiv\s*=\s*["']?content-type["']?)[^>]*>`)
)

var (
	sidecarLoopbackTransport = &http.Transport{
		Proxy:           nil, // Never send local sidecar UI traffic through HTTP_PROXY/HTTPS_PROXY
		TLSClientConfig: localtls.ClientConfig(),
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, portStr, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			if !isLoopbackHost(host) {
				return nil, fmt.Errorf("sidecar target %q is not loopback", host)
			}
			dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
			if ip := net.ParseIP(strings.TrimRight(strings.TrimSpace(host), ".")); ip != nil {
				if !ip.IsLoopback() {
					return nil, fmt.Errorf("sidecar IP %q is not loopback", host)
				}
				return dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), portStr))
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, strings.TrimRight(strings.TrimSpace(host), "."))
			if err != nil {
				return nil, err
			}
			var lastErr error
			for _, ipa := range ips {
				if !ipa.IP.IsLoopback() {
					return nil, fmt.Errorf("sidecar host %q resolved to non-loopback IP %s", host, ipa.IP.String())
				}
				conn, derr := dialer.DialContext(ctx, network, net.JoinHostPort(ipa.IP.String(), portStr))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if lastErr == nil {
				return nil, fmt.Errorf("no loopback IP resolved for sidecar host %q", host)
			}
			return nil, lastErr
		},
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     60 * time.Second,
	}

	sidecarUICacheMu   sync.RWMutex
	sidecarUICachePort int
	sidecarUICacheAt   time.Time
	sidecarUICacheList []cachedSidecarTarget
)

func invalidateSidecarUICache() {
	sidecarUICacheMu.Lock()
	sidecarUICacheAt = time.Time{}
	sidecarUICacheList = nil
	sidecarUICacheMu.Unlock()
}

// HandleMcpManage handles reading states, toggling, and refreshing MCP servers via
// GetMcpServerStates, ToggleMcpServer & RefreshMcpServers.
func (p *Proxy) HandleMcpManage(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/mcp/states":
		if r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetMcpServerStates", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "获取 MCP 状态失败", "取得 MCP 狀態失敗", "Failed to fetch MCP server states", "MCP 状態の取得に失敗しました", "MCP sunucu durumları alınamadı", "Không thể lấy trạng thái máy chủ MCP", "MCP 서버 상태를 가져오지 못했습니다", "Falha ao obter estados dos servidores MCP", "Не удалось получить состояние серверов MCP", "No se pudo obtener el estado de los servidores MCP", "MCP-Serverstatus konnte nicht abgerufen werden", "Impossible de récupérer l'état des serveurs MCP", "Gagal mengambil status server MCP", "ไม่สามารถดึงสถานะเซิร์ฟเวอร์ MCP ได้", "Impossibile recuperare lo stato dei server MCP", "Nie udało się pobrać statusu serwerów MCP", "فشل جلب حالات خوادم MCP", "Не вдалося отримати стан серверів MCP", "אחזור מצב שרתי MCP נכשל", "Gagal mendapatkan status pelayan MCP")))
			return
		}
		var up struct {
			States    []json.RawMessage `json:"states"`
			IsLoading bool              `json:"isLoading"`
		}
		if err := json.Unmarshal(body, &up); err != nil {
			writeRPCError(w, http.StatusBadGateway, i18n.T20For(uiLang, "解析 MCP 状态响应失败", "解析 MCP 狀態回應失敗", "Failed to parse MCP server states", "MCP 状態レスポンスの解析に失敗しました", "MCP sunucu durumları ayrıştırılamadı", "Không thể phân tích phản hồi trạng thái MCP", "MCP 서버 상태 응답을 구문 분석하지 못했습니다", "Falha ao analisar os estados dos servidores MCP", "Не удалось разобрать ответ о состоянии серверов MCP", "No se pudo analizar la respuesta de estado de los servidores MCP", "MCP-Serverstatus-Antwort konnte nicht verarbeitet werden", "Impossible d'analyser l'état des serveurs MCP", "Gagal mengurai status server MCP", "ไม่สามารถแยกวิเคราะห์สถานะเซิร์ฟเวอร์ MCP ได้", "Impossibile analizzare lo stato dei server MCP", "Nie udało się przeanalizować statusu serwerów MCP", "فشل تحليل حالات خوادم MCP", "Не вдалося розібрати стан серверів MCP", "ניתוח מצב שרתי MCP נכשל", "Gagal menghuraikan status pelayan MCP"))
			return
		}
		if up.States == nil {
			up.States = []json.RawMessage{}
		}
		// Build a lightweight flattened servers list alongside raw states for backward compatibility.
		servers := make([]map[string]interface{}, 0, len(up.States))
		for _, raw := range up.States {
			var s struct {
				Spec struct {
					ServerName         string `json:"serverName"`
					Command            string `json:"command"`
					ServerURL          string `json:"serverUrl"`
					Disabled           bool   `json:"disabled"`
					PluginName         string `json:"pluginName"`
					PluginAuthProvider string `json:"pluginAuthProvider"`
				} `json:"spec"`
				Status            string            `json:"status"`
				Error             string            `json:"error"`
				ToolErrors        []string          `json:"toolErrors"`
				Tools             []json.RawMessage `json:"tools"`
				Instructions      string            `json:"instructions"`
				AuthURL           string            `json:"authUrl"`
				HasAuthToken      bool              `json:"hasAuthToken"`
				NeedsPluginSignIn bool              `json:"needsPluginSignIn"`
			}
			if err := json.Unmarshal(raw, &s); err != nil {
				continue
			}
			disabledByAdmin := strings.Contains(strings.ToUpper(s.Status), "DISABLED_BY_ADMIN")
			disabled := s.Spec.Disabled || disabledByAdmin || strings.Contains(strings.ToUpper(s.Status), "STOPPED") || strings.EqualFold(s.Status, "MCP_SERVER_STATUS_DISABLED")
			servers = append(servers, map[string]interface{}{
				"serverName":         s.Spec.ServerName,
				"command":            s.Spec.Command,
				"serverUrl":          s.Spec.ServerURL,
				"pluginName":         s.Spec.PluginName,
				"pluginAuthProvider": s.Spec.PluginAuthProvider,
				"status":             s.Status,
				"disabled":           disabled,
				"enabled":            !disabled,
				"error":              s.Error,
				"toolErrors":         s.ToolErrors,
				"instructions":       s.Instructions,
				"authUrl":            s.AuthURL,
				"hasAuthToken":       s.HasAuthToken,
				"needsPluginSignIn":  s.NeedsPluginSignIn,
				"toolCount":          len(s.Tools),
			})
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"states":    up.States,
			"servers":   servers,
			"isLoading": up.IsLoading,
		})
	case "/gateway/mcp/toggle":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			ServerName string `json:"serverName"`
			Enabled    bool   `json:"enabled"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		if strings.TrimSpace(req.ServerName) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 serverName", "缺少 serverName", "Missing serverName", "serverName が指定されていません", "serverName eksik", "Thiếu serverName", "serverName이 누락되었습니다", "serverName ausente", "Отсутствует serverName", "Falta serverName", "serverName fehlt", "serverName manquant", "serverName tidak ada", "ขาด serverName", "serverName mancante", "Brak parametru serverName", "اسم الخادم serverName مفقود", "Відсутній параметр serverName", "חסר פרמטר serverName", "serverName tiada"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "ToggleMcpServer", map[string]interface{}{
			"serverName": req.ServerName,
			"enabled":    req.Enabled,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			errMsg := extractConnectErrorMessage(body, i18n.T20For(uiLang, "切换 MCP 服务状态失败", "切換 MCP 服務狀態失敗", "Failed to toggle MCP server", "MCP サーバーの切り替えに失敗しました", "MCP sunucusu değiştirilemedi", "Không thể bật/tắt máy chủ MCP", "MCP 서버 전환에 실패했습니다", "Falha ao alternar servidor MCP", "Не удалось переключить состояние сервера MCP", "No se pudo cambiar el estado del servidor MCP", "MCP-Serverstatus konnte nicht umgeschaltet werden", "Impossible de changer l'état du serveur MCP", "Gagal mengubah status server MCP", "ไม่สามารถสลับสถานะเซิร์ฟเวอร์ MCP ได้", "Impossibile cambiare lo stato del server MCP", "Nie udało się przełączyć stanu serwera MCP", "فشل تبديل حالة خادم MCP", "Не вдалося перемкнути сервер MCP", "שינוי מצב שרת MCP נכשל", "Gagal menogol pelayan MCP"))
			if strings.Contains(strings.ToLower(errMsg), "not found in config") {
				errMsg = i18n.T20For(
					uiLang,
					"该 MCP 由插件托管，请前往「插件」标签页管理对应插件",
					"此 MCP 由外掛託管，請前往「外掛」分頁管理對應外掛",
					"This MCP server is managed by a plugin. Manage it in the Plugins tab.",
					"この MCP はプラグイン管理対象です。「プラグイン」タブから管理してください。",
					"Bu MCP sunucusu bir eklenti tarafından yönetiliyor. Eklentiler sekmesinden yönetin.",
					"Máy chủ MCP này do plugin quản lý. Hãy quản lý tại thẻ Plugin.",
					"이 MCP 서버는 플러그인에서 관리됩니다. 플러그인 탭에서 관리해 주세요.",
					"Este servidor MCP é gerenciado por um plugin. Gerencie-o na aba Plugins.",
					"Этот MCP-сервер управляется плагином. Управляйте им на вкладке «Плагины».",
					"Este servidor MCP está gestionado por un plugin. Adminístralo en la pestaña Plugins.",
					"Dieser MCP-Server wird von einem Plugin verwaltet. Verwalte ihn im Tab „Plugins“.",
					"Ce serveur MCP est géré par un plugin. Gérez-le dans l'onglet Plugins.",
					"Server MCP ini dikelola oleh plugin. Kelola di tab Plugin.",
					"เซิร์ฟเวอร์ MCP นี้จัดการโดยปลั๊กอิน กรุณาจัดการที่แท็บปลั๊กอิน",
					"Questo server MCP è gestito da un plugin. Gestiscilo nella scheda Plugins.",
					"Ten serwer MCP jest zarządzany przez wtyczkę. Zarządzaj nim w zakładce Plugins.",
					"يُدار خادم MCP هذا بواسطة إضافة. أدره من تبويب Plugins.", "Цим сервером MCP керує плагін. Керуйте ним на вкладці Plugins.", "שרת MCP זה מנוהל על ידי תוסף. נהל אותו בלשונית Plugins.", "Pelayan MCP ini diuruskan oleh pemalam. Uruskannya dalam tab Plugins.",
				)
			}
			writeRPCError(w, status, errMsg)
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "serverName": req.ServerName, "enabled": req.Enabled})
	case "/gateway/mcp/refresh":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "RefreshMcpServers", map[string]interface{}{})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "刷新 MCP 服务失败", "重新整理 MCP 服務失敗", "Failed to refresh MCP servers", "MCP サーバーの更新に失敗しました", "MCP sunucuları yenilenemedi", "Làm mới máy chủ MCP thất bại", "MCP 서버 새로고침에 실패했습니다", "Falha ao atualizar servidores MCP", "Не удалось обновить серверы MCP", "No se pudieron actualizar los servidores MCP", "MCP-Server konnten nicht aktualisiert werden", "Impossible d'actualiser les serveurs MCP", "Gagal menyegarkan server MCP", "ไม่สามารถรีเฟรชเซิร์ฟเวอร์ MCP ได้", "Impossibile aggiornare i server MCP", "Nie udało się odświeżyć serwerów MCP", "فشل تحديث خوادم MCP", "Не вдалося оновити сервери MCP", "רענון שרתי MCP נכשל", "Gagal memuat semula pelayan MCP")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

// mcpAppStepContext caches the latest tool input/result metadata for inline MCP App embeds
// so /api/v1/files/content?uri=ui://... can hydrate SEP-1865 apps without mutating trajectories.
type mcpAppStepContext struct {
	ServerName     string
	ToolName       string
	ResourceURI    string
	ArgumentsJSON  string
	ToolResultJSON string
	UpdatedAt      time.Time
}

const maxMcpAppStepCacheEntries = 2048

var (
	mcpAppStepCacheMu sync.RWMutex
	mcpAppStepCache   = map[string]mcpAppStepContext{}
)

func putMcpAppStepCacheLocked(key string, entry mcpAppStepContext) {
	if key == "" {
		return
	}
	if _, exists := mcpAppStepCache[key]; !exists && len(mcpAppStepCache) >= maxMcpAppStepCacheEntries {
		var oldestKey string
		var oldestAt time.Time
		for k, v := range mcpAppStepCache {
			if oldestKey == "" || v.UpdatedAt.Before(oldestAt) {
				oldestKey = k
				oldestAt = v.UpdatedAt
			}
		}
		if oldestKey != "" {
			delete(mcpAppStepCache, oldestKey)
		}
	}
	mcpAppStepCache[key] = entry
}

func cacheMcpAppStepContexts(cascadeID string, steps []TrajectoryStep) {
	cid := strings.TrimSpace(cascadeID)
	now := time.Now()
	var collected []struct {
		stepIdx int
		entry   mcpAppStepContext
	}
	for idx, s := range steps {
		if s.McpTool == nil || s.McpTool.AppView == nil {
			continue
		}
		rawURI := strings.TrimSpace(s.McpTool.AppView.ResourceURI)
		if rawURI == "" {
			continue
		}
		_, _, cleanURI, _, _ := splitMcpAppURI(rawURI)
		srv := strings.TrimSpace(s.McpTool.ServerName)
		toolName := strings.TrimSpace(s.McpTool.ToolName)
		if toolName == "" && s.McpTool.ToolCall != nil {
			toolName = strings.TrimSpace(s.McpTool.ToolCall.Name)
		}
		argsJSON := strings.TrimSpace(s.McpTool.ArgumentsJson)
		if argsJSON == "" && s.McpTool.ToolCall != nil {
			argsJSON = strings.TrimSpace(s.McpTool.ToolCall.ArgumentsJson)
		}
		resultJSON := strings.TrimSpace(s.McpTool.AppView.CallToolResultJSON)
		collected = append(collected, struct {
			stepIdx int
			entry   mcpAppStepContext
		}{
			stepIdx: idx,
			entry: mcpAppStepContext{
				ServerName:     srv,
				ToolName:       toolName,
				ResourceURI:    cleanURI,
				ArgumentsJSON:  argsJSON,
				ToolResultJSON: resultJSON,
				UpdatedAt:      now,
			},
		})
	}
	if len(collected) == 0 {
		return
	}
	mcpAppStepCacheMu.Lock()
	defer mcpAppStepCacheMu.Unlock()
	for _, item := range collected {
		uriKey := strings.ToLower(item.entry.ResourceURI)
		if cid != "" {
			putMcpAppStepCacheLocked("step:"+cid+":"+strconv.Itoa(item.stepIdx), item.entry)
			putMcpAppStepCacheLocked("uri:"+cid+"|"+uriKey, item.entry)
		}
		if item.entry.ServerName != "" {
			putMcpAppStepCacheLocked("latest:"+strings.ToLower(item.entry.ServerName)+"|"+uriKey, item.entry)
		}
		putMcpAppStepCacheLocked("latest_uri:"+uriKey, item.entry)
	}
}

func lookupMcpAppStepContext(cascadeID, serverName, cleanURI string, stepIdx int, hasStep bool) (mcpAppStepContext, bool) {
	uriKey := strings.ToLower(strings.TrimSpace(cleanURI))
	if uriKey == "" {
		return mcpAppStepContext{}, false
	}
	cid := strings.TrimSpace(cascadeID)
	srv := strings.ToLower(strings.TrimSpace(serverName))

	mcpAppStepCacheMu.RLock()
	defer mcpAppStepCacheMu.RUnlock()

	if cid != "" && hasStep && stepIdx >= 0 {
		if v, ok := mcpAppStepCache["step:"+cid+":"+strconv.Itoa(stepIdx)]; ok {
			if v.ResourceURI == "" || strings.EqualFold(strings.TrimSpace(v.ResourceURI), uriKey) {
				return v, true
			}
		}
		// Never fall back across steps or conversations when cascade + step were explicitly requested.
		return mcpAppStepContext{}, false
	}
	if cid != "" {
		if v, ok := mcpAppStepCache["uri:"+cid+"|"+uriKey]; ok {
			return v, true
		}
		// Never fall back to global latest entries when cascadeID is specified.
		return mcpAppStepContext{}, false
	}
	if srv != "" {
		if v, ok := mcpAppStepCache["latest:"+srv+"|"+uriKey]; ok {
			return v, true
		}
	}
	if v, ok := mcpAppStepCache["latest_uri:"+uriKey]; ok {
		return v, true
	}
	return mcpAppStepContext{}, false
}

// rehydrateMcpAppStepContext refills mcpAppStepCache for cascadeID on cache miss
// (e.g. after gateway restart or LRU eviction). It first scans the in-memory trajectory
// cache without issuing an upstream RPC (avoiding ParseTrajectoryDetailsCached's fast
// path skipping cacheMcpAppStepContexts), then falls back to a bounded upstream fetch
// when the trajectory is absent, stale, or missing the requested step index.
func (p *Proxy) rehydrateMcpAppStepContext(ctx context.Context, cascadeID, serverName, cleanURI string, stepIdx int, hasStep bool) (mcpAppStepContext, bool) {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" {
		return mcpAppStepContext{}, false
	}

	var cachedSteps []TrajectoryStep
	var hasCachedEntry bool
	var cachedFetchedAt time.Time
	defaultTrajCache.trajCacheMu.RLock()
	if entry, ok := defaultTrajCache.trajCache[cid]; ok && entry != nil && entry.data != nil {
		hasCachedEntry = true
		cachedSteps = entry.data.Trajectory.Steps
		cachedFetchedAt = entry.fetchedAt
	}
	defaultTrajCache.trajCacheMu.RUnlock()

	if len(cachedSteps) > 0 {
		cacheMcpAppStepContexts(cid, cachedSteps)
		if v, ok := lookupMcpAppStepContext(cid, serverName, cleanURI, stepIdx, hasStep); ok {
			return v, true
		}
	}

	needUpstream := !hasCachedEntry || (hasStep && stepIdx >= len(cachedSteps)) || time.Since(cachedFetchedAt) > 5*time.Second
	if !needUpstream {
		return mcpAppStepContext{}, false
	}

	port, token := p.ActiveUpstream()
	if port == 0 {
		return mcpAppStepContext{}, false
	}
	rehydrateCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	maxAge := 60 * time.Second
	if hasCachedEntry {
		maxAge = 0
	}
	rawResp, err := p.fetchUpstreamTrajectoryWithMaxAgeContext(rehydrateCtx, cid, port, token, maxAge)
	if err != nil || rawResp == nil {
		return mcpAppStepContext{}, false
	}
	cacheMcpAppStepContexts(cid, rawResp.Trajectory.Steps)
	return lookupMcpAppStepContext(cid, serverName, cleanURI, stepIdx, hasStep)
}

// appendMcpAppScopeFragment appends Multigravity's synthetic cascade+step scope marker
// to a ui:// embed URI's fragment (preserving any pre-existing fragment via ~mgy=).
func appendMcpAppScopeFragment(rawURI, cascadeID string, stepIdx int) string {
	cid := strings.TrimSpace(cascadeID)
	if cid == "" || stepIdx < 0 {
		return rawURI
	}
	marker := "mgy=" + url.PathEscape(cid) + ":" + strconv.Itoa(stepIdx)
	if hashIdx := strings.IndexByte(rawURI, '#'); hashIdx >= 0 {
		frag := rawURI[hashIdx+1:]
		if strings.HasPrefix(frag, "mgy=") || strings.Contains(frag, "~mgy=") {
			return rawURI
		}
		if frag == "" {
			return rawURI + marker
		}
		return rawURI + "~" + marker
	}
	return rawURI + "#" + marker
}

// splitMcpAppURI separates an explicit serverName/server query parameter, the URI host
// fallback, optional synthetic mgyStep index, and the clean upstream ui:// resource URI
// (with Multigravity's synthetic routing query/fragment parameters stripped so upstream MCP servers
// receive the exact registered resource URI).
func splitMcpAppURI(rawURI string) (explicitServer, hostServer, cleanURI string, stepIdx int, hasStep bool) {
	explicitServer, hostServer, cleanURI, _, stepIdx, hasStep = splitMcpAppURIWithCascade(rawURI)
	return explicitServer, hostServer, cleanURI, stepIdx, hasStep
}

func splitMcpAppURIWithCascade(rawURI string) (explicitServer, hostServer, cleanURI, uriCascadeID string, stepIdx int, hasStep bool) {
	cleanURI = strings.TrimSpace(rawURI)
	if !strings.HasPrefix(strings.ToLower(cleanURI), "ui://") {
		return "", "", cleanURI, "", 0, false
	}
	u, err := url.Parse(cleanURI)
	if err != nil {
		return "", "", cleanURI, "", 0, false
	}
	hostServer = strings.TrimSpace(u.Host)
	q := u.Query()
	uriModified := false
	if sn := strings.TrimSpace(q.Get("serverName")); sn != "" {
		explicitServer = sn
		q.Del("serverName")
		uriModified = true
	} else if q.Has("serverName") {
		q.Del("serverName")
		uriModified = true
	}
	if sn := strings.TrimSpace(q.Get("server")); sn != "" {
		if explicitServer == "" {
			explicitServer = sn
		}
		q.Del("server")
		uriModified = true
	} else if q.Has("server") {
		q.Del("server")
		uriModified = true
	}
	if cidRaw := strings.TrimSpace(q.Get("mgyCascade")); cidRaw != "" {
		uriCascadeID = cidRaw
		q.Del("mgyCascade")
		uriModified = true
	} else if q.Has("mgyCascade") {
		q.Del("mgyCascade")
		uriModified = true
	}
	if stepRaw := strings.TrimSpace(q.Get("mgyStep")); stepRaw != "" {
		if n, convErr := strconv.Atoi(stepRaw); convErr == nil && n >= 0 {
			stepIdx = n
			hasStep = true
		}
		q.Del("mgyStep")
		uriModified = true
	} else if q.Has("mgyStep") {
		q.Del("mgyStep")
		uriModified = true
	}
	// Parse and strip synthetic #mgy=<cascadeID>:<stepIdx> or trailing ~mgy=<cascadeID>:<stepIdx> fragment.
	parseScopePayload := func(payload string) {
		if colon := strings.LastIndex(payload, ":"); colon > 0 {
			cidPart := strings.TrimSpace(payload[:colon])
			stepPart := strings.TrimSpace(payload[colon+1:])
			if unescaped, uErr := url.PathUnescape(cidPart); uErr == nil {
				cidPart = strings.TrimSpace(unescaped)
			}
			if cidPart != "" && uriCascadeID == "" {
				uriCascadeID = cidPart
			}
			if !hasStep {
				if n, convErr := strconv.Atoi(stepPart); convErr == nil && n >= 0 {
					stepIdx = n
					hasStep = true
				}
			}
		}
	}
	if frag := strings.TrimSpace(u.Fragment); frag != "" {
		if strings.HasPrefix(frag, "mgy=") {
			parseScopePayload(strings.TrimPrefix(frag, "mgy="))
			u.Fragment = ""
			uriModified = true
		} else if markerIdx := strings.LastIndex(frag, "~mgy="); markerIdx >= 0 {
			parseScopePayload(frag[markerIdx+len("~mgy="):])
			u.Fragment = frag[:markerIdx]
			uriModified = true
		}
	}
	if uriModified {
		u.RawQuery = q.Encode()
		u.ForceQuery = false
		cleanURI = u.String()
	}
	return explicitServer, hostServer, cleanURI, uriCascadeID, stepIdx, hasStep
}

// parseMcpAppURI extracts an optional serverName and cleaned ui:// URI.
func parseMcpAppURI(rawURI string) (serverName, cleanURI string) {
	explicitServer, hostServer, cleanURI, _, _ := splitMcpAppURI(rawURI)
	if explicitServer != "" {
		return explicitServer, cleanURI
	}
	return hostServer, cleanURI
}

// extractMcpAppResourceHTML normalizes HTML/text payloads returned by GetMcpAppResource.
func extractMcpAppResourceHTML(body []byte) (content, mimeType string) {
	var raw map[string]interface{}
	if err := json.Unmarshal(body, &raw); err != nil {
		return "", ""
	}
	pick := func(m map[string]interface{}) (string, string) {
		if m == nil {
			return "", ""
		}
		mt, _ := m["mimeType"].(string)
		for _, k := range []string{"html", "content", "text"} {
			if s, ok := m[k].(string); ok && s != "" {
				return s, mt
			}
		}
		return "", mt
	}
	if c, mt := pick(raw); c != "" {
		return c, mt
	}
	if res, ok := raw["resource"].(map[string]interface{}); ok {
		if c, mt := pick(res); c != "" {
			return c, mt
		}
	}
	if contents, ok := raw["contents"].([]interface{}); ok {
		for _, item := range contents {
			if m, ok := item.(map[string]interface{}); ok {
				if c, mt := pick(m); c != "" {
					return c, mt
				}
			}
		}
	}
	return "", ""
}

// resolveMcpAppServerCandidates inspects active MCP server states to resolve the true
// upstream serverName (e.g. plugin-namespaced "<plugin>_<server>") when a ui:// URI
// omits an explicit ?serverName= parameter and u.Host differs from the server name.
func (p *Proxy) resolveMcpAppServerCandidates(ctx context.Context, cleanURI, hostServer, skipServer string) []string {
	c, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	body, status, err := p.callUpstreamRPC(c, "GetMcpServerStates", map[string]interface{}{})
	if err != nil || status != http.StatusOK || len(body) == 0 {
		return nil
	}
	var up struct {
		States []struct {
			Spec struct {
				ServerName string `json:"serverName"`
				PluginName string `json:"pluginName"`
				Disabled   bool   `json:"disabled"`
			} `json:"spec"`
			Tools     []json.RawMessage `json:"tools"`
			Resources []json.RawMessage `json:"resources"`
		} `json:"states"`
	}
	if json.Unmarshal(body, &up) != nil {
		return nil
	}

	var exactMatches []string
	var nameMatches []string
	seen := map[string]bool{}
	if skip := strings.ToLower(strings.TrimSpace(skipServer)); skip != "" {
		seen[skip] = true
	}
	uriLower := strings.ToLower(strings.TrimSpace(cleanURI))
	hostLower := strings.ToLower(strings.TrimSpace(hostServer))
	hostNorm := strings.ReplaceAll(hostLower, "-", "_")

	for _, st := range up.States {
		srv := strings.TrimSpace(st.Spec.ServerName)
		if srv == "" || st.Spec.Disabled {
			continue
		}
		srvLower := strings.ToLower(srv)
		if seen[srvLower] {
			continue
		}

		matchedURI := false
		if uriLower != "" {
			for _, rawTool := range st.Tools {
				if strings.Contains(strings.ToLower(string(rawTool)), uriLower) {
					matchedURI = true
					break
				}
			}
			if !matchedURI {
				for _, rawRes := range st.Resources {
					if strings.Contains(strings.ToLower(string(rawRes)), uriLower) {
						matchedURI = true
						break
					}
				}
			}
		}
		if matchedURI {
			seen[srvLower] = true
			exactMatches = append(exactMatches, srv)
			continue
		}

		if hostLower != "" {
			pluginLower := strings.ToLower(strings.TrimSpace(st.Spec.PluginName))
			srvNorm := strings.ReplaceAll(srvLower, "-", "_")
			if pluginLower == hostLower ||
				strings.HasSuffix(srvLower, "_"+hostLower) ||
				strings.HasSuffix(srvLower, "-"+hostLower) ||
				strings.HasSuffix(srvNorm, "_"+hostNorm) ||
				strings.HasPrefix(srvNorm, hostNorm+"_") {
				seen[srvLower] = true
				nameMatches = append(nameMatches, srv)
			}
		}
	}

	out := append(exactMatches, nameMatches...)
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

func normalizeMcpAppErrorStatus(status int, errMsg string) int {
	lower := strings.ToLower(strings.TrimSpace(errMsg))
	if status == http.StatusInternalServerError || status == http.StatusBadGateway {
		if strings.Contains(lower, "not found") ||
			strings.Contains(lower, "not_found") ||
			strings.Contains(lower, "unknown resource") ||
			strings.Contains(lower, "no such") ||
			strings.Contains(lower, "does not exist") {
			return http.StatusNotFound
		}
	}
	if status < 400 {
		return http.StatusBadGateway
	}
	return status
}

// fetchMcpAppResourceHTML fetches an MCP App ui:// resource via GetMcpAppResource,
// stripping synthetic routing query params before calling upstream, auto-launching once
// if the server is unavailable, and falling back to MCP state discovery when serverName
// was only guessed from the ui:// host.
func (p *Proxy) fetchMcpAppResourceHTML(ctx context.Context, rawURI, serverName string) (content, mimeType string, rawBody []byte, status int, err error) {
	explicitServer, hostServer, cleanURI, _, _ := splitMcpAppURI(rawURI)
	callerServer := strings.TrimSpace(serverName)
	wasExplicit := callerServer != "" || explicitServer != ""
	effectiveServer := callerServer
	if effectiveServer == "" {
		effectiveServer = explicitServer
	}
	if effectiveServer == "" {
		if cached, ok := lookupMcpAppStepContext("", "", cleanURI, 0, false); ok && cached.ServerName != "" {
			effectiveServer = cached.ServerName
		} else {
			effectiveServer = hostServer
		}
	}

	fetchOnce := func(srv, targetURI string) ([]byte, int, error) {
		reqPayload := map[string]interface{}{
			"uri": targetURI,
		}
		if srv != "" {
			reqPayload["serverName"] = srv
		}
		return p.callUpstreamRPC(ctx, "GetMcpAppResource", reqPayload)
	}

	rawBody, status, err = fetchOnce(effectiveServer, cleanURI)
	if err != nil {
		return "", "", rawBody, status, err
	}
	if status == http.StatusServiceUnavailable && effectiveServer != "" {
		// Auto-launch MCP App once on first load when server instance isn't active yet.
		// Only send valid LaunchMcpAppRequest proto fields (never unknown "uri").
		launchPayload := map[string]interface{}{
			"serverName": effectiveServer,
		}
		if _, lStatus, lErr := p.callUpstreamRPC(ctx, "LaunchMcpApp", launchPayload); lErr == nil && lStatus == http.StatusOK {
			rawBody, status, err = fetchOnce(effectiveServer, cleanURI)
			if err != nil {
				return "", "", rawBody, status, err
			}
		}
	}
	if status != http.StatusOK && !wasExplicit {
		for _, candidate := range p.resolveMcpAppServerCandidates(ctx, cleanURI, hostServer, effectiveServer) {
			cBody, cStatus, cErr := fetchOnce(candidate, cleanURI)
			if cErr == nil && cStatus == http.StatusOK {
				rawBody, status, err = cBody, cStatus, nil
				effectiveServer = candidate
				break
			}
		}
	}
	if status != http.StatusOK {
		errMsg := extractConnectErrorMessage(rawBody, fmt.Sprintf("MCP App resource load failed (HTTP %d)", status))
		normStatus := normalizeMcpAppErrorStatus(status, errMsg)
		return "", "", rawBody, normStatus, fmt.Errorf("%s", errMsg)
	}
	content, mimeType = extractMcpAppResourceHTML(rawBody)
	if strings.TrimSpace(content) == "" {
		return "", mimeType, rawBody, http.StatusBadGateway, fmt.Errorf("MCP App resource returned empty HTML")
	}
	return content, mimeType, rawBody, status, nil
}

func mcpPayloadString(m map[string]interface{}, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func mcpPayloadArgumentsJSON(m map[string]interface{}) string {
	if raw := mcpPayloadString(m, "argumentsJson", "arguments_json"); raw != "" {
		return raw
	}
	if args, ok := m["arguments"]; ok && args != nil {
		if s, ok := args.(string); ok {
			if trimmed := strings.TrimSpace(s); trimmed != "" {
				return trimmed
			}
		} else if b, err := json.Marshal(args); err == nil && len(b) > 0 {
			return string(b)
		}
	}
	return "{}"
}

// HandleMcpApp bridges interactive <agent-embed> / MCP App lifecycle calls.
func (p *Proxy) HandleMcpApp(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/gateway/mcp/app/launch", "/gateway/mcp/app/call":
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
	case "/gateway/mcp/app/resource":
		if r.Method != http.MethodPost && r.Method != http.MethodGet {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
	default:
		http.NotFound(w, r)
		return
	}

	var payload map[string]interface{}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(io.LimitReader(r.Body, 512*1024)).Decode(&payload)
	}
	if payload == nil {
		payload = map[string]interface{}{}
		if r.Method == http.MethodGet {
			for k, vv := range r.URL.Query() {
				if len(vv) > 0 {
					payload[k] = vv[0]
				}
			}
		}
	}

	sn := mcpPayloadString(payload, "serverName", "server")
	rawURI := mcpPayloadString(payload, "uri", "appResourceUri", "appUri")
	var explicitServer, hostServer, cleanURI string
	if rawURI != "" {
		explicitServer, hostServer, cleanURI, _, _ = splitMcpAppURI(rawURI)
		// Only enforce mismatch when BOTH caller serverName and an EXPLICIT ?serverName= query param
		// disagree; a ui:// URI's host (e.g. ui://chart/main) is an app namespace and legitimately
		// differs from the MCP serverName (e.g. "analytics" or "<plugin>_<server>").
		if sn != "" && explicitServer != "" && !strings.EqualFold(sn, explicitServer) {
			writeRPCError(w, http.StatusForbidden, "MCP serverName namespace mismatch")
			return
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var rpcName string
	var rpcPayload map[string]interface{}
	switch r.URL.Path {
	case "/gateway/mcp/app/launch":
		rpcName = "LaunchMcpApp"
		effectiveServer := sn
		if effectiveServer == "" {
			effectiveServer = explicitServer
		}
		if effectiveServer == "" {
			effectiveServer = hostServer
		}
		rpcPayload = map[string]interface{}{}
		if effectiveServer != "" {
			rpcPayload["serverName"] = effectiveServer
		}
		if toolName := mcpPayloadString(payload, "toolName", "name"); toolName != "" {
			rpcPayload["toolName"] = toolName
		}
		if argsJSON := mcpPayloadArgumentsJSON(payload); argsJSON != "" {
			rpcPayload["argumentsJson"] = argsJSON
		}
		if cid := mcpPayloadString(payload, "cascadeId", "cascade_id"); cid != "" {
			rpcPayload["cascadeId"] = cid
		}
	case "/gateway/mcp/app/resource":
		effectiveServer := sn
		if effectiveServer == "" {
			effectiveServer = explicitServer
		}
		content, mimeType, body, status, err := p.fetchMcpAppResourceHTML(ctx, rawURI, effectiveServer)
		if err != nil {
			if len(body) == 0 {
				writeRPCError(w, status, err.Error())
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.WriteHeader(status)
			_, _ = w.Write(body)
			return
		}
		if status == http.StatusOK && content != "" {
			var merged map[string]interface{}
			if json.Unmarshal(body, &merged) == nil && merged != nil {
				if _, has := merged["content"]; !has {
					merged["content"] = content
				}
				if mimeType != "" {
					if _, has := merged["mimeType"]; !has {
						merged["mimeType"] = mimeType
					}
				}
				if out, mErr := json.Marshal(merged); mErr == nil {
					body = out
				}
			}
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	case "/gateway/mcp/app/call":
		rpcName = "CallMcpAppTool"
		effectiveServer := sn
		if effectiveServer == "" {
			effectiveServer = explicitServer
		}
		if effectiveServer == "" {
			effectiveServer = hostServer
		}
		rpcPayload = map[string]interface{}{
			"argumentsJson": mcpPayloadArgumentsJSON(payload),
		}
		if effectiveServer != "" {
			rpcPayload["serverName"] = effectiveServer
		}
		if toolName := mcpPayloadString(payload, "toolName", "name"); toolName != "" {
			rpcPayload["toolName"] = toolName
		}
		if cid := mcpPayloadString(payload, "cascadeId", "cascade_id"); cid != "" {
			rpcPayload["cascadeId"] = cid
		}
		if cleanURI != "" {
			rpcPayload["appResourceUri"] = cleanURI
		}
	default:
		http.NotFound(w, r)
		return
	}

	body, status, err := p.callUpstreamRPC(ctx, rpcName, rpcPayload)
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status == http.StatusOK && rpcName == "CallMcpAppTool" {
		var rawResp map[string]interface{}
		if json.Unmarshal(body, &rawResp) == nil && rawResp != nil {
			if resStr, ok := rawResp["callToolResultJson"].(string); ok && strings.TrimSpace(resStr) != "" {
				var parsed map[string]interface{}
				if json.Unmarshal([]byte(resStr), &parsed) == nil && parsed != nil {
					rawResp["toolResult"] = parsed
					for _, k := range []string{"content", "structuredContent", "isError", "_meta"} {
						if val, exists := parsed[k]; exists {
							if _, already := rawResp[k]; !already {
								rawResp[k] = val
							}
						}
					}
					if out, mErr := json.Marshal(rawResp); mErr == nil {
						body = out
					}
				}
			}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

// HandleSidecarUI reverse-proxies /gateway/sidecar-ui/<sidecarID>/* to the local sidecar web UI port.
// Supports standalone sidecars ("my-sidecar"), namespaced plugin sidecars ("<plugin>/<folder>"),
// and port-based canonical redirects ("_port/<port>/*") used by the Desktop Workbench iframe shim.
func (p *Proxy) HandleSidecarUI(w http.ResponseWriter, r *http.Request) {
	trimmed := strings.TrimPrefix(r.URL.Path, "/gateway/sidecar-ui/")
	if strings.TrimSpace(trimmed) == "" {
		http.Error(w, "Missing sidecar ID", http.StatusBadRequest)
		return
	}

	// Support /gateway/sidecar-ui/_port/<port>[/<rest>] by resolving strictly against running
	// Antigravity sidecar ports from GetSidecars (never arbitrary loopback ports) and issuing a
	// canonical 307 redirect to /gateway/sidecar-ui/<sidecarID>/<rest>.
	cleanTrimmed := strings.TrimLeft(trimmed, "/")
	if strings.HasPrefix(cleanTrimmed, "_port/") {
		portRest := strings.TrimPrefix(cleanTrimmed, "_port/")
		portStr := portRest
		restPath := ""
		if idx := strings.IndexByte(portRest, '/'); idx >= 0 {
			portStr = portRest[:idx]
			restPath = portRest[idx+1:]
		}
		targetPort, err := strconv.Atoi(portStr)
		if err != nil || targetPort < 1 || targetPort > 65535 {
			http.Error(w, "Invalid sidecar port", http.StatusBadRequest)
			return
		}
		if p.isProtectedLocalPortForRequest(targetPort, r) {
			http.Error(w, "Forbidden sidecar target port", http.StatusForbidden)
			return
		}
		matchedID := p.resolveSidecarIDByPort(r.Context(), targetPort)
		if matchedID == "" {
			http.Error(w, "Sidecar web UI not running or not found", http.StatusBadGateway)
			return
		}
		q := r.URL.Query()
		stripSidecarSensitiveQueryParams(q)
		redirURL := &url.URL{
			Path:     "/gateway/sidecar-ui/" + matchedID + "/" + restPath,
			RawQuery: q.Encode(),
		}
		http.Redirect(w, r, redirURL.RequestURI(), http.StatusTemporaryRedirect)
		return
	}

	targetBase, matchedID, rest, hasTrailingSlash := p.resolveSidecarUITarget(r.Context(), trimmed)
	if targetBase == nil || matchedID == "" {
		http.Error(w, "Sidecar web UI not running or not found", http.StatusBadGateway)
		return
	}
	targetPort := 0
	if ps := targetBase.Port(); ps != "" {
		targetPort, _ = strconv.Atoi(ps)
	} else if strings.EqualFold(targetBase.Scheme, "https") {
		targetPort = 443
	} else {
		targetPort = 80
	}
	if p.isProtectedLocalPortForRequest(targetPort, r) {
		http.Error(w, "Forbidden sidecar target port", http.StatusForbidden)
		return
	}

	// Ensure bare "/gateway/sidecar-ui/<matchedID>" (no trailing slash) redirects to "<matchedID>/"
	// on GET/HEAD so relative assets like <script src="app.js"> resolve inside the sidecar root.
	if rest == "" && !hasTrailingSlash && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		q := r.URL.Query()
		stripSidecarSensitiveQueryParams(q)
		redir := r.URL.Path + "/"
		if encoded := q.Encode(); encoded != "" {
			redir += "?" + encoded
		}
		http.Redirect(w, r, redir, http.StatusTemporaryRedirect)
		return
	}

	subPath := "/"
	if rest != "" {
		subPath = "/" + rest
	}

	// Separate trusted upstream query params (e.g. Antigravity's sidecar-proxy ?token=...) from
	// targetBase before constructing the reverse proxy so stripping client-supplied sensitive
	// gateway params never strips the upstream sidecar's own auth token.
	upstreamQuery := targetBase.Query()
	proxyTarget := *targetBase
	proxyTarget.RawQuery = ""
	basePrefix := "/gateway/sidecar-ui/" + matchedID

	rawMgyCascade := strings.TrimSpace(r.URL.Query().Get("mgy_cascade"))
	validMgyCascade := ""
	if rawMgyCascade != "" && cascadeIDRe.MatchString(rawMgyCascade) {
		validMgyCascade = rawMgyCascade
	}
	validMgyTheme := normalizeSidecarTheme(r.URL.Query().Get("mgy_theme"))

	rp := httputil.NewSingleHostReverseProxy(&proxyTarget)
	rp.Transport = sidecarLoopbackTransport
	rp.FlushInterval = -1
	origDirector := rp.Director
	rp.Director = func(req *http.Request) {
		clientQuery := req.URL.Query()
		stripSidecarGatewayOnlyQueryParams(clientQuery)
		for k, vals := range upstreamQuery {
			clientQuery.Del(k)
			for _, v := range vals {
				clientQuery.Add(k, v)
			}
		}

		origDirector(req)
		req.URL.Path = subPath
		req.URL.RawPath = ""
		req.URL.RawQuery = clientQuery.Encode()

		// Strip gateway auth, proxy auth, CSRF, and internal gateway headers before forwarding to sidecar.
		req.Header.Del("Authorization")
		req.Header.Del("Proxy-Authorization")
		req.Header.Del("X-Mgy-Hub-Token")
		req.Header.Del("X-Mgy-Hub-Forwarded")
		req.Header.Del("X-Mgy-E2EE-Device")
		req.Header.Del("X-Codeium-Csrf-Token")
		for k := range req.Header {
			lk := strings.ToLower(k)
			if strings.HasPrefix(lk, "x-mgy-") || strings.HasPrefix(lk, "x-antigravity-") {
				req.Header.Del(k)
			}
		}
		// Forward Antigravity's authoritative upstream sidecar token in X-Sidecar-Token so sidecars
		// expecting preload.js's secureFetch header keep working without exposing the token in
		// browser URLs or letting a client spoof/clobber it with a stale header.
		if upstreamTok := upstreamQuery.Get("token"); upstreamTok != "" {
			req.Header.Set("X-Sidecar-Token", upstreamTok)
		}
		// Strip gateway auth & upstream CSRF cookies before forwarding to local sidecar process.
		if cookies := req.Cookies(); len(cookies) > 0 {
			req.Header.Del("Cookie")
			for _, c := range cookies {
				lowerName := strings.ToLower(strings.TrimSpace(c.Name))
				if lowerName == "csrftoken" || lowerName == "csrf_token" ||
					strings.HasPrefix(lowerName, "agy_") || strings.HasPrefix(lowerName, "mgy_") {
					continue
				}
				req.AddCookie(c)
			}
		}
		// Rewrite browser Origin/Referer to the local sidecar origin (gateway AuthMiddleware has
		// already enforced same-origin CSRF checks) so loopback-strict sidecars accept remote requests.
		upstreamOrigin := proxyTarget.Scheme + "://" + proxyTarget.Host
		if req.Header.Get("Origin") != "" {
			req.Header.Set("Origin", upstreamOrigin)
		}
		if req.Header.Get("Referer") != "" {
			req.Header.Set("Referer", upstreamOrigin+subPath)
		}
		// Negotiate gzip/identity so HTML responses can be safely rewritten without encountering
		// unsupported encodings such as Brotli (br) or zstd, while keeping SSE streams uncompressed
		// so upstream compression middleware cannot buffer incremental event-stream chunks.
		if strings.Contains(strings.ToLower(req.Header.Get("Accept")), "text/event-stream") ||
			strings.EqualFold(strings.TrimSpace(req.Header.Get("Accept-Encoding")), "identity") {
			req.Header.Set("Accept-Encoding", "identity")
		} else if ae := req.Header.Get("Accept-Encoding"); ae != "" {
			if strings.Contains(strings.ToLower(ae), "gzip") {
				req.Header.Set("Accept-Encoding", "gzip")
			} else {
				req.Header.Del("Accept-Encoding")
			}
		}
		req.Host = proxyTarget.Host
	}
	rp.ModifyResponse = func(resp *http.Response) error {
		resp.Header.Del("Set-Cookie")
		resp.Header.Del("Service-Worker-Allowed")
		resp.Header.Del("Access-Control-Allow-Origin")
		resp.Header.Del("Access-Control-Allow-Credentials")
		resp.Header.Del("X-Antigravity-Cloud-URL")
		resp.Header.Del("X-Antigravity-Lan-URL")
		// Remove upstream X-Frame-Options so SecurityHeadersMiddleware's SAMEORIGIN wins.
		resp.Header.Del("X-Frame-Options")

		if loc := resp.Header.Get("Location"); strings.HasPrefix(loc, "/") &&
			!strings.HasPrefix(loc, "//") && !strings.HasPrefix(loc, "/gateway/sidecar-ui/") {
			resp.Header.Set("Location", basePrefix+loc)
		}

		var injectedShimHash string
		if (resp.Request == nil || resp.Request.Method != http.MethodHead) &&
			resp.StatusCode >= 200 && resp.StatusCode < 300 &&
			resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusResetContent &&
			strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
			var bridgeCtx *sidecarSDKBridgeContext
			if validMgyCascade != "" || validMgyTheme != "" {
				reqCtx := r.Context()
				if resp.Request != nil && resp.Request.Context() != nil {
					reqCtx = resp.Request.Context()
				}
				bridgeCtx = p.buildSidecarSDKBridgeContext(reqCtx, validMgyCascade, validMgyTheme)
			}
			injectedShimHash = rewriteSidecarHTMLResponseWithContext(resp, basePrefix, bridgeCtx)
		}

		// Preserve all non-framing upstream CSP restrictions (sandbox, script-src, connect-src, etc.)
		// while adapting only frame-ancestors to 'self' and allowing our exact injected shim hash
		// when the upstream policy restricts inline scripts.
		if upstreamCSPs := resp.Header.Values("Content-Security-Policy"); len(upstreamCSPs) > 0 {
			resp.Header.Del("Content-Security-Policy")
			for _, rawCSP := range upstreamCSPs {
				if adapted := adaptUpstreamSidecarCSP(rawCSP, injectedShimHash); adapted != "" {
					resp.Header.Add("Content-Security-Policy", adapted)
				}
			}
		}
		if reportCSPs := resp.Header.Values("Content-Security-Policy-Report-Only"); len(reportCSPs) > 0 {
			resp.Header.Del("Content-Security-Policy-Report-Only")
			for _, rawCSP := range reportCSPs {
				if adapted := adaptUpstreamSidecarCSP(rawCSP, injectedShimHash); adapted != "" {
					resp.Header.Add("Content-Security-Policy-Report-Only", adapted)
				}
			}
		}
		return nil
	}
	rp.ErrorHandler = func(rw http.ResponseWriter, _ *http.Request, _ error) {
		invalidateSidecarUICache()
		http.Error(rw, "Sidecar web UI unreachable", http.StatusBadGateway)
	}
	rp.ServeHTTP(w, r)
}

// adaptUpstreamSidecarCSP preserves all upstream CSP directives unrelated to framing (such as
// sandbox, script-src, script-src-elem, connect-src, object-src) while replacing frame-ancestors
// with 'self' so the page can be embedded inside the same-origin Multigravity workbench.
// Supports comma-separated multi-policy CSP headers. When shimHash is non-empty and a policy
// restricts inline scripts via script-src/script-src-elem/default-src (including when 'unsafe-inline'
// is shadowed by nonces/hashes/'strict-dynamic'), it appends only the exact SHA-256 hash of the
// injected runtime subpath shim rather than relaxing script execution policy.
func adaptUpstreamSidecarCSP(rawCSP, shimHash string) string {
	rawPolicies := strings.Split(rawCSP, ",")
	adaptedPolicies := make([]string, 0, len(rawPolicies))
	for _, rawPolicy := range rawPolicies {
		if adapted := adaptSingleSidecarCSPPolicy(rawPolicy, shimHash); adapted != "" {
			adaptedPolicies = append(adaptedPolicies, adapted)
		}
	}
	return strings.Join(adaptedPolicies, ", ")
}

func appendCSPShimHash(directiveName string, tokens []string, shimHash string) string {
	filtered := make([]string, 0, len(tokens)+1)
	for _, v := range tokens {
		if !strings.EqualFold(v, "'none'") {
			filtered = append(filtered, v)
		}
	}
	filtered = append(filtered, "'"+shimHash+"'")
	return directiveName + " " + strings.Join(filtered, " ")
}

func adaptSingleSidecarCSPPolicy(rawPolicy, shimHash string) string {
	parts := strings.Split(rawPolicy, ";")
	out := make([]string, 0, len(parts)+1)
	hasScriptSrc := false
	hasDefaultSrc := false
	for _, part := range parts {
		d := strings.TrimSpace(part)
		if d == "" {
			continue
		}
		fields := strings.Fields(d)
		if len(fields) == 0 {
			continue
		}
		name := strings.ToLower(fields[0])
		if name == "frame-ancestors" {
			out = append(out, "frame-ancestors 'self'")
			continue
		}
		if name == "script-src" || name == "script-src-elem" {
			if name == "script-src" {
				hasScriptSrc = true
			}
			if shimHash != "" && !cspDirectiveAllowsUnsafeInline(fields[1:]) {
				d = appendCSPShimHash(fields[0], fields[1:], shimHash)
			}
		} else if name == "default-src" {
			hasDefaultSrc = true
		}
		out = append(out, d)
	}
	if shimHash != "" && !hasScriptSrc && hasDefaultSrc {
		// Derive script-src from default-src plus the exact shim hash only when default-src blocks inline scripts.
		for _, part := range parts {
			fields := strings.Fields(strings.TrimSpace(part))
			if len(fields) > 0 && strings.ToLower(fields[0]) == "default-src" {
				if !cspDirectiveAllowsUnsafeInline(fields[1:]) {
					out = append(out, appendCSPShimHash("script-src", fields[1:], shimHash))
				}
				break
			}
		}
	}
	return strings.Join(out, "; ")
}

// cspDirectiveAllowsUnsafeInline reports whether a CSP script directive effectively allows
// unhashed inline <script> execution. Per CSP2/CSP3, 'unsafe-inline' is ignored whenever any
// nonce, hash, or 'strict-dynamic' source expression is present in the same directive.
func cspDirectiveAllowsUnsafeInline(tokens []string) bool {
	hasUnsafeInline := false
	for _, tok := range tokens {
		lt := strings.ToLower(tok)
		if lt == "'unsafe-inline'" {
			hasUnsafeInline = true
			continue
		}
		if lt == "'strict-dynamic'" ||
			strings.HasPrefix(lt, "'nonce-") ||
			strings.HasPrefix(lt, "'sha256-") ||
			strings.HasPrefix(lt, "'sha384-") ||
			strings.HasPrefix(lt, "'sha512-") {
			return false
		}
	}
	return hasUnsafeInline
}

type readCloserChain struct {
	io.Reader
	io.Closer
}

// rewriteSidecarHTMLResponse adapts root-absolute asset attributes and runtime fetch/XHR/EventSource/
// WebSocket calls inside proxied sidecar HTML so plugins expecting their own loopback origin work
// transparently when mounted under /gateway/sidecar-ui/<sidecarID>/.
// Returns the "sha256-..." CSP hash of the injected inline shim when rewriting occurred, or "".
func rewriteSidecarHTMLResponse(resp *http.Response, basePrefix string) string {
	return rewriteSidecarHTMLResponseWithContext(resp, basePrefix, nil)
}

func rewriteSidecarHTMLResponseWithContext(resp *http.Response, basePrefix string, bridgeCtx *sidecarSDKBridgeContext) string {
	if resp == nil || resp.Body == nil {
		return ""
	}
	enc := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding")))
	if enc != "" && enc != "identity" && enc != "gzip" {
		// Pass unsupported encodings (e.g. br, zstd, deflate) through completely untouched.
		return ""
	}

	const maxRewriteBytes = 4 << 20
	origBody := resp.Body
	raw, err := io.ReadAll(io.LimitReader(origBody, maxRewriteBytes+1))
	if err != nil {
		resp.Body = readCloserChain{
			Reader: io.MultiReader(bytes.NewReader(raw), origBody),
			Closer: origBody,
		}
		return ""
	}
	if len(raw) > maxRewriteBytes {
		// Preserve the entire unread stream without truncation when exceeding the rewrite cap.
		resp.Body = readCloserChain{
			Reader: io.MultiReader(bytes.NewReader(raw), origBody),
			Closer: origBody,
		}
		return ""
	}
	_ = origBody.Close()

	wasGzip := enc == "gzip"
	htmlBytes := raw
	if wasGzip {
		gr, gErr := gzip.NewReader(bytes.NewReader(raw))
		if gErr != nil {
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			return ""
		}
		unpacked, uErr := io.ReadAll(io.LimitReader(gr, maxRewriteBytes+1))
		_ = gr.Close()
		if uErr != nil || len(unpacked) > maxRewriteBytes {
			resp.Body = io.NopCloser(bytes.NewReader(raw))
			return ""
		}
		htmlBytes = unpacked
	}

	htmlStr := string(htmlBytes)
	escapedBasePrefix := html.EscapeString(basePrefix)
	htmlStr = reSidecarHTMLRootAttr.ReplaceAllStringFunc(htmlStr, func(m string) string {
		sub := reSidecarHTMLRootAttr.FindStringSubmatch(m)
		if len(sub) != 6 || sub[3] != sub[5] {
			return m
		}
		pathVal := sub[4]
		if strings.HasPrefix(pathVal, "//") || strings.HasPrefix(pathVal, "/gateway/sidecar-ui/") {
			return m
		}
		return sub[1] + sub[2] + sub[3] + escapedBasePrefix + pathVal + sub[5]
	})

	quotedPrefixBytes, err := json.Marshal(basePrefix)
	quotedPrefix := string(quotedPrefixBytes)
	if err != nil {
		quotedPrefix = strconv.Quote(basePrefix)
	}
	shimCode := `(function(){var P=` + quotedPrefix + `;function isAbsOrProtoRel(u){return /^(?:https?:)?\/\//i.test(u);}function isSamePath(u){return typeof u==="string"&&u.indexOf("/")===0&&u.indexOf("//")!==0;}function vBase(){var lp=location.pathname||"/";var vp="/";if(lp===P||lp.indexOf(P+"/")===0)vp=lp.slice(P.length)||"/";return "https://sidecar.invalid"+vp+(location.search||"");}function rw(u){if(typeof u!=="string")return u;if(isSamePath(u)){if(u.indexOf("/gateway/sidecar-ui/")===0)return u;try{var rp=new URL(u,"https://sidecar.invalid");return P+rp.pathname+rp.search+rp.hash;}catch(_){return P+u;}}try{var p=new URL(u,location.href);if(p.protocol!=="http:"&&p.protocol!=="https:")return u;if(p.origin===location.origin){if(!isAbsOrProtoRel(u.trim())){var vp=new URL(u,vBase());return P+vp.pathname+vp.search+vp.hash;}if(p.pathname.indexOf("/")===0&&p.pathname.indexOf("/gateway/sidecar-ui/")!==0)return P+p.pathname+p.search+p.hash;return p.pathname+p.search+p.hash;}}catch(_){}return u;}function rwWs(u){var s=String(u);try{var p=new URL(s,location.href);if(p.protocol==="http:")p.protocol="ws:";else if(p.protocol==="https:")p.protocol="wss:";if((p.protocol==="ws:"||p.protocol==="wss:")&&p.host===location.host){var path;if(!/^(?:(?:wss?|https?):)?\/\//i.test(s.trim())&&!isSamePath(s)){var vp=new URL(s,vBase());path=P+vp.pathname;}else if(p.pathname.indexOf("/gateway/sidecar-ui/")===0){path=p.pathname;}else{path=P+(p.pathname.indexOf("/")===0?p.pathname:"/"+p.pathname);}return {url:p.protocol+"//"+p.host+path+p.search+p.hash,sameHost:true};}return {url:p.href,sameHost:false};}catch(_){return {url:s,sameHost:false};}}function e2eeParent(){try{if(window.parent&&window.parent!==window&&window.parent.__MGY_E2EE__&&typeof window.parent.__MGY_E2EE__.isRelayOrigin==="function"&&window.parent.__MGY_E2EE__.isRelayOrigin())return window.parent;}catch(_){}return null;}function normHeaders(h){var o={},km={};function add(k,v){var ks=String(k),vs=String(v),lk=ks.toLowerCase();if(Object.prototype.hasOwnProperty.call(km,lk)){o[km[lk]]=o[km[lk]]+", "+vs;}else{km[lk]=ks;o[ks]=vs;}}if(!h)return o;if(Array.isArray(h)){for(var j=0;j<h.length;j++){if(h[j]&&h[j].length>=2)add(h[j][0],h[j][1]);}return o;}try{if(typeof Headers!=="undefined"&&h instanceof Headers){h.forEach(function(v,k){add(k,v);});return o;}}catch(_){}if(typeof h==="object"){for(var k in h){if(Object.prototype.hasOwnProperty.call(h,k))add(k,h[k]);}}return o;}function isEventStreamAccept(h){if(!h||typeof h!=="object")return false;for(var k in h){if(Object.prototype.hasOwnProperty.call(h,k)&&k.toLowerCase()==="accept"){if(String(h[k]||"").toLowerCase().indexOf("text/event-stream")>=0)return true;}}return false;}if(typeof window.fetch==="function"){var bf=window.fetch.bind(window);window.fetch=function(i,n){var isReq=!!(i&&typeof Request!=="undefined"&&i instanceof Request);var raw=typeof i==="string"?i:(isReq?i.url:(i&&typeof i.href==="string"?i.href:String(i)));var url=rw(raw);var ep=e2eeParent();if(ep&&typeof ep.fetch==="function"&&isSamePath(url)){var opts=Object.assign({},n||{});if(isReq){if(!opts.method&&i.method)opts.method=i.method;if(!opts.headers&&i.headers)opts.headers=normHeaders(i.headers);else if(opts.headers)opts.headers=normHeaders(opts.headers);if(opts.signal===undefined&&i.signal)opts.signal=i.signal;var effM=String(opts.method||"GET").toUpperCase();if(opts.body===undefined&&effM!=="GET"&&effM!=="HEAD"){return i.clone().arrayBuffer().then(function(buf){opts.body=new Uint8Array(buf);return ep.fetch(url,opts);});}}else if(opts.headers){opts.headers=normHeaders(opts.headers);}var effM2=String(opts.method||"GET").toUpperCase();if(effM2==="GET"&&url.indexOf("/gateway/sidecar-ui/")===0&&isEventStreamAccept(opts.headers)&&ep.__MGY_E2EE__&&typeof ep.__MGY_E2EE__.fetchSidecarStream==="function"){return ep.__MGY_E2EE__.fetchSidecarStream(url,opts,window);}return ep.fetch(url,opts);}if(typeof i==="string"){i=url;}else if(isReq&&url!==i.url){i=new Request(url,i);}else if(!isReq&&i&&typeof i.href==="string"&&url!==raw){i=url;}return bf(i,n);};}if(typeof XMLHttpRequest!=="undefined"){var XP=XMLHttpRequest.prototype,bo=XP.open,bs=XP.send,ba=XP.abort,bsh=XP.setRequestHeader,bgh=XP.getResponseHeader,bgah=XP.getAllResponseHeaders;var roProps=["readyState","status","statusText","responseURL","response","responseText"];XP.open=function(m,u,asyncFlag){for(var idx=0;idx<roProps.length;idx++){try{delete this[roProps[idx]];}catch(_){}}var a=Array.prototype.slice.call(arguments);var rawU=typeof u==="string"?u:(u&&typeof u.href==="string"?u.href:null);var nu=rawU!==null?rw(rawU):u;if(rawU!==null)a[1]=nu;this.__mgyXhr={method:String(m||"GET").toUpperCase(),url:String(nu||""),async:asyncFlag!==false,headers:{},headerKeys:{},respHeaders:null,ac:null,inFlight:false,aborted:false};return bo.apply(this,a);};XP.abort=function(){var meta=this.__mgyXhr;if(meta&&meta.inFlight){meta.aborted=true;meta.inFlight=false;if(meta.ac){try{meta.ac.abort();}catch(_){}meta.ac=null;}else{var xhr=this;try{Object.defineProperty(xhr,"readyState",{configurable:true,get:function(){return 4;}});}catch(_){}var fireA=function(evName){try{xhr.dispatchEvent(new Event(evName));}catch(_){var fn=xhr["on"+evName];if(typeof fn==="function"){try{fn.call(xhr,new Event(evName));}catch(_){}}}};fireA("readystatechange");fireA("abort");fireA("loadend");}return;}return ba.apply(this,arguments);};XP.setRequestHeader=function(k,v){if(this.__mgyXhr){var ks=String(k),vs=String(v),lk=ks.toLowerCase();if(Object.prototype.hasOwnProperty.call(this.__mgyXhr.headerKeys,lk)){var orig=this.__mgyXhr.headerKeys[lk];this.__mgyXhr.headers[orig]=this.__mgyXhr.headers[orig]+", "+vs;}else{this.__mgyXhr.headerKeys[lk]=ks;this.__mgyXhr.headers[ks]=vs;}}return bsh.apply(this,arguments);};XP.getResponseHeader=function(k){if(this.__mgyXhr&&this.__mgyXhr.respHeaders){var v=this.__mgyXhr.respHeaders.get(k);return v===null?null:v;}return bgh.apply(this,arguments);};XP.getAllResponseHeaders=function(){if(this.__mgyXhr&&this.__mgyXhr.respHeaders){var lines=[];this.__mgyXhr.respHeaders.forEach(function(v,k){lines.push(k+": "+v);});return lines.join("\r\n");}return bgah.apply(this,arguments);};XP.send=function(body){var meta=this.__mgyXhr,ep=e2eeParent();if(meta&&meta.async&&ep&&typeof ep.fetch==="function"&&isSamePath(meta.url)){var xhr=this;var setRo=function(p,v){try{Object.defineProperty(xhr,p,{configurable:true,get:function(){return v;}});}catch(_){}};var fire=function(evName){try{xhr.dispatchEvent(new Event(evName));}catch(_){var fn=xhr["on"+evName];if(typeof fn==="function"){try{fn.call(xhr,new Event(evName));}catch(_){}}}};var opts={method:meta.method,headers:meta.headers};meta.inFlight=true;if(typeof AbortController!=="undefined"){meta.ac=new AbortController();opts.signal=meta.ac.signal;}if(body!==undefined&&body!==null&&meta.method!=="GET"&&meta.method!=="HEAD")opts.body=body;ep.fetch(meta.url,opts).then(function(res){if(meta.aborted)return;meta.respHeaders=res.headers;setRo("status",res.status);setRo("statusText",res.statusText||"");setRo("responseURL",res.url||meta.url);var rt=xhr.responseType||"";var readP=rt==="arraybuffer"?res.arrayBuffer():(rt==="blob"?res.blob():res.text());return readP.then(function(data){if(meta.aborted)return;meta.inFlight=false;meta.ac=null;if(rt==="json"){var parsed=null;try{parsed=JSON.parse(data);}catch(_){}setRo("response",parsed);}else{setRo("response",data);}if(rt===""||rt==="text")setRo("responseText",String(data));setRo("readyState",4);fire("readystatechange");fire("load");fire("loadend");});}).catch(function(){meta.inFlight=false;meta.ac=null;setRo("readyState",4);fire("readystatechange");fire(meta.aborted?"abort":"error");fire("loadend");});return;}return bs.apply(this,arguments);};}if(typeof EventSource!=="undefined"){var BE=EventSource;var WE=function(u,o){var nu=rw(String(u));var ep=e2eeParent();if(ep&&isSamePath(nu)&&nu.indexOf("/gateway/sidecar-ui/")===0&&ep.__MGY_E2EE__&&typeof ep.__MGY_E2EE__.createSidecarEventSource==="function"){return ep.__MGY_E2EE__.createSidecarEventSource(nu,o,window);}return new BE(nu,o);};WE.prototype=BE.prototype;WE.CONNECTING=BE.CONNECTING!==undefined?BE.CONNECTING:0;WE.OPEN=BE.OPEN!==undefined?BE.OPEN:1;WE.CLOSED=BE.CLOSED!==undefined?BE.CLOSED:2;window.EventSource=WE;}if(typeof WebSocket!=="undefined"){var BW=WebSocket;var WW=function(u,pr){var r=rwWs(u);var ep=e2eeParent();var Ctor=(r.sameHost&&ep&&typeof ep.WebSocket==="function")?ep.WebSocket:BW;return pr!==undefined?new Ctor(r.url,pr):new Ctor(r.url);};WW.prototype=BW.prototype;WW.CONNECTING=BW.CONNECTING!==undefined?BW.CONNECTING:0;WW.OPEN=BW.OPEN!==undefined?BW.OPEN:1;WW.CLOSED=BW.CLOSED!==undefined?BW.CLOSED:3;WW.CLOSING=BW.CLOSING!==undefined?BW.CLOSING:2;window.WebSocket=WW;}})();`
	if bridgeJS := buildSidecarSDKBridgeJS(bridgeCtx); bridgeJS != "" {
		shimCode += bridgeJS
	}
	shim := `<script data-mgy-sidecar-base>` + shimCode + `</script>`
	sum := sha256.Sum256([]byte(shimCode))
	shimHash := "sha256-" + base64.StdEncoding.EncodeToString(sum[:])

	if loc := reSidecarHTMLHeadOpen.FindStringIndex(htmlStr); loc != nil {
		insertPos := loc[1]
		// Keep early <meta charset> / Content-Type meta tags within HTML5's first 1024-byte
		// prescan window while still injecting the runtime shim before any <script>/<link>/<style>.
		scanEnd := insertPos + 512
		if scanEnd > len(htmlStr) {
			scanEnd = len(htmlStr)
		}
		headPrefix := htmlStr[insertPos:scanEnd]
		if stopLoc := reSidecarHTMLHeadTagStop.FindStringIndex(headPrefix); stopLoc != nil {
			headPrefix = headPrefix[:stopLoc[0]]
		}
		if metaLoc := reSidecarHTMLMetaCharset.FindStringIndex(headPrefix); metaLoc != nil {
			insertPos += metaLoc[1]
		}
		htmlStr = htmlStr[:insertPos] + shim + htmlStr[insertPos:]
	} else {
		htmlStr = shim + htmlStr
	}

	out := []byte(htmlStr)
	if wasGzip {
		resp.Header.Del("Content-Encoding")
	}
	resp.Header.Del("Transfer-Encoding")
	resp.ContentLength = int64(len(out))
	resp.Header.Set("Content-Length", strconv.Itoa(len(out)))
	resp.Body = io.NopCloser(bytes.NewReader(out))
	return shimHash
}

func stripSidecarSensitiveQueryParams(q url.Values) bool {
	changed := false
	for k := range q {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "ticket", "token", "auth_token":
			q.Del(k)
			changed = true
		}
	}
	return changed
}

func stripSidecarGatewayOnlyQueryParams(q url.Values) bool {
	changed := stripSidecarSensitiveQueryParams(q)
	for k := range q {
		switch strings.ToLower(strings.TrimSpace(k)) {
		case "mgy_cascade", "mgy_theme":
			q.Del(k)
			changed = true
		}
	}
	return changed
}

func normalizeSidecarTheme(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "dark":
		return "dark"
	case "light":
		return "light"
	default:
		return ""
	}
}

func localDirToFileURI(dir string) string {
	clean := strings.TrimSpace(dir)
	if clean == "" {
		return ""
	}
	slashed := filepath.ToSlash(clean)
	// Windows drive letter: "C:\foo" or "C:/foo" -> "/C:/foo"
	if len(slashed) >= 2 && ((slashed[0] >= 'A' && slashed[0] <= 'Z') || (slashed[0] >= 'a' && slashed[0] <= 'z')) && slashed[1] == ':' {
		slashed = "/" + strings.ReplaceAll(slashed, `\`, "/")
	}
	if !strings.HasPrefix(slashed, "/") {
		return ""
	}
	u := &url.URL{Scheme: "file", Path: slashed}
	return u.String()
}

type sidecarSDKBridgeContext struct {
	CascadeID     string            `json:"cid,omitempty"`
	HasCascade    bool              `json:"hasCascade,omitempty"`
	WorkspaceURIs []string          `json:"uris"`
	Theme         string            `json:"theme,omitempty"`
	CSSVars       map[string]string `json:"cssVars,omitempty"`
}

func sidecarThemeCSSVariables(theme string) map[string]string {
	switch theme {
	case "dark":
		return map[string]string{
			"--background":         "#09090b",
			"--foreground":         "#fafafa",
			"--card":               "#111114",
			"--card-foreground":    "#fafafa",
			"--popover":            "#111114",
			"--popover-foreground": "#fafafa",
			"--muted":              "#18181b",
			"--muted-foreground":   "#a1a1aa",
			"--accent":             "#18181b",
			"--accent-foreground":  "#fafafa",
			"--border":             "#27272a",
			"--input":              "#27272a",
			"--ring":               "#6366f1",
			"color-scheme":         "dark",
		}
	case "light":
		return map[string]string{
			"--background":         "#ffffff",
			"--foreground":         "#09090b",
			"--card":               "#ffffff",
			"--card-foreground":    "#09090b",
			"--popover":            "#ffffff",
			"--popover-foreground": "#09090b",
			"--muted":              "#f4f4f5",
			"--muted-foreground":   "#71717a",
			"--accent":             "#f4f4f5",
			"--accent-foreground":  "#09090b",
			"--border":             "#e4e4e7",
			"--input":              "#e4e4e7",
			"--ring":               "#4f46e5",
			"color-scheme":         "light",
		}
	default:
		return nil
	}
}

func (p *Proxy) buildSidecarSDKBridgeContext(ctx context.Context, cascadeID, theme string) *sidecarSDKBridgeContext {
	if cascadeID == "" && theme == "" {
		return nil
	}
	bridge := &sidecarSDKBridgeContext{
		WorkspaceURIs: []string{},
	}
	if cascadeID != "" {
		bridge.CascadeID = cascadeID
		bridge.HasCascade = true
		dirs := p.resolveCascadeWorkspaceDirs(ctx, cascadeID)
		if len(dirs) > 0 {
			seen := make(map[string]struct{}, len(dirs))
			uris := make([]string, 0, len(dirs))
			for _, dir := range dirs {
				if uri := localDirToFileURI(dir); uri != "" {
					if _, dup := seen[uri]; dup {
						continue
					}
					seen[uri] = struct{}{}
					uris = append(uris, uri)
				}
			}
			bridge.WorkspaceURIs = uris
		}
	}
	if theme != "" {
		bridge.Theme = theme
		bridge.CSSVars = sidecarThemeCSSVariables(theme)
	}
	return bridge
}

func buildSidecarSDKBridgeJS(ctx *sidecarSDKBridgeContext) string {
	if ctx == nil || (!ctx.HasCascade && ctx.Theme == "") {
		return ""
	}
	payload := *ctx
	if payload.WorkspaceURIs == nil {
		payload.WorkspaceURIs = []string{}
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	safeJSON := strings.ReplaceAll(strings.ReplaceAll(string(rawJSON), "\u2028", `\u2028`), "\u2029", `\u2029`)
	return `(function(){var C=` + safeJSON + `;var isFramed=false;try{isFramed=!!(window.parent&&window.parent!==window);}catch(_){return;}if(isFramed){try{var fe=window.frameElement;var pp=String((window.parent.location&&window.parent.location.pathname)||"");if(!fe||fe.id!=="sidecar-web-frame"||/^\/desktop(?:\/|$)/i.test(pp))return;}catch(_){return;}}if(C.cid){try{window.__ANTIGRAVITY_SIDECAR_CONFIG__=Object.assign({conversationId:C.cid,remoteHost:true},window.__ANTIGRAVITY_SIDECAR_CONFIG__||{});}catch(_){}}function applyVars(){if(C.cssVars&&typeof document!=="undefined"&&document.documentElement&&document.documentElement.style){try{var st=document.documentElement.style,ks=Object.keys(C.cssVars);for(var i=0;i<ks.length;i++){st.setProperty(ks[i],C.cssVars[ks[i]]);}}catch(_){}}}applyVars();var latestUris=Array.isArray(C.uris)?C.uris.slice():[];if(C.hasCascade&&!isFramed&&typeof window.addEventListener==="function"){window.addEventListener("message",function(ev){try{if(typeof location!=="undefined"&&location&&location.origin&&location.origin!=="null"&&(!ev||ev.origin!==location.origin))return;var d=ev&&ev.data;if(d&&d.type==="workspace-change"&&d.payload&&Array.isArray(d.payload.workspaceUris)){latestUris=d.payload.workspaceUris.slice();}}catch(_){}});}var patchedApi=null;function wrapSidecar(api){if(!C.hasCascade||isFramed||!api||(typeof api!=="object"&&typeof api!=="function"))return api;if(patchedApi===api)return api;try{if(window.parent===window&&typeof api.getWorkspaceUris==="function"){var wrapped=function(){return Promise.resolve(latestUris.slice());};try{api.getWorkspaceUris=wrapped;}catch(_){try{Object.defineProperty(api,"getWorkspaceUris",{configurable:true,writable:true,value:wrapped});}catch(_2){}}if(api.getWorkspaceUris===wrapped){patchedApi=api;}}}catch(_){}return api;}if(C.hasCascade&&!isFramed){try{var curSidecar=window.sidecar;if(curSidecar)wrapSidecar(curSidecar);var scDesc=Object.getOwnPropertyDescriptor(window,"sidecar");if(!scDesc||scDesc.configurable!==false){var storedSidecar=curSidecar;Object.defineProperty(window,"sidecar",{configurable:true,enumerable:true,get:function(){return wrapSidecar(storedSidecar);},set:function(v){storedSidecar=wrapSidecar(v);}});}}catch(_){}}function patchApi(){if(!C.hasCascade||isFramed)return;try{wrapSidecar(window.sidecar);}catch(_){}}function deliver(){applyVars();patchApi();var targetOrigin=(typeof location!=="undefined"&&location&&location.origin&&location.origin!=="null")?location.origin:"*";if(C.theme&&typeof window.postMessage==="function"){try{window.postMessage({type:"theme-change",payload:{theme:C.theme,cssVariables:C.cssVars||{}}},targetOrigin);}catch(_){}}if(C.hasCascade&&typeof window.postMessage==="function"){try{window.postMessage({type:"workspace-change",payload:{workspaceUris:latestUris.slice()}},targetOrigin);}catch(_){}}}if(typeof document!=="undefined"&&document.readyState==="loading"&&typeof document.addEventListener==="function"){document.addEventListener("DOMContentLoaded",deliver,{once:true});}else{setTimeout(deliver,0);}if(typeof window.addEventListener==="function"){window.addEventListener("pageshow",function(ev){if(ev&&ev.persisted)deliver();});}})();`
}

func (p *Proxy) listSidecarTargets(ctx context.Context, forceRefresh bool) ([]cachedSidecarTarget, bool) {
	port, _ := p.ActiveUpstream()
	if port <= 0 {
		return nil, false
	}

	const sidecarCacheTTL = 3 * time.Second
	now := time.Now()

	if !forceRefresh {
		sidecarUICacheMu.RLock()
		if sidecarUICachePort == port && len(sidecarUICacheList) > 0 && now.Sub(sidecarUICacheAt) < sidecarCacheTTL {
			targets := sidecarUICacheList
			sidecarUICacheMu.RUnlock()
			return targets, true
		}
		sidecarUICacheMu.RUnlock()
	}

	c, cancel := context.WithTimeout(ctx, 2*time.Second)
	body, status, err := p.callUpstreamRPC(c, "GetSidecars", map[string]interface{}{})
	cancel()
	if err != nil || status != http.StatusOK {
		return nil, false
	}

	var up struct {
		Sidecars []struct {
			SidecarID string `json:"sidecarId"`
			ID        string `json:"id"`
			WebPort   int    `json:"webPort"`
			WebUIPort int    `json:"webUiPort"`
			BaseURL   string `json:"baseUrl"`
			WebUIURL  string `json:"webUiUrl"`
		} `json:"sidecars"`
	}
	if json.Unmarshal(body, &up) != nil {
		return nil, false
	}

	fetched := make([]cachedSidecarTarget, 0, len(up.Sidecars))
	for _, sc := range up.Sidecars {
		id := strings.TrimSpace(firstNonEmpty(sc.SidecarID, sc.ID))
		if id == "" {
			continue
		}
		var candidateURL *url.URL
		var ports []int
		addPort := func(pt int) {
			if pt < 1 || pt > 65535 {
				return
			}
			for _, existing := range ports {
				if existing == pt {
					return
				}
			}
			ports = append(ports, pt)
		}
		if rawURL := strings.TrimSpace(firstNonEmpty(sc.BaseURL, sc.WebUIURL)); rawURL != "" {
			if u, pErr := url.Parse(rawURL); pErr == nil &&
				(strings.EqualFold(u.Scheme, "http") || strings.EqualFold(u.Scheme, "https")) &&
				isLoopbackHost(u.Hostname()) {
				candidateURL = u
				if uPort, convErr := strconv.Atoi(u.Port()); convErr == nil {
					addPort(uPort)
				}
			}
		}
		webPort := sc.WebPort
		if webPort <= 0 {
			webPort = sc.WebUIPort
		}
		if webPort > 0 {
			addPort(webPort)
			if candidateURL == nil {
				if u, pErr := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", webPort)); pErr == nil {
					candidateURL = u
				}
			}
		}
		if candidateURL != nil {
			fetched = append(fetched, cachedSidecarTarget{id: id, url: candidateURL, ports: ports})
		}
	}

	sidecarUICacheMu.Lock()
	sidecarUICachePort = port
	sidecarUICacheAt = time.Now()
	sidecarUICacheList = fetched
	sidecarUICacheMu.Unlock()
	return fetched, false
}

func matchSidecarIDByPort(targets []cachedSidecarTarget, targetPort int) string {
	for _, sc := range targets {
		for _, pt := range sc.ports {
			if pt == targetPort {
				return sc.id
			}
		}
	}
	return ""
}

func (p *Proxy) resolveSidecarIDByPort(ctx context.Context, targetPort int) string {
	targets, fromCache := p.listSidecarTargets(ctx, false)
	if id := matchSidecarIDByPort(targets, targetPort); id != "" {
		return id
	}
	if fromCache {
		targets, _ = p.listSidecarTargets(ctx, true)
		return matchSidecarIDByPort(targets, targetPort)
	}
	return ""
}

func matchSidecarUITarget(targets []cachedSidecarTarget, trimmedPath string) (target *url.URL, matchedID string, rest string, hasTrailingSlash bool) {
	cleanTrimmed := strings.TrimLeft(trimmedPath, "/")
	for _, sc := range targets {
		id := sc.id
		var candidateRest string
		var candidateTrailing bool
		if cleanTrimmed == id {
			candidateRest = ""
			candidateTrailing = false
		} else if strings.HasPrefix(cleanTrimmed, id+"/") {
			candidateRest = strings.TrimPrefix(cleanTrimmed, id+"/")
			candidateTrailing = true
		} else {
			continue
		}

		// Prefer the longest matching sidecar ID (e.g. "plugin/panel" over "plugin").
		if len(id) <= len(matchedID) {
			continue
		}
		cloned := *sc.url
		target = &cloned
		matchedID = id
		rest = candidateRest
		hasTrailingSlash = candidateTrailing
	}
	return target, matchedID, rest, hasTrailingSlash
}

func (p *Proxy) resolveSidecarUITarget(ctx context.Context, trimmedPath string) (target *url.URL, matchedID string, rest string, hasTrailingSlash bool) {
	targets, fromCache := p.listSidecarTargets(ctx, false)
	target, matchedID, rest, hasTrailingSlash = matchSidecarUITarget(targets, trimmedPath)
	if target != nil || !fromCache {
		return target, matchedID, rest, hasTrailingSlash
	}
	targets, _ = p.listSidecarTargets(ctx, true)
	return matchSidecarUITarget(targets, trimmedPath)
}

func isLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimRight(strings.TrimSpace(host), "."))
	if h == "127.0.0.1" || h == "localhost" || h == "::1" {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	return false
}

// HandleAutomationCreateDelete creates or removes scheduled sidecar definitions on disk + upstream ManageSidecar.
func (p *Proxy) HandleAutomationCreateDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		writeRPCError(w, http.StatusInternalServerError, "cannot determine user home")
		return
	}
	configDir := filepath.Join(home, ".gemini", "config")
	sidecarsDir := filepath.Join(configDir, "sidecars")

	uiLang := resolveRequestUILang(r)
	switch r.URL.Path {
	case "/gateway/automations/create":
		var req struct {
			ID                string `json:"id"`
			Name              string `json:"name"`
			Description       string `json:"description"`
			Cron              string `json:"cron"`
			Schedule          string `json:"schedule"`
			Model             string `json:"model"`
			ProjectID         string `json:"projectId"`
			Prompt            string `json:"prompt"`
			Enabled           *bool  `json:"enabled"`
			ReuseConversation *bool  `json:"reuseConversation"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		cronExpr := strings.TrimSpace(firstNonEmpty(req.Cron, req.Schedule))
		if cronExpr == "" || strings.TrimSpace(req.Prompt) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(
				uiLang,
				"请填写 Cron 表达式和执行提示词",
				"請填寫 Cron 運算式與執行提示詞",
				"Cron expression and prompt are required",
				"Cron 式と実行プロンプトを入力してください",
				"Cron ifadesi ve istem gereklidir",
				"Vui lòng nhập biểu thức Cron và lời nhắc thực thi",
				"Cron 표현식과 실행 프롬프트를 입력해 주세요",
				"A expressão Cron e o prompt são obrigatórios",
				"Требуются Cron-выражение и промпт",
				"Se requieren la expresión Cron y el prompt",
				"Cron-Ausdruck und Prompt sind erforderlich",
				"Une expression Cron et un prompt sont requis",
				"Ekspresi Cron dan prompt wajib diisi",
				"จำเป็นต้องกรอกนิพจน์ Cron และพรอมต์คำสั่ง",
				"L'espressione Cron e il prompt sono obbligatori",
				"Wyrażenie Cron oraz prompt są wymagane",
				"تعبير Cron والموجّه مطلوبان", "Потрібні вираз Cron та промпт", "נדרשים ביטוי Cron ופרומפט", "Ungkapan Cron dan prom diperlukan",
			))
			return
		}
		if err := validateAutomationCronExpr(cronExpr); err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		sid := sanitizeFileSlug(firstNonEmpty(req.ID, req.Name))
		if sid == "" {
			sid = fmt.Sprintf("schedule-%d", time.Now().Unix()%100000)
		}
		if !strings.Contains(sid, "schedule") {
			sid = "schedule-" + sid
		}
		enabled := true
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		var modelPtr *string
		if strings.TrimSpace(req.Model) != "" {
			m := strings.TrimSpace(req.Model)
			modelPtr = &m
		}
		projectID := strings.TrimSpace(req.ProjectID)
		args := buildScheduleArgsWithReuse(nil, cronExpr, modelPtr, req.Prompt, req.ReuseConversation)
		displayName := firstNonEmpty(req.Name, sid)

		createdUpstream := false
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			upCfg := map[string]interface{}{
				"builtin":       "schedule",
				"restartPolicy": "always",
				"args":          args,
				"displayName":   displayName,
				"description":   strings.TrimSpace(req.Description),
			}
			createReq := map[string]interface{}{
				"sidecarId": sid,
				"action":    "SIDECAR_ACTION_CREATE",
				"config":    upCfg,
			}
			if projectID != "" {
				createReq["projectId"] = projectID
			}
			_, status, err := p.callUpstreamRPC(ctx, "ManageSidecar", createReq)
			if err == nil && status == http.StatusOK {
				createdUpstream = true
				if enabled {
					_, _, _ = p.callUpstreamRPC(ctx, "ManageSidecar", map[string]interface{}{
						"sidecarId": sid,
						"action":    "SIDECAR_ACTION_ENABLE",
					})
				}
			}
			cancel()
		}

		if !createdUpstream {
			targetDir := filepath.Join(sidecarsDir, sid)
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				writeRPCError(w, http.StatusInternalServerError, err.Error())
				return
			}
			sidecarCfg := map[string]interface{}{
				"builtin":        "schedule",
				"restart_policy": "always",
				"args":           args,
				"display_name":   displayName,
				"description":    strings.TrimSpace(req.Description),
			}
			raw, _ := json.MarshalIndent(sidecarCfg, "", "  ")
			if err := writeFileAtomic(filepath.Join(targetDir, "sidecar.json"), append(raw, '\n'), 0o644); err != nil {
				writeRPCError(w, http.StatusInternalServerError, err.Error())
				return
			}
			_ = updateLocalSidecarEnabled(sid, enabled)
			if projectID != "" {
				_ = updateLocalSidecarProject(sid, projectID)
			}
		}

		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":        true,
			"sidecarId": sid,
		})
	case "/gateway/automations/delete":
		var req struct {
			SidecarID string `json:"sidecarId"`
			Name      string `json:"name"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		reqID := strings.TrimSpace(firstNonEmpty(req.SidecarID, req.Name))
		if reqID == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 sidecarId", "缺少 sidecarId", "Missing sidecarId", "sidecarId が指定されていません", "sidecarId eksik", "Thiếu sidecarId", "sidecarId가 누락되었습니다", "sidecarId ausente", "Отсутствует sidecarId", "Falta sidecarId", "sidecarId fehlt", "sidecarId manquant", "sidecarId tidak ada", "ขาด sidecarId", "sidecarId mancante", "Brak parametru sidecarId", "معرّف sidecarId مفقود", "Відсутній параметр sidecarId", "חסר פרמטר sidecarId", "sidecarId tiada"))
			return
		}
		if !isSafeSidecarID(reqID) {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "非法的 sidecarId", "無效的 sidecarId", "Invalid sidecarId", "不正な sidecarId です", "Geçersiz sidecarId", "sidecarId không hợp lệ", "유효하지 않은 sidecarId입니다", "sidecarId inválido", "Недопустимый sidecarId", "sidecarId no válido", "Ungültige sidecarId", "sidecarId invalide", "sidecarId tidak valid", "sidecarId ไม่ถูกต้อง", "sidecarId non valido", "Nieprawidłowy sidecarId", "قيمة sidecarId غير صالحة", "Неприпустимий sidecarId", "ערך sidecarId לא תקין", "sidecarId tidak sah"))
			return
		}

		deletedUpstream := false
		if port, _ := p.ActiveUpstream(); port > 0 {
			ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
			_, status, err := p.callUpstreamRPC(ctx, "ManageSidecar", map[string]interface{}{
				"sidecarId": reqID,
				"action":    "SIDECAR_ACTION_DELETE",
			})
			cancel()
			if err == nil && status == http.StatusOK {
				deletedUpstream = true
			}
		}
		if !deletedUpstream {
			_ = os.RemoveAll(filepath.Join(sidecarsDir, reqID))
			_ = removeLocalSidecarFromConfig(reqID)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true, "sidecarId": reqID})
	default:
		http.NotFound(w, r)
	}
}

func removeLocalSidecarFromConfig(sidecarID string) error {
	err := mutateLocalGeminiConfig(false, func(doc map[string]interface{}) (bool, error) {
		scMap, ok := doc["sidecars"].(map[string]interface{})
		if !ok {
			return false, nil
		}
		if _, exists := scMap[sidecarID]; !exists {
			return false, nil
		}
		delete(scMap, sidecarID)
		doc["sidecars"] = scMap
		return true, nil
	})
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

// HandleGitExtra handles branch listing, checkout/create branch, and discarding file changes.
func (p *Proxy) HandleGitExtra(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	var req struct {
		CascadeID string   `json:"cascadeId"`
		RepoPath  string   `json:"repoPath"`
		Branch    string   `json:"branch"`
		Create    bool     `json:"create"`
		Paths     []string `json:"paths"`
		Path      string   `json:"path"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 256*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	repoRoot := strings.TrimSpace(req.RepoPath)
	if repoRoot == "" && req.CascadeID != "" {
		port, token := p.ActiveUpstream()
		if resolved, err := p.resolveCascadeRepo(ctx, req.CascadeID, port, token); err == nil {
			repoRoot = resolved
		}
	}
	if repoRoot == "" {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无法解析当前会话的 Git 仓库路径", "無法解析目前對話的 Git 存放庫路徑", "Unable to resolve Git repository path for this conversation", "この会話の Git リポジトリパスを解決できません", "Bu sohbet için Git deposu yolu çözümlenemedi", "Không thể xác định đường dẫn kho Git của cuộc trò chuyện này", "이 대화의 Git 저장소 경로를 확인할 수 없습니다", "Não foi possível resolver o caminho do repositório Git desta conversa", "Не удалось определить путь к Git-репозиторию для этого чата", "No se pudo resolver la ruta del repositorio Git para esta conversación", "Der Git-Repository-Pfad für diese Unterhaltung konnte nicht ermittelt werden", "Impossible de déterminer le chemin du dépôt Git pour cette conversation", "Tidak dapat menentukan jalur repositori Git untuk percakapan ini", "ไม่สามารถระบุเส้นทางที่เก็บ Git สำหรับการสนทนานี้ได้", "Impossibile risolvere il percorso del repository Git per questa conversazione", "Nie można ustalić ścieżki repozytorium Git dla tej rozmowy", "تعذّر تحديد مسار مستودع Git لهذه المحادثة", "Не вдалося визначити шлях до репозиторію Git для цієї розмови", "לא ניתן לאתר את נתיב מאגר ה-Git עבור שיחה זו", "Tidak dapat menentukan laluan repositori Git untuk perbualan ini"))
		return
	}
	validRepoRoot, wsErr := validateWorkspaceDir(repoRoot, true)
	if wsErr != nil {
		writeRPCError(w, http.StatusForbidden, wsErr.Error())
		return
	}
	if topLevel, gErr := gitRepoRoot(ctx, validRepoRoot); gErr == nil && topLevel != "" {
		if validTop, tErr := validateWorkspaceDir(topLevel, true); tErr == nil {
			repoRoot = validTop
		} else {
			writeRPCError(w, http.StatusForbidden, tErr.Error())
			return
		}
	} else {
		repoRoot = validRepoRoot
	}

	switch r.URL.Path {
	case "/gateway/git/branches":
		branches, current, err := gitListBranches(ctx, repoRoot)
		if err != nil {
			writeRPCError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"current":  current,
			"branches": branches,
		})
	case "/gateway/git/checkout":
		branch := strings.TrimSpace(req.Branch)
		if branch == "" || !validBranchNameRe.MatchString(branch) || strings.HasPrefix(branch, "-") {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "分支名不合法", "分支名稱無效", "Invalid branch name", "ブランチ名が無効です", "Geçersiz branch adı", "Tên nhánh không hợp lệ", "유효하지 않은 브랜치 이름입니다", "Nome de branch inválido", "Некорректное имя ветки", "Nombre de rama no válido", "Ungültiger Branch-Name", "Nom de branche invalide", "Nama branch tidak valid", "ชื่อ Branch ไม่ถูกต้อง", "Nome Branch non valido", "Nieprawidłowa nazwa Branch", "اسم Branch غير صالح", "Неприпустима назва гілки", "שם ענף לא תקין", "Nama cabang tidak sah"))
			return
		}
		var args []string
		if req.Create {
			args = []string{"-C", repoRoot, "checkout", "-b", branch}
		} else {
			// Use `git switch -- <branch>` so switching branches can never clobber a tracked file
			// whose filename matches validBranchNameRe (e.g. "README.md" or "Makefile").
			args = []string{"-C", repoRoot, "switch", "--", branch}
		}
		cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", args...))
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
		outBuf := &limitedBuffer{max: gitMaxOutput}
		cmd.Stdout = outBuf
		cmd.Stderr = outBuf
		if err := cmd.Run(); err != nil {
			writeRPCError(w, http.StatusBadRequest, firstNonEmpty(strings.TrimSpace(outBuf.buf.String()), err.Error()))
			return
		}
		invalidateGitStatusCache(repoRoot)
		branches, current, _ := gitListBranches(ctx, repoRoot)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"current":  current,
			"branches": branches,
		})
	case "/gateway/git/discard":
		targets := req.Paths
		if req.Path != "" {
			targets = append(targets, req.Path)
		}
		if len(targets) == 0 {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "请指定要丢弃改动的文件路径", "請指定要捨棄變更的檔案路徑", "Please specify file path(s) to discard", "変更を破棄するファイルパスを指定してください", "Lütfen geri alınacak dosya yollarını belirtin", "Vui lòng chỉ định đường dẫn tệp cần hủy thay đổi", "변경 사항을 취소할 파일 경로를 지정하세요", "Informe o(s) caminho(s) de arquivo para descartar", "Укажите путь(и) файлов для отмены изменений", "Especifica la(s) ruta(s) de archivo para descartar cambios", "Bitte gib die Dateipfade an, deren Änderungen verworfen werden sollen", "Veuillez spécifier le ou les chemins de fichiers à annuler", "Harap tentukan jalur file yang perubahannya ingin dibatalkan", "กรุณาระบุเส้นทางไฟล์ที่ต้องการยกเลิกการเปลี่ยนแปลง", "Specifica i percorsi dei file da scartare", "Podaj ścieżki plików, których zmiany chcesz odrzucić", "يرجى تحديد مسار الملف أو الملفات المطلوب تجاهلها", "Вкажіть шлях(и) до файлів для скасування змін", "יש לציין נתיבי קבצים לביטול שינויים", "Sila nyatakan laluan fail untuk dibuang perubahan"))
			return
		}
		// Best-effort upstream DiscardFileChanges alongside safe local git restore/clean.
		uris := make([]string, 0, len(targets))
		for _, pth := range targets {
			if abs := resolveRepoSubpath(repoRoot, pth); abs != "" {
				uris = append(uris, filePathToURI(abs))
			}
		}
		if len(uris) > 0 {
			_, _, _ = p.callUpstreamRPC(ctx, "DiscardFileChanges", map[string]interface{}{
				"workspaceUri": filePathToURI(repoRoot),
				"uris":         uris,
			})
		}
		if err := gitDiscardPaths(ctx, repoRoot, targets); err != nil {
			writeRPCError(w, http.StatusBadRequest, err.Error())
			return
		}
		invalidateGitStatusCache(repoRoot)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})
	default:
		http.NotFound(w, r)
	}
}

func gitListBranches(ctx context.Context, repoRoot string) ([]string, string, error) {
	cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", "-C", repoRoot, "branch", "--format=%(HEAD)|%(refname:short)"))
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	outBuf := &limitedBuffer{max: 1 << 20}
	cmd.Stdout = outBuf
	if err := cmd.Run(); err != nil {
		return nil, "", err
	}
	out := outBuf.buf.Bytes()
	var branches []string
	var current string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		parts := strings.SplitN(line, "|", 2)
		if len(parts) != 2 {
			continue
		}
		name := strings.TrimSpace(parts[1])
		if name == "" {
			continue
		}
		if strings.TrimSpace(parts[0]) == "*" {
			current = name
		}
		branches = append(branches, name)
	}
	return branches, current, nil
}

func resolveRepoSubpath(repoRoot, rel string) string {
	if strings.TrimSpace(rel) == "" || strings.ContainsRune(rel, 0) {
		return ""
	}
	cleanRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return ""
	}
	realRoot, ok := evalSymlinksExistingPrefixChecked(cleanRoot)
	if !ok {
		return ""
	}
	cand := rel
	if !filepath.IsAbs(cand) {
		cand = filepath.Join(realRoot, filepath.FromSlash(cand))
	}
	abs, err := filepath.Abs(filepath.Clean(cand))
	if err != nil {
		return ""
	}
	r, err := filepath.Rel(realRoot, abs)
	if err != nil || r == "." || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return ""
	}
	// Ensure no parent component escapes realRoot via symbolic links (including dangling symlinks).
	parentReal, parentOK := evalSymlinksExistingPrefixChecked(filepath.Dir(abs))
	if !parentOK || (parentReal != realRoot && !strings.HasPrefix(parentReal, realRoot+string(filepath.Separator))) {
		return ""
	}
	if fi, lerr := os.Lstat(abs); lerr == nil && fi.Mode()&os.ModeSymlink == 0 {
		targetReal, targetOK := evalSymlinksExistingPrefixChecked(abs)
		if !targetOK || (targetReal != realRoot && !strings.HasPrefix(targetReal, realRoot+string(filepath.Separator))) {
			return ""
		}
	}
	return abs
}

func removeUntrackedWithinRepo(realRoot, abs string) error {
	fi, err := os.Lstat(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	// If the untracked entry itself is a symlink, unlink only the symlink without traversing it.
	if fi.Mode()&os.ModeSymlink != 0 {
		return os.Remove(abs)
	}
	if !fi.IsDir() {
		return os.Remove(abs)
	}
	realDir, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return err
	}
	if realDir == realRoot || !strings.HasPrefix(realDir, realRoot+string(filepath.Separator)) {
		return fmt.Errorf("拒绝删除越界目录: %s", abs)
	}
	return os.RemoveAll(realDir)
}

type gitPorcelainEntry struct {
	x        byte
	y        byte
	origPath string
}

func parseGitDiscardPorcelain(stOut []byte) map[string]gitPorcelainEntry {
	entries := make(map[string]gitPorcelainEntry)
	parts := strings.Split(string(stOut), "\x00")
	for i := 0; i < len(parts); i++ {
		rec := parts[i]
		if len(rec) < 4 {
			continue
		}
		x, y := rec[0], rec[1]
		p := filepath.ToSlash(rec[3:])
		var orig string
		if x == 'R' || x == 'C' || y == 'R' || y == 'C' {
			if i+1 < len(parts) {
				orig = filepath.ToSlash(parts[i+1])
				i++
			}
		}
		if x == '!' {
			continue
		}
		entries[p] = gitPorcelainEntry{x: x, y: y, origPath: orig}
	}
	return entries
}

func gitPathsExistInHead(ctx context.Context, realRoot string, relPaths []string) map[string]bool {
	present := make(map[string]bool)
	if len(relPaths) == 0 {
		return present
	}
	args := append([]string{"-C", realRoot, "ls-tree", "-z", "-r", "--name-only", "HEAD", "--"}, relPaths...)
	cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", args...))
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	outBuf := &limitedBuffer{max: 4 << 20}
	cmd.Stdout = outBuf
	if err := cmd.Run(); err != nil {
		return present
	}
	out := outBuf.buf.Bytes()
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			present[filepath.ToSlash(p)] = true
		}
	}
	return present
}

func gitDiscardPaths(ctx context.Context, repoRoot string, paths []string) error {
	cleanRoot, err := filepath.Abs(repoRoot)
	if err != nil {
		return err
	}
	realRoot := evalSymlinksExistingPrefix(cleanRoot)

	// Parse porcelain -z status (preserving exact filenames and R/C origPath pairs).
	stCmd := procutil.HideWindow(exec.CommandContext(ctx, "git", "-C", realRoot, "status", "--porcelain=v1", "-uall", "-z"))
	stCmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
	stBuf := &limitedBuffer{max: 4 << 20}
	stCmd.Stdout = stBuf
	stErr := stCmd.Run()
	stOut := stBuf.buf.Bytes()
	statusParsed := stErr == nil
	var statusByPath map[string]gitPorcelainEntry
	if statusParsed {
		statusByPath = parseGitDiscardPorcelain(stOut)
	}

	type removeTarget struct {
		rel string
		abs string
	}
	var (
		untrackedRemove []removeTarget
		stagedRemove    []removeTarget
		stagedRemoveSet = make(map[string]bool)
		restoreFromHead []string
		restoreHeadSet  = make(map[string]bool)
		checkHeadPaths  []string
		checkHeadSet    = make(map[string]bool)
		pendingHeadChk  []removeTarget
	)
	addStagedRemove := func(rel, abs string) {
		if !stagedRemoveSet[rel] {
			stagedRemoveSet[rel] = true
			stagedRemove = append(stagedRemove, removeTarget{rel: rel, abs: abs})
		}
	}
	addRestoreHead := func(rel string) {
		if !restoreHeadSet[rel] {
			restoreHeadSet[rel] = true
			restoreFromHead = append(restoreFromHead, rel)
		}
	}
	addHeadCheck := func(rel, abs string) {
		if !checkHeadSet[rel] {
			checkHeadSet[rel] = true
			checkHeadPaths = append(checkHeadPaths, rel)
			pendingHeadChk = append(pendingHeadChk, removeTarget{rel: rel, abs: abs})
		}
	}

	classifyEntry := func(relSlash, abs string, ent gitPorcelainEntry) {
		if ent.x == '?' && ent.y == '?' {
			untrackedRemove = append(untrackedRemove, removeTarget{rel: relSlash, abs: abs})
			return
		}
		if ent.x == 'A' {
			// Staged addition (A / AM / AD / AA): may not exist in HEAD (including unborn HEAD).
			addHeadCheck(relSlash, abs)
			return
		}
		if ent.x == 'R' || ent.x == 'C' {
			// Staged rename/copy: newPath might overwrite an existing HEAD file (git mv -f);
			// check HEAD membership before deciding between remove vs restore.
			addHeadCheck(relSlash, abs)
			if ent.x == 'R' && ent.origPath != "" {
				if origAbs := resolveRepoSubpath(realRoot, ent.origPath); origAbs != "" {
					if origRel, rErr := filepath.Rel(realRoot, origAbs); rErr == nil {
						addRestoreHead(filepath.ToSlash(origRel))
					}
				}
			}
			return
		}
		if ent.x == 'U' || ent.y == 'U' {
			// Unmerged conflict: restore if present in HEAD, otherwise unstage + remove.
			addHeadCheck(relSlash, abs)
			return
		}
		// Tracked modifications/deletions (M /  M / MM / MD / D /  D): restore both index & worktree from HEAD.
		addRestoreHead(relSlash)
	}

	for _, raw := range paths {
		abs := resolveRepoSubpath(realRoot, raw)
		if abs == "" {
			return fmt.Errorf("非法路径: %s", raw)
		}
		rel, err := filepath.Rel(realRoot, abs)
		if err != nil {
			return err
		}
		relSlash := filepath.ToSlash(rel)
		if statusParsed {
			if ent, ok := statusByPath[relSlash]; ok {
				classifyEntry(relSlash, abs, ent)
				continue
			}
			// If a directory path was passed, match all dirty entries nested under it.
			prefix := relSlash + "/"
			matchedSub := false
			for p, ent := range statusByPath {
				if strings.HasPrefix(p, prefix) {
					if subAbs := resolveRepoSubpath(realRoot, p); subAbs != "" {
						classifyEntry(p, subAbs, ent)
						matchedSub = true
					}
				}
			}
			if matchedSub {
				continue
			}
			// Path is already clean in git status (e.g. already discarded by upstream RPC).
			continue
		}
		addRestoreHead(relSlash)
	}

	if len(checkHeadPaths) > 0 {
		inHead := gitPathsExistInHead(ctx, realRoot, checkHeadPaths)
		for _, item := range pendingHeadChk {
			if inHead[item.rel] {
				addRestoreHead(item.rel)
			} else {
				addStagedRemove(item.rel, item.abs)
			}
		}
	}

	// 1. Delete verified untracked files/dirs.
	for _, item := range untrackedRemove {
		if rmErr := removeUntrackedWithinRepo(realRoot, item.abs); rmErr != nil {
			return rmErr
		}
	}

	// 2. Unstage & delete staged-only additions (works even on unborn HEAD with zero commits).
	if len(stagedRemove) > 0 {
		rmArgs := []string{"-C", realRoot, "rm", "--cached", "-f", "--"}
		for _, item := range stagedRemove {
			rmArgs = append(rmArgs, item.rel)
		}
		cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", rmArgs...))
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
		outBuf := &limitedBuffer{max: gitMaxOutput}
		cmd.Stdout = outBuf
		cmd.Stderr = outBuf
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.TrimSpace(outBuf.buf.String()), err)
		}
		for _, item := range stagedRemove {
			if rmErr := removeUntrackedWithinRepo(realRoot, item.abs); rmErr != nil {
				return rmErr
			}
		}
	}

	// 3. Restore tracked/staged-modified/staged-deleted/rename-origin paths in both index & worktree from HEAD.
	if len(restoreFromHead) > 0 {
		args := append([]string{"-C", realRoot, "checkout", "HEAD", "--"}, restoreFromHead...)
		cmd := procutil.HideWindow(exec.CommandContext(ctx, "git", args...))
		cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0", "LC_ALL=C")
		outBuf := &limitedBuffer{max: gitMaxOutput}
		cmd.Stdout = outBuf
		cmd.Stderr = outBuf
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%s: %w", strings.TrimSpace(outBuf.buf.String()), err)
		}
	}
	return nil
}
