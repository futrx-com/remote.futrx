package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
)

type transcriptRepository struct {
	service.Repository
	events  []service.Event
	scanErr error
	scans   int
}

type transcriptWindowRepository struct {
	transcriptRepository
	window       service.TranscriptEventWindow
	windowErr    error
	windows      int
	gotBeforeSeq int64
	gotTurnLimit int
}

func (r *transcriptWindowRepository) ReadTranscriptEventWindow(
	_ context.Context,
	_ service.ID,
	beforeSeq int64,
	turnLimit int,
) (service.TranscriptEventWindow, error) {
	r.windows++
	r.gotBeforeSeq = beforeSeq
	r.gotTurnLimit = turnLimit
	return r.window, r.windowErr
}

func (r *transcriptRepository) ScanEvents(
	ctx context.Context,
	_ service.ID,
	visit func(service.Event),
) error {
	r.scans++
	for _, event := range r.events {
		if err := ctx.Err(); err != nil {
			return err
		}
		visit(event)
	}
	return r.scanErr
}

func TestTranscriptPagePagesWholeTurnsAndCompactsDeltas(t *testing.T) {
	events := []service.Event{
		{T: 1, Type: "user", Text: "older question"},
		{T: 2, Type: "assistant_text", Text: "older answer"},
		{T: 3, Type: "complete"},
		{T: 4, Type: "user", TurnID: "turn-new", Text: "new question"},
	}
	for i := 0; i < 300; i++ {
		events = append(events, service.Event{
			T:         int64(5 + i),
			Type:      "assistant_text",
			TurnID:    "turn-new",
			MessageID: "message-new",
			Text:      "x",
		})
	}
	events = append(events, service.Event{T: 305, Type: "complete", TurnID: "turn-new"})
	assignEventSequences(events)

	svc := newTranscriptService(events)
	page, err := svc.TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{Limit: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 {
		t.Fatalf("latest transcript page = %#v", page)
	}
	turn := page.Turns[0]
	if turn.ID != "turn-new" || turn.StartSeq != 4 || turn.EndSeq != 305 {
		t.Fatalf("latest turn boundaries = %#v", turn)
	}
	if len(turn.Events) != 3 || turn.Events[0].Type != "user" ||
		turn.Events[1].Type != "assistant_text" || turn.Events[2].Type != "complete" {
		t.Fatalf("compacted turn events = %#v", turn.Events)
	}
	if turn.Events[1].Text != strings.Repeat("x", 300) {
		t.Fatalf("assistant text length = %d, want 300", len(turn.Events[1].Text))
	}
	if !page.HasMore || page.NextBefore != 4 || page.LastSeq != 305 {
		t.Fatalf("latest transcript cursors = %#v", page)
	}

	older, err := svc.TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{Limit: 1, BeforeSeq: page.NextBefore},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(older.Turns) != 1 || older.Turns[0].StartSeq != 1 || older.Turns[0].EndSeq != 3 {
		t.Fatalf("older transcript page = %#v", older)
	}
	if older.HasMore || older.NextBefore != 0 || older.LastSeq != 305 {
		t.Fatalf("older transcript cursors = %#v", older)
	}
}

func TestTranscriptPageKeepsIncompleteTurnAndToolLifecycleTogether(t *testing.T) {
	events := []service.Event{
		{T: 1, Type: "user", TurnID: "turn-old", Text: "old"},
		{T: 2, Type: "assistant_text", TurnID: "turn-old", Text: "done"},
		{T: 3, Type: "complete", TurnID: "turn-old"},
		{T: 4, Type: "user", TurnID: "turn-live", Text: "inspect"},
		{T: 5, Type: "assistant_text", TurnID: "turn-live", Text: "before"},
		{T: 6, Type: "tool_use_start", TurnID: "turn-live", ID: "tool-1", Name: "Bash"},
	}
	for i := 0; i < 260; i++ {
		events = append(events, service.Event{
			T:         int64(7 + i),
			Type:      "thinking",
			TurnID:    "turn-live",
			MessageID: "reasoning-1",
			Text:      "r",
		})
	}
	events = append(events,
		service.Event{T: 267, Type: "tool_use_end", TurnID: "turn-live", ID: "tool-1", Output: "ok"},
		service.Event{T: 268, Type: "assistant_text", TurnID: "turn-live", Text: "after"},
	)
	assignEventSequences(events)

	page, err := newTranscriptService(events).TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{Limit: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || page.Turns[0].ID != "turn-live" {
		t.Fatalf("incomplete page = %#v", page)
	}
	projected := page.Turns[0].Events
	if len(projected) != 6 {
		t.Fatalf("incomplete compacted events = %#v", projected)
	}
	if projected[2].Type != "tool_use_start" || projected[2].ID != "tool-1" ||
		projected[3].Type != "thinking" || projected[3].Text != strings.Repeat("r", 260) ||
		projected[4].Type != "tool_use_end" || projected[4].ID != "tool-1" || projected[4].Output != "ok" {
		t.Fatalf("tool lifecycle was not preserved: %#v", projected)
	}
	if projected[len(projected)-1].Type != "assistant_text" || projected[len(projected)-1].Text != "after" {
		t.Fatalf("incomplete assistant tail = %#v", projected[len(projected)-1])
	}
	if !page.HasMore || page.NextBefore != 4 {
		t.Fatalf("incomplete page cursor = %#v", page)
	}
}

func TestTranscriptPageTreatsLegacyOrphanEventsAsOneSafePage(t *testing.T) {
	events := make([]service.Event, 300)
	for i := range events {
		events[i] = service.Event{
			Seq:  int64(i + 1),
			T:    int64(i + 1),
			Type: "assistant_text",
			Text: "x",
		}
	}

	page, err := newTranscriptService(events).TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{Limit: 1},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Turns) != 1 || len(page.Turns[0].Events) != 1 ||
		page.Turns[0].Events[0].Text != strings.Repeat("x", 300) {
		t.Fatalf("legacy orphan transcript = %#v", page)
	}
	if page.HasMore || page.NextBefore != 0 {
		t.Fatalf("orphan transcript must not expose an unsafe cursor: %#v", page)
	}
}

func TestTranscriptPageNormalizesTurnLimits(t *testing.T) {
	events := make([]service.Event, 105)
	for i := range events {
		events[i] = service.Event{
			Seq:    int64(i + 1),
			T:      int64(i + 1),
			Type:   "user",
			TurnID: "turn-" + strconv.Itoa(i+1),
			Text:   "prompt",
		}
	}

	tests := []struct {
		name           string
		limit          int
		wantTurns      int
		wantNextBefore int64
	}{
		{name: "default", limit: 0, wantTurns: 20, wantNextBefore: 86},
		{name: "maximum", limit: 101, wantTurns: 100, wantNextBefore: 6},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			page, err := newTranscriptService(events).TranscriptPage(
				context.Background(),
				"abcd",
				service.TranscriptPageQuery{Limit: tt.limit},
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(page.Turns) != tt.wantTurns || !page.HasMore ||
				page.NextBefore != tt.wantNextBefore || page.LastSeq != 105 {
				t.Fatalf("normalized page = %#v", page)
			}
		})
	}
}

