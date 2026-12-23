function getVoiceTroubleshootPrompt() {
  const lang = (typeof window !== "undefined" && window.I18n && typeof window.I18n.getLanguage === "function")
    ? window.I18n.getLanguage()
    : "en";
  if (lang === "zh-Hant") {
    return [
      "【任務】排查「本機無法使用語音（Gemini Live）功能」的問題。",
      "",
      "【現象】",
      "- 即時語音通話無法建立或意外中斷，介面提示無法連線（如「Couldn't connect / Try again」）",
      "",
      "【請按順序排查】",
      "1. 登入與授權：",
      "   - 檢查目前登入態的 OAuth Scope 是否完整；舊登入態可能缺少語音所需權限",
      "   - 如需重新授權，先退出 Antigravity，將 jetski-standalone-oauth-token 檔案重新命名或移走，再重新啟動並登入以取得完整 Scope",
      "2. 網路、防火牆與代理長連線：",
      "   - 語音依賴對 *.googleapis.com 的雙向串流長連線（HTTP/2 / gRPC bidi stream）",
      "   - 檢查目前網路、VPN、防火牆或代理是否攔截或中斷了 HTTP/2 與 gRPC 長連線",
      "   - 檢查日誌中是否出現 context canceled while waiting for connections 或連線逾時特徵",
      "3. 系統麥克風：",
      "   - 確認系統麥克風權限已授予桌面用戶端，且預設輸入裝置正常、未被其他程式佔用",
      "4. 閘道鏈路：",
      "   - 檢查本機閘道語音 WebSocket（/voice/ws）鏈路與日誌（mgy 執行輸出）",
      "   - 若上游 /voice/ws 回傳 HTTP 404，表示目前後端未開啟即時語音中繼（例如 agy CLI 的 remote-control serve 模式）",
      "",
      "【輸出要求】",
      "- 先給出根因判斷與證據（日誌或命令輸出），再提供修復步驟",
      "- 能自動修復的直接修復；涉及修改設定、重新啟動服務或重新登入的，先說明再執行",
      "- 修復後驗證語音是否恢復正常"
    ].join("\n");
  }
  if (lang === "zh-CN") {
    return [
      "【任务】排查「本机无法使用语音（Gemini Live）功能」的问题。",
      "",
      "【现象】",
      "- 实时语音通话无法建立或意外中断，界面提示无法连接（如 “Couldn't connect / Try again”）",
      "",
      "【请按顺序排查】",
      "1. 登录与授权：",
      "   - 检查当前登录态的 OAuth Scope 是否完整；旧登录态可能缺少语音所需权限",
      "   - 如需重新授权，先退出 Antigravity，将 jetski-standalone-oauth-token 文件重命名或移走，再重新启动并登录以拉取完整 Scope",
      "2. 网络、防火墙与代理长连接：",
      "   - 语音依赖对 *.googleapis.com 的双向流式长连接（HTTP/2 / gRPC bidi stream）",
      "   - 检查当前网络、VPN 或防火墙是否拦截了该长连接；如本机使用代理工具（如 Clash / Sing-box 等），确认已开启 TUN 模式或支持 HTTP/2 与 gRPC 转发",
      "   - 检查日志中是否出现 context canceled while waiting for connections 或连接超时特征",
      "3. 系统麦克风：",
      "   - 确认系统麦克风权限已授予桌面客户端，且默认输入设备正常、未被其他程序占用",
      "4. 网关链路：",
      "   - 检查本地网关语音 WebSocket（/voice/ws）链路与日志（mgy 会话输出）",
      "   - 若上游 /voice/ws 返回 HTTP 404，说明当前后端未启用实时语音中继（例如 agy CLI 的 remote-control serve 模式）",
      "",
      "【输出要求】",
      "- 先给出根因判断与证据（日志或命令输出），再给修复步骤",
      "- 能自动修复的直接修复；涉及改配置、重启服务或重新登录的，先说明再执行",
      "- 修复后验证语音是否恢复"
    ].join("\n");
  }
  if (lang === "ja") {
    return [
      "【タスク】このPCでリアルタイム音声（Gemini Live）に接続できない・途中で切断される原因を調査してください。",
      "",
      "【現象】",
      "- 音声通話の接続に失敗する、または予期せず切断される（「Couldn't connect / Try again」など）。",
      "",
      "【確認手順（上から順に）】",
      "1. ログイン状態と OAuth 権限：",
      "   - 現在の OAuth トークンに音声機能に必要なスコープが揃っているか確認してください（古いセッションでは権限が不足している場合があります）。",
      "   - 再認可が必要な場合は、Antigravity を完全に終了し、`jetski-standalone-oauth-token` をリネームまたは移動してから再起動・再ログインして全権限を取得してください。",
      "2. ネットワーク・ファイアウォール・VPN（HTTP/2・gRPC 接続）：",
      "   - 音声機能は `*.googleapis.com` への双方向ストリーミング通信（HTTP/2 / gRPC）を使用します。",
      "   - ネットワーク環境、VPN、ファイアウォール、またはプロキシが HTTP/2・gRPC の常時接続を遮断・切断していないか確認してください。",
      "   - ログに `context canceled while waiting for connections` などのタイムアウト・切断エラーが出ていないか確認してください。",
      "3. PC のマイク設定：",
      "   - OS のマイクアクセス権限がデスクトップアプリに許可されていること、および既定の入力デバイスが正常で他アプリに占有されていないことを確認してください。",
      "4. ゲートウェイ接続：",
      "   - ローカルゲートウェイの `/voice/ws` WebSocket 経路および `mgy` ログを確認してください。",
      "   - 上流の `/voice/ws` が HTTP 404 を返す場合、現在のバックエンド（`agy remote-control serve` など）でリアルタイム音声リレーが無効になっています。",
      "",
      "【出力要件】",
      "- まず原因の特定結果と根拠（ログやコマンド出力）を示し、その後に修復手順を提示してください。",
      "- 安全に自動修復できる項目はそのまま対応し、設定変更・サービス再起動・再ログインが必要な場合は事前に説明してから実行してください。",
      "- 修復後、音声機能が正常に復旧したか確認してください。"
    ].join("\n");
  }
  if (lang === "tr") {
    return [
      "[Görev] Bu bilgisayarda gerçek zamanlı ses (Gemini Live) bağlantısının neden kurulamadığını veya beklenmedik şekilde kesildiğini teşhis et.",
      "",
      "[Belirtiler]",
      "- Sesli arama bağlanamıyor veya beklenmedik biçimde kesiliyor (örn. \"Couldn't connect / Try again\").",
      "",
      "[Sorun Giderme Adımları (sırayla)]",
      "1. Oturum Açma ve OAuth Scope:",
      "   - Mevcut OAuth token'ının gerekli tüm ses izin kapsamlarını (scope) içerip içermediğini kontrol et; eski oturumlarda ses izinleri eksik olabilir.",
      "   - Yeniden yetkilendirme gerekiyorsa Antigravity'yi tamamen kapat, `jetski-standalone-oauth-token` dosyasını yeniden adlandır veya taşı, ardından tekrar başlatıp giriş yaparak tam kapsamları al.",
      "2. Ağ, Güvenlik Duvarı, VPN ve gRPC Akışı:",
      "   - Gerçek zamanlı ses, `*.googleapis.com` adresine çift yönlü kalıcı HTTP/2 / gRPC akışı gerektirir.",
      "   - Ağ, VPN, kurumsal güvenlik duvarı veya proxy'nin HTTP/2 / gRPC bağlantılarını engelleyip engellemediğini kontrol et.",
      "   - Günlüklerde `context canceled while waiting for connections` gibi zaman aşımı veya akış hataları ara.",
      "3. Sistem Mikrofonu:",
      "   - Masaüstü istemcisine sistem mikrofon izninin verildiğini ve varsayılan giriş aygıtının etkin olup başka bir uygulama tarafından kilitlenmediğini doğrula.",
      "4. Yerel Ağ Geçidi Bağlantısı:",
      "   - Yerel ağ geçidi `/voice/ws` WebSocket rölesini ve yukarı akış hataları için `mgy` günlüklerini incele.",
      "   - Yukarı akış `/voice/ws` HTTP 404 döndürüyorsa bu arka uçta (örn. `agy remote-control serve`) gerçek zamanlı ses rölesi devre dışıdır.",
      "",
      "[Çıktı Gereksinimleri]",
      "- Önce somut kanıtlarla (günlükler veya komut çıktıları) kök nedeni bildir, ardından düzeltme adımlarını paylaş.",
      "- Güvenli düzeltmeleri otomatik uygula; yapılandırma değişikliği, servis yeniden başlatma veya yeniden giriş gerekiyorsa önce açıkla.",
      "- Düzeltme sonrasında ses bağlantısının geri geldiğini doğrula."
    ].join("\n");
  }
  if (lang === "vi") {
    return [
      "[Nhiệm vụ] Chẩn đoán nguyên nhân giọng nói thời gian thực (Gemini Live) không thể kết nối hoặc bị ngắt đột ngột trên máy tính này.",
      "",
      "[Triệu chứng]",
      "- Cuộc gọi thoại không thể kết nối hoặc bị ngắt bất ngờ (ví dụ: \"Couldn't connect / Try again\").",
      "",
      "[Các bước kiểm tra (theo thứ tự)]",
      "1. Đăng nhập & OAuth Scope:",
      "   - Kiểm tra xem OAuth token hiện tại đã có đủ các quyền (scope) thoại cần thiết chưa; phiên cũ có thể thiếu quyền thoại.",
      "   - Nếu cần cấp quyền lại, hãy thoát hoàn toàn Antigravity, đổi tên hoặc di chuyển tệp `jetski-standalone-oauth-token`, sau đó mở lại và đăng nhập để lấy đầy đủ scope.",
      "2. Mạng, Tường lửa, VPN & Luồng gRPC:",
      "   - Giọng nói thời gian thực cần kết nối truyền phát hai chiều HTTP/2 / gRPC liên tục tới `*.googleapis.com`.",
      "   - Kiểm tra xem mạng, VPN, tường lửa hoặc proxy có chặn hay làm rớt kết nối HTTP/2 / gRPC không.",
      "   - Kiểm tra nhật ký xem có lỗi quá thời gian hoặc lỗi luồng như `context canceled while waiting for connections` không.",
      "3. Micro hệ thống:",
      "   - Xác nhận đã cấp quyền micro hệ thống cho ứng dụng máy tính và thiết bị đầu vào mặc định hoạt động bình thường, không bị ứng dụng khác chiếm dụng.",
      "4. Liên kết cổng kết nối cục bộ:",
      "   - Kiểm tra đường truyền WebSocket `/voice/ws` của cổng kết nối cục bộ và nhật ký `mgy` để tìm lỗi upstream.",
      "   - Nếu `/voice/ws` phía upstream trả về HTTP 404, backend hiện tại (ví dụ: `agy remote-control serve`) chưa bật chuyển tiếp giọng nói thời gian thực.",
      "",
      "[Yêu cầu đầu ra]",
      "- Nêu nguyên nhân gốc kèm bằng chứng cụ thể (nhật ký hoặc đầu ra lệnh) trước, rồi đưa ra các bước khắc phục.",
      "- Tự động sửa các mục an toàn; giải thích trước khi thay đổi cài đặt, khởi động lại dịch vụ hoặc đăng nhập lại.",
      "- Xác nhận tính năng giọng nói đã hoạt động trở lại sau khi sửa."
    ].join("\n");
  }
  if (lang === "ko") {
    return [
      "[작업] 이 컴퓨터에서 실시간 음성(Gemini Live) 연결이 실패하거나 예기치 않게 끊기는 원인을 진단하세요.",
      "",
      "[증상]",
      "- 음성 통화 연결이 되지 않거나 갑자기 중단됨 (예: \"Couldn't connect / Try again\").",
      "",
      "[점검 순서]",
      "1. 로그인 및 OAuth Scope:",
      "   - 현재 OAuth 토큰에 음성에 필요한 모든 권한(scope)이 포함되어 있는지 확인하세요. 이전 세션에는 음성 권한이 누락되었을 수 있습니다.",
      "   - 재인증이 필요하면 Antigravity를 완전히 종료하고 `jetski-standalone-oauth-token` 파일의 이름을 바꾸거나 이동한 뒤, 다시 실행하여 로그인해 전체 권한을 받으세요.",
      "2. 네트워크, 방화벽, VPN 및 gRPC 스트리밍:",
      "   - 실시간 음성은 `*.googleapis.com`과의 양방향 지속 HTTP/2 / gRPC 스트림 연결이 필요합니다.",
      "   - 네트워크, VPN, 방화벽 또는 프록시가 HTTP/2 / gRPC 연결을 차단하거나 끊는지 확인하세요.",
      "   - 로그에 `context canceled while waiting for connections` 같은 타임아웃 또는 스트림 오류가 있는지 확인하세요.",
      "3. 시스템 마이크:",
      "   - 데스크톱 앱에 시스템 마이크 권한이 허용되어 있고 기본 입력 장치가 정상이며 다른 앱이 점유하고 있지 않은지 확인하세요.",
      "4. 로컬 게이트웨이 경로:",
      "   - 로컬 게이트웨이의 `/voice/ws` WebSocket 릴레이와 `mgy` 로그에서 업스트림 오류를 확인하세요.",
      "   - 업스트림 `/voice/ws`가 HTTP 404를 반환하면 현재 백엔드(예: `agy remote-control serve`)에서 실시간 음성 릴레이가 비활성화되어 있습니다.",
      "",
      "[출력 요구사항]",
      "- 먼저 로그나 명령 출력 등 구체적 근거와 함께 근본 원인을 제시하고, 그다음 해결 단계를 안내하세요.",
      "- 안전한 수정은 바로 적용하되, 설정 변경·서비스 재시작·재로그인이 필요한 경우 먼저 설명한 뒤 진행하세요.",
      "- 수정 후 음성 연결이 정상 복구되었는지 확인하세요."
    ].join("\n");
  }
  if (lang === "pt-BR") {
    return [
      "[Tarefa] Diagnosticar por que a voz em tempo real (Gemini Live) não conecta ou é interrompida inesperadamente neste computador.",
      "",
      "[Sintomas]",
      "- Chamadas de voz falham ao conectar ou caem de forma inesperada (ex.: \"Couldn't connect / Try again\").",
      "",
      "[Etapas de verificação (em ordem)]",
      "1. Login e OAuth Scope:",
      "   - Verifique se o token OAuth atual inclui todos os escopos necessários para voz; sessões antigas podem não ter permissões de voz.",
      "   - Se for preciso reautorizar, encerre totalmente o Antigravity, renomeie ou mova o arquivo `jetski-standalone-oauth-token`, depois reabra e faça login novamente para renovar os escopos.",
      "2. Rede, Firewall, VPN e Streaming gRPC:",
      "   - A voz em tempo real exige streaming bidirecional persistente HTTP/2 / gRPC para `*.googleapis.com`.",
      "   - Verifique se a rede, VPN, firewall corporativo ou proxy está bloqueando ou derrubando conexões HTTP/2 / gRPC.",
      "   - Procure nos logs erros de tempo limite ou stream como `context canceled while waiting for connections`.",
      "3. Microfone do sistema:",
      "   - Confirme se a permissão de microfone do sistema foi concedida ao cliente desktop e se o dispositivo de entrada padrão está ativo e livre de outros apps.",
      "4. Rota do gateway local:",
      "   - Verifique o relay WebSocket `/voice/ws` do gateway local e os logs do `mgy` em busca de erros upstream.",
      "   - Se o `/voice/ws` upstream retornar HTTP 404, o relay de voz em tempo real está desativado neste backend (ex.: `agy remote-control serve`).",
      "",
      "[Requisitos de saída]",
      "- Informe primeiro a causa raiz com evidências concretas (logs ou saída de comandos) e depois os passos de correção.",
      "- Aplique correções seguras automaticamente; explique antes se precisar alterar configurações, reiniciar serviços ou refazer login.",
      "- Verifique se a voz voltou a funcionar após a correção."
    ].join("\n");
  }
  if (lang === "ru") {
    return [
      "[Задача] Выяснить, почему голосовой режим (Gemini Live) не подключается или неожиданно прерывается на этом компьютере.",
      "",
      "[Симптомы]",
      "- Голосовой вызов не устанавливается или обрывается (например, \"Couldn't connect / Try again\").",
      "",
      "[Шаги проверки (по порядку)]",
      "1. Авторизация и OAuth Scope:",
      "   - Проверьте, включает ли текущий OAuth-токен права для голоса; у старых сессий их может не быть.",
      "   - При необходимости переавторизации полностью закройте Antigravity, переименуйте или перенесите `jetski-standalone-oauth-token`, затем запустите снова и войдите заново.",
      "2. Сеть, брандмауэр, VPN и gRPC:",
      "   - Голосовой режим требует постоянного двустороннего HTTP/2 / gRPC-потока к `*.googleapis.com`.",
      "   - Проверьте, не блокирует ли сеть, VPN, брандмауэр или прокси соединения HTTP/2 / gRPC.",
      "   - Поищите в логах ошибки таймаута или потока, например `context canceled while waiting for connections`.",
      "3. Системный микрофон:",
      "   - Убедитесь, что у настольного клиента есть доступ к микрофону и устройство ввода по умолчанию активно и свободно.",
      "4. Локальный шлюз:",
      "   - Проверьте WebSocket-ретрансляцию `/voice/ws` и логи `mgy` на ошибки апстрима.",
      "   - Если `/voice/ws` возвращает HTTP 404, голосовой режим отключён на этом бэкенде (например, `agy remote-control serve`).",
      "",
      "[Требования к ответу]",
      "- Сначала укажите первопричину с доказательствами (логи или вывод команд), затем шаги исправления.",
      "- Безопасные исправления примените сразу; перед изменением настроек, перезапуском или повторным входом предупредите.",
      "- После исправления проверьте, что голосовая связь восстановилась."
    ].join("\n");
  }
  if (lang === "es") {
    return [
      "[Tarea] Diagnosticar por qué la voz en tiempo real (Gemini Live) no se conecta o se interrumpe inesperadamente en este equipo.",
      "",
      "[Síntomas]",
      "- Las llamadas de voz no conectan o se cortan de repente (p. ej., \"Couldn't connect / Try again\").",
      "",
      "[Pasos de verificación (en orden)]",
      "1. Inicio de sesión y alcances OAuth:",
      "   - Comprueba si el token OAuth actual incluye todos los permisos de voz; las sesiones antiguas pueden carecer de ellos.",
      "   - Si hace falta reautorizar, cierra Antigravity por completo, renombra o mueve `jetski-standalone-oauth-token`, vuelve a abrirlo e inicia sesión de nuevo.",
      "2. Red, firewall, VPN y streaming gRPC:",
      "   - La voz en tiempo real requiere streaming bidireccional persistente HTTP/2 / gRPC hacia `*.googleapis.com`.",
      "   - Comprueba si la red, VPN, firewall corporativo o proxy bloquea o corta las conexiones HTTP/2 / gRPC.",
      "   - Revisa los logs en busca de errores de tiempo de espera o flujo como `context canceled while waiting for connections`.",
      "3. Micrófono del sistema:",
      "   - Verifica que el cliente de escritorio tenga permiso de micrófono y que el dispositivo de entrada predeterminado esté activo y libre.",
      "4. Enlace del gateway local:",
      "   - Revisa la ruta WebSocket `/voice/ws` del gateway local y los logs de `mgy` por errores del upstream.",
      "   - Si `/voice/ws` devuelve HTTP 404, la voz en tiempo real está deshabilitada en este backend (p. ej., `agy remote-control serve`).",
      "",
      "[Requisitos de respuesta]",
      "- Indica primero la causa raíz con evidencia concreta (logs o salida de comandos) y luego los pasos de solución.",
      "- Aplica automáticamente correcciones seguras; avisa antes de cambiar ajustes, reiniciar servicios o volver a iniciar sesión.",
      "- Verifica que la voz vuelva a funcionar tras la corrección."
    ].join("\n");
  }
  if (lang === "de") {
    return [
      "[Aufgabe] Analysieren, warum Echtzeit-Sprache (Gemini Live) auf diesem Computer keine Verbindung herstellt oder unerwartet abbricht.",
      "",
      "[Symptome]",
      "- Sprachanrufe verbinden nicht oder brechen ab (z. B. \"Couldn't connect / Try again\").",
      "",
      "[Prüfschritte (in Reihenfolge)]",
      "1. Anmeldung & OAuth-Scopes:",
      "   - Prüfe, ob das aktuelle OAuth-Token alle nötigen Sprach-Scopes enthält; ältere Sitzungen haben sie oft nicht.",
      "   - Falls eine erneute Anmeldung nötig ist: Antigravity komplett beenden, `jetski-standalone-oauth-token` umbenennen oder verschieben, dann neu starten und anmelden.",
      "2. Netzwerk, Firewall, VPN & gRPC-Streaming:",
      "   - Echtzeit-Sprache benötigt dauerhaftes bidirektionales HTTP/2-/gRPC-Streaming zu `*.googleapis.com`.",
      "   - Prüfe, ob Netzwerk, VPN, Firewall oder Proxy HTTP/2-/gRPC-Verbindungen blockieren oder trennen.",
      "   - Suche in den Logs nach Timeout- oder Stream-Fehlern wie `context canceled while waiting for connections`.",
      "3. Systemmikrofon:",
      "   - Prüfe, ob der Desktop-Client Mikrofonzugriff hat und das Standard-Eingabegerät aktiv und nicht blockiert ist.",
      "4. Lokales Gateway:",
      "   - Prüfe das `/voice/ws`-WebSocket-Relay und die `mgy`-Logs auf Upstream-Fehler.",
      "   - Gibt `/voice/ws` HTTP 404 zurück, ist Echtzeit-Sprache in diesem Backend deaktiviert (z. B. `agy remote-control serve`).",
      "",
      "[Anforderungen an die Antwort]",
      "- Nenne zuerst die Ursache mit konkreten Belegen (Logs oder Befehlsausgaben) und dann die Lösungsschritte.",
      "- Sichere Korrekturen direkt anwenden; bei Konfigurationsänderungen, Neustarts oder Neuanmeldung vorher Bescheid geben.",
      "- Prüfe nach der Korrektur, ob Sprache wieder funktioniert."
    ].join("\n");
  }
  if (lang === "fr") {
    return [
      "[Tâche] Diagnostiquer pourquoi la voix en temps réel (Gemini Live) ne se connecte pas ou s'interrompt de manière inattendue sur cet ordinateur.",
      "",
      "[Symptômes]",
      "- Les appels vocaux échouent à la connexion ou se coupent brusquement (ex. : \"Couldn't connect / Try again\").",
      "",
      "[Étapes de vérification (dans l'ordre)]",
      "1. Connexion et scopes OAuth :",
      "   - Vérifie si le jeton OAuth actuel inclut toutes les autorisations vocales requises ; les anciennes sessions peuvent en être dépourvues.",
      "   - Si une réautorisation est nécessaire, quitte complètement Antigravity, renomme ou déplace `jetski-standalone-oauth-token`, puis relance et reconnecte-toi.",
      "2. Réseau, pare-feu, VPN et streaming gRPC :",
      "   - La voix en temps réel nécessite un flux bidirectionnel persistant HTTP/2 / gRPC vers `*.googleapis.com`.",
      "   - Vérifie si le réseau, le VPN, le pare-feu ou le proxy bloque ou coupe les connexions HTTP/2 / gRPC.",
      "   - Recherche dans les journaux des erreurs de délai ou de flux telles que `context canceled while waiting for connections`.",
      "3. Microphone système :",
      "   - Vérifie que l'accès au microphone est accordé au client desktop et que le périphérique d'entrée par défaut est actif et disponible.",
      "4. Lien du Gateway local :",
      "   - Vérifie le relais WebSocket `/voice/ws` du Gateway local et les journaux `mgy` pour d'éventuelles erreurs upstream.",
      "   - Si `/voice/ws` renvoie HTTP 404, le relais vocal en temps réel est désactivé sur ce backend (ex. : `agy remote-control serve`).",
      "",
      "[Exigences de réponse]",
      "- Indique d'abord la cause racine avec des preuves concrètes (journaux ou sorties de commandes), puis les étapes de résolution.",
      "- Applique directement les correctifs sûrs ; préviens avant de modifier des réglages, redémarrer un service ou demander une reconnexion.",
      "- Vérifie ensuite que la voix fonctionne de nouveau."
    ].join("\n");
  }
  if (lang === "id") {
    return [
      "[Tugas] Diagnosis mengapa suara real-time (Gemini Live) gagal terhubung atau terputus mendadak di komputer ini.",
      "",
      "[Gejala]",
      "- Panggilan suara gagal tersambung atau tiba-tiba terputus (mis. \"Couldn't connect / Try again\").",
      "",
      "[Langkah pemeriksaan (berurutan)]",
      "1. Login & OAuth Scope:",
      "   - Periksa apakah token OAuth saat ini mencakup seluruh izin suara yang dibutuhkan; sesi lama mungkin belum memilikinya.",
      "   - Jika perlu otorisasi ulang, tutup Antigravity sepenuhnya, ubah nama atau pindahkan file `jetski-standalone-oauth-token`, lalu buka lagi dan login ulang.",
      "2. Jaringan, Firewall, VPN & Streaming gRPC:",
      "   - Suara real-time memerlukan streaming dua arah persisten HTTP/2 / gRPC ke `*.googleapis.com`.",
      "   - Periksa apakah jaringan, VPN, firewall, atau proxy memblokir atau memutus koneksi HTTP/2 / gRPC.",
      "   - Periksa log untuk error batas waktu atau stream seperti `context canceled while waiting for connections`.",
      "3. Mikrofon sistem:",
      "   - Pastikan izin mikrofon sistem sudah diberikan ke aplikasi desktop serta perangkat input bawaan aktif dan tidak sedang dipakai aplikasi lain.",
      "4. Jalur Gateway lokal:",
      "   - Periksa relay WebSocket `/voice/ws` pada Gateway lokal dan log `mgy` untuk error upstream.",
      "   - Jika `/voice/ws` mengembalikan HTTP 404, relay suara real-time dinonaktifkan pada backend ini (mis. `agy remote-control serve`).",
      "",
      "[Ketentuan jawaban]",
      "- Laporkan akar masalah beserta bukti konkret (log atau output perintah) terlebih dahulu, lalu langkah perbaikannya.",
      "- Terapkan perbaikan aman secara otomatis; beri tahu dulu sebelum mengubah konfigurasi, memulai ulang layanan, atau meminta login ulang.",
      "- Pastikan koneksi suara kembali normal setelah diperbaiki."
    ].join("\n");
  }
  if (lang === "th") {
    return [
      "[ภารกิจ] วิเคราะห์สาเหตุที่เสียงเรียลไทม์ (Gemini Live) เชื่อมต่อไม่ได้หรือหลุดกะทันหันบนคอมพิวเตอร์เครื่องนี้",
      "",
      "[อาการ]",
      "- โทรด้วยเสียงไม่ติดหรือสายหลุดกลางคัน (เช่น \"Couldn't connect / Try again\")",
      "",
      "[ขั้นตอนตรวจสอบ (ตามลำดับ)]",
      "1. การเข้าสู่ระบบและ OAuth Scope:",
      "   - ตรวจสอบว่าโทเค็น OAuth ปัจจุบันมีสิทธิ์ด้านเสียงครบหรือไม่ เซสชันเก่าอาจขาดสิทธิ์ดังกล่าว",
      "   - หากต้องขอสิทธิ์ใหม่ ให้ปิด Antigravity ให้สนิท เปลี่ยนชื่อหรือย้ายไฟล์ `jetski-standalone-oauth-token` แล้วเปิดใหม่และลงชื่อเข้าใช้อีกครั้ง",
      "2. เครือข่าย ไฟร์วอลล์ VPN และสตรีมมิง gRPC:",
      "   - เสียงเรียลไทม์ต้องใช้การสตรีมสองทางแบบต่อเนื่องผ่าน HTTP/2 / gRPC ไปยัง `*.googleapis.com`",
      "   - ตรวจสอบว่าเครือข่าย VPN ไฟร์วอลล์ หรือพร็อกซีบล็อกหรือตัดการเชื่อมต่อ HTTP/2 / gRPC หรือไม่",
      "   - ตรวจบันทึกหาข้อผิดพลาดหมดเวลาหรือสตรีม เช่น `context canceled while waiting for connections`",
      "3. ไมโครโฟนระบบ:",
      "   - ตรวจสอบว่าแอปเดสก์ท็อปได้รับสิทธิ์ไมโครโฟนแล้ว และอุปกรณ์อินพุตเริ่มต้นทำงานปกติไม่ถูกแอปอื่นยึดไว้",
      "4. เส้นทาง Gateway ในเครื่อง:",
      "   - ตรวจ WebSocket relay `/voice/ws` ของ Gateway ในเครื่องและบันทึก `mgy` หาข้อผิดพลาดจากต้นทาง",
      "   - หาก `/voice/ws` คืนค่า HTTP 404 แสดงว่าแบ็กเอนด์นี้ปิดรีเลย์เสียงเรียลไทม์อยู่ (เช่น `agy remote-control serve`)",
      "",
      "[ข้อกำหนดคำตอบ]",
      "- รายงานสาเหตุหลักพร้อมหลักฐานชัดเจน (บันทึกหรือผลคำสั่ง) ก่อน แล้วตามด้วยขั้นตอนแก้ไข",
      "- แก้ไขจุดที่ปลอดภัยได้ทันที แต่หากต้องเปลี่ยนการตั้งค่า รีสตาร์ตบริการ หรือเข้าสู่ระบบใหม่ ให้แจ้งก่อนดำเนินการ",
      "- ตรวจสอบให้แน่ใจว่าเสียงกลับมาใช้งานได้หลังแก้ไข"
    ].join("\n");
  }
  if (lang === "it") {
    return [
      "[Attività] Diagnostica perché la voce in tempo reale (Gemini Live) non si connette o si interrompe su questo computer.",
      "",
      "[Sintomi]",
      "- La chiamata vocale non riesce a connettersi o si interrompe all'improvviso (es. \"Couldn't connect / Try again\").",
      "",
      "[Controlli (in ordine)]",
      "1. Accesso e OAuth Scope:",
      "   - Verifica che il token OAuth corrente includa tutti i permessi vocali richiesti; le sessioni precedenti potrebbero non averli.",
      "   - Se serve una nuova autorizzazione, chiudi del tutto Antigravity, rinomina o sposta il file `jetski-standalone-oauth-token`, poi riapri e accedi nuovamente.",
      "2. Rete, firewall, VPN e streaming gRPC:",
      "   - La voce in tempo reale richiede streaming bidirezionale persistente HTTP/2 / gRPC verso `*.googleapis.com`.",
      "   - Controlla se rete, VPN, firewall o proxy bloccano o interrompono le connessioni HTTP/2 / gRPC.",
      "   - Cerca nei log errori di timeout o stream come `context canceled while waiting for connections`.",
      "3. Microfono di sistema:",
      "   - Verifica che il client desktop abbia il permesso del microfono e che il dispositivo di ingresso predefinito sia attivo e disponibile.",
      "4. Percorso Gateway locale:",
      "   - Controlla il relay WebSocket `/voice/ws` del Gateway locale e i log `mgy` per errori upstream.",
      "   - Se `/voice/ws` restituisce HTTP 404, il relay vocale in tempo reale è disattivato su questo backend (es. `agy remote-control serve`).",
      "",
      "[Requisiti della risposta]",
      "- Indica prima la causa principale con prove concrete (log o output dei comandi), poi i passaggi di risoluzione.",
      "- Applica direttamente le correzioni sicure; avvisa prima di modificare impostazioni, riavviare servizi o richiedere un nuovo accesso.",
      "- Conferma al termine che la voce torni a funzionare normalmente."
    ].join("\n");
  }
  if (lang === "pl") {
    return [
      "[Zadanie] Zdiagnozuj, dlaczego głos w czasie rzeczywistym (Gemini Live) nie łączy się lub niespodziewanie rozłącza na tym komputerze.",
      "",
      "[Objawy]",
      "- Połączenie głosowe nie może się nawiązać albo nagle się zrywa (np. \"Couldn't connect / Try again\").",
      "",
      "[Kroki sprawdzania (po kolei)]",
      "1. Logowanie i OAuth Scope:",
      "   - Sprawdź, czy bieżący token OAuth zawiera wszystkie wymagane uprawnienia głosowe; starsze sesje mogą ich nie mieć.",
      "   - Jeśli potrzebna jest ponowna autoryzacja, zamknij całkowicie Antigravity, zmień nazwę lub przenieś plik `jetski-standalone-oauth-token`, a następnie otwórz aplikację i zaloguj się ponownie.",
      "2. Sieć, zapora, VPN i strumieniowanie gRPC:",
      "   - Głos w czasie rzeczywistym wymaga stałego dwukierunkowego strumienia HTTP/2 / gRPC do `*.googleapis.com`.",
      "   - Sprawdź, czy sieć, VPN, zapora lub proxy nie blokują ani nie zrywają połączeń HTTP/2 / gRPC.",
      "   - Przejrzyj logi pod kątem błędów limitu czasu lub strumienia, takich jak `context canceled while waiting for connections`.",
      "3. Mikrofon systemowy:",
      "   - Sprawdź, czy klient desktopowy ma przyznane uprawnienia do mikrofonu oraz czy domyślne urządzenie wejściowe jest aktywne i nieużywane przez inną aplikację.",
      "4. Połączenie z lokalnym Gateway:",
      "   - Sprawdź przekaźnik WebSocket `/voice/ws` lokalnego Gateway oraz logi `mgy` pod kątem błędów upstream.",
      "   - Jeśli `/voice/ws` zwraca HTTP 404, przekaźnik głosowy w czasie rzeczywistym jest wyłączony na tym backendzie (np. `agy remote-control serve`).",
      "",
      "[Wymagania dotyczące odpowiedzi]",
      "- Najpierw podaj główną przyczynę wraz z konkretnymi dowodami (logi lub wynik poleceń), a następnie kroki naprawy.",
      "- Bezpieczne poprawki zastosuj od razu; ostrzeż przed zmianą ustawień, restartem usług lub wymuszeniem ponownego logowania.",
      "- Na końcu potwierdź, że połączenie głosowe znowu działa prawidłowo."
    ].join("\n");
  }
  if (lang === "ar") {
    return [
      "[المهمة] شخّص سبب تعذر اتصال الصوت الفوري (Gemini Live) أو انقطاعه المفاجئ على هذا الجهاز.",
      "",
      "[الأعراض]",
      "- تعذر إنشاء المكالمة الصوتية أو انقطاعها فجأة (مثل \"Couldn't connect / Try again\").",
      "",
      "[خطوات الفحص (بالترتيب)]",
      "1. تسجيل الدخول ونطاق OAuth Scope:",
      "   - تحقق من أن رمز OAuth الحالي يتضمن جميع أذونات الصوت المطلوبة؛ قد تفتقر الجلسات القديمة إليها.",
      "   - إذا لزم تجديد التفويض، أغلق Antigravity بالكامل ثم أعد تسمية أو نقل ملف `jetski-standalone-oauth-token`، ثم أعد التشغيل وسجّل الدخول مجددًا.",
      "2. الشبكة وجدار الحماية وVPN وبث gRPC:",
      "   - يتطلب الصوت الفوري بث HTTP/2 / gRPC ثنائي الاتجاه ومستمر إلى `*.googleapis.com`.",
      "   - تحقق مما إذا كانت الشبكة أو VPN أو جدار الحماية أو الوكيل يقطع اتصالات HTTP/2 / gRPC.",
      "   - افحص السجلات بحثًا عن أخطاء المهلة أو البث مثل `context canceled while waiting for connections`.",
      "3. ميكروفون النظام:",
      "   - تأكد من منح تطبيق سطح المكتب إذن الميكروفون وأن جهاز الإدخال الافتراضي نشط وغير مستخدم من تطبيق آخر.",
      "4. مسار Gateway المحلي:",
      "   - افحص WebSocket Relay `/voice/ws` في Gateway المحلي وسجلات `mgy` بحثًا عن أخطاء الخادم الأعلى.",
      "   - إذا أعاد `/voice/ws` رمز HTTP 404، فإن مرحّل الصوت الفوري معطّل على هذه الواجهة الخلفية (مثل `agy remote-control serve`).",
      "",
      "[متطلبات الرد]",
      "- اذكر السبب الجذري أولًا مع أدلة ملموسة (السجلات أو مخرجات الأوامر)، ثم خطوات الحل.",
      "- طبّق الإصلاحات الآمنة مباشرة؛ نبّه قبل تعديل الإعدادات أو إعادة تشغيل الخدمات أو طلب تسجيل دخول جديد.",
      "- أكّد في النهاية عودة الصوت الفوري للعمل بشكل طبيعي."
    ].join("\n");
  }
  if (lang === "uk") {
    return [
      "[Завдання] Діагностуй, чому голос у реальному часі (Gemini Live) не підключається або раптово переривається на цьому комп'ютері.",
      "",
      "[Симптоми]",
      "- Голосовий виклик не вдається встановити або він раптово обривається (наприклад, \"Couldn't connect / Try again\").",
      "",
      "[Кроки перевірки (по черзі)]",
      "1. Вхід та OAuth Scope:",
      "   - Перевір, чи поточний токен OAuth містить усі потрібні голосові дозволи; старіші сесії можуть їх не мати.",
      "   - Якщо потрібна повторна авторизація, повністю закрий Antigravity, перейменуй або перемісти файл `jetski-standalone-oauth-token`, а потім відкрий застосунок і увійди знову.",
      "2. Мережа, брандмауер, VPN і потокове gRPC:",
      "   - Голос у реальному часі потребує постійного двонапрямного потоку HTTP/2 / gRPC до `*.googleapis.com`.",
      "   - Перевір, чи мережа, VPN, брандмауер або проксі не блокують чи не обривають з'єднання HTTP/2 / gRPC.",
      "   - Переглянь логи щодо помилок таймауту чи потоку, наприклад `context canceled while waiting for connections`.",
      "3. Системний мікрофон:",
      "   - Переконайся, що десктопний клієнт має дозвіл на мікрофон, а типовий пристрій вводу активний і не зайнятий іншим застосунком.",
      "4. Маршрут локального Gateway:",
      "   - Перевір WebSocket Relay `/voice/ws` локального Gateway і логи `mgy` щодо помилок upstream.",
      "   - Якщо `/voice/ws` повертає HTTP 404, голосовий ретранслятор вимкнено на цьому бекенді (наприклад, `agy remote-control serve`).",
      "",
      "[Вимоги до відповіді]",
      "- Спершу вкажи першопричину з конкретними доказами (логи або вивід команд), а потім кроки виправлення.",
      "- Безпечні виправлення застосуй одразу; попередь перед зміною налаштувань, перезапуском сервісів або вимогою повторного входу.",
      "- Наприкінці підтвердь, що голос у реальному часі знову працює справно."
    ].join("\n");
  }
  if (lang === "he") {
    return [
      "[משימה] אבחן מדוע קול בזמן אמת (Gemini Live) לא מתחבר או מתנתק בפתאומיות במחשב זה.",
      "",
      "[תסמינים]",
      "- שיחת הקול לא מצליחה להתחבר או נקטעת בפתאומיות (למשל \"Couldn't connect / Try again\").",
      "",
      "[שלבי בדיקה (לפי הסדר)]",
      "1. התחברות והרשאות OAuth Scope:",
      "   - ודא שאסימון ה-OAuth הנוכחי כולל את כל הרשאות הקול הנדרשות; הפעלות ישנות עלולות להיות חסרות אותן.",
      "   - אם נדרשת הרשאה מחדש, סגור את Antigravity לחלוטין, שנה שם או העבר את הקובץ `jetski-standalone-oauth-token`, ואז פתח מחדש והתחבר.",
      "2. רשת, חומת אש, VPN והזרמת gRPC:",
      "   - קול בזמן אמת דורש הזרמת HTTP/2 / gRPC דו-כיוונית רציפה אל `*.googleapis.com`.",
      "   - בדוק אם הרשת, ה-VPN, חומת האש או הפרוקסי חוסמים או מנתקים חיבורי HTTP/2 / gRPC.",
      "   - בדוק בלוגים שגיאות תם-זמן או הזרמה כגון `context canceled while waiting for connections`.",
      "3. מיקרופון מערכת:",
      "   - ודא שניתנה ללקוח שולחן העבודה הרשאת מיקרופון ושמכשיר הקלט ברירת המחדל פעיל ואינו בשימוש אפליקציה אחרת.",
      "4. נתיב Gateway מקומי:",
      "   - בדוק את ממסר ה-WebSocket `/voice/ws` ב-Gateway המקומי ואת לוגי `mgy` עבור שגיאות שרת.",
      "   - אם `/voice/ws` מחזיר HTTP 404, ממסר הקול בזמן אמת מושבת בצד השרת (למשל `agy remote-control serve`).",
      "",
      "[דרישות מענה]",
      "- ציין קודם את סיבת השורש עם ראיות קונקרטיות (לוגים או פלט פקודות), ולאחר מכן את שלבי התיקון.",
      "- בצע תיקונים בטוחים ישירות; התרע לפני שינוי הגדרות, הפעלה מחדש של שירותים או דרישה להתחברות מחדש.",
      "- אשר בסיום שהקול בזמן אמת חזר לפעול כראוי."
    ].join("\n");
  }
  if (lang === "ms") {
    return [
      "[Tugas] Diagnosis punca suara masa nyata (Gemini Live) tidak dapat bersambung atau terputus secara tiba-tiba pada komputer ini.",
      "",
      "[Gejala]",
      "- Panggilan suara gagal disambungkan atau terputus mendadak (cth. \"Couldn't connect / Try again\").",
      "",
      "[Langkah Semakan (mengikut turutan)]",
      "1. Log Masuk & OAuth Scope:",
      "   - Sahkan token OAuth semasa mengandungi semua kebenaran suara yang diperlukan; sesi lama mungkin kekurangan skop tersebut.",
      "   - Jika pengesahan semula diperlukan, tutup Antigravity sepenuhnya, namakan semula atau alihkan fail `jetski-standalone-oauth-token`, kemudian buka semula dan log masuk.",
      "2. Rangkaian, Tembok Api, VPN & Penstriman gRPC:",
      "   - Suara masa nyata memerlukan penstriman dwiarah berterusan HTTP/2 / gRPC ke `*.googleapis.com`.",
      "   - Semak sama ada rangkaian, VPN, tembok api atau proksi menyekat atau memutuskan sambungan HTTP/2 / gRPC.",
      "   - Periksa log untuk ralat tamat masa atau penstriman seperti `context canceled while waiting for connections`.",
      "3. Mikrofon Sistem:",
      "   - Pastikan klien desktop diberi kebenaran mikrofon dan peranti input lalai aktif serta tidak digunakan oleh apl lain.",
      "4. Laluan Gateway Tempatan:",
      "   - Semak WebSocket Relay `/voice/ws` pada Gateway tempatan dan log `mgy` untuk ralat hulu.",
      "   - Jika `/voice/ws` memulangkan HTTP 404, geganti suara masa nyata dinyahdayakan pada bahagian belakang ini (cth. `agy remote-control serve`).",
      "",
      "[Keperluan Jawapan]",
      "- Nyatakan punca utama terlebih dahulu berserta bukti konkrit (log atau output perintah), diikuti langkah pembaikan.",
      "- Lakukan pembaikan selamat secara langsung; maklumkan dahulu sebelum mengubah tetapan, memulakan semula perkhidmatan atau meminta log masuk semula.",
      "- Sahkan pada akhirnya bahawa suara masa nyata berfungsi semula dengan normal."
    ].join("\n");
  }
  return [
    "[Task] Diagnose why real-time voice (Gemini Live) cannot connect or was unexpectedly interrupted on this computer.",
    "",
    "[Symptoms]",
    "- Voice calls fail to connect or drop unexpectedly (e.g. \"Couldn't connect / Try again\").",
    "",
    "[Troubleshooting Steps (in order)]",
    "1. Sign-in & OAuth Scope:",
    "   - Check whether the current OAuth token includes all required voice scopes; older sessions may be missing voice permissions.",
    "   - If re-authorization is needed, quit Antigravity completely, rename or move the `jetski-standalone-oauth-token` file, then relaunch and sign in again to refresh scopes.",
    "2. Network, Firewall, VPN & gRPC Streaming:",
    "   - Real-time voice requires persistent bidirectional HTTP/2 / gRPC streaming to `*.googleapis.com`.",
    "   - Check whether the network, VPN, corporate firewall, or proxy is dropping or blocking HTTP/2 / gRPC connections.",
    "   - Inspect logs for timeout or stream errors such as `context canceled while waiting for connections`.",
    "3. System Microphone:",
    "   - Verify that microphone access is granted to the desktop client and that the default input device is active and not exclusively held by another app.",
    "4. Local Gateway Link:",
    "   - Check the local gateway `/voice/ws` WebSocket relay and `mgy` logs for upstream errors.",
    "   - If upstream `/voice/ws` returns HTTP 404, real-time voice relay is disabled by this backend (e.g. `agy remote-control serve`).",
    "",
    "[Output Requirements]",
    "- Report the root cause with concrete evidence (logs or command output) first, followed by fix steps.",
    "- Apply safe fixes automatically; explain before changing configs, restarting services, or requiring re-login.",
    "- Verify whether voice connectivity is restored after the fix."
  ].join("\n");
}

