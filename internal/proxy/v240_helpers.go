package proxy

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"antigravity-mobile/internal/i18n"
)

// ---------------------------------------------------------------------------
// Antigravity 2.40.0 Native Memory RPC bridge (List/Get/Put/DeleteNativeMemory)
// ---------------------------------------------------------------------------

var (
	nativeMemoryTopicSlugRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,95}$`)
	nativeMemoryScopeRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)
)

func isValidNativeMemoryScope(scope string) bool {
	scope = strings.TrimSpace(scope)
	if scope == "" || scope == "." || scope == ".." {
		return false
	}
	return nativeMemoryScopeRe.MatchString(scope)
}

type nativeMemoryFilePayload struct {
	Scope       string `json:"scope"`
	Path        string `json:"path"`
	Content     string `json:"content"`
	Etag        string `json:"etag"`
	Description string `json:"description"`
	Type        string `json:"type"`
	UpdatedAt   string `json:"updatedAt"`
}

func isValidNativeMemoryRelPath(rel string) bool {
	rel = strings.TrimSpace(rel)
	if rel == "preferences.md" {
		return true
	}
	if strings.HasPrefix(rel, "topics/") && strings.HasSuffix(rel, ".md") {
		slug := strings.TrimSuffix(strings.TrimPrefix(rel, "topics/"), ".md")
		return nativeMemoryTopicSlugRe.MatchString(slug)
	}
	return false
}

func normalizeNativeMemoryRelPath(raw, title string) string {
	rel := strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(raw)), "/")
	if isValidNativeMemoryRelPath(rel) {
		return rel
	}
	slug := strings.ToLower(strings.TrimSpace(sanitizeFileSlug(title)))
	var b strings.Builder
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	cleanSlug := strings.Trim(b.String(), "-_")
	if cleanSlug == "" {
		cleanSlug = "memory-note"
	}
	if len(cleanSlug) > 80 {
		cleanSlug = cleanSlug[:80]
	}
	return "topics/" + cleanSlug + ".md"
}

func nativeMemoryDisplayTitle(scope, relPath string) string {
	if relPath == "preferences.md" {
		if scope == "" || scope == "global" {
			return "Preferences"
		}
		return "Preferences (" + scope + ")"
	}
	base := strings.TrimSuffix(filepath.Base(relPath), ".md")
	if base == "" {
		base = relPath
	}
	if scope != "" && scope != "global" {
		return base + " (" + scope + ")"
	}
	return base
}

// ensureNativeMemoryFrontmatter guarantees PutNativeMemory's description constraint (10..200 chars)
// is satisfied without altering content that already provides a valid YAML frontmatter description.
func ensureNativeMemoryFrontmatter(content, title, fallbackDesc string) string {
	trimmed := strings.TrimSpace(content)
	if strings.HasPrefix(trimmed, "---\n") || strings.HasPrefix(trimmed, "---\r\n") {
		rest := trimmed[4:]
		if endIdx := strings.Index(rest, "\n---"); endIdx >= 0 {
			fm := rest[:endIdx]
			for _, line := range strings.Split(fm, "\n") {
				l := strings.TrimSpace(line)
				if strings.HasPrefix(strings.ToLower(l), "description:") {
					desc := strings.TrimSpace(strings.Trim(l[len("description:"):], `"'`))
					if len([]rune(desc)) >= 10 && len([]rune(desc)) <= 200 {
						return content
					}
				}
			}
		}
	}

	desc := strings.TrimSpace(fallbackDesc)
	if len([]rune(desc)) < 10 {
		for _, line := range strings.Split(trimmed, "\n") {
			l := strings.TrimSpace(strings.TrimLeft(line, "#-* "))
			if l != "" && !strings.HasPrefix(l, "---") {
				desc = l
				break
			}
		}
	}
	if len([]rune(desc)) < 10 {
		t := strings.TrimSpace(title)
		if t == "" {
			t = "User memory note"
		}
		desc = "Saved memory: " + t
	}
	for len([]rune(desc)) < 10 {
		desc += " memory"
	}
	descRunes := []rune(desc)
	if len(descRunes) > 180 {
		desc = string(descRunes[:180])
	}
	desc = strings.ReplaceAll(desc, "\n", " ")
	desc = strings.ReplaceAll(desc, `"`, `'`)
	return "---\ndescription: \"" + desc + "\"\ntype: reference\n---\n\n" + content
}

