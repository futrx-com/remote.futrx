const { join } = require("node:path");
const web = require("../web/tailwind.config.ts");

// One theme for both platforms: native reads the web Tailwind config and only
// swaps the font stacks for the loaded native families.
const theme = (web.default || web).theme.extend;

module.exports = {
  content: [
    join(__dirname, "../../src/core/ui/mobile/**/*.tsx"),
    join(__dirname, "../../src/core/layouts/**/*.mobile.tsx"),
    join(__dirname, "../../src/screens/*/ui/mobile/**/*.tsx"),
    join(__dirname, "../../src/modules/*/ui/mobile/**/*.tsx"),
  ],
  darkMode: "class",
  presets: [require("nativewind/preset")],
  theme: {
    extend: {
      ...theme,
      // Geist ships a separate face per weight (see fontFamily). A numeric
      // weight on top of one makes the browser fake-bold it, so heavy text
      // looked far heavier than on web. The family alone picks the weight.
      fontWeight: { medium: "400", semibold: "400" },
      fontFamily: {
        sans: ["Geist_400Regular"],
        medium: ["Geist_500Medium"],
        semibold: ["Geist_600SemiBold"],
        mono: ["monospace"],
      },
    },
  },
};