// --- Full-Duplex Real-time Voice Call Manager (jetski-voice-proto) ---
const WebVoiceCallManager = {
  _troubleshootBubbleShown: false,
  isInCall: false,
  callState: "idle", // idle | connecting | listening | reconnecting

  hasShownTroubleshootBubble() {
    if (this._troubleshootBubbleShown) return true;
    try {
      if (localStorage.getItem(VOICE_TROUBLESHOOT_SHOWN_KEY) === "true") {
        this._troubleshootBubbleShown = true;
        return true;
      }
    } catch (_) {}
    return false;
  },

  markTroubleshootBubbleShown() {
    this._troubleshootBubbleShown = true;
    try {
      localStorage.setItem(VOICE_TROUBLESHOOT_SHOWN_KEY, "true");
    } catch (_) {}
  },

  isVoiceModeEnabled() {
    try {
      return localStorage.getItem("ag_enable_voice_mode") === "true";
    } catch (_) {
      return false;
    }
  },

  setVoiceModeEnabled(enabled) {
    try {
      localStorage.setItem("ag_enable_voice_mode", enabled ? "true" : "false");
    } catch (_) {}
    if (!enabled && this.isInCall) {
      this.endCall();
    } else {
      updateChatControls(isCascadeRunning(activeCascadeId), null, false);
    }
  },
  isMicMuted: false,
  isSpeakerMuted: false,
  playbackSpeed: 1.0,
  supportedSpeeds: [0.75, 1.0, 1.25, 1.5, 1.75, 2.0],
  isAgentSpeaking: false,
  soundLevels: new Array(16).fill(0.14),
  ws: null,
  audioCtx: null,
  mediaStream: null,
  scriptNode: null,
  gainNode: null,
  nextPlayTime: 0,
  activeSources: [],
  durationTimer: null,
  startedAt: 0,
  subtitleTimer: null,
  agentSpeakingTimer: null,
  voiceName: "Fola",
  availableVoices: ["Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari"],
  voiceSettingsSupported: null,
  _voiceSyncInFlight: false,

  _t(key) {
    return (typeof t === "function") ? t(key) : key;
  },

  syncVoiceSettingsUI() {
    const row = document.getElementById("settings-voice-name-row");
    const select = document.getElementById("settings-voice-name-select");
    const enabled = this.isVoiceModeEnabled();
    const shouldShow = enabled && this.voiceSettingsSupported !== false;
    if (row) {
      row.classList.toggle("hidden", !shouldShow);
    }
    if (select) {
      const voices = Array.isArray(this.availableVoices) && this.availableVoices.length
        ? this.availableVoices
        : ["Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari"];
      const currentKey = voices.join("|");
      if (select.dataset.voiceCatalog !== currentKey) {
        select.innerHTML = "";
        voices.forEach((v) => {
          const opt = document.createElement("option");
          opt.value = v;
          opt.textContent = v;
          select.appendChild(opt);
        });
        select.dataset.voiceCatalog = currentKey;
      }
      select.value = this.voiceName || "Fola";
      select.disabled = Boolean(this._voiceSyncInFlight);
    }
    this.renderVoicePopoverList();
  },

  renderVoicePopoverList() {
    const listEl = document.getElementById("voice-name-popover-list");
    if (!listEl) return;
    const voices = Array.isArray(this.availableVoices) && this.availableVoices.length
      ? this.availableVoices
      : ["Arlo", "Cleo", "Finn", "Fola", "Gero", "Lora", "Neno", "Olin", "Tari"];
    listEl.innerHTML = "";
    voices.forEach((v) => {
      const btn = document.createElement("button");
      btn.type = "button";
      const isActive = v.toLowerCase() === String(this.voiceName || "Fola").toLowerCase();
      btn.className = "voice-name-popover-item" + (isActive ? " active" : "");
      btn.setAttribute("role", "menuitemradio");
      btn.setAttribute("aria-checked", isActive ? "true" : "false");
      const label = document.createElement("span");
      label.textContent = v;
      const check = document.createElement("span");
      check.textContent = isActive ? "✓" : "";
      btn.appendChild(label);
      btn.appendChild(check);
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        this.closeVoicePopover();
        this.setVoiceName(v);
      });
      listEl.appendChild(btn);
    });
  },

  openVoicePopover() {
    if (this.voiceSettingsSupported === false) return;
    const pop = document.getElementById("voice-name-popover");
    if (!pop) return;
    this.renderVoicePopoverList();
    pop.classList.remove("hidden");
  },

  closeVoicePopover() {
    const pop = document.getElementById("voice-name-popover");
    if (pop) pop.classList.add("hidden");
  },

  async refreshVoiceSettings() {
    try {
      const r = await fetch("/gateway/voice/settings", { credentials: "same-origin" });
      if (r.status === 404 || r.status === 405 || r.status === 501) {
        this.voiceSettingsSupported = false;
        this.syncVoiceSettingsUI();
        return;
      }
      if (!r.ok) return;
      const d = await r.json().catch(() => null);
      if (!d || typeof d !== "object") return;
      this.voiceSettingsSupported = d.supported !== false;
      if (typeof d.voiceName === "string" && d.voiceName.trim()) {
        this.voiceName = d.voiceName.trim();
      }
      if (Array.isArray(d.availableVoices) && d.availableVoices.length) {
        const cleaned = d.availableVoices.map((v) => String(v || "").trim()).filter(Boolean);
        if (cleaned.length) this.availableVoices = cleaned;
      }
      this.syncVoiceSettingsUI();
    } catch (_) {}
  },

  async setVoiceName(nextVoice) {
    const clean = String(nextVoice || "").trim();
    if (!clean) return;
    const previous = this.voiceName;
    if (clean.toLowerCase() === String(previous || "").toLowerCase()) return;
    const reqSeq = (this._voiceChangeSeq = (this._voiceChangeSeq || 0) + 1);
    this.voiceName = clean;
    this._voiceSyncInFlight = true;
    this.syncVoiceSettingsUI();
    try {
      const r = await fetch("/gateway/voice/settings", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ voiceName: clean }),
      });
      if (reqSeq !== this._voiceChangeSeq) return;
      if (r.status === 404 || r.status === 405 || r.status === 501) {
        this.voiceName = previous;
        this.voiceSettingsSupported = false;
        if (typeof showToast === "function") {
          showToast(this._t("当前电脑网关版本较旧，不支持切换「语音音色」，请先运行 mgy update 升级网关。"), 4500);
        }
        return;
      }
      if (!r.ok) {
        this.voiceName = previous;
        if (typeof showToast === "function") {
          showToast(this._t("同步失败，请检查网关连接"), 3500);
        }
        return;
      }
      const d = await r.json().catch(() => null);
      if (reqSeq !== this._voiceChangeSeq) return;
      if (d && typeof d.voiceName === "string" && d.voiceName.trim()) {
        this.voiceName = d.voiceName.trim();
      }
      if (d && Array.isArray(d.availableVoices) && d.availableVoices.length) {
        const cleaned = d.availableVoices.map((v) => String(v || "").trim()).filter(Boolean);
        if (cleaned.length) this.availableVoices = cleaned;
      }
      this.voiceSettingsSupported = d ? (d.supported !== false) : true;
      if (typeof showToast === "function") {
        showToast(`${this.voiceName} · ${this._t("下次实时语音会话生效")}`, 2600);
      }
    } catch (_) {
      if (reqSeq !== this._voiceChangeSeq) return;
      this.voiceName = previous;
      if (typeof showToast === "function") {
        showToast(this._t("同步失败，请检查网关连接"), 3500);
      }
    } finally {
      if (reqSeq === this._voiceChangeSeq) {
        this._voiceSyncInFlight = false;
        this.syncVoiceSettingsUI();
      }
    }
  },

  initUI() {
    const barsEl = document.getElementById("voice-waveform-bars");
    if (barsEl && !barsEl.children.length) {
      barsEl.innerHTML = this.soundLevels.map(() => `<span class="voice-wave-bar"></span>`).join("");
    }
    if (this._uiInitialized) return;
    this._uiInitialized = true;
    document.getElementById("btn-vtb-retry")?.addEventListener("click", () => this.hideTroubleshootBubble());
    document.getElementById("btn-vtb-troubleshoot")?.addEventListener("click", () => this.sendTroubleshootPrompt());
    const speedBtn = document.getElementById("btn-voice-speed");
    if (speedBtn) {
      let longPressTimer = null;
      let suppressNextClick = false;
      const clearHold = () => {
        if (longPressTimer) {
          clearTimeout(longPressTimer);
          longPressTimer = null;
        }
      };
      speedBtn.addEventListener("pointerdown", (e) => {
        if (e.button === 2) return;
        clearHold();
        suppressNextClick = false;
        longPressTimer = setTimeout(() => {
          longPressTimer = null;
          suppressNextClick = true;
          this.openVoicePopover();
        }, 450);
      });
      speedBtn.addEventListener("pointerup", clearHold);
      speedBtn.addEventListener("pointercancel", clearHold);
      speedBtn.addEventListener("pointerleave", clearHold);
      speedBtn.addEventListener("contextmenu", (e) => {
        if (this.voiceSettingsSupported === false) return;
        e.preventDefault();
        clearHold();
        this.openVoicePopover();
      });
      speedBtn.addEventListener("click", () => {
        if (suppressNextClick) {
          suppressNextClick = false;
          return;
        }
        this.closeVoicePopover();
        this.cycleSpeed();
      });
    }
    document.addEventListener("click", (e) => {
      const wrap = document.querySelector(".voice-speed-wrap");
      if (wrap && !wrap.contains(e.target)) {
        this.closeVoicePopover();
      }
    });
    document.addEventListener("keydown", (e) => {
      if (e.key === "Escape") this.closeVoicePopover();
    });
    document.getElementById("btn-voice-mic")?.addEventListener("click", () => this.toggleMicMute());
    document.getElementById("btn-voice-speaker")?.addEventListener("click", () => this.toggleSpeakerMute());
    document.getElementById("btn-voice-stop-task")?.addEventListener("click", () => {
      if (typeof cancelCurrentTask === "function") cancelCurrentTask();
    });
  },

  FAILURE_REASON_RELAY_DISABLED: 100,

  async startCall() {
    if (this.isInCall || this.isStarting) {
      this.endCall();
      return;
    }
    if (typeof isFeatureAvailable === "function" && typeof GATEWAY_FEATURE !== "undefined" && !isFeatureAvailable(GATEWAY_FEATURE.VOICE_CALL)) {
      showToast("当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。", 4500);
      return;
    }
    this.isStarting = true;
    const callSeq = (this._callSeq = (this._callSeq || 0) + 1);
    this.initUI();
    this.refreshVoiceSettings();

    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: {
          channelCount: 1,
          sampleRate: 16000,
          echoCancellation: true,
          noiseSuppression: true,
          autoGainControl: false
        }
      });
      if (this._callSeq !== callSeq || !this.isStarting) {
        try { stream.getTracks().forEach(t => t.stop()); } catch (_) {}
        return;
      }
      this.mediaStream = stream;
    } catch (err) {
      if (this._callSeq === callSeq) this.isStarting = false;
      showToast("需要麦克风权限才能开启实时语音对话");
      return;
    }

    // Ensure cascadeId exists if currently in #draft mode
    let targetCascadeId = activeCascadeId;
    if (!targetCascadeId) {
      try {
        const draft = activeDraftSession || { isPure: true, uri: "", rawId: "outside-of-project" };
        const createPayload = {
          workspaceUri: draft.isPure ? "" : (draft.uri || ""),
          prompt: "",
          model: activeModel || "",
          projectId: draft.isPure ? "outside-of-project" : (draft.rawId || "")
        };
        if (draft.isCloud) {
          createPayload.cloud = true;
          if (draft.backend) createPayload.backend = draft.backend;
        }
        const res = await fetch("/gateway/cascade/new", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(createPayload)
        });
        const data = await res.json();
        if (this._callSeq !== callSeq || !this.isStarting) {
          this.cleanupMedia();
          return;
        }
        if (data && data.cascadeId) {
          targetCascadeId = data.cascadeId;
          const draftPermMode = window.Phase3?.localDraftPermissionMode || null;
          if (draftPermMode && window.Phase3?.applyDraftPermissionToCascade) {
            await window.Phase3.applyDraftPermissionToCascade(targetCascadeId, draftPermMode);
            window.Phase3.localDraftPermissionMode = null;
          }
          if (this._callSeq !== callSeq || !this.isStarting) {
            this.cleanupMedia();
            return;
          }
          if (draft && draft.draftScopeKey && window.MgyDraftsSync) {
            window.MgyDraftsSync.deleteDraft(draft.draftScopeKey, { reason: "sent", force: true });
          }
          if (typeof activeDraftSession !== "undefined") {
            activeDraftSession = null;
          }
          activeCascadeId = targetCascadeId;
          window.history.replaceState({}, document.title, `#c=${targetCascadeId}`);
          window.Phase3?.onConversationChanged?.(targetCascadeId, false);
          connectStreamWs(targetCascadeId);
        }
      } catch (e) {
        if (this._callSeq === callSeq) this.isStarting = false;
        showToast("无法创建语音会话");
        this.cleanupMedia();
        return;
      }
    }

    if (this._callSeq !== callSeq || !this.isStarting) {
      this.cleanupMedia();
      return;
    }

    this.isStarting = false;
    this.isInCall = true;
    this.callState = "connecting";
    this.isMicMuted = false;
    this.isSpeakerMuted = false;
    this.isAgentSpeaking = false;
    this.startedAt = Date.now();
    this.activeCallCascadeId = targetCascadeId || "";
    this.liveSessionLines = [];
    this._lastLineAt = 0;
    if (this._lastEndedClearTimer) {
      clearTimeout(this._lastEndedClearTimer);
      this._lastEndedClearTimer = null;
    }
    if (this._postEndReconnectTimer) {
      clearTimeout(this._postEndReconnectTimer);
      this._postEndReconnectTimer = null;
    }
    this.lastEndedCascadeId = "";
    this.lastEndedVoiceChat = null;
    try {
      this.setupAudioContext();
    } catch (_) {
      showToast(typeof t === "function" ? t("无法初始化音频设备") : "无法初始化音频设备");
      this.endCall();
      return;
    }
    this.renderCard();
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);

    if (this.durationTimer) {
      clearInterval(this.durationTimer);
      this.durationTimer = null;
    }
    this.durationTimer = setInterval(() => this.updateTimerUI(), 500);

    const proto = location.protocol === "https:" ? "wss:" : "ws:";
    let wsUrl = `${proto}//${location.host}/voice/ws?conversation_id=${encodeURIComponent(targetCascadeId || "")}&plan_model=${encodeURIComponent(activeModel || "")}&sample_rate=16000`;
    try {
      const resp = await originalFetch("/api/v1/auth/ws-ticket", { method: "POST" });
      if (resp.ok) {
        const data = await resp.json();
        if (data && data.ticket) {
          wsUrl += `&ticket=${encodeURIComponent(data.ticket)}`;
        }
      }
    } catch (_) {}

    if (!this.isInCall || this._callSeq !== callSeq) return;

    let ws;
    try {
      ws = new WebSocket(wsUrl, ["jetski-voice-proto"]);
    } catch (_) {
      showToast("实时语音连接断开");
      this.endCall();
      this.showTroubleshootBubble();
      return;
    }
    ws.binaryType = "arraybuffer";
    this.ws = ws;

    ws.onopen = () => {
      if (this.ws !== ws) return;
      this.callState = "listening";
      if (this.playbackSpeed !== 1.0) {
        this.sendSettingsUpdate(null, this.playbackSpeed);
      }
      this.renderCard();
    };

    ws.onmessage = (ev) => {
      if (this.ws !== ws || !(ev.data instanceof ArrayBuffer)) return;
      this.handleServerFrame(new Uint8Array(ev.data));
    };

    ws.onclose = () => {
      if (this.ws === ws && this.isInCall) {
        this.endCall();
        this.showTroubleshootBubble();
      }
    };

    ws.onerror = () => {
      if (this.ws === ws && this.isInCall) {
        showToast("实时语音连接断开");
        this.endCall();
        this.showTroubleshootBubble();
      }
    };
  },

  // 连接明确失败（已自动挂断）后弹出排查气泡；安装/首次记录后永久只弹一次
  showTroubleshootBubble() {
    if (this.hasShownTroubleshootBubble()) return;
    this.markTroubleshootBubbleShown();
    document.getElementById("voice-troubleshoot-bubble")?.classList.remove("hidden");
  },

  hideTroubleshootBubble() {
    document.getElementById("voice-troubleshoot-bubble")?.classList.add("hidden");
  },

  async sendTroubleshootPrompt() {
    this.hideTroubleshootBubble();
    const inputEl = document.getElementById("chat-input");
    if (!inputEl || typeof sendMessage !== "function") return;
    const prevDraft = inputEl.value;
    inputEl.value = getVoiceTroubleshootPrompt();
    await sendMessage();
    if (prevDraft && !inputEl.value) inputEl.value = prevDraft;
  },

  endCall() {
    const wasInCall = Boolean(this.isInCall);
    const endedCid = this.activeCallCascadeId || activeCascadeId || "";
    const endedLines = Array.isArray(this.liveSessionLines) ? this.liveSessionLines.slice() : [];
    const endedStartedAt = this.startedAt || 0;
    const endedDurationSec = endedStartedAt > 0 ? Math.max(1, Math.round((Date.now() - endedStartedAt) / 1000)) : 0;

    this._callSeq = (this._callSeq || 0) + 1;
    this.isStarting = false;
    this.isInCall = false;
    this.callState = "idle";
    this.isAgentSpeaking = false;
    this.activeCallCascadeId = "";
    this.liveSessionLines = [];
    this._lastLineAt = 0;

    if (wasInCall && endedCid && endedLines.length > 0) {
      this.lastEndedCascadeId = endedCid;
      this.lastEndedVoiceChat = {
        startedAt: endedStartedAt > 0 ? new Date(endedStartedAt).toISOString() : "",
        stoppedAt: new Date().toISOString(),
        durationSec: endedDurationSec,
        summary: "",
        summaryPoints: [],
        summaryPending: true,
        lines: endedLines,
      };
      if (this._lastEndedClearTimer) clearTimeout(this._lastEndedClearTimer);
      this._lastEndedClearTimer = setTimeout(() => {
        this.lastEndedCascadeId = "";
        this.lastEndedVoiceChat = null;
        rerenderCurrentWebVoiceView();
      }, 25000);
    }

    if (this.durationTimer) {
      clearInterval(this.durationTimer);
      this.durationTimer = null;
    }
    if (this.subtitleTimer) {
      clearTimeout(this.subtitleTimer);
      this.subtitleTimer = null;
    }
    if (this.agentSpeakingTimer) {
      clearTimeout(this.agentSpeakingTimer);
      this.agentSpeakingTimer = null;
    }
    if (this.ws) {
      const oldWs = this.ws;
      this.ws = null;
      oldWs.onopen = null;
      oldWs.onmessage = null;
      oldWs.onerror = null;
      oldWs.onclose = null;
      try { oldWs.close(1000, "Hang up"); } catch (_) {}
    }
    this.cleanupMedia();
    const card = document.getElementById("voice-call-card");
    if (card) card.classList.add("hidden");
    const subRow = document.getElementById("voice-live-subtitle-row");
    if (subRow) subRow.classList.add("hidden");
    updateChatControls(isCascadeRunning(activeCascadeId), null, false);

    if (this._postEndReconnectTimer) {
      clearTimeout(this._postEndReconnectTimer);
      this._postEndReconnectTimer = null;
    }
    if (wasInCall && endedCid) {
      rerenderCurrentWebVoiceView();
      if (activeCascadeId === endedCid) {
        connectStreamWs(endedCid, { forceFresh: true });
        this._postEndReconnectTimer = setTimeout(() => {
          this._postEndReconnectTimer = null;
          if (!this.isInCall && !this.isStarting && activeCascadeId === endedCid) {
            connectStreamWs(endedCid, { forceFresh: true });
          }
        }, 1800);
      }
    }
  },

  cleanupMedia() {
    if (this._waveRaf) {
      cancelAnimationFrame(this._waveRaf);
      this._waveRaf = 0;
    }
    this._waveBars = null;
    this.clearPlayback();
    if (this.scriptNode) {
      try { this.scriptNode.onaudioprocess = null; } catch (_) {}
      try { this.scriptNode.disconnect(); } catch (_) {}
      this.scriptNode = null;
    }
    if (this.audioSource) {
      try { this.audioSource.disconnect(); } catch (_) {}
      this.audioSource = null;
    }
    if (this.mediaStream) {
      this.mediaStream.getTracks().forEach(t => t.stop());
      this.mediaStream = null;
    }
    if (this.audioCtx) {
      try { this.audioCtx.close(); } catch (_) {}
      this.audioCtx = null;
    }
    this.gainNode = null;
  },

  setupAudioContext() {
    const AudioContextClass = window.AudioContext || window.webkitAudioContext;
    const ctx = new AudioContextClass();
    this.audioCtx = ctx;
    if (ctx.state === "suspended" && typeof ctx.resume === "function") {
      ctx.resume().catch(() => {});
    }
    this.gainNode = ctx.createGain();
    this.gainNode.gain.value = this.isSpeakerMuted ? 0 : 1;
    this.gainNode.connect(ctx.destination);
    this.nextPlayTime = 0;

    const source = ctx.createMediaStreamSource(this.mediaStream);
    const proc = ctx.createScriptProcessor(2048, 1, 1);
    this.audioSource = source;
    this.scriptNode = proc;
    let sampleAcc = [];

    proc.onaudioprocess = (e) => {
      if (!this.isInCall) return;
      const input = e.inputBuffer.getChannelData(0);
      const inRate = ctx.sampleRate || 48000;
      const ratio = inRate / 16000;
      let sumSq = 0;
      for (let i = 0; i < input.length; i += ratio) {
        const idx = Math.min(input.length - 1, Math.floor(i));
        const s = Math.max(-1, Math.min(1, input[idx]));
        sumSq += s * s;
        sampleAcc.push(s < 0 ? Math.round(s * 32768) : Math.round(s * 32767));
      }
      if (!this.isAgentSpeaking) {
        const rms = Math.sqrt(sumSq / Math.max(1, input.length / ratio));
        this.pushWaveLevel(this.isMicMuted ? 0.10 : Math.min(1.0, Math.max(0.12, rms * 5.2)));
      }
      while (sampleAcc.length >= 640) {
        const chunkSamples = sampleAcc.splice(0, 640);
        if (this.ws && this.ws.readyState === WebSocket.OPEN) {
          const pcmBytes = new Uint8Array(1280);
          if (!this.isMicMuted) {
            const view = new DataView(pcmBytes.buffer);
            for (let j = 0; j < 640; j++) {
              view.setInt16(j * 2, chunkSamples[j], true);
            }
          }
          const frame = new Uint8Array(3 + 1280);
          frame[0] = 0x12; // field 2, wire type 2
          frame[1] = 0x80; // varint 1280 low
          frame[2] = 0x0a; // varint 1280 high
          frame.set(pcmBytes, 3);
          try { this.ws.send(frame.buffer); } catch (_) {}
        }
      }
    };

    source.connect(proc);
    proc.connect(ctx.destination);
  },

  enqueuePcm24k(pcmBytes) {
    if (!this.audioCtx || !this.gainNode) return;
    const sampleCount = Math.floor(pcmBytes.byteLength / 2);
    if (sampleCount <= 0) return;

    const audioBuf = this.audioCtx.createBuffer(1, sampleCount, 24000);
    const ch = audioBuf.getChannelData(0);
    const view = new DataView(pcmBytes.buffer, pcmBytes.byteOffset, pcmBytes.byteLength);
    let sumSq = 0;
    for (let i = 0; i < sampleCount; i++) {
      const f = view.getInt16(i * 2, true) / 32768;
      ch[i] = f;
      sumSq += f * f;
    }

    const rms = Math.sqrt(sumSq / sampleCount);
    const wasSpeaking = this.isAgentSpeaking;
    this.isAgentSpeaking = true;
    this.pushWaveLevel(Math.min(1.0, Math.max(0.16, rms * 4.5)));
    if (!wasSpeaking) {
      this.renderCard();
    }

    const src = this.audioCtx.createBufferSource();
    src.buffer = audioBuf;
    src.connect(this.gainNode);
    const now = this.audioCtx.currentTime;
    const startAt = Math.max(now + 0.01, this.nextPlayTime);
    src.start(startAt);
    this.nextPlayTime = startAt + audioBuf.duration;
    this.activeSources.push(src);
    src.onended = () => {
      this.activeSources = this.activeSources.filter(s => s !== src);
      if (!this.isInCall) return;
      if (this.activeSources.length === 0) {
        if (this.agentSpeakingTimer) clearTimeout(this.agentSpeakingTimer);
        this.agentSpeakingTimer = setTimeout(() => {
          this.agentSpeakingTimer = null;
          if (!this.isInCall) return;
          this.isAgentSpeaking = false;
          this.renderCard();
        }, 240);
      }
    };
  },

  clearPlayback() {
    if (this.agentSpeakingTimer) {
      clearTimeout(this.agentSpeakingTimer);
      this.agentSpeakingTimer = null;
    }
    this.activeSources.forEach(s => {
      try { s.onended = null; } catch (_) {}
      try { s.stop(); } catch (_) {}
    });
    this.activeSources = [];
    this.nextPlayTime = 0;
    const wasSpeaking = this.isAgentSpeaking;
    this.isAgentSpeaking = false;
    if (wasSpeaking) {
      this.renderCard();
    }
  },

  toggleMicMute() {
    this.isMicMuted = !this.isMicMuted;
    this.renderCard();
  },

  toggleSpeakerMute() {
    this.isSpeakerMuted = !this.isSpeakerMuted;
    if (this.gainNode) {
      this.gainNode.gain.value = this.isSpeakerMuted ? 0 : 1;
    }
    this.renderCard();
  },

  cycleSpeed() {
    const idx = this.supportedSpeeds.indexOf(this.playbackSpeed);
    this.playbackSpeed = this.supportedSpeeds[(idx + 1) % this.supportedSpeeds.length];
    this.sendSettingsUpdate(null, this.playbackSpeed);
    this.renderCard();
  },

  sendSettingsUpdate(planModelInt, speed) {
    if (!this.ws || this.ws.readyState !== WebSocket.OPEN) return;
    const inner = [];
    if (planModelInt && planModelInt > 0) {
      inner.push(0x08);
      this.writeVarint(planModelInt, inner);
    }
    if (typeof speed === "number") {
      inner.push(0x11);
      const buf = new ArrayBuffer(8);
      new DataView(buf).setFloat64(0, speed, true);
      const arr = new Uint8Array(buf);
      for (let i = 0; i < 8; i++) inner.push(arr[i]);
    }
    if (!inner.length) return;
    const out = [0x1a];
    this.writeVarint(inner.length, out);
    const frame = new Uint8Array(out.concat(inner));
    this.ws.send(frame.buffer);
  },

  writeVarint(val, arr) {
    let v = val >>> 0;
    while (v >= 0x80) {
      arr.push((v & 0x7f) | 0x80);
      v >>>= 7;
    }
    arr.push(v);
  },

  readVarint(bytes, state) {
    let res = 0;
    let shift = 0;
    while (state.offset < bytes.length) {
      const b = bytes[state.offset++];
      res |= (b & 0x7f) << shift;
      if ((b & 0x80) === 0) return res >>> 0;
      shift += 7;
    }
    return null;
  },

  handleServerFrame(bytes) {
    const state = { offset: 0 };
    while (state.offset < bytes.length) {
      const tag = this.readVarint(bytes, state);
      if (tag === null) break;
      const field = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        this.readVarint(bytes, state);
      } else if (wt === 1) {
        state.offset += 8;
      } else if (wt === 5) {
        state.offset += 4;
      } else if (wt === 2) {
        const len = this.readVarint(bytes, state);
        if (len === null || state.offset + len > bytes.length) return;
        const sub = bytes.subarray(state.offset, state.offset + len);
        state.offset += len;
        if (field === 1) {
          this.enqueuePcm24k(sub);
        } else if (field === 2) {
          this.handleStatus(sub);
        } else if (field === 7) {
          const text = this.extractFirstString(sub);
          if (text) this.showSubtitle(text, "ai");
        } else if (field === 8) {
          const text = this.extractFirstString(sub);
          if (text) this.showSubtitle(text, "user");
        } else if (field === 9) {
          this.clearPlayback();
        }
      } else {
        return;
      }
    }
  },

  handleStatus(sub) {
    const st = { offset: 0 };
    let stateVal = 0;
    let failureReason = 0;
    let returnedCascadeId = "";
    while (st.offset < sub.length) {
      const tag = this.readVarint(sub, st);
      if (tag === null) break;
      const f = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        const v = this.readVarint(sub, st);
        if (f === 1) stateVal = v;
        else if (f === 2) failureReason = v;
      } else if (wt === 2) {
        const len = this.readVarint(sub, st);
        if (len === null || st.offset + len > sub.length) break;
        if (f === 6) {
          returnedCascadeId = new TextDecoder().decode(sub.subarray(st.offset, st.offset + len)).trim();
        }
        st.offset += len;
      } else if (wt === 1) {
        st.offset += 8;
      } else if (wt === 5) {
        st.offset += 4;
      } else {
        break;
      }
    }
    if (returnedCascadeId && returnedCascadeId !== this.activeCallCascadeId) {
      this.activeCallCascadeId = returnedCascadeId;
      if (activeCascadeId !== returnedCascadeId) {
        if (typeof activeDraftSession !== "undefined") activeDraftSession = null;
        activeCascadeId = returnedCascadeId;
        window.history.replaceState({}, document.title, `#c=${returnedCascadeId}`);
        window.Phase3?.onConversationChanged?.(returnedCascadeId, false);
        connectStreamWs(returnedCascadeId, { forceFresh: true });
      }
    }
    if (stateVal === 1 || stateVal === 2) {
      this.callState = "listening";
      this.renderCard();
    } else if (stateVal === 3) {
      this.callState = "reconnecting";
      this.renderCard();
    } else if (stateVal === 4) {
      this.endCall();
    } else if (stateVal === 5) {
      this.endCall();
      if (failureReason === this.FAILURE_REASON_RELAY_DISABLED) {
        if (typeof markFeatureUnavailable === "function" && typeof GATEWAY_FEATURE !== "undefined") {
          markFeatureUnavailable(GATEWAY_FEATURE.VOICE_CALL);
        }
        showToast("当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。", 4500);
      } else {
        this.showTroubleshootBubble();
      }
    }
  },

  extractFirstString(sub) {
    const st = { offset: 0 };
    while (st.offset < sub.length) {
      const tag = this.readVarint(sub, st);
      if (tag === null) break;
      const f = tag >>> 3;
      const wt = tag & 0x07;
      if (wt === 0) {
        this.readVarint(sub, st);
      } else if (wt === 2) {
        const len = this.readVarint(sub, st);
        if (len === null || st.offset + len > sub.length) return null;
        if (f === 1) {
          return new TextDecoder().decode(sub.subarray(st.offset, st.offset + len));
        }
        st.offset += len;
      } else if (wt === 1) {
        st.offset += 8;
      } else if (wt === 5) {
        st.offset += 4;
      } else {
        return null;
      }
    }
    return null;
  },

  showSubtitle(text, role) {
    const cleanText = String(text || "").trim();
    if (cleanText) {
      this.appendLiveSessionLine(cleanText, role);
    }
    const row = document.getElementById("voice-live-subtitle-row");
    const badge = document.getElementById("voice-subtitle-badge");
    const textEl = document.getElementById("voice-subtitle-text");
    if (!row || !badge || !textEl) return;
    badge.textContent = role === "ai" ? "AI" : "我";
    badge.classList.toggle("ai", role === "ai");
    textEl.textContent = cleanText;
    row.classList.remove("hidden");
    if (this.subtitleTimer) clearTimeout(this.subtitleTimer);
    this.subtitleTimer = setTimeout(() => {
      row.classList.add("hidden");
    }, 3200);
  },

  appendLiveSessionLine(text, role) {
    const roleKey = role === "ai" ? "ai" : "user";
    const now = Date.now();
    const iso = new Date(now).toISOString();
    if (!Array.isArray(this.liveSessionLines)) this.liveSessionLines = [];
    const last = this.liveSessionLines[this.liveSessionLines.length - 1];
    if (last && last.role === roleKey) {
      if (last.text === text) {
        this._lastLineAt = now;
        return;
      }
      if (text.startsWith(last.text) || last.text.startsWith(text)) {
        last.text = text.length >= last.text.length ? text : last.text;
        this._lastLineAt = now;
        rerenderCurrentWebVoiceView();
        return;
      }
      if (this._lastLineAt && (now - this._lastLineAt) < 4000 && (last.text.length + text.length) < 420) {
        last.text = `${last.text} ${text}`.trim();
        this._lastLineAt = now;
        rerenderCurrentWebVoiceView();
        return;
      }
    }
    this.liveSessionLines.push({ role: roleKey, text, time: iso });
    if (this.liveSessionLines.length > 120) {
      this.liveSessionLines = this.liveSessionLines.slice(-120);
    }
    this._lastLineAt = now;
    rerenderCurrentWebVoiceView();
  },

  getPendingVoiceBubbleItem(cascadeId, serverVoiceItems = []) {
    if (!cascadeId) return null;
    if (this.isInCall && this.activeCallCascadeId === cascadeId && Array.isArray(this.liveSessionLines) && this.liveSessionLines.length > 0) {
      const durSec = this.startedAt ? Math.max(0, Math.round((Date.now() - this.startedAt) / 1000)) : 0;
      const startedIso = this.startedAt ? new Date(this.startedAt).toISOString() : "";
      return {
        type: "user",
        id: "voice-chat-live",
        text: "",
        timestamp: startedIso,
        isLiveVoice: true,
        voiceChat: {
          startedAt: startedIso,
          stoppedAt: "",
          durationSec: durSec,
          summary: "",
          summaryPoints: [],
          summaryPending: false,
          lines: this.liveSessionLines.slice(),
        },
      };
    }
    if (!this.isInCall && this.lastEndedCascadeId === cascadeId && this.lastEndedVoiceChat) {
      const endedMs = Date.parse(this.lastEndedVoiceChat.startedAt || "");
      const covered = serverVoiceItems.some(it => {
        const sMs = Date.parse(it?.voiceChat?.startedAt || it?.timestamp || "");
        if (!Number.isFinite(endedMs) || !Number.isFinite(sMs)) return true;
        return Math.abs(sMs - endedMs) <= 45000;
      });
      if (covered) return null;
      return {
        type: "user",
        id: "voice-chat-live-ended",
        text: "",
        timestamp: this.lastEndedVoiceChat.startedAt || "",
        isLiveVoice: false,
        voiceChat: this.lastEndedVoiceChat,
      };
    }
    return null;
  },

  _flushWaveBars() {
    if (!this._waveBars || !this._waveBars.length || (this._waveBars[0] && this._waveBars[0].isConnected === false)) {
      this._waveBars = Array.from(document.querySelectorAll("#voice-waveform-bars .voice-wave-bar"));
    }
    const bars = this._waveBars;
    for (let i = 0; i < bars.length; i++) {
      const lv = this.soundLevels[i] || 0.14;
      const scaleY = Math.max(4 / 24, Math.min(1, lv));
      bars[i].style.transform = `scaleY(${scaleY.toFixed(3)})`;
    }
  },

  pushWaveLevel(level) {
    this.soundLevels.shift();
    this.soundLevels.push(level);
    if (typeof requestAnimationFrame === "function") {
      if (!this._waveRaf) {
        this._waveRaf = requestAnimationFrame(() => {
          this._waveRaf = 0;
          this._flushWaveBars();
        });
      }
    } else {
      this._flushWaveBars();
    }
  },

  updateTimerUI() {
    const timerEl = document.getElementById("voice-timer-text");
    if (!timerEl) return;
    if (this.callState === "connecting") {
      timerEl.textContent = "连接中";
      return;
    }
    if (this.callState === "reconnecting") {
      timerEl.textContent = "重连中";
      return;
    }
    const sec = Math.floor((Date.now() - this.startedAt) / 1000);
    const m = String(Math.floor(sec / 60)).padStart(2, "0");
    const s = String(sec % 60).padStart(2, "0");
    timerEl.textContent = `${m}:${s}`;
  },

  renderCard() {
    const card = document.getElementById("voice-call-card");
    if (!card) return;
    card.classList.toggle("hidden", !this.isInCall);
    card.classList.toggle("ai-speaking", this.isAgentSpeaking);
    card.classList.toggle("mic-muted", this.isMicMuted);

    const dot = document.getElementById("voice-status-dot");
    if (dot) {
      dot.className = "voice-status-dot " + (
        (this.callState === "connecting" || this.callState === "reconnecting")
          ? "connecting"
          : (this.isAgentSpeaking ? "ai" : "listening")
      );
    }
    const speedBtn = document.getElementById("btn-voice-speed");
    if (speedBtn) {
      speedBtn.textContent = `${this.playbackSpeed}x`;
    }
    const micBtn = document.getElementById("btn-voice-mic");
    if (micBtn) {
      micBtn.classList.toggle("muted-mic", this.isMicMuted);
    }
    const spkBtn = document.getElementById("btn-voice-speaker");
    if (spkBtn) {
      spkBtn.classList.toggle("muted-speaker", this.isSpeakerMuted);
    }
    this.updateTimerUI();
  }
};

