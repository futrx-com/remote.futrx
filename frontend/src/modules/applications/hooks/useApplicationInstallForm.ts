import type { SyntheticEvent } from "react";
import { useState } from "react";
import type { AppApplication } from "@/modules/applications/models/application.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { prepareInstallRequest } from "@/modules/applications/services/prepareInstallRequest.ts";

export function useApplicationInstallForm(
  application: AppApplication,
  asksForPort: boolean,
  onInstall: ApplicationsController["install"],
) {
  const [name, setName] = useState(application.name);
  const [env, setEnv] = useState<Record<string, string>>({});
  const [externalPort, setExternalPort] = useState<string>("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [requested, setRequested] = useState(false);

  const submit = async (event?: Pick<SyntheticEvent, "preventDefault">) => {
    event?.preventDefault();
    if (busy) return;
    setBusy(true);
    setErr(null);
    try {
      await onInstall(
        prepareInstallRequest(
          application,
          { name, env, externalPort },
          asksForPort,
        ),
      );
      setRequested(true);
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  return {
    name,
    setName,
    env,
    setEnv,
    externalPort,
    setExternalPort,
    busy,
    err,
    requested,
    submit,
  };
}
