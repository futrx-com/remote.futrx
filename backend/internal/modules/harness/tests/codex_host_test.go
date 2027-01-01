package tests

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
)

// codexFakeAppServer is the app-server half of the fake codex CLI that
// codexInstallFakeCodex installs. It answers by method, the way the real app
// server does, for the account in its CODEX_HOME:
//
//   - account/read validates a login, which the account tests used to fake by
//     replacing the validator. A login without an account ID or with the
//     access token "rejected" names no ChatGPT account. The answer's email is
//     FAKE_CODEX_EMAIL, or the account ID without "acct-" at example.test, and
//     its plan is FAKE_CODEX_PLAN, or plus. FAKE_CODEX_VALIDATE_ERROR fails
//     the read with that message, FAKE_CODEX_REFRESH is put in front of the
//     access token as a refresh would, and every login read is appended to
//     FAKE_CODEX_VALIDATED, one per line.
//   - account/rateLimits/read reports plan limits as Codex's /status would:
//     acct-personal's login is refreshed while reading, acct-work fails, and
//     acct-host reports one weekly window.
//   - model/list names a model after the account so a stale list is visible.
//   - thread/start, thread/resume, thread/fork, and turn/start run one turn.
//     The turn touches FAKE_CODEX_TURN_STARTED and waits for
//     FAKE_CODEX_TURN_RELEASE to exist, when they are set, before completing.
//
// It refuses to run with an OpenAI API key, records its arguments
// NUL-separated in FAKE_CODEX_ARGS_RECORD, its environment in
// FAKE_CODEX_ENV_RECORD, and every request line in FAKE_CODEX_REQUESTS.
const codexFakeAppServer = `
[ -z "$OPENAI_API_KEY" ] || exit 4
[ -z "$FAKE_CODEX_ARGS_RECORD" ] || printf '%s\0' "$@" > "$FAKE_CODEX_ARGS_RECORD"
[ -z "$FAKE_CODEX_ENV_RECORD" ] || env > "$FAKE_CODEX_ENV_RECORD"
auth="$CODEX_HOME/auth.json"
account=$(sed -n 's/.*"account_id": *"\([^"]*\)".*/\1/p' "$auth" 2>/dev/null)
token=$(sed -n 's/.*"access_token": *"\([^"]*\)".*/\1/p' "$auth" 2>/dev/null)
while IFS= read -r line; do
  [ -z "$FAKE_CODEX_REQUESTS" ] || printf '%s\n' "$line" >> "$FAKE_CODEX_REQUESTS"
  case "$line" in
    *'"method":"initialize"'*) printf '%s\n' '{"id":1,"result":{}}' ;;
    *'"method":"model/list"'*)
      printf '{"id":2,"result":{"data":[{"id":"%s-model","displayName":"Demo model","contextWindow":100000,"effectiveContextWindowPercent":100}]}}\n' "$account" ;;
    *'"method":"collaborationMode/list"'*)
      printf '%s\n' '{"id":3,"result":{"data":[{"name":"Plan","mode":"plan"}]}}' ;;
    *'"method":"account/read"'*)
      [ -z "$FAKE_CODEX_VALIDATED" ] || { cat "$auth"; echo; } >> "$FAKE_CODEX_VALIDATED"
      if [ -n "$FAKE_CODEX_VALIDATE_ERROR" ]; then
        printf '{"id":2,"error":{"code":-32000,"message":"%s"}}\n' "$FAKE_CODEX_VALIDATE_ERROR"
      elif [ -z "$account" ] || [ "$token" = rejected ]; then
        printf '%s\n' '{"id":2,"result":{"account":null,"requiresOpenaiAuth":true}}'
      else
        if [ -n "$FAKE_CODEX_REFRESH" ]; then
          refreshed=$(sed "s/\"access_token\":\"/\"access_token\":\"$FAKE_CODEX_REFRESH/" "$auth")
          printf '%s' "$refreshed" > "$auth"
        fi
        email=${FAKE_CODEX_EMAIL:-${account#acct-}@example.test}
        printf '{"id":2,"result":{"account":{"type":"chatgpt","email":"%s","planType":"%s"},"requiresOpenaiAuth":true}}\n' \
          "$email" "${FAKE_CODEX_PLAN:-plus}"
      fi ;;
    *'"method":"account/rateLimits/read"'*)
      case "$account:$line" in
        *'"excludeResetCreditDetails":true'*) ;;
        acct-saver:*)
          if [ -n "$FAKE_CODEX_RESET_DETAILS_ERROR" ]; then
            printf '%s\n' '{"id":3,"error":{"code":-32000,"message":"details are unavailable"}}'
            continue
          fi
          printf '%s\n' '{"id":3,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":100,"windowDurationMins":10080}},"rateLimitResetCredits":{"availableCount":2,"credits":[{"id":"credit-1","resetType":"codexRateLimits","status":"available","grantedAt":1,"title":"Referral reset","description":null,"expiresAt":4000000000},{"id":"credit-2","resetType":"codexRateLimits","status":"available","grantedAt":2,"expiresAt":null},{"id":"credit-3","resetType":"codexRateLimits","status":"redeeming","grantedAt":3}]}}}'
          continue ;;
        *) exit 3 ;;
      esac
      case "$account" in
        acct-personal)
          printf '%s' '{"auth_mode":"chatgpt","tokens":{"account_id":"acct-personal","access_token":"refreshed"}}' > "$auth"
          printf '%s\n' '{"id":2,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":45,"windowDurationMins":300,"resetsAt":1790000000},"secondary":{"usedPercent":8,"windowDurationMins":10080,"resetsAt":1790500000}},"rateLimitsByLimitId":{"codex":{"limitId":"codex","primary":{"usedPercent":45,"windowDurationMins":300,"resetsAt":1790000000},"secondary":{"usedPercent":8,"windowDurationMins":10080,"resetsAt":1790500000}},"codex_other":{"limitId":"codex_other","primary":{"usedPercent":99,"windowDurationMins":300}}}}}' ;;
        acct-saver) printf '%s\n' '{"id":2,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":100,"windowDurationMins":10080}},"rateLimitResetCredits":{"availableCount":2,"credits":null}}}' ;;
        acct-work) printf '%s\n' '{"id":2,"error":{"code":-32000,"message":"usage is unavailable for this workspace"}}' ;;
        acct-host) printf '%s\n' '{"id":2,"result":{"rateLimits":{"limitId":"codex","primary":{"usedPercent":10,"windowDurationMins":10080}}}}' ;;
      esac ;;
    *'"method":"account/rateLimitResetCredit/consume"'*)
      while [ -n "$FAKE_CODEX_RESET_RELEASE" ] && [ ! -e "$FAKE_CODEX_RESET_RELEASE" ]; do sleep 0.02; done
      if [ -n "$FAKE_CODEX_RESET_ERROR" ]; then
        printf '{"id":2,"error":{"code":-32000,"message":"%s"}}\n' "$FAKE_CODEX_RESET_ERROR"
      else
        printf '{"id":2,"result":{"outcome":"%s"}}\n' "${FAKE_CODEX_RESET_OUTCOME:-reset}"
      fi ;;
    *'"method":"thread/start"'*|*'"method":"thread/resume"'*|*'"method":"thread/fork"'*)
      printf '%s\n' '{"id":2,"result":{"thread":{"id":"thread-1"},"model":"gpt-test"}}' ;;
    *'"method":"turn/start"'*)
      printf '%s\n' '{"id":3,"result":{"turn":{"id":"turn-1","status":"inProgress","items":[]}}}'
      [ -z "$FAKE_CODEX_TURN_STARTED" ] || : > "$FAKE_CODEX_TURN_STARTED"
      if [ -n "$FAKE_CODEX_TURN_RELEASE" ]; then
        while [ ! -e "$FAKE_CODEX_TURN_RELEASE" ]; do sleep 0.02; done
      fi
      printf '%s\n' '{"method":"turn/completed","params":{"threadId":"thread-1","turn":{"id":"turn-1","status":"completed","items":[]}}}'
      exit 0 ;;
  esac
done
`

