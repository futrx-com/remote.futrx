# Email

## Owns

The server's single SMTP account and every email the server sends through it:

- The SMTP configuration: host, port, TLS mode (`starttls`, `implicit`, or
  `none`), authentication (`plain`, `login`, or `none`), username, password,
  and sender address. A configuration is validated, then verified against the
  live server, and only saved when both pass, so a bad edit never breaks a
  working setup. Credentials are never allowed over a plaintext connection.
- The `Mailer`, through which other modules compose branded emails (heading,
  text, button, list, key/value, code, divider, and note blocks) and send them
  to an address or to a user by key. Every email is rendered twice, as HTML
  and as plain text, from the same blocks. Background sends are bounded to
  `MaxConcurrentSends` SMTP sessions and `DeliveryTimeout` each; with no
  configuration saved, ordinary mail is logged (with the address masked) and
  dropped, while mail marked `Required` fails with `ErrNotConfigured`.
- Who may change it: only administrators may read, change, test, or remove
  the configuration. The service makes that decision; the handler only reads
  who is calling from the auth middleware's record and maps errors to status
  codes.

## Storage

One JSON file, `DATA_DIR/smtp.json` (mode 0600, record version 2), replaced
through a temporary file. A missing file means email is not configured. The
password is stored here and never returned by the API, which only reports
`passwordConfigured`.

## Routes

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/admin/email` | The configuration without its password, or `configured: false` |
| `PUT` | `/api/admin/email` | Validate, verify, and save a configuration; an omitted password keeps the stored one |
| `DELETE` | `/api/admin/email` | Remove the configuration (idempotent) |
| `POST` | `/api/admin/email/test` | Send a test email to the address in the body |

Status codes: 401 without a session, 403 "admin only" for non-administrators,
400 for an invalid or unrecognized value, 409 when email is not configured,
and 502 when the SMTP server refuses.

## Integrations

`integration/smtp` speaks SMTP over plaintext, STARTTLS, or implicit TLS with
PLAIN, LOGIN, or no authentication, and builds the MIME message with the
branded logo embedded inline under `LogoContentID`. It implements the
service's `Sender`. Its dialers cannot be replaced from outside the package,
so no caller can skip certificate verification; its tests talk to a fake SMTP
server on 127.0.0.1.

## Depends on

- `core/access` and `core/transport`: the signed-in caller, JSON decoding,
  and responses.
- `core/storage`: replacing `smtp.json` through a temporary file.
- `internal/modules/user`: `UserDirectory` (`service/user_directory.go`)
  resolves user keys to addresses through the user service, which the wiring
  passes in. It is the `Directory` the `Mailer` uses.
- The wiring passes the SMTP integration the module's `SMTPDialTimeout`.
