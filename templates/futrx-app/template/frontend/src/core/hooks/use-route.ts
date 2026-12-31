import { useSyncExternalStore } from "react";

import { route, subscribeRoute } from "#core/state/router.ts";

export const useRoute = () => useSyncExternalStore(subscribeRoute, route);
