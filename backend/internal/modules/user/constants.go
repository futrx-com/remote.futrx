// Package user holds the constants and sentinel errors of the user module.
// Every layer of the module imports it.
package user

// Routes of the module's HTTP API. UserRoute is followed by the escaped email
// of one user, and by RoleSegment to change that user's role.
const (
	UsersRoute  = "/api/admin/users"
	UserRoute   = "/api/admin/users/"
	RoleSegment = "role"
)

// Routes every signed-in user may call: NamesRoute answers the display names
// of the addresses in its EmailParam parameters, and OwnNameRoute changes the
// caller's.
const (
	NamesRoute   = "/api/user-names"
	OwnNameRoute = "/api/me/name"
	EmailParam   = "email"
)

// MaxNameLength is the most characters a display name may have.
const MaxNameLength = 80

// MaxNamesPerRequest is the most addresses one NamesRoute request may ask for.
const MaxNamesPerRequest = 100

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
