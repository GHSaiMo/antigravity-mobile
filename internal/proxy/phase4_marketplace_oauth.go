package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/i18n"
)

// Phase 4: Marketplace search/featured, plugin uninstall, plugin auth account lifecycle,
// MCP OAuth sign-in/complete/disconnect, and safe loopback OAuth callback forwarding.

// MarketplaceItem is a normalized Marketplace catalog entry for mobile clients.
type MarketplaceItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description,omitempty"`
	Author       string `json:"author,omitempty"`
	Version      string `json:"version,omitempty"`
	Kind         string `json:"kind,omitempty"` // "plugin" | "skill" | "bundle"
	InstallCount int64  `json:"installCount,omitempty"`
	UserCount    int64  `json:"userCount,omitempty"`
	Homepage     string `json:"homepage,omitempty"`
	Repository   string `json:"repository,omitempty"`
	Logo         string `json:"logo,omitempty"`
	Marketplace  string `json:"marketplace,omitempty"`
	Installed    bool   `json:"installed"`
}

func isAuthURLOptionalMode(mode string) bool {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "silent", "completed", "local", "device_code", "device", "api_key":
		return true
	default:
		return false
	}
}

type oauthLoopbackKey struct {
	port int
	path string
}

const (
	oauthLoopbackTargetTTL  = 15 * time.Minute
	oauthLoopbackMaxTargets = 64
)

func normalizeOAuthCallbackPath(rawPath string) string {
	clean := path.Clean("/" + strings.TrimSpace(rawPath))
	if clean != "/" {
		clean = strings.TrimRight(clean, "/")
	}
	return clean
}

func extractLoopbackOAuthTargets(rawAuthURL string) []oauthLoopbackKey {
	u, err := url.Parse(strings.TrimSpace(rawAuthURL))
	if err != nil {
		return nil
	}
	q := u.Query()
	var targets []oauthLoopbackKey
	for _, key := range []string{"redirect_uri", "redirect_url", "callback", "return_to"} {
		val := strings.TrimSpace(q.Get(key))
		if val == "" {
			continue
		}
		ru, rerr := url.Parse(val)
		if rerr != nil {
			continue
		}
		if !strings.EqualFold(ru.Scheme, "http") || ru.User != nil || strings.Contains(ru.Path, "..") {
			continue
		}
		h := strings.ToLower(ru.Hostname())
		if h != "127.0.0.1" && h != "localhost" && h != "::1" {
			continue
		}
		portNum, perr := strconv.Atoi(ru.Port())
		if perr != nil || portNum < 1024 || portNum > 65535 {
			continue
		}
		targets = append(targets, oauthLoopbackKey{
			port: portNum,
			path: normalizeOAuthCallbackPath(ru.Path),
		})
	}
	return targets
}

func (p *Proxy) oauthNow() time.Time {
	if p != nil && p.oauthLoopbackNow != nil {
		return p.oauthLoopbackNow()
	}
	return time.Now()
}

func (p *Proxy) registerLoopbackOAuthTargetsFromAuthURL(rawAuthURL string) {
	if p == nil {
		return
	}
	targets := extractLoopbackOAuthTargets(rawAuthURL)
	if len(targets) == 0 {
		return
	}
	now := p.oauthNow()
	expiresAt := now.Add(oauthLoopbackTargetTTL)

	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackTargets == nil {
		p.oauthLoopbackTargets = make(map[oauthLoopbackKey]time.Time)
	}
	for k, exp := range p.oauthLoopbackTargets {
		if !now.Before(exp) {
			delete(p.oauthLoopbackTargets, k)
		}
	}
	for _, target := range targets {
		if p.isProtectedLocalPort(target.port, "") {
			continue
		}
		if _, exists := p.oauthLoopbackTargets[target]; !exists && len(p.oauthLoopbackTargets) >= oauthLoopbackMaxTargets {
			var oldestKey oauthLoopbackKey
			var oldestExp time.Time
			for k, exp := range p.oauthLoopbackTargets {
				if oldestExp.IsZero() || exp.Before(oldestExp) {
					oldestExp = exp
					oldestKey = k
				}
			}
			delete(p.oauthLoopbackTargets, oldestKey)
		}
		p.oauthLoopbackTargets[target] = expiresAt
	}
}

func (p *Proxy) isRegisteredLoopbackOAuthTarget(port int, rawPath string) bool {
	if p == nil || port <= 0 {
		return false
	}
	key := oauthLoopbackKey{
		port: port,
		path: normalizeOAuthCallbackPath(rawPath),
	}
	now := p.oauthNow()
	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackTargets == nil {
		return false
	}
	exp, exists := p.oauthLoopbackTargets[key]
	if !exists {
		return false
	}
	if !now.Before(exp) {
		delete(p.oauthLoopbackTargets, key)
		return false
	}
	return true
}

func (p *Proxy) getOAuthLoopbackClient() *http.Client {
	p.oauthLoopbackMu.Lock()
	defer p.oauthLoopbackMu.Unlock()
	if p.oauthLoopbackClient == nil {
		p.oauthLoopbackClient = &http.Client{
			Timeout: 10 * time.Second,
			Transport: &http.Transport{
				Proxy:                 nil, // Never route loopback OAuth callbacks through HTTP_PROXY/HTTPS_PROXY
				MaxIdleConns:          4,
				IdleConnTimeout:       30 * time.Second,
				ResponseHeaderTimeout: 10 * time.Second,
			},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	return p.oauthLoopbackClient
}

func isLoopbackOAuthURL(rawAuthURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawAuthURL))
	if err != nil {
		return false
	}
	q := u.Query()
	for _, key := range []string{"redirect_uri", "redirect_url", "callback", "return_to"} {
		val := strings.TrimSpace(q.Get(key))
		if val == "" {
			continue
		}
		ru, rerr := url.Parse(val)
		if rerr != nil {
			continue
		}
		h := strings.ToLower(ru.Hostname())
		if h == "127.0.0.1" || h == "localhost" || h == "::1" {
			return true
		}
	}
	return false
}

func hasNonNullJSON(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null"
}

func extractMarketplaceAuthor(raw json.RawMessage) string {
	if !hasNonNullJSON(raw) {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var obj struct {
		Name        string `json:"name"`
		DisplayName string `json:"displayName"`
		URL         string `json:"url"`
	}
	if json.Unmarshal(raw, &obj) == nil {
		return firstNonEmpty(strings.TrimSpace(obj.Name), strings.TrimSpace(obj.DisplayName), strings.TrimSpace(obj.URL))
	}
	return ""
}

func parseFlexibleInt64(raw json.RawMessage) int64 {
	if !hasNonNullJSON(raw) {
		return 0
	}
	var n int64
	if json.Unmarshal(raw, &n) == nil {
		return n
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err == nil {
			return parsed
		}
	}
	return 0
}

func detectMarketplaceKind(id, rawKind string, pluginRaw, skillRaw, bundleRaw json.RawMessage) string {
	if k := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(rawKind), "CUSTOMIZATION_KIND_")); k != "" {
		return k
	}
	switch {
	case hasNonNullJSON(skillRaw):
		return "skill"
	case hasNonNullJSON(bundleRaw):
		return "bundle"
	case hasNonNullJSON(pluginRaw):
		return "plugin"
	case strings.Contains(id, "/skill/"):
		return "skill"
	case strings.Contains(id, "/bundle/"):
		return "bundle"
	default:
		return "plugin"
	}
}

