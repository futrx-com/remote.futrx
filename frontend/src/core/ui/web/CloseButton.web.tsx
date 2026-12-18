import {
  IconButton,
  type IconButtonProps,
} from "@/core/ui/web/IconButton.web.tsx";
import { X } from "@/core/ui/web/icons.web.tsx";

/** The X that dismisses a modal, drawer or overlay. */
export function CloseButton({
  label = "Close",
  ...rest
}: Omit<IconButtonProps, "label"> & { label?: string }) {
  return (
    <IconButton {...rest} label={label}>
      <X className="h-4 w-4" />
    </IconButton>
  );
}
