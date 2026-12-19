import SwiftUI

// MARK: - Poster Style Definitions (3 Q-Chibi Flat Risograph Themes, Zero Magenta)

public enum TokenPosterStyle: String, CaseIterable, Identifiable, Sendable {
    case lunarLeap = "lunar_leap"
    case lunarSunlight = "lunar_sunlight"
    case earthrise = "earthrise"

    public var id: String { rawValue }

    public var displayTitle: String {
        switch self {
        case .lunarLeap: return String(localized: "月面跃迁")
        case .lunarSunlight: return String(localized: "月面晴光")
        case .earthrise: return String(localized: "仰望地球")
        }
    }

    public var tagline: String {
        switch self {
        case .lunarLeap: return String(localized: "与 MGY 冲破重力极限")
        case .lunarSunlight: return String(localized: "与 MGY 沐浴月面晴光")
        case .earthrise: return String(localized: "与 MGY 并肩仰望地球")
        }
    }

    public var badgePrefix: String {
        switch self {
        case .lunarLeap: return "LUNAR"
        case .lunarSunlight: return "MOONLIGHT"
        case .earthrise: return "EARTHRISE"
        }
    }

    public var codeLabel: String {
        switch self {
        case .lunarLeap: return "MGY-01"
        case .lunarSunlight: return "MGY-02"
        case .earthrise: return "MGY-03"
        }
    }

    public var heroAssetName: String {
        switch self {
        case .lunarLeap: return "PosterLunarLeap"
        case .lunarSunlight: return "PosterLunarSunlight"
        case .earthrise: return "PosterLunarEarthrise"
        }
    }

    public var isLightTheme: Bool {
        self == .lunarSunlight
    }

    public var isFullBleedBottomHero: Bool {
        self == .lunarSunlight
    }

    public var swatchColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.965, green: 0.875, blue: 0.094) // #F6DF18
        case .lunarSunlight: return Color(red: 0.878, green: 0.353, blue: 0.118) // #E05A1E
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973) // #38BDF8
        }
    }

    var backgroundColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.047, green: 0.063, blue: 0.098) // #0C1019
        case .lunarSunlight: return Color(red: 0.969, green: 0.953, blue: 0.906) // #F7F3E7
        case .earthrise: return Color(red: 0.047, green: 0.075, blue: 0.122) // #0C131F
        }
    }

    var primaryInk: Color {
        isLightTheme ? Color(red: 0.078, green: 0.098, blue: 0.149) : .white // #141926
    }

    var mutedInk: Color {
        isLightTheme
            ? Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.62)
            : Color(red: 0.671, green: 0.725, blue: 0.808) // #ABB9CE
    }

    var subtleInk: Color {
        isLightTheme
            ? Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.55)
            : Color(red: 0.545, green: 0.608, blue: 0.698)
    }

    var dividerColor: Color {
        isLightTheme
            ? Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.11)
            : Color.white.opacity(0.11)
    }

    var brandMarkColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.000, green: 0.847, blue: 0.961) // #00D8F5
        case .lunarSunlight: return Color(red: 0.078, green: 0.098, blue: 0.149) // #141926
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973) // #38BDF8
        }
    }

    var accentColor: Color {
        swatchColor
    }

    var footerCodeColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.965, green: 0.875, blue: 0.094) // #F6DF18
        case .lunarSunlight: return Color(red: 0.863, green: 0.149, blue: 0.149) // #DC2626
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973) // #38BDF8
        }
    }

    var badgeTextColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.965, green: 0.875, blue: 0.094)
        case .lunarSunlight: return Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.75)
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973)
        }
    }

    var badgeBorderColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.965, green: 0.875, blue: 0.094).opacity(0.28)
        case .lunarSunlight: return Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.16)
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973).opacity(0.28)
        }
    }

    var badgeFillColor: Color {
        switch self {
        case .lunarLeap: return Color(red: 0.965, green: 0.875, blue: 0.094).opacity(0.08)
        case .lunarSunlight: return Color(red: 0.078, green: 0.098, blue: 0.149).opacity(0.04)
        case .earthrise: return Color(red: 0.220, green: 0.741, blue: 0.973).opacity(0.09)
        }
    }

    var pillBackgroundColor: Color {
        switch self {
        case .lunarLeap, .earthrise: return Color(red: 0.114, green: 0.361, blue: 0.878) // #1D5CE0
        case .lunarSunlight: return Color(red: 0.078, green: 0.098, blue: 0.149) // #141926
        }
    }

    var pillDotColor: Color {
        switch self {
        case .lunarLeap, .earthrise: return Color(red: 0.965, green: 0.875, blue: 0.094) // #F6DF18
        case .lunarSunlight: return Color(red: 0.133, green: 0.827, blue: 0.933) // #22D3EE
        }
    }
}

