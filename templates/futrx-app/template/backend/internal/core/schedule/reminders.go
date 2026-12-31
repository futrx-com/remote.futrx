package schedule

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // So time zones work on any machine.

	"app/internal/core/httpapi"
	"app/internal/core/problem"
	"app/internal/core/settings"
)

const maxTimes = 12

// New makes a schedule that follows the user's own time zone. The app saves that each time it opens.
func New(db *sql.DB, store *settings.Store, timeZone string) (*Schedule, error) {
	err := store.Define(settings.Setting{Name: "timeZone", Default: timeZone, Check: func(value json.RawMessage) error {
		var name string
		if json.Unmarshal(value, &name) == nil && name != "" && name != "Local" {
			if _, err := time.LoadLocation(name); err == nil {
				return nil
			}
		}
		return problem.Invalid("The server doesn't know that time zone.")
	}})
	return &Schedule{
		storage:  storage{db},
		jobs:     map[string]Job{},
		busy:     map[string]bool{},
		again:    map[string]bool{},
		ctx:      context.Background(),
		failures: map[string]failure{},
		timeZone: func(ctx context.Context) *time.Location {
			var name string
			if store.Get(ctx, "timeZone", &name) == nil {
				if zone, err := time.LoadLocation(name); err == nil {
					return zone
				}
			}
			return time.UTC
		},
	}, err
}

type reminder struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Hint       string     `json:"hint"`
	Enabled    bool       `json:"enabled"`
	Times      []string   `json:"times"`
	NotifiedAt *time.Time `json:"notifiedAt"`
}

// Connect adds the addresses the Settings screen and ./app jobs use.
func (s *Schedule) Connect(routes *httpapi.Routes) {
	routes.Private("/api/jobs", func(r *http.Request) (any, error) { return s.overview(r.Context()) })
	routes.Get("/api/reminders", func(r *http.Request) (any, error) { return s.reminders(r.Context()) })
	routes.Put("/api/reminders/{id}", func(r *http.Request) (any, error) {
		var body struct {
			Enabled bool     `json:"enabled"`
			Times   []string `json:"times"`
		}
		if err := httpapi.Read(r, &body); err != nil {
			return nil, err
		}
		if err := s.choose(r.Context(), r.PathValue("id"), body.Enabled, body.Times); err != nil {
			return nil, err
		}
		return s.reminders(r.Context())
	})
}

type overview struct {
	ID      string     `json:"id"`
	When    string     `json:"when"`
	On      bool       `json:"on"`
	RanAt   *time.Time `json:"ranAt"`
	Problem string     `json:"problem"`
}

// Everything that is registered, for whoever looks after the app.
func (s *Schedule) overview(ctx context.Context) ([]overview, error) {
	list := []overview{}
	for _, job := range s.list() {
		state, err := s.storage.state(ctx, job.ID)
		if err != nil {
			return nil, err
		}
		item := overview{ID: job.ID, When: "when something happens", On: state.on(), Problem: state.problem}
		if job.Every > 0 {
			item.When = "every " + job.Every.String()
		} else if len(job.At) > 0 {
			item.When = "at " + strings.Join(state.timesOr(job.At), ", ")
			if job.On != nil {
				item.When += ", on its own days"
			}
		}
		if !state.ranAt.IsZero() {
			item.RanAt = &state.ranAt
		}
		list = append(list, item)
	}
	return list, nil
}

func (s *Schedule) reminders(ctx context.Context) ([]reminder, error) {
	list := []reminder{}
	for _, job := range s.list() {
		if job.Reminder == nil {
			continue
		}
		state, err := s.storage.state(ctx, job.ID)
		if err != nil {
			return nil, err
		}
		item := reminder{ID: job.ID, Name: job.Reminder.Name, Hint: job.Reminder.Hint, Enabled: state.on(), Times: state.timesOr(job.At)}
		if item.Times == nil {
			item.Times = []string{}
		}
		if !state.notified.IsZero() {
			item.NotifiedAt = &state.notified
		}
		list = append(list, item)
	}
	return list, nil
}

func (s *Schedule) choose(ctx context.Context, id string, enabled bool, times []string) error {
	s.lock.Lock()
	job, known := s.jobs[id]
	s.lock.Unlock()
	if !known || job.Reminder == nil {
		return problem.NotFound("That reminder doesn't exist anymore.")
	}
	if len(job.At) == 0 {
		times = nil
	} else if len(times) == 0 || len(times) > maxTimes {
		return problem.Invalid("Pick at least one time, and no more than 12.")
	}
	for _, at := range times {
		if !validTime.MatchString(at) {
			return problem.Invalid("One of the times isn't complete.")
		}
	}
	slices.Sort(times)
	return s.storage.choose(ctx, id, enabled, slices.Compact(times))
}
