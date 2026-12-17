import SwiftUI

// MARK: - Option C: Official 2.40.0 3D Banked Resets Vault Card

struct BankedResetsVaultSectionView: View {
    @Environment(\.colorScheme) private var colorScheme
    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    let resets: [BankedQuotaReset]
    let isClaiming: Bool
    let onTapUseReset: (BankedQuotaReset, Int) -> Void

    @State private var isOpen: Bool = false
    @State private var handleSpin: Bool = false
    @State private var coinPopped: Bool = false
    @State private var coinFloating: Bool = false
    @State private var rippleActive: Bool = false
    @State private var rowFlashOpacity: Double = 0
    @State private var lastAutoKey: String = ""

    private var totalCount: Int {
        resets.reduce(0) { $0 + max(0, $1.remainingCount) }
    }

    private var nextClaimable: BankedQuotaReset? {
        resets.first(where: { $0.effectiveClaimable })
    }

    private var highlightId: String {
        nextClaimable?.resetId ?? resets.first?.resetId ?? ""
    }

    private var vaultKey: String {
        if let claimable = nextClaimable {
            return "claim:\(claimable.resetId)"
        }
        return "__locked__"
    }

    private var accentColor: Color {
        let isDark = colorScheme == .dark
        let isSoon = nextClaimable?.isExpiringSoon == true
        if isSoon {
            return isDark
                ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
                : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
        }
        return isDark
            ? Color(red: 20.0 / 255.0, green: 184.0 / 255.0, blue: 166.0 / 255.0)
            : Color(red: 13.0 / 255.0, green: 148.0 / 255.0, blue: 136.0 / 255.0)
    }

    private var amberWarn: Color {
        colorScheme == .dark
            ? Color(red: 245.0 / 255.0, green: 158.0 / 255.0, blue: 11.0 / 255.0)
            : Color(red: 217.0 / 255.0, green: 119.0 / 255.0, blue: 6.0 / 255.0)
    }

    private var ineligibleNote: String? {
        guard nextClaimable == nil, let first = resets.first else { return nil }
        if first.isUsageBelowThreshold {
            return String(localized: "当前覆盖额度已满 100%，暂无需重置")
        }
        if first.isPlanManagerOnly {
            return String(localized: "仅 Google One 家庭组管理员可核销重置券")
        }
        return String(localized: "当前暂不可使用重置券")
    }

