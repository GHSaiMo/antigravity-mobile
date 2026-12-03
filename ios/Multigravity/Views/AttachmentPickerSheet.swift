import SwiftUI
import UIKit
import UniformTypeIdentifiers
import VisionKit

/// Floating Liquid-Glass attachment popover anchored directly above the composer "+" button.
/// Preserves keyboard focus when opened, uses system out-of-process `PHPicker` (zero full-album permission)
/// supporting both photos and videos (routed through the 200 MB direct / 64 MB relay video compression pipeline),
/// and presents 5 clean file/media rows aligned with the unified frosted-glass UI language.
struct ChatAttachmentGlassPopover: View {
    @Binding var isPresented: Bool
    let bottomOffset: CGFloat
    let remainingImageSlots: Int
    var remainingFileSlots: Int = AttachmentRules.maxFilesPerMessage
    let onPhotosPicked: ([UIImage]) -> Void
    var onVideosPicked: ([URL]) -> Void = { _ in }
    let onOpenAudioRecorder: () -> Void
    let onOpenCamera: () -> Void
    let onOpenDocumentScanner: () -> Void
    let onOpenContextMention: () -> Void
    let onFilesPicked: ([URL]) -> Void

    @Environment(\.colorScheme) private var colorScheme

    fileprivate static var documentContentTypes: [UTType] {
        var types: [UTType] = [
            .pdf,
            .plainText,
            .rtf,
            .rtfd,
            .html,
            .spreadsheet,
            .presentation,
            .commaSeparatedText,
            .tabSeparatedText,
            .epub
        ]
        for ext in ["md", "markdown", "docx", "doc", "xlsx", "xls", "pptx", "ppt", "odt"] {
            if let ut = UTType(filenameExtension: ext), !types.contains(ut) {
                types.append(ut)
            }
        }
        return types
    }

    fileprivate static var codeAndMediaContentTypes: [UTType] {
        var types: [UTType] = [
            .sourceCode,
            .json,
            .yaml,
            .xml,
            .propertyList,
            .shellScript,
            .pythonScript,
            .javaScript,
            .plainText,
            .log,
            .audio,
            .movie,
            .video,
            .mpeg4Movie,
            .quickTimeMovie,
            .mp3,
            .wav,
            .aiff
        ]
        for ext in ["ts", "tsx", "jsx", "swift", "go", "rs", "py", "rb", "java", "kt", "c", "cpp", "h", "cs", "php", "sql", "toml", "ini", "conf", "vue", "svelte", "css", "scss"] {
            if let ut = UTType(filenameExtension: ext), !types.contains(ut) {
                types.append(ut)
            }
        }
        return types
    }

    private func closePopover() {
        withAnimation(.spring(response: 0.24, dampingFraction: 0.90)) {
            isPresented = false
        }
    }

