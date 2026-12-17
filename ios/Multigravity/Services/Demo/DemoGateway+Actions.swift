import Foundation
import CryptoKit
import UniformTypeIdentifiers

extension DemoGateway {
    // MARK: - Actions

    func createConversation(workspace: String?, model: String?) -> String {
        lock.lock()
        defer { lock.unlock() }
        nextIdCounter += 1
        let id = String(format: "demo-%04d-live", nextIdCounter)
        let matched = projects.first { $0.workspaceUri == workspace || $0.name == workspace || $0.path == workspace }
        let wsName = matched?.name ?? "Chat"
        let wsUri = matched?.workspaceUri ?? "chat"
        let chosenModel = (model?.isEmpty == false) ? model! : activeGlobalModelId
        let conv = Conversation(
            id: id,
            title: Self.t("新对话", "新對話", "New Chat", "新規チャット", "Yeni Sohbet"),
            workspaceName: wsName,
            workspaceUri: wsUri,
            status: "CASCADE_RUN_STATUS_IDLE",
            duration: Self.t("0秒", "0秒", "0s", "0秒", "0 sn"),
            messages: [],
            pendingInteraction: nil,
            canProceed: false,
            proceedArtifactUri: nil,
            runningTasks: [],
            queuedMessages: [],
            lastModified: Date(),
            unread: false,
            pinned: false,
            modelId: chosenModel,
            modelName: ModelDefaultsLogic.displayName(forID: chosenModel),
            startedAt: Self.iso(Date()),
            contextMeter: ContextMeterItem(
                usedTokens: 0,
                maxTokens: 512_000,
                percentage: 0,
                inputTokens: 0,
                outputTokens: 0,
                cacheReadTokens: 0,
                thinkingTokens: 0,
                timeToFirstTokenSec: nil,
                streamingDurationSec: nil,
                tokensPerSecond: nil,
                isOverflow: false,
                errorKind: "none"
            ),
            swarm: nil,
            subagents: [],
            parentConversationId: nil,
            subagentRole: nil,
            gitStatus: matched?.isWorkspace == true ? DemoGitState(
                repoName: wsName,
                branch: "main",
                upstream: "origin/main",
                ahead: 0,
                behind: 0,
                detached: false,
                files: [],
                githubTarget: ["host": "github.com", "owner": "demo-dev", "repo": wsName, "branch": "main"],
                pullRequests: []
            ) : nil,
            changes: [],
            chapters: []
        )
        conversations.insert(conv, at: 0)
        return id
    }

    func switchModel(cascadeId: String?, modelEnum: String) {
        lock.lock()
        defer { lock.unlock() }
        let trimmed = modelEnum.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedId: String
        if !trimmed.isEmpty && !trimmed.uppercased().hasPrefix("MODEL_") {
            resolvedId = trimmed
        } else {
            resolvedId = ModelCatalogStore.shared.id(forEnum: trimmed)
                ?? ModelDefaultsLogic.staticIDByEnum[trimmed]
                ?? activeGlobalModelId
        }
        activeGlobalModelId = resolvedId
        if let cid = cascadeId, !cid.isEmpty,
           let idx = conversations.firstIndex(where: { $0.id == cid }) {
            conversations[idx].modelId = resolvedId
            conversations[idx].modelName = ModelDefaultsLogic.displayName(forID: resolvedId)
        }
    }

