import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import {
  RowMenu,
  type RowMenuItem,
} from "@/modules/workspace/ui/mobile/RowMenu";

/** The signed-in account, and the menu behind it. */
export function AccountMenu({
  email,
  items,
}: {
  email: string;
  items: RowMenuItem[];
}) {
  const waiting = items.some((item) => item.badge);
  return (
    <RowMenu
      label={`Account menu for ${email}`}
      openAbove
      className="sidebar-nav-item"
      items={items}
      trigger={
        <>
          <Div className="relative grid h-7 w-7 flex-none place-items-center rounded-full bg-tint-strong">
            <Span className="text-xs font-semibold text-ink-200">
              {(email[0] || "?").toUpperCase()}
            </Span>
            {waiting && (
              <Div className="absolute -right-0.5 -top-0.5 h-2 w-2 rounded-full bg-accent-blue" />
            )}
          </Div>
          <Span className="min-w-0 flex-1 truncate text-sm text-ink-300">
            {email}
          </Span>
          <Ico name="ChevronDown" className="h-3.5 w-3.5 text-ink-200" />
        </>
      }
    />
  );
}
