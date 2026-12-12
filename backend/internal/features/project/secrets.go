package project

// Secret is one per-project environment variable. Stored on the host and
// injected as `--env KEY=VALUE` when running provider commands inside the
// project's container. Never synced into the container's filesystem.
type Secret struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	UpdatedAt int64  `json:"updatedAt"`
}
