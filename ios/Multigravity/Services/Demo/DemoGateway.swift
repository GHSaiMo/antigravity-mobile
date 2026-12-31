import Foundation
import CryptoKit
import UniformTypeIdentifiers

/// In-memory simulated gateway backing Demo Mode. All requests addressed
/// to `DemoGateway.baseURL` are answered locally by `DemoURLProtocol`; nothing leaves the device.
final class DemoGateway: @unchecked Sendable {
    static let host = "127.0.0.1"
    static let port = 9
    static let baseURL = URL(string: "http://\(host):\(port)")!

    static let enabledLock = NSLock()
    static var _isEnabled = false
    /// Mirrors `AppSettings.isDemoMode`; readable from any thread (URLProtocol runs off the main actor).
    static var isEnabled: Bool {
        get { enabledLock.lock(); defer { enabledLock.unlock() }; return _isEnabled }
        set { enabledLock.lock(); _isEnabled = newValue; enabledLock.unlock() }
    }

    static let shared = DemoGateway()

    static var uiLanguage: AppUILanguage {
        AppUILanguage.current
    }

    static var isZhHant: Bool {
        uiLanguage == .zhHant
    }

    static var isZhHans: Bool {
        uiLanguage == .zhHans
    }

    static var isZH: Bool {
        uiLanguage.isChinese
    }

    static var isJA: Bool {
        uiLanguage == .ja
    }

    static var isTR: Bool {
        uiLanguage == .tr
    }

    static var isVI: Bool {
        uiLanguage == .vi
    }

    static var isKO: Bool {
        uiLanguage == .ko
    }

    static var isPtBR: Bool {
        uiLanguage == .ptBR
    }

    static var isRU: Bool {
        uiLanguage == .ru
    }

    static var isES: Bool {
        uiLanguage == .es
    }

    static var isDE: Bool {
        uiLanguage == .de
    }

    static var isFR: Bool {
        uiLanguage == .fr
    }

    static var isID: Bool {
        uiLanguage == .id
    }

    static var isTH: Bool {
        uiLanguage == .th
    }

    static var isIT: Bool {
        uiLanguage == .it
    }

    static var isPL: Bool {
        uiLanguage == .pl
    }

    static var isAR: Bool {
        uiLanguage == .ar
    }

    static var isUK: Bool {
        uiLanguage == .uk
    }

    static var isHE: Bool {
        uiLanguage == .he
    }

    static var isMS: Bool {
        uiLanguage == .ms
    }

    static func t(_ zh: String, _ en: String) -> String {
        isZH ? zh : en
    }

    static func t(_ zh: String, _ en: String, _ ja: String) -> String {
        switch uiLanguage {
        case .zhHans, .zhHant: return zh
        case .ja: return ja
        case .tr, .vi, .ko, .ptBR, .ru, .es, .de, .fr, .id, .th, .it, .pl, .ar, .uk, .he, .ms, .en: return en
        }
    }

    static func t(_ zh: String, _ en: String, _ ja: String, tr: String) -> String {
        switch uiLanguage {
        case .zhHans, .zhHant: return zh
        case .ja: return ja
        case .tr: return tr
        case .vi, .ko, .ptBR, .ru, .es, .de, .fr, .id, .th, .it, .pl, .ar, .uk, .he, .ms, .en: return en
        }
    }

    /// 5-core-language Demo helper with optional lightweight overrides for newer locales (`vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`).
    /// Per AGENTS.md Rule 11, long demo conversation bodies reuse the English skeleton while UI chrome & key hints pass localized overrides.
    static func t(
        _ zh: String,
        _ zhHant: String,
        _ en: String,
        _ ja: String,
        _ tr: String,
        vi: String? = nil,
        ko: String? = nil,
        ptBR: String? = nil,
        ru: String? = nil,
        es: String? = nil,
        de: String? = nil,
        fr: String? = nil,
        id: String? = nil,
        th: String? = nil,
        it: String? = nil,
        pl: String? = nil,
        ar: String? = nil,
        uk: String? = nil,
        he: String? = nil,
        ms: String? = nil
    ) -> String {
        switch uiLanguage {
        case .zhHans: return zh
        case .zhHant: return zhHant
        case .ja: return ja
        case .tr: return tr
        case .vi: return vi ?? en
        case .ko: return ko ?? en
        case .ptBR: return ptBR ?? en
        case .ru: return ru ?? en
        case .es: return es ?? en
        case .de: return de ?? en
        case .fr: return fr ?? en
        case .id: return id ?? en
        case .th: return th ?? en
        case .it: return it ?? en
        case .pl: return pl ?? en
        case .ar: return ar ?? en
        case .uk: return uk ?? en
        case .he: return he ?? en
        case .ms: return ms ?? en
        case .en: return en
        }
    }

    struct Project {
        let id: String
        let name: String
        var alias: String?
        let workspaceUri: String
        let path: String
        let isWorkspace: Bool
    }

    struct DemoFileDiff {
        let fileUri: String
        let fileName: String
        let actionType: String // "MODIFY" | "CREATE" | "DELETE"
        let additions: Int
        let deletions: Int
        let diffLines: [(type: String, text: String)] // "INSERT" | "DELETE" | "UNCHANGED"

        func toJSON() -> [String: Any] {
            [
                "fileUri": fileUri,
                "fileName": fileName,
                "actionType": actionType,
                "additions": additions,
                "deletions": deletions,
                "diffLines": diffLines.map { ["type": $0.type, "text": $0.text] }
            ]
        }
    }

    struct DemoGitState {
        let repoName: String
        var branch: String
        let upstream: String?
        var ahead: Int
        let behind: Int
        let detached: Bool
        var files: [[String: Any]]
        let githubTarget: [String: Any]?
        var pullRequests: [[String: Any]]

        var isClean: Bool { files.isEmpty }

        func toJSON() -> [String: Any] {
            var dict: [String: Any] = [
                "repoName": repoName,
                "branch": branch,
                "ahead": ahead,
                "behind": behind,
                "detached": detached,
                "files": files,
                "clean": files.isEmpty,
                "pullRequests": pullRequests
            ]
            if let upstream { dict["upstream"] = upstream }
            if let githubTarget { dict["githubTarget"] = githubTarget }
            return dict
        }
    }

    struct Conversation {
        let id: String
        var title: String
        var workspaceName: String
        var workspaceUri: String
        var projectId: String? = nil
        var status: String
        var duration: String
        var messages: [Message]
        var pendingInteraction: [String: Any]?
        var canProceed: Bool
        var proceedArtifactUri: String?
        var runningTasks: [[String: Any]]
        var queuedMessages: [[String: Any]]
        var lastModified: Date
        var unread: Bool
        var pinned: Bool
        var modelId: String
        var modelName: String
        var startedAt: String
        var contextMeter: ContextMeterItem?
        var swarm: [String: Any]?
        var subagents: [[String: Any]]
        var parentConversationId: String?
        var subagentRole: String?
        var gitStatus: DemoGitState?
        var changes: [DemoFileDiff]
        var chapters: [[String: Any]]
        var activeFocus: String? = nil
        var activeFocusStartedAt: String? = nil
        var activePlan: [String: Any]? = nil

        var isSubagent: Bool {
            guard let parent = parentConversationId else { return false }
            return !parent.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        }
    }

    struct Message {
        let id: String
        var type: String // "user" | "agent" | "tools" | "error" | "subagent" | "workflow"
        var text: String
        var thinking: String? = nil
        var thinkingDuration: String? = nil
        var toolCount: Int?
        var toolNames: [String]?
        var toolDetails: [[String: Any]]? = nil
        var imageUrls: [String]?
        var artifacts: [[String: Any]]?
        var stepIndex: Int
        var attemptCount: Int?
        var maxAttempts: Int?
        var model: String?
        var modelName: String?
        var timestamp: String?
        var subagent: [String: Any]?
        var workflow: [String: Any]?
        var stepPlan: [String: Any]? = nil
        var focusText: String? = nil
        var startedAt: String? = nil
        var slashCommands: [[String: Any]]?
        var clientMessageId: String?
        var errorKind: String?
        var isOverflow: Bool?

        func toJSON() -> [String: Any] {
            var dict: [String: Any] = [
                "id": id,
                "type": type,
                "text": text,
                "stepIndex": stepIndex
            ]
            if let thinking { dict["thinking"] = thinking }
            if let thinkingDuration { dict["thinkingDuration"] = thinkingDuration }
            if let toolCount { dict["toolCount"] = toolCount }
            if let toolNames { dict["toolNames"] = toolNames }
            if let toolDetails { dict["toolDetails"] = toolDetails }
            if let imageUrls { dict["imageUrls"] = imageUrls }
            if let artifacts { dict["artifacts"] = artifacts }
            if let attemptCount { dict["attemptCount"] = attemptCount }
            if let maxAttempts { dict["maxAttempts"] = maxAttempts }
            if let model { dict["model"] = model }
            if let modelName { dict["modelName"] = modelName }
            if let timestamp { dict["timestamp"] = timestamp }
            if let subagent { dict["subagent"] = subagent }
            if let workflow { dict["workflow"] = workflow }
            if let stepPlan { dict["stepPlan"] = stepPlan }
            if let focusText { dict["focusText"] = focusText }
            if let startedAt { dict["startedAt"] = startedAt }
            if let slashCommands { dict["slashCommands"] = slashCommands }
            if let clientMessageId { dict["clientMessageId"] = clientMessageId }
            if let errorKind { dict["errorKind"] = errorKind }
            if let isOverflow { dict["isOverflow"] = isOverflow }
            return dict
        }
    }

