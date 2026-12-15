import { createServer } from "node:http";
import { createHash } from "node:crypto";
import { promises as fs, statSync, watch } from "node:fs";
import assert from "node:assert/strict";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { searchDocs } from "../static/modules/search.js";

const projectDirectory = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const docsDirectory = path.resolve(projectDirectory, "../docs");
const docsAssetsDirectory = path.join(docsDirectory, "assets");
const staticDirectory = path.join(projectDirectory, "static");
const outputDirectory = path.join(projectDirectory, "dist");
const homeDocumentPath = "01-overview/README.md";
const homeDocumentDirectory = path.posix.dirname(homeDocumentPath);
const publicRepositoryUrl = "https://github.com/futrx-com/remote.futrx";
const privateRepositoryUrl = "https://github.com/futrx-com/remote.futrx.com";
const movedPages = new Map([
  ["/user-guide/files-terminal-and-ide/", "/user-guide/files-terminal-and-application-editors/"],
  ["/user-guide/previews-and-inspector/", "/user-guide/previews/"],
]);
const excludedDocumentDirectories = new Set(["assets", "codex-analysis", "fable-analysis"]);

const listFiles = async (directory, relativeDirectory = "") => {
  const entries = await fs.readdir(directory, { withFileTypes: true });
  const files = [];

  for (const entry of entries.sort((left, right) => left.name.localeCompare(right.name))) {
    const relativePath = path.posix.join(relativeDirectory, entry.name);
    const absolutePath = path.join(directory, entry.name);
    if (entry.isDirectory()) {
      files.push(...await listFiles(absolutePath, relativePath));
    } else if (entry.isFile()) {
      files.push(relativePath);
    }
  }

  return files;
};

const writeStaticAssets = async () => {
  const files = await listFiles(staticDirectory);
  const hash = createHash("sha256");

  for (const relativePath of files) {
    hash.update(relativePath);
    hash.update(await fs.readFile(path.join(staticDirectory, relativePath)));
  }

  const version = hash.digest("hex").slice(0, 12);
  const assetsDirectory = path.join(outputDirectory, "assets");
  const stylesheetFilename = `site.${version}.css`;
  const scriptFilename = `site.${version}.js`;

  await fs.cp(staticDirectory, assetsDirectory, { recursive: true });
  await fs.copyFile(
    path.join(staticDirectory, "site.css"),
    path.join(assetsDirectory, stylesheetFilename),
  );

  const script = await fs.readFile(path.join(staticDirectory, "site.js"), "utf8");
  const versionedScript = script.replace(
    /(from\s+["'])(\.\/modules\/[^"']+)(["'])/g,
    `$1$2?v=${version}$3`,
  );
  await fs.writeFile(path.join(assetsDirectory, scriptFilename), versionedScript);

  return {
    script: `/assets/${scriptFilename}`,
    stylesheet: `/assets/${stylesheetFilename}`,
    version,
  };
};

const htmlEscape = (value = "") => String(value)
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#039;");

const stripMarkdown = (value = "") => String(value)
  .replace(/```[\s\S]*?```/g, " ")
  .replace(/`([^`]+)`/g, "$1")
  .replace(/!\[([^\]]*)\]\([^)]*\)/g, "$1")
  .replace(/\[([^\]]+)\]\([^)]*\)/g, "$1")
  .replace(/<[^>]+>/g, " ")
  .replace(/\*\*|~~/g, "")
  .replace(/(^|\s)[*_]([^*_\n]+)[*_](?=\s|$|[.,)])/g, "$1$2")
  .replace(/[>#|]/g, " ")
  .replace(/\s+/g, " ")
  .trim();

const slugify = (value = "") => stripMarkdown(value)
  .toLowerCase()
  .normalize("NFKD")
  .replace(/[\u0300-\u036f]/g, "")
  .replace(/[^a-z0-9]+/g, "-")
  .replace(/^-|-$/g, "") || "section";

const fileToSlug = (filename) => {
  if (filename.toLowerCase() === "readme.md") return "";
  return filename.replace(/\.md$/i, "").replace(/^\d+[\s_-]*/, "");
};

const getDescription = (markdown) => {
  const paragraph = markdown
    .split(/\n\s*\n/)
    .map((part) => part.trim())
    .find((part) => part && !/^(#|```|\||-|\*\s|<)/.test(part));
  const description = stripMarkdown(paragraph || "Remote by FutrX documentation.");
  return description.length > 180 ? description.slice(0, 178).replace(/\s+\S*$/, "") + "…" : description;
};

const compareNames = (left, right) => {
  if (left.toLowerCase() === "readme.md") return -1;
  if (right.toLowerCase() === "readme.md") return 1;
  return left.localeCompare(right, undefined, { numeric: true });
};

const sectionLabel = (directoryName) => directoryName
  .replace(/^\d+[\s_-]*/, "")
  .replace(/[-_]+/g, " ")
  .replace(/\b\w/g, (character) => character.toUpperCase());

const readSectionFiles = async (sectionDirectory, relativeDirectory = "") => {
  const absoluteDirectory = path.join(docsDirectory, sectionDirectory, relativeDirectory);
  const entries = await fs.readdir(absoluteDirectory, { withFileTypes: true });
  const files = [];

  for (const entry of entries.sort((left, right) => compareNames(left.name, right.name))) {
    if (entry.name.startsWith(".")) continue;
    const relativePath = path.posix.join(relativeDirectory, entry.name);
    if (entry.isDirectory()) {
      files.push(...await readSectionFiles(sectionDirectory, relativePath));
    } else if (entry.isFile() && entry.name.toLowerCase().endsWith(".md")) {
      files.push({
        filename: entry.name,
        relativePath: path.posix.join(sectionDirectory, relativePath),
        isRootDocument: false,
        nestedDirectory: path.posix.dirname(relativePath),
      });
    }
  }

  return files;
};

