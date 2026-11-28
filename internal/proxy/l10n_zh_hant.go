package proxy

import "bytes"

// Traditional Chinese (zh-Hant, Taiwan/HK technical terminology) localization layer
// for the Antigravity Desktop Workbench bundle (main.js).
// Mirrors the O(bundle size) single-pass architecture of l10n.go and l10n_ja.go so
// Traditional Chinese browser users receive authentic zh-Hant UI chrome with zero
// Simplified Chinese leakage.

var l10nExactPatchesZhHant = []staticReplacement{
	{old: []byte(`one:"less than a second",other:"less than {{count}} seconds"`), new: []byte(`one:"不到 1 秒",other:"不到 {{count}} 秒"`)},
	{old: []byte(`one:"1 second",other:"{{count}} seconds"`), new: []byte(`one:"1 秒",other:"{{count}} 秒"`)},
	{old: []byte(`halfAMinute:"half a minute"`), new: []byte(`halfAMinute:"半分鐘"`)},
	{old: []byte(`one:"less than a minute",other:"less than {{count}} minutes"`), new: []byte(`one:"不到 1 分鐘",other:"不到 {{count}} 分鐘"`)},
	{old: []byte(`one:"1 minute",other:"{{count}} minutes"`), new: []byte(`one:"1 分鐘",other:"{{count}} 分鐘"`)},
	{old: []byte(`one:"about 1 hour",other:"about {{count}} hours"`), new: []byte(`one:"約 1 小時",other:"約 {{count}} 小時"`)},
	{old: []byte(`one:"1 hour",other:"{{count}} hours"`), new: []byte(`one:"1 小時",other:"{{count}} 小時"`)},
	{old: []byte(`one:"1 day",other:"{{count}} days"`), new: []byte(`one:"1 天",other:"{{count}} 天"`)},
	{old: []byte(`one:"about 1 week",other:"about {{count}} weeks"`), new: []byte(`one:"約 1 週",other:"約 {{count}} 週"`)},
	{old: []byte(`one:"1 week",other:"{{count}} weeks"`), new: []byte(`one:"1 週",other:"{{count}} 週"`)},
	{old: []byte(`one:"about 1 month",other:"about {{count}} months"`), new: []byte(`one:"約 1 個月",other:"約 {{count}} 個月"`)},
	{old: []byte(`one:"1 month",other:"{{count}} months"`), new: []byte(`one:"1 個月",other:"{{count}} 個月"`)},
	{old: []byte(`one:"about 1 year",other:"about {{count}} years"`), new: []byte(`one:"約 1 年",other:"約 {{count}} 年"`)},
	{old: []byte(`one:"1 year",other:"{{count}} years"`), new: []byte(`one:"1 年",other:"{{count}} 年"`)},
	{old: []byte(`one:"over 1 year",other:"over {{count}} years"`), new: []byte(`one:"超過 1 年",other:"超過 {{count}} 年"`)},
	{old: []byte(`one:"almost 1 year",other:"almost {{count}} years"`), new: []byte(`one:"將近 1 年",other:"將近 {{count}} 年"`)},
	{old: []byte(`files:["file","files"],folders:["folder","folders"],edits:["file","files"],searches:["search","searches"],terminal:["command","commands"],tasks:["task","tasks"],web:["page","pages"],browser:["browser","browsers"],images:["image","images"],actions:["action","actions"],artifacts:["artifact","artifacts"]`),
		new: []byte(`files:["個檔案","個檔案"],folders:["個資料夾","個資料夾"],edits:["個檔案","個檔案"],searches:["次搜尋","次搜尋"],terminal:["條指令","條指令"],tasks:["項任務","項任務"],web:["個網頁","個網頁"],browser:["個瀏覽器","個瀏覽器"],images:["張圖片","張圖片"],actions:["項操作","項操作"],artifacts:["份成品","份成品"]`)},
	{old: []byte(`===1?"command":"commands"`), new: []byte(`===1?"條指令":"條指令"`)},
	{old: []byte(`{low:"Low",medium:"Medium",high:"High",max:"Max"}`), new: []byte(`{low:"低",medium:"中",high:"高",max:"最大"}`)},
	{old: []byte(`return"Narrow";case 3:return"Wide";default:return"Default"`), new: []byte(`return"窄版";case 3:return"寬版";default:return"預設"`)},
	{old: []byte("`Resets in ${"), new: []byte("`距離重設還有 ${")},
	{old: []byte(`a.length," projects"`), new: []byte(`a.length," 個專案"`)},
	{old: []byte("`System default (${"), new: []byte("`系統預設 (${")},
}

