const { getDefaultConfig } = require("expo/metro-config");
const { withNativeWind } = require("nativewind/metro");
const { join } = require("node:path");

const config = getDefaultConfig(__dirname);
config.watchFolders = [
  ...new Set([...config.watchFolders, join(__dirname, "../..")]),
];
config.resolver.sourceExts.unshift("mobile.ts", "mobile.tsx");
// Mermaid needs a DOM, so only the web build carries it.
const resolve = config.resolver.resolveRequest;
config.resolver.resolveRequest = (context, name, platform) =>
  platform !== "web" && /^mermaid(\/|$)/.test(name)
    ? { type: "empty" }
    : (resolve ?? context.resolveRequest)(context, name, platform);
module.exports = withNativeWind(config, {
  input: join(__dirname, "global.css"),
  configPath: join(__dirname, "tailwind.config.js"),
  inlineRem: 16,
});