// codexTestHost reads the host environment the way core/config does at
// startup, so t.Setenv in a test reaches the code under test.
func codexTestHost() service.HostEnvironment {
	return service.HostEnvironment{
		Home:            os.Getenv("HOME"),
		ClaudeConfigDir: os.Getenv("CLAUDE_CONFIG_DIR"),
		CodexHome:       os.Getenv("CODEX_HOME"),
		KimiCodeHome:    os.Getenv("KIMI_CODE_HOME"),
		Environ:         os.Environ,
	}
}

// codexInstallFakeCodex puts a codex command first on PATH whose app-server
// subcommand is codexFakeAppServer and whose every other subcommand runs the
// shell script login. It clears the variables that configure the fake, so a
// test sets only the ones it needs, after installing it.
func codexInstallFakeCodex(t *testing.T, login string) {
	t.Helper()
	for _, name := range []string{
		"FAKE_CODEX_TARGET", "FAKE_CODEX_EXTRA_TARGET", "FAKE_CODEX_TOKEN", "FAKE_CODEX_ACCOUNT",
		"FAKE_CODEX_MESSAGE", "FAKE_CODEX_EXIT", "FAKE_CODEX_WAIT_FOR", "FAKE_CODEX_HOME_RECORD",
		"FAKE_CODEX_VALIDATED", "FAKE_CODEX_VALIDATE_ERROR", "FAKE_CODEX_REFRESH", "FAKE_CODEX_EMAIL",
		"FAKE_CODEX_PLAN", "FAKE_CODEX_REQUESTS", "FAKE_CODEX_ARGS_RECORD", "FAKE_CODEX_ENV_RECORD",
		"FAKE_CODEX_TURN_STARTED", "FAKE_CODEX_TURN_RELEASE",
		"FAKE_CODEX_RESET_DETAILS_ERROR", "FAKE_CODEX_RESET_ERROR", "FAKE_CODEX_RESET_OUTCOME",
		"FAKE_CODEX_RESET_RELEASE",
	} {
		t.Setenv(name, "")
	}
	script := "#!/bin/sh\ncase \"$1\" in\napp-server)\n" + codexFakeAppServer + "  ;;\n*)\n" + login + "\n  ;;\nesac\n"
	binDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(binDir, "codex"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
