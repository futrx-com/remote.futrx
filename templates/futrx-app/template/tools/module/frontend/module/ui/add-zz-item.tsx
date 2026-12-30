import { useDraft } from "#core/hooks/use-draft.ts";
import { toast } from "#core/state/messages.ts";
import { Button } from "#core/ui/button.tsx";
import { Sheet } from "#core/ui/sheet.tsx";
import { ErrorNote } from "#core/ui/states.tsx";
import { useZzItemActions } from "#modules/zz-items/hooks/use-zz-items.ts";
import type { Draft } from "#modules/zz-items/transport/zz-items.ts";
import { ZzItemForm } from "#modules/zz-items/ui/zz-item-form.tsx";

const FORM = "add-zz-item";

export function AddZzItem({ onClose }: { onClose: () => void }) {
  const { value, set, clear } = useDraft<Draft>(FORM, { title: "", details: "" });
  const { busy, error, add } = useZzItemActions();

  async function save() {
    const how = await add(value);
    if (how) {
      clear();
      onClose();
      toast(how === "saved" ? "Saved" : "Kept on this device until there is a connection");
    }
  }

  return (
    <Sheet
      title="New zz item"
      onClose={onClose}
      actions={
        <Button look="main" submit form={FORM} busy={busy}>
          Save
        </Button>
      }
    >
      <ZzItemForm id={FORM} value={value} onChange={set} onSave={save} focus />
      <ErrorNote>{error}</ErrorNote>
    </Sheet>
  );
}
