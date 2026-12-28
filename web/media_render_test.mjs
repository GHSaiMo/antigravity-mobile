import test from "node:test";
import { readBundledAsset } from "./test_asset_loader.mjs";
import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const mediaSource = readBundledAsset(path.join(__dirname, "js", "media.js"));

function loadMediaRuntime() {
  const ctx = {
    window: {
      location: { origin: "http://localhost:8080" },
      matchMedia: () => ({ matches: false }),
    },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {},
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
  return ctx;
}

const media = loadMediaRuntime();

function assertIntactImageCard(html) {
  assert.match(html, /<div class="image-thumb-card" data-action="open-lightbox"/);
  assert.doesNotMatch(html, /<div class="image-thumb-card"[^>]*(?:<br\/?>|\n)/);
  assert.doesNotMatch(html, /<img [^>]*(?:<br\/?>|\n)/);
  assert.match(html, /class="image-thumb-img" loading="lazy" \/>/);
  assert.doesNotMatch(html, /\bon(?:load|error|click)\s*=/i, "image card must not emit inline HTML event handlers");
  assert.doesNotMatch(html, /<div class="image-thumb-card"[\s\S]*?<br\/>[\s\S]*?<\/div>/);
}

test("standalone markdown image renders as clean block without <br/> or attribute overflow", () => {
  const html = media.renderMarkdown("![示例图片](/path/to/demo.jpg)");
  assert.ok(html.startsWith('<div class="image-thumb-card" '), `expected standalone block, got: ${html.slice(0, 80)}`);
  assert.ok(!html.includes("<p>"), "standalone markdown image should not be wrapped in <p>");
  assert.ok(!html.includes("\n"), "thumbnail card HTML should contain no raw newlines");
  assertIntactImageCard(html);
  assert.match(html, /data-original-url="\/api\/v1\/files\/raw\?uri&#61;%2Fpath%2Fto%2Fdemo\.jpg&amp;preview&#61;1"/);
  assert.match(html, /data-title="demo\.jpg"/);
  assert.match(html, /data-alt="示例图片"/);
});

test("inline, blockquote, alert, and linked markdown images stay intact after newline-to-br conversion", () => {
  const cases = [
    "第一行说明\n行内配图：![示例图片](/path/to/demo.jpg) 结束\n第三行",
    "> 引用说明\n> ![引用图片](/path/to/quote.png)",
    "> [!NOTE]\n> 提示内容\n> ![提示图片](/path/to/alert.png)",
    "查看：[![说明](/path/to/thumb.jpg)](/path/to/orig.jpg) 详情",
    "直链图片：[截图说明](/path/to/shot.png)",
  ];
  for (const md of cases) {
    const html = media.renderMarkdown(md);
    assertIntactImageCard(html);
  }

  const paraHtml = media.renderMarkdown("第一行\n见图 ![示例](/path/to/demo.jpg)\n第三行");
  assert.match(paraHtml, /^<p>第一行<br\/>见图 <div class="image-thumb-card" /);
  assert.match(paraHtml, /<\/div><br\/>第三行<\/p>$/);
});

test("standalone image line terminates preceding paragraph without invalid nesting", () => {
  const html = media.renderMarkdown("这是说明文字\n![截图](/path/to/shot.png)\n后续说明");
  assert.match(html, /^<p>这是说明文字<\/p><div class="image-thumb-card" /);
  assert.match(html, /<\/div><p>后续说明<\/p>$/);
});

test("inline code protects markdown image, link, MEDIA:, agent-embed, and auto-link syntax", () => {
  const imgCode = media.renderMarkdown("独立段落的 `![说明](路径)`");
  assert.equal(imgCode, '<p>独立段落的 <code class="inline-code">![说明](路径)</code></p>');

  const tableCode = media.renderMarkdown("| 示例 | 效果 |\n| --- | --- |\n| `![说明](路径)` | 描述 |");
  assert.ok(!tableCode.includes("image-thumb-card"), "inline code inside table must not expand to image card");
  assert.ok(tableCode.includes('<td><code class="inline-code">![说明](路径)</code></td>'));

  const linkCode = media.renderMarkdown("示例 `[foo](https://example.com)`");
  assert.equal(linkCode, '<p>示例 <code class="inline-code">[foo](https://example.com)</code></p>');

  const mediaCode = media.renderMarkdown("示例 `MEDIA:/path/to/a.png` 和 `foo MEDIA:/path/to/b.png`");
  assert.equal(
    mediaCode,
    '<p>示例 <code class="inline-code">MEDIA:/path/to/a.png</code> 和 <code class="inline-code">foo MEDIA:/path/to/b.png</code></p>'
  );

  const embedCode = media.renderMarkdown('用法：`<agent-embed src="foo.html"></agent-embed>`');
  assert.equal(
    embedCode,
    '<p>用法：<code class="inline-code">&lt;agent-embed src=&quot;foo.html&quot;&gt;&lt;/agent-embed&gt;</code></p>'
  );

  const planCode = media.renderMarkdown("查看 `implementation_plan.md` 与 `walkthrough.md`");
  assert.equal(
    planCode,
    '<p>查看 <code class="inline-code">implementation_plan.md</code> 与 <code class="inline-code">walkthrough.md</code></p>'
  );

  const doubleTick = media.renderMarkdown("双反引号 `` `![x](y)` ``");
  assert.equal(doubleTick, '<p>双反引号 <code class="inline-code">`![x](y)`</code></p>');
});

test("links and images whose label contains inline code preserve valid HTML attributes", () => {
  const mdLink = media.renderMarkdown("[`notes.md`](/path/to/notes.md)");
  assert.match(mdLink, /data-md-title="notes\.md"/);
  assert.ok(!mdLink.includes('data-md-title="<code'), "data-md-title must not contain raw HTML tags");
  assert.match(mdLink, /\/icons\/files\/markdown\.svg/);
  assert.match(mdLink, /<span><code class="inline-code">notes\.md<\/code><\/span>/);

  const extLink = media.renderMarkdown("[`click`](https://example.com)");
  assert.equal(
    extLink,
    '<p><a href="https://example.com" class="text-link" target="_blank" rel="noopener noreferrer"><span><code class="inline-code">click</code></span></a></p>'
  );

  const imgWithCodeAlt = media.renderMarkdown("文本 ![`demo`](/path/to/demo.png)");
  assertIntactImageCard(imgWithCodeAlt);
  assert.match(imgWithCodeAlt, /data-alt="demo"/);
  assert.match(imgWithCodeAlt, /alt="demo"/);

  const imgLinkWithCodeLabel = media.renderMarkdown("文本 [`pic`](/path/to/a.png)");
  assertIntactImageCard(imgLinkWithCodeLabel);
  assert.match(imgLinkWithCodeLabel, /data-alt="pic"/);
});

test("image URLs with & query parameters and special alt characters are not double-escaped", () => {
  const inlineHtml = media.renderMarkdown('见图 ![chart & "q"](https://example.com/img.png?a=1&b=2)');
  assertIntactImageCard(inlineHtml);
  assert.match(inlineHtml, /data-original-url="https:\/\/example\.com\/img\.png\?a&#61;1&amp;b&#61;2"/);
  assert.ok(!inlineHtml.includes("&amp;amp;"), "URL ampersand must not be double-escaped");
  assert.match(inlineHtml, /data-alt="chart &amp; &quot;q&quot;"/);

  const standaloneHtml = media.renderMarkdown('![chart & "q"](https://example.com/img.png?a=1&b=2)');
  assertIntactImageCard(standaloneHtml);
  assert.match(standaloneHtml, /data-original-url="https:\/\/example\.com\/img\.png\?a&#61;1&amp;b&#61;2"/);
  assert.ok(!standaloneHtml.includes("&amp;amp;"));
});

test("image filenames containing markdown emphasis/strike/highlight markers are not mutated", () => {
  const html = media.renderMarkdown(
    "测试 ![图](/path/to/a*b*c.png) 和 ![图](/path/to/a~~b~~.png) 和 ![图](/path/to/a==b==.png)"
  );
  assert.ok(html.includes('>a*b*c.png</span>'), "asterisk in filename must not become <em>");
  assert.ok(html.includes('>a~~b~~.png</span>'), "tildes in filename must not become <del>");
  assert.ok(html.includes('>a==b==.png</span>'), "equals in filename must not become <mark>");
});

test("inline MEDIA: preserves leading separator and inline <agent-embed> renders compact card", () => {
  const mediaHtml = media.renderMarkdown("请看 MEDIA:/path/to/a.png");
  assert.match(mediaHtml, /^<p>请看 <div class="image-thumb-card" /);
  assertIntactImageCard(mediaHtml);

  const embedHtml = media.renderMarkdown('正文 <agent-embed src="/tmp/a.html?x=1&y=2"></agent-embed> 结束');
  assert.match(embedHtml, /^<p>正文 <div class="agent-embed-card" /);
  assert.match(embedHtml, /data-src="\/tmp\/a\.html\?x&#61;1&amp;y&#61;2"/);
  assert.ok(!embedHtml.includes("&amp;amp;"));
  assert.ok(!embedHtml.includes("<br/>"), "agent-embed card must not have <br/> injected");

  const singleQuoteEmbed = media.renderMarkdown("正文 <agent-embed src='/tmp/b.html'></agent-embed> 结束");
  assert.match(singleQuoteEmbed, /<div class="agent-embed-card" data-src="\/tmp\/b\.html"/);
});

test("lone unclosed backtick does not swallow subsequent markdown image", () => {
  const html = media.renderMarkdown("It's a ` lone backtick ![图](/path/to/demo.jpg)");
  assertIntactImageCard(html);
  assert.ok(html.includes("It&#039;s a ` lone backtick "));
});

test("repairMermaid quotes bare subgraph titles and nested-paren node labels without touching plain IDs", () => {
  const raw = [
    "flowchart TD",
    "  subgraph Container 1: 40ft FCL (4,000 Gallons)",
    "    A(LT Primer (Base Paint)) --> B[Alcro Primer (4,000 Gal)]",
    "  end",
    "  subgraph backend",
    "    C((Circle Node)) --> D([Stadium])",
    "  end",
    '  subgraph "Already Quoted (OK)"',
    "    E[Plain]",
    "  end",
  ].join("\n");

  const repaired = media.repairMermaid(raw);
  assert.ok(
    repaired.includes('  subgraph "Container 1: 40ft FCL (4,000 Gallons)"'),
    `expected bare subgraph title to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('A("LT Primer (Base Paint)")'),
    `expected nested-paren node label to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('B["Alcro Primer (4,000 Gal)"]'),
    `expected square-bracket label with parens to be quoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes("  subgraph backend\n"),
    `expected plain single-word subgraph ID to stay unquoted, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes("C((Circle Node)) --> D([Stadium])"),
    `expected mermaid circle/stadium shapes to stay intact, got:\n${repaired}`
  );
  assert.ok(
    repaired.includes('  subgraph "Already Quoted (OK)"'),
    `expected already-quoted subgraph to stay intact, got:\n${repaired}`
  );
});

test("renderAllMermaidDiagrams pre-parses before render and cleans leaked Mermaid 10.9.1 error nodes on retry/failure", async () => {
  const raw = [
    "flowchart TD",
    "  subgraph Container 1: 40ft FCL (4,000 Gallons)",
    "    A[190-061G Matte: 2,000 G (1 batch / 11 pallets)]",
    "  end",
  ].join("\n");

  function createHarness(mermaidMock) {
    const domNodes = new Map();
    const removedIds = [];
    const targetAttrs = new Map([
      ["data-processed", "false"],
      ["data-raw-code", encodeURIComponent(raw)],
    ]);
    const target = {
      isConnected: true,
      innerHTML: "",
      getAttribute: (k) => targetAttrs.get(k) ?? null,
      setAttribute: (k, v) => targetAttrs.set(k, String(v)),
    };
    const fakeDoc = {
      querySelectorAll: (sel) => (sel.includes("mermaid-render-target") ? [target] : []),
      getElementById: (id) => domNodes.get(id) ?? null,
    };
    const leakErrorNode = (id) => {
      domNodes.set("d" + id, {
        id: "d" + id,
        remove() {
          removedIds.push("d" + id);
          domNodes.delete("d" + id);
        },
      });
    };
    const ctx = {
      window: {
        location: { origin: "http://localhost:8080" },
        matchMedia: () => ({ matches: false }),
      },
      location: { origin: "http://localhost:8080", host: "localhost:8080" },
      document: fakeDoc,
      DOMParser: class {
        parseFromString(str) {
          return {
            querySelector: () => ({
              tagName: "svg",
              attributes: [],
              outerHTML: str,
              querySelectorAll: () => [],
            }),
          };
        }
      },
      mermaid: mermaidMock(leakErrorNode),
      fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
      URL,
      URLSearchParams,
      console,
      setTimeout,
      Map,
      Set,
      Object,
      Array,
      String,
      Number,
      Boolean,
      RegExp,
      Math,
      Date,
      Promise,
      Error,
      decodeURIComponent,
      encodeURIComponent,
    };
    vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
    return { ctx, target, domNodes, removedIds };
  }

  // Case 1: mermaid.parse catches raw syntax error before mermaid.render, so render is only called once with repaired code
  const renderCalls1 = [];
  const h1 = createHarness(() => ({
    initialize() {},
    async parse(code) {
      if (code.includes("subgraph Container 1:")) throw new Error("Syntax error in text");
      return true;
    },
    async render(id, code) {
      renderCalls1.push({ id, code });
      return { svg: "<svg><g>ok</g></svg>" };
    },
  }));
  await h1.ctx.renderAllMermaidDiagrams(h1.ctx.document);
  assert.equal(renderCalls1.length, 1, "mermaid.render should only be called once with repaired syntax");
  assert.ok(renderCalls1[0].code.includes('subgraph "Container 1: 40ft FCL (4,000 Gallons)"'));
  assert.equal(h1.domNodes.size, 0, "no leaked error nodes in DOM");
  assert.equal(h1.target.innerHTML, "<svg><g>ok</g></svg>");

  // Case 2: mermaid.render throws on first attempt (e.g. draw failure without parse) and leaks #d<id> before retry succeeds
  const renderCalls2 = [];
  const h2 = createHarness((leakErrorNode) => ({
    initialize() {},
    async render(id, code) {
      renderCalls2.push({ id, code });
      if (renderCalls2.length === 1) {
        leakErrorNode(id);
        throw new Error("Syntax error in text");
      }
      return { svg: "<svg><g>repaired-ok</g></svg>" };
    },
  }));
  await h2.ctx.renderAllMermaidDiagrams(h2.ctx.document);
  assert.equal(renderCalls2.length, 2, "should retry once with repaired code");
  assert.equal(h2.domNodes.size, 0, "leaked #d<firstId> error SVG must be removed before/after retry");
  assert.ok(h2.removedIds.includes("d" + renderCalls2[0].id));
  assert.equal(h2.target.innerHTML, "<svg><g>repaired-ok</g></svg>");

  // Case 3: both first attempt and retry fail -> both leaked #d<uniqueId> and #d<retryId> must be cleaned up
  const renderCalls3 = [];
  const h3 = createHarness((leakErrorNode) => ({
    initialize() {},
    async render(id) {
      renderCalls3.push(id);
      leakErrorNode(id);
      throw new Error("Fatal draw error");
    },
  }));
  await h3.ctx.renderAllMermaidDiagrams(h3.ctx.document);
  assert.equal(renderCalls3.length, 2);
  assert.equal(h3.domNodes.size, 0, "both leaked error SVGs must be cleaned up when retry also fails");
  assert.ok(h3.removedIds.includes("d" + renderCalls3[0]));
  assert.ok(h3.removedIds.includes("d" + renderCalls3[1]));
  assert.match(h3.target.innerHTML, /class="mermaid-error"/);
});

function loadMediaRuntimeWithKatex() {
  const katexSource = fs.readFileSync(path.join(__dirname, "js", "vendor", "katex", "katex.min.js"), "utf8");
  const mhchemSource = fs.readFileSync(path.join(__dirname, "js", "vendor", "katex", "mhchem.min.js"), "utf8");
  const ctx = {
    window: {
      location: { origin: "http://localhost:8080" },
      matchMedia: () => ({ matches: false }),
    },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: { compatMode: "CSS1Compat" },
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    console,
    setTimeout,
    Map,
    Set,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    decodeURIComponent,
    encodeURIComponent,
  };
  ctx.self = ctx.window;
  ctx.globalThis = ctx;
  vm.runInNewContext(katexSource, ctx, { filename: "web/js/vendor/katex/katex.min.js" });
  ctx.katex = ctx.katex || ctx.window.katex;
  ctx.window.katex = ctx.katex;
  vm.runInNewContext(mhchemSource, ctx, { filename: "web/js/vendor/katex/mhchem.min.js" });
  vm.runInNewContext(mediaSource, ctx, { filename: "web/js/media.js" });
  return ctx;
}

test("KaTeX renders display and inline LaTeX formulas offline including CJK text and mhchem", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const blockHtml = katexMedia.renderMarkdown("前置说明\n$$\n\\mathcal{L}(\\theta) = \\frac{1}{N} \\sum_{i=1}^{N} \\left(y_i - \\hat{y}_i\\right)^2 + \\lambda \\|\\theta\\|_2^2\n$$\n后置说明");
  assert.match(blockHtml, /<div class="math-display-block katex-rendered"[^>]*><span class="katex-display">/);
  assert.ok(!blockHtml.includes("<br/>"), "KaTeX display block must not inject <br/>");
  assert.match(blockHtml, /<p>前置说明<\/p>/);
  assert.match(blockHtml, /<p>后置说明<\/p>/);

  const inlineHtml = katexMedia.renderMarkdown("当 $x_1 + x_2 = \\frac{a+b}{c+d}$ 且 \\(\\alpha_i * \\beta_j\\) 时，化学式 $\\ce{H2O -> H+ + OH-}$ 成立。");
  assert.match(inlineHtml, /<span class="math-inline katex-inline"[^>]*><span class="katex">/);
  assert.ok(!inlineHtml.includes("<em>"), "underscores and asterisks inside inline math must not become <em>");
  assert.ok(!inlineHtml.includes("<br/>"), "inline KaTeX must remain single-line");

  const cjkBlock = katexMedia.renderMarkdown("$$\n\\text{准确率} = \\frac{\\text{正确数}}{\\text{总数}}\n$$");
  assert.match(cjkBlock, /katex-rendered/);
  assert.ok(cjkBlock.includes("准确率"), "CJK \\text{} inside LaTeX must be preserved");

  const matrixBlock = katexMedia.renderMarkdown("\\[\nA = \\begin{pmatrix} 1 & 2 \\\\ 3 & 4 \\end{pmatrix}\n\\]");
  assert.match(matrixBlock, /katex-rendered/);
  assert.match(matrixBlock, /mtable/);

  // Regression: KaTeX SVG <path d="..."> strings contain newlines separating numeric coordinates
  // (e.g. \vec{x} arrow path "12 5\n3.333" and "11\n10.667"). Flattening newlines to spaces instead
  // of empty strings prevents corrupting adjacent numbers into invalid SVG path syntax.
  const vecBlock = katexMedia.renderMarkdown("$$\n\\begin{bmatrix} 1 & 2 & 3 \\\\ 4 & 5 & 6 \\\\ 7 & 8 & 9 \\end{bmatrix} \\cdot \\vec{x} = \\lambda \\vec{x}\n$$");
  assert.match(vecBlock, /katex-rendered/);
  assert.ok(!vecBlock.includes("\n"), "flattened KaTeX HTML must not retain raw newlines");
  assert.ok(vecBlock.includes("12 5 3.333"), "SVG path coordinates across newlines must stay space-separated");
  assert.ok(vecBlock.includes("11 10.667"), "SVG path coordinates across newlines must stay space-separated");
  assert.ok(!vecBlock.includes("12 53.333") && !vecBlock.includes("1110.667"), "SVG path coordinates must not concatenate");
});

