const { getDefaultConfig } = require("expo/metro-config");
const { join, sep } = require("node:path");
const { mobileTarget, sourceRoot } = require("./target.cjs");

const { screen } = mobileTarget(process.env.REMOTE_MOBILE_MODULE);
const config = getDefaultConfig(__dirname);

config.watchFolders.push(sourceRoot, join(__dirname, "../public"));
config.resolver.nodeModulesPaths = [join(__dirname, "node_modules")];
config.resolver.resolveRequest = (context, name, platform) => {
  if (
    name === "#module-screen" &&
    context.originModulePath === join(__dirname, "index.ts")
  ) {
    return context.resolveRequest(context, screen, platform);
  }
  // Colocated screens use the Expo dependency tree instead of the web one.
  if (context.originModulePath.startsWith(sourceRoot + sep)) {
    return context.resolveRequest(
      { ...context, disableHierarchicalLookup: true },
      name,
      platform,
    );
  }
  return context.resolveRequest(context, name, platform);
};

if (
  process.env.REMOTE_MOBILE_MODULE === "auth" &&
  process.env.REMOTE_MOBILE_NATIVE_ONLY !== "1"
) {
  const relay = require("./authRelay.cjs");
  const enhance = config.server.enhanceMiddleware;
  config.server.enhanceMiddleware = (middleware, server) => {
    const next = enhance ? enhance(middleware, server) : middleware;
    return (req, res, done) => {
      if (req.url === "/remote-auth") return relay(req, res);
      return next(req, res, done);
    };
  };
}

module.exports = config;
