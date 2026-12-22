package proxy

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"

	"antigravity-mobile/internal/i18n"
)

// Localization of server-sent display text. The language server returns quota groups,
// plan notices and upgrade hints as English strings inside unary JSON RPC responses, so
// they never appear in main.js. They are translated here, in the gateway, before the
// browser sees them.
//
// Only an allowlist of RPCs and display-only JSON fields are touched, and a value is
// replaced only when it matches a known phrase/pattern, so conversation content and
// anything the workbench uses as a key or parses is never rewritten. In particular NOT
// translated: model labels ("Gemini 3.1 Pro (High)"), group "name" ("Recommended" is looked
// up by name in the model selector - translating it broke the Models page and account
// menu), and userTier upgradeSubscriptionText/upgradeButtonText (fed into 429 handling).

// Only the quota summary is translated. GetUserStatus / GetCascadeModelConfigData feed the
// workbench's userStatus state (account menu, model selector, auth redirect); rewriting
// them broke the account button and the Models page, so they are passed through verbatim.
var l10nRPCSuffixes = []string{"/RetrieveUserQuotaSummary"}

// l10nDisabled reports whether the MGY_L10N_DISABLE kill switch covers part ("rpc" or
// "bundle"); the value "all" (or any other non-empty value) disables both.
func l10nDisabled(part string) bool {
	v := os.Getenv("MGY_L10N_DISABLE")
	return v != "" && (v == part || v == "all" || (v != "rpc" && v != "bundle"))
}

func isL10nRPCPath(path string) bool {
	if l10nDisabled("rpc") {
		return false
	}
	for _, s := range l10nRPCSuffixes {
		if strings.HasSuffix(path, s) {
			return true
		}
	}
	return false
}

var reRPCTextField = regexp.MustCompile(`("(?:displayName|description|tagTitle|tagDescription)"\s*:\s*")((?:[^"\\]|\\.)*)(")`)

var l10nRPCExact = map[string]string{
	"Gemini Models":             "Gemini 模型群",
	"Claude and GPT models":     "Claude 与 GPT 模型群",
	"Third-Party Models":        "第三方模型",
	"Weekly Limit Remaining":    "每周剩余额度",
	"Daily Limit Remaining":     "每日剩余额度",
	"Five Hour Limit Remaining": "5小时剩余额度",
	"Pay-as-you-go":             "按量计费",
	"Notice":                    "提示",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分组内的模型共享每周额度与 5 小时额度。额度按 Token 成本等比例消耗，因此任务越短或使用越经济的模型，额度可用越久。5 小时额度用于平滑整体需求、在所有用户间公平分配全球算力，而每周额度则与您的个人套餐直接挂钩。",
}

var (
	reQuotaUsed    = regexp.MustCompile(`^You have used (some|all) of your (weekly|daily|5-hour) limit, it will fully refresh in (.+)\.$`)
	reDailyRefresh = regexp.MustCompile(`^Your daily limit refreshes in (.+)\.$`)
	reQuotaGroup   = regexp.MustCompile(`^Models within this group: (.+)$`)
	reModelAvail   = regexp.MustCompile(`^(.+) is now available on paid Pro and Ultra plans\. Third-party model access will no longer be available on your current plan starting on (.+)\.$`)
	reModelRemove  = regexp.MustCompile(`^(.+) will be removed from Antigravity on (.+)\.$`)
	reEnDate       = regexp.MustCompile(`^([A-Z][a-z]+) (\d{1,2}), (\d{4})$`)
	reDurUnit      = regexp.MustCompile(`(\d+) (day|hour|minute|second)s?`)
)

var enMonths = map[string]string{
	"January": "1", "February": "2", "March": "3", "April": "4", "May": "5", "June": "6",
	"July": "7", "August": "8", "September": "9", "October": "10", "November": "11", "December": "12",
}

var zhDurUnit = map[string]string{"day": "天", "hour": "小时", "minute": "分钟", "second": "秒"}

// zhDuration turns "3 days, 17 hours" into "3 天 17 小时".
func zhDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + zhDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func zhDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := enMonths[m[1]]; ok {
			return m[3] + " 年 " + mon + " 月 " + m[2] + " 日"
		}
	}
	return s
}

// translateRPCText returns the translation of one display string, or ("", false).
func translateRPCText(s string) (string, bool) {
	if zh, ok := l10nRPCExact[s]; ok {
		return zh, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "部分", "all": "全部"}[m[1]]
		kind := map[string]string{"weekly": "每周", "daily": "每日", "5-hour": "5 小时"}[m[2]]
		return "您已使用" + amount + " " + kind + "额度，将在 " + zhDuration(m[3]) + " 后完全刷新。", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "您的每日额度将在 " + zhDuration(m[1]) + " 后刷新。", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "该分组包含的模型：" + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " 现已面向付费 Pro 和 Ultra 套餐开放。自 " + zhDate(m[2]) + "起，您当前的套餐将无法再使用第三方模型。", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " 将于 " + zhDate(m[2]) + "从 Antigravity 中移除。", true
	}
	return "", false
}

var l10nRPCExactJa = map[string]string{
	"Gemini Models":             "Gemini モデル",
	"Claude and GPT models":     "Claude・GPT モデル",
	"Third-Party Models":        "サードパーティ モデル",
	"Weekly Limit Remaining":    "週間残りクォータ",
	"Daily Limit Remaining":     "1日あたりの残り枠",
	"Five Hour Limit Remaining": "5時間残りクォータ",
	"Pay-as-you-go":             "従量課金",
	"Notice":                    "お知らせ",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "各グループ内のモデルは週間枠と 5 時間枠を共有します。クォータはトークンコストに応じて消費されるため、短いタスクや軽量モデルを使うほど長持ちします。5 時間枠は全体の需要を平準化するためのもので、週間枠はご利用プランに直接紐づきます。",
}

var jaDurUnit = map[string]string{"day": "日", "hour": "時間", "minute": "分", "second": "秒"}

func jaDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + jaDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func jaDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := enMonths[m[1]]; ok {
			return m[3] + "年" + mon + "月" + m[2] + "日"
		}
	}
	return s
}

func translateRPCTextJa(s string) (string, bool) {
	if ja, ok := l10nRPCExactJa[s]; ok {
		return ja, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "一部", "all": "すべて"}[m[1]]
		kind := map[string]string{"weekly": "週間", "daily": "1日", "5-hour": "5時間"}[m[2]]
		return kind + "枠の" + amount + "を使用しました。" + jaDuration(m[3]) + "後に完全リセットされます。", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "1日の上限は、あと" + jaDuration(m[1]) + "で更新されます。", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "このグループのモデル：" + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " は有料 Pro / Ultra プランで利用可能になりました。" + jaDate(m[2]) + "以降、現在のプランではサードパーティモデルを利用できなくなります。", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " は " + jaDate(m[2]) + "に Antigravity から削除されます。", true
	}
	return "", false
}

var l10nRPCExactZhHant = map[string]string{
	"Gemini Models":             "Gemini 模型群",
	"Claude and GPT models":     "Claude 與 GPT 模型群",
	"Third-Party Models":        "第三方模型",
	"Weekly Limit Remaining":    "每週剩餘額度",
	"Daily Limit Remaining":     "每日剩餘額度",
	"Five Hour Limit Remaining": "5 小時剩餘額度",
	"Pay-as-you-go":             "隨用隨付",
	"Notice":                    "提示",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分組內的模型共享每週額度與 5 小時額度。額度按 Token 成本等比例消耗，因此任務越短或使用越經濟的模型，額度可用越久。5 小時額度用於平滑整體需求、在所有使用者間公平分配全球算力，而每週額度則與您的個人方案直接掛鉤。",
}

