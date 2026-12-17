import Foundation
import CryptoKit
#if canImport(UIKit)
import UIKit
#endif

extension CacheManager {
    // MARK: - Drafts Cache
    
    public func getDraft(for key: String) -> String {
        guard !key.isEmpty else { return "" }
        lock.lock()
        defer { lock.unlock() }
        if let draft = memDrafts[key] {
            return draft
        }
        if let saved = UserDefaults.standard.string(forKey: defaultsKey("ag_draft_\(key)")) {
            memDrafts[key] = saved
            return saved
        }
        memDrafts[key] = ""
        return ""
    }
    
    public func hasDraft(for key: String) -> Bool {
        let hasText = !getDraft(for: key).trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        let hasImgs = hasDraftImages(for: key)
        let hasFiles = DraftFileStore.shared.hasFiles(for: key)
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == key
        return hasText || hasImgs || hasFiles || isRecording
    }

    /// O(|activeDrafts|) lookup of all conversation/draft keys that currently hold text, images, files,
    /// or an active voice recording — avoids O(N) mutex scans across large conversation lists on Main Thread.
    public func activeDraftKeys() -> Set<String> {
        lock.lock()
        if knownNonEmptyDraftKeys == nil {
            let prefix = defaultsKey("ag_draft_")
            let datePrefix = defaultsKey("ag_draft_date_")
            var discovered = Set<String>()
            for (k, v) in UserDefaults.standard.dictionaryRepresentation() {
                guard k.hasPrefix(prefix), !k.hasPrefix(datePrefix) else { continue }
                if let str = v as? String, !str.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    let rawKey = String(k.dropFirst(prefix.count))
                    if !rawKey.isEmpty {
                        discovered.insert(rawKey)
                        memDrafts[rawKey] = str
                    }
                }
            }
            knownNonEmptyDraftKeys = discovered
        }
        var result = knownNonEmptyDraftKeys ?? []
        for (k, imgs) in memDraftImages where !imgs.isEmpty {
            result.insert(k)
        }
        let imgDirs = ensureDraftImagesDirIndexLoadedLocked()
        for dirName in imgDirs {
            result.insert(dirName)
        }
        lock.unlock()