    @discardableResult
    func send(
        cascadeId: String,
        text: String,
        clientMessageId: String? = nil,
        media: [String]? = nil,
        attachmentIds: [String] = [],
        deliveryStrategy: Int? = nil,
        slashCommands: [[String: Any]]? = nil,
        isArtifactApproval: Bool = false
    ) -> String? {
        lock.lock()
        guard let idx = conversations.firstIndex(where: { $0.id == cascadeId }) else {
            lock.unlock()
            return nil
        }

        // Resolve uploaded attachment IDs to file lines
        var attachmentLines: [String] = []
        var attachmentNames: [String] = []
        for aid in attachmentIds {
            guard let f = files.values.first(where: { $0.id == aid }) else {
                lock.unlock()
                return Self.t("附件不存在或已过期", "附件不存在或已過期", "Attachment not found or expired", "添付ファイルが見つからないか有効期限切れです", "Ek bulunamadı veya süresi doldu")
            }
            attachmentLines.append(Self.attachmentLine(path: f.path, name: f.name, size: Int64(f.data.count)))
            attachmentNames.append(f.name)
        }

        if isArtifactApproval {
            let isRedesign = cascadeId == "demo-0005-redesign"
            conversations[idx].canProceed = false
            conversations[idx].proceedArtifactUri = nil
            conversations[idx].status = "CASCADE_RUN_STATUS_RUNNING"
            conversations[idx].lastModified = Date()
            lock.unlock()

            DispatchQueue.global().asyncAfter(deadline: .now() + 0.9) {
                self.lock.lock()
                defer { self.lock.unlock() }
                guard let i = self.conversations.firstIndex(where: { $0.id == cascadeId }) else { return }
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.toolMsg(id: "\(cascadeId)-tool-\(s1)", step: s1, tools: ["write_file", "run_command", "read_file"]))
                let s2 = self.conversations[i].messages.count
                let replyText = isRedesign
                    ? Self.t(
                        "已按方案完成首页改版：\n\n- ✅ 抽出 `Hero`、`CaseStudies`、`Pricing` 三个组件\n- ✅ 首屏只保留「免费试用」主按钮\n- ✅ 客户案例上移到第二屏\n- ✅ 价格区块改为三档对比卡片\n- ✅ 接入转化埋点（`home_cta_click`）\n\n测试全部通过，改动已提交到 `feat/home-redesign` 分支。",
                        "已按方案完成首頁改版：\n\n- ✅ 抽出 `Hero`、`CaseStudies`、`Pricing` 三個元件\n- ✅ 首屏僅保留「免費試用」主按鈕\n- ✅ 客戶案例上移至第二屏\n- ✅ 價格區塊改為三檔對比卡片\n- ✅ 接入轉換埋點（`home_cta_click`）\n\n測試全部通過，變更已提交至 `feat/home-redesign` 分支。",
                        "Completed the homepage redesign as planned:\n\n- ✅ Extracted `Hero`, `CaseStudies`, and `Pricing` components\n- ✅ Kept a single primary \"Start Free Trial\" CTA above the fold\n- ✅ Moved Customer Case Studies into Section 2\n- ✅ Switched Pricing to a 3-tier comparison grid\n- ✅ Wired conversion telemetry (`home_cta_click`)\n\nAll tests passed and changes are committed to `feat/home-redesign`.",
                        "計画どおりトップページの刷新を完了しました：\n\n- ✅ `Hero`・`CaseStudies`・`Pricing` の3コンポーネントを分離\n- ✅ ファーストビューの主ボタンを「無料で試す」に一本化\n- ✅ 導入事例を第2セクションへ引き上げ\n- ✅ 料金セクションを3プラン比較カードに変更\n- ✅ CV計測イベント（`home_cta_click`）を接続\n\n全テスト通過済み、`feat/home-redesign` ブランチへコミット済みです。",
                        "Ana sayfa yenilemesi plana uygun şekilde tamamlandı:\n\n- ✅ `Hero`, `CaseStudies` ve `Pricing` bileşenleri ayrıştırıldı\n- ✅ Üst bölümde yalnızca tek bir ana \"Ücretsiz Dene\" CTA düğmesi bırakıldı\n- ✅ Müşteri Hikayeleri 2. bölüme taşındı\n- ✅ Fiyatlandırma 3 katmanlı karşılaştırma kartlarına geçirildi\n- ✅ Dönüşüm izleme olayları (`home_cta_click`) bağlandı\n\nTüm testler geçti ve değişiklikler `feat/home-redesign` branch'ine commit edildi."
                    )
                    : Self.t(
                        "已按审批通过的方案完成实施与本地验证：\n\n1. 更新核心模块化边界，保留旧接口向后兼容。\n2. 全部单元测试与编译校验均已通过 ✅。\n\n如需查看本次修改的增量 Diff 或直接 Commit，可点击顶部栏的 **Changes** / **Commit**。",
                        "已按審批通過的方案完成實施與本機驗證：\n\n1. 更新核心模組化邊界，保留舊介面向上相容。\n2. 全部單元測試與編譯校驗均已通過 ✅。\n\n如需查看本次修改的增量 Diff 或直接 Commit，可點擊頂部列的 **Changes** / **Commit**。",
                        "Implemented the approved plan and completed local verification:\n\n1. Updated core module boundaries while keeping legacy API compatibility.\n2. All unit tests and build checks passed ✅.\n\nTap **Changes** or **Commit** in the top bar to inspect the incremental diff.",
                        "承認された計画に沿って実装とローカル検証を完了しました：\n\n1. 既存 API の後方互換を保ちつつコアモジュール境界を整理。\n2. 単体テストおよびビルド検証をすべてパス ✅。\n\n差分確認やコミットは上部バーの **Changes** / **Commit** から確認できます。",
                        "Onaylanan plan uygulandı ve yerel doğrulama tamamlandı:\n\n1. Eski API uyumluluğu korunarak temel modül sınırları güncellendi.\n2. Tüm birim testleri ve derleme kontrolleri başarıyla geçti ✅.\n\nArtımlı diff'i incelemek veya commit etmek için üst çubuktaki **Değişiklikler** / **Commit** düğmesine dokunun."
                    )
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-agent-\(s2)",
                    step: s2,
                    model: self.conversations[i].modelId,
                    modelName: self.conversations[i].modelName,
                    text: replyText
                ))
                self.conversations[i].status = "CASCADE_RUN_STATUS_IDLE"
                self.conversations[i].duration = Self.t("4秒", "4秒", "4s", "4秒", "4 sn")
                self.conversations[i].lastModified = Date()
                self.bumpContextMeter(at: i, addInput: 3_200, addOutput: 410, speed: 54.6, ttft: 0.61)
            }
            return nil
        }

        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)

        // If already running, queue the message briefly then drain it
        if conversations[idx].status == "CASCADE_RUN_STATUS_RUNNING" && !trimmed.isEmpty {
            let qid = "q-\(UUID().uuidString.prefix(8))"
            conversations[idx].queuedMessages.append([
                "id": qid,
                "text": trimmed,
                "createdAt": Self.iso(Date()),
                "clientMessageId": clientMessageId ?? ""
            ])
            conversations[idx].lastModified = Date()
            let shouldAutoDrain = deliveryStrategy != 2
            lock.unlock()

            if shouldAutoDrain {
                DispatchQueue.global().asyncAfter(deadline: .now() + 1.1) {
                    self.lock.lock()
                    guard let i = self.conversations.firstIndex(where: { $0.id == cascadeId }) else {
                        self.lock.unlock()
                        return
                    }
                    self.conversations[i].queuedMessages.removeAll { ($0["id"] as? String) == qid }
                    self.conversations[i].status = "CASCADE_RUN_STATUS_IDLE"
                    self.lock.unlock()
                    self.send(cascadeId: cascadeId, text: trimmed, clientMessageId: clientMessageId, media: media, attachmentIds: attachmentIds, slashCommands: slashCommands)
                }
            }
            return nil
        }

        if conversations[idx].title == "新对话" || conversations[idx].title == "新對話" || conversations[idx].title == "New Chat" || conversations[idx].title == "新規チャット" || conversations[idx].title == "Yeni Sohbet", !trimmed.isEmpty {
            conversations[idx].title = String(trimmed.prefix(24))
        }

        let imageUrls: [String]? = media?.enumerated().map { offset, b64 in
            let name = "photo-\(UUID().uuidString.prefix(6))-\(offset + 1).jpg"
            let cleanB64 = b64.components(separatedBy: ",").last ?? b64
            let data = Data(base64Encoded: cleanB64) ?? Data()
            let path = "\(Self.inboxPath)/\(name)"
            files[path] = StoredFile(id: Self.fileID(for: data), name: name, data: data, path: path)
            return "file://\(path)"
        }

        // Clear any trailing error steps when continuing
        if trimmed == "Continue" || conversations[idx].status == "CASCADE_RUN_STATUS_ERROR" {
            conversations[idx].messages.removeAll { $0.type == "error" }
        }

        let step = conversations[idx].messages.count
        let slashNames: [String] = (slashCommands ?? []).compactMap { dict in
            let n = (dict["name"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            return n.isEmpty ? nil : n
        }
        let slashPrefix = slashNames.map { "/\($0)" }.joined(separator: " ")
        var displayUserText: String
        if !slashPrefix.isEmpty {
            displayUserText = trimmed.isEmpty ? slashPrefix : "\(slashPrefix) \(trimmed)"
        } else {
            displayUserText = trimmed.isEmpty ? "Continue" : trimmed
        }
        if !attachmentLines.isEmpty {
            let block = AttachmentRules.localizedBlockHeader + "\n" + attachmentLines.joined(separator: "\n")
            displayUserText = displayUserText == "Continue" ? block : "\(displayUserText)\n\n\(block)"
        }
        var userM = Self.userMsg(
            id: "\(cascadeId)-u-\(step)",
            step: step,
            text: displayUserText,
            imageUrls: imageUrls,
            slashCommands: slashCommands
        )
        userM.clientMessageId = clientMessageId
        if trimmed != "Continue" || !attachmentLines.isEmpty || !slashNames.isEmpty {
            conversations[idx].messages.append(userM)
        }
        conversations[idx].canProceed = false
        conversations[idx].pendingInteraction = nil
        conversations[idx].status = "CASCADE_RUN_STATUS_RUNNING"
        conversations[idx].lastModified = Date()
        let activeModelId = conversations[idx].modelId
        let activeModelName = conversations[idx].modelName
        let isLogin500 = cascadeId == "demo-0002-login-500"
        lock.unlock()

        DispatchQueue.global().asyncAfter(deadline: .now() + 0.85) {
            self.lock.lock()
            defer { self.lock.unlock() }
            guard let i = self.conversations.firstIndex(where: { $0.id == cascadeId }),
                  self.conversations[i].status == "CASCADE_RUN_STATUS_RUNNING" else { return }

            let promptText = trimmed.isEmpty ? "Continue" : trimmed
            let lower = promptText.lowercased()
            let isCompactSlash = slashNames.contains(where: { $0.lowercased() == "compact" })
            if isCompactSlash || lower.hasPrefix("/compact") {
                let s = self.conversations[i].messages.count
                let prevPct = self.conversations[i].contextMeter?.percentage ?? 88.0
                let newUsed: Int64 = 124_600
                let maxT: Int64 = 512_000
                let newPct = Double(newUsed) / Double(maxT) * 100.0
                self.conversations[i].contextMeter = ContextMeterItem(
                    usedTokens: newUsed,
                    maxTokens: maxT,
                    percentage: newPct,
                    inputTokens: 12_400,
                    outputTokens: 640,
                    cacheReadTokens: 31_200,
                    thinkingTokens: 480,
                    timeToFirstTokenSec: 0.44,
                    streamingDurationSec: 2.1,
                    tokensPerSecond: 61.4,
                    isOverflow: false,
                    errorKind: nil
                )
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s)",
                    step: s,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: String(
                        format: Self.t(
                            "已完成上下文压缩 **`/compact`** ✅\n\n- 上下文占用从 **%.1f%%** 降至 **%.1f%%**（124.6K / 512K tokens）\n- 保留了核心需求、文件路径、改动 Diff 与验收约束，移除了冗余中间工具输出\n\n现在可以继续畅通对话了。",
                            "已完成上下文壓縮 **`/compact`** ✅\n\n- 上下文佔用從 **%.1f%%** 降至 **%.1f%%**（124.6K / 512K tokens）\n- 保留了核心需求、檔案路徑、變更 Diff 與驗收約束，移除了冗餘中間工具輸出\n\n現在可以繼續暢通對話了。",
                            "Compacted conversation context via **`/compact`** ✅\n\n- Context usage dropped from **%.1f%%** to **%.1f%%** (124.6K / 512K tokens)\n- Preserved key requirements, file paths, code diffs, and constraints while trimming intermediate tool noise",
                            "コンテキスト圧縮 **`/compact`** を完了しました ✅\n\n- コンテキスト使用率：**%.1f%%** → **%.1f%%**（124.6K / 512K tokens）\n- 主要要件・ファイルパス・差分・制約を保持し、冗長な中間ツール出力を整理\n\nこのままスムーズに会話を続けられます。",
                            "Sohbet bağlamı **`/compact`** ile sıkıştırıldı ✅\n\n- Bağlam kullanımı **%%%.1f** → **%%%.1f** seviyesine düştü (124.6K / 512K token)\n- Temel gereksinimler, dosya yolları, kod diff'leri ve kısıtlamalar korunurken ara araç çıktıları temizlendi\n\nSohbete sorunsuzca devam edebilirsiniz."
                        ),
                        prevPct, newPct
                    )
                ))
            } else if trimmed == "Continue" && isLogin500 {
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.toolMsg(id: "\(cascadeId)-t-\(s1)", step: s1, tools: ["read_file", "edit_file"]))
                let s2 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s2)",
                    step: s2,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: Self.t(
                        """
                        已恢复。根据日志，500 来自 `session_store` 的连接池耗尽：高峰期登录请求并发超过了连接池上限（20）。

                        ```diff
                        - pool = create_pool(max_size=20)
                        + pool = create_pool(max_size=100, acquire_timeout=3)
                        ```

                        我已调大连接池并加上获取超时，超时会返回 503 而不是挂起。建议上线后观察 `pool_wait_ms` 指标。
                        """,
                        """
                        已恢復。根據日誌，500 來自 `session_store` 的連線池耗盡：尖峰時段登入請求並行超過了連線池上限（20）。

                        ```diff
                        - pool = create_pool(max_size=20)
                        + pool = create_pool(max_size=100, acquire_timeout=3)
                        ```

                        我已調大連線池並加上取得逾時，逾時會回傳 503 而非掛起。建議上線後觀察 `pool_wait_ms` 指標。
                        """,
                        """
                        Recovered. Logs show the 500 errors came from `session_store` connection pool exhaustion under peak concurrent logins (pool limit: 20).

                        ```diff
                        - pool = create_pool(max_size=20)
                        + pool = create_pool(max_size=100, acquire_timeout=3)
                        ```

                        I raised the pool size to 100 and added an acquire timeout so overload fails fast with HTTP 503 instead of hanging. Monitor `pool_wait_ms` after rollout.
                        """,
                        """
                        復旧しました。ログを確認したところ、500 エラーの原因はピーク時の同時ログイン集中による `session_store` コネクションプール枯渇（上限 20）でした。

                        ```diff
                        - pool = create_pool(max_size=20)
                        + pool = create_pool(max_size=100, acquire_timeout=3)
                        ```

                        プール上限を 100 に引き上げ、取得タイムアウト（3秒）を設定してハングせず HTTP 503 で即時フェイルするよう修正しました。リリース後は `pool_wait_ms` 指標の監視をおすすめします。
                        """,
                        """
                        Kurtarma tamamlandı. Günlüklere göre 500 hataları, yoğun eşzamanlı giriş trafiğinde `session_store` bağlantı havuzunun tükenmesinden kaynaklanıyor (havuz limiti: 20).

                        ```diff
                        - pool = create_pool(max_size=20)
                        + pool = create_pool(max_size=100, acquire_timeout=3)
                        ```

                        Havuz boyutunu 100'e çıkardım ve edinme zaman aşımı (3 sn) ekledim; böylece aşırı yükte takılmak yerine hızlıca HTTP 503 döner. Yayın sonrası `pool_wait_ms` metriğini izlemenizi öneririm.
                        """
                    )
                ))
                self.bumpContextMeter(at: i, addInput: 2_100, addOutput: 310, speed: 52.4, ttft: 0.58)
            } else if lower.hasPrefix("/workflow") || lower.contains("run_workflow") || lower.contains("工作流") || lower.contains("iş akışı") {
                let wfSubId = "demo-subagent-live-wf-\(self.nextIdCounter)"
                self.nextIdCounter += 1
                let wfObj: [String: Any] = [
                    "description": Self.t("实时触发的多智能体并发工作流", "即時觸發的多代理並行工作流", "On-Demand Multi-Agent Parallel Workflow", "オンデマンド並列マルチエージェントワークフロー", "İsteğe Bağlı Çoklu Agent Paralel İş Akışı"),
                    "scriptPath": "workflows/live_pipeline.py",
                    "phases": [
                        [
                            "name": Self.t("Phase 1 · 并发采集与静态检查", "Phase 1 · 並行採集與靜態檢查", "Phase 1 · Parallel Collection & Static Audit", "Phase 1 · 並列収集＆静的チェック", "Aşama 1 · Paralel Toplama ve Statik Denetim"),
                            "status": "done",
                            "logs": [
                                "[00:00.2] spawn parallel workers (n=2)",
                                "[00:01.1] scanner finished: 0 critical issues"
                            ],
                            "subagents": [
                                [
                                    "conversationId": "demo-subagent-audit-1",
                                    "typeName": "research",
                                    "role": Self.t("依赖与静态审计官", "相依與靜態審計官", "Dependency & Static Auditor", "依存関係・静的監査担当", "Bağımlılık ve Statik Denetçi"),
                                    "modelTier": "flash",
                                    "status": "done",
                                    "stepCount": 4,
                                    "title": Self.t("依赖与静态审计官", "相依與靜態審計官", "Dependency & Static Auditor", "依存関係・静的監査担当", "Bağımlılık ve Statik Denetçi")
                                ]
                            ]
                        ],
                        [
                            "name": Self.t("Phase 2 · 方案综合与收敛", "Phase 2 · 方案綜合與收斂", "Phase 2 · Synthesis & Verification", "Phase 2 · 統合レビュー＆検証", "Aşama 2 · Sentez ve Doğrulama"),
                            "status": "done",
                            "logs": ["[00:02.0] aggregated summary & emitted JSON finish contract"],
                            "subagents": [
                                [
                                    "conversationId": wfSubId,
                                    "typeName": "research",
                                    "role": Self.t("结论校验子代理", "結論校驗子代理", "Verification Subagent", "検証サブエージェント", "Doğrulama Subagent'ı"),
                                    "modelTier": "pro",
                                    "status": "done",
                                    "stepCount": 3,
                                    "title": Self.t("结论校验子代理", "結論校驗子代理", "Verification Subagent", "検証サブエージェント", "Doğrulama Subagent'ı")
                                ]
                            ]
                        ]
                    ],
                    "logs": [
                        "workflow engine initialized (max_parallel=4)",
                        "all phases converged cleanly in 2.3s"
                    ],
                    "output": Self.t("全部 2 个阶段已完成，无阻断风险。", "全部 2 個階段已完成，無阻斷風險。", "All 2 phases completed with zero blocking findings.", "全 2 フェーズが完了し、ブロッキングリスクはありません。", "2 aşamanın tamamı engelleyici bulgu olmadan tamamlandı."),
                    "resultJson": "{\"ok\":true,\"phases\":2,\"findings\":0,\"recommendedNextStep\":\"ready_to_commit\"}",
                    "status": "done",
                    "duration": "2.3s"
                ]
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Message(
                    id: "\(cascadeId)-wf-\(s1)",
                    type: "workflow",
                    text: "",
                    toolCount: 1,
                    toolNames: ["run_workflow"],
                    stepIndex: s1,
                    workflow: wfObj
                ))
                let s2 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s2)",
                    step: s2,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: Self.t("动态工作流已执行完毕，详见上方工作流编排卡片中的阶段日志与 JSON 产物。", "動態工作流已執行完畢，詳見上方工作流編排卡片中的階段日誌與 JSON 產物。", "Dynamic workflow completed. Inspect phase logs and JSON artifacts in the workflow card above.", "動的ワークフローの実行が完了しました。上のワークフローカードから各フェーズのログと JSON 成果物を確認できます。", "Dinamik iş akışı tamamlandı. Aşama günlüklerini ve JSON çıktılarını yukarıdaki iş akışı kartından inceleyebilirsiniz.")
                ))
                self.bumpContextMeter(at: i, addInput: 4_800, addOutput: 520, speed: 58.2, ttft: 0.55)
            } else {
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.toolMsg(id: "\(cascadeId)-t-\(s1)", step: s1, tools: ["read_file", "grep_search"]))
                let s2 = self.conversations[i].messages.count
                let reply = self.demoReply(for: promptText, attachmentNames: attachmentNames, hasMedia: !(imageUrls?.isEmpty ?? true))
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s2)",
                    step: s2,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: reply
                ))
                self.bumpContextMeter(at: i, addInput: 2_600, addOutput: 340, speed: 49.5, ttft: 0.64)
            }

            self.conversations[i].status = "CASCADE_RUN_STATUS_IDLE"
            self.conversations[i].duration = Self.t("2秒", "2秒", "2s", "2秒", "2 sn")
            self.conversations[i].lastModified = Date()
        }
        return nil
    }

    func bumpContextMeter(at index: Int, addInput: Int64, addOutput: Int64, speed: Double, ttft: Double) {
        let prev = conversations[index].contextMeter
        let maxT = prev?.maxTokens ?? 512_000
        let newUsed = min(maxT - 1_200, (prev?.usedTokens ?? 48_400) + addInput + addOutput)
        let pct = Double(newUsed) / Double(maxT) * 100.0
        conversations[index].contextMeter = ContextMeterItem(
            usedTokens: newUsed,
            maxTokens: maxT,
            percentage: pct,
            inputTokens: (prev?.inputTokens ?? 8_200) + addInput,
            outputTokens: (prev?.outputTokens ?? 1_100) + addOutput,
            cacheReadTokens: (prev?.cacheReadTokens ?? 40_000) + addInput * 3,
            thinkingTokens: (prev?.thinkingTokens ?? 620) + addOutput / 2,
            timeToFirstTokenSec: ttft,
            streamingDurationSec: max(1.2, Double(addOutput) / speed),
            tokensPerSecond: speed,
            isOverflow: pct >= 95.0,
            errorKind: pct >= 95.0 ? "context_overflow" : "none"
        )
    }

    func respond(
        cascadeId: String,
        stepIndex: Int,
        allow: Bool?,
        optionId: String?,
        writeInResponse: String? = nil,
        skipped: Bool = false,
        answers: [[String: Any]]?
    ) {
        lock.lock()
        guard let idx = conversations.firstIndex(where: { $0.id == cascadeId }) else {
            lock.unlock()
            return
        }
        let interactionType = conversations[idx].pendingInteraction?["type"] as? String ?? ""
        let pendingQuestions = conversations[idx].pendingInteraction?["questions"] as? [[String: Any]]
        let pendingOptions = conversations[idx].pendingInteraction?["options"] as? [[String: Any]]
        conversations[idx].pendingInteraction = nil
        conversations[idx].status = "CASCADE_RUN_STATUS_RUNNING"
        conversations[idx].lastModified = Date()
        let activeModelId = conversations[idx].modelId
        let activeModelName = conversations[idx].modelName
        lock.unlock()

        DispatchQueue.global().asyncAfter(deadline: .now() + 0.75) {
            self.lock.lock()
            defer { self.lock.unlock() }
            guard let i = self.conversations.firstIndex(where: { $0.id == cascadeId }) else { return }
            let trimmedWriteIn = writeInResponse?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            if skipped || allow == false {
                let s = self.conversations[i].messages.count
                let note = trimmedWriteIn.isEmpty
                    ? Self.t("好的，已按你的选择取消/跳过该操作，工作区保持原状。", "好的，已按你的選擇取消/略過該操作，工作區保持原狀。", "Got it — operation skipped/cancelled. Workspace left unchanged.", "了解しました。この操作をキャンセル・スキップし、ワークスペースは変更していません。", "Anlaşıldı — işlem atlandı/iptal edildi. Çalışma alanı değiştirilmedi.")
                    : Self.t("已收到你的说明「\(trimmedWriteIn)」，暂不执行该操作，等待你的进一步指示。", "已收到你的說明「\(trimmedWriteIn)」，暫不執行該操作，等待你的進一步指示。", "Received your note \"\(trimmedWriteIn)\". Holding execution pending your next instruction.", "メモ「\(trimmedWriteIn)」を受け取りました。実行を保留し、次の指示をお待ちしています。", "Notunuz alındı: \"\(trimmedWriteIn)\". Bir sonraki talimatınıza kadar çalıştırma bekletiliyor.")
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s)",
                    step: s,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: note
                ))
            } else if interactionType == "run_command" {
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.toolMsg(
                    id: "\(cascadeId)-t-\(s1)",
                    step: s1,
                    tools: ["run_command"],
                    thinking: Self.t("已获得批准，正在执行生产缓存清理与网关平滑重载，并核验健康检查端点。", "已獲得批准，正在執行正式環境快取清理與閘道平滑重載，並核驗健康檢查端點。", "Approval received. Running TTL cleanup, issuing zero-downtime SIGHUP reload, and verifying health probes.", "承認を確認しました。期限切れキー掃除と無停止 SIGHUP リロードを実行し、ヘルスチェックを検証します。", "Onay alındı. TTL temizliği çalıştırılıyor, kesintisiz SIGHUP yeniden yüklemesi yapılıyor ve sağlık kontrolleri doğrulanıyor."),
                    thinkingDuration: "2.1s",
                    toolDetails: [[
                        "name": "run_command",
                        "summary": "bash scripts/prod_cleanup.sh --prefix 'v1:session:tmp:*' --reload-gateway",
                        "status": "done",
                        "duration": "1.8s",
                        "stepIndex": s1
                    ]]
                ))
                let s2 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s2)",
                    step: s2,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: Self.t(
                        "已获批并执行完毕 ✅\n\n- 清理 `v1:session:tmp:*` 过期键 **14,218** 条，释放 Redis 内存 **412 MB**\n- 网关已完成 `SIGHUP` 热重载，活跃 SSE / WebSocket 连接 **0 中断**\n- `/healthz` 探针返回 `200 OK`（P99 = **38ms**）",
                        "已獲批並執行完畢 ✅\n\n- 清理 `v1:session:tmp:*` 過期鍵 **14,218** 筆，釋放 Redis 記憶體 **412 MB**\n- 閘道已完成 `SIGHUP` 熱重載，活躍 SSE / WebSocket 連線 **0 中斷**\n- `/healthz` 探針回傳 `200 OK`（P99 = **38ms**）",
                        "Approved and executed cleanly ✅\n\n- Purged **14,218** expired `v1:session:tmp:*` keys (**412 MB** Redis memory reclaimed)\n- Completed zero-downtime `SIGHUP` reload (**0** dropped SSE / WebSocket streams)\n- `/healthz` check passed `200 OK` (P99 = **38ms**)",
                        "承認を受けて実行完了しました ✅\n\n- `v1:session:tmp:*` の期限切れキー **14,218 件**を削除（Redis メモリ **412 MB** 解放）\n- `SIGHUP` ホットリロード完了（稼働中 SSE / WebSocket 切断 **0 件**）\n- `/healthz` 正常応答 `200 OK`（P99 = **38ms**）",
                        "Onaylandı ve sorunsuz şekilde çalıştırıldı ✅\n\n- Süresi dolan **14.218** `v1:session:tmp:*` anahtarı temizlendi (**412 MB** Redis belleği serbest bırakıldı)\n- Kesintisiz `SIGHUP` yeniden yüklemesi tamamlandı (**0** kopan SSE / WebSocket akışı)\n- `/healthz` kontrolü `200 OK` döndü (P99 = **38ms**)"
                    )
                ))
            } else if interactionType == "workflow_approval" {
                let s1 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Message(
                    id: "\(cascadeId)-wf-\(s1)",
                    type: "workflow",
                    text: "",
                    toolCount: 1,
                    toolNames: ["run_workflow"],
                    stepIndex: s1,
                    workflow: [
                        "description": Self.t("灰度发布与冒烟验证流水线", "灰度發佈與冒煙驗證管線", "Canary Rollout & Smoke Verification Pipeline", "カナリアリリース＆スモーク検証パイプライン", "Canary Dağıtım ve Duman Testi Hattı"),
                        "scriptPath": "deploy/canary_rollout.py",
                        "phases": [
                            [
                                "name": Self.t("构建镜像与推送", "建置映像與推送", "Build & Push Image", "イメージビルド＆プッシュ", "İmaj Derle ve Gönder"),
                                "status": "done",
                                "logs": ["docker buildx ok", "pushed tag v2.35.0-canary"],
                                "subagents": []
                            ],
                            [
                                "name": Self.t("灰度发布 10% 流量", "灰度發佈 10% 流量", "Canary Rollout (10% Traffic)", "カナリア配信（10% トラフィック）", "Canary Dağıtım (%10 Trafik)"),
                                "status": "done",
                                "logs": ["canary pods 2/2 ready", "error rate 0.00%"],
                                "subagents": []
                            ],
                            [
                                "name": Self.t("冒烟验证", "冒煙驗證", "Smoke Verification", "スモーク検証", "Duman Testi Doğrulaması"),
                                "status": "done",
                                "logs": ["18/18 smoke assertions passed"],
                                "subagents": []
                            ]
                        ],
                        "logs": ["workflow completed after approval"],
                        "output": Self.t("灰度实例健康检查通过，可随时全量切流。", "灰度執行個體健康檢查通過，可隨時全量切流。", "Canary health checks passed; ready for full traffic promotion.", "カナリア環境のヘルスチェック通過。いつでも全量切替可能です。", "Canary sağlık kontrolleri geçti; tam trafik geçişine hazır."),
                        "resultJson": "{\"canary\":\"healthy\",\"smokePassed\":18,\"p99Ms\":42}",
                        "status": "done",
                        "duration": "6.4s"
                    ]
                ))
                let s2 = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s2)",
                    step: s2,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: Self.t("已批准并完成灰度发布工作流！18 项冒烟断言全部通过（P99 = 42ms）。", "已批准並完成灰度發佈工作流！18 項冒煙斷言全部通過（P99 = 42ms）。", "Approved and completed canary rollout workflow! All 18 smoke assertions passed (P99 = 42ms).", "承認を受けカナリアリリースワークフローを完了しました！18 件のスモーク検証がすべて成功（P99 = 42ms）。", "Canary dağıtım iş akışı onaylandı ve tamamlandı! 18 duman testi doğrulamasının tamamı geçti (P99 = 42ms).")
                ))
            } else {
                let summary: String
                if let answers, !answers.isEmpty {
                    var parts: [String] = []
                    for ans in answers {
                        let qIdx = ans["questionIndex"] as? Int ?? parts.count
                        let ids = ans["selectedOptionIds"] as? [String] ?? []
                        let qWriteIn = (ans["writeInResponse"] as? String ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
                        let qSkipped = ans["skipped"] as? Bool ?? false
                        if qSkipped {
                            parts.append(Self.t("- 第 \(qIdx + 1) 题：已跳过", "- 第 \(qIdx + 1) 題：已略過", "- Question \(qIdx + 1): Skipped", "- 質問 \(qIdx + 1)：スキップ", "- Soru \(qIdx + 1): Atlandı"))
                            continue
                        }
                        var chosenTexts: [String] = []
                        if let qList = pendingQuestions, qIdx >= 0, qIdx < qList.count,
                           let opts = qList[qIdx]["options"] as? [[String: Any]] {
                            chosenTexts = ids.map { id in
                                opts.first(where: { ($0["id"] as? String) == id })?["text"] as? String ?? id
                            }
                        } else if let opts = pendingOptions {
                            chosenTexts = ids.map { id in
                                opts.first(where: { ($0["id"] as? String) == id })?["text"] as? String ?? id
                            }
                        } else {
                            chosenTexts = ids
                        }
                        if !qWriteIn.isEmpty { chosenTexts.append(Self.t("补充：\(qWriteIn)", "補充：\(qWriteIn)", "Note: \(qWriteIn)", "補足：\(qWriteIn)", "Not: \(qWriteIn)")) }
                        let sep = (Self.isZH || Self.isJA) ? "、" : ", "
                        parts.append(Self.t(
                            "- 第 \(qIdx + 1) 题：\(chosenTexts.isEmpty ? "已确认" : chosenTexts.joined(separator: sep))",
                            "- 第 \(qIdx + 1) 題：\(chosenTexts.isEmpty ? "已確認" : chosenTexts.joined(separator: sep))",
                            "- Question \(qIdx + 1): \(chosenTexts.isEmpty ? "Confirmed" : chosenTexts.joined(separator: sep))",
                            "- 質問 \(qIdx + 1)：\(chosenTexts.isEmpty ? "確認済み" : chosenTexts.joined(separator: sep))",
                            "- Soru \(qIdx + 1): \(chosenTexts.isEmpty ? "Onaylandı" : chosenTexts.joined(separator: sep))"
                        ))
                    }
                    if cascadeId == "demo-0003-migration" {
                        summary = Self.t(
                            """
                            已按你的确认方案生成最终迁移脚本与回滚预案：

                            \(parts.joined(separator: "\n"))

                            ```sql
                            -- 0019_orders_created_idx.sql（无锁并发创建 + 状态回填）
                            CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_created_status
                            ON orders (created_at DESC, status)
                            WHERE deleted_at IS NULL;

                            -- 回滚脚本：DROP INDEX CONCURRENTLY IF EXISTS idx_orders_created_status;
                            ```

                            ✅ 预估锁表时间 `< 10ms`，对线上订单写入零阻塞，可直接并入本次发布单。
                            """,
                            """
                            已按你的確認方案產生最終遷移腳本與回滾預案：

                            \(parts.joined(separator: "\n"))

                            ```sql
                            -- 0019_orders_created_idx.sql（無鎖並行建立 + 狀態回填）
                            CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_created_status
                            ON orders (created_at DESC, status)
                            WHERE deleted_at IS NULL;

                            -- 回滾腳本：DROP INDEX CONCURRENTLY IF EXISTS idx_orders_created_status;
                            ```

                            ✅ 預估鎖表時間 `< 10ms`，對線上訂單寫入零阻塞，可直接併入本次發佈單。
                            """,
                            """
                            Generated the final lock-free migration script and rollback plan based on your selections:

                            \(parts.joined(separator: "\n"))

                            ```sql
                            -- 0019_orders_created_idx.sql (lock-free concurrent index)
                            CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_created_status
                            ON orders (created_at DESC, status)
                            WHERE deleted_at IS NULL;

                            -- Rollback: DROP INDEX CONCURRENTLY IF EXISTS idx_orders_created_status;
                            ```

                            ✅ Estimated lock hold `< 10ms`, zero write blocking on production orders. Ready to merge into this release.
                            """,
                            """
                            ご選択いただいた方針で最終マイグレーションSQLとロールバック手順を生成しました：

                            \(parts.joined(separator: "\n"))

                            ```sql
                            -- 0019_orders_created_idx.sql（ロックフリー並列インデックス作成）
                            CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_created_status
                            ON orders (created_at DESC, status)
                            WHERE deleted_at IS NULL;

                            -- ロールバック: DROP INDEX CONCURRENTLY IF EXISTS idx_orders_created_status;
                            ```

                            ✅ 推定ロック保持時間は `< 10ms`、本番注文の書き込みブロックなし。そのまま今回リリースに組み込めます。
                            """,
                            """
                            Seçimlerinize göre nihai kilitsiz geçiş betiği ve geri alma planı oluşturuldu:

                            \(parts.joined(separator: "\n"))

                            ```sql
                            -- 0019_orders_created_idx.sql (kilitsiz eşzamanlı indeks)
                            CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_orders_created_status
                            ON orders (created_at DESC, status)
                            WHERE deleted_at IS NULL;

                            -- Geri alma: DROP INDEX CONCURRENTLY IF EXISTS idx_orders_created_status;
                            ```

                            ✅ Tahmini kilit süresi `< 10ms`, üretim sipariş yazımlarında sıfır bloklama. Bu sürüme doğrudan dahil edilebilir.
                            """
                        )
                    } else {
                        summary = Self.t(
                            "已收到你的确认选择：\n\n\(parts.joined(separator: "\n"))\n\n1. 已更新配置并生成变更摘要。\n2. 全部检查通过，随时可继续下一轮对话。",
                            "已收到你的確認選擇：\n\n\(parts.joined(separator: "\n"))\n\n1. 已更新設定並產生變更摘要。\n2. 全部檢查通過，隨時可繼續下一輪對話。",
                            "Confirmed your selections:\n\n\(parts.joined(separator: "\n"))\n\n1. Updated configuration and generated change summary.\n2. All checks passed; ready for your next instruction.",
                            "選択内容を確認しました：\n\n\(parts.joined(separator: "\n"))\n\n1. 設定を更新し変更サマリーを生成しました。\n2. 全チェック通過済み。続けて次の指示をどうぞ。",
                            "Seçimleriniz onaylandı:\n\n\(parts.joined(separator: "\n"))\n\n1. Yapılandırma güncellendi ve değişiklik özeti oluşturuldu.\n2. Tüm kontroller geçti; bir sonraki talimatınız için hazır."
                        )
                    }
                } else if !trimmedWriteIn.isEmpty {
                    summary = Self.t("已收到你的自定义回复「\(trimmedWriteIn)」，并按新要求继续执行完成 ✅。", "已收到你的自訂回覆「\(trimmedWriteIn)」，並按新要求繼續執行完成 ✅。", "Received custom reply \"\(trimmedWriteIn)\" and completed execution ✅.", "カスタム指示「\(trimmedWriteIn)」を反映し、実行を完了しました ✅。", "Özel yanıtınız alındı (\"\(trimmedWriteIn)\") ve çalıştırma tamamlandı ✅.")
                } else if let optionId, !optionId.isEmpty {
                    let chosenText = pendingOptions?.first(where: { ($0["id"] as? String) == optionId })?["text"] as? String ?? optionId
                    summary = Self.t("已按所选方案（\(chosenText)）执行完毕 ✅。", "已按所選方案（\(chosenText)）執行完畢 ✅。", "Executed with selected option (\(chosenText)) ✅.", "選択された案（\(chosenText)）で実行を完了しました ✅。", "Seçilen seçenekle (\(chosenText)) çalıştırma tamamlandı ✅.")
                } else {
                    summary = Self.t("已获得执行权限并顺利完成命令运行 ✅。", "已獲得執行權限並順利完成指令執行 ✅。", "Permission granted and command completed ✅.", "実行許可を確認し、コマンドを正常終了しました ✅。", "Çalıştırma izni verildi ve komut başarıyla tamamlandı ✅.")
                }
                let s = self.conversations[i].messages.count
                self.conversations[i].messages.append(Self.agentMsg(
                    id: "\(cascadeId)-a-\(s)",
                    step: s,
                    model: activeModelId,
                    modelName: activeModelName,
                    text: summary
                ))
            }
            self.conversations[i].status = "CASCADE_RUN_STATUS_IDLE"
            self.conversations[i].duration = Self.t("3秒", "3秒", "3s", "3秒", "3 sn")
            self.conversations[i].lastModified = Date()
            self.bumpContextMeter(at: i, addInput: 1_900, addOutput: 260, speed: 53.1, ttft: 0.58)
        }
    }

    func stop(cascadeId: String, killBackgroundTasks: Bool = false) {
        lock.lock()
        defer { lock.unlock() }
        guard let idx = conversations.firstIndex(where: { $0.id == cascadeId }) else { return }
        conversations[idx].status = "CASCADE_RUN_STATUS_IDLE"
        if killBackgroundTasks {
            conversations[idx].runningTasks = []
            globalDaemonTasks.removeAll { ($0["conversationId"] as? String) == cascadeId }
        }
        conversations[idx].lastModified = Date()
    }

    func stopTask(cascadeId: String, taskId: String) {
        lock.lock()
        defer { lock.unlock() }
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }) {
            conversations[idx].runningTasks.removeAll {
                ($0["id"] as? String) == taskId || ($0["taskId"] as? String) == taskId
            }
            if conversations[idx].runningTasks.isEmpty && conversations[idx].status == "CASCADE_RUN_STATUS_RUNNING" {
                conversations[idx].status = "CASCADE_RUN_STATUS_IDLE"
            }
        }
        globalDaemonTasks.removeAll {
            ($0["taskId"] as? String) == taskId || ($0["id"] as? String) == taskId
        }
    }

    func stopSubagent(conversationId: String) {
        lock.lock()
        defer { lock.unlock() }
        if let childIdx = conversations.firstIndex(where: { $0.id == conversationId }) {
            conversations[childIdx].status = "CASCADE_RUN_STATUS_IDLE"
            conversations[childIdx].runningTasks = []
        }
        for i in conversations.indices {
            conversations[i].subagents = conversations[i].subagents.map { item in
                guard (item["conversationId"] as? String) == conversationId else { return item }
                var copy = item
                copy["status"] = "done"
                return copy
            }
        }
    }

    func deleteQueuedMessage(cascadeId: String, messageId: String) {
        lock.lock()
        defer { lock.unlock() }
        guard let idx = conversations.firstIndex(where: { $0.id == cascadeId }) else { return }
        conversations[idx].queuedMessages.removeAll { ($0["id"] as? String) == messageId }
    }

    func updateAnnotations(cascadeId: String, title: String?, markedAsUnread: Bool?, pinned: Bool?, projectId: String? = nil) {
        lock.lock()
        defer { lock.unlock() }
        guard let idx = conversations.firstIndex(where: { $0.id == cascadeId }) else { return }
        if let title, !title.isEmpty { conversations[idx].title = title }
        if let markedAsUnread { conversations[idx].unread = markedAsUnread }
        if let pinned { conversations[idx].pinned = pinned }
        if let projectId {
            let trimmed = projectId.trimmingCharacters(in: .whitespacesAndNewlines)
            if trimmed == "outside-of-project" || trimmed.isEmpty {
                conversations[idx].projectId = nil
                conversations[idx].workspaceUri = ""
                conversations[idx].workspaceName = "Chat"
            } else {
                conversations[idx].projectId = trimmed
                if let proj = projects.first(where: { $0.id == trimmed }) {
                    conversations[idx].workspaceUri = proj.workspaceUri
                    conversations[idx].workspaceName = proj.alias ?? proj.name
                }
            }
        }
    }

    func deleteConversation(cascadeId: String) {
        lock.lock()
        defer { lock.unlock() }
        conversations.removeAll { $0.id == cascadeId }
    }

    // MARK: - Changes / Revert / Git / Chapters / Search / Export

    func changesPayload(cascadeId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        guard let conv = conversations.first(where: { $0.id == cascadeId }) else {
            return ["cascadeId": cascadeId, "files": [], "additions": 0, "deletions": 0, "hasChanges": false]
        }
        let additions = conv.changes.reduce(0) { $0 + $1.additions }
        let deletions = conv.changes.reduce(0) { $0 + $1.deletions }
        return [
            "cascadeId": conv.id,
            "files": conv.changes.map { $0.toJSON() },
            "additions": additions,
            "deletions": deletions,
            "hasChanges": !conv.changes.isEmpty
        ]
    }

    func revertPreviewPayload(cascadeId: String, stepIndex: Int) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        guard let conv = conversations.first(where: { $0.id == cascadeId }) else {
            return ["cascadeId": cascadeId, "stepIndex": stepIndex, "targetStepIndex": stepIndex, "files": [], "hasCodeChanges": false]
        }
        return [
            "cascadeId": conv.id,
            "stepIndex": stepIndex,
            "targetStepIndex": max(0, stepIndex),
            "files": conv.changes.map { $0.toJSON() },
            "hasCodeChanges": !conv.changes.isEmpty
        ]
    }

    func revertExecute(cascadeId: String, stepIndex: Int, conversationOnly: Bool) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }) {
            let kept = conversations[idx].messages.filter { $0.stepIndex < stepIndex }
            conversations[idx].messages = kept.isEmpty ? Array(conversations[idx].messages.prefix(2)) : kept
            conversations[idx].status = "CASCADE_RUN_STATUS_IDLE"
            conversations[idx].pendingInteraction = nil
            if !conversationOnly {
                conversations[idx].changes = []
            }
            conversations[idx].lastModified = Date()
        }
        return ["ok": true, "cascadeId": cascadeId, "stepIndex": stepIndex]
    }

    func gitStatusPayload(cascadeId: String) -> [String: Any]? {
        lock.lock()
        defer { lock.unlock() }
        return conversations.first(where: { $0.id == cascadeId })?.gitStatus?.toJSON()
    }

    func gitCommit(cascadeId: String, message: String, paths: [String], push: Bool) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let sha = String(UUID().uuidString.replacingOccurrences(of: "-", with: "").prefix(7)).lowercased()
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }), var git = conversations[idx].gitStatus {
            if paths.isEmpty {
                git.files.removeAll()
            } else {
                let targetSet = Set(paths)
                git.files.removeAll { targetSet.contains(($0["path"] as? String) ?? "") }
            }
            git.ahead = push ? 0 : (git.ahead + 1)
            conversations[idx].gitStatus = git
            conversations[idx].lastModified = Date()
        }
        return [
            "committed": true,
            "pushed": push,
            "commitId": sha,
            "output": "[demo-branch \(sha)] \(message)\n \(max(1, paths.count)) file(s) changed"
        ]
    }

    func gitPush(cascadeId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }), var git = conversations[idx].gitStatus {
            git.ahead = 0
            conversations[idx].gitStatus = git
        }
        return ["pushed": true, "output": "To origin (demo): everything up-to-date"]
    }

    func chaptersPayload(cascadeId: String, ranges: [[String: Any]]) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        guard let conv = conversations.first(where: { $0.id == cascadeId }) else {
            return ["chapters": []]
        }
        if !conv.chapters.isEmpty && ranges.isEmpty {
            return ["chapters": conv.chapters]
        }
        var out: [[String: Any]] = []
        for (i, r) in ranges.enumerated() {
            let s = (r["startStepIndex"] as? Int) ?? 0
            let e = (r["endStepIndexExclusive"] as? Int) ?? s + 1
            if let preset = conv.chapters.first(where: { ($0["startStepIndex"] as? Int) == s }) {
                out.append(preset)
            } else {
                let firstUser = conv.messages.first(where: { $0.stepIndex >= s && $0.stepIndex < e && $0.type == "user" })?.text ?? Self.t("阶段 \(i + 1)", "階段 \(i + 1)", "Phase \(i + 1)", "フェーズ \(i + 1)", "Aşama \(i + 1)")
                let shortTitle = String(firstUser.replacingOccurrences(of: "\n", with: " ").prefix(22))
                out.append([
                    "startStepIndex": s,
                    "endStepIndexExclusive": e,
                    "title": shortTitle.isEmpty ? Self.t("第 \(i + 1) 轮对话", "第 \(i + 1) 輪對話", "Turn \(i + 1)", "ターン \(i + 1)", "Tur \(i + 1)") : shortTitle,
                    "generatedAt": Self.iso(Date())
                ])
            }
        }
        return ["chapters": out]
    }

    func searchConversationsPayload(query: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let q = query.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !q.isEmpty else { return ["results": []] }
        var results: [[String: Any]] = []

        for conv in conversations where !conv.isSubagent {
            if let range = conv.title.range(of: q, options: .caseInsensitive) {
                let sOff = conv.title.unicodeScalars.distance(from: conv.title.unicodeScalars.startIndex, to: range.lowerBound)
                let eOff = conv.title.unicodeScalars.distance(from: conv.title.unicodeScalars.startIndex, to: range.upperBound)
                results.append([
                    "cascadeId": conv.id,
                    "title": conv.title,
                    "workspaceName": conv.workspaceName,
                    "lastModifiedTime": Self.iso(conv.lastModified),
                    "snippet": conv.title,
                    "snippetMatchRanges": [["startOffset": sOff, "endOffsetExclusive": eOff]],
                    "matchSource": "title",
                    "matchedStepIndex": 0
                ])
                continue
            }
            for msg in conv.messages where !msg.text.isEmpty {
                if let range = msg.text.range(of: q, options: .caseInsensitive) {
                    let prefixStart = msg.text.index(range.lowerBound, offsetBy: -24, limitedBy: msg.text.startIndex) ?? msg.text.startIndex
                    let suffixEnd = msg.text.index(range.upperBound, offsetBy: 60, limitedBy: msg.text.endIndex) ?? msg.text.endIndex
                    let snippet = String(msg.text[prefixStart..<suffixEnd]).replacingOccurrences(of: "\n", with: " ")
                    var matchRanges: [[String: Any]] = []
                    if let sRange = snippet.range(of: q, options: .caseInsensitive) {
                        let sOff = snippet.unicodeScalars.distance(from: snippet.unicodeScalars.startIndex, to: sRange.lowerBound)
                        let eOff = snippet.unicodeScalars.distance(from: snippet.unicodeScalars.startIndex, to: sRange.upperBound)
                        matchRanges.append(["startOffset": sOff, "endOffsetExclusive": eOff])
                    }
                    results.append([
                        "cascadeId": conv.id,
                        "title": conv.title,
                        "workspaceName": conv.workspaceName,
                        "lastModifiedTime": Self.iso(conv.lastModified),
                        "snippet": snippet,
                        "snippetMatchRanges": matchRanges,
                        "matchSource": msg.type == "user" ? "user" : "agent",
                        "matchedStepIndex": msg.stepIndex
                    ])
                    break
                }
            }
        }
        return ["results": results]
    }

    func exportMarkdownPayload(cascadeId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        guard let conv = conversations.first(where: { $0.id == cascadeId }) else {
            return ["markdown": Self.t("# 会话导出\n\n（未找到会话内容）", "# 對話匯出\n\n（未找到對話內容）", "# Conversation Export\n\n(No content found)", "# 会話エクスポート\n\n（会話内容が見つかりません）", "# Sohbet Dışa Aktarımı\n\n(Sohbet içeriği bulunamadı)")]
        }
        var lines: [String] = [
            "# \(conv.title)",
            "",
            "- **\(Self.t("工作区", "工作區", "Workspace", "ワークスペース", "Çalışma Alanı"))**: \(conv.workspaceName)",
            "- **\(Self.t("模型", "模型", "Model", "モデル", "Model"))**: \(conv.modelName)",
            "- **\(Self.t("发起时间", "發起時間", "Started At", "開始時刻", "Başlangıç Zamanı"))**: \(conv.startedAt)",
            ""
        ]
        for msg in conv.messages {
            switch msg.type {
            case "user":
                lines.append("## User (Step \(msg.stepIndex))")
                lines.append("")
                lines.append(msg.text)
                lines.append("")
            case "agent":
                let tag = msg.modelName.map { " (\($0))" } ?? ""
                lines.append("## Assistant\(tag)")
                lines.append("")
                lines.append(msg.text)
                lines.append("")
            case "workflow":
                lines.append("> **[Workflow]** \((msg.workflow?["description"] as? String) ?? Self.t("动态工作流", "動態工作流", "Dynamic Workflow", "動的ワークフロー", "Dinamik İş Akışı"))")
                lines.append("")
            case "tools":
                let names = (msg.toolNames ?? []).joined(separator: ", ")
                lines.append("> **[Tools x\(msg.toolCount ?? 1)]** \(names)")
                lines.append("")
            case "error":
                lines.append("> **[Error]** \(msg.text)")
                lines.append("")
            default:
                break
            }
        }
        return ["markdown": lines.joined(separator: "\n")]
    }

}
