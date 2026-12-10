package constants

// MaxApplicationPackageArchiveBytes caps a package archive: a marketplace
// release is refused while it downloads once it grows past this, and the
// package store refuses a larger one outright.
const MaxApplicationPackageArchiveBytes = 64 << 20