// MARK: - Computed Poster Snapshot Data

struct TokenPosterSnapshot {
    let heroNumber: String
    let heroUnit: String
    let activeDaysText: String
    let peakDateText: String
    let apiCostText: String
    let topModelName: String
    let desktopPct: Int
    let cliPct: Int
    let dateRangeText: String
    let badgeYear: String

    static func from(history: TokenHistoryResponse) -> TokenPosterSnapshot {
        let s = history.summary
        let lang = AppUILanguage.current
        let (num, unit) = formatHeroTokens(s.totalTokens, lang: lang)

        let activeDays = max(0, s.activeDays)
        let activeDaysText = sanitizeWesternDigits(
            String(localized: "\(activeDays) 天", locale: AppUILanguage.westernDigitLocale)
        )

        let nonZeroDays = history.dailyMatrix.filter { $0.total > 0 }
        let peakRecord = nonZeroDays.max { lhs, rhs in
            if lhs.total != rhs.total { return lhs.total < rhs.total }
            return lhs.date < rhs.date
        } ?? history.dailyMatrix.last

        let peakDateText = formatPeakDate(peakRecord?.date, lang: lang)

        let costDisplay = DisplayCurrencyFormatter.summaryDisplay(
            history: history,
            preference: AppSettings.shared.displayCurrency
        )
        let apiCostText = compactPosterCurrency(
            primaryText: costDisplay.primaryText,
            numeric: costDisplay.primaryNum
        )

        let rawTopModel = history.resolvedModelSummary.first?.model ?? ""
        let topModelName = cleanModelTitle(rawTopModel)

        let totalSrc = max(Int64(1), s.desktopTokens + s.cliTokens)
        let desktopPct = s.desktopTokens + s.cliTokens > 0
            ? Int((Double(s.desktopTokens) * 100.0 / Double(totalSrc)).rounded())
            : 100
        let cliPct = s.cliTokens > 0 ? max(0, 100 - desktopPct) : 0

        let sortedDates = (nonZeroDays.isEmpty ? history.dailyMatrix : nonZeroDays)
            .map(\.date)
            .filter { $0.count >= 10 }
            .sorted()

        let todayStr = Self.isoDayFormatter.string(from: Date())
        let startRaw = sortedDates.first ?? todayStr
        let endRaw = sortedDates.last ?? todayStr
        let startDot = startRaw.replacingOccurrences(of: "-", with: ".")
        let endDot = endRaw.replacingOccurrences(of: "-", with: ".")
        let dateRangeText = startDot == endDot ? endDot : "\(startDot) – \(endDot)"
        let badgeYear = String(endRaw.prefix(4))

        return TokenPosterSnapshot(
            heroNumber: num,
            heroUnit: unit,
            activeDaysText: activeDaysText,
            peakDateText: peakDateText,
            apiCostText: apiCostText,
            topModelName: topModelName,
            desktopPct: desktopPct,
            cliPct: cliPct,
            dateRangeText: dateRangeText,
            badgeYear: badgeYear.count == 4 ? badgeYear : String(todayStr.prefix(4))
        )
    }

    private static let posix = Locale(identifier: "en_US_POSIX")

    private static let isoDayFormatter: DateFormatter = {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.timeZone = .autoupdatingCurrent
        f.dateFormat = "yyyy-MM-dd"
        return f
    }()

