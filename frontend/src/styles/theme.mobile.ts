import tokens from "./tokens.json";

function createPalette(theme: typeof tokens.dark) {
  function color(channels: number[], alpha?: number) {
    return alpha === undefined
      ? `rgb(${channels.join(", ")})`
      : `rgba(${[...channels, alpha].join(", ")})`;
  }

  return {
    ...theme,
    tintActive:
      theme === tokens.dark ? "rgba(255,255,255,0.09)" : "rgba(0,0,0,0.075)",
    app: color(theme.app),
    canvas: color(theme.canvas),
    sidebar: color(theme.sidebar),
    surface: color(theme.surface),
    raised: color(theme.raised),
    bright: color(theme.bright),
    text: color(theme.text),
    muted: color(theme.muted),
    subtle: color(theme.subtle),
    warning: color(theme.warning),
    faint: color(theme.faint),
    accent: color(theme.accent),
    accentBorder: color(theme.accent, 0.55),
    accentRing: color(theme.accent, 0.08),
    // The moving signal that marks work, as --signal-from and --signal-to on web.
    signalFrom: "#20705e",
    signalTo: theme === tokens.dark ? "#8eccbb" : "#1e6354",
    onAccent: color(theme.onAccent),
    error: color(theme.error),
    errorSurface: color(theme.error, 0.1),
    shadow: [
      {
        offsetX: theme.shadow.x,
        offsetY: theme.shadow.y,
        blurRadius: theme.shadow.blur,
        spreadDistance: theme.shadow.spread,
        color: `rgba(${theme.shadow.color.join(", ")})`,
      },
    ],
  };
}

export const palette = {
  dark: createPalette(tokens.dark),
  light: createPalette(tokens.light),
};
