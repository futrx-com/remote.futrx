import { type MouseEvent, type ReactNode, useEffect, useRef } from "react";

import { useActiveScreen } from "#core/hooks/use-active-screen.ts";
import { useMessages } from "#core/hooks/use-store.ts";
import { closeToast } from "#core/state/messages.ts";
import { Button, IconButton } from "#core/ui/button.tsx";
import { icons } from "#core/ui/icons.ts";

// Slides up on phones and opens in the middle on larger screens. Escape, Back and a tap outside close it.
export function Sheet({ title, onClose, children, actions }: { title: string; onClose: () => void; children: ReactNode; actions?: ReactNode }) {
  const active = useActiveScreen();
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (!active) return;
    const opened = dialog.current;
    opened?.showModal();
    return () => opened?.close();
  }, [active]);
  return (
    <dialog
      ref={dialog}
      className="sheet"
      aria-label={title}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onClick={(event: MouseEvent<HTMLDialogElement>) => event.target === dialog.current && onClose()}
    >
      <div className="sheet-body">
        <header className="sheet-head">
          <h2>{title}</h2>
          <IconButton icon={icons.X} label="Close" onClick={onClose} />
        </header>
        <div className="sheet-content">{children}</div>
        {actions ? <footer className="sheet-actions">{actions}</footer> : null}
      </div>
    </dialog>
  );
}

// Shows what toast() and ask() in core/state/messages want to say. The shell already includes it.
export function Messages() {
  const { toasts, question } = useMessages();
  return (
    <>
      {question ? (
        <Sheet
          title={question.title}
          onClose={() => question.answer(false)}
          actions={
            <>
              <Button onClick={() => question.answer(false)}>Cancel</Button>
              <Button look={question.danger ? "danger" : "main"} onClick={() => question.answer(true)}>
                {question.action}
              </Button>
            </>
          }
        >
          {question.text ? <p>{question.text}</p> : null}
        </Sheet>
      ) : null}
      <div className="toasts" role="status">
        {toasts.map((toast) => (
          <div className={`toast ${toast.tone}`} key={toast.id}>
            <span>{toast.text}</span>
            {toast.action ? (
              <button
                type="button"
                onClick={() => {
                  closeToast(toast.id);
                  toast.action?.run();
                }}
              >
                {toast.action.label}
              </button>
            ) : null}
          </div>
        ))}
      </div>
    </>
  );
}
