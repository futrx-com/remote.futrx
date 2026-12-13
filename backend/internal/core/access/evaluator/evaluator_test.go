package evaluator

import (
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/core/access/policy"
)

const key policy.Key = "projects.lifecycle.manage"

var (
	projectA = policy.ProjectScope("a")
	projectB = policy.ProjectScope("b")
	errLook  = errors.New("lookup failed")
)

func def(b policy.BaselinePolicy) policy.Definition {
	return policy.Definition{Key: key, Baseline: b}
}

func user(mod ...func(*Facts)) Facts {
	f := Facts{ActorPresent: true, Email: "u@example.com", Registered: true}
	for _, m := range mod {
		m(&f)
	}
	return f
}

func assignment(scope policy.Scope, effect policy.Effect) policy.Assignment {
	return policy.Assignment{UserEmail: "u@example.com", Permission: key, Scope: scope, Effect: effect}
}

func role(scope policy.Scope, effect policy.Effect) policy.State {
	return policy.State{
		Roles:    []policy.Role{{ID: "r", Rules: []policy.RoleRule{{Permission: key, Effect: effect}}}},
		Bindings: []policy.RoleBinding{{UserEmail: "u@example.com", RoleID: "r", Scope: scope}},
	}
}

func TestDecide(t *testing.T) {
	onA := policy.Check{Permission: key, Scope: projectA}
	onPlatform := policy.Check{Permission: key, Scope: policy.PlatformScope()}
	admin := func(f *Facts) { f.Admin = true }
	member := func(f *Facts) { f.MembershipResolved = true; f.ProjectMember = true }
	lookupFailed := func(f *Facts) { f.MembershipResolved = true; f.MembershipErr = errLook }
	nonMember := func(f *Facts) { f.MembershipResolved = true }
	unregistered := func(f *Facts) { f.Registered = false }
	allowA := policy.State{Assignments: []policy.Assignment{assignment(projectA, policy.Allow)}}
	allowB := policy.State{Assignments: []policy.Assignment{assignment(projectB, policy.Allow)}}
	denyA := policy.State{Assignments: []policy.Assignment{assignment(projectA, policy.Deny)}}
	allowAndDenyA := policy.State{Assignments: []policy.Assignment{
		assignment(projectA, policy.Allow), assignment(projectA, policy.Deny),
	}}
	roleDenyAllowA := role(projectA, policy.Deny)
	roleDenyAllowA.Assignments = allowA.Assignments

	tests := []struct {
		name    string
		def     policy.Definition
		policy  policy.State
		facts   Facts
		check   policy.Check
		want    bool
		why     Reason
		wantErr error
	}{
		{"no actor fails closed", def(policy.BaselineAuthenticated), policy.State{}, Facts{}, onA, false, ReasonActorNotPresent, ErrActorRequired},
		{"system", def(policy.BaselineNone), policy.State{}, Facts{ActorPresent: true, System: true}, onA, true, ReasonSystem, nil},
		{"admin beats deny", def(policy.BaselineNone), denyA, user(admin), onA, true, ReasonAdministrator, nil},
		{"unregistered", def(policy.BaselineAuthenticated), policy.State{}, user(unregistered), onA, false, ReasonUnknownActor, nil},
		{"explicit deny beats allow", def(policy.BaselineNone), allowAndDenyA, user(), onA, false, ReasonExplicitDeny, nil},
		{"explicit deny beats baseline", def(policy.BaselineAuthenticated), denyA, user(), onA, false, ReasonExplicitDeny, nil},
		{"explicit allow", def(policy.BaselineNone), allowA, user(), onA, true, ReasonExplicitAllow, nil},
		{"allow at other scope ignored", def(policy.BaselineNone), allowB, user(), onA, false, ReasonDefaultDeny, nil},
		{"project allow ignored on platform", def(policy.BaselineNone), allowA, user(), onPlatform, false, ReasonDefaultDeny, nil},
		{"role allow via binding", def(policy.BaselineNone), role(projectA, policy.Allow), user(), onA, true, ReasonExplicitAllow, nil},
		{"role deny via binding", def(policy.BaselineAuthenticated), role(projectA, policy.Deny), user(), onA, false, ReasonExplicitDeny, nil},
		{"role bound at other scope ignored", def(policy.BaselineNone), role(projectB, policy.Allow), user(), onA, false, ReasonDefaultDeny, nil},
		{"role deny beats direct allow", def(policy.BaselineNone), roleDenyAllowA, user(), onA, false, ReasonExplicitDeny, nil},
		{"baseline authenticated", def(policy.BaselineAuthenticated), policy.State{}, user(), onA, true, ReasonBaseline, nil},
		{"baseline none", def(policy.BaselineNone), policy.State{}, user(), onA, false, ReasonDefaultDeny, nil},
		{"baseline admin denies non-admin", def(policy.BaselineAdmin), policy.State{}, user(), onA, false, ReasonDefaultDeny, nil},
		{"baseline member", def(policy.BaselineProjectMember), policy.State{}, user(member), onA, true, ReasonBaseline, nil},
		{"baseline non-member", def(policy.BaselineProjectMember), policy.State{}, user(nonMember), onA, false, ReasonDefaultDeny, nil},
		{"member baseline ignores platform scope", def(policy.BaselineProjectMember), policy.State{}, user(member, lookupFailed), onPlatform, false, ReasonDefaultDeny, nil},
		{"membership not yet resolved asks the caller", def(policy.BaselineProjectMember), policy.State{}, user(), onA, false, ReasonDefaultDeny, ErrMembershipUnresolved},
		{"lookup failure fails closed", def(policy.BaselineProjectMember), policy.State{}, user(lookupFailed), onA, false, ReasonDefaultDeny, errLook},
		{"membership error irrelevant when allow decides", def(policy.BaselineProjectMember), allowA, user(lookupFailed), onA, true, ReasonExplicitAllow, nil},
		{"unknown baseline fails closed", def("bogus"), policy.State{}, user(), onA, false, ReasonDefaultDeny, errors.New("any")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Decide(tc.def, tc.policy, tc.facts, tc.check)
			switch {
			case tc.wantErr == nil && err != nil:
				t.Fatalf("unexpected error: %v", err)
			case tc.wantErr != nil && err == nil:
				t.Fatalf("expected error %v", tc.wantErr)
			case tc.wantErr != nil && tc.wantErr.Error() != "any":
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
			}
			if got.Allowed != tc.want || got.Reason != tc.why {
				t.Fatalf("got %+v, want allowed=%v reason=%s", got, tc.want, tc.why)
			}
		})
	}
}
