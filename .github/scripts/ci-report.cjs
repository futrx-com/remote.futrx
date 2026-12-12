// Reports a CI run on its pull request:
//   - `rejected` label while any CI job fails
//   - `architecture violation` label while the architecture report lists
//     problems
//   - one comment listing those problems. Later runs edit it, and once the
//     problems are gone it says so instead of disappearing.
// Labels come off by themselves once the checks pass.
//
// Called from actions/github-script by:
//   - ci.yml, for pull requests from branches of this repository
//   - ci-report.yml, for pull requests from forks (their CI token cannot
//     write, so a workflow_run with a write token reports for them)
//
// The architecture report comes from the pull request's own code, which may be
// a fork's. Treat it as untrusted text: it is only parsed as JSON and escaped
// into Markdown, never executed.
const fs = require("node:fs");
const path = require("node:path");

const MARKER = "<!-- frontend-architecture-check -->";
const MAX_ROWS = 50;
const LABELS = {
  rejected: {
    name: "rejected",
    color: "b60205",
    description: "CI failed. Removed automatically once every check passes.",
  },
  architecture: {
    name: "architecture violation",
    color: "d93f0b",
    description:
      "The frontend architecture check failed. See the bot comment for where.",
  },
};

/**
 * rejected: whether any CI job failed. prNumber is known for same-repository
 * runs; fork runs are matched by headSha and headRepo instead.
 */
async function reportCiResult({
  github,
  context,
  core,
  reportDir,
  headSha,
  headRepo,
  prNumber,
  rejected,
}) {
  const { owner, repo } = context.repo;
  const number =
    prNumber ?? (await findPullRequest(github, owner, repo, headSha, headRepo));
  if (!number) {
    core.info(`No open pull request has head ${headSha}. Nothing to report.`);
    return;
  }

  // Without a report (the check never ran, e.g. npm ci failed) nothing is
  // known about the architecture, so its label and comment stay as they are.
  const problems = readProblems(reportDir);
  if (!problems) core.info("No architecture report: the check did not run.");

  await syncLabels(github, core, owner, repo, number, {
    rejected,
    architecture: problems ? problems.length > 0 : undefined,
  });
  if (problems) {
    await postArchitectureComment(github, core, {
      owner,
      repo,
      number,
      headSha,
      problems,
    });
  }
}

function readProblems(reportDir) {
  const reportPath = path.join(reportDir, "report.json");
  if (!fs.existsSync(reportPath)) return null;
  const report = JSON.parse(fs.readFileSync(reportPath, "utf8"));
  return Array.isArray(report?.problems) ? report.problems : [];
}

/**
 * Adds the labels that apply and removes the ones that no longer do. A label
 * whose wanted value is undefined is left as it is.
 */
async function syncLabels(github, core, owner, repo, number, wanted) {
  const { data: issue } = await github.rest.issues.get({
    owner,
    repo,
    issue_number: number,
  });
  const current = new Set(
    issue.labels.map((label) =>
      typeof label === "string" ? label : label.name,
    ),
  );
  for (const [key, label] of Object.entries(LABELS)) {
    if (wanted[key] && !current.has(label.name)) {
      await ensureLabel(github, owner, repo, label);
      await github.rest.issues.addLabels({
        owner,
        repo,
        issue_number: number,
        labels: [label.name],
      });
      core.info(`Labeled #${number} "${label.name}"`);
    } else if (wanted[key] === false && current.has(label.name)) {
      await github.rest.issues.removeLabel({
        owner,
        repo,
        issue_number: number,
        name: label.name,
      });
      core.info(`Removed "${label.name}" from #${number}`);
    }
  }
}

/** Creates the label with its color and description the first time. */
async function ensureLabel(github, owner, repo, label) {
  try {
    await github.rest.issues.getLabel({ owner, repo, name: label.name });
  } catch (error) {
    if (error.status !== 404) throw error;
    try {
      await github.rest.issues.createLabel({ owner, repo, ...label });
    } catch (createError) {
      // Another run created it first.
      if (createError.status !== 422) throw createError;
    }
  }
}