const documentRouteSegments = (file) => {
  const nestedSegments = file.nestedDirectory === "."
    ? []
    : file.nestedDirectory.split("/").map((segment) => slugify(sectionLabel(segment)));
  const documentSlug = fileToSlug(file.filename);
  return documentSlug ? [...nestedSegments, documentSlug] : nestedSegments;
};

const readDocuments = async () => {
  const entries = await fs.readdir(docsDirectory, { withFileTypes: true });
  const rootFiles = entries
    .filter((entry) => entry.isFile() && entry.name.toLowerCase().endsWith(".md"))
    .map((entry) => entry.name)
    .sort(compareNames);
  const directories = entries
    .filter((entry) => entry.isDirectory() && !entry.name.startsWith(".") && !excludedDocumentDirectories.has(entry.name))
    .map((entry) => entry.name)
    .sort(compareNames);
  const sectionSources = [];

  for (const directory of directories) {
    const files = await readSectionFiles(directory);
    if (!files.length) continue;
    const sectionName = sectionLabel(directory);
    const label = directory === "dev" ? "Developers" : sectionName;

    if (directory === homeDocumentDirectory) {
      files.push(...rootFiles.map((filename) => ({
        filename,
        relativePath: filename,
        isRootDocument: true,
        nestedDirectory: ".",
      })));

      // Start with first-use tasks before the architectural references.
      const first = ["README.md", "02-quick-start.md", "03-using-apps.md"];
      const priority = (file) => first.indexOf(file.filename) < 0 ? first.length : first.indexOf(file.filename);
      files.sort((a, b) => priority(a) - priority(b));
    } else if (directory === "dev") {
      const groups = ["installable-applications", "agents", "agents/issues", "push-notifications", "."];
      const order = (file) => file.relativePath === "dev/README.md" ? -1 : groups.indexOf(file.nestedDirectory);
      files.sort((a, b) => order(a) - order(b));
    }
    sectionSources.push({ directory, label, slug: slugify(sectionName), files });
  }

  const documents = [];
  for (const [sectionOrder, source] of sectionSources.entries()) {
    const section = { ...source, order: sectionOrder, documents: [] };

    for (const [sectionDocumentOrder, file] of source.files.entries()) {
      const { filename, relativePath, isRootDocument } = file;
      const markdown = await fs.readFile(path.join(docsDirectory, relativePath), "utf8");
      const prose = markdown.replace(/^ {0,3}```[^\n]*\n[\s\S]*?^ {0,3}```[ \t]*$/gm, "");
      const headingMatches = [...prose.matchAll(/^ {0,3}(#{1,6})[ \t]+(.+?)[ \t]*#*[ \t]*$/gm)];
      const title = stripMarkdown(headingMatches.find((match) => match[1].length === 1)?.[2] || filename.replace(/\.md$/i, ""));
      const headingSlugs = new Map();
      const headings = headingMatches
        .map((match) => {
          const text = stripMarkdown(match[2]);
          const base = slugify(text);
          const count = headingSlugs.get(base) || 0;
          headingSlugs.set(base, count + 1);
          return { depth: match[1].length, text, id: count ? `${base}-${count + 1}` : base };
        }).filter(({ depth }) => depth === 2 || depth === 3);
      const document = {
        filename,
        relativePath,
        order: documents.length,
        sectionDocumentOrder,
        markdown,
        slug: fileToSlug(filename),
        routeSegments: documentRouteSegments(file),
        isRootDocument,
        title,
        description: getDescription(markdown),
        headings,
        section,
      };
      section.documents.push(document);
      documents.push(document);
    }
  }

  const homeDocument = documents.find((document) => document.relativePath === homeDocumentPath);
  if (!homeDocument) throw new Error(`Required home document not found: ${homeDocumentPath}`);
  homeDocument.isSiteHome = true;

  const routes = new Map();
  for (const document of documents) {
    const route = pagePath(document);
    if (routes.has(route)) {
      throw new Error(`Duplicate documentation route ${route}: ${routes.get(route)} and ${document.relativePath}`);
    }
    routes.set(route, document.relativePath);
  }

  return documents;
};

const pagePath = (document) => {
  if (document.isSiteHome) return "/";
  if (document.isRootDocument) return `/${document.slug}/`;
  const routeSegments = [document.section.slug, ...(document.routeSegments || [document.slug])]
    .filter(Boolean);
  return `/${routeSegments.join("/")}/`;
};

const safeDecodeURIComponent = (value) => {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
};

// GitHub drops punctuation in heading links, while this site uses hyphens.
const resolveFragment = (target, hash) => {
  if (!hash || !target.headings) return hash;
  const id = safeDecodeURIComponent(hash.slice(1));
  if (target.headings.some((heading) => heading.id === id)) return hash;
  const heading = target.headings.find(({ text }) =>
    text.toLowerCase().replace(/[^a-z0-9 _-]/g, "").replaceAll(" ", "-") === id
  );
  return heading ? `#${heading.id}` : hash;
};

const repositoryLink = (target, hash) => {
  const relative = target.slice(3);
  if (!/^(?:backend\/|frontend\/|applications\/|infra\/|\.development\/|catalog\.go$|SECURITY\.md$|\.qa\.env\.example$)/.test(relative)) return "#";
  const entry = statSync(path.resolve(docsDirectory, target), { throwIfNoEntry: false });
  if (!entry?.isDirectory() && !entry?.isFile()) return "#";
  const kind = entry.isDirectory() ? "tree" : "blob";
  const source = relative.split("/").map(encodeURIComponent).join("/");
  return `${publicRepositoryUrl}/${kind}/main/${source}${hash}`;
};

const resolveLink = (href, documents, currentDocument) => {
  const link = href.trim();
  if (/^[a-z][a-z\d+.-]*:/i.test(link)) return /^(https?:|mailto:)/i.test(link) ? link : "#";
  if (link.startsWith("#")) return resolveFragment(currentDocument, link);
  if (link.startsWith("/")) return link;

  const pathPart = link.split("#")[0];
  const hash = link.slice(pathPart.length);
  const target = path.posix.join(path.posix.dirname(currentDocument.relativePath), safeDecodeURIComponent(pathPart));
  if (target.startsWith("../")) return repositoryLink(target, hash);
  if (target.startsWith("assets/")) return `/assets/docs/${target.slice("assets/".length)}${hash}`;
  if (target.toLowerCase().endsWith(".md")) {
    const doc = documents.find((item) => item.relativePath === target);
    return doc ? `${pagePath(doc)}${resolveFragment(doc, hash)}` : "#";
  }
  return link.startsWith(".") ? "#" : link;
};

const isPrivateRepositoryHref = (href) => href === privateRepositoryUrl || href.startsWith(`${privateRepositoryUrl}/`);

const renderInline = (value, documents, currentDocument) => {
  const placeholders = [];
  const hold = (html) => `\u0000${placeholders.push(html) - 1}\u0000`;
  let text = String(value);

  text = text.replace(/!\[([^\]]*)\]\((\S+?)(?:\s+["']([^"']*)["'])?\)/g, (_, alt, source, title) => {
    const resolvedSource = resolveLink(source, documents, currentDocument);
    const titleAttribute = title ? ` title="${htmlEscape(title)}"` : "";
    return hold(`<img src="${htmlEscape(resolvedSource)}" alt="${htmlEscape(stripMarkdown(alt))}"${titleAttribute} loading="lazy" decoding="async">`);
  });

  text = text.replace(/\[([^\]]+)\]\((\S+?)(?:\s+["']([^"']*)["'])?\)/g, (_, label, href, title) => {
    const resolvedHref = resolveLink(href, documents, currentDocument);
    const renderedLabel = renderInline(label, documents, currentDocument);
    if (resolvedHref === "#" || isPrivateRepositoryHref(resolvedHref)) {
      const reason = isPrivateRepositoryHref(resolvedHref)
        ? "Source repository is currently private"
        : "This source link is unavailable in the public documentation";
      return hold(`<span class="disabled-link" title="${reason}">${renderedLabel}</span>`);
    }
    const titleAttribute = title ? ` title="${htmlEscape(title)}"` : "";
    const external = /^https?:\/\//.test(resolvedHref) ? ' target="_blank" rel="noreferrer"' : "";
    return hold(`<a href="${htmlEscape(resolvedHref)}"${titleAttribute}${external}>${renderedLabel}</a>`);
  });

  text = text.replace(/`([^`\n]+)`/g, (_, code) => hold(`<code>${htmlEscape(code)}</code>`));
  text = htmlEscape(text);
  text = text
    .replace(/\*\*([^*\n]+)\*\*/g, "<strong>$1</strong>")
    .replace(/__([^_\n]+)__/g, "<strong>$1</strong>")
    .replace(/~~([^~\n]+)~~/g, "<del>$1</del>")
    .replace(/(^|[^*])\*([^*\n]+)\*(?!\*)/g, "$1<em>$2</em>")
    .replace(/(^|[^_])_([^_\n]+)_(?!_)/g, "$1<em>$2</em>");

  return text.replace(/\u0000(\d+)\u0000/g, (_, index) => placeholders[Number(index)]);
};

const renderCodeBlock = (text, language = "") => {
  const label = language.trim().split(/\s+/)[0] || "text";
  if (label === "mermaid") {
    return `<div class="mermaid-shell"><div class="mermaid">${htmlEscape(text)}</div></div>`;
  }
  return `<div class="code-block"><div class="code-bar"><span>${htmlEscape(label)}</span><button type="button" data-copy-code>Copy</button></div><pre><code class="language-${htmlEscape(label)}">${htmlEscape(text)}</code></pre></div>`;
};

const splitTableRow = (line) => line
  .trim()
  .replace(/^\|/, "")
  .replace(/\|$/, "")
  .split("|")
  .map((cell) => cell.trim());

const isTableDivider = (line = "") => {
  const cells = splitTableRow(line);
  return cells.length > 0 && cells.every((cell) => /^:?-{3,}:?$/.test(cell));
};

const listMatch = (line = "") => line.match(/^(\s*)([-+*]|\d+[.)])\s+(.+)$/);

const startsBlock = (lines, index) => {
  const line = lines[index] || "";
  if (/^ {0,3}```/.test(line)) return true;
  if (/^ {0,3}#{1,6}\s+/.test(line)) return true;
  if (/^ {0,3}>/.test(line)) return true;
  if (/^ {0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$/.test(line)) return true;
  if (listMatch(line)) return true;
  return line.includes("|") && isTableDivider(lines[index + 1]);
};

const renderMarkdown = (markdown, documents, currentDocument) => {
  const lines = String(markdown).replaceAll("\r\n", "\n").split("\n");
  const headingCounts = new Map();
  const output = [];
  let index = 0;

  while (index < lines.length) {
    const line = lines[index];

    if (!line.trim()) {
      index += 1;
      continue;
    }

    const fence = line.match(/^ {0,3}```\s*([^`]*)$/);
    if (fence) {
      const code = [];
      index += 1;
      while (index < lines.length && !/^ {0,3}```\s*$/.test(lines[index])) {
        code.push(lines[index]);
        index += 1;
      }
      if (index < lines.length) index += 1;
      output.push(renderCodeBlock(code.join("\n"), fence[1]));
      continue;
    }

    const standaloneImage = line.match(/^!\[([^\]]*)\]\((\S+?)(?:\s+["']([^"']*)["'])?\)\s*$/);
    if (standaloneImage) {
      const [, alt, source, title] = standaloneImage;
      const resolvedSource = resolveLink(source, documents, currentDocument);
      const cleanAlt = stripMarkdown(alt);
      const caption = stripMarkdown(title || alt);
      const titleAttribute = title ? ` title="${htmlEscape(title)}"` : "";
      const captionElement = caption ? `<figcaption>${htmlEscape(caption)}</figcaption>` : "";
      output.push(`<figure class="doc-figure"><img src="${htmlEscape(resolvedSource)}" alt="${htmlEscape(cleanAlt)}"${titleAttribute} loading="lazy" decoding="async">${captionElement}</figure>`);
      index += 1;
      continue;
    }

    const heading = line.match(/^ {0,3}(#{1,6})\s+(.+?)\s*#*\s*$/);
    if (heading) {
      const depth = heading[1].length;
      const plainText = stripMarkdown(heading[2]);
      const base = slugify(plainText);
      const count = headingCounts.get(base) || 0;
      headingCounts.set(base, count + 1);
      const id = count ? `${base}-${count + 1}` : base;
      output.push(`<h${depth} id="${htmlEscape(id)}">${renderInline(heading[2], documents, currentDocument)}<a class="heading-link" href="#${htmlEscape(id)}" aria-label="Link to ${htmlEscape(plainText)}">#</a></h${depth}>`);
      index += 1;
      continue;
    }

    if (/^ {0,3}((\*\s*){3,}|(-\s*){3,}|(_\s*){3,})$/.test(line)) {
      output.push("<hr>");
      index += 1;
      continue;
    }

    if (line.includes("|") && isTableDivider(lines[index + 1])) {
      const headers = splitTableRow(line);
      const alignments = splitTableRow(lines[index + 1]).map((cell) => cell.startsWith(":") && cell.endsWith(":") ? "center" : cell.endsWith(":") ? "right" : "left");
      const rows = [];
      index += 2;
      while (index < lines.length && lines[index].includes("|") && lines[index].trim()) {
        rows.push(splitTableRow(lines[index]));
        index += 1;
      }
      output.push(`<table><thead><tr>${headers.map((cell, cellIndex) => `<th style="text-align:${alignments[cellIndex] || "left"}">${renderInline(cell, documents, currentDocument)}</th>`).join("")}</tr></thead><tbody>${rows.map((row) => `<tr>${headers.map((_, cellIndex) => `<td style="text-align:${alignments[cellIndex] || "left"}">${renderInline(row[cellIndex] || "", documents, currentDocument)}</td>`).join("")}</tr>`).join("")}</tbody></table>`);
      continue;
    }

    if (/^ {0,3}>/.test(line)) {
      const quote = [];
      while (index < lines.length && /^ {0,3}>/.test(lines[index])) {
        quote.push(lines[index].replace(/^ {0,3}>\s?/, ""));
        index += 1;
      }
      output.push(`<blockquote>${renderMarkdown(quote.join("\n"), documents, currentDocument)}</blockquote>`);
      continue;
    }

    const firstListItem = listMatch(line);
    if (firstListItem) {
      const ordered = /^\d/.test(firstListItem[2]);
      const indentation = firstListItem[1].length;
      const items = [];
      const start = ordered ? Number.parseInt(firstListItem[2], 10) : 1;

      while (index < lines.length) {
        const item = listMatch(lines[index]);
        if (!item || item[1].length !== indentation || /^\d/.test(item[2]) !== ordered) break;
        const parts = [item[3]];
        index += 1;
        while (index < lines.length && lines[index].trim() && !listMatch(lines[index]) && /^\s+/.test(lines[index])) {
          parts.push(lines[index].trim());
          index += 1;
        }
        items.push(parts.join(" "));
      }

      const tag = ordered ? "ol" : "ul";
      const startAttribute = ordered && start !== 1 ? ` start="${start}"` : "";
      output.push(`<${tag}${startAttribute}>${items.map((item) => `<li>${renderInline(item, documents, currentDocument)}</li>`).join("")}</${tag}>`);
      continue;
    }

    const paragraph = [line.trim()];
    index += 1;
    while (index < lines.length && lines[index].trim() && !startsBlock(lines, index)) {
      paragraph.push(lines[index].trim());
      index += 1;
    }
    output.push(`<p>${renderInline(paragraph.join(" "), documents, currentDocument)}</p>`);
  }

  return output.join("\n");
};

