import SwiftUI
import UIKit
import PencilKit

/// Identifiable wrapper used to present `QuickImageEditorView` from SwiftUI covers/sheets.
struct QuickEditableImage: Identifiable {
    let id = UUID()
    let image: UIImage
}

/// Hosts full-screen draft image preview with an in-place quick-edit overlay
/// so tapping any attached image thumbnail in the composer lets users crop or mark up
/// without nested modal presentation glitches.
struct DraftImageGalleryCover: View {
    let gallery: ImageGalleryData
    let onReplaceImage: (Int, UIImage) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var editingTarget: (index: Int, image: UIImage)? = nil

    var body: some View {
        ZStack {
            ImageViewerSheet(
                gallery: gallery,
                onEditImage: { index, image in
                    withAnimation(.easeOut(duration: 0.18)) {
                        editingTarget = (index, image)
                    }
                }
            )
            .ignoresSafeArea()

            if let target = editingTarget {
                QuickImageEditorView(
                    image: target.image,
                    confirmTitle: String(localized: "完成"),
                    onCancel: {
                        withAnimation(.easeOut(duration: 0.16)) {
                            editingTarget = nil
                        }
                    },
                    onComplete: { edited in
                        onReplaceImage(target.index, edited)
                        dismiss()
                    }
                )
                .transition(.opacity)
                .zIndex(1)
            }
        }
    }
}

/// Lightweight, native iOS screenshot/photo quick editor built on Apple `PencilKit` + free-form crop.
/// Opens straight into red-pen markup mode so users can circle a region or trim margins in seconds
/// without modifying the original asset in the system Photo Library.
struct QuickImageEditorView: View {
    let confirmTitle: String
    let onCancel: () -> Void
    let onComplete: (UIImage) -> Void

    private let baseImage: UIImage

    private enum EditorMode: Equatable {
        case markup
        case crop
    }

    private struct InkSwatch: Identifiable, Equatable {
        let id: String
        let uiColor: UIColor
        let color: Color
        let nameKey: String
    }

    private static let swatches: [InkSwatch] = [
        InkSwatch(
            id: "red",
            uiColor: UIColor(red: 0.937, green: 0.267, blue: 0.267, alpha: 1.0),
            color: Color(red: 0.937, green: 0.267, blue: 0.267),
            nameKey: "红色"
        ),
        InkSwatch(
            id: "amber",
            uiColor: UIColor(red: 0.961, green: 0.620, blue: 0.043, alpha: 1.0),
            color: Color(red: 0.961, green: 0.620, blue: 0.043),
            nameKey: "琥珀黄"
        ),
        InkSwatch(
            id: "blue",
            uiColor: UIColor(red: 0.231, green: 0.510, blue: 0.965, alpha: 1.0),
            color: Color(red: 0.231, green: 0.510, blue: 0.965),
            nameKey: "蓝色"
        ),
        InkSwatch(
            id: "white",
            uiColor: .white,
            color: .white,
            nameKey: "白色"
        )
    ]

    private static let strokeWidths: [CGFloat] = [3.5, 6.5, 11.5]
    private static let fullCropRect = CGRect(x: 0, y: 0, width: 1, height: 1)
    private static let maxUndoSteps = 50

    private struct EditorPalette {
        let isDark: Bool
        let canvasBackground: Color
        let cancelText: Color
        let topCapsuleFill: Color
        let topCapsuleBorder: Color
        let topCapsuleShadow: Color
        let toolbarIconActive: Color
        let toolbarIconDisabled: Color
        let toolbarResetIcon: Color
        let toolbarDivider: Color
        let imageShadow: Color
        let imageBorder: Color
        let bottomPillFill: Color
        let bottomPillBorder: Color
        let bottomPillShadow: Color
        let paletteDivider: Color
        let swatchWhiteBorder: Color
        let swatchColorBorder: Color
        let swatchSelectedRing: Color
        let widthDotSelectedWell: Color
        let widthDotSelectedWhiteWell: Color
        let widthDotUnselected: Color
        let modeInactiveForeground: Color