const l10nSettingsNavZhHant = `{Account:"帳號",General:"一般",Appearance:"外觀",Skin:"介面風格",Editor:"編輯器",Tab:"Tab 補全",Notifications:"通知",Customizations:"擴充與技能",App:"應用程式設定",Shortcuts:"快捷鍵",Models:"模型",Developer:"開發者",Browser:"瀏覽器","Provide Feedback":"意見回饋","意見回饋":"意見回饋"}`

var l10nPatchesZhHant = []l10nPatch{
	rx(`" ago"`, `"in "\+(\w+):(\w+)\+" ago"`, `${1}+"後":${2}+"前"`),
	rx(`"Running":"running"`, `(\w+)=(\w+)\?(\w+)\?"Running":"running":(\w+)\?"Ran":"ran"`, `${1}=${2}?${3}?"執行中":"執行中":${4}?"已執行":"已執行"`),
	rx(`.label]`, `(\.map\(\w+=>\[\w+\.screen,\w+\.label\]\)(?:\);|,\["Provide Feedback"[^\]]*\]\]\);)function \w+\((\w+)\)\{return )(\w+)\.get\(\w+\)\?\?\w+\}`, `${1}`+l10nSettingsNavZhHant+`[${2}]??${3}.get(${2})??${2}}`),
	rx(`"file":"files"} changed`, `(\$\{\w+\}) \$\{\w+===1\?"file":"files"\} changed`, `${1} 個檔案已變更`),
	rx(`"Thinking for "`, `"Thinking for ",(Math\.max\(1,\w+\)),"s"`, `"思考 ",${1}," 秒"`),

	tpl("Thought for {}s", "已思考 {1} 秒"),
	tpl("Worked for {}", "已執行 {1}"),
	tpl("See {} more", "展開其餘 {1} 項"),
	tpl("See all ({})", "檢視全部 ({1})"),
	tpl("Show finished ({})", "顯示已完成 ({1})"),
	tpl("Send all ({})", "全部傳送 ({1})"),
	tpl("Send now: {}", "立即傳送: {1}"),
	tpl(`Searched for "{}"`, `已搜尋「{1}」`),
	tpl("Searched for files: {}", "已搜尋檔案: {1}"),
	tpl(`Code search: "{}"`, `程式碼搜尋: 「{1}」`),
	tpl(`Internal search: "{}"`, `內部搜尋: 「{1}」`),
	tpl("Listed directory {}", "已列出目錄 {1}"),
	tpl(`Browser task: "{}"`, `瀏覽器任務: 「{1}」`),
	tpl("Opened browser: {}", "已開啟瀏覽器: {1}"),
	tpl(`Searched web: "{}"`, `已搜尋網路: 「{1}」`),
	tpl("Invoked subagent: {}", "已呼叫子代理: {1}"),
	tpl(`Generated image: "{}"`, `已產生圖片: 「{1}」`),
	tpl("Used tool: {}", "已使用工具: {1}"),
	tpl("Exit code {}", "結束代碼 {1}"),
	tpl("Working directory: {}", "工作目錄: {1}"),
	tpl("Waiting for command completion (up to {} seconds)", "正在等待指令執行完成（最多 {1} 秒）"),
	tpl("Question {} of {}", "問題 {1} / {2}"),
	tpl("Forked from {}", "分支自 {1}"),
	tpl("View Diff for {}", "檢視 {1} 的差異"),
	tpl("Open conversation {}", "開啟對話 {1}"),
	tpl("Mark all {} conversations as read", "將全部 {1} 則對話標記為已讀"),
	tpl("Load {} earlier steps", "載入更早的 {1} 個步驟"),
	tpl("Load {} later steps", "載入後續的 {1} 個步驟"),
	tpl("Model unavailable, retrying in {}s{}", "模型暫時不可用，{1} 秒後重試{2}"),
	tpl("Model unavailable, retrying{}", "模型暫時不可用，正在重試{1}"),
	tpl("Deleted workspace {}", "已刪除工作區 {1}"),
	tpl("Delete workspace {}", "刪除工作區 {1}"),
	tpl("Pushed to {}.", "已推送至 {1}。"),
	tpl("Committed to {}.", "已提交至 {1}。"),
	tpl("Push {} commit{} to {}", "推送 {1} 筆提交至 {3}"),
	tpl("Pushed {} commit{} to {}.", "已推送 {1} 筆提交至 {3}。"),
	tpl("Artifacts ({} Files for Conversation)", "成品檔案（共 {1} 個檔案）"),
	tpl("Process exited with code {}.", "程序已結束，結束代碼 {1}。"),
	tpl("Exited with code {}.", "已結束，結束代碼 {1}。"),
	tpl("Executing task: {}", "正在執行任務: {1}"),
	tpl(`Creating workspace "{}"...`, `正在建立工作區「{1}」...`),
	tpl("Cost summary: {}", "消耗摘要: {1}"),
}

