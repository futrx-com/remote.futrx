import { searchExcerptService } from "@/core/services/web/searchExcerptService.web.ts";

const searchExcerpt = { searchExcerptService };

export function useSearchExcerpt() {
  return searchExcerpt;
}
