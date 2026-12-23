import { appArtworkApi } from "@/modules/applications/transport/appArtworkApi";

export type AppArtwork = { xml: string } | { uri: string };

/** Loads an application's artwork: SVG as markup, anything else as a data URI. */
export const appArtworkService = {
  async load(path: string): Promise<AppArtwork | undefined> {
    const response = await appArtworkApi.get(path);
    if (!response.ok) return undefined;
    if (
      /\.svg$/i.test(path) ||
      response.headers.get("content-type")?.includes("image/svg+xml")
    ) {
      const xml = await response.text();
      return /<svg[\s>]/i.test(xml) ? { xml } : undefined;
    }
    const blob = await response.blob();
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () =>
        resolve(
          typeof reader.result === "string"
            ? { uri: reader.result }
            : undefined,
        );
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(blob);
    });
  },
};
