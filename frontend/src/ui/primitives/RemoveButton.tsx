import { IconButton, type IconButtonProps } from "@/ui/primitives/IconButton.tsx";
import { X } from "@/ui/primitives/icons.tsx";

/** The row-level X that removes, revokes or deletes the item beside it. */
export function RemoveButton(props: Omit<IconButtonProps, "tone" | "size">) {
  return (
    <IconButton {...props} tone="danger">
      <X class="w-3.5 h-3.5" />
    </IconButton>
  );
}
