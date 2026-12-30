import { type ComponentType, memo, useEffect, useRef, useState } from "react";

import { useData } from "#core/hooks/use-data.ts";
import { useRoute } from "#core/hooks/use-route.ts";
import { refresh } from "#core/state/data.ts";
import { match } from "#core/state/router.ts";
import { saveTimeZone, type Settings, SETTINGS } from "#core/state/settings.ts";
import { showTheme, type Theme } from "#core/state/theme.ts";
import { lookForUpdate } from "#core/state/updates.ts";
import { LinkButton } from "#core/ui/button.tsx";
import { Screen, Shell } from "#core/ui/shell.tsx";
import { Empty, Loading } from "#core/ui/states.tsx";
import { about } from "./about.ts";
import { screens, tabs } from "./screens/registry.ts";

export type ScreenComponent = ComponentType<{ params: Record<string, string>; path: string }>;

const ready = new Map<string, ScreenComponent>();
const items = screens.filter((screen) => screen.nav);

function find(path: string) {
  for (const screen of screens) {
    const params = match(screen.path, path);
    if (params) {
      return { screen, params };
    }
  }
  return null;
}

export function App() {
  const route = useRoute();
  const { value: settings } = useData<Settings>(SETTINGS);
  const checked = useRef(false);

  useEffect(() => {
    if (!settings) {
      return;
    }
    showTheme((settings.theme as Theme) ?? "system");
    if (!checked.current) {
      checked.current = true;
      saveTimeZone(settings);
    }
  }, [settings]);

  useEffect(() => {
    const found = find(route.path);
    document.title = !found || found.screen.path === "/" ? about.name : `${found.screen.title} · ${about.name}`;
  }, [route.path]);

  return (
    <Shell name={about.name} logo={about.logo} items={items} tabs={tabs} route={route} Page={Open} onRefresh={() => Promise.all([refresh(), lookForUpdate()])} />
  );
}

// A drag may need the adjacent screen before the address changes.
const loading = new Map<string, Promise<ScreenComponent>>();
function load(screen: (typeof screens)[number]) {
  const request = loading.get(screen.path);
  if (request) return request;
  const next = screen.load().then(({ default: component }) => {
    ready.set(screen.path, component);
    return component;
  }).finally(() => loading.delete(screen.path));
  loading.set(screen.path, next);
  return next;
}

let warmed = false;
const Open = memo(function Open({ path }: { path: string }) {
  const found = find(path);
  const [, loaded] = useState(false);
  const [failed, setFailed] = useState(false);
  const screen = found?.screen;
  const Content = ready.get(screen?.path ?? "");

  useEffect(() => {
    if (!screen) return;
    let open = true;
    async function prepare() {
      if (!Content && screen) {
        await load(screen);
        if (open) loaded(true);
      }
      if (!warmed) {
        warmed = true;
        for (const other of screens) {
          if (!ready.has(other.path)) await load(other).catch(() => undefined);
        }
      }
    }
    prepare().catch(() => open && setFailed(true));
    return () => { open = false; };
  }, [screen]);

  if (!found) {
    return (
      <Screen title="Not found">
        <Empty title="This screen doesn't exist" text="It may have been moved or removed." action={<LinkButton to="/">Go to Home</LinkButton>} />
      </Screen>
    );
  }
  if (!Content) {
    return (
      <Screen title={found.screen.title}>
        {failed ? <Empty title="This screen didn't load" text="Check your connection and reload the app." /> : <Loading />}
      </Screen>
    );
  }
  return <Content path={path} params={found.params} />;
});
