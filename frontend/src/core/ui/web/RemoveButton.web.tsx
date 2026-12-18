import {
  IconButton,
  type IconButtonProps,
} from "@/core/ui/web/IconButton.web.tsx";
import { X } from "@/core/ui/web/icons.web.tsx";

/** The row-level X that removes, revokes or deletes the item beside it. */
export function RemoveButton(props: Omit<IconButtonProps, "tone" | "size">) {
  return (
    <IconButton {...props} tone="danger">
      <X className="w-3.5 h-3.5" />
    </IconButton>
  );
}
