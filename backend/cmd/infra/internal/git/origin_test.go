package git

import (
	"slices"
	"testing"
)

func TestFetchTagsPrunes(t *testing.T) {
	origin := newUpstream(t)
	origin.git("tag", "1.0.0")
	origin.commit("next")
	origin.git("tag", "1.1.0")
	repo := origin.clone()
	tags := repo.Tags()

	if err := repo.Origin().FetchTags(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := tags.List(t.Context()); !slices.Equal(got, []string{"1.0.0", "1.1.0"}) {
		t.Fatalf("after fetch: tags = %v", got)
	}

	origin.git("tag", "-d", "1.0.0")
	origin.commit("release")
	origin.git("tag", "-a", "1.2.0", "-m", "1.2.0")
	if err := repo.Origin().FetchTags(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got, _ := tags.List(t.Context()); !slices.Equal(got, []string{"1.1.0", "1.2.0"}) {
		t.Fatalf("after pruning fetch: tags = %v, want the withdrawn 1.0.0 gone", got)
	}
}
