import { shortcutService } from "@/core/services/web/shortcutService.web.ts";
import { workspaceActionTooltipClass } from "@/core/services/web/workspaceActionTooltip.web.ts";

let nextTooltipId = 0;

/** Give DOM-rendered extension actions the workspace toolbar's tooltip. */
export function attachWorkspaceActionTooltip(
  button: HTMLButtonElement,
  text: string,
  placement: "below" | "left" = "below",
): () => void {
  const tooltip = document.createElement("span");
  tooltip.id = `workspace-extension-tooltip-${++nextTooltipId}`;
  tooltip.setAttribute("role", "tooltip");
  tooltip.textContent = text;
  button.classList.add("relative");
  button.setAttribute("aria-describedby", tooltip.id);
  button.appendChild(tooltip);

  let hovered = false;
  let focused = false;
  let dismissed = false;
  const isOpen = () => !dismissed && (hovered || focused);
  const update = () => {
    tooltip.className = workspaceActionTooltipClass(placement, isOpen());
    tooltip.setAttribute("aria-hidden", String(!isOpen()));
  };
  const events = new AbortController();
  const options = { signal: events.signal };
  button.addEventListener(
    "mouseenter",
    () => {
      hovered = true;
      dismissed = false;
      update();
    },
    options,
  );
  button.addEventListener(
    "mouseleave",
    () => {
      hovered = false;
      update();
    },
    options,
  );
  button.addEventListener(
    "focus",
    () => {
      focused = true;
      dismissed = false;
      update();
    },
    options,
  );
  button.addEventListener(
    "blur",
    () => {
      focused = false;
      dismissed = false;
      update();
    },
    options,
  );
  button.addEventListener(
    "keydown",
    (event) => {
      if (!isOpen() || !shortcutService.isDismiss(event)) return;
      dismissed = true;
      event.stopPropagation();
      update();
    },
    options,
  );
  update();

  return () => {
    events.abort();
    button.removeAttribute("aria-describedby");
    tooltip.remove();
  };
}
