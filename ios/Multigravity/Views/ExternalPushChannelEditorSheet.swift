import Foundation
import Observation
import SwiftUI
import UIKit

/// 新建 / 编辑 / 环境变量只读查看外部推送渠道的原生模态表单。
public struct ExternalPushChannelEditorSheet: View {
    private enum FormStatusTone {
        case ok, error, info

        var foregroundColor: Color {
            switch self { case .ok: return .green; case .error: return .red; case .info: return .orange }
        }
        var backgroundColor: Color { foregroundColor.opacity(0.14) }
        var iconName: String {
            switch self {
            case .ok: return "checkmark.circle.fill"
            case .error: return "exclamationmark.circle.fill"
            case .info: return "info.circle.fill"
            }
        }
    }

    private struct FormStatus {
        let message: String
        let tone: FormStatusTone
    }

    @Environment(\.dismiss) private var dismiss
    @State private var store = ExternalPushChannelsStore.shared
    @State private var draft: ExternalPushChannelDraft
    @State private var isSaving: Bool = false
    @State private var isTesting: Bool = false
    @State private var isDeleting: Bool = false
    @State private var showDeleteConfirm: Bool = false
    @State private var formStatus: FormStatus? = nil

    private static let telegramChatIDPlaceholder = "-1001234567890"
    private static let barkDefaultGroupPlaceholder = "Antigravity"

    private let onCompleteNotice: (String) -> Void

    public init(
        existingChannel: ExternalPushChannel?,
        defaultType: ExternalPushChannelType = ExternalPushChannelType.defaultType(),
        onCompleteNotice: @escaping (String) -> Void = { _ in }
    ) {
        self._draft = State(initialValue: ExternalPushChannelDraft(existingChannel: existingChannel, defaultType: defaultType))
        self.onCompleteNotice = onCompleteNotice
    }

    private var isBusy: Bool { isSaving || isTesting || isDeleting }
    private var fieldsDisabled: Bool { draft.isEnvReadOnly || isBusy }

    private var navigationTitleText: String {
        if draft.isEnvReadOnly { return String(localized: "环境变量渠道") }
        return draft.isEditing ? String(localized: "编辑推送渠道") : String(localized: "添加外部推送渠道")
    }

    private var channelTypeBinding: Binding<ExternalPushChannelType> {
        Binding(
            get: { draft.type },
            set: { newType in
                guard newType != draft.type, !fieldsDisabled else { return }
                UIImpactFeedbackGenerator(style: .light).impactOccurred()
                draft.switchType(to: newType)
                formStatus = nil
            }
        )
    }

    private var shouldShowDisplaySection: Bool {
        if draft.type == .bark { return true }
        return !draft.isEnvReadOnly || !draft.webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private var eventsHeaderSummary: String {
        let count = draft.selectedEvents.count
        let total = ExternalPushEventKey.allCases.count
        if count == total {
            return String(localized: "已选 \(count)/\(total)（全部）", locale: AppUILanguage.westernDigitLocale)
        }
        return String(localized: "已选 \(count)/\(total)", locale: AppUILanguage.westernDigitLocale)
    }

    public var body: some View {
        NavigationStack {
            Form {
                if draft.isEnvReadOnly {
                    envReadOnlyBannerSection
                }

                providerTypeSection
                primaryFieldsSection

                if shouldShowDisplaySection {
                    displayOptionsSection
                }

                eventFilterSection
            }
            .navigationTitle(navigationTitleText)
            .navigationBarTitleDisplayMode(.inline)
            .interactiveDismissDisabled(isBusy)
            .toolbar {
                ToolbarItem(placement: .principal) {
                    Text(navigationTitleText)
                        .font(.headline)
                        .lineLimit(1)
                        .minimumScaleFactor(0.68)
                        .allowsTightening(true)
                }

                ToolbarItem(placement: .cancellationAction) {
                    Button(draft.isEnvReadOnly ? String(localized: "关闭") : String(localized: "取消")) {
                        dismiss()
                    }
                    .disabled(isBusy)
                }

                if draft.isEditing && !draft.isEnvReadOnly {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button(String(localized: "删除")) {
                            UIImpactFeedbackGenerator(style: .light).impactOccurred()
                            showDeleteConfirm = true
                        }
                        .foregroundStyle(.red)
                        .disabled(isBusy)
                    }
                }
            }
            .confirmationDialog(
                String(localized: "确定删除该推送渠道吗？"),
                isPresented: $showDeleteConfirm,
                titleVisibility: .visible
            ) {
                Button(String(localized: "删除"), role: .destructive) {
                    Task { await performDelete() }
                }
                Button(String(localized: "取消"), role: .cancel) {}
            }
            .safeAreaInset(edge: .bottom) {
                stickyBottomBar
            }
        }
    }

