import { useSyncExternalStore } from "react";

import { deviceValue, saveDeviceValue, subscribeDeviceValues } from "#core/state/device-values.ts";

// const [zoom, setZoom] = useDeviceValue("map.zoom", 12); Only for this device. See useSetting for everything else.
export function useDeviceValue<T>(name: string, usual: T): [T, (value: T) => void] {
  const value = useSyncExternalStore(subscribeDeviceValues, () => deviceValue(name, usual));
  return [value, (next) => saveDeviceValue(name, next)];
}
