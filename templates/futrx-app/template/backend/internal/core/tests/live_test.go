package tests

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"testing"
	"time"

	"app/internal/core/httpapi"
	"app/internal/core/live"
	"app/internal/core/module"
	"app/internal/core/problem"
	"app/internal/core/testkit"
)

type line struct {
	Text string `json:"text"`
}

func liveModule(room *live.Topic) module.Module {
	return module.Module{Name: "live", Start: func(app module.App) error {
		app.Routes.Stream("/api/events", func(_ *http.Request, stream *httpapi.Stream) error { return stream.Follow(room) })
		app.Routes.Stream("/api/count", func(_ *http.Request, stream *httpapi.Stream) error {
			return errors.Join(stream.Send(line{"one"}), stream.Send(line{"two"}))
		})
		app.Routes.Stream("/api/refused", func(*http.Request, *httpapi.Stream) error { return problem.NotFound("It is gone.") })
		app.Routes.Stream("/api/halfway", func(_ *http.Request, stream *httpapi.Stream) error {
			return errors.Join(stream.Send(line{"one"}), problem.Conflict("Someone else has it."))
		})
		app.Routes.Socket("/api/chat", func(_ *http.Request, socket *httpapi.Socket) error {
			socket.Join(room)
			for {
				var said line
				if err := socket.Read(&said); err != nil {
					return err
				}
				if said.Text == "bye" {
					return nil
				}
				if said.Text == "" {
					return problem.Invalid("Say something.")
				}
				room.Send(said)
			}
		})
		app.Routes.Socket("/api/sound", func(_ *http.Request, socket *httpapi.Socket) error {
			for {
				var sound []byte
				if err := socket.Read(&sound); err != nil {
					return err
				}
				if err := socket.Send(bytes.ToUpper(sound)); err != nil {
					return err
				}
			}
		})
		app.Routes.Socket("/api/private", func(*http.Request, *httpapi.Socket) error { return problem.NotFound("It is gone.") })
		return nil
	}}
}

func until(t *testing.T, what string, done func() bool) {
	t.Helper()
	for range 200 {
		if done() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(what)
}

func TestStreams(t *testing.T) {
	var room live.Topic
	kit := testkit.Start(t, liveModule(&room))
	first, second := kit.Stream("/api/events"), kit.Stream("/api/events")
	room.Send(line{"hello"}) // Ready means nothing after that is missed.
	for _, screen := range []*testkit.Stream{first, second} {
		var got line
		if event := screen.Next(&got); event != "message" || got.Text != "hello" {
			t.Fatalf("got %q %v", event, got)
		}
	}
	first.Close()
	until(t, "a closed screen still follows", func() bool { return room.Followers() == 1 })

	count := kit.Stream("/api/count")
	for _, want := range []string{"message", "message", "done", ""} {
		if event := count.Next(nil); event != want {
			t.Errorf("got %q instead of %q", event, want)
		}
	}
	kit.Call("GET", "/api/refused", nil, 404, nil)
	halfway := kit.Stream("/api/halfway")
	halfway.Next(nil)
	var refused struct{ Code, Message string }
	if event := halfway.Next(&refused); event != "problem" || refused.Message != "Someone else has it." {
		t.Errorf("got %q %v", event, refused)
	}
}

func TestSockets(t *testing.T) {
	var room live.Topic
	kit := testkit.Start(t, liveModule(&room))
	anna, ben := kit.Socket("/api/chat"), kit.Socket("/api/chat")
	until(t, "nobody joined", func() bool { return room.Followers() == 2 })
	anna.Send(line{"hi"})
	for _, screen := range []*testkit.Socket{anna, ben} {
		var got line
		if screen.Next(&got); got.Text != "hi" {
			t.Fatalf("got %v", got)
		}
	}
	anna.Send(line{"bye"})
	if code, _ := anna.Closed(); code != 1000 {
		t.Errorf("a finished socket closed with %d", code)
	}
	ben.Send(line{""})
	if code, reason := ben.Closed(); code != 4400 || reason != "Say something." {
		t.Errorf("a refusal closed with %d %q", code, reason)
	}
	if code, reason := kit.Socket("/api/private").Closed(); code != 4404 || reason != "It is gone." {
		t.Errorf("a refusal at the start closed with %d %q", code, reason)
	}
	until(t, "someone still follows", func() bool { return room.Followers() == 0 })

	sound := kit.Socket("/api/sound")
	sound.Send([]byte("abc"))
	var answer []byte
	if sound.Next(&answer); string(answer) != "ABC" {
		t.Errorf("got %q", answer)
	}
}

func TestSocketsRefuseOtherSites(t *testing.T) {
	var room live.Topic
	kit := testkit.Start(t, liveModule(&room))
	request, _ := http.NewRequest("GET", kit.URL+"/api/chat", nil)
	for name, value := range map[string]string{"Origin": "https://evil.example", "Connection": "Upgrade", "Upgrade": "websocket", "Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ=="} {
		request.Header.Set(name, value)
	}
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	io.Copy(io.Discard, response.Body)
	if response.StatusCode != http.StatusForbidden {
		t.Errorf("another site got %d", response.StatusCode)
	}
}

func TestSlowReceiversAreLetGo(t *testing.T) {
	var room live.Topic
	messages, leave := room.Follow()
	defer leave()
	for n := range 1000 {
		room.Send(n)
	}
	if room.Followers() != 0 {
		t.Error("a full receiver still holds memory")
	}
	got := 0
	for range messages {
		got++
	}
	if got == 0 || got == 1000 {
		t.Errorf("got %d messages", got)
	}
}

func TestStoppingEndsOpenConnections(t *testing.T) {
	var room live.Topic
	kit := testkit.Start(t, liveModule(&room))
	stream, socket := kit.Stream("/api/events"), kit.Socket("/api/chat")
	until(t, "nobody joined", func() bool { return room.Followers() == 2 })
	started := time.Now()
	kit.App.Routes.CloseLive()
	if took := time.Since(started); took > time.Second {
		t.Errorf("stopping took %s", took)
	}
	if event := stream.Next(nil); event != "" {
		t.Errorf("the stream said %q", event)
	}
	if code, _ := socket.Closed(); code == 1000 {
		t.Error("the screen would think it is finished and not connect again")
	}
	kit.Call("GET", "/api/events", nil, 503, nil)
}
