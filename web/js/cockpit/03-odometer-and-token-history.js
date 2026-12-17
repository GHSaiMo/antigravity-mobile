// ==========================================================================
// Token History & 52-Week Heatmap Module
// ==========================================================================

const TOKEN_HISTORY_REFRESH_INTERVAL_MS = 15 * 1000; // 15s cooldown aligned with gateway incremental cache
const TOKEN_HISTORY_CACHE_STORAGE_KEY = "mgy.token_history_cache_v1";
let currentTokenHistory = null;
let lastTokenHistoryFetchAt = 0;
let isFetchingTokenHistory = false;
let selectedHeatCell = null;
let tokenHistoryCacheHydrated = false;

function hydrateTokenHistoryFromCacheIfNeeded() {
  if (currentTokenHistory || tokenHistoryCacheHydrated) return false;
  tokenHistoryCacheHydrated = true;
  try {
    const raw = localStorage.getItem(TOKEN_HISTORY_CACHE_STORAGE_KEY);
    if (!raw) return false;
    const parsed = JSON.parse(raw);
    if (parsed && parsed.summary && typeof parsed.summary === "object") {
      currentTokenHistory = parsed;
      // Keep lastTokenHistoryFetchAt = 0 so entering the tab still triggers a fresh background fetch.
      return true;
    }
  } catch (_) {}
  return false;
}

function persistTokenHistoryCache(data) {
  if (!data || !data.summary) return;
  try {
    localStorage.setItem(TOKEN_HISTORY_CACHE_STORAGE_KEY, JSON.stringify(data));
  } catch (_) {}
}

// ==========================================================================
// Mechanical Odometer Rolling Numbers (aligned with iOS & Android OdometerMath)
// ==========================================================================

function isAsciiDigitChar(ch) {
  if (!ch || ch.length !== 1) return false;
  const code = ch.charCodeAt(0);
  return code >= 48 && code <= 57;
}

function tokenizeOdometerText(text) {
  const chars = Array.from(String(text || ""));
  const firstDigitIdx = chars.findIndex(isAsciiDigitChar);
  if (firstDigitIdx < 0) {
    return { prefix: chars, body: [], hasDigits: false };
  }
  return {
    prefix: chars.slice(0, firstDigitIdx),
    body: chars.slice(firstDigitIdx),
    hasDigits: true
  };
}

function extractTrailingLetters(body) {
  const out = [];
  for (let i = body.length - 1; i >= 0; i--) {
    if (/[A-Za-z]/.test(body[i])) {
      out.push(body[i]);
    } else {
      break;
    }
  }
  return out.reverse().join("");
}

function planOdometerTransition(oldText, newText, oldNumeric, newNumeric) {
  const oldTok = tokenizeOdometerText(oldText);
  const newTok = tokenizeOdometerText(newText);
  if (!oldTok.hasDigits || !newTok.hasDigits) {
    return { direction: 1, prefix: newTok.prefix, slots: [] };
  }

  let direction = 1;
  if (typeof oldNumeric === "number" && Number.isFinite(oldNumeric) &&
      typeof newNumeric === "number" && Number.isFinite(newNumeric) &&
      oldNumeric !== newNumeric) {
    direction = newNumeric > oldNumeric ? 1 : -1;
  } else if (oldText !== newText) {
    direction = newText > oldText ? 1 : -1;
  }

  const oldCharByRight = new Map();
  const oldCount = oldTok.body.length;
  for (let i = 0; i < oldCount; i++) {
    oldCharByRight.set(oldCount - 1 - i, oldTok.body[i]);
  }

  const oldUnit = extractTrailingLetters(oldTok.body);
  const newUnit = extractTrailingLetters(newTok.body);
  let hasHigherChange = (oldCount !== newTok.body.length) || (oldUnit !== newUnit);

  const slots = [];
  let animatedOrder = 0;
  const newCount = newTok.body.length;

  for (let i = 0; i < newCount; i++) {
    const ch = newTok.body[i];
    const rightIdx = newCount - 1 - i;
    const oldCh = oldCharByRight.get(rightIdx);

    if (isAsciiDigitChar(ch)) {
      const newDigit = ch.charCodeAt(0) - 48;
      if (oldCh !== undefined && isAsciiDigitChar(oldCh)) {
        const oldDigit = oldCh.charCodeAt(0) - 48;
        const rawDelta = direction >= 0
          ? (newDigit - oldDigit + 10) % 10
          : (oldDigit - newDigit + 10) % 10;
        let steps = 0;
        if (rawDelta !== 0) {
          hasHigherChange = true;
          steps = direction >= 0 ? rawDelta : -rawDelta;
        } else if (hasHigherChange) {
          steps = direction >= 0 ? 10 : -10;
        }
        const order = steps !== 0 ? animatedOrder++ : -1;
        slots.push({
          kind: "digit",
          rightIdx,
          oldChar: oldCh,
          char: ch,
          startDigit: oldDigit,
          endDigit: newDigit,
          steps,
          order
        });
      } else {
        hasHigherChange = true;
        const steps = direction >= 0 ? 3 : -3;
        const startDigit = ((newDigit - steps) % 10 + 10) % 10;
        const order = animatedOrder++;
        slots.push({
          kind: "digit",
          rightIdx,
          oldChar: String(startDigit),
          char: ch,
          startDigit,
          endDigit: newDigit,
          steps,
          order
        });
      }
    } else {
      // Reset carry propagation across separate numbers in multi-number strings (e.g. "¥12.3 · Ultra 9.6x").
      if (ch !== "." && ch !== ",") {
        hasHigherChange = false;
      }
      const changedSymbol = oldCh !== undefined && oldCh !== ch && !isAsciiDigitChar(oldCh);
      const order = changedSymbol ? animatedOrder++ : -1;
      slots.push({
        kind: "symbol",
        rightIdx,
        oldChar: changedSymbol ? oldCh : ch,
        char: ch,
        steps: changedSymbol ? (direction >= 0 ? 1 : -1) : 0,
        order
      });
    }
  }

  return { direction, prefix: newTok.prefix, slots };
}

function odometerDurationMs(steps) {
  const absSteps = Math.abs(steps);
  if (absSteps <= 2) return 460;
  if (absSteps <= 6) return 620;
  return 760;
}

function odometerDelayMs(order) {
  if (order <= 0) return 0;
  return Math.min(160, order * 32);
}

function prefersReducedMotion() {
  try {
    return Boolean(typeof window !== "undefined" && window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches);
  } catch (_) {
    return false;
  }
}

function setOdometerText(el, newText, numericValue = null, opts = {}) {
  if (!el) return;
  const textStr = String(newText ?? "");
  const prevText = el.dataset ? el.dataset.odometerText : undefined;
  const prevNumRaw = el.dataset ? el.dataset.odometerNum : undefined;
  const prevNum = prevNumRaw !== undefined && prevNumRaw !== "" ? Number(prevNumRaw) : null;

  if (el._odometerSettleTimer) {
    clearTimeout(el._odometerSettleTimer);
    el._odometerSettleTimer = null;
  }

  if (el.dataset) {
    el.dataset.odometerText = textStr;
    el.dataset.odometerNum = (typeof numericValue === "number" && Number.isFinite(numericValue)) ? String(numericValue) : "";
  }

  const canAnimate = opts.animate !== false
    && !prefersReducedMotion()
    && typeof prevText === "string"
    && prevText !== ""
    && prevText !== "--"
    && prevText !== textStr
    && el.offsetParent !== null;

  if (!canAnimate) {
    el.classList.remove("odometer-host");
    el.removeAttribute("aria-label");
    el.textContent = textStr;
    return;
  }

  const plan = planOdometerTransition(prevText, textStr, prevNum, numericValue);
  const hasAnyMotion = plan.slots.some((s) => s.steps !== 0);
  if (!hasAnyMotion) {
    el.classList.remove("odometer-host");
    el.removeAttribute("aria-label");
    el.textContent = textStr;
    return;
  }

  const frag = document.createDocumentFragment();
  for (const ch of plan.prefix) {
    const span = document.createElement("span");
    span.className = "odometer-static";
    span.setAttribute("aria-hidden", "true");
    span.textContent = ch;
    frag.appendChild(span);
  }

  const pendingAnimations = [];
  let maxFinishMs = 0;

  for (const slot of plan.slots) {
    if (slot.steps === 0) {
      const span = document.createElement("span");
      span.className = "odometer-static";
      span.setAttribute("aria-hidden", "true");
      span.textContent = slot.char;
      frag.appendChild(span);
      continue;
    }

    const absSteps = Math.abs(slot.steps);
    const durMs = slot.kind === "symbol" ? 360 : odometerDurationMs(slot.steps);
    const delayMs = odometerDelayMs(slot.order);
    if (durMs + delayMs > maxFinishMs) maxFinishMs = durMs + delayMs;

    const slotEl = document.createElement("span");
    slotEl.className = "odometer-slot is-rolling";
    slotEl.setAttribute("aria-hidden", "true");

    const stripEl = document.createElement("span");
    stripEl.className = "odometer-strip";

    const cells = [];
    if (slot.kind === "digit") {
      if (slot.steps > 0) {
        for (let k = 0; k <= absSteps; k++) {
          cells.push(String((slot.startDigit + k) % 10));
        }
      } else {
        // Decreasing: stack [endDigit ... startDigit] top-to-bottom, start at bottom, roll down to top (0).
        for (let k = absSteps; k >= 0; k--) {
          cells.push(String(((slot.startDigit - k) % 10 + 10) % 10));
        }
      }
    } else {
      if (slot.steps > 0) {
        cells.push(slot.oldChar, slot.char);
      } else {
        cells.push(slot.char, slot.oldChar);
      }
    }

    for (const label of cells) {
      const cellEl = document.createElement("span");
      cellEl.className = "odometer-cell";
      cellEl.textContent = label;
      stripEl.appendChild(cellEl);
    }

    const startOffsetEm = slot.steps > 0 ? 0 : -(absSteps * 1.18);
    const endOffsetEm = slot.steps > 0 ? -(absSteps * 1.18) : 0;
    stripEl.style.transform = `translate3d(0, ${startOffsetEm}em, 0)`;
    stripEl.style.setProperty("--odo-dur", `${durMs}ms`);
    stripEl.style.setProperty("--odo-delay", `${delayMs}ms`);

    slotEl.appendChild(stripEl);
    frag.appendChild(slotEl);
    pendingAnimations.push({ stripEl, endOffsetEm });
  }

  el.classList.add("odometer-host");
  el.setAttribute("aria-label", textStr);
  el.textContent = "";
  el.appendChild(frag);

  // Flush initial start positions once, then transition compositor transforms to targets.
  void el.offsetHeight;
  for (const item of pendingAnimations) {
    item.stripEl.classList.add("is-animating");
    item.stripEl.style.transform = `translate3d(0, ${item.endOffsetEm}em, 0)`;
  }

  el._odometerSettleTimer = setTimeout(() => {
    el._odometerSettleTimer = null;
    if (el.dataset && el.dataset.odometerText === textStr) {
      el.classList.remove("odometer-host");
      el.removeAttribute("aria-label");
      el.textContent = textStr;
    }
  }, maxFinishMs + 80);
}

if (typeof window !== "undefined") {
  window.MgyOdometer = {
    tokenizeOdometerText,
    planOdometerTransition,
    setOdometerText
  };
}