// listNativeMemoryEntries queries Antigravity 2.40.0+ ListNativeMemories and converts returned
// native memory files into MemoryEntry items merged into GET /gateway/memories.
// Fails open (nil, false) on older Antigravity builds without ListNativeMemories.
func (p *Proxy) listNativeMemoryEntries(ctx context.Context, home string) ([]MemoryEntry, bool) {
	if p == nil {
		return nil, false
	}
	if port, _ := p.ActiveUpstream(); port <= 0 {
		return nil, false
	}
	qctx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()

	body, status, err := p.callUpstreamRPC(qctx, "ListNativeMemories", map[string]interface{}{})
	if err != nil || status != http.StatusOK || len(body) == 0 {
		return nil, false
	}
	var root struct {
		Scopes     []string                  `json:"scopes"`
		Files      []nativeMemoryFilePayload `json:"files"`
		MemoryRoot string                    `json:"memoryRoot"`
		Enabled    bool                      `json:"enabled"`
	}
	if json.Unmarshal(body, &root) != nil {
		return nil, false
	}

	var out []MemoryEntry
	seen := make(map[string]bool)
	appendFile := func(f nativeMemoryFilePayload) {
		sc := strings.TrimSpace(f.Scope)
		rp := strings.TrimSpace(f.Path)
		if !isValidNativeMemoryScope(sc) || !isValidNativeMemoryRelPath(rp) {
			return
		}
		key := sc + "|" + rp
		if seen[key] {
			return
		}
		seen[key] = true
		fullPath := "native://" + sc + "/" + rp
		if root.MemoryRoot != "" {
			fullPath = filepath.Join(root.MemoryRoot, sc, filepath.FromSlash(rp))
		}
		out = append(out, MemoryEntry{
			ID:          "native:" + sc + ":" + rp,
			Title:       nativeMemoryDisplayTitle(sc, rp),
			Scope:       "memory",
			Path:        fullPath,
			Content:     f.Content,
			Editable:    true,
			Source:      "native",
			NativeScope: sc,
			NativePath:  rp,
			Etag:        f.Etag,
			Description: f.Description,
			MemoryType:  f.Type,
		})
	}

	maxScopes := len(root.Scopes)
	if maxScopes > 16 {
		maxScopes = 16
	}
	for _, sc := range root.Scopes[:maxScopes] {
		sc = strings.TrimSpace(sc)
		if !isValidNativeMemoryScope(sc) {
			continue
		}
		sctx, scancel := context.WithTimeout(ctx, 2*time.Second)
		sbody, sstatus, serr := p.callUpstreamRPC(sctx, "ListNativeMemories", map[string]interface{}{
			"scope":          sc,
			"includeContent": true,
		})
		scancel()
		if serr != nil || sstatus != http.StatusOK {
			continue
		}
		var sres struct {
			Files []nativeMemoryFilePayload `json:"files"`
		}
		if json.Unmarshal(sbody, &sres) == nil {
			for _, f := range sres.Files {
				if f.Scope == "" {
					f.Scope = sc
				}
				appendFile(f)
			}
		}
	}
	// Fallback in case a mock or future server returns files directly on the root ListNativeMemories call.
	for _, f := range root.Files {
		appendFile(f)
	}
	return out, root.Enabled
}

