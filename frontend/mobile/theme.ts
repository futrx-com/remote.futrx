import tokens from "../src/core/constants/themeTokens.json";

type Mode = keyof typeof tokens;
type Token = keyof (typeof tokens)["dark"];

function createPalette(mode: Mode) {
  function resolve(token: Token): string {
    return tokens[mode][token].replace(
      /var\((--[\w-]+)\)/g,
      (_, reference: Token) => resolve(reference),
    );
  }

  function color(token: Token, alpha?: number) {
    const channels = resolve(token).split(/\s+/).join(", ");
    return alpha === undefined
      ? `rgb(${channels})`
      : `rgba(${channels}, ${alpha})`;
  }

  return {
    app: color("--bg-app-rgb"),
    canvas: color("--bg-canvas-rgb"),
    sidebar: color("--bg-sidebar-rgb"),
    surface: color("--bg-surface-rgb"),
    raised: color("--bg-raised-rgb"),
    bright: color("--fg-bright"),
    text: color("--fg"),
    muted: color("--fg-muted"),
    subtle: color("--fg-subtle"),
    accent: color("--accent-blue"),
    accentBorder: color("--accent-blue", 0.55),
    accentRing: color("--accent-blue", 0.08),
    onAccent: color("--on-accent"),
    error: color("--accent-red"),
    errorSurface: color("--accent-red", 0.1),
    line: resolve("--line"),
    tint: resolve("--tint-strong"),
    composer: resolve("--composer-bg").replace(
      /\brgb\((\d+) (\d+) (\d+)\)/,
      "rgb($1, $2, $3)",
    ),
    composerEdge: resolve("--composer-edge"),
    shadow: resolve("--shadow-composer"),
    link: resolve("--link"),
  };
}

export const palette = {
  dark: createPalette("dark"),
  light: createPalette("light"),
};
