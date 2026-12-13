// Package service is the workspace files feature's business logic: opening a
// file or a media file from a chat's workspace without letting a path leave
// it, the files gate that guards those routes, who may start an upload into a
// chat, and moving a finished upload into the chat's uploads folder.
//
// It reads no disk itself: the FileStore and UploadStore the wiring passes in
// do. The feature's constants and errors are in the workspacefiles package one
// folder up. Code outside the feature imports this package as
// workspacefilesservice.
package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"path"
	"path/filepath"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/storage"
)

// Service opens workspace files for a chat, decides the files gate and who
// may upload, and finishes uploads.
type Service struct {
	config   Config
	files    FileStore
	uploads  UploadStore
	chats    Chats
	access   ChatAccess
	projects Projects
	tools    WorkspaceAccess
	audit    coreaudit.Recorder
}

// Config holds the feature's settings.
type Config struct {
	// UploadMaxBytes caps one upload. Zero or below means
	// workspacefiles.DefaultUploadMaxBytes; ParseUploadMaxBytes reads it from
	// the environment's value.
	UploadMaxBytes int64
}

// FileStore is the filesystem boundary for reading workspace files. OpenFile
// takes the workspace root and a slash path relative to it, and must keep the
// open inside the root, including through symlinks, and refuse anything but a
// regular file. It returns the content, the file's name, and when it was last
// modified.
type FileStore interface {
	OpenFile(root, relative string) (io.ReadSeekCloser, string, time.Time, error)
}

// UploadStore keeps unfinished uploads in Dir, where tus writes their chunks
// and sidecars named after the upload ID. Move puts a finished upload into a
// chat's uploads folder as name and returns where it landed; Discard removes
// what an upload left in Dir.
type UploadStore interface {
	Dir() string
	Move(id, dir, name string) (string, error)
	Write(dir, name string, data []byte) (string, error)
	Discard(id string)
}

// Chats looks chats up by ID and resolves the folder uploads into a chat
// land in. *servicechat.Service implements it.
type Chats interface {
	Get(ctx context.Context, id chat.ID) (chat.Meta, error)
	UploadTarget(ctx context.Context, id chat.ID) (string, error)
}

// ChatAccess returns a chat the caller may see: administrators see every
// chat, and anyone else the chats outside a project and those in projects
// they are a member of. *servicechat.AccessService implements it.
type ChatAccess interface {
	Get(ctx context.Context, id chat.ID, email string, isAdmin bool) (chat.Meta, error)
}

// Projects answers project membership. *projectservice.Service implements it.
type Projects interface {
	HasAccess(ctx context.Context, id project.ID, email string) (bool, error)
}

// WorkspaceAccess decides whether the actor in the context may use a
// workspace tool in a project, or in chats outside any project when the
// project ID is empty. *workspaceaccessservice.Service implements it.
type WorkspaceAccess interface {
	RequireTool(ctx context.Context, name, projectID string) error
}

// Dependencies are the other services the feature asks. Without Chats the
// files gate answers ErrFilesUnavailable and nobody may upload; without
// Projects a non-administrator may upload only into chats outside a project;
// without WorkspaceAccess the files tool is denied to everyone.
type Dependencies struct {
	Chats           Chats
	ChatAccess      ChatAccess
	Projects        Projects
	WorkspaceAccess WorkspaceAccess
}

// Option configures an optional collaborator.
type Option func(*Service)

// Open returns a Service over the host's workspace files that keeps
// unfinished uploads under dataDir. The wiring calls it; tests use New.
func Open(dataDir string, config Config, deps Dependencies, options ...Option) (*Service, error) {
	uploads, err := storage.NewUploads(dataDir)
	if err != nil {
		return nil, err
	}
	return New(config, storage.New(), uploads, deps, options...), nil
}

// New returns a Service that reads workspace files through files and keeps
// unfinished uploads in uploads.
func New(config Config, files FileStore, uploads UploadStore, deps Dependencies, options ...Option) *Service {
	service := &Service{
		config:   config,
		files:    files,
		uploads:  uploads,
		chats:    deps.Chats,
		access:   deps.ChatAccess,
		projects: deps.Projects,
		tools:    deps.WorkspaceAccess,
		audit:    coreaudit.Nop{},
	}
	for _, option := range options {
		option(service)
	}
	return service
}

