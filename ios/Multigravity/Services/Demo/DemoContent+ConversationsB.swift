import Foundation
import UIKit

extension DemoGateway {
    static func buildDemoConversationsPartB(now: Date) -> (
        c05Redesign: Conversation,
        c06Invoice: Conversation,
        c13WorkflowApproval: Conversation,
        c14Running: Conversation,
        c15Overflow: Conversation,
        c07Python: Conversation,
        c16Notebook: Conversation,
        c08LoginStyle: Conversation,
        c09Chat: Conversation
    ) {
        func ago(minutes m: Double) -> Date { now.addingTimeInterval(-m * 60) }
        func isoAgo(minutes m: Double) -> String { Self.iso(ago(minutes: m)) }

        // 9. Authentic Antigravity Implementation Plan + Mermaid + Proceed Approval Card (Multigravity)
        let c05Redesign = Conversation(
            id: "demo-0005-redesign",
            title: Self.t("边缘网关缓存与 SSR 架构重构", "邊緣閘道快取與 SSR 架構重構", "Edge SSR & canary caching plan", "Edge SSR・カナリアキャッシュ刷新計画", "Edge SSR ve canary önbellek mimari planı", vi: "Kế hoạch bộ nhớ đệm biên SSR & canary", ko: "엣지 SSR 및 카나리 캐싱 아키텍처", ptBR: "Plano de SSR de borda e cache canário", ru: "План Edge SSR и канареечного кэша", es: "Plan de Edge SSR y caché canario", de: "Edge-SSR- & Canary-Caching-Plan", fr: "Plan cache canari et SSR en périphérie", id: "Rencana cache canary & Edge SSR", th: "แผนปรับสถาปัตยกรรมแคช Edge SSR และ Canary", it: "Piano Edge SSR e caching canary", pl: "Plan cache Edge SSR i wdrożenia canary", ar: "خطة تخزين SSR المؤقت على الحافة", uk: "План крайового кешування SSR", he: "תוכנית מטמון קצה עבור SSR", ms: "Pelan Cache Pinggir SSR"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("14秒", "14秒", "14s", "14秒", "14 sn"),
            messages: [
                Self.userMsg(
                    id: "c05-u0",
                    step: 0,
                    text: Self.t("/plan 帮我先梳理官网边缘缓存与首页 SSR 改造方案，输出 `implementation_plan.md` 列出基线指标、灰度切流拓扑和回滚门禁，我审完点 Proceed 再动手。", "/plan 幫我先梳理官網邊緣快取與首頁 SSR 改造方案，輸出 `implementation_plan.md` 列出基線指標、金絲雀切流拓樸與回滾門檻，我審完點 Proceed 再動手。", "/plan Draft an `implementation_plan.md` for our Edge SSR & canary caching rollout with real LCP baselines, routing topology, and rollback gates before editing code.", "/plan コード変更の前に、公式サイトの Edge SSR とカナリアキャッシュ導入に向けた `implementation_plan.md`（実測ベースライン・切替構成・ロールバック条件）を作って。レビューして Proceed を押したら実装に入ろう。", "/plan Kod değişikliğine başlamadan önce Edge SSR ve canary önbellek geçişi için gerçek LCP baz değerlerini, yönlendirme topolojisini ve geri alma kapılarını içeren `implementation_plan.md` hazırla; inceleyip Devam Et'e basınca geçelim."),
                    timestamp: isoAgo(minutes: 18),
                    slashCommands: [["name": "plan", "description": Self.t("先拆解架构、关键路径与风险，确认后再动手改代码", "先拆解架構、關鍵路徑與風險，確認後再動手修改程式碼", "Plan carefully before executing a task", "実装前に構成・マイルストーン・リスクを整理して合意形成", "Koda dokunmadan önce mimariyi, kritik yolu ve riskleri planlar")]]
                ),
                Self.toolMsg(
                    id: "c05-t1",
                    step: 1,
                    tools: ["read_file", "grep_search", "write_file"],
                    thinking: Self.t("汇总近 7 天 Cloudflare Web Vitals 基线与当前静态打包产物体积，拆解 Edge Worker 灰度路由、ISR 60s 缓存与 5 秒自动回退方案写入 implementation_plan.md。", "彙整近 7 天 Cloudflare Web Vitals 基線與目前靜態打包檔案大小，拆解 Edge Worker 金絲雀路由、ISR 60s 快取與 5 秒自動回退方案寫入 implementation_plan.md。", "Analyzing 7-day Web Vitals baseline and bundle footprint; structuring Edge Worker canary routing, 60s ISR cache, and 5s auto-rollback inside implementation_plan.md.", "直近 7 日間の Web Vitals ベースラインとバンドル構成を分析し、Edge Worker カナリア配信・60秒 ISR・5秒自動ロールバックを `implementation_plan.md` にまとめます。", "Son 7 günlük Web Vitals baz değerleri ve paket boyutu analiz ediliyor; Edge Worker canary yönlendirmesi, 60 sn ISR önbelleği ve 5 sn otomatik geri alma planı implementation_plan.md içine yapılandırılıyor."),
                    thinkingDuration: "7.8s",
                    toolDetails: [
                        ["name": "read_file", "summary": "web/next.config.ts & worker/edge_router.ts", "status": "done", "duration": "0.3s", "stepIndex": 1],
                        ["name": "write_file", "summary": "brain/demo-0005/implementation_plan.md (RequestFeedback=true)", "status": "done", "duration": "0.4s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c05-a2",
                    step: 2,
                    model: "gemini-4-neon-xhigh",
                    modelName: "Gemini 4 Neon (XHigh)",
                    text: Self.t(
                        """
                        已完成基线审计并起草实施计划 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md)，核心灰度切流拓扑如下：

                        ```mermaid
                        graph TD
                            U[访客流量] --> EDGE[Edge Worker]
                            EDGE -->|10% 灰度| NEW[Next.js 16 SSR]
                            EDGE -->|90% 基线| OLD[静态资源包]
                            NEW -->|LCP 达标| PROMOTE[全量 100%]
                        ```

                        | 指标 | 基线 P75 | 目标 |
                        | --- | ---: | ---: |
                        | 首页 LCP | `2.64 s` | **`1.20 s`** |
                        | 核心 JS | `184 KB` | **`95 KB`** |
                        | 异常回退 | `~8 min` | **`5 s`** |

                        请审阅上方计划文档，确认无误后点击下方 **Proceed** 启动分阶段编码与自动化验收。
                        """,
                        """
                        已完成基線稽核並起草執行計畫 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md)，核心金絲雀切流拓樸如下：

                        ```mermaid
                        graph TD
                            U[訪客流量] --> EDGE[Edge Worker]
                            EDGE -->|10% 金絲雀| NEW[Next.js 16 SSR]
                            EDGE -->|90% 基線| OLD[靜態資源包]
                            NEW -->|LCP 達標| PROMOTE[全量 100%]
                        ```

                        | 指標 | 基線 P75 | 目標 |
                        | --- | ---: | ---: |
                        | 首頁 LCP | `2.64 s` | **`1.20 s`** |
                        | 核心 JS | `184 KB` | **`95 KB`** |
                        | 異常回退 | `~8 min` | **`5 s`** |

                        請審閱上方計畫文件，確認無誤後點擊下方 **Proceed** 啟動分階段開發與自動化驗收。
                        """,
                        """
                        Baseline audit complete and implementation plan drafted in [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md). Core canary routing pipeline:

                        ```mermaid
                        graph TD
                            U[Visitor Traffic] --> EDGE[Edge Worker]
                            EDGE -->|10% Canary| NEW[Next.js 16 SSR]
                            EDGE -->|90% Baseline| OLD[Static Bundle]
                            NEW -->|LCP Pass| PROMOTE[Promote 100%]
                        ```

                        | Metric | P75 Now | Target |
                        | --- | ---: | ---: |
                        | Home LCP | `2.64 s` | **`1.20 s`** |
                        | Crit. JS | `184 KB` | **`95 KB`** |
                        | Rollback | `~8 min` | **`5 s`** |

                        Review the artifact above and tap **Proceed** below to begin phased implementation.
                        """,
                        """
                        ベースライン調査を完了し、実装計画書 [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md) を作成しました。カナリア切替フローは以下のとおりです：

                        ```mermaid
                        graph TD
                            U[アクセス流入] --> EDGE[Edge Worker]
                            EDGE -->|10% カナリア| NEW[Next.js 16 SSR]
                            EDGE -->|90% 現行| OLD[静的バンドル]
                            NEW -->|LCP 合格| PROMOTE[全量 100%]
                        ```

                        | 指標 | 現行 P75 | 目標 |
                        | --- | ---: | ---: |
                        | LCP | `2.64 s` | **`1.20 s`** |
                        | 初期 JS | `184 KB` | **`95 KB`** |
                        | 切り戻し | `約8分` | **`5 s`** |

                        計画書をご確認のうえ、問題なければ下の **Proceed** をタップして段階的実装を開始してください。
                        """,
                        """
                        Baz değer denetimi tamamlandı ve uygulama planı [implementation_plan.md](file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md) dosyasına yazıldı. Temel canary yönlendirme akışı:

                        ```mermaid
                        graph TD
                            U[Ziyaretçi Trafiği] --> EDGE[Edge Worker]
                            EDGE -->|%10 Canary| NEW[Next.js 16 SSR]
                            EDGE -->|%90 Mevcut| OLD[Statik Paket]
                            NEW -->|LCP Geçti| PROMOTE[Tam Geçiş %100]
                        ```

                        | Metrik | Mevcut P75 | Hedef |
                        | --- | ---: | ---: |
                        | Ana Sayfa LCP | `2.64 s` | **`1.20 s`** |
                        | Kritik JS | `184 KB` | **`95 KB`** |
                        | Geri Alma | `~8 dk` | **`5 s`** |

                        Yukarıdaki plan çıktısını inceleyin ve aşamalı uygulamayı başlatmak için aşağıdaki **Devam Et** düğmesine dokunun.
                        """
                    ),
                    artifacts: [
                        [
                            "uri": "file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md",
                            "title": Self.t("Implementation Plan", "Implementation Plan", "Implementation Plan", "Implementation Plan", "Uygulama Planı"),
                            "summary": Self.t("官网 Edge Worker 10%→100% 灰度切流、Next.js 16 流式 SSR + 60s ISR 缓存与 5 秒自动熔断回滚实施方案（含验证计划）。", "官網 Edge Worker 10%→100% 金絲雀切流、Next.js 16 串流 SSR + 60s ISR 快取與 5 秒自動熔斷回滾執行方案（含驗證計畫）。", "Phased Edge Worker 10%→100% canary rollout, Next.js 16 streaming SSR + 60s ISR cache, and 5s automated rollback plan.", "Edge Worker 10%→100% カナリア配信・Next.js 16 ストリーミング SSR + 60秒 ISR キャッシュ・5秒自動ロールバック実装計画。", "Aşamalı Edge Worker %10→%100 canary dağıtımı, Next.js 16 akışlı SSR + 60 sn ISR önbelleği ve 5 sn otomatik geri alma planı."),
                            "requestFeedback": true,
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 14)
                )
            ],
            pendingInteraction: nil,
            canProceed: true,
            proceedArtifactUri: "file:///Users/demo/.gemini/antigravity/brain/demo-0005/implementation_plan.md",
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 14),
            unread: true,
            pinned: false,
            modelId: "gemini-4-neon-xhigh",
            modelName: "Gemini 4 Neon (XHigh)",
            startedAt: isoAgo(minutes: 18),
            contextMeter: Self.meter(used: 156_200, maxTokens: 512_000, tps: 131.4, ttft: 7.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 10. Receipt OCR with 2 Image Previews & Reconciliation Table
        let c06Invoice = Conversation(
            id: "demo-0006-invoice",
            title: Self.t("差旅发票 OCR 识别与报销汇总", "差旅發票 OCR 辨識與報帳彙整", "Travel receipt OCR & reconciliation", "出張領収書のOCR読取と経費精算", "Seyahat fişi OCR tarama ve masraf mutabakatı", vi: "Quét OCR hóa đơn công tác & quyết toán", ko: "출장 영수증 OCR 인식 및 경비 정산", ptBR: "OCR de recibos de viagem e reembolso", ru: "OCR чеков командировок и сверка", es: "OCR de recibos de viaje y conciliación", de: "Reisebeleg-OCR & Abrechnung", fr: "OCR des reçus de voyage et rapprochement", id: "OCR struk perjalanan & rekonsiliasi", th: "OCR ใบเสร็จเดินทางและสรุปเบิกจ่าย", it: "OCR ricevute di viaggio e riconciliazione", pl: "OCR paragonów z delegacji i rozliczenie", ar: "التعرّف الضوئي على فواتير السفر ومطابقتها", uk: "OCR і звірка рахунків за відрядження", he: "זיהוי OCR והתאמת חשבוניות נסיעה", ms: "OCR & Penyelarasan Invois Perjalanan"),
            workspaceName: Self.t("数据分析台", "資料分析中心", "Analytics Hub", "データ分析ハブ", "Veri Analiz Merkezi", vi: "Trung tâm Phân tích", ko: "데이터 분석 허브", ptBR: "Central de Análise", ru: "Центр аналитики", es: "Centro de Análisis", de: "Analyse-Hub", fr: "Centre analytique", id: "Pusat Analitik", th: "ศูนย์วิเคราะห์ข้อมูล", it: "Hub analitico", pl: "Centrum analityczne", ar: "مركز التحليلات", uk: "Центр аналітики", he: "מרכז אנליטיקה", ms: "Hab Analitik"),
            workspaceUri: "file:///Users/demo/Projects/data-analytics",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("9秒", "9秒", "9s", "9秒", "9 sn"),
            messages: [
                Self.userMsg(
                    id: "c06-u0",
                    step: 0,
                    text: Self.t("帮我识别这两张出差报销发票图片，提取开票商户、发票号和含税金额，做成报销对账表。", "幫我辨識這兩張出差報帳發票圖片，擷取開立商戶、發票號碼與含稅金額，整理成報帳對帳表。", "Extract merchants, receipt numbers, and totals from these two travel receipts into a clean expense table.", "この 2 枚の出張領収書を OCR 読み取りして、店舗名・伝票番号・税込金額を経費精算テーブルにまとめて。", "Bu iki seyahat fişi görselinden satıcı adlarını, fiş numaralarını ve KDV dahil toplam tutarları çıkarıp düzenli bir masraf tablosu hazırla."),
                    imageUrls: [
                        "file:///Users/demo/Documents/invoice_coffee.jpg",
                        "file:///Users/demo/Documents/invoice_taxi.jpg"
                    ],
                    timestamp: isoAgo(minutes: 95)
                ),
                Self.toolMsg(
                    id: "c06-t1",
                    step: 1,
                    tools: ["read_file", "call_mcp_tool"],
                    thinking: Self.t("调用本地 OCR 解析两张票据图片并核验票号、日期与价税合计字段。", "呼叫本機 OCR 解析兩張票據圖片並核驗發票號碼、日期與含稅總計欄位。", "Running OCR extraction across both receipt photos and validating totals.", "2 枚の領収書画像を OCR 解析し、伝票番号と税込合計を突合します。", "Her iki fiş fotoğrafı üzerinde yerel OCR çıkarımı çalıştırılıyor ve fiş numaralarıyla toplam tutarlar doğrulanıyor."),
                    thinkingDuration: "3.1s",
                    toolDetails: [
                        ["name": "read_file", "summary": "invoice_coffee.jpg & invoice_taxi.jpg", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "call_mcp_tool", "summary": "xiaomi_ocr: ocr_document (2 images)", "status": "done", "duration": "1.8s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c06-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已完成 **2 张报销发票** OCR 提取与验真（点上方图片可双指缩放查看原票细节）：

                        | 序号 | 报销类别 | 开票商户 / 行程 | 发票号码 | 含税金额 | 验真状态 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 业务招待 / 餐饮 | 星河精品咖啡（北京国贸店） | `NO.20261108-88412` | **¥158.00** | ✅ 已验真 |
                        | 2 | 市内交通 / 出租 | 京B·82716 首都机场 → 国贸CBD | `NO.20261108-51904` | **¥116.00** | ✅ 已验真 |

                        **合计报销金额：¥274.00**。如需导出报销汇总 CSV，直接回复即可。
                        """,
                        """
                        已完成 **2 張報帳發票** OCR 擷取與驗證（點按上方圖片可雙指縮放檢視原票細節）：

                        | 序號 | 報帳類別 | 開立商戶 / 行程 | 發票號碼 | 含稅金額 | 驗證狀態 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 業務交際 / 餐飲 | 星河精品咖啡（台北信義店） | `NO.20261108-88412` | **NT$750** | ✅ 已驗證 |
                        | 2 | 交通費 / 計程車 | TDE-8271 桃園機場 → 信義區 | `NO.20261108-51904` | **NT$1,350** | ✅ 已驗證 |

                        **合計報帳金額：NT$2,100**。如需匯出報帳彙整 CSV，直接回覆即可。
                        """,
                        """
                        Extracted & verified **2 travel receipts** (tap images above to zoom in):

                        | # | Category | Merchant / Route | Receipt No. | Total | Status |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | Team Coffee | Starburst Specialty Coffee · Downtown | `NO.20261108-88412` | **$23.00** | ✅ Verified |
                        | 2 | Airport Transit | Cab #82716 · SFO Terminal 2 → SoMa | `NO.20261108-51904` | **$51.00** | ✅ Verified |

                        **Reimbursable Total: $74.00**. Reply "Export CSV" to package for finance.
                        """,
                        """
                        **2 枚の領収書** の OCR 抽出と検証が完了しました（上の画像をタップして拡大確認できます）：

                        | # | 費目 | 店舗 / 乗車区間 | 伝票番号 | 税込金額 | 状態 |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | 会議費 / カフェ | スターバースト珈琲 渋谷スクランブル店 | `NO.20261108-88412` | **¥2,850** | ✅ 確認済み |
                        | 2 | 旅費交通費 | 品川 500 あ 8271 · 羽田空港T2 → 渋谷 | `NO.20261108-51904` | **¥9,000** | ✅ 確認済み |

                        **精算合計：¥11,850**。経理提出用の CSV 出力が必要ならそのまま返信してください。
                        """,
                        """
                        **2 seyahat fişi** OCR ile çıkarıldı ve doğrulandı (yakınlaştırmak için yukarıdaki görsellere dokunun):

                        | # | Kategori | Satıcı / Güzergah | Fiş No | Tutar | Durum |
                        | :---: | --- | --- | --- | ---: | :---: |
                        | 1 | Ekip Kahvesi | Starburst Nitelikli Kahve · Kadıköy | `NO.20261108-88412` | **800 ₺** | ✅ Doğrulandı |
                        | 2 | Havalimanı Ulaşımı | 34 TDE 827 · İGA → Levent | `NO.20261108-51904` | **1.450 ₺** | ✅ Doğrulandı |

                        **Toplam Masraf Tutarı: 2.250 ₺**. Muhasebe için CSV dışa aktarımı isterseniz doğrudan yanıtlayabilirsiniz.
                        """
                    ),
                    timestamp: isoAgo(minutes: 92)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 92),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 95),
            contextMeter: Self.meter(used: 78_200, maxTokens: 512_000, tps: 140.4, ttft: 3.9),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 11. Pending Workflow Approval Interaction (4-button Workflow Gate)
        let c13WorkflowApproval = Conversation(
            id: "demo-0013-wf-approval",
            title: Self.t("发布前自动化回归与灰度审批", "發布前自動化迴歸與金絲雀審批", "Pre-release canary pipeline approval", "リリース前カナリア検証ワークフロー承認", "Sürüm öncesi canary hattı çalıştırma onayı", vi: "Phê duyệt pipeline canary trước phát hành", ko: "출시 전 카나리 파이프라인 실행 승인", ptBR: "Aprovação do pipeline canário pré-release", ru: "Одобрение канареечного пайплайна", es: "Aprobación del pipeline canario", de: "Freigabe Canary-Pipeline vor Release", fr: "Validation du pipeline canari pré-version", id: "Persetujuan pipeline canary pra-rilis", th: "อนุมัติไปป์ไลน์ Canary ก่อนปล่อยเวอร์ชัน", it: "Approvazione pipeline canary pre-rilascio", pl: "Zatwierdzenie potoku canary przed wydaniem", ar: "الموافقة على خط Canary قبل الإصدار", uk: "Схвалення пайплайна Canary перед релізом", he: "אישור צינור Canary לפני שחרור", ms: "Kelulusan Talian Canary Prapelancaran"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("等待审批", "等待審批", "Awaiting Approval", "承認待ち", "Onay Bekliyor"),
            messages: [
                Self.userMsg(
                    id: "c13-u0",
                    step: 0,
                    text: Self.t("跑一下 `canary_rollout.py` 灰度发布流水线：先扫描过期 Redis 会话键，再切 10% 流量并做冒烟验证，正式执行前向我申请审批。", "跑一下 `canary_rollout.py` 金絲雀發布管線：先掃描過期 Redis 工作階段鍵，再切 10% 流量並做冒煙驗證，正式執行前向我申請審批。", "Run `canary_rollout.py` to scan expired Redis session keys, shift 10% canary traffic, and execute smoke probes — ask for approval before running.", "`canary_rollout.py` のカナリア配信パイプラインを回したい。期限切れ Redis キー確認・10% 切替・スモーク検証の前に実行承認リクエストを送って。", "Süresi dolmuş Redis oturum anahtarlarını taramak, %10 canary trafiği yönlendirmek ve duman testlerini çalıştırmak için `canary_rollout.py` hattını başlat — çalıştırmadan önce benden onay iste."),
                    timestamp: isoAgo(minutes: 8)
                ),
                Self.toolMsg(
                    id: "c13-t1",
                    step: 1,
                    tools: ["read_file", "run_command"],
                    thinking: Self.t("读取 deploy/canary_rollout.py 验证并发上限与只读 preflight，并封装为 run_workflow 审批请求等待用户放行。", "讀取 deploy/canary_rollout.py 驗證並行上限與唯讀 preflight，並封裝為 run_workflow 審批請求等待使用者核准。", "Inspecting deploy/canary_rollout.py concurrency bounds and staging dry-run output before requesting run_workflow approval.", "`deploy/canary_rollout.py` の並列制限とドライラン結果を確認し、`run_workflow` の実行承認を申請します。", "run_workflow onayı istemeden önce deploy/canary_rollout.py eşzamanlılık sınırları ve salt okunur ön kontrol çıktısı doğrulanıyor."),
                    thinkingDuration: "4.5s",
                    toolDetails: [
                        ["name": "read_file", "summary": "deploy/canary_rollout.py (L1-L46)", "status": "done", "duration": "0.2s", "stepIndex": 1],
                        ["name": "run_command", "summary": "redis-cli --scan --pattern 'v1:session:tmp:*' | wc -l", "status": "done", "duration": "1.1s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c13-a2",
                    step: 2,
                    model: "claude-opus-5-5-high",
                    modelName: "Claude Opus 5.5 (High)",
                    text: Self.t("预检查完成：命中 `v1:session:tmp:*` 过期键 14,200 条，随后将执行 10% 灰度放量与 18 项冒烟断言。请在下方审批卡片中确认是否运行该工作流。", "預先檢查完成：命中 `v1:session:tmp:*` 過期鍵 14,200 筆，接著將執行 10% 金絲雀切流與 18 項冒煙斷言。請在下方審批卡片中確認是否執行該工作流程。", "Preflight complete: 14,200 expired `v1:session:tmp:*` keys matched, followed by 10% canary shift and 18 smoke checks. Approve or deny the workflow below.", "事前チェック完了：`v1:session:tmp:*` 配下の期限切れキー 14,200 件を確認後、10% カナリア配信と 18 項目のスモーク検証を実行します。下の承認カードから許可または拒否を選択してください。", "Ön kontrol tamamlandı: süresi dolmuş 14.200 `v1:session:tmp:*` anahtarı eşleşti; ardından %10 canary geçişi ve 18 duman testi çalıştırılacak. Aşağıdaki onay kartından iş akışını onaylayın veya reddedin."),
                    timestamp: isoAgo(minutes: 6)
                )
            ],
            pendingInteraction: [
                "type": "workflow_approval",
                "trajectoryId": "demo-0013-wf-approval",
                "stepIndex": 2,
                "title": Self.t("高危环境变更 · 请求执行工作流", "高風險環境變更 · 請求執行工作流程", "Production Change · Workflow Approval", "本番環境変更 · ワークフロー実行承認", "Üretim Değişikliği · İş Akışı Onayı"),
                "description": Self.t("将清理过期会话缓存前缀、切 10% 灰度流量并触发网关热重载。", "將清理過期工作階段快取前綴、切換 10% 金絲雀流量並觸發閘道熱重載。", "Cleans expired Redis session prefixes, shifts 10% canary traffic, and hot-reloads gateway.", "期限切れ Redis キャッシュを削除し、10% カナリア配信と本番ゲートウェイのホットリロードを実行します。", "Süresi dolmuş Redis oturum öneklerini temizler, %10 canary trafiği yönlendirir ve gateway'i kesintisiz yeniden yükler."),
                "commandLine": "python3 deploy/canary_rollout.py --traffic 10% --reload-gateway",
                "workflowApproval": [
                    "description": Self.t("生产网关灰度放量与缓存清理 · 预计影响 14,200 个过期键，活跃 SSE 连接零中断。", "正式閘道金絲雀導流與快取清理 · 預計影響 14,200 個過期鍵，活躍 SSE 連線零中斷。", "Canary Rollout & Cache Cleanup · Affects 14,200 expired TTL keys; active SSE streams stay connected.", "本番カナリア配信＆キャッシュ掃除 · 対象 14,200 キー、稼働中 SSE 接続は維持されます。", "Canary Dağıtım ve Önbellek Temizliği · Süresi dolmuş 14.200 TTL anahtarını etkiler; aktif SSE akışları kesilmez."),
                    "scriptPath": "deploy/canary_rollout.py",
                    "script": """
                    #!/usr/bin/env python3
                    from workflow import phase, run_command

                    with phase("preflight"):
                        run_command("redis-cli --scan --pattern 'v1:session:tmp:*' | wc -l")
                    with phase("canary_and_reload"):
                        run_command("bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway")
                    """,
                    "estimatedPhases": [
                        Self.t("Preflight 扫描 (14,200 keys)", "Preflight 掃描 (14,200 keys)", "Preflight Scan (14,200 keys)", "事前スキャン (14,200 keys)", "Ön Tarama (14.200 anahtar)"),
                        Self.t("清理缓存并灰度切流", "清理快取並金絲雀切流", "Clean Cache & Canary Shift", "掃除＆カナリア切替", "Önbellek Temizliği ve Canary Geçişi")
                    ],
                    "maxConcurrency": 2
                ],
                "options": [
                    ["id": "1", "text": Self.t("允许本次执行", "允許本次執行", "Allow Once", "今回のみ許可", "Bir Kez İzin Ver")],
                    ["id": "2", "text": Self.t("始终信任本工作流", "一律信任此工作流程", "Always Trust Workflow", "このワークフローを常に許可", "Bu İş Akışına Her Zaman Güven")],
                    ["id": "5", "text": Self.t("拒绝并中止", "拒絕並中止", "Deny & Abort", "実行を拒否", "Reddet ve Durdur"), "isDeny": true]
                ]
            ],
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 6),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 8),
            contextMeter: Self.meter(used: 54_800, maxTokens: 200_000, tps: 71.2, ttft: 3.6),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 12. Running Background Tasks + Daemon Logs + Native Desktop-Parity Step Plan & Live Focus Timer
        let c14PlanItems: [[String: Any]] = [
            ["key": "hmr", "title": Self.t("启动 Vite 5173 热更新守护进程", "啟動 Vite 5173 熱重載常駐程式", "Start Vite 5173 HMR dev daemon", "Vite 5173 HMR 常駐サーバーを起動", "Vite 5173 HMR geliştirme servisini başlat"), "status": "done"],
            ["key": "bind", "title": Self.t("验证局域网绑定与端口健康探针", "驗證區域網路繫結與連接埠健康探針", "Verify LAN bind & port health probe", "LAN バインドとポート疎通を検証", "LAN bağlamasını ve port sağlık sondasını doğrula"), "status": "done"],
            ["key": "race", "title": Self.t("执行 Go -race 并发竞态回归测试", "執行 Go -race 並行競態迴歸測試", "Run Go -race concurrency test suite", "Go -race 並行レース回帰テストを実行", "Go -race eşzamanlılık regresyon testlerini çalıştır"), "status": "in_progress"],
            ["key": "report", "title": Self.t("汇总测试报告并推送移动端提醒", "彙整測試報告並推播行動端提醒", "Summarize results & send mobile alert", "検証結果を集計しモバイル通知を送信", "Sonuçları özetle ve mobil bildirim gönder"), "status": "pending"]
        ]
        let c14ActivePlan: [String: Any] = [
            "anchorStepIndex": 1,
            "items": c14PlanItems,
            "doneCount": 2,
            "totalCount": 4,
            "skippedCount": 0,
            "failedCount": 0
        ]
        let c14FocusText = Self.t(
            "正在运行 ./internal/cockpit/... Go 竞态回归测试",
            "正在執行 ./internal/cockpit/... Go 競態迴歸測試",
            "Running Go -race concurrency suite on ./internal/cockpit/...",
            "./internal/cockpit/... の Go -race 並行テストを実行中",
            "./internal/cockpit/... üzerinde Go -race eşzamanlılık paketi çalışıyor"
        )
        let c14Running = Conversation(
            id: "demo-0014-running",
            title: Self.t("本地 HMR 守护进程与竞态测试", "本機 HMR 常駐程式與競態測試", "Local HMR dev server & race suite", "ローカルHMR常駐サーバーとレース検証", "Yerel HMR geliştirme sunucusu ve yarış testi", vi: "Máy chủ HMR cục bộ & kiểm thử race", ko: "로컬 HMR 데몬 서버 및 race 테스트", ptBR: "Servidor HMR local e testes de race", ru: "Локальный HMR-сервер и race-тесты", es: "Servidor HMR local y pruebas de carrera", de: "Lokaler HMR-Server & Race-Tests", fr: "Serveur HMR local et suite de tests race", id: "Server HMR lokal & uji race condition", th: "เซิร์ฟเวอร์ HMR ในเครื่องและชุดทดสอบ race", it: "Server HMR locale e suite di test race", pl: "Lokalny serwer HMR i zestaw testów race", ar: "خادم HMR المحلي واختبارات التزامن", uk: "Локальний HMR-сервер і тести конкурентності", he: "שרת HMR מקומי ובדיקות מקביליות", ms: "Pelayan HMR Tempatan & Ujian Keserentakan"),
            workspaceName: Self.t("部署脚本", "部署腳本", "Deploy Scripts", "デプロイ管理", "Dağıtım Betikleri", vi: "Kịch bản Triển khai", ko: "배포 스크립트", ptBR: "Scripts de Deploy", ru: "Скрипты деплоя", es: "Scripts de despliegue", de: "Deploy-Skripte", fr: "Scripts de déploiement", id: "Skrip Deploy", th: "สคริปต์ดีพลอย", it: "Script di deploy", pl: "Skrypty wdrożenia", ar: "سكربتات النشر", uk: "Скрипти розгортання", he: "סקריפטי פריסה", ms: "Skrip Kerahan"),
            workspaceUri: "file:///Users/demo/Projects/deploy-scripts",
            status: "CASCADE_RUN_STATUS_RUNNING",
            duration: Self.t("运行中", "執行中", "Running", "実行中", "Çalışıyor"),
            messages: [
                Self.userMsg(
                    id: "c14-u0",
                    step: 0,
                    text: Self.t("把 Vite 热更新守护进程和 Go `-race` 并发回归测试同时跑起来，我在外面随时看步骤进度和实时日志，不需要的话直接手机停掉。", "把 Vite 熱重載常駐程式與 Go `-race` 並行迴歸測試同時啟動，我在外面隨時看步驟進度與即時日誌，不需要的話直接從手機停掉。", "Start the Vite HMR dev server daemon and the Go `-race` test suite so I can track step progress, tail logs, and stop tasks individually from mobile.", "Vite の HMR 常駐サーバーと Go の `-race` 並行回帰テストを同時に走らせて。外出先からステップ進捗とライブログ確認・個別停止ができるようにしたい。", "Vite HMR geliştirme sunucusu servisini ve Go `-race` test paketini birlikte başlat; dışarıdayken adım ilerlemesini, canlı günlükleri takip edip gerekirse telefondan tek tek durdurabileyim."),
                    timestamp: isoAgo(minutes: 4)
                ),
                Self.stepPlanMsg(
                    id: "c14-sp1",
                    step: 1,
                    items: c14PlanItems
                ),
                Self.toolMsg(
                    id: "c14-t2",
                    step: 2,
                    tools: ["run_command", "manage_task"],
                    thinking: Self.t("以 IsDaemon=true 拉起 Vite 5173 开发服务并确认端口就绪，现正持续监听 ./internal/cockpit/... 的 Go -race 并发测试输出。", "以 IsDaemon=true 啟動 Vite 5173 開發伺服器並確認連接埠就緒，目前持續監聽 ./internal/cockpit/... 的 Go -race 並行測試輸出。", "Started Vite HMR daemon on port 5173 and verified readiness; now streaming ./internal/cockpit/... Go -race test output.", "Vite HMR デーモンをポート 5173 で起動して疎通確認済み。現在 `./internal/cockpit/...` の Go -race テスト出力を監視中です。", "Vite HMR servisi 5173 portunda başlatıldı ve hazır olduğu doğrulandı; şimdi ./internal/cockpit/... Go -race test çıktısı canlı izleniyor."),
                    thinkingDuration: "2.3s",
                    toolDetails: [
                        ["name": "run_command", "summary": "npm run dev -- --host 0.0.0.0 --port 5173 (daemon)", "status": "done", "duration": "1.8s", "stepIndex": 1],
                        ["name": "run_command", "summary": "go test -race -count=1 ./internal/cockpit/...", "status": "running", "duration": "48s", "stepIndex": 2]
                    ],
                    focusText: c14FocusText,
                    startedAt: isoAgo(minutes: 0.8)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [
                [
                    "id": "task-vite-daemon",
                    "stepIndex": 1,
                    "commandLine": "npm run dev -- --host 0.0.0.0 --port 5173",
                    "toolName": "run_command",
                    "toolSummary": Self.t("Web 控制台 HMR 守护进程", "Web 控制台 HMR 常駐程式", "Web Console HMR Daemon", "Web コンソール HMR デーモン", "Web Konsol HMR Servisi"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 6),
                    "isDaemon": true
                ],
                [
                    "id": "task-go-race",
                    "stepIndex": 2,
                    "commandLine": "go test -race -count=1 ./internal/cockpit/...",
                    "toolName": "run_command",
                    "toolSummary": Self.t("Go 并发竞态测试", "Go 並行競態測試", "Go Race-Detector Suite", "Go 並行レース検出テスト", "Go Yarış Dedektörü Paketi"),
                    "toolAction": "running",
                    "startedAt": isoAgo(minutes: 0.8),
                    "isDaemon": false
                ]
            ],
            queuedMessages: [],
            lastModified: ago(minutes: 2),
            unread: false,
            pinned: false,
            modelId: "gemini-4-hydrogen-high",
            modelName: "Gemini 4 Hydrogen (High)",
            startedAt: isoAgo(minutes: 4),
            contextMeter: Self.meter(used: 71_400, maxTokens: 512_000, tps: 168.0, ttft: 2.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: [],
            activeFocus: c14FocusText,
            activeFocusStartedAt: isoAgo(minutes: 0.8),
            activePlan: c14ActivePlan
        )

        // 13. Context Overflow + /compact rescue
        let c15Overflow = Conversation(
            id: "demo-0015-overflow",
            title: Self.t("反欺诈规则全量日志字段对比", "反詐欺規則全量日誌欄位對比", "Fraud rule schema drift audit", "不正検知ルール全量ログ差分監査", "Dolandırıcılık kuralları tam günlük şema denetimi", vi: "Kiểm tra lệch schema luật chống gian lận", ko: "이상거래 규칙 로그 스키마 변경 감사", ptBR: "Auditoria de schema de regras antifraude", ru: "Аудит дрейфа схем антифрода", es: "Auditoría de esquema de reglas antifraude", de: "Schema-Drift-Audit für Betrugsregeln", fr: "Audit de dérive de schéma antifraude", id: "Audit pergeseran skema aturan antifraud", th: "ตรวจความคลาดเคลื่อนสคีมากฎป้องกันทุจริต", it: "Audit drift schema regole antifrode", pl: "Audyt rozbieżności schematu reguł antyfraudowych", ar: "تدقيق انحراف مخطط قواعد مكافحة الاحتيال", uk: "Аудит розбіжностей схеми правил антифроду", he: "ביקורת סטיית סכימה בכללי מניעת הונאות", ms: "Audit Hanyutan Skema Peraturan Antifraud"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_ERROR",
            duration: Self.t("上下文已满", "上下文已滿", "Context Full", "コンテキスト満杯", "Bağlam Dolu"),
            messages: [
                Self.userMsg(
                    id: "c15-u0",
                    step: 0,
                    text: Self.t("把 `internal/rules/` 目录下 42 个反欺诈规则脚本和最近一周的压测 JSONL 全量读进来对比字段差异。", "把 `internal/rules/` 目錄下 42 個反詐欺規則腳本與最近一週的壓測 JSONL 全量讀進來比對欄位差異。", "Load all 42 fraud-rule scripts in `internal/rules/` alongside last week's load-test JSONL logs and compare schema drift.", "`internal/rules/` 配下の不正検知ルール 42 本と先週の負荷テスト JSONL ログを全量読み込んでスキーマ差分を比較して。", "`internal/rules/` altındaki 42 dolandırıcılık kuralı betiğini ve geçen haftaki yük testi JSONL günlüklerini tamamen yükleyip şema sapmalarını karşılaştır."),
                    timestamp: isoAgo(minutes: 130)
                ),
                Self.toolMsg(
                    id: "c15-t1",
                    step: 1,
                    tools: ["find_by_name", "read_file", "run_command"],
                    thinking: Self.t("批量读取 42 份规则文件与 7 天 JSONL 采样日志，当前上下文 token 接近窗口上限。", "批次讀取 42 份規則檔案與 7 天 JSONL 採樣日誌，目前上下文 token 接近視窗上限。", "Loading 42 rule files and 7-day JSONL benchmark dumps; context utilization approaching hard ceiling.", "42 本のルール定義と 7 日分の JSONL ログを読み込んだ結果、コンテキスト上限に近づいています。", "42 kural dosyası ve 7 günlük JSONL test dökümleri yükleniyor; bağlam kullanımı üst sınıra yaklaşıyor."),
                    thinkingDuration: "6.2s"
                ),
                Self.errorMsg(
                    id: "c15-e2",
                    step: 2,
                    text: Self.t("当前上下文已占用 **96.2% (192,400 / 200,000 tokens)**，触发 `context_overflow` 保护。建议发送 **`/compact`** 压缩早期工具调用日志，即可立刻释放约 70% 上下文继续分析。", "目前上下文已佔用 **96.2% (192,400 / 200,000 tokens)**，觸發 `context_overflow` 保護。建議傳送 **`/compact`** 壓縮早期工具呼叫日誌，即可立即釋放約 70% 上下文繼續分析。", "Context usage reached **96.2% (192,400 / 200,000 tokens)** (`context_overflow`). Send **`/compact`** below to compress verbose tool output and reclaim ~70% context immediately.", "コンテキスト使用率が **96.2%（192,400 / 200,000 tokens）** に達し `context_overflow` 保護が発動しました。下で **`/compact`** を送信すると冗長なツール出力を圧縮し、約 70% の枠を即座に解放して続行できます。", "Bağlam kullanımı **%96,2 (192.400 / 200.000 token)** seviyesine ulaştı ve `context_overflow` koruması devreye girdi. Ayrıntılı araç günlüklerini sıkıştırıp anında yaklaşık %70 bağlam açmak için aşağıdan **`/compact`** gönderin."),
                    attempts: 1,
                    max: 1,
                    errorKind: "context_overflow",
                    isOverflow: true
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 126),
            unread: false,
            pinned: false,
            modelId: "claude-opus-5-5-high",
            modelName: "Claude Opus 5.5 (High)",
            startedAt: isoAgo(minutes: 130),
            contextMeter: Self.meter(used: 192_400, maxTokens: 200_000, tps: 63.5, ttft: 4.8, isOverflow: true),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 14. Code Blocks (diff / SQL / bash) + Pre-populated Local Draft
        let c07Python = Conversation(
            id: "demo-0007-python",
            title: Self.t("交易流水特征管道向量化提速", "交易明細特徵管線向量化加速", "Vectorize 2M-row feature pipeline", "取引ログ200万件の特徴量パイプライン高速化", "2 milyon satırlık özellik hattını vektörleştir", vi: "Vector hóa pipeline 2M dòng giao dịch", ko: "200만 건 거래 피처 파이프라인 벡터화", ptBR: "Vetorizar pipeline de features (2M linhas)", ru: "Векторизация пайплайна на 2 млн строк", es: "Vectorizar pipeline de 2M filas", de: "Feature-Pipeline (2 Mio. Zeilen) vektorisieren", fr: "Vectoriser le pipeline (2 M de lignes)", id: "Vektorisasi pipeline fitur 2 juta baris", th: "เร่งความเร็วไปป์ไลน์ฟีเจอร์ 2 ล้านแถว", it: "Vettorizza pipeline feature (2M righe)", pl: "Wektoryzacja potoku cech (2 mln wierszy)", ar: "تسريع خط معالجة الميزات لمليوني صف", uk: "Прискорення конвеєра ознак на 2 млн рядків", he: "האצת צינור מאפיינים עבור 2M שורות", ms: "Pecutan Talian Ciri 2J Baris"),
            workspaceName: Self.t("风控引擎", "風控引擎", "Risk Engine", "リスクエンジン", "Risk Motoru", vi: "Hệ thống Rủi ro", ko: "리스크 엔진", ptBR: "Motor de Risco", ru: "Движок рисков", es: "Motor de Riesgo", de: "Risiko-Engine", fr: "Moteur de risque", id: "Mesin Risiko", th: "ระบบบริหารความเสี่ยง", it: "Motore di rischio", pl: "Silnik ryzyka", ar: "محرك المخاطر", uk: "Рушій ризиків", he: "מנוע סיכונים", ms: "Enjin Risiko"),
            workspaceUri: "file:///Users/demo/Projects/risk-engine",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("11秒", "11秒", "11s", "11秒", "11 sn"),
            messages: [
                Self.userMsg(
                    id: "c07-u0",
                    step: 0,
                    text: Self.t("我们的特征清洗脚本跑 200 万条流水要 18 分钟，帮我用批量 SQL 聚合 + NumPy 向量化改写一下。", "我們的特徵清理腳本跑 200 萬筆交易明細要 18 分鐘，幫我用批次 SQL 聚合 + NumPy 向量化改寫一下。", "Our feature-prep script takes 18 minutes for 2M ledger rows. Rewrite it with set-based SQL + vectorized NumPy.", "200 万件の取引ログを処理する特徴量スクリプトが 18 分かかってます。SQL ウィンドウ集計＋NumPy ベクトル化で書き直して。", "Özellik hazırlama betiğimiz 2 milyon işlem satırı için 18 dakika sürüyor. Toplu pencere SQL'i ve vektörleştirilmiş NumPy ile yeniden yaz."),
                    timestamp: isoAgo(minutes: 165)
                ),
                Self.toolMsg(
                    id: "c07-t1",
                    step: 1,
                    tools: ["read_file", "run_command", "edit_file"],
                    thinking: Self.t("先跑 cProfile 确认 94% 耗时卡在逐行查库，改为单条窗口 SQL 下推加 NumPy 向量化衰减计算。", "先跑 cProfile 確認 94% 耗時卡在逐筆查詢資料庫，改為單一視窗 SQL 下推加上 NumPy 向量化衰減計算。", "Profiling confirms 94% wall time in row-by-row DB fetches; rewriting into window SQL + vectorized NumPy.", "cProfile で 94% が行単位 DB クエリと判明。ウィンドウ SQL 集約＋NumPy ベクトル化へ書き換えます。", "cProfile sürenin %94'ünün satır bazlı veritabanı sorgularında harcandığını doğruladı; pencere SQL'i ve vektörleştirilmiş NumPy yapısına geçiriliyor."),
                    thinkingDuration: "4.3s",
                    toolDetails: [
                        ["name": "read_file", "summary": "pipelines/feature_prep.py (L1-L148)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "run_command", "summary": "pytest tests/test_feature_vectorized.py -v", "status": "done", "duration": "2.6s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c07-a2",
                    step: 2,
                    model: "gemini-4-neon-high",
                    modelName: "Gemini 4 Neon (High)",
                    text: Self.t(
                        """
                        已定位瓶颈在逐行 Python `for` 循环查库（200 万次往返），改造后端到端耗时由 **18 分钟降至 42 秒**：

                        ```sql
                        -- 1. 下推到数据库做窗口预聚合
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        已定位瓶頸在於逐筆 Python `for` 迴圈查詢資料庫（200 萬次往返），改造後，端對端耗時由 **18 分鐘降至 42 秒**：

                        ```sql
                        -- 1. 下推至資料庫進行視窗預聚合
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        Eliminated the row-by-row Python loop (2M DB round-trips), cutting runtime from **18m down to 42s**:

                        ```sql
                        -- 1. Push window aggregations into Postgres
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        ボトルネックだった Python の 1 行ごとの DB 参照ループ（200 万往復）を解消し、処理時間を **18 分 → 42 秒** に短縮しました：

                        ```sql
                        -- 1. ウィンドウ集計を PostgreSQL 側へプッシュダウン
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """,
                        """
                        Satır bazlı Python `for` döngüsü (2 milyon veritabanı gidiş-dönüşü) kaldırıldı; uçtan uca çalışma süresi **18 dakikadan 42 saniyeye** düştü:

                        ```sql
                        -- 1. Pencere toplamalarını PostgreSQL katmanına indir
                        SELECT user_id,
                               COUNT(*) FILTER (WHERE amount > 5000) AS high_amt_cnt,
                               AVG(amount) OVER (PARTITION BY user_id ORDER BY ts ROWS BETWEEN 20 PRECEDING AND CURRENT ROW) AS rolling_avg
                        FROM txn_ledger
                        WHERE ts >= NOW() - INTERVAL '30 days';
                        ```

                        ```diff
                        - for row in rows:
                        -     score += slow_python_decay(row.amount, row.days)
                        + scores = np.exp(-0.08 * days_arr) * np.log1p(amounts_arr)
                        ```

                        ```bash
                        pytest tests/test_feature_vectorized.py -v --benchmark-min-rounds=5
                        ```
                        """
                    ),
                    timestamp: isoAgo(minutes: 160)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 160),
            unread: false,
            pinned: false,
            modelId: "gemini-4-neon-high",
            modelName: "Gemini 4 Neon (High)",
            startedAt: isoAgo(minutes: 165),
            contextMeter: Self.meter(used: 114_200, maxTokens: 512_000, tps: 135.4, ttft: 4.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 15. Rich Rendering Showcase: Unread + Jupyter Notebook + LaTeX + Table (Pure Chat)
        let c16Notebook = Conversation(
            id: "demo-0016-notebook",
            title: Self.t("多资产凯利仓位推导与回测脚本", "多資產凱利倉位推導與回測腳本", "Multi-asset Kelly sizing & notebook", "マルチアセット・ケリー配分とノートブック", "Çoklu varlık Kelly pozisyon analizi ve notebook", vi: "Phân bổ Kelly đa tài sản & notebook", ko: "멀티에셋 켈리 비중 계산 및 노트북", ptBR: "Alocação Kelly multiativo e notebook", ru: "Критерий Келли по активам и ноутбук", es: "Tamaño Kelly multiactivo y notebook", de: "Multi-Asset-Kelly-Sizing & Notebook", fr: "Dimensionnement Kelly multi-actifs et notebook", id: "Alokasi Kelly multi-aset & notebook", th: "คำนวณสัดส่วน Kelly หลายสินทรัพย์และโน้ตบุ๊ก", it: "Dimensionamento Kelly multi-asset e notebook", pl: "Wieloaktywowy model Kelly'ego i notebook", ar: "تحجيم Kelly متعدد الأصول وNotebook", uk: "Мультиактивне масштабування Келлі та Notebook", he: "גודל פוזיציות Kelly רב-נכסי ו-Notebook", ms: "Pensaizan Kelly Berbilang Aset & Notebook"),
            workspaceName: "Chat",
            workspaceUri: "",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("12秒", "12秒", "12s", "12秒", "12 sn"),
            messages: [
                Self.userMsg(
                    id: "c16-u0",
                    step: 0,
                    text: Self.t("帮我推导一下带交易成本的凯利公式（Kelly Criterion）多资产扩展形式，并整理成一份可直接打开预览的 Jupyter Notebook。", "幫我推導一下含交易成本的凱利公式（Kelly Criterion）多資產擴展形式，並整理成一份可直接開啟預覽的 Jupyter Notebook。", "Derive the multi-asset Kelly Criterion with transaction costs and package it into a previewable Jupyter Notebook.", "取引コスト込みのマルチアセット版ケリー基準（Kelly Criterion）を導出して、そのままプレビューできる Jupyter Notebook にまとめて。", "İşlem maliyetlerini içeren çoklu varlık Kelly Kriteri (Kelly Criterion) formülünü türet ve doğrudan önizlenebilir bir Jupyter Notebook olarak paketle."),
                    timestamp: isoAgo(minutes: 210)
                ),
                Self.agentMsg(
                    id: "c16-a1",
                    step: 1,
                    model: "gemini-4-carbon-high",
                    modelName: "Gemini 4 Carbon (High)",
                    text: Self.t(
                        """
                        在存在滑点与单边手续费率 $c$ 时，单资产最优杠杆率 $f^*$ 满足期望对数收益最大化：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        拓展到相关性矩阵为 $\\Sigma$ 的多资产组合，向量解为：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 参数档位 | 年化期望收益 | 最大回撤估计 | 建议系数 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推荐） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        完整分 Cell 回测脚本已写入：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        在存在滑價與單邊手續費率 $c$ 時，單資產最佳槓桿率 $f^*$ 滿足期望對數報酬最大化：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        拓展到共變異數矩陣為 $\\Sigma$ 的多資產組合，向量解為：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 參數檔位 | 年化期望報酬 | 最大回撤估計 | 建議係數 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推薦） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        完整分 Cell 回測腳本已寫入：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        Accounting for slippage and turnover fee $c$, single-asset optimal leverage $f^*$ maximizes expected log growth:

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        Extending to a correlated multi-asset universe with covariance $\\Sigma$:

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | Regime | Expected CAGR | Est. Max Drawdown | Scalar |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly (Rec.) | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        Full notebook ready for native cell preview:
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        スリッページと片道手数料率 $c$ を考慮すると、単一資産の最適レバレッジ $f^*$ は期待対数収益を最大化します：

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        共分散行列 $\\Sigma$ を持つマルチアセットへ拡張するとベクトル解は以下になります：

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | 設定 | 期待年率リターン | 最大ドローダウン予測 | 係数 |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | 24.8% | -34.2% | $\\gamma = 1.0$ |
                        | Half Kelly（推奨） | 18.6% | -15.9% | $\\gamma = 0.5$ |
                        | Quarter Kelly | 11.2% | -7.4% | $\\gamma = 0.25$ |

                        各セルをネイティブプレビューできるノートブックを保存しました：
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """,
                        """
                        Kayma (slippage) ve tek yönlü işlem ücreti $c$ dikkate alındığında, tek varlık için optimal kaldıraç oranı $f^*$ beklenen logaritmik büyümeyi maksimize eder:

                        $$
                        f^* = \\frac{\\mu - r_f - c \\cdot \\tau}{\\sigma^2}
                        $$

                        Kovaryans matrisi $\\Sigma$ olan ilişkili çoklu varlık portföyüne genişletildiğinde vektör çözümü şöyledir:

                        $$
                        \\mathbf{f}^* = \\gamma \\cdot \\Sigma^{-1}(\\boldsymbol{\\mu} - r_f \\mathbf{1} - \\mathbf{c})
                        $$

                        | Kademe | Beklenen Yıllık Getiri | Tahmini Maks. Düşüş | Katsayı |
                        | --- | ---: | ---: | :---: |
                        | Full Kelly | %24,8 | -%34,2 | $\\gamma = 1.0$ |
                        | Half Kelly (Önerilen) | %18,6 | -%15,9 | $\\gamma = 0.5$ |
                        | Quarter Kelly | %11,2 | -%7,4 | $\\gamma = 0.25$ |

                        Hücre bazlı yerel önizlemeye hazır tam notebook kaydedildi:
                        📓 [analytics.ipynb](file:///Users/demo/Documents/analytics.ipynb)
                        """
                    ),
                    artifacts: [
                        [
                            "uri": "file:///Users/demo/Documents/analytics.ipynb",
                            "title": "analytics.ipynb",
                            "summary": Self.t("多资产凯利公式分档回测 Jupyter Notebook", "多資產凱利公式分檔回測 Jupyter Notebook", "Fractional Kelly multi-asset simulation notebook", "マルチアセット・ケリー配分シミュレーション Notebook", "Kısmi Kelly çoklu varlık simülasyon Jupyter Notebook'u"),
                            "userFacing": true
                        ]
                    ],
                    timestamp: isoAgo(minutes: 205)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 205),
            unread: false,
            pinned: false,
            modelId: "gemini-4-carbon-high",
            modelName: "Gemini 4 Carbon (High)",
            startedAt: isoAgo(minutes: 210),
            contextMeter: Self.meter(used: 88_400, maxTokens: 512_000, tps: 121.6, ttft: 5.2),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )

        // 16. CSS Safe-Area Bug Fix + Code Diff (Multigravity)
        let c08LoginStyle = Conversation(
            id: "demo-0008-login-style",
            title: Self.t("修复 Web 登录页安全区与暗黑对比度", "修復 Web 登入頁安全區與深色對比度", "Fix mobile safe-area & dark CSS", "Webログイン画面のSafe-Area・ダークCSS修正", "Mobil safe-area ve koyu mod CSS düzeltmesi", vi: "Sửa safe-area & CSS chế độ tối", ko: "모바일 Safe-Area 및 다크 CSS 수정", ptBR: "Corrigir safe-area móvel e CSS escuro", ru: "Фикс safe-area и тёмного CSS", es: "Corregir safe-area móvil y CSS oscuro", de: "Mobile Safe-Area & Dark-CSS fixen", fr: "Corriger safe-area mobile et CSS sombre", id: "Perbaiki safe-area seluler & CSS gelap", th: "แก้ safe-area มือถือและ CSS โหมดมืด", it: "Correggi safe-area mobile e CSS scuro", pl: "Popraw safe-area mobilny i ciemny CSS", ar: "إصلاح المنطقة الآمنة وتباين الوضع الداكن", uk: "Виправлення Safe Area і контрасту темної теми", he: "תיקון אזור בטוח וניגודיות במצב כהה", ms: "Pembaikan Kawasan Selamat & Kontras Mod Gelap"),
            workspaceName: "Multigravity",
            workspaceUri: "file:///Users/demo/Projects/antigravity-mobile",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("6秒", "6秒", "6s", "6秒", "6 sn"),
            messages: [
                Self.userMsg(
                    id: "c08-u0",
                    step: 0,
                    text: Self.t("iPhone 刘海屏 / 灵动岛机型打开 Web 登录页时，底部提交按钮被安全区遮挡，深色模式下输入框边框也太淡，帮忙修一下。", "iPhone 瀏海螢幕 / 動態島機型開啟 Web 登入頁時，底部提交按鈕被安全區遮擋，深色模式下輸入框邊框也太淡，幫忙修一下。", "On Dynamic Island iPhones, the web login CTA overlaps the home indicator and input borders fade out in Dark Mode.", "Dynamic Island 搭載の iPhone で Web ログイン画面を開くと、下部の送信ボタンがホームバーと重なり、ダークモードでは入力枠の線も薄すぎるので直して。", "Dynamic Island'lı iPhone'larda Web giriş sayfasındaki gönder düğmesi alt güvenli alanla çakışıyor ve Koyu Mod'da giriş kutusu kenarlıkları çok silik kalıyor; düzeltir misin?"),
                    timestamp: isoAgo(minutes: 280)
                ),
                Self.toolMsg(
                    id: "c08-t1",
                    step: 1,
                    tools: ["read_file", "edit_file"],
                    thinking: Self.t("检查 web/src/styles/login.css 的视口高度与暗黑配色 token，替换为 100dvh 与 safe-area-inset-bottom。", "檢查 web/src/styles/login.css 的視埠高度與深色配色 token，替換為 100dvh 與 safe-area-inset-bottom。", "Inspecting login.css viewport height and dark-mode border contrast; switching to 100dvh and safe-area-inset-bottom.", "`login.css` のビューポート高とダークモード枠線を確認し、`100dvh` と `safe-area-inset-bottom` に修正します。", "login.css görünüm yüksekliği ve koyu mod kenarlık kontrastı inceleniyor; 100dvh ve safe-area-inset-bottom kullanımına geçiliyor."),
                    thinkingDuration: "1.9s",
                    toolDetails: [
                        ["name": "read_file", "summary": "web/src/styles/login.css (L1-L92)", "status": "done", "duration": "0.1s", "stepIndex": 1],
                        ["name": "edit_file", "summary": "web/src/styles/login.css (+11/-3)", "status": "done", "duration": "0.2s", "stepIndex": 1]
                    ]
                ),
                Self.agentMsg(
                    id: "c08-a2",
                    step: 2,
                    model: "gemini-3.8-flash-high",
                    modelName: "Gemini 3.8 Flash (High)",
                    text: Self.t(
                        """
                        已修复 `web/src/styles/login.css` 两处样式兼容性问题：

                        - **安全区适配**：底部操作栏改为 `padding-bottom: calc(20px + env(safe-area-inset-bottom))`，并开启 `100dvh` 视口高度避免软键盘顶起错位。
                        - **深色模式对比度**：增加 `@media (prefers-color-scheme: dark)` 输入框边框 `rgba(255, 255, 255, 0.22)`，聚焦态使用品牌蓝高光环。
                        """,
                        """
                        已修復 `web/src/styles/login.css` 兩處樣式相容性問題：

                        - **安全區版面調整**：底部操作列改為 `padding-bottom: calc(20px + env(safe-area-inset-bottom))`，並啟用 `100dvh` 視埠高度避免虛擬鍵盤頂起錯位。
                        - **深色模式對比度**：新增 `@media (prefers-color-scheme: dark)` 輸入框邊框 `rgba(255, 255, 255, 0.22)`，聚焦態採用品牌藍高光環。
                        """,
                        """
                        Updated `web/src/styles/login.css` to fix both issues:

                        - **Safe-Area Padding**: Applied `padding-bottom: calc(20px + env(safe-area-inset-bottom))` and `min-height: 100dvh` for keyboard resize stability.
                        - **Dark Mode Contrast**: Bumped `@media (prefers-color-scheme: dark)` input border alpha to `0.22` with a crisp focus ring.
                        """,
                        """
                        `web/src/styles/login.css` の 2 点を修正しました：

                        - **セーフエリア対応**：下部バーに `padding-bottom: calc(20px + env(safe-area-inset-bottom))` と `min-height: 100dvh` を適用し、キーボード表示時のズレを防止。
                        - **ダークモード視認性**：`@media (prefers-color-scheme: dark)` の入力枠線を `rgba(255, 255, 255, 0.22)` に引き上げ、フォーカスリングを追加。
                        """,
                        """
                        Her iki sorunu gidermek için `web/src/styles/login.css` güncellendi:

                        - **Safe-Area Boşluğu**: Alt işlem çubuğuna `padding-bottom: calc(20px + env(safe-area-inset-bottom))` ve klavye açılışında kaymayı önlemek için `min-height: 100dvh` eklendi.
                        - **Koyu Mod Kontrastı**: `@media (prefers-color-scheme: dark)` altında giriş kutusu kenarlık opaklığı `rgba(255, 255, 255, 0.22)` düzeyine çıkarıldı ve belirgin odak halkası eklendi.
                        """
                    ),
                    timestamp: isoAgo(minutes: 277)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 277),
            unread: false,
            pinned: false,
            modelId: "gemini-3.8-flash-high",
            modelName: "Gemini 3.8 Flash (High)",
            startedAt: isoAgo(minutes: 280),
            contextMeter: Self.meter(used: 42_900, maxTokens: 512_000, tps: 184.0, ttft: 1.4),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [
                DemoFileDiff(
                    fileUri: "file:///Users/demo/Projects/antigravity-mobile/web/src/styles/login.css",
                    fileName: "web/src/styles/login.css",
                    actionType: "MODIFY",
                    additions: 11,
                    deletions: 3,
                    diffLines: [
                        ("DELETE", "  min-height: 100vh;"),
                        ("DELETE", "  padding-bottom: 20px;"),
                        ("INSERT", "  min-height: 100dvh;"),
                        ("INSERT", "  padding-bottom: calc(20px + env(safe-area-inset-bottom));"),
                        ("INSERT", "@media (prefers-color-scheme: dark) { .auth-input { border-color: rgba(255,255,255,0.22); } }")
                    ]
                )
            ],
            chapters: []
        )

        // 17. Pure Chat: Weekend Travel Itinerary
        let c09Chat = Conversation(
            id: "demo-0009-chat",
            title: Self.t("杭州西湖三日慢游行程", "日月潭與鹿谷茶鄉三日慢旅", "3-day Lake Tahoe & Napa itinerary", "京都・宇治 2泊3日のんびり家族旅行プラン", "Urla ve Çeşme 3 günlük sakin gezi planı", vi: "Lịch trình 3 ngày Lake Tahoe & Napa", ko: "레이크 타호·나파 2박 3일 여행 일정", ptBR: "Roteiro de 3 dias em Lake Tahoe e Napa", ru: "Маршрут на 3 дня: Тахо и Напа", es: "Itinerario de 3 días: Tahoe y Napa", de: "3-Tage-Route Lake Tahoe & Napa", fr: "Itinéraire 3 jours : Lake Tahoe et Napa", id: "Rencana perjalanan 3 hari Lake Tahoe & Napa", th: "แผนเที่ยว 3 วัน Lake Tahoe และ Napa", it: "Itinerario 3 giorni: Lake Tahoe e Napa", pl: "3-dniowy plan podróży: Lake Tahoe i Napa", ar: "برنامج رحلة 3 أيام إلى Lake Tahoe وNapa", uk: "3-денний маршрут до Lake Tahoe та Napa", he: "מסלול טיול ל-3 ימים ב-Lake Tahoe ו-Napa", ms: "Itinerari 3 Hari ke Lake Tahoe & Napa"),
            workspaceName: "Chat",
            workspaceUri: "",
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("4秒", "4秒", "4s", "4秒", "4 sn"),
            messages: [
                Self.userMsg(
                    id: "c09-u0",
                    step: 0,
                    text: Self.t("下周末带爸妈去杭州玩三天两晚，不想太赶，想吃点地道的杭帮菜、逛逛西湖与茶园，帮我排一份舒适行程。", "下週末帶爸媽去南投日月潭玩三天兩夜，不想太趕，想吃在地料理、沿著湖畔散步再逛茶園，幫我排一份舒適行程。", "Plan a relaxed 3-day weekend trip with parents around Lake Tahoe & Napa: easy scenic walks, local dining, and tea/vineyard stops without rushing.", "来週末に両親と京都へ 2 泊 3 日で行きます。歩き疲れすぎないペースで、京料理や静かなお寺、宇治茶を楽しめるゆったりプランを組んで。", "Gelecek hafta sonu annem ve babamla Urla ve Çeşme'ye 3 günlük bir gezi planlıyoruz. Yorucu olmadan sahilde yürüyüş, güzel Ege mutfağı ve bağ rotası içeren rahat bir program hazırlar mısın?"),
                    timestamp: isoAgo(minutes: 420)
                ),
                Self.agentMsg(
                    id: "c09-a1",
                    step: 1,
                    model: "gemini-3.8-flash-high",
                    modelName: "Gemini 3.8 Flash (High)",
                    text: Self.t(
                        """
                        为你规划了一份节奏舒缓、兼顾西湖人文与茶山清净的 **杭州 3 天 2 晚舒适版行程**：

                        ### Day 1 · 西湖北线漫步（住湖滨 / 曲院风荷附近）
                        - **上午**：曲院风荷 → 苏堤北段慢慢走，避开中午晒段（可随时搭景区观光车）。
                        - **午餐**：楼外楼或知味观总店（东坡肉、西湖醋鱼、龙井虾仁，建议 11:15 前拿号）。
                        - **下午**：孤山公园 + 西泠印社小坐喝茶，傍晚在断桥看夕阳。

                        ### Day 2 · 灵隐禅意与龙井茶香
                        - **08:30**：趁人少游览飞来峰与灵隐寺，平缓步行 2 小时即可。
                        - **下午**：打车去**梅家坞 / 龙井村**，挑一家茶农小院泡一壶明前狮峰龙井、吃农家竹林土鸡煲。
                        - **晚上**：城隍阁或河坊街走走消化食，不必硬挤网红点。

                        ### Day 3 · 运河慢生活与返程
                        - **上午**：小河直街 / 桥西历史街区喝咖啡散步，逛刀剪剑博物馆。
                        - **伴手礼**：知味观现烤鲜肉月饼、狮峰龙井散茶（按克买更鲜）。

                        **出行贴士**：带一把晴雨两用伞和防滑平底鞋；苏堤、灵隐景区步行石板路偏多，景区观光车按段招手即停，带长辈非常省力。
                        """,
                        """
                        為你規劃了一份節奏舒緩、兼顧湖光山色與茶鄉清幽的 **日月潭與鹿谷茶鄉 3 天 2 夜舒適版行程**：

                        ### Day 1 · 日月潭北岸慢步（住水社碼頭／向山附近）
                        - **上午**：沿著向山自行車道與涵碧步道慢慢散步，坡度平緩、避開正午日曬（也可隨時搭環湖遊艇）。
                        - **午餐**：水社老街在地邵族風味餐（總統魚、阿薩姆紅茶控肉、山蘇，建議 11:30 前入座）。
                        - **下午**：向山遊客中心喝杯日月潭紅茶歇腳，傍晚在耶穌堂周邊欣賞湖面夕陽。

                        ### Day 2 · 溪頭森呼吸與鹿谷茶香
                        - **08:30**：趁清晨人少前往溪頭自然教育園區，走平坦的大學池林道約 2 小時即可。
                        - **下午**：驅車前往**鹿谷凍頂茶區**，挑一家在地茶農茶坊現泡一壺高山烏龍、品嚐竹筍土雞鍋。
                        - **晚上**：在妖怪村或溫泉會館悠閒散步泡湯，不必趕場打卡熱門景點。

                        ### Day 3 · 車埕木業小鎮與返程
                        - **上午**：走訪車埕老街、儲木池湖畔喝咖啡散步，逛木業展示館。
                        - **伴手禮**：日月潭台茶 18 號紅玉紅茶、鹿谷手工茶梅與炭焙烏龍茶葉。

                        **出行小叮嚀**：山區早晚溫差較大，建議攜帶輕薄防風外套與防滑平底鞋；步道以木棧道與柏油路為主，搭配環湖巴士或包車，帶長輩出遊相當輕鬆省力。
                        """,
                        """
                        Here is an unhurried **3-Day Lake Tahoe & Napa Weekend Itinerary** tailored for easy walking:

                        ### Day 1 · Emerald Bay & Lakeside Promenade
                        - **Morning**: Drive the West Shore scenic overlook with short flat boardwalk stops at Vikingsholm overlook.
                        - **Lunch**: Book an early 11:30 AM lakefront table in Tahoe City for seasonal California fare.
                        - **Sunset**: Relax on the deck at Commons Beach before checking in.

                        ### Day 2 · Morning Forest Stroll & Valley Tastings
                        - **08:30 AM**: Beat the crowds with an easy paved walk along the Truckee River path.
                        - **Afternoon**: Cross over to Napa Valley for a seated estate tasting and shaded courtyard lunch.
                        - **Evening**: Unhurried dinner in downtown Yountville.

                        ### Day 3 · Roastery Coffee & Departure
                        - **Morning**: Grab pour-over coffee, browse Oxbow Public Market for artisan olive oil and local pastries, then head home.

                        **Travel Tip**: Pack layered jackets for cool lakeside mornings and cushioned walking shoes for cobblestone market walkways.
                        """,
                        """
                        ご両親と無理なく回れる **京都・宇治 2 泊 3 日ゆったりプラン** を作成しました：

                        ### 1日目 · 南禅寺周辺と鴨川さんぽ
                        - **午前**：南禅寺・哲学の道を平坦ルートでゆっくり散策（疲れたらすぐタクシー移動できる動線）。
                        - **昼食**：11:15 早め予約で湯豆腐と季節の京おばんざいランチ。
                        - **夕方**：鴨川沿いの甘味処でひと休みしてからチェックイン。

                        ### 2日目 · 朝の大原と宇治の茶房めぐり
                        - **08:30**：混雑前に三千院の苔庭を 2 時間ほど静かに散策。
                        - **午後**：宇治へ移動し、老舗茶舗で挽きたて抹茶と茶そばを堪能。
                        - **夜**：先斗町の落ち着いた個室で京懐石。

                        ### 3日目 · 朝カフェとお土産選び
                        - **午前**：堀川周辺のロースタリーでハンドドリップ珈琲、京都駅で宇治新茶や生八ツ橋を購入して帰路へ。

                        **旅のメモ**：石畳が多いためクッション性の高い靴と晴雨兼用傘があると安心です。
                        """,
                        """
                        Ailenizle yorulmadan, Ege lezzetleri ve sakin yürüyüş rotalarıyla keyifle gezebileceğiniz **3 Günlük Urla & Çeşme Gezi Planı**:

                        ### 1. Gün · Urla İskele ve Sanat Sokağı
                        - **Sabah**: Urla İskele sahilinde düz ve rahat bir yürüyüş, ardından deniz kenarında serpme Ege kahvaltısı.
                        - **Öğle**: Sanat Sokağı'nda kısa bir gezinti ve yöresel ot yemekleriyle sakin bir öğle yemeği (12:00 öncesi gitmek rahat yer bulmanızı sağlar).
                        - **Akşamüstü**: Karantina Adası manzarasına karşı Türk kahvesi molası ve gün batımı.

                        ### 2. Gün · Urla Bağ Yolu ve Zeytinyağı Kültürü
                        - **09:00**: Kalabalık başlamadan Klazomenai Zeytinyağı İşliği ve Köstem Zeytinyağı Müzesi'ni rahat tempoda ziyaret.
                        - **Öğle**: **Urla Bağ Yolu** üzerindeki gölgeli bir bağ evinde tadım ve uzun öğle yemeği.
                        - **Akşam**: Çeşme'ye geçiş ve marinada hafif bir akşam yürüyüşü.

                        ### 3. Gün · Alaçatı Sabahı ve Dönüş
                        - **Sabah**: Kalabalık olmadan Alaçatı taş sokaklarında sabah kahvesi, damla sakızlı kurabiye ve yerel zeytinyağı alışverişi sonrası dönüş.

                        **Gezi İpucu**: Akşamları sahil esintisi için ince bir hırka ve taş sokaklar için yumuşak tabanlı rahat yürüyüş ayakkabısı almanız iyi olur.
                        """
                    ),
                    timestamp: isoAgo(minutes: 416)
                )
            ],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: ago(minutes: 416),
            unread: false,
            pinned: false,
            modelId: "gemini-3.8-flash-high",
            modelName: "Gemini 3.8 Flash (High)",
            startedAt: isoAgo(minutes: 420),
            contextMeter: Self.meter(used: 18_400, maxTokens: 512_000, tps: 192.4, ttft: 1.1),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: nil,
            changes: [],
            chapters: []
        )


        return (
            c05Redesign: c05Redesign,
            c06Invoice: c06Invoice,
            c13WorkflowApproval: c13WorkflowApproval,
            c14Running: c14Running,
            c15Overflow: c15Overflow,
            c07Python: c07Python,
            c16Notebook: c16Notebook,
            c08LoginStyle: c08LoginStyle,
            c09Chat: c09Chat
        )
    }
}
