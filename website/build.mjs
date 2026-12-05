// Builds the documentation site of ArchAnalyser from ../docs/*.md for GitHub Pages.
//
//   npm ci && npm run build            writes ../site/
//   SITE_BASE=/ SITE_OUT=/some/dir node build.mjs
//
// SITE_BASE: base path the site is served from (default /ArchAnalyser/, the project page of the repository).
// SITE_OUT:  output directory (default ../site, git-ignored).
import { cp, mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { Marked } from "marked";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..");
const docsDir = path.join(root, "docs");
const outDir = path.resolve(process.env.SITE_OUT || path.join(root, "site"));

let base = process.env.SITE_BASE || "/ArchAnalyser/";
if (!base.startsWith("/")) base = `/${base}`;
if (!base.endsWith("/")) base = `${base}/`;

const REPO = "https://github.com/drslid/ArchAnalyser";
const TAGLINE = "Map and review your AWS architecture, read-only.";
const INSTALL = "curl -fsSL https://raw.githubusercontent.com/drslid/ArchAnalyser/main/install.sh | sh";

// Navigation order: [file name without .md, label in the sidebar].
const NAV = [
  { group: "Get started", pages: [["index", "Overview"], ["tour", "Tour"], ["installation", "Installation"], ["first-sign-in", "First sign-in"]] },
  {
    group: "Use",
    pages: [
      ["connect-aws", "Connect an AWS account"],
      ["using-the-explorer", "Using the explorer"],
      ["exports", "Exports"],
      ["scheduled-scans-and-costs", "Scheduled scans and costs"],
      ["classification", "Classification"],
      ["assistant", "Assistant"],
    ],
  },
  { group: "Integrate", pages: [["api-and-mcp", "API and MCP"]] },
  { group: "Operate", pages: [["configuration", "Configuration"], ["security", "Security"], ["troubleshooting", "Troubleshooting"], ["development", "Development"]] },
];
const PAGES = NAV.flatMap((g) => g.pages.map(([id, label]) => ({ id, label })));

const CARDS = [
  ["security", "Read-only by design", "Metadata only, with SecurityAudit and ViewOnlyAccess. Never S3 objects, table items, messages or secret values."],
  ["using-the-explorer", "Interactive explorer", "Official AWS icons, scopes, three levels of detail and a step-by-step network path check."],
  ["using-the-explorer#compliance", "Findings and controls", "Open ports, missing WAF, public data stores, and the CIS, ISO 27001 and DORA controls a scan can check."],
  ["exports", "Exports", "Excel, HTML, Word dossier, draw.io, PNG, Mermaid, share links and e-mail."],
  ["scheduled-scans-and-costs", "Compare and schedule", "See what changed since an earlier scan or between environments, with scheduled scans by e-mail."],
  ["api-and-mcp", "API and MCP", "A REST API with OpenAPI, and read-only MCP tools for AI assistants."],
];

const esc = (s) => String(s).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
const stripTags = (s) => s.replace(/<[^>]*>/g, "");
const unescapeHtml = (s) => s.replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/&quot;/g, '"').replace(/&#39;/g, "'").replace(/&amp;/g, "&");

// Same anchors as GitHub, so links written for the repository keep working.
function slug(text) {
  return text.trim().toLowerCase().replace(/[^\p{L}\p{N}\s_-]/gu, "").replace(/\s/g, "-");
}

const MARK = `<svg viewBox="0 0 64 64" aria-hidden="true" focusable="false"><path d="M32 14V34M32 34 13 49M32 34 51 49" stroke="#9aa0a6" stroke-width="4" stroke-linecap="round" fill="none"/><circle cx="32" cy="14" r="10" fill="#4285f4"/><circle cx="32" cy="34" r="8" fill="#fbbc04"/><circle cx="13" cy="50" r="9" fill="#34a853"/><circle cx="51" cy="50" r="9" fill="#ea4335"/></svg>`;

const errors = [];
const pageIds = new Set(PAGES.map((p) => p.id));

function rewriteHref(href, from) {
  if (/^(?:[a-z][a-z0-9+.-]*:|\/\/)/i.test(href)) return { href, external: true };
  if (href.startsWith("#")) return { href, external: false };
  const [file, hash] = href.split("#");
  const m = /^(?:\.\/)?([\w-]+)\.md$/.exec(file);
  if (m) return { href: `${base}${m[1]}.html${hash ? `#${hash}` : ""}`, external: false, target: m[1], hash };
  if (file.startsWith("assets/")) return { href: `${base}${href}`, external: false };
  errors.push(`${from}: link "${href}" is neither an external URL, an anchor nor a link to another docs page (.md)`);
  return { href, external: false };
}

// Width and height of a PNG or WebP file, read from its header, so the browser reserves the space before the image loads.
function imageSize(file) {
  const b = readFileSync(file);
  if (b.length > 30 && b.toString("ascii", 0, 4) === "RIFF" && b.toString("ascii", 8, 12) === "WEBP") {
    const kind = b.toString("ascii", 12, 16);
    if (kind === "VP8 ") return { width: b.readUInt16LE(26) & 0x3fff, height: b.readUInt16LE(28) & 0x3fff };
    if (kind === "VP8L") {
      const v = b.readUInt32LE(21);
      return { width: (v & 0x3fff) + 1, height: ((v >> 14) & 0x3fff) + 1 };
    }
    if (kind === "VP8X") return { width: b.readUIntLE(24, 3) + 1, height: b.readUIntLE(27, 3) + 1 };
  }
  if (b.length > 24 && b.toString("latin1", 1, 4) === "PNG") return { width: b.readUInt32BE(16), height: b.readUInt32BE(20) };
  return null;
}

function render(src, from) {
  const ids = new Set();
  const links = [];
  let images = 0;
  const md = new Marked({ gfm: true });
  md.use({
    renderer: {
      heading({ tokens, depth }) {
        const inner = this.parser.parseInline(tokens);
        let id = slug(unescapeHtml(stripTags(inner)));
        for (let n = 1; ids.has(id); n++) id = `${slug(unescapeHtml(stripTags(inner)))}-${n}`;
        ids.add(id);
        return `<h${depth} id="${esc(id)}">${inner}</h${depth}>\n`;
      },
      link({ href, title, tokens }) {
        const r = rewriteHref(href, from);
        links.push({ ...r, raw: href });
        const attrs = `${title ? ` title="${esc(title)}"` : ""}${r.external ? ' rel="noopener"' : ""}`;
        return `<a href="${esc(r.href)}"${attrs}>${this.parser.parseInline(tokens)}</a>`;
      },
      image({ href, title, text }) {
        const r = rewriteHref(href, from);
        let size = null;
        if (!r.external && href.startsWith("assets/")) {
          const file = path.join(docsDir, href);
          if (!existsSync(file)) errors.push(`${from}: image "${href}" does not exist`);
          else size = imageSize(file);
        }
        // the first image of a page loads at once, the others when they get near the viewport
        const loading = images++ === 0 ? "" : ' loading="lazy"';
        const dims = size ? ` width="${size.width}" height="${size.height}"` : "";
        return `<img src="${esc(r.href)}" alt="${esc(text)}"${title ? ` title="${esc(title)}"` : ""}${dims}${loading} decoding="async">`;
      },
      code({ text, lang }) {
        const cls = lang ? ` class="language-${esc(lang.split(/\s/)[0])}"` : "";
        return `<div class="codebox"><pre tabindex="0"><code${cls}>${esc(text)}</code></pre><button class="copy" type="button" aria-label="Copy code to clipboard">Copy</button></div>\n`;
      },
    },
  });
  const html = md
    .parse(src)
    .replace(/<table>/g, '<div class="table-wrap" role="region" aria-label="Table" tabindex="0"><table>')
    .replace(/<\/table>/g, "</table></div>");
  return { html, ids, links };
}

function nav(currentId) {
  return `<nav class="nav" aria-label="Documentation">${NAV.map((g, i) => {
    const items = g.pages
      .map(([id, label]) => `<li><a href="${base}${id}.html"${id === currentId ? ' aria-current="page"' : ""}>${esc(label)}</a></li>`)
      .join("");
    return `<p class="nav-group" id="ng-${i}">${esc(g.group)}</p><ul aria-labelledby="ng-${i}">${items}</ul>`;
  }).join("")}</nav>`;
}

const SCRIPT = `document.addEventListener("click",function(e){var b=e.target.closest&&e.target.closest("button.copy");if(!b)return;var c=b.parentNode.querySelector("code"),t=c.textContent,s=document.getElementById("copy-status");function ok(){b.textContent="Copied";if(s)s.textContent="Copied to clipboard";setTimeout(function(){b.textContent="Copy";if(s)s.textContent=""},1800)}function fb(){var r=document.createRange();r.selectNodeContents(c);var g=window.getSelection();g.removeAllRanges();g.addRange(r);try{document.execCommand("copy")&&ok()}catch(x){}}if(navigator.clipboard&&window.isSecureContext){navigator.clipboard.writeText(t).then(ok,fb)}else{fb()}});`;

function shell({ title, description, body, currentId, hero = "", cards = "", pager = "", edit = "", robots = "" }) {
  const pageTitle = title === "ArchAnalyser" ? `ArchAnalyser: ${TAGLINE.replace(/\.$/, "")}` : `${title} · ArchAnalyser`;
  return `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(pageTitle)}</title>
<meta name="description" content="${esc(description)}">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#ffffff" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#202124" media="(prefers-color-scheme: dark)">
<meta property="og:title" content="${esc(pageTitle)}">
<meta property="og:description" content="${esc(description)}">
<meta property="og:type" content="website">${robots}
<link rel="icon" href="${base}favicon.svg" type="image/svg+xml">
<link rel="stylesheet" href="${base}style.css">
</head>
<body>
<a class="skip" href="#content">Skip to content</a>
<header class="top"><div class="top-in">
<a class="brand" href="${base}" aria-label="ArchAnalyser home">${MARK}<span>ArchAnalyser</span></a>
<div class="top-links"><a href="${base}installation.html">Install</a><a href="${base}index.html">Docs</a><a class="btn btn-sm" href="${REPO}" rel="noopener">View on GitHub</a></div>
</div></header>
${hero}${cards}<div class="layout">
<aside class="sidebar">${nav(currentId)}</aside>
<main id="content">
<details class="mnav"><summary>Documentation menu</summary>${nav(currentId)}</details>
<article>
${body}
</article>
${pager}${edit}
</main>
</div>
<footer class="foot"><div class="foot-in"><p>ArchAnalyser is open source under the <a href="${REPO}/blob/main/LICENSE" rel="noopener">MIT License</a>.</p><p><a href="${REPO}" rel="noopener">Source on GitHub</a> · <a href="${REPO}/blob/main/CHANGELOG.md" rel="noopener">Changelog</a> · <a href="${REPO}/blob/main/SECURITY.md" rel="noopener">Security policy</a></p></div></footer>
<div class="sr-only" id="copy-status" role="status" aria-live="polite"></div>
<script>${SCRIPT}</script>
</body>
</html>
`;
}

function heroHtml() {
  return `<section class="hero" aria-labelledby="hero-title"><div class="hero-in"><div>
<p class="eyebrow">ArchAnalyser</p>
<h1 id="hero-title">${esc(TAGLINE)}</h1>
<p class="lead">Self-hosted in one container. ArchAnalyser inventories what the granted permissions allow, redraws your AWS architecture and flags what to fix. It never reads your data.</p>
<div class="codebox"><pre tabindex="0"><code>${esc(INSTALL)}</code></pre><button class="copy" type="button" aria-label="Copy the install command to clipboard">Copy</button></div>
<div class="hero-actions"><a class="btn btn-primary" href="${base}installation.html">Install guide</a><a class="btn" href="${REPO}" rel="noopener">View on GitHub</a></div>
<p class="note">Needs Docker. Prints a one-time setup code; you create the administrator in the browser and enrol an authenticator app.</p>
</div>${MARK.replace("<svg ", '<svg class="mark" ')}</div></section>
`;
}

function cardsHtml() {
  return `<section class="cards" aria-label="Highlights">${CARDS.map(([target, title, text]) => {
    const [id, hash] = target.split("#");
    return `<a class="card" href="${base}${id}.html${hash ? `#${hash}` : ""}"><h2>${esc(title)}</h2><p>${esc(text)}</p></a>`;
  }).join("")}</section>
`;
}

function pagerHtml(prev, next) {
  if (!prev && !next) return "";
  const link = (p, cls, rel, label) => `<a class="${cls}" href="${base}${p.id}.html" rel="${rel}"><small>${label}</small>${esc(p.label)}</a>`;
  return `<nav class="pager" aria-label="Previous and next page">${prev ? link(prev, "prev", "prev", "Previous") : ""}${next ? link(next, "next", "next", "Next") : ""}</nav>`;
}

function firstParagraph(html) {
  const m = /<p>([\s\S]*?)<\/p>/.exec(html);
  const text = m ? unescapeHtml(stripTags(m[1])).replace(/\s+/g, " ").trim() : TAGLINE;
  return text.length > 200 ? `${text.slice(0, 197).replace(/\s+\S*$/, "")}…` : text;
}

async function main() {
  const files = (await readdir(docsDir)).filter((f) => f.endsWith(".md"));
  for (const f of files) if (!pageIds.has(f.slice(0, -3))) errors.push(`docs/${f} is not listed in NAV (website/build.mjs)`);
  const sources = new Map();
  for (const { id } of PAGES) {
    if (!files.includes(`${id}.md`)) errors.push(`docs/${id}.md is listed in NAV but does not exist`);
    else sources.set(id, await readFile(path.join(docsDir, `${id}.md`), "utf8"));
  }
  if (errors.length) fail();

  const rendered = new Map();
  for (const { id } of PAGES) {
    let src = sources.get(id);
    if (!/^# .+/.test(src)) errors.push(`docs/${id}.md must start with an H1`);
    const title = /^# (.+)$/m.exec(src)?.[1].replace(/`/g, "") ?? id;
    let home = false;
    if (id === "index") {
      // the hero carries the title and the tagline
      home = true;
      src = src.replace(/^# .*\n+\*\*.*\*\*\n+/, "");
    }
    const r = render(src, `docs/${id}.md`);
    rendered.set(id, { ...r, title, home });
  }

  for (const [id, r] of rendered) {
    for (const l of r.links) {
      if (l.target) {
        if (!rendered.has(l.target)) errors.push(`docs/${id}.md: link to unknown page "${l.raw}"`);
        else if (l.hash && !rendered.get(l.target).ids.has(l.hash)) errors.push(`docs/${id}.md: "${l.raw}" points to a missing heading`);
      } else if (l.raw.startsWith("#") && !r.ids.has(l.raw.slice(1))) errors.push(`docs/${id}.md: "${l.raw}" points to a missing heading`);
    }
  }
  for (const c of CARDS) {
    const [id, hash] = c[0].split("#");
    if (!rendered.has(id) || (hash && !rendered.get(id).ids.has(hash))) errors.push(`card "${c[0]}" points to a missing page or heading`);
  }
  if (errors.length) fail();

  await rm(outDir, { recursive: true, force: true });
  await mkdir(outDir, { recursive: true });

  await Promise.all(
    PAGES.map(({ id }, i) => {
      const r = rendered.get(id);
      return writeFile(
        path.join(outDir, `${id}.html`),
        shell({
          title: r.home ? "ArchAnalyser" : r.title,
          description: r.home ? `${TAGLINE} ${firstParagraph(r.html)}`.slice(0, 220) : firstParagraph(r.html),
          body: r.html,
          currentId: id,
          hero: r.home ? heroHtml() : "",
          cards: r.home ? cardsHtml() : "",
          pager: pagerHtml(PAGES[i - 1], PAGES[i + 1]),
          edit: `<p class="edit"><a href="${REPO}/edit/main/docs/${id}.md" rel="noopener">Edit this page on GitHub</a></p>`,
        }),
      );
    }),
  );

  const notFound = `<h1>Page not found</h1>
<p>This page does not exist (any more). Start from the <a href="${base}index.html">overview</a>, or pick a page:</p>
<ul>${PAGES.map((p) => `<li><a href="${base}${p.id}.html">${esc(p.label)}</a></li>`).join("")}</ul>`;
  await writeFile(
    path.join(outDir, "404.html"),
    shell({ title: "Page not found", description: "This page does not exist.", body: notFound, currentId: "", robots: '\n<meta name="robots" content="noindex">' }),
  );

  await cp(path.join(here, "style.css"), path.join(outDir, "style.css"));
  await cp(path.join(root, "web", "public", "favicon.svg"), path.join(outDir, "favicon.svg"));
  await cp(path.join(docsDir, "assets"), path.join(outDir, "assets"), { recursive: true });
  await writeFile(path.join(outDir, ".nojekyll"), "");
  console.log(`Site written to ${outDir} (${PAGES.length} pages + 404, base ${base})`);
}

function fail() {
  console.error(errors.map((e) => `error: ${e}`).join("\n"));
  process.exit(1);
}

main().then(() => {
  if (errors.length) fail();
});
