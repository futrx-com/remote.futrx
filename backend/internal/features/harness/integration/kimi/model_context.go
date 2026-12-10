package kimi

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	harnessruntime "github.com/futrx-com/remote.futrx.com/internal/features/harness/integration/runtime"
)

var blobDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)
var visBanner = regexp.MustCompile(`^kimi vis is running at (http://127\.0\.0\.1:[0-9]+)/$`)

// kimiModelContext returns, as a JSON array, the messages the model sees for
// the main agent of session fork, whose files are in directory. It links the
// session into a private KIMI_CODE_HOME on t, starts Kimi's native `kimi vis`
// view on a local port with a one-time token, fetches the model history, and
// inlines media attachments as data URLs. When applied is set, the history must
// contain the compaction summary with that timestamp. The view and private
// folder are removed before it returns.
func kimiModelContext(ctx context.Context, t harnessruntime.Target, binary, directory, fork string, applied json.RawMessage) (items []byte, err error) {
	private, err := t.PrivateDir(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, t.RemovePrivateDir(ctx, private)) }()
	bucket := filepath.Join(private, "sessions", "fork")
	if err = t.Command(ctx, "mkdir", "-p", bucket).Run(); err != nil {
		return nil, err
	}
	if err = t.Command(ctx, "ln", "-s", directory, filepath.Join(bucket, fork)).Run(); err != nil {
		return nil, err
	}
	token := rand.Text()
	viewCtx, stop := context.WithCancel(ctx)
	defer stop()
	cmd := t.Command(viewCtx, "env", "KIMI_CODE_HOME="+private, "VIS_AUTH_TOKEN="+token, binary, "vis", "--no-open", "--host", "127.0.0.1", "--port", "0")
	harnessruntime.TerminateOnCancel(cmd)
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, err
	}
	defer func() { stop(); out.Close(); _ = cmd.Wait() }()
	reader := bufio.NewReader(out)
	banner, err := reader.ReadString('\n')
	if err != nil {
		return nil, fmt.Errorf("Kimi model view startup: %w", err)
	}
	match := visBanner.FindStringSubmatch(strings.TrimSpace(banner))
	if match == nil {
		return nil, errors.New("Kimi did not open its native model-context view")
	}
	go io.Copy(io.Discard, reader)
	// The model view is bound inside the workspace network namespace.
	// Pass its short-lived token on stdin instead of exposing it in curl's argv.
	origin := match[1]
	get := t.Command(ctx, "curl", "--disable", "--noproxy", "*", "--proto", "=http", "--fail", "--silent", "--show-error", "--header", "@-", origin+"/api/sessions/"+fork+"/context?agent=main&history=model")
	get.Stdin = strings.NewReader("Authorization: Bearer " + token + "\n")
	raw, err := get.Output()
	if err != nil {
		return nil, fmt.Errorf("Kimi native model view: %w", err)
	}
	var view struct {
		SessionID, AgentID string
		Messages           []struct {
			Source  string
			Time    json.RawMessage
			Message map[string]any
		}
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err = dec.Decode(&view); err != nil {
		return nil, err
	}
	if view.SessionID != fork || view.AgentID != "main" || len(view.Messages) == 0 {
		return nil, errors.New("unexpected Kimi native model view")
	}
	matched := applied == nil
	messages := make([]map[string]any, 0, len(view.Messages))
	for _, row := range view.Messages {
		if row.Source == "compaction_summary" && bytes.Equal(applied, row.Time) {
			matched = true
		}
		if row.Message == nil {
			return nil, errors.New("invalid Kimi model message")
		}
		if err = portableMedia(ctx, t, row.Message, origin, fork, filepath.Join(directory, "agents", "main", "blobs")); err != nil {
			return nil, err
		}
		messages = append(messages, row.Message)
	}
	if !matched {
		return nil, errors.New("Kimi model view does not contain the fresh checkpoint")
	}
	return json.Marshal(messages)
}

// portableMedia rewrites, in place, each image, audio, or video part of message
// that points at a Kimi session blob (a `kimi vis` blob URL under origin or a
// blobref: reference) into a base64 data URL, reading the blob from the blobs
// folder on t. Other URLs are left as they are. A malformed reference or an
// unreadable blob is an error.
func portableMedia(ctx context.Context, t harnessruntime.Target, message map[string]any, origin, fork, blobs string) error {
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
			u, err := url.Parse(ref)
			if err != nil {
				return err
			}
			mime = u.Query().Get("mime")
			digest = filepath.Base(u.Path)
		case strings.HasPrefix(ref, "blobref:"):
			mime, digest, _ = strings.Cut(strings.TrimPrefix(ref, "blobref:"), ";")
		default:
			continue
		}
		if mime == "" || !blobDigest.MatchString(digest) {
			return errors.New("invalid Kimi attachment reference")
		}
		path, err := t.SessionFile(ctx, blobs, filepath.Join(blobs, digest))
		if err != nil {
			return err
		}
		b, err := t.Read(ctx, path)
		if err != nil {
			return err
		}
		media["url"] = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(b)
	}
	return nil
}
