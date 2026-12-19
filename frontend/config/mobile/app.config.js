const { version } = require("./package.json");

const projectId = process.env.EXPO_PUBLIC_EAS_PROJECT_ID;
const googleServicesFile = process.env.REMOTE_ANDROID_GOOGLE_SERVICES_FILE;

module.exports = {
  name: "Remote",
  slug: "remote",
  version,
  platforms: ["ios", "android", "web"],
  plugins: ["expo-font", "expo-notifications", "expo-video", "expo-audio"],
  ...(projectId ? { extra: { eas: { projectId } } } : {}),
  userInterfaceStyle: "automatic",
  ios: { bundleIdentifier: "com.futrx.remote" },
  android: {
    package: "com.futrx.remote",
    ...(googleServicesFile ? { googleServicesFile } : {}),
  },
};
