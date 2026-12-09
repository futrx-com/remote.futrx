import type { ContainerApp } from "../../../models/project";
import type { AgentBrowserStatus } from "../../../models/project";
import { Crosshair, ExternalLink, Key, Loader, Monitor, RotateCcw, Square, X } from "../../primitives/icons";

const guiStatusLabel: Record<AgentBrowserStatus, string> = {
  idle: "off",
  starting: "starting…",
  ready: "connected",
  "core-ready": "core ready",
  error: "failed",
  stopped: "stopped",
};

export function BrowserDrawerHeader({
  projectName,
  apps,
  appsLoading,
  selectedPort,
  url,
  canLoad,
  inspectMode,
  guiMode,
  guiStatus,
  onSelectPort,
  onToggleInspectMode,
  onToggleGuiMode,
  onStopGui,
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
  guiMode: boolean;
  guiStatus: AgentBrowserStatus;
  onSelectPort: (port: number | null) => void;
  onToggleInspectMode: () => void;
  onToggleGuiMode: () => void;
  onStopGui: () => void;
  onRefresh: () => void;
  onClose: () => void;
}) {
  return (
    <header class="workspace-pane-header surface-header flex-wrap md:flex-nowrap">
      <div class="surface-tab">
        <Monitor class="h-3.5 w-3.5 flex-none" />
        <h2 class="truncate">{guiMode ? "Agent browser" : "Browser"}</h2>
        <span
          class={`h-1.5 w-1.5 flex-none rounded-full ${
            (guiMode ? guiStatus === "ready" : canLoad) ? "bg-accent-green" : "bg-ink-400"
          }`}
        />
      </div>
      <div class="surface-status">
        {guiMode ? (
          <div class="truncate">
            {`Live login session · ${guiStatusLabel[guiStatus]}`}
          </div>
        ) : apps.length > 0 ? (
          <select
            value={selectedPort ?? ""}
            onChange={(event) => {
              const value = (event.target as HTMLSelectElement).value;
              onSelectPort(value ? Number(value) : null);
            }}
            class="max-w-full truncate bg-transparent text-[12px] text-ink-300 hover:text-ink-100 focus:text-ink-100 cursor-pointer"
            title={url || "Pick a running app"}
          >
            {apps.map((app) => (
              <option key={app.port} value={app.port} class="bg-surface text-ink-100">
                {appLabel(app)}
              </option>
            ))}
          </select>
        ) : (
          <div class="truncate">
            {appsLoading
              ? "Looking for running apps…"
              : projectName
                ? `No apps listening in ${projectName}`
                : "No project container"}
          </div>
        )}
      </div>

      <div class="order-4 flex w-full items-center justify-end gap-1 pb-1.5 md:contents">
        <button
          type="button"
          onClick={onToggleGuiMode}
          class="surface-action"
          title="Agent browser — log into a site and let the agent drive it"
          aria-label="Toggle agent browser"
          aria-pressed={guiMode}
        >
          <Key class="w-4 h-4" />
        </button>

        {guiMode && (
          <button
            type="button"
            onClick={onStopGui}
            disabled={guiStatus !== "ready"}
            class="surface-action"
            title="Stop the agent browser"
            aria-label="Stop the agent browser"
          >
            <Square class="w-4 h-4" />
          </button>
        )}

        {!guiMode && (
          <button
            type="button"
            onClick={onToggleInspectMode}
            disabled={!canLoad}
            class="surface-action"
            title="Inspect element"
            aria-label="Inspect element"
            aria-pressed={inspectMode}
          >
            <Crosshair class="w-4 h-4" />
          </button>
        )}

        <button
          type="button"
          onClick={onRefresh}
          disabled={guiMode ? guiStatus !== "ready" : appsLoading}
          class="surface-action"
          title={guiMode ? "Reload the agent browser" : "Refresh apps and reload preview"}
          aria-label={guiMode ? "Reload the agent browser" : "Refresh apps and reload preview"}
        >
          {appsLoading && !guiMode ? <Loader class="w-4 h-4 animate-spin" /> : <RotateCcw class="w-4 h-4" />}
        </button>

        {!guiMode && (
          <a
            href={canLoad ? url : undefined}
            target="_blank"
            rel="noopener noreferrer"
            aria-disabled={!canLoad}
            class={`surface-action ${canLoad ? "" : "pointer-events-none"}`}
            title="Open in new tab"
            aria-label="Open browser in new tab"
          >
            <ExternalLink class="w-4 h-4" />
          </a>
        )}
      </div>

      <button
        type="button"
        onClick={onClose}
        class="surface-action order-3 md:order-none"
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
