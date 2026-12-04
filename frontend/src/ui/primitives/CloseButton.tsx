import { IconButton, type IconButtonProps } from "@/ui/primitives/IconButton.tsx";
import { X } from "@/ui/primitives/icons.tsx";

/** The X that dismisses a modal, drawer or overlay. */
export function CloseButton({
  label = "Close",
  ...rest
}: Omit<IconButtonProps, "label"> & { label?: string }) {
  return (
    <IconButton {...rest} label={label}>
      <X class="h-4 w-4" />
    </IconButton>
  );
}
