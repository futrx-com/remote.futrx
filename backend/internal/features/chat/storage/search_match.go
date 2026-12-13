package storage

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

// Match consecutive words, ignoring case and Latin accents. Only the last
// query word is a prefix, so incremental searches find unfinished words.
type searchPhrase []string

// nextSearchWord returns the bounds of the first word in text at or after
// pos, with start -1 when there is none. Letters, digits, private-use runes,
// and the marks after them make up a word.
func nextSearchWord(text string, pos int) (start, end int) {
	start = -1
	for pos < len(text) {
		r, n := utf8.DecodeRuneInString(text[pos:])
		word := unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.Is(unicode.Co, r)
		if word {
			if start < 0 {
				start = pos
			}
		} else if start >= 0 && !unicode.Is(unicode.Mn, r) {
			break
		}
		pos += n
	}
	return start, pos
}

// foldSearchWord folds word's case and drops the accents of Latin letters, so
// matching ignores both.
func foldSearchWord(word string) string {
	if strings.IndexFunc(word, func(r rune) bool { return r >= utf8.RuneSelf }) < 0 {
		return strings.ToLower(word)
	}
	word = cases.Fold().String(word)
	var b strings.Builder
	var latin bool
	for _, r := range norm.NFD.String(word) {
		if unicode.IsMark(r) {
			if latin {
				continue
			}
		} else {
			latin = unicode.Is(unicode.Latin, r)
		}
		b.WriteRune(r)
	}
	return b.String()
}

// newSearchPhrase splits a query into folded words.
func newSearchPhrase(text string) searchPhrase {
	var words searchPhrase
	for start, end := nextSearchWord(text, 0); start >= 0; start, end = nextSearchWord(text, end) {
		words = append(words, foldSearchWord(text[start:end]))
	}
	return words
}

// match reports whether the phrase matches text from the word at start and
// end, and returns where the match ends.
func (q searchPhrase) match(text string, start, end int) (int, bool) {
	for i, word := range q {
		token := foldSearchWord(text[start:end])
		if i == len(q)-1 {
			return end, strings.HasPrefix(token, word)
		}
		if token != word {
			break
		}
		start, end = nextSearchWord(text, end)
		if start < 0 {
			break
		}
	}
	return 0, false
}

// snippet returns an excerpt of text around the first match, with each match
// in it marked, or empty when nothing matches. It checks ctx as it scans.
func (q searchPhrase) snippet(ctx context.Context, text string) (string, error) {
	// Mark matches only inside one bounded excerpt, even for large tool output.
	const margin = 100
	var b strings.Builder
	var left, right, copied int
	nextCheck := 0
	for start, end := nextSearchWord(text, 0); start >= 0; start, end = nextSearchWord(text, end) {
		if right > 0 && start >= right {
			break
		}
		if start >= nextCheck {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			nextCheck = start + 65536
		}
		matchEnd, ok := q.match(text, start, end)
		if !ok {
			continue
		}
		if right == 0 {
			left = max(0, start-margin)
			for left > 0 && !utf8.RuneStart(text[left]) {
				left--
			}
			// Cap a token or a run of punctuation that is itself very long.
			right = min(len(text), matchEnd+margin, start+len(strings.Join(q, " "))+2*margin)
			for right < len(text) && !utf8.RuneStart(text[right]) {
				right++
			}
			copied = left
			if left > 0 {
				b.WriteString("… ")
			}
		}
		end = min(matchEnd, right)
		b.WriteString(text[copied:start])
		b.WriteString(chat.SnippetMatchOpen)
		b.WriteString(text[start:end])
		b.WriteString(chat.SnippetMatchClose)
		copied = end
	}
	if right == 0 {
		return "", nil
	}
	b.WriteString(text[copied:right])
	if right < len(text) {
		b.WriteString(" …")
	}
	return b.String(), nil
}
