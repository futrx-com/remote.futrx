import type {
  ComposerModelOption,
  ComposerProviderOption,
} from "@/modules/harnesses/models/harnessCapabilities.ts";
import type {
  ModelPickerEntry,
  ModelPickerView,
} from "@/modules/chat/models/modelPicker.ts";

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
    current: {
      provider: string;
      model: string;
      options: readonly ComposerModelOption[];
    },
  ): ModelPickerEntry[] {
    return providers.flatMap((provider) => {
      const isCurrent = provider.value === current.provider;
      const options = isCurrent ? current.options : provider.models;
      const missing =
        isCurrent &&
        !!current.model &&
        !options.some((option) => option.value === current.model);
      return [
        ...(missing
          ? [{ value: current.model, label: current.model, custom: true }]
          : []),
        ...options.map((option) => ({
          value: option.value,
          label: option.label,
          custom: false,
        })),
      ].map((option) => ({
        ...option,
        key: this.key(provider.value, option.value),
        provider: provider.value,
        providerLabel: provider.label,
        disabled: !!provider.disabled,
      }));
    });
  }

  /** Restrict every view, including search and favorites, to the selected
   * account's vendor. Auto and single-provider harnesses stay available. */
  forAccounts(
    entries: ModelPickerEntry[],
    vendorFor: (provider: string) => string | undefined,
  ): ModelPickerEntry[] {
    return entries.filter((entry) => {
      const vendor = vendorFor(entry.provider);
      return !vendor || !entry.value || entry.value.startsWith(vendor + "/");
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
        const text =
          `${entry.providerLabel} ${entry.label} ${entry.value}`.toLowerCase();
        return terms.every((term) => text.includes(term));
      });
    }
    return view.kind === "favorites"
      ? entries.filter((entry) => favorites.has(entry.key))
      : entries.filter(
          (entry) => entry.provider === view.provider && !entry.disabled,
        );
  }

  /** The next row for an arrow key, wrapping at either end. */
  step(index: number, delta: number, count: number): number {
    return count === 0 ? 0 : (index + delta + count) % count;
  }

  toggleFavorite(favorites: ReadonlySet<string>, key: string): Set<string> {
    const next = new Set(favorites);
    if (!next.delete(key)) next.add(key);
    return next;
  }
}

export const modelPickerService = new ModelPickerService();
