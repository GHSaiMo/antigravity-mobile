import SwiftUI

// MARK: - Unified Brand Palette (100% Aligned with iOS Multigravity + AGENTS.md §9 No-Magenta)

enum MgyWatchColors {
    static let indigo = Color(red: 94/255, green: 92/255, blue: 230/255)        // #5E5CE6 (iOS Brand Primary)
    static let indigoBright = Color(red: 118/255, green: 116/255, blue: 245/255)
    static let blue = Color(red: 10/255, green: 132/255, blue: 255/255)         // #0A84FF
    static let green = Color(red: 48/255, green: 209/255, blue: 88/255)         // #30D158 (Quota >=50%, Working, Online)
    static let orange = Color(red: 255/255, green: 159/255, blue: 10/255)       // #FF9F0A (Quota 20-50%, Warning, High-Risk CTA)
    static let red = Color(red: 255/255, green: 69/255, blue: 58/255)           // #FF453A (Stop / Reject / Critical)
    static let redLight = Color(red: 255/255, green: 138/255, blue: 130/255)

    static let surface = Color(red: 0.11, green: 0.12, blue: 0.15)              // #1C1F26
    static let surfaceElevated = Color(red: 0.15, green: 0.16, blue: 0.20)      // #262933
    static let surfaceBorder = Color.white.opacity(0.11)
    static let muted = Color(white: 0.62)

    static func quotaTint(percent: Double) -> Color {
        if percent >= 50 { return green }
        if percent > 20 { return orange }
        return red
    }
}

struct MgyWatchLogo: View {
    var width: CGFloat = 21
    var height: CGFloat = 14

    var body: some View {
        Image("AppLogoTransparent")
            .renderingMode(.original)
            .resizable()
            .aspectRatio(contentMode: .fit)
            .frame(width: width, height: height)
    }
}

struct WatchTopHeader: View {
    let title: String
    let icon: String?
    let iconColor: Color
    let showLogo: Bool

    init(title: String, icon: String? = nil, iconColor: Color = MgyWatchColors.indigoBright, showLogo: Bool = false) {
        self.title = title
        self.icon = icon
        self.iconColor = iconColor
        self.showLogo = showLogo
    }

    var body: some View {
        HStack(spacing: 5.5) {
            if showLogo {
                MgyWatchLogo(width: 21, height: 14)
            } else if let icon {
                Image(systemName: icon)
                    .font(.system(size: 12.5, weight: .bold))
                    .foregroundStyle(iconColor)
            }
            Text(title)
                .font(.system(size: 13.5, weight: .bold, design: .rounded))
                .foregroundStyle(.white)
                .lineLimit(1)
                .minimumScaleFactor(0.72)
            Spacer(minLength: 40)
        }
        .padding(.horizontal, 2)
    }
}

struct WatchBackdrop: View {
    var accent: Color = MgyWatchColors.indigo
    var strength: Double = 0.22

    var body: some View {
        LinearGradient(
            colors: [accent.opacity(strength), Color.black],
            startPoint: .top,
            endPoint: UnitPoint(x: 0.5, y: 0.48)
        )
        .ignoresSafeArea()
    }
}
