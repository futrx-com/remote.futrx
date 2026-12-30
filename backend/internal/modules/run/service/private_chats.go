package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/modules/chat"
	chatservice "github.com/futrx-com/remote.futrx.com/internal/modules/chat/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/run"
	api "github.com/futrx-com/remote.futrx.com/pkg/applications"
)

// PrivateChats pairs one app store with its own run and event services.
// It deliberately has no public chat service, search source or workspace bus.
type PrivateChats struct {
	chats *chatservice.Service
	runs  *Service
}

// NewPrivateChats binds the dependencies of one private channel.
func NewPrivateChats(chats *chatservice.Service, runs *Service) *PrivateChats {
	return &PrivateChats{chats: chats, runs: runs}
}

// Get loads metadata so callers can verify project, owner and installation.
func (p *PrivateChats) Get(ctx context.Context, id chat.ID) (chat.Meta, error) {
	return p.chats.Get(ctx, id)
}

// EventPage reads an authorized conversation from this channel only.
func (p *PrivateChats) EventPage(ctx context.Context, id chat.ID, q chat.EventPageQuery) (chat.EventPage, error) {
	return p.chats.EventPage(ctx, id, q)
}

// RemoveInstance erases the uninstalled copy's conversations, including any
// whose turn receipts the app already forgot.
func (p *PrivateChats) RemoveInstance(ctx context.Context, instance string) error {
	if instance == "" {
		return run.ErrCLIGrant
	}
	items, err := p.chats.List(ctx)
	if err != nil {
		return err
	}
	for _, m := range items {
		if m.ApplicationInstanceID == instance {
			if err := p.runs.hub.Cancel(ctx, m.ID); err != nil {
				return err
			}
			if err := p.runs.store.Delete(ctx, m.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// CatalogForScope discovers choices after the caller has checked membership.
func (p *PrivateChats) CatalogForScope(ctx context.Context, pid chat.ProjectID, a Actor) ([]api.AgentHarness, error) {
	return listChoices(p.runs, ctx, chat.Meta{ProjectID: pid}, a)
}

// Create starts an independent conversation. An installed app may supply an
// authorized Remote chat as a settings template. Derive a stable private ID
// for repeat calls without copying messages, sessions, skills or credentials.
func (p *PrivateChats) Create(ctx context.Context, a Actor, instance string, source chat.Meta, selection api.AgentSelection) (chat.Meta, error) {
	if a.Email == "" || source.SetupRepair || source.PrivateOwner != "" {
		return chat.Meta{}, run.ErrCLIGrant
	}
	ctx = accountActorContext(ctx, StartInput{Actor: a})
	var key [16]byte
	m := chat.Meta{ProjectID: source.ProjectID}
	if source.ID != "" {
		if instance == "" {
			return chat.Meta{}, run.ErrCLIGrant
		}
		sum := sha256.Sum256([]byte(instance + "\x00" + a.Email + "\x00" + string(source.ProjectID) + "\x00" + string(source.ID)))
		copy(key[:], sum[:])
		existing, err := p.Get(ctx, chat.ID(hex.EncodeToString(key[:])))
		if err == nil {
			if existing.PrivateOwner != a.Email || existing.ApplicationInstanceID != instance || existing.ProjectID != source.ProjectID {
				return chat.Meta{}, run.ErrCLIGrant
			}
			return existing, nil
		}
		if !errors.Is(err, chat.ErrNotFound) {
			return chat.Meta{}, err
		}
		m.Provider, m.AccountID, m.Model, m.ReasoningEffort = source.Provider, source.AccountID, source.Model, source.ReasoningEffort
		m.Mode, m.ServiceTier, m.ApprovalPolicy, m.SandboxPolicy = source.Mode, source.ServiceTier, source.ApprovalPolicy, source.SandboxPolicy
	} else {
		if _, err := rand.Read(key[:]); err != nil {
			return chat.Meta{}, err
		}
		choices, err := p.CatalogForScope(ctx, m.ProjectID, a)
		if err != nil {
			return chat.Meta{}, err
		}
		if len(choices) == 0 {
			return chat.Meta{}, run.ErrCLIGrant
		}
		m.Provider = chat.Provider(choices[0].Harness)
		StartInput{Selection: selection}.applyCLI(&m)
		if err := validateSelection(choices, m); err != nil {
			return chat.Meta{}, err
		}
	}
	return p.chats.Create(ctx, chatservice.CreateInput{
		PrivateID: chat.ID(hex.EncodeToString(key[:])), PrivateOwner: a.Email, ApplicationInstanceID: instance,
		ProjectID: m.ProjectID, Provider: m.Provider, AccountID: m.AccountID, Model: m.Model,
		ReasoningEffort: m.ReasoningEffort, Mode: m.Mode, ServiceTier: m.ServiceTier,
		ApprovalPolicy: m.ApprovalPolicy, SandboxPolicy: m.SandboxPolicy,
	})
}
