import { Play } from "@/core/ui/web/icons.web.tsx";
import { openMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";
export function MediaPreview({
  url,
  name,
  kind,
  alt,
  title,
  attachment = false,
}: {
  url: string;
  name: string;
  kind: "image" | "video";
  alt?: string;
  title: string;
  attachment?: boolean;
}) {
  return (
    <a
      href={url}
      target="_blank"
      rel="noopener noreferrer"
      title={title}
      aria-label={`Open ${name} in viewer`}
      onClick={(e) => {
        if (e.button !== 0 || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey)
          return;
        e.preventDefault();
        openMediaViewer({ url, name, kind });
      }}
      className={`group relative inline-flex max-w-full flex-col overflow-hidden rounded-xl border border-line bg-surface align-middle hover:ring-2 hover:ring-accent-blue/55 ${attachment ? "size-20" : "my-2 w-fit"}`}
    >
      <span className="relative grid place-items-center overflow-hidden bg-black/10">
        {kind === "video" ? (
          <>
            <video
              src={url}
              preload="metadata"
              muted
              playsInline
              className={`pointer-events-none w-full ${attachment ? "h-20 object-cover" : "object-contain max-h-80 min-h-32"}`}
            />
            <span className="absolute grid size-9 place-items-center rounded-full border border-white/30 bg-black/65 text-white shadow-lg group-hover:bg-black/85">
              <Play className="size-5" />
            </span>
          </>
        ) : (
          <img
            src={url}
            alt={alt || name}
            loading="lazy"
            className={`block ${attachment ? "size-20 object-cover" : "max-w-full object-contain max-h-72"}`}
          />
        )}
      </span>
      {!attachment && kind === "video" && (
        <span className="truncate px-3 py-2 text-left text-xs text-ink-100">
          {alt || name}
        </span>
      )}
    </a>
  );
}
