package service

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
)

var (
	snippetImage      = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	snippetLink       = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	snippetHTMLTag    = regexp.MustCompile(`</?[A-Za-z][A-Za-z0-9-]*(?:\s[^<>]*)?/?>`)
	snippetFence      = regexp.MustCompile("```[A-Za-z0-9_+-]*")
	snippetLineMarker = regexp.MustCompile(`(?m)^[ \t]*(?:#{1,6}[ \t]+|>[ \t]?|[-*+][ \t]+(?:\[[ xX]\][ \t]+)?|\|)`)
	snippetRule       = regexp.MustCompile(`(?m)^[ \t]*(?:[-*_][ \t]*){3,}$|\|?[ \t]*:?-{3,}:?[ \t]*\|?`)
)

// SearchSnippet turns an excerpt whose matches are wrapped in
// chat.SnippetMatchOpen and chat.SnippetMatchClose into a search hit's display
// text: Markdown syntax is removed, whitespace collapsed, and the markers
// become the matches' UTF-16 offsets. The store builds hits with it.
func SearchSnippet(marked string) (string, []TextSpan) {
	text := snippetImage.ReplaceAllString(marked, "$1")
	text = snippetLink.ReplaceAllString(text, "$1")
	text = snippetHTMLTag.ReplaceAllString(text, "")
	text = snippetFence.ReplaceAllString(text, " ")
	text = snippetRule.ReplaceAllString(text, " ")
	text = snippetLineMarker.ReplaceAllString(text, "")
	text = snippetDelimiters().Replace(text)
	text = stripEmphasisMarks(text)
	text = strings.Join(strings.Fields(text), " ")
	return extractSnippetSpans(text)
}

// snippetDelimiters removes paired Markdown delimiters and code ticks, and
// turns table bars into spaces.
func snippetDelimiters() *strings.Replacer {
	return strings.NewReplacer("**", "", "__", "", "~~", "", "`", "", "|", " ")
}

// stripEmphasisMarks drops single `*`/`_` that open or close emphasis while
// keeping ones inside words, such as snake_case identifiers or 2*3.
func stripEmphasisMarks(text string) string {
	runes := []rune(text)
	// Match markers are invisible here, so `run_<match>test` stays one word.
	isWord := func(i, step int) bool {
		for ; i >= 0 && i < len(runes); i += step {
			if r := string(runes[i]); r != chat.SnippetMatchOpen && r != chat.SnippetMatchClose {
				return unicode.IsLetter(runes[i]) || unicode.IsDigit(runes[i])
			}
		}
		return false
	}
	var b strings.Builder
	for i, r := range runes {
		if (r == '*' || r == '_') && !(isWord(i-1, -1) && isWord(i+1, 1)) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// extractSnippetSpans removes the match markers from marked and returns the
// text with each match's UTF-16 offsets.
func extractSnippetSpans(marked string) (string, []TextSpan) {
	var b strings.Builder
	spans := []TextSpan{}
	offset, open := 0, -1
	for _, r := range marked {
		switch string(r) {
		case chat.SnippetMatchOpen:
			if open < 0 {
				open = offset
			}
		case chat.SnippetMatchClose:
			if open >= 0 && offset > open {
				spans = append(spans, TextSpan{Start: open, End: offset})
			}
			open = -1
		default:
			b.WriteRune(r)
			offset += utf16.RuneLen(r)
		}
	}
	if open >= 0 && offset > open {
		spans = append(spans, TextSpan{Start: open, End: offset})
	}
	return b.String(), spans
}
