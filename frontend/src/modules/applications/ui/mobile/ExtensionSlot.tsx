import type {
  ExtensionSlotContext,
  ExtensionSlotName,
} from "@/modules/applications/models/extension.ts";

export type ExtensionSlotProps = Omit<ExtensionSlotContext, "slot"> & {
  name: ExtensionSlotName;
  className?: string;
};

/**
 * Application UI extensions draw into a DOM node, which React Native does not
 * have, so a native slot has nothing to host and renders nothing.
 */
export function ExtensionSlot(_props: ExtensionSlotProps) {
  return null;
}
