package proxy

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"antigravity-mobile/internal/cockpit"
	"antigravity-mobile/internal/i18n"
)

// 斜杠命令。
//
// language_server 的 GetSlashCommands 返回桌面端 "/" 菜单的全部内容：系统命令（plan、goal……）
// 加所有可调用的技能（含用户自己安装的）。发送时把命令作为 items 里的一个 ContextScopeItem 条目：
//
//	{"item": {"slashCommand": {"info": {name, modelFacingText, type, definitionPath, ...}}}}
//
// 实测 language_server 会把它记进会话（显示文本自动生成为 "/name 用户输入"），模型也确实收到了
// modelFacingText。为了让客户端轻量且不能伪造注入文本，客户端只传 {"info":{"name":"plan"}}，
// 网关发送前用这里缓存的权威 info 替换（expandSlashCommands）。

const (
	slashCommandsTTL     = 2 * time.Minute
	slashCommandsTimeout = 6 * time.Second
)

// hiddenSlashCommands are desktop-oriented commands that make no sense on a phone.
var hiddenSlashCommands = map[string]bool{
	"schedule":           true, // 会话内临时定时器，非长期定时任务
	"ui-extension":       true,
	"plugin":             true,
	"migrate-workflows":  true,
	"agy-customizations": true,
	"antigravity-guide":  true,
	"conversations":      true, // Antigravity 2.35 内置程序化对话管理 API 技能，非手机交互斜杠命令
	"feedback":           true, // Antigravity 2.39 桌面端反馈弹窗命令，不发送消息给 Agent
}

// SlashCommandOption is one entry of the phone's "/" menu. modelFacingText is deliberately omitted
// (it can be 15 KB); the gateway re-attaches the authoritative info when the message is sent.
type SlashCommandOption struct {
	Name           string `json:"name"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	Icon           string `json:"icon,omitempty"`
	Kind           string `json:"kind"` // "system" | "skill"
	DefinitionPath string `json:"definitionPath,omitempty"`
	UsageCount     int    `json:"usageCount,omitempty"`
}

// SlashCommandsResponse is the response of /gateway/slash-commands.
type SlashCommandsResponse struct {
	Commands []SlashCommandOption `json:"commands"`
}

type slashCommandsSnapshotValue struct {
	options          []SlashCommandOption
	infoByName       map[string]json.RawMessage
	systemInfoByName map[string]json.RawMessage
	syntheticNames   map[string]bool
}

type slashCommandCache struct {
	mu               sync.Mutex
	fetchedAt        time.Time
	options          []SlashCommandOption
	infoByName       map[string]json.RawMessage // authoritative SlashCommandInfo per command name (hidden ones included)
	systemInfoByName map[string]json.RawMessage // visible upstream system commands (lowercased key) eligible for plain-text leading /cmd upgrade
	syntheticNames   map[string]bool            // gateway-synthesized menu entries absent from upstream GetSlashCommands
	flights          flightGroup[slashCommandsSnapshotValue]
}

func (c *slashCommandCache) fresh() bool {
	return c.infoByName != nil && time.Since(c.fetchedAt) < slashCommandsTTL
}

// upstreamSlashCommand mirrors one GetSlashCommands entry.
type upstreamSlashCommand struct {
	Info        json.RawMessage `json:"info"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
}

// buildSlashCommandTables turns the raw upstream commands into the visible menu and the info lookup.
func buildSlashCommandTables(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage) {
	options, infoByName, _, _ := buildSlashCommandTablesFull(raw)
	return options, infoByName
}

func buildSlashCommandTablesWithSystem(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage) {
	options, infoByName, systemInfoByName, _ := buildSlashCommandTablesFull(raw)
	return options, infoByName, systemInfoByName
}