var zhHantDurUnit = map[string]string{"day": "天", "hour": "小時", "minute": "分鐘", "second": "秒"}

func zhHantDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + zhHantDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func translateRPCTextZhHant(s string) (string, bool) {
	if zhHant, ok := l10nRPCExactZhHant[s]; ok {
		return zhHant, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "部分", "all": "全部"}[m[1]]
		kind := map[string]string{"weekly": "每週", "daily": "每日", "5-hour": "5 小時"}[m[2]]
		return "您已使用" + amount + " " + kind + "額度，將在 " + zhHantDuration(m[3]) + " 後完全重新整理。", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "您的每日額度將於 " + zhHantDuration(m[1]) + " 後重新整理。", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "該分組包含的模型：" + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " 現已開放給付費 Pro 與 Ultra 方案。自 " + zhDate(m[2]) + "起，您目前的方案將無法再使用第三方模型。", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " 將於 " + zhDate(m[2]) + "從 Antigravity 移除。", true
	}
	return "", false
}

var l10nRPCExactTr = map[string]string{
	"Gemini Models":             "Gemini Modelleri",
	"Claude and GPT models":     "Claude ve GPT modelleri",
	"Third-Party Models":        "Üçüncü Taraf Modeller",
	"Weekly Limit Remaining":    "Kalan Haftalık Limit",
	"Daily Limit Remaining":     "Kalan Günlük Limit",
	"Five Hour Limit Remaining": "Kalan 5 Saatlik Limit",
	"Pay-as-you-go":             "Kullandıkça öde",
	"Notice":                    "Bildirim",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Her gruptaki modeller haftalık ve 5 saatlik limiti paylaşır. Kota, token maliyetiyle orantılı olarak tüketilir; bu nedenle daha kısa görevler veya daha ekonomik modellerle limitleriniz daha uzun süre dayanır. 5 saatlik limit küresel kapasiteyi tüm kullanıcılar arasında adil dağıtmak için toplam talebi dengeler; haftalık limitiniz ise doğrudan kişisel planınıza bağlıdır.",
}

var trMonths = map[string]string{
	"January": "Ocak", "February": "Şubat", "March": "Mart", "April": "Nisan", "May": "Mayıs", "June": "Haziran",
	"July": "Temmuz", "August": "Ağustos", "September": "Eylül", "October": "Ekim", "November": "Kasım", "December": "Aralık",
}

var trDurUnit = map[string]string{"day": "gün", "hour": "saat", "minute": "dakika", "second": "saniye"}

func trDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + trDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func trDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := trMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextTr(s string) (string, bool) {
	if tr, ok := l10nRPCExactTr[s]; ok {
		return tr, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "bir kısmını", "all": "tamamını"}[m[1]]
		kind := map[string]string{"weekly": "Haftalık", "daily": "Günlük", "5-hour": "5 saatlik"}[m[2]]
		return kind + " limitinizin " + amount + " kullandınız, " + trDuration(m[3]) + " içinde tamamen yenilenecek.", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Günlük limitiniz " + trDuration(m[1]) + " içinde yenilenir.", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Bu gruptaki modeller: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " artık ücretli Pro ve Ultra planlarında kullanılabilir. " + trDate(m[2]) + " tarihinden itibaren mevcut planınızda üçüncü taraf model erişimi sona erecektir.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + ", " + trDate(m[2]) + " tarihinde Antigravity'den kaldırılacaktır.", true
	}
	return "", false
}

var l10nRPCExactVi = map[string]string{
	"Gemini Models":             "Mô hình Gemini",
	"Claude and GPT models":     "Mô hình Claude và GPT",
	"Third-Party Models":        "Mô hình bên thứ ba",
	"Weekly Limit Remaining":    "Hạn mức tuần còn lại",
	"Daily Limit Remaining":     "Giới hạn hàng ngày còn lại",
	"Five Hour Limit Remaining": "Hạn mức 5 giờ còn lại",
	"Pay-as-you-go":             "Trả tiền theo mức dùng",
	"Notice":                    "Thông báo",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Trong mỗi nhóm, các mô hình dùng chung hạn mức hàng tuần và hạn mức 5 giờ. Hạn mức tiêu thụ tỷ lệ thuận với chi phí token, vì vậy tác vụ ngắn hơn hoặc mô hình tiết kiệm hơn sẽ dùng được lâu hơn. Hạn mức 5 giờ giúp cân bằng tải toàn cầu công bằng cho mọi người dùng, còn hạn mức hàng tuần gắn trực tiếp với gói cá nhân của bạn.",
}

var viDurUnit = map[string]string{"day": "ngày", "hour": "giờ", "minute": "phút", "second": "giây"}

func viDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + viDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func viDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := enMonths[m[1]]; ok {
			return m[2] + "/" + mon + "/" + m[3]
		}
	}
	return s
}

func translateRPCTextVi(s string) (string, bool) {
	if v, ok := l10nRPCExactVi[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "một phần", "all": "toàn bộ"}[m[1]]
		kind := map[string]string{"weekly": "hàng tuần", "daily": "hàng ngày", "5-hour": "5 giờ"}[m[2]]
		return "Bạn đã dùng " + amount + " hạn mức " + kind + ", sẽ đặt lại hoàn toàn sau " + viDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Hạn mức hàng ngày của bạn sẽ được làm mới sau " + viDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Các mô hình trong nhóm này: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " hiện đã có trên các gói Pro và Ultra trả phí. Từ ngày " + viDate(m[2]) + ", gói hiện tại của bạn sẽ không còn quyền truy cập mô hình bên thứ ba.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " sẽ bị gỡ khỏi Antigravity vào ngày " + viDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactKo = map[string]string{
	"Gemini Models":             "Gemini 모델",
	"Claude and GPT models":     "Claude 및 GPT 모델",
	"Third-Party Models":        "서드파티 모델",
	"Weekly Limit Remaining":    "남은 주간 한도",
	"Daily Limit Remaining":     "남은 일일 한도",
	"Five Hour Limit Remaining": "남은 5시간 한도",
	"Pay-as-you-go":             "종량제",
	"Notice":                    "안내",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "각 그룹 내 모델은 주간 한도와 5시간 한도를 공유해요. 할당량은 토큰 비용에 비례해 소모되므로 짧은 작업이나 비용 효율적인 모델을 사용하면 더 오래 사용할 수 있어요. 5시간 한도는 전 세계 사용자에게 용량을 공정하게 배분하기 위한 것이며, 주간 한도는 개인 플랜에 직접 연동돼요.",
}

var koDurUnit = map[string]string{"day": "일", "hour": "시간", "minute": "분", "second": "초"}

func koDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + koDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func koDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := enMonths[m[1]]; ok {
			return m[3] + "년 " + mon + "월 " + m[2] + "일"
		}
	}
	return s
}

