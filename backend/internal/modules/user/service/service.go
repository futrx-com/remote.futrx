// Package service is the user module's business logic: the directory of
// registered users, their base role, and who may change it.
//
// The module's constants and errors are in the user package one folder up.
// Code outside the module imports this package as userservice.
package service

import (
	"context"
	"regexp"
	"time"

	coreaccess "github.com/futrx-com/remote.futrx.com/internal/core/access"
	coreaudit "github.com/futrx-com/remote.futrx.com/internal/core/audit"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user"
	"github.com/futrx-com/remote.futrx.com/internal/modules/user/storage"
)

// emailPattern is intentionally permissive: anything with a non-empty local
// part, an "@", and a domain with at least one dot. The real source of truth
// is the OAuth provider — this is just a sanity check before we store an
// admin-entered email.
var emailPattern = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// Service owns the directory of registered users. It refuses to leave the
// directory without an administrator, and only administrators may change it.
type Service struct {
	repo    Repository
	cleanup RemovalCleanup
	signIn  SignIn
	audit   coreaudit.Recorder
}

// Repository is the storage port for the users table. Implementations must
// persist atomically. Emails are stored case-normalized (lowercase) but
// callers may pass any case to lookups.
type Repository interface {
	List(ctx context.Context) ([]user.User, error)
	Get(ctx context.Context, email string) (*user.User, error)
	Add(ctx context.Context, u user.User) error
	Remove(ctx context.Context, email string) error
	SetRole(ctx context.Context, email string, role user.Role) error
	Count(ctx context.Context) (int, error)
}

// RemovalCleanup revokes resources that are keyed by a user's identity before
// the identity itself disappears. Implementations must be idempotent because
// a partially completed removal can be retried.
type RemovalCleanup interface {
	CleanupRemovedUser(ctx context.Context, email string) error
}

// SignIn is what the directory asks the sign-in service: whether an address
// is the local administrator, who can be neither demoted nor removed, and
// whether Google sign-in, the only way an invited user can sign in, is
// configured. The auth service implements it.
type SignIn interface {
	IsLocalAdmin(email string) bool
	GoogleOAuthEnabled() bool
}

// Option configures an optional user-service collaborator.
type Option func(*Service)

var _ Repository = (*storage.Store)(nil)

// Open returns a Service over the user directory in dataDir. The server opens
// it once and derives configured copies with With, so every user service it
// runs shares one store.
func Open(dataDir string, options ...Option) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, err
	}
	return New(store, options...), nil
}

// New returns a Service over repo.
func New(repo Repository, options ...Option) *Service {
	service := &Service{repo: repo, audit: coreaudit.Nop{}}
	for _, option := range options {
		option(service)
	}
	return service
}

// Registration returns the creation time of this registration. Removing
// and inviting the same email again must not restore old account grants.
func (s *Service) Registration(ctx context.Context, email string) (int64, bool, error) {
	row, err := s.Get(ctx, email)
	if err != nil || row == nil {
		return 0, false, err
	}
	return row.AddedAt, true, nil
}

// SoleAdmin identifies a single-user installation during account migration.
func (s *Service) SoleAdmin(ctx context.Context) (string, int64, error) {
	rows, err := s.List(ctx)
	if err != nil || len(rows) != 1 || rows[0].Role != user.RoleAdmin {
		return "", 0, err
	}
	return rows[0].Email, rows[0].AddedAt, nil
}

// With returns a copy of s over the same store with options applied on top
// of the ones it already has.
func (s *Service) With(options ...Option) *Service {
	copied := *s
	for _, option := range options {
		option(&copied)
	}
	return &copied
}

// WithRemovalCleanup revokes identity-keyed resources before user deletion.
func WithRemovalCleanup(cleanup RemovalCleanup) Option {
	return func(service *Service) {
		service.cleanup = cleanup
	}
}

// WithAudit records directory changes (invites, removals, role changes) to
// the audit log.
func WithAudit(recorder coreaudit.Recorder) Option {
	return func(s *Service) { s.audit = coreaudit.RecorderOrNop(recorder) }
}

// WithSignIn lets the directory consult the sign-in service. Without it no
// address is the local administrator and nobody can be invited.
func WithSignIn(signIn SignIn) Option {
	return func(s *Service) { s.signIn = signIn }
}

// List returns every registered user, sorted by email.
func (s *Service) List(ctx context.Context) ([]user.User, error) {
	if s == nil || s.repo == nil {
		return nil, nil
	}
	return s.repo.List(ctx)
}