    // MARK: - Sections

    private var envReadOnlyBannerSection: some View {
        Section {
            HStack(alignment: .top, spacing: 10) {
                Text("环境变量")
                    .font(.caption2.weight(.semibold))
                    .foregroundStyle(.orange)
                    .padding(.horizontal, 7)
                    .padding(.vertical, 3)
                    .background(Color.orange.opacity(0.18), in: Capsule())
                    .fixedSize()
                Text("由宿主机环境变量配置，不可在移动端修改或删除；可点击下方按钮验证连通性。")
                    .font(.caption)
                    .foregroundStyle(.orange)
                    .fixedSize(horizontal: false, vertical: true)
            }
            .padding(.vertical, 2)
            .listRowBackground(Color.orange.opacity(0.10))
        }
    }

    private var selectableProviders: [ExternalPushChannelType] {
        ExternalPushChannelType.selectableCases(including: draft.existingChannel?.channelType ?? draft.type)
    }

    private var providerTypeSection: some View {
        Section {
            Picker(String(localized: "渠道类型"), selection: channelTypeBinding) {
                ForEach(selectableProviders) { provider in
                    Text(provider.segmentedLabel).tag(provider)
                }
            }
            .pickerStyle(.segmented)
            .labelsHidden()
            .disabled(fieldsDisabled)
            .listRowInsets(EdgeInsets(top: 6, leading: 12, bottom: 6, trailing: 12))
            .listRowBackground(Color.clear)
        }
    }

    private var primaryFieldsSection: some View {
        Section {
            HStack(spacing: 12) {
                Text("渠道名称")
                    .fixedSize()
                TextField(draft.type.defaultName, text: $draft.name)
                    .multilineTextAlignment(.trailing)
                    .disabled(fieldsDisabled)
            }

            if draft.type == .telegram {
                secretFieldRow(
                    label: "Bot Token",
                    placeholder: "123456:ABC-DEF...",
                    text: $draft.botToken,
                    clearFlag: $draft.clearBotToken,
                    hasStored: draft.hasStoredBotToken
                )

                HStack(spacing: 12) {
                    Text(verbatim: "Chat ID")
                        .fixedSize()
                    TextField(Self.telegramChatIDPlaceholder, text: $draft.chatID)
                        .font(.system(.subheadline, design: .monospaced))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .multilineTextAlignment(.trailing)
                        .disabled(fieldsDisabled)
                }
            } else {
                pushURLRow
            }

            if draft.type == .bark {
                secretFieldRow(
                    label: String(localized: "加密密钥"),
                    placeholder: String(localized: "可选，32 字节 AES-256-GCM 密钥"),
                    text: $draft.encryptionKey,
                    clearFlag: $draft.clearEncryptionKey,
                    hasStored: draft.hasStoredEncryptionKey
                )

                HStack(spacing: 12) {
                    Text("通知分组")
                        .fixedSize()
                    TextField(Self.barkDefaultGroupPlaceholder, text: $draft.group)
                        .multilineTextAlignment(.trailing)
                        .disabled(fieldsDisabled)
                }
            } else if draft.type.usesSigningSecret {
                secretFieldRow(
                    label: draft.type.secretFieldLabel,
                    placeholder: String(localized: "可选"),
                    text: $draft.secret,
                    clearFlag: $draft.clearSecret,
                    hasStored: draft.hasStoredSecret
                )
            }

            Picker(String(localized: "通知语言"), selection: $draft.lang) {
                ForEach(ExternalPushLanguageOption.allOptions) { option in
                    Text(option.nativeName).tag(option.code)
                }
            }
            .disabled(fieldsDisabled)
        }
    }

