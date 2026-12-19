import { useCallback } from "react";
import { Platform, Share } from "react-native";
import { File, Paths } from "expo-file-system";
import {
  recoveryCodeFileService,
  type RecoveryCodeFileFormat,
} from "@/modules/auth/services/recoveryCodeFileService.ts";

/**
 * Hands the displayed codes to the system share sheet. The PDF is written to
 * the cache and shared as a file where the platform shares files (iOS); the
 * text form, and the PDF on Android, share the text itself.
 */
export function useDownloadRecoveryCodes(codes: string[]) {
  return useCallback(
    async (format: RecoveryCodeFileFormat) => {
      const file = recoveryCodeFileService.build(codes, format, new Date());
      if (format === "pdf" && Platform.OS === "ios") {
        const target = new File(Paths.cache, file.filename);
        if (target.exists) target.delete();
        target.create();
        target.write(file.content);
        await Share.share({ url: target.uri });
        return;
      }
      const text = recoveryCodeFileService.build(
        codes,
        "txt",
        new Date(),
      ).content;
      await Share.share({ message: new TextDecoder().decode(text) });
    },
    [codes],
  );
}
