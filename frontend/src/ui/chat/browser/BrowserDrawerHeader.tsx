import type { ContainerApp } from "../../../models/project";
import { Crosshair, ExternalLink, Loader, Monitor, RotateCcw, X } from "../../primitives/icons";

export function BrowserDrawerHeader({
  projectName,
  apps,
  appsLoading,
  selectedPort,
  url,
  canLoad,
  inspectMode,
  onSelectPort,
  onToggleInspectMode,
  onRefresh,
  onClose,
}: {
  projectName: string;
  apps: ContainerApp[];
  appsLoading: boolean;
  selectedPort: number | null;
  url: string;
  canLoad: boolean;
  inspectMode: boolean;
  onSelectPort: (port: number | null) => void;
  onToggleInspectMode: () => void;
  onRefresh: () => void;
  onClose: () => void;
}) {
  return (
    <header class="workspace-pane-header codex-header flex flex-none flex-wrap items-center gap-2 border-b border-line bg-surface px-3 pb-2.5 md:flex-nowrap md:px-4">
      <div class="h-9 w-9 rounded-md bg-tint border border-line grid place-items-center flex-none">
        <Monitor class="w-4 h-4 text-accent-blue" />
      </div>
      <div class="min-w-0 flex-1">
        <div class="flex items-center gap-2 min-w-0">
          <h2 class="truncate text-[15px] md:text-base font-semibold text-ink-50">Browser</h2>
          <span class={`h-2 w-2 rounded-full flex-none ${canLoad ? "bg-accent-green" : "bg-ink-400"}`} />
        </div>
        {apps.length > 0 ? (
          <select
            value={selectedPort ?? ""}
            onChange={(event) => {
              const value = (event.target as HTMLSelectElement).value;
              onSelectPort(value ? Number(value) : null);
            }}
            class="mt-0.5 max-w-full truncate bg-transparent text-[12px] text-ink-300 hover:text-ink-100 focus:outline-none focus:text-ink-100 cursor-pointer"
            title={url || "Pick a running app"}
          >
            {apps.map((app) => (
              <option key={app.port} value={app.port} class="bg-surface text-ink-100">
                {appLabel(app)}
              </option>
            ))}
          </select>
        ) : (
          <div class="truncate text-[12px] text-ink-300">
            {appsLoading
              ? "Looking for running apps…"
              : projectName
                ? `No apps listening in ${projectName}`
                : "No project container"}
          </div>
        )}
      </div>

      <div class="order-4 flex w-full items-center justify-end gap-2 pt-0.5 md:contents">
        <button
          type="button"
          onClick={onToggleInspectMode}
          disabled={!canLoad}
          class={`h-9 w-9 flex-none rounded-md border grid place-items-center disabled:opacity-50 disabled:cursor-not-allowed
                  ${inspectMode
                    ? "bg-accent-blue/[0.18] border-accent-blue/35 text-accent-blue"
                    : "bg-tint hover:bg-tint-strong border-line text-ink-200"}`}
          title="Inspect element"
          aria-label="Inspect element"
          aria-pressed={inspectMode}
        >
          <Crosshair class="w-4 h-4" />
        </button>

        <button
          type="button"
          onClick={onRefresh}
          disabled={appsLoading}
          class="h-9 w-9 flex-none rounded-md bg-tint hover:bg-tint-strong border border-line text-ink-200 grid place-items-center disabled:opacity-50 disabled:cursor-wait"
          title="Refresh apps and reload preview"
          aria-label="Refresh apps and reload preview"
        >
          {appsLoading ? <Loader class="w-4 h-4 animate-spin" /> : <RotateCcw class="w-4 h-4" />}
        </button>

        <a
          href={canLoad ? url : undefined}
          target="_blank"
          rel="noopener noreferrer"
          aria-disabled={!canLoad}
          class={`h-9 w-9 flex-none rounded-md bg-tint border border-line text-ink-200 grid place-items-center
                  ${canLoad ? "hover:bg-tint-strong" : "opacity-50 cursor-not-allowed pointer-events-none"}`}
          title="Open in new tab"
          aria-label="Open browser in new tab"
        >
          <ExternalLink class="w-4 h-4" />
        </a>
      </div>

      <button
        type="button"
        onClick={onClose}
        class="order-3 h-9 w-9 flex-none rounded-md bg-tint hover:bg-tint-strong border border-line text-ink-200 grid place-items-center md:order-none"
        title="Close browser"
        aria-label="Close browser"
        data-workspace-pane-close
      >
        <X class="w-4 h-4" />
      </button>
    </header>
  );
}

function appLabel(app: ContainerApp): string {
  const name = app.process?.trim() || "process";
  return `${name} · :${app.port}`;
}
