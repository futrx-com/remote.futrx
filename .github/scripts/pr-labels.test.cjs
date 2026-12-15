const test = require("node:test");
const assert = require("node:assert/strict");
const { refreshReadiness, syncLabels, clear } = require("./pr-labels.cjs");
const { clearReadyLabel, reportCiResult } = require("./ci-report.cjs");

function review(state, oid = "new", login = "reviewer") {
  return { state, commit: { oid }, author: { login, __typename: "User" } };
}

function fixture() {
  const pr = {
    number: 7,
    state: "open",
    mergeable: true,
    draft: false,
    user: { login: "author" },
    head: { sha: "new", ref: "topic", repo: { id: 1, full_name: "fork/repo" } },
    labels: [{ name: "unrelated" }],
  };
  const run = {
    head_repository: { id: 1 },
    head_branch: "topic",
    pull_requests: [],
    conclusion: "success",
  };
  const state = { reviews: [], decision: null, runs: [run] };
  const github = {
    graphql: async (_, { after }) => ({
      repository: {
        pullRequest: {
          headRefOid: pr.head.sha,
          reviewDecision: state.decision,
          latestOpinionatedReviews: {
            nodes: state.reviews.slice(Number(after), Number(after) + 1),
            pageInfo: {
              hasNextPage: Number(after) + 1 < state.reviews.length,
              endCursor: String(Number(after) + 1),
            },
          },
        },
      },
    }),
    rest: {
      pulls: { get: async () => ({ data: structuredClone(pr) }) },
      actions: {
        listWorkflowRuns: async ({ head_sha, workflow_id }) => {
          assert.equal(head_sha, pr.head.sha);
          assert.equal(workflow_id, "ci.yml");
          return { data: { workflow_runs: state.runs } };
        },
      },
      issues: {
        getLabel: async () => {},
        addLabels: async ({ labels }) =>
          pr.labels.push(...labels.map((name) => ({ name }))),
        removeLabel: async ({ name }) => {
          pr.labels = pr.labels.filter((label) => label.name !== name);
        },
      },
    },
  };
  const args = {
    github,
    core: { info() {} },
    context: { repo: { owner: "org", repo: "repo" } },
    number: pr.number,
  };
  const expectLabels = (...expected) =>
    assert.deepEqual(
      pr.labels.map((l) => l.name).sort(),
      ["unrelated", ...expected].sort(),
    );
  return {
    pr,
    state,
    run,
    args,
    expectLabels,
    refresh: async (...expected) => {
      await refreshReadiness(args);
      expectLabels(...expected);
    },
  };
}

test("change requests survive failed revisions, then return to review until reapproved", async () => {
  const { pr, state, run, args, refresh, expectLabels } = fixture();
  await refresh("ready for review");
  state.reviews = [review("APPROVED")];
  await refresh("ready to merge");
  state.reviews = [review("CHANGES_REQUESTED")];
  await refresh("revision requested");
  pr.head.sha = "revision";
  await clearReadyLabel({ ...args, headSha: "revision", prNumber: 7 });
  expectLabels("revision requested");
  run.conclusion = "failure";
  await refresh("revision requested");
  run.conclusion = "success";
  await refresh("ready for review");
  state.reviews.push(review("APPROVED", "revision", "other"));
  await refresh("ready for review");
  state.reviews = [review("APPROVED", "revision")];
  await refresh("ready to merge");
  pr.head.sha = "later";
  await clearReadyLabel({ ...args, headSha: "later", prNumber: 7 });
  expectLabels();
  await refresh("ready for review");
});

test("only current human approvals count, respecting review rules and dismissals", async () => {
  const { state, refresh } = fixture();
  const bot = review("APPROVED");
  bot.author.__typename = "Bot";
  state.reviews = [
    bot,
    review("APPROVED", "new", "author"),
    review("COMMENTED"),
    review("DISMISSED"),
    review("APPROVED", "old"),
  ];
  await refresh("ready for review");
  state.reviews = [review("APPROVED")];
  state.decision = "REVIEW_REQUIRED";
  await refresh("ready for review");
  state.decision = "APPROVED";
  await refresh("ready to merge");
  state.reviews.push(review("CHANGES_REQUESTED", "new", "second"));
  await refresh("revision requested");
  state.reviews.pop();
  await refresh("ready to merge");
});

test("stale, draft, conflicting and unknown PRs cannot be ready to merge", async () => {
  const { pr, state, refresh, args, expectLabels } = fixture();
  state.reviews = [review("APPROVED")];
  await refresh("ready to merge");
  pr.mergeable = false;
  await refresh("merge conflict");
  pr.mergeable = null;
  await refreshReadiness({ ...args, pr });
  expectLabels("merge conflict");
  pr.mergeable = true;
  pr.draft = true;
  await refresh();
  pr.draft = false;
  await refresh("ready to merge");
  await syncLabels(args.github, args.core, args.context.repo, pr, {
    ...clear,
    stale: true,
  });
  state.reviews = [review("CHANGES_REQUESTED")];
  await refresh("stale");
});

test("a missing or pending CI run cannot borrow another PR's success", async () => {
  const { state, run, refresh } = fixture();
  state.runs = [
    { ...run, pull_requests: [{ number: 4 }] },
    { ...run, head_branch: "other" },
  ];
  await refresh();
  state.runs.push({ ...run, conclusion: null }, run);
  await refresh();
  state.runs = [run];
  await refresh("ready for review");
  await refresh("ready for review");
});

test("late CI events cannot overwrite a newer head", async () => {
  const { args, refresh, expectLabels } = fixture();
  await refresh("ready for review");
  const old = { ...args, headSha: "old", prNumber: 7 };
  await clearReadyLabel(old);
  await reportCiResult({ ...old, rejected: true });
  expectLabels("ready for review");
});

test("the fork report requires both architecture reports and respects an active request", async (t) => {
  const fs = require("node:fs");
  const path = require("node:path");
  const reportDir = fs.mkdtempSync(
    path.join(require("node:os").tmpdir(), "pr-labels-"),
  );
  t.after(() => fs.rmSync(reportDir, { recursive: true, force: true }));
  const { args, pr, state, expectLabels } = fixture();
  args.github.rest.pulls.list = () => {};
  args.github.paginate = async (method) =>
    method === args.github.rest.pulls.list ? [pr] : [];
  const report = () =>
    reportCiResult({
      ...args,
      reportDir,
      headSha: "new",
      headRepo: "fork/repo",
      rejected: false,
    });
  fs.writeFileSync(path.join(reportDir, "frontend.json"), '{"problems":[]}');
  await report();
  expectLabels("rejected");
  fs.writeFileSync(path.join(reportDir, "backend.json"), '{"problems":[]}');
  await report();
  expectLabels("ready for review");
  state.reviews = [review("CHANGES_REQUESTED")];
  await report();
  expectLabels("revision requested");
});

test("the conflict scan still removes readiness if reviews are unavailable", async () => {
  const { args, pr, state, refresh, expectLabels } = fixture();
  state.reviews = [review("APPROVED")];
  await refresh("ready to merge");
  pr.mergeable = false;
  args.github.graphql = async () => {
    throw new Error("review lookup failed");
  };
  await assert.rejects(refreshReadiness(args), /review lookup failed/);
  expectLabels("merge conflict");
});
