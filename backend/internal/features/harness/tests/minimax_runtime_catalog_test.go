package tests

import (
	"context"
	"errors"
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/minimax"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
)

func TestMinimaxRuntimeCatalogContainsEveryDiscoveredModel(t *testing.T) {
	env := minimaxNewEnv(t)
	env.api.serveModels(minimaxJSON(`{"data":[{"id":"MiniMax-M3"},{"id":"MiniMax-M2.7"}]}`))
	if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); err != nil {
		t.Fatal(err)
	}
	published := env.assets.catalogs()
	if len(published) != 1 || len(published[0].assets) != 1 {
		t.Fatalf("published = %#v", published)
	}
	asset := published[0].assets[0]
	catalog := minimaxDecodeCatalog(t, asset.Content)
	if len(catalog.Models) != 2 || catalog.Models[0].Slug != "MiniMax-M3" ||
		catalog.Models[1].Slug != "MiniMax-M2.7" || catalog.Models[1].Priority != 1 {
		t.Fatalf("catalog = %#v", catalog.Models)
	}
	if len(catalog.Models[0].SupportedReasoningLevels) != 2 ||
		catalog.Models[0].SupportedReasoningLevels[0].Effort != "none" {
		t.Fatalf("M3 reasoning = %#v", catalog.Models[0].SupportedReasoningLevels)
	}
	if len(catalog.Models[1].SupportedReasoningLevels) != 1 ||
		catalog.Models[1].SupportedReasoningLevels[0].Effort != "high" {
		t.Fatalf("M2.7 reasoning = %#v", catalog.Models[1].SupportedReasoningLevels)
	}

	if asset.Path != minimax.MiniMaxContainerCatalog ||
		asset.HashPath != minimax.MiniMaxContainerCatalogHash {
		t.Fatalf("asset = %#v", asset)
	}
}

// A run whose model list has no MiniMax language model publishes no runtime
// catalog and does not start.
func TestMinimaxRuntimeCatalogRejectsNonLanguageModels(t *testing.T) {
	for _, models := range []string{`{"data":[]}`, `{"data":[{"id":"image-01"}]}`, `{"data":[{"id":"MiniMax-M3 unsafe"}]}`} {
		env := minimaxNewEnv(t)
		env.api.serveModels(minimaxJSON(models))
		if _, err := env.run(context.Background(), service.RunRequest{ProjectID: "project"}, nil); !errors.Is(err, minimax.ErrMiniMaxModelDiscoveryUnavailable) {
			t.Fatalf("models %s unexpectedly accepted: %v", models, err)
		}
		if published := env.assets.catalogs(); len(published) != 0 || env.lxcArgs() != nil {
			t.Fatalf("models %s published %#v", models, published)
		}
	}
}
