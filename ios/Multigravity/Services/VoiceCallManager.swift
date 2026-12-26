import Foundation
import AVFoundation
import Network
import Observation
import os
import UIKit

private nonisolated final class VoiceAudioEngineBundle: @unchecked Sendable {
    let engine: AVAudioEngine
    let player: AVAudioPlayerNode
    let playbackFormat: AVAudioFormat
    let hwFormatSignature: String
    let ownedSessionCategory: AudioInputSessionCategoryKind
    let ownedSessionMode: AudioInputSessionModeKind
    let didOverridePreferredInput: Bool

    init(
        engine: AVAudioEngine,
        player: AVAudioPlayerNode,
        playbackFormat: AVAudioFormat,
        hwFormatSignature: String,
        ownedSessionCategory: AudioInputSessionCategoryKind,
        ownedSessionMode: AudioInputSessionModeKind,
        didOverridePreferredInput: Bool
    ) {
        self.engine = engine
        self.player = player
        self.playbackFormat = playbackFormat
        self.hwFormatSignature = hwFormatSignature
        self.ownedSessionCategory = ownedSessionCategory
        self.ownedSessionMode = ownedSessionMode
        self.didOverridePreferredInput = didOverridePreferredInput
    }
}

private nonisolated final class VoiceAudioQueueState: @unchecked Sendable {
    /// Accessed exclusively on `VoiceCallManager.audioQueue` so at most one `AVAudioEngine`
    /// is active at a time and `AVAudioSession.setActive(false)` always runs after engine stop.
    var activeBundle: VoiceAudioEngineBundle?
    var ownedSessionCategory: AudioInputSessionCategoryKind?
    var ownedSessionMode: AudioInputSessionModeKind?
    var didOverridePreferredInput: Bool = false

    func stopAndClearActiveBundle() {
        guard let active = activeBundle else { return }
        activeBundle = nil
        active.engine.inputNode.removeTap(onBus: 0)
        active.player.stop()
        active.engine.stop()
    }

    func deactivateOwnedSessionIfMatching() {
        let session = AVAudioSession.sharedInstance()
        let shouldDeactivate = AudioInputSessionPolicy.shouldDeactivateOwnedSession(
            ownedCategory: ownedSessionCategory,
            ownedMode: ownedSessionMode,
            currentCategory: session.category.policyKind,
            currentMode: session.mode.policyKind
        )
        ownedSessionCategory = nil
        ownedSessionMode = nil
        if didOverridePreferredInput {
            didOverridePreferredInput = false
            try? session.setPreferredInput(nil)
        }
        if shouldDeactivate {
            try? session.setActive(false, options: .notifyOthersOnDeactivation)
        }
    }
}

private nonisolated struct VoiceMicTransportState: @unchecked Sendable {
    var isInCall: Bool = false
    var isMicMuted: Bool = false
    var isAgentSpeaking: Bool = false
    var isSocketReady: Bool = false
    var isIntentionallyClosed: Bool = false
    var webSocketTask: GatewayWebSocketTask?
    var lastMicMeterUptime: TimeInterval = 0
}

@Observable
@MainActor
public final class VoiceCallManager {
    public static let shared = VoiceCallManager()

    /// 语音连接失败后，用户点「一键排查」时发送给智能体的预设提示词（按当前客户端语言选择 zh-Hans / zh-Hant / en / ja / tr / vi / ko / pt-BR / ru / es / de / fr / id / th / it / pl / ar / uk / he / ms，三端保持一致）。
    public static var troubleshootPrompt: String {
        troubleshootPrompt(forLanguage: AppUILanguage.current.rawValue)
    }

