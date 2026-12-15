package access

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"testing"
)

const (
	appProjectUse  = Key("app.notes.project-use")
	appExport      = Key("app.notes.export")
	appPlatformUse = Key("app.notes.platform-use")
	appGone        = Key("app.removed.project-use")
)

func appDefinition(key Key, scopes ...ScopeKind) Definition {
	if len(scopes) == 0 {
		scopes = []ScopeKind{ScopeProject}
	}
	return Definition{Key: key, Description: "Application permission.", Scopes: scopes}
}

func keysOf(definitions []Definition) []Key {
	keys := make([]Key, 0, len(definitions))
	for _, definition := range definitions {
		keys = append(keys, definition.Key)
	}
	return keys
}

func TestNewRegistryRejectsReservedApplicationNamespace(t *testing.T) {
	_, err := NewRegistry([]Definition{validDefinition("app.notes.project-use")}, ManagementDefinitions())
	requireError(t, err, ErrInvalidDefinition)
}

func TestReplaceApplicationDefinitionsOverlaysAndClears(t *testing.T) {
	registry := testRegistry()
	codeOwned := keysOf(registry.Definitions())

	if err := registry.ReplaceApplicationDefinitions([]Definition{
		appDefinition(appProjectUse), appDefinition(appPlatformUse, ScopePlatform), appDefinition(appExport),
	}); err != nil {
		t.Fatal(err)
	}
	got := keysOf(registry.Definitions())
	if !slices.IsSorted(got) || len(got) != len(codeOwned)+3 {
		t.Fatalf("Definitions() keys = %v, want sorted code-owned plus 3", got)
	}
	definition, ok := registry.Lookup(appProjectUse)
	if !ok || definition.Baseline != BaselineNone || definition.Delegable {
		t.Fatalf("Lookup(%s) = %#v, %v", appProjectUse, definition, ok)
	}
	definition.Scopes[0] = ScopePlatform
	if again, _ := registry.Lookup(appProjectUse); again.Scopes[0] != ScopeProject {
		t.Fatal("Lookup returned an aliased scopes slice")
	}
	if _, err := registry.resolve(Check{Permission: appPlatformUse, Scope: PlatformScope()}); err != nil {
		t.Fatalf("resolve overlay key: %v", err)
	}

	// Replacing swaps the whole overlay rather than merging.
	if err := registry.ReplaceApplicationDefinitions([]Definition{appDefinition(appExport)}); err != nil {
		t.Fatal(err)
	}
	if _, ok := registry.Lookup(appProjectUse); ok {
		t.Fatal("previous overlay key survived a replace")
	}
	if _, ok := registry.Lookup(appExport); !ok {
		t.Fatal("new overlay key missing")
	}

	if err := registry.ReplaceApplicationDefinitions(nil); err != nil {
		t.Fatal(err)
	}
	if got := keysOf(registry.Definitions()); !slices.Equal(got, codeOwned) {
		t.Fatalf("after clear keys = %v, want %v", got, codeOwned)
	}
}

func TestReplaceApplicationDefinitionsRejectsInvalidAndChangesNothing(t *testing.T) {
	registry := testRegistry()
	if err := registry.ReplaceApplicationDefinitions([]Definition{appDefinition(appProjectUse)}); err != nil {
		t.Fatal(err)
	}
	mutate := func(edit func(*Definition)) Definition {
		definition := appDefinition(appExport)
		edit(&definition)
		return definition
	}
	tests := []struct {
		name string
		defs []Definition
	}{
		{"code-owned namespace", []Definition{validDefinition("projects.lifecycle.manage")}},
		{"existing code-owned key", []Definition{appDefinition(permLifecycle)}},
		{"delegable", []Definition{mutate(func(d *Definition) { d.Delegable = true })}},
		{"provider scope", []Definition{mutate(func(d *Definition) { d.Scopes = []ScopeKind{ScopeProviderAccount} })}},
		{"invalid definition", []Definition{mutate(func(d *Definition) { d.Description = "" })}},
		{"duplicate", []Definition{appDefinition(appExport), appDefinition(appExport)}},
		{"valid then invalid", []Definition{appDefinition(appExport), validDefinition("projects.x.y")}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			requireError(t, registry.ReplaceApplicationDefinitions(test.defs), ErrInvalidDefinition)
			if _, ok := registry.Lookup(appProjectUse); !ok {
				t.Fatal("a rejected replace changed the overlay")
			}
			if _, ok := registry.Lookup(appExport); ok {
				t.Fatal("a rejected replace partially applied")
			}
		})
	}
}

