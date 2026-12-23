import { Div } from "@/core/ui/mobile/Dom";
import type { ProjectStatus } from "@/modules/projects/models/project";

const cls: Record<string, string> = {
  running: "bg-accent-green",
  stopped: "bg-ink-400",
  error: "bg-accent-red",
  missing: "bg-accent-red/60 border border-accent-red",
  "": "bg-ink-400",
};

const label: Record<string, string> = {
  provisioning: "Provisioning",
  running: "Running",
  stopped: "Stopped",
  error: "Error",
  missing: "Missing - needs reprovision",
  "": "Unknown",
};

export function ProjectStatusDot({ status }: { status: ProjectStatus }) {
  return (
    <Div
      accessibilityLabel={label[status] ?? "Unknown"}
      className={`h-2 w-2 flex-none rounded-full ${
        status === "provisioning"
          ? "bg-accent-yellow animate-pulse"
          : (cls[status] ?? "bg-ink-400")
      }`}
    />
  );
}
