import { useMemo, useState } from "react";
import { Modal as NativeModal, Pressable, ScrollView } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectGroup {
  label: string;
  options: readonly SelectOption[];
}

/** A theme-aware single-choice picker for settings and forms. */
export function Select({
  value,
  options,
  groups,
  onChange,
  ariaLabel,
  title,
  className = "",
  wrapperClass = "w-full",
  disabled = false,
  placeholder,
}: {
  value: string;
  options?: readonly SelectOption[];
  groups?: readonly SelectGroup[];
  onChange: (value: string) => void;
  ariaLabel: string;
  title?: string;
  className?: string;
  wrapperClass?: string;
  disabled?: boolean;
  placeholder?: string;
}) {
  const theme = useTheme();
  const [open, setOpen] = useState(false);
  const sections = useMemo(
    () => groups ?? [{ label: "", options: options ?? [] }],
    [groups, options],
  );
  const selected = sections
    .flatMap((section) => section.options)
    .find((option) => option.value === value);

  return (
    <Div className={`relative min-w-0 ${wrapperClass}`}>
      <Button
        label={ariaLabel}
        accessibilityRole="combobox"
        accessibilityState={{ expanded: open, disabled }}
        disabled={disabled}
        onClick={() => setOpen(true)}
        className={`flex h-full min-h-9 w-full min-w-0 items-center justify-between gap-2 rounded-control border border-line bg-inset px-2.5 text-[13px] text-ink-100 ${className}`}
      >
        <Span className="min-w-0 flex-1 truncate">
          {selected?.label ?? placeholder ?? "Choose…"}
        </Span>
        <Ico name="ChevronDown" className="h-4 w-4 flex-none text-ink-400" />
      </Button>

      <NativeModal
        visible={open}
        transparent
        animationType="fade"
        onRequestClose={() => setOpen(false)}
      >
        <Div
          className="flex-1 items-center justify-center bg-black/55 p-4"
          style={themeVars[theme === palette.dark ? "dark" : "light"]}
        >
          <Pressable
            className="absolute inset-0"
            accessibilityLabel={`Dismiss ${ariaLabel}`}
            onPress={() => setOpen(false)}
          />
          <Div
            accessibilityViewIsModal
            accessibilityLabel={title ?? ariaLabel}
            className="max-h-72 w-full max-w-[420px] overflow-hidden rounded-lg border border-line bg-surface p-1"
          >
            <ScrollView>
              {sections.map((section, sectionIndex) => (
                <Div key={section.label || sectionIndex}>
                  {!!section.label && (
                    <Span className="px-2.5 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-wide text-ink-400">
                      {section.label}
                    </Span>
                  )}
                  {section.options.map((option) => {
                    const isSelected = option.value === value;
                    return (
                      <Button
                        key={option.value}
                        accessibilityRole="menuitem"
                        accessibilityState={{
                          selected: isSelected,
                          disabled: option.disabled,
                        }}
                        disabled={option.disabled}
                        onClick={() => {
                          onChange(option.value);
                          setOpen(false);
                        }}
                        className="flex min-h-11 items-center gap-2 rounded-md px-2.5 text-[13px] text-ink-200"
                      >
                        <Span className="min-w-0 flex-1 truncate">
                          {option.label}
                        </Span>
                        {isSelected && (
                          <Ico
                            name="Check"
                            className="h-3.5 w-3.5 flex-none text-accent-blue"
                          />
                        )}
                      </Button>
                    );
                  })}
                </Div>
              ))}
            </ScrollView>
          </Div>
        </Div>
      </NativeModal>
    </Div>
  );
}
