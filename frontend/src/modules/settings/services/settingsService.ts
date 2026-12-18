import { settingsApi } from "@/modules/settings/transport/settingsApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const settingsService = {
  fetch: settingsApi.fetch.bind(settingsApi),
  update: settingsApi.update.bind(settingsApi),
};
