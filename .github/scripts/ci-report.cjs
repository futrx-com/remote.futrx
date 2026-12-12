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
// Put after @ and # in report text so they cannot mention or autolink.
const ZERO_WIDTH_SPACE = String.fromCodePoint(0x200b);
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
  const blob = `https://github.com/${owner}/${repo}/blob/${headSha}`;
  const count =
    problems.length === 1 ? "1 problem" : `${problems.length} problems`;
  const places =
    problems.length === 1 ? "1 place" : `${problems.length} places`;
  const files = new Set(
    problems.map((problem) => problem.file).filter(Boolean),
  );
  const sections = problems
    .slice(0, MAX_ROWS)
    .map((problem, index) => section(problem, index + 1, blob));
  const more =
    problems.length > MAX_ROWS
      ? [
          `…and ${problems.length - MAX_ROWS} more. The job log lists them all.`,
          "",
        ]
      : [];
  return [
    MARKER,
    `## ❌ Frontend architecture: ${count} to fix`,
    "",
    `This pull request breaks the frontend's layer rules in ${places}` +
      (files.size > 1 ? ` across ${files.size} files` : "") +
      ". The rule of thumb: UI components use hooks, hooks use services and state, and services use transport. " +
      "Each problem links to its line. Lines this pull request changes are also marked in **Files changed**.",
    "",
    ...sections,
    ...more,
    "---",
    `<sub>Rules: [\`frontend/GUARDRAILS.md\`](${blob}/frontend/GUARDRAILS.md) · ` +
      "Reproduce: `npm run check:architecture` in `frontend/` · " +
      `Checked ${shortSha}, updated on every push.</sub>`,
  ].join("\n");
}

/** One problem: what is wrong, where (with the code), why, and the fix. */
function section(problem, number, blob) {
  const lines = [`### ${number}. ${text(problem.title || problem.rule)}`, ""];
  const location = where(problem, blob);
  if (location) lines.push(location, "");
  if (typeof problem.code === "string" && problem.code) {
    lines.push(...codeBlock(problem.code, problem.file), "");
  }
  if (problem.why) lines.push(text(problem.why), "");
  if (problem.fix) lines.push(`**How to fix:** ${text(problem.fix)}`, "");
  return lines.join("\n");
}

/** "[`path/File.tsx`, line 7](link)", or the path when it is a whole file. */
function where({ file, line }, blob) {
  if (typeof file !== "string" || !/^[\w@+./-]+$/.test(file)) return "";
  if (Number.isInteger(line)) {
    return `[\`${file}\`, line ${line}](${blob}/${file}#L${line})`;
  }
  return `[\`${file}\`](${blob}/${file}) (whole file)`;
}

/** A fenced code block that the code cannot close early. */
function codeBlock(code, file) {
  const clean = String(code)
    .slice(0, 200)
    .replace(/[\r\n]+/g, " ");
  const longestRun = Math.max(
    0,
    ...(clean.match(/`+/g) ?? []).map((run) => run.length),
  );
  const fence = "`".repeat(Math.max(3, longestRun + 1));
  const language = /\.tsx$/.test(file ?? "") ? "tsx" : "ts";
  return [`${fence}${language}`, clean, fence];
}

/**
 * Report text as Markdown that keeps `code spans` but cannot add links,
 * images, HTML or headings, or mention people and issues (a zero-width space
 * after @ and # stops the autolink).
 */
function text(value) {
  return String(value ?? "")
    .slice(0, 500)
    .replace(/[\r\n]+/g, " ")
    .split(/(`[^`]+`)/)
    .map((part, index) =>
      index % 2 === 1
        ? part
        : part
            .replace(/[\\*_[\]|<>~]/g, (char) => `\\${char}`)
            .replace(/[@#]/g, (char) => `${char}${ZERO_WIDTH_SPACE}`),
    )
    .join("");
}

module.exports = { reportCiResult };