// WithAudit records every upload that passes the upload gate.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// OpenFile opens the file at relativePath in the workspace of a chat working
// in cwd, for download. ".." in the path cannot climb above the workspace
// root. It returns ErrInvalidPath when cwd is not absolute or the path names
// the root itself, and ErrFileNotFound when the file does not exist, is not a
// regular file, or is outside the workspace.
func (s *Service) OpenFile(cwd, relativePath string) (*File, error) {
	root := WorkspaceRoot(cwd)
	if root == "" {
		return nil, workspacefiles.ErrInvalidPath
	}
	rel := cleanRelative(relativePath)
	if rel == "" {
		return nil, workspacefiles.ErrInvalidPath
	}
	content, _, modTime, err := s.files.OpenFile(root, rel)
	if err != nil {
		return nil, workspacefiles.ErrFileNotFound
	}
	return &File{Name: path.Base(rel), ModTime: modTime, content: content}, nil
}

// OpenMedia opens the image, video, audio, or PDF file rawPath names for a
// chat working in cwd, to show inline. rawPath is a container path under
// /workspace or a host path inside the workspace, and may end in a line
// reference. Resolution errors are the ones ResolveFile returns; a file of
// another type is ErrUnsupportedMedia, and one that cannot be opened is
// ErrFileNotFound.
func (s *Service) OpenMedia(cwd, rawPath string) (Media, error) {
	target, err := ResolveFile(rawPath, cwd)
	if err != nil {
		return Media{}, err
	}
	contentType, supported := mediaType(target.FilePath)
	if !supported {
		return Media{}, workspacefiles.ErrUnsupportedMedia
	}
	relative, err := filepath.Rel(target.WorkspaceRoot, target.FilePath)
	if err != nil {
		return Media{}, workspacefiles.ErrFileNotFound
	}
	content, _, modTime, err := s.files.OpenFile(target.WorkspaceRoot, filepath.ToSlash(relative))
	if err != nil {
		return Media{}, workspacefiles.ErrFileNotFound
	}
	return Media{
		File: &File{
			Name:    filepath.Base(target.FilePath),
			ModTime: modTime,
			content: content,
		},
		ContentType: contentType,
	}, nil
}

// AuthorizeFiles is the files gate: it returns nil when the actor in ctx may
// use the workspace files tool in the project of chat chatID. It runs before
// the caller is read or anything else is looked at. Without Chats it returns
// ErrFilesUnavailable; a chat that cannot be looked up is ErrChatNotFound,
// and a refused check wraps ErrAccessDenied.
func (s *Service) AuthorizeFiles(ctx context.Context, chatID string) error {
	if s.chats == nil {
		return workspacefiles.ErrFilesUnavailable
	}
	meta, err := s.chats.Get(ctx, chat.ID(chatID))
	if err != nil {
		return chatLookupError{kind: workspacefiles.ErrChatNotFound, cause: err}
	}
	if err := s.requireFiles(ctx, string(meta.ProjectID)); err != nil {
		return fmt.Errorf("%w: %w", workspacefiles.ErrAccessDenied, err)
	}
	return nil
}

// Chat returns chat id if caller may see it. Failures keep the chat service's
// message and are classified as ErrPermissionDenied, ErrInvalidChat,
// ErrChatNotFound, or ErrChatForbidden; any other error is returned as it is.
func (s *Service) Chat(ctx context.Context, caller Caller, id string) (Chat, error) {
	meta, err := s.access.Get(ctx, chat.ID(id), caller.Email, caller.IsAdmin)
	if err != nil {
		return Chat{}, classifyChatError(err)
	}
	return Chat{ID: string(meta.ID), Cwd: meta.Cwd}, nil
}

