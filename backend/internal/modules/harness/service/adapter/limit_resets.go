package adapter

import (
	"net/url"
	"strings"
)

// LimitResetGuide is what a vendor's users should know about the usage-limit
// resets saved up on their plan. A harness with Platform.LimitResets has only
// a Note, which Remote shows before it uses a reset. Any other harness also
// links to where the vendor lets users see or use theirs.
type LimitResetGuide struct {
	// Note is one or two sentences in plain words.
	Note string
	// URL is an HTTPS page of the vendor, and Label is that link's label.
	URL   string
	Label string
}

// problems returns what a guide breaks: it needs a note, and a labelled
// HTTPS link exactly when Remote cannot use the resets itself. A nil guide
// has none.
func (g *LimitResetGuide) problems(features Features) []string {
	if g == nil {
		return nil
	}
	var problems []string
	if strings.TrimSpace(g.Note) == "" {
		problems = append(problems, "LimitResetGuide needs a Note")
	}
	if features.Platform.LimitResets {
		if g.URL != "" || g.Label != "" {
			problems = append(problems, "LimitResetGuide has a link, but Platform.LimitResets uses the resets in Remote")
		}
		return problems
	}
	link, err := url.ParseRequestURI(g.URL)
	if err != nil || link.Scheme != "https" || link.Host == "" || strings.TrimSpace(g.Label) == "" {
		problems = append(problems, "LimitResetGuide.URL must be an absolute HTTPS link with a Label")
	}
	return problems
}
