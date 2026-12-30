import SwiftUI
import Combine
import Photos
import PhotosUI
import UIKit
import UniformTypeIdentifiers
import VisionKit

/// Represents a selectable photo album (smart album or user album) in the attachment picker.
struct PhotoAlbumItem: Identifiable, Equatable {
    nonisolated static let recentsFallbackId = "__all_photos__"

    let id: String
    let title: String
    let collection: PHAssetCollection?
    let count: Int
    let coverAsset: PHAsset?
    let isRecents: Bool

    static func == (lhs: PhotoAlbumItem, rhs: PhotoAlbumItem) -> Bool {
        lhs.id == rhs.id &&
        lhs.title == rhs.title &&
        lhs.count == rhs.count &&
        lhs.coverAsset?.localIdentifier == rhs.coverAsset?.localIdentifier &&
        lhs.isRecents == rhs.isRecents
    }
}

/// Observes the photo library, enumerates albums (image-only), and exposes a lazy PHFetchResult
/// so large photo libraries scroll smoothly without an artificial item cap.
@MainActor
final class RecentPhotosModel: NSObject, ObservableObject, PHPhotoLibraryChangeObserver {
    @Published var authorization: PHAuthorizationStatus = PHPhotoLibrary.authorizationStatus(for: .readWrite)
    @Published var albums: [PhotoAlbumItem] = []
    @Published var selectedAlbumId: String = PhotoAlbumItem.recentsFallbackId
    @Published var currentFetchResult: PHFetchResult<PHAsset>? = nil
    @Published var reloadToken: UUID = UUID()

    private var albumLoadGeneration: Int = 0

    override init() {
        super.init()
        PHPhotoLibrary.shared().register(self)
    }

    deinit {
        PHPhotoLibrary.shared().unregisterChangeObserver(self)
    }

    var hasAccess: Bool { authorization == .authorized || authorization == .limited }

    var currentAlbum: PhotoAlbumItem? {
        albums.first(where: { $0.id == selectedAlbumId }) ?? albums.first
    }

    var isShowingRecents: Bool {
        currentAlbum?.isRecents ?? true
    }

    var currentAlbumTitle: String {
        currentAlbum?.title ?? String(localized: "最近项目")
    }

    var assetCount: Int {
        currentFetchResult?.count ?? 0
    }

    func asset(at index: Int) -> PHAsset? {
        guard let result = currentFetchResult, index >= 0, index < result.count else { return nil }
        return result.object(at: index)
    }

    nonisolated static func mediaFetchOptions() -> PHFetchOptions {
        let options = PHFetchOptions()
        options.predicate = NSPredicate(
            format: "mediaType == %d OR mediaType == %d",
            PHAssetMediaType.image.rawValue,
            PHAssetMediaType.video.rawValue
        )
        options.sortDescriptors = [NSSortDescriptor(key: "creationDate", ascending: false)]
        return options
    }

    /// 仅在已获得相册权限时静默加载最近照片；未授权时不自动弹窗，避免打断只想用文件/录音/拍照的用户。
    func start() {
        authorization = PHPhotoLibrary.authorizationStatus(for: .readWrite)
        if hasAccess {
            reload()
        }
    }

    func requestAccess() {
        Task { @MainActor in
            let status = await PHPhotoLibrary.requestAuthorization(for: .readWrite)
            self.authorization = status
            self.reload()
        }
    }

    func selectAlbum(_ album: PhotoAlbumItem) {
        guard hasAccess else { return }
        selectedAlbumId = album.id
        fetchAssetsForCurrentSelection(preferredCollection: album.collection)
    }

    func reload() {
        authorization = PHPhotoLibrary.authorizationStatus(for: .readWrite)
        guard hasAccess else {
            albums = []
            currentFetchResult = nil
            selectedAlbumId = PhotoAlbumItem.recentsFallbackId
            reloadToken = UUID()
            return
        }

        // 1. 立即加载当前选中相册（或全部图片）的照片结果，保证首屏秒开
        fetchAssetsForCurrentSelection(preferredCollection: currentAlbum?.collection)

        // 2. 后台扫描全部智能相簿与用户自定义相簿
        albumLoadGeneration += 1
        let gen = albumLoadGeneration
        let previouslySelectedId = selectedAlbumId
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            let discovered = Self.discoverImageAlbums()
            DispatchQueue.main.async {
                guard let self, self.albumLoadGeneration == gen else { return }
                self.albums = discovered
                if let existing = discovered.first(where: { $0.id == previouslySelectedId }) {
                    self.selectedAlbumId = existing.id
                    self.fetchAssetsForCurrentSelection(preferredCollection: existing.collection)
                } else if let recents = discovered.first {
                    self.selectedAlbumId = recents.id
                    self.fetchAssetsForCurrentSelection(preferredCollection: recents.collection)
                }
            }
        }
    }

    private func fetchAssetsForCurrentSelection(preferredCollection: PHAssetCollection?) {
        let options = Self.mediaFetchOptions()
        if let collection = preferredCollection {
            currentFetchResult = PHAsset.fetchAssets(in: collection, options: options)
        } else {
            currentFetchResult = PHAsset.fetchAssets(with: options)
        }
        reloadToken = UUID()
    }

    private nonisolated static func discoverImageAlbums() -> [PhotoAlbumItem] {
        let mediaOptions = mediaFetchOptions()
        var smartItems: [PhotoAlbumItem] = []
        var seenCollectionIDs: Set<String> = []
        var hasRecents = false

        let smartSubtypes: [(PHAssetCollectionSubtype, Bool)] = [
            (.smartAlbumUserLibrary, true),
            (.smartAlbumVideos, false),
            (.smartAlbumFavorites, false),
            (.smartAlbumScreenshots, false),
            (.smartAlbumSelfPortraits, false),
            (.smartAlbumLivePhotos, false),
            (.smartAlbumPanoramas, false)
        ]

        for (subtype, isRecents) in smartSubtypes {
            let fetched = PHAssetCollection.fetchAssetCollections(with: .smartAlbum, subtype: subtype, options: nil)
            fetched.enumerateObjects { collection, _, _ in
                guard seenCollectionIDs.insert(collection.localIdentifier).inserted else { return }
                let assets = PHAsset.fetchAssets(in: collection, options: mediaOptions)
                if assets.count == 0 && !isRecents { return }
                let title: String
                if isRecents {
                    hasRecents = true
                    title = String(localized: "最近项目")
                } else {
                    title = collection.localizedTitle?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
                        ? (collection.localizedTitle ?? "")
                        : String(localized: "未命名相簿")
                }
                smartItems.append(PhotoAlbumItem(
                    id: collection.localIdentifier,
                    title: title,
                    collection: collection,
                    count: assets.count,
                    coverAsset: assets.firstObject,
                    isRecents: isRecents
                ))
            }
        }

        if !hasRecents {
            let allMedia = PHAsset.fetchAssets(with: mediaOptions)
            smartItems.insert(PhotoAlbumItem(
                id: PhotoAlbumItem.recentsFallbackId,
                title: String(localized: "最近项目"),
                collection: nil,
                count: allMedia.count,
                coverAsset: allMedia.firstObject,
                isRecents: true
            ), at: 0)
        }

        // 用户自定义相簿 + 同步相簿，按最新照片/视频时间倒序
        var userEntries: [(item: PhotoAlbumItem, latestDate: Date)] = []
        let userSubtypes: [PHAssetCollectionSubtype] = [.albumRegular, .albumSyncedAlbum, .albumImported]
        for subtype in userSubtypes {
            let fetched = PHAssetCollection.fetchAssetCollections(with: .album, subtype: subtype, options: nil)
            fetched.enumerateObjects { collection, _, _ in
                guard seenCollectionIDs.insert(collection.localIdentifier).inserted else { return }
                let assets = PHAsset.fetchAssets(in: collection, options: mediaOptions)
                guard assets.count > 0 else { return }
                let title = collection.localizedTitle?.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty == false
                    ? (collection.localizedTitle ?? "")
                    : String(localized: "未命名相簿")
                let cover = assets.firstObject
                let item = PhotoAlbumItem(
                    id: collection.localIdentifier,
                    title: title,
                    collection: collection,
                    count: assets.count,
                    coverAsset: cover,
                    isRecents: false
                )
                userEntries.append((item, cover?.creationDate ?? .distantPast))
            }
        }

        userEntries.sort { a, b in
            if a.latestDate != b.latestDate {
                return a.latestDate > b.latestDate
            }
            return a.item.title.localizedCaseInsensitiveCompare(b.item.title) == .orderedAscending
        }

        return smartItems + userEntries.map(\.item)
    }

    nonisolated func photoLibraryDidChange(_ changeInstance: PHChange) {
        Task { @MainActor in self.reload() }
    }
}

