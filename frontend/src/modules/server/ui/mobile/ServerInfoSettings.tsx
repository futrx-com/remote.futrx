import { View } from "react-native";
import { useBytes } from "@/core/hooks/useBytes.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile";
import type { Glyph } from "@/core/ui/mobile/Controls";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { Field } from "@/core/ui/mobile/Field.tsx";
import { Section } from "@/core/ui/mobile/Section.tsx";
import type { ServerInfo } from "@/modules/server/models/serverInfo.ts";

export function ServerInfoSettings({
  currentEmail,
  isAdmin,
  info,
  loading,
  refreshing,
  error,
  onRefresh,
}: {
  currentEmail: string;
  isAdmin: boolean;
  info: ServerInfo | null;
  loading: boolean;
  refreshing: boolean;
  error: string | null;
  onRefresh: () => Promise<void>;
}) {
  const { formatUnixDateTime, formatServerUptime } = useTimeFormat();
  const { formatBytesRounded } = useBytes();
  const { origin } = useMobileRemote();

  if (loading && info == null) {
    return (
      <Div className="flex items-center justify-center gap-2 rounded-card border border-line bg-surface px-4 py-12 text-[13px] text-ink-300">
        <Ico name="Loader" className="h-4 w-4" />
        <Span>Loading parent server resources…</Span>
      </Div>
    );
  }

  if (info == null) {
    return (
      <Div className="rounded-lg border border-accent-red/25 bg-accent-red/[0.06] p-4">
        <Div className="flex items-start gap-2.5 text-[13px] text-accent-red">
          <Ico name="AlertCircle" className="mt-0.5 h-4 w-4" />
          <Span className="flex-1">
            Could not load server information{error ? `: ${error}` : "."}
          </Span>
        </Div>
        <Button
          onClick={() => void onRefresh()}
          className="mt-3 min-h-9 self-start justify-center rounded-md bg-tint-strong px-3 text-[13px] text-ink-100"
        >
          Try again
        </Button>
      </Div>
    );
  }

  const account = currentEmail || "Signed-in user";
  const access = isAdmin ? "Administrator" : "User";

  return (
    <Div className="gap-4">
      <Div className="overflow-hidden rounded-card border border-line bg-surface">
        <Div className="flex items-start gap-3 px-4 py-3">
          <Div className="mt-0.5 grid h-8 w-8 place-items-center rounded-control bg-tint">
            <Ico name="Server" className="h-4 w-4 text-ink-200" />
          </Div>
          <Div className="min-w-0 flex-1">
            <Div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <Span className="text-[14.5px] font-semibold text-ink-50">
                {info.host.hostname || "Parent server"}
              </Span>
              {!!info.host.appVersion && (
                <Span className="rounded border border-line bg-tint px-1.5 py-0.5 font-mono text-[11px] text-ink-300">
                  {info.host.appVersion}
                </Span>
              )}
              <Span className="text-[11px] text-accent-green">Connected</Span>
            </Div>
            <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
              Live host resources · updated{" "}
              {formatUnixDateTime(info.collectedAt, "Unavailable")}
            </Span>
          </Div>
          <Button
            label="Refresh server information"
            onClick={() => void onRefresh()}
            disabled={refreshing}
            className="flex min-h-9 items-center gap-2 rounded-md px-2.5 text-xs text-ink-200"
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
            <Span>Refresh</Span>
          </Button>
        </Div>
        {!!error && (
          <Div
            accessibilityRole="alert"
            className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2 text-xs text-accent-red"
          >
            The last refresh failed: {error}
          </Div>
        )}
      </Div>

      <Div className="gap-3 sm:flex-row sm:flex-wrap">
        <ResourceCard
          label="CPU usage"
          value={formatPercent(info.cpu.usagePercent)}
          detail={`${info.cpu.logicalCores} logical cores`}
          percent={info.cpu.usagePercent}
          icon="Activity"
        />
        <ResourceCard
          label="Memory usage"
          value={formatPercent(info.memory.usagePercent)}
          detail={`${formatBytesRounded(info.memory.usedBytes)} of ${formatBytesRounded(info.memory.totalBytes)}`}
          percent={info.memory.usagePercent}
          icon="Server"
        />
        <ResourceCard
          label="Storage usage"
          value={formatPercent(info.storage.usagePercent)}
          detail={`${formatBytesRounded(info.storage.usedBytes)} of ${formatBytesRounded(info.storage.totalBytes)}`}
          percent={info.storage.usagePercent}
          icon="Server"
        />
        <ResourceCard
          label="Network transfer"
          value={`↓ ${formatBytesRounded(info.network.receivedBytes)}`}
          detail={`↑ ${formatBytesRounded(info.network.sentBytes)} sent since boot`}
          icon="Activity"
        />
      </Div>

      <Section title="Host" icon="Server">
        <Div className="flex flex-wrap">
          <Field
            variant="cell"
            label="Server URL"
            value={origin() || "—"}
            mono
          />
          <Field
            variant="cell"
            label="Hostname"
            value={info.host.hostname || "—"}
            mono
          />
          <Field
            variant="cell"
            label="Operating system"
            value={info.host.platform || info.host.os}
          />
          <Field
            variant="cell"
            label="Architecture"
            value={info.host.architecture}
            mono
          />
          <Field
            variant="cell"
            label="Kernel"
            value={info.host.kernel || "Unavailable"}
            mono
          />
          <Field
            variant="cell"
            label="App version"
            value={info.host.appVersion || "—"}
            mono
          />
          <Field
            variant="cell"
            label="Go runtime"
            value={info.host.goVersion}
            mono
          />
          <Field
            variant="cell"
            label="Host uptime"
            value={formatServerUptime(info.host.uptimeSec)}
          />
          <Field
            variant="cell"
            label="Service uptime"
            value={formatServerUptime(info.host.serviceUptimeSec)}
          />
          <Field
            variant="cell"
            label="Booted"
            value={formatUnixDateTime(info.host.bootedAt, "Unavailable")}
          />
          <Field
            variant="cell"
            label="Account"
            value={`${account} · ${access}`}
          />
          <Field
            variant="cell"
            label="Application data"
            value={info.host.dataPath}
            mono
          />
          <Field
            variant="cell"
            label="Project workspaces"
            value={info.host.workspacePath}
            mono
          />
        </Div>
      </Section>

      <Section title="Processor" icon="Activity">
        <Div className="flex flex-wrap">
          <Field
            variant="cell"
            label="Current usage"
            value={formatPercent(info.cpu.usagePercent)}
          />
          <Field
            variant="cell"
            label="Logical cores"
            value={String(info.cpu.logicalCores)}
          />
          <Field
            variant="cell"
            label="Load · 1 min"
            value={formatNumber(info.cpu.loadAverage1)}
          />
          <Field
            variant="cell"
            label="Load · 5 min"
            value={formatNumber(info.cpu.loadAverage5)}
          />
          <Field
            variant="cell"
            label="Load · 15 min"
            value={formatNumber(info.cpu.loadAverage15)}
          />
          <Field
            variant="cell"
            label="Model"
            value={info.cpu.model || "Unavailable"}
          />
        </Div>
      </Section>

      <Section title="Memory" icon="Server">
        <Div className="flex flex-wrap">
          <Field
            variant="cell"
            label="Used"
            value={formatBytesRounded(info.memory.usedBytes)}
          />
          <Field
            variant="cell"
            label="Total"
            value={formatBytesRounded(info.memory.totalBytes)}
          />
          <Field
            variant="cell"
            label="Available"
            value={formatBytesRounded(info.memory.availableBytes)}
          />
          <Field
            variant="cell"
            label="Free"
            value={formatBytesRounded(info.memory.freeBytes)}
          />
          <Field
            variant="cell"
            label="Cached"
            value={formatBytesRounded(info.memory.cachedBytes)}
          />
          <Field
            variant="cell"
            label="Buffers"
            value={formatBytesRounded(info.memory.buffersBytes)}
          />
          <Field
            variant="cell"
            label="Swap used"
            value={`${formatBytesRounded(info.memory.swapUsedBytes)} / ${formatBytesRounded(info.memory.swapTotalBytes)}`}
          />
          <Field
            variant="cell"
            label="Swap free"
            value={formatBytesRounded(info.memory.swapFreeBytes)}
          />
        </Div>
      </Section>

      <Section title="Storage" icon="Server">
        {info.storage.mounts.length === 0 ? (
          <EmptyState
            variant="plain"
            text="Filesystem metrics are unavailable on this host."
          />
        ) : (
          <Div>
            {info.storage.mounts.map((mount) => (
              <Div
                key={`${mount.device}:${mount.mountPath}`}
                className="border-b border-line p-4"
              >
                <Div className="flex items-start justify-between gap-4">
                  <View className="min-w-0 flex-1">
                    <Span className="font-mono text-[13px] text-ink-100">
                      {mount.mountPath}
                    </Span>
                    <Span className="mt-0.5 text-[11.5px] text-ink-400">
                      {[mount.device, mount.filesystem]
                        .filter(Boolean)
                        .join(" · ") || "Filesystem"}
                    </Span>
                  </View>
                  <View className="items-end">
                    <Span className="text-[13px] text-ink-100">
                      {formatPercent(mount.usagePercent)}
                    </Span>
                    <Span className="text-[11.5px] text-ink-400">
                      {formatBytesRounded(mount.usedBytes)} /{" "}
                      {formatBytesRounded(mount.totalBytes)}
                    </Span>
                  </View>
                </Div>
                <UsageBar percent={mount.usagePercent} />
                <Span className="mt-1.5 text-[11px] text-ink-400">
                  {formatBytesRounded(mount.availableBytes)} available
                </Span>
              </Div>
            ))}
          </Div>
        )}
      </Section>

      <Section title="Network" icon="Activity">
        {info.network.interfaces.length === 0 ? (
          <EmptyState
            variant="plain"
            text="Network interface metrics are unavailable on this host."
          />
        ) : (
          <Div>
            {info.network.interfaces.map((networkInterface) => (
              <Div
                key={networkInterface.name}
                className="flex items-start gap-3 border-b border-line px-4 py-3"
              >
                <Div
                  className={`mt-1.5 h-2 w-2 rounded-full ${
                    networkInterface.up ? "bg-accent-green" : "bg-ink-500"
                  }`}
                />
                <View className="min-w-0 flex-1">
                  <Div className="flex flex-wrap items-center gap-x-2">
                    <Span className="font-mono text-[13px] text-ink-100">
                      {networkInterface.name}
                    </Span>
                    <Span className="text-[11px] text-ink-400">
                      {networkInterface.loopback
                        ? "loopback"
                        : networkInterface.up
                          ? "up"
                          : "down"}
                    </Span>
                  </Div>
                  <Span className="mt-1 font-mono text-[11px] leading-relaxed text-ink-400">
                    {networkInterface.addresses?.join(" · ") || "No addresses"}
                  </Span>
                  <Span className="mt-0.5 text-[11px] text-ink-400">
                    {[
                      networkInterface.hardwareAddress,
                      networkInterface.mtu ? `MTU ${networkInterface.mtu}` : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </Span>
                </View>
                <View className="items-end">
                  <Span className="text-[11.5px] text-ink-300">
                    ↓ {formatBytesRounded(networkInterface.receivedBytes)}
                  </Span>
                  <Span className="text-[11.5px] text-ink-300">
                    ↑ {formatBytesRounded(networkInterface.sentBytes)}
                  </Span>
                </View>
              </Div>
            ))}
          </Div>
        )}
      </Section>

      <Section title="Remote process" icon="Server">
        <Div className="flex flex-wrap">
          <Field
            variant="cell"
            label="Process ID"
            value={String(info.process.pid)}
            mono
          />
          <Field
            variant="cell"
            label="Goroutines"
            value={String(info.process.goroutines)}
          />
          <Field
            variant="cell"
            label="Open file handles"
            value={
              info.process.openFileHandles == null
                ? "Unavailable"
                : String(info.process.openFileHandles)
            }
          />
          <Field
            variant="cell"
            label="Allocated memory"
            value={formatBytesRounded(info.process.allocatedBytes)}
          />
          <Field
            variant="cell"
            label="Heap in use"
            value={formatBytesRounded(info.process.heapInUseBytes)}
          />
          <Field
            variant="cell"
            label="Go system memory"
            value={formatBytesRounded(info.process.systemMemoryBytes)}
          />
        </Div>
      </Section>
    </Div>
  );
}

function ResourceCard({
  label,
  value,
  detail,
  percent,
  icon,
}: {
  label: string;
  value: string;
  detail: string;
  percent?: number;
  icon: Glyph;
}) {
  return (
    <View className="rounded-card border border-line bg-surface p-4 sm:w-[48%]">
      <Div className="flex items-center gap-2 text-xs text-ink-300">
        <Ico name={icon} className="h-4 w-4" />
        <Span>{label}</Span>
      </Div>
      <Span className="mt-2 text-xl font-semibold text-ink-50">{value}</Span>
      <Span className="mt-0.5 text-[11.5px] text-ink-400">{detail}</Span>
      {percent != null && <UsageBar percent={percent} />}
    </View>
  );
}

function UsageBar({ percent }: { percent: number }) {
  const normalized = Math.max(0, Math.min(percent, 100));
  const color =
    normalized >= 90
      ? "bg-accent-red"
      : normalized >= 75
        ? "bg-accent-yellow"
        : "bg-accent-blue";
  return (
    <Div className="mt-3 h-1.5 overflow-hidden rounded-full bg-tint-strong">
      <Div
        className={`h-full rounded-full ${color}`}
        style={{ width: `${normalized}%` }}
      />
    </Div>
  );
}

function formatPercent(value?: number): string {
  return value == null ? "Unavailable" : `${value.toFixed(1)}%`;
}

function formatNumber(value?: number): string {
  return value == null ? "Unavailable" : value.toFixed(2);
}
