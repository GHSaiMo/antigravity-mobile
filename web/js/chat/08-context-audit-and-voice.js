// ==========================================================================
// Live Context Meter & Audit Sheet Module
// ==========================================================================

let currentContextMeter = null;
let currentContextIsRunning = false;
let currentContextHasPending = false;
let auditSheetTickTimer = null;

function getPromptCacheWarmStateWeb(meter, isRunning = false, nowMs = Date.now(), windowSec = 300) {
  if (!meter || isRunning || (Number(meter.usedTokens) || 0) <= 0 || windowSec <= 0) return null;
  const raw = String(meter.lastModelCallAt || meter.lastActivityAt || "").trim();
  if (!raw) return null;
  const ts = Date.parse(raw);
  if (Number.isNaN(ts)) return null;
  const elapsedSec = Math.max(0, Math.floor((nowMs - ts) / 1000));
  const remainingSec = windowSec - elapsedSec;
  if (remainingSec > 60) return { kind: "warm", remainingSec };
  if (remainingSec > 0) return { kind: "cooling", remainingSec };
  return { kind: "cooled", elapsedSec };
}

function formatPromptCacheWarmLabelWeb(state) {
  if (!state) return "";
  const lang = getDesktopUiLangWeb();
  const fmtCountdown = (sec) => {
    const c = Math.max(0, sec);
    return `${Math.floor(c / 60)}:${String(c % 60).padStart(2, "0")}`;
  };
  const fmtElapsed = (sec) => {
    const mins = Math.max(1, Math.floor(sec / 60));
    const h = Math.floor(mins / 60);
    const rem = mins % 60;
    const base = mins < 60 ? `${mins}m` : (rem === 0 ? `${h}h` : `${h}h ${rem}m`);
    switch (lang) {
      case "zh-Hant": return `${base} 前`;
      case "ja": return `${base}前`;
      case "ko": return `${base} 전`;
      case "tr": return `${base} önce`;
      case "vi": return `${base} trước`;
      case "pt-BR": return `há ${base}`;
      case "ru": return `${base} назад`;
      case "es": return `hace ${base}`;
      case "de": return `vor ${base}`;
      case "fr": return `il y a ${base}`;
      case "id": return `${base} lalu`;
      case "th": return `${base} ที่แล้ว`;
      case "it": return `${base} fa`;
      case "pl": return `${base} temu`;
      case "ar": return `منذ ${base}`;
      case "uk": return `${base} тому`;
      case "he": return `לפני ${base}`;
      case "ms": return `${base} lalu`;
      case "en": return `${base} ago`;
      default: return `${base} 前`;
    }
  };
  if (state.kind === "warm") {
    const t = fmtCountdown(state.remainingSec);
    switch (lang) {
      case "en": return `⚡ Cache warm · ${t} left`;
      case "zh-Hant": return `⚡ 快取溫熱 · 剩餘 ${t}`;
      case "ja": return `⚡ キャッシュ温存 · 残り ${t}`;
      case "ko": return `⚡ 캐시 유지 · ${t} 남음`;
      case "tr": return `⚡ Önbellek sıcak · ${t}`;
      case "vi": return `⚡ Cache ấm · còn ${t}`;
      case "pt-BR": return `⚡ Cache ativo · ${t}`;
      case "ru": return `⚡ Кэш тёплый · ${t}`;
      case "es": return `⚡ Caché activa · ${t}`;
      case "de": return `⚡ Cache warm · ${t}`;
      case "fr": return `⚡ Cache chaud · ${t}`;
      case "id": return `⚡ Cache hangat · ${t}`;
      case "th": return `⚡ แคชอุ่น · เหลือ ${t}`;
      case "it": return `⚡ Cache attiva · ${t}`;
      case "pl": return `⚡ Cache ciepły · ${t}`;
      case "ar": return `⚡ Cache نشط · ${t}`;
      case "uk": return `⚡ Кеш теплий · ${t}`;
      case "he": return `⚡ מטמון חם · ${t}`;
      case "ms": return `⚡ Cache hangat · ${t}`;
      default: return `⚡ 缓存温热 · 剩余 ${t}`;
    }
  }
  if (state.kind === "cooling") {
    const t = fmtCountdown(state.remainingSec);
    switch (lang) {
      case "en": return `⏳ Cooling soon · ${t}`;
      case "zh-Hant": return `⏳ 即將冷卻 · 剩餘 ${t}`;
      case "ja": return `⏳ まもなく失効 · ${t}`;
      case "ko": return `⏳ 곧 만료 · ${t}`;
      case "tr": return `⏳ Yakında soğuyacak · ${t}`;
      case "vi": return `⏳ Sắp hết hạn · ${t}`;
      case "pt-BR": return `⏳ Expirando · ${t}`;
      case "ru": return `⏳ Скоро остынет · ${t}`;
      case "es": return `⏳ Por expirar · ${t}`;
      case "de": return `⏳ Kühlt ab · ${t}`;
      case "fr": return `⏳ Expire bientôt · ${t}`;
      case "id": return `⏳ Segera dingin · ${t}`;
      case "th": return `⏳ ใกล้หมดอายุ · ${t}`;
      case "it": return `⏳ In scadenza · ${t}`;
      case "pl": return `⏳ Zaraz wygaśnie · ${t}`;
      case "ar": return `⏳ يبرد قريبًا · ${t}`;
      case "uk": return `⏳ Скоро охолоне · ${t}`;
      case "he": return `⏳ עומד לפוג · ${t}`;
      case "ms": return `⏳ Hampir tamat · ${t}`;
      default: return `⏳ 即将冷却 · 剩余 ${t}`;
    }
  }
  const e = fmtElapsed(state.elapsedSec);
  switch (lang) {
    case "en": return `❄ Cache cooled · ${e}`;
    case "zh-Hant": return `❄ 快取已冷卻 · ${e}`;
    case "ja": return `❄ キャッシュ失効 · ${e}`;
    case "ko": return `❄ 캐시 만료 · ${e}`;
    case "tr": return `❄ Önbellek soğudu · ${e}`;
    case "vi": return `❄ Cache đã nguội · ${e}`;
    case "pt-BR": return `❄ Cache expirado · ${e}`;
    case "ru": return `❄ Кэш остыл · ${e}`;
    case "es": return `❄ Caché fría · ${e}`;
    case "de": return `❄ Cache kalt · ${e}`;
    case "fr": return `❄ Cache froid · ${e}`;
    case "id": return `❄ Cache dingin · ${e}`;
    case "th": return `❄ แคชหมดอายุ · ${e}`;
    case "it": return `❄ Cache scaduta · ${e}`;
    case "pl": return `❄ Cache wygasł · ${e}`;
    case "ar": return `❄ انتهت Cache · ${e}`;
    case "uk": return `❄ Кеш охолов · ${e}`;
    case "he": return `❄ מטמון קר · ${e}`;
    case "ms": return `❄ Cache sejuk · ${e}`;
    default: return `❄ 缓存已冷却 · ${e}`;
  }
}

function updateAuditCacheTTLPillWeb(meter) {
  const pill = document.getElementById("audit-cache-ttl-pill");
  if (!pill) return;
  const warm = getPromptCacheWarmStateWeb(meter, currentContextIsRunning);
  if (!warm) {
    pill.textContent = "";
    pill.classList.add("hidden");
    pill.classList.remove("is-warm", "is-cooling", "is-cooled");
    return;
  }
  pill.textContent = formatPromptCacheWarmLabelWeb(warm);
  pill.classList.remove("hidden", "is-warm", "is-cooling", "is-cooled");
  pill.classList.add(warm.kind === "warm" ? "is-warm" : (warm.kind === "cooling" ? "is-cooling" : "is-cooled"));
}

function formatCompactTokensWeb(n) {
  const num = Number(n) || 0;
  if (num >= 1_000_000) return `${(num / 1_000_000).toFixed(1)}M`;
  if (num >= 1_000) return `${Math.round(num / 1_000)}K`;
  return String(num);
}

function getContextCacheDiagnostics(meter, isRunning = false, hasPendingInteraction = false) {
  if (!meter) {
    return { hitRate: null, isMissStreak: false, staleIdleMinutes: null, hasWarning: false };
  }
  let hitRate = null;
  if (typeof meter.cacheHitRate === "number" && !Number.isNaN(meter.cacheHitRate)) {
    hitRate = Math.min(Math.max(meter.cacheHitRate, 0), 100);
  } else {
    const inp = Math.max(Number(meter.inputTokens) || 0, 0);
    const cr = Math.max(Number(meter.cacheReadTokens) || 0, 0);
    if (inp + cr > 0) {
      hitRate = (cr / (inp + cr)) * 100;
    }
  }
  const isMissStreak = meter.cacheStatus === "miss_streak" || (Number(meter.cacheMissStreak) || 0) >= 2;
  let staleIdleMinutes = null;
  if (!isRunning && !hasPendingInteraction && (Number(meter.usedTokens) || 0) >= 40000 && meter.lastActivityAt) {
    const ts = Date.parse(meter.lastActivityAt);
    if (!Number.isNaN(ts)) {
      const mins = Math.floor((Date.now() - ts) / 60000);
      if (mins >= 15) staleIdleMinutes = mins;
    }
  }
  return {
    hitRate,
    isMissStreak,
    staleIdleMinutes,
    hasWarning: isMissStreak || staleIdleMinutes !== null,
  };
}

