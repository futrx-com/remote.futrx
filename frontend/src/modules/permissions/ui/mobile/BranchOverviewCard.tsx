import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import type { PermissionBranch } from "@/modules/permissions/models/rbac.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function BranchOverviewCard({
  branch,
  onOpen,
}: {
  branch: PermissionBranch;
  onOpen: () => void;
}) {
  const { branches } = usePermissionEditor();
  const label = branches.branchLabel(branch.id);
  const enabledShare =
    branch.total === 0 ? 0 : (branch.allowed / branch.total) * 100;
  const deniedShare =
    branch.total === 0 ? 0 : (branch.denied / branch.total) * 100;
  return (
    <Button
      onClick={onOpen}
      label={`Configure ${label} permissions`}
      className="items-stretch gap-3 rounded-card border border-line bg-surface p-3.5 text-left"
    >
      <Div className="flex items-center justify-between gap-2">
        <Span className="text-[14px] font-semibold capitalize text-ink-50">
          {label}
        </Span>
        {branch.customized > 0 && (
          <Span className="h-5 items-center rounded bg-accent-blue/15 px-1.5 text-[11px] font-medium text-accent-blue">
            {branch.customized} changed
          </Span>
        )}
      </Div>
      <Div className="flex h-1.5 overflow-hidden rounded-full bg-tint-strong">
        <Div
          className="bg-accent-green"
          style={{ width: `${enabledShare}%` }}
        />
        <Div className="bg-accent-red" style={{ width: `${deniedShare}%` }} />
      </Div>
      <Div className="flex flex-wrap items-center gap-3">
        <Span className="text-[12px] text-ink-300">
          {branch.total} permissions
        </Span>
        <Span className="text-[12px] text-accent-green">
          {branch.allowed} allowed
        </Span>
        <Span className="text-[12px] text-accent-red">
          {branch.denied} denied
        </Span>
      </Div>
      <Span className="text-[11.5px] text-ink-400">Configure →</Span>
    </Button>
  );
}