func translateRPCTextKo(s string) (string, bool) {
	if v, ok := l10nRPCExactKo[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		kind := map[string]string{"weekly": "주간", "daily": "일일", "5-hour": "5시간"}[m[2]]
		usage := kind + " 한도의 일부를 사용했어요. "
		if m[1] == "all" {
			usage = kind + " 한도를 모두 사용했어요. "
		}
		return usage + koDuration(m[3]) + " 후 완전히 초기화돼요.", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "일일 한도는 " + koDuration(m[1]) + " 후 초기화돼요.", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "이 그룹의 모델: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " 모델은 이제 유료 Pro 및 Ultra 플랜에서 사용할 수 있어요. " + koDate(m[2]) + "부터 현재 플랜에서는 서드파티 모델에 액세스할 수 없어요.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " 모델은 " + koDate(m[2]) + "에 Antigravity에서 제거돼요.", true
	}
	return "", false
}

var l10nRPCExactPtBR = map[string]string{
	"Gemini Models":             "Modelos Gemini",
	"Claude and GPT models":     "Modelos Claude e GPT",
	"Third-Party Models":        "Modelos de terceiros",
	"Weekly Limit Remaining":    "Limite semanal restante",
	"Daily Limit Remaining":     "Limite diário restante",
	"Five Hour Limit Remaining": "Limite de 5 horas restante",
	"Pay-as-you-go":             "Pagamento por uso",
	"Notice":                    "Aviso",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Em cada grupo, os modelos compartilham um limite semanal e um limite de 5 horas. A cota é consumida proporcionalmente ao custo dos tokens; tarefas mais curtas ou modelos mais econômicos fazem o limite durar mais. O limite de 5 horas equilibra a demanda global entre todos os usuários, enquanto o limite semanal está ligado diretamente ao seu plano.",
}

var ptMonths = map[string]string{
	"January": "janeiro", "February": "fevereiro", "March": "março", "April": "abril", "May": "maio", "June": "junho",
	"July": "julho", "August": "agosto", "September": "setembro", "October": "outubro", "November": "novembro", "December": "dezembro",
}

var ptDurUnit = map[string]string{"day": "dia(s)", "hour": "h", "minute": "min", "second": "s"}

func ptDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		if sub[2] == "day" {
			if sub[1] == "1" {
				return "1 dia"
			}
			return sub[1] + " dias"
		}
		return sub[1] + ptDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func ptDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := ptMonths[m[1]]; ok {
			return m[2] + " de " + mon + " de " + m[3]
		}
	}
	return s
}

func translateRPCTextPtBR(s string) (string, bool) {
	if v, ok := l10nRPCExactPtBR[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "parte do", "all": "todo o"}[m[1]]
		kind := map[string]string{"weekly": "limite semanal", "daily": "limite diário", "5-hour": "limite de 5 horas"}[m[2]]
		return "Você usou " + amount + " " + kind + "; ele será renovado totalmente em " + ptDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Seu limite diário será renovado em " + ptDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modelos neste grupo: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " agora está disponível nos planos pagos Pro e Ultra. A partir de " + ptDate(m[2]) + ", seu plano atual deixará de ter acesso a modelos de terceiros.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " será removido do Antigravity em " + ptDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactRu = map[string]string{
	"Gemini Models":             "Модели Gemini",
	"Claude and GPT models":     "Модели Claude и GPT",
	"Third-Party Models":        "Сторонние модели",
	"Weekly Limit Remaining":    "Остаток недельного лимита",
	"Daily Limit Remaining":     "Остаток дневного лимита",
	"Five Hour Limit Remaining": "Остаток 5-часового лимита",
	"Pay-as-you-go":             "Оплата по мере использования",
	"Notice":                    "Уведомление",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Внутри каждой группы модели делят общий недельный и 5-часовой лимит. Квота расходуется пропорционально стоимости токенов, поэтому более короткие задачи или более экономичные модели позволяют расходовать лимит медленнее. 5-часовой лимит сглаживает общую нагрузку для справедливого распределения глобальных ресурсов, а недельный лимит напрямую зависит от вашего тарифа.",
}

var ruMonths = map[string]string{
	"January": "января", "February": "февраля", "March": "марта", "April": "апреля", "May": "мая", "June": "июня",
	"July": "июля", "August": "августа", "September": "сентября", "October": "октября", "November": "ноября", "December": "декабря",
}

func ruPlural(n int, one, few, many string) string {
	n100 := n % 100
	n10 := n % 10
	if n100 >= 11 && n100 <= 19 {
		return many
	}
	switch n10 {
	case 1:
		return one
	case 2, 3, 4:
		return few
	default:
		return many
	}
}

func ruDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			return sub[1] + " " + ruPlural(n, "день", "дня", "дней")
		case "hour":
			return sub[1] + " " + ruPlural(n, "час", "часа", "часов")
		case "minute":
			return sub[1] + " " + ruPlural(n, "минуту", "минуты", "минут")
		case "second":
			return sub[1] + " " + ruPlural(n, "секунду", "секунды", "секунд")
		default:
			return m
		}
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func ruDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := ruMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3] + " г."
		}
	}
	return s
}

func translateRPCTextRu(s string) (string, bool) {
	if v, ok := l10nRPCExactRu[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "недельный лимит", "daily": "дневной лимит", "5-hour": "5-часовой лимит"}[m[2]]
			usage = "Вы исчерпали весь " + kind
		} else {
			kind := map[string]string{"weekly": "недельного лимита", "daily": "дневного лимита", "5-hour": "5-часового лимита"}[m[2]]
			usage = "Вы использовали часть " + kind
		}
		return usage + "; он полностью обновится через " + ruDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Ваш дневной лимит обновится через " + ruDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Модели в этой группе: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " теперь доступна на платных тарифах Pro и Ultra. С " + ruDate(m[2]) + " доступ к сторонним моделям на вашем текущем тарифе будет прекращён.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " будет удалена из Antigravity " + ruDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactEs = map[string]string{
	"Gemini Models":             "Modelos Gemini",
	"Claude and GPT models":     "Modelos Claude y GPT",
	"Third-Party Models":        "Modelos de terceros",
	"Weekly Limit Remaining":    "Límite semanal restante",
	"Daily Limit Remaining":     "Límite diario restante",
	"Five Hour Limit Remaining": "Límite de 5 horas restante",
	"Pay-as-you-go":             "Pago por uso",
	"Notice":                    "Aviso",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dentro de cada grupo, los modelos comparten un límite semanal y un límite de 5 horas. La cuota se consume de forma proporcional al costo de los tokens, por lo que las tareas más cortas o los modelos más económicos hacen que el límite dure más. El límite de 5 horas equilibra la demanda global entre todos los usuarios, mientras que tu límite semanal está vinculado directamente a tu plan.",
}

var esMonths = map[string]string{
	"January": "enero", "February": "febrero", "March": "marzo", "April": "abril", "May": "mayo", "June": "junio",
	"July": "julio", "August": "agosto", "September": "septiembre", "October": "octubre", "November": "noviembre", "December": "diciembre",
}

var esDurUnit = map[string]string{"day": "día(s)", "hour": "h", "minute": "min", "second": "s"}

func esDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		if sub[2] == "day" {
			if sub[1] == "1" {
				return "1 día"
			}
			return sub[1] + " días"
		}
		return sub[1] + esDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func esDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := esMonths[m[1]]; ok {
			return m[2] + " de " + mon + " de " + m[3]
		}
	}
	return s
}

