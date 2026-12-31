// The rules for style sheets.
const COLOR = /#[0-9a-f]{3,8}\b|\b(?:rgb|rgba|hsl|hsla|oklch|oklab|lab|lch)\(|(?<![-\w])(?:white|black|red|blue|green|gray|grey|orange|yellow|purple|pink)(?![-\w])/i;
const SMOOTH = ["transform", "opacity", "color", "background-color", "none"];

export function checkStyles(name, text, report) {
  const lineOf = (at) => text.slice(0, at).split("\n").length;
  const plain = text.replace(/\/\*[\s\S]*?\*\//g, (comment) => comment.replace(/[^\n]/g, " "));
  const isColors = name.endsWith("/brand.css") || name.endsWith("tokens.css");
  for (const match of plain.matchAll(/([-\w]+)\s*:\s*([^;{}]+);/g)) {
    const [, property, value] = match;
    const line = lineOf(match.index);
    if (!isColors && COLOR.test(value)) {
      report("colors", line, `${property}: use a color from brand.css, such as var(--accent)`);
    }
    if (property === "transition" && value.split(/,(?![^(]*\))/).some((part) => !SMOOTH.includes(part.trim().split(/\s+/)[0]))) {
      report("motion", line, "Only transform, opacity and colors move smoothly on phones");
    }
    if (/\b100vh\b/.test(value)) {
      report("styles", line, "100vh is wrong on phones. Use 100dvh");
    }
    if (property === "font-size" && (Number.parseFloat(value) < 0.6875 || /^\d+(\.\d+)?px$/.test(value.trim()))) {
      report("styles", line, "Use rem of at least 0.6875, so text follows the size people set");
    }
    if (property === "z-index" && Number(value) > 9) {
      report("styles", line, "Keep z-index at 9 or lower");
    }
  }
  for (const match of plain.matchAll(/@keyframes\s+[-\w]+\s*\{((?:[^{}]*\{[^{}]*\})*)/g)) {
    for (const [, property] of match[1].matchAll(/([-\w]+)\s*:/g)) {
      if (!SMOOTH.includes(property) && !property.startsWith("--")) {
        report("motion", lineOf(match.index), `${property}: only transform, opacity and colors move smoothly on phones`);
      }
    }
  }
  const blurs = [...plain.matchAll(/(?<!-webkit-)backdrop-filter\s*:/g)];
  if (blurs.length > 1) {
    report("motion", lineOf(blurs[1].index), "Blurring what is behind makes phones slow. Use it once at most");
  }
}