var l10nAnywhereZhHant = map[string]string{
	"(no file changes detected)":              "（未偵測到檔案變更）",
	", / for actions":                         "，/ 觸發指令",
	"Accept Step":                             "接受此步驟",
	"Action required":                         "需要處理",
	"Add Context":                             "新增上下文",
	"Add Folder":                              "新增資料夾",
	"Add MCP":                                 "新增 MCP",
	"Add MCP Servers":                         "新增 MCP 伺服器",
	"Add Model":                               "新增模型",
	"Add Terminal":                            "新增終端機",
	"Add Workspace":                           "新增工作區",
	"Add context":                             "新增上下文",
	"Add to Chat":                             "加入對話",
	"Add to Chat/Quote":                       "引用至對話",
	"Added (Staged)":                          "已加入（已暫存）",
	"Advanced Settings":                       "進階設定",
	"Agent Behavior":                          "代理行為",
	"Agent Settings":                          "代理設定",
	"All Workspaces":                          "所有工作區",
	"Allow List Terminal Commands":            "終端機指令允許清單",
	"Allow Once":                              "僅允許此次",
	"Allow once":                              "僅允許此次",
	"Always Allow":                            "一律允許",
	"Always Ask":                              "每次詢問",
	"Always Proceed":                          "一律繼續",
	"Always run":                              "一律執行",
	"Application Settings":                    "應用程式設定",
	"Approve Command":                         "審批指令",
	"Approve File Edit":                       "審批檔案修改",
	"Archive / Restore":                       "封存 / 復原",
	"Archive This Conversation":               "封存此對話",
	"Archive Workspace":                       "封存工作區",
	"Archive conversation":                    "封存對話",
	"Archive project":                         "封存專案",
	"Archive this conversation":               "封存此對話",
	"Archive workspace":                       "封存工作區",
	"Archived Only":                           "僅顯示已封存",
	"Artifact Viewer":                         "成品檢視器",
	"Automation":                              "自動化",
	"Automations":                             "自動化任務",
	"Ask anything, @ to mention":              "輸入任意內容，@ 提及",
	"Ask anything, @ to mention, / for actions": "輸入任意內容，@ 提及，/ 觸發指令",
	"Ask every time":                          "每次確認",
	"Ask first":                               "執行前先詢問",
	"Auto (detected)":                         "自動偵測 (Auto)",
	"Auto-Expand Changes Overview":            "自動展開變更概覽",
	"Auto-Open Edited Files":                  "自動開啟已編輯的檔案",
	"Automatic Check for Updates":             "自動檢查更新",
	"Autonomous Mode":                         "自主模式",
	"Autonomous mode":                         "自主模式",
	"Available AI Credits":                    "可用 AI 點數",
	"Background Task Output":                  "背景任務輸出",
	"Background Tasks":                        "背景任務",
	"Branch Changes":                          "分支變更",
	"Browser Settings":                        "瀏覽器設定",
	"Browser Task":                            "瀏覽器任務",
	"Cancel All Tasks":                        "取消所有任務",
	"Cancel Task":                             "取消任務",
	"Cancel recording":                        "取消錄音",
	"Cancel step":                             "取消步驟",
	"Chat Settings":                           "對話設定",
	"Check for Updates":                       "檢查更新",
	"Claude and GPT Models":                   "Claude 與 GPT 模型",
	"Claude and GPT models":                   "Claude 與 GPT 模型",
	"Clear Search":                            "清除搜尋",
	"Clear filter":                            "清除篩選",
	"Clear search":                            "清除搜尋",
	"Close Settings":                          "關閉設定",
	"Close Tab":                               "關閉分頁",
	"Close Terminal Tab":                      "關閉終端機分頁",
	"Close panel":                             "關閉面板",
	"Close sidebar":                           "關閉側邊欄",
	"Code Search":                             "程式碼搜尋",
	"Collapse All":                            "全部收合",
	"Collapse All Diffs":                      "收合所有差異",
	"Collapse All Folders":                    "收合所有資料夾",
	"Collapse sidebar":                        "收合側邊欄",
	"Command Palette":                         "指令面板",
	"Commit and Push":                         "提交並推送",
	"Commit succeeded":                        "提交成功",
	"Continue Response":                       "繼續回應",
	"Conversation Archived":                   "對話已封存",
	"Conversation History":                    "對話紀錄",
	"Conversation ID":                         "對話 ID",
	"Conversation Name":                       "對話名稱",
	"Conversation Width":                      "對話寬度",
	"Copy Command":                            "複製指令",
	"Copy Content":                            "複製內容",
	"Copy Conversation ID":                    "複製對話 ID",
	"Copy File Name":                          "複製檔案名稱",
	"Copy File Path":                          "複製檔案路徑",
	"Copy Image":                              "複製圖片",
	"Copy Link":                               "複製連結",
	"Copy Path":                               "複製路徑",
	"Copy code":                               "複製程式碼",
	"Copy conversation markdown":              "複製對話 Markdown",
	"Copy output":                             "複製輸出",
	"Copy thinking":                           "複製思考過程",
	"Create Folder":                           "新增資料夾",
	"Create New Project":                      "建立新專案",
	"Create Project":                          "建立專案",
	"Create a Project":                        "建立專案",
	"Creating terminal...":                    "正在建立終端機...",
	"Current Workspace":                       "目前工作區",
	"Current workspace":                       "目前工作區",
	"Customizations & Skills":                 "擴充與技能",
	"Daily Limit Remaining":                   "每日剩餘額度",
	"Danger Zone":                             "危險區域",
	"Danger zone":                             "危險區域",
	"Dark Theme":                              "深色主題",
	"Delete Conversation":                     "刪除對話",
	"Delete MCP Server":                       "刪除 MCP 伺服器",
	"Delete Permanently":                      "永久刪除",
	"Delete Project":                          "刪除專案",
	"Delete Skill":                            "刪除技能",
	"Delete Task":                             "刪除任務",
	"Delete Terminal":                         "刪除終端機",
	"Delete Workspace":                        "刪除工作區",
	"Delete conversation":                     "刪除對話",
	"Delete project":                          "刪除專案",
	"Delete workspace":                        "刪除工作區",
	"Deny List Terminal Commands":             "終端機指令封鎖清單",
	"Discard Changes":                         "捨棄變更",
	"Discard unstaged changes":                "捨棄未暫存變更",
	"Display Options":                         "顯示選項",
	"Expand All":                              "全部展開",
	"Expand sidebar":                          "展開側邊欄",
	"Five Hour Limit Remaining":               "5 小時剩餘額度",
	"Gemini Models":                           "Gemini 模型",
	"General Settings":                        "一般設定",
	"Keyboard Shortcuts":                      "鍵盤快捷鍵",
	"Light Theme":                             "淺色主題",
	"Local Computer":                          "本機電腦",
	"Local Machine":                           "本機電腦",
	"Main Agent":                              "主智能體",
	"Mark as Read":                            "標記為已讀",
	"Mark as Unread":                          "標記為未讀",
	"More options":                            "更多選項",
	"More Options":                            "更多選項",
	"New Conversation":                        "新增對話",
	"New conversation":                        "新增對話",
	"New Conversation in Project":             "在專案中新增對話",
	"New conversation in project":             "在專案中新增對話",
	"New Conversation in Workspace":           "在工作區中新增對話",
	"New Workspace":                           "新增工作區",
	"Loading customizations...":               "正在載入擴充與技能...",
	"Refresh customizations":                  "重新整理擴充與技能",
	"Search automations...":                   "搜尋自動化任務...",
	"Search customizations...":                "搜尋擴充與技能...",
	"Start Automation":                        "啟動自動化任務",
	"This Computer":                           "這部電腦",
	"This computer":                           "這部電腦",
	"No Model Selected":                       "未選擇模型",
	"No Models Available":                     "無可用模型",
	"No Project":                              "無專案",
	"No conversations yet":                    "暫無對話",
	"Open in Editor":                          "在編輯器中開啟",
	"Open Terminal":                           "開啟終端機",
	"Pin Conversation":                        "釘選對話",
	"Pin conversation":                        "釘選對話",
	"Pin this conversation":                   "釘選此對話",
	"Project options":                         "專案設定",
	"Project Settings":                        "專案設定",
	"Provide Feedback":                        "意見回饋",
	"Recent Conversations":                    "最近對話",
	"Rename Conversation":                     "重新命名對話",
	"Rename conversation":                     "重新命名對話",
	"Search conversations":                    "搜尋對話",
	"Search Conversations":                    "搜尋對話",
	"Search...":                               "搜尋...",
	"Select Model":                            "選擇模型",
	"Select Project":                          "選擇專案",
	"Select Workspace":                        "選擇工作區",
	"Send Message":                            "傳送訊息",
	"Stop All Subagents":                      "停止所有子代理",
	"Stop Subagent":                           "停止子代理",
	"Stop Task":                               "停止任務",
	"Stop execution":                          "停止執行",
	"Strict Mode":                             "嚴格模式",
	"System Prompt":                           "系統提示詞",
	"Terminal Commands":                       "終端機指令",
	"Terms of Service":                        "服務條款",
	"Thinking Process":                        "思考過程",
	"Thinking...":                             "思考中...",
	"Toggle Sidebar":                          "切換側邊欄",
	"Toggle Terminal":                         "切換終端機",
	"Tool Permissions":                        "工具權限",
	"Turbo Mode":                              "全自動模式",
	"Turbo mode":                              "全自動模式",
	"Undo To Here":                            "復原至此處",
	"Unpin This Conversation":                 "取消釘選此對話",
	"Unpin this conversation":                 "取消釘選此對話",
	"Untitled Conversation":                   "未命名對話",
	"Update Available":                        "有可用更新",
	"View Usage":                              "檢視用量",
	"Weekly Limit Remaining":                  "每週剩餘額度",
	"Workspace Actions":                       "工作區操作",
	"Workspace Settings":                      "工作區設定",
	"Write a comment...":                      "輸入註解...",
	"You have hit your 5-hour limit.":         "您已達到 5 小時額度上限。",
	"You have hit your weekly limit.":         "您已達到每週額度上限。",
	"Your Plan":                               "目前方案",
	"Your Plan:":                              "目前方案：",
	"Your quota for this model is running low.": "此模型的剩餘額度偏低。",
	"Zoom In":                                 "放大",
	"Zoom Out":                                "縮小",
}

