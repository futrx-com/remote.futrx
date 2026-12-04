/** The word that goes with a count. The count itself is left to the caller. */
export function plural(count: number, one: string, many = `${one}s`): string {
  return count === 1 ? one : many;
}
