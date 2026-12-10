# Core

Shared mechanisms every feature uses, such as who is calling and how a file is
replaced safely. Core never holds a feature's rules, and it imports only the
standard library, third-party modules, and other core packages.

| Area | Holds |
| --- | --- |
| [access](access/) | `Caller`: who is calling, as services see it |
| [transport](transport/) | `RequireCaller` (the caller the auth middleware recorded, or 401), `DecodeJSON`, `SendJSON`, and `SendErr` |
| [storage](storage/) | `ReplaceFile` and `ReplaceFileWith`: write a temporary file, then rename it over the old one; the private `DirMode` and `FileMode` |

`events` and `config` are created when a feature first needs them.
Move something into core once two features need it, not before. The rules are
in [Backend guardrails](../../GUARDRAILS.md#core).