func translateRPCTextEs(s string) (string, bool) {
	if v, ok := l10nRPCExactEs[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "parte de tu", "all": "todo tu"}[m[1]]
		kind := map[string]string{"weekly": "límite semanal", "daily": "límite diario", "5-hour": "límite de 5 horas"}[m[2]]
		return "Has usado " + amount + " " + kind + "; se restablecerá por completo en " + esDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Tu límite diario se actualiza en " + esDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modelos en este grupo: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " ya está disponible en los planes pagos Pro y Ultra. A partir del " + esDate(m[2]) + ", tu plan actual dejará de tener acceso a modelos de terceros.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " se eliminará de Antigravity el " + esDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactDe = map[string]string{
	"Gemini Models":             "Gemini-Modelle",
	"Claude and GPT models":     "Claude- und GPT-Modelle",
	"Third-Party Models":        "Drittanbieter-Modelle",
	"Weekly Limit Remaining":    "Verbleibendes Wochenlimit",
	"Daily Limit Remaining":     "Verbleibendes Tageslimit",
	"Five Hour Limit Remaining": "Verbleibendes 5-Stunden-Limit",
	"Pay-as-you-go":             "Pay-as-you-go",
	"Notice":                    "Hinweis",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Innerhalb jeder Gruppe teilen sich die Modelle ein Wochenlimit und ein 5-Stunden-Limit. Das Kontingent wird proportional zu den Token-Kosten verbraucht; kürzere Aufgaben oder kosteneffizientere Modelle verlängern daher die Nutzungsdauer. Das 5-Stunden-Limit gleicht die Gesamtnachfrage fair über alle Nutzer aus, während dein Wochenlimit direkt an deinen Tarif gebunden ist.",
}

var deMonths = map[string]string{
	"January": "Januar", "February": "Februar", "March": "März", "April": "April", "May": "Mai", "June": "Juni",
	"July": "Juli", "August": "August", "September": "September", "October": "Oktober", "November": "November", "December": "Dezember",
}

var deDurUnit = map[string]string{"hour": "Std.", "minute": "Min.", "second": "Sek."}

func deDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		if sub[2] == "day" {
			if sub[1] == "1" {
				return "1 Tag"
			}
			return sub[1] + " Tagen"
		}
		return sub[1] + " " + deDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func deDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := deMonths[m[1]]; ok {
			return m[2] + ". " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextDe(s string) (string, bool) {
	if v, ok := l10nRPCExactDe[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "Wochenlimit", "daily": "Tageslimit", "5-hour": "5-Stunden-Limit"}[m[2]]
			usage = "Du hast dein gesamtes " + kind + " verbraucht"
		} else {
			kind := map[string]string{"weekly": "Wochenlimits", "daily": "Tageslimits", "5-hour": "5-Stunden-Limits"}[m[2]]
			usage = "Du hast einen Teil deines " + kind + " verbraucht"
		}
		return usage + "; es wird in " + deDuration(m[3]) + " vollständig zurückgesetzt.", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Dein Tageslimit wird in " + deDuration(m[1]) + " zurückgesetzt.", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modelle in dieser Gruppe: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " ist jetzt in den kostenpflichtigen Pro- und Ultra-Tarifen verfügbar. Ab dem " + deDate(m[2]) + " steht der Zugriff auf Drittanbieter-Modelle in deinem aktuellen Tarif nicht mehr zur Verfügung.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " wird am " + deDate(m[2]) + " aus Antigravity entfernt.", true
	}
	return "", false
}

var l10nRPCExactFr = map[string]string{
	"Gemini Models":             "Modèles Gemini",
	"Claude and GPT models":     "Modèles Claude et GPT",
	"Third-Party Models":        "Modèles tiers",
	"Weekly Limit Remaining":    "Limite hebdomadaire restante",
	"Daily Limit Remaining":     "Limite quotidienne restante",
	"Five Hour Limit Remaining": "Limite de 5 heures restante",
	"Pay-as-you-go":             "À l'usage",
	"Notice":                    "Avis",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dans chaque groupe, les modèles partagent une limite hebdomadaire et une limite de 5 heures. Le quota est consommé proportionnellement au coût des tokens ; des tâches plus courtes ou des modèles plus économiques prolongent donc sa durée. La limite de 5 heures lisse la demande globale afin de répartir équitablement la capacité entre tous les utilisateurs, tandis que votre limite hebdomadaire dépend directement de votre forfait.",
}

var frMonths = map[string]string{
	"January": "janvier", "February": "février", "March": "mars", "April": "avril", "May": "mai", "June": "juin",
	"July": "juillet", "August": "août", "September": "septembre", "October": "octobre", "November": "novembre", "December": "décembre",
}

var frDurUnit = map[string]string{"hour": "h", "minute": "min", "second": "s"}

func frDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		if sub[2] == "day" {
			if sub[1] == "1" {
				return "1 jour"
			}
			return sub[1] + " jours"
		}
		return sub[1] + " " + frDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func frDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := frMonths[m[1]]; ok {
			day := m[2]
			if day == "1" {
				day = "1er"
			}
			return day + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextFr(s string) (string, bool) {
	if v, ok := l10nRPCExactFr[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "une partie de votre", "all": "la totalité de votre"}[m[1]]
		kind := map[string]string{"weekly": "limite hebdomadaire", "daily": "limite quotidienne", "5-hour": "limite de 5 heures"}[m[2]]
		return "Vous avez utilisé " + amount + " " + kind + " ; elle sera entièrement réinitialisée dans " + frDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Votre limite quotidienne sera actualisée dans " + frDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modèles de ce groupe : " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " est désormais disponible dans les forfaits payants Pro et Ultra. À compter du " + frDate(m[2]) + ", votre forfait actuel n'aura plus accès aux modèles tiers.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " sera retiré d'Antigravity le " + frDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactId = map[string]string{
	"Gemini Models":             "Model Gemini",
	"Claude and GPT models":     "Model Claude dan GPT",
	"Third-Party Models":        "Model pihak ketiga",
	"Weekly Limit Remaining":    "Sisa batas mingguan",
	"Daily Limit Remaining":     "Sisa batas harian",
	"Five Hour Limit Remaining": "Sisa batas 5 jam",
	"Pay-as-you-go":             "Bayar sesuai pemakaian",
	"Notice":                    "Pemberitahuan",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dalam setiap grup, model berbagi batas mingguan dan batas 5 jam. Kuota dikonsumsi secara proporsional dengan biaya token, sehingga tugas yang lebih singkat atau model yang lebih hemat biaya membuat batas bertahan lebih lama. Batas 5 jam meratakan permintaan global agar kapasitas terbagi adil untuk semua pengguna, sedangkan batas mingguan terhubung langsung dengan paket Anda.",
}

var idMonths = map[string]string{
	"January": "Januari", "February": "Februari", "March": "Maret", "April": "April", "May": "Mei", "June": "Juni",
	"July": "Juli", "August": "Agustus", "September": "September", "October": "Oktober", "November": "November", "December": "Desember",
}

var idDurUnit = map[string]string{"day": "hari", "hour": "jam", "minute": "menit", "second": "detik"}

func idDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + idDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func idDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := idMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextId(s string) (string, bool) {
	if v, ok := l10nRPCExactId[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "sebagian", "all": "seluruh"}[m[1]]
		kind := map[string]string{"weekly": "batas mingguan", "daily": "batas harian", "5-hour": "batas 5 jam"}[m[2]]
		return "Anda telah menggunakan " + amount + " " + kind + " Anda; batas akan diatur ulang sepenuhnya dalam " + idDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Batas harian Anda akan diperbarui dalam " + idDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Model dalam grup ini: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " kini tersedia pada paket berbayar Pro dan Ultra. Mulai " + idDate(m[2]) + ", akses model pihak ketiga tidak lagi tersedia pada paket Anda saat ini.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " akan dihapus dari Antigravity pada " + idDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactTh = map[string]string{
	"Gemini Models":             "โมเดล Gemini",
	"Claude and GPT models":     "โมเดล Claude และ GPT",
	"Third-Party Models":        "โมเดลจากผู้ให้บริการภายนอก",
	"Weekly Limit Remaining":    "โควตารายสัปดาห์คงเหลือ",
	"Daily Limit Remaining":     "โควตารายวันคงเหลือ",
	"Five Hour Limit Remaining": "โควตา 5 ชั่วโมงคงเหลือ",
	"Pay-as-you-go":             "จ่ายตามการใช้งานจริง",
	"Notice":                    "ประกาศ",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "ภายในแต่ละกลุ่ม โมเดลจะใช้โควตารายสัปดาห์และโควตา 5 ชั่วโมงร่วมกัน โดยโควตาจะถูกใช้ตามสัดส่วนต้นทุน Token ดังนั้นงานที่สั้นกว่าหรือโมเดลที่คุ้มค่ากว่าจะใช้งานได้นานขึ้น โควตา 5 ชั่วโมงช่วยเกลี่ยความต้องการรวมเพื่อจัดสรรทรัพยากรอย่างเป็นธรรมแก่ผู้ใช้ทุกคน ขณะที่โควตารายสัปดาห์จะผูกกับแผนการใช้งานของคุณโดยตรง",
}

var thMonths = map[string]string{
	"January": "มกราคม", "February": "กุมภาพันธ์", "March": "มีนาคม", "April": "เมษายน", "May": "พฤษภาคม", "June": "มิถุนายน",
	"July": "กรกฎาคม", "August": "สิงหาคม", "September": "กันยายน", "October": "ตุลาคม", "November": "พฤศจิกายน", "December": "ธันวาคม",
}

var thDurUnit = map[string]string{"day": "วัน", "hour": "ชั่วโมง", "minute": "นาที", "second": "วินาที"}

func thDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + thDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func thDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := thMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextTh(s string) (string, bool) {
	if v, ok := l10nRPCExactTh[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "บางส่วน", "all": "ทั้งหมด"}[m[1]]
		kind := map[string]string{"weekly": "โควตารายสัปดาห์", "daily": "โควตารายวัน", "5-hour": "โควตา 5 ชั่วโมง"}[m[2]]
		return "คุณใช้" + kind + "ไปแล้ว" + amount + " โดยจะรีเซ็ตเต็มจำนวนในอีก " + thDuration(m[3]), true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "โควตารายวันของคุณจะรีเซ็ตในอีก " + thDuration(m[1]), true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "โมเดลในกลุ่มนี้: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " พร้อมใช้งานแล้วบนแผน Pro และ Ultra แบบชำระเงิน ตั้งแต่วันที่ " + thDate(m[2]) + " เป็นต้นไป แผนปัจจุบันของคุณจะไม่สามารถใช้งานโมเดลจากผู้ให้บริการภายนอกได้อีกต่อไป", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " จะถูกนำออกจาก Antigravity ในวันที่ " + thDate(m[2]), true
	}
	return "", false
}

var l10nRPCExactIt = map[string]string{
	"Gemini Models":             "Modelli Gemini",
	"Claude and GPT models":     "Modelli Claude e GPT",
	"Third-Party Models":        "Modelli di terze parti",
	"Weekly Limit Remaining":    "Limite settimanale rimanente",
	"Daily Limit Remaining":     "Limite giornaliero rimanente",
	"Five Hour Limit Remaining": "Limite di 5 ore rimanente",
	"Pay-as-you-go":             "Pagamento a consumo",
	"Notice":                    "Avviso",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "All'interno di ciascun gruppo, i modelli condividono un limite settimanale e un limite di 5 ore. La quota viene consumata in proporzione al costo dei Token, quindi attività più brevi o modelli più efficienti fanno durare i limiti più a lungo. Il limite di 5 ore bilancia la domanda complessiva per distribuire equamente la capacità globale tra tutti gli utenti, mentre il limite settimanale è legato direttamente al tuo piano.",
}

var itMonths = map[string]string{
	"January": "gennaio", "February": "febbraio", "March": "marzo", "April": "aprile", "May": "maggio", "June": "giugno",
	"July": "luglio", "August": "agosto", "September": "settembre", "October": "ottobre", "November": "novembre", "December": "dicembre",
}

func itDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			if n == 1 {
				return "1 giorno"
			}
			return sub[1] + " giorni"
		case "hour":
			if n == 1 {
				return "1 ora"
			}
			return sub[1] + " ore"
		case "minute":
			if n == 1 {
				return "1 minuto"
			}
			return sub[1] + " minuti"
		case "second":
			if n == 1 {
				return "1 secondo"
			}
			return sub[1] + " secondi"
		default:
			return m
		}
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func itDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := itMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextIt(s string) (string, bool) {
	if v, ok := l10nRPCExactIt[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "parte del tuo", "all": "tutto il tuo"}[m[1]]
		kind := map[string]string{"weekly": "limite settimanale", "daily": "limite giornaliero", "5-hour": "limite di 5 ore"}[m[2]]
		return "Hai utilizzato " + amount + " " + kind + "; si ripristinerà completamente tra " + itDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Il tuo limite giornaliero si aggiorna tra " + itDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modelli in questo gruppo: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " è ora disponibile sui piani a pagamento Pro e Ultra. A partire dal " + itDate(m[2]) + ", il tuo piano attuale non avrà più accesso ai modelli di terze parti.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " verrà rimosso da Antigravity il " + itDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactPl = map[string]string{
	"Gemini Models":             "Modele Gemini",
	"Claude and GPT models":     "Modele Claude i GPT",
	"Third-Party Models":        "Modele innych firm",
	"Weekly Limit Remaining":    "Pozostały limit tygodniowy",
	"Daily Limit Remaining":     "Pozostały limit dzienny",
	"Five Hour Limit Remaining": "Pozostały limit 5-godzinny",
	"Pay-as-you-go":             "Płatność według zużycia",
	"Notice":                    "Informacja",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "W ramach każdej grupy modele współdzielą limit tygodniowy oraz limit 5-godzinny. Limit jest zużywany proporcjonalnie do kosztu tokenów, więc krótsze zadania lub bardziej oszczędne modele wystarczą na dłużej. Limit 5-godzinny wyrównuje łączne obciążenie, aby sprawiedliwie dzielić globalną wydajność między wszystkich użytkowników, natomiast limit tygodniowy zależy bezpośrednio od Twojego planu.",
}

var plMonths = map[string]string{
	"January": "stycznia", "February": "lutego", "March": "marca", "April": "kwietnia", "May": "maja", "June": "czerwca",
	"July": "lipca", "August": "sierpnia", "September": "września", "October": "października", "November": "listopada", "December": "grudnia",
}

func plDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			return sub[1] + " " + i18n.PluralPl(n, "dzień", "dni", "dni")
		case "hour":
			return sub[1] + " " + i18n.PluralPl(n, "godzinę", "godziny", "godzin")
		case "minute":
			return sub[1] + " " + i18n.PluralPl(n, "minutę", "minuty", "minut")
		case "second":
			return sub[1] + " " + i18n.PluralPl(n, "sekundę", "sekundy", "sekund")
		default:
			return m
		}
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func plDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := plMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3] + " r."
		}
	}
	return s
}

