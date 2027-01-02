// Layer rules, enforced while you type and in CI (npm run lint).
// The flow is ui → hooks → services / state → transport; see src/README.md.
//
// Violations that existed when the rules were introduced are recorded in
// eslint-suppressions.json; only new ones fail. After fixing some, run
// `npm run lint -- --prune-suppressions` to shrink the list.
import boundaries from "eslint-plugin-boundaries";
import tseslint from "typescript-eslint";

const layer = (name) => [
  {
    type: `module-${name}`,
    pattern: `src/modules/*/${name}`,
    capture: ["module"],
  },
  { type: `core-${name}`, pattern: `src/core/${name}` },
];

const LAYERS = [
  "ui",
  "hooks",
  "services",
  "state",
  "transport",
  "models",
  "constants",
];
const ui = ["module-ui", "core-ui", "core-layouts", "screens"];
const services = ["module-services", "core-services"];
const state = ["module-state", "core-state"];
const transport = ["module-transport", "core-transport"];
const hooks = ["module-hooks", "core-hooks"];
const coreTypes = LAYERS.map((name) => `core-${name}`).concat("core-errors");
const moduleTypes = LAYERS.map((name) => `module-${name}`);

export default tseslint.config(
  {
    ignores: [
      "dist/**",
      "coverage/**",
      "node_modules/**",
      "public/**",
      "**/tests/**",
      "**/*.test.*",
    ],
  },
  {
    files: ["src/**/*.{ts,tsx}"],
    languageOptions: { parser: tseslint.parser },
    plugins: { boundaries },
    settings: {
      "import/resolver": {
        typescript: {
          project: ["config/web/tsconfig.json", "config/mobile/tsconfig.json"],
        },
      },
      "boundaries/dependency-nodes": [
        "import",
        "export",
        "dynamic-import",
        "require",
      ],
      "boundaries/files": [
        { category: "app-ui", pattern: "src/{main,App}.{web,desktop}.tsx" },
      ],
      "boundaries/elements": [
        ...LAYERS.flatMap(layer),
        { type: "core-errors", pattern: "src/core/errors" },
        { type: "core-layouts", pattern: "src/core/layouts" },
        { type: "screens", pattern: "src/screens" },
      ],
    },
    rules: {
      "boundaries/dependencies": [
        2,
        {
          default: "allow",
          policies: [
            {
              from: [
                { element: { types: ui } },
                { file: { categories: "app-ui" } },
              ],
              disallow: {
                to: {
                  element: { types: [...services, ...state, ...transport] },
                },
              },
              message:
                "ui must go through a hook, not {{ to.element.types.[0] }}",
            },
            {
              from: { element: { types: hooks } },
              disallow: { to: { element: { types: transport } } },
              message:
                "hooks must go through a service, not {{ to.element.types.[0] }}",
            },
            {
              from: { element: { types: services } },
              disallow: {
                to: { element: { types: [...state, ...ui, ...hooks] } },
              },
              message:
                "services hold no state and render nothing; {{ to.element.types.[0] }} is off limits",
            },
            {
              from: { element: { types: coreTypes } },
              disallow: { to: { element: { types: moduleTypes } } },
              message: "shared core layers never import feature modules",
            },
            {
              from: { element: { types: moduleTypes } },
              disallow: {
                to: {
                  element: {
                    type: "module-state",
                    captured: { module: "!{{ from.element.captured.module }}" },
                  },
                },
              },
              message: "state shared across modules belongs in core/state",
            },
          ],
        },
      ],
    },
  },
  {
    files: [
      "src/core/services/**/*.{ts,tsx}",
      "src/modules/*/services/**/*.{ts,tsx}",
      "src/screens/**/*.{ts,tsx}",
    ],
    rules: {
      "no-restricted-globals": [
        "error",
        {
          globals: [
            {
              name: "fetch",
              message:
                "Put HTTP requests in a transport client and call it from the service.",
            },
            {
              name: "XMLHttpRequest",
              message:
                "Put HTTP requests in a transport client and call it from the service.",
            },
          ],
          checkGlobalObject: true,
        },
      ],
    },
  },
);
