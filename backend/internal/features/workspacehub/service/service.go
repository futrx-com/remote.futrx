// Package service is the workspacehub feature's business logic: the hub that
// fans chat and project changes out as they are stored, and each caller's
// view of them, which starts with a snapshot of the chats and projects the
// caller may see and continues with the live events they may see.
//
// The feature's constants are in the workspacehub package one folder up.
// Code outside the feature imports this package as workspacehubservice.
package service

import (
	"context"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
)

// Service opens callers' views of the workspace. Writers publish to its Hub;
// the socket opens one Feed per connection.
type Service struct {
	hub      *Hub
	chats    ChatLister
	projects ProjectReader
}

// ChatLister lists every chat for the snapshot. The chat service implements
// it, marking which chats are running.
type ChatLister interface {
	List(ctx context.Context) ([]chatservice.Meta, error)
}

// ProjectReader lists every project for the snapshot and says whether a user
// is a member of one. The project service implements it.
type ProjectReader interface {
	List(ctx context.Context) ([]projectservice.Meta, error)
	HasAccess(ctx context.Context, id projectservice.ID, email string) (bool, error)
}

// New returns a Service whose feeds follow hub and read their snapshot from
// chats and projects.
func New(hub *Hub, chats ChatLister, projects ProjectReader) *Service {
	return &Service{hub: hub, chats: chats, projects: projects}
}

// Open subscribes caller to the hub, then reads the snapshot, so no change
// stored in between is missed. Administrators see every chat and project.
// Anyone else sees the projects they are a member of, the chats in those
// projects, and chats outside any project. Close the Feed when done.
func (s *Service) Open(ctx context.Context, caller coreaccess.Caller) (*Feed, error) {
	sub := s.hub.Subscribe()
	chats, err := s.chats.List(ctx)
	if err != nil {
		sub.Close()
		return nil, err
	}
	projects, err := s.projects.List(ctx)
	if err != nil {
		sub.Close()
		return nil, err
	}
	feed := &Feed{
		sub:      sub,
		projects: s.projects,
		email:    caller.Email,
		filtered: !caller.IsAdmin,
	}
	feed.snapshot = feed.admit(ctx, chats, projects)
	return feed, nil
}
