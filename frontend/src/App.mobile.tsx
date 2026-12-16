import { useFonts } from "expo-font";
import { Geist_400Regular } from "@expo-google-fonts/geist/400Regular";
import { Geist_500Medium } from "@expo-google-fonts/geist/500Medium";
import { Geist_600SemiBold } from "@expo-google-fonts/geist/600SemiBold";
import { createElement } from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Screen from "./router.mobile.tsx";

export default function App() {
  const [ready, error] = useFonts({
    Geist_400Regular,
    Geist_500Medium,
    Geist_600SemiBold,
  });
  if (!ready && !error) return null;
  return createElement(SafeAreaProvider, null, createElement(Screen));
}