    private var pushURLRow: some View {
        let masked = draft.existingChannel?.urlMasked.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        let placeholder: String = {
            if draft.hasStoredURL {
                return masked.isEmpty ? String(localized: "已配置（留空不变）") : masked
            }
            return draft.type.urlPlaceholder
        }()

        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 12) {
                Text("推送地址")
                    .fixedSize()
                if draft.isEnvReadOnly {
                    Spacer(minLength: 8)
                    Text(verbatim: masked.isEmpty ? String(localized: "已配置（只读）") : masked)
                        .font(.system(.caption, design: .monospaced))
                        .foregroundStyle(.secondary)
                        .lineLimit(1)
                        .truncationMode(.middle)
                        .environment(\.layoutDirection, .leftToRight)
                } else {
                    TextField(placeholder, text: $draft.url)
                        .font(.system(.subheadline, design: .monospaced))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .multilineTextAlignment(.trailing)
                        .environment(\.layoutDirection, .leftToRight)
                        .disabled(fieldsDisabled)
                }
            }

            if draft.hasStoredURL && !draft.isEnvReadOnly && !draft.isURLModified {
                Text(
                    draft.type == .bark
                        ? String(localized: "已配置（留空不变）；支持裸 Key 或逗号分隔多地址")
                        : String(localized: "已配置（留空不变）")
                )
                .font(.caption2)
                .foregroundStyle(.secondary)
            }

