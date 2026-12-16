import { findImageSyntaxAt } from "@/modules/chat/services/web/extractImageSyntax.web.ts";

const extractImageSyntax = { findImageSyntaxAt };

export function useExtractImageSyntax() {
  return extractImageSyntax;
}
