package projectshare

import "time"

const (
	// QueryParam carries the preview token on a visitor’s first request.
	QueryParam = "share"
	// RouteSegment identifies share management in the project router.
	RouteSegment = "shares"
	// DefaultTTL applies when a caller omits the lifetime.
	DefaultTTL = 24 * time.Hour
	// MinTTL prevents creation of an already-useless grant.
	MinTTL = time.Hour
	// MaxTTL bounds how long an unauthenticated grant may survive.
	MaxTTL = 30 * 24 * time.Hour

	// TokenBytes is the token entropy before base64 encoding.
	TokenBytes = 32
	// MaxLabelLength bounds the operator's reminder text.
	MaxLabelLength = 80
	// MaxPerProject bounds the live grants owned by one project.
	MaxPerProject = 50
)
