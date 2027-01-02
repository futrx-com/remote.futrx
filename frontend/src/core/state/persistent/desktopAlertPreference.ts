import { browserStorageService } from "@/core/state/persistent/browserStorageService";

const KEY = "remote.futrx.desktopAlerts";

/** Whether this desktop app shows alerts. They start on. */
export const desktopAlertPreference = {
  enabled: () => browserStorageService.readString(KEY) !== "false",
  setEnabled: (enabled: boolean) =>
    browserStorageService.writeBool(KEY, enabled),
};
