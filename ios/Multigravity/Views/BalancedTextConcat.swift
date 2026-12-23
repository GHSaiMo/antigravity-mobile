import SwiftUI

/// Concatenates an arbitrary sequence of SwiftUI `Text` segments using a balanced
/// binary reduction tree (`O(log N)` depth instead of `O(N)` left-skewed recursion).
///
/// Why this exists:
/// Linearly folding `combined = combined + segment` builds an `N`-deep left-skewed
/// `ConcatenatedTextStorage` chain. During layout, `SwiftUICore` resolves that chain
/// recursively (~1.6 KB stack per level on arm64e), exhausting iOS's 1 MB main-thread
/// stack guard around ~640 concatenations (`EXC_BAD_ACCESS` / `SIGSEGV`).
/// Even linear `Text("\(combined)\(segment)")` still builds an `O(N)` recursive chain.
/// Pairwise balanced reduction bounds recursion depth to `ceil(log2(N))` (<= 20 levels
/// even for 1,000,000 segments) while preserving exact left-to-right order and all
/// `TextAttribute` / `TextRenderer` / `Image` / `baselineOffset` semantics.
public enum BalancedTextConcat {
    /// Generic pairwise balanced reducer preserving left-to-right order.
    /// Exposed for deterministic tree-depth and ordering regression tests.
    public static func balancedReduce<T>(
        _ elements: [T],
        combine: (T, T) -> T
    ) -> T? {
        guard !elements.isEmpty else { return nil }
        if elements.count == 1 { return elements[0] }

        var level = elements
        while level.count > 1 {
            var next: [T] = []
            next.reserveCapacity((level.count + 1) / 2)
            var i = 0
            while i < level.count {
                if i + 1 < level.count {
                    next.append(combine(level[i], level[i + 1]))
                } else {
                    next.append(level[i])
                }
                i += 2
            }
            level = next
        }
        return level[0]
    }

    /// Joins `Text` segments in left-to-right order with `O(log N)` storage tree depth.
    public static func join(_ segments: [Text]) -> Text {
        balancedReduce(segments, combine: +) ?? Text("")
    }
}
