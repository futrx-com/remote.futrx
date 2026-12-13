import { findImageSyntaxAt } from "@/modules/chat/services/extractImageSyntax.ts";

const extractImageSyntax = { findImageSyntaxAt };

export function useExtractImageSyntax() {
  return extractImageSyntax;
}
