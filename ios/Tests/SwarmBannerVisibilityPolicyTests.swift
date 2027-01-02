import Foundation

@main
struct SwarmBannerVisibilityPolicyTests {
    static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    static func main() {
        let idle11 = SwarmBannerActivitySnapshot(active: true, workingCount: 0, attentionCount: 0, latestSeq: 11)
        let active11 = SwarmBannerActivitySnapshot(active: true, workingCount: 2, attentionCount: 0, latestSeq: 11)
        let attention11 = SwarmBannerActivitySnapshot(active: true, workingCount: 0, attentionCount: 1, latestSeq: 11)
        let idle12 = SwarmBannerActivitySnapshot(active: true, workingCount: 0, attentionCount: 0, latestSeq: 12)

        // 1. Idle banner is NEVER auto-hidden without explicit user dismissal
        assertTrue(idle11.isIdle && !idle11.isLive, "idle11 predicates")
        assertTrue(!SwarmBannerVisibilityPolicy.isHidden(record: nil, snapshot: idle11), "idle banner visible by default")

        // 2. Manual dismiss on idle stays hidden while still idle & seq unchanged
        let idleRec = SwarmBannerVisibilityPolicy.makeHideRecord(for: idle11, now: 100)
        assertTrue(idleRec.allowAutoWakeOnActive, "idle dismiss allows auto-wake")
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(record: idleRec, snapshot: idle11), "stays hidden when idle at same seq")

        // 3. Auto-resurfaces on new active worker, attention, or seq increment
        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(record: idleRec, snapshot: active11), "auto-wakes when workingCount > 0")
        assertTrue(!SwarmBannerVisibilityPolicy.isHidden(record: idleRec, snapshot: active11), "not hidden when active resumes")
        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(record: idleRec, snapshot: attention11), "auto-wakes when attentionCount > 0")
        assertTrue(SwarmBannerVisibilityPolicy.shouldAutoWake(record: idleRec, snapshot: idle12), "auto-wakes when latestSeq increases")

        // 4. Explicit manual hide while active stays hidden until user explicitly re-shows
        let activeRec = SwarmBannerVisibilityPolicy.makeHideRecord(for: active11, now: 200)
        assertTrue(!activeRec.allowAutoWakeOnActive, "active manual hide does not fight user")
        assertTrue(!SwarmBannerVisibilityPolicy.shouldAutoWake(record: activeRec, snapshot: active11), "does not auto-wake immediately")
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(record: activeRec, snapshot: active11), "stays hidden while active")
        assertTrue(SwarmBannerVisibilityPolicy.isHidden(record: activeRec, snapshot: idle12), "stays hidden until user re-opens")

        // 5. LRU pruning keeps newest entries
        var big: [String: SwarmBannerHideRecord] = [:]
        for i in 0..<140 {
            big["c-\(i)"] = SwarmBannerHideRecord(hiddenAtSeq: i, allowAutoWakeOnActive: true, updatedAt: Double(i))
        }
        let pruned = SwarmBannerVisibilityPolicy.pruned(big, limit: 128)
        assertTrue(pruned.count == 128, "pruned to 128 entries")
        assertTrue(pruned["c-139"] != nil && pruned["c-0"] == nil, "keeps newest entries")

        // 6. Store persistence round-trip & auto-wake cleanup
        let suite = "com.antigravity.test.swarm_vis.\(UUID().uuidString)"
        let ud = UserDefaults(suiteName: suite)!
        defer { ud.removePersistentDomain(forName: suite) }

        let store1 = SwarmBannerVisibilityStore(defaults: ud, storageKey: "k")
        store1.hide(cascadeId: "c1", snapshot: idle11, now: 500)
        assertTrue(store1.peekHidden(cascadeId: "c1", snapshot: idle11), "hidden after dismiss")

        let store2 = SwarmBannerVisibilityStore(defaults: ud, storageKey: "k")
        assertTrue(store2.peekHidden(cascadeId: "c1", snapshot: idle11), "persisted across reload")
        assertTrue(!store2.peekHidden(cascadeId: "c1", snapshot: active11), "auto-wakes on live snapshot")
        assertTrue(store2.clearIfAutoWoken(cascadeId: "c1", snapshot: active11), "clears stored record on auto-wake")
        assertTrue(!store2.peekHidden(cascadeId: "c1", snapshot: idle11), "remains visible after auto-wake clears record")

        store2.hide(cascadeId: "c1", snapshot: idle11, now: 600)
        store2.show(cascadeId: "c1")
        assertTrue(!store2.peekHidden(cascadeId: "c1", snapshot: idle11), "explicit show restores banner")

        print("SwarmBannerVisibilityPolicyTests passed (6/6)")
    }
}
