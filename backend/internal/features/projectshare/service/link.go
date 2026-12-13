package service

import (
	"net/url"
	"strconv"

	"github.com/futrx-com/remote.futrx.com/internal/features/projectshare"
)

// CreateInput is the application input for a new share link.
type CreateInput struct {
	Port     int
	TTLHours int
	Label    string
}

// AuthorizationGrant is the minimum information the edge needs after a
// plaintext token has been validated.
type AuthorizationGrant struct {
	ID        projectshare.ID
	ExpiresAt int64
}

// Created carries the one and only copy of the plaintext token alongside the
// management metadata and the project slug the link belongs to.
type Created struct {
	Metadata projectshare.Metadata
	Token    string
	Slug     string
}

// PreviewURL builds the initial preview link carrying the token issued by Create.
func (c Created) PreviewURL(publicHost string) string {
	if c.Slug == "" || publicHost == "" {
		return ""
	}
	return "https://" + c.Slug + "--" + strconv.Itoa(c.Metadata.Port) + ".dev." + publicHost +
		"/?" + projectshare.QueryParam + "=" + url.QueryEscape(c.Token)
}
