package constants

// MaxApplicationPackageArchiveBytes bounds disk and network use when staging
// a compressed marketplace release. Extraction has a separate expanded limit.
const MaxApplicationPackageArchiveBytes = 64 << 20