func TestTranscriptPagePreservesValidationAndScanErrors(t *testing.T) {
	scanErr := errors.New("scan failed")
	repository := &transcriptRepository{scanErr: scanErr}
	svc := service.New(repository, nil, nil, service.WithTranscriptEventSource(repository))

	if _, err := svc.TranscriptPage(
		context.Background(),
		"abc",
		service.TranscriptPageQuery{},
	); !errors.Is(err, chat.ErrInvalidID) {
		t.Fatalf("invalid id error = %v, want %v", err, chat.ErrInvalidID)
	}
	if repository.scans != 0 {
		t.Fatalf("invalid id reached repository %d times", repository.scans)
	}

	if _, err := svc.TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{},
	); !errors.Is(err, scanErr) {
		t.Fatalf("scan error = %v, want %v", err, scanErr)
	}
}

func TestTranscriptPageUsesConfiguredEventWindow(t *testing.T) {
	repository := &transcriptWindowRepository{
		transcriptRepository: transcriptRepository{events: []service.Event{{Seq: 99, Type: "user"}}},
		window: service.TranscriptEventWindow{
			Events: []service.Event{
				{Seq: 30, Type: "user", TurnID: "turn-oldest", Text: "oldest"},
				{Seq: 40, Type: "user", TurnID: "turn-older", Text: "older"},
				{Seq: 41, Type: "complete", TurnID: "turn-older"},
				{Seq: 50, Type: "user", TurnID: "turn-newer", Text: "newer"},
			},
			LastSeq: 55,
		},
	}
	svc := service.New(
		repository,
		nil,
		nil,
		service.WithTranscriptEventSource(repository),
		service.WithTranscriptEventWindowSource(repository),
	)

	page, err := svc.TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{Limit: 1, BeforeSeq: 50},
	)
	if err != nil {
		t.Fatal(err)
	}
	if repository.scans != 0 || repository.windows != 1 {
		t.Fatalf("full scans = %d, indexed windows = %d", repository.scans, repository.windows)
	}
	if repository.gotBeforeSeq != 50 || repository.gotTurnLimit != 1 {
		t.Fatalf("window query = before %d, limit %d", repository.gotBeforeSeq, repository.gotTurnLimit)
	}
	if len(page.Turns) != 1 || page.Turns[0].ID != "turn-older" ||
		!page.HasMore || page.NextBefore != 40 || page.LastSeq != 55 {
		t.Fatalf("indexed transcript page = %#v", page)
	}
}

