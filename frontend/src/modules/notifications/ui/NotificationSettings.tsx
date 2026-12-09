import type { PushBlocker } from "@/modules/notifications/models/push.ts";
import type { PushNotifications } from "@/modules/notifications/hooks/usePushNotifications.ts";
import { Bell, BellOff, Check, Loader, Smartphone } from "@/core/ui/icons.tsx";

// Each blocker gets copy the user can act on, or an honest explanation that
// they cannot.
const blockerCopy: Record<PushBlocker, { title: string; detail: string }> = {
  unsupported: {
    title: "This browser cannot receive notifications",
    detail:
      "It does not support service workers or the Push API. Try a recent Chrome, Edge, Firefox, or Safari.",
  },
  "install-required": {
    title: "Add remote to your Home Screen first",
    detail:
      "On iPhone and iPad, notifications only work for installed web apps. Tap Share, then “Add to Home Screen”, and open remote from there.",
  },
  denied: {
    title: "Notifications are blocked",
    detail:
      "This site's notification permission was denied. Re-allow it in your browser's site settings, then reload this page.",
  },
  "server-disabled": {
    title: "Push notifications are not configured on this server",
    detail:
      "The server could not create its Web Push signing key. Check the backend logs for a line starting with “push:”.",
  },
};

export function NotificationSettings({ push }: { push: PushNotifications }) {
  const enabled = push.status === "on";

  return (
    <section class="overflow-hidden rounded-card border border-line bg-surface">
      <header class="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div class="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
          {enabled ? (
            <Bell class="w-4 h-4 text-accent-blue" />
          ) : (
            <BellOff class="w-4 h-4 text-ink-200" />
          )}
        </div>
        <div class="flex-1 min-w-0">
          <div class="text-[14.5px] font-semibold text-ink-50">
            Push notifications
          </div>
          <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            Manage alerts for this browser.
          </div>
        </div>
        {(push.status === "loading" || push.busy) && (
          <Loader class="w-4 h-4 mt-2 text-ink-300 animate-spin" />
        )}
      </header>

      <div class="p-4 space-y-4">
        {push.status === "blocked" && push.blocker ? (
          <div class="rounded-lg border border-line bg-tint p-3 flex items-start gap-3">
            <Smartphone class="w-4 h-4 mt-0.5 flex-none text-ink-300" />
            <div class="min-w-0">
              <div class="text-[13px] text-ink-100">
                {blockerCopy[push.blocker].title}
              </div>
              <p class="text-[12px] text-ink-300 mt-1 leading-relaxed">
                {blockerCopy[push.blocker].detail}
              </p>
            </div>
          </div>
        ) : (
          <>
            <ul class="space-y-1.5 text-[12.5px] text-ink-300">
              <li class="flex items-start gap-2">
                <span class="mt-1.5 w-1 h-1 rounded-full bg-accent-blue flex-none" />
                The agent asks a question and is waiting on your answer
              </li>
              <li class="flex items-start gap-2">
                <span class="mt-1.5 w-1 h-1 rounded-full bg-ink-400 flex-none" />
                A turn finishes, or a run fails
              </li>
              <li class="flex items-start gap-2">
                <span class="mt-1.5 w-1 h-1 rounded-full bg-ink-400 flex-none" />
                An application starts work and its turn finishes while you are
                away
              </li>
            </ul>

            <div class="flex flex-wrap items-center gap-2">
              <button
                type="button"
                disabled={push.busy || push.status === "loading"}
                onClick={() => void (enabled ? push.disable() : push.enable())}
                class={`h-9 px-3.5 rounded-md text-[13px] font-medium transition inline-flex items-center gap-2
                        disabled:opacity-60 disabled:cursor-wait ${
                          enabled
                            ? "border border-line text-ink-100 hover:bg-tint-strong"
                            : "bg-accent-blue text-on-accent hover:brightness-110"
                        }`}
              >
                {enabled ? (
                  <BellOff class="w-3.5 h-3.5" />
                ) : (
                  <Bell class="w-3.5 h-3.5" />
                )}
                {enabled
                  ? "Turn off on this device"
                  : "Turn on for this device"}
              </button>

              {enabled && (
                <button
                  type="button"
                  disabled={push.testing}
                  onClick={() => void push.sendTest()}
                  class="h-9 px-3.5 rounded-md text-[13px] border border-line text-ink-200
                         hover:text-ink-50 hover:bg-tint-strong transition
                         disabled:opacity-60 disabled:cursor-wait"
                >
                  {push.testing ? "Sending" : "Send a test"}
                </button>
              )}
            </div>

            <p class="text-[11.5px] text-ink-400 leading-relaxed">
              Notifications are per device — turn them on once on each phone or
              computer you want alerted. Nothing is sent while you are already
              looking at that chat.
            </p>
          </>
        )}

        <div class="text-[12px] empty:hidden" role="status">
          {push.error ? (
            <span class="text-accent-red">{push.error}</span>
          ) : push.notice ? (
            <span class="inline-flex items-center gap-1 text-accent-green">
              <Check class="w-3.5 h-3.5" /> {push.notice}
            </span>
          ) : enabled ? (
            <span class="inline-flex items-center gap-1 text-accent-green">
              <Check class="w-3.5 h-3.5" /> On for this device
            </span>
          ) : null}
        </div>
      </div>
    </section>
  );
}
