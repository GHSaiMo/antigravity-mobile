import Foundation
import CryptoKit
import UniformTypeIdentifiers

extension DemoGateway {
    // MARK: - Swarm

    func swarmSnapshotPayload(cascadeId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        if let swarm = conversations.first(where: { $0.id == cascadeId })?.swarm {
            return swarm
        }
        return [
            "cascadeId": cascadeId,
            "coordinatorId": cascadeId,
            "title": Self.t("蜂群协同", "蜂群協同", "Agent Swarm", "エージェントスウォーム", "Swarm Ekibi"),
            "brief": ["active": false, "coordinatorId": cascadeId, "title": Self.t("蜂群协同", "蜂群協同", "Agent Swarm", "エージェントスウォーム", "Swarm Ekibi"), "phase": "", "headline": "", "workingCount": 0, "totalMembers": 0, "latestSeq": 0, "attentionCount": 0],
            "members": [],
            "messages": []
        ]
    }

    func sendSwarmFeedback(cascadeId: String, feedback: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let trimmed = feedback.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return ["ok": true] }
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }), var swarm = conversations[idx].swarm {
            nextSwarmSeq += 1
            let seq = nextSwarmSeq
            var messages = (swarm["messages"] as? [[String: Any]]) ?? []
            messages.append([
                "seq": seq,
                "agent": "user",
                "text": trimmed,
                "time": Self.iso(Date()),
                "channel": "feedback",
                "mentions": ["coordinator"]
            ])
            nextSwarmSeq += 1
            messages.append([
                "seq": nextSwarmSeq,
                "agent": "coordinator",
                "text": Self.t("@reviewer @tester 已同步用户反馈「\(String(trimmed.prefix(36)))」，优先核查并汇总结果。", "@reviewer @tester 已同步使用者回饋「\(String(trimmed.prefix(36)))」，優先查核並彙整結果。", "@reviewer @tester Synced user feedback \"\(String(trimmed.prefix(36)))\" — please verify and report back.", "@reviewer @tester ユーザーフィードバック「\(String(trimmed.prefix(36)))」を共有しました。優先的に確認して報告してください。", "@reviewer @tester Kullanıcı geri bildirimi paylaşıldı: \"\(String(trimmed.prefix(36)))\" — lütfen öncelikli olarak inceleyip raporlayın."),
                "time": Self.iso(Date()),
                "channel": "board",
                "mentions": ["reviewer", "tester"]
            ])
            swarm["messages"] = messages
            if var brief = swarm["brief"] as? [String: Any] {
                brief["latestSeq"] = nextSwarmSeq
                swarm["brief"] = brief
            }
            conversations[idx].swarm = swarm
        }
        return ["ok": true]
    }

    func nudgeSwarmMember(cascadeId: String, workerName: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        if let idx = conversations.firstIndex(where: { $0.id == cascadeId }), var swarm = conversations[idx].swarm {
            nextSwarmSeq += 1
            var messages = (swarm["messages"] as? [[String: Any]]) ?? []
            messages.append([
                "seq": nextSwarmSeq,
                "agent": "coordinator",
                "text": Self.t("@\(workerName) 收到前端轻推（nudge），请回报当前阶段进展与阻塞项。", "@\(workerName) 收到前端輕推（nudge），請回報目前階段進展與阻塞項。", "@\(workerName) Nudge received from mobile — please report current progress and blockers.", "@\(workerName) モバイルからリマインド（nudge）を受信しました。現在の進捗とブロッカーを報告してください。", "@\(workerName) Mobilden dürtme (nudge) alındı — lütfen mevcut ilerlemeyi ve engelleyici noktaları bildirin."),
                "time": Self.iso(Date()),
                "channel": "nudge",
                "mentions": [workerName]
            ])
            var members = (swarm["members"] as? [[String: Any]]) ?? []
            for mIdx in members.indices where (members[mIdx]["name"] as? String) == workerName {
                members[mIdx]["lastNudgedSeq"] = nextSwarmSeq
                members[mIdx]["lastActivity"] = Self.t("刚刚轻推唤醒", "剛剛輕推喚醒", "Nudged just now", "たった今リマインド送信", "Az önce dürtüldü")
                if (members[mIdx]["status"] as? String) == "waiting" {
                    members[mIdx]["status"] = "working"
                }
            }
            swarm["messages"] = messages
            swarm["members"] = members
            if var brief = swarm["brief"] as? [String: Any] {
                brief["latestSeq"] = nextSwarmSeq
                brief["workingCount"] = members.filter { ($0["status"] as? String) == "working" }.count
                swarm["brief"] = brief
            }
            conversations[idx].swarm = swarm
        }
        return ["ok": true]
    }

    // MARK: - MCP, Skills, Plugins, Automations, Background Tasks, Workflow Templates

    func mcpStatesPayload() -> Data {
        lock.lock()
        let resp = GetMcpServerStatesResponse(states: mcpServers)
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"states\":[]}".utf8)
    }

    func skillsPayload() -> Data {
        lock.lock()
        let resp = GetAllSkillsResponse(skills: skills)
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"skills\":[]}".utf8)
    }

    func pluginsPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        return ["plugins": plugins, "providers": pluginProviders]
    }

    func installPlugin(pluginId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        for i in plugins.indices where (plugins[i]["id"] as? String) == pluginId {
            plugins[i]["installed"] = true
            plugins[i]["enabled"] = true
            plugins[i]["authStatus"] = "authenticated"
        }
        return [
            "status": "ok",
            "success": true,
            "pluginId": pluginId,
            "installed": true,
            "resumed": true,
            "message": Self.t("演示模式已模拟安装插件 \(pluginId)", "展示模式已模擬安裝外掛 \(pluginId)", "Simulated plugin install for \(pluginId) in Demo Mode", "デモモードでプラグイン \(pluginId) のインストールをシミュレートしました", "Demo Modu'nda \(pluginId) eklentisinin kurulumu simüle edildi")
        ]
    }

    func automationsPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        return ["automations": automations, "events": automationEvents]
    }

    func manageAutomation(sidecarId: String, action: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let nowIso = Self.iso(Date())
        for i in automations.indices where (automations[i]["id"] as? String) == sidecarId {
            switch action {
            case "stop":
                automations[i]["status"] = "STOPPED"
                automations[i]["enabled"] = false
            case "start":
                automations[i]["status"] = "RUNNING"
                automations[i]["enabled"] = true
                automations[i]["nextRunAt"] = Self.iso(Date().addingTimeInterval(3600))
            case "run_now":
                automations[i]["lastRunAt"] = nowIso
                let linkedConvId = conversations.first(where: { !$0.isSubagent })?.id ?? "demo-0001-upload"
                automationEvents.insert([
                    "id": "evt-\(UUID().uuidString.prefix(6))",
                    "scheduleId": automations[i]["name"] as? String ?? sidecarId,
                    "conversationId": linkedConvId,
                    "timestamp": nowIso,
                    "status": "SUCCESS",
                    "message": Self.t("手动触发执行完成：检查通过 4 项，生成简报摘要。", "手動觸發執行完成：檢查通過 4 項，產生簡報摘要。", "Manual trigger completed: 4 checks passed and summary generated.", "手動トリガー実行完了：4 項目のチェックを通過しサマリーを生成しました。", "Manuel tetikleme tamamlandı: 4 kontrol geçti ve özet oluşturuldu.")
                ], at: 0)
            default:
                break
            }
        }
        return ["ok": true]
    }

    func updateAutomation(
        sidecarId: String,
        name: String?,
        description: String?,
        cron: String?,
        model: String?,
        prompt: String?,
        projectId: String?,
        reuseConversation: Bool? = nil
    ) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        for i in automations.indices where (automations[i]["id"] as? String) == sidecarId {
            if let name, !name.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                automations[i]["name"] = name.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            if let description {
                automations[i]["description"] = description
            }
            if let cron, !cron.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                automations[i]["cronExpression"] = cron.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            if let model {
                automations[i]["model"] = model
            }
            if let prompt, !prompt.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                automations[i]["prompt"] = prompt.trimmingCharacters(in: .whitespacesAndNewlines)
            }
            if let projectId {
                automations[i]["projectId"] = projectId
            }
            if let reuseConversation {
                automations[i]["reuseConversation"] = reuseConversation
            }
        }
        return ["ok": true, "sidecarId": sidecarId]
    }

    func createAutomation(name: String, cron: String, prompt: String, model: String?, projectId: String?, reuseConversation: Bool? = nil) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let sid = "schedule-\(UUID().uuidString.prefix(6).lowercased())"
        var entry: [String: Any] = [
            "id": sid,
            "name": name.isEmpty ? sid : name,
            "status": "RUNNING",
            "enabled": true,
            "cronExpression": cron,
            "prompt": prompt,
            "nextRunAt": Self.iso(Date().addingTimeInterval(3600))
        ]
        if let model, !model.isEmpty { entry["model"] = model }
        if let projectId, !projectId.isEmpty { entry["projectId"] = projectId }
        if let reuseConversation, reuseConversation { entry["reuseConversation"] = true }
        automations.insert(entry, at: 0)
        return ["ok": true, "sidecarId": sid]
    }

    func deleteAutomation(sidecarId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        automations.removeAll { ($0["id"] as? String) == sidecarId }
        return ["ok": true, "sidecarId": sidecarId]
    }

    func workflowTemplatesPayload() -> Data {
        lock.lock()
        let resp = WorkflowTemplatesResponse(templates: workflowTemplates, updatedAt: Self.iso(Date()))
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"templates\":[]}".utf8)
    }

    func saveWorkflowTemplates(data: Data) -> Data {
        struct Payload: Decodable { let templates: [WorkflowTemplateRecord] }
        if let decoded = try? JSONDecoder().decode(Payload.self, from: data) {
            lock.lock()
            workflowTemplates = WorkflowTemplateRecord.partitioned(decoded.templates)
            let resp = WorkflowTemplatesResponse(templates: workflowTemplates, updatedAt: Self.iso(Date()))
            lock.unlock()
            return (try? JSONEncoder().encode(resp)) ?? Data("{\"templates\":[]}".utf8)
        }
        return workflowTemplatesPayload()
    }

    func resetWorkflowTemplates() -> Data {
        lock.lock()
        workflowTemplates = Self.defaultDemoWorkflowTemplates()
        let resp = WorkflowTemplatesResponse(templates: workflowTemplates, updatedAt: Self.iso(Date()))
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"templates\":[]}".utf8)
    }

    static var demoLaunchpadCustomized = false
    static var demoLaunchpadItems: [LaunchpadShortcutItem] = []

    func launchpadShortcutsPayload() -> Data {
        lock.lock()
        let resp = LaunchpadShortcutsResponse(
            customized: Self.demoLaunchpadCustomized,
            items: Self.demoLaunchpadItems,
            updatedAt: Self.iso(Date())
        )
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false,\"items\":[]}".utf8)
    }

    func saveLaunchpadShortcuts(data: Data) -> Data {
        struct Payload: Decodable {
            let customized: Bool?
            let items: [LaunchpadShortcutItem]
        }
        if let decoded = try? JSONDecoder().decode(Payload.self, from: data) {
            lock.lock()
            let trimmed = Array(decoded.items.prefix(4))
            Self.demoLaunchpadItems = trimmed
            Self.demoLaunchpadCustomized = (decoded.customized ?? !trimmed.isEmpty) && !trimmed.isEmpty
            let resp = LaunchpadShortcutsResponse(
                customized: Self.demoLaunchpadCustomized,
                items: Self.demoLaunchpadItems,
                updatedAt: Self.iso(Date())
            )
            lock.unlock()
            return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false,\"items\":[]}".utf8)
        }
        return launchpadShortcutsPayload()
    }

    func resetLaunchpadShortcuts() -> Data {
        lock.lock()
        Self.demoLaunchpadCustomized = false
        Self.demoLaunchpadItems = []
        let resp = LaunchpadShortcutsResponse(customized: false, items: [], updatedAt: Self.iso(Date()))
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false,\"items\":[]}".utf8)
    }

    struct DemoModelPrefEntry {
        var favoriteModel1: String
        var favoriteModel2: String
        var updatedAt: String
    }

    // MARK: - Demo 5h Quota Auto-Warmup State

    static var demoWarmupEnabled: Bool = false
    static var demoWarmupMode: String = "smart"
    static var demoWarmupStart: String = "07:30"
    static var demoWarmupEnd: String = "20:00"
    static var demoWarmupSlots: [String] = ["07:30", "12:35", "17:40"]
    static var demoWarmupMaxPerDay: Int = 2
    static var demoWarmupTriggersToday: Int = 0
    static var demoWarmupLastTriggerAt: Int64 = 0
    static var demoWarmupLastDurationMs: Int64 = 0

    func quotaWarmupPayload(triggerResult: [String: Any]? = nil) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let state: String
        if !Self.demoWarmupEnabled {
            state = "disabled"
        } else if Self.demoWarmupTriggersToday >= Self.demoWarmupMaxPerDay {
            state = "daily_cap_reached"
        } else if Self.demoWarmupLastTriggerAt > 0 {
            state = "triggered"
        } else {
            state = "watching"
        }
        var status: [String: Any] = [
            "state": state,
            "triggers_today": Self.demoWarmupTriggersToday,
            "last_cleanup_ok": Self.demoWarmupLastTriggerAt > 0
        ]
        if Self.demoWarmupLastTriggerAt > 0 {
            status["last_trigger_at"] = Self.demoWarmupLastTriggerAt
            status["last_trigger_duration_ms"] = Self.demoWarmupLastDurationMs
            status["last_trigger_model"] = "gemini-4-hydrogen-low"
        } else if Self.demoWarmupMode == "scheduled", let first = Self.demoWarmupSlots.first {
            status["next_check_hint"] = first
        }
        var out: [String: Any] = [
            "config": [
                "enabled": Self.demoWarmupEnabled,
                "mode": Self.demoWarmupMode,
                "active_start": Self.demoWarmupStart,
                "active_end": Self.demoWarmupEnd,
                "scheduled_times": Self.demoWarmupSlots,
                "max_triggers_per_day": Self.demoWarmupMaxPerDay,
                "min_weekly_remaining_pct": 5.0,
                "model_id": "gemini-4-hydrogen-low"
            ],
            "status": status
        ]
        if let triggerResult {
            out["trigger_result"] = triggerResult
        }
        return out
    }

    func updateQuotaWarmup(patch: [String: Any]) -> [String: Any] {
        lock.lock()
        if let v = patch["enabled"] as? Bool { Self.demoWarmupEnabled = v }
        if let v = patch["mode"] as? String, v == "smart" || v == "scheduled" { Self.demoWarmupMode = v }
        if let v = patch["active_start"] as? String, !v.isEmpty { Self.demoWarmupStart = v }
        if let v = patch["active_end"] as? String, !v.isEmpty { Self.demoWarmupEnd = v }
        if let arr = patch["scheduled_times"] as? [String], !arr.isEmpty {
            Self.demoWarmupSlots = Array(Set(arr)).sorted().prefix(4).map { $0 }
        }
        if let v = patch["max_triggers_per_day"] as? Int, (1...4).contains(v) { Self.demoWarmupMaxPerDay = v }
        lock.unlock()
        return quotaWarmupPayload()
    }

    func triggerQuotaWarmup() -> [String: Any] {
        lock.lock()
        Self.demoWarmupTriggersToday += 1
        Self.demoWarmupLastTriggerAt = Int64(Date().timeIntervalSince1970 * 1000)
        Self.demoWarmupLastDurationMs = 3180
        lock.unlock()
        return quotaWarmupPayload(triggerResult: [
            "ok": true,
            "model_id": "gemini-4-hydrogen-low",
            "model_enum": "MODEL_PLACEHOLDER_M527",
            "duration_ms": 3180,
            "cleanup_ok": true
        ])
    }

    static var demoModelPrefsByAccount: [String: DemoModelPrefEntry] = [:]
    static var demoModelPrefsDefault: DemoModelPrefEntry? = nil

    func currentDemoAccountEmailLocked() -> String {
        if let acc = accounts.first(where: { $0.id == activeAccountId }) ?? accounts.first {
            return acc.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        }
        return ""
    }

    func resolveDemoModelPreferencesLocked(accountEmail: String) -> ModelPreferencesResponse {
        let key = accountEmail.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !key.isEmpty, let entry = Self.demoModelPrefsByAccount[key] {
            return ModelPreferencesResponse(
                account: key,
                favoriteModel1: entry.favoriteModel1,
                favoriteModel2: entry.favoriteModel2,
                updatedAt: entry.updatedAt,
                customized: true,
                source: "account"
            )
        }
        if let def = Self.demoModelPrefsDefault {
            return ModelPreferencesResponse(
                account: key.isEmpty ? nil : key,
                favoriteModel1: def.favoriteModel1,
                favoriteModel2: def.favoriteModel2,
                updatedAt: def.updatedAt,
                customized: true,
                source: "default"
            )
        }
        return ModelPreferencesResponse(account: key.isEmpty ? nil : key, customized: false)
    }

    func modelPreferencesPayload() -> Data {
        lock.lock()
        let email = currentDemoAccountEmailLocked()
        let resp = resolveDemoModelPreferencesLocked(accountEmail: email)
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false}".utf8)
    }

    func saveModelPreferences(data: Data) -> Data {
        struct Payload: Decodable {
            let favoriteModel1: String?
            let favoriteModel2: String?
            let ifUnset: Bool?
        }
        lock.lock()
        let email = currentDemoAccountEmailLocked()
        if let decoded = try? JSONDecoder().decode(Payload.self, from: data) {
            if decoded.ifUnset == true {
                let existing = resolveDemoModelPreferencesLocked(accountEmail: email)
                if existing.customized {
                    lock.unlock()
                    return (try? JSONEncoder().encode(existing)) ?? Data("{\"customized\":false}".utf8)
                }
            }
            let prev = (!email.isEmpty ? Self.demoModelPrefsByAccount[email] : nil) ?? Self.demoModelPrefsDefault
            let f1 = decoded.favoriteModel1?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let f2 = decoded.favoriteModel2?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            let entry = DemoModelPrefEntry(
                favoriteModel1: f1.isEmpty ? (prev?.favoriteModel1 ?? "") : f1,
                favoriteModel2: f2.isEmpty ? (prev?.favoriteModel2 ?? "") : f2,
                updatedAt: Self.iso(Date())
            )
            if !email.isEmpty {
                Self.demoModelPrefsByAccount[email] = entry
            }
            Self.demoModelPrefsDefault = entry
        }
        let resp = resolveDemoModelPreferencesLocked(accountEmail: email)
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false}".utf8)
    }

    func resetModelPreferences() -> Data {
        lock.lock()
        let email = currentDemoAccountEmailLocked()
        if !email.isEmpty {
            Self.demoModelPrefsByAccount.removeValue(forKey: email)
        }
        if Self.demoModelPrefsByAccount.isEmpty {
            Self.demoModelPrefsDefault = nil
        }
        let resp = resolveDemoModelPreferencesLocked(accountEmail: email)
        lock.unlock()
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"customized\":false}".utf8)
    }

    static func defaultDemoWorkflowTemplates() -> [WorkflowTemplateRecord] {
        var list = WorkflowTemplateDefaults.all
        if let first = list.first {
            list[0] = WorkflowTemplateRecord(
                id: first.id,
                title: first.title,
                subtitle: first.subtitle,
                icon: first.icon,
                color: first.color,
                templatePrompt: first.templatePrompt,
                inQuickMenu: true
            )
        }
        list.insert(
            WorkflowTemplateRecord(
                id: "fullstack_diagnose",
                title: Self.t("全栈故障排查与修复", "全端故障排查與修復", "Full-Stack Incident Triage & Fix", "フルスタック障害切り分け＆修正", "Uçtan Uca Hata Analizi ve Düzeltme"),
                subtitle: Self.t("并发分析网关日志、前端请求链路与单测回归，给出最小修复补丁", "並行分析閘道日誌、前端請求鏈路與單元測試回歸，給出最小修復修補程式", "Concurrently inspect gateway logs, client request traces, and regressions to propose a minimal patch", "ゲートウェイログ・クライアント通信・単体テストを並列調査し最小修正パッチを提案", "Gateway günlüklerini, istemci istek izlerini ve regresyonları paralel inceleyip en küçük düzeltme yamasını önerir"),
                icon: "bolt",
                color: "orange",
                templatePrompt: Self.t(
                    "/workflow 请使用 run_workflow 编排并发排查：Worker-1 分析服务端日志与超时链路，Worker-2 验证接口契约与单测，汇总修复方案。",
                    "/workflow 請使用 run_workflow 編排並行排查：Worker-1 分析伺服器端日誌與逾時鏈路，Worker-2 驗證介面契約與單元測試，彙整修復方案。",
                    "/workflow Orchestrate parallel diagnostics with run_workflow: Worker-1 inspects server logs & timeout paths, Worker-2 verifies API contracts & unit tests, then synthesize a minimal fix.",
                    "/workflow run_workflow で並列調査を実行：Worker-1 がサーバーログとタイムアウト経路を解析し、Worker-2 が API 契約と単体テストを検証して最小修正案をまとめて。",
                    "/workflow run_workflow ile paralel tanılama başlat: Worker-1 sunucu günlükleri ve zaman aşımı yollarını incelesin, Worker-2 API sözleşmelerini ve birim testlerini doğrulasın, ardından minimal düzeltme yamasını özetle."
                ),
                inQuickMenu: true
            ),
            at: 1
        )
        return WorkflowTemplateRecord.partitioned(list)
    }

    func globalBackgroundTasksPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        return ["tasks": globalDaemonTasks]
    }

    func backgroundTaskLogPayload(conversationId: String, taskId: String) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let content = taskLogs[taskId]
            ?? taskLogs["\(conversationId):\(taskId)"]
            ?? "[\(Self.iso(Date()))] task \(taskId) running normally...\nListening on loopback demo worker\n0 warnings, 0 errors."
        return [
            "taskId": taskId,
            "logUri": "demo://logs/\(taskId).log",
            "content": content,
            "truncated": false,
            "sizeBytes": Int64(content.utf8.count)
        ]
    }

    // MARK: - Permissions (Global & Per-Conversation)

    static func normalizePermissionMode(_ raw: String?) -> String? {
        let lower = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch lower {
        case "strict", "default", "sandbox", "request_review", "agent_permission_preset_request_review", "agent_permission_preset_default":
            return "strict"
        case "auto", "smart_auto", "agent_permission_preset_auto":
            return "auto"
        case "turbo", "agent_permission_preset_turbo":
            return "turbo"
        default:
            return nil
        }
    }

    static func legacyPermissionPreset(forMode mode: String) -> String {
        switch mode {
        case "strict": return "strict"
        case "default": return "sandbox"
        case "auto": return "smart_auto"
        case "turbo": return "auto"
        default: return "strict"
        }
    }

    static func localizedPermissionLabel(forMode mode: String) -> String {
        switch mode {
        case "strict", "default":
            return Self.t("请求审批 (沙箱)", "請求審核 (沙盒)", "Request Review (Sandbox)", "承認を求める（サンドボックス）", "Onay İste (Sanal Alan)", vi: "Yêu cầu duyệt (Sandbox)", ko: "검토 요청 (샌드박스)", ptBR: "Solicitar revisão (Sandbox)", ru: "Запрашивать проверку (песочница)", es: "Solicitar revisión (Sandbox)", de: "Prüfung anfordern (Sandbox)", fr: "Demander validation (Bac à sable)", id: "Minta Tinjauan (Sandbox)", th: "ขออนุมัติ (แซนด์บ็อกซ์)", it: "Richiedi revisione (Sandbox)", pl: "Wymagaj akceptacji (sandbox)", ar: "طلب مراجعة (معزول)", uk: "Запит перевірки (пісочниця)", he: "בקשת אישור (ארגז חול)", ms: "Minta Semakan (Kotak Pasir)")
        case "auto":
            return Self.t("智能自动 (沙箱)", "智慧自動 (沙盒)", "Smart Auto (Sandbox)", "スマート自動（サンドボックス）", "Akıllı Otomatik (Sanal Alan)", vi: "Tự động thông minh (Sandbox)", ko: "스마트 자동 (샌드박스)", ptBR: "Auto inteligente (Sandbox)", ru: "Умный авто (песочница)", es: "Auto inteligente (Sandbox)", de: "Smart Auto (Sandbox)", fr: "Auto intelligent (Bac à sable)", id: "Otomatis Cerdas (Sandbox)", th: "อัตโนมัติอัจฉริยะ (แซนด์บ็อกซ์)", it: "Auto intelligente (Sandbox)", pl: "Inteligentny auto (sandbox)", ar: "تلقائي ذكي (معزول)", uk: "Розумне авто (пісочниця)", he: "אוטומטי חכם (ארגז חול)", ms: "Auto Pintar (Kotak Pasir)")
        case "turbo":
            return Self.t("Turbo 全自动 (无沙箱)", "Turbo 全自動 (無沙盒)", "Turbo (No Sandbox)", "Turbo（サンドボックスなし）", "Turbo (Sanal Alan Yok)", vi: "Turbo (Không sandbox)", ko: "Turbo (샌드박스 없음)", ptBR: "Turbo (Sem Sandbox)", ru: "Turbo (без песочницы)", es: "Turbo (Sin sandbox)", de: "Turbo (ohne Sandbox)", fr: "Turbo (Sans bac à sable)", id: "Turbo (Tanpa Sandbox)", th: "Turbo (ไม่ใช้แซนด์บ็อกซ์)", it: "Turbo (Senza sandbox)", pl: "Turbo (bez sandboxa)", ar: "Turbo (بدون عزل)", uk: "Turbo (без пісочниці)", he: "Turbo (ללא ארגז חול)", ms: "Turbo (Tanpa Kotak Pasir)")
        default:
            return Self.t("请求审批 (沙箱)", "請求審核 (沙盒)", "Request Review (Sandbox)", "承認を求める（サンドボックス）", "Onay İste (Sanal Alan)", vi: "Yêu cầu duyệt (Sandbox)", ko: "검토 요청 (샌드박스)", ptBR: "Solicitar revisão (Sandbox)", ru: "Запрашивать проверку (песочница)", es: "Solicitar revisión (Sandbox)", de: "Prüfung anfordern (Sandbox)", fr: "Demander validation (Bac à sable)", id: "Minta Tinjauan (Sandbox)", th: "ขออนุมัติ (แซนด์บ็อกซ์)", it: "Richiedi revisione (Sandbox)", pl: "Wymagaj akceptacji (sandbox)", ar: "طلب مراجعة (معزول)", uk: "Запит перевірки (пісочниця)", he: "בקשת אישור (ארגז חול)", ms: "Minta Semakan (Kotak Pasir)")
        }
    }

    func buildPermissionPayloadLocked(cascadeId: String?) -> [String: Any] {
        let globalM = Self.normalizePermissionMode(globalPermissionMode) ?? "strict"
        let globalL = Self.localizedPermissionLabel(forMode: globalM)
        let cleanCid = cascadeId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let overrideMode = cleanCid.isEmpty ? nil : cascadePermissionOverrides[cleanCid]
        let effectiveMode = overrideMode ?? globalM
        let isOverride = overrideMode != nil

        var payload: [String: Any] = [
            "ok": true,
            "preset": Self.legacyPermissionPreset(forMode: effectiveMode),
            "mode": effectiveMode,
            "label": Self.localizedPermissionLabel(forMode: effectiveMode),
            "isUnlocked": effectiveMode != "strict",
            "globalMode": globalM,
            "globalLabel": globalL,
            "consolidatedPresets": true
        ]
        if !cleanCid.isEmpty {
            payload["cascadeId"] = cleanCid
            payload["isCascadeOverride"] = isOverride
            if let overrideMode {
                payload["cascadeMode"] = overrideMode
            }
        }
        return payload
    }

    func permissionsPayload(cascadeId: String?) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        return buildPermissionPayloadLocked(cascadeId: cascadeId)
    }

    func updateGlobalPermission(mode: String?, preset: String?) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        if let resolved = Self.normalizePermissionMode(mode) ?? Self.normalizePermissionMode(preset) {
            globalPermissionMode = resolved
        }
        return buildPermissionPayloadLocked(cascadeId: nil)
    }

    func updateCascadePermission(cascadeId: String, mode: String?, preset: String?) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let cid = cascadeId.trimmingCharacters(in: .whitespacesAndNewlines)
        let raw = (mode ?? preset ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        if !cid.isEmpty {
            if raw.isEmpty || raw == "inherit" || raw == "global" || raw == "unspecified" || raw == "agent_permission_preset_unspecified" {
                cascadePermissionOverrides.removeValue(forKey: cid)
            } else if let resolved = Self.normalizePermissionMode(raw) {
                cascadePermissionOverrides[cid] = resolved
            }
        }
        return buildPermissionPayloadLocked(cascadeId: cid.isEmpty ? nil : cid)
    }

    // MARK: - Accounts & Files

    func refreshQuotas() {
        lock.lock()
        defer { lock.unlock() }
        for i in accounts.indices {
            if accounts[i].tier.uppercased() != "FREE" {
                accounts[i].claude5h = min(100.0, accounts[i].claude5h + 1.5)
                accounts[i].gemini5h = min(100.0, accounts[i].gemini5h + 1.5)
            }
        }
    }

    func switchAccount(to target: String) {
        lock.lock()
        defer { lock.unlock() }
        if let acc = accounts.first(where: { $0.id == target || $0.email == target }) {
            activeAccountId = acc.id
        }
    }

    func claimBankedReset(resetId: String) -> (status: Int, payload: [String: Any]) {
        lock.lock()
        guard let accIdx = accounts.firstIndex(where: { $0.id == activeAccountId }) else {
            lock.unlock()
            return (503, ["error": "No active account"])
        }
        guard let brIdx = accounts[accIdx].bankedResets.firstIndex(where: { $0.resetId == resetId && $0.remainingCount > 0 && $0.claimable }) else {
            lock.unlock()
            return (409, ["error": "This banked reset cannot be redeemed right now.", "code": "NOT_CLAIMABLE"])
        }
        let target = accounts[accIdx].bankedResets[brIdx]
        for raw in target.bucketIds {
            let norm = raw.lowercased().replacingOccurrences(of: "_", with: "-")
            switch norm {
            case "gemini-5h": accounts[accIdx].gemini5h = 100.0
            case "gemini-weekly": accounts[accIdx].geminiWeekly = 100.0
            case "3p-5h", "claude-5h": accounts[accIdx].claude5h = 100.0
            case "3p-weekly", "claude-weekly": accounts[accIdx].claudeWeekly = 100.0
            default: break
            }
        }
        if target.remainingCount > 1 {
            accounts[accIdx].bankedResets[brIdx] = DemoBankedReset(
                resetId: target.resetId,
                displayLabel: target.displayLabel,
                expireOffsetDays: target.expireOffsetDays,
                claimable: false,
                ineligibleReason: "USAGE_BELOW_THRESHOLD",
                remainingCount: target.remainingCount - 1,
                bucketIds: target.bucketIds
            )
        } else {
            accounts[accIdx].bankedResets.remove(at: brIdx)
        }
        for i in accounts[accIdx].bankedResets.indices where accounts[accIdx].bankedResets[i].claimable {
            let r = accounts[accIdx].bankedResets[i]
            accounts[accIdx].bankedResets[i] = DemoBankedReset(
                resetId: r.resetId,
                displayLabel: r.displayLabel,
                expireOffsetDays: r.expireOffsetDays,
                claimable: false,
                ineligibleReason: "USAGE_BELOW_THRESHOLD",
                remainingCount: r.remainingCount,
                bucketIds: r.bucketIds
            )
        }
        lock.unlock()
        return (200, quotasPayload())
    }

    func storeUpload(name: String, data: Data) -> (status: Int, json: [String: Any]) {
        lock.lock()
        defer { lock.unlock() }
        let safe = (name as NSString).lastPathComponent
        let cleanName = safe.isEmpty ? "upload-\(UUID().uuidString.prefix(6)).bin" : safe
        let id = Self.fileID(for: data)
        let path = "\(Self.inboxPath)/\(id)-\(cleanName)"
        let stored = StoredFile(id: id, name: cleanName, data: data, path: path)
        files[path] = stored
        let ext = (cleanName as NSString).pathExtension.lowercased()
        let isImage = ["png", "jpg", "jpeg", "webp", "gif", "heic"].contains(ext)
        let mime: String = {
            switch ext {
            case "png": return "image/png"
            case "jpg", "jpeg": return "image/jpeg"
            case "webp": return "image/webp"
            case "gif": return "image/gif"
            case "pdf": return "application/pdf"
            case "csv": return "text/csv"
            case "md": return "text/markdown"
            case "json", "ipynb": return "application/json"
            default: return "application/octet-stream"
            }
        }()
        let digest = SHA256.hash(data: data).map { String(format: "%02x", $0) }.joined()
        let line = Self.attachmentLine(path: path, name: cleanName, size: Int64(data.count))
        return (200, [
            "id": id,
            "path": path,
            "name": cleanName,
            "size": data.count,
            "mime": mime,
            "sha256": digest,
            "kind": isImage ? "image" : "file",
            "line": line
        ])
    }

    static func fileID(for data: Data) -> String {
        let digest = SHA256.hash(data: data)
        return digest.prefix(4).map { String(format: "%02x", $0) }.joined()
    }

    static func humanSize(_ n: Int64) -> String {
        if n < 1024 { return "\(n) B" }
        let kb = Double(n) / 1024.0
        if kb < 1024 { return String(format: "%.1f KB", kb) }
        return String(format: "%.2f MB", kb / 1024.0)
    }

    static func attachmentLine(path: String, name: String, size: Int64) -> String {
        "- [\(name)](\(path)) (\(humanSize(size)))"
    }

    func fileData(forPath rawPath: String) -> (data: Data, name: String)? {
        lock.lock()
        defer { lock.unlock() }
        var normalized = rawPath.trimmingCharacters(in: .whitespacesAndNewlines)
        if let comps = URLComponents(string: normalized),
           let q = comps.queryItems?.first(where: { $0.name == "uri" || $0.name == "path" })?.value {
            normalized = q
        }
        if normalized.hasPrefix("file://") {
            if let url = URL(string: normalized) {
                normalized = url.path
            } else {
                normalized = String(normalized.dropFirst("file://".count))
            }
        }
        normalized = normalized.removingPercentEncoding ?? normalized
        let key = normalized.split(separator: "/").last.map(String.init) ?? normalized
        if let f = files[normalized] ?? files[rawPath] {
            return (f.data, f.name)
        }
        if let match = files.values.first(where: { $0.id == key || $0.name == key || $0.path == normalized }) {
            return (match.data, match.name)
        }
        return nil
    }

    // MARK: - Replies & Message Builders

    func demoReply(for prompt: String, attachmentNames: [String], hasMedia: Bool) -> String {
        if hasMedia || !attachmentNames.isEmpty {
            let sep = (Self.isZH || Self.isJA) ? "、" : ", "
            let fileSummary = attachmentNames.isEmpty
                ? Self.t("随消息发送的图片 / 文件", "隨訊息傳送的圖片 / 檔案", "attached image / file", "添付された画像 / ファイル", "ekli görsel / dosya", vi: "ảnh / tệp đính kèm", ko: "첨부된 이미지 / 파일", ptBR: "imagem / arquivo anexado", ru: "прикреплённое изображение / файл", es: "imagen / archivo adjunto", de: "angehängtes Bild / Datei", fr: "image / fichier joint", id: "gambar / file terlampir", th: "รูปภาพ / ไฟล์ที่แนบ", it: "immagine / file allegato", pl: "załączony obraz / plik", ar: "صورة / ملف مرفق", uk: "вкладене зображення / файл", he: "תמונה / קובץ מצורף", ms: "imej / fail dilampirkan")
                : attachmentNames.map { "`\($0)`" }.joined(separator: sep)
            return Self.t(
                "已收到你上传的附件（\(fileSummary)，演示模式模拟分析）：\n\n- 已完成格式解析、字节校验与内容结构提取\n- 如需继续分析或导出报告，可直接追问下一步要求",
                "已收到你上傳的附件（\(fileSummary)，展示模式模擬分析）：\n\n- 已完成格式解析、位元組校驗與內容結構擷取\n- 如需繼續分析或匯出報告，可直接追問下一步要求",
                "Received your attachment (\(fileSummary)) in Demo Mode:\n\n- Parsed format headers, validated byte integrity, and extracted structure\n- Ask a follow-up question to analyze further or export a report",
                "添付ファイル（\(fileSummary)）を受信しました（デモモード模擬解析）：\n\n- フォーマット解析・整合性チェック・構造抽出を完了\n- 追加の分析やレポート出力が必要ならそのまま指示してください",
                "Ekiniz (\(fileSummary)) Demo Modu'nda alındı:\n\n- Biçim başlıkları ayrıştırıldı, bayt bütünlüğü doğrulandı ve yapı çıkarıldı\n- Daha ayrıntılı analiz veya rapor dışa aktarımı için takip sorusu sorabilirsiniz",
                vi: "Đã nhận tệp đính kèm (\(fileSummary)) ở Chế độ Demo:\n\n- Đã phân tích tiêu đề định dạng, kiểm tra tính toàn vẹn và trích xuất cấu trúc\n- Bạn có thể hỏi tiếp để phân tích sâu hơn hoặc xuất báo cáo",
                ko: "데모 모드에서 첨부 파일(\(fileSummary))을 수신했습니다:\n\n- 형식 헤더 파싱, 바이트 무결성 검증 및 구조 추출을 완료했습니다\n- 추가 분석이나 리포트 내보내기가 필요하면 이어서 질문해 주세요",
                ptBR: "Recebemos seu anexo (\(fileSummary)) no Modo Demo:\n\n- Cabeçalhos analisados, integridade validada e estrutura extraída\n- Faça uma pergunta de acompanhamento para aprofundar a análise ou exportar um relatório",
                ru: "Вложение (\(fileSummary)) получено в демо-режиме:\n\n- Заголовки разобраны, целостность проверена, структура извлечена\n- Задайте уточняющий вопрос для глубокого анализа или экспорта отчёта",
                es: "Recibimos tu adjunto (\(fileSummary)) en Modo Demo:\n\n- Encabezados analizados, integridad validada y estructura extraída\n- Haz una pregunta de seguimiento para profundizar o exportar un informe",
                de: "Anhang (\(fileSummary)) im Demo-Modus empfangen:\n\n- Header analysiert, Integrität geprüft und Struktur extrahiert\n- Stelle eine Folgefrage für weitere Analysen oder einen Berichtsexport",
                fr: "Pièce jointe (\(fileSummary)) reçue en mode Démo :\n\n- En-têtes analysés, intégrité vérifiée et structure extraite\n- Posez une question complémentaire pour approfondir ou exporter un rapport",
                id: "Lampiran (\(fileSummary)) diterima di Mode Demo:\n\n- Header format diurai, integritas byte divalidasi, dan struktur diekstrak\n- Ajukan pertanyaan lanjutan untuk analisis lebih dalam atau ekspor laporan",
                th: "ได้รับไฟล์แนบ (\(fileSummary)) ในโหมดเดโมแล้ว:\n\n- แยกโครงสร้างไฟล์ ตรวจสอบความถูกต้องของไบต์ และดึงข้อมูลเรียบร้อย\n- ถามเพิ่มเติมเพื่อวิเคราะห์เชิงลึกหรือส่งออกรายงานได้เลย",
                it: "Allegato (\(fileSummary)) ricevuto in Demo Mode:\n\n- Intestazioni analizzate, integrità validata e struttura estratta\n- Fai una domanda di approfondimento per continuare l'analisi o esportare un report",
                pl: "Odebrano załącznik (\(fileSummary)) w Demo Mode:\n\n- Przeanalizowano nagłówki formatu, zweryfikowano integralność bajtów i wyodrębniono strukturę\n- Zadaj kolejne pytanie, aby pogłębić analizę lub wyeksportować raport",
                ar: "تم استلام المرفق (\(fileSummary)) في Demo Mode:\n\n- تم تحليل الترويسات والتحقق من سلامة البايتات واستخراج البنية\n- اطرح سؤالًا إضافيًا لمتابعة التحليل أو تصدير تقرير",
                uk: "Отримано вкладення (\(fileSummary)) у Demo Mode:\n\n- Заголовки формату розібрано, цілісність байтів перевірено, структуру витягнуто\n- Поставте уточнювальне запитання для глибшого аналізу або експорту звіту",
                he: "הקובץ המצורף (\(fileSummary)) התקבל ב-Demo Mode:\n\n- כותרות הפורמט נותחו, תקינות הבתים אומתה והמבנה חולץ\n- שאל שאלת המשך לניתוח מעמיק יותר או לייצוא דוח",
                ms: "Lampiran anda (\(fileSummary)) diterima dalam Demo Mode:\n\n- Pengepala format telah dihuraikan, integriti bait disahkan dan struktur diekstrak\n- Ajukan soalan susulan untuk analisis lebih mendalam atau eksport laporan"
            )
        }
        return Self.t(
            "这是**演示模式**下的本地模拟回复（未连接真实电脑网关）：\n\n已收到你的消息：「\(String(prompt.prefix(60)))」。\n\n你可以继续体验：\n- 左滑或长按消息触发 **撤回 / 导出 Markdown**\n- 在输入框键入 **`/`** 呼出斜杠命令与技能，或长按 **Workflow** 胶囊体验快捷模板\n- 点击右上角导轨切换 **章节 TOC / 轮次跳转**，或点顶部 **Changes / Commit** 查看代码与 PR",
            "這是**展示模式**下的本機模擬回覆（未連線真實電腦閘道）：\n\n已收到你的訊息：「\(String(prompt.prefix(60)))」。\n\n你可以繼續體驗：\n- 左滑或長按訊息觸發 **復原 / 匯出 Markdown**\n- 在輸入框鍵入 **`/`** 呼出斜線指令與技能，或長按 **Workflow** 膠囊體驗快捷範本\n- 點擊右上角導軌切換 **章節 TOC / 輪次跳轉**，或點頂部 **Changes / Commit** 查看程式碼與 PR",
            "This is an offline simulated reply in **Demo Mode** (no desktop gateway connected):\n\nReceived your prompt: \"\(String(prompt.prefix(60)))\".\n\nTry exploring:\n- Long-press messages to **Export Markdown** or **Copy**\n- Type **`/`** in the composer for slash commands & skills, or open **Workflow** templates\n- Tap the outline rail in the top-right to jump between **TOC Chapters / Turns**, or tap **Changes / Commit** to inspect diffs & PRs",
            "これは **デモモード** のローカル模擬応答です（実機 PC ゲートウェイ未接続）：\n\n受信したプロンプト：「\(String(prompt.prefix(60)))」。\n\n以下の機能もお試しいただけます：\n- メッセージ長押しで **Markdown エクスポート / コピー**\n- 入力欄で **`/`** を打ってスラッシュコマンド・スキルを呼び出し、または **Workflow** テンプレートを実行\n- 右上ガイドから **目次（TOC）/ ターンジャンプ**、上部の **Changes / Commit** で差分・PR を確認",
            "Bu yanıt **Demo Modu** kapsamındaki çevrimdışı simülasyon yanıtıdır (masaüstü gateway bağlı değil):\n\nMesajınız alındı: \"\(String(prompt.prefix(60)))\".\n\nŞunları deneyebilirsiniz:\n- **Markdown Dışa Aktar** veya **Kopyala** için mesajlara uzun basın\n- Slash komutları ve skill'ler için giriş alanında **`/`** yazın veya **Workflow** şablonlarını açın\n- **Bölüm Anahattı / Turlar** arasında atlamak için sağ üstteki anahat çubuğuna, diff ve PR'ları incelemek için üstteki **Değişiklikler / Commit** düğmesine dokunun",
            vi: "Đây là phản hồi mô phỏng ngoại tuyến trong **Chế độ Demo** (chưa kết nối gateway máy tính):\n\nĐã nhận nội dung: \"\(String(prompt.prefix(60)))\".\n\nBạn có thể trải nghiệm thêm:\n- Nhấn giữ tin nhắn để **Xuất Markdown** hoặc **Sao chép**\n- Gõ **`/`** trong ô nhập để mở lệnh gạch chéo & kỹ năng, hoặc mở mẫu **Workflow**\n- Chạm thanh mục lục ở góc trên bên phải để chuyển **Chương TOC / Lượt hội thoại**, hoặc chạm **Changes / Commit** để xem diff & PR",
            ko: "**데모 모드**의 오프라인 시뮬레이션 응답입니다(데스크톱 게이트웨이 미연결):\n\n입력한 메시지: \"\(String(prompt.prefix(60)))\"\n\n다음 기능도 체험해 보세요:\n- 메시지를 길게 눌러 **Markdown 내보내기** 또는 **복사**\n- 입력창에 **`/`**를 입력해 슬래시 명령·스킬을 호출하거나 **Workflow** 템플릿 열기\n- 오른쪽 상단 목차 레일에서 **목차(TOC) / 턴 이동**, 상단 **Changes / Commit**에서 diff 및 PR 확인",
            ptBR: "Esta é uma resposta simulada offline no **Modo Demo** (nenhum gateway desktop conectado):\n\nMensagem recebida: \"\(String(prompt.prefix(60)))\".\n\nExperimente explorar:\n- Segure mensagens para **Exportar Markdown** ou **Copiar**\n- Digite **`/`** no campo de texto para comandos slash e skills, ou abra modelos de **Workflow**\n- Toque no sumário no canto superior direito para navegar por **Capítulos / Turnos**, ou toque em **Changes / Commit** para inspecionar diffs e PRs",
            ru: "Это офлайн-ответ в **Демо-режиме** (настольный шлюз не подключён):\n\nПолучен запрос: «\(String(prompt.prefix(60)))».\n\nПопробуйте:\n- Удерживайте сообщения для **Экспорта Markdown** или **Копирования**\n- Введите **`/`** для слэш-команд и навыков или откройте шаблоны **Workflow**\n- Нажмите на оглавление справа сверху для перехода по **Разделам / Ходам**, или **Changes / Commit** для просмотра diff и PR",
            es: "Esta es una respuesta simulada sin conexión en **Modo Demo** (sin gateway de escritorio conectado):\n\nMensaje recibido: \"\(String(prompt.prefix(60)))\".\n\nPrueba explorar:\n- Mantén pulsado un mensaje para **Exportar Markdown** o **Copiar**\n- Escribe **`/`** para comandos slash y skills, o abre plantillas de **Workflow**\n- Toca el índice arriba a la derecha para saltar entre **Capítulos / Turnos**, o **Changes / Commit** para ver diffs y PRs",
            de: "Dies ist eine simulierte Offline-Antwort im **Demo-Modus** (kein Desktop-Gateway verbunden):\n\nEmpfangen: „\(String(prompt.prefix(60)))“.\n\nZum Ausprobieren:\n- Nachrichten gedrückt halten für **Markdown-Export** oder **Kopieren**\n- **`/`** eintippen für Slash-Befehle & Skills oder **Workflow**-Vorlagen öffnen\n- Oben rechts die Gliederung für **Kapitel / Züge** oder **Changes / Commit** für Diffs & PRs antippen",
            fr: "Voici une réponse simulée hors ligne en **Mode Démo** (aucune passerelle bureau connectée) :\n\nMessage reçu : « \(String(prompt.prefix(60))) ».\n\nÀ essayer :\n- Maintenez un message pour **Exporter en Markdown** ou **Copier**\n- Saisissez **`/`** pour les commandes slash et Skills, ou ouvrez les modèles **Workflow**\n- Touchez le sommaire en haut à droite pour naviguer par **Chapitres / Tours**, ou **Changes / Commit** pour inspecter diffs et PR",
            id: "Ini adalah respons simulasi offline di **Mode Demo** (belum terhubung ke gateway desktop):\n\nPesan diterima: \"\(String(prompt.prefix(60)))\".\n\nCoba fitur berikut:\n- Tekan lama pesan untuk **Ekspor Markdown** atau **Salin**\n- Ketik **`/`** di kolom input untuk perintah slash & Skills, atau buka templat **Workflow**\n- Ketuk daftar isi di kanan atas untuk lompat antar **Bab / Giliran**, atau **Changes / Commit** untuk melihat diff & PR",
            th: "นี่คือคำตอบจำลองแบบออฟไลน์ใน**โหมดเดโม** (ยังไม่ได้เชื่อมต่อเกตเวย์คอมพิวเตอร์):\n\nได้รับข้อความแล้ว: \"\(String(prompt.prefix(60)))\"\n\nลองใช้งานเพิ่มเติม:\n- กดค้างที่ข้อความเพื่อ**ส่งออก Markdown** หรือ**คัดลอก**\n- พิมพ์ **`/`** ในช่องข้อความเพื่อเปิดคำสั่ง slash และ Skills หรือเปิดเทมเพลต **Workflow**\n- แตะแถบสารบัญมุมขวาบนเพื่อข้ามไปยัง**หัวข้อ / รอบสนทนา** หรือแตะ **Changes / Commit** เพื่อดู diff และ PR",
            it: "Questa è una risposta simulata offline in **Demo Mode** (nessun gateway desktop connesso):\n\nPrompt ricevuto: \"\(String(prompt.prefix(60)))\".\n\nProva a esplorare:\n- Tieni premuto un messaggio per **Esporta Markdown** o **Copia**\n- Digita **`/`** nel campo di input per comandi slash e Skills, oppure apri i modelli di **Workflow**\n- Tocca la barra sommario in alto a destra per saltare tra **Capitoli / Turni**, oppure **Changes / Commit** per ispezionare Diff e PR",
            pl: "To jest symulowana odpowiedź offline w **Demo Mode** (brak podłączonego gatewaya na komputerze):\n\nOdebrano prompt: „\(String(prompt.prefix(60)))”.\n\nWypróbuj:\n- Przytrzymaj wiadomość, aby **Wyeksportować Markdown** lub **Skopiować**\n- Wpisz **`/`** w polu tekstowym dla poleceń slash i Skills lub otwórz szablony **Workflow**\n- Stuknij spis treści w prawym górnym rogu, aby przechodzić między **Rozdziałami / Turami**, lub **Changes / Commit**, aby przejrzeć Diff i PR",
            ar: "هذه استجابة محاكاة دون اتصال في **Demo Mode** (لا توجد بوابة سطح مكتب متصلة):\n\nتم استلام الرسالة: \"\(String(prompt.prefix(60)))\".\n\nجرّب الاستكشاف:\n- اضغط مطولًا على أي رسالة لـ **تصدير Markdown** أو **النسخ**\n- اكتب **`/`** في حقل الإدخال لأوامر Slash وSkills أو افتح قوالب **Workflow**\n- اضغط على شريط الفهرس في الأعلى للتنقل بين **الفصول / الجولات**، أو **Changes / Commit** لفحص Diff وPR",
            uk: "Це змодельована офлайн-відповідь у **Demo Mode** (настільний шлюз не підключено):\n\nОтримано запит: «\(String(prompt.prefix(60)))».\n\nСпробуйте:\n- Натисніть і утримуйте повідомлення для **Експорту Markdown** або **Копіювання**\n- Введіть **`/`** у полі введення для слэш-команд і Skills або відкрийте шаблони **Workflow**\n- Торкніться змісту вгорі праворуч для переходу між **Розділами / Кроками** або **Changes / Commit** для перегляду Diff і PR",
            he: "זוהי תשובה מדומה במצב לא מקוון ב-**Demo Mode** (אין חיבור ל-Gateway במחשב):\n\nהפרומפט שהתקבל: \"\(String(prompt.prefix(60)))\".\n\nנסה לחקור:\n- לחץ לחיצה ארוכה על הודעה ל-**ייצוא Markdown** או **העתקה**\n- הקלד **`/`** בשדה הקלט לפקודות Slash ו-Skills, או פתח תבניות **Workflow**\n- הקש על סרגל התוכן בפינה העליונה לדילוג בין **פרקים / סבבים**, או על **Changes / Commit** לבדיקת Diff ו-PR",
            ms: "Ini ialah balasan simulasi luar talian dalam **Demo Mode** (tiada gateway desktop disambungkan):\n\nProm diterima: \"\(String(prompt.prefix(60)))\".\n\nCuba terokai:\n- Tekan lama mesej untuk **Eksport Markdown** atau **Salin**\n- Taip **`/`** dalam ruangan input untuk arahan slash & Skills, atau buka templat **Workflow**\n- Ketik bar kandungan di penjuru atas kanan untuk melompat antara **Bab / Giliran**, atau **Changes / Commit** untuk menyemak Diff & PR"
        )
    }

    static func iso(_ date: Date) -> String {
        let f = ISO8601DateFormatter()
        f.formatOptions = [.withInternetDateTime, .withFractionalSeconds]
        return f.string(from: date)
    }

    static func userMsg(
        id: String,
        step: Int,
        text: String,
        imageUrls: [String]? = nil,
        timestamp: String? = nil,
        slashCommands: [[String: Any]]? = nil
    ) -> Message {
        Message(
            id: id,
            type: "user",
            text: text,
            imageUrls: imageUrls,
            stepIndex: step,
            timestamp: timestamp,
            slashCommands: slashCommands
        )
    }

    static func agentMsg(
        id: String,
        step: Int,
        model: String? = "gemini-4-neon-high",
        modelName: String? = "Gemini 4 Neon (High)",
        text: String,
        artifacts: [[String: Any]]? = nil,
        timestamp: String? = nil
    ) -> Message {
        Message(
            id: id,
            type: "agent",
            text: text,
            artifacts: artifacts,
            stepIndex: step,
            model: model,
            modelName: modelName,
            timestamp: timestamp
        )
    }

    static func toolMsg(
        id: String,
        step: Int,
        tools: [String],
        thinking: String? = nil,
        thinkingDuration: String? = nil,
        toolDetails: [[String: Any]]? = nil,
        focusText: String? = nil,
        startedAt: String? = nil
    ) -> Message {
        Message(
            id: id,
            type: "tools",
            text: "",
            thinking: thinking,
            thinkingDuration: thinkingDuration,
            toolCount: tools.count,
            toolNames: tools,
            toolDetails: toolDetails,
            stepIndex: step,
            focusText: focusText,
            startedAt: startedAt
        )
    }

    static func stepPlanMsg(
        id: String,
        step: Int,
        items: [[String: Any]]
    ) -> Message {
        let doneCount = items.filter { ($0["status"] as? String) == "done" }.count
        let skippedCount = items.filter { ($0["status"] as? String) == "skipped" }.count
        let failedCount = items.filter { ($0["status"] as? String) == "failed" }.count
        let planDict: [String: Any] = [
            "anchorStepIndex": step,
            "items": items,
            "doneCount": doneCount,
            "totalCount": max(0, items.count - skippedCount),
            "skippedCount": skippedCount,
            "failedCount": failedCount
        ]
        return Message(
            id: id,
            type: "step_plan",
            text: "",
            stepIndex: step,
            stepPlan: planDict
        )
    }

    static func errorMsg(
        id: String,
        step: Int,
        text: String,
        attempts: Int,
        max: Int,
        errorKind: String? = nil,
        isOverflow: Bool? = nil
    ) -> Message {
        Message(
            id: id,
            type: "error",
            text: text,
            stepIndex: step,
            attemptCount: attempts,
            maxAttempts: max,
            errorKind: errorKind,
            isOverflow: isOverflow
        )
    }

    static func subagentMsg(
        id: String,
        step: Int,
        conversationId: String,
        role: String,
        typeName: String = "research",
        prompt: String,
        modelTier: String = "flash",
        status: String = "done",
        stepCount: Int = 5
    ) -> Message {
        Message(
            id: id,
            type: "subagent",
            text: "",
            stepIndex: step,
            subagent: [
                "conversationId": conversationId,
                "typeName": typeName,
                "role": role,
                "prompt": prompt,
                "modelTier": modelTier,
                "stepIndex": step,
                "status": status,
                "stepCount": stepCount,
                "title": role
            ]
        )
    }

    // MARK: - Scheduled Prompts (Demo Mode)

    func scheduledPromptDictsLocked(cascadeId: String) -> [[String: Any]] {
        let matched = scheduledPrompts
            .filter { $0.cascadeId == cascadeId }
            .sorted { a, b in
                if a.isError != b.isError { return a.isError }
                if a.deliverAtMs != b.deliverAtMs { return a.deliverAtMs < b.deliverAtMs }
                return a.createdAtMs < b.createdAtMs
            }
        guard let data = try? JSONEncoder().encode(matched),
              let arr = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else {
            return []
        }
        return arr
    }

    func scheduledPromptsPayload(cascadeId: String?) -> Data {
        lock.lock()
        let filtered: [ScheduledPromptItem]
        if let cid = cascadeId, !cid.isEmpty {
            filtered = scheduledPrompts.filter { $0.cascadeId == cid }
        } else {
            filtered = scheduledPrompts
        }
        let sorted = filtered.sorted { a, b in
            if a.isError != b.isError { return a.isError }
            if a.deliverAtMs != b.deliverAtMs { return a.deliverAtMs < b.deliverAtMs }
            return a.createdAtMs < b.createdAtMs
        }
        lock.unlock()
        let resp = ScheduledPromptsResponse(items: sorted, graceWindowSec: 1200, serverNowMs: Int64(Date().timeIntervalSince1970 * 1000.0))
        return (try? JSONEncoder().encode(resp)) ?? Data("{\"items\":[]}".utf8)
    }

    func createScheduledPromptPayload(data: Data) -> (Int, Data) {
        let obj = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        var cascadeId = ((obj["cascadeId"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let createNew = (obj["createNew"] as? Bool) == true
        let deliverAtMs = (obj["deliverAtMs"] as? NSNumber)?.int64Value ?? 0
        let text = ((obj["text"] as? String) ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        let triggerKind = (obj["triggerKind"] as? String) ?? "custom"
        let model = obj["model"] as? String
        let modelName = obj["targetModelName"] as? String
        let media = (obj["media"] as? [[String: Any]])?.compactMap { $0["inlineData"] as? String }
        let attIds = (obj["attachmentIds"] as? [String]) ?? []
        let attCount = (media?.count ?? 0) + attIds.count
        guard !text.isEmpty || attCount > 0 else {
            return (400, Data("{\"error\":\"text or attachment is required\"}".utf8))
        }
        let nowMs = Int64(Date().timeIntervalSince1970 * 1000.0)
        guard deliverAtMs > nowMs else {
            return (400, Data("{\"error\":\"deliverAtMs must be in the future\"}".utf8))
        }
        if cascadeId.isEmpty && (createNew || obj["projectId"] != nil || obj["workspaceUri"] != nil || obj["cloud"] != nil) {
            let workspace = (obj["workspaceUri"] as? String) ?? (obj["workspace"] as? String)
            cascadeId = createConversation(workspace: workspace, model: model)
        }
        guard !cascadeId.isEmpty else {
            return (400, Data("{\"error\":\"cascadeId is required\"}".utf8))
        }
        lock.lock()
        nextIdCounter += 1
        let item = ScheduledPromptItem(
            id: "sp-demo-\(nextIdCounter)",
            cascadeId: cascadeId,
            clientMessageId: "sp-demo-\(nextIdCounter)",
            text: text,
            deliverAtMs: deliverAtMs,
            createdAtMs: nowMs,
            updatedAtMs: nowMs,
            triggerKind: triggerKind,
            status: "scheduled",
            targetModel: model,
            targetModelName: modelName,
            media: (media?.isEmpty == false) ? media : nil,
            attachmentCount: attCount > 0 ? attCount : nil
        )
        scheduledPrompts.append(item)
        lock.unlock()
        let resp = ScheduledPromptMutationResponse(ok: true, cascadeId: cascadeId, item: item, graceWindowSec: 1200, serverNowMs: nowMs, code: nil, error: nil)
        return (200, (try? JSONEncoder().encode(resp)) ?? Data("{\"ok\":true}".utf8))
    }

    func updateScheduledPromptPayload(id: String, data: Data) -> (Int, Data) {
        let obj = (try? JSONSerialization.jsonObject(with: data) as? [String: Any]) ?? [:]
        let nowMs = Int64(Date().timeIntervalSince1970 * 1000.0)
        lock.lock()
        guard let idx = scheduledPrompts.firstIndex(where: { $0.id == id }) else {
            lock.unlock()
            return (404, Data("{\"error\":\"scheduled prompt not found\"}".utf8))
        }
        let cur = scheduledPrompts[idx]
        let nextText = (obj["text"] as? String)?.trimmingCharacters(in: .whitespacesAndNewlines) ?? cur.text
        let nextDeliverAtMs = (obj["deliverAtMs"] as? NSNumber)?.int64Value ?? cur.deliverAtMs
        let nextTrigger = (obj["triggerKind"] as? String) ?? cur.triggerKind
        let nextModel = (obj["model"] as? String) ?? cur.targetModel
        let nextModelName = (obj["targetModelName"] as? String) ?? cur.targetModelName
        let updated = ScheduledPromptItem(
            id: cur.id,
            cascadeId: cur.cascadeId,
            clientMessageId: cur.clientMessageId,
            text: nextText,
            deliverAtMs: nextDeliverAtMs,
            createdAtMs: cur.createdAtMs,
            updatedAtMs: nowMs,
            triggerKind: nextTrigger,
            status: "scheduled",
            missedAtMs: nil,
            errorCode: nil,
            lastError: nil,
            targetModel: nextModel,
            targetModelName: nextModelName,
            media: cur.media,
            imageUrls: cur.imageUrls,
            attachmentCount: cur.attachmentCount
        )
        scheduledPrompts[idx] = updated
        lock.unlock()
        let resp = ScheduledPromptMutationResponse(ok: true, item: updated, graceWindowSec: 1200, serverNowMs: nowMs, code: nil, error: nil)
        return (200, (try? JSONEncoder().encode(resp)) ?? Data("{\"ok\":true}".utf8))
    }

    func deleteScheduledPromptPayload(id: String) -> (Int, Data) {
        lock.lock()
        let before = scheduledPrompts.count
        scheduledPrompts.removeAll { $0.id == id }
        let removed = scheduledPrompts.count < before
        lock.unlock()
        if !removed {
            return (404, Data("{\"error\":\"scheduled prompt not found\"}".utf8))
        }
        return (200, Data("{\"ok\":true}".utf8))
    }

    func sendScheduledPromptNowPayload(id: String) -> (Int, Data) {
        lock.lock()
        guard let idx = scheduledPrompts.firstIndex(where: { $0.id == id }) else {
            lock.unlock()
            return (404, Data("{\"error\":\"scheduled prompt not found\"}".utf8))
        }
        let item = scheduledPrompts.remove(at: idx)
        lock.unlock()
        if let err = send(
            cascadeId: item.cascadeId,
            text: item.text,
            clientMessageId: item.clientMessageId,
            media: item.media
        ) {
            return (400, (try? JSONSerialization.data(withJSONObject: ["error": err])) ?? Data("{\"error\":\"send failed\"}".utf8))
        }
        return (200, Data("{\"ok\":true}".utf8))
    }

    static func mime(for name: String) -> String {
        let ext = (name as NSString).pathExtension
        if let ut = UTType(filenameExtension: ext), let m = ut.preferredMIMEType {
            return m
        }
        return "application/octet-stream"
    }
}