func TestRegistryOverlayIsSafeForConcurrentReaders(t *testing.T) {
	registry := testRegistry()
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				definitions := registry.Definitions()
				if !slices.IsSorted(keysOf(definitions)) {
					t.Error("Definitions() not sorted")
					return
				}
				_, _ = registry.Lookup(appProjectUse)
				_, _ = registry.Lookup(appExport)
				_, _ = registry.resolve(Check{Permission: appProjectUse, Scope: ProjectScope(projectA)})
			}
		}()
	}
	for i := range 200 {
		var defs []Definition
		if i%2 == 0 {
			defs = []Definition{appDefinition(appProjectUse), appDefinition(appExport)}
		}
		if err := registry.ReplaceApplicationDefinitions(defs); err != nil {
			t.Error(err)
		}
	}
	close(stop)
	wg.Wait()
}

func TestValidateAgainstToleratesStaleApplicationKeysOnly(t *testing.T) {
	registry := stateTestRegistry()
	if err := registry.ReplaceApplicationDefinitions([]Definition{appDefinition(appProjectUse)}); err != nil {
		t.Fatal(err)
	}
	staleRole := Role{ID: "r", Name: "R", Rules: []RoleRule{
		{Permission: appGone, Effect: Allow}, {Permission: appProjectUse, Effect: Allow},
	}}
	inert := State{
		Assignments: []Assignment{
			{ID: "a1", UserEmail: "a@example.com", Permission: appGone, Effect: Allow, Scope: ProjectScope("abcd")},
			{ID: "a2", UserEmail: "a@example.com", Permission: appProjectUse, Effect: Allow, Scope: PlatformScope()},
		},
		Roles:    []Role{staleRole},
		Bindings: []RoleBinding{{ID: "b", RoleID: "r", UserEmail: "a@example.com", Scope: PlatformScope()}},
	}
	if err := inert.ValidateStructure(); err != nil {
		t.Fatal(err)
	}
	if err := ValidateAgainst(inert, registry); err != nil {
		t.Fatalf("ValidateAgainst(inert app rules) = %v, want tolerated", err)
	}

	strict := inert.Clone()
	strict.Roles[0].Rules = append(strict.Roles[0].Rules, RoleRule{Permission: "projects.removed.manage", Effect: Allow})
	requireError(t, ValidateAgainst(strict, registry), ErrInvalidState)
	strict = State{Assignments: []Assignment{{
		ID: "a", UserEmail: "a@example.com", Permission: "projects.removed.manage", Effect: Deny, Scope: ProjectScope("abcd"),
	}}}
	requireError(t, ValidateAgainst(strict, registry), ErrInvalidState)
}

func newOverlayFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	if err := f.service.ReplaceApplicationDefinitions([]Definition{
		appDefinition(appProjectUse), appDefinition(appExport),
	}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestEvaluatingAnUnregisteredApplicationKeyFailsClosed(t *testing.T) {
	f := newOverlayFixture(t)
	mustSet(t, f.service, as(testAdmin), testAlice, appProjectUse, Allow, ProjectScope(projectA))
	role := mustRole(t, f.service, "Notes", RoleRule{Permission: appExport, Effect: Allow})
	mustBind(t, f.service, as(testAdmin), role.ID, testBob, ProjectScope(projectA))
	requireAllowed(t, f.service, as(testAlice), appProjectUse, ProjectScope(projectA), true)
	requireAllowed(t, f.service, as(testBob), appExport, ProjectScope(projectA), true)

	if err := f.service.ReplaceApplicationDefinitions(nil); err != nil {
		t.Fatal(err)
	}
	for _, email := range []string{testAlice, testBob, testAdmin} {
		allowed, err := f.service.Can(as(email), Check{Permission: appProjectUse, Scope: ProjectScope(projectA)})
		if allowed || !errors.Is(err, ErrUnknownPermission) {
			t.Fatalf("%s: Can = %v, %v; want denied with ErrUnknownPermission", email, allowed, err)
		}
	}
	// The stale records survive a restart-style validation.
	state, _ := f.repo.Load(context.Background())
	if err := ValidateAgainst(state, f.service.registry); err != nil {
		t.Fatalf("ValidateAgainst after removal = %v", err)
	}
}

func TestEffectiveAndPolicyIncludeOverlayKeys(t *testing.T) {
	f := newOverlayFixture(t)
	effective, err := f.service.Effective(as(testAdmin), ProjectScope(projectA))
	if err != nil {
		t.Fatal(err)
	}
	if !effective[appProjectUse] || !effective[appExport] {
		t.Fatalf("admin effective = %v, want app keys allowed", effective)
	}
	effective, err = f.service.Effective(as(testAlice), ProjectScope(projectA))
	if err != nil {
		t.Fatal(err)
	}
	if allowed, present := effective[appProjectUse]; !present || allowed {
		t.Fatalf("member effective[%s] = %v, %v; want present and false (baseline none)", appProjectUse, allowed, present)
	}
	_, definitions, err := f.service.Policy(as(testAdmin))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(keysOf(definitions), appProjectUse) {
		t.Fatalf("Policy definitions = %v, want overlay key", keysOf(definitions))
	}
	if err := f.service.ReplaceApplicationDefinitions(nil); err != nil {
		t.Fatal(err)
	}
	_, definitions, _ = f.service.Policy(as(testAdmin))
	if slices.Contains(keysOf(definitions), appProjectUse) {
		t.Fatal("Policy still lists a cleared overlay key")
	}
}

// staleFixture builds state holding a role with one live and one inert rule,
// bound at project scope, plus an inert assignment.
func staleFixture(t *testing.T) (*fixture, Role) {
	t.Helper()
	f := newOverlayFixture(t)
	role := mustRole(t, f.service, "Notes",
		RoleRule{Permission: appProjectUse, Effect: Allow}, RoleRule{Permission: appExport, Effect: Allow},
		RoleRule{Permission: permSecrets, Effect: Allow})
	mustBind(t, f.service, as(testAdmin), role.ID, testBob, ProjectScope(projectA))
	mustSet(t, f.service, as(testAdmin), testAlice, appExport, Deny, ProjectScope(projectA))
	if err := f.service.ReplaceApplicationDefinitions([]Definition{appDefinition(appProjectUse)}); err != nil {
		t.Fatal(err) // appExport is now stale
	}
	return f, role
}

func TestUpdateRoleCarriesInertRulesAndRejectsNewOnes(t *testing.T) {
	f, role := staleFixture(t)
	rules := []RoleRule{
		{Permission: appProjectUse, Effect: Deny}, {Permission: appExport, Effect: Allow}, {Permission: permSecrets, Effect: Allow},
	}
	updated, err := f.service.UpdateRole(as(testAdmin), role.ID, RoleInput{Name: "Notes", Rules: rules})
	if err != nil {
		t.Fatalf("UpdateRole carrying an inert rule = %v", err)
	}
	if !slices.Contains(updated.Rules, RoleRule{Permission: appExport, Effect: Allow}) {
		t.Fatalf("inert rule not carried: %v", updated.Rules)
	}

	requireError(t, func() error {
		_, err := f.service.UpdateRole(as(testAdmin), role.ID, RoleInput{Name: "Notes", Rules: append(slices.Clone(rules),
			RoleRule{Permission: appGone, Effect: Allow})})
		return err
	}(), ErrUnknownPermission)
	requireError(t, func() error { // changing an inert rule's effect is a new rule
		_, err := f.service.UpdateRole(as(testAdmin), role.ID, RoleInput{Name: "Notes", Rules: []RoleRule{
			{Permission: appExport, Effect: Deny}}})
		return err
	}(), ErrUnknownPermission)

	removed, err := f.service.UpdateRole(as(testAdmin), role.ID, RoleInput{Name: "Notes", Rules: []RoleRule{
		{Permission: permSecrets, Effect: Allow}}})
	if err != nil || len(removed.Rules) != 1 {
		t.Fatalf("removing inert rules = %v, %v", removed, err)
	}
}

func TestInertRulesDoNotBlockBindingOrCleanup(t *testing.T) {
	f, role := staleFixture(t)
	// Bind the stale-rule role at another project: the inert rule is skipped.
	if _, err := f.service.BindRole(as(testAdmin), BindingInput{RoleID: role.ID, UserEmail: testAlice, Scope: ProjectScope(projectB)}); err != nil {
		t.Fatalf("BindRole with inert rule = %v", err)
	}
	if err := f.service.UnbindRole(as(testAdmin), BindingInput{RoleID: role.ID, UserEmail: testAlice, Scope: ProjectScope(projectB)}); err != nil {
		t.Fatalf("UnbindRole with inert rule = %v", err)
	}

	// The inert assignment can be removed but not created again or flipped.
	_, err := f.service.SetAssignment(as(testAdmin), AssignmentInput{
		UserEmail: testAlice, Permission: appExport, Effect: Allow, Scope: ProjectScope(projectA)})
	requireError(t, err, ErrUnknownPermission)
	if err := f.service.RemoveAssignment(as(testAdmin), AssignmentTarget{
		UserEmail: testAlice, Permission: appExport, Scope: ProjectScope(projectA)}); err != nil {
		t.Fatalf("RemoveAssignment of inert assignment = %v", err)
	}
	state, _ := f.repo.Load(context.Background())
	if len(state.Assignments) != 0 {
		t.Fatalf("inert assignment not removed: %v", state.Assignments)
	}
	// Unknown non-app keys still cannot be addressed.
	requireError(t, f.service.RemoveAssignment(as(testAdmin), AssignmentTarget{
		UserEmail: testAlice, Permission: "projects.removed.manage", Scope: ProjectScope(projectA)}), ErrUnknownPermission)

	if err := f.service.DeleteRole(as(testAdmin), role.ID, DeleteRoleOptions{Unbind: true}); err != nil {
		t.Fatalf("DeleteRole with inert rule = %v", err)
	}
}

func TestNonAdminCannotManageRolesWithInertApplicationRules(t *testing.T) {
	f, role := staleFixture(t)
	mustSet(t, f.service, as(testAdmin), testManager, PermissionRolesManage, Allow, PlatformScope())
	mustSet(t, f.service, as(testAdmin), testManager, PermissionAssignmentsManage, Allow, PlatformScope())
	err := f.service.UnbindRole(as(testManager), BindingInput{RoleID: role.ID, UserEmail: testBob, Scope: ProjectScope(projectA)})
	requireError(t, err, ErrDenied)
}

func TestIsApplicationKeyMatchesTheReservedNamespaceOnly(t *testing.T) {
	if IsApplicationKey("application.x.y") || !IsApplicationKey("app.x.y") {
		t.Fatal("IsApplicationKey prefix check wrong")
	}
}

func TestBindRoleKeepsScopeChecksForRegisteredApplicationKeys(t *testing.T) {
	f := newOverlayFixture(t) // app.notes.project-use is registered at project scope only
	role := mustRole(t, f.service, "Notes", RoleRule{Permission: appProjectUse, Effect: Allow})
	_, err := f.service.BindRole(as(testAdmin), BindingInput{RoleID: role.ID, UserEmail: testBob, Scope: PlatformScope()})
	requireError(t, err, ErrInvalidScope)

	// Once the key is unregistered the rule is inert and binding succeeds.
	if err := f.service.ReplaceApplicationDefinitions(nil); err != nil {
		t.Fatal(err)
	}
	mustBind(t, f.service, as(testAdmin), role.ID, testBob, PlatformScope())
}

func TestSkipStaleApplicationKeyOnlyForApplicationKeys(t *testing.T) {
	stale := fmt.Errorf("x: %w", ErrUnknownPermission)
	if !skipStaleApplicationKey(appProjectUse, stale) || !skipStaleApplicationKey(appProjectUse, ErrInvalidScope) {
		t.Fatal("stale application key should be skipped")
	}
	if skipStaleApplicationKey(permDocs, stale) || skipStaleApplicationKey(appProjectUse, ErrDenied) {
		t.Fatal("only unknown/scope errors on application keys may be skipped")
	}
}

func TestEffectiveSurvivesConcurrentOverlayReplacement(t *testing.T) {
	f := newOverlayFixture(t)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			var defs []Definition
			if i%2 == 0 {
				defs = []Definition{appDefinition(appProjectUse)}
			}
			_ = f.service.ReplaceApplicationDefinitions(defs)
		}
	}()
	for range 300 {
		if _, err := f.service.Effective(as(testAdmin), ProjectScope(projectA)); err != nil {
			close(stop)
			<-done
			t.Fatalf("Effective during replace = %v", err)
		}
	}
	close(stop)
	<-done
}

