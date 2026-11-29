import { createPipeFactory } from "./pipe.js";

/**
 * The viewer's two ways to reach the browser service: JSON calls and a live
 * DevTools session. Both go through the application's backend routes for one
 * project, so they carry Remote's own session and membership checks.
 */
export function createTransport(backend, projectId) {
  const target = { projectId };
  return {
    /** A JSON call: GET without data, POST with it. */
    api: (path, data) => backend.call(path, data === undefined ? { ...target } : { method: "POST", body: data, ...target }),
    openPipe: createPipeFactory(backend, target),
  };
}
