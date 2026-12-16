const { version } = require("./package.json");

module.exports = {
  name: "Remote",
  slug: "remote",
  version,
  platforms: ["ios", "android", "web"],
  plugins: ["expo-font"],
  userInterfaceStyle: "automatic",
  ios: { bundleIdentifier: "com.futrx.remote" },
  android: { package: "com.futrx.remote" },
};
