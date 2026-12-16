package options

import (
	"context"
	"encoding/json"
	"slices"

	rbac "github.com/futrx-com/remote.futrx.com/internal/core/access"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/adapter"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/auth"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/storage"
)

// Global exposes only controls explicitly approved for all accounts.
type Global struct {
	catalog    *module.Catalog
	authorizer auth.AccountAuthorizer
	store      storage.OptionStore
}

// OpenGlobal connects the harness catalog and permission policy to persistent settings.
func OpenGlobal(dir string, catalog *module.Catalog, authorizer auth.AccountAuthorizer) *Global {
	return &Global{catalog: catalog, authorizer: authorizer, store: storage.OptionStore{DataDir: dir}}
}

// schema selects controls explicitly enabled for global use.
func (g *Global) schema(id service.ProviderID) (adapter.OptionSet, error) {
	d, ok := g.catalog.Descriptor(string(id))
	if !ok {
		return nil, ErrUnknownHarness
	}
	return slices.DeleteFunc(d.Options, func(o adapter.Option) bool { return !o.Global || o.Type == adapter.OptionSecret }), nil
}

// LaunchValues is the internal reader for ordinary runs. Chat users inherit
// global settings without needing permission to inspect or edit them.
func (g *Global) LaunchValues(ctx context.Context, id service.ProviderID) (adapter.OptionValues, error) {
	schema, err := g.schema(id)
	if err != nil {
		return nil, err
	}
	return g.read(ctx, id, schema)
}

// read ignores retired controls when loading saved overrides.
func (g *Global) read(ctx context.Context, id service.ProviderID, schema adapter.OptionSet) (adapter.OptionValues, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := g.store.Load(id)
	if err != nil {
		return nil, err
	}
	var values adapter.OptionValues
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	// Retired controls must never be forwarded to a newer CLI.
	for key := range values {
		if !slices.ContainsFunc(schema, func(o adapter.Option) bool { return o.ID == key }) {
			delete(values, key)
		}
	}
	if values == nil {
		values = adapter.OptionValues{}
	}
	return values, nil
}

// View returns the public settings and saved values for an authorized manager.
func (g *Global) View(ctx context.Context, id service.ProviderID) (adapter.OptionSet, adapter.OptionValues, error) {
	if err := g.requireManage(ctx); err != nil {
		return nil, nil, err
	}
	schema, err := g.schema(id)
	if err != nil {
		return nil, nil, err
	}
	values, err := g.read(ctx, id, schema)
	return schema, values, err
}

// Replace validates the entire replacement before writing any changes.
func (g *Global) Replace(ctx context.Context, id service.ProviderID, values adapter.OptionValues) error {
	if err := g.requireManage(ctx); err != nil {
		return err
	}
	schema, err := g.schema(id)
	if err != nil {
		return err
	}
	if values == nil {
		return adapter.ErrInvalidOption
	}
	if _, err := schema.Resolve(values); err != nil {
		return err
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	return g.store.Save(id, raw)
}

// requireManage checks platform-wide settings access.
func (g *Global) requireManage(ctx context.Context) error {
	if g.authorizer == nil {
		return rbac.ErrDenied
	}
	return g.authorizer.Require(ctx, rbac.Check{Permission: PermissionManage, Scope: rbac.PlatformScope()})
}
