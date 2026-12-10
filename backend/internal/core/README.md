# Core

Shared mechanisms every feature uses, such as who is calling and how a file is
replaced safely. Core never holds a feature's rules, and it imports only the
standard library, third-party modules, and other core packages.

| Area | Holds |
| --- | --- |
| [transport](transport/) | The signed-in `Caller` the auth middleware attaches, `DecodeJSON`, `SendJSON`, and `SendErr` |
| [storage](storage/) | `ReplaceFile` and `ReplaceFileWith`: write a temporary file, then rename it over the old one |

`access`, `events`, and `config` are created when a feature first needs them.
Move something into core once two features need it, not before. The rules are
in [Backend guardrails](../../GUARDRAILS.md#core).
