package storage

import "github.com/futrx-com/remote.futrx.com/internal/features/projectshare"

// sharesFile is the persisted envelope for a project’s links.
type sharesFile struct {
	Shares    []shareRecord `json:"shares"`
	UpdatedAt int64         `json:"updatedAt"`
}

// shareRecord is the on-disk representation of a preview link.
type shareRecord struct {
	ID        string `json:"id"`
	TokenHash string `json:"tokenHash"`
	Port      int    `json:"port"`
	Label     string `json:"label,omitempty"`
	CreatedBy string `json:"createdBy,omitempty"`
	CreatedAt int64  `json:"createdAt"`
	ExpiresAt int64  `json:"expiresAt"`
	RevokedAt int64  `json:"revokedAt,omitempty"`
}

// shareRecordsFromService maps service records to their JSON representation.
func shareRecordsFromService(records []projectshare.Record) []shareRecord {
	if records == nil {
		return nil
	}
	stored := make([]shareRecord, len(records))
	for index, record := range records {
		stored[index] = shareRecord{
			ID:        string(record.ID),
			TokenHash: record.TokenHash,
			Port:      record.Port,
			Label:     record.Label,
			CreatedBy: record.CreatedBy,
			CreatedAt: record.CreatedAt,
			ExpiresAt: record.ExpiresAt,
			RevokedAt: record.RevokedAt,
		}
	}
	return stored
}

// shareRecordsToService restores the service records from a share file.
func shareRecordsToService(stored []shareRecord) []projectshare.Record {
	if stored == nil {
		return nil
	}
	records := make([]projectshare.Record, len(stored))
	for index, record := range stored {
		records[index] = projectshare.Record{
			ID:        projectshare.ID(record.ID),
			TokenHash: record.TokenHash,
			Port:      record.Port,
			Label:     record.Label,
			CreatedBy: record.CreatedBy,
			CreatedAt: record.CreatedAt,
			ExpiresAt: record.ExpiresAt,
			RevokedAt: record.RevokedAt,
		}
	}
	return records
}
