import { Linking } from "react-native";
import { Button, Div, Ico, Span } from "@/core/ui/mobile/Dom";
import { useNativePush } from "@/modules/notifications/hooks/useNativePush";

const reasons = {
  unsupported: [
    "Native notifications require the installed app",
    "The browser preview cannot register an iOS or Android device.",
  ],
  "unconfigured-build": [
    "This build has no push configuration",
    "Install a Remote build configured for iOS or Android push delivery.",
  ],
  permission: [
    "Notifications are blocked",
    "Allow Remote to send notifications in this device’s settings.",
  ],
  "server-disabled": [
    "Push notifications are not configured on this server",
    "The server administrator needs to enable push delivery.",
  ],
} as const;

const events = [
  "The agent asks a question and is waiting on your answer",
  "A turn finishes, or a run fails",
  "An application starts work and its turn finishes while you are away",
];

export function NotificationSettings({
  origin,
  account,
}: {
  origin: string;
  account: string;
}) {
  const push = useNativePush(origin, account);
  const enabled = push.status === "on";
  const reason = push.blocker ? reasons[push.blocker] : undefined;
  const waiting = push.status === "loading" || push.busy;

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line bg-tint px-4 py-3">
        <Div className="mt-0.5 grid h-8 w-8 place-items-center rounded-control bg-tint">
          <Ico
            name="Bell"
            className={`h-4 w-4 ${enabled ? "text-accent-blue" : "text-ink-200"}`}
          />
        </Div>
        <Div className="min-w-0 flex-1">
          <Span className="text-[14.5px] font-semibold text-ink-50">
            Push notifications
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Manage alerts for this device.
          </Span>
        </Div>
        {waiting && (
          <Ico
            name="Loader"
            className="mt-2 h-4 w-4 animate-spin text-ink-300"
          />
        )}
      </Div>
      <Div className="gap-4 p-4">
        {reason ? (
          <Div className="flex items-start gap-3 rounded-lg border border-line bg-tint p-3">
            <Ico name="Bell" className="mt-0.5 h-4 w-4 text-ink-300" />
            <Div className="min-w-0 flex-1 gap-1">
              <Span className="text-[13px] text-ink-100">{reason[0]}</Span>
              <Span className="text-xs leading-relaxed text-ink-300">
                {reason[1]}
              </Span>
              {push.blocker === "permission" && (
                <Button
                  onClick={() => void Linking.openSettings()}
                  className="self-start py-2 text-xs text-accent-blue"
                >
                  Open device settings
                </Button>
              )}
            </Div>
          </Div>
        ) : (
          push.status !== "blocked" && (
            <>
              <Div className="gap-1.5">
                {events.map((event, index) => (
                  <Div
                    key={event}
                    className="flex items-start gap-2 text-[12.5px] text-ink-300"
                  >
                    <Div
                      className={`mt-1.5 h-1 w-1 rounded-full ${index ? "bg-ink-400" : "bg-accent-blue"}`}
                    />
                    <Span className="flex-1">{event}</Span>
                  </Div>
                ))}
              </Div>
              <Div className="flex flex-wrap items-center gap-2">
                <Button
                  onClick={() =>
                    void (enabled ? push.disable() : push.enable())
                  }
                  disabled={waiting}
                  className={`flex min-h-9 items-center gap-2 rounded-md px-3.5 text-[13px] font-medium ${enabled ? "border border-line text-ink-100" : "bg-accent-blue text-on-accent"}`}
                >
                  <Ico name="Bell" className="h-3.5 w-3.5" />
                  <Span>
                    {enabled
                      ? "Turn off on this device"
                      : "Turn on for this device"}
                  </Span>
                </Button>
                {enabled && (
                  <Button
                    onClick={() => void push.sendTest()}
                    disabled={push.testing || waiting}
                    className="min-h-9 justify-center rounded-md border border-line px-3.5 text-[13px] text-ink-200"
                  >
                    {push.testing ? "Sending" : "Send a test"}
                  </Button>
                )}
              </Div>
              <Span className="text-[11.5px] leading-relaxed text-ink-400">
                Notifications are per device. Turn them on once on each phone or
                computer you want alerted.
              </Span>
            </>
          )
        )}
        {!!(push.error || push.notice) && (
          <Div
            accessibilityLiveRegion="polite"
            className={`text-xs ${push.error ? "text-accent-red" : "text-accent-green"}`}
          >
            {push.error || push.notice}
          </Div>
        )}
      </Div>
    </Div>
  );
}