/// Square thumbnail of a photo-library asset with request cancellation for fast scrolling.
private struct PhotoThumbnail: View {
    let asset: PHAsset
    let manager: PHCachingImageManager
    var targetPoints: CGFloat = 120

    @Environment(\.displayScale) private var displayScale
    @State private var image: UIImage?
    @State private var loadedAssetId: String?
    @State private var requestID: PHImageRequestID = PHInvalidImageRequestID

    var body: some View {
        Color(uiColor: .secondarySystemBackground)
            .aspectRatio(1, contentMode: .fit)
            .overlay {
                if let image {
                    Image(uiImage: image)
                        .resizable()
                        .scaledToFill()
                }
            }
            .clipped()
            .contentShape(Rectangle())
            .task(id: asset.localIdentifier) {
                load()
            }
            .onDisappear {
                cancelPending()
            }
    }

    private func load() {
        let currentId = asset.localIdentifier
        if loadedAssetId == currentId && image != nil { return }
        cancelPending()
        if loadedAssetId != currentId {
            image = nil
            loadedAssetId = currentId
        }
        let targetSide = targetPoints * max(displayScale, 1)
        let target = CGSize(width: targetSide, height: targetSide)
        let options = PHImageRequestOptions()
        options.deliveryMode = .opportunistic
        options.resizeMode = .fast
        options.isNetworkAccessAllowed = true
        requestID = manager.requestImage(for: asset, targetSize: target, contentMode: .aspectFill, options: options) { img, _ in
            guard let img else { return }
            DispatchQueue.main.async {
                if loadedAssetId == currentId {
                    image = img
                }
            }
        }
    }

    private func cancelPending() {
        if requestID != PHInvalidImageRequestID {
            manager.cancelImageRequest(requestID)
            requestID = PHInvalidImageRequestID
        }
    }
}

/// Formats video duration in seconds as `0:15` or `1:02:30`.
private func formatPickerVideoDuration(_ seconds: TimeInterval) -> String {
    let total = max(0, Int(seconds.rounded()))
    let hours = total / 3600
    let minutes = (total % 3600) / 60
    let secs = total % 60
    if hours > 0 {
        return String(format: "%d:%02d:%02d", hours, minutes, secs)
    }
    return String(format: "%d:%02d", minutes, secs)
}

/// A single cell in the media grid with selection badge, optional video duration tag, and clean touch boundaries.
private struct PhotoGridCell: View {
    let asset: PHAsset
    let isSelected: Bool
    let selectionOrder: Int?
    let imageManager: PHCachingImageManager
    let onToggle: () -> Void

    var body: some View {
        Button(action: onToggle) {
            PhotoThumbnail(asset: asset, manager: imageManager)
                .overlay(alignment: .bottomTrailing) {
                    if asset.mediaType == .video {
                        Text(formatPickerVideoDuration(asset.duration))
                            .font(.system(size: 10, weight: .medium))
                            .monospacedDigit()
                            .foregroundColor(.white)
                            .padding(.horizontal, 4)
                            .padding(.vertical, 1.5)
                            .background(Color.black.opacity(0.62), in: RoundedRectangle(cornerRadius: 4, style: .continuous))
                            .padding(4)
                    }
                }
                .overlay(Color.black.opacity(isSelected ? 0.25 : 0))
                .overlay(alignment: .topTrailing) {
                    ZStack {
                        if let selectionOrder {
                            Circle()
                                .fill(Color.blue)
                            Circle()
                                .stroke(Color.white, lineWidth: 1.5)
                            Text("\(selectionOrder + 1)")
                                .font(.system(size: 12, weight: .bold))
                                .foregroundColor(.white)
                        } else {
                            Circle()
                                .fill(Color.black.opacity(0.35))
                            Circle()
                                .stroke(Color.white.opacity(0.9), lineWidth: 1.5)
                        }
                    }
                    .frame(width: 22, height: 22)
                    .shadow(color: Color.black.opacity(0.35), radius: 2, x: 0, y: 1)
                    .padding(6)
                }
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                .contentShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
    }
}

/// Full-height pull-up sheet behind the chat "+" button: quick action tiles in Recents,
/// WeChat-style album switcher in the navigation title, and lazy photo + video grid
/// with dual-track slot limits and cross-album multi-selection.
struct AttachmentPickerSheet: View {
    let remainingImageSlots: Int
    var remainingFileSlots: Int = AttachmentRules.maxFilesPerMessage
    /// Called with the selected photos/videos (in selection order); the sheet dismisses itself first.
    let onPhotosPicked: ([PHAsset]) -> Void
    /// Called when the user finishes quick-editing a photo inside the picker; original album asset is untouched.
    var onEditedImagesPicked: (([UIImage]) -> Void)? = nil
    let onOpenAudioRecorder: () -> Void
    let onOpenCamera: () -> Void
    let onOpenDocumentScanner: () -> Void
    let onFilesPicked: ([URL]) -> Void
    var canScheduleSend: Bool = false
    var onOpenScheduleSend: (() -> Void)? = nil

    @Environment(\.dismiss) private var dismiss
    @Environment(\.colorScheme) private var colorScheme
    @StateObject private var photos = RecentPhotosModel()
    @State private var selected: [String] = []                // PHAsset.localIdentifier, in selection order
    @State private var selectedAssetMap: [String: PHAsset] = [:] // Preserves PHAsset references across album switches
    @State private var showAlbumDrawer = false
    @State private var showFileImporter = false
    @State private var hasConfirmedSelection = false
    @State private var slideSession: PhotoSlideSelectionSession? = nil
    @State private var lastSlideEndTime: CFTimeInterval = 0
    @State private var editingImage: QuickEditableImage? = nil
    @State private var isLoadingImageForEdit = false
    private let imageManager = PHCachingImageManager()

    private struct PhotoSlideSelectionSession {
        let anchorIndex: Int
        let isSelecting: Bool
        let baselineSelected: [String]
        let baselineAssetMap: [String: PHAsset]
        var lastTargetIndex: Int?
        var hitLimitNotified: Bool
    }

    private let columns = Array(repeating: GridItem(.flexible(), spacing: 6), count: 4)
    private let gridTopAnchorId = "attachment_grid_top"

    private var leadingTileCount: Int {
        var count = 0
        if photos.isShowingRecents {
            count += 3 // fileTile, recordAudioTile, cameraTile
            if VNDocumentCameraViewController.isSupported {
                count += 1 // documentScannerTile
            }
            if canScheduleSend && onOpenScheduleSend != nil {
                count += 1 // scheduleTile (Row 2 Col 1)
            }
        }
        if !photos.hasAccess {
            count += 1
        }
        return count
    }

