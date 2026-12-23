import { type ReactNode } from "react";
import type {
  RbacEffect,
  RbacScope,
} from "@/modules/permissions/models/rbac.ts";

export function PermissionsRow({ children }: { children: ReactNode }) {
  return (
    <div className="rounded-md border border-line bg-tint px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0 flex-wrap">
        {children}
      </div>
    </div>
  );
}

export function PermissionBadge({
  tone,
  children,
}: {
  tone: "allow" | "deny" | "highlight" | "neutral";
  children: string;
}) {
  return (
    <span
      className={`inline-flex items-center h-5 px-1.5 rounded text-[11px] font-medium ${BADGE_TONES[tone]}`}
    >
      {children}
    </span>
  );
}

export function EffectBadge({ effect }: { effect: RbacEffect }) {
  return <PermissionBadge tone={effect}>{effect}</PermissionBadge>;
}

export function ScopeBadge({ scope }: { scope: RbacScope }) {
  return (
    <PermissionBadge tone="neutral">
      {scope.id ? `${scope.kind}:${scope.id}` : scope.kind}
    </PermissionBadge>
  );
}

const BADGE_TONES = {
  allow: "text-accent-green bg-accent-green/[0.10]",
  deny: "text-accent-red bg-accent-red/[0.10]",
  highlight: "text-accent-blue bg-accent-blue/[0.14]",
  neutral: "text-ink-300 bg-tint",
};
