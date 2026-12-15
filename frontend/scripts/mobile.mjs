import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { mobileTarget } from "../mobile/target.cjs";

const [command, moduleId, ...options] = process.argv.slice(2);
const project = fileURLToPath(new URL("../mobile/", import.meta.url));

try {
  const { id } = mobileTarget(moduleId);
  const expo = join(project, "node_modules/expo/bin/cli");
  if (!existsSync(expo)) {
    throw new Error("Install Expo dependencies with npm ci --prefix mobile.");
  }

  const hasPlatform = options.some((option) =>
    /^(-p|--platform)(=|$)/.test(option),
  );
  const defaultPlatforms = hasPlatform
    ? []
    : ["--platform", "ios", "--platform", "android"];
  const args =
    command === "export"
      ? [
          "--output-dir",
          join(project, "dist", id),
          ...defaultPlatforms,
          ...options,
        ]
      : options;
  const child = spawn(process.execPath, [expo, command, ...args], {
    cwd: project,
    env: { ...process.env, REMOTE_MOBILE_MODULE: id },
    stdio: "inherit",
  });
  child.on("error", (error) => {
    console.error(error.message);
    process.exitCode = 1;
  });
  child.on("exit", (code) => {
    process.exitCode = code ?? 1;
  });
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
