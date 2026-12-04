export function hasNewlines(value: string): boolean {
  for (let index = 0; index < value.length; index++) {
    if (value.charCodeAt(index) === 10) return true;
  }
  return false;
}

export function lineSummary(value: string): string {
  let lines = 1;
  for (let index = 0; index < value.length; index++) {
    if (value.charCodeAt(index) === 10) lines++;
  }
  return "• " + lines + " lines •";
}
