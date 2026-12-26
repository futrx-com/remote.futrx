(() => {
  // A computer that slept leaves sockets that look open and never deliver
  // again, and the page waits on them until it is reloaded. Timers stop during
  // sleep too, so a late one means the app was suspended. Its sockets are then
  // reported closed, and the page connects afresh.
  const TICK_MS = 5000;
  const SUSPENDED_MS = 30000;
  const Socket = window.WebSocket;
  const sockets = new Set();

  window.WebSocket = class extends Socket {
    constructor(...args) {
      super(...args);
      sockets.add(this);
      this.addEventListener("close", () => sockets.delete(this));
    }
  };

  // Closing a dead connection can take minutes to be reported, so the page is
  // told at once and hears nothing more from the old socket.
  function drop(socket) {
    const closed = socket.onclose;
    socket.onopen = socket.onmessage = socket.onerror = socket.onclose = null;
    sockets.delete(socket);
    socket.close();
    closed?.call(socket, new CloseEvent("close", { code: 4000 }));
  }

  let last = Date.now();
  setInterval(() => {
    const now = Date.now();
    const gap = now - last;
    last = now;
    // A copy: the page opens new sockets as it hears of the old ones.
    if (gap > SUSPENDED_MS) [...sockets].forEach(drop);
  }, TICK_MS);
})();