            if draft.shouldShowURLChangedSecretWarning && !draft.isEnvReadOnly {
                HStack(alignment: .top, spacing: 6) {
                    Image(systemName: "exclamationmark.triangle.fill")
                        .font(.caption)
                        .foregroundStyle(.orange)
                    Text("检测到推送地址已变更，为防止旧凭据外泄，保存时不会沿用原密钥，请重新填写或确认清除。")
                        .font(.caption2)
                        .foregroundStyle(.orange)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 7)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.orange.opacity(0.12), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
            }
        }
        .padding(.vertical, 2)
    }

    private func secretFieldRow(
        label: String,
        placeholder: String,
        text: Binding<String>,
        clearFlag: Binding<Bool>,
        hasStored: Bool
    ) -> some View {
        let preservesStoredWhenBlank = hasStored && !clearFlag.wrappedValue && !draft.isURLModified

        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 12) {
                Text(label)
                    .fixedSize()
                if draft.isEnvReadOnly {
                    Spacer(minLength: 8)
                    Text(hasStored ? String(localized: "已配置（只读）") : String(localized: "未配置"))
                        .font(.caption)
                        .foregroundStyle(hasStored ? Color.green : Color.secondary)
                } else {
                    SecureField(
                        preservesStoredWhenBlank ? "••••••••" : placeholder,
                        text: text
                    )
                    .font(.system(.subheadline, design: .monospaced))
                    .textInputAutocapitalization(.never)
                    .autocorrectionDisabled()
                    .multilineTextAlignment(.trailing)
                    .disabled(fieldsDisabled)
                    .onChange(of: text.wrappedValue) { _, newValue in
                        if !newValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty && clearFlag.wrappedValue {
                            clearFlag.wrappedValue = false
                        }
                    }
                }
            }

            if hasStored && !draft.isEnvReadOnly {
                HStack(spacing: 8) {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        clearFlag.wrappedValue.toggle()
                        if clearFlag.wrappedValue {
                            text.wrappedValue = ""
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Image(systemName: clearFlag.wrappedValue ? "checkmark.square.fill" : "square")
                                .font(.subheadline)
                                .foregroundStyle(clearFlag.wrappedValue ? Color.orange : Color.secondary)
                            Text("清除已存密钥")
                                .font(.caption)
                                .foregroundStyle(clearFlag.wrappedValue ? Color.orange : Color.secondary)
                        }
                    }
                    .buttonStyle(.plain)
                    .disabled(fieldsDisabled)

                    Spacer(minLength: 8)

                    if preservesStoredWhenBlank && text.wrappedValue.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                        Text("已配置（留空不变）")
                            .font(.caption2.weight(.medium))
                            .foregroundStyle(.green)
                    }
                }
            }
        }
        .padding(.vertical, 2)
    }

    private var displayOptionsSection: some View {
        Section {
            if draft.type == .bark {
                HStack(spacing: 10) {
                    Text("状态图标")
                    Spacer(minLength: 8)
                    HStack(spacing: 5) {
                        statusIconPreview("push-success")
                        statusIconPreview("push-action")
                        statusIconPreview("push-alert")
                        statusIconPreview("push-quota")
                    }
                    Text("内置 4 色")
                        .font(.caption)
                        .foregroundStyle(.secondary)
                }

                if !draft.isEnvReadOnly || !draft.iconURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                    HStack(spacing: 12) {
                        Text("自定义图标地址")
                            .fixedSize()
                        TextField(String(localized: "可选，留空默认使用内置 4 色状态图标"), text: $draft.iconURL)
                            .font(.system(.subheadline, design: .monospaced))
                            .textInputAutocapitalization(.never)
                            .autocorrectionDisabled()
                            .keyboardType(.URL)
                            .multilineTextAlignment(.trailing)
                            .disabled(fieldsDisabled)
                    }
                }

                Toggle(isOn: $draft.autoRecall) {
                    VStack(alignment: .leading, spacing: 2) {
                        Text("审批自动撤回")
                        Text("电脑处理后自动清除过期横幅")
                            .font(.caption)
                            .foregroundStyle(.secondary)
                    }
                }
                .disabled(fieldsDisabled)

                Picker(String(localized: "点击跳转"), selection: $draft.clickMode) {
                    ForEach(ExternalPushClickMode.allCases) { mode in
                        Text(mode.displayName).tag(mode)
                    }
                }
                .disabled(fieldsDisabled)
            }

            if !draft.isEnvReadOnly || !draft.webBaseURL.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
                HStack(spacing: 12) {
                    Text("Web 基址")
                        .fixedSize()
                    TextField(String(localized: "可选，支持直达 /#c=<id>"), text: $draft.webBaseURL)
                        .font(.system(.subheadline, design: .monospaced))
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .keyboardType(.URL)
                        .multilineTextAlignment(.trailing)
                        .disabled(fieldsDisabled)
                }
            }
        }
    }

    private func statusIconPreview(_ assetName: String) -> some View {
        Image(assetName)
            .resizable()
            .scaledToFit()
            .frame(width: 22, height: 22)
            .clipShape(RoundedRectangle(cornerRadius: 6, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 6, style: .continuous)
                    .strokeBorder(Color.primary.opacity(0.08), lineWidth: 0.5)
            )
    }

    private var eventFilterSection: some View {
        Section {
            FlowLayout(horizontalSpacing: 8, verticalSpacing: 8) {
                ForEach(ExternalPushEventKey.allCases) { event in
                    let isSelected = draft.selectedEvents.contains(event)
                    Button {
                        guard !fieldsDisabled else { return }
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        draft.toggleEvent(event)
                    } label: {
                        HStack(spacing: 4) {
                            if isSelected {
                                Image(systemName: "checkmark")
                                    .font(.caption2.weight(.bold))
                            }
                            Text(event.displayName)
                                .font(.caption.weight(.medium))
                        }
                        .foregroundStyle(isSelected ? Color.indigo : Color.secondary)
                        .padding(.horizontal, 11)
                        .padding(.vertical, 7)
                        .background(
                            isSelected ? Color.indigo.opacity(0.12) : Color(uiColor: .secondarySystemFill),
                            in: Capsule()
                        )
                        .overlay(
                            Capsule()
                                .strokeBorder(
                                    isSelected ? Color.indigo.opacity(0.65) : Color(uiColor: .separator).opacity(0.45),
                                    lineWidth: isSelected ? 1 : 0.75
                                )
                        )
                    }
                    .buttonStyle(.plain)
                    .disabled(fieldsDisabled)
                }
            }
            .padding(.vertical, 4)
        } header: {
            HStack {
                Text("订阅事件过滤")
                Spacer()
                Text(eventsHeaderSummary)
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .textCase(nil)
            }
        } footer: {
            Text("至少保留 1 项订阅事件；全选时将接收网关全部推送类型。")
        }
    }

    // MARK: - Sticky Bottom Action Bar

    private var stickyBottomBar: some View {
        VStack(spacing: 10) {
            if let status = formStatus {
                HStack(spacing: 8) {
                    Image(systemName: status.tone.iconName)
                        .foregroundStyle(status.tone.foregroundColor)
                    Text(status.message)
                        .font(.caption.weight(.medium))
                        .foregroundStyle(status.tone.foregroundColor)
                        .fixedSize(horizontal: false, vertical: true)
                    Spacer(minLength: 4)
                }
                .padding(.horizontal, 12)
                .padding(.vertical, 9)
                .background(status.tone.backgroundColor, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
            }

            HStack(spacing: 12) {
                Button {
                    UIImpactFeedbackGenerator(style: .light).impactOccurred()
                    Task { await performTest() }
                } label: {
                    HStack(spacing: 6) {
                        if isTesting {
                            ProgressView()
                                .controlSize(.small)
                                .tint(draft.isEnvReadOnly ? Color.white : Color.primary)
                        }
                        Text("发送测试推送")
                            .font(.subheadline.weight(.semibold))
                    }
                    .frame(maxWidth: .infinity)
                    .padding(.vertical, 12)
                    .foregroundStyle(draft.isEnvReadOnly ? Color.white : Color.primary)
                    .background(
                        draft.isEnvReadOnly ? Color.indigo : Color(uiColor: .secondarySystemFill),
                        in: RoundedRectangle(cornerRadius: 12, style: .continuous)
                    )
                }
                .buttonStyle(.plain)
                .disabled(isBusy)

                if !draft.isEnvReadOnly {
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await performSave() }
                    } label: {
                        HStack(spacing: 6) {
                            if isSaving {
                                ProgressView()
                                    .controlSize(.small)
                                    .tint(.white)
                            }
                            Text("保存渠道")
                                .font(.subheadline.weight(.semibold))
                        }
                        .frame(maxWidth: .infinity)
                        .padding(.vertical, 12)
                        .foregroundStyle(.white)
                        .background(Color.indigo, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(isBusy)
                }
            }
        }
        .padding(.horizontal, 16)
        .padding(.top, 10)
        .padding(.bottom, 12)
        .background(.bar)
        .overlay(alignment: .top) {
            Divider()
        }
    }

    // MARK: - Actions

    private func performTest() async {
        guard !isBusy else { return }
        if !draft.isEnvReadOnly, let validationError = draft.validate() {
            formStatus = FormStatus(message: validationError, tone: .error)
            return
        }
        isTesting = true
        formStatus = nil
        defer { isTesting = false }

        let result = await store.testDraftChannel(draft: draft)
        switch result {
        case .success:
            formStatus = FormStatus(message: String(localized: "测试推送已发送"), tone: .ok)
        case .failure(let err):
            formStatus = FormStatus(message: err.localizedDescription, tone: .error)
        }
    }

    private func performSave() async {
        guard !isBusy, !draft.isEnvReadOnly else { return }
        if let validationError = draft.validate() {
            formStatus = FormStatus(message: validationError, tone: .error)
            return
        }
        isSaving = true
        formStatus = nil
        defer { isSaving = false }

        let result: Result<ExternalPushChannel, ExternalPushChannelActionError>
        if let existingID = draft.existingChannel?.id, !existingID.isEmpty {
            result = await store.updateChannel(id: existingID, draft: draft)
        } else {
            result = await store.createChannel(draft: draft)
        }

        switch result {
        case .success:
            onCompleteNotice(String(localized: "保存成功"))
            dismiss()
        case .failure(let err):
            formStatus = FormStatus(message: err.localizedDescription, tone: .error)
        }
    }

    private func performDelete() async {
        guard !isBusy, !draft.isEnvReadOnly, let existingID = draft.existingChannel?.id, !existingID.isEmpty else {
            return
        }
        isDeleting = true
        formStatus = nil
        defer { isDeleting = false }

        let result = await store.deleteChannel(id: existingID)
        switch result {
        case .success:
            onCompleteNotice(String(localized: "渠道已删除"))
            dismiss()
        case .failure(let err):
            formStatus = FormStatus(message: err.localizedDescription, tone: .error)
        }
    }
}
