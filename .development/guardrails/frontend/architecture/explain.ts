// Plain-language explanations of the architecture checker's messages, for the
// annotations and review comments CI posts (check-architecture.ts --report).
// Each one says what is wrong, why the rule exists, how to fix it, and which
// guideline in the frontend guardrails (../README.md) it breaks. A message without an entry
// here is shown as it is.
//
// The guideline quotes are checked against ../README.md on every run
// (checkGuardrailQuotes), so editing a quoted sentence there fails the check
// until the quote here is updated too.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const GUARDRAILS_PATH = fileURLToPath(new URL("../README.md", import.meta.url));

export interface Guardrail {
  /** The guide's name, and its path from the repository root. */
  guide: string;
  path: string;
  /** A `##` heading in the guardrails README. */
  section: string;
  /** Its anchor, as GitHub builds it from the heading. */
  anchor: string;
  /** A sentence from that section, word for word. */
  quote: string;
}

export interface Explanation {
  title: string;
  why: string;
  fix: string;
  guardrail: Guardrail | null;
}

interface Entry {
  pattern: RegExp;
  section: string;
  quote: string;
  explain: (match: RegExpExecArray) => Omit<Explanation, "guardrail">;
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

const ENTRIES: Entry[] = [
  // ── Import rules (eslint.config.js) ─────────────────────────────────────
  {
    pattern: /^ui must go through a hook, not (\S+)$/,
    section: "Modules",
    quote: "Access services, state, and transport from UI through hooks.",
    explain: ([, target]) => ({
      title: `UI imports ${layerName(target)} directly`,
      why: "Components in `ui/` and pages may only use hooks. Hooks are the one place where the UI reaches services, state and transport.",
      fix: "Call it through a hook in this module's `hooks/` (add one if none fits), and use that hook in the component.",
    }),
  },
  {
    pattern: /^hooks must go through a service, not (\S+)$/,
    section: "Modules",
    quote:
      "Services and state can use transport, and hooks reach transport through a service.",
    explain: ([, target]) => ({
      title: `Hook uses ${layerName(target)} directly`,
      why: "Hooks reach the backend through `services/`, which wrap `transport/`.",
      fix: "Call the transport from a function in this module's `services/`, and call that function from the hook.",
    }),
  },
  {
    pattern: /^services hold no state and render nothing; (\S+) is off limits$/,
    section: "Modules",
    quote: "Stateless business rules, formatting, and transformations.",
    explain: ([, target]) => ({
      title: `Service imports ${layerName(target)}`,
      why: "Services are plain, stateless functions. They must not read state or depend on UI or hooks.",
      fix: "Pass what the service needs in as arguments. Let the hook read the state and call the service.",
    }),
  },
  {
    pattern: /^shared core layers never import feature modules$/,
    section: "Core",
    quote: "Shared core layers depend on other core layers.",
    explain: () => ({
      title: "`core/` imports a feature module",
      why: "`core/` is shared by every module, so it cannot depend on one of them.",
      fix: "Move the shared part into `core/`, or move this code into the module that owns it.",
    }),
  },
  {
    pattern: /^state shared across modules belongs in core\/state$/,
    section: "Modules",
    quote: "Keep module state private to its owner.",
    explain: () => ({
      title: "Module uses another module's state",
      why: "A module's `state/` is private to that module.",
      fix: "Move state that several modules share into `core/state/`, or use the other module's hook.",
    }),
  },
  {
    pattern: /^Unexpected use of 'fetch'/,
    section: "Modules",
    quote:
      "Place HTTP calls in transport and call the transport client from the service.",
    explain: () => ({
      title: "Service calls `fetch` directly",
      why: "HTTP requests live in `transport/http/`, so services stay free of network details.",
      fix: "Add the request to a client in this module's `transport/http/` and call that client from the service.",
    }),
  },

  // ── Layer rules (layerRules.ts) ─────────────────────────────────────────
  {
    pattern: /^services hold no state \((?:let )?(.+)\)$/,
    section: "Modules",
    quote: "Keep services free of mutable state, Preact, and Zustand.",
    explain: ([, name]) => ({
      title: `Service keeps state in \`${name}\``,
      why: `\`${name}\` keeps a value between calls, so the service is no longer stateless. A service must behave the same on every call.`,
      fix: "Keep the value in a store in this module's `state/` (or in the hook), and pass it to the service when it needs it.",
    }),
  },
  {
    pattern: /^services stay free of (\S+)$/,
    section: "Modules",
    quote: "Keep services free of mutable state, Preact, and Zustand.",
    explain: ([, library]) => ({
      title: `Service imports \`${library}\``,
      why: "Services are plain TypeScript, so they work without Preact or Zustand.",
      fix: "Move the Preact or Zustand code into a hook or `state/`, and keep the service plain.",
    }),
  },
  {
    pattern: /^ui\/ holds only \.tsx$/,
    section: "Modules",
    quote:
      "Reusable Preact components and effects tied to their rendering or lifecycle. Use `.tsx` files.",
    explain: () => ({
      title: "Non-component file in `ui/`",
      why: "`ui/` holds only `.tsx` components.",
      fix: "Move the file to the layer it belongs to: `hooks/`, `services/`, `models/` or `constants/`.",
    }),
  },
  {
    pattern: /^hooks\/ holds only use\* hooks$/,
    section: "Modules",
    quote:
      "`use*` interfaces that expose services and state to pages and components.",
    explain: () => ({
      title: "Non-hook file in `hooks/`",
      why: "Every file in `hooks/` is a hook whose name starts with `use`.",
      fix: "Rename it to `use…` if it is a hook. Otherwise move it to `services/`.",
    }),
  },
  {
    pattern: /^(localStorage|sessionStorage|indexedDB) belongs in state\/$/,
    section: "Modules",
    quote: "Put browser storage access and context creation in `state/`.",
    explain: ([, storage]) => ({
      title: `\`${storage}\` used outside \`state/\``,
      why: "Browser storage is read and written only in `state/`.",
      fix: "Move this access into a store in this module's `state/`, and expose it through a hook.",
    }),
  },
  {
    pattern: /^contexts belong in state\/$/,
    section: "Modules",
    quote: "Put browser storage access and context creation in `state/`.",
    explain: () => ({
      title: "Context created outside `state/`",
      why: "Contexts and their providers live in `state/`.",
      fix: "Move `createContext` and its provider into this module's `state/`.",
    }),
  },
  {
    pattern: /^module layout: (\S+) is missing$/,
    section: "Modules",
    quote: "Scaffold new modules with `npm run new-module -- <name>`.",
    explain: ([, path]) => ({
      title: `Module folder missing: \`${path}\``,
      why: "Every module has the same folders: `ui/web`, `ui/mobile`, `ui/desktop`, `hooks`, `services`, `state`, `transport`, `models`, `constants`, `tests`, and a `README.md`.",
      fix: "Run `npm run new-module -- --all` in `frontend/` to add the missing folders.",
    }),
  },
  {
    pattern: /^module layout: (\S+) breaks the flat layer$/,
    section: "Entry points and pages",
    quote:
      "In a module, only `ui/` has platform folders; every other layer is flat.",
    explain: ([, path]) => ({
      title: `Folder inside a flat layer: \`${path}\``,
      why: "A module's layers other than `ui/` hold files only, told apart by their suffix.",
      fix: "Move the files up into the layer itself and keep their `.web`, `.mobile` or `.desktop` suffix.",
    }),
  },
  {
    pattern: /^module layout: (\S+) is not a layer$/,
    section: "Modules",
    quote:
      "Use a service for stateless helpers and keep the module layers free of `utils/`.",
    explain: ([, path]) => ({
      title: `Unexpected folder in module: \`${path}\``,
      why: "A module contains only its layer folders and `README.md`.",
      fix: "Move the contents into the matching layer folder.",
    }),
  },
  {
    pattern:
      /^module layout: (\S+) belongs in src\/screens\/[^/]+\/ui\/(web|mobile)\/$/,
    section: "Entry points and pages",
    quote:
      "Give every top-level page area a folder under `src/screens/`, with a subdirectory under `ui/` for each supported platform.",
    explain: ([, path]) => ({
      title: `Pages inside a module: \`${path}\``,
      why: "Route screens are grouped by feature under `src/screens/`.",
      fix: "Move the screen to the feature’s platform directory under `src/screens/` and render the module's UI from there.",
    }),
  },

  {
    pattern:
      /^(web|mobile|desktop|shared) code cannot import (web|mobile|desktop) code \((.+)\)$/,
    section: "Entry points and pages",
    quote:
      "Web, mobile and desktop code each import their own and shared files, and shared code imports shared files only.",
    explain: ([, from, to, target]) => ({
      title: `${from[0].toUpperCase()}${from.slice(1)} code imports ${to} code`,
      why: `\`${target}\` is ${to}-only, so ${from} code cannot depend on it.`,
      fix:
        from === "shared"
          ? `Give this file the \`.${to}\` suffix if it is ${to}-only. Otherwise move what it needs into a shared file with no suffix.`
          : `Use a \`.${from}\` file, or move what both platforms need into a shared file with no suffix.`,
    }),
  },
  {
    pattern:
      /^(?:\.(\w+) files belong in \w+\/|files in (\w+)\/ end in \.\w+)$/,
    section: "Entry points and pages",
    quote:
      "In `core/`, every other layer keeps platform files in its `web/`, `mobile/` and `desktop/` folders, and shared files beside those folders.",
    explain: ([, suffix, folder]) => ({
      title: "Platform file and folder do not match",
      why: "A file's platform is read from both its folder and its suffix, so they have to agree.",
      fix: suffix
        ? `Move the file into the layer's \`${suffix}/\` folder.`
        : `Add the \`.${folder}\` suffix, or move a shared file out of \`${folder}/\`.`,
    }),
  },

  {
    pattern: /^state\/ is split by kind first, as in (.+)$/,
    section: "Entry points and pages",
    quote:
      "`state/` is split by kind first, then by platform, as in `state/memory/web/`.",
    explain: ([, example]) => ({
      title: "Platform folder outside a state kind",
      why: "State is grouped by how it is kept before it is grouped by platform.",
      fix: `Move the file under a kind, such as \`${example}\`.`,
    }),
  },

  // ── Store rules (storeArchitecture.ts) ──────────────────────────────────
  {
    pattern: /must declare models and contracts in models\/$/,
    section: "Modules",
    quote: "Feature types, interfaces, and constants.",
    explain: () => ({
      title: "Type declared in a store file",
      why: "Store files hold only the store. Types and interfaces live in `models/`.",
      fix: "Move the type to this module's `models/` and import it.",
    }),
  },
  {
    pattern: /must (import Zustand's vanilla store|use Zustand createStore)$/,
    section: "Modules",
    quote:
      "Stores, contexts, providers, stateful commands, and browser persistence.",
    explain: () => ({
      title: "Store not built with `zustand/vanilla`",
      why: "Every `*Store.ts` is created with `createStore` from `zustand/vanilla`.",
      fix: "Build the store with `createStore` imported from `zustand/vanilla`.",
    }),
  },
  {
    pattern: /must declare named fixed defaults and settings in config\/$/,
    section: "Modules",
    quote: "Feature types, interfaces, and constants.",
    explain: () => ({
      title: "Named constant declared in a store file",
      why: "Fixed defaults and settings do not live in store files.",
      fix: "Move the constant out of the store file and import it.",
    }),
  },
  {
    pattern: /^modules that differ only in case/,
    section: "Run the architecture check",
    quote:
      "for module layout, state placement, store structure, and case-insensitive file names.",
    explain: () => ({
      title: "File names differ only in case",
      why: "macOS and Windows treat them as the same file, so the build breaks there even though Linux CI passes.",
      fix: "Rename one of the files so the names differ by more than case.",
    }),
  },
];

/** "Entry points and pages" → "entry-points-and-pages", as GitHub does. */
function anchorOf(section: string): string {
  return section
    .toLowerCase()
    .replace(/[^\w\- ]/g, "")
    .replaceAll(" ", "-");
}

export function explain(message: string): Explanation {
  for (const { pattern, section, quote, explain } of ENTRIES) {
    const match = pattern.exec(message);
    if (match)
      return {
        ...explain(match),
        guardrail: {
          guide: "Frontend guardrails",
          path: ".development/guardrails/frontend/README.md",
          section,
          anchor: anchorOf(section),
          quote,
        },
      };
  }
  return { title: message, why: "", fix: "", guardrail: null };
}

/** Every quoted guideline still appears, word for word, in its section. */
export function checkGuardrailQuotes(): void {
  const text = readFileSync(GUARDRAILS_PATH, "utf8");
  const sections = new Map<string, string>();
  for (const part of text.split(/^## /m).slice(1)) {
    const newline = part.indexOf("\n");
    sections.set(part.slice(0, newline).trim(), part.slice(newline));
  }
  const missing = ENTRIES.filter(
    ({ section, quote }) =>
      !sections.get(section)?.replace(/\s+/g, " ").includes(quote),
  ).map(({ section, quote }) => `"${quote}" (## ${section})`);
  assert.ok(
    missing.length === 0,
    `.development/guardrails/frontend/README.md no longer contains these sentences quoted in .development/guardrails/frontend/architecture/explain.ts; update the quotes there: ${missing.join("; ")}`,
  );
}