func buildSlashCommandTablesFull(raw []upstreamSlashCommand) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, map[string]bool) {
	infoByName := map[string]json.RawMessage{}
	systemInfoByName := map[string]json.RawMessage{}
	syntheticNames := map[string]bool{}
	var options []SlashCommandOption
	for _, c := range raw {
		var info struct {
			Name           string `json:"name"`
			Type           string `json:"type"`
			Icon           string `json:"icon"`
			DefinitionPath string `json:"definitionPath"`
		}
		if err := json.Unmarshal(c.Info, &info); err != nil || info.Name == "" {
			continue
		}
		if _, dup := infoByName[info.Name]; dup {
			continue
		}
		infoByName[info.Name] = c.Info
		if hiddenSlashCommands[info.Name] {
			continue
		}
		kind := "system"
		if strings.Contains(info.Type, "SKILL") {
			kind = "skill"
		} else {
			systemInfoByName[strings.ToLower(info.Name)] = c.Info
		}
		title := c.Title
		if title == "" {
			title = info.Name
		}
		options = append(options, SlashCommandOption{
			Name:           info.Name,
			Title:          title,
			Description:    c.Description,
			Icon:           info.Icon,
			Kind:           kind,
			DefinitionPath: strings.TrimSpace(info.DefinitionPath),
		})
	}

	// 注入移动端首选动态多智能体工作流 (/workflow) 与旁路提问 (/btw) 快捷入口
	hasWorkflow := false
	hasBtw := false
	for _, opt := range options {
		if opt.Name == "workflow" {
			hasWorkflow = true
		} else if opt.Name == "btw" {
			hasBtw = true
		}
	}
	if !hasWorkflow {
		options = append(options, SlashCommandOption{
			Name:        "workflow",
			Title:       "Workflow",
			Description: "Orchestrate a Python multi-agent workflow for parallel staged tasks",
			Icon:        "point.3.connected.trianglepath.dotted",
			Kind:        "system",
		})
		infoByName["workflow"] = json.RawMessage(`{"name":"workflow","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"point.3.connected.trianglepath.dotted"}`)
		syntheticNames["workflow"] = true
	}
	if !hasBtw {
		options = append(options, SlashCommandOption{
			Name:        "btw",
			Title:       "Side Question",
			Description: "Ask a quick side question from current context without interrupting the main chat",
			Icon:        "chat_add_on",
			Kind:        "system",
		})
		infoByName["btw"] = json.RawMessage(`{"name":"btw","type":"SLASH_COMMAND_TYPE_SYSTEM","icon":"chat_add_on"}`)
		syntheticNames["btw"] = true
	}

	// 系统命令在前，技能在后；组内按名称排序，菜单稳定
	sort.SliceStable(options, func(i, j int) bool {
		if options[i].Kind != options[j].Kind {
			return options[i].Kind == "system"
		}
		return options[i].Name < options[j].Name
	})
	return options, infoByName, systemInfoByName, syntheticNames
}

