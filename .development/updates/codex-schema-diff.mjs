// codex-schema-diff.mjs compares two app-server JSON schemas, as
// `codex app-server generate-json-schema` writes them, in what Remote uses:
// the methods named in its Codex integration's Go code, their parameters and
// responses, and every definition those reach. It prints Markdown: "!" marks
// a change that can break Remote (something removed, newly required, or of
// another type), "+" an addition, which is safe unless Remote must handle it.
//
//   node codex-schema-diff.mjs OLD_SCHEMA_DIR NEW_SCHEMA_DIR GO_DIR...
import { readFileSync, readdirSync, statSync } from "node:fs";
import { join } from "node:path";

const [oldDir, newDir, ...goDirs] = process.argv.slice(2);
if (!oldDir || !newDir || goDirs.length === 0) {
  console.error(
    "usage: node codex-schema-diff.mjs OLD_SCHEMA_DIR NEW_SCHEMA_DIR GO_DIR...",
  );
  process.exit(2);
}

function jsonFiles(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    if (statSync(path).isDirectory()) return jsonFiles(path);
    return name.endsWith(".json") ? [path] : [];
  });
}

// load returns a schema folder's definitions by name, and its methods: each
// method's direction and the definitions of its parameters and response.
function load(dir) {
  const definitions = new Map();
  for (const path of jsonFiles(dir)) {
    const schema = JSON.parse(readFileSync(path, "utf8"));
    for (const [name, definition] of Object.entries(schema.definitions ?? {}))
      definitions.set(name, definition);
    if (schema.title && !definitions.has(schema.title))
      definitions.set(schema.title, schema);
  }
  const methods = new Map();
  for (const [file, direction] of [
    ["ClientRequest.json", "request"],
    ["ServerNotification.json", "notification"],
    ["ServerRequest.json", "server request"],
  ]) {
    const union = JSON.parse(readFileSync(join(dir, file), "utf8"));
    for (const variant of union.oneOf ?? []) {
      const method = variant.properties?.method?.enum?.[0];
      if (!method) continue;
      const params = refName(variant.properties?.params?.$ref);
      const response = params?.replace(/Params$/, "Response");
      methods.set(method, {
        direction,
        params,
        response: definitions.has(response) ? response : undefined,
      });
    }
  }
  return { definitions, methods };
}

