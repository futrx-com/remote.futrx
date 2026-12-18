import type { AppearanceTheme } from "@/modules/settings/models/settings.ts";
import { Check, Loader, Monitor, Moon, Sun } from "@/core/ui/web/icons.web.tsx";

const options: Array<{
  theme: AppearanceTheme;
  label: string;
  Icon: typeof Monitor;
}> = [
  { theme: "system", label: "System", Icon: Monitor },
  { theme: "dark", label: "Dark", Icon: Moon },
  { theme: "light", label: "Light", Icon: Sun },
];

export function AppearanceSettings({
  theme,
  loading,
  saving,
  error,
  onThemeChange,
}: {
  theme: AppearanceTheme;
  loading: boolean;
  saving: boolean;
  error: string | null;
  onThemeChange: (theme: AppearanceTheme) => void;
}) {
  return (
    <section className="overflow-hidden rounded-card border border-line bg-surface">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint text-ink-300">
          <Monitor className="h-4 w-4" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="text-[14.5px] font-semibold text-ink-50">
            Color theme
          </div>
          <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            Choose a theme or follow your device setting.
          </div>
        </div>
        {(loading || saving) && (
          <Loader className="w-4 h-4 mt-2 text-ink-300 animate-spin" />
        )}
      </header>

      <div className="p-4 space-y-3">
        <div
          className="grid grid-cols-3 gap-2 sm:gap-3"
          role="group"
          aria-label="Theme"
        >
          {options.map(({ theme: optionTheme, label, Icon }) => {
            const selected = optionTheme === theme;
            return (
              <button
                key={optionTheme}
                type="button"
                disabled={loading || saving}
                onClick={() => onThemeChange(optionTheme)}
                className="settings-theme-option disabled:cursor-wait"
                aria-pressed={selected}
              >
                <span
                  className="settings-theme-preview"
                  data-theme-choice={optionTheme}
                  aria-hidden="true"
                >
                  <span />
                  <span />
                </span>
                <span className="flex items-center gap-1.5 text-xs font-medium">
                  <Icon className="hidden sm:block h-3.5 w-3.5 flex-none" />
                  {label}
                  {selected && (
                    <Check className="ml-auto h-3.5 w-3.5 flex-none text-accent-blue" />
                  )}
                </span>
              </button>
            );
          })}
        </div>

        <div className="min-h-5 text-[12px]" role="status">
          {error ? (
            <span className="text-accent-red">{error}</span>
          ) : loading ? (
            <span className="text-ink-300">Loading theme…</span>
          ) : saving ? (
            <span className="text-ink-300">Saving</span>
          ) : null}
        </div>
      </div>
    </section>
  );
}
