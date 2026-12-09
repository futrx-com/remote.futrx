import { STORAGE_KEYS } from "../../config/storageKeys.ts";
import type { ComposerModelOption, ComposerProviderOption } from "../../models/agentCapabilities.ts";
import type { ModelPickerEntry, ModelPickerView } from "../../models/modelPicker.ts";
import { browserStorageService } from "../platform/browserStorageService.ts";

// The model picker's rows: what each view and search shows, and which models
// this browser has starred.
class ModelPickerService {
  key(provider: string, value: string): string {
    return JSON.stringify([provider, value]);
  }

  /** Every agent's models, in catalog order. The chat's own agent uses the
   *  live list, and keeps a model it no longer reports. */
  entries(
    providers: readonly ComposerProviderOption[],
    current: { provider: string; model: string; options: readonly ComposerModelOption[] },
  ): ModelPickerEntry[] {
    return providers.flatMap((provider) => {
      const isCurrent = provider.value === current.provider;
      const options = isCurrent ? current.options : provider.models;
      const missing = isCurrent && !!current.model && !options.some((option) => option.value === current.model);
      return [
        ...(missing ? [{ value: current.model, label: current.model, custom: true }] : []),
        ...options.map((option) => ({ value: option.value, label: option.label, custom: false })),
      ].map((option) => ({
        ...option,
        key: this.key(provider.value, option.value),
        provider: provider.value,
        providerLabel: provider.label,
        disabled: !!provider.disabled,
      }));
    });
  }

  /** A search looks across every usable agent, whichever view is open. */
  visible(
    entries: ModelPickerEntry[],
    view: ModelPickerView,
    query: string,
    favorites: ReadonlySet<string>,
  ): ModelPickerEntry[] {
    const terms = query.trim().toLowerCase().split(/\s+/).filter(Boolean);
    if (terms.length > 0) {
      return entries.filter((entry) => {
        if (entry.disabled) return false;
        const text = `${entry.providerLabel} ${entry.label} ${entry.value}`.toLowerCase();
        return terms.every((term) => text.includes(term));
      });
    }
    return view.kind === "favorites"
      ? entries.filter((entry) => favorites.has(entry.key))
      : entries.filter((entry) => entry.provider === view.provider && !entry.disabled);
  }

  /** The next row for an arrow key, wrapping at either end. */
  step(index: number, delta: number, count: number): number {
    return count === 0 ? 0 : (index + delta + count) % count;
  }

  readFavorites(): Set<string> {
    const stored = browserStorageService.readJson(STORAGE_KEYS.favoriteModels);
    return new Set(Array.isArray(stored) ? stored.filter((key): key is string => typeof key === "string") : []);
  }

  toggleFavorite(favorites: ReadonlySet<string>, key: string): Set<string> {
    const next = new Set(favorites);
    if (!next.delete(key)) next.add(key);
    browserStorageService.writeJson(STORAGE_KEYS.favoriteModels, [...next]);
    return next;
  }
}

export const modelPickerService = new ModelPickerService();
