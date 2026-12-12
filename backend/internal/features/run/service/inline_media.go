package service

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/run"
)

// saveMedia stores media of mediaType and returns the path the receiver
// opens it at.
type saveMedia func(mediaType string, data []byte) (string, error)

// withoutInlineMedia returns history items with the bytes of each embedded
// image, audio clip, or document replaced by a note of its type and size,
// and, when save stores it, where the receiver can open it. Every harness
// CLI opens an image from a path with its own tool when it needs it (Claude
// Code's Read, Codex's view_image, Kimi Code's ReadMediaFile, agy's file
// reading), while encoded media sent as history text is unreadable to it and
// costs about a token per three bytes: one 1 MB screenshot is some 450k
// tokens. The formats are Anthropic's ("source": {"type": "base64", "data":
// …}), OpenAI's data URLs ("data:image/png;base64,…"), and Google's inline
// data ({"mimeType": …, "data": …}). Items without media are returned as
// they are.
func withoutInlineMedia(items json.RawMessage, save saveMedia) (json.RawMessage, error) {
	if !bytes.Contains(items, []byte("base64")) && !bytes.Contains(items, []byte("imeType")) && !bytes.Contains(items, []byte("ime_type")) {
		return items, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(items))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if !stripInlineMedia(value, save) {
		return items, nil
	}
	return json.Marshal(value)
}

// stripInlineMedia replaces the encoded media inside value in place and
// reports whether it replaced any.
func stripInlineMedia(value any, save saveMedia) bool {
	changed := false
	switch v := value.(type) {
	case []any:
		for i, item := range v {
			if s, ok := item.(string); ok {
				if note, ok := dataURLNote(s, save); ok {
					v[i], changed = note, true
				}
				continue
			}
			changed = stripInlineMedia(item, save) || changed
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
				v["data"], changed = mediaNote(mediaType, data, save), true
			}
		}
		for key, item := range v {
			if s, ok := item.(string); ok {
				if note, ok := dataURLNote(s, save); ok {
					v[key], changed = note, true
				}
				continue
			}
			changed = stripInlineMedia(item, save) || changed
		}
	}
	return changed
}

// dataURLNote returns the note replacing s when s is a base64 data URL of
// at least run.InlineMediaMinBytes.
func dataURLNote(s string, save saveMedia) (string, bool) {
	if len(s) < run.InlineMediaMinBytes || !strings.HasPrefix(s, "data:") {
		return "", false
	}
	header, data, ok := strings.Cut(s, ",")
	if !ok || !strings.HasSuffix(header, ";base64") {
		return "", false
	}
	return mediaNote(strings.TrimSuffix(strings.TrimPrefix(header, "data:"), ";base64"), data, save), true
}

// mediaNote describes base64 media of mediaType: where save stored it; for
// a receiving model that cannot view images, that it was left out; or, when
// it cannot be decoded or stored, only its type and size.
func mediaNote(mediaType, encoded string, save saveMedia) string {
	if mediaType == "" {
		mediaType = "media"
	}
	size := len(encoded) * 3 / 4 / 1024
	if save != nil {
		if data, err := decodeBase64(encoded); err == nil {
			saved, err := save(mediaType, data)
			switch {
			case err == nil:
				return fmt.Sprintf("[%s, %d KB, moved out of the handoff to %s; open that file to see it]", mediaType, size, saved)
			case errors.Is(err, run.ErrReceiverViewsNoImages):
				return fmt.Sprintf("[%s omitted from the handoff: %d KB; %v]", mediaType, size, err)
			}
		}
	}
	return fmt.Sprintf("[%s omitted from the handoff: %d KB]", mediaType, size)
}

// decodeBase64 decodes standard or URL-safe base64, padded or not.
func decodeBase64(encoded string) ([]byte, error) {
	var err error
	for _, encoding := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		var data []byte
		if data, err = encoding.DecodeString(encoded); err == nil {
			return data, nil
		}
	}
	return nil, err
}

// mediaFileName names media after its content, so the same image handed
// over twice is saved once: handoff-<16 hex digits of its SHA-256> with the
// extension of mediaType.
func mediaFileName(mediaType string, data []byte) string {
	sum := sha256.Sum256(data)
	return run.HandoffMediaPrefix + hex.EncodeToString(sum[:8]) + mediaExtension(mediaType)
}

// mediaExtension returns the file extension of mediaType, or ".bin".
func mediaExtension(mediaType string) string {
	switch strings.ToLower(mediaType) {
	case "image/png":
		return ".png"
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/svg+xml":
		return ".svg"
	case "application/pdf":
		return ".pdf"
	case "audio/mpeg":
		return ".mp3"
	case "audio/wav", "audio/x-wav":
		return ".wav"
	case "video/mp4":
		return ".mp4"
	}
	return ".bin"
}
