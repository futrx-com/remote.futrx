// Reports a CI run on its pull request:
//   - `rejected` label while any CI job fails
//   - `architecture violation` label while the architecture report lists
//     problems
//   - `ready to merge` label once every CI job passed and the architecture
//     report lists no problems. clearReadyLabel takes it off when a new run
//     starts, so it never stays on a commit that has not been checked.
//   - one review comment per problem, on its line: what is wrong, why, how to
//     fix it, and the guardrails guideline it breaks. Later runs comment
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

const MARKER = "<!-- architecture-check -->";
// The checks that report, each as <area>.json in the report folder. A path
// belongs to an area by its prefix: its code or its guardrails.
const AREAS = {
  frontend: ["frontend/", ".development/guardrails/frontend/"],
  backend: ["backend/", ".development/guardrails/backend/"],
};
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
      "The frontend or backend architecture check failed. See the bot comments for where.",
  },
  ready: {
    name: "ready to merge",
    color: "0e8a16",
    description:
      "Every CI check passed with no architecture problems. Removed when a new push starts CI.",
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

  // An area without a report (its check never ran, e.g. npm ci failed) is
  // unknown: its comments stay as they are, and the labels only change on
  // what the reports that exist show.
  const { problems, checked } = readReports(reportDir);
  const complete = Object.keys(AREAS).every((area) => checked.has(area));
  for (const area of Object.keys(AREAS)) {
    if (!checked.has(area))
      core.info(`No ${area} architecture report: its check did not run.`);
  }

  await syncLabels(github, core, owner, repo, number, {
    rejected,
    architecture: problems.length > 0 ? true : complete ? false : undefined,
    ready: rejected
      ? false
      : complete && problems.length === 0
        ? true
        : undefined,
  });
  if (checked.size > 0) {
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
        checked,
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
 * Keeps one review comment on the line of each problem the diff shows, and
 * keeps its thread in step with the code:
 *   - a new problem gets a comment (all new ones in one review)
 *   - a problem that is still there keeps its comment open: a thread someone
 *     resolved is reopened with a reply saying why, and a comment marked
 *     fixed whose problem came back is restored
 *   - a problem that is gone has its comment marked fixed and its thread
 *     resolved. A comment GitHub marked outdated is marked moved instead, and
 *     the problem gets a fresh comment on its new line.
 * Only threads the bot started are touched. Returns the problems no line
 * comment holds.
 */
async function syncLineComments(
  github,
  core,
  { owner, repo, number, headSha, problems, checked },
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
      comment.user?.type === "Bot" &&
      comment.body?.startsWith(LINE_MARKER) &&
      checked.has(areaOf(comment.path)),
  );
  const isDone = (comment) => comment.body.includes(" done -->");
  const outdated = (comment) => comment.line == null;
  const current = new Map(
    problems.map((problem) => [problemKey(problem), problem]),
  );

  // The comment that holds each problem still in the code: one on the
  // problem's line that GitHub has not marked outdated, preferring one that
  // is not marked fixed.
  const live = new Map();
  for (const comment of ours) {
    const key = keyOf(comment);
    if (outdated(comment) || !current.has(key)) continue;
    const held = live.get(key);
    if (!held || (isDone(held) && !isDone(comment))) live.set(key, comment);
  }

  // Bring each live comment to the current text. This restores a comment
  // marked fixed whose problem came back, and applies rewording of
  // explain.ts. The commit in links changes on every push, so it is not
  // compared.
  const withoutCommit = (body) => body.replace(/\/blob\/[^/]+\//g, "/blob/-/");
  for (const [key, comment] of live) {
    const body = lineCommentBody(key, current.get(key), blob);
    if (withoutCommit(body) === withoutCommit(comment.body)) continue;
    await github.rest.pulls.updateReviewComment({
      owner,
      repo,
      comment_id: comment.id,
      body,
    });
    core.info(
      isDone(comment)
        ? `Restored line comment ${comment.id}: its problem came back`
        : `Updated the wording of line comment ${comment.id}`,
    );
  }

  const comments = [];
  const unplaced = [];
  for (const [key, problem] of current) {
    if (live.has(key)) continue;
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
      body: `Architecture: ${count} marked on the lines below. Each comment says why and how to fix it.`,
      comments,
    });
    core.info(`Commented on ${comments.length} line(s) of #${number}`);
  }

  const held = new Set([...live.values()].map((comment) => comment.id));
  const closing = ours.filter(
    (comment) => !isDone(comment) && !held.has(comment.id),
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

  // Threads of live comments stay open; every other thread the bot started
  // is resolved (including ones an earlier run could not resolve).
  await syncThreads(github, core, {
    owner,
    repo,
    number,
    shortSha,
    open: [...live.values()],
    resolved: ours.filter((comment) => !held.has(comment.id)),
  });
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
    "<sub>Architecture check. This comment is marked fixed and resolved automatically once the problem is gone; resolved while the problem remains, it is reopened on the next push.</sub>",
  );
  return lines.join("\n");
}

