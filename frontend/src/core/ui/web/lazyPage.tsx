import { use, type ComponentType } from "react";

/**
 * A code-split page that can be fetched ahead of time. Unlike `React.lazy`, a
 * page that was preloaded renders on the first pass, with no fallback frame.
 */
export function lazyPage(load: () => Promise<ComponentType>) {
  let Loaded: ComponentType | undefined;
  let pending: Promise<void> | undefined;
  const preload = () =>
    (pending ??= load().then((component) => {
      Loaded = component;
    }));

  function LazyPage() {
    if (!Loaded) use(preload());
    const Page = Loaded!;
    return <Page />;
  }

  return Object.assign(LazyPage, { preload });
}
