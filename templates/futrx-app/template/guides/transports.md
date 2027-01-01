# Live connections

Take the first that does the job:

| Needed | Use |
|---|---|
| Load, save, do, files | A request |
| The server speaks first: progress, changes from another device, text in pieces | `routes.Stream`, `useStream` |
| Both speak many times a minute: typing, games, live sound | `routes.Socket`, `useSocket` |
| The app is closed | A notification |
| News from another service | A job with `Every` |

**Connections break often and nothing is sent again.** Save to the database first, then tell. Reconnecting, reloading what was missed, the background, dead connections and restarts are handled. Never poll from the screen.

## A list that changes on every device

```go
type Service struct {
	storage Storage
	Changes live.Topic
}

s.Changes.Send(note.ID) // After saving. Jobs do the same.

routes.Stream("/api/notes/events", func(_ *http.Request, stream *httpapi.Stream) error {
	return stream.Follow(&service.Changes)
})
```

```ts
useStream<string>("/api/notes/events", () => refresh("/api/notes")); // In the module's hook, once.
```

For text in pieces, call `stream.Send(piece)` and return `nil` when it is finished. The work itself belongs in a job, because the request ends when the phone locks.

## Both directions

```go
routes.Socket("/api/rooms/{id}/socket", func(r *http.Request, socket *httpapi.Socket) error {
	room, err := service.Room(r.Context(), r.PathValue("id"))
	if err != nil {
		return err // A problem is shown on the screen and ends it.
	}
	socket.Join(room.Topic) // Sends what the topic says, also to who said it.
	for {
		var said types.Said
		if err := socket.Read(&said); err != nil {
			return err
		}
		if err := service.Say(r.Context(), room, said); err != nil { // Checks, saves, then room.Topic.Send.
			return err
		}
	}
})
```

```tsx
const { state, problem, send } = useSocket<Said, Say>(`/api/rooms/${id}/socket`, (said) => add(said));
```

- `send` returns `false` when not connected and keeps nothing. What matters goes by request.
- `[]byte` in Go and `ArrayBuffer` or `Blob` on the screen are sent as they are.
- One topic per room. Remove those without `Followers()`.
- `state` is `connecting`, `open` or `closed`. Keep showing the last data, and `problem.message` when closed.
- At most 200 connections, about 50 KB each.

Test with `kit.Stream(path).Next(&message)` and `kit.Socket(path)`.

## Not possible or more work

- Webhooks: Remote's sign-in blocks them. Ask the service with a job.
- A permanent connection to another service: its own package in `internal/core/`, started in `Start` and ended in `Stop`.
- Video calls: WebRTC, and usually a relay server that Remote doesn't have.
