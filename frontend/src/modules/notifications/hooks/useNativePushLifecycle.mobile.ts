import { useEffect, useRef } from "react";
import { AppState, Platform } from "react-native";
import * as Notifications from "expo-notifications";
import { API_ROUTES } from "@/core/constants/routes";
import { request } from "@/core/services/mobile/mobileRemoteService";
import { nativePush } from "@/modules/notifications/services/nativePush";

export function useNativePushLifecycle({
  origin,
  account,
  chatId,
  openChat,
}: {
  origin: string;
  account?: string;
  chatId?: string;
  openChat: (id: string) => void;
}) {
  const open = useRef(openChat);
  open.current = openChat;
  const session = useRef({
    clientId: `native-${Date.now()}-${Math.random().toString(36).slice(2)}`,
    revision: 0,
  });
  const handled = useRef("");
  useEffect(() => {
    if (!account || !nativePush.available()) return;
    Notifications.setNotificationHandler({
      handleNotification: async () => ({
        shouldShowBanner: true,
        shouldShowList: true,
        shouldPlaySound: true,
        shouldSetBadge: false,
      }),
    });
    let active = true;
    function navigate(response: Notifications.NotificationResponse | null) {
      if (
        !active ||
        !response ||
        response.actionIdentifier !== Notifications.DEFAULT_ACTION_IDENTIFIER
      )
        return;
      const { identifier, content } = response.notification.request;
      if (handled.current === identifier) return;
      const data = content.data;
      if (
        typeof data?.origin !== "string" ||
        typeof data.chatId !== "string" ||
        !/^[a-zA-Z0-9_-]+$/.test(data.chatId)
      )
        return;
      try {
        if (new URL(data.origin).origin !== origin) return;
      } catch {
        return;
      }
      handled.current = identifier;
      open.current(data.chatId);
      void Notifications.clearLastNotificationResponseAsync();
    }
    const responses =
      Notifications.addNotificationResponseReceivedListener(navigate);
    navigate(Notifications.getLastNotificationResponse());
    const tokens = Notifications.addPushTokenListener(() => {
      void nativePush
        .owns(origin, account)
        .then((owned) => {
          if (active && owned) return nativePush.enable(origin, account);
        })
        .catch(() => undefined);
    });
    return () => {
      active = false;
      responses.remove();
      tokens.remove();
      Notifications.setNotificationHandler(null);
    };
  }, [origin, account]);

  useEffect(() => {
    if (!account || !chatId || Platform.OS === "web") return;
    function report(id: string) {
      void request(origin, API_ROUTES.push.presence, "POST", {
        chatId: id,
        clientId: session.current.clientId,
        revision: ++session.current.revision,
      }).catch(() => undefined);
    }
    const currentChat = chatId;
    const sync = () =>
      report(AppState.currentState === "active" ? currentChat : "");
    sync();
    const timer = setInterval(sync, 25_000);
    const listener = AppState.addEventListener("change", sync);
    return () => {
      clearInterval(timer);
      listener.remove();
      report("");
    };
  }, [origin, account, chatId]);
}
