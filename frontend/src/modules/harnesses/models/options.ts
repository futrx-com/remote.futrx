export type Overrides = Record<string, string | number | boolean>;

export interface RunField {
  id: string;
  label: string;
  description: string;
  type: "bool" | "number" | "choice" | "string";
  choices?: { value: string; label: string }[];
  min?: number;
  max?: number;
  pattern?: string;
  default?: string | number | boolean;
  sessionBound?: boolean;
}

export interface RunSettings {
  fields: RunField[];
  values: Overrides;
}
