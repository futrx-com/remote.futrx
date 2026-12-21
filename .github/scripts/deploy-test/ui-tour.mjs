// Drives a freshly installed Remote the way a new administrator would: creates
// the admin account from the one-time setup link, saves and assigns an agent
// account, signs in again from a clean session, creates a project, opens a new
// chat, and screenshots every page at desktop and phone sizes.
//
// Writes PNGs and report.md to OUTPUT_DIR and exits 1 when a step fails, or a
// page throws an uncaught error or shows an alert (how the app reports a
// failed action). API responses of 500 and above are listed in the report
// without failing the run: some features cannot work without a real agent
// account.
//
// Environment:
//   REMOTE_URL             the installation, e.g. https://remote.internal
//   REMOTE_SETUP_URL       the one-time link from `remote setup-token`
//   CONNECT_AGENT_COMMAND  shell command that writes a Kimi login on the server
//                          (connect-placeholder-agent.sh). Without it the tour
//                          stops at "Connect an AI provider".
//   OUTPUT_DIR             where to write screenshots (default: screenshots)
import { execSync } from "node:child_process";
import { randomBytes } from "node:crypto";
import { lookup } from "node:dns/promises";
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { chromium } from "playwright";

const baseURL = requiredEnv("REMOTE_URL").replace(/\/$/, "");
const setupURL = requiredEnv("REMOTE_SETUP_URL");
const connectAgentCommand = process.env.CONNECT_AGENT_COMMAND ?? "";
const outputDir = path.resolve(process.env.OUTPUT_DIR ?? "screenshots");

const admin = {
  email: "admin@example.com",
  password: `tour-${randomBytes(18).toString("base64url")}`,
};
const projectName = "screenshot-tour";

// Creating a project launches its container from the base image.
const PROJECT_READY_TIMEOUT = 10 * 60_000;
const SCREEN_TIMEOUT = 60_000;

const SETTINGS_PAGES = [
  ["appearance", "Appearance"],
  ["notifications", "Notifications"],
  ["harnesses", "Harnesses"],
  ["usage", "Usage"],
  ["users", "Users"],
  ["permissions", "Permissions"],
  ["audit", "Audit log"],
  ["security", "Security"],
  ["applications", "Applications"],
  ["updates", "Updates"],
  ["info", "Server info"],
  ["email", "Email"],
];
const PROJECT_PAGES = [
  ["info", "Info"],
  ["general", "General"],
  ["secrets", "Secrets"],
  ["applications", "Applications"],
  ["sharing", "Sharing"],
];

const VIEWPORTS = {
  desktop: { viewport: { width: 1440, height: 900 } },
  phone: {
    viewport: { width: 390, height: 844 },
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: true,
  },
};

/** One row per screen: its name and, per viewport, the file and problems. */
const screens = new Map();
const failures = [];
/** The page the tour is on, for a screenshot of whatever stopped it. */
let currentPage;

// Probe all three HTTPS origins before opening the one-time setup URL.
// The app and preview have no project yet. An auth redirect or 4xx is fine.
async function checkOrigins(browser, hosts) {
  const page = await browser.newPage();
  try {
    for (const host of hosts) {
      const response = await page.goto(`https://${host}/`, {
        waitUntil: "commit",
      });
      if (!response || response.status() >= 500) {
        throw new Error(`Unable to reach ${host} (HTTP ${response?.status()})`);
      }
      console.log(`Chromium verified HTTPS for ${host}`);
    }
  } finally {
    await page.close();
  }
}