func TestTranscriptPagePropagatesConfiguredEventWindowError(t *testing.T) {
	windowErr := errors.New("window failed")
	repository := &transcriptWindowRepository{windowErr: windowErr}
	svc := service.New(
		repository,
		nil,
		nil,
		service.WithTranscriptEventSource(repository),
		service.WithTranscriptEventWindowSource(repository),
	)

	if _, err := svc.TranscriptPage(
		context.Background(),
		"abcd",
		service.TranscriptPageQuery{},
	); !errors.Is(err, windowErr) {
		t.Fatalf("window error = %v, want %v", err, windowErr)
	}
	if repository.windows != 1 || repository.scans != 0 {
		t.Fatalf("indexed windows = %d, full scans = %d", repository.windows, repository.scans)
	}
}

func TestTranscriptEventsCoalesceOnlyWhenIdentityMatches(t *testing.T) {
	base := service.Event{
		Type:            "assistant_text",
		TurnID:          "turn-1",
		MessageID:       "message-1",
		Provider:        chat.ProviderCodex,
		ScheduledTaskID: "task-1",
	}
	tests := []struct {
		name  string
		left  service.Event
		right service.Event
		want  bool
	}{
		{name: "assistant identity", left: base, right: base, want: true},
		{
			name:  "thinking identity",
			left:  service.Event{Type: "thinking", TurnID: "turn-1", MessageID: "message-1"},
			right: service.Event{Type: "thinking", TurnID: "turn-1", MessageID: "message-1"},
			want:  true,
		},
		{name: "event type", left: base, right: withTranscriptEvent(base, func(event *service.Event) { event.Type = "thinking" })},
		{name: "unsupported type", left: service.Event{Type: "user"}, right: service.Event{Type: "user"}},
		{name: "turn", left: base, right: withTranscriptEvent(base, func(event *service.Event) { event.TurnID = "turn-2" })},
		{name: "message", left: base, right: withTranscriptEvent(base, func(event *service.Event) { event.MessageID = "message-2" })},
		{name: "provider", left: base, right: withTranscriptEvent(base, func(event *service.Event) { event.Provider = chat.ProviderClaude })},
		{name: "scheduled task", left: base, right: withTranscriptEvent(base, func(event *service.Event) { event.ScheduledTaskID = "task-2" })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Two events that coalesce project as one event, with both texts.
			left, right := tt.left, tt.right
			left.Text, right.Text = "left", "right"
			events := []service.Event{left, right}
			assignEventSequences(events)
			page, err := newTranscriptService(events).TranscriptPage(context.Background(), "abcd", service.TranscriptPageQuery{})
			if err != nil {
				t.Fatal(err)
			}
			var projected []service.Event
			for _, turn := range page.Turns {
				projected = append(projected, turn.Events...)
			}
			got := len(projected) == 1
			if got != tt.want || (got && projected[0].Text != "leftright") {
				t.Fatalf("coalesced = %t (%+v), want %t", got, projected, tt.want)
			}
		})
	}
}

func newTranscriptService(events []service.Event) *service.Service {
	repository := &transcriptRepository{events: events}
	return service.New(repository, nil, nil, service.WithTranscriptEventSource(repository))
}

func assignEventSequences(events []service.Event) {
	for i := range events {
		events[i].Seq = int64(i + 1)
	}
}

func withTranscriptEvent(event service.Event, update func(*service.Event)) service.Event {
	update(&event)
	return event
}
