package server

// UpdateKind selects the smallest safe deployment path for a release:
// server.UpdateKindApplication or UpdateKindInfrastructure.
type UpdateKind string
