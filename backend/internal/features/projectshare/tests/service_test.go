package tests

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	configconstants "github.com/futrx-com/remote.futrx.com/internal/config/constants"
	"github.com/futrx-com/remote.futrx.com/internal/features/project"
	projectservice "github.com/futrx-com/remote.futrx.com/internal/features/project/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare/service"
)

const (
	projectOne = projectservice.ID("aaaa1111")
	projectTwo = projectservice.ID("bbbb2222")
	slugOne    = "alpha"
	slugTwo    = "beta"
)

func TestCreateValidatesInput(t *testing.T) {
	tests := []struct {
		name    string
		input   service.CreateInput
		project projectservice.ID
		wantErr error
	}{
		{name: "defaults to 24h", input: service.CreateInput{Port: 3000}, project: projectOne},
		{name: "explicit ttl", input: service.CreateInput{Port: 3000, TTLHours: 168}, project: projectOne},
		{name: "max ttl", input: service.CreateInput{Port: 3000, TTLHours: 720}, project: projectOne},
		{
			name:    "port below range",
			input:   service.CreateInput{Port: 1023},
			project: projectOne,
			wantErr: projectshare.ErrInvalidPort,
		},
		{
			name:    "port above range",
			input:   service.CreateInput{Port: 70000},
			project: projectOne,
			wantErr: projectshare.ErrInvalidPort,
		},
		{
			name:    "browser DevTools port",
			input:   service.CreateInput{Port: configconstants.ProjectPreviewBrowserDevToolsPort},
			project: projectOne,
			wantErr: projectshare.ErrPortNotShareable,
		},
		{
			name:    "ttl below minimum",
			input:   service.CreateInput{Port: 3000, TTLHours: -1},
			project: projectOne,
			wantErr: projectshare.ErrInvalidTTL,
		},
		{
			name:    "ttl above maximum",
			input:   service.CreateInput{Port: 3000, TTLHours: 721},
			project: projectOne,
			wantErr: projectshare.ErrInvalidTTL,
		},
		{
			name:    "unknown project",
			input:   service.CreateInput{Port: 3000},
			project: projectservice.ID("cccc3333"),
			wantErr: project.ErrNotFound,
		},
		{
			name:    "malformed project id",
			input:   service.CreateInput{Port: 3000},
			project: projectservice.ID("nope"),
			wantErr: project.ErrInvalidID,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			svc, _ := newTestService(t)
			created, err := svc.Create(
				context.Background(), test.project, test.input, "Owner@Example.com",
			)
			if test.wantErr != nil {
				if !errors.Is(err, test.wantErr) {
					t.Fatalf("Create error = %v, want %v", err, test.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Create: %v", err)
			}
			if len(created.Token) < 43 {
				t.Fatalf("token length = %d, want at least 43 (32 random bytes)", len(created.Token))
			}
			if created.Slug != slugOne {
				t.Fatalf("slug = %q, want %q", created.Slug, slugOne)
			}
			if created.Metadata.CreatedBy != "owner@example.com" {
				t.Fatalf("createdBy = %q, want it normalized", created.Metadata.CreatedBy)
			}
			wantTTL := projectshare.DefaultTTL
			if test.input.TTLHours != 0 {
				wantTTL = time.Duration(test.input.TTLHours) * time.Hour
			}
			gotTTL := time.UnixMilli(created.Metadata.ExpiresAt).Sub(time.UnixMilli(created.Metadata.CreatedAt))
			if gotTTL != wantTTL {
				t.Fatalf("ttl = %s, want %s", gotTTL, wantTTL)
			}
		})
	}
}

func TestCreateStoresOnlyTheTokenDigest(t *testing.T) {
	svc, repo := newTestService(t)
	created, err := svc.Create(
		context.Background(), projectOne, service.CreateInput{Port: 3000}, "owner@example.com",
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}

	stored := repo.snapshot(projectOne)
	if len(stored) != 1 {
		t.Fatalf("stored %d shares, want 1", len(stored))
	}
	digest := sha256.Sum256([]byte(created.Token))
	if stored[0].TokenHash != hex.EncodeToString(digest[:]) {
		t.Fatalf("tokenHash = %q, want the SHA-256 of the token", stored[0].TokenHash)
	}
	if strings.Contains(repo.encoded(projectOne), created.Token) {
		t.Fatal("the plaintext token reached the store")
	}
}

func TestCreateBoundsLabelAndLinkCount(t *testing.T) {
	svc, _ := newTestService(t)
	created, err := svc.Create(context.Background(), projectOne, service.CreateInput{
		Port:  3000,
		Label: "  client\ndemo" + strings.Repeat("x", projectshare.MaxLabelLength),
	}, "owner@example.com")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if len([]rune(created.Metadata.Label)) > projectshare.MaxLabelLength {
		t.Fatalf("label length = %d, want at most %d", len(created.Metadata.Label), projectshare.MaxLabelLength)
	}
	if strings.ContainsAny(created.Metadata.Label, "\n\r") {
		t.Fatalf("label = %q, want newlines flattened", created.Metadata.Label)
	}

	for i := 1; i < projectshare.MaxPerProject; i++ {
		if _, err := svc.Create(
			context.Background(), projectOne, service.CreateInput{Port: 3000}, "owner@example.com",
		); err != nil {
			t.Fatalf("Create number %d: %v", i+1, err)
		}
	}
	if _, err := svc.Create(
		context.Background(), projectOne, service.CreateInput{Port: 3000}, "owner@example.com",
	); !errors.Is(err, projectshare.ErrTooManyShares) {
		t.Fatalf("Create beyond the cap = %v, want %v", err, projectshare.ErrTooManyShares)
	}
}

func TestValidate(t *testing.T) {
	base := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	now := base
	svc, _ := newTestService(t, service.WithClock(func() time.Time { return now }))

	created, err := svc.Create(
		context.Background(), projectOne, service.CreateInput{Port: 3000}, "owner@example.com",
	)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	otherProject, err := svc.Create(
		context.Background(), projectTwo, service.CreateInput{Port: 3000}, "owner@example.com",
	)
	if err != nil {
		t.Fatalf("Create for second project: %v", err)
	}

	tests := []struct {
		name  string
		slug  string
		port  int
		token string
		at    time.Time
		want  bool
	}{
		{
			name: "matching slug port and token",
			slug: slugOne, port: 3000, token: created.Token, at: base, want: true,
		},
		{name: "wrong port", slug: slugOne, port: 3001, token: created.Token, at: base},
		{name: "wrong slug", slug: slugTwo, port: 3000, token: created.Token, at: base},
		{name: "unknown slug", slug: "ghost", port: 3000, token: created.Token, at: base},
		{name: "empty slug", slug: "", port: 3000, token: created.Token, at: base},
		{name: "empty token", slug: slugOne, port: 3000, token: "", at: base},
		{name: "wrong token", slug: slugOne, port: 3000, token: "not-the-token", at: base},
		{
			name: "another project's token",
			slug: slugOne, port: 3000, token: otherProject.Token, at: base,
		},
		{
			name: "browser DevTools port",
			slug: slugOne, port: configconstants.ProjectPreviewBrowserDevToolsPort, token: created.Token, at: base,
		},
		{
			name: "one second before expiry",
			slug: slugOne, port: 3000, token: created.Token,
			at: base.Add(projectshare.DefaultTTL - time.Second), want: true,
		},
		{
			name: "after expiry",
			slug: slugOne, port: 3000, token: created.Token,
			at: base.Add(projectshare.DefaultTTL + time.Second),
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			now = test.at
			grant, got := svc.Validate(context.Background(), test.slug, test.port, test.token)
			if got != test.want {
				t.Fatalf("Validate(%q, %d) = %v, want %v", test.slug, test.port, got, test.want)
			}
			if got && (grant.ID != created.Metadata.ID || grant.ExpiresAt != created.Metadata.ExpiresAt) {
				t.Fatalf("grant = %#v, want id %q and expiry %d", grant, created.Metadata.ID, created.Metadata.ExpiresAt)
			}
		})
	}
}