func parseMarketplaceCustomizations(raw []byte, installedIDs map[string]bool) ([]MarketplaceItem, string) {
	var doc struct {
		Customizations []struct {
			ID           string          `json:"id"`
			DisplayName  string          `json:"displayName"`
			Name         string          `json:"name"`
			Description  string          `json:"description"`
			Author       json.RawMessage `json:"author"`
			Version      string          `json:"version"`
			Kind         string          `json:"kind"`
			Plugin       json.RawMessage `json:"plugin"`
			Skill        json.RawMessage `json:"skill"`
			Bundle       json.RawMessage `json:"bundle"`
			InstallCount json.RawMessage `json:"installCount"`
			UserCount    json.RawMessage `json:"userCount"`
			Homepage     string          `json:"homepage"`
			Repository   string          `json:"repository"`
			Logo         string          `json:"logo"`
			Marketplace  string          `json:"marketplace"`
		} `json:"customizations"`
		Featured []struct {
			ID          string          `json:"id"`
			MemberIDs   []string        `json:"memberIds"`
			DisplayName string          `json:"displayName"`
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Author      json.RawMessage `json:"author"`
			Version     string          `json:"version"`
			Kind        string          `json:"kind"`
			Plugin      json.RawMessage `json:"plugin"`
			Skill       json.RawMessage `json:"skill"`
			Bundle      json.RawMessage `json:"bundle"`
			Homepage    string          `json:"homepage"`
			Repository  string          `json:"repository"`
			Logo        string          `json:"logo"`
			Marketplace string          `json:"marketplace"`
		} `json:"featured"`
		NextPageToken string `json:"nextPageToken"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		slog.Warn("[Marketplace] failed to decode upstream response", "err", err)
		return nil, ""
	}

	byID := make(map[string]MarketplaceItem, len(doc.Customizations))
	customOrder := make([]string, 0, len(doc.Customizations))
	for _, c := range doc.Customizations {
		id := strings.TrimSpace(c.ID)
		if id == "" {
			continue
		}
		if _, exists := byID[id]; exists {
			continue
		}
		name := firstNonEmpty(strings.TrimSpace(c.DisplayName), strings.TrimSpace(c.Name), id)
		kind := detectMarketplaceKind(id, c.Kind, c.Plugin, c.Skill, c.Bundle)
		byID[id] = MarketplaceItem{
			ID:           id,
			Name:         name,
			Description:  strings.TrimSpace(c.Description),
			Author:       extractMarketplaceAuthor(c.Author),
			Version:      strings.TrimSpace(c.Version),
			Kind:         kind,
			InstallCount: parseFlexibleInt64(c.InstallCount),
			UserCount:    parseFlexibleInt64(c.UserCount),
			Homepage:     strings.TrimSpace(c.Homepage),
			Repository:   strings.TrimSpace(c.Repository),
			Logo:         strings.TrimSpace(c.Logo),
			Marketplace:  strings.TrimSpace(c.Marketplace),
			Installed:    installedIDs[id] || installedIDs[name],
		}
		customOrder = append(customOrder, id)
	}

	// Upstream GetMarketplaceFeatured encodes `featured` as shelf descriptors
	// (`{"id":"featured","memberIds":[...]}`) alongside full entries in `customizations`.
	// Respect memberIds ordering without turning shelf headers into bogus plugin items,
	// while retaining fallback support for legacy flat featured item payloads.
	featuredOrder := make([]string, 0, len(doc.Customizations))
	legacyFeatured := make([]MarketplaceItem, 0)
	for _, f := range doc.Featured {
		if len(f.MemberIDs) > 0 {
			for _, mid := range f.MemberIDs {
				if mid = strings.TrimSpace(mid); mid != "" {
					featuredOrder = append(featuredOrder, mid)
				}
			}
			continue
		}
		id := strings.TrimSpace(f.ID)
		disp := firstNonEmpty(strings.TrimSpace(f.DisplayName), strings.TrimSpace(f.Name))
		desc := strings.TrimSpace(f.Description)
		if id == "" || (disp == "" && desc == "") {
			continue
		}
		name := firstNonEmpty(disp, id)
		kind := detectMarketplaceKind(id, f.Kind, f.Plugin, f.Skill, f.Bundle)
		legacyFeatured = append(legacyFeatured, MarketplaceItem{
			ID:          id,
			Name:        name,
			Description: desc,
			Author:      extractMarketplaceAuthor(f.Author),
			Version:     strings.TrimSpace(f.Version),
			Kind:        kind,
			Homepage:    strings.TrimSpace(f.Homepage),
			Repository:  strings.TrimSpace(f.Repository),
			Logo:        strings.TrimSpace(f.Logo),
			Marketplace: strings.TrimSpace(f.Marketplace),
			Installed:   installedIDs[id] || installedIDs[name],
		})
	}

	out := make([]MarketplaceItem, 0, len(byID)+len(legacyFeatured))
	seen := make(map[string]bool, len(byID)+len(legacyFeatured))
	for _, id := range featuredOrder {
		if seen[id] {
			continue
		}
		if item, ok := byID[id]; ok {
			seen[id] = true
			out = append(out, item)
		}
	}
	for _, id := range customOrder {
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, byID[id])
	}
	for _, item := range legacyFeatured {
		if seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		out = append(out, item)
	}
	return out, strings.TrimSpace(doc.NextPageToken)
}

func (p *Proxy) fetchInstalledPluginIDSet(ctx context.Context) map[string]bool {
	res := make(map[string]bool)
	body, status, err := p.callUpstreamRPC(ctx, "GetAllPlugins", map[string]interface{}{})
	if err != nil || status != http.StatusOK {
		return res
	}
	var raw struct {
		Plugins []struct {
			ID            string `json:"id"`
			CatalogID     string `json:"catalogId"`
			Name          string `json:"name"`
			DisplayName   string `json:"displayName"`
			InstalledFrom *struct {
				ID        string   `json:"id"`
				BundleIDs []string `json:"bundleIds"`
			} `json:"installedFrom"`
		} `json:"plugins"`
	}
	if json.Unmarshal(body, &raw) == nil {
		for _, pl := range raw.Plugins {
			for _, candidate := range []string{pl.ID, pl.CatalogID, pl.Name, pl.DisplayName} {
				if s := strings.TrimSpace(candidate); s != "" {
					res[s] = true
				}
			}
			if pl.InstalledFrom != nil {
				if s := strings.TrimSpace(pl.InstalledFrom.ID); s != "" {
					res[s] = true
				}
				for _, bid := range pl.InstalledFrom.BundleIDs {
					if s := strings.TrimSpace(bid); s != "" {
						res[s] = true
					}
				}
			}
		}
	}
	return res
}

// HandleMarketplace serves /gateway/marketplace/{search,featured,bundles}.
func (p *Proxy) HandleMarketplace(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	// Antigravity 2.37.0 parity: surface org-disabled Marketplace clearly instead of falling back or hiding.
	if admin := p.fetchAdminControls(ctx); admin.Applicable && admin.MarketplaceDisabled {
		writeJSONStatus(w, http.StatusForbidden, map[string]interface{}{
			"ok":                  false,
			"code":                "MARKETPLACE_DISABLED_BY_ADMIN",
			"marketplaceDisabled": true,
			"error": i18n.T20For(
				uiLang,
				"当前组织管理员已禁用插件市场",
				"目前組織管理員已停用外掛市集",
				"Marketplace is disabled by your organization administrator",
				"マーケットプレイスは組織の管理者によって無効化されています",
				"Marketplace kuruluş yöneticiniz tarafından devre dışı bırakıldı",
				"Quản trị viên tổ chức của bạn đã tắt chợ plugin",
				"조직 관리자가 마켓플레이스를 비활성화했습니다",
				"O marketplace foi desativado pelo administrador da sua organização",
				"Магазин расширений отключён администратором вашей организации",
				"El marketplace está desactivado por el administrador de tu organización",
				"Der Marketplace wurde von deinem Organisationsadministrator deaktiviert",
				"Le Marketplace est désactivé par l'administrateur de votre organisation",
				"Marketplace dinonaktifkan oleh administrator organisasi Anda",
				"ผู้ดูแลระบบองค์กรของคุณปิดใช้งาน Marketplace แล้ว",
				"Il Marketplace è stato disattivato dall'amministratore della tua organizzazione",
				"Marketplace został wyłączony przez administratora Twojej organizacji",
				"تم تعطيل Marketplace من قِبل مسؤول مؤسستك", "Marketplace вимкнено адміністратором вашої організації", "ה-Marketplace הושבת על ידי מנהל הארגון שלך", "Marketplace dinyahdayakan oleh pentadbir organisasi anda",
			),
		})
		return
	}

	switch r.URL.Path {
	case "/gateway/marketplace/search", "/gateway/marketplace/featured":
		var query, groupID, sortBy, pageToken string
		if r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				Query     string `json:"query"`
				GroupID   string `json:"groupId"`
				Sort      string `json:"sort"`
				PageToken string `json:"pageToken"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
			query = strings.TrimSpace(req.Query)
			groupID = strings.TrimSpace(req.GroupID)
			sortBy = strings.TrimSpace(req.Sort)
			pageToken = strings.TrimSpace(req.PageToken)
		} else {
			q := r.URL.Query()
			query = strings.TrimSpace(firstNonEmpty(q.Get("q"), q.Get("query")))
			groupID = strings.TrimSpace(q.Get("groupId"))
			sortBy = strings.TrimSpace(q.Get("sort"))
			pageToken = strings.TrimSpace(q.Get("pageToken"))
		}

		var (
			installed map[string]bool
			body      []byte
			status    int
			rpcErr    error
			wg        sync.WaitGroup
		)
		wg.Add(2)
		safeGo("marketplace.fetchInstalledPlugins", func() {
			defer wg.Done()
			installed = p.fetchInstalledPluginIDSet(ctx)
		})
		safeGo("marketplace.searchCatalog", func() {
			defer wg.Done()
			if r.URL.Path == "/gateway/marketplace/featured" || (query == "" && groupID == "" && pageToken == "") {
				body, status, rpcErr = p.callUpstreamRPC(ctx, "GetMarketplaceFeatured", map[string]interface{}{})
				if (rpcErr == nil && status == http.StatusOK) || status == http.StatusForbidden {
					return
				}
			}
			payload := map[string]interface{}{}
			if query != "" {
				payload["query"] = query
			}
			if groupID != "" {
				payload["groupId"] = groupID
			}
			if sortBy != "" {
				payload["sort"] = sortBy
			}
			if pageToken != "" {
				payload["pageToken"] = pageToken
			}
			body, status, rpcErr = p.callUpstreamRPC(ctx, "SearchMarketplace", payload)
		})
		wg.Wait()

		if rpcErr != nil {
			writeRPCError(w, status, rpcErr.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "查询插件市场失败", "搜尋外掛市集失敗", "Failed to search marketplace", "マーケットプレイスの検索に失敗しました", "Marketplace araması başarısız", "Tìm kiếm chợ plugin thất bại", "마켓플레이스 검색에 실패했습니다", "Falha ao pesquisar no marketplace", "Не удалось выполнить поиск в магазине расширений", "No se pudo buscar en el marketplace", "Suche im Marketplace fehlgeschlagen", "Échec de la recherche sur le Marketplace", "Gagal mencari di Marketplace", "ค้นหาใน Marketplace ไม่สำเร็จ", "Ricerca nel Marketplace non riuscita", "Nie udało się przeszukać Marketplace", "فشل البحث في Marketplace", "Не вдалося виконати пошук у Marketplace", "החיפוש ב-Marketplace נכשל", "Gagal mencari dalam Marketplace")))
			return
		}
		items, nextToken := parseMarketplaceCustomizations(body, installed)
		if items == nil {
			items = []MarketplaceItem{}
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":            true,
			"items":         items,
			"nextPageToken": nextToken,
		})

	case "/gateway/marketplace/bundles":
		var ids []string
		if r.Method == http.MethodPost && r.Body != nil {
			var req struct {
				IDs []string `json:"ids"`
			}
			_ = json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req)
			ids = req.IDs
		}
		body, status, err := p.callUpstreamRPC(ctx, "GetMarketplaceBundles", map[string]interface{}{"ids": ids})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "获取插件合集失败", "取得外掛組合失敗", "Failed to load plugin bundles", "プラグインバンドルの取得に失敗しました", "Eklenti paketleri yüklenemedi", "Tải gói plugin thất bại", "플러그인 번들을 불러오지 못했습니다", "Falha ao carregar pacotes de plugins", "Не удалось загрузить наборы плагинов", "No se pudieron cargar los paquetes de plugins", "Plugin-Pakete konnten nicht geladen werden", "Impossible de charger les packs de plugins", "Gagal memuat paket plugin", "ไม่สามารถโหลดชุดปลั๊กอินได้", "Impossibile caricare i pacchetti di plugin", "Nie udało się wczytać pakietów wtyczek", "فشل تحميل حزم الإضافات", "Не вдалося завантажити пакети плагінів", "טעינת חבילות התוספים נכשלה", "Gagal memuatkan berkas pemalam")))
			return
		}
		var up map[string]interface{}
		if json.Unmarshal(body, &up) != nil {
			up = map[string]interface{}{}
		}
		up["ok"] = true
		writeJSONStatus(w, http.StatusOK, up)

	default:
		http.NotFound(w, r)
	}
}

