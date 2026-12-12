import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService.ts";

class ModelFavoritesState {
  readFavorites(): Set<string> {
    const stored = browserStorageService.readJson(STORAGE_KEYS.favoriteModels);
    return new Set(
      Array.isArray(stored)
        ? stored.filter((key): key is string => typeof key === "string")
        : [],
    );
  }

  writeFavorites(favorites: ReadonlySet<string>) {
    browserStorageService.writeJson(STORAGE_KEYS.favoriteModels, [
      ...favorites,
    ]);
  }
}

export const modelFavoritesState = new ModelFavoritesState();
