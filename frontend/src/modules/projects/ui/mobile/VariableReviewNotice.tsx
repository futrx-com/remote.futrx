import { ScrollView } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useVariableReview } from "@/modules/projects/hooks/useVariableReview.ts";

/** Link each project to its Variables and Secrets settings. */
export function VariableReviewNotice({
  email,
  onOpen,
}: {
  email: string;
  onOpen: (projectId: string) => void;
}) {
  const { projects, dismiss } = useVariableReview(email);
  if (projects.length === 0) return null;

  return (
    <Div
      accessibilityLabel="Review your variables"
      className="mx-3 mb-2 rounded-panel border border-line bg-raised p-3.5"
    >
      <Div className="flex items-center gap-2">
        <Ico name="Key" className="h-4 w-4 text-ink-50" />
        <Span className="text-sm font-semibold text-ink-50">
          Review your variables
        </Span>
      </Div>
      <Span className="mt-1 text-xs leading-4 text-ink-300">
        Agents can still read your variables. Move sensitive credentials to
        Secrets one at a time. Use a new name, test the change, then remove the
        old variable.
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
              </Div>
            </Button>
          ))}
        </Div>
      </ScrollView>
      <Button
        onClick={() => void dismiss()}
        className="mt-2 flex h-11 items-center justify-center rounded-full text-xs font-medium text-ink-300"
      >
        Dismiss
      </Button>
    </Div>
  );
}
