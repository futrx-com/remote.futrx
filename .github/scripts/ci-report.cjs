// Reports a CI run on its pull request:
//   - `rejected` label while any CI job fails
//   - `architecture violation` label while the architecture report lists
//     problems
//   - one review comment per problem, on its line: what is wrong, why, how to
//     fix it, and the GUARDRAILS.md guideline it breaks. Later runs comment
//     only on new problems, and mark the comments of fixed problems as fixed
//     and resolve their threads.
//   - only for problems no line comment can hold (outside the diff, or with no
//     file), one comment listing them, deleted once there are none.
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
const crypto = require("node:crypto");
const fs = require("node:fs");
const path = require("node:path");

const MARKER = "<!-- frontend-architecture-check -->";
// Starts every line comment, followed by the problem's key and " -->", or
// " done -->" once the problem is fixed or the comment was replaced.
const LINE_MARKER = "<!-- architecture-problem:";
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
    // If the line comments fail (for example when a newer push changed the
    // diff mid-run), every problem goes in the comment instead.
    let unplaced = problems;
    try {
      unplaced = await syncLineComments(github, core, {
        owner,
        repo,
        number,
        headSha,
        problems,
      });
    } catch (error) {
      core.warning(`Could not update the line comments: ${error.message}`);
    }
    await postUnplacedComment(github, core, {
      owner,
      repo,
      number,
      headSha,
      problems: unplaced,
    });
  }
}

/**
 * Keeps one review comment on the line of each problem the diff shows:
 * posts comments for new problems in one review, and closes the comments of
 * problems that are gone (or that GitHub marked outdated, which get a fresh
 * comment on the new line). Returns the problems no line comment holds.
 */