function formatCacheNoticeWeb(diag, meter) {
  const lang = getDesktopUiLangWeb();

  if (diag.isMissStreak) {
    const streak = Math.max(Number(meter.cacheMissStreak) || 2, 2);
    const uncached = formatCompactTokensWeb(Number(meter.cacheMissTokens) > 0 ? meter.cacheMissTokens : meter.inputTokens);
    if (lang === "en") {
      return `⚠ ${streak} consecutive cache misses (${uncached} uncached input) may drain weekly quota faster. Consider compacting or starting a new session.`;
    }
    if (lang === "tr") {
      return `⚠ Art arda ${streak} cache isabetsizliği (${uncached} önbelleksiz girdi) haftalık kotayı daha hızlı tüketebilir. Sıkıştırmayı veya yeni sohbet açmayı düşünün.`;
    }
    if (lang === "vi") {
      return `⚠ ${streak} lần trượt bộ nhớ đệm liên tiếp (${uncached} đầu vào chưa đệm) có thể làm cạn hạn mức tuần nhanh hơn. Nên nén ngữ cảnh hoặc tạo cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `⚠ 연속 ${streak}회 캐시 미스(캐시 미적용 입력 ${uncached})로 주간 할당량이 빠르게 소모될 수 있습니다. 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `⚠ ${streak} falhas de cache consecutivas (${uncached} de entrada sem cache) podem consumir a cota semanal mais rápido. Considere compactar ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      const mod10 = streak % 10;
      const mod100 = streak % 100;
      const missWord = (mod10 === 1 && mod100 !== 11)
        ? "промах"
        : (mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14))
          ? "промаха"
          : "промахов";
      const verb = (mod10 === 1 && mod100 !== 11) ? "может" : "могут";
      return `⚠ ${streak} ${missWord} кэша подряд (${uncached} без кэша) ${verb} быстрее расходовать недельную квоту. Рекомендуется сжать контекст или начать новый чат.`;
    }
    if (lang === "es") {
      return `⚠ ${streak} fallos de caché consecutivos (${uncached} de entrada sin caché) pueden consumir la cuota semanal más rápido. Considera compactar o iniciar un nuevo chat.`;
    }
    if (lang === "de") {
      return `⚠ ${streak} Cache-Misses in Folge (${uncached} uncached Input) können das Wochenkontingent schneller aufbrauchen. Komprimieren oder neuen Chat starten empfohlen.`;
    }
    if (lang === "fr") {
      const miss = streak === 1 ? "défaut de cache consécutif" : "défauts de cache consécutifs";
      const verb = streak === 1 ? "peut" : "peuvent";
      return `⚠ ${streak} ${miss} (${uncached} d'entrée non mise en cache) ${verb} consommer le quota hebdomadaire plus vite. Envisagez de compacter ou de démarrer un nouveau chat.`;
    }
    if (lang === "id") {
      return `⚠ ${streak} cache miss berturut-turut (${uncached} input tanpa cache) dapat menghabiskan kuota mingguan lebih cepat. Pertimbangkan untuk meringkas atau memulai chat baru.`;
    }
    if (lang === "th") {
      return `⚠ พลาดแคชต่อเนื่อง ${streak} ครั้ง (อินพุตไม่ใช้แคช ${uncached}) อาจทำให้โควตารายสัปดาห์หมดเร็วขึ้น แนะนำให้บีบอัดบริบทหรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      const miss = streak === 1 ? "cache miss consecutivo" : "cache miss consecutivi";
      const verb = streak === 1 ? "può" : "possono";
      return `⚠ ${streak} ${miss} (${uncached} di input non in cache) ${verb} consumare più rapidamente la quota settimanale. Valuta di compattare o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      const miss = plPluralWeb(streak, "nietrafienie", "nietrafienia", "nietrafień");
      const verb = streak === 1 ? "może" : "mogą";
      return `⚠ ${streak} ${miss} cache z rzędu (${uncached} wejścia bez cache) ${verb} szybciej zużywać limit tygodniowy. Rozważ kompresję lub nowy czat.`;
    }
    if (lang === "ar") {
      const missLabel = arPluralWeb(streak, "0 إخفاقات Cache", "إخفاق Cache واحد", "إخفاقان متتاليان في Cache", `${streak} إخفاقات Cache متتالية`, `${streak} إخفاق Cache متتاليًا`, `${streak} إخفاق Cache متتالٍ`);
      return `⚠ ${missLabel} (${uncached} مدخلات دون Cache) قد تستنزف الحصة الأسبوعية أسرع. فكّر في ضغط السياق أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      const miss = ukPluralWeb(streak, "промах", "промахи", "промахів");
      const verb = (streak % 10 === 1 && streak % 100 !== 11) ? "може" : "можуть";
      return `⚠ ${streak} ${miss} кешу поспіль (${uncached} без кешу) ${verb} швидше витрачати тижневу квоту. Рекомендуємо стиснути контекст або почати новий чат.`;
    }
    if (lang === "he") {
      const missLabel = hePluralWeb(streak, "החטאת Cache 1 ברצף", "2 החטאות Cache ברצף", `${streak} החטאות Cache ברצף`);
      return `⚠ ${missLabel} (${uncached} קלט ללא Cache) עלולות לצרוך את המכסה השבועית מהר יותר. מומלץ לדחוס את ההקשר או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `⚠ ${streak} kegagalan cache berturut-turut (${uncached} input tanpa cache) boleh menghabiskan kuota mingguan dengan lebih cepat. Pertimbangkan untuk memampatkan konteks atau memulakan sembang baharu.`;
    }
    if (lang === "ja") {
      return `⚠ 直近 ${streak} ステップ連続でキャッシュ未命中（再計算 ${uncached}）。週間クォータを急消費する恐れがあります。圧縮または新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `⚠ 近 ${streak} 步均未命中快取（累計重算 ${uncached}），可能正在加速消耗每週額度，建議壓縮或開啟新對話。`;
    }
    return `⚠ 近 ${streak} 步均未命中缓存（累计重算 ${uncached}），可能正在加速消耗周额度，建议压缩或开启新会话。`;
  }

  if (diag.staleIdleMinutes !== null) {
    const mins = diag.staleIdleMinutes;
    const h = Math.floor(mins / 60);
    const rem = mins % 60;
    const idleText =
      lang === "en"
        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h}h` : `${h}h ${rem}m`
        : lang === "tr"
          ? mins < 60 ? `${mins} dk` : rem === 0 ? `${h} sa` : `${h} sa ${rem} dk`
          : lang === "vi"
            ? mins < 60 ? `${mins} phút` : rem === 0 ? `${h} giờ` : `${h} giờ ${rem} phút`
            : lang === "ko"
              ? mins < 60 ? `${mins}분` : rem === 0 ? `${h}시간` : `${h}시간 ${rem}분`
              : lang === "pt-BR"
                ? mins < 60 ? `${mins} min` : rem === 0 ? `${h}h` : `${h}h ${rem}min`
                : lang === "ru"
                  ? mins < 60 ? `${mins} мин` : rem === 0 ? `${h} ч` : `${h} ч ${rem} мин`
                  : lang === "es"
                    ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                    : lang === "de"
                      ? mins < 60 ? `${mins} Min.` : rem === 0 ? `${h} Std.` : `${h} Std. ${rem} Min.`
                      : lang === "fr"
                        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                        : lang === "id"
                          ? mins < 60 ? `${mins} mnt` : rem === 0 ? `${h} jam` : `${h} jam ${rem} mnt`
                          : lang === "th"
                            ? mins < 60 ? `${mins} นาที` : rem === 0 ? `${h} ชม.` : `${h} ชม. ${rem} นาที`
                            : lang === "it"
                              ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} h` : `${h} h ${rem} min`
                              : lang === "pl"
                                ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} godz.` : `${h} godz. ${rem} min`
                                : lang === "ar"
                                  ? mins < 60 ? `${mins} د` : rem === 0 ? `${h} س` : `${h} س ${rem} د`
                                  : lang === "uk"
                                    ? mins < 60 ? `${mins} хв` : rem === 0 ? `${h} год` : `${h} год ${rem} хв`
                                    : lang === "he"
                                      ? mins < 60 ? `${mins} דק׳` : rem === 0 ? `${h} שע׳` : `${h} שע׳ ${rem} דק׳`
                                      : lang === "ms"
                                        ? mins < 60 ? `${mins} min` : rem === 0 ? `${h} jam` : `${h} jam ${rem} min`
                                        : lang === "ja"
                  ? mins < 60 ? `${mins} 分` : rem === 0 ? `${h} 時間` : `${h} 時間 ${rem} 分`
                  : lang === "zh-Hant"
                    ? mins < 60 ? `${mins} 分鐘` : rem === 0 ? `${h} 小時` : `${h} 小時 ${rem} 分鐘`
                    : mins < 60 ? `${mins} 分钟` : rem === 0 ? `${h} 小时` : `${h} 小时 ${rem} 分钟`;
    const usedText = formatCompactTokensWeb(meter.usedTokens);
    if (lang === "en") {
      return `❄ Idle for ${idleText} — prompt cache for ~${usedText} context may have expired. Continuing may recompute full input; consider compacting or starting a new session.`;
    }
    if (lang === "tr") {
      return `❄ ${idleText} süredir boşta — yaklaşık ${usedText} bağlam için prompt cache süresi dolmuş olabilir. Devam etmek tüm girdiyi yeniden hesaplayabilir; sıkıştırmayı veya yeni sohbet başlatmayı düşünün.`;
    }
    if (lang === "vi") {
      return `❄ Đã nhàn rỗi ${idleText} — bộ nhớ đệm cho khoảng ${usedText} ngữ cảnh có thể đã hết hạn. Tiếp tục có thể tính lại toàn bộ đầu vào; nên nén hoặc mở cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `❄ ${idleText} 동안 유휴 상태입니다 — 약 ${usedText} 컨텍스트의 프롬프트 캐시가 만료되었을 수 있습니다. 계속하면 전체 입력을 다시 계산할 수 있으므로 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `❄ Inativo há ${idleText} — o cache de prompt para ~${usedText} de contexto pode ter expirado. Continuar pode recalcular toda a entrada; considere compactar ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      return `❄ Простой ${idleText} — кэш промпта для ~${usedText} контекста мог истечь. Продолжение может пересчитать весь ввод; лучше сжать контекст или начать новый чат.`;
    }
    if (lang === "es") {
      return `❄ Inactivo durante ${idleText} — la caché de prompt para ~${usedText} de contexto puede haber expirado. Continuar puede recalcular toda la entrada; considera compactar o abrir un nuevo chat.`;
    }
    if (lang === "de") {
      return `❄ Seit ${idleText} inaktiv — der Prompt-Cache für ~${usedText} Kontext könnte abgelaufen sein. Weitermachen berechnet den Input ggf. neu; Komprimieren oder neuer Chat empfohlen.`;
    }
    if (lang === "fr") {
      return `❄ Inactif depuis ${idleText} — le cache de prompt pour ~${usedText} de contexte a peut-être expiré. Continuer risque de recalculer toute l'entrée ; pensez à compacter ou à ouvrir un nouveau chat.`;
    }
    if (lang === "id") {
      return `❄ Tidak aktif selama ${idleText} — cache prompt untuk konteks ~${usedText} mungkin sudah kedaluwarsa. Melanjutkan dapat menghitung ulang seluruh input; pertimbangkan meringkas atau membuka chat baru.`;
    }
    if (lang === "th") {
      return `❄ ไม่ได้ใช้งานมา ${idleText} — แคชพรอมต์สำหรับบริบท ~${usedText} อาจหมดอายุแล้ว การคุยต่ออาจคำนวณอินพุตทั้งหมดใหม่ แนะนำให้บีบอัดหรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      return `❄ Inattivo da ${idleText} — la cache del prompt per ~${usedText} di contesto potrebbe essere scaduta. Continuare potrebbe ricalcolare l'intero input; valuta di compattare o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      return `❄ Bezczynność przez ${idleText} — cache promptu dla kontekstu ~${usedText} mógł wygasnąć. Kontynuacja może przeliczyć całe wejście; rozważ kompresję lub nowy czat.`;
    }
    if (lang === "ar") {
      return `❄ خامل منذ ${idleText} — قد تكون ذاكرة Cache لسياق ~${usedText} قد انتهت. قد تؤدي المتابعة لإعادة احتساب كامل المدخلات؛ فكّر في الضغط أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      return `❄ Бездіяльність ${idleText} — кеш промпта для ~${usedText} контексту міг застаріти. Продовження може перерахувати весь ввід; варто стиснути контекст або почати новий чат.`;
    }
    if (lang === "he") {
      return `❄ חוסר פעילות במשך ${idleText} — מטמון הפרומפט עבור הקשר של ~${usedText} אולי פג תוקף. המשך עלול לחשב מחדש את כל הקלט; מומלץ לדחוס או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `❄ Melahu selama ${idleText} — cache prom untuk konteks ~${usedText} mungkin telah tamat tempoh. Meneruskan mungkin mengira semula keseluruhan input; pertimbangkan pemampatan atau sembang baharu.`;
    }
    if (lang === "ja") {
      return `❄ ${idleText} 間アイドル状態です。約 ${usedText} のキャッシュが失効している可能性があります。このまま続行すると入力を再計算するため、圧縮または新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `❄ 已閒置 ${idleText}，約 ${usedText} 上下文快取可能已失效；直接續聊將重算輸入額度，建議先壓縮或開啟新對話。`;
    }
    return `❄ 已闲置 ${idleText}，约 ${usedText} 上下文缓存可能已失效；直接续聊将重算输入额度，建议先压缩或开启新会话。`;
  }

  const pct = Math.min(Math.max(Number(meter.percentage) || 0, 0), 100);
  const pctInt = Math.round(pct);
  if (meter.isOverflow || pct >= 95) {
    if (lang === "en") {
      return `⚠ Context window is nearly full (${pctInt}%) — auto-compaction or truncation may trigger at any time. Consider compacting now or starting a new session.`;
    }
    if (lang === "tr") {
      return `⚠ Bağlam penceresi neredeyse dolu (%${pctInt}) — otomatik sıkıştırma veya kırpma her an tetiklenebilir. Şimdi sıkıştırmayı veya yeni sohbet açmayı düşünün.`;
    }
    if (lang === "vi") {
      return `⚠ Cửa sổ ngữ cảnh gần đầy (${pctInt}%) — tự động nén hoặc cắt bớt có thể kích hoạt bất cứ lúc nào. Nên nén ngay hoặc mở cuộc trò chuyện mới.`;
    }
    if (lang === "ko") {
      return `⚠ 컨텍스트 창이 거의 가득 찼습니다(${pctInt}%) — 언제든 자동 압축이나 잘림이 발생할 수 있습니다. 지금 압축하거나 새 대화를 시작하세요.`;
    }
    if (lang === "pt-BR") {
      return `⚠ A janela de contexto está quase cheia (${pctInt}%) — a compactação automática ou o corte pode ocorrer a qualquer momento. Considere compactar agora ou iniciar uma nova conversa.`;
    }
    if (lang === "ru") {
      return `⚠ Окно контекста почти заполнено (${pctInt}%) — в любой момент может сработать автосжатие или обрезка. Рекомендуется сжать сейчас или начать новый чат.`;
    }
    if (lang === "es") {
      return `⚠ La ventana de contexto está casi llena (${pctInt}%) — la compactación automática o el recorte pueden activarse en cualquier momento. Considera compactar ahora o iniciar un nuevo chat.`;
    }
    if (lang === "de") {
      return `⚠ Das Kontextfenster ist fast voll (${pctInt}%) — Auto-Komprimierung oder Kürzung kann jederzeit greifen. Jetzt komprimieren oder neuen Chat starten empfohlen.`;
    }
    if (lang === "fr") {
      return `⚠ La fenêtre de contexte est presque pleine (${pctInt} %) — un compactage automatique ou une troncature peut se déclencher à tout moment. Pensez à compacter maintenant ou à démarrer un nouveau chat.`;
    }
    if (lang === "id") {
      return `⚠ Jendela konteks hampir penuh (${pctInt}%) — pemadatan otomatis atau pemotongan dapat terjadi kapan saja. Pertimbangkan meringkas sekarang atau memulai chat baru.`;
    }
    if (lang === "th") {
      return `⚠ หน้าต่างบริบทใกล้เต็มแล้ว (${pctInt}%) — ระบบอาจบีบอัดอัตโนมัติหรือตัดข้อความได้ทุกเมื่อ แนะนำให้บีบอัดตอนนี้หรือเริ่มแชทใหม่`;
    }
    if (lang === "it") {
      return `⚠ La finestra di contesto è quasi piena (${pctInt}%) — la compattazione automatica o il troncamento può attivarsi in qualsiasi momento. Valuta di compattare ora o aprire una nuova chat.`;
    }
    if (lang === "pl") {
      return `⚠ Okno kontekstu jest prawie pełne (${pctInt}%) — automatyczna kompresja lub przycięcie może uruchomić się w każdej chwili. Rozważ kompresję teraz lub nowy czat.`;
    }
    if (lang === "ar") {
      return `⚠ نافذة السياق شبه ممتلئة (${pctInt}%) — قد يبدأ الضغط التلقائي أو الاقتطاع في أي لحظة. يُنصح بالضغط الآن أو بدء محادثة جديدة.`;
    }
    if (lang === "uk") {
      return `⚠ Вікно контексту майже заповнене (${pctInt}%) — у будь-який момент може спрацювати автостиснення або обрізання. Рекомендуємо стиснути зараз або почати новий чат.`;
    }
    if (lang === "he") {
      return `⚠ חלון ההקשר כמעט מלא (${pctInt}%) — דחיסה אוטומטית או חיתוך עלולים להתרחש בכל רגע. מומלץ לדחוס כעת או לפתוח צ'אט חדש.`;
    }
    if (lang === "ms") {
      return `⚠ Tetingkap konteks hampir penuh (${pctInt}%) — pemampatan automatik atau pemotongan boleh berlaku bila-bila masa. Pertimbangkan untuk memampatkan sekarang atau memulakan sembang baharu.`;
    }
    if (lang === "ja") {
      return `⚠ コンテキスト上限間近（${pctInt}%）です。自動圧縮や切り詰めが発生する恐れがあるため、今すぐ圧縮するか新規チャットをおすすめします。`;
    }
    if (lang === "zh-Hant") {
      return `⚠ 上下文視窗已接近上限（${pctInt}%），隨時可能觸發自動壓縮或截斷，建議先一鍵壓縮保留關鍵上下文，或開啟新對話。`;
    }
    return `⚠ 上下文窗口已接近上限（${pctInt}%），随时可能触发自动压缩或截断，建议先一键压缩保留关键上下文，或开启新会话。`;
  }
  if (pct >= 75) {
    if (lang === "en") {
      return `ℹ Context is at ${pctInt}%, approaching auto-compaction. Compacting before the next long step helps avoid redundant input cost.`;
    }
    if (lang === "tr") {
      return `ℹ Bağlam %${pctInt} dolu ve otomatik sıkıştırmaya yaklaşıyor. Bir sonraki uzun adımdan önce sıkıştırmak gereksiz girdi maliyetini azaltır.`;
    }
    if (lang === "vi") {
      return `ℹ Ngữ cảnh đã dùng ${pctInt}%, sắp chạm ngưỡng tự động nén. Nén trước bước dài tiếp theo giúp tránh chi phí đầu vào lặp lại.`;
    }
    if (lang === "ko") {
      return `ℹ 컨텍스트 사용량이 ${pctInt}%에 도달해 자동 압축 임계값에 근접했습니다. 다음 긴 작업 전에 압축하면 중복 입력 비용을 줄일 수 있습니다.`;
    }
    if (lang === "pt-BR") {
      return `ℹ O contexto está em ${pctInt}%, aproximando-se da compactação automática. Compactar antes da próxima etapa longa ajuda a evitar custo redundante de entrada.`;
    }
    if (lang === "ru") {
      return `ℹ Контекст заполнен на ${pctInt}%, близко к автосжатию. Сжатие перед следующим длинным шагом поможет избежать лишнего расхода ввода.`;
    }
    if (lang === "es") {
      return `ℹ El contexto está al ${pctInt}%, cerca de la compactación automática. Compactar antes del siguiente paso largo ayuda a evitar costos redundantes de entrada.`;
    }
    if (lang === "de") {
      return `ℹ Kontext bei ${pctInt}%, nahe der Auto-Komprimierung. Vor dem nächsten großen Schritt zu komprimieren spart doppelte Input-Kosten.`;
    }
    if (lang === "fr") {
      return `ℹ Contexte à ${pctInt} %, proche du compactage automatique. Compacter avant la prochaine grande étape évite des coûts d'entrée redondants.`;
    }
    if (lang === "id") {
      return `ℹ Konteks di ${pctInt}%, mendekati pemadatan otomatis. Meringkas sebelum langkah panjang berikutnya membantu menghindari biaya input berulang.`;
    }
    if (lang === "th") {
      return `ℹ บริบทใช้ไป ${pctInt}% ใกล้ถึงเกณฑ์บีบอัดอัตโนมัติ การบีบอัดก่อนเริ่มขั้นตอนยาวถัดไปจะช่วยลดการคำนวณอินพุตซ้ำ`;
    }
    if (lang === "it") {
      return `ℹ Il contesto è al ${pctInt}%, vicino alla compattazione automatica. Compattare prima del prossimo passaggio lungo aiuta a evitare costi di input ridondanti.`;
    }
    if (lang === "pl") {
      return `ℹ Kontekst wynosi ${pctInt}% i zbliża się do automatycznej kompresji. Kompresja przed kolejnym długim krokiem pomaga uniknąć nadmiarowego zużycia wejścia.`;
    }
    if (lang === "ar") {
      return `ℹ السياق عند ${pctInt}% ويقترب من الضغط التلقائي. يساعد الضغط قبل الخطوة الطويلة التالية على تجنّب تكلفة الإدخال المتكرر.`;
    }
    if (lang === "uk") {
      return `ℹ Контекст заповнено на ${pctInt}%, близько до автостиснення. Стиснення перед наступним довгим кроком допоможе уникнути зайвих витрат вводу.`;
    }
    if (lang === "he") {
      return `ℹ ההקשר עומד על ${pctInt}% ומתקרב לדחיסה אוטומטית. דחיסה לפני השלב הארוך הבא תסייע למנוע עלות קלט כפולה.`;
    }
    if (lang === "ms") {
      return `ℹ Konteks berada pada ${pctInt}%, menghampiri pemampatan automatik. Memampatkan sebelum langkah panjang seterusnya membantu mengelakkan kos input berulang.`;
    }
    if (lang === "ja") {
      return `ℹ コンテキスト使用率が ${pctInt}% に達し、自動圧縮のしきい値に近づいています。長い作業の前に圧縮すると再入力コストを抑えられます。`;
    }
    if (lang === "zh-Hant") {
      return `ℹ 上下文已用 ${pctInt}%，臨近自動壓縮門檻；繼續長任務前建議先一鍵壓縮，減少後續重複輸入消耗。`;
    }
    return `ℹ 上下文已用 ${pctInt}%，临近自动压缩阈值；继续长任务前建议先一键压缩，减少后续重复输入消耗。`;
  }
  return "";
}

function formatSessionTotalsHeaderWeb(steps) {
  const lang = getDesktopUiLangWeb();
  if (lang === "en") {
    return steps > 0 ? `Session Total · ${steps} steps` : "Session Total";
  }
  if (lang === "tr") {
    return steps > 0 ? `Oturum Toplamı · ${steps} adım` : "Oturum Toplamı";
  }
  if (lang === "vi") {
    return steps > 0 ? `Tổng phiên · ${steps} bước` : "Tổng phiên";
  }
  if (lang === "ko") {
    return steps > 0 ? `세션 누적 · ${steps}단계` : "세션 누적";
  }
  if (lang === "pt-BR") {
    return steps > 0 ? `Total da sessão · ${steps} etapas` : "Total da sessão";
  }
  if (lang === "ru") {
    return steps > 0 ? `Итог сессии · ${steps} шаг.` : "Итог сессии";
  }
  if (lang === "es") {
    return steps > 0 ? `Total de sesión · ${steps} pasos` : "Total de sesión";
  }
  if (lang === "de") {
    return steps > 0 ? `Sitzung gesamt · ${steps} Schritte` : "Sitzung gesamt";
  }
  if (lang === "fr") {
    return steps > 0 ? `Total de la session · ${steps} ${steps === 1 ? "étape" : "étapes"}` : "Total de la session";
  }
  if (lang === "id") {
    return steps > 0 ? `Total sesi · ${steps} langkah` : "Total sesi";
  }
  if (lang === "th") {
    return steps > 0 ? `รวมทั้งเซสชัน · ${steps} ขั้นตอน` : "รวมทั้งเซสชัน";
  }
  if (lang === "it") {
    return steps > 0 ? `Totale sessione · ${steps} ${steps === 1 ? "passaggio" : "passaggi"}` : "Totale sessione";
  }
  if (lang === "pl") {
    return steps > 0 ? `Łącznie w sesji · ${steps} ${plPluralWeb(steps, "krok", "kroki", "kroków")}` : "Łącznie w sesji";
  }
  if (lang === "ar") {
    return steps > 0 ? `إجمالي الجلسة · ${arPluralWeb(steps, "0 خطوات", "خطوة واحدة", "خطوتان", `${steps} خطوات`, `${steps} خطوة`, `${steps} خطوة`)}` : "إجمالي الجلسة";
  }
  if (lang === "uk") {
    return steps > 0 ? `Разом за сесію · ${steps} ${ukPluralWeb(steps, "крок", "кроки", "кроків")}` : "Разом за сесію";
  }
  if (lang === "he") {
    return steps > 0 ? `סה"כ בסשן · ${steps} ${steps === 1 ? "שלב" : "שלבים"}` : `סה"כ בסשן`;
  }
  if (lang === "ms") {
    return steps > 0 ? `Jumlah Sesi · ${steps} langkah` : "Jumlah Sesi";
  }
  if (lang === "ja") {
    return steps > 0 ? `セッション累計 · ${steps} ステップ` : "セッション累計";
  }
  if (lang === "zh-Hant") {
    return steps > 0 ? `本對話累計 · ${steps} 步` : "本對話累計";
  }
  return steps > 0 ? `本会话累计 · ${steps} 步` : "本会话累计";
}

function updateContextMeterUI(meter, isRunning, hasPendingInteraction) {
  currentContextMeter = meter;
  if (typeof isRunning === "boolean") currentContextIsRunning = isRunning;
  if (typeof hasPendingInteraction === "boolean") currentContextHasPending = hasPendingInteraction;
  const ringBtn = document.getElementById("chat-context-ring-btn");
  const ringCircle = document.getElementById("context-ring-circle");
  const ringText = document.getElementById("context-ring-text");
  const cacheBadge = document.getElementById("context-cache-badge");
  const speedBadge = document.getElementById("context-speed-badge");

  if (!ringBtn || !meter) {
    if (ringBtn) ringBtn.classList.add("hidden");
    return;
  }

  const diag = getContextCacheDiagnostics(meter, currentContextIsRunning, currentContextHasPending);
  const shouldShow = window.CompactModePrefs
    ? window.CompactModePrefs.shouldShowContextMeter(meter, currentContextIsRunning, currentContextHasPending)
    : true;
  if (!shouldShow) {
    ringBtn.classList.add("hidden");
  } else {
    ringBtn.classList.remove("hidden");
  }
  const pct = Math.min(Math.max(meter.percentage || 0, 0), 100);
  if (ringCircle) {
    ringCircle.setAttribute("stroke-dasharray", `${pct.toFixed(1)}, 100`);
    ringCircle.classList.remove("warn", "danger");
    if (pct >= 90 || meter.isOverflow) {
      ringCircle.classList.add("danger");
    } else if (pct >= 70 || diag.hasWarning) {
      ringCircle.classList.add("warn");
    }
  }
  if (ringText) {
    ringText.textContent = `${Math.round(pct)}%`;
  }
  if (cacheBadge) {
    if (diag.isMissStreak) {
      cacheBadge.textContent = "⚠";
      cacheBadge.classList.remove("hidden");
    } else if (diag.staleIdleMinutes !== null) {
      cacheBadge.textContent = "❄";
      cacheBadge.classList.remove("hidden");
    } else {
      cacheBadge.textContent = "";
      cacheBadge.classList.add("hidden");
    }
  }
  if (speedBadge) {
    if ((currentContextIsRunning || meter.tokensPerSecond > 0) && meter.tokensPerSecond > 0) {
      speedBadge.textContent = `⚡ ${meter.tokensPerSecond.toFixed(1)} t/s`;
      speedBadge.classList.remove("hidden");
    } else {
      speedBadge.classList.add("hidden");
    }
  }

  if (typeof SubagentManager !== "undefined" && SubagentManager.parentId && meter.modelName) {
    const m = String(meter.modelName).trim();
    if (m && SubagentManager.model !== m) {
      SubagentManager.model = m;
      SubagentManager.applyReadOnly(currentContextIsRunning);
    }
  }

  // If audit modal is open, keep it fresh
  const sheet = document.getElementById("sheet-audit");
  if (sheet && !sheet.classList.contains("hidden")) {
    renderAuditSheetContent(meter);
  }
}

function formatAuditModelRouteWeb(meter) {
  const actual = String(meter?.modelName || "").trim();
  if (!actual) return { text: "", isRouted: false, title: "" };
  const requested = String(meter?.requestedModel || "").trim();
  let configured = "";
  if (!requested && typeof activeModel === "string" && activeModel && typeof modelDisplayName === "function") {
    const dn = String(modelDisplayName(activeModel) || "").trim();
    if (dn && dn !== activeModel) configured = dn;
  }
  const source = requested || configured;
  const norm = (s) => s.toLowerCase().replace(/\s+/g, " ").trim();
  const isRouted = Boolean(source && norm(source) !== norm(actual));
  const compact = (s) => (typeof formatFullNameToCompact === "function"
    ? formatFullNameToCompact(s).replace("· Orchestrator", "· Orch") || s
    : s);
  const text = isRouted ? `${compact(source)} → ${compact(actual)}` : actual;
  const title = isRouted ? `${source} → ${actual}` : actual;
  return { text, isRouted, title };
}

function renderAuditSheetContent(meter) {
  if (!meter) return;
  const routeEl = document.getElementById("audit-model-route");
  if (routeEl) {
    const route = formatAuditModelRouteWeb(meter);
    if (route.text) {
      routeEl.textContent = route.text;
      routeEl.title = route.title;
      routeEl.classList.toggle("is-routed", route.isRouted);
      routeEl.classList.remove("hidden");
    } else {
      routeEl.textContent = "";
      routeEl.title = "";
      routeEl.classList.remove("is-routed");
      routeEl.classList.add("hidden");
    }
  }
  const usedEl = document.getElementById("audit-used-tokens");
  const maxEl = document.getElementById("audit-max-tokens");
  const fillEl = document.getElementById("audit-progress-fill");
  const ttftEl = document.getElementById("audit-ttft-val");
  const tpsEl = document.getElementById("audit-tps-val");
  const durEl = document.getElementById("audit-stream-duration");
  const inpEl = document.getElementById("audit-input-tokens");
  const capEl = document.getElementById("audit-cache-tokens");
  const outEl = document.getElementById("audit-output-tokens");
  const thinkEl = document.getElementById("audit-thinking-tokens");
  const noticeEl = document.getElementById("audit-cache-notice");

  const fmtMeterInt = (v) => (window.I18n?.isAr?.() ? Number(v || 0).toLocaleString("ar-u-nu-latn") : (window.I18n?.isHe?.() ? Number(v || 0).toLocaleString("he-u-nu-latn") : Number(v || 0).toLocaleString()));
  const diag = getContextCacheDiagnostics(meter, currentContextIsRunning, currentContextHasPending);
  const pct = Math.min(Math.max(meter.percentage || 0, 0), 100);
  if (usedEl) usedEl.textContent = fmtMeterInt(meter.usedTokens || 0);
  if (maxEl) maxEl.textContent = meter.maxTokens >= 1000 ? `${Math.round(meter.maxTokens / 1000)}k` : String(meter.maxTokens || 200000);
  if (fillEl) {
    fillEl.style.width = `${pct}%`;
    fillEl.style.background =
      pct >= 90 || meter.isOverflow
        ? "var(--ios-red, #ff3b30)"
        : pct >= 70 || diag.hasWarning
          ? "var(--ios-orange, #ff9500)"
          : "var(--ios-green, #34c759)";
  }
  if (ttftEl) ttftEl.textContent = meter.timeToFirstTokenSec > 0 ? meter.timeToFirstTokenSec.toFixed(2) : "--";
  if (tpsEl) tpsEl.textContent = meter.tokensPerSecond > 0 ? meter.tokensPerSecond.toFixed(1) : "--";
  if (durEl) durEl.textContent = meter.streamingDurationSec > 0 ? meter.streamingDurationSec.toFixed(2) : "--";

  if (inpEl) inpEl.textContent = fmtMeterInt(meter.inputTokens || 0);
  if (capEl) {
    const baseText = fmtMeterInt(meter.cacheReadTokens || 0);
    capEl.textContent = diag.hitRate !== null ? `${baseText} (${Math.round(diag.hitRate)}%)` : baseText;
    const lowHit = diag.isMissStreak || (diag.hitRate !== null && (Number(meter.usedTokens) || 0) >= 24000 && diag.hitRate < 20);
    capEl.classList.toggle("audit-val-warn", lowHit);
  }
  if (outEl) outEl.textContent = fmtMeterInt(meter.outputTokens || 0);
  if (thinkEl) thinkEl.textContent = fmtMeterInt(meter.thinkingTokens || 0);
  updateAuditCacheTTLPillWeb(meter);

  const sessionSection = document.getElementById("audit-session-section");
  if (sessionSection) {
    const sessSteps = Number(meter.sessionSteps) || 0;
    const sessInp = Number(meter.sessionInputTokens) || 0;
    const sessCache = Number(meter.sessionCacheReadTokens) || 0;
    const sessOut = Number(meter.sessionOutputTokens) || 0;
    const sessThink = Number(meter.sessionThinkingTokens) || 0;
    const hasSessionTotals = sessSteps > 0 || sessInp + sessCache + sessOut + sessThink > 0;
    if (hasSessionTotals) {
      sessionSection.classList.remove("hidden");
      const titleEl = document.getElementById("audit-session-title");
      const costEl = document.getElementById("audit-session-cost");
      const sInpEl = document.getElementById("audit-session-input");
      const sCacheEl = document.getElementById("audit-session-cache");
      const sOutEl = document.getElementById("audit-session-output");
      const sThinkEl = document.getElementById("audit-session-thinking");
      if (titleEl) titleEl.textContent = formatSessionTotalsHeaderWeb(sessSteps);
      if (costEl) {
        const cost = Number(meter.sessionCostUsd) || 0;
        if (cost >= 0.01) {
          costEl.textContent = `≈ $${cost.toFixed(2)}`;
          costEl.classList.remove("hidden");
        } else {
          costEl.textContent = "";
          costEl.classList.add("hidden");
        }
      }
      if (sInpEl) sInpEl.textContent = fmtMeterInt(sessInp);
      if (sCacheEl) {
        let sessHitRate = null;
        if (typeof meter.sessionCacheHitRate === "number" && Number.isFinite(meter.sessionCacheHitRate)) {
          sessHitRate = Math.min(Math.max(meter.sessionCacheHitRate, 0), 100);
        } else if (sessInp + sessCache > 0) {
          sessHitRate = (sessCache / (sessInp + sessCache)) * 100;
        }
        const baseText = fmtMeterInt(sessCache);
        sCacheEl.textContent = sessHitRate !== null ? `${baseText} (${Math.round(sessHitRate)}%)` : baseText;
      }
      if (sOutEl) sOutEl.textContent = fmtMeterInt(sessOut);
      if (sThinkEl) sThinkEl.textContent = fmtMeterInt(sessThink);
      const splitWrap = document.getElementById("audit-subagent-split");
      if (splitWrap) {
        const subCount = Number(meter.subagentCount) || 0;
        const subTok = Number(meter.subagentTotalTokens) || 0;
        if (subCount > 0 || subTok > 0) {
          splitWrap.classList.remove("hidden");
          const lang = getDesktopUiLangWeb();
          const mainSteps = Number(meter.mainSessionSteps) || 0;
          const subSteps = Number(meter.subagentSteps) || 0;
          const mainTok = meter.mainSessionTotalTokens != null
            ? Number(meter.mainSessionTotalTokens) || 0
            : Math.max(0, (Number(meter.sessionTotalTokens) || (sessInp + sessCache + sessOut)) - subTok);
          const mainCost = Number(meter.mainSessionCostUsd) || 0;
          const subCost = Number(meter.subagentCostUsd) || 0;
          const nSub = Math.max(1, subCount);
          const mainLblEl = document.getElementById("audit-main-split-label");
          const subLblEl = document.getElementById("audit-sub-split-label");
          const mainValEl = document.getElementById("audit-main-split-val");
          const subValEl = document.getElementById("audit-sub-split-val");
          if (mainLblEl) {
            mainLblEl.textContent = lang === "en"
              ? (mainSteps > 0 ? `Main Chat (${mainSteps} steps)` : "Main Chat")
              : lang === "tr"
                ? (mainSteps > 0 ? `Ana Sohbet (${mainSteps} adım)` : "Ana Sohbet")
                : lang === "vi"
                  ? (mainSteps > 0 ? `Cuộc trò chuyện chính (${mainSteps} bước)` : "Cuộc trò chuyện chính")
                  : lang === "ko"
                    ? (mainSteps > 0 ? `메인 대화 (${mainSteps}단계)` : "메인 대화")
                    : lang === "pt-BR"
                      ? (mainSteps > 0 ? `Conversa principal (${mainSteps} etapas)` : "Conversa principal")
                      : lang === "ru"
                        ? (mainSteps > 0 ? `Основной чат (${mainSteps} шаг.)` : "Основной чат")
                        : lang === "es"
                          ? (mainSteps > 0 ? `Chat principal (${mainSteps} pasos)` : "Chat principal")
                          : lang === "de"
                            ? (mainSteps > 0 ? `Haupt-Chat (${mainSteps} Schritte)` : "Haupt-Chat")
                            : lang === "fr"
                              ? (mainSteps > 0 ? `Chat principal (${mainSteps} ${mainSteps === 1 ? "étape" : "étapes"})` : "Chat principal")
                              : lang === "id"
                                ? (mainSteps > 0 ? `Chat utama (${mainSteps} langkah)` : "Chat utama")
                                : lang === "th"
                                  ? (mainSteps > 0 ? `แชทหลัก (${mainSteps} ขั้นตอน)` : "แชทหลัก")
                                  : lang === "it"
                                    ? (mainSteps > 0 ? `Chat principale (${mainSteps} ${mainSteps === 1 ? "passaggio" : "passaggi"})` : "Chat principale")
                                    : lang === "pl"
                                      ? (mainSteps > 0 ? `Główny czat (${mainSteps} ${plPluralWeb(mainSteps, "krok", "kroki", "kroków")})` : "Główny czat")
                                      : lang === "ar"
                                        ? (mainSteps > 0 ? `المحادثة الرئيسية (${arPluralWeb(mainSteps, "0 خطوات", "خطوة واحدة", "خطوتان", `${mainSteps} خطوات`, `${mainSteps} خطوة`, `${mainSteps} خطوة`)})` : "المحادثة الرئيسية")
                                        : lang === "uk"
                                          ? (mainSteps > 0 ? `Основний чат (${mainSteps} ${ukPluralWeb(mainSteps, "крок", "кроки", "кроків")})` : "Основний чат")
                                          : lang === "he"
                                            ? (mainSteps > 0 ? `צ'אט ראשי (${mainSteps} ${mainSteps === 1 ? "שלב" : "שלבים"})` : "צ'אט ראשי")
                                            : lang === "ms"
                                              ? (mainSteps > 0 ? `Sembang Utama (${mainSteps} langkah)` : "Sembang Utama")
                                              : lang === "ja"
                        ? (mainSteps > 0 ? `メイン会話 (${mainSteps} ステップ)` : "メイン会話")
                        : lang === "zh-Hant"
                          ? (mainSteps > 0 ? `主對話（${mainSteps} 步）` : "主對話")
                          : (mainSteps > 0 ? `主对话（${mainSteps} 步）` : "主对话");
          }
          if (subLblEl) {
            subLblEl.textContent = lang === "en"
              ? (subSteps > 0 ? `Subagents ×${nSub} (${subSteps} steps)` : `Subagents ×${nSub}`)
              : lang === "tr"
                ? (subSteps > 0 ? `Alt Ajanlar ×${nSub} (${subSteps} adım)` : `Alt Ajanlar ×${nSub}`)
                : lang === "vi"
                  ? (subSteps > 0 ? `Tác nhân con ×${nSub} (${subSteps} bước)` : `Tác nhân con ×${nSub}`)
                  : lang === "ko"
                    ? (subSteps > 0 ? `서브에이전트 ×${nSub} (${subSteps}단계)` : `서브에이전트 ×${nSub}`)
                    : lang === "pt-BR"
                      ? (subSteps > 0 ? `Subagentes ×${nSub} (${subSteps} etapas)` : `Subagentes ×${nSub}`)
                      : lang === "ru"
                        ? (subSteps > 0 ? `Субагенты ×${nSub} (${subSteps} шаг.)` : `Субагенты ×${nSub}`)
                        : lang === "es"
                          ? (subSteps > 0 ? `Subagentes ×${nSub} (${subSteps} pasos)` : `Subagentes ×${nSub}`)
                          : lang === "de"
                            ? (subSteps > 0 ? `Subagenten ×${nSub} (${subSteps} Schritte)` : `Subagenten ×${nSub}`)
                            : lang === "fr"
                              ? (subSteps > 0 ? `Sous-agents ×${nSub} (${subSteps} ${subSteps === 1 ? "étape" : "étapes"})` : `Sous-agents ×${nSub}`)
                              : lang === "id"
                                ? (subSteps > 0 ? `Sub-agen ×${nSub} (${subSteps} langkah)` : `Sub-agen ×${nSub}`)
                                : lang === "th"
                                  ? (subSteps > 0 ? `ซับเอเจนต์ ×${nSub} (${subSteps} ขั้นตอน)` : `ซับเอเจนต์ ×${nSub}`)
                                  : lang === "it"
                                    ? (subSteps > 0 ? `Sub-agenti ×${nSub} (${subSteps} ${subSteps === 1 ? "passaggio" : "passaggi"})` : `Sub-agenti ×${nSub}`)
                                    : lang === "pl"
                                      ? (subSteps > 0 ? `Subagenci ×${nSub} (${subSteps} ${plPluralWeb(subSteps, "krok", "kroki", "kroków")})` : `Subagenci ×${nSub}`)
                                      : lang === "ar"
                                        ? (subSteps > 0 ? `الوكلاء الفرعيون ×${nSub} (${arPluralWeb(subSteps, "0 خطوات", "خطوة واحدة", "خطوتان", `${subSteps} خطوات`, `${subSteps} خطوة`, `${subSteps} خطوة`)})` : `الوكلاء الفرعيون ×${nSub}`)
                                        : lang === "uk"
                                          ? (subSteps > 0 ? `Субагенти ×${nSub} (${subSteps} ${ukPluralWeb(subSteps, "крок", "кроки", "кроків")})` : `Субагенти ×${nSub}`)
                                          : lang === "he"
                                            ? (subSteps > 0 ? `תת-סוכנים ×${nSub} (${subSteps} ${subSteps === 1 ? "שלב" : "שלבים"})` : `תת-סוכנים ×${nSub}`)
                                            : lang === "ms"
                                              ? (subSteps > 0 ? `Sub-ejen ×${nSub} (${subSteps} langkah)` : `Sub-ejen ×${nSub}`)
                                              : lang === "ja"
                        ? (subSteps > 0 ? `サブエージェント ×${nSub} (${subSteps} ステップ)` : `サブエージェント ×${nSub}`)
                        : lang === "zh-Hant"
                          ? (subSteps > 0 ? `子代理 ×${nSub}（${subSteps} 步）` : `子代理 ×${nSub}`)
                          : (subSteps > 0 ? `子智能体 ×${nSub}（${subSteps} 步）` : `子智能体 ×${nSub}`);
          }
          const fmtAuditInt = (v) => (lang === "ar" ? v.toLocaleString("ar-u-nu-latn") : (lang === "he" ? v.toLocaleString("he-u-nu-latn") : v.toLocaleString()));
          if (mainValEl) {
            mainValEl.textContent = mainCost >= 0.01 ? `${fmtAuditInt(mainTok)} (≈ $${mainCost.toFixed(2)})` : fmtAuditInt(mainTok);
          }
          if (subValEl) {
            subValEl.textContent = subCost >= 0.01 ? `${fmtAuditInt(subTok)} (≈ $${subCost.toFixed(2)})` : fmtAuditInt(subTok);
          }
        } else {
          splitWrap.classList.add("hidden");
        }
      }
    } else {
      sessionSection.classList.add("hidden");
    }
  }

  const compactedBadge = document.getElementById("audit-compacted-badge");
  if (compactedBadge) {
    compactedBadge.classList.toggle("hidden", !meter.compacted);
  }

  const breakdownDetails = document.getElementById("audit-breakdown-details");
  const breakdownBody = document.getElementById("audit-breakdown-body");
  if (breakdownDetails && breakdownBody) {
    const bd = meter.breakdown;
    const cats = bd && Array.isArray(bd.categories) ? bd.categories : [];
    const tops = bd && Array.isArray(bd.topConsumers) ? bd.topConsumers : [];
    if (cats.length > 0) {
      breakdownDetails.classList.remove("hidden");
      const p4 = (zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms) => window.I18n?.pick
        ? window.I18n.pick(zhHans, zhHant, en, ja, tr, vi, ko, ptBR, ru, es, de, fr, id, th, it, pl, ar, uk, he, ms)
        : (window.I18n?.isZhHant?.() ? zhHant : (window.I18n?.isZhHans?.() ? zhHans : (window.I18n?.isJa?.() ? ja : (window.I18n?.isTr?.() ? (tr || en) : (window.I18n?.isVi?.() ? (vi || en) : (window.I18n?.isKo?.() ? (ko || en) : (window.I18n?.isPtBR?.() ? (ptBR || en) : (window.I18n?.isRu?.() ? (ru || en) : (window.I18n?.isEs?.() ? (es || en) : (window.I18n?.isDe?.() ? (de || en) : (window.I18n?.isFr?.() ? (fr || en) : (window.I18n?.isId?.() ? (id || en) : (window.I18n?.isTh?.() ? (th || en) : (window.I18n?.isIt?.() ? (it || en) : (window.I18n?.isPl?.() ? (pl || en) : (window.I18n?.isAr?.() ? (ar || en) : (window.I18n?.isUk?.() ? (uk || en) : (window.I18n?.isHe?.() ? (he || en) : (window.I18n?.isMs?.() ? (ms || en) : en)))))))))))))))))));
      const catMeta = {
        tools: { color: "#ff9500", label: p4("工具与命令", "工具與命令", "Tools & Output", "ツール出力", "Araçlar ve Çıktı", "Công cụ & Đầu ra", "도구 및 출력", "Ferramentas e saída", "Инструменты и вывод", "Herramientas y salida", "Tools & Ausgabe", "Outils et sorties", "Alat & Output", "เครื่องมือและผลลัพธ์", "Strumenti e output", "Narzędzia i wyniki", "الأدوات والمخرجات", "Інструменти й вивід", "כלים ופלט", "Alat & Output") },
        conversation: { color: "#007aff", label: p4("对话正文", "對話正文", "Conversation", "会話履歴", "Sohbet", "Cuộc trò chuyện", "대화", "Conversa", "Диалог", "Conversación", "Gespräch", "Conversation", "Percakapan", "บทสนทนา", "Conversazione", "Rozmowa", "المحادثة", "Діалог", "שיחה", "Perbualan") },
        thinking: { color: "#6366f1", label: p4("深度思考", "深度思考", "Thinking", "思考プロセス", "Düşünme", "Suy luận", "사고 과정", "Raciocínio", "Размышление", "Razonamiento", "Denken", "Réflexion", "Berpikir", "การคิดวิเคราะห์", "Riflessione", "Myślenie", "التفكير", "Міркування", "חשיבה", "Pemikiran") },
        system_attachments: { color: "#0ea5e9", label: p4("系统与附件", "系統與附件", "System & Files", "システム・添付", "Sistem ve Dosyalar", "Hệ thống & Tệp", "시스템 및 파일", "Sistema e arquivos", "Система и файлы", "Sistema y archivos", "System & Dateien", "Système et fichiers", "Sistem & File", "ระบบและไฟล์", "Sistema e file", "System i pliki", "النظام والملفات", "Система та файли", "מערכת וקבצים", "Sistem & Fail") }
      };
      const fmtTok = (n) => (typeof formatTokensCompact === "function" ? formatTokensCompact(n) : String(n || 0));
      const barSegs = cats
        .filter((c) => (Number(c.percent) || 0) > 0.2)
        .map((c) => {
          const meta = Object.prototype.hasOwnProperty.call(catMeta, c.key) ? catMeta[c.key] : { color: "#8e8e93", label: c.key };
          return `<span class="audit-breakdown-seg" style="flex:${Math.max(1.5, Number(c.percent) || 0)};background:${meta.color};"></span>`;
        })
        .join("");
      const catRows = cats
        .map((c) => {
          const meta = Object.prototype.hasOwnProperty.call(catMeta, c.key) ? catMeta[c.key] : { color: "#8e8e93", label: c.key };
          return `
            <div class="audit-breakdown-cat-row">
              <span class="audit-cat-dot" style="background:${meta.color};"></span>
              <span class="audit-cat-name">${escapeHtml(meta.label)}</span>
              <strong class="audit-cat-val">${escapeHtml(fmtTok(c.tokens))}</strong>
              <span class="audit-cat-pct">${Math.round(Number(c.percent) || 0)}%</span>
            </div>
          `;
        })
        .join("");
      let topHtml = "";
      if (tops.length > 0) {
        const topTitle = p4("占用最高 Top 3", "佔用最高 Top 3", "Top 3 Heaviest Steps", "消費量 Top 3 ステップ", "En Yoğun 3 Adım", "Top 3 bước tốn nhiều nhất", "상위 3개 최대 소비 단계", "Top 3 etapas mais pesadas", "Топ-3 самых тяжёлых шага", "Los 3 pasos más pesados", "Top 3 schwerste Schritte", "Top 3 des étapes les plus lourdes", "3 Langkah Terberat", "3 ขั้นตอนที่ใช้มากที่สุด", "Top 3 passaggi più pesanti", "Top 3 najcięższe kroki", "أثقل 3 خطوات استهلاكًا", "Топ-3 найважчі кроки", "3 השלבים הכבדים ביותר", "3 Langkah Terberat");
        const topRows = tops.slice(0, 3).map((item, idx) => {
          const stepAttr = Number.isFinite(Number(item.stepIndex)) ? ` data-step-index="${Number(item.stepIndex)}"` : "";
          const msgAttr = item.messageId ? ` data-msg-id="${escapeHtml(item.messageId)}"` : "";
          return `
            <button type="button" class="audit-consumer-row"${stepAttr}${msgAttr}>
              <span class="audit-consumer-rank">#${idx + 1}</span>
              <span class="audit-consumer-label">${escapeHtml(item.label || item.kind || "Step")}</span>
              <span class="audit-consumer-tok">~${escapeHtml(fmtTok(item.tokens))}</span>
            </button>
          `;
        }).join("");
        topHtml = `<div class="audit-top-title">${escapeHtml(topTitle)}</div><div class="audit-top-list">${topRows}</div>`;
      }
      breakdownBody.innerHTML = `<div class="audit-breakdown-bar">${barSegs}</div><div class="audit-breakdown-cats">${catRows}</div>${topHtml}`;
      breakdownBody.querySelectorAll(".audit-consumer-row").forEach((btn) => {
        btn.addEventListener("click", () => {
          const stepIdx = btn.getAttribute("data-step-index");
          closeAuditSheet();
          if (stepIdx !== null) {
            const streamRoot = document.getElementById("messages-stream");
            let target = streamRoot?.querySelector(`[data-step-index="${CSS.escape(stepIdx)}"]`) || null;
            if (!target && streamRoot) {
              const numIdx = Number(stepIdx);
              if (Number.isFinite(numIdx)) {
                const rows = Array.from(streamRoot.querySelectorAll("[data-step-index]"));
                for (let i = rows.length - 1; i >= 0; i--) {
                  const rowIdx = Number(rows[i].getAttribute("data-step-index"));
                  if (Number.isFinite(rowIdx) && rowIdx <= numIdx) {
                    target = rows[i];
                    break;
                  }
                }
              }
            }
            if (target) {
              target.scrollIntoView({ behavior: "smooth", block: "center" });
            }
          }
        });
      });
    } else {
      breakdownDetails.classList.add("hidden");
      breakdownBody.innerHTML = "";
    }
  }

  if (noticeEl) {
    const noticeText = formatCacheNoticeWeb(diag, meter);
    if (noticeText) {
      noticeEl.textContent = noticeText;
      noticeEl.classList.remove("hidden");
    } else {
      noticeEl.textContent = "";
      noticeEl.classList.add("hidden");
    }
  }
}

function openAuditSheet() {
  const sheet = document.getElementById("sheet-audit");
  if (!sheet) return;
  if (currentContextMeter) {
    renderAuditSheetContent(currentContextMeter);
  }
  sheet.classList.remove("hidden");
  if (auditSheetTickTimer) clearInterval(auditSheetTickTimer);
  auditSheetTickTimer = setInterval(() => {
    const el = document.getElementById("sheet-audit");
    if (!el || el.classList.contains("hidden")) {
      clearInterval(auditSheetTickTimer);
      auditSheetTickTimer = null;
      return;
    }
    if (currentContextMeter) updateAuditCacheTTLPillWeb(currentContextMeter);
  }, 1000);
}

function closeAuditSheet() {
  if (auditSheetTickTimer) {
    clearInterval(auditSheetTickTimer);
    auditSheetTickTimer = null;
  }
  const sheet = document.getElementById("sheet-audit");
  if (sheet) sheet.classList.add("hidden");
}

function sendCompactCommand() {
  closeAuditSheet();
  if (typeof sendMessage === "function") {
    const known = (typeof slashState !== "undefined" && Array.isArray(slashState.commands))
      ? slashState.commands.find((c) => (c?.name || "").toLowerCase() === "compact")
      : null;
    const compactCmd = known || { name: "compact", title: "compact", icon: "collapse_all", kind: "system" };
    sendMessage({ overrideText: "", overrideSlashes: [compactCmd], preserveDraft: true });
  }
}

document.addEventListener("DOMContentLoaded", () => {
  const ringBtn = document.getElementById("chat-context-ring-btn");
  if (ringBtn) ringBtn.addEventListener("click", openAuditSheet);

  const closeBtn = document.getElementById("btn-audit-close");
  if (closeBtn) closeBtn.addEventListener("click", closeAuditSheet);

  const compactBtn = document.getElementById("btn-audit-compact");
  if (compactBtn) compactBtn.addEventListener("click", sendCompactCommand);

  const sheet = document.getElementById("sheet-audit");
  if (sheet) {
    sheet.addEventListener("click", (e) => {
      if (e.target === sheet) closeAuditSheet();
    });
  }
});

// ==================== 方案 A 语音通话气泡（/voice/chats + 实时转录聚合） ====================

const voiceChatMessagesByCascade = new Map();
const MAX_VOICE_CHAT_CACHE_CASCADES = 64;

function syncVoiceChatMessagesFromServer(cascadeId, serverMessages) {
  if (!cascadeId || !Array.isArray(serverMessages)) return;
  const voiceItems = [];
  for (const m of serverMessages) {
    if (!m || !m.voiceChat) continue;
    voiceItems.push({
      type: "user",
      id: m.id || `voice-chat-${voiceItems.length}`,
      text: m.text || m.content || "",
      timestamp: m.timestamp || m.voiceChat.startedAt || "",
      voiceChat: m.voiceChat,
      isVoicePrompt: true,
    });
  }
  if (voiceItems.length > 0) {
    if (voiceChatMessagesByCascade.has(cascadeId)) voiceChatMessagesByCascade.delete(cascadeId);
    while (voiceChatMessagesByCascade.size >= MAX_VOICE_CHAT_CACHE_CASCADES) {
      const oldest = voiceChatMessagesByCascade.keys().next().value;
      if (oldest === undefined) break;
      voiceChatMessagesByCascade.delete(oldest);
    }
    voiceChatMessagesByCascade.set(cascadeId, voiceItems);
  } else {
    voiceChatMessagesByCascade.delete(cascadeId);
  }
}

function getVoiceChatItemsForCascade(cascadeId) {
  if (!cascadeId) return [];
  const persisted = voiceChatMessagesByCascade.get(cascadeId) || [];
  const out = persisted.slice();
  if (typeof WebVoiceCallManager !== "undefined" && typeof WebVoiceCallManager.getPendingVoiceBubbleItem === "function") {
    const liveItem = WebVoiceCallManager.getPendingVoiceBubbleItem(cascadeId, persisted);
    if (liveItem) out.push(liveItem);
  }
  return out;
}

function rerenderCurrentWebVoiceView() {
  if (!activeCascadeId) return;
  const cached = typeof getSessionStepsCache === "function" ? getSessionStepsCache(activeCascadeId) : null;
  const steps = Array.isArray(cached?.steps) ? cached.steps : [];
  const running = Boolean(cached?.isRunning || isCascadeRunning(activeCascadeId));
  scheduleRenderMessages(steps, running);
}

function isWebVoicePromptText(raw) {
  const s = String(raw || "").trim();
  if (!s) return false;
  return (
    s.includes("<talker_agent_context>") ||
    s.includes("</talker_agent_context>") ||
    s.includes("<voice_call_context>") ||
    s.includes("</voice_call_context>") ||
    s.includes("<voice_barge_in_context>") ||
    s.includes("</voice_barge_in_context>") ||
    s.includes("<voice_instructions>") ||
    s.includes("</voice_instructions>") ||
    ((s.includes("talker:") || s.includes("voice:")) && (s.includes("user:") || s.includes("[202")))
  );
}

function cleanWebVoiceTranscriptText(raw) {
  const trimmed = String(raw || "").trim();
  if (!trimmed) return "";
  let text = trimmed;
  const ctxMatch = trimmed.match(/<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>([\s\S]*?)(?:<\/(?:talker_agent_context|voice_call_context|voice_barge_in_context)>|$)/i);
  if (ctxMatch && ctxMatch[1] && ctxMatch[1].trim()) {
    text = ctxMatch[1].trim();
  } else {
    text = text
      .replace(/<(?:voice_instructions|instructions)>[\s\S]*?(?:<\/(?:voice_instructions|instructions)>|(?=<(?:talker_agent_context|voice_call_context|voice_barge_in_context)>)|$)/gi, "")
      .replace(/<\/?(?:voice_instructions|instructions|talker_agent_context|voice_call_context|voice_barge_in_context)>/gi, "");
  }
  const out = [];
  const userLbl = typeof t === "function" ? t("用户") : "用户";
  const agentLbl = typeof t === "function" ? t("智能体") : "智能体";
  for (const rawLine of text.split(/\r?\n/)) {
    let line = rawLine.trim().replace(/^\[\d{4}[-/]\d{2}[-/]\d{2}[ T][^\]]+\]\s*|^\[\d{2}:\d{2}(?::\d{2})?\]\s*/, "").trim();
    if (!line) continue;
    const roleMatch = line.match(/^(user|human|me|用户|我|talker|voice|agent|assistant|ai|智能体|助手|语音)\s*[:：]\s*(.*)$/i);
    if (roleMatch) {
      const roleKey = roleMatch[1].toLowerCase();
      let content = (roleMatch[2] || "").trim().replace(/^"+|"+$/g, "").trim();
      if (!content) continue;
      const prefix = ["user", "human", "me", "用户", "我"].includes(roleKey) ? `${userLbl}: ` : `${agentLbl}: `;
      const formatted = `${prefix}${content}`;
      if (out[out.length - 1] !== formatted) out.push(formatted);
    } else if (out.length > 0) {
      out[out.length - 1] += "\n" + line.replace(/^"+|"+$/g, "").trim();
    }
  }
  return out.join("\n\n");
}

