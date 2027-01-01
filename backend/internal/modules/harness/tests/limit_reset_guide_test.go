package tests

import (
	"testing"

	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/claude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/codex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/vendors"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withclaude"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/integration/withcodex"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/module"
)

// TestLimitResetGuidesPointToWhereResetsAreUsed checks which harnesses tell
// users about their vendor's limit resets: Codex, which Remote uses itself,
// has a note without a link, and Claude and GLM link to the vendor.
func TestLimitResetGuidesPointToWhereResetsAreUsed(t *testing.T) {
	guideOf := func(name string, build func(service.HostEnvironment) (module.Factory, error)) module.LimitResetGuide {
		t.Helper()
		factory, err := build(pairedTestHost())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		guide := factory.Descriptor().LimitResetGuide
		if guide == nil || guide.Note == "" {
			t.Fatalf("%s guide = %+v", name, guide)
		}
		return *guide
	}
	if guide := guideOf("Codex", codex.NewFactory); guide.URL != "" {
		t.Errorf("Codex links away from Remote: %+v", guide)
	}
	if guide := guideOf("Claude", claude.NewFactory); guide.URL != "https://claude.ai/settings/usage" {
		t.Errorf("Claude guide = %+v", guide)
	}
	linked := map[string]bool{"glm": true, "glm-cn": true}
	for _, vendor := range vendors.Catalog() {
		if linked[vendor.ID] {
			guideOf(vendor.ID+" in Claude Code", withclaude.NewFactory(vendor))
			guideOf(vendor.ID+" in Codex", withcodex.NewFactory(vendor))
		}
		if (vendor.LimitResetGuide != nil) != linked[vendor.ID] {
			t.Errorf("%s guide = %+v", vendor.ID, vendor.LimitResetGuide)
		}
	}
}