    var body: some View {
        // Same structure as NewConversationSheet (NavigationStack + inline title) so the title
        // sits at the same distance from the drag indicator.
        NavigationStack {
            content
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .principal) {
                        albumTitleTrigger
                    }
                }
        }
        .presentationDetents([.large])
        .presentationDragIndicator(.visible)
        .onAppear { photos.start() }
        .fileImporter(
            isPresented: $showFileImporter,
            allowedContentTypes: [.item],
            allowsMultipleSelection: true
        ) { result in
            if case .success(let urls) = result, !urls.isEmpty {
                dismiss()
                onFilesPicked(urls)
            }
        }
        .fullScreenCover(item: $editingImage) { item in
            QuickImageEditorView(
                image: item.image,
                confirmTitle: String(localized: "添加"),
                onCancel: {
                    editingImage = nil
                },
                onComplete: { edited in
                    guard !hasConfirmedSelection else {
                        editingImage = nil
                        return
                    }
                    hasConfirmedSelection = true
                    editingImage = nil
                    dismiss()
                    onEditedImagesPicked?([edited])
                }
            )
        }
    }

    @ViewBuilder
    private var albumTitleTrigger: some View {
        if photos.hasAccess && photos.albums.count > 1 {
            Button {
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                withAnimation(.spring(response: 0.32, dampingFraction: 0.86)) {
                    showAlbumDrawer.toggle()
                }
            } label: {
                HStack(spacing: 5) {
                    Text(photos.currentAlbumTitle)
                        .font(.system(size: 16.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    Image(systemName: "chevron.down")
                        .font(.system(size: 11, weight: .bold))
                        .foregroundColor(.secondary)
                        .rotationEffect(.degrees(showAlbumDrawer ? 180 : 0))
                        .animation(.spring(response: 0.28, dampingFraction: 0.82), value: showAlbumDrawer)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 5)
                .contentShape(Capsule())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(String(localized: "切换相册，当前：\(photos.currentAlbumTitle)"))
        } else {
            Text(photos.currentAlbumTitle)
                .font(.system(size: 17, weight: .semibold))
                .foregroundColor(.primary)
                .lineLimit(1)
        }
    }

    private var content: some View {
        let _ = photos.reloadToken
        return GeometryReader { geo in
            ScrollViewReader { proxy in
                ZStack(alignment: .top) {
                    ScrollView {
                        Color.clear
                            .frame(height: 0)
                            .id(gridTopAnchorId)

                        if photos.authorization == .limited {
                            limitedBanner
                        }

                        if photos.hasAccess && photos.assetCount == 0 && !photos.isShowingRecents {
                            VStack(spacing: 10) {
                                Image(systemName: "photo.on.rectangle.angled")
                                    .font(.system(size: 32))
                                    .foregroundColor(.secondary)
                                Text("该相册暂无内容")
                                    .font(.system(size: 14, weight: .medium))
                                    .foregroundColor(.secondary)
                            }
                            .frame(maxWidth: .infinity)
                            .padding(.top, 80)
                        } else {
                            LazyVGrid(columns: columns, spacing: 6) {
                                if photos.isShowingRecents {
                                    fileTile
                                    recordAudioTile
                                    if VNDocumentCameraViewController.isSupported {
                                        documentScannerTile
                                    }
                                    cameraTile
                                    if canScheduleSend, onOpenScheduleSend != nil {
                                        scheduleTile
                                    }
                                }
                                if !photos.hasAccess {
                                    permissionTile
                                } else {
                                    ForEach(0..<photos.assetCount, id: \.self) { index in
                                        if let asset = photos.asset(at: index) {
                                            let order = selected.firstIndex(of: asset.localIdentifier)
                                            PhotoGridCell(
                                                asset: asset,
                                                isSelected: order != nil,
                                                selectionOrder: order,
                                                imageManager: imageManager
                                            ) {
                                                toggleSelection(for: asset)
                                            }
                                            .id("\(photos.selectedAlbumId)_\(asset.localIdentifier)")
                                        }
                                    }
                                }
                            }
                            .background {
                                PhotoGridSlideSelectBridge(
                                    isEnabled: photos.hasAccess && photos.assetCount > 0 && !showAlbumDrawer,
                                    albumId: photos.selectedAlbumId,
                                    leadingTileCount: leadingTileCount,
                                    assetCount: photos.assetCount,
                                    columnCount: 4,
                                    spacing: 6,
                                    onBegin: { anchorIndex in
                                        beginSlideSelection(at: anchorIndex)
                                    },
                                    onUpdate: { targetIndex in
                                        updateSlideSelection(to: targetIndex)
                                    },
                                    onEnd: {
                                        endSlideSelection()
                                    }
                                )
                            }
                            .padding(.horizontal, 12)
                            .padding(.top, 8)
                            .padding(.bottom, selected.isEmpty ? 16 : 84)
                        }
                    }
                    .background(Color(uiColor: .systemBackground))

                    // WeChat-style slide-down album drawer
                    if showAlbumDrawer {
                        Color.black.opacity(0.32)
                            .ignoresSafeArea()
                            .transition(.opacity)
                            .onTapGesture {
                                withAnimation(.spring(response: 0.3, dampingFraction: 0.88)) {
                                    showAlbumDrawer = false
                                }
                            }
                            .zIndex(1)

                        albumDrawerList(maxHeight: min(geo.size.height * 0.66, 520)) { album in
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            photos.selectAlbum(album)
                            withAnimation(.spring(response: 0.3, dampingFraction: 0.88)) {
                                showAlbumDrawer = false
                            }
                            withAnimation(.easeOut(duration: 0.18)) {
                                proxy.scrollTo(gridTopAnchorId, anchor: .top)
                            }
                        }
                        .transition(.move(edge: .top).combined(with: .opacity))
                        .zIndex(2)
                    }
                }
                .clipped()
                // The confirm button floats centered over the grid once photos are selected.
                .overlay(alignment: .bottom) {
                    if !selected.isEmpty && !showAlbumDrawer {
                        footer
                            .padding(.bottom, 4)
                            .transition(.scale(scale: 0.9).combined(with: .opacity))
                    }
                }
                .animation(.easeOut(duration: 0.18), value: selected.isEmpty || showAlbumDrawer)
            }
        }
        .background(Color(uiColor: .systemBackground))
    }

    private func canSelectAsset(_ asset: PHAsset, ids: [String], map: [String: PHAsset]) -> Bool {
        if asset.mediaType == .video {
            let videoCount = ids.reduce(0) { $0 + (map[$1]?.mediaType == .video ? 1 : 0) }
            return videoCount < remainingFileSlots
        }
        let imageCount = ids.reduce(0) { $0 + (map[$1]?.mediaType == .video ? 0 : 1) }
        return imageCount < remainingImageSlots
    }

    private func toggleSelection(for asset: PHAsset) {
        guard slideSession == nil, CACurrentMediaTime() - lastSlideEndTime > 0.12 else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        if let order = selected.firstIndex(of: asset.localIdentifier) {
            selected.remove(at: order)
            selectedAssetMap.removeValue(forKey: asset.localIdentifier)
        } else if canSelectAsset(asset, ids: selected, map: selectedAssetMap) {
            selected.append(asset.localIdentifier)
            selectedAssetMap[asset.localIdentifier] = asset
        } else {
            UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
        }
    }

    private func beginSlideSelection(at anchorIndex: Int) {
        guard let anchorAsset = photos.asset(at: anchorIndex) else { return }
        let isSelecting = !selected.contains(anchorAsset.localIdentifier)
        slideSession = PhotoSlideSelectionSession(
            anchorIndex: anchorIndex,
            isSelecting: isSelecting,
            baselineSelected: selected,
            baselineAssetMap: selectedAssetMap,
            lastTargetIndex: nil,
            hitLimitNotified: false
        )
        updateSlideSelection(to: anchorIndex)
    }

    private func updateSlideSelection(to targetIndex: Int) {
        guard var session = slideSession else { return }
        let clampedTarget = min(max(targetIndex, 0), max(0, photos.assetCount - 1))
        guard session.lastTargetIndex != clampedTarget else { return }
        session.lastTargetIndex = clampedTarget

        let step = clampedTarget >= session.anchorIndex ? 1 : -1
        let orderedIndices = stride(from: session.anchorIndex, through: clampedTarget, by: step)

        var nextSelected = session.baselineSelected
        var nextAssetMap = session.baselineAssetMap
        var didHitLimit = false

        if session.isSelecting {
            var existing = Set(nextSelected)
            for idx in orderedIndices {
                guard let asset = photos.asset(at: idx) else { continue }
                let id = asset.localIdentifier
                if existing.contains(id) { continue }
                if canSelectAsset(asset, ids: nextSelected, map: nextAssetMap) {
                    nextSelected.append(id)
                    existing.insert(id)
                    nextAssetMap[id] = asset
                } else {
                    didHitLimit = true
                }
            }
        } else {
            var removeIds = Set<String>()
            for idx in orderedIndices {
                if let asset = photos.asset(at: idx) {
                    removeIds.insert(asset.localIdentifier)
                }
            }
            nextSelected = session.baselineSelected.filter { !removeIds.contains($0) }
            nextAssetMap = session.baselineAssetMap.filter { !removeIds.contains($0.key) }
        }

        let didChange = nextSelected != selected
        if didChange {
            selected = nextSelected
            selectedAssetMap = nextAssetMap
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
        }

        if didHitLimit {
            if !session.hitLimitNotified {
                session.hitLimitNotified = true
                UIImpactFeedbackGenerator(style: .rigid).impactOccurred()
            }
        } else {
            session.hitLimitNotified = false
        }

        slideSession = session
    }

    private func endSlideSelection() {
        guard slideSession != nil else { return }
        slideSession = nil
        lastSlideEndTime = CACurrentMediaTime()
    }

    private func albumDrawerList(
        maxHeight: CGFloat,
        onSelect: @escaping (PhotoAlbumItem) -> Void
    ) -> some View {
        ScrollView {
            LazyVStack(spacing: 0) {
                ForEach(Array(photos.albums.enumerated()), id: \.element.id) { idx, album in
                    Button {
                        onSelect(album)
                    } label: {
                        HStack(spacing: 12) {
                            Group {
                                if let cover = album.coverAsset {
                                    PhotoThumbnail(asset: cover, manager: imageManager, targetPoints: 60)
                                } else {
                                    ZStack {
                                        Color(uiColor: .secondarySystemBackground)
                                        Image(systemName: "photo.on.rectangle")
                                            .font(.system(size: 18))
                                            .foregroundColor(.secondary)
                                    }
                                }
                            }
                            .frame(width: 52, height: 52)
                            .clipShape(RoundedRectangle(cornerRadius: 8, style: .continuous))

                            VStack(alignment: .leading, spacing: 3) {
                                Text(album.title)
                                    .font(.system(size: 15.5, weight: .medium))
                                    .foregroundColor(.primary)
                                    .lineLimit(1)
                                Text("\(album.count)")
                                    .font(.system(size: 13))
                                    .foregroundColor(.secondary)
                            }

                            Spacer(minLength: 8)

                            if album.id == photos.selectedAlbumId {
                                Image(systemName: "checkmark")
                                    .font(.system(size: 14, weight: .semibold))
                                    .foregroundColor(.blue)
                            }
                        }
                        .padding(.horizontal, 16)
                        .padding(.vertical, 9)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)

                    if idx < photos.albums.count - 1 {
                        Divider()
                            .padding(.leading, 80)
                    }
                }
            }
            .padding(.vertical, 6)
        }
        .frame(maxHeight: maxHeight)
        .background(Color(uiColor: .systemBackground))
        .clipShape(
            UnevenRoundedRectangle(
                topLeadingRadius: 0,
                bottomLeadingRadius: 18,
                bottomTrailingRadius: 18,
                topTrailingRadius: 0,
                style: .continuous
            )
        )
        .shadow(color: Color.black.opacity(0.14), radius: 14, x: 0, y: 6)
    }
    
    private var limitedBanner: some View {
        HStack {
            Text("已允许访问部分照片和视频")
                .font(.system(size: 13))
                .foregroundColor(.secondary)
            Spacer()
            Button("管理") {
                if let vc = Self.topViewController() {
                    PHPhotoLibrary.shared().presentLimitedLibraryPicker(from: vc)
                }
            }
            .font(.system(size: 13, weight: .semibold))
            .tint(.blue)
        }
        .padding(.horizontal, 16)
        .padding(.top, 4)
    }
    
    private var fileTile: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            showFileImporter = true
        } label: {
            VStack(spacing: 4) {
                Image(systemName: "paperclip")
                    .font(.system(size: 26, weight: .regular))
                    .frame(height: 32)
                Text("文件")
                    .font(.system(size: 13, weight: .medium))
            }
            .foregroundColor(.primary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(uiColor: .secondarySystemBackground))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
    }
    
    private var recordAudioTile: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            onOpenAudioRecorder()
        } label: {
            VStack(spacing: 4) {
                Image(systemName: "mic")
                    .font(.system(size: 26, weight: .regular))
                    .frame(height: 32)
                Text("录音")
                    .font(.system(size: 13, weight: .medium))
            }
            .foregroundColor(.primary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(uiColor: .secondarySystemBackground))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
    }
    
    private var documentScannerTile: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            onOpenDocumentScanner()
        } label: {
            VStack(spacing: 4) {
                Image(systemName: "doc.viewfinder")
                    .font(.system(size: 26, weight: .regular))
                    .frame(height: 32)
                Text("文稿")
                    .font(.system(size: 13, weight: .medium))
            }
            .foregroundColor(.primary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(uiColor: .secondarySystemBackground))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
    }
    
    private var cameraTile: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            onOpenCamera()
        } label: {
            VStack(spacing: 4) {
                Image(systemName: "camera")
                    .font(.system(size: 26, weight: .regular))
                    .frame(height: 32)
                Text("相机")
                    .font(.system(size: 13, weight: .medium))
            }
            .foregroundColor(.primary)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color(uiColor: .secondarySystemBackground))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
        }
        .buttonStyle(.plain)
    }

    private var scheduleTile: some View {
        Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            dismiss()
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.25) {
                onOpenScheduleSend?()
            }
        } label: {
            VStack(spacing: 4) {
                Image(systemName: "clock.badge.checkmark")
                    .font(.system(size: 26, weight: .regular))
                    .foregroundStyle(Color.indigo)
                    .frame(height: 32)
                Text("定时发送")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundColor(.primary)
                    .lineLimit(1)
                    .minimumScaleFactor(0.84)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.indigo.opacity(colorScheme == .dark ? 0.16 : 0.08))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Color.indigo.opacity(colorScheme == .dark ? 0.34 : 0.22), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(String(localized: "定时发送"))
    }
    
    private var permissionTile: some View {
        let isDenied = photos.authorization == .denied || photos.authorization == .restricted
        return Button {
            UIImpactFeedbackGenerator(style: .light).impactOccurred()
            if photos.authorization == .notDetermined {
                photos.requestAccess()
            } else if let url = URL(string: UIApplication.openSettingsURLString) {
                UIApplication.shared.open(url)
            }
        } label: {
            VStack(spacing: 4) {
                Image(systemName: isDenied ? "gearshape" : "photo.on.rectangle")
                    .font(.system(size: 26, weight: .regular))
                    .frame(height: 32)
                Text(isDenied ? String(localized: "开启相册权限") : String(localized: "访问最近照片"))
                    .font(.system(size: 13, weight: .medium))
                    .multilineTextAlignment(.center)
                    .lineLimit(1)
                    .minimumScaleFactor(0.76)
                    .padding(.horizontal, 4)
            }
            .foregroundColor(.blue)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Color.blue.opacity(colorScheme == .dark ? 0.16 : 0.08))
            .aspectRatio(1, contentMode: .fit)
            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .stroke(Color.blue.opacity(colorScheme == .dark ? 0.36 : 0.22), lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
        .accessibilityLabel(isDenied ? String(localized: "前往系统设置开启相册权限") : String(localized: "授权访问相册以选择最近照片"))
    }
    
    private var singleEditableImageAsset: PHAsset? {
        guard onEditedImagesPicked != nil,
              selected.count == 1,
              let id = selected.first,
              let asset = selectedAssetMap[id],
              asset.mediaType == .image else {
            return nil
        }
        return asset
    }

    private func openQuickEditorForSelection() {
        guard !isLoadingImageForEdit, !hasConfirmedSelection,
              let asset = singleEditableImageAsset else { return }
        UIImpactFeedbackGenerator(style: .light).impactOccurred()
        isLoadingImageForEdit = true
        Task { @MainActor in
            let loaded = await PhotoAssetLoader.loadImage(asset, maxDimension: 2048)
            isLoadingImageForEdit = false
            guard !hasConfirmedSelection, let img = loaded else { return }
            editingImage = QuickEditableImage(image: img)
        }
    }

    private func confirmSelection() {
        guard !hasConfirmedSelection, !selected.isEmpty else { return }
        hasConfirmedSelection = true
        UIImpactFeedbackGenerator(style: .medium).impactOccurred()
        let picked = selected.compactMap { selectedAssetMap[$0] }
        dismiss()
        onPhotosPicked(picked)
    }

    private var footer: some View {
        let canQuickEdit = singleEditableImageAsset != nil
        return GlassEffectContainerCompat(spacing: 10) {
            // Keep the primary "添加 (N)" pill mathematically pinned to horizontal center
            // regardless of whether the leading "编辑" pill is visible. Each button carries
            // a 5pt horizontal / 8pt vertical hit-target guard outside its glass rim so
            // visual spacing between capsules stays 10pt while off-center taps never fall
            // through to underlying photo cells (and far left/right photo tiles stay tappable).
            CenteredPrimaryFooterLayout(spacing: 0, edgeInset: 8) {
                if canQuickEdit {
                    Button(action: openQuickEditorForSelection) {
                        ViewThatFits(in: .horizontal) {
                            quickEditPillLabel(fontSize: 16, iconSpacing: 5, horizontalPadding: 16, showTitle: true)
                            quickEditPillLabel(fontSize: 14.5, iconSpacing: 4, horizontalPadding: 12, showTitle: true)
                            quickEditPillLabel(fontSize: 17, iconSpacing: 0, horizontalPadding: 0, showTitle: false)
                        }
                        .padding(.horizontal, 5)
                        .padding(.vertical, 8)
                        .background(Color.black.opacity(0.001), in: Capsule())
                        .contentShape(Capsule())
                    }
                    .buttonStyle(.plain)
                    .disabled(isLoadingImageForEdit)
                    .accessibilityLabel(String(localized: "编辑"))
                    .transition(.scale(scale: 0.88, anchor: .trailing).combined(with: .opacity))
                }

                Button(action: confirmSelection) {
                    Text("添加 (\(selected.count))")
                        .font(.system(size: 16, weight: .semibold))
                        .monospacedDigit()
                        .foregroundStyle(.white)
                        .lineLimit(1)
                        .padding(.horizontal, 32)
                        .padding(.vertical, 13)
                        .frame(minWidth: 144, minHeight: 48)
                        .background(Color.blue.opacity(0.001), in: Capsule())
                        .contentShape(Capsule())
                        .mgyGlassCapsule(tint: .blue)
                        .contentShape(Capsule())
                        .padding(.horizontal, 5)
                        .padding(.vertical, 8)
                        .background(Color.black.opacity(0.001), in: Capsule())
                        .contentShape(Capsule())
                }
                .buttonStyle(.plain)
                .contentShape(Capsule())
                .layoutValue(key: IsPrimaryFooterActionKey.self, value: true)
            }
        }
        .animation(.spring(response: 0.28, dampingFraction: 0.86), value: canQuickEdit)
    }

    @ViewBuilder
    private func quickEditPillLabel(
        fontSize: CGFloat,
        iconSpacing: CGFloat,
        horizontalPadding: CGFloat,
        showTitle: Bool
    ) -> some View {
        HStack(spacing: iconSpacing) {
            if isLoadingImageForEdit {
                ProgressView()
                    .controlSize(.small)
            } else {
                Image(systemName: "pencil.tip.crop.circle")
                    .font(.system(size: fontSize, weight: .semibold))
            }
            if showTitle {
                Text("编辑")
                    .font(.system(size: fontSize, weight: .semibold))
                    .lineLimit(1)
            }
        }
        .foregroundStyle(.primary)
        .padding(.horizontal, horizontalPadding)
        .padding(.vertical, 13)
        .frame(minWidth: showTitle ? nil : 48, minHeight: 48)
        .fixedSize(horizontal: true, vertical: false)
        .background(Color.primary.opacity(0.001), in: Capsule())
        .contentShape(Capsule())
        .mgyGlassCapsule()
        .contentShape(Capsule())
    }
    
    private static func topViewController() -> UIViewController? {
        let scenes = UIApplication.shared.connectedScenes.compactMap { $0 as? UIWindowScene }
        let scene = scenes.first(where: { $0.activationState == .foregroundActive }) ?? scenes.first
        var top = scene?.windows.first(where: { $0.isKeyWindow })?.rootViewController
        while let presented = top?.presentedViewController { top = presented }
        return top
    }
}

