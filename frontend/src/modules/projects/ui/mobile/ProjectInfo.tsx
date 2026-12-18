import { useEffect } from "react";
import { ScrollView } from "react-native";
import { useBytes } from "@/core/hooks/useBytes";
import { useTimeFormat } from "@/core/hooks/useTimeFormat";
import { Button, Div, Ico, Span } from "@/core/ui/mobile/Dom";
import { useProjectContainerInfo } from "@/modules/projects/hooks/useProjectContainerInfo";
import type { ProjectMeta } from "@/modules/projects/models/project";

type InfoField = [label: string, value: string | number | undefined];

function Section({ title, fields }: { title: string; fields: InfoField[] }) {
  return (
    <Div className="gap-2 rounded-card border border-line bg-raised px-4 py-3">
      <Span className="text-sm font-semibold text-ink-50">{title}</Span>
      {fields.map(([label, value]) => (
        <Div key={label} className="flex items-start justify-between gap-3">
          <Span className="text-xs text-ink-400">{label}</Span>
          <Span className="min-w-0 shrink text-right font-mono text-[12.5px] text-ink-200">
            {value ?? "—"}
          </Span>
        </Div>
      ))}
    </Div>
  );
}

export function ProjectInfo({
  project,
  onClose,
}: {
  project: ProjectMeta;
  onClose: () => void;
}) {
  const { record, load } = useProjectContainerInfo(project);
  const { formatBytes } = useBytes();
  const { formatIsoDateTime, formatUptime } = useTimeFormat();
  useEffect(() => {
    const signal = { cancelled: false };
    void load(signal);
    return () => {
      signal.cancelled = true;
    };
  }, [load]);

  const info = record.data;
  return (
    <Div className="flex-1 bg-canvas">
      <Div className="flex min-h-[3.25rem] items-center gap-2 border-b border-line px-4">
        <Button
          onClick={onClose}
          label="Back to chat"
          className="grid h-9 w-9 place-items-center rounded-control text-ink-300"
        >
          <Ico name="ArrowLeft" className="h-4 w-4" />
        </Button>
        <Span className="min-w-0 flex-1 truncate text-sm font-medium text-ink-50">
          {project.name}
        </Span>
        <Button
          onClick={() => void load()}
          disabled={record.loading}
          label="Refresh container info"
          className="grid h-9 w-9 place-items-center rounded-control text-ink-300"
        >
          <Ico name="RotateCcw" className="h-4 w-4" />
        </Button>
      </Div>
      <ScrollView
        className="flex-1"
        contentContainerStyle={{
          padding: 16,
          gap: 12,
          width: "100%",
          maxWidth: 800,
          alignSelf: "center",
        }}
      >
        <Section
          title="Project"
          fields={[
            ["Status", project.status || "Unknown"],
            ["Container", info?.name || project.containerName],
            ["Path", project.cwd],
          ]}
        />
        {project.errorMsg && (
          <Div
            accessibilityRole="alert"
            className="rounded-control border border-accent-red/30 bg-accent-red/[0.08] p-3 text-xs text-accent-red"
          >
            {project.errorMsg}
          </Div>
        )}
        {record.error && (
          <Div
            accessibilityRole="alert"
            className="p-3 text-xs text-accent-red"
          >
            {record.error}
          </Div>
        )}
        {record.loading && !info && (
          <Span className="p-3 text-center text-xs text-ink-400">
            Loading container information…
          </Span>
        )}
        {info && (
          <>
            <Section
              title="Container"
              fields={[
                ["State", info.state],
                ["Image", info.image],
                ["Architecture", info.architecture],
                ["Process ID", info.pid],
                ["Created", formatIsoDateTime(info.createdAt)],
                ["Last used", formatIsoDateTime(info.lastUsedAt)],
                ["Autostart", info.bootAutostart ? "Enabled" : "Disabled"],
              ]}
            />
            {info.workspace && (
              <Section
                title="Workspace"
                fields={[
                  ["Host source", info.workspace.hostSource],
                  ["Container path", info.workspace.containerPath],
                ]}
              />
            )}
            {info.os && (
              <Section
                title="Operating system"
                fields={[
                  ["Name", info.os.prettyName],
                  ["Kernel", info.os.kernel],
                  ["Hostname", info.os.hostname],
                  ["CPUs", info.os.cpuCount],
                  [
                    "Uptime",
                    info.os.uptimeSec
                      ? formatUptime(info.os.uptimeSec)
                      : undefined,
                  ],
                ]}
              />
            )}
            {info.resources && (
              <Section
                title="Resources"
                fields={[
                  ["Processes", info.resources.processes],
                  [
                    "Memory",
                    `${formatBytes(info.resources.memoryCurrentBytes)} / ${formatBytes(info.resources.memoryTotalBytes)}`,
                  ],
                  ["Peak memory", formatBytes(info.resources.memoryPeakBytes)],
                  ["Swap", formatBytes(info.resources.swapCurrentBytes)],
                  ["Disk", formatBytes(info.resources.diskUsageBytes)],
                ]}
              />
            )}
            {info.network?.map((adapter) => (
              <Section
                key={adapter.name}
                title={`Network · ${adapter.name}`}
                fields={[
                  ["State", adapter.state],
                  ["MAC address", adapter.macAddress],
                  ["Addresses", adapter.addresses?.join(", ")],
                  ["Received", formatBytes(adapter.bytesReceived)],
                  ["Sent", formatBytes(adapter.bytesSent)],
                ]}
              />
            ))}
            {info.disks?.map((disk) => (
              <Section
                key={disk.mountPath}
                title={`Disk · ${disk.mountPath}`}
                fields={[
                  ["Filesystem", disk.filesystem],
                  ["Used", formatBytes(disk.usedBytes)],
                  ["Available", formatBytes(disk.availBytes)],
                ]}
              />
            ))}
          </>
        )}
      </ScrollView>
    </Div>
  );
}
