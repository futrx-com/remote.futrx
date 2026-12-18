import { createRoot } from "react-dom/client";
import { App } from "@/App.web.tsx";
// Geist ships with the app, so no request leaves the server for a font.
import "@fontsource-variable/geist";
import "@fontsource-variable/geist-mono";
import "@/index.css";

const root = document.getElementById("root")!;
createRoot(root).render(<App />);
