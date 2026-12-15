package git

import (
	"errors"
	"slices"
	"testing"
)

func TestTagCommitPeelsAnnotatedTags(t *testing.T) {
	origin := newUpstream(t)
	commit := origin.git("rev-parse", "HEAD")
	origin.git("tag", "1.0.0")
	origin.git("tag", "-a", "1.0.1", "-m", "annotated")
	tags := origin.local().Tags()

	for _, tag := range []string{"1.0.0", "1.0.1"} {
		if got, err := tags.Commit(t.Context(), tag); err != nil || got != commit {
			t.Errorf("Commit(%s) = %s, %v; want %s", tag, got, err, commit)
		}
	}
	if _, err := tags.Commit(t.Context(), "9.9.9"); !errors.Is(err, ErrRefNotFound) {
		t.Fatalf("Commit(missing) err = %v, want ErrRefNotFound", err)
	}
	origin.git("branch", "2.0.0")
	if _, err := tags.Commit(t.Context(), "2.0.0"); !errors.Is(err, ErrRefNotFound) {
		t.Fatalf("a branch answered for a tag: %v", err)
	}
}

func TestListAndPointingAt(t *testing.T) {
	origin := newUpstream(t)
	origin.git("tag", "1.0.0")
	origin.git("tag", "v1.0.1")
	origin.git("tag", "candidate")
	head := origin.commit("next")
	origin.git("tag", "-a", "1.1.0", "-m", "1.1.0")
	origin.git("tag", "nightly")
	tags := origin.local().Tags()

	cases := []struct {
		name     string
		patterns []string
		want     []string
	}{
		{"release patterns", []string{"[0-9]*", "v[0-9]*"}, []string{"1.0.0", "1.1.0", "v1.0.1"}},
		{"every tag", nil, []string{"1.0.0", "1.1.0", "candidate", "nightly", "v1.0.1"}},
		{"no match", []string{"x*"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got, err := tags.List(t.Context(), c.patterns...); err != nil || !slices.Equal(got, c.want) {
				t.Fatalf("List(%v) = %v, %v; want %v", c.patterns, got, err, c.want)
			}
		})
	}
	if got, err := tags.PointingAt(t.Context(), head, "[0-9]*", "v[0-9]*"); err != nil || !slices.Equal(got, []string{"1.1.0"}) {
		t.Fatalf("PointingAt(head) = %v, %v; want [1.1.0]", got, err)
	}
}

func TestNearest(t *testing.T) {
	origin := newUpstream(t)
	tags := origin.local().Tags()
	if _, err := tags.Nearest(t.Context(), "HEAD", "[0-9]*"); !errors.Is(err, ErrNoTag) {
		t.Fatalf("untagged repository: err = %v, want ErrNoTag", err)
	}

	origin.git("tag", "candidate")
	if _, err := tags.Nearest(t.Context(), "HEAD", "[0-9]*"); !errors.Is(err, ErrNoTag) {
		t.Fatalf("only non-matching tags: err = %v, want ErrNoTag", err)
	}

	origin.git("tag", "-a", "1.0.0", "-m", "1.0.0")
	origin.commit("next")
	origin.git("tag", "v1.1.0")
	origin.commit("after")
	cases := []struct {
		patterns []string
		want     string
	}{
		{[]string{"[0-9]*", "v[0-9]*"}, "v1.1.0"},
		{[]string{"[0-9]*"}, "1.0.0"},
	}
	for _, c := range cases {
		if got, err := tags.Nearest(t.Context(), "HEAD", c.patterns...); err != nil || got != c.want {
			t.Errorf("Nearest(%v) = %s, %v; want %s", c.patterns, got, err, c.want)
		}
	}
	if _, err := tags.Nearest(t.Context(), "no-such-rev", "[0-9]*"); err == nil || errors.Is(err, ErrNoTag) {
		t.Fatalf("unknown rev: err = %v, want a git failure", err)
	}
}
