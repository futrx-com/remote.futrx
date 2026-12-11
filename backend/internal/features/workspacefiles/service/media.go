package service

import (
	"path/filepath"
	"strings"
)

// Media is an opened workspace file a browser can show inline, and its
// content type.
type Media struct {
	File        *File
	ContentType string
}

// mediaType returns the content type of the image, video, audio, or PDF file
// at p, judged by its extension in any case, and false for every other file.
func mediaType(p string) (string, bool) {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".aac":
		return "audio/aac", true
	case ".avif":
		return "image/avif", true
	case ".bmp":
		return "image/bmp", true
	case ".flac":
		return "audio/flac", true
	case ".gif":
		return "image/gif", true
	case ".ico":
		return "image/x-icon", true
	case ".jpeg", ".jpg":
		return "image/jpeg", true
	case ".m4a":
		return "audio/mp4", true
	case ".m4v", ".mp4":
		return "video/mp4", true
	case ".mov":
		return "video/quicktime", true
	case ".mp3":
		return "audio/mpeg", true
	case ".oga", ".ogg":
		return "audio/ogg", true
	case ".ogv":
		return "video/ogg", true
	case ".opus":
		return "audio/opus", true
	case ".pdf":
		return "application/pdf", true
	case ".png":
		return "image/png", true
	case ".svg":
		return "image/svg+xml", true
	case ".tif", ".tiff":
		return "image/tiff", true
	case ".wav":
		return "audio/wav", true
	case ".webm":
		return "video/webm", true
	case ".webp":
		return "image/webp", true
	}
	return "", false
}
