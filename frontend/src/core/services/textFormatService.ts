/** The word that goes with a count. The count itself is left to the caller. */
function plural(count: number, one: string, many = `${one}s`): string {
  return count === 1 ? one : many;
}

/** Upper-case the first character and leave the rest alone. */
function capitalize(value: string): string {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

export const textFormatService = { plural, capitalize };
