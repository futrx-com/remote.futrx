import {
  displayPath,
  isDeletedFile,
  isNewFile,
  parseUnifiedDiff,
} from "@/modules/chat/services/diffModel.ts";
export type { DiffFile } from "@/modules/chat/services/diffModel.ts";
export type { DiffLine } from "@/modules/chat/services/diffModel.ts";

const diffModel = { displayPath, isDeletedFile, isNewFile, parseUnifiedDiff };

export function useDiffModel() {
  return diffModel;
}
