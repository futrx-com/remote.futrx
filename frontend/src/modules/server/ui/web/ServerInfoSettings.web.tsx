import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useBytes } from "@/core/hooks/useBytes.ts";
import { type ReactNode, type ComponentType } from "react";
import type { ServerInfo } from "@/modules/server/models/serverInfo.ts";
import {
  AlertCircle,
  Cpu,
  HardDrive,
  Loader,
  MemoryStick,
  Network,
  RotateCcw,
  Server,
} from "@/core/ui/web/icons.web.tsx";

import { Field } from "@/core/ui/web/Field.web.tsx";
import { Section } from "@/core/ui/web/Section.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";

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

  if (loading && info == null) {
    return (
      <div className="rounded-card border border-line bg-surface px-4 py-12 flex items-center justify-center gap-2 text-[13px] text-ink-300">
        <Loader className="w-4 h-4 animate-spin" /> Loading parent server
        resources…
      </div>
    );
  }

  if (info == null) {
    return (
      <div className="rounded-lg border border-accent-red/25 bg-accent-red/[0.06] p-4">
        <div className="flex items-start gap-2.5 text-[13px] text-accent-red">
          <AlertCircle className="w-4 h-4 mt-0.5 flex-none" />
          <span>
            Could not load server information{error ? `: ${error}` : "."}
          </span>
        </div>
        <button
          type="button"
          onClick={() => void onRefresh()}
          className="mt-3 h-9 px-3 rounded-md bg-tint-strong hover:bg-tint-active text-[13px] text-ink-100"
        >
          Try again
        </button>
      </div>
    );
  }

  const location = typeof window === "undefined" ? null : window.location;
  const account = currentEmail || "Signed-in user";
  const access = isAdmin ? "Administrator" : "User";

  return (
    <div className="space-y-4">
      <section className="rounded-card border border-line bg-surface overflow-hidden">
        <header className="px-4 py-3 flex items-start gap-3">
          <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
            <Server className="w-4 h-4 text-ink-200" />
          </div>
          <div className="flex-1 min-w-0">
            <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
              <div className="text-[14.5px] font-semibold text-ink-50">
                {info.host.hostname || "Parent server"}
              </div>
              {info.host.appVersion && (
                <span className="text-[11px] font-mono text-ink-300 bg-tint border border-line rounded px-1.5 py-0.5">
                  {info.host.appVersion}
                </span>
              )}
              <span className="inline-flex items-center gap-1.5 text-[11px] text-accent-green">
                <span className="w-1.5 h-1.5 rounded-full bg-accent-green" />{" "}
                Connected
              </span>
            </div>
            <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
              Live host resources · updated{" "}
              {formatUnixDateTime(info.collectedAt, "Unavailable")}
            </div>
          </div>
          <button
            type="button"
            onClick={() => void onRefresh()}
            aria-label="Refresh server information"
            disabled={refreshing}
            className="h-9 px-2.5 rounded-md inline-flex items-center gap-2 text-[12px] text-ink-200 hover:text-ink-50 hover:bg-tint-strong disabled:opacity-60"
          >
            <RotateCcw
              className={`w-3.5 h-3.5 ${refreshing ? "animate-spin" : ""}`}
            />
            <span className="hidden sm:inline">Refresh</span>
          </button>
        </header>
        {error && (
          <div className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red">
            The last refresh failed: {error}
          </div>
        )}
      </section>

      <div className="grid gap-3 sm:grid-cols-2">
        <ResourceCard
          label="CPU usage"
          value={formatPercent(info.cpu.usagePercent)}
          detail={`${info.cpu.logicalCores} logical cores`}
          percent={info.cpu.usagePercent}
          Icon={Cpu}
        />
        <ResourceCard
          label="Memory usage"
          value={formatPercent(info.memory.usagePercent)}
          detail={`${formatBytesRounded(info.memory.usedBytes)} of ${formatBytesRounded(info.memory.totalBytes)}`}
          percent={info.memory.usagePercent}
          Icon={MemoryStick}
        />
        <ResourceCard
          label="Storage usage"
          value={formatPercent(info.storage.usagePercent)}
          detail={`${formatBytesRounded(info.storage.usedBytes)} of ${formatBytesRounded(info.storage.totalBytes)}`}
          percent={info.storage.usagePercent}
          Icon={HardDrive}
        />
        <ResourceCard
          label="Network transfer"
          value={`↓ ${formatBytesRounded(info.network.receivedBytes)}`}
          detail={`↑ ${formatBytesRounded(info.network.sentBytes)} sent since boot`}
          Icon={Network}
        />
      </div>

      <Section title="Host" Icon={Server}>
        <dl className="grid sm:grid-cols-2">
          <Field
            variant="cell"
            label="Server URL"
            value={location?.origin || "—"}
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
        </dl>
      </Section>

      <div className="grid gap-4 lg:grid-cols-2">
        <Section title="Processor" Icon={Cpu}>
          <dl className="grid grid-cols-2">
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
          </dl>
        </Section>

        <Section title="Memory" Icon={MemoryStick}>
          <dl className="grid grid-cols-2">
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
          </dl>
        </Section>
      </div>

      <Section title="Storage" Icon={HardDrive}>
        {info.storage.mounts.length === 0 ? (
          <EmptyState
            variant="plain"
            text="Filesystem metrics are unavailable on this host."
          />
        ) : (
          <div className="divide-y divide-line">
            {info.storage.mounts.map((mount) => (
              <div key={`${mount.device}:${mount.mountPath}`} className="p-4">
                <div className="flex items-start justify-between gap-4">
                  <div className="min-w-0">
                    <div
                      className="font-mono text-[13px] text-ink-100 truncate"
                      title={mount.mountPath}
                    >
                      {mount.mountPath}
                    </div>
                    <div className="mt-0.5 text-[11.5px] text-ink-400 truncate">
                      {[mount.device, mount.filesystem]
                        .filter(Boolean)
                        .join(" · ") || "Filesystem"}
                    </div>
                  </div>
                  <div className="text-right flex-none">
                    <div className="text-[13px] text-ink-100">
                      {formatPercent(mount.usagePercent)}
                    </div>
                    <div className="text-[11.5px] text-ink-400">
                      {formatBytesRounded(mount.usedBytes)} /{" "}
                      {formatBytesRounded(mount.totalBytes)}
                    </div>
                  </div>
                </div>
                <UsageBar percent={mount.usagePercent} />
                <div className="mt-1.5 text-[11px] text-ink-400">
                  {formatBytesRounded(mount.availableBytes)} available
                </div>
              </div>
            ))}
          </div>
        )}
      </Section>

      <Section title="Network" Icon={Network}>
        {info.network.interfaces.length === 0 ? (
          <EmptyState
            variant="plain"
            text="Network interface metrics are unavailable on this host."
          />
        ) : (
          <div className="divide-y divide-line">
            {info.network.interfaces.map((networkInterface) => (
              <div
                key={networkInterface.name}
                className="px-4 py-3 flex items-start gap-3"
              >
                <span
                  className={`mt-1.5 w-2 h-2 rounded-full flex-none ${
                    networkInterface.up ? "bg-accent-green" : "bg-ink-500"
                  }`}
                />
                <div className="flex-1 min-w-0">
                  <div className="flex flex-wrap items-center gap-x-2">
                    <span className="font-mono text-[13px] text-ink-100">
                      {networkInterface.name}
                    </span>
                    <span className="text-[11px] text-ink-400">
                      {networkInterface.loopback
                        ? "loopback"
                        : networkInterface.up
                          ? "up"
                          : "down"}
                    </span>
                  </div>
                  <div className="mt-1 font-mono text-[11px] leading-relaxed text-ink-400 break-all">
                    {networkInterface.addresses?.join(" · ") || "No addresses"}
                  </div>
                  <div className="mt-0.5 text-[11px] text-ink-400">
                    {[
                      networkInterface.hardwareAddress,
                      networkInterface.mtu ? `MTU ${networkInterface.mtu}` : "",
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </div>
                </div>
                <div className="flex-none text-right text-[11.5px] text-ink-300">
                  <div>
                    ↓ {formatBytesRounded(networkInterface.receivedBytes)}
                  </div>
                  <div>↑ {formatBytesRounded(networkInterface.sentBytes)}</div>
                </div>
              </div>
            ))}
          </div>
        )}
      </Section>

      <Section title="Remote process" Icon={Server}>
        <dl className="grid sm:grid-cols-3">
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
        </dl>
      </Section>
    </div>
  );
}

function ResourceCard({
  label,
  value,
  detail,
  percent,
  Icon,
}: {
  label: string;
  value: string;
  detail: string;
  percent?: number;
  Icon: ComponentType<{ className?: string }>;
}) {
  return (
    <section className="rounded-card border border-line bg-surface p-4">
      <div className="flex items-center gap-2 text-[12px] text-ink-300">
        <Icon className="w-4 h-4" /> {label}
      </div>
      <div className="mt-2 text-xl font-semibold text-ink-50">{value}</div>
      <div className="mt-0.5 text-[11.5px] text-ink-400">{detail}</div>
      {percent != null && <UsageBar percent={percent} />}
    </section>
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
    <div className="mt-3 h-1.5 rounded-full bg-tint-strong overflow-hidden">
      <div
        className={`h-full rounded-full ${color}`}
        style={{ width: `${normalized}%` }}
      />
    </div>
  );
}

function formatPercent(value?: number): string {
  return value == null ? "Unavailable" : `${value.toFixed(1)}%`;
}

function formatNumber(value?: number): string {
  return value == null ? "Unavailable" : value.toFixed(2);
}
