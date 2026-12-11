package adapter

import (
	"fmt"
	"slices"
	"strings"
)

// Message is what a user sends a CLI: its parts, in order, such as text
// with a screenshot. A run's first message is Run.Message; later ones and
// steering arrive in Input.Message. Check it with Validate against the
// manifest's Input section before handing it to an adapter.
type Message struct {
	Parts []Part
}

// Part is one piece of a Message. Which fields are set depends on Kind.
type Part struct {
	Kind PartKind
	// Text is a PartText's text, or a PartCommand's arguments.
	Text string
	// Name is a PartSkill's skill, a PartCommand's command without its
	// slash, or the file name of an attachment.
	Name string
	// MediaType is an attachment's type, such as "image/png".
	MediaType string
	// Data is an attachment's bytes, for CLIs that take them inline.
	Data []byte
	// Path is a PartMention's target, or where the platform placed a copy of
	// an attachment the CLI reads from disk, as the CLI sees it.
	Path string
}

// PartKind names what a Part holds, such as PartImage.
type PartKind string

// InputSupport is the manifest's Input section: what a message to the CLI
// may hold besides text. The platform offers only these in the UI and
// refuses anything else before a run starts.
type InputSupport struct {
	// Parts lists the kinds the CLI takes besides PartText, such as
	// PartImage and PartFile.
	Parts []PartKind
	// MediaTypes limits attachments to these types, such as "image/png" or
	// "image/*". Empty takes any type of each listed kind.
	MediaTypes []string
	// MaxBytes caps one attachment. Zero leaves only the platform's cap.
	MaxBytes int64
	// FilesOnDisk means the CLI reads attachments from files: the platform
	// places a copy where the CLI can read it and sets Part.Path.
	FilesOnDisk bool
	// Commands lists the CLI's own commands a PartCommand may run, without
	// their slash, such as "compact".
	Commands []string
}

// TextMessage returns a Message holding only text.
func TextMessage(text string) Message {
	return Message{Parts: []Part{{Kind: PartText, Text: text}}}
}

