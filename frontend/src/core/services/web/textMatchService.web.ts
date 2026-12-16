// Scored keyword matching over plain text.
//
// The sidebar used to test `haystack.includes(query)`, which missed reordered
// words ("futrx remote" vs "remote.futrx"), separator variants, and typos, and
// gave no way to rank one hit above another. This replaces that with a scored
// match that also reports where it hit, so the UI can highlight.
//
// Comparison runs over already-folded text (see textFoldService), which is
// length-preserving, so every offset this file reports is a valid offset into
// the caller's original string.
//
// Leaf service: it knows about text, never about chats or filters.

import { MATCH_TIER_SCORES } from "@/core/constants/web/textMatch.web.ts";
import type { FieldMatch, MatchSpan } from "@/core/models/web/textMatch.web.ts";
import { foldText } from "@/core/services/web/textFoldService.web.ts";

/**
 * What counts as part of a word, in any script: letters, digits and the
 * combining marks that attach to them. Everything else -- spaces, punctuation,
 * symbols, emoji -- separates words.
 *
 * Latin-only classes (`[a-z0-9]`) were what made Arabic, Cyrillic, Hebrew, Greek
 * and CJK queries tokenize to nothing, and a query with no tokens reads as "no
 * keyword", so the surfaces answered it with the unfiltered list.
 */
const WORD_CHAR = /[\p{L}\p{N}\p{M}]/u;
const WORD_RUN = /[\p{L}\p{N}\p{M}]+/gu;

/**
 * Where one word ends and the next begins with no separator to say so: a
 * lowercase letter or digit meeting a capital, and a letter meeting a digit.
 * Splitting there is what makes `workspaceSidebarState` three words and not one.
 */
const CAMEL_BOUNDARY = /(\p{Ll}|\p{N})(\p{Lu})/gu;
const LETTER_DIGIT_BOUNDARY = /(\p{L})(\p{N})/gu;

class TextMatchService {
  /**
   * Split a query or field into comparable tokens. Breaks on separators and on
   * camelCase boundaries, so `workspaceSidebarState.ts` yields
   * ["workspace", "sidebar", "state", "ts"], and words in every script survive:
   * "مرحبا بكم" is two tokens, not none.
   *
   * A run of punctuation or symbols normally separates rather than matches --
   * that is what lets the query "remote.futrx" find a chat titled "remote
   * futrx". But when a whitespace-separated chunk holds no word characters at
   * all, separating is all it could do, and the user is plainly searching for
   * the character itself, so the chunk is kept as a literal token. That is how
   * "→", "#" or "?!" become searchable instead of tokenizing to nothing.
   */
  tokenize(value: string, fold = foldText): string[] {
    if (!value) return [];
    const withBoundaries = value
      .replace(CAMEL_BOUNDARY, "$1 $2")
      .replace(LETTER_DIGIT_BOUNDARY, "$1 $2");

    const tokens: string[] = [];
    for (const chunk of fold(withBoundaries).split(/\s+/)) {
      if (!chunk) continue;
      const words = chunk.match(WORD_RUN);
      if (words) tokens.push(...words);
      else tokens.push(chunk);
    }
    return tokens;
  }

  /**
   * Match every query token against one already-folded field. Returns null
   * unless all tokens match, so extra words narrow rather than widen the
   * result set.
   */
  matchField(folded: string, queryTokens: string[]): FieldMatch | null {
    if (queryTokens.length === 0) return { score: 0, spans: [] };
    if (!folded) return null;

    let score = 0;
    const spans: MatchSpan[] = [];
    for (const token of queryTokens) {
      const hit = this.#matchToken(folded, token);
      if (!hit) return null;
      score += hit.score;
      spans.push(...hit.spans);
    }
    return { score, spans: this.#mergeSpans(spans) };
  }

  /** Match one already-folded token against one already-folded field. */
  #matchToken(folded: string, token: string): FieldMatch | null {
    if (!folded || !token) return null;

    const direct = folded.indexOf(token);
    if (direct >= 0) {
      const spans = [{ start: direct, end: direct + token.length }];
      if (folded.length === token.length)
        return { score: MATCH_TIER_SCORES.exact, spans };
      if (direct === 0) return { score: MATCH_TIER_SCORES.prefix, spans };
      if (this.#isWordStart(folded, direct)) {
        return { score: MATCH_TIER_SCORES.wordStart, spans };
      }
      return { score: MATCH_TIER_SCORES.substring, spans };
    }

    // Typo tolerance runs per word rather than across the whole field, so an
    // edit budget can't be spent bridging unrelated words.
    const budget = this.#allowedTypos(token);
    if (budget > 0) {
      // matchAll iterates a clone of the pattern, so the scan cannot be
      // disturbed by -- or leave a lastIndex behind for -- another caller.
      for (const word of folded.matchAll(WORD_RUN)) {
        if (this.#withinEditDistance(word[0], token, budget)) {
          return {
            score: MATCH_TIER_SCORES.fuzzy,
            spans: [{ start: word.index, end: word.index + word[0].length }],
          };
        }
      }
    }

    const subsequence = this.#matchSubsequence(folded, token);
    if (subsequence)
      return { score: MATCH_TIER_SCORES.subsequence, spans: subsequence };

    return null;
  }

