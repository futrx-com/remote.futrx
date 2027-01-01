import { createRoot } from "react-dom/client";

import { App } from "./app.tsx";
import { tabs } from "./screens/registry.ts";
import "#core/styles/brand.css";
import "#core/styles/tokens.css";
import "#core/styles/base.css";
import "#core/styles/shell.css";
import "#core/styles/kit.css";
import "#core/styles/forms.css";
import "#core/styles/overlays.css";
import "#core/styles/navigation.css";
import { keepFresh } from "#core/state/data.ts";
import { startOutbox } from "#core/state/outbox.ts";
import { startRouter } from "#core/state/router.ts";
import { startUpdates } from "#core/state/updates.ts";
import { renewPush } from "#core/platform/push.ts";
import { keepSaved } from "#core/platform/storage.ts";
import { installed } from "#core/platform/device.ts";

startRouter(tabs);
keepFresh();
startOutbox();
startUpdates();
renewPush().catch((error) => console.warn("Notifications could not be renewed:", error.message));
if (installed) {
  keepSaved();
}

const place = document.getElementById("app");
if (place) {
  place.textContent = ""; // Removes the start picture.
  createRoot(place).render(<App />);
}