private struct IsPrimaryFooterActionKey: LayoutValueKey {
    static let defaultValue: Bool = false
}

/// Pins the primary footer action ("添加 (N)") to exact horizontal center while placing any
/// leading secondary action ("编辑") immediately to its left within the remaining leading space,
/// so the primary button's position and size never shift when single-image quick edit toggles.
private struct CenteredPrimaryFooterLayout: Layout {
    let spacing: CGFloat
    let edgeInset: CGFloat

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        guard let primary = subviews.first(where: { $0[IsPrimaryFooterActionKey.self] }) ?? subviews.last else {
            return .zero
        }
        let availableWidth = proposal.width ?? 0
        let primaryProposal: ProposedViewSize = availableWidth > 0
            ? ProposedViewSize(width: max(0, availableWidth - edgeInset * 2), height: nil)
            : .unspecified
        let primarySize = primary.sizeThatFits(primaryProposal)
        var maxHeight = primarySize.height

        if let secondary = subviews.first(where: { !$0[IsPrimaryFooterActionKey.self] }),
           subviews.count > 1 {
            let leadingBudget = availableWidth > 0
                ? max(0, (availableWidth - primarySize.width) / 2 - spacing - edgeInset)
                : .infinity
            let secondaryProposal: ProposedViewSize = leadingBudget.isFinite
                ? ProposedViewSize(width: leadingBudget, height: nil)
                : .unspecified
            let secondarySize = secondary.sizeThatFits(secondaryProposal)
            maxHeight = max(maxHeight, secondarySize.height)
        }

