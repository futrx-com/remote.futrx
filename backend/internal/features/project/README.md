# Project management

The project service owns project identity and metadata, visibility and membership, environment variables, and project lifecycle operations. It coordinates container capabilities supplied at startup and calls chat cleanup before deleting a project. Permission definitions and audit records cover protected operations. Lifecycle changes and setup repairs are serialized per project.

Storage reads and writes the existing `projects/<id>/meta.json`, `projectaccess/<id>.json`, and `projectsecrets/<id>.json` files under the server data directory. Project workspaces have a separate root. Secret changes refresh the private workspace `.env` and propagate to the container environment.

HTTP transport mounts `/api/projects`, `/api/projects/reorder`, and `/api/projects/{id}`. The service checks project membership or administrator access before transport dispatches project-scoped operations, including the usage, share, and applications subroutes wired in `internal/app/project.go`. The auth middleware supplies the caller. The separate `/internal/tls-ask` route checks project preview domains and running application installations for certificate issuance.
