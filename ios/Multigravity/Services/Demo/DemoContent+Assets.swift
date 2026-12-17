import Foundation
import UIKit

extension DemoGateway {
    // MARK: - Helpers & Generated Sample Assets

    static func meter(
        used: Int64,
        maxTokens: Int64 = 512_000,
        tps: Double,
        ttft: Double,
        isOverflow: Bool = false
    ) -> ContextMeterItem {
        let pct = min(100.0, (Double(used) / Double(maxTokens) * 1000.0).rounded() / 10.0)
        // Authentic Antigravity prompt-cache split (~88% cache read, ~9% fresh input, ~2% output, ~1% thinking)
        let cacheRead = Int64(Double(used) * 0.88)
        let input = Int64(Double(used) * 0.092)
        let output = Int64(Double(used) * 0.020)
        let thinking = max(240, used - cacheRead - input - output)
        return ContextMeterItem(
            usedTokens: used,
            maxTokens: maxTokens,
            percentage: pct,
            inputTokens: input,
            outputTokens: output,
            cacheReadTokens: cacheRead,
            thinkingTokens: thinking,
            timeToFirstTokenSec: ttft,
            streamingDurationSec: max(2.2, Double(output) / max(1.0, tps)),
            tokensPerSecond: tps,
            isOverflow: isOverflow,
            errorKind: isOverflow ? "context_overflow" : "none"
        )
    }

    static func demoGitState(
        branch: String,
        ahead: Int,
        modifiedCount: Int,
        prTitle: String,
        prNumber: Int,
        prState: String
    ) -> DemoGitState {
        let paths = [
            "ios/Multigravity/Services/RetryPolicy.swift",
            "internal/gateway/attachments.go",
            "ios/Multigravity/Models/DraftStore.swift"
        ]
        let modifiedFiles: [[String: Any]] = (0..<modifiedCount).map { idx in
            [
                "path": paths[idx % paths.count],
                "index": " ",
                "worktree": "M",
                "status": "MODIFIED",
                "staged": false
            ]
        }
        return DemoGitState(
            repoName: "antigravity-mobile",
            branch: branch,
            upstream: "origin/\(branch)",
            ahead: ahead,
            behind: 0,
            detached: false,
            files: modifiedFiles,
            githubTarget: [
                "host": "github.com",
                "owner": "multigravity-demo",
                "repo": "antigravity-mobile",
                "branch": branch
            ],
            pullRequests: [
                [
                    "host": "github.com",
                    "owner": "multigravity-demo",
                    "repo": "antigravity-mobile",
                    "number": prNumber,
                    "title": prTitle,
                    "state": prState,
                    "url": "https://github.com/multigravity-demo/antigravity-mobile/pull/\(prNumber)",
                    "authorLogin": "alex-dev",
                    "headRefName": branch,
                    "baseRefName": "main"
                ]
            ]
        )
    }

