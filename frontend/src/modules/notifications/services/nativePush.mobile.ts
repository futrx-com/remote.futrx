import AsyncStorage from "@react-native-async-storage/async-storage";
import Constants from "expo-constants";
import * as Notifications from "expo-notifications";
import { Platform } from "react-native";
import { API_ROUTES } from "@/core/constants/routes";
import { request } from "@/core/services/mobile/mobileRemoteService";

const routes = API_ROUTES.push;

function key(origin: string, account: string) {
  return `remote.push:${origin}:${account.trim().toLowerCase()}`;
}

function projectId() {
  const value =
    Constants.easConfig?.projectId ??
    Constants.expoConfig?.extra?.eas?.projectId;
  return typeof value === "string" && value ? value : undefined;
}

export const nativePush = {
  available() {
    return Platform.OS !== "web" && !!projectId();
  },
  async permission() {
    return (await Notifications.getPermissionsAsync()).granted;
  },
  async configured(origin: string) {
    return (await request<{ enabled: boolean }>(origin, routes.config)).enabled;
  },
  async owns(origin: string, account: string) {
    const endpoint = await AsyncStorage.getItem(key(origin, account));
    if (!endpoint) return false;
    return (
      await request<{ owned: boolean }>(
        origin,
        routes.subscriptionStatus,
        "POST",
        { endpoint },
      )
    ).owned;
  },
  async enable(origin: string, account: string) {
    const id = projectId();
    if (!id) throw Error("Push credentials are missing from this app build.");
    if (Platform.OS === "android") {
      await Notifications.setNotificationChannelAsync("remote", {
        name: "Remote",
        importance: Notifications.AndroidImportance.HIGH,
      });
    }
    const permission = await Notifications.getPermissionsAsync();
    if (
      !permission.granted &&
      !(await Notifications.requestPermissionsAsync()).granted
    ) {
      throw Error(
        "Allow notifications in your device settings to receive alerts.",
      );
    }
    const { data: endpoint } = await Notifications.getExpoPushTokenAsync({
      projectId: id,
    });
    const registration = key(origin, account);
    const previous = await AsyncStorage.getItem(registration);
    await request(origin, routes.subscriptions, "POST", {
      endpoint,
      transport: "expo",
    });
    try {
      await AsyncStorage.setItem(registration, endpoint);
    } catch (error) {
      await request(origin, routes.subscriptions, "DELETE", { endpoint });
      throw error;
    }
    if (previous && previous !== endpoint) {
      await request(origin, routes.subscriptions, "DELETE", {
        endpoint: previous,
      });
    }
  },
  async disable(origin: string, account: string) {
    if (Platform.OS === "web") return;
    const registration = key(origin, account);
    const endpoint = await AsyncStorage.getItem(registration);
    if (!endpoint) return;
    await request(origin, routes.subscriptions, "DELETE", { endpoint });
    await AsyncStorage.removeItem(registration);
  },
  async test(origin: string, account: string) {
    const endpoint = await AsyncStorage.getItem(key(origin, account));
    if (!endpoint) throw Error("Turn on notifications for this device first.");
    await request(origin, routes.test, "POST", { endpoint });
  },
};