        static func resolve(for colorScheme: ColorScheme) -> EditorPalette {
            if colorScheme == .dark {
                return EditorPalette(
                    isDark: true,
                    canvasBackground: .black,
                    cancelText: .white.opacity(0.9),
                    topCapsuleFill: .white.opacity(0.09),
                    topCapsuleBorder: .clear,
                    topCapsuleShadow: .clear,
                    toolbarIconActive: .white.opacity(0.95),
                    toolbarIconDisabled: .white.opacity(0.28),
                    toolbarResetIcon: .white.opacity(0.9),
                    toolbarDivider: .white.opacity(0.16),
                    imageShadow: .black.opacity(0.45),
                    imageBorder: .clear,
                    bottomPillFill: .white.opacity(0.10),
                    bottomPillBorder: .white.opacity(0.12),
                    bottomPillShadow: .clear,
                    paletteDivider: .white.opacity(0.18),
                    swatchWhiteBorder: .white.opacity(0.6),
                    swatchColorBorder: .white.opacity(0.18),
                    swatchSelectedRing: .white,
                    widthDotSelectedWell: .white.opacity(0.18),
                    widthDotSelectedWhiteWell: .white.opacity(0.18),
                    widthDotUnselected: .white.opacity(0.75),
                    modeInactiveForeground: .white.opacity(0.68)
                )
            } else {
                return EditorPalette(
                    isDark: false,
                    canvasBackground: Color(uiColor: .systemGroupedBackground),
                    cancelText: Color(uiColor: .label).opacity(0.88),
                    topCapsuleFill: Color(uiColor: .secondarySystemGroupedBackground),
                    topCapsuleBorder: .black.opacity(0.08),
                    topCapsuleShadow: .black.opacity(0.06),
                    toolbarIconActive: Color(uiColor: .label).opacity(0.85),
                    toolbarIconDisabled: Color(uiColor: .label).opacity(0.22),
                    toolbarResetIcon: Color(uiColor: .label).opacity(0.82),
                    toolbarDivider: .black.opacity(0.12),
                    imageShadow: .black.opacity(0.14),
                    imageBorder: .black.opacity(0.08),
                    bottomPillFill: Color(uiColor: .secondarySystemGroupedBackground),
                    bottomPillBorder: .black.opacity(0.08),
                    bottomPillShadow: .black.opacity(0.07),
                    paletteDivider: .black.opacity(0.12),
                    swatchWhiteBorder: .black.opacity(0.26),
                    swatchColorBorder: .black.opacity(0.10),
                    swatchSelectedRing: Color(uiColor: .label).opacity(0.82),
                    widthDotSelectedWell: .black.opacity(0.09),
                    widthDotSelectedWhiteWell: .black.opacity(0.48),
                    widthDotUnselected: .black.opacity(0.45),
                    modeInactiveForeground: Color(uiColor: .label).opacity(0.62)
                )
            }
        }
    }

    @Environment(\.colorScheme) private var colorScheme
    @State private var mode: EditorMode = .markup
    @State private var cropRect: CGRect = QuickImageEditorView.fullCropRect
    @State private var croppedDisplayImage: UIImage
    @State private var cropStageDrawingPreview: UIImage? = nil
    @State private var drawingHistory: [PKDrawing] = [PKDrawing()]
    @State private var historyIndex: Int = 0
    @State private var drawingSyncRevision: Int = 0
    @State private var selectedSwatchId: String = "red"
    @State private var selectedWidthIndex: Int = 1
    @State private var isDraggingCrop: Bool = false

    init(
        image: UIImage,
        confirmTitle: String = String(localized: "完成"),
        onCancel: @escaping () -> Void,
        onComplete: @escaping (UIImage) -> Void
    ) {
        let normalized = Self.normalizeImage(image, maxDimension: 2048)
        self.baseImage = normalized
        self.confirmTitle = confirmTitle
        self.onCancel = onCancel
        self.onComplete = onComplete
        _croppedDisplayImage = State(initialValue: normalized)
    }

    private var currentDrawing: PKDrawing {
        drawingHistory[min(max(0, historyIndex), drawingHistory.count - 1)]
    }

    private var selectedSwatch: InkSwatch {
        Self.swatches.first(where: { $0.id == selectedSwatchId }) ?? Self.swatches[0]
    }

    private var selectedStrokeWidth: CGFloat {
        let idx = min(max(0, selectedWidthIndex), Self.strokeWidths.count - 1)
        return Self.strokeWidths[idx]
    }

    private var isCropped: Bool {
        abs(cropRect.minX) > 0.002 ||
        abs(cropRect.minY) > 0.002 ||
        abs(cropRect.width - 1.0) > 0.002 ||
        abs(cropRect.height - 1.0) > 0.002
    }

    private var hasDrawing: Bool {
        !currentDrawing.strokes.isEmpty
    }

    private var hasModifications: Bool {
        isCropped || hasDrawing
    }

    private var canUndo: Bool {
        historyIndex > 0
    }

    private var canRedo: Bool {
        historyIndex < drawingHistory.count - 1
    }

    private var cropPixelRect: CGRect {
        let w = baseImage.size.width
        let h = baseImage.size.height
        let raw = CGRect(
            x: (cropRect.minX * w).rounded(),
            y: (cropRect.minY * h).rounded(),
            width: max(1, (cropRect.width * w).rounded()),
            height: max(1, (cropRect.height * h).rounded())
        )
        let bounds = CGRect(x: 0, y: 0, width: w, height: h)
        let clamped = raw.intersection(bounds)
        return clamped.isNull || clamped.width < 1 || clamped.height < 1 ? bounds : clamped
    }

    private var palette: EditorPalette {
        EditorPalette.resolve(for: colorScheme)
    }

    var body: some View {
        ZStack {
            palette.canvasBackground.ignoresSafeArea()

            VStack(spacing: 0) {
                topBar
                    .padding(.horizontal, 16)
                    .padding(.top, 8)
                    .padding(.bottom, 10)

                editorStage
                    .frame(maxWidth: .infinity, maxHeight: .infinity)

                bottomControls
                    .padding(.horizontal, 16)
                    .padding(.top, 12)
                    .padding(.bottom, 12)
            }
        }
        .statusBarHidden(false)
    }

    // MARK: - Top Bar

