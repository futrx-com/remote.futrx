import { useEffect, useState } from "preact/hooks";
import { skillService } from "@/modules/chat/services/web/skillService.web.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/web/skill.web.ts";

export function useAvailableSkills(provider: ChatProvider, projectId?: string) {
  const [skills, setSkills] = useState<RegisteredSkill[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  useEffect(() => {
    let cancelled = false;
    setError("");
    setLoading(true);
    skillService
      .list(provider, projectId)
      .then((items) => {
        if (!cancelled) setSkills(items);
      })
      .catch((loadError) => {
        if (!cancelled) {
          setSkills([]);
          setError((loadError as Error).message || "Could not load skills");
        }
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [provider, projectId]);

  return { skills, loading, error };
}
