(() => {
  if (window.__MGY_DESKTOP_DRAFTS_SYNC_LOADED__) return;
  window.__MGY_DESKTOP_DRAFTS_SYNC_LOADED__ = true;

  const UI_LANG = String(window.__MGY_DESKTOP_LANG__ || "zh").toLowerCase().replace(/_/g, "-");
  const IS_ZH = UI_LANG === "zh" || UI_LANG === "zh-hans" || UI_LANG === "zh-cn";
  const IS_ZH_HANT = UI_LANG === "zh-hant" || UI_LANG.startsWith("zh-tw") || UI_LANG.startsWith("zh-hk") || UI_LANG.startsWith("zh-mo");
  const IS_JA = UI_LANG === "ja" || UI_LANG.startsWith("ja-");
  const IS_TR = UI_LANG === "tr" || UI_LANG.startsWith("tr-");
  const IS_VI = UI_LANG === "vi" || UI_LANG.startsWith("vi-");
  const IS_KO = UI_LANG === "ko" || UI_LANG.startsWith("ko-");
  const IS_PT_BR = UI_LANG === "pt-br" || UI_LANG === "pt" || UI_LANG.startsWith("pt-");
  const IS_RU = UI_LANG === "ru" || UI_LANG.startsWith("ru-");
  const IS_ES = UI_LANG === "es" || UI_LANG.startsWith("es-");
  const IS_DE = UI_LANG === "de" || UI_LANG.startsWith("de-");
  const IS_FR = UI_LANG === "fr" || UI_LANG.startsWith("fr-");
  const IS_ID = UI_LANG === "id" || UI_LANG.startsWith("id-") || UI_LANG === "in" || UI_LANG.startsWith("in-");
  const IS_TH = UI_LANG === "th" || UI_LANG.startsWith("th-");
  const IS_IT = UI_LANG === "it" || UI_LANG.startsWith("it-");
  const IS_PL = UI_LANG === "pl" || UI_LANG.startsWith("pl-");
  const IS_AR = UI_LANG === "ar" || UI_LANG.startsWith("ar-");
  const IS_UK = UI_LANG === "uk" || UI_LANG.startsWith("uk-");
  const IS_HE = UI_LANG === "he" || UI_LANG.startsWith("he-") || UI_LANG === "iw" || UI_LANG.startsWith("iw-");
  const IS_MS = UI_LANG === "ms" || UI_LANG.startsWith("ms-");
  const IS_RTL = IS_AR || IS_HE;
  const IS_EN = !IS_ZH && !IS_ZH_HANT && !IS_JA && !IS_TR && !IS_VI && !IS_KO && !IS_PT_BR && !IS_RU && !IS_ES && !IS_DE && !IS_FR && !IS_ID && !IS_TH && !IS_IT && !IS_PL && !IS_AR && !IS_UK && !IS_HE && !IS_MS;
  const plPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    const m10 = a % 10, m100 = a % 100;
    return (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) ? few : many;
  };
  const arPlural = (n, zero, one, two, few, many, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 0) return zero;
    if (a === 1) return one;
    if (a === 2) return two;
    const m100 = a % 100;
    if (m100 >= 3 && m100 <= 10) return few;
    if (m100 >= 11 && m100 <= 99) return many;
    return other;
  };
  const ukPlural = (n, one, few, many) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    const m10 = a % 10, m100 = a % 100;
    if (m10 === 1 && m100 !== 11) return one;
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
    return many;
  };
  const hePlural = (n, one, two, other) => {
    const a = Math.abs(Math.trunc(Number(n) || 0));
    if (a === 1) return one;
    if (a === 2 && two) return two;
    return other;
  };

  const STORAGE_KEY = "conversation-input-drafts";
  const DEVICE_ID_KEY = "mgy_draft_device_id";
  const REVS_KEY = "mgy_draft_revs";
  const GLOBAL_REV_KEY = "mgy_draft_global_rev";
  const DEVICE_LABEL = "Desktop Web";
  const DRAFTS_ENDPOINT = "/gateway/drafts";
  const ATTACHMENTS_ENDPOINT = "/api/v1/attachments";
  const DEBOUNCE_MS = 800;
  const KEEPALIVE_MAX_BYTES = 56000;
  const MAX_RICH_TEXT_BYTES = 480000;
  const MAX_ATTACHMENTS_PER_MSG = 24;
  const CONFLICT_MERGE_DIVIDER = "\n\n---\n\n";
  const MAX_WS_SCAN_BYTES = 65536;

  const T = IS_EN ? {
    inboxBtn: "Cross-Device Drafts",
    inboxTitle: "Cross-Device Drafts",
    inboxEmpty: "No cross-device drafts",
    inboxCount: (n) => `${n}`,
    refresh: "Refresh",
    close: "Close",
    resumeBtn: "Load into Composer",
    openConvBtn: "Open Chat",
    deleteBtn: "Delete",
    unlinkSession: "Unlink remote draft",
    resumedPrefix: "Linked Draft",
    scopeSession: "Multi-Draft",
    scopeNew: "New Chat",
    scopeConv: "Conversation",
    attachmentsOnly: "(Attachments only)",
    attachmentsCount: (n) => `${n} attachment${n > 1 ? "s" : ""}`,
    syncedHint: "Synced across devices · Auto-attached on send",
    removeAttTip: "Remove attachment",
    previewAttTip: "Preview full image",
    conflictTitle: (dev) => `Draft updated from ${dev || "another device"}`,
    conflictCleared: (dev) => `Draft cleared on ${dev || "another device"}`,
    useRemoteBtn: "Use Remote",
    keepLocalBtn: "Keep Local & Overwrite",
    mergeBothBtn: "Merge Both",
    justNow: "just now",
    minsAgo: (m) => `${m}m ago`,
    hoursAgo: (h) => `${h}h ago`,
    daysAgo: (d) => `${d}d ago`,
    otherDevice: "another device",
    sentCleared: "Draft sent on another device",
    uploadingAtt: "Syncing attachment...",
    uploadErrPrefix: "Attachment upload failed",
    uploadErrTooLarge: "File exceeds gateway size limit",
    uploadErrStorageFull: "Gateway attachment storage is full",
    uploadErrGeneric: (code) => `Upload failed (${code})`,
  } : IS_TR ? {
    inboxBtn: "Cihazlar Arası Taslaklar",
    inboxTitle: "Cihazlar Arası Taslaklar",
    inboxEmpty: "Eşitlenmiş taslak yok",
    inboxCount: (n) => `${n}`,
    refresh: "Yenile",
    close: "Kapat",
    resumeBtn: "Giriş Kutusuna Yükle",
    openConvBtn: "Sohbeti Aç",
    deleteBtn: "Sil",
    unlinkSession: "Uzak taslak bağlantısını kaldır",
    resumedPrefix: "Bağlı Taslak",
    scopeSession: "Çoklu Taslak",
    scopeNew: "Yeni Sohbet",
    scopeConv: "Sohbet",
    attachmentsOnly: "(Yalnızca ekler)",
    attachmentsCount: (n) => `${n} ek`,
    syncedHint: "Cihazlar arasında eşitlendi · Gönderirken otomatik eklenir",
    removeAttTip: "Eki kaldır",
    previewAttTip: "Tam görseli önizle",
    conflictTitle: (dev) => `${dev || "başka bir cihaz"} üzerinden taslak güncellendi`,
    conflictCleared: (dev) => `Taslak ${dev || "başka bir cihaz"} üzerinde temizlendi`,
    useRemoteBtn: "Uzak Sürümü Kullan",
    keepLocalBtn: "Yereli Koru ve Üzerine Yaz",
    mergeBothBtn: "İkisini Birleştir",
    justNow: "az önce",
    minsAgo: (m) => `${m}dk önce`,
    hoursAgo: (h) => `${h}sa önce`,
    daysAgo: (d) => `${d}g önce`,
    otherDevice: "başka bir cihaz",
    sentCleared: "Taslak başka bir cihazdan gönderildi",
    uploadingAtt: "Ek eşitleniyor...",
    uploadErrPrefix: "Ek yüklenemedi",
    uploadErrTooLarge: "Dosya ağ geçidi boyut sınırını aşıyor",
    uploadErrStorageFull: "Ağ geçidi ek depolama alanı dolu",
    uploadErrGeneric: (code) => `Yükleme başarısız (${code})`,
  } : IS_VI ? {
    inboxBtn: "Bản nháp đa thiết bị",
    inboxTitle: "Bản nháp đa thiết bị",
    inboxEmpty: "Không có bản nháp đa thiết bị",
    inboxCount: (n) => `${n}`,
    refresh: "Làm mới",
    close: "Đóng",
    resumeBtn: "Nạp vào ô nhập",
    openConvBtn: "Mở cuộc trò chuyện",
    deleteBtn: "Xóa",
    unlinkSession: "Hủy liên kết bản nháp từ xa",
    resumedPrefix: "Bản nháp liên kết",
    scopeSession: "Đa bản nháp",
    scopeNew: "Cuộc trò chuyện mới",
    scopeConv: "Cuộc trò chuyện",
    attachmentsOnly: "(Chỉ có tệp đính kèm)",
    attachmentsCount: (n) => `${n} tệp đính kèm`,
    syncedHint: "Đã đồng bộ giữa các thiết bị · Tự động đính kèm khi gửi",
    removeAttTip: "Xóa tệp đính kèm",
    previewAttTip: "Xem trước ảnh đầy đủ",
    conflictTitle: (dev) => `Bản nháp được cập nhật từ ${dev || "thiết bị khác"}`,
    conflictCleared: (dev) => `Bản nháp đã bị xóa trên ${dev || "thiết bị khác"}`,
    useRemoteBtn: "Dùng bản từ xa",
    keepLocalBtn: "Giữ bản cục bộ & ghi đè",
    mergeBothBtn: "Gộp cả hai",
    justNow: "vừa xong",
    minsAgo: (m) => `${m} phút trước`,
    hoursAgo: (h) => `${h} giờ trước`,
    daysAgo: (d) => `${d} ngày trước`,
    otherDevice: "thiết bị khác",
    sentCleared: "Bản nháp đã được gửi từ thiết bị khác",
    uploadingAtt: "Đang đồng bộ tệp đính kèm...",
    uploadErrPrefix: "Tải lên tệp đính kèm thất bại",
    uploadErrTooLarge: "Tệp vượt quá giới hạn kích thước của gateway",
    uploadErrStorageFull: "Bộ nhớ tệp đính kèm của gateway đã đầy",
    uploadErrGeneric: (code) => `Tải lên thất bại (${code})`,
  } : IS_KO ? {
    inboxBtn: "기기 간 임시 저장",
    inboxTitle: "기기 간 임시 저장",
    inboxEmpty: "동기화된 임시 저장 없음",
    inboxCount: (n) => `${n}`,
    refresh: "새로고침",
    close: "닫기",
    resumeBtn: "입력창으로 불러오기",
    openConvBtn: "대화 열기",
    deleteBtn: "삭제",
    unlinkSession: "원격 임시 저장 연결 해제",
    resumedPrefix: "연결된 임시 저장",
    scopeSession: "멀티 임시 저장",
    scopeNew: "새 대화",
    scopeConv: "대화",
    attachmentsOnly: "(첨부 파일만)",
    attachmentsCount: (n) => `첨부 ${n}개`,
    syncedHint: "기기 간 동기화됨 · 전송 시 자동 첨부",
    removeAttTip: "첨부 파일 제거",
    previewAttTip: "원본 이미지 미리보기",
    conflictTitle: (dev) => `${dev || "다른 기기"}에서 임시 저장이 업데이트됨`,
    conflictCleared: (dev) => `${dev || "다른 기기"}에서 임시 저장이 삭제됨`,
    useRemoteBtn: "원격 버전 사용",
    keepLocalBtn: "로컬 유지 및 덮어쓰기",
    mergeBothBtn: "둘 다 병합",
    justNow: "방금",
    minsAgo: (m) => `${m}분 전`,
    hoursAgo: (h) => `${h}시간 전`,
    daysAgo: (d) => `${d}일 전`,
    otherDevice: "다른 기기",
    sentCleared: "다른 기기에서 임시 저장이 전송됨",
    uploadingAtt: "첨부 파일 동기화 중...",
    uploadErrPrefix: "첨부 파일 업로드 실패",
    uploadErrTooLarge: "파일이 게이트웨이 크기 제한을 초과했습니다",
    uploadErrStorageFull: "게이트웨이 첨부 파일 저장 공간이 가득 찼습니다",
    uploadErrGeneric: (code) => `업로드 실패 (${code})`,
  } : IS_PT_BR ? {
    inboxBtn: "Rascunhos entre dispositivos",
    inboxTitle: "Rascunhos entre dispositivos",
    inboxEmpty: "Nenhum rascunho sincronizado",
    inboxCount: (n) => `${n}`,
    refresh: "Atualizar",
    close: "Fechar",
    resumeBtn: "Carregar no campo",
    openConvBtn: "Abrir conversa",
    deleteBtn: "Excluir",
    unlinkSession: "Desvincular rascunho remoto",
    resumedPrefix: "Rascunho vinculado",
    scopeSession: "Multirrascunho",
    scopeNew: "Nova conversa",
    scopeConv: "Conversa",
    attachmentsOnly: "(Somente anexos)",
    attachmentsCount: (n) => `${n} anexo${n > 1 ? "s" : ""}`,
    syncedHint: "Sincronizado entre dispositivos · Anexado automaticamente ao enviar",
    removeAttTip: "Remover anexo",
    previewAttTip: "Visualizar imagem completa",
    conflictTitle: (dev) => `Rascunho atualizado em ${dev || "outro dispositivo"}`,
    conflictCleared: (dev) => `Rascunho limpo em ${dev || "outro dispositivo"}`,
    useRemoteBtn: "Usar versão remota",
    keepLocalBtn: "Manter local e sobrescrever",
    mergeBothBtn: "Mesclar ambos",
    justNow: "agora",
    minsAgo: (m) => `há ${m} min`,
    hoursAgo: (h) => `há ${h}h`,
    daysAgo: (d) => `há ${d}d`,
    otherDevice: "outro dispositivo",
    sentCleared: "Rascunho enviado em outro dispositivo",
    uploadingAtt: "Sincronizando anexo...",
    uploadErrPrefix: "Falha ao enviar anexo",
    uploadErrTooLarge: "O arquivo excede o limite de tamanho do gateway",
    uploadErrStorageFull: "O armazenamento de anexos do gateway está cheio",
    uploadErrGeneric: (code) => `Falha no envio (${code})`,
  } : IS_RU ? {
    inboxBtn: "Черновики с устройств",
    inboxTitle: "Черновики с устройств",
    inboxEmpty: "Нет синхронизированных черновиков",
    inboxCount: (n) => `${n}`,
    refresh: "Обновить",
    close: "Закрыть",
    resumeBtn: "Вставить в поле ввода",
    openConvBtn: "Открыть диалог",
    deleteBtn: "Удалить",
    unlinkSession: "Отвязать удалённый черновик",
    resumedPrefix: "Связанный черновик",
    scopeSession: "Мультичерновик",
    scopeNew: "Новый чат",
    scopeConv: "Диалог",
    attachmentsOnly: "(Только вложения)",
    attachmentsCount: (n) => `Вложений: ${n}`,
    syncedHint: "Синхронизировано между устройствами · Прикрепится при отправке",
    removeAttTip: "Удалить вложение",
    previewAttTip: "Открыть изображение целиком",
    conflictTitle: (dev) => `Черновик обновлён на ${dev || "другом устройстве"}`,
    conflictCleared: (dev) => `Черновик очищен на ${dev || "другом устройстве"}`,
    useRemoteBtn: "Взять удалённый",
    keepLocalBtn: "Оставить локальный",
    mergeBothBtn: "Объединить оба",
    justNow: "только что",
    minsAgo: (m) => `${m} мин назад`,
    hoursAgo: (h) => `${h} ч назад`,
    daysAgo: (d) => `${d} дн. назад`,
    otherDevice: "другом устройстве",
    sentCleared: "Черновик отправлен с другого устройства",
    uploadingAtt: "Синхронизация вложения...",
    uploadErrPrefix: "Не удалось загрузить вложение",
    uploadErrTooLarge: "Файл превышает лимит размера шлюза",
    uploadErrStorageFull: "Хранилище вложений шлюза заполнено",
    uploadErrGeneric: (code) => `Ошибка загрузки (${code})`,
  } : IS_ES ? {
    inboxBtn: "Borradores entre dispositivos",
    inboxTitle: "Borradores entre dispositivos",
    inboxEmpty: "No hay borradores sincronizados",
    inboxCount: (n) => `${n}`,
    refresh: "Actualizar",
    close: "Cerrar",
    resumeBtn: "Cargar en el campo",
    openConvBtn: "Abrir conversación",
    deleteBtn: "Eliminar",
    unlinkSession: "Desvincular borrador remoto",
    resumedPrefix: "Borrador vinculado",
    scopeSession: "Multiborrador",
    scopeNew: "Nueva conversación",
    scopeConv: "Conversación",
    attachmentsOnly: "(Solo adjuntos)",
    attachmentsCount: (n) => `${n} adjunto${n > 1 ? "s" : ""}`,
    syncedHint: "Sincronizado entre dispositivos · Se adjunta automáticamente al enviar",
    removeAttTip: "Quitar adjunto",
    previewAttTip: "Ver imagen completa",
    conflictTitle: (dev) => `Borrador actualizado desde ${dev || "otro dispositivo"}`,
    conflictCleared: (dev) => `Borrador borrado en ${dev || "otro dispositivo"}`,
    useRemoteBtn: "Usar versión remota",
    keepLocalBtn: "Mantener local y sobrescribir",
    mergeBothBtn: "Combinar ambos",
    justNow: "ahora mismo",
    minsAgo: (m) => `hace ${m} min`,
    hoursAgo: (h) => `hace ${h} h`,
    daysAgo: (d) => `hace ${d} d`,
    otherDevice: "otro dispositivo",
    sentCleared: "Borrador enviado desde otro dispositivo",
    uploadingAtt: "Sincronizando adjunto...",
    uploadErrPrefix: "Error al subir adjunto",
    uploadErrTooLarge: "El archivo supera el límite de tamaño del gateway",
    uploadErrStorageFull: "El almacenamiento de adjuntos del gateway está lleno",
    uploadErrGeneric: (code) => `Error al subir (${code})`,
  } : IS_DE ? {
    inboxBtn: "Geräteübergreifende Entwürfe",
    inboxTitle: "Geräteübergreifende Entwürfe",
    inboxEmpty: "Keine synchronisierten Entwürfe",
    inboxCount: (n) => `${n}`,
    refresh: "Aktualisieren",
    close: "Schließen",
    resumeBtn: "In Eingabefeld laden",
    openConvBtn: "Chat öffnen",
    deleteBtn: "Löschen",
    unlinkSession: "Remote-Entwurf trennen",
    resumedPrefix: "Verknüpfter Entwurf",
    scopeSession: "Multi-Entwurf",
    scopeNew: "Neuer Chat",
    scopeConv: "Chat",
    attachmentsOnly: "(Nur Anhänge)",
    attachmentsCount: (n) => `${n} ${n === 1 ? "Anhang" : "Anhänge"}`,
    syncedHint: "Geräteübergreifend synchronisiert · Wird beim Senden angehängt",
    removeAttTip: "Anhang entfernen",
    previewAttTip: "Vollbildvorschau",
    conflictTitle: (dev) => `Entwurf auf ${dev || "einem anderen Gerät"} aktualisiert`,
    conflictCleared: (dev) => `Entwurf auf ${dev || "einem anderen Gerät"} geleert`,
    useRemoteBtn: "Remote-Version nutzen",
    keepLocalBtn: "Lokal behalten & überschreiben",
    mergeBothBtn: "Beide zusammenführen",
    justNow: "gerade eben",
    minsAgo: (m) => `vor ${m} Min.`,
    hoursAgo: (h) => `vor ${h} Std.`,
    daysAgo: (d) => `vor ${d} T.`,
    otherDevice: "einem anderen Gerät",
    sentCleared: "Entwurf von einem anderen Gerät gesendet",
    uploadingAtt: "Anhang wird synchronisiert...",
    uploadErrPrefix: "Anhang-Upload fehlgeschlagen",
    uploadErrTooLarge: "Datei überschreitet das Gateway-Größenlimit",
    uploadErrStorageFull: "Gateway-Anhangspeicher ist voll",
    uploadErrGeneric: (code) => `Upload fehlgeschlagen (${code})`,
  } : IS_FR ? {
    inboxBtn: "Brouillons multi-appareils",
    inboxTitle: "Brouillons multi-appareils",
    inboxEmpty: "Aucun brouillon synchronisé",
    inboxCount: (n) => `${n}`,
    refresh: "Actualiser",
    close: "Fermer",
    resumeBtn: "Charger dans l'éditeur",
    openConvBtn: "Ouvrir la conversation",
    deleteBtn: "Supprimer",
    unlinkSession: "Dissocier le brouillon distant",
    resumedPrefix: "Brouillon lié",
    scopeSession: "Multi-brouillon",
    scopeNew: "Nouveau chat",
    scopeConv: "Conversation",
    attachmentsOnly: "(Pièces jointes uniquement)",
    attachmentsCount: (n) => `${n} pièce${n > 1 ? "s" : ""} jointe${n > 1 ? "s" : ""}`,
    syncedHint: "Synchronisé entre vos appareils · Joint automatiquement à l'envoi",
    removeAttTip: "Retirer la pièce jointe",
    previewAttTip: "Afficher l'image complète",
    conflictTitle: (dev) => `Brouillon mis à jour depuis ${dev || "un autre appareil"}`,
    conflictCleared: (dev) => `Brouillon effacé sur ${dev || "un autre appareil"}`,
    useRemoteBtn: "Utiliser la version distante",
    keepLocalBtn: "Garder le local et écraser",
    mergeBothBtn: "Fusionner les deux",
    justNow: "à l'instant",
    minsAgo: (m) => `il y a ${m} min`,
    hoursAgo: (h) => `il y a ${h} h`,
    daysAgo: (d) => `il y a ${d} j`,
    otherDevice: "un autre appareil",
    sentCleared: "Brouillon envoyé depuis un autre appareil",
    uploadingAtt: "Synchronisation de la pièce jointe...",
    uploadErrPrefix: "Échec de l'envoi de la pièce jointe",
    uploadErrTooLarge: "Le fichier dépasse la limite de taille de la passerelle",
    uploadErrStorageFull: "Le stockage de pièces jointes de la passerelle est plein",
    uploadErrGeneric: (code) => `Échec de l'envoi (${code})`,
  } : IS_ID ? {
    inboxBtn: "Draf Lintas Perangkat",
    inboxTitle: "Draf Lintas Perangkat",
    inboxEmpty: "Belum ada draf tersinkron",
    inboxCount: (n) => `${n}`,
    refresh: "Muat ulang",
    close: "Tutup",
    resumeBtn: "Muat ke Kotak Input",
    openConvBtn: "Buka Chat",
    deleteBtn: "Hapus",
    unlinkSession: "Putuskan draf jarak jauh",
    resumedPrefix: "Draf Terhubung",
    scopeSession: "Multi-Draf",
    scopeNew: "Chat Baru",
    scopeConv: "Percakapan",
    attachmentsOnly: "(Hanya lampiran)",
    attachmentsCount: (n) => `${n} lampiran`,
    syncedHint: "Tersinkron lintas perangkat · Otomatis dilampirkan saat kirim",
    removeAttTip: "Hapus lampiran",
    previewAttTip: "Lihat gambar penuh",
    conflictTitle: (dev) => `Draf diperbarui dari ${dev || "perangkat lain"}`,
    conflictCleared: (dev) => `Draf dihapus di ${dev || "perangkat lain"}`,
    useRemoteBtn: "Pakai Versi Jarak Jauh",
    keepLocalBtn: "Pertahankan Lokal & Timpa",
    mergeBothBtn: "Gabungkan Keduanya",
    justNow: "baru saja",
    minsAgo: (m) => `${m} mnt lalu`,
    hoursAgo: (h) => `${h} jam lalu`,
    daysAgo: (d) => `${d} hari lalu`,
    otherDevice: "perangkat lain",
    sentCleared: "Draf telah dikirim dari perangkat lain",
    uploadingAtt: "Menyinkronkan lampiran...",
    uploadErrPrefix: "Gagal mengunggah lampiran",
    uploadErrTooLarge: "File melebihi batas ukuran Gateway",
    uploadErrStorageFull: "Penyimpanan lampiran Gateway penuh",
    uploadErrGeneric: (code) => `Gagal mengunggah (${code})`,
  } : IS_TH ? {
    inboxBtn: "ฉบับร่างข้ามอุปกรณ์",
    inboxTitle: "ฉบับร่างข้ามอุปกรณ์",
    inboxEmpty: "ไม่มีฉบับร่างที่ซิงค์ไว้",
    inboxCount: (n) => `${n}`,
    refresh: "รีเฟรช",
    close: "ปิด",
    resumeBtn: "โหลดลงช่องพิมพ์",
    openConvBtn: "เปิดแชท",
    deleteBtn: "ลบ",
    unlinkSession: "ยกเลิกการเชื่อมฉบับร่างระยะไกล",
    resumedPrefix: "ฉบับร่างที่เชื่อมไว้",
    scopeSession: "หลายฉบับร่าง",
    scopeNew: "แชทใหม่",
    scopeConv: "การสนทนา",
    attachmentsOnly: "(มีเฉพาะไฟล์แนบ)",
    attachmentsCount: (n) => `${n} ไฟล์แนบ`,
    syncedHint: "ซิงค์ข้ามอุปกรณ์แล้ว · แนบให้อัตโนมัติเมื่อส่ง",
    removeAttTip: "ลบไฟล์แนบ",
    previewAttTip: "ดูภาพเต็ม",
    conflictTitle: (dev) => `อัปเดตฉบับร่างจาก ${dev || "อุปกรณ์อื่น"}`,
    conflictCleared: (dev) => `ล้างฉบับร่างแล้วบน ${dev || "อุปกรณ์อื่น"}`,
    useRemoteBtn: "ใช้เวอร์ชันระยะไกล",
    keepLocalBtn: "เก็บฉบับเครื่องนี้และเขียนทับ",
    mergeBothBtn: "รวมทั้งสองฉบับ",
    justNow: "เมื่อสักครู่",
    minsAgo: (m) => `${m} นาทีที่แล้ว`,
    hoursAgo: (h) => `${h} ชม. ที่แล้ว`,
    daysAgo: (d) => `${d} วันที่แล้ว`,
    otherDevice: "อุปกรณ์อื่น",
    sentCleared: "ส่งฉบับร่างจากอุปกรณ์อื่นแล้ว",
    uploadingAtt: "กำลังซิงค์ไฟล์แนบ...",
    uploadErrPrefix: "อัปโหลดไฟล์แนบไม่สำเร็จ",
    uploadErrTooLarge: "ไฟล์มีขนาดเกินขีดจำกัดของ Gateway",
    uploadErrStorageFull: "พื้นที่เก็บไฟล์แนบของ Gateway เต็มแล้ว",
    uploadErrGeneric: (code) => `อัปโหลดไม่สำเร็จ (${code})`,
  } : IS_IT ? {
    inboxBtn: "Bozze tra dispositivi",
    inboxTitle: "Bozze tra dispositivi",
    inboxEmpty: "Nessuna bozza sincronizzata",
    inboxCount: (n) => `${n}`,
    refresh: "Aggiorna",
    close: "Chiudi",
    resumeBtn: "Carica nel campo",
    openConvBtn: "Apri chat",
    deleteBtn: "Elimina",
    unlinkSession: "Scollega bozza remota",
    resumedPrefix: "Bozza collegata",
    scopeSession: "Multi-bozza",
    scopeNew: "Nuova chat",
    scopeConv: "Conversazione",
    attachmentsOnly: "(Solo allegati)",
    attachmentsCount: (n) => `${n} allegat${n === 1 ? "o" : "i"}`,
    syncedHint: "Sincronizzato tra dispositivi · Allegato automaticamente all'invio",
    removeAttTip: "Rimuovi allegato",
    previewAttTip: "Anteprima immagine intera",
    conflictTitle: (dev) => `Bozza aggiornata da ${dev || "un altro dispositivo"}`,
    conflictCleared: (dev) => `Bozza svuotata su ${dev || "un altro dispositivo"}`,
    useRemoteBtn: "Usa versione remota",
    keepLocalBtn: "Mantieni locale e sovrascrivi",
    mergeBothBtn: "Unisci entrambe",
    justNow: "proprio ora",
    minsAgo: (m) => `${m} min fa`,
    hoursAgo: (h) => `${h} h fa`,
    daysAgo: (d) => `${d} g fa`,
    otherDevice: "un altro dispositivo",
    sentCleared: "Bozza inviata da un altro dispositivo",
    uploadingAtt: "Sincronizzazione allegato...",
    uploadErrPrefix: "Caricamento allegato non riuscito",
    uploadErrTooLarge: "Il file supera il limite di dimensione del gateway",
    uploadErrStorageFull: "Spazio allegati del gateway esaurito",
    uploadErrGeneric: (code) => `Caricamento non riuscito (${code})`,
  } : IS_PL ? {
    inboxBtn: "Szkice między urządzeniami",
    inboxTitle: "Szkice między urządzeniami",
    inboxEmpty: "Brak zsynchronizowanych szkiców",
    inboxCount: (n) => `${n}`,
    refresh: "Odśwież",
    close: "Zamknij",
    resumeBtn: "Wczytaj do pola",
    openConvBtn: "Otwórz czat",
    deleteBtn: "Usuń",
    unlinkSession: "Odłącz zdalny szkic",
    resumedPrefix: "Połączony szkic",
    scopeSession: "Wieloszkic",
    scopeNew: "Nowy czat",
    scopeConv: "Rozmowa",
    attachmentsOnly: "(Tylko załączniki)",
    attachmentsCount: (n) => `${n} ${plPlural(n, "załącznik", "załączniki", "załączników")}`,
    syncedHint: "Zsynchronizowano między urządzeniami · Dołączane automatycznie przy wysłaniu",
    removeAttTip: "Usuń załącznik",
    previewAttTip: "Podgląd pełnego obrazu",
    conflictTitle: (dev) => `Zaktualizowano szkic z: ${dev || "innego urządzenia"}`,
    conflictCleared: (dev) => `Wyczyszczono szkic na: ${dev || "innym urządzeniu"}`,
    useRemoteBtn: "Użyj zdalnej wersji",
    keepLocalBtn: "Zachowaj lokalną i nadpisz",
    mergeBothBtn: "Połącz obie",
    justNow: "przed chwilą",
    minsAgo: (m) => `${m} min temu`,
    hoursAgo: (h) => `${h} godz. temu`,
    daysAgo: (d) => `${d} ${plPlural(d, "dzień", "dni", "dni")} temu`,
    otherDevice: "innym urządzeniu",
    sentCleared: "Szkic został wysłany z innego urządzenia",
    uploadingAtt: "Synchronizowanie załącznika...",
    uploadErrPrefix: "Nie udało się przesłać załącznika",
    uploadErrTooLarge: "Plik przekracza limit rozmiaru gatewaya",
    uploadErrStorageFull: "Pamięć załączników gatewaya jest pełna",
    uploadErrGeneric: (code) => `Przesyłanie nie powiodło się (${code})`,
  } : IS_AR ? {
    inboxBtn: "المسودات عبر الأجهزة",
    inboxTitle: "المسودات عبر الأجهزة",
    inboxEmpty: "لا توجد مسودات متزامنة",
    inboxCount: (n) => `${n}`,
    refresh: "تحديث",
    close: "إغلاق",
    resumeBtn: "تحميل إلى الحقل",
    openConvBtn: "فتح الدردشة",
    deleteBtn: "حذف",
    unlinkSession: "فصل المسودة البعيدة",
    resumedPrefix: "مسودة مرتبطة",
    scopeSession: "مسودات متعددة",
    scopeNew: "محادثة جديدة",
    scopeConv: "محادثة",
    attachmentsOnly: "(مرفقات فقط)",
    attachmentsCount: (n) => arPlural(n, "0 مرفق", "مرفق واحد", "مرفقان", `${n} مرفقات`, `${n} مرفقاً`, `${n} مرفق`),
    syncedHint: "متزامن عبر الأجهزة · يُرفق تلقائياً عند الإرسال",
    removeAttTip: "إزالة المرفق",
    previewAttTip: "معاينة الصورة كاملة",
    conflictTitle: (dev) => `تم تحديث المسودة من ${dev || "جهاز آخر"}`,
    conflictCleared: (dev) => `تم مسح المسودة على ${dev || "جهاز آخر"}`,
    useRemoteBtn: "استخدام النسخة البعيدة",
    keepLocalBtn: "الإبقاء على المحلية والكتابة فوقها",
    mergeBothBtn: "دمج الاثنتين",
    justNow: "الآن",
    minsAgo: (m) => `منذ ${arPlural(m, "0 دقيقة", "دقيقة", "دقيقتين", `${m} دقائق`, `${m} دقيقة`, `${m} دقيقة`)}`,
    hoursAgo: (h) => `منذ ${arPlural(h, "0 ساعة", "ساعة", "ساعتين", `${h} ساعات`, `${h} ساعة`, `${h} ساعة`)}`,
    daysAgo: (d) => `منذ ${arPlural(d, "0 يوم", "يوم", "يومين", `${d} أيام`, `${d} يوماً`, `${d} يوم`)}`,
    otherDevice: "جهاز آخر",
    sentCleared: "تم إرسال المسودة من جهاز آخر",
    uploadingAtt: "جارٍ مزامنة المرفق...",
    uploadErrPrefix: "فشل رفع المرفق",
    uploadErrTooLarge: "يتجاوز الملف حد حجم البوابة",
    uploadErrStorageFull: "مساحة مرفقات البوابة ممتلئة",
    uploadErrGeneric: (code) => `فشل الرفع (${code})`,
  } : IS_UK ? {
    inboxBtn: "Чернетки між пристроями",
    inboxTitle: "Чернетки між пристроями",
    inboxEmpty: "Немає синхронізованих чернеток",
    inboxCount: (n) => `${n}`,
    refresh: "Оновити",
    close: "Закрити",
    resumeBtn: "Завантажити в поле вводу",
    openConvBtn: "Відкрити чат",
    deleteBtn: "Видалити",
    unlinkSession: "Відв'язати віддалену чернетку",
    resumedPrefix: "Пов'язана чернетка",
    scopeSession: "Мультичернетка",
    scopeNew: "Новий чат",
    scopeConv: "Розмова",
    attachmentsOnly: "(Лише вкладення)",
    attachmentsCount: (n) => `${n} ${ukPlural(n, "вкладення", "вкладення", "вкладень")}`,
    syncedHint: "Синхронізовано між пристроями · Додається автоматично під час надсилання",
    removeAttTip: "Вилучити вкладення",
    previewAttTip: "Переглянути повне зображення",
    conflictTitle: (dev) => `Чернетку оновлено з: ${dev || "іншого пристрою"}`,
    conflictCleared: (dev) => `Чернетку очищено на: ${dev || "іншому пристрої"}`,
    useRemoteBtn: "Використати віддалену",
    keepLocalBtn: "Залишити локальну й перезаписати",
    mergeBothBtn: "Об'єднати обидві",
    justNow: "щойно",
    minsAgo: (m) => `${m} хв тому`,
    hoursAgo: (h) => `${h} год тому`,
    daysAgo: (d) => `${d} ${ukPlural(d, "день", "дні", "днів")} тому`,
    otherDevice: "іншого пристрою",
    sentCleared: "Чернетку надіслано з іншого пристрою",
    uploadingAtt: "Синхронізація вкладення...",
    uploadErrPrefix: "Не вдалося завантажити вкладення",
    uploadErrTooLarge: "Файл перевищує ліміт розміру шлюзу",
    uploadErrStorageFull: "Сховище вкладень шлюзу заповнено",
    uploadErrGeneric: (code) => `Помилка завантаження (${code})`,
  } : IS_HE ? {
    inboxBtn: "טיוטות בין מכשירים",
    inboxTitle: "טיוטות בין מכשירים",
    inboxEmpty: "אין טיוטות מסונכרנות",
    inboxCount: (n) => `${n}`,
    refresh: "רענן",
    close: "סגור",
    resumeBtn: "טען לשדה הקלט",
    openConvBtn: "פתח שיחה",
    deleteBtn: "מחק",
    unlinkSession: "נתק טיוטה מרוחקת",
    resumedPrefix: "טיוטה מקושרת",
    scopeSession: "ריבוי טיוטות",
    scopeNew: "שיחה חדשה",
    scopeConv: "שיחה",
    attachmentsOnly: "(קבצים מצורפים בלבד)",
    attachmentsCount: (n) => hePlural(n, "קובץ מצורף אחד", "2 קבצים מצורפים", `${n} קבצים מצורפים`),
    syncedHint: "מסונכרן בין מכשירים · מצורף אוטומטית בשליחה",
    removeAttTip: "הסר קובץ מצורף",
    previewAttTip: "תצוגה מלאה של התמונה",
    conflictTitle: (dev) => `הטיוטה עודכנה מ-${dev || "מכשיר אחר"}`,
    conflictCleared: (dev) => `הטיוטה נוקתה ב-${dev || "מכשיר אחר"}`,
    useRemoteBtn: "השתמש בגרסה המרוחקת",
    keepLocalBtn: "שמור מקומית ודרוס",
    mergeBothBtn: "מזג את שתיהן",
    justNow: "עכשיו",
    minsAgo: (m) => `לפני ${hePlural(m, "דקה", "2 דקות", `${m} דקות`)}`,
    hoursAgo: (h) => `לפני ${hePlural(h, "שעה", "שעתיים", `${h} שעות`)}`,
    daysAgo: (d) => `לפני ${hePlural(d, "יום", "יומיים", `${d} ימים`)}`,
    otherDevice: "מכשיר אחר",
    sentCleared: "הטיוטה נשלחה ממכשיר אחר",
    uploadingAtt: "מסנכרן קובץ מצורף...",
    uploadErrPrefix: "העלאת הקובץ המצורף נכשלה",
    uploadErrTooLarge: "הקובץ חורג ממגבלת הגודל של השער",
    uploadErrStorageFull: "אחסון הקבצים המצורפים בשער מלא",
    uploadErrGeneric: (code) => `ההעלאה נכשלה (${code})`,
  } : IS_MS ? {
    inboxBtn: "Draf Merentas Peranti",
    inboxTitle: "Draf Merentas Peranti",
    inboxEmpty: "Tiada draf merentas peranti",
    inboxCount: (n) => `${n}`,
    refresh: "Muat semula",
    close: "Tutup",
    resumeBtn: "Muatkan ke Kotak Input",
    openConvBtn: "Buka Sembang",
    deleteBtn: "Padam",
    unlinkSession: "Nyahpaut draf jauh",
    resumedPrefix: "Draf Dipautkan",
    scopeSession: "Berbilang Draf",
    scopeNew: "Sembang Baharu",
    scopeConv: "Perbualan",
    attachmentsOnly: "(Lampiran sahaja)",
    attachmentsCount: (n) => `${n} lampiran`,
    syncedHint: "Disegerakkan merentas peranti · Dilampirkan secara automatik semasa dihantar",
    removeAttTip: "Buang lampiran",
    previewAttTip: "Pratonton imej penuh",
    conflictTitle: (dev) => `Draf dikemas kini daripada ${dev || "peranti lain"}`,
    conflictCleared: (dev) => `Draf dikosongkan pada ${dev || "peranti lain"}`,
    useRemoteBtn: "Gunakan Versi Jauh",
    keepLocalBtn: "Kekalkan Setempat & Tulis Ganti",
    mergeBothBtn: "Gabungkan Kedua-duanya",
    justNow: "baru sahaja",
    minsAgo: (m) => `${m} min lalu`,
    hoursAgo: (h) => `${h} jam lalu`,
    daysAgo: (d) => `${d} hari lalu`,
    otherDevice: "peranti lain",
    sentCleared: "Draf telah dihantar daripada peranti lain",
    uploadingAtt: "Menyegerakkan lampiran...",
    uploadErrPrefix: "Muat naik lampiran gagal",
    uploadErrTooLarge: "Fail melebihi had saiz gerbang",
    uploadErrStorageFull: "Storan lampiran gerbang penuh",
    uploadErrGeneric: (code) => `Muat naik gagal (${code})`,
  } : IS_JA ? {
    inboxBtn: "クロスデバイス下書き",
    inboxTitle: "クロスデバイス下書き",
    inboxEmpty: "同期された下書きはありません",
    inboxCount: (n) => `${n}`,
    refresh: "更新",
    close: "閉じる",
    resumeBtn: "入力欄に読み込む",
    openConvBtn: "会話を開く",
    deleteBtn: "削除",
    unlinkSession: "下書きの連携を解除",
    resumedPrefix: "連携中の下書き",
    scopeSession: "下書きセッション",
    scopeNew: "新規チャット",
    scopeConv: "会話下書き",
    attachmentsOnly: "（添付ファイルのみ）",
    attachmentsCount: (n) => `添付 ${n} 件`,
    syncedHint: "クロスデバイス同期済み・送信時に自動添付",
    removeAttTip: "添付を削除",
    previewAttTip: "画像を拡大表示",
    conflictTitle: (dev) => `${dev || "別の端末"} からの下書き更新を検出`,
    conflictCleared: (dev) => `${dev || "別の端末"} で下書きがクリアされました`,
    useRemoteBtn: "リモート版を使用",
    keepLocalBtn: "現在を保持して上書き",
    mergeBothBtn: "両方をマージ",
    justNow: "たった今",
    minsAgo: (m) => `${m}分前`,
    hoursAgo: (h) => `${h}時間前`,
    daysAgo: (d) => `${d}日前`,
    otherDevice: "別の端末",
    sentCleared: "別の端末で送信されました",
    uploadingAtt: "添付ファイルを同期中...",
    uploadErrPrefix: "添付ファイルのアップロードに失敗しました",
    uploadErrTooLarge: "ファイルサイズが上限を超えています",
    uploadErrStorageFull: "ゲートウェイの添付ストレージ容量が上限です",
    uploadErrGeneric: (code) => `アップロード失敗 (${code})`,
  } : IS_ZH_HANT ? {
    inboxBtn: "跨端草稿箱",
    inboxTitle: "跨端草稿箱",
    inboxEmpty: "暫無跨端草稿",
    inboxCount: (n) => `${n}`,
    refresh: "重新整理",
    close: "關閉",
    resumeBtn: "載入輸入框",
    openConvBtn: "前往對話",
    deleteBtn: "刪除",
    unlinkSession: "解除跨端草稿關聯",
    resumedPrefix: "已載入跨端草稿",
    scopeSession: "多草稿工作階段",
    scopeNew: "新建對話",
    scopeConv: "對話草稿",
    attachmentsOnly: "（僅含附件）",
    attachmentsCount: (n) => `${n} 個附件`,
    syncedHint: "已跨端同步 · 傳送時自動附帶",
    removeAttTip: "移除此附件",
    previewAttTip: "檢視原圖",
    conflictTitle: (dev) => `偵測到來自 ${dev || "其他裝置"} 的草稿更新`,
    conflictCleared: (dev) => `偵測到 ${dev || "其他裝置"} 已清空此草稿`,
    useRemoteBtn: "使用遠端版本",
    keepLocalBtn: "保留目前並覆蓋",
    mergeBothBtn: "合併兩版",
    justNow: "剛剛",
    minsAgo: (m) => `${m}分鐘前`,
    hoursAgo: (h) => `${h}小時前`,
    daysAgo: (d) => `${d}天前`,
    otherDevice: "其他裝置",
    sentCleared: "已在其他裝置傳送",
    uploadingAtt: "正在同步附件...",
    uploadErrPrefix: "附件上傳失敗",
    uploadErrTooLarge: "檔案超過閘道大小上限",
    uploadErrStorageFull: "閘道附件儲存空間已滿",
    uploadErrGeneric: (code) => `上傳失敗 (${code})`,
  } : {
    inboxBtn: "跨端草稿箱",
    inboxTitle: "跨端草稿箱",
    inboxEmpty: "暂无跨端草稿",
    inboxCount: (n) => `${n}`,
    refresh: "刷新",
    close: "关闭",
    resumeBtn: "载入输入框",
    openConvBtn: "前往对话",
    deleteBtn: "删除",
    unlinkSession: "解除跨端草稿关联",
    resumedPrefix: "已载入跨端草稿",
    scopeSession: "多草稿会话",
    scopeNew: "新建对话",
    scopeConv: "对话草稿",
    attachmentsOnly: "（仅含附件）",
    attachmentsCount: (n) => `${n} 个附件`,
    syncedHint: "已跨端同步 · 发送时自动附带",
    removeAttTip: "移除此附件",
    previewAttTip: "查看大图",
    conflictTitle: (dev) => `检测到来自 ${dev || "其他设备"} 的草稿更新`,
    conflictCleared: (dev) => `检测到 ${dev || "其他设备"} 已清空此草稿`,
    useRemoteBtn: "使用远端版本",
    keepLocalBtn: "保留当前并覆盖",
    mergeBothBtn: "合并两版",
    justNow: "刚刚",
    minsAgo: (m) => `${m}分钟前`,
    hoursAgo: (h) => `${h}小时前`,
    daysAgo: (d) => `${d}天前`,
    otherDevice: "其他设备",
    sentCleared: "草稿已在其他设备发送",
    uploadingAtt: "正在同步附件...",
    uploadErrPrefix: "附件上传失败",
    uploadErrTooLarge: "文件超过网关大小上限",
    uploadErrStorageFull: "网关附件存储空间已满",
    uploadErrGeneric: (code) => `上传失败 (${code})`,
  };

  // Monochrome stroke SVGs matching Antigravity Desktop Web icon weight
  const ICONS = {
    inbox: `<svg width="13.5" height="13.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3H5a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7"/><path d="M18.375 2.625a1 1 0 0 1 3 3l-9.013 9.014a2 2 0 0 1-.853.505l-2.873.84a.5.5 0 0 1-.62-.62l.84-2.873a2 2 0 0 1 .506-.852z"/></svg>`,
    cloud: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19H9a7 7 0 1 1 6.71-9h1.79a4.5 4.5 0 1 1 0 9Z"/></svg>`,
    paperclip: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m21.44 11.05-9.19 9.19a6 6 0 0 1-8.49-8.49l8.57-8.57A4 4 0 1 1 18 8.84l-8.59 8.57a2 2 0 0 1-2.83-2.83l8.49-8.48"/></svg>`,
    file: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M15 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7Z"/><path d="M14 2v4a2 2 0 0 0 2 2h4"/></svg>`,
    image: `<svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><rect width="18" height="18" x="3" y="3" rx="2" ry="2"/><circle cx="9" cy="9" r="2"/><path d="m21 15-3.086-3.086a2 2 0 0 0-2.828 0L6 21"/></svg>`,
    alert: `<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m21.73 18-8-14a2 2 0 0 0-3.48 0l-8 14A2 2 0 0 0 4 21h16a2 2 0 0 0 1.73-3Z"/><path d="M12 9v4"/><path d="M12 17h.01"/></svg>`,
    close: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18"/><path d="m6 6 12 12"/></svg>`,
    trash: `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="M3 6h18"/><path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"/><path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"/></svg>`,
    refresh: `<svg width="12.5" height="12.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-9-9c2.52 0 4.93 1 6.74 2.74L21 8"/><path d="M21 3v5h-5"/></svg>`,
    arrowDownLeft: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12"/><path d="m8 11 4 4 4-4"/><path d="M4 19h16"/></svg>`,
    external: `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6"/><path d="M10 14 21 3"/><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/></svg>`,
  };

  // ---- Synchronous Pure-JS SHA-256 (works on LAN HTTP and synchronous pagehide keepalive) ----

  const SHA256_K = new Uint32Array([
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ]);
  const textEncoder = typeof TextEncoder !== "undefined" ? new TextEncoder() : null;

  function utf8Bytes(str) {
    const s = String(str == null ? "" : str);
    if (textEncoder) return textEncoder.encode(s);
    const out = [];
    for (let i = 0; i < s.length; i++) {
      let c = s.charCodeAt(i);
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 0x3f));
      else if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
        const c2 = s.charCodeAt(++i);
        const cp = ((c - 0xd800) << 10) + (c2 - 0xdc00) + 0x10000;
        out.push(0xf0 | (cp >> 18), 0x80 | ((cp >> 12) & 0x3f), 0x80 | ((cp >> 6) & 0x3f), 0x80 | (cp & 0x3f));
      } else out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 0x3f), 0x80 | (c & 0x3f));
    }
    return new Uint8Array(out);
  }

  function sha256Hex(bytes) {
    const data = bytes instanceof Uint8Array ? bytes : new Uint8Array(bytes || 0);
    const bitLenHi = Math.floor(data.length / 0x20000000);
    const bitLenLo = (data.length << 3) >>> 0;
    const paddedLen = (((data.length + 9 + 63) >> 6) << 6);
    const buf = new Uint8Array(paddedLen);
    buf.set(data);
    buf[data.length] = 0x80;
    const view = new DataView(buf.buffer);
    view.setUint32(paddedLen - 8, bitLenHi, false);
    view.setUint32(paddedLen - 4, bitLenLo, false);

    let h0 = 0x6a09e667, h1 = 0xbb67ae85, h2 = 0x3c6ef372, h3 = 0xa54ff53a;
    let h4 = 0x510e527f, h5 = 0x9b05688c, h6 = 0x1f83d9ab, h7 = 0x5be0cd19;
    const w = new Uint32Array(64);

    for (let off = 0; off < paddedLen; off += 64) {
      for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4, false);
      for (let i = 16; i < 64; i++) {
        const x = w[i - 15];
        const s0 = ((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3);
        const y = w[i - 2];
        const s1 = ((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10);
        w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
      }
      let a = h0, b = h1, c = h2, d = h3, e = h4, f = h5, g = h6, h = h7;
      for (let i = 0; i < 64; i++) {
        const S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7));
        const ch = (e & f) ^ (~e & g);
        const t1 = (h + S1 + ch + SHA256_K[i] + w[i]) >>> 0;
        const S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10));
        const maj = (a & b) ^ (a & c) ^ (b & c);
        const t2 = (S0 + maj) >>> 0;
        h = g; g = f; f = e; e = (d + t1) >>> 0;
        d = c; c = b; b = a; a = (t1 + t2) >>> 0;
      }
      h0 = (h0 + a) >>> 0; h1 = (h1 + b) >>> 0; h2 = (h2 + c) >>> 0; h3 = (h3 + d) >>> 0;
      h4 = (h4 + e) >>> 0; h5 = (h5 + f) >>> 0; h6 = (h6 + g) >>> 0; h7 = (h7 + h) >>> 0;
    }
    const words = [h0, h1, h2, h3, h4, h5, h6, h7];
    let hex = "";
    for (let i = 0; i < 8; i++) hex += words[i].toString(16).padStart(8, "0");
    return hex;
  }

  // Matches Go hashDraftText(text): hex.EncodeToString(sha256.Sum256([]byte(text))[:16]) -> 32 hex chars
  function sha256TextPrefix(str) {
    return sha256Hex(utf8Bytes(str)).slice(0, 32);
  }

  // ---- Generic Helpers ----

  function esc(s) {
    return String(s == null ? "" : s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");
  }

  function isPlainObject(v) {
    return v !== null && typeof v === "object" && !Array.isArray(v);
  }

  function humanSize(bytes) {
    const n = Number(bytes || 0);
    if (!Number.isFinite(n) || n <= 0) return "";
    if (n >= 1048576) return (n / 1048576).toFixed(1) + " MB";
    if (n >= 1024) return Math.round(n / 1024) + " KB";
    return n + " B";
  }

  function fmtRelTime(tsMs) {
    const ts = Number(tsMs || 0);
    if (!Number.isFinite(ts) || ts <= 0) return "";
    const now = typeof window.__mgyServerNow === "function" ? window.__mgyServerNow() : Date.now();
    const diffSec = Math.max(0, Math.floor((now - ts) / 1000));
    if (diffSec < 45) return T.justNow;
    const mins = Math.floor(diffSec / 60);
    if (mins < 60) return T.minsAgo(mins);
    const hrs = Math.floor(mins / 60);
    if (hrs < 24) return T.hoursAgo(hrs);
    return T.daysAgo(Math.floor(hrs / 24));
  }

  function isImageAttachment(att) {
    if (!att) return false;
    if (String(att.kind || "").toLowerCase() === "image") return true;
    if (String(att.mimeType || "").toLowerCase().startsWith("image/")) return true;
    return /\.(png|jpe?g|gif|webp|bmp|heic|heif|avif|svg)$/i.test(String(att.filename || ""));
  }

  function extFromMime(mime) {
    const m = String(mime || "").toLowerCase().split(";")[0].trim();
    const map = {
      "image/png": "png",
      "image/jpeg": "jpg",
      "image/jpg": "jpg",
      "image/webp": "webp",
      "image/gif": "gif",
      "image/bmp": "bmp",
      "image/heic": "heic",
      "image/avif": "avif",
      "image/svg+xml": "svg",
      "application/pdf": "pdf",
      "text/plain": "txt",
      "text/markdown": "md",
      "application/json": "json",
      "audio/mpeg": "mp3",
      "audio/wav": "wav",
      "audio/mp4": "m4a",
      "video/mp4": "mp4",
      "video/quicktime": "mov",
      "video/webm": "webm",
    };
    return map[m] || "bin";
  }

  function decodeBase64ToBytes(b64) {
    let raw = String(b64 || "").trim();
    if (!raw) return null;
    if (raw.startsWith("data:")) {
      const comma = raw.indexOf(",");
      if (comma >= 0) raw = raw.slice(comma + 1);
    }
    raw = raw.replace(/\s+/g, "").replace(/-/g, "+").replace(/_/g, "/");
    while (raw.length % 4 !== 0) raw += "=";
    try {
      const bin = atob(raw);
      const out = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
      return out;
    } catch (_) {
      return null;
    }
  }

  function getOrCreateDeviceId() {
    try {
      const store = typeof sessionStorage !== "undefined" ? sessionStorage : null;
      if (store && typeof store.getItem === "function") {
        const existing = store.getItem(DEVICE_ID_KEY);
        if (existing && existing.trim() && existing.trim().startsWith("desk-")) {
          return existing.trim();
        }
      }
      const id = "desk-" + (
        (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function")
          ? crypto.randomUUID()
          : (Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 10))
      );
      if (store && typeof store.setItem === "function") {
        store.setItem(DEVICE_ID_KEY, id);
      }
      return id;
    } catch (_) {
      return "desk-" + Date.now().toString(36) + "-" + Math.random().toString(36).slice(2, 8);
    }
  }

  // ---- Raw localStorage references captured BEFORE we wrap Storage.prototype ----

  const origStorageSetItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.setItem : null;
  const origStorageRemoveItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.removeItem : null;
  const origStorageGetItem = (typeof Storage !== "undefined" && Storage.prototype) ? Storage.prototype.getItem : null;

  function rawGetItem(k) {
    try {
      if (origStorageGetItem) return origStorageGetItem.call(window.localStorage, k);
      return window.localStorage.getItem(k);
    } catch (_) {
      return null;
    }
  }

  function rawSetItem(k, v) {
    try {
      if (origStorageSetItem) origStorageSetItem.call(window.localStorage, k, v);
      else window.localStorage.setItem(k, v);
    } catch (_) {}
  }

  function rawRemoveItem(k) {
    try {
      if (origStorageRemoveItem) origStorageRemoveItem.call(window.localStorage, k);
      else window.localStorage.removeItem(k);
    } catch (_) {}
  }

  const DEVICE_ID = getOrCreateDeviceId();

  // ---- Lexical EditorState <-> Canonical Plain Text ----

  function isValidLexicalEditorState(obj) {
    return isPlainObject(obj) && isPlainObject(obj.root) && Array.isArray(obj.root.children);
  }

  function extractNodeText(node) {
    if (!node || typeof node !== "object") return "";
    const t = String(node.type || "");
    if (t === "linebreak") return "\n";
    if (t === "tab") return "\t";
    if (typeof node.text === "string" && !Array.isArray(node.children)) {
      return node.text;
    }
    if (typeof node.trigger === "string") {
      const val = node.value || node.mentionName || node.mentionText || node.name || "";
      if (typeof val === "string" && val) {
        return val.startsWith(node.trigger) ? val : (node.trigger + val);
      }
    }
    if (typeof node.mentionText === "string" && node.mentionText) return node.mentionText;
    if (typeof node.mentionName === "string" && node.mentionName) return node.mentionName;
    if (Array.isArray(node.children)) {
      if (t === "root" || t === "list") {
        return node.children.map(extractNodeText).join("\n");
      }
      return node.children.map(extractNodeText).join("");
    }
    if (typeof node.text === "string") return node.text;
    return "";
  }

  function extractPlainTextFromLexical(editorStateJson) {
    let parsed = editorStateJson;
    if (typeof parsed === "string") {
      try { parsed = JSON.parse(parsed); } catch (_) { return ""; }
    }
    if (!isValidLexicalEditorState(parsed)) return "";
    const rootChildren = parsed.root.children;
    if (rootChildren.length === 0) return "";
    return rootChildren.map(extractNodeText).join("\n").replace(/\r\n/g, "\n");
  }

  function buildLexicalEditorStateFromText(plainText) {
    const str = String(plainText == null ? "" : plainText).replace(/\r\n/g, "\n");
    const lines = str.length === 0 ? [""] : str.split("\n");
    const children = lines.map((line) => ({
      children: line.length > 0 ? [{
        detail: 0,
        format: 0,
        mode: "normal",
        style: "",
        text: line,
        type: "text",
        version: 1,
      }] : [],
      direction: line.length > 0 ? "ltr" : null,
      format: "",
      indent: 0,
      type: "paragraph",
      version: 1,
      textFormat: 0,
      textStyle: "",
    }));
    return {
      root: {
        children,
        direction: str.length > 0 ? "ltr" : null,
        format: "",
        indent: 0,
        type: "root",
        version: 1,
      },
    };
  }

  function buildRichTextSidecar(editorStateObj, canonicalText) {
    if (!isValidLexicalEditorState(editorStateObj)) return null;
    try {
      const payloadJson = JSON.stringify(editorStateObj);
      if (!payloadJson || payloadJson.length > MAX_RICH_TEXT_BYTES) return null;
      return {
        format: "lexical-v1",
        baseTextHash: sha256TextPrefix(canonicalText),
        payloadJson,
      };
    } catch (_) {
      return null;
    }
  }

  function resolveEditorStateFromDraft(draft) {
    if (draft && draft.richText && draft.richText.format === "lexical-v1" && draft.richText.payloadJson) {
      const wantHash = draft.textHash || sha256TextPrefix(draft.text || "");
      if (draft.richText.baseTextHash && draft.richText.baseTextHash === wantHash) {
        try {
          const parsed = JSON.parse(draft.richText.payloadJson);
          if (isValidLexicalEditorState(parsed)) return parsed;
        } catch (_) {}
      }
    }
    return buildLexicalEditorStateFromText(draft ? (draft.text || "") : "");
  }

  // ---- Scope Mapping ----

  function getActiveCascadeId() {
    const m = location.pathname.match(/\/c\/([0-9a-fA-F-]{8,})/);
    return m ? m[1] : "";
  }

  function getActiveProjectId() {
    try {
      return (new URLSearchParams(location.search).get("project") || "").trim();
    } catch (_) {
      return "";
    }
  }

  function getActiveLocalKey() {
    return getActiveCascadeId() || "__home__";
  }

  function mapLocalKeyToScopeKey(localKey, projectIdOverride) {
    const key = String(localKey || "").trim();
    if (!key) return "";
    if (key.startsWith("conv:") || key.startsWith("new:") || key.startsWith("session:")) return key;
    if (key === "__home__") {
      const pid = projectIdOverride !== undefined ? String(projectIdOverride || "").trim() : getActiveProjectId();
      return pid ? ("new:project:" + pid) : "new:home";
    }
    if (key.startsWith("__")) return "";
    return "conv:" + key;
  }

  function mapScopeKeyToLocalKey(scopeKey) {
    const k = String(scopeKey || "").trim();
    if (k.startsWith("conv:") && k.length > 5) return k.slice(5);
    if (k === "new:home") return getActiveProjectId() ? null : "__home__";
    if (k.startsWith("new:project:") && k.length > 12) {
      return getActiveProjectId() === k.slice(12) ? "__home__" : null;
    }
    return null;
  }

  // ---- Attachment Helpers (OR-Set) ----

  function attachmentDedupKey(a) {
    if (!a) return "";
    const sha = String(a.sha256 || "").trim().toLowerCase();
    if (sha) return "sha:" + sha;
    return "id:" + String(a.attachmentId || "").trim().toLowerCase();
  }

  function normalizeAttachmentList(list) {
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      if (!raw || typeof raw !== "object") continue;
      const id = String(raw.attachmentId || raw.id || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id)) continue;
      const item = {
        attachmentId: id,
        kind: String(raw.kind || "").trim().toLowerCase() || (String(raw.mimeType || raw.mime || "").startsWith("image/") ? "image" : "file"),
        filename: String(raw.filename || raw.name || id).trim(),
        mimeType: String(raw.mimeType || raw.mime || "").trim(),
        sizeBytes: Number(raw.sizeBytes || raw.size || 0) || 0,
        sha256: String(raw.sha256 || "").trim().toLowerCase(),
        gatewayPath: String(raw.gatewayPath || raw.path || "").trim(),
        estimatedTokens: Number(raw.estimatedTokens || 0) || 0,
        addedAtMs: Number(raw.addedAtMs || 0) || Date.now(),
        addedByDeviceId: String(raw.addedByDeviceId || "").trim(),
      };
      const dk = attachmentDedupKey(item);
      if (seen.has(dk)) continue;
      seen.add(dk);
      out.push(item);
    }
    return out;
  }

  function mergeAttachmentsORSet(serverAtts, serverRemoved, clientAtts, clientRemoved) {
    const cRem = new Set((clientRemoved || []).map((x) => String(x || "").toLowerCase()));
    const sRem = new Set((serverRemoved || []).map((x) => String(x || "").toLowerCase()));
    const seen = new Set();
    const merged = [];
    const addIfAllowed = (a, blocked) => {
      const id = String(a.attachmentId || "").toLowerCase();
      if (!id || blocked.has(id)) return;
      const dk = attachmentDedupKey(a);
      if (seen.has(dk)) return;
      seen.add(dk);
      merged.push(a);
    };
    for (const a of normalizeAttachmentList(serverAtts)) addIfAllowed(a, cRem);
    for (const a of normalizeAttachmentList(clientAtts)) addIfAllowed(a, sRem);
    return merged.slice(0, MAX_ATTACHMENTS_PER_MSG);
  }

  function attachmentsSignature(list) {
    return normalizeAttachmentList(list).map((a) => `${a.attachmentId}:${a.sha256}:${a.filename}`).join("|");
  }

  // ---- LocalStorage Draft Map Helpers ----

  function readLocalDraftsMap() {
    const raw = rawGetItem(STORAGE_KEY);
    if (!raw) return {};
    try {
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let applyingRemoteStorage = false;
  let isProgrammaticHydrating = false;
  let lastLocalStorageSnapshot = readLocalDraftsMap();

  function writeLocalDraftEntry(localKey, entryOrNull) {
    if (!localKey) return false;
    const prevRaw = rawGetItem(STORAGE_KEY);
    const map = readLocalDraftsMap();
    const prevEntryStr = map[localKey] ? JSON.stringify(map[localKey]) : null;
    if (entryOrNull === null) {
      if (!Object.prototype.hasOwnProperty.call(map, localKey)) return false;
      delete map[localKey];
    } else {
      const nextEntry = {
        editorStateJson: entryOrNull.editorStateJson,
        media: Array.isArray(entryOrNull.media) ? entryOrNull.media : [],
      };
      const nextEntryStr = JSON.stringify(nextEntry);
      if (prevEntryStr === nextEntryStr) return false;
      map[localKey] = nextEntry;
    }
    const nextRaw = JSON.stringify(map);
    if (nextRaw === prevRaw) return false;
    applyingRemoteStorage = true;
    try {
      rawSetItem(STORAGE_KEY, nextRaw);
      lastLocalStorageSnapshot = map;
      window.dispatchEvent(new StorageEvent("storage", {
        key: STORAGE_KEY,
        oldValue: prevRaw,
        newValue: nextRaw,
        storageArea: window.localStorage,
      }));
    } catch (_) {
    } finally {
      applyingRemoteStorage = false;
    }
    return true;
  }

  // ---- Persisted Rev Metadata ----

  function loadPersistedRevs() {
    try {
      const raw = rawGetItem(REVS_KEY);
      if (!raw) return {};
      const parsed = JSON.parse(raw);
      return isPlainObject(parsed) ? parsed : {};
    } catch (_) {
      return {};
    }
  }

  let persistedRevs = loadPersistedRevs();
  let lastGlobalRev = Number(rawGetItem(GLOBAL_REV_KEY) || 0) || 0;

  function savePersistedMeta() {
    try {
      const entries = Object.entries(persistedRevs).slice(-200);
      persistedRevs = Object.fromEntries(entries);
      rawSetItem(REVS_KEY, JSON.stringify(persistedRevs));
      rawSetItem(GLOBAL_REV_KEY, String(lastGlobalRev || 0));
    } catch (_) {}
  }

  // ---- In-Memory Scope State ----

  const scopeStates = new Map(); // scopeKey -> state
  const pushTimers = new Map(); // scopeKey -> timeoutId
  const resumedScopeByLocalKey = new Map(); // localKey -> remoteScopeKey (e.g., "session:...")
  const nativeDisplayedIdsByScope = new Map(); // scopeKey -> Set<attachmentId>
  const nativeGraceUntilById = new Map(); // attachmentId -> timestampMs (grace before DOM mounts)
  const dataUrlShaCache = new Map(); // dataUrlPrefix+len -> sha256
  const uploadedBySha256 = new Map(); // sha256 -> DraftAttachment
  const uploadingBySha256 = new Map(); // sha256 -> Promise<DraftAttachment | null>
  const pendingLiveApplyByScope = new Map(); // scopeKey -> { text, editorStateJson }
  const pendingWsSendByScope = new Map(); // scopeKey -> expiresAtMs
  const attachedLexicalEditors = typeof WeakSet !== "undefined" ? new WeakSet() : null;
  let trackedNativeAttachments = []; // [{ el, attId, scopeKey, comp }]
  let suppressNativeRemovalSync = false;
  let uploadingCount = 0;
  let uploadErrorMsg = "";
  let uploadErrorTimer = null;
  let inboxPopoverOpen = false;
  let lightboxAtt = null;
  let routeStorageGraceUntil = 0;
  let userEditedCurrentRoute = false;
  let initialBootPullDone = false;
  let lastRealUserInputAt = 0;
  let routeHydrationTimers = [];
  let lastLiveEditorSnap = null; // { scopeKey, text, editorStateJson, at }

  function hasRecentRealUserInput(windowMs = 2000) {
    return lastRealUserInputAt > 0 && (Date.now() - lastRealUserInputAt) <= windowMs;
  }

  function markRealUserInput() {
    lastRealUserInputAt = Date.now();
  }

  function isInRouteStorageGrace() {
    return Date.now() < routeStorageGraceUntil;
  }

  function clearRouteHydrationTimers() {
    for (const id of routeHydrationTimers) clearTimeout(id);
    routeHydrationTimers = [];
  }

  function getScopeState(scopeKey) {
    let st = scopeStates.get(scopeKey);
    if (!st) {
      const saved = persistedRevs[scopeKey] || {};
      st = {
        scopeKey,
        rev: Number(saved.rev || 0) || 0,
        globalRev: Number(saved.globalRev || 0) || 0,
        serverDraft: null,
        text: "",
        editorStateJson: null,
        richText: null,
        attachments: [],
        removedAttachmentIds: [],
        dirty: false,
        lastSyncedTextHash: String(saved.textHash || ""),
        lastSyncedAttSig: String(saved.attSig || ""),
        conflict: null,
        deleted: false,
        deletedReason: "",
        updatedAtMs: Number(saved.updatedAtMs || 0) || 0,
      };
      scopeStates.set(scopeKey, st);
    }
    return st;
  }

  function recordSyncedMeta(st, draft) {
    if (!st || !draft) return;
    st.rev = Math.max(st.rev, Number(draft.rev || 0));
    st.globalRev = Math.max(st.globalRev, Number(draft.globalRev || 0));
    st.serverDraft = draft;
    st.deleted = !!draft.deleted;
    st.deletedReason = String(draft.deletedReason || "");
    st.updatedAtMs = Number(draft.updatedAtMs || Date.now());
    st.lastSyncedTextHash = draft.deleted ? sha256TextPrefix("") : (draft.textHash || sha256TextPrefix(draft.text || ""));
    st.lastSyncedAttSig = draft.deleted ? "" : attachmentsSignature(draft.attachments || []);
    // Note: NEVER advance lastGlobalRev here! lastGlobalRev is strictly a full/incremental list watermark
    // updated only when GET /gateway/drafts (list) succeeds so single-scope ops never skip concurrent drafts.
    persistedRevs[st.scopeKey] = {
      rev: st.rev,
      globalRev: st.globalRev,
      textHash: st.lastSyncedTextHash,
      attSig: st.lastSyncedAttSig,
      updatedAtMs: st.updatedAtMs,
    };
    savePersistedMeta();
  }

  function getActiveEffectiveScopeKey() {
    const lk = getActiveLocalKey();
    const resumed = resumedScopeByLocalKey.get(lk);
    if (resumed) return resumed;
    return mapLocalKeyToScopeKey(lk);
  }

  // ---- Composer DOM Helpers & Focus Protection ----

  function findComposerContainer() {
    return (
      document.getElementById("antigravity.agentSidePanelInputBox") ||
      document.querySelector('[data-testid="agent-input-box"]') ||
      document.querySelector('[data-testid="chat-composer"]')
    );
  }

  function findComposerEditable() {
    const comp = findComposerContainer();
    if (!comp) return null;
    return comp.querySelector('[contenteditable="true"], textarea');
  }

  function isEditableElement(el) {
    if (!el || el.nodeType !== 1) return false;
    const tag = el.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT") return true;
    return !!el.isContentEditable;
  }

  function isComposerFocused() {
    const ed = findComposerEditable();
    if (!ed) return false;
    const active = document.activeElement;
    return !!active && (active === ed || ed.contains(active));
  }

  function readLiveEditorSnapshot() {
    const ed = findComposerEditable();
    if (!ed) return null;
    if (ed.tagName === "TEXTAREA") {
      const text = String(ed.value || "").replace(/\r\n/g, "\n");
      return {
        text,
        editorStateJson: buildLexicalEditorStateFromText(text),
      };
    }
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return {
              text: extractPlainTextFromLexical(jsonObj),
              editorStateJson: jsonObj,
            };
          }
        }
      } catch (_) {}
    }
    const text = String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\n$/, "");
    return {
      text,
      editorStateJson: buildLexicalEditorStateFromText(text),
    };
  }

  let applyingLiveEditorSeq = 0;
  const lastAppliedToEditorByScope = new Map(); // scopeKey -> { text, at }

  function getNormalizedEditorText(ed) {
    if (!ed) return "";
    if (ed.tagName === "TEXTAREA") return String(ed.value || "").replace(/\r\n/g, "\n");
    const lex = ed.__lexicalEditor;
    if (lex && typeof lex.getEditorState === "function") {
      try {
        const es = lex.getEditorState();
        if (es && typeof es.toJSON === "function") {
          const jsonObj = es.toJSON();
          if (isValidLexicalEditorState(jsonObj)) {
            return extractPlainTextFromLexical(jsonObj);
          }
        }
      } catch (_) {}
    }
    return String(ed.innerText || ed.textContent || "").replace(/\r\n/g, "\n").replace(/\u200b/g, "").replace(/\n$/, "");
  }

  function clearLexicalRootViaApi(lex) {
    if (!lex || typeof lex.update !== "function" || typeof lex.getEditorState !== "function") return false;
    let cleared = false;
    try {
      lex.update(() => {
        const es = lex.getEditorState();
        const nodeMap = es && es._nodeMap;
        const root = nodeMap && typeof nodeMap.get === "function" ? nodeMap.get("root") : null;
        if (!root) return;
        if (typeof root.clear === "function") {
          root.clear();
          if (typeof root.select === "function") {
            try { root.select(); } catch (_) {}
          }
          cleared = true;
        } else if (typeof root.getChildren === "function") {
          const children = root.getChildren();
          if (Array.isArray(children)) {
            for (let i = children.length - 1; i >= 0; i--) {
              if (children[i] && typeof children[i].remove === "function") {
                children[i].remove();
              }
            }
            if (typeof root.select === "function") {
              try { root.select(); } catch (_) {}
            }
            cleared = true;
          }
        }
      }, { discrete: true, tag: "mgy-draft-sync" });
    } catch (_) {
      return false;
    }
    return cleared;
  }

  function selectAllInsideLexical(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
    if (!sel) return false;

    let firstText = null;
    let lastText = null;
    try {
      if (typeof document.createTreeWalker === "function" && typeof NodeFilter !== "undefined") {
        const walker = document.createTreeWalker(ed, NodeFilter.SHOW_TEXT);
        let n = walker.nextNode();
        while (n) {
          if (n.nodeValue && n.nodeValue.length > 0) {
            if (!firstText) firstText = n;
            lastText = n;
          }
          n = walker.nextNode();
        }
      }
    } catch (_) {}

    try {
      const range = document.createRange();
      if (firstText && lastText) {
        range.setStart(firstText, 0);
        range.setEnd(lastText, lastText.nodeValue.length);
      } else {
        range.selectNodeContents(ed);
      }
      sel.removeAllRanges();
      sel.addRange(range);
    } catch (_) {}
    try { document.execCommand("selectAll", false); } catch (_) {}
    return true;
  }

  function clearLiveEditorContent(ed) {
    if (!ed) return false;
    try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }
    const lex = ed.__lexicalEditor;
    if (lex) {
      clearLexicalRootViaApi(lex);
      if (getNormalizedEditorText(ed).length === 0) return true;
      // Fallback: dispatch Lexical's registered CLEAR_EDITOR_COMMAND if exposed
      try {
        if (lex._commands && typeof lex._commands.keys === "function" && typeof lex.dispatchCommand === "function") {
          for (const cmd of lex._commands.keys()) {
            if (cmd && typeof cmd === "object" && String(cmd.type || "").toUpperCase() === "CLEAR_EDITOR_COMMAND") {
              lex.dispatchCommand(cmd, undefined);
              break;
            }
          }
        }
      } catch (_) {}
      if (getNormalizedEditorText(ed).length === 0) return true;
    }

    // Select all text nodes inside Lexical (not root div) and trigger delete
    selectAllInsideLexical(ed);
    try {
      if (typeof InputEvent !== "undefined") {
        ed.dispatchEvent(new InputEvent("beforeinput", {
          inputType: "deleteContentBackward",
          bubbles: true,
          cancelable: true,
        }));
      }
    } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try { document.execCommand("delete", false); } catch (_) {}
    if (getNormalizedEditorText(ed).length === 0) return true;

    selectAllInsideLexical(ed);
    try {
      if (typeof KeyboardEvent !== "undefined") {
        ed.dispatchEvent(new KeyboardEvent("keydown", {
          key: "Backspace",
          code: "Backspace",
          keyCode: 8,
          bubbles: true,
          cancelable: true,
        }));
      }
      document.execCommand("delete", false);
    } catch (_) {}
    return getNormalizedEditorText(ed).length === 0;
  }

  function applyTextToLiveEditor(targetText, opts = {}) {
    const ed = findComposerEditable();
    if (!ed) return false;
    const desired = String(targetText == null ? "" : targetText).replace(/\r\n/g, "\n");
    const curSnap = readLiveEditorSnapshot();
    if (curSnap && curSnap.text === desired) return true;

    const activeScope = getActiveEffectiveScopeKey();
    const recent = activeScope ? lastAppliedToEditorByScope.get(activeScope) : null;
    if (!opts.userInitiated && recent && recent.text === desired && (Date.now() - recent.at) < 450) {
      return true;
    }

    const prevActive = document.activeElement;
    const wasFocused = !!prevActive && (prevActive === ed || ed.contains(prevActive));
    // Never steal focus away from another active input/search box unless forced by an explicit user click.
    if (!opts.userInitiated && !wasFocused && prevActive && prevActive !== document.body && prevActive !== document.documentElement && isEditableElement(prevActive)) {
      pendingLiveApplyByScope.set(activeScope, { text: desired });
      return false;
    }

    if (activeScope) {
      lastAppliedToEditorByScope.set(activeScope, { text: desired, at: Date.now() });
    }
    ++applyingLiveEditorSeq;
    isProgrammaticHydrating = true;
    try {
      if (ed.tagName === "TEXTAREA") {
        const setter = Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, "value")?.set;
        if (setter) setter.call(ed, desired);
        else ed.value = desired;
        ed.dispatchEvent(new Event("input", { bubbles: true }));
        return true;
      }

      // Preferred path: replace the entire Lexical EditorState atomically via parseEditorState/setEditorState
      // when available on the host Lexical build.
      const lex = ed.__lexicalEditor;
      if (lex && typeof lex.parseEditorState === "function" && typeof lex.setEditorState === "function") {
        try {
          const stateObj = isValidLexicalEditorState(opts.editorStateJson)
            ? opts.editorStateJson
            : buildLexicalEditorStateFromText(desired);
          const parsed = lex.parseEditorState(stateObj);
          lex.setEditorState(parsed, { tag: "mgy-draft-sync" });
          if (opts.keepFocus) {
            try { ed.focus({ preventScroll: true }); } catch (_) {}
          }
          return true;
        } catch (_) {}
      }

      try { ed.focus({ preventScroll: true }); } catch (_) { try { ed.focus(); } catch (__) {} }

      if (desired.length === 0) {
        clearLiveEditorContent(ed);
      } else {
        // Always clear existing content FIRST and verify emptiness before inserting replacement text
        // so "Use Remote", "Merge Both", and Inbox Load never append onto or duplicate existing text!
        if (getNormalizedEditorText(ed).length > 0) {
          clearLiveEditorContent(ed);
        }
        const remaining = getNormalizedEditorText(ed);
        if (remaining.length > 0) {
          // If clearing did not commit synchronously, keep full text-node selection so insert replaces it.
          selectAllInsideLexical(ed);
        } else {
          // Place collapsed caret cleanly at start of editor/paragraph before inserting
          try {
            const sel = typeof window.getSelection === "function" ? window.getSelection() : null;
            if (sel) {
              const targetNode = ed.firstElementChild || ed;
              const range = document.createRange();
              range.setStart(targetNode, 0);
              range.collapse(true);
              sel.removeAllRanges();
              sel.addRange(range);
            }
          } catch (_) {}
        }

        if (desired.includes("\n") && typeof DataTransfer !== "undefined" && typeof ClipboardEvent !== "undefined") {
          // Multi-line insert: single paste event (never chain with execCommand to avoid duplication!)
          try {
            const dt = new DataTransfer();
            dt.setData("text/plain", desired);
            ed.dispatchEvent(new ClipboardEvent("paste", {
              clipboardData: dt,
              bubbles: true,
              cancelable: true,
            }));
          } catch (_) {}
        } else {
          // Single-line insert: single insertText command (fallback to beforeinput only if execCommand failed)
          let ok = false;
          try {
            ok = Boolean(document.execCommand("insertText", false, desired));
          } catch (_) {}
          if (!ok && getNormalizedEditorText(ed).length === 0 && typeof InputEvent !== "undefined") {
            try {
              ed.dispatchEvent(new InputEvent("beforeinput", {
                inputType: "insertText",
                data: desired,
                bubbles: true,
                cancelable: true,
              }));
            } catch (_) {}
          }
        }
      }

      if (!wasFocused && !opts.keepFocus) {
        try { ed.blur(); } catch (_) {}
        if (prevActive && prevActive !== ed && prevActive !== document.body && typeof prevActive.focus === "function") {
          try { prevActive.focus({ preventScroll: true }); } catch (_) {}
        }
      }
      return true;
    } catch (_) {
      return false;
    } finally {
      isProgrammaticHydrating = false;
    }
  }

  // ---- Eager Attachment Upload (POST /api/v1/attachments) ----

  function showDraftUploadError(message) {
    const clean = String(message || "").trim();
    if (!clean) return;
    uploadErrorMsg = clean;
    if (uploadErrorTimer) clearTimeout(uploadErrorTimer);
    uploadErrorTimer = setTimeout(() => {
      uploadErrorTimer = null;
      uploadErrorMsg = "";
      renderUploadErrorBanner();
    }, 8000);
    renderUploadErrorBanner();
  }

  function renderUploadErrorBanner() {
    let el = document.getElementById("mgy-draft-upload-err");
    if (!uploadErrorMsg) {
      if (el) {
        el.style.display = "none";
        el.textContent = "";
      }
      return;
    }
    ensureStyles();
    const anchor = findComposerMountAnchor();
    if (!el) {
      el = document.createElement("div");
      el.id = "mgy-draft-upload-err";
      el.setAttribute("role", "alert");
      el.setAttribute("data-mgy-ai-ui", "1");
      el.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) el.setAttribute("dir", "rtl");
    }
    if (anchor) {
      el.classList.remove("floating");
      const attBar = document.getElementById("mgy-draft-attachments-bar");
      const cfBar = document.getElementById("mgy-draft-conflict-bar");
      const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
      const beforeEl = (cfBar && cfBar.parentElement === anchor.mountParent)
        ? cfBar
        : ((attBar && attBar.parentElement === anchor.mountParent)
            ? attBar
            : ((nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter));
      if (el.parentElement !== anchor.mountParent || el.nextElementSibling !== beforeEl) {
        anchor.mountParent.insertBefore(el, beforeEl);
      }
    } else if (document.body) {
      el.classList.add("floating");
      if (el.parentElement !== document.body) document.body.appendChild(el);
    }
    el.style.display = "flex";
    el.innerHTML = `
      <span style="display:inline-flex;color:var(--mgy-dr-danger);flex-shrink:0;">${ICONS.alert}</span>
      <span style="flex:1 1 auto;min-width:0;word-break:break-word;">${esc(uploadErrorMsg)}</span>
      <button type="button" class="mgy-dr-icon-btn" data-dr-err-close style="width:20px;height:20px;flex-shrink:0;" title="${esc(T.close)}">${ICONS.close}</button>
    `;
    const cls = el.querySelector("[data-dr-err-close]");
    if (cls) {
      cls.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        uploadErrorMsg = "";
        if (uploadErrorTimer) { clearTimeout(uploadErrorTimer); uploadErrorTimer = null; }
        renderUploadErrorBanner();
      });
    }
  }

  async function parseUploadErrorMessage(res, cleanName) {
    let detail = "";
    try {
      const ct = String((res.headers && typeof res.headers.get === "function" && res.headers.get("content-type")) || "").toLowerCase();
      if (ct.includes("application/json") && typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      } else if (typeof res.text === "function") {
        const raw = (await res.text()).trim();
        if (raw.startsWith("{")) {
          const j = JSON.parse(raw);
          detail = String((j && (j.message || j.error)) || "").trim();
        } else if (raw) {
          detail = raw.slice(0, 180);
        }
      } else if (typeof res.json === "function") {
        const j = await res.json();
        if (j && typeof j === "object") {
          detail = String(j.message || j.error || "").trim();
        }
      }
    } catch (_) {}
    if (!detail) {
      if (res.status === 413) detail = T.uploadErrTooLarge;
      else if (res.status === 507) detail = T.uploadErrStorageFull;
      else detail = T.uploadErrGeneric(res.status || "error");
    }
    return `${T.uploadErrPrefix} (${cleanName}): ${detail}`;
  }

  async function uploadBytesAsAttachment(bytes, filename, mimeType) {
    if (!bytes || bytes.length === 0) return null;
    const sha = sha256Hex(bytes);
    if (uploadedBySha256.has(sha)) {
      return { ...uploadedBySha256.get(sha), addedAtMs: Date.now() };
    }
    if (uploadingBySha256.has(sha)) {
      return uploadingBySha256.get(sha);
    }
    const cleanName = String(filename || "").trim() || `attachment-${sha.slice(0, 8)}.${extFromMime(mimeType)}`;
    const promise = (async () => {
      uploadingCount++;
      renderAttachmentsBar();
      try {
        const res = await nativeFetch(ATTACHMENTS_ENDPOINT, {
          method: "POST",
          credentials: "same-origin",
          headers: {
            "X-File-Name": encodeURIComponent(cleanName),
            "Content-Type": mimeType || "application/octet-stream",
          },
          body: bytes,
        });
        if (!res.ok) {
          const msg = await parseUploadErrorMessage(res, cleanName);
          showDraftUploadError(msg);
          return null;
        }
        const data = await res.json();
        if (!data || !data.id) {
          showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("invalid")}`);
          return null;
        }
        const isImg = String(data.mime || mimeType || "").toLowerCase().startsWith("image/") || data.kind === "image";
        const descriptor = {
          attachmentId: String(data.id).toLowerCase(),
          kind: isImg ? "image" : (String(data.kind || "").toLowerCase() || "file"),
          filename: String(data.name || cleanName),
          mimeType: String(data.mime || mimeType || ""),
          sizeBytes: Number(data.size || bytes.length) || bytes.length,
          sha256: String(data.sha256 || sha).toLowerCase(),
          gatewayPath: String(data.path || ""),
          estimatedTokens: Number(data.estimatedTokens || 0) || 0,
          addedAtMs: Date.now(),
          addedByDeviceId: DEVICE_ID,
        };
        uploadedBySha256.set(sha, descriptor);
        if (descriptor.sha256) uploadedBySha256.set(descriptor.sha256, descriptor);
        return descriptor;
      } catch (_) {
        showDraftUploadError(`${T.uploadErrPrefix} (${cleanName}): ${T.uploadErrGeneric("network")}`);
        return null;
      } finally {
        uploadingCount = Math.max(0, uploadingCount - 1);
        uploadingBySha256.delete(sha);
        renderAttachmentsBar();
      }
    })();
    uploadingBySha256.set(sha, promise);
    return promise;
  }

  function addAttachmentsToScope(scopeKey, newAtts, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(newAtts) || newAtts.length === 0) return false;
    const st = getScopeState(scopeKey);
    const beforeSig = attachmentsSignature(st.attachments);
    const removedSet = new Set(st.removedAttachmentIds || []);
    for (const a of newAtts) {
      if (a && a.attachmentId) removedSet.delete(a.attachmentId.toLowerCase());
    }
    st.removedAttachmentIds = [...removedSet];
    st.attachments = mergeAttachmentsORSet(st.attachments, [], newAtts, []);
    if (markNativeDisplayed) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      const graceUntil = Date.now() + 1200;
      for (const a of newAtts) {
        if (a && a.attachmentId) {
          const aid = a.attachmentId.toLowerCase();
          set.add(aid);
          nativeGraceUntilById.set(aid, graceUntil);
        }
      }
    }
    const afterSig = attachmentsSignature(st.attachments);
    if (afterSig !== beforeSig) {
      st.dirty = true;
      st.deleted = false;
      renderAttachmentsBar();
      renderInboxBadgeAndPopover();
      return true;
    }
    return false;
  }

  async function processInlineMediaArray(scopeKey, mediaArr, markNativeDisplayed) {
    if (!scopeKey || !Array.isArray(mediaArr) || mediaArr.length === 0) return;
    const uploaded = [];
    for (let i = 0; i < mediaArr.length; i++) {
      const m = mediaArr[i];
      if (!m || typeof m !== "object") continue;
      const mime = String(m.mimeType || m.mime || "application/octet-stream");
      const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
      if (typeof rawB64 === "string" && rawB64.length > 0) {
        const bytes = decodeBase64ToBytes(rawB64);
        if (bytes && bytes.length > 0) {
          const fname = m.fileName || m.filename || m.name || `image-${sha256Hex(bytes).slice(0, 8)}.${extFromMime(mime)}`;
          const desc = await uploadBytesAsAttachment(bytes, fname, mime);
          if (desc) uploaded.push(desc);
        }
      } else if (typeof m.uri === "string" && m.uri) {
        const idMatch = m.uri.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i) || m.uri.match(/([0-9a-f]{16})-[^/\\]+$/i);
        if (idMatch) {
          uploaded.push({
            attachmentId: idMatch[1].toLowerCase(),
            kind: mime.startsWith("image/") ? "image" : "file",
            filename: m.fileName || m.filename || idMatch[1],
            mimeType: mime,
            addedAtMs: Date.now(),
            addedByDeviceId: DEVICE_ID,
          });
        }
      }
    }
    if (uploaded.length > 0 && addAttachmentsToScope(scopeKey, uploaded, markNativeDisplayed)) {
      flushScopeNow(scopeKey, { keepalive: false });
    }
  }

  async function handleComposerFilesCaptured(fileList) {
    if (!fileList || fileList.length === 0) return;
    const scopeKey = getActiveEffectiveScopeKey();
    if (!scopeKey) return;
    const files = Array.from(fileList).slice(0, MAX_ATTACHMENTS_PER_MSG);
    const uploaded = [];
    for (const file of files) {
      if (!file || typeof file.arrayBuffer !== "function" || file.size <= 0) continue;
      // Avoid blocking browser memory on gigantic files > 200MB
      if (file.size > 200 * 1024 * 1024) continue;
      try {
        const buf = await file.arrayBuffer();
        const bytes = new Uint8Array(buf);
        const fname = file.name || `pasted-${sha256Hex(bytes).slice(0, 8)}.${extFromMime(file.type)}`;
        const desc = await uploadBytesAsAttachment(bytes, fname, file.type || "application/octet-stream");
        if (desc) uploaded.push(desc);
      } catch (_) {}
    }
    if (uploaded.length > 0 && addAttachmentsToScope(scopeKey, uploaded, true)) {
      flushScopeNow(scopeKey, { keepalive: false });
    }
  }

  // ---- Gateway Sync Engine (GET / PUT / DELETE /gateway/drafts) ----

  function buildPutPayloadForScope(scopeKey, opts = {}) {
    const st = getScopeState(scopeKey);
    const lk = mapScopeKeyToLocalKey(scopeKey);
    const isActiveScope = scopeKey === getActiveEffectiveScopeKey();

    let text = st.text || "";
    let editorStateObj = null;

    if (opts.overrideText !== undefined) {
      text = String(opts.overrideText || "");
      editorStateObj = opts.overrideEditorState || buildLexicalEditorStateFromText(text);
    } else if (isActiveScope) {
      const live = readLiveEditorSnapshot();
      if (live) {
        text = live.text;
        editorStateObj = live.editorStateJson;
      } else if (lk) {
        const map = readLocalDraftsMap();
        if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
          editorStateObj = map[lk].editorStateJson;
          text = extractPlainTextFromLexical(editorStateObj);
        }
      }
    } else if (lk) {
      const map = readLocalDraftsMap();
      if (map[lk] && isValidLexicalEditorState(map[lk].editorStateJson)) {
        editorStateObj = map[lk].editorStateJson;
        text = extractPlainTextFromLexical(editorStateObj);
      } else if (isValidLexicalEditorState(st.editorStateJson)) {
        editorStateObj = st.editorStateJson;
      }
    } else if (isValidLexicalEditorState(st.editorStateJson)) {
      editorStateObj = st.editorStateJson;
    }

    st.text = text;
    if (editorStateObj) st.editorStateJson = editorStateObj;
    let atts = opts.overrideAttachments !== undefined
      ? normalizeAttachmentList(opts.overrideAttachments)
      : normalizeAttachmentList(st.attachments);
    // Non-clobber guard: never drop existing server attachments when local RAM hasn't explicitly removed them.
    if (!opts.force && opts.overrideAttachments === undefined && atts.length === 0 &&
        st.serverDraft && !st.serverDraft.deleted &&
        Array.isArray(st.serverDraft.attachments) && st.serverDraft.attachments.length > 0 &&
        (!Array.isArray(st.removedAttachmentIds) || st.removedAttachmentIds.length === 0)) {
      atts = normalizeAttachmentList(st.serverDraft.attachments);
      st.attachments = atts;
    }
    const isEmpty = text.trim() === "" && atts.length === 0;
    let richText = null;
    if (!isEmpty && editorStateObj && !opts.omitRichText) {
      richText = buildRichTextSidecar(editorStateObj, text);
    }

    const payload = {
      scopeKey,
      baseRev: opts.baseRev !== undefined ? opts.baseRev : (st.rev || 0),
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      text: isEmpty ? "" : text,
      attachments: atts,
      removedAttachmentIds: st.removedAttachmentIds || [],
      clear: isEmpty,
    };
    if (richText) payload.richText = richText;
    if (opts.force) payload.force = true;
    if (opts.reason) payload.reason = opts.reason;
    if (st.serverDraft) {
      if (st.serverDraft.workspaceUri) payload.workspaceUri = st.serverDraft.workspaceUri;
      if (st.serverDraft.workspaceName) payload.workspaceName = st.serverDraft.workspaceName;
      if (st.serverDraft.title) payload.title = st.serverDraft.title;
    }
    return { payload, text, textHash: sha256TextPrefix(payload.text), attSig: attachmentsSignature(atts), isEmpty };
  }

  function schedulePushScope(scopeKey) {
    if (!scopeKey) return;
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
    }
    const timer = setTimeout(() => {
      pushTimers.delete(scopeKey);
      flushScopeNow(scopeKey, { keepalive: false });
    }, DEBOUNCE_MS);
    pushTimers.set(scopeKey, timer);
  }

  function cancelPushScope(scopeKey) {
    if (pushTimers.has(scopeKey)) {
      clearTimeout(pushTimers.get(scopeKey));
      pushTimers.delete(scopeKey);
    }
  }

  async function flushScopeNow(scopeKey, opts = {}) {
    if (!scopeKey) return;
    cancelPushScope(scopeKey);
    const st = getScopeState(scopeKey);
    // If there is an unresolved conflict on this scope and this isn't a forced resolution, don't clobber.
    if (st.conflict && !opts.force) return;

    const built = buildPutPayloadForScope(scopeKey, opts);
    if (!opts.force) {
      // Skip no-op write if textHash and attachments match last synced state.
      if (built.isEmpty && st.rev === 0 && !st.serverDraft) {
        st.dirty = false;
        return;
      }
      if (!st.dirty && built.textHash === st.lastSyncedTextHash && built.attSig === st.lastSyncedAttSig) {
        return;
      }
    }

    let bodyStr = JSON.stringify(built.payload);
    let useKeepalive = !!opts.keepalive;
    if (useKeepalive && bodyStr.length > KEEPALIVE_MAX_BYTES) {
      // Respect browser 64KB keepalive limit: drop richText sidecar so canonical text + attachment IDs still flush!
      const slim = { ...built.payload };
      delete slim.richText;
      bodyStr = JSON.stringify(slim);
      if (bodyStr.length > KEEPALIVE_MAX_BYTES) useKeepalive = false;
    }

    try {
      const res = await nativeFetch(DRAFTS_ENDPOINT, {
        method: "PUT",
        credentials: "same-origin",
        keepalive: useKeepalive,
        headers: { "Content-Type": "application/json" },
        body: bodyStr,
      });

      let data = null;
      try { data = await res.json(); } catch (_) {}

      if (res.status === 409 && data && data.serverDraft) {
        // If local push was empty and user has NOT actively edited on this route, silently adopt remote draft.
        const isActive = scopeKey === getActiveEffectiveScopeKey();
        if (built.isEmpty && (!isActive || (!userEditedCurrentRoute && !isComposerFocused()))) {
          applyRemoteDraft(data.serverDraft, { silent: true });
          return;
        }
        st.conflict = {
          serverDraft: data.serverDraft,
          mergedAttachments: normalizeAttachmentList(data.mergedAttachments || data.serverDraft.attachments || []),
          localText: built.text,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        st.dirty = true;
        renderConflictBanner();
        renderInboxBadgeAndPopover();
        return;
      }

      if (!res.ok || !data) return;

      if (data.status === "superseded_by_sent" && data.draft) {
        if (opts.allowSentRebase !== false && shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, data.draft)) {
          const tombRev = Number(data.draft.rev || 0);
          if (tombRev > st.rev) {
            st.rev = tombRev;
            persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
            savePersistedMeta();
          }
          st.dirty = true;
          setTimeout(() => flushScopeNow(scopeKey, { force: false, allowSentRebase: false, keepalive: false }), 0);
          return;
        }
        // Rule 2: Authoritative sent tombstone! Immediately clear local draft & update rev.
        applyRemoteDraft(data.draft, { forceClearSent: true });
        return;
      }

      if (data.draft) {
        recordSyncedMeta(st, data.draft);
        st.attachments = normalizeAttachmentList(data.draft.attachments || []);
        st.removedAttachmentIds = Array.isArray(data.draft.removedAttachmentIds) ? data.draft.removedAttachmentIds : [];
        st.dirty = false;
        st.conflict = null;

        // Write-through to Antigravity's native localStorage so F5 reload never mounts stale text
        if (!data.draft.deleted && String(data.draft.text || "").trim() !== "") {
          const syncedLk = mapScopeKeyToLocalKey(scopeKey);
          if (syncedLk) {
            const curMap = readLocalDraftsMap();
            const existingMedia = (curMap[syncedLk] && Array.isArray(curMap[syncedLk].media)) ? curMap[syncedLk].media : [];
            const nextEditorState = resolveEditorStateFromDraft(data.draft);
            writeLocalDraftEntry(syncedLk, { editorStateJson: nextEditorState, media: existingMedia });
          }
        }

        if (data.status === "merged") {
          // Rule 3: Server auto-merged (prefix extension or OR-Set attachment union)
          const remoteText = String(data.draft.text || "");
          const isActive = scopeKey === getActiveEffectiveScopeKey();
          if (remoteText !== built.text) {
            if (!isActive || !isComposerFocused()) {
              applyRemoteDraft(data.draft, { silent: true });
            } else {
              // Composer actively focused while server extended text -> non-blocking banner, never yank cursor!
              st.conflict = {
                serverDraft: data.draft,
                mergedAttachments: normalizeAttachmentList(data.draft.attachments || []),
                localText: built.text,
                localAttachments: normalizeAttachmentList(st.attachments),
              };
            }
          }
        }
        renderAllUI();
      }
    } catch (_) {}
  }

  function flushAllDirtyScopes(keepalive) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const toFlush = new Set();
    for (const [k, st] of scopeStates.entries()) {
      if ((st.dirty || pushTimers.has(k)) && !st.conflict) toFlush.add(k);
    }
    for (const k of toFlush) {
      flushScopeNow(k, { keepalive: !!keepalive });
    }
  }

  // ---- Applying Incoming Remote Drafts (Focus Protection + Sent Tombstones) ----

  function normalizeSentAttachmentIds(list) {
    if (!Array.isArray(list)) return [];
    const seen = new Set();
    const out = [];
    for (const raw of list) {
      const id = String(raw || "").trim().toLowerCase();
      if (!/^[0-9a-f]{16}$/.test(id) || seen.has(id)) continue;
      seen.add(id);
      out.push(id);
    }
    out.sort();
    return out;
  }

  function matchesSentTombstone(tombstone, liveText, liveAtts) {
    if (!tombstone || typeof tombstone !== "object") return false;
    const tHash = String(tombstone.sentTextHash || "").trim().toLowerCase();
    const tAtts = new Set(normalizeSentAttachmentIds(tombstone.sentAttachmentIds));
    if (!tHash && tAtts.size === 0) return false;
    const localAttIds = normalizeSentAttachmentIds((liveAtts || []).map((a) => a && a.attachmentId));
    const allAttsInSent = localAttIds.every((id) => tAtts.has(id));
    const trimmed = String(liveText || "").trim();
    if (trimmed !== "") {
      if (!allAttsInSent) return false;
      return Boolean(tHash && (sha256TextPrefix(trimmed) === tHash || sha256TextPrefix(String(liveText || "")) === tHash));
    }
    if (localAttIds.length > 0 && tAtts.size > 0) {
      return allAttsInSent;
    }
    return false;
  }

  function shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, tombstone) {
    if (!scopeKey || !st || !tombstone) return false;
    const isActive = scopeKey === getActiveEffectiveScopeKey();
    if (!isActive || !isComposerFocused() || !userEditedCurrentRoute) return false;
    if (!hasUnsyncedLocalEdits(scopeKey)) return false;
    const live = readLiveEditorSnapshot();
    const liveText = live ? String(live.text || "") : String(st.text || "");
    const trimmed = liveText.trim();
    const liveAtts = normalizeAttachmentList(st.attachments);
    if (!trimmed && liveAtts.length === 0) return false;
    const hasTombFingerprint = Boolean(
      String(tombstone.sentTextHash || "").trim() ||
      (Array.isArray(tombstone.sentAttachmentIds) && tombstone.sentAttachmentIds.length > 0)
    );
    if (hasTombFingerprint) {
      return !matchesSentTombstone(tombstone, liveText, liveAtts);
    }
    const liveHash = sha256TextPrefix(liveText);
    return trimmed !== "" && liveHash !== st.lastSyncedTextHash;
  }

  function hasUnsyncedLocalEdits(scopeKey) {
    const st = getScopeState(scopeKey);
    if (st.dirty || pushTimers.has(scopeKey)) return true;
    const isActive = scopeKey === getActiveEffectiveScopeKey();
    if (isActive && userEditedCurrentRoute && !isProgrammaticHydrating) {
      const live = readLiveEditorSnapshot();
      if (live) {
        const h = sha256TextPrefix(live.text);
        if (live.text.trim() !== "" && h !== st.lastSyncedTextHash) return true;
      }
    }
    return false;
  }

  function applyRemoteDraft(draft, opts = {}) {
    if (!draft || !draft.scopeKey) return;
    if (opts.isInitialBoot) initialBootPullDone = true;
    const scopeKey = String(draft.scopeKey);
    const st = getScopeState(scopeKey);
    const incomingRev = Number(draft.rev || 0);
    if (!opts.force && !opts.forceClearSent && incomingRev > 0 && incomingRev < st.rev) {
      return;
    }

    const isActive = scopeKey === getActiveEffectiveScopeKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (isActive ? getActiveLocalKey() : null);
    const isFromSelf = Boolean(draft.updatedByDeviceId && draft.updatedByDeviceId === DEVICE_ID);
    const incomingHasAtts = Array.isArray(draft.attachments) && draft.attachments.length > 0;
    const needsInitialHydration = Boolean(
      opts.isInitialBoot &&
      !userEditedCurrentRoute &&
      !st.dirty &&
      (st.text === "" || (incomingHasAtts && (!Array.isArray(st.attachments) || st.attachments.length === 0)))
    );

    // Self-echo guard: a device must NEVER pop a conflict banner against its own saves,
    // EXCEPT on initial boot hydration when in-memory state is still empty (e.g. after F5 reload)!
    if (isFromSelf && !needsInitialHydration && !opts.force && !opts.userInitiated && !(draft.deleted && draft.deletedReason === "sent")) {
      if (incomingRev > 0 && incomingRev <= st.rev) {
        if (!st.serverDraft) st.serverDraft = draft;
        return;
      }
      if (isActive && (st.dirty || pushTimers.has(scopeKey) || userEditedCurrentRoute || isComposerFocused())) {
        if (incomingRev > st.rev) {
          st.rev = incomingRev;
          persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
          savePersistedMeta();
        }
        return;
      }
    }

    // Case 1: Deleted / Sent Tombstone
    if (draft.deleted) {
      const isSent = draft.deletedReason === "sent" || opts.forceClearSent;
      if (isSent && !opts.force && !opts.forceClearSent && !opts.userInitiated && shouldPreserveActivelyTypedDraftAgainstSent(scopeKey, st, draft)) {
        const tombRev = Number(draft.rev || 0);
        if (tombRev > st.rev) {
          st.rev = tombRev;
          persistedRevs[scopeKey] = { ...(persistedRevs[scopeKey] || {}), rev: st.rev };
          savePersistedMeta();
        }
        st.dirty = true;
        setTimeout(() => flushScopeNow(scopeKey, { force: false, allowSentRebase: false, keepalive: false }), 0);
        return;
      }
      if (!isSent && !opts.force && !opts.userInitiated && (st.conflict || (isActive && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)))) {
        // Focus & conflict protection: remote cleared while user is typing or has an unresolved conflict -> keep non-blocking conflict banner!
        const live = isActive ? readLiveEditorSnapshot() : null;
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: normalizeAttachmentList(st.attachments),
          localText: live ? live.text : (st.conflict ? st.conflict.localText : st.text),
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
        return;
      }

      cancelPushScope(scopeKey);
      pendingWsSendByScope.delete(scopeKey);
      recordSyncedMeta(st, draft);
      st.text = "";
      st.richText = null;
      st.attachments = [];
      st.removedAttachmentIds = [];
      st.dirty = false;
      st.conflict = null;
      nativeDisplayedIdsByScope.delete(scopeKey);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);

      if (localKey) {
        writeLocalDraftEntry(localKey, null);
        if (resumedScopeByLocalKey.get(localKey) === scopeKey) {
          resumedScopeByLocalKey.delete(localKey);
        }
      }
      if (isActive) {
        applyTextToLiveEditor("", { userInitiated: isSent });
        lastLiveEditorSnap = { scopeKey, text: "", editorStateJson: buildLexicalEditorStateFromText(""), at: Date.now() };
      }
      renderAllUI();
      return;
    }

    // Case 2: Non-deleted remote draft update
    const remoteText = String(draft.text || "");
    const remoteHash = draft.textHash || sha256TextPrefix(remoteText);
    const remoteAtts = normalizeAttachmentList(draft.attachments || []);

    // Check current local text for comparison
    let currentLocalText = st.text || "";
    if (isActive && (!isInRouteStorageGrace() || userEditedCurrentRoute)) {
      const live = readLiveEditorSnapshot();
      if (live) currentLocalText = live.text;
    } else if (localKey) {
      const map = readLocalDraftsMap();
      if (map[localKey] && isValidLexicalEditorState(map[localKey].editorStateJson)) {
        currentLocalText = extractPlainTextFromLexical(map[localKey].editorStateJson);
      }
    }
    const currentLocalHash = sha256TextPrefix(currentLocalText);
    const textChanged = remoteHash !== currentLocalHash;
    const attsChanged = attachmentsSignature(remoteAtts) !== attachmentsSignature(st.attachments);

    // Preserve any ALREADY unresolved conflict banner until user clicks an action, it converges, or a sent tombstone clears it!
    if (st.conflict && !opts.force && !opts.userInitiated) {
      if (!textChanged && !attsChanged) {
        st.conflict = null;
        recordSyncedMeta(st, draft);
        st.dirty = false;
        renderAllUI();
        return;
      }
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText || st.conflict.localText || st.text,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Focus protection when composer IS actively focused with real unsynced local edits
    if (!opts.silent && !opts.userInitiated && isActive && textChanged && isComposerFocused() && hasUnsyncedLocalEdits(scopeKey)) {
      st.conflict = {
        serverDraft: draft,
        mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
        localText: currentLocalText,
        localAttachments: normalizeAttachmentList(st.attachments),
      };
      renderConflictBanner();
      renderInboxBadgeAndPopover();
      return;
    }

    // Also protect offline local edits on initial boot for non-empty diverging text
    if (opts.isInitialBoot && textChanged && currentLocalText.trim() !== "" && currentLocalHash !== st.lastSyncedTextHash) {
      if (isActive) {
        st.conflict = {
          serverDraft: draft,
          mergedAttachments: mergeAttachmentsORSet(remoteAtts, draft.removedAttachmentIds, st.attachments, st.removedAttachmentIds),
          localText: currentLocalText,
          localAttachments: normalizeAttachmentList(st.attachments),
        };
        renderConflictBanner();
      } else {
        // Trigger 4-rule PUT with stored baseRev so server auto-merges or flags 409 cleanly
        st.dirty = true;
        flushScopeNow(scopeKey, { keepalive: false });
      }
      renderInboxBadgeAndPopover();
      return;
    }

    // Safe to apply silently!
    cancelPushScope(scopeKey);
    recordSyncedMeta(st, draft);
    st.text = remoteText;
    st.richText = draft.richText || null;
    st.attachments = remoteAtts;
    st.removedAttachmentIds = Array.isArray(draft.removedAttachmentIds) ? draft.removedAttachmentIds : [];
    st.dirty = false;
    st.conflict = null;

    const editorStateJson = resolveEditorStateFromDraft(draft);
    if (localKey) {
      if (remoteText.trim() === "" && remoteAtts.length === 0) {
        writeLocalDraftEntry(localKey, null);
      } else {
        const curMap = readLocalDraftsMap();
        const existingMedia = (curMap[localKey] && Array.isArray(curMap[localKey].media)) ? curMap[localKey].media : [];
        writeLocalDraftEntry(localKey, { editorStateJson, media: existingMedia });
      }
    }

    if (isActive && (textChanged || (remoteText.trim() !== "" && (readLiveEditorSnapshot()?.text || "").trim() === ""))) {
      applyTextToLiveEditor(remoteText, {
        editorStateJson,
        userInitiated: !!opts.userInitiated,
        keepFocus: !!opts.keepFocus || isComposerFocused(),
      });
    }
    renderAllUI();
  }

  // ---- Pull / Incremental Sync ----

  let pullInFlight = false;
  let pullQueued = false;

  async function pullDraftsFromGateway(opts = {}) {
    if (pullInFlight) {
      pullQueued = true;
      return;
    }
    pullInFlight = true;
    try {
      const isInitial = !!opts.initial;
      let url = DRAFTS_ENDPOINT;
      if (isInitial) {
        url = DRAFTS_ENDPOINT + "?includeDeleted=1";
      } else if (opts.scopeKey) {
        url = DRAFTS_ENDPOINT + "?scopeKey=" + encodeURIComponent(opts.scopeKey);
      } else if (lastGlobalRev > 0) {
        url = DRAFTS_ENDPOINT + "?sinceRev=" + encodeURIComponent(String(lastGlobalRev));
      } else {
        url = DRAFTS_ENDPOINT + "?includeDeleted=1";
      }

      const res = await nativeFetch(url, { credentials: "same-origin" });
      if (!res.ok) return;
      const data = await res.json();
      if (!data || typeof data !== "object") return;

      // ONLY advance list watermark lastGlobalRev on a full or ?sinceRev= list fetch (never single-scope ?scopeKey=).
      const isListFetch = !opts.scopeKey;
      const serverScopes = new Set();
      if (data.draft && data.draft.scopeKey) {
        serverScopes.add(data.draft.scopeKey);
        applyRemoteDraft(data.draft, { isInitialBoot: isInitial });
      } else if (isPlainObject(data.drafts)) {
        for (const d of Object.values(data.drafts)) {
          if (!d || !d.scopeKey) continue;
          serverScopes.add(d.scopeKey);
          applyRemoteDraft(d, { isInitialBoot: isInitial });
        }
      }

      if (isListFetch && typeof data.globalRev === "number") {
        if (data.globalRev < lastGlobalRev) {
          // Gateway store was reset -> trigger one full re-pull
          lastGlobalRev = 0;
          savePersistedMeta();
          pullQueued = true;
        } else if (data.globalRev > lastGlobalRev) {
          lastGlobalRev = data.globalRev;
          savePersistedMeta();
        }
      }

      // On initial boot, push any non-empty local drafts that the server doesn't know about yet!
      if (isInitial) {
        const localMap = readLocalDraftsMap();
        for (const [lk, entry] of Object.entries(localMap)) {
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || serverScopes.has(sk)) continue;
          const txt = extractPlainTextFromLexical(entry && entry.editorStateJson);
          const hasMedia = entry && Array.isArray(entry.media) && entry.media.length > 0;
          if (txt.trim() !== "" || hasMedia) {
            const st = getScopeState(sk);
            st.text = txt;
            st.dirty = true;
            if (hasMedia) {
              processInlineMediaArray(sk, entry.media, lk === getActiveLocalKey());
            }
            flushScopeNow(sk, { keepalive: false });
          }
        }
      }

      renderAllUI();
    } catch (_) {
    } finally {
      if (opts && opts.initial) {
        initialBootPullDone = true;
        for (const delayMs of [250, 700, 1400]) {
          setTimeout(() => {
            attachLexicalUpdateListenerIfNeeded();
            hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
            renderAllUI();
          }, delayMs);
        }
      }
      pullInFlight = false;
      if (pullQueued) {
        pullQueued = false;
        pullDraftsFromGateway({ initial: false });
      }
    }
  }

  async function deleteRemoteDraft(scopeKey) {
    if (!scopeKey) return;
    const st = getScopeState(scopeKey);
    cancelPushScope(scopeKey);
    const params = new URLSearchParams({
      scopeKey,
      reason: "deleted",
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      force: "1",
    });
    try {
      const res = await nativeFetch(`${DRAFTS_ENDPOINT}?${params.toString()}`, {
        method: "DELETE",
        credentials: "same-origin",
      });
      if (res.ok) {
        const data = await res.json();
        if (data && data.draft) {
          applyRemoteDraft(data.draft, { silent: true, force: true });
          return;
        }
      }
    } catch (_) {}
    // Optimistically mark deleted locally
    st.deleted = true;
    st.deletedReason = "deleted";
    st.text = "";
    st.attachments = [];
    st.conflict = null;
    st.dirty = false;
    const lk = mapScopeKeyToLocalKey(scopeKey);
    if (lk) writeLocalDraftEntry(lk, null);
    renderAllUI();
  }

  // ---- Resume Remote Draft into Current Composer ----

  function resumeRemoteDraftIntoComposer(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || st.deleted) return;
    const activeLk = getActiveLocalKey();
    const prevScope = getActiveEffectiveScopeKey();

    // Flush any unsaved edits on the previous scope first so nothing is lost
    if (prevScope && prevScope !== scopeKey) {
      const prevSt = getScopeState(prevScope);
      if (prevSt.dirty || pushTimers.has(prevScope)) {
        flushScopeNow(prevScope, { keepalive: false });
      }
    }

    // Bind draftScopeKey when resuming a session:* or different new:* scope
    const naturalScope = mapLocalKeyToScopeKey(activeLk);
    if (scopeKey !== naturalScope && (scopeKey.startsWith("session:") || scopeKey.startsWith("new:"))) {
      resumedScopeByLocalKey.set(activeLk, scopeKey);
    } else if (scopeKey === naturalScope) {
      resumedScopeByLocalKey.delete(activeLk);
    }

    const draftObj = st.serverDraft || {
      scopeKey,
      text: st.text,
      textHash: sha256TextPrefix(st.text || ""),
      richText: st.richText,
      attachments: st.attachments,
    };
    const editorStateJson = resolveEditorStateFromDraft(draftObj);
    const plainText = String(draftObj.text || "");

    // If resuming a conv:* draft into a DIFFERENT conversation, copy its text + attachments into current scope
    if (scopeKey.startsWith("conv:") && scopeKey !== naturalScope) {
      const targetSt = getScopeState(naturalScope);
      targetSt.text = plainText;
      targetSt.attachments = mergeAttachmentsORSet(targetSt.attachments, [], st.attachments, []);
      targetSt.dirty = true;
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
      schedulePushScope(naturalScope);
    } else {
      // Same scope OR bound session:*/new:* scope
      nativeDisplayedIdsByScope.delete(scopeKey);
      writeLocalDraftEntry(activeLk, { editorStateJson, media: [] });
      applyTextToLiveEditor(plainText, { editorStateJson, userInitiated: true, keepFocus: true });
    }

    inboxPopoverOpen = false;
    renderAllUI();
  }

  // ---- Conflict Banner Resolution Actions ----

  function resolveConflictUseRemote(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    st.conflict = null;
    applyRemoteDraft(remote, { silent: true, userInitiated: true, keepFocus: true, force: true });
  }

  function resolveConflictKeepLocal(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const baseRev = Number(st.conflict.serverDraft.rev || st.rev || 0);
    st.conflict = null;
    st.dirty = true;
    renderConflictBanner();
    flushScopeNow(scopeKey, { baseRev, force: true, keepalive: false });
  }

  function resolveConflictMergeBoth(scopeKey) {
    const st = scopeStates.get(scopeKey);
    if (!st || !st.conflict || !st.conflict.serverDraft) return;
    const remote = st.conflict.serverDraft;
    const baseRev = Number(remote.rev || st.rev || 0);
    const live = scopeKey === getActiveEffectiveScopeKey() ? readLiveEditorSnapshot() : null;
    const localText = String(live ? live.text : (st.conflict.localText || st.text || ""));
    const remoteText = String(remote.text || "");

    let mergedText = "";
    if (!localText.trim()) mergedText = remoteText;
    else if (!remoteText.trim()) mergedText = localText;
    else if (localText.trim() === remoteText.trim()) mergedText = localText;
    else mergedText = localText.trim() + CONFLICT_MERGE_DIVIDER + remoteText.trim();

    const mergedAtts = mergeAttachmentsORSet(
      remote.attachments || [],
      remote.removedAttachmentIds || [],
      st.conflict.mergedAttachments && st.conflict.mergedAttachments.length > 0 ? st.conflict.mergedAttachments : st.attachments,
      st.removedAttachmentIds || []
    );

    const editorStateJson = buildLexicalEditorStateFromText(mergedText);
    st.conflict = null;
    st.text = mergedText;
    st.attachments = mergedAtts;
    st.dirty = true;

    const activeLk = getActiveLocalKey();
    const localKey = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? activeLk : null);
    if (localKey) {
      writeLocalDraftEntry(localKey, { editorStateJson, media: [] });
    }
    if (scopeKey === getActiveEffectiveScopeKey()) {
      applyTextToLiveEditor(mergedText, { editorStateJson, userInitiated: true, keepFocus: true });
    }
    renderAllUI();
    flushScopeNow(scopeKey, {
      baseRev,
      force: true,
      overrideText: mergedText,
      overrideEditorState: editorStateJson,
      overrideAttachments: mergedAtts,
      keepalive: false,
    });
  }

  // ---- SendUserCascadeMessage window.fetch Interceptor ----

  const nativeFetch = window.fetch.bind(window);
  const SEND_MSG_RE = /\/exa\.language_server_pb\.[^/]+\/SendUserCascadeMessage(?:\?|$)/;

  function collectEmbeddedAttachmentInfo(rawObj) {
    const embeddedIds = new Set();
    const embeddedShas = new Set();

    const scanText = (txt) => {
      if (typeof txt !== "string" || !txt) return;
      const re = /\b([0-9a-f]{16})-/gi;
      let m;
      while ((m = re.exec(txt)) !== null) embeddedIds.add(m[1].toLowerCase());
    };
    scanText(rawObj.text);
    if (Array.isArray(rawObj.items)) {
      for (const it of rawObj.items) {
        if (it && typeof it.text === "string") scanText(it.text);
      }
    }
    if (Array.isArray(rawObj.attachments)) {
      for (const it of rawObj.attachments) {
        const id = typeof it === "string" ? it : (it && it.id);
        if (typeof id === "string" && id.trim()) embeddedIds.add(id.trim().toLowerCase());
      }
    }
    const scanMedia = (arr, field) => {
      if (!Array.isArray(arr)) return;
      for (const item of arr) {
        if (!item || typeof item !== "object") continue;
        if (typeof item.uri === "string") scanText(item.uri);
        const b64 = item[field];
        if (typeof b64 === "string" && b64.length > 0) {
          const bytes = decodeBase64ToBytes(b64);
          if (bytes && bytes.length > 0) {
            const sha = sha256Hex(bytes);
            embeddedShas.add(sha);
            embeddedIds.add(sha.slice(0, 16));
          }
        }
      }
    };
    scanMedia(rawObj.media, "inlineData");
    scanMedia(rawObj.images, "base64Data");
    return { embeddedIds, embeddedShas };
  }

  async function readFetchBodyText(input, init) {
    const isReq = typeof Request !== "undefined" && input instanceof Request;
    const body = init && init.body !== undefined ? init.body : null;
    if (body === null) {
      if (!isReq) return null;
      try { return await input.clone().text(); } catch (_) { return null; }
    }
    if (typeof body === "string") return body;
    if (body instanceof ArrayBuffer || ArrayBuffer.isView(body)) {
      try { return new TextDecoder().decode(body); } catch (_) { return null; }
    }
    if (typeof Blob !== "undefined" && body instanceof Blob) {
      try { return await body.text(); } catch (_) { return null; }
    }
    return null;
  }

  window.fetch = async function (input, init) {
    try {
      const isReq = typeof Request !== "undefined" && input instanceof Request;
      const rawUrl = typeof input === "string" ? input : (isReq ? input.url : String(input || ""));
      const method = String((init && init.method) || (isReq && input.method) || "GET").toUpperCase();
      if (method === "POST" && SEND_MSG_RE.test(rawUrl)) {
        const bodyText = await readFetchBodyText(input, init);
        if (bodyText && bodyText.trim().startsWith("{")) {
          let payload = null;
          try { payload = JSON.parse(bodyText); } catch (_) { payload = null; }
          if (isPlainObject(payload) && typeof payload.cascadeId === "string" && payload.cascadeId.trim()) {
            const targetCid = payload.cascadeId.trim();
            const convScope = "conv:" + targetCid;
            const activeLk = getActiveLocalKey();
            const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
            const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
            const isSendingFromHome = !getActiveCascadeId() && (activeNaturalScope === "new:home" || activeNaturalScope.startsWith("new:project:"));

            // Candidate scopes whose roaming attachments belong to this message
            const candidateScopes = [];
            if (resumedScope) candidateScopes.push(resumedScope);
            candidateScopes.push(convScope);
            if (isSendingFromHome && activeNaturalScope && !candidateScopes.includes(activeNaturalScope)) {
              candidateScopes.push(activeNaturalScope);
            }

            const { embeddedIds, embeddedShas } = collectEmbeddedAttachmentInfo(payload);
            const toAttach = [];
            const seenAttach = new Set();
            for (const sk of candidateScopes) {
              const st = scopeStates.get(sk);
              if (!st || st.deleted || !Array.isArray(st.attachments) || st.attachments.length === 0) continue;
              for (const a of st.attachments) {
                const id = String(a.attachmentId || "").toLowerCase();
                const sha = String(a.sha256 || "").toLowerCase();
                if (!id || seenAttach.has(id)) continue;
                if (embeddedIds.has(id) || (sha && embeddedShas.has(sha))) continue;
                seenAttach.add(id);
                toAttach.push({ id });
              }
            }

            const extraDraftScopeKey = resumedScope || (isSendingFromHome ? activeNaturalScope : "");
            let modified = false;
            if (toAttach.length > 0) {
              const existing = Array.isArray(payload.attachments) ? payload.attachments : [];
              const remainingSlots = Math.max(0, MAX_ATTACHMENTS_PER_MSG - existing.length);
              if (remainingSlots > 0) {
                payload.attachments = [...existing, ...toAttach.slice(0, remainingSlots)];
                modified = true;
              }
            }
            if (extraDraftScopeKey) {
              payload.draftScopeKey = extraDraftScopeKey;
              // Ensure Gateway applyAttachmentsToMessage sets attachmentsApplied=true so
              // draftScopeKey & attachments are both stripped cleanly before upstream forwarding.
              if (!Array.isArray(payload.attachments)) {
                payload.attachments = [];
              }
              modified = true;
            }

            let fetchPromise;
            if (modified) {
              const nextBody = JSON.stringify(payload);
              const hdrs = new Headers((init && init.headers) || (isReq ? input.headers : undefined));
              hdrs.delete("content-length");
              if (!hdrs.has("content-type")) hdrs.set("content-type", "application/json");
              const nextInit = Object.assign({}, init || {}, {
                method: "POST",
                headers: hdrs,
                body: nextBody,
              });
              if (isReq && (!init || !init.credentials)) {
                nextInit.credentials = input.credentials;
              }
              if (isReq && (!init || !init.signal) && input.signal) {
                nextInit.signal = input.signal;
              }
              fetchPromise = nativeFetch(rawUrl, nextInit);
            } else {
              fetchPromise = nativeFetch.apply(window, arguments);
            }

            return fetchPromise.then((res) => {
              if (res && res.ok) {
                markScopesSentLocally(candidateScopes, activeLk, resumedScope, isSendingFromHome, false);
              }
              return res;
            });
          }
        } else {
          // Binary Protobuf SendUserCascadeMessage (Desktop Web native ConnectRPC transport):
          // Extract UUID cascadeId from body prefix or active URL, clear drafts locally AND send authoritative sent tombstone!
          const activeLk = getActiveLocalKey();
          const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
          const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
          const isSendingFromHome = !getActiveCascadeId() && (activeNaturalScope === "new:home" || activeNaturalScope.startsWith("new:project:"));
          const headSlice = typeof bodyText === "string" ? bodyText.slice(0, MAX_WS_SCAN_BYTES) : "";
          const cidFieldMatch = headSlice.match(/"cascadeId"\s*:\s*"([^"]+)"/);
          const uuidMatch = cidFieldMatch ? null : headSlice.match(/[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}/);
          const targetCid = (cidFieldMatch && cidFieldMatch[1]) || (uuidMatch && uuidMatch[0]) || getActiveCascadeId();
          const candidateScopes = [];
          if (resumedScope) candidateScopes.push(resumedScope);
          if (targetCid) candidateScopes.push("conv:" + targetCid);
          if (isSendingFromHome && activeNaturalScope && !candidateScopes.includes(activeNaturalScope)) {
            candidateScopes.push(activeNaturalScope);
          }
          return nativeFetch.apply(window, arguments).then((res) => {
            if (res && res.ok && candidateScopes.length > 0) {
              markScopesSentLocally(candidateScopes, activeLk, resumedScope, isSendingFromHome, true);
            }
            return res;
          });
        }
      }
    } catch (_) {}
    return nativeFetch.apply(window, arguments);
  };

  function markScopesSentLocally(candidateScopes, activeLk, resumedScope, isSendingFromHome, sendDeleteFallback) {
    for (const sk of candidateScopes) {
      cancelPushScope(sk);
      const st = scopeStates.get(sk);
      if (st) {
        st.text = "";
        st.richText = null;
        st.attachments = [];
        st.removedAttachmentIds = [];
        st.dirty = false;
        st.conflict = null;
        st.deleted = true;
        st.deletedReason = "sent";
        st.lastSyncedTextHash = sha256TextPrefix("");
        st.lastSyncedAttSig = "";
      }
      nativeDisplayedIdsByScope.delete(sk);
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== sk);
      lastAppliedToEditorByScope.delete(sk);
      pendingWsSendByScope.delete(sk);
      if (sendDeleteFallback) {
        const qs = new URLSearchParams({
          scopeKey: sk,
          reason: "sent",
          deviceId: DEVICE_ID,
          deviceLabel: DEVICE_LABEL,
          force: "1",
        });
        nativeFetch(`${DRAFTS_ENDPOINT}?${qs.toString()}`, {
          method: "DELETE",
          credentials: "same-origin",
          keepalive: true,
        }).catch(() => {});
      }
    }
    if (resumedScope) resumedScopeByLocalKey.delete(activeLk);
    if (isSendingFromHome) writeLocalDraftEntry("__home__", null);
    userEditedCurrentRoute = false;
    renderAllUI();
  }

  // Also intercept /connect-websocket SendUserCascadeMessage frames so Desktop Web cancels
  // any pending debounce push while the send is in flight, WITHOUT prematurely wiping local draft
  // before server confirmation (Gateway WS drafts_changed sent tombstone confirms and clears).
  try {
    if (typeof WebSocket !== "undefined" && WebSocket.prototype && typeof WebSocket.prototype.send === "function") {
      const origWSSend = WebSocket.prototype.send;
      const sendMarkerBytes = utf8Bytes("SendUserCascadeMessage");
      const bytesContainSendMarker = (u8) => {
        if (!u8 || u8.length < sendMarkerBytes.length) return false;
        outer: for (let i = 0; i <= u8.length - sendMarkerBytes.length; i++) {
          for (let j = 0; j < sendMarkerBytes.length; j++) {
            if (u8[i + j] !== sendMarkerBytes[j]) continue outer;
          }
          return true;
        }
        return false;
      };
      const containsSendMarkerSync = (data) => {
        if (typeof data === "string") return data.slice(0, MAX_WS_SCAN_BYTES).includes("SendUserCascadeMessage");
        let u8 = null;
        if (data instanceof ArrayBuffer) u8 = new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
        else if (ArrayBuffer.isView(data)) u8 = new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES));
        return bytesContainSendMarker(u8);
      };
      const extractWsCascadeId = (data) => {
        try {
          let head = "";
          if (typeof data === "string") head = data.slice(0, MAX_WS_SCAN_BYTES);
          else if (data instanceof ArrayBuffer) head = new TextDecoder().decode(new Uint8Array(data, 0, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
          else if (ArrayBuffer.isView(data)) head = new TextDecoder().decode(new Uint8Array(data.buffer, data.byteOffset, Math.min(data.byteLength, MAX_WS_SCAN_BYTES)));
          if (!head) return "";
          const m = head.match(/"cascadeId"\s*:\s*"([^"]+)"/) || head.match(/"cascade_id"\s*:\s*"([^"]+)"/);
          return (m && m[1]) ? m[1].trim() : "";
        } catch (_) {
          return "";
        }
      };
      const onWsSendDetected = (explicitCid) => {
        const activeLk = getActiveLocalKey();
        const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
        const activeNaturalScope = mapLocalKeyToScopeKey(activeLk);
        const activeCid = explicitCid || getActiveCascadeId();
        const isSendingFromHome = !getActiveCascadeId() && (activeNaturalScope === "new:home" || activeNaturalScope.startsWith("new:project:"));
        const scopes = [];
        if (resumedScope) scopes.push(resumedScope);
        if (activeCid) scopes.push("conv:" + activeCid);
        if (isSendingFromHome && activeNaturalScope && !scopes.includes(activeNaturalScope)) scopes.push(activeNaturalScope);
        const until = Date.now() + 6000;
        for (const sk of scopes) {
          cancelPushScope(sk);
          pendingWsSendByScope.set(sk, until);
        }
        // Immediately hide roaming attachment bar during the ~20ms in-flight WS send so it never
        // flashes when Antigravity unmounts native attachment chips right before Gateway tombstone arrives.
        renderAttachmentsBar();
        // Schedule a lightweight confirmation pull if WS tombstone has not arrived after 1.5s,
        // and clean up / re-reconcile after the 6s window expires (e.g. if upstream rejected the send).
        if (scopes.length > 0) {
          setTimeout(() => {
            for (const sk of scopes) {
              if (pendingWsSendByScope.has(sk)) {
                pullDraftsFromGateway({ scopeKey: sk });
              }
            }
          }, 1500);
          setTimeout(() => {
            let changed = false;
            for (const sk of scopes) {
              if ((pendingWsSendByScope.get(sk) || 0) <= Date.now()) {
                pendingWsSendByScope.delete(sk);
                changed = true;
              }
            }
            if (changed) {
              checkTrackedNativeRemovals();
              renderAttachmentsBar();
            }
          }, 6100);
        }
      };
      WebSocket.prototype.send = function (data) {
        try {
          if (typeof this.url === "string" && this.url.includes("/connect-websocket")) {
            if (typeof Blob !== "undefined" && data instanceof Blob) {
              data.slice(0, MAX_WS_SCAN_BYTES).arrayBuffer().then((buf) => {
                const u8 = new Uint8Array(buf);
                if (bytesContainSendMarker(u8)) {
                  onWsSendDetected(extractWsCascadeId(u8));
                }
              }).catch(() => {});
            } else if (containsSendMarkerSync(data)) {
              onWsSendDetected(extractWsCascadeId(data));
            }
          }
        } catch (_) {}
        return origWSSend.apply(this, arguments);
      };
    }
  } catch (_) {}

  // ---- Hook localStorage["conversation-input-drafts"] Writes ----

  function handleLocalStorageDraftsMutation(nextRawStr) {
    let nextMap = {};
    if (typeof nextRawStr === "string" && nextRawStr.trim()) {
      try {
        const parsed = JSON.parse(nextRawStr);
        if (isPlainObject(parsed)) nextMap = parsed;
      } catch (_) {
        return;
      }
    }
    const prevMap = lastLocalStorageSnapshot || {};
    lastLocalStorageSnapshot = nextMap;

    const touchedKeys = new Set([...Object.keys(prevMap), ...Object.keys(nextMap)]);
    const activeLk = getActiveLocalKey();
    for (const lk of touchedKeys) {
      const prevStr = prevMap[lk] ? JSON.stringify(prevMap[lk]) : null;
      const nextStr = nextMap[lk] ? JSON.stringify(nextMap[lk]) : null;
      if (prevStr === nextStr) continue;

      const sk = (lk === activeLk && resumedScopeByLocalKey.get(activeLk))
        ? resumedScopeByLocalKey.get(activeLk)
        : mapLocalKeyToScopeKey(lk);
      if (!sk) continue;

      // Skip localStorage echoes while a WS send is in flight awaiting server confirmation
      const wsSendUntil = pendingWsSendByScope.get(sk) || 0;
      if (wsSendUntil > Date.now()) continue;

      const st = getScopeState(sk);
      // Boot hydration barrier: before initial gateway pull completes, ignore Antigravity's
      // native localStorage boot re-writes unless the user actively typed/pasted right now.
      if (!initialBootPullDone && !hasRecentRealUserInput()) continue;
      const nextEntry = nextMap[lk];
      if (!nextEntry) {
        // Ignore Antigravity's native eviction / route-switch cleanup when user is not actively clearing this composer!
        if ((isInRouteStorageGrace() && !userEditedCurrentRoute) || lk !== activeLk || !isComposerFocused()) continue;
        const emptyHash = sha256TextPrefix("");
        if (st.text === "" && st.lastSyncedTextHash === emptyHash) continue;
        // Only clear text; if roaming attachments remain, keep them until explicitly removed or sent!
        st.text = "";
        st.editorStateJson = null;
        st.richText = null;
        st.dirty = true;
        userEditedCurrentRoute = true;
        schedulePushScope(sk);
      } else {
        const txt = extractPlainTextFromLexical(nextEntry.editorStateJson);
        const txtHash = sha256TextPrefix(txt);
        const hasMedia = Array.isArray(nextEntry.media) && nextEntry.media.length > 0;
        if (hasMedia) {
          processInlineMediaArray(sk, nextEntry.media, lk === activeLk);
        }
        if (txtHash === st.lastSyncedTextHash && txt === st.text) continue;
        st.text = txt;
        if (isValidLexicalEditorState(nextEntry.editorStateJson)) {
          st.editorStateJson = nextEntry.editorStateJson;
        }
        st.dirty = true;
        st.deleted = false;
        schedulePushScope(sk);
      }
    }
  }

  if (origStorageSetItem && origStorageRemoveItem) {
    Storage.prototype.setItem = function (k, v) {
      origStorageSetItem.call(this, k, v);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation(String(v));
      }
    };
    Storage.prototype.removeItem = function (k) {
      origStorageRemoveItem.call(this, k);
      if (this === window.localStorage && k === STORAGE_KEY && !applyingRemoteStorage && !isProgrammaticHydrating) {
        handleLocalStorageDraftsMutation("");
      }
    };
  }

  // ---- Real-Time WebSocket (/gateway/events -> drafts_changed) via Shared Singleton Bus ----

  let eventsBus = null;
  let eventsUnsub = null;
  let wsEverConnected = false;

  function ensureSharedEventsBus() {
    if (typeof window.__MGY_GET_EVENTS_BUS__ === "function") {
      return window.__MGY_GET_EVENTS_BUS__();
    }
    let busInstance = null;
    window.__MGY_GET_EVENTS_BUS__ = function() {
      if (busInstance) return busInstance;
      const subscribers = new Set();
      let ws = null;
      let reconnectTimer = null;
      let retryDelay = 2000;

      function scheduleReconnect() {
        if (reconnectTimer || document.hidden || subscribers.size === 0) return;
        const delay = retryDelay;
        retryDelay = Math.min(30000, Math.round(retryDelay * 1.8));
        reconnectTimer = setTimeout(() => {
          reconnectTimer = null;
          if (!document.hidden && subscribers.size > 0) connect();
        }, delay);
      }

      function connect() {
        if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) return;
        if (reconnectTimer) {
          clearTimeout(reconnectTimer);
          reconnectTimer = null;
        }
        try {
          const proto = location.protocol === "https:" ? "wss:" : "ws:";
          const sock = new WebSocket(`${proto}//${location.host}/gateway/events?delta=1`);
          ws = sock;
          sock.onopen = () => {
            retryDelay = 2000;
          };
          sock.onmessage = (ev) => {
            let msg = null;
            try { msg = JSON.parse(ev.data); } catch (_) { return; }
            if (!msg || typeof msg !== "object") return;
            subscribers.forEach((fn) => {
              try { fn(msg); } catch (_) {}
            });
          };
          sock.onclose = () => {
            if (ws === sock) ws = null;
            scheduleReconnect();
          };
          sock.onerror = () => {
            try { sock.close(); } catch (_) {}
          };
        } catch (_) {
          scheduleReconnect();
        }
      }

      document.addEventListener("visibilitychange", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });
      window.addEventListener("online", () => {
        if (!document.hidden && subscribers.size > 0 && (!ws || ws.readyState === WebSocket.CLOSED)) {
          retryDelay = 2000;
          connect();
        }
      });

      busInstance = {
        subscribe(fn) {
          if (typeof fn !== "function") return () => {};
          subscribers.add(fn);
          if (!document.hidden) connect();
          return () => {
            subscribers.delete(fn);
          };
        },
        isOpen() {
          return Boolean(ws && ws.readyState === WebSocket.OPEN);
        },
        reconnect() {
          retryDelay = 2000;
          if (reconnectTimer) {
            clearTimeout(reconnectTimer);
            reconnectTimer = null;
          }
          if (ws && ws.readyState !== WebSocket.OPEN && ws.readyState !== WebSocket.CONNECTING) {
            ws = null;
          }
          connect();
        }
      };
      return busInstance;
    };
    return window.__MGY_GET_EVENTS_BUS__();
  }

  function connectEventsSocket() {
    if (eventsUnsub) return;
    eventsBus = ensureSharedEventsBus();
    if (!eventsBus || typeof eventsBus.subscribe !== "function") return;
    eventsUnsub = eventsBus.subscribe((msg) => {
      if (!msg || typeof msg !== "object") return;
      if (msg.type === "hello") {
        if (wsEverConnected) {
          pullDraftsFromGateway({ initial: false });
        }
        wsEverConnected = true;
        return;
      }
      if (msg.type !== "drafts_changed" || !msg.draft) return;
      const d = msg.draft;
      // Ignore own echo UNLESS it is an authoritative "sent" tombstone
      if (d.updatedByDeviceId && d.updatedByDeviceId === DEVICE_ID && d.deletedReason !== "sent") {
        return;
      }
      if (d.scopeKey) {
        pullDraftsFromGateway({ scopeKey: d.scopeKey });
      } else {
        pullDraftsFromGateway({ initial: false });
      }
    });
  }

  // ---- Route Change & Lifecycle Flush ----

  let lastRouteKey = location.pathname + location.search;
  let lastActiveScopeKey = getActiveEffectiveScopeKey();

  function hydrateActiveRouteIfClean(targetScope) {
    if (!targetScope || targetScope !== getActiveEffectiveScopeKey()) return false;
    if (userEditedCurrentRoute) return true; // stop retrying once user starts typing
    const st = scopeStates.get(targetScope);
    if (!st || st.deleted || st.dirty || st.conflict) return true;
    const wantText = String((st.serverDraft ? st.serverDraft.text : st.text) || "");
    if (wantText.trim() === "") return true;
    const ed = findComposerEditable();
    if (!ed || (ed.tagName !== "TEXTAREA" && !ed.__lexicalEditor)) return false; // wait until Lexical attaches
    const live = readLiveEditorSnapshot();
    if (!live) return false; // composer not mounted yet, keep retrying
    if (live.text.trim() === wantText.trim()) return true;
    if (live.text.trim() === "") {
      const editorStateJson = resolveEditorStateFromDraft(st.serverDraft || { text: wantText, textHash: sha256TextPrefix(wantText), richText: st.richText });
      applyTextToLiveEditor(wantText, {
        editorStateJson,
        userInitiated: false,
        keepFocus: isComposerFocused(),
      });
      renderAllUI();
      return true;
    }
    return true;
  }

  function onRouteChanged() {
    const nextRoute = location.pathname + location.search;
    if (nextRoute === lastRouteKey) return;
    const prevScope = lastActiveScopeKey;
    lastRouteKey = nextRoute;
    const nextScope = getActiveEffectiveScopeKey();
    lastActiveScopeKey = nextScope;

    routeStorageGraceUntil = Date.now() + 350;
    userEditedCurrentRoute = false;
    clearRouteHydrationTimers();

    // Flush previous scope using its ALREADY captured st.text / lastLiveEditorSnap (never read new route DOM!)
    // IMPORTANT: Do NOT delete nativeDisplayedIdsByScope(prevScope) on route switch so returning to prevScope
    // never causes duplicate attachment rendering alongside native Antigravity composer thumbnails.
    if (prevScope && prevScope !== nextScope) {
      trackedNativeAttachments = trackedNativeAttachments.filter((t) => t.scopeKey !== prevScope);
      const prevSt = scopeStates.get(prevScope);
      if (prevSt && !prevSt.conflict && !prevSt.deleted) {
        if (lastLiveEditorSnap && lastLiveEditorSnap.scopeKey === prevScope && lastLiveEditorSnap.text !== prevSt.text) {
          const snapHash = sha256TextPrefix(lastLiveEditorSnap.text);
          if (snapHash !== prevSt.lastSyncedTextHash) {
            prevSt.text = lastLiveEditorSnap.text;
            if (isValidLexicalEditorState(lastLiveEditorSnap.editorStateJson)) {
              prevSt.editorStateJson = lastLiveEditorSnap.editorStateJson;
            }
            prevSt.dirty = true;
          }
        }
        if (prevSt.dirty || pushTimers.has(prevScope)) {
          flushScopeNow(prevScope, {
            keepalive: true,
            overrideText: prevSt.text,
            overrideEditorState: prevSt.editorStateJson,
          });
        }
      }
    }

    // Fetch fresh draft state for newly active conversation so cross-device updates appear immediately.
    if (nextScope) {
      pullDraftsFromGateway({ scopeKey: nextScope });
    }

    // Re-mount UI, bind Lexical listener, and hydrate empty (even auto-focused!) composer across React's mount window.
    for (const delayMs of [60, 220, 520]) {
      const tid = setTimeout(() => {
        attachLexicalUpdateListenerIfNeeded();
        renderAllUI();
        hydrateActiveRouteIfClean(nextScope);
      }, delayMs);
      routeHydrationTimers.push(tid);
    }
  }

  function captureActiveScopeBeforeRouteLeave() {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    const st = scopeStates.get(sk);
    if (!st || st.conflict || st.deleted) return;
    const snap = readLiveEditorSnapshot();
    if (!snap) return;
    const snapHash = sha256TextPrefix(snap.text);
    const hasChangedText = snap.text !== st.text && snapHash !== st.lastSyncedTextHash;
    if (!userEditedCurrentRoute && !st.dirty && !hasChangedText) return;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    lastLiveEditorSnap = { scopeKey: sk, text: snap.text, editorStateJson: snap.editorStateJson, at: Date.now() };
    st.dirty = true;
  }

  try {
    const origPush = history.pushState.bind(history);
    const origReplace = history.replaceState.bind(history);
    history.pushState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origPush.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    history.replaceState = function () {
      captureActiveScopeBeforeRouteLeave();
      const r = origReplace.apply(history, arguments);
      onRouteChanged();
      return r;
    };
    window.addEventListener("popstate", onRouteChanged);
  } catch (_) {}

  // ---- Styles (Apple HIG / Native Antigravity Dark + Light Tokens) ----

  function ensureStyles() {
    if (document.getElementById("mgy-drafts-sync-css")) return;
    const st = document.createElement("style");
    st.id = "mgy-drafts-sync-css";
    st.textContent = `
      :root {
        --mgy-dr-accent: #0066d6;
        --mgy-dr-accent-text: #005bb5;
        --mgy-dr-accent-btn: #0066d6;
        --mgy-dr-accent-soft: rgba(0, 102, 214, 0.10);
        --mgy-dr-warn: #b45309;
        --mgy-dr-warn-bg: rgba(245, 158, 11, 0.10);
        --mgy-dr-warn-border: rgba(217, 119, 6, 0.34);
        --mgy-dr-danger: #c81e1e;
        --mgy-dr-danger-soft: rgba(220, 38, 38, 0.11);
        --mgy-dr-surface: #ffffff;
        --mgy-dr-surface-sub: #f4f4f6;
        --mgy-dr-border: rgba(15, 23, 42, 0.12);
        --mgy-dr-fg: #18181b;
        --mgy-dr-muted: #52525b;
        --mgy-dr-shadow: 0 18px 44px -10px rgba(15, 23, 42, 0.22), 0 2px 8px -2px rgba(15, 23, 42, 0.10);
      }
      :root:has(> body.dark),
      :root:has(> body.dark-theme),
      :root:has(> body.theme-dark),
      body.dark,
      body.dark-theme,
      body.theme-dark,
      html.dark,
      html.dark-theme,
      html.theme-dark,
      html[style*="color-scheme: dark"],
      html[style*="color-scheme:dark"],
      [data-theme="dark"] {
        --mgy-dr-accent: #1d4ed8;
        --mgy-dr-accent-text: #60a5fa;
        --mgy-dr-accent-btn: #1d4ed8;
        --mgy-dr-accent-soft: rgba(59, 130, 246, 0.18);
        --mgy-dr-warn: #fbbf24;
        --mgy-dr-warn-bg: rgba(251, 191, 36, 0.12);
        --mgy-dr-warn-border: rgba(251, 191, 36, 0.35);
        --mgy-dr-danger: #f87171;
        --mgy-dr-danger-soft: rgba(248, 113, 113, 0.16);
        --mgy-dr-surface: #151619;
        --mgy-dr-surface-sub: #222327;
        --mgy-dr-border: rgba(255, 255, 255, 0.12);
        --mgy-dr-fg: #f4f4f5;
        --mgy-dr-muted: #a8a8b2;
        --mgy-dr-shadow: 0 18px 44px -10px rgba(0, 0, 0, 0.58), 0 2px 8px -2px rgba(0, 0, 0, 0.36);
      }

      @keyframes mgyDraftSlideIn {
        from { opacity: 0; transform: translateY(4px); }
        to { opacity: 1; transform: translateY(0); }
      }
      @keyframes mgyDraftPopIn {
        from { opacity: 0; transform: translateY(5px) scale(0.985); }
        to { opacity: 1; transform: translateY(0) scale(1); }
      }

      /* Toolbar / Floating Cross-Device Drafts Trigger */
      #mgy-drafts-inbox-btn {
        display: none;
        align-items: center;
        justify-content: center;
        gap: 5px;
        height: 28px;
        padding: 0 8px;
        border-radius: 8px;
        border: 1px solid transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        font-size: 12px;
        font-weight: 500;
        line-height: 1;
        cursor: pointer;
        white-space: nowrap;
        user-select: none;
        -webkit-app-region: no-drag;
        transition: background-color 120ms ease, color 120ms ease, border-color 120ms ease;
      }
      #mgy-drafts-inbox-btn:hover,
      #mgy-drafts-inbox-btn.active {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
      }
      #mgy-drafts-inbox-btn.floating {
        position: fixed;
        top: 10px;
        right: 16px;
        z-index: 8050;
        background: var(--mgy-dr-surface);
        border-color: var(--mgy-dr-border);
        box-shadow: 0 4px 14px rgba(0, 0, 0, 0.14);
        backdrop-filter: blur(10px);
        -webkit-backdrop-filter: blur(10px);
      }
      .mgy-dr-badge {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        min-width: 16px;
        height: 16px;
        padding: 0 4.5px;
        border-radius: 999px;
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-size: 10.5px;
        font-weight: 600;
        font-variant-numeric: tabular-nums;
      }

      /* Cross-Device Drafts Inbox Popover */
      #mgy-drafts-popover {
        position: fixed;
        z-index: 8120;
        width: 368px;
        max-width: calc(100vw - 24px);
        max-height: min(520px, calc(100vh - 76px));
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        border: 1px solid var(--mgy-dr-border);
        border-radius: 13px;
        box-shadow: var(--mgy-dr-shadow);
        display: none;
        flex-direction: column;
        overflow: hidden;
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        animation: mgyDraftPopIn 140ms cubic-bezier(0.2, 0.8, 0.2, 1);
      }
      .mgy-dr-pop-hdr {
        display: flex;
        align-items: center;
        justify-content: space-between;
        gap: 8px;
        padding: 10px 12px;
        border-bottom: 1px solid var(--mgy-dr-border);
        flex-shrink: 0;
      }
      .mgy-dr-pop-title {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        font-size: 12.5px;
        font-weight: 600;
        color: var(--mgy-dr-fg);
      }
      .mgy-dr-pop-list {
        flex: 1 1 auto;
        min-height: 0;
        overflow-y: auto;
        overscroll-behavior: contain;
        padding: 8px;
        display: flex;
        flex-direction: column;
        gap: 7px;
      }
      .mgy-dr-card {
        border: 1px solid var(--mgy-dr-border);
        border-radius: 10px;
        background: color-mix(in srgb, var(--mgy-dr-surface-sub) 46%, var(--mgy-dr-surface));
        padding: 9px 10px;
        display: flex;
        flex-direction: column;
        gap: 6px;
        transition: border-color 120ms ease, background-color 120ms ease;
      }
      .mgy-dr-card:hover {
        border-color: color-mix(in srgb, var(--mgy-dr-accent) 45%, var(--mgy-dr-border));
      }
      .mgy-dr-card-top {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 11px;
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-pill {
        display: inline-flex;
        align-items: center;
        padding: 1.5px 6px;
        border-radius: 5px;
        font-size: 10px;
        font-weight: 600;
        background: var(--mgy-dr-accent-soft);
        color: var(--mgy-dr-accent-text);
        flex-shrink: 0;
      }
      .mgy-dr-pill.neutral {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-card-text {
        font-size: 12.5px;
        line-height: 1.45;
        color: var(--mgy-dr-fg);
        display: -webkit-box;
        -webkit-line-clamp: 2;
        -webkit-box-orient: vertical;
        overflow: hidden;
        word-break: break-word;
        white-space: pre-wrap;
      }
      .mgy-dr-card-atts {
        display: flex;
        align-items: center;
        gap: 5px;
        flex-wrap: wrap;
      }
      .mgy-dr-mini-thumb {
        width: 28px;
        height: 28px;
        border-radius: 6px;
        object-fit: cover;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
      }
      .mgy-dr-mini-file {
        display: inline-flex;
        align-items: center;
        gap: 4px;
        height: 22px;
        max-width: 140px;
        padding: 0 6px;
        border-radius: 6px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-muted);
        font-size: 10.5px;
      }
      .mgy-dr-card-actions {
        display: flex;
        align-items: center;
        gap: 6px;
        margin-top: 2px;
      }
      .mgy-dr-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        gap: 4px;
        height: 25px;
        padding: 0 9px;
        border-radius: 7px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        font-size: 11.5px;
        font-weight: 500;
        cursor: pointer;
        white-space: nowrap;
        transition: background-color 110ms ease, border-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-btn:hover {
        background: var(--mgy-dr-surface-sub);
        border-color: color-mix(in srgb, var(--mgy-dr-fg) 24%, transparent);
      }
      .mgy-dr-btn.primary {
        border-color: transparent;
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
        font-weight: 600;
      }
      .mgy-dr-btn.primary:hover {
        filter: brightness(1.08);
        background: var(--mgy-dr-accent-btn);
        color: #ffffff;
      }
      .mgy-dr-btn.danger-ghost {
        border-color: transparent;
        background: transparent;
        color: var(--mgy-dr-muted);
        padding: 0 6px;
        margin-left: auto;
      }
      .mgy-dr-btn.danger-ghost:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }
      .mgy-dr-icon-btn {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 24px;
        height: 24px;
        border-radius: 6px;
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        transition: background-color 110ms ease, color 110ms ease;
      }
      .mgy-dr-icon-btn:hover {
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
      }

      /* Roaming Draft Attachments Bar Above Composer */
      #mgy-draft-attachments-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 6px;
        padding: 7px 10px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-border);
        background: color-mix(in srgb, var(--mgy-dr-surface) 92%, var(--mgy-dr-surface-sub));
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        user-select: none;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      .mgy-dr-att-hdr {
        display: flex;
        align-items: center;
        gap: 6px;
        font-size: 11px;
        color: var(--mgy-dr-muted);
      }
      .mgy-dr-att-strip {
        display: flex;
        align-items: center;
        gap: 7px;
        flex-wrap: wrap;
      }
      .mgy-dr-att-img-chip {
        position: relative;
        width: 44px;
        height: 44px;
        border-radius: 8px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        overflow: visible;
        flex: 0 0 auto;
      }
      .mgy-dr-att-img-chip img {
        width: 100%;
        height: 100%;
        border-radius: 7px;
        object-fit: cover;
        cursor: zoom-in;
        display: block;
      }
      .mgy-dr-att-img-rm {
        position: absolute;
        top: -5px;
        right: -5px;
        width: 17px;
        height: 17px;
        border-radius: 999px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface);
        color: var(--mgy-dr-fg);
        display: inline-flex;
        align-items: center;
        justify-content: center;
        cursor: pointer;
        padding: 0;
        box-shadow: 0 1px 4px rgba(0, 0, 0, 0.2);
      }
      .mgy-dr-att-img-rm:hover {
        background: var(--mgy-dr-danger);
        border-color: var(--mgy-dr-danger);
        color: #ffffff;
      }
      .mgy-dr-att-file-chip {
        display: inline-flex;
        align-items: center;
        gap: 6px;
        height: 30px;
        max-width: 220px;
        padding: 0 6px 0 8px;
        border-radius: 8px;
        border: 1px solid var(--mgy-dr-border);
        background: var(--mgy-dr-surface-sub);
        color: var(--mgy-dr-fg);
        font-size: 11.5px;
      }
      .mgy-dr-att-file-name {
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
        min-width: 0;
      }
      .mgy-dr-att-file-size {
        font-size: 10.5px;
        color: var(--mgy-dr-muted);
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm {
        display: inline-flex;
        align-items: center;
        justify-content: center;
        width: 18px;
        height: 18px;
        border-radius: 5px;
        border: none;
        background: transparent;
        color: var(--mgy-dr-muted);
        cursor: pointer;
        padding: 0;
        flex-shrink: 0;
      }
      .mgy-dr-att-file-rm:hover {
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-danger);
      }

      /* Non-Blocking Conflict Resolution Banner Above Composer */
      #mgy-draft-conflict-bar {
        width: 100%;
        display: none;
        flex-direction: column;
        gap: 7px;
        padding: 9px 11px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-warn-border);
        background: var(--mgy-dr-warn-bg);
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        animation: mgyDraftSlideIn 150ms ease-out;
      }
      .mgy-dr-cf-top {
        display: flex;
        align-items: center;
        gap: 7px;
        font-size: 12px;
        font-weight: 600;
      }
      .mgy-dr-cf-preview {
        font-size: 11.5px;
        color: var(--mgy-dr-muted);
        overflow: hidden;
        text-overflow: ellipsis;
        white-space: nowrap;
      }
      .mgy-dr-cf-actions {
        display: flex;
        align-items: center;
        gap: 6px;
        flex-wrap: wrap;
      }

      /* Upload Error Banner */
      #mgy-draft-upload-err {
        width: 100%;
        display: none;
        align-items: center;
        gap: 8px;
        padding: 8px 10px;
        margin-bottom: 6px;
        border-radius: 10px;
        border: 1px solid var(--mgy-dr-danger);
        background: var(--mgy-dr-danger-soft);
        color: var(--mgy-dr-fg);
        font-family: -apple-system, BlinkMacSystemFont, "SF Pro Text", "PingFang SC", sans-serif;
        font-size: 12px;
        line-height: 1.4;
        animation: mgyDraftSlideIn 140ms ease-out;
      }
      #mgy-draft-upload-err.floating {
        position: fixed;
        bottom: 18px;
        right: 18px;
        z-index: 99994;
        width: auto;
        max-width: min(380px, calc(100vw - 36px));
        background: var(--mgy-dr-surface);
        box-shadow: var(--mgy-dr-shadow);
      }

      /* Lightbox Modal for Full Image Preview */
      #mgy-draft-lightbox {
        position: fixed;
        inset: 0;
        z-index: 99996;
        background: rgba(0, 0, 0, 0.76);
        backdrop-filter: blur(8px);
        -webkit-backdrop-filter: blur(8px);
        display: flex;
        flex-direction: column;
        align-items: center;
        justify-content: center;
        padding: 24px;
        gap: 10px;
      }
      #mgy-draft-lightbox img {
        max-width: min(92vw, 1100px);
        max-height: 82vh;
        border-radius: 10px;
        box-shadow: 0 20px 60px rgba(0, 0, 0, 0.55);
      }
    `;
    document.head.appendChild(st);
  }

  // ---- UI Rendering ----

  function findTitlebarActionRow() {
    const tb = document.querySelector('[data-testid="pane-titlebar-toolbar"]');
    return tb ? (tb.querySelector("div.flex.items-center") || tb) : null;
  }

  function getInboxDraftsList() {
    const activeScope = getActiveEffectiveScopeKey();
    const list = [];
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const d = st.serverDraft;
      const text = String((d ? d.text : st.text) || "");
      const atts = normalizeAttachmentList(d ? (d.attachments || []) : st.attachments);
      if (text.trim() === "" && atts.length === 0) continue;

      const sk = st.scopeKey;
      const isSessionOrNew = sk.startsWith("session:") || sk.startsWith("new:");
      const fromOtherDevice = !!(d && d.updatedByDeviceId && d.updatedByDeviceId !== DEVICE_ID);
      const isCurrentActiveEmptyOrDifferent = sk !== activeScope;

      // Include: all session:*, all new:* (except an already-active local-only new:home with no remote edits),
      // and any other-device conv:* drafts!
      if (sk.startsWith("session:")) {
        list.push({ st, draft: d, text, atts, priority: 0 });
      } else if (sk.startsWith("new:")) {
        if (isCurrentActiveEmptyOrDifferent || fromOtherDevice) {
          list.push({ st, draft: d, text, atts, priority: 1 });
        }
      } else if (sk.startsWith("conv:") && fromOtherDevice) {
        list.push({ st, draft: d, text, atts, priority: 2 });
      }
    }
    list.sort((a, b) => {
      if (a.priority !== b.priority) return a.priority - b.priority;
      return (b.st.updatedAtMs || 0) - (a.st.updatedAtMs || 0);
    });
    return list;
  }

  const TRAJECTORIES_ENDPOINT = "/exa.language_server_pb.LanguageServerService/GetAllCascadeTrajectories";
  const REACHABLE_CONVS_TTL_MS = 15000;
  let reachableCascadeIds = null; // null = not yet loaded (fail-open); Set<string> = authoritative snapshot
  let reachableCascadeFetchedAt = 0;
  let reachableCascadeInFlight = false;
  let reachableCascadeEtag = "";

  function hasSidebarConversationNode(cid) {
    if (!cid || typeof document === "undefined" || typeof document.querySelector !== "function") return false;
    try {
      const escaped = (typeof CSS !== "undefined" && typeof CSS.escape === "function")
        ? CSS.escape(cid)
        : cid.replace(/["\\]/g, "\\$&");
      return Boolean(
        document.querySelector(`[data-cascade-id="${escaped}"], a[href="/c/${escaped}"]`)
      );
    } catch (_) {
      return false;
    }
  }

  function canOpenConversation(cid, activeCid) {
    const cleanCid = String(cid || "").trim();
    if (!cleanCid || cleanCid === activeCid) return false;
    if (hasSidebarConversationNode(cleanCid)) return true;
    if (reachableCascadeIds === null) return true;
    return reachableCascadeIds.has(cleanCid);
  }

  async function refreshReachableConversations(force) {
    if (reachableCascadeInFlight) return;
    const now = Date.now();
    if (!force && reachableCascadeIds !== null && now - reachableCascadeFetchedAt < REACHABLE_CONVS_TTL_MS) {
      return;
    }
    reachableCascadeInFlight = true;
    try {
      const headers = {
        "Content-Type": "application/json",
        "Connect-Protocol-Version": "1",
      };
      if (!force && reachableCascadeEtag) {
        headers["If-None-Match"] = reachableCascadeEtag;
      }
      const res = await nativeFetch(TRAJECTORIES_ENDPOINT, {
        method: "POST",
        credentials: "same-origin",
        headers,
        body: "{}",
      });
      if (!res) return;
      if (res.status === 304) {
        reachableCascadeFetchedAt = Date.now();
        return;
      }
      if (!res.ok) return;
      const nextEtag = (res.headers && typeof res.headers.get === "function" && res.headers.get("ETag")) || "";
      if (nextEtag) reachableCascadeEtag = nextEtag;
      const data = await res.json();
      const sums = data && isPlainObject(data.trajectorySummaries) ? data.trajectorySummaries : null;
      if (!sums) return;
      reachableCascadeIds = new Set(Object.keys(sums));
      reachableCascadeFetchedAt = Date.now();
      if (inboxPopoverOpen) {
        renderInboxBadgeAndPopover();
      }
    } catch (_) {
      // Preserve fail-open / previous snapshot on transient errors
    } finally {
      reachableCascadeInFlight = false;
    }
  }

  function navigateToConversation(cid) {
    const cleanCid = String(cid || "").trim();
    if (!cleanCid) return;
    const targetPath = "/c/" + encodeURIComponent(cleanCid);
    if (location.pathname === targetPath) return;
    try {
      if (typeof history !== "undefined" && typeof history.pushState === "function") {
        history.pushState(null, "", targetPath);
        const popEv = (typeof PopStateEvent === "function")
          ? new PopStateEvent("popstate")
          : (typeof Event === "function" ? new Event("popstate") : null);
        if (popEv && typeof window.dispatchEvent === "function") {
          window.dispatchEvent(popEv);
        }
        return;
      }
    } catch (_) {}
    if (typeof location.assign === "function") {
      location.assign(targetPath);
    } else {
      location.href = targetPath;
    }
  }

  function renderInboxBadgeAndPopover() {
    if (!document.body) return;
    ensureStyles();
    const items = getInboxDraftsList();

    let btn = document.getElementById("mgy-drafts-inbox-btn");
    if (!btn) {
      btn = document.createElement("button");
      btn.type = "button";
      btn.id = "mgy-drafts-inbox-btn";
      btn.setAttribute("data-mgy-ai-ui", "1");
      btn.setAttribute("data-mgy-drafts-ui", "1");
      btn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        inboxPopoverOpen = !inboxPopoverOpen;
        if (inboxPopoverOpen) {
          pullDraftsFromGateway({ initial: false });
          refreshReachableConversations(false);
        }
        renderInboxBadgeAndPopover();
      });
    }

    const row = findTitlebarActionRow();
    if (row) {
      btn.classList.remove("floating");
      const turnGroup = document.getElementById("mgy-titlebar-turn-group");
      const targetAnchor = (turnGroup && turnGroup.parentElement === row) ? turnGroup.nextSibling : row.firstChild;
      if (btn.parentElement !== row) {
        row.insertBefore(btn, targetAnchor);
      }
    } else {
      btn.classList.add("floating");
      if (btn.parentElement !== document.body) {
        document.body.appendChild(btn);
      }
    }

    if (items.length === 0) {
      btn.style.display = "none";
      btn.dataset.renderSig = "";
      inboxPopoverOpen = false;
      const pop = document.getElementById("mgy-drafts-popover");
      if (pop) {
        pop.style.display = "none";
        pop.dataset.renderSig = "";
      }
      return;
    }

    btn.style.display = "inline-flex";
    btn.classList.toggle("active", inboxPopoverOpen);
    const btnSig = String(items.length);
    if (btn.dataset.renderSig !== btnSig) {
      btn.dataset.renderSig = btnSig;
      btn.title = `${T.inboxTitle} (${items.length})`;
      btn.innerHTML = `${ICONS.inbox}<span>${esc(T.inboxBtn)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(items.length))}</span>`;
    }

    let pop = document.getElementById("mgy-drafts-popover");
    if (!inboxPopoverOpen) {
      if (pop) pop.style.display = "none";
      return;
    }
    if (!pop) {
      pop = document.createElement("div");
      pop.id = "mgy-drafts-popover";
      pop.setAttribute("data-mgy-ai-ui", "1");
      pop.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) pop.setAttribute("dir", "rtl");
      document.body.appendChild(pop);
    }

    const rect = btn.getBoundingClientRect();
    const popW = Math.min(368, window.innerWidth - 24);
    const left = Math.max(12, Math.min(window.innerWidth - popW - 12, rect.right - popW));
    const top = Math.min(window.innerHeight - 120, rect.bottom + 6);
    pop.style.left = `${left}px`;
    pop.style.top = `${top}px`;
    pop.style.display = "flex";

    const activeCid = getActiveCascadeId();
    const hasOtherConvItem = items.some(({ st }) => st.scopeKey.startsWith("conv:") && st.scopeKey.slice(5) !== activeCid);
    if (hasOtherConvItem && reachableCascadeIds === null) {
      refreshReachableConversations(false);
    }
    const popSig = activeCid + "::" + items.map(({ st, text, atts }) => {
      const targetCid = st.scopeKey.startsWith("conv:") ? st.scopeKey.slice(5) : "";
      const openFlag = (targetCid && canOpenConversation(targetCid, activeCid)) ? "1" : "0";
      return `${st.scopeKey}@${st.rev}@${st.updatedAtMs}@${text.length}@${attachmentsSignature(atts)}@${openFlag}`;
    }).join("||");
    if (pop.dataset.renderSig === popSig) return;
    pop.dataset.renderSig = popSig;
    pop.innerHTML = `
      <div class="mgy-dr-pop-hdr">
        <span class="mgy-dr-pop-title">${ICONS.inbox}<span>${esc(T.inboxTitle)}</span><span class="mgy-dr-badge">${esc(T.inboxCount(items.length))}</span></span>
        <span style="display:inline-flex;align-items:center;gap:2px;">
          <button type="button" class="mgy-dr-icon-btn" data-dr-refresh title="${esc(T.refresh)}">${ICONS.refresh}</button>
          <button type="button" class="mgy-dr-icon-btn" data-dr-close title="${esc(T.close)}">${ICONS.close}</button>
        </span>
      </div>
      <div class="mgy-dr-pop-list">
        ${items.map(({ st, draft, text, atts }) => {
          const sk = st.scopeKey;
          const scopeLabel = sk.startsWith("session:") ? T.scopeSession : (sk.startsWith("new:") ? T.scopeNew : T.scopeConv);
          const devLabel = (draft && draft.updatedByDeviceLabel) || "";
          const rel = fmtRelTime(st.updatedAtMs);
          const subTitle = (draft && (draft.title || draft.workspaceName)) || (sk.startsWith("conv:") ? sk.slice(5, 13) : "");
          const previewText = text.trim() || T.attachmentsOnly;
          const targetCid = sk.startsWith("conv:") ? sk.slice(5) : "";
          const canOpen = Boolean(targetCid) && canOpenConversation(targetCid, activeCid);
          const attHtml = atts.length > 0 ? `
            <div class="mgy-dr-card-atts">
              ${atts.slice(0, 4).map((a) => isImageAttachment(a)
                ? `<img class="mgy-dr-mini-thumb" src="${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb" alt="${esc(a.filename)}" title="${esc(a.filename)}" />`
                : `<span class="mgy-dr-mini-file" title="${esc(a.filename)}">${ICONS.file}<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(a.filename)}</span></span>`
              ).join("")}
              ${atts.length > 4 ? `<span class="mgy-dr-pill neutral">+${atts.length - 4}</span>` : ""}
            </div>` : "";
          return `
            <div class="mgy-dr-card" data-dr-scope="${esc(sk)}">
              <div class="mgy-dr-card-top">
                <span class="mgy-dr-pill">${esc(scopeLabel)}</span>
                ${devLabel ? `<span class="mgy-dr-pill neutral">${esc(devLabel)}</span>` : ""}
                ${subTitle ? `<span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;min-width:0;">${esc(subTitle)}</span>` : ""}
                ${rel ? `<span style="margin-left:auto;flex-shrink:0;">${esc(rel)}</span>` : ""}
              </div>
              <div class="mgy-dr-card-text">${esc(previewText)}</div>
              ${attHtml}
              <div class="mgy-dr-card-actions">
                <button type="button" class="mgy-dr-btn primary" data-dr-resume="${esc(sk)}">${ICONS.arrowDownLeft}<span>${esc(T.resumeBtn)}</span></button>
                ${canOpen ? `<button type="button" class="mgy-dr-btn" data-dr-open="${esc(targetCid)}">${ICONS.external}<span>${esc(T.openConvBtn)}</span></button>` : ""}
                <button type="button" class="mgy-dr-btn danger-ghost" data-dr-delete="${esc(sk)}" title="${esc(T.deleteBtn)}">${ICONS.trash}</button>
              </div>
            </div>
          `;
        }).join("")}
      </div>
    `;

    const refBtn = pop.querySelector("[data-dr-refresh]");
    if (refBtn) refBtn.addEventListener("click", () => {
      pullDraftsFromGateway({ initial: false });
      refreshReachableConversations(true);
    });
    const clsBtn = pop.querySelector("[data-dr-close]");
    if (clsBtn) clsBtn.addEventListener("click", () => { inboxPopoverOpen = false; renderInboxBadgeAndPopover(); });

    pop.querySelectorAll("[data-dr-resume]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-resume");
        if (sk) resumeRemoteDraftIntoComposer(sk);
      });
    });
    pop.querySelectorAll("[data-dr-open]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const cid = b.getAttribute("data-dr-open");
        if (cid) {
          inboxPopoverOpen = false;
          renderInboxBadgeAndPopover();
          navigateToConversation(cid);
        }
      });
    });
    pop.querySelectorAll("[data-dr-delete]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const sk = b.getAttribute("data-dr-delete");
        if (sk) deleteRemoteDraft(sk);
      });
    });
  }

  function findComposerMountAnchor() {
    const inputBox = document.querySelector('[data-testid="agent-input-box"]');
    const cardOuter = document.getElementById("antigravity.agentSidePanelInputBox") || document.querySelector('[data-testid="chat-composer"]');
    if (!cardOuter || !cardOuter.parentElement) return null;
    const mountParent = (inputBox && cardOuter.parentElement === inputBox) ? inputBox : cardOuter.parentElement;
    return { mountParent, cardOuter };
  }

  function hashDataUrlCached(dataUrl) {
    if (typeof dataUrl !== "string" || !dataUrl.startsWith("data:")) return "";
    const key = dataUrl.length + ":" + dataUrl.slice(0, 96) + ":" + dataUrl.slice(-32);
    if (dataUrlShaCache.has(key)) return dataUrlShaCache.get(key);
    const bytes = decodeBase64ToBytes(dataUrl);
    if (!bytes || bytes.length === 0) return "";
    const sha = sha256Hex(bytes);
    if (dataUrlShaCache.size >= 64) {
      const firstKey = dataUrlShaCache.keys().next().value;
      if (firstKey !== undefined) dataUrlShaCache.delete(firstKey);
    }
    dataUrlShaCache.set(key, sha);
    return sha;
  }

  function extractNativeAttachmentInfo(el) {
    const img = el && typeof el.querySelector === "function" ? el.querySelector("img") : null;
    const src = img ? String(img.getAttribute("src") || "") : "";
    const idMatch = src.match(/\/api\/v1\/attachments\/([0-9a-f]{16})/i);
    const explicitId = (
      (el && el.getAttribute && (el.getAttribute("data-attachment-id") || el.getAttribute("data-mgy-att-id"))) ||
      (idMatch ? idMatch[1] : "")
    ).toLowerCase();
    const dataSha = src.startsWith("data:") ? hashDataUrlCached(src) : "";
    const nameCandidates = [];
    const pushName = (v) => {
      const s = String(v || "").trim();
      if (s && !nameCandidates.includes(s)) nameCandidates.push(s);
    };
    if (el && el.getAttribute) {
      pushName(el.getAttribute("title"));
      pushName(el.getAttribute("aria-label"));
    }
    if (img) {
      pushName(img.getAttribute("alt"));
      pushName(img.getAttribute("title"));
    }
    if (el && el.textContent) {
      const txt = String(el.textContent).replace(/\s+/g, " ").trim();
      if (txt && txt.length <= 160) pushName(txt);
    }
    return { el, explicitId, dataSha, nameCandidates, isImage: Boolean(img) };
  }

  function collectLocalStorageMediaShas(localKey) {
    const shas = new Set();
    if (!localKey) return shas;
    try {
      const map = readLocalDraftsMap();
      const entry = map[localKey];
      if (!entry || !Array.isArray(entry.media)) return shas;
      for (const m of entry.media) {
        if (!m || typeof m !== "object") continue;
        const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
        if (typeof rawB64 === "string" && rawB64.length > 0) {
          const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
          if (sha) shas.add(sha);
        }
      }
    } catch (_) {}
    return shas;
  }

  function reconcileNativeDisplayedAttachments(scopeKey, allAtts) {
    const matchedIds = new Set();
    const elByAttId = new Map();
    const attIdByEl = new Map();
    const list = normalizeAttachmentList(allAtts);
    if (!scopeKey || list.length === 0) {
      return { matchedIds, elByAttId, attIdByEl };
    }

    const comp = findComposerContainer();
    const nativeEls = (comp && typeof comp.querySelectorAll === "function")
      ? Array.from(comp.querySelectorAll('[data-testid="input-attachment"]'))
      : [];
    const trackedSet = nativeDisplayedIdsByScope.get(scopeKey) || null;
    const now = Date.now();

    if (nativeEls.length === 0) {
      // No native [data-testid="input-attachment"] currently mounted in composer:
      // only keep items inside their brief post-paste mount grace window so they don't flicker.
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        const graceUntil = nativeGraceUntilById.get(aid) || 0;
        if (graceUntil > now && trackedSet && trackedSet.has(aid)) {
          matchedIds.add(aid);
        }
      }
      return { matchedIds, elByAttId, attIdByEl };
    }

    const nativeInfos = nativeEls.map(extractNativeAttachmentInfo);
    const usedEls = new Set();
    const assignMatch = (att, info) => {
      const aid = att.attachmentId.toLowerCase();
      matchedIds.add(aid);
      elByAttId.set(aid, info.el);
      attIdByEl.set(info.el, aid);
      usedEls.add(info.el);
    };

    // Pass 1: Explicit attachment ID match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.explicitId === aid);
      if (found) assignMatch(a, found);
    }

    // Pass 2: Cryptographic SHA-256 match for data: URLs
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.sha256) continue;
      const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.dataSha && inf.dataSha === a.sha256);
      if (found) assignMatch(a, found);
    }

    // Pass 3: Filename match
    for (const a of list) {
      const aid = a.attachmentId.toLowerCase();
      if (matchedIds.has(aid) || !a.filename) continue;
      const lowerName = a.filename.toLowerCase();
      const found = nativeInfos.find((inf) =>
        !usedEls.has(inf.el) &&
        inf.nameCandidates.some((c) => c.toLowerCase() === lowerName || c.toLowerCase().includes(lowerName))
      );
      if (found) assignMatch(a, found);
    }

    // Pass 4: Tracked nativeDisplayedIdsByScope matched against remaining native elements (same kind preferred)
    if (trackedSet && trackedSet.size > 0) {
      for (const a of list) {
        const aid = a.attachmentId.toLowerCase();
        if (matchedIds.has(aid) || !trackedSet.has(aid)) continue;
        const wantImg = isImageAttachment(a);
        const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
          nativeInfos.find((inf) => !usedEls.has(inf.el));
        if (found) assignMatch(a, found);
      }
    }

    // Pass 5: Post-reload localStorage media SHA256 fallback (for blob: URL thumbnails restored by Antigravity)
    if (usedEls.size < nativeInfos.length) {
      const localShas = collectLocalStorageMediaShas(getActiveLocalKey());
      if (localShas.size > 0) {
        for (const a of list) {
          const aid = a.attachmentId.toLowerCase();
          if (matchedIds.has(aid) || !a.sha256 || !localShas.has(a.sha256)) continue;
          const wantImg = isImageAttachment(a);
          const found = nativeInfos.find((inf) => !usedEls.has(inf.el) && inf.isImage === wantImg) ||
            nativeInfos.find((inf) => !usedEls.has(inf.el));
          if (found) assignMatch(a, found);
        }
      }
    }

    // Sync tracked set & live DOM element refs for bidirectional removal detection (T3-004)
    if (matchedIds.size > 0) {
      let set = nativeDisplayedIdsByScope.get(scopeKey);
      if (!set) {
        set = new Set();
        nativeDisplayedIdsByScope.set(scopeKey, set);
      }
      for (const id of matchedIds) set.add(id);
    }
    if (comp) {
      const nextTracked = trackedNativeAttachments.filter((t) => t.scopeKey !== scopeKey);
      for (const [aid, el] of elByAttId.entries()) {
        nextTracked.push({ el, attId: aid, scopeKey, comp });
      }
      trackedNativeAttachments = nextTracked;
    }

    return { matchedIds, elByAttId, attIdByEl };
  }

  function clickNativeAttachmentRemoveButton(attEl) {
    if (!attEl || typeof attEl.querySelector !== "function") return false;
    const btn =
      attEl.querySelector('button[aria-label*="remove" i], button[aria-label*="delete" i], button[aria-label*="close" i]') ||
      attEl.querySelector('button[title*="remove" i], button[title*="delete" i], button[title*="rimuovi" i], button[title*="elimina" i], button[title*="usuń" i], button[title*="إزالة"], button[title*="حذف"], button[title*="移除"], button[title*="删除"], button[title*="刪除"], button[title*="削除"]') ||
      attEl.querySelector("button");
    if (!btn) return false;
    suppressNativeRemovalSync = true;
    try {
      btn.click();
      return true;
    } catch (_) {
      return false;
    } finally {
      setTimeout(() => { suppressNativeRemovalSync = false; }, 120);
    }
  }

  function removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt) {
    if (!targetAtt) return;
    const lk = mapScopeKeyToLocalKey(scopeKey) || (scopeKey === getActiveEffectiveScopeKey() ? getActiveLocalKey() : null);
    if (!lk) return;
    const map = readLocalDraftsMap();
    const entry = map[lk];
    if (!entry || !Array.isArray(entry.media) || entry.media.length === 0) return;
    const targetId = String(targetAtt.attachmentId || "").toLowerCase();
    const targetSha = String(targetAtt.sha256 || "").toLowerCase();
    const targetName = String(targetAtt.filename || "").toLowerCase();
    let changed = false;
    const nextMedia = entry.media.filter((m) => {
      if (!m || typeof m !== "object") return true;
      const uri = String(m.uri || "").toLowerCase();
      if (targetId && uri.includes(targetId)) { changed = true; return false; }
      const rawB64 = m.inlineData || m.base64Data || (m.payload && m.payload.case === "inlineData" ? m.payload.value : "");
      if (targetSha && typeof rawB64 === "string" && rawB64.length > 0) {
        const sha = hashDataUrlCached(rawB64.startsWith("data:") ? rawB64 : ("data:application/octet-stream;base64," + rawB64));
        if (sha === targetSha) { changed = true; return false; }
      }
      const mName = String(m.fileName || m.filename || m.name || "").toLowerCase();
      if (targetName && mName && mName === targetName) { changed = true; return false; }
      return true;
    });
    if (changed) {
      writeLocalDraftEntry(lk, { editorStateJson: entry.editorStateJson, media: nextMedia });
    }
  }

  function removeAttachmentFromScope(scopeKey, attId, opts = {}) {
    const cleanId = String(attId || "").toLowerCase();
    if (!scopeKey || !cleanId) return false;
    const st = scopeStates.get(scopeKey);
    if (!st) return false;
    const curList = normalizeAttachmentList(st.attachments);
    const targetAtt = curList.find((x) => x.attachmentId.toLowerCase() === cleanId);
    const nextList = curList.filter((x) => x.attachmentId.toLowerCase() !== cleanId);
    const remSet = new Set((st.removedAttachmentIds || []).map((x) => String(x || "").toLowerCase()));
    const alreadyRemoved = !targetAtt && remSet.has(cleanId);
    if (alreadyRemoved) return false;

    if (opts.syncNative !== false && scopeKey === getActiveEffectiveScopeKey()) {
      const rec = reconcileNativeDisplayedAttachments(scopeKey, curList);
      const nativeEl = rec.elByAttId.get(cleanId);
      if (nativeEl) clickNativeAttachmentRemoveButton(nativeEl);
      removeAttachmentFromLocalStorageMedia(scopeKey, targetAtt);
    }

    st.attachments = nextList;
    remSet.add(cleanId);
    st.removedAttachmentIds = [...remSet].slice(-64);
    const nset = nativeDisplayedIdsByScope.get(scopeKey);
    if (nset) nset.delete(cleanId);
    nativeGraceUntilById.delete(cleanId);
    trackedNativeAttachments = trackedNativeAttachments.filter((t) => !(t.scopeKey === scopeKey && t.attId === cleanId));
    st.dirty = true;
    renderAllUI();
    flushScopeNow(scopeKey, { keepalive: false });
    return true;
  }

  function checkTrackedNativeRemovals() {
    if (suppressNativeRemovalSync || isProgrammaticHydrating) return;
    const activeScope = getActiveEffectiveScopeKey();
    if (!activeScope || activeScope !== lastActiveScopeKey) return;
    const wsSendUntil = pendingWsSendByScope.get(activeScope) || 0;
    if (wsSendUntil > Date.now()) return;
    const st = scopeStates.get(activeScope);
    if (!st || st.deleted) return;

    const removedIds = [];
    for (const item of trackedNativeAttachments) {
      if (item.scopeKey !== activeScope) continue;
      // Only treat as native user removal when the SAME composer container is still mounted (not route unmount!)
      if (item.comp && item.comp.isConnected && item.el && !item.el.isConnected) {
        removedIds.push(item.attId);
      }
    }
    if (removedIds.length === 0) return;
    for (const id of removedIds) {
      removeAttachmentFromScope(activeScope, id, { syncNative: false });
    }
  }

  function renderAttachmentsBar() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeLk = getActiveLocalKey();
    const activeScope = getActiveEffectiveScopeKey();
    const resumedScope = resumedScopeByLocalKey.get(activeLk) || "";
    const st = scopeStates.get(activeScope);
    const allAtts = st && !st.deleted ? normalizeAttachmentList(st.attachments) : [];
    const { matchedIds } = reconcileNativeDisplayedAttachments(activeScope, allAtts);
    const roamingAtts = allAtts.filter((a) => !matchedIds.has(a.attachmentId.toLowerCase()));

    let bar = document.getElementById("mgy-draft-attachments-bar");
    const wsSendPending = (pendingWsSendByScope.get(activeScope) || 0) > Date.now();
    if (wsSendPending || (roamingAtts.length === 0 && uploadingCount === 0 && !resumedScope)) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-attachments-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      bar.style.flexShrink = "0";
      bar.style.position = "relative";
      bar.style.zIndex = "2";
    }
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const attInsertBefore = (nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter;
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== attInsertBefore) {
      anchor.mountParent.insertBefore(bar, attInsertBefore);
    }

    bar.style.display = "flex";
    const resumedLabel = resumedScope
      ? ((st && st.serverDraft && (st.serverDraft.title || st.serverDraft.workspaceName)) || resumedScope.replace(/^(session|new):/, ""))
      : "";
    const barSig = `${activeScope}::${resumedScope}::${resumedLabel}::${uploadingCount}::${attachmentsSignature(roamingAtts)}`;
    if (bar.dataset.renderSig === barSig) return;
    bar.dataset.renderSig = barSig;

    bar.innerHTML = `
      <div class="mgy-dr-att-hdr">
        ${ICONS.cloud}
        ${resumedScope ? `<span class="mgy-dr-pill">${esc(T.resumedPrefix)}: ${esc(resumedLabel)}</span>` : ""}
        <span>${uploadingCount > 0 ? esc(T.uploadingAtt) : esc(T.syncedHint)}</span>
        ${resumedScope ? `<button type="button" class="mgy-dr-icon-btn" data-dr-unlink style="margin-left:auto;width:20px;height:20px;" title="${esc(T.unlinkSession)}">${ICONS.close}</button>` : ""}
      </div>
      ${roamingAtts.length > 0 ? `
        <div class="mgy-dr-att-strip">
          ${roamingAtts.map((a) => {
            if (isImageAttachment(a)) {
              const thumbUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(a.attachmentId)}?preview=thumb`;
              return `
                <div class="mgy-dr-att-img-chip" title="${esc(a.filename)}${a.sizeBytes ? " · " + humanSize(a.sizeBytes) : ""}">
                  <img src="${thumbUrl}" alt="${esc(a.filename)}" data-dr-preview="${esc(a.attachmentId)}" />
                  <button type="button" class="mgy-dr-att-img-rm" data-dr-rm-att="${esc(a.attachmentId)}" title="${esc(T.removeAttTip)}">${ICONS.close}</button>
                </div>
              `;
            }
            const sz = humanSize(a.sizeBytes);
            return `
              <div class="mgy-dr-att-file-chip" title="${esc(a.filename)}${sz ? " · " + sz : ""}">
                ${ICONS.paperclip}
                <span class="mgy-dr-att-file-name">${esc(a.filename)}</span>
                ${sz ? `<span class="mgy-dr-att-file-size">${esc(sz)}</span>` : ""}
                <button type="button" class="mgy-dr-att-file-rm" data-dr-rm-att="${esc(a.attachmentId)}" title="${esc(T.removeAttTip)}">${ICONS.close}</button>
              </div>
            `;
          }).join("")}
        </div>
      ` : ""}
    `;

    const unlinkBtn = bar.querySelector("[data-dr-unlink]");
    if (unlinkBtn) {
      unlinkBtn.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        resumedScopeByLocalKey.delete(activeLk);
        renderAllUI();
      });
    }

    bar.querySelectorAll("[data-dr-rm-att]").forEach((b) => {
      b.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(b.getAttribute("data-dr-rm-att") || "").toLowerCase();
        if (!attId) return;
        removeAttachmentFromScope(activeScope, attId, { syncNative: true });
      });
    });

    bar.querySelectorAll("[data-dr-preview]").forEach((img) => {
      img.addEventListener("click", (ev) => {
        ev.preventDefault();
        ev.stopPropagation();
        const attId = String(img.getAttribute("data-dr-preview") || "").toLowerCase();
        const found = roamingAtts.find((x) => x.attachmentId.toLowerCase() === attId);
        if (found) {
          lightboxAtt = found;
          renderLightbox();
        }
      });
    });
  }

  function renderConflictBanner() {
    const anchor = findComposerMountAnchor();
    if (!anchor) return;
    ensureStyles();

    const activeScope = getActiveEffectiveScopeKey();
    const st = scopeStates.get(activeScope);
    let bar = document.getElementById("mgy-draft-conflict-bar");
    if (!st || !st.conflict || !st.conflict.serverDraft) {
      if (bar) {
        bar.style.display = "none";
        bar.dataset.renderSig = "";
      }
      return;
    }

    if (!bar) {
      bar = document.createElement("div");
      bar.id = "mgy-draft-conflict-bar";
      bar.setAttribute("data-mgy-ai-ui", "1");
      bar.setAttribute("data-mgy-drafts-ui", "1");
      if (IS_RTL) bar.setAttribute("dir", "rtl");
      // Prevent clicking banner buttons from stealing focus away from composer
      bar.addEventListener("mousedown", (ev) => { ev.preventDefault(); });
    }
    const attBar = document.getElementById("mgy-draft-attachments-bar");
    const nextPromptBar = document.getElementById("mgy-next-prompt-bar");
    const insertBeforeEl = (attBar && attBar.parentElement === anchor.mountParent)
      ? attBar
      : ((nextPromptBar && nextPromptBar.parentElement === anchor.mountParent) ? nextPromptBar : anchor.cardOuter);
    if (bar.parentElement !== anchor.mountParent || bar.nextElementSibling !== insertBeforeEl) {
      anchor.mountParent.insertBefore(bar, insertBeforeEl);
    }

    const remote = st.conflict.serverDraft;
    const devLabel = remote.updatedByDeviceLabel || T.otherDevice;
    const rel = fmtRelTime(remote.updatedAtMs);
    const titleText = remote.deleted ? T.conflictCleared(devLabel) : T.conflictTitle(devLabel);
    const remotePreview = remote.deleted
      ? ""
      : ((remote.text || "").trim() || (remote.attachments && remote.attachments.length ? T.attachmentsCount(remote.attachments.length) : ""));
    const remoteAttBadge = (!remote.deleted && Array.isArray(remote.attachments) && remote.attachments.length > 0 && (remote.text || "").trim())
      ? ` · ${T.attachmentsCount(remote.attachments.length)}`
      : "";

    bar.style.display = "flex";
    const cfSig = `${activeScope}::${remote.rev || 0}::${remote.deleted ? 1 : 0}::${remote.textHash || ""}::${attachmentsSignature(remote.attachments || [])}`;
    if (bar.dataset.renderSig === cfSig) return;
    bar.dataset.renderSig = cfSig;
    bar.innerHTML = `
      <div class="mgy-dr-cf-top">
        <span style="display:inline-flex;color:var(--mgy-dr-warn);flex-shrink:0;">${ICONS.alert}</span>
        <span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(titleText)}</span>
        ${rel ? `<span style="font-size:11px;font-weight:400;color:var(--mgy-dr-muted);flex-shrink:0;">${esc(rel)}</span>` : ""}
        <button type="button" class="mgy-dr-icon-btn" data-cf-dismiss style="margin-left:auto;width:20px;height:20px;" title="${esc(T.close)}">${ICONS.close}</button>
      </div>
      ${remotePreview ? `<div class="mgy-dr-cf-preview">${esc(remotePreview)}${esc(remoteAttBadge)}</div>` : ""}
      <div class="mgy-dr-cf-actions">
        <button type="button" class="mgy-dr-btn primary" data-cf-remote>${esc(T.useRemoteBtn)}</button>
        <button type="button" class="mgy-dr-btn" data-cf-local>${esc(T.keepLocalBtn)}</button>
        ${!remote.deleted ? `<button type="button" class="mgy-dr-btn" data-cf-merge>${esc(T.mergeBothBtn)}</button>` : ""}
      </div>
    `;

    const btnRemote = bar.querySelector("[data-cf-remote]");
    if (btnRemote) btnRemote.addEventListener("click", () => resolveConflictUseRemote(activeScope));
    const btnLocal = bar.querySelector("[data-cf-local]");
    if (btnLocal) btnLocal.addEventListener("click", () => resolveConflictKeepLocal(activeScope));
    const btnMerge = bar.querySelector("[data-cf-merge]");
    if (btnMerge) btnMerge.addEventListener("click", () => resolveConflictMergeBoth(activeScope));
    const btnDismiss = bar.querySelector("[data-cf-dismiss]");
    if (btnDismiss) {
      btnDismiss.addEventListener("click", () => {
        if (st) st.conflict = null;
        renderConflictBanner();
      });
    }
  }

  function renderLightbox() {
    let lb = document.getElementById("mgy-draft-lightbox");
    if (!lightboxAtt) {
      if (lb) lb.remove();
      return;
    }
    ensureStyles();
    if (!lb) {
      lb = document.createElement("div");
      lb.id = "mgy-draft-lightbox";
      lb.setAttribute("data-mgy-ai-ui", "1");
      lb.setAttribute("data-mgy-drafts-ui", "1");
      lb.addEventListener("click", () => {
        lightboxAtt = null;
        renderLightbox();
      });
      document.body.appendChild(lb);
    }
    const fullUrl = `${ATTACHMENTS_ENDPOINT}/${encodeURIComponent(lightboxAtt.attachmentId)}`;
    lb.innerHTML = `
      <img src="${fullUrl}" alt="${esc(lightboxAtt.filename)}" />
      <div style="color:#f4f4f5;font-size:12px;opacity:0.86;">${esc(lightboxAtt.filename)}${lightboxAtt.sizeBytes ? " · " + humanSize(lightboxAtt.sizeBytes) : ""}</div>
    `;
  }

  let draftsChangedEventTimer = null;
  function notifyDraftsChanged() {
    if (draftsChangedEventTimer) return;
    draftsChangedEventTimer = setTimeout(() => {
      draftsChangedEventTimer = null;
      try {
        window.dispatchEvent(new CustomEvent("mgy-drafts-changed"));
      } catch (_) {}
    }, 60);
  }

  function renderAllUI() {
    renderInboxBadgeAndPopover();
    renderAttachmentsBar();
    renderConflictBanner();
    renderUploadErrorBanner();
    notifyDraftsChanged();
  }

  // ---- Composer Event Listeners (Lexical UpdateListener, Live Typing, Paste/Drop/File Input, Native Removal) ----

  function isInsideComposer(target) {
    if (!target || target.nodeType !== 1) return false;
    const comp = findComposerContainer();
    return !!comp && (comp === target || comp.contains(target));
  }

  function attachLexicalUpdateListenerIfNeeded() {
    const ed = findComposerEditable();
    const lex = ed && ed.__lexicalEditor;
    if (!lex || typeof lex.registerUpdateListener !== "function") return;
    if (attachedLexicalEditors && attachedLexicalEditors.has(lex)) return;
    if (attachedLexicalEditors) attachedLexicalEditors.add(lex);
    try {
      lex.registerUpdateListener(({ editorState, tags, dirtyElements, dirtyLeaves }) => {
        if (isProgrammaticHydrating || applyingRemoteStorage) return;
        if (tags && typeof tags.has === "function" && tags.has("mgy-draft-sync")) return;
        // Boot & route-switch hydration barrier: ignore React/Lexical mount hydration spitting out
        // stale localStorage or empty root state before initial pull completes!
        if (!initialBootPullDone && !hasRecentRealUserInput()) return;
        if (isInRouteStorageGrace() && !userEditedCurrentRoute && !hasRecentRealUserInput()) return;
        const hasDirty =
          (dirtyElements && dirtyElements.size > 0) ||
          (dirtyLeaves && dirtyLeaves.size > 0);
        if (!hasDirty) return;
        if (!editorState || typeof editorState.toJSON !== "function") return;
        try {
          const jsonObj = editorState.toJSON();
          if (!isValidLexicalEditorState(jsonObj)) return;
          const text = extractPlainTextFromLexical(jsonObj);
          onLiveComposerEdited({ text, editorStateJson: jsonObj });
        } catch (_) {}
      });
    } catch (_) {}
  }

  function onLiveComposerEdited(overrideSnap) {
    if (isProgrammaticHydrating || applyingRemoteStorage) return;
    if (!initialBootPullDone && !hasRecentRealUserInput() && !(overrideSnap && overrideSnap.userInitiated)) return;
    const sk = getActiveEffectiveScopeKey();
    if (!sk) return;
    const snap = overrideSnap || readLiveEditorSnapshot();
    if (!snap) return;
    const st = getScopeState(sk);
    const nextHash = sha256TextPrefix(snap.text);
    // CRITICAL ANTI-WIPE GUARD: If RAM has never held non-empty text for this scope in this
    // page lifecycle (st.text === "") and the editor reports empty (""), NEVER treat that as a
    // user-initiated clear even if localStorage["mgy_draft_revs"] had a non-empty lastSyncedTextHash!
    if (snap.text.trim() === "" && String(st.text || "").trim() === "" && !hasRecentRealUserInput()) {
      return;
    }
    lastLiveEditorSnap = {
      scopeKey: sk,
      text: snap.text,
      editorStateJson: isValidLexicalEditorState(snap.editorStateJson) ? snap.editorStateJson : buildLexicalEditorStateFromText(snap.text),
      at: Date.now(),
    };
    const recent = lastAppliedToEditorByScope.get(sk);
    if (recent && recent.text === snap.text && (Date.now() - recent.at) < 450 && nextHash === st.lastSyncedTextHash) {
      return;
    }
    if (nextHash === sha256TextPrefix(st.text) && nextHash === st.lastSyncedTextHash) return;
    userEditedCurrentRoute = true;
    st.text = snap.text;
    if (isValidLexicalEditorState(snap.editorStateJson)) {
      st.editorStateJson = snap.editorStateJson;
    }
    st.dirty = true;
    st.deleted = false;
    schedulePushScope(sk);
    notifyDraftsChanged();
  }

  function scheduleMicrotaskComposerSync() {
    const run = () => {
      if (!isProgrammaticHydrating) onLiveComposerEdited();
    };
    if (typeof queueMicrotask === "function") {
      queueMicrotask(run);
    } else {
      Promise.resolve().then(run);
    }
    setTimeout(run, 30);
  }

  function installDocumentListeners() {
    let composing = false;
    document.addEventListener("compositionstart", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = true;
        markRealUserInput();
      }
    }, true);
    document.addEventListener("compositionend", (ev) => {
      if (isInsideComposer(ev.target)) {
        composing = false;
        markRealUserInput();
        onLiveComposerEdited();
      }
    }, false);
    document.addEventListener("beforeinput", (ev) => {
      if (isInsideComposer(ev.target) && ev.isTrusted !== false) {
        markRealUserInput();
      }
    }, true);
    document.addEventListener("keydown", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      if (ev.key && (ev.key.length === 1 || ev.key === "Backspace" || ev.key === "Delete" || ev.key === "Enter")) {
        markRealUserInput();
      }
    }, true);
    // Bubble-phase input listener fires AFTER Lexical/DOM updates, avoiding capture-phase 1-char lag!
    document.addEventListener("input", (ev) => {
      if (composing || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      onLiveComposerEdited();
    }, false);

    document.addEventListener("focusin", (ev) => {
      if (isInsideComposer(ev.target)) {
        attachLexicalUpdateListenerIfNeeded();
      }
    }, true);

    // Flush immediately on composer blur (ONLY if genuinely dirty and not mid-hydration)
    document.addEventListener("focusout", (ev) => {
      if (isProgrammaticHydrating || applyingRemoteStorage) return;
      if (isInsideComposer(ev.target)) {
        const sk = getActiveEffectiveScopeKey();
        const st = scopeStates.get(sk);
        if (st && !st.conflict && (st.dirty || pushTimers.has(sk))) {
          flushScopeNow(sk, { keepalive: true });
        }
      } else if (pendingLiveApplyByScope.size > 0) {
        setTimeout(() => {
          const sk = getActiveEffectiveScopeKey();
          const pending = pendingLiveApplyByScope.get(sk);
          if (pending && !isComposerFocused()) {
            pendingLiveApplyByScope.delete(sk);
            applyTextToLiveEditor(pending.text, { userInitiated: false });
          }
        }, 40);
      }
    }, true);

    // Capture pasted files AND schedule microtask sync for single-line / multiline Markdown text pastes!
    document.addEventListener("paste", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      attachLexicalUpdateListenerIfNeeded();
      const files = ev.clipboardData && ev.clipboardData.files;
      if (files && files.length > 0) {
        handleComposerFilesCaptured(files);
      }
      scheduleMicrotaskComposerSync();
    }, true);

    document.addEventListener("cut", (ev) => {
      if (isProgrammaticHydrating || !isInsideComposer(ev.target)) return;
      markRealUserInput();
      scheduleMicrotaskComposerSync();
    }, true);

    document.addEventListener("drop", (ev) => {
      if (!isInsideComposer(ev.target)) return;
      const files = ev.dataTransfer && ev.dataTransfer.files;
      if (files && files.length > 0) {
        handleComposerFilesCaptured(files);
      }
    }, true);

    document.addEventListener("change", (ev) => {
      const t = ev.target;
      if (!t || t.tagName !== "INPUT" || t.type !== "file" || !t.files || t.files.length === 0) return;
      // Only capture composer file inputs (ignore unrelated settings or modal file pickers)
      if (isInsideComposer(t) || !t.closest('#mgy-pt-backdrop, [role="dialog"]')) {
        if (findComposerContainer()) {
          handleComposerFilesCaptured(t.files);
        }
      }
    }, true);

    // Detect clicks on native [data-testid="input-attachment"] remove buttons -> immediately sync removal to Gateway (T3-004)
    document.addEventListener("click", (ev) => {
      if (suppressNativeRemovalSync || !ev.target || !ev.target.closest) return;
      const attEl = ev.target.closest('[data-testid="input-attachment"]');
      if (!attEl || !isInsideComposer(attEl)) return;
      const btn = ev.target.closest("button");
      if (!btn || !attEl.contains(btn)) return;
      const activeScope = getActiveEffectiveScopeKey();
      const st = scopeStates.get(activeScope);
      if (!activeScope || !st || st.deleted) return;
      const rec = reconcileNativeDisplayedAttachments(activeScope, st.attachments);
      const matchedId = rec.attIdByEl.get(attEl);
      if (!matchedId) return;
      setTimeout(() => {
        if (!attEl.isConnected && getActiveEffectiveScopeKey() === activeScope) {
          removeAttachmentFromScope(activeScope, matchedId, { syncNative: false });
        }
      }, 60);
    }, true);

    // Immediate keepalive flush on visibilitychange(hidden), pagehide, and window blur
    document.addEventListener("visibilitychange", () => {
      if (document.visibilityState === "hidden") {
        flushAllDirtyScopes(true);
      } else if (document.visibilityState === "visible") {
        if (eventsBus && !eventsBus.isOpen()) {
          eventsBus.reconnect();
        } else if (!eventsBus) {
          connectEventsSocket();
        }
        pullDraftsFromGateway({ initial: false });
      }
    });

    window.addEventListener("pagehide", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("blur", () => {
      flushAllDirtyScopes(true);
    });

    window.addEventListener("focus", () => {
      pullDraftsFromGateway({ initial: false });
    });

    window.addEventListener("online", () => {
      flushAllDirtyScopes(false);
      pullDraftsFromGateway({ initial: false });
    });

    window.addEventListener("resize", () => {
      if (inboxPopoverOpen) renderInboxBadgeAndPopover();
    }, { passive: true });

    document.addEventListener("click", (ev) => {
      const t = ev.target;
      if (inboxPopoverOpen && t && !t.closest("#mgy-drafts-popover") && !t.closest("#mgy-drafts-inbox-btn")) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      }
    });

    document.addEventListener("keydown", (ev) => {
      if (ev.key !== "Escape") return;
      if (lightboxAtt) {
        lightboxAtt = null;
        renderLightbox();
        return;
      }
      if (inboxPopoverOpen) {
        inboxPopoverOpen = false;
        renderInboxBadgeAndPopover();
      }
    });
  }

  // ---- Boot & DOM Observer ----

  let domRafScheduled = false;

  function onDomMutated() {
    if (domRafScheduled) return;
    domRafScheduled = true;
    requestAnimationFrame(() => {
      domRafScheduled = false;
      onRouteChanged();
      attachLexicalUpdateListenerIfNeeded();
      checkTrackedNativeRemovals();
      hydrateActiveRouteIfClean(getActiveEffectiveScopeKey());
      renderAllUI();
    });
  }

  function boot() {
    ensureStyles();
    installDocumentListeners();
    attachLexicalUpdateListenerIfNeeded();
    renderAllUI();
    connectEventsSocket();
    // Kick off initial pull immediately (0ms delay) so authoritative Gateway draft hydrates
    // before any stale localStorage/Lexical edit can race, with an offline fallback timer.
    pullDraftsFromGateway({ initial: true });
    setTimeout(() => { initialBootPullDone = true; }, 2500);

    const obs = new MutationObserver((mutations) => {
      for (let i = 0; i < mutations.length; i++) {
        const t = mutations[i].target;
        if (t && t.nodeType === 1 && t.closest && t.closest('[data-mgy-drafts-ui="1"]')) continue;
        onDomMutated();
        return;
      }
    });
    if (document.documentElement) {
      obs.observe(document.documentElement, { childList: true, subtree: true });
    }

    // Periodic safety pull when tab is visible and shared WS bus isn't open
    setInterval(() => {
      if (document.visibilityState !== "visible") return;
      if (!eventsBus || !eventsBus.isOpen()) {
        pullDraftsFromGateway({ initial: false });
      }
    }, 25000);
  }

  function getActiveDraftsSnapshot() {
    const byScope = new Map();
    for (const st of scopeStates.values()) {
      if (!st || st.deleted) continue;
      const text = String(st.text || "").trim();
      const atts = Array.isArray(st.attachments) ? st.attachments : [];
      if (!text && atts.length === 0) continue;
      byScope.set(st.scopeKey, {
        scopeKey: st.scopeKey,
        cascadeId: st.scopeKey.startsWith("conv:") ? st.scopeKey.slice(5) : "",
        text,
        attachmentCount: atts.length,
        updatedAtMs: Number(st.updatedAtMs || (st.serverDraft && st.serverDraft.updatedAtMs) || 0) || Date.now(),
        deviceLabel: String(st.updatedByDeviceLabel || (st.serverDraft && st.serverDraft.updatedByDeviceLabel) || DEVICE_LABEL),
        workspaceName: String(st.workspaceName || (st.serverDraft && st.serverDraft.workspaceName) || ""),
        title: String(st.title || (st.serverDraft && st.serverDraft.title) || ""),
      });
    }
    // Also merge any purely local unsynced Antigravity inputDrafts (e.g., before first push completes)
    try {
      const localMap = readLocalDraftsMap();
      if (localMap && typeof localMap === "object") {
        for (const [lk, entry] of Object.entries(localMap)) {
          if (!entry || typeof entry !== "object") continue;
          const sk = mapLocalKeyToScopeKey(lk);
          if (!sk || byScope.has(sk)) continue;
          const existing = scopeStates.get(sk);
          if (existing && existing.deleted) continue;
          const txt = extractPlainTextFromLexical(entry.editorStateJson).trim();
          const mediaCount = Array.isArray(entry.media) ? entry.media.length : 0;
          if (!txt && mediaCount === 0) continue;
          byScope.set(sk, {
            scopeKey: sk,
            cascadeId: sk.startsWith("conv:") ? sk.slice(5) : "",
            text: txt,
            attachmentCount: mediaCount,
            updatedAtMs: Date.now(),
            deviceLabel: DEVICE_LABEL,
            workspaceName: "",
            title: "",
          });
        }
      }
    } catch (_) {}
    return Array.from(byScope.values()).sort((a, b) => (b.updatedAtMs || 0) - (a.updatedAtMs || 0));
  }

  // Expose testable helpers on window.__MGY_DESKTOP_DRAFTS__
  try {
    window.__MGY_DESKTOP_DRAFTS__ = {
      deviceId: DEVICE_ID,
      deviceLabel: DEVICE_LABEL,
      MAX_ATTACHMENTS_PER_MSG,
      CONFLICT_MERGE_DIVIDER,
      sha256Hex,
      sha256TextPrefix,
      extractPlainTextFromLexical,
      buildLexicalEditorStateFromText,
      buildRichTextSidecar,
      resolveEditorStateFromDraft,
      mapLocalKeyToScopeKey,
      mapScopeKeyToLocalKey,
      mergeAttachmentsORSet,
      applyTextToLiveEditor,
      applyRemoteDraft,
      onLiveComposerEdited,
      resolveConflictMergeBoth,
      reconcileNativeDisplayedAttachments,
      removeAttachmentFromScope,
      getScopeState,
      refresh: () => pullDraftsFromGateway({ initial: false }),
      flush: () => flushAllDirtyScopes(false),
      getScopes: () => Array.from(scopeStates.values()),
      getActiveDrafts: getActiveDraftsSnapshot,
      resumeDraft: resumeRemoteDraftIntoComposer,
      deleteDraft: deleteRemoteDraft,
      navigateToConversation,
      canOpenConversation,
      refreshReachableConversations,
    };
  } catch (_) {}

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", boot);
  } else {
    boot();
  }
})();
