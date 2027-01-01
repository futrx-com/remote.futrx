import type { ReactNode } from "react";

import { Badge, type Tone } from "#core/ui/badge.tsx";
import { icons, type IconType } from "#core/ui/icons.ts";
import { Link } from "#core/ui/link.tsx";

export function Card({ title, icon, tone, action, children }: { title?: string; icon?: IconType; tone?: Tone; action?: ReactNode; children: ReactNode }) {
  return (
    <section className="card">
      {title || action ? (
        <header className="card-head">
          {title ? (
            <h2>
              {icon && <Badge icon={icon} tone={tone} size="heading" />}
              {title}
            </h2>
          ) : null}
          {action}
        </header>
      ) : null}
      {children}
    </section>
  );
}

export function List({ children, label }: { children: ReactNode; label: string }) {
  return (
    <ul className="list" aria-label={label}>
      {children}
    </ul>
  );
}

interface RowProps {
  title: ReactNode;
  text?: ReactNode;
  icon?: IconType;
  tone?: Tone;
  end?: ReactNode;
  to?: string;
  onClick?: () => void;
}

// One line in a List. With `to` or `onClick` the whole line can be tapped.
export function Row({ title, text, icon, tone, end, to, onClick }: RowProps) {
  const content = (
    <>
      {icon && <Badge icon={icon} tone={tone} />}
      <span className="row-text">
        <strong>{title}</strong>
        {text ? <span>{text}</span> : null}
      </span>
      {end ?? (to || onClick ? <icons.ChevronRight size={18} className="row-arrow" aria-hidden /> : null)}
    </>
  );
  return (
    <li>
      {to ? (
        <Link className="row" to={to}>
          {content}
        </Link>
      ) : onClick ? (
        <button className="row" type="button" onClick={onClick}>
          {content}
        </button>
      ) : (
        <div className="row">{content}</div>
      )}
    </li>
  );
}

// A large number or fact, and optionally the screen behind it.
export function Tile({ label, value, note, icon, tone, to }: { label: string; value: ReactNode; note?: ReactNode; icon?: IconType; tone?: Tone; to?: string }) {
  const content = (
    <>
      <span className="tile-label">
        {label}
        {icon && <Badge icon={icon} tone={tone} size="tile" />}
      </span>
      <strong>{value}</strong>
      {note ? <span className="tile-note">{note}</span> : null}
    </>
  );
  return to ? (
    <Link className="card tile" to={to}>
      {content}
    </Link>
  ) : (
    <div className="card tile">{content}</div>
  );
}
