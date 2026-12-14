import type { Overrides, RunField } from "../models/options.ts";
import { harnessOptionsApi } from "../transport/http/harnessOptionsApi.ts";

export const runSettings = {
  ...harnessOptionsApi,
  edit(values: Overrides, field: RunField, raw: string): Overrides {
    const next = { ...values };
    if (raw === "") delete next[field.id];
    else
      next[field.id] =
        field.type === "bool"
          ? raw === "true"
          : field.type === "number"
            ? Number(raw)
            : raw;
    return next;
  },
  changed(values: Overrides, saved: Overrides) {
    return [...Object.keys(values), ...Object.keys(saved)].some(
      (id) => values[id] !== saved[id],
    );
  },
};
