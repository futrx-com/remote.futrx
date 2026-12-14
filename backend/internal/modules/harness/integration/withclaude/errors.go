package withclaude

import "errors"

// ErrProjectRequired means a run or a handoff was asked for outside a
// project: these harnesses run in project containers only.
var ErrProjectRequired = errors.New("Claude Code with other models runs in project chats")

// ErrNoKey means a call needed the vendor's key and the login has none.
var ErrNoKey = errors.New("no API key is configured; add one in Settings → Harnesses")
