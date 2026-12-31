import type { ReactNode } from "react";

import { icons, type IconType } from "#core/ui/icons.ts";
import { Link } from "#core/ui/link.tsx";

type Look = "main" | "plain" | "soft" | "danger";

interface ButtonProps {
  children: ReactNode;
  icon?: IconType;
  look?: Look;
  busy?: boolean;
  disabled?: boolean;
  wide?: boolean;
  submit?: boolean;
  form?: string;
  onClick?: () => void;
}

export function Spinner({ size = 20 }: { size?: number }) {
  return <icons.LoaderCircle size={size} className="spinner" aria-hidden />;
}

export function Button({ children, icon: Icon, look = "soft", busy, disabled, wide, submit, form, onClick }: ButtonProps) {
  return (
    <button className={`button ${look} ${wide ? "wide" : ""}`} type={submit ? "submit" : "button"} disabled={disabled || busy} aria-busy={busy || undefined} form={form} onClick={onClick}>
      {busy ? <Spinner size={18} /> : Icon ? <Icon size={18} aria-hidden /> : null}
      <span>{children}</span>
    </button>
  );
}

export function LinkButton({ children, icon: Icon, look = "soft", to }: { children: ReactNode; icon?: IconType; look?: Look; to: string }) {
  return (
    <Link className={`button ${look}`} to={to}>
      {Icon ? <Icon size={18} aria-hidden /> : null}
      <span>{children}</span>
    </Link>
  );
}

export function IconButton({ icon: Icon, label, onClick, disabled }: { icon: IconType; label: string; onClick: () => void; disabled?: boolean }) {
  return (
    <button className="icon-button" type="button" aria-label={label} title={label} disabled={disabled} onClick={onClick}>
      <Icon size={21} aria-hidden />
    </button>
  );
}
