import { useCallback } from "preact/hooks";
import {
  recoveryCodeFileService,
  type RecoveryCodeFileFormat,
} from "@/modules/auth/services/web/recoveryCodeFileService.web.ts";
import { fileDownloadService } from "@/modules/auth/services/web/fileDownloadService.web.ts";

export function useDownloadRecoveryCodes(codes: string[]) {
  // The codes are shown once. Build the download from the displayed values.
  return useCallback(
    (format: RecoveryCodeFileFormat) => {
      const file = recoveryCodeFileService.build(codes, format, new Date());
      fileDownloadService.save(file.content, file.filename, file.mimeType);
    },
    [codes],
  );
}