    private var topBar: some View {
        let p = palette
        return HStack(spacing: 8) {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                onCancel()
            } label: {
                Text("取消")
                    .font(.system(size: 16, weight: .medium))
                    .foregroundStyle(p.cancelText)
                    .lineLimit(1)
                    .minimumScaleFactor(0.78)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 7)
                    .contentShape(Rectangle())
            }
            .buttonStyle(.plain)

            Spacer(minLength: 4)

            // Compact Undo / Redo / Reset cluster — single HStack layout prevents label overlap across all 14 locales
            HStack(spacing: 2) {
                Button {
                    performUndo()
                } label: {
                    Image(systemName: "arrow.uturn.backward")
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundStyle(canUndo ? p.toolbarIconActive : p.toolbarIconDisabled)
                        .flipsForRightToLeftLayoutDirection(true)
                        .frame(width: 34, height: 34)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!canUndo)
                .accessibilityLabel(String(localized: "撤销"))

                Button {
                    performRedo()
                } label: {
                    Image(systemName: "arrow.uturn.forward")
                        .font(.system(size: 14.5, weight: .semibold))
                        .foregroundStyle(canRedo ? p.toolbarIconActive : p.toolbarIconDisabled)
                        .flipsForRightToLeftLayoutDirection(true)
                        .frame(width: 34, height: 34)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!canRedo)
                .accessibilityLabel(String(localized: "重做"))

                if hasModifications {
                    Rectangle()
                        .fill(p.toolbarDivider)
                        .frame(width: 1, height: 16)
                        .padding(.horizontal, 2)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        resetAllEdits()
                    } label: {
                        Image(systemName: "arrow.counterclockwise")
                            .font(.system(size: 14.5, weight: .semibold))
                            .foregroundStyle(p.toolbarResetIcon)
                            .frame(width: 34, height: 34)
                            .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                    .accessibilityLabel(String(localized: "还原"))
                    .transition(.opacity.combined(with: .scale(scale: 0.85)))
                }
            }
            .padding(.horizontal, 4)
            .background(p.topCapsuleFill, in: Capsule())
            .overlay(
                Capsule()
                    .stroke(p.topCapsuleBorder, lineWidth: 0.6)
            )
            .shadow(color: p.topCapsuleShadow, radius: 6, x: 0, y: 2)

            Spacer(minLength: 4)

