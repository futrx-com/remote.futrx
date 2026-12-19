import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { useState } from "react";
import type {
  PermissionBranch,
  PermissionEntry,
  RuleState,
} from "@/modules/permissions/models/rbac.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

const STATE_OPTIONS: { state: RuleState; label: string; active: string }[] = [
  { state: "inherit", label: "Inherit", active: "bg-tint-strong text-ink-50" },
  {
    state: "allow",
    label: "Allow",
    active: "bg-accent-green/20 text-accent-green",
  },
  { state: "deny", label: "Deny", active: "bg-accent-red/20 text-accent-red" },
];

function matches(entry: PermissionEntry, query: string): boolean {
  const needle = query.trim().toLowerCase();
  return (
    !needle ||
    `${entry.definition.key} ${entry.definition.description}`
      .toLowerCase()
      .includes(needle)
  );
}

function StateSwitch({
  entry,
  disabled,
  onChange,
}: {
  entry: PermissionEntry;
  disabled: boolean;
  onChange: (state: RuleState) => void;
}) {
  const locked = disabled || !entry.editable;
  return (
    <Div
      accessibilityRole="radiogroup"
      accessibilityLabel={`${entry.definition.key} access`}
      className="inline-flex flex-none rounded-lg border border-line bg-tint p-0.5"
    >
      {STATE_OPTIONS.map((option) => (
        <Button
          key={option.state}
          accessibilityRole="radio"
          accessibilityState={{ checked: entry.state === option.state }}
          disabled={locked}
          onClick={() => onChange(option.state)}
          className={`h-6 items-center justify-center rounded-md px-2 text-[11.5px] font-medium ${
            entry.state === option.state ? option.active : "text-ink-300"
          }`}
        >
          {option.label}
        </Button>
      ))}
    </Div>
  );
}

function EntryRow({
  entry,
  disabled,
  onChange,
}: {
  entry: PermissionEntry;
  disabled: boolean;
  onChange: (state: RuleState) => void;
}) {
  const { branches: permissionBranches } = usePermissionEditor();
  const edge =
    entry.state === "allow"
      ? "border-l-accent-green"
      : entry.state === "deny"
        ? "border-l-accent-red"
        : "border-l-transparent";
  return (
    <Div
      className={`gap-2 rounded-md border border-line border-l-2 bg-tint px-3 py-2 ${edge}`}
    >
      <Div className="min-w-0">
        <Div className="flex items-center gap-1.5">
          <Span className="truncate font-mono text-[12.5px] text-ink-50">
            {entry.action}
          </Span>
          {entry.customized && (
            <Div className="h-1.5 w-1.5 flex-none rounded-full bg-accent-blue" />
          )}
          {!entry.editable && (
            <Ico name="Lock" className="h-3 w-3 flex-none text-ink-400" />
          )}
        </Div>
        <Span className="text-[11.5px] text-ink-300">
          {entry.state === "inherit"
            ? `Inherited — ${permissionBranches.baselineLabel(entry.definition.baseline)}`
            : entry.definition.description}
        </Span>
      </Div>
      <StateSwitch entry={entry} disabled={disabled} onChange={onChange} />
    </Div>
  );
}

export function BranchConfigurator({
  branch,
  disabled,
  onBack,
  onSetEntry,
  onSetBranch,
}: {
  branch: PermissionBranch;
  disabled: boolean;
  onBack: () => void;
  onSetEntry: (key: string, state: RuleState) => void;
  onSetBranch: (state: RuleState) => void;
}) {
  const { branches: permissionBranches } = usePermissionEditor();
  const label = permissionBranches.branchLabel(branch.id);
  const [query, setQuery] = useState("");
  const categories = branch.categories
    .map((category) => ({
      ...category,
      entries: category.entries.filter((entry) => matches(entry, query)),
    }))
    .filter((category) => category.entries.length > 0);

  return (
    <Div className="gap-3 rounded-card border border-accent-blue/40 bg-surface p-4">
      <Div className="flex flex-wrap items-center gap-2">
        <Button
          onClick={onBack}
          className="inline-flex h-7 items-center gap-1 rounded-md px-1.5 text-[12px] text-ink-300"
        >
          <Ico name="ChevronLeft" className="h-3.5 w-3.5" />
          <Span>All branches</Span>
        </Button>
        <Span
          accessibilityRole="header"
          className="text-[14.5px] font-semibold capitalize text-ink-50"
        >
          {label}
        </Span>
        <Span className="text-[12px] text-ink-300">
          {branch.allowed} allowed · {branch.denied} denied · {branch.total}{" "}
          total
        </Span>
        <Div className="ml-auto flex items-center gap-1">
          <Button
            disabled={disabled}
            onClick={() => onSetBranch("allow")}
            className="h-7 items-center justify-center rounded-md px-2 text-[11.5px] text-ink-300"
          >
            Allow all
          </Button>
          <Button
            disabled={disabled}
            onClick={() => onSetBranch("inherit")}
            className="h-7 items-center justify-center rounded-md px-2 text-[11.5px] text-ink-300"
          >
            Reset all
          </Button>
        </Div>
      </Div>
      <Div className="flex items-center gap-2 rounded-lg border border-line bg-tint px-2.5">
        <Ico name="Search" className="h-3.5 w-3.5 flex-none text-ink-400" />
        <Input
          value={query}
          onChangeText={setQuery}
          placeholder={`Filter ${label} permissions`}
          accessibilityLabel="Filter permissions"
          autoComplete="off"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          className="h-8 flex-1 text-[12.5px] text-ink-100"
        />
      </Div>
      <Div className="gap-3">
        {categories.length === 0 && (
          <Span className="py-4 text-center text-[12.5px] text-ink-300">
            No permissions match.
          </Span>
        )}
        {categories.map((category) => (
          <Div key={category.name} className="gap-1.5">
            <Span className="text-[11px] uppercase tracking-[0.08em] text-ink-300">
              {category.name}
            </Span>
            {category.entries.map((entry) => (
              <EntryRow
                key={entry.definition.key}
                entry={entry}
                disabled={disabled}
                onChange={(state) => onSetEntry(entry.definition.key, state)}
              />
            ))}
          </Div>
        ))}
      </Div>
    </Div>
  );
}
