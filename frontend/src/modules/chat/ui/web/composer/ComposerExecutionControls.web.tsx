import type { CSSProperties, SVGAttributes } from "react";
import { type JSX } from "react";
import { useId, useLayoutEffect, useRef, useState } from "react";
import {
  APPROVAL_POLICY_OPTIONS,
  SANDBOX_POLICY_OPTIONS,
} from "@/modules/chat/constants/chat.ts";
import type { HarnessCapabilityOption } from "@/core/models/harnessCapabilities.ts";
import {
  Brain,
  Check,
  ChevronDown,
  Cpu,
  Lock,
  MessageSquare,
  ShieldCheck,
} from "@/core/ui/web/icons.web.tsx";
import { useDismissOnOutside } from "@/core/hooks/web/useDismissOnOutside.web.ts";
import type {
  ComposerPreferenceActions,
  ComposerPreferences,
} from "@/modules/chat/models/composerPreferences.ts";

interface ExecutionOption<T extends string> {
  value: T;
  label: string;
  shortLabel?: string;
  description?: string;
  details?: readonly string[];
}

function setting<T extends string>(
  label: string,
  Icon: (props: SVGAttributes<SVGSVGElement>) => JSX.Element,
  value: T,
  options: readonly ExecutionOption<T>[],
  onChange: (value: T) => void,
  disabled = false,
) {
  const selected =
    options.find((option) => option.value === value) ?? options[0];
  return {
    label,
    Icon,
    disabled,
    summary: selected?.shortLabel || selected?.label || "Auto",
    options: options.map((option) => ({
      ...option,
      selected: selected === option,
      choose: () => {
        if (option.value !== value) onChange(option.value);
      },
    })),
  };
}

