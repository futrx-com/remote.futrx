import { useState } from "react";
import { Button, Div, Ico, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor";
import type {
  RbacEffect,
  RbacRole,
  RbacRoleRule,
  RbacScopeKind,
} from "@/modules/permissions/models/rbac";
import type { ProjectMeta } from "@/modules/projects/models/project";

const action =
  "flex min-h-9 items-center gap-2 rounded-md border border-line px-2.5 text-xs text-ink-100";
const input =
  "min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100";

function Select({
  label,
  value,
  options,
  onSelect,
}: {
  label: string;
  value: string;
  options: { value: string; label: string }[];
  onSelect: (value: string) => void;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  return (
    <Div className="gap-1">
      <Button
        className={action}
        label={label}
        accessibilityState={{ expanded: open }}
        onClick={() => setOpen(!open)}
      >
        <Span className="min-w-0 flex-1 truncate">
          {options.find((item) => item.value === value)?.label || label}
        </Span>
        <Ico name="ChevronDown" className="h-3.5 w-3.5 text-ink-400" />
      </Button>
      {open && (
        <Div className="gap-1 rounded-md border border-line bg-raised p-2">
          {options.length > 8 && (
            <Input
              accessibilityLabel={`Search ${label.toLowerCase()}`}
              placeholder="Search"
              value={query}
              onChangeText={setQuery}
              className={input}
              style={{ paddingHorizontal: 10 }}
            />
          )}
          {options
            .filter((item) =>
              item.label.toLowerCase().includes(query.trim().toLowerCase()),
            )
            .map((item) => (
              <Button
                key={item.value}
                className={action}
                accessibilityState={{ selected: item.value === value }}
                onClick={() => {
                  onSelect(item.value);
                  setOpen(false);
                  setQuery("");
                }}
              >
                {item.label}
              </Button>
            ))}
        </Div>
      )}
    </Div>
  );
}

export function PermissionsSettings({
  admin,
  projects,
}: {
  admin: boolean;
  projects: ProjectMeta[];
}) {
  const permissions = usePermissionAdministration(admin);
  const { forms } = usePermissionEditor();
  const [editor, setEditor] = useState<"role" | "assignment" | "binding">();
  const [role, setRole] = useState<RbacRole>();
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [rules, setRules] = useState<RbacRoleRule[]>([]);
  const [permission, setPermission] = useState("");
  const [email, setEmail] = useState("");
  const [effect, setEffect] = useState<RbacEffect>("allow");
  const [scopeKind, setScope] = useState<RbacScopeKind>("platform");
  const [scopeId, setScopeId] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [remove, setRemove] = useState<string>();
  const [definitionsOpen, showDefinitions] = useState(false);
  const definitions = permissions.definitions;
  const roles = permissions.roles;
  const choices = definitions.map(({ key }) => ({ value: key, label: key }));
  const scopes =
    editor === "binding"
      ? forms.scopeKindsForRole(definitions, role)
      : forms.scopeKindsForPermission(definitions, permission);
  const scope = forms.effectiveScopeKind(scopes, scopeKind);
  if (!admin)
    return (
      <SettingsPanel
        title="Permissions"
        icon="ShieldCheck"
        description="Permissions are managed by server administrators."
      />
    );
  function open(kind: typeof editor, target?: RbacRole) {
    setEditor(kind);
    setRole(target);
    setName(target?.name || "");
    setDescription(target?.description || "");
    setRules(target?.rules || []);
    setPermission("");
    setEmail("");
    setScope("platform");
    setScopeId("");
    setEffect("allow");
    setError("");
  }
  async function run(operation: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await operation();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setBusy(false);
    }
  }
  function submit() {
    void run(async () => {
      if (editor === "role") {
        const result = forms.validateRole(
          { name, description, rules },
          roles,
          definitions,
          role?.id,
          true,
        );
        if (!result.ok) throw Error(result.message);
        if (role) await permissions.updateRole(role.id, result.input);
        else await permissions.createRole(result.input);
      } else if (editor === "assignment") {
        const result = forms.validateAssignment(
          {
            userEmail: email,
            permission,
            effect,
            scopeKind: scope,
            projectId: scopeId,
          },
          definitions,
        );
        if (!result.ok) throw Error(result.message);
        await permissions.addAssignment(result.input);
      } else if (editor === "binding") {
        const result = forms.validateBinding(
          {
            userEmail: email,
            roleId: role?.id || "",
            scopeKind: scope,
            projectId: scopeId,
          },
          roles,
          definitions,
        );
        if (!result.ok) throw Error(result.message);
        await permissions.addBinding(result.input);
      }
      open(undefined);
    });
  }
  function removal(id: string, operation: () => Promise<void>) {
    if (remove !== id) {
      setRemove(id);
      return;
    }
    void run(async () => {
      await operation();
      setRemove(undefined);
    });
  }
  return (
    <Div className="gap-4">
      {!!(error || permissions.error) && (
        <Div
          accessibilityRole="alert"
          className="rounded-md border border-accent-red/30 p-3 text-xs text-accent-red"
        >
          {error || permissions.error}
        </Div>
      )}
      {permissions.loading && !permissions.loaded && (
        <Span className="text-sm text-ink-300">Loading permissions…</Span>
      )}
      {editor && (
        <SettingsPanel
          title={
            editor === "role"
              ? role
                ? "Edit role"
                : "Create role"
              : editor === "assignment"
                ? "Add assignment"
                : "Bind role"
          }
          icon="ShieldCheck"
        >
          <Div className="gap-2 p-3">
            {editor === "role" ? (
              <>
                <Input
                  accessibilityLabel="Role name"
                  placeholder="Role name"
                  value={name}
                  onChangeText={setName}
                  className={input}
                  style={{ paddingHorizontal: 10 }}
                />
                <Input
                  accessibilityLabel="Description"
                  placeholder="Description"
                  value={description}
                  onChangeText={setDescription}
                  className={input}
                  style={{ paddingHorizontal: 10 }}
                />
                {rules.map((rule) => (
                  <Button
                    key={rule.permission}
                    className={action}
                    label={`Remove rule ${rule.permission}`}
                    onClick={() =>
                      setRules(
                        rules.filter(
                          (item) => item.permission !== rule.permission,
                        ),
                      )
                    }
                  >
                    <Span className="min-w-0 flex-1 truncate">{`${rule.effect} · ${rule.permission}`}</Span>
                    <Ico name="X" className="h-3.5 w-3.5" />
                  </Button>
                ))}
              </>
            ) : (
              <Input
                accessibilityLabel="User email"
                placeholder="User email"
                value={email}
                onChangeText={setEmail}
                keyboardType="email-address"
                autoCapitalize="none"
                className={input}
                style={{ paddingHorizontal: 10 }}
              />
            )}
            {editor === "binding" ? (
              <Select
                label="Choose a role"
                value={role?.id || ""}
                options={roles.map((item) => ({
                  value: item.id,
                  label: item.name,
                }))}
                onSelect={(id) => {
                  setRole(roles.find((item) => item.id === id));
                  setScopeId("");
                }}
              />
            ) : (
              <>
                <Select
                  label="Choose a permission"
                  value={permission}
                  options={choices}
                  onSelect={(key) => {
                    setPermission(key);
                    setScopeId("");
                  }}
                />
                <Select
                  label="Effect"
                  value={effect}
                  options={[
                    { value: "allow", label: "Allow" },
                    { value: "deny", label: "Deny" },
                  ]}
                  onSelect={(value) => setEffect(value as RbacEffect)}
                />
              </>
            )}
            {editor === "role" ? (
              <Button
                className={action}
                disabled={!permission}
                onClick={() => {
                  setRules([
                    ...rules.filter((item) => item.permission !== permission),
                    { permission, effect },
                  ]);
                  setPermission("");
                }}
              >
                Add rule
              </Button>
            ) : (
              <>
                {!!scopes.length && (
                  <Select
                    label="Scope"
                    value={scope}
                    options={scopes.map((value) => ({ value, label: value }))}
                    onSelect={(value) => {
                      setScope(value as RbacScopeKind);
                      setScopeId("");
                    }}
                  />
                )}
                {scope === "project" && (
                  <Select
                    label="Choose a project"
                    value={scopeId}
                    options={projects.map((project) => ({
                      value: project.id,
                      label: project.name,
                    }))}
                    onSelect={setScopeId}
                  />
                )}
                {scope === "provider-account" && (
                  <Input
                    accessibilityLabel="Provider account"
                    placeholder="provider:account"
                    value={scopeId}
                    onChangeText={setScopeId}
                    autoCapitalize="none"
                    className={input}
                    style={{ paddingHorizontal: 10 }}
                  />
                )}
              </>
            )}
            <Div className="flex gap-2">
              <Button
                className={`${action} bg-accent-blue text-on-accent`}
                disabled={busy}
                onClick={submit}
              >
                Save
              </Button>
              <Button
                className={action}
                disabled={busy}
                onClick={() => open(undefined)}
              >
                Cancel
              </Button>
            </Div>
          </Div>
        </SettingsPanel>
      )}
      <SettingsPanel
        title="Roles"
        icon="ShieldCheck"
        actions={
          <Button className={action} onClick={() => open("role")}>
            Create role
          </Button>
        }
      >
        {roles.map((item) => (
          <Div
            key={item.id}
            className="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2"
          >
            <Div className="min-w-0 flex-1">
              <Span className="text-sm text-ink-100">{item.name}</Span>
              <Span className="text-xs text-ink-400">
                {item.description || `${item.rules.length} rules`}
              </Span>
            </Div>
            {item.id !== "admin" && item.id !== "member" && (
              <>
                <Button className={action} onClick={() => open("role", item)}>
                  Edit
                </Button>
                <Button
                  className={`${action} text-accent-red`}
                  disabled={busy}
                  onClick={() =>
                    removal(item.id, () =>
                      permissions.deleteRole(item.id, false),
                    )
                  }
                >
                  {remove === item.id ? "Confirm delete" : "Delete"}
                </Button>
              </>
            )}
          </Div>
        ))}
      </SettingsPanel>
      <SettingsPanel
        title="Assignments"
        icon="ShieldCheck"
        actions={
          <Button className={action} onClick={() => open("assignment")}>
            Add assignment
          </Button>
        }
      >
        {!permissions.assignments.length && (
          <Span className="p-3 text-xs text-ink-400">
            No direct assignments.
          </Span>
        )}
        {permissions.assignments.map((item) => (
          <Div
            key={item.id}
            className="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2"
          >
            <Div className="min-w-0 flex-1">
              <Span className="text-sm text-ink-100">{item.userEmail}</Span>
              <Span className="text-xs text-ink-400">
                {[item.effect, item.permission, item.scope.kind, item.scope.id]
                  .filter(Boolean)
                  .join(" · ")}
              </Span>
            </Div>
            <Button
              className={action}
              disabled={busy}
              onClick={() =>
                removal(item.id, () => permissions.removeAssignment(item))
              }
            >
              {remove === item.id ? "Confirm remove" : "Remove"}
            </Button>
          </Div>
        ))}
      </SettingsPanel>
      <SettingsPanel
        title="Role bindings"
        icon="Users"
        actions={
          <Button className={action} onClick={() => open("binding")}>
            Bind role
          </Button>
        }
      >
        {!permissions.bindings.length && (
          <Span className="p-3 text-xs text-ink-400">No role bindings.</Span>
        )}
        {permissions.bindings.map((item) => (
          <Div
            key={item.id}
            className="flex flex-wrap items-center gap-2 border-b border-line px-3 py-2"
          >
            <Div className="min-w-0 flex-1">
              <Span className="text-sm text-ink-100">{item.userEmail}</Span>
              <Span className="text-xs text-ink-400">
                {[
                  roles.find((candidate) => candidate.id === item.roleId)
                    ?.name || item.roleId,
                  item.scope.kind,
                  item.scope.id,
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </Span>
            </Div>
            <Button
              className={action}
              disabled={busy}
              onClick={() =>
                removal(item.id, () => permissions.removeBinding(item))
              }
            >
              {remove === item.id ? "Confirm remove" : "Remove"}
            </Button>
          </Div>
        ))}
      </SettingsPanel>
      <SettingsPanel
        title="Permission definitions"
        icon="Info"
        actions={
          <Button
            className={action}
            onClick={() => showDefinitions(!definitionsOpen)}
          >
            {definitionsOpen ? "Hide" : "Show"}
          </Button>
        }
      >
        {definitionsOpen &&
          definitions.map((item) => (
            <Div key={item.key} className="gap-1 border-b border-line p-3">
              <Span className="font-mono text-xs text-ink-100">{item.key}</Span>
              <Span className="text-xs text-ink-400">{item.description}</Span>
            </Div>
          ))}
      </SettingsPanel>
    </Div>
  );
}
