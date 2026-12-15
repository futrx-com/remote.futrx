import { registerRootComponent } from "expo";
import { createElement } from "react";
import { SafeAreaProvider } from "react-native-safe-area-context";
import Screen from "#module-screen";

function App() {
  return createElement(SafeAreaProvider, null, createElement(Screen));
}

registerRootComponent(App);