// Get returns the user registered under email, or nil when there is none.
func (s *Service) Get(ctx context.Context, email string) (*user.User, error) {
	if s == nil || s.repo == nil {
		return nil, user.ErrNotFound
	}
	email = user.NormalizeEmail(email)
	if !emailPattern.MatchString(email) {
		return nil, user.ErrInvalidEmail
	}
	return s.repo.Get(ctx, email)
}

// IsRegistered reports whether email is in the directory.
func (s *Service) IsRegistered(ctx context.Context, email string) (bool, error) {
	if s == nil || s.repo == nil {
		return false, nil
	}
	email = user.NormalizeEmail(email)
	if email == "" {
		return false, nil
	}
	u, err := s.repo.Get(ctx, email)
	if err != nil {
		return false, err
	}
	return u != nil, nil
}

// IsAdmin reports whether email is in the directory with the admin role.
func (s *Service) IsAdmin(ctx context.Context, email string) (bool, error) {
	if s == nil || s.repo == nil {
		return false, nil
	}
	email = user.NormalizeEmail(email)
	if email == "" {
		return false, nil
	}
	u, err := s.repo.Get(ctx, email)
	if err != nil {
		return false, err
	}
	return u != nil && u.Role == user.RoleAdmin, nil
}

// FirstAdmin returns the administrator added first, or nil when the directory
// has none. Of administrators added at the same moment, the first listed wins.
func (s *Service) FirstAdmin(ctx context.Context) (*user.User, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	var oldest *user.User
	for i := range list {
		candidate := &list[i]
		if candidate.Role != user.RoleAdmin {
			continue
		}
		if oldest == nil || candidate.AddedAt < oldest.AddedAt {
			oldest = candidate
		}
	}
	return oldest, nil
}

// AuthorizeAdmin returns ErrAdminRequired unless caller is an administrator.
// Only administrators read or change the directory.
func (s *Service) AuthorizeAdmin(caller coreaccess.Caller) error {
	if !caller.IsAdmin {
		return user.ErrAdminRequired
	}
	return nil
}

// AuthorizeInvite returns ErrAdminRequired unless caller is an administrator,
// and ErrGoogleSignInRequired while Google sign-in is not configured.
func (s *Service) AuthorizeInvite(caller coreaccess.Caller) error {
	if err := s.AuthorizeAdmin(caller); err != nil {
		return err
	}
	if s == nil || s.signIn == nil || !s.signIn.GoogleOAuthEnabled() {
		return user.ErrGoogleSignInRequired
	}
	return nil
}

// Invite adds email to the directory with role on behalf of caller, who must
// be allowed to invite. Refusals by AuthorizeInvite are not audited.
func (s *Service) Invite(ctx context.Context, caller coreaccess.Caller, email string, role user.Role) (user.User, error) {
	if err := s.AuthorizeInvite(caller); err != nil {
		return user.User{}, err
	}
	return s.Add(ctx, email, role, caller.Email)
}

// Add validates email + role, lowercases, fails if the user already exists.
// addedBy is the admin who initiated the add (empty for bootstrap).
func (s *Service) Add(ctx context.Context, email string, role user.Role, addedBy string) (user.User, error) {
	added, err := s.add(ctx, email, role, addedBy)
	s.record(ctx, coreaudit.ActionUserInvite, email, coreaudit.Meta{"role": string(role), "addedBy": user.NormalizeEmail(addedBy)}, err)
	return added, err
}

// Remove deletes email from the directory on behalf of caller, who must be an
// administrator. It refuses to remove the local administrator or the last
// admin so the box can't lock its owners out. Refusals for the caller or the
// local administrator are not audited.
func (s *Service) Remove(ctx context.Context, caller coreaccess.Caller, email string) error {
	if err := s.AuthorizeAdmin(caller); err != nil {
		return err
	}
	if s.isLocalAdmin(email) {
		return user.ErrCannotRemoveLocalAdmin
	}
	err := s.remove(ctx, email)
	s.record(ctx, coreaudit.ActionUserRemove, email, nil, err)
	return err
}

// SetRole changes the role of email on behalf of caller, who must be an
// administrator. It refuses to demote the local administrator or the last
// admin. Refusals for the caller or the local administrator are not audited.
func (s *Service) SetRole(ctx context.Context, caller coreaccess.Caller, email string, role user.Role) (user.User, error) {
	if err := s.AuthorizeAdmin(caller); err != nil {
		return user.User{}, err
	}
	if s.isLocalAdmin(email) && role != user.RoleAdmin {
		return user.User{}, user.ErrCannotDemoteLocalAdmin
	}
	updated, err := s.setRole(ctx, email, role)
	s.record(ctx, coreaudit.ActionUserRoleChange, email, coreaudit.Meta{"role": string(role)}, err)
	return updated, err
}

