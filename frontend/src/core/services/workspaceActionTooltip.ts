export function workspaceActionTooltipClass(
  placement: "below" | "left",
  open: boolean,
): string {
  const base =
    "workspace-action-tooltip pointer-events-none absolute z-50 whitespace-nowrap rounded-control border border-line bg-raised px-2 py-1 text-[11px] font-medium text-ink-100 shadow-pop transition-[opacity,transform] duration-150 motion-reduce:transition-none";
  return `${base} ${
    placement === "below"
      ? `right-0 top-full mt-2 ${open ? "translate-y-0 opacity-100" : "-translate-y-1 opacity-0"}`
      : `right-full top-1/2 mr-2 -translate-y-1/2 ${open ? "translate-x-0 opacity-100" : "translate-x-1 opacity-0"}`
  }`;
}
