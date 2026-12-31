// Package types holds what the zz items layers pass to each other.
package types

import "time"

// ZzItem is one zz item.
type ZzItem struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Details   string    `json:"details"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// New is what a device sends to add one. The id lets it send the same one again without it being saved twice.
type New struct {
	ID string `json:"id"`
	Draft
}

// Draft is what the user fills in.
type Draft struct {
	Title   string `json:"title"`
	Details string `json:"details"`
}
