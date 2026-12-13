package access

import (
	"github.com/futrx-com/remote.futrx.com/internal/core/access/evaluator"
	"github.com/futrx-com/remote.futrx.com/internal/core/access/policy"
)

// Model aliases keep the RBAC API stable while the records live in policy.

// Key is policy.Key: a stable, persisted permission identifier.
type Key = policy.Key

// Effect is policy.Effect: the outcome a matching rule contributes to a
// decision.
type Effect = policy.Effect

const (
	Allow = policy.Allow
	Deny  = policy.Deny
)

// ScopeKind is policy.ScopeKind: the name of a typed resource scope.
type ScopeKind = policy.ScopeKind

const (
	ScopePlatform        = policy.ScopePlatform
	ScopeProject         = policy.ScopeProject
	ScopeProviderAccount = policy.ScopeProviderAccount
)

// Scope is policy.Scope: the resource a permission applies to.
type Scope = policy.Scope

// BaselinePolicy is policy.BaselinePolicy: the code-owned compatibility rule
// consulted when no explicit assignment matches.
type BaselinePolicy = policy.BaselinePolicy

const (
	BaselineNone          = policy.BaselineNone
	BaselineAdmin         = policy.BaselineAdmin
	BaselineProjectMember = policy.BaselineProjectMember
	BaselineAuthenticated = policy.BaselineAuthenticated
)

// Definition is policy.Definition: one registered permission.
type Definition = policy.Definition

// Check is policy.Check: one authorization question, whether the actor may use
// a permission on a scope.
type Check = policy.Check

// Assignment is policy.Assignment: one direct allow or deny of a permission to
// a user at a scope.
type Assignment = policy.Assignment

// RoleRule is policy.RoleRule: one permission a role contributes when bound.
type RoleRule = policy.RoleRule

// Role is policy.Role: a reusable bundle of rules.
type Role = policy.Role

// RoleBinding is policy.RoleBinding: a role attached to a user at a concrete
// scope.
type RoleBinding = policy.RoleBinding

// State is policy.State: the complete persisted policy.
type State = policy.State

// Reason is evaluator.Reason: why a Decision came out as it did, for logs and
// tests.
type Reason = evaluator.Reason

const (
	ReasonSystem          = evaluator.ReasonSystem
	ReasonAdministrator   = evaluator.ReasonAdministrator
	ReasonExplicitDeny    = evaluator.ReasonExplicitDeny
	ReasonExplicitAllow   = evaluator.ReasonExplicitAllow
	ReasonMemberRole      = evaluator.ReasonMemberRole
	ReasonBaseline        = evaluator.ReasonBaseline
	ReasonDefaultDeny     = evaluator.ReasonDefaultDeny
	ReasonUnknownActor    = evaluator.ReasonUnknownActor
	ReasonInvalidCheck    = evaluator.ReasonInvalidCheck
	ReasonActorNotPresent = evaluator.ReasonActorNotPresent
)

// Decision is evaluator.Decision: the structured outcome of one evaluation.
type Decision = evaluator.Decision

// ProviderAccountScope is policy.ProviderAccountScope: the scope of actions on
// one provider account.
func ProviderAccountScope(provider, accountID string) Scope {
	return policy.ProviderAccountScope(provider, accountID)
}

// PlatformScope is the scope of installation-wide actions.
func PlatformScope() Scope { return policy.PlatformScope() }

// ProjectScope is the scope of actions on one project.
func ProjectScope(id string) Scope { return policy.ProjectScope(id) }

// NormalizeEmail is the one canonical form of a user reference: trimmed and
// lower-cased.
func NormalizeEmail(email string) string { return policy.NormalizeEmail(email) }