    private static func formatHeroTokens(_ total: Int64, lang: AppUILanguage) -> (String, String) {
        let val = max(0, total)
        let d = Double(val)
        switch lang {
        case .zhHans:
            if val >= 100_000_000 {
                return (String(format: "%.2f", locale: posix, d / 100_000_000.0), "亿 tokens")
            } else if val >= 10_000 {
                return (String(format: "%.1f", locale: posix, d / 10_000.0), "万 tokens")
            }
            return (formatGroupedInt(val), "tokens")
        case .zhHant:
            if val >= 100_000_000 {
                return (String(format: "%.2f", locale: posix, d / 100_000_000.0), "億 tokens")
            } else if val >= 10_000 {
                return (String(format: "%.1f", locale: posix, d / 10_000.0), "萬 tokens")
            }
            return (formatGroupedInt(val), "tokens")
        case .ja:
            if val >= 100_000_000 {
                return (String(format: "%.2f", locale: posix, d / 100_000_000.0), "億 tokens")
            } else if val >= 10_000 {
                return (String(format: "%.1f", locale: posix, d / 10_000.0), "万 tokens")
            }
            return (formatGroupedInt(val), "tokens")
        case .ko:
            if val >= 100_000_000 {
                return (String(format: "%.2f", locale: posix, d / 100_000_000.0), "억 tokens")
            } else if val >= 10_000 {
                return (String(format: "%.1f", locale: posix, d / 10_000.0), "만 tokens")
            }
            return (formatGroupedInt(val), "tokens")
        default:
            if val >= 1_000_000_000 {
                return (String(format: "%.2fB", locale: posix, d / 1_000_000_000.0), "tokens")
            } else if val >= 1_000_000 {
                let fmt = val >= 100_000_000 ? "%.1fM" : "%.2fM"
                return (String(format: fmt, locale: posix, d / 1_000_000.0), "tokens")
            } else if val >= 1_000 {
                return (String(format: "%.1fK", locale: posix, d / 1_000.0), "tokens")
            }
            return (formatGroupedInt(val), "tokens")
        }
    }

    private static func formatGroupedInt(_ value: Int64) -> String {
        let nf = NumberFormatter()
        nf.locale = posix
        nf.numberStyle = .decimal
        return nf.string(from: NSNumber(value: value)) ?? "\(value)"
    }

    private static func formatPeakDate(_ rawDate: String?, lang: AppUILanguage) -> String {
        guard let rawDate, !rawDate.isEmpty,
              let date = Self.isoDayFormatter.date(from: String(rawDate.prefix(10))) else {
            return "—"
        }
        let cal = Calendar(identifier: .gregorian)
        let month = cal.component(.month, from: date)
        let day = cal.component(.day, from: date)
        switch lang {
        case .zhHans, .zhHant, .ja:
            return "\(month)月\(day)日"
        case .ko:
            return "\(month)월 \(day)일"
        default:
            let locale = AppUILanguage.westernDigitLocale
            let df = DateFormatter()
            df.locale = locale
            df.calendar = cal
            df.dateFormat = DateFormatter.dateFormat(fromTemplate: "MMMd", options: 0, locale: locale) ?? "MMM d"
            return sanitizeWesternDigits(df.string(from: date))
        }
    }

    private static func compactPosterCurrency(primaryText: String, numeric: Double) -> String {
        guard abs(numeric) >= 100.0 else { return primaryText }
        // Trim ".00" or fractional cents on >= 100 amounts for crisp poster typography (e.g. "$6,196")
        if let dotIdx = primaryText.lastIndex(of: ".") {
            let frac = primaryText[primaryText.index(after: dotIdx)...]
            if frac.count <= 2 && frac.allSatisfy(\.isNumber) {
                return String(primaryText[..<dotIdx])
            }
        }
        return primaryText
    }

    private static func cleanModelTitle(_ raw: String) -> String {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "Gemini 4 Neon" }
        // Strip trailing reasoning-effort suffix like " (High)", " (XHigh)", " (Medium)", " (Low)"
        if let range = trimmed.range(of: #"\s*\([^)]*\)\s*$"#, options: .regularExpression) {
            let stripped = String(trimmed[..<range.lowerBound]).trimmingCharacters(in: .whitespacesAndNewlines)
            if !stripped.isEmpty { return stripped }
        }
        return trimmed
    }

    private static func sanitizeWesternDigits(_ raw: String) -> String {
        var out = ""
        out.reserveCapacity(raw.count)
        for scalar in raw.unicodeScalars {
            if scalar.value >= 0x0660 && scalar.value <= 0x0669 {
                out.unicodeScalars.append(UnicodeScalar(0x0030 + (scalar.value - 0x0660))!)
            } else if scalar.value >= 0x06F0 && scalar.value <= 0x06F9 {
                out.unicodeScalars.append(UnicodeScalar(0x0030 + (scalar.value - 0x06F0))!)
            } else {
                out.unicodeScalars.append(scalar)
            }
        }
        return out
    }
}

