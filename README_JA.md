# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <b>日本語</b>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**席を離れても、スマホから Antigravity の作業を続けられます。**

Multigravity は Google Antigravity 向けに独自に開発した MIT ライセンスのオープンソースアプリです。スマホで差分を確認し、ロック画面や Apple Watch からコマンドを承認。iOS・Android のホーム画面／ロック画面ウィジェットで 5 時間枠と週間クォータ残量もリアルタイムに追跡できます。

**iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / 正式版 v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/ja.html) · [メディアキット](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> ホストがなくても、モバイルアプリのオフラインデモを試せます。

<p align="center">
  <img src="images/ja/hero.jpg" alt="Multigravity — Google Antigravity のネイティブモバイルコンパニオン" width="760" />
</p>

## ⚡ クイックスタート

**1.** PC またはサーバーをオンラインに保ち、Antigravity デスクトップアプリにログインして起動したままにします。ヘッドレス環境では CLI サーバーを起動してください。`agy` の対話画面を開くだけでは接続できません。 [Antigravity CLI](docs/agy_cli_guide_ja.md)

**2.** いずれかの方法でゲートウェイをインストールし、`mgy` をフォアグラウンドで実行したままにします。すでにサービスが動いている場合はペアリングに進みます。

- **PCのAIに一括インストール依頼（推奨）** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md を読み込み、このPCに Multigravity (mgy) をバックグラウンド常駐サービスとしてインストール・設定し、スマホ接続用のペアリングQRコードまたはリンクを表示してください。
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- 任意 · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- 任意 · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** アプリで QR コードを読み取るか、ゲートウェイが表示する URL をブラウザーで開きます。未登録の状態で初めて起動すると QR コードが表示されます。期限切れ、表示されない場合、サービス稼働中はホストで `mgy service status` を確認して `mgy pair` を実行します。

目的のホストの会話を開いてみましょう。一覧が空ならワークスペース、アカウント、接続を確認します。コードは既定で 5 分間、1 回のみ有効です。QR コードやリンクを他人と共有しないでください。

> 通常のペアリングでスマホに Google パスワードを入力する必要はありません。中継経由のセッションは端末と自分のゲートウェイ間でエンドツーエンド暗号化されます。 [セキュリティ](SECURITY.md) · [プライバシー](PRIVACY.md)

## ✨ 主な機能

Multigravity は LAN、Tailscale、IPv6、自分で運用できる中継経由で作業環境に接続します。PTY 端末、Git のコミットとプッシュ、全二重音声、Dynamic Island に対応し、画面と通知は 20 言語で利用できます。

https://github.com/user-attachments/assets/b282e7eb-9bc7-4581-95f7-ef401ad98abd

<details>
<summary>画面例</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_01_home_apns.jpg" alt="全体俯瞰と純正 APNs 通知" /><br/><b>全体俯瞰＆APNs 通知</b><br/><sub>純正 APNs 承認バナー、ステータスバッジ、バックグラウンドタスク、5h 枠</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_02_island_widget.jpg" alt="Dynamic Island とホームウィジェット" /><br/><b>Dynamic Island＆ウィジェット</b><br/><sub>コンパクト島の進捗表示＋ホーム画面 4×4 クォータ＆アクティブ会話</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_03_island_approval.jpg" alt="Dynamic Island 展開ワンタップ承認" /><br/><b>Dynamic Island ワンタップ承認</b><br/><sub>長押し展開でアプリを開かず本番コマンドを即座に許可・拒否</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_04_lockscreen_live.jpg" alt="ロック画面ライブアクティビティ" /><br/><b>ロック画面ライブアクティビティ</b><br/><sub>ステップ進捗と許可・拒否ボタン、APNs 通知をロック画面で完結</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_05_quota_accounts.jpg" alt="アカウントと残枠ダッシュボード" /><br/><b>アカウント＆クォータ</b><br/><sub>5時間 / 週間クォータの消費ペース計、Ultra / Pro / Free 即時切替</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_06_token_history.jpg" alt="トークン履歴ヒートマップ" /><br/><b>トークン履歴＆内訳</b><br/><sub>直近 20 週ヒートマップ、キャッシュ率、Gemini 4 Neon 等モデル別集計</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_07_model_picker.jpg" alt="Gemini 4 Neon 2列モデルスイッチャー" /><br/><b>2列モデルスイッチャー</b><br/><sub>Gemini 4 Neon (Extra/High)・Orchestrator・Opus 5.5 をスライド即切替</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_08_cmd_approval.jpg" alt="本番コマンド安全承認ゲート" /><br/><b>高リスクコマンド承認</b><br/><sub>事前ドライラン結果と実行コマンドを明示し、細粒度で許可・拒否</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_09_swarm_hive.jpg" alt="Swarm 蜂群 Hive グラフ" /><br/><b>Swarm 蜂群グラフ</b><br/><sub>デスクトップ同等の `/teamwork` Hive トポロジと共有ボードを可視化</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_10_plan_mermaid.jpg" alt="Mermaid 構成図とワンタップ進める" /><br/><b>プラン確認＆承認</b><br/><sub>オフライン Mermaid 構成図と実装計画を同時確認し、ワンタップで実行</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_11_workflow_subagents.jpg" alt="並列サブエージェントワークフロー" /><br/><b>並列サブエージェント</b><br/><sub>複数サブエージェントの進捗とステップをリアルタイムに一覧・詳細閲覧</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ja/screen_12_changes_diff.jpg" alt="この会話の変更 Diff プレビュー" /><br/><b>コード変更＆Diff 確認</b><br/><sub>変更ファイル一覧、追加・削除行数、インライン Diff を手元でレビュー</sub></td>
  </tr>
</table>

> 画面例 · Demo Mode · Multigravity v1.3.0 · Antigravity 2.36.0

### 📱 iPhone Duo 折りたたみネイティブ対応

**iPhone Duo** および iOS 27.1+ の折りたたみ体験にネイティブ最適化しています。閉じたカバー画面では純正の右側縦ツールバーと中央揃えのチャットタイトルを維持し、180° 展開時は 342pt 比率の 2 ペイン作業台＋統一トップバーへ自動切替。**Book 90° 姿勢**では `ReservedRegion (.division)` により分割境界を物理的な折り目にぴったり揃え、開閉や回転時も `ChatSessionStore` でストリーミング会話・下書き・スクロール位置を途切れず保持します。

<p align="center">
  <img src="images/ja/duo_showcase.jpg" alt="Multigravity for iPhone Duo — カバー縦レール＆Book姿勢の折り目揃え2ペイン作業台" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/ja/duo_01_inner_workflow.jpg" alt="iPhone Duo 展開2ペイン 並列サブエージェントワークフロー" /><br/><b>展開 2 ペイン · 並列サブエージェント</b><br/><sub>342pt サイドバー＋統一ヘッダーで全会話・5h 枠と並列サブエージェントを同時操作</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ja/duo_02_inner_mermaid.jpg" alt="iPhone Duo 展開2ペイン オフライン Mermaid 構成図とワンタップ進める" /><br/><b>展開 2 ペイン · Mermaid プラン承認</b><br/><sub>大画面でオフライン Mermaid 構成図と基準指標を確認し、ワンタップで Proceed</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ja/duo_03_inner_step_plan.jpg" alt="iPhone Duo 展開2ペイン ステップ計画カードとリアルタイムタイマー" /><br/><b>展開 2 ペイン · ステップ計画＆計測</b><br/><sub>デスクトップ同等のステップチェックリスト・経過時間・並列タスクを 1 画面で監視</sub></td>
  </tr>
</table>

</details>

<details>
<summary>その他の機能</summary>

- **2 状態「新規チャット Launchpad」＆アカウント別モデル同期**：コンパクト／展開の 2 状態で使えるモバイル Launchpad と端末間同期ショートカットにより、スラッシュコマンドやワークフローを即座に起動。アカウントごとの**メイン／サブモデル設定も端末間で自動同期**します。
- **ステップ計画カード・オフライン KaTeX＆オンデマンド全画面コンポーザー**：全クライアントで**ステップ計画カード**・**非破壊のオンデマンド全画面コンポーザー**・**会話ソートモード**・`Working` 行・**手動スクロール時の自動追従一時停止**・**全ターン目次＆64 MiB 超履歴のストリーミング復号**をネイティブ実装。180 言語以上の構文ハイライト、高視認ライトモード・インラインコード（`#D97706`）、単語単位 Diff、**オフライン KaTeX 数式（`mhchem`・ローカルフォント同梱）**、Mermaid 自動修復、**インタラクティブ HTML 成果物カード**、テーマ注入 **MCP Apps (`ui://`) / Generative UI**、高密度 PDF プレビューを備えています。
- **インタラクティブ承認・会話別権限上書き・高リスク Diff プレビュー**：単一＆**複数選択 `ask_question`**、要約ヘッダー＋折りたたみ Diff 付き高リスクコマンド承認、**Agent Inbox 承認ピン留め**、スコープ限定書き込み承認、**会話ごとの権限モード上書き**（`Review` / `Auto` / `Turbo` のタップ循環＆スライドアップ選択）、プラグイン権限取り消し、未信頼ワークスペースのワンタップ信頼付与に対応します。
- **プラン承認・`/btw` 引き出しドロワー・複数スラッシュ・アーカイブ**：ワンタップ `Proceed`、**会話アーカイブ**、Fork / Worktree 分岐、コードロールバック、1 通のメッセージでの**複数順序付き `/slash` コマンド**実行に対応。カード下部に収まる **`/btw` 引き出しドロワー＆ツリー接続線**と `/skill` タッププレビューも備えています。
- **動的ワークフロー全ライフサイクル (`run_workflow`)**：組み込みテンプレートからのクイック起動に対応。Python オーケストレーションスクリプトを安全承認カードで確実にインターセプトし、ステージパイプライン、**実稼働モデルを表示**するグループ化並列サブエージェントグリッド、ターミナルログ、JSON 成果物をリアルタイムに表示します。
- **Swarm ボードとリアルタイムターミナル**：デスクトップ同等の Swarm コラボレーションボード（`/swarm`）にページング、**完全 Markdown ネストリスト＆最下部ジャンプボタン**、**稼働中 Swarm セッションの最上位表示＋ドット絵ミツバチバッジ**を搭載。ネイティブ PTY ターミナル WebSocket、MCP Server 動的切替、Agent Memories CRUD に対応します。
- **デスクトップ準拠の定期実行＆グローバルタスクセンター**：全クライアントで **Prompt からの自動化作成**・詳細確認・編集・今すぐ実行に対応（スケジュール起動プロンプト吹き出しは初期折りたたみ＆タップ展開）。全セッションのバックグラウンドタスクとターミナルログ Tail を監視できます。
- **リアルタイム音声通話・音声入力・読み上げ**：全プラットフォームで Antigravity フルデュプレックス音声プロトコルに対応（iOS ではハードウェアレベルの音響エコーキャンセル AEC を有効化）。ストリーミング音声ディクテーション、回答の音声読み上げ（Narration）、リアルタイム字幕、割り込み発話、倍速再生をサポートします。
- **リアルタイムのコンテキスト内訳・トークン集計・スループット**：チャット上部バーにコンテキスト使用率リング、**コンテキスト内訳（Context Breakdown）と Top 3 消費ステップへのワンタップジャンプ**、トークン集計・圧縮上限ガイド、`TTFT / TPS` 生成速度を表示。上限付近ではワンタップ `/compact` レスキューカードへ自動昇格します。
- **フルサイズクォータ＆アクティブチャットウィジェット・車載詳細ステップ（iOS）**：全サイズ対応のクォータウィジェット（`Inline` / `Circular` / `Rectangular` / `Small`〜`ExtraLarge`）に加え、複数セッションの進行状況を一覧できる **`AgentStatusWidget`（アクティブチャット `Small`〜`Large`）** を搭載（iPhone / iPad / StandBy / iOS 26 CarPlay / Mac デスクトップ対応）。CarPlay ダッシュボードと Apple Watch スマートスタックでも、高コントラストな 2 段表示で現在ステップと承認待ちをひと目で確認できます。
- **コード＆ワークスペース管理**：ホーム画面でのプロジェクト / Chat インライン絞り込み、ローカルワークスペース新規作成、**ローカルフォルダ選択・ディレクトリ作成・非同期進捗＆自動登録を備えた GitHub リポジトリクローン**、SQLite FTS5 による会話全文の高速検索、Markdown エクスポート、`Changes` Diff 閲覧、キャッシュ最適化された `git status` とネイティブ `Commit & Push`・ブランチ管理に対応。セッション一覧とチャット内には **GitHub PR のリアルタイムステータスバッジと詳細ポップアップ**が自動連携され、`/slash` コマンド、操作ヒント＆ジェスチャーガイド、MCP / スキルヘルスダッシュボードも備えています。
- **クロスデバイスカーソルと物理ハードウェア連携**：Follow-Me カーソルエンジンがデスクトップとモバイル間のアクティブセッションを自動調停。`integrations/yoooclaw/` 経由でウェアラブルデバイスの物理ボタンから音声をアクティブセッションへ直接送信できます。

</details>

## 📊 Multigravity iOS / Android Google Antigravity クォータ残量ウィジェット（5 時間枠・週間枠）

Multigravity は **iOS**（WidgetKit：ホーム画面・ロック画面・スタンバイ・iPad・CarPlay・Apple Watch コンプリケーション）と **Android**（ホーム画面ウィジェット）の両方で、**5 時間枠と週間枠のクォータ残量・リセットカウントダウン**をリアルタイムに表示します。

- **5 時間枠・週間枠と消費ペースをひと目で確認：** Gemini・Claude 各枠の残量%、リセットまでのカウントダウン、消費ペース針をアプリを開かずに確認でき、残量低下アラート（既定 `≤20%` 警告・`≤5%` 危険、60 分消費ペース ETA 付き）や早期ボーナスリセット通知も日本語で受信できます。
- **ローカル直結の動作モデル：** 通常の利用（チャット・クォータ残量ウィジェット・ロック画面承認）では、自分の PC 上でログイン済みの Antigravity へローカル（LAN / Tailscale / IPv6 / E2EE 中継 `mgy-e2ee-v1`）から直接接続するだけで動作し、スマホでの Google ログインや外部クラウドへの認証保管は不要です。 [クォータ残量ウィジェット・承認ガイド](https://multigravity.app/ja-quota-widget.html) · [セキュリティと E2EE](https://multigravity.app/ja-security.html)

## 🔔 Multigravity ロック画面・Dynamic Island ワンタップ承認＆Google Antigravity `/swarm` 監視

PC から離れていても、リモートデスクトップ（VNC/RDP）やモバイル SSH/tmux を開かずに **iPhone・iPad・Apple Watch・Android** から Google Antigravity のコマンド承認と `/swarm` 監視を完結できます。

- **iPhone ロック画面・Dynamic Island（ライブアクティビティ）・Apple Watch でワンタップ承認：** ターミナルコマンド実行やファイル変更の確認待ちが発生すると APNs/FCM で即座に通知。アプリをバックグラウンドに置いたまま Dynamic Island やロック画面で進捗と Diff を確認し、その場で **許可 / 拒否** できます（MIT ライセンス・無料・追加サブスク不要）。
- **iPhone / iPad ネイティブ `/swarm` ハニカム監視：** 並列エージェントの稼働状況（`working` / `waiting` / `stopped`）と実稼働モデル（Gemini 4 Neon / Hydrogen / Carbon / Claude）を六角形ハニカムで一覧表示。iPadOS と折りたたみ Android の 2 ペイン表示にも対応します。
- **バックグラウンド維持＆ホストスリープ防止：** Host Sleep Guard がタスク実行中の PC アイドルスリープを防ぎつつ、`mgy-e2ee-v1` 暗号化中継で Wi-Fi / 5G 切替後も途切れず操作を継続できます。 [`/swarm` 監視・Dynamic Island ロック画面承認ガイド](https://multigravity.app/ja-swarm-mobile.html) · [公式アプリ vs Multigravity 比較](https://multigravity.app/ja-mobile-guide.html)

## ❓ よくある質問（FAQ）

**PC の電源を切っても作業できますか？**

ローカルの作業にはオンラインのホストが必要です。Google Remote Agents は PC の電源を切ってもクラウドで処理を続けられます。Google Remote Control は暗号化された WebRTC でオンラインのホストに直接または中継経由で接続します。 [Remote Control](https://antigravity.google/docs/remote-control/)

**スマホで Google へのログインが必要ですか？**

自分のゲートウェイとペアリングします。任意のアカウント切り替え機能はローカルの OAuth 認証情報を読み、必要に応じて Google で更新し、Antigravity を再起動することがあります。モデルへのリクエストは選択した事業者が処理する場合があります。

通知を有効にすると、中継サービスが通知内容を一時的に処理し、Apple または Google が配信します。厳格なマスキングは既定で無効です。`MGY_PUSH_REDACT=1` を設定するか、通知を無効にしてください。外部 AI や Webhook には設定に応じたデータが送られます。 [セキュリティ](SECURITY.md) · [プライバシー](PRIVACY.md)

**外出先で 100 MiB のファイルを送れないのはなぜですか？**

直結時は 1 ファイルあたり既定で 200 MiB までで、設定を変更できます。中継時は 64 MiB と設定値の小さい方が上限です。アプリ、ファイル形式、上流サービスにも制限があります。

**正式版とテスト版のどちらを使えばよいですか？**

普段は正式版をおすすめします。テスト版の配布物は Beta ページを確認してください。iOS のテストは TestFlight を推奨します。利用できるビルドはグループごとに異なります。 [正式版](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · 自己署名用ファイルは Beta の Assets に `*-unsigned.ipa` がある場合のみ入手できます。自己署名版では公式の APNs 通知とライブアクティビティのリモート更新は使えません。
- **Android** · Google Play 版はストア更新、システムの写真選択、標準の FCM 通知を使います。Direct 版はアプリ内更新、内蔵の写真選択、dataSync フォアグラウンドサービスに対応。Beta APK は Direct 版です。パッケージが異なるため、上書きには同一経路、互換性のある署名とバージョンコードが必要です。 Direct v1.2.6 以前は署名が異なります。バックアップ後に一度アンインストールし、再インストールしてください。
- **Beta** · 5 時間枠の事前リクエストは既定で無効です。有効にすると利用枠を消費する場合があります。

## Google Antigravity 公式アプリ / Remote Control vs Multigravity（iPhone / Android）

ネイティブアプリの比較です。利用可否はネットワーク、ストアの地域、組織のポリシーにも依存します。 · 2026-12-26

| 比較項目 | Google Antigravity Mobile（公式） | Multigravity（無料 · MIT ネイティブ） |
| :--- | :--- | :--- |
| **対応 OS・端末** | iOS / iPadOS 26+ · Android 14+（スマホ・折りたたみ・タブレット；端末言語に追従） | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA（日本語含む 20 言語） |
| **リモート操作・承認** | 承認、Android 通知からの返信、差分、localhost プレビュー、音声入力、Swarm；PC オフで動くクラウド Remote Agents | APNs / FCM ロック画面＆Dynamic Island ワンタップ承認、Apple Watch 2 段階承認、差分、localhost プレビュー、`/swarm` Hive |
| **クォータ＆開発機能** | [Google 公式概要](https://antigravity.google/docs/mobile/overview/) · [ワークフロー](https://antigravity.google/docs/mobile/workflows/) | 5 時間 / 週間クォータウィジェット（使用中アカウントはローカル取得・待機分は必要時更新・自動切替は既定無効）、予約送信、PTY、Git Commit / Push、全二重音声 |
| **接続・対応地域** | Google Cloud / 暗号化 WebRTC；EEA・英国・スイスで制限、Gemini Enterprise 未対応 | ローカル `mgy` ゲートウェイ（LAN / Tailscale / IPv6 / `mgy-e2ee-v1`・自前リレー）；EEA・英国・スイス・Enterprise 対応（[詳細比較](https://multigravity.app/ja-mobile-guide.html)） |

Google のネイティブアプリは EEA、英国、スイスで制限があり、Gemini Enterprise は未対応です。対象の Gemini Team と従量課金制 Workspace では管理者の許可が必要な場合があります。Web 版は別の条件です。 [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ 主な CLI コマンドと設定

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[正式版 · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [インストールとトラブル対応](docs/installation_and_testing_guide_ja.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

単体で導入した場合は `mgy update` で新しい正式版、`mgy update --beta` でテスト版を取得します。新しい Beta から自動でダウングレードされません。次の正式版を待つか、手動で戻す前にバックアップと設定の互換性を確認してください。Homebrew は `brew upgrade mgy`、WinGet は `winget upgrade GHSaiMo.Multigravity` を使います。

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ アーキテクチャ概要</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

標準の中継に cloudflared の手動設定は不要です。予備としてインストーラーがダウンロードすることがあります。

```bash
mgy service install  # OS ネイティブ自動起動サービスを登録（Windows タスク スケジューラ / macOS launchd / Linux systemd）
mgy service status   # 自動起動サービス状態・ログを確認（start / stop / restart / logs -f / uninstall 対応）
mgy pair             # 新しいペアリング用 QR コードを発行（-copy / -uri / -hub 6 桁 Hub コード対応）
mgy hub              # マルチホスト集約 Hub を起動（LAN 内の mgy を自動スキャン、-headless 対応）
mgy hub pair <name>  # 検出された LAN 内 mgy を 6 桁確認コードでペアリング接続
mgy cockpit          # Cockpit レポートサービスおよびトークンを設定
mgy cloudflare       # Cloudflare トンネルを設定（エイリアス: mgy cf）
mgy list             # ペアリング済みデバイス一覧を表示
mgy help             # 全コマンド一覧と起動オプションを表示
```

- **デフォルト設定パス**：`~/.multigravity/.env`（旧 `~/.antigravity-mobile/` からの自動マイグレーションに対応）。
- **詳細ドキュメント**：全体インデックスは [ドキュメント一覧](docs/README.md) を参照してください（[Antigravity CLI (`agy`) 連携・トラブルシューティングガイド](docs/agy_cli_guide_ja.md) · [セルフホストリレー（BYO-Relay）構築ガイド](docs/self_hosted_relay_guide_ja.md) · [IPv6 直結設定ガイド](docs/ipv6_direct_guide_ja.md) · [マルチホスト Hub 接続ガイド](docs/hub_guide_ja.md) · [インストール＆運用テストガイド](docs/installation_and_testing_guide_ja.md) · [iOS ローカルビルドガイド](docs/ios_build_guide_ja.md) · [language_server RPC 技術ノート](docs/ls_rpc_integration_notes.md)）。

</details>

<details>
<summary>アンインストール</summary>

> **アンインストール** · 自動起動だけを解除するには `mgy service uninstall` を使い、前景のプロセスは別途停止します。削除スクリプトは既定で設定とペアリングを削除し、ほかの cloudflared トンネルも停止する可能性があります。先に保存して内容を確認してください。以下は設定と cloudflared の両方を残す例です。Homebrew は `brew uninstall mgy`、WinGet は `winget uninstall GHSaiMo.Multigravity` を使います。

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## ソースからのビルドと貢献

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_ja.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [セキュリティ](SECURITY.md) · [プライバシー](PRIVACY.md)

対応する Go ツールチェーンまたは自動選択を使います。`make test` は cmd と internal、`go test ./...` は web もテストします。

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [メディアキット](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 コミュニティエコシステム

公式の軽量な `mgy` CLI ゲートウェイに加えて、コミュニティ開発者によって公式 [CLI v1 `--json` 仕様](docs/cli_json_contract.md) に基づく独立したオープンソースのコンパニオンツールも構築されています：

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [紹介スレッド #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176)）  
  公式 `mgy` ゲートウェイ向けの軽量 GUI／システムトレイクライアント（Tauri v2 + Rust + React）。公式 `mgy` バイナリと `~/.multigravity` データディレクトリをそのまま再利用し、ゲートウェイ本体を変更しません。システムトレイ常駐（ウィンドウ終了時に WebView を自動解放）、コンソール非表示のプロセス管理と孤児プロセス防止、外部インスタンス／バックグラウンドサービスのワンクリック引き継ぎ、高解像度 QR ペアリングとリアルタイム状態反映、オンライン／オフライン端末の失効、マスク済みリアルタイムログ、ホワイトリスト制 `.env` ビジュアル編集、公式 `mgy` ワンクリック取得（SHA-256 検証）、プロキシ／ミラー高速化に対応。`mgy` と同じ **20 言語** の UI・トレイ表示（アラビア語・ヘブライ語の RTL 対応含む）を備え、**Windows (x64)** インストーラー／ポータブル版、**macOS (Apple Silicon)** `.dmg`、**Linux (x64)** `.deb` / `.AppImage` を提供しています。

> ℹ️ 上記プロジェクトはコミュニティ開発者によって独立して保守されており、本リポジトリの公式リリース物ではありません。不具合報告や機能要望は各プロジェクトのリポジトリへ直接 Issue をお寄せください。

---

<a id="telegram-group"></a>
## 💬 コミュニティ・フィードバック

### ✈️ Telegram グループ（グローバル）

不具合報告・機能リクエスト・使い方の相談や最新リリースの確認は、公式 Telegram グループ **[t.me/mgyapp](https://t.me/mgyapp)** へお気軽にご参加ください（どの言語でもお気軽にご参加ください！）。

<a id="wechat-group"></a>
### 💬 WeChat ユーザーグループ

まずは以下の QR コードを WeChat でスキャンして友だち追加し、**申請時のメッセージに `mgy` と記入**すると、**mgy WeChat ユーザーグループ**へ招待されます。追加できない場合は、下の予備 QR コードを開いてください：

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity WeChat ユーザーグループ QR コード（申請時に mgy と記入）" width="260" />
</p>

<details>
  <summary>追加できない場合：予備の WeChat QR コードを表示</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity 予備 WeChat QR コード（申請時に mgy と記入）" width="260" /><br/>
    <sub>上のアカウントを追加できない場合は、予備 QR コードをスキャンし、申請時に <b>mgy</b> と記入してください。</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ スポンサー・支援

**Multigravity** は完全無料・オープンソース・広告なしで、主要機能にペイウォールを設けていません。日々の開発効率向上に役立っていれば、**Ko-fi**（PayPal / Visa / Mastercard 対応・プラットフォーム手数料 0%）または **Afdian（爱发电）**（WeChat Pay / Alipay 対応）からご支援いただけると嬉しいです。いただいたご支援は以下の継続的な運用コストに優先的に充当します：

- 🌐 **グローバル・マルチリージョン・ゼロ知識リレープール (`mgy-relay`)** およびサーバー帯域費
- 🔔 **APNs / プッシュ通知リレー**・Cloudflare インフラおよび公式サイト運用費
- 🍎 **Apple Developer Program 年間メンバーシップ費**（iOS App Store 正式配信・TestFlight パブリックベータ維持のため）

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Support_Multigravity-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Ko-fi で Multigravity を支援" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Afdian で Multigravity を支援" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 謝辞

Multigravity が最初のひらめきから現在のマルチプラットフォーム・コンパニオンへと成長するまで、以下のコミュニティや仲間の皆さんのインスピレーション、支え、そして貢献に支えられてきました：

- **[@k7airos](https://github.com/k7airos)（阿康 / Akang ·「早早集市」コミュニティ主宰）**：Multigravity 誕生のきっかけとなった技術コミュニティ「早早集市」を立ち上げ、育んでくれたことに感謝します。2026 年 9 月、Antigravity や AI ツールをめぐる日々の議論の中からアイデアが生まれ、最初のネイティブ試作版と初回オープンソース公開、さらには初期テスターとのネットワーク接続方式の議論もすべてこの場から始まりました。また、本リポジトリ初のコミュニティ PR（[#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)）を提出し、iOS のモバイル回線環境で Tailscale／VPN エンドポイントへ自動切替できない重要なルーティング不具合を修正いただきました。
- **[@tuzkil](https://github.com/tuzkil)（BBB）**：初期からのコアテスター・サポーターとして、プッシュ通知の E2EE およびマルチノード集約ハブ（`mgy hub`）の中核的な設計アイデアを提供いただき、さらに Hub のアーキテクチャとセキュリティ境界に関する踏み込んだ監査フィードバック（[#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)）も寄せていただきました。
- **[@SKBL5694](https://github.com/SKBL5694)（白头像 / Baitouxiang）**：初期からのコアサポーター・共創者としてリポジトリ [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2) の PR から継続的に参加し、実運用での徹底的な検証からクロスプラットフォームの重要な不具合特定（[#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)）を多数報告いただいたほか、iOS 長文会話での入力遅延の根本解消、コンパクション後コンテキスト復元（Post-Compact Rehydration）の強化とプロジェクト単位フィルタ、読み取り専用 Lifecycle Hooks ビューア、iOS 通知権限同期とライブアクティビティのゾンビカード解消など重要な安定性改善を主導していただきました（[#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4)、[#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100)、[#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220)、[#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222)、[#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) など）。
- **[@iamtmac](https://github.com/iamtmac)（39）**：初期からのコアテスター・サポーターとして 2026 年 11 月から実環境のトラブルシュートに携わり、モバイル版プラグインタブのクラッシュ修正や Cockpit Tools v1.4 SQLite アカウントインデックス対応（[#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5)、[#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)）を貢献いただいたほか、Hub のデータ競合とノード IP 移行上書き防止、Relay 探索ソート整合性、クォータパネルのキャッシュ整合性、Inspector の死活判定、Windows ログローテーション対応といった中核バックエンドの境界不具合を多数修正していただきました（[#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)）。
- **[@Miles0liu](https://github.com/Miles0liu)（白牙 / Baiya）**：中核的なオープンソース貢献者として、Multigravity の全スタック、特に **iOS フロントエンドの UX と細部の磨き込み** に多大な貢献をしていただきました——すりガラス調のインプレース全画面コンポーザー、カーソル位置に応じた `@` メンションと誤タップ停止ガード、最下部スクロール判定の修正、会話ごとの権限モード上書き、展開時オンデマンドのステップ／思考翻訳、120Hz 左スワイプによる秒単位タイムスタンプ＆AI 応答時間表示、ドラッグ＆ドロップによる会話並び替え、iOS 18+ 後方互換、`@Observable` 描画最適化、自己署名ビルドのパラメータ化をカバー。さらに、クロスデバイス・ローミング下書きエンジン、カスタム AI アシスト API、Desktop／Web ワークベンチの多言語化、Go ゲートウェイの並行安全性・セキュリティ・パフォーマンス強化にも深く携わっていただきました。

また、コードの貢献、不具合報告、多言語ドキュメントの改善、コミュニティでの知見共有に携わってくださった **[すべてのオープンソース貢献者の皆さま](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** にも心より感謝申し上げます。皆さまの力が Multigravity を日々進化させています。

---

## 📄 ライセンス

本プロジェクトは [MIT License](LICENSE) のもとで公開されています。Issue や Pull Request を歓迎します！
