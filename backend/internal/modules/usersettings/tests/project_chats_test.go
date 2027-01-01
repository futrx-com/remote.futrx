package tests

import (
	"context"
	"errors"
	"testing"

	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessmodule "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/project"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usersettings"
	"github.com/futrx-com/remote.futrx.com/internal/modules/usersettings/service"
)

// projectList is a service.ProjectDirectory holding these projects, or
// failing with err.
type projectList struct {
	ids []project.ID
	err error
}

func (p *projectList) List(context.Context) ([]project.Meta, error) {
	metas := make([]project.Meta, 0, len(p.ids))
	for _, id := range p.ids {
		metas = append(metas, project.Meta{ID: id})
	}
	return metas, p.err
}

// choose saves provider as the agent of project id.
func choose(t *testing.T, svc *service.Service, id project.ID, provider harnessservice.ProviderID) usersettings.Settings {
	t.Helper()
	settings, err := svc.Update(context.Background(), "sub:user", service.UpdateInput{
		ProjectChats: map[project.ID]usersettings.ChatUpdate{id: {Provider: &provider}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestEachProjectRemembersItsOwnAgent(t *testing.T) {
	svc := service.New(&memoryRepo{}, everyProvider{})
	choose(t, svc, "aaaa", harnessservice.ProviderClaude)
	settings := choose(t, svc, "bbbb", harnessservice.ProviderKimi)

	if got := settings.ProjectChats["aaaa"].Provider; got != harnessservice.ProviderClaude {
		t.Errorf("first project starts with %q after the second changed", got)
	}
	if got := settings.ProjectChats["bbbb"].Provider; got != harnessservice.ProviderKimi {
		t.Errorf("second project starts with %q", got)
	}
	if got := settings.ProjectChat.Provider; got != harnessservice.ProviderKimi {
		t.Errorf("a new project starts with %q, want the latest choice", got)
	}
	if got := settings.Chat.Provider; got != harnessservice.ProviderCodex {
		t.Errorf("host chats start with %q", got)
	}
}

func TestAPartialProjectChangeStartsFromTheFallback(t *testing.T) {
	svc := service.New(&memoryRepo{}, everyProvider{})
	choose(t, svc, "aaaa", harnessservice.ProviderClaude)
	effort := usersettings.ReasoningEffort("high")
	settings, err := svc.Update(context.Background(), "sub:user", service.UpdateInput{
		ProjectChats: map[project.ID]usersettings.ChatUpdate{"bbbb": {ReasoningEffort: &effort}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := settings.ProjectChats["bbbb"]
	if got.Provider != harnessservice.ProviderClaude || got.ReasoningEffort != effort {
		t.Errorf("project chat = %+v", got)
	}
	if settings.ProjectChats["aaaa"].ReasoningEffort != "" {
		t.Errorf("the other project changed: %+v", settings.ProjectChats["aaaa"])
	}
}

func TestInvalidProjectChangesAreRefusedWhole(t *testing.T) {
	repo := &memoryRepo{}
	svc := service.New(repo, scopedTestProviderCatalog{
		"codex": {harnessmodule.ScopeHost: true, harnessmodule.ScopeProject: true},
		"kimi":  {harnessmodule.ScopeHost: true},
	})
	codex, kimi := harnessservice.ProviderCodex, harnessservice.ProviderKimi
	for name, tc := range map[string]struct {
		update map[project.ID]usersettings.ChatUpdate
		want   error
	}{
		"bad ID":         {map[project.ID]usersettings.ChatUpdate{"../x": {Provider: &codex}}, usersettings.ErrInvalidProject},
		"wrong provider": {map[project.ID]usersettings.ChatUpdate{"aaaa": {Provider: &codex}, "bbbb": {Provider: &kimi}}, usersettings.ErrInvalidChatProvider},
	} {
		_, err := svc.Update(context.Background(), "sub:user", service.UpdateInput{ProjectChats: tc.update})
		if !errors.Is(err, tc.want) {
			t.Errorf("%s: error = %v, want %v", name, err, tc.want)
		}
	}
	if repo.saved {
		t.Error("a refused change was saved")
	}
}

func TestDeletedProjectsAreForgotten(t *testing.T) {
	projects := &projectList{ids: []project.ID{"aaaa", "bbbb"}}
	svc := service.New(&memoryRepo{}, everyProvider{}, service.WithProjects(projects))
	choose(t, svc, "aaaa", harnessservice.ProviderClaude)

	projects.ids, projects.err = nil, errors.New("disk")
	if settings := choose(t, svc, "bbbb", harnessservice.ProviderKimi); len(settings.ProjectChats) != 2 {
		t.Errorf("a failed listing lost choices: %+v", settings.ProjectChats)
	}
	projects.ids, projects.err = []project.ID{"bbbb"}, nil
	settings := choose(t, svc, "bbbb", harnessservice.ProviderClaude)
	if _, kept := settings.ProjectChats["aaaa"]; kept || len(settings.ProjectChats) != 1 {
		t.Errorf("project chats = %+v, want only bbbb", settings.ProjectChats)
	}
}

func TestAnUninstalledProjectAgentFallsBackToTheUsersDefault(t *testing.T) {
	stored := service.DefaultSettings()
	stored.ProjectChats = map[project.ID]usersettings.Chat{"aaaa": {Provider: "gone", AccountID: "old", Model: "m"}}
	svc := service.New(&memoryRepo{settings: stored, exists: true}, scopedTestProviderCatalog{
		"codex": {harnessmodule.ScopeHost: true, harnessmodule.ScopeProject: true},
	})
	settings, err := svc.Get(context.Background(), "sub:user")
	if err != nil {
		t.Fatal(err)
	}
	if got := settings.ProjectChats["aaaa"]; got.Provider != harnessservice.ProviderCodex || got.AccountID != "" {
		t.Errorf("repaired chat = %+v", got)
	}
}