            Button {
                UIImpactFeedbackGenerator(style: .medium).impactOccurred()
                let finalImage = renderFinalImage()
                onComplete(finalImage)
            } label: {
                Text(confirmTitle)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.white)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 8)
                    .background(Color.blue, in: Capsule())
                    .contentShape(Capsule())
            }
            .buttonStyle(.plain)
        }
        .animation(.easeOut(duration: 0.16), value: hasModifications)
    }

    // MARK: - Stage

    private var editorStage: some View {
        let p = palette
        return GeometryReader { geo in
            let inset: CGFloat = mode == .crop ? 24 : 10
            let availableSize = CGSize(
                width: max(1, geo.size.width - inset * 2),
                height: max(1, geo.size.height - inset * 2)
            )

            ZStack {
                if mode == .markup {
                    let displaySize = Self.aspectFitSize(for: cropPixelRect.size, inside: availableSize)
                    ZStack {
                        Image(uiImage: croppedDisplayImage)
                            .resizable()
                            .interpolation(.high)
                            .frame(width: displaySize.width, height: displaySize.height)

                        PencilKitMarkupCanvas(
                            imageDrawing: currentDrawing,
                            syncRevision: drawingSyncRevision,
                            cropPixelRect: cropPixelRect,
                            canvasSize: displaySize,
                            inkColor: selectedSwatch.uiColor,
                            strokeWidth: selectedStrokeWidth,
                            onDrawingCommitted: { updatedImageDrawing in
                                commitDrawing(updatedImageDrawing)
                            }
                        )
                        .frame(width: displaySize.width, height: displaySize.height)
                        .clipped()
                    }
                    .frame(width: displaySize.width, height: displaySize.height)
                    .overlay {
                        if !p.isDark {
                            Rectangle()
                                .stroke(p.imageBorder, lineWidth: 0.5)
                                .allowsHitTesting(false)
                        }
                    }
                    .shadow(color: p.imageShadow, radius: p.isDark ? 14 : 12, x: 0, y: p.isDark ? 4 : 3)
                    .position(x: geo.size.width / 2, y: geo.size.height / 2)
                } else {
                    let fullDisplaySize = Self.aspectFitSize(for: baseImage.size, inside: availableSize)
                    let imageFrame = CGRect(
                        x: (geo.size.width - fullDisplaySize.width) / 2,
                        y: (geo.size.height - fullDisplaySize.height) / 2,
                        width: fullDisplaySize.width,
                        height: fullDisplaySize.height
                    )

                    ZStack {
                        Image(uiImage: baseImage)
                            .resizable()
                            .interpolation(.high)
                            .frame(width: imageFrame.width, height: imageFrame.height)
                            .shadow(color: p.imageShadow, radius: p.isDark ? 14 : 12, x: 0, y: p.isDark ? 4 : 3)
                            .position(x: imageFrame.midX, y: imageFrame.midY)

                        if let preview = cropStageDrawingPreview {
                            Image(uiImage: preview)
                                .resizable()
                                .interpolation(.high)
                                .frame(width: imageFrame.width, height: imageFrame.height)
                                .position(x: imageFrame.midX, y: imageFrame.midY)
                                .allowsHitTesting(false)
                        }

                        FreeCropOverlay(
                            imageFrame: imageFrame,
                            isDark: p.isDark,
                            cropRect: $cropRect,
                            isDragging: $isDraggingCrop
                        )
                    }
                }
            }
            .frame(width: geo.size.width, height: geo.size.height)
        }
    }

    // MARK: - Bottom Controls

    private var bottomControls: some View {
        let p = palette
        return VStack(spacing: 12) {
            // Color & stroke width strip — only shown in Markup mode to keep Crop mode distraction-free
            if mode == .markup {
                HStack(spacing: 14) {
                    HStack(spacing: 11) {
                        ForEach(Self.swatches) { swatch in
                            let isSelected = swatch.id == selectedSwatchId
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                selectedSwatchId = swatch.id
                            } label: {
                                ZStack {
                                    Circle()
                                        .fill(swatch.color)
                                        .frame(width: 24, height: 24)
                                        .overlay(
                                            Circle()
                                                .stroke(
                                                    swatch.id == "white"
                                                        ? p.swatchWhiteBorder
                                                        : p.swatchColorBorder,
                                                    lineWidth: 1
                                                )
                                        )
                                    if isSelected {
                                        Circle()
                                            .stroke(p.swatchSelectedRing, lineWidth: 2.2)
                                            .frame(width: 31, height: 31)
                                    }
                                }
                                .frame(width: 32, height: 32)
                                .contentShape(Circle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(String(localized: String.LocalizationValue(swatch.nameKey)))
                        }
                    }

                    Rectangle()
                        .fill(p.paletteDivider)
                        .frame(width: 1, height: 20)

                    HStack(spacing: 8) {
                        ForEach(Array(Self.strokeWidths.enumerated()), id: \.offset) { idx, _ in
                            let isSelected = idx == selectedWidthIndex
                            let dotDiameter: CGFloat = idx == 0 ? 6 : (idx == 1 ? 10 : 14)
                            let selectedWell = selectedSwatch.id == "white"
                                ? p.widthDotSelectedWhiteWell
                                : p.widthDotSelectedWell
                            Button {
                                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                                selectedWidthIndex = idx
                            } label: {
                                ZStack {
                                    Circle()
                                        .fill(isSelected ? selectedWell : Color.clear)
                                        .frame(width: 28, height: 28)
                                    Circle()
                                        .fill(isSelected ? selectedSwatch.color : p.widthDotUnselected)
                                        .frame(width: dotDiameter, height: dotDiameter)
                                }
                                .contentShape(Circle())
                            }
                            .buttonStyle(.plain)
                            .accessibilityLabel(String(localized: "画笔粗细"))
                        }
                    }
                }
                .padding(.horizontal, 14)
                .padding(.vertical, 7)
                .background(p.bottomPillFill, in: Capsule())
                .overlay(
                    Capsule()
                        .stroke(p.bottomPillBorder, lineWidth: 0.6)
                )
                .shadow(color: p.bottomPillShadow, radius: 8, x: 0, y: 2)
                .transition(.opacity.combined(with: .move(edge: .bottom)))
            }

            // Primary mode toggle: Markup vs Crop
            HStack(spacing: 6) {
                modeTabButton(
                    title: String(localized: "标记"),
                    systemImage: "scribble.variable",
                    target: .markup
                )
                modeTabButton(
                    title: String(localized: "裁剪"),
                    systemImage: "crop",
                    target: .crop
                )
            }
            .padding(4)
            .background(p.bottomPillFill, in: Capsule())
            .overlay(
                Capsule()
                    .stroke(p.bottomPillBorder, lineWidth: 0.6)
            )
            .shadow(color: p.bottomPillShadow, radius: 8, x: 0, y: 2)
        }
        .animation(.easeOut(duration: 0.18), value: mode)
    }

    private func modeTabButton(title: String, systemImage: String, target: EditorMode) -> some View {
        let isActive = mode == target
        let p = palette
        return Button {
            guard mode != target else { return }
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            switchMode(to: target)
        } label: {
            HStack(spacing: 6) {
                Image(systemName: systemImage)
                    .font(.system(size: 14, weight: .semibold))
                Text(title)
                    .font(.system(size: 14.5, weight: .semibold))
            }
            .foregroundStyle(isActive ? Color.white : p.modeInactiveForeground)
            .padding(.horizontal, 18)
            .padding(.vertical, 8)
            .background(
                Capsule()
                    .fill(isActive ? Color.blue : Color.clear)
            )
            .contentShape(Capsule())
        }
        .buttonStyle(.plain)
    }

    // MARK: - Actions & State Transitions

    private func switchMode(to target: EditorMode) {
        if target == .crop {
            cropStageDrawingPreview = renderDrawingPreviewForFullImage(currentDrawing)
            mode = .crop
        } else {
            refreshCroppedDisplayImage()
            cropStageDrawingPreview = nil
            drawingSyncRevision += 1
            mode = .markup
        }
    }

    private func commitDrawing(_ updatedImageDrawing: PKDrawing) {
        if historyIndex < drawingHistory.count - 1 {
            drawingHistory.removeSubrange((historyIndex + 1)...)
        }
        drawingHistory.append(updatedImageDrawing)
        if drawingHistory.count > Self.maxUndoSteps {
            let overflow = drawingHistory.count - Self.maxUndoSteps
            drawingHistory.removeFirst(overflow)
        }
        historyIndex = drawingHistory.count - 1
    }

    private func performUndo() {
        guard canUndo else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        historyIndex -= 1
        drawingSyncRevision += 1
        if mode == .crop {
            cropStageDrawingPreview = renderDrawingPreviewForFullImage(currentDrawing)
        }
    }

    private func performRedo() {
        guard canRedo else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        historyIndex += 1
        drawingSyncRevision += 1
        if mode == .crop {
            cropStageDrawingPreview = renderDrawingPreviewForFullImage(currentDrawing)
        }
    }

    private func resetAllEdits() {
        cropRect = Self.fullCropRect
        croppedDisplayImage = baseImage
        cropStageDrawingPreview = nil
        if hasDrawing {
            commitDrawing(PKDrawing())
        }
        drawingSyncRevision += 1
    }

    private func refreshCroppedDisplayImage() {
        guard isCropped else {
            croppedDisplayImage = baseImage
            return
        }
        let rect = cropPixelRect
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1.0
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: rect.size, format: format)
        croppedDisplayImage = renderer.image { _ in
            baseImage.draw(at: CGPoint(x: -rect.minX, y: -rect.minY))
        }
    }

    private func renderDrawingPreviewForFullImage(_ drawing: PKDrawing) -> UIImage? {
        guard !drawing.strokes.isEmpty else { return nil }
        let fullRect = CGRect(origin: .zero, size: baseImage.size)
        let previewScale = min(1.0, 1200.0 / max(baseImage.size.width, baseImage.size.height, 1))
        var preview: UIImage?
        UITraitCollection(userInterfaceStyle: .light).performAsCurrent {
            preview = drawing.image(from: fullRect, scale: previewScale)
        }
        return preview
    }

    private func renderFinalImage() -> UIImage {
        guard hasModifications else { return baseImage }
        let rect = cropPixelRect
        let drawing = currentDrawing
        let format = UIGraphicsImageRendererFormat()
        format.scale = 1.0
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: rect.size, format: format)
        return renderer.image { _ in
            baseImage.draw(at: CGPoint(x: -rect.minX, y: -rect.minY))
            if !drawing.strokes.isEmpty {
                var markupImage: UIImage?
                UITraitCollection(userInterfaceStyle: .light).performAsCurrent {
                    markupImage = drawing.image(from: rect, scale: 1.0)
                }
                markupImage?.draw(in: CGRect(origin: .zero, size: rect.size))
            }
        }
    }

    // MARK: - Geometry & Image Normalization Helpers

    private static func aspectFitSize(for contentSize: CGSize, inside container: CGSize) -> CGSize {
        guard contentSize.width > 0, contentSize.height > 0,
              container.width > 0, container.height > 0 else {
            return container
        }
        let ratio = min(container.width / contentSize.width, container.height / contentSize.height)
        return CGSize(
            width: max(1, (contentSize.width * ratio).rounded(.down)),
            height: max(1, (contentSize.height * ratio).rounded(.down))
        )
    }

    private static func normalizeImage(_ image: UIImage, maxDimension: CGFloat) -> UIImage {
        let pixelWidth = image.size.width * image.scale
        let pixelHeight = image.size.height * image.scale
        guard pixelWidth > 0, pixelHeight > 0 else { return image }

        let maxSide = max(pixelWidth, pixelHeight)
        let downscale = maxSide > maxDimension ? (maxDimension / maxSide) : 1.0
        let targetSize = CGSize(
            width: max(1, (pixelWidth * downscale).rounded()),
            height: max(1, (pixelHeight * downscale).rounded())
        )

        if image.imageOrientation == .up,
           abs(image.scale - 1.0) < 0.001,
           downscale >= 0.999 {
            return image
        }

        let format = UIGraphicsImageRendererFormat()
        format.scale = 1.0
        format.opaque = false
        let renderer = UIGraphicsImageRenderer(size: targetSize, format: format)
        return renderer.image { _ in
            image.draw(in: CGRect(origin: .zero, size: targetSize))
        }
    }
}

