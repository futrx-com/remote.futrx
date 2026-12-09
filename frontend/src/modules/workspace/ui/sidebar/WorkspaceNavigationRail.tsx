import { Download, Home, InstallPackage, PanelLeft } from "@/core/ui/icons.tsx";

export function WorkspaceNavigationRail({
  activeDestination,
  sidebarCollapsed,
  onToggleSidebar,
  updateTag,
  onHome,
  onApplications,
  onUpdates,
}: {
  activeDestination?: string;
  sidebarCollapsed: boolean;
  onToggleSidebar: () => void;
  updateTag: string | null;
  onHome: () => void;
  onApplications: () => void;
  onUpdates: () => void;
}) {
  const destinations = [
    { id: "home", label: "Home", Icon: Home, onClick: onHome },
    {
      id: "applications",
      label: "Applications",
      Icon: InstallPackage,
      onClick: onApplications,
    },
    { id: "updates", label: "Updates", Icon: Download, onClick: onUpdates },
  ];

  const toggleLabel = sidebarCollapsed ? "Expand sidebar" : "Collapse sidebar";

  return (
    <nav
      aria-label="Workspace navigation"
      class="absolute inset-y-0 start-0 flex w-12 flex-col items-center gap-1 overflow-y-auto border-e border-line bg-app py-2 md:w-11"
    >
      {destinations.map(({ id, label, Icon, onClick }) => (
        <button
          key={id}
          type="button"
          aria-label={label}
          title={
            id === "updates" && updateTag
              ? "Updates · " + updateTag + " available"
              : label
          }
          aria-current={activeDestination === id ? "page" : undefined}
          onClick={onClick}
          class="pressable relative grid h-11 w-11 flex-none place-items-center rounded-lg text-ink-300
                 hover:bg-tint-strong hover:text-ink-50 aria-[current=page]:bg-tint-strong aria-[current=page]:text-ink-50
                 md:h-8 md:w-8"
        >
          <Icon class="h-[17px] w-[17px]" aria-hidden="true" />
          {id === "updates" && updateTag && (
            <span
              class="absolute end-1.5 top-1.5 size-1.5 rounded-full bg-accent-blue"
              aria-hidden="true"
            />
          )}
        </button>
      ))}
      <button
        type="button"
        aria-label={toggleLabel}
        title={toggleLabel}
        aria-expanded={!sidebarCollapsed}
        onClick={onToggleSidebar}
        class="pressable mt-auto hidden h-8 w-8 flex-none place-items-center rounded-lg text-ink-300
               hover:bg-tint-strong hover:text-ink-50 md:grid"
      >
        <PanelLeft class="h-[17px] w-[17px]" aria-hidden="true" />
      </button>
    </nav>
  );
}
