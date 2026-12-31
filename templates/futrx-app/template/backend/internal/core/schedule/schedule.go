// Package schedule is the one place for everything that runs on a clock or sends a notification.
//
// A module registers what it needs when it starts:
//
//	app.Schedule.Register(schedule.Job{
//		ID:       "water",                                     // also the notification's tag: a newer one replaces the older one
//		At:       []string{"09:00", "18:00"},                  // on the user's own clock
//		Reminder: &schedule.Reminder{Name: "Water", Hint: ""}, // optional: a switch and times in Settings
//		Run: func(ctx context.Context, turn schedule.Turn) ([]schedule.Message, error) { ... },
//	})
//
// Every: 5 * time.Minute instead of At runs it every five minutes. On: schedule.Weekly(time.Sunday) or schedule.Monthly(1)
// picks the days for At. Run returns notifications, or nothing to stay quiet. Without At or Every nothing runs by itself,
// and the module calls app.Schedule.Notify when something happens.
//
// What this package looks after:
//   - The user's time zone, also when the clocks change.
//   - Turns missed while the server was off. A reminder is dropped after an hour, because it would only confuse.
//     Any other job catches up once, as soon as the server is back.
//   - A job that fails. It is tried again after 1, 2, 4 minutes and so on, up to an hour apart.
//   - One that takes too long. It is stopped after Limit, and never runs twice at the same time.
//   - Phones that can't be reached. Run is called again for up to an hour, so it has to be safe to repeat.
package schedule

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"sync"
	"time"
)

const (
	late       = 60 // Minutes a reminder may come after its time.
	lookBack   = 31 // Days in which a missed turn is still found.
	usualLimit = 10 * time.Minute
)

var (
	validID   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	validTime = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)
)

// Turn tells a job when it runs.
type Turn struct {
	Now  time.Time
	Date string // The user's date, as 2026-01-31.
	Time string // The time from At that this run is for.
}

// Message is a notification. URL is the screen a tap opens. Count shows on the app's icon.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url,omitempty"`
	Tag   string `json:"tag,omitempty"`
	Count *int   `json:"count,omitempty"`
}

// Reminder gives a job a switch in Settings.
type Reminder struct{ Name, Hint string }

// Job is something that runs on a clock.
type Job struct {
	ID       string
	At       []string
	On       func(day time.Time) bool // The days for At. Every day if it is left out.
	Every    time.Duration
	Limit    time.Duration // How long one run may take. Ten minutes if it is left out.
	Reminder *Reminder
	Run      func(ctx context.Context, turn Turn) ([]Message, error)
}

// Weekly is for Job.On.
func Weekly(days ...time.Weekday) func(time.Time) bool {
	return func(day time.Time) bool { return slices.Contains(days, day.Weekday()) }
}

// Monthly is for Job.On. A month that is too short uses its last day.
func Monthly(number int) func(time.Time) bool {
	return func(day time.Time) bool {
		last := time.Date(day.Year(), day.Month()+1, 0, 12, 0, 0, 0, day.Location()).Day()
		return day.Day() == min(number, last)
	}
}

// Sender delivers a message and says how many devices got it.
type Sender interface {
	Send(ctx context.Context, message Message) (int, error)
}

type failure struct {
	count int
	again time.Time
}

// Schedule runs the jobs.
type Schedule struct {
	storage  storage
	timeZone func(ctx context.Context) *time.Location
	lock     sync.Mutex
	sender   Sender
	jobs     map[string]Job
	busy     map[string]bool
	again    map[string]bool // Asked for with Soon while they were running.
	ctx      context.Context // Ends when the app stops.
	failures map[string]failure
	running  sync.WaitGroup
}

// Register adds a job. It is a mistake in the code if this fails, so the app does not start.
func (s *Schedule) Register(job Job) error {
	s.lock.Lock()
	defer s.lock.Unlock()
	if _, taken := s.jobs[job.ID]; taken || !validID.MatchString(job.ID) {
		return fmt.Errorf("%q is not a new, valid name for the schedule", job.ID)
	}
	timed := len(job.At) > 0 || job.Every > 0
	if (len(job.At) > 0 && job.Every > 0) || (job.On != nil && len(job.At) == 0) || timed != (job.Run != nil) || (job.Every > 0 && job.Every < time.Minute) {
		return fmt.Errorf("%q needs times to run at, or at least a minute between runs, and what to run", job.ID)
	}
	for _, at := range job.At {
		if !validTime.MatchString(at) {
			return fmt.Errorf("%q has %q, which is not a time like 08:00", job.ID, at)
		}
	}
	s.jobs[job.ID] = job
	return nil
}