// HandlePluginManageExtra handles plugin uninstall and plugin auth account actions.
func (p *Proxy) HandlePluginManageExtra(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/plugins/delete":
		var req struct {
			PluginID string `json:"pluginId"`
			ID       string `json:"id"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		pid := firstNonEmpty(strings.TrimSpace(req.PluginID), strings.TrimSpace(req.ID))
		if pid == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 pluginId", "缺少 pluginId", "Missing pluginId", "pluginId が指定されていません", "pluginId eksik", "Thiếu pluginId", "pluginId가 누락되었습니다", "pluginId ausente", "Отсутствует pluginId", "Falta pluginId", "pluginId fehlt", "pluginId manquant", "pluginId tidak ada", "ขาด pluginId", "pluginId mancante", "Brak pluginId", "معرّف pluginId مفقود", "Відсутній параметр pluginId", "חסר פרמטר pluginId", "pluginId tiada"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "DeletePlugin", map[string]interface{}{
			"pluginId": pid,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "卸载插件失败", "解除安裝外掛失敗", "Failed to uninstall plugin", "プラグインのアンインストールに失敗しました", "Eklenti kaldırılamadı", "Gỡ cài đặt plugin thất bại", "플러그인 제거에 실패했습니다", "Falha ao desinstalar plugin", "Не удалось удалить плагин", "No se pudo desinstalar el plugin", "Plugin konnte nicht deinstalliert werden", "Échec de la désinstallation du plugin", "Gagal menghapus instalan plugin", "ถอนการติดตั้งปลั๊กอินไม่สำเร็จ", "Disinstallazione del plugin non riuscita", "Nie udało się odinstalować wtyczki", "فشل إلغاء تثبيت الإضافة", "Не вдалося видалити плагін", "הסרת התוסף נכשלה", "Gagal menyahpasang pemalam")))
			return
		}
		var up struct {
			Success bool   `json:"success"`
			Message string `json:"message"`
		}
		_ = json.Unmarshal(body, &up)
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":       true,
			"pluginId": pid,
			"message":  firstNonEmpty(up.Message, i18n.T20For(uiLang, "插件已卸载", "外掛已解除安裝", "Plugin uninstalled", "プラグインをアンインストールしました", "Eklenti kaldırıldı", "Đã gỡ cài đặt plugin", "플러그인이 제거되었습니다", "Plugin desinstalado", "Плагин удалён", "Plugin desinstalado", "Plugin deinstalliert", "Plugin désinstallé", "Plugin dihapus", "ถอนการติดตั้งปลั๊กอินแล้ว", "Plugin disinstallato", "Wtyczka odinstalowana", "تم إلغاء تثبيت الإضافة", "Плагін видалено", "התוסף הוסר", "Pemalam dinyahpasang")),
		})

	case "/gateway/plugins/auth/start":
		var req struct {
			Plugin     string `json:"plugin"`
			Provider   string `json:"provider"`
			AccountID  string `json:"accountId"`
			AddAccount bool   `json:"addAccount"`
			Mode       string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		if strings.TrimSpace(req.Plugin) == "" && strings.TrimSpace(req.Provider) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 plugin 或 provider", "缺少 plugin 或 provider", "Missing plugin or provider", "plugin または provider が指定されていません", "plugin veya provider eksik", "Thiếu plugin hoặc provider", "plugin 또는 provider가 누락되었습니다", "plugin ou provider ausente", "Отсутствует plugin или provider", "Falta plugin o provider", "plugin oder provider fehlt", "plugin ou provider manquant", "plugin atau provider tidak ada", "ขาด plugin หรือ provider", "plugin o provider mancante", "Brak plugin lub provider", "الإضافة أو المزود مفقود", "Відсутній плагін або постачальник", "חסר תוסף או ספק", "Pemalam atau pembekal tiada"))
			return
		}
		payload := map[string]interface{}{
			"plugin":   strings.TrimSpace(req.Plugin),
			"provider": strings.TrimSpace(req.Provider),
		}
		if aid := strings.TrimSpace(req.AccountID); aid != "" {
			payload["accountId"] = aid
		}
		if req.AddAccount {
			payload["addAccount"] = true
		}
		if m := strings.TrimSpace(req.Mode); m != "" {
			payload["mode"] = m
		}
		body, status, err := p.callUpstreamRPC(ctx, "StartPluginAuthSignIn", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "启动插件登录失败", "啟動外掛登入失敗", "Failed to start plugin sign-in", "プラグインのサインイン開始に失敗しました", "Eklenti oturumu başlatılamadı", "Khởi chạy đăng nhập plugin thất bại", "플러그인 로그인 시작에 실패했습니다", "Falha ao iniciar o login do plugin", "Не удалось начать вход в плагин", "No se pudo iniciar sesión en el plugin", "Plugin-Anmeldung konnte nicht gestartet werden", "Impossible de démarrer la connexion au plugin", "Gagal memulai masuk plugin", "ไม่สามารถเริ่มลงชื่อเข้าใช้ปลั๊กอินได้", "Impossibile avviare l'accesso al plugin", "Nie udało się rozpocząć logowania do wtyczki", "فشل بدء تسجيل الدخول إلى الإضافة", "Не вдалося розпочати вхід до плагіна", "התחלת ההתחברות לתוסף נכשלה", "Gagal memulakan log masuk pemalam")))
			return
		}
		var up struct {
			AuthURL   string `json:"authUrl"`
			AccountID string `json:"accountId"`
			Mode      string `json:"mode"`
		}
		if uErr := json.Unmarshal(body, &up); uErr != nil {
			slog.Warn("[PluginsAuth] failed to decode StartPluginAuthSignIn response", "err", uErr)
		}
		authURL := strings.TrimSpace(up.AuthURL)
		mode := strings.TrimSpace(up.Mode)
		if authURL == "" && !isAuthURLOptionalMode(mode) {
			writeJSONStatus(w, http.StatusBadGateway, map[string]interface{}{
				"ok":        false,
				"code":      "MISSING_AUTH_URL",
				"retryable": true,
				"error": i18n.T20For(
					uiLang,
					"未获取到插件授权链接，请点击重试",
					"未取得外掛授權連結，請點擊重試",
					"Authorization link is unavailable. Please try again.",
					"プラグインの認証リンクを取得できませんでした。再試行してください。",
					"Yetkilendirme bağlantısı kullanılamıyor. Lütfen tekrar deneyin.",
					"Liên kết ủy quyền không khả dụng. Vui lòng thử lại.",
					"인증 링크를 가져올 수 없습니다. 다시 시도해 주세요.",
					"Link de autorização indisponível. Tente novamente.",
					"Ссылка авторизации недоступна. Повторите попытку.",
					"El enlace de autorización no está disponible. Inténtalo de nuevo.",
					"Autorisierungslink nicht verfügbar. Bitte versuche es erneut.",
					"Lien d'autorisation indisponible. Veuillez réessayer.",
					"Tautan otorisasi tidak tersedia. Silakan coba lagi.",
					"ลิงก์การอนุญาตไม่พร้อมใช้งาน กรุณาลองใหม่อีกครั้ง",
					"Link di autorizzazione non disponibile. Riprova.",
					"Link autoryzacji jest niedostępny. Spróbuj ponownie.",
					"رابط التفويض غير متاح. يرجى المحاولة مرة أخرى.", "Посилання для авторизації недоступне. Спробуйте ще раз.", "קישור ההרשאה אינו זמין. נא לנסות שוב.", "Pautan pengesahan tidak tersedia. Sila cuba lagi.",
				),
			})
			return
		}
		if authURL != "" {
			p.registerLoopbackOAuthTargetsFromAuthURL(authURL)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                 true,
			"authUrl":            authURL,
			"accountId":          strings.TrimSpace(up.AccountID),
			"mode":               mode,
			"isLoopbackCallback": isLoopbackOAuthURL(authURL),
		})

	case "/gateway/plugins/auth/signout":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		payload := map[string]interface{}{
			"plugin":   strings.TrimSpace(req.Plugin),
			"provider": strings.TrimSpace(req.Provider),
		}
		if aid := strings.TrimSpace(req.AccountID); aid != "" {
			payload["accountId"] = aid
		}
		body, status, err := p.callUpstreamRPC(ctx, "SignOutPluginAuthProvider", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "退出插件账号失败", "登出外掛帳號失敗", "Failed to sign out plugin account", "プラグインアカウントのサインアウトに失敗しました", "Eklenti hesabından çıkış yapılamadı", "Đăng xuất tài khoản plugin thất bại", "플러그인 계정 로그아웃에 실패했습니다", "Falha ao sair da conta do plugin", "Не удалось выйти из аккаунта плагина", "No se pudo cerrar sesión en la cuenta del plugin", "Abmeldung vom Plugin-Konto fehlgeschlagen", "Échec de la déconnexion du compte plugin", "Gagal keluar dari akun plugin", "ออกจากระบบบัญชีปลั๊กอินไม่สำเร็จ", "Disconnessione dall'account del plugin non riuscita", "Nie udało się wylogować z konta wtyczki", "فشل تسجيل الخروج من حساب الإضافة", "Не вдалося вийти з облікового запису плагіна", "ההתנתקות מחשבון התוסף נכשלה", "Gagal log keluar akaun pemalam")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/plugins/auth/default":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		if strings.TrimSpace(req.AccountID) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 accountId", "缺少 accountId", "Missing accountId", "accountId が指定されていません", "accountId eksik", "Thiếu accountId", "accountId가 누락되었습니다", "accountId ausente", "Отсутствует accountId", "Falta accountId", "accountId fehlt", "accountId manquant", "accountId tidak ada", "ขาด accountId", "accountId mancante", "Brak accountId", "معرّف accountId مفقود", "Відсутній параметр accountId", "חסר פרמטר accountId", "accountId tiada"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SetDefaultPluginAuthAccount", map[string]interface{}{
			"plugin":    strings.TrimSpace(req.Plugin),
			"provider":  strings.TrimSpace(req.Provider),
			"accountId": strings.TrimSpace(req.AccountID),
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "切换默认账号失败", "切換預設帳號失敗", "Failed to set default account", "デフォルトアカウントの設定に失敗しました", "Varsayılan hesap ayarlanamadı", "Đặt tài khoản mặc định thất bại", "기본 계정 전환에 실패했습니다", "Falha ao definir a conta padrão", "Не удалось назначить аккаунт по умолчанию", "No se pudo establecer la cuenta predeterminada", "Standardkonto konnte nicht festgelegt werden", "Impossible de définir le compte par défaut", "Gagal menetapkan akun default", "ไม่สามารถตั้งบัญชีเริ่มต้นได้", "Impossibile impostare l'account predefinito", "Nie udało się ustawić konta domyślnego", "فشل تعيين الحساب الافتراضي", "Не вдалося встановити типовий обліковий запис", "הגדרת חשבון ברירת המחדל נכשלה", "Gagal menetapkan akaun lalai")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/plugins/auth/label":
		var req struct {
			Plugin    string `json:"plugin"`
			Provider  string `json:"provider"`
			AccountID string `json:"accountId"`
			Label     string `json:"label"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "SetPluginAuthAccountLabel", map[string]interface{}{
			"plugin":    strings.TrimSpace(req.Plugin),
			"provider":  strings.TrimSpace(req.Provider),
			"accountId": strings.TrimSpace(req.AccountID),
			"label":     strings.TrimSpace(req.Label),
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "修改账号备注失败", "更新帳號標籤失敗", "Failed to update account label", "アカウントラベルの更新に失敗しました", "Hesap etiketi güncellenemedi", "Cập nhật nhãn tài khoản thất bại", "계정 별칭 수정에 실패했습니다", "Falha ao atualizar o rótulo da conta", "Не удалось обновить метку аккаунта", "No se pudo actualizar la etiqueta de la cuenta", "Kontobezeichnung konnte nicht aktualisiert werden", "Impossible de mettre à jour le libellé du compte", "Gagal memperbarui label akun", "ไม่สามารถอัปเดตป้ายกำกับบัญชีได้", "Impossibile aggiornare l'etichetta dell'account", "Nie udało się zaktualizować etykiety konta", "فشل تحديث تسمية الحساب", "Не вдалося оновити мітку облікового запису", "עדכון תווית החשבון נכשל", "Gagal mengemas kini label akaun")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	default:
		http.NotFound(w, r)
	}
}