// Validate returns ErrInvalidInput listing every rule m breaks against
// support: a message needs a part; a command stands alone; each part needs
// the fields of its kind; and attachments must be of a listed kind and
// media type, within MaxBytes, and on disk when FilesOnDisk.
func (m Message) Validate(support InputSupport) error {
	var problems []string
	if len(m.Parts) == 0 {
		problems = append(problems, "a message needs at least one part")
	}
	for index, part := range m.Parts {
		if part.Kind != PartText && !slices.Contains(support.Parts, part.Kind) {
			problems = append(problems, fmt.Sprintf("part %d: this CLI does not take %s parts", index, part.Kind))
			continue
		}
		if part.Kind == PartCommand && len(m.Parts) > 1 {
			problems = append(problems, fmt.Sprintf("part %d: a command is the only part of its message", index))
		}
		problems = append(problems, part.problems(index, support)...)
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%w: %s", ErrInvalidInput, strings.Join(problems, "; "))
}

// Skills returns the names of the message's skill parts, in order, each
// once.
func (m Message) Skills() []string {
	var names []string
	for _, part := range m.Parts {
		if part.Kind == PartSkill && !slices.Contains(names, part.Name) {
			names = append(names, part.Name)
		}
	}
	return names
}

// Text returns the message's text parts joined by blank lines, for CLIs
// that take only text. Other parts are left out.
func (m Message) Text() string {
	var texts []string
	for _, part := range m.Parts {
		if part.Kind == PartText {
			texts = append(texts, part.Text)
		}
	}
	return strings.Join(texts, "\n\n")
}

// problems returns what p, the index-th part, lacks for its kind under
// support.
func (p Part) problems(index int, support InputSupport) []string {
	var problems []string
	where := fmt.Sprintf("part %d", index)
	switch p.Kind {
	case PartText:
		if p.Text == "" {
			problems = append(problems, where+": text is empty")
		}
	case PartImage, PartAudio, PartVideo, PartFile:
		problems = append(problems, p.attachmentProblems(where, support)...)
	case PartSkill:
		if strings.TrimSpace(p.Name) == "" {
			problems = append(problems, where+": a skill part needs the skill's Name")
		}
	case PartMention:
		if strings.TrimSpace(p.Path) == "" {
			problems = append(problems, where+": a mention needs a Path")
		}
	case PartCommand:
		if !slices.Contains(support.Commands, p.Name) {
			problems = append(problems, fmt.Sprintf("%s: this CLI does not take the command %q", where, p.Name))
		}
	default:
		problems = append(problems, fmt.Sprintf("%s has unknown kind %q", where, p.Kind))
	}
	return problems
}

// attachmentProblems returns what an image, audio, video, or file part
// lacks: bytes within MaxBytes, a media type of its kind among the listed
// ones, and a path when the CLI reads files from disk.
func (p Part) attachmentProblems(where string, support InputSupport) []string {
	var problems []string
	if len(p.Data) == 0 {
		problems = append(problems, where+": an attachment needs its Data")
	}
	if support.MaxBytes > 0 && int64(len(p.Data)) > support.MaxBytes {
		problems = append(problems, fmt.Sprintf("%s: %d bytes is over this CLI's %d-byte limit", where, len(p.Data), support.MaxBytes))
	}
	family, _, _ := strings.Cut(p.MediaType, "/")
	if !strings.Contains(p.MediaType, "/") || (p.Kind != PartFile && family != string(p.Kind)) {
		problems = append(problems, fmt.Sprintf("%s: media type %q is not of the %s kind", where, p.MediaType, p.Kind))
	} else if len(support.MediaTypes) > 0 && !slices.ContainsFunc(support.MediaTypes, func(allowed string) bool {
		return allowed == p.MediaType || allowed == family+"/*"
	}) {
		problems = append(problems, fmt.Sprintf("%s: this CLI does not take %s", where, p.MediaType))
	}
	if support.FilesOnDisk && strings.TrimSpace(p.Path) == "" {
		problems = append(problems, where+": this CLI reads attachments from disk, so the part needs a Path")
	}
	return problems
}

// problems returns what s breaks: unknown or repeated part kinds, text
// listed as a kind, malformed media types, a negative cap, and commands that
// are empty, repeated, or keep their slash.
func (s InputSupport) problems() []string {
	var problems []string
	for index, kind := range s.Parts {
		if !kind.valid() || kind == PartText || slices.Index(s.Parts, kind) != index {
			problems = append(problems, fmt.Sprintf("Input.Parts has an unknown, repeated, or text kind %q", kind))
		}
	}
	for _, mediaType := range s.MediaTypes {
		family, subtype, ok := strings.Cut(mediaType, "/")
		if !ok || family == "" || subtype == "" || strings.ContainsAny(mediaType, " \t") {
			problems = append(problems, fmt.Sprintf("Input.MediaTypes entry %q is not a media type", mediaType))
		}
	}
	if s.MaxBytes < 0 {
		problems = append(problems, "Input.MaxBytes cannot be negative")
	}
	for index, command := range s.Commands {
		if command == "" || strings.HasPrefix(command, "/") || strings.ContainsAny(command, " \t") || slices.Index(s.Commands, command) != index {
			problems = append(problems, fmt.Sprintf("Input.Commands entry %q must be a unique name without its slash", command))
		}
	}
	if len(s.Commands) > 0 && !slices.Contains(s.Parts, PartCommand) {
		problems = append(problems, "Input.Commands needs PartCommand in Input.Parts")
	}
	return problems
}

// valid reports whether k is a known part kind.
func (k PartKind) valid() bool {
	switch k {
	case PartText, PartImage, PartAudio, PartVideo, PartFile, PartSkill, PartMention, PartCommand:
		return true
	default:
		return false
	}
}