test("inline math protects currency strings and code spans, and falls back gracefully on invalid LaTeX", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const currency = katexMedia.renderMarkdown("价格从 $10 涨到了 $20，预算在 $100 to $200 之间，另有 \\$50 折扣。");
  assert.ok(!currency.includes("katex"), `currency strings must not trigger KaTeX, got: ${currency}`);
  assert.ok(currency.includes("$10") && currency.includes("$20"));

  const codeSpan = katexMedia.renderMarkdown("源码 `$\\frac{a}{b}$` 与\n```text\n$$\\frac{1}{2}$$\n```\n保持原样");
  assert.ok(!codeSpan.includes("katex-rendered"), `ordinary fenced code must not trigger KaTeX, got: ${codeSpan}`);
  assert.ok(!codeSpan.includes("katex-inline"), `inline code must not trigger KaTeX, got: ${codeSpan}`);
  assert.ok(codeSpan.includes('<code class="inline-code">$\\frac{a}{b}$</code>'));

  // Streaming / incomplete LaTeX syntax must never show raw KaTeX error text; falls back cleanly
  const broken = katexMedia.renderMarkdown("$$\n\\frac{a+b}{c+d\n$$");
  assert.ok(!broken.includes("katex-error"), "broken LaTeX must fall back instead of showing KaTeX error");
  assert.match(broken, /<div class="math-display-block"[^>]*>/);

  // Fallback without KaTeX runtime keeps parenthesized fraction semantics
  const fallbackFrac = media.renderMarkdown("公式 $\\frac{a+b}{c+d}$ 与 $\\frac{1}{2}$");
  assert.ok(fallbackFrac.includes("(a+b) / (c+d)"), `expected parenthesized fraction fallback, got: ${fallbackFrac}`);
  assert.ok(fallbackFrac.includes("1 / 2"));
});

test("KaTeX strips \\label commands and ignores unformatted shell variables", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const labeledBlock = katexMedia.renderMarkdown("$$\nE = mc^2 \\label{eq:einstein}\n$$");
  assert.match(labeledBlock, /<div class="math-display-block katex-rendered"[^>]*><span class="katex-display">/);
  assert.ok(!labeledBlock.includes("katex-error"), `\\label must not fail KaTeX rendering, got: ${labeledBlock}`);

  const labeledInline = katexMedia.renderMarkdown("公式 $a^2 + b^2 = c^2 \\label {eq:pyth}$ 成立。");
  assert.match(labeledInline, /<span class="math-inline katex-inline"[^>]*><span class="katex">/);

  const shellCases = [
    "echo $HOME/$USER",
    "PATH=$HOME/bin:$PATH",
    "export ${API_KEY}:${BASE_URL}",
    "sed 's/$OLD/$NEW/g'",
    "检查$HOME与$PATH环境变量",
    'echo "$foo:$bar"',
    "awk '{print $1,$NF}'",
    "echo $a=$b",
  ];
  for (const sample of shellCases) {
    const html = katexMedia.renderMarkdown(sample);
    assert.ok(!html.includes("katex"), `shell variables must not render as KaTeX (${sample}), got: ${html}`);
    assert.ok(!html.includes("math-inline"), `shell variables must not become math-inline (${sample}), got: ${html}`);
  }

  const mixed = katexMedia.renderMarkdown("检查$HOME与$PATH，第 $n$th 项满足 $x_1 + x_2 = \\frac{a+b}{c+d}$。");
  assert.ok(mixed.includes("$HOME与$PATH"), `shell variables in mixed sentence must stay literal, got: ${mixed}`);
  assert.match(mixed, /<span class="math-inline katex-inline"[^>]*><span class="katex">/);
});