        for fileKey in DraftFileStore.shared.activeDraftKeys() {
            result.insert(fileKey)
        }
        if AudioRecorderManager.shared.isRecording {
            let recId = AudioRecorderManager.shared.currentCascadeId
            if !recId.isEmpty {
                result.insert(recId)
            }
        }
        return result
    }
    
    public func saveDraft(key: String, text: String) {
        guard !key.isEmpty else { return }
        let trimmed = text.trimmingCharacters(in: .whitespacesAndNewlines)
        if trimmed.isEmpty {
            clearTextDraft(key: key)
            return
        }
        
        lock.lock()
        let old = memDrafts[key]
        memDrafts[key] = text
        knownNonEmptyDraftKeys?.insert(key)
        UserDefaults.standard.set(text, forKey: defaultsKey("ag_draft_\(key)"))
        let now = Date()
        memDraftDates[key] = .present(now)
        UserDefaults.standard.set(now, forKey: defaultsKey("ag_draft_date_\(key)"))
        
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftText = text
                session.updatedAt = now
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let wasEmpty = (old ?? "").trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        if old != text && (wasEmpty || key.hasPrefix("local_draft_")) {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func clearTextDraft(key: String) {
        guard !key.isEmpty else { return }
        lock.lock()
        let draftK = defaultsKey("ag_draft_\(key)")
        let dateK = defaultsKey("ag_draft_date_\(key)")
        let hadValue = (memDrafts[key] != nil) || (UserDefaults.standard.object(forKey: draftK) != nil)
        memDrafts.removeValue(forKey: key)
        knownNonEmptyDraftKeys?.remove(key)
        UserDefaults.standard.removeObject(forKey: draftK)
        memDraftDates[key] = .missing
        UserDefaults.standard.removeObject(forKey: dateK)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            let hasSlashCommands = !(memLocalDraftSessions?[key]?.draftSlashCommands.isEmpty ?? true)
            if !hasDraftImages(for: key) && !DraftFileStore.shared.hasFiles(for: key) && !hasSlashCommands {
                memLocalDraftSessions?.removeValue(forKey: key)
                persistDraftSessionsToDisk()
            } else if var session = memLocalDraftSessions?[key] {
                session.draftText = ""
                session.updatedAt = Date()
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        if hadValue {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func clearDraft(key: String) {
        guard !key.isEmpty else { return }
        let hadFiles = DraftFileStore.shared.hasFiles(for: key)
        lock.lock()
        let draftK = defaultsKey("ag_draft_\(key)")
        let dateK = defaultsKey("ag_draft_date_\(key)")
        let hadValue = (memDrafts[key] != nil)
            || (UserDefaults.standard.object(forKey: draftK) != nil)
            || hasDraftImages(for: key)
            || hadFiles
        memDrafts.removeValue(forKey: key)
        knownNonEmptyDraftKeys?.remove(key)
        UserDefaults.standard.removeObject(forKey: draftK)
        memDraftDates[key] = .missing
        UserDefaults.standard.removeObject(forKey: dateK)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            memLocalDraftSessions?.removeValue(forKey: key)
            persistDraftSessionsToDisk()
        }
        lock.unlock()
        
        clearDraftImages(key: key)
        DraftFileStore.shared.clear(key: key)
        
        if hadValue {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    // MARK: - Draft Images Cache
    
    func safeDraftImageKey(_ key: String) -> String {
        let cleaned = key
            .replacingOccurrences(of: "/", with: "_")
            .replacingOccurrences(of: "\\", with: "_")
            .replacingOccurrences(of: ":", with: "_")
            .replacingOccurrences(of: "\0", with: "")
            .replacingOccurrences(of: "\r", with: "_")
            .replacingOccurrences(of: "\n", with: "_")
            .trimmingCharacters(in: .whitespacesAndNewlines)
        if cleaned.isEmpty || cleaned == "." || cleaned == ".." || cleaned.contains("..") || cleaned.hasPrefix(".") {
            return "draft_\(Self.stableMediaHash(key))"
        }
        return cleaned
    }

    func draftImagesDir(for key: String) -> URL {
        cacheDir.appendingPathComponent("draft_images/\(safeDraftImageKey(key))", isDirectory: true)
    }

    /// 一次性扫描当前命名空间下的 `draft_images/` 目录索引，避免列表首帧对每个会话逐一触发磁盘系统调用。
    func ensureDraftImagesDirIndexLoadedLocked() -> Set<String> {
        if let existing = draftImagesExistingDirs {
            return existing
        }
        let root = directory(forNamespace: storageNamespace).appendingPathComponent("draft_images", isDirectory: true)
        let names = (try? FileManager.default.contentsOfDirectory(atPath: root.path)) ?? []
        let set = Set(names)
        draftImagesExistingDirs = set
        return set
    }
    
    public func saveDraftImages(key: String, images: [Data]) {
        guard !key.isEmpty else { return }
        let safeKey = safeDraftImageKey(key)
        lock.lock()
        let oldImages = memDraftImages[key] ?? []
        memDraftImages[key] = images
        if draftImagesExistingDirs != nil {
            if images.isEmpty {
                draftImagesExistingDirs?.remove(safeKey)
            } else {
                draftImagesExistingDirs?.insert(safeKey)
            }
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftImages = images
                session.updatedAt = Date()
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        ioQueue.async {
            let fm = FileManager.default
            if images.isEmpty {
                try? fm.removeItem(at: dir)
            } else {
                try? fm.createDirectory(at: dir, withIntermediateDirectories: true)
                if let existing = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
                    for file in existing {
                        try? fm.removeItem(at: file)
                    }
                }
                for (i, data) in images.enumerated() {
                    let file = dir.appendingPathComponent("\(i).jpg")
                    try? data.write(to: file, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
                }
            }
        }
        
        if oldImages.count != images.count {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    public func getMemoryDraftImages(for key: String) -> [Data]? {
        guard !key.isEmpty else { return [] }
        lock.lock()
        defer { lock.unlock() }
        return memDraftImages[key]
    }

    public func getDraftImages(for key: String) -> [Data] {
        guard !key.isEmpty else { return [] }
        lock.lock()
        if let mem = memDraftImages[key] {
            lock.unlock()
            return mem
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if let session = memLocalDraftSessions?[key], !session.draftImages.isEmpty {
                let imgs = session.draftImages
                memDraftImages[key] = imgs
                lock.unlock()
                return imgs
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        let fm = FileManager.default
        guard let files = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) else {
            lock.lock()
            memDraftImages[key] = []
            lock.unlock()
            return []
        }
        let validFiles = files.filter { ["jpg", "jpeg", "png"].contains($0.pathExtension.lowercased()) }
        let sorted = validFiles.sorted {
            let n1 = Int($0.deletingPathExtension().lastPathComponent) ?? 0
            let n2 = Int($1.deletingPathExtension().lastPathComponent) ?? 0
            return n1 < n2
        }
        var loaded: [Data] = []
        for file in sorted {
            if let d = try? Data(contentsOf: file) {
                loaded.append(d)
            }
        }
        lock.lock()
        memDraftImages[key] = loaded
        if key.hasPrefix("local_draft_") && !loaded.isEmpty {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key], session.draftImages.isEmpty {
                session.draftImages = loaded
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        return loaded
    }
    
    public func getDraftImagesAsync(for key: String) async -> [Data] {
        lock.lock()
        if let mem = memDraftImages[key] {
            lock.unlock()
            return mem
        }
        lock.unlock()
        return await withCheckedContinuation { continuation in
            ioQueue.async { [weak self] in
                guard let self = self else {
                    continuation.resume(returning: [])
                    return
                }
                let images = self.getDraftImages(for: key)
                continuation.resume(returning: images)
            }
        }
    }
    
    public func hasDraftImages(for key: String) -> Bool {
        guard !key.isEmpty else { return false }
        lock.lock()
        if let mem = memDraftImages[key] {
            if !mem.isEmpty {
                lock.unlock()
                return true
            }
            if key.hasPrefix("local_draft_") {
                ensureLocalDraftSessionsLoaded()
                let hasSessionImages = !(memLocalDraftSessions?[key]?.draftImages.isEmpty ?? true)
                lock.unlock()
                return hasSessionImages
            }
            lock.unlock()
            return false
        }
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if let session = memLocalDraftSessions?[key], !session.draftImages.isEmpty {
                lock.unlock()
                return true
            }
        }
        let safeKey = safeDraftImageKey(key)
        let existingDirs = ensureDraftImagesDirIndexLoadedLocked()
        if !existingDirs.contains(safeKey) {
            memDraftImages[key] = []
            lock.unlock()
            return false
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        let fm = FileManager.default
        if let files = try? fm.contentsOfDirectory(at: dir, includingPropertiesForKeys: nil) {
            let valid = files.filter { ["jpg", "jpeg", "png"].contains($0.pathExtension.lowercased()) }
            if valid.isEmpty {
                lock.lock()
                if memDraftImages[key] == nil {
                    memDraftImages[key] = []
                }
                lock.unlock()
            }
            return !valid.isEmpty
        }
        lock.lock()
        if memDraftImages[key] == nil {
            memDraftImages[key] = []
        }
        lock.unlock()
        return false
    }
    
    public func clearDraftImages(key: String) {
        guard !key.isEmpty else { return }
        let safeKey = safeDraftImageKey(key)
        lock.lock()
        let hadImages = !(memDraftImages[key]?.isEmpty ?? true)
        memDraftImages[key] = []
        draftImagesExistingDirs?.remove(safeKey)
        if key.hasPrefix("local_draft_") {
            ensureLocalDraftSessionsLoaded()
            if var session = memLocalDraftSessions?[key] {
                session.draftImages = []
                memLocalDraftSessions?[key] = session
                persistDraftSessionsToDisk()
            }
        }
        lock.unlock()
        
        let dir = draftImagesDir(for: key)
        ioQueue.async {
            try? FileManager.default.removeItem(at: dir)
        }
        
        if hadImages {
            DispatchQueue.main.async {
                NotificationCenter.default.post(name: .conversationDraftChanged, object: key)
            }
        }
    }
    
    // MARK: - Local Draft Sessions Cache
    
    func ensureLocalDraftSessionsLoaded() {
        if memLocalDraftSessions != nil { return }
        let fileURL = cacheDir.appendingPathComponent("draft_sessions.json")
        guard let data = try? Data(contentsOf: fileURL),
              let items = try? Self.decoder.decode([LocalDraftSession].self, from: data) else {
            memLocalDraftSessions = [:]
            return
        }
        var dict: [String: LocalDraftSession] = [:]
        for item in items {
            dict[item.id] = item
        }
        memLocalDraftSessions = dict
    }
    
    func persistDraftSessionsToDisk() {
        guard let dict = memLocalDraftSessions else { return }
        let list = Array(dict.values)
        guard let data = try? Self.encoder.encode(list) else { return }
        let fileURL = cacheDir.appendingPathComponent("draft_sessions.json")
        ioQueue.async {
            try? data.write(to: fileURL, options: [.atomic, .completeFileProtectionUntilFirstUserAuthentication])
        }
    }
    
    public func createLocalDraftSession(
        project: ProjectItem,
        draftText: String = "",
        draftSlashCommands: [SlashCommandOption] = []
    ) -> LocalDraftSession {
        let session = LocalDraftSession(
            project: project,
            draftText: draftText,
            draftSlashCommands: draftSlashCommands
        )
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        memLocalDraftSessions?[session.id] = session
        // 空白新建草稿仅驻留内存，避免点击“新建对话”瞬间的同步磁盘写入卡住推入转场首帧；
        // 一旦用户输入文本、附件或斜杠命令，saveLocalDraftSession 会立即持久化。
        if !draftText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || !draftSlashCommands.isEmpty {
            persistDraftSessionsToDisk()
        }
        lock.unlock()
        if !draftText.isEmpty {
            saveDraft(key: session.id, text: draftText)
        }
        return session
    }
    
    public func saveLocalDraftSession(_ session: LocalDraftSession) {
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        let trimmed = session.draftText.trimmingCharacters(in: .whitespacesAndNewlines)
        let hasImages = !session.draftImages.isEmpty || hasDraftImages(for: session.id)
        let hasFiles = DraftFileStore.shared.hasFiles(for: session.id)
        let hasSlashCommands = !session.draftSlashCommands.isEmpty
        let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == session.id
        if trimmed.isEmpty && !hasImages && !hasFiles && !hasSlashCommands && !isRecording {
            memLocalDraftSessions?.removeValue(forKey: session.id)
        } else {
            var toSave = session
            if toSave.draftImages.isEmpty, let mem = memDraftImages[session.id], !mem.isEmpty {
                toSave.draftImages = mem
            }
            memLocalDraftSessions?[session.id] = toSave
        }
        persistDraftSessionsToDisk()
        lock.unlock()
    }
    
    public func getLocalDraftSession(id: String) -> LocalDraftSession? {
        lock.lock()
        defer { lock.unlock() }
        ensureLocalDraftSessionsLoaded()
        guard var session = memLocalDraftSessions?[id] else { return nil }
        if session.draftImages.isEmpty {
            let imgs = memDraftImages[id] ?? []
            if !imgs.isEmpty {
                session.draftImages = imgs
            }
        }
        return session
    }
    
    public func loadLocalDraftSessions() -> [LocalDraftSession] {
        lock.lock()
        defer { lock.unlock() }
        ensureLocalDraftSessionsLoaded()
        guard let dict = memLocalDraftSessions else { return [] }
        return dict.values.filter { session in
            let text = memDrafts[session.id] ?? UserDefaults.standard.string(forKey: defaultsKey("ag_draft_\(session.id)")) ?? session.draftText
            let hasImages = !session.draftImages.isEmpty || hasDraftImages(for: session.id)
            let hasFiles = DraftFileStore.shared.hasFiles(for: session.id)
            let hasSlashCommands = !session.draftSlashCommands.isEmpty
            let isRecording = AudioRecorderManager.shared.isRecording && AudioRecorderManager.shared.currentCascadeId == session.id
            return !text.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty || hasImages || hasFiles || hasSlashCommands || isRecording
        }.sorted { $0.updatedAt > $1.updatedAt }
    }
    
    public func loadLocalDraftConversations() -> [ConversationItem] {
        let active = loadLocalDraftSessions()
        return active.map { session in
            var s = session
            let text = getDraft(for: session.id)
            if !text.isEmpty {
                s.draftText = text
            }
            if s.draftImages.isEmpty {
                s.draftImages = getDraftImages(for: session.id)
            }
            return s.toConversationItem()
        }
    }
    
    public func deleteLocalDraftSession(id: String) {
        DraftFileStore.shared.clear(key: id)
        lock.lock()
        ensureLocalDraftSessionsLoaded()
        memLocalDraftSessions?.removeValue(forKey: id)
        persistDraftSessionsToDisk()
        
        var snapshotConvs: [ConversationItem]? = nil
        var convFileURL: URL? = nil
        if var convs = memConversations {
            let countBefore = convs.count
            convs.removeAll(where: { $0.id == id })
            if convs.count != countBefore {
                memConversations = convs
                snapshotConvs = convs
                convFileURL = directory(forNamespace: storageNamespace).appendingPathComponent("conversations.json")
            }
        }
        lock.unlock()
        
        if let convs = snapshotConvs, let fileURL = convFileURL {
            ioQueue.async { [weak self] in
                guard let self, let data = try? Self.deterministicEncoder.encode(convs) else { return }
                self.writeDataIfChangedOnIOQueue(data, to: fileURL)
            }
        }
        
        clearDraft(key: id)
        clearDraftImages(key: id)
        
        DispatchQueue.main.async {
            NotificationCenter.default.post(name: .conversationDraftDeleted, object: id)
            NotificationCenter.default.post(name: .conversationDraftChanged, object: id)
        }
    }
}
