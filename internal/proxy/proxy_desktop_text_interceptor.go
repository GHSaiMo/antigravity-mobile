package proxy

import (
	"antigravity-mobile/internal/i18n"
)

func desktopTextInterceptorJS(lang string) string {
	const safeHooksJS = `
        const UNSAFE_SEL = "code, pre, textarea, input, script, style, [contenteditable='true'], [contenteditable=''], [role='textbox'], [role='combobox'], .monaco-editor, .prism-code";
        const UNSAFE_ATTR_SEL = "code, pre, script, style, .monaco-editor, .prism-code";
        function isSafeEl(el) {
          if (!el || el.nodeType !== 1) return false;
          if (el.isContentEditable) return false;
          if (typeof el.closest === "function" && el.closest(UNSAFE_SEL)) return false;
          return true;
        }
        function isSafeAttrEl(el) {
          if (!el || el.nodeType !== 1) return false;
          if (typeof el.closest === "function" && el.closest(UNSAFE_ATTR_SEL)) return false;
          return true;
        }
        const nvDesc = Object.getOwnPropertyDescriptor(Node.prototype, "nodeValue");
        if (nvDesc && nvDesc.set && nvDesc.configurable) {
          Object.defineProperty(Node.prototype, "nodeValue", {
            configurable: true,
            enumerable: nvDesc.enumerable,
            get: nvDesc.get,
            set: function(val) {
              if (this.nodeType === 3 && typeof val === "string" && isSafeEl(this.parentElement)) {
                val = translateText(val);
              }
              return nvDesc.set.call(this, val);
            }
          });
        }
        const tcDesc = Object.getOwnPropertyDescriptor(Node.prototype, "textContent");
        if (tcDesc && tcDesc.set && tcDesc.configurable) {
          Object.defineProperty(Node.prototype, "textContent", {
            configurable: true,
            enumerable: tcDesc.enumerable,
            get: tcDesc.get,
            set: function(val) {
              if (typeof val === "string" && val.length > 0 && val.length <= 520) {
                if ((this.nodeType === 1 && isSafeEl(this)) || (this.nodeType === 3 && isSafeEl(this.parentElement))) {
                  val = translateText(val);
                }
              }
              return tcDesc.set.call(this, val);
            }
          });
        }
        const origSetAttr = Element.prototype.setAttribute;
        Element.prototype.setAttribute = function(name, val) {
          if (typeof val === "string" && (name === "placeholder" || name === "title" || name === "aria-label") && isSafeAttrEl(this)) {
            val = translateText(val);
          }
          return origSetAttr.call(this, name, val);
        };`

	switch i18n.NormalizeLang(lang) {
	case i18n.LangZh:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic server-sent Chinese strings
      // (localizes quota, tier, and Mendel display strings arriving via /connect-websocket without touching code/composer)
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "输入任意内容，@ 提及，/ 触发指令",
          "Ask anything, @ to mention": "输入任意内容，@ 提及",
          ", / for actions": "，/ 触发指令",
          "No Model Selected": "未选择模型",
          "No Models Available": "无可用模型",
          "No models are available for your current project or organization.": "当前项目或组织暂无可用模型。",
          "No Project": "无项目",
          "Main Agent": "主智能体",
          "New Conversation": "新建会话",
          "New Workspace": "新建工作区",
          "Thinking...": "思考中...",
          "No conversations yet": "暂无会话",
          "Pinned Conversations": "置顶会话",
          "Search settings": "搜索设置",
          "Knowledge Work": "知识工作模式",
          "Simplified interface for research, writing, and everyday tasks.": "精简界面，适合调研、写作与日常任务。",
          "Software Engineering": "软件工程模式",
          "Full interface for coding, developer tools, and managing agents.": "完整界面，适合编程、开发工具与多智能体管理。",
          "Gemini Models": "Gemini 模型群",
          "Claude and GPT models": "Claude 与 GPT 模型群",
          "Weekly Limit Remaining": "每周剩余额度",
          "Five Hour Limit Remaining": "5 小时剩余额度",
          "You are subscribed to the best Google AI plan.": "您已订阅最高级别的 Google AI 套餐。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分组内的模型共享每周额度与 5 小时额度。额度按 Token 成本等比例消耗，因此任务越短或使用越经济的模型，额度可用越久。5 小时额度用于平滑整体需求、在所有用户间公平分配全球算力，而每周额度则与您的个人套餐直接挂钩。",
          "Manage project folders and settings.": "管理项目文件夹与设置。",
          "Manage workspace folders and settings.": "管理工作区文件夹与设置。",
          "Mcp Tools": "MCP 工具",
          "Run until the specified goal is completely finished.": "持续运行直到指定目标全部完成。",
          "Compact the conversation now (summarize history to free up the context window).": "立即压缩当前会话（总结历史以释放上下文窗口）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "按周期计划或一次性定时执行指令。",
          "Invoke a browser agent for web tasks.": "调用浏览器智能体执行网页任务。",
          "Plan carefully before executing a task.": "执行任务前先进行详细规划。",
          "Interview me to align on a plan.": "通过互动提问与我对齐方案细节。",
          "Invoke a team of agents to autonomously tackle large projects.": "调用智能体团队自主协作完成大型项目。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "保存纠正或配置，使智能体在后续任务中记住。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "启动深度思考、多视角规划与严格验证的复杂任务工作流。",
          "Design and create a scheduled background automation.": "设计并创建后台定时自动化任务。",
          "Manage plugins — install, enable, disable, or create plugins.": "管理插件——安装、启用、禁用或创建插件。",
          "Copy Project Name": "复制项目名称",
          "Copy Workspace Name": "复制工作区名称",
          "Project Settings": "项目设置",
          "Workspace Settings": "工作区设置",
          "Delete Project": "删除项目",
          "Delete Workspace": "删除工作区",
          "Archive Project": "归档项目",
          "Archive Workspace": "归档工作区",
          "Pin Project": "置顶项目",
          "Unpin Project": "取消置顶项目",
          "Pin Workspace": "置顶工作区",
          "Unpin Workspace": "取消置顶工作区",
          "Custom Order": "自定义排序",
          "Manual Order": "手动排序",
          "Sort Projects": "项目排序",
          "Sort Workspaces": "工作区排序",
          "Auto Pin": "自动置顶"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "天", hour: "小时", minute: "分钟", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) { // 'Y'
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "全部" : "部分";
              const kind = m[2] === "weekly" ? "每周" : "5 小时";
              return text.replace(tr, () => "您已使用" + amt + " " + kind + "额度，将在 " + fmtDur(m[3]) + " 后完全刷新。");
            }
            if ((m = reYourPlan.exec(tr))) {
              return text.replace(tr, () => "当前套餐：" + m[1]);
            }
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) { // 'M'
            return text.replace(tr, () => "该分组包含的模型：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) { // 'A'
            return text.replace(tr, () => "可用 AI 点数：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangZhHant:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Traditional Chinese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "輸入任意內容，@ 提及，/ 觸發指令",
          "Ask anything, @ to mention": "輸入任意內容，@ 提及",
          ", / for actions": "，/ 觸發指令",
          "No Model Selected": "未選擇模型",
          "No Models Available": "無可用模型",
          "No models are available for your current project or organization.": "目前專案或組織暫無可用模型。",
          "No Project": "無專案",
          "Main Agent": "主智能體",
          "New Conversation": "新增對話",
          "New Workspace": "新增工作區",
          "Thinking...": "思考中...",
          "No conversations yet": "暫無對話",
          "Pinned Conversations": "已釘選對話",
          "Search settings": "搜尋設定",
          "Knowledge Work": "知識工作模式",
          "Simplified interface for research, writing, and everyday tasks.": "精簡介面，適合調研、寫作與日常任務。",
          "Software Engineering": "軟體工程模式",
          "Full interface for coding, developer tools, and managing agents.": "完整介面，適合程式開發、開發工具與多代理管理。",
          "Gemini Models": "Gemini 模型群",
          "Claude and GPT models": "Claude 與 GPT 模型群",
          "Weekly Limit Remaining": "每週剩餘額度",
          "Five Hour Limit Remaining": "5 小時剩餘額度",
          "You are subscribed to the best Google AI plan.": "您已訂閱最高等級的 Google AI 方案。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "同一分組內的模型共享每週額度與 5 小時額度。額度按 Token 成本等比例消耗，因此任務越短或使用越經濟的模型，額度可用越久。5 小時額度用於平滑整體需求、在所有使用者間公平分配全球算力，而每週額度則與您的個人方案直接掛鉤。",
          "Manage project folders and settings.": "管理專案資料夾與設定。",
          "Manage workspace folders and settings.": "管理工作區資料夾與設定。",
          "Mcp Tools": "MCP 工具",
          "Run until the specified goal is completely finished.": "持續執行直到指定目標全部完成。",
          "Compact the conversation now (summarize history to free up the context window).": "立即壓縮目前對話（總結歷史以釋放上下文視窗）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "依週期排程或一次性定時執行指令。",
          "Invoke a browser agent for web tasks.": "呼叫瀏覽器代理執行網頁任務。",
          "Plan carefully before executing a task.": "執行任務前先進行詳細規劃。",
          "Interview me to align on a plan.": "透過互動提問與我對齊方案細節。",
          "Invoke a team of agents to autonomously tackle large projects.": "呼叫代理團隊自主協作完成大型專案。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "儲存糾正或設定，使代理在後續任務中記住。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "啟動深度思考、多視角規劃與嚴格驗證的複雜任務工作流。",
          "Design and create a scheduled background automation.": "設計並建立背景定時自動化任務。",
          "Manage plugins — install, enable, disable, or create plugins.": "管理外掛程式——安裝、啟用、停用或建立外掛程式。",
          "Copy Project Name": "複製專案名稱",
          "Copy Workspace Name": "複製工作區名稱",
          "Project Settings": "專案設定",
          "Workspace Settings": "工作區設定",
          "Delete Project": "刪除專案",
          "Delete Workspace": "刪除工作區",
          "Archive Project": "封存專案",
          "Archive Workspace": "封存工作區",
          "Pin Project": "釘選專案",
          "Unpin Project": "取消釘選專案",
          "Pin Workspace": "釘選工作區",
          "Unpin Workspace": "取消釘選工作區",
          "Custom Order": "自訂排序",
          "Manual Order": "手動排序",
          "Sort Projects": "專案排序",
          "Sort Workspaces": "工作區排序",
          "Auto Pin": "自動釘選"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "天", hour: "小時", minute: "分鐘", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "全部" : "部分";
              const kind = m[2] === "weekly" ? "每週" : "5 小時";
              return text.replace(tr, () => "您已使用" + amt + " " + kind + "額度，將在 " + fmtDur(m[3]) + " 後完全重新整理。");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "目前方案：" + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "該分組包含的模型：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "可用 AI 點數：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangJa:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Japanese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "何でも質問、@ でメンション、/ でコマンド",
          "Ask anything, @ to mention": "何でも質問、@ でメンション",
          ", / for actions": "、/ でコマンド",
          "No Model Selected": "モデル未選択",
          "No Models Available": "利用可能なモデルがありません",
          "No models are available for your current project or organization.": "現在のプロジェクトまたは組織で利用可能なモデルがありません。",
          "No Project": "プロジェクトなし",
          "Main Agent": "メインエージェント",
          "New Conversation": "新しい会話",
          "New Workspace": "新規ワークスペース",
          "Thinking...": "思考中...",
          "No conversations yet": "会話はまだありません",
          "Pinned Conversations": "ピン留めした会話",
          "Search settings": "設定を検索",
          "Knowledge Work": "ナレッジワーク",
          "Simplified interface for research, writing, and everyday tasks.": "調査・執筆・日常タスク向けのシンプルな画面。",
          "Software Engineering": "ソフトウェア開発",
          "Full interface for coding, developer tools, and managing agents.": "コーディング・開発ツール・エージェント管理向けのフル画面。",
          "Gemini Models": "Gemini モデル",
          "Claude and GPT models": "Claude・GPT モデル",
          "Weekly Limit Remaining": "週間残りクォータ",
          "Five Hour Limit Remaining": "5時間残りクォータ",
          "You are subscribed to the best Google AI plan.": "最上位の Google AI プランにご加入中です。",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "各グループ内のモデルは週間枠と5時間枠を共有します。クォータはトークンコストに応じて消費されるため、短いタスクやコスト効率の高いモデルを使うほど長持ちします。5時間枠は全体の需要を平準化し、週間枠はご利用プランに直接紐づきます。",
          "Manage project folders and settings.": "プロジェクトのフォルダと設定を管理します。",
          "Manage workspace folders and settings.": "ワークスペースのフォルダと設定を管理します。",
          "Mcp Tools": "MCP ツール",
          "Run until the specified goal is completely finished.": "指定した目標が完全に完了するまで実行し続けます。",
          "Compact the conversation now (summarize history to free up the context window).": "会話を今すぐ圧縮します（履歴を要約してコンテキスト枠を解放）。",
          "Run an instruction on a recurring schedule or as a one-time timer.": "定期スケジュールまたは1回限りのタイマーで指示を実行します。",
          "Invoke a browser agent for web tasks.": "Web タスク用にブラウザエージェントを起動します。",
          "Plan carefully before executing a task.": "タスクを実行する前に慎重に計画を立てます。",
          "Interview me to align on a plan.": "対話形式の質問で計画をすり合わせます。",
          "Invoke a team of agents to autonomously tackle large projects.": "エージェントチームを呼び出して大規模プロジェクトを自律的に進めます。",
          "Persist a correction or setup so the agent remembers it in future tasks.": "修正内容や設定を保存し、今後のタスクでエージェントが記憶できるようにします。",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "深い思考・多角的な計画・厳密な検証を行う高度なワークフローを実行します。",
          "Design and create a scheduled background automation.": "バックグラウンドの定期自動化タスクを設計・作成します。",
          "Manage plugins — install, enable, disable, or create plugins.": "プラグインのインストール・有効化・無効化・作成を管理します。",
          "Copy Project Name": "プロジェクト名をコピー",
          "Copy Workspace Name": "ワークスペース名をコピー",
          "Project Settings": "プロジェクト設定",
          "Workspace Settings": "ワークスペース設定",
          "Delete Project": "プロジェクトを削除",
          "Delete Workspace": "ワークスペースを削除",
          "Archive Project": "プロジェクトをアーカイブ",
          "Archive Workspace": "ワークスペースをアーカイブ",
          "Pin Project": "プロジェクトをピン留め",
          "Unpin Project": "プロジェクトのピン留め解除",
          "Pin Workspace": "ワークスペースをピン留め",
          "Unpin Workspace": "ワークスペースのピン留め解除",
          "Custom Order": "カスタム順",
          "Manual Order": "手動順",
          "Sort Projects": "プロジェクトの並び替え",
          "Sort Workspaces": "ワークスペースの並び替え",
          "Auto Pin": "自動ピン留め"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "日", hour: "時間", minute: "分", second: "秒" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "すべて" : "一部";
              const kind = m[2] === "weekly" ? "週間" : "5時間";
              return text.replace(tr, () => kind + "枠の" + amt + "を使用しました。" + fmtDur(m[3]) + "後に完全リセットされます。");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "現在のプラン：" + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "このグループのモデル：" + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "利用可能な AI クレジット：" + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangTr:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Turkish strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Her şeyi sor, bahsetmek için @, işlemler için /",
          "Ask anything, @ to mention": "Her şeyi sor, bahsetmek için @",
          ", / for actions": ", işlemler için /",
          "No Model Selected": "Model Seçilmedi",
          "No Models Available": "Kullanılabilir Model Yok",
          "No models are available for your current project or organization.": "Mevcut projeniz veya kuruluşunuz için kullanılabilir model yok.",
          "No Project": "Proje Yok",
          "Main Agent": "Ana Ajan",
          "New Conversation": "Yeni Sohbet",
          "New Workspace": "Yeni Çalışma Alanı",
          "Thinking...": "Düşünüyor...",
          "No conversations yet": "Henüz sohbet yok",
          "Pinned Conversations": "Sabitlenen Sohbetler",
          "Search settings": "Ayarlarda ara",
          "Knowledge Work": "Bilgi Çalışması",
          "Simplified interface for research, writing, and everyday tasks.": "Araştırma, yazma ve günlük görevler için sadeleştirilmiş arayüz.",
          "Software Engineering": "Yazılım Mühendisliği",
          "Full interface for coding, developer tools, and managing agents.": "Kodlama, geliştirici araçları ve ajan yönetimi için tam arayüz.",
          "Gemini Models": "Gemini Modelleri",
          "Claude and GPT models": "Claude ve GPT modelleri",
          "Weekly Limit Remaining": "Kalan Haftalık Kota",
          "Five Hour Limit Remaining": "Kalan 5 Saatlik Kota",
          "You are subscribed to the best Google AI plan.": "En üst düzey Google AI planına abonesiniz.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Her grup içindeki modeller haftalık ve 5 saatlik kotayı paylaşır. Kota, token maliyetiyle orantılı olarak tüketilir; bu nedenle kısa görevlerde veya daha verimli modellerde limitler daha uzun dayanır. 5 saatlik limit küresel kapasiteyi adil dağıtmak için talebi dengeler, haftalık limit ise doğrudan bireysel planınıza bağlıdır.",
          "Manage project folders and settings.": "Proje klasörlerini ve ayarlarını yönetin.",
          "Manage workspace folders and settings.": "Çalışma alanı klasörlerini ve ayarlarını yönetin.",
          "Mcp Tools": "MCP Araçları",
          "Run until the specified goal is completely finished.": "Belirtilen hedef tamamen tamamlanana kadar çalıştır.",
          "Compact the conversation now (summarize history to free up the context window).": "Sohbeti şimdi sıkıştır (bağlam penceresini boşaltmak için geçmişi özetle).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Bir talimatı yinelenen zamanlamada veya tek seferlik zamanlayıcıda çalıştır.",
          "Invoke a browser agent for web tasks.": "Web görevleri için tarayıcı ajanı başlat.",
          "Plan carefully before executing a task.": "Görevi yürütmeden önce dikkatlice planla.",
          "Interview me to align on a plan.": "Planı netleştirmek için bana sorular sor.",
          "Invoke a team of agents to autonomously tackle large projects.": "Büyük projeleri otonom çözmek için ajan ekibi başlat.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Ajanın gelecekteki görevlerde hatırlaması için düzeltmeyi veya kurulumu kaydet.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Derin düşünme, çoklu bakış açısı ve sıkı doğrulama içeren iş akışı çalıştır.",
          "Design and create a scheduled background automation.": "Zamanlanmış arka plan otomasyonu tasarla ve oluştur.",
          "Manage plugins — install, enable, disable, or create plugins.": "Eklentileri yönet — yükle, etkinleştir, devre dışı bırak veya oluştur.",
          "Copy Project Name": "Proje Adını Kopyala",
          "Copy Workspace Name": "Çalışma Alanı Adını Kopyala",
          "Project Settings": "Proje Ayarları",
          "Workspace Settings": "Çalışma Alanı Ayarları",
          "Delete Project": "Projeyi Sil",
          "Delete Workspace": "Çalışma Alanını Sil",
          "Archive Project": "Projeyi Arşivle",
          "Archive Workspace": "Çalışma Alanını Arşivle",
          "Pin Project": "Projeyi Sabitle",
          "Unpin Project": "Proje Sabitlemesini Kaldır",
          "Pin Workspace": "Çalışma Alanını Sabitle",
          "Unpin Workspace": "Çalışma Alanı Sabitlemesini Kaldır",
          "Custom Order": "Özel Sıra",
          "Manual Order": "Manuel Sıra",
          "Sort Projects": "Projeleri Sırala",
          "Sort Workspaces": "Çalışma Alanlarını Sırala",
          "Auto Pin": "Otomatik Sabitle"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "gün", hour: "saat", minute: "dakika", second: "saniye" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "tamamını" : "bir kısmını";
              const kind = m[2] === "weekly" ? "Haftalık" : "5 saatlik";
              return text.replace(tr, () => kind + " limitinizin " + amt + " kullandınız, " + fmtDur(m[3]) + " içinde tamamen yenilenecek.");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Planınız: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Bu gruptaki modeller: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Kullanılabilir AI kredisi: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangVi:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Vietnamese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Hỏi bất cứ điều gì, @ để nhắc đến, / cho thao tác",
          "Ask anything, @ to mention": "Hỏi bất cứ điều gì, @ để nhắc đến",
          ", / for actions": ", / cho thao tác",
          "No Model Selected": "Chưa chọn mô hình",
          "No Models Available": "Không có mô hình khả dụng",
          "No models are available for your current project or organization.": "Không có mô hình nào khả dụng cho dự án hoặc tổ chức hiện tại của bạn.",
          "No Project": "Không có dự án",
          "Main Agent": "Agent chính",
          "New Conversation": "Cuộc trò chuyện mới",
          "New Workspace": "Không gian làm việc mới",
          "Thinking...": "Đang suy nghĩ...",
          "No conversations yet": "Chưa có cuộc trò chuyện nào",
          "Pinned Conversations": "Cuộc trò chuyện đã ghim",
          "Search settings": "Tìm kiếm cài đặt",
          "Knowledge Work": "Công việc tri thức",
          "Simplified interface for research, writing, and everyday tasks.": "Giao diện tinh gọn cho nghiên cứu, viết lách và tác vụ hằng ngày.",
          "Software Engineering": "Kỹ thuật phần mềm",
          "Full interface for coding, developer tools, and managing agents.": "Giao diện đầy đủ cho lập trình, công cụ nhà phát triển và quản lý Agent.",
          "Gemini Models": "Mô hình Gemini",
          "Claude and GPT models": "Mô hình Claude và GPT",
          "Weekly Limit Remaining": "Hạn mức tuần còn lại",
          "Five Hour Limit Remaining": "Hạn mức 5 giờ còn lại",
          "You are subscribed to the best Google AI plan.": "Bạn đang đăng ký gói Google AI cao cấp nhất.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Trong mỗi nhóm, các mô hình dùng chung hạn mức tuần và hạn mức 5 giờ. Hạn mức tiêu thụ tỷ lệ thuận với chi phí token, nên tác vụ ngắn hơn hoặc mô hình tiết kiệm hơn sẽ dùng được lâu hơn. Hạn mức 5 giờ giúp phân bổ công bằng năng lực toàn cầu, còn hạn mức tuần gắn trực tiếp với gói cá nhân của bạn.",
          "Manage project folders and settings.": "Quản lý thư mục dự án và cài đặt.",
          "Manage workspace folders and settings.": "Quản lý thư mục không gian làm việc và cài đặt.",
          "Mcp Tools": "Công cụ MCP",
          "Run until the specified goal is completely finished.": "Chạy liên tục cho đến khi hoàn thành mục tiêu đã nêu.",
          "Compact the conversation now (summarize history to free up the context window).": "Nén cuộc trò chuyện ngay (tóm tắt lịch sử để giải phóng cửa sổ ngữ cảnh).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Chạy chỉ thị theo lịch định kỳ hoặc hẹn giờ một lần.",
          "Invoke a browser agent for web tasks.": "Gọi Agent trình duyệt cho tác vụ web.",
          "Plan carefully before executing a task.": "Lập kế hoạch cẩn thận trước khi thực thi tác vụ.",
          "Interview me to align on a plan.": "Đặt câu hỏi để thống nhất kế hoạch.",
          "Invoke a team of agents to autonomously tackle large projects.": "Gọi nhóm Agent tự chủ xử lý dự án lớn.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Lưu lại điều chỉnh hoặc thiết lập để Agent ghi nhớ cho các tác vụ sau.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Chạy quy trình lập trình hoặc nghiên cứu tư duy sâu, đa góc nhìn.",
          "Design and create a scheduled background automation.": "Thiết kế và tạo tác vụ tự động chạy nền theo lịch.",
          "Manage plugins — install, enable, disable, or create plugins.": "Quản lý plugin — cài đặt, bật, tắt hoặc tạo plugin.",
          "Copy Project Name": "Sao chép tên dự án",
          "Copy Workspace Name": "Sao chép tên không gian làm việc",
          "Project Settings": "Cài đặt dự án",
          "Workspace Settings": "Cài đặt không gian làm việc",
          "Delete Project": "Xóa dự án",
          "Delete Workspace": "Xóa không gian làm việc",
          "Archive Project": "Lưu trữ dự án",
          "Archive Workspace": "Lưu trữ không gian làm việc",
          "Pin Project": "Ghim dự án",
          "Unpin Project": "Bỏ ghim dự án",
          "Pin Workspace": "Ghim không gian làm việc",
          "Unpin Workspace": "Bỏ ghim không gian làm việc",
          "Custom Order": "Thứ tự tùy chỉnh",
          "Manual Order": "Thứ tự thủ công",
          "Sort Projects": "Sắp xếp dự án",
          "Sort Workspaces": "Sắp xếp không gian làm việc",
          "Auto Pin": "Tự động ghim"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "ngày", hour: "giờ", minute: "phút", second: "giây" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "toàn bộ" : "một phần";
              const kind = m[2] === "weekly" ? "tuần" : "5 giờ";
              return text.replace(tr, () => "Bạn đã dùng " + amt + " hạn mức " + kind + ", sẽ làm mới hoàn toàn sau " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Gói của bạn: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Các mô hình trong nhóm này: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Tín dụng AI khả dụng: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangKo:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Korean strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "무엇이든 물어보세요. @로 멘션, /로 작업 실행",
          "Ask anything, @ to mention": "무엇이든 물어보세요. @로 멘션",
          ", / for actions": ", /로 작업 실행",
          "No Model Selected": "선택된 모델 없음",
          "No Models Available": "사용 가능한 모델 없음",
          "No models are available for your current project or organization.": "현재 프로젝트 또는 조직에서 사용할 수 있는 모델이 없습니다.",
          "No Project": "프로젝트 없음",
          "Main Agent": "메인 에이전트",
          "New Conversation": "새 대화",
          "New Workspace": "새 워크스페이스",
          "Thinking...": "생각 중...",
          "No conversations yet": "아직 대화가 없습니다",
          "Pinned Conversations": "고정된 대화",
          "Search settings": "설정 검색",
          "Knowledge Work": "지식 작업",
          "Simplified interface for research, writing, and everyday tasks.": "리서치, 글쓰기 및 일상 작업을 위한 간소화된 인터페이스입니다.",
          "Software Engineering": "소프트웨어 엔지니어링",
          "Full interface for coding, developer tools, and managing agents.": "코딩, 개발자 도구 및 에이전트 관리를 위한 전체 인터페이스입니다.",
          "Gemini Models": "Gemini 모델",
          "Claude and GPT models": "Claude 및 GPT 모델",
          "Weekly Limit Remaining": "남은 주간 한도",
          "Five Hour Limit Remaining": "남은 5시간 한도",
          "You are subscribed to the best Google AI plan.": "최고 등급의 Google AI 요금제를 구독 중입니다.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "각 그룹 내 모델은 주간 한도와 5시간 한도를 공유합니다. 할당량은 토큰 비용에 비례해 소모되므로 짧은 작업이나 비용 효율적인 모델을 사용할수록 더 오래 유지됩니다. 5시간 한도는 전체 수요를 완화해 글로벌 용량을 공정하게 배분하며, 주간 한도는 개인 요금제에 직접 연동됩니다.",
          "Manage project folders and settings.": "프로젝트 폴더 및 설정을 관리합니다.",
          "Manage workspace folders and settings.": "워크스페이스 폴더 및 설정을 관리합니다.",
          "Mcp Tools": "MCP 도구",
          "Run until the specified goal is completely finished.": "지정한 목표가 완전히 끝날 때까지 계속 실행합니다.",
          "Compact the conversation now (summarize history to free up the context window).": "지금 대화를 압축합니다(기록을 요약해 컨텍스트 창 확보).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "반복 일정 또는 일회성 타이머로 지시를 실행합니다.",
          "Invoke a browser agent for web tasks.": "웹 작업을 위한 브라우저 에이전트를 호출합니다.",
          "Plan carefully before executing a task.": "작업을 실행하기 전에 신중하게 계획을 세웁니다.",
          "Interview me to align on a plan.": "계획을 맞추기 위해 질문으로 인터뷰합니다.",
          "Invoke a team of agents to autonomously tackle large projects.": "대규모 프로젝트를 자율적으로 처리할 에이전트 팀을 호출합니다.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "에이전트가 향후 작업에서도 기억하도록 수정 사항이나 설정을 저장합니다.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "심층 사고와 다각도 검증을 포함한 코딩·리서치 워크플로를 실행합니다.",
          "Design and create a scheduled background automation.": "예약된 백그라운드 자동화를 설계하고 생성합니다.",
          "Manage plugins — install, enable, disable, or create plugins.": "플러그인 관리 — 설치, 활성화, 비활성화 또는 생성.",
          "Copy Project Name": "프로젝트 이름 복사",
          "Copy Workspace Name": "워크스페이스 이름 복사",
          "Project Settings": "프로젝트 설정",
          "Workspace Settings": "워크스페이스 설정",
          "Delete Project": "프로젝트 삭제",
          "Delete Workspace": "워크스페이스 삭제",
          "Archive Project": "프로젝트 보관",
          "Archive Workspace": "워크스페이스 보관",
          "Pin Project": "프로젝트 고정",
          "Unpin Project": "프로젝트 고정 해제",
          "Pin Workspace": "워크스페이스 고정",
          "Unpin Workspace": "워크스페이스 고정 해제",
          "Custom Order": "사용자 지정 순서",
          "Manual Order": "수동 순서",
          "Sort Projects": "프로젝트 정렬",
          "Sort Workspaces": "워크스페이스 정렬",
          "Auto Pin": "자동 고정"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "일", hour: "시간", minute: "분", second: "초" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const kind = m[2] === "weekly" ? "주간" : "5시간";
              const usage = m[1] === "all" ? (kind + " 한도를 모두 사용했어요. ") : (kind + " 한도의 일부를 사용했어요. ");
              return text.replace(tr, () => usage + fmtDur(m[3]) + " 후 완전히 초기화돼요.");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "현재 요금제: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "이 그룹의 모델: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "사용 가능한 AI 크레딧: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangPtBR:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Brazilian Portuguese strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Pergunte qualquer coisa, @ para mencionar, / para ações",
          "Ask anything, @ to mention": "Pergunte qualquer coisa, @ para mencionar",
          ", / for actions": ", / para ações",
          "No Model Selected": "Nenhum modelo selecionado",
          "No Models Available": "Nenhum modelo disponível",
          "No models are available for your current project or organization.": "Não há modelos disponíveis para seu projeto ou organização atual.",
          "No Project": "Sem projeto",
          "Main Agent": "Agente principal",
          "New Conversation": "Nova conversa",
          "New Workspace": "Novo workspace",
          "Thinking...": "Pensando...",
          "No conversations yet": "Nenhuma conversa ainda",
          "Pinned Conversations": "Conversas fixadas",
          "Search settings": "Buscar configurações",
          "Knowledge Work": "Trabalho de conhecimento",
          "Simplified interface for research, writing, and everyday tasks.": "Interface simplificada para pesquisa, escrita e tarefas do dia a dia.",
          "Software Engineering": "Engenharia de software",
          "Full interface for coding, developer tools, and managing agents.": "Interface completa para programação, ferramentas de desenvolvimento e gestão de agentes.",
          "Gemini Models": "Modelos Gemini",
          "Claude and GPT models": "Modelos Claude e GPT",
          "Weekly Limit Remaining": "Limite semanal restante",
          "Five Hour Limit Remaining": "Limite de 5 horas restante",
          "You are subscribed to the best Google AI plan.": "Você assina o melhor plano do Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Em cada grupo, os modelos compartilham um limite semanal e um limite de 5 horas. A cota é consumida proporcionalmente ao custo dos tokens; tarefas mais curtas ou modelos mais econômicos fazem os limites durarem mais. O limite de 5 horas equilibra a demanda global entre todos os usuários, enquanto o limite semanal está ligado diretamente ao seu plano.",
          "Manage project folders and settings.": "Gerencie pastas e configurações do projeto.",
          "Manage workspace folders and settings.": "Gerencie pastas e configurações do workspace.",
          "Mcp Tools": "Ferramentas MCP",
          "Run until the specified goal is completely finished.": "Executar até concluir totalmente o objetivo especificado.",
          "Compact the conversation now (summarize history to free up the context window).": "Compactar a conversa agora (resumir o histórico para liberar a janela de contexto).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Executar uma instrução em agenda recorrente ou temporizador único.",
          "Invoke a browser agent for web tasks.": "Acionar um agente de navegador para tarefas na web.",
          "Plan carefully before executing a task.": "Planejar com cuidado antes de executar uma tarefa.",
          "Interview me to align on a plan.": "Me entreviste para alinhar um plano.",
          "Invoke a team of agents to autonomously tackle large projects.": "Acionar uma equipe de agentes para lidar de forma autônoma com projetos grandes.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Salvar uma correção ou configuração para o agente lembrar em tarefas futuras.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Executar um fluxo de programação ou pesquisa com raciocínio profundo e múltiplas perspectivas.",
          "Design and create a scheduled background automation.": "Projetar e criar uma automação agendada em segundo plano.",
          "Manage plugins — install, enable, disable, or create plugins.": "Gerenciar plugins — instalar, ativar, desativar ou criar plugins.",
          "Copy Project Name": "Copiar nome do projeto",
          "Copy Workspace Name": "Copiar nome do workspace",
          "Project Settings": "Configurações do projeto",
          "Workspace Settings": "Configurações do workspace",
          "Delete Project": "Excluir projeto",
          "Delete Workspace": "Excluir workspace",
          "Archive Project": "Arquivar projeto",
          "Archive Workspace": "Arquivar workspace",
          "Pin Project": "Fixar projeto",
          "Unpin Project": "Desafixar projeto",
          "Pin Workspace": "Fixar workspace",
          "Unpin Workspace": "Desafixar workspace",
          "Custom Order": "Ordem personalizada",
          "Manual Order": "Ordem manual",
          "Sort Projects": "Ordenar projetos",
          "Sort Workspaces": "Ordenar workspaces",
          "Auto Pin": "Fixação automática"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "d", hour: "h", minute: "min", second: "s" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "todo o" : "parte do";
              const kind = m[2] === "weekly" ? "semanal" : "de 5 horas";
              return text.replace(tr, () => "Você usou " + amt + " seu limite " + kind + "; ele será renovado totalmente em " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Seu plano: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modelos neste grupo: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Créditos de IA disponíveis: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangRu:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Russian strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Спросите что угодно, @ для упоминания, / для действий",
          "Ask anything, @ to mention": "Спросите что угодно, @ для упоминания",
          ", / for actions": ", / для действий",
          "No Model Selected": "Модель не выбрана",
          "No Models Available": "Нет доступных моделей",
          "No models are available for your current project or organization.": "Для текущего проекта или организации нет доступных моделей.",
          "No Project": "Без проекта",
          "Main Agent": "Основной агент",
          "New Conversation": "Новый чат",
          "New Workspace": "Новая рабочая область",
          "Thinking...": "Думает...",
          "No conversations yet": "Пока нет диалогов",
          "Pinned Conversations": "Закреплённые диалоги",
          "Search settings": "Поиск по настройкам",
          "Knowledge Work": "Работа со знаниями",
          "Simplified interface for research, writing, and everyday tasks.": "Упрощённый интерфейс для исследований, текстов и повседневных задач.",
          "Software Engineering": "Разработка ПО",
          "Full interface for coding, developer tools, and managing agents.": "Полный интерфейс для разработки, инструментов и управления агентами.",
          "Gemini Models": "Модели Gemini",
          "Claude and GPT models": "Модели Claude и GPT",
          "Weekly Limit Remaining": "Остаток недельного лимита",
          "Five Hour Limit Remaining": "Остаток 5-часового лимита",
          "You are subscribed to the best Google AI plan.": "У вас подключён максимальный тариф Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Внутри каждой группы модели делят недельный и 5-часовой лимиты. Квота расходуется пропорционально стоимости токенов, поэтому на коротких задачах или экономичных моделях лимита хватает дольше. 5-часовой лимит сглаживает общую нагрузку между пользователями, а недельный лимит напрямую зависит от вашего тарифа.",
          "Manage project folders and settings.": "Управление папками и настройками проекта.",
          "Manage workspace folders and settings.": "Управление папками и настройками рабочей области.",
          "Mcp Tools": "Инструменты MCP",
          "Run until the specified goal is completely finished.": "Работать до полного достижения указанной цели.",
          "Compact the conversation now (summarize history to free up the context window).": "Сжать диалог сейчас (суммировать историю для освобождения окна контекста).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Запускать инструкцию по расписанию или одноразовому таймеру.",
          "Invoke a browser agent for web tasks.": "Запустить браузерного агента для веб-задач.",
          "Plan carefully before executing a task.": "Тщательно спланировать задачу перед выполнением.",
          "Interview me to align on a plan.": "Задать уточняющие вопросы, чтобы согласовать план.",
          "Invoke a team of agents to autonomously tackle large projects.": "Запустить команду агентов для автономной работы над крупными проектами.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Сохранить исправление или настройку, чтобы агент помнил об этом в будущих задачах.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Запустить глубокий многосторонний сценарий разработки или исследования.",
          "Design and create a scheduled background automation.": "Спроектировать и создать фоновую автоматизацию по расписанию.",
          "Manage plugins — install, enable, disable, or create plugins.": "Управление плагинами — установка, включение, отключение или создание.",
          "Copy Project Name": "Копировать название проекта",
          "Copy Workspace Name": "Копировать название рабочей области",
          "Project Settings": "Настройки проекта",
          "Workspace Settings": "Настройки рабочей области",
          "Delete Project": "Удалить проект",
          "Delete Workspace": "Удалить рабочую область",
          "Archive Project": "Архивировать проект",
          "Archive Workspace": "Архивировать рабочую область",
          "Pin Project": "Закрепить проект",
          "Unpin Project": "Открепить проект",
          "Pin Workspace": "Закрепить рабочую область",
          "Unpin Workspace": "Открепить рабочую область",
          "Custom Order": "Свой порядок",
          "Manual Order": "Ручной порядок",
          "Sort Projects": "Сортировка проектов",
          "Sort Workspaces": "Сортировка рабочих областей",
          "Auto Pin": "Автозакрепление"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "дн.", hour: "ч", minute: "мин", second: "с" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "весь" : "часть";
              const kind = m[2] === "weekly" ? "недельного лимита" : "5-часового лимита";
              const usedPhrase = m[1] === "all" ? ("Вы исчерпали " + amt + " " + (m[2] === "weekly" ? "недельный лимит" : "5-часовой лимит")) : ("Вы использовали " + amt + " " + kind);
              return text.replace(tr, () => usedPhrase + "; полное обновление через " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Ваш тариф: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Модели в этой группе: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Доступные ИИ-кредиты: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangEs:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Spanish strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Pregunta lo que quieras, @ para mencionar, / para acciones",
          "Ask anything, @ to mention": "Pregunta lo que quieras, @ para mencionar",
          ", / for actions": ", / para acciones",
          "No Model Selected": "Sin modelo seleccionado",
          "No Models Available": "No hay modelos disponibles",
          "No models are available for your current project or organization.": "No hay modelos disponibles para tu proyecto u organización actual.",
          "No Project": "Sin proyecto",
          "Main Agent": "Agente principal",
          "New Conversation": "Nueva conversación",
          "New Workspace": "Nuevo espacio de trabajo",
          "Thinking...": "Pensando...",
          "No conversations yet": "Aún no hay conversaciones",
          "Pinned Conversations": "Conversaciones fijadas",
          "Search settings": "Buscar ajustes",
          "Knowledge Work": "Trabajo de conocimiento",
          "Simplified interface for research, writing, and everyday tasks.": "Interfaz simplificada para investigación, redacción y tareas cotidianas.",
          "Software Engineering": "Ingeniería de software",
          "Full interface for coding, developer tools, and managing agents.": "Interfaz completa para programar, herramientas de desarrollo y gestión de agentes.",
          "Gemini Models": "Modelos Gemini",
          "Claude and GPT models": "Modelos Claude y GPT",
          "Weekly Limit Remaining": "Límite semanal restante",
          "Five Hour Limit Remaining": "Límite de 5 horas restante",
          "You are subscribed to the best Google AI plan.": "Tienes la suscripción al mejor plan de Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dentro de cada grupo, los modelos comparten un límite semanal y uno de 5 horas. La cuota se consume proporcionalmente al costo de los tokens, por lo que los límites duran más con tareas cortas o modelos más eficientes. El límite de 5 horas equilibra la demanda global entre todos los usuarios, mientras que el semanal depende directamente de tu plan.",
          "Manage project folders and settings.": "Administra las carpetas y ajustes del proyecto.",
          "Manage workspace folders and settings.": "Administra las carpetas y ajustes del espacio de trabajo.",
          "Mcp Tools": "Herramientas MCP",
          "Run until the specified goal is completely finished.": "Ejecutar hasta completar por completo el objetivo especificado.",
          "Compact the conversation now (summarize history to free up the context window).": "Compactar la conversación ahora (resumir el historial para liberar la ventana de contexto).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Ejecutar una instrucción en horario recurrente o con temporizador único.",
          "Invoke a browser agent for web tasks.": "Invocar un agente de navegador para tareas web.",
          "Plan carefully before executing a task.": "Planificar cuidadosamente antes de ejecutar una tarea.",
          "Interview me to align on a plan.": "Hazme preguntas para alinear un plan.",
          "Invoke a team of agents to autonomously tackle large projects.": "Invocar un equipo de agentes para abordar proyectos grandes de forma autónoma.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Guardar una corrección o configuración para que el agente la recuerde en futuras tareas.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Ejecutar un flujo de programación o investigación profunda con múltiples perspectivas.",
          "Design and create a scheduled background automation.": "Diseñar y crear una automatización programada en segundo plano.",
          "Manage plugins — install, enable, disable, or create plugins.": "Administrar complementos: instalar, activar, desactivar o crear.",
          "Copy Project Name": "Copiar nombre del proyecto",
          "Copy Workspace Name": "Copiar nombre del espacio de trabajo",
          "Project Settings": "Ajustes del proyecto",
          "Workspace Settings": "Ajustes del espacio de trabajo",
          "Delete Project": "Eliminar proyecto",
          "Delete Workspace": "Eliminar espacio de trabajo",
          "Archive Project": "Archivar proyecto",
          "Archive Workspace": "Archivar espacio de trabajo",
          "Pin Project": "Fijar proyecto",
          "Unpin Project": "Desfijar proyecto",
          "Pin Workspace": "Fijar espacio de trabajo",
          "Unpin Workspace": "Desfijar espacio de trabajo",
          "Custom Order": "Orden personalizado",
          "Manual Order": "Orden manual",
          "Sort Projects": "Ordenar proyectos",
          "Sort Workspaces": "Ordenar espacios de trabajo",
          "Auto Pin": "Fijado automático"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "d", hour: "h", minute: "min", second: "s" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "todo tu" : "parte de tu";
              const kind = m[2] === "weekly" ? "límite semanal" : "límite de 5 horas";
              return text.replace(tr, () => "Has usado " + amt + " " + kind + "; se restablecerá por completo en " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Tu plan: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modelos en este grupo: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Créditos de IA disponibles: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangDe:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic German strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Beliebige Frage stellen, @ zum Erwähnen, / für Aktionen",
          "Ask anything, @ to mention": "Beliebige Frage stellen, @ zum Erwähnen",
          ", / for actions": ", / für Aktionen",
          "No Model Selected": "Kein Modell ausgewählt",
          "No Models Available": "Keine Modelle verfügbar",
          "No models are available for your current project or organization.": "Für dein aktuelles Projekt oder deine Organisation sind keine Modelle verfügbar.",
          "No Project": "Kein Projekt",
          "Main Agent": "Hauptagent",
          "New Conversation": "Neue Unterhaltung",
          "New Workspace": "Neuer Arbeitsbereich",
          "Thinking...": "Denkt nach...",
          "No conversations yet": "Noch keine Unterhaltungen",
          "Pinned Conversations": "Angepinnte Unterhaltungen",
          "Search settings": "Einstellungen durchsuchen",
          "Knowledge Work": "Wissensarbeit",
          "Simplified interface for research, writing, and everyday tasks.": "Vereinfachte Oberfläche für Recherche, Schreiben und tägliche Aufgaben.",
          "Software Engineering": "Softwareentwicklung",
          "Full interface for coding, developer tools, and managing agents.": "Vollständige Oberfläche für Programmierung, Entwicklertools und Agentenverwaltung.",
          "Gemini Models": "Gemini-Modelle",
          "Claude and GPT models": "Claude- und GPT-Modelle",
          "Weekly Limit Remaining": "Verbleibendes Wochenlimit",
          "Five Hour Limit Remaining": "Verbleibendes 5-Stunden-Limit",
          "You are subscribed to the best Google AI plan.": "Du hast den höchsten Google-AI-Tarif abonniert.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Innerhalb jeder Gruppe teilen sich die Modelle ein Wochenlimit und ein 5-Stunden-Limit. Das Kontingent wird proportional zu den Token-Kosten verbraucht; kürzere Aufgaben oder effizientere Modelle verlängern die Laufzeit. Das 5-Stunden-Limit glättet die Gesamtnachfrage fair über alle Nutzer, während das Wochenlimit direkt an deinen Tarif gebunden ist.",
          "Manage project folders and settings.": "Projektordner und -einstellungen verwalten.",
          "Manage workspace folders and settings.": "Arbeitsbereichsordner und -einstellungen verwalten.",
          "Mcp Tools": "MCP-Tools",
          "Run until the specified goal is completely finished.": "Ausführen, bis das angegebene Ziel vollständig erreicht ist.",
          "Compact the conversation now (summarize history to free up the context window).": "Unterhaltung jetzt komprimieren (Verlauf zusammenfassen, um das Kontextfenster freizugeben).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Anweisung nach wiederkehrendem Zeitplan oder einmaligem Timer ausführen.",
          "Invoke a browser agent for web tasks.": "Browser-Agenten für Webaufgaben aufrufen.",
          "Plan carefully before executing a task.": "Vor der Ausführung einer Aufgabe sorgfältig planen.",
          "Interview me to align on a plan.": "Stelle mir Fragen, um den Plan abzustimmen.",
          "Invoke a team of agents to autonomously tackle large projects.": "Ein Team aus Agenten aufrufen, um große Projekte eigenständig zu bearbeiten.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Korrektur oder Einrichtung speichern, damit der Agent sich künftig daran erinnert.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Tiefgehenden, mehrperspektivischen Entwicklungs- oder Recherche-Workflow ausführen.",
          "Design and create a scheduled background automation.": "Geplante Hintergrund-Automatisierung entwerfen und erstellen.",
          "Manage plugins — install, enable, disable, or create plugins.": "Plugins verwalten — installieren, aktivieren, deaktivieren oder erstellen.",
          "Copy Project Name": "Projektnamen kopieren",
          "Copy Workspace Name": "Arbeitsbereichsnamen kopieren",
          "Project Settings": "Projekteinstellungen",
          "Workspace Settings": "Arbeitsbereichs-Einstellungen",
          "Delete Project": "Projekt löschen",
          "Delete Workspace": "Arbeitsbereich löschen",
          "Archive Project": "Projekt archivieren",
          "Archive Workspace": "Arbeitsbereich archivieren",
          "Pin Project": "Projekt anpinnen",
          "Unpin Project": "Projekt lösen",
          "Pin Workspace": "Arbeitsbereich anpinnen",
          "Unpin Workspace": "Arbeitsbereich lösen",
          "Custom Order": "Benutzerdefiniert",
          "Manual Order": "Manuelle Reihenfolge",
          "Sort Projects": "Projekte sortieren",
          "Sort Workspaces": "Arbeitsbereiche sortieren",
          "Auto Pin": "Auto-Anpinnen"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "T.", hour: "Std.", minute: "Min.", second: "Sek." };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "dein gesamtes" : "einen Teil deines";
              const kind = m[2] === "weekly" ? (m[1] === "all" ? "Wochenlimit" : "Wochenlimits") : (m[1] === "all" ? "5-Stunden-Limit" : "5-Stunden-Limits");
              return text.replace(tr, () => "Du hast " + amt + " " + kind + " verbraucht; es wird in " + fmtDur(m[3]) + " vollständig zurückgesetzt.");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Dein Tarif: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modelle in dieser Gruppe: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Verfügbare KI-Credits: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangFr:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic French strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Posez une question, @ pour mentionner, / pour les actions",
          "Ask anything, @ to mention": "Posez une question, @ pour mentionner",
          ", / for actions": ", / pour les actions",
          "No Model Selected": "Aucun modèle sélectionné",
          "No Models Available": "Aucun modèle disponible",
          "No models are available for your current project or organization.": "Aucun modèle n'est disponible pour votre projet ou organisation actuel.",
          "No Project": "Aucun projet",
          "Main Agent": "Agent principal",
          "New Conversation": "Nouvelle conversation",
          "New Workspace": "Nouvel espace de travail",
          "Thinking...": "Réflexion...",
          "No conversations yet": "Aucune conversation pour l'instant",
          "Pinned Conversations": "Conversations épinglées",
          "Search settings": "Rechercher dans les paramètres",
          "Knowledge Work": "Travail intellectuel",
          "Simplified interface for research, writing, and everyday tasks.": "Interface simplifiée pour la recherche, la rédaction et les tâches quotidiennes.",
          "Software Engineering": "Génie logiciel",
          "Full interface for coding, developer tools, and managing agents.": "Interface complète pour le code, les outils de développement et la gestion des agents.",
          "Gemini Models": "Modèles Gemini",
          "Claude and GPT models": "Modèles Claude et GPT",
          "Weekly Limit Remaining": "Limite hebdomadaire restante",
          "Five Hour Limit Remaining": "Limite de 5 heures restante",
          "You are subscribed to the best Google AI plan.": "Vous bénéficiez du meilleur forfait Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dans chaque groupe, les modèles partagent une limite hebdomadaire et une limite de 5 heures. Le quota est consommé proportionnellement au coût des tokens ; des tâches plus courtes ou des modèles plus économiques prolongent donc sa durée. La limite de 5 heures lisse la demande globale afin de répartir équitablement la capacité entre tous les utilisateurs, tandis que votre limite hebdomadaire dépend directement de votre forfait.",
          "Manage project folders and settings.": "Gérez les dossiers et paramètres du projet.",
          "Manage workspace folders and settings.": "Gérez les dossiers et paramètres de l'espace de travail.",
          "Mcp Tools": "Outils MCP",
          "Run until the specified goal is completely finished.": "Exécuter jusqu'à ce que l'objectif indiqué soit entièrement atteint.",
          "Compact the conversation now (summarize history to free up the context window).": "Compacter la conversation maintenant (résumer l'historique pour libérer la fenêtre de contexte).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Exécuter une instruction selon un calendrier récurrent ou un minuteur unique.",
          "Invoke a browser agent for web tasks.": "Lancer un agent navigateur pour les tâches web.",
          "Plan carefully before executing a task.": "Planifier soigneusement avant d'exécuter une tâche.",
          "Interview me to align on a plan.": "Posez-moi des questions pour valider un plan.",
          "Invoke a team of agents to autonomously tackle large projects.": "Lancer une équipe d'agents pour mener de grands projets en autonomie.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Enregistrer une correction ou une configuration pour que l'agent s'en souvienne par la suite.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Lancer un workflow de développement ou de recherche approfondi et multiperspective.",
          "Design and create a scheduled background automation.": "Concevoir et créer une automatisation planifiée en arrière-plan.",
          "Manage plugins — install, enable, disable, or create plugins.": "Gérer les plugins — installer, activer, désactiver ou créer des plugins.",
          "Copy Project Name": "Copier le nom du projet",
          "Copy Workspace Name": "Copier le nom de l'espace de travail",
          "Project Settings": "Paramètres du projet",
          "Workspace Settings": "Paramètres de l'espace de travail",
          "Delete Project": "Supprimer le projet",
          "Delete Workspace": "Supprimer l'espace de travail",
          "Archive Project": "Archiver le projet",
          "Archive Workspace": "Archiver l'espace de travail",
          "Pin Project": "Épingler le projet",
          "Unpin Project": "Désépingler le projet",
          "Pin Workspace": "Épingler l'espace de travail",
          "Unpin Workspace": "Désépingler l'espace de travail",
          "Custom Order": "Ordre personnalisé",
          "Manual Order": "Ordre manuel",
          "Sort Projects": "Trier les projets",
          "Sort Workspaces": "Trier les espaces de travail",
          "Auto Pin": "Épinglage auto"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { hour: "h", minute: "min", second: "s" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => u === "day" ? (n === "1" ? "1 jour" : n + " jours") : (n + " " + (unitMap[u] || u)))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "la totalité de votre" : "une partie de votre";
              const kind = m[2] === "weekly" ? "limite hebdomadaire" : "limite de 5 heures";
              return text.replace(tr, () => "Vous avez utilisé " + amt + " " + kind + " ; elle sera entièrement réinitialisée dans " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Votre forfait : " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modèles de ce groupe : " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Crédits IA disponibles : " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangId:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Indonesian strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Tanyakan apa saja, @ untuk menyebut, / untuk tindakan",
          "Ask anything, @ to mention": "Tanyakan apa saja, @ untuk menyebut",
          ", / for actions": ", / untuk tindakan",
          "No Model Selected": "Belum ada model dipilih",
          "No Models Available": "Tidak ada model tersedia",
          "No models are available for your current project or organization.": "Tidak ada model yang tersedia untuk proyek atau organisasi Anda saat ini.",
          "No Project": "Tanpa proyek",
          "Main Agent": "Agen utama",
          "New Conversation": "Percakapan baru",
          "New Workspace": "Ruang kerja baru",
          "Thinking...": "Sedang berpikir...",
          "No conversations yet": "Belum ada percakapan",
          "Pinned Conversations": "Percakapan disematkan",
          "Search settings": "Cari pengaturan",
          "Knowledge Work": "Pekerjaan pengetahuan",
          "Simplified interface for research, writing, and everyday tasks.": "Antarmuka sederhana untuk riset, menulis, dan tugas sehari-hari.",
          "Software Engineering": "Rekayasa perangkat lunak",
          "Full interface for coding, developer tools, and managing agents.": "Antarmuka lengkap untuk pengkodean, alat pengembang, dan pengelolaan agen.",
          "Gemini Models": "Model Gemini",
          "Claude and GPT models": "Model Claude dan GPT",
          "Weekly Limit Remaining": "Sisa batas mingguan",
          "Five Hour Limit Remaining": "Sisa batas 5 jam",
          "You are subscribed to the best Google AI plan.": "Anda berlangganan paket Google AI terbaik.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dalam setiap grup, model berbagi batas mingguan dan batas 5 jam. Kuota dikonsumsi secara proporsional dengan biaya token, sehingga tugas yang lebih singkat atau model yang lebih hemat biaya membuat batas bertahan lebih lama. Batas 5 jam meratakan permintaan global agar kapasitas terbagi adil untuk semua pengguna, sedangkan batas mingguan terhubung langsung dengan paket Anda.",
          "Manage project folders and settings.": "Kelola folder dan pengaturan proyek.",
          "Manage workspace folders and settings.": "Kelola folder dan pengaturan ruang kerja.",
          "Mcp Tools": "Alat MCP",
          "Run until the specified goal is completely finished.": "Jalankan terus hingga tujuan yang ditentukan selesai sepenuhnya.",
          "Compact the conversation now (summarize history to free up the context window).": "Padatkan percakapan sekarang (ringkas riwayat untuk mengosongkan jendela konteks).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Jalankan instruksi sesuai jadwal berulang atau timer satu kali.",
          "Invoke a browser agent for web tasks.": "Jalankan agen browser untuk tugas web.",
          "Plan carefully before executing a task.": "Susun rencana secara matang sebelum menjalankan tugas.",
          "Interview me to align on a plan.": "Ajukan pertanyaan untuk menyelaraskan rencana.",
          "Invoke a team of agents to autonomously tackle large projects.": "Jalankan tim agen untuk menangani proyek besar secara otonom.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Simpan koreksi atau konfigurasi agar agen mengingatnya di tugas berikutnya.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Jalankan alur kerja pengkodean atau riset mendalam dari berbagai sudut pandang.",
          "Design and create a scheduled background automation.": "Rancang dan buat otomatisasi latar belakang terjadwal.",
          "Manage plugins — install, enable, disable, or create plugins.": "Kelola plugin — pasang, aktifkan, nonaktifkan, atau buat plugin.",
          "Copy Project Name": "Salin nama proyek",
          "Copy Workspace Name": "Salin nama ruang kerja",
          "Project Settings": "Pengaturan proyek",
          "Workspace Settings": "Pengaturan ruang kerja",
          "Delete Project": "Hapus proyek",
          "Delete Workspace": "Hapus ruang kerja",
          "Archive Project": "Arsipkan proyek",
          "Archive Workspace": "Arsipkan ruang kerja",
          "Pin Project": "Sematkan proyek",
          "Unpin Project": "Lepas sematan proyek",
          "Pin Workspace": "Sematkan ruang kerja",
          "Unpin Workspace": "Lepas sematan ruang kerja",
          "Custom Order": "Urutan kustom",
          "Manual Order": "Urutan manual",
          "Sort Projects": "Urutkan proyek",
          "Sort Workspaces": "Urutkan ruang kerja",
          "Auto Pin": "Sematkan otomatis"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "hari", hour: "jam", minute: "menit", second: "detik" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "seluruh" : "sebagian";
              const kind = m[2] === "weekly" ? "batas mingguan" : "batas 5 jam";
              return text.replace(tr, () => "Anda telah menggunakan " + amt + " " + kind + " Anda; batas akan diatur ulang sepenuhnya dalam " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Paket Anda: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Model dalam grup ini: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Kredit AI tersedia: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangTh:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Thai strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "ถามอะไรก็ได้, @ เพื่อกล่าวถึง, / สำหรับคำสั่ง",
          "Ask anything, @ to mention": "ถามอะไรก็ได้, @ เพื่อกล่าวถึง",
          ", / for actions": ", / สำหรับคำสั่ง",
          "No Model Selected": "ยังไม่ได้เลือกโมเดล",
          "No Models Available": "ไม่มีโมเดลที่พร้อมใช้งาน",
          "No models are available for your current project or organization.": "ไม่มีโมเดลที่พร้อมใช้งานสำหรับโปรเจกต์หรือองค์กรปัจจุบันของคุณ",
          "No Project": "ไม่มีโปรเจกต์",
          "Main Agent": "เอเจนต์หลัก",
          "New Conversation": "การสนทนาใหม่",
          "New Workspace": "พื้นที่ทำงานใหม่",
          "Thinking...": "กำลังคิด...",
          "No conversations yet": "ยังไม่มีการสนทนา",
          "Pinned Conversations": "การสนทนาที่ปักหมุด",
          "Search settings": "ค้นหาการตั้งค่า",
          "Knowledge Work": "งานด้านความรู้",
          "Simplified interface for research, writing, and everyday tasks.": "อินเทอร์เฟซแบบเรียบง่ายสำหรับการค้นคว้า การเขียน และงานประจำวัน",
          "Software Engineering": "วิศวกรรมซอฟต์แวร์",
          "Full interface for coding, developer tools, and managing agents.": "อินเทอร์เฟซแบบเต็มสำหรับการเขียนโค้ด เครื่องมือนักพัฒนา และการจัดการเอเจนต์",
          "Gemini Models": "โมเดล Gemini",
          "Claude and GPT models": "โมเดล Claude และ GPT",
          "Weekly Limit Remaining": "โควตารายสัปดาห์คงเหลือ",
          "Five Hour Limit Remaining": "โควตา 5 ชั่วโมงคงเหลือ",
          "You are subscribed to the best Google AI plan.": "คุณสมัครใช้งานแผน Google AI ระดับสูงสุดแล้ว",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "ภายในแต่ละกลุ่ม โมเดลจะใช้โควตารายสัปดาห์และโควตา 5 ชั่วโมงร่วมกัน โดยโควตาจะถูกใช้ตามสัดส่วนต้นทุน Token ดังนั้นงานที่สั้นกว่าหรือโมเดลที่คุ้มค่ากว่าจะใช้งานได้นานขึ้น โควตา 5 ชั่วโมงช่วยเกลี่ยความต้องการรวมเพื่อจัดสรรทรัพยากรอย่างเป็นธรรมแก่ผู้ใช้ทุกคน ขณะที่โควตารายสัปดาห์จะผูกกับแผนการใช้งานของคุณโดยตรง",
          "Manage project folders and settings.": "จัดการโฟลเดอร์และการตั้งค่าโปรเจกต์",
          "Manage workspace folders and settings.": "จัดการโฟลเดอร์และการตั้งค่าพื้นที่ทำงาน",
          "Mcp Tools": "เครื่องมือ MCP",
          "Run until the specified goal is completely finished.": "ทำงานต่อเนื่องจนกว่าเป้าหมายที่ระบุจะเสร็จสมบูรณ์",
          "Compact the conversation now (summarize history to free up the context window).": "บีบอัดการสนทนาทันที (สรุปประวัติเพื่อเพิ่มพื้นที่หน้าต่างบริบท)",
          "Run an instruction on a recurring schedule or as a one-time timer.": "เรียกใช้คำสั่งตามกำหนดเวลาแบบประจำหรือตั้งเวลาครั้งเดียว",
          "Invoke a browser agent for web tasks.": "เรียกใช้เอเจนต์เบราว์เซอร์สำหรับงานบนเว็บ",
          "Plan carefully before executing a task.": "วางแผนอย่างรอบคอบก่อนดำเนินงาน",
          "Interview me to align on a plan.": "ซักถามฉันเพื่อให้เข้าใจแผนตรงกัน",
          "Invoke a team of agents to autonomously tackle large projects.": "เรียกใช้ทีมเอเจนต์เพื่อจัดการโปรเจกต์ขนาดใหญ่โดยอัตโนมัติ",
          "Persist a correction or setup so the agent remembers it in future tasks.": "บันทึกการแก้ไขหรือการตั้งค่าเพื่อให้เอเจนต์จดจำไว้ใช้ในงานถัดไป",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "เรียกใช้เวิร์กโฟลว์การเขียนโค้ดหรือค้นคว้าเชิงลึกจากหลายมุมมอง",
          "Design and create a scheduled background automation.": "ออกแบบและสร้างการทำงานอัตโนมัติเบื้องหลังตามกำหนดเวลา",
          "Manage plugins — install, enable, disable, or create plugins.": "จัดการปลั๊กอิน — ติดตั้ง เปิดใช้งาน ปิดใช้งาน หรือสร้างปลั๊กอิน",
          "Copy Project Name": "คัดลอกชื่อโปรเจกต์",
          "Copy Workspace Name": "คัดลอกชื่อพื้นที่ทำงาน",
          "Project Settings": "การตั้งค่าโปรเจกต์",
          "Workspace Settings": "การตั้งค่าพื้นที่ทำงาน",
          "Delete Project": "ลบโปรเจกต์",
          "Delete Workspace": "ลบพื้นที่ทำงาน",
          "Archive Project": "เก็บถาวรโปรเจกต์",
          "Archive Workspace": "เก็บถาวรพื้นที่ทำงาน",
          "Pin Project": "ปักหมุดโปรเจกต์",
          "Unpin Project": "เลิกปักหมุดโปรเจกต์",
          "Pin Workspace": "ปักหมุดพื้นที่ทำงาน",
          "Unpin Workspace": "เลิกปักหมุดพื้นที่ทำงาน",
          "Custom Order": "ลำดับที่กำหนดเอง",
          "Manual Order": "ลำดับด้วยตนเอง",
          "Sort Projects": "เรียงลำดับโปรเจกต์",
          "Sort Workspaces": "เรียงลำดับพื้นที่ทำงาน",
          "Auto Pin": "ปักหมุดอัตโนมัติ"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitMap = { day: "วัน", hour: "ชั่วโมง", minute: "นาที", second: "วินาที" };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => n + " " + (unitMap[u] || u))
            .replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "ทั้งหมด" : "บางส่วน";
              const kind = m[2] === "weekly" ? "โควตารายสัปดาห์" : "โควตา 5 ชั่วโมง";
              return text.replace(tr, () => "คุณใช้" + kind + "ไปแล้ว" + amt + " โดยจะรีเซ็ตเต็มจำนวนในอีก " + fmtDur(m[3]));
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "แผนของคุณ: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "โมเดลในกลุ่มนี้: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "เครดิต AI คงเหลือ: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangIt:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Italian strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Chiedi qualsiasi cosa, @ per menzionare, / per azioni",
          "Ask anything, @ to mention": "Chiedi qualsiasi cosa, @ per menzionare",
          ", / for actions": ", / per azioni",
          "No Model Selected": "Nessun modello selezionato",
          "No Models Available": "Nessun modello disponibile",
          "No models are available for your current project or organization.": "Nessun modello disponibile per il progetto o l'organizzazione corrente.",
          "No Project": "Nessun progetto",
          "Main Agent": "Agente principale",
          "New Conversation": "Nuova conversazione",
          "New Workspace": "Nuovo spazio di lavoro",
          "Thinking...": "Riflessione...",
          "No conversations yet": "Nessuna conversazione",
          "Pinned Conversations": "Conversazioni fissate",
          "Search settings": "Cerca impostazioni",
          "Knowledge Work": "Lavoro intellettuale",
          "Simplified interface for research, writing, and everyday tasks.": "Interfaccia semplificata per ricerca, scrittura e attività quotidiane.",
          "Software Engineering": "Ingegneria del software",
          "Full interface for coding, developer tools, and managing agents.": "Interfaccia completa per codice, strumenti di sviluppo e gestione agenti.",
          "Gemini Models": "Modelli Gemini",
          "Claude and GPT models": "Modelli Claude e GPT",
          "Weekly Limit Remaining": "Limite settimanale rimanente",
          "Five Hour Limit Remaining": "Limite di 5 ore rimanente",
          "You are subscribed to the best Google AI plan.": "Hai attivo il piano Google AI più avanzato.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "In ogni gruppo i modelli condividono un limite settimanale e uno di 5 ore. La quota viene consumata in proporzione al costo dei Token, quindi attività più brevi o modelli più efficienti la fanno durare di più. Il limite di 5 ore bilancia la domanda complessiva per distribuire equamente la capacità globale, mentre quello settimanale dipende direttamente dal tuo piano.",
          "Manage project folders and settings.": "Gestisci le cartelle e le impostazioni del progetto.",
          "Manage workspace folders and settings.": "Gestisci le cartelle e le impostazioni dello spazio di lavoro.",
          "Mcp Tools": "Strumenti MCP",
          "Run until the specified goal is completely finished.": "Esegui finché l'obiettivo indicato non è completamente raggiunto.",
          "Compact the conversation now (summarize history to free up the context window).": "Compatta ora la conversazione (riassumi la cronologia per liberare la finestra di contesto).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Esegui un'istruzione con pianificazione ricorrente o timer singolo.",
          "Invoke a browser agent for web tasks.": "Avvia un agente browser per attività web.",
          "Plan carefully before executing a task.": "Pianifica attentamente prima di eseguire un'attività.",
          "Interview me to align on a plan.": "Fammi domande per allineare il piano.",
          "Invoke a team of agents to autonomously tackle large projects.": "Avvia un team di agenti per affrontare grandi progetti in autonomia.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Salva una correzione o configurazione affinché l'agente la ricordi in futuro.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Esegui un flusso di programmazione o ricerca approfondito da più prospettive.",
          "Design and create a scheduled background automation.": "Progetta e crea un'automazione pianificata in background.",
          "Manage plugins — install, enable, disable, or create plugins.": "Gestisci i plugin — installa, attiva, disattiva o crea plugin.",
          "Copy Project Name": "Copia nome progetto",
          "Copy Workspace Name": "Copia nome spazio di lavoro",
          "Project Settings": "Impostazioni progetto",
          "Workspace Settings": "Impostazioni spazio di lavoro",
          "Delete Project": "Elimina progetto",
          "Delete Workspace": "Elimina spazio di lavoro",
          "Archive Project": "Archivia progetto",
          "Archive Workspace": "Archivia spazio di lavoro",
          "Pin Project": "Fissa progetto",
          "Unpin Project": "Rimuovi progetto dai fissati",
          "Pin Workspace": "Fissa spazio di lavoro",
          "Unpin Workspace": "Rimuovi spazio di lavoro dai fissati",
          "Custom Order": "Ordine personalizzato",
          "Manual Order": "Ordine manuale",
          "Sort Projects": "Ordina progetti",
          "Sort Workspaces": "Ordina spazi di lavoro",
          "Auto Pin": "Fissa automaticamente"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitPairs = { day: ["giorno", "giorni"], hour: ["ora", "ore"], minute: ["minuto", "minuti"], second: ["secondo", "secondi"] };
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => {
            const p = unitPairs[u];
            return p ? (n + " " + (n === "1" ? p[0] : p[1])) : (n + " " + u);
          }).replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const amt = m[1] === "all" ? "tutto il" : "parte del";
              const kind = m[2] === "weekly" ? "limite settimanale" : "limite di 5 ore";
              return text.replace(tr, () => "Hai utilizzato " + amt + " tuo " + kind + "; si ripristinerà completamente tra " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Il tuo piano: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modelli in questo gruppo: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Crediti AI disponibili: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangPl:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Polish strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Zapytaj o cokolwiek, @ aby wspomnieć, / dla akcji",
          "Ask anything, @ to mention": "Zapytaj o cokolwiek, @ aby wspomnieć",
          ", / for actions": ", / dla akcji",
          "No Model Selected": "Nie wybrano modelu",
          "No Models Available": "Brak dostępnych modeli",
          "No models are available for your current project or organization.": "Brak dostępnych modeli dla bieżącego projektu lub organizacji.",
          "No Project": "Brak projektu",
          "Main Agent": "Główny agent",
          "New Conversation": "Nowa rozmowa",
          "New Workspace": "Nowa przestrzeń robocza",
          "Thinking...": "Myśli...",
          "No conversations yet": "Brak rozmów",
          "Pinned Conversations": "Przypięte rozmowy",
          "Search settings": "Szukaj w ustawieniach",
          "Knowledge Work": "Praca z wiedzą",
          "Simplified interface for research, writing, and everyday tasks.": "Uproszczony interfejs do badań, pisania i codziennych zadań.",
          "Software Engineering": "Inżynieria oprogramowania",
          "Full interface for coding, developer tools, and managing agents.": "Pełny interfejs do programowania, narzędzi deweloperskich i zarządzania agentami.",
          "Gemini Models": "Modele Gemini",
          "Claude and GPT models": "Modele Claude i GPT",
          "Weekly Limit Remaining": "Pozostały limit tygodniowy",
          "Five Hour Limit Remaining": "Pozostały limit 5-godzinny",
          "You are subscribed to the best Google AI plan.": "Korzystasz z najwyższego planu Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "W ramach każdej grupy modele współdzielą limit tygodniowy oraz 5-godzinny. Limit zużywa się proporcjonalnie do kosztu Tokenów, więc krótsze zadania lub oszczędniejsze modele wystarczą na dłużej. Limit 5-godzinny wyrównuje łączny popyt, sprawiedliwie dzieląc globalną moc między użytkowników, a limit tygodniowy zależy bezpośrednio od Twojego planu.",
          "Manage project folders and settings.": "Zarządzaj folderami i ustawieniami projektu.",
          "Manage workspace folders and settings.": "Zarządzaj folderami i ustawieniami przestrzeni roboczej.",
          "Mcp Tools": "Narzędzia MCP",
          "Run until the specified goal is completely finished.": "Uruchamiaj, aż wskazany cel zostanie w pełni osiągnięty.",
          "Compact the conversation now (summarize history to free up the context window).": "Skompaktuj rozmowę teraz (podsumuj historię, aby zwolnić okno kontekstu).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Uruchom instrukcję według harmonogramu cyklicznego lub jednorazowego minutnika.",
          "Invoke a browser agent for web tasks.": "Wywołaj agenta przeglądarki do zadań w sieci.",
          "Plan carefully before executing a task.": "Dokładnie zaplanuj przed wykonaniem zadania.",
          "Interview me to align on a plan.": "Zadaj mi pytania, aby uzgodnić plan.",
          "Invoke a team of agents to autonomously tackle large projects.": "Wywołaj zespół agentów do samodzielnej realizacji dużych projektów.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Zapisz poprawkę lub konfigurację, aby agent pamiętał ją w przyszłych zadaniach.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Uruchom wieloperspektywiczny przepływ pracy do głębokiego kodowania lub badań.",
          "Design and create a scheduled background automation.": "Zaprojektuj i utwórz zaplanowaną automatyzację w tle.",
          "Manage plugins — install, enable, disable, or create plugins.": "Zarządzaj wtyczkami — instaluj, włączaj, wyłączaj lub twórz wtyczki.",
          "Copy Project Name": "Kopiuj nazwę projektu",
          "Copy Workspace Name": "Kopiuj nazwę przestrzeni roboczej",
          "Project Settings": "Ustawienia projektu",
          "Workspace Settings": "Ustawienia przestrzeni roboczej",
          "Delete Project": "Usuń projekt",
          "Delete Workspace": "Usuń przestrzeń roboczą",
          "Archive Project": "Archiwizuj projekt",
          "Archive Workspace": "Archiwizuj przestrzeń roboczą",
          "Pin Project": "Przypnij projekt",
          "Unpin Project": "Odepnij projekt",
          "Pin Workspace": "Przypnij przestrzeń roboczą",
          "Unpin Workspace": "Odepnij przestrzeń roboczą",
          "Custom Order": "Własna kolejność",
          "Manual Order": "Ręczna kolejność",
          "Sort Projects": "Sortuj projekty",
          "Sort Workspaces": "Sortuj przestrzenie robocze",
          "Auto Pin": "Automatyczne przypinanie"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        const unitForms = {
          day: ["dzień", "dni", "dni"],
          hour: ["godzinę", "godziny", "godzin"],
          minute: ["minutę", "minuty", "minut"],
          second: ["sekundę", "sekundy", "sekund"]
        };
        function plForm(num, forms) {
          const a = Math.abs(num);
          if (a === 1) return forms[0];
          const m10 = a % 10, m100 = a % 100;
          if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return forms[1];
          return forms[2];
        }
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, n, u) => {
            const f = unitForms[u];
            return f ? (n + " " + plForm(parseInt(n, 10), f)) : (n + " " + u);
          }).replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const usedPhrase = m[1] === "all"
                ? ("Wykorzystano cały " + (m[2] === "weekly" ? "limit tygodniowy" : "limit 5-godzinny"))
                : ("Wykorzystano część " + (m[2] === "weekly" ? "limitu tygodniowego" : "limitu 5-godzinnego"));
              return text.replace(tr, () => usedPhrase + "; pełny reset nastąpi za " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Twój plan: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Modele w tej grupie: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Dostępne kredyty AI: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangAr:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Arabic strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "اسأل أي شيء، @ للإشارة، / للإجراءات",
          "Ask anything, @ to mention": "اسأل أي شيء، @ للإشارة",
          ", / for actions": "، / للإجراءات",
          "No Model Selected": "لم يتم اختيار نموذج",
          "No Models Available": "لا توجد نماذج متاحة",
          "No models are available for your current project or organization.": "لا توجد نماذج متاحة لمشروعك أو مؤسستك الحالية.",
          "No Project": "بلا مشروع",
          "Main Agent": "الوكيل الرئيسي",
          "New Conversation": "محادثة جديدة",
          "New Workspace": "مساحة عمل جديدة",
          "Thinking...": "يفكر...",
          "No conversations yet": "لا توجد محادثات بعد",
          "Pinned Conversations": "المحادثات المثبتة",
          "Search settings": "البحث في الإعدادات",
          "Knowledge Work": "العمل المعرفي",
          "Simplified interface for research, writing, and everyday tasks.": "واجهة مبسطة للبحث والكتابة والمهام اليومية.",
          "Software Engineering": "هندسة البرمجيات",
          "Full interface for coding, developer tools, and managing agents.": "واجهة كاملة للبرمجة وأدوات المطورين وإدارة الوكلاء.",
          "Gemini Models": "نماذج Gemini",
          "Claude and GPT models": "نماذج Claude و GPT",
          "Weekly Limit Remaining": "الحد الأسبوعي المتبقي",
          "Five Hour Limit Remaining": "الحد المتبقي لـ 5 ساعات",
          "You are subscribed to the best Google AI plan.": "أنت مشترك في أعلى باقة Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "ضمن كل مجموعة، تشترك النماذج في حد أسبوعي وحد لـ 5 ساعات. يتم استهلاك الحصة بما يتناسب مع تكلفة Token، لذا تدوم الحدود لفترة أطول مع المهام الأقصر أو النماذج الأكثر كفاءة. يعمل حد الـ 5 ساعات على موازنة الطلب الإجمالي لتوزيع السعة العالمية بعدالة، بينما يرتبط حدك الأسبوعي مباشرة بباقتك.",
          "Manage project folders and settings.": "إدارة مجلدات المشروع وإعداداته.",
          "Manage workspace folders and settings.": "إدارة مجلدات مساحة العمل وإعداداتها.",
          "Mcp Tools": "أدوات MCP",
          "Run until the specified goal is completely finished.": "الاستمرار في التشغيل حتى يكتمل الهدف المحدد تماماً.",
          "Compact the conversation now (summarize history to free up the context window).": "ضغط المحادثة الآن (تلخيص السجل لتحرير نافذة السياق).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "تشغيل تعليمة وفق جدول متكرر أو كمؤقت لمرة واحدة.",
          "Invoke a browser agent for web tasks.": "استدعاء وكيل المتصفح لمهام الويب.",
          "Plan carefully before executing a task.": "التخطيط بعناية قبل تنفيذ المهمة.",
          "Interview me to align on a plan.": "اسألني لتوافقنا على الخطة.",
          "Invoke a team of agents to autonomously tackle large projects.": "استدعاء فريق من الوكلاء لإنجاز المشاريع الكبيرة باستقلالية.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "حفظ تصحيح أو إعداد ليتذكره الوكيل في المهام القادمة.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "تشغيل سير عمل برمجي أو بحثي عميق متعدد الزوايا.",
          "Design and create a scheduled background automation.": "تصميم وإنشاء أتمتة مجدولة تعمل في الخلفية.",
          "Manage plugins — install, enable, disable, or create plugins.": "إدارة الإضافات — تثبيت أو تفعيل أو تعطيل أو إنشاء إضافات.",
          "Copy Project Name": "نسخ اسم المشروع",
          "Copy Workspace Name": "نسخ اسم مساحة العمل",
          "Project Settings": "إعدادات المشروع",
          "Workspace Settings": "إعدادات مساحة العمل",
          "Delete Project": "حذف المشروع",
          "Delete Workspace": "حذف مساحة العمل",
          "Archive Project": "أرشفة المشروع",
          "Archive Workspace": "أرشفة مساحة العمل",
          "Pin Project": "تثبيت المشروع",
          "Unpin Project": "إلغاء تثبيت المشروع",
          "Pin Workspace": "تثبيت مساحة العمل",
          "Unpin Workspace": "إلغاء تثبيت مساحة العمل",
          "Custom Order": "ترتيب مخصص",
          "Manual Order": "ترتيب يدوي",
          "Sort Projects": "ترتيب المشاريع",
          "Sort Workspaces": "ترتيب مساحات العمل",
          "Auto Pin": "تثبيت تلقائي"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        function arPlural(n, zero, one, two, few, many, other) {
          const a = Math.abs(n);
          if (a === 0) return zero;
          if (a === 1) return one;
          if (a === 2) return two;
          const m100 = a % 100;
          if (m100 >= 3 && m100 <= 10) return few;
          if (m100 >= 11 && m100 <= 99) return many;
          return other;
        }
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, nStr, u) => {
            const n = parseInt(nStr, 10);
            if (u === "day") return arPlural(n, "0 يوم", "يوم واحد", "يومين", nStr + " أيام", nStr + " يوماً", nStr + " يوم");
            if (u === "hour") return arPlural(n, "0 ساعة", "ساعة واحدة", "ساعتين", nStr + " ساعات", nStr + " ساعة", nStr + " ساعة");
            if (u === "minute") return arPlural(n, "0 دقيقة", "دقيقة واحدة", "دقيقتين", nStr + " دقائق", nStr + " دقيقة", nStr + " دقيقة");
            if (u === "second") return arPlural(n, "0 ثانية", "ثانية واحدة", "ثانيتين", nStr + " ثوانٍ", nStr + " ثانية", nStr + " ثانية");
            return nStr + " " + u;
          }).replace(/, and /g, " و").replace(/, /g, " و").replace(/ and /g, " و");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const kind = m[2] === "weekly" ? "حدك الأسبوعي" : "حدك لـ 5 ساعات";
              const usedPhrase = m[1] === "all" ? ("لقد استنفدت كامل " + kind) : ("لقد استخدمت جزءاً من " + kind);
              return text.replace(tr, () => usedPhrase + "؛ سيعاد تعيينه بالكامل خلال " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "خطتك: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "النماذج في هذه المجموعة: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "رصيد الذكاء الاصطناعي المتاح: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangUk:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Ukrainian strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Запитайте будь-що, @ — згадка, / — дії",
          "Ask anything, @ to mention": "Запитайте будь-що, @ — згадка",
          ", / for actions": ", / — дії",
          "No Model Selected": "Модель не вибрано",
          "No Models Available": "Немає доступних моделей",
          "No models are available for your current project or organization.": "Для вашого поточного проєкту або організації немає доступних моделей.",
          "No Project": "Без проєкту",
          "Main Agent": "Головний агент",
          "New Conversation": "Нова розмова",
          "New Workspace": "Новий робочий простір",
          "Thinking...": "Міркує...",
          "No conversations yet": "Розмов ще немає",
          "Pinned Conversations": "Закріплені розмови",
          "Search settings": "Пошук у налаштуваннях",
          "Knowledge Work": "Робота зі знаннями",
          "Simplified interface for research, writing, and everyday tasks.": "Спрощений інтерфейс для досліджень, письма та щоденних завдань.",
          "Software Engineering": "Розробка програмного забезпечення",
          "Full interface for coding, developer tools, and managing agents.": "Повний інтерфейс для програмування, інструментів розробника та керування агентами.",
          "Gemini Models": "Моделі Gemini",
          "Claude and GPT models": "Моделі Claude та GPT",
          "Weekly Limit Remaining": "Залишок тижневого ліміту",
          "Five Hour Limit Remaining": "Залишок 5-годинного ліміту",
          "You are subscribed to the best Google AI plan.": "У вас найвищий тариф Google AI.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "У межах кожної групи моделі спільно використовують тижневий та 5-годинний ліміти. Квота витрачається пропорційно вартості токенів, тому лімітів вистачить довше для коротших завдань або економічніших моделей. 5-годинний ліміт згладжує сукупне навантаження для справедливого розподілу глобальної потужності, а тижневий безпосередньо залежить від вашого тарифу.",
          "Manage project folders and settings.": "Керування теками й налаштуваннями проєкту.",
          "Manage workspace folders and settings.": "Керування теками й налаштуваннями робочого простору.",
          "Mcp Tools": "Інструменти MCP",
          "Run until the specified goal is completely finished.": "Виконувати, доки зазначена мета не буде повністю досягнута.",
          "Compact the conversation now (summarize history to free up the context window).": "Стиснути розмову зараз (підсумувати історію, щоб звільнити контекстне вікно).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Запускати інструкцію за повторюваним розкладом або як одноразовий таймер.",
          "Invoke a browser agent for web tasks.": "Викликати браузерного агента для вебзавдань.",
          "Plan carefully before executing a task.": "Ретельно спланувати перед виконанням завдання.",
          "Interview me to align on a plan.": "Поставте мені запитання, щоб узгодити план.",
          "Invoke a team of agents to autonomously tackle large projects.": "Викликати команду агентів для автономного виконання великих проєктів.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Зберегти виправлення або налаштування, щоб агент пам'ятав його в наступних завданнях.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Запустити глибокий багатосторонній робочий процес для коду або досліджень.",
          "Design and create a scheduled background automation.": "Спроєктувати й створити фонову автоматизацію за розкладом.",
          "Manage plugins — install, enable, disable, or create plugins.": "Керування плагінами — встановлення, увімкнення, вимкнення або створення плагінів.",
          "Copy Project Name": "Копіювати назву проєкту",
          "Copy Workspace Name": "Копіювати назву робочого простору",
          "Project Settings": "Налаштування проєкту",
          "Workspace Settings": "Налаштування робочого простору",
          "Delete Project": "Видалити проєкт",
          "Delete Workspace": "Видалити робочий простір",
          "Archive Project": "Архівувати проєкт",
          "Archive Workspace": "Архівувати робочий простір",
          "Pin Project": "Закріпити проєкт",
          "Unpin Project": "Відкріпити проєкт",
          "Pin Workspace": "Закріпити робочий простір",
          "Unpin Workspace": "Відкріпити робочий простір",
          "Custom Order": "Власний порядок",
          "Manual Order": "Ручний порядок",
          "Sort Projects": "Сортувати проєкти",
          "Sort Workspaces": "Сортувати робочі простори",
          "Auto Pin": "Автозакріплення"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        function ukPlural(n, one, few, many) {
          const a = Math.abs(n);
          const m10 = a % 10, m100 = a % 100;
          if (m10 === 1 && m100 !== 11) return one;
          if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
          return many;
        }
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, nStr, u) => {
            const n = parseInt(nStr, 10);
            if (u === "day") return ukPlural(n, nStr + " день", nStr + " дні", nStr + " днів");
            if (u === "hour") return ukPlural(n, nStr + " годину", nStr + " години", nStr + " годин");
            if (u === "minute") return ukPlural(n, nStr + " хвилину", nStr + " хвилини", nStr + " хвилин");
            if (u === "second") return ukPlural(n, nStr + " секунду", nStr + " секунди", nStr + " секунд");
            return nStr + " " + u;
          }).replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const kind = m[2] === "weekly" ? "тижневого ліміту" : "5-годинного ліміту";
              const usedPhrase = m[1] === "all" ? ("Ви використали весь обсяг " + kind) : ("Ви використали частину " + kind);
              return text.replace(tr, () => usedPhrase + "; ліміт повністю оновиться через " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Ваш тариф: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Моделі в цій групі: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Доступні AI-кредити: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangHe:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Hebrew strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "שאל כל דבר, @ לאזכור, / לפעולות",
          "Ask anything, @ to mention": "שאל כל דבר, @ לאזכור",
          ", / for actions": ", / לפעולות",
          "No Model Selected": "לא נבחר מודל",
          "No Models Available": "אין מודלים זמינים",
          "No models are available for your current project or organization.": "אין מודלים זמינים עבור הפרויקט או הארגון הנוכחיים שלך.",
          "No Project": "ללא פרויקט",
          "Main Agent": "סוכן ראשי",
          "New Conversation": "שיחה חדשה",
          "New Workspace": "סביבת עבודה חדשה",
          "Thinking...": "חושב...",
          "No conversations yet": "אין שיחות עדיין",
          "Pinned Conversations": "שיחות מוצמדות",
          "Search settings": "חיפוש בהגדרות",
          "Knowledge Work": "עבודת ידע",
          "Simplified interface for research, writing, and everyday tasks.": "ממשק מפושט למחקר, כתיבה ומשימות יומיומיות.",
          "Software Engineering": "הנדסת תוכנה",
          "Full interface for coding, developer tools, and managing agents.": "ממשק מלא לתכנות, כלי פיתוח וניהול סוכנים.",
          "Gemini Models": "מודלי Gemini",
          "Claude and GPT models": "מודלי Claude ו-GPT",
          "Weekly Limit Remaining": "יתרת המגבלה השבועית",
          "Five Hour Limit Remaining": "יתרת מגבלת 5 השעות",
          "You are subscribed to the best Google AI plan.": "אתה מנוי לתוכנית Google AI המובילה.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "בכל קבוצה המודלים חולקים מגבלה שבועית ומגבלת 5 שעות. המכסה נצרכת ביחס ישיר לעלות הטוקנים, ולכן המגבלות יספיקו ליותר זמן במשימות קצרות או במודלים חסכוניים יותר. מגבלת 5 השעות מאזנת ביקוש מצטבר לחלוקה הוגנת של קיבולת עולמית, ואילו המגבלה השבועית קשורה ישירות למסלול שלך.",
          "Manage project folders and settings.": "ניהול תיקיות והגדרות הפרויקט.",
          "Manage workspace folders and settings.": "ניהול תיקיות והגדרות סביבת העבודה.",
          "Mcp Tools": "כלי MCP",
          "Run until the specified goal is completely finished.": "פעל עד שהיעד שצוין יושלם במלואו.",
          "Compact the conversation now (summarize history to free up the context window).": "דחוס את השיחה כעת (סכם היסטוריה כדי לפנות את חלון ההקשר).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "הרץ הנחיה בלוח זמנים מחזורי או כטיימר חד-פעמי.",
          "Invoke a browser agent for web tasks.": "הפעל סוכן דפדפן למשימות אינטרנט.",
          "Plan carefully before executing a task.": "תכנן בקפידה לפני ביצוע משימה.",
          "Interview me to align on a plan.": "ראיין אותי כדי ליישר קו על תוכנית.",
          "Invoke a team of agents to autonomously tackle large projects.": "הפעל צוות סוכנים לטיפול עצמאי בפרויקטים גדולים.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "שמור תיקון או הגדרה כך שהסוכן יזכור אותם במשימות עתידיות.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "הרץ תהליך עבודה מעמיק ורב-זוויתי לקוד או מחקר.",
          "Design and create a scheduled background automation.": "תכנן וצור אוטומציית רקע מתוזמנת.",
          "Manage plugins — install, enable, disable, or create plugins.": "ניהול תוספים — התקנה, הפעלה, השבתה או יצירת תוספים.",
          "Copy Project Name": "העתק שם פרויקט",
          "Copy Workspace Name": "העתק שם סביבת עבודה",
          "Project Settings": "הגדרות פרויקט",
          "Workspace Settings": "הגדרות סביבת עבודה",
          "Delete Project": "מחק פרויקט",
          "Delete Workspace": "מחק סביבת עבודה",
          "Archive Project": "העבר פרויקט לארכיון",
          "Archive Workspace": "העבר סביבת עבודה לארכיון",
          "Pin Project": "הצמד פרויקט",
          "Unpin Project": "בטל הצמדת פרויקט",
          "Pin Workspace": "הצמד סביבת עבודה",
          "Unpin Workspace": "בטל הצמדת סביבת עבודה",
          "Custom Order": "סדר מותאם",
          "Manual Order": "סדר ידני",
          "Sort Projects": "מיין פרויקטים",
          "Sort Workspaces": "מיין סביבות עבודה",
          "Auto Pin": "הצמדה אוטומטית"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        function hePlural(n, one, two, other) {
          const a = Math.abs(n);
          if (a === 1) return one;
          if (a === 2 && two) return two;
          return other;
        }
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, nStr, u) => {
            const n = parseInt(nStr, 10);
            if (u === "day") return hePlural(n, "יום אחד", "יומיים", nStr + " ימים");
            if (u === "hour") return hePlural(n, "שעה אחת", "שעתיים", nStr + " שעות");
            if (u === "minute") return hePlural(n, "דקה אחת", "2 דקות", nStr + " דקות");
            if (u === "second") return hePlural(n, "שנייה אחת", "2 שניות", nStr + " שניות");
            return nStr + " " + u;
          }).replace(/, and /g, ", ").replace(/ and /g, ", ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const usedPhrase = m[1] === "all"
                ? ("ניצלת את מלוא " + (m[2] === "weekly" ? "המגבלה השבועית שלך" : "מגבלת 5 השעות שלך"))
                : ("השתמשת בחלק " + (m[2] === "weekly" ? "מהמגבלה השבועית שלך" : "ממגבלת 5 השעות שלך"));
              return text.replace(tr, () => usedPhrase + "; היא תתאפס במלואה בעוד " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "התוכנית שלך: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "מודלים בקבוצה זו: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "קרדיט AI זמין: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	case i18n.LangMs:
		return `      // Ancestor-aware O(1) DOM text/attribute interceptor for dynamic Malay strings
      (() => {
        const dict = {
          "Ask anything, @ to mention, / for actions": "Tanya apa sahaja, @ untuk sebut, / untuk tindakan",
          "Ask anything, @ to mention": "Tanya apa sahaja, @ untuk sebut",
          ", / for actions": ", / untuk tindakan",
          "No Model Selected": "Tiada Model Dipilih",
          "No Models Available": "Tiada Model Tersedia",
          "No models are available for your current project or organization.": "Tiada model tersedia untuk projek atau organisasi semasa anda.",
          "No Project": "Tiada Projek",
          "Main Agent": "Ejen Utama",
          "New Conversation": "Perbualan Baharu",
          "New Workspace": "Ruang Kerja Baharu",
          "Thinking...": "Sedang berfikir...",
          "No conversations yet": "Belum ada perbualan",
          "Pinned Conversations": "Perbualan Disemat",
          "Search settings": "Cari tetapan",
          "Knowledge Work": "Kerja Pengetahuan",
          "Simplified interface for research, writing, and everyday tasks.": "Antara muka ringkas untuk penyelidikan, penulisan dan tugasan harian.",
          "Software Engineering": "Kejuruteraan Perisian",
          "Full interface for coding, developer tools, and managing agents.": "Antara muka penuh untuk pengekodan, alat pembangun dan pengurusan ejen.",
          "Gemini Models": "Model Gemini",
          "Claude and GPT models": "Model Claude dan GPT",
          "Weekly Limit Remaining": "Baki Had Mingguan",
          "Five Hour Limit Remaining": "Baki Had 5 Jam",
          "You are subscribed to the best Google AI plan.": "Anda melanggan pelan Google AI terbaik.",
          "Within each group, models share a weekly limit and a 5-hour limit. Quota is consumed proportionally to the cost of the tokens. Thus, limits will last longer with shorter tasks or using more cost-effective models. The 5-hour limit smooths out aggregate demand to fairly distribute global capacity across all users, while your weekly limit is tied directly to your individual tier.": "Dalam setiap kumpulan, model berkongsi had mingguan dan had 5 jam. Kuota digunakan berkadar dengan kos token, jadi had bertahan lebih lama untuk tugasan yang lebih pendek atau model yang lebih jimat kos. Had 5 jam mengimbangi permintaan agregat bagi mengagihkan kapasiti global secara adil, manakala had mingguan terikat terus kepada peringkat pelan anda.",
          "Manage project folders and settings.": "Urus folder dan tetapan projek.",
          "Manage workspace folders and settings.": "Urus folder dan tetapan ruang kerja.",
          "Mcp Tools": "Alat MCP",
          "Run until the specified goal is completely finished.": "Jalankan sehingga matlamat yang ditetapkan selesai sepenuhnya.",
          "Compact the conversation now (summarize history to free up the context window).": "Padatkan perbualan sekarang (ringkaskan sejarah untuk mengosongkan tetingkap konteks).",
          "Run an instruction on a recurring schedule or as a one-time timer.": "Jalankan arahan mengikut jadual berulang atau sebagai pemasa sekali sahaja.",
          "Invoke a browser agent for web tasks.": "Panggil ejen pelayar untuk tugasan web.",
          "Plan carefully before executing a task.": "Rancang dengan teliti sebelum melaksanakan tugasan.",
          "Interview me to align on a plan.": "Temu bual saya untuk menyelaraskan rancangan.",
          "Invoke a team of agents to autonomously tackle large projects.": "Panggil pasukan ejen untuk menangani projek besar secara autonomi.",
          "Persist a correction or setup so the agent remembers it in future tasks.": "Simpan pembetulan atau persediaan supaya ejen mengingatinya dalam tugasan akan datang.",
          "Run a deep-thinking, multi-perspective coding or research workflow.": "Jalankan aliran kerja pengekodan atau penyelidikan berfikir mendalam dari pelbagai sudut.",
          "Design and create a scheduled background automation.": "Reka bentuk dan cipta automasi latar belakang berjadual.",
          "Manage plugins — install, enable, disable, or create plugins.": "Urus pemalam — pasang, dayakan, nyahdayakan atau cipta pemalam.",
          "Copy Project Name": "Salin Nama Projek",
          "Copy Workspace Name": "Salin Nama Ruang Kerja",
          "Project Settings": "Tetapan Projek",
          "Workspace Settings": "Tetapan Ruang Kerja",
          "Delete Project": "Padam Projek",
          "Delete Workspace": "Padam Ruang Kerja",
          "Archive Project": "Arkibkan Projek",
          "Archive Workspace": "Arkibkan Ruang Kerja",
          "Pin Project": "Sematkan Projek",
          "Unpin Project": "Nyahsemat Projek",
          "Pin Workspace": "Sematkan Ruang Kerja",
          "Unpin Workspace": "Nyahsemat Ruang Kerja",
          "Custom Order": "Susunan Tersuai",
          "Manual Order": "Susunan Manual",
          "Sort Projects": "Isih Projek",
          "Sort Workspaces": "Isih Ruang Kerja",
          "Auto Pin": "Auto-Semat"
        };
        const reQuotaUsed = /^You have used (some|all) of your (weekly|5-hour) limit, it will fully refresh in (.+)\.$/;
        const reQuotaGroup = /^Models within this group: (.+)$/;
        const reYourPlan = /^Your plan: (.+)$/;
        const reAvailCredits = /^Available AI credits: (.+)$/;
        const reDurUnit = /(\d+)\s+(day|hour|minute|second)s?/g;
        function fmtDur(s) {
          return s.replace(reDurUnit, (_, nStr, u) => {
            if (u === "day") return nStr + " hari";
            if (u === "hour") return nStr + " jam";
            if (u === "minute") return nStr + " minit";
            if (u === "second") return nStr + " saat";
            return nStr + " " + u;
          }).replace(/, and /g, " ").replace(/, /g, " ").replace(/ and /g, " ");
        }
        function translateText(text) {
          if (typeof text !== "string" || text.length === 0 || text.length > 520) return text;
          const tr = text.trim();
          if (!tr) return text;
          if (Object.prototype.hasOwnProperty.call(dict, tr)) return text.replace(tr, () => dict[tr]);
          let m;
          const c0 = tr.charCodeAt(0);
          if (c0 === 89) {
            if ((m = reQuotaUsed.exec(tr))) {
              const kind = m[2] === "weekly" ? "had mingguan" : "had 5 jam";
              const usedPhrase = m[1] === "all" ? ("Anda telah menggunakan kesemua " + kind + " anda") : ("Anda telah menggunakan sebahagian daripada " + kind + " anda");
              return text.replace(tr, () => usedPhrase + "; ia akan ditetapkan semula sepenuhnya dalam " + fmtDur(m[3]) + ".");
            }
            if ((m = reYourPlan.exec(tr))) return text.replace(tr, () => "Pelan anda: " + m[1]);
          } else if (c0 === 77 && (m = reQuotaGroup.exec(tr))) {
            return text.replace(tr, () => "Model dalam kumpulan ini: " + m[1]);
          } else if (c0 === 65 && (m = reAvailCredits.exec(tr))) {
            return text.replace(tr, () => "Kredit AI tersedia: " + m[1]);
          }
          return text;
        }` + safeHooksJS + `
      })();`
	default:
		return ""
	}
}
