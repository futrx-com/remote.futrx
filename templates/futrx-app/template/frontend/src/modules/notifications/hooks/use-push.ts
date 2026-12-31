import { useCallback, useEffect, useState } from "react";

import { useAction } from "#core/hooks/use-action.ts";
import { type PushState, pushState, testPush, turnPushOff, turnPushOn } from "#core/platform/push.ts";

export function usePush() {
  const [state, setState] = useState<PushState | null>(null);
  const { busy, error, run } = useAction();
  const look = useCallback(() => pushState().then(setState, () => setState("off")), []);
  useEffect(() => {
    look();
  }, [look]);
  const then = (action: () => Promise<void>) => () => run(() => action().finally(look));
  return { state, busy, error, turnOn: then(turnPushOn), turnOff: then(turnPushOff), test: then(testPush) };
}
