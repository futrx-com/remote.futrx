import { useAction } from "#core/hooks/use-action.ts";
import { useData } from "#core/hooks/use-data.ts";
import { patch, refresh } from "#core/state/data.ts";
import { addAnywhere } from "#core/state/outbox.ts";
import { changeZzItem, deleteZzItem, type Draft, ZZ_ITEMS, type ZzItem } from "#modules/zz-items/transport/zz-items.ts";

export const useZzItems = () => useData<ZzItem[]>(ZZ_ITEMS);
export const useZzItem = (id: string) => useData<ZzItem>(`${ZZ_ITEMS}/${id}`);

// Adding also works without a connection. Changing and deleting need one, so nobody works on something old.
// Each returns true, or how it was saved, once that is done. Every open screen then shows the change.
export function useZzItemActions() {
  const { busy, error, run } = useAction();
  const then = (action: () => Promise<unknown>) => run(() => action().then(() => refresh(ZZ_ITEMS)));
  return {
    busy,
    error,
    add: async (draft: Draft) => {
      let how: "saved" | "waiting" = "saved";
      return (await run(async () => (how = await addAnywhere(ZZ_ITEMS, { ...draft })))) && how;
    },
    change: (id: string, draft: Draft) => then(() => changeZzItem(id, draft)),
    remove: (id: string) => run(async () => {
      await deleteZzItem(id);
      // Home and the list stay mounted behind the detail screen.
      patch<ZzItem[]>(ZZ_ITEMS, (items) => items.filter((item) => item.id !== id));
    })
  };
}
