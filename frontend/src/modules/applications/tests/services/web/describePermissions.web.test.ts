import assert from "node:assert/strict";
import { test } from "vitest";
import type { AppApplication } from "@/modules/applications/models/application.ts";
import { describePermissions } from "@/modules/applications/services/web/applicationPresentation.web.ts";

const app = (permissions?: AppApplication["permissions"]) =>
  ({ id: "notes", name: "Notes", permissions }) as AppApplication;

test("nothing is listed when the application declares no permissions", () => {
  assert.deepEqual(describePermissions(app()), []);
  assert.deepEqual(describePermissions(app([])), []);
  assert.deepEqual(describePermissions(undefined), []);
});

test("declared permissions list description, scope label and registered key", () => {
  const rows = describePermissions(
    app([
      { action: "publish", description: "Publish notes", scope: "project" },
      { action: "audit", description: "Read audit", scope: "platform" },
    ]),
  );
  assert.deepEqual(rows, [
    {
      key: "app.notes.publish",
      description: "Publish notes",
      scopeLabel: "Project",
      note: undefined,
    },
    {
      key: "app.notes.audit",
      description: "Read audit",
      scopeLabel: "Server-wide",
      note: undefined,
    },
  ]);
});

test("reserved project-use and platform-use carry the required-to-open note", () => {
  const rows = describePermissions(
    app([
      { action: "project-use", description: "Use", scope: "project" },
      {
        action: "platform-use",
        description: "Use on server",
        scope: "platform",
      },
    ]),
  );
  assert.deepEqual(
    rows.map((row) => row.note),
    ["Required to open this application", "Required to open this application"],
  );
});

test("a bare use or host-use is an ordinary action without the note", () => {
  const rows = describePermissions(
    app([
      { action: "use", description: "Use", scope: "project" },
      { action: "host-use", description: "Use on server", scope: "platform" },
    ]),
  );
  assert.deepEqual(
    rows.map((row) => row.note),
    [undefined, undefined],
  );
});