// fetchSlashCommands queries GetSlashCommands, which requires a model in the cascade config.
func (p *Proxy) fetchSlashCommands(ctx context.Context, port int, token string) ([]upstreamSlashCommand, error) {
	enum, name := "MODEL_PLACEHOLDER_M318", "gemini-3.8-flash-high"
	if snap, live := liveModels.snapshot(); live {
		if id := snap.Defaults["gemini"]; id != "" {
			if e := liveModels.enumForID(id); e != "" {
				enum, name = e, id
			}
		}
	}
	cfg := applyModelToCascadeConfig(nil, enum, name)
	body, _ := json.Marshal(map[string]interface{}{"cascadeConfig": cfg})

	apiURL := p.upstreamURL(port, "/exa.language_server_pb.LanguageServerService/GetSlashCommands")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, apiURL, strings.NewReader(string(body)))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	if token != "" {
		req.Header.Set("x-codeium-csrf-token", token)
	}
	resp, err := p.mediumClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GetSlashCommands returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var parsed struct {
		Commands []upstreamSlashCommand `json:"commands"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, err
	}
	return parsed.Commands, nil
}

// slashCommandsSnapshot returns the cached menu and info table, refreshing when stale (or when force).
func (p *Proxy) slashCommandsSnapshot(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, error) {
	options, infoByName, _, _, err := p.slashCommandsSnapshotAll(ctx, force)
	return options, infoByName, err
}

func (p *Proxy) slashCommandsSnapshotFull(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, error) {
	options, infoByName, systemInfoByName, _, err := p.slashCommandsSnapshotAll(ctx, force)
	return options, infoByName, systemInfoByName, err
}

func (p *Proxy) slashCommandsSnapshotAll(ctx context.Context, force bool) ([]SlashCommandOption, map[string]json.RawMessage, map[string]json.RawMessage, map[string]bool, error) {
	p.slashCache.mu.Lock()
	cached := slashCommandsSnapshotValue{
		options:          p.slashCache.options,
		infoByName:       p.slashCache.infoByName,
		systemInfoByName: p.slashCache.systemInfoByName,
		syntheticNames:   p.slashCache.syntheticNames,
	}
	hasCached := p.slashCache.infoByName != nil
	isFresh := p.slashCache.fresh()
	p.slashCache.mu.Unlock()

	if !force && isFresh {
		return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil
	}
	port, token := p.ActiveUpstream()
	if port == 0 {
		if hasCached {
			return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil // 上游暂时不可用：继续用旧缓存
		}
		return nil, nil, nil, nil, fmt.Errorf("no active Antigravity upstream")
	}

	// Never hold p.slashCache.mu across upstream HTTP I/O: coalesce concurrent refreshes via
	// flightGroup.doCtx so fresh readers never block behind a slow force refresh and cancelled
	// callers return promptly without aborting sibling waiters.
	flightKey := fmt.Sprintf("slash:%d", port)
	val, err := p.slashCache.flights.doCtx(ctx, flightKey, func() (slashCommandsSnapshotValue, error) {
		fetchCtx, cancel := context.WithTimeout(context.Background(), slashCommandsTimeout)
		defer cancel()
		raw, fetchErr := p.fetchSlashCommands(fetchCtx, port, token)
		if fetchErr != nil {
			return slashCommandsSnapshotValue{}, fetchErr
		}
		opts, infoByName, sysInfoByName, synNames := buildSlashCommandTablesFull(raw)
		next := slashCommandsSnapshotValue{
			options:          opts,
			infoByName:       infoByName,
			systemInfoByName: sysInfoByName,
			syntheticNames:   synNames,
		}
		p.slashCache.mu.Lock()
		p.slashCache.options = next.options
		p.slashCache.infoByName = next.infoByName
		p.slashCache.systemInfoByName = next.systemInfoByName
		p.slashCache.syntheticNames = next.syntheticNames
		p.slashCache.fetchedAt = time.Now()
		p.slashCache.mu.Unlock()
		return next, nil
	})
	if err != nil {
		// If the caller's own context expired/cancelled, propagate that immediately.
		if ctx != nil && ctx.Err() != nil {
			return nil, nil, nil, nil, err
		}
		p.slashCache.mu.Lock()
		if p.slashCache.infoByName != nil {
			cached = slashCommandsSnapshotValue{
				options:          p.slashCache.options,
				infoByName:       p.slashCache.infoByName,
				systemInfoByName: p.slashCache.systemInfoByName,
				syntheticNames:   p.slashCache.syntheticNames,
			}
			hasCached = true
		}
		p.slashCache.mu.Unlock()
		if hasCached {
			slog.Warn("[Slash] refresh failed, serving cached commands", "err", err)
			return cached.options, cached.infoByName, cached.systemInfoByName, cached.syntheticNames, nil
		}
		return nil, nil, nil, nil, err
	}
	return val.options, val.infoByName, val.systemInfoByName, val.syntheticNames, nil
}

func localizeSlashCommandsForLang(options []SlashCommandOption, lang string) []SlashCommandOption {
	if len(options) == 0 {
		return []SlashCommandOption{}
	}
	l := i18n.ResolveLang(lang)
	out := make([]SlashCommandOption, len(options))
	copy(out, options)
	for i := range out {
		if out[i].Kind == "system" && out[i].DefinitionPath == "" {
			switch strings.ToLower(strings.TrimSpace(out[i].Name)) {
			case "workflow":
				out[i].Title = i18n.T20For(l, "工作流", "工作流", "Workflow", "ワークフロー", "İş Akışı", "Quy trình", "워크플로", "Fluxo de trabalho", "Рабочий процесс", "Flujo de trabajo", "Workflow", "Workflow", "Alur kerja", "เวิร์กโฟลว์", "Workflow", "Przepływ pracy", "سير العمل", "Робочий процес", "תהליך עבודה", "Aliran kerja")
				out[i].Description = i18n.T20For(l,
					"编排 Python 多智能体工作流，并行执行多阶段任务",
					"編排 Python 多智慧體工作流，並行執行多階段任務",
					"Orchestrate a Python multi-agent workflow for parallel staged tasks",
					"Python マルチエージェントワークフローで複数タスクを並列実行",
					"Paralel aşamalı görevler için Python çoklu ajan iş akışını orkestre et",
					"Điều phối quy trình đa tác nhân Python để chạy song song nhiều giai đoạn",
					"병렬 단계 작업을 위한 Python 멀티 에이전트 워크플로 오케스트레이션",
					"Orquestre um fluxo multiagente em Python para tarefas paralelas em etapas",
					"Оркестрация мультиагентного рабочего процесса на Python для параллельных поэтапных задач",
					"Orquesta un flujo multiagente en Python para tareas paralelas por etapas",
					"Python-Multi-Agent-Workflow für parallele, mehrstufige Aufgaben orchestrieren",
					"Orchestrer un workflow multi-agent Python pour des tâches parallèles par étapes",
					"Atur alur kerja multi-agen Python untuk tugas bertahap paralel",
					"จัดระเบียบเวิร์กโฟลว์มัลติเอเจนต์ Python สำหรับงานแบบขนานหลายขั้นตอน",
					"Orchestra un workflow multi-agente Python per attività parallele a fasi",
					"Orkiestruj wieloagentowy przepływ pracy w Pythonie dla równoległych zadań etapowych",
					"تنسيق سير عمل Python متعدد الوكلاء للمهام المتوازية المرحلية",
					"Оркеструйте багатоагентний робочий процес Python для паралельних поетапних завдань",
					"תזמור תהליך עבודה מרובה סוכנים ב-Python למשימות מקבילות בשלבים",
					"Orkestrasi aliran kerja berbilang ejen Python untuk tugasan berperingkat selari",
				)
			case "btw":
				out[i].Title = i18n.T20For(l, "旁路提问", "旁路提問", "Side Question", "サイド質問", "Yan Soru", "Hỏi nhanh nhánh phụ", "사이드 질문", "Pergunta Paralela", "Боковой вопрос", "Pregunta paralela", "Nebenfrage", "Question annexe", "Pertanyaan sampingan", "คำถามแยก", "Domanda a latere", "Pytanie poboczne", "سؤال جانبي", "Побічне запитання", "שאלת צד", "Soalan Sampingan")
				out[i].Description = i18n.T20For(l,
					"基于当前上下文分支快问，不打断主对话",
					"基於目前上下文分支快問，不中斷主對話",
					"Ask a quick side question from current context without interrupting the main chat",
					"現在のコンテキストからメイン会話を止めずに分岐質問",
					"Ana sohbeti bölmeden mevcut bağlamdan hızlı bir yan soru sor",
					"Hỏi nhanh theo ngữ cảnh hiện tại mà không làm gián đoạn cuộc trò chuyện chính",
					"현재 대화 흐름을 끊지 않고 현재 컨텍스트에서 빠르게 사이드 질문하기",
					"Faça uma pergunta rápida no contexto atual sem interromper a conversa principal",
					"Задайте быстрый побочный вопрос в текущем контексте, не прерывая основной чат",
					"Haz una pregunta rápida desde el contexto actual sin interrumpir el chat principal",
					"Eine kurze Nebenfrage im aktuellen Kontext stellen, ohne den Hauptchat zu unterbrechen",
					"Poser une question annexe dans le contexte actuel sans interrompre le chat principal",
					"Ajukan pertanyaan singkat dari konteks saat ini tanpa mengganggu chat utama",
					"ถามคำถามแยกสั้นๆ จากบริบทปัจจุบันโดยไม่ขัดจังหวะแชทหลัก",
					"Fai una rapida domanda a latere dal contesto attuale senza interrompere la chat principale",
					"Zadaj szybkie pytanie poboczne w bieżącym kontekście bez przerywania głównej rozmowy",
					"اطرح سؤالاً جانبياً سريعاً من السياق الحالي دون مقاطعة الدردشة الرئيسية",
					"Поставте швидке побічне запитання в поточному контексті, не перериваючи основний чат",
					"שאל שאלת צד מהירה מההקשר הנוכחי מבלי לקטוע את הצ׳אט הראשי",
					"Tanya soalan sampingan pantas daripada konteks semasa tanpa mengganggu sembang utama",
				)
			case "compact":
				out[i].Title = i18n.T20For(l, "压缩上下文", "壓縮上下文", out[i].Title, "コンテキスト圧縮", "Bağlamı Sıkıştır", "Nén ngữ cảnh", "컨텍스트 압축", "Compactar contexto", "Сжать контекст", "Compactar contexto", "Kontext komprimieren", "Compacter le contexte", "Padatkan konteks", "บีบอัดบริบท", "Compatta contesto", "Kompaktuj kontekst", "ضغط السياق", "Стиснути контекст", "דחיסת הקשר", "Padatkan konteks")
			case "plan":
				out[i].Title = i18n.T20For(l, "规划方案", "規劃方案", out[i].Title, "プラン作成", "Plan Oluştur", "Lập kế hoạch", "계획 수립", "Planejar", "Составить план", "Planificar", "Plan erstellen", "Planifier", "Buat rencana", "วางแผน", "Pianifica", "Zaplanuj", "وضع خطة", "Скласти план", "תכנון", "Rancang pelan")
			case "goal":
				out[i].Title = i18n.T20For(l, "持续目标", "持續目標", out[i].Title, "ゴール実行", "Hedef Yürüt", "Mục tiêu liên tục", "목표 실행", "Executar meta", "Выполнить цель", "Ejecutar objetivo", "Ziel verfolgen", "Exécuter l'objectif", "Jalankan target", "ดำเนินเป้าหมาย", "Obiettivo continuo", "Realizuj cel", "هدف مستمر", "Виконувати ціль", "מטרה מתמשכת", "Matlamat berterusan")
			case "boost":
				out[i].Title = i18n.T20For(l, "深度增强", "深度增強", out[i].Title, "ブースト", "Güçlendir", "Tăng cường sâu", "부스트", "Aprofundar", "Усилить", "Potenciar", "Vertiefen", "Renforcer", "Tingkatkan", "เพิ่มพลัง", "Potenzia", "Wzmocnij", "تعزيز عميق", "Підсилити", "חיזוק", "Tingkatkan")
			case "teamwork":
				out[i].Title = i18n.T20For(l, "团队协作", "團隊協作", out[i].Title, "チームワーク", "Ekip Çalışması", "Làm việc nhóm", "팀워크", "Trabalho em equipe", "Командная работа", "Trabajo en equipo", "Teamarbeit", "Travail d'équipe", "Kerja tim", "ทำงานเป็นทีม", "Lavoro di squadra", "Praca zespołowa", "العمل الجماعي", "Командна робота", "עבודת צוות", "Kerja berpasukan")
			case "grill-me":
				out[i].Title = i18n.T20For(l, "追问对齐", "追問對齊", out[i].Title, "要件ヒアリング", "Gereksinim Hizala", "Phỏng vấn làm rõ", "요구사항 정렬", "Alinhar requisitos", "Уточнить требования", "Alinear requisitos", "Anforderungen klären", "Affiner les besoins", "Selaraskan kebutuhan", "ซักถามให้ชัด", "Chiarisci requisiti", "Doprecyzuj wymagania", "مواءمة المتطلبات", "Уточнити вимоги", "חידוד דרישות", "Selaraskan keperluan")
			case "learn":
				out[i].Title = i18n.T20For(l, "沉淀经验", "沉澱經驗", out[i].Title, "学習ルール化", "Deneyimi Kaydet", "Lưu kinh nghiệm", "경험 학습", "Salvar aprendizado", "Сохранить опыт", "Guardar aprendizaje", "Erfahrung speichern", "Mémoriser", "Simpan pembelajaran", "บันทึกบทเรียน", "Salva esperienza", "Zapisz wnioski", "حفظ الخبرة", "Зберегти досвід", "שמירת לקחים", "Simpan pembelajaran")
			case "swarm":
				out[i].Title = i18n.T20For(l, "蜂群协作", "蜂群協作", out[i].Title, "スウォーム", "Sürü İş Birliği", "Cộng tác Swarm", "Swarm 협업", "Colaboração Swarm", "Работа в рое (Swarm)", "Colaboración Swarm", "Swarm-Zusammenarbeit", "Collaboration Swarm", "Kolaborasi Swarm", "การทำงานร่วมกันแบบ Swarm", "Collaborazione Swarm", "Współpraca Swarm", "تعاون Swarm", "Співпраця Swarm", "שיתוף פעולה Swarm", "Kolaborasi Swarm")
			case "browser":
				out[i].Title = i18n.T20For(l,
					"浏览器代理", "瀏覽器代理", "Browser Agent", "ブラウザエージェント",
					"Tarayıcı Ajanı", "Tác nhân trình duyệt", "브라우저 에이전트", "Agente de navegador",
					"Браузерный агент", "Agente de navegador", "Browser-Agent", "Agent navigateur",
					"Agen Browser", "เอเจนต์เบราว์เซอร์", "Agente browser", "Agent przeglądarki",
					"وكيل المتصفح", "Браузерний агент", "סוכן דפדפן", "Ejen Pelayar",
				)
				out[i].Description = i18n.T20For(l,
					"让 AI 操作电脑浏览器访问、点击或检查网页（非手机实时预览）",
					"讓 AI 操作電腦瀏覽器存取、點擊或檢查網頁（非手機即時預覽）",
					"Let the AI operate the desktop browser to inspect or test pages (not mobile live preview)",
					"AIがPCブラウザを操作してページ確認やテストを実行（モバイル即時プレビューとは別）",
					"AI'nın sayfaları incelemek veya test etmek için masaüstü tarayıcıyı kullanmasını sağlar",
					"Để AI điều khiển trình duyệt máy tính kiểm tra hoặc thử trang web (không phải xem trước trực tiếp)",
					"AI가 PC 브라우저를 조작해 웹페이지를 확인·테스트합니다 (모바일 실시간 미리보기와 별도)",
					"Permite que a IA opere o navegador do computador para inspecionar ou testar páginas",
					"Поручить ИИ управлять браузером на компьютере для проверки и тестирования страниц",
					"Permite que la IA opere el navegador del ordenador para inspeccionar o probar páginas",
					"Lässt die KI den Desktop-Browser zum Prüfen und Testen von Webseiten bedienen",
					"Permet à l'IA d'utiliser le navigateur de l'ordinateur pour inspecter ou tester des pages",
					"Minta AI mengoperasikan browser desktop untuk memeriksa atau menguji halaman web",
					"ให้ AI ควบคุมเบราว์เซอร์บนคอมพิวเตอร์เพื่อตรวจสอบหรือทดสอบหน้าเว็บ",
					"Consente all'IA di usare il browser desktop per ispezionare o testare pagine web",
					"Pozwala AI sterować przeglądarką na komputerze w celu sprawdzania lub testowania stron",
					"دع الذكاء الاصطناعي يتحكم في متصفح الكمبيوتر لفحص الصفحات أو اختبارها",
					"Дозволити ШІ керувати браузером на комп'ютері для перевірки чи тестування сторінок",
					"אפשר ל-AI להפעיל את דפדפן המחשב לבדיקת דפי אינטרנט (לא תצוגה מקדימה בנייד)",
					"Biarkan AI mengendalikan pelayar desktop untuk memeriksa atau menguji halaman web",
				)
			}
		}
	}
	return out
}

// HandleSlashCommands handles GET/POST /gateway/slash-commands.
func (p *Proxy) HandleSlashCommands(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	uiLang := resolveRequestUILang(r)
	options, _, err := p.slashCommandsSnapshot(r.Context(), r.URL.Query().Get("refresh") == "1")
	if err != nil {
		status := http.StatusBadGateway
		if strings.Contains(err.Error(), "no active") {
			status = http.StatusServiceUnavailable
		}
		writeJSONError(w, err.Error(), status)
		return
	}
	localized := localizeSlashCommandsForLang(options, uiLang)
	if usage := cockpit.GetSlashCommandUsageStats(); len(usage) > 0 {
		for i := range localized {
			if cnt := usage[strings.ToLower(strings.TrimSpace(localized[i].Name))]; cnt > 0 {
				localized[i].UsageCount = cnt
			}
		}
	}
	data, _ := json.Marshal(SlashCommandsResponse{Commands: localized})
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(data)
}

// extractSlashCommandItem inspects an items[] element for either camelCase ("slashCommand")
// or proto3 snake_case ("slash_command") slash-command payloads.
func extractSlashCommandItem(itemMap map[string]interface{}) (name string, inner map[string]interface{}, slash map[string]interface{}, isSlash bool, malformed bool) {
	inner, _ = itemMap["item"].(map[string]interface{})
	if inner == nil {
		return "", nil, nil, false, false
	}
	rawCamel, hasCamel := inner["slashCommand"]
	rawSnake, hasSnake := inner["slash_command"]
	if !hasCamel && !hasSnake {
		return "", inner, nil, false, false
	}
	if hasCamel && hasSnake {
		return "", inner, nil, true, true
	}
	raw := rawCamel
	if !hasCamel {
		raw = rawSnake
	}
	slash, ok := raw.(map[string]interface{})
	if !ok || slash == nil {
		return "", inner, nil, true, true
	}
	info, _ := slash["info"].(map[string]interface{})
	name, _ = info["name"].(string)
	return strings.TrimSpace(name), inner, slash, true, false
}

// slashCommandName extracts the command name from an items[] element, if it is a slash-command item.
func slashCommandName(itemMap map[string]interface{}) (name string, slash map[string]interface{}, ok bool) {
	name, _, slash, isSlash, _ := extractSlashCommandItem(itemMap)
	return name, slash, isSlash
}

// extractLeadingSlashCommand parses a leading "/<cmd>" token from plain user text.
// Only strict ASCII command tokens ([a-zA-Z0-9_-]+) followed by whitespace or end-of-string
// match, so Unix file paths (e.g. "/Users/foo") and mid-sentence mentions never match.
func extractLeadingSlashCommand(text string) (name string, rest string, ok bool) {
	trimmedLeft := strings.TrimLeft(text, " \t")
	if !strings.HasPrefix(trimmedLeft, "/") {
		return "", "", false
	}
	afterSlash := trimmedLeft[1:]
	if afterSlash == "" {
		return "", "", false
	}
	end := strings.IndexAny(afterSlash, " \t\n\r")
	var cand string
	if end == -1 {
		cand = afterSlash
		rest = ""
	} else {
		cand = afterSlash[:end]
		rest = afterSlash[end:]
	}
	if cand == "" {
		return "", "", false
	}
	for i := 0; i < len(cand); i++ {
		c := cand[i]
		isAlpha := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if !isAlpha && !isDigit && c != '-' && c != '_' {
			return "", "", false
		}
	}
	return strings.ToLower(cand), rest, true
}

// expandSlashCommands replaces every slash-command item's info with the authoritative one.
// When no structured slash-command item is present, it also upgrades plain-text messages
// starting with a known upstream system command (e.g. "/compact", "/plan ...") so older
// clients and manually typed system commands trigger native upstream behavior.
func (p *Proxy) expandSlashCommands(ctx context.Context, rawMap map[string]interface{}) (bool, error) {
	return p.expandSlashCommandsForLang(ctx, rawMap, i18n.GetLang())
}

func (p *Proxy) expandSlashCommandsForLang(ctx context.Context, rawMap map[string]interface{}, uiLang string) (bool, error) {
	uiLang = i18n.ResolveLang(uiLang)
	items, _ := rawMap["items"].([]interface{})
	hasSlash := false
	for _, it := range items {
		if m, ok := it.(map[string]interface{}); ok {
			if _, _, isSlash := slashCommandName(m); isSlash {
				hasSlash = true
				break
			}
		}
	}
	if !hasSlash {
		return p.upgradeLeadingPlainTextSystemSlash(ctx, rawMap, items)
	}

	_, infoByName, _, syntheticNames, err := p.slashCommandsSnapshotAll(ctx, false)
	if err != nil {
		return false, fmt.Errorf("%s: %w", i18n.T20For(uiLang, "斜杠命令列表不可用", "斜線指令清單不可用", "slash commands unavailable", "スラッシュコマンド一覧を利用できません", "eğik çizgi komutları kullanılamıyor", "Danh sách lệnh gạch chéo không khả dụng", "슬래시 명령 목록을 사용할 수 없어요", "Lista de comandos de barra indisponível", "Список слэш-команд недоступен", "Lista de comandos con barra no disponible", "Slash-Befehlsliste nicht verfügbar", "liste des commandes slash indisponible", "daftar perintah garis miring tidak tersedia", "รายการคำสั่ง Slash ไม่พร้อมใช้งาน", "elenco comandi slash non disponibile", "lista poleceń ukośnikowych jest niedostępna", "أوامر الشرطة المائلة غير متاحة", "список слеш-команд недоступний", "פקודות לוכסן אינן זמינות", "senarai perintah garis miring tidak tersedia"), err)
	}
	refreshed := false
	for idx, it := range items {
		m, ok := it.(map[string]interface{})
		if !ok {
			continue
		}
		name, inner, slash, isSlash, malformed := extractSlashCommandItem(m)
		if !isSlash {
			continue
		}
		if malformed {
			return false, fmt.Errorf("invalid_argument: malformed slash command item")
		}
		if name == "" {
			return false, fmt.Errorf("invalid_argument: slash command name is required")
		}
		lowerName := strings.ToLower(name)
		// Gateway-synthesized menu shortcuts (/btw, /workflow) do not exist in upstream GetSlashCommands:
		// - /btw creates a side-question branch and must go through /gateway/btw/start, never SendUserCascadeMessage.
		// - /workflow is a UI template shortcut; downgrade to plain text "/workflow" so LS never rejects it.
		if syntheticNames[name] || syntheticNames[lowerName] {
			switch lowerName {
			case "btw":
				return false, fmt.Errorf("invalid_argument: %s", i18n.T20For(
					uiLang,
					"/btw 为旁路提问命令，不能通过主对话发送，请单独使用旁路提问",
					"/btw 為旁路提問指令，無法透過主對話傳送，請單獨使用旁路提問",
					"/btw is a side-question command and must be sent via /gateway/btw/start instead of the main chat",
					"/btw はサイド質問コマンドのためメイン会話からは送信できません",
					"/btw bir yan soru komutudur ve ana sohbet yerine /gateway/btw/start üzerinden gönderilmelidir",
					"/btw là lệnh hỏi nhanh bên lề, hãy gửi qua /gateway/btw/start thay vì khung chat chính",
					"/btw는 사이드 질문 명령이므로 메인 대화 대신 /gateway/btw/start로 보내 주세요",
					"/btw é um comando de pergunta paralela e deve ser enviado via /gateway/btw/start em vez do chat principal",
					"/btw — это команда для бокового вопроса; её нужно отправлять через /gateway/btw/start, а не в основной чат",
					"/btw es un comando de pregunta paralela y debe enviarse mediante /gateway/btw/start en lugar del chat principal",
					"/btw ist ein Befehl für Nebenfragen und muss über /gateway/btw/start statt über den Hauptchat gesendet werden",
					"/btw est une commande de question annexe et doit être envoyée via /gateway/btw/start plutôt que dans le chat principal",
					"/btw adalah perintah pertanyaan sampingan dan harus dikirim melalui /gateway/btw/start, bukan chat utama",
					"/btw เป็นคำสั่งคำถามแยก และต้องส่งผ่าน /gateway/btw/start แทนแชทหลัก",
					"/btw è un comando per domande a latere e deve essere inviato tramite /gateway/btw/start invece della chat principale",
					"/btw to polecenie pytania pobocznego i należy je wysyłać przez /gateway/btw/start zamiast w głównym czacie",
					"الأمر /btw مخصص للأسئلة الجانبية ويجب إرساله عبر /gateway/btw/start بدلاً من الدردشة الرئيسية",
					"/btw — це команда для побічних запитань; її слід надсилати через /gateway/btw/start замість основного чату",
					"הפקודה /btw מיועדת לשאלות צד ויש לשלוח אותה דרך /gateway/btw/start במקום בצ׳אט הראשי",
					"/btw ialah perintah soalan sampingan dan mesti dihantar melalui /gateway/btw/start dan bukannya sembang utama",
				))
			case "workflow":
				items[idx] = map[string]interface{}{"text": "/workflow"}
				cockpit.RecordSlashCommandUsage("workflow")
				continue
			}
		}
		info, known := infoByName[name]
		if !known && !refreshed {
			// 刚装的技能：强制刷新一次再判断
			refreshed = true
			if _, fresh, _, freshSyn, rerr := p.slashCommandsSnapshotAll(ctx, true); rerr == nil {
				infoByName = fresh
				syntheticNames = freshSyn
				if syntheticNames[name] || syntheticNames[lowerName] {
					if lowerName == "btw" {
						return false, fmt.Errorf("invalid_argument: %s", i18n.T20For(
							uiLang,
							"/btw 为旁路提问命令，不能通过主对话发送，请单独使用旁路提问",
							"/btw 為旁路提問指令，無法透過主對話傳送，請單獨使用旁路提問",
							"/btw is a side-question command and must be sent via /gateway/btw/start instead of the main chat",
							"/btw はサイド質問コマンドのためメイン会話からは送信できません",
							"/btw bir yan soru komutudur ve ana sohbet yerine /gateway/btw/start üzerinden gönderilmelidir",
							"/btw là lệnh hỏi nhanh bên lề, hãy gửi qua /gateway/btw/start thay vì khung chat chính",
							"/btw는 사이드 질문 명령이므로 메인 대화 대신 /gateway/btw/start로 보내 주세요",
							"/btw é um comando de pergunta paralela e deve ser enviado via /gateway/btw/start em vez do chat principal",
							"/btw — это команда для бокового вопроса; её нужно отправлять через /gateway/btw/start, а не в основной чат",
							"/btw es un comando de pregunta paralela y debe enviarse mediante /gateway/btw/start en lugar del chat principal",
							"/btw ist ein Befehl für Nebenfragen und muss über /gateway/btw/start statt über den Hauptchat gesendet werden",
							"/btw est une commande de question annexe et doit être envoyée via /gateway/btw/start plutôt que dans le chat principal",
							"/btw adalah perintah pertanyaan sampingan dan harus dikirim melalui /gateway/btw/start, bukan chat utama",
							"/btw เป็นคำสั่งคำถามแยก และต้องส่งผ่าน /gateway/btw/start แทนแชทหลัก",
							"/btw è un comando per domande a latere e deve essere inviato tramite /gateway/btw/start invece della chat principale",
							"/btw to polecenie pytania pobocznego i należy je wysyłać przez /gateway/btw/start zamiast w głównym czacie",
							"الأمر /btw مخصص للأسئلة الجانبية ويجب إرساله عبر /gateway/btw/start بدلاً من الدردشة الرئيسية",
							"/btw — це команда для побічних запитань; її слід надсилати через /gateway/btw/start замість основного чату",
							"הפקודה /btw מיועדת לשאלות צד ויש לשלוח אותה דרך /gateway/btw/start במקום בצ׳אט הראשי",
							"/btw ialah perintah soalan sampingan dan mesti dihantar melalui /gateway/btw/start dan bukannya sembang utama",
						))
					}
					if lowerName == "workflow" {
						items[idx] = map[string]interface{}{"text": "/workflow"}
						cockpit.RecordSlashCommandUsage("workflow")
						continue
					}
				}
				info, known = infoByName[name]
			}
		}
		if !known {
			return false, fmt.Errorf("invalid_argument: unknown slash command: %s", name)
		}
		var decoded interface{}
		if err := json.Unmarshal(info, &decoded); err != nil {
			return false, err
		}
		slash["info"] = decoded
		inner["slashCommand"] = slash
		delete(inner, "slash_command")
		cockpit.RecordSlashCommandUsage(name)
	}
	rawMap["items"] = items
	return true, nil
}

// upgradeLeadingPlainTextSystemSlash upgrades a leading plain-text "/<system-cmd>"
// (such as "/compact" from older clients or manually typed "/plan ...") into a structured
// slashCommand item. Unknown commands, skills, paths, and upstream errors silently fall
// back to leaving the original plain text untouched.
func (p *Proxy) upgradeLeadingPlainTextSystemSlash(ctx context.Context, rawMap map[string]interface{}, items []interface{}) (bool, error) {
	if len(items) == 0 {
		return false, nil
	}
	textIdx := 0
	for textIdx < len(items) {
		if isTextBlockScopeItem(items[textIdx]) {
			textIdx++
			continue
		}
		if m, ok := items[textIdx].(map[string]interface{}); ok {
			if t, ok := m["text"].(string); ok && strings.TrimSpace(t) == "" {
				textIdx++
				continue
			}
		}
		break
	}
	if textIdx >= len(items) {
		return false, nil
	}
	firstMap, ok := items[textIdx].(map[string]interface{})
	if !ok {
		return false, nil
	}
	firstText, ok := firstMap["text"].(string)
	if !ok {
		return false, nil
	}
	cand, rest, matched := extractLeadingSlashCommand(firstText)
	if !matched {
		return false, nil
	}

	_, _, systemInfoByName, err := p.slashCommandsSnapshotFull(ctx, false)
	if err != nil || len(systemInfoByName) == 0 {
		return false, nil
	}
	info, known := systemInfoByName[cand]
	if !known {
		return false, nil
	}
	var decoded interface{}
	if err := json.Unmarshal(info, &decoded); err != nil {
		return false, nil
	}

	upgraded := make([]interface{}, 0, len(items)+1)
	upgraded = append(upgraded, map[string]interface{}{
		"item": map[string]interface{}{
			"slashCommand": map[string]interface{}{
				"info": decoded,
			},
		},
	})
	if textIdx > 0 {
		upgraded = append(upgraded, items[:textIdx]...)
	}
	if strings.TrimSpace(rest) != "" {
		prefix := ""
		if textIdx > 0 && !strings.HasPrefix(rest, " ") && !strings.HasPrefix(rest, "\n") {
			prefix = " "
		}
		upgraded = append(upgraded, map[string]interface{}{
			"text": prefix + rest,
		})
	}
	if textIdx+1 < len(items) {
		upgraded = append(upgraded, items[textIdx+1:]...)
	}
	rawMap["items"] = upgraded
	cockpit.RecordSlashCommandUsage(cand)
	slog.Info("[Slash] Upgraded leading plain-text system command", "command", cand)
	return true, nil
}
