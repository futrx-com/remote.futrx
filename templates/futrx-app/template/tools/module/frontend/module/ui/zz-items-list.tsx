import { useState } from "react";

import { icons } from "#core/ui/icons.ts";
import { moment } from "#core/services/format.ts";
import { Card, List, Row } from "#core/ui/card.tsx";
import { Field } from "#core/ui/field.tsx";
import { find } from "#modules/zz-items/services/find.ts";
import type { ZzItem as Entry } from "#modules/zz-items/transport/zz-items.ts";

const SEARCH_FROM = 8; // A short list needs no search.

export function ZzItemsList({ list }: { list: Entry[] }) {
  const [words, setWords] = useState("");
  const found = find(list, words);
  return (
    <>
      {list.length >= SEARCH_FROM ? <Field label="Search" type="search" value={words} onChange={setWords} /> : null}
      {found.length ? (
        <Card>
          <List label="ZZ Items">
            {found.map((zzItem) => (
              <Row key={zzItem.id} icon={icons.ZzIcon} tone="ZzTone" title={zzItem.title} text={moment(zzItem.createdAt)} to={`/zz-items/${zzItem.id}`} />
            ))}
          </List>
        </Card>
      ) : (
        <p className="hint">Nothing matches “{words}”.</p>
      )}
    </>
  );
}
