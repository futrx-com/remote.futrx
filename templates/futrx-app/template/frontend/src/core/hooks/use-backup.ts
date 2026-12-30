import { useAction } from "#core/hooks/use-action.ts";
import { useData } from "#core/hooks/use-data.ts";
import { saveFile } from "#core/platform/files.ts";
import { download } from "#core/transport/request.ts";

const BACKUP = "/api/backup";

export function useBackup() {
  const { value } = useData<{ madeAt: string | null }>(BACKUP);
  const { busy, error, run } = useAction();
  return {
    madeAt: value?.madeAt,
    busy,
    error,
    save: (name: string) => run(async () => saveFile(`${name} ${new Date().toISOString().slice(0, 10)}.db`, await download(`${BACKUP}/file`)))
  };
}
