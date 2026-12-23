// Treat the artifact as data, even on a passing run.
const fs = require("node:fs");
const path = require("node:path");
const { screenshot } = require("./screenshot.cjs");

const MARKER = "<!-- deploy-test-report -->";
const ORIGIN = "https://screenshots.remote.futrx.com";
const VIEWS = ["desktop", "phone"];

function readReport(dir) {
  if (!dir) return;
  const file = path.join(dir, "report.json");
  const stat = fs.lstatSync(file, { throwIfNoEntry: false });
  if (!stat?.isFile() || stat.size > 256 * 1024) return;
  try {
    const { screens, failures } = JSON.parse(fs.readFileSync(file, "utf8"));
    if (!Array.isArray(screens) || !Array.isArray(failures)) return;
    if (
      screens.length > 50 ||
      !screens.every((s) => typeof s?.title === "string")
    )
      return;
    return { screens, failures };
  } catch {
    return;
  }
}

// Upload only numbered tour PNGs. Logs and stopped-here.png (which may
// capture a partially filled form) belong only in the Actions artifact.
async function publishGallery({ dir, screens, core, run, attempt }) {
  const files = new Map();
  const urls = new Set();
  let total = 0;
  for (const view of VIEWS) {
    if (
      !fs
        .lstatSync(path.join(dir, view), { throwIfNoEntry: false })
        ?.isDirectory()
    )
      continue;
    for (const screen of screens) {
      const file = screen[view]?.file;
      if (typeof file !== "string") continue;
      const match = /^(desktop|phone)\/([0-4]\d)-[a-z0-9-]{1,60}\.png$/.exec(
        file,
      );
      if (!match || match[1] !== view) continue;
      const source = path.join(dir, file);
      const stat = fs.lstatSync(source, { throwIfNoEntry: false });
      if (!stat?.isFile() || stat.size > 2 * 1024 * 1024) continue;
      const url = `${ORIGIN}/${run}/${attempt}/${view}/${match[2]}.png`;
      if (urls.has(url)) continue;
      const data = screenshot(fs.readFileSync(source), view);
      if (!data || data.length > 2 * 1024 * 1024) continue;
      total += data.length;
      if (total > 16 * 1024 * 1024)
        throw Error("Screenshot size limit exceeded");
      urls.add(url);
      files.set(file, { url, data });
    }
  }
  if (!files.size) return;
  const token = await core.getIDToken(ORIGIN);
  const shots = [...files.values()];
  for (let i = 0; i < shots.length; i += 4) {
    await Promise.all(
      shots.slice(i, i + 4).map(async ({ url, data }) => {
        const response = await fetch(url, {
          method: "PUT",
          headers: {
            Authorization: "Bearer " + token,
            "Content-Type": "image/png",
          },
          redirect: "error",
          signal: AbortSignal.timeout(10000),
          body: data,
        });
        if (!response.ok)
          throw Error("Screenshot upload returned HTTP " + response.status);
      }),
    );
  }
  return new Map([...files].map(([file, shot]) => [file, shot.url]));
}

// Render diagnostic text as inert text. It can contain server errors or URLs.
function clean(value) {
  if (typeof value !== "string") return "";
  return value
    .replace(/(token=|password=|tour-)[^\s&]+/gi, "redacted")
    .replace(/[^a-zA-Z0-9 .,:()/=_-]/g, " ")
    .replace(/\s+/g, " ")
    .trim()
    .slice(0, 170);
}

function render({ run, repo, artifact, report, gallery }) {
  const url = `https://github.com/${repo}/actions/runs/${run.id}`;
  const result =
    run.conclusion === "success"
      ? "✅ Deploy test passed"
      : "❌ Deploy test failed";
  const download = artifact
    ? ` · [Download screenshots, report and logs](${url}/artifacts/${artifact.id})`
    : "";
  const lines = [
    MARKER,
    "## " + result,
    "",
    `Checked \`${run.head_sha.slice(0, 7)}\` · [View run](${url})${download}`,
    "",
  ];
  if (!report) {
    lines.push(
      "No UI report is available. Check the workflow steps in the run.",
    );
    return lines.join("\n");
  }
  const { screens, failures } = report;
  const [desktop, phone] = VIEWS.map(
    (view) => screens.filter((s) => s[view]?.file).length,
  );
  lines.push(
    `**${desktop} desktop screenshots · ${phone} phone screenshots**`,
    "",
  );
  if (failures.length) {
    lines.push(
      "### Failures",
      "",
      ...failures.slice(0, 8).map((f) => `- \`${clean(f)}\``),
      "",
    );
    if (failures.length > 8) lines.push("See the run for all failures.", "");
  }
  if (!screens.length) return lines.join("\n");
  if (gallery)
    lines.push(
      "Select a screenshot to enlarge it. Images expire after 14 days.",
      "",
    );
  else if (artifact)
    lines.push("Open the run artifact to view the screenshots.", "");
  const groups = new Map();
  for (const screen of screens) {
    const group =
      /^(Settings|Project): /.exec(screen.title)?.[1] ?? "Setup and workspace";
    if (!groups.has(group)) groups.set(group, []);
    groups.get(group).push(screen);
  }

  for (const [heading, rows] of groups) {
    lines.push(
      "<details>",
      `<summary>${heading} (${rows.length} screens)</summary>`,
      "",
      "| Screen | Desktop | Phone |",
      "| --- | :---: | :---: |",
    );
    for (const screen of rows) {
      const title = clean(screen.title)
        .replace(/^(Settings|Project): /, "")
        .replace(/[:.]/g, " ")
        .slice(0, 60);
      const cell = (view) => {
        const shot = screen[view];
        if (!shot) return "—";
        const problems = Array.isArray(shot.problems) ? shot.problems : [];
        const status =
          !shot.file || problems.some((p) => p?.fatal)
            ? "❌"
            : problems.length
              ? "⚠️"
              : "✅";
        const note = problems.length ? ` \`${clean(problems[0]?.text)}\`` : "";
        const src = gallery?.get(shot.file);
        if (!src) return status + note;
        const width = view === "desktop" ? 440 : 145;
        return `${status}${note}<br><a href="${src}"><img alt="${title} on ${view}" src="${src}" width="${width}"></a>`;
      };
      lines.push(`| ${title} | ${cell("desktop")} | ${cell("phone")} |`);
    }
    lines.push("", "</details>", "");
  }
  const body = lines.join("\n");
  return body.length > 62000
    ? body.split("<details>")[0] + "See the full report in the run."
    : body;
}