test("Desktop Web power tools safely hooks iframe srcdoc & allow=clipboard-write without literal </script", () => {
  const desktopSource = readBundledAsset(path.join(__dirname, "..", "internal", "proxy", "desktop_power_tools.js"));
  assert.ok(
    !desktopSource.toLowerCase().includes("</script"),
    "desktop_power_tools.js is embedded inline inside <script> in HandleDesktopIndex and must never contain literal </script"
  );

  let storedSrcdoc = "";
  const attrs = new Map();
  class FakeElement {
    constructor(tagName) {
      this.tagName = tagName;
    }
    getAttribute(k) {
      return attrs.get(k.toLowerCase()) ?? null;
    }
    setAttribute(k, v) {
      attrs.set(k.toLowerCase(), String(v));
    }
  }
  class FakeIframe extends FakeElement {
    constructor() {
      super("IFRAME");
    }
  }
  Object.defineProperty(FakeIframe.prototype, "srcdoc", {
    configurable: true,
    enumerable: true,
    get() {
      return storedSrcdoc;
    },
    set(v) {
      storedSrcdoc = String(v);
    },
  });

  const winListeners = [];
  const ctx = {
    window: {
      __MGY_DESKTOP_LANG__: "zh",
      isSecureContext: false,
      location: { pathname: "/", href: "http://192.168.1.10:8080/" },
      addEventListener(type, fn) {
        winListeners.push({ type, fn });
      },
      matchMedia: () => ({ matches: true }),
    },
    document: {
      readyState: "loading",
      hidden: false,
      addEventListener() {},
      querySelectorAll: () => [],
      getElementById: () => null,
    },
    localStorage: { getItem: () => null, setItem() {} },
    Element: FakeElement,
    HTMLIFrameElement: FakeIframe,
    MutationObserver: class { observe() {} disconnect() {} },
    fetch: () => Promise.resolve({ ok: true, json: () => Promise.resolve({}) }),
    URL,
    URLSearchParams,
    Promise,
    Object,
    Array,
    String,
    Number,
    Boolean,
    RegExp,
    Math,
    Date,
    Map,
    Set,
    Error,
    console,
    setTimeout,
    clearTimeout,
    setInterval: () => 0,
    clearInterval() {},
  };
  ctx.window.Element = FakeElement;
  ctx.window.HTMLIFrameElement = FakeIframe;
  ctx.globalThis = ctx.window;

  vm.runInNewContext(desktopSource, ctx, { filename: "internal/proxy/desktop_power_tools.js" });

  // 1. UCb interactive HTML artifact (unsafe-inline CSP) -> gets allow="clipboard-write" and bridge right after CSP meta
  const frame = new FakeIframe();
  frame.srcdoc = `<!DOCTYPE html><html class="dark"><head><meta http-equiv="Content-Security-Policy" content="script-src 'unsafe-inline' https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js; frame-src 'none'"><title>Vnext2 Blueprint</title></head><body><button onclick="copyBallot()">一键复制拍板结论</button></body></html>`;
  assert.equal(frame.getAttribute("allow"), "clipboard-write");
  assert.ok(storedSrcdoc.includes('<script id="mgy-iframe-clipboard-bridge">'));
  assert.ok(
    storedSrcdoc.indexOf('http-equiv="Content-Security-Policy"') <
      storedSrcdoc.indexOf('id="mgy-iframe-clipboard-bridge"'),
    "bridge script must appear after CSP meta tag"
  );

  // 2. Nonce-protected CSP -> preserves nonce attribute on injected script
  storedSrcdoc = "";
  frame.srcdoc = `<!DOCTYPE html><html><head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'nonce-abc123XYZ'"></head><body></body></html>`;
  assert.ok(storedSrcdoc.includes('<script id="mgy-iframe-clipboard-bridge" nonce="abc123XYZ">'));

  // 3. Scriptless sandbox (default-src 'none' without script-src) -> skipped cleanly without CSP violation
  storedSrcdoc = "";
  const strictHtml = `<!DOCTYPE html><html><head><meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'"></head><body>static</body></html>`;
  frame.srcdoc = strictHtml;
  assert.equal(storedSrcdoc, strictHtml);
});

test("PWA HTML artifact & <agent-embed> inject clipboard-write permission and non-HTTPS / sandboxed clipboard bridge", async () => {
  const embedCard = media.renderMarkdown('<agent-embed src="/tmp/vnext2_blueprint.html"></agent-embed>');
  assert.match(embedCard, /<iframe class="agent-embed-frame" sandbox="allow-scripts" allow="clipboard-write" src="about:blank"><\/iframe>/);

  const sampleBlueprint = `<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <script src="https://www.gstatic.com/antigravity/web/dev/tailwindcss.min.js"></script>
</head>
<body>
  <button id="copyBtnTop">一键复制拍板结论</button>
</body>
</html>`;

  const themed = media.window.buildAntigravityThemedHtml(sampleBlueprint, true, { mode: "standalone" });
  const bridgeMatch = themed.match(/<script id="mgy-iframe-clipboard-bridge">([\s\S]*?)<\/script>/);
  assert.ok(bridgeMatch, "buildAntigravityThemedHtml must inject mgy-iframe-clipboard-bridge script");

  // 1. Simulate non-secure LAN HTTP iframe where navigator.clipboard is undefined
  const posted = [];
  let frameMsgListener = null;
  const insecureWin = {
    navigator: {},
    parent: {
      postMessage(msg) {
        posted.push(msg);
        if (frameMsgListener && msg?.type === "mgy:clipboard-write") {
          frameMsgListener({
            source: insecureWin.parent,
            data: { type: "mgy:clipboard-write:ack", id: msg.id, ok: true },
          });
        }
      },
    },
    addEventListener(type, fn) {
      if (type === "message") frameMsgListener = fn;
    },
  };
  const insecureDoc = {
    body: { appendChild() {} },
    activeElement: null,
    createElement() {
      return {
        value: "",
        style: {},
        setAttribute() {},
        focus() {},
        select() {},
        setSelectionRange() {},
        remove() {},
      };
    },
    execCommand(cmd) {
      return cmd === "copy";
    },
  };
  const insecureCtx = {
    window: insecureWin,
    navigator: insecureWin.navigator,
    document: insecureDoc,
    Promise,
    Object,
    Array,
    String,
    Error,
    Date,
    setTimeout,
    clearTimeout,
  };
  vm.runInNewContext(bridgeMatch[1], insecureCtx);
  assert.equal(typeof insecureWin.navigator.clipboard?.writeText, "function", "clipboard.writeText shim must exist when navigator.clipboard was undefined");

  // Replicate Vnext2 Blueprint copyBallot(): synchronous DOM update right after navigator.clipboard.writeText(txt)
  let buttonLabel = "一键复制拍板结论";
  const writePromise = insecureWin.navigator.clipboard.writeText("# REC vNext 2.0 方案拍板结论");
  buttonLabel = "已复制结论！直接粘贴发回对话即可";
  await writePromise;
  assert.equal(buttonLabel, "已复制结论！直接粘贴发回对话即可");
  assert.equal(posted.length, 1);
  assert.equal(posted[0].type, "mgy:clipboard-write");
  assert.equal(posted[0].text, "# REC vNext 2.0 方案拍板结论");
  assert.equal(posted[0].syncCopied, true);

  // 2. Simulate secure-context opaque-origin sandboxed iframe where native writeText rejects with NotAllowedError
  const sandboxPosted = [];
  let sandboxListener = null;
  const sandboxWin = {
    navigator: {
      clipboard: {
        writeText() {
          return Promise.reject(new Error("NotAllowedError: Clipboard API blocked by permissions policy"));
        },
      },
    },
    parent: {
      postMessage(msg) {
        sandboxPosted.push(msg);
        if (sandboxListener && msg?.type === "mgy:clipboard-write") {
          sandboxListener({
            source: sandboxWin.parent,
            data: { type: "mgy:clipboard-write:ack", id: msg.id, ok: true },
          });
        }
      },
    },
    addEventListener(type, fn) {
      if (type === "message") sandboxListener = fn;
    },
  };
  vm.runInNewContext(bridgeMatch[1], {
    window: sandboxWin,
    navigator: sandboxWin.navigator,
    document: { ...insecureDoc, execCommand: () => false },
    Promise,
    Object,
    Array,
    String,
    Error,
    Date,
    setTimeout,
    clearTimeout,
  });
  await sandboxWin.navigator.clipboard.writeText("sandbox fallback payload");
  assert.equal(sandboxPosted.length, 1);
  assert.equal(sandboxPosted[0].text, "sandbox fallback payload");
  assert.equal(sandboxPosted[0].syncCopied, false);
});

test("bare http(s) URLs, standalone URL code spans, local IPs, and angle autolinks become clickable _blank links while preserving code snippets", () => {
  const md = [
    "Visit https://multigravity.app/guide-mobile.html, or <https://github.com/GHSaiMo/antigravity-mobile>.",
    "Local addresses: http://10.0.0.152, `http://10.0.0.152:3000/dashboard`, Http://10.0.0.152:8080, http://[::1], and [`http://10.0.0.152`](http://10.0.0.152).",
    "中文紧贴https://multigravity.app/zh.html，以及（https://en.wikipedia.org/wiki/Swift_(programming_language)）！",
    "Inline code `curl https://code.example.com/keep_raw` and `http://10.0.0.152:PORT` and `https://api.example.com/{id}` must stay literal.",
    "External markdown [README](https://github.com/GHSaiMo/antigravity-mobile/blob/main/README.md) and code [main.go](https://github.com/GHSaiMo/antigravity-mobile/blob/main/main.go)."
  ].join("\n\n");
  const html = media.renderMarkdown(md);

  assert.match(html, /<a href="https:\/\/multigravity\.app\/guide-mobile\.html" class="text-link" target="_blank" rel="noopener noreferrer"><span>https:\/\/multigravity\.app\/guide-mobile\.html<\/span><\/a>,/);
  assert.match(html, /<a href="https:\/\/github\.com\/GHSaiMo\/antigravity-mobile" class="text-link" target="_blank" rel="noopener noreferrer"><span>https:\/\/github\.com\/GHSaiMo\/antigravity-mobile<\/span><\/a>\./);
  assert.match(html, /<a href="http:\/\/10\.0\.0\.152" class="text-link" target="_blank" rel="noopener noreferrer"><span>http:\/\/10\.0\.0\.152<\/span><\/a>,/);
  assert.match(html, /<a href="http:\/\/10\.0\.0\.152:3000\/dashboard" class="text-link" target="_blank" rel="noopener noreferrer"><span>http:\/\/10\.0\.0\.152:3000\/dashboard<\/span><\/a>,/);
  assert.match(html, /<a href="http:\/\/10\.0\.0\.152:8080" class="text-link" target="_blank" rel="noopener noreferrer"><span>Http:\/\/10\.0\.0\.152:8080<\/span><\/a>,/);
  assert.match(html, /<a href="http:\/\/\[::1\]" class="text-link" target="_blank" rel="noopener noreferrer"><span>http:\/\/\[::1\]<\/span><\/a>,/);
  assert.match(html, /<a href="http:\/\/10\.0\.0\.152" class="text-link" target="_blank" rel="noopener noreferrer"><span><code class="inline-code">http:\/\/10\.0\.0\.152<\/code><\/span><\/a>\./);
  assert.match(html, /中文紧贴<a href="https:\/\/multigravity\.app\/zh\.html" class="text-link" target="_blank" rel="noopener noreferrer"><span>https:\/\/multigravity\.app\/zh\.html<\/span><\/a>，/);
  assert.match(html, /（<a href="https:\/\/en\.wikipedia\.org\/wiki\/Swift_\(programming_language\)" class="text-link" target="_blank" rel="noopener noreferrer"><span>https:\/\/en\.wikipedia\.org\/wiki\/Swift_\(programming_language\)<\/span><\/a>）！/);
  assert.match(html, /<code class="inline-code">curl https:\/\/code\.example\.com\/keep_raw<\/code>/);
  assert.match(html, /<code class="inline-code">http:\/\/10\.0\.0\.152:PORT<\/code>/);
  assert.match(html, /<code class="inline-code">https:\/\/api\.example\.com\/\{id\}<\/code>/);
  assert.doesNotMatch(html, /href="https:\/\/code\.example\.com\/keep_raw"/);

  // External .md / .go links must NOT be hijacked into local markdown viewer or show local file icons
  assert.match(html, /<a href="https:\/\/github\.com\/GHSaiMo\/antigravity-mobile\/blob\/main\/README\.md" class="text-link" target="_blank" rel="noopener noreferrer"><span>README<\/span><\/a>/);
  assert.doesNotMatch(html, /data-md-url="https:\/\/github\.com\/GHSaiMo\/antigravity-mobile\/blob\/main\/README\.md"/);
  assert.match(html, /<a href="https:\/\/github\.com\/GHSaiMo\/antigravity-mobile\/blob\/main\/main\.go" class="text-link" target="_blank" rel="noopener noreferrer"><span>main\.go<\/span><\/a>/);
});

test("renderUserTextWithSlashPills turns bare URLs including uppercase-scheme local IPs in user bubbles into clickable _blank links", () => {
  const slashSource = fs.readFileSync(path.join(__dirname, "js", "slash.js"), "utf8");
  const ctx = {
    escapeHtml: (s) =>
      String(s || "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;"),
    window: {},
    Map,
    Set,
    Object,
    Array,
    String,
    RegExp,
    Boolean,
  };
  vm.runInNewContext(slashSource, ctx, { filename: "web/js/slash.js" });
  const out = ctx.renderUserTextWithSlashPills("请看 https://multigravity.app/guide-mobile.html 和 Http://10.0.0.152，谢谢", []);
  assert.match(out, /请看 <a href="https:\/\/multigravity\.app\/guide-mobile\.html" class="user-inline-link" target="_blank" rel="noopener noreferrer">https:\/\/multigravity\.app\/guide-mobile\.html<\/a> 和 <a href="http:\/\/10\.0\.0\.152" class="user-inline-link" target="_blank" rel="noopener noreferrer">Http:\/\/10\.0\.0\.152<\/a>，谢谢/);
});

