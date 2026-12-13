import { useEffect, useRef, useState } from "preact/hooks";
import type { PasswordInviteResult } from "@/modules/users/models/user.ts";
import { invitationDeliveryCopy } from "@/modules/users/services/invitationDeliveryCopy.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import {
  invitationCredentialFileService,
  UnsupportedCredentialTextError,
} from "@/modules/users/services/invitationCredentialFileService.ts";
import { fileDownloadService } from "@/modules/auth/services/fileDownloadService.ts";

export function useCredentialCard(result: PasswordInviteResult) {
  const confirm = useConfirm();
  const copy = invitationDeliveryCopy.describe(result);
  const [revealed, setRevealed] = useState(copy.credentialsVisible);
  const [downloadError, setDownloadError] = useState<string | null>(null);
  const mounted = useRef(true);

  const { email } = result.user;
  const pdfUnsupported = invitationCredentialFileService.unsupportedReason({
    email,
  });

  // An emailed invitation hides the credentials behind a question: the user
  // already has them, so seeing them again is the admin's choice.
  useEffect(() => {
    mounted.current = true;
    if (copy.revealQuestion) {
      void confirm({
        title: "Show the credentials?",
        description: `The invitation was emailed to ${email}.`,
        message: copy.revealQuestion,
        confirmLabel: "View credentials",
        cancelLabel: "Not now",
        tone: "neutral",
      }).then((yes) => {
        if (yes && mounted.current) setRevealed(true);
      });
    }
    return () => {
      mounted.current = false;
    };
    // The card is keyed by the issue, so this runs once per result.
  }, []);

  function downloadPdf() {
    setDownloadError(null);
    try {
      const file = invitationCredentialFileService.build(
        {
          email,
          temporaryPassword: result.temporaryPassword,
          signInUrl: location.origin,
        },
        new Date(),
      );
      fileDownloadService.save(file.content, file.filename, file.mimeType);
    } catch (cause) {
      setDownloadError(
        cause instanceof UnsupportedCredentialTextError
          ? cause.message
          : "Could not create the PDF.",
      );
    }
  }

  return {
    copy,
    revealed,
    setRevealed,
    email,
    pdfUnsupported,
    downloadError,
    downloadPdf,
  };
}
