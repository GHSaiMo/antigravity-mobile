import SwiftUI

/// Pure odometer tokenization & step-planning engine shared by `OdometerText`.
/// Splits a formatted numeric string into a left-anchored non-digit prefix (e.g. `"$"`, `"~$"`)
/// and a right-aligned body so decimal places, separators, and unit suffixes stay aligned
/// across length changes (e.g. `"99.85M"` -> `"101.20M"`, `"$999.50"` -> `"$1,004.20"`).
public nonisolated enum OdometerMath {
    public struct Tokenized: Equatable, Sendable {
        public let prefix: [Character]
        public let body: [Character]

        public var hasDigits: Bool { !body.isEmpty }
    }

    public struct SlotUpdate: Equatable, Sendable {
        /// Right-aligned index (`body.count - 1 - index`).
        public let rightIndex: Int
        public let digit: Int
        /// Starting position for newly created slots (nil if updating an existing slot).
        public let initialPositionIfNew: Double?
        /// Step delta to add onto the previous target (or `initialPositionIfNew`).
        public let steps: Int
        /// Order index among animated columns (used for subtle left-to-right stagger).
        public let animatedColumnOrder: Int
    }

    public struct Plan: Equatable, Sendable {
        public let direction: Int
        public let slotUpdates: [SlotUpdate]
    }

    public static func isAsciiDigit(_ ch: Character) -> Bool {
        guard let scalar = ch.unicodeScalars.first, ch.unicodeScalars.count == 1 else { return false }
        return scalar.value >= 48 && scalar.value <= 57
    }

    public static func digitValue(_ ch: Character) -> Int? {
        guard let scalar = ch.unicodeScalars.first, ch.unicodeScalars.count == 1,
              scalar.value >= 48 && scalar.value <= 57 else { return nil }
        return Int(scalar.value - 48)
    }

    public static func tokenize(_ text: String) -> Tokenized {
        let chars = Array(text)
        guard let firstDigitIdx = chars.firstIndex(where: isAsciiDigit) else {
            return Tokenized(prefix: chars, body: [])
        }
        return Tokenized(
            prefix: Array(chars[..<firstDigitIdx]),
            body: Array(chars[firstDigitIdx...])
        )
    }

    private static func trailingLetters(_ body: [Character]) -> String {
        var result: [Character] = []
        for ch in body.reversed() {
            if ch.isLetter {
                result.append(ch)
            } else {
                break
            }
        }
        return String(result.reversed())
    }

    /// Computes per-digit wheel movements when transitioning from `oldText` to `newText`.
    public static func plan(
        from oldText: String,
        to newText: String,
        oldNumeric: Double?,
        newNumeric: Double?,
        existingTargetPositions: [Int: Double]
    ) -> Plan {
        let oldTok = tokenize(oldText)
        let newTok = tokenize(newText)
        guard newTok.hasDigits else {
            return Plan(direction: 1, slotUpdates: [])
        }

        let direction: Int = {
            if let oldVal = oldNumeric, let newVal = newNumeric, oldVal != newVal {
                return newVal > oldVal ? 1 : -1
            }
            if oldText != newText {
                return newText > oldText ? 1 : -1
            }
            return 1
        }()

        // Build right-indexed lookup of previous body digits.
        var oldDigitByRight: [Int: Int] = [:]
        let oldCount = oldTok.body.count
        for (idx, ch) in oldTok.body.enumerated() {
            if let d = digitValue(ch) {
                oldDigitByRight[oldCount - 1 - idx] = d
            }
        }

        let oldUnit = trailingLetters(oldTok.body)
        let newUnit = trailingLetters(newTok.body)
        var hasHigherChange = (oldCount != newTok.body.count) || (oldUnit != newUnit)

        var updates: [SlotUpdate] = []
        var animatedOrder = 0
        let newCount = newTok.body.count

        for (idx, ch) in newTok.body.enumerated() {
            guard let newDigit = digitValue(ch) else {
                if ch != "." && ch != "," { hasHigherChange = false }
                continue
            }
            let rightIdx = newCount - 1 - idx

            if let oldDigit = oldDigitByRight[rightIdx], existingTargetPositions[rightIdx] != nil {
                let rawDelta: Int
                if direction >= 0 {
                    rawDelta = (newDigit - oldDigit + 10) % 10
                } else {
                    rawDelta = (oldDigit - newDigit + 10) % 10
                }

                let steps: Int
                if rawDelta != 0 {
                    hasHigherChange = true
                    steps = direction >= 0 ? rawDelta : -rawDelta
                } else if hasHigherChange {
                    // Carry-triggered mechanical full revolution for lower-order wheels.
                    steps = direction >= 0 ? 10 : -10
                } else {
                    steps = 0
                }

                let order = steps != 0 ? animatedOrder : -1
                if steps != 0 { animatedOrder += 1 }
                updates.append(SlotUpdate(
                    rightIndex: rightIdx,
                    digit: newDigit,
                    initialPositionIfNew: nil,
                    steps: steps,
                    animatedColumnOrder: order
                ))
            } else {
                // Newly added digit slot (e.g. 99.85M -> 101.20M or punctuation->digit shift):
                // seed 3 notches behind and roll smoothly into place.
                hasHigherChange = true
                let steps = direction >= 0 ? 3 : -3
                let startPos = Double(newDigit) - Double(steps)
                let order = animatedOrder
                animatedOrder += 1
                updates.append(SlotUpdate(
                    rightIndex: rightIdx,
                    digit: newDigit,
                    initialPositionIfNew: startPos,
                    steps: steps,
                    animatedColumnOrder: order
                ))
            }
        }

        return Plan(direction: direction, slotUpdates: updates)
    }

    public struct ReelFrame: Equatable, Sendable {
        public let primaryDigit: Int
        public let primaryOffsetFactor: Double
        public let neighborDigit: Int
        public let neighborOffsetFactor: Double
        public let showNeighbor: Bool
    }

    /// Maps a continuous wheel coordinate onto a primary centered digit and its adjacent neighbor.
    /// Anchoring on the nearest integer keeps the target digit continuously visible through the
    /// ease-out tail (`... -> N-0.0004 -> N.0`), preventing blank-frame flashes near integer stops.
    public static func reelFrame(for position: Double) -> ReelFrame {
        let nearestIndex = Int(position.rounded())
        let delta = position - Double(nearestIndex) // [-0.5, 0.5]
        let primaryDigit = ((nearestIndex % 10) + 10) % 10
        let neighborStep = delta >= 0 ? 1 : -1
        let neighborDigit = (((nearestIndex + neighborStep) % 10) + 10) % 10
        return ReelFrame(
            primaryDigit: primaryDigit,
            primaryOffsetFactor: -delta,
            neighborDigit: neighborDigit,
            neighborOffsetFactor: Double(neighborStep) - delta,
            showNeighbor: abs(delta) > 0.001
        )
    }

    public static func duration(forSteps steps: Int) -> Double {
        let absSteps = abs(steps)
        if absSteps <= 2 { return 0.46 }
        if absSteps <= 6 { return 0.62 }
        return 0.76
    }

    public static func staggerDelay(forOrder order: Int) -> Double {
        guard order > 0 else { return 0 }
        return min(0.16, Double(order) * 0.032)
    }
}

