import {
  IconButton,
  type IconButtonProps,
} from "@/core/ui/mobile/IconButton.tsx";
import { Ico } from "@/core/ui/mobile/Ico";

/** The row-level X that removes, revokes or deletes the item beside it. */
export function RemoveButton(props: Omit<IconButtonProps, "tone" | "size">) {
  return (
    <IconButton {...props} tone="danger">
      <Ico name="X" className="h-3.5 w-3.5" />
    </IconButton>
  );
}
