import assert from "node:assert/strict";
import { afterAll, test } from "vitest";
import { createServer } from "vite";

// Load the actual TSX and its imports without a browser or a second JSX setup.
const server = await createServer({
  server: { middlewareMode: true, hmr: false },
  logLevel: "error",
});
afterAll(() => server.close());
const { ThreadHeader } = await server.ssrLoadModule(
  "/src/modules/chat/ui/header/ThreadHeader.tsx",
);

function renderToggle(find) {
  const header = ThreadHeader({
    chat: { title: "Test chat" },
    streaming: false,
    find,
    onHamburger() {},
  });
  return header.props.children.find(
    (child) =>
      child?.type === "button" && child.props["aria-label"] === "Find in chat",
  );
}

test("the active chat header can open find without a keyboard and identifies its trigger", () => {
  const trigger = {};
  let opener;
  const button = renderToggle({
    open: false,
    show(node) {
      opener = node;
    },
    close: assert.fail,
  });
  assert.ok(button);
  assert.equal(button.props.type, "button");
  assert.equal(button.props["aria-expanded"], false);
  button.props.onClick({ currentTarget: trigger });
  assert.equal(opener, trigger);
});

test("the same control closes find when expanded", () => {
  let closed = false;
  const button = renderToggle({
    open: true,
    show: assert.fail,
    close() {
      closed = true;
    },
  });
  assert.equal(button.props["aria-expanded"], true);
  button.props.onClick({ currentTarget: {} });
  assert.equal(closed, true);
});
