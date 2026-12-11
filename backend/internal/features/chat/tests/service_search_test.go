package tests

import (
	"github.com/futrx-com/remote.futrx.com/internal/features/chat"
	"github.com/futrx-com/remote.futrx.com/internal/features/chat/service"

	"context"
	"errors"
	"strconv"
	"testing"
)

// fakeSearch serves fixed hits per chat, newest first, honouring maxT.
type fakeSearch map[service.ID][]service.SearchHit

func (f fakeSearch) SearchTranscriptPage(context.Context, service.ID, string, int, int64) ([]service.SearchHit, error) {
	return nil, errors.New("unused")
}

func (f fakeSearch) SearchTranscriptUntil(_ context.Context, id service.ID, _ string, limit int, maxT int64) ([]service.SearchHit, error) {
	hits, ok := f[id]
	if !ok {
		return nil, chat.ErrTranscriptUnavailable
	}
	out := []service.SearchHit{}
	for _, hit := range hits {
		if maxT == 0 || hit.T <= maxT {
			out = append(out, hit)
		}
		if len(out) == limit {
			break
		}
	}
	return out, nil
}

func TestSearchChatsPagesAcrossChatsByTime(t *testing.T) {
	source := fakeSearch{
		"aaaa": {{StartSeq: 9, T: 900}, {StartSeq: 5, T: 500}, {StartSeq: 1, T: 100}},
		// Same millisecond as a hit in aaaa: the cursor must not skip either.
		"bbbb": {{StartSeq: 7, T: 700}, {StartSeq: 4, T: 500}, {StartSeq: 2, T: 200}},
	}
	svc := service.New(nil, nil, nil, service.WithTranscriptSearchSource(source))
	ids := []service.ID{"aaaa", "bbbb", "cccc"} // cccc has no transcript and is skipped

	var got []string
	cursor := service.ChatSearchCursor{}
	for page := 0; page < 10; page++ {
		hits, err := svc.SearchChats(context.Background(), ids, "word", 2, cursor)
		if err != nil {
			t.Fatal(err)
		}
		if len(hits) == 0 {
			break
		}
		for _, hit := range hits {
			got = append(got, string(hit.ChatID)+":"+strconv.FormatInt(hit.T, 10))
		}
		last := hits[len(hits)-1]
		cursor = service.ChatSearchCursor{T: last.T, ChatID: last.ChatID, StartSeq: last.StartSeq}
	}
	want := []string{"aaaa:900", "bbbb:700", "bbbb:500", "aaaa:500", "bbbb:200", "aaaa:100"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestParseChatSearchCursor(t *testing.T) {
	cursor, err := service.ParseChatSearchCursor("1500:abcd:42")
	if err != nil || cursor != (service.ChatSearchCursor{T: 1500, ChatID: "abcd", StartSeq: 42}) {
		t.Fatalf("cursor %+v %v", cursor, err)
	}
	for _, raw := range []string{"1500", "x:abcd:1", "1500:not-hex!:1", "0:abcd:1"} {
		if _, err := service.ParseChatSearchCursor(raw); !errors.Is(err, chat.ErrInvalidSearchCursor) {
			t.Fatalf("%q: want ErrInvalidSearchCursor, got %v", raw, err)
		}
	}
}
