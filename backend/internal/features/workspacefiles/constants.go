// Package workspacefiles holds the constants and errors of the workspace
// files feature: reading a chat's workspace files and media, and resumable
// uploads into a chat's workspace. Every layer of the feature imports it.
package workspacefiles

// Routes. The chat routes take the chat ID from the ChatIDWildcard segment.
// The files gate guards FilesRoute and everything under FilesTreeRoute, but
// only FilesDownloadRoute serves anything there; every other path answers
// "not found" once the gate and the chat lookup pass.
const (
	ChatIDWildcard     = "id"
	MediaOpenRoute     = "/api/chats/{id}/media-open"
	FilesRoute         = "/api/chats/{id}/files"
	FilesTreeRoute     = "/api/chats/{id}/files/"
	FilesDownloadRoute = "/api/chats/{id}/files/download"
	// UploadsRoute is the tus collection; an upload's URL is UploadsBasePath
	// followed by its ID.
	UploadsRoute    = "/api/uploads"
	UploadsBasePath = "/api/uploads/"
)

// PathQuery is the query parameter that names the file to open or download.
const PathQuery = "path"

// MediaContentSecurityPolicy is sent with every inline media response, so an
// opened SVG or PDF cannot run script or load anything but itself.
const MediaContentSecurityPolicy = "default-src 'none'; img-src 'self' data: blob:; media-src 'self' data: blob:; style-src 'unsafe-inline'"

// Container workspace paths. A chat names files inside its container as
// ContainerWorkspace/...; on the host the workspace is the folder named
// WorkspaceDirName under the project.
const (
	ContainerWorkspace = "/workspace"
	WorkspaceDirName   = "workspace"
)

// Upload metadata keys the client sends in tus Upload-Metadata.
const (
	UploadMetadataChatID   = "chatId"
	UploadMetadataFilename = "filename"
)

// Upload limits and storage.
const (
	// DefaultUploadMaxBytes caps one upload when UploadMaxBytesEnv is unset
	// or not a positive number: 10 GiB.
	DefaultUploadMaxBytes = 10 << 30
	// UploadMaxBytesEnv names the environment variable the wiring reads the
	// upload cap from.
	UploadMaxBytesEnv = "UPLOAD_MAX_BYTES"
	// ChunkDir is where unfinished uploads live, relative to the data
	// directory. It is not /tmp, which is tmpfs on the host and would hold
	// multi-gigabyte uploads in memory.
	ChunkDir = "uploads/tmp"
	// InfoSuffix names the sidecar tus keeps next to each upload's chunks.
	InfoSuffix = ".info"
	// UploadsGitignore is written into a chat's uploads folder so its files
	// never show up in the workspace repository; "*" also ignores itself.
	UploadsGitignore = "*\n"
	// ContainerRootUID mirrors the LXD unprivileged idmap, so finished
	// uploads belong to root inside the container.
	ContainerRootUID = 1000000
)

// File modes of the chunk folder, a chat's uploads folder, and a finished
// upload.
const (
	ChunkDirMode   = 0o700
	UploadDirMode  = 0o755
	UploadFileMode = 0o644
)