async function postArchitectureComment(
  github,
  core,
  { owner, repo, number, headSha, problems },
) {
  const existing = await findComment(github, owner, repo, number);
  const shortSha = String(headSha).slice(0, 7);
  if (problems.length === 0) {
    if (existing && !existing.body.includes("check passes")) {
      await github.rest.issues.updateComment({
        owner,
        repo,
        comment_id: existing.id,
        body: `${MARKER}\n### ✅ Frontend architecture check passes\n\nThe problems reported earlier are fixed as of ${shortSha}.`,
      });
      core.info(`Marked comment ${existing.html_url} as resolved.`);
    }
    return;
  }

  const body = render(problems, { owner, repo, headSha, shortSha });
  if (existing) {
    await github.rest.issues.updateComment({
      owner,
      repo,
      comment_id: existing.id,
      body,
    });
    core.info(`Updated ${existing.html_url}`);
  } else {
    const { data } = await github.rest.issues.createComment({
      owner,
      repo,
      issue_number: number,
      body,
    });
    core.info(`Commented ${data.html_url}`);
  }
}

/** The open pull request whose head is this commit of this repository. */
async function findPullRequest(github, owner, repo, headSha, headRepo) {
  const pulls = await github.paginate(github.rest.pulls.list, {
    owner,
    repo,
    state: "open",
    per_page: 100,
  });
  const match = pulls.find(
    (pull) =>
      pull.head.sha === headSha && pull.head.repo?.full_name === headRepo,
  );
  return match?.number;
}

async function findComment(github, owner, repo, number) {
  const comments = await github.paginate(github.rest.issues.listComments, {
    owner,
    repo,
    issue_number: number,
    per_page: 100,
  });
  return comments.find(
    (comment) =>
      comment.user?.type === "Bot" && comment.body?.startsWith(MARKER),
  );
}

function render(problems, { owner, repo, headSha, shortSha }) {
  const rows = problems.slice(0, MAX_ROWS).map((problem) => {
    return `| ${where(problem, { owner, repo, headSha })} | ${cell(problem.rule)} |`;
  });
  const more =
    problems.length > MAX_ROWS
      ? `\n…and ${problems.length - MAX_ROWS} more. The job log lists them all.\n`
      : "";
  const count = `${problems.length} problem${problems.length === 1 ? "" : "s"}`;
  return [
    MARKER,
    `### ❌ Frontend architecture check: ${count}`,
    "",
    "| Where | Problem |",
    "| --- | --- |",
    ...rows,
    more,
    "UI reaches services and state through `hooks/`, and hooks reach transport through `services/`. " +
      `The rules are in [\`frontend/GUARDRAILS.md\`](https://github.com/${owner}/${repo}/blob/${headSha}/frontend/GUARDRAILS.md). ` +
      "Run `npm run check:architecture` in `frontend/` to reproduce.",
    "",
    `<sub>Checked ${shortSha}. This comment is updated on every push.</sub>`,
  ].join("\n");
}

/** A link to the file (and line) at the checked commit, or plain text. */
function where({ file, line }, { owner, repo, headSha }) {
  if (typeof file !== "string" || !/^[\w@+./-]+$/.test(file)) return "—";
  const label = Number.isInteger(line) ? `${file}:${line}` : file;
  const anchor = Number.isInteger(line) ? `#L${line}` : "";
  const url = `https://github.com/${owner}/${repo}/blob/${headSha}/${file}${anchor}`;
  return `[\`${label}\`](${url})`;
}

/**
 * Text that cannot break out of a table cell, render as markup, or mention
 * people and issues (a zero-width space after @ and # stops the autolink).
 */
function cell(text) {
  return String(text ?? "")
    .slice(0, 500)
    .replace(/[\r\n]+/g, " ")
    .replace(/[\\`*_{}[\]()+!|<>~]/g, (char) => `\\${char}`)
    .replace(/[@#]/g, (char) => `${char}\u200b`);
}

module.exports = { reportCiResult };
