package applications

import "slices"

// BlockedRelease is one entry of the marketplace's block list: releases of an
// application that FutrX withdrew, which servers must not run.
type BlockedRelease struct {
	ID string `json:"id"`
	// Versions lists the blocked versions. Empty blocks every version.
	Versions []string `json:"versions,omitempty"`
	// Reason tells administrators why, in one short line. Empty when the list
	// gave no usable one.
	Reason string `json:"reason,omitempty"`
}

// Covers reports whether the entry blocks version of application id.
func (r BlockedRelease) Covers(id, version string) bool {
	return r.ID == id && (len(r.Versions) == 0 || slices.Contains(r.Versions, version))
}
