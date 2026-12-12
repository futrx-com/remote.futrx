package kimi

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/futrx-com/remote.futrx.com/internal/features/harness/service/adapter"
)

// visBanner is the first line `kimi vis` prints, naming its local address.
var visBanner = regexp.MustCompile(`^kimi vis is running at (http://127\.0\.0\.1:[0-9]+)/$`)

// blobDigest is the shape of a session blob's name.
var blobDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

// visProtocol watches `kimi vis` start: it reports the address the first
// line names on origin, an empty one when that line is not the banner, and
// gives the process the one-time token the view checks and the private home
// it serves.
type visProtocol struct {
	token  string
	home   string
	origin chan string
	seen   bool
}

// modelView is Kimi's model view of one agent of a session: the messages
// the model sees, each with where it came from and when.
type modelView struct {
	SessionID, AgentID string
	Messages           []struct {
		Source  string
		Time    json.RawMessage
		Message map[string]any
	}
}

// newVisProtocol returns the protocol of a `kimi vis` that serves the
// private home home and checks token.
func newVisProtocol(token, home string) *visProtocol {
	return &visProtocol{token: token, home: home, origin: make(chan string, 1)}
}

// Start writes nothing; `kimi vis` reads no input.
func (p *visProtocol) Start() (adapter.Output, error) {
	return adapter.Output{}, nil
}

// Decode reports the address on the first line, and ignores the rest.
func (p *visProtocol) Decode(line []byte) (adapter.Output, error) {
	if !p.seen {
		p.seen = true
		origin := ""
		if match := visBanner.FindStringSubmatch(strings.TrimSpace(string(line))); match != nil {
			origin = match[1]
		}
		p.origin <- origin
	}
	return adapter.Output{}, nil
}

// Send refuses input.
func (p *visProtocol) Send(adapter.Input) (adapter.Output, error) {
	return adapter.Output{}, adapter.ErrInputUnsupported
}

// Environment gives `kimi vis` its token, and its private home in place of
// the real one.
func (p *visProtocol) Environment() []string {
	return []string{visAuthVariable + "=" + p.token, homeVariable + "=" + p.home}
}

// modelContext returns, as a JSON array, the messages the model sees for
// the main agent of session fork, whose files are in directory, relative
// to the CLI home. It starts Kimi's own `kimi vis` view on a local port
// with a one-time token, fetches the session's model history from inside
// the machine, and inlines media attachments as data URLs. When applied is
// set, the history must hold the compaction summary with that time. A view
// that fails is started again once.
//
// `kimi vis` serves every session of the home it is given, so it gets a
// private home holding only a link to the fork: while it runs, its token
// reaches that one session and nothing else. The view is stopped, and the
// private home removed (the link, never the session), before it returns.
func modelContext(ctx context.Context, machine adapter.Machine, directory, fork string, applied json.RawMessage) (json.RawMessage, error) {
	private, remove, err := machine.PrivateDir(ctx)
	if err != nil {
		return nil, err
	}
	defer remove()
	if err := machine.Link(ctx, directory, path.Join(private, "sessions", visSessionBucket, fork)); err != nil {
		return nil, fmt.Errorf("Kimi model view home: %w", err)
	}
	// The view has failed right after it started; it is started afresh
	// before the export gives up.
	var failures []error
	var raw []byte
	var origin string
	for attempt := 0; attempt < visAttempts; attempt++ {
		raw, origin, err = readModelView(ctx, machine, private, fork)
		if err == nil {
			break
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		failures = append(failures, err)
	}
	if err != nil {
		return nil, errors.Join(failures...)
	}
	var model modelView
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&model); err != nil {
		return nil, err
	}
	if model.SessionID != fork || model.AgentID != "main" || len(model.Messages) == 0 {
		return nil, errors.New("unexpected Kimi native model view")
	}
	matched := applied == nil
	blobs := path.Join(directory, "agents", "main", "blobs")
	messages := make([]map[string]any, 0, len(model.Messages))
	for _, row := range model.Messages {
		if row.Source == compactionSummarySource && bytes.Equal(applied, row.Time) {
			matched = true
		}
		if row.Message == nil {
			return nil, errors.New("invalid Kimi model message")
		}
		if err := portableMedia(ctx, machine, row.Message, origin, fork, blobs); err != nil {
			return nil, err
		}
		messages = append(messages, row.Message)
	}
	if !matched {
		return nil, errors.New("Kimi model view does not contain the fresh checkpoint")
	}
	return json.Marshal(messages)
}

