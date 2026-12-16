import { startResumableUpload } from "@/core/transport/http/web/tusUpload.web.ts";
import type { UploadHandle } from "@/modules/chat/models/web/uploadPorts.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import { DEFAULT_UPLOAD_MEDIA_TYPE } from "@/core/constants/web/api.web.ts";

interface ChatUploadCallbacks {
  onProgress: (loaded: number, total: number) => void;
  onSuccess: () => void;
  onError: (error: Error) => void;
}

/**
 * Start a resumable upload for one file via the tus protocol. Survives
 * connection drops automatically; survives browser tab close via the
 * fingerprint-keyed URL store in localStorage.
 */
export function startChatUpload(
  chatId: string,
  file: File,
  cb: ChatUploadCallbacks,
): UploadHandle {
  return startResumableUpload(file, {
    endpoint: API_ROUTES.uploads,
    // Resume identity. tus-js-client stores the upload URL in localStorage
    // keyed by this fingerprint so a tab refresh / browser restart can
    // continue from the last server-acknowledged byte.
    fingerprint: async () =>
      `chat:${chatId}:${file.name}:${file.size}:${file.lastModified}`,
    metadata: {
      chatId,
      filename: file.name,
      filetype: file.type || DEFAULT_UPLOAD_MEDIA_TYPE,
    },
    onError(error) {
      cb.onError(error);
    },
    onProgress(loaded, total) {
      cb.onProgress(loaded, total);
    },
    onSuccess() {
      cb.onSuccess();
    },
  });
}
