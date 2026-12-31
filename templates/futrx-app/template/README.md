# __NAME__

__DESCRIPTION__

- **Open:** https://__HOST_NAME__--__PORT__.dev.__HOST__ (needs your Remote sign-in)
- **Install:** open that address on your phone or computer and choose Install, or Add to Home Screen in Safari's Share menu.
- **Commands:** `./app help`
- **Your data:** `.data/`, on this server only. `./app backup` makes a copy.

## Made of

Go, SQLite, Preact, TypeScript and Vite. Added packages, and why:

| Package | Why |
|---|---|
| `modernc.org/sqlite` | The database, without needing a C compiler |
| `webpush-go` | Encrypts notifications the way browsers require |
| `coder/websocket` | Connections in both directions. Go has none of its own |
| `preact` | Same code as React at a fraction of the size |
| `lucide-react` | Icons. Only the ones used end up in the app |
