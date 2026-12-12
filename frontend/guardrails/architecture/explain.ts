// Plain-language explanations of the architecture checker's messages, for the
// annotations and pull request comment CI posts (scripts/check-architecture.ts
// --report). Each one says what is wrong, why the rule exists, and how to fix
// it. A message without an entry here is shown as it is.
//
// The layer flow they all describe: ui → hooks → services / state → transport.

export interface Explanation {
  title: string;
  why: string;
  fix: string;
}

/** "module-services" (an ESLint element type) → "a service". */
function layerName(type: string): string {
  const layer = type.replace(/^(module|core)-/, "");
  return (
    {
      services: "a service",
      state: "state (a store or context)",
      transport: "the transport layer (API client)",
      ui: "a UI component",
      hooks: "a hook",
      layouts: "a layout",
    }[layer] ?? type
  );
}

const EXPLANATIONS: [RegExp, (match: RegExpExecArray) => Explanation][] = [
  // ── Import rules (eslint.config.js) ─────────────────────────────────────
  [
    /^ui must go through a hook, not (\S+)$/,
    ([, target]) => ({
      title: `UI imports ${layerName(target)} directly`,
      why: "Components in `ui/` and pages may only use hooks. Hooks are the one place where the UI reaches services, state and transport.",
      fix: "Call it through a hook in this module's `hooks/` (add one if none fits), and use that hook in the component.",
    }),
  ],
  [
    /^hooks must go through a service, not (\S+)$/,
    ([, target]) => ({
      title: `Hook uses ${layerName(target)} directly`,
      why: "Hooks reach the backend through `services/`, which wrap `transport/`.",
      fix: "Call the transport from a function in this module's `services/`, and call that function from the hook.",
    }),
  ],
  [
    /^services hold no state and render nothing; (\S+) is off limits$/,
    ([, target]) => ({
      title: `Service imports ${layerName(target)}`,
      why: "Services are plain, stateless functions. They must not read state or depend on UI or hooks.",
      fix: "Pass what the service needs in as arguments. Let the hook read the state and call the service.",
    }),
  ],
  [
    /^shared core layers never import feature modules$/,
    () => ({
      title: "`core/` imports a feature module",
      why: "`core/` is shared by every module, so it cannot depend on one of them.",
      fix: "Move the shared part into `core/`, or move this code into the module that owns it.",
    }),
  ],
  [
    /^state shared across modules belongs in core\/state$/,
    () => ({
      title: "Module uses another module's state",
      why: "A module's `state/` is private to that module.",
      fix: "Move state that several modules share into `core/state/`, or use the other module's hook.",
    }),
  ],
  [
    /^Unexpected use of 'fetch'/,
    () => ({
      title: "Service calls `fetch` directly",
      why: "HTTP requests live in `transport/http/`, so services stay free of network details.",
      fix: "Add the request to a client in this module's `transport/http/` and call that client from the service.",
    }),
  ],

  // ── Layer rules (layerRules.ts) ─────────────────────────────────────────
  [
    /^services hold no state \((?:let )?(.+)\)$/,
    ([, name]) => ({
      title: `Service keeps state in \`${name}\``,
      why: `\`${name}\` keeps a value between calls, so the service is no longer stateless. A service must behave the same on every call.`,
      fix: "Keep the value in a store in this module's `state/` (or in the hook), and pass it to the service when it needs it.",
    }),
  ],
  [
    /^services stay free of (\S+)$/,
    ([, library]) => ({
      title: `Service imports \`${library}\``,
      why: "Services are plain TypeScript, so they work without Preact or Zustand.",
      fix: "Move the Preact or Zustand code into a hook or `state/`, and keep the service plain.",
    }),
  ],
  [
    /^ui\/ holds only \.tsx$/,
    () => ({
      title: "Non-component file in `ui/`",
      why: "`ui/` holds only `.tsx` components.",
      fix: "Move the file to the layer it belongs to: `hooks/`, `services/`, `models/` or `constants/`.",
    }),
  ],
  [
    /^hooks\/ holds only use\* hooks$/,
    () => ({
      title: "Non-hook file in `hooks/`",
      why: "Every file in `hooks/` is a hook whose name starts with `use`.",
      fix: "Rename it to `use…` if it is a hook. Otherwise move it to `services/`.",
    }),
  ],
  [
    /^(localStorage|sessionStorage|indexedDB) belongs in state\/$/,
    ([, storage]) => ({
      title: `\`${storage}\` used outside \`state/\``,
      why: "Browser storage is read and written only in `state/`.",
      fix: "Move this access into a store in this module's `state/`, and expose it through a hook.",
    }),
  ],
  [
    /^contexts belong in state\/$/,
    () => ({
      title: "Context created outside `state/`",
      why: "Contexts and their providers live in `state/`.",
      fix: "Move `createContext` and its provider into this module's `state/`.",
    }),
  ],
  [
    /^module layout: (\S+) is missing$/,
    ([, path]) => ({
      title: `Module folder missing: \`${path}\``,
      why: "Every module has the same folders: `ui`, `hooks`, `services`, `state`, `transport/http`, `transport/socket`, `models`, `constants`, `tests`, and a `README.md`.",
      fix: "Run `npm run new-module -- --all` in `frontend/` to add the missing folders.",
    }),
  ],
  [
    /^module layout: (\S+) is not a layer$/,
    ([, path]) => ({
      title: `Unexpected folder in module: \`${path}\``,
      why: "A module contains only its layer folders and `README.md`.",
      fix: "Move the contents into the matching layer folder.",
    }),
  ],
  [
    /^module layout: (\S+) belongs in src\/pages\/$/,
    ([, path]) => ({
      title: `Pages inside a module: \`${path}\``,
      why: "Route screens live in `src/pages/`, not inside a module.",
      fix: "Move them to `src/pages/` and render the module's UI from there.",
    }),
  ],

  // ── Store rules (storeArchitecture.ts) ──────────────────────────────────
  [
    /must declare models and contracts in models\/$/,
    () => ({
      title: "Type declared in a store file",
      why: "Store files hold only the store. Types and interfaces live in `models/`.",
      fix: "Move the type to this module's `models/` and import it.",
    }),
  ],
  [
    /must (import Zustand's vanilla store|use Zustand createStore)$/,
    () => ({
      title: "Store not built with `zustand/vanilla`",
      why: "Every `*Store.ts` is created with `createStore` from `zustand/vanilla`.",
      fix: "Build the store with `createStore` imported from `zustand/vanilla`.",
    }),
  ],
  [
    /must declare named fixed defaults and settings in config\/$/,
    () => ({
      title: "Named constant declared in a store file",
      why: "Fixed defaults and settings do not live in store files.",
      fix: "Move the constant out of the store file and import it.",
    }),
  ],
  [
    /^modules that differ only in case/,
    () => ({
      title: "File names differ only in case",
      why: "macOS and Windows treat them as the same file, so the build breaks there even though Linux CI passes.",
      fix: "Rename one of the files so the names differ by more than case.",
    }),
  ],
];

export function explain(message: string): Explanation {
  for (const [pattern, explanation] of EXPLANATIONS) {
    const match = pattern.exec(message);
    if (match) return explanation(match);
  }
  return { title: message, why: "", fix: "" };
}
