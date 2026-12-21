package service

import "encoding/json"

// CapabilitySource records where a provider's capability catalog came from:
// CapabilitySourceLive when read from the installed CLI, or
// CapabilitySourceFallback when using built-in defaults or a previous snapshot.
// Non-live catalogs are cached for a shorter time.
type CapabilitySource string

// CapabilityOption is the provider-neutral shape used by reasoning-effort,
// service-tier (speed), and provider-native mode selectors.
type CapabilityOption struct {
	Value           string          `json:"value"`
	Label           string          `json:"label"`
	Description     string          `json:"description,omitempty"`
	Model           string          `json:"model,omitempty"`
	ReasoningEffort string          `json:"reasoningEffort,omitempty"`
	Raw             json.RawMessage `json:"raw,omitempty"`
}

// ModelCapability keeps controls next to the model that supports them. Some
// providers only publish provider-wide controls; their adapter expands those
// controls onto each returned model before exposing the catalog.
type ModelCapability struct {
	// Zero indicates the model list did not report a context window.
	ContextWindowTokens    int                `json:"contextWindowTokens,omitempty"`
	ID                     string             `json:"id"`
	Label                  string             `json:"label"`
	Description            string             `json:"description,omitempty"`
	ProviderDefault        bool               `json:"providerDefault,omitempty"`
	ReasoningEfforts       []CapabilityOption `json:"reasoningEfforts"`
	DefaultReasoningEffort string             `json:"defaultReasoningEffort,omitempty"`
	ServiceTiers           []CapabilityOption `json:"serviceTiers"`
	DefaultServiceTier     string             `json:"defaultServiceTier,omitempty"`
	InputModalities        []string           `json:"inputModalities,omitempty"`
	SupportsPersonality    bool               `json:"supportsPersonality,omitempty"`
	MultiAgentVersion      string             `json:"multiAgentVersion,omitempty"`
	Hidden                 bool               `json:"hidden,omitempty"`
	ModelSpecialty         string             `json:"modelSpecialty,omitempty"`
	Upgrade                string             `json:"upgrade,omitempty"`
	UpgradeInfo            json.RawMessage    `json:"upgradeInfo,omitempty"`
	AvailabilityNux        json.RawMessage    `json:"availabilityNux,omitempty"`
	Raw                    json.RawMessage    `json:"raw,omitempty"`
}

// CapabilityAuthentication describes how a provider signs in, as shown to
// clients: the auth mode, optional instructions, whether a signed-in provider
// lets the user past the onboarding access gate, and API-key setup details
// when the provider accepts a key.
type CapabilityAuthentication struct {
	Mode                string                          `json:"mode"`
	Instructions        string                          `json:"instructions,omitempty"`
	SatisfiesAccessGate bool                            `json:"satisfiesAccessGate"`
	APIKey              *CapabilityAPIKeyAuthentication `json:"apiKey,omitempty"`
}

// CapabilityPairing names the CLI family and the model vendor of a
// provider that runs one harness's CLI against a third-party vendor's
// models, such as Claude Code with MiniMax's.
type CapabilityPairing struct {
	Family      string `json:"family"`
	FamilyLabel string `json:"familyLabel"`
	Vendor      string `json:"vendor"`
}

// CapabilityAPIKeyAuthentication tells clients where to create an API key for
// a provider (URL and link label) and how to label the credential input.
type CapabilityAPIKeyAuthentication struct {
	CreateURL       string `json:"createUrl"`
	CreateLabel     string `json:"createLabel"`
	CredentialLabel string `json:"credentialLabel"`
}

// CapabilitySessionSupport reports whether a provider can resume an existing
// native session and whether it can fork one into a new session.
type CapabilitySessionSupport struct {
	Resume bool `json:"resume"`
	Fork   bool `json:"fork"`
}

// CapabilityFeatures lists the optional harness features a provider supports:
// session resume and fork, how it invokes skills, application tools,
// execution policies, and how streamed output should be presented.
type CapabilityFeatures struct {
	Sessions              CapabilitySessionSupport `json:"sessions"`
	Skills                string                   `json:"skills"`
	ApplicationTools      bool                     `json:"applicationTools"`
	ExecutionPolicies     bool                     `json:"executionPolicies"`
	StreamingPresentation string                   `json:"streamingPresentation"`
}

// Capabilities is the normalized catalog returned by every harness adapter.
// Warning is intentionally concise and must not contain raw provider output.
type Capabilities struct {
	Provider          ProviderID               `json:"provider"`
	Label             string                   `json:"label"`
	Default           bool                     `json:"default,omitempty"`
	ExecutionScopes   []string                 `json:"executionScopes,omitempty"`
	Authentication    CapabilityAuthentication `json:"authentication"`
	Features          CapabilityFeatures       `json:"features"`
	Pairing           *CapabilityPairing       `json:"pairing,omitempty"`
	Version           string                   `json:"version,omitempty"`
	Source            CapabilitySource         `json:"source"`
	Warning           string                   `json:"warning,omitempty"`
	UnavailableReason string                   `json:"unavailableReason,omitempty"`
	Models            []ModelCapability        `json:"models"`
	Modes             []CapabilityOption       `json:"modes"`
	DefaultMode       RunMode                  `json:"defaultMode,omitempty"`
	// RefreshPending allows clients to retry discovery once a busy login is free.
	RefreshPending bool `json:"refreshPending,omitempty"`
}

// CapabilityRequest holds the parameters of one capability discovery call.
type CapabilityRequest struct {
	// ContainerName scopes discovery to the project computer and therefore to
	// its installed CLI, credentials, and account entitlements. Empty means the
	// provider should inspect the host CLI.
	ContainerName string
}

// Clone returns a copy whose provider-owned metadata can be mutated without
// changing the source catalog.
func (capabilities Capabilities) Clone() Capabilities {
	cloned := capabilities
	cloned.ExecutionScopes = append([]string(nil), capabilities.ExecutionScopes...)
	cloned.Modes = cloneCapabilityOptions(capabilities.Modes)
	cloned.Models = make([]ModelCapability, len(capabilities.Models))
	for index, model := range capabilities.Models {
		cloned.Models[index] = cloneModelCapability(model)
	}
	return cloned
}

// cloneModelCapability returns a deep copy of model whose slices and raw JSON
// fields share no storage with the original.
func cloneModelCapability(model ModelCapability) ModelCapability {
	cloned := model
	cloned.Raw = append([]byte(nil), model.Raw...)
	cloned.UpgradeInfo = append([]byte(nil), model.UpgradeInfo...)
	cloned.AvailabilityNux = append([]byte(nil), model.AvailabilityNux...)
	cloned.InputModalities = append([]string(nil), model.InputModalities...)
	cloned.ReasoningEfforts = cloneCapabilityOptions(model.ReasoningEfforts)
	cloned.ServiceTiers = cloneCapabilityOptions(model.ServiceTiers)
	return cloned
}

// cloneCapabilityOptions returns a copy of options, including each option's
// Raw JSON, so the copy can be changed without affecting the source. An empty
// input yields nil.
func cloneCapabilityOptions(options []CapabilityOption) []CapabilityOption {
	cloned := append([]CapabilityOption(nil), options...)
	for index := range cloned {
		cloned[index].Raw = append([]byte(nil), options[index].Raw...)
	}
	return cloned
}
