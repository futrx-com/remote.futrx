import { findImageSyntaxAt } from "@/modules/chat/services/extractImageSyntax.web.ts";

const extractImageSyntax = { findImageSyntaxAt };

export function useExtractImageSyntax() {
  return extractImageSyntax;
}