    struct StoredFile {
        let id: String
        let name: String
        let data: Data
        let path: String
    }

    static let inboxPath = "/Users/demo/Multigravity/Inbox/2026-11"

    struct DemoBankedReset {
        let resetId: String
        let displayLabel: String
        let expireOffsetDays: Double
        let claimable: Bool
        let ineligibleReason: String?
        let remainingCount: Int
        let bucketIds: [String]
    }

    struct QuotaAccount {
        let id: String
        let email: String
        let name: String
        let tier: String
        var claude5h: Double
        var claudeWeekly: Double
        var gemini5h: Double
        var geminiWeekly: Double
        var argon: Double?
        var claude5hOffsetHours: Double
        var claudeWeeklyOffsetDays: Double
        var gemini5hOffsetHours: Double
        var geminiWeeklyOffsetDays: Double
        var bankedResets: [DemoBankedReset] = []
    }

    let lock = NSLock()
    var projects: [Project] = []
    var conversations: [Conversation] = []
    var files: [String: StoredFile] = [:]
    var accounts: [QuotaAccount] = []
    var activeAccountId: String = "acc-ultra"
    var activeGlobalModelId: String = "gemini-4-neon-high"
    var globalPermissionMode: String = "strict"
    var cascadePermissionOverrides: [String: String] = [:]
    var nextIdCounter = 100
    var plugins: [[String: Any]] = []
    var pluginProviders: [[String: Any]] = []
    var automations: [[String: Any]] = []
    var automationEvents: [[String: Any]] = []
    var workflowTemplates: [WorkflowTemplateRecord] = []
    var globalDaemonTasks: [[String: Any]] = []
    var taskLogs: [String: String] = [:]
    var mcpServers: [McpServerState] = []
    var skills: [SkillInfo] = []
    var scheduledPrompts: [ScheduledPromptItem] = []
    var nextSwarmSeq: Int = 10

    private init() {
        seed()
    }

    func reset() {
        lock.lock()
        projects = []
        conversations = []
        files = [:]
        accounts = []
        activeAccountId = "acc-ultra"
        activeGlobalModelId = "gemini-4-neon-high"
        globalPermissionMode = "strict"
        cascadePermissionOverrides = [:]
        nextIdCounter = 100
        plugins = []
        pluginProviders = []
        automations = []
        automationEvents = []
        workflowTemplates = []
        globalDaemonTasks = []
        taskLogs = [:]
        mcpServers = []
        skills = []
        scheduledPrompts = []
        archivedProjectIds = []
        nextSwarmSeq = 10
        lock.unlock()
        seed()
    }

    // MARK: - Payloads

