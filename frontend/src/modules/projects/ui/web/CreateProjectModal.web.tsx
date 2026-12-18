import { useCreateProjectForm } from "@/modules/projects/hooks/useCreateProjectForm.ts";
import { useEffect, useRef, useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { PROJECT_MAX_SLUG_LEN } from "@/modules/projects/constants/project.ts";

import { Loader } from "@/core/ui/web/icons.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";

const MAX_NAME_LEN = 40;

export function CreateProjectModal({
  open,
  projects,
  onClose,
  onCreate,
}: {
  open: boolean;
  projects: ProjectMeta[];
  onClose: () => void;
  onCreate: (name: string) => Promise<unknown>;
}) {
  const { createProjectForm } = useCreateProjectForm();

  const [name, setName] = useState("");
  const [touched, setTouched] = useState(false);
  const [creating, setCreating] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    // Focus after the pop animation has started so the browser doesn't
    // scroll a half-positioned card into view.
    const timer = setTimeout(() => inputRef.current?.focus(), 60);
    return () => clearTimeout(timer);
  }, [open]);

  function reset() {
    setName("");
    setTouched(false);
    setCreating(false);
    setSubmitError("");
  }

  // Closing mid-create keeps the form, so reopening shows what is still being
  // created (or why it failed). Otherwise the next open starts blank.
  function close() {
    if (!creating) reset();
    onClose();
  }

  // The create request only resolves once the container is provisioned, and
  // the live project list picks up the in-flight project before that. Freeze
  // validation while creating so our own project isn't flagged as a duplicate.
  const validation = createProjectForm.validate(name, projects);
  const slug = validation.slug;
  const showError =
    !creating &&
    (!!submitError || (touched && !validation.ok && !!validation.message));
  const hint = creating
    ? "Provisioning container…"
    : submitError ||
      (touched && !validation.ok ? validation.message : "") ||
      validation.message ||
      "Lowercase letters, numbers and dashes.";
  const canSubmit = validation.ok && !creating;

  async function submit() {
    if (!canSubmit) return;
    setCreating(true);
    setSubmitError("");
    try {
      await onCreate(name.trim());
      reset();
      onClose();
    } catch (error) {
      setSubmitError("Create failed: " + (error as Error).message);
      setCreating(false);
    }
  }

  return (
    <Modal
      open={open}
      titleId="create-project-title"
      title="New project"
      subtitle="Creates a workspace container and clones nothing yet."
      onClose={close}
      footer={
        <>
          <button
            type="button"
            onClick={close}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200 transition-colors hover:bg-tint hover:text-ink-100"
          >
            {creating ? "Close" : "Cancel"}
          </button>
          <button
            type="button"
            onClick={() => void submit()}
            disabled={!canSubmit}
            className={`inline-flex items-center gap-[7px] rounded-lg border border-transparent px-[15px] py-2 text-[13px] font-medium transition-colors ${
              validation.ok
                ? "bg-accent-blue text-on-accent"
                : "cursor-not-allowed bg-tint-strong text-ink-400"
            } ${creating ? "opacity-80" : ""}`}
          >
            {creating && <Loader className="h-3.5 w-3.5 animate-spin" />}
            {creating ? "Creating…" : "Create project"}
          </button>
        </>
      }
    >
      <div className="flex flex-col gap-[7px]">
        <label
          htmlFor="create-project-name"
          className="text-xs uppercase tracking-[0.08em] text-ink-300"
        >
          Project name
        </label>
        <input
          id="create-project-name"
          ref={inputRef}
          value={name}
          onInput={(event) => {
            setName(
              (event.target as HTMLInputElement).value.slice(0, MAX_NAME_LEN),
            );
            setTouched(true);
            setSubmitError("");
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") void submit();
          }}
          placeholder="e.g. futrx-web"
          autoComplete="off"
          spellCheck={false}
          maxLength={MAX_NAME_LEN}
          disabled={creating}
          className={`theme-submenu-surface w-full rounded-[9px] border bg-raised px-3 py-2.5 font-mono text-sm text-ink-100 outline-none transition-[border-color,box-shadow] duration-150 ${
            showError
              ? "border-accent-red/60 shadow-[0_0_0_3px_rgba(255,123,114,.12)]"
              : touched && (validation.ok || creating)
                ? "border-line-strong shadow-[0_0_0_3px_rgba(138,180,255,.14)]"
                : "border-line-strong"
          }`}
        />
        <div className="flex min-h-[18px] items-center justify-between gap-3">
          <div
            className={`text-xs ${showError ? "text-accent-red" : "text-ink-400"}`}
          >
            {hint}
          </div>
          <div className="text-[11.5px] tabular-nums text-ink-400">
            {name ? `${name.trim().length}/${PROJECT_MAX_SLUG_LEN}` : ""}
          </div>
        </div>
      </div>

      <div className="flex flex-col gap-2 rounded-[10px] border border-line bg-tint px-3.5 py-3">
        <div className="flex items-baseline justify-between gap-3">
          <span className="text-xs text-ink-300">Container</span>
          <span className="font-mono text-[12.5px] text-ink-200">
            {slug || "—"}
          </span>
        </div>
        <div className="flex items-baseline justify-between gap-3">
          <span className="text-xs text-ink-300">Path</span>
          <span className="truncate font-mono text-[12.5px] text-ink-200">
            {createProjectForm.pathPreview(projects, slug)}
          </span>
        </div>
      </div>
    </Modal>
  );
}
