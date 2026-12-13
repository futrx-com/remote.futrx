package service

import (
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/email"
)

// renderShell wraps already-rendered, already-escaped content in the branded
// card. Callers pass block HTML, never user input.
func renderShell(content string) string {
	var sb strings.Builder
	sb.Grow(len(email.ShellHead) + len(content) + len(email.ShellTail))
	sb.WriteString(email.ShellHead)
	sb.WriteString(content)
	sb.WriteString(email.ShellTail)
	return sb.String()
}

// renderBlocks renders blocks into the HTML card and the plain-text
// alternative in one pass, so the two parts can never drift apart.
func renderBlocks(blocks []block) (htmlBody, textBody string) {
	var h, t strings.Builder
	h.WriteString(`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" border="0">`)
	for i, b := range blocks {
		style := email.BlockGap
		if i == len(blocks)-1 {
			style = `padding:0;`
		}
		h.WriteString(`<tr><td style="`)
		h.WriteString(style)
		h.WriteString(`">`)
		h.WriteString(b.html())
		h.WriteString(`</td></tr>`)
		if line := b.text(); line != "" {
			if t.Len() > 0 {
				t.WriteString("\n\n")
			}
			t.WriteString(line)
		}
	}
	h.WriteString(`</table>`)
	if t.Len() > 0 {
		t.WriteString("\n\n--\n")
		t.WriteString(email.TextFooter)
	}
	return renderShell(h.String()), t.String()
}
