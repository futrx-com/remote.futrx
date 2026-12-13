package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestProjectActorActionAndDateFiltersSurviveReopenAndExport(t *testing.T) {
	dir := t.TempDir()
	store, err := NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	svc := New(store, WithClock(func() time.Time { return now }))
	ctx := WithCaller(context.Background(), Caller{Actor: Actor{Email: "member@example.com"}})
	for _, project := range []string{"beef", "cafe"} {
		svc.Record(ctx, Success("agent.run.start", Target{Type: "chat", ID: "abcd"}, Meta{"projectId": project, "accountId": "work"}))
		svc.Record(ctx, Success("project.secret.set", Target{Type: "project", ID: project}, Meta{"key": "TOKEN"}))
	}
	store, err = NewFileStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	svc = New(store)
	query := Query{Project: "beef", Actor: "member@example.com", Action: "agent.", From: now.Add(-time.Second), To: now.Add(time.Second)}
	page, err := svc.Query(ctx, query)
	if err != nil || len(page.Entries) != 1 {
		t.Fatalf("%+v %v", page, err)
	}
	if page.Entries[0].ProjectID != "beef" || page.Entries[0].Meta["accountId"] != "work" {
		t.Fatal(page.Entries[0])
	}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	if err := svc.VisitQuery(ctx, query, func(entry Entry) error {
		return encoder.Encode(entry)
	}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\n") != 1 || strings.Contains(out.String(), "cafe") || strings.Contains(out.String(), "secret.set") {
		t.Fatal(out.String())
	}
}
