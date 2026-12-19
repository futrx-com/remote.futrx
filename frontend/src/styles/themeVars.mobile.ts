// The CSS custom properties of theme.css, for NativeWind, so the web Tailwind
// classes resolve to the same colours on native. Shared values come from
// tokens.json; the rest mirror theme.css.
import { vars } from "nativewind";
import tokens from "./tokens.json";

const extra = {
  dark: {
    "--brand-text": "142 204 187",
    "--bg-inset-rgb": "13 14 17",
    "--fg-dim": "197 202 209",
    "--line-strong": "rgba(255, 255, 255, 0.11)",
    "--tint": "rgba(255, 255, 255, 0.03)",
    "--tint-active": "rgba(255, 255, 255, 0.09)",
    "--accent-green": "123 216 143",
    "--accent-orange": "240 164 93",
    "--accent-purple": "184 168 255",
    "--link": "#8eccbb",
    "--bubble": "#25272c",
    "--code-plain": "#e4e4e7",
    "--code-comment": "#8e8f99",
    "--code-keyword": "#ff9b96",
    "--code-string": "#a7c7ff",
    "--code-number": "#8ab4ff",
    "--code-added": "#b7f7c2",
    "--code-removed": "#ffc4bf",
    "--code-meta": "#c8bbff",
  },
  light: {
    "--brand-text": "30 99 84",
    "--bg-inset-rgb": "226 229 232",
    "--fg-dim": "65 72 80",
    "--line-strong": "rgba(0, 0, 0, 0.13)",
    "--tint": "rgba(0, 0, 0, 0.025)",
    "--tint-active": "rgba(0, 0, 0, 0.075)",
    "--accent-green": "23 116 52",
    "--accent-orange": "188 76 0",
    "--accent-purple": "102 57 186",
    "--link": "#1e6354",
    "--bubble": "#dce1e5",
    "--code-plain": "#1f242c",
    "--code-comment": "#5e646e",
    "--code-keyword": "#cf222e",
    "--code-string": "#116329",
    "--code-number": "#0550ae",
    "--code-added": "#116329",
    "--code-removed": "#cf222e",
    "--code-meta": "#8250df",
  },
};

function variables(mode: "dark" | "light") {
  const theme = tokens[mode];
  const rgb = (channels: number[]) => channels.join(" ");
  return {
    "--fg-bright": rgb(theme.bright),
    "--fg": rgb(theme.text),
    "--fg-muted": rgb(theme.muted),
    "--fg-subtle": rgb(theme.subtle),
    "--fg-faint": rgb(theme.faint),
    "--bg-app-rgb": rgb(theme.app),
    "--bg-sidebar-rgb": rgb(theme.sidebar),
    "--bg-canvas-rgb": rgb(theme.canvas),
    "--bg-surface-rgb": rgb(theme.surface),
    "--bg-raised-rgb": rgb(theme.raised),
    "--accent-blue": rgb(theme.accent),
    "--accent-red": rgb(theme.error),
    "--accent-yellow": rgb(theme.warning),
    "--on-accent": rgb(theme.onAccent),
    "--line": theme.line,
    "--tint-strong": theme.tint,
    ...extra[mode],
  };
}

export const themeVars = {
  dark: vars(variables("dark")),
  light: vars(variables("light")),
};