async function reportDeploy({
  github,
  context,
  core,
  dir,
  result,
  attempt = process.env.GITHUB_RUN_ATTEMPT,
}) {
  const { pull_request: pull, workflow_run: completed } = context.payload;
  const repo = context.repo;
  const fullName = repo.owner + "/" + repo.repo;
  const run = completed ?? {
    id: context.runId,
    event: context.eventName,
    conclusion: result,
    head_sha: pull.head.sha,
    head_repository: pull.head.repo,
    head_branch: pull.head.ref,
  };
  const headRepo = run.head_repository?.full_name;
  if (!headRepo || run.event !== "pull_request") return;
  const matches = (pr) =>
    pr.state === "open" &&
    pr.head.sha === run.head_sha &&
    pr.head.repo?.full_name === headRepo &&
    pr.head.ref === run.head_branch &&
    (!run.pull_requests?.length ||
      run.pull_requests.some((p) => p.number === pr.number));
  // Fork runs may omit pull_requests. Never take a PR number from the artifact.
  const candidates = pull
    ? [pull]
    : await github.paginate(github.rest.pulls.list, {
        ...repo,
        state: "open",
        head: headRepo.split("/")[0] + ":" + run.head_branch,
        per_page: 100,
      });
  const open = candidates.filter(matches);
  if (open.length !== 1) return;
  const { number } = open[0];
  const { data } = await github.rest.actions.listWorkflowRunArtifacts({
    ...repo,
    run_id: run.id,
    name: "deploy-test",
  });
  const artifact = data.artifacts.find(
    (a) => a.name === "deploy-test" && !a.expired,
  );
  const report = readReport(dir);
  let gallery;
  // Fork runs have no upload privileges. Their default-branch reporter
  // has its own identity, and only handles artifacts from the deploy test.
  const canPublish = pull
    ? context.eventName === "pull_request" && headRepo === fullName
    : context.eventName === "workflow_run" &&
      completed.path === ".github/workflows/deploy-test.yml" &&
      open[0].base.ref === "qa" &&
      headRepo !== fullName;
  if (
    report &&
    canPublish &&
    fullName === "futrx-com/remote.futrx" &&
    context.payload.repository.visibility === "public"
  ) {
    try {
      gallery = await publishGallery({
        dir,
        screens: report.screens,
        core,
        // The signed ID belongs to this job. Keep the original test ID
        // for the artifact and run links above.
        run: context.runId,
        attempt,
      });
    } catch (error) {
      // Never log a request or identity token on error.
      const reason = /^Screenshot upload returned HTTP [0-9]{3}$/.test(
        error.message,
      )
        ? error.message
        : "Screenshot publishing failed";
      core.warning(reason + ". Linking the Actions artifact instead.");
    }
  }
  const body = render({ run, repo: fullName, artifact, report, gallery });
  const issue = { ...repo, issue_number: number };
  const comments = await github.paginate(github.rest.issues.listComments, {
    ...issue,
    per_page: 100,
  });
  const current = comments.find(
    (c) =>
      c.user?.login === "github-actions[bot]" && c.body?.startsWith(MARKER),
  );
  const { data: pr } = await github.rest.pulls.get({
    ...repo,
    pull_number: number,
  });
  if (!matches(pr) || pr.base.ref !== open[0].base.ref) return;
  if (!current) await github.rest.issues.createComment({ ...issue, body });
  else if (current.body !== body)
    await github.rest.issues.updateComment({
      ...repo,
      comment_id: current.id,
      body,
    });
}

module.exports = { reportDeploy, readReport, render, publishGallery };
