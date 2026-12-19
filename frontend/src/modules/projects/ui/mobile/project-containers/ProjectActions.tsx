import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { useState } from "react";
import { ScrollView } from "react-native";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { DeleteProjectModal } from "@/modules/projects/ui/mobile/DeleteProjectModal.tsx";

const ACTION =
  "h-10 items-center justify-center rounded-md border border-line bg-tint px-3 text-[13px] font-medium text-ink-100";

export function ProjectActions({
  project,
  onStart,
  onStop,
  onRestart,
  onDelete,
  onOpenChat,
}: {
  project: ProjectMeta;
  onStart: () => Promise<void>;
  onStop: () => Promise<void>;
  onRestart: () => Promise<void>;
  onDelete: () => Promise<void>;
  /** Opens a chat by id; web does this with a link. */
  onOpenChat?: (chatId: string) => void;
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
    <Div className="space-y-3">
      <DeleteProjectModal
        open={deleteOpen}
        projectName={project.name}
        onClose={() => setDeleteOpen(false)}
        onDelete={onDelete}
      />
      {(project.setupFailed || project.setupRepair) && (
        <Div
          accessibilityRole="summary"
          className="rounded-lg border border-accent-yellow/30 bg-accent-yellow/[0.08] px-3 py-2.5"
        >
          <Span className="text-[13px] text-ink-100">
            {project.setupRepair?.state === "running"
              ? "An agent is automatically repairing this project's setup."
              : project.setupRepair?.message ||
                "Automatic setup repair is waiting for the update and active chats to finish."}
          </Span>
          {!!project.setupRepair?.chatId && !!onOpenChat && (
            <Button
              onClick={() => onOpenChat(project.setupRepair!.chatId!)}
              className="mt-1 self-start text-[13px] text-accent-blue underline"
            >
              Open repair chat
            </Button>
          )}
        </Div>
      )}
      {!!project.errorMsg && (
        <ScrollView
          className="max-h-48 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5"
          nestedScrollEnabled
        >
          <Span className="text-[13px] text-accent-red">
            {project.errorMsg}
          </Span>
        </ScrollView>
      )}
      {!!err && (
        <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5">
          <Ico
            name="AlertCircle"
            className="mt-0.5 h-4 w-4 flex-none text-accent-red"
          />
          <Span className="flex-1 text-[13px] text-accent-red">{err}</Span>
        </Div>
      )}
      <Div className="gap-2">
        <Button
          onClick={() => void run("start", onStart)}
          disabled={!lifecycleAllowed || !canStart || busy !== null}
          className={ACTION}
        >
          {busy === "start" ? "Starting..." : "Start project"}
        </Button>
        <Button
          onClick={() => void run("stop", onStop)}
          disabled={!lifecycleAllowed || !canStop || busy !== null}
          className={ACTION}
        >
          {busy === "stop" ? "Stopping..." : "Stop project"}
        </Button>
      </Div>
      <Button
        onClick={() => void run("restart", onRestart)}
        disabled={!lifecycleAllowed || !canRestart || busy !== null}
        className={`${ACTION} w-full`}
      >
        {busy === "restart" ? "Restarting..." : "Force restart"}
      </Button>
      <Button
        onClick={() => setDeleteOpen(true)}
        disabled={!controlsAllowed || busy !== null}
        className="h-10 w-full items-center justify-center rounded-md border border-accent-red/30 bg-accent-red/[0.08] px-3 text-[13px] font-semibold text-accent-red"
      >
        Delete project
      </Button>
    </Div>
  );
}