let browser = await chromium.launch();
try {
  if (process.env.GITHUB_ACTIONS && baseURL === "https://remote.internal") {
    const hosts = [
      "remote.internal",
      "app--example.remote.internal",
      "example--5173.dev.remote.internal",
    ];
    try {
      await checkOrigins(browser, hosts);
    } catch (error) {
      if (!error.message.includes("net::ERR_NAME_NOT_RESOLVED")) throw error;
      // Some hosted runners use a DNS proxy. When Chromium's own resolver
      // misses the private zone, require Linux to resolve every name. Keep
      // the original origins, SNI and normal certificate verification.
      console.warn("Retrying Chromium with the host resolver's answers");
      const rules = [];
      for (const host of hosts) {
        const { address } = await lookup(host, { family: 4 });
        rules.push(`MAP ${host} ${address}`);
      }
      await browser.close();
      browser = await chromium.launch({
        args: [`--host-resolver-rules=${rules.join(",")}`],
      });
      await checkOrigins(browser, hosts);
    }
  }
  await run();
} catch (error) {
  failures.push(`Stopped early: ${error.message.split("\n")[0]}`);
  console.error(error);
  await currentPage
    ?.screenshot({ path: path.join(outputDir, "stopped-here.png") })
    .catch(() => {});
} finally {
  await browser.close();
  await writeReport();
}
process.exit(failures.length ? 1 : 0);

async function run() {
  await mkdir(path.join(outputDir, "desktop"), { recursive: true });
  await mkdir(path.join(outputDir, "phone"), { recursive: true });

  // 1. The installer's one-time link opens the admin account form.
  const setup = await newPage("desktop");
  await setup.goto(setupURL);
  await expectText(setup, "Create your admin account");
  await capture(
    setup,
    "desktop",
    "01-create-admin-account",
    "Create admin account",
  );
  await setup.getByLabel("Admin email").fill(admin.email);
  await setup.getByLabel("Password", { exact: true }).fill(admin.password);
  await setup.getByLabel("Confirm password").fill(admin.password);
  await setup.getByRole("button", { name: "Create admin account" }).click();

  // 2. With no agent signed in, the workspace stays behind this screen. The
  //    placeholder Kimi login counts as signed in; saving it as an account
  //    opens the workspace, as saving a real login would.
  await expectText(setup, "Connect an AI provider");
  await capture(
    setup,
    "desktop",
    "02-connect-ai-provider",
    "Connect an AI provider",
  );
  if (connectAgentCommand) {
    console.log("Connecting the placeholder agent login");
    execSync(connectAgentCommand, { stdio: "inherit" });
    await setup.reload();
    const kimi = setup
      .getByText("Kimi authentication", { exact: true })
      .locator(
        'xpath=ancestor::*[.//button[normalize-space()="Add account"]][1]',
      );
    await kimi.getByRole("button", { name: "Add account" }).click();
    await kimi.getByPlaceholder("Personal Pro").fill("Placeholder");
    await capture(
      setup,
      "desktop",
      "03-save-current-login",
      "Save the agent login",
    );
    await kimi.getByRole("button", { name: "Save current login" }).click();
    await newProjectButton(setup).waitFor({ timeout: SCREEN_TIMEOUT });
    // New chats use the user's default agent, Codex, which has no account
    // here. Make Kimi the default, with the request the app itself sends.
    await setup.evaluate(async () => {
      const response = await fetch("/api/me/settings", {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          chat: { provider: "kimi" },
          projectChat: { provider: "kimi" },
        }),
      });
      if (!response.ok) {
        throw new Error(`PATCH /api/me/settings returned ${response.status}`);
      }
    });
  }
  await setup.context().close();

  // 3. A clean session must sign in with the new password.
  const desktop = await newPage("desktop");
  await desktop.goto(baseURL);
  await expectText(desktop, "Sign in to Remote");
  await capture(desktop, "desktop", "04-sign-in", "Sign in");
  await desktop.getByLabel("Admin email").fill(admin.email);
  await desktop.getByLabel("Password", { exact: true }).fill(admin.password);
  await desktop
    .getByRole("button", { name: "Sign in as administrator" })
    .click();
  await newProjectButton(desktop).waitFor({ timeout: SCREEN_TIMEOUT });
  await capture(desktop, "desktop", "05-home", "Home");

  // 4. A saved account runs chats only for the users it is assigned to.
  if (connectAgentCommand) {
    await desktop.goto(`${baseURL}/settings/users`);
    await desktop
      .getByRole("button", { name: `Harness accounts for ${admin.email}` })
      .click();
    await desktop.getByRole("checkbox", { name: "Placeholder" }).check();
    await capture(
      desktop,
      "desktop",
      "06-assign-agent-account",
      "Assign the agent account",
    );
    await desktop.getByRole("button", { name: "Save accounts" }).click();
    await expectText(desktop, "kimi · Placeholder");
    await desktop.goto(baseURL);
  }

  // 5. Create a project from the dialog, and wait for its container.
  await newProjectButton(desktop).click();
  const nameField = desktop.getByPlaceholder("e.g. futrx-web");
  await nameField.waitFor({ timeout: SCREEN_TIMEOUT });
  await nameField.fill(projectName);
  await capture(desktop, "desktop", "07-new-project", "New project dialog");
  await desktop.getByRole("button", { name: "Create project" }).click();
  const project = await waitForProject(desktop);
  await desktop.goto(baseURL);
  await capture(
    desktop,
    "desktop",
    "08-home-with-project",
    "Home with a project",
  );

  // 6. A loose chat's composer: a chat outside any project, which needs no
  //    container. Nothing is sent, so no agent runs.
  try {
    await desktop
      .getByRole("button", { name: "Loose chat", exact: true })
      .first()
      .click();
    const composer = await desktop
      .locator("textarea")
      .first()
      .waitFor({ timeout: 20_000 })
      .then(() => true)
      .catch(() => false);
    if (!composer) {
      desktop.problems.push({
        fatal: true,
        text: "The new chat shows no message box",
      });
    }
    await desktop
      .getByText("Loading agents…")
      .waitFor({ state: "hidden", timeout: 30_000 })
      .catch(() =>
        desktop.problems.push({
          fatal: false,
          text: "The agent picker was still loading after 30 seconds",
        }),
      );
    await capture(desktop, "desktop", "09-new-chat", "New chat");
  } catch (error) {
    record("09-new-chat", "New chat", "desktop", null, [
      {
        fatal: true,
        text: `Could not open a new chat: ${error.message.split("\n")[0]}`,
      },
    ]);
  }

  const pages = [
    ...SETTINGS_PAGES.map(([slug, title], index) => ({
      name: `${String(10 + index).padStart(2, "0")}-settings-${slug}`,
      title: `Settings: ${title}`,
      url: `/settings/${slug}`,
    })),
    ...(project
      ? PROJECT_PAGES.map(([slug, title], index) => ({
          name: `${String(30 + index).padStart(2, "0")}-project-${slug}`,
          title: `Project: ${title}`,
          url: `/projects/${project.id}/settings/${slug}`,
        }))
      : []),
  ];

  for (const page of pages) {
    await visit(desktop, "desktop", page);
  }

  // 7. The same pages at phone size, signed in with the same session.
  const phone = await newPage("phone", await desktop.context().storageState());
  await visit(phone, "phone", { name: "05-home", title: "Home", url: "/" });
  for (const page of pages) {
    await visit(phone, "phone", page);
  }
}

