package com.antigravity.mobile.data.model

import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.flow.MutableStateFlow
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import kotlin.math.abs
import kotlin.math.roundToInt

/**
 * 全球经典文学阶梯折算结果（用于新建对话启动台与 Token 历史看板双处联动）。
 */
data class TokenBookEquivalent(
    val periodLabel: String,
    val formattedCount: String,
    val unit: String,
    val bookTitle: String,
    val authorOrigin: String,
    val sentence: String
) {
    private data class BookEntry(
        val tokensPerUnit: Double,
        val titleZh: String,
        val titleZhHant: String,
        val titleEn: String,
        val titleJa: String,
        val titleTr: String,
        val unitZh: String,
        val unitZhHant: String,
        val unitEnSingular: String,
        val unitEnPlural: String,
        val unitJa: String,
        val unitTr: String,
        val originZh: String,
        val originZhHant: String,
        val originEn: String,
        val originJa: String,
        val originTr: String
    )

    private data class Tier(val maxTokens: Long, val books: List<BookEntry>)

    companion object {
        // 11 档人类经典名著与知识库阶梯（横跨短篇名著至百亿级全球科研文献，每档倍数收敛在 0.6~20×）
        private val TIERS = listOf(
            Tier(
                200_000L, listOf(
                    BookEntry(25_000.0, "《小王子》", "《小王子》", "The Little Prince", "『星の王子さま』", "Küçük Prens", "本", "本", "copy of", "copies of", "冊", "adet", "法国 · 圣埃克苏佩里", "法國 · 聖修伯里", "France · Antoine de Saint-Exupéry", "フランス · サン＝テグジュペリ", "Fransa · Antoine de Saint-Exupéry"),
                    BookEntry(30_000.0, "《变形记》", "《變形記》", "The Metamorphosis", "『変身』", "Dönüşüm", "本", "本", "copy of", "copies of", "冊", "adet", "捷克/奥地利 · 卡夫卡", "捷克/奧地利 · 卡夫卡", "Bohemia · Franz Kafka", "チェコ · フランツ・カフカ", "Bohemya · Franz Kafka"),
                    BookEntry(35_000.0, "《老人与海》", "《老人與海》", "The Old Man and the Sea", "『老人と海』", "İhtiyar Adam ve Deniz", "本", "本", "copy of", "copies of", "冊", "adet", "美国 · 海明威", "美國 · 海明威", "USA · Ernest Hemingway", "アメリカ · ヘミングウェイ", "ABD · Ernest Hemingway")
                )
            ),
            Tier(
                1_000_000L, listOf(
                    BookEntry(40_000.0, "《动物农场》", "《動物農莊》", "Animal Farm", "『動物農場』", "Hayvan Çiftliği", "本", "本", "copy of", "copies of", "冊", "adet", "英国 · 乔治·奥威尔", "英國 · 喬治·歐威爾", "UK · George Orwell", "イギリス · ジョージ・オーウェル", "Birleşik Krallık · George Orwell"),
                    BookEntry(55_000.0, "《牧羊少年奇幻之旅》", "《牧羊少年奇幻之旅》", "The Alchemist", "『アルケミスト』", "Simyacı", "本", "本", "copy of", "copies of", "冊", "adet", "巴西 · 保罗·柯艾略", "巴西 · 保羅·科爾賀", "Brazil · Paulo Coelho", "ブラジル · パウロ・コエーリョ", "Brezilya · Paulo Coelho"),
                    BookEntry(65_000.0, "《了不起的盖茨比》", "《大亨小傳》", "The Great Gatsby", "『グレート・ギャツビー』", "Muhteşem Gatsby", "本", "本", "copy of", "copies of", "冊", "adet", "美国 · 菲茨杰拉德", "美國 · 費茲傑羅", "USA · F. Scott Fitzgerald", "アメリカ · フィッツジェラルド", "ABD · F. Scott Fitzgerald")
                )
            ),
            Tier(
                4_000_000L, listOf(
                    BookEntry(130_000.0, "《一九八四》", "《一九八四》", "1984", "『1984年』", "1984", "本", "本", "copy of", "copies of", "冊", "adet", "英国 · 乔治·奥威尔", "英國 · 喬治·歐威爾", "UK · George Orwell", "イギリス · ジョージ・オーウェル", "Birleşik Krallık · George Orwell"),
                    BookEntry(190_000.0, "《百年孤独》", "《百年孤寂》", "One Hundred Years of Solitude", "『百年の孤独』", "Yüzyıllık Yalnızlık", "本", "本", "copy of", "copies of", "冊", "adet", "哥伦比亚 · 加西亚·马尔克斯", "哥倫比亞 · 加西亞·馬奎斯", "Colombia · Gabriel García Márquez", "コロンビア · ガルシア＝マルケス", "Kolombiya · Gabriel García Márquez"),
                    BookEntry(250_000.0, "《沙丘》", "《沙丘》", "Dune", "『デューン』", "Dune", "本", "本", "copy of", "copies of", "冊", "adet", "美国 · 弗兰克·赫伯特", "美國 · 法蘭克·赫伯特", "USA · Frank Herbert", "アメリカ · フランク・ハーバート", "ABD · Frank Herbert")
                )
            ),
            Tier(
                15_000_000L, listOf(
                    BookEntry(520_000.0, "《堂吉诃德》", "《唐吉訶德》", "Don Quixote", "『ドン・キホーテ』", "Don Kişot", "部", "部", "copy of", "copies of", "部", "adet", "西班牙 · 塞万提斯", "西班牙 · 塞凡提斯", "Spain · Miguel de Cervantes", "スペイン · セルバンテス", "İspanya · Miguel de Cervantes"),
                    BookEntry(620_000.0, "《指环王》全套", "《魔戒》全套", "The Lord of the Rings", "『指輪物語』全巻", "Yüzüklerin Efendisi", "套", "套", "set of", "sets of", "セット", "set", "英国 · 托尔金", "英國 · 托爾金", "UK · J.R.R. Tolkien", "イギリス · トールキン", "Birleşik Krallık · J.R.R. Tolkien"),
                    BookEntry(730_000.0, "《悲惨世界》", "《悲慘世界》", "Les Misérables", "『レ・ミゼラブル』", "Sefiller", "部", "部", "copy of", "copies of", "部", "adet", "法国 · 维克多·雨果", "法國 · 維克多·雨果", "France · Victor Hugo", "フランス · ヴィクトル・ユーゴー", "Fransa · Victor Hugo"),
                    BookEntry(780_000.0, "《战争与和平》", "《戰爭與和平》", "War and Peace", "『戦争と平和』", "Savaş ve Barış", "部", "部", "copy of", "copies of", "部", "adet", "俄国 · 列夫·托尔斯泰", "俄國 · 列夫·托爾斯泰", "Russia · Leo Tolstoy", "ロシア · レフ・トルストイ", "Rusya · Lev Tolstoy"),
                    BookEntry(850_000.0, "《三体》全套", "《三體》全套", "The Three-Body Trilogy", "『三体』三部作", "Üç Cisim Problemi Üçlemesi", "套", "套", "set of", "sets of", "セット", "set", "中国 · 刘慈欣", "中國 · 劉慈欣", "China · Liu Cixin", "中国 · 劉慈欣", "Çin · Liu Cixin")
                )
            ),
            Tier(
                45_000_000L, listOf(
                    BookEntry(1_700_000.0, "《追忆似水年华》全套", "《追憶似水年華》全套", "In Search of Lost Time", "『失われた時を求めて』全巻", "Kayıp Zamanın İzinde", "套", "套", "set of", "sets of", "セット", "set", "法国 · 马塞尔·普鲁斯特", "法國 · 馬塞爾·普魯斯特", "France · Marcel Proust", "フランス · マルセル・プルースト", "Fransa · Marcel Proust"),
                    BookEntry(2_300_000.0, "《冰与火之歌》全套", "《冰與火之歌》全套", "A Song of Ice and Fire", "『氷と炎の歌』全巻", "Buz ve Ateşin Şarkısı", "套", "套", "set of", "sets of", "セット", "set", "美国 · 乔治·R·R·马丁", "美國 · 喬治·R·R·馬丁", "USA · George R.R. Martin", "アメリカ · ジョージ・R・R・マーティン", "ABD · George R.R. Martin")
                )
            ),
            Tier(
                350_000_000L, listOf(
                    BookEntry(55_000_000.0, "《大英百科全书》", "《大英百科全書》", "Encyclopædia Britannica", "『ブリタニカ百科事典』", "Encyclopædia Britannica", "套", "套", "set of", "sets of", "セット", "set", "全球经典参考全书 · 32 卷", "全球經典參考全書 · 32 卷", "Global Reference Classic · 32 Vols", "世界定番の百科事典 · 全32巻", "Küresel Başvuru Klasiği · 32 Cilt")
                )
            ),
            Tier(
                1_200_000_000L, listOf(
                    BookEntry(400_000_000.0, "《永乐大典》", "《永樂大典》", "Yongle Encyclopedia", "『永楽大典』", "Yongle Ansiklopedisi", "部", "部", "edition of", "editions of", "部", "baskı", "中国明代 · 22,877 卷巨型类书", "中國明代 · 22,877 卷巨型類書", "Ming Dynasty · 22,877-Volume Encyclopedia", "明代中国 · 全22,877巻の類書", "Ming Hanedanı · 22.877 Ciltlik Ansiklopedi")
                )
            ),
            Tier(
                4_000_000_000L, listOf(
                    BookEntry(1_000_000_000.0, "《四库全书》", "《四庫全書》", "Siku Quanshu", "『四庫全書』", "Siku Quanshu", "套", "套", "set of", "sets of", "セット", "set", "中国清代 · 79,338 卷官修丛书", "中國清代 · 79,338 卷官修叢書", "Qing Dynasty · 79,338-Volume Imperial Library", "清代中国 · 全79,338巻の叢書", "Qing Hanedanı · 79.338 Ciltlik İmparatorluk Külliyatı")
                )
            ),
            Tier(
                20_000_000_000L, listOf(
                    BookEntry(4_500_000_000.0, "《古登堡计划》全库", "《古騰堡計畫》全庫", "Project Gutenberg Archive", "『プロジェクト・グーテンベルク』全書庫", "Project Gutenberg Arşivi", "座", "座", "archive of", "archives of", "個", "arşiv", "7 万+部人类公版名著全集", "7 萬+部人類公版名著全集", "70,000+ Public-Domain Classics", "7万冊超のパブリックドメイン書庫", "70.000+ Kamu Malı Klasik Eser"),
                    BookEntry(7_000_000_000.0, "《英文维基百科》全站", "《英文維基百科》全站", "English Wikipedia", "英語版ウィキペディア", "İngilizce Vikipedi", "部", "部", "edition of", "editions of", "版", "baskı", "全球开源百科 · 720 万+条目", "全球開源百科 · 720 萬+條目", "Global Open Encyclopedia · 7.2M+ Articles", "世界最大の百科事典 · 720万記事超", "Küresel Açık Ansiklopedi · 7,2M+ Madde")
                )
            ),
            Tier(
                120_000_000_000L, listOf(
                    BookEntry(24_000_000_000.0, "《全语种维基百科》", "《全語種維基百科》", "All-Language Wikipedia", "全言語版ウィキペディア", "Tüm Dillerde Vikipedi", "部", "部", "edition of", "editions of", "版", "baskı", "300+ 语言 · 6,600 万+条目知识库", "300+ 語言 · 6,600 萬+條目知識庫", "300+ Languages · 66M+ Articles", "300言語超 · 6,600万記事超の知識庫", "300+ Dil · 66M+ Maddelik Bilgi Tabanı"),
                    BookEntry(28_000_000_000.0, "《arXiv 学术论文全库》", "《arXiv 學術論文全庫》", "arXiv Scientific Archive", "arXiv 学術論文全アーカイブ", "arXiv Bilimsel Arşivi", "座", "座", "archive of", "archives of", "基", "arşiv", "全球前沿科研预印本全库", "全球前沿科研預印本全庫", "Global Open Scientific Preprint Archive", "世界の最先端科学論文アーカイブ", "Küresel Açık Bilimsel Ön Baskı Arşivi")
                )
            ),
            Tier(
                Long.MAX_VALUE, listOf(
                    BookEntry(70_000_000_000.0, "《Semantic Scholar 论文库》", "《Semantic Scholar 論文庫》", "Semantic Scholar Corpus", "Semantic Scholar 論文コーパス", "Semantic Scholar Külliyatı", "座", "座", "archive of", "archives of", "基", "arşiv", "3,880 万篇全球科研文献全集", "3,880 萬篇全球科研文獻全集", "38.8M Global Research Papers", "世界3,880万報の研究論文コーパス", "38,8M Küresel Araştırma Makalesi")
                )
            )
        )

        fun resolve(history: TokenHistoryResponse, nowMs: Long = System.currentTimeMillis()): TokenBookEquivalent? {
            val s = history.summary
            val useLast7d = s.last7dTokens >= 3_000L
            val tokens = if (useLast7d) s.last7dTokens else s.totalTokens
            if (tokens < 3_000L) return null

            val matched = TIERS.firstOrNull { tokens < it.maxTokens } ?: TIERS.last()
            val tierBooks = matched.books

            val daySeed = ((nowMs / 86_400_000L).toInt()).coerceAtLeast(0)
            val book = tierBooks[daySeed % tierBooks.size]

            val rawCount = tokens.toDouble() / book.tokensPerUnit
            val formattedCount = if (rawCount < 10.0) {
                val rounded = (rawCount * 10.0).roundToInt() / 10.0
                if (abs(rounded - rounded.roundToInt()) < 0.05) {
                    rounded.roundToInt().coerceAtLeast(1).toString()
                } else {
                    String.format(Locale.US, "%.1f", rounded.coerceAtLeast(0.1))
                }
            } else {
                rawCount.roundToInt().toString()
            }

            val isSingle = rawCount < 1.05
            return when (L10n.currentLang) {
                L10n.AppLang.EN -> {
                    val period = if (useLast7d) "Last 7d" else "Total"
                    val unit = if (isSingle) book.unitEnSingular else book.unitEnPlural
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titleEn,
                        authorOrigin = book.originEn,
                        sentence = "$period tokens ≈ $formattedCount $unit ${book.titleEn}"
                    )
                }
                L10n.AppLang.JA -> {
                    val period = if (useLast7d) "直近7日間の" else "累計"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitJa,
                        bookTitle = book.titleJa,
                        authorOrigin = book.originJa,
                        sentence = "${period}トークン消費は${book.titleJa} ${formattedCount}${book.unitJa}分に相当"
                    )
                }
                L10n.AppLang.TR -> {
                    val period = if (useLast7d) "Son 7 gün" else "Toplam"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitTr,
                        bookTitle = book.titleTr,
                        authorOrigin = book.originTr,
                        sentence = "$period token ≈ $formattedCount ${book.unitTr} ${book.titleTr}"
                    )
                }
                L10n.AppLang.ZH_HANT -> {
                    val period = if (useLast7d) "近 7 日" else "累計"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitZhHant,
                        bookTitle = book.titleZhHant,
                        authorOrigin = book.originZhHant,
                        sentence = "${period}用量相當於 $formattedCount ${book.unitZhHant}${book.titleZhHant}"
                    )
                }
                L10n.AppLang.ZH -> {
                    val period = if (useLast7d) "近 7 日" else "累计"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitZh,
                        bookTitle = book.titleZh,
                        authorOrigin = book.originZh,
                        sentence = "${period}用量相当于 $formattedCount ${book.unitZh}${book.titleZh}"
                    )
                }
            }
        }

        fun cacheHitRatePercent(history: TokenHistoryResponse): Int? {
            val matrix = history.dailyMatrix
            if (matrix.isEmpty()) return null

            val todayKey = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
            matrix.lastOrNull { it.date == todayKey }?.let { rec ->
                val promptTotal = rec.input + rec.cacheRead
                if (promptTotal > 0L) {
                    return ((rec.cacheRead.toDouble() / promptTotal.toDouble()) * 100.0).roundToInt()
                }
            }

            val recent = matrix.takeLast(7)
            val recentInp = recent.sumOf { it.input }
            val recentCache = recent.sumOf { it.cacheRead }
            if (recentInp + recentCache > 0L) {
                return ((recentCache.toDouble() / (recentInp + recentCache).toDouble()) * 100.0).roundToInt()
            }

            val allInp = matrix.sumOf { it.input }
            val allCache = matrix.sumOf { it.cacheRead }
            if (allInp + allCache > 0L) {
                return ((allCache.toDouble() / (allInp + allCache).toDouble()) * 100.0).roundToInt()
            }
            return null
        }
    }
}

/** 跨页面共享的 Token 历史轻量缓存（供新建对话启动台零闪烁读取）。 */
object TokenHistoryCache {
    val history = MutableStateFlow<TokenHistoryResponse?>(null)
}