func translateRPCTextPl(s string) (string, bool) {
	if v, ok := l10nRPCExactPl[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "limit tygodniowy", "daily": "limit dzienny", "5-hour": "limit 5-godzinny"}[m[2]]
			usage = "Wykorzystano cały " + kind
		} else {
			kind := map[string]string{"weekly": "limitu tygodniowego", "daily": "limitu dziennego", "5-hour": "limitu 5-godzinnego"}[m[2]]
			usage = "Wykorzystano część " + kind
		}
		return usage + "; pełne odnowienie nastąpi za " + plDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Twój limit dzienny odświeży się za " + plDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Modele w tej grupie: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " jest teraz dostępny w płatnych planach Pro i Ultra. Od " + plDate(m[2]) + " dostęp do modeli firm trzecich nie będzie już dostępny w Twoim bieżącym planie.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " zostanie usunięty z Antigravity dnia " + plDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactAr = map[string]string{
	"Gemini Models":             "نماذج Gemini",
	"Claude and GPT models":     "نماذج Claude و GPT",
	"Third-Party Models":        "نماذج الجهات الخارجية",
	"Weekly Limit Remaining":    "الحد الأسبوعي المتبقي",
	"Daily Limit Remaining":     "الحد اليومي المتبقي",
	"Five Hour Limit Remaining": "الحد المتبقي لـ 5 ساعات",
	"Pay-as-you-go":             "الدفع حسب الاستخدام",
	"Notice":                    "إشعار",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "ضمن كل مجموعة، تشترك النماذج في حد أسبوعي وحد لـ 5 ساعات. يتم استهلاك الحصة بما يتناسب مع تكلفة Token، لذا تدوم الحدود لفترة أطول مع المهام الأقصر أو النماذج الأكثر كفاءة في التكلفة. يعمل حد الـ 5 ساعات على موازنة الطلب الإجمالي لتوزيع السعة العالمية بعدالة بين جميع المستخدمين، بينما يرتبط حدك الأسبوعي مباشرة بباقتك.",
}

var arMonths = map[string]string{
	"January": "يناير", "February": "فبراير", "March": "مارس", "April": "أبريل", "May": "مايو", "June": "يونيو",
	"July": "يوليو", "August": "أغسطس", "September": "سبتمبر", "October": "أكتوبر", "November": "نوفمبر", "December": "ديسمبر",
}

func arDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			return i18n.PluralAr(n, "0 يوم", "يوم واحد", "يومين", sub[1]+" أيام", sub[1]+" يوماً", sub[1]+" يوم")
		case "hour":
			return i18n.PluralAr(n, "0 ساعة", "ساعة واحدة", "ساعتين", sub[1]+" ساعات", sub[1]+" ساعة", sub[1]+" ساعة")
		case "minute":
			return i18n.PluralAr(n, "0 دقيقة", "دقيقة واحدة", "دقيقتين", sub[1]+" دقائق", sub[1]+" دقيقة", sub[1]+" دقيقة")
		case "second":
			return i18n.PluralAr(n, "0 ثانية", "ثانية واحدة", "ثانيتين", sub[1]+" ثوانٍ", sub[1]+" ثانية", sub[1]+" ثانية")
		default:
			return m
		}
	})
	return strings.NewReplacer(", and ", " و", ", ", " و", " and ", " و").Replace(s)
}

func arDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := arMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextAr(s string) (string, bool) {
	if v, ok := l10nRPCExactAr[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "حدك الأسبوعي", "daily": "حدك اليومي", "5-hour": "حدك لـ 5 ساعات"}[m[2]]
			usage = "لقد استنفدت كامل " + kind
		} else {
			kind := map[string]string{"weekly": "حدك الأسبوعي", "daily": "حدك اليومي", "5-hour": "حدك لـ 5 ساعات"}[m[2]]
			usage = "لقد استخدمت جزءاً من " + kind
		}
		return usage + "؛ سيعاد تعيينه بالكامل خلال " + arDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "سيتم تحديث حدك اليومي خلال " + arDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "النماذج في هذه المجموعة: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " متاح الآن في باقتي Pro و Ultra المدفوعتين. اعتباراً من " + arDate(m[2]) + "، لن يتوفر الوصول إلى نماذج الجهات الخارجية في باقتك الحالية.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return "ستتم إزالة " + m[1] + " من Antigravity في " + arDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactUk = map[string]string{
	"Gemini Models":             "Моделі Gemini",
	"Claude and GPT models":     "Моделі Claude і GPT",
	"Third-Party Models":        "Сторонні моделі",
	"Weekly Limit Remaining":    "Залишок тижневого ліміту",
	"Daily Limit Remaining":     "Залишок денного ліміту",
	"Five Hour Limit Remaining": "Залишок 5-годинного ліміту",
	"Pay-as-you-go":             "Оплата за використання",
	"Notice":                    "Повідомлення",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "У межах кожної групи моделі спільно використовують тижневий та 5-годинний ліміти. Квота витрачається пропорційно до вартості токенів, тому коротші завдання або економічніші моделі дозволяють використовувати ліміти довше. 5-годинний ліміт згладжує сукупний попит для справедливого розподілу глобальних ресурсів між усіма користувачами, тоді як тижневий ліміт безпосередньо прив'язаний до вашого тарифного плану.",
}

var ukMonths = map[string]string{
	"January": "січня", "February": "лютого", "March": "березня", "April": "квітня", "May": "травня", "June": "червня",
	"July": "липня", "August": "серпня", "September": "вересня", "October": "жовтня", "November": "листопада", "December": "грудня",
}

func ukDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			return sub[1] + " " + i18n.PluralUk(n, "день", "дні", "днів")
		case "hour":
			return sub[1] + " " + i18n.PluralUk(n, "годину", "години", "годин")
		case "minute":
			return sub[1] + " " + i18n.PluralUk(n, "хвилину", "хвилини", "хвилин")
		case "second":
			return sub[1] + " " + i18n.PluralUk(n, "секунду", "секунди", "секунд")
		default:
			return m
		}
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func ukDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := ukMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3] + " р."
		}
	}
	return s
}

func translateRPCTextUk(s string) (string, bool) {
	if v, ok := l10nRPCExactUk[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "тижневий ліміт", "daily": "денний ліміт", "5-hour": "5-годинний ліміт"}[m[2]]
			usage = "Ви вичерпали весь " + kind
		} else {
			kind := map[string]string{"weekly": "тижневого ліміту", "daily": "денного ліміту", "5-hour": "5-годинного ліміту"}[m[2]]
			usage = "Ви використали частину " + kind
		}
		return usage + "; його буде повністю оновлено через " + ukDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Ваш денний ліміт оновиться через " + ukDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Моделі в цій групі: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " тепер доступна в платних тарифах Pro та Ultra. Починаючи з " + ukDate(m[2]) + ", доступ до сторонніх моделей у вашому поточному тарифі буде недоступний.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " буде вилучено з Antigravity " + ukDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactHe = map[string]string{
	"Gemini Models":             "מודלי Gemini",
	"Claude and GPT models":     "מודלי Claude ו-GPT",
	"Third-Party Models":        "מודלים של צד שלישי",
	"Weekly Limit Remaining":    "מגבלה שבועית שנותרה",
	"Daily Limit Remaining":     "מגבלה יומית שנותרה",
	"Five Hour Limit Remaining": "מגבלת 5 שעות שנותרה",
	"Pay-as-you-go":             "תשלום לפי שימוש",
	"Notice":                    "הודעה",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "בכל קבוצה, המודלים חולקים מגבלה שבועית ומגבלת 5 שעות. המכסה נצרכת ביחס לעלות הטוקנים, ולכן משימות קצרות יותר או שימוש במודלים חסכוניים יותר יאריכו את השימוש במגבלות. מגבלת 5 השעות מאזנת את הביקוש הכולל כדי לחלק באופן הוגן את הקיבולת הגלובלית בין כל המשתמשים, בעוד שהמגבלה השבועית שלך קשורה ישירות לתוכנית האישית שלך.",
}