// HandleMcpOAuth handles /gateway/mcp/oauth/{start,complete,disconnect} and /gateway/oauth/callback-forward.
func (p *Proxy) HandleMcpOAuth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch r.URL.Path {
	case "/gateway/mcp/oauth/start":
		var req struct {
			ServerName string `json:"serverName"`
			Mode       string `json:"mode"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		srv := strings.TrimSpace(req.ServerName)
		if srv == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 serverName", "缺少 serverName", "Missing serverName", "serverName が指定されていません", "serverName eksik", "Thiếu serverName", "serverName이 누락되었습니다", "serverName ausente", "Отсутствует serverName", "Falta serverName", "serverName fehlt", "serverName manquant", "serverName tidak ada", "ขาด serverName", "serverName mancante", "Brak serverName", "اسم الخادم serverName مفقود", "Відсутній параметр serverName", "חסר פרמטר serverName", "serverName tiada"))
			return
		}
		payload := map[string]interface{}{"serverName": srv}
		if m := strings.TrimSpace(req.Mode); m != "" {
			payload["mode"] = m
		}
		body, status, err := p.callUpstreamRPC(ctx, "StartMcpOAuthSignIn", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "启动 MCP OAuth 授权失败", "啟動 MCP OAuth 授權失敗", "Failed to start MCP OAuth sign-in", "MCP OAuth 認証の開始に失敗しました", "MCP OAuth oturumu başlatılamadı", "Khởi chạy đăng nhập MCP OAuth thất bại", "MCP OAuth 로그인 시작에 실패했습니다", "Falha ao iniciar o login MCP OAuth", "Не удалось начать вход MCP OAuth", "No se pudo iniciar sesión en MCP OAuth", "MCP-OAuth-Anmeldung konnte nicht gestartet werden", "Impossible de démarrer la connexion MCP OAuth", "Gagal memulai masuk MCP OAuth", "ไม่สามารถเริ่มลงชื่อเข้าใช้ MCP OAuth ได้", "Impossibile avviare l'accesso MCP OAuth", "Nie udało się rozpocząć logowania MCP OAuth", "فشل بدء تسجيل الدخول إلى MCP OAuth", "Не вдалося розпочати вхід MCP OAuth", "התחלת התחברות MCP OAuth נכשלה", "Gagal memulakan log masuk MCP OAuth")))
			return
		}
		var up struct {
			AuthURL string `json:"authUrl"`
			Mode    string `json:"mode"`
		}
		if uErr := json.Unmarshal(body, &up); uErr != nil {
			slog.Warn("[McpOAuth] failed to decode StartMcpOAuthSignIn response", "err", uErr)
		}
		authURL := strings.TrimSpace(up.AuthURL)
		mode := strings.TrimSpace(up.Mode)
		if authURL == "" && !isAuthURLOptionalMode(mode) {
			writeJSONStatus(w, http.StatusBadGateway, map[string]interface{}{
				"ok":        false,
				"code":      "MISSING_AUTH_URL",
				"retryable": true,
				"error": i18n.T20For(
					uiLang,
					"未获取到 MCP 授权链接，请点击重试",
					"未取得 MCP 授權連結，請點擊重試",
					"Authorization link is unavailable. Please try again.",
					"MCP の認証リンクを取得できませんでした。再試行してください。",
					"Yetkilendirme bağlantısı kullanılamıyor. Lütfen tekrar deneyin.",
					"Liên kết ủy quyền không khả dụng. Vui lòng thử lại.",
					"인증 링크를 가져올 수 없습니다. 다시 시도해 주세요.",
					"Link de autorização indisponível. Tente novamente.",
					"Ссылка авторизации недоступна. Повторите попытку.",
					"El enlace de autorización no está disponible. Inténtalo de nuevo.",
					"Autorisierungslink nicht verfügbar. Bitte versuche es erneut.",
					"Lien d'autorisation indisponible. Veuillez réessayer.",
					"Tautan otorisasi tidak tersedia. Silakan coba lagi.",
					"ลิงก์การอนุญาตไม่พร้อมใช้งาน กรุณาลองใหม่อีกครั้ง",
					"Link di autorizzazione MCP non disponibile. Riprova.",
					"Link autoryzacji MCP jest niedostępny. Spróbuj ponownie.",
					"رابط التفويض غير متاح. يرجى المحاولة مرة أخرى.", "Посилання для авторизації недоступне. Спробуйте ще раз.", "קישור ההרשאה אינו זמין. נא לנסות שוב.", "Pautan pengesahan tidak tersedia. Sila cuba lagi.",
				),
			})
			return
		}
		if authURL != "" {
			p.registerLoopbackOAuthTargetsFromAuthURL(authURL)
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{
			"ok":                 true,
			"authUrl":            authURL,
			"mode":               mode,
			"isLoopbackCallback": isLoopbackOAuthURL(authURL),
		})

	case "/gateway/mcp/oauth/complete":
		var req struct {
			ServerName        string `json:"serverName"`
			AuthorizationCode string `json:"authorizationCode"`
			Code              string `json:"code"` // legacy fallback for older mobile builds
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		authCode := firstNonEmpty(strings.TrimSpace(req.AuthorizationCode), strings.TrimSpace(req.Code))
		if strings.TrimSpace(req.ServerName) == "" || authCode == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 serverName 或 authorizationCode", "缺少 serverName 或 authorizationCode", "Missing serverName or authorizationCode", "serverName または authorizationCode が不足しています", "serverName veya authorizationCode eksik", "Thiếu serverName hoặc authorizationCode", "serverName 또는 authorizationCode가 누락되었습니다", "serverName ou authorizationCode ausente", "Отсутствует serverName или authorizationCode", "Falta serverName o authorizationCode", "serverName oder authorizationCode fehlt", "serverName ou authorizationCode manquant", "serverName atau authorizationCode tidak ada", "ขาด serverName หรือ authorizationCode", "serverName o authorizationCode mancante", "Brak serverName lub authorizationCode", "اسم الخادم serverName أو رمز authorizationCode مفقود", "Відсутній параметр serverName або authorizationCode", "חסר serverName או authorizationCode", "serverName atau authorizationCode tiada"))
			return
		}
		body, status, err := p.callUpstreamRPC(ctx, "CompleteMcpOAuth", map[string]interface{}{
			"serverName":        strings.TrimSpace(req.ServerName),
			"authorizationCode": authCode,
		})
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "提交 MCP OAuth 授权码失败", "送出 MCP OAuth 授權碼失敗", "Failed to submit MCP OAuth code", "MCP OAuth 認証コードの送信に失敗しました", "MCP OAuth yetkilendirme kodu gönderilemedi", "Gửi mã ủy quyền MCP OAuth thất bại", "MCP OAuth 인증 코드 제출에 실패했습니다", "Falha ao enviar o código MCP OAuth", "Не удалось отправить код авторизации MCP OAuth", "No se pudo enviar el código de autorización MCP OAuth", "MCP-OAuth-Code konnte nicht übermittelt werden", "Échec de l'envoi du code MCP OAuth", "Gagal mengirim kode otorisasi MCP OAuth", "ส่งรหัสยืนยัน MCP OAuth ไม่สำเร็จ", "Invio del codice MCP OAuth non riuscito", "Nie udało się przesłać kodu autoryzacji MCP OAuth", "فشل إرسال رمز MCP OAuth", "Не вдалося надіслати код MCP OAuth", "שליחת קוד MCP OAuth נכשלה", "Gagal menghantar kod MCP OAuth")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/mcp/oauth/disconnect":
		var req struct {
			ServerName string `json:"serverName"`
			Account    string `json:"account"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
			return
		}
		if strings.TrimSpace(req.ServerName) == "" {
			writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "缺少 serverName", "缺少 serverName", "Missing serverName", "serverName が指定されていません", "serverName eksik", "Thiếu serverName", "serverName이 누락되었습니다", "serverName ausente", "Отсутствует serverName", "Falta serverName", "serverName fehlt", "serverName manquant", "serverName tidak ada", "ขาด serverName", "serverName mancante", "Brak serverName", "اسم الخادم serverName مفقود", "Відсутній параметр serverName", "חסר פרמטר serverName", "serverName tiada"))
			return
		}
		payload := map[string]interface{}{"serverName": strings.TrimSpace(req.ServerName)}
		if acc := strings.TrimSpace(req.Account); acc != "" {
			payload["account"] = acc
		}
		body, status, err := p.callUpstreamRPC(ctx, "DisconnectMcpOAuth", payload)
		if err != nil {
			writeRPCError(w, status, err.Error())
			return
		}
		if status != http.StatusOK {
			writeRPCError(w, status, extractConnectErrorMessage(body, i18n.T20For(uiLang, "断开 MCP OAuth 失败", "中斷 MCP OAuth 連線失敗", "Failed to disconnect MCP OAuth", "MCP OAuth の切断に失敗しました", "MCP OAuth bağlantısı kesilemedi", "Ngắt kết nối MCP OAuth thất bại", "MCP OAuth 연결 해제에 실패했습니다", "Falha ao desconectar MCP OAuth", "Не удалось отключить MCP OAuth", "No se pudo desconectar MCP OAuth", "MCP OAuth konnte nicht getrennt werden", "Échec de la déconnexion de MCP OAuth", "Gagal memutuskan koneksi MCP OAuth", "ตัดการเชื่อมต่อ MCP OAuth ไม่สำเร็จ", "Disconnessione di MCP OAuth non riuscita", "Nie udało się rozłączyć MCP OAuth", "فشل فصل MCP OAuth", "Не вдалося відключити MCP OAuth", "ניתוק MCP OAuth נכשל", "Gagal memutuskan sambungan MCP OAuth")))
			return
		}
		writeJSONStatus(w, http.StatusOK, map[string]interface{}{"ok": true})

	case "/gateway/oauth/callback-forward":
		p.handleLoopbackOAuthCallbackForward(w, r)

	default:
		http.NotFound(w, r)
	}
}