// MARK: - 4:5 Editorial Token Poster View (100% Native System Fonts)

public struct TokenPosterCardView: View {
    public let style: TokenPosterStyle
    let snapshot: TokenPosterSnapshot

    public static let designWidth: CGFloat = 380
    public static let designHeight: CGFloat = 475

    public init(history: TokenHistoryResponse, style: TokenPosterStyle) {
        self.style = style
        self.snapshot = TokenPosterSnapshot.from(history: history)
    }

    init(snapshot: TokenPosterSnapshot, style: TokenPosterStyle) {
        self.style = style
        self.snapshot = snapshot
    }

    public var body: some View {
        ZStack {
            style.backgroundColor

            // Full-bleed bottom lunar horizon illustration for Style 02 (月面晴光)
            if style.isFullBleedBottomHero {
                VStack(spacing: 0) {
                    Spacer(minLength: 0)
                    Image(style.heroAssetName)
                        .resizable()
                        .interpolation(.high)
                        .scaledToFit()
                        .frame(width: Self.designWidth)
                }
            }

            VStack(spacing: 0) {
                headerRow
                    .padding(.top, 20)
                    .padding(.horizontal, 22)

                taglineRow
                    .padding(.top, 10)
                    .padding(.horizontal, 22)

                heroNumberRow
                    .padding(.top, 2)
                    .padding(.horizontal, 22)

                Rectangle()
                    .fill(style.dividerColor)
                    .frame(height: 1)
                    .padding(.horizontal, 22)
                    .padding(.top, 11)

                statsRow
                    .padding(.top, 10)
                    .padding(.horizontal, 18)

                modelPill
                    .padding(.top, 11)

                if !style.isFullBleedBottomHero {
                    Spacer(minLength: 4)
                    Image(style.heroAssetName)
                        .resizable()
                        .interpolation(.high)
                        .scaledToFit()
                        .frame(maxWidth: 270, maxHeight: 204)
                    Spacer(minLength: 4)
                } else {
                    Spacer(minLength: 0)
                }

                footerRow
                    .padding(.horizontal, 22)
                    .padding(.bottom, 14)
            }
        }
        .frame(width: Self.designWidth, height: Self.designHeight)
        .clipped()
    }

    // MARK: - Subviews

    private var headerRow: some View {
        HStack(spacing: 6) {
            Image("PosterMGYMark")
                .renderingMode(.template)
                .resizable()
                .scaledToFit()
                .frame(width: 21, height: 14)
                .foregroundColor(style.brandMarkColor)

            HStack(spacing: 0.5) {
                Text("Multigravity")
                    .font(.system(size: 16.5, weight: .heavy))
                    .tracking(-0.3)
                    .foregroundColor(style.primaryInk)
                Text(".")
                    .font(.system(size: 18, weight: .black))
                    .foregroundColor(style.accentColor)
            }

            Spacer(minLength: 8)

            HStack(spacing: 5) {
                Circle()
                    .fill(style.accentColor)
                    .frame(width: 4.5, height: 4.5)
                Text("\(style.badgePrefix) · \(snapshot.badgeYear)")
                    .font(.system(size: 9.5, weight: .bold, design: .monospaced))
                    .tracking(0.8)
                    .foregroundColor(style.badgeTextColor)
            }
            .padding(.horizontal, 10)
            .padding(.vertical, 4)
            .background(style.badgeFillColor)
            .clipShape(Capsule())
            .overlay(
                Capsule().stroke(style.badgeBorderColor, lineWidth: 1)
            )
        }
        .environment(\.layoutDirection, .leftToRight)
    }

    private var taglineRow: some View {
        Text(style.tagline)
            .font(.system(size: 13.5, weight: .medium))
            .tracking(0.3)
            .foregroundColor(style.mutedInk)
            .lineLimit(1)
            .minimumScaleFactor(0.72)
    }

    private var heroNumberRow: some View {
        HStack(alignment: .firstTextBaseline, spacing: 6) {
            Text(snapshot.heroNumber)
                .font(.system(size: 46, weight: .black))
                .tracking(-1.4)
                .foregroundColor(style.primaryInk)
                .lineLimit(1)
                .minimumScaleFactor(0.65)
            Text(snapshot.heroUnit)
                .font(.system(size: 16, weight: .bold))
                .foregroundColor(style.accentColor)
                .lineLimit(1)
        }
        .environment(\.layoutDirection, .leftToRight)
    }