    func trajectoriesPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        var projectIdByURI: [String: String] = [:]
        if !archivedProjectIds.isEmpty {
            for p in projects where p.isWorkspace && !p.workspaceUri.isEmpty {
                if projectIdByURI[p.workspaceUri] == nil || !archivedProjectIds.contains(p.id) {
                    projectIdByURI[p.workspaceUri] = p.id
                }
            }
        }
        var summaries: [String: Any] = [:]
        let nowIso = Self.iso(Date())
        for c in conversations where !c.isSubagent {
            if !archivedProjectIds.isEmpty {
                let rawPID = c.projectId?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
                if rawPID != "outside-of-project" {
                    let effectivePID = rawPID.isEmpty ? (projectIdByURI[c.workspaceUri] ?? "") : rawPID
                    if !effectivePID.isEmpty && archivedProjectIds.contains(effectivePID) {
                        continue
                    }
                }
            }
            var annotations: [String: Any] = [
                "title": c.title,
                "markedAsUnread": c.unread
            ]
            if c.pinned {
                annotations["pinned"] = true
            }
            if let pid = c.projectId, !pid.isEmpty {
                annotations["projectId"] = pid
            }
            if !c.unread {
                annotations["lastUserViewTime"] = nowIso
            }

            let isPureChat = c.workspaceUri.isEmpty || c.workspaceUri == "chat"
            var meta: [String: Any] = ["createdAt": c.startedAt]
            var workspaces: [[String: Any]] = []
            if !isPureChat {
                meta["workspaceUris"] = [c.workspaceUri]
                workspaces = [["workspaceFolderAbsoluteUri": c.workspaceUri]]
            }

            let blockingTasksCount = c.runningTasks.filter { ($0["isDaemon"] as? Bool) != true }.count
            let hasRunningSubagents = c.subagents.contains { ($0["status"] as? String) == "running" }
            let schedForConv = scheduledPrompts.filter { $0.cascadeId == c.id }
            let schedErrItems = schedForConv.filter(\.isError)
            let schedPending = schedForConv.filter { !$0.isError }
            let isErr = c.status == "CASCADE_RUN_STATUS_ERROR" || !schedErrItems.isEmpty

            var entry: [String: Any] = [
                "trajectoryId": c.id,
                "trajectoryType": "CORTEX_TRAJECTORY_TYPE_CASCADE",
                "summary": c.title,
                "status": c.status,
                "stepCount": c.messages.count,
                "createdTime": c.startedAt,
                "lastModifiedTime": Self.iso(c.lastModified),
                "workspaceName": isPureChat ? "Chat" : c.workspaceName,
                "annotations": annotations,
                "trajectoryMetadata": meta,
                "needsInput": c.pendingInteraction != nil,
                "hasError": isErr,
                "hasRunningTasks": blockingTasksCount > 0,
                "runningTaskCount": blockingTasksCount,
                "backgroundTaskCount": c.runningTasks.count,
                "hasRunningSubagents": hasRunningSubagents
            ]
            if !schedForConv.isEmpty {
                entry["scheduledCount"] = schedForConv.count
                if let nextAt = schedPending.map(\.deliverAtMs).min() {
                    entry["scheduledNextAtMs"] = nextAt
                }
            }
            if !schedErrItems.isEmpty {
                entry["scheduledErrorCount"] = schedErrItems.count
                let hasFailed = schedErrItems.contains(where: \.isFailed)
                entry["scheduledErrorKind"] = hasFailed ? "failed" : "missed"
                if let firstErr = schedErrItems.first?.lastError, !firstErr.isEmpty {
                    entry["scheduledErrorMessage"] = firstErr
                } else {
                    entry["scheduledErrorMessage"] = hasFailed
                        ? Self.t("定时发送失败", "定時傳送失敗", "Scheduled send failed", "予約送信に失敗しました", "Zamanlanmış gönderim başarısız")
                        : Self.t("定时发送已错过预定时间", "定時傳送已錯過預定時間", "Scheduled prompt missed its window", "予約送信の時刻を過ぎました", "Zamanlanmış istem süresi geçti")
                }
            }
            if !workspaces.isEmpty {
                entry["workspaces"] = workspaces
            }
            if let swarm = c.swarm {
                entry["hasSwarm"] = true
                if let brief = swarm["brief"] as? [String: Any] {
                    if let wc = brief["workingCount"] as? Int, wc > 0 {
                        entry["swarmWorkingCount"] = wc
                    }
                    if let tm = brief["totalMembers"] as? Int, tm > 0 {
                        entry["swarmTotalMembers"] = tm
                    }
                }
            }
            if isErr, let lastErr = c.messages.last(where: { $0.type == "error" }) {
                entry["errorMessage"] = lastErr.text
            }
            summaries[c.id] = entry
        }
        return ["trajectorySummaries": summaries]
    }

    var archivedProjectIds: Set<String> = []

    func setProjectArchived(id: String, archived: Bool) {
        lock.lock()
        defer { lock.unlock() }
        let clean = id.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !clean.isEmpty else { return }
        if archived {
            archivedProjectIds.insert(clean)
        } else {
            archivedProjectIds.remove(clean)
        }
    }

    func projectsPayload(includeArchived: Bool = false, archivedOnly: Bool = false) -> [[String: Any]] {
        lock.lock()
        defer { lock.unlock() }
        return projects.compactMap { p in
            let isArch = archivedProjectIds.contains(p.id)
            if archivedOnly && !isArch { return nil }
            if !includeArchived && !archivedOnly && isArch { return nil }
            let matches: (Conversation) -> Bool = { c in
                guard !c.isSubagent else { return false }
                if !p.isWorkspace {
                    return c.workspaceUri.isEmpty || c.workspaceUri == "chat"
                }
                return c.workspaceUri == p.workspaceUri
            }
            let matching = conversations.filter(matches)
            let count = matching.count
            let latest = matching.map(\.lastModified).max() ?? Date().addingTimeInterval(-3600)
            var dict: [String: Any] = [
                "id": p.id,
                "name": p.name,
                "uri": p.workspaceUri,
                "path": p.path,
                "isWorkspace": p.isWorkspace,
                "archived": isArch,
                "sessionCount": count,
                "lastActive": Self.iso(latest)
            ]
            if let alias = p.alias, !alias.isEmpty {
                dict["alias"] = alias
            }
            return dict
        }
    }

    func updateProjectAlias(path: String, alias: String) {
        lock.lock()
        defer { lock.unlock() }
        let cleanPath = path.trimmingCharacters(in: .whitespacesAndNewlines)
        let cleanAlias = alias.trimmingCharacters(in: .whitespacesAndNewlines)
        for i in projects.indices {
            if projects[i].path == cleanPath || projects[i].workspaceUri == cleanPath || projects[i].id == cleanPath {
                projects[i].alias = cleanAlias.isEmpty ? nil : cleanAlias
            }
        }
    }

    func createProject(path: String, name: String?) -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let clean = path.trimmingCharacters(in: .whitespacesAndNewlines)
        let uri = clean.hasPrefix("file://") ? clean : "file://\(clean)"
        if let existing = projects.first(where: { $0.path == clean || $0.workspaceUri == uri }) {
            return [
                "ok": true,
                "alreadyExists": true,
                "project": [
                    "id": existing.id,
                    "name": existing.name,
                    "uri": existing.workspaceUri,
                    "path": existing.path,
                    "isWorkspace": existing.isWorkspace,
                    "sessionCount": 0,
                    "lastActive": Self.iso(Date())
                ]
            ]
        }
        nextIdCounter += 1
        let id = "demo-proj-\(nextIdCounter)"
        let resolvedName = (name?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 }
            ?? URL(fileURLWithPath: clean).lastPathComponent
        let newProj = Project(id: id, name: resolvedName, alias: nil, workspaceUri: uri, path: clean, isWorkspace: true)
        projects.insert(newProj, at: 0)
        return [
            "ok": true,
            "alreadyExists": false,
            "project": [
                "id": newProj.id,
                "name": newProj.name,
                "uri": newProj.workspaceUri,
                "path": newProj.path,
                "isWorkspace": newProj.isWorkspace,
                "sessionCount": 0,
                "lastActive": Self.iso(Date())
            ]
        ]
    }

    func listLocalDirs(path: String?) -> [String: Any] {
        lock.lock()
        let existingPaths = Set(projects.map(\.path))
        lock.unlock()
        let home = "/Users/demo"
        let defaultDir = "/Users/demo/Projects"
        let current = (path?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? defaultDir
        let normalized = current == "~" ? home : (current.hasPrefix("~/") ? home + "/" + current.dropFirst(2) : current)
        let parent = (normalized == home || normalized == "/") ? "" : URL(fileURLWithPath: normalized).deletingLastPathComponent().path
        let subEntries: [[String: Any]]
        if normalized == defaultDir {
            let names = ["antigravity-mobile", "multigravity-web", "sandbox"]
            subEntries = names.map { name in
                let full = "\(defaultDir)/\(name)"
                return [
                    "name": name,
                    "path": full,
                    "isGitRepo": name != "sandbox",
                    "isProject": existingPaths.contains(full),
                    "isHidden": false
                ]
            }
        } else if normalized == home {
            subEntries = ["Projects", "Websites", "Desktop"].map { name in
                let full = "\(home)/\(name)"
                return [
                    "name": name,
                    "path": full,
                    "isGitRepo": false,
                    "isProject": existingPaths.contains(full),
                    "isHidden": false
                ]
            }
        } else {
            subEntries = []
        }
        let display = normalized == home ? "~" : normalized.replacingOccurrences(of: home, with: "~")
        return [
            "ok": true,
            "platform": "darwin",
            "homePath": home,
            "defaultDir": defaultDir,
            "currentPath": normalized,
            "currentDisplay": display,
            "parentPath": parent,
            "canGoUp": !parent.isEmpty,
            "recommendedDirs": [
                ["path": defaultDir, "name": "Projects", "displayPath": "~/Projects", "projectCount": existingPaths.count, "isDefault": true, "exists": true],
                ["path": "/Users/demo/Websites", "name": "Websites", "displayPath": "~/Websites", "projectCount": 1, "isDefault": false, "exists": true],
                ["path": home, "name": Self.t("主目录 (~)", "主目錄 (~)", "Home (~)", "ホーム (~)", "Ana Dizin (~)", vi: "Thư mục gốc (~)", ko: "홈 (~)", ptBR: "Início (~)", ru: "Домашняя (~)", es: "Inicio (~)", de: "Home (~)", fr: "Accueil (~)", id: "Beranda (~)", th: "หน้าแรก (~)", it: "Home (~)", pl: "Katalog domowy (~)", ar: "المجلد الرئيسي (~)", uk: "Домашня (~)", he: "תיקיית הבית (~)", ms: "Utama (~)"), "displayPath": "~", "projectCount": 0, "isDefault": false, "exists": true]
            ],
            "entries": subEntries
        ]
    }

    func createLocalDir(parentPath: String?, name: String?, path: String?) -> [String: Any] {
        let target: String
        if let p = path?.trimmingCharacters(in: .whitespacesAndNewlines), !p.isEmpty {
            target = p.hasPrefix("~/") ? "/Users/demo/" + p.dropFirst(2) : p
        } else {
            let parent = (parentPath?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? "/Users/demo/Projects"
            let folder = (name?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? "new-folder"
            target = parent.hasSuffix("/") ? "\(parent)\(folder)" : "\(parent)/\(folder)"
        }
        return [
            "ok": true,
            "path": target,
            "name": URL(fileURLWithPath: target).lastPathComponent,
            "displayPath": target.replacingOccurrences(of: "/Users/demo", with: "~"),
            "alreadyExists": false
        ]
    }

    func cloneGitHubRepo(repoSlug: String, parentDir: String?, folderName: String?) -> [String: Any] {
        let cleaned = repoSlug
            .trimmingCharacters(in: .whitespacesAndNewlines)
            .replacingOccurrences(of: "https://github.com/", with: "")
            .replacingOccurrences(of: "git@github.com:", with: "")
            .replacingOccurrences(of: ".git", with: "")
        let repo = (folderName?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 }
            ?? cleaned.split(separator: "/").last.map(String.init)
            ?? "cloned-repo"
        let parent = (parentDir?.trimmingCharacters(in: .whitespacesAndNewlines)).flatMap { $0.isEmpty ? nil : $0 } ?? "/Users/demo/Projects"
        let target = parent.hasSuffix("/") ? "\(parent)\(repo)" : "\(parent)/\(repo)"
        let created = createProject(path: target, name: repo)
        return [
            "ok": true,
            "async": false,
            "repoSlug": cleaned,
            "status": "done",
            "phase": "done",
            "progress": 100,
            "message": Self.t(
                "克隆完成，已加入 Antigravity 项目列表",
                "複製完成，已加入 Antigravity 專案列表",
                "Clone complete and added to Antigravity projects",
                "クローンが完了し、Antigravity プロジェクト一覧に追加しました",
                "Klonlama tamamlandı ve Antigravity projelerine eklendi",
                vi: "Đã clone xong và thêm vào danh sách dự án Antigravity",
                ko: "클론이 완료되어 Antigravity 프로젝트 목록에 추가되었습니다",
                ptBR: "Clone concluído e adicionado aos projetos do Antigravity",
                ru: "Клонировано и добавлено в проекты Antigravity",
                es: "Clonado y añadido a los proyectos de Antigravity",
                de: "Geklont und zu Antigravity-Projekten hinzugefügt",
                fr: "Cloné et ajouté aux projets Antigravity",
                id: "Berhasil dikloning dan ditambahkan ke proyek Antigravity",
                th: "โคลนสำเร็จและเพิ่มในโปรเจกต์ Antigravity แล้ว",
                it: "Clonato e aggiunto ai progetti Antigravity",
                pl: "Sklonowano i dodano do projektów Antigravity",
                ar: "تم الاستنساخ والإضافة إلى مشاريع Antigravity", uk: "Успішно клоновано та додано до проєктів Antigravity", he: "שוכפל בהצלחה ונוסף לפרויקטים של Antigravity", ms: "Berjaya diklon dan ditambahkan ke projek Antigravity"
            ),
            "targetPath": target,
            "path": target,
            "folderUri": "file://\(target)",
            "project": created["project"] as Any,
            "alreadyExists": created["alreadyExists"] as Any
        ]
    }

    func statusPayload() -> [String: Any] {
        lock.lock()
        let first = conversations.first(where: { !$0.isSubagent })
        lock.unlock()
        var payload: [String: Any] = [
            "status": "connected",
            "os": "darwin",
            "platform": Self.t("macOS (Apple M4 Max · 演示网关)", "macOS (Apple M4 Max · 展示閘道)", "macOS (Apple M4 Max · Demo Gateway)", "macOS (Apple M4 Max · デモゲートウェイ)", "macOS (Apple M4 Max · Demo Gateway)", vi: "macOS (Apple M4 Max · Gateway Demo)", ko: "macOS (Apple M4 Max · 데모 게이트웨이)", ptBR: "macOS (Apple M4 Max · Gateway Demo)", ru: "macOS (Apple M4 Max · Демо-шлюз)", es: "macOS (Apple M4 Max · Gateway Demo)", de: "macOS (Apple M4 Max · Demo-Gateway)", fr: "macOS (Apple M4 Max · Passerelle Démo)", id: "macOS (Apple M4 Max · Gateway Demo)", th: "macOS (Apple M4 Max · เกตเวย์เดโม)", it: "macOS (Apple M4 Max · Gateway Demo)", pl: "macOS (Apple M4 Max · Gateway Demo)", ar: "macOS (Apple M4 Max · بوابة تجريبية)", uk: "macOS (Apple M4 Max · Демо-шлюз)", he: "macOS (Apple M4 Max · Demo Gateway)", ms: "macOS (Apple M4 Max · Gateway Demo)"),
            "usedInterface": "DemoLoopback",
            "connectionDescription": Self.t("本机演示模拟网关", "本機展示模擬閘道", "Local On-Device Demo Gateway", "ローカルデモ模擬ゲートウェイ", "Yerel Cihaz İçi Demo Gateway", vi: "Gateway demo mô phỏng trên thiết bị", ko: "로컬 온디바이스 데모 게이트웨이", ptBR: "Gateway de demonstração local no dispositivo", ru: "Локальный демо-шлюз на устройстве", es: "Gateway de demostración local en el dispositivo", de: "Lokales Demo-Gateway auf dem Gerät", fr: "Passerelle de démonstration locale sur l'appareil", id: "Gateway demo lokal di perangkat", th: "เกตเวย์จำลองในเครื่อง (โหมดเดโม)", it: "Gateway locale di Demo Mode sul dispositivo", pl: "Lokalny Gateway Demo Mode na urządzeniu", ar: "بوابة Demo Mode المحلية على الجهاز", uk: "Локальний демо-шлюз на пристрої", he: "Demo Gateway מקומי על המכשיר", ms: "Gateway Demo tempatan pada peranti"),
            "upstream": [
                "pid": 8341,
                "port": 65020,
                "is_healthy": true,
                "version": "2.36.0"
            ],
            "compat": [
                "version": "2.36.0",
                "checked": true,
                "coreOk": true,
                "unavailable": [],
                "missingRpcs": []
            ]
        ]
        if let first {
            payload["unified_cursor"] = [
                "cascade_id": first.id,
                "title": first.title,
                "source": "desktop",
                "updated_at": Self.iso(first.lastModified),
                "is_sticky": false,
                "time_skew_ms": 0
            ]
        }
        return payload
    }

    func modelsPayload() -> Data {
        let options: [ModelOption] = [
            // Gemini 4 Neon (current flagship)
            ModelOption(id: "gemini-4-neon-xhigh", name: "Gemini 4 Neon (XHigh)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M535", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-neon-high", name: "Gemini 4 Neon (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M532", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-neon-medium", name: "Gemini 4 Neon (Medium)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M533", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-neon-low", name: "Gemini 4 Neon (Low)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M534", supportsImages: true, thinking: true, tag: "New"),
            // Gemini 4 Carbon
            ModelOption(id: "gemini-4-carbon-high", name: "Gemini 4 Carbon (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M427", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-carbon-medium", name: "Gemini 4 Carbon (Medium)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M437", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-carbon-low", name: "Gemini 4 Carbon (Low)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M438", supportsImages: true, thinking: true, tag: "New"),
            // Gemini 4 Argon (independent quota pool)
            ModelOption(id: "gemini-4-argon-high", name: "Gemini 4 Argon (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M417", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-argon-medium", name: "Gemini 4 Argon (Medium)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M418", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-argon-low", name: "Gemini 4 Argon (Low)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M419", supportsImages: true, thinking: true, tag: "New"),
            // Gemini 4 Hydrogen (fast worker / coding)
            ModelOption(id: "gemini-4-hydrogen-xhigh", name: "Gemini 4 Hydrogen (XHigh)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M528", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-hydrogen-high", name: "Gemini 4 Hydrogen (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M525", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-hydrogen-medium", name: "Gemini 4 Hydrogen (Medium)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M526", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-4-hydrogen-low", name: "Gemini 4 Hydrogen (Low)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M527", supportsImages: true, thinking: true, tag: "New"),
            // Gemini 3.8 Flash
            ModelOption(id: "gemini-3.8-flash-high", name: "Gemini 3.8 Flash (High)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M318", supportsImages: true, thinking: true, tag: nil),
            ModelOption(id: "gemini-3.8-flash-medium", name: "Gemini 3.8 Flash (Medium)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M319", supportsImages: true, thinking: true, tag: nil),
            ModelOption(id: "gemini-3.8-flash-low", name: "Gemini 3.8 Flash (Low)", provider: "gemini", enum: "MODEL_PLACEHOLDER_M320", supportsImages: true, thinking: true, tag: nil),
            // Claude 5.5
            ModelOption(id: "claude-opus-5-5-high", name: "Claude Opus 5.5 (High)", provider: "claude", enum: "MODEL_PLACEHOLDER_M402", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "claude-opus-5-5-medium", name: "Claude Opus 5.5 (Medium)", provider: "claude", enum: "MODEL_PLACEHOLDER_M401", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "claude-opus-5-5-low", name: "Claude Opus 5.5 (Low)", provider: "claude", enum: "MODEL_PLACEHOLDER_M400", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "claude-sonnet-5-5-high", name: "Claude Sonnet 5.5 (High)", provider: "claude", enum: "MODEL_PLACEHOLDER_M405", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "claude-sonnet-5-5-medium", name: "Claude Sonnet 5.5 (Medium)", provider: "claude", enum: "MODEL_PLACEHOLDER_M404", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "claude-sonnet-5-5-low", name: "Claude Sonnet 5.5 (Low)", provider: "claude", enum: "MODEL_PLACEHOLDER_M403", supportsImages: true, thinking: true, tag: "New"),
            // Orchestrator
            ModelOption(id: "gemini-pro-orchestrator-neon", name: "Orchestrator (Neon)", provider: "orchestrator", enum: "MODEL_PLACEHOLDER_M537", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-pro-orchestrator", name: "Orchestrator (Carbon)", provider: "orchestrator", enum: "MODEL_PLACEHOLDER_M667", supportsImages: true, thinking: true, tag: "New"),
            ModelOption(id: "gemini-pro-orchestrator-argon", name: "Orchestrator (Argon)", provider: "orchestrator", enum: "MODEL_PLACEHOLDER_M681", supportsImages: true, thinking: true, tag: "New")
        ]
        lock.lock()
        let activeEmail = currentDemoAccountEmailLocked()
        let prefsResp = resolveDemoModelPreferencesLocked(accountEmail: activeEmail)
        lock.unlock()
        let response = ModelsResponse(
            models: options,
            defaults: [
                "gemini": "gemini-4-neon-high",
                "claude": "claude-opus-5-5-high",
                "orchestrator": "gemini-pro-orchestrator-neon"
            ],
            live: true,
            accountEmail: activeEmail.isEmpty ? nil : activeEmail,
            modelPreferences: prefsResp
        )
        return (try? JSONEncoder().encode(response)) ?? Data("{\"models\":[],\"defaults\":{},\"live\":true}".utf8)
    }

    func slashCommandsPayload() -> [String: Any] {
        let commands: [[String: Any]] = [
            ["name": "compact", "title": Self.t("压缩上下文", "壓縮上下文", "Compact Context", "コンテキスト圧縮", "Bağlamı Sıkıştır", vi: "Nén ngữ cảnh", ko: "컨텍스트 압축", ptBR: "Compactar Contexto", ru: "Сжать контекст", es: "Compactar contexto", de: "Kontext komprimieren", fr: "Compacter le contexte", id: "Padatkan Konteks", th: "บีบอัดบริบท", it: "Compatta contesto", pl: "Kompresuj kontekst", ar: "ضغط السياق", uk: "Стиснути контекст", he: "דחיסת הקשר", ms: "Padatkan Konteks"), "description": Self.t("提炼当前对话关键事实并大幅释放上下文窗口占用", "提煉目前對話關鍵事實並大幅釋放上下文視窗佔用", "Summarize key facts and free context window capacity", "現在の会話の要点を抽出しコンテキスト枠を大きく解放", "Temel bilgileri özetleyip bağlam penceresinde yer açar", vi: "Tóm tắt ý chính và giải phóng dung lượng cửa sổ ngữ cảnh", ko: "핵심 사실을 요약하고 컨텍스트 창 용량을 확보해요", ptBR: "Resume os fatos principais e libera a janela de contexto", ru: "Суммирует ключевые факты и освобождает окно контекста", es: "Resume hechos clave y libera capacidad del contexto", de: "Fasst Kernfakten zusammen und gibt Kontextfenster frei", fr: "Résume les faits clés et libère la fenêtre de contexte", id: "Ringkas fakta utama dan bebaskan ruang jendela konteks", th: "สรุปสาระสำคัญและคืนพื้นที่หน้าต่างบริบท", it: "Riassume i fatti chiave e libera la finestra di contesto", pl: "Podsumowuje kluczowe fakty i zwalnia okno kontekstu", ar: "يلخّص الحقائق الأساسية ويحرر سعة نافذة السياق", uk: "Узагальнює ключові факти й звільняє вікно контексту", he: "מסכם עובדות מפתח ומפנה מקום בחלון ההקשר", ms: "Merumuskan fakta utama dan membebaskan ruang tetingkap konteks"), "icon": "collapse_all", "kind": "system"],
            ["name": "plan", "title": Self.t("制定实施计划", "制定實施計畫", "Create Plan", "実装計画の作成", "Uygulama Planı Oluştur", vi: "Lập kế hoạch", ko: "구현 계획 작성", ptBR: "Criar Plano", ru: "Создать план", es: "Crear plan", de: "Plan erstellen", fr: "Créer un plan", id: "Buat Rencana", th: "วางแผนการทำงาน", it: "Crea piano", pl: "Utwórz plan", ar: "إنشاء خطة", uk: "Створити план", he: "יצירת תוכנית", ms: "Cipta Pelan"), "description": Self.t("先拆解架构、关键路径与风险，确认后再动手改代码", "先拆解架構、關鍵路徑與風險，確認後再動手改程式碼", "Break down architecture, milestones, and risks before coding", "実装前に構成・マイルストーン・リスクを整理して合意形成", "Kodlamadan önce mimariyi, aşamaları ve riskleri planlar", vi: "Phân tích kiến trúc, mốc công việc và rủi ro trước khi viết mã", ko: "코딩 전 아키텍처, 마일스톤 및 리스크를 먼저 정리해요", ptBR: "Detalha arquitetura, etapas e riscos antes de codificar", ru: "Разбирает архитектуру, этапы и риски до написания кода", es: "Desglosa arquitectura, hitos y riesgos antes de programar", de: "Gliedert Architektur, Meilensteine und Risiken vor dem Coden", fr: "Détaille l'architecture, les étapes et les risques avant de coder", id: "Uraikan arsitektur, tahapan, dan risiko sebelum mulai coding", th: "แยกโครงสร้าง ขั้นตอน และความเสี่ยงให้ชัดเจนก่อนแก้โค้ด", it: "Suddivide architettura, tappe e rischi prima di scrivere codice", pl: "Rozpisuje architekturę, etapy i ryzyka przed kodowaniem", ar: "يحلّل البنية والمراحل والمخاطر قبل كتابة الكود", uk: "Розбирає архітектуру, етапи й ризики перед кодуванням", he: "מפרק ארכיטקטורה, אבני דרך וסיכונים לפני כתיבת קוד", ms: "Menghuraikan seni bina, pencapaian dan risiko sebelum mengekod"), "icon": "ballot", "kind": "system"],
            ["name": "grill-me", "title": Self.t("深度追问对齐", "深度追問對齊", "Deep Clarify", "深掘りヒアリング", "Derinlemesine Netleştir", vi: "Hỏi đáp làm rõ", ko: "심층 질문 정렬", ptBR: "Esclarecer Detalhes", ru: "Глубокое уточнение", es: "Aclarar detalles", de: "Tiefgehend klären", fr: "Clarification poussée", id: "Klarifikasi Mendalam", th: "ซักถามเจาะลึก", it: "Chiarimento approfondito", pl: "Dokładne doprecyzowanie", ar: "توضيح معمّق", uk: "Глибоке уточнення", he: "בירור מעמיק", ms: "Penjelasan Mendalam"), "description": Self.t("通过多轮聚焦提问暴露隐含前提并消除设计歧义", "透過多輪聚焦提問暴露隱含前提並消除設計歧义", "Ask focused follow-up questions to resolve design ambiguity", "集中的な質問で暗黙の前提を洗い出し設計の曖昧さを解消", "Odaklı takip soruları sorarak tasarım belirsizliklerini giderir", vi: "Đặt các câu hỏi trọng tâm để làm rõ giả định và tránh mơ hồ", ko: "집중 질의로 숨은 전제를 드러내고 설계 모호성을 해소해요", ptBR: "Faz perguntas diretas para eliminar ambiguidades de design", ru: "Задаёт уточняющие вопросы для устранения неясностей", es: "Hace preguntas concretas para resolver ambigüedades", de: "Stellt gezielte Rückfragen, um Unklarheiten zu lösen", fr: "Pose des questions ciblées pour lever toute ambiguïté de conception", id: "Ajukan pertanyaan terarah untuk menghilangkan ambiguitas desain", th: "ตั้งคำถามตรงจุดเพื่อคลี่คลายสมมติฐานและความคลุมเครือ", it: "Pone domande mirate per risolvere ambiguità di progettazione", pl: "Zadaje celne pytania, by usunąć niejasności projektowe", ar: "يطرح أسئلة مركّزة لكشف الافتراضات وإزالة غموض التصميم", uk: "Ставить влучні запитання для усунення неясностей дизайну", he: "שואל שאלות ממוקדות להסרת אי-בהירות בתכנון", ms: "Mengemukakan soalan berfokus untuk menyelesaikan kekaburan reka bentuk"), "icon": "forum", "kind": "system"],
            ["name": "workflow", "title": Self.t("动态多智能体工作流", "動態多代理工作流", "Multi-Agent Workflow", "マルチエージェントワークフロー", "Çoklu Agent İş Akışı", vi: "Quy trình đa Agent", ko: "멀티 에이전트 워크플로", ptBR: "Fluxo Multiagente", ru: "Мультиагентный поток", es: "Flujo multiagente", de: "Multi-Agent-Workflow", fr: "Workflow multi-agents", id: "Workflow Multi-Agent", th: "Workflow หลายเอเจนต์", it: "Workflow multi-agente", pl: "Wieloagentowy Workflow", ar: "Workflow متعدد الوكلاء", uk: "Мультиагентний Workflow", he: "Workflow מרובה סוכנים", ms: "Workflow Berbilang Ejen"), "description": Self.t("编写并执行 Python 并发/流水线编排工作流脚本", "編寫並執行 Python 並行/管線編排工作流腳本", "Write and run a concurrent/pipelined multi-agent Python workflow", "並列・パイプライン構成の Python ワークフローを作成・実行", "Paralel veya ardışık çoklu agent Python iş akışı yazıp çalıştırır", vi: "Viết và chạy kịch bản Python điều phối nhiều Agent song song", ko: "병렬·파이프라인 다중 에이전트 Python 워크플로를 작성·실행해요", ptBR: "Cria e executa fluxos Python paralelos ou em pipeline multiagente", ru: "Пишет и запускает параллельные Python-воркфлоу агентов", es: "Crea y ejecuta flujos Python paralelos o en pipeline", de: "Erstellt und startet parallele Python-Agent-Workflows", fr: "Écrit et exécute un workflow Python multi-agents parallèle ou en pipeline", id: "Tulis dan jalankan workflow Python multi-agent paralel atau pipeline", th: "เขียนและรันสคริปต์ Python จัดการหลายเอเจนต์แบบขนานหรือไปป์ไลน์", it: "Scrive ed esegue un Workflow Python multi-agente parallelo o in pipeline", pl: "Tworzy i uruchamia równoległy lub potokowy Workflow Pythona dla wielu agentów", ar: "يكتب ويشغّل Workflow بلغة Python لعدة وكلاء بالتوازي أو بالتتابع", uk: "Пише й запускає паралельний або конвеєрний Python Workflow", he: "כותב ומריץ Workflow ב-Python למספר סוכנים במקביל או בשרשרת", ms: "Menulis dan menjalankan Workflow Python berbilang ejen secara selari atau berperingkat"), "icon": "graph_2", "kind": "system"],
            ["name": "teamwork", "title": Self.t("蜂群协同攻坚", "蜂群協同攻堅", "Swarm Teamwork", "スウォーム協調開発", "Swarm Ekip Çalışması", vi: "Hợp tác Swarm", ko: "Swarm 팀 협업", ptBR: "Trabalho em Swarm", ru: "Команда Swarm", es: "Trabajo en Swarm", de: "Swarm-Teamwork", fr: "Travail en Swarm", id: "Kolaborasi Swarm", th: "ทำงานร่วมกันแบบ Swarm", it: "Collaborazione Swarm", pl: "Praca zespołowa Swarm", ar: "تعاون Swarm", uk: "Командна робота Swarm", he: "שיתוף פעולה ב-Swarm", ms: "Kerjasama Swarm"), "description": Self.t("组建多角色 Swarm Agent 协作板并发推进大型任务", "組建多角色 Swarm Agent 協作板並行推進大型任務", "Coordinate multiple Swarm agents via a shared board", "共有ボード上で複数 Swarm エージェントを並列連携", "Paylaşımlı pano üzerinden birden fazla Swarm agent'ını koordine eder", vi: "Phối hợp nhiều Agent Swarm qua bảng tin chung cho tác vụ lớn", ko: "공유 보드를 통해 여러 Swarm 에이전트를 병렬 조율해요", ptBR: "Coordena vários agentes Swarm em um painel compartilhado", ru: "Координирует нескольких агентов Swarm на общей доске", es: "Coordina varios agentes Swarm en un tablero compartido", de: "Koordiniert mehrere Swarm-Agenten über ein gemeinsames Board", fr: "Coordonne plusieurs agents Swarm sur un tableau partagé", id: "Koordinasikan banyak agent Swarm melalui papan bersama", th: "ประสานงานหลายเอเจนต์ Swarm ผ่านบอร์ดข้อความร่วมกัน", it: "Coordina più agenti Swarm tramite una bacheca condivisa", pl: "Koordynuje wielu agentów Swarm na wspólnej tablicy", ar: "ينسّق عدة وكلاء Swarm عبر لوحة رسائل مشتركة", uk: "Координує кількох агентів Swarm на спільній дошці", he: "מתאם מספר סוכני Swarm דרך לוח הודעות משותף", ms: "Menyelaras beberapa ejen Swarm melalui papan bersama"), "icon": "graph_2", "kind": "system"],
            ["name": "goal", "title": Self.t("长程目标模式", "長程目標模式", "Goal Mode", "自律ゴールモード", "Hedef Modu", vi: "Chế độ Mục tiêu", ko: "목표 달성 모드", ptBR: "Modo Objetivo", ru: "Режим цели", es: "Modo objetivo", de: "Zielmodus", fr: "Mode Objectif", id: "Mode Target", th: "โหมดเป้าหมาย", it: "Modalità Obiettivo", pl: "Tryb celu", ar: "وضع الهدف", uk: "Режим мети", he: "מצב יעד", ms: "Mod Matlamat"), "description": Self.t("持续自主验证与迭代直至完全达成验收目标", "持續自主驗證與迭代直至完全達成驗收目標", "Iterate and self-verify autonomously until acceptance criteria pass", "受け入れ基準を満たすまで自律的に検証と反復を継続", "Kabul kriterleri sağlanana kadar otonom şekilde yineleyip doğrular", vi: "Tự động lặp lại và kiểm chứng đến khi đạt đủ tiêu chí nghiệm thu", ko: "완료 기준을 통과할 때까지 자율적으로 반복·검증해요", ptBR: "Itera e valida de forma autônoma até cumprir todos os critérios", ru: "Итерирует и проверяет себя автономно до выполнения цели", es: "Itera y se autoverifica hasta cumplir todos los criterios", de: "Iteriert und prüft autonom, bis alle Kriterien erfüllt sind", fr: "Itère et s'auto-vérifie jusqu'à remplir tous les critères", id: "Iterasi dan verifikasi mandiri hingga semua kriteria terpenuhi", th: "วนซ้ำและตรวจสอบตัวเองอัตโนมัติจนบรรลุเกณฑ์ครบถ้วน", it: "Itera e si auto-verifica in autonomia finché tutti i criteri sono superati", pl: "Iteruje i samodzielnie weryfikuje postęp do spełnienia wszystkich kryteriów", ar: "يكرّر ويتحقق ذاتيًا حتى استيفاء جميع معايير القبول", uk: "Ітерує та перевіряє себе автономно до досягнення всіх критеріїв", he: "מבצע איטרציות ואימות עצמי עד שכל קריטריוני הקבלה עוברים", ms: "Mengulang dan mengesahkan sendiri secara autonomi hingga semua kriteria dipenuhi"), "icon": "timer", "kind": "system"],
            ["name": "boost", "title": Self.t("深度思考强化", "深度思考強化", "Deep Reasoning", "ディープ推論強化", "Derin Akıl Yürütme", vi: "Suy luận chuyên sâu", ko: "심층 추론 강화", ptBR: "Raciocínio Profundo", ru: "Глубокий анализ", es: "Razonamiento profundo", de: "Tiefes Denken", fr: "Raisonnement profond", id: "Penalaran Mendalam", th: "การวิเคราะห์เชิงลึก", it: "Ragionamento profondo", pl: "Głębokie rozumowanie", ar: "تفكير معمّق", uk: "Глибоке міркування", he: "חשיבה מעמיקה", ms: "Penaakulan Mendalam"), "description": Self.t("调用多视角严格验证与高算力推理链路", "呼叫多視角嚴格驗證與高算力推理鏈路", "Enable multi-perspective reasoning and rigorous verification", "多角的な検証と高精度推論パスを有効化", "Çok açılı akıl yürütme ve titiz doğrulama sürecini etkinleştirir", vi: "Bật suy luận đa góc nhìn và kiểm chứng nghiêm ngặt", ko: "다각도 추론과 엄격한 검증 경로를 활성화해요", ptBR: "Ativa raciocínio multiperspectiva e verificação rigorosa", ru: "Включает многосторонний анализ и строгую проверку", es: "Activa razonamiento multiperspectiva y verificación rigurosa", de: "Aktiviert mehrperspektivisches Denken und strenge Prüfung", fr: "Active le raisonnement multi-angles et une vérification rigoureuse", id: "Aktifkan penalaran multi-sudut pandang dan verifikasi ketat", th: "เปิดใช้การวิเคราะห์หลายมุมมองและตรวจสอบอย่างเข้มงวด", it: "Attiva il ragionamento multi-prospettiva e la verifica rigorosa", pl: "Włącza wieloperspektywiczne rozumowanie i rygorystyczną weryfikację", ar: "يفعّل التفكير متعدد الزوايا والتحقق الصارم", uk: "Вмикає різнобічний аналіз і ретельну перевірку", he: "מפעיל ניתוח רב-זוויתי ואימות קפדני", ms: "Mengaktifkan penaakulan pelbagai sudut dan pengesahan ketat"), "icon": "bolt", "kind": "system"],
            ["name": "schedule", "title": Self.t("定时自动化", "排程自動化", "Schedule Automation", "スケジュール自動化", "Otomasyon Planla", vi: "Lên lịch tự động", ko: "예약 자동화", ptBR: "Agendar Automação", ru: "Расписание", es: "Programar automatización", de: "Automatisierung planen", fr: "Automatisation planifiée", id: "Jadwalkan Otomasi", th: "ตั้งเวลาอัตโนมัติ", it: "Pianifica automazione", pl: "Zaplanuj automatyzację", ar: "جدولة الأتمتة", uk: "Запланувати автоматизацію", he: "תזמון אוטומציה", ms: "Jadualkan Automasi"), "description": Self.t("创建 Cron 定时巡检或延时唤醒触发器", "建立 Cron 排程巡檢或延時喚醒觸發器", "Create a recurring cron job or delayed timer trigger", "定期実行 Cron または遅延タイマーのトリガーを作成", "Yinelenen cron görevi veya gecikmeli zamanlayıcı tetikleyici oluşturur", vi: "Tạo tác vụ Cron định kỳ hoặc bộ hẹn giờ kích hoạt", ko: "반복 Cron 작업이나 지연 타이머 트리거를 생성해요", ptBR: "Cria uma tarefa cron recorrente ou gatilho temporizado", ru: "Создаёт регулярную задачу cron или отложенный таймер", es: "Crea una tarea cron recurrente o un temporizador", de: "Erstellt einen wiederkehrenden Cronjob oder Timer", fr: "Crée une tâche Cron récurrente ou un déclencheur temporisé", id: "Buat tugas Cron berulang atau pemicu timer tunda", th: "สร้างงาน Cron แบบประจำหรือตัวตั้งเวลาปลุก", it: "Crea un job Cron ricorrente o un trigger con timer ritardato", pl: "Tworzy cykliczne zadanie Cron lub opóźniony wyzwalacz czasowy", ar: "ينشئ مهمة Cron متكررة أو مؤقّت تنبيه مؤجّل", uk: "Створює регулярне завдання Cron або відкладений таймер", he: "יוצר משימת Cron חוזרת או טיימר מושהה", ms: "Mencipta tugasan Cron berulang atau pencetus pemasa tertunda"), "icon": "schedule", "kind": "system"],
            ["name": "btw", "title": Self.t("旁路提问", "旁路提問", "Side Question", "サイド質問", "Yan Soru", vi: "Hỏi nhanh bên lề", ko: "사이드 질문", ptBR: "Pergunta Paralela", ru: "Побочный вопрос", es: "Pregunta paralela", de: "Nebenfrage", fr: "Question rapide", id: "Pertanyaan Sampingan", th: "ถามแทรกด่วน", it: "Domanda rapida", pl: "Pytanie poboczne", ar: "سؤال جانبي", uk: "Побічне запитання", he: "שאלת צד", ms: "Soalan Sampingan"), "description": Self.t("不打断主线上下文的轻量临时提问", "不中斷主線上下文的輕量臨時提問", "Ask a lightweight side question without altering main context", "メインの文脈を崩さず軽い確認質問を投げる", "Ana bağlamı bozmadan hızlı bir yan soru sorar", vi: "Đặt câu hỏi nhanh mà không ảnh hưởng ngữ cảnh chính", ko: "메인 컨텍스트를 방해하지 않고 가볍게 질문해요", ptBR: "Faz uma pergunta rápida sem alterar o contexto principal", ru: "Быстрый вопрос без изменения основного контекста", es: "Pregunta rápida sin alterar el contexto principal", de: "Kurze Nebenfrage ohne den Hauptkontext zu stören", fr: "Pose une question ponctuelle sans perturber le contexte principal", id: "Ajukan pertanyaan singkat tanpa mengubah konteks utama", th: "ถามคำถามสั้นๆ โดยไม่รบกวนบริบทหลัก", it: "Pone una domanda rapida senza alterare il contesto principale", pl: "Zadaje szybkie pytanie bez naruszania głównego kontekstu", ar: "يطرح سؤالًا سريعًا دون تعديل السياق الرئيسي", uk: "Ставить швидке запитання без зміни основного контексту", he: "שואל שאלה מהירה מבלי לשנות את ההקשר הראשי", ms: "Mengajukan soalan pantas tanpa mengubah konteks utama"), "icon": "chat_add_on", "kind": "system"],
            ["name": "chart-generator", "title": "chart-generator", "description": Self.t("自动化图表生成与多维度可视化分析", "自動化圖表產生與多維度視覺化分析", "Automated data visualization and chart generation", "データ可視化とインタラクティブグラフの自動生成", "Otomatik veri görselleştirme ve grafik oluşturma"), "icon": "code_blocks", "kind": "skill"],
            ["name": "sql-inspector", "title": "sql-inspector", "description": Self.t("SQL 查询调优与执行计划诊断", "SQL 查詢調校與執行計畫診斷", "SQL query tuning and execution-plan diagnostics", "SQL クエリ最適化と実行計画の診断", "SQL sorgu iyileştirme ve yürütme planı tanılama"), "icon": "code_blocks", "kind": "skill"],
            ["name": "swift-concurrency-audit", "title": "swift-concurrency-audit", "description": Self.t("Swift 6 并发模型与 Actor 隔离静态审查", "Swift 6 並行模型與 Actor 隔離靜態審查", "Swift 6 concurrency and actor-isolation static audit", "Swift 6 並行処理モデルと Actor 分離の静的監査", "Swift 6 eşzamanlılık ve Actor izolasyonu statik denetimi"), "icon": "lightbulb_2", "kind": "skill"],
            ["name": "swift-refactor", "title": "swift-refactor", "description": Self.t("SwiftUI / Swift 并发与视图拆分重构指南", "SwiftUI / Swift 並行與視圖拆分重構指南", "SwiftUI view decomposition and concurrency refactoring guide", "SwiftUI ビュー分割と並行処理リファクタリング指針", "SwiftUI görünüm ayrıştırma ve eşzamanlılık yeniden düzenleme rehberi"), "icon": "code", "kind": "skill"]
        ]
        return ["commands": commands]
    }

    func messagesPayload(cascadeId: String, limit: Int, offset: Int?) -> [String: Any]? {
        lock.lock()
        defer { lock.unlock() }
        guard let c = conversations.first(where: { $0.id == cascadeId }) else { return nil }
        let total = c.messages.count
        let clampedLimit = max(1, limit)
        let end = min(total, offset ?? total)
        let start = max(0, end - clampedLimit)
        let slice = Array(c.messages[start..<end])
        let toolCount = c.messages.reduce(0) { $0 + ($1.toolCount ?? 0) }

        // Build full-session TurnOutline aligned with live Antigravity gateway (4cf30438)
        var turnOutline: [[String: Any]] = []
        var turnIdx = 0
        var i = 0
        while i < c.messages.count {
            let msg = c.messages[i]
            if msg.type == "user" || turnOutline.isEmpty {
                turnIdx += 1
                var endIdx = i + 1
                while endIdx < c.messages.count && c.messages[endIdx].type != "user" {
                    endIdx += 1
                }
                let turnSlice = c.messages[i..<endIdx]
                let turnTools = turnSlice.reduce(0) { $0 + ($1.toolCount ?? 0) }
                let turnArtifacts = turnSlice.flatMap { $0.artifacts ?? [] }
                let turnHasError = turnSlice.contains { $0.type == "error" }
                let turnModel = turnSlice.last(where: { $0.modelName != nil })?.modelName ?? c.modelName
                let rawPrompt = msg.text.replacingOccurrences(of: "\n", with: " ").trimmingCharacters(in: .whitespacesAndNewlines)
                let summary = rawPrompt.count > 48 ? String(rawPrompt.prefix(48)) + "…" : rawPrompt
                var item: [String: Any] = [
                    "turnIndex": turnIdx,
                    "firstMessageId": msg.id,
                    "messageOffset": i,
                    "messageCount": endIdx - i,
                    "startStepIndex": msg.stepIndex,
                    "endStepIndex": turnSlice.last?.stepIndex ?? msg.stepIndex,
                    "promptSummary": summary,
                    "totalTools": turnTools,
                    "hasError": turnHasError,
                    "modelName": turnModel
                ]
                if !turnArtifacts.isEmpty { item["artifacts"] = turnArtifacts }
                if let ts = msg.timestamp { item["timestamp"] = ts }
                turnOutline.append(item)
                i = endIdx
            } else {
                i += 1
            }
        }

        var payload: [String: Any] = [
            "cascadeId": c.id,
            "title": c.title,
            "status": c.status,
            "duration": c.duration,
            "totalSteps": total,
            "totalTools": toolCount,
            "totalMessages": total,
            "hasMore": start > 0,
            "nextOffset": start,
            "canProceed": c.canProceed,
            "runningTasks": c.runningTasks,
            "queuedMessages": c.queuedMessages,
            "scheduledMessages": scheduledPromptDictsLocked(cascadeId: c.id),
            "activeModel": c.modelId,
            "activeModelName": c.modelName,
            "modelDisplayName": c.modelName,
            "desktopActiveModel": c.modelId,
            "desktopActiveModelName": c.modelName,
            "startedAt": c.startedAt,
            "messages": slice.map { $0.toJSON() },
            "turnOutline": turnOutline
        ]
        if let uri = c.proceedArtifactUri { payload["proceedArtifactUri"] = uri }
        if let pi = c.pendingInteraction { payload["pendingInteraction"] = pi }
        if let cm = c.contextMeter,
           let cmData = try? JSONEncoder().encode(cm),
           let cmObj = try? JSONSerialization.jsonObject(with: cmData) {
            payload["contextMeter"] = cmObj
        }
        if let swarm = c.swarm, let brief = swarm["brief"] {
            payload["swarm"] = brief
        }
        if !c.subagents.isEmpty {
            payload["subagents"] = c.subagents
        }
        if let parentId = c.parentConversationId {
            payload["parentConversationId"] = parentId
        }
        if let role = c.subagentRole {
            payload["subagentRole"] = role
        }
        if let focus = c.activeFocus {
            payload["activeFocus"] = focus
        }
        if let focusStart = c.activeFocusStartedAt {
            payload["activeFocusStartedAt"] = focusStart
        }
        if let plan = c.activePlan {
            payload["activePlan"] = plan
        }
        if c.status == "CASCADE_RUN_STATUS_ERROR", let lastErr = c.messages.last(where: { $0.type == "error" }) {
            payload["hasError"] = true
            payload["errorMessage"] = lastErr.text
        }
        return payload
    }

    func quotasPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        let now = Date()
        let updatedMs = Int64(now.timeIntervalSince1970 * 1000)
        func bucket(_ pct: Double, _ reset: Date, estTotal: Int64? = nil) -> [String: Any] {
            let rounded = (pct * 10.0).rounded() / 10.0
            var d: [String: Any] = [
                "remaining_fraction": rounded / 100.0,
                "remaining_percent": rounded,
                "reset_time": Self.iso(reset),
                "reset_friendly": friendlyCountdown(from: now, to: reset)
            ]
            if let estTotal, estTotal > 0 {
                let estRem = max(Int64(0), Int64((Double(estTotal) * rounded / 100.0).rounded()))
                let estUsed = max(Int64(0), estTotal - estRem)
                d["est_cycle_used_tokens"] = estUsed
                d["est_remaining_tokens"] = estRem
                d["est_total_tokens"] = estTotal
                d["est_reliable"] = true
            }
            return d
        }
        func accountDict(_ acc: QuotaAccount) -> [String: Any] {
            let claude5hReset = now.addingTimeInterval(acc.claude5hOffsetHours * 3600)
            let claudeWeeklyReset = now.addingTimeInterval(acc.claudeWeeklyOffsetDays * 86400)
            let gemini5hReset = now.addingTimeInterval(acc.gemini5hOffsetHours * 3600)
            let geminiWeeklyReset = now.addingTimeInterval(acc.geminiWeeklyOffsetDays * 86400)
            let tierUpper = acc.tier.uppercased()
            let est5h: Int64 = tierUpper == "ULTRA" ? 68_000_000 : 26_000_000
            let estWeekly: Int64 = tierUpper == "ULTRA" ? 420_000_000 : (tierUpper == "PRO" ? 150_000_000 : 24_000_000)

            var d: [String: Any] = [
                "id": acc.id,
                "email": acc.email,
                "name": acc.name,
                "subscription_tier": acc.tier,
                "is_current": acc.id == activeAccountId,
                "updated_at": updatedMs,
                "gemini_weekly": bucket(acc.geminiWeekly, geminiWeeklyReset, estTotal: estWeekly)
            ]
            if tierUpper != "FREE" {
                d["claude_weekly"] = bucket(acc.claudeWeekly, claudeWeeklyReset, estTotal: estWeekly)
                d["claude_5h"] = bucket(acc.claude5h, claude5hReset, estTotal: est5h)
                d["gemini_5h"] = bucket(acc.gemini5h, gemini5hReset, estTotal: est5h)
            }
            if let argon = acc.argon {
                d["gemini_4_argon"] = bucket(argon, gemini5hReset, estTotal: est5h)
            }
            if !acc.bankedResets.isEmpty {
                d["banked_resets"] = acc.bankedResets.map { br -> [String: Any] in
                    var entry: [String: Any] = [
                        "reset_id": br.resetId,
                        "display_label": br.displayLabel,
                        "expire_time": Self.iso(now.addingTimeInterval(br.expireOffsetDays * 86400)),
                        "claimable": br.claimable,
                        "remaining_count": br.remainingCount,
                        "bucket_ids": br.bucketIds
                    ]
                    if let reason = br.ineligibleReason, !reason.isEmpty {
                        entry["ineligible_reason"] = reason
                    }
                    return entry
                }
            }
            return d
        }
        let current = accounts.first { $0.id == activeAccountId } ?? accounts.first
        return [
            "source": "cockpit",
            "cockpit_installed": true,
            "current_account": current.map(accountDict) as Any,
            "accounts": accounts.map(accountDict),
            "updated_at": updatedMs
        ]
    }

    func friendlyCountdown(from now: Date, to target: Date) -> String {
        let secs = Int(target.timeIntervalSince(now))
        if secs <= 0 { return "已就绪" }
        let totalMins = secs / 60
        if totalMins <= 0 { return "<1m" }
        let days = totalMins / (24 * 60)
        let hours = (totalMins % (24 * 60)) / 60
        let mins = totalMins % 60
        var parts: [String] = []
        if days > 0 { parts.append("\(days)d") }
        if hours > 0 { parts.append("\(hours)h") }
        if mins > 0 { parts.append("\(mins)m") }
        return parts.isEmpty ? "<1m" : parts.joined(separator: " ")
    }

    func tokenHistoryPayload() -> Data {
        lock.lock()
        let activeTierUpper = (accounts.first { $0.id == activeAccountId }?.tier ?? "ULTRA").uppercased()
        lock.unlock()

        let cal = Calendar(identifier: .gregorian)
        let today = cal.startOfDay(for: Date())
        let todayComps = cal.dateComponents([.year, .month, .day], from: today)
        let useRolling30d = (todayComps.day ?? 15) < 3
        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.calendar = cal
        df.dateFormat = "yyyy-MM-dd"
        df.timeZone = TimeZone.current

        struct ModelSpec {
            let name: String
            let weight: Double
            let inputPricePerM: Double
            let cachePricePerM: Double
            let outputPricePerM: Double
            let medianTps: Double
            let medianTtftSec: Double
        }

        let specs: [ModelSpec] = [
            ModelSpec(name: "Gemini 4 Neon (High)", weight: 0.35, inputPricePerM: 2.00, cachePricePerM: 0.20, outputPricePerM: 12.0, medianTps: 138.4, medianTtftSec: 3.4),
            ModelSpec(name: "Gemini 4 Carbon (High)", weight: 0.22, inputPricePerM: 2.50, cachePricePerM: 0.25, outputPricePerM: 15.0, medianTps: 112.6, medianTtftSec: 4.1),
            ModelSpec(name: "Gemini 4 Hydrogen (High)", weight: 0.17, inputPricePerM: 0.60, cachePricePerM: 0.06, outputPricePerM: 3.0, medianTps: 186.2, medianTtftSec: 1.7),
            ModelSpec(name: "Claude Opus 5.5 (High)", weight: 0.13, inputPricePerM: 5.00, cachePricePerM: 0.50, outputPricePerM: 25.0, medianTps: 74.8, medianTtftSec: 3.2),
            ModelSpec(name: "Gemini 4 Neon (XHigh)", weight: 0.08, inputPricePerM: 2.00, cachePricePerM: 0.20, outputPricePerM: 12.0, medianTps: 124.5, medianTtftSec: 6.8),
            ModelSpec(name: "Gemini 3.8 Flash (High)", weight: 0.05, inputPricePerM: 0.15, cachePricePerM: 0.015, outputPricePerM: 0.60, medianTps: 242.0, medianTtftSec: 0.9)
        ]
        let specByName = Dictionary(uniqueKeysWithValues: specs.map { ($0.name, $0) })

        var matrix: [DailyTokenRecord] = []
        var totalTokens: Int64 = 0
        var todayTokens: Int64 = 0
        var last7dTokens: Int64 = 0
        var thisMonthTokens: Int64 = 0
        var thisMonthCostUsd: Double = 0
        var totalCostUsd: Double = 0
        var activeDays = 0
        var totalSteps = 0

        var aggTotals: [String: (total: Int64, input: Int64, output: Int64, cacheRead: Int64, thinking: Int64, steps: Int, cost: Double)] = [:]

        let totalDays = 364
        for offset in stride(from: -totalDays, through: 0, by: 1) {
            guard let date = cal.date(byAdding: .day, value: offset, to: today) else { continue }
            let dayStr = df.string(from: date)
            let weekday = cal.component(.weekday, from: date)
            let seed = abs(offset * 73 + weekday * 19) % 100
            let isRecent = offset >= -21
            let isIdleDay = (offset < -3) && ((weekday == 1 && seed < 50) || seed < 12)

            if isIdleDay {
                matrix.append(DailyTokenRecord(
                    date: dayStr,
                    total: 0,
                    input: 0,
                    output: 0,
                    cacheRead: 0,
                    thinking: 0,
                    steps: 0,
                    costUsd: 0,
                    models: [:],
                    modelDetails: [:]
                ))
                continue
            }

            let intensityMultiplier: Int64 = {
                if offset == 0 { return 11 }
                if isRecent { return Int64(5 + (seed % 7)) }
                if seed > 85 { return 10 }
                if seed > 60 { return 6 }
                if seed > 28 { return 3 }
                return 1
            }()

            // Authentic Antigravity prompt-cache profile (~87% cache read, ~10% fresh input, ~2% output, ~1% thinking)
            let baseTotal = 4_800_000 * intensityMultiplier + Int64((seed % 19) * 320_000)
            var dayInput: Int64 = 0
            var dayCacheRead: Int64 = 0
            var dayOutput: Int64 = 0
            var dayThinking: Int64 = 0
            var daySteps = 0
            var dayCost = 0.0
            var dayModels: [String: Int64] = [:]
            var dayDetails: [String: ModelTokenBreakdown] = [:]

            for (idx, sp) in specs.enumerated() {
                // Slight realistic daily variation per model
                let jitter = 0.85 + Double((seed + idx * 17) % 31) / 100.0
                let mTotal = Int64(Double(baseTotal) * sp.weight * jitter)
                guard mTotal > 0 else { continue }
                let mCache = Int64(Double(mTotal) * 0.872)
                let mInput = Int64(Double(mTotal) * 0.098)
                let mOutput = Int64(Double(mTotal) * 0.021)
                let mThink = max(0, mTotal - mCache - mInput - mOutput)
                let mSteps = max(4, Int(Double(intensityMultiplier * 28) * sp.weight * jitter))
                let mCost = (
                    Double(mInput) * sp.inputPricePerM +
                    Double(mCache) * sp.cachePricePerM +
                    Double(mOutput + mThink) * sp.outputPricePerM
                ) / 1_000_000.0

                dayInput += mInput
                dayCacheRead += mCache
                dayOutput += mOutput
                dayThinking += mThink
                daySteps += mSteps
                dayCost += mCost
                dayModels[sp.name] = mTotal
                dayDetails[sp.name] = ModelTokenBreakdown(
                    model: sp.name,
                    total: mTotal,
                    input: mInput,
                    output: mOutput,
                    cacheRead: mCache,
                    thinking: mThink,
                    steps: mSteps,
                    costUsd: (mCost * 10000).rounded() / 10000,
                    medianTps: sp.medianTps,
                    medianTtftSec: sp.medianTtftSec,
                    speedSamples: mSteps
                )

                var cur = aggTotals[sp.name] ?? (0, 0, 0, 0, 0, 0, 0)
                cur.total += mTotal
                cur.input += mInput
                cur.output += mOutput
                cur.cacheRead += mCache
                cur.thinking += mThink
                cur.steps += mSteps
                cur.cost += mCost
                aggTotals[sp.name] = cur
            }

            let dayTotal = dayInput + dayCacheRead + dayOutput + dayThinking
            matrix.append(DailyTokenRecord(
                date: dayStr,
                total: dayTotal,
                input: dayInput,
                output: dayOutput,
                cacheRead: dayCacheRead,
                thinking: dayThinking,
                steps: daySteps,
                costUsd: (dayCost * 100).rounded() / 100,
                models: dayModels,
                modelDetails: dayDetails
            ))

            totalTokens += dayTotal
            if offset == 0 { todayTokens = dayTotal }
            if offset >= -6 { last7dTokens += dayTotal }
            let dComps = cal.dateComponents([.year, .month], from: date)
            let isInCurrentMonth = useRolling30d
                ? (offset >= -29)
                : (dComps.year == todayComps.year && dComps.month == todayComps.month)
            if isInCurrentMonth {
                thisMonthTokens += dayTotal
                thisMonthCostUsd += dayCost
            }
            totalCostUsd += dayCost
            activeDays += 1
            totalSteps += daySteps
        }

        let modelSummary: [ModelTokenBreakdown] = aggTotals
            .map { key, v in
                let sp = specByName[key]
                return ModelTokenBreakdown(
                    model: key,
                    total: v.total,
                    input: v.input,
                    output: v.output,
                    cacheRead: v.cacheRead,
                    thinking: v.thinking,
                    steps: v.steps,
                    costUsd: (v.cost * 100).rounded() / 100,
                    medianTps: sp?.medianTps,
                    medianTtftSec: sp?.medianTtftSec,
                    speedSamples: v.steps
                )
            }
            .sorted { $0.total > $1.total }

        let desktopTokens = Int64(Double(totalTokens) * 0.78)
        let cliTokens = totalTokens - desktopTokens
        let roundedMonthCostUsd = (thisMonthCostUsd * 100).rounded() / 100
        let planTier: String?
        let planMonthlyUsd: Double?
        let monthlyRoiMultiple: Double?
        if activeTierUpper == "ULTRA" {
            planTier = "Ultra"
            planMonthlyUsd = 249.99
            monthlyRoiMultiple = (roundedMonthCostUsd / 249.99 * 10.0).rounded() / 10.0
        } else if activeTierUpper == "PRO" {
            planTier = "Pro"
            planMonthlyUsd = 19.99
            monthlyRoiMultiple = (roundedMonthCostUsd / 19.99 * 10.0).rounded() / 10.0
        } else {
            planTier = nil
            planMonthlyUsd = nil
            monthlyRoiMultiple = nil
        }

        let summary = TokenHistorySummary(
            totalTokens: totalTokens,
            todayTokens: todayTokens,
            last7dTokens: last7dTokens,
            desktopTokens: desktopTokens,
            cliTokens: cliTokens,
            estimatedCostUsd: (totalCostUsd * 100).rounded() / 100,
            estimatedCostCny: (totalCostUsd * 7.25 * 100).rounded() / 100,
            activeDays: activeDays,
            totalSteps: totalSteps,
            thisMonthTokens: thisMonthTokens,
            thisMonthCostUsd: roundedMonthCostUsd,
            planTier: planTier,
            planMonthlyUsd: planMonthlyUsd,
            monthlyRoiMultiple: monthlyRoiMultiple
        )
        let resp = TokenHistoryResponse(
            updatedAt: Int64(Date().timeIntervalSince1970 * 1000),
            summary: summary,
            dailyMatrix: matrix,
            modelSummary: modelSummary
        )
        return (try? JSONEncoder().encode(resp)) ?? Data("{}".utf8)
    }

}
