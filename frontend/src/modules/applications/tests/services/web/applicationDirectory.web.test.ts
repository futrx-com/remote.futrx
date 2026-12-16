import { describe, expect, it } from "vitest";
import { applicationDirectory } from "@/modules/applications/services/web/applicationDirectory.web.ts";
import type {
  AppInstance,
  AppPackage,
  MarketplaceListing,
} from "@/modules/applications/models/application.ts";

const release: MarketplaceListing = {
  id: "browser",
  name: "Browser",
  description: "",
  localVersion: "1",
  version: "2",
  available: false,
  update: true,
  installed: true,
};
const pkg: AppPackage = {
  id: "browser",
  name: "Browser",
  version: "1",
  size: 0,
  sha256: "",
  uploadedAt: 1,
};

describe("application directory", () => {
  it("keeps the installed version and the marketplace update together, even for an app installed only in projects", () => {
    const [card] = applicationDirectory("global", [], [], [pkg], [release]);
    expect(card).toMatchObject({
      name: "Browser",
      installed: true,
      listed: true,
      version: "1",
      release: { version: "2", update: true },
    });
  });
  it("keeps remote-only apps out of Installed and retains local-only packages", () => {
    const local = { ...pkg, id: "custom" };
    const items = applicationDirectory(
      "global",
      [],
      [],
      [local],
      [
        {
          ...release,
          localVersion: undefined,
          available: true,
          installed: false,
          update: false,
        },
      ],
    );
    expect(items.filter((i) => i.installed).map((i) => i.id)).toEqual([
      "custom",
    ]);
    expect(items.filter((i) => i.listed).map((i) => i.id)).toEqual(["browser"]);
  });
  it("uses the project copy's version and does not expose server-wide packages in a project", () => {
    const copy = {
      applicationId: "browser",
      name: "Browser",
      applicationVersion: "0.9",
      status: "stopped",
    } as AppInstance;
    const items = applicationDirectory(
      "project",
      [],
      [copy],
      [{ ...pkg, id: "other" }],
      [release],
    );
    expect(items).toHaveLength(1);
    expect(items[0]).toMatchObject({
      id: "browser",
      version: "0.9",
      installed: true,
      listed: false,
    });
  });
});
