# applications

Installs and manages applications: the ones that ship with Remote and the ones an admin uploads. Covers the catalog, package uploads, and which applications are enabled for each project.

## State

Global and project controllers in [`useApplications.ts`](hooks/useApplications.ts) keep catalog, installation, and action status in hook state. The server persists installations. [`useApplicationInstallForm`](hooks/useApplicationInstallForm.ts) owns form input before install.

## Interfaces

Use `useGlobalApplications` for platform administration or `useProjectApplications` for a selected project. [`applicationsApi.ts`](transport/http/applicationsApi.ts) handles platform requests. [`projectApplicationsApi.ts`](transport/http/projectApplicationsApi.ts) handles project installations.

[User documentation](../../../../docs/02-user-guide/09-project-settings.md).

Layer rules are in [the frontend README](../../README.md#inside-a-module).
