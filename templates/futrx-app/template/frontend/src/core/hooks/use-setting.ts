import { useData } from "#core/hooks/use-data.ts";
import { saveSetting, type Settings, SETTINGS } from "#core/state/settings.ts";

// const [view, setView] = useSetting("notes.view", "list"); The backend module has to define the same name.
export function useSetting<T>(name: string, usual: T): [T, (value: T) => Promise<void>] {
  const { value } = useData<Settings>(SETTINGS);
  return [(value?.[name] as T | undefined) ?? usual, (next) => saveSetting(name, next)];
}
