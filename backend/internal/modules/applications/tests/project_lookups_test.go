package tests

import (
	"context"
	"errors"
	"reflect"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications"
	"github.com/futrx-com/remote.futrx.com/internal/modules/applications/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

type lookupSource struct {
	svcRuntimeAccess
	rosterErr, chatErr error
}

func (s *lookupSource) ListAccess(ctx context.Context, id project.ID) ([]string, error) {
	actor, ok := coreaccess.ActorFromContext(ctx)
	if !ok || id != "project" {
		return nil, errors.New("wrong scope")
	}
	return []string{actor.Email}, s.rosterErr
}
func (s *lookupSource) List(context.Context) ([]chat.Meta, error) {
	return []chat.Meta{{ID: "a", ProjectID: "project", Title: "Alpha", AccountID: "private"}, {ID: "b", ProjectID: "second"}, {ID: "c"}}, s.chatErr
}
func (s *lookupSource) Get(ctx context.Context, id chat.ID) (chat.Meta, error) {
	rows, err := s.List(ctx)
	if err != nil {
		return chat.Meta{}, err
	}
	for _, row := range rows {
		if row.ID == id {
			return row, nil
		}
	}
	return chat.Meta{}, chat.ErrNotFound
}

func TestProjectLookups(t *testing.T) {
	caller := svcAnyCaller()
	ctx := permUser(caller.Email)
	source := &lookupSource{svcRuntimeAccess: svcRuntimeAccess{registered: true, member: true}}
	app := svcBackendApplication(nil)
	app.Backend.ProjectDirectory = true
	instance := svcRunningInstance()
	instance.Scope, instance.ProjectID = applications.ScopeProject, "project"
	store := &svcFakeStore{global: []applications.Instance{instance}}
	host := &svcRecordingHost{}
	s := service.New(&svcSingleRegistry{application: app}, store, nil, nil, nil, service.WithBackendHost(host), service.WithProjectLookups(source, source, source))
	defer s.Close()
	call := func(ctx context.Context, query map[string][]string, want *api.ProjectDirectory, wantErr error) {
		t.Helper()
		before := len(host.requests)
		_, err := s.CallBackend(ctx, instance.ID, api.Request{Path: "link", Query: query, Project: &api.ProjectDirectory{Members: []string{"forged"}}}, caller)
		if !errors.Is(err, wantErr) {
			t.Fatalf("query %v: got %v, want %v", query, err, wantErr)
		}
		if wantErr != nil {
			if len(host.requests) != before {
				t.Fatal("forwarded denied request")
			}
			return
		}
		if got := host.requests[before].Project; !reflect.DeepEqual(got, want) {
			t.Fatalf("project = %+v, want %+v", got, want)
		}
	}
	query := map[string][]string{"remoteChats": {"list"}, "remoteMembers": {"list"}, "projectId": {"second"}}
	chats := []api.ProjectChat{{ID: "a", Title: "Alpha"}}
	call(ctx, nil, nil, nil)
	call(ctx, query, &api.ProjectDirectory{Chats: chats, Members: []string{caller.Email}}, nil)
	call(ctx, map[string][]string{"remoteChats": {"a"}}, &api.ProjectDirectory{Chats: chats}, nil)
	for _, id := range []string{"b", "c", "missing"} {
		call(ctx, map[string][]string{"remoteChats": {id}}, &api.ProjectDirectory{}, nil)
	}
	call(ctx, map[string][]string{"remoteChats": {"a", "b"}}, nil, applications.ErrAccessInvalid)
	call(ctx, map[string][]string{"remoteMembers": {"other"}}, nil, applications.ErrAccessInvalid)
	call(permUser("other@example.test"), query, nil, applications.ErrAccessDenied)
	source.rosterErr = coreaccess.ErrDenied
	call(ctx, query, nil, applications.ErrAccessDenied)
	source.rosterErr = nil
	source.chatErr = errors.New("offline")
	call(ctx, query, nil, applications.ErrProjectAccessUnavailable)
	source.chatErr = nil
	source.member = false
	call(ctx, query, nil, applications.ErrAccessDenied)
	source.admin = true
	call(ctx, query, &api.ProjectDirectory{Chats: chats, Members: []string{caller.Email}}, nil)
	source.registered = false
	call(ctx, query, nil, applications.ErrAccessDenied)
	source.registered = true
	store.global[0].Scope = applications.ScopeGlobal
	call(ctx, query, nil, applications.ErrAccessDenied)
	app.Backend.ProjectDirectory = false
	call(ctx, query, nil, nil)
	store.global[0].Status = applications.StatusStopped
	call(ctx, query, nil, applications.ErrNotRunning)
}
