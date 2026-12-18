import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { Check, ChevronDown } from "@/core/ui/web/icons.web.tsx";
import { useDismissOnOutside } from "@/core/hooks/web/useDismissOnOutside.web.ts";

export interface SelectOption {
  value: string;
  label: string;
  disabled?: boolean;
}

export interface SelectGroup {
  label: string;
  options: readonly SelectOption[];
}

function lastEnabledIndex(options: readonly SelectOption[]): number {
  for (let index = options.length - 1; index >= 0; index--) {
    if (!options[index].disabled) return index;
  }
  return -1;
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
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const typeaheadRef = useRef("");
  const typeaheadTimerRef = useRef<number | null>(null);
  const [open, setOpen] = useState(false);
  const [activeIndex, setActiveIndex] = useState(-1);
  const [openAbove, setOpenAbove] = useState(false);

  const sections = useMemo(
    () => groups ?? [{ label: "", options: options ?? [] }],
    [groups, options],
  );
  const flattened = useMemo(
    () => sections.flatMap((section) => section.options),
    [sections],
  );
  const selectedIndex = flattened.findIndex((option) => option.value === value);
  const selectedOption = flattened[selectedIndex];
  const listboxId = `select-listbox-${useId()}`;

  const close = useCallback(() => setOpen(false), []);
  useDismissOnOutside(open, close, rootRef);

  const openAt = useCallback(
    (index: number) => {
      const bounds = triggerRef.current?.getBoundingClientRect();
      const below = bounds ? window.innerHeight - bounds.bottom : 0;
      const above = bounds?.top ?? 0;
      setOpenAbove(below < 240 && above > below);
      const start = index >= 0 ? index : 0;
      const option = flattened[start];
      const firstEnabled = flattened.findIndex((item) => !item.disabled);
      setActiveIndex(
        option && !option.disabled ? start : Math.max(firstEnabled, 0),
      );
      setOpen(true);
    },
    [flattened],
  );

  const choose = useCallback(
    (option: SelectOption) => {
      if (option.disabled) return;
      onChange(option.value);
      setOpen(false);
      triggerRef.current?.focus();
    },
    [onChange],
  );

  function moveActive(direction: 1 | -1) {
    if (flattened.length === 0) return;
    let next = activeIndex;
    for (let attempt = 0; attempt < flattened.length; attempt++) {
      next = (next + direction + flattened.length) % flattened.length;
      if (!flattened[next].disabled) {
        setActiveIndex(next);
        return;
      }
    }
  }

  function onKeyDown(event: ReactKeyboardEvent) {
    if (disabled) return;
    if (!open) {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        openAt(selectedIndex);
      } else if (event.key === "Enter" || event.key === " ") {
        event.preventDefault();
        openAt(selectedIndex);
      } else if (event.key === "Home" || event.key === "End") {
        event.preventDefault();
        const index =
          event.key === "Home"
            ? flattened.findIndex((option) => !option.disabled)
            : lastEnabledIndex(flattened);
        openAt(index);
      }
      return;
    }

    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      moveActive(event.key === "ArrowDown" ? 1 : -1);
    } else if (event.key === "Home" || event.key === "End") {
      event.preventDefault();
      const index =
        event.key === "Home"
          ? flattened.findIndex((option) => !option.disabled)
          : lastEnabledIndex(flattened);
      if (index >= 0) setActiveIndex(index);
    } else if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      const option = flattened[activeIndex];
      if (option) choose(option);
    } else if (event.key.length === 1 && !event.ctrlKey && !event.metaKey) {
      typeaheadRef.current += event.key.toLocaleLowerCase();
      if (typeaheadTimerRef.current !== null)
        window.clearTimeout(typeaheadTimerRef.current);
      typeaheadTimerRef.current = window.setTimeout(() => {
        typeaheadRef.current = "";
        typeaheadTimerRef.current = null;
      }, 700);
      const start = Math.max(activeIndex + 1, 0);
      const ordered = [...flattened.slice(start), ...flattened.slice(0, start)];
      const match = ordered.find(
        (option) =>
          !option.disabled &&
          option.label.toLocaleLowerCase().startsWith(typeaheadRef.current),
      );
      if (match) setActiveIndex(flattened.indexOf(match));
    }
  }

  const activeOptionId =
    open && activeIndex >= 0 ? `${listboxId}-option-${activeIndex}` : undefined;

  useEffect(() => {
    if (!activeOptionId) return;
    document
      .getElementById(activeOptionId)
      ?.scrollIntoView({ block: "nearest" });
  }, [activeOptionId]);

  useEffect(
    () => () => {
      if (typeaheadTimerRef.current !== null)
        window.clearTimeout(typeaheadTimerRef.current);
    },
    [],
  );

  return (
    <div
      ref={rootRef}
      className={`relative min-w-0 ${wrapperClass}`}
      onKeyDown={onKeyDown}
      onBlur={(event) => {
        const next = event.relatedTarget as Node | null;
        if (!next || !event.currentTarget.contains(next)) close();
      }}
    >
      <button
        ref={triggerRef}
        type="button"
        role="combobox"
        aria-label={ariaLabel}
        aria-expanded={open}
        aria-controls={listboxId}
        aria-haspopup="listbox"
        aria-activedescendant={activeOptionId}
        title={title}
        disabled={disabled}
        onClick={() => (open ? close() : openAt(selectedIndex))}
        className={`flex h-full min-h-9 w-full min-w-0 items-center justify-between gap-2 rounded-control border border-line bg-inset px-2.5 text-left text-[13px] text-ink-100 transition-colors hover:border-line-strong focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent-blue disabled:cursor-not-allowed disabled:opacity-50 ${className}`}
      >
        <span className="min-w-0 flex-1 truncate">
          {selectedOption?.label ?? placeholder ?? "Choose…"}
        </span>
        <ChevronDown
          className={`h-4 w-4 flex-none text-ink-400 transition-transform ${open ? "rotate-180" : ""}`}
          aria-hidden="true"
        />
      </button>

      {open && (
        <div
          id={listboxId}
          role="listbox"
          aria-label={ariaLabel}
          className={`absolute inset-x-0 z-50 max-h-72 min-w-full overflow-y-auto rounded-lg border border-line bg-surface p-1 shadow-xl ${openAbove ? "bottom-full mb-1" : "top-full mt-1"}`}
        >
          {sections.map((section, sectionIndex) => {
            const previousCount = sections
              .slice(0, sectionIndex)
              .reduce((count, item) => count + item.options.length, 0);
            return (
              <div
                key={section.label || sectionIndex}
                role={section.label ? "group" : undefined}
                aria-label={section.label || undefined}
              >
                {section.label && (
                  <div className="px-2.5 pb-1 pt-2 text-[10px] font-semibold uppercase tracking-wide text-ink-400">
                    {section.label}
                  </div>
                )}
                {section.options.map((option, optionIndex) => {
                  const index = previousCount + optionIndex;
                  const selected = option.value === value;
                  const active = index === activeIndex;
                  return (
                    <div
                      key={option.value}
                      id={`${listboxId}-option-${index}`}
                      role="option"
                      aria-selected={selected}
                      aria-disabled={option.disabled || undefined}
                      onMouseDown={(event) => event.preventDefault()}
                      onMouseEnter={() => {
                        if (!option.disabled) setActiveIndex(index);
                      }}
                      onClick={() => choose(option)}
                      className={`flex min-h-9 cursor-pointer items-center gap-2 rounded-md px-2.5 text-[13px] ${
                        option.disabled
                          ? "cursor-not-allowed text-ink-500"
                          : active
                            ? "bg-tint-strong text-ink-50"
                            : "text-ink-200 hover:bg-tint-strong hover:text-ink-50"
                      }`}
                    >
                      <span className="min-w-0 flex-1 truncate">
                        {option.label}
                      </span>
                      {selected && (
                        <Check className="h-3.5 w-3.5 flex-none text-accent-blue" />
                      )}
                    </div>
                  );
                })}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
