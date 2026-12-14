package adapter

// AuthPolicy describes how a CLI can change its login. The platform owns
// scheduling and persistence. Adapters only select a policy and supply the
// provider-specific AccountKeeper and CredentialChecker implementations.
type AuthPolicy struct {
	// Refreshed means a CLI can replace the login while it runs.
	Refreshed bool
	// SeedOnLaunch makes a non-exclusive login available in project terminals.
	SeedOnLaunch bool
	// Exclusive means a refresh can invalidate every other copy of a token.
	// All CLI operations for this account must use one owner at a time.
	Exclusive bool
	// OfflineDiscovery asks for the adapter's built-in catalog without a CLI.
	OfflineDiscovery bool
}

// ManagedOAuth is for saved logins whose CLI may rotate single-use tokens.
// It applies to both credential files and directories.
func ManagedOAuth() AuthPolicy {
	return AuthPolicy{Refreshed: true, Exclusive: true}
}

// FileOAuth is for a CLI that can renew independent copies of its files.
// Never use it when renewal can invalidate another copy.
func FileOAuth() AuthPolicy {
	return AuthPolicy{Refreshed: true}
}

// problems rejects combinations that would let a CLI bypass coordination.
func (p AuthPolicy) problems(name string, method SignInMethod) []string {
	if p.Exclusive && (!p.Refreshed || !method.SavedAccounts || p.SeedOnLaunch ||
		(method.Kind != AuthPastedCode && method.Kind != AuthDeviceCode)) {
		return []string{name + ": exclusive rotation requires a refreshable saved file login without launch seeding"}
	}
	return nil
}
