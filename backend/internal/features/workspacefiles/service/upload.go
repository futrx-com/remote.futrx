package service

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
)

// Upload is a finished upload: its ID in the upload folder, how many bytes
// arrived, and the metadata the client sent with it, which names the chat
// (workspacefiles.UploadMetadataChatID) and the file
// (workspacefiles.UploadMetadataFilename).
type Upload struct {
	ID       string
	Size     int64
	Metadata map[string]string
}

// ParseUploadMaxBytes reads the upload cap from the UPLOAD_MAX_BYTES value
// raw. It reads the leading integer as fmt.Sscan does, so "10GB" is 10 bytes;
// anything that does not start with a positive integer returns 0, which
// keeps the default.
func ParseUploadMaxBytes(raw string) int64 {
	var parsed int64
	if _, err := fmt.Sscan(raw, &parsed); err != nil || parsed <= 0 {
		return 0
	}
	return parsed
}

// destination returns the chat the upload goes to and the name it is saved
// under: the base name of the file the client sent, which must be a plain
// name.
func (u Upload) destination() (string, string, error) {
	chatID := strings.TrimSpace(u.Metadata[workspacefiles.UploadMetadataChatID])
	if chatID == "" {
		return "", "", workspacefiles.ErrUploadChatRequired
	}
	filename := strings.TrimSpace(u.Metadata[workspacefiles.UploadMetadataFilename])
	if filename == "" {
		return "", "", workspacefiles.ErrUploadFilenameRequired
	}
	base := filepath.Base(filename)
	if base == "" || base == "." || base == ".." || strings.ContainsAny(base, "/\\") {
		return "", "", fmt.Errorf("%w: %q", workspacefiles.ErrInvalidFilename, filename)
	}
	return chatID, base, nil
}