var l10nUIPropZhHant = map[string]string{
	"About":          "關於",
	"Account":        "帳號",
	"Actions":        "操作",
	"Activity":       "活動",
	"Agents":         "智能體",
	"All":            "全部",
	"Allow":          "允許",
	"Amend":          "修正提交 (Amend)",
	"Antigravity":    "Multigravity",
	"App":            "應用程式設定",
	"Appearance":     "外觀",
	"Application":    "應用程式設定",
	"Approval":       "待審批",
	"Approve":        "核准",
	"Archive":        "封存",
	"Artifacts":      "成品",
	"Automations":    "自動化",
	"Back":           "返回",
	"Background":     "背景",
	"Block":          "封鎖",
	"Browser":        "瀏覽器",
	"Cancel":         "取消",
	"Changes":        "變更",
	"Clear":          "清除",
	"Close":          "關閉",
	"Cloud":          "雲端",
	"Commands":       "指令",
	"Commit":         "提交",
	"Completed":      "已完成",
	"Confirm":        "確認",
	"Conversations":  "所有對話",
	"Copied":         "已複製",
	"Copied!":        "已複製！",
	"Copy":           "複製",
	"Custom":         "自訂",
	"Customizations": "擴充與技能",
	"Customize":      "自訂",
	"Daily":          "每日",
	"Dark":           "深色",
	"Default":        "預設",
	"Delete":         "刪除",
	"Deny":           "拒絕",
	"Description":    "說明",
	"Developer":      "開發者",
	"Disabled":       "已停用",
	"Discard":        "捨棄",
	"Display":        "顯示",
	"Documents":      "文件",
	"Done":           "完成",
	"Edit":           "編輯",
	"Editor":         "編輯器",
	"Enabled":        "已啟用",
	"Execution":      "執行",
	"Failed":         "失敗",
	"Fast":           "快速",
	"Feedback":       "意見回饋",
	"Files":          "檔案",
	"Filter":         "篩選",
	"Folders":        "資料夾",
	"Fork":           "分支",
	"General":        "一般",
	"Generating...":  "產生中...",
	"Global":         "全域",
	"High":           "高",
	"Hourly":         "每小時",
	"Installed":      "已安裝",
	"Interrupted":    "已中斷",
	"Knowledge":      "知識庫",
	"Light":          "淺色",
	"Local":          "本機",
	"Low":            "低",
	"Marketplace":    "市集",
	"Media":          "媒體",
	"Medium":         "中",
	"Model":          "模型",
	"Models":         "模型",
	"Monthly":        "每月",
	"Narrow":         "窄版",
	"None":           "無",
	"Normal":         "標準",
	"Notifications":  "通知",
	"OK":             "確定",
	"Open":           "開啟",
	"Overview":       "概覽",
	"Pin":            "釘選",
	"Plan":           "計畫",
	"Plugins":        "外掛程式",
	"Proceed":        "繼續執行 (Proceed)",
	"Project":        "專案",
	"Projects":       "專案",
	"Push":           "推送",
	"Queue":          "佇列",
	"Refresh":        "重新整理",
	"Refreshing":     "重新整理中...",
	"Refreshing...":  "重新整理中...",
	"Reject":         "拒絕",
	"Reload":         "重新載入",
	"Remaining":      "剩餘",
	"Rename":         "重新命名",
	"Restore":        "復原",
	"Retry":          "重試",
	"Review":         "檢視",
	"Rules":          "規則",
	"Running":        "執行中",
	"Save":           "儲存",
	"Search":         "搜尋",
	"Settings":       "系統設定",
	"Share":          "分享",
	"Shortcuts":      "快捷鍵",
	"Simplified":     "簡潔",
	"Skills":         "技能",
	"Slow":           "較慢",
	"Split":          "分割檢視",
	"Starting":       "啟動中",
	"Status":         "狀態",
	"Steps":          "步驟",
	"Stopped":        "已停止",
	"Subagents":      "子代理",
	"Submit":         "傳送",
	"Submitting...":  "傳送中...",
	"System":         "系統",
	"Tab":            "Tab 補全",
	"Telemetry":      "遙測",
	"Terminal":       "終端機",
	"Terminals":      "終端機列表",
	"Theme":          "主題",
	"Thinking":       "思考中",
	"Thinking...":    "思考中...",
	"Turbo":          "全自動 (Turbo)",
	"Unarchive":      "取消封存",
	"Uncommitted":    "未提交",
	"Undo":           "復原",
	"Unpin":          "取消釘選",
	"Upgrade":        "升級",
	"Uploads":        "上傳",
	"View":           "檢視",
	"Weekly":         "每週",
	"Wide":           "寬版",
	"Working":        "執行中...",
	"Working..":      "執行中...",
	"Working...":     "執行中...",
	"Workspace":      "工作區",
	"Worktree":       "工作樹",
}

