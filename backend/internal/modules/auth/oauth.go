package auth

// OAuthConfig holds the persisted Google OAuth client ID and secret.
type OAuthConfig struct {
	GoogleClientID     string `json:"googleClientId"`
	GoogleClientSecret string `json:"googleClientSecret"`
}
