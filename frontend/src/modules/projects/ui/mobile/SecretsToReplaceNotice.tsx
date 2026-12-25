import { ScrollView } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useSecretsToReplace } from "@/modules/projects/hooks/useSecretsToReplace.ts";

/** The one notice, above the account row, about keys agents could read before. */
export function SecretsToReplaceNotice({
  signedIn,
  onOpen,
}: {
  signedIn: boolean;
  onOpen: (projectId: string) => void;
}) {
  const { projects, dismiss } = useSecretsToReplace(signedIn);
  if (projects.length === 0) return null;

  return (
    <Div
      accessibilityLabel="Replace your keys"
      className="mx-3 mb-2 rounded-panel border border-line bg-raised p-3.5"
    >
      <Div className="flex items-center gap-2">
        <Ico name="Key" className="h-4 w-4 text-ink-50" />
        <Span className="text-sm font-semibold text-ink-50">
          Replace your keys
        </Span>
      </Div>
      <Span className="mt-1 text-xs leading-4 text-ink-300">
        Remote moved these to the secrets vault. Agents could read them before,
        so create new keys and save them here.
      </Span>
      <ScrollView style={{ maxHeight: 160 }} className="mt-2">
        <Div className="gap-1">
          {projects.map((project) => (
            <Button
              key={project.projectId}
              onClick={() => onOpen(project.projectId)}
              label={`Open the secrets of ${project.name}`}
              className="rounded-lg bg-tint px-2.5 py-2"
            >
              <Div>
                <Span className="text-[13px] font-medium text-ink-50">
                  {project.name}
                </Span>
                <Span className="font-mono text-[11px] leading-4 text-ink-300">
                  {project.keys.join(", ")}
                </Span>
              </Div>
            </Button>
          ))}
        </Div>
      </ScrollView>
      <Button
        onClick={() => void dismiss()}
        className="mt-2 flex h-11 items-center justify-center rounded-full text-xs font-medium text-ink-300"
      >
        Don&apos;t show again
      </Button>
    </Div>
  );
}
