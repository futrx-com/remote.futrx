// Records sound or video. stop() gives the file.
export interface Recording {
  stream: MediaStream;
  stop: () => Promise<Blob>;
  cancel: () => void;
}

const KINDS = ["audio/webm;codecs=opus", "audio/mp4", "video/mp4", "video/webm"];

export async function record({ video = false } = {}): Promise<Recording> {
  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true, video });
  } catch (error) {
    const missing = error instanceof DOMException && error.name === "NotFoundError";
    throw new Error(missing ? `No ${video ? "camera" : "microphone"} was found.` : `The app isn't allowed to use the ${video ? "camera" : "microphone"}. You can change that in your device's settings.`);
  }
  const kind = KINDS.find((name) => name.startsWith(video ? "video" : "audio") && MediaRecorder.isTypeSupported(name));
  const recorder = new MediaRecorder(stream, kind ? { mimeType: kind } : {});
  const parts: Blob[] = [];
  recorder.addEventListener("dataavailable", ({ data }) => parts.push(data));
  recorder.start(1000);
  const close = () => stream.getTracks().forEach((track) => track.stop());
  return {
    stream,
    stop: () =>
      new Promise((resolve) => {
        recorder.addEventListener("stop", () => {
          close();
          resolve(new Blob(parts, { type: recorder.mimeType }));
        });
        recorder.stop();
      }),
    cancel: () => {
      recorder.stop();
      close();
    }
  };
}
