import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import {
  type UpdateUserSettingsInput,
  type UserSettings,
} from "@/modules/settings/models/settings.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import { normalizeUserSettings } from "@/modules/settings/services/userSettingsNormalizer";

export const settingsApi = {
  fetch: async () =>
    normalizeUserSettings(
      await requestJson<UserSettings>("GET", API_ROUTES.settings),
    ),
  update: async (body: UpdateUserSettingsInput) =>
    normalizeUserSettings(
      await requestJson<UserSettings>("PATCH", API_ROUTES.settings, body),
    ),
};