    public static func troubleshootPrompt(forLanguage languageCode: String) -> String {
        switch AppUILanguage.resolve(from: languageCode) {
        case .zhHant:
            return """
            【任務】排查「本機無法使用語音（Gemini Live）功能」的問題。

            【現象】
            - 即時語音通話無法建立或意外中斷，介面提示無法連線（如「Couldn't connect / Try again」）

            【請按順序排查】
            1. 登入與授權：
               - 檢查目前登入狀態的 OAuth Scope 是否完整；舊登入狀態可能缺少語音所需權限
               - 如需重新授權，先結束 Antigravity，將 jetski-standalone-oauth-token 檔案重新命名或移走，再重新啟動並登入以拉取完整 Scope
            2. 網路、防火牆與代理長連線：
               - 語音依賴對 *.googleapis.com 的雙向串流長連線（HTTP/2 / gRPC bidi stream）
               - 檢查目前網路、VPN、防火牆或代理是否攔截或中斷了 HTTP/2 與 gRPC 長連線
               - 檢查日誌中是否出現 context canceled while waiting for connections 或連線逾時特徵
            3. 系統麥克風：
               - 確認系統麥克風權限已授予桌面用戶端，且預設輸入裝置正常、未被其他程式佔用
            4. 閘道鏈路：
               - 檢查本機閘道語音 WebSocket（/voice/ws）鏈路與日誌（mgy 對話輸出）
               - 若上游 /voice/ws 回傳 HTTP 404，表示目前後端未開啟即時語音中繼（例如 agy CLI 的 remote-control serve 模式）

            【輸出要求】
            - 先給出根因判斷與證據（日誌或指令輸出），再提供修復步驟
            - 能自動修復的直接修復；涉及修改設定、重啟服務或重新登入的，先說明再執行
            - 修復後驗證語音是否恢復
            """
        case .zhHans:
            return """
            【任务】排查「本机无法使用语音（Gemini Live）功能」的问题。

            【现象】
            - 实时语音通话无法建立或意外中断，界面提示无法连接（如 “Couldn't connect / Try again”）

            【请按顺序排查】
            1. 登录与授权：
               - 检查当前登录态的 OAuth Scope 是否完整；旧登录态可能缺少语音所需权限
               - 如需重新授权，先退出 Antigravity，将 jetski-standalone-oauth-token 文件重命名或移走，再重新启动并登录以拉取完整 Scope
            2. 网络、防火墙与代理长连接：
               - 语音依赖对 *.googleapis.com 的双向流式长连接（HTTP/2 / gRPC bidi stream）
               - 检查当前网络、VPN 或防火墙是否拦截了该长连接；如本机使用代理工具（如 Clash / Sing-box 等），确认已开启 TUN 模式或支持 HTTP/2 与 gRPC 转发
               - 检查日志中是否出现 context canceled while waiting for connections 或连接超时特征
            3. 系统麦克风：
               - 确认系统麦克风权限已授予桌面客户端，且默认输入设备正常、未被其他程序占用
            4. 网关链路：
               - 检查本地网关语音 WebSocket（/voice/ws）链路与日志（mgy 会话输出）
               - 若上游 /voice/ws 返回 HTTP 404，说明当前后端未启用实时语音中继（例如 agy CLI 的 remote-control serve 模式）

            【输出要求】
            - 先给出根因判断与证据（日志或命令输出），再给修复步骤
            - 能自动修复的直接修复；涉及改配置、重启服务或重新登录的，先说明再执行
            - 修复后验证语音是否恢复
            """
        case .ja:
            return """
            【タスク】このPCでリアルタイム音声（Gemini Live）に接続できない・途中で切断される原因を調査してください。

            【現象】
            - 音声通話の接続に失敗する、または予期せず切断される（「Couldn't connect / Try again」など）。

            【確認手順（上から順に）】
            1. ログイン状態と OAuth 権限：
               - 現在の OAuth トークンに音声機能に必要なスコープが揃っているか確認してください（古いセッションでは権限が不足している場合があります）。
               - 再認可が必要な場合は、Antigravity を完全に終了し、`jetski-standalone-oauth-token` をリネームまたは移動してから再起動・再ログインして全権限を取得してください。
            2. ネットワーク・ファイアウォール・VPN（HTTP/2・gRPC 接続）：
               - 音声機能は `*.googleapis.com` への双方向ストリーミング通信（HTTP/2 / gRPC）を使用します。
               - ネットワーク環境、VPN、ファイアウォール、またはプロキシが HTTP/2・gRPC の常時接続を遮断・切断していないか確認してください。
               - ログに `context canceled while waiting for connections` などのタイムアウト・切断エラーが出ていないか確認してください。
            3. PC のマイク設定：
               - OS のマイクアクセス権限がデスクトップアプリに許可されていること、および既定の入力デバイスが正常で他アプリに占有されていないことを確認してください。
            4. ゲートウェイ接続：
               - ローカルゲートウェイの `/voice/ws` WebSocket 経路および `mgy` ログを確認してください。
               - 上流の `/voice/ws` が HTTP 404 を返す場合、現在のバックエンド（`agy remote-control serve` など）でリアルタイム音声リレーが無効になっています。

            【出力要件】
            - まず原因の特定結果と根拠（ログやコマンド出力）を示し、その後に修復手順を提示してください。
            - 安全に自動修復できる項目はそのまま対応し、設定変更・サービス再起動・再ログインが必要な場合は事前に説明してから実行してください。
            - 修復後、音声機能が正常に復旧したか確認してください。
            """
        case .tr:
            return """
            [Görev] Bu bilgisayarda gerçek zamanlı sesli görüşmenin (Gemini Live) neden bağlanamadığını veya beklenmedik şekilde kesildiğini tespit et.

            [Belirtiler]
            - Sesli görüşme bağlanamıyor veya aniden kopuyor (ör. "Couldn't connect / Try again").

            [Sırayla Kontrol Adımları]
            1. Oturum ve OAuth Yetkileri:
               - Mevcut OAuth token'ının gerekli ses kapsamlarını (scope) içerip içermediğini kontrol et; eski oturumlarda ses izinleri eksik olabilir.
               - Yeniden yetkilendirme gerekiyorsa Antigravity'yi tamamen kapat, `jetski-standalone-oauth-token` dosyasını yeniden adlandır veya taşı, ardından uygulamayı yeniden başlatıp giriş yaparak tüm yetkileri al.
            2. Ağ, Güvenlik Duvarı, VPN ve gRPC Akışı:
               - Gerçek zamanlı ses, `*.googleapis.com` adresine çift yönlü kalıcı HTTP/2 / gRPC akışı gerektirir.
               - Ağın, VPN'in, güvenlik duvarının veya proxy aracının HTTP/2 / gRPC bağlantılarını engelleyip engellemediğini kontrol et.
               - Günlüklerde `context canceled while waiting for connections` veya bağlantı zaman aşımı hataları olup olmadığına bak.
            3. Sistem Mikrofonu:
               - Masaüstü uygulamasına mikrofon izni verildiğini ve varsayılan giriş aygıtının çalışır durumda olup başka bir uygulama tarafından kilitlenmediğini doğrula.
            4. Yerel Gateway Bağlantısı:
               - Yerel Gateway `/voice/ws` WebSocket aktarımı ve `mgy` günlüklerindeki üst akış hatalarını incele.
               - Üst akış `/voice/ws` HTTP 404 dönüyorsa bu arka uçta gerçek zamanlı ses aktarımı devre dışıdır (ör. `agy remote-control serve` modu).

            [Çıktı Gereksinimleri]
            - Önce somut kanıtlarla (günlük veya komut çıktısı) kök nedeni belirt, ardından çözüm adımlarını paylaş.
            - Güvenle otomatik düzeltilebilecek sorunları doğrudan çöz; yapılandırma değişikliği, servis yeniden başlatma veya yeniden giriş gerekiyorsa önce açıkla.
            - Düzeltmeden sonra ses bağlantısının çalıştığını doğrula.
            """
        case .vi:
            return """
            [Nhiệm vụ] Chẩn đoán nguyên nhân tính năng thoại thời gian thực (Gemini Live) trên máy tính này không thể kết nối hoặc bị ngắt đột ngột.

            [Hiện tượng]
            - Cuộc gọi thoại không thể kết nối hoặc bị ngắt giữa chừng (ví dụ: "Couldn't connect / Try again").

            [Các bước kiểm tra theo thứ tự]
            1. Đăng nhập và quyền OAuth:
               - Kiểm tra token OAuth hiện tại có đủ phạm vi (scope) cho tính năng thoại không; phiên đăng nhập cũ có thể thiếu quyền thoại.
               - Nếu cần cấp quyền lại, hãy thoát hoàn toàn Antigravity, đổi tên hoặc di chuyển tệp `jetski-standalone-oauth-token`, rồi mở lại và đăng nhập để làm mới đầy đủ quyền.
            2. Mạng, tường lửa, VPN và luồng gRPC:
               - Thoại thời gian thực yêu cầu kết nối HTTP/2 / gRPC hai chiều liên tục tới `*.googleapis.com`.
               - Kiểm tra xem mạng, VPN, tường lửa doanh nghiệp hay proxy có đang chặn hoặc ngắt kết nối HTTP/2 / gRPC hay không.
               - Kiểm tra nhật ký xem có lỗi hết thời gian hoặc gián đoạn luồng như `context canceled while waiting for connections` không.
            3. Micro hệ thống:
               - Xác nhận ứng dụng máy tính đã được cấp quyền micro và thiết bị đầu vào mặc định đang hoạt động bình thường, không bị ứng dụng khác chiếm độc quyền.
            4. Kết nối Gateway cục bộ:
               - Kiểm tra chuyển tiếp WebSocket `/voice/ws` của gateway cục bộ và nhật ký `mgy` để tìm lỗi phía thượng nguồn.
               - Nếu `/voice/ws` phía thượng nguồn trả về HTTP 404, backend hiện tại chưa bật chuyển tiếp thoại thời gian thực (ví dụ chế độ `agy remote-control serve`).

            [Yêu cầu đầu ra]
            - Nêu nguyên nhân gốc kèm bằng chứng cụ thể (nhật ký hoặc đầu ra lệnh) trước, sau đó mới đưa các bước khắc phục.
            - Tự động áp dụng các bản sửa an toàn; giải thích trước khi sửa cấu hình, khởi động lại dịch vụ hoặc yêu cầu đăng nhập lại.
            - Xác minh kết nối thoại đã khôi phục sau khi sửa.
            """
        case .ko:
            return """
            [작업] 이 컴퓨터에서 실시간 음성(Gemini Live) 연결이 되지 않거나 예기치 않게 끊기는 원인을 진단하세요.

            [증상]
            - 음성 통화 연결에 실패하거나 중간에 끊깁니다(예: "Couldn't connect / Try again").

            [순서별 점검 항목]
            1. 로그인 및 OAuth 권한:
               - 현재 OAuth 토큰에 음성 기능에 필요한 권한 범위(scope)가 포함되어 있는지 확인하세요. 이전 세션에는 음성 권한이 빠져 있을 수 있습니다.
               - 재인증이 필요하면 Antigravity를 완전히 종료하고 `jetski-standalone-oauth-token` 파일의 이름을 바꾸거나 이동한 뒤, 다시 실행해 로그인하여 권한을 갱신하세요.
            2. 네트워크, 방화벽, VPN 및 gRPC 스트리밍:
               - 실시간 음성은 `*.googleapis.com`으로의 지속적인 양방향 HTTP/2 / gRPC 스트리밍이 필요합니다.
               - 네트워크, VPN, 사내 방화벽 또는 프록시가 HTTP/2 / gRPC 연결을 차단하거나 끊고 있는지 확인하세요.
               - 로그에서 `context canceled while waiting for connections` 같은 타임아웃이나 스트림 오류를 확인하세요.
            3. 시스템 마이크:
               - 데스크톱 앱에 마이크 권한이 허용되어 있는지, 기본 입력 장치가 정상 작동 중이며 다른 앱이 독점하고 있지 않은지 확인하세요.
            4. 로컬 게이트웨이 연결:
               - 로컬 게이트웨이의 `/voice/ws` WebSocket 릴레이와 `mgy` 로그에서 업스트림 오류를 확인하세요.
               - 업스트림 `/voice/ws`가 HTTP 404를 반환하면 현재 백엔드에서 실시간 음성 릴레이가 비활성화되어 있습니다(예: `agy remote-control serve` 모드).

            [출력 요구 사항]
            - 먼저 구체적인 근거(로그 또는 명령 출력)와 함께 근본 원인을 보고하고, 이어서 해결 단계를 제시하세요.
            - 안전하게 자동 수정할 수 있는 항목은 바로 적용하되, 설정 변경·서비스 재시작·재로그인이 필요하면 먼저 설명한 뒤 진행하세요.
            - 조치 후 음성 연결이 정상 복구되었는지 확인하세요.
            """
        case .ptBR:
            return """
            [Tarefa] Diagnosticar por que a voz em tempo real (Gemini Live) não consegue conectar ou é interrompida inesperadamente neste computador.

            [Sintomas]
            - As chamadas de voz falham ao conectar ou caem de repente (ex.: "Couldn't connect / Try again").

            [Etapas de verificação (em ordem)]
            1. Login e escopos OAuth:
               - Verifique se o token OAuth atual inclui todos os escopos necessários para voz; sessões antigas podem não ter permissões de voz.
               - Se for preciso reautorizar, feche completamente o Antigravity, renomeie ou mova o arquivo `jetski-standalone-oauth-token`, depois reabra e faça login novamente para atualizar os escopos.
            2. Rede, firewall, VPN e streaming gRPC:
               - A voz em tempo real exige streaming bidirecional persistente via HTTP/2 / gRPC para `*.googleapis.com`.
               - Verifique se a rede, VPN, firewall corporativo ou proxy está bloqueando ou derrubando conexões HTTP/2 / gRPC.
               - Procure nos logs erros de tempo limite ou interrupção de stream como `context canceled while waiting for connections`.
            3. Microfone do sistema:
               - Confirme que a permissão de microfone foi concedida ao aplicativo desktop e que o dispositivo de entrada padrão está ativo e não bloqueado por outro app.
            4. Link do Gateway local:
               - Verifique o relay WebSocket `/voice/ws` do gateway local e os logs do `mgy` em busca de erros de upstream.
               - Se o `/voice/ws` upstream retornar HTTP 404, o relay de voz em tempo real está desativado neste backend (ex.: modo `agy remote-control serve`).

            [Requisitos de saída]
            - Informe primeiro a causa raiz com evidências concretas (logs ou saída de comandos) e depois os passos de correção.
            - Aplique correções seguras automaticamente; explique antes de alterar configurações, reiniciar serviços ou exigir novo login.
            - Verifique se a conectividade de voz foi restaurada após a correção.
            """
        case .ru:
            return """
            [Задача] Определить, почему голосовой режим в реальном времени (Gemini Live) не подключается или неожиданно обрывается на этом компьютере.

            [Симптомы]
            - Голосовой вызов не устанавливается или внезапно прерывается (например, «Couldn't connect / Try again»).

            [Порядок проверки]
            1. Вход и права OAuth:
               - Проверьте, содержит ли текущий токен OAuth необходимые области доступа (scope) для голоса; старые сессии могут не иметь прав на голос.
               - При необходимости переавторизации полностью закройте Antigravity, переименуйте или переместите файл `jetski-standalone-oauth-token`, затем снова запустите и войдите для обновления прав.
            2. Сеть, брандмауэр, VPN и потоковый gRPC:
               - Для голоса требуется постоянное двунаправленное соединение HTTP/2 / gRPC к `*.googleapis.com`.
               - Проверьте, не блокируют ли сеть, VPN, корпоративный брандмауэр или прокси соединения HTTP/2 / gRPC.
               - Проверьте журналы на наличие таймаутов или обрывов потока, например `context canceled while waiting for connections`.
            3. Системный микрофон:
               - Убедитесь, что настольному приложению выдан доступ к микрофону, а устройство ввода по умолчанию работает и не занято другим приложением.
            4. Локальный шлюз:
               - Проверьте ретрансляцию WebSocket `/voice/ws` локального шлюза и журналы `mgy` на наличие ошибок апстрима.
               - Если `/voice/ws` возвращает HTTP 404, ретрансляция голоса отключена на текущем бэкенде (например, в режиме `agy remote-control serve`).

            [Требования к ответу]
            - Сначала укажите первопричину с конкретными доказательствами (журналы или вывод команд), затем шаги по исправлению.
            - Безопасные исправления применяйте сразу; перед изменением конфигурации, перезапуском служб или повторным входом сначала объясните действия.
            - После исправления проверьте, восстановилась ли голосовая связь.
            """
        case .es:
            return """
            [Tarea] Diagnosticar por qué la voz en tiempo real (Gemini Live) no logra conectarse o se corta de forma inesperada en esta computadora.

            [Síntomas]
            - Las llamadas de voz fallan al conectar o se desconectan de repente (p. ej., "Couldn't connect / Try again").

            [Pasos de verificación (en orden)]
            1. Inicio de sesión y permisos OAuth:
               - Verifica si el token OAuth actual incluye todos los permisos (scopes) necesarios para voz; sesiones antiguas pueden carecer de permisos de voz.
               - Si hace falta reautorizar, cierra por completo Antigravity, renombra o mueve el archivo `jetski-standalone-oauth-token`, luego vuelve a abrirlo e inicia sesión para renovar los permisos.
            2. Red, firewall, VPN y streaming gRPC:
               - La voz en tiempo real requiere streaming bidireccional persistente HTTP/2 / gRPC hacia `*.googleapis.com`.
               - Comprueba si la red, VPN, firewall corporativo o proxy está bloqueando o cortando conexiones HTTP/2 / gRPC.
               - Busca en los registros errores de tiempo de espera o interrupción de flujo como `context canceled while waiting for connections`.
            3. Micrófono del sistema:
               - Confirma que la aplicación de escritorio tenga permiso de micrófono y que el dispositivo de entrada predeterminado funcione sin estar bloqueado por otra app.
            4. Enlace del gateway local:
               - Revisa el relé WebSocket `/voice/ws` del gateway local y los registros de `mgy` en busca de errores de upstream.
               - Si `/voice/ws` devuelve HTTP 404, el relé de voz en tiempo real está desactivado en este backend (p. ej., modo `agy remote-control serve`).

            [Requisitos de salida]
            - Indica primero la causa raíz con evidencia concreta (registros o salida de comandos) y luego los pasos de solución.
            - Aplica automáticamente las correcciones seguras; explica antes de cambiar configuraciones, reiniciar servicios o pedir un nuevo inicio de sesión.
            - Verifica que la conectividad de voz se haya restablecido tras la corrección.
            """
        case .de:
            return """
            [Aufgabe] Ursache ermitteln, warum Echtzeit-Sprache (Gemini Live) auf diesem Computer keine Verbindung herstellt oder unerwartet abbricht.

            [Symptome]
            - Sprachanrufe können nicht verbunden werden oder brechen plötzlich ab (z. B. „Couldn't connect / Try again“).

            [Prüfschritte (in dieser Reihenfolge)]
            1. Anmeldung & OAuth-Berechtigungen:
               - Prüfen, ob das aktuelle OAuth-Token alle erforderlichen Sprach-Scopes enthält; ältere Sitzungen haben ggf. fehlende Sprachrechte.
               - Bei Bedarf Antigravity vollständig beenden, `jetski-standalone-oauth-token` umbenennen oder verschieben, dann neu starten und anmelden.
            2. Netzwerk, Firewall, VPN & gRPC-Streaming:
               - Echtzeit-Sprache erfordert dauerhaftes bidirektionales HTTP/2- / gRPC-Streaming zu `*.googleapis.com`.
               - Prüfen, ob Netzwerk, VPN, Firewall oder Proxy HTTP/2- / gRPC-Verbindungen blockiert oder trennt.
               - In den Logs nach Timeouts oder Verbindungsabbrüchen wie `context canceled while waiting for connections` suchen.
            3. Systemmikrofon:
               - Prüfen, ob die Desktop-App Mikrofonzugriff hat und das Standard-Eingabegerät aktiv und nicht durch eine andere App belegt ist.
            4. Lokales Gateway:
               - Den lokalen WebSocket-Relay `/voice/ws` sowie die `mgy`-Logs auf Upstream-Fehler prüfen.
               - Falls Upstream `/voice/ws` HTTP 404 meldet, ist das Echtzeit-Sprach-Relay in diesem Backend deaktiviert (z. B. im Modus `agy remote-control serve`).

            [Ausgabeanforderungen]
            - Zuerst die Ursache mit konkreten Belegen (Logs oder Befehlsausgabe) nennen, danach die Behebungsschritte.
            - Sichere Korrekturen direkt anwenden; vor Konfigurationsänderungen, Neustarts oder erneuter Anmeldung zuerst informieren.
            - Nach der Behebung prüfen, ob die Sprachverbindung wieder funktioniert.
            """
        case .fr:
            return """
            [Tâche] Diagnostiquer pourquoi la voix en temps réel (Gemini Live) ne parvient pas à se connecter ou se coupe de manière inattendue sur cet ordinateur.

            [Symptômes]
            - Les appels vocaux ne se connectent pas ou s'interrompent brusquement (ex. : « Couldn't connect / Try again »).

            [Étapes de vérification (dans l'ordre)]
            1. Connexion et autorisations OAuth :
               - Vérifiez si le jeton OAuth actuel inclut tous les scopes vocaux requis ; d'anciennes sessions peuvent ne pas disposer des droits vocaux.
               - Si une réautorisation est nécessaire, quittez complètement Antigravity, renommez ou déplacez le fichier `jetski-standalone-oauth-token`, puis relancez et reconnectez-vous pour actualiser les autorisations.
            2. Réseau, pare-feu, VPN et streaming gRPC :
               - La voix en temps réel nécessite un flux bidirectionnel HTTP/2 / gRPC persistant vers `*.googleapis.com`.
               - Vérifiez si le réseau, le VPN, le pare-feu d'entreprise ou le proxy bloque ou interrompt les connexions HTTP/2 / gRPC.
               - Recherchez dans les journaux des délais dépassés ou coupures de flux comme `context canceled while waiting for connections`.
            3. Microphone système :
               - Vérifiez que l'application de bureau dispose de l'accès au microphone et que le périphérique d'entrée par défaut fonctionne sans être monopolisé par une autre application.
            4. Passerelle locale :
               - Vérifiez le relais WebSocket `/voice/ws` de la passerelle locale et les journaux `mgy` pour détecter d'éventuelles erreurs en amont.
               - Si `/voice/ws` renvoie HTTP 404, le relais vocal en temps réel est désactivé sur ce backend (ex. : mode `agy remote-control serve`).

            [Exigences de réponse]
            - Indiquez d'abord la cause racine avec des preuves concrètes (journaux ou sorties de commande), puis les étapes de résolution.
            - Appliquez directement les correctifs sûrs ; prévenez avant de modifier la configuration, de redémarrer un service ou de demander une reconnexion.
            - Vérifiez que la connexion vocale est rétablie après correction.
            """
        case .id:
            return """
            [Tugas] Diagnosis mengapa suara real-time (Gemini Live) gagal terhubung atau terputus tiba-tiba di komputer ini.

            [Gejala]
            - Panggilan suara gagal terhubung atau terputus mendadak (mis. "Couldn't connect / Try again").

            [Langkah pemeriksaan (berurutan)]
            1. Login & izin OAuth:
               - Periksa apakah token OAuth saat ini mencakup semua scope suara yang diperlukan; sesi lama mungkin belum memiliki izin suara.
               - Jika perlu otorisasi ulang, tutup Antigravity sepenuhnya, ganti nama atau pindahkan file `jetski-standalone-oauth-token`, lalu buka kembali dan login ulang untuk memperbarui izin.
            2. Jaringan, firewall, VPN & streaming gRPC:
               - Suara real-time memerlukan koneksi streaming dua arah HTTP/2 / gRPC yang stabil ke `*.googleapis.com`.
               - Periksa apakah jaringan, VPN, firewall kantor, atau proxy memblokir atau memutus koneksi HTTP/2 / gRPC.
               - Periksa log untuk error timeout atau putus aliran seperti `context canceled while waiting for connections`.
            3. Mikrofon sistem:
               - Pastikan aplikasi desktop memiliki izin mikrofon dan perangkat input default aktif serta tidak dikunci oleh aplikasi lain.
            4. Jalur gateway lokal:
               - Periksa relay WebSocket `/voice/ws` pada gateway lokal serta log `mgy` untuk error upstream.
               - Jika `/voice/ws` mengembalikan HTTP 404, relay suara real-time dinonaktifkan pada backend ini (mis. mode `agy remote-control serve`).

            [Format hasil]
            - Laporkan akar masalah beserta bukti nyata (log atau output perintah) terlebih dahulu, lalu langkah perbaikannya.
            - Terapkan perbaikan aman secara otomatis; jelaskan dulu sebelum mengubah konfigurasi, me-restart layanan, atau meminta login ulang.
            - Pastikan konektivitas suara kembali normal setelah diperbaiki.
            """
        case .th:
            return """
            [งาน] วินิจฉัยสาเหตุที่เสียงแบบเรียลไทม์ (Gemini Live) เชื่อมต่อไม่ได้หรือหลุดกะทันหันบนคอมพิวเตอร์เครื่องนี้

            [อาการ]
            - การโทรด้วยเสียงเชื่อมต่อไม่สำเร็จหรือตัดการเชื่อมต่อทันที (เช่น "Couldn't connect / Try again")

            [ขั้นตอนตรวจสอบตามลำดับ]
            1. การเข้าสู่ระบบและสิทธิ์ OAuth:
               - ตรวจสอบว่าโทเค็น OAuth ปัจจุบันมีสิทธิ์ (scope) สำหรับเสียงครบหรือไม่ เซสชันเก่าอาจขาดสิทธิ์ด้านเสียง
               - หากต้องยืนยันสิทธิ์ใหม่ ให้ปิด Antigravity ให้สนิท เปลี่ยนชื่อหรือย้ายไฟล์ `jetski-standalone-oauth-token` จากนั้นเปิดใหม่และเข้าสู่ระบบอีกครั้งเพื่อรีเฟรชสิทธิ์
            2. เครือข่าย ไฟร์วอลล์ VPN และสตรีมมิง gRPC:
               - เสียงเรียลไทม์ต้องใช้การเชื่อมต่อ HTTP/2 / gRPC แบบสองทางต่อเนื่องไปยัง `*.googleapis.com`
               - ตรวจสอบว่าเครือข่าย VPN ไฟร์วอลล์ หรือพร็อกซีมีการบล็อกหรือตัดการเชื่อมต่อ HTTP/2 / gRPC หรือไม่
               - ตรวจล็อกหาข้อผิดพลาดหมดเวลาหรือสตรีมหลุด เช่น `context canceled while waiting for connections`
            3. ไมโครโฟนของระบบ:
               - ตรวจสอบว่าแอปเดสก์ท็อปได้รับสิทธิ์ไมโครโฟนแล้ว และอุปกรณ์อินพุตเริ่มต้นทำงานปกติไม่ถูกแอปอื่นยึดใช้งานอยู่
            4. ลิงก์เกตเวย์ในเครื่อง:
               - ตรวจสอบ WebSocket relay `/voice/ws` ของเกตเวย์และล็อกของ `mgy` เพื่อหาข้อผิดพลาดจากต้นทาง
               - หาก `/voice/ws` ตอบกลับ HTTP 404 แสดงว่าแบ็กเอนด์นี้ปิดรีเลย์เสียงเรียลไทม์ไว้ (เช่น โหมด `agy remote-control serve`)

            [รูปแบบคำตอบ]
            - สรุปสาเหตุหลักพร้อมหลักฐานชัดเจน (ล็อกหรือผลลัพธ์คำสั่ง) ก่อน แล้วจึงระบุขั้นตอนแก้ไข
            - ดำเนินการแก้ไขที่ปลอดภัยได้ทันที แต่ให้อธิบายก่อนหากต้องเปลี่ยนการตั้งค่า รีสตาร์ตบริการ หรือเข้าสู่ระบบใหม่
            - ทดสอบยืนยันว่าการเชื่อมต่อเสียงกลับมาใช้งานได้หลังแก้ไข
            """
        case .it:
            return """
            [Attività] Diagnostica perché la voce in tempo reale (Gemini Live) non riesce a connettersi o si interrompe improvvisamente su questo computer.

            [Sintomi]
            - Le chiamate vocali non si connettono o si disconnettono subito (es. "Couldn't connect / Try again").

            [Passaggi di verifica (in ordine)]
            1. Accesso e permessi OAuth:
               - Verifica se il token OAuth corrente include tutti gli scope vocali richiesti; le sessioni precedenti potrebbero non avere i permessi vocali.
               - Se è necessaria una nuova autorizzazione, chiudi completamente Antigravity, rinomina o sposta il file `jetski-standalone-oauth-token`, quindi riapri ed effettua di nuovo l'accesso per aggiornare i permessi.
            2. Rete, firewall, VPN e streaming gRPC:
               - La voce in tempo reale richiede un flusso bidirezionale HTTP/2 / gRPC persistente verso `*.googleapis.com`.
               - Verifica se la rete, la VPN, il firewall aziendale o il proxy stanno bloccando o interrompendo le connessioni HTTP/2 / gRPC.
               - Controlla i log per errori di timeout o caduta dello stream come `context canceled while waiting for connections`.
            3. Microfono di sistema:
               - Verifica che l'app desktop abbia il permesso per il microfono e che il dispositivo di ingresso predefinito funzioni senza essere occupato in esclusiva da un'altra app.
            4. Collegamento Gateway locale:
               - Controlla il Relay WebSocket `/voice/ws` del Gateway locale e i log di `mgy` per eventuali errori upstream.
               - Se `/voice/ws` restituisce HTTP 404, il Relay vocale in tempo reale è disattivato su questo backend (es. modalità `agy remote-control serve`).

            [Formato risposta]
            - Riporta prima la causa principale con prove concrete (log o output dei comandi), poi i passaggi di risoluzione.
            - Applica subito le correzioni sicure; avvisa prima di modificare configurazioni, riavviare servizi o richiedere un nuovo accesso.
            - Verifica che la connessione vocale funzioni correttamente dopo la correzione.
            """
        case .pl:
            return """
            [Zadanie] Zdiagnozuj, dlaczego głos w czasie rzeczywistym (Gemini Live) nie może się połączyć lub nieoczekiwanie przerywa połączenie na tym komputerze.

            [Objawy]
            - Połączenia głosowe nie mogą się połączyć lub natychmiast się rozłączają (np. „Couldn't connect / Try again”).

            [Kroki sprawdzania (po kolei)]
            1. Logowanie i uprawnienia OAuth:
               - Sprawdź, czy bieżący token OAuth zawiera wszystkie wymagane zakresy (scope) dla głosu; starsze sesje mogą nie mieć uprawnień głosowych.
               - Jeśli wymagana jest ponowna autoryzacja, zamknij całkowicie Antigravity, zmień nazwę lub przenieś plik `jetski-standalone-oauth-token`, a następnie uruchom ponownie i zaloguj się jeszcze raz, aby odświeżyć uprawnienia.
            2. Sieć, zapora, VPN i strumieniowanie gRPC:
               - Głos w czasie rzeczywistym wymaga trwałego dwukierunkowego połączenia HTTP/2 / gRPC z `*.googleapis.com`.
               - Sprawdź, czy sieć, VPN, zapora firmowa lub proxy nie blokują ani nie przerywają połączeń HTTP/2 / gRPC.
               - Przejrzyj logi pod kątem timeoutów lub zerwań strumienia, takich jak `context canceled while waiting for connections`.
            3. Mikrofon systemowy:
               - Sprawdź, czy aplikacja desktopowa ma dostęp do mikrofonu oraz czy domyślne urządzenie wejściowe działa i nie jest zablokowane przez inną aplikację.
            4. Połączenie z lokalnym Gatewayem:
               - Sprawdź WebSocket Relay `/voice/ws` lokalnego Gatewaya oraz logi `mgy` pod kątem błędów upstream.
               - Jeśli `/voice/ws` zwraca HTTP 404, oznacza to, że głosowy Relay w czasie rzeczywistym jest wyłączony w tym backendzie (np. tryb `agy remote-control serve`).

            [Wymagany format odpowiedzi]
            - Najpierw podaj główną przyczynę wraz z konkretnymi dowodami (logi lub wyniki poleceń), a następnie kroki naprawy.
            - Bezpieczne poprawki zastosuj od razu; wcześniej uprzedź, jeśli wymagana jest zmiana konfiguracji, restart usługi lub ponowne logowanie.
            - Po naprawie potwierdź, że połączenie głosowe działa prawidłowo.
            """
        case .ar:
            return """
            [المهمة] شخّص سبب تعذّر اتصال الصوت الفوري (Gemini Live) أو انقطاعه المفاجئ على هذا الكمبيوتر.

            [الأعراض]
            - تفشل المكالمة الصوتية في الاتصال أو تنقطع فجأة (مثل "Couldn't connect / Try again").

            [خطوات الفحص (بالترتيب)]
            1. تسجيل الدخول وصلاحيات OAuth:
               - تحقّق مما إذا كان رمز OAuth الحالي يتضمن جميع النطاقات (scopes) المطلوبة للصوت؛ فقد تفتقر الجلسات القديمة إلى أذونات الصوت.
               - إذا لزم تجديد التفويض، أغلق Antigravity بالكامل، وأعد تسمية ملف `jetski-standalone-oauth-token` أو انقله، ثم أعد التشغيل وسجّل الدخول مجددًا لتحديث النطاقات.
            2. الشبكة وجدار الحماية وVPN وبث gRPC:
               - يتطلب الصوت الفوري اتصال بث ثنائي الاتجاه مستمرًا عبر HTTP/2 / gRPC إلى `*.googleapis.com`.
               - تحقّق مما إذا كانت الشبكة أو VPN أو جدار الحماية أو الوكيل يقطع أو يعيق اتصالات HTTP/2 / gRPC.
               - افحص السجلات بحثًا عن أخطاء انتهاء المهلة أو انقطاع البث مثل `context canceled while waiting for connections`.
            3. ميكروفون النظام:
               - تأكّد من منح تطبيق سطح المكتب إذن الميكروفون، وأن جهاز الإدخال الافتراضي يعمل وغير محجوز حصريًا لتطبيق آخر.
            4. ارتباط البوابة المحلية:
               - افحص مرحل WebSocket `/voice/ws` للبوابة المحلية وسجلات `mgy` بحثًا عن أخطاء المنبع.
               - إذا أعاد `/voice/ws` الخطأ HTTP 404، فهذا يعني أن Relay الصوت الفوري معطّل في هذه الخلفية (مثل وضع `agy remote-control serve`).

            [متطلبات المخرجات]
            - اذكر السبب الجذري أولًا مع أدلة ملموسة (السجلات أو مخرجات الأوامر)، ثم خطوات الإصلاح.
            - طبّق الإصلاحات الآمنة تلقائيًا؛ واشرح قبل تعديل الإعدادات أو إعادة تشغيل الخدمات أو طلب إعادة تسجيل الدخول.
            - تحقّق من استعادة الاتصال الصوتي بعد الإصلاح.
            """
        case .uk:
            return """
            [Завдання] З’ясуй, чому голосовий зв’язок у реальному часі (Gemini Live) не підключається або раптово переривається на цьому комп’ютері.

            [Симптоми]
            - Голосовий дзвінок не підключається або раптово переривається (наприклад, «Couldn't connect / Try again»).

            [Порядок перевірки]
            1. Авторизація та права OAuth:
               - Перевір, чи містить поточний OAuth-токен усі потрібні scopes для голосу; давніші сесії можуть не мати голосових дозволів.
               - Якщо потрібна повторна авторизація, повністю закрий Antigravity, перейменуй або перемісти файл `jetski-standalone-oauth-token`, перезапусти застосунок і увійди знову.
            2. Мережа, брандмауер, VPN і потоковий gRPC:
               - Голосовий зв’язок у реальному часі потребує постійного двоспрямованого потоку HTTP/2 / gRPC до `*.googleapis.com`.
               - Перевір, чи не блокують і не обривають з’єднання HTTP/2 / gRPC мережа, VPN, брандмауер або проксі.
               - Перевір логи на наявність таймаутів або обривів потоку, наприклад `context canceled while waiting for connections`.
            3. Системний мікрофон:
               - Переконайся, що настільний застосунок має дозвіл на мікрофон, а типовий пристрій введення працює і не зайнятий монопольно іншою програмою.
            4. Локальний шлюз:
               - Перевір WebSocket-маршрут `/voice/ws` локального шлюзу та логи `mgy` на наявність помилок upstream.
               - Якщо `/voice/ws` повертає HTTP 404, ретрансляція голосу в реальному часі вимкнена на цьому бекенді (наприклад, режим `agy remote-control serve`).

            [Формат відповіді]
            - Спочатку назви першопричину з конкретними доказами (логи або вивід команд), а потім кроки виправлення.
            - Безпечні виправлення застосуй одразу; попередь заздалегідь перед зміною конфігурації, перезапуском сервісів чи повторним входом.
            - Після виправлення підтвердь, що голосове з’єднання відновлено.
            """
        case .he:
            return """
            [משימה] אבחן מדוע שיחת הקול בזמן אמת (Gemini Live) אינה מתחברת או מתנתקת במפתיע במחשב זה.

            [תסמינים]
            - שיחת הקול נכשלת בהתחברות או נקטעת בפתאומיות (למשל "Couldn't connect / Try again").

            [שלבי בדיקה (לפי סדר)]
            1. התחברות והרשאות OAuth:
               - בדוק אם אסימון ה-OAuth הנוכחי כולל את כל ההרשאות (scopes) הנדרשות לקול; ייתכן שסשנים ישנים חסרים הרשאות קול.
               - אם נדרש אישור מחדש, סגור את Antigravity לחלוטין, שנה שם או העבר את הקובץ `jetski-standalone-oauth-token`, הפעל מחדש והתחבר שוב לעדכון ההרשאות.
            2. רשת, חומת אש, VPN וזרם gRPC:
               - קול בזמן אמת דורש חיבור זרימה דו-כיווני מתמשך ב-HTTP/2 / gRPC אל `*.googleapis.com`.
               - בדוק אם הרשת, VPN, חומת אש או פרוקסי קוטעים או חוסמים חיבורי HTTP/2 / gRPC.
               - בדוק בלוגים שגיאות תפוגת זמן או ניתוק זרם כגון `context canceled while waiting for connections`.
            3. מיקרופון מערכת:
               - ודא שלאפליקציית המחשב יש הרשאת מיקרופון, ושהתקן הקלט ברירת המחדל פועל ואינו נעול בלעדית על ידי תוכנה אחרת.
            4. קישור ל-Gateway מקומי:
               - בדוק את נתיב ה-WebSocket `/voice/ws` של ה-Gateway המקומי ואת לוגי `mgy` לאיתור שגיאות upstream.
               - אם `/voice/ws` מחזיר HTTP 404, ממסר הקול בזמן אמת מושבת בשרת זה (למשל במצב `agy remote-control serve`).

            [דרישות פלט]
            - ציין תחילה את סיבת השורש עם ראיות קונקרטיות (לוגים או פלט פקודות), ואז את שלבי התיקון.
            - יישם תיקונים בטוחים אוטומטית; עדכן מראש לפני שינוי הגדרות, הפעלת שירותים מחדש או התחברות מחדש.
            - ודא שהחיבור הקולי חזר לפעול לאחר התיקון.
            """
        case .ms:
            return """
            [Tugas] Diagnosis punca suara masa nyata (Gemini Live) gagal disambungkan atau terputus secara tiba-tiba pada komputer ini.

            [Simptom]
            - Panggilan suara gagal bersambung atau terputus secara mengejut (contohnya "Couldn't connect / Try again").

            [Langkah Pemeriksaan (Mengikut Urutan)]
            1. Log Masuk & Skop OAuth:
               - Semak sama ada token OAuth semasa merangkumi semua skop suara yang diperlukan; sesi terdahulu mungkin kekurangan kebenaran suara.
               - Jika pengesahan semula diperlukan, tutup Antigravity sepenuhnya, namakan semula atau alihkan fail `jetski-standalone-oauth-token`, kemudian buka semula dan log masuk lagi untuk menyegarkan skop.
            2. Rangkaian, Tembok Api, VPN & Penstriman gRPC:
               - Suara masa nyata memerlukan sambungan penstriman dwiarah berterusan HTTP/2 / gRPC ke `*.googleapis.com`.
               - Semak sama ada rangkaian, VPN, tembok api atau proksi menyekat atau memutuskan sambungan HTTP/2 / gRPC.
               - Periksa log untuk ralat tamat masa atau gangguan strim seperti `context canceled while waiting for connections`.
            3. Mikrofon Sistem:
               - Sahkan aplikasi desktop mempunyai kebenaran mikrofon dan peranti input lalai berfungsi serta tidak dikunci secara eksklusif oleh aplikasi lain.
            4. Pautan Gateway Tempatan:
               - Semak geganti WebSocket `/voice/ws` bagi gateway tempatan serta log `mgy` untuk ralat huluan.
               - Jika `/voice/ws` memulangkan HTTP 404, geganti suara masa nyata dinyahdayakan pada bahagian belakang ini (contohnya mod `agy remote-control serve`).

            [Keperluan Output]
            - Nyatakan punca utama terlebih dahulu dengan bukti konkrit (log atau output arahan), diikuti langkah pembaikan.
            - Laksanakan pembaikan selamat secara automatik; maklumkan dahulu sebelum menukar tetapan, memulakan semula perkhidmatan atau meminta log masuk semula.
            - Sahkan sambungan suara telah pulih selepas pembaikan.
            """
        case .en:
            return """
            [Task] Diagnose why real-time voice (Gemini Live) cannot connect or was unexpectedly interrupted on this computer.

            [Symptoms]
            - Voice calls fail to connect or drop unexpectedly (e.g. "Couldn't connect / Try again").

            [Troubleshooting Steps (in order)]
            1. Sign-in & OAuth Scope:
               - Check whether the current OAuth token includes all required voice scopes; older sessions may be missing voice permissions.
               - If re-authorization is needed, quit Antigravity completely, rename or move the `jetski-standalone-oauth-token` file, then relaunch and sign in again to refresh scopes.
            2. Network, Firewall, VPN & gRPC Streaming:
               - Real-time voice requires persistent bidirectional HTTP/2 / gRPC streaming to `*.googleapis.com`.
               - Check whether the network, VPN, corporate firewall, or proxy is dropping or blocking HTTP/2 / gRPC connections.
               - Inspect logs for timeout or stream errors such as `context canceled while waiting for connections`.
            3. System Microphone:
               - Verify that microphone access is granted to the desktop client and that the default input device is active and not exclusively held by another app.
            4. Local Gateway Link:
               - Check the local gateway `/voice/ws` WebSocket relay and `mgy` logs for upstream errors.
               - If upstream `/voice/ws` returns HTTP 404, real-time voice relay is disabled by this backend (e.g. `agy remote-control serve`).

            [Output Requirements]
            - Report the root cause with concrete evidence (logs or command output) first, followed by fix steps.
            - Apply safe fixes automatically; explain before changing configs, restarting services, or requiring re-login.
            - Verify whether voice connectivity is restored after the fix.
            """
        }
    }

