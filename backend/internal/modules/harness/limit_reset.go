package harness

import "slices"

// LimitResets is the usage-limit resets a plan has saved up. Using one
// refills the plan's current windows before their own reset time.
type LimitResets struct {
	// Available is how many resets can be used.
	Available int `json:"available"`
	// Items describes the available resets. The provider may leave it empty
	// or shorter than Available.
	Items []LimitReset `json:"items,omitempty"`
}

// LimitReset is one available reset.
type LimitReset struct {
	// ID is the provider's own name for the reset.
	ID string `json:"id"`
	// Title and Description are the provider's words, empty without any.
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	// ExpiresAt is a Unix second. Zero means it does not expire.
	ExpiresAt int64 `json:"expiresAt,omitempty"`
}

// Clone returns a deep copy of r, or nil when r is nil.
func (r *LimitResets) Clone() *LimitResets {
	if r == nil {
		return nil
	}
	return &LimitResets{Available: r.Available, Items: slices.Clone(r.Items)}
}

// Unexpired returns a copy of r without the resets that expired by now, a
// Unix second, since a reading can be older than their expiry. It returns
// nil when r is nil.
func (r *LimitResets) Unexpired(now int64) *LimitResets {
	current := r.Clone()
	if current == nil {
		return nil
	}
	current.Items = slices.DeleteFunc(current.Items, func(item LimitReset) bool {
		return item.ExpiresAt > 0 && item.ExpiresAt <= now
	})
	current.Available = max(0, current.Available-(len(r.Items)-len(current.Items)))
	return current
}
