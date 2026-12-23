  async function loadCockpitQuotas(manual) {
    if (cockpitState.loadingQuotas) return;
    cockpitState.loadingQuotas = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "accounts" && !cockpitState.quotas) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const url = manual ? "/api/v1/cockpit/refresh?mode=manual" : "/api/v1/cockpit/quotas";
      const res = await fetch(url, {
        method: manual ? "POST" : "GET",
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.quotas = await res.json();
      }
      if (manual && window.__mgyRefreshSidebarQuota) {
        window.__mgyRefreshSidebarQuota();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingQuotas = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "accounts") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  async function loadTokenHistory(force) {
    if (cockpitState.loadingTokens) return;
    cockpitState.loadingTokens = true;
    const m0 = getLiveCockpitModal();
    if (m0) {
      updateCockpitChrome(m0);
      if (cockpitState.tab === "tokens" && !cockpitState.tokenHistory) renderCockpitBody(m0, { resetScroll: false });
    }
    try {
      const res = await fetch("/api/v1/cockpit/tokens/history" + (force ? "?force=true" : ""), {
        credentials: "same-origin"
      });
      if (res.ok) {
        cockpitState.tokenHistory = await res.json();
      }
    } catch (_) {
    } finally {
      cockpitState.loadingTokens = false;
      const modal = getLiveCockpitModal();
      if (modal) {
        updateCockpitChrome(modal);
        if (cockpitState.tab === "tokens") renderCockpitBody(modal, { resetScroll: false });
      }
    }
  }

  function renderAccountBucketRow(label, bk) {
    if (!bk || typeof bk.remaining_percent !== "number") return "";
    const pct = Math.max(0, Math.min(100, Math.round(bk.remaining_percent)));
    const col = pctColor(pct, false);
    const resetTs = bk.reset_time ? Date.parse(bk.reset_time) : NaN;
    const cd = fmtCountdown(bk.reset_time)
      || (Number.isFinite(resetTs) && resetTs <= serverNow() ? formatResetFriendlyLabel("已就绪") : "")
      || formatResetFriendlyLabel(bk.reset_friendly);
    const tokHint = bk.est_total_tokens > 0
      ? `${fmtTok(bk.est_remaining_tokens)} / ${fmtTok(bk.est_total_tokens)} tok`
      : "";
    return `
      <div style="display:flex;align-items:center;gap:9px;font-size:12px;font-variant-numeric:tabular-nums;">
        <span style="flex:0 0 60px;color:var(--mgy-ink-3);font-size:11.5px;">${esc(label)}</span>
        <div style="flex:1 1 auto;height:3.5px;border-radius:999px;background:color-mix(in srgb,var(--mgy-ink) 9%,transparent);overflow:hidden;">
          <div style="height:100%;width:${pct}%;background:${col};border-radius:999px;transition:width 420ms cubic-bezier(0.22,1,0.36,1);"></div>
        </div>
        <span style="flex:0 0 36px;text-align:end;font-weight:580;font-size:11.5px;color:${pct <= 15 ? "var(--mgy-red)" : "var(--mgy-ink)"};">${pct}%</span>
        ${tokHint ? `<span style="flex:0 0 auto;font-size:11px;color:var(--mgy-ink-3);">${esc(tokHint)}</span>` : ""}
        ${cd ? `<span style="flex:0 0 auto;min-width:60px;text-align:end;white-space:nowrap;font-size:11px;color:var(--mgy-ink-3);opacity:0.8;">${esc(cd)}</span>` : ""}
      </div>
    `;
  }

  function getCockpitNavMeta() {
    const pick = pick20;
    return [
      {
        group: pick("额度与统计", "額度與統計", "Usage", "クォータ", "Kullanım", "Mức sử dụng", "사용량", "Uso", "Использование", "Uso", "Nutzung", "Utilisation", "Penggunaan", "การใช้งาน", "Utilizzo", "Zużycie", "الاستخدام والحصص", "Використання", "שימוש ומכסות", "Penggunaan"),
        items: [
          {
            id: "accounts",
            label: pick("账号额度与切号", "帳號額度與切號", "Accounts & Quotas", "アカウントと残量", "Hesaplar ve Kotalar", "Tài khoản & Hạn mức", "계정 및 할당량", "Contas e Cotas", "Аккаунты и квоты", "Cuentas y cuotas", "Konten & Kontingente", "Comptes et quotas", "Akun & Kuota", "บัญชีและโควตา", "Account e quote", "Konta i limity", "الحسابات والحصص", "Акаунти й квоти", "חשבונות ומכסות", "Akaun & Kuota"),
            sub: pick("实时额度池、待领取重置卡与低额度自动切号", "即時額度池、待領取重置卡與低額度自動切號", "Live quota pools, banked resets & threshold auto-switch", "クォータ残量と自動アカウント切替", "Canlı kota havuzları ve otomatik hesap değiştirme", "Nhóm hạn mức trực tiếp, lượt đặt lại dự trữ và tự động đổi tài khoản", "실시간 할당량 풀, 예비 리셋 및 임계값 자동 전환", "Pools de cota ao vivo, resets reservados e troca automática", "Пулы квот, накопленные сбросы и автопереключение по порогу", "Grupos de cuota en vivo, reinicios guardados y cambio automático", "Live-Kontingentpools, gespeicherte Resets & automatischer Kontowechsel", "Pools de quota en direct, réinitialisations en réserve et bascule auto", "Pool kuota langsung, reset tersimpan & pindah akun otomatis", "กลุ่มโควตาสด รีเซ็ตสะสม และการสลับบัญชีอัตโนมัติ", "Pool quota live, reset di riserva e cambio automatico su soglia", "Pule limitów na żywo, zapasowe resety i automatyczne przełączanie", "مجموعات الحصص المباشرة وبطاقات إعادة التعيين والتبديل التلقائي", "Живі пули квот, накопичені скидання й автоперемикання за порогом", "מאגרי מכסה חיים, איפוסים שמורים והחלפה אוטומטית לפי סף", "Kumpulan kuota langsung, tetapan semula tersimpan & tukar automatik"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 3 14h9l-1 8 10-12h-9l1-8z"/></svg>`
          },
          {
            id: "tokens",
            label: pick("Token 历史与价值", "Token 歷史與價值", "Token History", "トークン履歴", "Token Geçmişi", "Lịch sử Token", "토큰 기록", "Histórico de Tokens", "История токенов", "Historial de tokens", "Token-Verlauf", "Historique des tokens", "Riwayat Token", "ประวัติ Token", "Cronologia Token", "Historia Tokenów", "سجل Token والقيمة", "Історія токенів", "היסטוריית טוקנים", "Sejarah Token"),
            sub: pick("近 14 日趋势、经典名著体量换算与模型速率", "近 14 日趨勢、名著體量換算與模型速率", "14-day trend, book equivalents & model throughput", "14日トレンド・名著換算・モデル速度", "14 günlük eğilim, kitap eşdeğeri ve model hızı", "Xu hướng 14 ngày, quy đổi sách kinh điển và tốc độ mô hình", "14일 추이, 명작 분량 환산 및 모델 처리량", "Tendência de 14 dias, equivalência em livros e vazão", "Тренд за 14 дней, книжные эквиваленты и скорость моделей", "Tendencia de 14 días, equivalencias en libros y velocidad", "14-Tage-Trend, Buchvergleiche & Modelldurchsatz", "Tendance sur 14 jours, équivalences littéraires et débit des modèles", "Tren 14 hari, setara buku & kecepatan model", "แนวโน้ม 14 วัน การเทียบปริมาณหนังสือ และความเร็วโมเดล", "Andamento 14 giorni, equivalenze in libri e velocità modelli", "Trend 14-dniowy, przelicznik książkowy i wydajność modeli", "اتجاه 14 يوماً ومكافئ الكتب ومعدل إنتاجية النماذج", "14-денний тренд, книжкові еквіваленти та швидкість моделей", "מגמת 14 ימים, מקבילות ספרים ותפוקת מודלים", "Trend 14 hari, padanan buku & daya pemprosesan model"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><line x1="18" y1="20" x2="18" y2="10"/><line x1="12" y1="20" x2="12" y2="4"/><line x1="6" y1="20" x2="6" y2="14"/></svg>`
          }
        ]
      },
      {
        group: pick("智能与偏好", "智慧與偏好", "Intelligence & Sync", "AI と同期設定", "AI ve Eşitleme", "AI & Đồng bộ", "AI 및 동기화", "IA e Sincronização", "ИИ и синхронизация", "IA y sincronización", "KI & Synchronisierung", "IA et synchronisation", "AI & Sinkronisasi", "AI และการซิงค์", "AI e sincronizzazione", "AI i synchronizacja", "الذكاء والمزامنة", "ШІ й синхронізація", "AI וסנכרון", "AI & Penyegerakan"),
        items: [
          {
            id: "ai",
            label: pick("智能辅助", "智慧輔助", "AI Assist", "AI アシスト", "AI Yardımcı", "Trợ lý AI", "AI 어시스트", "Assistente de IA", "ИИ-ассистент", "Asistente IA", "KI-Assistent", "Assistant IA", "Asisten AI", "ผู้ช่วย AI", "Assistente AI", "Asystent AI", "مساعد AI", "ШІ-помічник", "עוזר AI", "Pembantu AI"),
            sub: pick("提示词建议、压缩后上下文回灌与智能辅助主引擎", "提示詞建議、壓縮後上下文回填與智慧輔助主引擎", "Next-prompt suggestions, post-compact context restore & primary engine", "プロンプト提案・圧縮後コンテキスト復元・メイン推論エンジン", "Sonraki istem önerisi, sıkıştırma sonrası bağlam geri yükleme ve ana motor", "Gợi ý lệnh tiếp theo, khôi phục ngữ cảnh sau nén và động cơ chính", "후속 프롬프트 제안, 압축 후 컨텍스트 복원 및 기본 엔진", "Sugestões de próximo prompt, restauração de contexto e motor principal", "Подсказки промптов, восстановление контекста и основной движок", "Sugerencias de prompt, restauración de contexto y motor principal", "Folge-Prompts, Kontextwiederherstellung & Haupt-Engine", "Suggestions de prompt, restauration du contexte et moteur principal", "Saran prompt, pemulihan konteks & mesin utama", "แนะนำพรอมต์ กู้คืนบริบทหลังบีบอัด และเอนจินหลัก", "Suggerimenti prompt, ripristino contesto e motore principale", "Sugestie promptów, przywracanie kontekstu i główny silnik", "اقتراحات الأوامر واستعادة السياق والمحرك الرئيسي", "Підказки промптів, відновлення контексту й основний рушій", "הצעות פרומפט, שחזור הקשר ומנוע ראשי", "Cadangan prom, pemulihan konteks & enjin utama"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m12 3-1.912 5.813a2 2 0 0 1-1.275 1.275L3 12l5.813 1.912a2 2 0 0 1 1.275 1.275L12 21l1.912-5.813a2 2 0 0 1 1.275-1.275L21 12l-5.813-1.912a2 2 0 0 1-1.275-1.275L12 3Z"/></svg>`
          },
          ...(!IS_EN ? [{
            id: "translate",
            label: pick("智能翻译", "智慧翻譯", "Smart Translation", "スマート翻訳", "Akıllı Çeviri", "Dịch thông minh", "스마트 번역", "Tradução Inteligente", "Умный перевод", "Traducción inteligente", "Intelligente Übersetzung", "Traduction intelligente", "Terjemahan Cerdas", "แปลภาษาอัจฉริยะ", "Traduzione intelligente", "Inteligentne tłumaczenie", "الترجمة الذكية", "Розумний переклад", "תרגום חכם", "Terjemahan Pintar"),
            sub: pick("会话标题/步骤/大纲/蜂群翻译、翻译推理通道与诊断日志", "對話標題/步驟/大綱/蜂群翻譯、翻譯推論通道與診斷日誌", "Title, step, outline & swarm translation, channel & logs", "タイトル・手順・概要・Swarm 翻訳、専用チャネルと診断ログ", "Başlık/adım/anahat/Swarm çevirisi, çeviri motoru ve günlükler", "Dịch tiêu đề/bước/mục lục/Swarm, động cơ dịch và nhật ký", "제목/단계/개요/Swarm 번역, 번역 채널 및 진단 로그", "Tradução de títulos/etapas/sumário/Swarm, motor e logs", "Перевод заголовков, шагов, оглавления, Swarm, движок и журнал", "Traducción de títulos, pasos, índice y Swarm, motor y registros", "Titel-, Schritt-, Gliederungs- & Swarm-Übersetzung, Engine & Logs", "Traduction des titres, étapes, plan et Swarm, moteur et journaux", "Terjemahan judul/langkah/kerangka/Swarm, mesin & log", "แปลชื่อ/ขั้นตอน/โครงร่าง/Swarm เอนจินแปลและบันทึก", "Traduzione titoli, passi, indice e Swarm, motore e log", "Tłumaczenie tytułów, kroków, spisu i Swarm, silnik i logi", "ترجمة العناوين والخطوات والفهرس وSwarm والمحرك والسجلات", "Переклад заголовків, кроків, змісту, Swarm, рушій і журнал", "תרגום כותרות, שלבים, מתווה ו-Swarm, מנוע ויומנים", "Terjemahan tajuk/langkah/rangka/Swarm, enjin & log"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="m5 8 6 6"/><path d="m4 14 6-6 2-3"/><path d="M2 5h12"/><path d="M7 2h1"/><path d="m22 22-5-10-5 10"/><path d="M14 18h6"/></svg>`
          }] : []),
          {
            id: "roaming",
            label: pick("跨端同步偏好", "跨端同步偏好", "Cross-Device Sync", "クロス端末同期", "Cihazlar Arası Eşitleme", "Đồng bộ đa thiết bị", "기기 간 동기화", "Sincronização entre dispositivos", "Синхронизация устройств", "Sincronización entre dispositivos", "Geräteübergreifende Synchronisierung", "Synchronisation multi-appareils", "Sinkronisasi Lintas Perangkat", "ซิงค์ข้ามอุปกรณ์", "Sincronizzazione tra dispositivi", "Synchronizacja między urządzeniami", "المزامنة عبر الأجهزة", "Міжпристрійні налаштування", "סנכרון בין מכשירים", "Penyegerakan Merentas Peranti"),
            sub: pick("托管在网关的全局与移动端偏好，修改后自动同步", "託管在閘道的全域與行動端偏好，修改後自動同步", "Gateway-hosted display, order & file limits synced across devices", "ゲートウェイに保存され全端末へ自動同期", "Ağ geçidinde barındırılan görünüm, sıra ve dosya sınırları eşitlenir", "Cài đặt hiển thị, thứ tự và giới hạn tệp lưu trên gateway, tự động đồng bộ", "게이트웨이에 저장된 표시, 정렬 및 파일 제한 설정이 모든 기기에 자동 동기화됩니다", "Preferências de exibição, ordem e limites de arquivo sincronizadas no gateway", "Настройки отображения, сортировки и лимитов файлов в шлюзе для всех устройств", "Preferencias de visualización, orden y límites de archivo sincronizadas", "Im Gateway gespeicherte Anzeige-, Sortier- & Dateilimit-Einstellungen", "Affichage, tri et limites de fichiers stockés sur la passerelle et synchronisés", "Preferensi tampilan, urutan & batas file di Gateway yang tersinkron antar perangkat", "การตั้งค่าการแสดงผล การเรียงลำดับ และขีดจำกัดไฟล์บน Gateway ที่ซิงค์ทุกอุปกรณ์", "Preferenze di visualizzazione, ordine e limiti file salvate sul gateway e sincronizzate", "Ustawienia wyświetlania, kolejności i limitów plików przechowywane w gatewayu i synchronizowane", "إعدادات العرض والترتيب وحدود الملفات المستضافة على البوابة والمتزامنة عبر الأجهزة", "Налаштування відображення, сортування й лімітів файлів у шлюзі для всіх пристроїв", "העדפות תצוגה, מיון ומגבלות קבצים בשער המסונכרנות בין מכשירים", "Keutamaan paparan, susunan & had fail dihoskan gerbang yang disegerakkan merentas peranti"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`
          }
        ]
      },
      {
        group: pick("系统与提醒", "系統與提醒", "System", "システム", "Sistem", "Hệ thống", "시스템", "Sistema", "Система", "Sistema", "System", "Système", "Sistem", "ระบบ", "Sistema", "System", "النظام والتنبيهات", "Система", "מערכת והתראות", "Sistem"),
        items: [
          {
            id: "system",
            label: pick("提醒与宿主机更新", "提醒與宿主機更新", "Alerts & Host Update", "通知とホスト更新", "Uyarılar ve Ağ Geçidi Güncelleme", "Thông báo & Cập nhật máy chủ", "알림 및 호스트 업데이트", "Alertas e Atualização do Host", "Уведомления и обновления", "Alertas y actualización", "Hinweise & Host-Update", "Alertes et mise à jour", "Notifikasi & Pembaruan Host", "การแจ้งเตือนและอัปเดตโฮสต์", "Avvisi e aggiornamento host", "Alerty i aktualizacja hosta", "التنبيهات وتحديث المضيف", "Сповіщення й оновлення хоста", "התראות ועדכון מארח", "Makluman & Kemas Kini Hos"),
            sub: pick("浏览器实时完成/审批弹窗提示与 mgy 网关版本更新", "瀏覽器即時完成/審批彈窗與 mgy 閘道版本更新", "Browser real-time alerts, chime & mgy gateway self-update", "ブラウザ通知とゲートウェイ自動更新", "Canlı tarayıcı uyarıları, ses ve mgy ağ geçidi güncellemesi", "Thông báo trình duyệt trực tiếp, âm báo và tự cập nhật gateway mgy", "브라우저 실시간 알림, 알림음 및 mgy 게이트웨이 자동 업데이트", "Alertas ao vivo do navegador, som e atualização automática do gateway mgy", "Живые уведомления браузера, звук и автообновление шлюза mgy", "Alertas en vivo del navegador, sonido y actualización de mgy", "Live-Browser-Hinweise, Hinweiston & mgy-Gateway-Selbstupdate", "Alertes en direct du navigateur, signal sonore et mise à jour de mgy", "Notifikasi langsung browser, nada & pembaruan mandiri Gateway mgy", "การแจ้งเตือนสดของเบราว์เซอร์ เสียงเตือน และการอัปเดต Gateway mgy", "Avvisi browser in tempo reale, suono e aggiornamento automatico del gateway mgy", "Alerty przeglądarki na żywo, dźwięk i autoaktualizacja gatewaya mgy", "تنبيهات المتصفح الفورية والصوت والتحديث الذاتي لبوابة mgy", "Живі сповіщення браузера, звук і автооновлення шлюзу mgy", "התראות דפדפן בזמן אמת, צליל ועדכון עצמי של שער mgy", "Makluman pelayar masa nyata, nada & kemas kini sendiri gerbang mgy"),
            icon: `<svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9"/><path d="M13.73 21a2 2 0 0 1-3.46 0"/></svg>`
          }
        ]
      }
    ];
  }

  function ensureCockpitShell(modal) {
    if (!modal || modal.dataset.shellBuilt === "1") return;
    modal.dataset.shellBuilt = "1";
    const pick = pick20;
    const navMeta = getCockpitNavMeta();
    const sidebarHtml = navMeta.map((grp) => `
      <div class="mgy-sc-nav-group-lbl">${esc(grp.group)}</div>
      ${grp.items.map((it) => `
        <button data-ck-tab="${esc(it.id)}" type="button" class="mgy-sc-nav-btn">
          ${it.icon}
          <span>${esc(it.label)}</span>
          ${it.id === "system" ? `<span data-ck-upd-dot class="mgy-sc-nav-dot" style="display:none;"></span>` : ""}
        </button>
      `).join("")}
    `).join("");

    modal.innerHTML = `
      <aside class="mgy-sc-sidebar">
        <div class="mgy-sc-brand">
          <span class="mgy-sc-brand-badge">${ICONS.brandMark}</span>
          <div style="min-width:0;">
            <div class="mgy-sc-brand-title">Multigravity</div>
            <div class="mgy-sc-brand-sub">${esc(pick("统一设置中心", "統一設定中心", "Control Center", "統合設定センター", "Kontrol Merkezi", "Trung tâm điều khiển", "제어 센터", "Central de Controle", "Центр управления", "Centro de control", "Kontrollzentrum", "Centre de contrôle", "Pusat Kontrol", "ศูนย์ควบคุม", "Centro di controllo", "Centrum sterowania", "مركز التحكم", "Центр керування", "מרכז בקרה", "Pusat Kawalan"))}</div>
          </div>
        </div>
        <div class="mgy-sc-nav-wrap">
          <span class="mgy-sc-nav-indicator" aria-hidden="true"></span>
          ${sidebarHtml}
        </div>
        <div class="mgy-sc-sidebar-foot">
          <span data-ck-ver>${esc(pick("网关", "閘道", "Gateway", "ゲートウェイ", "Ağ Geçidi", "Cổng", "게이트웨이", "Gateway", "Шлюз", "Gateway", "Gateway", "Passerelle", "Gateway", "เกตเวย์", "Gateway", "Gateway", "البوابة", "Шлюз", "שער", "Gerbang"))}</span>
          ${window.__MGY_APP_EMBED__ ? "" : `<a href="/pwa" style="color:var(--mgy-ink-2);text-decoration:none;font-weight:500;">${esc(pick("打开 PWA ↗", "開啟 PWA ↗", "Open PWA ↗", "PWA を開く ↗", "PWA'yı Aç ↗", "Mở PWA ↗", "PWA 열기 ↗", "Abrir PWA ↗", "Открыть PWA ↗", "Abrir PWA ↗", "PWA öffnen ↗", "Ouvrir PWA ↗", "Buka PWA ↗", "เปิด PWA ↗", "Apri PWA ↗", "Otwórz PWA ↗", "فتح PWA ↗", "Відкрити PWA ↗", "פתח PWA ↗", "Buka PWA ↗"))}</a>`}
        </div>
      </aside>
      <section class="mgy-sc-main">
        <header class="mgy-sc-header">
          <div style="min-width:0;">
            <div data-ck-title class="mgy-sc-header-title"></div>
            <div data-ck-sub class="mgy-sc-header-sub"></div>
          </div>
          <div style="display:inline-flex;align-items:center;gap:8px;flex-shrink:0;">
            <span data-ck-sync-pill class="mgy-sc-sync-pill" role="status" aria-live="polite"></span>
            <button data-ck-mask-btn type="button" class="mgy-sc-btn sm" style="display:none;"><span>${esc(T.maskEmail)}</span></button>
            <button data-ck-refresh type="button" class="mgy-sc-btn sm" style="display:none;">${ICONS.refresh}<span data-ck-refresh-lbl>${esc(T.refresh)}</span></button>
            <button data-ck-close type="button" class="mgy-sc-close-btn" aria-label="${esc(T.dismissTip)}">${ICONS.close}</button>
          </div>
        </header>
        <div data-ck-body class="mgy-sc-body"></div>
      </section>
    `;

    modal.querySelector("[data-ck-close]").addEventListener("click", () => {
      closeCockpitModal();
    });
    modal.querySelector("[data-ck-refresh]").addEventListener("click", () => {
      if (cockpitState.tab === "accounts") loadCockpitQuotas(true);
      else if (cockpitState.tab === "tokens") loadTokenHistory(true);
    });
    modal.querySelector("[data-ck-mask-btn]").addEventListener("click", () => {
      patchUIPreferences({ cockpitEmailMasked: !cockpitState.maskEmail }, { silentRender: false });
    });
    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      b.addEventListener("click", () => {
        const nextTab = b.getAttribute("data-ck-tab") || "accounts";
        if (nextTab === cockpitState.tab) return;
        cockpitState.tab = nextTab;
        cockpitState.confirmSwitchId = "";
        updateCockpitChrome(modal);
        renderCockpitBody(modal, { resetScroll: true, animate: true });
        ensureTabDataLoaded(nextTab);
      });
    });
  }

  function updateCockpitChrome(modal) {
    if (!modal || !modal.isConnected) return;
    let tab = cockpitState.tab === "notif" ? "system" : (cockpitState.tab || "accounts");
    if (tab === "ai_logs") tab = IS_EN ? "ai" : "translate";
    if (IS_EN && tab === "translate") tab = "ai";
    cockpitState.tab = tab;
    const navMeta = getCockpitNavMeta();
    const activeMeta = navMeta.flatMap((g) => g.items).find((it) => it.id === tab) || navMeta[0].items[0];
    const busy = tab === "accounts" ? cockpitState.loadingQuotas : (tab === "tokens" ? cockpitState.loadingTokens : false);

    modal.querySelectorAll("[data-ck-tab]").forEach((b) => {
      b.classList.toggle("active", b.getAttribute("data-ck-tab") === tab);
    });
    syncCockpitNavIndicator(modal);
    const updDot = modal.querySelector("[data-ck-upd-dot]");
    if (updDot) {
      updDot.style.display = (cockpitState.selfUpdate && cockpitState.selfUpdate.updateAvailable) ? "" : "none";
    }
    const verEl = modal.querySelector("[data-ck-ver]");
    if (verEl && cockpitState.selfUpdate && cockpitState.selfUpdate.currentVersion) {
      verEl.textContent = "v" + String(cockpitState.selfUpdate.currentVersion).replace(/^v/i, "");
    }
    const titleEl = modal.querySelector("[data-ck-title]");
    if (titleEl) titleEl.textContent = activeMeta.label;
    const subEl = modal.querySelector("[data-ck-sub]");
    if (subEl) subEl.textContent = activeMeta.sub;

    const maskBtn = modal.querySelector("[data-ck-mask-btn]");
    if (maskBtn) {
      maskBtn.style.display = tab === "accounts" ? "inline-flex" : "none";
      maskBtn.classList.toggle("active", !!cockpitState.maskEmail);
    }
    const refBtn = modal.querySelector("[data-ck-refresh]");
    if (refBtn) {
      refBtn.style.display = (tab === "accounts" || tab === "tokens") ? "inline-flex" : "none";
      refBtn.disabled = !!busy;
      const lbl = refBtn.querySelector("[data-ck-refresh-lbl]");
      if (lbl) lbl.textContent = busy ? T.refreshing : T.refresh;
    }
  }

  function renderLoadingSkeletonHtml(kind) {
    if (kind === "tokens") {
      return `
        <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px;">
          ${[0, 1, 2, 3].map(() => `<div class="mgy-sc-card mgy-sc-card-pad" style="gap:8px;"><div class="mgy-sc-skel" style="height:11px;width:54%;"></div><div class="mgy-sc-skel" style="height:22px;width:72%;"></div></div>`).join("")}
        </div>
        <div class="mgy-sc-card mgy-sc-card-pad" style="gap:12px;">
          <div class="mgy-sc-skel" style="height:12px;width:36%;"></div>
          <div class="mgy-sc-skel" style="height:108px;width:100%;"></div>
        </div>
      `;
    }
    return [0, 1].map(() => `
      <div class="mgy-sc-card mgy-sc-card-pad" style="gap:10px;">
        <div style="display:flex;justify-content:space-between;align-items:center;gap:12px;">
          <div class="mgy-sc-skel" style="height:16px;width:44%;"></div>
          <div class="mgy-sc-skel" style="height:26px;width:78px;"></div>
        </div>
        <div class="mgy-sc-skel" style="height:10px;width:100%;"></div>
        <div class="mgy-sc-skel" style="height:10px;width:86%;"></div>
      </div>
    `).join("");
  }

  const DESKTOP_FX_CURRENCIES = [
    { code: "USD", symbol: "$", zeroDec: false, fallback: 1.0 },
    { code: "CNY", symbol: "¥", zeroDec: false, fallback: 7.25 },
    { code: "JPY", symbol: "¥", zeroDec: true, fallback: 154.0 },
    { code: "EUR", symbol: "€", zeroDec: false, fallback: 0.92 },
    { code: "HKD", symbol: "HK$", zeroDec: false, fallback: 7.78 },
    { code: "TWD", symbol: "NT$", zeroDec: false, fallback: 32.5 },
    { code: "KRW", symbol: "₩", zeroDec: true, fallback: 1380.0 },
    { code: "GBP", symbol: "£", zeroDec: false, fallback: 0.79 },
    { code: "SGD", symbol: "S$", zeroDec: false, fallback: 1.34 },
    { code: "THB", symbol: "฿", zeroDec: false, fallback: 34.5 },
    { code: "VND", symbol: "₫", zeroDec: true, fallback: 25400.0 },
    { code: "TRY", symbol: "₺", zeroDec: false, fallback: 35.0 },
    { code: "BRL", symbol: "R$", zeroDec: false, fallback: 5.80 },
    { code: "IDR", symbol: "Rp", zeroDec: true, fallback: 16200.0 },
    { code: "RUB", symbol: "₽", zeroDec: false, fallback: 92.0 },
    { code: "CAD", symbol: "CA$", zeroDec: false, fallback: 1.39 }
  ];
  const DESKTOP_FX_MAP = Object.fromEntries(DESKTOP_FX_CURRENCIES.map((c) => [c.code, c]));

  function desktopDefaultCurrency() {
    if (IS_ZH) return "CNY";
    if (IS_ZH_HANT) return "TWD";
    if (IS_JA) return "JPY";
    if (IS_KO) return "KRW";
    if (IS_DE || IS_FR || IS_ES || IS_IT) return "EUR";
    if (IS_TH) return "THB";
    if (IS_VI) return "VND";
    if (IS_TR) return "TRY";
    if (IS_PT_BR) return "BRL";
    if (IS_ID) return "IDR";
    if (IS_RU) return "RUB";
    return "USD";
  }

  function getDesktopDisplayCurrencyPref() {
    const raw = String(cockpitState.uiPrefs?.displayCurrency || "auto").trim();
    if (!raw || raw.toLowerCase() === "auto" || raw.toLowerCase() === "system") return "auto";
    const u = raw.toUpperCase();
    return DESKTOP_FX_MAP[u] ? u : "auto";
  }

  function fmtDesktopCurrency(usd, code, fxRates, summary) {
    const meta = DESKTOP_FX_MAP[code] || DESKTOP_FX_MAP.USD;
    let rate = 1.0;
    if (meta.code !== "USD") {
      const live = fxRates && Number(fxRates[meta.code]);
      if (Number.isFinite(live) && live > 0) rate = live;
      else if (meta.code === "CNY" && summary && Number(summary.estimated_cost_usd) > 0 && Number(summary.estimated_cost_cny) > 0) {
        rate = Number(summary.estimated_cost_cny) / Number(summary.estimated_cost_usd);
      } else {
        rate = meta.fallback;
      }
    }
    const val = (Number(usd) || 0) * rate;
    const dec = meta.zeroDec ? 0 : 2;
    return meta.symbol + val.toLocaleString("en-US", { minimumFractionDigits: dec, maximumFractionDigits: dec });
  }

  function openDesktopCurrencyPopover(anchorEl, modal) {
    const old = document.getElementById("mgy-desktop-cur-pop");
    if (old) {
      old._cleanup?.();
      old.remove();
      return;
    }
    const curPref = getDesktopDisplayCurrencyPref();
    const localDef = desktopDefaultCurrency();
    const rect = anchorEl.getBoundingClientRect();
    const pop = document.createElement("div");
    pop.id = "mgy-desktop-cur-pop";
    if (IS_RTL) pop.setAttribute("dir", "rtl");
    const popW = 200;
    const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.right - popW));
    const top = Math.min(window.innerHeight - 250, Math.round(rect.bottom + 6));
    pop.style.cssText = `position:fixed;left:${left}px;top:${top}px;width:${popW}px;max-height:240px;overflow-y:auto;z-index:2147483647;border-radius:10px;background:var(--mgy-surface);color:var(--mgy-ink);border:1px solid var(--mgy-border);box-shadow:0 12px 32px rgba(0,0,0,0.36);padding:4px;display:flex;flex-direction:column;gap:2px;font-size:12px;`;
    const row = (code, label, sym) => {
      const active = curPref === code;
      return `<button type="button" data-dcur="${esc(code)}" style="width:100%;display:flex;align-items:center;justify-content:space-between;padding:6px 8px;border:none;border-radius:7px;background:${active ? "var(--mgy-surface-hover)" : "transparent"};color:${active ? "var(--mgy-accent)" : "var(--mgy-ink)"};font-weight:${active ? "600" : "500"};cursor:pointer;text-align:start;"><span>${esc(label)}</span><span style="opacity:0.75;font-family:ui-monospace,monospace;">${esc(sym)}${active ? " ✓" : ""}</span></button>`;
    };
    const autoLabel = pick20("跟随语言", "跟隨語言", "Auto", "自動", "Otomatik", "Tự động", "자동", "Automático", "Авто", "Automático", "Automatisch", "Auto", "Otomatis", "อัตโนมัติ", "Auto", "Auto", "تلقائي", "Авто", "אוטומטי", "Auto");
    pop.innerHTML = row("auto", autoLabel, localDef) + DESKTOP_FX_CURRENCIES.map((c) => row(c.code, c.code, c.symbol)).join("");
    document.body.appendChild(pop);
    const close = () => {
      pop._cleanup?.();
      pop.remove();
    };
    const onOut = (ev) => {
      if (!pop.contains(ev.target) && !anchorEl.contains(ev.target)) close();
    };
    const tmr = setTimeout(() => document.addEventListener("click", onOut, true), 0);
    pop._cleanup = () => {
      clearTimeout(tmr);
      document.removeEventListener("click", onOut, true);
    };
    pop.addEventListener("click", (ev) => {
      const b = ev.target.closest("[data-dcur]");
      if (!b) return;
      const code = b.getAttribute("data-dcur");
      close();
      cockpitState.uiPrefs = Object.assign({}, cockpitState.uiPrefs || {}, { displayCurrency: code });
      patchUIPreferences({ displayCurrency: code }, { silentRender: true });
      if (modal && cockpitState.tab === "tokens") renderCockpitBody(modal, { resetScroll: false });
    });
  }

  function renderCockpitBody(modal, opts) {
    if (!modal || !modal.isConnected) return;
    ensureCockpitShell(modal);
    const bodyEl = modal.querySelector("[data-ck-body]");
    if (!bodyEl) return;

    const resetScroll = !!(opts && opts.resetScroll);
    const shouldAnimate = !!(opts && opts.animate);
    const prevScroll = resetScroll ? 0 : bodyEl.scrollTop;
    if (shouldAnimate) {
      bodyEl.classList.remove("is-entering");
      void bodyEl.offsetWidth;
      bodyEl.classList.add("is-entering");
    } else {
      bodyEl.classList.remove("is-entering");
    }
    let tab = cockpitState.tab === "notif" ? "system" : (cockpitState.tab || "accounts");
    const wantLogsSubtab = tab === "ai_logs";
    if (tab === "ai_logs") tab = IS_EN ? "ai" : "translate";
    if (IS_EN && tab === "translate") tab = "ai";
    cockpitState.tab = tab;
    const busy = tab === "accounts" ? cockpitState.loadingQuotas : (tab === "tokens" ? cockpitState.loadingTokens : false);
    const pick = pick20;

    let bodyHtml = "";
    if (tab === "system") {
      bodyHtml = buildNotificationControlsHtml(true) + renderSelfUpdateCardHtml() + renderMcpToolsCardHtml();
    } else if (tab === "roaming") {
      bodyHtml = renderRoamingTabHtml();
    } else if (tab === "ai" || tab === "translate") {
      bodyHtml = `<div id="mgy-sc-ai-mount"></div>`;
    } else if (tab === "accounts") {
      const q = cockpitState.quotas;
      const allAccs = [];
      if (q && q.current_account) allAccs.push(q.current_account);
      if (q && Array.isArray(q.accounts)) {
        q.accounts.forEach((a) => {
          if (!allAccs.some((x) => x.id === a.id || (x.email && x.email === a.email))) {
            allAccs.push(a);
          }
        });
      }
      if (!allAccs.length) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("accounts")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const confirmLbl = pick("确认切号", "確認切號", "Confirm", "確定", "Onayla", "Xác nhận", "확인", "Confirmar", "Подтвердить", "Confirmar", "Bestätigen", "Confirmer", "Konfirmasi", "ยืนยัน", "Conferma", "Potwierdź", "تأكيد", "Підтвердити", "אישור", "Sahkan");
        const cancelLbl = pick("取消", "取消", "Cancel", "キャンセル", "İptal", "Hủy", "취소", "Cancelar", "Отмена", "Cancelar", "Abbrechen", "Annuler", "Batal", "ยกเลิก", "Annulla", "Anuluj", "إلغاء", "Скасувати", "ביטול", "Batal");
        bodyHtml = allAccs.map((acc) => {
          const isCur = !!acc.is_current;
          const pace = calcWeeklyPaceBadge(acc.gemini_weekly);
          const dispEmail = maskEmailAddr(acc.email || acc.name || acc.id, cockpitState.maskEmail);
          const isConfirming = !isCur && acc.id && cockpitState.confirmSwitchId === acc.id;
          return `
            <div class="mgy-sc-card mgy-sc-card-pad" style="${isCur ? "border-color:var(--mgy-line-strong);box-shadow:inset 0 0 0 1px var(--mgy-line);" : ""}">
              <div style="display:flex;align-items:center;justify-content:space-between;gap:8px;flex-wrap:wrap;">
                <div style="display:flex;align-items:center;gap:7px;min-width:0;flex-wrap:wrap;">
                  <span style="font-size:13.5px;font-weight:600;letter-spacing:-0.015em;color:var(--mgy-ink);">${esc(dispEmail)}</span>
                  ${acc.subscription_tier ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:550;background:var(--mgy-surface-hover);color:var(--mgy-ink-2);">${esc(acc.subscription_tier)}</span>` : ""}
                  ${isCur ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:580;background:var(--mgy-green-soft);color:var(--mgy-green);">${esc(T.currentBadge)}</span>` : ""}
                  ${pace ? `<span style="padding:2px 7px;border-radius:5px;font-size:10.5px;font-weight:500;background:var(--mgy-surface-hover);color:${pace.healthy ? "var(--mgy-ink-2)" : "var(--mgy-orange)"};">${esc(pace.label)}</span>` : ""}
                </div>
                ${!isCur && acc.id ? (isConfirming ? `
                  <div style="display:inline-flex;align-items:center;gap:6px;flex-shrink:0;">
                    <button data-acc-confirm="${esc(acc.id)}" type="button" class="mgy-sc-btn danger sm" ${cockpitState.switchingId ? "disabled" : ""}>
                      ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(confirmLbl)}
                    </button>
                    <button data-acc-cancel type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>${esc(cancelLbl)}</button>
                  </div>
                ` : `
                  <button data-acc-switch="${esc(acc.id)}" type="button" class="mgy-sc-btn sm" ${cockpitState.switchingId ? "disabled" : ""}>
                    ${cockpitState.switchingId === acc.id ? esc(T.switching) : esc(T.switchBtn)}
                  </button>
                `) : ""}
              </div>
              <div style="display:flex;flex-direction:column;gap:5px;">
                <div style="font-size:11px;font-weight:600;color:var(--mgy-ink-2);">Gemini</div>
                ${renderAccountBucketRow(T.w5h, acc.gemini_5h)}
                ${renderAccountBucketRow(T.wWeek, acc.gemini_weekly)}
              </div>
              ${(acc.claude_5h || acc.claude_weekly) ? `
                <div style="display:flex;flex-direction:column;gap:5px;">
                  <div style="font-size:11px;font-weight:600;color:var(--mgy-ink-2);">Claude / GPT</div>
                  ${renderAccountBucketRow(T.w5h, acc.claude_5h)}
                  ${renderAccountBucketRow(T.wWeek, acc.claude_weekly)}
                </div>
              ` : ""}
              ${renderBankedResetsRow(acc)}
            </div>
          `;
        }).join("") + renderAutoSwitchCardHtml();
      }
    } else {
      const th = cockpitState.tokenHistory;
      if (!th || !th.summary) {
        bodyHtml = busy
          ? renderLoadingSkeletonHtml("tokens")
          : `<div style="padding:36px;text-align:center;color:var(--mgy-ink-3);">—</div>`;
      } else {
        const s = th.summary;
        const days = Array.isArray(th.daily_matrix) ? th.daily_matrix.slice(-14) : [];
        const maxDay = Math.max(1, ...days.map((d) => Number(d.total || 0)));
        const modelsObj = th.model_summary || {};
        const modelRows = Array.isArray(modelsObj)
          ? modelsObj
          : Object.entries(modelsObj).map(([k, v]) => Object.assign({ model: k }, v));
        modelRows.sort((a, b) => Number(b.total || b.total_tokens || 0) - Number(a.total || a.total_tokens || 0));
        const maxMod = Math.max(1, ...modelRows.map((m) => Number(m.total || m.total_tokens || 0)));
        const bk = resolveDesktopBookEquiv(th);
        const curPref = getDesktopDisplayCurrencyPref();
        const fxRates = th.fx_rates || null;
        const localAutoCode = desktopDefaultCurrency();
        const primaryCode = curPref === "auto" ? localAutoCode : curPref;
        const primaryCostStr = fmtDesktopCurrency(s.estimated_cost_usd, primaryCode, fxRates, s);
        const roiPart = s.monthly_roi_multiple ? `${Number(s.monthly_roi_multiple).toFixed(1)}x` : "";
        let secondaryCostStr = "";
        if (primaryCode !== "USD") {
          secondaryCostStr = `≈ ${fmtDesktopCurrency(s.estimated_cost_usd, "USD", fxRates, s)}${roiPart ? ` · ${roiPart}` : ""}`;
        } else if (roiPart) {
          secondaryCostStr = roiPart;
        }
        const curTip = pick20("点击切换显示币种", "點擊切換顯示幣種", "Click to switch currency", "クリックして通貨を切替", "Para birimini değiştirmek için tıklayın", "Nhấn để đổi tiền tệ", "클릭하여 통화 변경", "Clique para alterar a moeda", "Нажмите для смены валюты", "Haz clic para cambiar la moneda", "Klicken zum Wechseln der Währung", "Cliquer pour changer de devise", "Klik untuk ganti mata uang", "คลิกเพื่อเปลี่ยนสกุลเงิน", "Clicca per cambiare valuta", "Kliknij, aby zmienić walutę", "انقر لتغيير العملة", "Натисніть, щоб змінити валюту", "לחץ להחלפת מטבע", "Klik untuk menukar mata wang");

        bodyHtml = `
          <div style="display:grid;grid-template-columns:repeat(auto-fit,minmax(140px,1fr));gap:10px;font-variant-numeric:tabular-nums;">
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpiToday)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.today_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpi7d)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.last_7d_tokens)}</div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:4px;">
              <div style="font-size:11px;color:var(--mgy-ink-2);">${esc(T.kpiMonth)}</div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${fmtTok(s.this_month_tokens)} <span style="font-size:11px;font-weight:400;color:var(--mgy-ink-3);">(${fmtNum(s.total_steps)})</span></div>
            </div>
            <div class="mgy-sc-card mgy-sc-card-pad" data-desktop-cur-card="1" role="button" tabindex="0" title="${esc(curTip)}" style="gap:3px;cursor:pointer;">
              <div style="font-size:11px;color:var(--mgy-ink-2);display:flex;align-items:center;justify-content:space-between;gap:4px;"><span>${esc(T.kpiValue)}</span><span style="font-size:10px;opacity:0.7;font-family:ui-monospace,monospace;">${esc(primaryCode)}</span></div>
              <div style="font-size:18px;font-weight:700;color:var(--mgy-ink);">${esc(primaryCostStr)}</div>
              ${secondaryCostStr ? `<div style="font-size:11px;color:var(--mgy-ink-3);white-space:nowrap;overflow:hidden;text-overflow:ellipsis;">${esc(secondaryCostStr)}</div>` : ""}
            </div>
          </div>
          ${bk ? `<div class="mgy-sc-card mgy-sc-card-accent" style="color:var(--mgy-ink);">${esc(bk)}</div>` : ""}
          ${days.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad">
              <div style="font-weight:600;font-size:12px;color:var(--mgy-ink-2);">${esc(T.dailyChart)}</div>
              <div style="overflow-x:auto;padding-bottom:2px;">
                <div style="min-width:360px;height:114px;display:flex;align-items:flex-end;gap:6px;padding-top:10px;">
                  ${days.map((d, idx) => {
                    const hPct = Math.max(4, Math.round((Number(d.total || 0) / maxDay) * 100));
                    const shortDate = String(d.date || "").slice(5);
                    const tip = `${d.date}: ${fmtTok(d.total)} tok · ${fmtDesktopCurrency(d.cost_usd || 0, primaryCode, fxRates, s)}`;
                    return `
                      <div title="${esc(tip)}" style="flex:1 1 0;min-width:20px;height:100%;display:flex;flex-direction:column;justify-content:flex-end;align-items:center;gap:4px;">
                        <div style="width:100%;max-width:26px;height:${hPct}%;border-radius:5px 5px 2px 2px;background:var(--mgy-accent);opacity:${idx === days.length - 1 ? "1" : "0.72"};"></div>
                        <span style="font-size:9.5px;color:var(--mgy-ink-3);white-space:nowrap;">${esc(shortDate)}</span>
                      </div>
                    `;
                  }).join("")}
                </div>
              </div>
            </div>
          ` : ""}
          ${modelRows.length ? `
            <div class="mgy-sc-card mgy-sc-card-pad" style="gap:9px;">
              <div style="font-weight:600;font-size:12px;color:var(--mgy-ink-2);">${esc(T.modelRank)}</div>
              ${modelRows.slice(0, 10).map((m) => {
                const tot = Number(m.total || m.total_tokens || 0);
                const wPct = Math.max(2, Math.round((tot / maxMod) * 100));
                const usd = m.cost_usd != null ? fmtDesktopCurrency(m.cost_usd, primaryCode, fxRates, s) : "";
                const speed = m.median_tps > 0.1 ? `${Math.round(m.median_tps)} t/s` : "";
                return `
                  <div style="display:flex;flex-direction:column;gap:4px;font-size:12px;">
                    <div style="display:flex;justify-content:space-between;gap:8px;">
                      <span style="font-weight:500;color:var(--mgy-ink);">${esc(m.model || m.name || pick("模型", "模型", "Model", "モデル", "Model", "Mô hình", "모델", "Modelo", "Модель", "Modelo", "Modell", "Modèle", "Model", "โมเดล", "Modello", "Model", "النموذج", "Модель", "מודל", "Model"))}</span>
                      <span style="color:var(--mgy-ink-2);font-variant-numeric:tabular-nums;"><b style="color:var(--mgy-ink);">${fmtTok(tot)}</b>${usd ? ` · ${esc(usd)}` : ""}${speed ? ` · <span style="color:var(--mgy-green-text);font-weight:600;">${esc(speed)}</span>` : ""}</span>
                    </div>
                    <div style="height:5px;border-radius:999px;background:var(--mgy-surface-hover);overflow:hidden;">
                      <div style="height:100%;width:${wPct}%;background:var(--mgy-accent);border-radius:999px;"></div>
                    </div>
                  </div>
                `;
              }).join("")}
            </div>
          ` : ""}
        `;
      }
    }

    bodyEl.innerHTML = bodyHtml;
    bodyEl.scrollTop = prevScroll;

    if (tab === "ai" || tab === "translate") {
      const mountEl = bodyEl.querySelector("#mgy-sc-ai-mount");
      if (mountEl && typeof window.__mgyMountAIAssistTab === "function") {
        window.__mgyMountAIAssistTab(mountEl, tab === "translate" ? (wantLogsSubtab ? "translate_logs" : "translate") : "assist");
      }
    } else if (tab === "roaming") {
      bindRoamingTabEvents(bodyEl);
    } else if (tab === "system") {
      bindNotificationControlEvents(bodyEl, () => renderCockpitBody(modal, { resetScroll: false }));
      const suCheck = bodyEl.querySelector("[data-su-check]");
      if (suCheck) suCheck.addEventListener("click", () => loadSelfUpdateStatus(true));
      bodyEl.querySelectorAll("[data-su-channel]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const ch = btn.getAttribute("data-su-channel");
          if (ch === "stable" || ch === "beta") loadSelfUpdateStatus(true, ch);
        });
      });
      const suApply = bodyEl.querySelector("[data-su-apply]");
      if (suApply) suApply.addEventListener("click", () => applySelfUpdate());
      const mcpRef = bodyEl.querySelector("[data-mcp-refresh]");
      if (mcpRef) mcpRef.addEventListener("click", () => refreshMcpServers());
    } else if (tab === "accounts") {
      bodyEl.querySelectorAll("[data-acc-switch]").forEach((b) => {
        b.addEventListener("click", () => {
          const id = b.getAttribute("data-acc-switch");
          if (!id) return;
          cockpitState.confirmSwitchId = id;
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-cancel]").forEach((b) => {
        b.addEventListener("click", () => {
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
        });
      });
      bodyEl.querySelectorAll("[data-acc-confirm]").forEach((b) => {
        b.addEventListener("click", async () => {
          const id = b.getAttribute("data-acc-confirm");
          if (!id) return;
          cockpitState.switchingId = id;
          cockpitState.confirmSwitchId = "";
          renderCockpitBody(modal, { resetScroll: false });
          try {
            const res = await fetch("/api/v1/cockpit/switch", {
              method: "POST",
              credentials: "same-origin",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ account_id: id })
            });
            if (res.ok) {
              const payload = await res.json().catch(() => ({}));
              await loadCockpitQuotas(false);
              if (window.__mgyRefreshSidebarQuota) window.__mgyRefreshSidebarQuota();
              flashCockpitSyncPill(pick20("已切换 · 正在同步工作台…", "已切換・同步中…", "Switched · Syncing…", "切替済み・同期中…", "Değiştirildi · Eşitleniyor…", "Đã chuyển · Đang đồng bộ…", "전환됨 · 동기화 중…", "Trocado · Sincronizando…", "Переключено · Синхронизация…", "Cambiado · Sincronizando…", "Gewechselt · Synchronisiere…", "Basculé · Synchronisation…", "Beralih · Menyinkronkan…", "สลับแล้ว · กำลังซิงค์…", "Cambiato · Sincronizzazione…", "Przełączono · Synchronizowanie…", "تم التبديل · جارٍ المزامنة…", "Перемкнуто · Синхронізація…", "הוחלף · מסנכרן…", "Ditukar · Menyegerakkan…"), false);
              scheduleAccountSwitchSoftReload(payload && payload.account_epoch, payload && payload.email, "manual_switch");
            } else {
              flashCockpitSyncPill(pick20("切换失败", "切換失敗", "Switch failed", "切替に失敗しました", "Değiştirme başarısız", "Chuyển tài khoản thất bại", "전환 실패", "Falha ao trocar", "Ошибка переключения", "Error al cambiar", "Wechsel fehlgeschlagen", "Échec du changement", "Gagal mengganti", "สลับบัญชีไม่สำเร็จ", "Cambio non riuscito", "Przełączanie nie powiodło się", "فشل التبديل", "Не вдалося перемкнути", "ההחלפה נכשלה", "Gagal menukar"), true);
            }
          } catch (_) {
            flashCockpitSyncPill(pick20("切换失败", "切換失敗", "Switch failed", "切替に失敗しました", "Değiştirme başarısız", "Chuyển tài khoản thất bại", "전환 실패", "Falha ao trocar", "Ошибка переключения", "Error al cambiar", "Wechsel fehlgeschlagen", "Échec du changement", "Gagal mengganti", "สลับบัญชีไม่สำเร็จ", "Cambio non riuscito", "Przełączanie nie powiodło się", "فشل التبديل", "Не вдалося перемкнути", "ההחלפה נכשלה", "Gagal menukar"), true);
          } finally {
            cockpitState.switchingId = "";
            const liveModal = getLiveCockpitModal();
            if (liveModal && cockpitState.tab === "accounts") renderCockpitBody(liveModal, { resetScroll: false });
          }
        });
      });
      const asEn = bodyEl.querySelector("[data-as-enabled]");
      if (asEn) {
        asEn.addEventListener("click", () => {
          const nextVal = asEn.getAttribute("aria-checked") !== "true";
          asEn.setAttribute("aria-checked", nextVal ? "true" : "false");
          bodyEl.querySelectorAll('[data-as-dep="1"]').forEach((row) => {
            row.style.opacity = nextVal ? "" : "0.46";
            row.style.pointerEvents = nextVal ? "" : "none";
          });
          saveAutoSwitchPatch({ enabled: nextVal });
        });
      }
      const asBk = bodyEl.querySelector("[data-as-bucket]");
      if (asBk) {
        asBk.addEventListener("change", () => saveAutoSwitchPatch({ target_bucket: asBk.value }));
      }
      const asTh = bodyEl.querySelector("[data-as-thresh]");
      if (asTh) {
        asTh.addEventListener("change", () => saveAutoSwitchPatch({ threshold_percent: Number(asTh.value) }));
      }
      const asId = bodyEl.querySelector("[data-as-idle]");
      if (asId) {
        asId.addEventListener("click", () => {
          const nextVal = asId.getAttribute("aria-checked") !== "true";
          asId.setAttribute("aria-checked", nextVal ? "true" : "false");
          saveAutoSwitchPatch({ wait_until_idle: nextVal });
        });
      }
    } else if (tab === "tokens") {
      const curCard = bodyEl.querySelector('[data-desktop-cur-card="1"]');
      if (curCard) {
        curCard.addEventListener("click", (ev) => {
          ev.stopPropagation();
          openDesktopCurrencyPopover(curCard, modal);
        });
        curCard.addEventListener("keydown", (ev) => {
          if (ev.key === "Enter" || ev.key === " ") {
            ev.preventDefault();
            openDesktopCurrencyPopover(curCard, modal);
          }
        });
      }
    }
  }

