package service

import "github.com/futrx-com/remote.futrx.com/internal/features/projectshare"

// activeOnly collects links that are live at the given time.
func activeOnly(shares []projectshare.Record, nowMilli int64) []projectshare.Record {
	live := make([]projectshare.Record, 0, len(shares))
	for _, candidate := range shares {
		if candidate.Active(nowMilli) {
			live = append(live, candidate)
		}
	}
	return live
}
