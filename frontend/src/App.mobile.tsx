import { useFonts } from "expo-font";
import { Geist_400Regular } from "@expo-google-fonts/geist/400Regular";
import { Geist_500Medium } from "@expo-google-fonts/geist/500Medium";
import { Geist_600SemiBold } from "@expo-google-fonts/geist/600SemiBold";
import { createElement, useEffect, useState } from "react";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Screen from "./router.mobile.tsx";

export default function App() {
  const [ready, error] = useFonts({
    Geist_400Regular,
    Geist_500Medium,
    Geist_600SemiBold,
  });
  const [preferencesReady, setPreferencesReady] = useState(false);
  useEffect(() => {
    void browserStorageService.ready.then(() => setPreferencesReady(true));
  }, []);
  if (!preferencesReady || (!ready && !error)) return null;
  return createElement(SafeAreaProvider, null, createElement(Screen));
}