func TestRevokeStopsValidationAndListing(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	svc, repo := newTestService(t, service.WithClock(func() time.Time { return now }))
	ctx := context.Background()

	created, err := svc.Create(ctx, projectOne, service.CreateInput{Port: 3000}, "owner@example.com")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if _, ok := svc.Validate(ctx, slugOne, 3000, created.Token); !ok {
		t.Fatal("Validate before revoke = false, want true")
	}
	if !svc.Allows(ctx, slugOne, 3000, created.Metadata.ID) {
		t.Fatal("Allows before revoke = false, want true")
	}

	if err := svc.Revoke(ctx, projectOne, created.Metadata.ID); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	if _, ok := svc.Validate(ctx, slugOne, 3000, created.Token); ok {
		t.Fatal("Validate after revoke = true, want false")
	}
	if svc.Allows(ctx, slugOne, 3000, created.Metadata.ID) {
		t.Fatal("Allows after revoke = true, want false")
	}
	list, err := svc.List(ctx, projectOne)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("List after revoke returned %d shares, want 0", len(list))
	}
	if stored := repo.snapshot(projectOne); len(stored) != 1 || stored[0].RevokedAt != now.UnixMilli() {
		t.Fatalf("stored record after revoke = %#v, want revokedAt stamped", stored)
	}
	if err := svc.Revoke(ctx, projectOne, created.Metadata.ID); !errors.Is(err, projectshare.ErrNotFound) {
		t.Fatalf("second Revoke = %v, want %v", err, projectshare.ErrNotFound)
	}
	if err := svc.Revoke(ctx, projectOne, service.ID("missing")); !errors.Is(err, projectshare.ErrNotFound) {
		t.Fatalf("Revoke of an unknown id = %v, want %v", err, projectshare.ErrNotFound)
	}
}