// DeliverWith sets who sends the notifications.
func (s *Schedule) DeliverWith(sender Sender) {
	s.lock.Lock()
	defer s.lock.Unlock()
	s.sender = sender
}

// Start looks once a minute until ctx ends. It also calls beat then, which tells the system that the app works.
func (s *Schedule) Start(ctx context.Context, beat func(context.Context)) {
	s.lock.Lock()
	s.ctx = ctx
	s.lock.Unlock()
	s.running.Go(func() {
		for {
			beat(ctx)
			s.Tick(ctx, time.Now())
			now := time.Now()
			select {
			case <-ctx.Done():
				return
			case <-time.After(now.Truncate(time.Minute).Add(time.Minute).Sub(now)):
			}
		}
	})
}

// Wait returns when the runs that were going on have finished.
func (s *Schedule) Wait() { s.running.Wait() }

// Tick starts whatever is due. Each job runs on its own, so a slow one or one that fails does not hold up the rest.
func (s *Schedule) Tick(ctx context.Context, now time.Time) {
	for _, job := range s.list() {
		if job.Run == nil || !s.claim(job.ID) {
			continue
		}
		s.running.Go(func() {
			defer s.release(job.ID)
			if err := s.runIfDue(ctx, job, now); err != nil {
				slog.Error("scheduled job failed", "job", job.ID, "error", err)
			}
		})
	}
}

// Soon runs a job at once, besides its usual times. If it is running already, it runs once more after that.
// Use it when a request has saved work that a job does.
func (s *Schedule) Soon(id string) {
	s.lock.Lock()
	defer s.lock.Unlock()
	job, known := s.jobs[id]
	if !known || job.Run == nil {
		slog.Error("there is no such job to run", "job", id)
		return
	}
	if s.ctx.Err() != nil {
		return
	}
	if s.busy[id] {
		s.again[id] = true
		return
	}
	s.busy[id] = true
	ctx := s.ctx
	s.running.Go(func() {
		defer s.release(id)
		if err := s.runNow(ctx, job, time.Now()); err != nil {
			slog.Error("scheduled job failed", "job", id, "error", err)
		}
	})
}

func (s *Schedule) runNow(ctx context.Context, job Job, now time.Time) error {
	state, err := s.storage.state(ctx, job.ID)
	if err != nil || !state.on() {
		return err
	}
	if job.Every > 0 {
		if err := s.storage.ran(ctx, job.ID, "", now); err != nil {
			return err
		}
	}
	_, err = s.run(ctx, job, Turn{Now: now, Date: now.In(s.timeZone(ctx)).Format(time.DateOnly)})
	return err
}

func (s *Schedule) runIfDue(ctx context.Context, job Job, now time.Time) error {
	state, err := s.storage.state(ctx, job.ID)
	if err != nil || !state.on() {
		return err
	}
	local := now.In(s.timeZone(ctx))
	if job.Every > 0 {
		// Looking once a minute is never exact to the second.
		if since := now.Sub(state.ranAt); since >= 0 && since < job.Every-30*time.Second {
			return nil
		}
		if err := s.storage.ran(ctx, job.ID, "", now); err != nil { // One that fails waits for its next turn.
			return err
		}
		_, err := s.run(ctx, job, Turn{Now: now, Date: local.Format(time.DateOnly)})
		return err
	}
	turn, missedBy := due(state.timesOr(job.At), job.On, local)
	turn.Now = now
	key := turn.Date + " " + turn.Time
	inTime := missedBy < late
	// A job that never ran has not missed anything: the app is new.
	if turn.Time == "" || key <= state.turn || (!inTime && (job.Reminder != nil || state.turn == "")) || s.waits(job.ID, now) {
		return nil
	}
	delivered, err := s.run(ctx, job, turn)
	if err != nil || (!delivered && inTime) {
		return err
	}
	return s.storage.ran(ctx, job.ID, key, now)
}