  /**
   * True when the character before `index` ends a word, making `index` a word
   * start. A lone surrogate half reads as a non-word character, which is the
   * right answer: an emoji before the match is a boundary.
   */
  #isWordStart(folded: string, index: number): boolean {
    if (index === 0) return true;
    return !WORD_CHAR.test(folded[index - 1]);
  }

  /** Typo tolerance scales with token length; short tokens get none. */
  #allowedTypos(token: string): number {
    if (token.length <= 3) return 0;
    if (token.length <= 6) return 1;
    return 2;
  }

  /**
   * Levenshtein distance with an early bail-out once it provably exceeds `max`.
   * Bounded so a long title can never cost more than a few rows of work.
   */
  #withinEditDistance(a: string, b: string, max: number): boolean {
    if (a === b) return true;
    if (Math.abs(a.length - b.length) > max) return false;

    let previous = new Array<number>(b.length + 1);
    let current = new Array<number>(b.length + 1);
    for (let j = 0; j <= b.length; j += 1) previous[j] = j;

    for (let i = 1; i <= a.length; i += 1) {
      current[0] = i;
      let rowBest = current[0];
      for (let j = 1; j <= b.length; j += 1) {
        const substitution = previous[j - 1] + (a[i - 1] === b[j - 1] ? 0 : 1);
        current[j] = Math.min(
          current[j - 1] + 1,
          previous[j] + 1,
          substitution,
        );
        if (current[j] < rowBest) rowBest = current[j];
      }
      if (rowBest > max) return false;
      const swap = previous;
      previous = current;
      current = swap;
    }
    return previous[b.length] <= max;
  }

  /**
   * Find `token` as an ordered subsequence of `folded` in which every
   * character starts a word or continues the one matched just before it.
   * Catches acronym-ish input like "wss" for "workspace sidebar state" and
   * "sbst" for "sidebar state", but not letters scattered through words:
   * "test" does not match "Postgres migration".
   */
  #matchSubsequence(folded: string, token: string): MatchSpan[] | null {
    const positions: number[] = [];
    // A (token index, cursor) pair that failed once fails every time; keeping
    // them bounds the backtracking to the field's length per character.
    const failed = new Set<number>();
    const place = (index: number, cursor: number): boolean => {
      if (index === token.length) return true;
      const key = index * (folded.length + 1) + cursor;
      if (failed.has(key)) return false;
      const char = token[index];
      // Continuing the previous match keeps a run whole, so try it first.
      if (index > 0 && folded[cursor] === char) {
        positions.push(cursor);
        if (place(index + 1, cursor + 1)) return true;
        positions.pop();
      }
      for (
        let at = folded.indexOf(char, cursor);
        at >= 0;
        at = folded.indexOf(char, at + 1)
      ) {
        if (!this.#isWordStart(folded, at)) continue;
        positions.push(at);
        if (place(index + 1, at + 1)) return true;
        positions.pop();
      }
      failed.add(key);
      return false;
    };
    if (!place(0, 0)) return null;

    const spans: MatchSpan[] = [];
    for (const at of positions) {
      const last = spans[spans.length - 1];
      if (last && last.end === at) last.end = at + 1;
      else spans.push({ start: at, end: at + 1 });
    }
    return spans;
  }

  /** Sort and coalesce overlapping/adjacent spans so highlighting stays clean. */
  #mergeSpans(spans: MatchSpan[]): MatchSpan[] {
    if (spans.length <= 1) return spans;
    const sorted = [...spans].sort((left, right) => left.start - right.start);
    const merged: MatchSpan[] = [sorted[0]];
    for (let i = 1; i < sorted.length; i += 1) {
      const last = merged[merged.length - 1];
      const next = sorted[i];
      if (next.start <= last.end) last.end = Math.max(last.end, next.end);
      else merged.push({ ...next });
    }
    return merged;
  }
}

export const textMatchService = new TextMatchService();
