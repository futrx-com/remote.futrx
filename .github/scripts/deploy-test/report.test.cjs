const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const os = require("node:os");
const { reportDeploy, publishGallery, render } = require("./report.cjs");

function temp(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "report-test-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test("only regular, numbered tour PNGs are uploaded to the run attempt", async (t) => {
  const dir = temp(t);
  fs.mkdirSync(path.join(dir, "desktop"));
  const file = "desktop/01-setup.png";
  fs.writeFileSync(
    path.join(dir, file),
    Buffer.from("89504e470d0a1a0a", "hex"),
  );
  fs.writeFileSync(path.join(dir, "desktop/02-bad.png"), "not an image");
  fs.symlinkSync("01-setup.png", path.join(dir, "desktop/03-link.png"));
  const screens = [
    file,
    "desktop/02-bad.png",
    "desktop/03-link.png",
    "desktop/../report.md",
    "stopped-here.png",
  ].map((file) => ({ title: "Setup", desktop: { file } }));
  const origin = "https://screenshots.remote.futrx.com";
  const core = {
    getIDToken: (audience) => {
      assert.equal(audience, origin);
      return "test-identity";
    },
  };
  const upload = t.mock.method(globalThis, "fetch", async (url, options) => {
    assert.equal(url, origin + "/99/2/desktop/01.png");
    assert.equal(options.method, "PUT");
    assert.equal(options.redirect, "error");
    assert.equal(options.headers.Authorization, "Bearer test-identity");
    return new Response(null, { status: 201 });
  });
  const gallery = await publishGallery({
    dir,
    screens,
    core,
    run: 99,
    attempt: 2,
  });
  assert.equal(upload.mock.callCount(), 1);
  assert.deepEqual([...gallery.keys()], [file]);
  const body = render({
    gallery,
    repo: "test/repo",
    run: { id: 99, head_sha: "abc", conclusion: "success" },
    report: { screens, failures: [] },
  });
  assert.equal(body.match(/<img /g).length, 1);
  assert.ok(body.includes(origin + "/99/2/desktop/01.png"));
});

test("fork reports update only this bot's comment and ignore obsolete commits", async (t) => {
  const dir = temp(t);
  const pr = {
    number: 42,
    state: "open",
    head: { repo: { full_name: "fork/repo" }, sha: "abc", ref: "fix" },
  };
  const run = {
    id: 99,
    event: "pull_request",
    head_repository: pr.head.repo,
    head_sha: "abc",
    head_branch: "fix",
    conclusion: "failure",
  };
  const context = {
    repo: { owner: "org", repo: "repo" },
    payload: { workflow_run: run, repository: { visibility: "public" } },
  };
  const comments = [
    { user: { login: "other" }, id: 1, body: "<!-- deploy-test-report -->" },
    {
      user: { login: "github-actions[bot]" },
      id: 2,
      body: "<!-- architecture-check -->",
    },
  ];
  let edits = 0;
  const github = {
    paginate: (fn) => fn(),
    rest: {
      pulls: { list: () => [pr], get: () => ({ data: pr }) },
      actions: {
        listWorkflowRunArtifacts: () => ({
          data: { artifacts: [{ id: 7, name: "deploy-test" }] },
        }),
      },
      issues: {
        listComments: () => comments,
        createComment: ({ body, issue_number }) => {
          assert.equal(issue_number, 42);
          comments.push({
            user: { login: "github-actions[bot]" },
            body,
            id: 3,
          });
        },
        updateComment: ({ comment_id, body }) => {
          assert.equal(comment_id, 3);
          comments[2].body = body;
          edits++;
        },
      },
    },
  };
  const publish = () => reportDeploy({ github, context, dir });
  await publish();
  assert.match(comments[2].body, /No UI report/);
  fs.writeFileSync(
    path.join(dir, "report.json"),
    JSON.stringify({
      screens: [
        {
          title: "Home",
          desktop: { file: "desktop/05-home.png", problems: [] },
        },
      ],
      failures: ["Stopped at login @reviewer `<img> token=private"],
    }),
  );
  await publish();
  assert.equal(edits, 1);
  assert.match(comments[2].body, /Stopped at login/);
  assert.match(comments[2].body, /actions\/runs\/99\/artifacts\/7/);
  assert.doesNotMatch(comments[2].body, /@reviewer|private|<img/);
  pr.head.sha = "new";
  run.conclusion = "success";
  await publish();
  assert.equal(edits, 1);
  assert.equal(comments.length, 3);
});

test("the PR keeps the failure report and artifact link if uploading fails", async (t) => {
  const dir = temp(t);
  const pr = {
    number: 42,
    state: "open",
    head: { repo: { full_name: "org/repo" }, sha: "abc", ref: "fix" },
  };
  const context = {
    repo: { owner: "org", repo: "repo" },
    runId: 99,
    eventName: "pull_request",
    payload: { pull_request: pr, repository: { visibility: "public" } },
  };
  fs.mkdirSync(path.join(dir, "desktop"));
  const file = "desktop/01-setup.png";
  fs.writeFileSync(
    path.join(dir, file),
    Buffer.from("89504e470d0a1a0a", "hex"),
  );
  fs.writeFileSync(
    path.join(dir, "report.json"),
    JSON.stringify({
      screens: [{ title: "Setup", desktop: { file } }],
      failures: ["Stopped at login"],
    }),
  );
  const core = { getIDToken: () => "test-identity", warning: t.mock.fn() };
  t.mock.method(
    globalThis,
    "fetch",
    async () => new Response(null, { status: 503 }),
  );
  const createComment = t.mock.fn();
  const github = {
    paginate: () => [],
    rest: {
      pulls: { get: () => ({ data: pr }) },
      actions: {
        listWorkflowRunArtifacts: () => ({
          data: { artifacts: [{ id: 7, name: "deploy-test" }] },
        }),
      },
      issues: { createComment },
    },
  };
  await reportDeploy({ github, context, core, dir, result: "failure" });
  assert.match(core.warning.mock.calls[0].arguments[0], /HTTP 503/);
  const { body } = createComment.mock.calls[0].arguments[0];
  assert.match(body, /Deploy test failed/);
  assert.match(body, /Stopped at login/);
  assert.match(body, /artifacts\/7/);
  assert.doesNotMatch(body, /test-identity|<img/);
});