// validateLoopbackCallbackURL enforces strict SSRF bounds for forwarding a pasted OAuth callback URL
// from a remote mobile browser to a local OAuth callback listener on the host machine.
func (p *Proxy) validateLoopbackCallbackURL(rawURL string, reqHost string) (*url.URL, error) {
	return p.validateLoopbackCallbackURLForLang(rawURL, reqHost, i18n.GetLang())
}

func (p *Proxy) validateLoopbackCallbackURLForLang(rawURL string, reqHost string, lang string) (*url.URL, error) {
	l := i18n.ResolveLang(lang)
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || len(trimmed) > 8192 {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "回调链接为空或过长", "回呼連結為空或過長", "Callback URL is empty or too long", "コールバック URL が空か長すぎます", "Geri çağırım URL'si boş veya çok uzun", "URL callback trống hoặc quá dài", "콜백 URL이 비어 있거나 너무 깁니다", "A URL de callback está vazia ou longa demais", "URL обратного вызова пуст или слишком длинный", "La URL de devolución de llamada está vacía o es demasiado larga", "Die Callback-URL ist leer oder zu lang", "L'URL de rappel est vide ou trop longue", "URL callback kosong atau terlalu panjang", "URL เรียกกลับว่างเปล่าหรือยาวเกินไป", "L'URL di callback è vuoto o troppo lungo", "Adres URL wywołania zwrotnego jest pusty lub zbyt długi", "رابط رد الاتصال فارغ أو طويل جداً", "URL зворотного виклику порожній або занадто довгий", "כתובת ה-callback ריקה או ארוכה מדי", "URL panggil balik kosong atau terlalu panjang"))
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf(i18n.T20For(l, "无法解析回调链接: %v", "無法解析回呼連結: %v", "Failed to parse callback URL: %v", "コールバック URL を解析できません: %v", "Geri çağırım URL'si ayrıştırılamadı: %v", "Không thể phân tích URL callback: %v", "콜백 URL을 파싱할 수 없습니다: %v", "Falha ao analisar a URL de callback: %v", "Не удалось разобрать URL обратного вызова: %v", "No se pudo analizar la URL de devolución de llamada: %v", "Callback-URL konnte nicht geparst werden: %v", "Impossible d'analyser l'URL de rappel : %v", "Gagal mengurai URL callback: %v", "ไม่สามารถแยกวิเคราะห์ URL เรียกกลับได้: %v", "Impossibile analizzare l'URL di callback: %v", "Nie udało się przeanalizować adresu URL wywołania zwrotnego: %v", "فشل تحليل رابط رد الاتصال: %v", "Не вдалося розібрати URL зворотного виклику: %v", "ניתוח כתובת ה-callback נכשל: %v", "Gagal menghuraikan URL panggil balik: %v"), err)
	}
	if u.Scheme != "http" {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "仅允许转发 http://127.0.0.1 或 http://localhost 本机回调链接", "僅允許轉發 http://127.0.0.1 或 http://localhost 本機回呼連結", "Only http://127.0.0.1 or http://localhost loopback callbacks are allowed", "http://127.0.0.1 または http://localhost のローカルコールバックのみ許可されています", "Yalnızca http://127.0.0.1 veya http://localhost yerel geri çağırımlarına izin verilir", "Chỉ cho phép chuyển tiếp URL callback nội bộ http://127.0.0.1 hoặc http://localhost", "http://127.0.0.1 또는 http://localhost 로컬 콜백 URL만 전달할 수 있습니다", "Apenas callbacks locais http://127.0.0.1 ou http://localhost são permitidos", "Разрешены только локальные callback-ссылки http://127.0.0.1 или http://localhost", "Solo se permiten devoluciones de llamada locales a http://127.0.0.1 o http://localhost", "Es sind nur lokale Loopback-Callbacks über http://127.0.0.1 oder http://localhost zulässig", "Seuls les rappels locaux vers http://127.0.0.1 ou http://localhost sont autorisés", "Hanya callback lokal ke http://127.0.0.1 atau http://localhost yang diizinkan", "อนุญาตเฉพาะการส่งต่อลิงก์เรียกกลับภายในเครื่อง http://127.0.0.1 หรือ http://localhost เท่านั้น", "Sono consentiti solo callback locali verso http://127.0.0.1 o http://localhost", "Dozwolone są wyłącznie lokalne wywołania zwrotne http://127.0.0.1 lub http://localhost", "يُسمح فقط بردود الاتصال المحلية http://127.0.0.1 أو http://localhost", "Дозволено лише локальні зворотні виклики http://127.0.0.1 або http://localhost", "מותרים רק קישורי callback מקומיים אל http://127.0.0.1 או http://localhost", "Hanya panggil balik gelung balik http://127.0.0.1 atau http://localhost dibenarkan"))
	}
	if u.User != nil {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "不允许包含凭据信息", "不允許包含憑證資訊", "Credentials are not allowed in callback URL", "コールバック URL に認証情報を含めることはできません", "Geri çağırım URL'sinde kimlik bilgilerine izin verilmez", "Không được phép chứa thông tin xác thực trong URL callback", "콜백 URL에 인증 정보를 포함할 수 없습니다", "Credenciais não são permitidas na URL de callback", "Учётные данные в URL обратного вызова запрещены", "No se permiten credenciales en la URL de devolución de llamada", "Zugangsdaten sind in der Callback-URL nicht zulässig", "Les identifiants ne sont pas autorisés dans l'URL de rappel", "Kredensial tidak diizinkan dalam URL callback", "ไม่อนุญาตให้มีข้อมูลรับรองใน URL เรียกกลับ", "Le credenziali non sono consentite nell'URL di callback", "Dane uwierzytelniające są niedozwolone w adresie URL wywołania zwrotnego", "لا يُسمح ببيانات الاعتماد في رابط رد الاتصال", "Облікові дані не допускаються в URL зворотного виклику", "אין לכלול פרטי התחברות בכתובת ה-callback", "Bukti kelayakan tidak dibenarkan dalam URL panggil balik"))
	}
	host := strings.ToLower(u.Hostname())
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "出于安全限制，仅允许转发指向本机回环地址 (127.0.0.1 / localhost) 的 OAuth 回调", "出於安全限制，僅允許轉發指向本機迴環位址 (127.0.0.1 / localhost) 的 OAuth 回呼", "For security, only OAuth callbacks to loopback addresses (127.0.0.1 / localhost) may be forwarded", "セキュリティ上の制限により、ループバックアドレス (127.0.0.1 / localhost) 宛の OAuth コールバックのみ転送できます", "Güvenlik nedeniyle yalnızca yerel geri döngü adreslerine (127.0.0.1 / localhost) yönlenen OAuth geri çağırımları iletilebilir", "Vì lý do bảo mật, chỉ cho phép chuyển tiếp OAuth callback tới địa chỉ loopback cục bộ (127.0.0.1 / localhost)", "보안상 로컬 루프백 주소(127.0.0.1 / localhost)로 향하는 OAuth 콜백만 전달할 수 있습니다", "Por segurança, apenas callbacks OAuth para endereços locais (127.0.0.1 / localhost) podem ser encaminhados", "Из соображений безопасности разрешается пересылать OAuth-колбэки только на локальные адреса (127.0.0.1 / localhost)", "Por seguridad, solo se pueden reenviar devoluciones de llamada OAuth a direcciones locales (127.0.0.1 / localhost)", "Aus Sicherheitsgründen dürfen OAuth-Callbacks nur an Loopback-Adressen (127.0.0.1 / localhost) weitergeleitet werden", "Pour des raisons de sécurité, seuls les rappels OAuth vers une adresse locale (127.0.0.1 / localhost) peuvent être transférés", "Demi keamanan, hanya callback OAuth ke alamat loopback (127.0.0.1 / localhost) yang boleh diteruskan", "เพื่อความปลอดภัย อนุญาตให้ส่งต่อการเรียกกลับ OAuth ไปยังที่อยู่ภายในเครื่อง (127.0.0.1 / localhost) เท่านั้น", "Per motivi di sicurezza, è consentito inoltrare solo callback OAuth verso indirizzi loopback (127.0.0.1 / localhost)", "Ze względów bezpieczeństwa można przekazywać wyłącznie wywołania zwrotne OAuth na adresy lokalne (127.0.0.1 / localhost)", "لأغراض الأمان، يمكن توجيه ردود اتصال OAuth إلى عناوين الاسترجاع المحلي فقط (127.0.0.1 / localhost)", "З міркувань безпеки можна пересилати лише зворотні виклики OAuth на локальні адреси (127.0.0.1 / localhost)", "מטעמי אבטחה, ניתן להעביר קריאות callback של OAuth רק לכתובות loopback מקומיות (127.0.0.1 / localhost)", "Demi keselamatan, hanya panggil balik OAuth ke alamat gelung balik (127.0.0.1 / localhost) boleh dimajukan"))
	}
	portStr := u.Port()
	if portStr == "" {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "回调链接必须包含明确端口", "回呼連結必須包含明確連接埠", "Callback URL must specify an explicit port", "コールバック URL にはポート番号が必要です", "Geri çağırım URL'si açık bir port belirtmelidir", "URL callback phải chỉ định rõ số cổng", "콜백 URL에 포트 번호를 명시해야 합니다", "A URL de callback deve especificar uma porta explícita", "URL обратного вызова должен содержать явный порт", "La URL de devolución de llamada debe especificar un puerto explícito", "Die Callback-URL muss einen expliziten Port enthalten", "L'URL de rappel doit spécifier un port explicite", "URL callback harus menyertakan port secara eksplisit", "URL เรียกกลับต้องระบุหมายเลขพอร์ตอย่างชัดเจน", "L'URL di callback deve specificare una porta esplicita", "Adres URL wywołania zwrotnego musi określać jawny port", "يجب أن يحدد رابط رد الاتصال منفذاً صريحاً", "URL зворотного виклику повинен містити явний порт", "כתובת ה-callback חייבת לציין פורט מפורש", "URL panggil balik mesti menyatakan port secara eksplisit"))
	}
	portNum, err := strconv.Atoi(portStr)
	if err != nil || portNum < 1024 || portNum > 65535 {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "回调端口超出允许范围 (1024-65535)", "回呼連接埠超出允許範圍 (1024-65535)", "Callback port out of allowed range (1024-65535)", "コールバックポートが許可範囲外です (1024-65535)", "Geri çağırım portu izin verilen aralığın dışında (1024-65535)", "Cổng callback nằm ngoài phạm vi cho phép (1024-65535)", "콜백 포트가 허용 범위(1024-65535)를 벗어났습니다", "Porta de callback fora do intervalo permitido (1024-65535)", "Порт обратного вызова вне допустимого диапазона (1024-65535)", "El puerto de devolución de llamada está fuera del rango permitido (1024-65535)", "Callback-Port außerhalb des zulässigen Bereichs (1024-65535)", "Port de rappel hors de la plage autorisée (1024-65535)", "Port callback di luar rentang yang diizinkan (1024-65535)", "พอร์ตเรียกกลับอยู่นอกช่วงที่อนุญาต (1024-65535)", "Porta di callback fuori dall'intervallo consentito (1024-65535)", "Port wywołania zwrotnego spoza dozwolonego zakresu (1024-65535)", "منفذ رد الاتصال خارج النطاق المسموح به (1024-65535)", "Порт зворотного виклику поза дозволеним діапазоном (1024-65535)", "פורט ה-callback מחוץ לטווח המותר (1024-65535)", "Port panggil balik di luar julat yang dibenarkan (1024-65535)"))
	}
	// Block forwarding to Antigravity language_server (including sibling dual-mode proxies),
	// discovered inspector ports, or the gateway's own listening ports.
	if p.isGatewayListenPort(portNum) {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "禁止向网关自身端口转发", "禁止向閘道自身連接埠轉發", "Forwarding to the gateway's own port is forbidden", "ゲートウェイ自身のポートへの転送は禁止されています", "Ağ geçidinin kendi portuna yönlendirme yasaktır", "Cấm chuyển tiếp tới chính cổng của gateway", "게이트웨이 자체 포트로의 전달이 금지되어 있습니다", "Encaminhamento para a própria porta do gateway é proibido", "Пересылка на собственный порт шлюза запрещена", "Está prohibido reenviar al propio puerto del gateway", "Weiterleitung an den eigenen Port des Gateways ist nicht zulässig", "Le transfert vers le propre port de la passerelle est interdit", "Meneruskan ke port gateway itu sendiri dilarang", "ไม่อนุญาตให้ส่งต่อไปยังพอร์ตของ Gateway เอง", "L'inoltro verso la porta del gateway stesso non è consentito", "Przekazywanie na własny port bramy jest zabronione", "غير مسموح بالتوجيه إلى منفذ البوابة نفسه", "Пересилання на власний порт шлюзу заборонено", "אסור להעביר לפורט של השער עצמו", "Pemajuan ke port get laluan sendiri adalah dilarang"))
	}
	if _, reqPortStr, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
		if gwPort, perr := strconv.Atoi(reqPortStr); perr == nil && gwPort > 0 && portNum == gwPort {
			return nil, fmt.Errorf("%s", i18n.T20For(l, "禁止向网关自身端口转发", "禁止向閘道自身連接埠轉發", "Forwarding to the gateway's own port is forbidden", "ゲートウェイ自身のポートへの転送は禁止されています", "Ağ geçidinin kendi portuna yönlendirme yasaktır", "Cấm chuyển tiếp tới chính cổng của gateway", "게이트웨이 자체 포트로의 전달이 금지되어 있습니다", "Encaminhamento para a própria porta do gateway é proibido", "Пересылка на собственный порт шлюза запрещена", "Está prohibido reenviar al propio puerto del gateway", "Weiterleitung an den eigenen Port des Gateways ist nicht zulässig", "Le transfert vers le propre port de la passerelle est interdit", "Meneruskan ke port gateway itu sendiri dilarang", "ไม่อนุญาตให้ส่งต่อไปยังพอร์ตของ Gateway เอง", "L'inoltro verso la porta del gateway stesso non è consentito", "Przekazywanie na własny port bramy jest zabronione", "غير مسموح بالتوجيه إلى منفذ البوابة نفسه", "Пересилання на власний порт шлюзу заборонено", "אסור להעביר לפורט של השער עצמו", "Pemajuan ke port get laluan sendiri adalah dilarang"))
		}
	}
	if p.isProtectedLocalPort(portNum, reqHost) {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "禁止向受保护内部服务端口转发", "禁止向受保護的內部服務連接埠轉發", "Forwarding to protected internal service port is forbidden", "保護された内部サービスポートへの転送は禁止されています", "Korunan dahili hizmet portuna yönlendirme yasaktır", "Cấm chuyển tiếp tới cổng dịch vụ nội bộ được bảo vệ", "보호된 내부 서비스 포트로의 전달이 금지되어 있습니다", "Encaminhamento para porta de serviço interno protegida é proibido", "Пересылка на защищённый порт внутренней службы запрещена", "Está prohibido reenviar a un puerto de servicio interno protegido", "Weiterleitung an einen geschützten internen Dienst-Port ist nicht zulässig", "Le transfert vers un port de service interne protégé est interdit", "Meneruskan ke port layanan internal yang dilindungi dilarang", "ไม่อนุญาตให้ส่งต่อไปยังพอร์ตบริการภายในที่ได้รับการปกป้อง", "L'inoltro verso una porta di servizio interno protetta non è consentito", "Przekazywanie na chroniony port usługi wewnętrznej jest zabronione", "غير مسموح بالتوجيه إلى منفذ خدمة داخلية محمية", "Пересилання на захищений порт внутрішньої служби заборонено", "אסור להעביר לפורט של שירות פנימי מוגן", "Pemajuan ke port perkhidmatan dalaman terlindung adalah dilarang"))
	}
	lowerRawPath := strings.ToLower(u.RawPath)
	if strings.Contains(u.Path, "..") || strings.ContainsAny(u.Path, "\\\x00\r\n") ||
		strings.ContainsAny(u.RawPath, "\\\x00\r\n") ||
		strings.Contains(lowerRawPath, "%2e") || strings.Contains(lowerRawPath, "%2f") ||
		strings.Contains(lowerRawPath, "%5c") || strings.Contains(lowerRawPath, "%00") {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "无效的回调路径", "無效的回呼路徑", "Invalid callback path", "無効なコールバックパスです", "Geçersiz geri çağırım yolu", "Đường dẫn callback không hợp lệ", "유효하지 않은 콜백 경로입니다", "Caminho de callback inválido", "Некорректный путь обратного вызова", "Ruta de devolución de llamada no válida", "Ungültiger Callback-Pfad", "Chemin de rappel invalide", "Jalur callback tidak valid", "เส้นทางเรียกกลับไม่ถูกต้อง", "Percorso di callback non valido", "Nieprawidłowa ścieżka wywołania zwrotnego", "مسار رد الاتصال غير صالح", "Неприпустимий шлях зворотного виклику", "נתיב callback לא תקין", "Laluan panggil balik tidak sah"))
	}
	u.RawPath = ""
	if !p.isRegisteredLoopbackOAuthTarget(portNum, u.Path) {
		return nil, fmt.Errorf("%s", i18n.T20For(l, "未找到对应的活跃 OAuth 授权回调端口，请重新发起授权", "未找到對應的活躍 OAuth 授權回呼連接埠，請重新發起授權", "No active OAuth callback target matches this port and path; please restart sign-in", "一致する有効な OAuth コールバック先が見つかりません。サインインをやり直してください", "Bu port ve yol ile eşleşen etkin OAuth geri çağırım hedefi bulunamadı; lütfen oturum açmayı yeniden başlatın", "Không tìm thấy đích callback OAuth đang hoạt động khớp với cổng và đường dẫn này; vui lòng bắt đầu đăng nhập lại", "이 포트 및 경로와 일치하는 활성 OAuth 콜백 대상을 찾을 수 없습니다. 로그인을 다시 시작해 주세요", "Nenhum destino de callback OAuth ativo corresponde a esta porta e caminho; reinicie o login", "Не найдена активная цель OAuth-колбэка для этого порта и пути; начните вход заново", "No hay ningún destino de devolución de llamada OAuth activo que coincida con este puerto y ruta; reinicia el inicio de sesión", "Kein aktives OAuth-Callback-Ziel für diesen Port und Pfad gefunden; bitte Anmeldung neu starten", "Aucune cible de rappel OAuth active ne correspond à ce port et à ce chemin ; veuillez relancer la connexion", "Tidak ada target callback OAuth aktif yang cocok dengan port dan jalur ini; silakan mulai ulang proses masuk", "ไม่พบปลายทาง OAuth callback ที่ใช้งานอยู่ซึ่งตรงกับพอร์ตและเส้นทางนี้ กรุณาเริ่มลงชื่อเข้าใช้อีกครั้ง", "Nessuna destinazione di callback OAuth attiva corrisponde a questa porta e percorso; riavvia l'accesso", "Żaden aktywny cel wywołania zwrotnego OAuth nie odpowiada temu portowi i ścieżce; rozpocznij logowanie ponownie", "لا يوجد هدف رد اتصال OAuth نشط يطابق هذا المنفذ والمسار؛ يرجى إعادة بدء تسجيل الدخول", "Жодна активна ціль зворотного виклику OAuth не відповідає цьому порту та шляху; почніть вхід знову", "אין יעד callback פעיל של OAuth התואם לפורט ולנתיב אלו; יש להתחיל את ההתחברות מחדש", "Tiada sasaran panggil balik OAuth aktif yang sepadan dengan port dan laluan ini; sila mulakan semula log masuk"))
	}
	// Normalize host to 127.0.0.1 so DNS cannot be abused.
	if host == "localhost" {
		u.Host = net.JoinHostPort("127.0.0.1", portStr)
	}
	return u, nil
}

