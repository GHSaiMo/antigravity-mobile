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
        val titleVi: String,
        val titleKo: String,
        val titlePtBR: String,
        val titleRu: String,
        val titleEs: String,
        val titleDe: String,
        val titleFr: String,
        val titleId: String,
        val titleTh: String,
        val titleIt: String,
        val titlePl: String,
        val titleAr: String,
        val titleUk: String,
        val titleHe: String,
        val titleMs: String,
        val unitZh: String,
        val unitZhHant: String,
        val unitEnSingular: String,
        val unitEnPlural: String,
        val unitJa: String,
        val unitTr: String,
        val unitVi: String,
        val unitKo: String,
        val unitPtBRSingular: String,
        val unitPtBRPlural: String,
        val unitRu: String,
        val unitEsSingular: String,
        val unitEsPlural: String,
        val unitDeSingular: String,
        val unitDePlural: String,
        val unitFrSingular: String,
        val unitFrPlural: String,
        val unitId: String,
        val unitTh: String,
        val unitItSingular: String,
        val unitItPlural: String,
        val unitPl: String,
        val unitAr: String,
        val unitUk: String,
        val unitHe: String,
        val unitMs: String,
        val originZh: String,
        val originZhHant: String,
        val originEn: String,
        val originJa: String,
        val originTr: String,
        val originVi: String,
        val originKo: String,
        val originPtBR: String,
        val originRu: String,
        val originEs: String,
        val originDe: String,
        val originFr: String,
        val originId: String,
        val originTh: String,
        val originIt: String,
        val originPl: String,
        val originAr: String,
        val originUk: String,
        val originHe: String,
        val originMs: String
    )

    private data class Tier(val maxTokens: Long, val books: List<BookEntry>)

    companion object {
        // 11 档人类经典名著与知识库阶梯（横跨短篇名著至百亿级全球科研文献，每档倍数收敛在 0.6~20×）
        private val TIERS = listOf(
            Tier(
                200_000L, listOf(
                    BookEntry(25_000.0, "《小王子》", "《小王子》", "The Little Prince", "『星の王子さま』", "Küçük Prens", "Hoàng Tử Bé", "《어린 왕자》", "O Pequeno Príncipe", "«Маленький принц»", "El Principito", "Der kleine Prinz", "« Le Petit Prince »", "Pangeran Kecil", "เจ้าชายน้อย", "«Il Piccolo Principe»", "«Mały Książę»", "«الأمير الصغير»", "«Маленький принц»", "\"הנסיך הקטן\"", "Putera Kecil", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "法国 · 圣埃克苏佩里", "法國 · 聖修伯里", "France · Antoine de Saint-Exupéry", "フランス · サン＝テグジュペリ", "Fransa · Antoine de Saint-Exupéry", "Pháp · Antoine de Saint-Exupéry", "프랑스 · 앙투안 드 생텍쥐페리", "França · Antoine de Saint-Exupéry", "Франция · Антуан де Сент-Экзюпери", "Francia · Antoine de Saint-Exupéry", "Frankreich · Antoine de Saint-Exupéry", "France · Antoine de Saint-Exupéry", "Prancis · Antoine de Saint-Exupéry", "ฝรั่งเศส · อ็องตวน เดอ แซ็งแตกซูเปรี", "Francia · Antoine de Saint-Exupéry", "Francja · Antoine de Saint-Exupéry", "فرنسا · أنطوان دو سانت إكزوبيري", "Франція · Антуан де Сент-Екзюпері", "צרפת · אנטואן דה סנט-אכזופרי", "Perancis · Antoine de Saint-Exupéry"),
                    BookEntry(30_000.0, "《变形记》", "《變形記》", "The Metamorphosis", "『変身』", "Dönüşüm", "Hóa Thân", "《변신》", "A Metamorfose", "«Превращение»", "La metamorfosis", "Die Verwandlung", "« La Métamorphose »", "Metamorfosis", "กลายพันธุ์ (The Metamorphosis)", "«La metamorfosi»", "«Przemiana»", "«المسخ»", "«Перевтілення»", "\"הגלגול\"", "Metamorfosis", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "捷克/奥地利 · 卡夫卡", "捷克/奧地利 · 卡夫卡", "Bohemia · Franz Kafka", "チェコ · フランツ・カフカ", "Bohemya · Franz Kafka", "Bohemia · Franz Kafka", "체코 · 프란츠 카프카", "Boêmia · Franz Kafka", "Богемия · Франц Кафка", "Bohemia · Franz Kafka", "Böhmen · Franz Kafka", "Bohême · Franz Kafka", "Bohemia · Franz Kafka", "โบฮีเมีย · ฟรันซ์ คาฟคา", "Boemia · Franz Kafka", "Czechy · Franz Kafka", "بوهيميا · فرانز كافكا", "Богемія · Франц Кафка", "בוהמיה · פרנץ קפקא", "Bohemia · Franz Kafka"),
                    BookEntry(35_000.0, "《老人与海》", "《老人與海》", "The Old Man and the Sea", "『老人と海』", "İhtiyar Adam ve Deniz", "Ông Già và Biển Cả", "《노인과 바다》", "O Velho e o Mar", "«Старик и море»", "El viejo y el mar", "Der alte Mann und das Meer", "« Le Vieil Homme et la Mer »", "Lelaki Tua dan Laut", "เฒ่าผจญทะเล", "«Il vecchio e il mare»", "«Stary człowiek i morze»", "«الشيخ والبحر»", "«Старий і море»", "\"הזקן והים\"", "Orang Tua dan Laut", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "美国 · 海明威", "美國 · 海明威", "USA · Ernest Hemingway", "アメリカ · ヘミングウェイ", "ABD · Ernest Hemingway", "Mỹ · Ernest Hemingway", "미국 · 어니스트 헤밍웨이", "EUA · Ernest Hemingway", "США · Эрнест Хемингуэй", "EE. UU. · Ernest Hemingway", "USA · Ernest Hemingway", "États-Unis · Ernest Hemingway", "AS · Ernest Hemingway", "สหรัฐฯ · เออร์เนสต์ เฮมิงเวย์", "USA · Ernest Hemingway", "USA · Ernest Hemingway", "الولايات المتحدة · إرنست همنغواي", "США · Ернест Гемінґвей", "ארה\"ב · ארנסט המינגוויי", "AS · Ernest Hemingway")
                )
            ),
            Tier(
                1_000_000L, listOf(
                    BookEntry(40_000.0, "《动物农场》", "《動物農莊》", "Animal Farm", "『動物農場』", "Hayvan Çiftliği", "Trại Súc Vật", "《동물농장》", "A Revolução dos Bichos", "«Скотный двор»", "Rebelión en la granja", "Farm der Tiere", "« La Ferme des animaux »", "Peternakan Binatang", "แอนิมอลฟาร์ม", "«La fattoria degli animali»", "«Folwark zwierzęcy»", "«مزرعة الحيوان»", "«Колгосп тварин»", "\"חוות החיות\"", "Animal Farm", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "英国 · 乔治·奥威尔", "英國 · 喬治·歐威爾", "UK · George Orwell", "イギリス · ジョージ・オーウェル", "Birleşik Krallık · George Orwell", "Anh · George Orwell", "영국 · 조지 오웰", "Reino Unido · George Orwell", "Великобритания · Джордж Оруэлл", "Reino Unido · George Orwell", "Großbritannien · George Orwell", "Royaume-Uni · George Orwell", "Inggris · George Orwell", "สหราชอาณาจักร · จอร์จ ออร์เวลล์", "Regno Unito · George Orwell", "Wielka Brytania · George Orwell", "المملكة المتحدة · جورج أورويل", "Велика Британія · Джордж Орвелл", "בריטניה · ג'ורג' אורוול", "UK · George Orwell"),
                    BookEntry(55_000.0, "《牧羊少年奇幻之旅》", "《牧羊少年奇幻之旅》", "The Alchemist", "『アルケミスト』", "Simyacı", "Nhà Giả Kim", "《연금술사》", "O Alquimista", "«Алхимик»", "El Alquimista", "Der Alchimist", "« L'Alchimiste »", "Sang Alkemis", "ขุมทรัพย์ที่ปลายฝัน", "«L'Alchimista»", "«Alchemik»", "«الخيميائي»", "«Алхімік»", "\"האלכימאי\"", "Sang Alkemis", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "巴西 · 保罗·柯艾略", "巴西 · 保羅·科爾賀", "Brazil · Paulo Coelho", "ブラジル · パウロ・コエーリョ", "Brezilya · Paulo Coelho", "Brazil · Paulo Coelho", "브라질 · 파울로 코엘료", "Brasil · Paulo Coelho", "Бразилия · Пауло Коэльо", "Brasil · Paulo Coelho", "Brasilien · Paulo Coelho", "Brésil · Paulo Coelho", "Brasil · Paulo Coelho", "บราซิล · เปาโล คูเอลโย", "Brasile · Paulo Coelho", "Brazylia · Paulo Coelho", "البرازيل · باولو كويلو", "Бразилія · Пауло Коельйо", "ברזיל · פאולו קואלו", "Brazil · Paulo Coelho"),
                    BookEntry(65_000.0, "《了不起的盖茨比》", "《大亨小傳》", "The Great Gatsby", "『グレート・ギャツビー』", "Muhteşem Gatsby", "Đại Gia Gatsby", "《위대한 개츠비》", "O Grande Gatsby", "«Великий Гэтсби»", "El gran Gatsby", "Der große Gatsby", "« Gatsby le Magnifique »", "The Great Gatsby", "เดอะเกรตแกตส์บี", "«Il grande Gatsby»", "«Wielki Gatsby»", "«غاتسبي العظيم»", "«Великий Гетсбі»", "\"גטסבי הגדול\"", "The Great Gatsby", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "美国 · 菲茨杰拉德", "美國 · 費茲傑羅", "USA · F. Scott Fitzgerald", "アメリカ · フィッツジェラルド", "ABD · F. Scott Fitzgerald", "Mỹ · F. Scott Fitzgerald", "미국 · F. 스콧 피츠제럴드", "EUA · F. Scott Fitzgerald", "США · Ф. Скотт Фицджеральд", "EE. UU. · F. Scott Fitzgerald", "USA · F. Scott Fitzgerald", "États-Unis · F. Scott Fitzgerald", "AS · F. Scott Fitzgerald", "สหรัฐฯ · เอฟ. สกอตต์ ฟิตซ์เจอรัลด์", "USA · F. Scott Fitzgerald", "USA · F. Scott Fitzgerald", "الولايات المتحدة · إف. سكوت فيتزجيرالد", "США · Ф. Скотт Фіцджеральд", "ארה\"ב · פ. סקוט פיצג'רלד", "AS · F. Scott Fitzgerald")
                )
            ),
            Tier(
                4_000_000L, listOf(
                    BookEntry(130_000.0, "《一九八四》", "《一九八四》", "1984", "『1984年』", "1984", "1984", "《1984》", "1984", "«1984»", "1984", "1984", "« 1984 »", "1984", "1984", "«1984»", "«Rok 1984»", "«1984»", "«1984»", "\"1984\"", "1984", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "英国 · 乔治·奥威尔", "英國 · 喬治·歐威爾", "UK · George Orwell", "イギリス · ジョージ・オーウェル", "Birleşik Krallık · George Orwell", "Anh · George Orwell", "영국 · 조지 오웰", "Reino Unido · George Orwell", "Великобритания · Джордж Оруэлл", "Reino Unido · George Orwell", "Großbritannien · George Orwell", "Royaume-Uni · George Orwell", "Inggris · George Orwell", "สหราชอาณาจักร · จอร์จ ออร์เวลล์", "Regno Unito · George Orwell", "Wielka Brytania · George Orwell", "المملكة المتحدة · جورج أورويل", "Велика Британія · Джордж Орвелл", "בריטניה · ג'ורג' אורוול", "UK · George Orwell"),
                    BookEntry(190_000.0, "《百年孤独》", "《百年孤寂》", "One Hundred Years of Solitude", "『百年の孤独』", "Yüzyıllık Yalnızlık", "Trăm Năm Cô Đơn", "《백년의 고독》", "Cem Anos de Solidão", "«Сто лет одиночества»", "Cien años de soledad", "Hundert Jahre Einsamkeit", "« Cent ans de solitude »", "Seratus Tahun Kesunyian", "หนึ่งร้อยปีแห่งความโดดเดี่ยว", "«Cent'anni di solitudine»", "«Sto lat samotności»", "«مئة عام من العزلة»", "«Сто років самотності»", "\"מאה שנים של בדידות\"", "Seratus Tahun Kesunyian", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "哥伦比亚 · 加西亚·马尔克斯", "哥倫比亞 · 加西亞·馬奎斯", "Colombia · Gabriel García Márquez", "コロンビア · ガルシア＝マルケス", "Kolombiya · Gabriel García Márquez", "Colombia · Gabriel García Márquez", "콜롬비아 · 가브리엘 가르시아 마르케스", "Colômbia · Gabriel García Márquez", "Колумбия · Габриэль Гарсиа Маркес", "Colombia · Gabriel García Márquez", "Kolumbien · Gabriel García Márquez", "Colombie · Gabriel García Márquez", "Kolombia · Gabriel García Márquez", "โคลอมเบีย · กาบริเอล การ์เซีย มาร์เกซ", "Colombia · Gabriel García Márquez", "Kolumbia · Gabriel García Márquez", "كولومبيا · غابرييل غارسيا ماركيز", "Колумбія · Габріель Гарсія Маркес", "קולומביה · גבריאל גארסיה מארקס", "Colombia · Gabriel García Márquez"),
                    BookEntry(250_000.0, "《沙丘》", "《沙丘》", "Dune", "『デューン』", "Dune", "Xứ Cát (Dune)", "《듄》", "Duna", "«Дюна»", "Dune", "Der Wüstenplanet (Dune)", "« Dune »", "Dune", "ดูน (Dune)", "«Dune»", "«Diuna»", "«كثيب (Dune)»", "«Дюна»", "\"חולית (Dune)\"", "Dune", "本", "本", "copy of", "copies of", "冊", "adet", "cuốn", "권", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "美国 · 弗兰克·赫伯特", "美國 · 法蘭克·赫伯特", "USA · Frank Herbert", "アメリカ · フランク・ハーバート", "ABD · Frank Herbert", "Mỹ · Frank Herbert", "미국 · 프랭크 허버트", "EUA · Frank Herbert", "США · Фрэнк Герберт", "EE. UU. · Frank Herbert", "USA · Frank Herbert", "États-Unis · Frank Herbert", "AS · Frank Herbert", "สหรัฐฯ · แฟรงก์ เฮอร์เบิร์ต", "USA · Frank Herbert", "USA · Frank Herbert", "الولايات المتحدة · فرانك هربرت", "США · Френк Герберт", "ארה\"ב · פרנק הרברט", "AS · Frank Herbert")
                )
            ),
            Tier(
                15_000_000L, listOf(
                    BookEntry(520_000.0, "《堂吉诃德》", "《唐吉訶德》", "Don Quixote", "『ドン・キホーテ』", "Don Kişot", "Đôn Ki-hô-tê", "《돈키호테》", "Dom Quixote", "«Дон Кихот»", "Don Quijote", "Don Quijote", "« Don Quichotte »", "Don Quixote", "ดอนกิโฆเต้", "«Don Chisciotte»", "«Don Kichot»", "«دون كيخوتي»", "«Дон Кіхот»", "\"דון קיחוטה\"", "Don Quixote", "部", "部", "copy of", "copies of", "部", "adet", "bộ", "부", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "เล่ม", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "西班牙 · 塞万提斯", "西班牙 · 塞凡提斯", "Spain · Miguel de Cervantes", "スペイン · セルバンテス", "İspanya · Miguel de Cervantes", "Tây Ban Nha · Miguel de Cervantes", "스페인 · 미겔 데 세르반테스", "Espanha · Miguel de Cervantes", "Испания · Мигель де Сервантес", "España · Miguel de Cervantes", "Spanien · Miguel de Cervantes", "Espagne · Miguel de Cervantes", "Spanyol · Miguel de Cervantes", "สเปน · มิเกล เด เซร์บันเตส", "Spagna · Miguel de Cervantes", "Hiszpania · Miguel de Cervantes", "إسبانيا · ميغيل دي ثيربانتس", "Іспанія · Мігель де Сервантес", "ספרד · מיגל דה סרוואנטס", "Sepanyol · Miguel de Cervantes"),
                    BookEntry(620_000.0, "《指环王》全套", "《魔戒》全套", "The Lord of the Rings", "『指輪物語』全巻", "Yüzüklerin Efendisi", "Chúa Tể Những Chiếc Nhẫn", "《반지의 제왕》 전집", "O Senhor dos Anéis", "«Властелин колец»", "El Señor de los Anillos", "Der Herr der Ringe", "« Le Seigneur des anneaux »", "The Lord of the Rings", "เดอะลอร์ดออฟเดอะริงส์", "«Il Signore degli Anelli»", "«Władca Pierścieni»", "«سيد الخواتم»", "«Володар перснів»", "\"שר הטבעות\"", "The Lord of the Rings", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção de", "coleções de", "×", "colección de", "colecciones de", "Gesamtausgabe von", "Gesamtausgaben von", "intégrale de", "intégrales de", "set", "ชุด", "edizione integrale di", "edizioni integrali di", "×", "×", "×", "×", "set", "英国 · 托尔金", "英國 · 托爾金", "UK · J.R.R. Tolkien", "イギリス · トールキン", "Birleşik Krallık · J.R.R. Tolkien", "Anh · J.R.R. Tolkien", "영국 · J.R.R. 톨킨", "Reino Unido · J.R.R. Tolkien", "Великобритания · Дж. Р. Р. Толкин", "Reino Unido · J.R.R. Tolkien", "Großbritannien · J.R.R. Tolkien", "Royaume-Uni · J.R.R. Tolkien", "Inggris · J.R.R. Tolkien", "สหราชอาณาจักร · เจ. อาร์. อาร์. โทลคีน", "Regno Unito · J.R.R. Tolkien", "Wielka Brytania · J.R.R. Tolkien", "المملكة المتحدة · ج. ر. ر. تولكين", "Велика Британія · Дж. Р. Р. Толкін", "בריטניה · ג'. ר. ר. טולקין", "UK · J.R.R. Tolkien"),
                    BookEntry(730_000.0, "《悲惨世界》", "《悲慘世界》", "Les Misérables", "『レ・ミゼラブル』", "Sefiller", "Những Người Khốn Khổ", "《레 미제라블》", "Os Miseráveis", "«Отверженные»", "Los miserables", "Die Elenden", "« Les Misérables »", "Les Misérables", "เหยื่ออธรรม (Les Misérables)", "«I Miserabili»", "«Nędznicy»", "«البؤساء»", "«Знедолені»", "\"עלובי החיים\"", "Les Misérables", "部", "部", "copy of", "copies of", "部", "adet", "bộ", "부", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "ชุด", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "法国 · 维克多·雨果", "法國 · 維克多·雨果", "France · Victor Hugo", "フランス · ヴィクトル・ユーゴー", "Fransa · Victor Hugo", "Pháp · Victor Hugo", "프랑스 · 빅토르 위고", "França · Victor Hugo", "Франция · Виктор Гюго", "Francia · Victor Hugo", "Frankreich · Victor Hugo", "France · Victor Hugo", "Prancis · Victor Hugo", "ฝรั่งเศส · วิกตอร์ อูโก", "Francia · Victor Hugo", "Francja · Victor Hugo", "فرنسا · فيكتور هوغو", "Франція · Віктор Гюго", "צרפת · ויקטור הוגו", "Perancis · Victor Hugo"),
                    BookEntry(780_000.0, "《战争与和平》", "《戰爭與和平》", "War and Peace", "『戦争と平和』", "Savaş ve Barış", "Chiến Tranh và Hòa Bình", "《전쟁과 평화》", "Guerra e Paz", "«Война и мир»", "Guerra y paz", "Krieg und Frieden", "« Guerre et Paix »", "Perang dan Damai", "สงครามและสันติภาพ", "«Guerra e pace»", "«Wojna i pokój»", "«الحرب والسلام»", "«Війна і мир»", "\"מלחמה ושלום\"", "Perang dan Damai", "部", "部", "copy of", "copies of", "部", "adet", "bộ", "부", "cópia de", "cópias de", "×", "ejemplar de", "ejemplares de", "Ausgabe von", "Ausgaben von", "exemplaire de", "exemplaires de", "salinan", "ชุด", "copia di", "copie di", "×", "×", "×", "×", "naskhah", "俄国 · 列夫·托尔斯泰", "俄國 · 列夫·托爾斯泰", "Russia · Leo Tolstoy", "ロシア · レフ・トルストイ", "Rusya · Lev Tolstoy", "Nga · Lev Tolstoy", "러시아 · 레프 톨스토이", "Rússia · Liev Tolstói", "Россия · Лев Толстой", "Rusia · León Tolstói", "Russland · Lew Tolstoi", "Russie · Léon Tolstoï", "Rusia · Leo Tolstoy", "รัสเซีย · ลีโอ ตอลสตอย", "Russia · Lev Tolstoj", "Rosja · Lew Tołstoj", "روسيا · ليو تولستوي", "Росія · Лев Толстой", "רוסיה · לב טולסטוי", "Rusia · Leo Tolstoy"),
                    BookEntry(850_000.0, "《三体》全套", "《三體》全套", "The Three-Body Trilogy", "『三体』三部作", "Üç Cisim Problemi Üçlemesi", "Tam Thể (Trọn bộ)", "《삼체》 3부작", "Trilogia O Problema dos Três Corpos", "трилогии «Задача трёх тел»", "la trilogía El problema de los tres cuerpos", "der Trisolaris-Trilogie", "la trilogie « Le Problème à trois corps »", "Trilogi The Three-Body Problem", "ไตรภาคดาวซานถี่", "«Il problema dei tre corpi» (trilogia)", "trylogii «Problem trzech ciał»", "ثلاثية «معضلة الأجسام الثلاثة»", "трилогії «Проблема трьох тіл»", "טרילוגיית \"בעיית שלושת הגופים\"", "Trilogi The Three-Body Problem", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção de", "coleções de", "×", "colección de", "colecciones de", "Gesamtausgabe", "Gesamtausgaben", "intégrale de", "intégrales de", "set", "ชุด", "edizione integrale di", "edizioni integrali di", "×", "×", "×", "×", "set", "中国 · 刘慈欣", "中國 · 劉慈欣", "China · Liu Cixin", "中国 · 劉慈欣", "Çin · Liu Cixin", "Trung Quốc · Lưu Từ Hân", "중국 · 류츠신", "China · Liu Cixin", "Китай · Лю Цысинь", "China · Liu Cixin", "China · Liu Cixin", "Chine · Liu Cixin", "Tiongkok · Liu Cixin", "จีน · หลิว ฉือซิน", "Cina · Liu Cixin", "Chiny · Liu Cixin", "الصين · ليو تسيشين", "Китай · Лю Цисінь", "סין · ליו צישין", "China · Liu Cixin")
                )
            ),
            Tier(
                45_000_000L, listOf(
                    BookEntry(1_700_000.0, "《追忆似水年华》全套", "《追憶似水年華》全套", "In Search of Lost Time", "『失われた時を求めて』全巻", "Kayıp Zamanın İzinde", "Đi Tìm Thời Gian Đã Mất", "《잃어버린 시간을 찾아서》 전집", "Em Busca do Tempo Perdido", "«В поисках утраченного времени»", "En busca del tiempo perdido", "Auf der Suche nach der verlorenen Zeit", "« À la recherche du temps perdu »", "Mencari Waktu yang Hilang", "ตามหาเวลาที่หายไป", "«Alla ricerca del tempo perduto»", "«W poszukiwaniu straconego czasu»", "«البحث عن الزمن المفقود»", "«У пошуках утраченого часу»", "\"בעקבות הזמן האבוד\"", "Mencari Masa yang Hilang", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção de", "coleções de", "×", "colección de", "colecciones de", "Gesamtausgabe von", "Gesamtausgaben von", "intégrale de", "intégrales de", "set", "ชุด", "edizione integrale di", "edizioni integrali di", "×", "×", "×", "×", "set", "法国 · 马塞尔·普鲁斯特", "法國 · 馬塞爾·普魯斯特", "France · Marcel Proust", "フランス · マルセル・プルースト", "Fransa · Marcel Proust", "Pháp · Marcel Proust", "프랑스 · 마르셀 프루스트", "França · Marcel Proust", "Франция · Марсель Пруст", "Francia · Marcel Proust", "Frankreich · Marcel Proust", "France · Marcel Proust", "Prancis · Marcel Proust", "ฝรั่งเศส · มาร์แซล พรุสต์", "Francia · Marcel Proust", "Francja · Marcel Proust", "فرنسا · مارسيل بروست", "Франція · Марсель Пруст", "צרפת · מרסל פרוסט", "Perancis · Marcel Proust"),
                    BookEntry(2_300_000.0, "《冰与火之歌》全套", "《冰與火之歌》全套", "A Song of Ice and Fire", "『氷と炎の歌』全巻", "Buz ve Ateşin Şarkısı", "Trò Chơi Vương Quyền (Trọn bộ)", "《얼음과 불의 노래》 전집", "As Crônicas de Gelo e Fogo", "«Песнь льда и пламени»", "Canción de hielo y fuego", "Das Lied von Eis und Feuer", "« Le Trône de fer »", "A Song of Ice and Fire", "มหาศึกชิงบัลลังก์", "«Cronache del ghiaccio e del fuoco»", "«Pieśń lodu i ognia»", "«أغنية الجليد والنار»", "«Пісня льоду й полум'я»", "\"שיר של אש ושל קרח\"", "A Song of Ice and Fire", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção de", "coleções de", "×", "colección de", "colecciones de", "Gesamtausgabe von", "Gesamtausgaben von", "intégrale de", "intégrales de", "set", "ชุด", "edizione integrale di", "edizioni integrali di", "×", "×", "×", "×", "set", "美国 · 乔治·R·R·马丁", "美國 · 喬治·R·R·馬丁", "USA · George R.R. Martin", "アメリカ · ジョージ・R・R・マーティン", "ABD · George R.R. Martin", "Mỹ · George R.R. Martin", "미국 · 조지 R.R. 마틴", "EUA · George R.R. Martin", "США · Джордж Р. Р. Мартин", "EE. UU. · George R.R. Martin", "USA · George R.R. Martin", "États-Unis · George R.R. Martin", "AS · George R.R. Martin", "สหรัฐฯ · จอร์จ อาร์. อาร์. มาร์ติน", "USA · George R.R. Martin", "USA · George R.R. Martin", "الولايات المتحدة · جورج ر. ر. مارتن", "США · Джордж Р. Р. Мартін", "ארה\"ב · ג'ורג' ר. ר. מרטין", "AS · George R.R. Martin")
                )
            ),
            Tier(
                350_000_000L, listOf(
                    BookEntry(55_000_000.0, "《大英百科全书》", "《大英百科全書》", "Encyclopædia Britannica", "『ブリタニカ百科事典』", "Encyclopædia Britannica", "Bách khoa toàn thư Britannica", "《브리태니커 백과사전》", "Encyclopædia Britannica", "«Британской энциклопедии»", "Encyclopædia Britannica", "Encyclopædia Britannica", "Encyclopædia Britannica", "Encyclopædia Britannica", "สารานุกรมบริแทนนิกา", "Encyclopædia Britannica", "Encyclopædia Britannica", "الموسوعة البريطانية (Britannica)", "«Британської енциклопедії»", "האנציקלופדיה הבריטית (Britannica)", "Encyclopædia Britannica", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção da", "coleções da", "×", "colección de", "colecciones de", "Ausgabe der", "Ausgaben der", "édition de l'", "éditions de l'", "set", "ชุด", "edizione dell'", "edizioni dell'", "×", "×", "×", "×", "set", "全球经典参考全书 · 32 卷", "全球經典參考全書 · 32 卷", "Global Reference Classic · 32 Vols", "世界定番の百科事典 · 全32巻", "Küresel Başvuru Klasiği · 32 Cilt", "Bách khoa kinh điển · 32 tập", "세계 대표 백과사전 · 전 32권", "Referência Clássica Global · 32 Vols", "Классический справочник · 32 тома", "Referencia clásica global · 32 vols.", "Weltklassiker · 32 Bände", "Référence classique · 32 vol.", "Ensiklopedia Klasik · 32 Jilid", "สารานุกรมอ้างอิงระดับโลก · 32 เล่ม", "Classico di riferimento globale · 32 vol.", "Klasyczna encyklopedia · 32 tomy", "مرجع عالمي كلاسيكي · 32 مجلداً", "Класична енциклопедія · 32 томи", "אנציקלופדיית עיון קלאסית · 32 כרכים", "Ensiklopedia Rujukan Klasik · 32 Jilid")
                )
            ),
            Tier(
                1_200_000_000L, listOf(
                    BookEntry(400_000_000.0, "《永乐大典》", "《永樂大典》", "Yongle Encyclopedia", "『永楽大典』", "Yongle Ansiklopedisi", "Vĩnh Lạc Đại Điển", "《영락대전》", "Enciclopédia Yongle", "«Энциклопедии Юнлэ»", "Enciclopedia Yongle", "Yongle-Enzyklopädie", "Encyclopédie de Yongle", "Ensiklopedia Yongle", "สารานุกรมหย่งเล่อ", "Enciclopedia Yongle", "Encyklopedia Yongle", "موسوعة يونغلي (Yongle)", "«Енциклопедії Юнле»", "אנציקלופדיית יונגלה (Yongle)", "Ensiklopedia Yongle", "部", "部", "edition of", "editions of", "部", "baskı", "bộ", "부", "edição da", "edições da", "×", "edición de la", "ediciones de la", "Ausgabe der", "Ausgaben der", "édition de l'", "éditions de l'", "edisi", "ชุด", "edizione dell'", "edizioni dell'", "×", "×", "×", "×", "edisi", "中国明代 · 22,877 卷巨型类书", "中國明代 · 22,877 卷巨型類書", "Ming Dynasty · 22,877-Volume Encyclopedia", "明代中国 · 全22,877巻の類書", "Ming Hanedanı · 22.877 Ciltlik Ansiklopedi", "Triều Minh · Bộ bách khoa 22.877 quyển", "중국 명나라 · 22,877권 대백과", "Dinastia Ming · Enciclopédia de 22.877 volumes", "Династия Мин · 22 877 томов", "Dinastía Ming · 22.877 volúmenes", "Ming-Dynastie · 22.877 Bände", "Dynastie Ming · 22 877 volumes", "Dinasti Ming · 22.877 jilid", "ราชวงศ์หมิง · 22,877 เล่ม", "Dinastia Ming · 22.877 volumi", "Dynastia Ming · 22 877 tomów", "سلالة مينغ · موسوعة من 22,877 مجلداً", "Династія Мін · 22 877 томів", "שושלת מינג · אנציקלופדיה בת 22,877 כרכים", "Dinasti Ming · Ensiklopedia 22,877 Jilid")
                )
            ),
            Tier(
                4_000_000_000L, listOf(
                    BookEntry(1_000_000_000.0, "《四库全书》", "《四庫全書》", "Siku Quanshu", "『四庫全書』", "Siku Quanshu", "Tứ Khố Toàn Thư", "《사고전서》", "Siku Quanshu", "«Сыку цюаньшу»", "Siku Quanshu", "Siku Quanshu", "Siku Quanshu", "Siku Quanshu", "ซื่อคู่เฉวียนซู", "Siku Quanshu", "Siku Quanshu", "موسوعة سيكو تشوانشو (Siku Quanshu)", "«Сику цюаньшу»", "סיקו צ'ואנשו (Siku Quanshu)", "Siku Quanshu", "套", "套", "set of", "sets of", "セット", "set", "bộ", "세트", "coleção do", "coleções do", "×", "colección de", "colecciones de", "Ausgabe des", "Ausgaben des", "édition du", "éditions du", "set", "ชุด", "edizione del", "edizioni del", "×", "×", "×", "×", "set", "中国清代 · 79,338 卷官修丛书", "中國清代 · 79,338 卷官修叢書", "Qing Dynasty · 79,338-Volume Imperial Library", "清代中国 · 全79,338巻の叢書", "Qing Hanedanı · 79.338 Ciltlik İmparatorluk Külliyatı", "Triều Thanh · Tàng thư 79.338 quyển", "중국 청나라 · 79,338권 황실 총서", "Dinastia Qing · Biblioteca Imperial de 79.338 volumes", "Династия Цин · 79 338 томов", "Dinastía Qing · 79.338 volúmenes", "Qing-Dynastie · 79.338 Bände", "Dynastie Qing · 79 338 volumes", "Dinasti Qing · 79.338 jilid", "ราชวงศ์ชิง · 79,338 เล่ม", "Dinastia Qing · 79.338 volumi", "Dynastia Qing · 79 338 tomów", "سلالة تشينغ · مكتبة إمبراطورية من 79,338 مجلداً", "Династія Цін · 79 338 томів", "שושלת צ'ינג · ספרייה קיסרית בת 79,338 כרכים", "Dinasti Qing · Perpustakaan Diraja 79,338 Jilid")
                )
            ),
            Tier(
                20_000_000_000L, listOf(
                    BookEntry(4_500_000_000.0, "《古登堡计划》全库", "《古騰堡計畫》全庫", "Project Gutenberg Archive", "『プロジェクト・グーテンベルク』全書庫", "Project Gutenberg Arşivi", "Kho lưu trữ Project Gutenberg", "프로젝트 구텐베르크 전체 아카이브", "Acervo Project Gutenberg", "архива Project Gutenberg", "Project Gutenberg", "Project Gutenberg", "Project Gutenberg", "Project Gutenberg", "คลังหนังสือ Project Gutenberg", "Project Gutenberg", "archiwum Project Gutenberg", "أرشيف Project Gutenberg", "архіву Project Gutenberg", "ארכיון Project Gutenberg", "Arkib Project Gutenberg", "座", "座", "archive of", "archives of", "個", "arşiv", "kho", "개", "acervo do", "acervos do", "×", "archivo de", "archivos de", "Archiv von", "Archive von", "archive de", "archives de", "arsip", "ชุด", "archivio di", "archivi di", "×", "×", "×", "×", "arkib", "7 万+部人类公版名著全集", "7 萬+部人類公版名著全集", "70,000+ Public-Domain Classics", "7万冊超のパブリックドメイン書庫", "70.000+ Kamu Malı Klasik Eser", "Hơn 70.000 tác phẩm kinh điển công cộng", "7만 권 이상의 퍼블릭 도메인 고전", "Mais de 70 mil clássicos em domínio público", "70 000+ классических книг в свободном доступе", "Más de 70.000 clásicos de dominio público", "70.000+ gemeinfreie Klassiker", "70 000+ classiques du domaine public", "70.000+ buku klasik domain publik", "หนังสือคลาสสิกสาธารณสมบัติ 70,000+ เล่ม", "70.000+ classici di pubblico dominio", "70 000+ klasyków z domeny publicznej", "أكثر من 70,000 عمل كلاسيكي في الملكية العامة", "70 000+ класичних книг у суспільному надбанні", "מעל 70,000 קלאסיקות בנחלת הכלל", "70,000+ Karya Klasik Domain Awam"),
                    BookEntry(7_000_000_000.0, "《英文维基百科》全站", "《英文維基百科》全站", "English Wikipedia", "英語版ウィキペディア", "İngilizce Vikipedi", "Wikipedia tiếng Anh", "영어 위키백과 전체", "Wikipédia em Inglês", "английской Википедии", "Wikipedia en inglés", "englischen Wikipedia", "Wikipédia en anglais", "Wikipedia Bahasa Inggris", "วิกิพีเดียภาษาอังกฤษ", "Wikipedia in inglese", "angielskiej Wikipedii", "ويكيبيديا الإنجليزية", "англійської Вікіпедії", "ויקיפדיה האנגלית", "Wikipedia Bahasa Inggeris", "部", "部", "edition of", "editions of", "版", "baskı", "bộ", "판", "edição da", "edições da", "×", "edición de", "ediciones de", "Ausgabe der", "Ausgaben der", "édition de", "éditions de", "edisi", "ฉบับ", "edizione di", "edizioni di", "×", "×", "×", "×", "edisi", "全球开源百科 · 720 万+条目", "全球開源百科 · 720 萬+條目", "Global Open Encyclopedia · 7.2M+ Articles", "世界最大の百科事典 · 720万記事超", "Küresel Açık Ansiklopedi · 7,2M+ Madde", "Bách khoa mở toàn cầu · 7,2 triệu+ bài", "글로벌 오픈 백과 · 720만+ 문서", "Enciclopédia Aberta Global · 7,2M+ artigos", "Открытая энциклопедия · 7,2M+ статей", "Enciclopedia abierta global · 7,2M+ artículos", "Freie Enzyklopädie · 7,2 Mio.+ Artikel", "Encyclopédie libre · 7,2M+ articles", "Ensiklopedia Terbuka · 7,2 jt+ artikel", "สารานุกรมเสรี · 7.2M+ บทความ", "Enciclopedia aperta · 7,2M+ voci", "Wolna encyklopedia · 7,2 mln+ haseł", "موسوعة عالمية مفتوحة · +7.2M مقالة", "Відкрита енциклопедія · 7,2 млн+ статей", "אנציקלופדיה פתוחה · +7.2M ערכים", "Ensiklopedia Terbuka Global · 7.2J+ Rencana")
                )
            ),
            Tier(
                120_000_000_000L, listOf(
                    BookEntry(24_000_000_000.0, "《全语种维基百科》", "《全語種維基百科》", "All-Language Wikipedia", "全言語版ウィキペディア", "Tüm Dillerde Vikipedi", "Wikipedia mọi ngôn ngữ", "전 언어 위키백과", "Wikipédia em Todos os Idiomas", "всей Википедии", "Wikipedia en todos los idiomas", "gesamten Wikipedia", "Wikipédia multilingue", "Wikipedia Semua Bahasa", "วิกิพีเดียทุกภาษา", "Wikipedia multilingue", "całej Wikipedii", "ويكيبيديا بجميع اللغات", "усієї Вікіпедії", "ויקיפדיה בכל השפות", "Wikipedia Semua Bahasa", "部", "部", "edition of", "editions of", "版", "baskı", "bộ", "판", "edição da", "edições da", "×", "edición de", "ediciones de", "Ausgabe der", "Ausgaben der", "édition de", "éditions de", "edisi", "ฉบับ", "edizione di", "edizioni di", "×", "×", "×", "×", "edisi", "300+ 语言 · 6,600 万+条目知识库", "300+ 語言 · 6,600 萬+條目知識庫", "300+ Languages · 66M+ Articles", "300言語超 · 6,600万記事超の知識庫", "300+ Dil · 66M+ Maddelik Bilgi Tabanı", "300+ ngôn ngữ · 66 triệu+ bài viết", "300개 이상 언어 · 6,600만+ 문서", "300+ idiomas · 66M+ artigos", "300+ языков · 66M+ статей", "300+ idiomas · 66M+ artículos", "300+ Sprachen · 66 Mio.+ Artikel", "300+ langues · 66M+ articles", "300+ bahasa · 66 jt+ artikel", "300+ ภาษา · 66M+ บทความ", "300+ lingue · 66M+ voci", "300+ języków · 66 mln+ haseł", "+300 لغة · +66M مقالة", "300+ мов · 66 млн+ статей", "+300 שפות · +66M ערכים", "300+ Bahasa · 66J+ Rencana"),
                    BookEntry(28_000_000_000.0, "《arXiv 学术论文全库》", "《arXiv 學術論文全庫》", "arXiv Scientific Archive", "arXiv 学術論文全アーカイブ", "arXiv Bilimsel Arşivi", "Kho bài báo khoa học arXiv", "arXiv 과학 논문 전체 아카이브", "Acervo Científico arXiv", "архива arXiv", "arXiv", "arXiv", "arXiv", "arXiv", "คลังงานวิจัย arXiv", "arXiv", "archiwum naukowego arXiv", "أرشيف arXiv العلمي", "наукового архіву arXiv", "ארכיון המחקר arXiv", "Arkib Saintifik arXiv", "座", "座", "archive of", "archives of", "基", "arşiv", "kho", "개", "acervo do", "acervos do", "×", "archivo científico de", "archivos científicos de", "Wissenschaftsarchiv von", "Wissenschaftsarchive von", "archive scientifique d'", "archives scientifiques d'", "arsip ilmiah", "ชุด", "archivio scientifico di", "archivi scientifici di", "×", "×", "×", "×", "arkib", "全球前沿科研预印本全库", "全球前沿科研預印本全庫", "Global Open Scientific Preprint Archive", "世界の最先端科学論文アーカイブ", "Küresel Açık Bilimsel Ön Baskı Arşivi", "Kho bản thảo khoa học mở toàn cầu", "글로벌 오픈 과학 논문 프리프린트 아카이브", "Acervo global aberto de preprints científicos", "Глобальный архив научных препринтов", "Archivo global abierto de preprints científicos", "Globales Archiv wissenschaftlicher Preprints", "Archive ouverte de prépublications scientifiques", "Arsip pracetak ilmiah terbuka global", "คลังงานวิจัยวิทยาศาสตร์แบบเปิดระดับโลก", "Archivio aperto globale di preprint scientifici", "Globalne otwarte archiwum preprintów naukowych", "أرشيف عالمي مفتوح للأبحاث العلمية", "Глобальний відкритий архів наукових препринтів", "ארכיון מדעי פתוח גלובלי למאמרי מחקר", "Arkib Pracetak Saintifik Terbuka Global")
                )
            ),
            Tier(
                Long.MAX_VALUE, listOf(
                    BookEntry(70_000_000_000.0, "《Semantic Scholar 论文库》", "《Semantic Scholar 論文庫》", "Semantic Scholar Corpus", "Semantic Scholar 論文コーパス", "Semantic Scholar Külliyatı", "Kho học thuật Semantic Scholar", "Semantic Scholar 논문 코퍼스", "Corpus Semantic Scholar", "корпуса Semantic Scholar", "Semantic Scholar", "Semantic Scholar", "Semantic Scholar", "Semantic Scholar", "คลังบทความวิจัย Semantic Scholar", "Semantic Scholar", "korpusu Semantic Scholar", "مكتبة Semantic Scholar", "корпусу Semantic Scholar", "מאגר Semantic Scholar", "Korpus Semantic Scholar", "座", "座", "archive of", "archives of", "基", "arşiv", "kho", "개", "acervo do", "acervos do", "×", "corpus de", "corpus de", "Korpus von", "Korpora von", "corpus de", "corpus de", "korpus", "ชุด", "corpus di", "corpus di", "×", "×", "×", "×", "korpus", "3,880 万篇全球科研文献全集", "3,880 萬篇全球科研文獻全集", "38.8M Global Research Papers", "世界3,880万報の研究論文コーパス", "38,8M Küresel Araştırma Makalesi", "38,8 triệu bài nghiên cứu toàn cầu", "전 세계 3,880만 편 연구 논문", "38,8 milhões de artigos científicos globais", "38,8 млн научных публикаций мира", "38,8 millones de artículos científicos", "38,8 Mio. weltweite Forschungsarbeiten", "38,8M d'articles scientifiques mondiaux", "38,8 juta makalah penelitian global", "บทความวิจัยทั่วโลก 38.8 ล้านฉบับ", "38,8M articoli scientifici globali", "38,8 mln publikacji naukowych ze świata", "38.8M ورقة بحثية عالمية", "38,8 млн наукових публікацій світу", "38.8M מאמרי מחקר עולמיים", "38.8J Kertas Penyelidikan Global")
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

            val lang = L10n.currentLang
            val rawCount = tokens.toDouble() / book.tokensPerUnit
            val baseFormattedCount = if (rawCount < 10.0) {
                val rounded = (rawCount * 10.0).roundToInt() / 10.0
                if (abs(rounded - rounded.roundToInt()) < 0.05) {
                    rounded.roundToInt().coerceAtLeast(1).toString()
                } else {
                    String.format(Locale.US, "%.1f", rounded.coerceAtLeast(0.1))
                }
            } else {
                rawCount.roundToInt().toString()
            }
            val formattedCount = if (lang in setOf(L10n.AppLang.PT_BR, L10n.AppLang.RU, L10n.AppLang.ES, L10n.AppLang.DE, L10n.AppLang.FR, L10n.AppLang.ID, L10n.AppLang.IT, L10n.AppLang.PL, L10n.AppLang.UK)) {
                baseFormattedCount.replace('.', ',')
            } else {
                baseFormattedCount
            }

            val isSingle = baseFormattedCount == "1"
            val isFrSingle = baseFormattedCount == "1" || baseFormattedCount.startsWith("0.") || baseFormattedCount.startsWith("1.")
            return when (lang) {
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
                L10n.AppLang.VI -> {
                    val period = if (useLast7d) "7 ngày qua" else "Tổng cộng"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitVi,
                        bookTitle = book.titleVi,
                        authorOrigin = book.originVi,
                        sentence = "Token $period ≈ $formattedCount ${book.unitVi} ${book.titleVi}"
                    )
                }
                L10n.AppLang.KO -> {
                    val period = if (useLast7d) "최근 7일" else "누적"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitKo,
                        bookTitle = book.titleKo,
                        authorOrigin = book.originKo,
                        sentence = "$period 토큰 사용량 ≈ ${book.titleKo} ${formattedCount}${book.unitKo}"
                    )
                }
                L10n.AppLang.PT_BR -> {
                    val period = if (useLast7d) "Últimos 7d" else "Total"
                    val unit = if (isSingle) book.unitPtBRSingular else book.unitPtBRPlural
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titlePtBR,
                        authorOrigin = book.originPtBR,
                        sentence = "Tokens ($period) ≈ $formattedCount $unit ${book.titlePtBR}"
                    )
                }
                L10n.AppLang.RU -> {
                    val period = if (useLast7d) "за 7 дн." else "всего"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitRu,
                        bookTitle = book.titleRu,
                        authorOrigin = book.originRu,
                        sentence = "Токены ($period) ≈ $formattedCount${book.unitRu} ${book.titleRu}"
                    )
                }
                L10n.AppLang.ES -> {
                    val period = if (useLast7d) "Últimos 7d" else "Total"
                    val unit = if (isSingle) book.unitEsSingular else book.unitEsPlural
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titleEs,
                        authorOrigin = book.originEs,
                        sentence = "Tokens ($period) ≈ $formattedCount $unit ${book.titleEs}"
                    )
                }
                L10n.AppLang.DE -> {
                    val period = if (useLast7d) "Letzte 7 T." else "Gesamt"
                    val unit = if (isSingle) book.unitDeSingular else book.unitDePlural
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titleDe,
                        authorOrigin = book.originDe,
                        sentence = "Tokens ($period) ≈ $formattedCount $unit ${book.titleDe}"
                    )
                }
                L10n.AppLang.FR -> {
                    val period = if (useLast7d) "7 derniers j" else "Total"
                    val unit = if (isFrSingle) book.unitFrSingular else book.unitFrPlural
                    val sep = if (unit.endsWith("'")) "" else " "
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titleFr,
                        authorOrigin = book.originFr,
                        sentence = "Tokens ($period) ≈ $formattedCount $unit$sep${book.titleFr}"
                    )
                }
                L10n.AppLang.ID -> {
                    val period = if (useLast7d) "7 hari terakhir" else "Total"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitId,
                        bookTitle = book.titleId,
                        authorOrigin = book.originId,
                        sentence = "Token ($period) ≈ $formattedCount ${book.unitId} ${book.titleId}"
                    )
                }
                L10n.AppLang.TH -> {
                    val period = if (useLast7d) "7 วันล่าสุด" else "ทั้งหมด"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitTh,
                        bookTitle = book.titleTh,
                        authorOrigin = book.originTh,
                        sentence = "โทเค็น ($period) ≈ ${book.titleTh} $formattedCount ${book.unitTh}"
                    )
                }
                L10n.AppLang.IT -> {
                    val period = if (useLast7d) "Ultimi 7g" else "Totale"
                    val unit = if (isSingle) book.unitItSingular else book.unitItPlural
                    val sep = if (unit.endsWith("'")) "" else " "
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = unit,
                        bookTitle = book.titleIt,
                        authorOrigin = book.originIt,
                        sentence = "Token ($period) ≈ $formattedCount $unit$sep${book.titleIt}"
                    )
                }
                L10n.AppLang.PL -> {
                    val period = if (useLast7d) "Ostatnie 7d" else "Łącznie"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitPl,
                        bookTitle = book.titlePl,
                        authorOrigin = book.originPl,
                        sentence = "Tokeny ($period) ≈ $formattedCount${book.unitPl} ${book.titlePl}"
                    )
                }
                L10n.AppLang.AR -> {
                    val period = if (useLast7d) "آخر 7 أيام" else "الإجمالي"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitAr,
                        bookTitle = book.titleAr,
                        authorOrigin = book.originAr,
                        sentence = "استهلاك Token ($period) ≈ $formattedCount${book.unitAr} ${book.titleAr}"
                    )
                }
                L10n.AppLang.UK -> {
                    val period = if (useLast7d) "за 7 дн." else "усього"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitUk,
                        bookTitle = book.titleUk,
                        authorOrigin = book.originUk,
                        sentence = "Токени ($period) ≈ $formattedCount${book.unitUk} ${book.titleUk}"
                    )
                }
                L10n.AppLang.HE -> {
                    val period = if (useLast7d) "7 ימים אחרונים" else "סה\"כ"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitHe,
                        bookTitle = book.titleHe,
                        authorOrigin = book.originHe,
                        sentence = "צריכת טוקנים ($period) ≈ \u2066$formattedCount${book.unitHe}\u2069 ${book.titleHe}"
                    )
                }
                L10n.AppLang.MS -> {
                    val period = if (useLast7d) "7 hari lalu" else "Jumlah"
                    TokenBookEquivalent(
                        periodLabel = period,
                        formattedCount = formattedCount,
                        unit = book.unitMs,
                        bookTitle = book.titleMs,
                        authorOrigin = book.originMs,
                        sentence = "Token ($period) ≈ $formattedCount ${book.unitMs} ${book.titleMs}"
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
