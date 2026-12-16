import { API_ROUTES } from "@/core/constants/routes.ts";
import { useFile } from "@/core/hooks/web/useFile.web.ts";
import { extensionEventService } from "@/core/state/memory/web/extensionEvents.web.ts";
import type { UploadCompletedEvent } from "@/core/models/extensionEvents.ts";
import { EXTENSION_EVENTS } from "@/modules/applications/constants/web/extensions.web.ts";
import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { Attachment } from "@/modules/chat/models/upload.ts";
import { startChatUpload } from "@/modules/chat/services/web/uploadService.web.ts";
import type { UploadHandle } from "@/modules/chat/models/web/uploadPorts.web.ts";
import { idService } from "@/modules/chat/services/web/idService.web.ts";
import { chatAttachmentService } from "@/modules/chat/services/chatAttachmentService.ts";
import { announceUpload } from "@/modules/chat/services/web/attachmentClaimPolicy.web.ts";

function emitUploadCompleted(upload: UploadCompletedEvent): void {
  extensionEventService.emit(EXTENSION_EVENTS.uploadCompleted, upload);
}

export function useAttachmentUpload(
  chatId: string,
  attachmentBasePath: string,
  projectId?: string,
) {
  const { fileService } = useFile();
  const [attachments, setAttachments] = useState<Attachment[]>([]);
  const [uploading, setUploading] = useState(false);

  // Read when an upload finishes rather than captured: doUpload is keyed on
  // chatId alone and outlives an edit to either of these.
  const attachmentBasePathRef = useRef(attachmentBasePath);
  const projectIdRef = useRef(projectId);
  // Outstanding tus handles, keyed by attachment id. Lets us abort on remove.
  const handlesRef = useRef<Map<string, UploadHandle>>(new Map());

  // Reaches state only through handlesRef and a setAttachments updater, so it
  // closes over nothing that can go stale — which is what makes [] honest here,
  // and what made the previous capture harmless rather than a bug.
  const clearAttachments = useCallback(() => {
    for (const handle of handlesRef.current.values()) void handle.abort();
    handlesRef.current.clear();
    setAttachments((prev) => {
      prev.forEach((attachment) =>
        chatAttachmentService.revokeObjectUrl(attachment),
      );
      return [];
    });
  }, []);

  useEffect(() => {
    clearAttachments();
  }, [chatId, clearAttachments]);

  useEffect(
    () => () => {
      clearAttachments();
    },
    [clearAttachments],
  );

  useEffect(() => {
    attachmentBasePathRef.current = attachmentBasePath;
    projectIdRef.current = projectId;
  }, [attachmentBasePath, projectId]);

  const doUpload = useCallback(
    async (files: File[]) => {
      if (!files.length) return;
      // Pasted screenshots all arrive named "image.png", and the server stores
      // by filename — so a second paste would overwrite the first on disk and
      // both would resolve to the same prompt path. Give every upload a unique
      // storage name derived from its attachment id (which also disambiguates
      // the tus resume fingerprint), while keeping the original name as the
      // friendly label shown in the composer chip.
      const items = files.map((file) => {
        const id = idService.random();
        const uploadName = chatAttachmentService.uniqueUploadName(
          file.name,
          id,
        );
        const uploadFile =
          uploadName === file.name
            ? file
            : new File([file], uploadName, {
                type: file.type,
                lastModified: file.lastModified,
              });
        return { id, displayName: file.name, uploadFile };
      });

      const queued: Attachment[] = items.map(
        ({ id, displayName, uploadFile }) => ({
          id,
          name: displayName,
          size: uploadFile.size,
          serverPath: "",
          isImage: uploadFile.type.startsWith("image/"),
          objectUrl: uploadFile.type.startsWith("image/")
            ? URL.createObjectURL(uploadFile)
            : undefined,
          progress: 0,
        }),
      );

      setAttachments((prev) => [...prev, ...queued]);
      setUploading(true);

      const finishedFlags: Promise<void>[] = [];
      for (let i = 0; i < items.length; i++) {
        const { uploadFile } = items[i];
        const att = queued[i];
        const done = new Promise<void>((resolve) => {
          const handle = startChatUpload(chatId, uploadFile, {
            onProgress(loaded, total) {
              const ratio = total > 0 ? loaded / total : 0;
              setAttachments((prev) =>
                prev.map((a) =>
                  a.id === att.id ? { ...a, progress: ratio } : a,
                ),
              );
            },
            onSuccess() {
              handlesRef.current.delete(att.id);
              const directory = attachmentBasePathRef.current;
              const serverPath = chatAttachmentService.absoluteUploadPath(
                directory,
                uploadFile.name,
              );
              setAttachments((prev) =>
                prev.map((a) =>
                  a.id === att.id
                    ? { ...a, progress: 1, serverPath, error: undefined }
                    : a,
                ),
              );
              // Announced after the attachment is on disk and before the
              // prompt can reference it. A handler that only observes costs
              // nothing; one that claims the attachment is moving it, and the
              // upload is not finished until it says where it went.
              const claimed = announceUpload(emitUploadCompleted, {
                chatId,
                projectId: projectIdRef.current,
                fileName: uploadFile.name,
                directory,
                path: serverPath,
                size: uploadFile.size,
              });
              if (!claimed) {
                resolve();
                return;
              }
              void claimed.then((relocated) => {
                if (relocated) {
                  setAttachments((prev) =>
                    prev.map((a) =>
                      a.id === att.id ? { ...a, serverPath: relocated } : a,
                    ),
                  );
                }
                resolve();
              });
            },
            onError(err) {
              handlesRef.current.delete(att.id);
              setAttachments((prev) =>
                prev.map((a) =>
                  a.id === att.id ? { ...a, error: err.message } : a,
                ),
              );
              resolve();
            },
          });
          handlesRef.current.set(att.id, handle);
        });
        finishedFlags.push(done);
      }

      await Promise.all(finishedFlags);
      setUploading(false);
    },
    [chatId],
  );

  const removeAttachment = useCallback((id: string) => {
    const handle = handlesRef.current.get(id);
    if (handle) {
      void handle.abort();
      handlesRef.current.delete(id);
    }
    setAttachments((prev) => {
      const target = prev.find((attachment) => attachment.id === id);
      if (target) chatAttachmentService.revokeObjectUrl(target);
      return prev.filter((attachment) => attachment.id !== id);
    });
  }, []);

  function restoreAttachments(paths: string[]) {
    clearAttachments();
    setUploading(false);
    setAttachments(
      paths.map((serverPath) => {
        const name = serverPath.split("/").pop() || serverPath;
        const isImage = fileService.viewableMediaKind(name) === "image";
        return {
          id: idService.random(),
          serverPath,
          name,
          isImage,
          size: 0,
          previewUrl: isImage
            ? API_ROUTES.chats.mediaOpen(chatId, serverPath)
            : undefined,
        };
      }),
    );
  }

  return {
    restoreAttachments,
    attachments,
    uploading,
    doUpload,
    removeAttachment,
    clearAttachments,
  };
}
