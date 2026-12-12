# Project preview share links

A project member or administrator can create a time-limited link for one preview host and port. The service generates a random bearer token, returns it once in the creation URL, and stores its SHA-256 digest. It checks expiry, revocation, and reserved ports on first and repeat visits.

The project router checks membership and delegates GET and POST on `/api/projects/{id}/shares` and DELETE on `/api/projects/{id}/shares/{shareId}` to the feature handler. The `previewaccess` feature's forward-auth check consumes the service to exchange the initial token for a signed cookie and check that cookie against the current link on subsequent requests.

Storage keeps links in `<dataDir>/projectshares/<projectID>.json` with private file permissions, atomic replacement, and a lock per project. The service looks up projects by ID and slug. The application catalog supplies the current reserved application ports.
