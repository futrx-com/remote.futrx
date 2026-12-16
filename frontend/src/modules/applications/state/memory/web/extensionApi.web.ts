import {
  openWorkspaceFile,
  workspaceFileEditorUrl,
} from "@/core/state/memory/web/openWorkspaceFile.web.ts";
import {
  EXTENSION_API_VERSION,
  EXTENSION_SLOTS,
  SLOT_ICON_APPEARANCE,
} from "@/modules/applications/constants/web/extensions.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  AppBackendInstance,
  AppApplication,
} from "@/modules/applications/models/application.ts";
import type {
  ExtensionApi,
  ExtensionButton,
  ExtensionIconButton,
  ExtensionRegistry,
  ExtensionSlotContext,
  ExtensionVisibility,
} from "@/modules/applications/models/extension.ts";
import { extensionEventService } from "@/core/state/memory/web/extensionEvents.web.ts";
import { createBackendApi } from "@/modules/applications/transport/http/web/extensionBackend.web.ts";
import { openExtensionPopup } from "@/modules/applications/services/web/extensionPopup.web.ts";
import { fileOpenerStore } from "@/core/state/memory/web/fileOpenerStore.web.ts";
import { attachWorkspaceActionTooltip } from "@/modules/applications/state/memory/web/workspaceActionTooltip.web.ts";

const BUTTON_BASE =
  "inline-flex items-center gap-1.5 rounded-control px-2 py-1 text-[12px] " +
  "font-medium transition active:scale-[0.97]";
const BUTTON_VARIANT = {
  ghost: "text-ink-300 hover:bg-tint-strong hover:text-ink-50",
  solid: "bg-accent-blue text-on-accent hover:opacity-90",
} as const;
const ICON_BUTTON_BASE =
  "inline-flex flex-none items-center justify-center rounded-control " +
  "text-ink-400 transition-colors hover:bg-tint-strong hover:text-ink-50 " +
  "active:scale-[0.97]";

export function createExtensionApi(
  application: AppApplication,
  visibility: ExtensionVisibility,
  backends: AppBackendInstance[] | (() => AppBackendInstance[]),
  registry: ExtensionRegistry,
  currentApplication: () => AppApplication = () => application,
): ExtensionApi {
  const views = application.ui?.views ?? {};
  const assetUrl = (assetPath: string) =>
    API_ROUTES.applications.uiAsset(application.id, assetPath);
  const viewUrl = (name: string) => {
    const relativePath = views[name];
    return relativePath ? assetUrl(relativePath) : null;
  };

  return {
    apiVersion: EXTENSION_API_VERSION,
    get application() {
      const current = currentApplication();
      return {
        id: current.id,
        name: current.name,
        version: current.version,
        icon: current.icon,
        web: current.web ? { ...current.web } : undefined,
      };
    },
    install: {
      global: visibility.global,
      projectIds: [...visibility.projectIds],
    },
    slots: EXTENSION_SLOTS,
    ui: {
      register: (slot, render, options) =>
        registry.register(application.id, slot, render, options),
      addButton: (slot, button) =>
        registry.register(
          application.id,
          slot,
          (host, context) => {
            host.appendChild(renderButton(button, context));
          },
          { order: button.order, when: button.when },
        ),
      addIconButton: (slot, button) =>
        registry.register(
          application.id,
          slot,
          (host, context) => {
            const element = renderIconButton(button, context);
            host.appendChild(element);
            if (context.slot === EXTENSION_SLOTS.chatHeaderActions) {
              return attachWorkspaceActionTooltip(
                element,
                button.title ?? button.label,
                context.tooltipPlacement,
              );
            }
          },
          { order: button.order, when: button.when },
        ),
      openPopup: openExtensionPopup,
      registerDrawer: (options) =>
        registry.registerDrawer(application.id, options),
      registerSurface: (options) =>
        registry.registerDrawer(application.id, {
          ...options,
          surfaceOnly: true,
        }),
      refreshVisibility: () => registry.refreshVisibility(),
    },
    events: {
      on: (name, handler) =>
        extensionEventService.on(application.id, name, handler),
    },
    views: {
      url: viewUrl,
      load: async (name) => {
        const url = viewUrl(name);
        if (!url) throw new Error(`unknown view "${name}"`);
        const response = await fetch(url, { credentials: "same-origin" });
        if (!response.ok) {
          throw new Error(`view "${name}" failed: ${response.status}`);
        }
        return response.text();
      },
    },
    assets: { url: assetUrl },
    files: {
      open: openWorkspaceFile,
      editorUrl: workspaceFileEditorUrl,
      registerOpener: (open) =>
        fileOpenerStore
          .getState()
          .register(application.id, [...visibility.projectIds], open),
    },
    backend: createBackendApi(application, backends),
    log: (...args) => console.info(`[extension:${application.id}]`, ...args),
  };
}

function renderIconButton(
  button: ExtensionIconButton,
  context: ExtensionSlotContext,
): HTMLButtonElement {
  const appearance = SLOT_ICON_APPEARANCE[context.slot];
  const element = document.createElement("button");
  element.type = "button";
  element.className = `${ICON_BUTTON_BASE} ${appearance.button}`;
  element.setAttribute("aria-label", button.label);
  if (context.slot !== EXTENSION_SLOTS.chatHeaderActions) {
    element.title = button.title ?? button.label;
  }

  const icon = document.createElement("span");
  icon.className = `grid place-items-center ${appearance.icon} [&>svg]:h-full [&>svg]:w-full`;
  icon.setAttribute("aria-hidden", "true");
  icon.innerHTML = button.icon;
  element.appendChild(icon);

  attachHandler(element, () => button.onClick(context));
  return element;
}

function renderButton(
  button: ExtensionButton,
  context: ExtensionSlotContext,
): HTMLButtonElement {
  const element = document.createElement("button");
  element.type = "button";
  element.className = `${BUTTON_BASE} ${BUTTON_VARIANT[button.variant ?? "ghost"]}`;
  if (button.title) element.title = button.title;
  if (button.icon) {
    const icon = document.createElement("span");
    icon.className = "inline-flex h-4 w-4 items-center justify-center";
    icon.innerHTML = button.icon;
    element.appendChild(icon);
  }
  element.appendChild(document.createTextNode(button.label));
  attachHandler(element, () => button.onClick(context));
  return element;
}

function attachHandler(element: HTMLElement, handler: () => void): void {
  element.addEventListener("click", (event) => {
    event.preventDefault();
    event.stopPropagation();
    try {
      handler();
    } catch (error) {
      console.error("[extensions] button handler failed", error);
    }
  });
}
