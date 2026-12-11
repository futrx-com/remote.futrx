package service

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

// active reports whether the link can still authorize a visit.
func (r Record) active(nowMilli int64) bool {
	return r.RevokedAt == 0 && r.ExpiresAt > nowMilli
}

// activeOnly collects links that are live at the given time.
func activeOnly(shares []Record, nowMilli int64) []Record {
	live := make([]Record, 0, len(shares))
	for _, candidate := range shares {
		if candidate.active(nowMilli) {
			live = append(live, candidate)
		}
	}
	return live
}

// metadata returns the public management fields.
func (record Record) metadata() Metadata {
	return Metadata{
		ID:        record.ID,
		Port:      record.Port,
		Label:     record.Label,
		CreatedBy: record.CreatedBy,
		CreatedAt: record.CreatedAt,
		ExpiresAt: record.ExpiresAt,
	}
}