// MARK: - Native PencilKit Markup Canvas

private struct PencilKitMarkupCanvas: UIViewRepresentable {
    let imageDrawing: PKDrawing
    let syncRevision: Int
    let cropPixelRect: CGRect
    let canvasSize: CGSize
    let inkColor: UIColor
    let strokeWidth: CGFloat
    let onDrawingCommitted: (PKDrawing) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            cropPixelRect: cropPixelRect,
            canvasSize: canvasSize,
            onDrawingCommitted: onDrawingCommitted
        )
    }

    func makeUIView(context: Context) -> PKCanvasView {
        let canvas = PKCanvasView()
        canvas.drawingPolicy = .anyInput
        canvas.backgroundColor = .clear
        canvas.isOpaque = false
        canvas.clipsToBounds = true
        canvas.isScrollEnabled = false
        canvas.bounces = false
        canvas.bouncesZoom = false
        canvas.minimumZoomScale = 1.0
        canvas.maximumZoomScale = 1.0
        canvas.showsVerticalScrollIndicator = false
        canvas.showsHorizontalScrollIndicator = false
        canvas.contentInsetAdjustmentBehavior = .never
        // Lock trait collection to .light so PencilKit never auto-inverts ink colors in Dark Mode.
        canvas.overrideUserInterfaceStyle = .light
        canvas.tool = PKInkingTool(.pen, color: inkColor, width: strokeWidth)
        canvas.delegate = context.coordinator

        context.coordinator.syncFromModel(
            imageDrawing: imageDrawing,
            syncRevision: syncRevision,
            cropPixelRect: cropPixelRect,
            canvasSize: canvasSize,
            onto: canvas,
            force: true
        )
        return canvas
    }

    func updateUIView(_ uiView: PKCanvasView, context: Context) {
        let coordinator = context.coordinator
        coordinator.onDrawingCommitted = onDrawingCommitted
        uiView.tool = PKInkingTool(.pen, color: inkColor, width: strokeWidth)
        coordinator.syncFromModel(
            imageDrawing: imageDrawing,
            syncRevision: syncRevision,
            cropPixelRect: cropPixelRect,
            canvasSize: canvasSize,
            onto: uiView,
            force: false
        )
    }

    @MainActor
    final class Coordinator: NSObject, PKCanvasViewDelegate {
        var cropPixelRect: CGRect
        var canvasSize: CGSize
        var onDrawingCommitted: (PKDrawing) -> Void

        private var isSyncingFromModel = false
        private var lastSyncRevision: Int = -1
        private var lastSyncedCropRect: CGRect = .zero
        private var lastSyncedCanvasSize: CGSize = .zero
        private var lastCommittedData: Data = Data()

        init(
            cropPixelRect: CGRect,
            canvasSize: CGSize,
            onDrawingCommitted: @escaping (PKDrawing) -> Void
        ) {
            self.cropPixelRect = cropPixelRect
            self.canvasSize = canvasSize
            self.onDrawingCommitted = onDrawingCommitted
        }

        private func canvasScale(for rect: CGRect, size: CGSize) -> CGFloat {
            guard rect.width > 0, size.width > 0 else { return 1.0 }
            return size.width / rect.width
        }

        private func imageToCanvasTransform(rect: CGRect, size: CGSize) -> CGAffineTransform {
            let s = canvasScale(for: rect, size: size)
            return CGAffineTransform(
                a: s, b: 0,
                c: 0, d: s,
                tx: -rect.minX * s,
                ty: -rect.minY * s
            )
        }

        private func canvasToImageTransform(rect: CGRect, size: CGSize) -> CGAffineTransform {
            let s = canvasScale(for: rect, size: size)
            guard s > 0 else { return .identity }
            let inv = 1.0 / s
            return CGAffineTransform(
                a: inv, b: 0,
                c: 0, d: inv,
                tx: rect.minX,
                ty: rect.minY
            )
        }

        func syncFromModel(
            imageDrawing: PKDrawing,
            syncRevision: Int,
            cropPixelRect: CGRect,
            canvasSize: CGSize,
            onto canvas: PKCanvasView,
            force: Bool
        ) {
            let geometryChanged =
                abs(lastSyncedCropRect.minX - cropPixelRect.minX) > 0.5 ||
                abs(lastSyncedCropRect.minY - cropPixelRect.minY) > 0.5 ||
                abs(lastSyncedCropRect.width - cropPixelRect.width) > 0.5 ||
                abs(lastSyncedCropRect.height - cropPixelRect.height) > 0.5 ||
                abs(lastSyncedCanvasSize.width - canvasSize.width) > 0.5 ||
                abs(lastSyncedCanvasSize.height - canvasSize.height) > 0.5

            self.cropPixelRect = cropPixelRect
            self.canvasSize = canvasSize

            guard force || syncRevision != lastSyncRevision || geometryChanged else { return }

            lastSyncRevision = syncRevision
            lastSyncedCropRect = cropPixelRect
            lastSyncedCanvasSize = canvasSize
            lastCommittedData = imageDrawing.dataRepresentation()

            let projected = imageDrawing.transformed(
                using: imageToCanvasTransform(rect: cropPixelRect, size: canvasSize)
            )
            isSyncingFromModel = true
            canvas.drawing = projected
            isSyncingFromModel = false
        }

        func canvasViewDrawingDidChange(_ canvasView: PKCanvasView) {
            guard !isSyncingFromModel else { return }
            let effectiveSize = canvasView.bounds.width > 1 ? canvasView.bounds.size : canvasSize
            let imageDrawing = canvasView.drawing.transformed(
                using: canvasToImageTransform(rect: cropPixelRect, size: effectiveSize)
            )
            let data = imageDrawing.dataRepresentation()
            guard data != lastCommittedData else { return }
            lastCommittedData = data
            onDrawingCommitted(imageDrawing)
        }
    }
}

