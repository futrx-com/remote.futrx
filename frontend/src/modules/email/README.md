# email

Outbound email settings: choosing a provider, entering SMTP details, and sending a test message.

## State

[`useEmailSettingsController`](hooks/web/useEmailSettingsController.web.ts) owns form values and request status for the mounted email settings view. The server persists the saved configuration.

## Interfaces

The controller loads settings, saves provider configuration, and sends a test email through [`emailApi.ts`](transport/http/web/emailApi.web.ts).

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