    var body: some View {
        let cardShape = RoundedRectangle(cornerRadius: 28, style: .continuous)
        let canPickMedia = remainingImageSlots > 0 || remainingFileSlots > 0

        ZStack(alignment: .bottomLeading) {
            Color.black.opacity(0.001)
                .ignoresSafeArea(.container)
                .contentShape(Rectangle())
                .onTapGesture {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    closePopover()
                }

            VStack(alignment: .leading, spacing: 4) {
                glassMenuRow(
                    icon: "camera",
                    title: localized("相机", "相機", "カメラ", "Camera", "Kamera"),
                    isDisabled: remainingImageSlots <= 0,
                    trailingIcon: VNDocumentCameraViewController.isSupported ? "doc.viewfinder" : nil,
                    trailingAccessibilityLabel: localized("扫描文稿", "掃描文件", "書類スキャン", "Scan Document", "Belge Tara"),
                    onTap: {
                        guard remainingImageSlots > 0 else {
                            UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
                            return
                        }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        onOpenCamera()
                    },
                    onTrailingTap: VNDocumentCameraViewController.isSupported ? {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        onOpenDocumentScanner()
                    } : nil
                )

                glassMenuRow(
                    icon: "photo",
                    title: localized("照片与视频", "照片與影片", "写真・ビデオ", "Photos & Videos", "Fotoğraflar ve Videolar"),
                    isDisabled: !canPickMedia,
                    onTap: {
                        guard canPickMedia else {
                            UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
                            return
                        }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        let imgSlots = remainingImageSlots
                        let fileSlots = remainingFileSlots
                        let imgCallback = onPhotosPicked
                        let vidCallback = onVideosPicked
                        closePopover()
                        ZLPhotoPickerBridge.shared.presentMedia(
                            maxImageSlots: imgSlots,
                            maxVideoSlots: fileSlots,
                            onImagesPicked: imgCallback,
                            onVideosPicked: vidCallback
                        )
                    }
                )

                glassMenuRow(
                    icon: "doc.text",
                    title: localized("文档与表格", "文件與試算表", "ドキュメント", "Documents", "Belgeler"),
                    onTap: {
                        openDocumentPicker(types: Self.documentContentTypes)
                    }
                )

                glassMenuRow(
                    icon: "curlybraces",
                    title: localized("代码与媒体", "程式碼與媒體", "コード・メディア", "Code & Media", "Kod ve Medya"),
                    trailingIcon: "mic",
                    trailingAccessibilityLabel: localized("录制语音", "錄製語音", "音声録音", "Record Audio", "Ses Kaydet"),
                    onTap: {
                        openDocumentPicker(types: Self.codeAndMediaContentTypes)
                    },
                    onTrailingTap: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        onOpenAudioRecorder()
                    }
                )

                glassMenuRow(
                    icon: "paperclip",
                    title: localized("全部文件", "所有檔案", "すべてのファイル", "All Files", "Tüm Dosyalar"),
                    trailingIcon: "at",
                    trailingAccessibilityLabel: localized("引用上下文", "引用上下文", "コンテキスト参照", "Mention Context", "Bağlam Ekle"),
                    onTap: {
                        openDocumentPicker(types: [.item])
                    },
                    onTrailingTap: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        onOpenContextMention()
                    }
                )
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 12)
            .frame(width: 232)
            .background {
                ZStack {
                    cardShape
                        .fill(.ultraThinMaterial)
                    cardShape
                        .fill(
                            colorScheme == .dark
                                ? Color(red: 0.11, green: 0.115, blue: 0.135).opacity(0.66)
                                : Color.white.opacity(0.76)
                        )
                }
            }
            .clipShape(cardShape)
            .overlay {
                cardShape
                    .strokeBorder(
                        LinearGradient(
                            colors: colorScheme == .dark
                                ? [Color.white.opacity(0.24), Color.white.opacity(0.07)]
                                : [Color.black.opacity(0.12), Color.black.opacity(0.05)],
                            startPoint: .topLeading,
                            endPoint: .bottomTrailing
                        ),
                        lineWidth: 0.9
                    )
                    .allowsHitTesting(false)
            }
            .shadow(
                color: Color.black.opacity(colorScheme == .dark ? 0.38 : 0.14),
                radius: 24,
                x: 0,
                y: 10
            )
            .padding(.leading, 14)
            .padding(.bottom, bottomOffset)
        }
    }

    @ViewBuilder
    private func glassMenuRow(
        icon: String,
        title: String,
        isDisabled: Bool = false,
        trailingIcon: String? = nil,
        trailingAccessibilityLabel: String = "",
        onTap: @escaping () -> Void,
        onTrailingTap: (() -> Void)? = nil
    ) -> some View {
        HStack(spacing: 8) {
            Button(action: onTap) {
                HStack(spacing: 13) {
                    ZStack {
                        Circle()
                            .fill(Color.primary.opacity(colorScheme == .dark ? 0.11 : 0.07))
                            .frame(width: 38, height: 38)
                        Image(systemName: icon)
                            .font(.system(size: 16, weight: .medium))
                            .foregroundStyle(isDisabled ? Color.secondary : Color.primary)
                    }

                    Text(title)
                        .font(.system(size: 15.5, weight: .medium))
                        .foregroundStyle(isDisabled ? Color.secondary : Color.primary)
                        .lineLimit(1)

                    Spacer(minLength: 0)
                }
                .padding(.vertical, 5)
                .padding(.leading, 4)
                .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            if let trailingIcon, let onTrailingTap {
                Button(action: onTrailingTap) {
                    Image(systemName: trailingIcon)
                        .font(.system(size: 13.5, weight: .semibold))
                        .foregroundStyle(.secondary)
                        .frame(width: 32, height: 32)
                        .background(Color.primary.opacity(colorScheme == .dark ? 0.08 : 0.055), in: Circle())
                        .contentShape(Circle())
                }
                .buttonStyle(.plain)
                .padding(.trailing, 2)
                .accessibilityLabel(trailingAccessibilityLabel)
            }
        }
    }

    private func openDocumentPicker(types: [UTType]) {
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        let callback = onFilesPicked
        closePopover()
        SystemDocumentPickerBridge.shared.present(
            contentTypes: types,
            allowsMultipleSelection: true,
            onFilesPicked: callback
        )
    }

    private func localized(_ zhHans: String, _ zhHant: String, _ ja: String, _ en: String, _ tr: String? = nil) -> String {
        switch AppUILanguage.current {
        case .zhHans: return zhHans
        case .zhHant: return zhHant
        case .ja: return ja
        case .tr: return tr ?? en
        case .en: return en
        }
    }
}

// MARK: - Native Thin Glass Button Style (原生薄玻璃按钮样式)

public struct NativeThinGlassButtonStyle: ButtonStyle {
    public var tintColor: Color

    public init(tintColor: Color = .indigo) {
        self.tintColor = tintColor
    }

    public func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .background(
                ZStack {
                    Capsule()
                        .fill(.thinMaterial)
                    Capsule()
                        .fill(tintColor.opacity(configuration.isPressed ? 0.20 : 0.08))
                }
            )
            .overlay(
                Capsule()
                    .stroke(
                        tintColor.opacity(configuration.isPressed ? 0.35 : 0.22),
                        lineWidth: 0.8
                    )
            )
            .overlay(
                Capsule()
                    .stroke(Color.white.opacity(0.35), lineWidth: 0.5)
            )
            .shadow(
                color: tintColor.opacity(configuration.isPressed ? 0.04 : 0.12),
                radius: configuration.isPressed ? 2 : 6,
                x: 0,
                y: configuration.isPressed ? 1 : 2.5
            )
            .scaleEffect(configuration.isPressed ? 0.98 : 1.0)
            .opacity(configuration.isPressed ? 0.88 : 1.0)
            .animation(.easeOut(duration: 0.15), value: configuration.isPressed)
    }
}
