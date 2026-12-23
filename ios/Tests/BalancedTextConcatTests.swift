// Run with:
// swiftc -parse-as-library ios/Multigravity/Views/BalancedTextConcat.swift ios/Tests/BalancedTextConcatTests.swift -o /tmp/balanced-text-concat-tests && /tmp/balanced-text-concat-tests && rm -f /tmp/balanced-text-concat-tests

import Foundation
import SwiftUI
#if canImport(AppKit)
import AppKit
#endif

private func assertEqual<T: Equatable>(_ actual: T, _ expected: T, _ message: String, line: UInt = #line) {
    if actual != expected {
        fputs("FAIL (line \(line)): \(message)\n  actual:   \(actual)\n  expected: \(expected)\n", stderr)
        exit(1)
    }
}

private func assertTrue(_ cond: Bool, _ message: String, line: UInt = #line) {
    if !cond {
        fputs("FAIL (line \(line)): \(message)\n", stderr)
        exit(1)
    }
}

private indirect enum TraceTree {
    case leaf(Int)
    case node(TraceTree, TraceTree)

    var depth: Int {
        switch self {
        case .leaf:
            return 0
        case .node(let lhs, let rhs):
            return 1 + max(lhs.depth, rhs.depth)
        }
    }

    func collectLeaves(into out: inout [Int]) {
        switch self {
        case .leaf(let value):
            out.append(value)
        case .node(let lhs, let rhs):
            lhs.collectLeaves(into: &out)
            rhs.collectLeaves(into: &out)
        }
    }
}

#if canImport(AppKit)
@available(macOS 15.0, *)
private struct TestCodePillAttribute: TextAttribute {
    let spanID: Int
}

@available(macOS 15.0, *)
private struct TestCodePillRenderer: TextRenderer {
    func draw(layout: Text.Layout, in ctx: inout GraphicsContext) {
        for line in layout {
            ctx.draw(line)
        }
    }
}
#endif

@main
enum BalancedTextConcatTests {
    @MainActor
    static func main() {
        testEmptyAndSingleElement()
        testOrderAndLogarithmicDepthAcrossSizes()
        testSwiftUITextJoinDoesNotOverflowDeepSegments()
        print("BalancedTextConcatTests passed")
    }

    static func testEmptyAndSingleElement() {
        let emptyResult: TraceTree? = BalancedTextConcat.balancedReduce([]) { .node($0, $1) }
        assertTrue(emptyResult == nil, "empty input must return nil")

        var combineCalls = 0
        let singleResult = BalancedTextConcat.balancedReduce([TraceTree.leaf(42)]) { lhs, rhs in
            combineCalls += 1
            return .node(lhs, rhs)
        }
        assertEqual(combineCalls, 0, "single element must not invoke combine")
        if case .leaf(let v)? = singleResult {
            assertEqual(v, 42, "single element preserved")
        } else {
            fputs("FAIL: expected single leaf(42)\n", stderr)
            exit(1)
        }

        _ = BalancedTextConcat.join([])
        _ = BalancedTextConcat.join([Text("solo")])
    }

    static func testOrderAndLogarithmicDepthAcrossSizes() {
        // Includes exact powers of 2, odd counts, the ~640 iOS 1 MB stack cliff, and 10k stress size.
        let sizes = [2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 160, 640, 2000, 10_000]
        for n in sizes {
            let leaves = (0..<n).map { TraceTree.leaf($0) }
            var combineCount = 0
            guard let root = BalancedTextConcat.balancedReduce(leaves, combine: { lhs, rhs in
                combineCount += 1
                return .node(lhs, rhs)
            }) else {
                fputs("FAIL: nil root for n=\(n)\n", stderr)
                exit(1)
            }

            assertEqual(combineCount, n - 1, "combine count must be n-1 for n=\(n)")

            let expectedDepth = Int(ceil(log2(Double(n))))
            assertEqual(root.depth, expectedDepth, "tree depth must be ceil(log2(\(n))) == \(expectedDepth)")

            var flattened: [Int] = []
            flattened.reserveCapacity(n)
            root.collectLeaves(into: &flattened)
            assertEqual(flattened, Array(0..<n), "left-to-right order must be preserved for n=\(n)")
        }
    }

    @MainActor
    static func testSwiftUITextJoinDoesNotOverflowDeepSegments() {
        #if canImport(AppKit)
        // 6,500 Text segments would deterministically crash even macOS's 8 MB main-thread stack
        // (~5,115 linear `+` limit) and is >10x iOS's 1 MB stack cliff (~642 linear `+` limit).
        // Skip only if a headless CI runner lacks a graphics context for ImageRenderer.
        if ProcessInfo.processInfo.environment["CI"] != nil {
            let segments = (0..<6500).map { Text("tok_\($0) ") }
            _ = BalancedTextConcat.join(segments)
            return
        }

        _ = NSApplication.shared
        var segments: [Text] = []
        segments.reserveCapacity(6500)
        for i in 0..<3250 {
            var plain = AttributedString("word ")
            var spacer = AttributedString(" ")
            spacer.font = .system(size: 5, design: .monospaced)
            plain.append(spacer)
            segments.append(Text(plain))

            if #available(macOS 15.0, *) {
                segments.append(
                    Text(AttributedString("code_\(i)"))
                        .customAttribute(TestCodePillAttribute(spanID: i + 1))
                )
            } else {
                segments.append(Text(AttributedString("code_\(i)")))
            }
        }

        let joined = BalancedTextConcat.join(segments)
        let content: AnyView
        if #available(macOS 15.0, *) {
            content = AnyView(joined.textRenderer(TestCodePillRenderer()).frame(width: 380))
        } else {
            content = AnyView(joined.frame(width: 380))
        }
        let renderer = ImageRenderer(content: content)
        let cgImage = renderer.cgImage
        assertTrue(cgImage != nil, "ImageRenderer must render 6,500 balanced Text segments without stack overflow")
        #endif
    }
}
