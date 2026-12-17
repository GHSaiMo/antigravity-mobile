import Foundation
import UIKit

extension DemoGateway {
    static func buildDemoConversationsPartA(now: Date) -> (
        c17CmdApproval: Conversation,
        c01Upload: Conversation,
        c10Turns: Conversation,
        c11Workflow: Conversation,
        c12Swarm: Conversation,
        c02Login500: Conversation,
        c03Migration: Conversation,
        c04Sales: Conversation
    ) {
        func ago(minutes m: Double) -> Date { now.addingTimeInterval(-m * 60) }
        func isoAgo(minutes m: Double) -> String { Self.iso(ago(minutes: m)) }

        // MARK: - 17 Authentic Antigravity Conversations

        // 1. Pinned Command Approval (triggers Lock Screen Live Activity & Dynamic Island Allow/Deny buttons!)
        let c17CmdApproval = Conversation(
            id: "demo-0017-cmd-approval",
            title: Self.t("生产集群灰度发布与缓存清理", "正式叢集金絲雀發布與快取清理", "Canary rollout & Redis TTL cleanup", "本番カナリア配信とRedisキャッシュ掃除", "Canary dağıtım ve Redis TTL temizliği", vi: "Triển khai canary & dọn dẹp Redis TTL", ko: "카나리 배포 및 Redis TTL 정리", ptBR: "Rollout canário e limpeza de TTL do Redis", ru: "Канареечный релиз и очистка Redis TTL", es: "Despliegue canario y limpieza Redis TTL", de: "Canary-Rollout & Redis-TTL-Bereinigung", fr: "Déploiement canari et nettoyage Redis TTL", id: "Rollout canary & pembersihan Redis TTL", th: "ปล่อยเวอร์ชัน Canary และล้างแคช Redis TTL", it: "Rollout canary e pulizia TTL Redis", pl: "Wdrożenie canary i czyszczenie Redis TTL", ar: "إطلاق تدريجي وتنظيف ذاكرة Redis TTL", uk: "Канарковий реліз та очищення Redis TTL", he: "פריסת Canary וניקוי Redis TTL", ms: "Pelancaran Canary & Pembersihan Redis TTL"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待审批", "等待審批", "Needs Approval", "承認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c17-u0",
                    step: 0,
                    text: Self.t("先帮我检查生产 Redis `v1:session:tmp:*` 过期键数量，确认无活跃会话误伤后，再执行灰度清理与网关热重载。", "先幫我檢查正式環境 Redis `v1:session:tmp:*` 過期鍵數量，確認未誤傷活躍工作階段後，再執行金絲雀清理與閘道熱重載。", "Dry-run expired `v1:session:tmp:*` keys in production Redis first; once verified safe, run the cleanup and zero-downtime gateway reload.", "本番 Redis の `v1:session:tmp:*` 期限切れキー件数を先にドライラン確認して。稼働中セッションに影響がないと確認できたら掃除と無停止リロードを実行して。", "Önce üretim Redis'te süresi dolmuş `v1:session:tmp:*` anahtarlarını salt okunur kontrol et; aktif oturumların etkilenmediğini doğrulayınca temizliği ve kesintisiz gateway yeniden yüklemesini çalıştır."),
                    timestamp: isoAgo(minutes: 6)
                ),
                Self.toolMsg(
                    id: "c17-t1",
                    step: 1,
                    tools: ["read_file", "run_command"],
                    thinking: Self.t("先读取 scripts/prod_cleanup.sh 确认只匹配 TTL 已过期前缀，再跑只读 --dry-run 核验命中键数与预计释放内存。", "先讀取 scripts/prod_cleanup.sh 確認僅匹配 TTL 已過期前綴，再執行唯讀 --dry-run 核驗命中鍵數與預計釋放記憶體。", "Inspecting scripts/prod_cleanup.sh to verify strict TTL prefix filtering before running a read-only --dry-run scan.", "`scripts/prod_cleanup.sh` のフィルタ条件を確認した上で、読み取り専用の `--dry-run` スキャンを実行します。", "Salt okunur --dry-run taramasından önce yalnızca süresi dolmuş TTL öneklerinin eşleştiğini doğrulamak için scripts/prod_cleanup.sh inceleniyor."),
                    thinkingDuration: "5.2s",
                    toolDetails: [
                        ["name": "read_file", "summary": "scripts/prod_cleanup.sh (L1-L78)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "bash scripts/prod_cleanup.sh --dry-run --prefix 'v1:session:tmp:*'", "status": "done", "duration": "1.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c17-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        只读预检已完成，确认零活跃会话受影响：

                        | 检查项 | 预检结果 | 影响 |
                        | --- | ---: | :---: |
                        | 过期键 | **14,218** | 🟢 零活跃 |
                        | 释放内存 | **412 MB** | 🟢 -18.4% |
                        | 网关重载 | `SIGHUP` | 🟢 零断连 |

                        接下来需要执行带写入与重载权限的生产脚本，请确认是否放行。
                        """,
                        """
                        唯讀預先檢查已完成，確認零活躍工作階段受影響：

                        | 檢查項目 | 預檢結果 | 影響 |
                        | --- | ---: | :---: |
                        | 過期鍵 | **14,218** | 🟢 零活躍 |
                        | 釋放記憶體 | **412 MB** | 🟢 -18.4% |
                        | 閘道重載 | `SIGHUP` | 🟢 零中斷 |

                        接下來需要執行具寫入與重載權限的正式腳本，請確認是否核准。
                        """,
                        """
                        Read-only preflight passed with zero active sessions affected:

                        | Check | Result | Impact |
                        | --- | ---: | :---: |
                        | Expired keys | **14,218** | 🟢 Safe |
                        | Freeable RAM | **412 MB** | 🟢 -18.4% |
                        | Reload | `SIGHUP` | 🟢 0 drops |

                        Ready to run the production cleanup & reload command — approve below or directly from your Lock Screen / Dynamic Island.
                        """,
                        """
                        読み取り専用の事前チェックが完了しました。稼働中セッションへの影響はありません：

                        | 項目 | 確認結果 | 影響 |
                        | --- | ---: | :---: |
                        | 期限切れキー | **14,218件** | 🟢 安全 |
                        | 解放メモリ | **412 MB** | 🟢 -18.4% |
                        | 再読込 | `SIGHUP` | 🟢 無停止 |

                        本番クリーンアップとリロードの実行許可をお願いします（ロック画面・Dynamic Island からもワンタップ承認可能です）。
                        """,
                        """
                        Salt okunur ön kontrol başarıyla geçti; aktif oturumlar etkilenmiyor:

                        | Kontrol | Sonuç | Etki |
                        | --- | ---: | :---: |
                        | Süresi dolan | **14.218** | 🟢 Güvenli |
                        | Açılacak RAM | **412 MB** | 🟢 -%18,4 |
                        | Yeniden yükle | `SIGHUP` | 🟢 0 kopma |

                        Üretim temizlik ve yeniden yükleme komutunu çalıştırmaya hazır — aşağıdan ya da doğrudan Kilit Ekranı / Dynamic Island'dan onaylayabilirsiniz.
                        """
                    ),
                    timestamp: isoAgo(minutes: 1)
                )
            ],
            pendingInteraction: [
                "type": "run_command",
                "trajectoryId": "demo-0017-cmd-approval",
                "stepIndex": 2,
                "title": Self.t("请求执行生产终端命令", "請求執行正式環境終端機指令", "Run Production Command", "本番ターミナルコマンドの実行承認", "Üretim Terminal Komutunu Çalıştır"),
                "target": "bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway",
                "action": "run_command",
                "description": Self.t("将清理 14,218 个已过期 Redis 键并发送 SIGHUP 平滑重载网关配置。", "將清理 14,218 個已過期 Redis 鍵並傳送 SIGHUP 平滑重載閘道設定。", "Deletes 14,218 expired Redis keys and sends SIGHUP for zero-downtime gateway reload.", "期限切れ Redis キー 14,218 件を削除し、SIGHUP で無停止リロードを実行します。", "Süresi dolmuş 14.218 Redis anahtarını siler ve kesintisiz gateway yeniden yüklemesi için SIGHUP gönderir."),
                "options": [
                    ["id": "1", "text": Self.t("允许本次执行", "允許本次執行", "Allow Once", "今回のみ許可", "Bir Kez İzin Ver")],
                    ["id": "2", "text": Self.t("本会话始终允许", "本對話一律允許", "Always Allow in Session", "この会話で常に許可", "Bu Oturumda Her Zaman İzin Ver")],
                    ["id": "5", "text": Self.t("拒绝执行", "拒絕執行", "Deny", "実行を拒否", "Reddet"), "isDeny": true]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 1),
            unread: false,
            pinned: true,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 6),
            contextMeter: Self.meter(used: 118_400, maxTokens: 512_000, tps: 136.8, ttft: 5.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 2. Pinned Streaming Attachment Upload + Running Task + Queued Message (Multigravity)
        let c01Upload = Conversation(
            id: "demo-0001-upload",
            title: Self.t("附件流式上传与 SHA-256 校验", "附件串流上傳與 SHA-256 驗證", "Streaming attachment upload & SHA-256", "添付ファイルのストリーム送信とSHA-256検証", "Akışlı ek yükleme ve SHA-256 doğrulama", vi: "Tải lên tệp đính kèm dạng luồng & kiểm tra SHA-256", ko: "첨부 파일 스트리밍 업로드 및 SHA-256 검증", ptBR: "Envio de anexo em streaming e SHA-256", ru: "Потоковая загрузка файлов и SHA-256", es: "Carga de adjuntos en streaming y SHA-256", de: "Streaming-Anhang-Upload & SHA-256", fr: "Envoi en streaming des pièces jointes et SHA-256", id: "Unggah lampiran streaming & verifikasi SHA-256", th: "อัปโหลดไฟล์แนบแบบสตรีมและตรวจ SHA-256", it: "Upload allegati in streaming e SHA-256", pl: "Strumieniowe wysyłanie załączników i SHA-256", ar: "رفع المرفقات المتدفق والتحقق بـ SHA-256", uk: "Потокове завантаження вкладень і SHA-256", he: "העלאת קבצים מצורפים בהזרמה ואימות SHA-256", ms: "Muat Naik Lampiran Strim & SHA-256"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c01-u0",
                    step: 0,
                    text: Self.t("帮我把移动端大文件附件上传接到本地网关 `Inbox`，落盘按 SHA-256 短 ID 去重，顺手把网关单测也跑一下。", "幫我把行動端大型附件上傳接到本機閘道 `Inbox`，寫入磁碟時按 SHA-256 短 ID 去重，順便把閘道單元測試也跑一下。", "Wire mobile attachment uploads into the local gateway `Inbox` with SHA-256 short-ID deduplication, and run the gateway upload test suite.", "モバイル側の添付ファイル送信をローカルゲートウェイの `Inbox` につないで、SHA-256 短縮 ID で重複排除しつつゲートウェイの単体テストも回して。", "Mobil ek yüklemelerini SHA-256 kısa kimlik tekilleştirmesiyle yerel gateway `Inbox` klasörüne bağla ve gateway yükleme test paketini çalıştır."),
                    timestamp: isoAgo(minutes: 9)
                ),
                Self.stepPlanMsg(
                    id: "c01-sp0",
                    step: 1,
                    items: [
                        ["key": "s1", "title": Self.t("检查网关与 iOS 附件上传协议", "檢查閘道與 iOS 附件上傳協定", "Inspect gateway & iOS upload handlers", "ゲートウェイと iOS 添付処理を調査", "Gateway ve iOS yükleme işleyicilerini incele"), "status": "done"],
                        ["key": "s2", "title": Self.t("接入 io.TeeReader 流式 SHA-256 去重", "接入 io.TeeReader 串流 SHA-256 去重", "Wire streaming io.TeeReader SHA-256 dedup", "ストリーム SHA-256 重複排除を実装", "Akışlı io.TeeReader SHA-256 tekilleştirmesini bağla"), "status": "done"],
                        ["key": "s3", "title": Self.t("适配 iOS 并发直传与引用路径注入", "支援 iOS 並行直傳與引用路徑注入", "Adapt iOS concurrent upload & link injection", "iOS 並列送信と参照リンク挿入に対応", "iOS eşzamanlı yükleme ve yol bağlantısı eklemeyi uyarla"), "status": "done"],
                        ["key": "s4", "title": Self.t("运行网关附件上传单元测试", "執行閘道附件上傳單元測試", "Run gateway attachment upload unit tests", "添付アップロード単体テストを実行", "Gateway ek yükleme birim testlerini çalıştır"), "status": "done"]
                    ]
                ),
                Self.toolMsg(
                    id: "c01-t1",
                    step: 1,
                    tools: ["read_file", "edit_file", "run_command"],
                    thinking: Self.t("读取 internal/gateway/attachments.go 和 iOS APIClient+Attachments.swift，改用流式 io.TeeReader 计算 SHA-256 避免大 PDF 占内存。", "讀取 internal/gateway/attachments.go 與 iOS APIClient+Attachments.swift，改用串流 io.TeeReader 計算 SHA-256 避免大 PDF 佔用記憶體。", "Reading gateway & iOS attachment handlers; switching to streaming io.TeeReader SHA-256 hashing so >50MB PDFs never spike RAM.", "ゲートウェイと iOS の添付処理を確認し、大容量 PDF でもメモリを圧迫しないストリーム SHA-256 計算に変更します。", "Gateway ve iOS ek işleyicileri okunuyor; >50MB PDF'lerin RAM sıçraması yapmaması için akışlı io.TeeReader SHA-256 özetlemeye geçiliyor."),
                    thinkingDuration: "6.4s",
                    toolDetails: [
                        ["name": "read_file", "summary": "internal/gateway/attachments.go (L1-L140)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "internal/gateway/attachments.go (+46/-8)", "status": "done", "duration": "0.6s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "ios/Multigravity/Services/APIClient+Attachments.swift (+19/-5)", "status": "done", "duration": "0.4s", "stepIndex": 1],
                        ["name": "run_command", "summary": "go test -v ./internal/gateway -run TestAttachmentUpload", "status": "running", "duration": "24s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c01-a2",
                    step: 2,
                    model: "gemini-4-neon-xhigh",
                    modelName: "Gemini 4 Neon (XHigh)",
                    text: Self.t(
                        """
                        已完成前后两端流式附件上传与 SHA-256 去重：

                        1. **网关接收端点 (`POST /api/v1/attachments`)**：通过 `io.TeeReader` 边落盘边计算 8 位 SHA-256 短 ID，写入 `Inbox/2026-11/`，突破云端 20MB 限制。
                        2. **iOS 并发上传与路径注入**：支持相册、PDF、本地文件直传，自动写入引用行：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **后台测试运行中**：正在执行 `go test -v ./internal/gateway -run TestAttachmentUpload`，可点顶部任务条查看实时日志。
                        """,
                        """
                        已完成前後兩端串流附件上傳與 SHA-256 去重：

                        1. **閘道接收端點 (`POST /api/v1/attachments`)**：透過 `io.TeeReader` 邊寫入磁碟邊計算 8 碼 SHA-256 短 ID，儲存至 `Inbox/2026-11/`，突破雲端 20MB 限制。
                        2. **iOS 並行上傳與路徑注入**：支援相簿、PDF、本機檔案直傳，自動寫入引用連結：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **背景測試執行中**：正在執行 `go test -v ./internal/gateway -run TestAttachmentUpload`，可點按頂部任務條檢視即時日誌。
                        """,
                        """
                        Implemented end-to-end streaming uploads with SHA-256 deduplication:

                        1. **Gateway Endpoint (`POST /api/v1/attachments`)**: Streams via `io.TeeReader` to compute an 8-char SHA-256 ID while writing to `Inbox/2026-11/`, bypassing cloud 20MB caps.
                        2. **iOS Composer Integration**: Uploads Photos, PDFs, and Files directly over local LAN/Tailscale and injects clean local path links:
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **Tests Running**: `go test -v ./internal/gateway -run TestAttachmentUpload` is active — tap the live task bar above to tail stdout.
                        """,
                        """
                        フロント・バックエンド双方のストリーム添付アップロードと SHA-256 重複排除を実装しました：

                        1. **ゲートウェイ API（`POST /api/v1/attachments`）**：`io.TeeReader` で書き込みと同時に 8 桁 SHA-256 短縮 ID を計算し `Inbox/2026-11/` へ保存（クラウド 20MB 制限なし）。
                        2. **iOS 直結アップロード**：写真・大容量 PDF・ファイルをローカル直結で送信し、参照パスを自動挿入：
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **単体テスト実行中**：現在 `go test -v ./internal/gateway -run TestAttachmentUpload` が稼働中です。上部タスクバーからライブログを確認できます。
                        """,
                        """
                        SHA-256 tekilleştirmeli uçtan uca akışlı ek yükleme tamamlandı:

                        1. **Gateway Uç Noktası (`POST /api/v1/attachments`)**: `io.TeeReader` üzerinden akışla diske yazarken 8 karakterli SHA-256 kimliği hesaplayıp `Inbox/2026-11/` altına kaydeder; bulut 20MB sınırını aşar.
                        2. **iOS Doğrudan Yükleme**: Fotoğraflar, PDF'ler ve dosyalar yerel LAN/Tailscale üzerinden doğrudan yüklenir ve temiz yerel yol bağlantıları otomatik eklenir:
                           ```markdown
                           - [sales_q3.csv](/Users/demo/Multigravity/Inbox/2026-11/9f2a4c1b-sales_q3.csv) (1.8 KB)
                           ```
                        3. **Testler Çalışıyor**: `go test -v ./internal/gateway -run TestAttachmentUpload` aktif — canlı çıktıyı izlemek için yukarıdaki görev çubuğuna dokunun.
                        """
                    ),
                    timestamp: isoAgo(minutes: 2)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [
                [
                    "id": "task-demo-upload-build",
                    "stepIndex": 1,
                    "commandLine": "go test -v ./internal/gateway -run TestAttachmentUpload",
                    "toolName": "run_command",
                    "toolSummary": Self.t("运行网关附件上传单测", "執行閘道附件上傳單元測試", "Run gateway attachment upload tests", "ゲートウェイ添付アップロード単体テストを実行", "Gateway ek yükleme birim testlerini çalıştır"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 2),
                    "isDaemon": false
                ]
            ],
            queuedMessages: [
                [
                    "id": "queue-demo-1",
                    "text": Self.t("测试通过后，再帮我把超过 100MB 时的分块提示和 HTTP 413 响应体补齐。", "測試通過後，再幫我把超過 100MB 時的分塊提示與 HTTP 413 回應內容補齊。", "Once tests pass, also add chunked upload hints and HTTP 413 payload details for >100MB files.", "テスト通過後、100MB 超え時のチャンク案内と HTTP 413 レスポンス仕様も追記して。", "Testler geçtikten sonra 100MB üzeri dosyalar için parçalı yükleme ipuçlarını ve HTTP 413 yanıt gövdesini de ekle."),
                    "createdAt": isoAgo(minutes: 1)
                ]
            ],
            lastModified: ago(minutes: 2),
            unread: false,
            pinned: true,
            modelId: "gemini-4-neon-xhigh",
            modelName: "Gemini 4 Neon (XHigh)",
            startedAt: isoAgo(minutes: 9),
            contextMeter: Self.meter(used: 186_400, maxTokens: 512_000, tps: 132.9, ttft: 7.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "feat/attachment-inbox",
                ahead: 2,
                modifiedCount: 2,
                prTitle: "feat(attachments): streaming SHA-256 inbox uploads without 20MB cap",
                prNumber: 421,
                prState: "OPEN"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/internal/gateway/attachments.go",
                    fileName: "internal/gateway/attachments.go",
                    actionType: "MODIFY",
                    additions: 46,
                    deletions: 8,
                    diffLines: [
                        ("UNCHANGED", "func handleUploadAttachment(w http.ResponseWriter, r *http.Request) {"),
                        ("DELETE", "    name := r.URL.Query().Get(\"name\")"),
                        ("INSERT", "    name := firstNonEmpty(r.Header.Get(\"X-File-Name\"), r.URL.Query().Get(\"name\"))"),
                        ("INSERT", "    id := shortSHA256Stream(r.Body, tmpFile)[:8]"),
                        ("INSERT", "    dest := filepath.Join(inboxDir, fmt.Sprintf(\"%s-%s\", id, sanitizeName(name)))"),
                        ("UNCHANGED", "    writeJSON(w, http.StatusOK, result)")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/APIClient+Attachments.swift",
                    fileName: "ios/Multigravity/Services/APIClient+Attachments.swift",
                    actionType: "MODIFY",
                    additions: 19,
                    deletions: 5,
                    diffLines: [
                        ("UNCHANGED", "req.setValue(encodedName, forHTTPHeaderField: \"X-File-Name\")"),
                        ("INSERT", "req.setValue(AttachmentRules.mimeType(for: url), forHTTPHeaderField: \"Content-Type\")"),
                        ("INSERT", "return try JSONDecoder().decode(UploadedAttachment.self, from: data)")
                    ]
                )
            ],
            chapters: [
                ["startStepIndex": 0, "endStepIndexExclusive": 2, "title": Self.t("附件流式落盘与去重设计", "附件串流寫入與去重設計", "Streaming Inbox & SHA-256 Design", "ストリーム保存とSHA-256重複排除", "Akışlı Inbox ve SHA-256 Tasarımı"), "generatedAt": isoAgo(minutes: 5)],
                ["startStepIndex": 2, "endStepIndexExclusive": 3, "title": Self.t("网关与 iOS 端实现及单测", "閘道與 iOS 端實作及單元測試", "Gateway + iOS Impl & Tests", "ゲートウェイ・iOS実装とテスト", "Gateway + iOS Uygulama ve Testler"), "generatedAt": isoAgo(minutes: 2)]
            ]
        )

        // 3. Multi-turn Refactor + Chapters TOC + TurnOutline + Changes + PR #412
        let c10Turns = Conversation(
            id: "demo-0010-turns",
            title: Self.t("移动端网络重试与断线重连优化", "行動端網路重試與斷線重連優化", "Mobile retry backoff & SSE reconnect", "モバイル通信リトライとSSE即時再接続", "Mobil yeniden deneme ve SSE yeniden bağlanma", vi: "Thử lại mạng di động & kết nối lại SSE", ko: "모바일 재시도 백오프 및 SSE 재연결", ptBR: "Backoff móvel e reconexão SSE", ru: "Повторы сети и переподключение SSE", es: "Reintentos móviles y reconexión SSE", de: "Mobiles Retry-Backoff & SSE-Reconnect", fr: "Reconnexion SSE et backoff mobile", id: "Retry backoff seluler & sambung ulang SSE", th: "ปรับปรุง retry เครือข่ายและต่อ SSE อัตโนมัติ", it: "Retry backoff mobile e riconnessione SSE", pl: "Mobilny retry backoff i ponowne połączenie SSE", ar: "تحسين إعادة المحاولة وإعادة اتصال SSE", uk: "Мобільний backoff повторів і перепідключення SSE", he: "אופטימיזציית ניסיונות חוזרים וחיבור מחדש ב-SSE", ms: "Undur Cuba Semula Mudah Alih & Sambung Semula SSE"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("24秒", "24秒", "24s", "24秒", "24 sn"),
            messages: [
                Self.userMsg(id: "c10-u0", step: 0, text: Self.t("帮我排查一下 `APIClient` 弱网和切 Wi-Fi/5G 时的重试与重连逻辑，看看有哪些隐患。", "幫我檢查一下 `APIClient` 在弱網與切換 Wi-Fi/5G 時的重試與重連邏輯，看看有哪些隱患。", "Audit `APIClient` retry and Wi-Fi/5G handoff reconnect behavior for reliability gaps.", "弱回線や Wi-Fi / 5G 切替時の `APIClient` リトライ・再接続処理に問題がないか調査して。", "Zayıf ağ ve Wi-Fi/5G geçişlerinde `APIClient` yeniden deneme ve yeniden bağlanma davranışındaki güvenilirlik açıklarını incele."), timestamp: isoAgo(minutes: 45)),
                Self.toolMsg(
                    id: "c10-t1",
                    step: 1,
                    tools: ["grep_search", "read_file"],
                    thinking: Self.t("检索所有重试循环和 WebSocket/SSE 重连退避计时器，确认是否存在非幂等 POST 重放。", "搜尋所有重試迴圈與 WebSocket/SSE 重連退避計時器，確認是否存在非冪等 POST 重送。", "Searching retry loops and stream reconnect timers to check for non-idempotent POST replays.", "リトライ処理とストリーム再接続タイマーを検索し、非冪等な POST の再送有無を確認します。", "Eşgüçlü olmayan POST tekrar gönderimleri olup olmadığını kontrol etmek için yeniden deneme döngüleri ve akış zamanlayıcıları taranıyor."),
                    thinkingDuration: "4.1s",
                    toolDetails: [
                        ["name": "grep_search", "summary": "retry|reconnect in ios/Multigravity/Services/", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "read_file", "summary": "Services/StreamWatcher.swift (L1-L160)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c10-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        排查 `Services/APIClient*.swift` 后定位到 3 个核心问题：

                        1. **401 / 502 重试未区分幂等方法**，超时后的 `POST` 发送请求会被重复提交。
                        2. **SSE 断线重连写死 3 秒延迟**，地铁切 5G 或回局域网恢复体感偏慢。
                        3. **大附件预览未复用内存缓存**，每次退出重进都会重新拉流。
                        """,
                        """
                        檢視 `Services/APIClient*.swift` 後定位到 3 個核心問題：

                        1. **401 / 502 重試未區分冪等方法**，逾時後的 `POST` 傳送請求會被重複提交。
                        2. **SSE 斷線重連寫死 3 秒延遲**，搭捷運切換 5G 或回到區域網路時恢復體感偏慢。
                        3. **大附件預覽未重複使用記憶體快取**，每次關閉重開都會重新拉取串流。
                        """,
                        """
                        Found 3 reliability gaps across `Services/APIClient*.swift`:

                        1. **Non-idempotent retries on 401/502**: timed-out `POST` mutations were retried automatically.
                        2. **Fixed 3s SSE reconnect timer**: sluggish recovery when handing off between Wi-Fi and 5G.
                        3. **Uncached attachment previews**: large artifacts re-downloaded on every sheet reopen.
                        """,
                        """
                        `Services/APIClient*.swift` を調査し、3 つの信頼性課題を特定しました：

                        1. **401 / 502 リトライで冪等性を未判定**：タイムアウトした `POST` 更新系も自動再送されてしまいます。
                        2. **SSE 再接続が 3 秒固定**：Wi-Fi ⇔ 5G 切替時の復帰がワンテンポ遅れます。
                        3. **大型添付プレビューのキャッシュ未実装**：シートを開くたびに再取得が発生しています。
                        """,
                        """
                        `Services/APIClient*.swift` dosyalarında 3 temel güvenilirlik açığı tespit edildi:

                        1. **401/502 hatalarında eşgüçlü olmayan yeniden denemeler**: Zaman aşımına uğrayan `POST` yazma istekleri otomatik olarak tekrar gönderiliyordu.
                        2. **Sabit 3 sn SSE yeniden bağlanma zamanlayıcısı**: Wi-Fi ve 5G arası geçişlerde toparlanma hissedilir şekilde gecikiyordu.
                        3. **Önbelleksiz ek önizlemeleri**: Büyük çıktılar her açılışta ağdan yeniden indiriliyordu.
                        """
                    ),
                    timestamp: isoAgo(minutes: 44)
                ),
                Self.userMsg(id: "c10-u3", step: 3, text: Self.t("按指数退避 + 仅对 GET 幂等请求重试来改第 1 点，第 2 点接入 NWPathMonitor 立即重连，第 3 点加 64MB LRU 缓存。", "第 1 點改為指數退避且僅針對 GET 冪等請求重試，第 2 點接入 NWPathMonitor 立即重連，第 3 點加上 64MB LRU 快取。", "Use exponential backoff on idempotent GETs for #1, NWPathMonitor instant reconnect for #2, and a 64MB LRU cache for #3.", "1 は冪等な GET のみ指数バックオフ、2 は NWPathMonitor で即時再接続、3 は 64MB の LRU キャッシュを入れて進めて。", "1. madde için yalnızca eşgüçlü GET'lerde üstel geri çekilme, 2. madde için NWPathMonitor ile anında yeniden bağlanma, 3. madde için de 64MB LRU önbellek uygula."), timestamp: isoAgo(minutes: 39)),
                Self.toolMsg(
                    id: "c10-t4",
                    step: 4,
                    tools: ["write_file", "edit_file", "run_command"],
                    thinking: Self.t("新建 RetryPolicy.swift 严格限定 GET/HEAD，更新 StreamWatcher 监听 NWPathMonitor，并在 mac99 远端执行无头 xcodebuild 校验。", "新建 RetryPolicy.swift 嚴格限定 GET/HEAD，更新 StreamWatcher 監聽 NWPathMonitor，並在 mac99 遠端執行無頭 xcodebuild 驗證。", "Creating RetryPolicy.swift scoped to GET/HEAD, wiring NWPathMonitor in StreamWatcher, and verifying headless xcodebuild.", "GET/HEAD 限定の RetryPolicy.swift を作成し、StreamWatcher へ NWPathMonitor を組み込んでビルド検証します。", "GET/HEAD ile sınırlı RetryPolicy.swift oluşturuluyor, StreamWatcher içine NWPathMonitor bağlanıyor ve başsız xcodebuild ile doğrulanıyor."),
                    thinkingDuration: "5.8s",
                    toolDetails: [
                        ["name": "write_file", "summary": "ios/Multigravity/Services/RetryPolicy.swift (+42)", "status": "done", "duration": "0.3s", "stepIndex": 4],
                        ["name": "edit_file", "summary": "ios/Multigravity/Services/StreamWatcher.swift (+24/-9)", "status": "done", "duration": "0.4s", "stepIndex": 4],
                        ["name": "run_command", "summary": "ssh mac99 xcodebuild -scheme Multigravity build", "status": "done", "duration": "14.2s", "stepIndex": 4]
                    ]
                ),
                Self.agentMsg(
                    id: "c10-a5",
                    step: 5,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成改造并通过编译校验：

                        - `RetryPolicy.swift`：仅对 `GET` / `HEAD` 启用 `0.4s -> 0.8s -> 1.6s` 退避，`POST` 绝不自动重发。
                        - `StreamWatcher.swift`：监听 `NWPathMonitor` 网络切换，接口恢复后立即重连。
                        - `PreviewCache.swift`：接入 64MB `NSCache` 预览缓存。
                        """,
                        """
                        已完成改造並通過編譯驗證：

                        - `RetryPolicy.swift`：僅對 `GET` / `HEAD` 啟用 `0.4s -> 0.8s -> 1.6s` 退避，`POST` 絕不自動重送。
                        - `StreamWatcher.swift`：監聽 `NWPathMonitor` 網路切換，介面恢復後立即重連。
                        - `PreviewCache.swift`：接入 64MB `NSCache` 預覽快取。
                        """,
                        """
                        Implemented all three fixes and verified a clean build:

                        - `RetryPolicy.swift`: `0.4s -> 0.8s -> 1.6s` backoff strictly scoped to `GET` / `HEAD`.
                        - `StreamWatcher.swift`: `NWPathMonitor` triggers instant reconnect on interface handoff.
                        - `PreviewCache.swift`: Added 64MB `NSCache` artifact buffer.
                        """,
                        """
                        3 点の改修とビルド検証を完了しました：

                        - `RetryPolicy.swift`：`GET` / `HEAD` に限定して `0.4s -> 0.8s -> 1.6s` の指数バックオフを適用（`POST` は再送なし）。
                        - `StreamWatcher.swift`：`NWPathMonitor` で回線切替を検知し、SSE を即時再接続。
                        - `PreviewCache.swift`：64MB 上限の `NSCache` プレビューキャッシュを追加。
                        """,
                        """
                        Üç düzeltmenin tamamı uygulandı ve temiz derleme doğrulandı:

                        - `RetryPolicy.swift`: Yalnızca `GET` / `HEAD` için `0.4s -> 0.8s -> 1.6s` üstel geri çekilme eklendi; `POST` asla otomatik tekrarlanmaz.
                        - `StreamWatcher.swift`: `NWPathMonitor` ağ arayüzü değiştiğinde SSE akışını anında yeniden bağlar.
                        - `PreviewCache.swift`: 64MB sınırına sahip `NSCache` önizleme önbelleği eklendi.
                        """
                    ),
                    timestamp: isoAgo(minutes: 37)
                ),
                Self.userMsg(id: "c10-u6", step: 6, text: Self.t("再确认一下后台切回前台时，如果网关暂时不可达会不会连弹重复 Toast？", "再確認一下從背景切回前景時，如果閘道暫時無法連線會不會連續彈出重複 Toast？", "Double-check foreground resume won't spam duplicate error toasts if the gateway is unreachable.", "バックグラウンドから復帰したとき、ゲートウェイ未接続でも重複トーストが出ないか確認して。", "Uygulama arka plandan öne dönerken gateway geçici olarak ulaşılamazsa art arda tekrarlayan hata Toast'ları çıkmadığını da kontrol et."), timestamp: isoAgo(minutes: 31)),
                Self.agentMsg(
                    id: "c10-a7",
                    step: 7,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t("已加上 8 秒防抖窗口与 `lastErrorSignature` 去重，短时间内同一网关断连最多提示 1 次。本轮改动已合并至 PR `#412`。", "已加上 8 秒防抖視窗與 `lastErrorSignature` 去重，短時間內同一閘道中斷連線最多提示 1 次。本輪改動已合併至 PR `#412`。", "Added an 8s debounce window with `lastErrorSignature` deduplication so repeated failures surface at most once. Changes are merged in PR `#412`.", "8 秒のデバウンス窓と `lastErrorSignature` 重複排除を追加したため、短時間の連続切断でも通知は 1 回のみ表示されます。変更は PR `#412` にマージ済みです。", "8 saniyelik debounce penceresi ve `lastErrorSignature` tekilleştirmesi eklendi; aynı gateway kopması kısa sürede en fazla 1 kez bildirilir. Değişiklikler PR `#412` içinde birleştirildi."),
                    timestamp: isoAgo(minutes: 29)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 12),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 45),
            contextMeter: Self.meter(used: 238_400, maxTokens: 512_000, tps: 141.6, ttft: 4.9),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "refactor/api-retry-backoff",
                ahead: 0,
                modifiedCount: 3,
                prTitle: "refactor(ios): exponential backoff retry + NWPathMonitor stream recovery",
                prNumber: 412,
                prState: "MERGED"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/RetryPolicy.swift",
                    fileName: "ios/Multigravity/Services/RetryPolicy.swift",
                    actionType: "CREATE",
                    additions: 42,
                    deletions: 0,
                    diffLines: [
                        ("INSERT", "struct RetryPolicy {"),
                        ("INSERT", "    static func delay(forAttempt attempt: Int) -> TimeInterval {"),
                        ("INSERT", "        min(0.4 * pow(2.0, Double(attempt)), 3.2)"),
                        ("INSERT", "    }"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/StreamWatcher.swift",
                    fileName: "ios/Multigravity/Services/StreamWatcher.swift",
                    actionType: "MODIFY",
                    additions: 24,
                    deletions: 9,
                    diffLines: [
                        ("DELETE", "try? await Task.sleep(nanoseconds: 3_000_000_000)"),
                        ("INSERT", "pathMonitor.pathUpdateHandler = { [weak self] path in"),
                        ("INSERT", "    if path.status == .satisfied { self?.reconnectImmediately() }"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Services/PreviewCache.swift",
                    fileName: "ios/Multigravity/Services/PreviewCache.swift",
                    actionType: "MODIFY",
                    additions: 18,
                    deletions: 4,
                    diffLines: [
                        ("INSERT", "cache.totalCostLimit = 64 * 1024 * 1024"),
                        ("UNCHANGED", "return cache.object(forKey: key as NSString)")
                    ]
                )
            ],
            chapters: [
                ["startStepIndex": 0, "endStepIndexExclusive": 3, "title": Self.t("诊断重试与缓存痛点", "診斷重試與快取痛點", "Diagnose Retry & Cache Gaps", "リトライ＆キャッシュ課題の診断", "Yeniden Deneme ve Önbellek Teşhisi"), "generatedAt": isoAgo(minutes: 40)],
                ["startStepIndex": 3, "endStepIndexExclusive": 6, "title": Self.t("退避策略与 NWPathMonitor", "退避策略與 NWPathMonitor", "Backoff & NWPathMonitor", "指数バックオフと回線監視", "Üstel Geri Çekilme ve NWPathMonitor"), "generatedAt": isoAgo(minutes: 34)],
                ["startStepIndex": 6, "endStepIndexExclusive": 8, "title": Self.t("前台恢复防抖去重", "前景恢復防抖去重", "Foreground Toast Debounce", "復帰時トースト重複排除", "Ön Plan Bildirim Tekilleştirme"), "generatedAt": isoAgo(minutes: 28)]
            ]
        )

        // 4. Dynamic Workflow + Clickable Subagents
        let c11Workflow = Conversation(
            id: "demo-0011-workflow",
            title: Self.t("风控引擎发布前并行质量门禁", "風控引擎發布前並行品質把關", "Risk engine pre-release quality gates", "リスクエンジン本番前並列品質ゲート", "Risk motoru sürüm öncesi kalite kapıları", vi: "Kiểm định phát hành hệ thống rủi ro", ko: "리스크 엔진 출시 전 병렬 품질 게이트", ptBR: "Validação pré-release do Motor de Risco", ru: "Предрелизные проверки движка рисков", es: "Control de calidad previo del Motor de Riesgo", de: "Vorab-Qualitätsprüfung Risiko-Engine", fr: "Contrôles qualité pré-version du moteur de risque", id: "Gerbang kualitas pra-rilis mesin risiko", th: "ตรวจคุณภาพแบบขนานก่อนปล่อยระบบความเสี่ยง", it: "Controlli qualità pre-rilascio motore di rischio", pl: "Bramki jakości przed wydaniem silnika ryzyka", ar: "بوابات جودة ما قبل الإصدار لمحرك المخاطر", uk: "Паралельні ворота якості перед релізом рушія ризиків", he: "שערי איכות מקביליים לפני שחרור מנוע הסיכונים", ms: "Pintu Kualiti Prapelancaran Enjin Risiko"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c11-u0",
                    step: 0,
                    text: Self.t("/workflow 并发跑一轮风控引擎发布前质量门禁：安全审计、P99 压测分析，以及自动补全边界单测。", "/workflow 並行跑一輪風控引擎發布前品質把關：安全稽核、P99 壓測分析，以及自動補齊邊界單元測試。", "/workflow Run pre-release quality gates on risk-engine in parallel: security audit, P99 profiling, and unit-test coverage.", "/workflow リリース前の品質ゲートをリスクエンジンで並列実行して：セキュリティ監査・P99 負荷解析・境界単体テストの自動補完。", "/workflow risk-engine üzerinde sürüm öncesi kalite kapılarını paralel çalıştır: güvenlik denetimi, P99 profilleme ve birim test kapsamı tamamlama."),
                    timestamp: isoAgo(minutes: 26),
                    slashCommands: [["name": "workflow", "description": Self.t("动态编排多阶段子代理流水线", "動態編排多階段子代理管線", "Orchestrate staged subagent pipelines", "複数段階のサブエージェントパイプラインを動的編成", "Çok aşamalı subagent iş akışı hatlarını dinamik orkestre eder")]]
                ),
                Message(
                    id: "c11-wf-1",
                    type: "workflow",
                    text: "",
                    toolCount: 1,
                    toolNames: ["run_workflow"],
                    stepIndex: 1,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    timestamp: isoAgo(minutes: 25),
                    workflow: [
                        "description": Self.t("发版前并行门禁流水线：安全扫描 + 压测定位 -> 单测补全", "發布前並行品質管線：安全掃描 + 壓測定位 -> 單元測試補齊", "Pre-release parallel gate: security + profiling -> test authoring", "リリース前並列ゲート：セキュリティ監査＋負荷解析 → 単体テスト補完", "Sürüm öncesi paralel kapı: güvenlik + profilleme -> test yazımı"),
                        "scriptPath": "scripts/quality_gate_workflow.py",
                        "phases": [
                            [
                                "name": Self.t("Phase 1 · 深度审计与性能采样", "Phase 1 · 深度稽核與效能採樣", "Phase 1 · Security Audit & Profiling", "Phase 1 · セキュリティ監査＆性能プロファイリング", "Aşama 1 · Güvenlik Denetimi ve Profilleme"),
                                "status": "done",
                                "logs": [
                                    Self.t("[security-auditor] 参数化 SQL 与 RBAC 鉴权校验通过", "[security-auditor] 參數化 SQL 與 RBAC 權限驗證通過", "[security-auditor] Parameterized SQL & RBAC checks passed", "[security-auditor] パラメータ化 SQL と RBAC 認可チェック通過", "[security-auditor] Parametreli SQL ve RBAC kontrolleri geçti"),
                                    Self.t("[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS", "[perf-profiler] EvaluateRiskBatch P99 = 18.4ms @ 500 QPS")
                                ],
                                "subagents": [
                                    [
                                        "conversationId": "demo-subagent-audit-1",
                                        "role": Self.t("安全审计：SQL 注入与越权", "安全稽核：SQL 注入與越權", "Security: SQL Injection & AuthZ", "セキュリティ監査：SQLi ＆ 認可", "Güvenlik: SQL Injection ve Yetkilendirme"),
                                        "typeName": "security-auditor",
                                        "modelTier": "pro",
                                        "status": "done",
                                        "stepCount": 3
                                    ],
                                    [
                                        "conversationId": "demo-subagent-perf-2",
                                        "role": Self.t("压测定位：P99 延迟火焰图", "壓測定位：P99 延遲火焰圖", "Profiling: P99 Flamegraph", "負荷解析：P99 フレームグラフ", "Profilleme: P99 Flamegraph"),
                                        "typeName": "perf-profiler",
                                        "modelTier": "flash",
                                        "status": "done",
                                        "stepCount": 3
                                    ]
                                ]
                            ],
                            [
                                "name": Self.t("Phase 2 · 回归单测自动补全", "Phase 2 · 迴歸單元測試自動補齊", "Phase 2 · Automated Test Coverage", "Phase 2 · 回帰単体テスト自動補完", "Aşama 2 · Otomatik Test Kapsamı"),
                                "status": "running",
                                "logs": [
                                    Self.t("[test-author] 正在写入 rule_eval_test.go 并运行 go test -race...", "[test-author] 正在寫入 rule_eval_test.go 並執行 go test -race...", "[test-author] Writing rule_eval_test.go and running go test -race...", "[test-author] rule_eval_test.go を作成し go test -race を実行中...", "[test-author] rule_eval_test.go yazılıyor ve go test -race çalıştırılıyor...")
                                ],
                                "subagents": [
                                    [
                                        "conversationId": "demo-subagent-live-3",
                                        "role": Self.t("生成表驱动边界单测并运行 -race", "生成表格驅動邊界單元測試並執行 -race", "Write table-driven tests & run -race", "テーブル駆動テスト生成＆ -race 実行", "Tablo tabanlı testler yaz ve -race çalıştır"),
                                        "typeName": "test-author",
                                        "modelTier": "inherit",
                                        "status": "running",
                                        "stepCount": 3
                                    ]
                                ]
                            ]
                        ],
                        "logs": [
                            Self.t("Phase 1 完成（2/2 子代理通过），正在推进 Phase 2...", "Phase 1 完成（2/2 子代理通過），正在推進 Phase 2...", "Phase 1 completed (2/2 passed); running Phase 2...", "Phase 1 完了（2/2 サブエージェント通過）、Phase 2 を進行中...", "Aşama 1 tamamlandı (2/2 geçti); Aşama 2 çalışıyor...")
                        ],
                        "status": "running",
                        "duration": Self.t("进行中 · 25秒", "進行中 · 25秒", "Running · 25s", "実行中 · 25秒", "Çalışıyor · 25 sn", vi: "25 giây", ko: "25초", ptBR: "25s", ru: "25с", es: "25s", de: "25s", fr: "25s", id: "25 dtk", th: "25 วิ", it: "25s", pl: "25s", ar: "25s", uk: "25с", he: "25s", ms: "25s")
                    ]
                ),
                Self.subagentMsg(
                    id: "c11-s2",
                    step: 2,
                    conversationId: "demo-subagent-audit-1",
                    role: Self.t("安全审计专员", "安全稽核專員", "Security Auditor", "セキュリティ監査担当", "Güvenlik Denetçisi"),
                    typeName: "security-auditor",
                    prompt: Self.t("检查 handlers/rule_eval.go 与 repo/score_store.go 的参数绑定与越权风险", "檢查 handlers/rule_eval.go 與 repo/score_store.go 的參數繫結與越權風險", "Inspect SQL parameter binding and AuthZ checks in handlers/rule_eval.go & repo/score_store.go", "handlers/rule_eval.go と repo/score_store.go の SQL パラメータバインドと認可漏れを検査", "handlers/rule_eval.go ve repo/score_store.go içindeki SQL parametre bağlama ve yetkilendirme kontrollerini incele"),
                    modelTier: "pro",
                    status: "completed",
                    stepCount: 3
                ),
                Self.subagentMsg(
                    id: "c11-s3",
                    step: 3,
                    conversationId: "demo-subagent-perf-2",
                    role: Self.t("性能压测专家", "效能壓測專家", "Perf Profiler", "性能プロファイラ", "Performans Profilleyicisi"),
                    typeName: "perf-profiler",
                    prompt: Self.t("分析 EvaluateRiskBatch 在 500 QPS 下的 CPU 热点与 GC 停顿", "分析 EvaluateRiskBatch 在 500 QPS 下的 CPU 熱點與 GC 停頓", "Profile EvaluateRiskBatch CPU hotspots & GC pauses at 500 QPS", "500 QPS 時の EvaluateRiskBatch の CPU ホットスポットと GC 停止時間を計測", "500 QPS altında EvaluateRiskBatch CPU sıcak noktalarını ve GC duraklamalarını profille"),
                    modelTier: "flash",
                    status: "completed",
                    stepCount: 3
                ),
                Self.subagentMsg(
                    id: "c11-s4",
                    step: 4,
                    conversationId: "demo-subagent-live-3",
                    role: Self.t("自动化测试工程师", "自動化測試工程師", "Test Engineer", "テスト自動化エンジニア", "Test Otomasyon Mühendisi"),
                    typeName: "test-author",
                    prompt: Self.t("根据发现的问题补全 rule_eval_test.go 并跑通并发检查", "根據發現的問題補齊 rule_eval_test.go 並通過並行檢查", "Extend rule_eval_test.go and verify with race detector", "指摘内容をもとに rule_eval_test.go を拡充しレース検出テストを実行", "rule_eval_test.go dosyasını genişlet ve yarış dedektörü ile doğrula"),
                    modelTier: "inherit",
                    status: "running",
                    stepCount: 3
                ),
                Self.agentMsg(
                    id: "c11-a5",
                    step: 5,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    text: Self.t("Phase 1 两个并行子代理已完成分析并汇总了根因，点按上方任意子代理条目即可查看完整上下文；Phase 2 正在补齐表驱动单测并运行 `-race` 验证。", "Phase 1 兩名並行子代理已完成分析並彙整根因，點按上方任意子代理項目即可檢視完整上下文；Phase 2 正在補齊表格驅動單元測試並執行 `-race` 驗證。", "Phase 1 parallel subagents finished and reported root causes — tap any subagent row above to inspect its full transcript. Phase 2 is authoring table-driven tests and running `-race`.", "Phase 1 の並列サブエージェント 2 名が解析と原因特定を完了しました（上の各行をタップすると個別ログを確認できます）。現在 Phase 2 でテーブル駆動テスト追加と `-race` 検証を実行中です。", "Aşama 1 paralel subagent'ları analizi tamamlayıp kök nedenleri bildirdi — tam konuşma kaydını görmek için yukarıdaki herhangi bir subagent satırına dokunun. Aşama 2 şu anda tablo tabanlı testleri yazıp `-race` doğrulaması çalıştırıyor."),
                    timestamp: isoAgo(minutes: 21)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 15),
            unread: false,
            pinned: false,
            modelId: "gemini-pro-orchestrator-neon",
            modelName: "Orchestrator (Neon)",
            startedAt: isoAgo(minutes: 26),
            contextMeter: Self.meter(used: 164_200, maxTokens: 512_000, tps: 134.8, ttft: 5.4),
            swarm: nil,
            subagents: [
                [
                    "conversationId": "demo-subagent-audit-1",
                    "typeName": "security-auditor",
                    "role": Self.t("安全审计专员", "安全稽核專員", "Security Auditor", "セキュリティ監査担当", "Güvenlik Denetçisi"),
                    "prompt": Self.t("检查参数绑定与越权", "檢查參數繫結與越權", "Check parameter binding & AuthZ", "パラメータバインド＆認可チェック", "Parametre bağlama ve yetkilendirme kontrolü"),
                    "modelTier": "pro",
                    "stepIndex": 2,
                    "status": "completed",
                    "stepCount": 3,
                    "title": Self.t("安全扫描：SQL 注入与越权", "安全掃描：SQL 注入與越權", "Security Scan: SQL Injection & AuthZ", "セキュリティスキャン：SQLi ＆ 認可検証", "Güvenlik Taraması: SQL Injection ve Yetkilendirme", vi: "Quét bảo mật: SQL Injection & AuthZ", ko: "보안 스캔: SQL 인젝션 및 권한 검증", ptBR: "Varredura: SQL Injection e AuthZ", ru: "Проверка: SQL-инъекции и AuthZ", es: "Escaneo: SQL Injection y AuthZ", de: "Sicherheitsscan: SQLi & AuthZ", fr: "Audit sécurité : SQLi & AuthZ", id: "Pindai Keamanan: SQLi & AuthZ", th: "สแกนความปลอดภัย: SQLi และ AuthZ", it: "Scansione sicurezza: SQLi e AuthZ", pl: "Skan bezpieczeństwa: SQLi i AuthZ", ar: "فحص الأمان: SQL Injection وAuthZ", uk: "Сканування безпеки: SQL Injection та AuthZ", he: "סריקת אבטחה: SQL Injection ו-AuthZ", ms: "Imbasan Keselamatan: SQL Injection & AuthZ")
                ],
                [
                    "conversationId": "demo-subagent-perf-2",
                    "typeName": "perf-profiler",
                    "role": Self.t("性能压测专家", "效能壓測專家", "Perf Profiler", "性能プロファイラ", "Performans Profilleyicisi"),
                    "prompt": Self.t("分析 500 QPS 火焰图", "分析 500 QPS 火焰圖", "Profile 500 QPS flamegraph", "500 QPS フレームグラフ解析", "500 QPS flamegraph profilleme"),
                    "modelTier": "flash",
                    "stepIndex": 3,
                    "status": "completed",
                    "stepCount": 3,
                    "title": Self.t("压测分析：P99 延迟定位", "壓測分析：P99 延遲定位", "Load Profile: P99 Latency Hotspots", "負荷解析：P99 レイテンシ特定", "Yük Profili: P99 Gecikme Darboğazları", vi: "Đo tải: Điểm nghẽn độ trễ P99", ko: "부하 분석: P99 지연 병목 추적", ptBR: "Perfil de carga: gargalos P99", ru: "Нагрузка: узкие места P99", es: "Carga: cuellos de botella P99", de: "Lastprofil: P99-Latenz-Hotspots", fr: "Charge : pics de latence P99", id: "Profil Beban: Bottleneck Latensi P99", th: "วิเคราะห์โหลด: จุดคอขวด P99", it: "Carico: picchi di latenza P99", pl: "Obciążenie: wąskie gardła P99", ar: "تحليل الحمل: بؤر زمن استجابة P99", uk: "Аналіз навантаження: вузькі місця затримки P99", he: "ניתוח עומסים: צווארי בקבוק בשיהוי P99", ms: "Profil Beban: Titik Panas Kependaman P99")
                ],
                [
                    "conversationId": "demo-subagent-live-3",
                    "typeName": "test-author",
                    "role": Self.t("自动化测试工程师", "自動化測試工程師", "Test Engineer", "テスト自動化エンジニア", "Test Otomasyon Mühendisi"),
                    "prompt": Self.t("补全边界单测", "補齊邊界單元測試", "Write edge-case tests", "境界値単体テスト補完", "Uç durum testlerini yaz"),
                    "modelTier": "inherit",
                    "stepIndex": 4,
                    "status": "running",
                    "stepCount": 3,
                    "title": Self.t("边界单测自动补全", "邊界單元測試自動補齊", "Edge-Case Unit Test Authoring", "境界値ユニットテスト自動補完", "Uç Durum Birim Testi Yazımı", vi: "Tự động viết unit test biên", ko: "경계값 단위 테스트 자동 작성", ptBR: "Testes unitários de casos de borda", ru: "Юнит-тесты для крайних случаев", es: "Pruebas unitarias de casos límite", de: "Unit-Tests für Grenzfälle", fr: "Tests unitaires des cas limites", id: "Penulisan Unit Test Kasus Tepi", th: "เขียน Unit Test กรณีขอบเขตอัตโนมัติ", it: "Test unitari per casi limite", pl: "Testy jednostkowe przypadków brzegowych", ar: "كتابة اختبارات الوحدة للحالات الحدية", uk: "Юніт-тести для граничних випадків", he: "כתיבת בדיקות יחידה למקרי קצה", ms: "Penulisan Ujian Unit Kes Sempadan")
                ]
            ],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 5. Active Swarm 4-Tab Collaboration (/teamwork — activates SwarmBannerView + Hive Pixel Bees!)
        let c12Swarm = Conversation(
            id: "demo-0012-swarm",
            title: Self.t("离线草稿冲突三路合并", "離線草稿衝突三路合併", "Offline draft 3-way conflict merge", "オフライン下書きの3-way競合マージ", "Çevrimdışı taslak 3 yönlü çakışma birleştirme", vi: "Hợp nhất xung đột 3 chiều cho bản nháp ngoại tuyến", ko: "오프라인 임시 저장 3-way 충돌 병합", ptBR: "Mesclagem de conflito de 3 vias do rascunho offline", ru: "Трёхстороннее слияние офлайн-черновика", es: "Fusión de 3 vías para borradores sin conexión", de: "3-Wege-Merge für Offline-Entwürfe", fr: "Fusion 3 voies des brouillons hors ligne", id: "Gabung konflik 3 arah draf offline", th: "ผสานความขัดแย้งฉบับร่างออฟไลน์แบบ 3 ทาง", it: "Merge a 3 vie per bozze offline", pl: "Trójstronne scalanie konfliktów szkiców offline", ar: "دمج ثلاثي لتعارضات المسودة دون اتصال", uk: "Тристороннє злиття конфліктів офлайн-чернетки", he: "מיזוג תלת-כיווני לקונפליקטים בטיוטה לא מקוונת", ms: "Gabungan 3 Hala Konflik Draf Luar Talian"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c12-u0",
                    step: 0,
                    text: Self.t("/teamwork 组建小队并行推进「离线草稿冲突合并」：后端加 CAS 乐观锁、iOS 补三路合并提示条、独立验证并发边界，所有进展同步到 Swarm 公告板。", "/teamwork 組建小隊並行推進「離線草稿衝突合併」：後端加入 CAS 樂觀鎖、iOS 補齊三路合併提示條、獨立驗證並行邊界，所有進展同步到 Swarm 公告板。", "/teamwork Spin up a swarm for offline draft 3-way conflict merging: Go CAS versioning, iOS merge banner, and independent race verification on the shared board.", "/teamwork 「オフライン下書き 3-way 競合マージ」をスウォーム並列開発して：Go 楽観ロック、iOS マージバナー、並行競合テストを共有ボード連携で進めて。", "/teamwork Çevrimdışı taslak 3 yönlü çakışma birleştirme için bir Swarm ekibi kur: Go CAS sürümleme, iOS birleştirme çubuğu ve paylaşımlı panoda bağımsız yarış doğrulaması."),
                    timestamp: isoAgo(minutes: 18),
                    slashCommands: [["name": "teamwork", "description": Self.t("组建多代理协同团队与共享公告板", "組建多代理協同團隊與共享公告板", "Coordinate multiple agents via shared board", "共有ボードで複数エージェントを並列協調", "Paylaşımlı pano üzerinden birden fazla agent'ı koordine eder")]]
                ),
                Self.toolMsg(
                    id: "c12-t1",
                    step: 1,
                    tools: ["swarm", "post_message", "read_board"],
                    thinking: Self.t("按模块边界拆分 3 名并行 Worker：@backend 负责 Go 乐观锁，@ios-ui 负责 SwiftUI 三路合并，@verifier 负责交叉审校与 -race 验证。", "按模組邊界拆分 3 名並行 Worker：@backend 負責 Go 樂觀鎖，@ios-ui 負責 SwiftUI 三路合併，@verifier 負責交叉審查與 -race 驗證。", "Splitting work across 3 isolated workers: @backend (Go CAS), @ios-ui (SwiftUI 3-way merge), and @verifier (cross-review & -race).", "責務を 3 名のワーカーに分割します：@backend（Go 楽観ロック）、@ios-ui（SwiftUI マージ UI）、@verifier（相互レビュー＆レース検証）。", "İş 3 izole worker'a bölünüyor: @backend (Go CAS), @ios-ui (SwiftUI 3 yönlü birleştirme) ve @verifier (çapraz inceleme ve -race)."),
                    thinkingDuration: "5.7s",
                    toolDetails: [
                        ["name": "swarm", "summary": "add backend (gemini-4-neon-high, share)", "status": "done", "duration": "0.8s", "stepIndex": 1],
                        ["name": "swarm", "summary": "add ios-ui (claude-opus-5-5-high, share)", "status": "done", "duration": "0.7s", "stepIndex": 1],
                        ["name": "swarm", "summary": "add verifier (gemini-4-hydrogen-high, inherit)", "status": "done", "duration": "0.6s", "stepIndex": 1],
                        ["name": "read_board", "summary": "seq 1..6 (4 active members)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c12-a2",
                    step: 2,
                    model: "gemini-pro-orchestrator-neon",
                    modelName: "Orchestrator (Neon)",
                    text: Self.t(
                        """
                        已组建 **4-Agent Swarm 协同小队**，各成员正在独立 worktree 并行推进：

                        - **`@backend`（Gemini 4 Neon · High）**：已完成 `/api/v1/drafts` 的 `version` CAS 校验与 `409 Conflict` 快照响应，正在补齐并发压测。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：正在打磨 `DraftStore.mergeRemote` 三路合并与断连草稿本地持久化，确保未发长文零丢失。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：已审校网关补丁，等待 iOS 编译通过后合流终验 PR `#418`。

                        顶部蜂群状态栏实时同步各成员状态，点按即可展开蜂巢视图、依赖星图与共享公告板。
                        """,
                        """
                        已組建 **4-Agent Swarm 協同小隊**，各成員正在獨立 worktree 並行推進：

                        - **`@backend`（Gemini 4 Neon · High）**：已完成 `/api/v1/drafts` 的 `version` CAS 驗證與 `409 Conflict` 快照回應，正在補齊並行壓測。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：正在優化 `DraftStore.mergeRemote` 三路合併與斷線草稿本機持久化，確保未傳送長文零遺失。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：已審查閘道補丁，等待 iOS 編譯通過後匯合終驗 PR `#418`。

                        頂部蜂群狀態列即時同步各成員狀態，點按即可展開蜂巢檢視、依賴星圖與共享公告板。
                        """,
                        """
                        Spun up a **4-agent Swarm** working in isolated worktrees on the shared board:

                        - **`@backend` (Gemini 4 Neon · High)**: Landed `/api/v1/drafts` optimistic `version` CAS & `409 Conflict` snapshots; finalizing race stress tests.
                        - **`@ios-ui` (Claude Opus 5.5 · High)**: Wiring `DraftStore.mergeRemote` 3-way merge & local persistence so unsent drafts never drop on reconnect.
                        - **`@verifier` (Gemini 4 Hydrogen · High)**: Approved the Go patch; standing by to run cross-platform verification for PR `#418`.

                        Tap the live Swarm banner above to inspect the Hive bees, dependency graph, and live message board.
                        """,
                        """
                        **4 名の Swarm チーム**を独立ワークツリーで起動し、共有ボード上で並列進行中です：

                        - **`@backend`（Gemini 4 Neon · High）**：`/api/v1/drafts` の `version` 楽観ロックと `409 Conflict` スナップショット返却を実装済み。並行ストレステスト実行中。
                        - **`@ios-ui`（Claude Opus 5.5 · High）**：`DraftStore.mergeRemote` の 3-way マージと未送信下書きのローカル永続化を仕上げ中。
                        - **`@verifier`（Gemini 4 Hydrogen · High）**：Go パッチをレビュー承認済み。iOS ビルド通過後に PR `#418` を最終検証します。

                        上部のスウォームバナーをタップすると、ハイブ稼働状況・依存グラフ・共有ボードをリアルタイムで確認できます。
                        """,
                        """
                        Paylaşımlı panoda izole worktree'lerde çalışan **4 Agent'lı Swarm** ekibi kuruldu:

                        - **`@backend` (Gemini 4 Neon · High)**: `/api/v1/drafts` için iyimser `version` CAS ve `409 Conflict` anlık görüntü desteğini tamamladı; yarış stres testlerini bitiriyor.
                        - **`@ios-ui` (Claude Opus 5.5 · High)**: Gönderilmemiş uzun taslakların bağlantı kopmalarında kaybolmaması için `DraftStore.mergeRemote` 3 yönlü birleştirme ve yerel kalıcılık üzerinde çalışıyor.
                        - **`@verifier` (Gemini 4 Hydrogen · High)**: Go yamasını onayladı; PR `#418` için çapraz platform nihai doğrulamaya hazır bekliyor.

                        Kovan görünümünü, bağımlılık grafiğini ve canlı mesaj panosunu görmek için yukarıdaki Swarm çubuğuna dokunun.
                        """
                    ),
                    timestamp: isoAgo(minutes: 3)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 3),
            unread: false,
            pinned: false,
            modelId: "gemini-pro-orchestrator-neon",
            modelName: "Orchestrator (Neon)",
            startedAt: isoAgo(minutes: 18),
            contextMeter: Self.meter(used: 194_800, maxTokens: 512_000, tps: 139.4, ttft: 6.1),
            swarm: Self.initialSwarmSnapshot(minutesAgo: 3),
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: Self.demoGitState(
                branch: "feat/swarm-draft-merge",
                ahead: 3,
                modifiedCount: 2,
                prTitle: "feat(drafts): optimistic concurrency merge for mobile offline drafts",
                prNumber: 418,
                prState: "OPEN"
            ),
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/ios/Multigravity/Models/DraftStore.swift",
                    fileName: "ios/Multigravity/Models/DraftStore.swift",
                    actionType: "MODIFY",
                    additions: 31,
                    deletions: 7,
                    diffLines: [
                        ("INSERT", "func mergeRemote(_ remote: DraftSnapshot, local: DraftSnapshot) -> DraftMergeResult {"),
                        ("INSERT", "    if remote.version <= local.baseVersion { return .keepLocal(local) }"),
                        ("INSERT", "    return .conflict(local: local, server: remote)"),
                        ("INSERT", "}")
                    ]
                ),
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/internal/proxy/drafts_cas.go",
                    fileName: "internal/proxy/drafts_cas.go",
                    actionType: "CREATE",
                    additions: 58,
                    deletions: 0,
                    diffLines: [
                        ("INSERT", "if req.BaseVersion < current.Version {"),
                        ("INSERT", "    writeJSON(w, http.StatusConflict, current)"),
                        ("INSERT", "    return"),
                        ("INSERT", "}")
                    ]
                )
            ],
            chapters: []
        )

        // 6. Error & Retry Recovery
        let c02Login500 = Conversation(
            id: "demo-0002-login-500",
            title: Self.t("登录接口 500 错误排查", "登入 API 500 錯誤查修", "Auth login 500 incident triage", "ログインAPI 500エラー調査", "Giriş API 500 hata analizi", vi: "Điều tra lỗi 500 API đăng nhập", ko: "로그인 API 500 오류 원인 분석", ptBR: "Triagem do erro 500 no login", ru: "Разбор ошибки 500 при входе", es: "Diagnóstico de error 500 en login", de: "Login-API 500 Fehleranalyse", fr: "Diagnostic erreur 500 à la connexion", id: "Analisis error 500 API login", th: "วิเคราะห์ข้อผิดพลาด 500 ของ API ล็อกอิน", it: "Diagnosi errore 500 API login", pl: "Diagnostyka błędu 500 API logowania", ar: "تشخيص خطأ 500 لواجهة تسجيل الدخول", uk: "Діагностика помилки 500 в API входу", he: "אבחון שגיאת 500 ב-API ההתחברות", ms: "Diagnosis Ralat 500 API Log Masuk"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_ERROR",
            duration: Self.t("7秒", "7秒", "7s", "7秒", "7 sn"),
            messages: [
                Self.userMsg(
                    id: "c02-u0",
                    step: 0,
                    text: Self.t("线上 `/api/v2/auth/login` 在高峰期偶发 HTTP 500，日志里报错 `context deadline exceeded` 和 `pq: sorry, too many clients already`，帮我查下连接池配置。", "線上 `/api/v2/auth/login` 在尖峰時段偶發 HTTP 500，日誌報錯 `context deadline exceeded` 與 `pq: sorry, too many clients already`，幫我查一下連線池設定。", "Production `/api/v2/auth/login` intermittently returns HTTP 500 with `context deadline exceeded` and `pq: sorry, too many clients already`. Check pool config.", "本番の `/api/v2/auth/login` でピーク時に HTTP 500 が断続発生中。ログに `context deadline exceeded` と `pq: sorry, too many clients already` が出てるのでコネクションプール設定を調べて。", "Üretimdeki `/api/v2/auth/login` uç noktası yoğun saatlerde aralıklı HTTP 500 dönüyor; günlüklerde `context deadline exceeded` ve `pq: sorry, too many clients already` hataları var. Bağlantı havuzu yapılandırmasını kontrol et."),
                    timestamp: isoAgo(minutes: 28)
                ),
                Self.toolMsg(
                    id: "c02-t1",
                    step: 1,
                    tools: ["grep_search", "read_file", "call_mcp_tool"],
                    thinking: Self.t("检索 session_store 初始化参数并通过 postgres-prod MCP 探测当前连接上限。", "搜尋 session_store 初始化參數並透過 postgres-prod MCP 探測目前連線上限。", "Checking session_store pool initialization and probing staging Postgres max_connections via MCP.", "session_store のプール設定を検索し、postgres-prod MCP で最大接続数を確認します。", "session_store havuz başlatma parametreleri inceleniyor ve MCP üzerinden staging Postgres max_connections değeri sorgulanıyor."),
                    thinkingDuration: "3.9s",
                    toolDetails: [
                        ["name": "grep_search", "summary": "SetMaxOpenConns|create_pool in internal/auth/", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "read_file", "summary": "internal/auth/session_store.go (L18-L64)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "postgres-prod: query (SHOW max_connections)", "status": "error", "duration": "5.0s", "stepIndex": 1]
                    ]
                ),
                Self.errorMsg(
                    id: "c02-e2",
                    step: 2,
                    text: Self.t("连接远程风控测试库执行 `SHOW max_connections` 超时（已重试 3/3 次）：Postgres 连接池瞬时占满导致探针握手失败，你可以点击下方 **继续 (Continue)** 让我按本地代码分析完成修复补丁。", "連線遠端風控測試資料庫執行 `SHOW max_connections` 逾時（已重試 3/3 次）：Postgres 連線池瞬時佔滿導致探針握手失敗，你可以點擊下方 **繼續 (Continue)** 讓我依據本機程式碼分析完成修復補丁。", "Timed out connecting to remote staging DB for `SHOW max_connections` (3/3 retries): pool saturation blocked health probes. Tap **Continue** below to apply the local pool fix.", "ステージング DB への `SHOW max_connections` 実行がタイムアウトしました（リトライ 3/3 回）：Postgres 接続プール飽和でヘルスプローブがブロックされています。下の **Continue** をタップするとローカルのコード解析ベースで修正パッチを適用します。", "Uzak staging veritabanında `SHOW max_connections` çalıştırılırken zaman aşımı oluştu (3/3 deneme): havuz doluluğu sağlık sondalarını engelledi. Yerel kod analizine göre havuz düzeltme yamasını uygulamak için aşağıdaki **Devam Et** düğmesine dokunun."),
                    attempts: 3,
                    max: 3,
                    errorKind: "network_timeout",
                    isOverflow: false
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 21),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 28),
            contextMeter: Self.meter(used: 62_400, maxTokens: 200_000, tps: 68.2, ttft: 3.7),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 7. Interactive Multi-Question ask_question
        let c03Migration = Conversation(
            id: "demo-0003-migration",
            title: Self.t("订单表无锁复合索引迁移评审", "訂單資料表無鎖複合索引遷移評審", "Zero-downtime orders index migration", "ordersテーブル無停止複合インデックス移行", "Kesintisiz sipariş tablosu bileşik indeks geçişi", vi: "Di chuyển chỉ mục bảng đơn hàng không gián đoạn", ko: "무중단 주문 테이블 인덱스 마이그레이션", ptBR: "Migração sem inatividade de índice de pedidos", ru: "Миграция индекса заказов без простоя", es: "Migración sin cortes de índice de pedidos", de: "Zero-Downtime-Indexmigration für Bestellungen", fr: "Migration d'index commandes sans coupure", id: "Migrasi indeks tabel pesanan tanpa downtime", th: "ย้ายดัชนีตารางคำสั่งซื้อแบบไม่หยุดระบบ", it: "Migrazione indice ordini senza downtime", pl: "Bezzastojowa migracja indeksu zamówień", ar: "مراجعة ترحيل فهرس الطلبات دون توقف", uk: "Огляд міграції індексу замовлень без простою", he: "סקירת מיגרציית אינדקס הזמנות ללא השבתה", ms: "Semakan Migrasi Indeks Pesanan Tanpa Masa Henti"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待确认", "等待確認", "Needs Input", "確認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c03-u0",
                    step: 0,
                    text: Self.t("`orders` 表目前有 1.8 亿行，要在生产环境加上 `(created_at DESC, status)` 复合索引并迁移历史状态，帮我评估停机窗口和回滚方案。", "`orders` 資料表目前有 1.8 億筆資料，要在正式環境加上 `(created_at DESC, status)` 複合索引並遷移歷史狀態，幫我評估停機視窗與回滾方案。", "The `orders` table has 180M rows. Plan a zero-downtime migration adding `(created_at DESC, status)` plus rollback safeguards.", "`orders` テーブルが 1.8 億行あります。本番無停止で `(created_at DESC, status)` 複合インデックスを追加し履歴ステータスもバックフィルしたい。ダウンタイムとロールバック方針を評価して。", "`orders` tablosunda 180 milyon satır var. `(created_at DESC, status)` bileşik indeksini kesintisiz ekleyecek geçiş planını ve geri alma güvencelerini hazırla."),
                    timestamp: isoAgo(minutes: 33)
                ),
                Self.toolMsg(
                    id: "c03-t1",
                    step: 1,
                    tools: ["read_file", "call_mcp_tool", "ask_question"],
                    thinking: Self.t("检查已有迁移脚本版本与当前索引分布，确认无锁建索引与历史回填并发度需与用户拍板。", "檢查現有遷移腳本版本與目前索引分布，確認無鎖建索引與歷史回填並行度需先與使用者確認。", "Inspecting existing migration history and index cardinality; preparing 3 rollout decisions for confirmation.", "既存マイグレーション履歴とインデックス構成を確認し、本番適用方針の 3 点をユーザーに確認します。", "Mevcut geçiş geçmişi ve indeks kardinalitesi inceleniyor; onayınız için 3 yayın kararı hazırlanıyor."),
                    thinkingDuration: "4.8s",
                    toolDetails: [
                        ["name": "read_file", "summary": "migrations/0018_orders_status.sql", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "postgres-prod: describe_table (orders)", "status": "done", "duration": "0.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c03-a2",
                    step: 2,
                    model: "gemini-4-carbon-high",
                    modelName: "Gemini 4 Carbon (High)",
                    text: Self.t("我已梳理好建索引与状态回填方案，在生成最终生产 SQL 之前，需要你确认 3 个上线策略（支持多选和底部补充说明）：", "我已整理好建立索引與狀態回填方案，在生成最終正式環境 SQL 之前，需要你確認 3 項上線策略（支援複選與底部補充說明）：", "I prepared the indexing and backfill strategy. Please confirm 3 rollout choices below before I generate the final production SQL:", "インデックス作成とバックフィル計画を整理しました。最終的な本番 SQL を生成する前に、以下の 3 つのリリース方針を確認してください（複数選択・自由記述に対応）：", "İndeksleme ve geçmiş veri doldurma stratejisini hazırladım. Nihai üretim SQL'ini üretmeden önce aşağıdaki 3 geçiş seçeneğini onaylayın:"),
                    timestamp: isoAgo(minutes: 31)
                )
            ],
            pendingInteraction: [
                "type": "ask_question",
                "trajectoryId": "demo-0003-migration",
                "stepIndex": 2,
                "title": Self.t("确认生产数据库迁移策略", "確認正式資料庫遷移策略", "Confirm Production Migration Strategy", "本番 DB マイグレーション方針の確認", "Üretim Veritabanı Geçiş Stratejisini Onayla"),
                "description": Self.t("请逐项选择线上执行的并发控制与回滚方式", "請逐項選擇線上執行的並行控制與回滾方式", "Select concurrency limits and rollback safeguards", "同時実行制御とロールバック保護ポリシーを選択してください", "Eşzamanlılık sınırlarını ve geri alma güvencelerini seçin"),
                "questions": [
                    [
                        "question": Self.t("第 1 题（单选）：主表 1.8 亿行建议采用哪种方式创建索引？", "第 1 題（單選）：主資料表 1.8 億筆資料建議採用哪種方式建立索引？", "Question 1 (Single): How should we create the index on 180M rows?", "質問 1（単一選択）：1.8 億行テーブルのインデックス作成方式はどれにしますか？", "Soru 1 (Tekli): 180 milyon satırlık ana tabloda indeks nasıl oluşturulmalı?"),
                        "isMultiSelect": false,
                        "defaultOptionId": "q1-concurrent",
                        "hasWriteIn": true,
                        "writeInLabel": Self.t("其他指定窗口时间", "其他指定維護時段", "Custom maintenance window", "その他のメンテナンス時間帯を指定", "Özel bakım penceresi"),
                        "writeInPlaceholder": Self.t("例如：凌晨 03:00 执行并限流...", "例如：凌晨 03:00 執行並限速...", "e.g. Run at 03:00 UTC with rate limit...", "例：深夜 03:00 JST にレート制限付きで実行...", "Örn. 03:00 TRT'de hız limitiyle çalıştır..."),
                        "options": [
                            ["id": "q1-concurrent", "text": Self.t("CREATE INDEX CONCURRENTLY 无锁并发建索引（推荐）", "CREATE INDEX CONCURRENTLY 無鎖並行建立索引（推薦）", "CREATE INDEX CONCURRENTLY (Recommended)", "CREATE INDEX CONCURRENTLY 無停止並列作成（推奨）", "CREATE INDEX CONCURRENTLY ile kilitsiz (Önerilen)")],
                            ["id": "q1-shadow", "text": Self.t("gh-ost 影子表双写切换", "gh-ost 影子資料表雙寫切換", "Shadow-table swap via gh-ost", "gh-ost シャドウテーブル切替", "gh-ost ile gölge tablo değişimi")],
                            ["id": "q1-window", "text": Self.t("申请凌晨低峰期只读窗口快速构建", "申請凌晨離峰時段唯讀視窗快速建置", "Schedule off-peak read-only window", "深夜低負荷帯の読み取り専用ウィンドウで高速構築", "Gece düşük trafikte salt okunur pencere planla")]
                        ]
                    ],
                    [
                        "question": Self.t("第 2 题（多选）：回滚与发布前检查需要包含哪些安全守卫？", "第 2 題（複選）：回滾與發布前檢查需要包含哪些安全防護？", "Question 2 (Multi): Which pre-flight & rollback safeguards should be included?", "質問 2（複数選択）：リリース前チェックとロールバック保護に何を含めますか？", "Soru 2 (Çoklu): Yayın öncesi ve geri alma güvenceleri neleri kapsamalı?"),
                        "isMultiSelect": true,
                        "options": [
                            ["id": "q2-snapshot", "text": Self.t("迁移前自动创建 RDS 只读快照", "遷移前自動建立 RDS 唯讀快照", "Take RDS snapshot before migration", "移行前に RDS スナップショットを自動取得", "Geçiş öncesi otomatik RDS anlık görüntüsü al")],
                            ["id": "q2-rollback-sql", "text": Self.t("随发布单附带 DROP INDEX 回滚脚本", "隨發布單附帶 DROP INDEX 回滾腳本", "Bundle reversible DROP INDEX rollback SQL", "リリース手順に DROP INDEX ロールバック SQL を同梱", "Sürüm paketine DROP INDEX geri alma SQL'i ekle")],
                            ["id": "q2-dryrun", "text": Self.t("先在灰度库回放近 24 小时慢 SQL", "先在預發布環境重放近 24 小時慢 SQL", "Replay last 24h slow queries on staging", "ステージングで直近 24 時間のスロークエリを再生検証", "Son 24 saatin yavaş sorgularını staging'de tekrar oynat")]
                        ]
                    ],
                    [
                        "question": Self.t("第 3 题（单选）：历史 status 空值回填批次大小设为多少？", "第 3 題（單選）：歷史 status 空值回填批次大小設為多少？", "Question 3 (Single): Backfill batch size for legacy null status rows?", "質問 3（単一選択）：過去の NULL ステータス埋め戻しバッチサイズは？", "Soru 3 (Tekli): Eski NULL status satırları için toplu güncelleme boyutu ne olsun?"),
                        "isMultiSelect": false,
                        "defaultOptionId": "q3-5k",
                        "options": [
                            ["id": "q3-5k", "text": Self.t("每批 5,000 行，批间休眠 100ms（平滑 IO）", "每批 5,000 筆，批間休眠 100ms（平滑 I/O）", "5,000 rows/batch with 100ms sleep (smooth I/O)", "5,000 行 / バッチ・100ms 待機（I/O 平準化）", "Parti başına 5.000 satır, 100ms bekleme (dengeli I/O)")],
                            ["id": "q3-20k", "text": Self.t("每批 20,000 行，限速主从延迟 < 500ms", "每批 20,000 筆，限速主從延遲 < 500ms", "20,000 rows/batch capped at <500ms replica lag", "20,000 行 / バッチ・レプリカ遅延 < 500ms 制御", "Parti başına 20.000 satır, <500ms replika gecikme sınırı")]
                        ]
                    ]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 25),
            unread: false,
            pinned: false,
            modelId: "gemini-4-carbon-high",
            modelName: "Gemini 4 Carbon (High)",
            startedAt: isoAgo(minutes: 33),
            contextMeter: Self.meter(used: 148_500, maxTokens: 512_000, tps: 118.4, ttft: 5.8),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 8. Data Report: Unread + Attached CSV/MD + Inline Chart PNG + 4-page PDF
        let c04Sales = Conversation(
            id: "demo-0004-sales",
            title: Self.t("Q3 区域经营分析与汇报 PDF", "Q3 區域營運分析與簡報 PDF", "Q3 regional revenue report & PDF", "Q3 エリア別売上分析と経営陣向けPDF", "Q3 bölgesel gelir raporu ve PDF", vi: "Báo cáo doanh thu khu vực Q3 & PDF", ko: "Q3 지역별 매출 분석 및 PDF 보고서", ptBR: "Relatório regional Q3 e PDF", ru: "Региональный отчёт Q3 и PDF", es: "Informe regional de ingresos Q3 y PDF", de: "Q3-Regionalumsatzbericht & PDF", fr: "Rapport revenus régionaux T3 et PDF", id: "Laporan pendapatan regional Q3 & PDF", th: "รายงานรายได้รายภูมิภาค Q3 และ PDF", it: "Report ricavi regionali Q3 e PDF", pl: "Raport przychodów regionalnych Q3 i PDF", ar: "تقرير الإيرادات الإقليمية للربع الثالث وPDF", uk: "Звіт про регіональний дохід за Q3 і PDF", he: "דוח הכנסות אזוריות לרבעון 3 ו-PDF", ms: "Laporan Hasil Serantau S3 & PDF"),
            workspaceName: Self.t("数据分析台", "資料分析中心", "Analytics Hub", "データ分析ハブ", "Veri Analiz Merkezi", vi: "Trung tâm Phân tích", ko: "데이터 분석 허브", ptBR: "Central de Análise", ru: "Центр аналитики", es: "Centro de Análisis", de: "Analyse-Hub", fr: "Centre analytique", id: "Pusat Analitik", th: "ศูนย์วิเคราะห์ข้อมูล", it: "Hub analitico", pl: "Centrum analityczne", ar: "مركز التحليلات", uk: "Центр аналітики", he: "מרכז אנליטיקה", ms: "Hab Analitik"),
            workspaceUri: "file:///Users/demo/Projects/data-analytics",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("19秒", "19秒", "19s", "19秒", "19 sn"),
            messages: [
                Self.userMsg(
                    id: "c04-u0",
                    step: 0,
                    text: Self.t(
                        """
                        📎 附件（已上传到本机，可直接读取）：
                        - [销售数据.csv](file:///Users/demo/Documents/销售数据.csv) (512 B)
                        - [会议纪要.md](file:///Users/demo/Documents/会议纪要.md) (1.1 KB)

                        请基于这两份原始数据，对比 Q1-Q3 华东/华南/华北收入趋势，配一张可视化柱状图，并输出一份可直接给管理层汇报的 4 页 PDF 报告。
                        """,
                        """
                        📎 附件（已上傳至本機，可直接讀取）：
                        - [銷售資料.csv](file:///Users/demo/Documents/銷售資料.csv) (512 B)
                        - [會議紀錄.md](file:///Users/demo/Documents/會議紀錄.md) (1.1 KB)

                        請依據這兩份原始資料，比較 Q1-Q3 北部／中部／南部區域營收趨勢，配一張視覺化長條圖，並輸出一份可直接向管理層簡報的 4 頁 PDF 報告。
                        """,
                        """
                        📎 Attachments (uploaded locally):
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        Compare Q1–Q3 regional revenue trends across West/East/Central, generate a bar chart, and export a 4-page executive PDF report.
                        """,
                        """
                        📎 添付ファイル（ローカルにアップロード済み）：
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        この 2 つのデータをもとに Q1〜Q3 の関東・関西・中部エリア別売上推移を比較し、棒グラフ付きの経営陣向け 4 ページ PDF レポートを作成して。
                        """,
                        """
                        📎 Ekler (yerel olarak yüklendi):
                        - [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) (512 B)
                        - [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md) (1.1 KB)

                        Bu iki ham veriye dayanarak Q1–Q3 Marmara/Ege/Anadolu bölgesel gelir trendlerini karşılaştır, bir çubuk grafik oluştur ve yönetim sunumuna hazır 4 sayfalık PDF raporu dışa aktar.
                        """
                    ),
                    timestamp: isoAgo(minutes: 62)
                ),
                Self.toolMsg(
                    id: "c04-t1",
                    step: 1,
                    tools: ["read_file", "run_command", "write_file"],
                    thinking: Self.t("读取两份附件原始数据，汇总三季度区域环比与客单价，调用 Python 脚本渲染趋势图并合成 4 页 PDF 报告。", "讀取兩份附件原始資料，彙整第三季區域季增表現與客單價，呼叫 Python 腳本繪製趨勢圖並合成 4 頁 PDF 報告。", "Parsing attached CSV and review notes, computing QoQ regional deltas, plotting the bar chart, and exporting a 4-page PDF.", "添付 CSV と議事録を読み込み、エリア別四半期推移を集計して棒グラフと 4 ページ PDF を生成します。", "Ekli CSV ve toplantı notları ayrıştırılıyor, çeyreklik bölgesel değişimler hesaplanıyor, çubuk grafik çiziliyor ve 4 sayfalık PDF dışa aktarılıyor."),
                    thinkingDuration: "5.1s",
                    toolDetails: [
                        ["name": "read_file", "summary": "Documents/sales_q3.csv & meeting_notes.md", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "python3 scripts/build_q3_report.py --chart --pdf", "status": "done", "duration": "2.4s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c04-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成 Q1–Q3 销售归因分析并打包了 **4 页高管汇报 PDF**（点击下方文件名或图表即可全屏预览与分享导出）：

                        | 区域 | Q1 (万) | Q2 (万) | Q3 (万) | 环比增速 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 华东区 | 240 | 288 | 356 | **+23.6%** |
                        | 华南区 | 195 | 224 | 271 | +21.0% |
                        | 华北区 | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 分区销售增长趋势图](file:///Users/demo/Documents/sales_chart.png)

                        ### 生成产物与原始文档
                        - 📄 [三季度销售报告.pdf](file:///Users/demo/Documents/三季度销售报告.pdf)（共 4 页：封面概览 / 核心趋势图表 / 区域拆解 / Q4 行动建议）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [销售数据.csv](file:///Users/demo/Documents/销售数据.csv) · [会议纪要.md](file:///Users/demo/Documents/会议纪要.md)
                        """,
                        """
                        已完成 Q1–Q3 銷售歸因分析並打包 **4 頁高階主管簡報 PDF**（點擊下方檔名或圖表即可全螢幕預覽與分享匯出）：

                        | 區域 | Q1 (萬) | Q2 (萬) | Q3 (萬) | 季增率 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 北部區 | 240 | 288 | 356 | **+23.6%** |
                        | 中部區 | 195 | 224 | 271 | +21.0% |
                        | 南部區 | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 分區銷售成長趨勢圖](file:///Users/demo/Documents/sales_chart.png)

                        ### 輸出成品與原始檔案
                        - 📄 [第三季銷售報告.pdf](file:///Users/demo/Documents/第三季銷售報告.pdf)（共 4 頁：封面概覽 / 核心趨勢圖表 / 區域拆解 / Q4 行動建議）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [銷售資料.csv](file:///Users/demo/Documents/銷售資料.csv) · [會議紀錄.md](file:///Users/demo/Documents/會議紀錄.md)
                        """,
                        """
                        Completed Q1–Q3 revenue attribution and packaged a **4-page executive PDF report** (tap any file or chart below for full-screen Quick Look):

                        | Region | Q1 ($K) | Q2 ($K) | Q3 ($K) | QoQ Growth |
                        | --- | ---: | ---: | ---: | ---: |
                        | West Coast | 240 | 288 | 356 | **+23.6%** |
                        | East Coast | 195 | 224 | 271 | +21.0% |
                        | Central | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 Regional Sales Trend](file:///Users/demo/Documents/sales_chart.png)

                        ### Deliverables & Source Files
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf) (4 pages: Cover, Charts, Regional Breakdown, Q4 Plan)
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """,
                        """
                        Q1〜Q3 の売上要因分析を完了し、**経営陣向け 4 ページ PDF レポート**を生成しました（ファイル名やグラフをタップするとフルスクリーン表示・共有できます）：

                        | エリア | Q1 (百万円) | Q2 (百万円) | Q3 (百万円) | 前四半期比 |
                        | --- | ---: | ---: | ---: | ---: |
                        | 関東エリア | 240 | 288 | 356 | **+23.6%** |
                        | 関西エリア | 195 | 224 | 271 | +21.0% |
                        | 中部エリア | 162 | 175 | 209 | +19.4% |

                        ![Q1-Q3 エリア別売上推移グラフ](file:///Users/demo/Documents/sales_chart.png)

                        ### 成果物と元データ
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf)（全 4 ページ：サマリー / 推移グラフ / エリア別詳細 / Q4 施策）
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """,
                        """
                        Q1–Q3 gelir analizi tamamlandı ve **4 sayfalık yönetici PDF raporu** paketlendi (tam ekran önizleme ve paylaşım için aşağıdaki dosya veya grafiğe dokunun):

                        | Bölge | Q1 ($K) | Q2 ($K) | Q3 ($K) | Çeyreklik Artış |
                        | --- | ---: | ---: | ---: | ---: |
                        | Marmara | 240 | 288 | 356 | **+%23,6** |
                        | Ege | 195 | 224 | 271 | +%21,0 |
                        | Anadolu | 162 | 175 | 209 | +%19,4 |

                        ![Q1-Q3 Bölgesel Gelir Trendi](file:///Users/demo/Documents/sales_chart.png)

                        ### Üretilen Çıktılar ve Kaynak Dosyalar
                        - 📄 [q3_sales_report.pdf](file:///Users/demo/Documents/q3_sales_report.pdf) (4 sayfa: Özet Kapak, Trend Grafiği, Bölgesel Kırılım, Q4 Eylem Planı)
                        - 📊 [sales_chart.png](file:///Users/demo/Documents/sales_chart.png)
                        - 📑 [sales_q3.csv](file:///Users/demo/Documents/sales_q3.csv) · [meeting_notes.md](file:///Users/demo/Documents/meeting_notes.md)
                        """
                    ),
                    artifacts: [
                        [
                            "uri": Self.t("file:///Users/demo/Documents/三季度销售报告.pdf", "file:///Users/demo/Documents/第三季銷售報告.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf", "file:///Users/demo/Documents/q3_sales_report.pdf"),
                            "title": Self.t("三季度销售报告.pdf", "第三季銷售報告.pdf", "q3_sales_report.pdf", "q3_sales_report.pdf", "q3_sales_report.pdf"),
                            "summary": Self.t("2026 Q1-Q3 区域经营分析与 Q4 资源排期报告（4 页 PDF）", "2026 Q1-Q3 區域營運分析與 Q4 資源排程報告（4 頁 PDF）", "2026 Q1–Q3 regional sales analysis and Q4 action plan (4-page PDF)", "2026 Q1〜Q3 エリア別売上分析および Q4 アクション計画（4 ページ PDF）", "2026 Q1–Q3 bölgesel satış analizi ve Q4 eylem planı (4 sayfa PDF)"),
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 58)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 58),
            unread: true,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 62),
            contextMeter: Self.meter(used: 126_800, maxTokens: 512_000, tps: 138.2, ttft: 4.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )


        return (
            c17CmdApproval: c17CmdApproval,
            c01Upload: c01Upload,
            c10Turns: c10Turns,
            c11Workflow: c11Workflow,
            c12Swarm: c12Swarm,
            c02Login500: c02Login500,
            c03Migration: c03Migration,
            c04Sales: c04Sales
        )
    }
}