    var body: some View {
        let isDark = colorScheme == .dark
        VStack(alignment: .leading, spacing: 7) {
            ViewThatFits(in: .horizontal) {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Text("额度重置保险库")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                    Spacer(minLength: 6)
                    Text("优先消耗最早过期")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                        .fixedSize(horizontal: true, vertical: false)
                }

                VStack(alignment: .leading, spacing: 2) {
                    Text("额度重置保险库")
                        .font(.system(size: 12.5, weight: .semibold))
                        .foregroundColor(.primary)
                        .lineLimit(1)
                    Text("优先消耗最早过期")
                        .font(.system(size: 11))
                        .foregroundColor(.secondary)
                        .lineLimit(1)
                }
            }

            VStack(spacing: 0) {
                HStack(spacing: 14) {
                    vaultDoorStage(isDark: isDark)
                        .frame(width: 144, height: 128)
                        .background(
                            RoundedRectangle(cornerRadius: 10, style: .continuous)
                                .fill(accentColor.opacity(isDark ? 0.16 : 0.12))
                        )
                        .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                        .contentShape(Rectangle())
                        .onTapGesture {
                            let gen = UIImpactFeedbackGenerator(style: .light)
                            gen.impactOccurred()
                            setVaultOpen(!isOpen, animated: !reduceMotion)
                        }
                        .accessibilityLabel(Text("额度重置保险库"))
                        .accessibilityAddTraits(.isButton)

                    VStack(alignment: .leading, spacing: 0) {
                        Text("\(totalCount)")
                            .font(.system(size: 40, weight: .semibold, design: .rounded))
                            .monospacedDigit()
                            .foregroundColor(.primary)
                            .lineLimit(1)
                        Text("可用")
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .padding(.top, 2)
                            .padding(.bottom, 12)

                        Button {
                            if let target = nextClaimable {
                                onTapUseReset(target, totalCount)
                            }
                        } label: {
                            HStack(spacing: 5) {
                                if isClaiming {
                                    ProgressView()
                                        .tint(.white)
                                        .scaleEffect(0.75)
                                }
                                Text(isClaiming ? String(localized: "重置中...") : String(localized: "使用重置"))
                                    .font(.system(size: 12.5, weight: .semibold))
                                    .foregroundColor(.white)
                                    .lineLimit(1)
                                    .minimumScaleFactor(0.78)
                                    .allowsTightening(true)
                            }
                            .padding(.horizontal, 14)
                            .padding(.vertical, 7)
                            .background(
                                RoundedRectangle(cornerRadius: 8, style: .continuous)
                                    .fill(accentColor.opacity((nextClaimable == nil || isClaiming) ? 0.42 : 1.0))
                            )
                        }
                        .buttonStyle(.plain)
                        .disabled(nextClaimable == nil || isClaiming)
                    }
                    .frame(maxWidth: .infinity, alignment: .leading)
                }
                .padding(10)

                if let note = ineligibleNote {
                    Divider().opacity(0.6)
                    HStack(spacing: 6) {
                        Image(systemName: "info.circle")
                            .font(.system(size: 12.5))
                            .foregroundColor(.secondary)
                        Text(note)
                            .font(.system(size: 12))
                            .foregroundColor(.secondary)
                            .fixedSize(horizontal: false, vertical: true)
                    }
                    .padding(.horizontal, 11)
                    .padding(.vertical, 8)
                    .frame(maxWidth: .infinity, alignment: .leading)
                }

                Divider().opacity(0.6)

                VStack(spacing: 0) {
                    ForEach(Array(resets.enumerated()), id: \.offset) { idx, card in
                        let isNext = card.resetId == highlightId
                        let descParts: [String] = [card.formattedBuckets, card.formattedLongExpireLabel].compactMap { $0 }
                        if idx > 0 {
                            Divider().opacity(0.55)
                        }
                        ZStack(alignment: .leading) {
                            if isNext {
                                accentColor.opacity(rowFlashOpacity)
                            }
                            VStack(alignment: .leading, spacing: 2.5) {
                                HStack(spacing: 6) {
                                    Text(card.resolvedTitle)
                                        .font(.system(size: 12.5, weight: .semibold))
                                        .foregroundColor(.primary)
                                        .lineLimit(1)
                                        .truncationMode(.tail)
                                    Spacer(minLength: 4)
                                    if card.remainingCount > 1 {
                                        Text("剩 \(card.remainingCount) 张")
                                            .font(.system(size: 10.5, weight: .semibold))
                                            .foregroundColor(.primary)
                                            .padding(.horizontal, 7)
                                            .padding(.vertical, 2)
                                            .background(Color(uiColor: .tertiarySystemFill))
                                            .clipShape(Capsule())
                                    }
                                }
                                if !descParts.isEmpty {
                                    Text(descParts.joined(separator: " · "))
                                        .font(.system(size: 11.5, weight: card.isExpiringSoon ? .semibold : .regular))
                                        .foregroundColor(card.isExpiringSoon ? amberWarn : .secondary)
                                        .lineLimit(2)
                                }
                            }
                            .padding(.horizontal, 11)
                            .padding(.vertical, 8)
                        }
                    }
                }
            }
            .background(Color(uiColor: .tertiarySystemGroupedBackground))
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(
                        nextClaimable != nil ? accentColor.opacity(isDark ? 0.34 : 0.28) : Color.primary.opacity(isDark ? 0.08 : 0.09),
                        lineWidth: 0.8
                    )
            )
        }
        .onAppear {
            triggerAutoOpenIfNeeded()
        }
        .onChange(of: vaultKey) { _, _ in
            triggerAutoOpenIfNeeded()
        }
    }

    private func triggerAutoOpenIfNeeded() {
        guard lastAutoKey != vaultKey else { return }
        lastAutoKey = vaultKey
        if nextClaimable != nil {
            if reduceMotion {
                setVaultOpen(true, animated: false)
            } else {
                setVaultOpen(false, animated: false)
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.42) {
                    guard lastAutoKey == vaultKey else { return }
                    setVaultOpen(true, animated: true)
                }
            }
        } else {
            setVaultOpen(false, animated: !reduceMotion)
        }
    }

    private func setVaultOpen(_ open: Bool, animated: Bool) {
        if !animated {
            isOpen = open
            handleSpin = open
            coinPopped = open
            coinFloating = false
            rippleActive = false
            rowFlashOpacity = 0
            return
        }
        if open {
            withAnimation(.easeInOut(duration: 0.48)) {
                handleSpin = true
            }
            withAnimation(.spring(response: 0.72, dampingFraction: 0.72).delay(0.36)) {
                isOpen = true
            }
            withAnimation(.spring(response: 0.58, dampingFraction: 0.62).delay(0.75)) {
                coinPopped = true
            }
            rippleActive = false
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.82) {
                guard isOpen else { return }
                withAnimation(.easeOut(duration: 0.85)) {
                    rippleActive = true
                }
                withAnimation(.easeIn(duration: 0.32)) {
                    rowFlashOpacity = 0.14
                }
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.45) {
                    withAnimation(.easeOut(duration: 0.9)) {
                        rowFlashOpacity = 0
                    }
                }
                withAnimation(.easeInOut(duration: 1.7).repeatForever(autoreverses: true)) {
                    coinFloating = true
                }
            }
        } else {
            coinFloating = false
            rippleActive = false
            rowFlashOpacity = 0
            withAnimation(.easeIn(duration: 0.22)) {
                coinPopped = false
            }
            withAnimation(.easeInOut(duration: 0.52).delay(0.08)) {
                isOpen = false
            }
            withAnimation(.easeInOut(duration: 0.42).delay(0.5)) {
                handleSpin = false
            }
        }
    }

    @ViewBuilder
    private func vaultDoorStage(isDark: Bool) -> some View {
        let doorFill = isDark
            ? Color(red: 36/255, green: 39/255, blue: 48/255)
            : Color(red: 236/255, green: 239/255, blue: 244/255)
        let doorStroke = Color.primary.opacity(isDark ? 0.24 : 0.22)
        let insideFill = isDark
            ? Color(red: 18/255, green: 21/255, blue: 28/255)
            : Color(red: 210/255, green: 218/255, blue: 226/255)
        let deepFill = isDark
            ? Color(red: 12/255, green: 15/255, blue: 22/255)
            : Color(red: 194/255, green: 204/255, blue: 215/255)

        ZStack {
            // Left hinges
            VStack(spacing: 22) {
                RoundedRectangle(cornerRadius: 3, style: .continuous)
                    .fill(doorFill)
                    .overlay(RoundedRectangle(cornerRadius: 3, style: .continuous).stroke(doorStroke, lineWidth: 1))
                    .frame(width: 14, height: 15)
                RoundedRectangle(cornerRadius: 3, style: .continuous)
                    .fill(doorFill)
                    .overlay(RoundedRectangle(cornerRadius: 3, style: .continuous).stroke(doorStroke, lineWidth: 1))
                    .frame(width: 14, height: 15)
            }
            .offset(x: -48)

            // Vault chamber depth + frame + interior glow
            Circle()
                .fill(Color.black.opacity(isDark ? 0.45 : 0.14))
                .frame(width: 96, height: 96)
                .offset(x: 3.5, y: 3.5)
            Circle()
                .fill(doorFill)
                .overlay(Circle().stroke(doorStroke, lineWidth: 1.4))
                .frame(width: 96, height: 96)
            Circle()
                .fill(insideFill)
                .overlay(Circle().stroke(doorStroke, lineWidth: 1))
                .frame(width: 78, height: 78)
            Circle()
                .fill(deepFill)
                .frame(width: 58, height: 58)
            Circle()
                .fill(accentColor)
                .frame(width: 76, height: 76)
                .opacity(isOpen ? 0.28 : 0)

            // Expanding ripple ring
            Circle()
                .stroke(accentColor, lineWidth: 1.8)
                .frame(width: 52, height: 52)
                .scaleEffect(rippleActive ? 1.75 : 0.8)
                .opacity(rippleActive ? 0 : (coinPopped ? 0.65 : 0))

            // Secondary stacked coin (when totalCount > 1)
            if totalCount > 1 {
                vaultCoinView(showLabel: false)
                    .scaleEffect(coinPopped ? 0.56 : 0.42)
                    .offset(x: coinPopped ? 16 : 9, y: coinPopped ? -14 : -8)
                    .brightness(coinPopped ? -0.18 : -0.35)
            }

            // Primary floating 100% coin
            vaultCoinView(showLabel: true)
                .scaleEffect(coinPopped ? 1.08 : 0.52)
                .offset(y: coinPopped ? (coinFloating ? -3 : 0.5) : 3)
                .brightness(coinPopped ? 0 : -0.32)

            // 3D swinging vault door (hinged on leading edge)
            ZStack {
                // Rim thickness shadow
                Circle()
                    .fill(Color.primary.opacity(isDark ? 0.10 : 0.18))
                    .frame(width: 96, height: 96)
                    .offset(x: 2.5, y: 1.5)

                // Door face
                Circle()
                    .fill(doorFill)
                    .overlay(Circle().stroke(doorStroke, lineWidth: 1.4))
                    .frame(width: 96, height: 96)

                // 8 perimeter locking bolts
                ForEach(0..<8, id: \.self) { idx in
                    Circle()
                        .fill(Color.primary.opacity(0.30))
                        .frame(width: 4.5, height: 4.5)
                        .offset(y: -41)
                        .rotationEffect(.degrees(Double(idx) * 45))
                }

                // Inner dial plate + dashed ticks + accent ring
                Circle()
                    .fill(Color(uiColor: .secondarySystemGroupedBackground))
                    .overlay(Circle().stroke(Color.primary.opacity(0.14), lineWidth: 1))
                    .frame(width: 68, height: 68)
                Circle()
                    .stroke(Color.primary.opacity(0.32), style: StrokeStyle(lineWidth: 3.2, dash: [1.4, 8.2]))
                    .frame(width: 60, height: 60)
                Circle()
                    .stroke(accentColor, lineWidth: 6.5)
                    .frame(width: 43, height: 43)

                // 3-spoke rotating handle wheel
                ZStack {
                    ForEach(0..<3, id: \.self) { idx in
                        Capsule()
                            .fill(Color.primary.opacity(0.82))
                            .frame(width: 3, height: 15)
                            .offset(y: -7)
                            .rotationEffect(.degrees(Double(idx) * 120))
                    }
                    Circle()
                        .fill(Color.primary.opacity(0.85))
                        .frame(width: 9.5, height: 9.5)
                }
                .rotationEffect(.degrees(handleSpin ? -210 : 0))
            }
            .rotation3DEffect(
                .degrees(isOpen ? -112 : 0),
                axis: (x: 0, y: 1, z: 0),
                anchor: .leading,
                perspective: 0.45
            )
            .opacity(isOpen ? 0.92 : 1.0)

            // Twinkling stars when opened
            if coinPopped {
                Image(systemName: "sparkle")
                    .font(.system(size: 10, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: 42, y: -38)
                    .opacity(coinFloating ? 1.0 : 0.35)
                Image(systemName: "sparkle")
                    .font(.system(size: 8, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: 50, y: 26)
                    .opacity(coinFloating ? 0.4 : 0.95)
                Image(systemName: "sparkle")
                    .font(.system(size: 9, weight: .bold))
                    .foregroundColor(accentColor)
                    .offset(x: -36, y: 40)
                    .opacity(coinFloating ? 0.9 : 0.3)
            }
        }
        .offset(x: isOpen ? 10 : 0)
    }

    @ViewBuilder
    private func vaultCoinView(showLabel: Bool) -> some View {
        ZStack {
            Circle()
                .fill(accentColor.opacity(0.62))
                .frame(width: 52, height: 52)
                .offset(x: 2, y: 2)
            Circle()
                .fill(accentColor)
                .frame(width: 52, height: 52)
            Circle()
                .stroke(Color.black.opacity(0.22), style: StrokeStyle(lineWidth: 2, dash: [1.4, 3]))
                .frame(width: 47, height: 47)
            Circle()
                .stroke(Color.white.opacity(0.42), lineWidth: 1.3)
                .frame(width: 39, height: 39)
            if showLabel {
                HStack(alignment: .firstTextBaseline, spacing: 0.5) {
                    Text("100")
                        .font(.system(size: 13.5, weight: .bold, design: .rounded))
                    Text("%")
                        .font(.system(size: 9, weight: .bold, design: .rounded))
                }
                .environment(\.layoutDirection, .leftToRight)
                .foregroundColor(.white)
            }
        }
    }
}
