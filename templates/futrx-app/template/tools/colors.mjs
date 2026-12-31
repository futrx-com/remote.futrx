// Works out a full set of light and dark colors from one, and makes sure text stays readable on all of them.
const toLinear = (value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4);
const toGamma = (value) => (value <= 0.0031308 ? value * 12.92 : 1.055 * value ** (1 / 2.4) - 0.055);
const channels = (hex) => [1, 3, 5].map((at) => parseInt(hex.slice(at, at + 2), 16) / 255);

// OKLCH describes a color the way people see it: lightness, strength, hue.
function toOklch(hex) {
  const [r, g, b] = channels(hex).map(toLinear);
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b);
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b);
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b);
  const a = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s;
  const c = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s;
  return { l: 0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s, c: Math.hypot(a, c), h: Math.atan2(c, a) };
}

function toHex(l, c, h) {
  const a = c * Math.cos(h);
  const b = c * Math.sin(h);
  const [x, y, z] = [l + 0.3963377774 * a + 0.2158037573 * b, l - 0.1055613458 * a - 0.0638541728 * b, l - 0.0894841775 * a - 1.291485548 * b].map((v) => v ** 3);
  const rgb = [4.0767416621 * x - 3.3077115913 * y + 0.2309699292 * z, -1.2684380046 * x + 2.6097574011 * y - 0.3413193965 * z, -0.0041960863 * x - 0.7034186147 * y + 1.707614701 * z];
  // A color screens cannot show gets less strong until they can.
  if (c > 0.001 && rgb.some((value) => value < -0.001 || value > 1.001)) {
    return toHex(l, c * 0.96, h);
  }
  return `#${rgb.map((value) => Math.round(toGamma(Math.min(1, Math.max(0, value))) * 255).toString(16).padStart(2, "0")).join("")}`;
}

const brightness = (hex) => channels(hex).map(toLinear).reduce((sum, value, at) => sum + value * [0.2126, 0.7152, 0.0722][at], 0);

export function contrast(one, other) {
  const [light, dark] = [brightness(one), brightness(other)].sort((a, b) => b - a);
  return (light + 0.05) / (dark + 0.05);
}

// Moves the lightness step by step until the color can be read on every background.
function readable({ l, c, h }, backgrounds, step, wanted = 4.6) {
  let lightness = l;
  let color = toHex(lightness, c, h);
  while (backgrounds.some((background) => contrast(color, background) < wanted) && lightness > 0 && lightness < 1) {
    lightness += step;
    color = toHex(lightness, c, h);
  }
  return color;
}

