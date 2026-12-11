import Foundation
import Combine
import StoreKit
import SwiftUI
import UIKit

/// 原生 StoreKit 2 消耗型咖啡打赏罐管理器（100% 遵守 App Store Guideline 3.1.1）。
///
/// 设计原则：
/// 1. 仅含纯自愿消耗型打赏，不锁定任何产品功能，不自动续费。
/// 2. App Store Connect 尚未配置上架商品时自动静默隐藏，不产生报错噪音；同时在 Demo Mode 下保持可访问，确保 App Store 审核员可按 Guideline 2.1(b) 实测内购。
/// 3. 应用启动时即挂载 `Transaction.updates` 监听，确保异常中断或 Ask to Buy 交易完整 `finish()`。
@MainActor
public final class TipJarManager: ObservableObject {
    public static let shared = TipJarManager()

    public enum TipTier: String, CaseIterable, Identifiable, Sendable {
        case coffee
        case relay
        case superSupporter

        public var id: String { rawValue }

        public var productIDSuffix: String {
            switch self {
            case .coffee: return "tip.coffee"
            case .relay: return "tip.relay"
            case .superSupporter: return "tip.super"
            }
        }

        public var productID: String {
            "\(TipJarManager.bundleIDBase).\(productIDSuffix)"
        }

        public var systemImage: String {
            switch self {
            case .coffee: return "cup.and.saucer.fill"
            case .relay: return "network"
            case .superSupporter: return "sparkles"
            }
        }

        public var accentColor: Color {
            switch self {
            case .coffee: return Color(red: 0.92, green: 0.58, blue: 0.05) // Amber
            case .relay: return .indigo
            case .superSupporter: return .teal
            }
        }

        public var localizedTitle: String {
            switch self {
            case .coffee: return String(localized: "请喝一杯咖啡")
            case .relay: return String(localized: "助力中继节点")
            case .superSupporter: return String(localized: "强力支持项目")
            }
        }

        public var localizedSubtitle: String {
            switch self {
            case .coffee: return String(localized: "一杯咖啡的能量，支持持续迭代")
            case .relay: return String(localized: "分摊全球零知识 E2EE 中继运维")
            case .superSupporter: return String(localized: "助力全端研发、推送网关与服务器开支")
            }
        }

        public static func from(productID: String) -> TipTier? {
            allCases.first { $0.productID == productID }
        }
    }

    public static var bundleIDBase: String {
        let raw = Bundle.main.bundleIdentifier?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        if raw.isEmpty {
            return "com.ghsaimo.antigravity"
        }
        if raw.hasSuffix(".ActivityExtension") {
            return String(raw.dropLast(".ActivityExtension".count))
        }
        return raw
    }

    public static var allProductIDs: [String] {
        TipTier.allCases.map(\.productID)
    }

    private enum Keys {
        static let totalTipsCount = "antigravity.tipjar.total_tips_count"
        static let processedTransactionIDs = "antigravity.tipjar.processed_tx_ids"
    }

    @Published public private(set) var products: [Product] = []
    @Published public private(set) var isLoading: Bool = false
    @Published public private(set) var purchasingProductID: String? = nil
    @Published public private(set) var lastThankYouTier: TipTier? = nil
    @Published public private(set) var statusNotice: String? = nil
    @Published public private(set) var errorMessage: String? = nil
    @Published public private(set) var totalTipsCount: Int = 0

    public var hasAvailableProducts: Bool {
        !products.isEmpty
    }

    private var transactionObserverTask: Task<Void, Never>? = nil
    private var hasLoadedOnce: Bool = false
    private let defaults = UserDefaults.standard

    private init() {
        self.totalTipsCount = defaults.integer(forKey: Keys.totalTipsCount)
    }

    /// 在应用启动后挂载 StoreKit 2 交易更新监听（幂等，仅启动一次）。
    public func startObservingTransactions() {
        guard transactionObserverTask == nil else { return }
        let knownIDs = Set(Self.allProductIDs)
        transactionObserverTask = Task.detached(priority: .background) {
            for await update in StoreKit.Transaction.updates {
                switch update {
                case .verified(let transaction):
                    guard knownIDs.contains(transaction.productID) else { continue }
                    await transaction.finish()
                    await MainActor.run {
                        self.recordCompletedTransaction(
                            transactionID: transaction.id,
                            productID: transaction.productID
                        )
                    }
                case .unverified:
                    continue
                }
            }
        }
    }

    /// 从 App Store 拉取已上架的打赏商品；若尚未配置或无可用商品则静默保持空列表。
    public func loadProductsIfNeeded(force: Bool = false) async {
        if isLoading { return }
        if hasLoadedOnce && !force && !products.isEmpty { return }

        isLoading = true
        defer { isLoading = false }

        do {
            let fetched = try await Product.products(for: Self.allProductIDs)
            let orderIndex: [String: Int] = Dictionary(
                uniqueKeysWithValues: Self.allProductIDs.enumerated().map { ($0.element, $0.offset) }
            )
            self.products = fetched.sorted {
                (orderIndex[$0.id] ?? Int.max) < (orderIndex[$1.id] ?? Int.max)
            }
            self.hasLoadedOnce = true
        } catch {
            self.hasLoadedOnce = true
        }
    }

    public func clearTransientFeedback() {
        lastThankYouTier = nil
        statusNotice = nil
        errorMessage = nil
    }

    public func purchase(_ product: Product) async {
        guard purchasingProductID == nil else { return }
        purchasingProductID = product.id
        statusNotice = nil
        errorMessage = nil
        defer { purchasingProductID = nil }

        do {
            let result = try await product.purchase()
            switch result {
            case .success(let verification):
                switch verification {
                case .verified(let transaction):
                    await transaction.finish()
                    recordCompletedTransaction(
                        transactionID: transaction.id,
                        productID: transaction.productID
                    )
                    UINotificationFeedbackGenerator().notificationOccurred(.success)
                case .unverified:
                    errorMessage = String(localized: "交易校验未通过，请稍后重试")
                }
            case .userCancelled:
                break
            case .pending:
                statusNotice = String(localized: "交易等待审批完成，确认后将自动生效")
            @unknown default:
                break
            }
        } catch {
            errorMessage = String(localized: "暂时无法完成付款，请稍后再试")
        }
    }

    private func recordCompletedTransaction(transactionID: UInt64, productID: String) {
        let txKey = String(transactionID)
        var recorded = defaults.stringArray(forKey: Keys.processedTransactionIDs) ?? []
        if !recorded.contains(txKey) {
            recorded.append(txKey)
            if recorded.count > 100 {
                recorded.removeFirst(recorded.count - 100)
            }
            defaults.set(recorded, forKey: Keys.processedTransactionIDs)
            totalTipsCount += 1
            defaults.set(totalTipsCount, forKey: Keys.totalTipsCount)
        }
        if let tier = TipTier.from(productID: productID) {
            lastThankYouTier = tier
        }
    }
}
