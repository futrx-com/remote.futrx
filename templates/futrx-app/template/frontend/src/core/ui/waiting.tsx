import { useWaiting } from "#core/hooks/use-store.ts";
import { moment } from "#core/services/format.ts";
import { discard } from "#core/state/outbox.ts";
import { ask } from "#core/state/messages.ts";
import { IconButton } from "#core/ui/button.tsx";
import { Card, List, Row } from "#core/ui/card.tsx";
import { icons } from "#core/ui/icons.ts";

// What was added here without a connection and is not on the server yet. Shows nothing if there is none.
export function WaitingCard({ path, name }: { path: string; name: (body: Record<string, unknown>) => string }) {
  const list = useWaiting().filter((item) => item.path === path);
  if (!list.length) {
    return null;
  }
  async function askToDiscard(id: string) {
    if (await ask({ title: "Delete this?", text: "It is only on this device, so it can't be brought back.", action: "Delete", danger: true })) {
      discard(id);
    }
  }
  return (
    <Card title="Waiting for a connection">
      <List label="Waiting for a connection">
        {list.map(({ id, body, at, problem }) => (
          <Row key={id} title={name(body)} text={problem ? `Not saved: ${problem}` : moment(at)} end={<IconButton icon={icons.Trash2} label={`Delete ${name(body)}`} onClick={() => askToDiscard(id)} />} />
        ))}
      </List>
    </Card>
  );
}
