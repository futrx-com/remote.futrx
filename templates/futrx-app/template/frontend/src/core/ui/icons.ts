// Every icon the app uses comes through here, so the whole set is easy to swap.
import type { ComponentType } from "react";

import * as list from "#core/ui/icon-list.ts";

export type IconType = ComponentType<{ size?: number; className?: string; strokeWidth?: number; "aria-hidden"?: boolean }>;

export const icons = list as unknown as Record<keyof typeof list, IconType>;
