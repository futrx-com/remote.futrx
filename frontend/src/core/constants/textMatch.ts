// Tuning for the shared text matcher (core/services/textMatchService.ts).

/**
 * Score per matched token, by how directly it matched. The gaps are wide so a
 * stronger tier on one token always outranks a weaker tier on another.
 */
export const MATCH_TIER_SCORES = {
  exact: 120,
  prefix: 90,
  wordStart: 70,
  substring: 45,
  subsequence: 22,
  fuzzy: 14,
} as const;

/** Folded strings kept for reuse. Bounded so a long session cannot grow it without limit. */
export const FOLD_CACHE_LIMIT = 4096;
