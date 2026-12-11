import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { LEGAL_DOCUMENTS } from "../src/app/shared/components/legal/legal-documents.data.ts";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const browserDistDir = path.resolve(
  __dirname,
  "../dist/frontend-buen-vivir/browser",
);
const indexHtmlPath = path.join(browserDistDir, "index.html");

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function renderRuns(runs) {
  return runs
    .map((run) => {
      if (run.text) return escapeHtml(run.text);
      if (run.strong) return `<strong>${escapeHtml(run.strong)}</strong>`;
      if (run.em) return `<em>${escapeHtml(run.em)}</em>`;
      if (run.link) {
        const attrs = run.link.external
          ? ' target="_blank" rel="noopener"'
          : "";
        return `<a href="${escapeHtml(run.link.href)}"${attrs}>${escapeHtml(run.link.label)}</a>`;
      }
      return "";
    })
    .join("");
}

function renderBlock(block) {
  switch (block.type) {
    case "paragraph":
      return `<p>${renderRuns(block.runs)}</p>`;
    case "list":
      return `<ul>${block.items.map((item) => `<li>${renderRuns(item)}</li>`).join("")}</ul>`;
    case "table": {
      const head = `<tr>${block.headers.map((h) => `<th>${escapeHtml(h)}</th>`).join("")}</tr>`;
      const body = block.rows
        .map(
          (row) =>
            `<tr>${row.map((cell) => `<td>${escapeHtml(cell)}</td>`).join("")}</tr>`,
        )
        .join("");
      return `<table><thead>${head}</thead><tbody>${body}</tbody></table>`;
    }
    case "quote":
      return `<blockquote>${renderRuns(block.runs)}</blockquote>`;
    case "info-box":
      return `<div>${block.rows
        .map((row) => {
          const val = row.href
            ? `<a href="${escapeHtml(row.href)}"${row.external ? ' target="_blank" rel="noopener"' : ""}>${escapeHtml(row.value)}</a>`
            : escapeHtml(row.value);
          return `<p><strong>${escapeHtml(row.label)}</strong> ${val}</p>`;
        })
        .join("")}</div>`;
    case "contact-card":
      return `<div><p><strong>${escapeHtml(block.title)}</strong></p>${block.lines
        .map((line) => `<p>${escapeHtml(line)}</p>`)
        .join(
          "",
        )}<p>Email: <a href="mailto:${escapeHtml(block.email)}">${escapeHtml(block.email)}</a></p></div>`;
    default:
      return "";
  }
}

function renderLegalDocumentHtml(doc) {
  const sectionsHtml = doc.sections
    .map(
      (section) =>
        `<section id="${escapeHtml(section.id)}"><h2>${escapeHtml(section.heading)}</h2>${section.blocks
          .map(renderBlock)
          .join("")}</section>`,
    )
    .join("");

  return `<main style="max-width: 840px; margin: 2rem auto; padding: 0 1.25rem; font-family: system-ui, sans-serif; color: #1d1d1b; line-height: 1.6">
      <nav aria-label="Navegación institucional">
        <a href="/">Inicio — Buen Vivir</a> ·
        <a href="/privacidad">Política de privacidad</a> ·
        <a href="/terminos">Términos y condiciones</a> ·
        <a href="/cookies">Política de cookies</a>
      </nav>
      <header>
        <p>${escapeHtml(doc.badge)}</p>
        <h1>${escapeHtml(doc.title)}</h1>
        <p>${escapeHtml(doc.subtitle)}</p>
        <p>Última actualización: ${escapeHtml(doc.lastUpdated)}</p>
      </header>
      <article>${sectionsHtml}</article>
    </main>`;
}

if (!fs.existsSync(indexHtmlPath)) {
  console.error(`Missing built index.html at ${indexHtmlPath}`);
  process.exit(1);
}

const baseHtml = fs.readFileSync(indexHtmlPath, "utf8");
const routes = [
  { slug: "privacidad", doc: LEGAL_DOCUMENTS.privacy },
  { slug: "politica-privacidad", doc: LEGAL_DOCUMENTS.privacy },
  { slug: "terminos", doc: LEGAL_DOCUMENTS.terms },
  { slug: "terminos-condiciones", doc: LEGAL_DOCUMENTS.terms },
  { slug: "cookies", doc: LEGAL_DOCUMENTS.cookies },
];

for (const { slug, doc } of routes) {
  const outDir = path.join(browserDistDir, slug);
  fs.mkdirSync(outDir, { recursive: true });

  const pageTitle = `${escapeHtml(doc.title)} — Buen Vivir`;
  const pageDesc = `${escapeHtml(doc.title)} (${escapeHtml(doc.badge)}) — Buen Vivir`;
  const renderedHtml = renderLegalDocumentHtml(doc);

  let html = baseHtml.replace(
    /<title>[\s\S]*?<\/title>/,
    `<title>${pageTitle}</title>`,
  );
  html = html.replace(
    /<meta\s+name="description"[\s\S]*?\/>/,
    `<meta name="description" content="${pageDesc}" />`,
  );
  html = html.replace(
    /<app-root>[\s\S]*?<\/app-root>/,
    `<app-root>${renderedHtml}</app-root>`,
  );

  fs.writeFileSync(path.join(outDir, "index.html"), html, "utf8");
}

console.log(
  `Prerendered ${routes.length} static legal routes in ${browserDistDir}`,
);
