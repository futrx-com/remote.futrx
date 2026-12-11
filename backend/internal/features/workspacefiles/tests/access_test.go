package tests

import (
	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/features/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess"
	workspaceaccessservice "github.com/futrx-com/remote.futrx.com/internal/features/workspaceaccess/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles"
	"github.com/futrx-com/remote.futrx.com/internal/features/workspacefiles/service"
)

// TestUploadRequiresFileCapabilityEvenForAuthenticatedAdministrator moved
// from internal/transport with the upload gate. The administrator skips the
// membership check but still needs the files tool in the chat's project.
func TestUploadRequiresFileCapabilityEvenForAuthenticatedAdministrator(t *testing.T) {
	f := newFixture(t)
	f.chats.metas["abcd"] = chatservice.Meta{ID: "abcd", ProjectID: "beef"}
	f.policy.deny[admin.Email] = true
	files := f.service()
	ctx := signedIn(context.Background(), admin)

	allowed, err := files.CanUpload(ctx, admin, "abcd")
	if err != nil || allowed {
		t.Fatalf("denied upload: %v %v", allowed, err)
	}
	checks := f.policy.recorded()
	if len(checks) != 1 || checks[0].Permission != "workspace.files.use" || checks[0].Scope != coreaccess.ProjectScope("beef") {
		t.Fatal(checks)
	}
	if len(f.projects.asked) != 0 {
		t.Fatalf("an administrator's membership was asked: %v", f.projects.asked)
	}
	delete(f.policy.deny, admin.Email)
	if allowed, err = files.CanUpload(ctx, admin, "abcd"); err != nil || !allowed {
		t.Fatalf("allowed upload: %v %v", allowed, err)
	}
}

func TestCanUpload(t *testing.T) {
	lookupFailed := errors.New("chat store offline")
	membershipFailed := errors.New("membership store offline")
	policyFailed := errors.New("policy store offline")
	for _, tc := range []struct {
		name      string
		caller    coreaccess.Caller
		chat      string
		setup     func(f *fixture)
		build     func(f *fixture) *service.Service
		want      bool
		wantErr   error
		wantCheck *coreaccess.Check
	}{
		{name: "member in their project", caller: member, chat: projectChat, want: true,
			wantCheck: &coreaccess.Check{Permission: workspaceaccess.FilesPermission, Scope: coreaccess.ProjectScope(projectID)}},
		{name: "anyone outside a project", caller: outsider, chat: hostChat, want: true,
			wantCheck: &coreaccess.Check{Permission: workspaceaccess.HostFilesPermission, Scope: coreaccess.PlatformScope()}},
		{name: "administrator in any project", caller: admin, chat: projectChat, want: true},
		{name: "not a member", caller: outsider, chat: projectChat},
		{name: "denied the files tool", caller: denied, chat: hostChat},
		{name: "nobody signed in", caller: coreaccess.Caller{}, chat: hostChat},
		{name: "unknown chat", caller: member, chat: "deadbeef", wantErr: chat.ErrNotFound},
		{name: "chat lookup fails", caller: member, chat: hostChat, setup: func(f *fixture) { f.chats.getErr = lookupFailed }, wantErr: lookupFailed},
		{name: "membership lookup fails", caller: member, chat: projectChat, setup: func(f *fixture) { f.projects.err = membershipFailed }, wantErr: membershipFailed},
		{name: "permission check fails", caller: member, chat: hostChat, setup: func(f *fixture) { f.policy.err = policyFailed }, wantErr: policyFailed},
		{name: "without chats", caller: member, chat: hostChat, build: func(f *fixture) *service.Service {
			return service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Projects: f.projects, WorkspaceAccess: workspaceaccessservice.New(f.policy)})
		}},
		{name: "without projects a member is refused", caller: member, chat: projectChat, build: func(f *fixture) *service.Service {
			return service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats, WorkspaceAccess: workspaceaccessservice.New(f.policy)})
		}},
		{name: "without projects an administrator may", caller: admin, chat: projectChat, want: true, build: func(f *fixture) *service.Service {
			return service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats, WorkspaceAccess: workspaceaccessservice.New(f.policy)})
		}},
		{name: "without workspace access", caller: admin, chat: hostChat, build: func(f *fixture) *service.Service {
			return service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats, Projects: f.projects})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			if tc.setup != nil {
				tc.setup(f)
			}
			files := f.service()
			if tc.build != nil {
				files = tc.build(f)
			}
			ctx := context.Background()
			if tc.caller.Email != "" {
				ctx = signedIn(ctx, tc.caller)
			}
			got, err := files.CanUpload(ctx, tc.caller, tc.chat)
			if got != tc.want || !errors.Is(err, tc.wantErr) || (tc.wantErr == nil && err != nil) {
				t.Fatalf("CanUpload = %v, %v; want %v, %v", got, err, tc.want, tc.wantErr)
			}
			if tc.wantCheck != nil {
				checks := f.policy.recorded()
				if len(checks) != 1 || checks[0] != *tc.wantCheck {
					t.Fatalf("checks = %+v, want %+v", checks, *tc.wantCheck)
				}
			}
		})
	}
}

