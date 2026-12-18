import { ChevronDown } from "@/core/ui/web/icons.web.tsx";
import {
  RowMenu,
  type RowMenuItem,
} from "@/modules/workspace/ui/web/sidebar/RowMenu.web.tsx";

/** The signed-in account, and the menu behind it. `compact` is the collapsed
 *  rail's version: the avatar alone. */
export function AccountMenu({
  email,
  items,
  compact,
}: {
  email: string;
  items: RowMenuItem[];
  compact?: boolean;
}) {
  const waiting = items.some((item) => item.badge);
  const avatar = (
    <span className="relative grid h-7 w-7 flex-none place-items-center rounded-full bg-tint-strong text-xs font-semibold text-ink-200">
      {(email[0] || "?").toUpperCase()}
      {waiting && (
        <span
          className="absolute -end-0.5 -top-0.5 size-2 rounded-full bg-accent-blue ring-2 ring-app"
          aria-hidden="true"
        />
      )}
    </span>
  );

  return (
    <RowMenu
      label={`Account menu for ${email}`}
      header={compact ? email : undefined}
      items={items}
      openAbove
      className={
        compact
          ? "pressable grid h-8 w-8 flex-none place-items-center rounded-lg hover:bg-tint-strong"
          : "sidebar-nav-item pressable aria-expanded:bg-tint-strong"
      }
      trigger={
        compact ? (
          avatar
        ) : (
          <>
            {avatar}
            <span className="min-w-0 flex-1 truncate font-normal text-ink-300">
              {email}
            </span>
            <ChevronDown
              className="h-3.5 w-3.5 flex-none rotate-180 text-ink-200"
              aria-hidden="true"
            />
          </>
        )
      }
    />
  );
}