// parseNativeMemoryTarget detects whether a POST /gateway/memories request targets an Antigravity
// 2.40.0 Native Memory entry, returning (scope, relPath, true) when matched.
func (p *Proxy) parseNativeMemoryTarget(source, id, nativeScope, nativePath, targetPath, title, home string) (string, string, bool) {
	if strings.EqualFold(strings.TrimSpace(source), "native") || strings.TrimSpace(nativeScope) != "" || strings.TrimSpace(nativePath) != "" {
		sc := strings.TrimSpace(nativeScope)
		if sc == "" {
			sc = "global"
		}
		rp := normalizeNativeMemoryRelPath(nativePath, title)
		return sc, rp, true
	}
	if strings.HasPrefix(id, "native:") {
		parts := strings.SplitN(strings.TrimPrefix(id, "native:"), ":", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
		}
	}
	if strings.HasPrefix(targetPath, "native://") {
		rest := strings.TrimPrefix(targetPath, "native://")
		parts := strings.SplitN(rest, "/", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
			return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
		}
	}
	if targetPath != "" && home != "" {
		cleanTarget := filepath.Clean(targetPath)
		for _, agDir := range p.antigravityHomeCandidatesForHome(home) {
			memRoot := filepath.Clean(filepath.Join(agDir, "memory"))
			rel, err := filepath.Rel(memRoot, cleanTarget)
			if err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				slashRel := filepath.ToSlash(rel)
				parts := strings.SplitN(slashRel, "/", 2)
				if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && isValidNativeMemoryRelPath(parts[1]) {
					return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), true
				}
			}
		}
	}
	return "", "", false
}

// ---------------------------------------------------------------------------
// Antigravity 2.40.0 Project Archive / Unarchive (POST /gateway/projects/archive)
// ---------------------------------------------------------------------------

