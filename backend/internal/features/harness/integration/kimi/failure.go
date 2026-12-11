package kimi

import (
	"bytes"
	"context"
	"encoding/json"
	"path"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/shared/output"
)

// listedSession is one session `kimi session list --json` prints.
type listedSession struct {
	ID             string `json:"id"`
	SessionDir     string `json:"sessionDir"`
	LastTurnReason string `json:"lastTurnReason"`
}

// turnEnding is a turn.ended record of Kimi's wire record. The error is set
// when the turn failed; its details carry the HTTP status of a failed
// provider request.
type turnEnding struct {
	Type   string `json:"type"`
	Reason string `json:"reason"`
	Error  *struct {
		Code    string         `json:"code"`
		Message string         `json:"message"`
		Details map[string]any `json:"details"`
	} `json:"error"`
}

// ReadFailure reads why a run failed from Kimi's session record when kimi
// printed only that the turn failed (unexplainedTurnFailure), as Kimi 2.10.0
// does for every provider error, such as an account whose plan has no Kimi
// Code. It finds the session the run resumed, or else the most recently
// updated session in the run's folder whose last turn failed, and maps the
// error of its last failed turn with codedFailure. It returns nil when
// there is nothing more to tell.
func (Adapter) ReadFailure(ctx context.Context, failure adapter.Failure, login adapter.Login) error {
	if login.Machine == nil {
		return nil
	}
	if first, _ := kimiDiagnostic(failure.Stderr); first != unexplainedTurnFailure {
		return nil
	}
	dir := failedSession(ctx, login.Machine, failure.Run.Request.ResumeID)
	if dir == "" {
		return nil
	}
	record, err := login.Machine.ReadFile(ctx, path.Join(dir, sessionWireRecord), 0)
	if err != nil {
		return nil
	}
	ending, ok := lastFailedTurn(record)
	if !ok {
		return nil
	}
	status, _ := ending.Error.Details["statusCode"].(float64)
	diagnostic := output.TruncateHead(ending.Error.Code+": "+ending.Error.Message, maxDiagnosticBytes)
	return codedFailure(ending.Error.Code, int(status), diagnostic)
}

// failedSession returns the folder of the session a failed run ran in: the
// one it resumed, or else the most recently updated one in the machine's
// folder whose last turn failed. It returns "" when Kimi lists none.
func failedSession(ctx context.Context, machine adapter.Machine, resumeID string) string {
	listing, err := machine.Output(ctx, "session", "list", "--json", "--limit", sessionListLimit)
	if err != nil {
		return ""
	}
	var sessions []listedSession
	if json.Unmarshal(listing, &sessions) != nil {
		return ""
	}
	for _, session := range sessions {
		if resumeID != "" && session.ID == resumeID {
			return session.SessionDir
		}
		if resumeID == "" && session.LastTurnReason == failedTurnReason {
			return session.SessionDir
		}
	}
	return ""
}

// lastFailedTurn returns the last turn.ended record of record, a wire
// record, when that turn failed with an error Kimi coded.
func lastFailedTurn(record []byte) (turnEnding, bool) {
	var last turnEnding
	found := false
	for line := range bytes.SplitSeq(record, []byte("\n")) {
		if !bytes.Contains(line, []byte(`"`+turnEndedRecord+`"`)) {
			continue
		}
		var ending turnEnding
		if json.Unmarshal(line, &ending) != nil || ending.Type != turnEndedRecord {
			continue
		}
		last, found = ending, true
	}
	if !found || last.Reason != failedTurnReason || last.Error == nil || !errorCode.MatchString(last.Error.Code) {
		return turnEnding{}, false
	}
	return last, true
}
