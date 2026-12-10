package claude

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/google/uuid"
)

// exportClaudeContext serves a native context operation on a retained Claude
// session. A read uses the source transcript, up to req.NativeCheckpoint when
// set. A compact forks the session, runs /compact in the fork with a
// PostCompact hook that records the summary, and deletes the fork's
// transcript afterwards. It emits the active context as EventNativeContext,
// then the run's completion. A compact stopped by usage limits returns
// service.ErrCompactionQuota.
func exportClaudeContext(ctx context.Context, target harnessruntime.Target, binary string, req service.RunRequest, args []string, emit func(service.Event), opts harnessruntime.ProcessOptions) (err error) {
	if !req.Fork || req.ResumeID == "" || req.Prompt != "" {
		return errors.New("Claude native context requires a retained session and fork")
	}
	home, err := target.Command(ctx, "sh", "-c", `printf %s "${CLAUDE_CONFIG_DIR:-$HOME/.claude}"`).Output()
	if err != nil {
		return err
	}
	projects := filepath.Join(string(home), "projects")
	completion := service.Event{Type: service.EventRunCompleted, Provider: req.Provider}
	var path, boundary, summary string
	if req.ContextOperation == service.ReadContext {
		id, err := uuid.Parse(req.ResumeID)
		if err != nil || id.String() != req.ResumeID {
			return errors.New("invalid Claude source session")
		}
		path, err = transcript(ctx, target, projects, req.ResumeID)
		if err != nil {
			return err
		}
	} else {
		projects, err = target.Resolve(ctx, projects)
		if err != nil {
			return err
		}
		fork := uuid.NewString()
		defer func() {
			cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
			defer cancel()
			files, e := target.Matches(cleanup, projects, "*/"+fork+".jsonl")
			for _, file := range files {
				path, verifyErr := target.SessionFile(cleanup, projects, file)
				if verifyErr == nil && filepath.Dir(filepath.Dir(path)) == projects && filepath.Base(path) == fork+".jsonl" {
					verifyErr = target.Command(cleanup, "rm", "-f", "--", file).Run()
				}
				e = errors.Join(e, verifyErr)
			}
			err = errors.Join(err, e)
		}()
		private, e := target.PrivateDir(ctx)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, target.RemovePrivateDir(ctx, private)) }()
		receipt := filepath.Join(private, "post-compact.json")
		hook := map[string]string{"type": "command", "command": "cat > '" + strings.ReplaceAll(receipt, "'", "'\"'\"'") + "'"}
		settings, e := json.Marshal(map[string]any{"hooks": map[string]any{"PostCompact": []any{map[string]any{"matcher": "manual", "hooks": []any{hook}}}}})
		if e != nil {
			return e
		}
		cmd := target.Command(ctx, binary, append(args, "--session-id", fork, "--settings", string(settings))...)
		cmd.Stdin = strings.NewReader("/compact\n")
		harnessruntime.TerminateOnCancel(cmd)
		parser := NewParser(req)
		var quotaBlocked bool
		e = harnessruntime.RunProcess(ctx, cmd, parser, func(event service.Event) {
			if (event.Quota != nil && event.Quota.Status == "rejected") || (event.Type == service.EventRunFailed && compactQuotaMessage(event.Message)) {
				quotaBlocked = true
			}
			if event.Type == service.EventSystem && event.Subtype == "compact_boundary" {
				var frame streamMsg
				if json.Unmarshal(event.Raw, &frame) == nil && frame.SessionID == fork {
					boundary = frame.UUID
				}
			}
			if event.Type == service.EventRunCompleted {
				completion = event
				return
			}
			emit(event)
		}, opts)
		if err = ctx.Err(); err != nil {
			return err
		}
		if boundary == "" && quotaBlocked {
			return service.ErrCompactionQuota
		}
		if e != nil {
			return e
		}
		if boundary == "" {
			// The CLI can return a slash-command error in a successful result frame.
			var result streamMsg
			if json.Unmarshal(completion.Raw, &result) == nil && result.SessionID == fork {
				if detail := strings.TrimSpace(result.Result); strings.HasPrefix(detail, "Error during compaction:") {
					if compactQuotaMessage(strings.TrimPrefix(detail, "Error during compaction:")) {
						return fmt.Errorf("%w: %s", service.ErrCompactionQuota, detail)
					}
					return errors.New(detail)
				}
			}
			return errors.New("Claude did not complete a fresh native compact boundary")
		}
		b, e := target.Read(ctx, receipt)
		if e != nil {
			return e
		}
		var event struct {
			Session string `json:"session_id"`
			Hook    string `json:"hook_event_name"`
			Trigger string
			Path    string `json:"transcript_path"`
			Summary string `json:"compact_summary"`
		}
		if e = json.Unmarshal(b, &event); e != nil {
			return e
		}
		if event.Session != fork || event.Hook != "PostCompact" || event.Trigger != "manual" || strings.TrimSpace(event.Summary) == "" {
			return errors.New("Claude returned an invalid PostCompact receipt")
		}
		path, e = transcript(ctx, target, projects, fork)
		if e != nil {
			return e
		}
		actual, e := target.Resolve(ctx, event.Path)
		if e != nil || path != actual {
			return errors.New("Claude returned an unexpected fork transcript path")
		}
		summary = event.Summary
	}
	through := req.NativeCheckpoint
	if boundary != "" {
		through = ""
	}
	rows, err := activeClaudeContext(ctx, target, path, through, boundary, summary)
	if err != nil {
		return err
	}
	emit(service.Event{Type: service.EventNativeContext, Data: rows, Provider: req.Provider})
	emit(completion)
	return nil
}

// compactQuotaMessage reports whether a CLI error message says a usage or rate
// limit stopped the compaction.
func compactQuotaMessage(message string) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	return strings.HasPrefix(message, "you've hit your ") && strings.Contains(message, "limit") ||
		strings.HasPrefix(message, "usage limit reached") || strings.HasPrefix(message, "api error: 429") ||
		strings.HasPrefix(message, "api error: request rejected (429)") ||
		strings.HasPrefix(message, "rate limit reached")
}

// transcript returns the resolved path of session id's JSONL transcript in a
// directory under projects. It wraps service.ErrCompactionUnavailable when
// there is none and errors when several match or the path is unexpected.
func transcript(ctx context.Context, t harnessruntime.Target, projects, id string) (string, error) {
	paths, err := t.Matches(ctx, projects, "*/"+id+".jsonl")
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("%w: missing Claude transcript", service.ErrCompactionUnavailable)
	}
	if len(paths) != 1 {
		return "", fmt.Errorf("cannot locate unique Claude transcript for %s", id)
	}
	projects, err = t.Resolve(ctx, projects)
	if err != nil {
		return "", err
	}
	path, err := t.SessionFile(ctx, projects, paths[0])
	if err != nil {
		return "", err
	}
	if filepath.Dir(filepath.Dir(path)) != projects || filepath.Base(path) != id+".jsonl" {
		return "", errors.New("unexpected Claude transcript path")
	}
	return path, nil
}
