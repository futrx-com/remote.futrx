package tests

import (
	"errors"
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// adapterFullInput takes every part kind, PNG and PDF attachments up to 1 KiB read
// from disk, and one command.
func adapterFullInput() adapter.InputSupport {
	return adapter.InputSupport{
		Parts:       []adapter.PartKind{adapter.PartImage, adapter.PartAudio, adapter.PartVideo, adapter.PartFile, adapter.PartSkill, adapter.PartMention, adapter.PartCommand},
		MediaTypes:  []string{"image/png", "audio/*", "video/mp4", "application/pdf"},
		MaxBytes:    1 << 10,
		FilesOnDisk: true,
		Commands:    []string{"compact"},
	}
}

// adapterAttachment returns a valid attachment part of kind.
func adapterAttachment(kind adapter.PartKind, mediaType string) adapter.Part {
	return adapter.Part{Kind: kind, Name: "upload", MediaType: mediaType, Data: []byte("bytes"), Path: "/tmp/run/upload"}
}

// TestAdapterMessageValidateAcceptsEveryKind checks a message with one part of
// each kind but command, a command alone, and the text of a mixed message.
func TestAdapterMessageValidateAcceptsEveryKind(t *testing.T) {
	mixed := adapter.Message{Parts: []adapter.Part{
		{Kind: adapter.PartText, Text: "Look at these."},
		adapterAttachment(adapter.PartImage, "image/png"),
		adapterAttachment(adapter.PartAudio, "audio/wav"),
		adapterAttachment(adapter.PartVideo, "video/mp4"),
		adapterAttachment(adapter.PartFile, "application/pdf"),
		{Kind: adapter.PartSkill, Name: "review"},
		{Kind: adapter.PartMention, Path: "src/main.go"},
		{Kind: adapter.PartText, Text: "Then fix them."},
	}}
	if err := mixed.Validate(adapterFullInput()); err != nil {
		t.Fatalf("Validate(mixed) = %v", err)
	}
	if got := mixed.Text(); got != "Look at these.\n\nThen fix them." {
		t.Fatalf("Text() = %q", got)
	}
	command := adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartCommand, Name: "compact", Text: "keep the test plan"}}}
	if err := command.Validate(adapterFullInput()); err != nil {
		t.Fatalf("Validate(command) = %v", err)
	}
	if err := adapter.TextMessage("hello").Validate(adapter.InputSupport{}); err != nil {
		t.Fatalf("Validate(text) on a text-only CLI = %v", err)
	}
}

// TestAdapterMessageValidateReportsEveryProblem checks each rule.
func TestAdapterMessageValidateReportsEveryProblem(t *testing.T) {
	cases := map[string]struct {
		message adapter.Message
		support adapter.InputSupport
		want    string
	}{
		"empty":            {adapter.Message{}, adapterFullInput(), "at least one part"},
		"empty text":       {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartText}}}, adapterFullInput(), "text is empty"},
		"unsupported kind": {adapter.Message{Parts: []adapter.Part{adapterAttachment(adapter.PartImage, "image/png")}}, adapter.InputSupport{}, "does not take image parts"},
		"unknown kind":     {adapter.Message{Parts: []adapter.Part{{Kind: "hologram"}}}, adapter.InputSupport{Parts: []adapter.PartKind{"hologram"}}, `unknown kind "hologram"`},
		"no data":          {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartImage, MediaType: "image/png", Path: "/tmp/a"}}}, adapterFullInput(), "needs its Data"},
		"too large": {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartImage, MediaType: "image/png", Data: make([]byte, 2<<10), Path: "/tmp/a"}}},
			adapterFullInput(), "over this CLI's 1024-byte limit"},
		"wrong family":    {adapter.Message{Parts: []adapter.Part{adapterAttachment(adapter.PartImage, "application/pdf")}}, adapterFullInput(), "is not of the image kind"},
		"unlisted type":   {adapter.Message{Parts: []adapter.Part{adapterAttachment(adapter.PartImage, "image/gif")}}, adapterFullInput(), "does not take image/gif"},
		"no media type":   {adapter.Message{Parts: []adapter.Part{adapterAttachment(adapter.PartFile, "")}}, adapterFullInput(), "is not of the file kind"},
		"not on disk":     {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartFile, MediaType: "application/pdf", Data: []byte("x")}}}, adapterFullInput(), "needs a Path"},
		"unnamed skill":   {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartSkill}}}, adapterFullInput(), "needs the skill's Name"},
		"mention no path": {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartMention, Name: "main"}}}, adapterFullInput(), "needs a Path"},
		"unknown command": {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartCommand, Name: "goal"}}}, adapterFullInput(), `does not take the command "goal"`},
		"command with text": {adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartCommand, Name: "compact"}, {Kind: adapter.PartText, Text: "now"}}},
			adapterFullInput(), "the only part of its message"},
	}
	for name, tc := range cases {
		err := tc.message.Validate(tc.support)
		if !errors.Is(err, adapter.ErrInvalidInput) || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Validate() = %v, want ErrInvalidInput naming %q", name, err, tc.want)
		}
	}
}
