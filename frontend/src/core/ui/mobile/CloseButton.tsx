import {
  IconButton,
  type IconButtonProps,
} from "@/core/ui/mobile/IconButton.tsx";
import { Ico } from "@/core/ui/mobile/Ico";

/** The X that dismisses a modal, drawer or overlay. */
export function CloseButton({
  label = "Close",
  ...rest
}: Omit<IconButtonProps, "label"> & { label?: string }) {
  return (
    <IconButton {...rest} label={label}>
      <Ico name="X" className="h-4 w-4" />
    </IconButton>
  );
}