/// Mechanical odometer-style rolling numeric text.
/// Only animates when transitioning from a previous non-placeholder value to a different value;
/// initial mount and identical refreshes remain completely static with zero layout jitter.
public struct OdometerText: View {
    private struct ReelState: Equatable {
        var position: Double
        var duration: Double = 0
        var delay: Double = 0
    }

    private struct BodySlotItem: Identifiable {
        let id: String
        let rightIndex: Int
        let character: Character
        let digit: Int?
    }

    public let text: String
    public let numericValue: Double?
    public let font: Font
    public let color: Color
    public let animateUpdates: Bool

    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @State private var renderedText: String
    @State private var renderedNumeric: Double?
    /// Per-slot wheel state (position + independent duration & stagger delay) keyed by right-aligned index.
    @State private var reels: [Int: ReelState]
    /// Logical target coordinate per right-aligned digit slot (stays exact even under interrupted updates).
    @State private var targetPositions: [Int: Double]
    @State private var rollDirection: Int = 1
    @State private var animationGeneration: Int = 0

    public init(
        _ text: String,
        numericValue: Double? = nil,
        font: Font,
        color: Color = .primary,
        animateUpdates: Bool = true
    ) {
        self.text = text
        self.numericValue = numericValue
        self.font = font
        self.color = color
        self.animateUpdates = animateUpdates

        let initialPos = Self.staticPositions(for: text)
        let initialReels = initialPos.mapValues { ReelState(position: $0, duration: 0, delay: 0) }
        self._renderedText = State(initialValue: text)
        self._renderedNumeric = State(initialValue: numericValue)
        self._reels = State(initialValue: initialReels)
        self._targetPositions = State(initialValue: initialPos)
    }

    private static func staticPositions(for text: String) -> [Int: Double] {
        let tok = OdometerMath.tokenize(text)
        var map: [Int: Double] = [:]
        let count = tok.body.count
        for (idx, ch) in tok.body.enumerated() {
            if let d = OdometerMath.digitValue(ch) {
                map[count - 1 - idx] = Double(d)
            }
        }
        return map
    }

    private static func makeBodyItems(from body: [Character]) -> [BodySlotItem] {
        let count = body.count
        return body.enumerated().map { idx, ch in
            let rightIdx = count - 1 - idx
            let digit = OdometerMath.digitValue(ch)
            let kind = digit != nil ? "d" : "s"
            return BodySlotItem(id: "r-\(rightIdx)-\(kind)", rightIndex: rightIdx, character: ch, digit: digit)
        }
    }

