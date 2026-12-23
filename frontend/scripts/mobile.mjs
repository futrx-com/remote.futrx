import { existsSync } from "node:fs";
import { spawn } from "node:child_process";
import { fileURLToPath } from "node:url";
import { join } from "node:path";

const [command, ...options] = process.argv.slice(2);
const project = fileURLToPath(new URL("../config/mobile/", import.meta.url));

try {
  const expo = fileURLToPath(import.meta.resolve("expo/package.json")).replace(
    /package\.json$/,
    "bin/cli",
  );
  if (!existsSync(expo)) {
    throw new Error("Install Expo dependencies with npm ci.");
  }

  const hasPlatform = options.some((option) =>
    /^(-p|--platform)(=|$)/.test(option),
  );
  const defaultPlatforms = hasPlatform
    ? []
    : ["--platform", "ios", "--platform", "android"];
  const args =
    command === "export"
      ? ["--output-dir", join(project, "dist"), ...defaultPlatforms, ...options]
      : options;
  const child = spawn(process.execPath, [expo, command, ...args], {
    cwd: project,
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
