// The chat the user had open last, so the app can come back to it.
import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";

class LastChatPreference {
  read(): string | undefined {
    return browserStorageService.readString(STORAGE_KEYS.lastChat) || undefined;
  }

  write(id: string): void {
    browserStorageService.writeString(STORAGE_KEYS.lastChat, id);
  }

  clear(): void {
    browserStorageService.removeString(STORAGE_KEYS.lastChat);
  }
}

export const lastChatPreference = new LastChatPreference();