    private static func needsStructuralAnimation(
        from oldTok: OdometerMath.Tokenized,
        to newTok: OdometerMath.Tokenized
    ) -> Bool {
        if oldTok.prefix != newTok.prefix || oldTok.body.count != newTok.body.count {
            return true
        }
        for (oldCh, newCh) in zip(oldTok.body, newTok.body) {
            let oldIsDigit = OdometerMath.digitValue(oldCh) != nil
            let newIsDigit = OdometerMath.digitValue(newCh) != nil
            if oldIsDigit != newIsDigit {
                return true
            }
            if !newIsDigit && oldCh != newCh {
                return true
            }
        }
        return false
    }

    public var body: some View {
        let tok = OdometerMath.tokenize(renderedText)

        Group {
            if !animateUpdates || reduceMotion || !tok.hasDigits {
                Text(verbatim: renderedText)
                    .font(font)
                    .monospacedDigit()
                    .foregroundColor(color)
                    .lineLimit(1)
            } else {
                let bodyItems = Self.makeBodyItems(from: tok.body)
                HStack(alignment: .firstTextBaseline, spacing: 0) {
                    ForEach(Array(tok.prefix.enumerated()), id: \.offset) { _, ch in
                        Text(verbatim: String(ch))
                            .font(font)
                            .monospacedDigit()
                            .foregroundColor(color)
                    }

                    ForEach(bodyItems) { item in
                        if let d = item.digit {
                            let reel = reels[item.rightIndex] ?? ReelState(position: Double(d))
                            OdometerDigitReel(position: reel.position, font: font, color: color)
                                .animation(
                                    reel.duration > 0
                                        ? .timingCurve(0.22, 1.0, 0.36, 1.0, duration: reel.duration).delay(reel.delay)
                                        : nil,
                                    value: reel.position
                                )
                        } else {
                            OdometerSymbolSlot(
                                character: item.character,
                                direction: rollDirection,
                                font: font,
                                color: color
                            )
                        }
                    }
                }
                .lineLimit(1)
                .animation(.timingCurve(0.22, 1.0, 0.36, 1.0, duration: 0.38), value: renderedText.count)
            }
        }
        .environment(\.layoutDirection, .leftToRight)
        .accessibilityElement(children: .ignore)
        .accessibilityLabel(Text(text))
        .mgyOnChange(of: text) { _, newValue in
            handleTextChange(to: newValue)
        }
    }

    private func handleTextChange(to newValue: String) {
        let oldValue = renderedText
        guard oldValue != newValue else {
            renderedNumeric = numericValue
            return
        }

        let oldTok = OdometerMath.tokenize(oldValue)
        let newTok = OdometerMath.tokenize(newValue)
        let shouldAnimate = animateUpdates && !reduceMotion && oldTok.hasDigits && newTok.hasDigits

        animationGeneration &+= 1
        let gen = animationGeneration

        guard shouldAnimate else {
            let staticPos = Self.staticPositions(for: newValue)
            renderedText = newValue
            renderedNumeric = numericValue
            targetPositions = staticPos
            reels = staticPos.mapValues { ReelState(position: $0, duration: 0, delay: 0) }
            return
        }

        let plan = OdometerMath.plan(
            from: oldValue,
            to: newValue,
            oldNumeric: renderedNumeric,
            newNumeric: numericValue,
            existingTargetPositions: targetPositions
        )

        var nextTargets: [Int: Double] = [:]
        var nextReels: [Int: ReelState] = [:]
        var deferredNewSlots: [(rightIdx: Int, state: ReelState)] = []

        for update in plan.slotUpdates {
            let dur = OdometerMath.duration(forSteps: update.steps)
            let delay = OdometerMath.staggerDelay(forOrder: update.animatedColumnOrder)

            if let startPos = update.initialPositionIfNew {
                let target = startPos + Double(update.steps)
                nextTargets[update.rightIndex] = target
                // Seed newly mounted slot at startPos without animation, then roll to target on next tick.
                nextReels[update.rightIndex] = ReelState(position: startPos, duration: 0, delay: 0)
                deferredNewSlots.append((update.rightIndex, ReelState(position: target, duration: dur, delay: delay)))
            } else {
                let prevTarget = targetPositions[update.rightIndex] ?? Double(update.digit)
                let target = prevTarget + Double(update.steps)
                nextTargets[update.rightIndex] = target
                if update.steps != 0 {
                    nextReels[update.rightIndex] = ReelState(position: target, duration: dur, delay: delay)
                } else {
                    nextReels[update.rightIndex] = ReelState(position: target, duration: 0, delay: 0)
                }
            }
        }

        rollDirection = plan.direction
        renderedNumeric = numericValue
        targetPositions = nextTargets
        reels = nextReels

        if Self.needsStructuralAnimation(from: oldTok, to: newTok) {
            withAnimation(.timingCurve(0.22, 1.0, 0.36, 1.0, duration: 0.42)) {
                renderedText = newValue
            }
        } else {
            renderedText = newValue
        }

        if !deferredNewSlots.isEmpty {
            Task { @MainActor in
                await Task.yield()
                guard gen == animationGeneration else { return }
                for item in deferredNewSlots {
                    reels[item.rightIdx] = item.state
                }
            }
        }
    }
}

