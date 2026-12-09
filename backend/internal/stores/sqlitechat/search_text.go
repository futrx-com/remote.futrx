package sqlitechat

import (
	"strings"
	"unicode/utf8"
)

const searchChunkBytes = 8192
const searchOverlapBytes = 2048 // Covers the service's maximum 512-rune query.

type textPart struct {
	Seq, T int64
	Offset int
	Text   string
}

type pendingText struct {
	TurnID, GroupKey, Kind string
	Parts                  []textPart
	HasNew                 bool
	size                   int
}

func partsText(parts []textPart) string {
	var b strings.Builder
	for _, p := range parts {
		b.WriteString(p.Text)
	}
	return b.String()
}

func partsBytes(parts []textPart) int {
	size := 0
	for _, p := range parts {
		size += len(p.Text)
	}
	return size
}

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

func (p *pendingText) flush(overlap bool, emit func(pendingText) error) error {
	if p.HasNew {
		if err := emit(*p); err != nil {
			return err
		}
	}
	if overlap {
		p.Parts = suffixParts(p.Parts, searchOverlapBytes)
	} else {
		p.Parts = nil
	}
	p.size = partsBytes(p.Parts)
	p.HasNew = false
	return nil
}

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
		room := searchChunkBytes - p.size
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
		if p.size >= searchChunkBytes-utf8.UTFMax {
			if err := p.flush(true, emit); err != nil {
				return err
			}
		}
	}
	return nil
}
