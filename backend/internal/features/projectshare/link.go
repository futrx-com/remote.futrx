package projectshare

import "github.com/futrx-com/remote.futrx.com/internal/features/project"

// ID identifies one share link inside a project.
type ID string

// Metadata is the management view of an active share link. It intentionally
// excludes the token digest and revocation state kept by the repository.
type Metadata struct {
	ID        ID
	Port      int
	Label     string
	CreatedBy string
	CreatedAt int64
	ExpiresAt int64
}

// ProjectID identifies a project in the project directory and share store.
type ProjectID = project.ID
