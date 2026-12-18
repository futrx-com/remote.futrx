import type { Attachment } from "@/modules/chat/models/upload.ts";
import { AttachmentChip } from "@/modules/chat/ui/web/composer/AttachmentChip.web.tsx";

export function AttachmentTray({
  attachments,
  onRemove,
}: {
  attachments: Attachment[];
  onRemove: (id: string) => void;
}) {
  if (attachments.length === 0) return null;

  return (
    <div className="px-3 pb-1 flex flex-wrap gap-2 max-h-[180px] overflow-y-auto touch-scroll scrollbar-thin">
      {attachments.map((attachment) => (
        <AttachmentChip
          key={attachment.id}
          attachment={attachment}
          onRemove={() => onRemove(attachment.id)}
        />
      ))}
    </div>
  );
}
