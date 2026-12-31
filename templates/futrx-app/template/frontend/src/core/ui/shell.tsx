import type { ComponentType, ReactNode } from "react";

import { useActiveScreen } from "#core/hooks/use-active-screen.ts";
import { back, type Route } from "#core/state/router.ts";
import { IconButton } from "#core/ui/button.tsx";
import { icons, type IconType } from "#core/ui/icons.ts";
import { Link } from "#core/ui/link.tsx";
import { Deck } from "#core/ui/deck.tsx";
import { Messages } from "#core/ui/sheet.tsx";

export interface NavItem {
  path: string;
  title: string;
  icon: IconType;
}

interface ShellProps {
  name: string;
  logo: string;
  items: NavItem[];
  route: Route;
  tabs: string[];
  Page: ComponentType<{ path: string }>;
  onRefresh: () => Promise<unknown>;
}

// The dock is stationary, even while the two neighboring pages are moving.
export function Shell({ name, logo, items, route, onRefresh, tabs, Page }: ShellProps) {
  const settings = route.path === "/settings" || route.path.startsWith("/settings/");
  const active = settings ? "/settings" : route.tab;
  const index = tabs.indexOf(active);
  return (
    <div className="shell">
      <a className="skip" href="#content">
        Skip to content
      </a>
      <nav
        className={tabs.length > 1 ? "nav" : "nav single"}
        aria-label="Main"
        style={{ "--tab-index": Math.max(index, 0), "--tab-count": tabs.length }}
      >
        <span className="selection" aria-hidden="true" hidden={index < 0} />
        <div className="nav-brand">
          <img src={logo} alt="" width="36" height="36" />
          <strong>{name}</strong>
        </div>
        {items.map((item) => (
          <Link key={item.path} to={item.path} className={item.path === "/settings" ? "side-settings" : undefined} current={item.path === active}>
            <item.icon size={22} aria-hidden />
            <span>{item.title}</span>
          </Link>
        ))}
      </nav>
      <Deck route={route} tabs={tabs} onRefresh={onRefresh} Page={Page} />
      <Messages />
    </div>
  );
}

interface ScreenProps {
  title: string;
  children: ReactNode;
  actions?: ReactNode;
  backTo?: string; // Shows a Back button. It goes to the screen before, or here if there was none.
  width?: "wide" | "text"; // "text" keeps lines short enough to read.
  footer?: ReactNode; // Stays at the bottom, such as a message box.
}

export function Screen({ title, children, actions, backTo, width = "wide", footer }: ScreenProps) {
  const active = useActiveScreen();
  return (
    <>
      <header className="top">
        <div className={`page ${width}`}>
          {backTo ? <IconButton icon={icons.ChevronLeft} label="Back" onClick={() => back(backTo)} /> : null}
          <h1>{title}</h1>
          <div className="top-actions">
            {actions}
            {!backTo && (
              <Link to="/settings" className="icon-button phone-settings">
                <icons.Settings2 size={21} aria-hidden />
                <span className="unseen">Settings</span>
              </Link>
            )}
          </div>
        </div>
      </header>
      <main className="scroll" id={active ? "content" : undefined} data-back={backTo} tabIndex={-1}>
        <div className={`page ${width}`}>{children}</div>
      </main>
      {footer ? (
        <footer className="bottom">
          <div className={`page ${width}`}>{footer}</div>
        </footer>
      ) : null}
    </>
  );
}
