import Foundation

@main
struct HomeBottomBarPolicyTests {
    private static func assertTrue(_ cond: Bool, _ msg: String) {
        if !cond {
            fputs("FAIL: \(msg)\n", stderr)
            exit(1)
        }
    }

    private static func assertEqual<T: Equatable>(_ a: T, _ b: T, _ msg: String) {
        if a != b {
            fputs("FAIL: \(msg) (got=\(a), want=\(b))\n", stderr)
            exit(1)
        }
    }

    static func main() {
        let feishu = HomeBottomPluginTarget(
            id: "mcp:feishu_triage:open_board",
            kind: .mcpAppGlobal,
            pluginId: "feishu-triage",
            serverName: "feishu_triage",
            toolName: "open_board",
            resourceUri: "ui://feishu/board.html",
            title: "飞书分诊台",
            symbolName: "tray.full"
        )
        let tasks = HomeBottomPluginTarget(
            id: "mcp:tasks_tasks:open_tasks",
            kind: .mcpAppGlobal,
            pluginId: "tasks",
            serverName: "tasks_tasks",
            toolName: "open_tasks",
            resourceUri: "ui://tasks/app.html",
            title: "Tasks",
            symbolName: "checklist",
            hasAuxPaneEntrypoint: true
        )

        // 1. Default classic layout: Left=homeMenu, Center=searchBar, Right=none -> hasAnySearch=true
        let def = HomeBottomBarSlots()
        assertEqual(def.left, .homeMenu, "default left")
        assertEqual(def.center, .searchBar, "default center")
        assertEqual(def.effectiveRight, .none, "default right")
        assertTrue(def.hasAnySearch, "default has search")

        // 2. Left OFF locks Right OFF and exposes only [.none] in rightOptions
        let leftOff = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(left: .none, center: .newChat, right: .compactSearch)
        )
        assertEqual(leftOff.right, .none, "left off forces right off")
        assertEqual(leftOff.effectiveRight, .none, "effectiveRight none when left off")
        assertTrue(!leftOff.hasAnySearch, "pure newChat has no bottom search -> triggers top-right search")
        assertEqual(
            HomeBottomBarPolicy.rightOptions(center: .newChat, left: .none),
            [.none],
            "rightOptions locked when left is none"
        )

        // 3. Singleton deduplication: switching Left to match Right resets Right to .none
        let dupSingleton = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(left: .archived, center: .newChat, right: .archived)
        )
        assertEqual(dupSingleton.right, .none, "duplicate singleton archived resets right to none")
        assertTrue(
            !HomeBottomBarPolicy.rightOptions(center: .newChat, left: .skills).contains(.skills),
            "rightOptions excludes active singleton left (.skills)"
        )

        // 4. Dual customPlugin ALLOWED when bound to DIFFERENT global entrypoints
        let dualDistinct = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left: .customPlugin,
                center: .searchBar,
                right: .customPlugin,
                leftPluginTarget: feishu,
                rightPluginTarget: tasks
            )
        )
        assertEqual(dualDistinct.left, .customPlugin, "dual custom plugin keeps left")
        assertEqual(dualDistinct.right, .customPlugin, "dual custom plugin keeps right when targets differ")
        assertTrue(
            HomeBottomBarPolicy.rightOptions(center: .searchBar, left: .customPlugin).contains(.customPlugin),
            "rightOptions still offers customPlugin when left is customPlugin"
        )

        // 5. Dual customPlugin BLOCKED when bound to the SAME entrypoint ID
        let dualSame = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(
                left: .customPlugin,
                center: .newChat,
                right: .customPlugin,
                leftPluginTarget: feishu,
                rightPluginTarget: feishu
            )
        )
        assertEqual(dualSame.right, .none, "same custom plugin entrypoint on both slots resets right to none")

        // 6. Center transition searchBar -> newChat converts compactNewChat -> compactSearch cleanly
        let toNewChat = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(left: .homeMenu, center: .newChat, right: .compactNewChat),
            previousCenter: .searchBar
        )
        assertEqual(toNewChat.right, .compactSearch, "compactNewChat auto-flips to compactSearch when center becomes newChat")
        assertTrue(toNewChat.hasAnySearch, "newChat + compactSearch still has bottom search")

        // 7. Center transition newChat -> searchBar clears compactSearch -> none, preserves other buttons
        let toSearchClear = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(left: .homeMenu, center: .searchBar, right: .compactSearch),
            previousCenter: .newChat
        )
        assertEqual(toSearchClear.right, .none, "compactSearch resets to none when center becomes searchBar")

        let toSearchKeepPlugin = HomeBottomBarPolicy.reconcile(
            HomeBottomBarSlots(left: .homeMenu, center: .searchBar, right: .customPlugin, rightPluginTarget: feishu),
            previousCenter: .newChat
        )
        assertEqual(toSearchKeepPlugin.right, .customPlugin, "non-contextual right item preserved on center switch")

        // 8. Right contextual options match center
        let optsForSearch = HomeBottomBarPolicy.rightOptions(center: .searchBar, left: .homeMenu)
        assertTrue(optsForSearch.contains(.compactNewChat) && !optsForSearch.contains(.compactSearch), "search center offers compactNewChat only")
        assertTrue(optsForSearch.contains(.skills) && optsForSearch.contains(.archived) && optsForSearch.contains(.customPlugin), "includes Skill, Archived, CustomPlugin")

        let optsForNewChat = HomeBottomBarPolicy.rightOptions(center: .newChat, left: .homeMenu)
        assertTrue(optsForNewChat.contains(.compactSearch) && !optsForNewChat.contains(.compactNewChat), "newChat center offers compactSearch only")

        // 9. Split sidebar mirror selection prefers right utility shortcut over left, ignores homeMenu/none
        let mirrorRight = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            from: HomeBottomBarSlots(left: .skills, center: .newChat, right: .customPlugin, rightPluginTarget: feishu)
        )
        assertEqual(mirrorRight?.item, .customPlugin, "split mirror prefers right utility shortcut")
        assertEqual(mirrorRight?.isRightSlot, true, "split mirror marks right slot")

        let mirrorLeft = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            from: HomeBottomBarSlots(left: .archived, center: .newChat, right: .compactSearch)
        )
        assertEqual(mirrorLeft?.item, .archived, "split mirror falls back to left utility shortcut")
        assertEqual(mirrorLeft?.isRightSlot, false, "split mirror marks left slot")

        let mirrorNone = HomeBottomBarPolicy.splitSidebarMirrorShortcut(
            from: HomeBottomBarSlots(left: .homeMenu, center: .searchBar, right: .none)
        )
        assertTrue(mirrorNone == nil, "classic layout mirrors no extra shortcut")

        print("✅ HomeBottomBarPolicyTests passed (9/9 assertions)")
    }
}
