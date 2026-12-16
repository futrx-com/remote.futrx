import { FOLD_CACHE_LIMIT } from "@/core/constants/web/textMatch.web.ts";
import { foldText } from "@/core/services/web/textFoldService.web.ts";

const cache = new Map<string, string>();

export function foldCachedText(value: string): string {
  if (!value) return "";
  const cached = cache.get(value);
  if (cached !== undefined) return cached;

  const folded = foldText(value);
  if (cache.size < FOLD_CACHE_LIMIT) cache.set(value, folded);
  return folded;
}
