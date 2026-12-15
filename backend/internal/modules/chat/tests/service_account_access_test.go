package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	"github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"

	"context"
	"errors"
	"testing"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	harnessservice "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	harnessaccountaccess "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/accountaccess"
	harnessauth "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
)

type deniedAccountSelection struct {
	provider harnessservice.ProviderID
	id       string
}

type chatPolicyIdentities struct{}

func (chatPolicyIdentities) IsAdmin(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com", nil
}
func (chatPolicyIdentities) IsRegistered(_ context.Context, email string) (bool, error) {
	return email == "admin@example.com" || email == "member@example.com", nil
}

type chatSavedAccounts struct{ harnessauth.AccountController }

func (chatSavedAccounts) AccountsSnapshot() harnessauth.AccountsSnapshot {
	return harnessauth.AccountsSnapshot{ActiveAccountID: "team", Items: []harnessauth.Account{{ID: "team", Label: "Team", Active: true}}}
}

type accountSelectionRepository struct {
	*forkRepository
	writes int
}

func (r *accountSelectionRepository) Create(ctx context.Context, meta chat.Meta) (chat.Meta, error) {
	r.writes++
	return r.forkRepository.Create(ctx, meta)
}
func (r *accountSelectionRepository) Update(ctx context.Context, id chat.ID, mutate func(*chat.Meta)) (chat.Meta, error) {
	r.writes++
	return r.forkRepository.Update(ctx, id, mutate)
}

func TestChatProviderAccountPolicyEnforcesSelectionGrantsAndRevocation(t *testing.T) {
	for _, tc := range []struct {
		provider  harnessservice.ProviderID
		accountID string
	}{
		{harnessservice.ProviderID("minimax"), "team"},
		{harnessservice.ProviderKimi, ""},
		{harnessservice.ProviderAntigravity, ""},
	} {
		for _, operation := range []string{"create", "fork", "account", "provider"} {
			t.Run(string(tc.provider)+"/"+operation, func(t *testing.T) {
				store, err := coreaccess.NewFileStore(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				policy, err := coreaccess.NewService(context.Background(), coreaccess.MustRegistry(coreaccess.ManagementDefinitions(), harnessauth.PermissionDefinitions(), service.PermissionDefinitions()), store, chatPolicyIdentities{}, nil)
				if err != nil {
					t.Fatal(err)
				}
				binding := harnessauth.NewExternalBinding(tc.provider)
				if tc.accountID != "" {
					binding = binding.WithAccounts(chatSavedAccounts{})
				}
				access := harnessaccountaccess.New(policy, []harnessauth.Binding{binding})
				repo := &accountSelectionRepository{forkRepository: &forkRepository{source: chat.Meta{ID: "deadbeef", Provider: tc.provider, AccountID: tc.accountID}}}
				if operation == "account" || operation == "provider" {
					repo.source.AccountID = "old"
				}
				if operation == "provider" {
					repo.source.Provider = harnessservice.ProviderCodex
				}
				svc := service.New(repo, nil, nil, service.WithAuthorizer(policy), service.WithAccountAccess(access))
				member := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("member@example.com"))
				selectAccount := func() (chat.Meta, error) {
					switch operation {
					case "create":
						return svc.Create(member, service.CreateInput{Provider: tc.provider, AccountID: tc.accountID})
					case "fork":
						return svc.Fork(member, "deadbeef")
					case "account":
						return svc.Update(member, "deadbeef", service.UpdateInput{AccountID: &tc.accountID})
					default:
						return svc.Update(member, "deadbeef", service.UpdateInput{Provider: &tc.provider})
					}
				}
				if _, err := selectAccount(); !errors.Is(err, coreaccess.ErrDenied) {
					t.Fatalf("ungranted selection: %v", err)
				}
				if repo.writes != 0 {
					t.Fatal("denied selection wrote chat state")
				}
				admin := coreaccess.ContextWithActor(context.Background(), coreaccess.UserActor("admin@example.com"))
				assignment := coreaccess.AssignmentInput{UserEmail: "member@example.com", Permission: harnessauth.PermissionAccountUse, Scope: coreaccess.ProviderAccountScope(string(tc.provider), tc.accountID), Effect: coreaccess.Allow}
				if _, err := policy.SetAssignment(admin, assignment); err != nil {
					t.Fatal(err)
				}
				selected, err := selectAccount()
				if err != nil {
					t.Fatal(err)
				}
				wantID := tc.accountID
				if operation == "provider" {
					wantID = ""
				}
				if repo.writes != 1 || selected.Provider != tc.provider || selected.AccountID != wantID {
					t.Fatalf("authorized selection: %+v writes=%d", selected, repo.writes)
				}
				assignment.Effect = coreaccess.Deny
				if _, err := policy.SetAssignment(admin, assignment); err != nil {
					t.Fatal(err)
				}
				if _, err := selectAccount(); !errors.Is(err, coreaccess.ErrDenied) {
					t.Fatalf("revoked selection: %v", err)
				}
				if repo.writes != 1 {
					t.Fatal("revoked selection wrote chat state")
				}
			})
		}
	}
}