const topNavigation = (documents, current) => {
  const sections = [...new Map(documents.map((document) => [document.section.order, document.section])).values()];
  return `
    <nav class="top-navigation" aria-label="Documentation sections">
      ${sections.map((section) => `
        <a class="top-navigation-link${section.order === current.section.order ? " is-active" : ""}" href="${pagePath(section.documents[0])}"${section.order === current.section.order ? ' aria-current="page"' : ""}>${htmlEscape(section.label)}</a>`).join("")}
    </nav>`;
};

const sectionGroups = {
  "agents": "Agent integrations",
  "agents/issues": "Integration notes",
  "installable-applications": "Apps",
  "push-notifications": "Notifications",
  ".": "Server and access",
};
const groupName = (doc) => path.posix.dirname(doc.relativePath).replace(/^dev\/?/, "") || ".";
const sidebarGroup = (document, previous) => {
  if (document.section.directory !== "dev" || !previous || groupName(previous) === groupName(document)) return "";
  return `<div class="group-label">${htmlEscape(sectionGroups[groupName(document)] || sectionLabel(groupName(document)))}</div>`;
};

const navigation = (current) => `
  <p class="sidebar-label">${htmlEscape(current.section.label)}</p>
  <nav class="sidebar-nav" aria-label="${htmlEscape(current.section.label)} pages">
    ${current.section.documents.map((document, i, pages) => `
      ${sidebarGroup(document, pages[i - 1])}
      <a class="sidebar-link${document.relativePath === current.relativePath ? " is-active" : ""}" href="${pagePath(document)}"${document.relativePath === current.relativePath ? ' aria-current="page"' : ""}>
        <span>${document.isSiteHome ? "Start here" : htmlEscape(document.title)}</span>
      </a>`).join("")}
  </nav>`;