/// Renders a single continuous 0–9 vertical digit drum driven by SwiftUI's `Animatable` interpolation.
private struct OdometerDigitReel: View, Animatable {
    var position: Double
    let font: Font
    let color: Color

    var animatableData: Double {
        get { position }
        set { position = newValue }
    }

    var body: some View {
        let frame = OdometerMath.reelFrame(for: position)

        Text("8")
            .font(font)
            .monospacedDigit()
            .hidden()
            .overlay {
                GeometryReader { geo in
                    let h = geo.size.height
                    let pad: CGFloat = 2
                    let windowH = h + pad * 2
                    let strideH = h * 1.04

                    ZStack {
                        Text(verbatim: "\(frame.primaryDigit)")
                            .offset(y: CGFloat(frame.primaryOffsetFactor) * strideH)
                        Text(verbatim: "\(frame.neighborDigit)")
                            .offset(y: CGFloat(frame.neighborOffsetFactor) * strideH)
                            .opacity(frame.showNeighbor ? 1 : 0)
                    }
                    .transaction { $0.animation = nil }
                    .font(font)
                    .monospacedDigit()
                    .foregroundColor(color)
                    .frame(width: geo.size.width, height: windowH)
                    .clipped()
                    .mask(
                        LinearGradient(
                            stops: [
                                .init(color: .clear, location: 0.0),
                                .init(color: .black, location: 0.10),
                                .init(color: .black, location: 0.90),
                                .init(color: .clear, location: 1.0)
                            ],
                            startPoint: .top,
                            endPoint: .bottom
                        )
                    )
                    .offset(y: -pad)
                }
            }
    }
}

/// Renders a non-digit character inside the odometer body (e.g. `.`, `,`, `K`, `M`, `B`).
/// Punctuation stays rock-steady; changing unit letters (e.g. `K` -> `M`) smoothly slide vertically.
private struct OdometerSymbolSlot: View {
    let character: Character
    let direction: Int
    let font: Font
    let color: Color

    var body: some View {
        let text = String(character)
        ZStack {
            Text(verbatim: text)
                .font(font)
                .monospacedDigit()
                .foregroundColor(color)
                .id(text)
                .transition(
                    .asymmetric(
                        insertion: .move(edge: direction >= 0 ? .bottom : .top).combined(with: .opacity),
                        removal: .move(edge: direction >= 0 ? .top : .bottom).combined(with: .opacity)
                    )
                )
        }
        .clipped()
    }
}

/// Renders a localized string containing one formatted numeric value (e.g. `"峰值 1.18B"` / `"Peak 1.18B"`)
/// by splitting around the formatted number and replacing only the numeric token with `OdometerText`.
public struct OdometerInlineFormattedText: View {
    public let localizedFullText: String
    public let formattedNumber: String
    public let numericValue: Double?
    public let font: Font
    public let color: Color
    public let animateUpdates: Bool

    public init(
        localizedFullText: String,
        formattedNumber: String,
        numericValue: Double? = nil,
        font: Font,
        color: Color = .secondary,
        animateUpdates: Bool = true
    ) {
        self.localizedFullText = localizedFullText
        self.formattedNumber = formattedNumber
        self.numericValue = numericValue
        self.font = font
        self.color = color
        self.animateUpdates = animateUpdates
    }

    public var body: some View {
        if animateUpdates, let range = localizedFullText.range(of: formattedNumber) {
            let prefix = String(localizedFullText[..<range.lowerBound])
            let suffix = String(localizedFullText[range.upperBound...])
            HStack(alignment: .firstTextBaseline, spacing: 0) {
                if !prefix.isEmpty {
                    Text(prefix)
                        .font(font)
                        .foregroundColor(color)
                }
                OdometerText(
                    formattedNumber,
                    numericValue: numericValue,
                    font: font,
                    color: color,
                    animateUpdates: true
                )
                if !suffix.isEmpty {
                    Text(suffix)
                        .font(font)
                        .foregroundColor(color)
                }
            }
            .lineLimit(1)
        } else {
            Text(localizedFullText)
                .font(font)
                .foregroundColor(color)
                .lineLimit(1)
        }
    }
}
