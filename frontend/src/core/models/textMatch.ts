// Shapes produced by the text matcher in core/services/textMatchService.ts.

/** A half-open range of a string, in offsets into the original (unfolded) text. */
export interface MatchSpan {
  start: number;
  end: number;
}

/** One field's keyword match: what it scored, and where it hit. */
export interface FieldMatch {
  score: number;
  spans: MatchSpan[];
}
