import { searchExcerptService } from "@/core/services/searchExcerptService.ts";

const searchExcerpt = { searchExcerptService };

export function useSearchExcerpt() {
  return searchExcerpt;
}
