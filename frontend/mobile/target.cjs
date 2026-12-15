const { existsSync } = require("node:fs");
const { join } = require("node:path");

const sourceRoot = join(__dirname, "../src");

function mobileTarget(id) {
  if (!/^[a-z][a-z0-9-]*$/.test(id ?? "")) {
    throw new Error("Specify a module ID such as chat.");
  }

  const screen = join(sourceRoot, "screens", "mobile", id + ".tsx");
  if (!existsSync(screen)) {
    throw new Error(`Module "${id}" has no screens/mobile/${id}.tsx entry.`);
  }

  return { id, screen };
}

module.exports = { mobileTarget, sourceRoot };
