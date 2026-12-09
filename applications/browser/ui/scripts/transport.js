import { Link, socketUrl } from "./link.js";

/**
 * Opens the viewer's link for one project. The socket is Remote's own relay
 * (`/api/projects/<project>/applications/<install>/socket`), which applies
 * Remote's session and membership checks; the ticket, minted by this
 * application's backend, is what the service itself verifies.
 */
export function createLinkFactory(backend, projectId, deviceId, onViewerId) {
  const target = { projectId };
  return (handlers) =>
    new Link(
      {
        ticket: async () => {
          const { ticket, viewerId, context } = await backend.call("ticket", { ...target, query: { device: deviceId } });
          onViewerId(viewerId ?? context);
          return ticket;
        },
        url: socketUrl(backend.url("ticket", target), window.location.origin),
      },
      handlers,
    );
}
