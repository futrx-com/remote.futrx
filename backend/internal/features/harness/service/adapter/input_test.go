package adapter

import (
	"errors"
	"strings"
	"testing"
)

// fullInput takes every part kind, PNG and PDF attachments up to 1 KiB read
// from disk, and one command.
func fullInput() InputSupport {
	return InputSupport{
		Parts:       []PartKind{PartImage, PartAudio, PartVideo, PartFile, PartSkill, PartMention, PartCommand},
		MediaTypes:  []string{"image/png", "audio/*", "video/mp4", "application/pdf"},
		MaxBytes:    1 << 10,
		FilesOnDisk: true,
		Commands:    []string{"compact"},
	}
}

// attachment returns a valid attachment part of kind.
func attachment(kind PartKind, mediaType string) Part {
	return Part{Kind: kind, Name: "upload", MediaType: mediaType, Data: []byte("bytes"), Path: "/tmp/run/upload"}
}

// TestMessageValidateAcceptsEveryKind checks a message with one part of
// each kind but command, a command alone, and the text of a mixed message.
func TestMessageValidateAcceptsEveryKind(t *testing.T) {
	mixed := Message{Parts: []Part{
		{Kind: PartText, Text: "Look at these."},
		attachment(PartImage, "image/png"),
		attachment(PartAudio, "audio/wav"),
		attachment(PartVideo, "video/mp4"),
		attachment(PartFile, "application/pdf"),
		{Kind: PartSkill, Name: "review"},
		{Kind: PartMention, Path: "src/main.go"},
		{Kind: PartText, Text: "Then fix them."},
	}}
	if err := mixed.Validate(fullInput()); err != nil {
		t.Fatalf("Validate(mixed) = %v", err)
	}
	if got := mixed.Text(); got != "Look at these.\n\nThen fix them." {
		t.Fatalf("Text() = %q", got)
	}
	command := Message{Parts: []Part{{Kind: PartCommand, Name: "compact", Text: "keep the test plan"}}}
	if err := command.Validate(fullInput()); err != nil {
		t.Fatalf("Validate(command) = %v", err)
	}
	if err := TextMessage("hello").Validate(InputSupport{}); err != nil {
		t.Fatalf("Validate(text) on a text-only CLI = %v", err)
	}
}

// TestMessageValidateReportsEveryProblem checks each rule.
func TestMessageValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		message Message
		support InputSupport
		want    string
	}{
		"empty":            {Message{}, fullInput(), "at least one part"},
		"empty text":       {Message{Parts: []Part{{Kind: PartText}}}, fullInput(), "text is empty"},
		"unsupported kind": {Message{Parts: []Part{attachment(PartImage, "image/png")}}, InputSupport{}, "does not take image parts"},
		"unknown kind":     {Message{Parts: []Part{{Kind: "hologram"}}}, InputSupport{Parts: []PartKind{"hologram"}}, `unknown kind "hologram"`},
		"no data":          {Message{Parts: []Part{{Kind: PartImage, MediaType: "image/png", Path: "/tmp/a"}}}, fullInput(), "needs its Data"},
		"too large": {Message{Parts: []Part{{Kind: PartImage, MediaType: "image/png", Data: make([]byte, 2<<10), Path: "/tmp/a"}}},
			fullInput(), "over this CLI's 1024-byte limit"},
		"wrong family":    {Message{Parts: []Part{attachment(PartImage, "application/pdf")}}, fullInput(), "is not of the image kind"},
		"unlisted type":   {Message{Parts: []Part{attachment(PartImage, "image/gif")}}, fullInput(), "does not take image/gif"},
		"no media type":   {Message{Parts: []Part{attachment(PartFile, "")}}, fullInput(), "is not of the file kind"},
		"not on disk":     {Message{Parts: []Part{{Kind: PartFile, MediaType: "application/pdf", Data: []byte("x")}}}, fullInput(), "needs a Path"},
		"unnamed skill":   {Message{Parts: []Part{{Kind: PartSkill}}}, fullInput(), "needs the skill's Name"},
		"mention no path": {Message{Parts: []Part{{Kind: PartMention, Name: "main"}}}, fullInput(), "needs a Path"},
		"unknown command": {Message{Parts: []Part{{Kind: PartCommand, Name: "goal"}}}, fullInput(), `does not take the command "goal"`},
		"command with text": {Message{Parts: []Part{{Kind: PartCommand, Name: "compact"}, {Kind: PartText, Text: "now"}}},
			fullInput(), "the only part of its message"},
	}
	for name, tc := range cases {
		err := tc.message.Validate(tc.support)
		if !errors.Is(err, ErrInvalidInput) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidInput naming %q", name, err, tc.want)
		}
	}
}
