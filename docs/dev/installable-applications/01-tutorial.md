# Build your first app

Greeter adds a button to the chat header. Click it to see a greeting from
your app's Go backend.

[Set up your repository](README.md#start-here) first. Work on a feature
branch and keep the first version at `1.0.0`.

All file paths below start in `applications/g/greeter/`. For a different
app ID, change the folder, the manifest ID and the `greeter` segment of
the Go import in step 3.

## 1. Update the manifest

Set the icon and project scope in `application.json`.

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

The button calls a single route, `GET hello`. The backend reads the signed-in user’s email from the request.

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

Test the backend response and the button that displays it.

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

## 6. Check it locally

Run both commands from the repository root.

```sh
tools/check
tools/dev check
```

The first command runs the tests and checks coverage. The second compiles
the app and loads it in Remote. Look for `Verified preview greeter 1.0.0-dev.…`.

## 7. Try the button

[Install a private ZIP](07-publishing.md#install-a-private-build) or use a
[disposable test server](06-testing.md#try-it-on-a-test-server).
In **Project settings → Applications → Available**, select **Install in project**.

Open a chat in that project and click **Greeter**. The popup should show
`Hello,` followed by your email address.

If you used the Marketplace portal, [submit your app for review](07-publishing.md#submit-to-the-marketplace).