/**
 * Reopens the resolved threads of comments in `open`, with a reply saying the
 * problem is still there, and resolves the open threads of comments in
 * `resolved`. Threads are matched by their first comment. Best effort: a
 * failure is a warning and changes nothing else.
 */
async function syncThreads(
  github,
  core,
  { owner, repo, number, shortSha, open, resolved },
) {
  if (open.length === 0 && resolved.length === 0) return;
  const keepOpen = new Map(open.map((comment) => [comment.node_id, comment]));
  const keepResolved = new Set(resolved.map((comment) => comment.node_id));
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
      const first = thread.comments.nodes[0]?.id;
      if (thread.isResolved && keepOpen.has(first)) {
        await github.graphql(
          `mutation($id: ID!) { unresolveReviewThread(input: { threadId: $id }) { thread { id } } }`,
          { id: thread.id },
        );
        await github.rest.pulls.createReplyForReviewComment({
          owner,
          repo,
          pull_number: number,
          comment_id: keepOpen.get(first).id,
          body: `🔁 **Reopened.** This problem is still here as of ${shortSha}. The thread is resolved automatically once it is fixed.`,
        });
        core.info(`Reopened thread ${thread.id}: its problem is still there`);
      } else if (!thread.isResolved && keepResolved.has(first)) {
        await github.graphql(
          `mutation($id: ID!) { resolveReviewThread(input: { threadId: $id }) { thread { id } } }`,
          { id: thread.id },
        );
        core.info(`Resolved thread ${thread.id}`);
      }
    }
  } catch (error) {
    core.warning(`Could not update the comment threads: ${error.message}`);
  }
}

/** Every area's problems, and which areas reported at all. */
function readReports(reportDir) {
  const problems = [];
  const checked = new Set();
  for (const area of Object.keys(AREAS)) {
    const reportPath = path.join(reportDir, `${area}.json`);
    if (!fs.existsSync(reportPath)) continue;
    const report = JSON.parse(fs.readFileSync(reportPath, "utf8"));
    if (Array.isArray(report?.problems)) problems.push(...report.problems);
    checked.add(area);
  }
  return { problems, checked };
}

/** The area a repository path belongs to, or undefined. */
function areaOf(filePath) {
  return Object.keys(AREAS).find((area) =>
    AREAS[area].some((prefix) => String(filePath ?? "").startsWith(prefix)),
  );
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
    `## ❌ Architecture: ${count} outside the diff`,
    "",
    "Problems on lines this pull request changes each get a comment on their line. " +
      `These ${problems.length === 1 ? "is" : "are"} on lines it does not show, so ${problems.length === 1 ? "it is" : "they are"} listed here. ` +
      "This comment goes away once nothing is left outside the diff.",
    "",
    ...sections,
    ...more,
    "---",
    `<sub>Rules: [Frontend guardrails](${blob}/.development/guardrails/frontend/README.md) · ` +
      `[Backend guardrails](${blob}/.development/guardrails/backend/README.md) · ` +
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
    // Older reports name no guide; they all came from the frontend.
    const guide = /^\.development\/guardrails\/[a-z]+\/README\.md$/.test(
      guardrail.path ?? "",
    )
      ? guardrail.path
      : ".development/guardrails/frontend/README.md";
    const name =
      typeof guardrail.guide === "string"
        ? guardrail.guide
        : "Frontend guardrails";
    lines.push(
      `> ${text(guardrail.quote)}`,
      ">",
      `> — [${text(name)} › ${text(guardrail.section)}](${blob}/${guide}#${guardrail.anchor})`,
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
  const language =
    { ".tsx": "tsx", ".ts": "ts", ".go": "go" }[path.extname(file ?? "")] ?? "";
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

/**
 * Takes `ready to merge` off when CI starts on a new commit; reportCiResult
 * puts it back if that commit passes. prNumber, or headSha and headRepo for
 * fork runs, as for reportCiResult.
 */
async function clearReadyLabel({
  github,
  context,
  core,
  headSha,
  headRepo,
  prNumber,
}) {
  const { owner, repo } = context.repo;
  const number =
    prNumber ?? (await findPullRequest(github, owner, repo, headSha, headRepo));
  if (!number) return;
  try {
    await github.rest.issues.removeLabel({
      owner,
      repo,
      issue_number: number,
      name: LABELS.ready.name,
    });
    core.info(`Removed "${LABELS.ready.name}" from #${number} while CI runs`);
  } catch (error) {
    // 404: the pull request did not have the label.
    if (error.status !== 404) throw error;
  }
}

module.exports = { reportCiResult, clearReadyLabel };