        let resolvedWidth = availableWidth > 0 ? availableWidth : primarySize.width
        return CGSize(width: resolvedWidth, height: maxHeight)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        guard let primary = subviews.first(where: { $0[IsPrimaryFooterActionKey.self] }) ?? subviews.last else {
            return
        }
        let primaryProposal = ProposedViewSize(width: max(0, bounds.width - edgeInset * 2), height: nil)
        let primarySize = primary.sizeThatFits(primaryProposal)
        let primaryMinX = bounds.midX - primarySize.width / 2

        primary.place(
            at: CGPoint(x: bounds.midX, y: bounds.midY),
            anchor: .center,
            proposal: ProposedViewSize(primarySize)
        )

        if let secondary = subviews.first(where: { !$0[IsPrimaryFooterActionKey.self] }),
           subviews.count > 1 {
            let leadingBudget = max(0, primaryMinX - bounds.minX - spacing - edgeInset)
            let secondaryProposal = ProposedViewSize(width: leadingBudget, height: nil)
            let secondarySize = secondary.sizeThatFits(secondaryProposal)
            secondary.place(
                at: CGPoint(x: primaryMinX - spacing, y: bounds.midY),
                anchor: .trailing,
                proposal: ProposedViewSize(width: leadingBudget, height: secondarySize.height)
            )
        }
    }
}