async function syncLineComments(
  github,
  core,
  { owner, repo, number, headSha, problems },
) {
  const shortSha = String(headSha).slice(0, 7);
  const blob = `https://github.com/${owner}/${repo}/blob/${headSha}`;
  const diff = await commentableLines(github, owner, repo, number);
  const ours = (
    await github.paginate(github.rest.pulls.listReviewComments, {
      owner,
      repo,
      pull_number: number,
      per_page: 100,
    })
  ).filter(
    (comment) =>
      comment.user?.type === "Bot" && comment.body?.startsWith(LINE_MARKER),
  );
  const open = ours.filter((comment) => !comment.body.includes(" done -->"));
  const current = new Map(
    problems.map((problem) => [problemKey(problem), problem]),
  );
  const outdated = (comment) => comment.line == null;
  const covered = new Set(
    open.filter((comment) => !outdated(comment)).map(keyOf),
  );

  // Open comments whose explanation has changed since they were posted (for
  // example after explain.ts was reworded) are edited to the current text.
  // The commit in links changes on every push, so it is not compared.
  const withoutCommit = (body) => body.replace(/\/blob\/[^/]+\//g, "/blob/-/");
  for (const comment of open) {
    const key = keyOf(comment);
    if (outdated(comment) || !current.has(key)) continue;
    const body = lineCommentBody(key, current.get(key), blob);
    if (withoutCommit(body) === withoutCommit(comment.body)) continue;
    await github.rest.pulls.updateReviewComment({
      owner,
      repo,
      comment_id: comment.id,
      body,
    });
    core.info(`Updated the wording of line comment ${comment.id}`);
  }

  const comments = [];
  const unplaced = [];
  for (const [key, problem] of current) {
    if (covered.has(key)) continue;
    const line = problem.line ?? 1;
    if (
      typeof problem.file !== "string" ||
      !diff.get(problem.file)?.has(line)
    ) {
      unplaced.push(problem);
      continue;
    }
    comments.push({
      path: problem.file,
      line,
      side: "RIGHT",
      body: lineCommentBody(key, problem, blob),
    });
  }
  if (comments.length > 0) {
    const count =
      comments.length === 1 ? "1 problem" : `${comments.length} problems`;
    await github.rest.pulls.createReview({
      owner,
      repo,
      pull_number: number,
      commit_id: headSha,
      event: "COMMENT",
      body: `Frontend architecture: ${count} marked on the lines below. Each comment says why and how to fix it.`,
      comments,
    });
    core.info(`Commented on ${comments.length} line(s) of #${number}`);
  }

  const closing = open.filter(
    (comment) => !current.has(keyOf(comment)) || outdated(comment),
  );
  for (const comment of closing) {
    const key = keyOf(comment);
    const note = current.has(key)
      ? "↪️ **Moved.** The code changed here; a newer comment marks this problem's current line."
      : `✅ **Fixed as of ${shortSha}.**`;
    await github.rest.pulls.updateReviewComment({
      owner,
      repo,
      comment_id: comment.id,
      body: comment.body.replace(
        `${LINE_MARKER}${key} -->`,
        `${LINE_MARKER}${key} done -->\n${note}\n`,
      ),
    });
  }
  if (closing.length > 0) {
    core.info(`Closed ${closing.length} line comment(s) on #${number}`);
  }
  // Resolve the thread of every comment marked fixed or moved, including
  // ones an earlier run could not resolve.
  const done = [
    ...ours.filter((comment) => comment.body.includes(" done -->")),
    ...closing,
  ];
  if (done.length > 0) {
    await resolveThreads(
      github,
      core,
      owner,
      repo,
      number,
      new Set(done.map((comment) => comment.node_id)),
    );
  }
  return unplaced;
}

/** Identifies a problem across pushes: its file, rule and code, not its line. */
function problemKey(problem) {
  return crypto
    .createHash("sha1")
    .update([problem.file, problem.rule, problem.code ?? ""].join("\n"))
    .digest("hex")
    .slice(0, 12);
}

function keyOf(comment) {
  return /^<!-- architecture-problem:(\w+)/.exec(comment.body)?.[1];
}

/** The new-side lines of each file that the diff shows (review comments must be on one). */
async function commentableLines(github, owner, repo, number) {
  const files = await github.paginate(github.rest.pulls.listFiles, {
    owner,
    repo,
    pull_number: number,
    per_page: 100,
  });
  const lines = new Map();
  for (const file of files) {
    if (!file.patch) continue;
    const shown = new Set();
    let line = 0;
    for (const row of file.patch.split("\n")) {
      const hunk = /^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(row);
      if (hunk) {
        line = Number(hunk[1]);
        continue;
      }
      // Removed lines and "\ No newline at end of file" have no new-side line.
      if (row.startsWith("-") || row.startsWith("\\")) continue;
      shown.add(line);
      line += 1;
    }
    lines.set(file.filename, shown);
  }
  return lines;
}

function lineCommentBody(key, problem, blob) {
  const lines = [
    `${LINE_MARKER}${key} -->`,
    `**❌ ${text(problem.title || problem.rule)}**`,
    "",
    ...explanation(problem, blob),
  ];
  lines.push(
    "<sub>Frontend architecture check. This comment is marked fixed and resolved automatically once the problem is gone.</sub>",
  );
  return lines.join("\n");
}

/** Best effort: a failure here leaves the threads open but changes nothing else. */
async function resolveThreads(github, core, owner, repo, number, commentIds) {
  try {
    const { repository } = await github.graphql(
      `query($owner: String!, $repo: String!, $number: Int!) {
        repository(owner: $owner, name: $repo) {
          pullRequest(number: $number) {
            reviewThreads(first: 100) {
              nodes { id isResolved comments(first: 1) { nodes { id } } }
            }
          }
        }
      }`,
      { owner, repo, number },
    );
    for (const thread of repository.pullRequest.reviewThreads.nodes) {
      if (thread.isResolved) continue;
      if (!commentIds.has(thread.comments.nodes[0]?.id)) continue;
      await github.graphql(
        `mutation($id: ID!) { resolveReviewThread(input: { threadId: $id }) { thread { id } } }`,
        { id: thread.id },
      );
      core.info(`Resolved thread ${thread.id}`);
    }
  } catch (error) {
    core.warning(`Could not resolve fixed comment threads: ${error.message}`);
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

/**
 * Lists the problems no line comment can hold in one comment, kept up to date,
 * and deletes it once there are none (every problem then has its own line
 * comment, or is fixed).
 */
async function postUnplacedComment(
  github,
  core,
  { owner, repo, number, headSha, problems },
) {
  const existing = await findComment(github, owner, repo, number);
  if (problems.length === 0) {
    if (existing) {
      await github.rest.issues.deleteComment({
        owner,
        repo,
        comment_id: existing.id,
      });
      core.info(`Deleted ${existing.html_url}: nothing left outside the diff.`);
    }
    return;
  }

  const shortSha = String(headSha).slice(0, 7);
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
    `## ❌ Frontend architecture: ${count} outside the diff`,
    "",
    "Problems on lines this pull request changes each get a comment on their line. " +
      `These ${problems.length === 1 ? "is" : "are"} on lines it does not show, so ${problems.length === 1 ? "it is" : "they are"} listed here. ` +
      "This comment goes away once nothing is left outside the diff.",
    "",
    ...sections,
    ...more,
    "---",
    `<sub>Rules: [\`frontend/GUARDRAILS.md\`](${blob}/frontend/GUARDRAILS.md) · ` +
      "Reproduce: `npm run check:architecture` in `frontend/` · " +
      `Checked ${shortSha}, updated on every push.</sub>`,
  ].join("\n");
}

/** One problem: what is wrong, where (with the code), and its explanation. */
function section(problem, number, blob) {
  const lines = [`### ${number}. ${text(problem.title || problem.rule)}`, ""];
  const location = where(problem, blob);
  if (location) lines.push(location, "");
  if (typeof problem.code === "string" && problem.code) {
    lines.push(...codeBlock(problem.code, problem.file), "");
  }
  lines.push(...explanation(problem, blob));
  return lines.join("\n");
}

/** Why, how to fix, and the guideline it breaks, quoted and linked. */
function explanation(problem, blob) {
  const lines = [];
  if (problem.why) lines.push(text(problem.why), "");
  if (problem.fix) lines.push(`**How to fix:** ${text(problem.fix)}`, "");
  const guardrail = problem.guardrail;
  if (
    typeof guardrail?.quote === "string" &&
    typeof guardrail.section === "string" &&
    /^[\w-]+$/.test(guardrail.anchor ?? "")
  ) {
    lines.push(
      `> ${text(guardrail.quote)}`,
      ">",
      `> — [Frontend guardrails › ${text(guardrail.section)}](${blob}/frontend/GUARDRAILS.md#${guardrail.anchor})`,
      "",
    );
  }
  return lines;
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
