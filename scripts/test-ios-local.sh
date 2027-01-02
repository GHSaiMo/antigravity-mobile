#!/usr/bin/env bash
set -euo pipefail

# Local & CI unified iOS verification gate (zero DerivedData retained on disk).
# Usage:
#   bash scripts/test-ios-local.sh              # Run all 6 Swift/ShareExtension regression suites + clean unsigned xcodebuild
#   bash scripts/test-ios-local.sh --tests-only # Run only the 6 fast regression suites (~4s)
#   bash scripts/test-ios-local.sh --no-clean   # Run all 6 regression suites + incremental unsigned xcodebuild (used by CI)

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

TESTS_ONLY=false
CLEAN_BUILD=true

for arg in "$@"; do
  case "$arg" in
    --tests-only)
      TESTS_ONLY=true
      ;;
    --no-clean)
      CLEAN_BUILD=false
      ;;
    -h|--help)
      sed -n '3,9p' "$0" | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    *)
      echo "Unknown option: $arg" >&2
      exit 2
      ;;
  esac
done

if [ -z "${DEVELOPER_DIR:-}" ] && [ -d "/Applications/Xcode.app/Contents/Developer" ]; then
  export DEVELOPER_DIR="/Applications/Xcode.app/Contents/Developer"
fi

TMP_DIR="$(mktemp -d "${RUNNER_TEMP:-/tmp}/mgy-ios-tests.XXXXXX")"
DD_DIR=""
cleanup() {
  rm -rf "$TMP_DIR"
  if [ -n "$DD_DIR" ]; then
    rm -rf "$DD_DIR"
  fi
}
trap cleanup EXIT

echo "▶ [1/12] ShareExtension regression tests"
bash scripts/test-ios-share-extension.sh

echo "▶ [2/12] Chat message window and entry scroll regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/ChatMessageWindow.swift \
  ios/Tests/ChatMessageWindowTests.swift \
  -o "$TMP_DIR/chat-window-tests"
"$TMP_DIR/chat-window-tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/ChatScrollBottomPolicy.swift \
  ios/Tests/ChatScrollBottomPolicyTests.swift \
  -o "$TMP_DIR/chat-scroll-tests"
"$TMP_DIR/chat-scroll-tests"

echo "▶ [3/12] ChatMessageMergePolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ChatMessageMergePolicy.swift \
  ios/Tests/ChatMessageMergePolicyTests.swift \
  -o "$TMP_DIR/chat-merge-policy-tests"
"$TMP_DIR/chat-merge-policy-tests"

echo "▶ [4/12] BalancedTextConcat regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/BalancedTextConcat.swift \
  ios/Tests/BalancedTextConcatTests.swift \
  -o "$TMP_DIR/balanced-text-concat-tests"
"$TMP_DIR/balanced-text-concat-tests"

echo "▶ [5/12] PushPermissionSyncPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/PushPermissionSyncPolicy.swift \
  ios/Tests/PushPermissionSyncPolicyTests.swift \
  -o "$TMP_DIR/push-permission-sync-policy-tests"
"$TMP_DIR/push-permission-sync-policy-tests"

echo "▶ [6/12] LiveActivityZombieGuard regression tests"
swiftc -parse-as-library \
  ios/ActivityExtension/LiveActivityStalePolicy.swift \
  ios/Multigravity/Services/LiveActivityUploadPolicy.swift \
  ios/Multigravity/Services/LiveActivityRetentionPolicy.swift \
  ios/Tests/LiveActivityZombieGuardTests.swift \
  -o "$TMP_DIR/live-activity-zombie-tests"
"$TMP_DIR/live-activity-zombie-tests"

echo "▶ [7/12] AudioInputSessionPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/AudioInputSessionPolicy.swift \
  ios/Tests/AudioInputSessionPolicyTests.swift \
  -o "$TMP_DIR/audio-input-session-policy-tests"
"$TMP_DIR/audio-input-session-policy-tests"

echo "▶ [8/12] DuoNotificationCenterPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/DuoNotificationCenterPolicy.swift \
  ios/Tests/DuoNotificationCenterPolicyTests.swift \
  -o "$TMP_DIR/duo-notification-center-policy-tests"
"$TMP_DIR/duo-notification-center-policy-tests"

echo "▶ [9/12] ConversationDeleteCascadePolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ConversationDeleteCascadePolicy.swift \
  ios/Tests/ConversationDeleteCascadePolicyTests.swift \
  -o "$TMP_DIR/conversation-delete-cascade-policy-tests"
"$TMP_DIR/conversation-delete-cascade-policy-tests"

echo "▶ [10/12] ConversationNavigatorScrollPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/ConversationNavigatorScrollPolicy.swift \
  ios/Tests/ConversationNavigatorScrollPolicyTests.swift \
  -o "$TMP_DIR/conversation-navigator-scroll-policy-tests"
"$TMP_DIR/conversation-navigator-scroll-policy-tests"

echo "▶ [11/13] ControlDeepLinkPolicy regression tests"
swiftc -parse-as-library -D ACTIVITY_EXTENSION \
  ios/Multigravity/Services/ControlDeepLinkPolicy.swift \
  ios/Multigravity/Models/QuotaWidgetShared.swift \
  ios/Tests/ControlDeepLinkPolicyTests.swift \
  -o "$TMP_DIR/control-deeplink-policy-tests"
"$TMP_DIR/control-deeplink-policy-tests"

echo "▶ [12/14] ImageAttachmentRecoveryPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ImageAttachmentRecoveryPolicy.swift \
  ios/Tests/ImageAttachmentRecoveryPolicyTests.swift \
  -o "$TMP_DIR/image-attachment-recovery-policy-tests"