func TestApplicationRulesInRolesRequireAdministrator(t *testing.T) {
	f := newOverlayFixture(t)
	mustSet(t, f.service, as(testAdmin), testManager, PermissionRolesManage, Allow, PlatformScope())
	_, err := f.service.CreateRole(as(testManager), RoleInput{Name: "Apps", Rules: []RoleRule{{Permission: appProjectUse, Effect: Allow}}})
	requireError(t, err, ErrDenied)

	role := mustRole(t, f.service, "Plain", RoleRule{Permission: permDocs, Effect: Allow})
	grow := []RoleRule{{Permission: permDocs, Effect: Allow}, {Permission: appProjectUse, Effect: Allow}}
	_, err = f.service.UpdateRole(as(testManager), role.ID, RoleInput{Name: "Plain", Rules: grow})
	requireError(t, err, ErrDenied)
	if _, err := f.service.UpdateRole(as(testAdmin), role.ID, RoleInput{Name: "Plain", Rules: grow}); err != nil {
		t.Fatalf("admin UpdateRole = %v", err)
	}
	// A manager may still edit around an app rule that is carried unchanged...
	// only when delegation allows it; app keys are non-delegable, so a bound
	// role is refused, but an unbound one is editable.
	if _, err := f.service.UpdateRole(as(testManager), role.ID, RoleInput{Name: "Plain2", Rules: grow}); err != nil {
		t.Fatalf("manager renaming with carried app rule = %v", err)
	}
}