    public enum CallState: Equatable {
        case idle
        case connecting
        case listening
        case reconnecting
        case failed(String)
    }

    public enum TranscriptRole: Equatable {
        case user
        case ai
    }

    public struct VoiceTaskReport: Equatable, Sendable {
        public let eventType: String
        public let title: String
        public let summary: String
        public let stepCount: Int
        public let cascadeId: String
    }

    public static let supportedSpeeds: [Double] = [0.75, 1.0, 1.25, 1.5, 1.75, 2.0]
    /// 网关在检测到上游 /voice/ws 返回 HTTP 404（例如 agy CLI remote-control serve 模式）时下发的失败码。
    public static let failureReasonRelayDisabled: Int = 100

    public private(set) var isInCall: Bool = false {
        didSet {
            let v = isInCall
            micTransportLock.withLock { $0.isInCall = v }
        }
    }
    public private(set) var callState: CallState = .idle
    public private(set) var lastFailureReasonCode: Int = 0
    public private(set) var activeCascadeId: String = ""
    public private(set) var duration: TimeInterval = 0
    public private(set) var isMicMuted: Bool = false {
        didSet {
            let v = isMicMuted
            micTransportLock.withLock { $0.isMicMuted = v }
        }
    }
    public private(set) var isSpeakerMuted: Bool = false
    public private(set) var playbackSpeed: Double = 1.0
    public private(set) var isAgentSpeaking: Bool = false {
        didSet {
            let v = isAgentSpeaking
            micTransportLock.withLock { $0.isAgentSpeaking = v }
        }
    }
    public private(set) var soundLevels: [CGFloat] = Array(repeating: 0.12, count: 18)
    public private(set) var liveTranscriptText: String = ""
    public private(set) var liveTranscriptRole: TranscriptRole = .user
    public private(set) var liveSessionLines: [VoiceChatLineItem] = []
    public private(set) var liveSessionStartedAt: Date? = nil
    public private(set) var lastEndedCascadeId: String = ""
    public private(set) var lastEndedVoiceChat: VoiceChatItem? = nil

