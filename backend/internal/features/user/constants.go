// Package user holds the constants and sentinel errors of the user feature.
// Every layer of the feature imports it.
package user

// Routes of the feature's HTTP API. UserRoute is followed by the escaped email
// of one user, and by RoleSegment to change that user's role.
const (
	UsersRoute  = "/api/admin/users"
	UserRoute   = "/api/admin/users/"
	RoleSegment = "role"
)

// MaxRequestBytes is the largest request body the API reads.
const MaxRequestBytes = 1 << 16

// StorageFile is the directory's single JSON file, directly in DATA_DIR.
const StorageFile = "users.json"

// RoleAdmin is the only base role. A registered user without it holds the
// empty role and gets their access from custom permission roles.
const RoleAdmin = "admin"

// RoleMember is the legacy name of the empty role. It is still accepted as
// input and read back as the empty role.
const RoleMember = "member"

const (
	MethodGoogle   = "google"
	MethodPassword = "password"
)
const (
	// DeliverySent: the SMTP server accepted the message.
	DeliverySent = "sent"
	// DeliveryFailed: an email was attempted and not delivered; the account and
	// its password exist, so the caller must show the password.
	DeliveryFailed = "failed"
	// DeliveryNotConfigured: the server has no SMTP configuration.
	DeliveryNotConfigured = "not_configured"
	// DeliveryNotRequested: the administrator chose not to email.
	DeliveryNotRequested = "not_requested"
)