/** A page in a fresh browser context; problems are recorded per screen. */
async function newPage(viewport, storageState) {
  const context = await browser.newContext({
    ...VIEWPORTS[viewport],
    locale: "en-US",
    timezoneId: "UTC",
    storageState,
  });
  const page = await context.newPage();
  currentPage = page;
  page.problems = [];
  page.on("pageerror", (error) =>
    page.problems.push({
      fatal: true,
      text: `Uncaught error: ${error.message}`,
    }),
  );
  // The app reports failed actions with alert(). Playwright would dismiss it
  // unseen.
  page.on("dialog", (dialog) => {
    if (dialog.type() === "alert") {
      page.problems.push({ fatal: true, text: `Alert: ${dialog.message()}` });
    }
    dialog.dismiss().catch(() => {});
  });
  page.on("response", (response) => {
    const url = new URL(response.url());
    if (response.status() >= 500 && url.pathname.startsWith("/api/")) {
      page.problems.push({
        fatal: false,
        text: `${response.request().method()} ${url.pathname} returned ${response.status()}`,
      });
    }
  });
  return page;
}

function newProjectButton(page) {
  return page.getByRole("button", { name: "New project" }).first();
}

async function expectText(page, text) {
  await page
    .getByText(text, { exact: true })
    .first()
    .waitFor({ timeout: SCREEN_TIMEOUT });
}

