// From the repo root:
// swiftc ios/Multigravity/Services/DictationPunctuationEngine.swift ios/Tests/DictationPunctuationTests.swift -o /tmp/dictation-punctuation-tests && /tmp/dictation-punctuation-tests

import Foundation

private func assertEq(_ actual: String?, _ expected: String?, _ msg: String = "", line: Int = #line) {
    if actual != expected {
        fputs("FAIL line \(line): \(msg)\n  actual:   \(String(describing: actual))\n  expected: \(String(describing: expected))\n", stderr)
        exit(1)
    }
}

@main
enum DictationPunctuationTests {
    static func main() {
        // 1. Default mode (keepTrailingPunctuation = false): strip trailing marks, preserve internal punctuation.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            assertEq(a.applyFinal("帮我看一下这个报错，然后修一下。", keepTrailingPunctuation: false), "帮我看一下这个报错，然后修一下", "strip Chinese period, keep internal comma")
            assertEq(a.currentDisplayText(keepTrailingPunctuation: false), "帮我看一下这个报错，然后修一下")
        }

        // 2. Keep mode (keepTrailingPunctuation = true): preserve trailing punctuation.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            assertEq(a.applyFinal("帮我看一下这个报错。", keepTrailingPunctuation: true), "帮我看一下这个报错。", "keep trailing period when enabled")
        }

        // 3. Same-session multi-segment (VAD pause): restore original `?` when continuing, strip new tail.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            assertEq(a.applyFinal("这个末尾怎么要加标点？", keepTrailingPunctuation: false), "这个末尾怎么要加标点", "first segment stripped")
            assertEq(a.applyFinal("能不能默认关掉。", keepTrailingPunctuation: false), "这个末尾怎么要加标点？能不能默认关掉", "first segment `?` preserved when second segment arrives")
        }

        // 4. Cross-session continuation after previous turn stripped `?`: exact `?` restored!
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            let first = a.applyFinal("为什么这里有标点？", keepTrailingPunctuation: false)
            assertEq(first, "为什么这里有标点")

            // User releases mic, then holds mic again to continue speaking.
            a.beginSession(initialText: first ?? "")
            assertEq(a.currentDisplayText(keepTrailingPunctuation: false), "为什么这里有标点", "do not mutate draft before new speech arrives")
            let interim = a.applyInterim("能不能加个开关", keepTrailingPunctuation: false)
            assertEq(interim, "为什么这里有标点？能不能加个开关", "interim preview restores `?`")
            let second = a.applyFinal("能不能加个开关。", keepTrailingPunctuation: false)
            assertEq(second, "为什么这里有标点？能不能加个开关", "final restores `?` and strips new tail `。`")
        }

        // 5. Continuation onto manually typed Chinese text without punctuation -> auto insert `。`.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "帮我检查一下日志")
            let out = a.applyFinal("顺便把缓存清掉。", keepTrailingPunctuation: false)
            assertEq(out, "帮我检查一下日志。顺便把缓存清掉", "auto add Chinese period onto unpunctuated draft")
        }

        // 6. Continuation onto manually typed mixed CN+EN text ending with English word -> auto insert `。`.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "看看 MGY")
            let out = a.applyFinal("为什么末尾有标点。", keepTrailingPunctuation: false)
            assertEq(out, "看看 MGY。为什么末尾有标点", "mixed CN+EN gets Chinese period")
        }

        // 7. Continuation onto pure English text without punctuation -> auto insert `. `.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "Check the server logs")
            let out = a.applyFinal("and restart it.", keepTrailingPunctuation: false)
            assertEq(out, "Check the server logs. and restart it", "pure English gets `. ` and strips tail `.`")
        }

        // 8. Continuation when keepTrailingPunctuation = true onto unpunctuated draft still inserts punctuation!
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "先检查配置")
            let out = a.applyFinal("然后再重启。", keepTrailingPunctuation: true)
            assertEq(out, "先检查配置。然后再重启。", "keep=true still adds missing separator punctuation")
        }

        // 9. Existing punctuation at end of draft must NOT be duplicated.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "先检查配置。")
            let out = a.applyFinal("然后再重启。", keepTrailingPunctuation: false)
            assertEq(out, "先检查配置。然后再重启", "no duplicate period")
        }

        // 10. Incoming text starting with punctuation must NOT double-punctuate.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "先检查配置")
            let out = a.applyFinal("，然后再重启。", keepTrailingPunctuation: false)
            assertEq(out, "先检查配置，然后再重启", "incoming leading comma avoids double punctuation")
        }

        // 11. Preserve ellipsis, filenames, slash commands, and explicit trailing whitespace/newline.
        do {
            assertEq(DictationPunctuation.stripTrailingPunctuation("等等...").body, "等等...", "preserve ASCII ellipsis")
            assertEq(DictationPunctuation.stripTrailingPunctuation("帮我看一下 main.go.").body, "帮我看一下 main.go", "strip trailing period only, keep filename dot")
            assertEq(DictationPunctuation.joinSegments(base: "/plan", append: "帮我重构这个模块"), "/plan 帮我重构这个模块", "slash command uses space")
            assertEq(DictationPunctuation.joinSegments(base: "第一行\n", append: "第二行"), "第一行\n第二行", "preserve newline boundary")
            assertEq(DictationPunctuation.joinSegments(base: "hello ", append: "world"), "hello world", "preserve trailing space boundary")
        }

        // 12. Cancel restores original draft cleanly without losing previous stripped-punctuation memory.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            let first = a.applyFinal("这样对吗？", keepTrailingPunctuation: false)
            assertEq(first, "这样对吗")

            a.beginSession(initialText: first ?? "")
            _ = a.applyInterim("误触", keepTrailingPunctuation: false)
            let restored = a.cancelSession()
            assertEq(restored, "这样对吗", "cancel restores draft")

            // Retry after cancel still remembers `?`!
            a.beginSession(initialText: restored)
            let retried = a.applyFinal("再确认一下。", keepTrailingPunctuation: false)
            assertEq(retried, "这样对吗？再确认一下", "memory survives cancel")
        }

        // 13. Isolated punctuation noise on empty input is ignored in default mode.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            assertEq(a.applyFinal("。", keepTrailingPunctuation: false), nil, "ignore lone punctuation on empty draft")
            precondition(!a.recognizedNewSpeech, "lone punctuation should not mark recognizedNewSpeech")
        }

        // 14. Live preview split distinguishes committed prefix and active interim tail accurately.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            precondition(a.livePreviewParts(keepTrailingPunctuation: false).isEmpty, "empty before speech")

            _ = a.applyInterim("正在说第一句。", keepTrailingPunctuation: false)
            let p1 = a.livePreviewParts(keepTrailingPunctuation: false)
            assertEq(p1.committed, "", "first clause interim has empty committed")
            assertEq(p1.interim, "正在说第一句", "first clause interim strips trailing period")

            _ = a.applyFinal("说完了第一句。", keepTrailingPunctuation: false)
            let p2 = a.livePreviewParts(keepTrailingPunctuation: false)
            assertEq(p2.committed, "说完了第一句", "settled clause moves to committed")
            assertEq(p2.interim, "", "no interim after final")

            _ = a.applyInterim("继续第二句。", keepTrailingPunctuation: false)
            let p3 = a.livePreviewParts(keepTrailingPunctuation: false)
            assertEq(p3.committed, "说完了第一句。", "committed keeps internal separator period")
            assertEq(p3.interim, "继续第二句", "active tail stays in interim")
            assertEq(p3.fullText, a.currentDisplayText(keepTrailingPunctuation: false), "split always sums to full display text")
        }

        // 15. End-of-utterance LLM refine replace preserves pre-session draft + restored `?` and respects trailing punctuation policy.
        do {
            var a = DictationTranscriptAssembler()
            a.beginSession(initialText: "")
            let first = a.applyFinal("这样对吗？", keepTrailingPunctuation: false)
            assertEq(first, "这样对吗")

            a.beginSession(initialText: first ?? "")
            _ = a.applyFinal("嗯那个帮我改一下。", keepTrailingPunctuation: false)
            let replaced = a.applyReplace("帮我改一下。", keepTrailingPunctuation: false)
            assertEq(replaced, "这样对吗？帮我改一下", "replace keeps pre-session restored `?` and strips trailing `。`")
            let p = a.livePreviewParts(keepTrailingPunctuation: false)
            assertEq(p.committed, "这样对吗？帮我改一下")
            assertEq(p.interim, "")

            let replacedKeep = a.applyReplace("帮我改一下。", keepTrailingPunctuation: true)
            assertEq(replacedKeep, "这样对吗？帮我改一下。", "replace keeps trailing `。` when keepTrailingPunctuation = true")
        }

        print("DictationPunctuationTests: ALL 15 GROUPS PASSED")
    }
}