const tableOfContents = (document) => {
  const headings = document.headings.filter((heading) => heading.depth === 2);
  if (!headings.length) return "";
  return `
    <aside class="toc" aria-label="On this page">
      <p class="toc-title">On this page</p>
      <nav>${headings.map((heading) => `<a href="#${htmlEscape(heading.id)}">${htmlEscape(heading.text)}</a>`).join("")}</nav>
    </aside>`;
};

const pageTemplate = ({ document, documents, content, staticAssets }) => {
  const previous = document.section.documents[document.sectionDocumentOrder - 1];
  const next = document.section.documents[document.sectionDocumentOrder + 1];
  const description = document.description || "Remote by FutrX documentation.";

  return `<!doctype html>
<html lang="en" data-theme="light">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="description" content="${htmlEscape(description)}">
    <meta name="theme-color" content="#ffffff">
    <link rel="canonical" href="https://docs.remote.futrx.com${pagePath(document)}">
    <title>${htmlEscape(document.title)} · Remote Docs</title>
    <link rel="icon" href="/assets/brand/remote-futrx-mark.png" type="image/png">
    <link rel="apple-touch-icon" href="/assets/brand/remote-futrx-mark.png">
    <link rel="stylesheet" href="${staticAssets.stylesheet}">
    <script>try{const theme=new URLSearchParams(location.search).get("theme")||localStorage.getItem("docs-theme");if(theme==="dark")document.documentElement.dataset.theme=theme}catch{}</script>
    <script type="module" src="${staticAssets.script}"></script>
  </head>
  <body>
    <a class="skip-link" href="#main">Skip to content</a>
    <header class="site-header">
      <div class="header-inner">
        <button class="mobile-menu" type="button" data-nav-toggle aria-label="Open navigation" aria-expanded="false"><span></span><span></span><span></span></button>
        <a class="brand" href="https://remote.futrx.com/" aria-label="Visit the Remote by FutrX main site">
          <span class="brand-logo-surface">
            <img class="brand-logo" src="/assets/brand/remote-futrx-mark.png" width="40" height="40" alt="">Remote
          </span>
          <span class="brand-tag">Docs</span>
        </a>
        <button class="search-trigger" type="button" aria-label="Search docs" data-search-open>
          <span class="search-symbol" aria-hidden="true"></span>
          <span>Search docs</span>
          <kbd>⌘ K</kbd>
        </button>
        <div class="header-actions">
          <a class="header-link" href="https://remote.futrx.com/apps/">Apps</a>
          <div class="theme-switch" role="group" aria-label="Color theme">
            <button type="button" data-mode="light" aria-label="Light mode" title="Light mode"><svg viewBox="0 0 24 24" aria-hidden="true"><circle cx="12" cy="12" r="4"/><path d="M12 2v2m0 16v2M2 12h2m16 0h2M4.93 4.93l1.42 1.42m11.3 11.3 1.42 1.42M4.93 19.07l1.42-1.42m11.3-11.3 1.42-1.42"/></svg></button>
            <button type="button" data-mode="dark" aria-label="Dark mode" title="Dark mode"><svg viewBox="0 0 24 24" aria-hidden="true"><path d="M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z"/></svg></button>
          </div>
          <a class="install-link" href="/overview/quick-start/">Install Remote <span aria-hidden="true">→</span></a>
        </div>
      </div>
      ${topNavigation(documents, document)}
    </header>

    <div class="nav-scrim" data-nav-close></div>
    <div class="docs-layout">
      <aside class="sidebar" data-sidebar>
        <div class="sidebar-mobile-head"><strong>Browse docs</strong><button type="button" data-nav-close aria-label="Close navigation">×</button></div>
        ${navigation(document)}
        <div class="sidebar-foot">
          <a href="https://github.com/futrx-com/remote.futrx">Remote on GitHub ↗</a>
          <a href="https://github.com/futrx-com/remote.futrx/releases/latest">Latest release ↗</a>
        </div>
      </aside>

      <main class="main" id="main">
        <article class="article${document.isSiteHome ? " docs-home" : ""}">
          <div class="article-tools">
            ${document.isSiteHome ? '<span class="home-label">Remote Docs</span>' : `<nav class="breadcrumbs" aria-label="Breadcrumb"><a href="/">Docs</a><span>/</span><a href="${pagePath(document.section.documents[0])}">${htmlEscape(document.section.label)}</a><span>/</span><span>${htmlEscape(document.title)}</span></nav>`}
          </div>
          <div class="doc-content">${content}</div>
          <nav class="page-nav" aria-label="Previous and next pages">
            ${previous ? `<a class="page-nav-link previous" href="${pagePath(previous)}"><span>Previous</span><strong>← ${htmlEscape(previous.title)}</strong></a>` : "<span></span>"}
            ${next ? `<a class="page-nav-link next" href="${pagePath(next)}"><span>Next</span><strong>${htmlEscape(next.title)} →</strong></a>` : "<span></span>"}
          </nav>
          <footer class="article-footer">Remote by FutrX · <a href="/_source/${htmlEscape(document.relativePath)}">Read as Markdown</a></footer>
        </article>
      </main>

      ${tableOfContents(document)}
    </div>

    <dialog class="search-dialog" data-search-dialog>
      <div class="search-box">
        <div class="search-input-row"><span class="search-symbol" aria-hidden="true"></span><input type="search" placeholder="Search documentation…" aria-label="Search documentation" data-search-input><button type="button" data-search-close aria-label="Close search">Esc</button></div>
        <div class="search-results" data-search-results><p>Start typing to search all documentation.</p></div>
        <div class="search-footer"><span><kbd>↑</kbd> <kbd>↓</kbd> Navigate</span><span><kbd>Enter</kbd> Open</span></div>
      </div>
    </dialog>
  </body>
</html>`;
};

