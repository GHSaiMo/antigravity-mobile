  const LOCAL_FILE_VERB_RE = /^(Reading|Read|Editing|Edited|Writing|Wrote|Creating|Created|Deleting|Deleted|Viewing|Viewed|Listing|Listed|Searching|Searched|Analyzing|Analyzed|Checking|Checked|Ran|Running)\s+([^\s]+(?:\.[a-zA-Z0-9_-]{1,12}(?::\d+(?:-\d+)?)?|[\/\\][^\s]*))$/;
  const LOCAL_VERB_MAPS = {
    "zh": {
      Reading: "正在读取", Read: "已读取", Editing: "正在编辑", Edited: "已编辑",
      Writing: "正在写入", Wrote: "已写入", Creating: "正在创建", Created: "已创建",
      Deleting: "正在删除", Deleted: "已删除", Viewing: "正在查看", Viewed: "已查看",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜索", Searched: "已搜索",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在检查", Checked: "已检查",
      Ran: "已运行", Running: "正在运行", Killed: "已终止", "Killed task": "已终止任务",
      Terminated: "已终止", Canceled: "已取消", Rejected: "已拒绝", Interrupted: "已中断", Finished: "已完成",
      "Running command": "正在运行命令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "压缩中",
      "Generating": "生成中", "Loading": "加载中", "Waiting": "等待中",
      "Preparing": "准备中", "Executing": "执行中", "Validating": "验证中",
      "Building": "构建中", "Testing": "测试中", "Planning": "规划中",
      "Reviewing": "审查中", "Completed": "已完成", "Failed": "已失败", "Done": "已完成"
    },
    "zh-hant": {
      Reading: "正在讀取", Read: "已讀取", Editing: "正在編輯", Edited: "已編輯",
      Writing: "正在寫入", Wrote: "已寫入", Creating: "正在建立", Created: "已建立",
      Deleting: "正在刪除", Deleted: "已刪除", Viewing: "正在檢視", Viewed: "已檢視",
      Listing: "正在列出", Listed: "已列出", Searching: "正在搜尋", Searched: "已搜尋",
      Analyzing: "正在分析", Analyzed: "已分析", Checking: "正在檢查", Checked: "已檢查",
      Ran: "已執行", Running: "正在執行", Killed: "已終止", "Killed task": "已終止任務",
      Terminated: "已終止", Canceled: "已取消", Rejected: "已拒絕", Interrupted: "已中斷", Finished: "已完成",
      "Running command": "正在執行指令", "Exploring": "正在探索", "Explored": "已探索",
      "Working": "工作中", "Thinking": "思考中", "Compacting": "壓縮中",
      "Generating": "產生中", "Loading": "載入中", "Waiting": "等待中",
      "Preparing": "準備中", "Executing": "執行中", "Validating": "驗證中",
      "Building": "建置中", "Testing": "測試中", "Planning": "規劃中",
      "Reviewing": "審查中", "Completed": "已完成", "Failed": "已失敗", "Done": "已完成"
    },
    "ja": {
      Reading: "読み込み中", Read: "読み込み済み", Editing: "編集中", Edited: "編集済み",
      Writing: "書き込み中", Wrote: "書き込み済み", Creating: "作成中", Created: "作成済み",
      Deleting: "削除中", Deleted: "削除済み", Viewing: "表示中", Viewed: "表示済み",
      Listing: "一覧表示中", Listed: "一覧表示済み", Searching: "検索中", Searched: "検索済み",
      Analyzing: "分析中", Analyzed: "分析済み", Checking: "確認中", Checked: "確認済み",
      Ran: "実行済み", Running: "実行中", Killed: "終了済み", "Killed task": "タスク終了",
      Terminated: "終了済み", Canceled: "キャンセル済み", Rejected: "拒否済み", Interrupted: "中断済み", Finished: "完了",
      "Running command": "コマンドを実行中", "Exploring": "探索中", "Explored": "探索済み",
      "Working": "作業中", "Thinking": "思考中", "Compacting": "圧縮中",
      "Generating": "生成中", "Loading": "読み込み中", "Waiting": "待機中",
      "Preparing": "準備中", "Executing": "実行中", "Validating": "検証中",
      "Building": "ビルド中", "Testing": "テスト中", "Planning": "計画中",
      "Reviewing": "レビュー中", "Completed": "完了", "Failed": "失敗", "Done": "完了"
    },
    "tr": {
      Reading: "Okunuyor", Read: "Okundu", Editing: "Düzenleniyor", Edited: "Düzenlendi",
      Writing: "Yazılıyor", Wrote: "Yazıldı", Creating: "Oluşturuluyor", Created: "Oluşturuldu",
      Deleting: "Siliniyor", Deleted: "Silindi", Viewing: "Görüntüleniyor", Viewed: "Görüntülendi",
      Listing: "Listeleniyor", Listed: "Listelendi", Searching: "Aranıyor", Searched: "Arandı",
      Analyzing: "İnceleniyor", Analyzed: "İncelendi", Checking: "Kontrol ediliyor", Checked: "Kontrol edildi",
      Ran: "Çalıştırıldı", Running: "Çalışıyor", Killed: "Sonlandırıldı", "Killed task": "Görev sonlandırıldı",
      Terminated: "Sonlandırıldı", Canceled: "İptal edildi", Rejected: "Reddedildi", Interrupted: "Kesildi", Finished: "Tamamlandı",
      "Running command": "Komut çalıştırılıyor", "Exploring": "Keşfediliyor", "Explored": "Keşfedildi",
      "Working": "Çalışıyor", "Thinking": "Düşünüyor", "Compacting": "Sıkıştırılıyor",
      "Generating": "Oluşturuluyor", "Loading": "Yükleniyor", "Waiting": "Bekliyor",
      "Preparing": "Hazırlanıyor", "Executing": "Çalıştırılıyor", "Validating": "Doğrulanıyor",
      "Building": "Derleniyor", "Testing": "Test ediliyor", "Planning": "Planlanıyor",
      "Reviewing": "İnceleniyor", "Completed": "Tamamlandı", "Failed": "Başarısız", "Done": "Tamamlandı"
    },
    "vi": {
      Reading: "Đang đọc", Read: "Đã đọc", Editing: "Đang sửa", Edited: "Đã sửa",
      Writing: "Đang ghi", Wrote: "Đã ghi", Creating: "Đang tạo", Created: "Đã tạo",
      Deleting: "Đang xóa", Deleted: "Đã xóa", Viewing: "Đang xem", Viewed: "Đã xem",
      Listing: "Đang liệt kê", Listed: "Đã liệt kê", Searching: "Đang tìm", Searched: "Đã tìm",
      Analyzing: "Đang phân tích", Analyzed: "Đã phân tích", Checking: "Đang kiểm tra", Checked: "Đã kiểm tra",
      Ran: "Đã chạy", Running: "Đang chạy", Killed: "Đã dừng", "Killed task": "Đã dừng tác vụ",
      Terminated: "Đã dừng", Canceled: "Đã hủy", Rejected: "Đã từ chối", Interrupted: "Bị gián đoạn", Finished: "Đã xong",
      "Running command": "Đang chạy lệnh", "Exploring": "Đang khám phá", "Explored": "Đã khám phá",
      "Working": "Đang xử lý", "Thinking": "Đang suy nghĩ", "Compacting": "Đang nén",
      "Generating": "Đang tạo", "Loading": "Đang tải", "Waiting": "Đang chờ",
      "Preparing": "Đang chuẩn bị", "Executing": "Đang thực thi", "Validating": "Đang xác thực",
      "Building": "Đang dựng", "Testing": "Đang kiểm thử", "Planning": "Đang lập kế hoạch",
      "Reviewing": "Đang xem xét", "Completed": "Hoàn tất", "Failed": "Thất bại", "Done": "Xong"
    },
    "ko": {
      Reading: "읽는 중", Read: "읽음", Editing: "편집 중", Edited: "편집됨",
      Writing: "작성 중", Wrote: "작성됨", Creating: "생성 중", Created: "생성됨",
      Deleting: "삭제 중", Deleted: "삭제됨", Viewing: "보는 중", Viewed: "조회함",
      Listing: "목록 조회 중", Listed: "목록 조회됨", Searching: "검색 중", Searched: "검색됨",
      Analyzing: "분석 중", Analyzed: "분석 완료", Checking: "확인 중", Checked: "확인됨",
      Ran: "실행됨", Running: "실행 중", Killed: "종료됨", "Killed task": "작업 종료됨",
      Terminated: "종료됨", Canceled: "취소됨", Rejected: "거부됨", Interrupted: "중단됨", Finished: "완료됨",
      "Running command": "명령 실행 중", "Exploring": "탐색 중", "Explored": "탐색 완료",
      "Working": "작업 중", "Thinking": "생각 중", "Compacting": "압축 중",
      "Generating": "생성 중", "Loading": "불러오는 중", "Waiting": "대기 중",
      "Preparing": "준비 중", "Executing": "실행 중", "Validating": "검증 중",
      "Building": "빌드 중", "Testing": "테스트 중", "Planning": "계획 중",
      "Reviewing": "검토 중", "Completed": "완료됨", "Failed": "실패함", "Done": "완료"
    },
    "pt-br": {
      Reading: "Lendo", Read: "Leu", Editing: "Editando", Edited: "Editou",
      Writing: "Escrevendo", Wrote: "Escreveu", Creating: "Criando", Created: "Criou",
      Deleting: "Excluindo", Deleted: "Excluiu", Viewing: "Visualizando", Viewed: "Visualizou",
      Listing: "Listando", Listed: "Listou", Searching: "Buscando", Searched: "Buscou",
      Analyzing: "Analisando", Analyzed: "Analisou", Checking: "Verificando", Checked: "Verificou",
      Ran: "Executou", Running: "Executando", Killed: "Encerrado", "Killed task": "Tarefa encerrada",
      Terminated: "Encerrado", Canceled: "Cancelado", Rejected: "Rejeitado", Interrupted: "Interrompido", Finished: "Concluído",
      "Running command": "Executando comando", "Exploring": "Explorando", "Explored": "Explorou",
      "Working": "Trabalhando", "Thinking": "Pensando", "Compacting": "Compactando",
      "Generating": "Gerando", "Loading": "Carregando", "Waiting": "Aguardando",
      "Preparing": "Preparando", "Executing": "Executando", "Validating": "Validando",
      "Building": "Compilando", "Testing": "Testando", "Planning": "Planejando",
      "Reviewing": "Revisando", "Completed": "Concluído", "Failed": "Falhou", "Done": "Concluído"
    },
    "ru": {
      Reading: "Чтение", Read: "Прочитано", Editing: "Редактирование", Edited: "Изменено",
      Writing: "Запись", Wrote: "Записано", Creating: "Создание", Created: "Создано",
      Deleting: "Удаление", Deleted: "Удалено", Viewing: "Просмотр", Viewed: "Просмотрено",
      Listing: "Список", Listed: "Получен список", Searching: "Поиск", Searched: "Найдено",
      Analyzing: "Анализ", Analyzed: "Проанализировано", Checking: "Проверка", Checked: "Проверено",
      Ran: "Выполнено", Running: "Выполнение", Killed: "Остановлено", "Killed task": "Задача остановлена",
      Terminated: "Остановлено", Canceled: "Отменено", Rejected: "Отклонено", Interrupted: "Прервано", Finished: "Завершено",
      "Running command": "Выполнение команды", "Exploring": "Изучение", "Explored": "Изучено",
      "Working": "Работает", "Thinking": "Думает", "Compacting": "Сжатие",
      "Generating": "Генерация", "Loading": "Загрузка", "Waiting": "Ожидание",
      "Preparing": "Подготовка", "Executing": "Выполнение", "Validating": "Проверка",
      "Building": "Сборка", "Testing": "Тестирование", "Planning": "Планирование",
      "Reviewing": "Обзор", "Completed": "Завершено", "Failed": "Ошибка", "Done": "Готово"
    },
    "es": {
      Reading: "Leyendo", Read: "Leído", Editing: "Editando", Edited: "Editado",
      Writing: "Escribiendo", Wrote: "Escrito", Creating: "Creando", Created: "Creado",
      Deleting: "Eliminando", Deleted: "Eliminado", Viewing: "Viendo", Viewed: "Visto",
      Listing: "Listando", Listed: "Listado", Searching: "Buscando", Searched: "Buscado",
      Analyzing: "Analizando", Analyzed: "Analizado", Checking: "Comprobando", Checked: "Comprobado",
      Ran: "Ejecutó", Running: "Ejecutando", Killed: "Detenido", "Killed task": "Tarea detenida",
      Terminated: "Detenido", Canceled: "Cancelado", Rejected: "Rechazado", Interrupted: "Interrumpido", Finished: "Finalizado",
      "Running command": "Ejecutando comando", "Exploring": "Explorando", "Explored": "Explorado",
      "Working": "Trabajando", "Thinking": "Pensando", "Compacting": "Compactando",
      "Generating": "Generando", "Loading": "Cargando", "Waiting": "Esperando",
      "Preparing": "Preparando", "Executing": "Ejecutando", "Validating": "Validando",
      "Building": "Compilando", "Testing": "Probando", "Planning": "Planificando",
      "Reviewing": "Revisando", "Completed": "Completado", "Failed": "Error", "Done": "Listo"
    },
    "de": {
      Reading: "Liest", Read: "Gelesen", Editing: "Bearbeitet", Edited: "Bearbeitet",
      Writing: "Schreibt", Wrote: "Geschrieben", Creating: "Erstellt", Created: "Erstellt",
      Deleting: "Löscht", Deleted: "Gelöscht", Viewing: "Zeigt an", Viewed: "Angesehen",
      Listing: "Listet auf", Listed: "Aufgelistet", Searching: "Sucht", Searched: "Gesucht",
      Analyzing: "Analysiert", Analyzed: "Analysiert", Checking: "Prüft", Checked: "Geprüft",
      Ran: "Ausgeführt", Running: "Läuft", Killed: "Beendet", "Killed task": "Aufgabe beendet",
      Terminated: "Beendet", Canceled: "Abgebrochen", Rejected: "Abgelehnt", Interrupted: "Unterbrochen", Finished: "Abgeschlossen",
      "Running command": "Befehl wird ausgeführt", "Exploring": "Erkundet", "Explored": "Erkundet",
      "Working": "Arbeitet", "Thinking": "Denkt nach", "Compacting": "Komprimiert",
      "Generating": "Generiert", "Loading": "Lädt", "Waiting": "Wartet",
      "Preparing": "Bereitet vor", "Executing": "Führt aus", "Validating": "Validiert",
      "Building": "Erstellt", "Testing": "Testet", "Planning": "Plant",
      "Reviewing": "Prüft", "Completed": "Abgeschlossen", "Failed": "Fehlgeschlagen", "Done": "Fertig"
    },
    "fr": {
      Reading: "Lecture", Read: "Lu", Editing: "Modification", Edited: "Modifié",
      Writing: "Écriture", Wrote: "Écrit", Creating: "Création", Created: "Créé",
      Deleting: "Suppression", Deleted: "Supprimé", Viewing: "Consultation", Viewed: "Consulté",
      Listing: "Listage", Listed: "Listé", Searching: "Recherche", Searched: "Recherché",
      Analyzing: "Analyse", Analyzed: "Analysé", Checking: "Vérification", Checked: "Vérifié",
      Ran: "Exécuté", Running: "Exécution", Killed: "Arrêté", "Killed task": "Tâche arrêtée",
      Terminated: "Arrêté", Canceled: "Annulé", Rejected: "Rejeté", Interrupted: "Interrompu", Finished: "Terminé",
      "Running command": "Exécution de la commande", "Exploring": "Exploration", "Explored": "Exploré",
      "Working": "En cours", "Thinking": "Réflexion", "Compacting": "Compression",
      "Generating": "Génération", "Loading": "Chargement", "Waiting": "En attente",
      "Preparing": "Préparation", "Executing": "Exécution", "Validating": "Validation",
      "Building": "Compilation", "Testing": "Test", "Planning": "Planification",
      "Reviewing": "Revue", "Completed": "Terminé", "Failed": "Échec", "Done": "Terminé"
    },
    "id": {
      Reading: "Membaca", Read: "Dibaca", Editing: "Mengedit", Edited: "Diedit",
      Writing: "Menulis", Wrote: "Ditulis", Creating: "Membuat", Created: "Dibuat",
      Deleting: "Menghapus", Deleted: "Dihapus", Viewing: "Melihat", Viewed: "Dilihat",
      Listing: "Memuat daftar", Listed: "Daftar dimuat", Searching: "Mencari", Searched: "Dicari",
      Analyzing: "Menganalisis", Analyzed: "Dianalisis", Checking: "Memeriksa", Checked: "Diperiksa",
      Ran: "Dijalankan", Running: "Berjalan", Killed: "Dihentikan", "Killed task": "Tugas dihentikan",
      Terminated: "Dihentikan", Canceled: "Dibatalkan", Rejected: "Ditolak", Interrupted: "Terputus", Finished: "Selesai",
      "Running command": "Menjalankan perintah", "Exploring": "Menjelajahi", "Explored": "Dijelajahi",
      "Working": "Bekerja", "Thinking": "Berpikir", "Compacting": "Memadatkan",
      "Generating": "Menghasilkan", "Loading": "Memuat", "Waiting": "Menunggu",
      "Preparing": "Menyiapkan", "Executing": "Menjalankan", "Validating": "Memvalidasi",
      "Building": "Membangun", "Testing": "Menguji", "Planning": "Merencanakan",
      "Reviewing": "Meninjau", "Completed": "Selesai", "Failed": "Gagal", "Done": "Selesai"
    },
    "th": {
      Reading: "กำลังอ่าน", Read: "อ่านแล้ว", Editing: "กำลังแก้ไข", Edited: "แก้ไขแล้ว",
      Writing: "กำลังเขียน", Wrote: "เขียนแล้ว", Creating: "กำลังสร้าง", Created: "สร้างแล้ว",
      Deleting: "กำลังลบ", Deleted: "ลบแล้ว", Viewing: "กำลังดู", Viewed: "ดูแล้ว",
      Listing: "กำลังแสดงรายการ", Listed: "แสดงรายการแล้ว", Searching: "กำลังค้นหา", Searched: "ค้นหาแล้ว",
      Analyzing: "กำลังวิเคราะห์", Analyzed: "วิเคราะห์แล้ว", Checking: "กำลังตรวจสอบ", Checked: "ตรวจสอบแล้ว",
      Ran: "รันแล้ว", Running: "กำลังรัน", Killed: "ยุติแล้ว", "Killed task": "ยุติงานแล้ว",
      Terminated: "ยุติแล้ว", Canceled: "ยกเลิกแล้ว", Rejected: "ปฏิเสธแล้ว", Interrupted: "ถูกขัดจังหวะ", Finished: "เสร็จสิ้น",
      "Running command": "กำลังรันคำสั่ง", "Exploring": "กำลังสำรวจ", "Explored": "สำรวจแล้ว",
      "Working": "กำลังทำงาน", "Thinking": "กำลังคิด", "Compacting": "กำลังบีบอัด",
      "Generating": "กำลังสร้าง", "Loading": "กำลังโหลด", "Waiting": "กำลังรอ",
      "Preparing": "กำลังเตรียม", "Executing": "กำลังดำเนินการ", "Validating": "กำลังตรวจสอบ",
      "Building": "กำลังบิลด์", "Testing": "กำลังทดสอบ", "Planning": "กำลังวางแผน",
      "Reviewing": "กำลังตรวจทาน", "Completed": "เสร็จสิ้น", "Failed": "ล้มเหลว", "Done": "เสร็จแล้ว"
    },
    "it": {
      Reading: "Lettura", Read: "Letto", Editing: "Modifica", Edited: "Modificato",
      Writing: "Scrittura", Wrote: "Scritto", Creating: "Creazione", Created: "Creato",
      Deleting: "Eliminazione", Deleted: "Eliminato", Viewing: "Visualizzazione", Viewed: "Visualizzato",
      Listing: "Elenco", Listed: "Elencato", Searching: "Ricerca", Searched: "Cercato",
      Analyzing: "Analisi", Analyzed: "Analizzato", Checking: "Verifica", Checked: "Verificato",
      Ran: "Eseguito", Running: "In esecuzione", Killed: "Terminato", "Killed task": "Attività terminata",
      Terminated: "Terminato", Canceled: "Annullato", Rejected: "Rifiutato", Interrupted: "Interrotto", Finished: "Completato",
      "Running command": "Esecuzione comando", "Exploring": "Esplorazione", "Explored": "Esplorato",
      "Working": "In esecuzione", "Thinking": "Riflessione", "Compacting": "Compattazione",
      "Generating": "Generazione", "Loading": "Caricamento", "Waiting": "In attesa",
      "Preparing": "Preparazione", "Executing": "Esecuzione", "Validating": "Convalida",
      "Building": "Compilazione", "Testing": "Test", "Planning": "Pianificazione",
      "Reviewing": "Revisione", "Completed": "Completato", "Failed": "Non riuscito", "Done": "Completato"
    },
    "pl": {
      Reading: "Odczytywanie", Read: "Odczytano", Editing: "Edytowanie", Edited: "Edytowano",
      Writing: "Zapisywanie", Wrote: "Zapisano", Creating: "Tworzenie", Created: "Utworzono",
      Deleting: "Usuwanie", Deleted: "Usunięto", Viewing: "Przeglądanie", Viewed: "Przejrzano",
      Listing: "Listowanie", Listed: "Wylistowano", Searching: "Wyszukiwanie", Searched: "Wyszukano",
      Analyzing: "Analizowanie", Analyzed: "Przeanalizowano", Checking: "Sprawdzanie", Checked: "Sprawdzono",
      Ran: "Uruchomiono", Running: "Uruchamianie", Killed: "Zakończono", "Killed task": "Zakończono zadanie",
      Terminated: "Zakończono", Canceled: "Anulowano", Rejected: "Odrzucono", Interrupted: "Przerwano", Finished: "Zakończono",
      "Running command": "Wykonywanie polecenia", "Exploring": "Eksplorowanie", "Explored": "Przejrzano",
      "Working": "Pracuje", "Thinking": "Myśli", "Compacting": "Kompaktowanie",
      "Generating": "Generowanie", "Loading": "Ładowanie", "Waiting": "Oczekiwanie",
      "Preparing": "Przygotowywanie", "Executing": "Wykonywanie", "Validating": "Walidacja",
      "Building": "Budowanie", "Testing": "Testowanie", "Planning": "Planowanie",
      "Reviewing": "Przeglądanie", "Completed": "Ukończono", "Failed": "Niepowodzenie", "Done": "Gotowe"
    },
    "ar": {
      Reading: "جارٍ قراءة", Read: "تمت قراءة", Editing: "جارٍ تعديل", Edited: "تم تعديل",
      Writing: "جارٍ كتابة", Wrote: "تمت كتابة", Creating: "جارٍ إنشاء", Created: "تم إنشاء",
      Deleting: "جارٍ حذف", Deleted: "تم حذف", Viewing: "جارٍ عرض", Viewed: "تم عرض",
      Listing: "جارٍ سرد", Listed: "تم سرد", Searching: "جارٍ البحث", Searched: "تم البحث",
      Analyzing: "جارٍ تحليل", Analyzed: "تم تحليل", Checking: "جارٍ فحص", Checked: "تم فحص",
      Ran: "تم تشغيل", Running: "قيد التشغيل", Killed: "تم إنهاء", "Killed task": "تم إنهاء المهمة",
      Terminated: "تم الإنهاء", Canceled: "تم الإلغاء", Rejected: "تم الرفض", Interrupted: "تمت المقاطعة", Finished: "اكتمل",
      "Running command": "جارٍ تشغيل الأمر", "Exploring": "جارٍ الاستكشاف", "Explored": "تم الاستكشاف",
      "Working": "يعمل", "Thinking": "يفكر", "Compacting": "جارٍ الضغط",
      "Generating": "جارٍ الإنشاء", "Loading": "جارٍ التحميل", "Waiting": "بانتظار",
      "Preparing": "جارٍ التحضير", "Executing": "جارٍ التنفيذ", "Validating": "جارٍ التحقق",
      "Building": "جارٍ البناء", "Testing": "جارٍ الاختبار", "Planning": "جارٍ التخطيط",
      "Reviewing": "جارٍ المراجعة", "Completed": "مكتمل", "Failed": "فشل", "Done": "تم"
    },
    "uk": {
      Reading: "Читання", Read: "Прочитано", Editing: "Редагування", Edited: "Відредаговано",
      Writing: "Запис", Wrote: "Записано", Creating: "Створення", Created: "Створено",
      Deleting: "Видалення", Deleted: "Видалено", Viewing: "Перегляд", Viewed: "Переглянуто",
      Listing: "Перелік", Listed: "Отримано перелік", Searching: "Пошук", Searched: "Знайдено",
      Analyzing: "Аналіз", Analyzed: "Проаналізовано", Checking: "Перевірка", Checked: "Перевірено",
      Ran: "Виконано", Running: "Виконання", Killed: "Зупинено", "Killed task": "Завдання зупинено",
      Terminated: "Зупинено", Canceled: "Скасовано", Rejected: "Відхилено", Interrupted: "Перервано", Finished: "Завершено",
      "Running command": "Виконання команди", "Exploring": "Дослідження", "Explored": "Досліджено",
      "Working": "Працює", "Thinking": "Міркує", "Compacting": "Стиснення",
      "Generating": "Генерація", "Loading": "Завантаження", "Waiting": "Очікування",
      "Preparing": "Підготовка", "Executing": "Виконання", "Validating": "Перевірка",
      "Building": "Збирання", "Testing": "Тестування", "Planning": "Планування",
      "Reviewing": "Перевірка", "Completed": "Завершено", "Failed": "Помилка", "Done": "Готово"
    },
    "he": {
      Reading: "קורא", Read: "נקרא", Editing: "עורך", Edited: "נערך",
      Writing: "כותב", Wrote: "נכתב", Creating: "יוצר", Created: "נוצר",
      Deleting: "מוחק", Deleted: "נמחק", Viewing: "מציג", Viewed: "נצפה",
      Listing: "מפרט", Listed: "פורט", Searching: "מחפש", Searched: "נמצא",
      Analyzing: "מנתח", Analyzed: "נותח", Checking: "בודק", Checked: "נבדק",
      Ran: "הורץ", Running: "פועל", Killed: "הופסק", "Killed task": "המשימה הופסקה",
      Terminated: "הופסק", Canceled: "בוטל", Rejected: "נדחה", Interrupted: "הופרע", Finished: "הסתיים",
      "Running command": "מריץ פקודה", "Exploring": "חוקר", "Explored": "נחקר",
      "Working": "עובד", "Thinking": "חושב", "Compacting": "דוחס",
      "Generating": "מייצר", "Loading": "טוען", "Waiting": "ממתין",
      "Preparing": "מכין", "Executing": "מבצע", "Validating": "מאמת",
      "Building": "בונה", "Testing": "בודק", "Planning": "מתכנן",
      "Reviewing": "סוקר", "Completed": "הושלם", "Failed": "נכשל", "Done": "בוצע"
    },
    "ms": {
      Reading: "Membaca", Read: "Dibaca", Editing: "Menyunting", Edited: "Disunting",
      Writing: "Menulis", Wrote: "Ditulis", Creating: "Mencipta", Created: "Dicipta",
      Deleting: "Memadam", Deleted: "Dipadam", Viewing: "Melihat", Viewed: "Dilihat",
      Listing: "Menyenaraikan", Listed: "Disenaraikan", Searching: "Mencari", Searched: "Dicari",
      Analyzing: "Menganalisis", Analyzed: "Dianalisis", Checking: "Menyemak", Checked: "Disemak",
      Ran: "Dijalankan", Running: "Berjalan", Killed: "Dihentikan", "Killed task": "Tugas dihentikan",
      Terminated: "Dihentikan", Canceled: "Dibatalkan", Rejected: "Ditolak", Interrupted: "Terganggu", Finished: "Selesai",
      "Running command": "Menjalankan arahan", "Exploring": "Meneroka", "Explored": "Diteroka",
      "Working": "Sedang bekerja", "Thinking": "Sedang berfikir", "Compacting": "Memadatkan",
      "Generating": "Menjana", "Loading": "Memuatkan", "Waiting": "Menunggu",
      "Preparing": "Menyediakan", "Executing": "Melaksanakan", "Validating": "Mengesahkan",
      "Building": "Membina", "Testing": "Menguji", "Planning": "Merancang",
      "Reviewing": "Menyemak", "Completed": "Selesai", "Failed": "Gagal", "Done": "Selesai"
    }
  };

  const RE_LOCAL_DURATION_LABEL = /^(Worked|Thought|Thinking|Running|Searched|Analyzed|Explored)\s+for\s+(\d+(?:\.\d+)?\s*(?:ms|s|m(?:\s*\d+s)?|h(?:\s*\d+m)?|seconds?|mins?|minutes?))$/i;
  const RE_LOCAL_COUNT_LABEL = /^(Analyzed|Read|Edited|Searched|Checked|Listed|Viewed|Created|Deleted|Modified|Updated|Inspected|Explored|Ran|Executed)\s+(\d+)\s+(files?|directories|directory|folders?|items?|matches?|match|results?|commands?|tools?|steps?|lines?|changes?)$/i;

  const LOCAL_DURATION_VERB = {
    "zh": { worked: "已工作", thought: "已思考", thinking: "思考中", running: "已运行", searched: "已搜索", analyzed: "已分析", explored: "已探索" },
    "zh-hant": { worked: "已工作", thought: "已思考", thinking: "思考中", running: "已執行", searched: "已搜尋", analyzed: "已分析", explored: "已探索" },
    "ja": { worked: "作業完了", thought: "思考完了", thinking: "思考中", running: "実行中", searched: "検索完了", analyzed: "分析完了", explored: "探索完了" },
    "ko": { worked: "작업 완료", thought: "생각함", thinking: "생각 중", running: "실행 중", searched: "검색함", analyzed: "분석함", explored: "탐색함" },
    "tr": { worked: "Çalışıldı", thought: "Düşünüldü", thinking: "Düşünüyor", running: "Çalışıyor", searched: "Arandı", analyzed: "İncelendi", explored: "Keşfedildi" },
    "vi": { worked: "Đã xử lý", thought: "Đã suy nghĩ", thinking: "Đang suy nghĩ", running: "Đang chạy", searched: "Đã tìm", analyzed: "Đã phân tích", explored: "Đã khám phá" },
    "pt-br": { worked: "Trabalhou por", thought: "Pensou por", thinking: "Pensando há", running: "Executando há", searched: "Buscou por", analyzed: "Analisou por", explored: "Explorou por" },
    "ru": { worked: "Работа:", thought: "Размышление:", thinking: "Думает:", running: "Выполнение:", searched: "Поиск:", analyzed: "Анализ:", explored: "Изучение:" },
    "es": { worked: "Trabajó", thought: "Pensó", thinking: "Pensando", running: "Ejecutando", searched: "Buscó", analyzed: "Analizó", explored: "Exploró" },
    "de": { worked: "Bearbeitet:", thought: "Nachgedacht:", thinking: "Denkt nach:", running: "Läuft:", searched: "Gesucht:", analyzed: "Analysiert:", explored: "Erkundet:" },
    "fr": { worked: "Travail :", thought: "Réflexion :", thinking: "Réflexion :", running: "Exécution :", searched: "Recherche :", analyzed: "Analyse :", explored: "Exploration :" },
    "id": { worked: "Bekerja selama", thought: "Berpikir selama", thinking: "Berpikir", running: "Berjalan", searched: "Mencari", analyzed: "Menganalisis", explored: "Menjelajahi" },
    "th": { worked: "ทำงานแล้ว", thought: "คิดแล้ว", thinking: "กำลังคิด", running: "กำลังรัน", searched: "ค้นหาแล้ว", analyzed: "วิเคราะห์แล้ว", explored: "สำรวจแล้ว" },
    "it": { worked: "Lavoro:", thought: "Riflessione:", thinking: "Riflessione:", running: "Esecuzione:", searched: "Ricerca:", analyzed: "Analisi:", explored: "Esplorazione:" },
    "pl": { worked: "Praca:", thought: "Myślenie:", thinking: "Myśli:", running: "Wykonywanie:", searched: "Wyszukiwanie:", analyzed: "Analiza:", explored: "Eksploracja:" },
    "ar": { worked: "عمل لمدة", thought: "فكّر لمدة", thinking: "يفكر منذ", running: "قيد التشغيل لمدة", searched: "بحث لمدة", analyzed: "حلّل لمدة", explored: "استكشف لمدة" },
    "uk": { worked: "Робота:", thought: "Міркування:", thinking: "Міркує:", running: "Виконання:", searched: "Пошук:", analyzed: "Аналіз:", explored: "Дослідження:" },
    "he": { worked: "עבד במשך", thought: "חשב במשך", thinking: "חושב כבר", running: "פועל במשך", searched: "חיפש במשך", analyzed: "ניתח במשך", explored: "חקר במשך" },
    "ms": { worked: "Bekerja selama", thought: "Berfikir selama", thinking: "Berfikir", running: "Berjalan selama", searched: "Mencari selama", analyzed: "Menganalisis selama", explored: "Meneroka selama" }
  };

  const LOCAL_COUNT_NOUN = {
    "zh": { file: "个文件", directory: "个目录", folder: "个文件夹", item: "项", match: "处匹配", result: "条结果", command: "条命令", tool: "个工具", step: "个步骤", line: "行", change: "处更改" },
    "zh-hant": { file: "個檔案", directory: "個目錄", folder: "個資料夾", item: "項", match: "處符合", result: "筆結果", command: "條指令", tool: "個工具", step: "個步驟", line: "行", change: "處變更" },
    "ja": { file: "件のファイル", directory: "件のディレクトリ", folder: "件のフォルダ", item: "件", match: "件の一致", result: "件の結果", command: "件のコマンド", tool: "件のツール", step: "ステップ", line: "行", change: "件の変更" },
    "ko": { file: "개 파일", directory: "개 디렉터리", folder: "개 폴더", item: "개 항목", match: "개 일치", result: "개 결과", command: "개 명령", tool: "개 도구", step: "단계", line: "줄", change: "개 변경" }
  };
  const LOCAL_EXTRA_PAST_VERB = {
    "zh": { modified: "已修改", updated: "已更新", inspected: "已检查", ran: "已运行", executed: "已执行" },
    "zh-hant": { modified: "已修改", updated: "已更新", inspected: "已檢查", ran: "已執行", executed: "已執行" },
    "ja": { modified: "変更済み", updated: "更新済み", inspected: "確認済み", ran: "実行済み", executed: "実行済み" },
    "ko": { modified: "수정됨", updated: "업데이트됨", inspected: "확인됨", ran: "실행됨", executed: "실행됨" }
  };

  // 0-token local translations for Antigravity ctd() tool-group summary clauses
  // (e.g. "Explored file", "Explored files, ran commands", "Edited files, checked memory")
  const LOCAL_TOOL_GROUP_CLAUSES = {
    "zh": {
      "explored": "已探索", "explored file": "浏览文件", "explored files": "浏览文件",
      "explored artifact": "浏览产物", "explored artifacts": "浏览产物",
      "ran command": "运行命令", "ran commands": "运行命令",
      "edited file": "编辑文件", "edited files": "编辑文件",
      "edited artifact": "编辑产物", "edited artifacts": "编辑产物",
      "editing file": "正在编辑文件", "editing files": "正在编辑文件",
      "editing artifact": "正在编辑产物", "editing artifacts": "正在编辑产物",
      "checked memory": "检查记忆", "checked memories": "检查记忆",
      "updated memory": "更新记忆", "updated memories": "更新记忆"
    },
    "zh-hant": {
      "explored": "已探索", "explored file": "瀏覽檔案", "explored files": "瀏覽檔案",
      "explored artifact": "瀏覽產物", "explored artifacts": "瀏覽產物",
      "ran command": "執行指令", "ran commands": "執行指令",
      "edited file": "編輯檔案", "edited files": "編輯檔案",
      "edited artifact": "編輯產物", "edited artifacts": "編輯產物",
      "editing file": "正在編輯檔案", "editing files": "正在編輯檔案",
      "editing artifact": "正在編輯產物", "editing artifacts": "正在編輯產物",
      "checked memory": "檢查記憶", "checked memories": "檢查記憶",
      "updated memory": "更新記憶", "updated memories": "更新記憶"
    },
    "ja": {
      "explored": "探索済み", "explored file": "ファイルを探索", "explored files": "ファイルを探索",
      "explored artifact": "成果物を探索", "explored artifacts": "成果物を探索",
      "ran command": "コマンドを実行", "ran commands": "コマンドを実行",
      "edited file": "ファイルを編集", "edited files": "ファイルを編集",
      "edited artifact": "成果物を編集", "edited artifacts": "成果物を編集",
      "editing file": "ファイルを編集中", "editing files": "ファイルを編集中",
      "editing artifact": "成果物を編集中", "editing artifacts": "成果物を編集中",
      "checked memory": "メモリを確認", "checked memories": "メモリを確認",
      "updated memory": "メモリを更新", "updated memories": "メモリを更新"
    },
    "ko": {
      "explored": "탐색 완료", "explored file": "파일 탐색", "explored files": "파일 탐색",
      "explored artifact": "아티팩트 탐색", "explored artifacts": "아티팩트 탐색",
      "ran command": "명령 실행", "ran commands": "명령 실행",
      "edited file": "파일 편집", "edited files": "파일 편집",
      "edited artifact": "아티팩트 편집", "edited artifacts": "아티팩트 편집",
      "editing file": "파일 편집 중", "editing files": "파일 편집 중",
      "editing artifact": "아티팩트 편집 중", "editing artifacts": "아티팩트 편집 중",
      "checked memory": "메모리 확인", "checked memories": "메모리 확인",
      "updated memory": "메모리 업데이트", "updated memories": "메모리 업데이트"
    }
  };
  const LOCAL_FINISHED_SUBJECTS = {
    "zh": { "background command": "后台命令", "background task": "后台任务", "command": "命令", "task": "任务", "agent": "智能体", "subagent": "子智能体", "script": "脚本", "build": "构建", "test": "测试", "tests": "测试" },
    "zh-hant": { "background command": "背景指令", "background task": "背景任務", "command": "指令", "task": "任務", "agent": "智能體", "subagent": "子智能體", "script": "腳本", "build": "建置", "test": "測試", "tests": "測試" },
    "ja": { "background command": "バックグラウンドコマンド", "background task": "バックグラウンドタスク", "command": "コマンド", "task": "タスク", "agent": "エージェント", "subagent": "サブエージェント", "script": "スクリプト", "build": "ビルド", "test": "テスト", "tests": "テスト" },
    "ko": { "background command": "백그라운드 명령", "background task": "백그라운드 작업", "command": "명령", "task": "작업", "agent": "에이전트", "subagent": "하위 에이전트", "script": "스크립트", "build": "빌드", "test": "테스트", "tests": "테스트" }
  };
  const RE_LOCAL_KILLED_TASK = /^Killed\s+task\s+(.+)$/i;
  const RE_LOCAL_FINISHED_BANNER = /^(.+?)\s+finished([.。!?]?)$/i;
  const RE_LOCAL_RAN_CMD_PREFIX = /^(Ran|Running|Executed|Executing)\s+command(?::\s*(.+))?$/i;
  const RE_LOCAL_RAN_SHELL = /^(Ran|Running|Executed|Executing)\s+(.+)$/;

  function tryLocalToolGroupSummary(t, mapKey) {
    const clauseMap = LOCAL_TOOL_GROUP_CLAUSES[mapKey];
    if (!clauseMap) return null;
    const hasOwn = Object.prototype.hasOwnProperty;
    const parts = t.split(/\s*,\s*/);
    if (!parts.length) return null;
    const translated = [];
    for (let i = 0; i < parts.length; i++) {
      const key = parts[i].trim().toLowerCase();
      if (!key || !hasOwn.call(clauseMap, key)) return null;
      translated.push(clauseMap[key]);
    }
    const sep = (mapKey === "zh" || mapKey === "zh-hant") ? "，" : (mapKey === "ja" ? "、" : ", ");
    return translated.join(sep);
  }

  function normalizeCountNounKey(rawNoun) {
    const n = String(rawNoun || "").toLowerCase();
    if (n.startsWith("file")) return "file";
    if (n.startsWith("director")) return "directory";
    if (n.startsWith("folder")) return "folder";
    if (n.startsWith("item")) return "item";
    if (n.startsWith("match")) return "match";
    if (n.startsWith("result")) return "result";
    if (n.startsWith("command")) return "command";
    if (n.startsWith("tool")) return "tool";
    if (n.startsWith("step")) return "step";
    if (n.startsWith("line")) return "line";
    if (n.startsWith("change")) return "change";
    return "";
  }

  function tryLocalToolLabelTranslate(raw, targetLang) {
    const t = String(raw || "").trim();
    if (!t) return null;
    const lowerLang = String(targetLang || "").toLowerCase().replace(/_/g, "-");
    const mapKey = lowerLang.startsWith("zh-hant") || lowerLang.startsWith("zh-tw") || lowerLang.startsWith("zh-hk") || lowerLang.startsWith("zh-mo")
      ? "zh-hant"
      : (lowerLang.startsWith("zh")
        ? "zh"
        : (lowerLang.startsWith("ja")
          ? "ja"
          : (lowerLang.startsWith("tr")
            ? "tr"
            : (lowerLang.startsWith("vi")
              ? "vi"
              : (lowerLang.startsWith("ko")
                ? "ko"
                : (lowerLang.startsWith("pt")
                  ? "pt-br"
                  : (lowerLang.startsWith("ru")
                    ? "ru"
                    : (lowerLang.startsWith("es")
                      ? "es"
                      : (lowerLang.startsWith("de")
                        ? "de"
                        : (lowerLang === "fr" || lowerLang.startsWith("fr-")
                          ? "fr"
                          : (lowerLang === "id" || lowerLang.startsWith("id-") || lowerLang === "in" || lowerLang.startsWith("in-")
                            ? "id"
                            : (lowerLang === "th" || lowerLang.startsWith("th-")
                              ? "th"
                              : (lowerLang === "it" || lowerLang.startsWith("it-")
                                ? "it"
                                : (lowerLang === "pl" || lowerLang.startsWith("pl-")
                                  ? "pl"
                                  : (lowerLang === "ar" || lowerLang.startsWith("ar-")
                                    ? "ar"
                                    : (lowerLang === "uk" || lowerLang.startsWith("uk-")
                                      ? "uk"
                                      : (lowerLang === "he" || lowerLang.startsWith("he-") || lowerLang === "iw" || lowerLang.startsWith("iw-")
                                        ? "he"
                                        : (lowerLang === "ms" || lowerLang.startsWith("ms-") ? "ms" : ""))))))))))))))))));
    if (!mapKey) return null;
    const hasOwn = Object.prototype.hasOwnProperty;
    const dict = LOCAL_VERB_MAPS[mapKey];
    if (hasOwn.call(dict, t)) return dict[t];
    // Handle trailing ellipsis on exact status words (e.g. "Working...", "Thinking…", "Generating...")
    const strippedEllipsis = t.replace(/(?:\.\.\.|…)+$/, "").trim();
    if (strippedEllipsis && strippedEllipsis !== t && hasOwn.call(dict, strippedEllipsis)) {
      return dict[strippedEllipsis] + "…";
    }
    const m = LOCAL_FILE_VERB_RE.exec(t);
    if (m && hasOwn.call(dict, m[1])) {
      if (mapKey === "ja") return m[2] + " を" + dict[m[1]];
      if (mapKey === "ko") return m[2] + " " + dict[m[1]];
      return dict[m[1]] + " " + m[2];
    }
    // 0-token ctd() tool-group summaries (e.g. "Explored file", "Explored files, ran commands")
    const grpSummary = tryLocalToolGroupSummary(t, mapKey);
    if (grpSummary) return grpSummary;
    // 0-token "Killed task <name>" (preserves task/command identifier verbatim)
    const mk = RE_LOCAL_KILLED_TASK.exec(t);
    if (mk && hasOwn.call(dict, "Killed task")) {
      return dict["Killed task"] + " " + mk[1].trim();
    }
    const isShellCmd = (s) => (typeof looksLikeShellCommand === "function" ? looksLikeShellCommand(s) : false);
    const needsTr = (s) => (typeof needsTranslation === "function" ? needsTranslation(s, targetLang) : true);
    // 0-token "Ran command" / "Ran command: <cmd>" when command body is a shell/code snippet
    const mrc = RE_LOCAL_RAN_CMD_PREFIX.exec(t);
    if (mrc) {
      const rawV = mrc[1].toLowerCase();
      const vLabel = rawV === "running" || rawV === "executing"
        ? (dict["Running command"] || dict.Running || "")
        : ((LOCAL_TOOL_GROUP_CLAUSES[mapKey] && LOCAL_TOOL_GROUP_CLAUSES[mapKey]["ran command"]) || dict.Ran || "");
      if (vLabel) {
        const rest = (mrc[2] || "").trim();
        if (!rest) return vLabel;
        if (isShellCmd(rest) || (rest.startsWith("`") && rest.endsWith("`"))) {
          return vLabel + ": " + rest;
        }
      }
    }
    // 0-token "Ran <shell command>" (without "command:" colon, e.g. "Ran Get-ChildItem | Select-Object Name")
    const mrs = RE_LOCAL_RAN_SHELL.exec(t);
    if (mrs) {
      const rest = mrs[2].trim();
      if (isShellCmd(rest) || (rest.startsWith("`") && rest.endsWith("`"))) {
        const rawV = mrs[1].toLowerCase();
        const vLabel = rawV === "running" || rawV === "executing"
          ? (dict.Running || dict.Executing || "")
          : (dict.Ran || "");
        if (vLabel) return vLabel + " " + rest;
      }
    }
    // 0-token "<subject> finished" task completion banners
    const mf = RE_LOCAL_FINISHED_BANNER.exec(t);
    if (mf && hasOwn.call(dict, "Finished")) {
      const subj = mf[1].trim();
      const subjMap = LOCAL_FINISHED_SUBJECTS[mapKey];
      const subjTr = subjMap && hasOwn.call(subjMap, subj.toLowerCase()) ? subjMap[subj.toLowerCase()] : "";
      if (subjTr) {
        return subjTr + (mapKey === "zh" || mapKey === "zh-hant" || mapKey === "ja" ? "" : " ") + dict.Finished;
      }
      // Only localize the "finished" suffix locally when the subject is a command/code/already-localized token
      // (avoid producing half-translated natural-language English banners).
      if (subj.length <= 140 && (isShellCmd(subj) || !needsTr(subj))) {
        return subj + " " + dict.Finished;
      }
    }
    // 0-token dynamic duration labels (e.g. "Worked for 12s", "Thought for 5s", "Running for 1m 20s")
    const md = RE_LOCAL_DURATION_LABEL.exec(t);
    if (md) {
      const vKey = md[1].toLowerCase();
      const dur = md[2].trim();
      const vMap = LOCAL_DURATION_VERB[mapKey];
      if (vMap && hasOwn.call(vMap, vKey)) {
        return vMap[vKey] + " " + dur;
      }
    }
    // 0-token dynamic count labels (e.g. "Analyzed 4 files", "Ran 3 commands", "Searched 12 results")
    const mc = RE_LOCAL_COUNT_LABEL.exec(t);
    if (mc) {
      const nounKey = normalizeCountNounKey(mc[3]);
      const nounMap = LOCAL_COUNT_NOUN[mapKey];
      if (nounKey && nounMap && hasOwn.call(nounMap, nounKey)) {
        const rawVerb = mc[1];
        const verbCap = rawVerb.charAt(0).toUpperCase() + rawVerb.slice(1).toLowerCase();
        const extraMap = LOCAL_EXTRA_PAST_VERB[mapKey];
        const extraVerb = extraMap && hasOwn.call(extraMap, rawVerb.toLowerCase()) ? extraMap[rawVerb.toLowerCase()] : "";
        const trVerb = (hasOwn.call(dict, verbCap) ? dict[verbCap] : "") || extraVerb;
        if (trVerb) {
          if (mapKey === "ja") return mc[2] + nounMap[nounKey] + "を" + trVerb;
          if (mapKey === "ko") return mc[2] + nounMap[nounKey] + " " + trVerb;
          return trVerb + " " + mc[2] + " " + nounMap[nounKey];
        }
      }
    }
    return null;
  }

  function isElementNearViewport(el) {
    if (!el || !el.isConnected || document.visibilityState !== "visible") return false;
    const rect = el.getBoundingClientRect();
    if (rect.width === 0 && rect.height === 0) return false;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    return rect.bottom >= -140 && rect.top <= vh + 140;
  }

  const RE_TRAILING_ELAPSED = /(\s*·\s*\d+(?:h\s*\d+m|m\s*\d+s|[hms])|\s*\(\d+(?:h\s*\d+m|m\s*\d+s|[hms])\))$/i;

  function queueInlineTextNode(textNode, sourceModule, kind) {
    if (!textNode || textNode.nodeType !== 3 || !textNode.isConnected) return;
    if (isInsideProtectedTag(textNode)) return;
    const parent = textNode.parentElement;
    if (parent && (parent.classList.contains("sr-only") || parent.getAttribute("aria-hidden") === "true")) return;
    // Wait for Antigravity's ~250ms slot-transition animation ([data-slot]) to settle into the full text node
    if (parent && parent.closest && parent.closest("[data-slot]")) {
      if (!state.slotRetryTimer) {
        state.slotRetryTimer = setTimeout(() => {
          state.slotRetryTimer = null;
          scheduleDomScan();
        }, 280);
      }
      return;
    }

    const raw = textNode.nodeValue || "";
    const rawTrimmed = raw.trim();
    if (!rawTrimmed) return;

    const prev = state.textOrigMap.get(textNode);
    if (prev && raw === prev.tr) {
      return; // Already showing our translation
    }

    let trimmed = rawTrimmed;
    let timerSuffix = "";
    if (kind === "focus" || kind === "tool_title") {
      const mElapsed = RE_TRAILING_ELAPSED.exec(rawTrimmed);
      if (mElapsed && mElapsed.index > 0) {
        trimmed = rawTrimmed.slice(0, mElapsed.index).trim();
        timerSuffix = mElapsed[1];
      }
    }

    const lang = effectiveTargetLang();
    if (isEnglishTarget(lang)) return;

    // 0ms / 0-token local translation BEFORE needsTranslation so short verbs like "Ran" (3 chars),
    // "Ran foo.sh", "Explored file", "Killed task ...", and "... finished" are never dropped by length>=4.
    if (kind === "tool_title" || kind === "focus") {
      const localTr = tryLocalToolLabelTranslate(trimmed, lang);
      if (localTr) {
        applyTranslatedTextNode(textNode, rawTrimmed, localTr + timerSuffix, kind);
        return;
      }
    }

    if (!needsTranslation(trimmed, lang)) return;

    const ck = getCacheKey(kind, lang, trimmed);
    if (state.cache.has(ck)) {
      applyTranslatedTextNode(textNode, rawTrimmed, state.cache.get(ck) + timerSuffix, kind);
      return;
    }
    const failUntil = state.failedUntil.get(ck) || 0;
    if (Date.now() < failUntil) return;

    const bucketKey = sourceModule + "|" + kind;
    let bucket = state.inlineQueues.get(bucketKey);
    if (!bucket) {
      bucket = new Map();
      state.inlineQueues.set(bucketKey, bucket);
    }
    let set = bucket.get(trimmed);
    if (!set) {
      set = new Set();
      bucket.set(trimmed, set);
    }
    set.add({ node: textNode, rawTrimmed: rawTrimmed, timerSuffix: timerSuffix, kind: kind });

    if (!state.inlineTimer) {
      state.inlineTimer = setTimeout(flushInlineQueues, 140);
    }
  }

  function flushInlineQueues() {
    state.inlineTimer = null;
    if (!state.loaded) return;
    const lang = effectiveTargetLang();
    if (isEnglishTarget(lang)) {
      state.inlineQueues.clear();
      state.blockQueues.clear();
      return;
    }

    const textBuckets = Array.from(state.inlineQueues.entries());
    const blockBuckets = Array.from(state.blockQueues.entries());
    state.inlineQueues.clear();
    state.blockQueues.clear();

    const allBucketKeys = new Set();
    textBuckets.forEach(([k]) => allBucketKeys.add(k));
    blockBuckets.forEach(([k]) => allBucketKeys.add(k));
    const textBucketMap = new Map(textBuckets);
    const blockBucketMap = new Map(blockBuckets);

    for (const bucketKey of allBucketKeys) {
      const parts = bucketKey.split("|");
      const sourceModule = parts[0];
      const kind = parts[1];
      if (!isKindEnabled(kind)) continue;

      const batchItems = [];
      const nodesById = new Map();
      const blocksById = new Map();
      let idx = 0;

      const textMap = textBucketMap.get(bucketKey);
      let hasOverflow = false;
      if (textMap) {
        for (const [orig, entrySet] of textMap.entries()) {
          const liveEntries = Array.from(entrySet).filter((e) => e && e.node && e.node.isConnected);
          if (!liveEntries.length) continue;
          const ck = getCacheKey(kind, lang, orig);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveEntries.forEach((e) => applyTranslatedTextNode(e.node, e.rawTrimmed, cached + (e.timerSuffix || ""), kind));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          if (batchItems.length >= 16) {
            let requeueBucket = state.inlineQueues.get(bucketKey);
            if (!requeueBucket) {
              requeueBucket = new Map();
              state.inlineQueues.set(bucketKey, requeueBucket);
            }
            let requeueSet = requeueBucket.get(orig);
            if (!requeueSet) {
              requeueSet = new Set();
              requeueBucket.set(orig, requeueSet);
            }
            liveEntries.forEach((e) => requeueSet.add(e));
            hasOverflow = true;
            continue;
          }
          state.inFlight.add(ck);
          const id = "i" + (idx++);
          batchItems.push({ id: id, text: orig, ck: ck });
          nodesById.set(id, { orig: orig, ck: ck, entries: liveEntries });
        }
      }

      const blockMap = blockBucketMap.get(bucketKey);
      if (blockMap) {
        for (const [origSer, entrySet] of blockMap.entries()) {
          const liveBlocks = Array.from(entrySet).filter((e) => e && e.blk && e.blk.isConnected);
          if (!liveBlocks.length) continue;
          const ck = getCacheKey(kind, lang, origSer);
          if (state.cache.has(ck)) {
            const cached = state.cache.get(ck);
            liveBlocks.forEach((e) => applyTranslatedProseBlock(e, cached));
            continue;
          }
          if (state.inFlight.has(ck)) continue;
          if (batchItems.length >= 16) {
            let requeueBucket = state.blockQueues.get(bucketKey);
            if (!requeueBucket) {
              requeueBucket = new Map();
              state.blockQueues.set(bucketKey, requeueBucket);
            }
            let requeueSet = requeueBucket.get(origSer);
            if (!requeueSet) {
              requeueSet = new Set();
              requeueBucket.set(origSer, requeueSet);
            }
            liveBlocks.forEach((e) => requeueSet.add(e));
            hasOverflow = true;
            continue;
          }
          state.inFlight.add(ck);
          const id = "b" + (idx++);
          batchItems.push({ id: id, text: origSer, ck: ck });
          blocksById.set(id, { orig: origSer, ck: ck, entries: liveBlocks });
        }
      }

      if (hasOverflow && !state.inlineTimer) {
        state.inlineTimer = setTimeout(flushInlineQueues, 180);
      }

      if (!batchItems.length) continue;

      let batchCascadeId = "";
      for (const info of nodesById.values()) {
        if (info && info.entries && info.entries.length) {
          const cid = resolveNodeCascadeId(info.entries[0].node);
          if (cid) { batchCascadeId = cid; break; }
        }
      }
      if (!batchCascadeId) {
        for (const bInfo of blocksById.values()) {
          if (bInfo && bInfo.entries && bInfo.entries.length) {
            const cid = resolveNodeCascadeId(bInfo.entries[0].blk);
            if (cid) { batchCascadeId = cid; break; }
          }
        }
      }

      callTranslateAPI(sourceModule, kind, batchItems, false, batchCascadeId)
        .then((translations) => {
          const stillActive = isKindEnabled(kind) && effectiveTargetLang() === lang;
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            const tr = translations && translations[it.id];
            if (tr && tr.trim()) {
              const cleanTr = tr.trim();
              setCache(it.ck, cleanTr);
              if (!stillActive) continue;
              const info = nodesById.get(it.id);
              if (info) {
                info.entries.forEach((e) => {
                  const cur = (e.node.nodeValue || "").trim();
                  if (cur === e.rawTrimmed || cur.startsWith(info.orig)) {
                    const mCur = RE_TRAILING_ELAPSED.exec(cur);
                    const curSuffix = (mCur && mCur.index > 0) ? mCur[1] : (e.timerSuffix || "");
                    applyTranslatedTextNode(e.node, cur || e.rawTrimmed, cleanTr + curSuffix, kind);
                  }
                });
              }
              const bInfo = blocksById.get(it.id);
              if (bInfo) {
                bInfo.entries.forEach((e) => {
                  applyTranslatedProseBlock(e, cleanTr);
                });
              }
            } else {
              recordFailedUntil(it.ck, FAIL_BACKOFF_MS);
            }
          }
        })
        .catch((err) => {
          const backoffMs = (err && err.status === 429) ? RATE_LIMIT_BACKOFF_MS : NETWORK_FAIL_BACKOFF_MS;
          for (const it of batchItems) {
            state.inFlight.delete(it.ck);
            recordFailedUntil(it.ck, backoffMs);
          }
        });
    }
  }

  function resolveNodeCascadeId(node) {
    const el = node && node.nodeType === 1 ? node : (node ? node.parentElement : null);
    if (el && el.closest) {
      const host = el.closest('[data-testid="side-question-tab-conversation"][data-cascade-id], [data-testid="side-question-panel"][data-cascade-id], [data-testid="side-question-row"][data-cascade-id]');
      if (host) {
        const cid = (host.getAttribute("data-cascade-id") || "").trim();
        if (cid) return cid;
      }
      const tabBtn = el.closest('button[data-tab-id^="side_question__"]');
      if (tabBtn) {
        const rawTabId = (tabBtn.getAttribute("data-tab-id") || "").trim();
        const cid = rawTabId.slice("side_question__".length);
        if (cid && cid !== "draft" && !cid.startsWith("draft__")) return cid;
      }
    }
    return getActiveCascadeId();
  }

  function collectLeafTextNodes(rootEl) {
    const out = [];
    if (!rootEl) return out;
    const walker = document.createTreeWalker(rootEl, NodeFilter.SHOW_TEXT);
    let n;
    while ((n = walker.nextNode())) {
      if (n.nodeValue && n.nodeValue.trim()) {
        out.push(n);
      }
    }
    return out;
  }

  function findThinkingPanel(triggerBtn) {
    if (!triggerBtn || triggerBtn.getAttribute("aria-expanded") !== "true") return null;
    // j4 / J0 renders trigger button and content region inside the same wrapper div
    let wrapper = triggerBtn.parentElement;
    for (let depth = 0; depth < 3 && wrapper; depth++) {
      const panel = wrapper.querySelector('[data-testid="thinking-collapsible-content"], .cursor-edit, .border-l.border-border');
      if (panel && !triggerBtn.contains(panel)) return panel;
      wrapper = wrapper.parentElement;
    }
    return null;
  }

  function extractThoughtParagraphs(sourceRoot) {
    if (!sourceRoot) return [];
    const blocks = sourceRoot.querySelectorAll("p, li, h1, h2, h3, h4, blockquote");
    const out = [];
    if (blocks.length > 0) {
      blocks.forEach((el) => {
        if (el.closest("pre")) return;
        // Skip parent block if it wraps child blocks we already collect
        if (el.tagName === "LI" && el.querySelector("p")) return;
        const txt = (el.textContent || "").trim();
        if (txt) out.push(txt);
      });
    }
    if (out.length === 0) {
      const raw = (sourceRoot.textContent || "").trim();
      if (raw) {
        raw.split(/\n{2,}/).forEach((p) => {
          const t = p.trim();
          if (t) out.push(t);
        });
      }
    }
    return out;
  }

  function getThoughtSourceNodes(panelEl) {
    if (!panelEl) return [];
    const nodes = [];
    for (let i = 0; i < panelEl.children.length; i++) {
      const ch = panelEl.children[i];
      if (ch && ch.getAttribute("data-mgy-ai-ui") !== "1") {
        nodes.push(ch);
      }
    }
    return nodes;
  }

  function extractThoughtParagraphsFromNodes(sourceNodes) {
    const out = [];
    for (let i = 0; i < sourceNodes.length; i++) {
      const node = sourceNodes[i];
      if (!node) continue;
      if (/^(P|LI|H1|H2|H3|H4|BLOCKQUOTE)$/.test(node.tagName || "")) {
        const txt = (node.textContent || "").trim();
        if (txt) out.push(txt);
      } else {
        const paras = extractThoughtParagraphs(node);
        for (let j = 0; j < paras.length; j++) out.push(paras[j]);
      }
    }
    return out;
  }

  function ensureThoughtUI(panelEl, autoAllowed, isStreaming) {
    if (!panelEl || !panelEl.isConnected) return;
    const sourceNodes = getThoughtSourceNodes(panelEl);
    if (!sourceNodes.length) return;

    // Remove any legacy pill bar if present
    const oldBar = panelEl.querySelector(':scope > [data-mgy-thought-bar="1"]');
    if (oldBar) oldBar.remove();

    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphsFromNodes(sourceNodes);
    if (!paragraphs.length) return;
    const hasForeign = paragraphs.some((p) => needsTranslation(p, lang));
    if (!hasForeign) return;

    let st = state.thoughtStates.get(panelEl);
    if (!st) {
      st = {
        origSig: "",
        showingTr: false,
        inFlightSet: new Set(),
        sealedTimer: null,
        tailTimer: null,
        userToggledOriginal: false,
        boundSources: new WeakSet()
      };
      state.thoughtStates.set(panelEl, st);
    }
    if (!st.boundSources) st.boundSources = new WeakSet();
    state.thoughtPanels.add(panelEl);

    // Silent double-click peek to toggle original/translated without cluttering UI with buttons
    const togglePeek = (ev) => {
      const curLang = effectiveTargetLang();
      const curParas = extractThoughtParagraphsFromNodes(getThoughtSourceNodes(panelEl));
      if (!st.showingTr && !curParas.some((p) => state.cache.has(getCacheKey("thought", curLang, p)))) return;
      ev.stopPropagation();
      st.userToggledOriginal = !st.userToggledOriginal;
      st.showingTr = !st.userToggledOriginal;
      renderThoughtView(panelEl, st, trBody);
    };

    let trBody = panelEl.querySelector(':scope > [data-mgy-thought-body="1"]');
    if (!trBody) {
      trBody = document.createElement("div");
      trBody.setAttribute("data-mgy-thought-body", "1");
      trBody.setAttribute("data-mgy-ai-ui", "1");
      trBody.title = L.peekTip;
      trBody.style.cssText = "display:none;font-size:13px;line-height:1.65;white-space:pre-wrap;word-break:break-word;cursor:text;";
      trBody.addEventListener("dblclick", togglePeek);
      panelEl.appendChild(trBody);
    }
    sourceNodes.forEach((sn) => {
      if (!sn.title) sn.title = L.peekTip;
      if (!st.boundSources.has(sn)) {
        st.boundSources.add(sn);
        sn.addEventListener("dblclick", togglePeek);
      }
    });

    const sig = lang + "::" + paragraphs.join("\n\n");
    const changed = sig !== st.origSig;
    if (changed) {
      st.origSig = sig;
    }

    // Progressive in-place render: as soon as any paragraph is cached, display seamlessly without buttons
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));
    if (hasAnyCached && autoAllowed && !st.userToggledOriginal) {
      st.showingTr = true;
      renderThoughtView(panelEl, st, trBody);
    }

    if (!autoAllowed || st.userToggledOriginal) {
      renderThoughtView(panelEl, st, trBody);
      return;
    }

    // Split into sealed (completed) paragraphs vs actively-streaming tail paragraph
    const sealedEnd = (isStreaming && paragraphs.length > 1) ? paragraphs.length - 1 : (isStreaming ? 0 : paragraphs.length);
    const uncachedSealed = [];
    for (let i = 0; i < sealedEnd; i++) {
      const p = paragraphs[i];
      if (!needsTranslation(p, lang)) continue;
      const ck = getCacheKey("thought", lang, p);
      if (!state.cache.has(ck) && !st.inFlightSet.has(ck) && Date.now() >= (state.failedUntil.get(ck) || 0)) {
        uncachedSealed.push({ idx: i, text: p, ck: ck });
      }
    }

    // 1. Sealed / finished paragraphs translate IMMEDIATELY (~80ms)
    if (uncachedSealed.length > 0 && !st.sealedTimer) {
      st.sealedTimer = setTimeout(() => {
        st.sealedTimer = null;
        if (panelEl.isConnected && document.visibilityState === "visible" && !st.userToggledOriginal) {
          triggerThoughtParagraphBatch(panelEl, st, trBody, uncachedSealed, "desktop.thought_expand");
        }
      }, 80);
    }

    // 2. Actively-streaming tail paragraph uses true debounce (~2800ms) so continuous token
    //    streaming doesn't fire uncacheable intermediate LLM calls every second; once the paragraph
    //    seals (newline break) or streaming finishes, it translates immediately via the sealed path.
    if (isStreaming && paragraphs.length > 0) {
      const tailIdx = paragraphs.length - 1;
      const tailText = paragraphs[tailIdx];
      if (tailText.length >= 24 && needsTranslation(tailText, lang)) {
        const tailCk = getCacheKey("thought", lang, tailText);
        if (!state.cache.has(tailCk) && !st.inFlightSet.has(tailCk) && Date.now() >= (state.failedUntil.get(tailCk) || 0)) {
          if (st.lastTailText !== tailText || !st.tailTimer) {
            st.lastTailText = tailText;
            if (st.tailTimer) clearTimeout(st.tailTimer);
            st.tailTimer = setTimeout(() => {
              st.tailTimer = null;
              if (!panelEl.isConnected || document.visibilityState !== "visible" || st.userToggledOriginal) return;
              const latestParas = extractThoughtParagraphsFromNodes(getThoughtSourceNodes(panelEl));
              if (!latestParas.length) return;
              const latestIdx = latestParas.length - 1;
              const latestText = latestParas[latestIdx];
              if (!needsTranslation(latestText, lang)) return;
              const latestCk = getCacheKey("thought", lang, latestText);
              if (state.cache.has(latestCk) || st.inFlightSet.has(latestCk) || Date.now() < (state.failedUntil.get(latestCk) || 0)) return;
              triggerThoughtParagraphBatch(panelEl, st, trBody, [{ idx: latestIdx, text: latestText, ck: latestCk }], "desktop.thought_expand");
            }, 2800);
          }
        }
      }
    } else if (!isStreaming && st.tailTimer) {
      clearTimeout(st.tailTimer);
      st.tailTimer = null;
      st.lastTailText = "";
    }
  }

  function renderThoughtView(panelEl, st, trBody) {
    if (!panelEl || !trBody) return;
    const sourceNodes = getThoughtSourceNodes(panelEl);
    if (!sourceNodes.length) return;
    const lang = effectiveTargetLang();
    const paragraphs = extractThoughtParagraphsFromNodes(sourceNodes);
    const hasAnyCached = paragraphs.some((p) => needsTranslation(p, lang) && state.cache.has(getCacheKey("thought", lang, p)));

    if (st.showingTr && hasAnyCached && !st.userToggledOriginal) {
      trBody.textContent = "";
      paragraphs.forEach((p, i) => {
        const ck = getCacheKey("thought", lang, p);
        const tr = state.cache.get(ck) || p;
        const pEl = document.createElement("p");
        pEl.style.cssText = i === paragraphs.length - 1 ? "margin:0;" : "margin:0 0 8px 0;";
        pEl.textContent = tr;
        trBody.appendChild(pEl);
      });
      sourceNodes.forEach((sn) => { sn.style.display = "none"; });
      trBody.style.display = "block";
    } else {
      sourceNodes.forEach((sn) => { sn.style.display = ""; });
      trBody.style.display = "none";
    }
  }

  async function triggerThoughtParagraphBatch(panelEl, st, trBody, entries, sourceModule) {
    if (!entries || !entries.length) return;
    const items = [];
    const ckById = new Map();
    entries.forEach((e, i) => {
      if (state.cache.has(e.ck) || st.inFlightSet.has(e.ck)) return;
      st.inFlightSet.add(e.ck);
      const id = "p" + i;
      items.push({ id: id, text: e.text });
      ckById.set(id, e.ck);
    });
    if (!items.length) return;

    try {
      const panelCascadeId = resolveNodeCascadeId(panelEl);
      for (let off = 0; off < items.length; off += 16) {
        const chunk = items.slice(off, off + 16);
        const translations = await callTranslateAPI(sourceModule, "thought", chunk, false, panelCascadeId);
        for (const it of chunk) {
          const ck = ckById.get(it.id);
          const tr = translations && translations[it.id];
          if (tr && tr.trim()) {
            setCache(ck, tr.trim());
          } else {
            recordFailedUntil(ck, FAIL_BACKOFF_MS);
          }
        }
      }
      if (!st.userToggledOriginal && isKindEnabled("thought")) {
        st.showingTr = true;
      }
    } catch (_) {
      for (const it of items) {
        recordFailedUntil(ckById.get(it.id), NETWORK_FAIL_BACKOFF_MS);
      }
    } finally {
      for (const it of items) {
        st.inFlightSet.delete(ckById.get(it.id));
      }
      if (panelEl.isConnected) {
        renderThoughtView(panelEl, st, trBody);
      }
    }
  }

  let scanScheduled = false;
  let scanTimer = null;
  let lastScanAt = 0;

  function scheduleDomScan() {
    if (!isDomTranslationActive()) return;
    if (scanScheduled || scanTimer) return;
    const elapsed = Date.now() - lastScanAt;
    if (elapsed < 220) {
      scanTimer = setTimeout(() => {
        scanTimer = null;
        scheduleDomScan();
      }, 220 - elapsed);
      return;
    }
    scanScheduled = true;
    requestAnimationFrame(() => {
      scanScheduled = false;
      lastScanAt = Date.now();
      runDomScan();
    });
  }

  function runDomScan() {
    if (!isDomTranslationActive()) return;
    if (document.visibilityState !== "visible") return;
    const lang = effectiveTargetLang();
    if (isEnglishTarget(lang)) return;

    const userRecentlyActive = (Date.now() - state.lastUserActivityAt) < 120000;
    const vh = window.innerHeight || document.documentElement.clientHeight || 900;
    const nearView = (el) => {
      if (!el || !el.isConnected) return false;
      const rect = el.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) return false;
      return rect.bottom >= -140 && rect.top <= vh + 140;
    };

    // Phase 1 (READ-ONLY): collect all near-viewport candidates before any DOM writes to avoid layout thrashing
    const inlineTasks = [];
    const proseBlockTasks = [];
    const thoughtTasks = [];
    const seenInlineNodes = new Set();
    const seenProseBlocks = new Set();
    const seenThoughtPanels = new Set();
    const seenCollapsibles = new Set();

    const addInlineTask = (tn, mod, kind) => {
      if (!tn || seenInlineNodes.has(tn)) return;
      seenInlineNodes.add(tn);
      inlineTasks.push([tn, mod, kind]);
    };
    const addProseBlockTask = (blk, mod, kind) => {
      if (!blk || seenProseBlocks.has(blk)) return;
      seenProseBlocks.add(blk);
      proseBlockTasks.push([blk, mod, kind]);
    };

    if (state.prefs.focusTranslateEnabled || state.prefs.stepDetailTranslateEnabled) {
      document.querySelectorAll('[data-testid="agent-loading"], [data-testid="ephemeral-tool-status"], [data-testid="side-question-tool-status"], [data-testid="side-question-waiting-status"], [data-testid="side-question-followup-thinking"]').forEach((bar) => {
        if (!nearView(bar)) return;
        collectLeafTextNodes(bar).forEach((tn) => {
          addInlineTask(tn, "desktop.focus_live", "focus");
        });
      });
    }

    const containers = document.querySelectorAll("[data-step-rows]");
    const agentResponses = document.querySelectorAll('[data-testid="agent-response"]');
    const sideQuestionTabConvs = document.querySelectorAll('[data-testid="side-question-tab-conversation"]');
    const sideQuestionPanels = document.querySelectorAll('[data-testid="side-question-panel"]');
    // Strict per-toggle scopes: titleTranslateEnabled only scans dedicated side-question titles
    // (never generic chat prose), and agent final reply bubbles are NEVER auto-translated (only
    // process metadata: step plan, live status, thoughts, tools, subagents, artifact cards, and
    // side-question titles/steps under their respective switches).
    const stepDetailOn = !!state.prefs.stepDetailTranslateEnabled;
    const liveStatusOn = !!(state.prefs.focusTranslateEnabled || state.prefs.stepPlanTranslateEnabled);
    const toolOrFocusOn = !!(state.prefs.stepDetailTranslateEnabled || state.prefs.focusTranslateEnabled);
    const subagentOn = !!(stepDetailOn || liveStatusOn);
    const sideTitleOn = !!(state.prefs.titleTranslateEnabled || liveStatusOn);

    if (state.prefs.stepPlanTranslateEnabled) {
      // Scan [data-testid="step-plan-item"] globally so step plans inside [data-step-rows],
      // worked-for-collapsible belowTrigger, Overview panel, and side-question tabs are all covered.
      document.querySelectorAll('[data-testid="step-plan-item"]').forEach((li) => {
        if (!nearView(li)) return;
        collectLeafTextNodes(li).forEach((tn) => {
          addInlineTask(tn, "desktop.step_plan", "step_plan");
        });
      });
    }

    const seenStepRows = new Set();
    const seenSystemRows = new Set();
    const isProtectedStepToken = (tn) => {
      const p = tn && tn.parentElement;
      if (!p) return false;
      return !!p.closest('code, pre, kbd, .font-mono, .google-symbols, [data-testid="tool-group-elapsed"], [data-screenshot-volatile], [data-testid="background-task-command"], [data-testid="cascade-system-message-toolbar"]');
    };

    const scanCollapsibleHeaders = (root) => {
      if (!toolOrFocusOn) return;
      root.querySelectorAll('[data-testid="tool-group-collapsible"], [data-testid="worked-for-collapsible"], [data-testid="progress-updates-collapsible"], [data-testid="subagent-group-collapsible"]').forEach((btn) => {
        if (seenCollapsibles.has(btn) || !nearView(btn)) return;
        seenCollapsibles.add(btn);
        collectLeafTextNodes(btn).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('[data-testid="tool-group-elapsed"], .google-symbols')) return;
          addInlineTask(tn, "desktop.tool_group", "tool_title");
        });
      });
    };

    const scanStepHeaderRows = (root) => {
      if (!toolOrFocusOn) return;
      root.querySelectorAll('.group.flex.w-full.min-w-0.items-center.min-h-8').forEach((row) => {
        if (seenStepRows.has(row) || !nearView(row)) return;
        if (row.tagName === "BUTTON" && row.hasAttribute("data-testid")) return;
        if (!row.closest("[data-step-index], [data-step-rows]")) return;
        seenStepRows.add(row);
        collectLeafTextNodes(row).forEach((tn) => {
          if (isProtectedStepToken(tn)) return;
          addInlineTask(tn, "desktop.step_header", "tool_title");
        });
      });
    };

    const scanSystemMessageRows = (root) => {
      if (!toolOrFocusOn) return;
      root.querySelectorAll('[data-testid="system-message-row"]').forEach((sysRow) => {
        if (seenSystemRows.has(sysRow) || !nearView(sysRow)) return;
        seenSystemRows.add(sysRow);
        // Collapsible system-message-row (e.g. "<task> finished" via J0): translate ONLY the banner trigger
        // button label, and NEVER translate the expanded raw tool/command output body underneath.
        const triggerBtn = sysRow.querySelector(':scope > div > button[aria-expanded], :scope > div > div > button[aria-expanded]');
        if (triggerBtn) {
          if (!nearView(triggerBtn)) return;
          collectLeafTextNodes(triggerBtn).forEach((tn) => {
            if (isProtectedStepToken(tn)) return;
            addInlineTask(tn, "desktop.system_message", "tool_title");
          });
          return;
        }
        collectLeafTextNodes(sysRow).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('button')) return;
          if (isProtectedStepToken(tn)) return;
          addInlineTask(tn, "desktop.system_message", "tool_title");
        });
      });
    };

    const collectThinkingTrigger = (btn) => {
      if (!btn || btn.getAttribute("aria-expanded") !== "true") return;
      const panel = findThinkingPanel(btn);
      if (panel && !seenThoughtPanels.has(panel)) {
        seenThoughtPanels.add(panel);
        const userClicked = state.userExpandedTriggers.has(btn);
        const inView = nearView(panel);
        const trigTxt = (btn.textContent || "").trim();
        const isStreaming = /(?:思考中|(?:^|[^已])思考\s*\d|Thinking|Riflessione…|Myśli…)/i.test(trigTxt);
        const autoAllowed = stepDetailOn && (userClicked || (inView && userRecentlyActive));
        thoughtTasks.push([panel, autoAllowed, isStreaming]);
      }
    };

    const scanThinkingTriggers = (root) => {
      root.querySelectorAll('[data-testid="thinking-collapsible-trigger"]').forEach(collectThinkingTrigger);
    };

    containers.forEach((root) => {
      scanCollapsibleHeaders(root);
      scanStepHeaderRows(root);
      scanSystemMessageRows(root);
      scanThinkingTriggers(root);

      if (subagentOn) {
        root.querySelectorAll('[data-testid="browser-subagent-step"], [data-testid="browser-subagent-thinking"], [data-testid="subagent-node"]').forEach((node) => {
          if (!nearView(node)) return;
          collectLeafTextNodes(node).forEach((tn) => {
            if (isProtectedStepToken(tn)) return;
            addInlineTask(tn, "desktop.subagent_step", "subagent");
          });
        });
      }
    });

    // Live Antigravity completed turns collapse step rows under [data-testid="worked-for-collapsible"]
    // and render [data-testid="system-message-row"] directly inside [data-testid="agent-response"].
    // Final assistant reply prose is intentionally NOT auto-translated so foreign-language drafts/quotes stay intact.
    agentResponses.forEach((resp) => {
      if (!nearView(resp)) return;
      scanCollapsibleHeaders(resp);
      scanStepHeaderRows(resp);
      scanSystemMessageRows(resp);
      scanThinkingTriggers(resp);
    });

    // Side-question tab conversation body (Side Panel V2 subtrajectory view): ensure collapsibles,
    // expanded single-step headers, thinking triggers, system messages, and subagent nodes are covered.
    sideQuestionTabConvs.forEach((sqConv) => {
      if (!nearView(sqConv)) return;
      scanCollapsibleHeaders(sqConv);
      scanStepHeaderRows(sqConv);
      scanSystemMessageRows(sqConv);
      scanThinkingTriggers(sqConv);
      if (subagentOn) {
        sqConv.querySelectorAll('[data-testid="browser-subagent-step"], [data-testid="browser-subagent-thinking"], [data-testid="subagent-node"]').forEach((node) => {
          if (!nearView(node)) return;
          collectLeafTextNodes(node).forEach((tn) => {
            if (isProtectedStepToken(tn)) return;
            addInlineTask(tn, "desktop.subagent_step", "subagent");
          });
        });
      }
    });

    // Inline side-question panel (q9d): thinking collapsibles omit data-testid="thinking-collapsible-trigger"
    // and render plain button[aria-expanded] paired with .border-l.border-border inside [data-testid="side-question-answer"].
    sideQuestionPanels.forEach((sqPanel) => {
      if (!nearView(sqPanel)) return;
      scanCollapsibleHeaders(sqPanel);
      scanStepHeaderRows(sqPanel);
      scanSystemMessageRows(sqPanel);
      scanThinkingTriggers(sqPanel);
      const sqAns = sqPanel.querySelector('[data-testid="side-question-answer"]');
      if (sqAns && nearView(sqAns)) {
        sqAns.querySelectorAll('button[aria-expanded]').forEach((btn) => {
          if (!nearView(btn)) return;
          if (toolOrFocusOn && !seenCollapsibles.has(btn)) {
            seenCollapsibles.add(btn);
            collectLeafTextNodes(btn).forEach((tn) => {
              if (isProtectedStepToken(tn)) return;
              addInlineTask(tn, "desktop.tool_group", "tool_title");
            });
          }
          collectThinkingTrigger(btn);
        });
      }
    });

    // Side-question titles across all Desktop surfaces (Overview list, Side Panel New Tab list,
    // Side Panel top Tab Strip, Side Question Tab header name, and inline side-question panel header).
    if (sideTitleOn) {
      document.querySelectorAll('[data-testid="side-question-row"]').forEach((el) => {
        if (!nearView(el)) return;
        collectLeafTextNodes(el).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('[data-testid="side-question-row-delete"], button, kbd')) return;
          addInlineTask(tn, "desktop.side_question_title", "side_question_title");
        });
      });
      document.querySelectorAll('[data-testid="side-panel-tab-strip-scroller"] button[data-tab-id^="side_question__"]').forEach((tabBtn) => {
        const rawTabId = (tabBtn.getAttribute("data-tab-id") || "").trim();
        if (!rawTabId || rawTabId === "side_question__draft" || rawTabId.startsWith("side_question__draft__")) return;
        if (!nearView(tabBtn)) return;
        const titleEl = tabBtn.querySelector(".agy-aux-tab-title");
        if (!titleEl) return;
        collectLeafTextNodes(titleEl).forEach((tn) => {
          addInlineTask(tn, "desktop.side_question_title", "side_question_title");
        });
      });
      document.querySelectorAll('[data-testid="side-question-tab-header-name"]').forEach((el) => {
        if (!nearView(el)) return;
        collectLeafTextNodes(el).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('input, textarea, kbd')) return;
          addInlineTask(tn, "desktop.side_question_title", "side_question_title");
        });
      });
      sideQuestionPanels.forEach((sqPanel) => {
        if (!nearView(sqPanel)) return;
        const qEl = sqPanel.querySelector('[data-testid="side-question-question"]');
        if (!qEl || !nearView(qEl)) return;
        qEl.querySelectorAll(":scope > span.truncate").forEach((sp) => {
          collectLeafTextNodes(sp).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="side-question-quote-pill"], button, kbd')) return;
            addInlineTask(tn, "desktop.side_question_title", "side_question_title");
          });
        });
      });
    }

    // Artifact cards ([data-testid="artifact-card"]) live inside [data-testid="turn-cards-container"],
    // which is mounted as a sibling OUTSIDE [data-step-rows]. Gated strictly by stepDetailTranslateEnabled.
    if (stepDetailOn) {
      document.querySelectorAll('[data-testid="bubble-artifact-card"], [data-testid="artifact-card"]').forEach((card) => {
        if (!nearView(card)) return;
        collectLeafTextNodes(card).forEach((tn) => {
          if (tn.parentElement && tn.parentElement.closest('button, kbd, [data-testid="artifact-card-split-button"], [data-testid="artifact-card-url-split-button"]')) return;
          addInlineTask(tn, "desktop.artifact_card", "artifact");
        });
      });
    }

    if (liveStatusOn) {
      const ov = document.querySelector('[data-testid="overview-panel"], [data-testid="overview-panel-host"]');
      if (ov && nearView(ov)) {
        ov.querySelectorAll('[data-testid="subagent-node"], [data-testid="doc-row-title"], [data-testid="overview-goals-body"], [data-testid="artifact-row"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('button, kbd')) return;
            addInlineTask(tn, "desktop.overview", "title");
          });
        });
        ov.querySelectorAll('[data-testid="running-items-tasks"]').forEach((el) => {
          collectLeafTextNodes(el).forEach((tn) => {
            if (tn.parentElement && tn.parentElement.closest('[data-testid="background-task-command"]')) return;
            addInlineTask(tn, "desktop.overview_tasks", "task");
          });
        });
      }
    }

    // Phase 2 (WRITE): apply cached translations & queue uncached strings without forcing intermediate layouts
    for (let i = 0; i < proseBlockTasks.length; i++) {
      const task = proseBlockTasks[i];
      queueProseBlock(task[0], task[1], task[2]);
    }
    for (let i = 0; i < inlineTasks.length; i++) {
      const task = inlineTasks[i];
      queueInlineTextNode(task[0], task[1], task[2]);
    }
    for (let i = 0; i < thoughtTasks.length; i++) {
      const t = thoughtTasks[i];
      ensureThoughtUI(t[0], t[1], t[2]);
    }
  }

