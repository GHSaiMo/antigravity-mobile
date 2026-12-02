import SwiftUI

// MARK: - Artifact Preview Card (Markdown 一键预览卡片)

public struct ArtifactPreviewCardView: View {
    @Environment(\.openURL) private var openURL
    public let artifact: ArtifactItem
    @State private var translatedTitle: String? = nil
    @State private var translatedSummary: String? = nil
    
    public init(artifact: ArtifactItem) {
        self.artifact = artifact
    }

    private var resolvedTitle: String {
        let raw = artifact.title.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !raw.isEmpty else { return String(localized: "文档详情") }
        guard AIAssistManager.shared.isAnyContentTranslateActive else { return raw }
        if let tr = translatedTitle ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "artifact", text: raw) {
            return tr
        }
        return raw
    }

    private var resolvedSummary: String? {
        guard let raw = artifact.summary?.trimmingCharacters(in: .whitespacesAndNewlines), !raw.isEmpty else {
            return nil
        }
        guard AIAssistManager.shared.isAnyContentTranslateActive else { return raw }
        if let tr = translatedSummary ?? AIAssistManager.shared.cachedStepDetailTranslation(kind: "artifact", text: raw) {
            return tr
        }
        return raw
    }
    
    public var body: some View {
        Button {
            UIImpactFeedbackGenerator(style: .medium).impactOccurred()
            if let url = URL(string: artifact.uri) {
                openURL(url)
            }
        } label: {
            VStack(alignment: .leading, spacing: 6) {
                let isVideo = isVideoURL(artifact.uri) || isVideoURL(artifact.title)
                // Header: Document Icon + Title
                HStack(alignment: .center, spacing: 7) {
                    Image(systemName: isVideo ? "film" : "doc.text")
                        .font(.system(size: 13.5, weight: .medium))
                        .foregroundColor(.accentColor)
                    
                    Text(resolvedTitle)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    
                    Spacer()
                    
                    if isVideo {
                        Text("MP4 视频")
                            .font(.system(size: 10.5, weight: .semibold, design: .rounded))
                            .foregroundColor(.secondary)
                            .padding(.horizontal, 6)
                            .padding(.vertical, 2)
                            .background(Color.secondary.opacity(0.12))
                            .clipShape(Capsule())
                    }
                }
                
                // Summary text if available
                if let summary = resolvedSummary {
                    Text(summary)
                        .font(.system(size: 12.5))
                        .foregroundColor(.secondary)
                        .lineSpacing(2.5)
                        .multilineTextAlignment(.leading)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .padding(.horizontal, 13)
            .padding(.vertical, 11)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(Color(uiColor: .tertiarySystemBackground).opacity(0.95))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(Color.secondary.opacity(0.18), lineWidth: 0.8)
            )
        }
        .buttonStyle(ArtifactCardButtonStyle())
        .accessibilityElement(children: .combine)
        .accessibilityLabel("\(resolvedTitle)，\(resolvedSummary ?? String(localized: "点击一键预览"))")
        .task(id: "\(artifact.uri)|\(artifact.title)|\(artifact.summary ?? "")|\(AIAssistManager.shared.isAnyContentTranslateActive)") {
            let assist = AIAssistManager.shared
            guard assist.isAnyContentTranslateActive else { return }
            var reqItems: [(id: String, kind: String, text: String)] = []
            let rawTitle = artifact.title.trimmingCharacters(in: .whitespacesAndNewlines)
            if !rawTitle.isEmpty, AIAssistManager.needsStepDetailTranslation(rawTitle) {
                reqItems.append((id: "title", kind: "artifact", text: rawTitle))
            }
            if let rawSummary = artifact.summary?.trimmingCharacters(in: .whitespacesAndNewlines),
               !rawSummary.isEmpty,
               AIAssistManager.needsStepDetailTranslation(rawSummary) {
                reqItems.append((id: "summary", kind: "artifact", text: rawSummary))
            }
            guard !reqItems.isEmpty else { return }
            let map = await assist.translateStepDetailsOnDemand(
                items: reqItems,
                sourceModule: "ios.artifact_card",
                allowAnyContentGate: true
            )
            if let trTitle = map["title"] {
                translatedTitle = trTitle
            }
            if let trSummary = map["summary"] {
                translatedSummary = trSummary
            }
        }
    }
}

private struct ArtifactCardButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .opacity(configuration.isPressed ? 0.78 : 1.0)
            .scaleEffect(configuration.isPressed ? 0.99 : 1.0)
            .animation(.easeInOut(duration: 0.12), value: configuration.isPressed)
    }
}
