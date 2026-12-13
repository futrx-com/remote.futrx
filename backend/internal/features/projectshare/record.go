package projectshare

// Record is the repository-facing state of one public preview link. The
// plaintext token is never stored; TokenHash is its SHA-256 digest.
type Record struct {
	ID        ID
	TokenHash string
	Port      int
	Label     string
	CreatedBy string
	CreatedAt int64
	ExpiresAt int64
	RevokedAt int64
}

// Active reports whether the link can still authorize a visit.
func (r Record) Active(nowMilli int64) bool {
	return r.RevokedAt == 0 && r.ExpiresAt > nowMilli
}

// Metadata returns the public management fields.
func (record Record) Metadata() Metadata {
	return Metadata{
		ID:        record.ID,
		Port:      record.Port,
		Label:     record.Label,
		CreatedBy: record.CreatedBy,
		CreatedAt: record.CreatedAt,
		ExpiresAt: record.ExpiresAt,
	}
}
