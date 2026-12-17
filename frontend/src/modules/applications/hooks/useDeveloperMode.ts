import { useEffect, useState } from "preact/hooks";
import type { ApplicationsController } from "./useApplications.ts";
import type { DeveloperStatus } from "@/modules/applications/models/application.ts";
import { applicationsService } from "@/modules/applications/services/applicationsService.ts";

export function useDeveloperMode(controller: ApplicationsController) {
  const [status, setStatus] = useState<DeveloperStatus>();
  const [error, setError] = useState("");
  const [feedback, setFeedback] = useState("");
  useEffect(() => {
    let current = true;
    applicationsService.developerMode().then(
      (value) => {
        if (current) {
          setStatus(value);
          setError("");
        }
      },
      (cause) => {
        if (current) setError((cause as Error).message);
      },
    );
    return () => {
      current = false;
    };
  }, [controller.packages]);
  async function toggle() {
    if (!status) return;
    setStatus(await applicationsService.developerMode(!status.enabled));
    setFeedback("");
  }
  async function upload(file: File) {
    setFeedback("");
    const pkg = await controller.uploadPrivate(file);
    const failures = pkg.upgraded?.filter((item) => item.error) ?? [];
    setFeedback(
      failures.length
        ? failures.map((item) => item.name + " — " + item.error).join("\n")
        : `${pkg.name} ${pkg.version} added to this server.`,
    );
  }
  return { status, error, feedback, toggle, upload };
}
