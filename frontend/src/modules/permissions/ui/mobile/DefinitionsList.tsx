import type { RbacDefinition } from "@/modules/permissions/models/rbac.ts";
import { PERMISSIONS_EMPTY_COPY } from "@/modules/permissions/constants/permissions.ts";
import {
  PermissionBadge,
  PermissionsRow,
} from "@/modules/permissions/ui/mobile/PermissionsPrimitives.tsx";
import { Span } from "@/core/ui/mobile/Dom";
import { Section } from "@/core/ui/mobile/Section.tsx";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";

export function DefinitionsList({
  definitions,
}: {
  definitions: RbacDefinition[];
}) {
  return (
    <Section
      padded
      title="Permission definitions"
      description="Permissions registered by the server. Read-only."
    >
      {definitions.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.definitions} compact />
      ) : (
        definitions.map((definition) => (
          <PermissionsRow key={definition.key}>
            <Span className="truncate font-mono text-[12px] text-ink-50">
              {definition.key}
            </Span>
            {definition.scopes.map((scope) => (
              <PermissionBadge key={scope} tone="neutral">
                {scope}
              </PermissionBadge>
            ))}
            <PermissionBadge tone="neutral">{`baseline: ${definition.baseline}`}</PermissionBadge>
            {definition.delegable && (
              <PermissionBadge tone="highlight">delegable</PermissionBadge>
            )}
            <Span className="basis-full text-[11.5px] leading-snug text-ink-300">
              {definition.description}
            </Span>
          </PermissionsRow>
        ))
      )}
    </Section>
  );
}
