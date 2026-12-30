// A new time starts two hours after the last one, or earlier if the day is over by then.
export function nextTime(times: string[]): string {
  const taken = new Set(times);
  const last = times.toSorted().at(-1) ?? "07:00";
  const minutes = Number(last.slice(0, 2)) * 60 + Number(last.slice(3));
  for (let step = 120; step >= -1440; step -= 15) {
    const next = minutes + step;
    const text = `${String(Math.floor(next / 60)).padStart(2, "0")}:${String(next % 60).padStart(2, "0")}`;
    if (next >= 0 && next < 1440 && !taken.has(text)) {
      return text;
    }
  }
  return "12:00";
}