func (p *Proxy) handleLoopbackOAuthCallbackForward(w http.ResponseWriter, r *http.Request) {
	uiLang := resolveRequestUILang(r)
	var req struct {
		CallbackURL string `json:"callbackUrl"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, i18n.T20For(uiLang, "无效的请求体", "無效的請求內容", "Invalid request body", "リクエストボディが無効です", "Geçersiz istek gövdesi", "Nội dung yêu cầu không hợp lệ", "유효하지 않은 요청 본문입니다", "Corpo da solicitação inválido", "Некорректное тело запроса", "Cuerpo de la solicitud no válido", "Ungültiger Anfragetext", "Corps de requête invalide", "Isi permintaan tidak valid", "เนื้อหาคำขอไม่ถูกต้อง", "Corpo della richiesta non valido", "Nieprawidłowa treść żądania", "نص الطلب غير صالح", "Неприпустиме тіло запиту", "גוף בקשה לא תקין", "Isi permintaan tidak sah"))
		return
	}
	target, err := p.validateLoopbackCallbackURLForLang(req.CallbackURL, r.Host, uiLang)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	fwdReq, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		writeRPCError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp, err := p.getOAuthLoopbackClient().Do(fwdReq)
	if err != nil {
		writeRPCError(w, http.StatusBadGateway, fmt.Sprintf(i18n.T20For(uiLang, "转发至本机 OAuth 监听端口失败: %v", "轉發至本機 OAuth 監聽連接埠失敗: %v", "Failed to forward to local OAuth listener: %v", "ローカル OAuth リスナーへの転送に失敗しました: %v", "Yerel OAuth dinleyicisine iletilemedi: %v", "Chuyển tiếp tới cổng lắng nghe OAuth cục bộ thất bại: %v", "로컬 OAuth 리스너로 전달하지 못했습니다: %v", "Falha ao encaminhar para o ouvinte OAuth local: %v", "Не удалось переслать запрос локальному OAuth-слушателю: %v", "No se pudo reenviar al oyente OAuth local: %v", "Weiterleitung an den lokalen OAuth-Listener fehlgeschlagen: %v", "Échec du transfert vers le port d'écoute OAuth local : %v", "Gagal meneruskan ke listener OAuth lokal: %v", "ส่งต่อไปยังพอร์ตรับฟัง OAuth ในเครื่องไม่สำเร็จ: %v", "Impossibile inoltrare al listener OAuth locale: %v", "Nie udało się przekazać do lokalnego nasłuchiwacza OAuth: %v", "فشل التوجيه إلى مستمع OAuth المحلي: %v", "Не вдалося переслати до локального слухача OAuth: %v", "ההעברה למאזין ה-OAuth המקומי נכשלה: %v", "Gagal memajukan ke pendengar OAuth setempat: %v"), err))
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 32*1024))
	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":         resp.StatusCode >= 200 && resp.StatusCode < 400,
		"statusCode": resp.StatusCode,
		"message": i18n.T20For(
			uiLang,
			"已将 OAuth 回调转发至电脑端监听端口，请刷新插件/MCP 登录状态",
			"已將 OAuth 回呼轉發至電腦端監聽連接埠，請重新整理外掛/MCP 登入狀態",
			"Forwarded OAuth callback to local listener; please refresh plugin/MCP sign-in status",
			"OAuth コールバックをPCのリスナーへ転送しました。プラグイン/MCP のログイン状態を更新してください",
			"OAuth geri çağırımı yerel dinleyiciye iletildi; lütfen eklenti/MCP oturum durumunu yenileyin",
			"Đã chuyển tiếp OAuth callback tới cổng cục bộ; vui lòng làm mới trạng thái đăng nhập plugin/MCP",
			"OAuth 콜백을 로컬 리스너로 전달했습니다. 플러그인/MCP 로그인 상태를 새로고침하세요",
			"Callback OAuth encaminhado ao ouvinte local; atualize o status de login do plugin/MCP",
			"OAuth-колбэк переслан локальному слушателю; обновите статус входа плагина/MCP",
			"Devolución de llamada OAuth reenviada al oyente local; actualiza el estado de inicio de sesión del plugin/MCP",
			"OAuth-Callback an den lokalen Listener weitergeleitet; bitte aktualisiere den Plugin-/MCP-Anmeldestatus",
			"Rappel OAuth transféré vers le port d'écoute local ; actualisez l'état de connexion du plugin/MCP",
			"Callback OAuth diteruskan ke listener lokal; segarkan status masuk plugin/MCP",
			"ส่งต่อการเรียกกลับ OAuth ไปยังพอร์ตรับฟังบนคอมพิวเตอร์แล้ว กรุณารีเฟรชสถานะการลงชื่อเข้าใช้ปลั๊กอิน/MCP",
			"Callback OAuth inoltrato al listener locale; aggiorna lo stato di accesso di plugin/MCP",
			"Przekazano wywołanie zwrotne OAuth do lokalnego nasłuchiwacza; odśwież status logowania wtyczki/MCP",
			"تم توجيه رد اتصال OAuth إلى المستمع المحلي؛ يرجى تحديث حالة تسجيل دخول الإضافة/MCP", "Зворотний виклик OAuth переслано до локального слухача; оновіть стан входу плагіна/MCP", "קריאת ה-callback של OAuth הועברה למאזין המקומי; נא לרענן את מצב ההתחברות של התוסף/MCP", "Panggil balik OAuth dimajukan ke pendengar setempat; sila muat semula status log masuk pemalam/MCP",
		),
	})
}
