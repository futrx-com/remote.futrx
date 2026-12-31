import { useState } from "react";

import { Button } from "#core/ui/button.tsx";
import { icons } from "#core/ui/icons.ts";
import { Screen } from "#core/ui/shell.tsx";
import { Empty, Loaded } from "#core/ui/states.tsx";
import { WaitingCard } from "#core/ui/waiting.tsx";
import { useZzItems } from "#modules/zz-items/hooks/use-zz-items.ts";
import { ZZ_ITEMS } from "#modules/zz-items/transport/zz-items.ts";
import { AddZzItem } from "#modules/zz-items/ui/add-zz-item.tsx";
import { ZzItemsList } from "#modules/zz-items/ui/zz-items-list.tsx";

export default function ZzItems() {
  const zzItems = useZzItems();
  const [adding, setAdding] = useState(false);
  const add = (
    <Button look="main" icon={icons.Plus} onClick={() => setAdding(true)}>
      Add
    </Button>
  );
  return (
    <Screen title="ZZ Items" ZzBack actions={zzItems.value?.length ? add : null}>
      <WaitingCard path={ZZ_ITEMS} name={({ title }) => String(title)} />
      <Loaded data={zzItems}>
        {(list) => (list.length ? <ZzItemsList list={list} /> : <Empty icon={icons.ZzIcon} tone="ZzTone" title="No zz items yet" text="Add the first one. It shows up here and on Home." action={add} />)}
      </Loaded>
      {adding ? <AddZzItem onClose={() => setAdding(false)} /> : null}
    </Screen>
  );
}
