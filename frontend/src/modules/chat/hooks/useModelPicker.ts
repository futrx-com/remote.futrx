import { modelPickerService } from "@/modules/chat/services/modelPickerService.ts";
import { modelFavoritesState } from "@/modules/chat/state/persistent/modelFavoritesState.ts";

const modelPicker = { modelPickerService, modelFavoritesState };

export function useModelPicker() {
  return modelPicker;
}
