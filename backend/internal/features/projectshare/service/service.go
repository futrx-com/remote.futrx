package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/storage"
)

// Service is the policy layer over share links: it mints tokens, bounds their
// lifetime, and answers the edge's "may this anonymous request through?"
// question.
type Service struct {
	repo          Repository
	projects      Projects
	now           func() time.Time
	protectedPort func(int) bool
}

// Repository is the storage port for per-project share links. Implementations
// persist atomically and serialize concurrent callers per project.
type Repository interface {
	List(ctx context.Context, projectID projectshare.ProjectID) ([]projectshare.Record, error)
	// Update hands the project's stored links to fn and persists whatever fn
	// returns. fn runs while the project's records are locked, so callers can
	// read-modify-write without racing another request.
	Update(
		ctx context.Context,
		projectID projectshare.ProjectID,
		fn func([]projectshare.Record) ([]projectshare.Record, error),
	) ([]projectshare.Record, error)
}

// Projects is the lookup the share service needs into the project directory:
// creation resolves an ID to its slug, and edge authorization resolves a
// preview hostname's slug back to the project holding the links.
type Projects interface {
	Get(ctx context.Context, id project.ID) (project.Meta, error)
	GetBySlug(ctx context.Context, slug string) (project.Meta, error)
}

// Option customizes a Service at construction.
type Option func(*Service)

var _ Repository = (*storage.Store)(nil)

// Open opens the share-link files in dataDir and returns a Service over them
// and the project directory. The wiring calls it; tests may use New.
func Open(dataDir string, projects Projects, options ...Option) (*Service, error) {
	store, err := storage.New(dataDir)
	if err != nil {
		return nil, fmt.Errorf("init project shares store: %w", err)
	}
	return New(store, projects, options...), nil
}

// New constructs the share service with a project directory and repository.
func New(repo Repository, projects Projects, options ...Option) *Service {
	service := &Service{repo: repo, projects: projects, now: time.Now}
	for _, option := range options {
		option(service)
	}
	return service
}

// WithClock replaces the wall clock, so expiry behavior is testable.
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

// WithProtectedPort reserves ports declared by installed application catalogs
// from anonymous preview sharing. The callback is evaluated at each request so
// uploaded package changes take effect without rebuilding the share service.
func WithProtectedPort(protected func(int) bool) Option {
	return func(s *Service) { s.protectedPort = protected }
}

// ShareablePort checks both platform and catalog reservations for this port.
func (s *Service) ShareablePort(port int) error {
	if err := ShareablePort(port); err != nil {
		return err
	}
	if s != nil && s.protectedPort != nil && s.protectedPort(port) {
		return projectshare.ErrPortNotShareable
	}
	return nil
}

// Create mints one share link for a project's preview port. The plaintext
// token is returned exactly once; only its digest reaches the store.
func (s *Service) Create(
	ctx context.Context,
	projectID projectshare.ProjectID,
	input CreateInput,
	createdBy string,
) (Created, error) {
	if s == nil || s.repo == nil {
		return Created{}, projectshare.ErrUnavailable
	}
	if !project.ValidID(projectID) {
		return Created{}, project.ErrInvalidID
	}
	if err := s.ShareablePort(input.Port); err != nil {
		return Created{}, err
	}
	ttl, err := resolveTTL(input.TTLHours)
	if err != nil {
		return Created{}, err
	}
	project, err := s.projects.Get(ctx, projectID)
	if err != nil {
		return Created{}, err
	}

	token, err := newToken()
	if err != nil {
		return Created{}, err
	}
	id, err := newID()
	if err != nil {
		return Created{}, err
	}

	now := s.now()
	record := projectshare.Record{
		ID:        id,
		TokenHash: hashToken(token),
		Port:      input.Port,
		Label:     sanitizeLabel(input.Label),
		CreatedBy: strings.ToLower(strings.TrimSpace(createdBy)),
		CreatedAt: now.UnixMilli(),
		ExpiresAt: now.Add(ttl).UnixMilli(),
	}

	if _, err := s.repo.Update(ctx, projectID, func(stored []projectshare.Record) ([]projectshare.Record, error) {
		live := activeOnly(stored, now.UnixMilli())
		if len(live) >= projectshare.MaxPerProject {
			return nil, projectshare.ErrTooManyShares
		}
		return append(live, record), nil
	}); err != nil {
		return Created{}, err
	}

	return Created{Metadata: record.Metadata(), Token: token, Slug: project.Slug}, nil
}