var heMonths = map[string]string{
	"January": "בינואר", "February": "בפברואר", "March": "במרץ", "April": "באפריל", "May": "במאי", "June": "ביוני",
	"July": "ביולי", "August": "באוגוסט", "September": "בספטמבר", "October": "באוקטובר", "November": "בנובמבר", "December": "בדצמבר",
}

var reHeDurJoin = regexp.MustCompile(`(?:,\s+and\s+|,\s+|\s+and\s+)`)

func heDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		n, _ := strconv.Atoi(sub[1])
		switch sub[2] {
		case "day":
			return i18n.PluralHe(n, "יום אחד", "יומיים", sub[1]+" ימים")
		case "hour":
			return i18n.PluralHe(n, "שעה אחת", "שעתיים", sub[1]+" שעות")
		case "minute":
			return i18n.PluralHe(n, "דקה אחת", "שתי דקות", sub[1]+" דקות")
		case "second":
			return i18n.PluralHe(n, "שנייה אחת", "שתי שניות", sub[1]+" שניות")
		default:
			return m
		}
	})
	parts := reHeDurJoin.Split(s, -1)
	if len(parts) <= 1 {
		return s
	}
	var sb strings.Builder
	sb.WriteString(parts[0])
	for _, p := range parts[1:] {
		if len(p) > 0 && p[0] >= '0' && p[0] <= '9' {
			sb.WriteString(" ו-")
		} else {
			sb.WriteString(" ו")
		}
		sb.WriteString(p)
	}
	return sb.String()
}

func heDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := heMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextHe(s string) (string, bool) {
	if v, ok := l10nRPCExactHe[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		var usage string
		if m[1] == "all" {
			kind := map[string]string{"weekly": "המגבלה השבועית שלך", "daily": "המגבלה היומית שלך", "5-hour": "מגבלת 5 השעות שלך"}[m[2]]
			usage = "ניצלת את כל " + kind
		} else {
			kind := map[string]string{"weekly": "מהמגבלה השבועית שלך", "daily": "מהמגבלה היומית שלך", "5-hour": "ממגבלת 5 השעות שלך"}[m[2]]
			usage = "השתמשת בחלק " + kind
		}
		return usage + "; היא תתאפס במלואה בעוד " + heDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "המגבלה היומית שלך תתאפס בעוד " + heDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "מודלים בקבוצה זו: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " זמין כעת בתוכניות Pro ו-Ultra בתשלום. החל מ-" + heDate(m[2]) + ", גישה למודלים של צד שלישי לא תהיה זמינה עוד בתוכנית הנוכחית שלך.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " יוסר מ-Antigravity ב-" + heDate(m[2]) + ".", true
	}
	return "", false
}

var l10nRPCExactMs = map[string]string{
	"Gemini Models":             "Model Gemini",
	"Claude and GPT models":     "Model Claude dan GPT",
	"Third-Party Models":        "Model pihak ketiga",
	"Weekly Limit Remaining":    "Baki had mingguan",
	"Daily Limit Remaining":     "Baki had harian",
	"Five Hour Limit Remaining": "Baki had 5 jam",
	"Pay-as-you-go":             "Bayar ikut guna",
	"Notice":                    "Notis",
	"Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dalam setiap kumpulan, model berkongsi had mingguan dan had 5 jam. Kuota digunakan secara berkadaran dengan kos token, jadi tugasan yang lebih ringkas atau model yang lebih menjimatkan kos membolehkan had bertahan lebih lama. Had 5 jam mengimbangi permintaan keseluruhan untuk mengagihkan kapasiti global secara adil kepada semua pengguna, manakala had mingguan anda terikat terus dengan pelan individu anda.",
}

var msMonths = map[string]string{
	"January": "Januari", "February": "Februari", "March": "Mac", "April": "April", "May": "Mei", "June": "Jun",
	"July": "Julai", "August": "Ogos", "September": "September", "October": "Oktober", "November": "November", "December": "Disember",
}

var msDurUnit = map[string]string{"day": "hari", "hour": "jam", "minute": "minit", "second": "saat"}

func msDuration(s string) string {
	s = reDurUnit.ReplaceAllStringFunc(s, func(m string) string {
		sub := reDurUnit.FindStringSubmatch(m)
		return sub[1] + " " + msDurUnit[sub[2]]
	})
	return strings.NewReplacer(", and ", " ", ", ", " ", " and ", " ").Replace(s)
}

func msDate(s string) string {
	if m := reEnDate.FindStringSubmatch(s); m != nil {
		if mon, ok := msMonths[m[1]]; ok {
			return m[2] + " " + mon + " " + m[3]
		}
	}
	return s
}

func translateRPCTextMs(s string) (string, bool) {
	if v, ok := l10nRPCExactMs[s]; ok {
		return v, true
	}
	if m := reQuotaUsed.FindStringSubmatch(s); m != nil {
		amount := map[string]string{"some": "sebahagian daripada", "all": "keseluruhan"}[m[1]]
		kind := map[string]string{"weekly": "had mingguan", "daily": "had harian", "5-hour": "had 5 jam"}[m[2]]
		return "Anda telah menggunakan " + amount + " " + kind + " anda; had akan ditetapkan semula sepenuhnya dalam " + msDuration(m[3]) + ".", true
	}
	if m := reDailyRefresh.FindStringSubmatch(s); m != nil {
		return "Had harian anda disegarkan semula dalam " + msDuration(m[1]) + ".", true
	}
	if m := reQuotaGroup.FindStringSubmatch(s); m != nil {
		return "Model dalam kumpulan ini: " + m[1], true
	}
	if m := reModelAvail.FindStringSubmatch(s); m != nil {
		return m[1] + " kini tersedia pada pelan berbayar Pro dan Ultra. Bermula " + msDate(m[2]) + ", akses model pihak ketiga tidak lagi tersedia pada pelan semasa anda.", true
	}
	if m := reModelRemove.FindStringSubmatch(s); m != nil {
		return m[1] + " akan dialih keluar daripada Antigravity pada " + msDate(m[2]) + ".", true
	}
	return "", false
}

func isLocalizedRPCLang(norm string) bool {
	return norm == i18n.LangZh || norm == i18n.LangZhHant || norm == i18n.LangJa || norm == i18n.LangTr || norm == i18n.LangVi || norm == i18n.LangKo || norm == i18n.LangPtBR || norm == i18n.LangRu || norm == i18n.LangEs || norm == i18n.LangDe || norm == i18n.LangFr || norm == i18n.LangId || norm == i18n.LangTh || norm == i18n.LangIt || norm == i18n.LangPl || norm == i18n.LangAr || norm == i18n.LangUk || norm == i18n.LangHe || norm == i18n.LangMs
}

