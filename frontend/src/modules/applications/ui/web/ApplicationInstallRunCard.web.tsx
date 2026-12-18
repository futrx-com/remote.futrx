import { useEffect, useRef } from "react";
import type { AppInstallRun } from "@/modules/applications/models/application.ts";
import { AlertCircle, Check, Loader } from "@/core/ui/web/icons.web.tsx";

export function ApplicationInstallRunCard({ run }: { run: AppInstallRun }) {
  const log = useRef<HTMLPreElement>(null);
  const following = useRef(true);
  useEffect(() => {
    if (log.current && following.current)
      log.current.scrollTop = log.current.scrollHeight;
  }, [run.log]);

  return (
    <section className="rounded-card border border-line bg-surface overflow-hidden">
      <header className="px-3 py-2.5 border-b border-line">
        <div
          role="status"
          className="flex items-center gap-2 text-[13px] font-semibold"
        >
          {run.state === "running" && (
            <>
              <Loader className="w-4 h-4 animate-spin text-accent-blue" />
              Installing…
            </>
          )}
          {run.state === "succeeded" && (
            <>
              <Check className="w-4 h-4 text-accent-green" />
              <span className="text-accent-green">Application installed</span>
            </>
          )}
          {run.state === "failed" && (
            <>
              <AlertCircle className="w-4 h-4 text-accent-red" />
              <span className="text-accent-red">Installation stopped</span>
            </>
          )}
        </div>
        <div className="mt-1.5 text-[12px] text-ink-200 break-words">
          {run.progress.message}
        </div>
        {run.progress.total != null && run.progress.total > 0 && (
          <div className="mt-1 text-[11.5px] text-ink-300">
            Projects: {run.progress.completed ?? 0}/{run.progress.total}
            {run.progress.currentItem && (
              <span className="block font-mono break-all">
                Current project: {run.progress.currentItem}
              </span>
            )}
          </div>
        )}
        {run.state === "failed" && run.error && (
          <div
            role="alert"
            className="mt-2 max-h-24 overflow-auto whitespace-pre-wrap break-all text-[11.5px] text-accent-red"
          >
            {run.error}
          </div>
        )}
      </header>
      {run.log && (
        <div className="bg-inset">
          <div className="px-3 pt-2 text-[10.5px] text-ink-400">
            Installer log
          </div>
          <pre
            ref={log}
            role="log"
            aria-label="Installer log"
            onScroll={(event) => {
              const node = event.currentTarget;
              following.current =
                node.scrollHeight - node.scrollTop - node.clientHeight < 8;
            }}
            className="m-0 px-3 pb-3 pt-1.5 text-[11px] leading-snug font-mono text-ink-200 max-h-64 overflow-auto whitespace-pre-wrap break-all"
          >
            {run.log}
          </pre>
        </div>
      )}
    </section>
  );
}
