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
    scopeIndividual: "Individual Chat",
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
    scopeIndividual: "Bağımsız Sohbet",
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
    scopeIndividual: "Trò chuyện riêng",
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
    scopeIndividual: "독립 대화",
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
    scopeIndividual: "Conversa individual",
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
    scopeIndividual: "Отдельный чат",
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
    scopeIndividual: "Chat independiente",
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
    scopeIndividual: "Einzelchat",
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
    scopeIndividual: "Chat indépendant",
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
    scopeIndividual: "Chat Mandiri",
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
    scopeIndividual: "แชทอิสระ",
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
    scopeIndividual: "Chat indipendente",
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
    scopeIndividual: "Osobny czat",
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
    scopeIndividual: "محادثة مستقلة",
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
    scopeIndividual: "Окремий чат",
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
    scopeIndividual: "שיחה עצמאית",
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
    scopeIndividual: "Sembang Kendiri",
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
    scopeIndividual: "独立会話",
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
    scopeIndividual: "獨立對話",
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
    scopeIndividual: "独立对话",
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
    folder: `<svg width="11.5" height="11.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M20 20a2 2 0 0 0 2-2V8a2 2 0 0 0-2-2h-7.9a2 2 0 0 1-1.69-.9L9.6 3.9A2 2 0 0 0 7.93 3H4a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2Z"/></svg>`,
    chat: `<svg width="11.5" height="11.5" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.85" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/></svg>`,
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

  const CONTEXT_SCOPE_MENTION_TYPES = new Set([
    "contextScopeItemMention",
    "beautifulMention",
    "context-scope-item-mention",
    "beautiful-mention",
  ]);
  const RAW_MENTION_SENTINELS = new Set([
    "contextscopeitemmention",
    "beautifulmention",
    "context-scope-item-mention",
    "beautiful-mention",
  ]);
  const RAW_CONTEXT_MENTION_TOKEN_RE = /(^|[^\w])@contextScopeItemMention(?![\w-])/gi;

  function stripRawContextMentionTokensLine(line) {
    let s = String(line == null ? "" : line);
    if (!/contextScopeItemMention/i.test(s)) return s.replace(/\s+/g, " ").trim();
    let prev;
    do {
      prev = s;
      s = s.replace(RAW_CONTEXT_MENTION_TOKEN_RE, "$1");
    } while (s !== prev);
    return s.replace(/\s+/g, " ").trim();
  }

  function sanitizeDraftTitleLine(raw) {
    const lines = String(raw == null ? "" : raw).replace(/\r\n/g, "\n").split("\n");
    for (let i = 0; i < lines.length; i++) {
      const cleaned = stripRawContextMentionTokensLine(lines[i]);
      if (cleaned) return cleaned;
    }
    return "";
  }

  function stripRawMentionSentinelText(raw) {
    const str = String(raw == null ? "" : raw).replace(/\r\n/g, "\n");
    if (!/contextScopeItemMention/i.test(str)) return str;
    return str
      .split("\n")
      .map((line) => stripRawContextMentionTokensLine(line))
      .join("\n")
      .trim();
  }

  function isValidLexicalEditorState(obj) {
    return isPlainObject(obj) && isPlainObject(obj.root) && Array.isArray(obj.root.children);
  }

  function isContextScopeMentionNode(node) {
    if (!isPlainObject(node)) return false;
    const t = String(node.type || "");
    if (CONTEXT_SCOPE_MENTION_TYPES.has(t)) return true;
    const v = String(node.value || "").trim().toLowerCase().replace(/^[@/]+/, "");
    return Boolean(v && RAW_MENTION_SENTINELS.has(v));
  }

  function isAutoContextMentionNode(node) {
    if (!isContextScopeMentionNode(node)) return false;
    return String(node.data && node.data.autoContext != null ? node.data.autoContext : "") === "true";
  }

  function isLexicalEditorStateEffectivelyEmpty(parsed) {
    if (!isValidLexicalEditorState(parsed)) return true;
    const children = parsed.root.children;
    if (children.length === 0) return true;
    return children.every((b) => {
      if (!isPlainObject(b) || b.type !== "paragraph" || !Array.isArray(b.children)) return false;
      return b.children.every((c) => {
        if (!isPlainObject(c)) return true;
        const ct = String(c.type || "");
        if (ct === "ghost-text" || ct === "linebreak" || ct === "tab") return true;
        if (isAutoContextMentionNode(c)) return true;
        if (ct === "text" || ct === "dictation-draft-text") {
          return typeof c.text !== "string" || !/\S/.test(c.text);
        }
        return false;
      });
    });
  }

  function uriBasename(raw) {
    let s = String(raw == null ? "" : raw).trim();
    if (!s) return "";
    const q = s.indexOf("?");
    if (q >= 0) s = s.slice(0, q);
    const h = s.indexOf("#");
    if (h >= 0) s = s.slice(0, h);
    s = s.replace(/\\/g, "/").replace(/\/+$/, "");
    if (!s) return "";
    const parts = s.split("/").filter(Boolean);
    const last = parts.length > 0 ? parts[parts.length - 1] : s;
    try {
      return decodeURIComponent(last);
    } catch (_) {
      return last;
    }
  }

  function formatScopeLineRange(startRaw, endRaw) {
    const s = Number(startRaw || 0);
    const e = Number(endRaw || 0);
    if (Number.isFinite(s) && s > 0 && Number.isFinite(e) && e > 0 && e !== s) {
      return `${Math.trunc(s)}-${Math.trunc(e)}`;
    }
    if (Number.isFinite(s) && s > 0) return String(Math.trunc(s));
    if (Number.isFinite(e) && e > 0) return String(Math.trunc(e));
    return "";
  }

  function extractContextScopeItemLabel(rawObj) {
    if (!isPlainObject(rawObj)) return { label: "", trigger: "" };
    const s = isPlainObject(rawObj.scopeItem) ? rawObj.scopeItem : rawObj;

    const pickObj = (...keys) => {
      for (const k of keys) {
        if (isPlainObject(s[k])) return s[k];
      }
      return null;
    };

    const fileOrDir = pickObj("file", "directory");
    if (fileOrDir) {
      return { label: uriBasename(fileOrDir.absoluteUri || fileOrDir.absolute_uri || fileOrDir.uri || fileOrDir.path), trigger: "@" };
    }
    const flr = pickObj("fileLineRange", "file_line_range", "codeContext", "code_context");
    if (flr) {
      const base = uriBasename(flr.absoluteUri || flr.absolute_uri || flr.uri || flr.path);
      const rng = formatScopeLineRange(flr.startLine ?? flr.start_line, flr.endLine ?? flr.end_line);
      return { label: base ? (rng ? `${base}#${rng}` : base) : "", trigger: "@" };
    }
    const cciWrap = pickObj("cciWithSubrange", "cci_with_subrange");
    if (cciWrap) {
      const cci = isPlainObject(cciWrap.cci) ? cciWrap.cci : cciWrap;
      const name = String(cci.nodeName || cci.node_name || "").trim() || uriBasename(cci.absoluteUri || cci.absolute_uri);
      return { label: name, trigger: "@" };
    }
    const dyn = pickObj("dynamicContext", "dynamic_context");
    if (dyn) {
      const lbl = String(dyn.itemLabel || dyn.item_label || dyn.itemValue || dyn.item_value || dyn.providerLabel || dyn.provider_label || "").trim() || uriBasename(dyn.uri);
      return { label: lbl, trigger: "@" };
    }
    const tb = pickObj("textBlock", "text_block");
    if (tb) {
      const tbFlr = isPlainObject(tb.fileLineRange) ? tb.fileLineRange : (isPlainObject(tb.file_line_range) ? tb.file_line_range : null);
      if (tbFlr) {
        const base = uriBasename(tbFlr.absoluteUri || tbFlr.absolute_uri);
        const rng = formatScopeLineRange(tbFlr.startLine ?? tbFlr.start_line, tbFlr.endLine ?? tbFlr.end_line);
        return { label: base ? (rng ? `${base}#${rng}` : base) : "", trigger: "@" };
      }
      const rawLbl = String(tb.displayLabel || tb.display_label || tb.label || "").trim();
      return { label: rawLbl === "code_block" ? "Code snippet" : rawLbl, trigger: "@" };
    }
    const conv = pickObj("conversation");
    if (conv) {
      return { label: String(conv.title || "").trim(), trigger: "@" };
    }
    const rule = pickObj("rule");
    if (rule) {
      return { label: String(rule.ruleName || rule.rule_name || "").trim() || uriBasename(rule.rulePath || rule.rule_path), trigger: "@" };
    }
    const plugin = pickObj("plugin");
    if (plugin) {
      return { label: String(plugin.displayName || plugin.display_name || plugin.name || "").trim(), trigger: "@" };
    }
    const recipe = pickObj("recipe");
    if (recipe) {
      return { label: String(recipe.title || "").trim() || uriBasename(recipe.uri), trigger: "@" };
    }
    const extItem = pickObj("knowledge", "slack", "github", "jira", "googleDrive", "google_drive");
    if (extItem) {
      return { label: String(extItem.displayName || extItem.display_name || extItem.title || extItem.url || "").trim(), trigger: "@" };
    }
    const term = pickObj("terminal");
    if (term) {
      return { label: String(term.name || "").trim(), trigger: "@" };
    }
    const bPage = pickObj("browserPage", "browser_page");
    if (bPage) {
      return { label: String(bPage.title || bPage.url || "").trim(), trigger: "@" };
    }
    if (pickObj("browserCodeBlock", "browser_code_block")) return { label: "browser:code-block", trigger: "@" };
    if (pickObj("browserText", "browser_text")) return { label: "browser:text", trigger: "@" };
    const ua = pickObj("userActivity", "user_activity");
    if (ua) {
      return { label: String(ua.branch || "").trim(), trigger: "@" };
    }
    const repo = pickObj("repository");
    if (repo) {
      const info = isPlainObject(repo.repoInfo) ? repo.repoInfo : (isPlainObject(repo.repo_info) ? repo.repo_info : null);
      return { label: uriBasename(info && (info.repoName || info.repo_name)), trigger: "@" };
    }
    const repoPath = pickObj("repositoryPath", "repository_path");
    if (repoPath) {
      const info = isPlainObject(repoPath.repoInfo) ? repoPath.repoInfo : (isPlainObject(repoPath.repo_info) ? repoPath.repo_info : null);
      return { label: String(repoPath.relativePath || repoPath.relative_path || "").trim() || uriBasename(info && (info.repoName || info.repo_name)), trigger: "@" };
    }
    const mcpRes = pickObj("mcpResource", "mcp_resource");
    if (mcpRes) {
      const srv = String(mcpRes.serverName || mcpRes.server_name || "").trim();
      const nm = String(mcpRes.name || "").trim();
      return { label: [srv, nm].filter(Boolean).join("/"), trigger: "@" };
    }
    const mcpPrompt = pickObj("mcpPrompt", "mcp_prompt");
    if (mcpPrompt) {
      const srv = String(mcpPrompt.serverName || mcpPrompt.server_name || "").trim();
      const nm = String(mcpPrompt.name || "").trim();
      return { label: [srv, nm].filter(Boolean).join(":"), trigger: "@" };
    }
    const domEl = pickObj("domElement", "dom_element");
    if (domEl) {
      return { label: String(domEl.tagName || domEl.tag_name || "").trim(), trigger: "@" };
    }
    if (pickObj("consoleLog", "console_log")) return { label: "console-logs", trigger: "@" };
    const slash = pickObj("slashCommand", "slash_command");
    if (slash) {
      const info = isPlainObject(slash.info) ? slash.info : null;
      return { label: String((info && info.name) || slash.name || "").trim(), trigger: "/" };
    }
    const link = pickObj("link");
    if (link) {
      return { label: String(link.title || link.displayLabel || link.display_label || link.url || "").trim(), trigger: "@" };
    }
    return { label: "", trigger: "" };
  }

  function extractContextScopeMentionText(node) {
    const rawData = node && isPlainObject(node.data) ? node.data.data : null;
    let parsedScope = null;
    if (typeof rawData === "string" && rawData.trim()) {
      try { parsedScope = JSON.parse(rawData); } catch (_) {}
    } else if (isPlainObject(rawData)) {
      parsedScope = rawData;
    }

    const nodeTrigger = typeof node.trigger === "string" ? node.trigger : "";
    if (parsedScope) {
      const res = extractContextScopeItemLabel(parsedScope);
      const cleanLabel = String(res.label || "").replace(/[\r\n]+/g, " ").trim();
      if (cleanLabel) {
        const trig = res.trigger || nodeTrigger || "@";
        if (cleanLabel.startsWith(trig) || cleanLabel.startsWith("@") || cleanLabel.startsWith("/")) {
          return cleanLabel;
        }
        return trig + cleanLabel;
      }
    }

    const fallback = String(node.value || node.mentionName || node.mentionText || node.name || "").trim();
    const norm = fallback.toLowerCase().replace(/^[@/]+/, "");
    if (!fallback || RAW_MENTION_SENTINELS.has(norm)) {
      return "";
    }
    const trig = nodeTrigger || "@";
    return fallback.startsWith(trig) ? fallback : (trig + fallback);
  }

  function extractNodeText(node) {
    if (!node || typeof node !== "object") return "";
    const t = String(node.type || "");
    if (t === "ghost-text") return "";
    if (t === "linebreak") return "\n";
    if (t === "tab") return "\t";
    if (isContextScopeMentionNode(node)) {
      return extractContextScopeMentionText(node);
    }
    if (typeof node.text === "string" && !Array.isArray(node.children)) {
      return node.text;
    }
    if (typeof node.trigger === "string") {
      const val = node.value || node.mentionName || node.mentionText || node.name || "";
      if (typeof val === "string" && val) {
        const norm = val.trim().toLowerCase().replace(/^[@/]+/, "");
        if (RAW_MENTION_SENTINELS.has(norm)) return "";
        return val.startsWith(node.trigger) ? val : (node.trigger + val);
      }
    }
    if (typeof node.mentionText === "string" && node.mentionText) {
      if (RAW_MENTION_SENTINELS.has(node.mentionText.trim().toLowerCase().replace(/^[@/]+/, ""))) return "";
      return node.mentionText;
    }
    if (typeof node.mentionName === "string" && node.mentionName) {
      if (RAW_MENTION_SENTINELS.has(node.mentionName.trim().toLowerCase().replace(/^[@/]+/, ""))) return "";
      return node.mentionName;
    }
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
    if (isLexicalEditorStateEffectivelyEmpty(parsed)) return "";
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

