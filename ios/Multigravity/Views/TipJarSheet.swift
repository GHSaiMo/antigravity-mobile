import SwiftUI
import StoreKit

/// 极简低侵入的原生 StoreKit 2 咖啡打赏页（纯自愿、无功能付费墙）。
struct TipJarSheet: View {
    @Environment(\.dismiss) private var dismiss
    private var tipJar = TipJarManager.shared

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(spacing: 18) {
                    heroHeader

                    if let thankYouTier = tipJar.lastThankYouTier {
                        thankYouBanner(for: thankYouTier)
                    }

                    if let notice = tipJar.statusNotice, !notice.isEmpty {
                        feedbackBanner(text: notice, isError: false)
                    }

                    if let error = tipJar.errorMessage, !error.isEmpty {
                        feedbackBanner(text: error, isError: true)
                    }

                    productCardsSection

                    footerNote
                }
                .padding(.horizontal, 18)
                .padding(.top, 16)
                .padding(.bottom, 28)
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .navigationTitle("支持 Multigravity")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .confirmationAction) {
                    Button("完成") {
                        dismiss()
                    }
                }
            }
        }
        .presentationDetents([.medium, .large])
        .presentationDragIndicator(.visible)
        .task {
            tipJar.clearTransientFeedback()
            await tipJar.loadProductsIfNeeded()
        }
    }

    private var heroHeader: some View {
        VStack(spacing: 10) {
            ZStack {
                Circle()
                    .fill(Color.indigo.opacity(0.14))
                    .frame(width: 56, height: 56)
                Image(systemName: "cup.and.saucer.fill")
                    .font(.system(size: 24, weight: .semibold))
                    .foregroundColor(.indigo)
            }

            Text("开源免费，感谢同行")
                .font(.headline)
                .foregroundColor(.primary)

            Text("Multigravity 坚持 MIT 开源且核心功能永久免费、无功能付费墙。所有自愿赞赏将优先用于分摊全球 9 节点零知识 E2EE 中继服务器、推送网关与开发者运维开支。")
                .font(.subheadline)
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.horizontal, 6)
    }

    private func thankYouBanner(for tier: TipJarManager.TipTier) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "checkmark.circle.fill")
                .font(.system(size: 18, weight: .semibold))
                .foregroundColor(.green)
            VStack(alignment: .leading, spacing: 2) {
                Text("非常感谢你的支持！")
                    .font(.subheadline.weight(.semibold))
                    .foregroundColor(.primary)
                Text("已收到你的「\(tier.localizedTitle)」赞赏，每一份支持都在帮中继服务跑得更稳。")
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
            Spacer(minLength: 0)
        }
        .padding(12)
        .background(Color.green.opacity(0.10), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 12, style: .continuous)
                .stroke(Color.green.opacity(0.28), lineWidth: 1)
        )
    }

    private func feedbackBanner(text: String, isError: Bool) -> some View {
        let accent: Color = isError ? .orange : .indigo
        return HStack(spacing: 8) {
            Image(systemName: isError ? "exclamationmark.triangle.fill" : "clock.fill")
                .font(.caption.weight(.semibold))
                .foregroundColor(accent)
            Text(text)
                .font(.caption)
                .foregroundColor(.primary)
            Spacer(minLength: 0)
        }
        .padding(12)
        .background(accent.opacity(0.10), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
    }

    @ViewBuilder
    private var productCardsSection: some View {
        if tipJar.isLoading && tipJar.products.isEmpty {
            VStack(spacing: 10) {
                ProgressView()
                Text("正在加载支持档位...")
                    .font(.caption)
                    .foregroundColor(.secondary)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 28)
            .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        } else if tipJar.products.isEmpty {
            VStack(spacing: 10) {
                Text("暂未获取到 App Store 赞赏档位")
                    .font(.subheadline)
                    .foregroundColor(.secondary)
                Button("重新加载") {
                    Task { await tipJar.loadProductsIfNeeded(force: true) }
                }
                .font(.subheadline.weight(.medium))
                .foregroundColor(.indigo)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 24)
            .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
        } else {
            VStack(spacing: 10) {
                ForEach(tipJar.products, id: \.id) { product in
                    let tier = TipJarManager.TipTier.from(productID: product.id) ?? .coffee
                    let isPurchasing = tipJar.purchasingProductID == product.id
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        Task { await tipJar.purchase(product) }
                    } label: {
                        HStack(spacing: 12) {
                            ZStack {
                                RoundedRectangle(cornerRadius: 10, style: .continuous)
                                    .fill(tier.accentColor.opacity(0.14))
                                    .frame(width: 40, height: 40)
                                Image(systemName: tier.systemImage)
                                    .font(.system(size: 17, weight: .semibold))
                                    .foregroundColor(tier.accentColor)
                            }

                            VStack(alignment: .leading, spacing: 2) {
                                Text(tier.localizedTitle)
                                    .font(.subheadline.weight(.semibold))
                                    .foregroundColor(.primary)
                                Text(tier.localizedSubtitle)
                                    .font(.caption)
                                    .foregroundColor(.secondary)
                                    .lineLimit(2)
                                    .multilineTextAlignment(.leading)
                            }

                            Spacer(minLength: 8)

                            Group {
                                if isPurchasing {
                                    ProgressView()
                                        .tint(.white)
                                } else {
                                    Text(product.displayPrice)
                                        .font(.subheadline.weight(.semibold))
                                        .monospacedDigit()
                                        .foregroundColor(.white)
                                }
                            }
                            .frame(minWidth: 64)
                            .padding(.horizontal, 12)
                            .padding(.vertical, 7)
                            .background(Color.indigo, in: Capsule())
                        }
                        .padding(12)
                        .background(Color(uiColor: .secondarySystemGroupedBackground), in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                    }
                    .buttonStyle(.plain)
                    .disabled(tipJar.purchasingProductID != nil)
                }
            }
        }
    }

    private var footerNote: some View {
        VStack(spacing: 4) {
            Text("纯自愿一次性赞赏，不解锁额外功能，也不会自动续费。")
                .font(.caption)
                .foregroundColor(.secondary)
                .multilineTextAlignment(.center)
            if tipJar.totalTipsCount > 0 {
                Text("你已累计支持 \(tipJar.totalTipsCount) 次，衷心感谢。")
                    .font(.caption2)
                    .foregroundColor(.secondary)
            }
        }
        .padding(.top, 2)
    }
}
