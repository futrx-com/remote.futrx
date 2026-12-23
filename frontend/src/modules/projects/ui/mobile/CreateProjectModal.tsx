import { useRef, useState } from "react";
import {
  ActivityIndicator,
  KeyboardAvoidingView,
  Modal,
  Platform,
  Pressable,
  type TextInput,
} from "react-native";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useTheme } from "@/core/ui/mobile/Controls";
import { PROJECT_MAX_SLUG_LEN } from "@/modules/projects/constants/project";
import { useCreateProjectForm } from "@/modules/projects/hooks/useCreateProjectForm";
import type { ProjectMeta } from "@/modules/projects/models/project";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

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
  onCreate: (name: string) => Promise<void>;
}) {
  const { createProjectForm } = useCreateProjectForm();
  const theme = useTheme();
  const input = useRef<TextInput>(null);
  const submitting = useRef(false);
  const [name, setName] = useState("");
  const [touched, setTouched] = useState(false);
  const [creating, setCreating] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const validation = createProjectForm.validate(name, projects);
  const showError =
    !creating &&
    (!!submitError || (touched && !validation.ok && !!validation.message));

  function reset() {
    setName("");
    setTouched(false);
    setSubmitError("");
  }

  function close() {
    if (!submitting.current) reset();
    onClose();
  }

  async function submit() {
    if (!validation.ok || submitting.current) return;
    submitting.current = true;
    setCreating(true);
    setSubmitError("");
    try {
      await onCreate(name.trim());
      reset();
      onClose();
    } catch (error) {
      setSubmitError(
        `Create failed: ${error instanceof Error ? error.message : String(error)}`,
      );
    } finally {
      submitting.current = false;
      setCreating(false);
    }
  }

  return (
    <Modal
      visible={open}
      transparent
      animationType="fade"
      onRequestClose={close}
      onShow={() => input.current?.focus()}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === "ios" ? "padding" : undefined}
        style={[
          { flex: 1 },
          themeVars[theme === palette.dark ? "dark" : "light"],
        ]}
        className="items-center justify-center bg-black/50 px-4"
      >
        <Pressable
          className="absolute inset-0"
          onPress={close}
          accessibilityLabel="Dismiss new project"
        />
        <Div
          accessibilityViewIsModal
          className="w-full max-w-[440px] gap-4 rounded-panel border border-line bg-raised p-5 shadow-modal"
        >
          <Div className="flex items-center justify-between gap-2">
            <Span className="text-base font-semibold text-ink-50">
              New project
            </Span>
            <Button
              onClick={close}
              label="Close"
              className="grid h-8 w-8 place-items-center rounded-lg text-ink-300"
            >
              <Ico name="X" className="h-4 w-4" />
            </Button>
          </Div>
          <Span className="text-sm text-ink-300">
            Creates a workspace container and clones nothing yet.
          </Span>
          <Div className="gap-[7px]">
            <Span className="text-xs uppercase tracking-[0.08em] text-ink-300">
              Project name
            </Span>
            <Input
              ref={input}
              value={name}
              onChangeText={(text) => {
                setName(text);
                setTouched(true);
                setSubmitError("");
              }}
              onSubmitEditing={() => void submit()}
              accessibilityLabel="Project name"
              placeholder="e.g. futrx-web"
              autoCapitalize="none"
              autoCorrect={false}
              maxLength={MAX_NAME_LEN}
              editable={!creating}
              className={`min-h-11 w-full rounded-[9px] border bg-raised font-mono text-sm text-ink-100 ${showError ? "border-accent-red/60" : "border-line-strong"}`}
              style={{ paddingHorizontal: 12 }}
            />
            <Div
              className="flex min-h-[18px] items-center justify-between gap-3"
              accessibilityLiveRegion="polite"
            >
              <Span
                className={`flex-1 text-xs ${showError ? "text-accent-red" : "text-ink-400"}`}
              >
                {creating
                  ? "Provisioning container…"
                  : submitError ||
                    validation.message ||
                    "Lowercase letters, numbers and dashes."}
              </Span>
              {!!name && (
                <Span className="text-[11.5px] tabular-nums text-ink-400">{`${name.trim().length}/${PROJECT_MAX_SLUG_LEN}`}</Span>
              )}
            </Div>
          </Div>
          <Div className="gap-2 rounded-[10px] border border-line bg-tint px-3.5 py-3">
            <Div className="flex items-center justify-between gap-3">
              <Span className="text-xs text-ink-300">Container</Span>
              <Span className="font-mono text-[12.5px] text-ink-200">
                {validation.slug || "—"}
              </Span>
            </Div>
            <Div className="flex items-center justify-between gap-3">
              <Span className="text-xs text-ink-300">Path</Span>
              <Span className="shrink truncate font-mono text-[12.5px] text-ink-200">
                {createProjectForm.pathPreview(projects, validation.slug)}
              </Span>
            </Div>
          </Div>
          <Div className="flex justify-end gap-2">
            <Button
              onClick={close}
              className="min-h-11 justify-center rounded-lg border border-line-strong px-3.5 text-[13px] text-ink-200"
            >
              {creating ? "Close" : "Cancel"}
            </Button>
            <Button
              onClick={() => void submit()}
              disabled={creating || !validation.ok}
              className={`inline-flex min-h-11 items-center gap-[7px] rounded-lg px-[15px] text-[13px] font-medium ${validation.ok ? "bg-accent-blue text-on-accent" : "bg-tint-strong text-ink-400"}`}
            >
              {creating && (
                <ActivityIndicator size="small" color={theme.bright} />
              )}
              <Span>{creating ? "Creating…" : "Create project"}</Span>
            </Button>
          </Div>
        </Div>
      </KeyboardAvoidingView>
    </Modal>
  );
}
