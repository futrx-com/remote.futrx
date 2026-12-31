package tests

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"app/internal/core/schedule"
	"app/internal/core/testkit"
)

type phone struct {
	reachable bool
	got       []schedule.Message
}

func (p *phone) Send(_ context.Context, message schedule.Message) (int, error) {
	if !p.reachable {
		return 0, nil
	}
	p.got = append(p.got, message)
	return 1, nil
}

func setUp(t *testing.T, zone string, jobs ...schedule.Job) (*testkit.Kit, *phone) {
	t.Helper()
	kit := testkit.Start(t)
	phone := &phone{reachable: true}
	kit.App.Schedule.DeliverWith(phone)
	kit.Call("PUT", "/api/settings/timeZone", map[string]string{"value": zone}, 200, nil)
	for _, job := range jobs {
		if err := kit.App.Schedule.Register(job); err != nil {
			t.Fatal(err)
		}
	}
	return kit, phone
}

func say(text string) func(context.Context, schedule.Turn) ([]schedule.Message, error) {
	return func(_ context.Context, turn schedule.Turn) ([]schedule.Message, error) {
		return []schedule.Message{{Title: text, Body: turn.Date + " " + turn.Time}}, nil
	}
}

func tick(kit *testkit.Kit, now time.Time) {
	kit.App.Schedule.Tick(context.Background(), now)
	kit.App.Schedule.Wait()
}

func bodies(p *phone) []string {
	list := []string{}
	for _, message := range p.got {
		list = append(list, message.Body)
	}
	return list
}

// Once a day at the user's own time, also when the clocks change.
func TestEveryDayOnceAcrossClockChanges(t *testing.T) {
	zone, err := time.LoadLocation("America/Toronto")
	if err != nil {
		t.Fatal(err)
	}
	for _, first := range []string{"2026-03-06", "2026-10-30"} {
		kit, phone := setUp(t, zone.String(), schedule.Job{ID: "a", At: []string{"08:30"}, Run: say("a")})
		day, _ := time.ParseInLocation(time.DateOnly, first, zone)
		want := []string{}
		for n := range 5 {
			want = append(want, day.AddDate(0, 0, n).Format(time.DateOnly)+" 08:30")
		}
		for now := day; now.Before(day.AddDate(0, 0, 5)); now = now.Add(5 * time.Minute) {
			tick(kit, now)
		}
		if got := bodies(phone); !slices.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	}
}

func TestLateTurnsAndRetries(t *testing.T) {
	kit, phone := setUp(t, "UTC", schedule.Job{ID: "a", At: []string{"08:00", "12:00"}, Run: say("a")})
	clock := func(text string) time.Time { return at(t, "2026-05-05 "+text) }
	tick(kit, clock("09:00")) // An hour late is too late.
	if len(phone.got) != 0 {
		t.Fatal("a turn that was too late still ran")
	}
	phone.reachable = false
	tick(kit, clock("12:00"))
	phone.reachable = true
	tick(kit, clock("12:20")) // The phone was off, so it is tried again.
	tick(kit, clock("12:21")) // And not sent twice.
	if got := bodies(phone); !slices.Equal(got, []string{"2026-05-05 12:00"}) {
		t.Fatalf("got %v", got)
	}
}

func TestEveryAndOneThatFails(t *testing.T) {
	runs := 0
	kit, phone := setUp(t, "UTC",
		schedule.Job{ID: "bad", Every: time.Minute, Run: func(context.Context, schedule.Turn) ([]schedule.Message, error) { return nil, errors.New("no") }},
		schedule.Job{ID: "crash", Every: time.Minute, Run: func(context.Context, schedule.Turn) ([]schedule.Message, error) { panic("no") }},
		schedule.Job{ID: "good", Every: 5 * time.Minute, Run: func(context.Context, schedule.Turn) ([]schedule.Message, error) { runs++; return nil, nil }})
	now := time.Now()
	for n := range 11 {
		tick(kit, now.Add(time.Duration(n)*time.Minute))
	}
	if runs != 3 || len(phone.got) != 0 {
		t.Fatalf("ran %d times and sent %d", runs, len(phone.got))
	}
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	now, err := time.Parse("2006-01-02 15:04", text)
	if err != nil {
		t.Fatal(err)
	}
	return now
}

// Work is made up for when the server was off. A reminder that late would only confuse.
func TestMissedWhileTheServerWasOff(t *testing.T) {
	kit, phone := setUp(t, "UTC",
		schedule.Job{ID: "work", At: []string{"03:00"}, Run: say("work")},
		schedule.Job{ID: "reminder", At: []string{"03:00"}, Reminder: &schedule.Reminder{Name: "R"}, Run: say("reminder")})
	for _, now := range []string{
		"2026-05-01 14:00",                     // New today: nothing was missed.
		"2026-05-02 03:00",                     // Both.
		"2026-05-05 09:00", "2026-05-05 09:01", // Off for three days: the work runs once.
		"2026-05-06 03:20", // Both, a little late.
	} {
		tick(kit, at(t, now))
	}
	got := map[string][]string{}
	for _, message := range phone.got {
		got[message.Title] = append(got[message.Title], message.Body)
	}
	if !slices.Equal(got["work"], []string{"2026-05-02 03:00", "2026-05-05 03:00", "2026-05-06 03:00"}) || !slices.Equal(got["reminder"], []string{"2026-05-02 03:00", "2026-05-06 03:00"}) {
		t.Fatalf("got %v", got)
	}
}

