import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { useState } from "react";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { AlertCircle } from "@/core/ui/web/icons.web.tsx";
import { DeleteProjectModal } from "@/modules/projects/ui/web/DeleteProjectModal.web.tsx";

export function ProjectActions({
  project,
  onStart,
  onStop,
  onRestart,
  onDelete,
}: {
  project: ProjectMeta;
  onStart: () => Promise<void>;
  onStop: () => Promise<void>;
  onRestart: () => Promise<void>;
  onDelete: () => Promise<void>;
}) {
  const [busy, setBusy] = useState<"start" | "stop" | "restart" | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const confirm = useConfirm();
  const permissions = useEffectivePermissions(project.id);
  const lifecycleAllowed = permissions["projects.lifecycle.manage"] === true;
  const controlsAllowed = permissions["projects.controls.manage"] === true;
  const repairing = project.setupRepair?.state === "running";
  const canStart =
    !repairing &&
    (project.status === "stopped" ||
      project.status === "missing" ||
      project.status === "error");
  const canStop =
    project.status === "running" ||
    (project.status === "error" && project.setupFailed);
  const canRestart =
    !repairing && (project.status === "running" || project.status === "error");

  async function run(
    action: "start" | "stop" | "restart",
    operation: () => Promise<void>,
  ) {
    if (action === "restart") {
      const confirmed = await confirm({
        title: "Force-restart project",
        description: "Unsaved work inside the container is lost.",
        message: `Every process inside “${project.name}” is killed immediately — use this to recover a workspace stuck at its resource limits.`,
        confirmLabel: "Force-restart",
      });
      if (!confirmed) return;
    }
    setBusy(action);
    setErr(null);
    try {
      await operation();
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(null);
    }
  }

  return (
    <div className="space-y-3">
      <DeleteProjectModal
        open={deleteOpen}
        projectName={project.name}
        onClose={() => setDeleteOpen(false)}
        onDelete={onDelete}
      />
      {(project.setupFailed || project.setupRepair) && (
        <div
          className="rounded-lg border border-accent-yellow/30 bg-accent-yellow/[0.08] px-3 py-2.5 text-[13px]"
          role="status"
        >
          {project.setupRepair?.state === "running"
            ? "An agent is automatically repairing this project's setup."
            : project.setupRepair?.message ||
              "Automatic setup repair is waiting for the update and active chats to finish."}
          {project.setupRepair?.chatId && (
            <a
              className="mt-1 block text-accent-blue underline"
              href={`/chats/${encodeURIComponent(project.setupRepair.chatId)}`}
            >
              Open repair chat
            </a>
          )}
        </div>
      )}
      {project.errorMsg && (
        <div className="max-h-48 overflow-auto rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px] text-accent-red whitespace-pre-wrap break-words">
          {project.errorMsg}
        </div>
      )}
      {err && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
          <div className="text-accent-red break-words">{err}</div>
        </div>
      )}
      <div className="grid gap-2 sm:grid-cols-2">
        <button
          type="button"
          onClick={() => void run("start", onStart)}
          disabled={!lifecycleAllowed || !canStart || busy !== null}
          className="h-10 rounded-md border border-line bg-tint px-3 text-[13px] font-medium text-ink-100 hover:bg-tint-strong disabled:opacity-45 disabled:cursor-not-allowed"
        >
          {busy === "start" ? "Starting..." : "Start project"}
        </button>
        <button
          type="button"
          onClick={() => void run("stop", onStop)}
          disabled={!lifecycleAllowed || !canStop || busy !== null}
          className="h-10 rounded-md border border-line bg-tint px-3 text-[13px] font-medium text-ink-100 hover:bg-tint-strong disabled:opacity-45 disabled:cursor-not-allowed"
        >
          {busy === "stop" ? "Stopping..." : "Stop project"}
        </button>
      </div>
      <button
        type="button"
        onClick={() => void run("restart", onRestart)}
        disabled={!lifecycleAllowed || !canRestart || busy !== null}
        title="Host-side kill + fresh boot. Works even when the workspace is unresponsive at its resource limits."
        className="h-10 w-full rounded-md border border-line bg-tint px-3 text-[13px] font-medium text-ink-100 hover:bg-tint-strong disabled:opacity-45 disabled:cursor-not-allowed"
      >
        {busy === "restart" ? "Restarting..." : "Force restart"}
      </button>
      <button
        type="button"
        onClick={() => setDeleteOpen(true)}
        disabled={!controlsAllowed || busy !== null}
        className="h-10 w-full rounded-md border border-accent-red/30 bg-accent-red/[0.08] px-3 text-[13px] font-semibold text-accent-red hover:bg-accent-red/[0.14] disabled:opacity-45 disabled:cursor-not-allowed"
      >
        Delete project
      </button>
    </div>
  );
}
