const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const autoprefixer = require("autoprefixer");
const tailwindcss = require("tailwindcss");

const tokenPath = join(__dirname, "../../src/styles/tokens.json");

const channelNames = {
  app: "bg-app-rgb",
  sidebar: "bg-sidebar-rgb",
  canvas: "bg-canvas-rgb",
  surface: "bg-surface-rgb",
  raised: "bg-raised-rgb",
  bright: "fg-bright",
  text: "fg",
  muted: "fg-muted",
  subtle: "fg-subtle",
  accent: "accent-blue",
  error: "accent-red",
  onAccent: "on-accent",
  warning: "accent-yellow",
  faint: "fg-faint",
};
const colorNames = {
  line: "line",
  tint: "tint-strong",
  link: "link",
  composer: "composer-bg",
  composerEdge: "composer-edge",
};

const remoteTheme = {
  postcssPlugin: "remote-theme",
  Once(root, { result }) {
    root.walkAtRules("remote-theme", (rule) => {
      const themes = JSON.parse(readFileSync(tokenPath, "utf8"));
      const mode = rule.params.trim();
      if (!Object.hasOwn(themes, mode)) {
        throw rule.error(`Unknown Remote theme "${mode}"`);
      }

      result.messages.push({
        type: "dependency",
        plugin: "remote-theme",
        file: tokenPath,
        parent: rule.source?.input.file,
      });
      const theme = themes[mode];
      const { x, y, blur, spread, color } = theme.shadow;
      const variables = [
        ...Object.entries(channelNames).map(([key, name]) => [
          name,
          theme[key].join(" "),
        ]),
        ...Object.entries(colorNames).map(([key, name]) => [name, theme[key]]),
        [
          "shadow-composer",
          `${x}px ${y}px ${blur}px ${spread}px rgba(${color.join(", ")})`,
        ],
      ];
      rule.replaceWith(
        ...variables.map(([prop, value]) => ({
          prop: "--" + prop,
          value,
          source: rule.source,
        })),
      );
    });
  },
};

module.exports = {
  plugins: [
    remoteTheme,
    tailwindcss(join(__dirname, "tailwind.config.ts")),
    autoprefixer(),
  ],
};
