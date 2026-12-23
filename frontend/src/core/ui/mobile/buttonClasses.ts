// The web `.btn` family as class strings, since native has no stylesheet to
// declare them in. Same geometry and intents as styles/components.css.
export const BTN =
  "inline-flex h-9 items-center justify-center gap-[0.4rem] rounded-lg px-3.5 text-[13px] font-medium";
export const BTN_PRIMARY = `${BTN} bg-accent-blue text-on-accent`;
export const BTN_SECONDARY = `${BTN} bg-tint-strong text-ink-100`;
export const BTN_GHOST = `${BTN} text-ink-300`;
export const BTN_DANGER = `${BTN} bg-accent-red/[0.14] text-accent-red`;