// Runs a job and sends its notifications. It says whether they arrived, or there were none.
func (s *Schedule) run(ctx context.Context, job Job, turn Turn) (delivered bool, err error) {
	defer func() {
		if reason := recover(); reason != nil {
			err = fmt.Errorf("crashed: %v\n%s", reason, debug.Stack())
		}
		if ctx.Err() != nil {
			return // The app is stopping. That says nothing about the job.
		}
		s.count(job.ID, turn.Now, err)
		err = errors.Join(err, s.storage.ended(ctx, job.ID, err))
	}()
	limit := job.Limit
	if limit == 0 {
		limit = usualLimit
	}
	limited, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	messages, err := job.Run(limited, turn)
	if err != nil {
		return false, err
	}
	return s.deliver(ctx, job.ID, messages)
}

func (s *Schedule) waits(id string, now time.Time) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	return now.Before(s.failures[id].again)
}

func (s *Schedule) count(id string, now time.Time, err error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	if err == nil {
		delete(s.failures, id)
		return
	}
	count := s.failures[id].count + 1
	s.failures[id] = failure{count, now.Add(time.Duration(min(60, 1<<min(count-1, 6))) * time.Minute)}
}

// Finds the latest turn that has come, and how many minutes ago that was.
func due(times []string, on func(time.Time) bool, local time.Time) (Turn, int) {
	minute := local.Hour()*60 + local.Minute()
	for back := range lookBack + 1 {
		day := time.Date(local.Year(), local.Month(), local.Day()-back, 12, 0, 0, 0, local.Location())
		if on != nil && !on(day) {
			continue
		}
		latest := ""
		for _, at := range times {
			if (back > 0 || minuteOf(at) <= minute) && at > latest {
				latest = at
			}
		}
		if latest != "" {
			return Turn{Date: day.Format(time.DateOnly), Time: latest}, back*24*60 + minute - minuteOf(latest)
		}
	}
	return Turn{}, 0
}

func minuteOf(at string) int {
	var hour, minute int
	fmt.Sscanf(at, "%d:%d", &hour, &minute)
	return hour*60 + minute
}

func (s *Schedule) deliver(ctx context.Context, id string, messages []Message) (bool, error) {
	delivered := len(messages) == 0
	for _, message := range messages {
		sent, err := s.Notify(ctx, id, message)
		if err != nil {
			return delivered, err
		}
		delivered = delivered || sent
	}
	return delivered, nil
}

// Notify sends right away. It says whether a device got it, and stays quiet if the user switched this job off.
func (s *Schedule) Notify(ctx context.Context, id string, message Message) (bool, error) {
	s.lock.Lock()
	_, known := s.jobs[id]
	sender := s.sender
	s.lock.Unlock()
	if !known {
		return false, fmt.Errorf("%q is not registered with the schedule", id)
	}
	state, err := s.storage.state(ctx, id)
	if err != nil || !state.on() || sender == nil {
		return false, err
	}
	if message.Tag == "" {
		message.Tag = id
	}
	if message.URL == "" {
		message.URL = "/"
	}
	count, err := sender.Send(ctx, message)
	if err != nil || count == 0 {
		return false, err
	}
	return true, s.storage.notified(ctx, id, time.Now())
}

func (s *Schedule) list() []Job {
	s.lock.Lock()
	defer s.lock.Unlock()
	jobs := make([]Job, 0, len(s.jobs))
	for _, job := range s.jobs {
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(a, b int) bool { return jobs[a].ID < jobs[b].ID })
	return jobs
}

func (s *Schedule) claim(id string) bool {
	s.lock.Lock()
	defer s.lock.Unlock()
	if s.busy[id] {
		return false
	}
	s.busy[id] = true
	return true
}

func (s *Schedule) release(id string) {
	s.lock.Lock()
	again := s.again[id]
	delete(s.busy, id)
	delete(s.again, id)
	s.lock.Unlock()
	if again {
		s.Soon(id)
	}
}