test("resolveMediaRawUrl strips file:// without leaving a leading slash before Windows drive letters", () => {
  const winUrl = media.resolveMediaRawUrl("file:///D:/Projects/SillyFaceMirror/Saved/shot.png");
  assert.equal(new URL(winUrl, "https://example.invalid").searchParams.get("uri"), "D:/Projects/SillyFaceMirror/Saved/shot.png");

  const encodedColonUrl = media.resolveMediaRawUrl("file:///c%3A/Users/Eano/capture.jpg");
  assert.equal(new URL(encodedColonUrl, "https://example.invalid").searchParams.get("uri"), "c%3A/Users/Eano/capture.jpg");

  const unixUrl = media.resolveMediaRawUrl("file:///Users/alice/shot.png");
  assert.equal(new URL(unixUrl, "https://example.invalid").searchParams.get("uri"), "/Users/alice/shot.png");

  const localhostUnix = media.resolveMediaRawUrl("file://localhost/Users/alice/shot.png");
  assert.equal(new URL(localhostUnix, "https://example.invalid").searchParams.get("uri"), "/Users/alice/shot.png");

  const localhostWin = media.resolveMediaRawUrl("FILE://LOCALHOST/D:/Projects/shot.png");
  assert.equal(new URL(localhostWin, "https://example.invalid").searchParams.get("uri"), "D:/Projects/shot.png");

  const relativeLocalhost = media.resolveMediaRawUrl("localhost/shot.png");
  assert.equal(new URL(relativeLocalhost, "https://example.invalid").searchParams.get("uri"), "localhost/shot.png");
});

test("resolveMediaRawUrl forwards cascade_id for workspace-relative image paths and skips synthetic draft IDs", () => {
  const relWithCid = media.resolveMediaRawUrl("images/Article_77_aistudio_cua_guide.png", "22890f55-7c40-40b3-9ea0-f8cf84fed417");
  const parsedRel = new URL(relWithCid, "https://example.invalid");
  assert.equal(parsedRel.pathname, "/api/v1/files/raw");
  assert.equal(parsedRel.searchParams.get("uri"), "images/Article_77_aistudio_cua_guide.png");
  assert.equal(parsedRel.searchParams.get("cascade_id"), "22890f55-7c40-40b3-9ea0-f8cf84fed417");

  const draftSkipped = media.resolveMediaRawUrl("images/Article_77_aistudio_cua_guide.png", "local_draft_123");
  assert.equal(new URL(draftSkipped, "https://example.invalid").searchParams.get("cascade_id"), null);

  const alreadyRaw = media.resolveMediaRawUrl("/api/v1/files/raw?uri=images%2Ffoo.png", "cid-abc");
  const parsedExisting = new URL(alreadyRaw, "https://example.invalid");
  assert.equal(parsedExisting.searchParams.get("uri"), "images/foo.png");
  assert.equal(parsedExisting.searchParams.get("cascade_id"), "cid-abc");

  const prevCid = media.activeCascadeId;
  try {
    media.activeCascadeId = "cid-live-session";
    const cardHtml = media.renderMarkdown("![guide](images/Article_77_aistudio_cua_guide.png)");
    const decodedHtml = cardHtml.replace(/&#95;/g, "_").replace(/&#61;/g, "=").replace(/&amp;/g, "&");
    assert.match(decodedHtml, /\/api\/v1\/files\/raw\?uri=images%2FArticle_77_aistudio_cua_guide\.png&cascade_id=cid-live-session/);
  } finally {
    media.activeCascadeId = prevCid;
  }
});

test("first-party Web/PWA scripts and i18n rules avoid RegExp lookbehind for iOS <= 16.3 Safari compatibility", () => {
  const lookbehindRe = /\(\?<[!=]/;
  const scriptFiles = [path.join(__dirname, "sw.js")];
  const collectJs = (dir) => {
    for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === "vendor") continue;
        collectJs(full);
      } else if (entry.name.endsWith(".js")) {
        scriptFiles.push(full);
      }
    }
  };
  collectJs(path.join(__dirname, "js"));

  for (const file of scriptFiles) {
    const src = fs.readFileSync(file, "utf8");
    const rel = path.relative(__dirname, file);
    assert.ok(
      !lookbehindRe.test(src),
      `${rel} must not use RegExp lookbehind (?<= or (?<!) which throws SyntaxError on iOS <= 16.3 Safari`
    );
  }

  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  for (const m of indexHtml.matchAll(/<script(?:\s[^>]*)?>([\s\S]*?)<\/script>/gi)) {
    const inline = m[1];
    if (inline && inline.trim()) {
      assert.ok(!lookbehindRe.test(inline), "inline <script> in index.html must not use RegExp lookbehind");
    }
  }

  const i18nDir = path.join(__dirname, "i18n");
  for (const entry of fs.readdirSync(i18nDir)) {
    if (!entry.endsWith(".json")) continue;
    const pack = JSON.parse(fs.readFileSync(path.join(i18nDir, entry), "utf8"));
    for (const [pattern] of pack.rules || []) {
      assert.ok(!lookbehindRe.test(pattern), `web/i18n/${entry} rule pattern must not use RegExp lookbehind: ${pattern}`);
    }
  }
});

