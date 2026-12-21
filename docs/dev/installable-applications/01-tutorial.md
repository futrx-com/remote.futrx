# Tutorial: build your first app

Build a small app that adds a chat header button, which opens a popup with a greeting from the app's own backend.

## Before you start

- Create your app's private repository at [Create an application](https://remote.futrx.com/apps/create/) and clone it. See [Publishing](07-publishing.md). This tutorial uses the ID `greeter`. Use your own.
- Work in a feature branch. Keep `version` at `1.0.0` until the first version is live.
- Use Linux (amd64 or arm64) with Bash, Git, jq, tar, Go, Node.js 22 and npm. `CONTRIBUTING.md` in your repository lists the exact versions.

Every path below is relative to `applications/g/greeter/`.

## 1. Write the manifest

The portal created `application.json`. Add the icon:

```json
{
  "id": "greeter",
  "name": "Greeter",
  "description": "Adds a chat button that shows a greeting from the server.",
  "version": "1.0.0",
  "icon": "ui/assets/logo.svg",
  "scopes": ["project"]
}
```

`id` must match the directory name. Remote finds `ui/` and `backend/` by itself.

## 2. Add the icon

`ui/assets/logo.svg`:

```xml
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none"
     stroke="currentColor" stroke-width="1.7" stroke-linecap="round">
  <circle cx="12" cy="12" r="9"/>
  <path d="M8 14s1.5 2 4 2 4-2 4-2"/>
</svg>
```

`stroke="currentColor"` makes the icon follow the theme.

## 3. Add a backend

Remote only runs apps that ship a program: a host backend or a container command. This backend answers `GET hello`.

`backend/main.go`:

```go
package main

import (
	"futrx.local/catalog/applications/greeter/backend/internal/greeting"
	"github.com/futrx-com/remote.futrx.com/pkg/applications/rpc"
)

func main() {
	rpc.Serve(greeting.New())
}
```

`backend/internal/greeting/greeting.go`:

```go
package greeting

import "github.com/futrx-com/remote.futrx.com/pkg/applications"

// Backend answers the browser extension's calls.
type Backend struct{ router *applications.Router }

func New() *Backend {
	b := &Backend{router: applications.NewRouter()}
	b.router.GET("hello", "Greet the caller", hello)
	return b
}

func (b *Backend) Describe() (applications.Descriptor, error) {
	return applications.Descriptor{APIVersion: applications.APIVersion, Routes: b.router.Routes()}, nil
}

func (b *Backend) Init(applications.Instance) error { return nil }

func (b *Backend) Handle(r applications.Request) (applications.Response, error) {
	return b.router.Serve(r), nil
}

func hello(r applications.Request) applications.Response {
	return applications.JSON(200, map[string]string{"message": "Hello, " + r.Caller.Email})
}
```

Keep `main.go` to wiring. See [Backends](04-backends.md) for the full contract.

## 4. Add the button and the popup

`ui/scripts/main.js` is the entry module. Remote calls its default export once, with the `remote` object:

```js
import { showGreeting } from "./greeting/controller.js";

const ICON = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7"><circle cx="12" cy="12" r="9"/><path d="M8 14s1.5 2 4 2 4-2 4-2"/></svg>';

export default function activate(remote) {
  remote.ui.addIconButton(remote.slots.chatHeaderActions, {
    icon: ICON,
    label: "Greeter",
    onClick: (context) => showGreeting(remote, context),
  });
}
```

Keep backend calls in an `api.js` module. `ui/scripts/greeting/api.js`:

```js
export function fetchGreeting(remote, projectId) {
  return remote.backend.call("hello", { projectId });
}
```

`ui/scripts/greeting/controller.js`:

```js
import { fetchGreeting } from "./api.js";

export function showGreeting(remote, context) {
  remote.ui.openPopup({
    title: "Greeter",
    mount(body) {
      let open = true;
      body.textContent = "Loading...";
      fetchGreeting(remote, context.projectId)
        .then((reply) => reply.message, (error) => error.message)
        .then((text) => {
          if (open) body.textContent = text;
        });
      return () => {
        open = false;
      };
    },
  });
}
```

`mount` fills the popup body. The function it returns runs when the popup closes.

## 5. Add tests

Each part needs tests. `tools/check` requires 50% coverage overall and 80% of changed code.

`tests/backend/internal/greeting/greeting_test.go`:

```go
package greeting

import (
	"strings"
	"testing"

	"github.com/futrx-com/remote.futrx.com/pkg/applications"
)

func TestHello(t *testing.T) {
	b := New()
	if _, err := b.Describe(); err != nil {
		t.Fatal(err)
	}
	if err := b.Init(applications.Instance{}); err != nil {
		t.Fatal(err)
	}
	res, _ := b.Handle(applications.Request{
		Method: "GET", Path: "hello",
		Caller: applications.Caller{Email: "ada@example.com"},
	})
	if !strings.Contains(string(res.Body), "Hello, ada@example.com") {
		t.Fatalf("unexpected body %s", res.Body)
	}
}
```

`tests/ui/scripts/main.test.mjs`:

```js
import assert from "node:assert/strict";
import test from "node:test";
import activate from "../../../ui/scripts/main.js";

test("the button opens a popup with the greeting", async () => {
  let button, popup;
  const body = { textContent: "" };
  activate({
    slots: { chatHeaderActions: "chat.header.actions" },
    ui: {
      addIconButton: (slot, options) => (button = options),
      openPopup: (options) => (popup = options),
    },
    backend: { call: async () => ({ message: "Hello, ada" }) },
  });
  button.onClick({ projectId: "p1" });
  popup.mount(body);
  await new Promise((resolve) => setTimeout(resolve));
  assert.equal(body.textContent, "Hello, ada");
});
```

## 6. Check it

From the repository root:

```sh
tools/check
tools/dev check
```

`tools/check` runs Remote's loader, the architecture rules and your tests. `tools/dev check` builds a preview and confirms that Remote can load it. Look for `Verified preview greeter 1.0.0-dev.…`.

## 7. Install it on a dev server

Use a disposable Remote server with test data only. A push rebuilds and restarts Remote on it. `.development/local-development.md` in your repository lists the server requirements.

On the server, as root, allow previews of your app:

```sh
printf '%s\n' greeter > /etc/remote-app-preview
```

From your clone:

```sh
tools/dev push dev.example.com
```

When it finishes, open your test project and choose **Project settings → Applications → Available → Install in project**. Open a chat in that project and click the new button in the chat header.

## 8. Iterate

Change the greeting in `greeting.go` and its test, then repeat:

```sh
tools/check
tools/dev push dev.example.com
```

Refresh Remote and start the app if it stopped. There is no hot reload, so every change needs a push. When you finish, uninstall the app and run `tools/dev reset dev.example.com`.

## Next

- [Backends](04-backends.md): store data, run commands in the container and serve web pages.
- [UI extensions](03-ui-extensions.md): other slots, drawers and styling.
- [Publishing](07-publishing.md): submit the app for review and ship new versions.