// CanUpload reports whether caller may start an upload into chat chatID: a
// signed-in caller who can see the chat's project (administrators can see
// every project) and may use the workspace files tool there. A refused
// permission check is false with no error; a chat or membership lookup that
// fails returns its error.
func (s *Service) CanUpload(ctx context.Context, caller Caller, chatID string) (bool, error) {
	if caller.Email == "" || s.chats == nil {
		return false, nil
	}
	meta, err := s.chats.Get(ctx, chat.ID(chatID))
	if err != nil {
		return false, err
	}
	if !caller.IsAdmin && meta.ProjectID != "" {
		allowed, err := s.hasProjectAccess(ctx, project.ID(meta.ProjectID), caller.Email)
		if err != nil || !allowed {
			return false, err
		}
	}
	err = s.requireFiles(ctx, string(meta.ProjectID))
	if errors.Is(err, coreaccess.ErrDenied) || errors.Is(err, coreaccess.ErrActorRequired) {
		return false, nil
	}
	return err == nil, err
}

// RecordUpload audits the start of an upload of bytes (the Upload-Length the
// client declared) into chat chatID. Uploads finish later with no request to
// attribute them to, so the start is the audited moment.
func (s *Service) RecordUpload(ctx context.Context, chatID, bytes string) {
	s.audit.Record(ctx, coreaudit.Result(
		coreaudit.ActionWorkspaceFileUpload,
		coreaudit.Target{Type: coreaudit.TargetChat, ID: chatID},
		coreaudit.Meta{"bytes": bytes},
		nil,
	))
}

// CompleteUpload moves a finished upload into its chat's uploads folder.
// When that fails it logs why and discards the upload: a finished upload
// cannot be resumed, so nothing else would ever remove it.
func (s *Service) CompleteUpload(ctx context.Context, upload Upload) {
	dest, err := s.finishUpload(ctx, upload)
	if err != nil {
		log.Printf("upload[%s] finalize: %v", upload.ID, err)
		s.uploads.Discard(upload.ID)
		return
	}
	log.Printf("upload[%s] %d B -> %s", upload.ID, upload.Size, dest)
}

// SaveChatFile puts data into the chat id's uploads folder as name, keeping
// a file already there, and returns the path the chat's agent opens it at:
// under the project workspace as the container mounts it, or the host path
// for a chat outside a project.
func (s *Service) SaveChatFile(ctx context.Context, id, name string, data []byte) (string, error) {
	meta, err := s.chats.Get(ctx, chat.ID(id))
	if err != nil {
		return "", err
	}
	dir, err := s.chats.UploadTarget(ctx, chat.ID(id))
	if err != nil {
		return "", err
	}
	saved, err := s.uploads.Write(dir, name, data)
	if err != nil {
		return "", err
	}
	if meta.ProjectID != "" {
		return path.Join(harnessservice.ProjectWorkspacePath, filepath.Base(dir), name), nil
	}
	return saved, nil
}

// UploadDir is the folder unfinished uploads are kept in.
func (s *Service) UploadDir() string {
	return s.uploads.Dir()
}

// UploadMaxBytes is the largest upload accepted.
func (s *Service) UploadMaxBytes() int64 {
	if s.config.UploadMaxBytes > 0 {
		return s.config.UploadMaxBytes
	}
	return workspacefiles.DefaultUploadMaxBytes
}

// finishUpload checks the upload's metadata, resolves its chat's uploads
// folder, and moves the upload there.
func (s *Service) finishUpload(ctx context.Context, upload Upload) (string, error) {
	chatID, name, err := upload.destination()
	if err != nil {
		return "", err
	}
	target, err := s.chats.UploadTarget(ctx, chat.ID(chatID))
	if err != nil {
		return "", fmt.Errorf("resolve chat %s upload dir: %w", chatID, err)
	}
	return s.uploads.Move(upload.ID, target, name)
}

// hasProjectAccess reports whether email is a member of project id. Without
// Projects nobody is.
func (s *Service) hasProjectAccess(ctx context.Context, id project.ID, email string) (bool, error) {
	if s.projects == nil {
		return false, nil
	}
	return s.projects.HasAccess(ctx, id, email)
}

// requireFiles checks the workspace files tool in projectID, or in chats
// outside any project when it is empty. Without WorkspaceAccess it is denied.
func (s *Service) requireFiles(ctx context.Context, projectID string) error {
	if s.tools == nil {
		return coreaccess.ErrDenied
	}
	return s.tools.RequireTool(ctx, workspaceaccess.Files, projectID)
}