// HandleProjectArchive handles POST /gateway/projects/archive by bridging upstream
// LanguageServerService/SetProjectArchived and invalidating project/trajectory caches.
func (p *Proxy) HandleProjectArchive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		ID       string `json:"id"`
		Archived *bool  `json:"archived"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16*1024)).Decode(&req); err != nil {
		writeRPCError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}
	pid := strings.TrimSpace(req.ID)
	if pid == "" || pid == "outside-of-project" || strings.ContainsAny(pid, "\r\n\x00/\\") {
		writeRPCError(w, http.StatusBadRequest, "valid project id is required")
		return
	}
	archived := true
	if req.Archived != nil {
		archived = *req.Archived
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	body, status, err := p.callUpstreamRPC(ctx, "SetProjectArchived", map[string]interface{}{
		"id":       pid,
		"archived": archived,
	})
	if err != nil {
		writeRPCError(w, status, err.Error())
		return
	}
	if status != http.StatusOK {
		writeRPCError(w, status, extractConnectErrorMessage(body, "failed to update project archive state"))
		return
	}

	p.invalidateProjectsCache()
	p.invalidateAllTrajectories()

	writeJSONStatus(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"id":       pid,
		"archived": archived,
	})
}

// friendlyDictationError maps Antigravity 2.40.0+ StreamAudioTranscription error payloads
// (daily limit, transient rate limit, busy/concurrent session, auth expired) into localized user-facing messages.
func friendlyDictationError(uiLang, raw string) string {
	msg, _ := classifyDictationError(uiLang, raw)
	return msg
}

// classifyDictationError maps upstream StreamAudioTranscription errors into both a localized user-facing
// message and a stable machine-readable code so clients never misclassify localized messages as generic errors
// or confuse transient RESOURCE_EXHAUSTED bursts with daily quota exhaustion.
func classifyDictationError(uiLang, raw string) (string, string) {
	lower := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.Contains(lower, "tls_inspection"),
		strings.Contains(lower, "tls inspection"),
		strings.Contains(lower, "x509:"),
		strings.Contains(lower, "unknown authority"),
		strings.Contains(lower, "certificate signed by"),
		strings.Contains(lower, "proxy_refused"),
		strings.Contains(lower, "proxyconnect"),
		strings.Contains(lower, "http2_blocked"),
		strings.Contains(lower, "http/2") && strings.Contains(lower, "block"),
		strings.Contains(lower, "network_blocked"),
		(strings.Contains(lower, "tls:") && strings.Contains(lower, "handshake")):
		return i18n.T20For(uiLang,
			"当前网络代理或 TLS 流量审查拦截了语音听写连接，请检查代理放行或联系网络管理员。",
			"目前網路代理或 TLS 流量審查攔截了語音聽寫連線，請檢查代理放行或聯絡網路管理員。",
			"Your network proxy or TLS inspection blocked voice dictation. Check proxy rules or contact your admin.",
			"ネットワークのプロキシまたは TLS インスペクションにより音声入力がブロックされました。プロキシ設定または管理者にご確認ください。",
			"Ağ proxy'niz veya TLS incelemesi sesli dikteyi engelledi. Proxy kurallarını kontrol edin veya yöneticinize başvurun.",
			"Proxy mạng hoặc kiểm tra TLS đã chặn nhập liệu giọng nói. Hãy kiểm tra cấu hình proxy hoặc liên hệ quản trị viên.",
			"네트워크 프록시 또는 TLS 검사로 인해 음성 받아쓰기가 차단되었습니다. 프록시 설정을 확인하거나 관리자에게 문의하세요.",
			"O proxy de rede ou a inspeção TLS bloqueou o ditado por voz. Verifique o proxy ou fale com seu administrador.",
			"Сетевой прокси или инспекция TLS заблокировали голосовой ввод. Проверьте прокси или обратитесь к администратору.",
			"El proxy de red o la inspección TLS bloqueó el dictado por voz. Revisa el proxy o contacta con tu administrador.",
			"Dein Netzwerk-Proxy oder die TLS-Prüfung hat die Spracheingabe blockiert. Prüfe die Proxy-Regeln oder kontaktiere den Admin.",
			"Votre proxy réseau ou l'inspection TLS a bloqué la dictée vocale. Vérifiez le proxy ou contactez votre administrateur.",
			"Proxy jaringan atau inspeksi TLS memblokir dikte suara. Periksa aturan proxy atau hubungi admin Anda.",
			"พร็อกซีเครือข่ายหรือการตรวจสอบ TLS บล็อกการป้อนด้วยเสียง โปรดตรวจสอบพร็อกซีหรือติดต่อผู้ดูแลระบบ",
			"Il proxy di rete o l'ispezione TLS ha bloccato la dettatura vocale. Controlla il proxy o contatta l'amministratore.",
			"Serwer proxy lub inspekcja TLS zablokowały dyktowanie głosowe. Sprawdź ustawienia proxy lub skontaktuj się z administratorem.",
			"قام وكيل الشبكة أو فحص TLS بحظر الإملاء الصوتي. تحقق من إعدادات الوكيل أو تواصل مع المسؤول.",
			"Мережевий проксі або інспекція TLS заблокували голосове введення. Перевірте проксі або зверніться до адміністратора.",
			"שרת הפרוקסי או בדיקת TLS חסמו את ההכתבה הקולית. בדוק את הגדרות הפרוקסי או פנה למנהל המערכת.",
			"Proksi rangkaian atau pemeriksaan TLS menyekat imlak suara. Semak tetapan proksi atau hubungi pentadbir anda.",
		), "dictation_network_blocked"
	case strings.Contains(lower, "daily voice dictation limit"),
		strings.Contains(lower, "dictation limit"),
		strings.Contains(lower, "daily_quota"),
		(strings.Contains(lower, "resource_exhausted") && (strings.Contains(lower, "daily") || strings.Contains(lower, "today"))):
		return i18n.T20For(uiLang,
			"今日语音听写额度已达上限，请明天再试或检查账号配额。",
			"今日語音聽寫額度已達上限，請明天再試或檢查帳號配額。",
			"Daily voice dictation limit reached. Try again tomorrow or check your plan quota.",
			"本日の音声入力上限に達しました。明日お試しいただくか、プランの上限をご確認ください。",
			"Günlük sesli dikte sınırına ulaşıldı. Yarın tekrar deneyin veya plan kotanızı kontrol edin.",
			"Đã đạt giới hạn nhập liệu giọng nói hôm nay. Hãy thử lại vào ngày mai hoặc kiểm tra hạn mức gói.",
			"오늘 음성 받아쓰기 한도에 도달했습니다. 내일 다시 시도하거나 요금제 한도를 확인하세요.",
			"Limite diário de ditado por voz atingido. Tente amanhã ou verifique sua cota.",
			"Достигнут дневной лимит голосового ввода. Повторите завтра или проверьте квоту тарифа.",
			"Se alcanzó el límite diario de dictado por voz. Inténtalo mañana o revisa tu cuota.",
			"Tageslimit für Spracheingabe erreicht. Morgen erneut versuchen oder Tarifkontingent prüfen.",
			"Limite quotidienne de dictée vocale atteinte. Réessayez demain ou vérifiez votre quota.",
			"Batas harian dikte suara tercapai. Coba lagi besok atau periksa kuota paket Anda.",
			"ถึงขีดจำกัดการป้อนด้วยเสียงประจำวันแล้ว โปรดลองใหม่พรุ่งนี้หรือตรวจสอบโควตาของคุณ",
			"Limite giornaliero di dettatura vocale raggiunto. Riprova domani o controlla la quota.",
			"Osiągnięto dzienny limit dyktowania głosowego. Spróbuj jutro lub sprawdź limit planu.",
			"تم بلوغ الحد اليومي للإملاء الصوتي. حاول غدًا أو تحقق من حصة خطتك.",
			"Досягнуто денного ліміту голосового введення. Спробуйте завтра або перевірте квоту.",
			"הגעת למגבלה היומית של ההכתבה הקולית. נסה שוב מחר או בדוק את המכסה.",
			"Had harian imlak suara telah dicapai. Cuba lagi esok atau semak kuota pelan anda.",
		), "dictation_daily_limit"
	case strings.Contains(lower, "enterprise_quota"),
		strings.Contains(lower, "spend_limit"),
		strings.Contains(lower, "spend limit"),
		strings.Contains(lower, "quota exceeded"),
		(strings.Contains(lower, "resource_exhausted") && strings.Contains(lower, "quota")):
		return i18n.T20For(uiLang,
			"语音听写配额或消费上限已达上限，请稍后再试或联系管理员检查额度。",
			"語音聽寫配額或消費上限已達上限，請稍後再試或聯絡管理員檢查額度。",
			"Voice dictation quota or spend limit reached. Try again later or check your plan quota.",
			"音声入力のクォータまたは利用上限に達しました。しばらくしてからお試しいただくか、プランの上限をご確認ください。",
			"Sesli dikte kota veya harcama sınırına ulaşıldı. Daha sonra tekrar deneyin veya plan kotanızı kontrol edin.",
			"Đã đạt giới hạn hạn mức hoặc chi tiêu cho nhập liệu giọng nói. Hãy thử lại sau hoặc kiểm tra gói của bạn.",
			"음성 받아쓰기 할당량 또는 지출 한도에 도달했습니다. 나중에 다시 시도하거나 요금제 한도를 확인하세요.",
			"Limite de cota ou gasto do ditado por voz atingido. Tente mais tarde ou verifique sua cota.",
			"Достигнут лимит квоты или расходов голосового ввода. Повторите позже или проверьте квоту тарифа.",
			"Se alcanzó el límite de cuota o gasto del dictado por voz. Inténtalo más tarde o revisa tu cuota.",
			"Kontingent- oder Ausgabenlimit für Spracheingabe erreicht. Später erneut versuchen oder Tarifkontingent prüfen.",
			"Limite de quota ou de dépenses de dictée vocale atteinte. Réessayez plus tard ou vérifiez votre quota.",
			"Batas kuota atau pengeluaran dikte suara tercapai. Coba lagi nanti atau periksa kuota paket Anda.",
			"ถึงขีดจำกัดโควตาหรือวงเงินการป้อนด้วยเสียงแล้ว โปรดลองใหม่ภายหลังหรือตรวจสอบโควตาของคุณ",
			"Limite di quota o spesa della dettatura vocale raggiunto. Riprova più tardi o controlla la quota.",
			"Osiągnięto limit planu lub wydatków dla dyktowania głosowego. Spróbuj później lub sprawdź limit planu.",
			"تم بلوغ حد الحصة أو الإنفاق للإملاء الصوتي. حاول لاحقًا أو تحقق من حصة خطتك.",
			"Досягнуто ліміту квоти або витрат голосового введення. Спробуйте пізніше або перевірте квоту.",
			"הגעת למגבלת המכסה או ההוצאה של ההכתבה הקולית. נסה שוב מאוחר יותר או בדוק את המכסה.",
			"Had kuota atau perbelanjaan imlak suara telah dicapai. Cuba lagi kemudian atau semak kuota pelan anda.",
		), "dictation_daily_limit"
	case strings.Contains(lower, "resource_exhausted"),
		strings.Contains(lower, "rate limit"),
		strings.Contains(lower, "too many requests"),
		strings.Contains(lower, "high demand"),
		strings.Contains(lower, "overloaded"),
		strings.Contains(lower, "service_unavailable"),
		strings.Contains(lower, "temporarily busy"):
		return i18n.T20For(uiLang,
			"语音听写当前负载较高或触发频率限制，请稍候几秒重试。",
			"語音聽寫目前負載較高或觸發頻率限制，請稍候幾秒重試。",
			"Voice dictation is temporarily rate-limited or under high demand. Wait a few seconds and try again.",
			"音声入力が混雑しているかレート制限に達しています。数秒待ってから再試行してください。",
			"Sesli dikte şu anda yoğun veya hız sınırına takıldı. Birkaç saniye bekleyip tekrar deneyin.",
			"Nhập liệu giọng nói đang quá tải hoặc bị giới hạn tần suất. Hãy đợi vài giây rồi thử lại.",
			"음성 받아쓰기 수요가 많거나 요청 제한이 걸렸습니다. 몇 초 후 다시 시도해 주세요.",
			"O ditado por voz está com alta demanda ou limitado. Aguarde alguns segundos e tente novamente.",
			"Голосовой ввод перегружен или ограничен по частоте. Подождите несколько секунд и повторите.",
			"El dictado por voz tiene alta demanda o límite de frecuencia. Espera unos segundos y reintenta.",
			"Die Spracheingabe ist stark ausgelastet oder begrenzt. Bitte kurz warten und erneut versuchen.",
			"La dictée vocale subit une forte demande ou une limitation. Patientez quelques secondes puis réessayez.",
			"Dikte suara sedang padat atau dibatasi sementara. Tunggu beberapa detik lalu coba lagi.",
			"การป้อนด้วยเสียงมีการใช้งานหนาแน่นหรือถูกจำกัดชั่วคราว โปรดรอสักครู่แล้วลองใหม่",
			"La dettatura vocale è sotto forte carico o limitata. Attendi qualche secondo e riprova.",
			"Dyktowanie głosowe jest przeciążone lub ograniczone. Poczekaj kilka sekund i spróbuj ponownie.",
			"الإملاء الصوتي يشهد طلبًا مرتفعًا أو محدود مؤقتًا. انتظر بضع ثوانٍ ثم أعد المحاولة.",
			"Голосове введення перевантажене або тимчасово обмежене. Зачекайте кілька секунд і спробуйте знову.",
			"ההכתבה הקולית בעומס גבוה או מוגבלת זמנית. המתן מספר שניות ונסה שוב.",
			"Imlak suara mengalami permintaan tinggi atau dihadkan sementara. Tunggu beberapa saat dan cuba lagi.",
		), "dictation_rate_limited"
	case strings.Contains(lower, "unauthenticated"),
		strings.Contains(lower, "session expired"):
		return i18n.T20For(uiLang,
			"登录会话已过期，请重新登录后再使用语音听写。",
			"登入工作階段已過期，請重新登入後再使用語音聽寫。",
			"Your sign-in session expired. Sign in again to use voice dictation.",
			"サインインセッションの有効期限が切れました。再度サインインしてください。",
			"Oturumunuzun süresi doldu. Sesli dikte için tekrar giriş yapın.",
			"Phiên đăng nhập đã hết hạn. Vui lòng đăng nhập lại để dùng nhập liệu giọng nói.",
			"로그인 세션이 만료되었습니다. 음성 받아쓰기를 사용하려면 다시 로그인하세요.",
			"Sua sessão expirou. Faça login novamente para usar o ditado por voz.",
			"Сеанс входа истёк. Войдите снова, чтобы использовать голосовой ввод.",
			"Tu sesión expiró. Inicia sesión de nuevo para usar el dictado por voz.",
			"Deine Sitzung ist abgelaufen. Melde dich erneut für die Spracheingabe an.",
			"Votre session a expiré. Reconnectez-vous pour utiliser la dictée vocale.",
			"Sesi masuk Anda berakhir. Masuk kembali untuk menggunakan dikte suara.",
			"เซสชันการลงชื่อเข้าใช้หมดอายุแล้ว โปรดลงชื่อเข้าใช้อีกครั้ง",
			"La sessione è scaduta. Accedi di nuovo per usare la dettatura vocale.",
			"Sesja logowania wygasła. Zaloguj się ponownie, aby używać dyktowania.",
			"انتهت صلاحية جلسة تسجيل الدخول. سجّل الدخول مجددًا لاستخدام الإملاء الصوتي.",
			"Сеанс входу завершено. Увійдіть знову, щоб користуватися голосовим введенням.",
			"פג תוקף ההתחברות. התחבר מחדש כדי להשתמש בהכתבה קולית.",
			"Sesi log masuk anda tamat tempoh. Log masuk semula untuk guna imlak suara.",
		), "dictation_unauthenticated"
	case strings.Contains(lower, "already_exists"),
		strings.Contains(lower, "another session is active"):
		return i18n.T20For(uiLang,
			"语音听写暂时繁忙或已有其他听写会话运行中，请关闭后稍候重试。",
			"語音聽寫暫時忙碌或已有其他聽寫工作階段執行中，請關閉後稍候重試。",
			"Voice dictation is busy or another session is active. Close it and try again.",
			"音声入力がビジー状態か、別のセッションが実行中です。終了して再試行してください。",
			"Sesli dikte meşgul veya başka bir oturum etkin. Kapatıp tekrar deneyin.",
			"Nhập liệu giọng nói đang bận hoặc có phiên khác đang hoạt động. Hãy đóng và thử lại.",
			"음성 받아쓰기가 사용 중이거나 다른 세션이 활성 상태입니다. 닫고 다시 시도하세요.",
			"O ditado por voz está ocupado ou há outra sessão ativa. Feche-a e tente novamente.",
			"Голосовой ввод занят или активен другой сеанс. Закройте его и повторите.",
			"El dictado por voz está ocupado o hay otra sesión activa. Ciérrala e inténtalo de nuevo.",
			"Die Spracheingabe ist ausgelastet oder eine andere Sitzung ist aktiv. Bitte schließen und erneut versuchen.",
			"La dictée vocale est occupée ou une autre session est active. Fermez-la et réessayez.",
			"Dikte suara sedang sibuk atau ada sesi lain aktif. Tutup lalu coba lagi.",
			"การป้อนด้วยเสียงกำลังไม่ว่างหรือมีเซสชันอื่นทำงานอยู่ โปรดปิดแล้วลองใหม่",
			"La dettatura vocale è occupata o un'altra sessione è attiva. Chiudila e riprova.",
			"Dyktowanie głosowe jest zajęte lub inna sesja jest aktywna. Zamknij ją i spróbuj ponownie.",
			"الإملاء الصوتي مشغول أو توجد جلسة أخرى نشطة. أغلقها ثم أعد المحاولة.",
			"Голосове введення зайняте або активний інший сеанс. Закрийте його та спробуйте знову.",
			"ההכתבה הקולית עמוסה או שיש הפעלה אחרת פעילה. סגור אותה ונסה שוב.",
			"Imlak suara sedang sibuk atau sesi lain aktif. Tutup dan cuba lagi.",
		), "dictation_busy"
	default:
		return raw, ""
	}
}

