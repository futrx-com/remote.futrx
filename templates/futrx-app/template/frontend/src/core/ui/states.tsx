// What a screen shows while it loads, when it is empty, without a connection, and when something failed.
import type { ReactNode } from "react";

import { useOnline } from "#core/hooks/use-store.ts";
import { moment } from "#core/services/format.ts";
import type { Data } from "#core/state/data.ts";
import { refresh } from "#core/state/data.ts";
import { Button, Spinner } from "#core/ui/button.tsx";
import { Badge, type Tone } from "#core/ui/badge.tsx";
import { icons, type IconType } from "#core/ui/icons.ts";

export function Loading({ label = "Loading" }: { label?: string }) {
  return (
    <div className="state" role="status">
      <Spinner size={26} />
      <span className="unseen">{label}</span>
    </div>
  );
}

export function Empty({ icon = icons.Inbox, tone, title, text, action }: { icon?: IconType; tone?: Tone; title: string; text?: string; action?: ReactNode }) {
  return (
    <div className="state">
      <Badge icon={icon} tone={tone} size="empty" />
      <h2>{title}</h2>
      {text ? <p>{text}</p> : null}
      {action}
    </div>
  );
}

export function ErrorNote({ children }: { children: ReactNode }) {
  return children ? (
    <p className="note bad" role="alert">
      <icons.TriangleAlert size={18} aria-hidden />
      <span>{children}</span>
    </p>
  ) : null;
}

// <Loaded data={notes}>{(list) => ...}</Loaded> takes care of loading, errors and saved data.
export function Loaded<T>({ data, children }: { data: Data<T>; children: (value: T) => ReactNode }) {
  const online = useOnline();
  if (data.value === undefined) {
    return data.error ? (
      <Empty
        icon={data.error.code === "offline" ? icons.CloudOff : icons.TriangleAlert}
        title={data.error.code === "offline" ? "No connection" : "This didn't load"}
        text={data.error.code === "offline" ? "This hasn't been opened on this device before, so there is nothing saved to show." : data.error.message}
        action={
          <Button icon={icons.RefreshCw} onClick={() => (data.error?.code === "signed_out" ? window.location.reload() : refresh())}>
            Try again
          </Button>
        }
      />
    ) : (
      <Loading />
    );
  }
  const old = data.savedAt || data.error || !online;
  return (
    <>
      {old ? (
        <p className="note" role="status">
          <icons.CloudOff size={18} aria-hidden />
          <span>{data.savedAt ? `No connection. Saved ${moment(data.savedAt)}.` : (data.error?.message ?? "No connection. This may not be up to date.")}</span>
        </p>
      ) : null}
      {children(data.value)}
    </>
  );
}
