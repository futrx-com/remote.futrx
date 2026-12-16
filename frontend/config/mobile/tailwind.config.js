const { join } = require("node:path");
module.exports = {
  content: [
    join(__dirname, "../../src/core/ui/mobile/**/*.tsx"),
    join(__dirname, "../../src/screens/*/ui/mobile/**/*.tsx"),
    join(__dirname, "../../src/modules/*/ui/mobile/**/*.tsx"),
  ],
  presets: [require("nativewind/preset")],
  theme: {
    extend: {
      fontFamily: {
        sans: ["Geist_400Regular"],
        medium: ["Geist_500Medium"],
        semibold: ["Geist_600SemiBold"],
      },
    },
  },
};
