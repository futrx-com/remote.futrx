import { View } from "react-native";
import { useBytes } from "@/core/hooks/useBytes.ts";
import { useEffect, useMemo, useState } from "react";
import type { ContainerLimits } from "@/modules/projects/models/project.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

const sizePattern = /^[1-9][0-9]*(MiB|GiB|TiB)$/;

type IconName = Parameters<typeof Ico>[0]["name"];

export function ProjectResourceLimits({
  effective,
  overrides,
  loading,
  isAdmin,
  serverMemoryTotalBytes,
  serverMemoryLoading,
  onSave,
}: {
  effective?: ContainerLimits;
  overrides?: ContainerLimits;
  loading: boolean;
  isAdmin: boolean;
  serverMemoryTotalBytes?: number;
  serverMemoryLoading: boolean;
  onSave: (limits: ContainerLimits) => Promise<void>;
}) {
  const { formatBytes } = useBytes();

  const [cpu, setCPU] = useState("");
  const [memory, setMemory] = useState("");
  const [disk, setDisk] = useState("");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [error, setError] = useState<string>();

  useEffect(() => {
    setCPU(overrides?.cpu ?? "");
    setMemory(overrides?.memory ?? "");
    setDisk(overrides?.disk ?? "");
  }, [overrides?.cpu, overrides?.memory, overrides?.disk]);

  const validationError = useMemo(() => {
    const trimmedCPU = cpu.trim();
    if (trimmedCPU) {
      const cores = Number(trimmedCPU);
      if (!Number.isInteger(cores) || cores < 1 || cores > 256) {
        return "CPU must be a whole number from 1 to 256.";
      }
    }
    if (memory.trim() && !sizePattern.test(memory.trim())) {
      return "Memory must use MiB, GiB, or TiB, for example 8GiB.";
    }
    if (disk.trim() && !sizePattern.test(disk.trim())) {
      return "Disk must use MiB, GiB, or TiB, for example 40GiB.";
    }
    return undefined;
  }, [cpu, memory, disk]);

  const save = async (limits: ContainerLimits) => {
    setSaving(true);
    setSaved(false);
    setError(undefined);
    try {
      await onSave(limits);
      setSaved(true);
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setSaving(false);
    }
  };

  const edit = (set: (value: string) => void) => (value: string) => {
    setSaved(false);
    set(value);
  };

  const submit = () => {
    if (validationError) return;
    void save({
      cpu: cpu.trim(),
      memory: memory.trim(),
      disk: disk.trim(),
    });
  };

  const reset = () => {
    setCPU("");
    setMemory("");
    setDisk("");
    void save({});
  };

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="mt-0.5 h-8 w-8 flex-none items-center justify-center rounded-control bg-tint">
          <Ico name="Cpu" className="h-4 w-4 text-ink-200" />
        </Div>
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[14.5px] font-semibold text-ink-50"
          >
            Resource limits
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Define the CPU, memory, and storage available to this container.
          </Span>
        </View>
      </Div>

      <Div className="space-y-4 p-4">
        <Div className="flex flex-row flex-wrap gap-2">
          <EffectiveLimit
            icon="Cpu"
            label="Effective CPU"
            value={effective?.cpu || "Inherited"}
          />
          <EffectiveLimit
            icon="MemoryStick"
            label="Effective memory"
            value={effective?.memory || "Inherited"}
          />
          <EffectiveLimit
            icon="HardDrive"
            label="Effective disk quota"
            value={effective?.disk || "No quota"}
          />
          <EffectiveLimit
            icon="MemoryStick"
            label="Server total memory"
            value={
              serverMemoryLoading
                ? "Loading…"
                : formatBytes(serverMemoryTotalBytes)
            }
          />
        </Div>

        {loading && !effective ? (
          <Div className="flex items-center gap-2">
            <Ico name="Loader" className="h-4 w-4 text-ink-300" />
            <Span className="text-[12.5px] text-ink-300">
              Loading current limits…
            </Span>
          </Div>
        ) : !isAdmin ? (
          <Div className="rounded-md border border-line bg-tint px-3 py-2.5">
            <Span className="text-[12.5px] text-ink-300">
              Only an administrator can change container resources.
            </Span>
          </Div>
        ) : (
          <Div className="space-y-4">
            <Div className="gap-3">
              <LimitInput
                label="CPU cores"
                value={cpu}
                placeholder={effective?.cpu || "Fleet default"}
                hint="Whole number from 1–256"
                onInput={edit(setCPU)}
              />
              <LimitInput
                label="Memory"
                value={memory}
                placeholder={effective?.memory || "Fleet default"}
                hint="For example 8GiB"
                onInput={edit(setMemory)}
              />
              <LimitInput
                label="Disk quota"
                value={disk}
                placeholder={effective?.disk || "No quota"}
                hint="For example 40GiB"
                onInput={edit(setDisk)}
              />
            </Div>

            <Div className="flex items-start gap-2 rounded-md border border-accent-orange/25 bg-accent-orange/[0.07] px-3 py-2.5">
              <Ico
                name="AlertCircle"
                className="mt-0.5 h-4 w-4 flex-none text-accent-orange"
              />
              <Span className="flex-1 text-[12px] leading-relaxed text-ink-200">
                Changes apply live. Lowering memory can stop container
                processes, and a disk quota cannot be smaller than the data
                already stored. Leave a field blank to inherit the fleet
                default.
              </Span>
            </Div>

            {(validationError || error) && (
              <Div className="rounded-md border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2">
                <Span className="text-[12.5px] text-accent-red">
                  {validationError || error}
                </Span>
              </Div>
            )}

            {saved && (
              <Span
                accessibilityLiveRegion="polite"
                className="text-[12.5px] text-accent-green"
              >
                Limits saved
              </Span>
            )}

            <Div className="flex-col-reverse gap-2">
              <Button
                onClick={reset}
                disabled={saving}
                className="inline-flex h-9 items-center justify-center gap-2 rounded-md border border-line px-3 text-[13px] font-medium text-ink-200"
              >
                <Ico name="RotateCcw" className="h-3.5 w-3.5" />
                <Span>Reset to defaults</Span>
              </Button>
              <Button
                disabled={saving || !!validationError}
                onClick={submit}
                className={`${BTN_PRIMARY} h-8 justify-center px-2.5 text-[13px] font-medium`}
              >
                {saving && <Ico name="Loader" className="h-3.5 w-3.5" />}
                <Span>Save limits</Span>
              </Button>
            </Div>
          </Div>
        )}
      </Div>
    </Div>
  );
}