/// Bridges a horizontal-initiated pan gesture onto the enclosing SwiftUI `UIScrollView`
/// so users can swipe sideways on any photo cell to enter multi-selection mode, then sweep
/// in any direction (with automatic edge scrolling) without conflicting with vertical scrolling
/// or sheet pull-down dismissal.
private struct PhotoGridSlideSelectBridge: UIViewRepresentable {
    let isEnabled: Bool
    let albumId: String
    let leadingTileCount: Int
    let assetCount: Int
    let columnCount: Int
    let spacing: CGFloat
    let onBegin: (Int) -> Void
    let onUpdate: (Int) -> Void
    let onEnd: () -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(
            isEnabled: isEnabled,
            albumId: albumId,
            leadingTileCount: leadingTileCount,
            assetCount: assetCount,
            columnCount: columnCount,
            spacing: spacing,
            onBegin: onBegin,
            onUpdate: onUpdate,
            onEnd: onEnd
        )
    }

    func makeUIView(context: Context) -> AnchorView {
        let view = AnchorView()
        view.backgroundColor = .clear
        view.isUserInteractionEnabled = false
        view.coordinator = context.coordinator
        context.coordinator.anchorView = view
        return view
    }

    func updateUIView(_ uiView: AnchorView, context: Context) {
        let coordinator = context.coordinator
        let contextChanged = coordinator.albumId != albumId || coordinator.assetCount != assetCount
        coordinator.isEnabled = isEnabled
        coordinator.albumId = albumId
        coordinator.leadingTileCount = leadingTileCount
        coordinator.assetCount = assetCount
        coordinator.columnCount = columnCount
        coordinator.spacing = spacing
        coordinator.onBegin = onBegin
        coordinator.onUpdate = onUpdate
        coordinator.onEnd = onEnd
        coordinator.anchorView = uiView

        if coordinator.scrollView == nil {
            uiView.attachIfNeeded()
        }
        if !isEnabled || contextChanged {
            coordinator.cancelActiveSlide()
        }
    }

    static func dismantleUIView(_ uiView: AnchorView, coordinator: Coordinator) {
        coordinator.detach()
    }

    final class AnchorView: UIView {
        weak var coordinator: Coordinator?

        override func didMoveToSuperview() {
            super.didMoveToSuperview()
            attachIfNeeded()
        }

        override func didMoveToWindow() {
            super.didMoveToWindow()
            attachIfNeeded()
        }

        func attachIfNeeded() {
            guard window != nil else { return }
            var cursor = superview
            while let current = cursor {
                if let sv = current as? UIScrollView {
                    coordinator?.attach(to: sv, anchorView: self)
                    return
                }
                cursor = current.superview
            }
        }
    }

    @MainActor
    final class Coordinator: NSObject, UIGestureRecognizerDelegate {
        var isEnabled: Bool
        var albumId: String
        var leadingTileCount: Int
        var assetCount: Int
        var columnCount: Int
        var spacing: CGFloat
        var onBegin: (Int) -> Void
        var onUpdate: (Int) -> Void
        var onEnd: () -> Void

        weak var scrollView: UIScrollView?
        weak var anchorView: UIView?
        private var slidePanGesture: UIPanGestureRecognizer?

        private var pendingAnchorIndex: Int?
        private var activeAnchorIndex: Int?
        private var isSlideActive = false

        private var displayLink: CADisplayLink?
        private var autoScrollSpeed: CGFloat = 0
        private var lastTickTimestamp: CFTimeInterval = 0

        init(
            isEnabled: Bool,
            albumId: String,
            leadingTileCount: Int,
            assetCount: Int,
            columnCount: Int,
            spacing: CGFloat,
            onBegin: @escaping (Int) -> Void,
            onUpdate: @escaping (Int) -> Void,
            onEnd: @escaping () -> Void
        ) {
            self.isEnabled = isEnabled
            self.albumId = albumId
            self.leadingTileCount = leadingTileCount
            self.assetCount = assetCount
            self.columnCount = columnCount
            self.spacing = spacing
            self.onBegin = onBegin
            self.onUpdate = onUpdate
            self.onEnd = onEnd
        }

        func attach(to sv: UIScrollView, anchorView: UIView) {
            if scrollView === sv {
                self.anchorView = anchorView
                return
            }
            detach()
            scrollView = sv
            self.anchorView = anchorView
            let pan = UIPanGestureRecognizer(target: self, action: #selector(handleSlidePan(_:)))
            pan.maximumNumberOfTouches = 1
            pan.cancelsTouchesInView = true
            pan.delegate = self
            sv.addGestureRecognizer(pan)
            slidePanGesture = pan
        }

        func detach() {
            cancelActiveSlide()
            if let sv = scrollView, let pan = slidePanGesture {
                sv.removeGestureRecognizer(pan)
            }
            slidePanGesture?.delegate = nil
            slidePanGesture = nil
            scrollView = nil
            anchorView = nil
        }

        func cancelActiveSlide() {
            stopAutoScroll()
            pendingAnchorIndex = nil
            activeAnchorIndex = nil
            if isSlideActive {
                isSlideActive = false
                if let pan = slidePanGesture, pan.isEnabled {
                    pan.isEnabled = false
                    pan.isEnabled = true
                }
                onEnd()
            }
        }

        // MARK: - Grid Hit Testing

        private func strictPhotoIndex(at point: CGPoint, in anchor: UIView) -> Int? {
            guard assetCount > 0, columnCount > 0 else { return nil }
            let gridWidth = anchor.bounds.width
            guard gridWidth > 0 else { return nil }
            let cellSide = (gridWidth - spacing * CGFloat(columnCount - 1)) / CGFloat(columnCount)
            let pitch = cellSide + spacing
            guard cellSide > 0, pitch > 0 else { return nil }
            guard point.x >= 0, point.x <= gridWidth, point.y >= 0 else { return nil }

            let col = min(columnCount - 1, max(0, Int(floor(point.x / pitch))))
            let row = Int(floor(point.y / pitch))
            let totalSlots = leadingTileCount + assetCount
            let maxRow = (totalSlots - 1) / columnCount
            guard row >= 0, row <= maxRow else { return nil }

            let slot = row * columnCount + col
            let photoIndex = slot - leadingTileCount
            guard photoIndex >= 0, photoIndex < assetCount else { return nil }
            return photoIndex
        }

        private func clampedPhotoIndex(at point: CGPoint, in anchor: UIView) -> Int? {
            guard assetCount > 0, columnCount > 0 else { return nil }
            let gridWidth = anchor.bounds.width
            guard gridWidth > 0 else { return nil }
            let cellSide = (gridWidth - spacing * CGFloat(columnCount - 1)) / CGFloat(columnCount)
            let pitch = cellSide + spacing
            guard cellSide > 0, pitch > 0 else { return nil }

            let col = min(columnCount - 1, max(0, Int(floor(point.x / pitch))))
            let row = max(0, Int(floor(point.y / pitch)))
            let slot = row * columnCount + col
            let rawPhotoIndex = slot - leadingTileCount
            return min(assetCount - 1, max(0, rawPhotoIndex))
        }

        // MARK: - UIGestureRecognizerDelegate

        func gestureRecognizer(_ gestureRecognizer: UIGestureRecognizer, shouldReceive touch: UITouch) -> Bool {
            guard gestureRecognizer === slidePanGesture else { return true }
            guard isEnabled, assetCount > 0,
                  let sv = scrollView,
                  let anchor = anchorView,
                  !sv.isDecelerating else {
                pendingAnchorIndex = nil
                return false
            }
            let point = touch.location(in: anchor)
            guard let index = strictPhotoIndex(at: point, in: anchor) else {
                pendingAnchorIndex = nil
                return false
            }
            pendingAnchorIndex = index
            return true
        }

        func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
            guard gestureRecognizer === slidePanGesture else { return true }
            guard let pan = slidePanGesture,
                  let sv = scrollView,
                  let anchor = anchorView else {
                pendingAnchorIndex = nil
                activeAnchorIndex = nil
                return false
            }
            guard isEnabled, assetCount > 0 else { return false }

            let translation = pan.translation(in: sv)
            let velocity = pan.velocity(in: sv)
            let tx = abs(translation.x)
            let ty = abs(translation.y)
            let vx = abs(velocity.x)
            let vy = abs(velocity.y)

            let horizontalByTranslation = tx > 0.5 && tx > ty * 1.15
            let horizontalByVelocity = tx <= 0.5 && vx > 20 && vx > vy * 1.15
            guard horizontalByTranslation || horizontalByVelocity else {
                pendingAnchorIndex = nil
                return false
            }

            let resolvedAnchor: Int?
            if let pending = pendingAnchorIndex, pending >= 0, pending < assetCount {
                resolvedAnchor = pending
            } else {
                let current = pan.location(in: anchor)
                let start = CGPoint(x: current.x - translation.x, y: current.y - translation.y)
                resolvedAnchor = strictPhotoIndex(at: start, in: anchor)
            }
            guard let anchorIdx = resolvedAnchor else {
                pendingAnchorIndex = nil
                return false
            }

            activeAnchorIndex = anchorIdx
            return true
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldRecognizeSimultaneouslyWith otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            // Never scroll the grid or drag the sheet concurrently during slide-selection.
            if otherGestureRecognizer is UIPanGestureRecognizer {
                return false
            }
            // Allow SwiftUI's internal touch/responder recognizers (e.g. UIKitResponderGestureRecognizer
            // on iOS 26/27) so our pan gesture is never blocked from beginning.
            return true
        }

        func gestureRecognizer(
            _ gestureRecognizer: UIGestureRecognizer,
            shouldBeRequiredToFailBy otherGestureRecognizer: UIGestureRecognizer
        ) -> Bool {
            guard gestureRecognizer === slidePanGesture else { return false }
            // When horizontal slide-select begins on a photo cell, beat the enclosing ScrollView pan
            // and sheet pull-down pan. Vertical drags fail slidePanGesture immediately in
            // gestureRecognizerShouldBegin so vertical scrolling remains instantaneous.
            if otherGestureRecognizer === scrollView?.panGestureRecognizer {
                return true
            }
            if otherGestureRecognizer is UIPanGestureRecognizer {
                return true
            }
            return false
        }

        // MARK: - Pan Handling & Edge Auto-Scroll

        @objc private func handleSlidePan(_ pan: UIPanGestureRecognizer) {
            switch pan.state {
            case .began:
                guard let anchorIdx = activeAnchorIndex, let anchor = anchorView else {
                    cancelActiveSlide()
                    return
                }
                isSlideActive = true
                onBegin(anchorIdx)
                let currentPoint = pan.location(in: anchor)
                if let currentIdx = clampedPhotoIndex(at: currentPoint, in: anchor) {
                    onUpdate(currentIdx)
                }
                updateAutoScroll(for: pan)

            case .changed:
                guard isSlideActive, let anchor = anchorView else { return }
                let currentPoint = pan.location(in: anchor)
                if let currentIdx = clampedPhotoIndex(at: currentPoint, in: anchor) {
                    onUpdate(currentIdx)
                }
                updateAutoScroll(for: pan)

            case .ended, .cancelled, .failed:
                finishSlideIfActive()

            default:
                break
            }
        }

        private func finishSlideIfActive() {
            stopAutoScroll()
            pendingAnchorIndex = nil
            activeAnchorIndex = nil
            if isSlideActive {
                isSlideActive = false
                onEnd()
            }
        }

        private func updateAutoScroll(for pan: UIPanGestureRecognizer) {
            guard isSlideActive, let sv = scrollView else {
                stopAutoScroll()
                return
            }
            let visibleY = pan.location(in: sv).y - sv.contentOffset.y
            let topEdge = sv.adjustedContentInset.top
            let bottomEdge = sv.bounds.height - sv.adjustedContentInset.bottom
            let topZone: CGFloat = 68
            let bottomZone: CGFloat = 88

            if visibleY < topEdge + topZone {
                let t = min(1, max(0, (topEdge + topZone - visibleY) / topZone))
                autoScrollSpeed = -(140 + 420 * t * t)
                startAutoScrollIfNeeded()
            } else if visibleY > bottomEdge - bottomZone {
                let t = min(1, max(0, (visibleY - (bottomEdge - bottomZone)) / bottomZone))
                autoScrollSpeed = 140 + 420 * t * t
                startAutoScrollIfNeeded()
            } else {
                stopAutoScroll()
            }
        }

        private final class WeakDisplayLinkProxy: NSObject {
            weak var owner: Coordinator?
            init(_ owner: Coordinator) { self.owner = owner }
            @objc func handleAutoScrollTick(_ link: CADisplayLink) {
                if let owner {
                    MainActor.assumeIsolated {
                        owner.handleAutoScrollTick(link)
                    }
                } else {
                    link.invalidate()
                }
            }
        }

        deinit {
            displayLink?.invalidate()
        }

        private func startAutoScrollIfNeeded() {
            guard displayLink == nil else { return }
            lastTickTimestamp = 0
            let proxy = WeakDisplayLinkProxy(self)
            let link = CADisplayLink(target: proxy, selector: #selector(WeakDisplayLinkProxy.handleAutoScrollTick(_:)))
            link.add(to: .main, forMode: .common)
            displayLink = link
        }

        private func stopAutoScroll() {
            autoScrollSpeed = 0
            lastTickTimestamp = 0
            displayLink?.invalidate()
            displayLink = nil
        }

        private func handleAutoScrollTick(_ link: CADisplayLink) {
            guard isSlideActive,
                  let sv = scrollView,
                  let anchor = anchorView,
                  let pan = slidePanGesture,
                  pan.state == .began || pan.state == .changed,
                  autoScrollSpeed != 0 else {
                stopAutoScroll()
                return
            }

            if lastTickTimestamp == 0 {
                lastTickTimestamp = link.timestamp
                return
            }
            let dt = min(max(link.timestamp - lastTickTimestamp, 0), 1.0 / 20.0)
            lastTickTimestamp = link.timestamp

            let minOffsetY = -sv.adjustedContentInset.top
            let maxOffsetY = max(
                minOffsetY,
                sv.contentSize.height - sv.bounds.height + sv.adjustedContentInset.bottom
            )
            let currentY = sv.contentOffset.y
            let nextY = min(maxOffsetY, max(minOffsetY, currentY + autoScrollSpeed * CGFloat(dt)))
            guard abs(nextY - currentY) > 0.01 else { return }

            sv.contentOffset = CGPoint(x: sv.contentOffset.x, y: nextY)
            let pointInAnchor = pan.location(in: anchor)
            if let currentIdx = clampedPhotoIndex(at: pointInAnchor, in: anchor) {
                onUpdate(currentIdx)
            }
        }
    }
}