func (d *deniedAccountSelection) Resolve(_ context.Context, p harnessservice.ProviderID, id string) (string, error) {
	d.provider = p
	d.id = id
	return "", coreaccess.ErrDenied
}
func TestChatAccountSelectionDeniesCreateForkAndChangesBeforeWrites(t *testing.T) {
	for _, operation := range []string{"create", "fork", "account", "provider"} {
		repo := &forkRepository{source: chat.Meta{ID: "deadbeef", Provider: chat.ProviderCodex, AccountID: "old"}}
		policy := &deniedAccountSelection{}
		svc := service.New(repo, nil, nil, service.WithAccountAccess(policy))
		ctx := coreaccess.ContextWithSystemActor(context.Background())
		var err error
		switch operation {
		case "create":
			_, err = svc.Create(ctx, service.CreateInput{Provider: chat.ProviderCodex, AccountID: "forged"})
		case "fork":
			_, err = svc.Fork(ctx, "deadbeef")
		case "account":
			id := "forged"
			_, err = svc.Update(ctx, "deadbeef", service.UpdateInput{AccountID: &id})
		case "provider":
			provider := chat.Provider(chat.ProviderClaude)
			_, err = svc.Update(ctx, "deadbeef", service.UpdateInput{Provider: &provider})
		}
		if !errors.Is(err, coreaccess.ErrDenied) {
			t.Fatalf("%s: %v", operation, err)
		}
		if repo.created.ID != "" || repo.source.AccountID != "old" {
			t.Fatalf("%s modified chat", operation)
		}
		if operation == "provider" && (policy.provider != harnessservice.ProviderClaude || policy.id != "") {
			t.Fatalf("provider change must check its default: %+v", policy)
		}
	}
}

func TestChatCreateExplainsAnUnassignedAgentAccount(t *testing.T) {
	repo := &forkRepository{}
	policy := &deniedAccountSelection{}
	svc := service.New(repo, nil, nil, service.WithAccountAccess(policy))
	ctx := coreaccess.ContextWithSystemActor(context.Background())
	_, err := svc.Create(ctx, service.CreateInput{Provider: chat.ProviderCodex})
	var unavailable *chat.AccountUnavailableError
	if !errors.As(err, &unavailable) {
		t.Fatalf("create = %v, want an AccountUnavailableError", err)
	}
	if unavailable.Provider != chat.ProviderCodex {
		t.Fatalf("provider = %q", unavailable.Provider)
	}
	if !errors.Is(err, coreaccess.ErrDenied) || !service.IsPermissionDenied(err) {
		t.Fatal("the explained refusal no longer reads as a permission denial")
	}
	if want := "no codex account is assigned to you; connect one in Settings or choose another agent"; err.Error() != want {
		t.Fatalf("message = %q, want %q", err.Error(), want)
	}
	if repo.created.ID != "" {
		t.Fatal("refused create wrote a chat")
	}
}
