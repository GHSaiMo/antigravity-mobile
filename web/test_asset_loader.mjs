import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const WEB_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(WEB_DIR, "..");

const BUNDLED_ASSETS = new Map([
  ["web/style.css", { dir: "web/css", ext: ".css" }],
  ["web/js/chat.js", { dir: "web/js/chat", ext: ".js" }],
  ["web/js/nav.js", { dir: "web/js/nav", ext: ".js" }],
  ["web/js/media.js", { dir: "web/js/media", ext: ".js" }],
  ["web/js/init.js", { dir: "web/js/init", ext: ".js" }],
  ["web/js/phase3.js", { dir: "web/js/phase3", ext: ".js" }],
  ["web/js/cockpit.js", { dir: "web/js/cockpit", ext: ".js" }],
  ["web/js/e2ee.js", { dir: "web/js/e2ee", ext: ".js" }],
  ["web/js/actions.js", { dir: "web/js/actions", ext: ".js" }],
  ["internal/proxy/desktop_power_tools.js", { dir: "internal/proxy/desktop_power_tools", ext: ".js" }],
  ["internal/proxy/desktop_ai_assist.js", { dir: "internal/proxy/desktop_ai_assist", ext: ".js" }],
  ["internal/proxy/desktop_drafts_sync.js", { dir: "internal/proxy/desktop_drafts_sync", ext: ".js" }],
  [
    "android/app/src/main/java/com/antigravity/mobile/ui/screen/ChatScreen.kt",
    {
      dir: "android/app/src/main/java/com/antigravity/mobile/ui/screen",
      ext: ".kt",
      prefix: "ChatScreen",
    },
  ],
]);

function compareAscii(a, b) {
  return a < b ? -1 : a > b ? 1 : 0;
}

/**
 * Reads a web or desktop injected asset by path (either absolute or relative to web/).
 * If the asset has been split into a modular fragment directory, concatenates its
 * fragments in ASCII lexicographical order (matching Go embed.FS.ReadDir byte-for-byte).
 */
export function readBundledAsset(filePath) {
  const rawPath = filePath instanceof URL ? fileURLToPath(filePath) : String(filePath);
  const abs = path.isAbsolute(rawPath) ? rawPath : path.resolve(WEB_DIR, rawPath);
  const rel = path.relative(REPO_ROOT, abs).split(path.sep).join("/");
  const spec = BUNDLED_ASSETS.get(rel);
  if (spec) {
    const dirAbs = path.join(REPO_ROOT, spec.dir);
    if (fs.existsSync(dirAbs) && fs.statSync(dirAbs).isDirectory()) {
      const names = fs
        .readdirSync(dirAbs)
        .filter((name) => name.endsWith(spec.ext) && (!spec.prefix || name.startsWith(spec.prefix)))
        .sort(compareAscii);
      if (names.length > 0) {
        return names.map((name) => fs.readFileSync(path.join(dirAbs, name), "utf8")).join("");
      }
    }
  }
  return fs.readFileSync(abs, "utf8");
}