    /// 100% aligned with `SwarmSnapshot` (`SwarmModels.swift` & `internal/proxy/swarm.go`)
    /// Activates `SwarmBannerView`, `SwarmPixelBeeView` (Hive), `SwarmGraphTabView`, and live board.
    static func initialSwarmSnapshot(minutesAgo m: Double) -> [String: Any] {
        let cid = "demo-0012-swarm"
        let title = Self.t("离线草稿冲突合并小队", "離線草稿衝突合併小隊", "Offline Draft Merge Squad", "オフライン下書き競合マージ小隊", "Çevrimdışı Taslak Birleştirme Ekibi", vi: "Đội hợp nhất bản nháp ngoại tuyến", ko: "오프라인 초안 병합 스쿼드", ptBR: "Squad de Merge de Rascunho Offline", ru: "Команда слияния черновиков", es: "Equipo de fusión de borradores", de: "Offline-Entwurf-Merge-Team", fr: "Équipe fusion des brouillons", id: "Tim Gabung Draf Offline", th: "ทีมผสานฉบับร่างออฟไลน์", it: "Team merge bozze offline", pl: "Zespół scalania szkiców offline", ar: "فريق دمج المسودات دون اتصال", uk: "Swarm злиття офлайн-чернеток", he: "צוות Swarm למיזוג טיוטות אופליין", ms: "Swarm Gabungan Draf Luar Talian")
        let headline = Self.t("Go CAS 乐观锁 + iOS 三路合并并行攻坚", "Go CAS 樂觀鎖 + iOS 三路合併並行開發", "Go CAS versioning + iOS 3-way draft merge", "Go 楽観ロック＋iOS 3-way マージ並列進行中", "Go CAS sürümleme + iOS 3 yönlü taslak birleştirme", vi: "Go CAS phiên bản + gộp 3 chiều trên iOS", ko: "Go CAS 낙관적 락 + iOS 3-way 초안 병합", ptBR: "Go CAS otimista + merge 3 vias no iOS", ru: "Go CAS-версии + 3-way слияние в iOS", es: "Versionado Go CAS + fusión 3 vías iOS", de: "Go-CAS-Versionierung + iOS 3-Wege-Merge", fr: "Versionnage Go CAS + fusion 3 voies iOS", id: "Versi Go CAS + gabung 3 arah iOS", th: "Go CAS เวอร์ชัน + ผสาน 3 ทางบน iOS", it: "Versioning Go CAS + merge a 3 vie iOS", pl: "Wersjonowanie Go CAS + trójstronne scalanie iOS", ar: "إصدارات Go CAS + دمج ثلاثي على iOS", uk: "Версіонування Go CAS + 3-стороннє злиття iOS", he: "ניהול גרסאות Go CAS + מיזוג תלת-כיווני ב-iOS", ms: "Versi Go CAS + Gabungan 3 Hala iOS")
        return [
            "cascadeId": cid,
            "coordinatorId": cid,
            "title": title,
            "etag": "swarm-demo-v6",
            "brief": [
                "active": true,
                "coordinatorId": cid,
                "title": title,
                "phase": Self.t("阶段 2/3 · 并行实现与验证", "階段 2/3 · 並行實作與驗證", "Phase 2/3 · Parallel Build & Verify", "フェーズ 2/3 · 並列実装＆検証", "Aşama 2/3 · Paralel Geliştirme ve Doğrulama", vi: "Giai đoạn 2/3 · Triển khai & kiểm thử", ko: "단계 2/3 · 병렬 구현 및 검증", ptBR: "Fase 2/3 · Build e validação paralelos", ru: "Этап 2/3 · Параллельная сборка и тесты", es: "Fase 2/3 · Desarrollo y validación", de: "Phase 2/3 · Parallel bauen & prüfen", fr: "Phase 2/3 · Développement et validation", id: "Fase 2/3 · Bangun & Verifikasi Paralel", th: "ระยะ 2/3 · พัฒนาและตรวจสอบแบบขนาน", it: "Fase 2/3 · Sviluppo e verifica paralleli", pl: "Faza 2/3 · Równoległa budowa i weryfikacja", ar: "المرحلة 2/3 · بناء وتحقق متوازيان", uk: "Етап 2/3 · Паралельна збірка та перевірка", he: "שלב 2/3 · בנייה ואימות במקביל", ms: "Peringkat 2/3 · Binaan & Pengesahan Selari"),
                "headline": headline,
                "workingCount": 2,
                "totalMembers": 4,
                "latestSeq": 6,
                "attentionCount": 0
            ],
            "members": [
                [
                    "name": "coordinator",
                    "conversationId": cid,
                    "model": "gemini-pro-orchestrator-neon",
                    "role": "coordinator",
                    "wakeMode": "mentions",
                    "lastReadSeq": 6,
                    "lastNudgedSeq": 6,
                    "killed": false,
                    "status": "waiting",
                    "lastActivity": Self.t("等待 @ios-ui 合流后统一验收", "等待 @ios-ui 匯合後統一驗收", "Waiting for @ios-ui patch before final merge", "@ios-ui の完了待ちで最終検証準備中", "Nihai birleştirme öncesi @ios-ui yaması bekleniyor"),
                    "activityKind": "board",
                    "steps": 18,
                    "posts": 3,
                    "lastPostSeq": 5,
                    "workspaceMode": "inherit",
                    "roleWorker": false,
                    "unreadCount": 0,
                    "isCurrent": true
                ],
                [
                    "name": "backend",
                    "conversationId": "demo-swarm-backend",
                    "model": "gemini-4-neon-high",
                    "role": "worker",
                    "wakeMode": "working",
                    "lastReadSeq": 5,
                    "lastNudgedSeq": 5,
                    "killed": false,
                    "status": "working",
                    "lastActivity": Self.t("运行 go test -race ./internal/proxy/...", "執行 go test -race ./internal/proxy/...", "Running go test -race ./internal/proxy/...", "go test -race ./internal/proxy/... 実行中", "go test -race ./internal/proxy/... çalıştırılıyor"),
                    "activityKind": "tool",
                    "steps": 14,
                    "posts": 2,
                    "lastPostSeq": 4,
                    "workspace": "/Users/demo/.gemini/antigravity/worktrees/swarm-backend",
                    "workspaceMode": "share",
                    "roleWorker": false,
                    "unreadCount": 1,
                    "isCurrent": false
                ],
                [
                    "name": "ios-ui",
                    "conversationId": "demo-swarm-ios-ui",
                    "model": "claude-opus-5-5-high",
                    "role": "worker",
                    "wakeMode": "working",
                    "lastReadSeq": 5,
                    "lastNudgedSeq": 5,
                    "killed": false,
                    "status": "working",
                    "lastActivity": Self.t("完善 DraftStore.mergeRemote 三路合并 UI", "完善 DraftStore.mergeRemote 三路合併 UI", "Refining DraftStore.mergeRemote 3-way merge banner", "DraftStore.mergeRemote 3-way マージ UI を実装中", "DraftStore.mergeRemote 3 yönlü birleştirme çubuğu iyileştiriliyor"),
                    "activityKind": "edit",
                    "steps": 11,
                    "posts": 1,
                    "lastPostSeq": 3,
                    "workspace": "/Users/demo/.gemini/antigravity/worktrees/swarm-ios-ui",
                    "workspaceMode": "share",
                    "roleWorker": false,
                    "unreadCount": 1,
                    "isCurrent": false
                ],
                [
                    "name": "verifier",
                    "conversationId": "demo-swarm-verifier",
                    "model": "gemini-4-hydrogen-high",
                    "role": "worker",
                    "wakeMode": "mentions",
                    "lastReadSeq": 6,
                    "lastNudgedSeq": 6,
                    "killed": false,
                    "status": "waiting",
                    "lastActivity": Self.t("Go 补丁交叉审校通过，待测 iOS 合并流", "Go 補丁交叉審查通過，待測 iOS 合併流程", "Go CAS diff approved; ready to verify iOS merge", "Go 差分レビュー通過・iOS 側検証待機中", "Go CAS diff'i onaylandı; iOS birleştirme akışı doğrulamaya hazır"),
                    "activityKind": "review",
                    "steps": 9,
                    "posts": 1,
                    "lastPostSeq": 6,
                    "workspaceMode": "inherit",
                    "roleWorker": false,
                    "unreadCount": 0,
                    "isCurrent": false
                ]
            ],
            "messages": [
                [
                    "seq": 1,
                    "agent": "coordinator",
                    "text": Self.t("@backend 负责在 `/api/v1/drafts` 加入 `version` 乐观锁与 409 快照；@ios-ui 负责 `DraftStore` 三路合并横幅；@verifier 负责双端交叉审计。", "@backend 負責在 `/api/v1/drafts` 加入 `version` 樂觀鎖與 409 快照；@ios-ui 負責 `DraftStore` 三路合併橫幅；@verifier 負責雙端交叉稽核。", "@backend owns `/api/v1/drafts` optimistic `version` CAS + 409 snapshots; @ios-ui owns `DraftStore` 3-way merge banner; @verifier runs independent audit.", "@backend は `/api/v1/drafts` の `version` 楽観ロックと 409 スナップショット、@ios-ui は `DraftStore` 3-way マージ UI、@verifier は相互監査をお願いします。", "@backend `/api/v1/drafts` iyimser `version` CAS + 409 anlık görüntüsünden sorumlu; @ios-ui `DraftStore` 3 yönlü birleştirme çubuğunu üstleniyor; @verifier bağımsız çapraz denetim yapıyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 14) * 60)),
                    "channel": "board",
                    "mentions": ["backend", "ios-ui", "verifier"]
                ],
                [
                    "seq": 2,
                    "agent": "backend",
                    "text": Self.t("已完成 `drafts_cas.go` 版本自增校验与 `409 Conflict` 快照载荷，12 项单测全绿，请 @verifier 先行审校。", "已完成 `drafts_cas.go` 版本遞增驗證與 `409 Conflict` 快照內容，12 項單元測試全數通過，請 @verifier 先行審查。", "Implemented `drafts_cas.go` CAS check & `409 Conflict` payload (12/12 tests green). Ready for @verifier review.", "`drafts_cas.go` の楽観ロックと `409 Conflict` 応答を実装（12/12 テスト通過）。@verifier 先行レビューお願いします。", "`drafts_cas.go` CAS sürüm kontrolü ve `409 Conflict` yükü tamamlandı (12/12 test yeşil). @verifier incelemesine hazır."),
                    "time": iso(Date().addingTimeInterval(-(m + 10) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator", "verifier"]
                ],
                [
                    "seq": 3,
                    "agent": "ios-ui",
                    "text": Self.t("已接入 `DraftStore.mergeRemote`，断网重连自动保留未发送长文草稿，正在补齐暗黑模式对比度细节。", "已接入 `DraftStore.mergeRemote`，斷線重連自動保留未傳送長文草稿，正在微調深色模式對比度細節。", "Wired `DraftStore.mergeRemote` so unsent long drafts survive disconnects; polishing dark-mode merge banner contrast.", "`DraftStore.mergeRemote` を接続し、切断復帰時も未送信長文を保持できるようにしました。ダークモード視認性を仕上げ中です。", "Gönderilmemiş uzun taslakların bağlantı kopmalarında korunması için `DraftStore.mergeRemote` bağlandı; koyu mod birleştirme çubuğu kontrastı iyileştiriliyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 7) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ],
                [
                    "seq": 4,
                    "agent": "backend",
                    "text": Self.t("正在补充 32 并发 goroutine 写入的 `-race` 压测，确保零脏读。", "正在補充 32 並行 goroutine 寫入的 `-race` 壓測，確保零髒讀。", "Adding a 32-goroutine concurrent write `-race` stress test to rule out lost updates.", "32 goroutine 同時書き込みの `-race` ストレステストを追加検証中です。", "Güncelleme kaybını önlemek için 32 goroutine'li eşzamanlı yazma `-race` stres testi ekleniyor."),
                    "time": iso(Date().addingTimeInterval(-(m + 5) * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ],
                [
                    "seq": 5,
                    "agent": "coordinator",
                    "text": Self.t("@verifier 收到，Go 压测与 @ios-ui 合并横幅就绪后合入 PR #418 跑全量回归。", "@verifier 收到，Go 壓測與 @ios-ui 合併橫幅就緒後合併至 PR #418 執行全量迴歸。", "@verifier Copy that — once Go stress tests and @ios-ui banner land, we'll run full regression on PR #418.", "@verifier 了解です。Go 負荷テストと @ios-ui の改修が揃い次第 PR #418 で全体回帰を回します。", "@verifier Anlaşıldı — Go stres testleri ve @ios-ui çubuğu tamamlanır tamamlanmaz PR #418 üzerinde tam regresyon çalıştıracağız."),
                    "time": iso(Date().addingTimeInterval(-(m + 3) * 60)),
                    "channel": "board",
                    "mentions": ["verifier", "ios-ui"]
                ],
                [
                    "seq": 6,
                    "agent": "verifier",
                    "text": Self.t("Go 乐观锁补丁审校通过 ✅ 无锁泄漏、边界条件完备；正在待命验收 iOS 侧增量 Diff。", "Go 樂觀鎖補丁審查通過 ✅ 無鎖外洩、邊界條件完備；正在待命驗收 iOS 端增量 Diff。", "Go CAS patch verified ✅ Zero lock leaks and solid edge-case handling; standing by for iOS diff.", "Go 楽観ロック差分を承認 ✅ デッドロック・境界値とも問題なし。iOS 側の最終差分待ちです。", "Go CAS yaması doğrulandı ✅ Sıfır kilit sızıntısı ve sağlam uç durum yönetimi; iOS diff'i bekleniyor."),
                    "time": iso(Date().addingTimeInterval(-m * 60)),
                    "channel": "board",
                    "mentions": ["coordinator"]
                ]
            ],
            "plan": [
                "goal": [
                    "title": title,
                    "line": headline
                ],
                "tasks": [
                    "backend": Self.t("实现 /api/v1/drafts 乐观锁与 -race 并发验证", "實作 /api/v1/drafts 樂觀鎖與 -race 並行驗證", "Implement /api/v1/drafts CAS & -race stress tests", "/api/v1/drafts 楽観ロックと -race 負荷検証", "/api/v1/drafts CAS ve -race stres testlerini uygula"),
                    "ios-ui": Self.t("接入 DraftStore 三路合并与断连持久草稿", "接入 DraftStore 三路合併與斷線持久草稿", "Wire DraftStore 3-way merge & offline persistence", "DraftStore 3-way マージと下書き永続化", "DraftStore 3 yönlü birleştirme ve çevrimdışı kalıcılığı bağla"),
                    "verifier": Self.t("双端交叉代码审计与 PR #418 门禁核验", "雙端交叉程式碼稽核與 PR #418 品質核驗", "Cross-review backend + iOS patches for PR #418", "両端クロスレビューと PR #418 品質確認", "PR #418 için backend + iOS yamalarını çapraz incele")
                ],
                "threads": [
                    [
                        "id": "t-cas-protocol",
                        "title": Self.t("协议与服务端 CAS", "協定與伺服器端 CAS", "Gateway CAS Protocol", "ゲートウェイ楽観ロック", "Gateway CAS Protokolü"),
                        "goal": Self.t("防止多端同时编辑互相覆盖未发草稿", "防止多裝置同時編輯互相覆寫未傳送草稿", "Prevent cross-device draft overwrites", "複数端末間の下書き上書きを防止", "Cihazlar arası taslak üzerine yazılmasını önle"),
                        "tasks": ["backend", "verifier"]
                    ],
                    [
                        "id": "t-ios-merge",
                        "title": Self.t("iOS 三路合并体验", "iOS 三路合併體驗", "iOS 3-Way Merge UX", "iOS 3-way マージ UX", "iOS 3 Yönlü Birleştirme UX"),
                        "goal": Self.t("断网重连零丢字、轻触合并冲突", "斷線重連零遺失、輕觸合併衝突", "Zero lost drafts on reconnect with 1-tap merge", "切断復帰時の消失ゼロとワンタップ統合", "Yeniden bağlanmada sıfır taslak kaybı ve tek dokunuşla birleştirme"),
                        "tasks": ["ios-ui", "verifier"]
                    ]
                ]
            ],
            "view": [
                "version": "1",
                "as_of_seq": 6,
                "updated_at": iso(Date().addingTimeInterval(-m * 60)),
                "headline": headline,
                "goal": [
                    "title": title,
                    "line": headline
                ],
                "running_summary": Self.t("2 名成员并行编码验证中，服务端 CAS 已过审", "2 名成員並行開發驗證中，伺服器端 CAS 已過審", "2 workers actively building & verifying; Go CAS approved", "2 名が並列実装・検証中、Go CAS はレビュー承認済み", "2 worker aktif kodlama ve doğrulamada; Go CAS onaylandı"),
                "phase": [
                    "label": Self.t("并行实现与验证", "並行實作與驗證", "Parallel Build & Verify", "並列実装＆検証", "Paralel Geliştirme ve Doğrulama", vi: "Triển khai & kiểm thử song song", ko: "병렬 구현 및 검증", ptBR: "Build e validação paralelos", ru: "Параллельная сборка и проверка", es: "Desarrollo y validación en paralelo", de: "Parallel bauen & prüfen", fr: "Développement et validation parallèles", id: "Bangun & Verifikasi Paralel", th: "พัฒนาและตรวจสอบแบบขนาน", it: "Sviluppo e verifica paralleli", pl: "Równoległa budowa i weryfikacja", ar: "بناء وتحقق متوازيان", uk: "Паралельна збірка та перевірка", he: "בנייה ואימות במקביל", ms: "Binaan & Pengesahan Selari"),
                    "index": 2,
                    "total": 3
                ],
                "attention": [],
                "workstreams": [
                    [
                        "id": "ws-backend",
                        "title": Self.t("Go CAS 乐观锁与并发压测", "Go CAS 樂觀鎖與並行壓測", "Go CAS Locking & Race Tests", "Go 楽観ロック＆レーステスト", "Go CAS Kilitleme ve Yarış Testleri"),
                        "owners": ["backend"],
                        "state": "active",
                        "note": Self.t("12/12 单元测试通过，正在跑 32 并发压测", "12/12 單元測試通過，正在執行 32 並行壓測", "12/12 unit tests passing; running 32-goroutine race test", "12/12 単体テスト通過、32 並行テスト実行中", "12/12 birim testi geçti; 32 goroutine'li yarış testi çalışıyor")
                    ],
                    [
                        "id": "ws-ios",
                        "title": Self.t("iOS DraftStore 三路合并", "iOS DraftStore 三路合併", "iOS DraftStore 3-Way Merge", "iOS DraftStore 3-way マージ", "iOS DraftStore 3 Yönlü Birleştirme"),
                        "owners": ["ios-ui"],
                        "state": "active",
                        "note": Self.t("合并逻辑已接入，正在优化暗黑对比度", "合併邏輯已接入，正在優化深色模式對比度", "Merge wired; polishing dark-mode banner contrast", "マージ実装済み、ダークモード調整中", "Birleştirme bağlandı; koyu mod çubuk kontrastı iyileştiriliyor")
                    ],
                    [
                        "id": "ws-verify",
                        "title": Self.t("双端交叉审查与门禁", "雙端交叉審查與品質把關", "Cross-Review & Gate Check", "クロスレビュー＆品質ゲート", "Çapraz İnceleme ve Kalite Kapısı"),
                        "owners": ["verifier"],
                        "state": "done",
                        "note": Self.t("Go 补丁已审校通过", "Go 補丁已審查通過", "Go patch verified clean", "Go パッチ監査完了", "Go yaması temiz doğrulandı")
                    ]
                ],
                "threads": [
                    [
                        "id": "t-cas-protocol",
                        "title": Self.t("协议与服务端 CAS", "協定與伺服器端 CAS", "Gateway CAS Protocol", "ゲートウェイ楽観ロック", "Gateway CAS Protokolü"),
                        "goal": Self.t("乐观锁版本校验与 409 快照", "樂觀鎖版本驗證與 409 快照", "Optimistic versioning + 409 snapshots", "バージョン検証と 409 スナップショット", "İyimser sürümleme + 409 anlık görüntüleri"),
                        "now": Self.t("运行 -race 并发测试", "執行 -race 並行測試", "Running -race stress suite", "-race 負荷テスト実行中", "-race stres paketi çalışıyor"),
                        "state": "active",
                        "workstreams": ["ws-backend", "ws-verify"],
                        "attention": []
                    ],
                    [
                        "id": "t-ios-merge",
                        "title": Self.t("iOS 三路合并体验", "iOS 三路合併體驗", "iOS 3-Way Merge UX", "iOS 3-way マージ UX", "iOS 3 Yönlü Birleştirme UX"),
                        "goal": Self.t("本地持久化防闪退丢稿", "本機持久化防止閃退遺失草稿", "Crash-safe local draft persistence", "クラッシュ耐性のある下書き永続化", "Çökme güvenli yerel taslak kalıcılığı"),
                        "now": Self.t("完善暗黑模式冲突横幅", "完善深色模式衝突橫幅", "Polishing dark-mode conflict banner", "ダークモード競合バナー仕上げ中", "Koyu mod çakışma çubuğu iyileştiriliyor"),
                        "state": "active",
                        "workstreams": ["ws-ios"],
                        "attention": []
                    ]
                ],
                "now": [
                    "backend": Self.t("go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/...", "go test -race ./internal/proxy/..."),
                    "ios-ui": Self.t("编辑 DraftStore.swift", "編輯 DraftStore.swift", "Editing DraftStore.swift", "DraftStore.swift を編集中", "DraftStore.swift düzenleniyor")
                ],
                "milestones": [
                    ["id": "m1", "text": Self.t("服务端 /api/v1/drafts CAS 协议落地并通过交叉审计", "伺服器端 /api/v1/drafts CAS 協定落地並通過交叉稽核", "Server /api/v1/drafts CAS landed & cross-reviewed", "サーバー側 /api/v1/drafts CAS 実装＆監査通過", "Sunucu /api/v1/drafts CAS tamamlandı ve çapraz incelendi")],
                    ["id": "m2", "text": Self.t("iOS DraftStore 本地持久化与三路合并引擎接入", "iOS DraftStore 本機持久化與三路合併引擎接入", "iOS DraftStore persistence & 3-way merge wired", "iOS DraftStore 永続化と 3-way マージ接続完了", "iOS DraftStore kalıcılığı ve 3 yönlü birleştirme bağlandı")]
                ],
                "risks": []
            ]
        ]
    }

    static var salesCSV: String {
        Self.t(
            """
            quarter,region,revenue_wan,orders,avg_ticket_yuan,yoy_growth
            2026-Q1,华东区,240,1820,1318,+14.2%
            2026-Q1,华南区,195,1510,1291,+11.8%
            2026-Q1,华北区,162,1290,1255,+9.4%
            2026-Q2,华东区,288,2140,1345,+20.0%
            2026-Q2,华南区,224,1705,1313,+14.9%
            2026-Q2,华北区,175,1380,1268,+8.0%
            2026-Q3,华东区,356,2590,1374,+23.6%
            2026-Q3,华南区,271,2030,1334,+21.0%
            2026-Q3,华北区,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_wan,orders,avg_ticket_ntd,yoy_growth
            2026-Q1,北部區,240,1820,1318,+14.2%
            2026-Q1,中部區,195,1510,1291,+11.8%
            2026-Q1,南部區,162,1290,1255,+9.4%
            2026-Q2,北部區,288,2140,1345,+20.0%
            2026-Q2,中部區,224,1705,1313,+14.9%
            2026-Q2,南部區,175,1380,1268,+8.0%
            2026-Q3,北部區,356,2590,1374,+23.6%
            2026-Q3,中部區,271,2030,1334,+21.0%
            2026-Q3,南部區,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_k_usd,orders,avg_order_usd,yoy_growth
            2026-Q1,West Coast,240,1820,1318,+14.2%
            2026-Q1,East Coast,195,1510,1291,+11.8%
            2026-Q1,Central,162,1290,1255,+9.4%
            2026-Q2,West Coast,288,2140,1345,+20.0%
            2026-Q2,East Coast,224,1705,1313,+14.9%
            2026-Q2,Central,175,1380,1268,+8.0%
            2026-Q3,West Coast,356,2590,1374,+23.6%
            2026-Q3,East Coast,271,2030,1334,+21.0%
            2026-Q3,Central,209,1610,1298,+19.4%
            """,
            """
            quarter,region,revenue_m_jpy,orders,avg_order_jpy,yoy_growth
            2026-Q1,関東エリア,240,1820,13180,+14.2%
            2026-Q1,関西エリア,195,1510,12910,+11.8%
            2026-Q1,中部エリア,162,1290,12550,+9.4%
            2026-Q2,関東エリア,288,2140,13450,+20.0%
            2026-Q2,関西エリア,224,1705,13130,+14.9%
            2026-Q2,中部エリア,175,1380,12680,+8.0%
            2026-Q3,関東エリア,356,2590,13740,+23.6%
            2026-Q3,関西エリア,271,2030,13340,+21.0%
            2026-Q3,中部エリア,209,1610,12980,+19.4%
            """,
            """
            quarter,region,revenue_k_usd,orders,avg_order_usd,yoy_growth
            2026-Q1,Marmara,240,1820,1318,+14.2%
            2026-Q1,Ege,195,1510,1291,+11.8%
            2026-Q1,Anadolu,162,1290,1255,+9.4%
            2026-Q2,Marmara,288,2140,1345,+20.0%
            2026-Q2,Ege,224,1705,1313,+14.9%
            2026-Q2,Anadolu,175,1380,1268,+8.0%
            2026-Q3,Marmara,356,2590,1374,+23.6%
            2026-Q3,Ege,271,2030,1334,+21.0%
            2026-Q3,Anadolu,209,1610,1298,+19.4%
            """
        )
    }

    static var meetingNotes: String {
        Self.t(
            """
            # Q3 经营分析闭门会纪要

            - **日期**：2026-10-12 14:00 - 15:30
            - **参会人**：张总（华东）、李总（华南）、陈敏（华北）、周敏（财务）

            ## 核心结论
            1. **华东大客户续约率突破 94%**，政企定制版套餐拉升客单价 4.2%。
            2. **华南渠道合作伙伴贡献占比提升至 38%**，但交付实施人力出现阶段性排期紧张。
            3. **华北 Q3 末集中落地 2 家能源集团项目**，带动 Q3 同比反超预期。

            ## Q4 重点动作
            - 启动华南区域实施团队扩编与自动化部署模板下沉。
            - 11 月底前输出年度续费分层折扣手册。
            """,
            """
            # Q3 營運分析閉門會議紀錄

            - **日期**：2026-10-12 14:00 - 15:30
            - **與會人員**：張總（北部）、李總（中部）、陳敏（南部）、周敏（財務）

            ## 核心結論
            1. **北部大型企業續約率突破 94%**，企業客製化方案拉升客單價 4.2%。
            2. **中部通路合作夥伴貢獻佔比提升至 38%**，但導入交付人力出現階段性排程吃緊。
            3. **南部 Q3 末集中落地 2 家能源集團專案**，帶動 Q3 年增表現優於預期。

            ## Q4 重點行動
            - 啟動中部區域導入團隊擴編並普及自動化部署範本。
            - 11 月底前輸出年度續約分級折扣手冊。
            """,
            """
            # Q3 Business Review Notes

            - **Date**: 2026-10-12 14:00 - 15:30
            - **Attendees**: Alex (West), Maya (East), Sam (Central), Jordan (Finance)

            ## Key Takeaways
            1. **West Coast enterprise net renewal reached 94%**, lifting average contract value by +4.2%.
            2. **East Coast partner channel share grew to 38%**, creating near-term onboarding bandwidth pressure.
            3. **Central closed two energy enterprise deals late in Q3**, pushing YoY growth ahead of forecast.

            ## Q4 Action Items
            - Expand East Coast solutions engineering capacity with automated deployment templates.
            - Publish tiered annual renewal guidelines before November 30.
            """,
            """
            # Q3 経営レビュー議事録

            - **日時**：2026-10-12 14:00 - 15:30
            - **参加者**：佐藤（関東）、鈴木（関西）、高橋（中部）、田中（財務）

            ## 主な結論
            1. **関東エンタープライズ継続率が 94% を突破**、平均契約単価を +4.2% 押し上げ。
            2. **関西パートナー経由比率が 38% に拡大**、導入支援エンジニアの稼働が逼迫。
            3. **中部は Q3 末にエネルギー系大型案件 2 件を成約**、前年比成長率が予想を上回る。

            ## Q4 重点アクション
            - 関西導入チームの増員と自動デプロイテンプレートの横展開を開始。
            - 11 月末までに年間更新ティア別割引ガイドラインを公開。
            """,
            """
            # Q3 İş Değerlendirme Toplantı Notları

            - **Tarih**: 2026-10-12 14:00 - 15:30
            - **Katılımcılar**: Kerem (Marmara), Zeynep (Ege), Emre (Anadolu), Deniz (Finans)

            ## Temel Çıkarımlar
            1. **Marmara kurumsal yenileme oranı %94'e ulaştı**, ortalama sözleşme değerini +%4,2 artırdı.
            2. **Ege iş ortağı kanalı payı %38'e yükseldi**, ancak kısa vadede kurulum ekibi kapasitesinde sıkışma yarattı.
            3. **Anadolu Q3 sonunda iki büyük enerji projesi kapattı**, yıllık büyümeyi hedefin üzerine taşıdı.

            ## Q4 Eylem Maddeleri
            - Otomatik dağıtım şablonlarıyla Ege çözüm mühendisliği ekibini genişlet.
            - 30 Kasım'dan önce kademeli yıllık yenileme indirim rehberini yayımla.
            """
        )
    }

    static var planMarkdown: String {
        Self.t(
            """
            # 官网边缘缓存与首页 SSR 重构实施方案

            > [!IMPORTANT]
            > 本次改造保持旧版静态包 100% 在线兜底，所有灰度流量均通过 Edge Worker 按 Cookie 哈希切流，发现 P95 LCP 超标或 5xx 升高可在 5 秒内自动熔断回滚。

            ## 一、线上实测基线与目标指标

            | 观测指标 | 当前基线（近 7 天 P75） | 目标验收值 |
            | --- | ---: | ---: |
            | 首页 LCP | `2.64 s` | **`< 1.20 s`** |
            | 首屏关键 JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | 边缘缓存命中率 | `61.4%` | **`>= 92.0%`** |
            | 异常回滚耗时 | 手动切流 ~8 min | **`< 5 s` 自动回退** |

            ## 二、分模块改动清单

            ### 1. Edge Worker 灰度路由层
            - **[MODIFY] `worker/edge_router.ts`**：实现 `10% → 50% → 100%` 确定性灰度桶分配，注入 `X-Mgy-Variant` 响应头便于观测。
            - **[NEW] `worker/circuit_breaker.ts`**：采样边缘 5xx 比率与 TTFB，超阈值自动将流量切回静态源站。

            ### 2. Next.js 16 App Router 流式渲染
            - **[MODIFY] `web/app/page.tsx`**：将 Hero 与实时特性对比拆分为独立 Server Component，开启 `revalidate = 60` 边缘 ISR。
            - **[MODIFY] `web/next.config.ts`**：剔除非首屏多语言包与冗余字体预载，压缩核心包至 `< 95 KB gzip`。

            > [!CAUTION]
            > 切流前务必核对 CDN 缓存键包含 `Accept-Language`（`zh` / `en` / `ja`），避免跨语种 HTML 互相污染缓存。

            ## 三、Verification Plan（验证与验收）
            1. **自动化回归**：执行 `pnpm build && pnpm test:e2e`，验证三语首屏零 Hydration Warning。
            2. **灰度实测**：放量 10% 观察 30 分钟 Prometheus Web Vitals（`LCP < 1.2s`、`5xx < 0.1%`）后再推全量。
            """,
            """
            # 官網邊緣快取與首頁 SSR 重構執行方案

            > [!IMPORTANT]
            > 本次改造保留舊版靜態資源包 100% 線上備援，所有金絲雀流量均透過 Edge Worker 依 Cookie 雜湊切流，偵測到 P95 LCP 超標或 5xx 升高可在 5 秒內自動熔斷回滾。

            ## 一、線上實測基線與目標指標

            | 觀測指標 | 目前基線（近 7 天 P75） | 目標驗收值 |
            | --- | ---: | ---: |
            | 首頁 LCP | `2.64 s` | **`< 1.20 s`** |
            | 首屏關鍵 JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | 邊緣快取命中率 | `61.4%` | **`>= 92.0%`** |
            | 異常回滾耗時 | 手動切流 ~8 min | **`< 5 s` 自動回退** |

            ## 二、分模組改動清單

            ### 1. Edge Worker 金絲雀路由層
            - **[MODIFY] `worker/edge_router.ts`**：實作 `10% → 50% → 100%` 確定性金絲雀分桶配置，注入 `X-Mgy-Variant` 回應標頭便於觀測。
            - **[NEW] `worker/circuit_breaker.ts`**：採樣邊緣 5xx 比率與 TTFB，超過門檻自動將流量切回靜態源站。

            ### 2. Next.js 16 App Router 串流渲染
            - **[MODIFY] `web/app/page.tsx`**：將 Hero 與即時特性比較拆分為獨立 Server Component，開啟 `revalidate = 60` 邊緣 ISR。
            - **[MODIFY] `web/next.config.ts`**：剔除非首屏多語系套件與冗餘字體預載，壓縮核心套件至 `< 95 KB gzip`。

            > [!CAUTION]
            > 切流前務必核對 CDN 快取鍵包含 `Accept-Language`（`zh` / `en` / `ja`），避免跨語系 HTML 互相污染快取。

            ## 三、Verification Plan（驗證與驗收）
            1. **自動化迴歸**：執行 `pnpm build && pnpm test:e2e`，驗證各語系首屏零 Hydration Warning。
            2. **金絲雀實測**：切流 10% 觀察 30 分鐘 Prometheus Web Vitals（`LCP < 1.2s`、`5xx < 0.1%`）後再推全量。
            """,
            """
            # Edge SSR & Canary Caching Implementation Plan

            > [!IMPORTANT]
            > The legacy static bundle stays warm as a 100% fallback. Canary buckets route deterministically via Edge Worker cookie hashing with automated 5-second circuit-breaker rollback.

            ## 1. Baseline Metrics & Acceptance Gates

            | Metric | Current 7d P75 | Target Gate |
            | --- | ---: | ---: |
            | Home LCP | `2.64 s` | **`< 1.20 s`** |
            | Critical JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | Edge Cache Hit Ratio | `61.4%` | **`>= 92.0%`** |
            | Rollback Time | Manual ~8 min | **`< 5 s` auto-revert** |

            ## 2. Proposed Changes

            ### Edge Worker Routing Layer
            - **[MODIFY] `worker/edge_router.ts`**: Deterministic `10% → 50% → 100%` canary routing with `X-Mgy-Variant` telemetry headers.
            - **[NEW] `worker/circuit_breaker.ts`**: Auto-reverts traffic to static origin if 5xx > 0.2% or P95 LCP > 1.8s.

            ### Next.js 16 Streaming SSR
            - **[MODIFY] `web/app/page.tsx`**: Split Hero and live feature matrix into streaming Server Components with `revalidate = 60` ISR.
            - **[MODIFY] `web/next.config.ts`**: Trim off-fold locale bundles to keep critical JS under `95 KB gzip`.

            > [!CAUTION]
            > Ensure the CDN cache key varies by `Accept-Language` (`en` / `ja` / `zh`) before shifting traffic so localized HTML never collides in edge cache.

            ## 3. Verification Plan
            1. **Automated Suite**: Run `pnpm build && pnpm test:e2e` across all 3 locales with zero hydration warnings.
            2. **Canary Soak**: Hold 10% traffic for 30 minutes while verifying Prometheus Web Vitals (`LCP < 1.2s`, `5xx < 0.1%`) before full promotion.
            """,
            """
            # Edge SSR・カナリアキャッシュ刷新 実装計画書

            > [!IMPORTANT]
            > 現行の静的バンドルは 100% フォールバック待機させたまま、Edge Worker の Cookie ハッシュで段階切替します。P95 LCP 悪化や 5xx 増加時は 5 秒以内に自動ロールバックします。

            ## 1. 現行実測ベースラインと目標ゲート

            | 観測指標 | 現行 7 日間 P75 | 目標受け入れ基準 |
            | --- | ---: | ---: |
            | トップ LCP | `2.64 s` | **`< 1.20 s`** |
            | 初期 JS 容量 | `184 KB gzip` | **`< 95 KB gzip`** |
            | エッジキャッシュヒット率 | `61.4%` | **`>= 92.0%`** |
            | 異常時ロールバック | 手動 約8分 | **`< 5 s` 自動復帰** |

            ## 2. モジュール別変更計画

            ### Edge Worker ルーティング層
            - **[MODIFY] `worker/edge_router.ts`**：`10% → 50% → 100%` の決定的カナリア振り分けと `X-Mgy-Variant` 計測ヘッダを追加。
            - **[NEW] `worker/circuit_breaker.ts`**：5xx > 0.2% または P95 LCP > 1.8s を検知した際、5 秒以内に静的オリジンへ自動切替。

            ### Next.js 16 ストリーミング SSR
            - **[MODIFY] `web/app/page.tsx`**：Hero と機能比較を Server Component 分離し、`revalidate = 60` のエッジ ISR を適用。
            - **[MODIFY] `web/next.config.ts`**：初期バンドルから非表示ロケールを除外し `95 KB gzip` 未満を維持。

            > [!CAUTION]
            > 配信開始前に CDN キャッシュキーへ `Accept-Language`（`ja` / `en` / `zh`）を含め、多言語 HTML のキャッシュ混在を防止してください。

            ## 3. 検証計画（Verification Plan）
            1. **自動テスト**：`pnpm build && pnpm test:e2e` を 3 言語で実行し Hydration 警告ゼロを確認。
            2. **カナリア監視**：10% 配信を 30 分継続し Prometheus で `LCP < 1.2s`・`5xx < 0.1%` を確認後に全量切替。
            """,
            """
            # Edge SSR ve Canary Önbellek Uygulama Planı

            > [!IMPORTANT]
            > Mevcut statik paket %100 yedek olarak sıcak tutulur. Canary dilimleri Edge Worker çerez özetiyle deterministik yönlendirilir; P95 LCP aşımı veya 5xx artışında 5 saniye içinde otomatik geri alma devreye girer.

            ## 1. Baz Metrikler ve Kabul Kapıları

            | Metrik | Mevcut 7g P75 | Hedef Kapı |
            | --- | ---: | ---: |
            | Ana Sayfa LCP | `2.64 s` | **`< 1.20 s`** |
            | Kritik JS | `184 KB gzip` | **`< 95 KB gzip`** |
            | Edge Önbellek İsabeti | `%61,4` | **`>= %92,0`** |
            | Geri Alma Süresi | Manuel ~8 dk | **`< 5 s` otomatik geri alma** |

            ## 2. Önerilen Değişiklikler

            ### Edge Worker Yönlendirme Katmanı
            - **[MODIFY] `worker/edge_router.ts`**: `X-Mgy-Variant` telemetri başlıklarıyla deterministik `%10 → %50 → %100` canary yönlendirmesi.
            - **[NEW] `worker/circuit_breaker.ts`**: 5xx > %0,2 veya P95 LCP > 1.8s olduğunda trafiği otomatik olarak statik kaynağa geri döndürür.

            ### Next.js 16 Akışlı SSR
            - **[MODIFY] `web/app/page.tsx`**: Hero ve canlı özellik matrisini `revalidate = 60` ISR ile akışlı Server Component'lara ayırır.
            - **[MODIFY] `web/next.config.ts`**: Kritik JS boyutunu `95 KB gzip` altında tutmak için ilk ekran dışı dil paketlerini kırpar.

            > [!CAUTION]
            > Trafik geçişinden önce CDN önbellek anahtarının `Accept-Language` (`tr` / `en` / `ja` / `zh`) başlığına göre ayrıştığını doğrulayın; aksi halde yerelleştirilmiş HTML önbellekte çakışabilir.

            ## 3. Doğrulama Planı
            1. **Otomatik Test Paketi**: Tüm dillerde sıfır Hydration uyarısıyla `pnpm build && pnpm test:e2e` çalıştır.
            2. **Canary İzleme**: Tam geçiş öncesi 30 dakika boyunca %10 trafikte Prometheus Web Vitals (`LCP < 1.2s`, `5xx < %0,1`) doğrulaması yap.
            """
        )
    }

    static var notebookJSON: String {
        let heading = Self.t("# 带交易成本的多资产 Kelly 仓位模拟", "# 含交易成本的多資產 Kelly 倉位模擬", "# Multi-Asset Kelly Allocation with Transaction Costs", "# 取引コスト込みマルチアセット・ケリー配分シミュレーション", "# İşlem Maliyetli Çoklu Varlık Kelly Dağılımı")
        let desc = Self.t(
            "测试不同缩放因子 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ 下的净值曲线与最大回撤。",
            "測試不同縮放因子 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ 下的淨值曲線與最大回撤。",
            "Simulate equity curves and max drawdown across fractional Kelly scalars $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$.",
            "スケーリング係数 $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ ごとの資産推移と最大ドローダウンを比較。",
            "Kısmi Kelly katsayıları $\\\\gamma \\\\in \\\\{0.25, 0.5, 1.0\\\\}$ için özsermaye eğrilerini ve maksimum düşüşü simüle eder."
        )
        return """
        {
          "nbformat": 4,
          "nbformat_minor": 5,
          "metadata": {
            "kernelspec": { "display_name": "Python 3.12 (quant)", "language": "python", "name": "python3" },
            "language_info": { "name": "python", "version": "3.12.4" }
          },
          "cells": [
            {
              "cell_type": "markdown",
              "metadata": {},
              "source": [
                "\(heading)\\n",
                "\(desc)"
              ]
            },
            {
              "cell_type": "code",
              "execution_count": 1,
              "metadata": {},
              "outputs": [
                {
                  "name": "stdout",
                  "output_type": "stream",
                  "text": [
                    "gamma=0.25 -> CAGR: 11.2% | MaxDD: -7.4% | Sharpe: 1.62\\n",
                    "gamma=0.50 -> CAGR: 18.6% | MaxDD: -15.9% | Sharpe: 1.61\\n",
                    "gamma=1.00 -> CAGR: 24.8% | MaxDD: -34.2% | Sharpe: 1.48\\n"
                  ]
                }
              ],
              "source": [
                "import numpy as np\\n",
                "for gamma in [0.25, 0.5, 1.0]:\\n",
                "    print(f'gamma={gamma:.2f} evaluated')"
              ]
            }
          ]
        }
        """
    }

    static func salesChartPNG() -> Data {
        let size = CGSize(width: 960, height: 540)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let renderer = UIGraphicsImageRenderer(size: size, format: format)
        let img = renderer.image { ctx in
            let cg = ctx.cgContext
            UIColor.white.setFill()
            cg.fill(CGRect(origin: .zero, size: size))

            let titleAttrs: [NSAttributedString.Key: Any] = [
                .font: UIFont.boldSystemFont(ofSize: 28),
                .foregroundColor: UIColor(white: 0.12, alpha: 1)
            ]
            Self.t("2026 Q1 - Q3 各区域销售额趋势（万元）", "2026 Q1 - Q3 各區域銷售額趨勢（萬元）", "2026 Q1 - Q3 Regional Revenue ($K USD)", "2026 Q1 - Q3 エリア別売上推移（百万円）", "2026 Q1-Q3 Bölgesel Gelir ($K)").draw(at: CGPoint(x: 48, y: 34), withAttributes: titleAttrs)

            let quarters = ["Q1", "Q2", "Q3"]
            let east: [CGFloat] = [240, 288, 356]
            let south: [CGFloat] = [195, 224, 271]
            let north: [CGFloat] = [162, 175, 209]
            let colors = [
                UIColor(red: 0.18, green: 0.45, blue: 0.92, alpha: 1),
                UIColor(red: 0.16, green: 0.69, blue: 0.56, alpha: 1),
                UIColor(red: 0.96, green: 0.60, blue: 0.18, alpha: 1)
            ]

            let chartRect = CGRect(x: 72, y: 112, width: 820, height: 340)
            cg.setStrokeColor(UIColor(white: 0.9, alpha: 1).cgColor)
            cg.setLineWidth(1)
            for step in 0...4 {
                let y = chartRect.maxY - chartRect.height * CGFloat(step) / 4.0
                cg.move(to: CGPoint(x: chartRect.minX, y: y))
                cg.addLine(to: CGPoint(x: chartRect.maxX, y: y))
                cg.strokePath()
                let label = "\(step * 100)"
                label.draw(
                    at: CGPoint(x: 24, y: y - 10),
                    withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor.gray]
                )
            }

            let groupW = chartRect.width / CGFloat(quarters.count)
            for (idx, q) in quarters.enumerated() {
                let vals = [east[idx], south[idx], north[idx]]
                let barW: CGFloat = 46
                let startX = chartRect.minX + groupW * CGFloat(idx) + (groupW - barW * 3 - 20) / 2
                for (b, val) in vals.enumerated() {
                    let h = chartRect.height * (val / 400.0)
                    let r = CGRect(x: startX + CGFloat(b) * (barW + 10), y: chartRect.maxY - h, width: barW, height: h)
                    colors[b].setFill()
                    UIBezierPath(roundedRect: r, cornerRadius: 6).fill()
                    "\(Int(val))".draw(
                        at: CGPoint(x: r.minX + 8, y: r.minY - 22),
                        withAttributes: [.font: UIFont.boldSystemFont(ofSize: 14), .foregroundColor: UIColor.darkGray]
                    )
                }
                q.draw(
                    at: CGPoint(x: chartRect.minX + groupW * CGFloat(idx) + groupW / 2 - 14, y: chartRect.maxY + 14),
                    withAttributes: [.font: UIFont.boldSystemFont(ofSize: 18), .foregroundColor: UIColor.darkGray]
                )
            }

            let legends = [Self.t("华东区", "北部區", "West", "関東", "Marmara"), Self.t("华南区", "中部區", "East", "関西", "Ege"), Self.t("华北区", "南部區", "Central", "中部", "Anadolu")]
            for (idx, title) in legends.enumerated() {
                let lx = 600 + CGFloat(idx) * 105
                colors[idx].setFill()
                UIBezierPath(roundedRect: CGRect(x: lx, y: 40, width: 16, height: 16), cornerRadius: 4).fill()
                title.draw(at: CGPoint(x: lx + 22, y: 38), withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray])
            }
        }
        return img.pngData() ?? Data()
    }

    static func invoiceJPEG(
        title: String,
        shop: String,
        items: [(String, String)],
        total: String,
        no: String
    ) -> Data {
        let size = CGSize(width: 720, height: 480)
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1
        let renderer = UIGraphicsImageRenderer(size: size, format: format)
        let img = renderer.image { ctx in
            let cg = ctx.cgContext
            UIColor(red: 0.99, green: 0.98, blue: 0.95, alpha: 1).setFill()
            cg.fill(CGRect(origin: .zero, size: size))

            let border = CGRect(x: 24, y: 24, width: size.width - 48, height: size.height - 48)
            UIColor(red: 0.72, green: 0.24, blue: 0.22, alpha: 0.85).setStroke()
            let path = UIBezierPath(roundedRect: border, cornerRadius: 10)
            path.lineWidth = 3
            path.stroke()

            title.draw(
                at: CGPoint(x: 48, y: 48),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 26), .foregroundColor: UIColor(red: 0.72, green: 0.2, blue: 0.18, alpha: 1)]
            )
            no.draw(
                at: CGPoint(x: 470, y: 54),
                withAttributes: [.font: UIFont.monospacedSystemFont(ofSize: 16, weight: .semibold), .foregroundColor: UIColor.darkGray]
            )
            Self.t("销方：\(shop)", "開立商戶：\(shop)", "Merchant: \(shop)", "発行元：\(shop)", "Satıcı: \(shop)").draw(
                at: CGPoint(x: 48, y: 102),
                withAttributes: [.font: UIFont.systemFont(ofSize: 20), .foregroundColor: UIColor.black]
            )

            cg.setStrokeColor(UIColor(white: 0.8, alpha: 1).cgColor)
            cg.move(to: CGPoint(x: 48, y: 144))
            cg.addLine(to: CGPoint(x: size.width - 48, y: 144))
            cg.strokePath()

            for (i, (itemName, price)) in items.enumerated() {
                let y = CGFloat(168 + i * 44)
                itemName.draw(at: CGPoint(x: 52, y: y), withAttributes: [.font: UIFont.systemFont(ofSize: 19), .foregroundColor: UIColor.darkGray])
                price.draw(at: CGPoint(x: 560, y: y), withAttributes: [.font: UIFont.monospacedSystemFont(ofSize: 19, weight: .medium), .foregroundColor: UIColor.black])
            }

            cg.move(to: CGPoint(x: 48, y: 344))
            cg.addLine(to: CGPoint(x: size.width - 48, y: 344))
            cg.strokePath()

            Self.t("价税合计：\(total)", "含稅總計：\(total)", "Total (incl. tax): \(total)", "税込合計：\(total)", "Toplam (KDV dahil): \(total)").draw(
                at: CGPoint(x: 48, y: 372),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 26), .foregroundColor: UIColor(red: 0.72, green: 0.2, blue: 0.18, alpha: 1)]
            )

            // Receipt verification stamp
            let stampRect = CGRect(x: 520, y: 332, width: 120, height: 84)
            UIColor(red: 0.82, green: 0.18, blue: 0.18, alpha: 0.7).setStroke()
            let oval = UIBezierPath(ovalIn: stampRect)
            oval.lineWidth = 3
            oval.stroke()
            Self.t("发票专用章", "發票專用章", "VERIFIED", "領収済", "ONAYLI").draw(
                at: CGPoint(x: 536, y: 363),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 16), .foregroundColor: UIColor(red: 0.82, green: 0.18, blue: 0.18, alpha: 0.8)]
            )
        }
        return img.jpegData(compressionQuality: 0.88) ?? Data()
    }

    static func reportPDF(chartPNG: Data) -> Data {
        let bounds = CGRect(x: 0, y: 0, width: 612, height: 792)
        let renderer = UIGraphicsPDFRenderer(bounds: bounds)
        let chartImg = UIImage(data: chartPNG)

        return renderer.pdfData { ctx in
            // Page 1: Cover
            ctx.beginPage()
            UIColor(red: 0.10, green: 0.16, blue: 0.30, alpha: 1).setFill()
            ctx.cgContext.fill(CGRect(x: 0, y: 0, width: 612, height: 220))
            Self.t("2026 Q3 季度销售经营分析报告", "2026 Q3 季度銷售營運分析報告", "2026 Q3 Sales Performance Report", "2026 Q3 四半期売上パフォーマンス報告書", "2026 Q3 Satış Performans Raporu").draw(
                at: CGPoint(x: 48, y: 78),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 28), .foregroundColor: UIColor.white]
            )
            Self.t("编制部门：数据分析台  |  报告周期：2026.07 - 2026.09", "編製部門：資料分析中心  |  報告週期：2026.07 - 2026.09", "Prepared by Analytics Hub  |  Period: Jul – Sep 2026", "作成：データ分析ハブ  |  対象期間：2026.07 - 2026.09", "Veri Analiz Merkezi  |  Dönem: Tem – Eyl 2026").draw(
                at: CGPoint(x: 48, y: 126),
                withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor(white: 0.86, alpha: 1)]
            )
            Self.t(
                """
                执行摘要：

                • 全公司 Q3 总体营收 836 万元，环比 Q2（687 万）增长 +21.7%。
                • 华东大区大客户续约率达到 94%，拉动综合客单价提升 4.2%。
                • 华南渠道合作伙伴贡献占比达到 38%，需于 Q4 扩充交付实施力量。
                • 华北受能源集团项目集中验收带动，Q3 同比增长实现反超。
                """,
                """
                執行摘要：

                • 全公司 Q3 總體營收 836 萬元，較 Q2（687 萬）季增 +21.7%。
                • 北部區域大型客戶續約率達 94%，帶動綜合客單價提升 4.2%。
                • 中部通路合作夥伴貢獻佔比達 38%，需於 Q4 擴充交付導入人力。
                • 南部受能源集團專案集中驗收帶動，Q3 年增表現反超預期。
                """,
                """
                Executive Summary:

                • Total Q3 revenue reached $836K, up +21.7% QoQ vs. Q2 ($687K).
                • West Coast enterprise renewal hit 94%, lifting ACV by +4.2%.
                • East Coast partner channel share reached 38%, motivating Q4 onboarding hires.
                • Central exceeded forecast following two late-quarter energy rollouts.
                """,
                """
                エグゼクティブサマリー：

                • 全社 Q3 売上は 836 百万円、Q2（687 百万円）比で +21.7% 成長。
                • 関東エリアの大口継続率が 94% に達し、平均単価 +4.2% に寄与。
                • 関西パートナー経由比率が 38% へ伸長、Q4 の導入体制拡充が必要。
                • 中部は四半期末の大型案件 2 件により計画を超過達成。
                """,
                """
                Yönetici Özeti:

                • Toplam Q3 geliri $836K'ya ulaşarak Q2'ye ($687K) göre +%21,7 çeyreklik artış gösterdi.
                • Marmara kurumsal yenileme oranı %94'e çıktı ve ortalama sözleşme değerini +%4,2 yükseltti.
                • Ege iş ortağı kanalı payı %38'e ulaştı; Q4 için kurulum mühendisi alımı planlandı.
                • Anadolu, çeyrek sonundaki iki büyük enerji projesiyle yıllık büyüme hedefini aştı.
                """
            ).draw(
                in: CGRect(x: 48, y: 268, width: 516, height: 420),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )

            // Page 2: Visual Chart
            ctx.beginPage()
            Self.t("第二部分 · 区域业绩增长趋势图", "第二部分 · 區域業績成長趨勢圖", "Section 2 · Regional Revenue Trend", "第 2 部 · エリア別売上成長トレンド", "Bölüm 2 · Bölgesel Gelir Trendi").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            if let chartImg {
                chartImg.draw(in: CGRect(x: 48, y: 112, width: 516, height: 290))
            }
            Self.t(
                "图表解读：三个大区均保持连续两个季度环比正增长，其中华东 Q3 单季营收达 356 万元，创历史新高；华南渠道放量显著。",
                "圖表解讀：三大區域均維持連續兩季季增正成長，其中北部區 Q3 單季營收達 356 萬元，創歷史新高；中部通路成長顯著。",
                "Takeaway: All three regions grew sequentially for two straight quarters, led by West Coast ($356K) at a new quarterly record.",
                "ポイント：全 3 エリアが 2 四半期連続で増収を達成。特に関東エリアは Q3 単体で 356 百万円と過去最高を更新しました。",
                "Özet: Üç bölgenin tamamı art arda iki çeyrek büyüdü; Marmara ($356K) yeni çeyrek rekoruna ulaştı."
            ).draw(
                in: CGRect(x: 48, y: 428, width: 516, height: 180),
                withAttributes: [.font: UIFont.systemFont(ofSize: 15), .foregroundColor: UIColor.darkGray]
            )

            // Page 3: Regional Breakdown
            ctx.beginPage()
            Self.t("第三部分 · 各区域关键经营指标明细", "第三部分 · 各區域關鍵營運指標明細", "Section 3 · Regional KPI Breakdown", "第 3 部 · エリア別主要 KPI 詳細", "Bölüm 3 · Bölgesel KPI Kırılımı").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            Self.t(
                """
                1. 华东区：Q3 营收 356 万，订单数 2,590 单，客单价 ¥1,374（最高）。
                2. 华南区：Q3 营收 271 万，订单数 2,030 单，渠道贡献占比 38%。
                3. 华北区：Q3 营收 209 万，订单数 1,610 单，同比增速回升至 +19.4%。
                """,
                """
                1. 北部區：Q3 營收 356 萬，訂單數 2,590 筆，客單價 NT$1,374（最高）。
                2. 中部區：Q3 營收 271 萬，訂單數 2,030 筆，通路貢獻佔比 38%。
                3. 南部區：Q3 營收 209 萬，訂單數 1,610 筆，年增率回升至 +19.4%。
                """,
                """
                1. West Coast: $356K Q3 revenue, 2,590 orders, $1,374 ACV (highest).
                2. East Coast: $271K Q3 revenue, 2,030 orders, 38% partner contribution.
                3. Central: $209K Q3 revenue, 1,610 orders, YoY growth accelerating to +19.4%.
                """,
                """
                1. 関東エリア：Q3 売上 356 百万円、注文 2,590 件、平均単価 ¥13,740（最高）。
                2. 関西エリア：Q3 売上 271 百万円、注文 2,030 件、パートナー比率 38%。
                3. 中部エリア：Q3 売上 209 百万円、注文 1,610 件、前年比成長率 +19.4% へ加速。
                """,
                """
                1. Marmara: $356K Q3 geliri, 2.590 sipariş, $1.374 ortalama sepet (en yüksek).
                2. Ege: $271K Q3 geliri, 2.030 sipariş, %38 iş ortağı kanal katkısı.
                3. Anadolu: $209K Q3 geliri, 1.610 sipariş, yıllık büyüme +%19,4 seviyesine hızlandı.
                """
            ).draw(
                in: CGRect(x: 48, y: 112, width: 516, height: 320),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )

            // Page 4: Q4 Action Plan
            ctx.beginPage()
            Self.t("第四部分 · Q4 行动建议与资源排期", "第四部分 · Q4 行動建議與資源排程", "Section 4 · Q4 Action Plan", "第 4 部 · Q4 アクションプラン", "Bölüm 4 · Q4 Eylem Planı").draw(
                at: CGPoint(x: 48, y: 54),
                withAttributes: [.font: UIFont.boldSystemFont(ofSize: 22), .foregroundColor: UIColor.black]
            )
            Self.t(
                """
                • 11 月 15 日前完成华南 4 名专职交付工程师补充，缓解伙伴排期压力。
                • 11 月 30 日前发布《2027 年度大客户分层续约政策手册》。
                • 引入自动化对账仪表盘，压缩月结数据分析耗时 50%。
                """,
                """
                • 11 月 15 日前完成中部 4 名專職交付工程師擴編，緩解夥伴排程壓力。
                • 11 月 30 日前發布《2027 年度大型客戶分級續約政策手冊》。
                • 導入自動化對帳儀表板，壓縮月結資料分析耗時 50%。
                """,
                """
                • Hire 4 dedicated solutions engineers in the East region by November 15.
                • Finalize the 2027 tiered enterprise renewal playbook by November 30.
                • Roll out automated reconciliation dashboards to cut month-end reporting time by 50%.
                """,
                """
                • 11 月 15 日までに関西専任ソリューションエンジニア 4 名を増員し導入待ちを解消。
                • 11 月 30 日までに 2027 年度エンタープライズ継続ガイドラインを策定。
                • 自動照合ダッシュボードを導入し、月次レポート集計工数を 50% 削減。
                """,
                """
                • 15 Kasım'a kadar Ege bölgesi için 4 özel çözüm mühendisi işe al.
                • 30 Kasım'a kadar 2027 kademeli kurumsal yenileme rehberini tamamla.
                • Ay sonu raporlama süresini %50 kısaltmak için otomatik mutabakat panosunu devreye al.
                """
            ).draw(
                in: CGRect(x: 48, y: 112, width: 516, height: 320),
                withAttributes: [.font: UIFont.systemFont(ofSize: 16), .foregroundColor: UIColor.darkGray]
            )
        }
    }
}
