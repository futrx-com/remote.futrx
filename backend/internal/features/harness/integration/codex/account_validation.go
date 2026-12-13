package codex

import "strings"

// accountReadResponse is the Codex app server's account/read result: the
// signed-in account, if any, and whether OpenAI auth is required.
type accountReadResponse struct {
	Account *struct {
		Type     string `json:"type"`
		Email    string `json:"email"`
		PlanType string `json:"planType"`
	} `json:"account"`
	RequiresOpenAIAuth bool `json:"requiresOpenaiAuth"`
}

// codexAuthModeFromRaw returns the lowercased auth_mode of a decoded auth.json
// and whether the login uses an API key: auth_mode "apikey", or no auth_mode
// and an OPENAI_API_KEY field.
func codexAuthModeFromRaw(raw map[string]any) (string, bool) {
	mode, _ := raw["auth_mode"].(string)
	mode = strings.TrimSpace(strings.ToLower(mode))
	if mode == "" {
		_, usesAPIKey := raw["OPENAI_API_KEY"]
		return mode, usesAPIKey
	}
	return mode, mode == "apikey"
}
