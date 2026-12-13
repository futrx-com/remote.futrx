/** Keeps value within [min, max]. If max is below min, min wins. */
export function clamp(value: number, min: number, max: number): number {
  return Math.min(Math.max(value, min), Math.max(min, max));
}