function scheme(accent, dark, useDefault) {
  const { c, h } = accent;
  const tint = (l, strength, offset = 0) => toHex(l, Math.min(c, strength), h + offset);
  // Keep the starter colors unchanged. For custom palettes, preserve the
  // lightness and opacity of each swatch while adapting its hue and saturation.
  const tone = (base, offset = 0) => {
    if (useDefault) return base;
    const source = toOklch(base);
    return tint(source.l, source.c, offset) + base.slice(7);
  };
  const page = tone(dark ? "#070d20" : "#e6eefb");
  const card = dark ? tone("#121b38") : "#ffffff";
  const raised = tone(dark ? "#182542" : "#f8fbff");
  const soft = dark ? tint(0.3, 0.06) : tint(0.93, 0.04);
  // Include the strongest tints under translucent cards when choosing text colors.
  const all = [page, card, raised, soft, tone(dark ? "#293453" : "#dae5f8")];
  const step = dark ? 0.01 : -0.01;
  const state = (hue, strength) => {
    const back = toHex(dark ? 0.29 : 0.945, dark ? 0.05 : 0.035, hue);
    return [readable({ l: dark ? 0.75 : 0.55, c: strength, h: hue }, [page, card, raised, back], step), back];
  };
  const [bad, badSoft] = state(0.45, 0.17);
  const [good, goodSoft] = state(2.62, 0.13);
  const [warn, warnSoft] = state(1.25, 0.12);
  // White text on buttons looks best, so a bright color gets a little darker for them. Very light ones get dark text.
  const light = accent.l > 0.8;
  const high = light ? toHex(Math.min(0.92, accent.l + 0.03), c, h + 0.12) : readable({ l: Math.min(accent.l + 0.035, 0.66), c, h: h + 0.12 }, ["#ffffff"], -0.01);
  const button = light ? toHex(Math.min(accent.l, 0.88), c, h) : toHex(toOklch(high).l - 0.04, c, h);
  return {
    page,
    card,
    raised,
    line: dark ? tint(0.33, 0.025) : tint(0.9, 0.014),
    edge: readable({ l: dark ? 0.5 : 0.68, c: Math.min(c, 0.03), h }, [page, card, raised], step, 3.05),
    text: tone(dark ? "#eef3ff" : "#0b1836"),
    quiet: tone(dark ? "#bdc9e6" : "#465576"),
    "glow-top": tone(dark ? "#0c94d66b" : "#56c7ff8c", -0.3),
    "glow-bottom": tone(dark ? "#304cf06b" : "#5c7cff57"),
    "glow-side": tone(dark ? "#d62c6242" : "#ff8c9e5c", 0.7),
    glass: dark ? tone("#7898f021") : "#ffffffa8",
    rim: dark ? tone("#aac4ff29") : "#ffffffb3",
    well: tone(dark ? "#96b4ff1c" : "#264aa013"),
    "field-bg": dark ? tone("#07132da3") : "#ffffff9e",
    "nav-start": tone("#3a4f8c"),
    "nav-middle": tone("#18264f"),
    "nav-end": tone("#0a1430"),
    "badge-start": tone("#2f5df0"),
    "badge-middle": tone("#1f47cc"),
    "badge-end": tone("#14318f"),
    "gloss-edge": tone("#04104647"),
    "nav-shade": tone("#0a143c99"),
    "badge-shade": tone("#0a143c8c"),
    "control-shade": tone("#142d6e57"),
    "shade-near": tone("#142d6e12"),
    "shade-middle": tone("#142d6e33"),
    "shade-far": tone("#142d6e47"),
    accent: button,
    "accent-high": high,
    "accent-end": light ? button : readable({ l: toOklch(button).l, c, h: h - 0.35 }, ["#ffffff"], -0.01),
    "accent-ink": light ? "#10131a" : "#ffffff",
    "accent-text": readable({ l: dark ? 0.75 : 0.55, c, h }, all, step),
    "accent-soft": soft,
    bad, "bad-soft": badSoft, good, "good-soft": goodSoft, warn, "warn-soft": warnSoft,
    shadow: dark ? "rgb(0 0 0 / 0.45)" : `rgb(${channels(tint(0.35, 0.06)).map((value) => Math.round(value * 255)).join(" ")} / 0.13)`,
    veil: dark ? "rgb(0 0 0 / 0.6)" : `rgb(${channels(tint(0.25, 0.04)).map((value) => Math.round(value * 255)).join(" ")} / 0.42)`,
    shine: dark ? tone("#c8daff4d") : "#ffffffe6"
  };
}

export function palette(hex) {
  if (!/^#[0-9a-f]{6}$/i.test(hex ?? "")) {
    throw new Error(`"color" in app.json has to look like #2453ea.`);
  }
  const useDefault = hex.toLowerCase() === "#2453ea";
  const accent = toOklch(hex);
  const { l, c, h } = accent;
  const from = toHex(Math.min(0.9, l + 0.06), c, h + 0.2);
  const to = toHex(Math.max(0.2, l - 0.12), c, h - 0.12);
  return { light: scheme(accent, false, useDefault), dark: scheme(accent, true, useDefault), icon: { from, to, glow: toHex(0.93, Math.min(c, 0.08), h + 0.3), ink: l > 0.8 ? "#1a1206" : "#ffffff" } };
}
