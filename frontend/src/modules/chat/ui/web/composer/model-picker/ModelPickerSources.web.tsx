import { Loader, Lock, RotateCcw, Star } from "@/core/ui/web/icons.web.tsx";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.web.tsx";
import type { ModelPickerView } from "@/modules/chat/models/web/modelPicker.web.ts";
import type { ComposerProviderOption } from "@/modules/harnesses/models/web/harnessCapabilities.web.ts";

export function ModelPickerSources({
  providerOptions,
  view,
  searching,
  refreshing,
  onShow,
  onRefresh,
}: {
  providerOptions: readonly ComposerProviderOption[];
  view: ModelPickerView;
  searching: boolean;
  refreshing: boolean;
  onShow: (view: ModelPickerView) => void;
  onRefresh: () => Promise<void>;
}) {
  return (
    <nav class="model-picker-sources no-scrollbar" aria-label="Model sources">
      <button
        type="button"
        class="model-picker-source"
        aria-pressed={!searching && view.kind === "favorites"}
        onClick={() => onShow({ kind: "favorites" })}
        aria-label="Favorite models"
        title="Favorite models"
      >
        <Star class="h-5 w-5" aria-hidden="true" />
        <span>Favorites</span>
      </button>
      {[...providerOptions]
        .sort(
          (left, right) => Number(!!left.disabled) - Number(!!right.disabled),
        )
        .map((option) => (
          <button
            key={option.value}
            type="button"
            class="model-picker-source"
            aria-pressed={
              !searching &&
              view.kind === "provider" &&
              view.provider === option.value
            }
            onClick={() => onShow({ kind: "provider", provider: option.value })}
            aria-label={
              option.disabled ? `${option.label} (unavailable)` : option.label
            }
            title={
              option.disabled
                ? `${option.label}: ${option.disabledReason || "Unavailable"}`
                : option.label
            }
          >
            <ProviderIcon provider={option.value} class="h-5 w-5" />
            <span class="max-w-full truncate">{option.label}</span>
            {option.disabled && (
              <Lock
                class="absolute top-1 right-1 h-2.5 w-2.5"
                aria-hidden="true"
              />
            )}
          </button>
        ))}
      <button
        type="button"
        class="model-picker-source ml-auto disabled:opacity-50 md:ml-0 md:mt-auto"
        onClick={() => void onRefresh()}
        disabled={refreshing}
        aria-label={refreshing ? "Refreshing models" : "Refresh models"}
        title={refreshing ? "Refreshing models" : "Refresh models"}
      >
        {refreshing ? (
          <Loader class="h-4 w-4 motion-safe:animate-spin" aria-hidden="true" />
        ) : (
          <RotateCcw class="h-4 w-4" aria-hidden="true" />
        )}
        <span>Refresh</span>
      </button>
    </nav>
  );
}
