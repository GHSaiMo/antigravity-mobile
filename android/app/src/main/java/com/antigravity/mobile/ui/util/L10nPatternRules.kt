package com.antigravity.mobile.ui.util

import java.util.Locale

internal object L10nPatternRules {
    private fun enPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    val patternRulesEn: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} steps" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} failed" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} skipped" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}s ago" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}m ago" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}h ago" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}d ago" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${enPlural(m.groupValues[1], "file", "files")} ready · Choose destination" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> enPlural(m.groupValues[1], "file", "files") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> enPlural(m.groupValues[1], "workspace", "workspaces") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${enPlural(m.groupValues[1], "sub-agent", "sub-agents")} running" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> enPlural(m.groupValues[1], "sub-agent", "sub-agents") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${enPlural(m.groupValues[1], "background task", "background tasks")} running (${enPlural(m.groupValues[2], "daemon", "daemons")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${enPlural(m.groupValues[1], "background task", "background tasks")} running" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${enPlural(m.groupValues[1], "task", "tasks")} running" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> enPlural(m.groupValues[1], "artifact", "artifacts") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> enPlural(m.groupValues[1], "tool call", "tool calls") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${enPlural(m.groupValues[1], "step", "steps")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> enPlural(m.groupValues[1], "step", "steps") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> enPlural(m.groupValues[1], "step", "steps") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> enPlural(m.groupValues[1], "turn", "turns") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> enPlural(m.groupValues[1], "sample", "samples") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> enPlural(m.groupValues[1], "model", "models") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Peak ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> enPlural(m.groupValues[1], "active day", "active days") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> enPlural(m.groupValues[1], "chat", "chats") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> enPlural(m.groupValues[1], "param", "params") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> enPlural(m.groupValues[1], "match", "matches") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} active" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} attention" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} Board" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Uploading" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} Usage Details" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} Pace Analysis" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${enPlural(m.groupValues[1], "message", "messages")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${enPlural(m.groupValues[1], "image", "images")} included]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "retried ${enPlural(m.groupValues[1], "time", "times")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(retried ${enPlural(m.groupValues[1], "time", "times")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Attempt ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chapter ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Part ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Step ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turn ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Running step ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Running background tasks (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Executing: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "This Session (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Other Sessions (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${enPlural(m.groupValues[1], "line", "lines")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> enPlural(m.groupValues[1], "line", "lines") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Used ${m.groupValues[1]}, at or below the ${m.groupValues[2]} even-pace baseline (${m.groupValues[3]}). Healthy remaining headroom."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Used ${m.groupValues[1]}, faster than the ${m.groupValues[2]} even-pace baseline (${m.groupValues[3]}). May run out before reset at current pace."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} Even-Pace Remaining" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} Even-Pace Used Baseline" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Viewing snapshot v${m.groupValues[1]}" }
        )
    }

    val patternRulesJa: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ステップ" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 失敗" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} スキップ" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}秒前" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}分前" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}時間前" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}日前" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} 件のファイルを送信準備完了 · 送信先を選択" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} ファイル" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} ワークスペース" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} 件のサブエージェント稼働中" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} サブエージェント" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} 件のバックグラウンドタスク実行中 (常駐 ${m.groupValues[2]} 件)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} 件のバックグラウンドタスク実行中" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} 件のタスクを実行中" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} 件のアーティファクト" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "ツール呼び出し ${m.groupValues[1]} 回" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} ステップ · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} ステップ" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} ステップ" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} ターン" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} サンプル" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} モデル" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "ピーク ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} アクティブ日" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} 会話" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} パラメータ" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} 件一致" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} アクティブ" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} 要確認" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} ボード" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · アップロード中" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 使用量詳細" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 消費ペース分析" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (ブランチ)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · 全 ${m.groupValues[1]} 件のメッセージ" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[画像 ${m.groupValues[1]} 枚を含む]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]} 回再試行" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]} 回再試行)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "試行 ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "第 ${m.groupValues[1]} 章" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "パート ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "ステップ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "ターン ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "ステップ ${m.groupValues[1]} を実行中..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "バックグラウンドタスクを実行中 (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "実行中: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "この会話のタスク (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "他の会話のタスク (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} 行)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} 行" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "現在の消費は ${m.groupValues[1]} で、${m.groupValues[2]}の均等基準ライン (${m.groupValues[3]}) 以下です。残枠に十分な余裕があります。"
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "現在の消費は ${m.groupValues[1]} で、${m.groupValues[2]}の均等基準ライン (${m.groupValues[3]}) より速いペースです。このままではリセット前に枠を使い切る可能性があります。"
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]}均等残枠の目安" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]}均等消費の基準" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "スナップショット v${m.groupValues[1]} を表示中" }
        )
    }

    val patternRulesZhHant: List<L10n.PatternRule> by lazy {
        listOf(
        // 步驟清單進度膠囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 步" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 失敗" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} 略過" },
        // 時間相對描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} 秒前" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} 分鐘前" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} 小時前" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} 天前" },

        // 數量與實體
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} 個檔案待投遞 · 選擇去向" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} 個檔案" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} 個工作區" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} 個子代理執行中" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} 個子代理" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} 個背景任務執行中（${m.groupValues[2]} 個常駐）" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} 個背景任務執行中" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} 個任務正在執行" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} 個產物" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} 次工具呼叫" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} 步驟 · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} 步驟" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} 步" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} 輪" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} 輪取樣" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} 款模型" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "峰值 ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} 活躍日" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} 對話" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} 參數" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} 處" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 活躍" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} 待關注" },

        // 前綴與後綴
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} 看板" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · 上傳中" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 用量明細" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 消耗節奏分析" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (分支)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · 共 ${m.groupValues[1]} 則訊息" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[包含 ${m.groupValues[1]} 張圖片]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "已重試 ${m.groupValues[1]} 次" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(已重試 ${m.groupValues[1]} 次)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "嘗試 ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "第 ${m.groupValues[1]} 章節" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "第 ${m.groupValues[1]} 段" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "第 ${m.groupValues[1]} 步" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "第 ${m.groupValues[1]} 輪" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "正在執行第 ${m.groupValues[1]} 步..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "正在執行背景任務 (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "正在執行: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "目前對話任務 (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "其他對話任務 (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} 行)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} 行" },
        // 額度消耗節奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            val win = m.groupValues[2].replace("小时", "小時")
            "目前額度已消耗 ${m.groupValues[1]}，低於或符合 ${win}時間勻速基準線 (${m.groupValues[3]})。剩餘額度充足，無需擔心耗盡。"
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            val win = m.groupValues[2].replace("小时", "小時")
            "目前額度已消耗 ${m.groupValues[1]}，快於 ${win}時間勻速基準線 (${m.groupValues[3]})。若維持此速率可能在週期結束前提前耗盡。"
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1].replace("小时", "小時")}勻速應剩 (游標位)" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1].replace("小时", "小時")}勻速應耗基準" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "正在檢視歷史快照 v${m.groupValues[1]}" }
        )
    }

    val patternRulesTr: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} adım" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} başarısız" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} atlandı" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} sn önce" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} dk önce" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} sa önce" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} gün önce" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} dosya hazır · Hedef seçin" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} dosya" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} çalışma alanı" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagent çalışıyor" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagent" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} arka plan görevi çalışıyor (${m.groupValues[2]} kalıcı)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} arka plan görevi çalışıyor" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} görev çalışıyor" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} çıktı" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} araç çağrısı" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} adım · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} adım" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} adım" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} tur" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} örnek" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Tepe ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} etkin gün" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} sohbet" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parametre" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} eşleşme" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} etkin" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} dikkat" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} Panosu" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Yükleniyor" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} Kullanım Ayrıntıları" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} Tüketim Hızı Analizi" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Canlı · ${m.groupValues[1]} mesaj" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${m.groupValues[1]} görsel içeriyor]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]} kez yeniden denendi" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]} kez yeniden denendi)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Deneme ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bölüm ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Kısım ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Adım ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tur ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "${m.groupValues[1]}. adım çalıştırılıyor..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Arka plan görevleri çalıştırılıyor (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Çalıştırılıyor: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Bu Sohbet (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Diğer Sohbetler (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} satır)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} satır" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Tüketim ${m.groupValues[1]}; ${m.groupValues[2]} eşit tempo referansının (${m.groupValues[3]}) altında veya uyumlu. Kalan kota oldukça rahat."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Tüketim ${m.groupValues[1]}; ${m.groupValues[2]} eşit tempo referansından (${m.groupValues[3]}) hızlı. Bu hızla giderse sıfırlanmadan önce bitebilir."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} Eşit Tempo Kalanı" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} Eşit Tempo Referansı" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Anlık görüntü v${m.groupValues[1]} görüntüleniyor" }
        )
    }

    val patternRulesVi: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} bước" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} thất bại" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} bỏ qua" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} giây trước" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} phút trước" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} giờ trước" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} ngày trước" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} tệp sẵn sàng · Chọn đích gửi" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} tệp" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} Workspace" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagent đang chạy" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagent" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tác vụ nền đang chạy (${m.groupValues[2]} thường trú)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tác vụ nền đang chạy" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tác vụ đang chạy" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} Artifact" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} lệnh gọi công cụ" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} bước · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} bước" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} bước" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} lượt" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} mẫu" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} mô hình" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Đỉnh ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} ngày hoạt động" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} cuộc trò chuyện" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} tham số" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} kết quả" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} hoạt động" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} cần chú ý" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Bảng #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Đang tải lên" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Chi tiết sử dụng ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Phân tích nhịp tiêu thụ ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Nhánh)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Trực tiếp · ${m.groupValues[1]} tin nhắn" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Kèm ${m.groupValues[1]} hình ảnh]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "đã thử lại ${m.groupValues[1]} lần" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(đã thử lại ${m.groupValues[1]} lần)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Lần thử ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chương ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Phần ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Bước ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Lượt ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Đang chạy bước ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Đang chạy tác vụ nền (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Đang thực thi: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Phiên hiện tại (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Các phiên khác (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} dòng)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} dòng" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Đã dùng ${m.groupValues[1]}, bằng hoặc thấp hơn mức đều chuẩn ${m.groupValues[2]} (${m.groupValues[3]}). Hạn mức còn lại rất dồi dào."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Đã dùng ${m.groupValues[1]}, nhanh hơn mức đều chuẩn ${m.groupValues[2]} (${m.groupValues[3]}). Với tốc độ này có thể hết trước khi đặt lại."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Mức còn lại chuẩn ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Mức đã dùng chuẩn ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Đang xem bản chụp v${m.groupValues[1]}" }
        )
    }

    val patternRulesKo: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]}단계" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} 실패" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} 건너뜀" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}초 전" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]}분 전" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}시간 전" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}일 전" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "파일 ${m.groupValues[1]}개 전달 준비 · 대상 선택" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "파일 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "워크스페이스 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "서브에이전트 ${m.groupValues[1]}개 실행 중" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "서브에이전트 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "백그라운드 작업 ${m.groupValues[1]}개 실행 중 (상시 ${m.groupValues[2]}개)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "백그라운드 작업 ${m.groupValues[1]}개 실행 중" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "작업 ${m.groupValues[1]}개 실행 중" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "산출물 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "도구 호출 ${m.groupValues[1]}회" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]}단계 · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]}단계" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]}단계" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]}턴" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "샘플 ${m.groupValues[1]}건" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "모델 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "최고 ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "활성 ${m.groupValues[1]}일" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "대화 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "매개변수 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]}건 일치" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} 활성" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "주의 ${m.groupValues[1]}건" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()} 보드" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · 업로드 중" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} 사용량 상세" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} 소진 속도 분석" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (브랜치)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "라이브 · 메시지 ${m.groupValues[1]}개" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[이미지 ${m.groupValues[1]}장 포함]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]}회 재시도" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]}회 재시도)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "시도 ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "제${m.groupValues[1]}장" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "파트 ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "${m.groupValues[1]}단계" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "${m.groupValues[1]}턴" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "${m.groupValues[1]}단계 실행 중..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "백그라운드 작업 실행 중 (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "실행 중: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "현재 세션 (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "다른 세션 (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]}줄)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]}줄" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "현재 ${m.groupValues[1]} 사용 중이며, ${m.groupValues[2]} 균등 기준선(${m.groupValues[3]}) 이하예요. 잔여 할당량이 충분해요."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "현재 ${m.groupValues[1]} 사용 중이며, ${m.groupValues[2]} 균등 기준선(${m.groupValues[3]})보다 빨라요. 이 속도가 유지되면 초기화 전에 소진될 수 있어요."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "${m.groupValues[1]} 균등 잔여 기준" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "${m.groupValues[1]} 균등 사용 기준" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "스냅샷 v${m.groupValues[1]} 보기 중" }
        )
    }

    private fun ptPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    val patternRulesPtBR: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} etapas" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} falharam" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} ignoradas" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "há ${m.groupValues[1]}s" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "há ${m.groupValues[1]} min" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "há ${m.groupValues[1]}h" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "há ${m.groupValues[1]}d" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ptPlural(m.groupValues[1], "arquivo pronto", "arquivos prontos")} · Escolha o destino" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ptPlural(m.groupValues[1], "arquivo", "arquivos") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ptPlural(m.groupValues[1], "workspace", "workspaces") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${ptPlural(m.groupValues[1], "subagente", "subagentes")} em execução" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ptPlural(m.groupValues[1], "subagente", "subagentes") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa em segundo plano", "tarefas em segundo plano")} (${ptPlural(m.groupValues[2], "daemon", "daemons")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa em segundo plano", "tarefas em segundo plano")} em execução" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${ptPlural(m.groupValues[1], "tarefa", "tarefas")} em execução" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ptPlural(m.groupValues[1], "artefato", "artefatos") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ptPlural(m.groupValues[1], "chamada de ferramenta", "chamadas de ferramenta") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ptPlural(m.groupValues[1], "etapa", "etapas")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ptPlural(m.groupValues[1], "etapa", "etapas") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ptPlural(m.groupValues[1], "etapa", "etapas") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ptPlural(m.groupValues[1], "turno", "turnos") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ptPlural(m.groupValues[1], "amostra", "amostras") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ptPlural(m.groupValues[1], "modelo", "modelos") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pico ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ptPlural(m.groupValues[1], "dia ativo", "dias ativos") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ptPlural(m.groupValues[1], "conversa", "conversas") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ptPlural(m.groupValues[1], "parâmetro", "parâmetros") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ptPlural(m.groupValues[1], "correspondência", "correspondências") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ativos" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} atenção" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Quadro #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Enviando" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Detalhes de Uso · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Análise de Ritmo · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Ao vivo · ${ptPlural(m.groupValues[1], "mensagem", "mensagens")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ptPlural(m.groupValues[1], "imagem incluída", "imagens incluídas")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "tentado novamente ${ptPlural(m.groupValues[1], "vez", "vezes")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(tentado novamente ${ptPlural(m.groupValues[1], "vez", "vezes")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentativa ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capítulo ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Etapa ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Executando etapa ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Executando tarefas em segundo plano (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Executando: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Esta Sessão (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Outras Sessões (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ptPlural(m.groupValues[1], "linha", "linhas")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> ptPlural(m.groupValues[1], "linha", "linhas") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Usado ${m.groupValues[1]}, no ritmo ou abaixo da linha base de ${m.groupValues[2]} (${m.groupValues[3]}). Folga restante confortável."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Usado ${m.groupValues[1]}, mais rápido que a linha base de ${m.groupValues[2]} (${m.groupValues[3]}). Pode acabar antes da renovação nesse ritmo."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restante Esperado (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Linha Base de Uso (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Visualizando snapshot v${m.groupValues[1]}" }
        )
    }

    fun ruPlural(n: Int, one: String, few: String, many: String): String =
        ruPlural(n.toString(), one, few, many)

    fun ruPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100
        val mod10 = v % 10
        val form = when {
            mod10 == 1L && mod100 != 11L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    val patternRulesRu: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} шаг." },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} с ошибкой" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} пропущено" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} с назад" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} мин назад" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} ч назад" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} д назад" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ruPlural(m.groupValues[1], "файл готов", "файла готовы", "файлов готовы")} · Выберите цель" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ruPlural(m.groupValues[1], "файл", "файла", "файлов") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ruPlural(m.groupValues[1], "рабочая область", "рабочие области", "рабочих областей") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${ruPlural(m.groupValues[1], "субагент", "субагента", "субагентов")} в работе" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ruPlural(m.groupValues[1], "субагент", "субагента", "субагентов") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ruPlural(m.groupValues[1], "фоновая задача", "фоновые задачи", "фоновых задач")} (${ruPlural(m.groupValues[2], "демон", "демона", "демонов")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${ruPlural(m.groupValues[1], "фоновая задача", "фоновые задачи", "фоновых задач")} в работе" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${ruPlural(m.groupValues[1], "задача", "задачи", "задач")} в работе" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ruPlural(m.groupValues[1], "артефакт", "артефакта", "артефактов") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ruPlural(m.groupValues[1], "вызов инструмента", "вызова инструментов", "вызовов инструментов") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ruPlural(m.groupValues[1], "шаг", "шага", "шагов")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ruPlural(m.groupValues[1], "шаг", "шага", "шагов") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ruPlural(m.groupValues[1], "шаг", "шага", "шагов") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ruPlural(m.groupValues[1], "раунд", "раунда", "раундов") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ruPlural(m.groupValues[1], "замер", "замера", "замеров") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ruPlural(m.groupValues[1], "модель", "модели", "моделей") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Пик ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ruPlural(m.groupValues[1], "активный день", "активных дня", "активных дней") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ruPlural(m.groupValues[1], "чат", "чата", "чатов") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ruPlural(m.groupValues[1], "параметр", "параметра", "параметров") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ruPlural(m.groupValues[1], "совпадение", "совпадения", "совпадений") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} актив." },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> ruPlural(m.groupValues[1], "требует внимания", "требуют внимания", "требуют внимания") },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Доска #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Загрузка" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} · Расход" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} · Анализ темпа" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (ветка)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "В эфире · ${ruPlural(m.groupValues[1], "сообщение", "сообщения", "сообщений")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ruPlural(m.groupValues[1], "изображение", "изображения", "изображений")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "повторено ${ruPlural(m.groupValues[1], "раз", "раза", "раз")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(повторено ${ruPlural(m.groupValues[1], "раз", "раза", "раз")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Попытка ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Глава ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Часть ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Шаг ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Раунд ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Выполнение шага ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Выполнение фоновых задач (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Выполнение: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Текущий чат (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Другие чаты (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ruPlural(m.groupValues[1], "строка", "строки", "строк")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> ruPlural(m.groupValues[1], "строка", "строки", "строк") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Израсходовано ${m.groupValues[1]} — в пределах или ниже равномерного темпа за ${m.groupValues[2]} (${m.groupValues[3]}). Запас квоты комфортный."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Израсходовано ${m.groupValues[1]} — быстрее равномерного темпа за ${m.groupValues[2]} (${m.groupValues[3]}). При таком темпе квота может закончиться до сброса."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Ожидаемый остаток (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Базовый темп (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Просмотр снимка v${m.groupValues[1]}" }
        )
    }

    fun esPlural(n: Int, singular: String, plural: String): String =
        esPlural(n.toString(), singular, plural)

    fun esPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    val patternRulesEs: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} pasos" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> esPlural(m.groupValues[1], "fallido", "fallidos") },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> esPlural(m.groupValues[1], "omitido", "omitidos") },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "hace ${m.groupValues[1]}s" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "hace ${m.groupValues[1]} min" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "hace ${m.groupValues[1]}h" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "hace ${m.groupValues[1]}d" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${esPlural(m.groupValues[1], "archivo listo", "archivos listos")} · Elige destino" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> esPlural(m.groupValues[1], "archivo", "archivos") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> esPlural(m.groupValues[1], "espacio de trabajo", "espacios de trabajo") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${esPlural(m.groupValues[1], "subagente", "subagentes")} en ejecución" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> esPlural(m.groupValues[1], "subagente", "subagentes") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${esPlural(m.groupValues[1], "tarea en segundo plano", "tareas en segundo plano")} (${esPlural(m.groupValues[2], "daemon", "daemons")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${esPlural(m.groupValues[1], "tarea en segundo plano", "tareas en segundo plano")} en ejecución" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${esPlural(m.groupValues[1], "tarea", "tareas")} en ejecución" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> esPlural(m.groupValues[1], "artefacto", "artefactos") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> esPlural(m.groupValues[1], "llamada de herramienta", "llamadas de herramienta") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${esPlural(m.groupValues[1], "paso", "pasos")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> esPlural(m.groupValues[1], "paso", "pasos") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> esPlural(m.groupValues[1], "paso", "pasos") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> esPlural(m.groupValues[1], "turno", "turnos") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> esPlural(m.groupValues[1], "muestra", "muestras") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> esPlural(m.groupValues[1], "modelo", "modelos") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pico ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> esPlural(m.groupValues[1], "día activo", "días activos") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> esPlural(m.groupValues[1], "chat", "chats") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> esPlural(m.groupValues[1], "parámetro", "parámetros") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> esPlural(m.groupValues[1], "coincidencia", "coincidencias") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} activos" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} atención" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tablero #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Subiendo" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Detalles de uso · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Análisis de ritmo · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (rama)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "En vivo · ${esPlural(m.groupValues[1], "mensaje", "mensajes")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${esPlural(m.groupValues[1], "imagen incluida", "imágenes incluidas")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "reintentado ${esPlural(m.groupValues[1], "vez", "veces")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(reintentado ${esPlural(m.groupValues[1], "vez", "veces")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Intento ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capítulo ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Paso ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Ejecutando paso ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Ejecutando tareas en segundo plano (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Ejecutando: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Esta sesión (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Otras sesiones (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${esPlural(m.groupValues[1], "línea", "líneas")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> esPlural(m.groupValues[1], "línea", "líneas") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Usado ${m.groupValues[1]}, en línea o por debajo de la base de ${m.groupValues[2]} (${m.groupValues[3]}). Margen restante holgado."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Usado ${m.groupValues[1]}, más rápido que la base de ${m.groupValues[2]} (${m.groupValues[3]}). Podría agotarse antes del reinicio a este ritmo."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restante esperado (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Referencia de uso (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Viendo instantánea v${m.groupValues[1]}" }
        )
    }

    private fun dePlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    val patternRulesDe: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} Schr." },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} fehlgeschl." },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} überspr." },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "vor ${m.groupValues[1]} Sek." },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "vor ${m.groupValues[1]} Min." },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "vor ${m.groupValues[1]} Std." },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "vor ${m.groupValues[1]} T." },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${dePlural(m.groupValues[1], "Datei bereit", "Dateien bereit")} · Ziel wählen" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> dePlural(m.groupValues[1], "Datei", "Dateien") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> dePlural(m.groupValues[1], "Workspace", "Workspaces") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${dePlural(m.groupValues[1], "Subagent", "Subagenten")} aktiv" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> dePlural(m.groupValues[1], "Subagent", "Subagenten") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${dePlural(m.groupValues[1], "Hintergrund-Task", "Hintergrund-Tasks")} (${dePlural(m.groupValues[2], "Daemon", "Daemons")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${dePlural(m.groupValues[1], "Hintergrund-Task", "Hintergrund-Tasks")} aktiv" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${dePlural(m.groupValues[1], "Aufgabe", "Aufgaben")} aktiv" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> dePlural(m.groupValues[1], "Artefakt", "Artefakte") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> dePlural(m.groupValues[1], "Tool-Aufruf", "Tool-Aufrufe") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${dePlural(m.groupValues[1], "Schritt", "Schritte")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> dePlural(m.groupValues[1], "Schritt", "Schritte") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> dePlural(m.groupValues[1], "Schritt", "Schritte") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> dePlural(m.groupValues[1], "Runde", "Runden") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> dePlural(m.groupValues[1], "Messwert", "Messwerte") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> dePlural(m.groupValues[1], "Modell", "Modelle") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Spitze ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> dePlural(m.groupValues[1], "aktiver Tag", "aktive Tage") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> dePlural(m.groupValues[1], "Chat", "Chats") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> dePlural(m.groupValues[1], "Parameter", "Parameter") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> dePlural(m.groupValues[1], "Treffer", "Treffer") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktiv" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} prüfen" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "#${m.groupValues[1].trim()}-Board" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Upload" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "${m.groupValues[1].trim()} · Verbrauch" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "${m.groupValues[1].trim()} · Tempoanalyse" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${dePlural(m.groupValues[1], "Nachricht", "Nachrichten")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${dePlural(m.groupValues[1], "Bild", "Bilder")} enthalten]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "${m.groupValues[1]}× wiederholt" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(${m.groupValues[1]}× wiederholt)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Versuch ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Kapitel ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Teil ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Schritt ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Runde ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Schritt ${m.groupValues[1]} wird ausgeführt..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Hintergrund-Tasks laufen (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Ausführung: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Dieser Chat (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Andere Chats (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${dePlural(m.groupValues[1], "Zeile", "Zeilen")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> dePlural(m.groupValues[1], "Zeile", "Zeilen") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "${m.groupValues[1]} verbraucht — im oder unter dem ${m.groupValues[2]}-Sollwert (${m.groupValues[3]}). Ausreichend Restkontingent."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "${m.groupValues[1]} verbraucht — schneller als der ${m.groupValues[2]}-Sollwert (${m.groupValues[3]}). Bei diesem Tempo vor Reset aufgebraucht."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Soll-Rest (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Soll-Verbrauch (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Snapshot v${m.groupValues[1]} wird angezeigt" }
        )
    }

    fun frPlural(n: Int, singular: String, plural: String): String =
        frPlural(n.toString(), singular, plural)

    fun frPlural(n: String, singular: String, plural: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 2L
        return if (v <= 1L) "$n $singular" else "$n $plural"
    }

    val patternRulesFr: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} étapes" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> frPlural(m.groupValues[1], "échec", "échecs") },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> frPlural(m.groupValues[1], "passé", "passés") },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "il y a ${m.groupValues[1]}s" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "il y a ${m.groupValues[1]} min" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "il y a ${m.groupValues[1]}h" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "il y a ${m.groupValues[1]}j" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${frPlural(m.groupValues[1], "fichier prêt", "fichiers prêts")} · Choisir la destination" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> frPlural(m.groupValues[1], "fichier", "fichiers") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> frPlural(m.groupValues[1], "espace de travail", "espaces de travail") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${frPlural(m.groupValues[1], "sous-agent", "sous-agents")} en cours" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> frPlural(m.groupValues[1], "sous-agent", "sous-agents") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${frPlural(m.groupValues[1], "tâche en arrière-plan", "tâches en arrière-plan")} (${frPlural(m.groupValues[2], "daemon", "daemons")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${frPlural(m.groupValues[1], "tâche en arrière-plan", "tâches en arrière-plan")} en cours" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${frPlural(m.groupValues[1], "tâche", "tâches")} en cours" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> frPlural(m.groupValues[1], "artefact", "artefacts") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> frPlural(m.groupValues[1], "appel d'outil", "appels d'outil") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${frPlural(m.groupValues[1], "étape", "étapes")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> frPlural(m.groupValues[1], "étape", "étapes") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> frPlural(m.groupValues[1], "étape", "étapes") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> frPlural(m.groupValues[1], "tour", "tours") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> frPlural(m.groupValues[1], "échantillon", "échantillons") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> frPlural(m.groupValues[1], "modèle", "modèles") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Pic ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> frPlural(m.groupValues[1], "jour actif", "jours actifs") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> frPlural(m.groupValues[1], "chat", "chats") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> frPlural(m.groupValues[1], "paramètre", "paramètres") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> frPlural(m.groupValues[1], "résultat", "résultats") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} actifs" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} à traiter" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tableau #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Envoi en cours" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Détails d'utilisation · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analyse du rythme · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (branche)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "En direct · ${frPlural(m.groupValues[1], "message", "messages")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${frPlural(m.groupValues[1], "image incluse", "images incluses")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "réessayé ${m.groupValues[1]} fois" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(réessayé ${m.groupValues[1]} fois)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentative ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Chapitre ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Partie ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Étape ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tour ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Exécution de l'étape ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Exécution des tâches en arrière-plan (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Exécution : ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Cette session (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Autres sessions (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${frPlural(m.groupValues[1], "ligne", "lignes")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> frPlural(m.groupValues[1], "ligne", "lignes") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Utilisé ${m.groupValues[1]}, dans ou sous la référence de ${m.groupValues[2]} (${m.groupValues[3]}). Marge restante confortable."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Utilisé ${m.groupValues[1]}, plus rapide que la référence de ${m.groupValues[2]} (${m.groupValues[3]}). Risque d'épuisement avant la réinitialisation à ce rythme."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Restant attendu (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Référence d'usage (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Consultation de l'instantané v${m.groupValues[1]}" }
        )
    }

    val patternRulesId: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} gagal" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} dilewati" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} dtk lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} mnt lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} jam lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} hr lalu" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} file siap dikirim · Pilih tujuan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} file" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} Workspace" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} Subagen berjalan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} Subagen" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tugas latar berjalan (${m.groupValues[2]} permanen)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tugas latar berjalan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tugas sedang berjalan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} artefak" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} panggilan alat" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} langkah · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} putaran" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} sampel" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Puncak ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} hari aktif" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} obrolan" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parameter" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} kecocokan" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktif" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} perlu perhatian" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Papan #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Mengunggah" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Rincian Penggunaan · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisis Laju · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (cabang)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${m.groupValues[1]} pesan" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Termasuk ${m.groupValues[1]} gambar]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "dicoba ulang ${m.groupValues[1]} kali" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(dicoba ulang ${m.groupValues[1]} kali)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Percobaan ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bab ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Bagian ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Langkah ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Putaran ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Menjalankan langkah ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Menjalankan tugas latar (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Menjalankan: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Sesi ini (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Sesi lain (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} baris)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} baris" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Terpakai ${m.groupValues[1]}, sesuai atau di bawah acuan merata ${m.groupValues[2]} (${m.groupValues[3]}). Sisa kuota masih lega."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Terpakai ${m.groupValues[1]}, lebih cepat dari acuan merata ${m.groupValues[2]} (${m.groupValues[3]}). Pada laju ini kuota bisa habis sebelum reset."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Sisa acuan (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Acuan penggunaan (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Melihat snapshot v${m.groupValues[1]}" }
        )
    }

    val patternRulesTh: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} ขั้นตอน" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} ล้มเหลว" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} ข้ามแล้ว" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} วินาทีที่แล้ว" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} นาทีที่แล้ว" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} ชม. ที่แล้ว" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} วันที่แล้ว" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "พร้อมส่ง ${m.groupValues[1]} ไฟล์ · เลือกปลายทาง" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} ไฟล์" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} เวิร์กสเปซ" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "ซับเอเจนต์ทำงานอยู่ ${m.groupValues[1]} ตัว" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "ซับเอเจนต์ ${m.groupValues[1]} ตัว" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "งานเบื้องหลังกำลังทำงาน ${m.groupValues[1]} งาน (ทำงานต่อเนื่อง ${m.groupValues[2]} งาน)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "งานเบื้องหลังกำลังทำงาน ${m.groupValues[1]} งาน" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "กำลังทำงาน ${m.groupValues[1]} รายการ" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} อาร์ติแฟกต์" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "เรียกเครื่องมือ ${m.groupValues[1]} ครั้ง" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} ขั้นตอน · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} ขั้นตอน" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} ขั้นตอน" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} รอบ" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} ตัวอย่าง" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} โมเดล" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "สูงสุด ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "ใช้งาน ${m.groupValues[1]} วัน" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} แชท" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} พารามิเตอร์" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "ตรงกัน ${m.groupValues[1]} จุด" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "ใช้งาน ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "ต้องดูแล ${m.groupValues[1]}" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "บอร์ด #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · กำลังอัปโหลด" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "รายละเอียดการใช้งาน · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "วิเคราะห์อัตราการใช้ · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (แบรนช์)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "สด · ${m.groupValues[1]} ข้อความ" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[มีรูปภาพ ${m.groupValues[1]} รูป]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "ลองใหม่ ${m.groupValues[1]} ครั้ง" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(ลองใหม่ ${m.groupValues[1]} ครั้ง)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "ครั้งที่ ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "บทที่ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "ส่วนที่ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "ขั้นตอนที่ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "รอบที่ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "กำลังรันขั้นตอนที่ ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "กำลังรันงานเบื้องหลัง (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "กำลังรัน: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "เซสชันนี้ (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "เซสชันอื่น (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} บรรทัด)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} บรรทัด" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "ใช้ไปแล้ว ${m.groupValues[1]} อยู่ในหรือต่ำกว่าเกณฑ์เฉลี่ย ${m.groupValues[2]} (${m.groupValues[3]}) โควตาคงเหลือเพียงพอ"
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "ใช้ไปแล้ว ${m.groupValues[1]} เร็วกว่าเกณฑ์เฉลี่ย ${m.groupValues[2]} (${m.groupValues[3]}) หากใช้ในอัตรานี้อาจหมดก่อนรีเซ็ต"
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "คงเหลือตามเกณฑ์ (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "เกณฑ์การใช้เฉลี่ย (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "กำลังดูสแนปช็อต v${m.groupValues[1]}" }
        )
    }

    fun itPlural(n: Int, singular: String, plural: String): String =
        itPlural(n.toString(), singular, plural)

    fun itPlural(n: String, singular: String, plural: String): String =
        if (n == "1") "$n $singular" else "$n $plural"

    val patternRulesIt: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} passi" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> itPlural(m.groupValues[1], "fallito", "falliti") },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> itPlural(m.groupValues[1], "saltato", "saltati") },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]}s fa" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min fa" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]}h fa" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]}g fa" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${itPlural(m.groupValues[1], "file pronto", "file pronti")} · Scegli destinazione" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} file" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> itPlural(m.groupValues[1], "spazio di lavoro", "spazi di lavoro") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> itPlural(m.groupValues[1], "sub-agente attivo", "sub-agenti attivi") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> itPlural(m.groupValues[1], "sub-agente", "sub-agenti") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${itPlural(m.groupValues[1], "attività in background attiva", "attività in background attive")} (${m.groupValues[2]} daemon)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> itPlural(m.groupValues[1], "attività in background attiva", "attività in background attive") },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} attività in corso" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> itPlural(m.groupValues[1], "artefatto", "artefatti") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> itPlural(m.groupValues[1], "chiamata strumento", "chiamate strumento") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${itPlural(m.groupValues[1], "passo", "passi")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> itPlural(m.groupValues[1], "passo", "passi") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> itPlural(m.groupValues[1], "passo", "passi") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> itPlural(m.groupValues[1], "turno", "turni") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> itPlural(m.groupValues[1], "campione", "campioni") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> itPlural(m.groupValues[1], "modello", "modelli") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Picco ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> itPlural(m.groupValues[1], "giorno attivo", "giorni attivi") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} chat" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> itPlural(m.groupValues[1], "parametro", "parametri") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> itPlural(m.groupValues[1], "risultato", "risultati") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} attivi" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} da verificare" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Bacheca #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Caricamento" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Dettagli utilizzo · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisi ritmo · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${itPlural(m.groupValues[1], "messaggio", "messaggi")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${itPlural(m.groupValues[1], "immagine inclusa", "immagini incluse")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "riprovato ${itPlural(m.groupValues[1], "volta", "volte")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(riprovato ${itPlural(m.groupValues[1], "volta", "volte")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Tentativo ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Capitolo ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Parte ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Passo ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Turno ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Esecuzione passo ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Esecuzione attività in background (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Esecuzione: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Questa sessione (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Altre sessioni (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${itPlural(m.groupValues[1], "riga", "righe")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> itPlural(m.groupValues[1], "riga", "righe") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Utilizzato ${m.groupValues[1]}, in linea o sotto la soglia uniforme di ${m.groupValues[2]} (${m.groupValues[3]}). Margine residuo ampio."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Utilizzato ${m.groupValues[1]}, più veloce della soglia uniforme di ${m.groupValues[2]} (${m.groupValues[3]}). A questo ritmo potresti esaurire la quota prima del reset."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Residuo atteso (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Soglia di utilizzo (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Visualizzazione snapshot v${m.groupValues[1]}" }
        )
    }

    fun plPlural(n: Int, one: String, few: String, many: String): String =
        plPlural(n.toString(), one, few, many)

    fun plPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100
        val mod10 = v % 10
        val form = when {
            v == 1L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    val patternRulesPl: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} krok." },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> plPlural(m.groupValues[1], "nieudany", "nieudane", "nieudanych") },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> plPlural(m.groupValues[1], "pominięty", "pominięte", "pominiętych") },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} s temu" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min temu" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} godz. temu" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} d temu" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${plPlural(m.groupValues[1], "plik gotowy", "pliki gotowe", "plików gotowych")} · Wybierz cel" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> plPlural(m.groupValues[1], "plik", "pliki", "plików") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> plPlural(m.groupValues[1], "przestrzeń robocza", "przestrzenie robocze", "przestrzeni roboczych") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> plPlural(m.groupValues[1], "aktywny subagent", "aktywni subagenci", "aktywnych subagentów") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> plPlural(m.groupValues[1], "subagent", "subagenci", "subagentów") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${plPlural(m.groupValues[1], "zadanie w tle działa", "zadania w tle działają", "zadań w tle działa")} (${plPlural(m.groupValues[2], "daemon", "daemony", "daemonów")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> plPlural(m.groupValues[1], "zadanie w tle działa", "zadania w tle działają", "zadań w tle działa") },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> plPlural(m.groupValues[1], "zadanie w toku", "zadania w toku", "zadań w toku") },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> plPlural(m.groupValues[1], "artefakt", "artefakty", "artefaktów") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> plPlural(m.groupValues[1], "wywołanie narzędzia", "wywołania narzędzi", "wywołań narzędzi") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${plPlural(m.groupValues[1], "krok", "kroki", "kroków")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> plPlural(m.groupValues[1], "krok", "kroki", "kroków") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> plPlural(m.groupValues[1], "krok", "kroki", "kroków") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> plPlural(m.groupValues[1], "tura", "tury", "tur") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> plPlural(m.groupValues[1], "próbka", "próbki", "próbek") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> plPlural(m.groupValues[1], "model", "modele", "modeli") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Szczyt ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> plPlural(m.groupValues[1], "aktywny dzień", "aktywne dni", "aktywnych dni") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> plPlural(m.groupValues[1], "czat", "czaty", "czatów") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> plPlural(m.groupValues[1], "parametr", "parametry", "parametrów") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> plPlural(m.groupValues[1], "trafienie", "trafienia", "trafień") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktywnych" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> plPlural(m.groupValues[1], "wymaga uwagi", "wymagają uwagi", "wymaga uwagi") },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Tablica #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Wysyłanie" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Szczegóły użycia · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analiza tempa · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Na żywo · ${plPlural(m.groupValues[1], "wiadomość", "wiadomości", "wiadomości")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${plPlural(m.groupValues[1], "obraz w zestawie", "obrazy w zestawie", "obrazów w zestawie")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "ponowiono ${plPlural(m.groupValues[1], "raz", "razy", "razy")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(ponowiono ${plPlural(m.groupValues[1], "raz", "razy", "razy")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Próba ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Rozdział ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Część ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Krok ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Tura ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Wykonywanie kroku ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Wykonywanie zadań w tle (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Wykonywanie: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Ta sesja (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Inne sesje (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${plPlural(m.groupValues[1], "wiersz", "wiersze", "wierszy")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> plPlural(m.groupValues[1], "wiersz", "wiersze", "wierszy") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Zużyto ${m.groupValues[1]}, w granicach lub poniżej równomiernego tempa dla ${m.groupValues[2]} (${m.groupValues[3]}). Zapas limitu jest bezpieczny."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Zużyto ${m.groupValues[1]}, szybciej niż równomierne tempo dla ${m.groupValues[2]} (${m.groupValues[3]}). Przy tym tempie limit może skończyć się przed resetem."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Oczekiwany zapas (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Wzór zużycia (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Podgląd migawki v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR 6-form Arabic cardinal plural selector (zero / one / two / few / many / other).
     * Always formats with Western Arabic digits (`0-9`).
     */
    fun arPlural(
        n: Long,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String {
        val absN = kotlin.math.abs(n)
        val mod100 = absN % 100L
        return when {
            absN == 0L -> zero
            absN == 1L -> one
            absN == 2L -> two
            mod100 in 3L..10L -> few
            mod100 in 11L..99L -> many
            else -> other
        }
    }

    fun arPlural(
        n: Int,
        zero: String,
        one: String,
        two: String,
        few: String,
        many: String,
        other: String
    ): String = arPlural(n.toLong(), zero, one, two, few, many, other)

    private fun arPluralCount(
        n: String,
        zero: String,
        one: String,
        two: String,
        fewUnit: String,
        manyUnit: String,
        otherUnit: String
    ): String {
        val v = n.toLongOrNull() ?: 0L
        return arPlural(v, zero, one, two, "$n $fewUnit", "$n $manyUnit", "$n $otherUnit")
    }

    val patternRulesAr: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} خطوات" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} فشل" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} تخطي" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "منذ ${m.groupValues[1]} ث" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "منذ ${m.groupValues[1]} د" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "منذ ${m.groupValues[1]} س" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "منذ ${m.groupValues[1]} ي" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${arPluralCount(m.groupValues[1], "0 ملفات جاهزة", "ملف واحد جاهز", "ملفان جاهزان", "ملفات جاهزة", "ملفاً جاهزاً", "ملف جاهز")} · اختر الوجهة" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> arPluralCount(m.groupValues[1], "0 ملفات", "ملف واحد", "ملفان", "ملفات", "ملفاً", "ملف") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> arPluralCount(m.groupValues[1], "0 مساحات عمل", "مساحة عمل واحدة", "مساحتا عمل", "مساحات عمل", "مساحة عمل", "مساحة عمل") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> arPluralCount(m.groupValues[1], "0 وكلاء فرعيين قيد التشغيل", "وكيل فرعي واحد قيد التشغيل", "وكيلان فرعيان قيد التشغيل", "وكلاء فرعيين قيد التشغيل", "وكيلاً فرعياً قيد التشغيل", "وكيل فرعي قيد التشغيل") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> arPluralCount(m.groupValues[1], "0 وكلاء فرعيين", "وكيل فرعي واحد", "وكيلان فرعيان", "وكلاء فرعيين", "وكيلاً فرعياً", "وكيل فرعي") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${arPluralCount(m.groupValues[1], "0 مهام خلفية نشطة", "مهمة خلفية واحدة نشطة", "مهمتان خلفيتان نشطتان", "مهام خلفية نشطة", "مهمة خلفية نشطة", "مهمة خلفية نشطة")} (${arPluralCount(m.groupValues[2], "0 خدمات دائمة", "خدمة دائمة واحدة", "خدمتان دائمتان", "خدمات دائمة", "خدمة دائمة", "خدمة دائمة")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> arPluralCount(m.groupValues[1], "0 مهام خلفية نشطة", "مهمة خلفية واحدة نشطة", "مهمتان خلفيتان نشطتان", "مهام خلفية نشطة", "مهمة خلفية نشطة", "مهمة خلفية نشطة") },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> arPluralCount(m.groupValues[1], "0 مهام قيد التنفيذ", "مهمة واحدة قيد التنفيذ", "مهمتان قيد التنفيذ", "مهام قيد التنفيذ", "مهمة قيد التنفيذ", "مهمة قيد التنفيذ") },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> arPluralCount(m.groupValues[1], "0 مخرجات", "ملف ناتج واحد", "ملفان ناتجان", "مخرجات", "ملفاً ناتجاً", "ملف ناتج") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> arPluralCount(m.groupValues[1], "0 استدعاءات أدوات", "استدعاء أداة واحد", "استدعاءا أداة", "استدعاءات أدوات", "استدعاء أداة", "استدعاء أداة") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> arPluralCount(m.groupValues[1], "0 خطوات", "خطوة واحدة", "خطوتان", "خطوات", "خطوة", "خطوة") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> arPluralCount(m.groupValues[1], "0 جولات", "جولة واحدة", "جولتان", "جولات", "جولة", "جولة") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> arPluralCount(m.groupValues[1], "0 عينات", "عينة واحدة", "عينتان", "عينات", "عينة", "عينة") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> arPluralCount(m.groupValues[1], "0 نماذج", "نموذج واحد", "نموذجان", "نماذج", "نموذجاً", "نموذج") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "الذروة ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> arPluralCount(m.groupValues[1], "0 أيام نشطة", "يوم نشط واحد", "يومان نشطان", "أيام نشطة", "يوماً نشطاً", "يوم نشط") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> arPluralCount(m.groupValues[1], "0 محادثات", "محادثة واحدة", "محادثتان", "محادثات", "محادثة", "محادثة") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> arPluralCount(m.groupValues[1], "0 معاملات", "معامل واحد", "معاملان", "معاملات", "معاملاً", "معامل") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> arPluralCount(m.groupValues[1], "0 نتائج", "نتيجة واحدة", "نتيجتان", "نتائج", "نتيجة", "نتيجة") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} نشط" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} للمراجعة" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "لوحة \u2066#${m.groupValues[1].trim()}\u2069" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · جارٍ الرفع" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "تفاصيل الاستخدام · \u2066${m.groupValues[1].trim()}\u2069" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "تحليل وتيرة الاستهلاك · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${arPluralCount(m.groupValues[1], "0 رسائل", "رسالة واحدة", "رسالتان", "رسائل", "رسالة", "رسالة")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[تتضمن ${arPluralCount(m.groupValues[1], "0 صور", "صورة واحدة", "صورتين", "صور", "صورة", "صورة")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "أُعيدت المحاولة ${arPluralCount(m.groupValues[1], "0 مرات", "مرة واحدة", "مرتين", "مرات", "مرة", "مرة")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(أُعيدت المحاولة ${arPluralCount(m.groupValues[1], "0 مرات", "مرة واحدة", "مرتين", "مرات", "مرة", "مرة")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "المحاولة ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "الفصل ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "الجزء ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "الخطوة ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "الجولة ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "جارٍ تنفيذ الخطوة ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "جارٍ تنفيذ مهام الخلفية (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "جارٍ التنفيذ: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "هذه الجلسة (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "جلسات أخرى (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${arPluralCount(m.groupValues[1], "0 أسطر", "سطر واحد", "سطران", "أسطر", "سطراً", "سطر")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> arPluralCount(m.groupValues[1], "0 أسطر", "سطر واحد", "سطران", "أسطر", "سطراً", "سطر") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "تم استهلاك ${m.groupValues[1]}، ضمن أو أقل من وتيرة ${m.groupValues[2]} المتوازنة (${m.groupValues[3]}). الرصيد المتبقي كافٍ وآمن."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "تم استهلاك ${m.groupValues[1]}، أسرع من وتيرة ${m.groupValues[2]} المتوازنة (${m.groupValues[3]}). بهذا المعدل قد ينفد الرصيد قبل موعد إعادة التعيين."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "الرصيد المتوقع المتوازن (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "خط الاستهلاك المتوازن (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "عرض اللقطة التاريخية v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR 3-form Ukrainian cardinal plural selector (one / few / many).
     */
    fun ukPlural(n: Int, one: String, few: String, many: String): String =
        ukPlural(n.toString(), one, few, many)

    fun ukPlural(n: String, one: String, few: String, many: String): String {
        val v = n.toLongOrNull()?.let { kotlin.math.abs(it) } ?: 0L
        val mod100 = v % 100L
        val mod10 = v % 10L
        val form = when {
            mod10 == 1L && mod100 != 11L -> one
            mod10 in 2L..4L && mod100 !in 12L..14L -> few
            else -> many
        }
        return "$n $form"
    }

    val patternRulesUk: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} крок." },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> ukPlural(m.groupValues[1], "помилка", "помилки", "помилок") },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} пропущ." },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} с тому" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} хв тому" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} год тому" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} д тому" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${ukPlural(m.groupValues[1], "файл готовий", "файли готові", "файлів готово")} · Оберіть призначення" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> ukPlural(m.groupValues[1], "файл", "файли", "файлів") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> ukPlural(m.groupValues[1], "робочий простір", "робочі простори", "робочих просторів") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> ukPlural(m.groupValues[1], "субагент працює", "субагенти працюють", "субагентів працює") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> ukPlural(m.groupValues[1], "субагент", "субагенти", "субагентів") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${ukPlural(m.groupValues[1], "фонове завдання працює", "фонові завдання працюють", "фонових завдань працює")} (${ukPlural(m.groupValues[2], "постійне", "постійні", "постійних")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> ukPlural(m.groupValues[1], "фонове завдання працює", "фонові завдання працюють", "фонових завдань працює") },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> ukPlural(m.groupValues[1], "завдання виконується", "завдання виконуються", "завдань виконується") },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> ukPlural(m.groupValues[1], "артефакт", "артефакти", "артефактів") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> ukPlural(m.groupValues[1], "виклик інструмента", "виклики інструментів", "викликів інструментів") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${ukPlural(m.groupValues[1], "крок", "кроки", "кроків")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> ukPlural(m.groupValues[1], "крок", "кроки", "кроків") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> ukPlural(m.groupValues[1], "крок", "кроки", "кроків") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> ukPlural(m.groupValues[1], "раунд", "раунди", "раундів") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> ukPlural(m.groupValues[1], "вибірка", "вибірки", "вибірок") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> ukPlural(m.groupValues[1], "модель", "моделі", "моделей") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Пік ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> ukPlural(m.groupValues[1], "активний день", "активні дні", "активних днів") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> ukPlural(m.groupValues[1], "чат", "чати", "чатів") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> ukPlural(m.groupValues[1], "параметр", "параметри", "параметрів") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> ukPlural(m.groupValues[1], "збіг", "збіги", "збігів") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} активних" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} потребують уваги" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Дошка #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Надсилання" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Деталі використання · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Аналіз темпу · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (гілка)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Наживо · ${ukPlural(m.groupValues[1], "повідомлення", "повідомлення", "повідомлень")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[${ukPlural(m.groupValues[1], "зображення", "зображення", "зображень")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "повторено ${ukPlural(m.groupValues[1], "раз", "рази", "разів")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(повторено ${ukPlural(m.groupValues[1], "раз", "рази", "разів")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Спроба ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Розділ ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Частина ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Крок ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Раунд ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Виконання кроку ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Виконання фонових завдань (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Виконання: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Ця сесія (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Інші сесії (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${ukPlural(m.groupValues[1], "рядок", "рядки", "рядків")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> ukPlural(m.groupValues[1], "рядок", "рядки", "рядків") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Використано ${m.groupValues[1]}, у межах або нижче рівномірного темпу для ${m.groupValues[2]} (${m.groupValues[3]}). Запас квоти безпечний."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Використано ${m.groupValues[1]}, швидше за рівномірний темп для ${m.groupValues[2]} (${m.groupValues[3]}). За такого темпу квота може вичерпатися до скидання."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Очікуваний залишок (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Орієнтир витрат (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Перегляд знімка v${m.groupValues[1]}" }
        )
    }

    /**
     * CLDR Hebrew cardinal plural selector (one / two / other).
     * Always formats with Western digits (`0-9`).
     */
    fun hePlural(n: Long, one: String, two: String, other: String): String {
        val absN = kotlin.math.abs(n)
        return when (absN) {
            1L -> one
            2L -> two
            else -> other
        }
    }

    fun hePlural(n: Int, one: String, two: String, other: String): String =
        hePlural(n.toLong(), one, two, other)

    private fun hePluralCount(n: String, one: String, two: String, otherUnit: String): String {
        val v = n.toLongOrNull() ?: 0L
        return hePlural(v, one, two, "$n $otherUnit")
    }

    val patternRulesHe: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} שלבים" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} נכשלו" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} דולגו" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "לפני ${m.groupValues[1]} שנ׳" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "לפני ${m.groupValues[1]} ד׳" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "לפני ${m.groupValues[1]} ש׳" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "לפני ${m.groupValues[1]} י׳" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${hePluralCount(m.groupValues[1], "קובץ אחד מוכן", "2 קבצים מוכנים", "קבצים מוכנים")} · בחירת יעד" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> hePluralCount(m.groupValues[1], "קובץ אחד", "2 קבצים", "קבצים") },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> hePluralCount(m.groupValues[1], "סביבת עבודה אחת", "2 סביבות עבודה", "סביבות עבודה") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> hePluralCount(m.groupValues[1], "תת-סוכן אחד פועל", "2 תת-סוכנים פועלים", "תת-סוכנים פועלים") },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> hePluralCount(m.groupValues[1], "תת-סוכן אחד", "2 תת-סוכנים", "תת-סוכנים") },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${hePluralCount(m.groupValues[1], "משימת רקע אחת פעילה", "2 משימות רקע פעילות", "משימות רקע פעילות")} (${hePluralCount(m.groupValues[2], "שירות קבוע אחד", "2 שירותים קבועים", "שירותים קבועים")})" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> hePluralCount(m.groupValues[1], "משימת רקע אחת פעילה", "2 משימות רקע פעילות", "משימות רקע פעילות") },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> hePluralCount(m.groupValues[1], "משימה אחת בביצוע", "2 משימות בביצוע", "משימות בביצוע") },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> hePluralCount(m.groupValues[1], "תוצר אחד", "2 תוצרים", "תוצרים") },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> hePluralCount(m.groupValues[1], "קריאת כלי אחת", "2 קריאות כלי", "קריאות כלי") },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים")} · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים") },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> hePluralCount(m.groupValues[1], "שלב אחד", "2 שלבים", "שלבים") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> hePluralCount(m.groupValues[1], "סבב אחד", "2 סבבים", "סבבים") },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> hePluralCount(m.groupValues[1], "דגימה אחת", "2 דגימות", "דגימות") },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> hePluralCount(m.groupValues[1], "מודל אחד", "2 מודלים", "מודלים") },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "שיא ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> hePluralCount(m.groupValues[1], "יום פעיל אחד", "יומיים פעילים", "ימים פעילים") },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> hePluralCount(m.groupValues[1], "שיחה אחת", "2 שיחות", "שיחות") },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> hePluralCount(m.groupValues[1], "פרמטר אחד", "2 פרמטרים", "פרמטרים") },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> hePluralCount(m.groupValues[1], "התאמה אחת", "2 התאמות", "התאמות") },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} פעילים" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} דורשים תשומת לב" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "לוח \u2066#${m.groupValues[1].trim()}\u2069" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · בהעלאה" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "פירוט שימוש · \u2066${m.groupValues[1].trim()}\u2069" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "ניתוח קצב שימוש · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (Branch)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Live · ${hePluralCount(m.groupValues[1], "הודעה אחת", "2 הודעות", "הודעות")}" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[כולל ${hePluralCount(m.groupValues[1], "תמונה אחת", "2 תמונות", "תמונות")}]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "נוסה שוב ${hePluralCount(m.groupValues[1], "פעם אחת", "פעמיים", "פעמים")}" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(נוסה שוב ${hePluralCount(m.groupValues[1], "פעם אחת", "פעמיים", "פעמים")})" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "ניסיון ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "פרק ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "חלק ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "שלב ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "סבב ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "מבצע את שלב ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "מריץ משימות רקע (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "מבצע: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "השיחה הזו (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "שיחות אחרות (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${hePluralCount(m.groupValues[1], "שורה אחת", "2 שורות", "שורות")})" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> hePluralCount(m.groupValues[1], "שורה אחת", "2 שורות", "שורות") },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "נוצלו ${m.groupValues[1]}, בקצב אחיד או מתחת לקו הייחוס של ${m.groupValues[2]} (${m.groupValues[3]}). היתרה בטוחה ומספיקה."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "נוצלו ${m.groupValues[1]}, מהר מקו הייחוס האחיד של ${m.groupValues[2]} (${m.groupValues[3]}). בקצב זה המכסה עלולה להיגמר לפני האיפוס."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "יתרה צפויה בקצב אחיד (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "קו ייחוס לשימוש (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "צפייה בתצלום מצב v${m.groupValues[1]}" }
        )
    }

    val patternRulesMs: List<L10n.PatternRule> by lazy {
        listOf(
        // 步骤清单进度胶囊
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*步$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*失败$""")) { m -> "${m.groupValues[1]} gagal" },
        L10n.PatternRule(Regex("""^(\d+)\s*跳过$""")) { m -> "${m.groupValues[1]} dilangkau" },
        // 时间相对描述
        L10n.PatternRule(Regex("""^(\d+)\s*秒前$""")) { m -> "${m.groupValues[1]} saat lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*分钟前$""")) { m -> "${m.groupValues[1]} min lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*小时前$""")) { m -> "${m.groupValues[1]} jam lalu" },
        L10n.PatternRule(Regex("""^(\d+)\s*天前$""")) { m -> "${m.groupValues[1]} hr lalu" },

        // 数量与实体
        L10n.PatternRule(Regex("""^(\d+)\s*个文件待投递 · 选择去向$""")) { m -> "${m.groupValues[1]} fail sedia dihantar · Pilih destinasi" },
        L10n.PatternRule(Regex("""^(\d+)\s*个文件$""")) { m -> "${m.groupValues[1]} fail" },
        L10n.PatternRule(Regex("""^(\d+)\s*个工作区$""")) { m -> "${m.groupValues[1]} ruang kerja" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理运行中$""")) { m -> "${m.groupValues[1]} subejen berjalan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个子代理$""")) { m -> "${m.groupValues[1]} subejen" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中（(\d+) 个常驻）$""")) { m -> "${m.groupValues[1]} tugasan latar berjalan (${m.groupValues[2]} kekal)" },
        L10n.PatternRule(Regex("""^(\d+)\s*个后台任务运行中$""")) { m -> "${m.groupValues[1]} tugasan latar berjalan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个任务正在执行$""")) { m -> "${m.groupValues[1]} tugasan sedang dijalankan" },
        L10n.PatternRule(Regex("""^(\d+)\s*个产物$""")) { m -> "${m.groupValues[1]} artifak" },
        L10n.PatternRule(Regex("""^(\d+)\s*次工具调用$""")) { m -> "${m.groupValues[1]} panggilan alat" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤 · (.*)$""")) { m -> "${m.groupValues[1]} langkah · ${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*步骤$""")) { m -> "${m.groupValues[1]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*步$""")) { m -> "${m.groupValues[1]} langkah" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮$""")) { m -> "${m.groupValues[1]} pusingan" },
        L10n.PatternRule(Regex("""^(\d+)\s*轮采样$""")) { m -> "${m.groupValues[1]} sampel" },
        L10n.PatternRule(Regex("""^(\d+)\s*款模型$""")) { m -> "${m.groupValues[1]} model" },
        L10n.PatternRule(Regex("""^峰值\s+(.+)$""")) { m -> "Puncak ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^(\d+)\s*活跃日$""")) { m -> "${m.groupValues[1]} hari aktif" },
        L10n.PatternRule(Regex("""^(\d+)\s*会话$""")) { m -> "${m.groupValues[1]} sembang" },
        L10n.PatternRule(Regex("""^(\d+)\s*参数$""")) { m -> "${m.groupValues[1]} parameter" },
        L10n.PatternRule(Regex("""^(\d+)\s*处$""")) { m -> "${m.groupValues[1]} padanan" },
        L10n.PatternRule(Regex("""^(\d+)/(\d+)\s*活跃$""")) { m -> "${m.groupValues[1]}/${m.groupValues[2]} aktif" },
        L10n.PatternRule(Regex("""^(\d+)\s*待关注$""")) { m -> "${m.groupValues[1]} perlukan perhatian" },

        // 前缀与后缀
        L10n.PatternRule(Regex("""^#(.*?)\s*看板$""")) { m -> "Papan #${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*· 上传中$""")) { m -> "${m.groupValues[1].trim()} · Memuat naik" },
        L10n.PatternRule(Regex("""^(.*?)\s*用量明细$""")) { m -> "Butiran Penggunaan · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*消耗节奏分析$""")) { m -> "Analisis Kadar · ${m.groupValues[1].trim()}" },
        L10n.PatternRule(Regex("""^(.*?)\s*\(分支\)$""")) { m -> "${m.groupValues[1].trim()} (cabang)" },
        L10n.PatternRule(Regex("""^Live · 共 (\d+) 条消息$""")) { m -> "Langsung · ${m.groupValues[1]} mesej" },
        L10n.PatternRule(Regex("""^\[包含 (\d+) 张图片\]$""")) { m -> "[Termasuk ${m.groupValues[1]} imej]" },
        L10n.PatternRule(Regex("""^已重试 (\d+) 次$""")) { m -> "dicuba semula ${m.groupValues[1]} kali" },
        L10n.PatternRule(Regex("""^\(已重试 (\d+) 次\)$""")) { m -> "(dicuba semula ${m.groupValues[1]} kali)" },
        L10n.PatternRule(Regex("""^尝试 (\d+)/(\d+)$""")) { m -> "Cubaan ${m.groupValues[1]}/${m.groupValues[2]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 章节$""")) { m -> "Bab ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 段$""")) { m -> "Bahagian ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 步$""")) { m -> "Langkah ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^第 (\d+) 轮$""")) { m -> "Pusingan ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^正在执行第 (\d+) 步\.\.\.$""")) { m -> "Menjalankan langkah ${m.groupValues[1]}..." },
        L10n.PatternRule(Regex("""^正在执行后台任务 \((\d+)\)\.\.\.$""")) { m -> "Menjalankan tugasan latar (${m.groupValues[1]})..." },
        L10n.PatternRule(Regex("""^正在执行:\s*(.*)$""")) { m -> "Menjalankan: ${m.groupValues[1]}" },
        L10n.PatternRule(Regex("""^当前会话任务 \((\d+)\)$""")) { m -> "Sesi ini (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^其他会话任务 \((\d+)\)$""")) { m -> "Sesi lain (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^\((\d+) 行\)$""")) { m -> "(${m.groupValues[1]} baris)" },
        L10n.PatternRule(Regex("""^(\d+) 行$""")) { m -> "${m.groupValues[1]} baris" },
        // 配额消耗节奏分析
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，低于或符合 (.+?)时间匀速基准线 \((.+?)\)。剩余额度充足，无需担心断粮。$""")) { m ->
            "Digunakan ${m.groupValues[1]}, menepati atau di bawah garis dasar sekata ${m.groupValues[2]} (${m.groupValues[3]}). Baki kuota masih mencukupi."
        },
        L10n.PatternRule(Regex("""^当前额度已消耗 (.+?)，快于 (.+?)时间匀速基准线 \((.+?)\)。若保持此速率可能在周期结束前提前耗尽。$""")) { m ->
            "Digunakan ${m.groupValues[1]}, lebih pantas daripada garis dasar sekata ${m.groupValues[2]} (${m.groupValues[3]}). Pada kadar ini kuota mungkin kehabisan sebelum set semula."
        },
        L10n.PatternRule(Regex("""^(.+?)匀速应剩 \(游标位\)$""")) { m -> "Baki jangkaan (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^(.+?)匀速应耗基准$""")) { m -> "Garis dasar penggunaan (${m.groupValues[1]})" },
        L10n.PatternRule(Regex("""^正在查看历史快照 v(\d+)$""")) { m -> "Melihat petikan v${m.groupValues[1]}" }
        )
    }

}
