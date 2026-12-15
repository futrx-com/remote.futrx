const { mobileTarget } = require("./target.cjs");
const { version } = require("./package.json");

module.exports = () => {
  const { id } = mobileTarget(process.env.REMOTE_MOBILE_MODULE);

  return {
    name: `Remote · ${id}`,
    slug: `remote-${id}`,
    version,
    platforms: ["ios", "android", "web"],
    plugins: ["expo-font"],
    ...(["auth", "chat"].includes(id)
      ? { userInterfaceStyle: "automatic" }
      : {}),
    ios: { bundleIdentifier: `com.futrx.remote.${id}` },
    android: { package: `com.futrx.remote.${id.replaceAll("-", "_")}` },
  };
};
