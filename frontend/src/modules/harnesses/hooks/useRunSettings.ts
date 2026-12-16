import { useEffect, useState } from "preact/hooks";
import { runSettings } from "../services/runSettings.ts";
import type { RunSettings, Overrides, RunField } from "../models/options.ts";

// Each keyed editor keeps its own draft while switching tabs or providers.
export function useRunSettings(provider: string, active: boolean) {
  const [settings, setSettings] = useState<RunSettings>();
  const [values, setValues] = useState<Overrides>({});
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [saved, setSaved] = useState(false);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!active || settings) return;
    let cancelled = false;
    setError("");
    runSettings.load(provider).then(
      (data) => {
        if (cancelled) return;
        setSettings(data);
        setValues(data.values);
      },
      (e: unknown) => {
        if (!cancelled) setError(String(e));
      },
    );
    return () => {
      cancelled = true;
    };
  }, [active, provider, settings, attempt]);

  function update(next: Overrides) {
    setValues(next);
    setSaved(false);
    setError("");
  }
  async function save() {
    if (!settings || saving) return;
    setSaving(true);
    setError("");
    try {
      await runSettings.save(provider, values);
      setSettings({ ...settings, values });
      setSaved(true);
    } catch (e) {
      setError(String(e));
    } finally {
      setSaving(false);
    }
  }
  return {
    settings,
    values,
    error,
    saving,
    saved,
    save,
    dirty: settings && runSettings.changed(values, settings.values),
    retry: () => setAttempt((n) => n + 1),
    reset: () => update({}),
    discard: () => update(settings?.values ?? {}),
    change: (field: RunField, raw: string) =>
      update(runSettings.edit(values, field, raw)),
  };
}
