import test from "node:test";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { readBundledAsset } from "./test_asset_loader.mjs";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const repoRoot = path.resolve(__dirname, "..");

test("v2.42 inline <automation-card sidecar-id=...> wired across Web, iOS, and Android", () => {
  const webMedia = readBundledAsset(path.join(repoRoot, "web/js/media.js"));
  const webInit = readBundledAsset(path.join(repoRoot, "web/js/init.js"));
  const webPhase3 = readBundledAsset(path.join(repoRoot, "web/js/phase3.js"));
  assert.match(webMedia, /automation-card/);
  assert.match(webMedia, /hydrateAutomationCards/);
  assert.match(webMedia, /enableAutomationFromCard/);
  assert.match(webInit, /enable-automation-card/);
  assert.match(webInit, /open-automation-card/);
  assert.match(webPhase3, /openAutomationDetail/);

  const iosParser = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/MarkdownParser.swift"), "utf8");
  const iosContent = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/MarkdownContentView.swift"), "utf8");
  assert.match(iosParser, /parseStandaloneAutomationCard/);
  assert.match(iosContent, /AutomationCardBlockView/);

  const androidParser = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/MarkdownParser.kt"),
    "utf8"
  );
  const androidBlocks = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/MarkdownBlockViews.kt"),
    "utf8"
  );
  assert.match(androidParser, /parseStandaloneAutomationCard/);
  assert.match(androidBlocks, /AutomationCardBlockView/);
});

test("v2.42 plugin needsReview & hooksJson wired across Web, iOS, and Android", () => {
  const webMedia = readBundledAsset(path.join(repoRoot, "web/js/media.js"));
  const webPhase3 = readBundledAsset(path.join(repoRoot, "web/js/phase3.js"));
  assert.match(webMedia, /installed_needs_review/);
  assert.match(webPhase3, /needsReview/);

  const iosModels = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Models/SwarmModels.swift"), "utf8");
  const iosContent = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/MarkdownContentView.swift"), "utf8");
  const iosSheet = fs.readFileSync(
    path.join(repoRoot, "ios/Multigravity/Views/McpSkillsSheet+PluginsAutomationsTasks.swift"),
    "utf8"
  );
  assert.match(iosModels, /public let needsReview: Bool/);
  assert.match(iosModels, /public let hooksJson: String\?/);
  assert.match(iosContent, /installedNeedsReview/);
  assert.match(iosSheet, /plugin\.needsReview/);

  const androidModels = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/data/model/GatewayExtras.kt"),
    "utf8"
  );
  const androidBlocks = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/MarkdownBlockViews.kt"),
    "utf8"
  );
  const androidCards = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/McpSkillsCards.kt"),
    "utf8"
  );
  assert.match(androidModels, /val needsReview: Boolean = false/);
  assert.match(androidModels, /val hooksJson: String\? = null/);
  assert.match(androidBlocks, /InstalledNeedsReview/);
  assert.match(androidCards, /plugin\.needsReview/);
});

test("v2.42 MCP & Elicitation collapsible toolArguments wired across Web, iOS, and Android", () => {
  const webChat = readBundledAsset(path.join(repoRoot, "web/js/chat.js"));
  assert.match(webChat, /interaction-tool-args/);
  assert.match(webChat, /查看工具参数/);

  const iosTrajectory = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Models/Trajectory.swift"), "utf8");
  const iosCard = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/InteractionCardView.swift"), "utf8");
  assert.match(iosTrajectory, /public let toolArguments: String\?/);
  assert.match(iosCard, /toolArgumentsView/);
  assert.match(iosCard, /查看工具参数/);

  const androidModel = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/data/model/Interaction.kt"),
    "utf8"
  );
  const androidCard = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/InteractionCard.kt"),
    "utf8"
  );
  assert.match(androidModel, /val toolArguments: String\? = null/);
  assert.match(androidCard, /isToolArgsExpanded/);
  assert.match(androidCard, /查看工具参数/);
});

test("v2.42 image upload max dimension >= 2000px and 5s quota refresh timers across clients", () => {
  const webCore = fs.readFileSync(path.join(repoRoot, "web/js/core.js"), "utf8");
  assert.match(webCore, /UPLOAD_IMAGE_MAX_DIM\s*=\s*2000\b/);

  const iosActions = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/ChatView+Actions.swift"), "utf8");
  const iosPicker = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/AttachmentPickerSheet.swift"), "utf8");
  assert.match(iosActions, /let maxDim: CGFloat = 2000\b/);
  assert.match(iosPicker, /maxDimension: CGFloat = 2000\b/);

  const webCockpit = readBundledAsset(path.join(repoRoot, "web/js/cockpit.js"));
  const webModels = fs.readFileSync(path.join(repoRoot, "web/js/models.js"), "utf8");
  assert.match(webCockpit, /5000/);
  assert.match(webModels, /5000/);

  const iosQuota = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/AccountQuotaSheet.swift"), "utf8");
  const iosModelPicker = fs.readFileSync(path.join(repoRoot, "ios/Multigravity/Views/ModelSlidePickerOverlay.swift"), "utf8");
  assert.match(iosQuota, /5_000_000_000/);
  assert.match(iosModelPicker, /5_000_000_000/);

  const androidQuota = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/AccountQuotaSheet.kt"),
    "utf8"
  );
  const androidModelPicker = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/ModelSlidePickerOverlay.kt"),
    "utf8"
  );
  assert.match(androidQuota, /delay\(5_000L\)/);
  assert.match(androidModelPicker, /delay\(5_000L\)/);
});

test("#245 Alert Types surfaces Auto-Compact shortcut with single source of truth across Web, iOS, and Android", () => {
  const html = fs.readFileSync(path.join(repoRoot, "web/index.html"), "utf8");
  assert.match(html, /id="btn-alert-auto-compact"/);
  assert.match(html, /id="settings-alert-auto-compact-summary"/);
  assert.match(html, /data-i18n="上下文压缩建议"/);

  const v233 = fs.readFileSync(path.join(repoRoot, "web/js/v233.js"), "utf8");
  assert.match(v233, /btn-alert-auto-compact/);
  assert.match(v233, /returnTo:\s*"alerts"/);
  assert.match(v233, /focusAutoCompact:\s*true/);
  assert.match(v233, /if \(parent === "alerts"\) return "提醒内容";/);

  const initJs = readBundledAsset(path.join(repoRoot, "web/js/init.js"));
  assert.match(initJs, /settings-alert-auto-compact-summary/);

  const iosView = fs.readFileSync(
    path.join(repoRoot, "ios/Multigravity/Views/Settings+NotificationsAndDisplay.swift"),
    "utf8"
  );
  assert.match(iosView, /AutoCompactSettingsView\(\)/);
  assert.match(iosView, /上下文压缩建议/);
  assert.match(iosView, /aiAssist\.prefs\.autoCompactSummaryText/);
  assert.match(iosView, /aiAssist\.fetchStatus\(\)/);

  const androidAlerts = fs.readFileSync(
    path.join(repoRoot, "android/app/src/main/java/com/antigravity/mobile/ui/components/SettingsNotificationsSubpages.kt"),
    "utf8"
  );
  assert.match(androidAlerts, /"上下文压缩建议"\.loc/);
  assert.match(androidAlerts, /formatAutoCompactSummary\(aiAssistPrefs\)/);
  assert.match(androidAlerts, /AutoCompactSettingsDialog\(/);
});