function mergeVoiceItemsIntoWebRenderItems(items, voiceItems) {
  if (!Array.isArray(voiceItems) || voiceItems.length === 0) return items;
  const out = Array.isArray(items) ? items.slice() : [];
  const parseTs = (ts) => {
    if (!ts) return NaN;
    const ms = Date.parse(ts);
    return Number.isFinite(ms) ? ms : NaN;
  };
  const dropIdx = new Set();
  const replaceAt = new Map();
  const unmatched = [];

  for (const vi of voiceItems) {
    const startMs = parseTs(vi.voiceChat?.startedAt || vi.timestamp);
    const stopMs = parseTs(vi.voiceChat?.stoppedAt);
    if (!Number.isFinite(startMs)) {
      unmatched.push(vi);
      continue;
    }
    const winStart = startMs - 15000;
    const winEnd = Number.isFinite(stopMs) ? stopMs + 30000 : Infinity;
    let firstMatch = -1;
    for (let i = 0; i < out.length; i++) {
      if (dropIdx.has(i) || replaceAt.has(i)) continue;
      const it = out[i];
      if (!it || it.type !== "user" || !(it.isVoicePrompt || isWebVoicePromptText(it.text))) continue;
      const tMs = parseTs(it.timestamp);
      if (!Number.isFinite(tMs) || tMs < winStart || tMs > winEnd) continue;
      if (firstMatch < 0) firstMatch = i;
      else dropIdx.add(i);
    }
    if (firstMatch >= 0) {
      replaceAt.set(firstMatch, vi);
    } else {
      unmatched.push(vi);
    }
  }

  const merged = [];
  for (let i = 0; i < out.length; i++) {
    if (dropIdx.has(i)) continue;
    merged.push(replaceAt.has(i) ? replaceAt.get(i) : out[i]);
  }
  for (const vi of unmatched) {
    const startMs = parseTs(vi.voiceChat?.startedAt || vi.timestamp);
    if (!Number.isFinite(startMs) || merged.length === 0) {
      merged.push(vi);
      continue;
    }
    let pos = merged.length;
    for (let i = 0; i < merged.length; i++) {
      const tMs = parseTs(merged[i]?.timestamp || merged[i]?.startedAt);
      if (Number.isFinite(tMs) && tMs > startMs) {
        pos = i;
        break;
      }
    }
    merged.splice(pos, 0, vi);
  }
  merged._activeFocus = items?._activeFocus || "";
  merged._activeFocusStartedAt = items?._activeFocusStartedAt || "";
  return merged;
}

