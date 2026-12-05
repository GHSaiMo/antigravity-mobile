import SwiftUI

/// Files, links, and text shared into the app from other apps and routed to this conversation (see `ShareInbox`).
extension ChatView {
    /// Drops delivered files into the input bar as attachments and appends shared text/URLs into
    /// the input text field. Never sends anything by itself.
    @MainActor
    func consumeSharedFiles() {
        var keys: [String] = []
        let vmKey = viewModel.draftKey
        if !vmKey.isEmpty { keys.append(vmKey) }
        if let initId = initialConversation?.id, !initId.isEmpty, !keys.contains(initId) {
            keys.append(initId)
        }
        var shared: [SharedFile] = []
        var sharedTexts: [String] = []
        for key in keys {
            shared.append(contentsOf: ShareInbox.shared.takeDelivery(for: key))
            if let text = ShareInbox.shared.takeTextDelivery(for: key), !text.isEmpty {
                sharedTexts.append(text)
            }
        }
        guard !shared.isEmpty || !sharedTexts.isEmpty else { return }

        if !vmKey.isEmpty {
            RoamingDraftSyncManager.shared.noteLocalShareDelivery(localKey: vmKey)
        }

        if !sharedTexts.isEmpty {
            let payload = sharedTexts.joined(separator: "\n\n")
            let existingBase: String = {
                if !viewModel.inputText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    return viewModel.inputText
                }
                if !vmKey.isEmpty {
                    let cached = CacheManager.shared.getDraft(for: vmKey)
                    if !cached.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        return cached
                    }
                }
                return ""
            }()
            let merged = existingBase.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
                ? payload
                : existingBase.trimmingCharacters(in: .newlines) + "\n" + payload
            viewModel.inputText = merged
            viewModel.saveCurrentDraft(includeImages: false)
        }

        let docs = shared.filter { !$0.isImage }
        if !docs.isEmpty {
            // Hydrate any previously persisted draft files before appending so new shares don't overwrite them.
            viewModel.restoreDraftFiles()
            viewModel.addFiles(from: docs.map(\.url))
        }

        var compressed: [Data] = []
        for file in shared where file.isImage {
            if let image = UIImage(contentsOfFile: file.url.path), let data = compressAndResizeImage(image) {
                compressed.append(data)
            }
        }
        if !compressed.isEmpty {
            // Preserve previously persisted draft images before appending shared images.
            if !vmKey.isEmpty && viewModel.selectedImageData.isEmpty {
                let existing = CacheManager.shared.getDraftImages(for: vmKey)
                if !existing.isEmpty {
                    viewModel.selectedImageData = existing
                }
            }
            viewModel.appendDraftImages(compressed)
        }

        // addFiles copies synchronously, so the staged copies are no longer needed.
        for file in shared {
            try? FileManager.default.removeItem(at: file.url.deletingLastPathComponent())
        }
    }
}
