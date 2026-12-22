const test = require("node:test");
const assert = require("node:assert/strict");
const fs = require("node:fs");
const path = require("node:path");
const os = require("node:os");
const { reportDeploy, publishGallery, render } = require("./report.cjs");
const { crc32, deflateSync } = require("node:zlib");
const { screenshot } = require("./screenshot.cjs");

function png(width = 1440, height = 900, extra = 0) {
  function chunk(name, body) {
    const buf = Buffer.alloc(body.length + 12);
    buf.writeUInt32BE(body.length);
    buf.write(name, 4);
    body.copy(buf, 8);
    buf.writeUInt32BE(crc32(buf.subarray(4, -4)), buf.length - 4);
    return buf;
  }
  const header = Buffer.alloc(13);
  header.writeUInt32BE(width);
  header.writeUInt32BE(height, 4);
  header.set([8, 2], 8);
  const bytes = Buffer.alloc((width * 3 + 1) * height + extra);
  return Buffer.concat([
    Buffer.from("89504e470d0a1a0a", "hex"),
    chunk("IHDR", header),
    chunk("IDAT", deflateSync(bytes)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

test("validate viewport and bounded PNG data before uploading", () => {
  const valid = png();
  assert.deepEqual(screenshot(valid, "desktop"), valid);
  assert.ok(screenshot(png(780, 1688), "phone"));
  assert.equal(screenshot(valid, "phone"), undefined);
  assert.equal(screenshot(valid.subarray(0, 40), "desktop"), undefined);
  assert.equal(
    screenshot(Buffer.concat([valid, Buffer.from("trailer")]), "desktop"),
    undefined,
  );
  assert.equal(screenshot(png(1440, 900, 1), "desktop"), undefined);
  valid[44] ^= 1;
  assert.equal(screenshot(valid, "desktop"), undefined);
});

function temp(t) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), "report-test-"));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test("only regular, numbered tour PNGs are uploaded to the run attempt", async (t) => {
  const dir = temp(t);
  fs.mkdirSync(path.join(dir, "desktop"));
  const file = "desktop/01-setup.png";
  fs.writeFileSync(path.join(dir, file), png());
  fs.writeFileSync(path.join(dir, "desktop/01-duplicate.png"), png());
  fs.writeFileSync(path.join(dir, "desktop/02-bad.png"), "not an image");
  fs.symlinkSync("01-setup.png", path.join(dir, "desktop/03-link.png"));
  const screens = [
    file,
    "desktop/01-duplicate.png",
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
    base: { ref: "qa" },
    head: { repo: { full_name: "fork/repo" }, sha: "abc", ref: "fix" },
  };
  const run = {
    id: 99,
    path: ".github/workflows/deploy-test.yml",
    event: "pull_request",
    head_repository: pr.head.repo,
    head_sha: "abc",
    head_branch: "fix",
    conclusion: "failure",
  };
  const context = {
    repo: { owner: "futrx-com", repo: "remote.futrx" },
    runId: 123,
    eventName: "workflow_run",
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
  const upload = t.mock.method(
    globalThis,
    "fetch",
    async () => new Response(null, { status: 201 }),
  );
  const core = {
    getIDToken: t.mock.fn(() => "test-identity"),
    warning: assert.fail,
  };
  const publish = () =>
    reportDeploy({ github, context, core, dir, attempt: "2" });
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
  fs.mkdirSync(path.join(dir, "desktop"));
  fs.writeFileSync(path.join(dir, "desktop/05-home.png"), png());
  run.path = ".github/workflows/other.yml";
  await publish();
  run.path = ".github/workflows/deploy-test.yml";
  pr.base.ref = "main";
  await publish();
  pr.base.ref = "qa";
  context.repo.owner = "other";
  await publish();
  context.repo.owner = "futrx-com";
  context.payload.repository.visibility = "private";
  await publish();
  context.payload.repository.visibility = "public";
  assert.equal(core.getIDToken.mock.callCount(), 0);
  const priorEdits = edits;
  await publish();
  assert.equal(edits, priorEdits + 1);
  assert.equal(upload.mock.callCount(), 1);
  const url = "https://screenshots.remote.futrx.com/123/2/desktop/05.png";
  assert.equal(upload.mock.calls[0].arguments[0], url);
  assert.ok(comments[2].body.includes('src="' + url + '"'));
  assert.match(comments[2].body, /actions\/runs\/99\/artifacts\/7/);
  github.rest.pulls.get = () => ({ data: { ...pr, base: { ref: "main" } } });
  run.conclusion = "success";
  await publish();
  assert.equal(edits, priorEdits + 1);
  assert.equal(upload.mock.callCount(), 2);
  pr.head.sha = "new";
  await publish();
  assert.equal(edits, priorEdits + 1);
  assert.equal(upload.mock.callCount(), 2);
  assert.equal(comments.length, 3);
});

test("same-repo PRs publish inline and retain the report if uploading fails", async (t) => {
  const dir = temp(t);
  const pr = {
    number: 42,
    state: "open",
    base: { ref: "qa" },
    head: {
      repo: { full_name: "futrx-com/remote.futrx" },
      sha: "abc",
      ref: "fix",
    },
  };
  const context = {
    repo: { owner: "futrx-com", repo: "remote.futrx" },
    runId: 99,
    eventName: "pull_request",
    payload: { pull_request: pr, repository: { visibility: "public" } },
  };
  fs.mkdirSync(path.join(dir, "desktop"));
  const file = "desktop/01-setup.png";
  fs.writeFileSync(path.join(dir, file), png());
  fs.writeFileSync(
    path.join(dir, "report.json"),
    JSON.stringify({
      screens: [{ title: "Setup", desktop: { file } }],
      failures: ["Stopped at login"],
    }),
  );
  const core = {
    getIDToken: t.mock.fn(() => "test-identity"),
    warning: t.mock.fn(),
  };
  const upload = t.mock.method(
    globalThis,
    "fetch",
    async () => new Response(null, { status: 201 }),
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
  const publish = () =>
    reportDeploy({
      github,
      context,
      core,
      dir,
      result: "failure",
      attempt: "1",
    });
  await publish();
  assert.match(
    createComment.mock.calls[0].arguments[0].body,
    /src="https:\/\/screenshots\.remote\.futrx\.com\/99\/1\/desktop\/01\.png"/,
  );
  upload.mock.mockImplementation(
    async () => new Response(null, { status: 503 }),
  );
  await publish();
  assert.match(core.warning.mock.calls[0].arguments[0], /HTTP 503/);
  const { body } = createComment.mock.calls[1].arguments[0];
  assert.match(body, /Deploy test failed/);
  assert.match(body, /Stopped at login/);
  assert.match(body, /artifacts\/7/);
  assert.doesNotMatch(body, /test-identity|<img/);
  pr.head.repo.full_name = "fork/repo";
  await publish();
  assert.equal(core.getIDToken.mock.callCount(), 2);
});