// List returns the project's still-usable links, newest first. Expired and
// revoked records are storage detail and never surface.
func (s *Service) List(ctx context.Context, projectID projectshare.ProjectID) ([]projectshare.Metadata, error) {
	if s == nil || s.repo == nil {
		return nil, projectshare.ErrUnavailable
	}
	if !project.ValidID(projectID) {
		return nil, project.ErrInvalidID
	}
	if _, err := s.projects.Get(ctx, projectID); err != nil {
		return nil, err
	}
	stored, err := s.repo.List(ctx, projectID)
	if err != nil {
		return nil, err
	}
	live := activeOnly(stored, s.now().UnixMilli())
	sort.SliceStable(live, func(i, j int) bool {
		return live[i].CreatedAt > live[j].CreatedAt
	})
	metadata := make([]projectshare.Metadata, 0, len(live))
	for _, record := range live {
		metadata = append(metadata, record.Metadata())
	}
	return metadata, nil
}

// Revoke closes one link immediately. Revoking an already-revoked or expired
// link reports projectshare.ErrNotFound, so the caller sees the same outcome as a bad id.
func (s *Service) Revoke(ctx context.Context, projectID projectshare.ProjectID, id projectshare.ID) error {
	if s == nil || s.repo == nil {
		return projectshare.ErrUnavailable
	}
	if !project.ValidID(projectID) {
		return project.ErrInvalidID
	}
	if id == "" {
		return projectshare.ErrNotFound
	}
	if _, err := s.projects.Get(ctx, projectID); err != nil {
		return err
	}
	now := s.now().UnixMilli()
	_, err := s.repo.Update(ctx, projectID, func(stored []projectshare.Record) ([]projectshare.Record, error) {
		next := make([]projectshare.Record, len(stored))
		copy(next, stored)
		for index := range next {
			if next[index].ID != id || !next[index].Active(now) {
				continue
			}
			next[index].RevokedAt = now
			return next, nil
		}
		return nil, projectshare.ErrNotFound
	})
	return err
}

// Validate answers the first hop of edge authorization: does this plaintext
// token grant access to exactly this preview host and port?
func (s *Service) Validate(
	ctx context.Context,
	slug string,
	port int,
	token string,
) (AuthorizationGrant, bool) {
	if s == nil || s.repo == nil || token == "" {
		return AuthorizationGrant{}, false
	}
	if err := s.ShareablePort(port); err != nil {
		return AuthorizationGrant{}, false
	}
	shares, ok := s.sharesForSlug(ctx, slug)
	if !ok {
		return AuthorizationGrant{}, false
	}
	digest := hashToken(token)
	now := s.now().UnixMilli()
	for _, candidate := range shares {
		if candidate.Port != port || !candidate.Active(now) {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(candidate.TokenHash), []byte(digest)) == 1 {
			return AuthorizationGrant{ID: candidate.ID, ExpiresAt: candidate.ExpiresAt}, true
		}
	}
	return AuthorizationGrant{}, false
}

// Allows answers the repeat-visit hop: the visitor already exchanged a token
// for a signed cookie, so only the link's continued existence is in question.
// Re-reading the store here is what makes Revoke take effect immediately.
func (s *Service) Allows(ctx context.Context, slug string, port int, id projectshare.ID) bool {
	if s == nil || s.repo == nil || id == "" {
		return false
	}
	if err := s.ShareablePort(port); err != nil {
		return false
	}
	shares, ok := s.sharesForSlug(ctx, slug)
	if !ok {
		return false
	}
	now := s.now().UnixMilli()
	for _, candidate := range shares {
		if candidate.ID == id && candidate.Port == port && candidate.Active(now) {
			return true
		}
	}
	return false
}

// sharesForSlug loads the links belonging to the project named by a preview host.
func (s *Service) sharesForSlug(ctx context.Context, slug string) ([]projectshare.Record, bool) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" || s.projects == nil {
		return nil, false
	}
	project, err := s.projects.GetBySlug(ctx, slug)
	if err != nil {
		return nil, false
	}
	shares, err := s.repo.List(ctx, project.ID)
	if err != nil {
		return nil, false
	}
	return shares, true
}

// resolveTTL applies the default lifetime or checks the requested duration.
func resolveTTL(hours int) (time.Duration, error) {
	if hours == 0 {
		return projectshare.DefaultTTL, nil
	}
	ttl := time.Duration(hours) * time.Hour
	if ttl < projectshare.MinTTL || ttl > projectshare.MaxTTL {
		return 0, projectshare.ErrInvalidTTL
	}
	return ttl, nil
}

// hashToken returns the SHA-256 digest kept in a share record.
func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// newToken generates the bearer token returned at creation.
func newToken() (string, error) {
	buf := make([]byte, projectshare.TokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// newID generates the identifier used to manage a link.
func newID() (projectshare.ID, error) {
	buf := make([]byte, 8)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return projectshare.ID(hex.EncodeToString(buf)), nil
}

// sanitizeLabel keeps operator notes to a single printable line so they stay
// safe to render and cheap to store.
func sanitizeLabel(label string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, label)
	cleaned = strings.TrimSpace(cleaned)
	runes := []rune(cleaned)
	if len(runes) > projectshare.MaxLabelLength {
		cleaned = strings.TrimSpace(string(runes[:projectshare.MaxLabelLength]))
	}
	return cleaned
}
