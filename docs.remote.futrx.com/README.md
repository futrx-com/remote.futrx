# remote.futrx documentation site

A small static documentation site generated from the public Markdown files in `../docs`.

## Local development

```bash
npm install
npm run dev
```

The development server runs at `http://localhost:4173`. Changes to Markdown, CSS, or JavaScript trigger a rebuild.

## Build

```bash
npm run build
```

The complete static site is written to `dist/`. There is no framework, server, database, runtime API, or npm dependency. The build script includes a small Markdown renderer for the syntax used by these docs.

Run the tests for Markdown rendering, page order, internal links, section anchors, images and common searches before building.

```bash
npm test
```

## Content and navigation

`../docs/01-overview/README.md` is always the home page. First-level
documentation folders become top-navigation sections, while Markdown files
below them are discovered recursively and become sidebar pages. Nested folders
remain in the generated URL, so `../docs/dev/agents/README.md` is published at
`/dev/agents/`. Numeric prefixes control ordering but are removed from labels
and URLs.

The overview starts with installation and apps. The Developers section keeps its `/dev/` address and groups app guides, agent integrations, notifications and server references. The homepage uses the first Markdown list for its four starting points.

Use relative Markdown links for other guides. Source references outside `docs/` point to the matching file or directory in the public Remote repository. If a published guide changes address, add its old and new paths to `movedPages` in `scripts/build.mjs`. The build writes Cloudflare Pages redirects and fallback HTML files for static previews.

Root-level Markdown files are included at root URLs and grouped into the Overview sidebar. Internal analysis directories (`codex-analysis` and `fable-analysis`) and the `assets` directory are excluded from documentation discovery.

Place documentation images in `../docs/assets/`. Use relative paths so GitHub displays them too. For example, a guide in `docs/02-user-guide/` can include the following image. The site resolves it under `/assets/docs/`.

```markdown
![Remote project](../assets/screenshots/live-preview.webp "Review a project preview beside the chat.")
```

A standalone image renders as a responsive figure. Its optional title becomes the visible caption; when no title is supplied, the alt text is used.

## Cloudflare Pages

The existing Cloudflare Pages project uses Direct Upload:

- Project: `remote-futrx-docs`
- Production branch: `main`
- Build output directory: `dist`
- Node.js version: `22`

Validate the generated manifest before publishing:

```bash
npm test
npm run build
jq -r '.[] | [.section,.source,.url] | @tsv' dist/docs-manifest.json
cf-use futrx
npm run deploy
```

The deploy script uses a pinned, temporary Wrangler CLI so the site itself remains dependency-free.
