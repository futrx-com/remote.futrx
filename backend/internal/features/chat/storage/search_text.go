package storage

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"strings"
	"unicode/utf8"
)

// textPart is text from one event, with where it starts in that event's text.
type textPart struct {
	Seq, T int64
	Offset int
	Text   string
}

// pendingText gathers a streamed message's text into chunks to search,
// carrying an overlap from one chunk into the next.
type pendingText struct {
	TurnID, GroupKey, Kind string
	Parts                  []textPart
	HasNew                 bool
	size                   int
}

// partsText joins the parts' text.
func partsText(parts []textPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

// partsBytes returns the parts' total length.
func partsBytes(parts []textPart) int {
	size := 0
	for _, p := range parts {
		size += len(p.Text)
	}
	return size
}

// suffixParts returns the last limit bytes of the parts, cut at a rune
// boundary.
func suffixParts(parts []textPart, limit int) []textPart {
	keep := []textPart{}
	used := 0
	for i := len(parts) - 1; i >= 0 && used < limit; i-- {
		p := parts[i]
		room := limit - used
		if len(p.Text) > room {
			start := len(p.Text) - room
			for start > 0 && !utf8.RuneStart(p.Text[start]) {
				start--
			}
			p.Text = p.Text[start:]
			p.Offset += start
		}
		keep = append(keep, p)
		used += len(p.Text)
	}
	for i, j := 0, len(keep)-1; i < j; i, j = i+1, j-1 {
		keep[i], keep[j] = keep[j], keep[i]
	}
	return keep
}

// flush emits the pending text if any of it is new, then keeps the overlap
// when overlap is set and drops the rest.
func (p *pendingText) flush(overlap bool, emit func(pendingText) error) error {
	if p.HasNew {
		if err := emit(*p); err != nil {
			return err
		}
	}
	if overlap {
		p.Parts = suffixParts(p.Parts, chat.SearchOverlapBytes)
	} else {
		p.Parts = nil
	}
	p.size = partsBytes(p.Parts)
	p.HasNew = false
	return nil
}

// appendText adds text from event seq, emitting each full chunk. Text of
// another group first emits what is pending.
func (p *pendingText) appendText(seq, t int64, turn, kind, group, text string, emit func(pendingText) error) error {
	if p.GroupKey != group {
		if err := p.flush(false, emit); err != nil {
			return err
		}
		p.GroupKey = group
		p.TurnID = turn
		p.Kind = kind
	}
	offset := 0
	for len(text) > 0 {
		room := chat.SearchChunkBytes - p.size
		take := len(text)
		if take > room {
			take = room
			for take > 0 && !utf8.RuneStart(text[take]) {
				take--
			}
		}
		if take == 0 {
			if err := p.flush(true, emit); err != nil {
				return err
			}
			continue
		}
		part := text[:take]
		text = text[take:]
		if n := len(p.Parts); n > 0 && p.Parts[n-1].Seq == seq {
			p.Parts[n-1].Text += part
		} else {
			p.Parts = append(p.Parts, textPart{Seq: seq, T: t, Offset: offset, Text: part})
		}
		offset += take
		p.size += take
		p.HasNew = true
		if p.size >= chat.SearchChunkBytes-utf8.UTFMax {
			if err := p.flush(true, emit); err != nil {
				return err
			}
		}
	}
	return nil
}