    private var statsRow: some View {
        HStack(spacing: 0) {
            statCell(value: snapshot.activeDaysText, label: String(localized: "活跃天数"))
            statDivider
            statCell(value: snapshot.peakDateText, label: String(localized: "用量峰值"))
            statDivider
            statCell(value: snapshot.apiCostText, label: String(localized: "API 折算"))
        }
    }

    private var statDivider: some View {
        Rectangle()
            .fill(style.dividerColor)
            .frame(width: 1, height: 24)
    }

    private func statCell(value: String, label: String) -> some View {
        VStack(spacing: 3) {
            Text(value)
                .font(.system(size: 16.5, weight: .bold))
                .foregroundColor(style.primaryInk)
                .lineLimit(1)
                .minimumScaleFactor(0.68)
            Text(label)
                .font(.system(size: 10, weight: .medium))
                .foregroundColor(style.mutedInk)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
        }
        .frame(maxWidth: .infinity)
        .padding(.horizontal, 4)
    }

    private var modelPill: some View {
        HStack(spacing: 7) {
            Circle()
                .fill(style.pillDotColor)
                .frame(width: 5.5, height: 5.5)
            Text("\(snapshot.topModelName) · Antigravity")
                .font(.system(size: 11.5, weight: .semibold))
                .foregroundColor(.white)
                .lineLimit(1)
                .minimumScaleFactor(0.72)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 6)
        .background(style.pillBackgroundColor)
        .clipShape(Capsule())
        .shadow(
            color: style.isLightTheme
                ? Color.black.opacity(0.12)
                : style.pillBackgroundColor.opacity(0.35),
            radius: 7,
            y: 3
        )
        .padding(.horizontal, 20)
        .environment(\.layoutDirection, .leftToRight)
    }

    private var footerRow: some View {
        HStack(spacing: 6) {
            Text("IDE \(snapshot.desktopPct)% · CLI \(snapshot.cliPct)%  /  \(snapshot.dateRangeText)  /  multigravity.app")
                .font(.system(size: 8.5, weight: .medium, design: .monospaced))
                .foregroundColor(style.subtleInk)
                .lineLimit(1)
                .minimumScaleFactor(0.68)
            Spacer(minLength: 4)
            Text(style.codeLabel)
                .font(.system(size: 9.5, weight: .heavy, design: .monospaced))
                .foregroundColor(style.footerCodeColor)
                .lineLimit(1)
        }
        .environment(\.layoutDirection, .leftToRight)
    }

    /// 离屏导出 3x 高清 PNG（1140×1425px）
    @MainActor
    public func renderImage(displayScale: CGFloat) -> UIImage? {
        let isRTL = AppSettings.shared.isRTLLanguage
        let rtlLocale = AppSettings.shared.rtlWesternDigitsLocale
        let renderer = ImageRenderer(
            content: self
                .environment(\.layoutDirection, isRTL ? .rightToLeft : .leftToRight)
                .applyingRTLWesternDigitsLocale(rtlLocale)
        )
        renderer.isOpaque = true
        renderer.scale = max(displayScale, 3.0)
        return renderer.uiImage
    }
}

// MARK: - Interactive Swipeable Token Poster Share Sheet

public struct TokenPosterShareSheet: View {
    public let history: TokenHistoryResponse

    @Environment(\.displayScale) private var displayScale
    @State private var selectedStyle: TokenPosterStyle = .lunarLeap
    @State private var isExporting: Bool = false

    private var snapshot: TokenPosterSnapshot {
        TokenPosterSnapshot.from(history: history)
    }

    public init(history: TokenHistoryResponse) {
        self.history = history
    }

