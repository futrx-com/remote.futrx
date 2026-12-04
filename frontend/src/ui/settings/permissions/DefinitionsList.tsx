import type { RbacDefinition } from "@/models/rbac.ts";
import { PERMISSIONS_EMPTY_COPY } from "@/config/constants/permissions.ts";
import { PermissionBadge, PermissionsRow } from "@/ui/settings/permissions/PermissionsPrimitives.tsx";
import { Section } from "@/ui/primitives/Section.tsx";
import { EmptyState } from "@/ui/primitives/EmptyState.tsx";

export function DefinitionsList({ definitions }: { definitions: RbacDefinition[] }) {
  return (
    <Section padded
      title="Permission definitions"
      description="Permissions registered by the server. Read-only."
    >
      {definitions.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.definitions} compact />
      ) : (
        definitions.map((definition) => (
          <PermissionsRow key={definition.key}>
            <span class="font-mono text-[12px] text-ink-50 truncate" title={definition.key}>
              {definition.key}
            </span>
            {definition.scopes.map((scope) => (
              <PermissionBadge key={scope} tone="neutral">{scope}</PermissionBadge>
            ))}
            <PermissionBadge tone="neutral">{`baseline: ${definition.baseline}`}</PermissionBadge>
            {definition.delegable && <PermissionBadge tone="highlight">delegable</PermissionBadge>}
            <div class="basis-full text-[11.5px] text-ink-300 leading-snug">
              {definition.description}
            </div>
          </PermissionsRow>
        ))
      )}
    </Section>
  );
}