// LocalizeRPCResponseForLang translates display strings of an allowlisted unary JSON RPC response
// for lang ("zh" | "zh-Hant" | "ja" | "tr" | "vi" | "ko" | "pt-BR" | "ru" | "es" | "de" | "fr" | "id" | "th" | "it" | "pl" | "ar" | "uk" | "he" | "ms" | "en"). English and unsupported languages pass upstream English through verbatim.
func LocalizeRPCResponseForLang(path string, body []byte, lang string) []byte {
	norm := i18n.NormalizeLang(lang)
	if !isLocalizedRPCLang(norm) || !isL10nRPCPath(path) || len(body) == 0 || len(body) > 1<<20 {
		return body
	}
	return reRPCTextField.ReplaceAllFunc(body, func(m []byte) []byte {
		sub := reRPCTextField.FindSubmatch(m)
		var translated string
		var ok bool
		switch norm {
		case i18n.LangZhHant:
			translated, ok = translateRPCTextZhHant(string(sub[2]))
		case i18n.LangJa:
			translated, ok = translateRPCTextJa(string(sub[2]))
		case i18n.LangTr:
			translated, ok = translateRPCTextTr(string(sub[2]))
		case i18n.LangVi:
			translated, ok = translateRPCTextVi(string(sub[2]))
		case i18n.LangKo:
			translated, ok = translateRPCTextKo(string(sub[2]))
		case i18n.LangPtBR:
			translated, ok = translateRPCTextPtBR(string(sub[2]))
		case i18n.LangRu:
			translated, ok = translateRPCTextRu(string(sub[2]))
		case i18n.LangEs:
			translated, ok = translateRPCTextEs(string(sub[2]))
		case i18n.LangDe:
			translated, ok = translateRPCTextDe(string(sub[2]))
		case i18n.LangFr:
			translated, ok = translateRPCTextFr(string(sub[2]))
		case i18n.LangId:
			translated, ok = translateRPCTextId(string(sub[2]))
		case i18n.LangTh:
			translated, ok = translateRPCTextTh(string(sub[2]))
		case i18n.LangIt:
			translated, ok = translateRPCTextIt(string(sub[2]))
		case i18n.LangPl:
			translated, ok = translateRPCTextPl(string(sub[2]))
		case i18n.LangAr:
			translated, ok = translateRPCTextAr(string(sub[2]))
		case i18n.LangUk:
			translated, ok = translateRPCTextUk(string(sub[2]))
		case i18n.LangHe:
			translated, ok = translateRPCTextHe(string(sub[2]))
		case i18n.LangMs:
			translated, ok = translateRPCTextMs(string(sub[2]))
		default:
			translated, ok = translateRPCText(string(sub[2]))
		}
		if !ok {
			return m
		}
		return []byte(string(sub[1]) + translated + string(sub[3]))
	})
}

// LocalizeRPCResponse translates the display strings of an allowlisted unary JSON RPC response into Chinese.
func LocalizeRPCResponse(path string, body []byte) []byte {
	return LocalizeRPCResponseForLang(path, body, i18n.LangZh)
}

const maxL10nRPCBodyBytes = 1 << 20

type rpcDesktopLangCtxKey struct{}

// withResolvedDesktopLang stashes the pre-sanitized desktop UI language onto req's context
// before sanitizeUpstreamProxyHeaders strips gateway cookies (such as mgy_lang) so that
// ReverseProxy.ModifyResponse can still honor explicit user language preferences.
func withResolvedDesktopLang(req *http.Request, lang string) {
	if req == nil || lang == "" {
		return
	}
	*req = *req.WithContext(context.WithValue(req.Context(), rpcDesktopLangCtxKey{}, lang))
}

func resolvedDesktopLangFromRequest(req *http.Request) string {
	if req != nil {
		if lang, ok := req.Context().Value(rpcDesktopLangCtxKey{}).(string); ok && lang != "" {
			return lang
		}
	}
	return ResolveDesktopLang(req)
}

// localizeRPCResponse rewrites resp.Body in place with translated display strings matching the request language.
func localizeRPCResponse(resp *http.Response) error {
	if resp == nil || resp.Body == nil {
		return nil
	}
	lang := resolvedDesktopLangFromRequest(resp.Request)
	if !isLocalizedRPCLang(lang) {
		return nil
	}
	reqPath := ""
	if resp.Request != nil && resp.Request.URL != nil {
		reqPath = resp.Request.URL.Path
		if !isL10nRPCPath(reqPath) {
			return nil
		}
	}
	if resp.ContentLength > maxL10nRPCBodyBytes {
		return nil
	}

	body := resp.Body
	isGzip := strings.EqualFold(resp.Header.Get("Content-Encoding"), "gzip")
	if isGzip {
		gz, err := GetGzipReader(resp.Body)
		if err != nil {
			return err
		}
		body = &pooledGzipReadCloser{gz: gz, body: resp.Body}
	}

	raw, err := io.ReadAll(io.LimitReader(body, maxL10nRPCBodyBytes+1))
	if err != nil {
		_ = body.Close()
		return err
	}
	if len(raw) > maxL10nRPCBodyBytes {
		// Exceeds 1 MiB l10n budget: stream remaining unread bytes without unbounded buffering.
		if isGzip {
			resp.Header.Del("Content-Encoding")
			resp.Header.Del("Content-Length")
			resp.ContentLength = -1
		}
		resp.Body = struct {
			io.Reader
			io.Closer
		}{
			Reader: io.MultiReader(bytes.NewReader(raw), body),
			Closer: body,
		}
		return nil
	}
	_ = body.Close()
	if isGzip {
		resp.Header.Del("Content-Encoding")
	}

	var out []byte
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "connect+") || strings.Contains(ct, "grpc") {
		out = localizeConnectEnvelopesForLang(reqPath, raw, lang)
	} else {
		out = LocalizeRPCResponseForLang(reqPath, raw, lang)
	}
	resp.Body = io.NopCloser(bytes.NewReader(out))
	resp.ContentLength = int64(len(out))
	resp.Header.Set("Content-Length", strconv.Itoa(len(out)))
	return nil
}

// localizeConnectEnvelopes translates an enveloped body into Chinese (backward-compatible helper).
func localizeConnectEnvelopes(path string, body []byte) []byte {
	return localizeConnectEnvelopesForLang(path, body, i18n.LangZh)
}

// localizeConnectEnvelopesForLang translates an enveloped body (Connect streaming / grpc-web) for lang.
func localizeConnectEnvelopesForLang(path string, body []byte, lang string) []byte {
	norm := i18n.NormalizeLang(lang)
	if !isLocalizedRPCLang(norm) {
		return body
	}
	var out []byte
	for pos := 0; pos < len(body); {
		if len(body)-pos < 5 {
			return body
		}
		n := int(binary.BigEndian.Uint32(body[pos+1 : pos+5]))
		if n < 0 || pos+5+n > len(body) {
			return body
		}
		payload := body[pos+5 : pos+5+n]
		// only plain data frames (flags 0); compressed frames and the grpc-web/Connect trailer
		// frame (flag 0x80 / 0x02) are passed through
		if body[pos] == 0 {
			payload = LocalizeRPCResponseForLang(path, payload, lang)
		}
		var hdr [5]byte
		hdr[0] = body[pos]
		binary.BigEndian.PutUint32(hdr[1:], uint32(len(payload)))
		out = append(out, hdr[:]...)
		out = append(out, payload...)
		pos += 5 + n
	}
	return out
}