const notFoundTemplate = (staticAssets) => `<!doctype html>
<html lang="en" data-theme="light">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <meta name="robots" content="noindex">
    <meta name="theme-color" content="#ffffff">
    <title>Page not found · Remote Docs</title>
    <link rel="icon" href="/assets/brand/remote-futrx-mark.png" type="image/png">
    <link rel="apple-touch-icon" href="/assets/brand/remote-futrx-mark.png">
    <link rel="stylesheet" href="${staticAssets.stylesheet}">
    <script>try{const theme=new URLSearchParams(location.search).get("theme")||localStorage.getItem("docs-theme");if(theme==="dark")document.documentElement.dataset.theme=theme}catch{}</script>
  </head>
  <body class="not-found-page">
    <a class="skip-link" href="#main">Skip to content</a>
    <main class="not-found-shell" id="main">
      <a class="brand" href="https://remote.futrx.com/" aria-label="Visit the Remote by FutrX main site">
        <span class="brand-logo-surface">
          <img class="brand-logo" src="/assets/brand/remote-futrx-mark.png" width="40" height="40" alt="">Remote
        </span>
        <span class="brand-tag">Docs</span>
      </a>
      <p class="not-found-code">404</p>
      <h1>That page isn't here.</h1>
      <p>The address may have changed, or the page may no longer be part of the public documentation.</p>
      <a class="not-found-link" href="/">Return to the documentation</a>
    </main>
  </body>
</html>`;

