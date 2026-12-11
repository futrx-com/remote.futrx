package service

import (
	"context"

	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacehub"
)

// Feed is one caller's view of the workspace: the snapshot they may see when
// they connect, then the live events they may see. For anyone but an
// administrator it remembers which projects the caller can reach, and updates
// that set as project events arrive, so chat events can be checked against
// it. A Feed serves one connection; call Visible from one goroutine.
type Feed struct {
	sub      *Subscription
	projects ProjectReader
	email    string
	filtered bool
	allowed  map[projectservice.ID]struct{}
	snapshot Snapshot
}

// Snapshot is the first message on a socket: every chat and project the
// caller may see.
type Snapshot struct {
	Type     string                `json:"type"`
	Chats    []chatservice.Meta    `json:"chats"`
	Projects []projectservice.Meta `json:"projects"`
}

// Snapshot returns the chats and projects the caller could see when the feed
// opened.
func (f *Feed) Snapshot() Snapshot {
	return f.snapshot
}

// Events returns the channel live events arrive on, unfiltered. Pass each one
// through Visible before sending it. The channel is closed when the feed is
// closed or falls too far behind.
func (f *Feed) Events() <-chan Event {
	return f.sub.Events()
}

// Visible returns ev as the caller may see it, and false when they may not see
// it at all. Administrators see every event. For anyone else:
//
//   - project.upsert passes when the caller is a member, which adds the
//     project to the set they can reach. When they are not, or the check
//     fails, it is dropped, or rewritten as a project.delete if they could
//     reach the project before, so their client removes it.
//   - project.delete always passes and removes the project from the set.
//   - chat.upsert passes for a chat outside any project, or in a project the
//     caller can reach.
//   - chat.delete carries only an id, not its project, so it cannot be
//     checked; it passes, and deleting an unknown chat is harmless on the
//     client. Event types the feed does not know also pass.
func (f *Feed) Visible(ev Event) (Event, bool) {
	if !f.filtered {
		return ev, true
	}
	switch ev.Type {
	case workspacehub.EventProjectUpsert:
		return f.visibleProjectUpsert(ev)
	case workspacehub.EventProjectDelete:
		delete(f.allowed, projectservice.ID(ev.ID))
		return ev, true
	case workspacehub.EventChatUpsert:
		if ev.Chat == nil {
			return Event{}, false
		}
		return ev, f.canSeeChat(*ev.Chat)
	}
	return ev, true
}

// Close ends the subscription and closes the Events channel.
func (f *Feed) Close() {
	f.sub.Close()
}

// admit returns the snapshot of chats and projects the caller may see, and
// for anyone but an administrator remembers the projects in it as the set
// they can reach. Membership is checked with ctx, the connecting request's.
func (f *Feed) admit(ctx context.Context, chats []chatservice.Meta, projects []projectservice.Meta) Snapshot {
	if f.filtered {
		projects = f.memberProjects(ctx, projects)
		f.allowed = make(map[projectservice.ID]struct{}, len(projects))
		for _, project := range projects {
			f.allowed[project.ID] = struct{}{}
		}
		chats = f.visibleChats(chats)
	}
	return Snapshot{Type: workspacehub.MessageSnapshot, Chats: chats, Projects: projects}
}

// memberProjects returns the projects the caller is a member of. A project
// whose check fails is left out.
func (f *Feed) memberProjects(ctx context.Context, in []projectservice.Meta) []projectservice.Meta {
	out := make([]projectservice.Meta, 0, len(in))
	for _, project := range in {
		ok, err := f.projects.HasAccess(ctx, project.ID, f.email)
		if err == nil && ok {
			out = append(out, project)
		}
	}
	return out
}

// visibleChats returns the chats the caller may see.
func (f *Feed) visibleChats(in []chatservice.Meta) []chatservice.Meta {
	out := make([]chatservice.Meta, 0, len(in))
	for _, chat := range in {
		if f.canSeeChat(chat) {
			out = append(out, chat)
		}
	}
	return out
}

// canSeeChat reports whether chat is outside any project, which everyone may
// see, or in a project the caller can reach.
func (f *Feed) canSeeChat(chat chatservice.Meta) bool {
	if chat.ProjectID == "" {
		return true
	}
	_, ok := f.allowed[projectservice.ID(chat.ProjectID)]
	return ok
}

// visibleProjectUpsert checks a live project.upsert against the caller's
// membership. It checks on its own short context, because the connecting
// request's may be long done.
func (f *Feed) visibleProjectUpsert(ev Event) (Event, bool) {
	if ev.Project == nil {
		return Event{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), workspacehub.AccessCheckTimeout)
	defer cancel()
	id := ev.Project.ID
	ok, err := f.projects.HasAccess(ctx, id, f.email)
	if err == nil && ok {
		f.allowed[id] = struct{}{}
		return ev, true
	}
	if _, had := f.allowed[id]; had {
		delete(f.allowed, id)
		return Event{Type: workspacehub.EventProjectDelete, ID: string(id)}, true
	}
	return Event{}, false
}