"$TMP_DIR/image-attachment-recovery-policy-tests"

echo "▶ [13/15] ChatKeyboardShortcutPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ChatKeyboardShortcutPolicy.swift \
  ios/Tests/ChatKeyboardShortcutPolicyTests.swift \
  -o "$TMP_DIR/chat-keyboard-shortcut-policy-tests"
"$TMP_DIR/chat-keyboard-shortcut-policy-tests"

echo "▶ [14/16] InlineMathSelectionExtractor regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/LaTeXDocumentConverter.swift \
  ios/Multigravity/Services/MathSymbolProcessor.swift \
  ios/Multigravity/Services/InlineMathSelectionExtractor.swift \
  ios/Tests/InlineMathSelectionExtractorTests.swift \
  -o "$TMP_DIR/inline-math-selection-extractor-tests"
"$TMP_DIR/inline-math-selection-extractor-tests"

echo "▶ [15/17] CockpitQuotaStability regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Models/CockpitQuota.swift \
  ios/Multigravity/Services/AIAssistModels.swift \
  ios/Tests/CockpitQuotaStabilityTests.swift \
  -o "$TMP_DIR/cockpit-quota-stability-tests"
"$TMP_DIR/cockpit-quota-stability-tests"

echo "▶ [16/18] ConversationBatchReadPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ConversationBatchReadPolicy.swift \
  ios/Tests/ConversationBatchReadPolicyTests.swift \
  -o "$TMP_DIR/conversation-batch-read-policy-tests"
"$TMP_DIR/conversation-batch-read-policy-tests"

echo "▶ [17/19] ScheduledPromptAccessPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ScheduledPromptAccessPolicy.swift \
  ios/Tests/ScheduledPromptAccessPolicyTests.swift \
  -o "$TMP_DIR/scheduled-prompt-access-policy-tests"
"$TMP_DIR/scheduled-prompt-access-policy-tests"

echo "▶ [18/20] QuickNewChatTargetPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/QuickNewChatTargetPolicy.swift \
  ios/Tests/QuickNewChatTargetPolicyTests.swift \
  -o "$TMP_DIR/quick-new-chat-target-policy-tests"
"$TMP_DIR/quick-new-chat-target-policy-tests"

echo "▶ [19/21] VoiceDictationGesturePolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/VoiceDictationGesturePolicy.swift \
  ios/Tests/VoiceDictationGesturePolicyTests.swift \
  -o "$TMP_DIR/voice-dictation-gesture-policy-tests"
"$TMP_DIR/voice-dictation-gesture-policy-tests"

echo "▶ [20/21] WorkflowSwipePolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/WorkflowSwipePolicy.swift \
  ios/Tests/WorkflowSwipePolicyTests.swift \
  -o "$TMP_DIR/workflow-swipe-policy-tests"
"$TMP_DIR/workflow-swipe-policy-tests"

echo "▶ [21/23] HomeBottomBarPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/HomeBottomBarPolicy.swift \
  ios/Tests/HomeBottomBarPolicyTests.swift \
  -o "$TMP_DIR/home-bottom-bar-policy-tests"
"$TMP_DIR/home-bottom-bar-policy-tests"

echo "▶ [22/24] MarkdownMemoryPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Views/MarkdownMemoryPolicy.swift \
  ios/Tests/MarkdownMemoryPolicyTests.swift \
  -o "$TMP_DIR/markdown-memory-policy-tests"
"$TMP_DIR/markdown-memory-policy-tests"

echo "▶ [23/25] SubagentListPartitionPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/SubagentListPartitionPolicy.swift \
  ios/Tests/SubagentListPartitionPolicyTests.swift \
  -o "$TMP_DIR/subagent-list-partition-policy-tests"
"$TMP_DIR/subagent-list-partition-policy-tests"

echo "▶ [24/26] SwarmBannerVisibilityPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/SwarmBannerVisibilityPolicy.swift \
  ios/Tests/SwarmBannerVisibilityPolicyTests.swift \
  -o "$TMP_DIR/swarm-banner-visibility-policy-tests"
"$TMP_DIR/swarm-banner-visibility-policy-tests"

echo "▶ [25/26] ChatOuterRailLayoutPolicy regression tests"
swiftc -parse-as-library \
  ios/Multigravity/Services/ChatOuterRailLayoutPolicy.swift \
  ios/Tests/ChatOuterRailLayoutPolicyTests.swift \
  -o "$TMP_DIR/chat-outer-rail-layout-policy-tests"
"$TMP_DIR/chat-outer-rail-layout-policy-tests"

if [ "$TESTS_ONLY" = "true" ]; then
  echo "✅ All 25 iOS regression test suites passed (--tests-only)."
  exit 0
fi

DD_DIR="$(mktemp -d "${RUNNER_TEMP:-/tmp}/mgy-ios-dd.XXXXXX")"
if [ "$CLEAN_BUILD" = "true" ]; then
  echo "▶ [26/26] Headless unsigned xcodebuild (clean build, DerivedData -> $DD_DIR)"
  xcodebuild \
    -project ios/Multigravity.xcodeproj \
    -scheme Multigravity \
    -destination 'generic/platform=iOS' \
    -derivedDataPath "$DD_DIR" \
    clean build \
    CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO
else
  echo "▶ [26/26] Headless unsigned xcodebuild (build, DerivedData -> $DD_DIR)"
  xcodebuild \
    -project ios/Multigravity.xcodeproj \
    -scheme Multigravity \
    -destination 'generic/platform=iOS' \
    -derivedDataPath "$DD_DIR" \
    build \
    CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO
fi

echo "✅ iOS local gate passed (25 regression suites + unsigned xcodebuild, zero DerivedData retained)."
