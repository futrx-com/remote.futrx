package auth

// LocalAdminCredential is the persisted local administrator email and its
// Argon2id password hash.
type LocalAdminCredential struct {
	Email        string `json:"email"`
	PasswordHash string `json:"passwordHash"`
}