func TestLateReminderAfterMidnight(t *testing.T) {
	kit, phone := setUp(t, "UTC", schedule.Job{ID: "a", At: []string{"23:50"}, Reminder: &schedule.Reminder{Name: "A"}, Run: say("a")})
	tick(kit, at(t, "2026-05-02 00:10"))
	tick(kit, at(t, "2026-05-02 00:11"))
	if got := bodies(phone); !slices.Equal(got, []string{"2026-05-01 23:50"}) {
		t.Fatalf("got %v", got)
	}
}

func TestWeeklyAndMonthly(t *testing.T) {
	kit, phone := setUp(t, "UTC",
		schedule.Job{ID: "week", At: []string{"18:00"}, On: schedule.Weekly(time.Sunday), Run: say("week")},
		schedule.Job{ID: "month", At: []string{"07:00"}, On: schedule.Monthly(31), Run: say("month")})
	for now := at(t, "2026-01-25 00:00"); now.Before(at(t, "2026-03-02 00:00")); now = now.Add(30 * time.Minute) {
		tick(kit, now)
	}
	want := []string{"2026-01-25 18:00", "2026-01-31 07:00", "2026-02-01 18:00", "2026-02-08 18:00", "2026-02-15 18:00", "2026-02-22 18:00", "2026-02-28 07:00", "2026-03-01 18:00"}
	if got := bodies(phone); !slices.Equal(got, want) {
		t.Fatalf("got %v", got)
	}
}

func TestFailuresWaitLongerAndAreRemembered(t *testing.T) {
	tries, broken := 0, true
	kit, _ := setUp(t, "UTC", schedule.Job{ID: "a", At: []string{"08:00"}, Run: func(ctx context.Context, _ schedule.Turn) ([]schedule.Message, error) {
		tries++
		if _, limited := ctx.Deadline(); !limited {
			t.Error("a run has no time limit")
		}
		if broken {
			return nil, errors.New("no internet")
		}
		return nil, nil
	}})
	start := at(t, "2026-05-05 08:00")
	for minute := range 30 {
		tick(kit, start.Add(time.Duration(minute)*time.Minute))
	}
	if tries != 5 { // At 0, 1, 3, 7 and 15 minutes.
		t.Fatalf("tried %d times", tries)
	}
	problem := func() string {
		var list []struct{ ID, Problem string }
		kit.Call("GET", "/api/jobs", nil, 200, &list)
		return list[0].Problem
	}
	if problem() != "no internet" {
		t.Fatalf("got %q", problem())
	}
	broken = false
	tick(kit, start.Add(31*time.Minute))
	tick(kit, start.Add(32*time.Minute))
	if tries != 6 || problem() != "" {
		t.Fatalf("tried %d times, %q", tries, problem())
	}
}

func TestSwitchAndTimes(t *testing.T) {
	kit, phone := setUp(t, "UTC", schedule.Job{ID: "a", At: []string{"08:00"}, Reminder: &schedule.Reminder{Name: "A"}, Run: say("a")})
	now := time.Date(2026, 5, 5, 8, 0, 0, 0, time.UTC)
	kit.Call("PUT", "/api/reminders/a", map[string]any{"enabled": false, "times": []string{"08:00"}}, 200, nil)
	tick(kit, now)
	kit.Call("PUT", "/api/reminders/a", map[string]any{"enabled": true, "times": []string{"10:00", "09:15", "09:15"}}, 200, nil)
	tick(kit, now.Add(time.Minute))
	tick(kit, now.Add(75*time.Minute))
	if got := bodies(phone); !slices.Equal(got, []string{"2026-05-05 09:15"}) {
		t.Fatalf("got %v", got)
	}
	var list []struct{ Times []string }
	kit.Call("GET", "/api/reminders", nil, 200, &list)
	if len(list) != 1 || !slices.Equal(list[0].Times, []string{"09:15", "10:00"}) {
		t.Fatalf("got %v", list)
	}
	for _, times := range [][]string{nil, {"25:00"}, {"8"}} {
		kit.Call("PUT", "/api/reminders/a", map[string]any{"enabled": true, "times": times}, 400, nil)
	}
	kit.Call("PUT", "/api/reminders/b", map[string]any{"enabled": true}, 404, nil)
}

func TestMistakesInJobsAreRefused(t *testing.T) {
	kit := testkit.Start(t)
	run := say("x")
	for _, job := range []schedule.Job{
		{ID: "Bad Name"}, {ID: "x", At: []string{"8:00"}, Run: run}, {ID: "x", At: []string{"08:00"}}, {ID: "x", Every: time.Second, Run: run},
		{ID: "x", Run: run}, {ID: "x", At: []string{"08:00"}, Every: time.Hour, Run: run}, {ID: "x", Every: time.Hour, On: schedule.Monthly(1), Run: run},
	} {
		if kit.App.Schedule.Register(job) == nil {
			t.Errorf("accepted %+v", job)
		}
	}
}

func TestSoonRunsAtOnceAndNeverTwiceTogether(t *testing.T) {
	started, finish := make(chan struct{}, 9), make(chan struct{})
	kit, _ := setUp(t, "UTC", schedule.Job{ID: "work", Every: time.Hour, Run: func(context.Context, schedule.Turn) ([]schedule.Message, error) {
		started <- struct{}{}
		<-finish
		return nil, nil
	}})
	kit.App.Schedule.Soon("work")
	<-started
	for range 3 { // While it runs, more work arrives.
		kit.App.Schedule.Soon("work")
	}
	if len(started) != 0 {
		t.Fatal("it runs twice at once")
	}
	close(finish)
	kit.App.Schedule.Wait()
	if len(started) != 1 {
		t.Errorf("it ran %d times more instead of once", len(started))
	}
	kit.App.Schedule.Soon("unknown")
}
