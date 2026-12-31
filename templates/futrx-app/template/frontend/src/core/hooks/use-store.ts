import { useSyncExternalStore } from "react";

import { messages, subscribeMessages } from "#core/state/messages.ts";
import { subscribeOutbox, waiting } from "#core/state/outbox.ts";
import { installOffer, subscribeInstall } from "#core/platform/install.ts";
import { isOnline, subscribeNetwork } from "#core/platform/network.ts";

export const useMessages = () => useSyncExternalStore(subscribeMessages, messages);
export const useInstallOffer = () => useSyncExternalStore(subscribeInstall, installOffer);
export const useWaiting = () => useSyncExternalStore(subscribeOutbox, waiting);
export const useOnline = () => useSyncExternalStore(subscribeNetwork, isOnline);
