import { fileService } from "@/core/services/web/fileService.web.ts";

const file = { fileService };

export function useFile() {
  return file;
}