    public var body: some View {
        let snap = snapshot
        NavigationStack {
            GeometryReader { geo in
                let maxW = max(240, geo.size.width - 32)
                let maxH = max(300, geo.size.height - 20)
                let scale = min(
                    maxW / TokenPosterCardView.designWidth,
                    maxH / TokenPosterCardView.designHeight,
                    1.08
                )
                let cardW = TokenPosterCardView.designWidth * scale
                let cardH = TokenPosterCardView.designHeight * scale

                TabView(selection: $selectedStyle) {
                    ForEach(TokenPosterStyle.allCases) { style in
                        VStack {
                            Spacer(minLength: 0)
                            TokenPosterCardView(snapshot: snap, style: style)
                                .scaleEffect(scale)
                                .frame(width: cardW, height: cardH)
                                .clipShape(RoundedRectangle(cornerRadius: 20, style: .continuous))
                                .overlay(
                                    RoundedRectangle(cornerRadius: 20, style: .continuous)
                                        .stroke(
                                            style.isLightTheme
                                                ? Color.black.opacity(0.08)
                                                : Color.white.opacity(0.10),
                                            lineWidth: 0.75
                                        )
                                )
                                .shadow(color: .black.opacity(0.24), radius: 16, y: 8)
                            Spacer(minLength: 0)
                        }
                        .frame(maxWidth: .infinity, maxHeight: .infinity)
                        .tag(style)
                    }
                }
                .tabViewStyle(.page(indexDisplayMode: .never))
            }
            .background(Color(uiColor: .systemGroupedBackground))
            .safeAreaInset(edge: .bottom) {
                styleSwitcherBar
            }
            .navigationTitle("分享 Token 海报")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button {
                        Task { await saveCurrentPoster(snapshot: snap) }
                    } label: {
                        if isExporting {
                            ProgressView()
                                .controlSize(.small)
                        } else {
                            Image(systemName: "square.and.arrow.down")
                                .font(.system(size: 15, weight: .semibold))
                        }
                    }
                    .accessibilityLabel("保存到相册")
                    .disabled(isExporting)
                }
                ToolbarItem(placement: .topBarTrailing) {
                    Button {
                        shareCurrentPoster(snapshot: snap)
                    } label: {
                        Image(systemName: "square.and.arrow.up")
                            .font(.system(size: 15, weight: .semibold))
                    }
                    .accessibilityLabel("分享")
                    .disabled(isExporting)
                }
            }
        }
    }

    private var styleSwitcherBar: some View {
        GlassEffectContainerCompat(spacing: 8) {
            HStack(spacing: 4) {
                ForEach(TokenPosterStyle.allCases) { style in
                    let isSelected = selectedStyle == style
                    Button {
                        UIImpactFeedbackGenerator(style: .light).impactOccurred()
                        withAnimation(.spring(response: 0.28, dampingFraction: 0.85)) {
                            selectedStyle = style
                        }
                    } label: {
                        HStack(spacing: 6) {
                            Circle()
                                .fill(style.swatchColor)
                                .frame(width: 7, height: 7)
                            Text(style.displayTitle)
                                .font(.system(size: 13, weight: isSelected ? .semibold : .medium))
                                .foregroundColor(isSelected ? .primary : .secondary)
                                .lineLimit(1)
                                .minimumScaleFactor(0.75)
                        }
                        .padding(.horizontal, 12)
                        .frame(height: 36)
                        .background(
                            Capsule()
                                .fill(isSelected ? Color.primary.opacity(0.12) : Color.clear)
                        )
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(4)
            .mgyGlassCapsule()
            .padding(.horizontal, 16)
            .padding(.bottom, 10)
            .padding(.top, 4)
        }
    }

    @MainActor
    private func saveCurrentPoster(snapshot: TokenPosterSnapshot) async {
        guard !isExporting else { return }
        isExporting = true
        defer { isExporting = false }

        let card = TokenPosterCardView(snapshot: snapshot, style: selectedStyle)
        guard let image = card.renderImage(displayScale: displayScale) else { return }
        if case .saved = await ImageActions.saveWithFeedback(image) {
            AppReviewManager.shared.recordHighValueDelight(.shareCardExported, deferUntilDismiss: true)
        }
    }

    @MainActor
    private func shareCurrentPoster(snapshot: TokenPosterSnapshot) {
        guard !isExporting else { return }
        isExporting = true
        let card = TokenPosterCardView(snapshot: snapshot, style: selectedStyle)
        let image = card.renderImage(displayScale: displayScale)
        isExporting = false
        guard let image else { return }
        ImageActions.share(image) { completed in
            if completed {
                AppReviewManager.shared.recordHighValueDelight(.shareCardExported, deferUntilDismiss: true)
            }
        }
    }
}
