import { Div, Button, Ico, Span } from "@/core/ui/mobile/Dom";
import { SettingsFields, SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { useBytes } from "@/core/hooks/useBytes";
import { useTimeFormat } from "@/core/hooks/useTimeFormat";
import { useServerInfo } from "@/modules/server/hooks/useServerInfo";

function percent(value?: number) {
  return value == null ? "Unavailable" : `${value.toFixed(1)}%`;
}

function UsageBar({ value }: { value?: number }) {
  if (value == null) return null;
  return (
    <Div className="mt-3 h-1.5 overflow-hidden rounded-full bg-tint-strong">
      <Div
        className={`h-full rounded-full ${value >= 90 ? "bg-accent-red" : value >= 75 ? "bg-accent-yellow" : "bg-accent-blue"}`}
        style={{ width: `${Math.max(0, Math.min(100, value))}%` }}
      />
    </Div>
  );
}

export function ServerInfoSettings({
  origin,
  email,
  admin,
}: {
  origin: string;
  email: string;
  admin: boolean;
}) {
  const { info, error, refreshing, loading, refresh } = useServerInfo(true);
  const { formatBytesRounded: bytes } = useBytes();
  const { formatUnixDateTime, formatServerUptime } = useTimeFormat();
  if (!info)
    return (
      <SettingsPanel
        title={
          loading
            ? "Loading parent server resources…"
            : "Could not load server information"
        }
        icon="Server"
        description={error ?? undefined}
      >
        {!loading && (
          <Button
            onClick={() => void refresh()}
            className="m-3 min-h-9 self-start justify-center rounded-md bg-tint-strong px-3 text-[13px] text-ink-100"
          >
            Try again
          </Button>
        )}
      </SettingsPanel>
    );
  const { host, cpu, memory, storage, network, process } = info;
  const metrics = [
    {
      label: "CPU usage",
      usage: cpu.usagePercent,
      value: percent(cpu.usagePercent),
      detail: `${cpu.logicalCores} logical cores`,
    },
    {
      label: "Memory usage",
      usage: memory.usagePercent,
      value: percent(memory.usagePercent),
      detail: `${bytes(memory.usedBytes)} of ${bytes(memory.totalBytes)}`,
    },
    {
      label: "Storage usage",
      usage: storage.usagePercent,
      value: percent(storage.usagePercent),
      detail: `${bytes(storage.usedBytes)} of ${bytes(storage.totalBytes)}`,
    },
    {
      label: "Network transfer",
      usage: undefined,
      value: `↓ ${bytes(network.receivedBytes)}`,
      detail: `↑ ${bytes(network.sentBytes)} sent since boot`,
    },
  ];
  return (
    <Div className="gap-4">
      <SettingsPanel
        title={host.hostname || "Parent server"}
        icon="Server"
        description={`Live host resources · updated ${formatUnixDateTime(info.collectedAt, "Unavailable")}`}
        actions={
          <Button
            label="Refresh server information"
            onClick={() => void refresh()}
            disabled={refreshing}
            className="flex min-h-9 items-center gap-2 rounded-md px-2.5 text-xs text-ink-200"
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
            <Span>Refresh</Span>
          </Button>
        }
      >
        <Div className="flex flex-wrap gap-2 px-4 py-2 text-xs">
          <Span className="font-mono text-ink-300">{host.appVersion}</Span>
          <Span className="text-accent-green">Connected</Span>
        </Div>
        {!!error && (
          <Div
            accessibilityRole="alert"
            className="border-t border-line px-4 py-2 text-xs text-accent-red"
          >{`The last refresh failed: ${error}`}</Div>
        )}
      </SettingsPanel>
      <Div className="gap-3 sm:flex-row sm:flex-wrap">
        {metrics.map(({ label, value, detail, usage }) => (
          <Div
            key={label}
            className="rounded-card border border-line bg-surface p-4 sm:w-[48%]"
          >
            <Span className="text-xs text-ink-300">{label}</Span>
            <Span className="mt-2 text-xl font-semibold text-ink-50">
              {value}
            </Span>
            <Span className="mt-0.5 text-[11.5px] text-ink-400">{detail}</Span>
            <UsageBar value={usage} />
          </Div>
        ))}
      </Div>
      <SettingsPanel title="Host" icon="Server">
        <SettingsFields
          fields={[
            ["Server URL", origin],
            ["Hostname", host.hostname || "—"],
            ["Operating system", host.platform || host.os],
            ["Architecture", host.architecture],
            ["Kernel", host.kernel || "Unavailable"],
            ["App version", host.appVersion || "—"],
            ["Go runtime", host.goVersion],
            ["Host uptime", formatServerUptime(host.uptimeSec)],
            ["Service uptime", formatServerUptime(host.serviceUptimeSec)],
            ["Booted", formatUnixDateTime(host.bootedAt, "Unavailable")],
            [
              "Account",
              `${email || "Signed-in user"} · ${admin ? "Administrator" : "User"}`,
            ],
            ["Application data", host.dataPath],
            ["Project workspaces", host.workspacePath],
          ]}
        />
      </SettingsPanel>
      <SettingsPanel title="Processor" icon="Activity">
        <SettingsFields
          fields={[
            ["Current usage", percent(cpu.usagePercent)],
            ["Logical cores", cpu.logicalCores],
            ["Load · 1 min", cpu.loadAverage1?.toFixed(2) ?? "Unavailable"],
            ["Load · 5 min", cpu.loadAverage5?.toFixed(2) ?? "Unavailable"],
            ["Load · 15 min", cpu.loadAverage15?.toFixed(2) ?? "Unavailable"],
            ["Model", cpu.model || "Unavailable"],
          ]}
        />
      </SettingsPanel>
      <SettingsPanel title="Memory" icon="Activity">
        <SettingsFields
          fields={[
            ["Used", bytes(memory.usedBytes)],
            ["Total", bytes(memory.totalBytes)],
            ["Available", bytes(memory.availableBytes)],
            ["Free", bytes(memory.freeBytes)],
            ["Cached", bytes(memory.cachedBytes)],
            ["Buffers", bytes(memory.buffersBytes)],
            [
              "Swap used",
              `${bytes(memory.swapUsedBytes)} / ${bytes(memory.swapTotalBytes)}`,
            ],
            ["Swap free", bytes(memory.swapFreeBytes)],
          ]}
        />
      </SettingsPanel>
      <SettingsPanel title="Storage" icon="Server">
        {!storage.mounts.length && (
          <Span className="p-4 text-xs text-ink-400">
            Filesystem metrics are unavailable on this host.
          </Span>
        )}
        {storage.mounts.map((mount) => (
          <Div
            key={`${mount.device}:${mount.mountPath}`}
            className="border-b border-line p-4"
          >
            <Div className="flex justify-between gap-3 text-[13px] text-ink-100">
              <Span className="min-w-0 flex-1 font-mono">
                {mount.mountPath}
              </Span>
              <Span>{percent(mount.usagePercent)}</Span>
            </Div>
            <Span className="text-[11.5px] text-ink-400">
              {[mount.device, mount.filesystem].filter(Boolean).join(" · ") ||
                "Filesystem"}
            </Span>
            <UsageBar value={mount.usagePercent} />
            <Span className="mt-1.5 text-[11.5px] text-ink-400">{`${bytes(mount.usedBytes)} / ${bytes(mount.totalBytes)} · ${bytes(mount.availableBytes)} available`}</Span>
          </Div>
        ))}
      </SettingsPanel>
      <SettingsPanel title="Network" icon="Globe">
        {!network.interfaces.length && (
          <Span className="p-4 text-xs text-ink-400">
            Network interface metrics are unavailable on this host.
          </Span>
        )}
        {network.interfaces.map((item) => (
          <Div key={item.name} className="gap-1 border-b border-line px-4 py-3">
            <Span className="font-mono text-[13px] text-ink-100">{`${item.name} · ${item.loopback ? "loopback" : item.up ? "up" : "down"}`}</Span>
            <Span className="font-mono text-[11px] text-ink-400">
              {item.addresses?.join(" · ") || "No addresses"}
            </Span>
            <Span className="text-[11px] text-ink-400">
              {[item.hardwareAddress, item.mtu ? `MTU ${item.mtu}` : ""]
                .filter(Boolean)
                .join(" · ")}
            </Span>
            <Span className="text-[11.5px] text-ink-300">{`↓ ${bytes(item.receivedBytes)} · ↑ ${bytes(item.sentBytes)}`}</Span>
          </Div>
        ))}
      </SettingsPanel>
      <SettingsPanel title="Remote process" icon="Server">
        <SettingsFields
          fields={[
            ["Process ID", process.pid],
            ["Goroutines", process.goroutines],
            ["Open file handles", process.openFileHandles ?? "Unavailable"],
            ["Allocated memory", bytes(process.allocatedBytes)],
            ["Heap in use", bytes(process.heapInUseBytes)],
            ["Go system memory", bytes(process.systemMemoryBytes)],
          ]}
        />
      </SettingsPanel>
    </Div>
  );
}
