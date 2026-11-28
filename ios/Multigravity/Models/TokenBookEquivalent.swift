import Foundation
import Observation

/// 全球经典文学阶梯折算结果（用于新建对话启动台与 Token 历史看板双处联动）。
public struct TokenBookEquivalent: Sendable, Equatable {
    public let periodLabel: String
    public let formattedCount: String
    public let unit: String
    public let bookTitle: String
    public let authorOrigin: String
    public let sentence: String

    private struct BookEntry {
        let tokensPerUnit: Double
        let titleZh: String
        let titleZhHant: String
        let titleEn: String
        let titleJa: String
        let unitZh: String
        let unitZhHant: String
        let unitEnSingular: String
        let unitEnPlural: String
        let unitJa: String
        let originZh: String
        let originZhHant: String
        let originEn: String
        let originJa: String
    }

    // 11 档人类经典名著与知识库阶梯（横跨短篇名著至百亿级全球科研文献，每档倍数收敛在 0.6~20×）
    private static let tiers: [(maxTokens: Int64, books: [BookEntry])] = [
        (200_000, [
            BookEntry(tokensPerUnit: 25_000, titleZh: "《小王子》", titleZhHant: "《小王子》", titleEn: "The Little Prince", titleJa: "『星の王子さま』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "法国 · 圣埃克苏佩里", originZhHant: "法國 · 聖修伯里", originEn: "France · Antoine de Saint-Exupéry", originJa: "フランス · サン＝テグジュペリ"),
            BookEntry(tokensPerUnit: 30_000, titleZh: "《变形记》", titleZhHant: "《變形記》", titleEn: "The Metamorphosis", titleJa: "『変身』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "捷克/奥地利 · 卡夫卡", originZhHant: "捷克/奧地利 · 卡夫卡", originEn: "Bohemia · Franz Kafka", originJa: "チェコ · フランツ・カフカ"),
            BookEntry(tokensPerUnit: 35_000, titleZh: "《老人与海》", titleZhHant: "《老人與海》", titleEn: "The Old Man and the Sea", titleJa: "『老人と海』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "美国 · 海明威", originZhHant: "美國 · 海明威", originEn: "USA · Ernest Hemingway", originJa: "アメリカ · ヘミングウェイ")
        ]),
        (1_000_000, [
            BookEntry(tokensPerUnit: 40_000, titleZh: "《动物农场》", titleZhHant: "《動物農莊》", titleEn: "Animal Farm", titleJa: "『動物農場』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "英国 · 乔治·奥威尔", originZhHant: "英國 · 喬治·歐威爾", originEn: "UK · George Orwell", originJa: "イギリス · ジョージ・オーウェル"),
            BookEntry(tokensPerUnit: 55_000, titleZh: "《牧羊少年奇幻之旅》", titleZhHant: "《牧羊少年奇幻之旅》", titleEn: "The Alchemist", titleJa: "『アルケミスト』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "巴西 · 保罗·柯艾略", originZhHant: "巴西 · 保羅·科爾賀", originEn: "Brazil · Paulo Coelho", originJa: "ブラジル · パウロ・コエーリョ"),
            BookEntry(tokensPerUnit: 65_000, titleZh: "《了不起的盖茨比》", titleZhHant: "《大亨小傳》", titleEn: "The Great Gatsby", titleJa: "『グレート・ギャツビー』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "美国 · 菲茨杰拉德", originZhHant: "美國 · 費茲傑羅", originEn: "USA · F. Scott Fitzgerald", originJa: "アメリカ · フィッツジェラルド")
        ]),
        (4_000_000, [
            BookEntry(tokensPerUnit: 130_000, titleZh: "《一九八四》", titleZhHant: "《一九八四》", titleEn: "1984", titleJa: "『1984年』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "英国 · 乔治·奥威尔", originZhHant: "英國 · 喬治·歐威爾", originEn: "UK · George Orwell", originJa: "イギリス · ジョージ・オーウェル"),
            BookEntry(tokensPerUnit: 190_000, titleZh: "《百年孤独》", titleZhHant: "《百年孤寂》", titleEn: "One Hundred Years of Solitude", titleJa: "『百年の孤独』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "哥伦比亚 · 加西亚·马尔克斯", originZhHant: "哥倫比亞 · 馬奎斯", originEn: "Colombia · Gabriel García Márquez", originJa: "コロンビア · ガルシア＝マルケス"),
            BookEntry(tokensPerUnit: 250_000, titleZh: "《沙丘》", titleZhHant: "《沙丘》", titleEn: "Dune", titleJa: "『デューン』", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", originZh: "美国 · 弗兰克·赫伯特", originZhHant: "美國 · 法蘭克·赫伯特", originEn: "USA · Frank Herbert", originJa: "アメリカ · フランク・ハーバート")
        ]),
        (15_000_000, [
            BookEntry(tokensPerUnit: 520_000, titleZh: "《堂吉诃德》", titleZhHant: "《唐吉訶德》", titleEn: "Don Quixote", titleJa: "『ドン・キホーテ』", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", originZh: "西班牙 · 塞万提斯", originZhHant: "西班牙 · 塞萬提斯", originEn: "Spain · Miguel de Cervantes", originJa: "スペイン · セルバンテス"),
            BookEntry(tokensPerUnit: 620_000, titleZh: "《指环王》全套", titleZhHant: "《魔戒》全套", titleEn: "The Lord of the Rings", titleJa: "『指輪物語』全巻", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "英国 · 托尔金", originZhHant: "英國 · 托爾金", originEn: "UK · J.R.R. Tolkien", originJa: "イギリス · トールキン"),
            BookEntry(tokensPerUnit: 730_000, titleZh: "《悲惨世界》", titleZhHant: "《悲慘世界》", titleEn: "Les Misérables", titleJa: "『レ・ミゼラブル』", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", originZh: "法国 · 维克多·雨果", originZhHant: "法國 · 維克多·雨果", originEn: "France · Victor Hugo", originJa: "フランス · ヴィクトル・ユーゴー"),
            BookEntry(tokensPerUnit: 780_000, titleZh: "《战争与和平》", titleZhHant: "《戰爭與和平》", titleEn: "War and Peace", titleJa: "『戦争と平和』", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", originZh: "俄国 · 列夫·托尔斯泰", originZhHant: "俄國 · 列夫·托爾斯泰", originEn: "Russia · Leo Tolstoy", originJa: "ロシア · レフ・トルストイ"),
            BookEntry(tokensPerUnit: 850_000, titleZh: "《三体》全套", titleZhHant: "《三體》全套", titleEn: "The Three-Body Trilogy", titleJa: "『三体』三部作", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "中国 · 刘慈欣", originZhHant: "中國 · 劉慈欣", originEn: "China · Liu Cixin", originJa: "中国 · 劉慈欣")
        ]),
        (45_000_000, [
            BookEntry(tokensPerUnit: 1_700_000, titleZh: "《追忆似水年华》全套", titleZhHant: "《追憶似水年華》全套", titleEn: "In Search of Lost Time", titleJa: "『失われた時を求めて』全巻", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "法国 · 马塞尔·普鲁斯特", originZhHant: "法國 · 馬塞爾·普魯斯特", originEn: "France · Marcel Proust", originJa: "フランス · マルセル・プルースト"),
            BookEntry(tokensPerUnit: 2_300_000, titleZh: "《冰与火之歌》全套", titleZhHant: "《冰與火之歌》全套", titleEn: "A Song of Ice and Fire", titleJa: "『氷と炎の歌』全巻", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "美国 · 乔治·R·R·马丁", originZhHant: "美國 · 喬治·R·R·馬丁", originEn: "USA · George R.R. Martin", originJa: "アメリカ · ジョージ・R・R・マーティン")
        ]),
        (350_000_000, [
            BookEntry(tokensPerUnit: 55_000_000, titleZh: "《大英百科全书》", titleZhHant: "《大英百科全書》", titleEn: "Encyclopædia Britannica", titleJa: "『ブリタニカ百科事典』", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "全球经典参考全书 · 32 卷", originZhHant: "全球經典參考全書 · 32 卷", originEn: "Global Reference Classic · 32 Vols", originJa: "世界定番の百科事典 · 全32巻")
        ]),
        (1_200_000_000, [
            BookEntry(tokensPerUnit: 400_000_000, titleZh: "《永乐大典》", titleZhHant: "《永樂大典》", titleEn: "Yongle Encyclopedia", titleJa: "『永楽大典』", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "部", originZh: "中国明代 · 22,877 卷巨型类书", originZhHant: "中國明代 · 22,877 卷巨型類書", originEn: "Ming Dynasty · 22,877-Volume Encyclopedia", originJa: "明代中国 · 全22,877巻の類書")
        ]),
        (4_000_000_000, [
            BookEntry(tokensPerUnit: 1_000_000_000, titleZh: "《四库全书》", titleZhHant: "《四庫全書》", titleEn: "Siku Quanshu", titleJa: "『四庫全書』", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", originZh: "中国清代 · 79,338 卷官修丛书", originZhHant: "中國清代 · 79,338 卷官修叢書", originEn: "Qing Dynasty · 79,338-Volume Imperial Library", originJa: "清代中国 · 全79,338巻の叢書")
        ]),
        (20_000_000_000, [
            BookEntry(tokensPerUnit: 4_500_000_000, titleZh: "《古登堡计划》全库", titleZhHant: "《古騰堡計畫》全庫", titleEn: "Project Gutenberg Archive", titleJa: "『プロジェクト・グーテンベルク』全書庫", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "個", originZh: "7 万+部人类公版名著全集", originZhHant: "7 萬+部人類公版名著全集", originEn: "70,000+ Public-Domain Classics", originJa: "7万冊超のパブリックドメイン書庫"),
            BookEntry(tokensPerUnit: 7_000_000_000, titleZh: "《英文维基百科》全站", titleZhHant: "《英文維基百科》全站", titleEn: "English Wikipedia", titleJa: "英語版ウィキペディア", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "版", originZh: "全球开源百科 · 720 万+条目", originZhHant: "全球開源百科 · 720 萬+條目", originEn: "Global Open Encyclopedia · 7.2M+ Articles", originJa: "世界最大の百科事典 · 720万記事超")
        ]),
        (120_000_000_000, [
            BookEntry(tokensPerUnit: 24_000_000_000, titleZh: "《全语种维基百科》", titleZhHant: "《全語種維基百科》", titleEn: "All-Language Wikipedia", titleJa: "全言語版ウィキペディア", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "版", originZh: "300+ 语言 · 6,600 万+条目知识库", originZhHant: "300+ 語言 · 6,600 萬+條目知識庫", originEn: "300+ Languages · 66M+ Articles", originJa: "300言語超 · 6,600万記事超の知識庫"),
            BookEntry(tokensPerUnit: 28_000_000_000, titleZh: "《arXiv 学术论文全库》", titleZhHant: "《arXiv 學術論文全庫》", titleEn: "arXiv Scientific Archive", titleJa: "arXiv 学術論文全アーカイブ", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "基", originZh: "全球前沿科研预印本全库", originZhHant: "全球前沿科研預印本全庫", originEn: "Global Open Scientific Preprint Archive", originJa: "世界の最先端科学論文アーカイブ")
        ]),
        (Int64.max, [
            BookEntry(tokensPerUnit: 70_000_000_000, titleZh: "《Semantic Scholar 论文库》", titleZhHant: "《Semantic Scholar 論文庫》", titleEn: "Semantic Scholar Corpus", titleJa: "Semantic Scholar 論文コーパス", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "基", originZh: "3,880 万篇全球科研文献全集", originZhHant: "3,880 萬篇全球科研文獻全集", originEn: "38.8M Global Research Papers", originJa: "世界3,880万報の研究論文コーパス")
        ])
    ]

    /// 根据 Token 历史自动匹配阶梯书目（优先近 7 日，无数据时回退累计总 Token；低于 3,000 返回 nil）。
    public static func resolve(from history: TokenHistoryResponse, now: Date = Date()) -> TokenBookEquivalent? {
        let s = history.summary
        let useLast7d = s.last7dTokens >= 3_000
        let tokens = useLast7d ? s.last7dTokens : s.totalTokens
        guard tokens >= 3_000 else { return nil }

        let lang = AppUILanguage.current
        let tierBooks = (tiers.first(where: { tokens < $0.maxTokens }) ?? tiers.last!).books

        let daySeed = max(0, Int(now.timeIntervalSince1970 / 86_400))
        let book = tierBooks[daySeed % tierBooks.count]

        let rawCount = Double(tokens) / book.tokensPerUnit
        let formattedCount: String
        if rawCount < 10.0 {
            let rounded = (rawCount * 10.0).rounded() / 10.0
            if abs(rounded - rounded.rounded()) < 0.05 {
                formattedCount = "\(max(1, Int(rounded.rounded())))"
            } else {
                formattedCount = String(format: "%.1f", max(0.1, rounded))
            }
        } else {
            formattedCount = "\(Int(rawCount.rounded()))"
        }

        let isSingle = rawCount < 1.05
        switch lang {
        case .en:
            let period = useLast7d ? "Last 7d" : "Total"
            let unit = isSingle ? book.unitEnSingular : book.unitEnPlural
            let sentence = "\(period) tokens ≈ \(formattedCount) \(unit) \(book.titleEn)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: unit,
                bookTitle: book.titleEn,
                authorOrigin: book.originEn,
                sentence: sentence
            )
        case .ja:
            let period = useLast7d ? "直近7日間の" : "累計"
            let sentence = "\(period)トークン消費は\(book.titleJa) \(formattedCount) \(book.unitJa)分に相当"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitJa,
                bookTitle: book.titleJa,
                authorOrigin: book.originJa,
                sentence: sentence
            )
        case .zhHant:
            let period = useLast7d ? "近 7 日" : "累計"
            let sentence = "\(period)用量相當於 \(formattedCount) \(book.unitZhHant)\(book.titleZhHant)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitZhHant,
                bookTitle: book.titleZhHant,
                authorOrigin: book.originZhHant,
                sentence: sentence
            )
        case .zhHans:
            let period = useLast7d ? "近 7 日" : "累计"
            let sentence = "\(period)用量相当于 \(formattedCount) \(book.unitZh)\(book.titleZh)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitZh,
                bookTitle: book.titleZh,
                authorOrigin: book.originZh,
                sentence: sentence
            )
        }
    }

    /// 计算缓存命中率百分比（0..100）：优先今日有输入记录的日统计，否则回退最近 7 条或全量统计。
    public static func cacheHitRatePercent(from history: TokenHistoryResponse) -> Int? {
        let matrix = history.dailyMatrix
        guard !matrix.isEmpty else { return nil }

        let df = DateFormatter()
        df.locale = Locale(identifier: "en_US_POSIX")
        df.dateFormat = "yyyy-MM-dd"
        let todayKey = df.string(from: Date())

        if let todayRec = matrix.last(where: { $0.date == todayKey }) {
            let promptTotal = todayRec.input + todayRec.cacheRead
            if promptTotal > 0 {
                return Int((Double(todayRec.cacheRead) / Double(promptTotal) * 100.0).rounded())
            }
        }

        let recent = matrix.suffix(7)
        let recentInp = recent.reduce(Int64(0)) { $0 + $1.input }
        let recentCache = recent.reduce(Int64(0)) { $0 + $1.cacheRead }
        if recentInp + recentCache > 0 {
            return Int((Double(recentCache) / Double(recentInp + recentCache) * 100.0).rounded())
        }

        let allInp = matrix.reduce(Int64(0)) { $0 + $1.input }
        let allCache = matrix.reduce(Int64(0)) { $0 + $1.cacheRead }
        if allInp + allCache > 0 {
            return Int((Double(allCache) / Double(allInp + allCache) * 100.0).rounded())
        }
        return nil
    }
}

/// 跨页面共享的 Token 历史轻量缓存（供新建对话启动台零闪烁读取，并由首页/配额弹窗同步写入）。
@Observable
@MainActor
public final class TokenHistoryCache {
    public static let shared = TokenHistoryCache()

    public private(set) var history: TokenHistoryResponse? = nil
    private var lastFetchedAt: Date = .distantPast
    private var lastSessionKey: String? = nil
    private var isFetching: Bool = false
    private let refreshInterval: TimeInterval = 3600

    private init() {}

    public func update(_ response: TokenHistoryResponse?, sessionKey: String? = nil) {
        self.history = response
        if response != nil {
            self.lastFetchedAt = Date()
            self.lastSessionKey = sessionKey ?? AppSettings.shared.serverURL?.absoluteString
        } else {
            self.lastFetchedAt = .distantPast
            self.lastSessionKey = nil
        }
    }

    public func clear() {
        history = nil
        lastFetchedAt = .distantPast
        lastSessionKey = nil
    }

    /// 静默预热缓存（已有新鲜缓存或正在请求时直接跳过，失败静默忽略绝不打扰界面）。
    public func prefetchIfNeeded() async {
        guard let url = AppSettings.shared.serverURL else { return }
        let key = url.absoluteString
        if history != nil && lastSessionKey == key && Date().timeIntervalSince(lastFetchedAt) < refreshInterval {
            return
        }
        guard !isFetching else { return }
        isFetching = true
        defer { isFetching = false }
        if let fetched = try? await APIClient.shared.fetchTokenHistory(baseURL: url, force: false) {
            update(fetched, sessionKey: key)
        }
    }
}
