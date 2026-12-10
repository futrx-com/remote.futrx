package antigravity

import "time"

// printTimeout bounds one agy print-mode run. The CLI default (5m) is far too
// small for real agent work; runs are cancelled by the app's own run lifecycle
// well before this backstop.
const printTimeout = "240m"

const tailBufferLimit = 4096

// containerAgentHome is HOME inside a project container: agy keeps its state
// (auth fallback tokens, conversation brain) under $HOME/.gemini.
const containerAgentHome = "/root"

// stateDirUnderHome is where agy stores conversations and headless auth state.
const stateDirUnderHome = ".gemini/antigravity-cli"

// releaseBaseURL contains version-addressed Antigravity CLI assets.
const releaseBaseURL = "https://github.com/google-antigravity/antigravity-cli/releases/download"

const signInHint = "antigravity is not signed in — open this chat's Terminal application, run `agy`, and complete the sign-in URL + code flow, then retry"

const sessionProbeTimeout = 10 * time.Second