// MARK: - Lightweight Free-Form Crop Overlay

private struct FreeCropOverlay: View {
    let imageFrame: CGRect
    let isDark: Bool
    @Binding var cropRect: CGRect
    @Binding var isDragging: Bool

    private enum DragHandle {
        case topLeft, topRight, bottomLeft, bottomRight
        case top, bottom, left, right
        case move
    }

    @State private var activeHandle: DragHandle? = nil
    @State private var dragStartCropRect: CGRect = .zero

    private var boxFrame: CGRect {
        CGRect(
            x: imageFrame.minX + cropRect.minX * imageFrame.width,
            y: imageFrame.minY + cropRect.minY * imageFrame.height,
            width: cropRect.width * imageFrame.width,
            height: cropRect.height * imageFrame.height
        )
    }

    var body: some View {
        let box = boxFrame
        let gridPath = Path { path in
            let thirdW = box.width / 3.0
            let thirdH = box.height / 3.0
            for i in 1...2 {
                let x = box.minX + thirdW * CGFloat(i)
                path.move(to: CGPoint(x: x, y: box.minY))
                path.addLine(to: CGPoint(x: x, y: box.maxY))

                let y = box.minY + thirdH * CGFloat(i)
                path.move(to: CGPoint(x: box.minX, y: y))
                path.addLine(to: CGPoint(x: box.maxX, y: y))
            }
        }
        let handlesPath = cropHandlesPath(for: box)
        let handleColor = isDark ? Color.white : Color(red: 0.11, green: 0.11, blue: 0.12)
        let handleHaloColor = isDark ? Color.black.opacity(0.45) : Color.white.opacity(0.90)

        ZStack {
            // Dimmed backdrop outside the active crop cutout
            Path { path in
                path.addRect(imageFrame)
                path.addRect(box)
            }
            .fill(Color.black.opacity(isDark ? 0.60 : 0.52), style: FillStyle(eoFill: true))
            .allowsHitTesting(false)

            // Rule-of-thirds gridlines with subtle dark contrast backing for pure-white screenshots
            gridPath
                .stroke(Color.black.opacity(isDragging ? 0.24 : 0.12), lineWidth: 1.6)
                .allowsHitTesting(false)
            gridPath
                .stroke(Color.white.opacity(isDragging ? 0.48 : 0.22), lineWidth: 0.75)
                .allowsHitTesting(false)

            // Crisp outer border with dark contrast backing
            Path { path in
                path.addRect(box)
            }
            .stroke(Color.black.opacity(0.38), lineWidth: 2.0)
            .allowsHitTesting(false)

            Path { path in
                path.addRect(box)
            }
            .stroke(Color.white.opacity(0.94), lineWidth: 1.0)
            .allowsHitTesting(false)

            // 4 corner L-brackets + 4 centered edge ticks (iOS Screenshot style)
            handlesPath
                .stroke(
                    handleHaloColor,
                    style: StrokeStyle(lineWidth: 5.5, lineCap: .square, lineJoin: .miter)
                )
                .allowsHitTesting(false)

            handlesPath
                .stroke(
                    handleColor,
                    style: StrokeStyle(lineWidth: 3.5, lineCap: .square, lineJoin: .miter)
                )
                .shadow(color: Color.black.opacity(isDark ? 0.45 : 0.18), radius: 2, x: 0, y: 1)
                .allowsHitTesting(false)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .contentShape(Rectangle())
        .gesture(
            DragGesture(minimumDistance: 0, coordinateSpace: .local)
                .onChanged { value in
                    if activeHandle == nil {
                        guard let picked = hitTestHandle(at: value.startLocation, box: box) else { return }
                        activeHandle = picked
                        dragStartCropRect = cropRect
                        isDragging = true
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    }
                    guard let handle = activeHandle else { return }
                    applyDrag(handle: handle, translation: value.translation)
                }
                .onEnded { _ in
                    activeHandle = nil
                    isDragging = false
                }
        )
    }

    private func cropHandlesPath(for box: CGRect) -> Path {
        var path = Path()
        let cornerArm = min(22, min(box.width, box.height) * 0.35)
        let edgeTick = min(22, min(box.width, box.height) * 0.28)
        let inset: CGFloat = 0.5

        let minX = box.minX - inset
        let maxX = box.maxX + inset
        let minY = box.minY - inset
        let maxY = box.maxY + inset

        // Top-left L
        path.move(to: CGPoint(x: minX, y: minY + cornerArm))
        path.addLine(to: CGPoint(x: minX, y: minY))
        path.addLine(to: CGPoint(x: minX + cornerArm, y: minY))

        // Top-right L
        path.move(to: CGPoint(x: maxX - cornerArm, y: minY))
        path.addLine(to: CGPoint(x: maxX, y: minY))
        path.addLine(to: CGPoint(x: maxX, y: minY + cornerArm))

        // Bottom-left L
        path.move(to: CGPoint(x: minX, y: maxY - cornerArm))
        path.addLine(to: CGPoint(x: minX, y: maxY))
        path.addLine(to: CGPoint(x: minX + cornerArm, y: maxY))

        // Bottom-right L
        path.move(to: CGPoint(x: maxX - cornerArm, y: maxY))
        path.addLine(to: CGPoint(x: maxX, y: maxY))
        path.addLine(to: CGPoint(x: maxX, y: maxY - cornerArm))

        // Mid-edge ticks (hidden if crop box is very narrow)
        if box.width > 76 {
            let midX = box.midX
            path.move(to: CGPoint(x: midX - edgeTick / 2, y: minY))
            path.addLine(to: CGPoint(x: midX + edgeTick / 2, y: minY))
            path.move(to: CGPoint(x: midX - edgeTick / 2, y: maxY))
            path.addLine(to: CGPoint(x: midX + edgeTick / 2, y: maxY))
        }
        if box.height > 76 {
            let midY = box.midY
            path.move(to: CGPoint(x: minX, y: midY - edgeTick / 2))
            path.addLine(to: CGPoint(x: minX, y: midY + edgeTick / 2))
            path.move(to: CGPoint(x: maxX, y: midY - edgeTick / 2))
            path.addLine(to: CGPoint(x: maxX, y: midY + edgeTick / 2))
        }

        return path
    }

    private func hitTestHandle(at point: CGPoint, box: CGRect) -> DragHandle? {
        let cornerRadius: CGFloat = 34
        let edgeMargin: CGFloat = 26

        let corners: [(DragHandle, CGPoint)] = [
            (.topLeft, CGPoint(x: box.minX, y: box.minY)),
            (.topRight, CGPoint(x: box.maxX, y: box.minY)),
            (.bottomLeft, CGPoint(x: box.minX, y: box.maxY)),
            (.bottomRight, CGPoint(x: box.maxX, y: box.maxY))
        ]
        var bestCorner: (DragHandle, CGFloat)? = nil
        for (handle, pt) in corners {
            let dist = hypot(point.x - pt.x, point.y - pt.y)
            if dist <= cornerRadius, (bestCorner == nil || dist < bestCorner!.1) {
                bestCorner = (handle, dist)
            }
        }
        if let bestCorner { return bestCorner.0 }

        let inHorizontalSpan = point.x >= box.minX - edgeMargin && point.x <= box.maxX + edgeMargin
        let inVerticalSpan = point.y >= box.minY - edgeMargin && point.y <= box.maxY + edgeMargin

        let edgeCandidates: [(DragHandle, CGFloat)] = [
            (.top, inHorizontalSpan ? abs(point.y - box.minY) : .greatestFiniteMagnitude),
            (.bottom, inHorizontalSpan ? abs(point.y - box.maxY) : .greatestFiniteMagnitude),
            (.left, inVerticalSpan ? abs(point.x - box.minX) : .greatestFiniteMagnitude),
            (.right, inVerticalSpan ? abs(point.x - box.maxX) : .greatestFiniteMagnitude)
        ]
        if let bestEdge = edgeCandidates.min(by: { $0.1 < $1.1 }), bestEdge.1 <= edgeMargin {
            return bestEdge.0
        }

        if box.contains(point) {
            return .move
        }
        return nil
    }

    private func applyDrag(handle: DragHandle, translation: CGSize) {
        guard imageFrame.width > 1, imageFrame.height > 1 else { return }
        let dx = translation.width / imageFrame.width
        let dy = translation.height / imageFrame.height

        let minNormW = min(0.5, max(0.08, 52.0 / imageFrame.width))
        let minNormH = min(0.5, max(0.08, 52.0 / imageFrame.height))

        let start = dragStartCropRect
        var minX = start.minX
        var maxX = start.maxX
        var minY = start.minY
        var maxY = start.maxY

        switch handle {
        case .topLeft:
            minX = min(max(0, start.minX + dx), start.maxX - minNormW)
            minY = min(max(0, start.minY + dy), start.maxY - minNormH)
        case .topRight:
            maxX = max(min(1, start.maxX + dx), start.minX + minNormW)
            minY = min(max(0, start.minY + dy), start.maxY - minNormH)
        case .bottomLeft:
            minX = min(max(0, start.minX + dx), start.maxX - minNormW)
            maxY = max(min(1, start.maxY + dy), start.minY + minNormH)
        case .bottomRight:
            maxX = max(min(1, start.maxX + dx), start.minX + minNormW)
            maxY = max(min(1, start.maxY + dy), start.minY + minNormH)
        case .top:
            minY = min(max(0, start.minY + dy), start.maxY - minNormH)
        case .bottom:
            maxY = max(min(1, start.maxY + dy), start.minY + minNormH)
        case .left:
            minX = min(max(0, start.minX + dx), start.maxX - minNormW)
        case .right:
            maxX = max(min(1, start.maxX + dx), start.minX + minNormW)
        case .move:
            let w = start.width
            let h = start.height
            minX = min(max(0, start.minX + dx), 1.0 - w)
            minY = min(max(0, start.minY + dy), 1.0 - h)
            maxX = minX + w
            maxY = minY + h
        }

        cropRect = CGRect(x: minX, y: minY, width: maxX - minX, height: maxY - minY)
    }
}
