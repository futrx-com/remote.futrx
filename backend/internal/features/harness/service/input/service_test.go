package input

import (
	"errors"
	"slices"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// onDisk takes images and PDFs read from disk, skills, mentions, and the
// compact command.
func onDisk() adapter.InputSupport {
	return adapter.InputSupport{
		Parts:       []adapter.PartKind{adapter.PartImage, adapter.PartFile, adapter.PartSkill, adapter.PartMention, adapter.PartCommand},
		MediaTypes:  []string{"image/*", "application/pdf"},
		FilesOnDisk: true,
		Commands:    []string{"compact"},
	}
}

// TestMessageOrdersPartsAndNamesFiles checks the order of parts, the kind
// each upload gets, and safe, unique file names for a CLI reading from disk.
func TestMessageOrdersPartsAndNamesFiles(t *testing.T) {
	service := New(Config{MaxAttachmentBytes: 1 << 10})
	message, files, err := service.Message(Draft{
		Text:     "Compare these.",
		Skills:   []string{"review"},
		Mentions: []string{"src/app.go"},
		Uploads: []Upload{
			{Name: "../../etc/shot.png", MediaType: "image/png", Data: []byte("a")},
			{Name: "shot.png", MediaType: "image/png", Data: []byte("b")},
			{Name: "Report Q4.pdf", MediaType: "application/pdf", Data: []byte("c")},
			{Name: "...", MediaType: "image/jpeg", Data: []byte("d")},
		},
	}, onDisk(), "/tmp/run-1")
	if err != nil {
		t.Fatalf("Message() = %v", err)
	}
	var kinds []adapter.PartKind
	var paths []string
	for _, part := range message.Parts {
		kinds = append(kinds, part.Kind)
		if part.Data != nil {
			paths = append(paths, part.Path)
		}
	}
	wantKinds := []adapter.PartKind{adapter.PartText, adapter.PartSkill, adapter.PartMention, adapter.PartImage, adapter.PartImage, adapter.PartFile, adapter.PartImage}
	if !slices.Equal(kinds, wantKinds) {
		t.Fatalf("kinds = %q, want %q", kinds, wantKinds)
	}
	wantPaths := []string{
		"/tmp/run-1/attachment-shot.png", "/tmp/run-1/attachment-2-shot.png",
		"/tmp/run-1/attachment-Report_Q4.pdf", "/tmp/run-1/attachment-file-4",
	}
	if !slices.Equal(paths, wantPaths) {
		t.Fatalf("paths = %q, want %q", paths, wantPaths)
	}
	if len(files) != 4 || files[1].Name != "attachment-2-shot.png" || string(files[1].Content) != "b" {
		t.Fatalf("files = %+v", files)
	}
	if err := (adapter.LaunchSpec{TempFiles: files}).Validate(adapter.Manifest{}, adapter.Run{}); err != nil {
		t.Fatalf("the files are not valid temporary files: %v", err)
	}
}

// TestMessageRefusesWhatTheCLICannotTake checks the platform cap, a part
// kind the CLI does not take, and a command message.
func TestMessageRefusesWhatTheCLICannotTake(t *testing.T) {
	service := New(Config{MaxAttachmentBytes: 2})
	big := Draft{Uploads: []Upload{{Name: "a.png", MediaType: "image/png", Data: []byte("abc")}}}
	if _, _, err := service.Message(big, onDisk(), "/tmp/run"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Message(over the cap) = %v, want ErrTooLarge", err)
	}
	audio := Draft{Text: "listen", Uploads: []Upload{{Name: "a.wav", MediaType: "audio/wav", Data: []byte("a")}}}
	if _, _, err := service.Message(audio, onDisk(), "/tmp/run"); !errors.Is(err, adapter.ErrInvalidInput) {
		t.Errorf("Message(audio) = %v, want ErrInvalidInput", err)
	}
	if _, _, err := service.Message(Draft{}, onDisk(), "/tmp/run"); !errors.Is(err, adapter.ErrInvalidInput) {
		t.Errorf("Message(empty) = %v, want ErrInvalidInput", err)
	}
	message, files, err := service.Message(Draft{Command: "compact", Text: "keep the plan"}, onDisk(), "/tmp/run")
	if err != nil || len(files) != 0 || len(message.Parts) != 1 || message.Parts[0].Kind != adapter.PartCommand || message.Parts[0].Text != "keep the plan" {
		t.Fatalf("Message(command) = %+v, %v, %v", message, files, err)
	}
	if _, _, err := service.Message(Draft{Command: "goal"}, onDisk(), "/tmp/run"); !errors.Is(err, adapter.ErrInvalidInput) {
		t.Errorf("Message(unknown command) = %v, want ErrInvalidInput", err)
	}
}