func TestAuthorizeFiles(t *testing.T) {
	f := newFixture(t)
	files := f.service()
	memberCtx := signedIn(context.Background(), member)

	if err := files.AuthorizeFiles(memberCtx, hostChat); err != nil {
		t.Fatalf("host chat: %v", err)
	}
	if err := files.AuthorizeFiles(memberCtx, projectChat); err != nil {
		t.Fatalf("project chat: %v", err)
	}
	checks := f.policy.recorded()
	if len(checks) != 2 ||
		checks[0] != (coreaccess.Check{Permission: workspaceaccess.HostFilesPermission, Scope: coreaccess.PlatformScope()}) ||
		checks[1] != (coreaccess.Check{Permission: workspaceaccess.FilesPermission, Scope: coreaccess.ProjectScope(projectID)}) {
		t.Fatalf("checks = %+v", checks)
	}

	err := files.AuthorizeFiles(signedIn(context.Background(), denied), hostChat)
	if !errors.Is(err, workspacefiles.ErrAccessDenied) || !errors.Is(err, coreaccess.ErrDenied) {
		t.Fatalf("denied: %v", err)
	}
	if err := files.AuthorizeFiles(context.Background(), hostChat); !errors.Is(err, workspacefiles.ErrAccessDenied) || !errors.Is(err, coreaccess.ErrActorRequired) {
		t.Fatalf("no actor: %v", err)
	}
	if err := files.AuthorizeFiles(memberCtx, "deadbeef"); !errors.Is(err, workspacefiles.ErrChatNotFound) || err.Error() != "chat not found" {
		t.Fatalf("unknown chat: %v", err)
	}
	f.chats.getErr = chat.ErrInvalidID
	if err := files.AuthorizeFiles(memberCtx, "zz"); !errors.Is(err, workspacefiles.ErrChatNotFound) || !errors.Is(err, chat.ErrInvalidID) || err.Error() != "invalid chat id" {
		t.Fatalf("invalid chat: %v", err)
	}

	withoutChats := service.New(service.Config{}, f.files, f.uploads, service.Dependencies{WorkspaceAccess: workspaceaccessservice.New(f.policy)})
	if err := withoutChats.AuthorizeFiles(memberCtx, hostChat); !errors.Is(err, workspacefiles.ErrFilesUnavailable) {
		t.Fatalf("without chats: %v", err)
	}
	withoutPolicy := service.New(service.Config{}, f.files, f.uploads, service.Dependencies{Chats: f.chats})
	f.chats.getErr = nil
	if err := withoutPolicy.AuthorizeFiles(memberCtx, hostChat); !errors.Is(err, workspacefiles.ErrAccessDenied) {
		t.Fatalf("without workspace access: %v", err)
	}
}

func TestChatLookup(t *testing.T) {
	f := newFixture(t)
	files := f.service()

	found, err := files.Chat(context.Background(), member, projectChat)
	if err != nil || found != (service.Chat{ID: projectChat, Cwd: f.chats.metas[projectChat].Cwd}) {
		t.Fatalf("member chat = %+v, %v", found, err)
	}
	if found, err := files.Chat(context.Background(), admin, projectChat); err != nil || found.ID != projectChat {
		t.Fatalf("admin chat = %+v, %v", found, err)
	}
	if got := f.access.calledWith(); len(got) != 2 || got[0] != member.Email || got[1] != admin.Email {
		t.Fatalf("lookups = %v", got)
	}

	storeFailed := errors.New("chat store offline")
	for _, tc := range []struct {
		err     error
		kind    error
		message string
	}{
		{coreaccess.ErrDenied, workspacefiles.ErrPermissionDenied, "permission denied"},
		{coreaccess.ErrActorRequired, workspacefiles.ErrPermissionDenied, coreaccess.ErrActorRequired.Error()},
		{chat.ErrInvalidID, workspacefiles.ErrInvalidChat, "invalid chat id"},
		{chat.ErrInvalidSearch, workspacefiles.ErrInvalidChat, chat.ErrInvalidSearch.Error()},
		{chat.ErrInvalidProvider, workspacefiles.ErrInvalidChat, "invalid chat provider"},
		{chat.ErrInvalidRewindTimestamp, workspacefiles.ErrInvalidChat, "invalid rewind timestamp"},
		{chat.ErrNotFound, workspacefiles.ErrChatNotFound, "chat not found"},
		{chat.ErrProjectAccessDenied, workspacefiles.ErrChatForbidden, "not a member of this chat's project"},
		{chat.ErrProjectMembershipRequired, workspacefiles.ErrChatForbidden, "not a member of this project"},
		{storeFailed, storeFailed, "chat store offline"},
	} {
		f.access.err = tc.err
		_, err := files.Chat(context.Background(), member, hostChat)
		if !errors.Is(err, tc.kind) || !errors.Is(err, tc.err) || err.Error() != tc.message {
			t.Fatalf("Chat with %v = %v, want %v %q", tc.err, err, tc.kind, tc.message)
		}
	}
	f.access.err = nil
	if _, err := files.Chat(context.Background(), outsider, projectChat); !errors.Is(err, workspacefiles.ErrChatForbidden) {
		t.Fatalf("outsider: %v", err)
	}
}

func TestRecordUpload(t *testing.T) {
	f := newFixture(t)
	f.service().RecordUpload(signedIn(context.Background(), member), hostChat, "42")
	entries := f.audit.recorded()
	if len(entries) != 1 {
		t.Fatalf("entries = %+v", entries)
	}
	entry := entries[0]
	if entry.Action != coreaudit.ActionWorkspaceFileUpload || entry.Target != (coreaudit.Target{Type: coreaudit.TargetChat, ID: hostChat}) ||
		entry.Meta["bytes"] != "42" || len(entry.Meta) != 1 || !entry.OK || entry.Error != "" {
		t.Fatalf("entry = %+v", entry)
	}

	// Without an audit recorder nothing is recorded and nothing fails.
	service.New(service.Config{}, f.files, f.uploads, service.Dependencies{}).RecordUpload(context.Background(), hostChat, "1")
	service.New(service.Config{}, f.files, f.uploads, service.Dependencies{}, service.WithAudit(nil)).RecordUpload(context.Background(), hostChat, "1")
	if len(f.audit.recorded()) != 1 {
		t.Fatalf("entries = %+v", f.audit.recorded())
	}
}