function isTokenHistoryStale() {
  if (!currentTokenHistory) return true;
  if (lastTokenHistoryFetchAt <= 0) return true;
  const elapsed = Date.now() - lastTokenHistoryFetchAt;
  return elapsed < 0 || elapsed >= TOKEN_HISTORY_REFRESH_INTERVAL_MS;
}

function isTokenHistoryTabVisible() {
  const sheet = document.getElementById("sheet-quota");
  const historyContent = document.getElementById("quota-tab-history");
  return !!(
    sheet &&
    !sheet.classList.contains("hidden") &&
    historyContent &&
    !historyContent.classList.contains("hidden")
  );
}

function refreshTokenHistoryIfStale() {
  if (isTokenHistoryStale()) {
    fetchTokenHistory(false);
  }
}

function initQuotaTabs() {
  const bar = document.getElementById("quota-segmented-bar");
  if (!bar) return;

  const btns = bar.querySelectorAll(".sheet-segment-btn");
  btns.forEach((btn) => {
    btn.addEventListener("click", () => {
      const targetTab = btn.getAttribute("data-tab");
      switchQuotaSheetTab(targetTab);
    });
  });
}

function formatTokensCompact(n) {
  if (n == null || isNaN(n)) return "0";
  if (n >= 1e9) return (n / 1e9).toFixed(2) + "B";
  if (n >= 1e6) return (n / 1e6).toFixed(2) + "M";
  if (n >= 1e3) return (n / 1e3).toFixed(1) + "k";
  return String(n);
}

async function fetchTokenHistory(force = false) {
  if (isFetchingTokenHistory) return;
  const hydrated = hydrateTokenHistoryFromCacheIfNeeded();
  if (hydrated && currentTokenHistory && isTokenHistoryTabVisible()) {
    renderTokenHistory(currentTokenHistory, { animate: false });
  }
  if (!force && !isTokenHistoryStale()) {
    renderTokenHistory(currentTokenHistory, { animate: false });
    return;
  }
  isFetchingTokenHistory = true;
  try {
    const resp = await fetch("/api/v1/cockpit/tokens/history" + (force ? "?force=true" : ""));
    if (!resp.ok) throw new Error("HTTP " + resp.status);
    const data = await resp.json();
    currentTokenHistory = data;
    lastTokenHistoryFetchAt = Date.now();
    persistTokenHistoryCache(data);
    renderTokenHistory(data, { animate: true });
  } catch (err) {
    console.warn("[TokenHistory] Failed to load token history:", err);
  } finally {
    isFetchingTokenHistory = false;
  }
}