/// Loads full-size images for the photos selected in `AttachmentPickerSheet`.
enum PhotoAssetLoader {
    static func loadImages(_ assets: [PHAsset], maxDimension: CGFloat = 2000) async -> [UIImage] {
        var images: [UIImage] = []
        for asset in assets {
            if let img = await loadImage(asset, maxDimension: maxDimension) {
                images.append(img)
            }
        }
        return images
    }
    
    static func loadImage(_ asset: PHAsset, maxDimension: CGFloat) async -> UIImage? {
        await withCheckedContinuation { cont in
            var hasResumed = false
            let options = PHImageRequestOptions()
            options.deliveryMode = .highQualityFormat   // single callback
            options.resizeMode = .exact
            options.isNetworkAccessAllowed = true
            let scale = min(1, maxDimension / CGFloat(max(asset.pixelWidth, asset.pixelHeight, 1)))
            let target = CGSize(width: CGFloat(asset.pixelWidth) * scale, height: CGFloat(asset.pixelHeight) * scale)
            PHImageManager.default().requestImage(for: asset, targetSize: target, contentMode: .aspectFit, options: options) { img, _ in
                if !hasResumed {
                    hasResumed = true
                    cont.resume(returning: img)
                }
            }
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

// MARK: - Optional Glass Popover Attachment Picker (PR #52)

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
    var canScheduleSend: Bool = false
    var scheduledCount: Int = 0
    var onOpenScheduleSend: (() -> Void)? = nil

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
                    title: localized("相机", "相機", "カメラ", "Camera", "Kamera", "Máy ảnh", "카메라", "Câmera", "Камера", "Cámara", "Kamera", "Appareil photo", "Kamera", "กล้อง", "Fotocamera", "Aparat", "الكاميرا", "Камера", "מצלמה", "Kamera"),
                    isDisabled: remainingImageSlots <= 0,
                    trailingIcon: VNDocumentCameraViewController.isSupported ? "doc.viewfinder" : nil,
                    trailingAccessibilityLabel: localized("扫描文稿", "掃描文件", "書類スキャン", "Scan Document", "Belge Tara", "Quét tài liệu", "문서 스캔", "Escanear Documento", "Сканировать документ", "Escanear documento", "Dokument scannen", "Numériser un document", "Pindai Dokumen", "สแกนเอกสาร", "Scansiona documento", "Skanuj dokument", "مسح مستند", "Сканувати документ", "סריקת מסמך", "Imbas Dokumen"),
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
                    title: localized("照片与视频", "照片與影片", "写真・ビデオ", "Photos & Videos", "Fotoğraf ve Videolar", "Ảnh & Video", "사진 및 동영상", "Fotos e Vídeos", "Фото и видео", "Fotos y videos", "Fotos & Videos", "Photos et vidéos", "Foto & Video", "รูปภาพและวิดีโอ", "Foto e video", "Zdjęcia i wideo", "الصور والفيديو", "Фото й відео", "תמונות וסרטונים", "Foto & Video"),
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
                    title: localized("文档与表格", "文件與試算表", "ドキュメント", "Documents", "Belgeler", "Tài liệu", "문서", "Documentos", "Документы", "Documentos", "Dokumente", "Documents", "Dokumen", "เอกสาร", "Documenti", "Dokumenty", "المستندات", "Документи", "מסמכים", "Dokumen"),
                    onTap: {
                        openDocumentPicker(types: Self.documentContentTypes)
                    }
                )

                glassMenuRow(
                    icon: "curlybraces",
                    title: localized("代码与媒体", "程式碼與媒體", "コード・メディア", "Code & Media", "Kod ve Medya", "Mã & Đa phương tiện", "코드 및 미디어", "Código e Mídia", "Код и медиа", "Código y multimedia", "Code & Medien", "Code et médias", "Kode & Media", "โค้ดและสื่อ", "Codice e media", "Kod i multimedia", "الكود والوسائط", "Код і медіа", "קוד ומדיה", "Kod & Media"),
                    trailingIcon: "mic",
                    trailingAccessibilityLabel: localized("录制语音", "錄製語音", "音声録音", "Record Audio", "Ses Kaydet", "Ghi âm", "음성 녹음", "Gravar Áudio", "Записать аудио", "Grabar audio", "Audio aufnehmen", "Enregistrer un audio", "Rekam Audio", "บันทึกเสียง", "Registra audio", "Nagraj dźwięk", "تسجيل صوت", "Записати аудіо", "הקלטת שמע", "Rakam Audio"),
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
                    title: localized("全部文件", "所有檔案", "すべてのファイル", "All Files", "Tüm Dosyalar", "Tất cả tệp", "모든 파일", "Todos os Arquivos", "Все файлы", "Todos los archivos", "Alle Dateien", "Tous les fichiers", "Semua File", "ไฟล์ทั้งหมด", "Tutti i file", "Wszystkie pliki", "كل الملفات", "Усі файли", "כל הקבצים", "Semua Fail"),
                    trailingIcon: "at",
                    trailingAccessibilityLabel: localized("引用上下文", "引用上下文", "コンテキスト参照", "Mention Context", "Bağlam Ekle", "Đính kèm ngữ cảnh", "컨텍스트 참조", "Mencionar Contexto", "Упомянуть контекст", "Mencionar contexto", "Kontext erwähnen", "Mentionner le contexte", "Sebutkan Konteks", "อ้างอิงบริบท", "Menziona contesto", "Wspomnij kontekst", "إشارة إلى السياق", "Згадати контекст", "אזכור הקשר", "Sebut Konteks"),
                    onTap: {
                        openDocumentPicker(types: [.item])
                    },
                    onTrailingTap: {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        onOpenContextMention()
                    }
                )

                if canScheduleSend, let onOpenScheduleSend {
                    Divider()
                        .overlay(Color.primary.opacity(colorScheme == .dark ? 0.10 : 0.08))
                        .padding(.horizontal, 8)
                        .padding(.vertical, 3)

                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        closePopover()
                        DispatchQueue.main.asyncAfter(deadline: .now() + 0.14) {
                            onOpenScheduleSend()
                        }
                    } label: {
                        let indigoTint = colorScheme == .dark
                            ? Color(red: 129/255.0, green: 140/255.0, blue: 248/255.0)
                            : Color(red: 94/255.0, green: 92/255.0, blue: 230/255.0)
                        HStack(spacing: 13) {
                            ZStack {
                                Circle()
                                    .fill(Color.indigo.opacity(colorScheme == .dark ? 0.24 : 0.12))
                                    .frame(width: 38, height: 38)
                                    .overlay(
                                        Circle()
                                            .stroke(indigoTint.opacity(0.30), lineWidth: 0.8)
                                    )
                                Image(systemName: "clock.badge.checkmark")
                                    .font(.system(size: 16, weight: .semibold))
                                    .foregroundStyle(indigoTint)
                            }

                            HStack(spacing: 6) {
                                Text(String(localized: "定时发送"))
                                    .font(.system(size: 15.5, weight: .semibold))
                                    .foregroundStyle(Color.primary)
                                    .lineLimit(1)
                                if scheduledCount > 0 {
                                    Text("\(scheduledCount)")
                                        .font(.system(size: 10.5, weight: .bold).monospacedDigit())
                                        .foregroundStyle(indigoTint)
                                        .padding(.horizontal, 6)
                                        .padding(.vertical, 1.5)
                                        .background(Color.indigo.opacity(colorScheme == .dark ? 0.22 : 0.12), in: Capsule())
                                }
                            }

                            Spacer(minLength: 4)

                            Image(systemName: "chevron.right")
                                .font(.system(size: 12, weight: .semibold))
                                .foregroundStyle(.secondary.opacity(0.7))
                                .padding(.trailing, 6)
                        }
                        .padding(.vertical, 5)
                        .padding(.leading, 4)
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 12)
            .padding(.vertical, 12)
            .frame(width: 268)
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
                        .minimumScaleFactor(0.84)
                        .allowsTightening(true)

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

    private func localized(_ zhHans: String, _ zhHant: String, _ ja: String, _ en: String, _ tr: String? = nil, _ vi: String? = nil, _ ko: String? = nil, _ ptBR: String? = nil, _ ru: String? = nil, _ es: String? = nil, _ de: String? = nil, _ fr: String? = nil, _ id: String? = nil, _ th: String? = nil, _ it: String? = nil, _ pl: String? = nil, _ ar: String? = nil, _ uk: String? = nil, _ he: String? = nil, _ ms: String? = nil) -> String {
        switch AppUILanguage.current {
        case .zhHans: return zhHans
        case .zhHant: return zhHant
        case .ja: return ja
        case .en: return en
        case .tr: return tr ?? en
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
        }
    }
}

// MARK: - Native Thin Glass Button Style (原生薄玻璃按钮样式)
