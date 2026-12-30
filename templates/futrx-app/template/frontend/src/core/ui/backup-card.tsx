import { useBackup } from "#core/hooks/use-backup.ts";
import { moment } from "#core/services/format.ts";
import { Button } from "#core/ui/button.tsx";
import { Card } from "#core/ui/card.tsx";
import { icons } from "#core/ui/icons.ts";
import { ErrorNote } from "#core/ui/states.tsx";

export function BackupCard({ name }: { name: string }) {
  const { madeAt, busy, error, save } = useBackup();
  return (
    <Card title="Your data" icon={icons.Download} tone="teal">
      <div className="form">
        <p>
          Saved on your server and copied every night.{" "}
          {madeAt ? `Last copy: ${moment(madeAt)}. ` : madeAt === null ? "The first copy is made tonight. " : ""}Keep one somewhere else too, in case the server is lost.
        </p>
        <ErrorNote>{error}</ErrorNote>
        <Button icon={icons.Download} busy={busy} onClick={() => save(name)}>
          Download a copy
        </Button>
      </div>
    </Card>
  );
}
