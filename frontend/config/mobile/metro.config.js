const { getDefaultConfig } = require("expo/metro-config");
const { withNativeWind } = require("nativewind/metro");
const { join } = require("node:path");

const config = getDefaultConfig(__dirname);
config.watchFolders = [
  ...new Set([...config.watchFolders, join(__dirname, "../..")]),
];
config.resolver.sourceExts.unshift("mobile.ts", "mobile.tsx");
module.exports = withNativeWind(config, {
  input: join(__dirname, "global.css"),
  configPath: join(__dirname, "tailwind.config.js"),
  inlineRem: 16,
});
