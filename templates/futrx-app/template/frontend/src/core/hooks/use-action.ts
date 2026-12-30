import { useRef, useState } from "react";

// Runs one thing at a time and keeps its error, for a button or a form.
export function useAction() {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const running = useRef(false);

  async function run(action: () => Promise<unknown>): Promise<boolean> {
    if (running.current) {
      return false;
    }
    running.current = true;
    setBusy(true);
    setError("");
    try {
      await action();
      return true;
    } catch (problem) {
      setError(problem instanceof Error ? problem.message : "Something went wrong. Try again.");
      return false;
    } finally {
      running.current = false;
      setBusy(false);
    }
  }

  return { busy, error, run };
}