const searchIndexFor = (documents) => documents.map((document) => ({
  title: document.title,
  url: pagePath(document),
  description: document.description,
  headings: document.headings.map(({ text, id }) => ({ text, id })),
  content: stripMarkdown(document.markdown).slice(0, 24000),
}));

const manifestFor = (documents) => documents.map((document) => ({
  section: document.section.label,
  source: document.relativePath,
  title: document.title,
  url: pagePath(document),
}));

const build = async () => {
  const documents = await readDocuments();
  if (!documents.length) throw new Error(`No Markdown files found in ${docsDirectory}`);

  await fs.rm(outputDirectory, { recursive: true, force: true });
  await fs.mkdir(outputDirectory, { recursive: true });
  const staticAssets = await writeStaticAssets();
  const docsAssets = await fs.stat(docsAssetsDirectory).catch(() => null);
  if (docsAssets?.isDirectory()) {
    await fs.cp(docsAssetsDirectory, path.join(outputDirectory, "assets", "docs"), { recursive: true });
  }
  await fs.mkdir(path.join(outputDirectory, "_source"), { recursive: true });

  for (const document of documents) {
    const content = renderMarkdown(document.markdown, documents, document);
    const outputPath = pagePath(document).replace(/^\/|\/$/g, "");
    const pageDirectory = outputPath ? path.join(outputDirectory, outputPath) : outputDirectory;
    const sourcePath = path.join(outputDirectory, "_source", document.relativePath);
    await fs.mkdir(pageDirectory, { recursive: true });
    await fs.writeFile(path.join(pageDirectory, "index.html"), pageTemplate({ document, documents, content, staticAssets }));
    await fs.mkdir(path.dirname(sourcePath), { recursive: true });
    await fs.copyFile(path.join(docsDirectory, document.relativePath), sourcePath);
  }

  // Keep old published addresses working on both Pages and simple static hosts.
  for (const [oldUrl, newUrl] of movedPages) {
    if (!documents.some(doc => pagePath(doc) === newUrl) || documents.some(doc => pagePath(doc) === oldUrl)) {
      throw new Error(`Invalid documentation redirect ${oldUrl} → ${newUrl}`);
    }
    const dir = path.join(outputDirectory, oldUrl);
    await fs.mkdir(dir, { recursive: true });
    await fs.writeFile(path.join(dir, "index.html"), `<!doctype html><html lang="en"><meta charset="utf-8"><title>Remote Docs</title><link rel="canonical" href="https://docs.remote.futrx.com${newUrl}"><meta http-equiv="refresh" content="0;url=${newUrl}"><a href="${newUrl}">Continue to the guide</a></html>`);
  }
  await fs.writeFile(path.join(outputDirectory, "_redirects"), [...movedPages].map(([from, to]) => `${from} ${to} 301\n`).join(""));
  const searchIndex = searchIndexFor(documents);

  await fs.writeFile(path.join(outputDirectory, "search-index.json"), JSON.stringify(searchIndex));
  await fs.writeFile(path.join(outputDirectory, "404.html"), notFoundTemplate(staticAssets));
  await fs.writeFile(path.join(outputDirectory, "docs-manifest.json"), JSON.stringify(manifestFor(documents), null, 2));
  await fs.writeFile(path.join(outputDirectory, "robots.txt"), "User-agent: *\nAllow: /\nSitemap: https://docs.remote.futrx.com/sitemap.xml\n");
  await fs.writeFile(path.join(outputDirectory, "sitemap.xml"), `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${documents.map((document) => `<url><loc>https://docs.remote.futrx.com${pagePath(document)}</loc></url>`).join("")}</urlset>\n`);
  await fs.writeFile(path.join(outputDirectory, "_headers"), `/*\n  X-Content-Type-Options: nosniff\n  Referrer-Policy: strict-origin-when-cross-origin\n  Permissions-Policy: camera=(), microphone=(), geolocation=()\n\n/assets/*\n  Cache-Control: public, max-age=3600\n`);

  console.log(`Built ${documents.length} Markdown pages into dist/ with assets ${staticAssets.version}`);
};

const mimeTypes = {
  ".css": "text/css; charset=utf-8",
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".md": "text/markdown; charset=utf-8",
  ".txt": "text/plain; charset=utf-8",
  ".xml": "application/xml; charset=utf-8",
};

const serve = async () => {
  const port = Number(process.env.PORT || 4173);
  const server = createServer(async (request, response) => {
    try {
      const requestPath = decodeURIComponent(new URL(request.url, `http://${request.headers.host}`).pathname);
      let filePath = path.join(outputDirectory, requestPath);
      const stat = await fs.stat(filePath).catch(() => null);
      if (stat?.isDirectory()) filePath = path.join(filePath, "index.html");
      if (!stat && !path.extname(filePath)) filePath = path.join(filePath, "index.html");
      const contents = await fs.readFile(filePath);
      response.writeHead(200, { "Content-Type": mimeTypes[path.extname(filePath)] || "application/octet-stream" });
      response.end(contents);
    } catch {
      response.writeHead(404, { "Content-Type": "text/plain; charset=utf-8" });
      response.end("Not found");
    }
  });

  server.listen(port, "127.0.0.1", () => console.log(`Local: http://localhost:${port}/`));

  let rebuildTimer;
  const scheduleBuild = () => {
    clearTimeout(rebuildTimer);
    rebuildTimer = setTimeout(() => build().catch(console.error), 120);
  };
  watch(docsDirectory, { recursive: true }, scheduleBuild);
  watch(staticDirectory, { recursive: true }, scheduleBuild);
};

const testMarkdownRenderer = () => {
  const testSection = { slug: "", documents: [] };
  const testDocuments = [{ filename: "guide.md", relativePath: "guide.md", slug: "guide", section: testSection }];
  testSection.documents = testDocuments;
  const rendered = renderMarkdown(`# Hello world

Text with \`inline code\`, **strong text**, and a [guide](guide.md).

| Name | Value |
| --- | ---: |
| Alpha | One |

- First
- Second

\`\`\`html
<script>alert("no")</script>
\`\`\`

<img src=x onerror=alert("no")>

[Unsafe](javascript:alert)`, testDocuments, testDocuments[0]);

  assert.match(rendered, /<h1 id="hello-world">/);
  assert.match(rendered, /<code>inline code<\/code>/);
  assert.match(rendered, /<strong>strong text<\/strong>/);
  assert.match(rendered, /href="\/guide\/"/);
  assert.match(rendered, /<table>/);
  assert.match(rendered, /<ul><li>First<\/li><li>Second<\/li><\/ul>/);
  assert.match(rendered, /&lt;script&gt;alert\(&quot;no&quot;\)&lt;\/script&gt;/);
  assert.match(rendered, /&lt;img src=x onerror=alert\(&quot;no&quot;\)&gt;/);
  assert.match(rendered, /class="disabled-link"/);
  assert.doesNotMatch(rendered, /<script>|<img src=x/);

  const media = renderMarkdown(`![Remote workspace](/assets/docs/workspace.png "An isolated Remote workspace")

[Private source](${privateRepositoryUrl}/blob/main/README.md)`, testDocuments, testDocuments[0]);
  assert.match(media, /<figure class="doc-figure">/);
  assert.match(media, /src="\/assets\/docs\/workspace\.png"/);
  assert.match(media, /<figcaption>An isolated Remote workspace<\/figcaption>/);
  assert.match(media, /<span class="disabled-link"/);
  assert.doesNotMatch(media, /href="https:\/\/github\.com\/futrx-com\/remote\.futrx\.com/);

  const nestedDocument = { ...testDocuments[0], relativePath: "01-overview/guide.md" };
  const relativeMedia = renderMarkdown(`![Preview](../assets/screenshots/preview.webp "Live preview")

[Architecture](../../ARCHITECTURE.md)`, testDocuments, nestedDocument);
  assert.match(relativeMedia, /src="\/assets\/docs\/screenshots\/preview\.webp"/);
  assert.match(relativeMedia, /<span class="disabled-link"[^>]*>Architecture<\/span>/);
  console.log("Markdown renderer tests passed");
};

const testDocumentModel = async () => {
  const documents = await readDocuments();
  const homeDocument = documents.find((document) => document.isSiteHome);
  const sections = [...new Map(documents.map((document) => [document.section.order, document.section])).values()];

  assert.equal(homeDocument?.relativePath, homeDocumentPath);
  assert.equal(pagePath(homeDocument), "/");
  assert.equal(sections.filter((section) => section.label === "Overview").length, 1);
  assert.equal(documents.find((document) => document.relativePath === "known-limitations.md") && pagePath(documents.find((document) => document.relativePath === "known-limitations.md")), "/known-limitations/");
  assert.equal(documents.some((document) => document.relativePath.startsWith("codex-analysis/")), false);
  assert.equal(documents.some((document) => document.relativePath.startsWith("fable-analysis/")), false);

  const agentGuide = documents.find((document) => document.relativePath === "dev/agents/README.md");
  const addingAgent = documents.find((document) => document.relativePath === "dev/agents/07-adding-an-agent.md");
  const pushGuide = documents.find((document) => document.relativePath === "dev/push-notifications/README.md");
  assert.ok(agentGuide);
  assert.ok(addingAgent);
  assert.ok(pushGuide);
  assert.equal(pagePath(agentGuide), "/dev/agents/");
  assert.equal(pagePath(addingAgent), "/dev/agents/adding-an-agent/");
  assert.equal(pagePath(pushGuide), "/dev/push-notifications/");

  assert.deepEqual(
    manifestFor(documents).find((entry) => entry.source === agentGuide.relativePath),
    {
      section: "Developers",
      source: "dev/agents/README.md",
      title: "Agent integration developer guide",
      url: "/dev/agents/",
    },
  );
  assert.equal(
    searchIndexFor(documents).find((entry) => entry.url === "/dev/agents/")?.title,
    "Agent integration developer guide",
  );

  const overview = documents.find((document) => document.relativePath === "01-overview/README.md");
  assert.ok(overview);
  const overviewGuideLink = renderMarkdown("[Agent guide](../dev/agents/README.md)", documents, overview);
  const localGuideLink = renderMarkdown("[Add one](07-adding-an-agent.md)", documents, agentGuide);
  const crossSectionLink = renderMarkdown(
    "[Update flow](../../04-operations/09-deployment-and-operations.md#update-flow)",
    documents,
    addingAgent,
  );
  assert.match(overviewGuideLink, /href="\/dev\/agents\/"/);
  assert.match(localGuideLink, /href="\/dev\/agents\/adding-an-agent\/"/);
  assert.match(crossSectionLink, /href="\/operations\/deployment-and-operations\/#update-flow"/);

  const staticAssets = { stylesheet: "/assets/site.test.css", script: "/assets/site.test.js" };
  const homeHtml = pageTemplate({ document: homeDocument, documents, content: "", staticAssets });
  const notFoundHtml = notFoundTemplate(staticAssets);
  for (const html of [homeHtml, notFoundHtml]) {
    assert.match(html, /href="https:\/\/remote\.futrx\.com\/"/);
    assert.match(html, /src="\/assets\/brand\/remote-futrx-mark\.png"/);
    assert.match(html, /href="\/assets\/brand\/remote-futrx-mark\.png"/);
  }
  assert.equal(pagePath(documents.find((doc) => doc.relativePath === "dev/README.md")), "/dev/");
  assert.deepEqual(homeDocument.section.documents.slice(0, 3).map(pagePath), ["/", "/overview/quick-start/", "/overview/using-apps/"]);
  assert.equal(resolveLink("../../SECURITY.md", documents, overview), `${publicRepositoryUrl}/blob/main/SECURITY.md`);
  assert.equal(resolveLink("../../backend/", documents, overview), `${publicRepositoryUrl}/tree/main/backend/`);
  assert.equal(resolveLink("../../../outside.md", documents, overview), "#");
  assert.equal(resolveLink("../dev/installable-applications/06-extension-api.md#remotebackend", documents, overview),
    "/dev/installable-applications/extension-api/#remote-backend");
  const index = searchIndexFor(documents);
  for (const [query, expected] of [
    ["install Remote", "/overview/quick-start/"],
    ["install apps", "/overview/using-apps/#install-apps-from-your-server"],
    ["share a project", "/user-guide/project-settings/#share-a-project-with-a-teammate"],
    ["switch agents", "/user-guide/chat-and-agent-controls/#switch-agents"],
    ["connect codex", "/user-guide/global-settings-users-providers/#connect-codex"],
    ["secrets", "/user-guide/project-settings/#secrets"],
    ["API key", "/user-guide/global-settings-users-providers/#use-an-api-key-with-claude-code-or-codex"],
  ]) {
    assert.equal(searchDocs(index, query)[0]?.url, expected, query);
  }
  const pages = new Map(documents.map(doc => [pagePath(doc), renderMarkdown(doc.markdown, documents, doc)]));
  for (const [url, content] of pages) {
    assert.doesNotMatch(content, /class="disabled-link" title="This source link/, `Missing source in ${url}`);
    for (const [, href] of content.matchAll(/(?:href|src)="([/#][^"]*)"/g)) {
      const { pathname, hash } = new URL(href, `https://docs.remote.futrx.com${url}`);
      if (pathname.startsWith("/assets/docs/")) {
        await fs.access(path.join(docsAssetsDirectory, pathname.slice("/assets/docs/".length)));
        continue;
      }
      assert.ok(pages.has(pathname), `Missing target ${href} in ${url}`);
      if (hash) assert.ok(pages.get(pathname).includes(`id="${safeDecodeURIComponent(hash.slice(1))}"`), `Missing anchor ${href} in ${url}`);
    }
  }
  console.log(`Documentation model and internal links passed for ${pages.size} pages`);
};

if (process.argv.includes("--test")) {
  testMarkdownRenderer();
  await testDocumentModel();
} else {
  await build();
  if (process.argv.includes("--serve")) await serve();
}
