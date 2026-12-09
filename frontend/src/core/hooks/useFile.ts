import { fileService } from "@/core/services/fileService.ts";

const file = { fileService };

export function useFile() {
  return file;
}