/** Polls the project list until the new project's container is running. */
async function waitForProject(page) {
  const deadline = Date.now() + PROJECT_READY_TIMEOUT;
  let project;
  while (Date.now() < deadline) {
    const response = await page.request.get(`${baseURL}/api/projects`);
    if (response.ok()) {
      project = (await response.json()).find(
        (item) => item.name === projectName,
      );
    }
    if (project?.status === "running") return project;
    if (project?.status === "error") {
      failures.push(
        `Project container failed: ${project.errorMsg || "status error"}`,
      );
      return project;
    }
    await page.waitForTimeout(5_000);
  }
  failures.push(
    project
      ? `Project container still "${project.status}" after ${PROJECT_READY_TIMEOUT / 60_000} minutes`
      : "The new project never appeared in /api/projects",
  );
  return project;
}

async function visit(page, viewport, { name, title, url }) {
  try {
    await page.goto(`${baseURL}${url}`);
    await capture(page, viewport, name, title);
  } catch (error) {
    record(name, title, viewport, null, [
      {
        fatal: true,
        text: `Could not open ${url}: ${error.message.split("\n")[0]}`,
      },
    ]);
  }
}

/** Waits for the screen to settle, then saves it with its problems. */
async function capture(page, viewport, name, title) {
  await page
    .waitForLoadState("networkidle", { timeout: 15_000 })
    .catch(() => {});
  await page.waitForTimeout(750);
  const file = path.join(viewport, `${name}.png`);
  await page.screenshot({ path: path.join(outputDir, file) });
  record(name, title, viewport, file, page.problems.splice(0));
}

function record(name, title, viewport, file, problems) {
  const screen = screens.get(name) ?? { title, desktop: null, phone: null };
  screen[viewport] = { file, problems };
  screens.set(name, screen);
  for (const problem of problems) {
    if (problem.fatal) failures.push(`${title} (${viewport}): ${problem.text}`);
  }
  const status = problems.some((problem) => problem.fatal) ? "FAIL" : "ok";
  console.log(`${status.padEnd(4)} ${viewport.padEnd(7)} ${title}`);
}

async function writeReport() {
  const cell = (shot) => {
    if (!shot) return "—";
    if (!shot.file) return "❌";
    return shot.problems.some((problem) => problem.fatal) ? "❌" : "✅";
  };
  const lines = [
    "## Deploy test: screenshots",
    "",
    failures.length
      ? `**${failures.length} problem(s) failed the run.**`
      : "Every step and page passed.",
    "",
    "| Screen | Desktop | Phone | Notes |",
    "| --- | :---: | :---: | --- |",
  ];
  for (const screen of [...screens.values()]) {
    const notes = [
      ...(screen.desktop?.problems ?? []),
      ...(screen.phone?.problems ?? []),
    ]
      .map((problem) => problem.text.replaceAll("|", "\\|"))
      .filter((text, index, all) => all.indexOf(text) === index);
    lines.push(
      `| ${screen.title} | ${cell(screen.desktop)} | ${cell(screen.phone)} | ${notes.join("<br>")} |`,
    );
  }
  if (failures.length) {
    lines.push(
      "",
      "### Failures",
      "",
      ...failures.map((failure) => `- ${failure}`),
    );
  }
  lines.push(
    "",
    "The screenshots are in the run's `deploy-test` artifact.",
    "",
  );
  await mkdir(outputDir, { recursive: true });
  await writeFile(path.join(outputDir, "report.md"), lines.join("\n"));
  // The PR reporter treats the test output as data, including on forks.
  await writeFile(
    path.join(outputDir, "report.json"),
    JSON.stringify({ screens: [...screens.values()], failures }),
  );
}

function requiredEnv(name) {
  const value = process.env[name];
  if (!value) {
    console.error(`${name} is required`);
    process.exit(2);
  }
  return value;
}