// 11 档人类经典名著与知识库阶梯（与 iOS / Android 共享统一常数与阶梯，每档倍数收敛在 0.6~20×）
const GLOBAL_BOOK_TIERS = [
  {
    maxTokens: 200000,
    books: [
      { tokens: 25000, zh: "《小王子》", zhHant: "《小王子》", en: "The Little Prince", ja: "『星の王子さま』", tr: "Küçük Prens", vi: "Hoàng Tử Bé", ko: "『어린 왕자』", ptBR: "O Pequeno Príncipe", ru: "«Маленький принц»", es: "El Principito", de: "Der kleine Prinz", fr: "« Le Petit Prince »", id: "Pangeran Cilik", th: "เจ้าชายน้อย", it: "Il Piccolo Principe", pl: "„Małego Księcia”", ar: "«الأمير الصغير»", uk: "«Маленький принц»", he: "״הנסיך הקטן״", ms: "Putera Kecil", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "法国 · 圣埃克苏佩里", oZhHant: "法國 · 聖修伯里", oEn: "France · Antoine de Saint-Exupéry", oJa: "フランス · サン＝テグジュペリ", oTr: "Fransa · Antoine de Saint-Exupéry", oVi: "Pháp · Antoine de Saint-Exupéry", oKo: "프랑스 · 앙투안 드 생텍쥐페리", oPtBR: "França · Antoine de Saint-Exupéry", oRu: "Франция · Антуан де Сент-Экзюпери", oEs: "Francia · Antoine de Saint-Exupéry", oDe: "Frankreich · Antoine de Saint-Exupéry", oFr: "France · Antoine de Saint-Exupéry", oId: "Prancis · Antoine de Saint-Exupéry", oTh: "ฝรั่งเศส · อ็องตวน เดอ แซ็งแตกซูเปรี", oIt: "Francia · Antoine de Saint-Exupéry", oPl: "Francja · Antoine de Saint-Exupéry", oAr: "فرنسا · أنطوان دو سانت إكزوبيري", oUk: "Франція · Антуан де Сент-Екзюпері", oHe: "צרפת · אנטואן דה סנט-אכזופרי", oMs: "Perancis · Antoine de Saint-Exupéry" },
      { tokens: 30000, zh: "《变形记》", zhHant: "《變形記》", en: "The Metamorphosis", ja: "『変身』", tr: "Dönüşüm", vi: "Hóa Thân", ko: "『변신』", ptBR: "A Metamorfose", ru: "«Превращение»", es: "La metamorfosis", de: "Die Verwandlung", fr: "« La Métamorphose »", id: "Metamorfosis", th: "กลายพันธุ์", it: "La metamorfosi", pl: "„Przemiany”", ar: "«المسخ»", uk: "«Перевтілення»", he: "״הגלגול״", ms: "Metamorfosis", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "捷克/奥地利 · 卡夫卡", oZhHant: "捷克/奧地利 · 卡夫卡", oEn: "Bohemia · Franz Kafka", oJa: "チェコ · フランツ・カフカ", oTr: "Bohemya · Franz Kafka", oVi: "Bohemia · Franz Kafka", oKo: "보헤미아 · 프란츠 카프카", oPtBR: "Boêmia · Franz Kafka", oRu: "Богемия · Франц Кафка", oEs: "Bohemia · Franz Kafka", oDe: "Böhmen · Franz Kafka", oFr: "Bohême · Franz Kafka", oId: "Bohemia · Franz Kafka", oTh: "โบฮีเมีย · ฟรันซ์ คาฟคา", oIt: "Boemia · Franz Kafka", oPl: "Czechy · Franz Kafka", oAr: "بوهيميا · فرانتس كافكا", oUk: "Богемія · Франц Кафка", oHe: "בוהמיה · פרנץ קפקא", oMs: "Bohemia · Franz Kafka" },
      { tokens: 35000, zh: "《老人与海》", zhHant: "《老人與海》", en: "The Old Man and the Sea", ja: "『老人と海』", tr: "Yaşlı Adam ve Deniz", vi: "Ông Già và Biển Cả", ko: "『노인과 바다』", ptBR: "O Velho e o Mar", ru: "«Старик и море»", es: "El viejo y el mar", de: "Der alte Mann und das Meer", fr: "« Le Vieil Homme et la Mer »", id: "Lelaki Tua dan Laut", th: "เฒ่าผจญทะเล", it: "Il vecchio e il mare", pl: "„Starego człowieka i morza”", ar: "«الشيخ والبحر»", uk: "«Старий і море»", he: "״הזקן והים״", ms: "Orang Tua dan Laut", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 海明威", oZhHant: "美國 · 海明威", oEn: "USA · Ernest Hemingway", oJa: "アメリカ · ヘミングウェイ", oTr: "ABD · Ernest Hemingway", oVi: "Mỹ · Ernest Hemingway", oKo: "미국 · 어니스트 헤밍웨이", oPtBR: "EUA · Ernest Hemingway", oRu: "США · Эрнест Хемингуэй", oEs: "EE. UU. · Ernest Hemingway", oDe: "USA · Ernest Hemingway", oFr: "États-Unis · Ernest Hemingway", oId: "AS · Ernest Hemingway", oTh: "สหรัฐอเมริกา · เออร์เนสต์ เฮมิงเวย์", oIt: "USA · Ernest Hemingway", oPl: "USA · Ernest Hemingway", oAr: "الولايات المتحدة · إرنست همنغواي", oUk: "США · Ернест Гемінґвей", oHe: "ארה״ב · ארנסט המינגוויי", oMs: "AS · Ernest Hemingway" }
    ]
  },
  {
    maxTokens: 1000000,
    books: [
      { tokens: 40000, zh: "《动物农场》", zhHant: "《動物農莊》", en: "Animal Farm", ja: "『動物農場』", tr: "Hayvan Çiftliği", vi: "Trại Súc Vật", ko: "『동물농장』", ptBR: "A Revolução dos Bichos", ru: "«Скотный двор»", es: "Rebelión en la granja", de: "Farm der Tiere", fr: "« La Ferme des animaux »", id: "Animal Farm", th: "แอนิมอลฟาร์ม", it: "La fattoria degli animali", pl: "„Folwarku zwierzęcego”", ar: "«مزرعة الحيوان»", uk: "«Колгосп тварин»", he: "״חוות החיות״", ms: "Ladang Haiwan", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "英国 · 乔治·奥威尔", oZhHant: "英國 · 喬治·歐威爾", oEn: "UK · George Orwell", oJa: "イギリス · ジョージ・オーウェル", oTr: "Birleşik Krallık · George Orwell", oVi: "Anh · George Orwell", oKo: "영국 · 조지 오웰", oPtBR: "Reino Unido · George Orwell", oRu: "Великобритания · Джордж Оруэлл", oEs: "Reino Unido · George Orwell", oDe: "UK · George Orwell", oFr: "Royaume-Uni · George Orwell", oId: "Inggris · George Orwell", oTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", oIt: "Regno Unito · George Orwell", oPl: "Wielka Brytania · George Orwell", oAr: "المملكة المتحدة · جورج أورويل", oUk: "Велика Британія · Джордж Орвелл", oHe: "בריטניה · ג׳ורג׳ אורוול", oMs: "UK · George Orwell" },
      { tokens: 55000, zh: "《牧羊少年奇幻之旅》", zhHant: "《牧羊少年奇幻之旅》", en: "The Alchemist", ja: "『アルケミスト』", tr: "Simyacı", vi: "Nhà Giả Kim", ko: "『연금술사』", ptBR: "O Alquimista", ru: "«Алхимик»", es: "El alquimista", de: "Der Alchimist", fr: "« L'Alchimiste »", id: "Sang Alkemis", th: "ขุมทรัพย์สุดปลายฝัน", it: "L'alchimista", pl: "„Alchemika”", ar: "«الخيميائي»", uk: "«Алхімік»", he: "״האלכימאי״", ms: "Sang Alkimia", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "巴西 · 保罗·柯艾略", oZhHant: "巴西 · 保羅·科爾賀", oEn: "Brazil · Paulo Coelho", oJa: "ブラジル · パウロ・コエーリョ", oTr: "Brezilya · Paulo Coelho", oVi: "Brazil · Paulo Coelho", oKo: "브라질 · 파울로 코엘료", oPtBR: "Brasil · Paulo Coelho", oRu: "Бразилия · Пауло Коэльо", oEs: "Brasil · Paulo Coelho", oDe: "Brasilien · Paulo Coelho", oFr: "Brésil · Paulo Coelho", oId: "Brasil · Paulo Coelho", oTh: "บราซิล · เปาโล โคเอลโญ", oIt: "Brasile · Paulo Coelho", oPl: "Brazylia · Paulo Coelho", oAr: "البرازيل · باولو كويلو", oUk: "Бразилія · Пауло Коельйо", oHe: "ברזיל · פאולו קואלו", oMs: "Brazil · Paulo Coelho" },
      { tokens: 65000, zh: "《了不起的盖茨比》", zhHant: "《大亨小傳》", en: "The Great Gatsby", ja: "『グレート・ギャツビー』", tr: "Muhteşem Gatsby", vi: "Đại Gia Gatsby", ko: "『위대한 개츠비』", ptBR: "O Grande Gatsby", ru: "«Великий Гэтсби»", es: "El gran Gatsby", de: "Der große Gatsby", fr: "« Gatsby le Magnifique »", id: "The Great Gatsby", th: "รักเธอสุดที่รัก (The Great Gatsby)", it: "Il grande Gatsby", pl: "„Wielkiego Gatsby'ego”", ar: "«غاتسبي العظيم»", uk: "«Великий Гетсбі»", he: "״גטסבי הגדול״", ms: "The Great Gatsby", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 菲茨杰拉德", oZhHant: "美國 · 費茲傑羅", oEn: "USA · F. Scott Fitzgerald", oJa: "アメリカ · フィッツジェラルド", oTr: "ABD · F. Scott Fitzgerald", oVi: "Mỹ · F. Scott Fitzgerald", oKo: "미국 · F. 스콧 피츠제럴드", oPtBR: "EUA · F. Scott Fitzgerald", oRu: "США · Ф. Скотт Фицджеральд", oEs: "EE. UU. · F. Scott Fitzgerald", oDe: "USA · F. Scott Fitzgerald", oFr: "États-Unis · F. Scott Fitzgerald", oId: "AS · F. Scott Fitzgerald", oTh: "สหรัฐอเมริกา · เอฟ. สก็อตต์ ฟิตซ์เจอรัลด์", oIt: "USA · F. Scott Fitzgerald", oPl: "USA · F. Scott Fitzgerald", oAr: "الولايات المتحدة · ف. سكوت فيتزجيرالد", oUk: "США · Ф. Скотт Фіцджеральд", oHe: "ארה״ב · פ. סקוט פיצג׳רלד", oMs: "AS · F. Scott Fitzgerald" }
    ]
  },
  {
    maxTokens: 4000000,
    books: [
      { tokens: 130000, zh: "《一九八四》", zhHant: "《一九八四》", en: "1984", ja: "『1984年』", tr: "1984", vi: "1984", ko: "『1984』", ptBR: "1984", ru: "«1984»", es: "1984", de: "1984", fr: "« 1984 »", id: "1984", th: "1984", it: "1984", pl: "„Roku 1984”", ar: "«1984»", uk: "«1984»", he: "״1984״", ms: "1984", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "英国 · 乔治·奥威尔", oZhHant: "英國 · 喬治·歐威爾", oEn: "UK · George Orwell", oJa: "イギリス · ジョージ・オーウェル", oTr: "Birleşik Krallık · George Orwell", oVi: "Anh · George Orwell", oKo: "영국 · 조지 오웰", oPtBR: "Reino Unido · George Orwell", oRu: "Великобритания · Джордж Оруэлл", oEs: "Reino Unido · George Orwell", oDe: "UK · George Orwell", oFr: "Royaume-Uni · George Orwell", oId: "Inggris · George Orwell", oTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", oIt: "Regno Unito · George Orwell", oPl: "Wielka Brytania · George Orwell", oAr: "المملكة المتحدة · جورج أورويل", oUk: "Велика Британія · Джордж Орвелл", oHe: "בריטניה · ג׳ורג׳ אורוול", oMs: "UK · George Orwell" },
      { tokens: 190000, zh: "《百年孤独》", zhHant: "《百年孤寂》", en: "One Hundred Years of Solitude", ja: "『百年の孤独』", tr: "Yüzyıllık Yalnızlık", vi: "Trăm Năm Cô Đơn", ko: "『백 년의 고독』", ptBR: "Cem Anos de Solidão", ru: "«Сто лет одиночества»", es: "Cien años de soledad", de: "Hundert Jahre Einsamkeit", fr: "« Cent ans de solitude »", id: "Seratus Tahun Kesunyian", th: "หนึ่งร้อยปีแห่งความโดดเดี่ยว", it: "Cent'anni di solitudine", pl: "„Stu lat samotności”", ar: "«مئة عام من العزلة»", uk: "«Сто років самотності»", he: "״מאה שנים של בדידות״", ms: "Seratus Tahun Kesunyian", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "哥伦比亚 · 加西亚·马尔克斯", oZhHant: "哥倫比亞 · 加西亞·馬奎斯", oEn: "Colombia · Gabriel García Márquez", oJa: "コロンビア · ガルシア＝マルケス", oTr: "Kolombiya · Gabriel García Márquez", oVi: "Colombia · Gabriel García Márquez", oKo: "콜롬비아 · 가브리엘 가르시아 마르케스", oPtBR: "Colômbia · Gabriel García Márquez", oRu: "Колумбия · Габриэль Гарсиа Маркес", oEs: "Colombia · Gabriel García Márquez", oDe: "Kolumbien · Gabriel García Márquez", oFr: "Colombie · Gabriel García Márquez", oId: "Kolombia · Gabriel García Márquez", oTh: "โคลอมเบีย · กาเบรียล การ์เซีย มาร์เกซ", oIt: "Colombia · Gabriel García Márquez", oPl: "Kolumbia · Gabriel García Márquez", oAr: "كولومبيا · غابرييل غارسيا ماركيز", oUk: "Колумбія · Габріель Гарсія Маркес", oHe: "קולומביה · גבריאל גרסיה מארקס", oMs: "Colombia · Gabriel García Márquez" },
      { tokens: 250000, zh: "《沙丘》", zhHant: "《沙丘》", en: "Dune", ja: "『デューン』", tr: "Dune", vi: "Xứ Cát", ko: "『듄』", ptBR: "Duna", ru: "«Дюна»", es: "Dune", de: "Der Wüstenplanet", fr: "« Dune »", id: "Dune", th: "ดูน (Dune)", it: "Dune", pl: "„Diuny”", ar: "«كثيب»", uk: "«Дюна»", he: "״חולית״", ms: "Dune", uZh: "本", uEn1: "copy of", uEnN: "copies of", uJa: "冊", uTr: "adet", uVi: "cuốn", uKo: "권", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "เล่ม", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "美国 · 弗兰克·赫伯特", oZhHant: "美國 · 法蘭克·赫伯特", oEn: "USA · Frank Herbert", oJa: "アメリカ · フランク・ハーバート", oTr: "ABD · Frank Herbert", oVi: "Mỹ · Frank Herbert", oKo: "미국 · 프랭크 허버트", oPtBR: "EUA · Frank Herbert", oRu: "США · Фрэнк Герберт", oEs: "EE. UU. · Frank Herbert", oDe: "USA · Frank Herbert", oFr: "États-Unis · Frank Herbert", oId: "AS · Frank Herbert", oTh: "สหรัฐอเมริกา · แฟรงก์ เฮอร์เบิร์ต", oIt: "USA · Frank Herbert", oPl: "USA · Frank Herbert", oAr: "الولايات المتحدة · فرانك هربرت", oUk: "США · Френк Герберт", oHe: "ארה״ב · פרנק הרברט", oMs: "AS · Frank Herbert" }
    ]
  },
  {
    maxTokens: 15000000,
    books: [
      { tokens: 520000, zh: "《堂吉诃德》", zhHant: "《唐吉訶德》", en: "Don Quixote", ja: "『ドン・キホーテ』", tr: "Don Kişot", vi: "Đôn Ki-hô-tê", ko: "『돈키호테』", ptBR: "Dom Quixote", ru: "«Дон Кихот»", es: "Don Quijote", de: "Don Quijote", fr: "« Don Quichotte »", id: "Don Quixote", th: "ดอนกิโฆเต้", it: "Don Chisciotte", pl: "„Don Kichota”", ar: "«دون كيخوتي»", uk: "«Дон Кіхот»", he: "״דון קישוט״", ms: "Don Quixote", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "西班牙 · 塞万提斯", oZhHant: "西班牙 · 塞萬提斯", oEn: "Spain · Miguel de Cervantes", oJa: "スペイン · セルバンテス", oTr: "İspanya · Miguel de Cervantes", oVi: "Tây Ban Nha · Miguel de Cervantes", oKo: "스페인 · 미겔 데 세르반테스", oPtBR: "Espanha · Miguel de Cervantes", oRu: "Испания · Мигель де Сервантес", oEs: "España · Miguel de Cervantes", oDe: "Spanien · Miguel de Cervantes", oFr: "Espagne · Miguel de Cervantes", oId: "Spanyol · Miguel de Cervantes", oTh: "สเปน · มิเกล เด เซร์บันเตส", oIt: "Spagna · Miguel de Cervantes", oPl: "Hiszpania · Miguel de Cervantes", oAr: "إسبانيا · ميغيل دي ثيربانتس", oUk: "Іспанія · Мігель де Сервантес", oHe: "ספרד · מיגל דה סרוואנטס", oMs: "Sepanyol · Miguel de Cervantes" },
      { tokens: 620000, zh: "《指环王》全套", zhHant: "《魔戒》全套", en: "The Lord of the Rings", ja: "『指輪物語』全巻", tr: "Yüzüklerin Efendisi", vi: "Chúa Tể Những Chiếc Nhẫn", ko: "『반지의 제왕』 전집", ptBR: "O Senhor dos Anéis", ru: "«Властелин колец»", es: "El Señor de los Anillos", de: "Der Herr der Ringe", fr: "« Le Seigneur des anneaux »", id: "The Lord of the Rings", th: "เดอะลอร์ดออฟเดอะริงส์", it: "Il Signore degli Anelli", pl: "„Władcy Pierścieni”", ar: "«سيد الخواتم»", uk: "«Володар перснів»", he: "״שר הטבעות״", ms: "The Lord of the Rings", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "edizione integrale de", uItN: "edizioni integrali de", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "英国 · 托尔金", oZhHant: "英國 · 托爾金", oEn: "UK · J.R.R. Tolkien", oJa: "イギリス · トールキン", oTr: "Birleşik Krallık · J.R.R. Tolkien", oVi: "Anh · J.R.R. Tolkien", oKo: "영국 · J.R.R. 톨킨", oPtBR: "Reino Unido · J.R.R. Tolkien", oRu: "Великобритания · Дж. Р. Р. Толкин", oEs: "Reino Unido · J.R.R. Tolkien", oDe: "UK · J.R.R. Tolkien", oFr: "Royaume-Uni · J.R.R. Tolkien", oId: "Inggris · J.R.R. Tolkien", oTh: "สหราชอาณาจักร · เจ.อาร์.อาร์. โทลคีน", oIt: "Regno Unito · J.R.R. Tolkien", oPl: "Wielka Brytania · J.R.R. Tolkien", oAr: "المملكة المتحدة · ج. ر. ر. تولكين", oUk: "Велика Британія · Дж. Р. Р. Толкін", oHe: "בריטניה · ג׳. ר. ר. טולקין", oMs: "UK · J.R.R. Tolkien" },
      { tokens: 730000, zh: "《悲惨世界》", zhHant: "《悲慘世界》", en: "Les Misérables", ja: "『レ・ミゼラブル』", tr: "Sefiller", vi: "Những Người Khốn Khổ", ko: "『레 미제라블』", ptBR: "Os Miseráveis", ru: "«Отверженные»", es: "Los miserables", de: "Die Elenden", fr: "« Les Misérables »", id: "Les Misérables", th: "เหยื่ออธรรม (Les Misérables)", it: "I miserabili", pl: "„Nędzników”", ar: "«البؤساء»", uk: "«Знедолені»", he: "״עלובי החיים״", ms: "Les Misérables", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia de", uItN: "copie de", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "法国 · 维克多·雨果", oZhHant: "法國 · 維克多·雨果", oEn: "France · Victor Hugo", oJa: "フランス · ヴィクトル・ユーゴー", oTr: "Fransa · Victor Hugo", oVi: "Pháp · Victor Hugo", oKo: "프랑스 · 빅토르 위고", oPtBR: "França · Victor Hugo", oRu: "Франция · Виктор Гюго", oEs: "Francia · Victor Hugo", oDe: "Frankreich · Victor Hugo", oFr: "France · Victor Hugo", oId: "Prancis · Victor Hugo", oTh: "ฝรั่งเศส · วิกตอร์ อูโก", oIt: "Francia · Victor Hugo", oPl: "Francja · Victor Hugo", oAr: "فرنسا · فيكتور هوغو", oUk: "Франція · Віктор Гюго", oHe: "צרפת · ויקטור הוגו", oMs: "Perancis · Victor Hugo" },
      { tokens: 780000, zh: "《战争与和平》", zhHant: "《戰爭與和平》", en: "War and Peace", ja: "『戦争と平和』", tr: "Savaş ve Barış", vi: "Chiến Tranh và Hòa Bình", ko: "『전쟁과 평화』", ptBR: "Guerra e Paz", ru: "«Война и мир»", es: "Guerra y paz", de: "Krieg und Frieden", fr: "« Guerre et Paix »", id: "Perang dan Damai", th: "สงครามและสันติภาพ", it: "Guerra e pace", pl: "„Wojny i pokoju”", ar: "«الحرب والسلم»", uk: "«Війна і мир»", he: "״מלחמה ושלום״", ms: "Perang dan Damai", uZh: "部", uEn1: "copy of", uEnN: "copies of", uJa: "部", uTr: "adet", uVi: "bộ", uKo: "부", uPt1: "exemplar de", uPtN: "exemplares de", uRu: "экз.", uEs1: "ejemplar de", uEsN: "ejemplares de", uDe1: "Exemplar von", uDeN: "Exemplare von", uFr1: "exemplaire de", uFrN: "exemplaires de", uId: "salinan", uTh: "ชุด", uIt1: "copia di", uItN: "copie di", uPl: "egz.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "прим.", uHe1: "עותק של", uHeN: "עותקים של", uMs: "naskhah", oZh: "俄国 · 列夫·托尔斯泰", oZhHant: "俄國 · 列夫·托爾斯泰", oEn: "Russia · Leo Tolstoy", oJa: "ロシア · レフ・トルストイ", oTr: "Rusya · Lev Tolstoy", oVi: "Nga · Lev Tolstoy", oKo: "러시아 · 레프 톨스토이", oPtBR: "Rússia · Liev Tolstói", oRu: "Россия · Лев Толстой", oEs: "Rusia · León Tolstói", oDe: "Russland · Leo Tolstoi", oFr: "Russie · Léon Tolstoï", oId: "Rusia · Leo Tolstoy", oTh: "รัสเซีย · เลโอ ตอลสตอย", oIt: "Russia · Lev Tolstoj", oPl: "Rosja · Lew Tołstoj", oAr: "روسيا · ليو تولستوي", oUk: "Росія · Лев Толстой", oHe: "רוסיה · לב טולסטוי", oMs: "Rusia · Leo Tolstoy" },
      { tokens: 850000, zh: "《三体》全套", zhHant: "《三體》全套", en: "The Three-Body Trilogy", ja: "『三体』三部作", tr: "Üç Cisim Problemi Üçlemesi", vi: "Tam Thể (Trọn bộ)", ko: "『삼체』 3부작", ptBR: "Trilogia O Problema dos Três Corpos", ru: "трилогии «Задача трёх тел»", es: "Trilogía El problema de los tres cuerpos", de: "Die Trisolaris-Trilogie", fr: "la trilogie « Le Problème à trois corps »", id: "Trilogi The Three-Body Problem", th: "ไตรภาคดาวซานถี่", it: "trilogia de Il problema dei tre corpi", pl: "trylogii „Problem trzech ciał”", ar: "ثلاثية «مشكلة الأجسام الثلاثة»", uk: "трилогії «Проблема трьох тіл»", he: "טרילוגיית ״בעיית שלושת הגופים״", ms: "Trilogi The Three-Body Problem", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "coffret de", uFrN: "coffrets de", uId: "set", uTh: "ชุด", uIt1: "cofanetto della", uItN: "cofanetti della", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "中国 · 刘慈欣", oZhHant: "中國 · 劉慈欣", oEn: "China · Liu Cixin", oJa: "中国 · 劉慈欣", oTr: "Çin · Liu Cixin", oVi: "Trung Quốc · Lưu Từ Hân", oKo: "중국 · 류츠신", oPtBR: "China · Liu Cixin", oRu: "Китай · Лю Цысинь", oEs: "China · Liu Cixin", oDe: "China · Liu Cixin", oFr: "Chine · Liu Cixin", oId: "Tiongkok · Liu Cixin", oTh: "จีน · หลิว ฉือซิน", oIt: "Cina · Liu Cixin", oPl: "Chiny · Liu Cixin", oAr: "الصين · ليو تسيشين", oUk: "Китай · Лю Цисінь", oHe: "סין · ליו צשין", oMs: "China · Liu Cixin" }
    ]
  },
  {
    maxTokens: 45000000,
    books: [
      { tokens: 1700000, zh: "《追忆似水年华》全套", zhHant: "《追憶似水年華》全套", en: "In Search of Lost Time", ja: "『失われた時を求めて』全巻", tr: "Kayıp Zamanın İzinde", vi: "Đi Tìm Thời Gian Đã Mất", ko: "『잃어버린 시간을 찾아서』 전집", ptBR: "Em Busca do Tempo Perdido", ru: "«В поисках утраченного времени»", es: "En busca del tiempo perdido", de: "Auf der Suche nach der verlorenen Zeit", fr: "« À la recherche du temps perdu »", id: "Mencari Waktu yang Hilang", th: "การตามหาเวลาที่สูญหาย", it: "Alla ricerca del tempo perduto", pl: "„W poszukiwaniu straconego czasu”", ar: "«البحث عن الزمن المفقود»", uk: "«У пошуках утраченого часу»", he: "״בעקבות הזמן האבוד״", ms: "Mencari Waktu yang Hilang", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "edizione integrale di", uItN: "edizioni integrali di", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "法国 · 马塞尔·普鲁斯特", oZhHant: "法國 · 馬塞爾·普魯斯特", oEn: "France · Marcel Proust", oJa: "フランス · マルセル・プルースト", oTr: "Fransa · Marcel Proust", oVi: "Pháp · Marcel Proust", oKo: "프랑스 · 마르셀 프루스트", oPtBR: "França · Marcel Proust", oRu: "Франция · Марсель Пруст", oEs: "Francia · Marcel Proust", oDe: "Frankreich · Marcel Proust", oFr: "France · Marcel Proust", oId: "Prancis · Marcel Proust", oTh: "ฝรั่งเศส · มาร์แซล พรุสต์", oIt: "Francia · Marcel Proust", oPl: "Francja · Marcel Proust", oAr: "فرنسا · مارسيل بروست", oUk: "Франція · Марсель Пруст", oHe: "צרפת · מרסל פרוסט", oMs: "Perancis · Marcel Proust" },
      { tokens: 2300000, zh: "《冰与火之歌》全套", zhHant: "《冰與火之歌》全套", en: "A Song of Ice and Fire", ja: "『氷と炎の歌』全巻", tr: "Buz ve Ateşin Şarkısı", vi: "Trò Chơi Vương Quyền (Trọn bộ)", ko: "『얼음과 불의 노래』 전집", ptBR: "As Crônicas de Gelo e Fogo", ru: "«Песнь льда и пламени»", es: "Canción de hielo y fuego", de: "Das Lied von Eis und Feuer", fr: "« Le Trône de fer »", id: "A Song of Ice and Fire", th: "มหาศึกชิงบัลลังก์", it: "Cronache del ghiaccio e del fuoco", pl: "„Pieśni lodu i ognia”", ar: "«أغنية الجليد والنار»", uk: "«Пісня льоду й полум’я»", he: "״שיר של אש ושל קרח״", ms: "A Song of Ice and Fire", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe von", uDeN: "Ausgaben von", uFr1: "intégrale de", uFrN: "intégrales de", uId: "set", uTh: "ชุด", uIt1: "ciclo completo delle", uItN: "cicli completi delle", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "美国 · 乔治·R·R·马丁", oZhHant: "美國 · 喬治·R·R·馬丁", oEn: "USA · George R.R. Martin", oJa: "アメリカ · ジョージ・R・R・マーティン", oTr: "ABD · George R.R. Martin", oVi: "Mỹ · George R.R. Martin", oKo: "미국 · 조지 R.R. 마틴", oPtBR: "EUA · George R.R. Martin", oRu: "США · Джордж Р. Р. Мартин", oEs: "EE. UU. · George R.R. Martin", oDe: "USA · George R.R. Martin", oFr: "États-Unis · George R.R. Martin", oId: "AS · George R.R. Martin", oTh: "สหรัฐอเมริกา · จอร์จ อาร์.อาร์. มาร์ติน", oIt: "USA · George R.R. Martin", oPl: "USA · George R.R. Martin", oAr: "الولايات المتحدة · جورج ر. ر. مارتن", oUk: "США · Джордж Р. Р. Мартін", oHe: "ארה״ב · ג׳ורג׳ ר. ר. מרטין", oMs: "AS · George R.R. Martin" }
    ]
  },
  {
    maxTokens: 350000000,
    books: [
      { tokens: 55000000, zh: "《大英百科全书》", zhHant: "《大英百科全書》", en: "Encyclopædia Britannica", ja: "『ブリタニカ百科事典』", tr: "Encyclopædia Britannica", vi: "Bách khoa toàn thư Britannica", ko: "『브리태니커 백과사전』", ptBR: "Encyclopædia Britannica", ru: "Британской энциклопедии", es: "la Encyclopædia Britannica", de: "Encyclopædia Britannica", fr: "l'Encyclopædia Britannica", id: "Encyclopædia Britannica", th: "สารานุกรมบริแทนนิกา", it: "Encyclopædia Britannica", pl: "Encyklopedii Britannica", ar: "الموسوعة البريطانية", uk: "Британської енциклопедії", he: "אנציקלופדיה בריטניקה", ms: "Encyclopædia Britannica", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção da", uPtN: "coleções da", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "set", uTh: "ชุด", uIt1: "edizione dell'", uItN: "edizioni dell'", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "全球经典参考全书 · 32 卷", oZhHant: "全球經典參考全書 · 32 卷", oEn: "Global Reference Classic · 32 Vols", oJa: "世界定番の百科事典 · 全32巻", oTr: "Küresel Başvuru Klasiği · 32 Cilt", oVi: "Bách khoa toàn thư kinh điển · 32 tập", oKo: "세계 대표 백과사전 · 전 32권", oPtBR: "Clássico de referência global · 32 vols.", oRu: "Мировая энциклопедия · 32 тома", oEs: "Obra de referencia global · 32 vols.", oDe: "Weltberühmtes Nachschlagewerk · 32 Bände", oFr: "Encyclopédie de référence · 32 vol.", oId: "Ensiklopedia referensi global · 32 jilid", oTh: "สารานุกรมอ้างอิงระดับโลก · 32 เล่ม", oIt: "Classico enciclopedico · 32 vol.", oPl: "Klasyczna encyklopedia · 32 tomy", oAr: "مرجع عالمي كلاسيكي · 32 مجلدًا", oUk: "Світова енциклопедія · 32 томи", oHe: "אנציקלופדיית עזר קלאסית · 32 כרכים", oMs: "Ensiklopedia rujukan global · 32 jilid" }
    ]
  },
  {
    maxTokens: 1200000000,
    books: [
      { tokens: 400000000, zh: "《永乐大典》", zhHant: "《永樂大典》", en: "Yongle Encyclopedia", ja: "『永楽大典』", tr: "Yongle Ansiklopedisi", vi: "Vĩnh Lạc Đại Điển", ko: "『영락대전』", ptBR: "Enciclopédia Yongle", ru: "«Энциклопедии Юнлэ»", es: "la Enciclopedia Yongle", de: "Yongle-Enzyklopädie", fr: "l'Encyclopédie de Yongle", id: "Ensiklopedia Yongle", th: "สารานุกรมหย่งเล่อ", it: "Enciclopedia Yongle", pl: "„Encyklopedii Yongle”", ar: "موسوعة يونغلي", uk: "«Енциклопедії Юнле»", he: "אנציקלופדיית יונגלה", ms: "Ensiklopedia Yongle", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "部", uTr: "baskı", uVi: "bộ", uKo: "부", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ชุด", uIt1: "edizione dell'", uItN: "edizioni dell'", uPl: "wyd.", uAr1: "إصدار من", uArN: "إصدارات من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "中国明代 · 22,877 卷巨型类书", oZhHant: "中國明代 · 22,877 卷巨型類書", oEn: "Ming Dynasty · 22,877-Volume Encyclopedia", oJa: "明代中国 · 全22,877巻の類書", oTr: "Ming Hanedanı · 22.877 Ciltlik Ansiklopedi", oVi: "Nhà Minh · Bộ bách khoa 22.877 quyển", oKo: "중국 명나라 · 22,877권 대백과사전", oPtBR: "Dinastia Ming · Enciclopédia de 22.877 volumes", oRu: "Династия Мин · 22 877 томов", oEs: "Dinastía Ming · Enciclopedia de 22 877 volúmenes", oDe: "Ming-Dynastie · 22.877-bändige Enzyklopädie", oFr: "Dynastie Ming · Encyclopédie de 22 877 volumes", oId: "Dinasti Ming · Ensiklopedia 22.877 jilid", oTh: "ราชวงศ์หมิง · สารานุกรม 22,877 ม้วน", oIt: "Dinastia Ming · Enciclopedia di 22.877 volumi", oPl: "Dynastia Ming · Encyklopedia 22 877 tomów", oAr: "أسرة مينغ · موسوعة من 22,877 مجلدًا", oUk: "Династія Мін · 22 877 томів", oHe: "שושלת מינג · אנציקלופדיה בת 22,877 כרכים", oMs: "Dinasti Ming · Ensiklopedia 22,877 jilid" }
    ]
  },
  {
    maxTokens: 4000000000,
    books: [
      { tokens: 1000000000, zh: "《四库全书》", zhHant: "《四庫全書》", en: "Siku Quanshu", ja: "『四庫全書』", tr: "Siku Quanshu", vi: "Tứ Khố Toàn Thư", ko: "『사고전서』", ptBR: "Siku Quanshu", ru: "«Сыку цюаньшу»", es: "Siku Quanshu", de: "Siku Quanshu", fr: "Siku Quanshu", id: "Siku Quanshu", th: "ซื่อคู่ฉวนซู (Siku Quanshu)", it: "Siku Quanshu", pl: "„Siku Quanshu”", ar: "موسوعة «سيكو تشوانشو»", uk: "«Сику цюаньшу»", he: "סיקו צ׳ואנשו", ms: "Siku Quanshu", uZh: "套", uEn1: "set of", uEnN: "sets of", uJa: "セット", uTr: "set", uVi: "bộ", uKo: "세트", uPt1: "coleção de", uPtN: "coleções de", uRu: "компл.", uEs1: "colección de", uEsN: "colecciones de", uDe1: "Ausgabe des", uDeN: "Ausgaben des", uFr1: "collection du", uFrN: "collections du", uId: "set", uTh: "ชุด", uIt1: "raccolta del", uItN: "raccolte del", uPl: "kompl.", uAr1: "مجموعة من", uArN: "مجموعات من", uUk: "компл.", uHe1: "סט של", uHeN: "סטים של", uMs: "set", oZh: "中国清代 · 79,338 卷官修丛书", oZhHant: "中國清代 · 79,338 卷官修叢書", oEn: "Qing Dynasty · 79,338-Volume Imperial Library", oJa: "清代中国 · 全79,338巻の叢書", oTr: "Qing Hanedanı · 79.338 Ciltlik İmparatorluk Külliyatı", oVi: "Nhà Thanh · Bộ tùng thư 79.338 quyển", oKo: "중국 청나라 · 79,338권 황실 총서", oPtBR: "Dinastia Qing · Biblioteca Imperial de 79.338 volumes", oRu: "Династия Цин · 79 338 томов", oEs: "Dinastía Qing · Biblioteca Imperial de 79 338 volúmenes", oDe: "Qing-Dynastie · 79.338-bändige Kaiserliche Bibliothek", oFr: "Dynastie Qing · Bibliothèque impériale de 79 338 volumes", oId: "Dinasti Qing · Pustaka Kekaisaran 79.338 jilid", oTh: "ราชวงศ์ชิง · คัมภีร์หลวง 79,338 ม้วน", oIt: "Dinastia Qing · Biblioteca imperiale di 79.338 volumi", oPl: "Dynastia Qing · Cesarska biblioteka 79 338 tomów", oAr: "أسرة تشينغ · مكتبة إمبراطورية من 79,338 مجلدًا", oUk: "Династія Цін · 79 338 томів", oHe: "שושלת צ׳ינג · ספרייה קיסרית בת 79,338 כרכים", oMs: "Dinasti Qing · Pustaka Diraja 79,338 jilid" }
    ]
  },
  {
    maxTokens: 20000000000,
    books: [
      { tokens: 4500000000, zh: "《古登堡计划》全库", zhHant: "《古騰堡計畫》全庫", en: "Project Gutenberg Archive", ja: "『プロジェクト・グーテンベルク』全書庫", tr: "Project Gutenberg Arşivi", vi: "Project Gutenberg", ko: "프로젝트 구텐베르크 전체 아카이브", ptBR: "Projeto Gutenberg", ru: "архива Project Gutenberg", es: "Proyecto Gutenberg", de: "Project Gutenberg", fr: "Projet Gutenberg", id: "Arsip Project Gutenberg", th: "คลัง Project Gutenberg", it: "Project Gutenberg", pl: "archiwum Project Gutenberg", ar: "أرشيف Project Gutenberg", uk: "архіву Project Gutenberg", he: "ארכיון Project Gutenberg", ms: "Arkib Project Gutenberg", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "個", uTr: "arşiv", uVi: "kho lưu trữ", uKo: "개", uPt1: "acervo do", uPtN: "acervos do", uRu: "арх.", uEs1: "archivo de", uEsN: "archivos de", uDe1: "Archiv von", uDeN: "Archive von", uFr1: "archive du", uFrN: "archives du", uId: "arsip", uTh: "คลัง", uIt1: "archivio di", uItN: "archivi di", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "7 万+部人类公版名著全集", oZhHant: "7 萬+部人類公版名著全集", oEn: "70,000+ Public-Domain Classics", oJa: "7万冊超のパブリックドメイン書庫", oTr: "70.000+ Kamu Malı Klasik Eser", oVi: "70.000+ tác phẩm kinh điển phạm vi công cộng", oKo: "7만 권 이상의 퍼블릭 도메인 고전", oPtBR: "70.000+ clássicos em domínio público", oRu: "70 000+ классических книг в общественном достоянии", oEs: "Más de 70 000 clásicos de dominio público", oDe: "70.000+ gemeinfreie Klassiker", oFr: "70 000+ classiques du domaine public", oId: "70.000+ karya klasik domain publik", oTh: "วรรณกรรมสาธารณสมบัติกว่า 70,000 เรื่อง", oIt: "Oltre 70.000 classici di pubblico dominio", oPl: "Ponad 70 000 klasyków domeny publicznej", oAr: "أكثر من 70,000 عمل كلاسيكي في الملكية العامة", oUk: "70 000+ класичних книг у суспільному надбанні", oHe: "מעל 70,000 קלאסיקות בנחלת הכלל", oMs: "70,000+ karya klasik domain awam" },
      { tokens: 7000000000, zh: "《英文维基百科》全站", zhHant: "《英文維基百科》全站", en: "English Wikipedia", ja: "英語版ウィキペディア", tr: "İngilizce Vikipedi", vi: "Wikipedia tiếng Anh", ko: "영어 위키백과 전체", ptBR: "Wikipédia em inglês", ru: "английской Википедии", es: "Wikipedia en inglés", de: "englischen Wikipedia", fr: "Wikipédia en anglais", id: "Wikipedia bahasa Inggris", th: "วิกิพีเดียภาษาอังกฤษ", it: "Wikipedia in inglese", pl: "angielskiej Wikipedii", ar: "ويكيبيديا الإنجليزية", uk: "англійської Вікіпедії", he: "ויקיפדיה האנגלית", ms: "Wikipedia bahasa Inggeris", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "版", uTr: "baskı", uVi: "bản", uKo: "판", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ฉบับ", uIt1: "edizione di", uItN: "edizioni di", uPl: "wyd.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "全球开源百科 · 720 万+条目", oZhHant: "全球開源百科 · 720 萬+條目", oEn: "Global Open Encyclopedia · 7.2M+ Articles", oJa: "世界最大の百科事典 · 720万記事超", oTr: "Küresel Açık Ansiklopedi · 7,2M+ Madde", oVi: "Bách khoa toàn thư mở toàn cầu · 7,2 triệu+ bài", oKo: "글로벌 오픈 백과사전 · 720만+ 문서", oPtBR: "Enciclopédia aberta global · 7,2M+ artigos", oRu: "Открытая энциклопедия · 7,2 млн+ статей", oEs: "Enciclopedia abierta global · 7,2M+ artículos", oDe: "Offene Enzyklopädie · 7,2 Mio.+ Artikel", oFr: "Encyclopédie ouverte · 7,2 M+ articles", oId: "Ensiklopedia terbuka global · 7,2 jt+ artikel", oTh: "สารานุกรมเปิดระดับโลก · 7.2 ล้าน+ บทความ", oIt: "Enciclopedia aperta · 7,2 M+ voci", oPl: "Otwarta encyklopedia · 7,2 mln+ haseł", oAr: "موسوعة عالمية مفتوحة · أكثر من 7.2M مقالة", oUk: "Відкрита енциклопедія · 7,2 млн+ статей", oHe: "אנציקלופדיה פתוחה עולמית · מעל 7.2M ערכים", oMs: "Ensiklopedia terbuka global · 7.2J+ rencana" }
    ]
  },
  {
    maxTokens: 120000000000,
    books: [
      { tokens: 24000000000, zh: "《全语种维基百科》", zhHant: "《全語種維基百科》", en: "All-Language Wikipedia", ja: "全言語版ウィキペディア", tr: "Tüm Dillerde Vikipedi", vi: "Wikipedia mọi ngôn ngữ", ko: "전 언어 위키백과", ptBR: "Wikipédia em todos os idiomas", ru: "всей многоязычной Википедии", es: "Wikipedia en todos los idiomas", de: "gesamten Wikipedia", fr: "Wikipédia multilingue", id: "Wikipedia semua bahasa", th: "วิกิพีเดียทุกภาษา", it: "Wikipedia multilingue", pl: "całej wielojęzycznej Wikipedii", ar: "ويكيبيديا بجميع اللغات", uk: "усієї багатомовної Вікіпедії", he: "ויקיפדיה בכל השפות", ms: "Wikipedia semua bahasa", uZh: "部", uEn1: "edition of", uEnN: "editions of", uJa: "版", uTr: "baskı", uVi: "bản", uKo: "판", uPt1: "edição da", uPtN: "edições da", uRu: "изд.", uEs1: "edición de", uEsN: "ediciones de", uDe1: "Ausgabe der", uDeN: "Ausgaben der", uFr1: "édition de", uFrN: "éditions de", uId: "edisi", uTh: "ฉบับ", uIt1: "edizione di", uItN: "edizioni di", uPl: "wyd.", uAr1: "نسخة من", uArN: "نسخ من", uUk: "вид.", uHe1: "מהדורה של", uHeN: "מהדורות של", uMs: "edisi", oZh: "300+ 语言 · 6,600 万+条目知识库", oZhHant: "300+ 語言 · 6,600 萬+條目知識庫", oEn: "300+ Languages · 66M+ Articles", oJa: "300言語超 · 6,600万記事超の知識庫", oTr: "300+ Dil · 66M+ Madde", oVi: "300+ ngôn ngữ · 66 triệu+ bài viết", oKo: "300+ 언어 · 6,600만+ 문서 지식 베이스", oPtBR: "300+ idiomas · 66M+ artigos", oRu: "300+ языков · 66 млн+ статей", oEs: "300+ idiomas · 66M+ artículos", oDe: "300+ Sprachen · 66 Mio.+ Artikel", oFr: "300+ langues · 66 M+ articles", oId: "300+ bahasa · 66 jt+ artikel", oTh: "300+ ภาษา · 66 ล้าน+ บทความ", oIt: "300+ lingue · 66 M+ voci", oPl: "300+ języków · 66 mln+ haseł", oAr: "أكثر من 300 لغة · أكثر من 66M مقالة", oUk: "300+ мов · 66 млн+ статей", oHe: "מעל 300 שפות · מעל 66M ערכים", oMs: "300+ bahasa · 66J+ rencana" },
      { tokens: 28000000000, zh: "《arXiv 学术论文全库》", zhHant: "《arXiv 學術論文全庫》", en: "arXiv Scientific Archive", ja: "arXiv 学術論文全アーカイブ", tr: "arXiv Bilimsel Arşivi", vi: "arXiv", ko: "arXiv 학술 논문 전체 아카이브", ptBR: "arXiv", ru: "научного архива arXiv", es: "arXiv", de: "arXiv", fr: "d'arXiv", id: "Arsip Ilmiah arXiv", th: "คลังงานวิจัย arXiv", it: "arXiv", pl: "archiwum naukowego arXiv", ar: "الأرشيف العلمي arXiv", uk: "наукового архіву arXiv", he: "הארכיון המדעי arXiv", ms: "Arkib Saintifik arXiv", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "基", uTr: "arşiv", uVi: "kho bài báo khoa học", uKo: "개", uPt1: "acervo científico do", uPtN: "acervos científicos do", uRu: "арх.", uEs1: "archivo científico de", uEsN: "archivos científicos de", uDe1: "Archiv von", uDeN: "Archive von", uFr1: "archive scientifique", uFrN: "archives scientifiques", uId: "arsip", uTh: "คลัง", uIt1: "archivio scientifico", uItN: "archivi scientifici", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "全球前沿科研预印本全库", oZhHant: "全球前沿科研預印本全庫", oEn: "Global Open Scientific Preprint Archive", oJa: "世界の最先端科学論文アーカイブ", oTr: "Küresel Açık Bilimsel Ön Baskı Arşivi", oVi: "Kho tiền ấn phẩm khoa học mở toàn cầu", oKo: "글로벌 오픈 과학 프리프린트 아카이브", oPtBR: "Arquivo aberto global de preprints científicos", oRu: "Открытый архив научных препринтов", oEs: "Archivo global abierto de preprints científicos", oDe: "Offenes globales Preprint-Archiv", oFr: "Archive ouverte mondiale de prépublications", oId: "Arsip pracetak ilmiah terbuka global", oTh: "คลังบทความวิจัยเปิดระดับโลก", oIt: "Archivio globale aperto di preprint scientifici", oPl: "Globalne otwarte archiwum preprintów naukowych", oAr: "أرشيف عالمي مفتوح للأبحاث العلمية الأولية", oUk: "Відкритий архів наукових препринтів", oHe: "ארכיון עולמי פתוח למאמרים מדעיים", oMs: "Arkib pracetak saintifik terbuka global" }
    ]
  },
  {
    maxTokens: Infinity,
    books: [
      { tokens: 70000000000, zh: "《Semantic Scholar 论文库》", zhHant: "《Semantic Scholar 論文庫》", en: "Semantic Scholar Corpus", ja: "Semantic Scholar 論文コーパス", tr: "Semantic Scholar Külliyatı", vi: "Semantic Scholar", ko: "Semantic Scholar 논문 코퍼스", ptBR: "Semantic Scholar", ru: "корпуса Semantic Scholar", es: "Semantic Scholar", de: "Semantic Scholar", fr: "Semantic Scholar", id: "Korpus Semantic Scholar", th: "คลังเอกสาร Semantic Scholar", it: "Semantic Scholar", pl: "korpusu Semantic Scholar", ar: "أرشيف Semantic Scholar", uk: "корпусу Semantic Scholar", he: "מאגר Semantic Scholar", ms: "Korpus Semantic Scholar", uZh: "座", uEn1: "archive of", uEnN: "archives of", uJa: "基", uTr: "arşiv", uVi: "kho tài liệu", uKo: "개", uPt1: "acervo do", uPtN: "acervos do", uRu: "арх.", uEs1: "archivo de", uEsN: "archivos de", uDe1: "Korpus von", uDeN: "Korpora von", uFr1: "corpus de", uFrN: "corpus de", uId: "arsip", uTh: "คลัง", uIt1: "corpus di", uItN: "corpus di", uPl: "arch.", uAr1: "أرشيف من", uArN: "أرشيفات من", uUk: "арх.", uHe1: "ארכיון של", uHeN: "ארכיונים של", uMs: "arkib", oZh: "3,880 万篇全球科研文献全集", oZhHant: "3,880 萬篇全球科研文獻全集", oEn: "38.8M Global Research Papers", oJa: "世界3,880万報の研究論文コーパス", oTr: "38,8M Küresel Araştırma Makalesi", oVi: "38,8 triệu bài báo nghiên cứu toàn cầu", oKo: "3,880만 편의 글로벌 연구 논문", oPtBR: "38,8M de artigos científicos globais", oRu: "38,8 млн научных публикаций со всего мира", oEs: "38,8M de artículos científicos globales", oDe: "38,8 Mio. weltweite Forschungsarbeiten", oFr: "38,8 M d'articles scientifiques mondiaux", oId: "38,8 jt makalah riset global", oTh: "งานวิจัยทั่วโลก 38.8 ล้านฉบับ", oIt: "38,8 M di articoli di ricerca globali", oPl: "38,8 mln publikacji naukowych z całego świata", oAr: "38.8M ورقة بحثية علمية عالمية", oUk: "38,8 млн наукових публікацій з усього світу", oHe: "38.8M מאמרי מחקר עולמיים", oMs: "38.8J kertas penyelidikan global" }
    ]
  }
];

function resolveTokenBookEquivalent(history) {
  if (!history || !history.summary) return null;
  const s = history.summary;
  const useLast7d = (Number(s.last_7d_tokens) || 0) >= 3000;
  const tokens = useLast7d ? Number(s.last_7d_tokens) : (Number(s.total_tokens) || 0);
  if (tokens < 3000) return null;

  const matched = GLOBAL_BOOK_TIERS.find((tier) => tokens < tier.maxTokens) || GLOBAL_BOOK_TIERS[GLOBAL_BOOK_TIERS.length - 1];
  const books = matched.books;
  const daySeed = Math.max(0, Math.floor(Date.now() / 86400000));
  const book = books[daySeed % books.length];

  const rawCount = tokens / book.tokens;
  let formattedCount;
  if (rawCount < 10) {
    const rounded = Math.round(rawCount * 10) / 10;
    formattedCount = Math.abs(rounded - Math.round(rounded)) < 0.05
      ? String(Math.max(1, Math.round(rounded)))
      : Math.max(0.1, rounded).toFixed(1);
  } else {
    formattedCount = String(Math.round(rawCount));
  }

  const isSingle = formattedCount === "1";
  const formattedComma = formattedCount.replace(".", ",");
  if (typeof isEn === "function" && isEn()) {
    const period = useLast7d ? "Last 7d" : "Total";
    const unit = isSingle ? book.uEn1 : book.uEnN;
    return {
      sentence: `${period} tokens ≈ ${formattedCount} ${unit} ${book.en}`,
      authorOrigin: book.oEn
    };
  }
  if (typeof isJa === "function" && isJa()) {
    const period = useLast7d ? "直近7日間の" : "累計";
    return {
      sentence: `${period}トークン消費は${book.ja} ${formattedCount} ${book.uJa}分に相当`,
      authorOrigin: book.oJa
    };
  }
  if (window.I18n?.isTr?.()) {
    const period = useLast7d ? "Son 7 gün" : "Toplam";
    return {
      sentence: `${period} token ≈ ${formattedCount} ${book.uTr} ${book.tr}`,
      authorOrigin: book.oTr
    };
  }
  if (window.I18n?.isVi?.()) {
    const period = useLast7d ? "7 ngày qua" : "Tổng cộng";
    return {
      sentence: `Token ${period} ≈ ${formattedCount} ${book.uVi} ${book.vi}`,
      authorOrigin: book.oVi
    };
  }
  if (window.I18n?.isKo?.()) {
    const period = useLast7d ? "최근 7일" : "누적";
    return {
      sentence: `${period} 토큰 사용량은 ${book.ko} ${formattedCount}${book.uKo} 분량`,
      authorOrigin: book.oKo
    };
  }
  if (window.I18n?.isPtBR?.()) {
    const period = useLast7d ? "Últimos 7d" : "Total";
    const unit = isSingle ? book.uPt1 : book.uPtN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedCount} ${unit} ${book.ptBR}`,
      authorOrigin: book.oPtBR
    };
  }
  if (window.I18n?.isRu?.()) {
    const period = useLast7d ? "За 7 дн" : "Всего";
    return {
      sentence: `Токены (${period}) ≈ ${formattedComma} ${book.uRu} ${book.ru}`,
      authorOrigin: book.oRu
    };
  }
  if (window.I18n?.isEs?.()) {
    const period = useLast7d ? "Últimos 7d" : "Total";
    const unit = isSingle ? book.uEs1 : book.uEsN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.es}`,
      authorOrigin: book.oEs
    };
  }
  if (window.I18n?.isDe?.()) {
    const period = useLast7d ? "Letzte 7 T." : "Gesamt";
    const unit = isSingle ? book.uDe1 : book.uDeN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.de}`,
      authorOrigin: book.oDe
    };
  }
  if (window.I18n?.isFr?.()) {
    const period = useLast7d ? "7 derniers j" : "Total";
    const unit = isSingle ? book.uFr1 : book.uFrN;
    return {
      sentence: `Tokens (${period}) ≈ ${formattedComma} ${unit} ${book.fr}`,
      authorOrigin: book.oFr
    };
  }
  if (window.I18n?.isId?.()) {
    const period = useLast7d ? "7 hari terakhir" : "Total";
    return {
      sentence: `Token (${period}) ≈ ${formattedComma} ${book.uId} ${book.id}`,
      authorOrigin: book.oId
    };
  }
  if (window.I18n?.isTh?.()) {
    const period = useLast7d ? "7 วันล่าสุด" : "สะสมทั้งหมด";
    return {
      sentence: `โทเค็น (${period}) ≈ ${book.th} ${formattedCount} ${book.uTh}`,
      authorOrigin: book.oTh
    };
  }
  if (window.I18n?.isIt?.()) {
    const period = useLast7d ? "Ultimi 7 g" : "Totale";
    const unit = isSingle ? book.uIt1 : book.uItN;
    const sep = unit.endsWith("'") ? "" : " ";
    return {
      sentence: `Token (${period}) ≈ ${formattedComma} ${unit}${sep}${book.it}`,
      authorOrigin: book.oIt
    };
  }
  if (window.I18n?.isPl?.()) {
    const period = useLast7d ? "Ostatnie 7 dni" : "Łącznie";
    return {
      sentence: `Tokeny (${period}) ≈ ${formattedComma} ${book.uPl} ${book.pl}`,
      authorOrigin: book.oPl
    };
  }
  if (window.I18n?.isAr?.()) {
    const period = useLast7d ? "آخر 7 أيام" : "الإجمالي";
    const unit = isSingle ? book.uAr1 : book.uArN;
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${unit} ${book.ar}`,
      authorOrigin: book.oAr
    };
  }
  if (window.I18n?.isUk?.()) {
    const period = useLast7d ? "За 7 дн" : "Усього";
    return {
      sentence: `Токени (${period}) ≈ ${formattedComma} ${book.uUk} ${book.uk}`,
      authorOrigin: book.oUk
    };
  }
  if (window.I18n?.isHe?.()) {
    const period = useLast7d ? "7 ימים אחרונים" : "סה״כ";
    const unit = isSingle ? book.uHe1 : book.uHeN;
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${unit} ${book.he}`,
      authorOrigin: book.oHe
    };
  }
  if (window.I18n?.isMs?.()) {
    const period = useLast7d ? "7 hari lepas" : "Jumlah";
    return {
      sentence: `Token (${period}) ≈ ${formattedCount} ${book.uMs} ${book.ms}`,
      authorOrigin: book.oMs
    };
  }
  if (window.I18n?.isZhHant?.()) {
    const period = useLast7d ? "近 7 日" : "累計";
    return {
      sentence: `${period}用量相當於 ${formattedCount} ${book.uZh}${book.zhHant}`,
      authorOrigin: book.oZhHant
    };
  }
  const period = useLast7d ? "近 7 日" : "累计";
  return {
    sentence: `${period}用量相当于 ${formattedCount} ${book.uZh}${book.zh}`,
    authorOrigin: book.oZh
  };
}

function computeTokenCacheHitRate(history) {
  if (!history || !Array.isArray(history.daily_matrix) || history.daily_matrix.length === 0) return null;
  const matrix = history.daily_matrix;
  const now = new Date();
  const todayKey = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}-${String(now.getDate()).padStart(2, "0")}`;

  for (let i = matrix.length - 1; i >= 0; i--) {
    if (matrix[i].date === todayKey) {
      const inp = Number(matrix[i].input) || 0;
      const cache = Number(matrix[i].cache_read) || 0;
      if (inp + cache > 0) return Math.round((cache / (inp + cache)) * 100);
      break;
    }
  }
  const recent = matrix.slice(-7);
  let rInp = 0, rCache = 0;
  recent.forEach((r) => { rInp += Number(r.input) || 0; rCache += Number(r.cache_read) || 0; });
  if (rInp + rCache > 0) return Math.round((rCache / (rInp + rCache)) * 100);

  let aInp = 0, aCache = 0;
  matrix.forEach((r) => { aInp += Number(r.input) || 0; aCache += Number(r.cache_read) || 0; });
  if (aInp + aCache > 0) return Math.round((aCache / (aInp + aCache)) * 100);
  return null;
}

function renderTokenHistory(data, opts = {}) {
  if (!data || !data.summary) return;
  const s = data.summary;
  const animate = opts.animate !== false;

  const todayEl = document.getElementById("kpi-today-tokens");
  const last7dEl = document.getElementById("kpi-7d-tokens");
  const totalEl = document.getElementById("kpi-total-tokens");
  const costUsdEl = document.getElementById("kpi-cost-usd");
  const costCnyEl = document.getElementById("kpi-cost-cny");
  const desktopEl = document.getElementById("kpi-desktop-split");
  const cliEl = document.getElementById("kpi-cli-split");

  if (todayEl) setOdometerText(todayEl, formatTokensCompact(s.today_tokens), Number(s.today_tokens) || 0, { animate });
  if (last7dEl) setOdometerText(last7dEl, formatTokensCompact(s.last_7d_tokens), Number(s.last_7d_tokens) || 0, { animate });
  if (totalEl) setOdometerText(totalEl, formatTokensCompact(s.total_tokens), Number(s.total_tokens) || 0, { animate });
  const costPair = resolveDisplayCurrencyPair(data);
  if (costUsdEl) setOdometerText(costUsdEl, costPair.primaryText, costPair.primaryNum, { animate });
  if (costCnyEl) setOdometerText(costCnyEl, costPair.secondaryText, costPair.secondaryNum, { animate });
  const costCard = costUsdEl?.closest(".token-kpi-card");
  if (costCard && !costCard._mgyCurrencyBound) {
    costCard._mgyCurrencyBound = true;
    costCard.style.cursor = "pointer";
    costCard.setAttribute("role", "button");
    costCard.setAttribute("tabindex", "0");
    costCard.title = typeof t === "function" ? t("点击切换显示币种") : "点击切换显示币种";
    costCard.addEventListener("click", (e) => {
      e.stopPropagation();
      openCurrencyPopover(costCard);
    });
    costCard.addEventListener("keydown", (e) => {
      if (e.key === "Enter" || e.key === " ") {
        e.preventDefault();
        openCurrencyPopover(costCard);
      }
    });
  }

  const bookEl = document.getElementById("token-book-easter-egg");
  if (bookEl) {
    const eq = resolveTokenBookEquivalent(data);
    if (eq) {
      bookEl.innerHTML = `
        <div class="token-book-icon" aria-hidden="true">
          <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <path d="M4 19.5v-15A2.5 2.5 0 0 1 6.5 2H20v20H6.5a2.5 2.5 0 0 1 0-5H20"></path>
          </svg>
        </div>
        <div class="token-book-body">
          <div class="token-book-sentence">${escapeHtml(eq.sentence)}</div>
          <div class="token-book-origin">${escapeHtml(eq.authorOrigin)}</div>
        </div>
      `;
      bookEl.classList.remove("hidden");
    } else {
      bookEl.classList.add("hidden");
      bookEl.innerHTML = "";
    }
  }

  const deskPct = s.total_tokens > 0 ? Math.round((s.desktop_tokens / s.total_tokens) * 100) : 0;
  const cliPct = s.total_tokens > 0 ? Math.round((s.cli_tokens / s.total_tokens) * 100) : 0;
  if (desktopEl) desktopEl.textContent = `桌面端: ${formatTokensCompact(s.desktop_tokens)} (${deskPct}%)`;
  if (cliEl) cliEl.textContent = `CLI 端: ${formatTokensCompact(s.cli_tokens)} (${cliPct}%)`;

  const shareBtn = document.getElementById("btn-share-token-report");
  if (shareBtn) {
    shareBtn.onclick = async () => {
      if (!window.MgyShareCard && typeof window.ensureLazyFeature === "function") {
        await window.ensureLazyFeature("share_card");
      }
      const eq = resolveTokenBookEquivalent(data);
      window.MgyShareCard?.openTokenHistoryShareCard?.(data, eq);
    };
  }

  renderToken14dBarChart(data, { animate });
  renderTokenTopModels(data);

  renderHeatmap(data.daily_matrix || [], { animate });
  maybeRefreshNewChatLaunchpadFromQuota();
}

function renderToken14dBarChart(data, opts = {}) {
  const sec = document.getElementById("token-14d-section");
  const container = document.getElementById("token-14d-bars");
  const cacheEl = document.getElementById("token-14d-cache-rate");
  if (!sec || !container) return;
  const animate = opts.animate !== false;
  const matrix = Array.isArray(data?.daily_matrix) ? data.daily_matrix : [];
  if (!matrix.length) {
    sec.classList.add("hidden");
    return;
  }
  const last14 = matrix.slice(-14);
  const maxVal = Math.max(1, ...last14.map((d) => Number(d.total) || 0));
  const hitRate = computeTokenCacheHitRate(data);
  if (cacheEl) {
    const rawCacheLabel = `缓存命中率 ${hitRate}%`;
    const nextCacheText = hitRate !== null ? (typeof t === "function" ? t(rawCacheLabel) : rawCacheLabel) : "";
    setOdometerText(cacheEl, nextCacheText, hitRate !== null ? Number(hitRate) : null, { animate });
  }
  const existingCols = container.querySelectorAll(".token-14d-col[data-date]");
  const canPatchInPlace = existingCols.length === last14.length
    && last14.every((d, idx) => existingCols[idx].getAttribute("data-date") === String(d.date || ""));

  if (canPatchInPlace) {
    last14.forEach((d, idx) => {
      const col = existingCols[idx];
      const total = Number(d.total) || 0;
      const pct = Math.max(4, Math.round((total / maxVal) * 100));
      const isToday = idx === last14.length - 1;
      col.classList.toggle("is-today", isToday);
      col.title = `${d.date || ""}: ${formatCockpitInt(total)} tokens`;
      const fill = col.querySelector(".token-14d-bar-fill");
      if (fill) fill.style.height = `${pct}%`;
    });
  } else {
    container.innerHTML = last14
      .map((d, idx) => {
        const total = Number(d.total) || 0;
        const pct = Math.max(4, Math.round((total / maxVal) * 100));
        const shortDate = String(d.date || "").slice(5);
        const isToday = idx === last14.length - 1;
        const showDateTick = idx === 0 || isToday || (idx % 4 === 0 && idx < last14.length - 2);
        return `<button type="button" class="token-14d-col${isToday ? " is-today" : ""}" data-date="${escapeHtml(d.date || "")}" title="${escapeHtml(d.date || "")}: ${formatCockpitInt(total)} tokens">
          <div class="token-14d-bar-track"><div class="token-14d-bar-fill" style="height:${pct}%"></div></div>
          <span class="token-14d-date">${showDateTick ? escapeHtml(shortDate) : ""}</span>
        </button>`;
      })
      .join("");
  }
  container._last14Records = last14;
  if (!container._has14dClick) {
    container._has14dClick = true;
    container.addEventListener("click", (e) => {
      const col = e.target.closest(".token-14d-col[data-date]");
      if (!col) return;
      const dateStr = col.getAttribute("data-date");
      const list = container._last14Records || [];
      const rec = list.find((r) => r.date === dateStr);
      if (rec) renderInspector(rec, { animate: true });
    });
  }
  sec.classList.remove("hidden");
}

function renderTokenTopModels(data) {
  const sec = document.getElementById("token-top-models-section");
  const listEl = document.getElementById("token-top-models-list");
  if (!sec || !listEl) return;
  const models = Array.isArray(data?.model_summary) ? data.model_summary : [];
  const sorted = [...models]
    .filter((m) => m && (Number(m.total_tokens || m.tokens) || 0) > 0)
    .sort((a, b) => (Number(b.total_tokens || b.tokens) || 0) - (Number(a.total_tokens || a.tokens) || 0))
    .slice(0, 6);
  if (!sorted.length) {
    sec.classList.add("hidden");
    return;
  }
  const maxTok = Math.max(1, Number(sorted[0].total_tokens || sorted[0].tokens) || 1);
  listEl.innerHTML = sorted
    .map((m) => {
      const tok = Number(m.total_tokens || m.tokens) || 0;
      const pct = Math.max(4, Math.round((tok / maxTok) * 100));
      const speedBadge = m.median_tps > 0.1 ? `<span class="token-model-speed">${Math.round(m.median_tps)} t/s</span>` : "";
      return `<div class="token-top-model-row">
        <div class="token-top-model-head">
          <span class="token-top-model-name">${escapeHtml(m.model || "Unknown")}</span>
          <span class="token-top-model-meta">${formatTokensCompact(tok)}${speedBadge}</span>
        </div>
        <div class="token-top-model-track"><div class="token-top-model-fill" style="width:${pct}%"></div></div>
      </div>`;
    })
    .join("");
  sec.classList.remove("hidden");
}

function renderHeatmap(matrix, opts = {}) {
  const container = document.getElementById("token-heatmap-grid");
  const scrollWrap = document.getElementById("heatmap-scroll-wrap");
  if (!container) return;
  const animate = opts.animate !== false;

  container.innerHTML = "";

  const recordMap = {};
  let maxDayTokens = 1;
  matrix.forEach((rec) => {
    recordMap[rec.date] = rec;
    if (rec.total > maxDayTokens) {
      maxDayTokens = rec.total;
    }
  });
  container._heatmapRecords = recordMap;
  if (!container._hasHeatmapDelegation) {
    container._hasHeatmapDelegation = true;
    container.addEventListener("click", (e) => {
      const cell = e.target.closest(".heat-cell[data-date]");
      if (!cell || !container.contains(cell)) return;
      const dateStr = cell.getAttribute("data-date");
      const map = container._heatmapRecords || {};
      const rec = map[dateStr] || {
        date: dateStr,
        total: 0,
        input: 0,
        output: 0,
        cache_read: 0,
        steps: 0,
        cost_usd: 0,
      };
      if (selectedHeatCell) selectedHeatCell.classList.remove("active");
      cell.classList.add("active");
      selectedHeatCell = cell;
      renderInspector(rec);
    });
  }

  // Calculate 52 weeks (364 days ending today)
  const today = new Date();
  const dayOfWeek = today.getDay(); // 0 is Sunday, 6 is Saturday
  const totalDays = 52 * 7 + (dayOfWeek + 1);
  const startDate = new Date(today);
  startDate.setDate(today.getDate() - totalDays + 1);

  const cells = [];
  const cur = new Date(startDate);
  const frag = document.createDocumentFragment();

  while (cur <= today) {
    const y = cur.getFullYear();
    const m = String(cur.getMonth() + 1).padStart(2, "0");
    const d = String(cur.getDate()).padStart(2, "0");
    const dateStr = `${y}-${m}-${d}`;

    const rec = recordMap[dateStr] || {
      date: dateStr,
      total: 0,
      input: 0,
      output: 0,
      cache_read: 0,
      steps: 0,
      cost_usd: 0,
    };

    let level = 0;
    if (rec.total > 0) {
      const ratio = rec.total / maxDayTokens;
      if (ratio > 0.7) level = 4;
      else if (ratio > 0.4) level = 3;
      else if (ratio > 0.15) level = 2;
      else level = 1;
    }

    const cell = document.createElement("div");
    cell.className = `heat-cell level-${level}`;
    cell.setAttribute("data-date", dateStr);
    cell.title = `${dateStr}: ${rec.total ? formatCockpitInt(rec.total) : "0"} tokens`;

    frag.appendChild(cell);
    cells.push({ dateStr, cell, rec });
    cur.setDate(cur.getDate() + 1);
  }
  container.appendChild(frag);

  // Auto-scroll to the rightmost (most recent)
  if (scrollWrap) {
    requestAnimationFrame(() => {
      scrollWrap.scrollLeft = scrollWrap.scrollWidth;
    });
  }

  // Pre-select today
  const last = cells[cells.length - 1];
  if (last) {
    last.cell.classList.add("active");
    selectedHeatCell = last.cell;
    renderInspector(last.rec, { animate });
  }
}

function renderInspector(rec, opts = {}) {
  const card = document.getElementById("token-inspector-card");
  if (!card || !rec) return;
  lastSelectedInspectorRecord = rec;
  const animate = opts.animate !== false;

  const dateEl = document.getElementById("inspector-date");
  const costEl = document.getElementById("inspector-cost");
  const totalEl = document.getElementById("inspector-total");
  const breakdownEl = document.getElementById("inspector-breakdown");
  const stepsEl = document.getElementById("inspector-steps");
  const modelsContainer = document.getElementById("inspector-models");

  const tr = typeof t === "function" ? t : (s) => s;
  if (dateEl) dateEl.textContent = rec.date || tr("当日明细");
  if (costEl) {
    const activeCode = effectiveDisplayCurrencyCode(selectedDisplayCurrency);
    const fxRates = currentTokenHistory?.fx_rates || null;
    const formatted = rec.cost_usd
      ? formatCurrencyValue(rec.cost_usd, activeCode, fxRates, { fine: true, summary: currentTokenHistory?.summary })
      : formatCurrencyValue(0, activeCode, fxRates, { summary: currentTokenHistory?.summary });
    const costStr = rec.cost_usd ? `${tr("参考 API:")} ${formatted.text}` : formatted.text;
    setOdometerText(costEl, costStr, formatted.numeric, { animate });
  }
  if (totalEl) {
    const totalNum = Number(rec.total) || 0;
    let tokUnit = "Tokens";
    if (window.I18n?.isRu?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = (m10 === 1 && m100 !== 11) ? "токен" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "токена" : "токенов";
    } else if (window.I18n?.isEs?.()) {
      tokUnit = totalNum === 1 ? "token" : "tokens";
    } else if (window.I18n?.isDe?.()) {
      tokUnit = totalNum === 1 ? "Token" : "Tokens";
    } else if (window.I18n?.isFr?.()) {
      tokUnit = totalNum <= 1 ? "token" : "tokens";
    } else if (window.I18n?.isId?.()) {
      tokUnit = "token";
    } else if (window.I18n?.isTh?.()) {
      tokUnit = "โทเค็น";
    } else if (window.I18n?.isIt?.()) {
      tokUnit = "token";
    } else if (window.I18n?.isPl?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = totalNum === 1 ? "token" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "tokeny" : "tokenów";
    } else if (window.I18n?.isPtBR?.()) {
      tokUnit = totalNum === 1 ? "token" : "tokens";
    } else if (window.I18n?.isJa?.()) {
      tokUnit = "トークン";
    } else if (window.I18n?.isKo?.()) {
      tokUnit = "토큰";
    } else if (window.I18n?.isUk?.()) {
      const m10 = Math.abs(totalNum) % 10;
      const m100 = Math.abs(totalNum) % 100;
      tokUnit = (m10 === 1 && m100 !== 11) ? "токен" : (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? "токени" : "токенів";
    } else if (window.I18n?.isTr?.() || window.I18n?.isVi?.() || window.I18n?.isAr?.() || window.I18n?.isHe?.() || window.I18n?.isMs?.()) {
      tokUnit = "Token";
    }
    setOdometerText(totalEl, `${formatCockpitInt(totalNum)} ${tokUnit}`, totalNum, { animate });
  }
  if (breakdownEl) {
    breakdownEl.textContent = `${tr("输入")}\u00A0${formatCockpitInt(rec.input || 0)} · ${tr("缓存")}\u00A0${formatCockpitInt(rec.cache_read || 0)} · ${tr("输出")}\u00A0${formatCockpitInt(rec.output || 0)}`;
  }
  if (stepsEl) {
    setOdometerText(stepsEl, tr(`${rec.steps || 0} 轮交互`), Number(rec.steps) || 0, { animate });
  }

  if (modelsContainer) {
    modelsContainer.innerHTML = "";
    if (rec.models && Object.keys(rec.models).length > 0) {
      const sortedModels = Object.entries(rec.models)
        .filter(([, tokens]) => tokens > 0)
        .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]));
      const detailsMap = rec.model_details || {};
      const speedMap = {};
      if (currentTokenHistory && Array.isArray(currentTokenHistory.model_summary)) {
        currentTokenHistory.model_summary.forEach((m) => {
          if (m && m.model && m.median_tps > 0.1) speedMap[m.model] = m;
        });
      }
      sortedModels.forEach(([modelName, tokens]) => {
        const tag = document.createElement("div");
        tag.className = "inspector-model-tag";
        const detail = detailsMap[modelName];
        const sp = speedMap[modelName];
        const speedStr = sp ? ` · ${Math.round(sp.median_tps)}t/s` : "";
        if (detail && (detail.input > 0 || detail.output > 0 || detail.cache_read > 0)) {
          const thinkPart = detail.thinking > 0 ? ` · Think ${formatTokensCompact(detail.thinking)}` : "";
          tag.title = `${modelName}: In ${formatTokensCompact(detail.input)} · Cache ${formatTokensCompact(detail.cache_read)} · Out ${formatTokensCompact(detail.output)}${thinkPart}${speedStr}`;
          tag.innerHTML = `<span>${escapeHtml(modelName)}</span><strong>${formatCockpitInt(tokens)}</strong><small style="opacity:0.7;margin-left:6px;font-family:monospace;">In ${formatTokensCompact(detail.input)} / Out ${formatTokensCompact(detail.output)}${escapeHtml(speedStr)}</small>`;
        } else {
          tag.innerHTML = `<span>${escapeHtml(modelName)}</span><strong>${formatCockpitInt(tokens)}</strong>${speedStr ? `<small style="opacity:0.7;margin-left:6px;font-family:monospace;">${escapeHtml(speedStr.slice(3))}</small>` : ""}`;
        }
        modelsContainer.appendChild(tag);
      });
    }
  }
}