// readModelView starts `kimi vis` on the private home private and returns
// fork's model view and the address it served it on. The view is stopped
// before it returns. When the fetch fails because the view has exited, the
// error says why it exited.
func readModelView(ctx context.Context, machine adapter.Machine, private, fork string) ([]byte, string, error) {
	view := newVisProtocol(rand.Text(), private)
	serving, stop := context.WithCancel(ctx)
	exited := make(chan struct{})
	var serveErr error
	go func() {
		serveErr = machine.Converse(serving, view, "vis", "--no-open", "--host", "127.0.0.1", "--port", "0")
		close(exited)
	}()
	defer func() {
		stop()
		<-exited
	}()
	var origin string
	select {
	case origin = <-view.origin:
	case <-exited:
		return nil, "", fmt.Errorf("Kimi model view startup: %v", serveErr)
	case <-ctx.Done():
		return nil, "", ctx.Err()
	}
	if origin == "" {
		return nil, "", errors.New("Kimi did not open its native model-context view")
	}
	// The view listens inside the machine's network; the token goes in a
	// header, never in a command line.
	raw, err := machine.Fetch(ctx, origin+"/api/sessions/"+fork+visModelContextPath, map[string]string{"Authorization": "Bearer " + view.token})
	if err == nil {
		return raw, origin, nil
	}
	select {
	case <-exited:
		return nil, "", fmt.Errorf("Kimi native model view: %w; the view exited: %v", err, serveErr)
	case <-time.After(visExitCheck):
		return nil, "", fmt.Errorf("Kimi native model view: %w", err)
	}
}

// portableMedia rewrites, in place, each image, audio, or video part of
// message that points at a session blob (a `kimi vis` blob URL under origin
// or a blobref: reference) into a base64 data URL, reading the blob from
// the blobs folder, relative to the CLI home, on machine. Other URLs are
// left as they are. A malformed reference or an unreadable blob is an
// error.
func portableMedia(ctx context.Context, machine adapter.Machine, message map[string]any, origin, fork, blobs string) error {
	content, _ := message["content"].([]any)
	for _, value := range content {
		part, _ := value.(map[string]any)
		var key string
		switch part["type"] {
		case "image_url":
			key = "imageUrl"
		case "audio_url":
			key = "audioUrl"
		case "video_url":
			key = "videoUrl"
		default:
			continue
		}
		media, _ := part[key].(map[string]any)
		ref, ok := media["url"].(string)
		if !ok {
			return errors.New("invalid Kimi attachment URL")
		}
		var mime, digest string
		switch {
		case strings.HasPrefix(ref, origin+"/api/sessions/"+fork+"/blobs/"):
			parsed, err := url.Parse(ref)
			if err != nil {
				return err
			}
			mime = parsed.Query().Get("mime")
			digest = path.Base(parsed.Path)
		case strings.HasPrefix(ref, "blobref:"):
			mime, digest, _ = strings.Cut(strings.TrimPrefix(ref, "blobref:"), ";")
		default:
			continue
		}
		if mime == "" || !blobDigest.MatchString(digest) {
			return errors.New("invalid Kimi attachment reference")
		}
		blob, err := machine.ReadFile(ctx, path.Join(blobs, digest), 0)
		if err != nil {
			return err
		}
		media["url"] = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(blob)
	}
	return nil
}