    @ObservationIgnored public var onCascadeBound: ((String) -> Void)?
    @ObservationIgnored private var lastTranscriptLineAt: Date? = nil
    @ObservationIgnored private var lastEndedClearTask: Task<Void, Never>? = nil

    @ObservationIgnored private var webSocketTask: GatewayWebSocketTask? {
        didSet {
            let v = webSocketTask
            micTransportLock.withLock { $0.webSocketTask = v }
        }
    }
    @ObservationIgnored private var isSocketReady: Bool = false {
        didSet {
            let v = isSocketReady
            micTransportLock.withLock { $0.isSocketReady = v }
        }
    }
    @ObservationIgnored private var isIntentionallyClosed: Bool = false {
        didSet {
            let v = isIntentionallyClosed
            micTransportLock.withLock { $0.isIntentionallyClosed = v }
        }
    }
    @ObservationIgnored private var socketGeneration: UInt64 = 0

    @ObservationIgnored private var audioEngine: AVAudioEngine?
    @ObservationIgnored private var playerNode: AVAudioPlayerNode?
    @ObservationIgnored private var playbackFormat: AVAudioFormat?
    @ObservationIgnored private var audioConfigObserver: NSObjectProtocol?
    @ObservationIgnored private var audioHWFormatSignature: String = ""
    @ObservationIgnored private var isSettingUpAudioEngine: Bool = false
    @ObservationIgnored private var playbackGeneration: UInt64 = 0
    @ObservationIgnored private var lastSoundLevelPushUptime: TimeInterval = 0
    nonisolated private static let minSoundLevelInterval: TimeInterval = 0.055 // ~18 Hz
    @ObservationIgnored nonisolated private let micTransportLock = OSAllocatedUnfairLock(initialState: VoiceMicTransportState())
    @ObservationIgnored nonisolated private let audioGenerationLock = OSAllocatedUnfairLock<UInt64>(initialState: 0)
    @ObservationIgnored nonisolated private let audioQueueState = VoiceAudioQueueState()

    // Jitter Buffer for smooth audio playback against network jitter
    @ObservationIgnored private var playbackBufferState = VoicePlaybackBufferState()
    @ObservationIgnored private var jitterFlushTask: Task<Void, Never>?

    @ObservationIgnored private var durationTimer: Timer?
    @ObservationIgnored private var callStartedAt: Date?
    @ObservationIgnored private var transcriptClearTask: Task<Void, Never>?
    @ObservationIgnored private var agentSpeakingDecayTask: Task<Void, Never>?
    @ObservationIgnored private var connectionWatchdogTask: Task<Void, Never>?

    // Background grace (~25s without UIBackgroundModes audio), anti-bleed auto-mute,
    // audio interruption recovery, and gateway fallback task report narration.
    @ObservationIgnored private var activeModelIdOrEnum: String?
    @ObservationIgnored private var activeBaseURL: URL?
    @ObservationIgnored private var isAppInBackground: Bool = false
    @ObservationIgnored private var autoMutedForBackground: Bool = false
    @ObservationIgnored private var preBackgroundMicMuted: Bool = false
    @ObservationIgnored private var needsForegroundAudioRecovery: Bool = false
    @ObservationIgnored private var needsForegroundAudioForceRebuild: Bool = false
    @ObservationIgnored private var backgroundTaskID: UIBackgroundTaskIdentifier = .invalid
    @ObservationIgnored private var pendingResumeContext: (cascadeId: String, modelIdOrEnum: String?, baseURL: URL, suspendedAt: Date)?
    @ObservationIgnored private var fallbackNarrationPlayer: NarrationAudioPlayer?
    @ObservationIgnored private var lifecycleObserversInstalled: Bool = false

    @ObservationIgnored private let audioQueue = DispatchQueue(label: "com.antigravity.mobile.voice.audio", qos: .userInteractive)

    private init() {
        installLifecycleAndAudioObservers()
    }

