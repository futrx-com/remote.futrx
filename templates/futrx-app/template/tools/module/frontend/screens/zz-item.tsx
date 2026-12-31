import { useDraft } from "#core/hooks/use-draft.ts";
import { moment } from "#core/services/format.ts";
import { ask, toast } from "#core/state/messages.ts";
import { back } from "#core/state/router.ts";
import { Button, IconButton } from "#core/ui/button.tsx";
import { Card } from "#core/ui/card.tsx";
import { icons } from "#core/ui/icons.ts";
import { Screen } from "#core/ui/shell.tsx";
import { ErrorNote, Loaded } from "#core/ui/states.tsx";
import { useZzItem, useZzItemActions } from "#modules/zz-items/hooks/use-zz-items.ts";
import type { Draft, ZzItem } from "#modules/zz-items/transport/zz-items.ts";
import { ZzItemForm } from "#modules/zz-items/ui/zz-item-form.tsx";

const LIST = "/zz-items";
const FORM = "change-zz-item";

export default function ZzItemScreen({ params }: { params: Record<string, string> }) {
  const zzItem = useZzItem(params.id ?? "");
  const { busy, error, remove } = useZzItemActions();

  async function askToRemove() {
    if ((await ask({ title: "Delete this zz item?", text: "It can't be brought back.", action: "Delete", danger: true })) && (await remove(params.id ?? ""))) {
      back(LIST);
      toast("Deleted");
    }
  }

  return (
    <Screen title="ZZ Item" backTo={LIST} width="text" actions={<IconButton icon={icons.Trash2} label="Delete" disabled={busy || !zzItem.value} onClick={askToRemove} />}>
      <ErrorNote>{error}</ErrorNote>
      <Loaded data={zzItem}>{(found) => <Change key={found.updatedAt} zzItem={found} />}</Loaded>
    </Screen>
  );
}

function Change({ zzItem }: { zzItem: ZzItem }) {
  const { value, set, clear } = useDraft<Draft>(`${FORM}:${zzItem.id}`, { title: zzItem.title, details: zzItem.details });
  const { busy, error, change } = useZzItemActions();
  const changed = value.title !== zzItem.title || value.details !== zzItem.details;

  async function save() {
    if (await change(zzItem.id, value)) {
      clear();
      toast("Saved");
    }
  }

  return (
    <Card>
      <div className="form">
        <ZzItemForm id={FORM} value={value} onChange={set} onSave={save} />
        <ErrorNote>{error}</ErrorNote>
        <Button look="main" submit form={FORM} busy={busy} disabled={!changed}>
          Save changes
        </Button>
        <p className="hint">Added {moment(zzItem.createdAt)}</p>
      </div>
    </Card>
  );
}
