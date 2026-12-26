import { createRoot } from "react-dom/client";
import { App } from "@/App.desktop.tsx";
import "@fontsource-variable/geist";
import "@/index.css";

const theme = matchMedia("(prefers-color-scheme: light)").matches
  ? "light"
  : "dark";
document.documentElement.dataset.theme = theme;
document.documentElement.classList.add(theme);

createRoot(document.getElementById("root")!).render(<App />);