function EffectiveLimit({
  icon,
  label,
  value,
}: {
  icon: IconName;
  label: string;
  value: string;
}) {
  return (
    <Div className="min-w-[140px] flex-grow basis-0 rounded-md border border-line bg-tint px-3 py-2.5">
      <Div className="flex items-center gap-1.5">
        <Ico name={icon} className="h-3.5 w-3.5 text-ink-400" />
        <Span className="text-[11px] text-ink-400">{label}</Span>
      </Div>
      <Span className="mt-1 font-mono text-[13px] text-ink-100">{value}</Span>
    </Div>
  );
}

function LimitInput({
  label,
  value,
  placeholder,
  hint,
  onInput,
}: {
  label: string;
  value: string;
  placeholder: string;
  hint: string;
  onInput: (value: string) => void;
}) {
  return (
    <View className="min-w-0">
      <Span className="text-[12.5px] font-medium text-ink-100">{label}</Span>
      <Input
        value={value}
        placeholder={placeholder}
        onChangeText={onInput}
        autoCapitalize="none"
        autoCorrect={false}
        spellCheck={false}
        className="mt-1.5 h-10 w-full rounded-md border border-line bg-inset px-3 font-mono text-[13px] text-ink-50"
      />
      <Span className="mt-1 text-[11px] text-ink-400">{hint}</Span>
    </View>
  );
}