function formatWebVoiceDuration(sec) {
  if (!sec || sec <= 0) return "";
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  const raw = m > 0 ? `${m}分${String(s).padStart(2, "0")}秒` : `${s}秒`;
  return typeof t === "function" ? t(raw) : raw;
}

function formatWebVoiceClock(iso) {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function buildVoicePlanABubbleHtml(item, fallbackBodyText) {
  const tr = (s) => (typeof t === "function" ? t(s) : s);
  const vc = item.voiceChat || null;
  const isLive = Boolean(item.isLiveVoice);
  const lines = Array.isArray(vc?.lines) ? vc.lines.filter(l => l && String(l.text || "").trim()) : [];
  const summaryLead = String(vc?.summary || "").trim();
  const summaryPoints = Array.isArray(vc?.summaryPoints) ? vc.summaryPoints.map(p => String(p || "").trim()).filter(Boolean) : [];
  const isSummaryPending = Boolean(vc?.summaryPending && !summaryLead && summaryPoints.length === 0);
  const cleanedFallback = lines.length === 0 ? cleanWebVoiceTranscriptText(fallbackBodyText) : "";

  const durText = formatWebVoiceDuration(vc?.durationSec || 0);
  const startClock = formatWebVoiceClock(vc?.startedAt || item.timestamp);
  const baseTitle = tr(isLive ? "语音通话中" : (vc ? "语音通话" : "语音交互"));
  const headerParts = [baseTitle];
  if (startClock) headerParts.push(startClock);
  if (durText) headerParts.push(durText);
  const headerText = headerParts.join(" · ");

  const displaySummaryLead = summaryLead
    ? (window.AIAssist?.getCachedVoiceSummary?.(summaryLead) || summaryLead)
    : "";

  let previewLine = displaySummaryLead;
  const previewUsesSummary = Boolean(summaryLead);
  if (!previewLine) {
    if (isLive) {
      const lastSpoken = [...lines].reverse().find(l => l.role === "user" || l.role === "ai");
      if (lastSpoken) previewLine = `${lastSpoken.role === "user" ? tr("我") : "AI"}: ${lastSpoken.text}`;
    } else if (isSummaryPending) {
      const firstUser = lines.find(l => l.role === "user");
      previewLine = firstUser ? firstUser.text : tr("正在生成通话摘要…");
    } else {
      const firstSpoken = lines.find(l => l.role === "user") || lines.find(l => l.role === "ai");
      if (firstSpoken) previewLine = firstSpoken.text;
    }
  }

  // Export clean transcript for copy/markdown action bar
  if (lines.length > 0) {
    const rawCopy = lines.map(l => l.role === "work" ? `[${l.text}]` : `${l.role === "user" ? `${tr("用户")}: ` : `${tr("智能体")}: `}${l.text}`).join("\n\n");
    setMessageRawMarkdown(item.id, displaySummaryLead ? `${displaySummaryLead}\n\n${rawCopy}` : rawCopy);
  } else if (cleanedFallback) {
    setMessageRawMarkdown(item.id, cleanedFallback);
  }

  const voiceIconSvg = '<svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style="flex-shrink:0"><rect x="3" y="9" width="2.6" height="6" rx="1.3"/><rect x="7.8" y="5" width="2.6" height="14" rx="1.3"/><rect x="12.6" y="7.5" width="2.6" height="9" rx="1.3"/><path d="M19 4l.8 2.2L22 7l-2.2.8L19 10l-.8-2.2L16 7l2.2-.8L19 4z"/></svg>';
  const chevronSvg = '<svg class="voice-call-bubble-chevron" width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><polyline points="6 9 12 15 18 9"></polyline></svg>';

  let summaryBoxHtml = "";
  if (summaryLead || summaryPoints.length > 0 || isSummaryPending) {
    const ptsHtml = summaryPoints.length > 0
      ? `<ul class="voice-call-summary-points">${summaryPoints.map(p => {
          const disp = window.AIAssist?.getCachedVoiceSummary?.(p) || p;
          return `<li data-raw-summary="${escapeHtml(p)}">${escapeHtml(disp)}</li>`;
        }).join("")}</ul>`
      : "";
    const leadHtml = summaryLead
      ? `<div class="voice-call-summary-lead" data-raw-summary="${escapeHtml(summaryLead)}">${escapeHtml(displaySummaryLead)}</div>`
      : (isSummaryPending ? `<div class="voice-call-summary-lead" style="opacity:0.82;">${escapeHtml(tr("正在生成通话摘要…"))}</div>` : "");
    summaryBoxHtml = `<div class="voice-call-summary-box"><div class="voice-call-summary-label">${escapeHtml(tr("通话摘要"))}</div>${leadHtml}${ptsHtml}</div>`;
  }

  let bodyLinesHtml = "";
  if (lines.length > 0) {
    bodyLinesHtml = `<div class="voice-call-lines">${lines.map(ln => {
      if (ln.role === "work") {
        return `<div class="voice-call-work-divider">${escapeHtml(ln.text)}</div>`;
      }
      const isUser = ln.role === "user";
      const clk = formatWebVoiceClock(ln.time);
      return `<div class="voice-call-line"><div class="voice-call-line-head"><span class="voice-call-role-pill ${isUser ? "user" : "ai"}">${escapeHtml(isUser ? tr("我") : "AI")}</span>${clk ? `<span class="voice-call-line-time">${escapeHtml(clk)}</span>` : ""}</div><div class="voice-call-line-text">${escapeHtml(ln.text)}</div></div>`;
    }).join("")}</div>`;
  } else if (cleanedFallback) {
    bodyLinesHtml = `<div class="voice-call-line-text">${escapeHtml(cleanedFallback)}</div>`;
  }

  const previewRawAttr = previewUsesSummary ? ` data-raw-summary="${escapeHtml(summaryLead)}"` : "";
  const previewHtml = previewLine ? `<div class="voice-call-bubble-preview" data-i18n-skip="1"${previewRawAttr}>${escapeHtml(previewLine)}</div>` : "";
  const canExpand = Boolean(summaryBoxHtml || bodyLinesHtml);
  const bodyHtml = canExpand ? `<div class="voice-call-bubble-body" data-i18n-skip="1">${summaryBoxHtml}${bodyLinesHtml}</div>` : "";

  return `<div class="bubble voice-call-bubble" data-action="toggle-voice-call" role="button" tabindex="0" aria-expanded="false"><div class="voice-call-bubble-header" data-i18n-skip="1">${voiceIconSvg}<span class="voice-call-bubble-title">${escapeHtml(headerText)}</span>${canExpand ? chevronSvg : ""}</div>${previewHtml}${bodyHtml}</div>`;
}


