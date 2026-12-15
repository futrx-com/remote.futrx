const { readFileSync } = require("node:fs");
const { join } = require("node:path");
const autoprefixer = require("autoprefixer");
const tailwindcss = require("tailwindcss");

const tokenPath = join(__dirname, "src/core/constants/themeTokens.json");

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
      rule.replaceWith(
        ...Object.entries(themes[mode]).map(([prop, value]) => ({
          prop,
          value,
          source: rule.source,
        })),
      );
    });
  },
};

module.exports = {
  plugins: [remoteTheme, tailwindcss(), autoprefixer()],
};
