import XCTest
import Foundation

/// High-intensity Chaos & Boundary XCUITest driver for Multigravity iOS.
/// Targets the installed `com.ghsaimo.antigravity` app and orchestrates the local
/// `cmd/chaos-gateway` control plane (`/_chaos/*`) while hammering UI, lifecycle,
/// memory/layout boundaries, and deterministic seeded Monkey exploration.
final class ChaosStressUITests: XCTestCase {
    private static let appBundleId = "com.ghsaimo.antigravity"

    private var chaosURL: String {
        ProcessInfo.processInfo.environment["CHAOS_URL"] ?? "http://127.0.0.1:58992"
    }

    private var chaosCode: String {
        ProcessInfo.processInfo.environment["CHAOS_CODE"] ?? "CHAOS-000000"
    }

    private var monkeySeed: UInt64 {
        UInt64(ProcessInfo.processInfo.environment["CHAOS_SEED"] ?? "42") ?? 42
    }

    private var monkeySteps: Int {
        Int(ProcessInfo.processInfo.environment["CHAOS_MONKEY_STEPS"] ?? "60") ?? 60
    }

    private var traceFilePath: String {
        ProcessInfo.processInfo.environment["CHAOS_TRACE_FILE"] ?? "/tmp/mgy-ios-monkey-trace.log"
    }

    private var phaseFilePath: String? {
        let v = ProcessInfo.processInfo.environment["CHAOS_PHASE_FILE"]?.trimmingCharacters(in: .whitespacesAndNewlines)
        return (v?.isEmpty == false) ? v : nil
    }

    private var tsanLogPrefix: String? {
        let v = ProcessInfo.processInfo.environment["CHAOS_TSAN_LOG_PREFIX"]?.trimmingCharacters(in: .whitespacesAndNewlines)
        return (v?.isEmpty == false) ? v : nil
    }

    private var app: XCUIApplication!
    private var interruptionToken: NSObjectProtocol?
    private var activeMonkeyTraceLines: [String] = []

    override func setUpWithError() throws {
        continueAfterFailure = false
        activeMonkeyTraceLines = []
        app = XCUIApplication(bundleIdentifier: Self.appBundleId)
        interruptionToken = addUIInterruptionMonitor(withDescription: "System Permissions") { alert in
            for label in ["Allow", "允许", "OK", "好", "Don’t Allow", "不允许", "Not Now", "以后", "Cancel", "取消"] {
                let btn = alert.buttons[label].firstMatch
                if btn.exists && btn.isHittable {
                    btn.tap()
                    return true
                }
            }
            if alert.buttons.count > 0 {
                let fallback = alert.buttons.element(boundBy: alert.buttons.count - 1)
                if fallback.exists && fallback.isHittable {
                    fallback.tap()
                    return true
                }
            }
            return false
        }
    }

    private func markPhase(_ phase: String) {
        guard let phaseFilePath else { return }
        try? (phase + "\n").write(toFile: phaseFilePath, atomically: true, encoding: .utf8)
    }

    override func tearDownWithError() throws {
        markPhase("tearDown")
        if !activeMonkeyTraceLines.isEmpty {
            try? activeMonkeyTraceLines.joined(separator: "\n").write(toFile: traceFilePath, atomically: true, encoding: .utf8)
        }
        if let token = interruptionToken {
            removeUIInterruptionMonitor(token)
        }
        if XCUIDevice.shared.orientation != .portrait {
            XCUIDevice.shared.orientation = .portrait
        }
    }

    // MARK: - Helpers

