import { ScrollView } from "react-native";
import type { ReleaseNotesController } from "@/modules/server/hooks/useReleaseNotes.ts";
import { Markdown } from "@/modules/chat/ui/mobile/markdown/Markdown.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function ReleaseNotes({
  tag,
  controller,
}: {
  tag: string;
  controller: ReleaseNotesController;
}) {
  const { notes, loading, error, retry } = controller;
  return (
    <Div
      accessibilityLabel={`Release notes for ${tag}`}
      className="rounded-card border border-line bg-surface p-4"
    >
      <Span
        accessibilityRole="header"
        className="text-[13.5px] font-semibold text-ink-50"
      >
        Release notes · {tag}
      </Span>
      {loading ? (
        <Div
          accessibilityRole="summary"
          className="mt-3 flex items-center gap-2"
        >
          <Ico name="Loader" className="h-3.5 w-3.5 text-ink-300" />
          <Span className="text-[12.5px] text-ink-300">
            Loading release notes…
          </Span>
        </Div>
      ) : error ? (
        <Div className="mt-3 flex flex-wrap items-center gap-2">
          <Span
            accessibilityRole="summary"
            className="text-[12.5px] text-ink-300"
          >
            {error}
          </Span>
          <Button onClick={retry} className="text-[12.5px] text-accent-blue">
            Retry release notes
          </Button>
        </Div>
      ) : notes?.body ? (
        <ScrollView
          accessibilityLabel="Release notes content"
          nestedScrollEnabled
          className="mt-3 max-h-80"
        >
          <Markdown>{notes.body}</Markdown>
        </ScrollView>
      ) : (
        <Span className="mt-3 text-[12.5px] text-ink-300">
          No release notes were included with this version.
        </Span>
      )}
    </Div>
  );
}
