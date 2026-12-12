import Foundation
import CryptoKit
import UniformTypeIdentifiers

/// In-memory simulated gateway backing Demo Mode. All requests addressed
/// to `DemoGateway.baseURL` are answered locally by `DemoURLProtocol`; nothing leaves the device.
final class DemoGateway: @unchecked Sendable {
    static let host = "127.0.0.1"
    static let port = 9
    static let baseURL = URL(string: "http://\(host):\(port)")!

    private static let enabledLock = NSLock()
    private static var _isEnabled = false
    /// Mirrors `AppSettings.isDemoMode`; readable from any thread (URLProtocol runs off the main actor).
    static var isEnabled: Bool {
        get { enabledLock.lock(); defer { enabledLock.unlock() }; return _isEnabled }
        set { enabledLock.lock(); _isEnabled = newValue; enabledLock.unlock() }
    }

    static let shared = DemoGateway()

    private static var uiLanguage: AppUILanguage {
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
    var globalPermissionMode: String = "default"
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
        globalPermissionMode = "default"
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
        nextSwarmSeq = 10
        lock.unlock()
        seed()
    }

    // MARK: - Payloads

    func trajectoriesPayload() -> [String: Any] {
        lock.lock()
        defer { lock.unlock() }
        var summaries: [String: Any] = [:]
        let nowIso = Self.iso(Date())
        for c in conversations where !c.isSubagent {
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
            let isErr = c.status == "CASCADE_RUN_STATUS_ERROR"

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

    private var archivedProjectIds: Set<String> = []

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
                "claude_weekly": bucket(acc.claudeWeekly, claudeWeeklyReset, estTotal: estWeekly),
                "gemini_weekly": bucket(acc.geminiWeekly, geminiWeeklyReset, estTotal: estWeekly)
            ]
            if tierUpper != "FREE" {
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

    private func friendlyCountdown(from now: Date, to target: Date) -> String {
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
            let block = AttachmentRules.blockHeader + "\n" + attachmentLines.joined(separator: "\n")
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

    private func bumpContextMeter(at index: Int, addInput: Int64, addOutput: Int64, speed: Double, ttft: Double) {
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

    private static var demoLaunchpadCustomized = false
    private static var demoLaunchpadItems: [LaunchpadShortcutItem] = []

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

    private struct DemoModelPrefEntry {
        var favoriteModel1: String
        var favoriteModel2: String
        var updatedAt: String
    }

    private static var demoModelPrefsByAccount: [String: DemoModelPrefEntry] = [:]
    private static var demoModelPrefsDefault: DemoModelPrefEntry? = nil

    private func currentDemoAccountEmailLocked() -> String {
        if let acc = accounts.first(where: { $0.id == activeAccountId }) ?? accounts.first {
            return acc.email.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        }
        return ""
    }

    private func resolveDemoModelPreferencesLocked(accountEmail: String) -> ModelPreferencesResponse {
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

    private static func normalizePermissionMode(_ raw: String?) -> String? {
        let lower = (raw ?? "").trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        switch lower {
        case "strict", "request_review", "agent_permission_preset_request_review":
            return "strict"
        case "default", "sandbox", "agent_permission_preset_default":
            return "default"
        case "auto", "smart_auto", "agent_permission_preset_auto":
            return "auto"
        case "turbo", "agent_permission_preset_turbo":
            return "turbo"
        default:
            return nil
        }
    }

    private static func legacyPermissionPreset(forMode mode: String) -> String {
        switch mode {
        case "strict": return "strict"
        case "default": return "sandbox"
        case "auto": return "smart_auto"
        case "turbo": return "auto"
        default: return "strict"
        }
    }

    private static func localizedPermissionLabel(forMode mode: String) -> String {
        switch mode {
        case "strict":
            return Self.t("严格审批", "嚴格審批", "Strict Review", "厳格承認", "Sıkı Onay", vi: "Duyệt nghiêm ngặt", ko: "엄격 승인", ptBR: "Revisão Estrita", ru: "Строгий контроль", es: "Revisión estricta", de: "Strenge Prüfung", fr: "Contrôle strict", id: "Tinjauan Ketat", th: "อนุมัติเข้มงวด", it: "Controllo rigoroso", pl: "Ścisła kontrola", ar: "مراجعة صارمة", uk: "Суворий контроль", he: "בדיקה קפדנית", ms: "Semakan Ketat")
        case "default":
            return Self.t("默认沙箱", "預設沙箱", "Default Sandbox", "デフォルトサンドボックス", "Varsayılan Sandbox", vi: "Sandbox mặc định", ko: "기본 샌드박스", ptBR: "Sandbox Padrão", ru: "Песочница", es: "Sandbox predeterminado", de: "Standard-Sandbox", fr: "Sandbox par défaut", id: "Sandbox Default", th: "Sandbox เริ่มต้น", it: "Sandbox predefinita", pl: "Domyślny Sandbox", ar: "Sandbox افتراضي", uk: "Типовий Sandbox", he: "Sandbox ברירת מחדל", ms: "Sandbox Lalai")
        case "auto":
            return Self.t("智能自动 (沙箱)", "智慧自動 (沙箱)", "Smart Auto (Sandbox)", "スマート自動 (サンドボックス)", "Akıllı Otomatik (Sandbox)", vi: "Tự động thông minh (Sandbox)", ko: "스마트 자동 (샌드박스)", ptBR: "Auto Inteligente (Sandbox)", ru: "Умный авто (Sandbox)", es: "Auto inteligente (Sandbox)", de: "Smart-Auto (Sandbox)", fr: "Auto intelligent (Sandbox)", id: "Auto Cerdas (Sandbox)", th: "อัตโนมัติอัจฉริยะ (Sandbox)", it: "Auto intelligente (Sandbox)", pl: "Inteligentny Auto (Sandbox)", ar: "تلقائي ذكي (Sandbox)", uk: "Розумне авто (Sandbox)", he: "אוטומטי חכם (Sandbox)", ms: "Auto Pintar (Sandbox)")
        case "turbo":
            return Self.t("全自动 (无沙箱)", "全自動 (無沙箱)", "Turbo (No Sandbox)", "フル自動 (サンドボックスなし)", "Turbo (Sandbox Yok)", vi: "Turbo (Không Sandbox)", ko: "터보 (샌드박스 없음)", ptBR: "Turbo (Sem Sandbox)", ru: "Турбо (без песочницы)", es: "Turbo (sin Sandbox)", de: "Turbo (ohne Sandbox)", fr: "Turbo (sans Sandbox)", id: "Turbo (Tanpa Sandbox)", th: "เทอร์โบ (ไม่มี Sandbox)", it: "Turbo (senza Sandbox)", pl: "Turbo (bez Sandbox)", ar: "Turbo (بدون Sandbox)", uk: "Турбо (без Sandbox)", he: "טורבו (ללא Sandbox)", ms: "Turbo (Tanpa Sandbox)")
        default:
            return Self.t("严格审批", "嚴格審批", "Strict Review", "厳格承認", "Sıkı Onay", vi: "Duyệt nghiêm ngặt", ko: "엄격 승인", ptBR: "Revisão Estrita", ru: "Строгий контроль", es: "Revisión estricta", de: "Strenge Prüfung", fr: "Contrôle strict", id: "Tinjauan Ketat", th: "อนุมัติเข้มงวด", it: "Controllo rigoroso", pl: "Ścisła kontrola", ar: "مراجعة صارمة", uk: "Суворий контроль", he: "בדיקה קפדנית", ms: "Semakan Ketat")
        }
    }

    private func buildPermissionPayloadLocked(cascadeId: String?) -> [String: Any] {
        let globalM = Self.normalizePermissionMode(globalPermissionMode) ?? "default"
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
            "globalLabel": globalL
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

    private func demoReply(for prompt: String, attachmentNames: [String], hasMedia: Bool) -> String {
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

    static func mime(for name: String) -> String {
        let ext = (name as NSString).pathExtension
        if let ut = UTType(filenameExtension: ext), let m = ut.preferredMIMEType {
            return m
        }
        return "application/octet-stream"
    }
}
