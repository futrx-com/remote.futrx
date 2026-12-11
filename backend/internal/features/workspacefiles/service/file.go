package service

import (
	"io"
	"time"
)

// File is an opened workspace file. The caller reads it through Content and
// must Close it.
type File struct {
	// Name is the file's base name, as a download or inline view names it.
	Name string
	// ModTime is when the file was last modified.
	ModTime time.Time
	content io.ReadSeekCloser
}

// Content returns the file's content, which can seek for range requests.
func (f *File) Content() io.ReadSeeker {
	return f.content
}

// Close closes the file.
func (f *File) Close() error {
	return f.content.Close()
}
