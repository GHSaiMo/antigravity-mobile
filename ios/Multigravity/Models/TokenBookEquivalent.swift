import Foundation
import Combine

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
        let titleTr: String
        let titleVi: String
        let titleKo: String
        let titlePtBR: String
        let titleRu: String
        let titleEs: String
        let titleDe: String
        let titleFr: String
        let titleId: String
        let titleTh: String
        let titleIt: String
        let titlePl: String
        let titleAr: String
        let titleUk: String
        let titleHe: String
        let titleMs: String
        let unitZh: String
        let unitZhHant: String
        let unitEnSingular: String
        let unitEnPlural: String
        let unitJa: String
        let unitTr: String
        let unitVi: String
        let unitKo: String
        let unitPtBRSingular: String
        let unitPtBRPlural: String
        let unitRuSingular: String
        let unitRuPlural: String
        let unitEsSingular: String
        let unitEsPlural: String
        let unitDeSingular: String
        let unitDePlural: String
        let unitFr: String
        let unitId: String
        let unitTh: String
        let unitIt: String
        let unitPl: String
        let unitAr: String
        let unitUk: String
        let unitHe: String
        let unitMs: String
        let originZh: String
        let originZhHant: String
        let originEn: String
        let originJa: String
        let originTr: String
        let originVi: String
        let originKo: String
        let originPtBR: String
        let originRu: String
        let originEs: String
        let originDe: String
        let originFr: String
        let originId: String
        let originTh: String
        let originIt: String
        let originPl: String
        let originAr: String
        let originUk: String
        let originHe: String
        let originMs: String
    }

    // 11 档人类经典名著与知识库阶梯（横跨短篇名著至百亿级全球科研文献，每档倍数收敛在 0.6~20×）
    private static let tiers: [(maxTokens: Int64, books: [BookEntry])] = [
        (200_000, [
            BookEntry(tokensPerUnit: 25_000, titleZh: "《小王子》", titleZhHant: "《小王子》", titleEn: "The Little Prince", titleJa: "『星の王子さま』", titleTr: "Küçük Prens", titleVi: "Hoàng Tử Bé", titleKo: "『어린 왕자』", titlePtBR: "O Pequeno Príncipe", titleRu: "«Маленький принц»", titleEs: "El Principito", titleDe: "Der kleine Prinz", titleFr: "Le Petit Prince", titleId: "Pangeran Cilik", titleTh: "เจ้าชายน้อย", titleIt: "Il Piccolo Principe", titlePl: "Mały Książę", titleAr: "الأمير الصغير", titleUk: "«Маленький принц»", titleHe: "הנסיך הקטן", titleMs: "Putera Kecil", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "法国 · 圣埃克苏佩里", originZhHant: "法國 · 聖修伯里", originEn: "France · Antoine de Saint-Exupéry", originJa: "フランス · サン＝テグジュペリ", originTr: "Fransa · Antoine de Saint-Exupéry", originVi: "Pháp · Antoine de Saint-Exupéry", originKo: "프랑스 · 생텍쥐페리", originPtBR: "França · Antoine de Saint-Exupéry", originRu: "Франция · Антуан де Сент-Экзюпери", originEs: "Francia · Antoine de Saint-Exupéry", originDe: "Frankreich · Antoine de Saint-Exupéry", originFr: "France · Antoine de Saint-Exupéry", originId: "Prancis · Antoine de Saint-Exupéry", originTh: "ฝรั่งเศส · อ็องตวน เดอ แซ็งแตกซูเปรี", originIt: "Francia · Antoine de Saint-Exupéry", originPl: "Francja · Antoine de Saint-Exupéry", originAr: "فرنسا · أنطوان دو سانت إكزوبيري", originUk: "Франція · Антуан де Сент-Екзюпері", originHe: "צרפת · אנטואן דה סנט-אכזופרי", originMs: "Perancis · Antoine de Saint-Exupéry"),
            BookEntry(tokensPerUnit: 30_000, titleZh: "《变形记》", titleZhHant: "《變形記》", titleEn: "The Metamorphosis", titleJa: "『変身』", titleTr: "Dönüşüm", titleVi: "Hóa Thân", titleKo: "『변신』", titlePtBR: "A Metamorfose", titleRu: "«Превращение»", titleEs: "La metamorfosis", titleDe: "Die Verwandlung", titleFr: "La Métamorphose", titleId: "Metamorfosis", titleTh: "กลายร่าง", titleIt: "La metamorfosi", titlePl: "Przemiana", titleAr: "المسخ", titleUk: "«Перевтілення»", titleHe: "הגלגול", titleMs: "Metamorfosis", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "捷克/奥地利 · 卡夫卡", originZhHant: "捷克/奧地利 · 卡夫卡", originEn: "Bohemia · Franz Kafka", originJa: "チェコ · フランツ・カフカ", originTr: "Bohemya · Franz Kafka", originVi: "Bohemia · Franz Kafka", originKo: "보헤미아 · 프란츠 카프카", originPtBR: "Boêmia · Franz Kafka", originRu: "Богемия · Франц Кафка", originEs: "Bohemia · Franz Kafka", originDe: "Böhmen · Franz Kafka", originFr: "Bohême · Franz Kafka", originId: "Bohemia · Franz Kafka", originTh: "โบฮีเมีย · ฟรันทซ์ คัฟคา", originIt: "Boemia · Franz Kafka", originPl: "Czechy · Franz Kafka", originAr: "بوهيميا · فرانتس كافكا", originUk: "Богемія · Франц Кафка", originHe: "בוהמיה · פרנץ קפקא", originMs: "Bohemia · Franz Kafka"),
            BookEntry(tokensPerUnit: 35_000, titleZh: "《老人与海》", titleZhHant: "《老人與海》", titleEn: "The Old Man and the Sea", titleJa: "『老人と海』", titleTr: "Yaşlı Adam ve Deniz", titleVi: "Ông Già và Biển Cả", titleKo: "『노인과 바다』", titlePtBR: "O Velho e o Mar", titleRu: "«Старик и море»", titleEs: "El viejo y el mar", titleDe: "Der alte Mann und das Meer", titleFr: "Le Vieil Homme et la Mer", titleId: "Lelaki Tua dan Laut", titleTh: "เฒ่าผจญทะเล", titleIt: "Il vecchio e il mare", titlePl: "Stary człowiek i morze", titleAr: "الشيخ والبحر", titleUk: "«Старий і море»", titleHe: "הזקן והים", titleMs: "Orang Tua dan Laut", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "美国 · 海明威", originZhHant: "美國 · 海明威", originEn: "USA · Ernest Hemingway", originJa: "アメリカ · ヘミングウェイ", originTr: "ABD · Ernest Hemingway", originVi: "Hoa Kỳ · Ernest Hemingway", originKo: "미국 · 어니스트 헤밍웨이", originPtBR: "EUA · Ernest Hemingway", originRu: "США · Эрнест Хемингуэй", originEs: "EE. UU. · Ernest Hemingway", originDe: "USA · Ernest Hemingway", originFr: "États-Unis · Ernest Hemingway", originId: "AS · Ernest Hemingway", originTh: "สหรัฐอเมริกา · เออร์เนสต์ เฮมิงเวย์", originIt: "USA · Ernest Hemingway", originPl: "USA · Ernest Hemingway", originAr: "الولايات المتحدة · إرنست همنغواي", originUk: "США · Ернест Гемінґвей", originHe: "ארה״ב · ארנסט המינגוויי", originMs: "AS · Ernest Hemingway")
        ]),
        (1_000_000, [
            BookEntry(tokensPerUnit: 40_000, titleZh: "《动物农场》", titleZhHant: "《動物農莊》", titleEn: "Animal Farm", titleJa: "『動物農場』", titleTr: "Hayvan Çiftliği", titleVi: "Trại Súc Vật", titleKo: "『동물농장』", titlePtBR: "A Revolução dos Bichos", titleRu: "«Скотный двор»", titleEs: "Rebelión en la granja", titleDe: "Farm der Tiere", titleFr: "La Ferme des animaux", titleId: "Animal Farm", titleTh: "แอนิมอลฟาร์ม", titleIt: "La fattoria degli animali", titlePl: "Folwark zwierzęcy", titleAr: "مزرعة الحيوان", titleUk: "«Колгосп тварин»", titleHe: "חוות החיות", titleMs: "Ladang Binatang", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "英国 · 乔治·奥威尔", originZhHant: "英國 · 喬治·歐威爾", originEn: "UK · George Orwell", originJa: "イギリス · ジョージ・オーウェル", originTr: "Birleşik Krallık · George Orwell", originVi: "Anh · George Orwell", originKo: "영국 · 조지 오웰", originPtBR: "Reino Unido · George Orwell", originRu: "Великобритания · Джордж Оруэлл", originEs: "Reino Unido · George Orwell", originDe: "Großbritannien · George Orwell", originFr: "Royaume-Uni · George Orwell", originId: "Inggris · George Orwell", originTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", originIt: "Regno Unito · George Orwell", originPl: "Wielka Brytania · George Orwell", originAr: "المملكة المتحدة · جورج أورويل", originUk: "Велика Британія · Джордж Орвелл", originHe: "בריטניה · ג׳ורג׳ אורוול", originMs: "UK · George Orwell"),
            BookEntry(tokensPerUnit: 55_000, titleZh: "《牧羊少年奇幻之旅》", titleZhHant: "《牧羊少年奇幻之旅》", titleEn: "The Alchemist", titleJa: "『アルケミスト』", titleTr: "Simyacı", titleVi: "Nhà Giả Kim", titleKo: "『연금술사』", titlePtBR: "O Alquimista", titleRu: "«Алхимик»", titleEs: "El Alquimista", titleDe: "Der Alchimist", titleFr: "L'Alchimiste", titleId: "Sang Alkemis", titleTh: "ขุมทรัพย์สุดปลายฝัน", titleIt: "L'Alchimista", titlePl: "Alchemik", titleAr: "الخيميائي", titleUk: "«Алхімік»", titleHe: "האלכימאי", titleMs: "Ahli Alkimia", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "巴西 · 保罗·柯艾略", originZhHant: "巴西 · 保羅·科爾賀", originEn: "Brazil · Paulo Coelho", originJa: "ブラジル · パウロ・コエーリョ", originTr: "Brezilya · Paulo Coelho", originVi: "Brazil · Paulo Coelho", originKo: "브라질 · 파울로 코엘료", originPtBR: "Brasil · Paulo Coelho", originRu: "Бразилия · Пауло Коэльо", originEs: "Brasil · Paulo Coelho", originDe: "Brasilien · Paulo Coelho", originFr: "Brésil · Paulo Coelho", originId: "Brasil · Paulo Coelho", originTh: "บราซิล · เปาลู โกเอลยู", originIt: "Brasile · Paulo Coelho", originPl: "Brazylia · Paulo Coelho", originAr: "البرازيل · باولو كويلو", originUk: "Бразилія · Пауло Коельйо", originHe: "ברזיל · פאולו קואלו", originMs: "Brazil · Paulo Coelho"),
            BookEntry(tokensPerUnit: 65_000, titleZh: "《了不起的盖茨比》", titleZhHant: "《大亨小傳》", titleEn: "The Great Gatsby", titleJa: "『グレート・ギャツビー』", titleTr: "Muhteşem Gatsby", titleVi: "Đại Gia Gatsby", titleKo: "『위대한 개츠비』", titlePtBR: "O Grande Gatsby", titleRu: "«Великий Гэтсби»", titleEs: "El gran Gatsby", titleDe: "Der große Gatsby", titleFr: "Gatsby le Magnifique", titleId: "The Great Gatsby", titleTh: "เดอะเกรตแกตส์บี", titleIt: "Il grande Gatsby", titlePl: "Wielki Gatsby", titleAr: "غاتسبي العظيم", titleUk: "«Великий Гетсбі»", titleHe: "גטסבי הגדול", titleMs: "The Great Gatsby", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "美国 · 菲茨杰拉德", originZhHant: "美國 · 費茲傑羅", originEn: "USA · F. Scott Fitzgerald", originJa: "アメリカ · フィッツジェラルド", originTr: "ABD · F. Scott Fitzgerald", originVi: "Hoa Kỳ · F. Scott Fitzgerald", originKo: "미국 · F. 스콧 피츠제럴드", originPtBR: "EUA · F. Scott Fitzgerald", originRu: "США · Ф. Скотт Фицджеральд", originEs: "EE. UU. · F. Scott Fitzgerald", originDe: "USA · F. Scott Fitzgerald", originFr: "États-Unis · F. Scott Fitzgerald", originId: "AS · F. Scott Fitzgerald", originTh: "สหรัฐอเมริกา · เอฟ. สก็อตต์ ฟิตซ์เจอรัลด์", originIt: "USA · F. Scott Fitzgerald", originPl: "USA · F. Scott Fitzgerald", originAr: "الولايات المتحدة · إف. سكوت فيتزجيرالد", originUk: "США · Ф. Скотт Фіцджеральд", originHe: "ארה״ב · פ. סקוט פיצג׳רלד", originMs: "AS · F. Scott Fitzgerald")
        ]),
        (4_000_000, [
            BookEntry(tokensPerUnit: 130_000, titleZh: "《一九八四》", titleZhHant: "《一九八四》", titleEn: "1984", titleJa: "『1984年』", titleTr: "1984", titleVi: "1984", titleKo: "『1984』", titlePtBR: "1984", titleRu: "«1984»", titleEs: "1984", titleDe: "1984", titleFr: "1984", titleId: "1984", titleTh: "1984", titleIt: "1984", titlePl: "Rok 1984", titleAr: "1984", titleUk: "«1984»", titleHe: "1984", titleMs: "1984", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "英国 · 乔治·奥威尔", originZhHant: "英國 · 喬治·歐威爾", originEn: "UK · George Orwell", originJa: "イギリス · ジョージ・オーウェル", originTr: "Birleşik Krallık · George Orwell", originVi: "Anh · George Orwell", originKo: "영국 · 조지 오웰", originPtBR: "Reino Unido · George Orwell", originRu: "Великобритания · Джордж Оруэлл", originEs: "Reino Unido · George Orwell", originDe: "Großbritannien · George Orwell", originFr: "Royaume-Uni · George Orwell", originId: "Inggris · George Orwell", originTh: "สหราชอาณาจักร · จอร์จ ออร์เวลล์", originIt: "Regno Unito · George Orwell", originPl: "Wielka Brytania · George Orwell", originAr: "المملكة المتحدة · جورج أورويل", originUk: "Велика Британія · Джордж Орвелл", originHe: "בריטניה · ג׳ורג׳ אורוול", originMs: "UK · George Orwell"),
            BookEntry(tokensPerUnit: 190_000, titleZh: "《百年孤独》", titleZhHant: "《百年孤寂》", titleEn: "One Hundred Years of Solitude", titleJa: "『百年の孤独』", titleTr: "Yüzyıllık Yalnızlık", titleVi: "Trăm Năm Cô Đơn", titleKo: "『백년 동안의 고독』", titlePtBR: "Cem Anos de Solidão", titleRu: "«Сто лет одиночества»", titleEs: "Cien años de soledad", titleDe: "Hundert Jahre Einsamkeit", titleFr: "Cent ans de solitude", titleId: "Seratus Tahun Kesunyian", titleTh: "หนึ่งร้อยปีแห่งความโดดเดี่ยว", titleIt: "Cent'anni di solitudine", titlePl: "Sto lat samotności", titleAr: "مئة عام من العزلة", titleUk: "«Сто років самотності»", titleHe: "מאה שנים של בדידות", titleMs: "Seratus Tahun Kesepian", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "哥伦比亚 · 加西亚·马尔克斯", originZhHant: "哥倫比亞 · 馬奎斯", originEn: "Colombia · Gabriel García Márquez", originJa: "コロンビア · ガルシア＝マルケス", originTr: "Kolombiya · Gabriel García Márquez", originVi: "Colombia · Gabriel García Márquez", originKo: "콜롬비아 · 가브리엘 가르시아 마르케스", originPtBR: "Colômbia · Gabriel García Márquez", originRu: "Колумбия · Габриэль Гарсиа Маркес", originEs: "Colombia · Gabriel García Márquez", originDe: "Kolumbien · Gabriel García Márquez", originFr: "Colombie · Gabriel García Márquez", originId: "Kolombia · Gabriel García Márquez", originTh: "โคลอมเบีย · กาบริเอล การ์เซีย มาร์เกซ", originIt: "Colombia · Gabriel García Márquez", originPl: "Kolumbia · Gabriel García Márquez", originAr: "كولومبيا · غابرييل غارسيا ماركيز", originUk: "Колумбія · Габріель Гарсія Маркес", originHe: "קולומביה · גבריאל גארסיה מארקס", originMs: "Colombia · Gabriel García Márquez"),
            BookEntry(tokensPerUnit: 250_000, titleZh: "《沙丘》", titleZhHant: "《沙丘》", titleEn: "Dune", titleJa: "『デューン』", titleTr: "Dune", titleVi: "Xứ Cát (Dune)", titleKo: "『듄』", titlePtBR: "Duna", titleRu: "«Дюна»", titleEs: "Dune", titleDe: "Dune", titleFr: "Dune", titleId: "Dune", titleTh: "ดูน", titleIt: "Dune", titlePl: "Diuna", titleAr: "كثيب (Dune)", titleUk: "«Дюна»", titleHe: "חולית", titleMs: "Dune", unitZh: "本", unitZhHant: "本", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "冊", unitTr: "adet", unitVi: "cuốn", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "美国 · 弗兰克·赫伯特", originZhHant: "美國 · 法蘭克·赫伯特", originEn: "USA · Frank Herbert", originJa: "アメリカ · フランク・ハーバート", originTr: "ABD · Frank Herbert", originVi: "Hoa Kỳ · Frank Herbert", originKo: "미국 · 프랭크 허버트", originPtBR: "EUA · Frank Herbert", originRu: "США · Фрэнк Герберт", originEs: "EE. UU. · Frank Herbert", originDe: "USA · Frank Herbert", originFr: "États-Unis · Frank Herbert", originId: "AS · Frank Herbert", originTh: "สหรัฐอเมริกา · แฟรงก์ เฮอร์เบิร์ต", originIt: "USA · Frank Herbert", originPl: "USA · Frank Herbert", originAr: "الولايات المتحدة · فرانك هربرت", originUk: "США · Френк Герберт", originHe: "ארה״ב · פרנק הרברט", originMs: "AS · Frank Herbert")
        ]),
        (15_000_000, [
            BookEntry(tokensPerUnit: 520_000, titleZh: "《堂吉诃德》", titleZhHant: "《唐吉訶德》", titleEn: "Don Quixote", titleJa: "『ドン・キホーテ』", titleTr: "Don Kişot", titleVi: "Don Quixote", titleKo: "『돈키호테』", titlePtBR: "Dom Quixote", titleRu: "«Дон Кихот»", titleEs: "Don Quijote", titleDe: "Don Quijote", titleFr: "Don Quichotte", titleId: "Don Quixote", titleTh: "ดอนกิโฆเต้", titleIt: "Don Chisciotte", titlePl: "Don Kichot", titleAr: "دون كيخوتي", titleUk: "«Дон Кіхот»", titleHe: "דון קישוט", titleMs: "Don Quixote", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", unitTr: "adet", unitVi: "bộ", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "西班牙 · 塞万提斯", originZhHant: "西班牙 · 塞萬提斯", originEn: "Spain · Miguel de Cervantes", originJa: "スペイン · セルバンテス", originTr: "İspanya · Miguel de Cervantes", originVi: "Tây Ban Nha · Miguel de Cervantes", originKo: "스페인 · 미겔 데 세르반테스", originPtBR: "Espanha · Miguel de Cervantes", originRu: "Испания · Мигель де Сервантес", originEs: "España · Miguel de Cervantes", originDe: "Spanien · Miguel de Cervantes", originFr: "Espagne · Miguel de Cervantes", originId: "Spanyol · Miguel de Cervantes", originTh: "สเปน · มิเกล เด เซร์บันเตส", originIt: "Spagna · Miguel de Cervantes", originPl: "Hiszpania · Miguel de Cervantes", originAr: "إسبانيا · ميغيل دي ثيربانتس", originUk: "Іспанія · Мігель де Сервантес", originHe: "ספרד · מיגל דה סרוונטס", originMs: "Sepanyol · Miguel de Cervantes"),
            BookEntry(tokensPerUnit: 620_000, titleZh: "《指环王》全套", titleZhHant: "《魔戒》全套", titleEn: "The Lord of the Rings", titleJa: "『指輪物語』全巻", titleTr: "Yüzüklerin Efendisi", titleVi: "Chúa Tể Những Chiếc Nhẫn", titleKo: "『반지의 제왕』 전집", titlePtBR: "O Senhor dos Anéis", titleRu: "«Властелин колец»", titleEs: "El Señor de los Anillos", titleDe: "Der Herr der Ringe", titleFr: "Le Seigneur des anneaux", titleId: "The Lord of the Rings", titleTh: "เดอะลอร์ดออฟเดอะริงส์", titleIt: "Il Signore degli Anelli", titlePl: "Władca Pierścieni", titleAr: "سيد الخواتم", titleUk: "«Володар перснів»", titleHe: "שר הטבעות", titleMs: "The Lord of the Rings", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção de", unitPtBRPlural: "coleções de", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "英国 · 托尔金", originZhHant: "英國 · 托爾金", originEn: "UK · J.R.R. Tolkien", originJa: "イギリス · トールキン", originTr: "Birleşik Krallık · J.R.R. Tolkien", originVi: "Anh · J.R.R. Tolkien", originKo: "영국 · J.R.R. 톨킨", originPtBR: "Reino Unido · J.R.R. Tolkien", originRu: "Великобритания · Дж. Р. Р. Толкин", originEs: "Reino Unido · J.R.R. Tolkien", originDe: "Großbritannien · J.R.R. Tolkien", originFr: "Royaume-Uni · J.R.R. Tolkien", originId: "Inggris · J.R.R. Tolkien", originTh: "สหราชอาณาจักร · เจ.อาร์.อาร์. โทลคีน", originIt: "Regno Unito · J.R.R. Tolkien", originPl: "Wielka Brytania · J.R.R. Tolkien", originAr: "المملكة المتحدة · ج. ر. ر. تولكين", originUk: "Велика Британія · Дж. Р. Р. Толкін", originHe: "בריטניה · ג׳. ר. ר. טולקין", originMs: "UK · J.R.R. Tolkien"),
            BookEntry(tokensPerUnit: 730_000, titleZh: "《悲惨世界》", titleZhHant: "《悲慘世界》", titleEn: "Les Misérables", titleJa: "『レ・ミゼラブル』", titleTr: "Sefiller", titleVi: "Những Người Khốn Khổ", titleKo: "『레 미제라블』", titlePtBR: "Os Miseráveis", titleRu: "«Отверженные»", titleEs: "Los miserables", titleDe: "Die Elenden", titleFr: "Les Misérables", titleId: "Les Misérables", titleTh: "เหยื่ออธรรม", titleIt: "I miserabili", titlePl: "Nędznicy", titleAr: "البؤساء", titleUk: "«Знедолені»", titleHe: "עלובי החיים", titleMs: "Les Misérables", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", unitTr: "adet", unitVi: "bộ", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "法国 · 维克多·雨果", originZhHant: "法國 · 維克多·雨果", originEn: "France · Victor Hugo", originJa: "フランス · ヴィクトル・ユーゴー", originTr: "Fransa · Victor Hugo", originVi: "Pháp · Victor Hugo", originKo: "프랑스 · 빅토르 위고", originPtBR: "França · Victor Hugo", originRu: "Франция · Виктор Гюго", originEs: "Francia · Victor Hugo", originDe: "Frankreich · Victor Hugo", originFr: "France · Victor Hugo", originId: "Prancis · Victor Hugo", originTh: "ฝรั่งเศส · วิกตอร์ อูว์โก", originIt: "Francia · Victor Hugo", originPl: "Francja · Victor Hugo", originAr: "فرنسا · فيكتور هوغو", originUk: "Франція · Віктор Гюго", originHe: "צרפת · ויקטור הוגו", originMs: "Perancis · Victor Hugo"),
            BookEntry(tokensPerUnit: 780_000, titleZh: "《战争与和平》", titleZhHant: "《戰爭與和平》", titleEn: "War and Peace", titleJa: "『戦争と平和』", titleTr: "Savaş ve Barış", titleVi: "Chiến Tranh và Hòa Bình", titleKo: "『전쟁과 평화』", titlePtBR: "Guerra e Paz", titleRu: "«Война и мир»", titleEs: "Guerra y paz", titleDe: "Krieg und Frieden", titleFr: "Guerre et Paix", titleId: "Perang dan Damai", titleTh: "สงครามและสันติภาพ", titleIt: "Guerra e pace", titlePl: "Wojna i pokój", titleAr: "الحرب والسلام", titleUk: "«Війна і мир»", titleHe: "מלחמה ושלום", titleMs: "Perang dan Damai", unitZh: "部", unitZhHant: "部", unitEnSingular: "copy of", unitEnPlural: "copies of", unitJa: "部", unitTr: "adet", unitVi: "bộ", unitKo: "권", unitPtBRSingular: "exemplar de", unitPtBRPlural: "exemplares de", unitRuSingular: "экз.", unitRuPlural: "экз.", unitEsSingular: "ejemplar de", unitEsPlural: "ejemplares de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "buku", unitTh: "เล่ม", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "buah", originZh: "俄国 · 列夫·托尔斯泰", originZhHant: "俄國 · 列夫·托爾斯泰", originEn: "Russia · Leo Tolstoy", originJa: "ロシア · レフ・トルストイ", originTr: "Rusya · Lev Tolstoy", originVi: "Nga · Lev Tolstoy", originKo: "러시아 · 레프 톨스토이", originPtBR: "Rússia · Liev Tolstói", originRu: "Россия · Лев Толстой", originEs: "Rusia · León Tolstói", originDe: "Russland · Leo Tolstoi", originFr: "Russie · Léon Tolstoï", originId: "Rusia · Leo Tolstoy", originTh: "รัสเซีย · เลโอ ตอลสตอย", originIt: "Russia · Lev Tolstoj", originPl: "Rosja · Lew Tołstoj", originAr: "روسيا · ليو تولستوي", originUk: "Лев Толстой", originHe: "רוסיה · לב טולסטוי", originMs: "Rusia · Leo Tolstoy"),
            BookEntry(tokensPerUnit: 850_000, titleZh: "《三体》全套", titleZhHant: "《三體》全套", titleEn: "The Three-Body Trilogy", titleJa: "『三体』三部作", titleTr: "Üç Cisim Problemi Üçlemesi", titleVi: "Bộ Tam Thể", titleKo: "『삼체』 3부작", titlePtBR: "Trilogia O Problema dos Três Corpos", titleRu: "трилогия «Задача трёх тел»", titleEs: "Trilogía de los Tres Cuerpos", titleDe: "Trisolaris-Trilogie", titleFr: "Trilogie du Problème à trois corps", titleId: "Trilogi The Three-Body Problem", titleTh: "ไตรภาคดาวซานถี่", titleIt: "Trilogia del Problema dei tre corpi", titlePl: "Trylogia Wspomnienie o przeszłości Ziemi", titleAr: "ثلاثية معضلة الأجسام الثلاثة", titleUk: "трилогія «Проблема трьох тіл»", titleHe: "טרילוגיית בעיית שלושת הגופים", titleMs: "Trilogi The Three-Body Problem", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção de", unitPtBRPlural: "coleções de", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "中国 · 刘慈欣", originZhHant: "中國 · 劉慈欣", originEn: "China · Liu Cixin", originJa: "中国 · 劉慈欣", originTr: "Çin · Liu Cixin", originVi: "Trung Quốc · Lưu Từ Hân", originKo: "중국 · 류츠신", originPtBR: "China · Liu Cixin", originRu: "Китай · Лю Цысинь", originEs: "China · Liu Cixin", originDe: "China · Cixin Liu", originFr: "Chine · Liu Cixin", originId: "Tiongkok · Liu Cixin", originTh: "จีน · หลิว ฉือซิน", originIt: "Cina · Liu Cixin", originPl: "Chiny · Liu Cixin", originAr: "الصين · ليو تسيشين", originUk: "Китай · Лю Цисінь", originHe: "סין · ליו צישין", originMs: "China · Liu Cixin")
        ]),
        (45_000_000, [
            BookEntry(tokensPerUnit: 1_700_000, titleZh: "《追忆似水年华》全套", titleZhHant: "《追憶似水年華》全套", titleEn: "In Search of Lost Time", titleJa: "『失われた時を求めて』全巻", titleTr: "Kayıp Zamanın İzinde", titleVi: "Đi Tìm Thời Gian Đã Mất", titleKo: "『잃어버린 시간을 찾아서』 전집", titlePtBR: "Em Busca do Tempo Perdido", titleRu: "«В поисках утраченного времени»", titleEs: "En busca del tiempo perdido", titleDe: "Auf der Suche nach der verlorenen Zeit", titleFr: "À la recherche du temps perdu", titleId: "In Search of Lost Time", titleTh: "การตามหาเวลาที่สูญหาย", titleIt: "Alla ricerca del tempo perduto", titlePl: "W poszukiwaniu straconego czasu", titleAr: "البحث عن الزمن المفقود", titleUk: "«У пошуках утраченого часу»", titleHe: "בעקבות הזמן האבוד", titleMs: "In Search of Lost Time", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção de", unitPtBRPlural: "coleções de", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "法国 · 马塞尔·普鲁斯特", originZhHant: "法國 · 馬塞爾·普魯斯特", originEn: "France · Marcel Proust", originJa: "フランス · マルセル・プルースト", originTr: "Fransa · Marcel Proust", originVi: "Pháp · Marcel Proust", originKo: "프랑스 · 마르셀 프루스트", originPtBR: "França · Marcel Proust", originRu: "Франция · Марсель Пруст", originEs: "Francia · Marcel Proust", originDe: "Frankreich · Marcel Proust", originFr: "France · Marcel Proust", originId: "Prancis · Marcel Proust", originTh: "ฝรั่งเศส · มาร์แซล พรุสต์", originIt: "Francia · Marcel Proust", originPl: "Francja · Marcel Proust", originAr: "فرنسا · مارسيل بروست", originUk: "Франція · Марсель Пруст", originHe: "צרפת · מרסל פרוסט", originMs: "Perancis · Marcel Proust"),
            BookEntry(tokensPerUnit: 2_300_000, titleZh: "《冰与火之歌》全套", titleZhHant: "《冰與火之歌》全套", titleEn: "A Song of Ice and Fire", titleJa: "『氷と炎の歌』全巻", titleTr: "Buz ve Ateşin Şarkısı", titleVi: "Trường Ca Băng và Lửa", titleKo: "『얼음과 불의 노래』 전집", titlePtBR: "As Crônicas de Gelo e Fogo", titleRu: "«Песнь льда и пламени»", titleEs: "Canción de hielo y fuego", titleDe: "Das Lied von Eis und Feuer", titleFr: "Le Trône de fer", titleId: "A Song of Ice and Fire", titleTh: "มหาศึกชิงบัลลังก์", titleIt: "Cronache del ghiaccio e del fuoco", titlePl: "Pieśń lodu i ognia", titleAr: "أغنية الجليد والنار", titleUk: "«Пісня льоду й полум’я»", titleHe: "שיר של אש ושל קרח", titleMs: "A Song of Ice and Fire", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção de", unitPtBRPlural: "coleções de", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "美国 · 乔治·R·R·马丁", originZhHant: "美國 · 喬治·R·R·馬丁", originEn: "USA · George R.R. Martin", originJa: "アメリカ · ジョージ・R・R・マーティン", originTr: "ABD · George R.R. Martin", originVi: "Hoa Kỳ · George R.R. Martin", originKo: "미국 · 조지 R.R. 마틴", originPtBR: "EUA · George R.R. Martin", originRu: "США · Джордж Р. Р. Мартин", originEs: "EE. UU. · George R.R. Martin", originDe: "USA · George R.R. Martin", originFr: "États-Unis · George R.R. Martin", originId: "AS · George R.R. Martin", originTh: "สหรัฐอเมริกา · จอร์จ อาร์.อาร์. มาร์ติน", originIt: "USA · George R.R. Martin", originPl: "USA · George R.R. Martin", originAr: "الولايات المتحدة · جورج ر. ر. مارتن", originUk: "США · Джордж Р. Р. Мартін", originHe: "ארה״ב · ג׳ורג׳ ר. ר. מרטין", originMs: "AS · George R.R. Martin")
        ]),
        (350_000_000, [
            BookEntry(tokensPerUnit: 55_000_000, titleZh: "《大英百科全书》", titleZhHant: "《大英百科全書》", titleEn: "Encyclopædia Britannica", titleJa: "『ブリタニカ百科事典』", titleTr: "Encyclopædia Britannica", titleVi: "Bách khoa toàn thư Britannica", titleKo: "『브리태니커 백과사전』", titlePtBR: "Encyclopædia Britannica", titleRu: "«Британская энциклопедия»", titleEs: "Encyclopædia Britannica", titleDe: "Encyclopædia Britannica", titleFr: "Encyclopædia Britannica", titleId: "Encyclopædia Britannica", titleTh: "สารานุกรมบริแทนนิกา", titleIt: "Encyclopædia Britannica", titlePl: "Encyclopædia Britannica", titleAr: "الموسوعة البريطانية", titleUk: "«Британська енциклопедія»", titleHe: "אנציקלופדיה בריטניקה", titleMs: "Encyclopædia Britannica", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção da", unitPtBRPlural: "coleções da", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "全球经典参考全书 · 32 卷", originZhHant: "全球經典參考全書 · 32 卷", originEn: "Global Reference Classic · 32 Vols", originJa: "世界定番の百科事典 · 全32巻", originTr: "Küresel Başvuru Klasiği · 32 Cilt", originVi: "Bộ bách khoa kinh điển · 32 tập", originKo: "세계 대표 백과사전 · 전 32권", originPtBR: "Clássico de Referência Global · 32 Vols", originRu: "Классическая энциклопедия · 32 тома", originEs: "Clásico de referencia global · 32 vols.", originDe: "Weltberühmte Enzyklopädie · 32 Bände", originFr: "Encyclopédie de référence · 32 vol.", originId: "Ensiklopedia Referensi · 32 Jilid", originTh: "สารานุกรมอ้างอิงระดับโลก · 32 เล่ม", originIt: "Enciclopedia di riferimento · 32 vol.", originPl: "Klasyczna encyklopedia · 32 tomy", originAr: "موسوعة مرجعية عالمية · 32 مجلدًا", originUk: "Класична енциклопедія · 32 томи", originHe: "אנציקלופדיית עיון קלאסית · 32 כרכים", originMs: "Ensiklopedia Rujukan Klasik · 32 Jilid")
        ]),
        (1_200_000_000, [
            BookEntry(tokensPerUnit: 400_000_000, titleZh: "《永乐大典》", titleZhHant: "《永樂大典》", titleEn: "Yongle Encyclopedia", titleJa: "『永楽大典』", titleTr: "Yongle Ansiklopedisi", titleVi: "Vĩnh Lạc Đại Điển", titleKo: "『영락대전』", titlePtBR: "Enciclopédia Yongle", titleRu: "«Энциклопедия Юнлэ»", titleEs: "Enciclopedia Yongle", titleDe: "Yongle Dadian", titleFr: "Encyclopédie de Yongle", titleId: "Ensiklopedia Yongle", titleTh: "สารานุกรมหย่งเล่อ", titleIt: "Enciclopedia Yongle", titlePl: "Encyklopedia Yongle", titleAr: "موسوعة يونغلي", titleUk: "«Енциклопедія Юнле»", titleHe: "אנציקלופדיית יונגלה", titleMs: "Ensiklopedia Yongle", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "部", unitTr: "baskı", unitVi: "bộ", unitKo: "부", unitPtBRSingular: "edição da", unitPtBRPlural: "edições da", unitRuSingular: "изд.", unitRuPlural: "изд.", unitEsSingular: "edición de", unitEsPlural: "ediciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "edisi", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "edisi", originZh: "中国明代 · 22,877 卷巨型类书", originZhHant: "中國明代 · 22,877 卷巨型類書", originEn: "Ming Dynasty · 22,877-Volume Encyclopedia", originJa: "明代中国 · 全22,877巻の類書", originTr: "Ming Hanedanı · 22.877 Ciltlik Ansiklopedi", originVi: "Triều Minh · Bộ bách khoa 22.877 quyển", originKo: "명나라 · 총 22,877권 대백과사전", originPtBR: "Dinastia Ming · Enciclopédia de 22.877 volumes", originRu: "Династия Мин · 22 877 свитков", originEs: "Dinastía Ming · 22 877 volúmenes", originDe: "Ming-Dynastie · 22.877 Bände", originFr: "Dynastie Ming · 22 877 volumes", originId: "Dinasti Ming · 22.877 Jilid", originTh: "ราชวงศ์หมิง · 22,877 เล่ม", originIt: "Dinastia Ming · 22.877 volumi", originPl: "Dynastia Ming · 22 877 tomów", originAr: "أسرة مينغ · موسوعة من 22,877 مجلدًا", originUk: "Династія Мін · 22 877 сувоїв", originHe: "שושלת מינג · אנציקלופדיה בת 22,877 כרכים", originMs: "Dinasti Ming · 22,877 Jilid")
        ]),
        (4_000_000_000, [
            BookEntry(tokensPerUnit: 1_000_000_000, titleZh: "《四库全书》", titleZhHant: "《四庫全書》", titleEn: "Siku Quanshu", titleJa: "『四庫全書』", titleTr: "Siku Quanshu", titleVi: "Tứ Khố Toàn Thư", titleKo: "『사고전서』", titlePtBR: "Siku Quanshu", titleRu: "«Сыку цюаньшу»", titleEs: "Siku Quanshu", titleDe: "Siku Quanshu", titleFr: "Siku Quanshu", titleId: "Siku Quanshu", titleTh: "ซื่อคู่เฉวียนซู", titleIt: "Siku Quanshu", titlePl: "Siku Quanshu", titleAr: "سيكو تشوانشو", titleUk: "«Сику цюаньшу»", titleHe: "סיקו צ׳ואנשו", titleMs: "Siku Quanshu", unitZh: "套", unitZhHant: "套", unitEnSingular: "set of", unitEnPlural: "sets of", unitJa: "セット", unitTr: "set", unitVi: "bộ", unitKo: "세트", unitPtBRSingular: "coleção de", unitPtBRPlural: "coleções de", unitRuSingular: "компл.", unitRuPlural: "компл.", unitEsSingular: "colección de", unitEsPlural: "colecciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "set", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "set", originZh: "中国清代 · 79,338 卷官修丛书", originZhHant: "中國清代 · 79,338 卷官修叢書", originEn: "Qing Dynasty · 79,338-Volume Imperial Library", originJa: "清代中国 · 全79,338巻の叢書", originTr: "Qing Hanedanı · 79.338 Ciltlik İmparatorluk Külliyatı", originVi: "Triều Thanh · Tàng thư 79.338 quyển", originKo: "청나라 · 총 79,338권 칙찬 총서", originPtBR: "Dinastia Qing · Biblioteca Imperial de 79.338 volumes", originRu: "Династия Цин · 79 338 свитков", originEs: "Dinastía Qing · 79 338 volúmenes", originDe: "Qing-Dynastie · 79.338 Bände", originFr: "Dynastie Qing · 79 338 volumes", originId: "Dinasti Qing · 79.338 Jilid", originTh: "ราชวงศ์ชิง · 79,338 เล่ม", originIt: "Dinastia Qing · 79.338 volumi", originPl: "Dynastia Qing · 79 338 tomów", originAr: "أسرة تشينغ · المكتبة الإمبراطورية من 79,338 مجلدًا", originUk: "Династія Цін · 79 338 сувоїв", originHe: "שושלת צ׳ינג · הספרייה הקיסרית בת 79,338 כרכים", originMs: "Dinasti Qing · 79,338 Jilid")
        ]),
        (20_000_000_000, [
            BookEntry(tokensPerUnit: 4_500_000_000, titleZh: "《古登堡计划》全库", titleZhHant: "《古騰堡計畫》全庫", titleEn: "Project Gutenberg Archive", titleJa: "『プロジェクト・グーテンベルク』全書庫", titleTr: "Project Gutenberg Arşivi", titleVi: "Kho lưu trữ Project Gutenberg", titleKo: "프로젝트 구텐베르크 전체 아카이브", titlePtBR: "Acervo Project Gutenberg", titleRu: "архив Project Gutenberg", titleEs: "Project Gutenberg", titleDe: "Project-Gutenberg-Archiv", titleFr: "Archives Project Gutenberg", titleId: "Project Gutenberg", titleTh: "Project Gutenberg", titleIt: "Archivio Project Gutenberg", titlePl: "Archiwum Project Gutenberg", titleAr: "أرشيف Project Gutenberg", titleUk: "архів Project Gutenberg", titleHe: "ארכיון Project Gutenberg", titleMs: "Arkib Project Gutenberg", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "個", unitTr: "arşiv", unitVi: "kho", unitKo: "개", unitPtBRSingular: "acervo do", unitPtBRPlural: "acervos do", unitRuSingular: "×", unitRuPlural: "×", unitEsSingular: "archivo de", unitEsPlural: "archivos de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "arsip", unitTh: "คลัง", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "arkib", originZh: "7 万+部人类公版名著全集", originZhHant: "7 萬+部人類公版名著全集", originEn: "70,000+ Public-Domain Classics", originJa: "7万冊超のパブリックドメイン書庫", originTr: "70.000+ Kamu Malı Klasik Eser", originVi: "Hơn 70.000 tác phẩm kinh điển miễn bản quyền", originKo: "7만 권 이상의 퍼블릭 도메인 고전", originPtBR: "Mais de 70.000 clássicos em domínio público", originRu: "70 000+ классических книг в общественном достоянии", originEs: "Más de 70 000 clásicos de dominio público", originDe: "70.000+ gemeinfreie Klassiker", originFr: "70 000+ classiques du domaine public", originId: "70.000+ klasik domain publik", originTh: "วรรณกรรมสาธารณสมบัติกว่า 70,000 เรื่อง", originIt: "70.000+ classici di pubblico dominio", originPl: "Ponad 70 000 klasyków w domenie publicznej", originAr: "أكثر من 70,000 عمل كلاسيكي في الملكية العامة", originUk: "70 000+ класичних творів у суспільному надбанні", originHe: "מעל 70,000 קלאסיקות בנחלת הכלל", originMs: "70,000+ karya klasik domain awam"),
            BookEntry(tokensPerUnit: 7_000_000_000, titleZh: "《英文维基百科》全站", titleZhHant: "《英文維基百科》全站", titleEn: "English Wikipedia", titleJa: "英語版ウィキペディア", titleTr: "İngilizce Vikipedi", titleVi: "Wikipedia tiếng Anh", titleKo: "영어 위키백과 전체", titlePtBR: "Wikipédia em Inglês", titleRu: "английская Википедия", titleEs: "Wikipedia en inglés", titleDe: "Englische Wikipedia", titleFr: "Wikipédia en anglais", titleId: "Wikipedia Bahasa Inggris", titleTh: "วิกิพีเดียภาษาอังกฤษ", titleIt: "Wikipedia in inglese", titlePl: "Anglojęzyczna Wikipedia", titleAr: "ويكيبيديا الإنجليزية", titleUk: "Англійська Вікіпедія", titleHe: "ויקיפדיה באנגלית", titleMs: "Wikipedia Bahasa Inggeris", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "版", unitTr: "baskı", unitVi: "bản", unitKo: "판", unitPtBRSingular: "edição da", unitPtBRPlural: "edições da", unitRuSingular: "×", unitRuPlural: "×", unitEsSingular: "edición de", unitEsPlural: "ediciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "edisi", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "edisi", originZh: "全球开源百科 · 720 万+条目", originZhHant: "全球開源百科 · 720 萬+條目", originEn: "Global Open Encyclopedia · 7.2M+ Articles", originJa: "世界最大の百科事典 · 720万記事超", originTr: "Küresel Açık Ansiklopedi · 7,2M+ Madde", originVi: "Bách khoa mở toàn cầu · 7,2 triệu+ bài viết", originKo: "글로벌 오픈 백과사전 · 720만+ 문서", originPtBR: "Enciclopédia Aberta Global · 7,2M+ artigos", originRu: "Открытая энциклопедия · 7,2 млн+ статей", originEs: "Enciclopedia abierta · 7,2M+ artículos", originDe: "Freie Enzyklopädie · 7,2 Mio.+ Artikel", originFr: "Encyclopédie libre · 7,2 M+ articles", originId: "Ensiklopedia terbuka · 7,2 jt+ artikel", originTh: "สารานุกรมเสรี · 7.2 ล้าน+ บทความ", originIt: "Enciclopedia libera · 7,2M+ voci", originPl: "Otwarta encyklopedia · 7,2 mln+ haseł", originAr: "موسوعة عالمية مفتوحة · أكثر من 7.2 مليون مقال", originUk: "Відкрита енциклопедія · 7,2 млн+ статей", originHe: "אנציקלופדיה חופשית · מעל 7.2M ערכים", originMs: "Ensiklopedia terbuka · 7.2J+ rencana")
        ]),
        (120_000_000_000, [
            BookEntry(tokensPerUnit: 24_000_000_000, titleZh: "《全语种维基百科》", titleZhHant: "《全語種維基百科》", titleEn: "All-Language Wikipedia", titleJa: "全言語版ウィキペディア", titleTr: "Tüm Dillerde Vikipedi", titleVi: "Wikipedia mọi ngôn ngữ", titleKo: "전체 언어 위키백과", titlePtBR: "Wikipédia em Todos os Idiomas", titleRu: "Википедия на всех языках", titleEs: "Wikipedia en todos los idiomas", titleDe: "Wikipedia in allen Sprachen", titleFr: "Wikipédia toutes langues", titleId: "Wikipedia Semua Bahasa", titleTh: "วิกิพีเดียทุกภาษา", titleIt: "Wikipedia in tutte le lingue", titlePl: "Wikipedia we wszystkich językach", titleAr: "ويكيبيديا بجميع اللغات", titleUk: "Вікіпедія всіма мовами", titleHe: "ויקיפדיה בכל השפות", titleMs: "Wikipedia Semua Bahasa", unitZh: "部", unitZhHant: "部", unitEnSingular: "edition of", unitEnPlural: "editions of", unitJa: "版", unitTr: "baskı", unitVi: "bản", unitKo: "판", unitPtBRSingular: "edição da", unitPtBRPlural: "edições da", unitRuSingular: "×", unitRuPlural: "×", unitEsSingular: "edición de", unitEsPlural: "ediciones de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "edisi", unitTh: "ชุด", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "edisi", originZh: "300+ 语言 · 6,600 万+条目知识库", originZhHant: "300+ 語言 · 6,600 萬+條目知識庫", originEn: "300+ Languages · 66M+ Articles", originJa: "300言語超 · 6,600万記事超の知識庫", originTr: "300+ Dil · 66M+ Madde Bilgi Tabanı", originVi: "300+ ngôn ngữ · 66 triệu+ bài viết", originKo: "300+ 언어 · 6,600만+ 문서 지식 베이스", originPtBR: "300+ idiomas · 66M+ artigos", originRu: "300+ языков · 66 млн+ статей", originEs: "300+ idiomas · 66M+ artículos", originDe: "300+ Sprachen · 66 Mio.+ Artikel", originFr: "300+ langues · 66 M+ articles", originId: "300+ bahasa · 66 jt+ artikel", originTh: "300+ ภาษา · 66 ล้าน+ บทความ", originIt: "300+ lingue · 66M+ voci", originPl: "300+ języków · 66 mln+ haseł", originAr: "أكثر من 300 لغة · أكثر من 66 مليون مقال", originUk: "300+ мов · 66 млн+ статей", originHe: "מעל 300 שפות · מעל 66M ערכים", originMs: "300+ bahasa · 66J+ rencana"),
            BookEntry(tokensPerUnit: 28_000_000_000, titleZh: "《arXiv 学术论文全库》", titleZhHant: "《arXiv 學術論文全庫》", titleEn: "arXiv Scientific Archive", titleJa: "arXiv 学術論文全アーカイブ", titleTr: "arXiv Bilimsel Arşivi", titleVi: "Kho bài báo khoa học arXiv", titleKo: "arXiv 과학 논문 전체 아카이브", titlePtBR: "Acervo Científico arXiv", titleRu: "научный архив arXiv", titleEs: "arXiv", titleDe: "arXiv-Wissenschaftsarchiv", titleFr: "Archives scientifiques arXiv", titleId: "arXiv", titleTh: "arXiv", titleIt: "Archivio scientifico arXiv", titlePl: "Archiwum naukowe arXiv", titleAr: "أرشيف arXiv العلمي", titleUk: "науковий архів arXiv", titleHe: "ארכיון המחקר arXiv", titleMs: "Arkib Saintifik arXiv", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "基", unitTr: "arşiv", unitVi: "kho", unitKo: "개", unitPtBRSingular: "acervo do", unitPtBRPlural: "acervos do", unitRuSingular: "×", unitRuPlural: "×", unitEsSingular: "archivo de", unitEsPlural: "archivos de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "arsip", unitTh: "คลัง", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "arkib", originZh: "全球前沿科研预印本全库", originZhHant: "全球前沿科研預印本全庫", originEn: "Global Open Scientific Preprint Archive", originJa: "世界の最先端科学論文アーカイブ", originTr: "Küresel Açık Bilimsel Makale Arşivi", originVi: "Kho bản thảo nghiên cứu khoa học mở toàn cầu", originKo: "글로벌 오픈 과학 프리프린트 아카이브", originPtBR: "Acervo Global de Preprints Científicos", originRu: "Открытый архив научных препринтов", originEs: "Archivo abierto de preprints científicos", originDe: "Offenes Preprint-Archiv der Wissenschaft", originFr: "Archive ouverte de prépublications scientifiques", originId: "Arsip pracetak ilmiah terbuka global", originTh: "คลังบทความวิจัยวิทยาศาสตร์เปิดระดับโลก", originIt: "Archivio aperto di preprint scientifici", originPl: "Otwarte archiwum preprintów naukowych", originAr: "الأرشيف العالمي المفتوح للأبحاث العلمية", originUk: "Відкритий архів наукових препринтів", originHe: "ארכיון מחקרים ומאמרים מדעיים פתוח", originMs: "Arkib pracetak saintifik terbuka global")
        ]),
        (Int64.max, [
            BookEntry(tokensPerUnit: 70_000_000_000, titleZh: "《Semantic Scholar 论文库》", titleZhHant: "《Semantic Scholar 論文庫》", titleEn: "Semantic Scholar Corpus", titleJa: "Semantic Scholar 論文コーパス", titleTr: "Semantic Scholar Külliyatı", titleVi: "Kho ngữ liệu Semantic Scholar", titleKo: "Semantic Scholar 논문 코퍼스", titlePtBR: "Corpus Semantic Scholar", titleRu: "корпус Semantic Scholar", titleEs: "Semantic Scholar", titleDe: "Semantic-Scholar-Korpus", titleFr: "Corpus Semantic Scholar", titleId: "Semantic Scholar", titleTh: "Semantic Scholar", titleIt: "Corpus Semantic Scholar", titlePl: "Korpus Semantic Scholar", titleAr: "مجموعة Semantic Scholar", titleUk: "корпус Semantic Scholar", titleHe: "מאגר Semantic Scholar", titleMs: "Korpus Semantic Scholar", unitZh: "座", unitZhHant: "座", unitEnSingular: "archive of", unitEnPlural: "archives of", unitJa: "基", unitTr: "arşiv", unitVi: "kho", unitKo: "개", unitPtBRSingular: "acervo do", unitPtBRPlural: "acervos do", unitRuSingular: "×", unitRuPlural: "×", unitEsSingular: "archivo de", unitEsPlural: "archivos de", unitDeSingular: "×", unitDePlural: "×", unitFr: "×", unitId: "arsip", unitTh: "คลัง", unitIt: "×", unitPl: "×", unitAr: "×", unitUk: "×", unitHe: "×", unitMs: "arkib", originZh: "3,880 万篇全球科研文献全集", originZhHant: "3,880 萬篇全球科研文獻全集", originEn: "38.8M Global Research Papers", originJa: "世界3,880万報の研究論文コーパス", originTr: "38,8M Küresel Araştırma Makalesi", originVi: "38,8 triệu công trình nghiên cứu toàn cầu", originKo: "전 세계 3,880만 편 연구 논문 코퍼스", originPtBR: "38,8M artigos científicos globais", originRu: "38,8 млн научных публикаций", originEs: "38,8M artículos científicos globales", originDe: "38,8 Mio. Forschungsarbeiten", originFr: "38,8 M d'articles scientifiques mondiaux", originId: "38,8 jt makalah riset global", originTh: "งานวิจัยทั่วโลก 38.8 ล้านฉบับ", originIt: "38,8M articoli scientifici globali", originPl: "38,8 mln prac naukowych z całego świata", originAr: "38.8 مليون ورقة بحثية عالمية", originUk: "38,8 млн наукових публікацій світу", originHe: "38.8M מאמרי מחקר גלובליים", originMs: "38.8J kertas penyelidikan global")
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
        let baseFormattedCount: String
        if rawCount < 10.0 {
            let rounded = (rawCount * 10.0).rounded() / 10.0
            if abs(rounded - rounded.rounded()) < 0.05 {
                baseFormattedCount = "\(max(1, Int(rounded.rounded())))"
            } else {
                baseFormattedCount = String(format: "%.1f", locale: Locale(identifier: "en_US_POSIX"), max(0.1, rounded))
            }
        } else {
            baseFormattedCount = "\(Int(rawCount.rounded()))"
        }

        let formattedCount: String = {
            switch lang {
            case .ru, .es, .de, .fr, .id, .it, .pl, .uk:
                return baseFormattedCount.replacingOccurrences(of: ".", with: ",")
            default:
                return baseFormattedCount
            }
        }()

        let isSingle = baseFormattedCount == "1"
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
        case .tr:
            let period = useLast7d ? "Son 7 gün" : "Toplam"
            let sentence = "\(period) token ≈ \(formattedCount) \(book.unitTr) \(book.titleTr)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitTr,
                bookTitle: book.titleTr,
                authorOrigin: book.originTr,
                sentence: sentence
            )
        case .vi:
            let period = useLast7d ? "7 ngày qua" : "Tổng cộng"
            let sentence = "Token \(period.lowercased()) ≈ \(formattedCount) \(book.unitVi) \(book.titleVi)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitVi,
                bookTitle: book.titleVi,
                authorOrigin: book.originVi,
                sentence: sentence
            )
        case .ko:
            let period = useLast7d ? "최근 7일" : "누적"
            let sentence = "\(period) 토큰 사용량 ≈ \(book.titleKo) \(formattedCount)\(book.unitKo) 분량"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitKo,
                bookTitle: book.titleKo,
                authorOrigin: book.originKo,
                sentence: sentence
            )
        case .ptBR:
            let period = useLast7d ? "Últimos 7d" : "Total"
            let unit = isSingle ? book.unitPtBRSingular : book.unitPtBRPlural
            let sentence = "Tokens (\(period)) ≈ \(formattedCount) \(unit) \(book.titlePtBR)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: unit,
                bookTitle: book.titlePtBR,
                authorOrigin: book.originPtBR,
                sentence: sentence
            )
        case .ru:
            let period = useLast7d ? "за 7 дн." : "всего"
            let unit = isSingle ? book.unitRuSingular : book.unitRuPlural
            let sentence = "Токены (\(period)) ≈ \(formattedCount) \(unit) \(book.titleRu)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: unit,
                bookTitle: book.titleRu,
                authorOrigin: book.originRu,
                sentence: sentence
            )
        case .es:
            let period = useLast7d ? "Últimos 7d" : "Total"
            let unit = isSingle ? book.unitEsSingular : book.unitEsPlural
            let sentence = "Tokens (\(period)) ≈ \(formattedCount) \(unit) \(book.titleEs)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: unit,
                bookTitle: book.titleEs,
                authorOrigin: book.originEs,
                sentence: sentence
            )
        case .de:
            let period = useLast7d ? "Letzte 7T" : "Gesamt"
            let unit = isSingle ? book.unitDeSingular : book.unitDePlural
            let sentence = "Tokens (\(period)) ≈ \(formattedCount)\(unit) \(book.titleDe)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: unit,
                bookTitle: book.titleDe,
                authorOrigin: book.originDe,
                sentence: sentence
            )
        case .fr:
            let period = useLast7d ? "7 j" : "Total"
            let sentence = "Tokens (\(period)) ≈ \(formattedCount)\(book.unitFr) \(book.titleFr)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitFr,
                bookTitle: book.titleFr,
                authorOrigin: book.originFr,
                sentence: sentence
            )
        case .id:
            let period = useLast7d ? "7 hr terakhir" : "Total"
            let sentence = "Token (\(period)) ≈ \(formattedCount) \(book.unitId) \(book.titleId)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitId,
                bookTitle: book.titleId,
                authorOrigin: book.originId,
                sentence: sentence
            )
        case .th:
            let period = useLast7d ? "7 วันล่าสุด" : "ทั้งหมด"
            let sentence = "Token (\(period)) ≈ \(book.titleTh) \(formattedCount) \(book.unitTh)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitTh,
                bookTitle: book.titleTh,
                authorOrigin: book.originTh,
                sentence: sentence
            )
        case .it:
            let period = useLast7d ? "Ultimi 7g" : "Totale"
            let sentence = "Token (\(period)) ≈ \(formattedCount)\(book.unitIt) \(book.titleIt)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitIt,
                bookTitle: book.titleIt,
                authorOrigin: book.originIt,
                sentence: sentence
            )
        case .pl:
            let period = useLast7d ? "Ost. 7d" : "Łącznie"
            let sentence = "Tokeny (\(period)) ≈ \(formattedCount)\(book.unitPl) \(book.titlePl)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitPl,
                bookTitle: book.titlePl,
                authorOrigin: book.originPl,
                sentence: sentence
            )
        case .ar:
            let period = useLast7d ? "آخر 7 أيام" : "الإجمالي"
            let sentence = "Token (\(period)) ≈ \u{2066}\(formattedCount)\(book.unitAr)\u{2069} \(book.titleAr)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitAr,
                bookTitle: book.titleAr,
                authorOrigin: book.originAr,
                sentence: sentence
            )
        case .uk:
            let period = useLast7d ? "за 7 дн." : "усього"
            let sentence = "Токени (\(period)) ≈ \(formattedCount)\(book.unitUk) \(book.titleUk)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitUk,
                bookTitle: book.titleUk,
                authorOrigin: book.originUk,
                sentence: sentence
            )
        case .he:
            let period = useLast7d ? "7 ימים" : "סה״כ"
            let sentence = "טוקנים (\(period)) ≈ \u{2066}\(formattedCount)\(book.unitHe)\u{2069} \(book.titleHe)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitHe,
                bookTitle: book.titleHe,
                authorOrigin: book.originHe,
                sentence: sentence
            )
        case .ms:
            let period = useLast7d ? "7 hr terakhir" : "Jumlah"
            let sentence = "Token (\(period)) ≈ \(formattedCount) \(book.unitMs) \(book.titleMs)"
            return TokenBookEquivalent(
                periodLabel: period,
                formattedCount: formattedCount,
                unit: book.unitMs,
                bookTitle: book.titleMs,
                authorOrigin: book.originMs,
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
@MainActor
public final class TokenHistoryCache: ObservableObject {
    public static let shared = TokenHistoryCache()

    @Published public private(set) var history: TokenHistoryResponse? = nil
    private var lastFetchedAt: Date = .distantPast
    private var lastSessionKey: String? = nil
    private var isFetching: Bool = false
    private let refreshInterval: TimeInterval = 3600

    private init() {}

    public func matchesSessionKey(_ sessionKey: String) -> Bool {
        return lastSessionKey == sessionKey
    }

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
