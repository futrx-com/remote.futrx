// Package input turns what a user sends into the message a harness gets.
// It is the platform side of the adapter's Input section and Message: the
// adapter says what its CLI takes, and this package builds the message in
// order, names attachment files safely for CLIs that read them from disk,
// and refuses anything the CLI cannot take.
package input

import (
	"fmt"
	"path"
	"strings"
	"unicode"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// Service builds messages under the platform's own attachment size limit,
// which applies on top of each CLI's Input.MaxBytes.
type Service struct {
	config Config
}

// Config is the platform's input policy.
type Config struct {
	// MaxAttachmentBytes caps one upload for every harness; zero means no
	// platform cap.
	MaxAttachmentBytes int64
}

// Draft is what a user sends in one message. A Command is sent alone, with
// Text as its arguments.
type Draft struct {
	Text     string
	Skills   []string
	Mentions []string
	Uploads  []Upload
	Command  string
}

// Upload is a file the user attached.
type Upload struct {
	Name      string
	MediaType string
	Data      []byte
}

// New returns a Service applying config.
func New(config Config) *Service {
	return &Service{config: config}
}

// Message builds the message of draft for a CLI that takes support, in
// order: text, skills, mentions, then uploads, each upload of the part kind
// its media type names. When the CLI reads attachments from disk, each gets a
// safe, unique file name under tempDir, the run's private folder as the CLI
// sees it, and the returned files are what the runner writes there. It
// returns ErrTooLarge for an upload over the platform's cap, and
// adapter.ErrInvalidInput for anything the CLI cannot take.
func (s *Service) Message(draft Draft, support adapter.InputSupport, tempDir string) (adapter.Message, []adapter.TempFile, error) {
	if draft.Command != "" {
		message := adapter.Message{Parts: []adapter.Part{{Kind: adapter.PartCommand, Name: draft.Command, Text: draft.Text}}}
		return message, nil, message.Validate(support)
	}
	var message adapter.Message
	if draft.Text != "" {
		message.Parts = append(message.Parts, adapter.Part{Kind: adapter.PartText, Text: draft.Text})
	}
	for _, skill := range draft.Skills {
		message.Parts = append(message.Parts, adapter.Part{Kind: adapter.PartSkill, Name: skill})
	}
	for _, mention := range draft.Mentions {
		message.Parts = append(message.Parts, adapter.Part{Kind: adapter.PartMention, Path: mention})
	}
	var files []adapter.TempFile
	names := map[string]bool{}
	for index, upload := range draft.Uploads {
		if s.config.MaxAttachmentBytes > 0 && int64(len(upload.Data)) > s.config.MaxAttachmentBytes {
			return adapter.Message{}, nil, fmt.Errorf("%w: %s is %d bytes, over %d", ErrTooLarge, upload.Name, len(upload.Data), s.config.MaxAttachmentBytes)
		}
		part := adapter.Part{Kind: kindOf(upload.MediaType), Name: upload.Name, MediaType: upload.MediaType, Data: upload.Data}
		if support.FilesOnDisk {
			name := attachmentPrefix + uniqueName(index, upload.Name, names)
			part.Path = path.Join(tempDir, name)
			files = append(files, adapter.TempFile{Name: name, Content: upload.Data})
		}
		message.Parts = append(message.Parts, part)
	}
	if err := message.Validate(support); err != nil {
		return adapter.Message{}, nil, err
	}
	return message, files, nil
}

// kindOf returns the part kind a media type names: an image, audio, or
// video type, or a file for anything else.
func kindOf(mediaType string) adapter.PartKind {
	family, _, _ := strings.Cut(mediaType, "/")
	switch family {
	case "image":
		return adapter.PartImage
	case "audio":
		return adapter.PartAudio
	case "video":
		return adapter.PartVideo
	default:
		return adapter.PartFile
	}
}

// uniqueName returns a file name for the index-th upload: its base name
// with anything but letters, digits, dots, dashes, and underscores replaced,
// never hidden or empty, and numbered when taken.
func uniqueName(index int, name string, taken map[string]bool) string {
	clean := strings.Map(func(r rune) rune {
		if r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r) || r == '.' || r == '-' || r == '_') {
			return r
		}
		return '_'
	}, path.Base(strings.ReplaceAll(name, "\\", "/")))
	clean = strings.TrimLeft(clean, ".")
	if clean == "" || clean == "_" {
		clean = fmt.Sprintf("file-%d", index+1)
	}
	candidate := clean
	for number := 2; taken[candidate]; number++ {
		candidate = fmt.Sprintf("%d-%s", number, clean)
	}
	taken[candidate] = true
	return candidate
}
