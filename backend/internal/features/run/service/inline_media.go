package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// withoutInlineMedia returns history items with the bytes of each embedded
// image, audio clip, or document replaced by a note of its type and size.
// A receiver gets history as text, so encoded media would cost it tokens it
// cannot see: one 1 MB screenshot is about 450k tokens of base64. The
// formats are Anthropic's ("source": {"type": "base64", "data": …}),
// OpenAI's data URLs ("data:image/png;base64,…"), and Google's inline data
// ({"mimeType": …, "data": …}). Items without media are returned as they are.
func withoutInlineMedia(items json.RawMessage) (json.RawMessage, error) {
	if !bytes.Contains(items, []byte("base64")) && !bytes.Contains(items, []byte("imeType")) && !bytes.Contains(items, []byte("ime_type")) {
		return items, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(items))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if !stripInlineMedia(value) {
		return items, nil
	}
	return json.Marshal(value)
}

// stripInlineMedia replaces the encoded media inside value in place and
// reports whether it replaced any.
func stripInlineMedia(value any) bool {
	changed := false
	switch v := value.(type) {
	case []any:
		for i, item := range v {
			if s, ok := item.(string); ok {
				if note, ok := dataURLNote(s); ok {
					v[i], changed = note, true
				}
				continue
			}
			changed = stripInlineMedia(item) || changed
		}
	case map[string]any:
		if data, ok := v["data"].(string); ok && len(data) >= run.InlineMediaMinBytes {
			mediaType, _ := v["media_type"].(string)
			for _, key := range []string{"mimeType", "mime_type"} {
				if mediaType == "" {
					mediaType, _ = v[key].(string)
				}
			}
			if v["type"] == "base64" || mediaType != "" {
				v["data"], changed = mediaNote(mediaType, len(data)), true
			}
		}
		for key, item := range v {
			if s, ok := item.(string); ok {
				if note, ok := dataURLNote(s); ok {
					v[key], changed = note, true
				}
				continue
			}
			changed = stripInlineMedia(item) || changed
		}
	}
	return changed
}

// dataURLNote returns the note replacing s when s is a base64 data URL of
// at least run.InlineMediaMinBytes.
func dataURLNote(s string) (string, bool) {
	if len(s) < run.InlineMediaMinBytes || !strings.HasPrefix(s, "data:") {
		return "", false
	}
	header, data, ok := strings.Cut(s, ",")
	if !ok || !strings.HasSuffix(header, ";base64") {
		return "", false
	}
	return mediaNote(strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"), len(data)), true
}

// mediaNote describes media of mediaType whose base64 encoding is
// encodedBytes long.
func mediaNote(mediaType string, encodedBytes int) string {
	if mediaType == "" {
		mediaType = "media"
	}
	return fmt.Sprintf("[%s omitted from the handoff: %d KB]", mediaType, encodedBytes*3/4/1024)
}
