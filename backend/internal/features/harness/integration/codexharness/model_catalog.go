package codexharness

import (
	"encoding/json"
	"errors"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service"
	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/provisioning"
)

// CatalogModel is one model a harness that runs Codex against another
// vendor publishes in its runtime model catalog: its ID, description,
// reasoning levels and default, whether it summarizes its reasoning, its
// base instructions, and whether it takes images. Without reasoning levels
// or a default, Codex leaves reasoning to the vendor.
type CatalogModel struct {
	ID                 string
	Description        string
	ReasoningLevels    []CatalogReasoningLevel
	DefaultReasoning   service.ReasoningEffort
	ReasoningSummaries bool
	BaseInstructions   string
	Images             bool
}

// CatalogReasoningLevel is a reasoning effort a catalog model supports.
type CatalogReasoningLevel struct {
	Effort      service.ReasoningEffort `json:"effort"`
	Description string                  `json:"description"`
}

// runtimeModelCatalog is the model catalog file Codex loads through
// model_catalog_json.
type runtimeModelCatalog struct {
	Models []runtimeModel `json:"models"`
}

// runtimeModel is one model entry in the Codex runtime catalog. A nil
// DefaultReasoningLevel is null: no reasoning effort is sent.
type runtimeModel struct {
	Slug                       string                   `json:"slug"`
	DisplayName                string                   `json:"display_name"`
	Description                string                   `json:"description"`
	DefaultReasoningLevel      *service.ReasoningEffort `json:"default_reasoning_level"`
	SupportedReasoningLevels   []CatalogReasoningLevel  `json:"supported_reasoning_levels"`
	ShellType                  string                   `json:"shell_type"`
	Visibility                 string                   `json:"visibility"`
	SupportedInAPI             bool                     `json:"supported_in_api"`
	Priority                   int                      `json:"priority"`
	BaseInstructions           string                   `json:"base_instructions"`
	SupportsReasoningSummaries bool                     `json:"supports_reasoning_summaries"`
	DefaultReasoningSummary    string                   `json:"default_reasoning_summary"`
	SupportVerbosity           bool                     `json:"support_verbosity"`
	TruncationPolicy           runtimeTruncationPolicy  `json:"truncation_policy"`
	SupportsParallelToolCalls  bool                     `json:"supports_parallel_tool_calls"`
	ExperimentalSupportedTools []string                 `json:"experimental_supported_tools"`
	InputModalities            []string                 `json:"input_modalities"`
}

// runtimeTruncationPolicy is how Codex truncates tool output for a runtime
// catalog model: by Mode, such as bytes, up to Limit.
type runtimeTruncationPolicy struct {
	Mode  string `json:"mode"`
	Limit int    `json:"limit"`
}

// ModelCatalog returns the JSON runtime model catalog of models, in order,
// for Codex's model_catalog_json. It fails for an empty list or a model
// whose ID is not a normalized model ID.
func ModelCatalog(models []CatalogModel) ([]byte, error) {
	if len(models) == 0 {
		return nil, errors.New("a model catalog needs a model")
	}
	entries := make([]runtimeModel, len(models))
	for index, model := range models {
		if model.ID == "" || service.NormalizeModelID(model.ID) != model.ID {
			return nil, errors.New("a model catalog needs normalized model IDs")
		}
		var reasoning *service.ReasoningEffort
		if model.DefaultReasoning != "" {
			effort := model.DefaultReasoning
			reasoning = &effort
		}
		levels := model.ReasoningLevels
		if levels == nil {
			levels = []CatalogReasoningLevel{}
		}
		modalities := []string{"text"}
		if model.Images {
			modalities = append(modalities, "image")
		}
		entries[index] = runtimeModel{
			Slug:                       model.ID,
			DisplayName:                model.ID,
			Description:                model.Description,
			DefaultReasoningLevel:      reasoning,
			SupportedReasoningLevels:   levels,
			ShellType:                  "shell_command",
			Visibility:                 "list",
			SupportedInAPI:             true,
			Priority:                   index,
			BaseInstructions:           model.BaseInstructions,
			SupportsReasoningSummaries: model.ReasoningSummaries,
			DefaultReasoningSummary:    "none",
			SupportVerbosity:           false,
			TruncationPolicy:           runtimeTruncationPolicy{Mode: "bytes", Limit: 10_000},
			SupportsParallelToolCalls:  true,
			ExperimentalSupportedTools: []string{},
			InputModalities:            modalities,
		}
	}
	return json.Marshal(runtimeModelCatalog{Models: entries})
}

// CatalogAsset returns the runtime asset that publishes content as the
// model catalog in home, the CLI home in the container, beside the hash
// that tells whether it changed.
func CatalogAsset(content []byte, home string) provisioning.RuntimeAsset {
	return provisioning.RuntimeAsset{
		Content:       content,
		Path:          home + "/" + catalogFile,
		HashPath:      home + "/" + catalogHashFile,
		Mode:          provisioning.DefaultRuntimeAssetFileMode,
		Directory:     home,
		DirectoryMode: provisioning.DefaultRuntimeAssetDirectoryMode,
	}
}

// CatalogPath returns where CatalogAsset publishes the catalog in home.
func CatalogPath(home string) string {
	return home + "/" + catalogFile
}