    @discardableResult
    private func chaosPost(_ path: String, body: [String: Any] = [:]) -> [String: Any] {
        guard let url = URL(string: chaosURL + path) else { return [:] }
        var req = URLRequest(url: url)
        req.httpMethod = "POST"
        req.setValue("application/json", forHTTPHeaderField: "Content-Type")
        req.timeoutInterval = 5
        req.httpBody = try? JSONSerialization.data(withJSONObject: body)
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any] = [:]
        URLSession.shared.dataTask(with: req) { data, _, _ in
            if let data, let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                out = obj
            }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 6)
        return out
    }

    private func chaosGet(_ path: String) -> [String: Any] {
        guard let url = URL(string: chaosURL + path) else { return [:] }
        let sem = DispatchSemaphore(value: 0)
        var out: [String: Any] = [:]
        URLSession.shared.dataTask(with: url) { data, _, _ in
            if let data, let obj = try? JSONSerialization.jsonObject(with: data) as? [String: Any] {
                out = obj
            }
            sem.signal()
        }.resume()
        _ = sem.wait(timeout: .now() + 6)
        return out
    }

    private func chaosTotalRequests() -> Int {
        let st = chaosGet("/_chaos/state")
        let stats = st["stats"] as? [String: Any]
        return (stats?["totalRequests"] as? Int) ?? 0
    }

    private func dismissSystemAlertsIfAny() {
        let springboard = XCUIApplication(bundleIdentifier: "com.apple.springboard")
        let alert = springboard.alerts.firstMatch
        if alert.exists {
            for label in ["Allow", "允许", "OK", "好", "Don’t Allow", "不允许", "Not Now", "以后", "Cancel", "取消"] {
                let btn = alert.buttons[label].firstMatch
                if btn.exists && btn.isHittable {
                    btn.tap()
                    return
                }
            }
            if alert.buttons.count > 0 {
                let fallback = alert.buttons.element(boundBy: alert.buttons.count - 1)
                if fallback.exists && fallback.isHittable {
                    fallback.tap()
                }
            }
        }
    }

    private func launchPaired(reset: Bool = false) {
        let reqsBefore = chaosTotalRequests()
        var args: [String] = [
            "-AppleLanguages", "(en)",
            "-AppleLocale", "en_US",
        ]
        if reset {
            args.append("-chaosReset")
        }
        args.append(contentsOf: ["-chaosPairURL", chaosURL, "-chaosPairCode", chaosCode])
        app.launchArguments = args
        if let tsanPrefix = tsanLogPrefix {
            // halt_on_error=0 lets TSan record EVERY unique data race across the entire stress run
            // into host-readable log files without aborting on the first hit.
            app.launchEnvironment["TSAN_OPTIONS"] = "log_path=\(tsanPrefix):halt_on_error=0:second_deadlock_stack=1:history_size=4"
        }
        app.launch()
        // Wait for app foreground & auto-pair completion (generous timeout for TSan instrumentation)
        XCTAssertTrue(app.wait(for: .runningForeground, timeout: 30), "App failed to enter foreground")
        for _ in 0..<30 {
            Thread.sleep(forTimeInterval: 0.5)
            dismissSystemAlertsIfAny()
            if !app.buttons["demoModeButton"].exists && chaosTotalRequests() > reqsBefore + 2 {
                break
            }
        }
        dismissSystemAlertsIfAny()
        XCTAssertFalse(app.buttons["demoModeButton"].exists, "App remained on OnboardingGuideView; auto-pair against chaos-gateway did not complete")
        XCTAssertGreaterThan(chaosTotalRequests(), reqsBefore + 2, "Expected real Multigravity iOS traffic to hit chaos-gateway")
    }

    private func assertAlive(_ context: String) {
        dismissSystemAlertsIfAny()
        XCTAssertEqual(app.state, .runningForeground, "App crashed or exited foreground during: \(context)")
    }

    private func pullToRefresh() {
        let start = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.28))
        let end = app.coordinate(withNormalizedOffset: CGVector(dx: 0.5, dy: 0.78))
        start.press(forDuration: 0.05, thenDragTo: end)
        Thread.sleep(forTimeInterval: 1.0)
    }

    private func tapBackIfPresent() {
        let navBack = app.navigationBars.buttons.element(boundBy: 0)
        if navBack.exists && navBack.isHittable {
            navBack.tap()
            Thread.sleep(forTimeInterval: 0.35)
            return
        }
        // Fallback edge swipe back
        let left = app.coordinate(withNormalizedOffset: CGVector(dx: 0.02, dy: 0.5))
        let right = app.coordinate(withNormalizedOffset: CGVector(dx: 0.85, dy: 0.5))
        left.press(forDuration: 0.05, thenDragTo: right)
        Thread.sleep(forTimeInterval: 0.35)
    }

    // MARK: - Test 1: Baseline + Empty State Resilience

    func test01_BaselineAndEmptyState() {
        markPhase("test01_baseline_launch")
        chaosPost("/_chaos/reset")
        launchPaired(reset: true)
        assertAlive("baseline launch + auto-pair")

        // Open first visible conversation cell/button if present, scroll, and return
        let firstCell = app.cells.firstMatch
        if firstCell.waitForExistence(timeout: 5) && firstCell.isHittable {
            markPhase("test01_baseline_chat")
            firstCell.tap()
            Thread.sleep(forTimeInterval: 1.0)
            app.swipeUp()
            app.swipeDown()
            assertAlive("baseline chat view")
            tapBackIfPresent()
        }

        // Switch to empty_state (0 workspaces, 0 conversations)
        markPhase("test01_empty_state")
        chaosPost("/_chaos/scenario", body: ["scenario": "empty_state", "seed": Int(monkeySeed)])
        pullToRefresh()
        Thread.sleep(forTimeInterval: 1.0)
        app.swipeDown()
        app.swipeUp()
        assertAlive("empty_state survival")
    }

    // MARK: - Test 2: Giant Scale (260 Chats + 110KB Torture Markdown/KaTeX/RTL)

    func test02_GiantScaleAndTorturePayload() {
        markPhase("test02_giant_scale_launch")
        chaosPost("/_chaos/scenario", body: ["scenario": "giant_scale", "seed": Int(monkeySeed)])
        launchPaired(reset: false)
        assertAlive("giant_scale launch")

        // Hammer conversation list scrolling across 260 sessions
        markPhase("test02_giant_scale_list_scroll")
        for _ in 0..<5 {
            app.swipeUp(velocity: .fast)
        }
        for _ in 0..<5 {
            app.swipeDown(velocity: .fast)
        }
        assertAlive("giant_scale list fast scroll")

        // Open the 110KB torture conversation (pinned at top)
        markPhase("test02_giant_scale_torture_open")
        let tortureText = app.staticTexts.containing(NSPredicate(format: "label CONTAINS %@", "110KB Torture")).firstMatch
        if tortureText.waitForExistence(timeout: 4) && tortureText.isHittable {
            tortureText.tap()
        } else if app.cells.firstMatch.exists && app.cells.firstMatch.isHittable {
            app.cells.firstMatch.tap()
        }
        Thread.sleep(forTimeInterval: 2.0)

        // Rapidly scroll the 160-turn / 110KB message stream
        markPhase("test02_giant_scale_torture_scroll")
        for i in 0..<8 {
            if i % 2 == 0 {
                app.swipeDown(velocity: .fast)
            } else {
                app.swipeUp(velocity: .fast)
            }
        }
        assertAlive("giant_scale 110KB torture scroll")

        // Rapid back & re-entry stress
        markPhase("test02_giant_scale_back")
        tapBackIfPresent()
        assertAlive("giant_scale back navigation")

        // Adversarial search input stress if search field is accessible
        let searchField = app.searchFields.firstMatch
        if searchField.exists && searchField.isHittable {
            markPhase("test02_giant_scale_search")
            searchField.tap()
            for q in ["Stress", "<script>alert(1)</script>", "超长中文🚀", ""] {
                searchField.typeText(q)
                Thread.sleep(forTimeInterval: 0.25)
                if let val = searchField.value as? String, !val.isEmpty {
                    let del = String(repeating: XCUIKeyboardKey.delete.rawValue, count: min(val.count, 40))
                    searchField.typeText(del)
                }
            }
            assertAlive("giant_scale adversarial search")
        }
    }

    // MARK: - Test 3: Stream Storm + Network Chaos + Background/Foreground + Rotation

    func test03_StreamStormNetworkChaosAndLifecycle() {
        markPhase("test03_stream_storm_launch")
        chaosPost("/_chaos/scenario", body: ["scenario": "stream_storm", "seed": Int(monkeySeed)])
        launchPaired(reset: false)
        assertAlive("stream_storm launch")

        // Open first conversation during 25Hz delta + out-of-order stream storm and hammer mid-stream switching
        markPhase("test03_stream_storm_switch")
        for idx in 0..<3 {
            let cell = app.cells.element(boundBy: idx)
            if cell.waitForExistence(timeout: 3) && cell.isHittable {
                cell.tap()
                Thread.sleep(forTimeInterval: 1.0)
                // Type a draft text briefly while streaming to exercise RoamingDraftSyncManager + CacheManager concurrently
                let textView = app.textViews.firstMatch
                if textView.exists && textView.isHittable {
                    textView.tap()
                    textView.typeText("tsan-race-probe-\(idx) ")
                }
                assertAlive("stream_storm switch \(idx)")
                if idx < 2 {
                    tapBackIfPresent()
                }
            }
        }
        Thread.sleep(forTimeInterval: 1.5)
        assertAlive("stream_storm active stream")

        // Inject full network chaos (25% 502/503/429, 8% truncated JSON, WS drops)
        markPhase("test03_network_chaos")
        chaosPost("/_chaos/scenario", body: ["scenario": "network_chaos", "seed": Int(monkeySeed)])
        chaosPost("/_chaos/trigger", body: ["action": "drop_all_ws"])
        chaosPost("/_chaos/trigger", body: ["action": "broadcast_draft_conflict", "cascadeId": "chaos-conv-1"])
        chaosPost("/_chaos/trigger", body: ["action": "broadcast_account_switch"])
        Thread.sleep(forTimeInterval: 1.5)
        assertAlive("network_chaos active")

        // Background / foreground cycling (tests RoamingDraftSyncManager background flush + ConnectionManager reconnect)
        markPhase("test03_bg_fg")
        for cycle in 1...3 {
            XCUIDevice.shared.press(.home)
            Thread.sleep(forTimeInterval: 1.2)
            chaosPost("/_chaos/trigger", body: ["action": "drop_all_ws"])
            app.activate()
            XCTAssertTrue(app.wait(for: .runningForeground, timeout: 10), "Failed to resume on cycle \(cycle)")
            Thread.sleep(forTimeInterval: 1.0)
            assertAlive("background/foreground cycle \(cycle)")
        }

        // Orientation churn
        markPhase("test03_orientation_churn")
        XCUIDevice.shared.orientation = .landscapeLeft
        Thread.sleep(forTimeInterval: 0.7)
        app.swipeUp()
        XCUIDevice.shared.orientation = .portrait
        Thread.sleep(forTimeInterval: 0.7)
        assertAlive("orientation churn")
    }

    private struct MonkeyTapCandidate {
        let label: String
        let identifier: String
        let point: CGPoint
    }

    private func collectSafeTapCandidates(
        from root: XCUIElementSnapshot,
        forbiddenWords: [String]
    ) -> (candidates: [MonkeyTapCandidate], forbiddenRects: [CGRect], appFrame: CGRect) {
        let appFrame = root.frame
        guard appFrame.width > 1 && appFrame.height > 1 else {
            return ([], [], appFrame)
        }
        let maxTapY = max(300.0, appFrame.height - 30.0)
        var rawCandidates: [MonkeyTapCandidate] = []
        var forbiddenRects: [CGRect] = []

        var visited = 0
        let maxVisited = 50_000
        let maxForbiddenHeight = max(120.0, appFrame.height * 0.45)

        @discardableResult
        func walk(_ node: XCUIElementSnapshot, depth: Int) -> Bool {
            guard visited < maxVisited, depth < 64 else { return false }
            visited += 1
            let type = node.elementType
            let textCombined = "\(node.label) \(node.title) \(node.identifier)".lowercased()
            let directForbidden = forbiddenWords.contains(where: { textCombined.contains($0) })
            var childForbidden = false
            for child in node.children {
                if walk(child, depth: depth + 1) {
                    childForbidden = true
                }
            }
            let isForbidden = directForbidden || childForbidden
            let frame = node.frame
            let validRect = frame.width >= 8 && frame.height >= 8 && !frame.isEmpty && frame.height <= maxForbiddenHeight
            if validRect && (directForbidden || (childForbidden && (type == .button || type == .cell))) {
                forbiddenRects.append(frame.insetBy(dx: -8, dy: -8))
            }
            if !isForbidden && (type == .button || type == .cell) && node.isEnabled {
                if frame.width >= 16 && frame.height >= 16
                    && frame.midX > 8 && frame.midX < appFrame.width - 8
                    && frame.midY > 44 && frame.midY < maxTapY {
                    let displayLabel = !node.label.isEmpty ? node.label : node.title
                    rawCandidates.append(
                        MonkeyTapCandidate(
                            label: displayLabel,
                            identifier: node.identifier,
                            point: CGPoint(x: frame.midX, y: frame.midY)
                        )
                    )
                }
            }
            // Do not let a forbidden row cell taint ancestor list containers or sibling rows.
            if type == .cell {
                return false
            }
            return isForbidden
        }
        walk(root, depth: 0)

        let safe = rawCandidates.filter { cand in
            !forbiddenRects.contains(where: { $0.contains(cand.point) })
        }
        if safe.count <= 24 {
            return (safe, forbiddenRects, appFrame)
        }
        // Keep both top-of-tree navigation controls and front-most modal sheet controls
        let head = Array(safe.prefix(12))
        let tail = Array(safe.suffix(12))
        return (head + tail, forbiddenRects, appFrame)
    }

    private func appendMonkeyTrace(_ line: String) {
        activeMonkeyTraceLines.append(line)
        try? activeMonkeyTraceLines.joined(separator: "\n").write(toFile: traceFilePath, atomically: true, encoding: .utf8)
    }

    private func ensureAppForeground() {
        if app.state != .runningForeground {
            app.activate()
            _ = app.wait(for: .runningForeground, timeout: 6)
        }
    }

    // MARK: - Test 4: Deterministic Seeded UI Monkey

    func test04_DeterministicSeedMonkey() {
        markPhase("test04_monkey_launch")
        chaosPost("/_chaos/scenario", body: ["scenario": "search_torture", "seed": Int(monkeySeed)])
        launchPaired(reset: false)
        assertAlive("monkey launch")

        var prng = XorShift64(seed: monkeySeed == 0 ? 42 : monkeySeed)
        activeMonkeyTraceLines = ["seed=\(monkeySeed) steps=\(monkeySteps)"]
        try? activeMonkeyTraceLines.joined(separator: "\n").write(toFile: traceFilePath, atomically: true, encoding: .utf8)
        let forbiddenWords = [
            "mgy_destructive_",
            "mgy_external_link_",
            "unpair", "解绑", "取消配对", "解除设备配对", "解除配对", "移除网关", "移除此主机",
            "remove gateway", "remove this host", "nyahganding",
            "删除", "delete", "logout", "退出", "清除所有", "清空本地缓存", "clear all", "clear cache",
            "重置", "体验演示", "demo",
            "github", "app store", "telegram", "评分", "rate on", "源代码", "source code",
            "浏览器打开", "open in browser", "社区与反馈", "community", "privacy.md"
        ]

        for step in 1...monkeySteps {
            markPhase("test04_monkey_step\(step)")
            dismissSystemAlertsIfAny()
            ensureAppForeground()
            assertAlive("monkey pre-step \(step)")

            let roll = prng.nextUnit()
            if roll < 0.48 {
                // Capture the accessibility hierarchy ONCE per step in memory instead of
                // triggering 35-60 separate XPC full-tree snapshots via per-element queries.
                var tapped = false
                if let rootSnap = try? app.snapshot() {
                    let scan = collectSafeTapCandidates(from: rootSnap, forbiddenWords: forbiddenWords)
                    if !scan.candidates.isEmpty && scan.appFrame.width > 1 && scan.appFrame.height > 1 {
                        let pick = scan.candidates[Int(prng.next() % UInt64(scan.candidates.count))]
                        let nx = min(max(Double(pick.point.x / scan.appFrame.width), 0.02), 0.98)
                        let ny = min(max(Double(pick.point.y / scan.appFrame.height), 0.06), 0.96)
                        ensureAppForeground()
                        appendMonkeyTrace("step \(step): tap(\(pick.label.prefix(32)) | id=\(pick.identifier))")
                        app.coordinate(withNormalizedOffset: CGVector(dx: nx, dy: ny)).tap()
                        tapped = true
                    } else if scan.appFrame.width > 1 && scan.appFrame.height > 1 {
                        for _ in 0..<5 {
                            let x = 0.15 + prng.nextUnit() * 0.70
                            let y = 0.20 + prng.nextUnit() * 0.65
                            let pt = CGPoint(x: x * Double(scan.appFrame.width), y: y * Double(scan.appFrame.height))
                            if !scan.forbiddenRects.contains(where: { $0.contains(pt) }) {
                                ensureAppForeground()
                                appendMonkeyTrace(String(format: "step %d: coordTap(%.2f, %.2f)", step, x, y))
                                app.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)).tap()
                                tapped = true
                                break
                            }
                        }
                    }
                }
                if !tapped {
                    let x = 0.15 + prng.nextUnit() * 0.70
                    let y = 0.20 + prng.nextUnit() * 0.65
                    ensureAppForeground()
                    appendMonkeyTrace(String(format: "step %d: coordTap(%.2f, %.2f)", step, x, y))
                    app.coordinate(withNormalizedOffset: CGVector(dx: x, dy: y)).tap()
                }
                // Recover immediately if any unannotated external URL opened Safari asynchronously.
                ensureAppForeground()
            } else if roll < 0.72 {
                // Fast vertical swipe
                ensureAppForeground()
                if prng.next() % 2 == 0 {
                    appendMonkeyTrace("step \(step): swipeUp")
                    app.swipeUp(velocity: .fast)
                } else {
                    appendMonkeyTrace("step \(step): swipeDown")
                    app.swipeDown(velocity: .fast)
                }
            } else if roll < 0.84 {
                // Back navigation
                ensureAppForeground()
                appendMonkeyTrace("step \(step): back")
                tapBackIfPresent()
            } else if roll < 0.92 {
                // Inject live backend chaos event mid-exploration
                let action = (prng.next() % 2 == 0) ? "drop_all_ws" : "broadcast_changed"
                appendMonkeyTrace("step \(step): chaos(\(action))")
                chaosPost("/_chaos/trigger", body: ["action": action])
            } else {
                // Quick background/resume or orientation flip
                if prng.next() % 2 == 0 {
                    appendMonkeyTrace("step \(step): bg_fg")
                    XCUIDevice.shared.press(.home)
                    Thread.sleep(forTimeInterval: 0.6)
                    app.activate()
                    _ = app.wait(for: .runningForeground, timeout: 8)
                } else {
                    let nextOri: UIDeviceOrientation = (XCUIDevice.shared.orientation == .portrait) ? .landscapeLeft : .portrait
                    appendMonkeyTrace("step \(step): rotate(\(nextOri.rawValue))")
                    XCUIDevice.shared.orientation = nextOri
                }
            }

            if step % 15 == 0 {
                assertAlive("monkey checkpoint \(step)")
                XCTAssertFalse(
                    app.buttons["demoModeButton"].exists,
                    "Monkey accidentally navigated back to OnboardingGuideView (unpaired) by step \(step)"
                )
            }
        }

        try? activeMonkeyTraceLines.joined(separator: "\n").write(toFile: traceFilePath, atomically: true, encoding: .utf8)
        assertAlive("monkey final")
        XCTAssertFalse(
            app.buttons["demoModeButton"].exists,
            "Monkey ended on OnboardingGuideView (unexpected unpair during exploration)"
        )
        settleAfterMonkey()
    }

    /// Post-monkey cooldown matching Android's `post_monkey_settled` phase:
    /// uses ONE in-memory `app.snapshot()` (avoiding sequential XPC accessibility queries that churn
    /// ~200MB of temporary accessibility buffers on 110KB chats) to leave any heavy conversation
    /// BEFORE restoring portrait, then waits 5s so `settledEndMB` reflects sustained retention.
    private func settleAfterMonkey() {
        markPhase("test04_settle")
        dismissSystemAlertsIfAny()
        ensureAppForeground()

        let isPad = UIDevice.current.userInterfaceIdiom == .pad

        // Inspect a single snapshot to locate modal dismiss controls or a lightweight sidebar row
        // without hammering UIKit Accessibility with 10+ separate full-tree queries.
        func findTapPoint(
            in root: XCUIElementSnapshot,
            matching predicate: (XCUIElementSnapshot) -> Bool
        ) -> CGVector? {
            let appFrame = root.frame
            guard appFrame.width > 1 && appFrame.height > 1 else { return nil }
            var stack: [XCUIElementSnapshot] = [root]
            var visited = 0
            while let node = stack.popLast(), visited < 50_000 {
                visited += 1
                let f = node.frame
                if node.isEnabled && f.width >= 16 && f.height >= 16
                    && f.midX > 8 && f.midX < appFrame.width - 8
                    && f.midY > 24 && f.midY < appFrame.height - 16
                    && predicate(node) {
                    return CGVector(
                        dx: min(max(Double(f.midX / appFrame.width), 0.02), 0.98),
                        dy: min(max(Double(f.midY / appFrame.height), 0.04), 0.96)
                    )
                }
                for child in node.children.reversed() {
                    stack.append(child)
                }
            }
            return nil
        }

        var currentSnap = try? app.snapshot()
        if let snap = currentSnap {
            // 1. Dismiss an open modal sheet if present.
            if let dismissVec = findTapPoint(in: snap, matching: { node in
                let lbl = node.label.lowercased()
                return node.elementType == .button && (lbl == "done" || lbl == "close" || lbl == "完成" || lbl == "关闭")
            }) {
                app.coordinate(withNormalizedOffset: dismissVec).tap()
                Thread.sleep(forTimeInterval: 0.4)
                currentSnap = try? app.snapshot()
            } else if findTapPoint(in: snap, matching: { $0.label == "Sheet Grabber" }) != nil {
                app.swipeDown(velocity: .fast)
                Thread.sleep(forTimeInterval: 0.4)
                currentSnap = try? app.snapshot()
            }
        }

        // 2. Leave any heavy conversation (e.g. 110KB Torture opened on step 49/50) BEFORE rotating
        //    so ChatView unmounts cleanly and portrait rotation never re-layouts a 110KB bubble.
        if isPad {
            let isLightRow: (XCUIElementSnapshot) -> Bool = { node in
                guard node.elementType == .button || node.elementType == .cell else { return false }
                let text = "\(node.label) \(node.title)"
                return text.contains("Stress Session") && !text.contains("110KB Torture")
            }
            var switched = false
            if let snap = currentSnap {
                if let rowVec = findTapPoint(in: snap, matching: isLightRow) {
                    app.coordinate(withNormalizedOffset: rowVec).tap()
                    switched = true
                } else if let expandVec = findTapPoint(in: snap, matching: { node in
                    guard node.elementType == .button && node.identifier == "sidebar.leading" else { return false }
                    let lbl = node.label.lowercased()
                    return lbl.contains("show") || lbl.contains("expand") || lbl.contains("展开") || lbl.contains("显示")
                }) {
                    app.coordinate(withNormalizedOffset: expandVec).tap()
                    Thread.sleep(forTimeInterval: 0.5)
                    if let snap2 = try? app.snapshot(),
                       let rowVec = findTapPoint(in: snap2, matching: isLightRow) {
                        app.coordinate(withNormalizedOffset: rowVec).tap()
                        switched = true
                    }
                }
            }
            if switched {
                Thread.sleep(forTimeInterval: 0.8)
            }
        } else {
            for _ in 0..<2 {
                let navBack = app.navigationBars.buttons.element(boundBy: 0)
                guard navBack.exists && navBack.isHittable else { break }
                let label = "\(navBack.label) \(navBack.identifier)".lowercased()
                if label.contains("settings") || label.contains("gear") || label.contains("设置")
                    || label.contains("new") || label.contains("plus") || label.contains("新建") {
                    break
                }
                navBack.tap()
                Thread.sleep(forTimeInterval: 0.5)
            }
        }

        // 3. Restore portrait AFTER leaving heavy chats.
        if XCUIDevice.shared.orientation != .portrait {
            XCUIDevice.shared.orientation = .portrait
            Thread.sleep(forTimeInterval: 0.8)
        }

        // 4. Cooldown window (> ChatSessionStore 250ms grace + CoreAnimation/autorelease reclaim)
        //    with zero extra accessibility tree queries so settledEndMB reflects steady-state RSS.
        Thread.sleep(forTimeInterval: 5.0)
        dismissSystemAlertsIfAny()
        ensureAppForeground()
        XCTAssertEqual(app.state, .runningForeground, "App crashed or exited foreground during: monkey settled")
    }
}

private struct XorShift64 {
    var state: UInt64
    init(seed: UInt64) {
        self.state = seed == 0 ? 0x9E3779B97F4A7C15 : seed
    }
    mutating func next() -> UInt64 {
        var x = state
        x ^= x << 13
        x ^= x >> 7
        x ^= x << 17
        state = x
        return x
    }
    mutating func nextUnit() -> Double {
        Double(next() & 0xFFFF_FFFF) / Double(UInt32.max)
    }
}