export function ComposerExecutionControls({
  preferences,
  preferenceActions,
  streaming,
  reasoningEffortOptions,
  serviceTierOptions,
  modeOptions,
  supportsExecutionPolicies,
}: {
  preferences: ComposerPreferences;
  preferenceActions: ComposerPreferenceActions;
  streaming: boolean;
  reasoningEffortOptions: readonly ExecutionOption<string>[];
  serviceTierOptions: readonly ExecutionOption<string>[];
  modeOptions: readonly HarnessCapabilityOption[];
  supportsExecutionPolicies: boolean;
}) {
  const settings = [
    setting(
      "Thinking",
      Brain,
      preferences.reasoningEffort,
      reasoningEffortOptions,
      preferenceActions.changeReasoningEffort,
      streaming,
    ),
    setting(
      "Speed",
      Cpu,
      preferences.serviceTier,
      serviceTierOptions,
      preferenceActions.changeServiceTier,
      streaming,
    ),
    setting(
      "Mode",
      MessageSquare,
      preferences.mode,
      modeOptions.length > 1 ? modeOptions : [],
      (mode) => {
        const preset = modeOptions.find((option) => option.value === mode);
        preferenceActions.changeMode(
          mode,
          preset?.model,
          preset?.reasoningEffort,
        );
      },
    ),
    setting(
      "Approvals",
      ShieldCheck,
      preferences.approvalPolicy,
      supportsExecutionPolicies ? APPROVAL_POLICY_OPTIONS : [],
      preferenceActions.changeApprovalPolicy,
      streaming,
    ),
    setting(
      "Sandbox",
      Lock,
      preferences.sandboxPolicy,
      supportsExecutionPolicies ? SANDBOX_POLICY_OPTIONS : [],
      preferenceActions.changeSandboxPolicy,
      streaming,
    ),
  ].filter((item) => item.options.length > 0);
  const [category, setCategory] = useState<string | null>(null);
  const [placement, setPlacement] = useState<CSSProperties | undefined>();
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement | null>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const panelId = useId();
  const active =
    settings.find((item) => item.label === category) ?? settings[0];
  const open = category !== null && active !== undefined;

  useDismissOnOutside(
    open,
    () => {
      if (panelRef.current?.contains(document.activeElement))
        triggerRef.current?.focus();
      setCategory(null);
    },
    rootRef,
  );

  useLayoutEffect(() => {
    if (!open) return;
    function place() {
      const trigger = triggerRef.current?.getBoundingClientRect();
      if (!trigger) return;
      const gap = 8;
      const width = Math.min(440, window.innerWidth - 2 * gap);
      const above = trigger.top - 2 * gap;
      const below = window.innerHeight - trigger.bottom - 2 * gap;
      const opensAbove = above >= below;
      setPlacement({
        width,
        left: Math.max(
          gap,
          Math.min(trigger.left, window.innerWidth - width - gap),
        ),
        top: opensAbove ? undefined : trigger.bottom + gap,
        bottom: opensAbove ? window.innerHeight - trigger.top + gap : undefined,
        maxHeight: Math.min(400, Math.max(0, opensAbove ? above : below)),
      });
    }
    place();
    panelRef.current?.focus({ preventScroll: true });
    window.addEventListener("resize", place);
    return () => window.removeEventListener("resize", place);
  }, [open]);

  return (
    <div
      ref={rootRef}
      className="codex-composer-execution-controls flex min-w-0 max-w-full flex-wrap items-center gap-0.5"
    >
      {settings.map(({ label, Icon, summary }) => (
        <div key={label} className="codex-option-control relative flex-none">
          <button
            type="button"
            aria-label={`${label}: ${summary}`}
            title={`${label}: ${summary}`}
            aria-haspopup="dialog"
            aria-expanded={open && active.label === label}
            aria-controls={open ? panelId : undefined}
            className="inline-flex h-8 items-center gap-1.5 rounded-lg px-2 text-[12.5px] text-ink-300 hover:bg-tint-strong hover:text-ink-100 aria-expanded:bg-tint-active aria-expanded:text-ink-50"
            onClick={(event) => {
              if (!open) triggerRef.current = event.currentTarget;
              setCategory(open && active.label === label ? null : label);
            }}
          >
            <Icon
              className="h-3.5 w-3.5 flex-none opacity-70"
              aria-hidden="true"
            />
            <span className="max-w-[7rem] truncate font-medium">{summary}</span>
            <ChevronDown className="h-3 w-3 flex-none" aria-hidden="true" />
          </button>
        </div>
      ))}
      {open && (
        <div
          id={panelId}
          ref={panelRef}
          role="dialog"
          aria-label="Execution settings"
          tabIndex={-1}
          className="theme-menu-surface fixed z-50 flex flex-col overflow-auto rounded-xl border border-line bg-raised shadow-pop focus:outline-none"
          style={placement}
        >
          <div className="border-b border-line px-3 py-2.5 text-[13px] font-semibold text-ink-50">
            Execution settings
          </div>
          <div
            className="flex flex-none gap-1 overflow-x-auto border-b border-line p-1.5"
            role="group"
            aria-label="Settings categories"
          >
            {settings.map(({ label, Icon }) => (
              <button
                key={label}
                type="button"
                aria-pressed={active.label === label}
                onClick={() => setCategory(label)}
                className="flex min-h-9 flex-none items-center gap-1.5 rounded-md px-2 text-xs font-medium text-ink-300 hover:bg-tint-strong hover:text-ink-50 aria-pressed:bg-tint-active aria-pressed:text-ink-50"
              >
                <Icon className="h-3.5 w-3.5" aria-hidden="true" />
                {label}
              </button>
            ))}
          </div>
          <div
            key={active.label}
            role="group"
            aria-label={active.label}
            className="space-y-0.5 p-1.5"
          >
            {active.disabled && (
              <p className="px-2.5 py-1 text-xs text-ink-300">
                Available when the current reply finishes.
              </p>
            )}
            {active.options.map((option) => (
              <div key={option.value} className="rounded-lg hover:bg-tint">
                <button
                  type="button"
                  aria-pressed={option.selected}
                  disabled={active.disabled}
                  onClick={option.choose}
                  className="flex min-h-11 w-full items-center gap-3 rounded-lg px-2.5 py-1.5 text-start text-ink-100 aria-pressed:bg-tint-active disabled:opacity-60"
                >
                  <span className="min-w-0 flex-1">
                    <span className="block text-[13px] font-medium">
                      {option.label}
                    </span>
                    {option.description && (
                      <span className="mt-0.5 block text-xs text-ink-300">
                        {option.description}
                      </span>
                    )}
                  </span>
                  {option.selected && (
                    <Check
                      className="h-4 w-4 flex-none text-accent-blue"
                      aria-hidden="true"
                    />
                  )}
                </button>
                {!!option.details?.length && (
                  <details className="px-2.5 pb-1 text-xs text-ink-300">
                    <summary className="w-fit cursor-pointer rounded-sm py-1">
                      Details
                      <span className="sr-only"> for {option.label}</span>
                    </summary>
                    <ul className="list-disc space-y-0.5 pb-1 ps-4">
                      {option.details.map((detail) => (
                        <li key={detail}>{detail}</li>
                      ))}
                    </ul>
                  </details>
                )}
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
