// Pick a single axis after the first few pixels of motion. A diagonal scroll
// should stay with the scrolling page for the rest of the gesture.
export function axis(dx: number, dy: number) {
  if (Math.max(Math.abs(dx), Math.abs(dy)) < 9) return "waiting";
  return Math.abs(dx) > Math.abs(dy) * 1.4 ? "horizontal" : "vertical";
}

export function destination(tabs: string[], current: string, dx: number) {
  const index = tabs.indexOf(current);
  return index < 0 ? undefined : tabs[index + (dx < 0 ? 1 : -1)];
}

// A deliberate drag or a short, fast flick. Reversing just before release cancels it.
export function completes(distance: number, width: number, speed: number) {
  return speed > -0.45 && (distance >= width * 0.3 || (distance >= 38 && speed >= 0.55));
}
