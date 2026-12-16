import assert from "node:assert/strict";
import { test } from "vitest";
import type { RbacDefinition } from "@/modules/permissions/models/web/rbac.web.ts";
import { permissionFormService } from "@/modules/permissions/services/web/permissionFormService.web.ts";
import { permissionBranchService } from "@/modules/permissions/services/web/permissionBranchService.web.ts";

const def = (key: string, delegable: boolean): RbacDefinition => ({
  key,
  description: "d",
  scopes: ["platform"],
  baseline: "none",
  delegable,
});
const definitions = [
  def("projects.access.manage", true),
  def("projects.access.view", true),
  def("projects.files.read", true),
  def("permissions.roles.manage", false),
  def("permissions.assignments.manage", false),
];

test("branches group by context then resource and hide ungrantable permissions", () => {
  const branches = permissionBranchService.buildBranches(
    definitions,
    [],
    [],
    false,
  );
  assert.deepEqual(
    branches.map((branch) => branch.id),
    ["projects"],
  );
  assert.deepEqual(
    branches[0].categories.map((category) => category.name),
    ["access", "files"],
  );
  assert.equal(branches[0].total, 3);
});

test("an ungrantable permission the role already holds stays visible but locked", () => {
  const saved = [
    { permission: "permissions.roles.manage", effect: "allow" as const },
  ];
  const branches = permissionBranchService.buildBranches(
    definitions,
    saved,
    saved,
    false,
  );
  const entry = branches.find((branch) => branch.id === "permissions")
    ?.categories[0].entries[0];
  assert.equal(entry?.editable, false);
  assert.equal(entry?.state, "allow");
});

test("states, customization counts and bulk updates", () => {
  const rules = permissionBranchService.withState(
    [],
    "projects.access.manage",
    "allow",
  );
  const [branch] = permissionBranchService.buildBranches(
    definitions,
    rules,
    [],
    false,
  );
  assert.deepEqual(
    [branch.allowed, branch.denied, branch.customized],
    [1, 0, 1],
  );
  const denied = permissionBranchService.withBranchState(rules, branch, "deny");
  assert.equal(denied.length, 3);
  assert.equal(
    permissionBranchService.withBranchState(denied, branch, "inherit").length,
    0,
  );
});

test("role validation refuses to add a permission the editor cannot grant", () => {
  const draft = {
    name: "r",
    description: "",
    rules: [
      { permission: "permissions.roles.manage", effect: "allow" as const },
    ],
  };
  assert.deepEqual(permissionFormService.validateRole(draft, [], definitions), {
    ok: false,
    message: "permissions.roles.manage cannot be granted from here.",
  });
  const existing = {
    id: "r1",
    name: "x",
    description: "",
    createdBy: "",
    createdAt: 0,
    updatedAt: 0,
    rules: draft.rules,
  };
  assert.equal(
    permissionFormService.validateRole(draft, [existing], definitions, "r1").ok,
    true,
  );
});

test("administrators can grant every permission", () => {
  const branches = permissionBranchService.buildBranches(
    definitions,
    [],
    [],
    true,
  );
  assert.deepEqual(
    branches.map((branch) => branch.id),
    ["projects", "permissions"],
  );
  const draft = {
    name: "r",
    description: "",
    rules: [
      { permission: "permissions.roles.manage", effect: "allow" as const },
    ],
  };
  assert.equal(
    permissionFormService.validateRole(draft, [], definitions, undefined, true)
      .ok,
    true,
  );
});

test("permissions registered later (e.g. by a plugin) appear without code changes", () => {
  const plugin = [
    {
      ...def("billing.invoices.export", true),
      baseline: "future-baseline" as never,
    },
    def("billing.invoices.void.force", true),
    def("billing", true),
  ];
  const [branch] = permissionBranchService.buildBranches(plugin, [], [], false);
  assert.equal(branch.id, "billing");
  assert.deepEqual(branch.categories.map((category) => category.name).sort(), [
    "general",
    "invoices",
    "invoices.void",
  ]);
  assert.equal(
    permissionBranchService.baselineLabel("future-baseline"),
    "future-baseline",
  );
  assert.equal(
    permissionBranchService.baselineLabel("none"),
    "no default access",
  );
});

test("application permissions group under the Applications branch by application id", () => {
  const branches = permissionBranchService.buildBranches(
    [def("app.notes.project-use", true), def("app.notes.publish", true)],
    [],
    [],
    false,
  );
  assert.equal(branches[0].id, "app");
  assert.equal(permissionBranchService.branchLabel("app"), "Applications");
  assert.equal(permissionBranchService.branchLabel("projects"), "projects");
  assert.deepEqual(
    branches[0].categories.map((category) => category.name),
    ["notes"],
  );
});

test("only app keys without a definition are inert", () => {
  const defs = [
    def("app.notes.project-use", true),
    def("projects.files.read", true),
  ];
  assert.equal(
    permissionBranchService.isInert(defs, "app.gone.project-use"),
    true,
  );
  assert.equal(
    permissionBranchService.isInert(defs, "app.notes.project-use"),
    false,
  );
  assert.equal(permissionBranchService.isInert(defs, "other.gone.use"), false);
  assert.deepEqual(
    permissionBranchService.inertRules(defs, [
      { permission: "app.gone.project-use", effect: "deny" },
      { permission: "app.notes.project-use", effect: "allow" },
    ]),
    [{ permission: "app.gone.project-use", effect: "deny" }],
  );
});

test("building branches with a rule on a missing definition does not throw", () => {
  const branches = permissionBranchService.buildBranches(
    [def("projects.files.read", true)],
    [{ permission: "app.gone.project-use", effect: "deny" }],
    [{ permission: "app.gone.project-use", effect: "deny" }],
    true,
  );
  assert.equal(branches.length, 1);
  assert.equal(branches[0].total, 1);
});

test("removing one inert rule keeps the other inert rules", () => {
  const rules = [
    { permission: "app.a.project-use", effect: "deny" as const },
    { permission: "app.b.project-use", effect: "allow" as const },
    { permission: "projects.files.read", effect: "allow" as const },
  ];
  const next = permissionBranchService.withState(
    rules,
    "app.a.project-use",
    "inherit",
  );
  assert.deepEqual(next.map((rule) => rule.permission).sort(), [
    "app.b.project-use",
    "projects.files.read",
  ]);
  assert.deepEqual(
    permissionBranchService.inertRules(
      [def("projects.files.read", true)],
      next,
    ),
    [{ permission: "app.b.project-use", effect: "allow" }],
  );
});
