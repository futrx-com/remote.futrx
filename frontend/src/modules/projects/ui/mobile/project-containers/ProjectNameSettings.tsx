import { useEffect, useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

// Renames only the display name. The slug, and with it the container and the
// workspace path, stays as it was created.
export function ProjectNameSettings({
  project,
  canRename,
  onRename,
}: {
  project: ProjectMeta;
  canRename: boolean;
  onRename: (name: string) => Promise<void>;
}) {
  const [name, setName] = useState(project.name);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => {
    setName(project.name);
    setError(undefined);
  }, [project.id, project.name]);

  const trimmed = name.trim();
  const validationError = trimmed.includes("--")
    ? "Project name must not contain consecutive hyphens (--)."
    : undefined;
  const unchanged = trimmed === project.name;

  const submit = async () => {
    if (!trimmed || unchanged || validationError) return;
    setSaving(true);
    setError(undefined);
    try {
      await onRename(trimmed);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setSaving(false);
    }
  };

  if (!canRename) {
    return (
      <Div className="rounded-md border border-line bg-tint px-3 py-2.5">
        <Span className="text-[12.5px] text-ink-300">
          You do not have permission to rename this project.
        </Span>
      </Div>
    );
  }

  return (
    <Div className="space-y-2">
      <Div className="gap-2">
        <Input
          value={name}
          onChangeText={setName}
          onSubmitEditing={() => void submit()}
          accessibilityLabel="Project name"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          className="h-10 min-w-0 rounded-md border border-line bg-inset px-3 text-[13px] text-ink-50"
        />
        <Button
          disabled={!trimmed || unchanged || !!validationError || saving}
          onClick={() => void submit()}
          className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[13px] font-medium`}
        >
          {saving && <Ico name="Loader" className="h-3.5 w-3.5" />}
          <Span>Save</Span>
        </Button>
      </Div>
      <Span className="text-[12px] text-ink-400">
        The container and workspace keep the name{" "}
        <Span className="font-mono">{project.slug}</Span>.
      </Span>
      {(validationError || error) && (
        <Div className="rounded-md border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2">
          <Span className="text-[12.5px] text-accent-red">
            {validationError || error}
          </Span>
        </Div>
      )}
    </Div>
  );
}