function refName(ref) {
  return typeof ref === "string"
    ? ref.replace(/^#\/definitions\//, "")
    : undefined;
}

// refs returns the names of the definitions schema refers to.
function refs(schema, found = new Set()) {
  if (Array.isArray(schema)) schema.forEach((item) => refs(item, found));
  else if (schema && typeof schema === "object") {
    for (const [key, value] of Object.entries(schema)) {
      if (key === "$ref") {
        const name = refName(value);
        if (name) found.add(name);
      } else refs(value, found);
    }
  }
  return found;
}

// usedMethods returns the method names in the Go code under dirs that the
// schemas know.
function usedMethods(dirs, known) {
  const used = new Set();
  for (const dir of dirs) {
    for (const name of readdirSync(dir)) {
      if (!name.endsWith(".go") || name.endsWith("_test.go")) continue;
      for (const match of readFileSync(join(dir, name), "utf8").matchAll(
        /"([a-zA-Z]+(?:\/[a-zA-Z]+)+)"/g,
      )) {
        if (known.has(match[1])) used.add(match[1]);
      }
    }
  }
  return [...used].sort();
}

// reach returns each definition reachable from the roots, with the methods
// that reach it.
function reach(definitions, roots) {
  const via = new Map();
  const queue = [];
  for (const [name, method] of roots) {
    if (!name) continue;
    queue.push([name, method]);
  }
  while (queue.length) {
    const [name, method] = queue.shift();
    const methods = via.get(name) ?? new Set();
    if (methods.has(method)) continue;
    methods.add(method);
    via.set(name, methods);
    const definition = definitions.get(name);
    if (definition)
      for (const next of refs(definition)) queue.push([next, method]);
  }
  return via;
}

// withoutDocs returns schema without descriptions and titles, which change
// nothing on the wire.
function withoutDocs(schema) {
  if (Array.isArray(schema)) return schema.map(withoutDocs);
  if (!schema || typeof schema !== "object") return schema;
  const out = {};
  for (const [key, value] of Object.entries(schema)) {
    if (key !== "description" && key !== "title" && key !== "examples")
      out[key] = withoutDocs(value);
  }
  return out;
}

// shape returns schema with each definition it refers to written in place,
// one level deep, so a field that refers to a renamed copy of a definition
// keeps its shape.
function shape(schema, definitions) {
  return JSON.stringify(withoutDocs(schema), (key, value) =>
    key === "$ref"
      ? JSON.stringify(withoutDocs(definitions.get(refName(value)) ?? value))
      : value,
  );
}

// target returns the definition a field refers to, directly or as the
// items of an array.
function target(schema) {
  return refName(schema?.$ref) ?? refName(schema?.items?.$ref);
}

// variantKey names one variant of a union: its tag, its title, or the
// definition it refers to.
function variantKey(variant) {
  const tag =
    variant.properties?.type?.enum?.[0] ??
    variant.properties?.method?.enum?.[0];
  return (
    tag ??
    variant.title ??
    refName(variant.$ref) ??
    JSON.stringify(withoutDocs(variant))
  );
}

// compare returns the changes from a to b of one definition.
function compare(a, b) {
  const changes = [];
  const aProps = a.properties ?? {};
  const bProps = b.properties ?? {};
  const aRequired = new Set(a.required ?? []);
  const bRequired = new Set(b.required ?? []);
  for (const name of Object.keys(aProps)) {
    if (!(name in bProps)) changes.push(`! removed field \`${name}\``);
  }
  for (const name of Object.keys(bProps)) {
    if (!(name in aProps))
      changes.push(
        `${bRequired.has(name) ? "!" : "+"} added ${bRequired.has(name) ? "required" : "optional"} field \`${name}\``,
      );
    else if (
      JSON.stringify(withoutDocs(aProps[name])) !==
      JSON.stringify(withoutDocs(bProps[name]))
    ) {
      const [aRef, bRef] = [target(aProps[name]), target(bProps[name])];
      if (
        shape(aProps[name], before.definitions) ===
        shape(bProps[name], after.definitions)
      ) {
        changes.push(
          `+ field \`${name}\` refers to a renamed definition of the same shape`,
        );
      } else if (
        aRef &&
        bRef &&
        aRef !== bRef &&
        before.definitions.has(aRef) &&
        after.definitions.has(bRef)
      ) {
        // The field refers to another definition: what differs between them.
        changes.push(
          `+ field \`${name}\` now refers to \`${bRef}\` instead of \`${aRef}\``,
        );
        for (const change of compare(
          before.definitions.get(aRef),
          after.definitions.get(bRef),
        )) {
          changes.push(
            `${change[0]} \`${name}\` (${aRef} -> ${bRef}): ${change.slice(2)}`,
          );
        }
      } else {
        changes.push(
          `! field \`${name}\` changed: ${JSON.stringify(withoutDocs(aProps[name]))} -> ${JSON.stringify(withoutDocs(bProps[name]))}`,
        );
      }
    }
  }
  for (const name of bRequired)
    if (name in aProps && !aRequired.has(name))
      changes.push(`! field \`${name}\` is now required`);
  for (const name of aRequired)
    if (name in bProps && !bRequired.has(name))
      changes.push(`! field \`${name}\` is now optional`);
  const aEnum = new Set((a.enum ?? []).map(String));
  const bEnum = new Set((b.enum ?? []).map(String));
  for (const value of aEnum)
    if (!bEnum.has(value)) changes.push(`! removed value \`${value}\``);
  for (const value of bEnum)
    if (!aEnum.has(value)) changes.push(`+ added value \`${value}\``);
  for (const key of ["oneOf", "anyOf"]) {
    const aVariants = new Map(
      (a[key] ?? []).map((variant) => [variantKey(variant), variant]),
    );
    const bVariants = new Map(
      (b[key] ?? []).map((variant) => [variantKey(variant), variant]),
    );
    for (const [name, variant] of aVariants) {
      if (!bVariants.has(name)) changes.push(`! removed variant \`${name}\``);
      else if (!variant.$ref) {
        // An inline variant, such as one item type of ThreadItem: its own
        // fields, under its name.
        for (const change of compare(variant, bVariants.get(name))) {
          changes.push(`${change[0]} variant \`${name}\`: ${change.slice(2)}`);
        }
      }
    }
    for (const name of bVariants.keys())
      if (!aVariants.has(name)) changes.push(`+ added variant \`${name}\``);
  }
  if (JSON.stringify(a.type) !== JSON.stringify(b.type))
    changes.push(
      `! type ${JSON.stringify(a.type)} -> ${JSON.stringify(b.type)}`,
    );
  if (
    changes.length === 0 &&
    JSON.stringify(withoutDocs(a)) !== JSON.stringify(withoutDocs(b))
  ) {
    changes.push(
      "! changed in a nested schema; compare the definition by hand",
    );
  }
  return changes;
}

const before = load(oldDir);
const after = load(newDir);
const used = usedMethods(
  goDirs,
  new Set([...before.methods.keys(), ...after.methods.keys()]),
);
console.log(
  `Methods Remote uses (${used.length}): ${used.map((m) => `\`${m}\``).join(", ")}`,
);
const missing = used.filter((method) => !after.methods.has(method));
console.log(
  missing.length
    ? `\n! Missing in the new release: ${missing.join(", ")}`
    : "\nEvery one of them is still in the new release.",
);

const rootsOf = (methods) =>
  used.flatMap((method) => {
    const entry = methods.get(method);
    return entry
      ? [
          [entry.params, method],
          [entry.response, method],
        ]
      : [];
  });
const reachedBefore = reach(before.definitions, rootsOf(before.methods));
const reachedAfter = reach(after.definitions, rootsOf(after.methods));
const names = [
  ...new Set([...reachedBefore.keys(), ...reachedAfter.keys()]),
].sort();
let breaking = 0;
let changed = 0;
const lines = [];
for (const name of names) {
  const a = before.definitions.get(name);
  const b = after.definitions.get(name);
  const methods = [
    ...new Set([
      ...(reachedBefore.get(name) ?? []),
      ...(reachedAfter.get(name) ?? []),
    ]),
  ].sort();
  let changes;
  if (a && !b) changes = ["! removed definition"];
  else if (!a && b) changes = ["+ new definition"];
  else if (a && b) changes = compare(a, b);
  else continue;
  if (changes.length === 0) continue;
  changed++;
  if (changes.some((change) => change.startsWith("!"))) breaking++;
  lines.push(
    `- \`${name}\` (via ${methods.slice(0, 4).join(", ")}${methods.length > 4 ? ", ..." : ""})`,
  );
  for (const change of changes) lines.push(`    ${change}`);
}
console.log(
  `\n${names.length} definitions reachable; ${changed} changed, ${breaking} with a possibly breaking change.`,
);
if (lines.length) console.log("\n" + lines.join("\n"));