    private func installLifecycleAndAudioObservers() {
        guard !lifecycleObserversInstalled else { return }
        lifecycleObserversInstalled = true

        let nc = NotificationCenter.default
        nc.addObserver(
            forName: UIApplication.didEnterBackgroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.handleDidEnterBackground()
            }
        }
        nc.addObserver(
            forName: UIApplication.willEnterForegroundNotification,
            object: nil,
            queue: .main
        ) { [weak self] _ in
            MainActor.assumeIsolated {
                self?.handleWillEnterForeground()
            }
        }
        nc.addObserver(
            forName: AVAudioSession.interruptionNotification,
            object: AVAudioSession.sharedInstance(),
            queue: .main
        ) { [weak self] note in
            let typeVal = note.userInfo?[AVAudioSessionInterruptionTypeKey] as? UInt
            let optionsVal = note.userInfo?[AVAudioSessionInterruptionOptionKey] as? UInt
            MainActor.assumeIsolated {
                self?.handleAudioSessionInterruption(typeRaw: typeVal, optionsRaw: optionsVal)
            }
        }
        nc.addObserver(
            forName: AVAudioSession.routeChangeNotification,
            object: AVAudioSession.sharedInstance(),
            queue: .main
        ) { [weak self] note in
            let reasonVal = note.userInfo?[AVAudioSessionRouteChangeReasonKey] as? UInt
            MainActor.assumeIsolated {
                self?.handleAudioRouteChange(reasonRaw: reasonVal)
            }
        }
    }

    private func handleDidEnterBackground() {
        guard isInCall else { return }
        isAppInBackground = true
        preBackgroundMicMuted = isMicMuted
        if !isMicMuted {
            autoMutedForBackground = true
            isMicMuted = true
            audioEngine?.inputNode.isVoiceProcessingInputMuted = true
        } else {
            autoMutedForBackground = false
        }
        beginBackgroundGraceTaskIfNeeded()
    }

    private func handleWillEnterForeground() {
        endBackgroundTaskIfNeeded()
        let wasBg = isAppInBackground
        let pendingRecovery = needsForegroundAudioRecovery
        let pendingForceRebuild = needsForegroundAudioForceRebuild
        isAppInBackground = false
        needsForegroundAudioRecovery = false
        needsForegroundAudioForceRebuild = false

        if isInCall {
            if wasBg && autoMutedForBackground {
                isMicMuted = preBackgroundMicMuted
                audioEngine?.inputNode.isVoiceProcessingInputMuted = isMicMuted
                autoMutedForBackground = false
            }
            let action = VoiceBackgroundRecoveryPolicy.foregroundAudioAction(
                engineRunning: audioEngine?.isRunning == true,
                playerPlaying: playerNode?.isPlaying == true,
                isSettingUpEngine: isSettingUpAudioEngine,
                needsRecovery: pendingRecovery,
                needsForceRebuild: pendingForceRebuild
            )
            switch action {
            case .forceRebuild:
                recoverAudioEngineAfterInterruption(forceRebuild: true)
            case .recover:
                recoverAudioEngineAfterInterruption(forceRebuild: false)
            case .none:
                break
            }
            return
        }

        if let resume = pendingResumeContext {
            pendingResumeContext = nil
            // Only auto-resume if the user returned within a brief switch (<= 45s after OS background expiration).
            let elapsed = Date().timeIntervalSince(resume.suspendedAt)
            if VoiceBackgroundRecoveryPolicy.shouldAutoResumeAfterBackgroundSuspend(elapsedSeconds: elapsed) {
                startCall(
                    cascadeId: resume.cascadeId,
                    modelIdOrEnum: resume.modelIdOrEnum,
                    baseURL: resume.baseURL
                )
            }
        }
    }

    @discardableResult
    private func suspendCallForBackgroundResumeIfPossible() -> Bool {
        guard VoiceBackgroundRecoveryPolicy.shouldSuspendForBackgroundResume(
            isInCall: isInCall,
            isAppInBackground: isAppInBackground,
            hasActiveBaseURL: activeBaseURL != nil
        ), let url = activeBaseURL else {
            return false
        }
        pendingResumeContext = (
            cascadeId: activeCascadeId,
            modelIdOrEnum: activeModelIdOrEnum,
            baseURL: url,
            suspendedAt: Date()
        )
        endCall(preserveFailure: false, keepPendingResume: true)
        return true
    }

    private func beginBackgroundGraceTaskIfNeeded() {
        guard backgroundTaskID == .invalid else { return }
        backgroundTaskID = UIApplication.shared.beginBackgroundTask(withName: "MultigravityVoiceCallGrace") { [weak self] in
            Task { @MainActor [weak self] in
                guard let self else { return }
                _ = self.suspendCallForBackgroundResumeIfPossible()
                self.endBackgroundTaskIfNeeded()
            }
        }
    }

    private func endBackgroundTaskIfNeeded() {
        guard backgroundTaskID != .invalid else { return }
        let id = backgroundTaskID
        backgroundTaskID = .invalid
        UIApplication.shared.endBackgroundTask(id)
    }

    private func handleAudioSessionInterruption(typeRaw: UInt?, optionsRaw: UInt?) {
        guard isInCall, let typeRaw, let type = AVAudioSession.InterruptionType(rawValue: typeRaw) else { return }
        switch type {
        case .began:
            playerNode?.pause()
            audioEngine?.inputNode.isVoiceProcessingInputMuted = true
            if isAppInBackground {
                needsForegroundAudioRecovery = true
            }
        case .ended:
            if !isAppInBackground {
                recoverAudioEngineAfterInterruption()
            } else {
                needsForegroundAudioRecovery = true
            }
        @unknown default:
            break
        }
    }

    private func handleAudioRouteChange(reasonRaw: UInt?) {
        guard isInCall, let reasonRaw, let reason = AVAudioSession.RouteChangeReason(rawValue: reasonRaw) else { return }
        switch reason {
        case .newDeviceAvailable, .oldDeviceUnavailable:
            if !isAppInBackground {
                recoverAudioEngineAfterInterruption(forceRebuild: true)
            } else {
                needsForegroundAudioRecovery = true
                needsForegroundAudioForceRebuild = true
            }
        case .categoryChange, .override:
            if !isAppInBackground {
                if !isSettingUpAudioEngine && audioEngine?.isRunning != true {
                    recoverAudioEngineAfterInterruption(forceRebuild: true)
                }
            } else {
                needsForegroundAudioRecovery = true
                needsForegroundAudioForceRebuild = true
            }
        default:
            break
        }
    }

    private func recoverAudioEngineAfterInterruption(forceRebuild: Bool = false) {
        guard isInCall else { return }
        if !forceRebuild, let engine = audioEngine, engine.isRunning {
            let currentSig = Self.formatSignature(engine.inputNode.outputFormat(forBus: 0))
            if !currentSig.isEmpty && currentSig == audioHWFormatSignature {
                engine.inputNode.isVoiceProcessingInputMuted = isMicMuted
                if let player = playerNode, !player.isPlaying {
                    player.play()
                }
                return
            }
        }
        scheduleAudioEngineBuild(isInitialStart: false)
    }

    // MARK: - Public Controls

    public func startCall(
        cascadeId: String,
        modelIdOrEnum: String?,
        baseURL: URL? = nil
    ) {
        if isInCall {
            endCall()
        }

        // Stop offline .m4a recorder if active in same session
        if AudioRecorderManager.shared.isRecording {
            AudioRecorderManager.shared.cancelRecording()
        }

        let resolvedURL = baseURL ?? AppSettings.shared.serverURL
        guard let serverURL = resolvedURL else {
            callState = .failed(String(localized: "未配置服务器地址"))
            return
        }

        isIntentionallyClosed = false
        isSocketReady = false
        lastFailureReasonCode = 0
        activeCascadeId = cascadeId
        activeModelIdOrEnum = modelIdOrEnum
        activeBaseURL = serverURL
        pendingResumeContext = nil
        isAppInBackground = (UIApplication.shared.applicationState == .background)
        autoMutedForBackground = false
        preBackgroundMicMuted = false
        needsForegroundAudioRecovery = false
        needsForegroundAudioForceRebuild = false
        fallbackNarrationPlayer?.stop()
        endBackgroundTaskIfNeeded()
        isInCall = true
        UIApplication.shared.isIdleTimerDisabled = true
        callState = .connecting
        duration = 0
        isMicMuted = false
        isSpeakerMuted = false
        isAgentSpeaking = false
        liveTranscriptText = ""
        liveSessionLines = []
        lastTranscriptLineAt = nil
        lastEndedClearTask?.cancel()
        lastEndedClearTask = nil
        lastEndedCascadeId = ""
        lastEndedVoiceChat = nil
        soundLevels = Array(repeating: 0.12, count: 18)
        let started = Date()
        callStartedAt = started
        liveSessionStartedAt = started

        jitterFlushTask?.cancel()
        jitterFlushTask = nil
        agentSpeakingDecayTask?.cancel()
        agentSpeakingDecayTask = nil
        playbackBufferState.reset()

        UIImpactFeedbackGenerator(style: .medium).impactOccurred()

        lastSoundLevelPushUptime = 0
        micTransportLock.withLock { $0.lastMicMeterUptime = 0 }
        scheduleAudioEngineBuild(isInitialStart: true)

        connectWebSocket(baseURL: serverURL, cascadeId: cascadeId, modelIdOrEnum: modelIdOrEnum)
        startDurationTimer()
    }

    public func endCall(preserveFailure: Bool = false) {
        endCall(preserveFailure: preserveFailure, keepPendingResume: false)
    }

    private func endCall(preserveFailure: Bool, keepPendingResume: Bool) {
        let wasInCall = isInCall
        UIApplication.shared.isIdleTimerDisabled = false
        isIntentionallyClosed = true
        socketGeneration &+= 1
        playbackGeneration &+= 1
        isSocketReady = false
        isAppInBackground = false
        autoMutedForBackground = false
        preBackgroundMicMuted = false
        needsForegroundAudioRecovery = false
        needsForegroundAudioForceRebuild = false
        if !keepPendingResume {
            pendingResumeContext = nil
        }
        fallbackNarrationPlayer?.stop()
        endBackgroundTaskIfNeeded()

        jitterFlushTask?.cancel()
        jitterFlushTask = nil
        playbackBufferState.reset()

        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = nil
        transcriptClearTask?.cancel()
        transcriptClearTask = nil
        agentSpeakingDecayTask?.cancel()
        agentSpeakingDecayTask = nil

        durationTimer?.invalidate()
        durationTimer = nil

        if let task = webSocketTask {
            task.cancel()
            webSocketTask = nil
        }

        teardownAudioEngine()

        let endedCascadeId = activeCascadeId
        let endedLines = liveSessionLines
        let endedStart = callStartedAt
        let endedDurationSec = max(1, Int(round(duration)))

        isInCall = false
        isAgentSpeaking = false
        liveTranscriptText = ""
        liveSessionLines = []
        lastTranscriptLineAt = nil
        soundLevels = Array(repeating: 0.12, count: 18)

        if wasInCall && !endedCascadeId.isEmpty && !endedLines.isEmpty {
            let startedISO = endedStart.map { Self.isoStandardFormatter.string(from: $0) }
            let stoppedISO = Self.isoStandardFormatter.string(from: Date())
            lastEndedCascadeId = endedCascadeId
            lastEndedVoiceChat = VoiceChatItem(
                startedAt: startedISO,
                stoppedAt: stoppedISO,
                durationSec: endedDurationSec,
                summary: nil,
                summaryPoints: nil,
                summaryPending: true,
                lines: endedLines
            )
            lastEndedClearTask?.cancel()
            lastEndedClearTask = Task { [weak self] in
                try? await Task.sleep(nanoseconds: 25_000_000_000)
                guard let self, !Task.isCancelled else { return }
                self.lastEndedCascadeId = ""
                self.lastEndedVoiceChat = nil
            }
        }
        if !preserveFailure {
            callState = .idle
            lastFailureReasonCode = 0
            activeCascadeId = ""
        }

        if wasInCall && preserveFailure {
            AppReviewManager.shared.recordFriction()
        }
    }

    public func toggleMicMute() {
        isMicMuted.toggle()
        autoMutedForBackground = false
        audioEngine?.inputNode.isVoiceProcessingInputMuted = isMicMuted
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    public func toggleSpeakerMute() {
        isSpeakerMuted.toggle()
        playerNode?.volume = isSpeakerMuted ? 0.0 : 1.0
        if isSpeakerMuted {
            fallbackNarrationPlayer?.stop()
        }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
    }

    public func cyclePlaybackSpeed() {
        let speeds = Self.supportedSpeeds
        if let idx = speeds.firstIndex(of: playbackSpeed) {
            playbackSpeed = speeds[(idx + 1) % speeds.count]
        } else {
            playbackSpeed = 1.0
        }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        sendSettingsUpdate(planModel: nil, playbackSpeed: playbackSpeed)
    }

    public func updatePlanModel(_ modelIdOrEnum: String?) {
        guard isInCall, let modelInt = Self.resolvePlanModelInt(modelIdOrEnum), modelInt > 0 else { return }
        sendSettingsUpdate(planModel: modelInt, playbackSpeed: nil)
    }

    // MARK: - WebSocket Connection (jetski-voice-proto)

    private func connectWebSocket(baseURL: URL, cascadeId: String, modelIdOrEnum: String?) {
        guard var components = URLComponents(url: baseURL, resolvingAgainstBaseURL: true) else {
            callState = .failed(String(localized: "无效的网关地址"))
            endCall(preserveFailure: true)
            return
        }

        let scheme = components.scheme?.lowercased()
        let isSecure = (scheme == "https" || scheme == "wss")
        components.scheme = isSecure ? "wss" : "ws"

        if !isSecure && !NetworkTransport.isLocalOrPrivateHost(components.host ?? "") {
            callState = .failed(String(localized: "无效的网关地址"))
            endCall(preserveFailure: true)
            return
        }

        var path = components.path
        if !path.hasSuffix("/") {
            path += "/"
        }
        path += "voice/ws"
        components.path = path

        let planModelParam: String
        if let planModelInt = Self.resolvePlanModelInt(modelIdOrEnum), planModelInt > 0 {
            planModelParam = String(planModelInt)
        } else if let raw = modelIdOrEnum?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty {
            planModelParam = raw
        } else {
            planModelParam = "0"
        }
        components.queryItems = [
            URLQueryItem(name: "conversation_id", value: cascadeId),
            URLQueryItem(name: "plan_model", value: planModelParam),
            URLQueryItem(name: "sample_rate", value: "16000")
        ]

        guard let wsURL = components.url else {
            callState = .failed(String(localized: "无法构建语音连接地址"))
            endCall(preserveFailure: true)
            return
        }

        var request = URLRequest(url: wsURL)
        request.timeoutInterval = 10
        request.setValue("jetski-voice-proto", forHTTPHeaderField: "Sec-WebSocket-Protocol")

        let hostStr = (wsURL.host ?? "").lowercased()
        let isCloudflare = CloudflareAnycastAccelerator.isCloudflareTunnelHost(hostStr)
        if isCloudflare {
            request.setValue(hostStr, forHTTPHeaderField: "Host")
        }

        let token = KeychainHelper.shared.read(key: .deviceToken) ?? AppSettings.shared.deviceToken
        if let token, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
            request.setValue(token, forHTTPHeaderField: "x-device-token")
        }

        socketGeneration &+= 1
        let gen = socketGeneration
        let task = GatewayWebSocketTask(
            request: request,
            requestTimeout: 15,
            resourceTimeout: 3600,
            waitsForConnectivity: false,
            onOpen: { [weak self] in
                Task { @MainActor [weak self] in
                    self?.handleSocketDidOpen(generation: gen)
                }
            },
            onClose: { [weak self] in
                Task { @MainActor [weak self] in
                    self?.handleSocketDidClose(generation: gen)
                }
            },
            onFail: { [weak self] error in
                Task { @MainActor [weak self] in
                    self?.handleSocketDidFail(error: error, generation: gen)
                }
            }
        )
        self.webSocketTask = task
        task.resume()

        receiveNextMessage()

        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 10_000_000_000)
            guard let self, !Task.isCancelled, self.socketGeneration == gen else { return }
            if !self.isSocketReady && !self.isIntentionallyClosed {
                self.callState = .failed(String(localized: "语音连接超时"))
                self.endCall(preserveFailure: true)
            }
        }
    }

    func handleSocketDidOpen(generation gen: UInt64) {
        guard !isIntentionallyClosed, self.socketGeneration == gen else { return }
        connectionWatchdogTask?.cancel()
        connectionWatchdogTask = nil
        isSocketReady = true
        if callState == .connecting {
            callState = .listening
        }
        if playbackSpeed != 1.0 {
            sendSettingsUpdate(planModel: nil, playbackSpeed: playbackSpeed)
        }
    }

    func handleSocketDidClose(generation gen: UInt64) {
        guard self.socketGeneration == gen else { return }
        if !isIntentionallyClosed {
            if suspendCallForBackgroundResumeIfPossible() {
                return
            }
            endCall()
        }
    }

    func handleSocketDidFail(error: Error, generation gen: UInt64) {
        guard self.socketGeneration == gen else { return }
        if !isIntentionallyClosed {
            if suspendCallForBackgroundResumeIfPossible() {
                print("[VoiceCall] WS dropped while backgrounded; armed auto-resume: \(error)")
                return
            }
            print("[VoiceCall] WS failed: \(error)")
            callState = .failed(String(localized: "语音连接中断"))
            endCall(preserveFailure: true)
        }
    }

    private func receiveNextMessage() {
        guard let task = webSocketTask, !isIntentionallyClosed else { return }

        task.receive { [weak self] result in
            guard let self else { return }
            Task { @MainActor in
                guard !self.isIntentionallyClosed, self.webSocketTask === task else { return }

                switch result {
                case .success(let message):
                    switch message {
                    case .data(let data):
                        if !data.isEmpty {
                            self.handleServerProtobufFrame(data)
                        }
                    case .string(let text):
                        if let data = text.data(using: .utf8), !data.isEmpty {
                            self.handleServerProtobufFrame(data)
                        }
                    @unknown default:
                        break
                    }
                    self.receiveNextMessage()

                case .failure(let error):
                    if !self.isIntentionallyClosed {
                        if self.suspendCallForBackgroundResumeIfPossible() {
                            print("[VoiceCall] WS receive interrupted while backgrounded; armed auto-resume: \(error)")
                            return
                        }
                        print("[VoiceCall] WS receive error: \(error)")
                        self.callState = .failed(String(localized: "语音通话已断开"))
                        self.endCall(preserveFailure: true)
                    }
                }
            }
        }
    }

    private func sendBinaryFrame(_ data: Data) {
        guard let task = webSocketTask, isSocketReady, !isIntentionallyClosed else { return }
        task.send(.data(data)) { error in
            if let error {
                print("[VoiceCall] Send binary frame error: \(error)")
            }
        }
    }

    // MARK: - Audio Engine (16kHz Mic Input -> 640-frame PCM16LE, 24kHz PCM16LE -> Speaker)

    nonisolated private static func formatSignature(_ format: AVAudioFormat) -> String {
        guard format.sampleRate > 0, format.channelCount > 0 else { return "" }
        return "\(Int(format.sampleRate.rounded())):\(format.channelCount)"
    }

    private func detachCurrentAudioEngineForQueue() {
        if let obs = audioConfigObserver {
            NotificationCenter.default.removeObserver(obs)
            audioConfigObserver = nil
        }
        audioEngine = nil
        playerNode = nil
        playbackFormat = nil
        audioHWFormatSignature = ""
        playbackGeneration &+= 1
        agentSpeakingDecayTask?.cancel()
        agentSpeakingDecayTask = nil
        playbackBufferState.markEngineDetached()
    }

    private func scheduleAudioEngineBuild(isInitialStart: Bool) {
        let gen = audioGenerationLock.withLock { current -> UInt64 in
            current &+= 1
            return current
        }
        isSettingUpAudioEngine = true
        detachCurrentAudioEngineForQueue()
        let initialMicMuted = isMicMuted
        let initialSpeakerMuted = isSpeakerMuted
        let queue = audioQueue
        let queueState = audioQueueState
        let transportLock = micTransportLock
        let genLock = audioGenerationLock

        queue.async { [weak self] in
            // Always stop any previous engine (including an uninstalled in-flight bundle) strictly
            // on `audioQueue` before building a new VoiceProcessingIO engine or bailing out.
            queueState.stopAndClearActiveBundle()
            guard genLock.withLock({ $0 }) == gen else { return }

            do {
                let bundle = try Self.buildAndStartAudioEngineOnQueue(
                    generation: gen,
                    genLock: genLock,
                    queueState: queueState,
                    initialMicMuted: initialMicMuted,
                    initialSpeakerMuted: initialSpeakerMuted,
                    transportLock: transportLock,
                    onMicLevel: { [weak self] level in
                        DispatchQueue.main.async { [weak self] in
                            guard let self, self.isInCall, !self.isAgentSpeaking else { return }
                            self.pushSoundLevel(level)
                        }
                    }
                )
                guard genLock.withLock({ $0 }) == gen else {
                    bundle.engine.inputNode.removeTap(onBus: 0)
                    bundle.player.stop()
                    bundle.engine.stop()
                    queueState.deactivateOwnedSessionIfMatching()
                    return
                }
                queueState.activeBundle = bundle
                DispatchQueue.main.async { [weak self] in
                    guard let self, self.isInCall, genLock.withLock({ $0 }) == gen else {
                        queue.async {
                            if queueState.activeBundle === bundle {
                                queueState.stopAndClearActiveBundle()
                                if genLock.withLock({ $0 }) == gen {
                                    queueState.deactivateOwnedSessionIfMatching()
                                }
                            }
                        }
                        return
                    }
                    self.isSettingUpAudioEngine = false
                    self.audioEngine = bundle.engine
                    self.playerNode = bundle.player
                    self.playbackFormat = bundle.playbackFormat
                    self.audioHWFormatSignature = bundle.hwFormatSignature
                    bundle.engine.inputNode.isVoiceProcessingInputMuted = self.isMicMuted
                    bundle.player.volume = self.isSpeakerMuted ? 0.0 : 1.0
                    let installedEngine = bundle.engine
                    self.audioConfigObserver = NotificationCenter.default.addObserver(
                        forName: .AVAudioEngineConfigurationChange,
                        object: installedEngine,
                        queue: .main
                    ) { [weak self, weak installedEngine] _ in
                        MainActor.assumeIsolated {
                            guard let self,
                                  let installedEngine,
                                  self.audioEngine === installedEngine,
                                  self.isInCall else {
                                return
                            }
                            if self.isAppInBackground {
                                self.needsForegroundAudioRecovery = true
                                self.needsForegroundAudioForceRebuild = true
                                return
                            }
                            self.recoverAudioEngineAfterInterruption(forceRebuild: true)
                        }
                    }
                    if self.playbackBufferState.hasBufferedAudio && (self.playbackBufferState.bufferedBytes >= VoicePlaybackBufferState.minJitterBytes || self.jitterFlushTask == nil) {
                        self.flushJitterBuffer()
                    }
                }
            } catch {
                if genLock.withLock({ $0 }) == gen {
                    queueState.deactivateOwnedSessionIfMatching()
                }
                DispatchQueue.main.async { [weak self] in
                    guard let self, genLock.withLock({ $0 }) == gen else { return }
                    self.isSettingUpAudioEngine = false
                    if isInitialStart {
                        print("[VoiceCall] AudioEngine setup failed: \(error)")
                        if self.isInCall {
                            self.callState = .failed(String(localized: "麦克风或音频引擎初始化失败"))
                            self.endCall(preserveFailure: true)
                        }
                    } else {
                        print("[VoiceCall] Audio recovery after interruption/route change failed: \(error)")
                    }
                }
            }
        }
    }

    nonisolated private static let audioLogger = Logger(subsystem: "com.multigravity.app", category: "voicecall")

    nonisolated private static func buildAndStartAudioEngineOnQueue(
        generation: UInt64,
        genLock: OSAllocatedUnfairLock<UInt64>,
        queueState: VoiceAudioQueueState,
        initialMicMuted: Bool,
        initialSpeakerMuted: Bool,
        transportLock: OSAllocatedUnfairLock<VoiceMicTransportState>,
        onMicLevel: @escaping @Sendable (CGFloat) -> Void
    ) throws -> VoiceAudioEngineBundle {
        guard let outFormat = AVAudioFormat(
            commonFormat: .pcmFormatFloat32,
            sampleRate: 24000,
            channels: 1,
            interleaved: false
        ) else {
            throw NSError(domain: "VoiceCallManager", code: -1, userInfo: [NSLocalizedDescriptionKey: "Invalid playback format"])
        }

        guard let targetMicFormat = AVAudioFormat(
            commonFormat: .pcmFormatInt16,
            sampleRate: 16000,
            channels: 1,
            interleaved: true
        ) else {
            throw NSError(domain: "VoiceCallManager", code: -3, userInfo: [NSLocalizedDescriptionKey: "Invalid target mic format"])
        }

        let session = AVAudioSession.sharedInstance()
        var lastError: Error?
        var lastDiagSummary = ""

        for (profileIdx, profile) in AudioInputSessionPolicy.voiceCallProfiles.enumerated() {
            guard genLock.withLock({ $0 }) == generation else {
                throw CancellationError()
            }

            if profileIdx > 0 {
                audioLogger.warning("VoiceCall falling back to audio profile[\(profileIdx)]: \(profile.label, privacy: .public) (prev: \(lastDiagSummary, privacy: .public))")
            }

            do {
                try session.setCategory(
                    profile.category.avCategory,
                    mode: profile.mode.avMode,
                    options: profile.avCategoryOptions
                )
                if profile.preferBuiltInMic {
                    if session.applyPreferredBuiltInMicIfNeeded(forceBuiltIn: true) {
                        queueState.didOverridePreferredInput = true
                    }
                } else if queueState.didOverridePreferredInput {
                    queueState.didOverridePreferredInput = false
                    try? session.setPreferredInput(nil)
                }
                try session.setActive(true, options: .notifyOthersOnDeactivation)
                queueState.ownedSessionCategory = profile.category
                queueState.ownedSessionMode = profile.mode
            } catch {
                lastError = error
                lastDiagSummary = "setCategory/setActive failed: \(error.localizedDescription)"
                audioLogger.warning("VoiceCall session setup failed on \(profile.label, privacy: .public): \(error.localizedDescription, privacy: .public)")
                continue
            }

            for attempt in 0..<2 {
                guard genLock.withLock({ $0 }) == generation else {
                    throw CancellationError()
                }

                let engine = AVAudioEngine()
                let player = AVAudioPlayerNode()
                player.volume = initialSpeakerMuted ? 0.0 : 1.0
                engine.attach(player)
                engine.connect(player, to: engine.mainMixerNode, format: outFormat)

                let inputNode = engine.inputNode
                var voiceProcessingEnabled = false
                // 开启硬件级回声消除（AEC）、噪声抑制与自动增益（VoiceProcessingIO），防止扬声器播报的声音再次灌入麦克风
                do {
                    try inputNode.setVoiceProcessingEnabled(true)
                    inputNode.isVoiceProcessingInputMuted = initialMicMuted
                    voiceProcessingEnabled = true
                } catch {
                    print("[VoiceCall] Warning: failed to enable voice processing (AEC): \(error)")
                }

                let probe = inputNode.resolvedTapFormat(
                    voiceProcessingEnabled: voiceProcessingEnabled,
                    allowSettleRetry: attempt == 0
                )
                lastDiagSummary = session.audioInputDiagnosticSummary(
                    outputFormat: probe.outputFormat,
                    inputFormat: probe.inputFormat
                )

                guard let hwInputFormat = probe.format else {
                    if attempt == 0 {
                        if !profile.preferBuiltInMic,
                           session.applyPreferredBuiltInMicIfNeeded(forceBuiltIn: false) {
                            queueState.didOverridePreferredInput = true
                        }
                        audioLogger.info("VoiceCall input format unsettled on \(profile.label, privacy: .public) (attempt 0, \(lastDiagSummary, privacy: .public)); retrying in \(profile.settleDelayMs)ms")
                        Thread.sleep(forTimeInterval: Double(profile.settleDelayMs) / 1000.0)
                        continue
                    }
                    lastError = NSError(domain: "VoiceCallManager", code: -2, userInfo: [NSLocalizedDescriptionKey: "Invalid microphone format (\(lastDiagSummary))"])
                    break
                }

                guard let converter = MonoPCM16Converter(from: hwInputFormat, to: targetMicFormat) else {
                    lastError = NSError(domain: "VoiceCallManager", code: -3, userInfo: [NSLocalizedDescriptionKey: "Audio converter init failed (\(lastDiagSummary))"])
                    break
                }

                var pcmAccumulator = Data()
                pcmAccumulator.reserveCapacity(2560)
                let chunkByteSize = 1280 // 640 samples * 2 bytes = 40ms @ 16kHz
                let silentChunk = Data(count: chunkByteSize)

                inputNode.installTap(onBus: 0, bufferSize: 1024, format: hwInputFormat) { buffer, _ in
                    let result = converter.convert(buffer: buffer)
                    guard result.status != .error, result.error == nil,
                          let convertedBuffer = result.buffer else {
                        converter.reset()
                        return
                    }

                    let frameCount = Int(convertedBuffer.frameLength)
                    guard frameCount > 0, let int16Ptr = convertedBuffer.int16ChannelData?[0] else { return }

                    // Compute mic RMS for waveform when AI is not speaking
                    var sumSquares: Float = 0
                    for i in 0..<frameCount {
                        let norm = Float(int16Ptr[i]) / 32768.0
                        sumSquares += norm * norm
                    }
                    let rms = sqrt(sumSquares / Float(max(1, frameCount)))

                    let rawBytes = Data(bytes: int16Ptr, count: frameCount * 2)
                    pcmAccumulator.append(rawBytes)

                    while pcmAccumulator.count >= chunkByteSize {
                        let chunk = pcmAccumulator.prefix(chunkByteSize)
                        pcmAccumulator.removeFirst(chunkByteSize)
                        let chunkData = Data(chunk)

                        let now = ProcessInfo.processInfo.systemUptime
                        let snap = transportLock.withLock { st -> (active: Bool, muted: Bool, emitLevel: Bool, task: GatewayWebSocketTask?) in
                            guard st.isInCall else { return (false, true, false, nil) }
                            var emit = false
                            if !st.isAgentSpeaking && (now - st.lastMicMeterUptime) >= VoiceCallManager.minSoundLevelInterval {
                                st.lastMicMeterUptime = now
                                emit = true
                            }
                            let readyTask = (st.isSocketReady && !st.isIntentionallyClosed) ? st.webSocketTask : nil
                            return (true, st.isMicMuted, emit, readyTask)
                        }
                        guard snap.active else { continue }
                        if snap.emitLevel {
                            let level = snap.muted ? CGFloat(0.10) : min(1.0, max(0.12, CGFloat(rms * 5.2)))
                            onMicLevel(level)
                        }
                        if let task = snap.task {
                            let payload = snap.muted ? silentChunk : chunkData
                            let protoFrame = Self.encodeMicAudioFrame(payload)
                            task.send(.data(protoFrame)) { error in
                                if let error {
                                    print("[VoiceCall] Send binary frame error: \(error)")
                                }
                            }
                        }
                    }
                }

                do {
                    engine.prepare()
                    try engine.start()
                    player.play()
                    if profileIdx > 0 || attempt > 0 {
                        audioLogger.info("VoiceCall audio started via \(profile.label, privacy: .public) (attempt=\(attempt), \(lastDiagSummary, privacy: .public))")
                    }
                    return VoiceAudioEngineBundle(
                        engine: engine,
                        player: player,
                        playbackFormat: outFormat,
                        hwFormatSignature: Self.formatSignature(hwInputFormat),
                        ownedSessionCategory: profile.category,
                        ownedSessionMode: profile.mode,
                        didOverridePreferredInput: queueState.didOverridePreferredInput
                    )
                } catch {
                    inputNode.removeTap(onBus: 0)
                    player.stop()
                    engine.stop()
                    lastError = error
                    audioLogger.warning("VoiceCall engine.start failed on \(profile.label, privacy: .public): \(error.localizedDescription, privacy: .public) (\(lastDiagSummary, privacy: .public))")
                    break
                }
            }
        }

        audioLogger.error("VoiceCall audio exhausted all fallback profiles: \(lastDiagSummary, privacy: .public)")
        throw lastError ?? NSError(domain: "VoiceCallManager", code: -2, userInfo: [NSLocalizedDescriptionKey: "Invalid microphone format (\(lastDiagSummary))"])
    }

    private func teardownAudioEngine() {
        let gen = audioGenerationLock.withLock { current -> UInt64 in
            current &+= 1
            return current
        }
        isSettingUpAudioEngine = false
        detachCurrentAudioEngineForQueue()
        let queueState = audioQueueState
        let genLock = audioGenerationLock
        audioQueue.async {
            queueState.stopAndClearActiveBundle()
            guard genLock.withLock({ $0 }) == gen else { return }
            queueState.deactivateOwnedSessionIfMatching()
        }
    }

    private var isPlaybackEngineReady: Bool {
        playbackFormat != nil && playerNode != nil && audioEngine?.isRunning == true
    }

    private func enqueuePCM24k(_ pcmData: Data) {
        guard !pcmData.isEmpty else { return }

        // New audio arrived; cancel any pending idle-decay timer so brief mid-sentence pauses
        // never prematurely clear `isAgentSpeaking` or re-arm jitter pre-buffering.
        agentSpeakingDecayTask?.cancel()
        agentSpeakingDecayTask = nil

        let engineReady = isPlaybackEngineReady
        switch playbackBufferState.enqueue(pcmData, engineReady: engineReady) {
        case .buffered:
            if !engineReady && !isSettingUpAudioEngine && isInCall && !isAppInBackground {
                recoverAudioEngineAfterInterruption()
            }
        case .bufferedNeedsTimer:
            if jitterFlushTask == nil {
                jitterFlushTask = Task { [weak self] in
                    try? await Task.sleep(nanoseconds: VoicePlaybackBufferState.jitterTimeoutNs)
                    guard let self, !Task.isCancelled else { return }
                    self.flushJitterBuffer()
                }
            }
        case .flushNow(let merged):
            jitterFlushTask?.cancel()
            jitterFlushTask = nil
            guard let format = playbackFormat, let player = playerNode, audioEngine?.isRunning == true else { return }
            scheduleSinglePCMBuffer(merged, format: format, player: player)
            if !player.isPlaying {
                player.play()
            }
        case .scheduleDirectly(let chunk):
            guard let format = playbackFormat, let player = playerNode, audioEngine?.isRunning == true else { return }
            scheduleSinglePCMBuffer(chunk, format: format, player: player)
            if !player.isPlaying {
                player.play()
            }
        }
    }

    private func flushJitterBuffer() {
        jitterFlushTask?.cancel()
        jitterFlushTask = nil

        let engineReady = isPlaybackEngineReady
        guard let merged = playbackBufferState.flushOnTimeout(
            engineReady: engineReady,
            isSettingUpEngine: isSettingUpAudioEngine
        ) else {
            return
        }
        guard let format = playbackFormat, let player = playerNode, audioEngine?.isRunning == true else {
            return
        }

        scheduleSinglePCMBuffer(merged, format: format, player: player)
        if !player.isPlaying {
            player.play()
        }
    }

    private func scheduleSinglePCMBuffer(_ pcmData: Data, format: AVAudioFormat, player: AVAudioPlayerNode) {
        let sampleCount = pcmData.count / 2
        guard sampleCount > 0,
              let buffer = AVAudioPCMBuffer(pcmFormat: format, frameCapacity: AVAudioFrameCount(sampleCount)),
              let floatChannel = buffer.floatChannelData?[0] else { return }

        buffer.frameLength = AVAudioFrameCount(sampleCount)

        var sumSquares: Float = 0
        pcmData.withUnsafeBytes { rawBuf in
            guard rawBuf.baseAddress != nil else { return }
            for i in 0..<sampleCount {
                let s = Int16(littleEndian: rawBuf.loadUnaligned(fromByteOffset: i * 2, as: Int16.self))
                let f = Float(s) / 32768.0
                floatChannel[i] = f
                sumSquares += f * f
            }
        }

        let rms = sqrt(sumSquares / Float(max(1, sampleCount)))
        let visualLevel = min(1.0, max(0.16, CGFloat(rms * 4.5)))
        if !isAgentSpeaking {
            isAgentSpeaking = true
        }
        pushSoundLevel(visualLevel)

        playbackBufferState.markBufferScheduled()
        let playbackGen = playbackGeneration
        player.scheduleBuffer(buffer, completionCallbackType: .dataPlayedBack) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self, self.playbackGeneration == playbackGen else { return }
                let shouldStartDecay = self.playbackBufferState.markBufferPlayedBack()
                if shouldStartDecay {
                    self.agentSpeakingDecayTask?.cancel()
                    self.agentSpeakingDecayTask = Task { [weak self] in
                        try? await Task.sleep(nanoseconds: VoicePlaybackBufferState.idleRebufferDelayNs)
                        guard let self, !Task.isCancelled, self.playbackGeneration == playbackGen else { return }
                        if self.playbackBufferState.completeIdleDecay() && self.isAgentSpeaking {
                            self.isAgentSpeaking = false
                        }
                    }
                }
            }
        }
    }

    private func clearPlaybackQueue() {
        playbackGeneration &+= 1
        agentSpeakingDecayTask?.cancel()
        agentSpeakingDecayTask = nil
        jitterFlushTask?.cancel()
        jitterFlushTask = nil
        playbackBufferState.reset()

        guard let player = playerNode else { return }
        player.stop()
        if isAgentSpeaking {
            isAgentSpeaking = false
        }
        if audioEngine?.isRunning == true {
            player.play()
        }
    }

    private func pushSoundLevel(_ level: CGFloat) {
        let now = ProcessInfo.processInfo.systemUptime
        guard now - lastSoundLevelPushUptime >= Self.minSoundLevelInterval else { return }
        lastSoundLevelPushUptime = now
        var next = soundLevels
        if !next.isEmpty {
            next.removeFirst()
        }
        next.append(level)
        soundLevels = next
    }

    private func startDurationTimer() {
        durationTimer?.invalidate()
        durationTimer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self] _ in
            Task { @MainActor [weak self] in
                guard let self, let started = self.callStartedAt, self.isInCall else { return }
                self.duration = Date().timeIntervalSince(started)
            }
        }
    }

    private func updateLiveTranscript(text: String, role: TranscriptRole) {
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        let normalized = VoiceTranscriptCleaner.normalizeCJKSpacing(trimmed)
        liveTranscriptRole = role
        liveTranscriptText = normalized
        appendLiveSessionLine(text: normalized, role: role)

        transcriptClearTask?.cancel()
        transcriptClearTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 3_200_000_000)
            guard let self, !Task.isCancelled else { return }
            self.liveTranscriptText = ""
        }
    }

    private func appendLiveSessionLine(text: String, role: TranscriptRole) {
        let roleKey = (role == .user) ? "user" : "ai"
        let now = Date()
        let ts = Self.isoStandardFormatter.string(from: now)

        if let last = liveSessionLines.last, last.role == roleKey {
            if text == last.text {
                lastTranscriptLineAt = now
                return
            }
            if text.hasPrefix(last.text) || last.text.hasPrefix(text) {
                let merged = text.count >= last.text.count ? text : last.text
                liveSessionLines[liveSessionLines.count - 1] = VoiceChatLineItem(
                    role: roleKey,
                    text: merged,
                    time: last.time ?? ts
                )
                lastTranscriptLineAt = now
                return
            }
            if let prevAt = lastTranscriptLineAt, now.timeIntervalSince(prevAt) < 4.0, last.text.count + text.count < 420 {
                let joined = VoiceTranscriptCleaner.normalizeCJKSpacing("\(last.text) \(text)")
                liveSessionLines[liveSessionLines.count - 1] = VoiceChatLineItem(
                    role: roleKey,
                    text: joined,
                    time: last.time ?? ts
                )
                lastTranscriptLineAt = now
                return
            }
        }

        liveSessionLines.append(VoiceChatLineItem(role: roleKey, text: text, time: ts))
        if liveSessionLines.count > 120 {
            liveSessionLines.removeFirst(liveSessionLines.count - 120)
        }
        lastTranscriptLineAt = now
    }

    /// Returns a live or recently-ended Plan A VoiceChatItem for the given cascade while the server
    /// is still persisting /voice/chats, returning nil once server history already contains it.
    public func pendingVoiceBubbleItem(for cascadeId: String, existingMessages: [ChatMessage]) -> (voiceChat: VoiceChatItem, isLive: Bool)? {
        guard !cascadeId.isEmpty else { return nil }
        if isInCall && activeCascadeId == cascadeId && !liveSessionLines.isEmpty {
            let vc = VoiceChatItem(
                startedAt: liveSessionStartedAt.map { Self.isoStandardFormatter.string(from: $0) },
                stoppedAt: nil,
                durationSec: max(0, Int(round(duration))),
                summary: nil,
                summaryPoints: nil,
                summaryPending: false,
                lines: liveSessionLines
            )
            return (vc, true)
        }
        if !isInCall && lastEndedCascadeId == cascadeId, let ended = lastEndedVoiceChat {
            // Hide local bridge once persisted server voice-chat bubble covers this call window.
            let endedStart = ended.startedAt.flatMap { Self.parseISODate($0) }
            let alreadyPersisted = existingMessages.contains { msg in
                guard let serverVC = msg.voiceChat else { return false }
                guard let sStart = serverVC.startedAt.flatMap({ Self.parseISODate($0) }),
                      let eStart = endedStart else {
                    return true
                }
                return abs(sStart.timeIntervalSince(eStart)) <= 45
            }
            if alreadyPersisted {
                return nil
            }
            return (ended, false)
        }
        return nil
    }

    private static let isoStandardFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime]
        return f
    }()

    private static let isoFractionalFormatter: ISO8601DateFormatter = {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f
    }()

    private static func parseISODate(_ raw: String) -> Date? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        if let d = isoFractionalFormatter.date(from: trimmed) { return d }
        return isoStandardFormatter.date(from: trimmed)
    }

    // MARK: - Protobuf Wire Encoding / Decoding (exa.remote_agent_proxy_pb)

    public static func resolvePlanModelInt(_ modelIdOrEnum: String?) -> Int? {
        guard let raw = modelIdOrEnum?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        if let direct = Int(raw), direct > 0 {
            return direct
        }
        if raw.hasPrefix("MODEL_PLACEHOLDER_M"),
           let num = Int(raw.dropFirst("MODEL_PLACEHOLDER_M".count)), num > 0 {
            return 1000 + num
        }
        let lower = raw.lowercased()
        if let mappedEnum = ModelDefaultsLogic.resolvedPlannerEnum(forID: lower),
           mappedEnum.hasPrefix("MODEL_PLACEHOLDER_M"),
           let num = Int(mappedEnum.dropFirst("MODEL_PLACEHOLDER_M".count)), num > 0 {
            return 1000 + num
        }
        switch lower {
        case "gemini-4-carbon", "gemini-4-carbon-high": return 1420
        case "gemini-4-carbon-medium": return 1421
        case "gemini-4-carbon-low": return 1422
        case "gemini-4-argon-high": return 1417
        case "gemini-4-argon-medium": return 1418
        case "gemini-4-argon-low": return 1419
        case "gemini-3.8-flash-high": return 1318
        case "gemini-3.8-flash-medium": return 1319
        case "gemini-3.8-flash-low": return 1320
        case "gemini-3.1-pro-high": return 1037
        case "gemini-3.1-pro-low": return 1036
        case "claude-opus-5-5-high": return 1402
        case "claude-opus-5-5-medium": return 1401
        case "claude-opus-5-5-low": return 1400
        case "claude-sonnet-5-5-high": return 1405
        case "claude-sonnet-5-5-medium": return 1404
        case "claude-sonnet-5-5-low": return 1403
        case "claude-opus-4-6-thinking": return 1026
        case "claude-sonnet-4-6": return 1035
        default: return nil
        }
    }

    /// VoiceClientMessage { bytes mic_audio = 2; }
    nonisolated private static func encodeMicAudioFrame(_ pcmBytes: Data) -> Data {
        var out = Data()
        out.reserveCapacity(pcmBytes.count + 5)
        out.append(0x12) // field 2, wire type 2 (length-delimited)
        appendVarint(UInt64(pcmBytes.count), to: &out)
        out.append(pcmBytes)
        return out
    }

    /// VoiceClientMessage { SettingsUpdate settings_update = 3; }
    /// SettingsUpdate { int32 plan_model = 1; double playback_speed = 2; }
    private func sendSettingsUpdate(planModel: Int?, playbackSpeed: Double?) {
        var inner = Data()
        if let pm = planModel, pm > 0 {
            inner.append(0x08) // field 1, varint
            Self.appendVarint(UInt64(pm), to: &inner)
        }
        if let speed = playbackSpeed {
            inner.append(0x11) // field 2, 64-bit float (wire type 1)
            var bits = speed.bitPattern.littleEndian
            withUnsafeBytes(of: &bits) { inner.append(contentsOf: $0) }
        }
        guard !inner.isEmpty else { return }

        var outer = Data()
        outer.append(0x1A) // field 3, length-delimited
        Self.appendVarint(UInt64(inner.count), to: &outer)
        outer.append(inner)
        sendBinaryFrame(outer)
    }

    nonisolated private static func appendVarint(_ value: UInt64, to data: inout Data) {
        var v = value
        while v >= 0x80 {
            data.append(UInt8((v & 0x7F) | 0x80))
            v >>= 7
        }
        data.append(UInt8(v))
    }

    private func handleServerProtobufFrame(_ data: Data) {
        var offset = 0
        let bytes = [UInt8](data)
        let count = bytes.count

        while offset < count {
            guard let tag = Self.readVarint(bytes, offset: &offset) else { break }
            let fieldNumber = Int(tag >> 3)
            let wireType = Int(tag & 0x07)

            switch wireType {
            case 0: // Varint
                _ = Self.readVarint(bytes, offset: &offset)
            case 1: // 64-bit
                guard count - offset >= 8 else { return }
                offset += 8
            case 5: // 32-bit
                guard count - offset >= 4 else { return }
                offset += 4
            case 2: // Length-delimited
                guard let lenU64 = Self.readVarint(bytes, offset: &offset),
                      let length = Int(exactly: lenU64),
                      length >= 0,
                      length <= count - offset else { return }
                let subSlice = Data(bytes[offset..<(offset + length)])
                offset += length

                switch fieldNumber {
                case 1: // voice_audio (24kHz PCM16LE)
                    if fallbackNarrationPlayer?.isPlaying == true {
                        fallbackNarrationPlayer?.stop()
                    }
                    enqueuePCM24k(subSlice)
                case 2: // status (SessionStatus)
                    handleSessionStatus(subSlice)
                case 7: // voice_transcript (VoiceTranscript)
                    if let text = Self.extractFirstStringField(subSlice) {
                        updateLiveTranscript(text: text, role: .ai)
                    }
                case 8: // user_speech (UserSpeech)
                    if let text = Self.extractFirstStringField(subSlice) {
                        updateLiveTranscript(text: text, role: .user)
                    }
                case 9: // clear_audio (ClearAudio)
                    clearPlaybackQueue()
                case 11: // ask_question_progress (Antigravity 2.31+)
                    NotificationCenter.default.post(name: .voiceAskQuestionProgress, object: nil, userInfo: ["data": subSlice])
                case 15: // gateway-originated VoiceTaskReport fallback
                    handleVoiceTaskReport(subSlice)
                default:
                    break
                }
            default:
                return
            }
        }
    }

    private func handleSessionStatus(_ statusData: Data) {
        let bytes = [UInt8](statusData)
        var offset = 0
        var stateVal: Int = 0
        var failureReason: Int = 0
        var messageText: String = ""
        var returnedCascadeId: String = ""

        while offset < bytes.count {
            guard let tag = Self.readVarint(bytes, offset: &offset) else { break }
            let field = Int(tag >> 3)
            let wt = Int(tag & 0x07)
            switch wt {
            case 0:
                if let v = Self.readVarint(bytes, offset: &offset) {
                    if field == 1 { stateVal = Int(truncatingIfNeeded: v) }
                    else if field == 2 { failureReason = Int(truncatingIfNeeded: v) }
                }
            case 2:
                guard let lenU64 = Self.readVarint(bytes, offset: &offset),
                      let len = Int(exactly: lenU64),
                      len >= 0,
                      len <= bytes.count - offset else { return }
                let slice = Data(bytes[offset..<(offset + len)])
                offset += len
                if field == 3 {
                    messageText = String(data: slice, encoding: .utf8) ?? ""
                } else if field == 6 {
                    returnedCascadeId = String(data: slice, encoding: .utf8) ?? ""
                }
            case 1:
                guard bytes.count - offset >= 8 else { return }
                offset += 8
            case 5:
                guard bytes.count - offset >= 4 else { return }
                offset += 4
            default:
                return
            }
        }

        if !returnedCascadeId.isEmpty && returnedCascadeId != activeCascadeId {
            activeCascadeId = returnedCascadeId
            onCascadeBound?(returnedCascadeId)
        }

        switch stateVal {
        case 1, 2: // STARTING, LISTENING
            callState = .listening
        case 3: // RETRYING
            callState = .reconnecting
        case 4: // STOPPING
            endCall()
        case 5: // FAILED
            lastFailureReasonCode = failureReason
            var errMsg = messageText.isEmpty ? String(localized: "语音会话启动失败") : messageText
            if failureReason == Self.failureReasonRelayDisabled {
                GatewayCompatStore.shared.markUnavailable(GatewayFeature.voiceCall)
                errMsg = String(localized: "当前后端未开启实时语音（如 agy CLI 模式），长按麦克风仍可使用流式语音听写。")
            } else if failureReason == 5 {
                errMsg = String(localized: "桌面端账号授权已过期，请在电脑端重新登录后再发起语音")
            } else if failureReason == 2 {
                errMsg = String(localized: "语音服务并发受限，请稍后重试")
            }
            callState = .failed(errMsg)
            endCall(preserveFailure: true)
        default:
            break
        }
    }

    private func handleVoiceTaskReport(_ data: Data) {
        guard isInCall, !isSpeakerMuted, !isAgentSpeaking else { return }
        let report = Self.decodeVoiceTaskReport(data)
        let spoken = Self.formatVoiceTaskReportSpeech(report)
        guard !spoken.isEmpty else { return }

        updateLiveTranscript(text: spoken, role: .ai)
        isAgentSpeaking = true
        let gen = socketGeneration
        let player = fallbackNarrationPlayer ?? {
            let p = NarrationAudioPlayer()
            fallbackNarrationPlayer = p
            return p
        }()
        player.play(
            text: spoken,
            baseURL: activeBaseURL,
            duckOthers: true,
            preserveVoiceSession: true
        ) { [weak self] in
            Task { @MainActor [weak self] in
                guard let self, self.socketGeneration == gen else { return }
                if self.playbackBufferState.pendingBuffers == 0 && !self.playbackBufferState.hasBufferedAudio {
                    self.isAgentSpeaking = false
                }
            }
        }
    }

    public static func decodeVoiceTaskReport(_ data: Data) -> VoiceTaskReport {
        let bytes = [UInt8](data)
        var offset = 0
        var eventType = ""
        var title = ""
        var summary = ""
        var stepCount = 0
        var cascadeId = ""

        while offset < bytes.count {
            guard let tag = readVarint(bytes, offset: &offset) else { break }
            let field = Int(tag >> 3)
            let wt = Int(tag & 0x07)
            switch wt {
            case 0:
                if let v = readVarint(bytes, offset: &offset), field == 4 {
                    stepCount = Int(truncatingIfNeeded: v)
                }
            case 1:
                guard bytes.count - offset >= 8 else {
                    return VoiceTaskReport(eventType: eventType, title: title, summary: summary, stepCount: stepCount, cascadeId: cascadeId)
                }
                offset += 8
            case 5:
                guard bytes.count - offset >= 4 else {
                    return VoiceTaskReport(eventType: eventType, title: title, summary: summary, stepCount: stepCount, cascadeId: cascadeId)
                }
                offset += 4
            case 2:
                guard let lenU64 = readVarint(bytes, offset: &offset),
                      let len = Int(exactly: lenU64),
                      len >= 0,
                      len <= bytes.count - offset else {
                    return VoiceTaskReport(eventType: eventType, title: title, summary: summary, stepCount: stepCount, cascadeId: cascadeId)
                }
                let str = String(data: Data(bytes[offset..<(offset + len)]), encoding: .utf8) ?? ""
                offset += len
                switch field {
                case 1: eventType = str
                case 2: title = str
                case 3: summary = str
                case 5: cascadeId = str
                default: break
                }
            default:
                return VoiceTaskReport(eventType: eventType, title: title, summary: summary, stepCount: stepCount, cascadeId: cascadeId)
            }
        }
        return VoiceTaskReport(
            eventType: eventType,
            title: title,
            summary: summary,
            stepCount: stepCount,
            cascadeId: cascadeId
        )
    }

    public static func formatVoiceTaskReportSpeech(_ report: VoiceTaskReport) -> String {
        let lead: String
        switch report.eventType.lowercased() {
        case "completed":
            lead = String(localized: "任务已完成")
        case "failed":
            lead = String(localized: "执行失败")
        case "action":
            lead = String(localized: "需要用户审批")
        case "proceed":
            lead = String(localized: "方案已就绪，请审批")
        default:
            return ""
        }
        let cleanTitle = report.title.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanSummary = report.summary.trimmingCharacters(in: .whitespacesAndNewlines)
        let isCJK = (AppUILanguage.current == .zhHans || AppUILanguage.current == .zhHant || AppUILanguage.current == .ja)
        let sep = isCJK ? "，" : ". "
        var parts = [lead]
        if !cleanTitle.isEmpty && !cleanSummary.localizedCaseInsensitiveContains(cleanTitle) {
            parts.append(cleanTitle)
        }
        if !cleanSummary.isEmpty {
            parts.append(cleanSummary)
        }
        return parts.joined(separator: sep)
    }

    private static func extractFirstStringField(_ data: Data) -> String? {
        let bytes = [UInt8](data)
        var offset = 0
        while offset < bytes.count {
            guard let tag = readVarint(bytes, offset: &offset) else { break }
            let field = Int(tag >> 3)
            let wt = Int(tag & 0x07)
            switch wt {
            case 0:
                _ = readVarint(bytes, offset: &offset)
            case 1:
                guard bytes.count - offset >= 8 else { return nil }
                offset += 8
            case 5:
                guard bytes.count - offset >= 4 else { return nil }
                offset += 4
            case 2:
                guard let lenU64 = readVarint(bytes, offset: &offset),
                      let len = Int(exactly: lenU64),
                      len >= 0,
                      len <= bytes.count - offset else { return nil }
                if field == 1 {
                    return String(data: Data(bytes[offset..<(offset + len)]), encoding: .utf8)
                }
                offset += len
            default:
                return nil
            }
        }
        return nil
    }

    private static func readVarint(_ bytes: [UInt8], offset: inout Int) -> UInt64? {
        var result: UInt64 = 0
        var shift: UInt64 = 0
        while offset < bytes.count {
            let b = bytes[offset]
            offset += 1
            result |= UInt64(b & 0x7F) << shift
            if (b & 0x80) == 0 {
                return result
            }
            shift += 7
            if shift >= 64 { return nil }
        }
        return nil
    }
}

extension Notification.Name {
    public static let voiceAskQuestionProgress = Notification.Name("antigravity.voiceAskQuestionProgress")
}