test("lookbehind-free markdown links, emphasis, streaming $$ split, WeChat prefix, LaTeX trigger, and /btw preview stay equivalent", () => {
  // 1. media.js: adjacent markdown links, image + link, emphasis boundaries, and streaming $$ parity
  const adjLinks = media.renderMarkdown("[A](https://a.example)[B](https://b.example) ![图](/p.png)[C](https://c.example)");
  assert.match(adjLinks, /href="https:\/\/a\.example"[^>]*><span>A<\/span><\/a><a href="https:\/\/b\.example"[^>]*><span>B<\/span><\/a>/);
  assert.match(adjLinks, /<div class="image-thumb-card"[\s\S]*<\/div><a href="https:\/\/c\.example"[^>]*><span>C<\/span><\/a>/);

  const emph = media.renderMarkdown(
    "___bi___ __b__ *i* _u_ (___x___)___y___ (__p__)__q__ (_m_)_n_ foo_bar_baz {__keep__} ___a__b___"
  );
  assert.ok(emph.includes("<strong><em>bi</em></strong>"));
  assert.ok(emph.includes("<strong>b</strong>"));
  assert.ok(emph.includes("<em>i</em>"));
  assert.ok(emph.includes("<em>u</em>"));
  assert.ok(emph.includes("(<strong><em>x</em></strong>)<strong><em>y</em></strong>"));
  assert.ok(emph.includes("(<strong>p</strong>)<strong>q</strong>"));
  assert.ok(emph.includes("(<em>m</em>)<em>n</em>"));
  assert.ok(emph.includes("foo_bar_baz"));
  assert.ok(emph.includes("{__keep__}"));
  assert.ok(emph.includes("<strong><em>a__b</em></strong>"));
  assert.equal(media.renderMarkdown("**unclosed*"), "<p>**unclosed*</p>");
  assert.equal(media.renderMarkdown("*a**b*c*"), "<p>*a**b<em>c</em></p>");

  // findLastSafeMarkdownSplit $$ parity with escaped \$$, \\$$, adjacent $$$$, and \$$$
  assert.equal(media.findLastSafeMarkdownSplit("$$\na + b\n\nc + d", true), -1, "unclosed $$ must block split");
  assert.ok(media.findLastSafeMarkdownSplit("$$\na + b\n$$\n\nnext", true) > 0, "closed $$ must allow split");
  assert.ok(media.findLastSafeMarkdownSplit("\\$$ not math\n\nnext", true) > 0, "escaped \\$$ must not open math block");
  assert.ok(media.findLastSafeMarkdownSplit("\\\\$$ not math\n\nnext", true) > 0, "\\\\$$ keeps original (?<!\\\\) single-char semantics");
  assert.ok(media.findLastSafeMarkdownSplit("$$$$ empty block\n\nnext", true) > 0, "adjacent $$$$ counts as 2 (even parity)");
  assert.equal(media.findLastSafeMarkdownSplit("\\$$$ odd block\n\nnext", true), -1, "\\$$$ counts as 1 unescaped $$ (odd parity)");

  // 2. wechat_archive.js: stripWeChatDisplayPrefix
  const wechatSource = fs.readFileSync(path.join(__dirname, "js", "wechat_archive.js"), "utf8");
  const wxCtx = { window: {}, document: {}, console, Object, Array, String, Number, Boolean, RegExp };
  vm.runInNewContext(wechatSource, wxCtx, { filename: "web/js/wechat_archive.js" });
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("0123456789abcdef-聊天记录_20260101_120000.zip"),
    "聊天记录_20260101_120000.zip"
  );
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("a0123456789abcdef-聊天记录.zip"),
    "a0123456789abcdef-聊天记录.zip"
  );
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("A0123456789abcdef-聊天记录.zip"),
    "A0123456789abcdef-聊天记录.zip"
  );
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("附件：0123456789abcdef-聊天记录1.zip0123456789abcdef-聊天记录2.zip 已收到"),
    "附件：聊天记录1.zip聊天记录2.zip 已收到"
  );
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("a0123456789abcdef-聊天记录foo_0123456789abcdef-聊天记录bar.zip"),
    "a0123456789abcdef-聊天记录foo_聊天记录bar.zip"
  );
  assert.equal(
    wxCtx.stripWeChatDisplayPrefix("已上传 /tmp/0123456789ABCDEF-聊天记录_群.zip，请查收"),
    "已上传 /tmp/聊天记录_群.zip，请查收"
  );

  // 3. chat.js: LATEX_TRIGGER_RE / textLikelyContainsLatex
  const chatSource = readBundledAsset(path.join(__dirname, "js", "chat.js"));
  const latexDeclMatch = chatSource.match(/const LATEX_TRIGGER_RE = [^\n]+;\n[\s\S]*?function textLikelyContainsLatex[\s\S]*?\n\}/);
  assert.ok(latexDeclMatch, "chat.js must define LATEX_TRIGGER_RE and textLikelyContainsLatex");
  const latexCtx = { RegExp, String };
  vm.runInNewContext(latexDeclMatch[0], latexCtx, { filename: "web/js/chat.js#latex" });
  assert.equal(latexCtx.textLikelyContainsLatex("$x$"), true);
  assert.equal(latexCtx.textLikelyContainsLatex("公式 $x_1 + y_2 = z$ 成立"), true);
  assert.equal(latexCtx.textLikelyContainsLatex("$" + "a".repeat(180) + "$"), true);
  assert.equal(latexCtx.textLikelyContainsLatex("$" + "a".repeat(181) + "$"), false);
  assert.equal(latexCtx.textLikelyContainsLatex("$x $"), false);
  assert.equal(latexCtx.textLikelyContainsLatex("$x\t$"), false);
  assert.equal(latexCtx.textLikelyContainsLatex("$ x$"), false);
  assert.equal(latexCtx.textLikelyContainsLatex("价格从 $10 到 $20"), false);
  assert.equal(latexCtx.textLikelyContainsLatex("$$E=mc^2$$"), true);
  assert.equal(latexCtx.textLikelyContainsLatex("\\[x\\]"), true);
  assert.equal(latexCtx.textLikelyContainsLatex("\\(x\\)"), true);

  // 4. v233.js: renderBtwPreviewMarkdown via V233.openBtwModal
  const v233Source = fs.readFileSync(path.join(__dirname, "js", "v233.js"), "utf8");
  const makeEl = () => ({
    innerHTML: "",
    textContent: "",
    value: "",
    open: false,
    classList: { add() {}, remove() {}, toggle() {} },
    setAttribute() {},
    removeAttribute() {},
    addEventListener() {},
    querySelector: () => null,
    querySelectorAll: () => [],
    showModal() { this.open = true; },
    close() { this.open = false; },
    focus() {},
  });
  const domById = new Map([
    ["dialog-btw", makeEl()],
    ["btw-quote-card", makeEl()],
    ["btw-quote-text", makeEl()],
    ["btw-quote-label", makeEl()],
    ["btw-question-input", makeEl()],
  ]);
  const v233Ctx = {
    window: { matchMedia: () => ({ matches: false }), addEventListener() {} },
    document: {
      readyState: "loading",
      documentElement: { setAttribute() {}, removeAttribute() {}, getAttribute: () => null },
      addEventListener() {},
      getElementById: (id) => domById.get(id) ?? null,
      querySelector: () => null,
      querySelectorAll: () => [],
    },
    localStorage: { getItem: () => null, setItem() {}, removeItem() {} },
    fetch: () => Promise.resolve({ ok: false, json: () => Promise.resolve({}) }),
    stripWeChatDisplayPrefix: wxCtx.stripWeChatDisplayPrefix,
    setTimeout: () => 0,
    clearTimeout() {},
    Map, Set, Object, Array, String, Number, Boolean, RegExp, Math, Date, Promise, Error, console,
    encodeURIComponent, decodeURIComponent,
  };
  vm.runInNewContext(v233Source, v233Ctx, { filename: "web/js/v233.js" });
  v233Ctx.window.V233.openBtwModal({
    parentCascadeId: "cid-1",
    stepIndex: 2,
    preview: "[A](https://a.example)[B](https://b.example) ___bi___ __b__ *i* _u_ (_m_)_n_ foo_bar_baz {__keep__}",
  });
  const btwHtml = domById.get("btw-quote-text").innerHTML;
  assert.ok(btwHtml.includes('<span class="btw-md-link">A</span><span class="btw-md-link">B</span>'), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("<strong><em>bi</em></strong>"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("<strong>b</strong>"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("<em>i</em>"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("<em>u</em>"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("(<em>m</em>)<em>n</em>"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("foo_bar_baz"), `got: ${btwHtml}`);
  assert.ok(btwHtml.includes("{__keep__}"), `got: ${btwHtml}`);
});

test("parseMcpEmbedNamespace distinguishes explicit serverName from URI host and keeps clean embed card title", () => {
  const nsExplicit = media.window.parseMcpEmbedNamespace("ui://github/actions.html?tab=runs&serverName=github_plugin");
  assert.equal(nsExplicit.explicitServerName, "github_plugin");
  assert.equal(nsExplicit.serverName, "github_plugin");
  assert.equal(nsExplicit.host, "github");

  const nsImplicit = media.window.parseMcpEmbedNamespace("ui://chart/main");
  assert.equal(nsImplicit.explicitServerName, "");
  assert.equal(nsImplicit.serverName, "chart");
  assert.equal(nsImplicit.host, "chart");

  const cardHtml = media.renderMarkdown('<agent-embed src="ui://github/actions.html?serverName=github_plugin" title="open_actions"></agent-embed>');
  assert.match(cardHtml, /data-mcp-server="github(?:_|&#95;)plugin"/);
  assert.match(cardHtml, /<span class="agent-embed-title">actions\.html<\/span>/);

  // Standalone <agent-embed> with HTML-escaped &amp; and synthetic #mgy=<cid>:<step> fragment
  const scopedCardHtml = media.renderMarkdown(
    '<agent-embed src="ui://github/actions.html?tab=runs&amp;serverName=github_plugin#mgy=cid-1:3" title="open_actions"></agent-embed>'
  );
  assert.match(scopedCardHtml, /data-mcp-server="github(?:_|&#95;)plugin"/);
  assert.match(scopedCardHtml, /<span class="agent-embed-title">actions\.html<\/span>/);
  assert.match(scopedCardHtml, /data-src="ui:\/\/github\/actions\.html\?tab&#61;runs&amp;serverName&#61;github(?:_|&#95;)plugin#mgy&#61;cid-1:3"/);

  // Percent-encoded UTF-8 filename in <agent-embed> header title should display decoded Chinese cleanly
  const encodedChineseHtml = media.renderMarkdown(
    '<agent-embed src="file:///Users/dev/.gemini/antigravity/brain/cid/%E6%95%B0%E6%8D%AE%E5%88%86%E6%9E%90%E6%8A%A5%E5%91%8A.html#mgy=cid-1:4"></agent-embed>'
  );
  assert.match(encodedChineseHtml, /<span class="agent-embed-title">数据分析报告\.html<\/span>/);
});

test("loadAgentEmbedContent isolates cache by cascadeId even when bare ui:// src is shared", async () => {
  const fetched = [];
  const rt = loadMediaRuntime();
  rt.document = {
    documentElement: {
      getAttribute: () => "dark",
      classList: { contains: () => true },
    },
  };
  rt.fetch = async (url) => {
    fetched.push(url);
    const parsed = new URL(url, "http://localhost:8080");
    const cid = parsed.searchParams.get("cascade_id") || "";
    return {
      ok: true,
      headers: { get: () => "" },
      json: async () => ({
        content: "<div>static-card</div>",
        mcp_server_name: "quick-choice_cards",
        mcp_tool_name: "show_choices",
        mcp_tool_input: JSON.stringify({ cid }),
        mcp_tool_result: JSON.stringify({ structuredContent: { choice: cid } }),
      }),
    };
  };

  const makeCard = (cascadeId) => {
    const attrs = {
      "data-src": "ui://quick-choice/card.html?serverName=quick-choice_cards",
      "data-cascade-id": cascadeId,
    };
    const frame = { dataset: {}, srcdoc: "" };
    return {
      isConnected: true,
      classList: { contains: (c) => c === "agent-embed-card" },
      dataset: { src: attrs["data-src"] },
      getAttribute: (k) => attrs[k] || "",
      setAttribute: (k, v) => { attrs[k] = v; },
      querySelector: (sel) => (sel === ".agent-embed-frame" ? frame : null),
      _frame: frame,
    };
  };

  const cardA = makeCard("cid-A");
  const cardB = makeCard("cid-B");

  rt.window.loadAgentEmbedContent(cardA, cardA.dataset.src, false);
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(fetched.length, 1);
  assert.equal(cardA.__mgyMcpContext?.toolResult, JSON.stringify({ structuredContent: { choice: "cid-A" } }));

  // Switching to conversation B with the exact same bare src must NOT hit conversation A's cache entry.
  rt.window.loadAgentEmbedContent(cardB, cardB.dataset.src, false);
  await new Promise((r) => setTimeout(r, 20));
  assert.equal(fetched.length, 2);
  assert.equal(cardB.__mgyMcpContext?.toolResult, JSON.stringify({ structuredContent: { choice: "cid-B" } }));

  // Re-opening conversation A hits A's isolated cache entry (no 3rd fetch) with A's payload intact.
  const cardA2 = makeCard("cid-A");
  rt.window.loadAgentEmbedContent(cardA2, cardA2.dataset.src, false);
  assert.equal(fetched.length, 2);
  assert.equal(cardA2.__mgyMcpContext?.toolResult, JSON.stringify({ structuredContent: { choice: "cid-A" } }));
});

test("bare top-level LaTeX math environments render via KaTeX without $$ delimiters", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  const md = [
    "引理如下：",
    "\\begin{equation}",
    "E = mc^2 \\label{eq:einstein}",
    "\\end{equation}",
    "",
    "\\begin{align*}",
    "a + b &= c \\\\",
    "x &= \\mathbbm{1}_{A} + \\eqref{eq:einstein}",
    "\\end{align*}",
    "",
    "\\begin{multline}",
    "f(x) = a + b \\\\",
    "+ c + d",
    "\\end{multline}",
    "",
    "\\begin{subequations}",
    "\\begin{eqnarray}",
    "u &=& v + w",
    "\\end{eqnarray}",
    "\\end{subequations}",
  ].join("\n");

  const html = katexMedia.renderMarkdown(md);
  const renderedBlocks = html.match(/<div class="math-display-block katex-rendered"[^>]*>/g) || [];
  assert.equal(renderedBlocks.length, 4, `expected 4 rendered bare math environments, got ${renderedBlocks.length}: ${html}`);
  assert.ok(!html.includes("katex-error"), `normalized environments must not produce katex-error: ${html}`);
  assert.ok(html.includes("<p>引理如下：</p>"), "preceding paragraph must terminate cleanly before bare math env");
});

test("fenced math/katex/latex/tex code blocks apply 3-way smart rendering and safe fallback", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  // 1. ```math pure formula renders directly as display math without extra card chrome
  const mathFence = katexMedia.renderMarkdown("```math\n\\int_0^\\infty e^{-x^2}\\,dx = \\frac{\\sqrt{\\pi}}{2}\n```");
  assert.match(mathFence, /<div class="math-display-block katex-rendered"[^>]*>/);
  assert.ok(!mathFence.includes("latex-card"), "```math pure formula should render inline without code card wrapper");

  // 2. ```latex pure formula defaults to KaTeX formula card with hidden highlighted source
  const pureLatex = katexMedia.renderMarkdown("```latex\n$$\n\\frac{a+b}{c+d}\n$$\n```");
  assert.match(pureLatex, /class="code-block-card latex-card" data-latex-kind="formula"/);
  assert.match(pureLatex, /class="math-display-block katex-rendered latex-card-math"/);
  assert.match(pureLatex, /class="code-block-pre latex-code-wrap" style="display: none;"/);
  assert.match(pureLatex, /data-media-action="toggle-latex"/);

  // 3. ```latex broken formula silently falls back to standard code block card
  const brokenLatex = katexMedia.renderMarkdown("```latex\n\\frac{a+b}{c+d\n```");
  assert.ok(!brokenLatex.includes("latex-card"), "broken LaTeX must fall back to standard code card");
  assert.ok(!brokenLatex.includes("katex-error"), "broken LaTeX must never emit katex-error");
  assert.match(brokenLatex, /class="code-block-card"/);

  // 4. ```tex document with math defaults to code view with hidden preview wrap
  const docTex = katexMedia.renderMarkdown([
    "```tex",
    "\\section{Theorem}",
    "For any $x > 0$, we have",
    "\\begin{equation}",
    "e^x \\ge 1 + x",
    "\\end{equation}",
    "```",
  ].join("\n"));
  assert.match(docTex, /class="code-block-card latex-card" data-latex-kind="document"/);
  assert.match(docTex, /<pre class="code-block-pre latex-code-wrap"><code class="lang-tex">/);
  assert.match(docTex, /<div class="latex-preview-wrap" style="display: none;">[\s\S]*katex-rendered/);

  // 5. ```latex plain preamble / non-math code stays an ordinary code block without toggle
  const plainLatex = katexMedia.renderMarkdown("```latex\n\\usepackage{amsmath}\n\\newcommand{\\R}{\\mathbb{R}}\n```");
  assert.ok(!plainLatex.includes("latex-card"), "preamble-only latex block must not show preview toggle");
  assert.ok(!plainLatex.includes("toggle-latex"));
  assert.match(plainLatex, /class="code-block-card"/);

  // 6. ```tex-raw internal fallback tag renders as LaTeX code block with zero nested toggle
  const rawFence = katexMedia.renderMarkdown("```tex-raw\n\\begin{tikzpicture}\n\\draw (0,0) -- (1,1);\n\\end{tikzpicture}\n```");
  assert.ok(!rawFence.includes("latex-card"));
  assert.match(rawFence, />LaTeX<\/span>/);
});

test("convertLatexDocumentToMarkdown transforms .tex source into Markdown + KaTeX safely", () => {
  const katexMedia = loadMediaRuntimeWithKatex();
  const texDoc = [
    "\\documentclass{article}",
    "\\usepackage{amsmath}",
    "\\title{Variational Bounds}",
    "\\author{A. Researcher}",
    "\\date{2026-12-07}",
    "\\begin{document}",
    "\\maketitle",
    "\\section{Introduction}",
    "We study \\textbf{convex} functions with $f(x) = \\frac{1}{2}\\|x\\|_2^2$.",
    "\\begin{theorem}[Jensen]",
    "For convex $\\varphi$,",
    "\\begin{equation}",
    "\\varphi(\\mathbb{E}[X]) \\le \\mathbb{E}[\\varphi(X)] \\label{eq:jensen}",
    "\\end{equation}",
    "\\end{theorem}",
    "\\begin{itemize}",
    "\\item First item",
    "\\item Second item",
    "\\end{itemize}",
    "\\begin{tikzpicture}",
    "\\draw (0,0) circle (1cm);",
    "\\end{tikzpicture}",
    "\\end{document}",
  ].join("\n");

  const md = katexMedia.window.convertLatexDocumentToMarkdown(texDoc);
  assert.ok(md.startsWith("---\n\\documentclass{article}"), "preamble should collapse into frontmatter block");
  assert.ok(md.includes("# Variational Bounds"));
  assert.ok(md.includes("A. Researcher"));
  assert.ok(md.includes("## Introduction"));
  assert.ok(md.includes("**convex**"));
  assert.ok(md.includes("$f(x) = \\frac{1}{2}\\|x\\|_2^2$"));
  assert.ok(md.includes("> **Theorem (Jensen)**"));
  assert.ok(!md.includes("> $$"), "display math inside theorem must not be prefixed with blockquote '>'");
  assert.ok(md.includes("- First item"));
  assert.ok(md.includes("```tex-raw\n\\begin{tikzpicture}"));

  const rendered = katexMedia.renderMarkdown(md);
  assert.match(rendered, /katex-rendered/);
  assert.match(rendered, /katex-inline/);
  assert.ok(!rendered.includes("katex-error"));
  assert.ok(rendered.includes("tikzpicture"));
});

test("findLastSafeMarkdownSplit does not split inside bare math environments and bare .tex paths auto-link", () => {
  const unclosed = "第一段\n\n\\begin{align}\na &= b\n\nc &= d";
  const splitIdx = media.findLastSafeMarkdownSplit(unclosed);
  assert.equal(splitIdx, unclosed.indexOf("\n\n") + 2, "must not split on blank line inside unclosed \\begin{align}");

  const closed = "第一段\n\n\\begin{align}\na &= b\n\\end{align}\n\n第二段";
  const closedIdx = media.findLastSafeMarkdownSplit(closed);
  assert.equal(closedIdx, closed.lastIndexOf("\n\n") + 2, "may split cleanly after \\end{align}");

  const linked = media.renderMarkdown("请审阅 /Users/demo/paper/main.tex 与 /Users/demo/paper/notes.latex 文档。");
  assert.match(linked, /markdown-file-link[^>]*data-md-url="file:\/\/\/Users\/demo\/paper\/main\.tex"/);
  assert.match(linked, /markdown-file-link[^>]*data-md-url="file:\/\/\/Users\/demo\/paper\/notes\.latex"/);
});

test("KaTeX renders Windows CRLF display blocks, paragraph-embedded multiline $$, and inline $$ alongside following blocks", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  // Windows CRLF line endings must not break display $$...$$ extraction
  const crlfHtml = katexMedia.renderMarkdown("前置\r\n$$\r\nE = mc^2\r\n$$\r\n后置\r\n");
  assert.match(crlfHtml, /<p>前置<\/p><div class="math-display-block katex-rendered"[^>]*><span class="katex-display">/);
  assert.match(crlfHtml, /<\/div><p>后置<\/p>$/);

  // Multi-line $$ starting mid-line (including `- ` inside formula) and trailing text after closing $$
  const embeddedHtml = katexMedia.renderMarkdown("推导如下：$$\n- x + y = 0\n$$，其中 $x > 0$。\n\n下一段");
  assert.match(embeddedHtml, /<p>推导如下：<\/p><div class="math-display-block katex-rendered"[^>]*>/);
  assert.match(embeddedHtml, /<span class="math-inline katex-inline"[^>]*>/);
  assert.match(embeddedHtml, /<p>下一段<\/p>/);
  assert.ok(!embeddedHtml.includes("<ul>"), "minus sign inside multiline $$ must not start a markdown list");

  // Single-line inline $$ followed later by a multi-line $$ must render both independently
  const mixedHtml = katexMedia.renderMarkdown("句中公式 $$a^2 + b^2 = c^2$$ 成立。\n\n推导：$$\n\\frac{1}{2} + \\frac{1}{3} = \\frac{5}{6}\n$$");
  const katexDisplayMatches = mixedHtml.match(/math-display-block katex-rendered/g) || [];
  assert.equal(katexDisplayMatches.length, 2, `expected 2 rendered display formulas, got: ${mixedHtml}`);
  assert.ok(mixedHtml.includes("句中公式 "), `expected surrounding prose intact, got: ${mixedHtml}`);
  assert.ok(mixedHtml.includes(" 成立。"), `expected trailing prose intact, got: ${mixedHtml}`);
});

