import { useState } from "preact/hooks";
import { modelPickerService } from "@/modules/chat/services/web/modelPickerService.web.ts";
import { modelFavoritesState } from "@/modules/chat/state/persistent/web/modelFavoritesState.web.ts";

export function useModelPicker() {
  const [favorites, setFavorites] = useState(() =>
    modelFavoritesState.readFavorites(),
  );

  function toggleFavorite(key: string) {
    setFavorites((current) => {
      const next = modelPickerService.toggleFavorite(current, key);
      modelFavoritesState.writeFavorites(next);
      return next;
    });
  }

  return { modelPickerService, favorites, toggleFavorite };
}
