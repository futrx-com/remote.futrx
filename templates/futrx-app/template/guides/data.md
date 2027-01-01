# Data

## Accepting files

1. A `routes.Raw` address. Limit the size with `http.MaxBytesReader` and read with `r.MultipartReader()`, so a file is never whole in memory.
2. Take the type from the first bytes. Never trust the sent name or type, and never use the name as a path.
3. Write to a temporary name in the same folder, `Sync`, rename to the id, then add the row. If the row fails, remove the file.
4. Send it back with `Content-Disposition: attachment`, except pictures and PDFs, and `Cache-Control: private, max-age=31536000, immutable`.
5. Phone photos are large and turned. Make small copies for lists in a second process (`process.Self`).
6. On the screen: `pickFiles()` from `core/platform/files.ts` and `upload()` from `core/transport/request.ts`. Files need a connection.

`.data/files` is not in the nightly copies. Add a job that copies it, or tell the user.

## Tables

- One module owns a table. Others ask that module.
- Times in UTC, as text that sorts. A day the user means is saved as a date.
- Money in the smallest whole unit.
- Ask before deleting. What matters is marked as deleted and removed a month later.

## On the device

- Phones can clear it, and an installed iPhone app doesn't share it with Safari. Say so when something is kept only there.
- `localStorage` is for a few words, `device-store.ts` for more.
- The device makes the id of what it adds, so sending twice saves once.
- For changing things offline, send what changed instead of the whole thing, and agree with the user who wins.
