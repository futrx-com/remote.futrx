// The Remote server this device is talking to. The web app is served by its
// server and needs no such choice; a phone has to be told which one.
let current = "";

export const serverOrigin = {
  get: () => current,
  set(origin: string) {
    current = origin;
  },
};
