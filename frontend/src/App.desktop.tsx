import { ConnectScreen } from "@/screens/connect/ui/desktop/screen.tsx";

// The desktop app bundles only this screen. Once connected, its window shows
// the server's own web app.
export function App() {
  return <ConnectScreen />;
}