var l10nHeaderPropZhHant = map[string]string{
	"Conversations": "所有對話",
	"Workspaces":    "工作區",
}

func applyL10nPatchesZhHant(data []byte) []byte {
	for _, p := range l10nExactPatchesZhHant {
		if bytes.Contains(data, p.old) {
			data = bytes.ReplaceAll(data, p.old, p.new)
		}
	}
	for _, p := range l10nPatchesZhHant {
		data = p.apply(data)
	}
	return data
}

func translateLiteralZhHant(data []byte, start, end int) (string, bool) {
	content := data[start+1 : end]
	if len(content) < 2 {
		return "", false
	}
	hantAny, inAny := l10nAnywhereZhHant[string(content)]
	hantProp, inProp := l10nUIPropZhHant[string(content)]
	hantHdr, inHdr := l10nHeaderPropZhHant[string(content)]
	if !inAny && !inProp && !inHdr {
		return "", false
	}
	ctx := literalContext(data, start, end)
	if ctx.call {
		return "", false
	}
	if inAny {
		return hantAny, true
	}
	if ctx.compare {
		return "", false
	}
	if inProp && (uiPropKeys[ctx.key] || ctx.child || ctx.tern) {
		return hantProp, true
	}
	if inHdr && ctx.key == "header" {
		return hantHdr, true
	}
	return "", false
}

func translateStringLiteralsZhHant(data []byte) []byte {
	var out []byte
	last := 0
	i := 0
	for i < len(data) {
		q := bytes.IndexByte(data[i:], '"')
		if q < 0 {
			break
		}
		start := i + q
		end := -1
		limit := start + l10nMaxLiteral
		if limit > len(data) {
			limit = len(data)
		}
		for j := start + 1; j < limit; j++ {
			c := data[j]
			if c == '\\' {
				j++
				continue
			}
			if c == '\n' {
				break
			}
			if c == '"' {
				end = j
				break
			}
		}
		if end > 0 {
			if zhHant, ok := translateLiteralZhHant(data, start, end); ok {
				if out == nil {
					out = make([]byte, 0, len(data)+len(data)/32)
				}
				out = append(out, data[last:start+1]...)
				out = append(out, zhHant...)
				last = end
				i = end + 1
				continue
			}
		}
		i = start + 1
	}
	if out == nil {
		return data
	}
	return append(out, data[last:]...)
}
