package kimi

import "time"

const (
	deviceLoginReadyTimeout = 8 * time.Second
	deviceLoginTimeout      = 30 * time.Minute
	deviceLoginTTL          = 29 * time.Minute
)

// containerKimiHome is the KIMI_CODE_HOME inside a project container — where
// kimi-code reads its OAuth credentials, config, and sessions.
const containerKimiHome = "/root/.kimi-code"

const projectAgentPath = containerKimiHome + "/agents/remote-project.md"

const kimiPrintLauncher = `entry=$(command -v "$0") || exit 1
module=$1
shift
exec node --input-type=module -e "$module" "$entry" "$@"`

const kimiPrintModule = `import { readFileSync, realpathSync } from "node:fs";
import { pathToFileURL } from "node:url";
const entry = realpathSync(process.argv[1]);
process.argv = [process.execPath, entry, "-p", readFileSync(0, "utf8"), ...process.argv.slice(2)];
await import(pathToFileURL(entry).href);`

const (
	hostKimiCredentialsDir   = "/root/.kimi-code/credentials"
	containerCredentialsDir  = containerKimiHome + "/credentials"
	missingCredentialsFormat = "kimi not authenticated — run `kimi login` on the host or in container %s"
)
