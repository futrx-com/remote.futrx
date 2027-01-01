// Choosing files, and saving them to the device.
import { iPhone } from "#core/platform/device.ts";
import { share } from "#core/platform/actions.ts";

// "camera" opens the camera on phones. Has to start from a tap.
export function pickFiles({ accept = "", many = false, camera = false } = {}): Promise<File[]> {
  return new Promise((resolve) => {
    const input = document.createElement("input");
    input.type = "file";
    input.accept = accept;
    input.multiple = many;
    if (camera) {
      input.setAttribute("capture", "environment");
    }
    input.addEventListener("change", () => resolve([...(input.files ?? [])]));
    input.addEventListener("cancel", () => resolve([]));
    input.click();
  });
}

// An installed iPhone app has no downloads, so the share menu offers "Save to Files".
export async function saveFile(name: string, content: Blob): Promise<void> {
  const file = new File([content], name, { type: content.type });
  if (iPhone && navigator.canShare?.({ files: [file] })) {
    await share({ files: [file] });
    return;
  }
  const url = URL.createObjectURL(content);
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 60_000);
}
