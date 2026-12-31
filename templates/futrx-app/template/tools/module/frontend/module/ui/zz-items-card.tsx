import { icons } from "#core/ui/icons.ts";
import { moment } from "#core/services/format.ts";
import { LinkButton } from "#core/ui/button.tsx";
import { Card, List, Row } from "#core/ui/card.tsx";
import { useZzItems } from "#modules/zz-items/hooks/use-zz-items.ts";

const SHOWN = 3;

// The newest ones, for Home.
export function ZzItemsCard() {
  const { value: list } = useZzItems();
  return (
    <Card title="ZZ Items" icon={icons.ZzIcon} tone="ZzTone" action={<LinkButton to="/zz-items" look="plain">See all</LinkButton>}>
      {list?.length ? (
        <List label="Newest zz items">
          {list.slice(0, SHOWN).map((zzItem) => (
            <Row key={zzItem.id} title={zzItem.title} text={moment(zzItem.createdAt)} to={`/zz-items/${zzItem.id}`} />
          ))}
        </List>
      ) : (
        <p className="hint">{list ? "Nothing here yet." : "Loading"}</p>
      )}
    </Card>
  );
}