func TestListReturnsLiveSharesNewestFirst(t *testing.T) {
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	svc, _ := newTestService(t, service.WithClock(func() time.Time { return now }))
	ctx := context.Background()

	short, err := svc.Create(ctx, projectOne, service.CreateInput{Port: 3000, TTLHours: 1}, "owner@example.com")
	if err != nil {
		t.Fatalf("Create short: %v", err)
	}
	now = now.Add(time.Minute)
	long, err := svc.Create(ctx, projectOne, service.CreateInput{Port: 5173, TTLHours: 168}, "owner@example.com")
	if err != nil {
		t.Fatalf("Create long: %v", err)
	}

	list, err := svc.List(ctx, projectOne)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 || list[0].ID != long.Metadata.ID || list[1].ID != short.Metadata.ID {
		t.Fatalf("List = %#v, want the newest first", list)
	}

	now = now.Add(2 * time.Hour)
	list, err = svc.List(ctx, projectOne)
	if err != nil {
		t.Fatalf("List after expiry: %v", err)
	}
	if len(list) != 1 || list[0].ID != long.Metadata.ID {
		t.Fatalf("List after expiry = %#v, want only the 7-day link", list)
	}
}

func newTestService(t *testing.T, options ...service.Option) (*service.Service, *memoryRepo) {
	t.Helper()
	repo := &memoryRepo{shares: map[projectservice.ID][]service.Record{}}
	projects := &fakeProjects{metas: []projectservice.Meta{
		{ID: projectOne, Slug: slugOne},
		{ID: projectTwo, Slug: slugTwo},
	}}
	return service.New(repo, projects, options...), repo
}

type fakeProjects struct {
	metas []projectservice.Meta
}

func (p *fakeProjects) Get(_ context.Context, id projectservice.ID) (projectservice.Meta, error) {
	if !projectservice.ValidID(id) {
		return projectservice.Meta{}, project.ErrInvalidID
	}
	for _, meta := range p.metas {
		if meta.ID == id {
			return meta, nil
		}
	}
	return projectservice.Meta{}, project.ErrNotFound
}

func (p *fakeProjects) GetBySlug(_ context.Context, slug string) (projectservice.Meta, error) {
	for _, meta := range p.metas {
		if meta.Slug == slug {
			return meta, nil
		}
	}
	return projectservice.Meta{}, project.ErrNotFound
}

type memoryRepo struct {
	mu     sync.Mutex
	shares map[projectservice.ID][]service.Record
}

func (r *memoryRepo) List(_ context.Context, projectID projectservice.ID) ([]service.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]service.Record(nil), r.shares[projectID]...), nil
}

func (r *memoryRepo) Update(
	_ context.Context,
	projectID projectservice.ID,
	fn func([]service.Record) ([]service.Record, error),
) ([]service.Record, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	next, err := fn(append([]service.Record(nil), r.shares[projectID]...))
	if err != nil {
		return nil, err
	}
	r.shares[projectID] = next
	return next, nil
}

func (r *memoryRepo) snapshot(projectID projectservice.ID) []service.Record {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]service.Record(nil), r.shares[projectID]...)
}

// encoded renders everything the repository holds, so a test can assert no
// plaintext token is anywhere inside it.
func (r *memoryRepo) encoded(projectID projectservice.ID) string {
	var builder strings.Builder
	for _, record := range r.snapshot(projectID) {
		builder.WriteString(string(record.ID))
		builder.WriteString(record.TokenHash)
		builder.WriteString(record.Label)
		builder.WriteString(record.CreatedBy)
	}
	return builder.String()
}
