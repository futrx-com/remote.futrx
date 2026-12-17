import { expect, test, vi } from "vitest";
import { applicationsApi } from "@/modules/applications/transport/http/applicationsApi.ts";

test("Developer Mode keeps JSON settings separate from raw ZIP bytes", async () => {
  const mock = vi
    .spyOn(globalThis, "fetch")
    .mockImplementation(async () => Response.json({}));
  try {
    await applicationsApi.developerMode(false);
    expect(mock.mock.calls[0]).toMatchObject([
      "/api/applications/developer",
      { method: "PUT", body: '{"enabled":false}' },
    ]);
    const file = new File([new Uint8Array([80, 75, 0, 255])], "app.zip", {
      type: "application/octet-stream",
    });
    await applicationsApi.uploadPrivate(file);
    const [url, init] = mock.mock.calls[1];
    expect(url).toBe("/api/applications/developer/upload");
    expect(init?.method).toBe("POST");
    const body = init?.body as Blob;
    expect(body.type).toBe("application/zip");
    expect(await body.arrayBuffer()).toEqual(await file.arrayBuffer());
  } finally {
    mock.mockRestore();
  }
});
