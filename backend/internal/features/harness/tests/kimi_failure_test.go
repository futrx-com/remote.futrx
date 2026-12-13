package tests

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/kimi"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// kimiSessionRecord writes a session folder named id under home's Kimi home
// whose wire record ends with ending, and returns the folder.
func kimiSessionRecord(t *testing.T, home, id, ending string) string {
	t.Helper()
	dir := filepath.Join(home, ".kimi-code", "sessions", "wd_work", id)
	if err := os.MkdirAll(filepath.Join(dir, "agents", "main"), 0o700); err != nil {
		t.Fatal(err)
	}
	record := `{"type":"tool_select.initialized","agentId":"main","tools":[]}` + "\n" +
		`{"type":"turn.ended","agentId":"main","turnId":0,"reason":"completed"}` + "\n" + ending + "\n"
	if err := os.WriteFile(filepath.Join(dir, "agents", "main", "wire.jsonl"), []byte(record), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// kimiTurnFailed is the turn.ended record kimi 2.10.0 writes for a turn the
// provider refused with code, HTTP status, and message.
func kimiTurnFailed(code string, status int, message string) string {
	return fmt.Sprintf(`{"type":"turn.ended","agentId":"main","turnId":1,"reason":"failed","error":{"code":%q,"message":%q,"name":"APIStatusError","details":{"requestId":null,"statusCode":%d},"retryable":false},"durationMs":2846}`, code, message, status)
}

// Kimi 2.10.0 prints only "Prompt turn ended with reason: failed" when the
// provider refuses a turn, and keeps the error in the session's wire record.
// A failed run reads it there: in the session it resumed, or else in the
// most recently updated session in its folder whose last turn failed. A
// 403, for an account whose plan has no Kimi Code, shows Kimi's message; a
// 401 asks to sign in again. A failure kimi explained on stderr is not
// looked up.
func TestKimiRunReadsTheFailureFromTheSessionRecord(t *testing.T) {
	const noPlan = "Your current subscription does not have access to Kimi Code right now."
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("KIMI_CODE_HOME", "")
	done := kimiSessionRecord(t, home, "session_done", `{"type":"turn.ended","agentId":"main","turnId":3,"reason":"completed"}`)
	fresh := kimiSessionRecord(t, home, "session_fresh", kimiTurnFailed("provider.auth_error", 403, noPlan))
	resumed := kimiSessionRecord(t, home, "session_resumed", kimiTurnFailed("provider.auth_error", 401, "token expired"))
	scratch := t.TempDir()
	listing, listed := filepath.Join(scratch, "sessions.json"), filepath.Join(scratch, "listed")
	sessions := fmt.Sprintf(`[{"id":"session_done","sessionDir":%q,"lastTurnReason":"completed"},{"id":"session_fresh","sessionDir":%q,"lastTurnReason":"failed"},{"id":"session_resumed","sessionDir":%q,"lastTurnReason":"failed"}]`, done, fresh, resumed)
	if err := os.WriteFile(listing, []byte(sessions), 0o600); err != nil {
		t.Fatal(err)
	}
	listSessions := `if [ "$1" = session ]; then touch ` + kimiShellQuote(t, listed) + `; cat ` + kimiShellQuote(t, listing) + "; exit 0; fi\n"

	events, err := kimiRunScript(t, listSessions+kimiFailingRun(kimiUnexplainedStderr), service.RunRequest{})
	last := events[len(events)-1]
	if !errors.Is(err, kimi.ErrReported) || errors.Is(err, adapter.ErrNotSignedIn) || !errors.Is(err, service.ErrRunFailed) ||
		last.Type != service.EventRunFailed || !strings.Contains(last.Message, "provider.auth_error: "+noPlan) {
		t.Fatalf("Run(no plan) = %v, last event %+v", err, last)
	}

	events, err = kimiRunScript(t, listSessions+kimiFailingRun(kimiUnexplainedStderr), service.RunRequest{ResumeID: "session_resumed"})
	last = events[len(events)-1]
	if !errors.Is(err, adapter.ErrNotSignedIn) || !strings.Contains(last.Message, "Starts `kimi login` on the host") {
		t.Fatalf("Run(expired login) = %v, last event %+v", err, last)
	}

	if err := os.Remove(listed); err != nil {
		t.Fatal(err)
	}
	if _, err := kimiRunScript(t, listSessions+kimiFailingRun(kimiNodeWarning+kimiNoModelStderr), service.RunRequest{}); !errors.Is(err, adapter.ErrNotSignedIn) {
		t.Fatalf("Run(no model) = %v", err)
	}
	if _, err := os.Stat(listed); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an explained failure listed Kimi's sessions: %v", err)
	}
}