// Count returns the total number of registered users.
func (s *Service) Count(ctx context.Context) (int, error) {
	if s == nil || s.repo == nil {
		return 0, nil
	}
	return s.repo.Count(ctx)
}

// record writes one directory change to the audit log.
func (s *Service) record(ctx context.Context, action, email string, meta coreaudit.Meta, err error) {
	if s == nil || s.audit == nil {
		return
	}
	target := coreaudit.Target{Type: coreaudit.TargetUser, ID: user.NormalizeEmail(email), Name: user.NormalizeEmail(email)}
	s.audit.Record(ctx, coreaudit.Result(action, target, meta, err))
}

// add stores a new user after checking the email, the role, and that the
// email is not registered yet.
func (s *Service) add(ctx context.Context, email string, role user.Role, addedBy string) (user.User, error) {
	if s == nil || s.repo == nil {
		return user.User{}, user.ErrNotFound
	}
	email = user.NormalizeEmail(email)
	if !emailPattern.MatchString(email) {
		return user.User{}, user.ErrInvalidEmail
	}
	if !role.Valid() {
		return user.User{}, user.ErrInvalidRole
	}
	existing, err := s.repo.Get(ctx, email)
	if err != nil {
		return user.User{}, err
	}
	if existing != nil {
		return user.User{}, user.ErrAlreadyExists
	}
	u := user.User{
		Email:   email,
		Role:    role,
		AddedAt: time.Now().UnixMilli(),
		AddedBy: user.NormalizeEmail(addedBy),
	}
	if err := s.repo.Add(ctx, u); err != nil {
		return user.User{}, err
	}
	return u, nil
}

// remove deletes a registered user unless they are the last admin, revoking
// their identity-keyed resources first.
func (s *Service) remove(ctx context.Context, email string) error {
	if s == nil || s.repo == nil {
		return user.ErrNotFound
	}
	email = user.NormalizeEmail(email)
	if !emailPattern.MatchString(email) {
		return user.ErrInvalidEmail
	}
	existing, err := s.repo.Get(ctx, email)
	if err != nil {
		return err
	}
	if existing == nil {
		return user.ErrNotFound
	}
	if existing.Role == user.RoleAdmin {
		admins, err := s.countAdmins(ctx)
		if err != nil {
			return err
		}
		if admins <= 1 {
			return user.ErrCannotRemoveLastAdmin
		}
	}
	if s.cleanup != nil {
		if err := s.cleanup.CleanupRemovedUser(ctx, email); err != nil {
			return err
		}
	}
	return s.repo.Remove(ctx, email)
}

// setRole changes a registered user's role unless that would demote the last
// admin.
func (s *Service) setRole(ctx context.Context, email string, role user.Role) (user.User, error) {
	if s == nil || s.repo == nil {
		return user.User{}, user.ErrNotFound
	}
	email = user.NormalizeEmail(email)
	if !emailPattern.MatchString(email) {
		return user.User{}, user.ErrInvalidEmail
	}
	if !role.Valid() {
		return user.User{}, user.ErrInvalidRole
	}
	existing, err := s.repo.Get(ctx, email)
	if err != nil {
		return user.User{}, err
	}
	if existing == nil {
		return user.User{}, user.ErrNotFound
	}
	if existing.Role == user.RoleAdmin && role != user.RoleAdmin {
		admins, err := s.countAdmins(ctx)
		if err != nil {
			return user.User{}, err
		}
		if admins <= 1 {
			return user.User{}, user.ErrCannotDemoteLastAdmin
		}
	}
	if err := s.repo.SetRole(ctx, email, role); err != nil {
		return user.User{}, err
	}
	updated := *existing
	updated.Role = role
	return updated, nil
}

// countAdmins returns how many registered users hold the admin role.
func (s *Service) countAdmins(ctx context.Context) (int, error) {
	all, err := s.repo.List(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, u := range all {
		if u.Role == user.RoleAdmin {
			n++
		}
	}
	return n, nil
}

// isLocalAdmin reports whether email is the local administrator.
func (s *Service) isLocalAdmin(email string) bool {
	return s != nil && s.signIn != nil && s.signIn.IsLocalAdmin(email)
}
