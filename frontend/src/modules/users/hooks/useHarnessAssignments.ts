import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { HarnessAssignments, User } from "@/modules/users/models/user.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { userService } from "@/modules/users/services/userService.ts";

export function useHarnessAssignments(users: User[]) {
  const { agentAuth } = useAuthContext();
  const [data, setData] = useState<HarnessAssignments | null>(null);
  const [email, setEmail] = useState("");
  const [keys, setKeys] = useState<string[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const epoch = useRef(0);
  const directory = users.map((u) => u.email).join("\n");
  const reload = useCallback(async (target: string, message = "") => {
    const id = ++epoch.current;
    setBusy(true);
    setError(message);
    try {
      const snapshot = await userService.assignments();
      if (epoch.current !== id) return;
      setData(snapshot);
      setKeys(
        snapshot.accounts
          .filter((a) => a.owner === target)
          .map((a) => a.provider + ":" + a.accountId),
      );
    } catch (err) {
      if (epoch.current === id) {
        setData(null);
        setError((err as Error).message);
      }
    } finally {
      if (epoch.current === id) setBusy(false);
    }
  }, []);
  useEffect(() => {
    setEmail("");
    void reload("");
    return () => {
      epoch.current++;
    };
  }, [directory, reload]);
  function edit(target: string) {
    setEmail(target);
    setKeys([]);
    if (target) void reload(target);
  }
  async function save() {
    if (!data || !email || busy) return;
    const id = ++epoch.current;
    setBusy(true);
    try {
      const snapshot = await userService.assign(email, data.revision, keys);
      agentAuth.assignmentsSaved(snapshot.revision);
      if (epoch.current !== id) return;
      setData(snapshot);
      setEmail("");
      setError("");
    } catch (err) {
      if (epoch.current === id) await reload(email, (err as Error).message);
    } finally {
      if (epoch.current === id) setBusy(false);
    }
  }
  function toggle(key: string) {
    setKeys((prev) =>
      prev.includes(key) ? prev.filter((item) => item !== key) : [...prev, key],
    );
  }
  return { data, email, keys, busy, error, edit, toggle, save };
}
