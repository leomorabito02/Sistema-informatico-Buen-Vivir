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

function renderAnchor(href, label, external) {
  const attrs = external ? ' target="_blank" rel="noopener"' : "";
  return `<a href="${escapeHtml(href)}"${attrs}>${escapeHtml(label)}</a>`;
}

function renderRuns(runs) {
  return runs
    .map((run) => {
      if (run.text) return escapeHtml(run.text);
      if (run.strong) return `<strong>${escapeHtml(run.strong)}</strong>`;
      if (run.em) return `<em>${escapeHtml(run.em)}</em>`;
      if (run.link) {
        return renderAnchor(run.link.href, run.link.label, run.link.external);
      }
      return "";
    })
    .join("");
}

function renderListBlock(items) {
  const listItems = items
    .map((item) => `<li>${renderRuns(item)}</li>`)
    .join("");
  return `<ul>${listItems}</ul>`;
}

function renderTableBlock(headers, rows) {
  const headerCells = headers.map((h) => `<th>${escapeHtml(h)}</th>`).join("");
  const head = `<tr>${headerCells}</tr>`;
  const body = rows
    .map((row) => {
      const cells = row.map((cell) => `<td>${escapeHtml(cell)}</td>`).join("");
      return `<tr>${cells}</tr>`;
    })
    .join("");
  return `<table><thead>${head}</thead><tbody>${body}</tbody></table>`;
}

function renderInfoBoxBlock(rows) {
  const paragraphs = rows
    .map((row) => {
      const val = row.href
        ? renderAnchor(row.href, row.value, row.external)
        : escapeHtml(row.value);
      return `<p><strong>${escapeHtml(row.label)}</strong> ${val}</p>`;
    })
    .join("");
  return `<div>${paragraphs}</div>`;
}

function renderContactCardBlock(block) {
  const linesHtml = block.lines
    .map((line) => `<p>${escapeHtml(line)}</p>`)
    .join("");
  const emailLink = renderAnchor(`mailto:${block.email}`, block.email, false);
  return `<div><p><strong>${escapeHtml(block.title)}</strong></p>${linesHtml}<p>Email: ${emailLink}</p></div>`;
}

function renderBlock(block) {
  switch (block.type) {
    case "paragraph":
      return `<p>${renderRuns(block.runs)}</p>`;
    case "list":
      return renderListBlock(block.items);
    case "table":
      return renderTableBlock(block.headers, block.rows);
    case "quote":
      return `<blockquote>${renderRuns(block.runs)}</blockquote>`;
    case "info-box":
      return renderInfoBoxBlock(block.rows);
    case "contact-card":
      return renderContactCardBlock(block);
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

  return `<div style="min-height: 100vh; background: #fcfcf9; color: #1d1d1b; font-family: 'Poppins', system-ui, -apple-system, 'Segoe UI', Roboto, sans-serif; line-height: 1.6">
      <header style="background: linear-gradient(135deg, #485839 0%, #2e3824 100%); color: #ffffff; padding: 2.5rem 1.5rem 3.5rem">
        <div style="max-width: 1120px; margin: 0 auto">
          <nav aria-label="Navegación institucional" style="display: flex; align-items: center; justify-content: space-between; gap: 1rem; margin-bottom: 2.25rem; flex-wrap: wrap">
            <a href="/" style="color: #ffffff; text-decoration: none; background: #1f361a; padding: 0.5rem 1rem; border-radius: 0.375rem; font-size: 0.9375rem; font-weight: 500">Volver al inicio</a>
            <span style="display: inline-flex; align-items: center; gap: 0.65rem; font-weight: 600; font-size: 1.125rem">
              <img src="assets/logo.png" alt="Logo Buen Vivir" width="32" height="32" style="width: 2rem; height: 2rem; object-fit: contain" />
              Buen Vivir
            </span>
          </nav>
          <div style="max-width: 800px">
            <p style="display: inline-block; margin: 0 0 1rem; padding: 0.35rem 0.85rem; border-radius: 9999px; background: rgba(255, 255, 255, 0.15); border: 1px solid rgba(255, 255, 255, 0.3); font-size: 0.875rem; font-weight: 500">${escapeHtml(doc.badge)}</p>
            <h1 style="margin: 0 0 0.75rem; font-size: clamp(1.75rem, 4vw, 2.25rem); font-weight: 700; line-height: 1.2; color: #ffffff">${escapeHtml(doc.title)}</h1>
            <p style="margin: 0 0 0.75rem; font-size: 1.125rem; opacity: 0.9">${escapeHtml(doc.subtitle)}</p>
            <p style="margin: 0; font-size: 0.875rem; opacity: 0.75">Última actualización: ${escapeHtml(doc.lastUpdated)}</p>
          </div>
        </div>
      </header>
      <main style="max-width: 900px; margin: 2.5rem auto 4rem; padding: 0 1.5rem">
        <article style="background: #ffffff; border: 1px solid #e7e6da; border-radius: 0.75rem; padding: 2rem">${sectionsHtml}</article>
      </main>
    </div>`;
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

  const canonicalUrl = `https://ceibuenvivir.org/${escapeHtml(slug)}`;
  let html = baseHtml.replace(
    /<title>[\s\S]*?<\/title>/,
    `<title>${pageTitle}</title>`,
  );
  html = html.replace(
    /<meta\s+name="description"[\s\S]*?\/>/,
    `<meta name="description" content="${pageDesc}" />`,
  );
  html = html.replace(
    /<link\s+rel="canonical"[\s\S]*?\/>/,
    `<link rel="canonical" href="${canonicalUrl}" />`,
  );
  html = html.replace(
    /<meta\s+property="og:title"[\s\S]*?\/>/,
    `<meta property="og:title" content="${pageTitle}" />`,
  );
  html = html.replace(
    /<meta\s+property="og:description"[\s\S]*?\/>/,
    `<meta property="og:description" content="${pageDesc}" />`,
  );
  html = html.replace(
    /<meta\s+property="og:url"[\s\S]*?\/>/,
    `<meta property="og:url" content="${canonicalUrl}" />`,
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