test("math font commands (\\mathcal, \\mathscr, \\mathbb, \\mathfrak, \\cal) render in KaTeX and clean Unicode fallback", () => {
  const katexMedia = loadMediaRuntimeWithKatex();

  // 1. Online/offline KaTeX rendering with bundled KaTeX_Caligraphic/Script/AMS/Fraktur classes
  const inlineKatex = katexMedia.renderMarkdown(
    "定义 $\\mathcal{L}$、$\\mathcal L$、$\\mathcal{AB}$、$\\mathcal{L_{total}}$、$\\mathscr F$、$\\mathbb R$、$\\mathbbm 1$、$\\mathds{1}$、$\\mathfrak{sl}_2$、${\\cal L}$ 与 $\\mathbfcal{L}$。"
  );
  const inlineMatches = inlineKatex.match(/<span class="math-inline katex-inline"[^>]*><span class="katex">/g) || [];
  assert.equal(inlineMatches.length, 11, `expected all 11 math-font formulas to render via KaTeX, got: ${inlineKatex}`);
  assert.ok(!inlineKatex.includes("katex-error"), `math-font formulas must not produce katex-error: ${inlineKatex}`);
  assert.ok(inlineKatex.includes("mord mathcal"), "expected KaTeX mathcal class for KaTeX_Caligraphic rendering");
  assert.ok(inlineKatex.includes("mord mathscr"), "expected KaTeX mathscr class");
  assert.ok(inlineKatex.includes("mord mathbb"), "expected KaTeX mathbb class");
  assert.ok(inlineKatex.includes("mord mathfrak"), "expected KaTeX mathfrak class");

  // 2. Unicode fallback without KaTeX runtime (cleanMathExpr + processBareLatexSymbols)
  assert.equal(media.cleanMathExpr("\\mathcal{L}"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal L"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal {L}"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal{ L }"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal O(n \\log n)"), "𝒪(n log n)");
  assert.equal(media.cleanMathExpr("\\mathcal{AB}"), "𝒜ℬ");
  assert.equal(media.cleanMathExpr("\\mathcal{Loss}"), "ℒℴ𝓈𝓈");
  assert.equal(media.cleanMathExpr("\\mathcal{a}"), "𝒶");
  assert.equal(media.cleanMathExpr("\\mathcal{L_{total}}"), "ℒₜₒₜₐₗ");
  assert.equal(media.cleanMathExpr("\\mathcal{L^{2}}"), "ℒ²");
  assert.equal(media.cleanMathExpr("\\mathcal{L_1}"), "ℒ₁");
  assert.equal(media.cleanMathExpr("\\mathcal{A_{\\mathcal{B}}}"), "𝒜₍ℬ₎");
  assert.equal(media.cleanMathExpr("\\mathcal{\\hat{L}}"), "ℒ\u0302");
  assert.equal(media.cleanMathExpr("\\hat{\\mathcal{L}}"), "ℒ\u0302");
  assert.equal(media.cleanMathExpr("\\mathcal \\hat{L}"), "ℒ\u0302");
  assert.equal(media.cleanMathExpr("\\boldsymbol{\\mathcal{L}}"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal{\\text{L}}"), "ℒ");
  assert.equal(media.cleanMathExpr("x_\\mathcal{L}"), "x₍ℒ₎");
  assert.equal(media.cleanMathExpr("x_\\mathcal L"), "x₍ℒ₎");
  assert.equal(media.cleanMathExpr("\\mathcal{A \\cup B}"), "𝒜 ∪ ℬ");
  assert.equal(media.cleanMathExpr("\\mathcal \\alpha"), "α");
  assert.equal(media.cleanMathExpr("\\mathscr F"), "ℱ");
  assert.equal(media.cleanMathExpr("\\mathbb R^n"), "ℝⁿ");
  assert.equal(media.cleanMathExpr("\\mathbbm{1}"), "𝟙");
  assert.equal(media.cleanMathExpr("\\mathbbm 1"), "𝟙");
  assert.equal(media.cleanMathExpr("\\mathds{1}"), "𝟙");
  assert.equal(media.cleanMathExpr("\\mathds 1"), "𝟙");
  assert.equal(media.cleanMathExpr("\\mathfrak{sl}_2(\\mathbb{C})"), "𝔰𝔩₂(ℂ)");
  assert.equal(media.cleanMathExpr("{\\cal L}"), "ℒ");
  assert.equal(media.cleanMathExpr("\\cal L"), "ℒ");
  assert.equal(media.cleanMathExpr("\\mathcal{}"), "");

  // 3. Bare prose safety: convert real symbols, leave prose mentions untouched
  assert.equal(
    media.processBareLatexSymbols("其中 \\mathcal L 与 \\mathcal{AB} 属于 \\mathbb R，且 \\mathbbm 1 有效"),
    "其中 ℒ 与 𝒜ℬ 属于 ℝ，且 𝟙 有效"
  );
  assert.equal(media.processBareLatexSymbols("关于 \\mathcal 这个命令"), "关于 \\mathcal 这个命令");
  assert.equal(
    media.processBareLatexSymbols("\\mathcal This type of latex compilation issue"),
    "\\mathcal This type of latex compilation issue"
  );

  // Fallback HTML rendering (without KaTeX loaded) must never leak raw \mathcal into visible text,
  // while preserving the raw LaTeX inside data-raw-latex for selection copy.
  const fallbackHtml = media.renderMarkdown("公式 $\\mathcal L$、$\\mathcal{AB}$ 与 $\\mathcal{L_{total}}$");
  const visibleFallbackText = fallbackHtml.replace(/<[^>]+>/g, "");
  assert.ok(!visibleFallbackText.includes("\\mathcal"), `fallback visible text must not leak raw \\mathcal: ${visibleFallbackText}`);
  assert.ok(fallbackHtml.includes('data-raw-latex="\\mathcal L"'), `fallback math container must keep raw LaTeX attr: ${fallbackHtml}`);
  assert.ok(fallbackHtml.includes("ℒ") && fallbackHtml.includes("𝒜ℬ") && fallbackHtml.includes("ℒₜₒₜₐₗ"), `unexpected fallback HTML: ${fallbackHtml}`);
});

test("#11.12 renderInlineMarkdown single-pass HTML entity map and fast-path gates preserve full parity", () => {
  // All 25 named & numeric entities normalize cleanly in one map-backed pass
  const entitiesIn = [
    "&nbsp;", "&#160;", "&ensp;", "&emsp;",
    "&mdash;", "&#8212;", "&ndash;", "&#8211;", "&hellip;", "&#8230;",
    "&rarr;", "&#8594;", "&larr;", "&#8592;", "&harr;", "&#8596;",
    "&rArr;", "&#8658;", "&lArr;", "&#8656;", "&hArr;", "&#8660;",
    "&times;", "&#215;", "&divide;", "&#247;", "&plusmn;", "&#177;",
    "&le;", "&#8804;", "&ge;", "&#8805;", "&ne;", "&#8800;",
    "&approx;", "&#8776;", "&equiv;", "&#8801;", "&infin;", "&#8734;",
    "&bull;", "&#8226;", "&middot;", "&#183;", "&deg;", "&#176;",
    "&copy;", "&#169;", "&reg;", "&#174;", "&trade;", "&#8482;",
  ].join("|");
  const expectedOut = [
    "\u00A0", "\u00A0", "\u00A0", "\u00A0",
    "—", "—", "–", "–", "…", "…",
    "→", "→", "←", "←", "↔", "↔",
    "⇒", "⇒", "⇐", "⇐", "⇔", "⇔",
    "×", "×", "÷", "÷", "±", "±",
    "≤", "≤", "≥", "≥", "≠", "≠",
    "≈", "≈", "≡", "≡", "∞", "∞",
    "•", "•", "·", "·", "°", "°",
    "©", "©", "®", "®", "™", "™",
  ].join("|");
  assert.equal(media.renderInlineMarkdown(entitiesIn), expectedOut);

  // Unknown entities & code spans stay safe
  assert.equal(media.renderInlineMarkdown("a &unknown; `&rarr;` b"), 'a &amp;unknown; <code class="inline-code">&amp;rarr;</code> b');

  // Inline HTML tags gated on "<" and ___HTML_*___ restore still convert properly
  const tagsOut = media.renderInlineMarkdown("<b>bold</b> <i>ital</i> <s>del</s> <mark>hi</mark> <u>u</u> <sup>2</sup> <sub>0</sub> <kbd>Cmd</kbd><br/>next");
  assert.ok(tagsOut.includes("<strong>bold</strong>"));
  assert.ok(tagsOut.includes("<em>ital</em>"));
  assert.ok(tagsOut.includes("<del>del</del>"));
  assert.ok(tagsOut.includes('<mark class="md-highlight"'));
  assert.ok(tagsOut.includes("<u>u</u>"));
  assert.ok(tagsOut.includes("<sup>2</sup>"));
  assert.ok(tagsOut.includes("<sub>0</sub>"));
  assert.ok(tagsOut.includes('<code class="inline-code">[Cmd]</code>'));
  assert.ok(tagsOut.includes("<br/>next"));

  // Plain text fast-path (no &, <, *, _, [, ~~, ==) passes straight through untouched
  assert.equal(media.renderInlineMarkdown("Plain streaming token 12345."), "Plain streaming token 12345.");
});

test("#11.1 & #11.11 Phase 2: append-only streaming markdown parts, Mermaid 64-entry SVG LRU, streaming fence skip, FNV highlight key, and 8MB markdownCache cap", async () => {
  // 1. Append-only streaming markdown parts: prefix seals incrementally without re-rendering sealed blocks
  const p1 = media.getStreamingMarkdownParts("First paragraph.\n\nSecond paragraph still");
  assert.ok(p1.prefixLen > 0, "expected first paragraph to seal");
  assert.ok(p1.prefixHtml.includes("First paragraph."));
  assert.ok(p1.tailHtml.includes("Second paragraph still"));

  const p2 = media.getStreamingMarkdownParts("First paragraph.\n\nSecond paragraph still typing");
  assert.equal(p2.sessionId, p1.sessionId);
  assert.equal(p2.prefixLen, p1.prefixLen, "pure tail growth must not change sealed prefixLen");
  assert.equal(p2.newlySealedHtml, "", "pure tail growth must emit empty newlySealedHtml");
  assert.ok(p2.tailHtml.includes("Second paragraph still typing"));

  const p3 = media.getStreamingMarkdownParts("First paragraph.\n\nSecond paragraph done.\n\nThird tail");
  assert.equal(p3.sessionId, p1.sessionId);
  assert.ok(p3.prefixLen > p2.prefixLen, "sealing second paragraph must advance prefixLen");
  assert.ok(p3.newlySealedHtml.includes("Second paragraph done."), "newlySealedHtml must contain only newly sealed block");
  assert.equal(p3.newlySealedHtml.includes("First paragraph."), false, "newlySealedHtml must not re-emit already sealed prefix");
  assert.ok(p3.tailHtml.includes("Third tail"));

  // 2. Unclosed streaming Mermaid fence renders code preview with data-processed="streaming" (skipped by renderAllMermaidDiagrams)
  const unclosedMermaid = media.getStreamingMarkdownParts("```mermaid\ngraph TD\n  A-->B");
  assert.match(unclosedMermaid.tailHtml, /data-processed="streaming"/);
  assert.equal(unclosedMermaid.tailHtml.includes('data-processed="false"'), false);

  const closedMermaid = media.getStreamingMarkdownParts("```mermaid\ngraph TD\n  A-->B\n```\n\nDone");
  assert.match(closedMermaid.fullHtml, /data-processed="false"/);

  // 3. Mermaid SVG 64-entry LRU cache keyed by theme + rawCode
  let mermaidRenderCalls = 0;
  let darkTheme = true;
  const mediaSrc = readBundledAsset(path.join(__dirname, "js", "media.js"));
  const makeTarget = (code) => {
    const attrs = new Map([
      ["data-processed", "false"],
      ["data-raw-code", encodeURIComponent(code)],
    ]);
    return {
      isConnected: true,
      innerHTML: "",
      getAttribute: (k) => attrs.get(k) || "",
      setAttribute: (k, v) => attrs.set(k, String(v)),
    };
  };
  const mCtx = {
    window: {
      location: { origin: "http://localhost:8080" },
      isWebDarkTheme: () => darkTheme,
      matchMedia: () => ({ matches: !darkTheme }),
      addEventListener() {},
    },
    location: { origin: "http://localhost:8080", host: "localhost:8080" },
    document: {
      getElementById: () => null,
      documentElement: {
        getAttribute: (k) => (k === "data-theme" ? (darkTheme ? "dark" : "light") : null),
        classList: { contains: () => false },
      },
    },
    DOMParser: class {
      parseFromString(str) {
        return {
          querySelector: () => ({
            tagName: "svg",
            attributes: [],
            outerHTML: str,
            querySelectorAll: () => [],
          }),
        };
      }
    },
    fetch: () => Promise.resolve({ json: () => Promise.resolve({}) }),
    mermaid: {
      initialize() {},
      async render(_id, code) {
        mermaidRenderCalls++;
        return { svg: `<svg data-code="${code.slice(0, 12)}"><g>${darkTheme ? "D" : "L"}</g></svg>` };
      },
    },
    URL,
    URLSearchParams,
    decodeURIComponent,
    encodeURIComponent,
    console,
    setTimeout,
    Map,
    Set,
    Array,
    Object,
    String,
    Number,
    Boolean,
    Math,
    Date,
    RegExp,
    Promise,
  };
  vm.createContext(mCtx);
  vm.runInContext(mediaSrc, mCtx, { filename: "web/js/media.js#mermaid-lru" });

  const t1 = makeTarget("graph TD\nA-->B");
  await mCtx.renderAllMermaidDiagrams({ querySelectorAll: () => [t1] });
  assert.equal(mermaidRenderCalls, 1);
  assert.match(t1.innerHTML, /<svg/);

  // Same code + same theme -> hits LRU cache with 0 extra mermaid.render calls!
  const t2 = makeTarget("graph TD\nA-->B");
  await mCtx.renderAllMermaidDiagrams({ querySelectorAll: () => [t2] });
  assert.equal(mermaidRenderCalls, 1, "cached Mermaid SVG must skip mermaid.render");
  assert.equal(t2.innerHTML, t1.innerHTML);

  // Switch theme -> cache miss for light theme!
  darkTheme = false;
  const t3 = makeTarget("graph TD\nA-->B");
  await mCtx.renderAllMermaidDiagrams({ querySelectorAll: () => [t3] });
  assert.equal(mermaidRenderCalls, 2, "theme change must use distinct Mermaid SVG cache key");

  // Evict past 64 entries -> oldest entry evicted
  darkTheme = true;
  for (let i = 0; i < 65; i++) {
    const ti = makeTarget(`graph TD\nN${i}-->M${i}`);
    await mCtx.renderAllMermaidDiagrams({ querySelectorAll: () => [ti] });
  }
  const beforeEvicted = mermaidRenderCalls;
  const tEvicted = makeTarget("graph TD\nA-->B");
  await mCtx.renderAllMermaidDiagrams({ querySelectorAll: () => [tEvicted] });
  assert.equal(mermaidRenderCalls, beforeEvicted + 1, "entry beyond 64-entry LRU cap must have been evicted");

  // 4. CODE_HIGHLIGHT_CACHE uses FNV-1a hashed key and markdownCache enforces ~8 MiB byte cap
  assert.match(mediaSrc, /const cacheKey = `\$\{lang\}:\$\{fnv1aHash\(rawCode\)\}`;/);
  assert.match(mediaSrc, /const MAX_MARKDOWN_CACHE_BYTES = 8 \* 1024 \* 1024;/);
});

test("unclosed <style>/<details> and tag-prefix lookalikes rewind line index cleanly", () => {
  // Unclosed <style> must not swallow subsequent paragraphs or lists
  const unclosedStyle = media.renderMarkdown(
    "<style> controls inline CSS in HTML.\n\n修复前从这里往后的所有内容都会消失。\n- 列表项保留"
  );
  assert.ok(!unclosedStyle.includes("frontmatter-details"), "unclosed <style> must not fold into frontmatter");
  assert.ok(unclosedStyle.includes("修复前从这里往后的所有内容都会消失。"));
  assert.ok(unclosedStyle.includes("<li>列表项保留</li>"));

  // <styled-components>, <stylesheet>, and <style/> must not match <style> opener even if </style> appears later
  const lookalikeStyle = media.renderMarkdown(
    "<styled-components> 用于编写 CSS-in-JS。\n\n正文即使提到 </style> 也不得被折叠。"
  );
  assert.ok(!lookalikeStyle.includes("frontmatter-details"), "<styled-components> must not trigger <style> block");
  assert.ok(lookalikeStyle.includes("正文即使提到 &lt;/style&gt; 也不得被折叠。"));

  const selfClosingStyle = media.renderMarkdown("<style/> tag\n\nLater </style> mention");
  assert.ok(!selfClosingStyle.includes("frontmatter-details"), "<style/> must not swallow text until later </style>");
  assert.ok(selfClosingStyle.includes("Later &lt;/style&gt; mention"));

  // Unclosed <details> must not swallow subsequent content; <details-menu> must not match <details>
  const unclosedDetails = media.renderMarkdown("<details> intro line\n\n后续正文不能丢失");
  assert.ok(!unclosedDetails.includes('class="md-details"'));
  assert.ok(unclosedDetails.includes("后续正文不能丢失"));

  const lookalikeDetails = media.renderMarkdown("<details-menu> widget\n\nBody mentioning </details>");
  assert.ok(!lookalikeDetails.includes('class="md-details"'));
  assert.ok(lookalikeDetails.includes("Body mentioning &lt;/details&gt;"));

  // Valid closed <style> and <details> remain unchanged
  const validStyle = media.renderMarkdown("<style>\nbody { color: #333; }\n</style>\n\n正常正文");
  assert.ok(validStyle.includes("frontmatter-details"));
  assert.ok(validStyle.includes("<p>正常正文</p>"));

  const validDetails = media.renderMarkdown("<details>\n<summary>展开</summary>\n\n内部内容\n</details>\n\n外部正文");
  assert.ok(validDetails.includes('class="md-details"'));
  assert.ok(validDetails.includes("<p>内部内容</p>"));
  assert.ok(validDetails.includes("<p>外部正文</p>"));
});

test("single-line outer-pipe text rewinds table probe without dropping next line or inverting fences", () => {
  const absPipe = media.renderMarkdown("|x| + |y| = |z|\n这一行不能丢失\n第三行还能看见");
  assert.ok(!absPipe.includes("<table"));
  assert.ok(absPipe.includes("这一行不能丢失"));
  assert.ok(absPipe.includes("第三行还能看见"));

  const pipeBeforeFence = media.renderMarkdown("| Note |\n```js\nconst ok = true;\n```\n紧跟代码块后的正文");
  assert.ok(pipeBeforeFence.includes("<p>| Note |</p>"));
  assert.ok(pipeBeforeFence.includes("code-block-card"), "fenced code block right after single-line |...| must stay a code block");
  assert.ok(pipeBeforeFence.replace(/<[^>]+>/g, "").includes("const ok = true;"));
  assert.ok(pipeBeforeFence.includes("<p>紧跟代码块后的正文</p>"));

  const barePipe = media.renderMarkdown("|\n下一行不能丢\n第三行");
  assert.ok(barePipe.includes("下一行不能丢"));
  assert.ok(barePipe.includes("第三行"));

  // Valid outer-pipe and pipe-less tables remain unchanged
  const validTables = media.renderMarkdown(
    "| A | B |\n| --- | --- |\n| 1 | 2 |\n\nC | D\n--- | ---\n3 | 4"
  );
  assert.equal((validTables.match(/<table class="ios-markdown-table">/g) || []).length, 2);
});

test("findLastSafeMarkdownSplit ignores <styled-components> and <details-menu> lookalikes", () => {
  const styledDoc = "<styled-components> intro\n\nSecond paragraph\n\nThird paragraph";
  const splitStyle = media.findLastSafeMarkdownSplit(styledDoc, true);
  assert.ok(splitStyle > styledDoc.indexOf("Second paragraph"), `expected split past lookalike <styled-components>, got ${splitStyle}`);

  const detailsDoc = "<details-menu> intro\n\nSecond paragraph\n\nThird paragraph";
  const splitDetails = media.findLastSafeMarkdownSplit(detailsDoc, true);
  assert.ok(splitDetails > detailsDoc.indexOf("Second paragraph"), `expected split past lookalike <details-menu>, got ${splitDetails}`);
});

test("KaTeX assets preload in index.html before init.js, precache in sw.js with Cache-First fonts, and use LRU cache >= 1000", () => {
  const indexHtml = fs.readFileSync(path.join(__dirname, "index.html"), "utf8");
  const swJs = fs.readFileSync(path.join(__dirname, "sw.js"), "utf8");
  const mediaJs = readBundledAsset(path.join(__dirname, "js", "media.js"));

  assert.ok(
    indexHtml.includes('<link rel="stylesheet" href="/js/vendor/katex/katex.min.css?v=1" data-mgy-katex-css="1" />'),
    "index.html must preload katex.min.css in <head>"
  );
  const katexScriptIdx = indexHtml.indexOf('<script defer src="/js/vendor/katex/katex.min.js?v=1"></script>');
  const mhchemScriptIdx = indexHtml.indexOf('<script defer src="/js/vendor/katex/mhchem.min.js?v=1"></script>');
  const initScriptIdx = indexHtml.indexOf('<script defer src="/js/init.js');
  assert.ok(katexScriptIdx > 0 && mhchemScriptIdx > katexScriptIdx && initScriptIdx > mhchemScriptIdx,
    "index.html must defer-load katex.min.js -> mhchem.min.js before init.js"
  );

  for (const asset of [
    "/js/vendor/katex/katex.min.css?v=1",
    "/js/vendor/katex/katex.min.js?v=1",
    "/js/vendor/katex/mhchem.min.js?v=1",
    "/js/vendor/katex/fonts/KaTeX_Main-Regular.woff2",
    "/js/vendor/katex/fonts/KaTeX_Math-Italic.woff2",
  ]) {
    assert.ok(swJs.includes(`"${asset}"`), `sw.js ASSETS missing ${asset}`);
  }
  assert.ok(
    swJs.includes('url.pathname.startsWith("/js/vendor/katex/fonts/")'),
    "sw.js must serve bundled KaTeX fonts via Cache-First"
  );
  assert.match(mediaJs, /KATEX_CACHE_LIMIT\s*=\s*1200/);
});

test("literal '#' in directory/filename is preserved and /brain/ .dwg links do not route to markdown viewer", () => {
  const hashDwg = "file:///Users/alice/.gemini/antigravity/brain/id1/结构CAD/1#厂房/祁东经典科技1#厂房-基础及地梁部分结构图.dwg";
  assert.equal(media.stripTrailingLocalLocationSuffix(hashDwg), hashDwg);
  assert.equal(media.extractLocalFileExtension(hashDwg), "dwg");
  assert.equal(
    media.stripTrailingLocalLocationSuffix("file:///Users/alice/1#厂房/Report #1.md#L10-L20"),
    "file:///Users/alice/1#厂房/Report #1.md"
  );
  assert.equal(
    media.stripTrailingLocalLocationSuffix("file:///Users/alice/docs/v1.0#draft.pdf"),
    "file:///Users/alice/docs/v1.0#draft.pdf"
  );
  assert.equal(
    media.stripTrailingLocalLocationSuffix("file:///Users/alice/docs/guide.md#section-1"),
    "file:///Users/alice/docs/guide.md"
  );

  // resolveMediaRawUrl preserves literal '#' as %23 in query param
  const rawUrl = media.resolveMediaRawUrl(hashDwg);
  const parsed = new URL(rawUrl, "https://mgy.invalid");
  assert.equal(
    parsed.searchParams.get("uri"),
    "/Users/alice/.gemini/antigravity/brain/id1/结构CAD/1#厂房/祁东经典科技1#厂房-基础及地梁部分结构图.dwg"
  );

  // Markdown rendering must NOT tag /brain/ .dwg (with or without '#') as markdown-file-link,
  // and must convert local file:// .dwg to a safe /api/v1/files/raw?...&download=1 link with CAD icon
  const renderedHashDwg = media.renderMarkdown(`[祁东经典科技1#厂房-基础.dwg](${hashDwg})`);
  assert.ok(!renderedHashDwg.includes("markdown-file-link"), `brain .dwg must not open MarkdownViewer: ${renderedHashDwg}`);
  assert.ok(!renderedHashDwg.includes("data-md-url"), `brain .dwg must not carry data-md-url: ${renderedHashDwg}`);
  assert.match(renderedHashDwg, /\/api\/v1\/files\/raw\?uri(?:=|&#61;)/, `brain .dwg must resolve to /api/v1/files/raw: ${renderedHashDwg}`);
  assert.match(renderedHashDwg, /download(?:=|&#61;)1/, `brain .dwg must trigger raw download: ${renderedHashDwg}`);
  assert.ok(renderedHashDwg.includes("%23"), `literal '#' must be encoded in /api/v1/files/raw href: ${renderedHashDwg}`);
  assert.ok(renderedHashDwg.includes("/icons/files/cad-dwg.svg"), `dwg link must render dedicated CAD DWG icon: ${renderedHashDwg}`);

  const renderedDxf = media.renderMarkdown(`[总平面.dxf](file:///Users/alice/1#厂房/总平面.dxf)`);
  assert.ok(renderedDxf.includes("/icons/files/cad-dxf.svg"), `dxf link must render dedicated CAD DXF icon: ${renderedDxf}`);

  const plainBrainDwg = "file:///Users/alice/.gemini/antigravity/brain/id1/结构CAD/1号厂房/图.dwg";
  const renderedPlainDwg = media.renderMarkdown(`[图.dwg](${plainBrainDwg})`);
  assert.ok(!renderedPlainDwg.includes("markdown-file-link"), `brain .dwg (no #) must not open MarkdownViewer: ${renderedPlainDwg}`);
  assert.match(renderedPlainDwg, /\/api\/v1\/files\/raw\?uri(?:=|&#61;).*download(?:=|&#61;)1/);

  // Genuine brain markdown artifact with literal '#' still gets markdown-file-link
  const brainMd = "file:///Users/alice/.gemini/antigravity/brain/id1/1#说明.md";
  const renderedBrainMd = media.renderMarkdown(`[1#说明.md](${brainMd})`);
  assert.ok(renderedBrainMd.includes("markdown-file-link"), `brain .md must still route to MarkdownViewer: ${renderedBrainMd}`);
  assert.ok(renderedBrainMd.includes('data-md-url="file:///Users/alice/.gemini/antigravity/brain/id1/1#说明.md"'));

  // Security: blocked scripts, high-risk carriers, decoy # suffixes, remote file hosts, and traversal stay unlinked plain text
  const blockedSamples = [
    "[deploy.sh](file:///Users/alice/Downloads/deploy.sh)",
    "[decoy](file:///Users/alice/Downloads/deploy.sh#decoy.dwg)",
    "[remote](file://evil.example.com/share/plan.dwg)",
    "[escape](file:///Users/alice/Downloads/../../etc/passwd)",
    "[shortcut](file:///Users/alice/Downloads/evil.lnk)",
    "[lib](file:///Users/alice/Downloads/evil.dll)",
    "[bundle](file:///Users/alice/Applications/MyApp.app)",
    "[key](file:///Users/alice/certs/fullchain.pem)",
  ];
  for (const sample of blockedSamples) {
    const out = media.renderMarkdown(sample);
    assert.ok(!out.includes("<a "), `unsafe file:// link must stay plain text for ${sample}: ${out}`);
  }

  // Unblocked installers/packages & unified 64x64 downloadable file icons
  const downloadableSamples = [
    ["[pinduoduo_8.6.0.apk](file:///Users/alice/Downloads/pinduoduo_8.6.0.apk)", "/icons/files/pkg-apk.svg"],
    ["[Multigravity.dmg](file:///Users/alice/Downloads/Multigravity.dmg)", "/icons/files/pkg-mac.svg"],
    ["[Setup.exe](file:///Users/alice/Downloads/Setup.exe)", "/icons/files/pkg-win.svg"],
    ["[server.jar](file:///Users/alice/Downloads/server.jar)", "/icons/files/pkg-java.svg"],
    ["[sdcard.img](file:///Users/alice/Downloads/sdcard.img)", "/icons/files/disk-iso.svg"],
    ["[backup.7z](file:///Users/alice/Downloads/backup.7z)", "/icons/files/archive.svg"],
    ["[report.pdf](file:///Users/alice/Downloads/report.pdf)", "/icons/files/doc-pdf.svg"],
    ["[ext.vsix](file:///Users/alice/Downloads/ext.vsix)", "/icons/files/pkg-plugin.svg"],
    ["[Inter.woff2](file:///Users/alice/Downloads/Inter.woff2)", "/icons/files/media-font.svg"],
    ["[metrics.parquet](file:///Users/alice/Downloads/metrics.parquet)", "/icons/files/data-db.svg"],
  ];
  for (const [sample, expectedIcon] of downloadableSamples) {
    const out = media.renderMarkdown(sample);
    assert.ok(out.includes("<a "), `downloadable link must render anchor for ${sample}: ${out}`);
    assert.match(out, /\/api\/v1\/files\/raw\?uri(?:=|&#61;)/, `must route via /api/v1/files/raw: ${out}`);
    assert.ok(out.includes(expectedIcon), `must render unified icon ${expectedIcon} for ${sample}: ${out}`);
  }

  // Bare local paths auto-link for installers, archives, disk images, and configs while skipping sensitive files
  const bareOut = media.renderMarkdown("文件：/Users/alice/Downloads/pinduoduo.apk 和 ~/Downloads/backup.7z 与 /tmp/ubuntu.img");
  assert.ok(bareOut.includes("/icons/files/pkg-apk.svg"), `bare .apk must auto-link with icon: ${bareOut}`);
  assert.ok(bareOut.includes("/icons/files/archive.svg"), `bare .7z must auto-link with icon: ${bareOut}`);
  assert.ok(bareOut.includes("/icons/files/disk-iso.svg"), `bare .img must auto-link with disk-iso icon: ${bareOut}`);
  assert.match(bareOut, /download(?:=|&#61;)1/, `bare binary download link must append download=1: ${bareOut}`);

  const sensitiveBare = media.renderMarkdown("Do not link /Users/alice/secrets.yaml or ~/.ssh/config.conf or /Users/alice/credentials.db");
  assert.ok(!sensitiveBare.includes("<a "), `sensitive bare local paths must never auto-link: ${sensitiveBare}`);
});

test("math containers preserve raw LaTeX in data-raw-latex safely across inline, display, fallback, and markdown special chars", () => {
  // 1. Inline math containing Markdown metacharacters (_, *, ~, =, `) stays intact inside data-raw-latex
  const inlineHtml = media.renderMarkdown("计算 $a_i * b_j = c \\sim d$ 并输出");
  assert.match(inlineHtml, /<span class="math-inline" data-raw-latex="a&#95;i &#42; b&#95;j &#61; c \\sim d" data-math-display="0">/);
  assert.doesNotMatch(inlineHtml, /<em>|<strong>|<del>/, "data-raw-latex special chars must not be parsed as Markdown emphasis");

  // 2. Display math block (including multiline aligned env with \label) preserves original raw LaTeX & encodes newlines as &#10;
  const multilineMd = "$$\n\\begin{aligned}\nx &= 1 \\label{eq:one} \\\\\ny &= 2\n\\end{aligned}\n$$";
  const displayHtml = media.renderMarkdown(multilineMd);
  assert.match(displayHtml, /<div class="math-display-block" data-raw-latex="[^"]*\\label\{eq:one\}[^"]*" data-math-display="1">/);
  assert.ok(displayHtml.includes("&#10;"), "multiline data-raw-latex must encode newlines as &#10; to avoid <br/> corruption");
  assert.doesNotMatch(displayHtml, /data-raw-latex="[^"]*(?:\n|<br\/?>)/, "data-raw-latex must never contain raw newlines or <br/>");

  // 3. Inline paragraph with embedded multiline $$...$$ must not corrupt data-raw-latex via .replace(/\n/g, "<br/>")
  const embeddedHtml = media.renderMarkdown("前提 $$x_1 + x_2 = 1$$ 结论");
  assert.match(embeddedHtml, /<div class="math-display-block" data-raw-latex="x&#95;1 \+ x&#95;2 &#61; 1" data-math-display="1">/);

  // 4. Pure-formula ```latex code card also attaches data-raw-latex to its formula container
  const latexCardHtml = media.renderMarkdown("```latex\n\\frac{a_1}{b_2} = c\n```");
  assert.match(latexCardHtml, /class="math-display-block latex-card-math latex-formula-pending" data-raw-latex="\\frac\{a&#95;1\}\{b&#95;2\} &#61; c" data-math-display="1">/);

  // 5. Unclosed streaming math and inline code stay plain text without data-raw-latex
  const unclosedHtml = media.renderMarkdown("流式 $\\frac{a+b 和 `$x^2$` 以及 $100 - $200");
  assert.ok(!unclosedHtml.includes("data-raw-latex"), `unclosed/code/currency must not emit data-raw-latex: ${unclosedHtml}`);
});
