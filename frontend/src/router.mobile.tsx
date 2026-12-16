import { Platform } from "react-native";
import Remote from "./screens/chat/ui/mobile/screen";

export default function MobileRouter() {
  const section = Platform.OS === "web" ? window.location.pathname : "";
  return (
    <Remote
      tab={
        section === "/settings"
          ? "appearance"
          : section === "/applications"
            ? "applications"
            : undefined
      }
    />
  );
}
